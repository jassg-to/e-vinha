package admin_test

import (
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/jassg-to/e-vinha/backend/internal/admin"
	"google.golang.org/api/option"
)

// Integration tests that exercise Firestore transactions, batches and queries.
// These require the local Firestore emulator on localhost:8080 and skip when
// it is not reachable. Pure permission/validation tests live in service_test.go
// and run unconditionally.
//
// See .claude/conventions/testing.md §1 (regra de ouro) — unit and integration tests must stay in separate
// files; the emulator-skip pattern should never gate pure-logic tests.

// newTestClient connects to the Firestore emulator. Skips when unreachable.
// Shared with handler_test.go via the admin_test package.
func newTestClient(t *testing.T) *firestore.Client {
	t.Helper()
	if _, err := net.DialTimeout("tcp", "localhost:8080", 2*time.Second); err != nil {
		t.Skipf("firestore emulator not reachable: %v", err)
	}
	ctx := context.Background()
	client, err := firestore.NewClient(ctx, "test-evinha",
		option.WithEndpoint("localhost:8080"),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Skipf("firestore emulator unavailable: %v", err)
	}
	return client
}

// clearCollection deletes all documents in a collection for test isolation.
func clearCollection(t *testing.T, client *firestore.Client, col string) {
	t.Helper()
	ctx := context.Background()
	snaps, err := client.Collection(col).Documents(ctx).GetAll()
	if err != nil {
		return
	}
	for _, s := range snaps {
		s.Ref.Delete(ctx)
	}
}

func TestSyncUser_FirstUserBecomesAdmin(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "users")
	clearCollection(t, client, "audit")

	svc := admin.NewService(client)
	ctx := context.Background()

	doc, err := svc.SyncUser(ctx, "uid-1", "Alice", "alice@example.com", "")
	if err != nil {
		t.Fatalf("SyncUser error: %v", err)
	}
	if got := doc.Roles["gestao"]; got != "admin" {
		t.Errorf("expected roles.gestao=admin for first user, got %q", got)
	}

	// Verify the raw Firestore document does not contain the legacy `role` field.
	snap, err := client.Collection("users").Doc("uid-1").Get(ctx)
	if err != nil {
		t.Fatalf("get raw doc: %v", err)
	}
	data := snap.Data()
	if _, ok := data["role"]; ok {
		t.Errorf("expected raw doc to omit legacy `role` field, got data=%v", data)
	}
}

func TestSyncUser_SubsequentUserHasEmptyRoles(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "users")
	clearCollection(t, client, "audit")

	svc := admin.NewService(client)
	ctx := context.Background()

	if _, err := svc.SyncUser(ctx, "uid-admin", "Admin", "admin@example.com", ""); err != nil {
		t.Fatalf("seed admin: %v", err)
	}

	doc, err := svc.SyncUser(ctx, "uid-2", "Bob", "bob@example.com", "")
	if err != nil {
		t.Fatalf("SyncUser error: %v", err)
	}
	if len(doc.Roles) != 0 {
		t.Errorf("expected empty roles for subsequent user, got %v", doc.Roles)
	}

	snap, err := client.Collection("users").Doc("uid-2").Get(ctx)
	if err != nil {
		t.Fatalf("get raw doc: %v", err)
	}
	data := snap.Data()
	if _, ok := data["role"]; ok {
		t.Errorf("expected raw doc to omit legacy `role` field, got data=%v", data)
	}
}

func TestSyncUser_ReturningUserUpdatesOnlyLastLoginAt(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "users")
	clearCollection(t, client, "audit")

	svc := admin.NewService(client)
	ctx := context.Background()

	first, _ := svc.SyncUser(ctx, "uid-1", "Alice", "alice@example.com", "")
	time.Sleep(10 * time.Millisecond)
	second, err := svc.SyncUser(ctx, "uid-1", "Alice Changed", "alice@example.com", "")
	if err != nil {
		t.Fatalf("SyncUser error: %v", err)
	}

	if second.Roles["gestao"] != first.Roles["gestao"] {
		t.Errorf("roles.gestao changed on re-login: was %q, now %q",
			first.Roles["gestao"], second.Roles["gestao"])
	}
	if len(second.Roles) != len(first.Roles) {
		t.Errorf("roles size changed on re-login: was %d, now %d",
			len(first.Roles), len(second.Roles))
	}
	if !second.LastLoginAt.After(first.LastLoginAt) {
		t.Errorf("lastLoginAt not updated")
	}
	if second.DisplayName != "Alice" {
		t.Errorf("displayName was updated (should not be): %q", second.DisplayName)
	}
}

func TestListUsers_AdminCanList(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "users")

	svc := admin.NewService(client)
	ctx := context.Background()
	svc.SyncUser(ctx, "uid-1", "Alice", "alice@example.com", "")

	users, err := svc.ListUsers(ctx, map[string]string{"gestao": "admin"})
	if err != nil {
		t.Fatalf("ListUsers error: %v", err)
	}
	if len(users) == 0 {
		t.Error("expected at least one user")
	}
}

func TestListUsers_DelegadorCanList(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "users")

	svc := admin.NewService(client)
	ctx := context.Background()
	svc.SyncUser(ctx, "uid-1", "Alice", "alice@example.com", "")

	users, err := svc.ListUsers(ctx, map[string]string{"gestao": "delegador"})
	if err != nil {
		t.Fatalf("ListUsers error: %v", err)
	}
	if len(users) == 0 {
		t.Error("expected at least one user")
	}
}

func TestPatchRoles_LastAdminConflict_OnGestaoDemote(t *testing.T) {
	t.Run("remove gestao when sole admin", func(t *testing.T) {
		client := newTestClient(t)
		defer client.Close()
		clearCollection(t, client, "users")
		clearCollection(t, client, "audit")

		svc := admin.NewService(client)
		ctx := context.Background()

		svc.SyncUser(ctx, "uid-admin", "Admin", "admin@example.com", "")

		_, err := svc.PatchRoles(ctx, "uid-admin",
			map[string]string{"gestao": "admin"}, "uid-admin",
			admin.RolesPayload{Gestao: json.RawMessage(`null`)})
		if err == nil {
			t.Fatal("expected conflict error")
		}
		he, ok := err.(*admin.HTTPError)
		if !ok || he.Code != 409 {
			t.Errorf("expected 409, got %v", err)
		}
	})

	t.Run("downgrade gestao to delegador when sole admin", func(t *testing.T) {
		client := newTestClient(t)
		defer client.Close()
		clearCollection(t, client, "users")
		clearCollection(t, client, "audit")

		svc := admin.NewService(client)
		ctx := context.Background()

		svc.SyncUser(ctx, "uid-admin", "Admin", "admin@example.com", "")

		_, err := svc.PatchRoles(ctx, "uid-admin",
			map[string]string{"gestao": "admin"}, "uid-admin",
			admin.RolesPayload{Gestao: json.RawMessage(`"delegador"`)})
		if err == nil {
			t.Fatal("expected conflict error")
		}
		he, ok := err.(*admin.HTTPError)
		if !ok || he.Code != 409 {
			t.Errorf("expected 409, got %v", err)
		}
	})
}

func TestPatchRoles_DelegadorSelfDemote_HappyPath(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "users")
	clearCollection(t, client, "audit")

	svc := admin.NewService(client)
	ctx := context.Background()

	// Seed admin + second user.
	svc.SyncUser(ctx, "uid-admin", "Admin", "admin@example.com", "")
	svc.SyncUser(ctx, "uid-deleg", "Deleg", "deleg@example.com", "")

	// Promote second user to delegador via admin caller.
	if _, err := svc.PatchRoles(ctx, "uid-admin",
		map[string]string{"gestao": "admin"}, "uid-deleg",
		admin.RolesPayload{Gestao: json.RawMessage(`"delegador"`)}); err != nil {
		t.Fatalf("promote to delegador: %v", err)
	}

	// Delegador self-demotes (sets own gestao to null).
	doc, err := svc.PatchRoles(ctx, "uid-deleg",
		map[string]string{"gestao": "delegador"}, "uid-deleg",
		admin.RolesPayload{Gestao: json.RawMessage(`null`)})
	if err != nil {
		t.Fatalf("self-demote PatchRoles error: %v", err)
	}
	if _, ok := doc.Roles["gestao"]; ok {
		t.Errorf("expected roles.gestao removed, got %v", doc.Roles)
	}

	// Verify audit entry was written with the expected action string.
	entries, err := svc.GetAudit(ctx,
		map[string]string{"gestao": "admin"}, "", "uid-deleg")
	if err != nil {
		t.Fatalf("GetAudit error: %v", err)
	}
	found := false
	for _, e := range entries {
		if e.Action == "roles.gestao: delegador → null" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected audit entry 'roles.gestao: delegador → null', got %+v", entries)
	}
}

func TestGetAudit_AdminCanList(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "audit")

	svc := admin.NewService(client)
	ctx := context.Background()

	entries, err := svc.GetAudit(ctx, map[string]string{"gestao": "admin"}, "", "")
	if err != nil {
		t.Fatalf("GetAudit error: %v", err)
	}
	_ = entries
}

func TestWriteAudit_PersistsEntry(t *testing.T) {
	client := newTestClient(t)
	defer client.Close()
	clearCollection(t, client, "users")
	clearCollection(t, client, "audit")

	svc := admin.NewService(client)
	ctx := context.Background()

	svc.SyncUser(ctx, "uid-admin", "Admin", "admin@example.com", "")
	svc.SyncUser(ctx, "uid-2", "Bob", "bob@example.com", "")

	_, err := svc.PatchRoles(ctx, "uid-admin",
		map[string]string{"gestao": "admin"}, "uid-2",
		admin.RolesPayload{Gestao: json.RawMessage(`"delegador"`)})
	if err != nil {
		t.Fatalf("PatchRoles error: %v", err)
	}

	entries, err := svc.GetAudit(ctx, map[string]string{"gestao": "admin"}, "", "uid-2")
	if err != nil {
		t.Fatalf("GetAudit error: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("expected at least one audit entry after PatchRoles")
	}
	if entries[0].TargetUID != "uid-2" {
		t.Errorf("expected targetUid=uid-2, got %q", entries[0].TargetUID)
	}
	if entries[0].Action != "roles.gestao: null → delegador" {
		t.Errorf("expected action 'roles.gestao: null → delegador', got %q", entries[0].Action)
	}
}
