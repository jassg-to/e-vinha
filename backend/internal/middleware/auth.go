package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	fbclient "github.com/jassg-to/e-vinha/backend/internal/firebase"
)

type contextKey string

const uidKey contextKey = "uid"

// UIDFromContext extracts the verified Firebase UID from the request context.
func UIDFromContext(ctx context.Context) string {
	uid, _ := ctx.Value(uidKey).(string)
	return uid
}

// Authenticator returns a Chi middleware that verifies Firebase ID tokens.
// It uses the provided TokenVerifier so that tests can inject a mock.
func Authenticator(verifier fbclient.TokenVerifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if !strings.HasPrefix(authHeader, "Bearer ") {
				writeUnauthorized(w, "missing authorization header")
				return
			}

			idToken := strings.TrimPrefix(authHeader, "Bearer ")
			token, err := verifier.VerifyIDToken(r.Context(), idToken)
			if err != nil {
				writeUnauthorized(w, "invalid or expired token")
				return
			}

			ctx := context.WithValue(r.Context(), uidKey, token.UID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func writeUnauthorized(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
