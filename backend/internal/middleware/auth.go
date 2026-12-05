package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	fbclient "github.com/jassg-to/e-vinha/backend/internal/firebase"
)

type contextKey string

const (
	uidKey      contextKey = "uid"
	tokenExpKey contextKey = "tokenExp"
	profileKey  contextKey = "profile"
)

// Profile é o perfil do login como o Google o assinou no ID token (claims
// `name`, `email`, `picture`). É a única fonte confiável para nome/e-mail/foto:
// o corpo da requisição é controlado pelo cliente e permitia que um login se
// apresentasse ao admin com o e-mail de outra pessoa (auditoria pré-abertura,
// 2026-10-29).
type Profile struct {
	DisplayName string
	Email       string
	PhotoURL    string
}

// ProfileFromContext extrai o perfil do ID token verificado (zero se ausente
// do context — ex.: request que não passou pelo Authenticator).
func ProfileFromContext(ctx context.Context) Profile {
	p, _ := ctx.Value(profileKey).(Profile)
	return p
}

// profileFromClaims lê o perfil dos claims. O e-mail só é aceito com
// `email_verified: true` — hoje só o provider Google está ligado e ele sempre
// verifica, mas um provider que aceite e-mail não verificado deixaria qualquer
// um reivindicar um endereço alheio.
func profileFromClaims(claims map[string]interface{}) Profile {
	str := func(k string) string {
		s, _ := claims[k].(string)
		return s
	}
	p := Profile{DisplayName: str("name"), PhotoURL: str("picture")}
	if verified, _ := claims["email_verified"].(bool); verified {
		p.Email = str("email")
	}
	return p
}

// UIDFromContext extracts the verified Firebase UID from the request context.
func UIDFromContext(ctx context.Context) string {
	uid, _ := ctx.Value(uidKey).(string)
	return uid
}

// TokenExpiresFromContext extrai a expiração do ID token verificado (time.Time
// zero se ausente do context — ex.: request que não passou pelo Authenticator).
func TokenExpiresFromContext(ctx context.Context) time.Time {
	exp, _ := ctx.Value(tokenExpKey).(time.Time)
	return exp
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
			token, err := verifier.VerifyIDTokenAndCheckRevoked(r.Context(), idToken)
			if err != nil {
				writeUnauthorized(w, "invalid or expired token")
				return
			}

			ctx := context.WithValue(r.Context(), uidKey, token.UID)
			ctx = context.WithValue(ctx, tokenExpKey, time.Unix(token.Expires, 0))
			ctx = context.WithValue(ctx, profileKey, profileFromClaims(token.Claims))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func writeUnauthorized(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
