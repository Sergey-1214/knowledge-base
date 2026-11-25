package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	pb "github.com/Sergey-1214/knowledge-base/api_gateway/gen/subscription/v1"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type SubscriptionHandler struct {
	client           pb.SubscriptionServiceClient
	serviceToken     string
	subscriptionHTTP string
	authHTTP         string
}

func NewSubscriptionHandler(client pb.SubscriptionServiceClient) *SubscriptionHandler {
	return &SubscriptionHandler{client: client, serviceToken: os.Getenv("SUBSCRIPTION_SERVICE_TOKEN"), subscriptionHTTP: envOr("SUBSCRIPTION_INTERNAL_HTTP", "http://subscription-service:8084"), authHTTP: envOr("AUTH_INTERNAL_HTTP", "http://auth-service:8085")}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func (h *SubscriptionHandler) RegisterRoutes(mux *http.ServeMux, jwtSecret string) {
	protected := http.NewServeMux()
	admin := func(next http.HandlerFunc) http.HandlerFunc { return AdminMiddleware(next).ServeHTTP }
	mux.Handle("/admin/subscriptions/", AuthMiddleware(jwtSecret, protected))
	mux.Handle("/admin/subscription-requests", AuthMiddleware(jwtSecret, protected))
	mux.Handle("/admin/subscription-requests/", AuthMiddleware(jwtSecret, protected))
	mux.Handle("/subscriptions/", AuthMiddleware(jwtSecret, protected))
	mux.Handle("/plans/", AuthMiddleware(jwtSecret, protected))
	h.route(protected, "POST /admin/subscriptions/{userID}", admin(h.CreateSubscription))
	h.route(protected, "PUT /admin/subscriptions/{userID}/plan", admin(h.ChangePlan))
	h.route(protected, "DELETE /admin/subscriptions/{userID}", admin(h.CancelSubscription))
	h.route(protected, "GET /admin/subscriptions/{userID}", admin(h.GetSubscription))
	h.route(protected, "GET /subscriptions/me", h.GetSubscription)
	h.route(protected, "GET /subscriptions/me/usage", h.GetUsage)
	h.route(protected, "GET /plans/{planID}", h.GetPlanLimits)
	h.route(protected, "POST /subscriptions/me/reservations", h.ReserveUsage)
	h.route(protected, "POST /subscriptions/me/reservations/{reservationID}/commit", h.CommitUsage)
	h.route(protected, "DELETE /subscriptions/me/reservations/{reservationID}", h.ReleaseUsage)
	h.route(protected, "POST /subscriptions/me/check", h.CheckOperation)
	h.route(protected, "POST /subscriptions/me/requests", h.CreateRequest)
	h.route(protected, "GET /subscriptions/me/requests", h.ListMyRequests)
	h.route(protected, "GET /admin/subscription-requests", admin(h.ListRequests))
	h.route(protected, "POST /admin/subscription-requests/{requestID}/resolve", admin(h.ResolveRequest))
	h.route(protected, "POST /admin/subscriptions/by-email", admin(h.AssignByEmail))
}

func (h *SubscriptionHandler) internalRequest(w http.ResponseWriter, r *http.Request, base, path string, body any, admin bool) {
	var data io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		data = bytes.NewReader(raw)
	}
	target, err := url.JoinPath(base, path)
	if err != nil {
		writeError(w, 502, "internal service unavailable")
		return
	}
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, data)
	if err != nil {
		writeError(w, 502, "internal service unavailable")
		return
	}
	req.Header.Set("X-Service-Token", h.serviceToken)
	req.Header.Set("X-User-ID", UserIDFromContext(r.Context()))
	if admin {
		req.Header.Set("X-Admin-ID", UserIDFromContext(r.Context()))
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		writeError(w, 503, "internal service unavailable")
		return
	}
	defer resp.Body.Close()
	for key, values := range resp.Header {
		for _, v := range values {
			w.Header().Add(key, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}
func (h *SubscriptionHandler) CreateRequest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PlanID int64 `json:"plan_id"`
	}
	if !subscriptionBody(w, r, &body) {
		return
	}
	if body.PlanID < 1 {
		writeError(w, 400, "plan_id is required")
		return
	}
	lookup, err := http.NewRequestWithContext(r.Context(), "GET", h.authHTTP+"/internal/users/by-id?id="+url.QueryEscape(UserIDFromContext(r.Context())), nil)
	if err != nil {
		writeError(w, 502, "auth service unavailable")
		return
	}
	lookup.Header.Set("X-Service-Token", h.serviceToken)
	response, err := http.DefaultClient.Do(lookup)
	if err != nil {
		writeError(w, 503, "auth service unavailable")
		return
	}
	defer response.Body.Close()
	var user struct {
		Email string `json:"email"`
	}
	if response.StatusCode != 200 || json.NewDecoder(response.Body).Decode(&user) != nil {
		writeError(w, 502, "could not resolve account email")
		return
	}
	h.internalRequest(w, r, h.subscriptionHTTP, "/requests", map[string]any{"plan_id": body.PlanID, "email": user.Email, "user_id": UserIDFromContext(r.Context())}, false)
}
func (h *SubscriptionHandler) ListMyRequests(w http.ResponseWriter, r *http.Request) {
	r.URL.RawQuery = "user_id=" + url.QueryEscape(UserIDFromContext(r.Context()))
	h.internalRequest(w, r, h.subscriptionHTTP, "/requests", nil, false)
}
func (h *SubscriptionHandler) ListRequests(w http.ResponseWriter, r *http.Request) {
	h.internalRequest(w, r, h.subscriptionHTTP, "/admin/requests", nil, false)
}
func (h *SubscriptionHandler) ResolveRequest(w http.ResponseWriter, r *http.Request) {
	h.internalRequest(w, r, h.subscriptionHTTP, "/admin/requests/"+url.PathEscape(r.PathValue("requestID"))+"/resolve", decodeBody(r), true)
}
func decodeBody(r *http.Request) any {
	var v map[string]any
	_ = json.NewDecoder(r.Body).Decode(&v)
	return v
}
func (h *SubscriptionHandler) AssignByEmail(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Email     string    `json:"email"`
		PlanID    int64     `json:"plan_id"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if !subscriptionBody(w, r, &b) {
		return
	}
	if b.PlanID < 1 || b.ExpiresAt.IsZero() {
		writeError(w, 400, "email, plan_id and expires_at are required")
		return
	}
	req, _ := http.NewRequestWithContext(r.Context(), "GET", h.authHTTP+"/internal/users/by-email?email="+url.QueryEscape(b.Email), nil)
	req.Header.Set("X-Service-Token", h.serviceToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		writeError(w, 503, "auth service unavailable")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		writeError(w, 404, "user with this email not found")
		return
	}
	var user struct {
		ID string `json:"id"`
	}
	if json.NewDecoder(resp.Body).Decode(&user) != nil || !canonicalUUID(user.ID) {
		writeError(w, 502, "invalid auth service response")
		return
	}
	expires := timestamppb.New(b.ExpiresAt)
	if expires.CheckValid() != nil {
		writeError(w, 400, "invalid expires_at")
		return
	}
	current, currentErr := h.client.GetSubscription(r.Context(), &pb.UserRequest{UserId: user.ID})
	if currentErr == nil && current.GetStatus() == "active" {
		_, err = h.client.ChangePlan(r.Context(), &pb.PlanRequest{UserId: user.ID, PlanId: b.PlanID})
		subscriptionEmpty(w, err, http.StatusOK)
		return
	}
	_, err = h.client.CreateSubscription(r.Context(), &pb.CreateRequest{UserId: user.ID, PlanId: b.PlanID, ExpiresAt: expires})
	subscriptionEmpty(w, err, http.StatusCreated)
}

func (h *SubscriptionHandler) route(mux *http.ServeMux, pattern string, next http.HandlerFunc) {
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if !canonicalUUID(subscriptionUserID(r)) {
			writeError(w, http.StatusBadRequest, "user_id must be a canonical nonzero UUID")
			return
		}
		if id := r.PathValue("reservationID"); id != "" && !canonicalUUID(id) {
			writeError(w, http.StatusBadRequest, "reservation_id must be a canonical nonzero UUID")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		next(w, r.WithContext(ctx))
	})
}

func canonicalUUID(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id != uuid.Nil && id.String() == value
}

func subscriptionUserID(r *http.Request) string {
	if target := r.PathValue("userID"); target != "" {
		return target
	}
	return UserIDFromContext(r.Context())
}

func subscriptionBody(w http.ResponseWriter, r *http.Request, value any) bool {
	if err := decodeRequest(w, r, value); err != nil {
		writeError(w, http.StatusBadRequest, "body must be a single JSON object with valid fields")
		return false
	}
	return true
}

func (h *SubscriptionHandler) GetSubscription(w http.ResponseWriter, r *http.Request) {
	result, err := h.client.GetSubscription(r.Context(), &pb.UserRequest{UserId: subscriptionUserID(r)})
	if err != nil {
		subscriptionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, subscriptionResponse(result))
}

func (h *SubscriptionHandler) GetUsage(w http.ResponseWriter, r *http.Request) {
	result, err := h.client.GetUsage(r.Context(), &pb.UserRequest{UserId: subscriptionUserID(r)})
	if err != nil {
		subscriptionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, subscriptionResponse(result))
}

func (h *SubscriptionHandler) GetPlanLimits(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("planID"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "plan_id must be a positive integer")
		return
	}
	result, err := h.client.GetPlanLimits(r.Context(), &pb.PlanRequest{UserId: subscriptionUserID(r), PlanId: id})
	if err != nil {
		subscriptionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, planJSON{ID: result.GetId(), Name: result.GetName(), Metrics: metricResponses(result.GetMetrics())})
}

func (h *SubscriptionHandler) CreateSubscription(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PlanID    int64     `json:"plan_id"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if !subscriptionBody(w, r, &body) {
		return
	}
	if body.PlanID <= 0 || body.ExpiresAt.IsZero() {
		writeError(w, http.StatusBadRequest, "plan_id and expires_at are required")
		return
	}
	expires := timestamppb.New(body.ExpiresAt)
	if expires.CheckValid() != nil {
		writeError(w, http.StatusBadRequest, "expires_at is outside the supported range")
		return
	}
	_, err := h.client.CreateSubscription(r.Context(), &pb.CreateRequest{UserId: subscriptionUserID(r), PlanId: body.PlanID, ExpiresAt: expires})
	subscriptionEmpty(w, err, http.StatusCreated)
}

func (h *SubscriptionHandler) ChangePlan(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PlanID int64 `json:"plan_id"`
	}
	if !subscriptionBody(w, r, &body) {
		return
	}
	if body.PlanID <= 0 {
		writeError(w, http.StatusBadRequest, "plan_id must be a positive integer")
		return
	}
	_, err := h.client.ChangePlan(r.Context(), &pb.PlanRequest{UserId: subscriptionUserID(r), PlanId: body.PlanID})
	subscriptionEmpty(w, err, http.StatusNoContent)
}

func (h *SubscriptionHandler) CancelSubscription(w http.ResponseWriter, r *http.Request) {
	_, err := h.client.CancelSubscription(r.Context(), &pb.UserRequest{UserId: subscriptionUserID(r)})
	subscriptionEmpty(w, err, http.StatusNoContent)
}

func (h *SubscriptionHandler) ReserveUsage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Metric    string `json:"metric"`
		Amount    int64  `json:"amount"`
		RequestID string `json:"request_id"`
	}
	if !subscriptionBody(w, r, &body) {
		return
	}
	if body.Metric == "" || body.Amount <= 0 || body.RequestID == "" || len(body.RequestID) > 128 {
		writeError(w, http.StatusBadRequest, "metric, positive amount and request_id (1-128 bytes) are required")
		return
	}
	result, err := h.client.ReserveUsage(r.Context(), &pb.ReserveRequest{UserId: subscriptionUserID(r), Metric: body.Metric, Amount: body.Amount, RequestId: body.RequestID})
	if err != nil {
		subscriptionError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, reservationJSON{ID: result.GetReservationId(), RequestID: result.GetRequestId(), Metric: result.GetMetric(), Amount: result.GetAmount(), Actual: result.GetActual(), Status: result.GetStatus(), ExpiresAt: timestampJSON(result.GetExpiresAt())})
}

func (h *SubscriptionHandler) CommitUsage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Actual *int64 `json:"actual"`
	}
	if !subscriptionBody(w, r, &body) {
		return
	}
	if body.Actual == nil || *body.Actual < 0 {
		writeError(w, http.StatusBadRequest, "nonnegative actual is required")
		return
	}
	_, err := h.client.CommitUsage(r.Context(), &pb.CommitRequest{UserId: subscriptionUserID(r), ReservationId: r.PathValue("reservationID"), Actual: *body.Actual})
	subscriptionEmpty(w, err, http.StatusNoContent)
}

func (h *SubscriptionHandler) ReleaseUsage(w http.ResponseWriter, r *http.Request) {
	_, err := h.client.ReleaseUsage(r.Context(), &pb.ReservationRequest{UserId: subscriptionUserID(r), ReservationId: r.PathValue("reservationID")})
	subscriptionEmpty(w, err, http.StatusNoContent)
}

func (h *SubscriptionHandler) CheckOperation(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Metric string `json:"metric"`
		Amount *int64 `json:"amount"`
	}
	if !subscriptionBody(w, r, &body) {
		return
	}
	if body.Metric == "" || body.Amount == nil || *body.Amount < 0 {
		writeError(w, http.StatusBadRequest, "metric and nonnegative amount are required")
		return
	}
	_, err := h.client.CheckOperation(r.Context(), &pb.CheckRequest{UserId: subscriptionUserID(r), Metric: body.Metric, Amount: *body.Amount})
	subscriptionEmpty(w, err, http.StatusNoContent)
}

func subscriptionEmpty(w http.ResponseWriter, err error, success int) {
	if err != nil {
		subscriptionError(w, err)
		return
	}
	if success == http.StatusNoContent {
		w.WriteHeader(success)
		return
	}
	writeJSON(w, success, struct{}{})
}

func subscriptionError(w http.ResponseWriter, err error) {
	code := http.StatusBadGateway
	message := "subscription service error"
	switch status.Code(err) {
	case codes.InvalidArgument:
		code = http.StatusBadRequest
		message = status.Convert(err).Message()
	case codes.NotFound:
		code = http.StatusNotFound
		message = status.Convert(err).Message()
	case codes.AlreadyExists, codes.FailedPrecondition, codes.Aborted:
		code = http.StatusConflict
		message = status.Convert(err).Message()
	case codes.ResourceExhausted:
		code = http.StatusTooManyRequests
		message = status.Convert(err).Message()
	case codes.Unavailable:
		code = http.StatusServiceUnavailable
		message = "subscription service unavailable"
	case codes.DeadlineExceeded:
		code = http.StatusGatewayTimeout
		message = "subscription service timed out"
	case codes.Canceled:
		code = http.StatusRequestTimeout
		message = "request canceled"
	}
	// Upstream auth failures are gateway configuration errors, not missing user JWTs.
	if code == http.StatusBadGateway {
		slog.Error("subscription upstream failed", "error", err)
	}
	writeError(w, code, message)
}
