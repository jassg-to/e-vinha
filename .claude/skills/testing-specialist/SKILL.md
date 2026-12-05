---
name: testing-specialist
description: Padrões de teste Go (backend) e Vitest (frontend) para o projeto e-vinha. Usar ao escrever tests novos, diagnosticar coverage abaixo do threshold, ou consertar tests que silenciosamente pulam por falta de emulator.
allowed-tools: Read, Write, Edit, Glob, Grep, Bash
---

# Testing — Go (backend) + Vitest (frontend)

> Para regras canônicas: [.claude/conventions/testing.md](../../conventions/testing.md). Este skill traz só os templates e o checklist de armadilhas.

## Quando usar

- Escrevendo unit ou integration tests para um service/handler Go
- Diagnosticando coverage abaixo do threshold (frontend: 70% em `src/lib/**`)
- Consertando "emulator-skip-everywhere" (test que pula silenciosamente quando o emulator está offline → coverage cai sem sinal)
- Setando arquivo de teste novo do zero

---

## Backend — Go test

### Comandos

```bash
cd backend
go test ./...                      # roda tudo
go test ./internal/atendimento     # um pacote
go test -run TestCriar ./...       # filtro por nome
go test -cover ./...               # coverage no resumo
go test -coverprofile=cov.out ./...
go tool cover -html=cov.out
```

> PowerShell: `-coverprofile=cov.out` precisa de aspas (`"-coverprofile=cov.out"`) — o ponto no argumento é interpretado como acesso a propriedade. As duas linhas separadas (em vez de `;`) rodam igual nos dois shells.

CI pipeline roda `go vet ./... && go test ./...` em [.github/workflows/](../../../.github/workflows/) — sem coverage threshold formal hoje, mas tests novos devem manter ou subir o número.

### Regra de ouro — service/handler nunca dependem do emulator

Tests de service e handler devem rodar com emulator **offline**. Dois padrões:

1. **`nil` client / stub** para tests de permissão e validação que retornam antes de qualquer Firestore I/O.
2. **Fake/mock** do Firestore para tests de caminho feliz que precisam simular I/O.

Tests que de fato exercitam transação/batch contra Firestore vão em arquivo `*_integration_test.go` separado — podem usar `t.Skip` baseado em `net.DialTimeout`. **Não misturar** unit e integration no mesmo arquivo: coverage aparente cai de ~65% para ~17% sem sinal quando o emulator está offline.

### Template — service test (sem emulator)

```go
package atendimento

import (
	"context"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

// Principal montado no teste: nada de I/O Firestore. Papéis são por módulo
// (pessoas/{id}.roles — ver CLAUDE.md §Papéis).
func principal(roles map[string]string) pessoas.Principal {
	return pessoas.Principal{PessoaID: "pessoa-teste", Nome: "Pessoa Teste", Roles: roles}
}

func TestCriar_NegaSeNaoForAtendente(t *testing.T) {
	// nil client — método retorna 403 ANTES de tocar Firestore
	svc := NewService(nil)

	_, err := svc.Criar(context.Background(), principal(map[string]string{"atendimento": "voluntario"}), Atendimento{Notas: "x"})
	if err == nil {
		t.Fatal("esperado erro, obtido nil")
	}
	he, ok := err.(*HTTPError)
	if !ok || he.Code != 403 {
		t.Fatalf("esperado 403, obtido %+v", err)
	}
}

func TestCriar_PermiteAtendente(t *testing.T) {
	svc := NewService(nil)
	_ = principal(map[string]string{"atendimento": "atendente"})
	// para tests de caminho feliz que precisariam de client real,
	// promover para *_integration_test.go ou injetar fake.
	_ = svc
}
```

### Template — handler test (httptest)

```go
package atendimento

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jassg-to/e-vinha/backend/internal/pessoas"
)

func TestHandlerCriar_400SeBodyInvalido(t *testing.T) {
	router := NewHandler(NewService(nil)).Router()

	req := httptest.NewRequest(http.MethodPost, "/atendimentos", strings.NewReader("{invalid"))
	// O Principal entra no ctx como o InjectPrincipal faria em produção.
	pr := pessoas.Principal{PessoaID: "pessoa-teste", Nome: "Pessoa Teste", Roles: map[string]string{"atendimento": "atendente"}}
	req = req.WithContext(pessoas.WithPrincipal(req.Context(), pr))
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("esperado 400, obtido %d", rec.Code)
	}
}
```

### Template — middleware test com `TokenVerifier` mock

```go
package middleware

import (
	"context"
	"testing"
)

type mockVerifier struct {
	uid string
	err error
}

func (m *mockVerifier) VerifyIDTokenAndCheckRevoked(_ context.Context, _ string) (string, error) {
	return m.uid, m.err
}

func TestAuth_RejeitaTokenInvalido(t *testing.T) {
	v := &mockVerifier{err: errTokenInvalido}
	// ... montar req com Authorization: Bearer x; assert 401
}
```

`internal/firebase` expõe a interface `TokenVerifier` justamente para isso — tests de middleware não tocam Firebase real.

### Integration tests — arquivo separado

```go
//go:build integration
// +build integration

package atendimento

import (
	"net"
	"testing"
	"time"
)

func requireEmulator(t *testing.T) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", "localhost:8080", time.Second)
	if err != nil {
		t.Skip("Firestore emulator offline")
	}
	conn.Close()
}

func TestCriar_GravaNoFirestore(t *testing.T) {
	requireEmulator(t)
	// ... setup com client real apontando para emulator
}
```

Rodar com `go test -tags=integration ./...`. **Não copiar `requireEmulator` para tests de unidade** — esse é o anti-padrão "emulator-skip-everywhere" ([testing.md §1](../../conventions/testing.md)).

### O que testar por camada

| Camada     | Testar                                                              | Como                                |
|------------|---------------------------------------------------------------------|-------------------------------------|
| `service`  | regra, permissão antes de I/O, ramos de erro, escrita atômica       | `nil` client (perm/validação) ou fake Firestore (caminho feliz) |
| `handler`  | parse de body, status codes, propagação de `HTTPError`              | `httptest.NewRequest` + `NewRecorder` |
| `middleware` | extração de UID, 401 sem header, propagação de contexto           | mock `TokenVerifier`                |
| integration | escrita Firestore real, transação rollback, batch atômico          | `*_integration_test.go` + emulator  |

---

## Frontend — Vitest

### Comandos

```bash
cd frontend
npm run test                       # vitest run, sem coverage
npm run test:coverage              # com coverage v8 → ver % final
npm run check                      # svelte-kit sync + svelte-check
npm run lint                       # prettier --check && eslint .
```

### Config canônica

[.claude/conventions/testing.md §4-6](../../conventions/testing.md) — `jsdom`, `globals: true`, threshold 70% em `src/lib/**`. Componentes em `src/lib/components/**` ficam **excluídos** do coverage por escolha de design: são casca fina sobre `m3-svelte`, e toda lógica testável vive em `.ts` (admin.ts, nav.ts, format.ts quando existir). Render testing em jsdom com `m3-svelte` é frágil (DOM APIs como `matchMedia` ausentes; ripple effects criam timers órfãos).

### Template — função pura (preferido, sem mocks)

`admin.ts`, `nav.ts` e similares são exemplos perfeitos. Sem mocks, asserções diretas:

```ts
import { describe, it, expect } from "vitest";
import { canEditModule } from "./admin";

describe("canEditModule", () => {
  it("gestao admin retorna true para qualquer módulo", () => {
    expect(canEditModule({ gestao: "admin" }, "almoco")).toBe(true);
  });

  it("gestao delegador retorna true só onde tem roles[modulo]", () => {
    expect(
      canEditModule({ gestao: "delegador", almoco: "voluntario" }, "atendimento"),
    ).toBe(false);
  });
});
```

### Template — store com timers (snackbar, debounces)

`vi.useFakeTimers()` é obrigatório para validar auto-close, reset de timer em dedup, etc. **Sempre** `vi.resetModules()` em `beforeEach` para reinicializar o módulo de store entre tests:

```ts
import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { get } from "svelte/store";

describe("snackbar store", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.resetModules();
  });
  afterEach(() => vi.useRealTimers());

  it("dup de current bumpa count e reseta timer", async () => {
    const { snackbarStore } = await import("./snackbar");
    snackbarStore.show({ text: "dup", severity: "info" });
    vi.advanceTimersByTime(2000);
    snackbarStore.show({ text: "dup", severity: "info" });

    // Original timer fired at T=5000. Reset a T=2000 → fires at T=7000.
    vi.advanceTimersByTime(2999); // T=4999, ainda visível
    expect(get(snackbarStore).current?.count).toBe(2);

    vi.advanceTimersByTime(2002); // T=7001, fechou
    expect(get(snackbarStore).current).toBeNull();
  });
});
```

### Mocks obrigatórios

Para tests que importam código que toca SvelteKit ou Firebase, mocar antes do import. Use `vi.hoisted` para variáveis usadas dentro de `vi.mock`:

- `$lib/firebase`
- `firebase/auth`
- `firebase/firestore`
- `$app/navigation`
- `$app/environment` (para stores que checam `browser`)
- **`$lib/stores/snackbar`** — `userDoc.ts` e `api.ts` importam dele, então mockar é obrigatório nos seus tests

Shape canônico do mock de store Svelte:

```ts
vi.mock("$lib/stores/snackbar", () => ({
  snackbarStore: {
    subscribe: vi.fn(() => () => {}),
    show: vi.fn(),
    dismiss: vi.fn(),
    clear: vi.fn(),
  },
}));
```

**Por que `subscribe: vi.fn(() => () => {})` e não `vi.fn()`:** o contrato de Svelte store diz que `subscribe(fn)` retorna uma função de unsubscribe `() => void`. O default `vi.fn()` retorna `undefined`; código que faz `const unsub = store.subscribe(...); unsub();` quebra. Aplicar este shape para **todos** os mocks de store (auth, userDoc, theme, snackbar) — barato agora, evita regressão chata depois.

### Anti-padrão registrado — `.svelte` em jsdom com `m3-svelte`

Renderizar componentes `.svelte` que importam `m3-svelte` no jsdom é frágil: a lib usa `matchMedia`, ripple effects baseados em timers, etc. Política do projeto: componentes ficam **fora do coverage** (ver `vite.config.ts`); se for inevitável renderizar um para teste de integração no futuro, isolar com `vi.mock('m3-svelte', () => ({ Button: stub, ... }))`.

---

## Armadilhas conhecidas

| Sintoma | Causa provável | Correção |
|---------|----------------|----------|
| Coverage Go cai de ~65% para ~17% sem erro | Tests de unidade misturados com integration usando `t.Skip` por `net.DialTimeout` | Separar em `*_integration_test.go` com build tag |
| Test passa local, falha no CI | Caminho feliz só roda contra emulator → não rodou no CI sem emulator | Test de service deve passar com `nil` client ou fake; só I/O real vai em integration |
| `service.Method` retornou nil em vez de 403 | I/O Firestore acontece antes da checagem de permissão | Mover checagem de role para o topo do método ([backend-go.md §5](../../conventions/backend-go.md)) |
| Vitest "Cannot find module $lib/firebase" | Sem alias no `vite.config.ts` para test env | `resolve.alias` ou `vitest.config.ts` separado — ver código existente |
| `vi.mock` mock não foi aplicado | Import do módulo testado aconteceu antes do `vi.mock` (hoisting) | Trocar por `vi.hoisted` ([testing.md §5](../../conventions/testing.md)) |
| `npm run test:coverage` reclama de 100+ arquivos | `.prettierignore` faltando em `frontend/` | Adicionar `build/`, `.svelte-kit/`, `coverage/` ([tooling.md §4](../../conventions/tooling.md)) |

---

## Checklist final antes de commitar

- [ ] `cd backend && go vet ./... && go test ./...` passa
- [ ] Tests de unit rodam com emulator offline (sem `t.Skip` indireto)
- [ ] Test de permissão usa `nil` client e confirma 403 sem I/O
- [ ] Mutação + audit testada como **um único** commit (batch ou transaction)
- [ ] Frontend (quando aplicável): `npm run lint && npm run check && npm run test && npm run build` passa
- [ ] Funções puras novas em `src/lib/*.ts` têm test próprio (preferido sobre testar via componente)
- [ ] Nenhum token / segredo em fixture de teste

---

## Referências oficiais

- [Go — pacote testing](https://pkg.go.dev/testing)
- [Go — pacote net/http/httptest](https://pkg.go.dev/net/http/httptest)
- [Firestore Go — Batch & Transaction](https://pkg.go.dev/cloud.google.com/go/firestore)
- [Vitest — guide](https://vitest.dev/guide/)
- [@testing-library/svelte — setup](https://testing-library.com/docs/svelte-testing-library/setup) (apenas se for inevitável renderizar `.svelte` — preferir teste de função `.ts`)
