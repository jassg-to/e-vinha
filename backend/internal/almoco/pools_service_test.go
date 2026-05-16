package almoco_test

import (
	"context"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/almoco"
)

// Unit tests: permissão (403) e validação (400) de UpdatePools.
// Client nil — rodam sem emulator (regras checadas antes de qualquer I/O).

func TestUpdatePools_NoAlmocoForbidden(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.UpdatePools(context.Background(), "actor", map[string]string{}, "ev-1",
		almoco.UpdatePoolsPayload{TradicionalWalkinRemaining: floatPtr(10)})
	expectHTTPError(t, err, 403)
}

func TestUpdatePools_NoFieldsBadRequest(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.UpdatePools(context.Background(), "actor", almocoRoles(), "ev-1",
		almoco.UpdatePoolsPayload{})
	expectHTTPError(t, err, 400)
}

func TestUpdatePools_NegativeTradicionalBadRequest(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.UpdatePools(context.Background(), "actor", almocoRoles(), "ev-1",
		almoco.UpdatePoolsPayload{TradicionalWalkinRemaining: floatPtr(-1)})
	expectHTTPError(t, err, 400)
}

func TestUpdatePools_NegativeSiplesBadRequest(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.UpdatePools(context.Background(), "actor", almocoRoles(), "ev-1",
		almoco.UpdatePoolsPayload{SimplesWalkinRemaining: floatPtr(-1)})
	expectHTTPError(t, err, 400)
}

func TestUpdatePools_NegativeVeganBadRequest(t *testing.T) {
	svc := almoco.NewService(nil)
	_, err := svc.UpdatePools(context.Background(), "actor", almocoRoles(), "ev-1",
		almoco.UpdatePoolsPayload{VeganWalkinRemaining: floatPtr(-1)})
	expectHTTPError(t, err, 400)
}
