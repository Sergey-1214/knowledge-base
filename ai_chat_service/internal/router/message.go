package router

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/domain"
	"github.com/Sergey-1214/knowledge-base/subscription-service/quota"
	"github.com/go-chi/chi"
)

type MessageService interface {
	CreateUserMessage(ctx context.Context, req domain.CreateMessageRequest) (*domain.CreateMessageResponse, error)
	GetMessage(ctx context.Context, messageID uuid.UUID, userID uuid.UUID) (*domain.Message, error)
}

type MessageChatService interface {
	GetChat(ctx context.Context, chatID uuid.UUID, userID uuid.UUID) (*domain.Chat, error)
}

type SSEHub interface {
	Subscribe(chatID uuid.UUID) (<-chan domain.MessageEvent, func())
}

type MessageHandler struct {
	messageService MessageService
	chatService    MessageChatService
	sseHub         SSEHub
}

func NewMessageHandler(messageService MessageService, chatService MessageChatService, sseHub SSEHub) *MessageHandler {
	return &MessageHandler{messageService: messageService, chatService: chatService, sseHub: sseHub}
}

func (h *MessageHandler) CreateMessage(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateMessageRequest
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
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

func (h *MessageHandler) SSEHandler(w http.ResponseWriter, r *http.Request) {
	chatID, err := uuid.Parse(chi.URLParam(r, "chatID"))
	if err != nil {
		http.Error(w, "invalid chat id", http.StatusBadRequest)
		return
	}

	userID, ok := RequireUserID(w, r)
	if !ok {
		return
	}
	if _, err := h.chatService.GetChat(r.Context(), chatID, userID); err != nil {
		handlerMessageError(w, err, "failed to get chat")
		return
	}
	controller := http.NewResponseController(w)
	if err := controller.SetWriteDeadline(time.Time{}); err != nil {
		http.Error(w, "unsupported streaming", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")

	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()

	events, cancel := h.sseHub.Subscribe(chatID)
	defer cancel()
	write := func(payload string) error {
		if err := controller.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
			return err
		}
		if _, err := fmt.Fprint(w, payload); err != nil {
			return err
		}
		return controller.Flush()
	}
	if err := write(": connected\n\n"); err != nil {
		return
	}

	for {
		select {
		case <-r.Context().Done():
			return
		case event, open := <-events:
			if !open {
				return
			}
			data, err := json.Marshal(event)
			if err != nil {
				slog.Warn("failed to parse event to json", "err", err, "event", event)
				continue
			}

			if err := write(fmt.Sprintf("event: message.%s\ndata: %s\n\n", event.Status, data)); err != nil {
				slog.Warn("failed to send event", "err", err, "event", event)
				return
			}
		case <-ticker.C:
			if err := write(": ping\n\n"); err != nil {
				slog.Warn("failed to ping", "err", err)
				return
			}
		}
	}
}

func handlerMessageError(w http.ResponseWriter, err error, defaultError string) {
	if code, message, ok := quota.HTTPStatus(err); ok {
		http.Error(w, message, code)
		return
	}
	switch {
	case errors.Is(err, domain.MessageNotFoundErr):
		http.Error(w, "message not found", http.StatusNotFound)
	case errors.Is(err, domain.ChatNotFoundErr):
		http.Error(w, "chat not found", http.StatusNotFound)
	case errors.Is(err, domain.ErrInvalidMessage):
		http.Error(w, "message text and chat id are required", http.StatusBadRequest)
	case errors.Is(err, domain.ErrMessageTooLong):
		http.Error(w, "message text exceeds 2000 characters", http.StatusBadRequest)
	default:
		http.Error(w, defaultError, http.StatusInternalServerError)
	}
}
