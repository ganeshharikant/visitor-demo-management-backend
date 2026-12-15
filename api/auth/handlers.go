package authapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	mysqlDriver "github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
	appcontext "visitor-demo-management-backend/context"
	"visitor-demo-management-backend/utils/auth"
)

type Handler struct {
	DB     *sql.DB
	Secret string
}

type credentials struct {
	Name     string `json:"name"`
	UserName string `json:"user_name"`
	Password string `json:"password"`
}
type presenterInput struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

func (h Handler) PublicRoutes(r chi.Router) {
	r.Post("/login", h.Login)
	r.Post("/refresh", h.Refresh)
}

func (h Handler) Login(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in) != nil || in.Password == "" {
		appcontext.ErrorMessage(w, "name and password are required", http.StatusBadRequest)
		return
	}
	loginName := strings.TrimSpace(in.UserName)
	if loginName == "" {
		loginName = strings.TrimSpace(in.Name)
	}
	if loginName == "" {
		appcontext.ErrorMessage(w, "name and password are required", http.StatusBadRequest)
		return
	}
	var id int64
	var name, role, hash string
	var active bool
	err := h.DB.QueryRowContext(r.Context(), `SELECT id,name,role,password_hash,active FROM users WHERE name = ?`, loginName).Scan(&id, &name, &role, &hash, &active)
	if err != nil || name != loginName || !active || bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
		appcontext.ErrorMessage(w, "invalid name or password", http.StatusUnauthorized)
		return
	}
	pair, err := auth.TokenPair(id, name, role, h.Secret)
	if err != nil {
		appcontext.ErrorMessage(w, "could not create login token", http.StatusInternalServerError)
		return
	}
	appcontext.JSON(w, http.StatusOK, map[string]any{"status": http.StatusOK, "success": true, "result": pair})
}

func (h Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	var request struct {
		RefreshToken string `json:"refreshToken"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&request) != nil || request.RefreshToken == "" {
		appcontext.ErrorMessage(w, "refreshToken is required", http.StatusBadRequest)
		return
	}
	claims, err := auth.Verify(request.RefreshToken, "refresh", h.Secret)
	if err != nil {
		appcontext.ErrorMessage(w, "refresh token is invalid or expired", http.StatusUnauthorized)
		return
	}
	var name, role string
	var active bool
	if err = h.DB.QueryRowContext(r.Context(), `SELECT name,role,active FROM users WHERE id = ?`, claims.UserID).Scan(&name, &role, &active); err != nil || !active {
		appcontext.ErrorMessage(w, "account is unavailable", http.StatusUnauthorized)
		return
	}
	accessToken, err := auth.AccessToken(claims.UserID, name, role, h.Secret)
	if err != nil {
		appcontext.ErrorMessage(w, "could not refresh login", http.StatusInternalServerError)
		return
	}
	appcontext.JSON(w, http.StatusOK, map[string]string{"accessToken": accessToken})
}

func (h Handler) ListPresenters(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.QueryContext(r.Context(), `SELECT id,name,active,created_at FROM users WHERE role='presenter' ORDER BY name`)
	if err != nil {
		appcontext.ErrorMessage(w, "could not list presenters", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id int64
		var name string
		var active bool
		var createdAt any
		if err := rows.Scan(&id, &name, &active, &createdAt); err != nil {
			appcontext.ErrorMessage(w, "could not list presenters", http.StatusInternalServerError)
			return
		}
		items = append(items, map[string]any{"id": id, "name": name, "active": active, "created_at": createdAt})
	}
	if err := rows.Err(); err != nil {
		appcontext.ErrorMessage(w, "could not list presenters", http.StatusInternalServerError)
		return
	}
	appcontext.JSON(w, http.StatusOK, items)
}

func (h Handler) CreatePresenter(w http.ResponseWriter, r *http.Request) {
	var in presenterInput
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in) != nil {
		appcontext.ErrorMessage(w, "invalid presenter data", http.StatusBadRequest)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 160 || len(in.Password) < 5 || len(in.Password) > 72 {
		appcontext.ErrorMessage(w, "enter a name and a password between 5 and 72 bytes", http.StatusBadRequest)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		appcontext.ErrorMessage(w, "could not secure the password", http.StatusInternalServerError)
		return
	}
	result, err := h.DB.ExecContext(r.Context(), `INSERT INTO users(name,password_hash,role,active) VALUES(?,?,'presenter',TRUE)`, in.Name, string(hash))
	if err != nil {
		var mysqlErr *mysqlDriver.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			appcontext.ErrorMessage(w, "a user with this name may already exist", http.StatusConflict)
			return
		}
		appcontext.ErrorMessage(w, "could not create presenter", http.StatusInternalServerError)
		return
	}
	id, _ := result.LastInsertId()
	appcontext.JSON(w, http.StatusCreated, map[string]any{"id": id, "name": in.Name, "active": true, "role": "presenter"})
}
