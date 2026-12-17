package handlers

import (
    "database/sql"
    "errors"
    "net/http"
    "strings"
    "time"

    "github.com/gin-gonic/gin"
    "golang.org/x/crypto/bcrypt"

    "furnilog/internal/sanitize"
)

type UserHandler struct {
    DB        *sql.DB
    JWTSecret string
}

type userRow struct {
    ID        uint      `json:"id"`
    Name      string    `json:"name"`
    Email     string    `json:"email"`
    Role      string    `json:"role"`
    CreatedAt time.Time `json:"created_at"`
}

func (h *UserHandler) List(c *gin.Context) {
    rows, err := h.DB.QueryContext(c.Request.Context(),
        `SELECT id, name, email, role, created_at FROM users ORDER BY id`)
    if err != nil {
        dbError(c, err)
        return
    }
    defer rows.Close()

    items := []userRow{}
    for rows.Next() {
        var u userRow
        if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.CreatedAt); err != nil {
            dbError(c, err)
            return
        }
        items = append(items, u)
    }
    if err := rows.Err(); err != nil {
        dbError(c, err)
        return
    }
    c.JSON(http.StatusOK, gin.H{"data": items})
}

type registerInput struct {
    Name     string `json:"name" binding:"required,min=2,max=100"`
    Email    string `json:"email" binding:"required,email,max=150"`
    Password string `json:"password" binding:"required,min=8,max=72"`
    Role     string `json:"role" binding:"required,oneof=admin staff"`
}

var validRoles = map[string]bool{"admin": true, "staff": true}

func (h *UserHandler) Register(c *gin.Context) {
    var in registerInput
    if !bindJSON(c, &in) {
        return
    }

    in.Name = strings.TrimSpace(sanitize.Text(in.Name))
    in.Email = strings.ToLower(strings.TrimSpace(in.Email))
    in.Role = strings.ToLower(strings.TrimSpace(in.Role))

    if in.Name == "" {
        fail(c, http.StatusUnprocessableEntity, "nama tidak boleh kosong")
        return
    }
    if !validRoles[in.Role] {
        fail(c, http.StatusUnprocessableEntity, "role harus admin atau staff")
        return
    }

    // bcrypt memotong input di 72 byte; tolak lebih awal agar tidak
    // ada password yang sebagian dibuang tanpa disadari.
    if len([]byte(in.Password)) > 72 {
        fail(c, http.StatusUnprocessableEntity, "panjang password maksimal 72 byte")
        return
    }

    hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
    if err != nil {
        fail(c, http.StatusInternalServerError, "gagal memproses password")
        return
    }

    res, err := h.DB.ExecContext(c.Request.Context(),
        `INSERT INTO users (name, email, password_hash, role) VALUES (?, ?, ?, ?)`,
        in.Name, in.Email, string(hash), in.Role)
    if err != nil {
        dbError(c, err) // 1062 = email sudah terdaftar
        return
    }
    id, _ := res.LastInsertId()

    c.JSON(http.StatusCreated, gin.H{"data": userRow{
        ID:        uint(id),
        Name:      in.Name,
        Email:     in.Email,
        Role:      in.Role,
        CreatedAt: time.Now().UTC(),
    }})
}

// Me mengembalikan profil pemilik token. Berguna untuk frontend yang
// perlu tahu role tanpa membongkar JWT di sisi klien.
func (h *UserHandler) Me(c *gin.Context) {
    uid, ok := c.Get("user_id")
    if !ok {
        fail(c, http.StatusUnauthorized, "token tidak valid")
        return
    }
    var u userRow
    err := h.DB.QueryRowContext(c.Request.Context(),
        `SELECT id, name, email, role, created_at FROM users WHERE id = ?`, uid).
        Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.CreatedAt)
    if errors.Is(err, sql.ErrNoRows) {
        fail(c, http.StatusNotFound, "user tidak ditemukan")
        return
    }
    if err != nil {
        dbError(c, err)
        return
    }
    c.JSON(http.StatusOK, gin.H{"data": u})
}
