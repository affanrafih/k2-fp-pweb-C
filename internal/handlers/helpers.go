package handlers

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/go-sql-driver/mysql"
)

// bindJSON membaca body JSON dan memvalidasinya. Mengembalikan false
// (dan sudah menulis respons error) bila input tidak valid.
func bindJSON(c *gin.Context, dst any) bool {
	err := c.ShouldBindJSON(dst)
	if err == nil {
		return true
	}
	var verrs validator.ValidationErrors
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "body terlalu besar"})
	case errors.As(err, &verrs):
		details := make([]gin.H, 0, len(verrs))
		for _, fe := range verrs {
			details = append(details, gin.H{"field": fe.Field(), "rule": fe.Tag()})
		}
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "input tidak valid", "details": details})
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "body JSON tidak valid"})
	}
	return false
}

func fail(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{"error": msg})
}

// dbError menerjemahkan error database ke respons HTTP. Detail error
// internal hanya dicatat di log, tidak dikirim ke klien.
func dbError(c *gin.Context, err error) {
	var me *mysql.MySQLError
	if errors.As(err, &me) {
		switch me.Number {
		case 1062:
			fail(c, http.StatusConflict, "data sudah ada")
			return
		case 1451:
			fail(c, http.StatusConflict, "data masih dipakai oleh data lain")
			return
		case 1452:
			fail(c, http.StatusUnprocessableEntity, "gudang atau produk tidak ditemukan")
			return
		}
	}
	log.Printf("db error: %v", err)
	fail(c, http.StatusInternalServerError, "terjadi kesalahan pada server")
}

func parseID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		fail(c, http.StatusBadRequest, "id tidak valid")
		return 0, false
	}
	return id, true
}

// optionalID membaca query param bertipe id; 0 berarti tidak diisi.
func optionalID(c *gin.Context, key string) (uint64, bool) {
	s := c.Query(key)
	if s == "" {
		return 0, true
	}
	id, err := strconv.ParseUint(s, 10, 32)
	if err != nil || id == 0 {
		fail(c, http.StatusBadRequest, key+" tidak valid")
		return 0, false
	}
	return id, true
}

// pagination membaca ?page= dan ?limit= (limit maksimum 100).
func pagination(c *gin.Context) (page, limit, offset int) {
	page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ = strconv.Atoi(c.DefaultQuery("limit", "20"))
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return page, limit, (page - 1) * limit
}
