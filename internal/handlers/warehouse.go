package handlers

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"furnilog/internal/models"
	"furnilog/internal/sanitize"
)

type WarehouseHandler struct {
	DB *sql.DB
}

type warehouseInput struct {
	Name      string   `json:"name" binding:"required,max=100"`
	Address   string   `json:"address" binding:"required,max=255"`
	Latitude  *float64 `json:"latitude" binding:"omitempty,gte=-90,lte=90"`
	Longitude *float64 `json:"longitude" binding:"omitempty,gte=-180,lte=180"`
}

// clean menyanitasi input dan memastikan field wajib tidak kosong setelahnya.
func (in *warehouseInput) clean() bool {
	in.Name = sanitize.Text(in.Name)
	in.Address = sanitize.Text(in.Address)
	if (in.Latitude == nil) != (in.Longitude == nil) {
		return false // koordinat harus diisi berpasangan
	}
	return in.Name != "" && in.Address != ""
}

func (h *WarehouseHandler) get(ctx context.Context, id uint64) (*models.Warehouse, error) {
	var w models.Warehouse
	err := h.DB.QueryRowContext(ctx,
		`SELECT id, name, address, latitude, longitude FROM warehouses WHERE id = ?`, id).
		Scan(&w.ID, &w.Name, &w.Address, &w.Latitude, &w.Longitude)
	if err != nil {
		return nil, err
	}
	return &w, nil
}

func (h *WarehouseHandler) List(c *gin.Context) {
	page, limit, offset := pagination(c)

	where, args := "", []any{}
	if q := sanitize.Text(c.Query("q")); q != "" {
		like := "%" + sanitize.EscapeLike(q) + "%"
		where = ` WHERE name LIKE ? OR address LIKE ?`
		args = append(args, like, like)
	}

	var total int
	if err := h.DB.QueryRowContext(c.Request.Context(),
		`SELECT COUNT(*) FROM warehouses`+where, args...).Scan(&total); err != nil {
		dbError(c, err)
		return
	}

	rows, err := h.DB.QueryContext(c.Request.Context(),
		`SELECT id, name, address, latitude, longitude FROM warehouses`+where+
			` ORDER BY id LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		dbError(c, err)
		return
	}
	defer rows.Close()

	items := []models.Warehouse{}
	for rows.Next() {
		var w models.Warehouse
		if err := rows.Scan(&w.ID, &w.Name, &w.Address, &w.Latitude, &w.Longitude); err != nil {
			dbError(c, err)
			return
		}
		items = append(items, w)
	}
	if err := rows.Err(); err != nil {
		dbError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items, "page": page, "limit": limit, "total": total})
}

func (h *WarehouseHandler) Get(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	w, err := h.get(c.Request.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		fail(c, http.StatusNotFound, "gudang tidak ditemukan")
		return
	}
	if err != nil {
		dbError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": w})
}

func (h *WarehouseHandler) Create(c *gin.Context) {
	var in warehouseInput
	if !bindJSON(c, &in) {
		return
	}
	if !in.clean() {
		fail(c, http.StatusUnprocessableEntity, "nama/alamat tidak boleh kosong dan koordinat harus lengkap (latitude dan longitude)")
		return
	}
	res, err := h.DB.ExecContext(c.Request.Context(),
		`INSERT INTO warehouses (name, address, latitude, longitude) VALUES (?, ?, ?, ?)`,
		in.Name, in.Address, in.Latitude, in.Longitude)
	if err != nil {
		dbError(c, err)
		return
	}
	id, _ := res.LastInsertId()
	w, err := h.get(c.Request.Context(), uint64(id))
	if err != nil {
		dbError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": w})
}

func (h *WarehouseHandler) Update(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var in warehouseInput
	if !bindJSON(c, &in) {
		return
	}
	if !in.clean() {
		fail(c, http.StatusUnprocessableEntity, "nama/alamat tidak boleh kosong dan koordinat harus lengkap (latitude dan longitude)")
		return
	}
	if _, err := h.DB.ExecContext(c.Request.Context(),
		`UPDATE warehouses SET name = ?, address = ?, latitude = ?, longitude = ? WHERE id = ?`,
		in.Name, in.Address, in.Latitude, in.Longitude, id); err != nil {
		dbError(c, err)
		return
	}
	// RowsAffected = 0 bisa berarti data tidak berubah, jadi cek keberadaan lewat SELECT.
	w, err := h.get(c.Request.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		fail(c, http.StatusNotFound, "gudang tidak ditemukan")
		return
	}
	if err != nil {
		dbError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": w})
}

func (h *WarehouseHandler) Delete(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	res, err := h.DB.ExecContext(c.Request.Context(), `DELETE FROM warehouses WHERE id = ?`, id)
	if err != nil {
		dbError(c, err) // 1451 jika gudang masih punya stok
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		fail(c, http.StatusNotFound, "gudang tidak ditemukan")
		return
	}
	c.Status(http.StatusNoContent)
}
