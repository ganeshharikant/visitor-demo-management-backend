package models

type FeedbackAnswerItem struct {
	ID     int    `json:"id"`
	Prompt string `json:"prompt"`
	Answer string `json:"answer"`
}

type CreateFeedbackRequest struct {
	VisitorID     int                  `json:"visitor_id"`
	PresenterName string               `json:"presenter_name"`
	DemoStatus    string               `json:"demo_status"`
	Notes         string               `json:"notes"`
	Answers       []FeedbackAnswerItem `json:"answers"`
}

type FeedbackListItem struct {
	ID           int    `json:"id"`
	VisitorID    int    `json:"visitor_id"`
	CustomerName string `json:"customer_name"`
	CompanyName  string `json:"company_name"`
	Phone        string `json:"phone"`
	Email        string `json:"email"`
	Presenter    string `json:"presenter"`
	DemoStatus   string `json:"demo_status"`
	Notes        string `json:"notes"`
	CreatedAt    string `json:"created_at"`
}

type FeedbackDetail struct {
	ID           int                  `json:"id"`
	VisitorID    int                  `json:"visitor_id"`
	DemoStatus   string               `json:"demo_status"`
	Notes        string               `json:"notes"`
	CreatedAt    string               `json:"created_at"`
	CustomerName string               `json:"customer_name"`
	CompanyName  string               `json:"company_name"`
	Email        string               `json:"email"`
	Phone        string               `json:"phone"`
	Presenter    string               `json:"presenter"`
	Images       []string             `json:"images"`
	Answers      []FeedbackAnswerItem `json:"answers"`
}
