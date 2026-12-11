package feedback

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"visitor-demo-management-backend/models"
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (repo *Repository) ListEligibleVisitors(ctx context.Context) ([]models.VisitorSummary, error) {
	rows, err := repo.db.QueryContext(ctx, `
		SELECT id, customer_name, company_name, email, phone
		FROM visitors
		WHERE demo_requested = TRUE AND demo_status <> 'given'
		ORDER BY customer_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	visitors := make([]models.VisitorSummary, 0)
	for rows.Next() {
		var visitor models.VisitorSummary
		if err := rows.Scan(&visitor.ID, &visitor.CustomerName, &visitor.CompanyName, &visitor.Email, &visitor.Phone); err != nil {
			return nil, err
		}
		visitors = append(visitors, visitor)
	}
	return visitors, rows.Err()
}

func (repo *Repository) VisitorNames(ctx context.Context, visitorID int) (string, string, error) {
	var customerName, companyName string
	err := repo.db.QueryRowContext(ctx,
		`SELECT customer_name, company_name FROM visitors WHERE id = ?`, visitorID,
	).Scan(&customerName, &companyName)
	return customerName, companyName, err
}

// Create stores the feedback and its image path, then updates visitor status
// in one transaction. The visitor row lock prevents duplicate completed demos.
func (repo *Repository) Create(ctx context.Context, in models.CreateFeedbackRequest, imagePath string) (int64, error) {
	answersJSON, err := json.Marshal(in.Answers)
	if err != nil {
		return 0, err
	}

	tx, err := repo.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var demoRequested bool
	var demoStatus string
	err = tx.QueryRowContext(ctx,
		`SELECT demo_requested, demo_status FROM visitors WHERE id = ? FOR UPDATE`,
		in.VisitorID,
	).Scan(&demoRequested, &demoStatus)
	if err != nil {
		return 0, err
	}
	if !demoRequested || demoStatus == "given" {
		return 0, ErrVisitorNotEligible
	}

	result, err := tx.ExecContext(ctx,
		`INSERT INTO demo(visitor_id, presenter_name, demo_status, answers, notes, image_path)
		 VALUES(?, ?, ?, ?, ?, ?)`,
		in.VisitorID, in.PresenterName, in.DemoStatus, string(answersJSON), in.Notes, imagePath,
	)
	if err != nil {
		return 0, err
	}
	feedbackID, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}

	if _, err = tx.ExecContext(ctx, `UPDATE visitors SET demo_status = ? WHERE id = ?`, in.DemoStatus, in.VisitorID); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return feedbackID, nil
}

var ErrVisitorNotEligible = errors.New("visitor is not eligible for demo feedback")

func (repo *Repository) List(ctx context.Context, query, presenter string) ([]models.FeedbackListItem, error) {
	rows, err := repo.db.QueryContext(ctx, `
		SELECT d.id, d.visitor_id, v.customer_name, v.company_name, v.phone, v.email,
		       d.presenter_name, d.demo_status, d.notes, d.created_at
		FROM demo d
		JOIN visitors v ON v.id = d.visitor_id
		WHERE v.customer_name LIKE ? AND d.presenter_name LIKE ?
		ORDER BY d.created_at DESC`, "%"+query+"%", "%"+presenter+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]models.FeedbackListItem, 0)
	for rows.Next() {
		var item models.FeedbackListItem
		if err := rows.Scan(&item.ID, &item.VisitorID, &item.CustomerName, &item.CompanyName, &item.Phone, &item.Email, &item.Presenter, &item.DemoStatus, &item.Notes, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (repo *Repository) Get(ctx context.Context, id int) (models.FeedbackDetail, error) {
	item := models.FeedbackDetail{
		ID:      id,
		Images:  []string{},
		Answers: []models.FeedbackAnswerItem{},
	}
	var rawAnswers []byte
	var imagePath string
	err := repo.db.QueryRowContext(ctx, `
		SELECT d.visitor_id, d.demo_status, d.notes, d.created_at,
		       v.customer_name, v.company_name, v.email, v.phone,
		       d.presenter_name, d.answers, d.image_path
		FROM demo d
		JOIN visitors v ON v.id = d.visitor_id
		WHERE d.id = ?`, id,
	).Scan(&item.VisitorID, &item.DemoStatus, &item.Notes, &item.CreatedAt,
		&item.CustomerName, &item.CompanyName, &item.Email, &item.Phone,
		&item.Presenter, &rawAnswers, &imagePath)
	if err != nil {
		return models.FeedbackDetail{}, err
	}
	if err := json.Unmarshal(rawAnswers, &item.Answers); err != nil {
		return models.FeedbackDetail{}, err
	}
	if imagePath != "" {
		item.Images = []string{imagePath}
	}
	return item, nil
}
