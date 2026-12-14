package queries

import (
	"database/sql"
	"strings"
	"time"

	c "visitor-demo-management-backend/context"
	"visitor-demo-management-backend/models"
)

func ListIndustries() ([]string, error) {
	rows, err := c.DB.Query(`SELECT name FROM industries ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, nil
}

// ResolveOrCreateIndustry compares input case-insensitively against existing industries.
// If a match exists, it returns the canonical stored name; otherwise it inserts and returns it.
func ResolveOrCreateIndustry(raw string) (string, error) {
	cleaned := strings.Join(strings.Fields(raw), " ")
	var existing string
	err := c.DB.QueryRow(`SELECT name FROM industries WHERE LOWER(TRIM(name)) = LOWER(?) LIMIT 1`, cleaned).Scan(&existing)
	if err == nil {
		return existing, nil
	}
	if err != sql.ErrNoRows {
		return "", err
	}
	if _, err := c.DB.Exec(`INSERT IGNORE INTO industries (name) VALUES (?)`, cleaned); err != nil {
		return "", err
	}
	return cleaned, nil
}

func ListVisitors(q, industry string) ([]models.Visitor, error) {
	where := ` WHERE (customer_name LIKE ? OR company_name LIKE ? OR email LIKE ? OR phone LIKE ?)`
	term := "%" + q + "%"
	args := []any{term, term, term, term}
	if industry != "" {
		where += " AND industry_type=?"
		args = append(args, industry)
	}

	rows, err := c.DB.Query(
		`SELECT id,customer_name,company_name,email,phone,industry_type,industry_city,industry_state,priority,interest,visiting_card,demo_requested,demo_status,email_status,created_at FROM visitors`+where+` ORDER BY id DESC`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.Visitor{}
	for rows.Next() {
		var v models.Visitor
		var requested int
		if err = rows.Scan(&v.ID, &v.CustomerName, &v.CompanyName, &v.Email, &v.Phone, &v.IndustryType, &v.IndustryCity, &v.IndustryState, &v.Priority, &v.Interest, &v.VisitingCard, &requested, &v.DemoStatus, &v.EmailStatus, &v.CreatedAt); err != nil {
			return nil, err
		}
		v.DemoRequested = requested == 1
		out = append(out, v)
	}
	return out, nil
}

func CreateVisitor(name, company, email, phone, industry, city, state, priority, interest, card string, demoRequested bool) (models.Visitor, error) {
	demo := 0
	if demoRequested {
		demo = 1
	}
	res, err := c.DB.Exec(
		`INSERT INTO visitors(customer_name,company_name,email,phone,industry_type,industry_city,industry_state,priority,interest,visiting_card,demo_requested,demo_status,email_status) VALUES(?,?,?,?,?,?,?,?,?,?,?,'pending','pending')`,
		name, company, email, phone, industry, city, state, priority, interest, card, demo,
	)
	if err != nil {
		return models.Visitor{}, err
	}
	id, _ := res.LastInsertId()
	return models.Visitor{
		ID:            int(id),
		CustomerName:  name,
		CompanyName:   company,
		Email:         email,
		Phone:         phone,
		IndustryType:  industry,
		IndustryCity:  city,
		IndustryState: state,
		Priority:      priority,
		Interest:      interest,
		VisitingCard:  card,
		DemoRequested: demoRequested,
		DemoStatus:    "pending",
		EmailStatus:   "pending",
		CreatedAt:     time.Now().Format(time.RFC3339),
	}, nil
}

func GetVisitor(id int) (models.Visitor, error) {
	var v models.Visitor
	var requested int
	err := c.DB.QueryRow(
		`SELECT id,customer_name,company_name,email,phone,industry_type,industry_city,industry_state,priority,interest,visiting_card,demo_requested,demo_status,email_status,created_at FROM visitors WHERE id=?`,
		id,
	).Scan(&v.ID, &v.CustomerName, &v.CompanyName, &v.Email, &v.Phone, &v.IndustryType, &v.IndustryCity, &v.IndustryState, &v.Priority, &v.Interest, &v.VisitingCard, &requested, &v.DemoStatus, &v.EmailStatus, &v.CreatedAt)
	if err != nil {
		return models.Visitor{}, err
	}
	v.DemoRequested = requested == 1
	return v, nil
}

func UpdateVisitor(v models.Visitor) error {
	demoRequested := 0
	if v.DemoRequested {
		demoRequested = 1
	}
	_, err := c.DB.Exec(
		`UPDATE visitors SET customer_name=?,company_name=?,email=?,phone=?,industry_type=?,industry_city=?,industry_state=?,priority=?,interest=?,visiting_card=?,demo_requested=? WHERE id=?`,
		v.CustomerName, v.CompanyName, v.Email, v.Phone, v.IndustryType, v.IndustryCity, v.IndustryState,
		v.Priority, v.Interest, v.VisitingCard, demoRequested, v.ID,
	)
	return err
}

func GetVisitorEmail(id int) (email string, name string, err error) {
	err = c.DB.QueryRow(`SELECT email,customer_name FROM visitors WHERE id=?`, id).Scan(&email, &name)
	return email, name, err
}

func UpdateVisitorEmailStatus(visitorID int, status string) error {
	_, err := c.DB.Exec(`UPDATE visitors SET email_status=? WHERE id=?`, status, visitorID)
	return err
}

func VisitorExists(id int) bool {
	var count int
	err := c.DB.QueryRow(`SELECT COUNT(*) FROM visitors WHERE id=?`, id).Scan(&count)
	return err == nil && count > 0
}
