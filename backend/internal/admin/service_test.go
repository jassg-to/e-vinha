package admin_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/admin"
)

// Pure-logic tests: permission and validation checks that return before any
// Firestore I/O. They run with a nil client and do NOT depend on the emulator.
// Emulator-backed integration tests live in service_integration_test.go.

func expectHTTPError(t *testing.T, err error, code int) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected HTTP %d error, got nil", code)
	}
	he, ok := err.(*admin.HTTPError)
	if !ok {
		t.Fatalf("expected *admin.HTTPError, got %T (%v)", err, err)
	}
	if he.Code != code {
		t.Fatalf("expected status %d, got %d (%s)", code, he.Code, he.Message)
	}
}

func TestListUsers_NoGestaoForbidden(t *testing.T) {
	svc := admin.NewService(nil)
	ctx := context.Background()

	_, err := svc.ListUsers(ctx, map[string]string{})
	expectHTTPError(t, err, 403)
}

func TestListUsers_OnlyOperationalRoleForbidden(t *testing.T) {
	svc := admin.NewService(nil)
	ctx := context.Background()

	_, err := svc.ListUsers(ctx, map[string]string{"almoco": "voluntario"})
	expectHTTPError(t, err, 403)
}

func TestPatchRoles_NoGestaoForbidden(t *testing.T) {
	svc := admin.NewService(nil)
	ctx := context.Background()

	_, err := svc.PatchRoles(ctx, pr("actor", "", map[string]string{}), "target",
		admin.RolesPayload{Almoco: json.RawMessage(`"voluntario"`)})
	expectHTTPError(t, err, 403)
}

func TestPatchRoles_DelegadorOutOfScopeAlmocoForbidden(t *testing.T) {
	svc := admin.NewService(nil)
	ctx := context.Background()

	_, err := svc.PatchRoles(ctx, pr("actor", "", map[string]string{"gestao": "delegador"}), "target",
		admin.RolesPayload{Almoco: json.RawMessage(`"voluntario"`)})
	expectHTTPError(t, err, 403)
}

func TestPatchRoles_DelegadorOutOfScopeAtendimentoForbidden(t *testing.T) {
	svc := admin.NewService(nil)
	ctx := context.Background()

	_, err := svc.PatchRoles(ctx, pr("actor", "", map[string]string{"gestao": "delegador"}), "target",
		admin.RolesPayload{Atendimento: json.RawMessage(`"voluntario"`)})
	expectHTTPError(t, err, 403)
}

func TestPatchRoles_DelegadorOutOfScopeMembrosForbidden(t *testing.T) {
	svc := admin.NewService(nil)
	ctx := context.Background()

	_, err := svc.PatchRoles(ctx, pr("actor", "", map[string]string{"gestao": "delegador"}), "target",
		admin.RolesPayload{Membros: json.RawMessage(`"voluntario"`)})
	expectHTTPError(t, err, 403)
}

func TestPatchRoles_DelegadorInScopeInvalidAlmocoValue(t *testing.T) {
	svc := admin.NewService(nil)
	ctx := context.Background()

	_, err := svc.PatchRoles(ctx, pr("actor", "", map[string]string{"gestao": "delegador", "almoco": "voluntario"}), "target",
		admin.RolesPayload{Almoco: json.RawMessage(`"naoexiste"`)})
	expectHTTPError(t, err, 400)
}

func TestPatchRoles_DelegadorSettingGestaoOnOtherForbidden(t *testing.T) {
	svc := admin.NewService(nil)
	ctx := context.Background()

	_, err := svc.PatchRoles(ctx, pr("actor", "", map[string]string{"gestao": "delegador"}), "target",
		admin.RolesPayload{Gestao: json.RawMessage(`"delegador"`)})
	expectHTTPError(t, err, 403)
}

func TestPatchRoles_DelegadorSelfPromoteToAdminForbidden(t *testing.T) {
	svc := admin.NewService(nil)
	ctx := context.Background()

	_, err := svc.PatchRoles(ctx, pr("self", "", map[string]string{"gestao": "delegador"}), "self",
		admin.RolesPayload{Gestao: json.RawMessage(`"admin"`)})
	expectHTTPError(t, err, 403)
}

func TestPatchRoles_AdminInvalidGestaoValue(t *testing.T) {
	svc := admin.NewService(nil)
	ctx := context.Background()

	_, err := svc.PatchRoles(ctx, pr("actor", "", map[string]string{"gestao": "admin"}), "target",
		admin.RolesPayload{Gestao: json.RawMessage(`"superadmin"`)})
	expectHTTPError(t, err, 400)
}

func TestPatchRoles_AdminInvalidAlmocoValue(t *testing.T) {
	svc := admin.NewService(nil)
	ctx := context.Background()

	_, err := svc.PatchRoles(ctx, pr("actor", "", map[string]string{"gestao": "admin"}), "target",
		admin.RolesPayload{Almoco: json.RawMessage(`"invalido"`)})
	expectHTTPError(t, err, 400)
}

func TestPatchRoles_AdminInvalidAtendimentoValue(t *testing.T) {
	svc := admin.NewService(nil)
	ctx := context.Background()

	_, err := svc.PatchRoles(ctx, pr("actor", "", map[string]string{"gestao": "admin"}), "target",
		admin.RolesPayload{Atendimento: json.RawMessage(`"chefe"`)})
	expectHTTPError(t, err, 400)
}

func TestPatchRoles_AdminInvalidMembrosValue(t *testing.T) {
	svc := admin.NewService(nil)
	ctx := context.Background()

	_, err := svc.PatchRoles(ctx, pr("actor", "", map[string]string{"gestao": "admin"}), "target",
		admin.RolesPayload{Membros: json.RawMessage(`"presidente"`)})
	expectHTTPError(t, err, 400)
}

func TestPatchRoles_MalformedGestaoJSON(t *testing.T) {
	svc := admin.NewService(nil)
	ctx := context.Background()

	_, err := svc.PatchRoles(ctx, pr("actor", "", map[string]string{"gestao": "admin"}), "target",
		admin.RolesPayload{Gestao: json.RawMessage(`{not-json`)})
	expectHTTPError(t, err, 400)
}

func TestPatchRoles_MalformedAlmocoJSON(t *testing.T) {
	svc := admin.NewService(nil)
	ctx := context.Background()

	_, err := svc.PatchRoles(ctx, pr("actor", "", map[string]string{"gestao": "admin"}), "target",
		admin.RolesPayload{Almoco: json.RawMessage(`{not-json`)})
	expectHTTPError(t, err, 400)
}

func TestPatchRoles_MalformedAtendimentoJSON(t *testing.T) {
	svc := admin.NewService(nil)
	ctx := context.Background()

	_, err := svc.PatchRoles(ctx, pr("actor", "", map[string]string{"gestao": "admin"}), "target",
		admin.RolesPayload{Atendimento: json.RawMessage(`{not-json`)})
	expectHTTPError(t, err, 400)
}

func TestPatchRoles_MalformedMembrosJSON(t *testing.T) {
	svc := admin.NewService(nil)
	ctx := context.Background()

	_, err := svc.PatchRoles(ctx, pr("actor", "", map[string]string{"gestao": "admin"}), "target",
		admin.RolesPayload{Membros: json.RawMessage(`{not-json`)})
	expectHTTPError(t, err, 400)
}

func TestGetAudit_NoGestaoForbidden(t *testing.T) {
	svc := admin.NewService(nil)
	ctx := context.Background()

	_, err := svc.GetAudit(ctx, map[string]string{}, "", "")
	expectHTTPError(t, err, 403)
}

func TestGetAudit_DelegadorForbidden(t *testing.T) {
	svc := admin.NewService(nil)
	ctx := context.Background()

	_, err := svc.GetAudit(ctx, map[string]string{"gestao": "delegador"}, "", "")
	expectHTTPError(t, err, 403)
}
