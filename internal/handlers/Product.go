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
        fail(c, http.StatusNotFound, "kategori tidak ditemukan")
        return
    }


    if n, _ := res.RowsAffected(); n == 0 {
        fail(c, http.StatusNotFound, "kategori tidak ditemukan")
        return
    }
    c.Status(http.StatusNoContent)
}

// ------------------------------------------------------------------- produk

type ProductHandler struct{ DB *sql.DB }

var skuPattern = regexp.MustCompile(`^[A-Z0-9-]{3,32}$`)

const productColumns = `
    p.id, p.category_id, COALESCE(c.name, ''), p.sku, p.name, p.price, p.created_at`

func (h *ProductHandler) List(c *gin.Context) {
    q := `SELECT ` + productColumns + `
        FROM products p
        LEFT JOIN categories c ON c.id = p.category_id
        WHERE 1 = 1`
    args := []any{}

    if cat := strings.TrimSpace(c.Query("category_id")); cat != "" {
        q += ` AND p.category_id = ?`
        args = append(args, cat)
    }
    if s := strings.TrimSpace(c.Query("search")); s != "" {
        q += ` AND (p.name LIKE ? OR p.sku LIKE ?)`
        like := "%" + sanitize.Text(s) + "%"
        args = append(args, like, like)
    }
    q += ` ORDER BY p.id DESC LIMIT 200`

    rows, err := h.DB.QueryContext(c.Request.Context(), q, args...)
    if err != nil {
        dbError(c, err)
        return
    }
    defer rows.Close()

    items := []models.Product{}
    for rows.Next() {
        var p models.Product
        if err := rows.Scan(&p.ID, &p.CategoryID, &p.CategoryName,
            &p.SKU, &p.Name, &p.Price, &p.CreatedAt); err != nil {
            dbError(c, err)
            return
        }
        items = append(items, p)
    }
    if err := rows.Err(); err != nil {
        dbError(c, err)
        return
    }
    c.JSON(http.StatusOK, gin.H{"data": items})
}

func (h *ProductHandler) Get(c *gin.Context) {
    id, ok := parseID(c)
    if !ok {
        return
    }
    var p models.Product
    err := h.DB.QueryRowContext(c.Request.Context(),
        `SELECT `+productColumns+`
         FROM products p
         LEFT JOIN categories c ON c.id = p.category_id
         WHERE p.id = ?`, id).
        Scan(&p.ID, &p.CategoryID, &p.CategoryName, &p.SKU, &p.Name, &p.Price, &p.CreatedAt)
    if errors.Is(err, sql.ErrNoRows) {
        fail(c, http.StatusNotFound, "produk tidak ditemukan")
        return
    }
    if err != nil {
        dbError(c, err)
        return
    }
    c.JSON(http.StatusOK, gin.H{"data": p})
}

type productInput struct {
    CategoryID uint    `json:"category_id" binding:"required"`
    SKU        string  `json:"sku" binding:"required,max=32"`
    Name       string  `json:"name" binding:"required,max=150"`
    Price      float64 `json:"price" binding:"gte=0"`
}

func (in *productInput) clean() string {
    in.SKU = strings.ToUpper(strings.TrimSpace(sanitize.Text(in.SKU)))
    in.Name = strings.TrimSpace(sanitize.Text(in.Name))
    if !skuPattern.MatchString(in.SKU) {
        return "sku hanya boleh huruf, angka, dan tanda hubung (3-32 karakter)"
    }
    if in.Name == "" {
        return "nama produk tidak boleh kosong"
    }
    if in.Price < 0 {
        return "harga tidak boleh negatif"
    }
    return ""
}

// categoryExists memastikan FK valid sebelum insert/update, supaya
// pengguna mendapat pesan 422 yang jelas alih-alih error FK dari MySQL.
func (h *ProductHandler) categoryExists(ctx context.Context, id uint) (bool, error) {
    var n uint64
    err := h.DB.QueryRowContext(ctx,
        `SELECT COUNT(*) FROM categories WHERE id = ?`, id).Scan(&n)
    return n > 0, err
}

func (h *ProductHandler) Create(c *gin.Context) {
    var in productInput
    if !bindJSON(c, &in) {
        return
    }
    if msg := in.clean(); msg != "" {
        fail(c, http.StatusUnprocessableEntity, msg)
        return
    }
    ok, err := h.categoryExists(c.Request.Context(), in.CategoryID)
    if err != nil {
        dbError(c, err)
        return
    }
    if !ok {
        fail(c, http.StatusUnprocessableEntity, "kategori tidak ditemukan")
        return
    }

    res, err := h.DB.ExecContext(c.Request.Context(),
        `INSERT INTO products (category_id, sku, name, price) VALUES (?, ?, ?, ?)`,
        in.CategoryID, in.SKU, in.Name, in.Price)
    if err != nil {
        dbError(c, err) // 1062 = SKU duplikat
        return
    }
    id, _ := res.LastInsertId()

    var p models.Product
    err = h.DB.QueryRowContext(c.Request.Context(),
        `SELECT `+productColumns+`
         FROM products p
         LEFT JOIN categories c ON c.id = p.category_id
         WHERE p.id = ?`, id).
        Scan(&p.ID, &p.CategoryID, &p.CategoryName, &p.SKU, &p.Name, &p.Price, &p.CreatedAt)
    if err != nil {
        dbError(c, err)
        return
    }
    c.JSON(http.StatusCreated, gin.H{"data": p})
}

func (h *ProductHandler) Update(c *gin.Context) {
    id, ok := parseID(c)
    if !ok {
        return
    }
    var in productInput
    if !bindJSON(c, &in) {
        return
    }
    if msg := in.clean(); msg != "" {
        fail(c, http.StatusUnprocessableEntity, msg)
        return
    }

    ctx := c.Request.Context()

    var found uint64
    if err := h.DB.QueryRowContext(ctx,
        `SELECT COUNT(*) FROM products WHERE id = ?`, id).Scan(&found); err != nil {
        dbError(c, err)
        return
    }
    if found == 0 {
        fail(c, http.StatusNotFound, "produk tidak ditemukan")
        return
    }

    ok, err := h.categoryExists(ctx, in.CategoryID)
    if err != nil {
        dbError(c, err)
        return
    }
    if !ok {
        fail(c, http.StatusUnprocessableEntity, "kategori tidak ditemukan")
        return
    }

    if _, err := h.DB.ExecContext(ctx,
        `UPDATE products SET category_id = ?, sku = ?, name = ?, price = ? WHERE id = ?`,
        in.CategoryID, in.SKU, in.Name, in.Price, id); err != nil {
        dbError(c, err)
        return
    }

    var p models.Product
    err = h.DB.QueryRowContext(ctx,
        `SELECT `+productColumns+`
         FROM products p
         LEFT JOIN categories c ON c.id = p.category_id
         WHERE p.id = ?`, id).
        Scan(&p.ID, &p.CategoryID, &p.CategoryName, &p.SKU, &p.Name, &p.Price, &p.CreatedAt)
    if err != nil {
        dbError(c, err)
        return
    }
    c.JSON(http.StatusOK, gin.H{"data": p})
}

func (h *ProductHandler) Delete(c *gin.Context) {
    id, ok := parseID(c)
    if !ok {
        return
    }
    res, err := h.DB.ExecContext(c.Request.Context(), `DELETE FROM products WHERE id = ?`, id)
    if err != nil {
        dbError(c, err) // 1451 = produk masih dipakai order_items / stocks
        return
    }
    if n, _ := res.RowsAffected(); n == 0 {
        fail(c, http.StatusNotFound, "produk tidak ditemukan")
        return
    }
    c.Status(http.StatusNoContent)
}
