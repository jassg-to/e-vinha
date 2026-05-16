package main

import (
	"context"
	"log"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/joho/godotenv"

	"github.com/jassg-to/e-vinha/backend/internal/admin"
	"github.com/jassg-to/e-vinha/backend/internal/almoco"
	"github.com/jassg-to/e-vinha/backend/internal/atendimento"
	"github.com/jassg-to/e-vinha/backend/internal/config"
	fbclient "github.com/jassg-to/e-vinha/backend/internal/firebase"
	authmw "github.com/jassg-to/e-vinha/backend/internal/middleware"
)

func main() {
	// Load .env if present; ignore error when file is absent (production).
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("configuration error: %v", err)
	}

	ctx := context.Background()
	if err := fbclient.Init(ctx, cfg.FirebaseProjectID); err != nil {
		log.Fatalf("firebase init error: %v", err)
	}

	svc := admin.NewService(fbclient.FirestoreClient())
	adminHandler := admin.NewHandler(svc)

	almocoSvc := almoco.NewService(fbclient.FirestoreClient())
	almocoHandler := almoco.NewHandler(almocoSvc)

	r := chi.NewRouter()
	r.Use(chimw.Logger)
	r.Use(chimw.Recoverer)
	r.Use(corsMiddleware(cfg.FrontendOrigins, cfg.CORSPreviewPrefix))

	// All API routes require a valid Firebase ID token.
	r.Route("/api/v1", func(r chi.Router) {
		r.Use(authmw.Authenticator(fbclient.AuthClient()))
		r.Mount("/", adminHandler.Router())
		r.Mount("/almoco", almocoHandler.Router())
		r.Mount("/atendimento", atendimento.Router())
	})

	addr := ":" + cfg.Port
	log.Printf("listening on %s", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

// corsMiddleware reflects the Origin header only for allowed origins.
// Allowed: origins in FRONTEND_ORIGINS list OR Firebase Hosting preview channels
// matching `{previewPrefix}<channel>-<hash>.web.app` (e.g. `https://test-evinha--pr-1-abc.web.app`).
// Prefix + ".web.app" suffix together anchor both ends — neither alone is safe.
// Never reflects an arbitrary origin.
func corsMiddleware(allowedOrigins []string, previewPrefix string) func(http.Handler) http.Handler {
	isAllowed := func(origin string) bool {
		for _, allowed := range allowedOrigins {
			if origin == allowed {
				return true
			}
		}
		return previewPrefix != "" &&
			strings.HasPrefix(origin, previewPrefix) &&
			strings.HasSuffix(origin, ".web.app")
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" && isAllowed(origin) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.Header().Set("Access-Control-Max-Age", "3600")
				w.Header().Set("Vary", "Origin")
			}

			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
