package models

type Warehouse struct {
	ID        uint     `json:"id"`
	Name      string   `json:"name"`
	Address   string   `json:"address"`
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}

// Stock adalah stok satu produk di satu gudang, lengkap dengan nama
// gudang dan info produk untuk ditampilkan.
type Stock struct {
	ID            uint   `json:"id"`
	WarehouseID   uint   `json:"warehouse_id"`
	WarehouseName string `json:"warehouse_name"`
	ProductID     uint   `json:"product_id"`
	ProductSKU    string `json:"product_sku"`
	ProductName   string `json:"product_name"`
	Quantity      int    `json:"quantity"`
}
