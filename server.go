package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	mysqlDriver "github.com/go-sql-driver/mysql"
	"visitor-demo-management-backend/api"
	"visitor-demo-management-backend/config"
	c "visitor-demo-management-backend/context"
	"visitor-demo-management-backend/utils/database"
	"visitor-demo-management-backend/utils/storage"
)

type Server struct {
	cfg        *config.Config
	DB         *sql.DB
	Router     *chi.Mux
	httpServer *http.Server
	images     *storage.Images
}

func NewServer() *Server {
	return &Server{
		cfg:    config.New(),
		Router: chi.NewRouter(),
	}
}

func (s *Server) newDatabase() {
	if s.cfg.Database.Driver != "mysql" {
		log.Fatalf("unsupported DB_DRIVER %q; this backend requires mysql", s.cfg.Database.Driver)
	}
	if s.cfg.Database.Name == "" || s.cfg.Database.User == "" || s.cfg.Database.Pass == "" {
		log.Fatal("database configuration is incomplete: set DB_NAME, DB_USER, and DB_PASS in the process environment or .env file")
	}
	if err := os.MkdirAll(s.cfg.Api.UploadDir, 0755); err != nil {
		log.Fatal(err)
	}

	dbName := strings.TrimSpace(s.cfg.Database.Name)
	if dbName == "" {
		log.Fatal("DB_NAME must not be empty")
	}
	dbConfig := mysqlDriver.Config{
		User:      s.cfg.Database.User,
		Passwd:    s.cfg.Database.Pass,
		Net:       "tcp",
		Addr:      net.JoinHostPort(s.cfg.Database.Host, s.cfg.Database.Port),
		DBName:    dbName,
		ParseTime: true,
		Params:    map[string]string{"charset": "utf8mb4"},
	}
	switch strings.ToLower(strings.TrimSpace(s.cfg.Database.SSLMode)) {
	case "", "disable", "disabled", "false", "nossl", "no-ssl", "no_ssl":
	case "require", "required", "true":
		dbConfig.TLSConfig = "true"
	case "preferred", "skip-verify":
		dbConfig.TLSConfig = strings.ToLower(strings.TrimSpace(s.cfg.Database.SSLMode))
	default:
		log.Fatalf("unsupported DB_SSL_MODE %q (use nossl/disable, require, preferred, or skip-verify)", s.cfg.Database.SSLMode)
	}
	if s.cfg.Database.CreateDatabase {
		bootstrapConfig := dbConfig
		bootstrapConfig.DBName = ""
		bootstrapDB, err := sql.Open(s.cfg.Database.Driver, bootstrapConfig.FormatDSN())
		if err != nil {
			log.Fatal(err)
		}
		database.Alive(bootstrapDB)
		quotedDBName := "`" + strings.ReplaceAll(dbName, "`", "``") + "`"
		if _, err := bootstrapDB.Exec(fmt.Sprintf("CREATE DATABASE IF NOT EXISTS %s CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci", quotedDBName)); err != nil {
			_ = bootstrapDB.Close()
			log.Fatalf("create database %s: %v", dbName, err)
		}
		_ = bootstrapDB.Close()
	}

	db, err := sql.Open(s.cfg.Database.Driver, dbConfig.FormatDSN())
	if err != nil {
		log.Fatal(err)
	}
	db.SetMaxOpenConns(s.cfg.Database.MaxConnectionPool)
	db.SetMaxIdleConns(s.cfg.Database.MaxIdleConnections)
	db.SetConnMaxLifetime(s.cfg.Database.ConnectionsMaxLifeTime)

	database.Alive(db)
	if s.cfg.Database.MigrateOnStartup {
		if err := database.Migrate(db); err != nil {
			log.Fatalf("initialize MySQL schema: %v", err)
		}
	}
	s.DB = db
}

func NewCors(origin string) func(next http.Handler) http.Handler {
	return cors.Handler(cors.Options{
		AllowedOrigins:   []string{origin},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: false,
		MaxAge:           300,
	})
}

func (s *Server) setGlobalMiddleware() {
	s.Router.Use(NewCors(s.cfg.Api.FrontendOrigin))
	s.Router.Use(chiMiddleware.Logger)
	s.Router.Use(chiMiddleware.Recoverer)
}

func (s *Server) Init() {
	s.newDatabase()
	images, err := storage.New(context.Background(), s.cfg.Storage, s.cfg.Api.UploadDir)
	if err != nil {
		log.Fatal(err)
	}
	s.images = images
	c.SetDBClient(s.DB)
	c.SetConfig(s.cfg)
	s.setGlobalMiddleware()
	api.InitApi(s.Router, s.cfg, s.DB, s.images)
	s.Router.Handle("/uploads/*", http.StripPrefix("/uploads/", http.FileServer(http.Dir(s.cfg.Api.UploadDir))))
}

func (s *Server) Run() {
	s.httpServer = &http.Server{
		Addr:              s.cfg.Api.Host + ":" + s.cfg.Api.Port,
		Handler:           s.Router,
		ReadHeaderTimeout: s.cfg.Api.ReadHeaderTimeout,
	}

	go func() {
		log.Printf("VDMS backend listening on %s", s.httpServer.Addr)
		if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	_ = gracefulShutdown(context.Background(), s)
}

func gracefulShutdown(ctx context.Context, s *Server) error {
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down...")
	ctx, shutdown := context.WithTimeout(ctx, s.cfg.Api.GracefulTimeout)
	defer shutdown()

	if err := s.httpServer.Shutdown(ctx); err != nil {
		log.Println(err)
	}
	_ = s.DB.Close()
	return nil
}
