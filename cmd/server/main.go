package main

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

	"furnilog/internal/config"
	"furnilog/internal/database"
	"furnilog/internal/geocode"
	"furnilog/internal/handlers"
	"furnilog/internal/middleware"
)

func main() {
	cfg := config.Load()

	db, err := database.Connect(cfg)
	if err != nil {
		log.Fatalf("gagal konek database: %v", err)
	}
	defer db.Close()

	// Tolak field JSON yang tidak dikenal (mencegah mass assignment).
	binding.EnableDecoderDisallowUnknownFields = true

	r := gin.Default()
	// Jangan percayai header X-Forwarded-For agar IP untuk rate limit tidak bisa dipalsukan.
	_ = r.SetTrustedProxies(nil)

	r.GET("/health", func(c *gin.Context) {
		if err := db.Ping(); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "db down"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})


	var geo geocode.Geocoder // tetap nil bila dimatikan lewat GEOCODE_ENABLED=false
	if cfg.GeocodeEnabled {
		geo = geocode.NewNominatim(cfg.GeocodeURL, cfg.GeocodeUA)
	}

	warehouses := &handlers.WarehouseHandler{DB: db, Geo: geo}
	stocks := &handlers.StockHandler{DB: db}
	orders := &handlers.OrderHandler{DB: db}
	authHandler := &handlers.AuthHandler{DB: db, JWTSecret: cfg.JWTSecret}

	// Halaman login dan endpoint autentikasi.
	r.StaticFile("/", "web/login.html")
	r.StaticFile("/dashboard", "web/dashboard.html")
	r.POST("/api/login", middleware.MaxBody(1<<20), middleware.RateLimit(5, 10), authHandler.Login)

	// Seluruh endpoint data hanya dapat diakses dengan JWT yang valid.
	api := r.Group("/api")
	api.Use(middleware.MaxBody(1<<20), middleware.RateLimit(10, 20), middleware.RequireAuth(cfg.JWTSecret))
	{
		api.GET("/warehouses", warehouses.List)
		api.POST("/warehouses", warehouses.Create)
		api.GET("/warehouses/:id", warehouses.Get)
		api.PUT("/warehouses/:id", warehouses.Update)
		api.DELETE("/warehouses/:id", warehouses.Delete)
		// Memanggil API eksternal, jadi dibatasi lebih ketat dari endpoint lain.
		api.POST("/warehouses/:id/geocode", middleware.RateLimit(0.5, 3), warehouses.Geocode)

		api.GET("/stocks", stocks.List)
		api.POST("/stocks", stocks.Create)
		api.GET("/stocks/:id", stocks.Get)
		api.PUT("/stocks/:id", stocks.Update)
		api.POST("/stocks/:id/adjust", stocks.Adjust)
		api.DELETE("/stocks/:id", stocks.Delete)

		api.POST("/orders", orders.Create)
		// api.GET("/orders", orders.List)       // belum ditulis
		// api.GET("/orders/:id", orders.Get)    // belum ditulis
		// api.PUT("/orders/:id", orders.Update) // belum ditulis
		api.DELETE("/orders/:id", orders.Delete)
	}

	log.Printf("Furnilog berjalan di :%s", cfg.Port)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatal(err)
	}
}
