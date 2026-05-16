package admin

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	mw "github.com/jassg-to/e-vinha/backend/internal/middleware"
)

type ctxKey string

const (
	callerRolesKey ctxKey = "callerRoles"
)

// Handler wires the admin service to HTTP routes.
type Handler struct {
	svc *Service
}

// NewHandler creates a new Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Router mounts all admin routes. The auth middleware must be applied by the caller.
func (h *Handler) Router() chi.Router {
	r := chi.NewRouter()
	r.Post("/auth/sync", h.syncUser)
	r.Group(func(r chi.Router) {
		r.Use(InjectCallerInfo(h.svc))
		r.Get("/users", h.listUsers)
		r.Patch("/users/{uid}/roles", h.patchRoles)
		r.Get("/audit", h.getAudit)
	})
	return r
}

// POST /api/v1/auth/sync
func (h *Handler) syncUser(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DisplayName string `json:"displayName"`
		Email       string `json:"email"`
		PhotoURL    string `json:"photoURL"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}

	uid := mw.UIDFromContext(r.Context())
	doc, err := h.svc.SyncUser(r.Context(), uid, body.DisplayName, body.Email, body.PhotoURL)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

// GET /api/v1/users
func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request) {
	callerRoles := rolesFromCtx(r.Context())
	users, err := h.svc.ListUsers(r.Context(), callerRoles)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

// PATCH /api/v1/users/{uid}/roles
func (h *Handler) patchRoles(w http.ResponseWriter, r *http.Request) {
	var payload RolesPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "corpo inválido")
		return
	}

	actorUID := mw.UIDFromContext(r.Context())
	callerRoles := rolesFromCtx(r.Context())
	targetUID := chi.URLParam(r, "uid")

	doc, err := h.svc.PatchRoles(r.Context(), actorUID, callerRoles, targetUID, payload)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

// GET /api/v1/audit
func (h *Handler) getAudit(w http.ResponseWriter, r *http.Request) {
	callerRoles := rolesFromCtx(r.Context())
	actorUID := r.URL.Query().Get("actorUid")
	targetUID := r.URL.Query().Get("targetUid")

	entries, err := h.svc.GetAudit(r.Context(), callerRoles, actorUID, targetUID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entries)
}

// InjectCallerInfo loads the caller's UserDoc from Firestore and injects
// roles into the context. Must run after the auth middleware.
func InjectCallerInfo(svc *Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			uid := mw.UIDFromContext(r.Context())
			if uid != "" {
				doc, err := svc.getUserDoc(r.Context(), uid)
				if err == nil && doc != nil {
					ctx := context.WithValue(r.Context(), callerRolesKey, doc.Roles)
					r = r.WithContext(ctx)
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func rolesFromCtx(ctx context.Context) map[string]string {
	v, _ := ctx.Value(callerRolesKey).(map[string]string)
	if v == nil {
		return map[string]string{}
	}
	return v
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeServiceError(w http.ResponseWriter, err error) {
	if he, ok := err.(*HTTPError); ok {
		writeError(w, he.Code, he.Message)
		return
	}
	writeError(w, http.StatusInternalServerError, "erro interno")
}
