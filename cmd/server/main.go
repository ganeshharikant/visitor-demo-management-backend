package main

import (
	"database/sql"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"
	_ "github.com/mattn/go-sqlite3"
	"visitor-demo-management-backend/internal/api"
	"visitor-demo-management-backend/internal/mailer"
	"visitor-demo-management-backend/internal/store"
)

func main() {
	dbPath := env("DATABASE_PATH", "./data/vdms.db")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(env("UPLOAD_DIR", "./uploads"), 0755); err != nil {
		log.Fatal(err)
	}
	db, err := sql.Open("sqlite3", dbPath+"?_foreign_keys=on&_busy_timeout=5000")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := store.Migrate(db); err != nil {
		log.Fatal(err)
	}
	mail := mailer.New()
	h := api.New(db, mail, env("UPLOAD_DIR", "./uploads"))
	r := chi.NewRouter()
	r.Use(cors.Handler(cors.Options{AllowedOrigins: []string{env("FRONTEND_ORIGIN", "http://localhost:3000")}, AllowedMethods: []string{"GET", "POST", "OPTIONS"}, AllowedHeaders: []string{"Accept", "Content-Type"}, MaxAge: 300}))
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})
	r.Route("/api/v1", func(r chi.Router) { h.Routes(r) })
	r.Handle("/uploads/*", http.StripPrefix("/uploads/", http.FileServer(http.Dir(env("UPLOAD_DIR", "./uploads")))))
	s := &http.Server{Addr: ":" + env("PORT", "8080"), Handler: r, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("VDMS backend listening on %s", s.Addr)
	if err := s.ListenAndServe(); err != nil && !strings.Contains(err.Error(), "Server closed") {
		log.Fatal(err)
	}
}
func env(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}
