package handler

import (
	"net/http"

	apiDocs "github.com/Sergey-1214/knowledge-base/api_gateway/api"
)

type Router struct {
	authHandler     AuthHandlerI
	documentHandler DocumentHandlerI
	jwtSecret       string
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

func NewRouter(
	authHandler AuthHandlerI,
	documentHandler DocumentHandlerI,
	jwtSecret string,
) *Router {
	return &Router{
		authHandler:     authHandler,
		documentHandler: documentHandler,
		jwtSecret:       jwtSecret,
	}
}

func (r *Router) RegisterRoutes(router *http.ServeMux) {
	router.HandleFunc("GET /swagger", func(w http.ResponseWriter, request *http.Request) {
		http.Redirect(w, request, "/swagger/", http.StatusMovedPermanently)
	})
	router.HandleFunc("GET /swagger/", apiDocs.SwaggerUI)
	router.HandleFunc("GET /swagger/openapi.yaml", apiDocs.OpenAPISpec)

	router.HandleFunc("POST /register", r.authHandler.Register)
	router.HandleFunc("POST /login", r.authHandler.Login)
	router.HandleFunc("POST /refresh", r.authHandler.RefreshToken)
	router.HandleFunc("POST /logout", r.authHandler.Logout)

	router.Handle("POST /documents", AuthMiddleware(r.jwtSecret, http.HandlerFunc(r.documentHandler.Upload)))
	router.Handle("GET /documents", AuthMiddleware(r.jwtSecret, http.HandlerFunc(r.documentHandler.List)))
	router.Handle("GET /documents/{id}", AuthMiddleware(r.jwtSecret, http.HandlerFunc(r.documentHandler.Download)))
}
