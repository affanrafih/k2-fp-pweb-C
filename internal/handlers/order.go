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
