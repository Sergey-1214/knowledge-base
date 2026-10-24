package router

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"uuid"

	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/domain"
	"github.com/go-chi/chi"
)

type ChatService interface {
	CreateChat(ctx context.Context, req domain.CreateChatRequest, userID uuid.UUID) (*domain.Chat, error)
	ListChats(ctx context.Context, userID uuid.UUID, limit, offset int64) ([]*domain.Chat, error)
	GetChat(ctx context.Context, chatID uuid.UUID, userID uuid.UUID) (*domain.Chat, error)
	DeleteChat(ctx context.Context, chatID uuid.UUID, userID uuid.UUID) error
	GetChatMessages(
		ctx context.Context,
		req domain.GetChatMessagesRequest,
		userID uuid.UUID,
	) ([]*domain.Message, error)
}

type ChatHandler struct {
	chatService ChatService
}

func NewChatHandler(chatService ChatService) *ChatHandler {
	return &ChatHandler{chatService: chatService}
}

func (h *ChatHandler) CreateChat(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateChatRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "failed to decode request", http.StatusBadRequest)
		return
	}
	userID, ok := RequireUserID(w, r)
	if !ok {
		return
	}

	chat, err := h.chatService.CreateChat(r.Context(), req, userID)
	if err != nil {
		slog.Error("failed to create chat", "error", err)
		handleChatError(w, err, "failed to create chat")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(chat); err != nil {
		return
	}
}

func (h *ChatHandler) ListChats(w http.ResponseWriter, r *http.Request) {
	limit := int64(50)
	if value := r.URL.Query().Get("limit"); value != "" {
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil || parsed < 1 || parsed > 100 {
			http.Error(w, "limit must be an integer between 1 and 100", http.StatusBadRequest)
			return
		}
		limit = parsed
	}

	offset := int64(0)
	if value := r.URL.Query().Get("offset"); value != "" {
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil || parsed < 0 {
			http.Error(w, "offset must be a non-negative integer", http.StatusBadRequest)
			return
		}
		offset = parsed
	}

	userID, ok := RequireUserID(w, r)
	if !ok {
		return
	}
	chats, err := h.chatService.ListChats(r.Context(), userID, limit, offset)
	if err != nil {
		handleChatError(w, err, "failed to list chats")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(chats)
}

func (h *ChatHandler) GetChat(w http.ResponseWriter, r *http.Request) {
	chatIDstr := chi.URLParam(r, "chatID")
	chatID, err := uuid.Parse(chatIDstr)
	if err != nil {
		http.Error(w, "invalid chat id", http.StatusBadRequest)
		return
	}

	userID, ok := RequireUserID(w, r)
	if !ok {
		return
	}
	chat, err := h.chatService.GetChat(r.Context(), chatID, userID)
	if err != nil {
		handleChatError(w, err, "failed to get chat")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(chat); err != nil {
		http.Error(w, "failed to encode response", http.StatusInternalServerError)
		return
	}
}

func (h *ChatHandler) DeleteChat(w http.ResponseWriter, r *http.Request) {
	chatIDstr := chi.URLParam(r, "chatID")
	chatID, err := uuid.Parse(chatIDstr)
	if err != nil {
		http.Error(w, "invalid chat id", http.StatusBadRequest)
		return
	}

	userID, ok := RequireUserID(w, r)
	if !ok {
		return
	}
	if err := h.chatService.DeleteChat(r.Context(), chatID, userID); err != nil {
		handleChatError(w, err, "failed to delete chat")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *ChatHandler) GetChatMessages(w http.ResponseWriter, r *http.Request) {
	chatIDstr := chi.URLParam(r, "chatID")
	chatID, err := uuid.Parse(chatIDstr)
	if err != nil {
		http.Error(w, "invalid chat id", http.StatusBadRequest)
		return
	}

	limitStr := r.URL.Query().Get("limit")
	if limitStr == "" {
		limitStr = "50"
	}
	limit, err := strconv.Atoi(limitStr)
	if err != nil {
		http.Error(w, "limit must be integer", http.StatusBadRequest)
		return
	}

	offsetStr := r.URL.Query().Get("offset")
	if offsetStr == "" {
		offsetStr = "0"
	}
	offset, err := strconv.Atoi(offsetStr)
	if err != nil {
		http.Error(w, "offset must be integer", http.StatusBadRequest)
		return
	}

	userID, ok := RequireUserID(w, r)
	if !ok {
		return
	}

	req := domain.GetChatMessagesRequest{
		ID:     chatID,
		Offset: int64(offset),
		Limit:  int64(limit),
	}
	messages, err := h.chatService.GetChatMessages(r.Context(), req, userID)
	if err != nil {
		handleChatError(w, err, "failed to get chat messages")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(messages); err != nil {
		http.Error(w, "failed to encode reponse", http.StatusInternalServerError)
		return
	}
}

func handleChatError(w http.ResponseWriter, err error, defaultError string) {
	switch {
	case errors.Is(err, domain.ChatNotFoundErr):
		http.Error(w, "chat not found", http.StatusNotFound)
	default:
		http.Error(w, defaultError, http.StatusInternalServerError)
	}
}
