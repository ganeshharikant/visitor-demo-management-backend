package context

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"visitor-demo-management-backend/config"
)

var (
	DB  *sql.DB
	Cfg *config.Config
)

// SetDBClient stores the shared MySQL connection pool.
func SetDBClient(db *sql.DB) {
	DB = db
}

// SetConfig stores the shared application configuration.
func SetConfig(c *config.Config) {
	Cfg = c
}

// JSON writes a JSON response with the given HTTP status code.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// ErrorMessage writes a standardized JSON error payload.
func ErrorMessage(w http.ResponseWriter, msg string, status int) {
	JSON(w, status, map[string]string{"error": msg})
}
