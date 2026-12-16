package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	//"furnilog/internal/models"
)

type OrderHandler struct{ DB *sql.DB }

func parseOrderID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id tidak valid"})
		return 0, false
	}
	return id, true
}

type orderItemInput struct {
	ProductID uint `json:"product_id" binding:"required"`
	Quantity  int  `json:"quantity" binding:"required,gt=0"`
}

type createOrderInput struct {
	CustomerName string           `json:"customer_name" binding:"required,max=100"`
	Address      string           `json:"address" binding:"required,max=255"`
	Items        []orderItemInput `json:"items" binding:"required,min=1,dive"`
}

// Sementara dummy; nanti diganti ID dari token login.
func orderUserID(c *gin.Context) uint { return 1 }

func (h *OrderHandler) Create(c *gin.Context) {
	var in createOrderInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "input tidak valid", "details": err.Error()})
		return
	}
	
	tx, err := h.DB.BeginTx(c.Request.Context(), nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "terjadi kesalahan"})
		return
	}
	defer tx.Rollback()

	res, err := tx.Exec(
		`INSERT INTO orders (user_id, customer_name, address) 
		VALUES (?, ?, ?)`, 
		orderUserID(c), in.CustomerName, in.Address)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal membuat order"})
		return
	}
	orderID, err := res.LastInsertId()

	for _, it := range in.Items {
		var price float64
		err := tx.QueryRow(`SELECT price FROM products WHERE id = ?`, it.ProductID).Scan(&price)
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "produk tidak ditemukan", "product_id": it.ProductID})
			return
		}

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "terjadi kesalahan"})
			return
		}

		if _, err := tx.Exec( 
			"INSERT INTO order_items (order_id, product_id, quantity, unit_price) VALUES (?, ?, ?, ?)",
			orderID, it.ProductID, it.Quantity, price); 
			err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal menambahkan item order"})
			return 
			
		}
		
	}

	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal menyimpan order"})
		return
	}
	
	c.JSON(http.StatusCreated, gin.H{"id": orderID})
}

// DELETE /orders/:id
func (h *OrderHandler) Delete(c *gin.Context) {
	id, ok := parseOrderID(c)
	if !ok {
		return
	}

	res, err := h.DB.Exec(`DELETE FROM orders WHERE id = ?`, id)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal menghapus order"})
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "order tidak ditemukan"})
		return
	}

	c.Status(http.StatusNoContent)
}




var validOrderStatuses = map[string]bool{
	"pending" : true,
	"processed" : true,
	"shipped" : true,
	"done" : true,
	"cancelled" : true,
} 

type updateStatusInput struct {
	Status string `json:"status" binding:"required"`
}

type orderItemOutput struct {
	ProductID uint    `json:"product_id"`
	Quantity  int     `json:"quantity"`
	UnitPrice float64 `json:"unit_price"`
}

type orderOutput struct {
	ID           uint64            `json:"id"`
	UserID       uint              `json:"user_id"`
	CustomerName string            `json:"customer_name"`
	Address      string            `json:"address"`
	Status       string            `json:"status"`
	Total        float64           `json:"total"`
	Items        []orderItemOutput `json:"items"`
}

const OrderSelect = `SELECT o.id, o.user_id, o.customer_name, o.address, o.status, 
	COALESCE((SELECT SUM(quantity * unit_price) FROM order_items WHERE order_id = o.id), 0)
	FROM orders o`

func (h *OrderHandler) List(c *gin.Context) {
	rows, err := h.DB.QueryContext(c.Request.Context(), OrderSelect+ ` WHERE o.user_id = ? ORDER BY o.id DESC LIMIT 100`, orderUserID(c))

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal mengambil data order"})
		return
	}
	defer rows.Close()

	orders := []orderOutput{}
	for rows.Next() {
		var o orderOutput
		if err := rows.Scan(&o.ID, &o.UserID, &o.CustomerName, &o.Address, &o.Status, &o.Total); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal membaca order"})
			return
		}
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal membaca data order"})
		return
	}	
	
	c.JSON(http.StatusOK, orders)
}

func (h *OrderHandler) Get(c *gin.Context) {
	id, ok := parseOrderID(c)
	if !ok {
		return
	}

	var o orderOutput 
	err := h.DB.QueryRowContext(c.Request.Context(),
		OrderSelect+` WHERE o.id = ? AND o.user_id = ?`, id, orderUserID(c)).
		Scan(&o.ID, &o.UserID, &o.CustomerName, &o.Address, &o.Status, &o.Total)

	if errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "order tidak ditemukan"})
		return
	}

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Terjadi kesalahan"})
		return
	}

	rows, err := h.DB.QueryContext(c.Request.Context(),
		`SELECT product_id, quantity, unit_price FROM order_items WHERE order_id = ?`, id)

		if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal mengambil item order"})
		return
	}
	defer rows.Close()

	for rows.Next() {
		var it orderItemOutput
		if err := rows.Scan(&it.ProductID, &it.Quantity, &it.UnitPrice); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal membaca item order"})
			return
		}
		o.Items = append(o.Items, it)
	}

	if err := rows.Err(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal membaca item order"})
		return
	}

	c.JSON(http.StatusOK, o)
}

func (h *OrderHandler) UpdateStatus(c *gin.Context) {
	id, ok := parseOrderID(c)
	if !ok {
		return
	}

	var in updateStatusInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "input tidak valid", "details": err.Error()})
		return
	}

	if !validOrderStatuses[in.Status] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "status tidak valid"})
		return
	}

	var found uint64 	
	err := h.DB.QueryRowContext(c.Request.Context(),
		`SELECT id FROM orders WHERE id = ? AND user_id = ?`, id, orderUserID(c)).Scan(&found)

	if errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "order tidak ditemukan"})
		return
	}

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "terjadi kesalahan"})
		return
	}

	if _, err := h.DB.ExecContext(c.Request.Context(), `UPDATE orders SET status = ? 
		WHERE id = ?`, in.Status, id); err != nil { c.JSON(http.StatusInternalServerError, 
		gin.H{"error": "gagal memperbarui status"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"id" : id, "status" : in.Status})

}
