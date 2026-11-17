package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"

	"gin-demo/internal/auth"
	"gin-demo/internal/user"
)

// ---------- REST API ----------

type credentials struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8"`
}

func (s *Server) apiRegister(c *gin.Context) {
	var in credentials
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	u, err := s.createUser(c, in.Email, in.Password)
	if errors.Is(err, user.ErrEmailTaken) {
		c.JSON(http.StatusConflict, gin.H{"error": "email already registered"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create user"})
		return
	}
	c.JSON(http.StatusCreated, u)
}

func (s *Server) apiLogin(c *gin.Context) {
	var in credentials
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	u, err := s.authenticate(c, in.Email, in.Password)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid email or password"})
		return
	}

	s.respondWithTokens(c, u.ID)
}

func (s *Server) apiRefresh(c *gin.Context) {
	var in struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userID, newRefresh, err := s.auth.Rotate(c.Request.Context(), in.RefreshToken)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid refresh token"})
		return
	}

	access, err := s.auth.IssueAccess(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to issue token"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"access_token":  access,
		"refresh_token": newRefresh,
		"expires_in":    s.auth.AccessTTLSeconds(),
		"token_type":    "Bearer",
	})
}

func (s *Server) apiLogout(c *gin.Context) {
	var in struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	_ = s.auth.Revoke(c.Request.Context(), in.RefreshToken)
	c.Status(http.StatusNoContent)
}

func (s *Server) apiMe(c *gin.Context) {
	u, err := s.users.ByID(c.Request.Context(), currentUserID(c))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}
	c.JSON(http.StatusOK, u)
}

// ---------- HTML-страницы ----------

func (s *Server) registerPage(c *gin.Context) {
	c.HTML(http.StatusOK, "register.html", gin.H{"title": "Регистрация"})
}

func (s *Server) registerSubmit(c *gin.Context) {
	email := strings.TrimSpace(c.PostForm("email"))
	password := c.PostForm("password")

	renderErr := func(status int, msg string) {
		c.HTML(status, "register.html", gin.H{"title": "Регистрация", "error": msg, "email": email})
	}

	if len(password) < 8 {
		renderErr(http.StatusUnprocessableEntity, "Пароль должен быть не короче 8 символов")
		return
	}

	u, err := s.createUser(c, email, password)
	if errors.Is(err, user.ErrEmailTaken) {
		renderErr(http.StatusConflict, "Этот email уже зарегистрирован")
		return
	}
	if err != nil {
		renderErr(http.StatusInternalServerError, "Что-то пошло не так, попробуйте позже")
		return
	}

	s.signIn(c, u.ID)
	c.Redirect(http.StatusSeeOther, "/tasks")
}

func (s *Server) loginPage(c *gin.Context) {
	c.HTML(http.StatusOK, "login.html", gin.H{"title": "Вход"})
}

func (s *Server) loginSubmit(c *gin.Context) {
	email := strings.TrimSpace(c.PostForm("email"))
	password := c.PostForm("password")

	u, err := s.authenticate(c, email, password)
	if err != nil {
		c.HTML(http.StatusUnauthorized, "login.html", gin.H{
			"title": "Вход", "error": "Неверный email или пароль", "email": email,
		})
		return
	}

	s.signIn(c, u.ID)
	c.Redirect(http.StatusSeeOther, "/tasks")
}

func (s *Server) logoutSubmit(c *gin.Context) {
	sess := sessions.Default(c)
	sess.Clear()
	_ = sess.Save()
	c.Redirect(http.StatusSeeOther, "/")
}

// ---------- общая логика ----------

func (s *Server) createUser(c *gin.Context, email, password string) (*user.User, error) {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	return s.users.Create(c.Request.Context(), email, hash)
}

// Одинаковая ошибка на "нет пользователя" и "неверный пароль" —
// чтобы перебором нельзя было узнать зарегистрированные email.
func (s *Server) authenticate(c *gin.Context, email, password string) (*user.User, error) {
	u, err := s.users.ByEmail(c.Request.Context(), email)
	if err != nil || !auth.CheckPassword(u.PasswordHash, password) {
		return nil, errors.New("invalid credentials")
	}
	return u, nil
}

func (s *Server) signIn(c *gin.Context, userID int64) {
	sess := sessions.Default(c)
	sess.Set("user_id", userID)
	_ = sess.Save()
}

func (s *Server) respondWithTokens(c *gin.Context, userID int64) {
	ctx := c.Request.Context()
	access, err := s.auth.IssueAccess(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to issue token"})
		return
	}
	refresh, err := s.auth.IssueRefresh(ctx, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to issue token"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"access_token":  access,
		"refresh_token": refresh,
		"expires_in":    s.auth.AccessTTLSeconds(),
		"token_type":    "Bearer",
	})
}
