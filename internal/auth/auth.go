package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"golang/internal/db/dbgen"
)

func HashPassword(password string) (string, error) {
	hashBytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hashBytes), err
}

func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

const (
	PrincipalUser  = "user"
	PrincipalAgent = "agent"
)

type Claims struct {
	UserID    int64  `json:"uid,omitempty"`
	AgentID   int64  `json:"aid,omitempty"`
	Principal string `json:"principal"`
	jwt.RegisteredClaims
}

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInvalidRefresh     = errors.New("invalid or expired refresh token")
)

type Service struct {
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
	pool       *pgxpool.Pool
	queries    *dbgen.Queries
}

func NewService(secret string, pool *pgxpool.Pool) *Service {
	return &Service{
		secret:     []byte(secret),
		accessTTL:  15 * time.Minute,
		refreshTTL: 7 * 24 * time.Hour,
		pool:       pool,
		queries:    dbgen.New(pool),
	}
}

func (service *Service) AccessTTLSeconds() int {
	return int(service.accessTTL.Seconds())
}

// --- Access token: JWT, проверяется локально, без БД ---

func (service *Service) IssueAccess(userID int64) (string, error) {
	return service.issueAccess(Claims{UserID: userID, Principal: PrincipalUser})
}

func (service *Service) IssueAgentAccess(agentID int64) (string, error) {
	return service.issueAccess(Claims{AgentID: agentID, Principal: PrincipalAgent})
}

func (service *Service) issueAccess(claims Claims) (string, error) {
	claims.RegisteredClaims = jwt.RegisteredClaims{
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(service.accessTTL)),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		Issuer:    "golang",
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(service.secret)
}

func (service *Service) ParseAccess(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(jwtToken *jwt.Token) (any, error) {
		if _, ok := jwtToken.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return service.secret, nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}

// --- Refresh token: случайная строка, хранится в БД и отзывается мгновенно ---

func (service *Service) IssueRefresh(context context.Context, userID int64) (string, error) {
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	err = service.queries.CreateRefreshToken(context, dbgen.CreateRefreshTokenParams{
		Token:     token,
		UserID:    userID,
		ExpiresAt: time.Now().Add(service.refreshTTL),
	})
	return token, err
}

func (service *Service) IssueAgentRefresh(context context.Context, agentID int64) (string, error) {
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	err = service.queries.CreateAgentRefreshToken(context, dbgen.CreateAgentRefreshTokenParams{
		Token:     token,
		AgentID:   agentID,
		ExpiresAt: time.Now().Add(service.refreshTTL),
	})
	return token, err
}

// Rotate атомарно: старый токен удаляется, новый выдаётся в той же транзакции.
// Повторное использование старого токена = признак кражи → 401.
func (service *Service) Rotate(context context.Context, oldToken string) (userID int64, newToken string, err error) {
	transaction, err := service.pool.Begin(context)
	if err != nil {
		return 0, "", err
	}
	defer transaction.Rollback(context)

	queries := service.queries.WithTx(transaction)

	userID, err = queries.ConsumeRefreshToken(context, oldToken)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", ErrInvalidRefresh
	}
	if err != nil {
		return 0, "", err
	}

	newToken, err = randomToken()
	if err != nil {
		return 0, "", err
	}
	if err := queries.CreateRefreshToken(context, dbgen.CreateRefreshTokenParams{
		Token:     newToken,
		UserID:    userID,
		ExpiresAt: time.Now().Add(service.refreshTTL),
	}); err != nil {
		return 0, "", err
	}

	if err := transaction.Commit(context); err != nil {
		return 0, "", err
	}
	return userID, newToken, nil
}

func (service *Service) RotateAgent(context context.Context, oldToken string) (agentID int64, newToken string, err error) {
	transaction, err := service.pool.Begin(context)
	if err != nil {
		return 0, "", err
	}
	defer transaction.Rollback(context)

	queries := service.queries.WithTx(transaction)

	agentID, err = queries.ConsumeAgentRefreshToken(context, oldToken)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", ErrInvalidRefresh
	}
	if err != nil {
		return 0, "", err
	}

	newToken, err = randomToken()
	if err != nil {
		return 0, "", err
	}
	if err := queries.CreateAgentRefreshToken(context, dbgen.CreateAgentRefreshTokenParams{
		Token:     newToken,
		AgentID:   agentID,
		ExpiresAt: time.Now().Add(service.refreshTTL),
	}); err != nil {
		return 0, "", err
	}

	if err := transaction.Commit(context); err != nil {
		return 0, "", err
	}
	return agentID, newToken, nil
}

func (service *Service) Revoke(context context.Context, token string) error {
	return service.queries.RevokeRefreshToken(context, token)
}

func (service *Service) RevokeAgent(context context.Context, token string) error {
	return service.queries.RevokeAgentRefreshToken(context, token)
}

func randomToken() (string, error) {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(tokenBytes), nil
}
