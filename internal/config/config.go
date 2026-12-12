package config

import "os"

type Config struct {
	Port      string
	DBUser    string
	DBPass    string
	DBHost    string
	DBPort    string
	DBName    string
	JWTSecret string

	GeocodeEnabled bool
	GeocodeURL     string
	GeocodeUA      string
}

func get(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// Load membaca konfigurasi dari environment variable.
func Load() Config {
	return Config{
		Port:      get("APP_PORT", "8080"),
		DBUser:    get("DB_USER", "root"),
		DBPass:    get("DB_PASS", ""),
		DBHost:    get("DB_HOST", "127.0.0.1"),
		DBPort:    get("DB_PORT", "3306"),
		DBName:    get("DB_NAME", "furnilog"),
		JWTSecret: get("JWT_SECRET", ""),

		GeocodeEnabled: get("GEOCODE_ENABLED", "true") != "false",
		GeocodeURL:     get("GEOCODE_URL", "https://nominatim.openstreetmap.org"),
		GeocodeUA:      get("GEOCODE_USER_AGENT", "Furnilog/1.0 (tugas kuliah Pemrograman Web)"),
	}
}
