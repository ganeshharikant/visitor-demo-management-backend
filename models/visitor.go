package models

type Visitor struct {
	ID              int    `json:"id"`
	CustomerName    string `json:"customer_name"`
	CompanyName     string `json:"company_name"`
	Email           string `json:"email"`
	Phone           string `json:"phone"`
	IndustryType    string `json:"industry_type"`
	IndustryCity    string `json:"industry_city"`
	IndustryState   string `json:"industry_state"`
	Priority        string `json:"priority"`
	Interest        string `json:"interest"`
	VisitingCard    string `json:"visiting_card"`
	VisitingCardURL string `json:"visiting_card_url,omitempty"`
	DemoRequested   bool   `json:"demo_requested"`
	DemoStatus      string `json:"demo_status"`
	EmailStatus     string `json:"email_status"`
	CreatedAt       string `json:"created_at"`
}

type VisitorSummary struct {
	ID           int    `json:"id"`
	CustomerName string `json:"customer_name"`
	CompanyName  string `json:"company_name"`
	Email        string `json:"email"`
	Phone        string `json:"phone"`
}
