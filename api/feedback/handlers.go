package feedback

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"visitor-demo-management-backend/context"
	"visitor-demo-management-backend/models"
	feedbackService "visitor-demo-management-backend/services/feedback"
	"visitor-demo-management-backend/utils/auth"
)

const maxFeedbackRequestSize = 7 << 20

func ListFeedbackVisitors(service *feedbackService.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		out, err := service.EligibleVisitors(r.Context())
		if err != nil {
			context.ErrorMessage(w, err.Error(), http.StatusInternalServerError)
			return
		}
		context.JSON(w, http.StatusOK, out)
	}
}

// CreateFeedback accepts the answers and required demo photo in one request.
func CreateFeedback(service *feedbackService.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxFeedbackRequestSize)
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			context.ErrorMessage(w, "feedback form is invalid or too large", http.StatusBadRequest)
			return
		}
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		if r.MultipartForm == nil || len(r.MultipartForm.File["file"]) != 1 {
			context.ErrorMessage(w, "attach exactly one demonstration photo", http.StatusBadRequest)
			return
		}

		var in models.CreateFeedbackRequest
		if err := json.Unmarshal([]byte(r.FormValue("payload")), &in); err != nil {
			context.ErrorMessage(w, "invalid feedback data", http.StatusBadRequest)
			return
		}
		in.PresenterName = auth.CurrentUser(r).Name

		image, header, err := r.FormFile("file")
		if err != nil {
			context.ErrorMessage(w, "select a demonstration photo", http.StatusBadRequest)
			return
		}
		defer image.Close()

		feedbackID, err := service.Create(r.Context(), in, image, header)
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, feedbackService.ErrInvalidFeedback) || errors.Is(err, feedbackService.ErrInvalidDemoPhoto) || errors.Is(err, feedbackService.ErrVisitorNotEligible) {
				status = http.StatusBadRequest
			}
			context.ErrorMessage(w, err.Error(), status)
			return
		}
		context.JSON(w, http.StatusCreated, map[string]any{"id": feedbackID, "message": "Feedback saved"})
	}
}

func ListFeedback(service *feedbackService.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		out, err := service.List(r.Context(), r.URL.Query().Get("q"), r.URL.Query().Get("presenter"))
		if err != nil {
			context.ErrorMessage(w, err.Error(), http.StatusInternalServerError)
			return
		}
		context.JSON(w, http.StatusOK, out)
	}
}

func GetFeedback(service *feedbackService.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID(w, r)
		if !ok {
			return
		}
		record, err := service.Get(r.Context(), id)
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, feedbackService.ErrFeedbackNotFound) {
				status = http.StatusNotFound
			}
			context.ErrorMessage(w, err.Error(), status)
			return
		}
		context.JSON(w, http.StatusOK, record)
	}
}

func parseID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil || id < 1 {
		context.ErrorMessage(w, "invalid id", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}
