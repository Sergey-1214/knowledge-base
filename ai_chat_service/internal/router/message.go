package router

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"uuid"

	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/domain"
	"github.com/go-chi/chi"
)

type MessageService interface {
	CreateUserMessage(ctx context.Context, req domain.CreateMessageRequest) (*domain.Message, error)
	GetMessage(ctx context.Context, messageID uuid.UUID, userID uuid.UUID) (*domain.Message, error)
}

type MessageHandler struct {
	messageService MessageService
}

func NewMessageHandler(messageService MessageService) *MessageHandler {
	return &MessageHandler{messageService: messageService}
}

func (h *MessageHandler) CreateMessage(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateMessageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "failed to decode request body", http.StatusBadRequest)
		return
	}

	userID, ok := RequireUserID(w, r)
	if !ok {
		return
	}
	req.AuthorID = userID
	message, err := h.messageService.CreateUserMessage(r.Context(), req)
	if err != nil {
		slog.Error("failed to create message", "err", err)
		handlerMessageError(w, err, "failed to create message")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	if err := json.NewEncoder(w).Encode(message); err != nil {
		return
	}
}

func (h *MessageHandler) GetMessage(w http.ResponseWriter, r *http.Request) {
	messageIDStr := chi.URLParam(r, "messageID")
	messageID, err := uuid.Parse(messageIDStr)
	if err != nil {
		http.Error(w, "message id is uncorrect", http.StatusBadRequest)
		return
	}

	userID, ok := RequireUserID(w, r)
	if !ok {
		return
	}
	message, err := h.messageService.GetMessage(r.Context(), messageID, userID)
	if err != nil {
		handlerMessageError(w, err, "failed to get message")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(message); err != nil {
		http.Error(w, "failed to get encode response", http.StatusInternalServerError)
		return
	}
}

func handlerMessageError(w http.ResponseWriter, err error, defaultError string) {
	switch {
	case errors.Is(err, domain.MessageNotFoundErr):
		http.Error(w, "message not found", http.StatusNotFound)
	default:
		http.Error(w, defaultError, http.StatusInternalServerError)
	}
}
