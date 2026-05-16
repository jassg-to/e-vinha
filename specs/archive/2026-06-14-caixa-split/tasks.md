# Tasks: caixa-split

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.

### Camada: Backend (types/service)

- [x] Passo 1: em `backend/internal/almoco/reserva_types.go`, adicionar `CheckInNova bool \`json:"checkInNova"\`` em `SplitReservaPayload` (após o campo `Right`); corrigir comentário de `SplitReservaResult` — substituir "checkedInAt = agora" por "checkedInAt = agora se CheckInNova=true, caso contrário herda da original (BR-RSV-026)"

- [x] Passo 2: em `backend/internal/almoco/split_service.go`, linha `CheckedInAt: orig.CheckedInAt` (hoje L386 com comentário BR-RSV-026) — tornar condicional:
  ```go
  CheckedInAt: func() *time.Time {
      if p.CheckInNova { return &now }
      return orig.CheckedInAt
  }(),
  ```
  Atualizar o comentário da linha: "checkedInAt da nova: agora (BR-RSV-022, checkInNova=true) ou herdado (BR-RSV-026, checkInNova=false)"

### Camada: Backend tests

- [x] Passo 3: em `backend/internal/almoco/split_integration_test.go`, adicionar dois testes após os testes de `checkedInAt` existentes:
  - `TestIntegration_SplitReserva_CheckInNova_OriginalNull`: criar reserva sem check-in, split com `CheckInNova: true` → assert `result.Original.CheckedInAt == nil` e `result.Nova.CheckedInAt != nil`
  - `TestIntegration_SplitReserva_CheckInNova_OriginalCheckedIn`: criar reserva + check-in, split com `CheckInNova: true` → assert `result.Original.CheckedInAt` truncado a microssegundo igual a `originalTs` (inalterado — mesmo padrão de truncamento do `TestIntegration_SplitReserva_CheckedInAtOriginalPreserved` existente, L294) e `result.Nova.CheckedInAt != nil` e `result.Nova.CheckedInAt.After(*result.Original.CheckedInAt)` (nova é o check-in de agora, posterior ao da original — `.After()` é robusto; evitar `!=` que pode flakar se os timestamps coincidirem). Semear o `checkedInAt` da original com um instante claramente no passado (ex.: `time.Now().Add(-1 * time.Hour)`) para a comparação ser determinística.

### Camada: Frontend (api / rotas)

- [x] Passo 4: em `frontend/src/lib/api.ts`, adicionar `checkInNova?: boolean` à interface `SplitReservaPayload` (após o campo `right`)

- [x] Passo 5: em `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/dividir/+page.svelte`:
  - No topo do `<script>`, logo após as constantes `eventoId`/`reservaId`, adicionar: `const deCaixa = $page.url.searchParams.get('de') === 'caixa';`
  - Em `onConfirmar`, no payload montado ao chamar `api.splitReserva`, adicionar `checkInNova: deCaixa` como campo após `right:`
  - Substituir `goto(\`/almoco/eventos/${eventoId}/reservas\`)` pós-sucesso por `goto(deCaixa ? '/almoco/caixa' : \`/almoco/eventos/${eventoId}/reservas\`)`

- [x] Passo 6: em `frontend/src/routes/(app)/almoco/caixa/+page.svelte`:
  - Na coluna de ações de cada linha (`.acoes-grupo`), adicionar um botão-ícone após o botão de pagamento:
    ```svelte
    <button
      type="button"
      class="btn-icone"
      aria-label="Dividir reserva"
      disabled={emAndamento.has(r.id)}
      onclick={() => goto(`/almoco/eventos/${evento!.id}/reservas/${r.id}/dividir?de=caixa`)}
    >
      <span class="material-symbols-outlined" aria-hidden="true">call_split</span>
    </button>
    ```
  - Importar `goto` se ainda não estiver importado (já está: `import { goto } from "$app/navigation"`)

### Camada: Smoke e2e (Playwright)

- [x] Passo 7: criar `frontend/e2e/caixa-split.test.ts` cobrindo:
  - **Imports e helpers — copiar o padrão de `divisao.test.ts`, NÃO importar:** `import { test, expect } from "./fixtures/index.ts"` e `import { EMULATOR_FIRESTORE, PROJECT_ID } from "./users.ts"`. `clearAllEventos`/`seedEvento`/`seedReserva` são definidos **localmente em cada arquivo de teste** (não há módulo de helpers compartilhado) — copiar as funções de `divisao.test.ts` para este arquivo. `test.use({ role: "almoco" })` no describe; `test.beforeAll`: `clearAllEventos()` + seed; `test.afterAll`: limpar o evento semeado (L-003).
  - Seed: evento com `date` = hoje+7 (próximo evento determinístico após `clearAllEventos`, L-003) + reserva com `tradicional adulto qty=2`, **`name: "Split Caixa E2E"`** (o display name usado nas asserções), `checkedInAt: null`. IDs de doc: evento `e2e-caixa-split-smoke`, reserva `e2e-caixa-split-reserva`. Mesmo formato REST `Bearer owner` de `divisao.test.ts`.
  - Test 1 (guard/UI): role `almoco` acessa `/almoco/caixa` → a linha de "Split Caixa E2E" aparece (realtime, timeout ~8s) e o botão `getByLabel("Dividir reserva")` (aria-label exata do Passo 6 — **não** "Dividir", que é o botão da tela de reservas) está visível na linha.
  - Test 2 (happy-path): click no botão "Dividir reserva" → `await expect(page).toHaveURL(/de=caixa/)` → mover 1 unidade para a direita (`getByLabel("Quantidade de tradicional adulto para a nova reserva").fill("1")` + `.press("Tab")`, igual a `divisao.test.ts`) → "Confirmar divisão" → `await expect(page).toHaveURL(/\/almoco\/caixa$/)` (redirect para o caixa, **não** para `/reservas`) → `await expect(page.getByText("Split Caixa E2E")).toHaveCount(2)` na tabela (pós-mutação via `onSnapshot`).
  - **Risco herdado (Round 2):** `divisao.test.ts:188` tem uma falha pré-existente conhecida (STATE.md:465 — "e2e 31/32, 1 falha pré-existente em `divisao.test.ts:188`, arquivo não tocado"). Como este smoke copia o mesmo padrão (seed +7, qty-input + Tab, `toHaveCount(2)`), pode herdar a mesma flakiness. Se o novo smoke falhar de forma idêntica (timeout no `toHaveCount(2)` final), **não assumir bug do código novo** — investigar a root cause compartilhada (provável timing de `onSnapshot` pós-mutação na lista; ver L-003 sobre determinismo + invalidação de snapshot) antes de tocar o código de produção. Anti-Loop: 2 falhas no mesmo ponto → parar e diagnosticar, não re-tentar.

### Camada: Documentação

- [x] **Passo 8 — Atualizar docs do fluxo de caixa-split (a divisão pelo caixa agora EXISTE).**
  - `docs/business-rules/almoco-fraterno/reservas.md` — a nota de contexto na L142 atualmente diz: *"BR-ALM-RSV-019..022 descrevem a divisão pelo caixa durante o check-in ... fluxo da tela de caixa **(ainda não construída)**."* Remover/atualizar o parêntese "(ainda não construída)" — após esta mordida o fluxo existe via botão "Dividir" no caixa → `/dividir?de=caixa` → `checkInNova:true`. Substituir por algo como "fluxo da tela de caixa, acionado pelo botão 'Dividir' de cada linha (`?de=caixa`, `checkInNova:true`)". Não alterar o texto normativo de BR-ALM-RSV-019..022 nem de BR-ALM-RSV-026.
  - `docs/journeys-caixa-feijoada.yaml` — a jornada **J14** (L303-336) descreve exatamente este fluxo (`checked_in_at = timestamp da divisão`, BR-ALM-RSV-019/020/022). Os marcadores `feature_necessaria` de J14 (L324/L328/L332) e a entrada "Interface de divisão de reserva em duas colunas" em `funcionalidades_necessarias` (L584-591) descrevem peças agora realizadas. Anotar J14 como realizada por esta mordida — espelhar a premissa **P03** (L660-664, `resolvida_por: caixa-divisao`) acrescentando referência a `caixa-split` para o comportamento `checkInNova` (a parte que `caixa-divisao` deixou para depois, AD-029). Não inventar campo de schema novo no YAML: usar o mesmo padrão `resolvida_por` já presente em P03.
  - `specs/STATE.md` — na entrada de timeline de conclusão da feature (que o coder adiciona ao terminar), registrar que **a dualidade latente do AD-029 está resolvida** por esta mordida (endpoint agora tem comportamento explícito para ambos os contextos: estrutural sem `checkInNova`, check-in com `?de=caixa`). Não é AD nova — é o fechamento do AD-029.
  - **Convenção de ID em comentário de código:** nos comentários novos de `reserva_types.go`/`split_service.go` (Passos 1-2), manter o **formato curto** dos IDs (`BR-RSV-026`, `BR-RSV-022`, `RSV-020`) — é o idioma já estabelecido neste pacote (`split_service.go:341,386` já usa `BR-RSV-026`; `reserva_types.go` usa `RSV-011/012`, `PRD-008`). Os IDs canônicos longos (`BR-ALM-RSV-*`) ficam só nas **edições de doc** deste passo. Não introduzir o formato longo no código (quebraria a consistência com o arquivo).
  - Validação: `grep -n "ainda não construída" docs/business-rules/almoco-fraterno/reservas.md` não retorna mais a nota de J14; `grep -n "caixa-split" docs/journeys-caixa-feijoada.yaml` retorna a anotação de J14/P03.
