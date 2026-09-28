package handler

import "net/http"

type Router struct {
	authHandler AuthHandlerI
	jwtSecret   string
}

type AuthHandlerI interface {
	Register(w http.ResponseWriter, r *http.Request)
	Login(w http.ResponseWriter, r *http.Request)
	RefreshToken(w http.ResponseWriter, r *http.Request)
	Logout(w http.ResponseWriter, r *http.Request)
}

func NewRouter(authHandler AuthHandlerI, jwtSecret string) *Router {
	return &Router{authHandler: authHandler, jwtSecret: jwtSecret}
}

func (r *Router) RegisterRoutes(router *http.ServeMux) {
	router.HandleFunc("POST /register", r.authHandler.Register)
	router.HandleFunc("POST /login", r.authHandler.Login)
	router.HandleFunc("POST /refresh", r.authHandler.RefreshToken)
	router.HandleFunc("POST /logout", r.authHandler.Logout)
}
