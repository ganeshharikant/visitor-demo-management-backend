package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/jwtauth/v5"
	appcontext "visitor-demo-management-backend/context"
)

type Claims struct {
	UserID int64
	Name   string
	Role   string
}

type contextKey struct{}

func CurrentUser(r *http.Request) Claims {
	claims, _ := r.Context().Value(contextKey{}).(Claims)
	return claims
}

func TokenPair(userID int64, name, role, secret string) (map[string]any, error) {
	claims := map[string]any{"id": userID, "name": name, "role": role}
	access, err := generate(claims, "access", time.Now().Add(15*time.Minute), secret)
	if err != nil {
		return nil, err
	}
	refresh, err := generate(claims, "refresh", time.Now().Add(30*24*time.Hour), secret)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id":           userID,
		"name":         name,
		"role":         role,
		"accessToken":  access,
		"refreshToken": refresh,
	}, nil
}

func AccessToken(userID int64, name, role, secret string) (string, error) {
	return generate(map[string]any{"id": userID, "name": name, "role": role}, "access", time.Now().Add(15*time.Minute), secret)
}

func generate(claims map[string]any, tokenType string, expiry time.Time, secret string) (string, error) {
	// Match Pthree's HS256 JWT helper: add type and exp claims, then encode with jwtauth.
	claims["type"] = tokenType
	claims["exp"] = expiry.Unix()
	_, encoded, err := jwtauth.New("HS256", []byte(secret), nil).Encode(claims)
	return encoded, err
}

func Verify(tokenString, expectedType, secret string) (Claims, error) {
	jwtAuth := jwtauth.New("HS256", []byte(secret), nil)
	token, err := jwtauth.VerifyToken(jwtAuth, tokenString)
	if err != nil {
		return Claims{}, err
	}
	_, values, err := jwtauth.FromContext(jwtauth.NewContext(context.Background(), token, nil))
	if err != nil || fmt.Sprint(values["type"]) != expectedType {
		return Claims{}, fmt.Errorf("invalid %s token", expectedType)
	}
	userID, err := claimID(values["id"])
	if err != nil {
		return Claims{}, err
	}
	return Claims{UserID: userID, Name: fmt.Sprint(values["name"]), Role: fmt.Sprint(values["role"])}, nil
}

func claimID(value any) (int64, error) {
	switch id := value.(type) {
	case int64:
		return id, nil
	case int:
		return int64(id), nil
	case float64:
		return int64(id), nil
	case json.Number:
		return id.Int64()
	default:
		return strconv.ParseInt(fmt.Sprint(value), 10, 64)
	}
}

func Bearer(r *http.Request) string {
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return parts[1]
}

// Middleware verifies Pthree-compatible HS256 access tokens and rechecks that
// the MySQL account remains active with the same role.
func Middleware(db *sql.DB, secret string) func(http.Handler) http.Handler {
	jwtAuth := jwtauth.New("HS256", []byte(secret), nil)
	return func(next http.Handler) http.Handler {
		verified := jwtauth.Verifier(jwtAuth)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, values, err := jwtauth.FromContext(r.Context())
			if err != nil || fmt.Sprint(values["type"]) != "access" {
				appcontext.ErrorMessage(w, "authentication required", http.StatusUnauthorized)
				return
			}
			id, err := claimID(values["id"])
			if err != nil {
				appcontext.ErrorMessage(w, "authentication required", http.StatusUnauthorized)
				return
			}
			var name, role string
			var active bool
			err = db.QueryRowContext(r.Context(), `SELECT name, role, active FROM users WHERE id = ?`, id).Scan(&name, &role, &active)
			if err != nil || !active || role != fmt.Sprint(values["role"]) {
				appcontext.ErrorMessage(w, "account is unavailable", http.StatusUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), contextKey{}, Claims{UserID: id, Name: name, Role: role})
			next.ServeHTTP(w, r.WithContext(ctx))
		}))
		return verified
	}
}

func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if CurrentUser(r).Role != "admin" {
			appcontext.ErrorMessage(w, "admin access required", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
