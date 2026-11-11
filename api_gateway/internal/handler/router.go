package handler

import (
	"net/http"

	apiDocs "github.com/Sergey-1214/knowledge-base/api_gateway/api"
)

type Router struct {
	authHandler         AuthHandlerI
	documentHandler     DocumentHandlerI
	chatHandler         AIChatHandlerI
	subscriptionHandler *SubscriptionHandler
	jwtSecret           string
}

type AuthHandlerI interface {
	Register(w http.ResponseWriter, r *http.Request)
	Login(w http.ResponseWriter, r *http.Request)
	RefreshToken(w http.ResponseWriter, r *http.Request)
	Logout(w http.ResponseWriter, r *http.Request)
}

type DocumentHandlerI interface {
	Upload(w http.ResponseWriter, r *http.Request)
	List(w http.ResponseWriter, r *http.Request)
	Download(w http.ResponseWriter, r *http.Request)
}

type AIChatHandlerI interface {
	Proxy(w http.ResponseWriter, r *http.Request)
}

func NewRouter(
	authHandler AuthHandlerI,
	documentHandler DocumentHandlerI,
	chatHandler AIChatHandlerI,
	subscriptionHandler *SubscriptionHandler,
	jwtSecret string,
) *Router {
	return &Router{
		authHandler:         authHandler,
		documentHandler:     documentHandler,
		chatHandler:         chatHandler,
		subscriptionHandler: subscriptionHandler,
		jwtSecret:           jwtSecret,
	}
}

func (r *Router) RegisterRoutes(router *http.ServeMux) {
	r.subscriptionHandler.RegisterRoutes(router, r.jwtSecret)
	router.HandleFunc("GET /swagger", func(w http.ResponseWriter, request *http.Request) {
		http.Redirect(w, request, "/swagger/", http.StatusMovedPermanently)
	})
	router.HandleFunc("GET /swagger/", apiDocs.SwaggerUI)
	router.HandleFunc("GET /swagger/openapi.yaml", apiDocs.OpenAPISpec)
	router.HandleFunc("GET /swagger/sse.js", apiDocs.SwaggerSSEScript)

	router.HandleFunc("POST /register", r.authHandler.Register)
	router.HandleFunc("POST /login", r.authHandler.Login)
	router.HandleFunc("POST /refresh", r.authHandler.RefreshToken)
	router.HandleFunc("POST /logout", r.authHandler.Logout)

	router.Handle("POST /documents", AuthMiddleware(r.jwtSecret, http.HandlerFunc(r.documentHandler.Upload)))
	router.Handle("GET /documents", AuthMiddleware(r.jwtSecret, http.HandlerFunc(r.documentHandler.List)))
	router.Handle("GET /documents/{id}", AuthMiddleware(r.jwtSecret, http.HandlerFunc(r.documentHandler.Download)))

	chat := AuthMiddleware(r.jwtSecret, http.HandlerFunc(r.chatHandler.Proxy))
	router.Handle("GET /chats", chat)
	router.Handle("POST /chats", chat)
	router.Handle("GET /chats/{chatID}", chat)
	router.Handle("DELETE /chats/{chatID}", chat)
	router.Handle("GET /chats/{chatID}/messages", chat)
	router.Handle("GET /chats/{chatID}/events", chat)
	router.Handle("POST /messages", chat)
	router.Handle("GET /messages/{messageID}", chat)
}
