package handlers

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"furnilog/internal/geocode"
	"furnilog/internal/models"
	"furnilog/internal/sanitize"
)

const geoTimeout = 6 * time.Second

type WarehouseHandler struct {
	DB  *sql.DB
	Geo geocode.Geocoder // nil = geocoding dimatikan
}

type warehouseInput struct {
	Name      string   `json:"name" binding:"required,max=100"`
	Address   string   `json:"address" binding:"required,max=255"`
	Latitude  *float64 `json:"latitude" binding:"omitempty,gte=-90,lte=90"`
	Longitude *float64 `json:"longitude" binding:"omitempty,gte=-180,lte=180"`
}

const errInput = "nama/alamat tidak boleh kosong dan koordinat harus lengkap (latitude dan longitude)"

// clean menyanitasi input dan memastikan field wajib tidak kosong setelahnya.
func (in *warehouseInput) clean() bool {
	in.Name = sanitize.Text(in.Name)
	in.Address = sanitize.Text(in.Address)
	if (in.Latitude == nil) != (in.Longitude == nil) {
		return false // koordinat harus diisi berpasangan
	}
	return in.Name != "" && in.Address != ""
}

// fillCoords mencari koordinat dari alamat bila user tidak mengisinya.
// Kegagalan geocoding tidak menggagalkan penyimpanan; hasilnya berupa
// peringatan yang dikirim ke klien.
func (h *WarehouseHandler) fillCoords(ctx context.Context, in *warehouseInput) (warning string) {
	if in.Latitude != nil || h.Geo == nil {
		return ""
	}
	gctx, cancel := context.WithTimeout(ctx, geoTimeout)
	defer cancel()
	lat, lng, err := h.Geo.Lookup(gctx, in.Address)
	switch {
	case err == nil:
		in.Latitude, in.Longitude = &lat, &lng
		return ""
	case errors.Is(err, geocode.ErrNotFound):
		return "gudang disimpan, tetapi koordinat tidak ditemukan dari alamat tersebut"
	default:
		log.Printf("geocode error: %v", err)
		return "gudang disimpan, tetapi layanan koordinat sedang tidak tersedia"
	}
}

func respondWarehouse(c *gin.Context, status int, w *models.Warehouse, warning string) {
	body := gin.H{"data": w}
	if warning != "" {
		body["warning"] = warning
	}
	c.JSON(status, body)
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

// Create menyimpan gudang baru. Bila latitude/longitude tidak diisi,
// koordinat dicari otomatis dari alamat.
func (h *WarehouseHandler) Create(c *gin.Context) {
	var in warehouseInput
	if !bindJSON(c, &in) {
		return
	}
	if !in.clean() {
		fail(c, http.StatusUnprocessableEntity, errInput)
		return
	}
	warning := h.fillCoords(c.Request.Context(), &in)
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
	respondWarehouse(c, http.StatusCreated, w, warning)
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
		fail(c, http.StatusUnprocessableEntity, errInput)
		return
	}
	// Pastikan gudangnya ada dulu supaya tidak memanggil API eksternal percuma.
	if _, err := h.get(c.Request.Context(), id); errors.Is(err, sql.ErrNoRows) {
		fail(c, http.StatusNotFound, "gudang tidak ditemukan")
		return
	} else if err != nil {
		dbError(c, err)
		return
	}
	warning := h.fillCoords(c.Request.Context(), &in)
	if _, err := h.DB.ExecContext(c.Request.Context(),
		`UPDATE warehouses SET name = ?, address = ?, latitude = ?, longitude = ? WHERE id = ?`,
		in.Name, in.Address, in.Latitude, in.Longitude, id); err != nil {
		dbError(c, err)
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
	respondWarehouse(c, http.StatusOK, w, warning)
}

// Geocode mencari ulang koordinat gudang dari alamatnya yang tersimpan.
func (h *WarehouseHandler) Geocode(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if h.Geo == nil {
		fail(c, http.StatusServiceUnavailable, "geocoding dimatikan")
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

	gctx, cancel := context.WithTimeout(c.Request.Context(), geoTimeout)
	defer cancel()
	lat, lng, err := h.Geo.Lookup(gctx, w.Address)
	if errors.Is(err, geocode.ErrNotFound) {
		fail(c, http.StatusUnprocessableEntity, "koordinat tidak ditemukan dari alamat tersebut")
		return
	}
	if err != nil {
		log.Printf("geocode error: %v", err)
		fail(c, http.StatusBadGateway, "layanan koordinat sedang tidak tersedia")
		return
	}
	if _, err := h.DB.ExecContext(c.Request.Context(),
		`UPDATE warehouses SET latitude = ?, longitude = ? WHERE id = ?`, lat, lng, id); err != nil {
		dbError(c, err)
		return
	}
	w.Latitude, w.Longitude = &lat, &lng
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
