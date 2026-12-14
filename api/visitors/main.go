package visitors

import (
	"github.com/go-chi/chi/v5"
	"visitor-demo-management-backend/config"
	"visitor-demo-management-backend/utils/storage"
)

func NewVisitorsRouter(cfg *config.Config, images *storage.Images) func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/industries", ListIndustries)
		r.Get("/", ListVisitors(images))
		r.Post("/", CreateVisitor(cfg, images))
		r.Get("/{id}", GetVisitor(images))
		r.Put("/{id}", UpdateVisitor(images))
		r.Post("/{id}/send-email", ResendEmail(cfg))
	}
}
