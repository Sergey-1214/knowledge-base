package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"uuid"

	"github.com/Sergey-1214/knowledge-base/process_worker_service/internal/domain"
)

type ProccessingServiceI interface {
	GetSimularity(
		ctx context.Context,
		userID uuid.UUID,
		request *domain.GetSimularityVectorsRequest,
	) (*domain.GetSimularityVectorsResponse, error)
}

type ProcessingHandler struct {
	service ProccessingServiceI
}

func NewProcessingHandler(service ProccessingServiceI, jwtSecret string) http.Handler {
	handler := &ProcessingHandler{service: service}
	router := http.NewServeMux()
	router.HandleFunc("GET /processing", handler.GetSimularityVectors)
	return AuthorizationMiddleware(router, jwtSecret)
}

func (h *ProcessingHandler) GetSimularityVectors(w http.ResponseWriter, r *http.Request) {
	prompt := r.URL.Query().Get("prompt")
	userID, err := getUserIDFromContext(r)
	if err != nil {
		http.Error(w, "user unauthorized", http.StatusUnauthorized)
		return
	}
	req := &domain.GetSimularityVectorsRequest{Prompt: prompt}
	resp, err := h.service.GetSimularity(r.Context(), userID, req)
	if err != nil {
		http.Error(w, "failed to get simularity fragments", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		return
	}
}

func getUserIDFromContext(r *http.Request) (uuid.UUID, error) {
	ctx := r.Context()
	userIDStr, ok := ctx.Value(userKey).(string)
	if !ok {
		return uuid.Nil(), errors.New("userID not found in context or is not a string")
	}

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return uuid.Nil(), fmt.Errorf("failed to parse userID string to UUID: %w", err)
	}

	return userID, nil
}
