package visitors

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/mail"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"visitor-demo-management-backend/config"
	c "visitor-demo-management-backend/context"
	"visitor-demo-management-backend/models"
	"visitor-demo-management-backend/models/queries"
	"visitor-demo-management-backend/utils/email"
	"visitor-demo-management-backend/utils/storage"
)

func ListIndustries(w http.ResponseWriter, r *http.Request) {
	out, err := queries.ListIndustries()
	if err != nil {
		c.ErrorMessage(w, err.Error(), http.StatusInternalServerError)
		return
	}
	c.JSON(w, http.StatusOK, out)
}

func ListVisitors(images *storage.Images) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		industry := r.URL.Query().Get("industry")

		out, err := queries.ListVisitors(q, industry)
		if err != nil {
			c.ErrorMessage(w, err.Error(), http.StatusInternalServerError)
			return
		}
		for i := range out {
			if out[i].VisitingCard != "" {
				out[i].VisitingCardURL, err = images.URL(r.Context(), out[i].VisitingCard)
				if err != nil {
					c.ErrorMessage(w, err.Error(), http.StatusInternalServerError)
					return
				}
			}
		}
		c.JSON(w, http.StatusOK, out)
	}
}

func CreateVisitor(cfg *config.Config, images *storage.Images) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
		if err := r.ParseMultipartForm(12 << 20); err != nil {
			c.ErrorMessage(w, "form is too large or invalid", http.StatusBadRequest)
			return
		}

		get := func(k string) string { return strings.TrimSpace(r.FormValue(k)) }
		name := get("customer_name")
		company := get("company_name")
		emailAddr := get("email")
		phone := get("phone")
		industry := get("industry_type")
		customIndustry := get("custom_industry")
		city := get("industry_city")
		state := get("industry_state")
		priority := get("priority")
		interest := get("interest")
		if priority == "" {
			priority = "Medium"
		}
		if interest == "" {
			interest = "Medium"
		}
		if !validLevel(priority) || !validLevel(interest) {
			c.ErrorMessage(w, "priority and interest must be High, Medium, or Low", http.StatusBadRequest)
			return
		}

		if strings.EqualFold(industry, "Other") {
			industry = customIndustry
		}
		if industry == "" || strings.EqualFold(industry, "Other") {
			c.ErrorMessage(w, "enter the industry name", http.StatusBadRequest)
			return
		}

		if name == "" || company == "" || emailAddr == "" || phone == "" || city == "" || state == "" {
			c.ErrorMessage(w, "complete all required visitor fields", http.StatusBadRequest)
			return
		}
		if _, err := mail.ParseAddress(emailAddr); err != nil {
			c.ErrorMessage(w, "enter a valid email address", http.StatusBadRequest)
			return
		}

		phonePattern := regexp.MustCompile(`^\+?[0-9][0-9\s().-]*[0-9]$`)
		digits := strings.Map(func(ch rune) rune {
			if ch >= '0' && ch <= '9' {
				return ch
			}
			return -1
		}, phone)
		if !phonePattern.MatchString(phone) || len(digits) < 7 || len(digits) > 15 {
			c.ErrorMessage(w, "enter a valid mobile or landline number with 7 to 15 digits", http.StatusBadRequest)
			return
		}

		requested := get("demo_requested")
		if requested != "true" && requested != "false" {
			c.ErrorMessage(w, "select whether a demo is requested", http.StatusBadRequest)
			return
		}

		resolvedIndustry, err := queries.ResolveOrCreateIndustry(industry)
		if err != nil {
			c.ErrorMessage(w, err.Error(), http.StatusInternalServerError)
			return
		}

		card := ""
		file, header, err := r.FormFile("visiting_card")
		if err == nil {
			defer file.Close()
			card, err = images.Save(r.Context(), storage.VisitingCardsPrefix, name, company, "visiting-card", file, header)
			if err != nil {
				c.ErrorMessage(w, err.Error(), http.StatusBadRequest)
				return
			}
		} else if err != http.ErrMissingFile {
			c.ErrorMessage(w, err.Error(), http.StatusBadRequest)
			return
		}

		v, err := queries.CreateVisitor(name, company, emailAddr, phone, resolvedIndustry, city, state, priority, interest, card, requested == "true")
		if err != nil {
			if card != "" {
				_ = images.Remove(context.Background(), card)
			}
			c.ErrorMessage(w, err.Error(), http.StatusInternalServerError)
			return
		}
		v.VisitingCardURL, err = images.URL(r.Context(), v.VisitingCard)
		if err != nil {
			c.ErrorMessage(w, err.Error(), http.StatusInternalServerError)
			return
		}

		status, sendErr := "failed", ""
		if err := email.SendThankYou(r.Context(), cfg, v.ID, emailAddr, name); err != nil {
			sendErr = err.Error()
			log.Printf("visitor registration email failed: visitor_id=%d error=%v", v.ID, err)
		} else {
			status = "sent"
			log.Printf("visitor registration email accepted by SES: visitor_id=%d", v.ID)
		}
		if err := queries.UpdateVisitorEmailStatus(v.ID, status); err != nil {
			log.Printf("visitor email status update failed: visitor_id=%d status=%s error=%v", v.ID, status, err)
		}
		v.EmailStatus = status

		c.JSON(w, http.StatusCreated, map[string]any{"visitor": v, "email_error": sendErr})
	}
}

func validLevel(value string) bool {
	return value == "High" || value == "Medium" || value == "Low"
}

func GetVisitor(images *storage.Images) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID(w, r)
		if !ok {
			return
		}
		v, err := queries.GetVisitor(id)
		if err != nil {
			c.ErrorMessage(w, err.Error(), http.StatusNotFound)
			return
		}
		v.VisitingCardURL, err = images.URL(r.Context(), v.VisitingCard)
		if err != nil {
			c.ErrorMessage(w, err.Error(), http.StatusInternalServerError)
			return
		}
		c.JSON(w, http.StatusOK, v)
	}
}

func UpdateVisitor(images *storage.Images) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID(w, r)
		if !ok {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
		if err := r.ParseMultipartForm(12 << 20); err != nil {
			c.ErrorMessage(w, "form is too large or invalid", http.StatusBadRequest)
			return
		}
		get := func(key string) string { return strings.TrimSpace(r.FormValue(key)) }
		v := models.Visitor{
			ID:            id,
			CustomerName:  get("customer_name"),
			CompanyName:   get("company_name"),
			Email:         get("email"),
			Phone:         get("phone"),
			IndustryType:  get("industry_type"),
			IndustryCity:  get("industry_city"),
			IndustryState: get("industry_state"),
			Priority:      get("priority"),
			Interest:      get("interest"),
		}
		requested := get("demo_requested")
		if requested != "true" && requested != "false" {
			c.ErrorMessage(w, "select whether a demo is requested", http.StatusBadRequest)
			return
		}
		v.DemoRequested = requested == "true"
		if v.CustomerName == "" || v.CompanyName == "" || v.Email == "" || v.Phone == "" || v.IndustryType == "" || v.IndustryCity == "" || v.IndustryState == "" {
			c.ErrorMessage(w, "complete all required visitor fields", http.StatusBadRequest)
			return
		}
		if _, err := mail.ParseAddress(v.Email); err != nil {
			c.ErrorMessage(w, "enter a valid email address", http.StatusBadRequest)
			return
		}
		phonePattern := regexp.MustCompile(`^\+?[0-9][0-9\s().-]*[0-9]$`)
		digits := strings.Map(func(ch rune) rune {
			if ch >= '0' && ch <= '9' {
				return ch
			}
			return -1
		}, v.Phone)
		if !phonePattern.MatchString(v.Phone) || len(digits) < 7 || len(digits) > 15 {
			c.ErrorMessage(w, "enter a valid mobile or landline number with 7 to 15 digits", http.StatusBadRequest)
			return
		}
		if !validLevel(v.Priority) || !validLevel(v.Interest) {
			c.ErrorMessage(w, "priority and interest must be High, Medium, or Low", http.StatusBadRequest)
			return
		}
		old, err := queries.GetVisitor(id)
		if err != nil {
			c.ErrorMessage(w, "visitor not found", http.StatusNotFound)
			return
		}
		industry, err := queries.ResolveOrCreateIndustry(v.IndustryType)
		if err != nil {
			c.ErrorMessage(w, err.Error(), http.StatusInternalServerError)
			return
		}
		v.IndustryType = industry
		v.VisitingCard = old.VisitingCard
		file, header, fileErr := r.FormFile("visiting_card")
		newCard := ""
		if fileErr == nil {
			defer file.Close()
			newCard, err = images.Save(r.Context(), storage.VisitingCardsPrefix, v.CustomerName, v.CompanyName, "visiting-card", file, header)
			if err != nil {
				c.ErrorMessage(w, err.Error(), http.StatusBadRequest)
				return
			}
			v.VisitingCard = newCard
		} else if fileErr != http.ErrMissingFile {
			c.ErrorMessage(w, fileErr.Error(), http.StatusBadRequest)
			return
		}
		if err := queries.UpdateVisitor(v); err != nil {
			if newCard != "" {
				_ = images.Remove(context.Background(), newCard)
			}
			c.ErrorMessage(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if newCard != "" && old.VisitingCard != "" {
			if err := images.Remove(context.Background(), old.VisitingCard); err != nil {
				log.Printf("old visiting card cleanup failed: visitor_id=%d error=%v", id, err)
			}
		}
		v.DemoStatus = old.DemoStatus
		v.EmailStatus = old.EmailStatus
		v.CreatedAt = old.CreatedAt
		v.VisitingCardURL, err = images.URL(r.Context(), v.VisitingCard)
		if err != nil {
			c.ErrorMessage(w, err.Error(), http.StatusInternalServerError)
			return
		}
		c.JSON(w, http.StatusOK, v)
	}
}

func ResendEmail(cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID(w, r)
		if !ok {
			return
		}
		emailAddr, name, err := queries.GetVisitorEmail(id)
		if err != nil {
			c.ErrorMessage(w, err.Error(), http.StatusNotFound)
			return
		}

		status, msg := "sent", ""
		if err := email.SendThankYou(r.Context(), cfg, id, emailAddr, name); err != nil {
			status = "failed"
			msg = err.Error()
			log.Printf("visitor resend email failed: visitor_id=%d error=%v", id, err)
		} else {
			log.Printf("visitor resend email accepted by SES: visitor_id=%d", id)
		}
		if err := queries.UpdateVisitorEmailStatus(id, status); err != nil {
			log.Printf("visitor email status update failed: visitor_id=%d status=%s error=%v", id, status, err)
		}
		c.JSON(w, http.StatusOK, map[string]any{"status": status, "error": msg})
	}
}

func parseID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil || id < 1 {
		c.ErrorMessage(w, fmt.Sprintf("invalid id"), http.StatusBadRequest)
		return 0, false
	}
	return id, true
}
