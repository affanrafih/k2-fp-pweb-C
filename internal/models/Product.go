package models

import "time"

type Category struct {
    ID   uint   `json:"id"`
    Name string `json:"name"`
}

type Product struct {
    ID           uint      `json:"id"`
    CategoryID   uint      `json:"category_id"`
    CategoryName string    `json:"category_name"`
    SKU          string    `json:"sku"`
    Name         string    `json:"name"`
    Price        float64   `json:"price"`
    CreatedAt    time.Time `json:"created_at"`
}
