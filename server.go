package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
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
		cfg:    config.GetConfigs(),
		Router: chi.NewRouter(),
	}
}

func (s *Server) newDatabase() (*sql.DB, error) {
	if s.cfg.Database.Driver != "mysql" {
		return nil, fmt.Errorf("unsupported DB_DRIVER %q; this backend requires mysql", s.cfg.Database.Driver)
	}
	if s.cfg.Database.Name == "" || s.cfg.Database.User == "" || s.cfg.Database.Pass == "" {
		return nil, errors.New("database configuration is incomplete: set DB_NAME, DB_USER, and DB_PASS in the process environment or .env file")
	}
	dbName := strings.TrimSpace(s.cfg.Database.Name)
	if dbName == "" {
		return nil, errors.New("DB_NAME must not be empty")
	}
	dbConfig := mysqlDriver.NewConfig()
	dbConfig.User = s.cfg.Database.User
	dbConfig.Passwd = s.cfg.Database.Pass
	dbConfig.Net = "tcp"
	dbConfig.Addr = net.JoinHostPort(s.cfg.Database.Host, strconv.Itoa(int(s.cfg.Database.Port)))
	dbConfig.DBName = dbName
	dbConfig.ParseTime = true
	dbConfig.Params = map[string]string{"charset": "utf8mb4"}
	switch strings.ToLower(strings.TrimSpace(s.cfg.Database.SSLMode)) {
	case "", "disable", "disabled", "false", "nossl", "no-ssl", "no_ssl":
	case "require", "required", "true":
		dbConfig.TLSConfig = "true"
	case "preferred", "skip-verify":
		dbConfig.TLSConfig = strings.ToLower(strings.TrimSpace(s.cfg.Database.SSLMode))
	default:
		return nil, fmt.Errorf("unsupported DB_SSL_MODE %q (use nossl/disable, require, preferred, or skip-verify)", s.cfg.Database.SSLMode)
	}
	if s.cfg.Database.CreateDatabase {
		bootstrapConfig := dbConfig
		bootstrapConfig.DBName = ""
		bootstrapDB, err := sql.Open(s.cfg.Database.Driver, bootstrapConfig.FormatDSN())
		if err != nil {
			return nil, fmt.Errorf("open MySQL bootstrap connection: %w", err)
		}
		if err := database.Alive(bootstrapDB); err != nil {
			_ = bootstrapDB.Close()
			return nil, fmt.Errorf("connect to MySQL: %w", err)
		}
		quotedDBName := "`" + strings.ReplaceAll(dbName, "`", "``") + "`"
		if _, err := bootstrapDB.Exec(fmt.Sprintf("CREATE DATABASE IF NOT EXISTS %s CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci", quotedDBName)); err != nil {
			_ = bootstrapDB.Close()
			return nil, fmt.Errorf("create database %s: %w", dbName, err)
		}
		_ = bootstrapDB.Close()
	}

	db, err := sql.Open(s.cfg.Database.Driver, dbConfig.FormatDSN())
	if err != nil {
		return nil, fmt.Errorf("open MySQL connection: %w", err)
	}
	db.SetMaxOpenConns(s.cfg.Database.MaxConnectionPool)
	db.SetMaxIdleConns(s.cfg.Database.MaxIdleConnections)
	db.SetConnMaxLifetime(s.cfg.Database.ConnectionsMaxLifeTime)

	if err := database.Alive(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("connect to MySQL: %w", err)
	}
	if s.cfg.Database.MigrateOnStartup {
		if err := database.Migrate(db); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("initialize MySQL schema: %w", err)
		}
	}
	return db, nil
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

func (s *Server) Init() error {
	if err := os.MkdirAll(s.cfg.Api.UploadDir, 0755); err != nil {
		return fmt.Errorf("create upload directory: %w", err)
	}
	db, err := s.newDatabase()
	if err != nil {
		return err
	}
	s.DB = db
	images, err := storage.New(context.Background(), s.cfg.Storage, s.cfg.Api.UploadDir)
	if err != nil {
		_ = s.DB.Close()
		return err
	}
	s.images = images
	c.SetDBClient(s.DB)
	c.SetConfig(s.cfg)
	s.setGlobalMiddleware()
	api.InitApi(s.Router, s.cfg, s.DB, s.images)
	s.Router.Handle("/uploads/*", http.StripPrefix("/uploads/", http.FileServer(http.Dir(s.cfg.Api.UploadDir))))
	return nil
}

func (s *Server) Run() error {
	s.httpServer = &http.Server{
		Addr:              s.cfg.Api.Host + ":" + s.cfg.Api.Port,
		Handler:           s.Router,
		ReadHeaderTimeout: s.cfg.Api.ReadHeaderTimeout,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(quit)

	listenError := make(chan error, 1)
	go func() { listenError <- s.httpServer.ListenAndServe() }()
	log.Printf("VDMS backend listening on %s", s.httpServer.Addr)
	return gracefulShutdown(context.Background(), s, listenError, quit)
}

func gracefulShutdown(ctx context.Context, s *Server, listenError <-chan error, quit <-chan os.Signal) error {
	select {
	case err := <-listenError:
		_ = s.DB.Close()
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve HTTP: %w", err)
	case <-quit:
	}

	log.Println("Shutting down...")
	ctx, shutdown := context.WithTimeout(ctx, s.cfg.Api.GracefulTimeout)
	defer shutdown()

	if err := s.httpServer.Shutdown(ctx); err != nil {
		_ = s.DB.Close()
		return fmt.Errorf("shut down HTTP server: %w", err)
	}
	if err := s.DB.Close(); err != nil {
		return fmt.Errorf("close MySQL connection: %w", err)
	}
	return nil
}
