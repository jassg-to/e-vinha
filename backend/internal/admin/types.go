package admin

import (
	"encoding/json"
	"time"
)

// UserDoc represents the users/{uid} Firestore document.
type UserDoc struct {
	UID         string            `json:"uid"`
	DisplayName string            `json:"displayName"`
	Email       string            `json:"email"`
	PhotoURL    string            `json:"photoURL"`
	Roles       map[string]string `json:"roles"` // {"gestao":"admin","almoco":"membro"} or empty
	CreatedAt   time.Time         `json:"createdAt"`
	LastLoginAt time.Time         `json:"lastLoginAt"`
}

// RolesPayload sets or removes module roles.
// json.RawMessage distinguishes absent key (no-op) from explicit JSON null (remove).
type RolesPayload struct {
	Gestao      json.RawMessage `json:"gestao"`      // "delegador" | "admin" | null | absent
	Almoco      json.RawMessage `json:"almoco"`      // "membro" | null | absent
	Atendimento json.RawMessage `json:"atendimento"` // "membro" | "atendente" | null | absent
}

// AuditEntry represents a document in the audit/{autoId} collection.
type AuditEntry struct {
	ID         string    `json:"id"`
	ActorUID   string    `json:"actorUid"`
	EntityType string    `json:"entityType"` // "user" | "evento" | "produto" — discrimina o tipo da entidade alvo
	TargetUID  string    `json:"targetUid"`  // id genérico da entidade alvo (uid de usuário, eventoId, ...)
	Action     string    `json:"action"`     // e.g. "roles.almoco: null → membro"
	Timestamp  time.Time `json:"timestamp"`
}
