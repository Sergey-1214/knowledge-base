package http

import (
	"context"
	"net/http"
	"strings"

	"github.com/Sergey-1214/knowledge-base/process_worker_service/internal/security"
)

type contextKey string

const userKey contextKey = "userID"

func AuthorizationMiddleware(next http.Handler, jwtSecret string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization := strings.Fields(r.Header.Get("Authorization"))
		if len(authorization) != 2 || !strings.EqualFold(authorization[0], "Bearer") {
			http.Error(w, "bad credentials", http.StatusUnauthorized)
			return
		}

		userID, err := security.GetUserIdFromJWT(authorization[1], jwtSecret)
		if err != nil {
			http.Error(w, "invalid token", http.StatusUnauthorized)
			return
		}

		ctx := context.WithValue(r.Context(), userKey, userID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
