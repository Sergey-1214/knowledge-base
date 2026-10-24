package router

import (
	"encoding/json"
	"log/slog"
	"net/http"

	apiDocs "github.com/Sergey-1214/knowledge-base/ai-chat-service/api"
	"github.com/go-chi/chi"
)

func New(
	chatHandler *ChatHandler,
	messageHandler *MessageHandler,
	jwtSecret string,
	logger *slog.Logger,
) http.Handler {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return LoggingMiddleware(logger, next)
	})

	r.Get("/swagger", func(w http.ResponseWriter, request *http.Request) {
		http.Redirect(w, request, "/swagger/", http.StatusMovedPermanently)
	})
	r.Get("/swagger/", apiDocs.SwaggerUI)
	r.Get("/swagger/openapi.yaml", apiDocs.OpenAPISpec)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return AuthMiddleware(jwtSecret, next)
		})

		r.Post("/chats", chatHandler.CreateChat)
		r.Get("/chats", chatHandler.ListChats)
		r.Get("/chats/{chatID}", chatHandler.GetChat)
		r.Delete("/chats/{chatID}", chatHandler.DeleteChat)
		r.Get("/chats/{chatID}/messages", chatHandler.GetChatMessages)
		r.Get("/chats/{chatID}/events", messageHandler.SSEHandler)
		r.Post("/messages", messageHandler.CreateMessage)
		r.Get("/messages/{messageID}", messageHandler.GetMessage)
	})

	return r
}
