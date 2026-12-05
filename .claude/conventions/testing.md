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
func (m *mockVerifier) VerifyIDTokenAndCheckRevoked(ctx context.Context, token string) (string, error) {
    return m.uid, m.err
}
```

## 3. Integration tests — arquivo separado, cliente via `internal/testsupport`

Tests que de fato exercitam transação/batch contra Firestore ficam em `*_integration_test.go` (ou marcados com build tag). O cliente vem **sempre** de `testsupport.NewClient(t)` — não escrever gate de emulador à mão:

```go
// Em *_integration_test.go apenas
func newTestClient(t *testing.T) *firestore.Client {
    t.Helper()
    return testsupport.NewClient(t)
}
```

`internal/testsupport` (importado só por `_test.go`, não entra no binário) resolve três coisas de uma vez:

- **Preenche as vars de emulador se ausentes**, num `init()` que roda antes de qualquer `firestore.NewClient`. Sem elas o cliente não sabe que fala com emulador, não manda a credencial de owner, o emulador aplica as security rules e as queries entram no retry do `gax` até o `panic: test timed out` — 10 minutos por pacote, com cara de suíte lenta. Atingia `go test` cru e o botão de rodar teste do editor; `just test` já injetava via `justfile`. Efeito colateral bem-vindo: um binário de teste não tem mais como cair no Firestore real por esquecimento (AD-011).
- **`EVINHA_REQUIRE_EMULATOR=1` troca o `t.Skip` por `t.Fatal`.** Ligado nos dois workflows de CI.
- **Centraliza** o helper, que era copiado byte a byte em 6 pacotes.

**Não misturar** com tests de unidade — coverage aparente cai de ~65% para ~17% quando o emulator está offline sem nenhum sinal de erro se estiverem no mesmo arquivo.

> ⚠️ **Tirar as vars do ambiente não pula os integration tests.** O `init()` acima as preenche com `localhost:8080`/`9099`, então `env -u FIRESTORE_EMULATOR_HOST go test ...` com o emulador de pé **roda** os `TestIntegration_*` contra ele, e eles semeiam e limpam coleções. Não há risco para produção, mas se outra sessão (ou uma importação no emulador) estiver usando o mesmo emulador, os dados dela são apagados (2026-09-23). Filtrar por nome **não** isola: `-skip Integration` deixa rodar testes que tocam o emulador sem `Integration` no nome (ex.: `TestSyncUser_*`), e também apagou uma carga no mesmo dia. Para rodar só unit com segurança, derrube o emulador antes (sem ele, `testsupport.NewClient` dá skip); para compartilhar o emulador, combine com quem estiver usando antes de rodar.

> ⚠️ **`-p 1` não é otimização, é correção.** Todos os pacotes dividem **um** emulador e cada um limpa as coleções que usa; rodando em paralelo eles se atropelam e o resultado é falha intermitente com cara de bug de produto (`pessoa não encontrada`, `PessoaID` vazio). `just test`, `just cover` e o CI já passam `-p 1` — `go test ./...` cru **não**, e é o modo mais fácil de se enganar. Rodar um pacote por vez (`go test ./internal/pessoas/`) é seguro.

### Verde falso — os três estados

Sem emulador a suíte **passa** com ~41% dos testes pulados e exit code 0, indistinguível de verde legítimo (é a L-011 aplicada aos testes). Estados possíveis:

| Comando | Emulador fora | Emulador de pé |
|---|---|---|
| `just test` | verde com ~253 skips ⚠️ | verde de verdade (615 passes) |
| `go test ./...` cru | verde com skips ⚠️ | falha por colisão (falta `-p 1`) ⚠️ |
| `just test-emu` | sobe o emulador sozinho | verde de verdade |
| CI (`emulators:exec` + `EVINHA_REQUIRE_EMULATOR`) | **falha** ✅ | verde de verdade |

`just test-emu` é o comando para confiar no resultado localmente — reproduz o CI.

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

> Importar dados reais (`just importar`, por fonte desde specs/archive/2026-10-06-import-modular-por-fonte) e rodar o e2e **continuam não convivendo no mesmo banco** — o motivo mudou desde a carga por fonte (que já roda sobre banco não-vazio por design): o `global-setup.ts` popula `pessoas`, e essas pessoas do seed entram na correspondência de qualquer carga rodada no mesmo emulador (a Etapa B compara contra todo o catálogo, não só o que a fonte trouxe) — resultado imprevisível, não incorreto, mas confuso de depurar. Derrubar o emulador continua sendo o reset entre os dois usos.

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

**Feature apresentacional sem mutação** (ex.: marcador de ambiente, AD-074): o smoke é asserção de DOM sob **≥ 2 valores de build**. Mecanismo: `e2e/ambiente.test.ts` lê `E2E_AMBIENTE_ESPERADO` (`local` por padrão); `scripts/e2e-ci.mjs` roda um **segundo passe** depois da suíte, reiniciando o Vite com `VITE_AMBIENTE=prod` e rodando só esse arquivo com `E2E_AMBIENTE_ESPERADO=prod`. O passe prod escreve em `test-results-prod/` e `playwright-report-prod/` (para não apagar o trace do passe 1) e roda mesmo se o primeiro falhar.

### Onde o e2e roda — os dois chassis

| Comando | Stack | Quando usar |
|---|---|---|
| `just e2e` | exige `just all` de pé noutro terminal | loop de dev: dev server já quente, iteração rápida |
| `just e2e-ci` | sobe a própria (emuladores + api + dev) e derruba no fim | confiar no resultado / reproduzir o CI |

`just e2e-ci` é para o e2e o que `just test-emu` é para o backend: **o comando que roda o mesmo que o CI roda**. Ele chama `firebase emulators:exec ... 'node scripts/e2e-ci.mjs'`, e o script sobe a metade que o `emulators:exec` não sobe (api na 5172, Vite na 5173), espera via `scripts/stack-status.mjs --wait`, aquece o dev server e chama o Playwright.

Duas coisas que o script faz e que não são detalhe:

- **Seta as duas vars de emulador explicitamente**, em vez de herdá-las do `emulators:exec`. Sem elas o Admin SDK escreve no projeto real sem log nem erro (AD-011) — não é lugar de confiar em herança de env.
- **Aborta se 5173/5172 já estiverem ocupadas** (`stack-status.mjs --free=`). Sem esse preflight, um `just all` esquecido faz a suíte rodar contra a stack alheia e o resultado é verde ou vermelho pelo motivo errado. O `--free` sonda por **bind**, não por connect: é a pergunta de quem vai subir o processo, e não depende de acertar o loopback em que o outro processo escuta (o Vite binda em `localhost` → `::1` nesta máquina, e uma sonda IPv4-only o declara ausente com ele de pé).

### Browsers — pré-requisito e a armadilha do diagnóstico

`just e2e` e `just e2e-ui` dependem de `just e2e-install` (browsers do Playwright, ~113 MB, fora do `node_modules`). A dependência é declarada no justfile em vez de documentada, porque re-executar custa 0,8s quando já está instalado — o mesmo raciocínio da L-013: automatizar em vez de confiar na memória de quem roda.

**O erro engana.** O `global-setup.ts` fala com o emulador de Auth **antes** de qualquer browser subir. Com a stack fora do ar, a falha é `TypeError: fetch failed at global-setup.ts:14` — que não diz nada sobre browser nem sobre emulador. Antes de investigar o e2e, conferir nesta ordem: `just stack` (a stack está de pé?), depois `ls ~/.cache/ms-playwright/` (os browsers existem?).

> ℹ️ **Em NixOS o browser baixado pelo Playwright não executa sem `nix-ld` alimentado.** Ele é um binário genérico linkado dinamicamente e morre em `error while loading shared libraries: libglib-2.0.so.0`. Isto **não** é o `e2e-install` ter falhado — o download conclui normalmente e só o launch quebra, então o sintoma aparece a um passo da causa. **Resolvido em 2026-08-15** na config de NixOS da máquina de dev, acrescentando os pacotes que faltavam a `programs.nix-ld.libraries` (o farm de libs passou de 124 para 357). O conserto vive na config da máquina, não aqui — mesmo lugar do `all_compile` do mise em [tooling.md §1](tooling.md). Quem for reproduzir noutra máquina NixOS: a lista de sonames em falta sai da sonda abaixo, não deste ficheiro.
>
> A alternativa descartada foi usar os browsers do nixpkgs (`PLAYWRIGHT_BROWSERS_PATH` + `PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1`): o Playwright resolve o executável por **caminho literal** (`.../chromium-<rev>/chrome-linux64/chrome`), então a revisão do driver do nixpkgs tem de bater exatamente com a do `@playwright/test`. Em 2026-08-15 eram `chromium-1217` (driver 1.59.1, `nixos-26.05`) contra `chromium-1223` (nosso 1.60.0) — e a saída teria criado um acordo permanente entre dois repos, com o `package.json` refém do canal do NixOS.
>
> ℹ️ **Nada disto se aplica ao CI, e não precisa.** O `nix-ld` resolve a máquina local; o runner `ubuntu-26.04` (fixo, AD-016) usa `npx playwright install --with-deps chromium`, que instala as libs de sistema em vez de depender de um farm pré-alimentado. São dois caminhos distintos para o mesmo browser — mexer num não conserta nem quebra o outro.

### E2E no CI — job `E2E`

Desde 2026-08-15 os dois workflows rodam a suíte: job `E2E` em [preview.yaml](../../.github/workflows/preview.yaml) (PR → `main`) e em [deploy.yaml](../../.github/workflows/deploy.yaml) (gate de `test` e de `prod`, com `deploy` dependendo dele). Antes disso o e2e existia só na máquina de quem lembrava de subir a stack — L-011 ("detecção só vale onde ela roda") aplicada à última rede que faltava, e a única que exercita form submit + mutação de verdade (L-001).

O job é `checkout → mise-toolchain (go node java npm:firebase-tools) → npm ci → playwright install --with-deps → firebase emulators:exec 'node scripts/e2e-ci.mjs'`. Três propriedades a preservar ao mexer:

- **Zero secrets.** Toda a stack é emulador local; as `VITE_FIREBASE_*` saem do `.env.development` commitado e o modo emulador nem as usa. O job não declara `environment:` e não deve passar a declarar.
- **`retries: 0` também em CI** (`playwright.config.ts`). Os arquivos dividem uma sessão de emulador e alguns deixam estado permanente no run (`pessoas-merge` tombstoneia a Pessoa de `sessao-viva`, `vinculo` reaponta o uid de `vinculo-b`); um retry rodaria contra um mundo já mutado. Em troca, `forbidOnly` e `trace: retain-on-failure` ligam sob `CI`, e o `playwright-report` sobe como artefato quando o job falha.
- **Assimetria deliberada no preview.yaml:** o job `build`/`preview` **não** espera pelo `E2E`. O preview channel serve para olhar o PR; quem bloqueia merge é branch protection ([BRANCH_PROTECTION.md](../procedures/BRANCH_PROTECTION.md)), não a fila de deploy do preview.

⚠️ **Teste sensível a relógio é o risco desta suíte em CI.** O runner é mais lento que a máquina de dev, e já houve falha por `expect` de 5s correndo contra o auto-close de 5s do snackbar (`AUTO_CLOSE_MS` em `stores/snackbar.ts`). Asserção cujo alvo desaparece sozinho precisa de margem sobre o tempo de vida do alvo — ou, melhor, de asserção sobre o estado persistido em vez do aviso transitório.

**Diagnosticar falha de biblioteca: rodar o binário, não `ldd`.** O `ldd` usa o loader do sistema e lista como ausente tudo o que não está em caminho padrão, então **sobredimensiona** o que falta ao `nix-ld` — é um superconjunto, nunca um inventário. A sonda fiável é executar e ler o erro do loader (`chromium.launch()` já serve). Falso amigo a evitar: os `libnss_*.so.2` do farm são name-service-switch do glibc, **não** o NSS da Mozilla (`libnss3`), que é o que o Chromium quer.

**Localizar inputs de forma robusta** ao m3-svelte (a fiação de label varia): por `input[type="date"]`, `input[inputmode="decimal"]`, `input[inputmode="numeric"]` em vez de depender de `getByLabel`.

**Gotcha que motivou esta seção — coerção de `type="number"`:** `<input type="number" bind:value>` no Svelte coage o valor para `number`. Helper que assume string (`.trim()`, `.split()`) quebra em runtime no submit — invisível ao svelte-check e a unit de lógica pura. Usar `type="text" inputmode="numeric"` (valor permanece string, igual aos campos monetários) ou coagir com `String(x)`. Ver L-001 e AD-023.

## Cross-references

- Decisão aplicável: AD-008 (testes backend) + AD-023 (smoke e2e) em [specs/STATE.md](../../specs/STATE.md); lição L-001 (form submit invisível a checks estáticos)
- Este arquivo é canônico para o domínio. `CLAUDE.md` mantém apenas índice + invariantes que sangraram (se aplicável a este domínio) + convenções gerais. Histórico: AD-017 (criação com débito de duplicação) → AD-020 (trim e inversão de canônico).
