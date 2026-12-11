package feedback

import (
	"github.com/go-chi/chi/v5"
	feedbackService "visitor-demo-management-backend/services/feedback"
)

func NewFeedbackRouter(service *feedbackService.Service) func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/visitors", ListFeedbackVisitors(service))
		r.Post("/", CreateFeedback(service))
		r.Get("/", ListFeedback(service))
		r.Get("/{id}", GetFeedback(service))
	}
}
