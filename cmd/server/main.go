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

    // ---------------------------------------------------------------- handler
    warehouses := &handlers.WarehouseHandler{DB: db, Geo: geo}
    stocks := &handlers.StockHandler{DB: db}
    orders := &handlers.OrderHandler{DB: db}
    authHandler := &handlers.AuthHandler{DB: db, JWTSecret: cfg.JWTSecret}
    products := &handlers.ProductHandler{DB: db}
    categories := &handlers.CategoryHandler{DB: db}
    users := &handlers.UserHandler{DB: db, JWTSecret: cfg.JWTSecret}

    // ----------------------------------------------------------------- halaman
    r.StaticFile("/", "web/login.html")
    r.StaticFile("/dashboard", "web/dashboard.html")
    r.StaticFile("/products", "web/products.html")
    r.StaticFile("/warehouses", "web/warehouses.html")

    // -------------------------------------------------------- endpoint publik
    // Login sengaja di luar grup /api yang ber-RequireAuth, kalau tidak
    // endpoint ini butuh token dan tidak ada yang bisa masuk.
    r.POST("/api/login", middleware.MaxBody(1<<20), middleware.RateLimit(5, 10), authHandler.Login)

    // ------------------------------------------------- seluruh endpoint data
    // Semua route di bawah ini hanya dapat diakses dengan JWT yang valid.
    api := r.Group("/api")
    api.Use(middleware.MaxBody(1<<20), middleware.RateLimit(10, 20), middleware.RequireAuth(cfg.JWTSecret))
    {
        // Profil pemilik token — dipakai frontend untuk tahu role tanpa
        // membongkar JWT di sisi klien.
        api.GET("/me", users.Me)

        // ------------------------------------------------------------- gudang
        api.GET("/warehouses", warehouses.List)
        api.POST("/warehouses", warehouses.Create)
        api.GET("/warehouses/:id", warehouses.Get)
        api.PUT("/warehouses/:id", warehouses.Update)
        api.DELETE("/warehouses/:id", warehouses.Delete)
        // Memanggil API eksternal, jadi dibatasi lebih ketat dari endpoint lain.
        api.POST("/warehouses/:id/geocode", middleware.RateLimit(0.5, 3), warehouses.Geocode)

        // --------------------------------------------------------------- stok
        api.GET("/stocks", stocks.List)
        api.POST("/stocks", stocks.Create)
        api.GET("/stocks/:id", stocks.Get)
        api.PUT("/stocks/:id", stocks.Update)
        api.POST("/stocks/:id/adjust", stocks.Adjust)
        api.DELETE("/stocks/:id", stocks.Delete)

        // ------------------------------------------------------------ pesanan
        api.POST("/orders", orders.Create)
        api.GET("/orders", orders.List)
        api.GET("/orders/:id", orders.Get)
        api.PUT("/orders/:id", orders.UpdateStatus)
        api.DELETE("/orders/:id", orders.Delete)

        // ------------------------------------------- kategori & produk (baca)
        // Semua role yang sudah login boleh membaca katalog.
        api.GET("/categories", categories.List)
        api.GET("/products", products.List)
        api.GET("/products/:id", products.Get)

        // -------------------------------------------------------- khusus admin
        // RequireRole harus dipasang SETELAH RequireAuth — grup api sudah
        // mewarisi RequireAuth, jadi urutannya benar.
        admin := api.Group("")
        admin.Use(middleware.RequireRole("admin"))
        {
            admin.POST("/categories", categories.Create)
            admin.PUT("/categories/:id", categories.Update)
            admin.DELETE("/categories/:id", categories.Delete)

            admin.POST("/products", products.Create)
            admin.PUT("/products/:id", products.Update)
            admin.DELETE("/products/:id", products.Delete)

            admin.GET("/users", users.List)
            admin.POST("/users", users.Register)
        }
    }

    log.Printf("Furnilog berjalan di :%s", cfg.Port)
    if err := r.Run(":" + cfg.Port); err != nil {
        log.Fatal(err)
    }
}
