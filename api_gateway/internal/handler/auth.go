package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/Sergey-1214/knowledge-base/api_gateway/internal/domain"
)

const maxAuthRequestBodySize = 64 << 10

type AuthHandler struct {
	client AuthClientI
}

func NewAuthHandler(client AuthClientI) *AuthHandler {
	return &AuthHandler{client: client}
}

type AuthClientI interface {
	Register(ctx context.Context, req *domain.RegisterRequest) (*domain.RegisterResponse, error)
	Login(ctx context.Context, req *domain.LoginRequest) (*domain.LoginResponse, error)
	RefreshToken(ctx context.Context, req *domain.RefreshTokenRequest) (*domain.RefreshTokenResponse, error)
	Logout(ctx context.Context, req *domain.LogoutRequest) error
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var registerReq domain.RegisterRequest
	if err := decodeRequest(w, r, &registerReq); err != nil {
		http.Error(w, "bad register request", http.StatusBadRequest)
		return
	}
	registerReq.Email = strings.TrimSpace(registerReq.Email)
	if !validEmail(registerReq.Email) || !validRegistrationPassword(registerReq.Password) {
		http.Error(w, "invalid email or password", http.StatusBadRequest)
		return
	}

	response, err := h.client.Register(r.Context(), &registerReq)
	if err != nil {
		SendError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, response)
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var loginRequest domain.LoginRequest
	if err := decodeRequest(w, r, &loginRequest); err != nil {
		http.Error(w, "bad login request", http.StatusBadRequest)
		return
	}
	loginRequest.Email = strings.TrimSpace(loginRequest.Email)
	if !validEmail(loginRequest.Email) || !validLoginPassword(loginRequest.Password) {
		http.Error(w, "invalid email or password", http.StatusBadRequest)
		return
	}

	response, err := h.client.Login(r.Context(), &loginRequest)
	if err != nil {
		if errors.Is(err, domain.ErrUnauthenticated) {
			http.Error(w, "incorrect email or password", http.StatusUnauthorized)
			return
		}
		SendError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, response)
}

func (h *AuthHandler) RefreshToken(w http.ResponseWriter, r *http.Request) {
	var refreshTokenReq domain.RefreshTokenRequest
	if err := decodeRequest(w, r, &refreshTokenReq); err != nil {
		http.Error(w, "bad refresh token request", http.StatusBadRequest)
		return
	}
	refreshTokenReq.RefreshToken = strings.TrimSpace(refreshTokenReq.RefreshToken)
	if !validRefreshToken(refreshTokenReq.RefreshToken) {
		http.Error(w, "invalid refresh token", http.StatusBadRequest)
		return
	}

	response, err := h.client.RefreshToken(r.Context(), &refreshTokenReq)
	if err != nil {
		SendError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, response)
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	var logoutRequest domain.LogoutRequest
	if err := decodeRequest(w, r, &logoutRequest); err != nil {
		http.Error(w, "bad logout request", http.StatusBadRequest)
		return
	}
	logoutRequest.RefreshToken = strings.TrimSpace(logoutRequest.RefreshToken)
	if !validRefreshToken(logoutRequest.RefreshToken) {
		http.Error(w, "invalid refresh token", http.StatusBadRequest)
		return
	}

	if err := h.client.Logout(r.Context(), &logoutRequest); err != nil {
		SendError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func SendError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrUnauthenticated):
		http.Error(w, "unauthorized error", http.StatusUnauthorized)
	case errors.Is(err, domain.ErrUserAlreadyExists):
		http.Error(w, "registration error", http.StatusConflict)
	case errors.Is(err, domain.ErrServiceUnavailable):
		http.Error(w, "service unavailable", http.StatusServiceUnavailable)
	case errors.Is(err, domain.ErrDeadlineExceeded):
		http.Error(w, "deadline exceeded", http.StatusServiceUnavailable)
	case errors.Is(err, domain.ErrInternalService):
		http.Error(w, "internal service error", http.StatusInternalServerError)
	default:
		http.Error(w, "internal service error", http.StatusInternalServerError)
	}
}

func decodeRequest(w http.ResponseWriter, r *http.Request, destination any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxAuthRequestBodySize)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain a single JSON object")
	}

	return nil
}

func validEmail(email string) bool {
	if email == "" || len(email) > 254 {
		return false
	}
	address, err := mail.ParseAddress(email)
	return err == nil && address.Address == email
}

func validRegistrationPassword(password string) bool {
	return utf8.RuneCountInString(password) >= 8 && len(password) <= 72
}

func validLoginPassword(password string) bool {
	return password != "" && len(password) <= 72
}

func validRefreshToken(token string) bool {
	return token != "" && len(token) <= 512
}
