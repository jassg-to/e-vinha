package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/jassg-to/e-vinha/backend/internal/audit"
)

// HTTPError carries an HTTP status code alongside an error message.
type HTTPError struct {
	Code    int
	Message string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("%d: %s", e.Code, e.Message)
}

var (
	validGestao      = map[string]bool{"delegador": true, "admin": true}
	validAlmoco      = map[string]bool{"membro": true}
	validAtendimento = map[string]bool{"membro": true, "atendente": true}
)

// Service holds the Firestore client and implements admin business logic.
type Service struct {
	fs *firestore.Client
}

// NewService creates a new Service.
func NewService(fs *firestore.Client) *Service {
	return &Service{fs: fs}
}

// SyncUser creates or updates users/{uid}. The first user becomes admin atomically.
func (s *Service) SyncUser(ctx context.Context, uid, displayName, email, photoURL string) (*UserDoc, error) {
	var doc *UserDoc

	err := s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		userRef := s.fs.Collection("users").Doc(uid)
		snap, err := tx.Get(userRef)

		if err != nil && status.Code(err) != codes.NotFound {
			return err
		}

		now := time.Now().UTC()

		if status.Code(err) == codes.NotFound {
			roles := map[string]string{}

			// Check if this is the very first user (atomic within the transaction).
			colSnap, err := tx.Documents(s.fs.Collection("users")).GetAll()
			if err != nil {
				return err
			}
			if len(colSnap) == 0 {
				roles["gestao"] = "admin"
			}

			doc = &UserDoc{
				UID:         uid,
				DisplayName: displayName,
				Email:       email,
				PhotoURL:    photoURL,
				Roles:       roles,
				CreatedAt:   now,
				LastLoginAt: now,
			}
			return tx.Set(userRef, map[string]interface{}{
				"uid":         doc.UID,
				"displayName": doc.DisplayName,
				"email":       doc.Email,
				"photoURL":    doc.PhotoURL,
				"roles":       doc.Roles,
				"createdAt":   doc.CreatedAt,
				"lastLoginAt": doc.LastLoginAt,
			})
		}

		// Returning user — preserve roles, update lastLoginAt only.
		existing := snapToUserDoc(snap)
		existing.LastLoginAt = now
		doc = existing
		return tx.Update(userRef, []firestore.Update{
			{Path: "lastLoginAt", Value: now},
		})
	})

	if err != nil {
		return nil, err
	}
	return doc, nil
}

// ListUsers returns all users. Requires roles.gestao to be present (any value).
func (s *Service) ListUsers(ctx context.Context, callerRoles map[string]string) ([]*UserDoc, error) {
	if _, ok := callerRoles["gestao"]; !ok {
		return nil, &HTTPError{Code: http.StatusForbidden, Message: "acesso negado"}
	}

	snaps, err := s.fs.Collection("users").Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}

	users := make([]*UserDoc, 0, len(snaps))
	for _, snap := range snaps {
		users = append(users, snapToUserDoc(snap))
	}
	return users, nil
}

// parseRoleValue interprets a json.RawMessage role field:
// - empty (key absent) → present=false, no-op
// - "null" (explicit JSON null) → present=true, value=nil (remove)
// - `"membro"` etc. → present=true, value=&string (set)
func parseRoleValue(raw json.RawMessage) (present bool, value *string, err error) {
	if len(raw) == 0 {
		return false, nil, nil
	}
	if string(raw) == "null" {
		return true, nil, nil
	}
	var s string
	if err = json.Unmarshal(raw, &s); err != nil {
		return true, nil, err
	}
	return true, &s, nil
}

// PatchRoles updates module roles for a target user.
// Permission rules:
//   - caller must have roles.gestao present (any value)
//   - mutating roles.gestao on others requires roles.gestao == "admin"
//   - exception: caller may self-demote (actor == target, gestao set to null) regardless of level
//   - delegador may only touch almoco/atendimento for modules they themselves own
//
// The write path always runs inside a RunTransaction so the last-admin check
// is atomic with the mutation and the audit entry.
func (s *Service) PatchRoles(ctx context.Context, actorUID string, callerRoles map[string]string, targetUID string, payload RolesPayload) (*UserDoc, error) {
	callerGestao, hasGestao := callerRoles["gestao"]
	if !hasGestao {
		return nil, &HTTPError{Code: http.StatusForbidden, Message: "acesso negado"}
	}

	gestaoPresent, gestaoValue, err := parseRoleValue(payload.Gestao)
	if err != nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "valor inválido para roles.gestao"}
	}
	almocoPresent, almocoValue, err := parseRoleValue(payload.Almoco)
	if err != nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "valor inválido para roles.almoco"}
	}
	atendimentoPresent, atendimentoValue, err := parseRoleValue(payload.Atendimento)
	if err != nil {
		return nil, &HTTPError{Code: http.StatusBadRequest, Message: "valor inválido para roles.atendimento"}
	}

	if gestaoPresent && gestaoValue != nil {
		if !validGestao[*gestaoValue] {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("valor inválido para roles.gestao: %q", *gestaoValue)}
		}
	}
	if almocoPresent && almocoValue != nil {
		if !validAlmoco[*almocoValue] {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("valor inválido para roles.almoco: %q", *almocoValue)}
		}
	}
	if atendimentoPresent && atendimentoValue != nil {
		if !validAtendimento[*atendimentoValue] {
			return nil, &HTTPError{Code: http.StatusBadRequest, Message: fmt.Sprintf("valor inválido para roles.atendimento: %q", *atendimentoValue)}
		}
	}

	if gestaoPresent {
		selfDemote := actorUID == targetUID && gestaoValue == nil
		if callerGestao != "admin" && !selfDemote {
			return nil, &HTTPError{Code: http.StatusForbidden, Message: "apenas admin pode alterar roles.gestao"}
		}
	}
	if callerGestao == "delegador" {
		if almocoPresent {
			if _, ok := callerRoles["almoco"]; !ok {
				return nil, &HTTPError{Code: http.StatusForbidden, Message: "delegador não possui roles.almoco"}
			}
		}
		if atendimentoPresent {
			if _, ok := callerRoles["atendimento"]; !ok {
				return nil, &HTTPError{Code: http.StatusForbidden, Message: "delegador não possui roles.atendimento"}
			}
		}
	}

	if !gestaoPresent && !almocoPresent && !atendimentoPresent {
		userRef := s.fs.Collection("users").Doc(targetUID)
		snap, err := userRef.Get(ctx)
		if err != nil {
			return nil, err
		}
		return snapToUserDoc(snap), nil
	}

	var doc *UserDoc
	err = s.fs.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		userRef := s.fs.Collection("users").Doc(targetUID)
		snap, err := tx.Get(userRef)
		if err != nil {
			return err
		}
		target := snapToUserDoc(snap)

		// Last-admin protection: if demoting the target out of "admin", confirm another admin remains.
		if gestaoPresent && target.Roles["gestao"] == "admin" {
			newIsAdmin := gestaoValue != nil && *gestaoValue == "admin"
			if !newIsAdmin {
				adminSnaps, err := tx.Documents(
					s.fs.Collection("users").Where("roles.gestao", "==", "admin"),
				).GetAll()
				if err != nil {
					return err
				}
				otherAdmins := 0
				for _, as := range adminSnaps {
					if as.Ref.ID != targetUID {
						otherAdmins++
					}
				}
				if otherAdmins == 0 {
					return &HTTPError{Code: http.StatusConflict, Message: "não é possível remover o último admin"}
				}
			}
		}

		updates := []firestore.Update{}
		auditActions := []string{}

		if gestaoPresent {
			old := target.Roles["gestao"]
			if old == "" {
				old = "null"
			}
			if gestaoValue == nil {
				updates = append(updates, firestore.Update{Path: "roles.gestao", Value: firestore.Delete})
				auditActions = append(auditActions, fmt.Sprintf("roles.gestao: %s → null", old))
				delete(target.Roles, "gestao")
			} else {
				updates = append(updates, firestore.Update{Path: "roles.gestao", Value: *gestaoValue})
				auditActions = append(auditActions, fmt.Sprintf("roles.gestao: %s → %s", old, *gestaoValue))
				target.Roles["gestao"] = *gestaoValue
			}
		}
		if almocoPresent {
			old := target.Roles["almoco"]
			if old == "" {
				old = "null"
			}
			if almocoValue == nil {
				updates = append(updates, firestore.Update{Path: "roles.almoco", Value: firestore.Delete})
				auditActions = append(auditActions, fmt.Sprintf("roles.almoco: %s → null", old))
				delete(target.Roles, "almoco")
			} else {
				updates = append(updates, firestore.Update{Path: "roles.almoco", Value: *almocoValue})
				auditActions = append(auditActions, fmt.Sprintf("roles.almoco: %s → %s", old, *almocoValue))
				target.Roles["almoco"] = *almocoValue
			}
		}
		if atendimentoPresent {
			old := target.Roles["atendimento"]
			if old == "" {
				old = "null"
			}
			if atendimentoValue == nil {
				updates = append(updates, firestore.Update{Path: "roles.atendimento", Value: firestore.Delete})
				auditActions = append(auditActions, fmt.Sprintf("roles.atendimento: %s → null", old))
				delete(target.Roles, "atendimento")
			} else {
				updates = append(updates, firestore.Update{Path: "roles.atendimento", Value: *atendimentoValue})
				auditActions = append(auditActions, fmt.Sprintf("roles.atendimento: %s → %s", old, *atendimentoValue))
				target.Roles["atendimento"] = *atendimentoValue
			}
		}

		if err := tx.Update(userRef, updates); err != nil {
			return err
		}
		for _, action := range auditActions {
			if err := tx.Create(s.fs.Collection(audit.Collection).NewDoc(), audit.Data(actorUID, "user", targetUID, action)); err != nil {
				return err
			}
		}

		doc = target
		return nil
	})

	if err != nil {
		return nil, err
	}
	return doc, nil
}

// GetAudit returns audit entries filtered by actorUid or targetUid. Requires roles.gestao == "admin".
func (s *Service) GetAudit(ctx context.Context, callerRoles map[string]string, actorUID, targetUID string) ([]*AuditEntry, error) {
	if callerRoles["gestao"] != "admin" {
		return nil, &HTTPError{Code: http.StatusForbidden, Message: "acesso negado"}
	}

	q := s.fs.Collection(audit.Collection).OrderBy("timestamp", firestore.Desc)

	if actorUID != "" {
		q = s.fs.Collection(audit.Collection).
			Where("actorUid", "==", actorUID).
			OrderBy("timestamp", firestore.Desc)
	} else if targetUID != "" {
		q = s.fs.Collection(audit.Collection).
			Where("targetUid", "==", targetUID).
			OrderBy("timestamp", firestore.Desc)
	}

	snaps, err := q.Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}

	entries := make([]*AuditEntry, 0, len(snaps))
	for _, snap := range snaps {
		e := &AuditEntry{ID: snap.Ref.ID}
		snap.DataTo(e)
		entries = append(entries, e)
	}
	return entries, nil
}

// getUserDoc fetches a single user document by UID.
func (s *Service) getUserDoc(ctx context.Context, uid string) (*UserDoc, error) {
	snap, err := s.fs.Collection("users").Doc(uid).Get(ctx)
	if err != nil {
		return nil, err
	}
	return snapToUserDoc(snap), nil
}

// snapToUserDoc converts a Firestore DocumentSnapshot to a UserDoc.
func snapToUserDoc(snap *firestore.DocumentSnapshot) *UserDoc {
	doc := &UserDoc{UID: snap.Ref.ID, Roles: map[string]string{}}
	data := snap.Data()

	if v, ok := data["displayName"].(string); ok {
		doc.DisplayName = v
	}
	if v, ok := data["email"].(string); ok {
		doc.Email = v
	}
	if v, ok := data["photoURL"].(string); ok {
		doc.PhotoURL = v
	}
	if v, ok := data["roles"].(map[string]interface{}); ok {
		for k, val := range v {
			if s, ok := val.(string); ok {
				doc.Roles[k] = s
			}
		}
	}
	if v, ok := data["createdAt"].(time.Time); ok {
		doc.CreatedAt = v
	}
	if v, ok := data["lastLoginAt"].(time.Time); ok {
		doc.LastLoginAt = v
	}
	return doc
}
