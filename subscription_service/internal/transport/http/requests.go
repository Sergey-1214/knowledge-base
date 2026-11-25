package http

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type RequestAPI struct {
	DB    *pgxpool.Pool
	Token string
}

func (a RequestAPI) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("POST /requests", a.create)
	m.HandleFunc("GET /requests", a.mine)
	m.HandleFunc("GET /admin/requests", a.list)
	m.HandleFunc("POST /admin/requests/{id}/resolve", a.resolve)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Service-Token") != a.Token {
			http.Error(w, "unauthorized", 401)
			return
		}
		m.ServeHTTP(w, r)
	})
}
func (a RequestAPI) create(w http.ResponseWriter, r *http.Request) {
	var b struct {
		UserID string `json:"user_id"`
		Email  string `json:"email"`
		PlanID int64  `json:"plan_id"`
	}
	if json.NewDecoder(r.Body).Decode(&b) != nil || uuid.Validate(b.UserID) != nil || b.PlanID < 1 || b.Email == "" {
		http.Error(w, "invalid request", 400)
		return
	}
	id := uuid.NewString()
	_, err := a.DB.Exec(r.Context(), `INSERT INTO subscription_requests(id,user_id,user_email,plan_id) VALUES($1,$2,$3,$4)`, id, b.UserID, strings.ToLower(b.Email), b.PlanID)
	if err != nil {
		http.Error(w, "a request for this plan is already pending or plan is invalid", 409)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(201)
	_ = json.NewEncoder(w).Encode(map[string]string{"id": id, "status": "pending"})
}
func (a RequestAPI) mine(w http.ResponseWriter, r *http.Request) {
	rows, err := a.DB.Query(r.Context(), `SELECT q.id::text,q.plan_id,p.name,q.status,q.created_at FROM subscription_requests q JOIN plans p ON p.id=q.plan_id WHERE q.user_id=$1 ORDER BY q.created_at DESC`, r.URL.Query().Get("user_id"))
	if err != nil {
		http.Error(w, "database error", 500)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, status string
		var plan int64
		var at time.Time
		if rows.Scan(&id, &plan, &name, &status, &at) != nil {
			http.Error(w, "database error", 500)
			return
		}
		out = append(out, map[string]any{"id": id, "plan_id": plan, "plan_name": name, "status": status, "created_at": at})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
func (a RequestAPI) list(w http.ResponseWriter, r *http.Request) {
	rows, err := a.DB.Query(r.Context(), `SELECT q.id::text,q.user_id::text,q.user_email,q.plan_id,p.name,q.status,q.created_at FROM subscription_requests q JOIN plans p ON p.id=q.plan_id WHERE ($1='' OR q.status=$1) ORDER BY q.created_at DESC`, r.URL.Query().Get("status"))
	if err != nil {
		http.Error(w, "database error", 500)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, uid, email, name, status string
		var plan int64
		var at time.Time
		if rows.Scan(&id, &uid, &email, &plan, &name, &status, &at) != nil {
			http.Error(w, "database error", 500)
			return
		}
		out = append(out, map[string]any{"id": id, "user_id": uid, "email": email, "plan_id": plan, "plan_name": name, "status": status, "created_at": at})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
func (a RequestAPI) resolve(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Status string `json:"status"`
	}
	if json.NewDecoder(r.Body).Decode(&b) != nil || (b.Status != "approved" && b.Status != "rejected") {
		http.Error(w, "status must be approved or rejected", 400)
		return
	}
	admin := r.Header.Get("X-Admin-ID")
	if uuid.Validate(admin) != nil {
		http.Error(w, "invalid admin identity", 400)
		return
	}
	tx, err := a.DB.Begin(r.Context())
	if err != nil {
		http.Error(w, "database error", 500)
		return
	}
	defer tx.Rollback(r.Context())
	var userID string
	var planID int64
	err = tx.QueryRow(r.Context(), `SELECT user_id::text,plan_id FROM subscription_requests WHERE id=$1 AND status='pending' FOR UPDATE`, r.PathValue("id")).Scan(&userID, &planID)
	if err != nil {
		http.Error(w, "request not found or already resolved", 404)
		return
	}
	if b.Status == "approved" {
		_, err = tx.Exec(r.Context(), `INSERT INTO subscriptions(id,user_id,plan_id,status,created_at,expires_at) VALUES($1,$2,$3,'active',now(),now()+interval '30 days') ON CONFLICT(user_id) DO UPDATE SET plan_id=excluded.plan_id,status='active',created_at=now(),expires_at=excluded.expires_at`, uuid.NewString(), userID, planID)
		if err != nil {
			http.Error(w, "could not activate subscription", 409)
			return
		}
	}
	_, err = tx.Exec(r.Context(), `UPDATE subscription_requests SET status=$1,resolved_at=now(),resolved_by=$2 WHERE id=$3`, b.Status, admin, r.PathValue("id"))
	if err != nil {
		http.Error(w, "database error", 500)
		return
	}
	if tx.Commit(r.Context()) != nil {
		http.Error(w, "database error", 500)
		return
	}
	w.WriteHeader(204)
}
