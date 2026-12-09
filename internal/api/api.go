package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"visitor-demo-management-backend/internal/mailer"
)

type Handler struct {
	db        *sql.DB
	mail      mailer.Sender
	uploadDir string
}

func New(db *sql.DB, m mailer.Sender, dir string) *Handler { return &Handler{db, m, dir} }
func (h *Handler) Routes(r chi.Router) {
	r.Get("/visitors", h.listVisitors)
	r.Post("/visitors", h.createVisitor)
	r.Get("/visitors/{id}", h.getVisitor)
	r.Post("/visitors/{id}/send-email", h.resendEmail)
	r.Get("/feedback/questions", h.questions)
	r.Put("/feedback/questions", h.saveQuestions)
	r.Get("/feedback/presenters", h.presenters)
	r.Post("/feedback/presenters", h.addPresenter)
	r.Get("/feedback/customers", h.customers)
	r.Post("/feedback", h.createFeedback)
	r.Get("/feedback", h.listFeedback)
	r.Get("/feedback/{id}", h.getFeedback)
	r.Post("/feedback/{id}/images", h.uploadFeedbackImage)
}

type Visitor struct {
	ID            int    `json:"id"`
	CustomerName  string `json:"customer_name"`
	CompanyName   string `json:"company_name"`
	Email         string `json:"email"`
	Phone         string `json:"phone"`
	IndustryType  string `json:"industry_type"`
	IndustryCity  string `json:"industry_city"`
	IndustryState string `json:"industry_state"`
	VisitingCard  string `json:"visiting_card"`
	DemoRequested bool   `json:"demo_requested"`
	DemoStatus    string `json:"demo_status"`
	CreatedAt     string `json:"created_at"`
	EmailStatus   string `json:"email_status,omitempty"`
}

func (h *Handler) listVisitors(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	industry := r.URL.Query().Get("industry")
	where := ` WHERE (customer_name LIKE ? OR company_name LIKE ? OR email LIKE ? OR phone LIKE ?)`
	term := "%" + q + "%"
	args := []any{term, term, term, term}
	if industry != "" {
		where += " AND industry_type=?"
		args = append(args, industry)
	}
	rows, err := h.db.Query(`SELECT v.id,v.customer_name,v.company_name,v.email,v.phone,v.industry_type,v.industry_city,v.industry_state,v.visiting_card,v.demo_requested,v.demo_status,v.created_at,COALESCE((SELECT status FROM email_logs e WHERE e.visitor_id=v.id ORDER BY id DESC LIMIT 1),'pending') FROM visitors v`+where+` ORDER BY v.id DESC`, args...)
	if err != nil {
		fail(w, 500, err)
		return
	}
	defer rows.Close()
	out := []Visitor{}
	for rows.Next() {
		var v Visitor
		var requested int
		if err = rows.Scan(&v.ID, &v.CustomerName, &v.CompanyName, &v.Email, &v.Phone, &v.IndustryType, &v.IndustryCity, &v.IndustryState, &v.VisitingCard, &requested, &v.DemoStatus, &v.CreatedAt, &v.EmailStatus); err != nil {
			fail(w, 500, err)
			return
		}
		v.DemoRequested = requested == 1
		out = append(out, v)
	}
	jsonOut(w, 200, out)
}
func (h *Handler) createVisitor(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		fail(w, 400, fmt.Errorf("form is too large or invalid"))
		return
	}
	get := func(k string) string { return strings.TrimSpace(r.FormValue(k)) }
	name, company, email, phone, industry, city, state := get("customer_name"), get("company_name"), get("email"), get("phone"), get("industry_type"), get("industry_city"), get("industry_state")
	if name == "" || company == "" || email == "" || phone == "" || industry == "" || city == "" || state == "" {
		fail(w, 400, fmt.Errorf("complete all required visitor fields"))
		return
	}
	if _, err := mail.ParseAddress(email); err != nil {
		fail(w, 400, fmt.Errorf("enter a valid email address"))
		return
	}
	digits := strings.Map(func(c rune) rune {
		if c >= '0' && c <= '9' {
			return c
		}
		return -1
	}, phone)
	if len(digits) < 7 || len(digits) > 15 {
		fail(w, 400, fmt.Errorf("phone must contain 7 to 15 digits"))
		return
	}
	requested := get("demo_requested")
	if requested != "true" && requested != "false" {
		fail(w, 400, fmt.Errorf("select whether a demo is requested"))
		return
	}
	card := ""
	file, header, err := r.FormFile("visiting_card")
	if err == nil {
		defer file.Close()
		card, err = h.saveImage(file, header)
		if err != nil {
			fail(w, 400, err)
			return
		}
	} else if err != http.ErrMissingFile {
		fail(w, 400, err)
		return
	}
	demo := 0
	if requested == "true" {
		demo = 1
	}
	res, err := h.db.Exec(`INSERT INTO visitors(customer_name,company_name,email,phone,industry_type,industry_city,industry_state,visiting_card,demo_requested,demo_status) VALUES(?,?,?,?,?,?,?,?,?,'pending')`, name, company, email, phone, industry, city, state, card, demo)
	if err != nil {
		fail(w, 500, err)
		return
	}
	id, _ := res.LastInsertId()
	status, sendErr := "failed", ""
	if err := h.mail.Send(email, name); err != nil {
		sendErr = err.Error()
	} else {
		status = "sent"
	}
	_, _ = h.db.Exec(`INSERT INTO email_logs(visitor_id,recipient,status,error) VALUES(?,?,?,?)`, id, email, status, sendErr)
	v := Visitor{ID: int(id), CustomerName: name, CompanyName: company, Email: email, Phone: phone, IndustryType: industry, IndustryCity: city, IndustryState: state, VisitingCard: card, DemoRequested: demo == 1, DemoStatus: "pending", CreatedAt: time.Now().Format(time.RFC3339), EmailStatus: status}
	jsonOut(w, 201, map[string]any{"visitor": v, "email_error": sendErr})
}
func (h *Handler) getVisitor(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var v Visitor
	var requested int
	err := h.db.QueryRow(`SELECT id,customer_name,company_name,email,phone,industry_type,industry_city,industry_state,visiting_card,demo_requested,demo_status,created_at FROM visitors WHERE id=?`, id).Scan(&v.ID, &v.CustomerName, &v.CompanyName, &v.Email, &v.Phone, &v.IndustryType, &v.IndustryCity, &v.IndustryState, &v.VisitingCard, &requested, &v.DemoStatus, &v.CreatedAt)
	if err != nil {
		fail(w, 404, err)
		return
	}
	v.DemoRequested = requested == 1
	jsonOut(w, 200, v)
}
func (h *Handler) resendEmail(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var email, name string
	if err := h.db.QueryRow(`SELECT email,customer_name FROM visitors WHERE id=?`, id).Scan(&email, &name); err != nil {
		fail(w, 404, err)
		return
	}
	status := "sent"
	msg := ""
	if err := h.mail.Send(email, name); err != nil {
		status = "failed"
		msg = err.Error()
	}
	_, _ = h.db.Exec(`INSERT INTO email_logs(visitor_id,recipient,status,error) VALUES(?,?,?,?)`, id, email, status, msg)
	jsonOut(w, 200, map[string]any{"status": status, "error": msg})
}
func (h *Handler) questions(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(`SELECT id,prompt,input_type,options,required FROM feedback_questions ORDER BY id`)
	if err != nil {
		fail(w, 500, err)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, required int
		var prompt, typ, opts string
		_ = rows.Scan(&id, &prompt, &typ, &opts, &required)
		out = append(out, map[string]any{"id": id, "prompt": prompt, "input_type": typ, "options": opts, "required": required == 1})
	}
	jsonOut(w, 200, out)
}
func (h *Handler) saveQuestions(w http.ResponseWriter, r *http.Request) {
	var qs []struct {
		ID       int    `json:"id"`
		Prompt   string `json:"prompt"`
		Type     string `json:"input_type"`
		Options  string `json:"options"`
		Required bool   `json:"required"`
	}
	if json.NewDecoder(r.Body).Decode(&qs) != nil || len(qs) != 10 {
		fail(w, 400, fmt.Errorf("provide exactly ten questions"))
		return
	}
	tx, err := h.db.Begin()
	if err != nil {
		fail(w, 500, err)
		return
	}
	defer tx.Rollback()
	for _, q := range qs {
		if q.ID < 1 || q.ID > 10 || strings.TrimSpace(q.Prompt) == "" {
			fail(w, 400, fmt.Errorf("each question needs an id from 1 to 10 and a prompt"))
			return
		}
		required := 0
		if q.Required {
			required = 1
		}
		if _, err = tx.Exec(`UPDATE feedback_questions SET prompt=?,input_type=?,options=?,required=? WHERE id=?`, q.Prompt, q.Type, q.Options, required, q.ID); err != nil {
			fail(w, 500, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		fail(w, 500, err)
		return
	}
	h.questions(w, r)
}
func (h *Handler) presenters(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(`SELECT id,name FROM presenters ORDER BY name`)
	if err != nil {
		fail(w, 500, err)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int
		var name string
		_ = rows.Scan(&id, &name)
		out = append(out, map[string]any{"id": id, "name": name})
	}
	jsonOut(w, 200, out)
}
func (h *Handler) addPresenter(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		fail(w, 400, fmt.Errorf("presenter name is required"))
		return
	}
	res, err := h.db.Exec(`INSERT INTO presenters(name) VALUES(?)`, in.Name)
	if err != nil {
		fail(w, 400, err)
		return
	}
	id, _ := res.LastInsertId()
	jsonOut(w, 201, map[string]any{"id": id, "name": in.Name})
}
func (h *Handler) customers(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(`SELECT id,customer_name,company_name,email,phone FROM visitors ORDER BY customer_name`)
	if err != nil {
		fail(w, 500, err)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int
		var name, company, email, phone string
		_ = rows.Scan(&id, &name, &company, &email, &phone)
		out = append(out, map[string]any{"id": id, "customer_name": name, "company_name": company, "email": email, "phone": phone})
	}
	jsonOut(w, 200, out)
}
func (h *Handler) createFeedback(w http.ResponseWriter, r *http.Request) {
	var in struct {
		VisitorID   int               `json:"visitor_id"`
		PresenterID int               `json:"presenter_id"`
		DemoStatus  string            `json:"demo_status"`
		Notes       string            `json:"notes"`
		Answers     map[string]string `json:"answers"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		fail(w, 400, fmt.Errorf("invalid feedback data"))
		return
	}
	if in.VisitorID < 1 || in.PresenterID < 1 {
		fail(w, 400, fmt.Errorf("select a customer and presenter"))
		return
	}
	var exists int
	if err := h.db.QueryRow(`SELECT COUNT(*) FROM visitors WHERE id=?`, in.VisitorID).Scan(&exists); err != nil || exists == 0 {
		fail(w, 400, fmt.Errorf("select a registered customer"))
		return
	}
	if err := h.db.QueryRow(`SELECT COUNT(*) FROM presenters WHERE id=?`, in.PresenterID).Scan(&exists); err != nil || exists == 0 {
		fail(w, 400, fmt.Errorf("select a valid presenter"))
		return
	}
	if in.DemoStatus != "given" && in.DemoStatus != "not_given" {
		fail(w, 400, fmt.Errorf("invalid demo status"))
		return
	}
	rows, err := h.db.Query(`SELECT id,required FROM feedback_questions ORDER BY id`)
	if err != nil {
		fail(w, 500, err)
		return
	}
	required := []int{}
	for rows.Next() {
		var id, req int
		_ = rows.Scan(&id, &req)
		if req == 1 {
			required = append(required, id)
		}
	}
	rows.Close()
	for _, qid := range required {
		if strings.TrimSpace(in.Answers[strconv.Itoa(qid)]) == "" {
			fail(w, 400, fmt.Errorf("answer all required feedback questions"))
			return
		}
	}
	tx, err := h.db.Begin()
	if err != nil {
		fail(w, 500, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO demo_feedback(visitor_id,presenter_id,demo_status,notes) VALUES(?,?,?,?)`, in.VisitorID, in.PresenterID, in.DemoStatus, in.Notes)
	if err != nil {
		fail(w, 400, err)
		return
	}
	fid, _ := res.LastInsertId()
	for i := 1; i <= 10; i++ {
		_, err = tx.Exec(`INSERT INTO demo_feedback_answers(feedback_id,question_id,answer) VALUES(?,?,?)`, fid, i, in.Answers[strconv.Itoa(i)])
		if err != nil {
			fail(w, 500, err)
			return
		}
	}
	if _, err = tx.Exec(`UPDATE visitors SET demo_status=? WHERE id=?`, in.DemoStatus, in.VisitorID); err != nil {
		fail(w, 500, err)
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, 500, err)
		return
	}
	jsonOut(w, 201, map[string]any{"id": fid, "message": "Feedback saved"})
}
func (h *Handler) listFeedback(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(`SELECT f.id,f.visitor_id,v.customer_name,v.company_name,v.phone,v.email,p.name,f.demo_status,f.notes,f.created_at FROM demo_feedback f JOIN visitors v ON v.id=f.visitor_id JOIN presenters p ON p.id=f.presenter_id WHERE v.customer_name LIKE ? AND p.name LIKE ? ORDER BY f.created_at DESC`, "%"+r.URL.Query().Get("q")+"%", "%"+r.URL.Query().Get("presenter")+"%")
	if err != nil {
		fail(w, 500, err)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, vid int
		var name, company, phone, email, presenter, status, notes, created string
		_ = rows.Scan(&id, &vid, &name, &company, &phone, &email, &presenter, &status, &notes, &created)
		out = append(out, map[string]any{"id": id, "visitor_id": vid, "customer_name": name, "company_name": company, "phone": phone, "email": email, "presenter": presenter, "demo_status": status, "notes": notes, "created_at": created})
	}
	jsonOut(w, 200, out)
}
func (h *Handler) getFeedback(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	rec := map[string]any{"id": id}
	var vid, presenterID int
	var status, notes, created, name, company, email, phone, presenter string
	err := h.db.QueryRow(`SELECT f.visitor_id,f.presenter_id,f.demo_status,f.notes,f.created_at,v.customer_name,v.company_name,v.email,v.phone,p.name FROM demo_feedback f JOIN visitors v ON v.id=f.visitor_id JOIN presenters p ON p.id=f.presenter_id WHERE f.id=?`, id).Scan(&vid, &presenterID, &status, &notes, &created, &name, &company, &email, &phone, &presenter)
	if err != nil {
		fail(w, 404, err)
		return
	}
	rec["visitor_id"] = vid
	rec["presenter_id"] = presenterID
	rec["demo_status"] = status
	rec["notes"] = notes
	rec["created_at"] = created
	rec["customer_name"] = name
	rec["company_name"] = company
	rec["email"] = email
	rec["phone"] = phone
	rec["presenter"] = presenter
	rows, err := h.db.Query(`SELECT q.id,q.prompt,q.input_type,q.options,a.answer FROM demo_feedback_answers a JOIN feedback_questions q ON q.id=a.question_id WHERE a.feedback_id=? ORDER BY q.id`, id)
	images, imageErr := h.db.Query(`SELECT path FROM feedback_images WHERE feedback_id=?`, id)
	if imageErr == nil {
		defer images.Close()
		imageList := []string{}
		for images.Next() {
			var path string
			if images.Scan(&path) == nil {
				imageList = append(imageList, path)
			}
		}
		rec["images"] = imageList
	}
	if err != nil {
		fail(w, 500, err)
		return
	}
	defer rows.Close()
	answers := []map[string]any{}
	for rows.Next() {
		var qid int
		var prompt, typ, options, answer string
		if err = rows.Scan(&qid, &prompt, &typ, &options, &answer); err != nil {
			fail(w, 500, err)
			return
		}
		answers = append(answers, map[string]any{"id": qid, "prompt": prompt, "input_type": typ, "options": options, "answer": answer})
	}
	rec["answers"] = answers
	jsonOut(w, 200, rec)
}
func (h *Handler) saveImage(src io.Reader, header *multipart.FileHeader) (string, error) {
	ext := strings.ToLower(filepath.Ext(header.Filename))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp":
	default:
		return "", fmt.Errorf("image must be JPG, PNG or WEBP")
	}
	data, err := io.ReadAll(io.LimitReader(src, 5<<20+1))
	if err != nil {
		return "", err
	}
	if len(data) > 5<<20 {
		return "", fmt.Errorf("image must be 5 MB or smaller")
	}
	if len(data) < 4 {
		return "", fmt.Errorf("invalid image")
	}
	name := fmt.Sprintf("%d%s", time.Now().UnixNano(), ext)
	if err = os.WriteFile(filepath.Join(h.uploadDir, name), data, 0644); err != nil {
		return "", err
	}
	return "/uploads/" + name, nil
}
func (h *Handler) uploadFeedbackImage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var found int
	if err := h.db.QueryRow(`SELECT COUNT(*) FROM demo_feedback WHERE id=?`, id).Scan(&found); err != nil || found == 0 {
		fail(w, 404, fmt.Errorf("feedback not found"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 6<<20)
	if err := r.ParseMultipartForm(6 << 20); err != nil {
		fail(w, 400, fmt.Errorf("image must be 5 MB or smaller"))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		fail(w, 400, fmt.Errorf("select an image"))
		return
	}
	defer file.Close()
	saved, err := h.saveImage(file, header)
	if err != nil {
		fail(w, 400, err)
		return
	}
	if _, err = h.db.Exec(`INSERT INTO feedback_images(feedback_id,path,original_name) VALUES(?,?,?)`, id, saved, filepath.Base(header.Filename)); err != nil {
		fail(w, 500, err)
		return
	}
	jsonOut(w, 201, map[string]any{"path": saved})
}
func pathID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil || id < 1 {
		fail(w, 400, fmt.Errorf("invalid id"))
		return 0, false
	}
	return id, true
}
func jsonOut(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, err error) {
	jsonOut(w, status, map[string]string{"error": err.Error()})
}
