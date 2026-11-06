package admin

import (
	"encoding/json"
	"time"
)

// UserDoc represents the users/{uid} Firestore document — perfil do login.
// Papéis não vivem mais aqui (D1): PessoaID aponta para pessoas/{id}, a única
// portadora de roles. Todo login tem PessoaID sempre preenchido.
type UserDoc struct {
	UID         string    `json:"uid"`
	DisplayName string    `json:"displayName"`
	Email       string    `json:"email"`
	PhotoURL    string    `json:"photoURL"`
	PessoaID    string    `json:"pessoaId"`
	CreatedAt   time.Time `json:"createdAt"`
	LastLoginAt time.Time `json:"lastLoginAt"`
}

// LoginInfo é um login vinculado a uma Pessoa — usado dentro de PessoaUsuario
// para listar, no painel admin, quais logins pertencem a cada pessoa.
type LoginInfo struct {
	UID         string    `json:"uid"`
	DisplayName string    `json:"displayName"`
	Email       string    `json:"email"`
	PhotoURL    string    `json:"photoURL"`
	CreatedAt   time.Time `json:"createdAt"`
	LastLoginAt time.Time `json:"lastLoginAt"`
}

// PessoaUsuario é uma linha da lista de usuários do painel admin: uma Pessoa
// com os papéis dela (fonte única, D1) e os logins vinculados a ela. Resposta
// de GET /users (lista), PATCH /pessoas/{pessoaId}/roles e POST|DELETE
// /users/{uid}/vinculo (a pessoa resultante).
type PessoaUsuario struct {
	PessoaID string            `json:"pessoaId"`
	Nome     string            `json:"nome"`
	Roles    map[string]string `json:"roles"`
	Logins   []LoginInfo       `json:"logins"`
	// Versao é o UpdateTime de pessoas/{id} em µs Unix; o cliente usa para não
	// regredir linha (D10, realtime-painel-admin).
	Versao int64 `json:"versao"`
}

// SessaoDoc é a resposta de POST /auth/sync: a sessão resolvida do login —
// identidade do login (uid) + identidade canônica (pessoaId, nome) + papéis
// da pessoa. Primeiro paint do SPA antes dos listeners encadeados (D9)
// assumirem.
type SessaoDoc struct {
	UID         string            `json:"uid"`
	PessoaID    string            `json:"pessoaId"`
	Nome        string            `json:"nome"`
	Roles       map[string]string `json:"roles"`
	CreatedAt   time.Time         `json:"createdAt"`
	LastLoginAt time.Time         `json:"lastLoginAt"`
}

// RolesPayload sets or removes module roles.
// json.RawMessage distinguishes absent key (no-op) from explicit JSON null (remove).
type RolesPayload struct {
	Gestao      json.RawMessage `json:"gestao"`      // "delegador" | "admin" | null | absent
	Almoco      json.RawMessage `json:"almoco"`      // "voluntario" | null | absent
	Atendimento json.RawMessage `json:"atendimento"` // "voluntario" | "atendente" | null | absent
	Membros     json.RawMessage `json:"membros"`     // "voluntario" | "secretario" | null | absent
}

// AuditEntry represents a document in the audit/{autoId} collection. Sem tags
// firestore: snap.DataTo casa os campos Go com os do documento por nome
// case-insensitive — ActorPessoaID↔actorPessoaId, ActorNome↔actorNome,
// TargetID↔targetId (D8; conferido por teste de round-trip, R2-N16).
type AuditEntry struct {
	ID            string    `json:"id"`
	ActorPessoaID string    `json:"actorPessoaId"`
	ActorNome     string    `json:"actorNome"`  // snapshot do nome no momento da ação
	EntityType    string    `json:"entityType"` // "pessoa" | "evento" | "produto" — discrimina o tipo da entidade alvo
	TargetID      string    `json:"targetId"`   // id genérico da entidade alvo (pessoaId, eventoId, ...)
	Action        string    `json:"action"`     // e.g. "roles.almoco: null → voluntario"
	Timestamp     time.Time `json:"timestamp"`
}
