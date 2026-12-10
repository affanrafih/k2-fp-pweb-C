package handlers

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"

	"furnilog/internal/auth"
)

type AuthHandler struct {
	DB        *sql.DB
	JWTSecret string
}

type loginInput struct {
	Email    string `json:"email" binding:"required,email,max=150"`
	Password string `json:"password" binding:"required,min=8,max=72"`
}

func (h *AuthHandler) Login(c *gin.Context) {
	var in loginInput
	if !bindJSON(c, &in) {
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	var id uint64
	var name, role, hash string
	err := h.DB.QueryRowContext(c.Request.Context(),
		`SELECT id, name, role, password_hash FROM users WHERE email = ?`, in.Email).
		Scan(&id, &name, &role, &hash)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
		fail(c, http.StatusUnauthorized, "email atau password salah")
		return
	}
	token, expires, err := auth.CreateToken(id, name, role, h.JWTSecret, time.Now().Add(12*time.Hour))
	if err != nil {
		fail(c, http.StatusInternalServerError, "gagal membuat sesi login")
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": token, "token_type": "Bearer", "expires_at": expires, "user": gin.H{"id": id, "name": name, "email": in.Email, "role": role}})
}
