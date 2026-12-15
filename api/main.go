package api

import (
	"database/sql"
	"net/http"

	"github.com/go-chi/chi/v5"
	authApi "visitor-demo-management-backend/api/auth"
	feedbackApi "visitor-demo-management-backend/api/feedback"
	visitorsApi "visitor-demo-management-backend/api/visitors"
	"visitor-demo-management-backend/config"
	c "visitor-demo-management-backend/context"
	feedbackSvc "visitor-demo-management-backend/services/feedback"
	"visitor-demo-management-backend/utils/auth"
	"visitor-demo-management-backend/utils/storage"
)

// InitApi mounts the /api/v1 router and configures not-found / method-not-allowed handlers.
func InitApi(r chi.Router, cfg *config.Config, db *sql.DB, images *storage.Images) {
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		c.JSON(w, http.StatusNotFound, map[string]string{"msg": "route not found!!"})
	})

	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		c.JSON(w, http.StatusMethodNotAllowed, map[string]string{"msg": "method is invalid"})
	})

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		c.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	apiRouter := chi.NewRouter()
	r.Mount("/api/v1", apiRouter)
	buildRoutes(apiRouter, cfg, db, feedbackSvc.NewService(db, images), images)
}

func buildRoutes(r chi.Router, cfg *config.Config, db *sql.DB, service *feedbackSvc.Service, images *storage.Images) {
	users := authApi.Handler{DB: db, Secret: cfg.Api.AuthTokenKey}
	r.Route("/auth", users.PublicRoutes)
	r.Group(func(protected chi.Router) {
		protected.Use(auth.Middleware(db, cfg.Api.AuthTokenKey))
		protected.Route("/visitors", visitorsApi.NewVisitorsRouter(cfg, images))
		protected.Route("/feedback", feedbackApi.NewFeedbackRouter(service))
		protected.Group(func(admin chi.Router) {
			admin.Use(auth.RequireAdmin)
			admin.Get("/users", users.ListPresenters)
			admin.Post("/users", users.CreatePresenter)
		})
	})
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		c.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
}
