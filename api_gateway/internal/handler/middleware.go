package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	nethttp "net/http"
	"strings"
	"time"

	jwt "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type contextKey string

const (
	requestIDContextKey contextKey = "request_id"
	userIDContextKey    contextKey = "user_id"
	roleContextKey      contextKey = "role"
)

func CORSMiddleware(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		headers := w.Header()
		headers.Set("Access-Control-Allow-Origin", "*")
		headers.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		headers.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID")
		headers.Set("Access-Control-Expose-Headers", "Content-Disposition, X-Request-ID")
		headers.Set("Access-Control-Max-Age", "86400")

		if r.Method == nethttp.MethodOptions {
			w.WriteHeader(nethttp.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func RequestIDMiddleware(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		requestID := r.Header.Get("X-Request-ID")
		if requestID == "" {
			requestID = uuid.NewString()
		}

		w.Header().Set("X-Request-ID", requestID)
		ctx := context.WithValue(r.Context(), requestIDContextKey, requestID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

const roleAdmin = "admin"

type accessClaims struct {
	Role       string `json:"role"`
	LegacyRole string `json:"Role"`
	jwt.RegisteredClaims
}

func AdminMiddleware(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		if role, _ := r.Context().Value(roleContextKey).(string); role != roleAdmin {
			writeError(w, nethttp.StatusForbidden, "admin role required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func AuthMiddleware(jwtSecret string, next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		authorization := strings.Fields(r.Header.Get("Authorization"))
		if len(authorization) != 2 || !strings.EqualFold(authorization[0], "Bearer") {
			writeError(w, nethttp.StatusUnauthorized, "valid bearer token is required")
			return
		}

		claims := &accessClaims{}
		token, err := jwt.ParseWithClaims(
			authorization[1], claims,
			func(_ *jwt.Token) (any, error) {
				return []byte(jwtSecret), nil
			},
			jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
			jwt.WithExpirationRequired(),
		)
		if err != nil || !token.Valid {
			writeError(w, nethttp.StatusUnauthorized, "invalid or expired access token")
			return
		}

		userID, err := token.Claims.GetSubject()
		if err != nil {
			writeError(w, nethttp.StatusUnauthorized, "invalid access token claims")
			return
		}
		parsedUserID, err := uuid.Parse(userID)
		if err != nil || parsedUserID == uuid.Nil {
			writeError(w, nethttp.StatusUnauthorized, "invalid access token claims")
			return
		}

		ctx := context.WithValue(r.Context(), userIDContextKey, parsedUserID.String())
		role := claims.Role
		if role == "" {
			role = claims.LegacyRole
		}
		ctx = context.WithValue(ctx, roleContextKey, role)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func LoggingMiddleware(logger *slog.Logger, next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		startedAt := time.Now()
		writer := &responseWriter{ResponseWriter: w, statusCode: nethttp.StatusOK}

		next.ServeHTTP(writer, r)

		logger.InfoContext(r.Context(), "http request",
			"request_id", requestIDFromContext(r.Context()),
			"method", r.Method,
			"path", r.URL.Path,
			"status", writer.statusCode,
			"response_size", writer.responseSize,
			"duration", time.Since(startedAt),
		)
	})
}

func requestIDFromContext(ctx context.Context) string {
	requestID, _ := ctx.Value(requestIDContextKey).(string)
	return requestID
}

func UserIDFromContext(ctx context.Context) string {
	userID, _ := ctx.Value(userIDContextKey).(string)
	return userID
}

type responseWriter struct {
	nethttp.ResponseWriter
	statusCode   int
	responseSize int
	wroteHeader  bool
}

func (w *responseWriter) WriteHeader(statusCode int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	w.statusCode = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *responseWriter) Write(body []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(nethttp.StatusOK)
	}
	written, err := w.ResponseWriter.Write(body)
	w.responseSize += written
	return written, err
}

func (w *responseWriter) Unwrap() nethttp.ResponseWriter {
	return w.ResponseWriter
}

func writeJSON(w nethttp.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w nethttp.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
