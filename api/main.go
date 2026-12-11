package api

import (
	"database/sql"
	"net/http"

	"github.com/go-chi/chi/v5"
	feedbackApi "visitor-demo-management-backend/api/feedback"
	visitorsApi "visitor-demo-management-backend/api/visitors"
	"visitor-demo-management-backend/config"
	c "visitor-demo-management-backend/context"
	feedbackSvc "visitor-demo-management-backend/services/feedback"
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
	buildRoutes(apiRouter, cfg, feedbackSvc.NewService(db, images), images)
}

func buildRoutes(r chi.Router, cfg *config.Config, service *feedbackSvc.Service, images *storage.Images) {
	r.Route("/visitors", visitorsApi.NewVisitorsRouter(cfg, images))
	r.Route("/feedback", feedbackApi.NewFeedbackRouter(service))
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		c.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
}
