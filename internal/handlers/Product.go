package handlers

import (
    "context"
    "database/sql"
    "errors"
    "net/http"
    "regexp"
    "strings"

    "github.com/gin-gonic/gin"

    "furnilog/internal/models"
    "furnilog/internal/sanitize"
)

// ------------------------------------------------------------------ kategori

type CategoryHandler struct{ DB *sql.DB }

func (h *CategoryHandler) List(c *gin.Context) {
    rows, err := h.DB.QueryContext(c.Request.Context(),
        `SELECT id, name FROM categories ORDER BY name`)
    if err != nil {
        dbError(c, err)
        return
    }
    defer rows.Close()

    items := []models.Category{}
    for rows.Next() {
        var k models.Category
        if err := rows.Scan(&k.ID, &k.Name); err != nil {
            dbError(c, err)
            return
        }
        items = append(items, k)
    }
    if err := rows.Err(); err != nil {
        dbError(c, err)
        return
    }
    c.JSON(http.StatusOK, gin.H{"data": items})
}

type categoryInput struct {
    Name string `json:"name" binding:"required,max=100"`
}

func (in *categoryInput) clean() bool {
    in.Name = sanitize.Text(in.Name)
    return in.Name != ""
}

func (h *CategoryHandler) Create(c *gin.Context) {
    var in categoryInput
    if !bindJSON(c, &in) {
        return
    }
    if !in.clean() {
        fail(c, http.StatusUnprocessableEntity, "nama kategori tidak boleh kosong")
        return
    }
    res, err := h.DB.ExecContext(c.Request.Context(),
        `INSERT INTO categories (name) VALUES (?)`, in.Name)
    if err != nil {
        dbError(c, err) // 1062 bila nama sudah ada
        return
    }
    id, _ := res.LastInsertId()
    c.JSON(http.StatusCreated, gin.H{"data": models.Category{ID: uint(id), Name: in.Name}})
}

func (h *CategoryHandler) Update(c *gin.Context) {
    id, ok := parseID(c)
    if !ok {
        return
    }
    var in categoryInput
    if !bindJSON(c, &in) {
        return
    }
    if !in.clean() {
        fail(c, http.StatusUnprocessableEntity, "nama kategori tidak boleh kosong")
        return
    }

    // Cek eksistensi dulu: MySQL melaporkan RowsAffected=0 juga ketika
    // nilai yang di-update sama persis, sehingga 404 jadi ambigu.
    var found uint64
    err := h.DB.QueryRowContext(c.Request.Context(),
        `SELECT id FROM categories WHERE id = ?`, id).Scan(&found)
    if errors.Is(err, sql.ErrNoRows) {
        fail(c, http.StatusNotFound, "kategori tidak ditemukan")
        return
    }
    if err != nil {
        dbError(c, err)
        return
    }

    if _, err := h.DB.ExecContext(c.Request.Context(),
        `UPDATE categories SET name = ? WHERE id = ?`, in.Name, id); err != nil {
        dbError(c, err)
        return
    }
    c.JSON(http.StatusOK, gin.H{"data": models.Category{ID: uint(id), Name: in.Name}})
}

func (h *CategoryHandler) Delete(c *gin.Context) {
    id, ok := parseID(c)
    if !ok {
        return
    }
    res, err := h.DB.ExecContext(c.Request.Context(), `DELETE FROM categories WHERE id = ?`, id)
    if err != nil {
        dbError(c, err) // 1451 bila masih dipakai produk
        return
    }
    if n, _ := res.RowsAffected(); n == 0 {
        fail(c, http.StatusNotFound, "kategori tidak ditem
