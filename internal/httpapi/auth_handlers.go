package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"

	"golang/internal/auth"
	"golang/internal/user"
)

// ---------- REST API ----------

type credentials struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8"`
}

func (server *Server) apiRegister(context *gin.Context) {
	var input credentials
	if err := context.ShouldBindJSON(&input); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	registeredUser, err := server.createUser(context, input.Email, input.Password)
	if errors.Is(err, user.ErrEmailTaken) {
		context.JSON(http.StatusConflict, gin.H{"error": "email already registered"})
		return
	}
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create user"})
		return
	}
	context.JSON(http.StatusCreated, registeredUser)
}

func (server *Server) apiLogin(context *gin.Context) {
	var input credentials
	if err := context.ShouldBindJSON(&input); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	authenticatedUser, err := server.authenticate(context, input.Email, input.Password)
	if err != nil {
		context.JSON(http.StatusUnauthorized, gin.H{"error": "invalid email or password"})
		return
	}

	server.respondWithTokens(context, authenticatedUser.ID)
}

func (server *Server) apiRefresh(context *gin.Context) {
	var input struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}
	if err := context.ShouldBindJSON(&input); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userID, newRefreshToken, err := server.auth.Rotate(context.Request.Context(), input.RefreshToken)
	if err != nil {
		context.JSON(http.StatusUnauthorized, gin.H{"error": "invalid refresh token"})
		return
	}

	accessToken, err := server.auth.IssueAccess(userID)
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"error": "failed to issue token"})
		return
	}
	context.JSON(http.StatusOK, gin.H{
		"access_token":  accessToken,
		"refresh_token": newRefreshToken,
		"expires_in":    server.auth.AccessTTLSeconds(),
		"token_type":    "Bearer",
	})
}

func (server *Server) apiLogout(context *gin.Context) {
	var input struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}
	if err := context.ShouldBindJSON(&input); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	_ = server.auth.Revoke(context.Request.Context(), input.RefreshToken)
	context.Status(http.StatusNoContent)
}

func (server *Server) apiMe(context *gin.Context) {
	currentUser, err := server.users.ByID(context.Request.Context(), currentUserID(context))
	if err != nil {
		context.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}
	context.JSON(http.StatusOK, currentUser)
}

// ---------- HTML-страницы ----------

func (server *Server) registerPage(context *gin.Context) {
	context.HTML(http.StatusOK, "register.html", gin.H{"title": "Регистрация"})
}

func (server *Server) registerSubmit(context *gin.Context) {
	email := strings.TrimSpace(context.PostForm("email"))
	password := context.PostForm("password")

	renderError := func(status int, message string) {
		context.HTML(status, "register.html", gin.H{"title": "Регистрация", "error": message, "email": email})
	}

	if len(password) < 8 {
		renderError(http.StatusUnprocessableEntity, "Пароль должен быть не короче 8 символов")
		return
	}

	newUser, err := server.createUser(context, email, password)
	if errors.Is(err, user.ErrEmailTaken) {
		renderError(http.StatusConflict, "Этот email уже зарегистрирован")
		return
	}
	if err != nil {
		renderError(http.StatusInternalServerError, "Что-то пошло не так, попробуйте позже")
		return
	}

	server.signIn(context, newUser.ID)
	context.Redirect(http.StatusSeeOther, "/tasks")
}

func (server *Server) loginPage(context *gin.Context) {
	context.HTML(http.StatusOK, "login.html", gin.H{"title": "Вход"})
}

func (server *Server) loginSubmit(context *gin.Context) {
	email := strings.TrimSpace(context.PostForm("email"))
	password := context.PostForm("password")

	authenticatedUser, err := server.authenticate(context, email, password)
	if err != nil {
		context.HTML(http.StatusUnauthorized, "login.html", gin.H{
			"title": "Вход", "error": "Неверный email или пароль", "email": email,
		})
		return
	}

	server.signIn(context, authenticatedUser.ID)
	context.Redirect(http.StatusSeeOther, "/tasks")
}

func (server *Server) logoutSubmit(context *gin.Context) {
	session := sessions.Default(context)
	session.Delete("user_id")
	_ = session.Save()
	context.Redirect(http.StatusSeeOther, "/")
}

// ---------- общая логика ----------

func (server *Server) createUser(context *gin.Context, email, password string) (*user.User, error) {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	return server.users.Create(context.Request.Context(), email, hash)
}

// Одинаковая ошибка на "нет пользователя" и "неверный пароль" —
// чтобы перебором нельзя было узнать зарегистрированные email.
func (server *Server) authenticate(context *gin.Context, email, password string) (*user.User, error) {
	foundUser, err := server.users.ByEmail(context.Request.Context(), email)
	if err != nil || !auth.CheckPassword(foundUser.PasswordHash, password) {
		return nil, errors.New("invalid credentials")
	}
	return foundUser, nil
}

func (server *Server) signIn(context *gin.Context, userID int64) {
	session := sessions.Default(context)
	session.Set("user_id", userID)
	_ = session.Save()
}

func (server *Server) respondWithTokens(context *gin.Context, userID int64) {
	requestContext := context.Request.Context()
	accessToken, err := server.auth.IssueAccess(userID)
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"error": "failed to issue token"})
		return
	}
	refreshToken, err := server.auth.IssueRefresh(requestContext, userID)
	if err != nil {
		context.JSON(http.StatusInternalServerError, gin.H{"error": "failed to issue token"})
		return
	}
	context.JSON(http.StatusOK, gin.H{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"expires_in":    server.auth.AccessTTLSeconds(),
		"token_type":    "Bearer",
	})
}
