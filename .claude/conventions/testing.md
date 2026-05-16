# Testes — Convenções

> Convenções de testes: Go test (backend) e Vitest (frontend). Este arquivo é canônico para o domínio. `CLAUDE.md` mantém apenas índice + invariantes que sangraram (se aplicável) + convenções gerais. Histórico: AD-017 → AD-020.

## 1. Regra de ouro — services nunca dependem do emulator

Tests de `service.go` e `handler.go` **nunca** devem pular quando o emulator está offline. Usar:

- **Mock/fake do Firestore** para tests de caminho feliz que precisam de I/O simulada
- **Sem cliente nenhum** (`nil` ou stub) para tests de permissão e validação puros — retornam antes de qualquer Firestore I/O

```go
// ❌ emulator-skip-everywhere — proibido em tests de service/handler
func TestFoo(t *testing.T) {
    conn, err := net.DialTimeout("tcp", "localhost:8080", time.Second)
    if err != nil { t.Skip("emulator offline") }  // ❌ não fazer
    ...
}

// ✅ tests de permissão sem emulator
func TestRequiresAdmin(t *testing.T) {
    svc := NewService(nil)  // nil client — test retorna antes de qualquer I/O
    err := svc.DeleteUser(ctx, "trabalhador-uid", "target-uid")
    assert.Equal(t, 403, err.(*HTTPError).Code)
}
```

Esse padrão (`emulator-skip-everywhere`) apareceu em 4 rounds de eval e custou ciclos repetidos. **Não repetir.**

## 2. Mock `TokenVerifier`

`internal/firebase` expõe a interface `TokenVerifier`. Tests de middleware usam mock dela — rodam sem Firebase real:

```go
type mockVerifier struct{ uid string; err error }
func (m *mockVerifier) VerifyIDToken(ctx context.Context, token string) (string, error) {
    return m.uid, m.err
}
```

## 3. Integration tests — arquivo separado, `t.Skip` via `net.DialTimeout`

Tests que de fato exercitam transação/batch contra Firestore ficam em `*_integration_test.go` (ou marcados com build tag). Podem usar `t.Skip` baseado em `net.DialTimeout`:

```go
// Em *_integration_test.go apenas
func requireEmulator(t *testing.T) {
    conn, err := net.DialTimeout("tcp", "localhost:8080", time.Second)
    if err != nil { t.Skip("Firestore emulator offline") }
    conn.Close()
}
```

**Não misturar** com tests de unidade — coverage aparente cai de ~65% para ~17% quando o emulator está offline sem nenhum sinal de erro se estiverem no mesmo arquivo.

## 4. Frontend Vitest — configuração

```ts
// vitest.config.ts
export default defineConfig({
    test: {
        environment: 'jsdom',
        globals: true,
        coverage: {
            include: ['src/lib/**'],
            exclude: ['build/**', '.svelte-kit/**', '**/*.test.*', '**/*.config.*'],
            thresholds: { lines: 70, functions: 70, branches: 70 }
        }
    }
});
```

## 5. `vi.mock` vs `vi.hoisted`

```ts
// vi.mock — para mocks simples que não precisam de ref antes do import
vi.mock('$lib/firebase', () => ({ auth: mockAuth }));

// vi.hoisted — para fakes que precisam estar prontos ANTES do import do módulo testado
const mockSignOut = vi.hoisted(() => vi.fn());
vi.mock('firebase/auth', () => ({ signOut: mockSignOut }));
```

Mocks obrigatórios em quase todo test de store: `$lib/firebase`, `firebase/auth`, `firebase/firestore`, `$app/navigation`.

## 6. Coverage — `src/lib/**`, threshold 70

Coverage inclui apenas `src/lib/**` (stores, api, utils). Excluir `build/`, `.svelte-kit/`, `**/*.test.*`, `**/*.config.*`. Threshold mínimo: 70% em linhas/funções/branches.

## 7. E2E Playwright — smoke de fluxo de browser

`unit + svelte-check + build` **não renderizam o form nem disparam o submit** — uma feature de UI pode passar nos três e estar 100% quebrada no browser (ver L-001 em [STATE.md](../../specs/STATE.md)). Feature que toca fluxo de browser (rota nova, form, mutação via UI) exige um **smoke Playwright** que exercita o caminho feliz de mutação.

**O que o smoke deve fazer — não só navegar:**
- Preencher o form → submeter → **asserir o estado pós-mutação** (a entidade persistiu/aparece na lista). Checar só URL/guard é falso conforto — o análogo do falso-verde de integration (§3).
- Usar um role semeado em `frontend/e2e/users.ts` com permissão para a ação (senão 403 mascara o caminho feliz).
- Ser **idempotente**: regras de negócio (proximidade, unicidade) fazem re-run colidir em 409. Limpar/semear a coleção no emulador antes/depois via REST com `Authorization: Bearer owner` (bypassa as security rules, igual ao Admin SDK — mesmo padrão do `frontend/e2e/global-setup.ts`).

```ts
// frontend/e2e/<feature>.test.ts — limpeza idempotente da coleção no emulador
const URL = `http://localhost:8080/v1/projects/test-evinha/databases/(default)/documents/<col>`;
async function clear() {
  const r = await fetch(URL, { headers: { Authorization: 'Bearer owner' } });
  if (!r.ok) return; // coleção ainda não existe
  for (const d of (await r.json()).documents ?? [])
    await fetch(`http://localhost:8080/v1/${d.name}`, {
      method: 'DELETE',
      headers: { Authorization: 'Bearer owner' },
    });
}
```

**Estrutura:** `frontend/e2e/<feature>.test.ts`, usando o fixture `authedPage` (`e2e/fixtures/`) com `test.use({ role })`. O padrão-base de guards por role está em `frontend/e2e/smoke.test.ts`. Rodar sob `just all` (emulators + api + dev) com `just e2e`; `just e2e-ui` para debug visual.

**Localizar inputs de forma robusta** ao m3-svelte (a fiação de label varia): por `input[type="date"]`, `input[inputmode="decimal"]`, `input[inputmode="numeric"]` em vez de depender de `getByLabel`.

**Gotcha que motivou esta seção — coerção de `type="number"`:** `<input type="number" bind:value>` no Svelte coage o valor para `number`. Helper que assume string (`.trim()`, `.split()`) quebra em runtime no submit — invisível ao svelte-check e a unit de lógica pura. Usar `type="text" inputmode="numeric"` (valor permanece string, igual aos campos monetários) ou coagir com `String(x)`. Ver L-001 e AD-023.

## Cross-references

- Decisão aplicável: AD-008 (testes backend) + AD-023 (smoke e2e) em [specs/STATE.md](../../specs/STATE.md); lição L-001 (form submit invisível a checks estáticos)
- Este arquivo é canônico para o domínio. `CLAUDE.md` mantém apenas índice + invariantes que sangraram (se aplicável a este domínio) + convenções gerais. Histórico: AD-017 (criação com débito de duplicação) → AD-020 (trim e inversão de canônico).
