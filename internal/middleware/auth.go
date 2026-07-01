package middleware

import (
	"context"
	"net/http"
	"strings"

	"bankapp/internal/service"

	"github.com/sirupsen/logrus"
)

type contextKey string

const UserIDKey contextKey = "userID"

// Auth validates the JWT token in the Authorization header.
// On success it sets the user ID in the request context.
// On failure it returns 401 and stops the handler chain.
func Auth(jwtSecret string, log *logrus.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				http.Error(w, "Authorization header required", http.StatusUnauthorized)
				return
			}

			tokenString := strings.TrimPrefix(authHeader, "Bearer ")
			if tokenString == authHeader {
				// "Bearer " prefix was not present.
				http.Error(w, "Authorization header must start with 'Bearer '", http.StatusUnauthorized)
				return
			}

			userID, err := service.ParseJWT(tokenString, jwtSecret)
			if err != nil {
				log.WithError(err).Debug("invalid JWT")
				http.Error(w, "Invalid or expired token", http.StatusUnauthorized)
				return
			}

			ctx := context.WithValue(r.Context(), UserIDKey, userID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// GetUserID extracts the authenticated user ID from the context.
// Returns empty string if not present (should not happen on protected routes).
func GetUserID(r *http.Request) string {
	v, _ := r.Context().Value(UserIDKey).(string)
	return v
}
