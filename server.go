package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	_ "github.com/go-sql-driver/mysql"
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
	if err := os.MkdirAll(s.cfg.Api.UploadDir, 0755); err != nil {
		log.Fatal(err)
	}

	dbName := strings.ReplaceAll(s.cfg.Database.Name, "`", "")
	if dbName == "" {
		log.Fatal("MYSQL_DATABASE must not be empty")
	}
	if s.cfg.Database.CreateDatabase {
		rootDSN := fmt.Sprintf("%s:%s@tcp(%s:%s)/?parseTime=true&charset=utf8mb4",
			s.cfg.Database.User,
			s.cfg.Database.Pass,
			s.cfg.Database.Host,
			s.cfg.Database.Port,
		)
		bootstrapDB, err := sql.Open(s.cfg.Database.Driver, rootDSN)
		if err != nil {
			log.Fatal(err)
		}
		database.Alive(bootstrapDB)
		if _, err := bootstrapDB.Exec(fmt.Sprintf("CREATE DATABASE IF NOT EXISTS `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci", dbName)); err != nil {
			_ = bootstrapDB.Close()
			log.Fatalf("create database %s: %v", dbName, err)
		}
		_ = bootstrapDB.Close()
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true&charset=utf8mb4",
		s.cfg.Database.User,
		s.cfg.Database.Pass,
		s.cfg.Database.Host,
		s.cfg.Database.Port,
		dbName,
	)
	db, err := sql.Open(s.cfg.Database.Driver, dsn)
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
