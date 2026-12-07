package handlers

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"furnilog/internal/models"
)

type StockHandler struct {
	DB *sql.DB
}

const stockSelect = `
SELECT s.id, s.warehouse_id, w.name, s.product_id, p.sku, p.name, s.quantity
FROM stocks s
JOIN warehouses w ON w.id = s.warehouse_id
JOIN products   p ON p.id = s.product_id`

func scanStock(sc interface{ Scan(...any) error }) (models.Stock, error) {
	var s models.Stock
	err := sc.Scan(&s.ID, &s.WarehouseID, &s.WarehouseName, &s.ProductID, &s.ProductSKU, &s.ProductName, &s.Quantity)
	return s, err
}

func (h *StockHandler) get(ctx context.Context, id uint64) (*models.Stock, error) {
	s, err := scanStock(h.DB.QueryRowContext(ctx, stockSelect+` WHERE s.id = ?`, id))
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// List mendukung filter ?warehouse_id= dan ?product_id= serta pagination.
func (h *StockHandler) List(c *gin.Context) {
	page, limit, offset := pagination(c)
	whID, ok := optionalID(c, "warehouse_id")
	if !ok {
		return
	}
	prID, ok := optionalID(c, "product_id")
	if !ok {
		return
	}

	where, args := " WHERE 1=1", []any{}
	if whID != 0 {
		where += " AND s.warehouse_id = ?"
		args = append(args, whID)
	}
	if prID != 0 {
		where += " AND s.product_id = ?"
		args = append(args, prID)
	}

	var total int
	if err := h.DB.QueryRowContext(c.Request.Context(),
		`SELECT COUNT(*) FROM stocks s`+where, args...).Scan(&total); err != nil {
		dbError(c, err)
		return
	}

	rows, err := h.DB.QueryContext(c.Request.Context(),
		stockSelect+where+` ORDER BY s.id LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		dbError(c, err)
		return
	}
	defer rows.Close()

	items := []models.Stock{}
	for rows.Next() {
		s, err := scanStock(rows)
		if err != nil {
			dbError(c, err)
			return
		}
		items = append(items, s)
	}
	if err := rows.Err(); err != nil {
		dbError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items, "page": page, "limit": limit, "total": total})
}

func (h *StockHandler) Get(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	s, err := h.get(c.Request.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		fail(c, http.StatusNotFound, "stok tidak ditemukan")
		return
	}
	if err != nil {
		dbError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": s})
}

type stockCreateInput struct {
	WarehouseID uint `json:"warehouse_id" binding:"required"`
	ProductID   uint `json:"product_id" binding:"required"`
	Quantity    *int `json:"quantity" binding:"required,gte=0,lte=1000000"`
}

// Create mencatat stok baru. Pasangan (gudang, produk) hanya boleh satu;
// duplikat ditolak dengan 409.
func (h *StockHandler) Create(c *gin.Context) {
	var in stockCreateInput
	if !bindJSON(c, &in) {
		return
	}
	res, err := h.DB.ExecContext(c.Request.Context(),
		`INSERT INTO stocks (warehouse_id, product_id, quantity) VALUES (?, ?, ?)`,
		in.WarehouseID, in.ProductID, *in.Quantity)
	if err != nil {
		dbError(c, err)
		return
	}
	id, _ := res.LastInsertId()
	s, err := h.get(c.Request.Context(), uint64(id))
	if err != nil {
		dbError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": s})
}

type stockUpdateInput struct {
	Quantity *int `json:"quantity" binding:"required,gte=0,lte=1000000"`
}

// Update mengatur jumlah stok ke nilai tertentu (stock opname).
func (h *StockHandler) Update(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var in stockUpdateInput
	if !bindJSON(c, &in) {
		return
	}
	if _, err := h.DB.ExecContext(c.Request.Context(),
		`UPDATE stocks SET quantity = ? WHERE id = ?`, *in.Quantity, id); err != nil {
		dbError(c, err)
		return
	}
	s, err := h.get(c.Request.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		fail(c, http.StatusNotFound, "stok tidak ditemukan")
		return
	}
	if err != nil {
		dbError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": s})
}

type stockAdjustInput struct {
	Delta *int `json:"delta" binding:"required,gte=-1000000,lte=1000000"`
}

// Adjust menambah (delta positif) atau mengurangi (delta negatif) stok secara
// atomik. Pengurangan yang membuat stok negatif ditolak, dan karena dilakukan
// dalam satu UPDATE, aman terhadap request yang berjalan bersamaan.
func (h *StockHandler) Adjust(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var in stockAdjustInput
	if !bindJSON(c, &in) {
		return
	}
	if *in.Delta == 0 {
		fail(c, http.StatusUnprocessableEntity, "delta tidak boleh 0")
		return
	}
	res, err := h.DB.ExecContext(c.Request.Context(),
		`UPDATE stocks SET quantity = quantity + ? WHERE id = ? AND quantity + ? >= 0`,
		*in.Delta, id, *in.Delta)
	if err != nil {
		dbError(c, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		// Tidak ada baris berubah: stok tidak ada, atau hasilnya akan negatif.
		if _, err := h.get(c.Request.Context(), id); errors.Is(err, sql.ErrNoRows) {
			fail(c, http.StatusNotFound, "stok tidak ditemukan")
			return
		}
		fail(c, http.StatusConflict, "stok tidak mencukupi")
		return
	}
	s, err := h.get(c.Request.Context(), id)
	if err != nil {
		dbError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": s})
}

func (h *StockHandler) Delete(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.DB.ExecContext(c.Request.Context(), `DELETE FROM stocks WHERE id = ?`, id)
	if err != nil {
		dbError(c, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		fail(c, http.StatusNotFound, "stok tidak ditemukan")
		return
	}
	c.Status(http.StatusNoContent)
}
