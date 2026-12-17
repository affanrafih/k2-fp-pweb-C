package middleware

import (
	"furnilog/internal/auth"
	"github.com/gin-gonic/gin"
	"net/http"
	"strings"
)

func RequireAuth(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := strings.TrimSpace(c.GetHeader("Authorization"))
		parts := strings.SplitN(header, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "silakan login terlebih dahulu"})
			return
		}
		claims, err := auth.ParseToken(parts[1], secret)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "sesi tidak valid atau telah berakhir"})
			return
		}
		c.Set("user_id", claims.UserID)
		c.Set("user_name", claims.Name)
		c.Set("user_role", claims.Role)
		c.Next()
	}
}

// RequireRole membatasi endpoint ke role tertentu.
// Harus dipasang SETELAH RequireAuth.
func RequireRole(roles ...string) gin.HandlerFunc {
    allowed := make(map[string]bool, len(roles))
    for _, r := range roles {
        allowed[r] = true
    }
    return func(c *gin.Context) {
        // Get + type assertion aman: jangan MustGet, karena klaim role
        // bisa tidak ada pada token lama dan itu akan panic.
        raw, exists := c.Get("role")
        role, ok := raw.(string)
        if !exists || !ok || role == "" {
            c.AbortWithStatusJSON(http.StatusUnauthorized,
                gin.H{"error": "token tidak memuat role"})
            return
        }
        if !allowed[role] {
            c.AbortWithStatusJSON(http.StatusForbidden,
                gin.H{"error": "role " + role + " tidak punya akses ke endpoint ini"})
            return
        }
        c.Next()
    }


	}
}
