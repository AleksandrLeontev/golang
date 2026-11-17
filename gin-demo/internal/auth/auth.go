package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

func HashPassword(password string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(h), err
}

func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

type Claims struct {
	UserID int64 `json:"uid"`
	jwt.RegisteredClaims
}

var ErrInvalidRefresh = errors.New("invalid or expired refresh token")

type Service struct {
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
	pool       *pgxpool.Pool
}

func NewService(secret string, pool *pgxpool.Pool) *Service {
	return &Service{
		secret:     []byte(secret),
		accessTTL:  15 * time.Minute,
		refreshTTL: 7 * 24 * time.Hour,
		pool:       pool,
	}
}

func (s *Service) AccessTTLSeconds() int {
	return int(s.accessTTL.Seconds())
}

// --- Access token: JWT, проверяется локально, без БД ---

func (s *Service) IssueAccess(userID int64) (string, error) {
	claims := Claims{
		UserID: userID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(s.accessTTL)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "gin-demo",
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
}

func (s *Service) ParseAccess(tokenStr string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return s.secret, nil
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

func (s *Service) IssueRefresh(ctx context.Context, userID int64) (string, error) {
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	_, err = s.pool.Exec(ctx,
		`INSERT INTO refresh_tokens (token, user_id, expires_at) VALUES ($1, $2, $3)`,
		token, userID, time.Now().Add(s.refreshTTL))
	return token, err
}

// Rotate атомарно: старый токен удаляется, новый выдаётся в той же транзакции.
// Повторное использование старого токена = признак кражи → 401.
func (s *Service) Rotate(ctx context.Context, old string) (userID int64, newToken string, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, "", err
	}
	defer tx.Rollback(ctx)

	err = tx.QueryRow(ctx,
		`DELETE FROM refresh_tokens WHERE token = $1 AND expires_at > now() RETURNING user_id`,
		old).Scan(&userID)
	if err != nil {
		return 0, "", ErrInvalidRefresh
	}

	newToken, err = randomToken()
	if err != nil {
		return 0, "", err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO refresh_tokens (token, user_id, expires_at) VALUES ($1, $2, $3)`,
		newToken, userID, time.Now().Add(s.refreshTTL)); err != nil {
		return 0, "", err
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, "", err
	}
	return userID, newToken, nil
}

func (s *Service) Revoke(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM refresh_tokens WHERE token = $1`, token)
	return err
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
