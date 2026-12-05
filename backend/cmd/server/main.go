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
	"github.com/jassg-to/e-vinha/backend/internal/membros"
	authmw "github.com/jassg-to/e-vinha/backend/internal/middleware"
	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
	"github.com/jassg-to/e-vinha/backend/internal/pessoasmerge"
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

	pessoasSvc := pessoas.NewService(fbclient.FirestoreClient())
	pessoasHandler := pessoas.NewHandler(pessoasSvc)

	svc := admin.NewService(fbclient.FirestoreClient())
	adminHandler := admin.NewHandler(svc).ComStream(admin.NewStreamService(fbclient.FirestoreClient(), svc, pessoasSvc))

	almocoSvc := almoco.NewService(fbclient.FirestoreClient())
	almocoHandler := almoco.NewHandler(almocoSvc)

	atendimentoSvc := atendimento.NewService(fbclient.FirestoreClient())
	atendimentoHandler := atendimento.NewHandler(atendimentoSvc)

	pessoasMergeSvc := pessoasmerge.NewService(fbclient.FirestoreClient())
	pessoasMergeHandler := pessoasmerge.NewHandler(pessoasMergeSvc)

	membrosSvc := membros.NewService(fbclient.FirestoreClient())
	membrosHandler := membros.NewHandler(membrosSvc)

	r := chi.NewRouter()
	r.Use(chimw.Logger)
	r.Use(chimw.Recoverer)
	r.Use(corsMiddleware(cfg.FrontendOrigins, cfg.CORSPreviewPrefix))

	// Liveness pública: fora de /api/v1, sem auth e sem I/O (nada de Firestore
	// nem Auth) — responde mesmo com dependências fora do ar.
	// Path é /health, não /healthz: o Cloud Run reserva paths terminados em "z"
	// (known-issues, "Reserved URL paths") e devolve 404 antes de chegar aqui.
	r.Get("/health", health)

	// All API routes require a valid Firebase ID token. InjectPrincipal
	// resolve uid→pessoaId→roles e injeta no context — só injeta, nunca barra
	// (D11): /auth/sync roda sem Pessoa existente ainda, então o gate
	// RequirePrincipal fica em cada Router() de pacote, não aqui (R2-B1).
	r.Route("/api/v1", func(r chi.Router) {
		r.Use(authmw.Authenticator(fbclient.AuthClient()))
		r.Use(pessoas.InjectPrincipal(pessoasSvc))
		r.Mount("/", adminHandler.Router())
		r.Mount("/almoco", almocoHandler.Router())
		r.Mount("/atendimento", atendimentoHandler.Router())
		r.Mount("/pessoas", pessoasHandler.Router(pessoasMergeHandler.Router(), adminHandler.RolesHandler()))
		r.Mount("/membros", membrosHandler.Router())
	})

	addr := ":" + cfg.Port
	log.Printf("listening on %s", addr)
	// http.ListenAndServe puro, sem WriteTimeout de propósito — um
	// WriteTimeout global cortaria /users/stream (SSE de longa duração,
	// AD-065) no meio de uma sessão. A rotação do próprio stream (D5) já
	// fecha a conexão bem antes do timeout de request do Cloud Run.
	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

// health responde 200 "ok" sem tocar em Firestore/Auth.
func health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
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
