package models

import "time"

type OrderItem struct {
	ID        uint    `json:"id"`
	OrderID   uint    `json:"order_id"`
	ProductID uint    `json:"product_id"`
	Quantity  int     `json:"quantity"`
	UnitPrice float64 `json:"unit_price"`
}

type Order struct {
	ID           uint        `json:"id"`
	UserID       uint        `json:"user_id"`
	CustomerName string      `json:"customer_name"`
	Address      string      `json:"address"`
	ShippingCost float64     `json:"shipping_cost"`
	Status       string      `json:"status"`
	CreatedAt    time.Time   `json:"created_at"`
	Items        []OrderItem `json:"items"`
	Total        float64     `json:"total"`
}