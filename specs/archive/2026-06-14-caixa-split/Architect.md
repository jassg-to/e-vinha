# Architect: caixa-split

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

A mudança resolve a dualidade latente do AD-029 com o menor blast radius possível: uma flag booleana opcional `checkInNova` adicionada ao `SplitReservaPayload` existente. Sem novo endpoint, sem nova rota SvelteKit, sem nova coleção Firestore.

**Backend:** `SplitReservaPayload` ganha `CheckInNova bool` (JSON: `checkInNova`, omitempty-compatível). Em `split_service.go`, a linha que hoje hardcoda `CheckedInAt: orig.CheckedInAt` para a reserva nova passa a ser condicional: `&now` se `p.CheckInNova`, senão `orig.CheckedInAt`. A transação existente (tx.Set original + tx.Create nova + 2 audits) não muda de estrutura — apenas o valor de um campo na nova reserva. Backward-compatible: clientes sem o campo recebem `false` por zero-value Go.

**Frontend — tela `/dividir`:** Detecta `?de=caixa` via `$page.url.searchParams.get('de') === 'caixa'`. Quando verdadeiro: (a) adiciona `checkInNova: true` ao payload montado em `onConfirmar`; (b) redireciona para `/almoco/caixa` em vez de `/almoco/eventos/{id}/reservas`. Nenhuma mudança de layout nem de lógica de conservação.

**Frontend — tela de caixa:** Adiciona botão-ícone "Dividir" (scissors/`call_split`) à `.acoes-grupo` de cada linha da tabela. O click navega para `/almoco/eventos/${evento.id}/reservas/${r.id}/dividir?de=caixa`. Não entra na máquina de expansão (é navegação, não expansão inline). `evento.id` já está disponível no estado local.

Encaixa nos padrões existentes: handler thin, service dona da lógica, mutação atômica AD-002, guards reativos do frontend-svelte.md.

## Contrato de API

Endpoint existente, payload estendido:

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| POST | `/api/v1/almoco/eventos/{id}/reservas/{reservaId}/divisao` | `SplitReservaPayload` (estendido com `checkInNova?: bool`) | `200 SplitReservaResult` | Bearer Firebase ID token | `roles.almoco` |

**Mudança no request body:**
```json
{
  "left":  { "name": "...", "contact": "...", "items": [...], "productItems": [...], "extraCharge": 0, "payments": [...] },
  "right": { "name": "...", "contact": "...", "items": [...], "productItems": [...], "extraCharge": 0, "payments": [...] },
  "checkInNova": true
}
```
`checkInNova` é opcional — ausente ou `false` = comportamento BR-RSV-026 (nova herda `checkedInAt`); `true` = nova recebe `checkedInAt = agora` (BR-RSV-022).

**Response body** inalterada: `{ original: Reserva, nova: Reserva }`. A diferença é que `nova.checkedInAt` será não-nulo quando `checkInNova=true`.

**Status codes** inalterados: `200` sucesso, `400` conservação quebrada / inefetividade / payload inválido, `403` sem role, `404` reserva não encontrada, `409` janela de edição fechada.

## Modelo de dados Firestore

Sem mudança no schema. O campo `checkedInAt` já existe em `eventos/{id}/reservas/{reservaId}` (tipo `*time.Time`, adicionado na mordida `caixa-checkin-pagamentos`). Esta mordida apenas altera *quando* ele é preenchido na reserva nova durante o split — não adiciona campos, coleções, nem indexes.

`firestore.rules` inalterado — o endpoint usa Admin SDK (bypass de rules) e todo acesso do cliente ao Firestore é via `onSnapshot` em `users/{uid}` (já coberto). Reservas são lidas no SPA via JS SDK `onSnapshot` em `eventos/{id}/reservas` — rule existente já cobre.

## Smoke end-to-end (Playwright)

**Aplica?** Sim — a feature adiciona um botão novo na tabela de caixa e muda o comportamento de navegação da tela `/dividir` quando acessada com `?de=caixa`.

**Arquivo:** `frontend/e2e/caixa-split.test.ts` (novo). O `divisao.test.ts` existente cobre o split da tela de reserva (sem `?de=caixa`, redirect → `/almoco/eventos/{id}/reservas`) e **não muda**. O smoke novo cobre o caminho caixa → `/dividir?de=caixa` → `/almoco/caixa`.

**Matriz de acesso por role** (a rota `/dividir` herda o guard `almoco` do layout `(app)/almoco/`):

| Rota | almoco | sem-role |
|------|--------|----------|
| `/almoco/eventos/{id}/reservas/{reservaId}/dividir?de=caixa` | acessa | redireciona fora de /almoco |

**Happy-path crítico:**
1. `beforeAll`: `clearAllEventos()` (idempotência — padrão de `caixa.test.ts`) + seed evento + reserva divisível (qty=2, mesmo seed de `divisao.test.ts` com ID diferente `e2e-caixa-split`)
2. Navegar para `/almoco/caixa`
3. Aguardar linha com a reserva semeada aparecer na tabela (realtime)
4. Clicar no botão "Dividir" da linha
5. Verificar URL mudou para `/dividir?de=caixa` (contém `de=caixa`)
6. Mover 1 unidade para a direita (fill + Tab no input de quantidade)
7. Clicar "Confirmar divisão"
8. Verificar redirect para `/almoco/caixa` (URL final `/almoco/caixa`)
9. Verificar duas linhas "Split Caixa E2E" na tabela (pós-mutação via `onSnapshot`)

**Seed novo?** Reutiliza roles (`almoco`) e helpers (`clearAllEventos`) já existentes em `caixa.test.ts` / `divisao.test.ts`. Nome distinto no seed: `e2e-caixa-split-smoke` / `e2e-caixa-split-reserva` para isolação entre suites caso rodem em paralelo.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/e2e/caixa-split.test.ts` | Smoke Playwright: botão Dividir no caixa → `/dividir?de=caixa` → redirect `/almoco/caixa` + duas linhas na tabela |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/almoco/reserva_types.go` | Adicionar `CheckInNova bool \`json:"checkInNova"\`` em `SplitReservaPayload`; atualizar comentário do `SplitReservaResult` (estava "checkedInAt = agora" — agora condicional) |
| `backend/internal/almoco/split_service.go` | `rightReserva.CheckedInAt`: `orig.CheckedInAt` → condicional `if p.CheckInNova { &now } else { orig.CheckedInAt }`. Comentário na linha atualizado. Nenhuma outra mudança no service. |
| `backend/internal/almoco/split_integration_test.go` | Adicionar 2 testes: `TestIntegration_SplitReserva_CheckInNova_OriginalNull` (original sem check-in + `CheckInNova=true` → original permanece nil, nova tem `checkedInAt ≠ nil`) e `TestIntegration_SplitReserva_CheckInNova_OriginalCheckedIn` (original com check-in + `CheckInNova=true` → original mantém timestamp, nova recebe timestamp diferente ≈ agora) |
| `frontend/src/lib/api.ts` | Adicionar `checkInNova?: boolean` à interface `SplitReservaPayload` |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | Adicionar botão-ícone "Dividir" (`call_split`) na `.acoes-grupo` de cada linha; `onclick` → `goto(\`/almoco/eventos/${evento.id}/reservas/${r.id}/dividir?de=caixa\`)`. Não entra na máquina de expansão. |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/dividir/+page.svelte` | (1) Ler `deCaixa = $page.url.searchParams.get('de') === 'caixa'` no topo do script. (2) Em `onConfirmar`: incluir `checkInNova: deCaixa` no payload. (3) Após `splitReserva` bem-sucedido: `goto(deCaixa ? '/almoco/caixa' : \`/almoco/eventos/${eventoId}/reservas\`)`. |
| `docs/business-rules/almoco-fraterno/reservas.md` | (Doc, Passo 8) Atualizar a nota de contexto L142 — remover "(ainda não construída)" do fluxo de divisão pelo caixa, que esta mordida constrói. Texto normativo BR-ALM-RSV-019..022/026 intocado. |
| `docs/journeys-caixa-feijoada.yaml` | (Doc, Passo 8) Anotar J14 (L303-336) + premissa P03 (L660-664) como realizadas por `caixa-split` no comportamento `checkInNova` (parte deixada para depois por `caixa-divisao`, AD-029). |

## Dependências entre passos

- Passo 2 (split_service.go) depende do Passo 1 (reserva_types.go — field `CheckInNova` precisa existir)
- Passo 3 (split_integration_test.go) depende do Passo 2 (testa a lógica do service)
- Passo 5 (dividir/+page.svelte) depende do Passo 4 (api.ts — interface `SplitReservaPayload` precisa ter `checkInNova?`)
- Passo 6 (caixa/+page.svelte) depende do Passo 4 (confirmar que api.ts está ajustado, mas a mudança no +page.svelte é só de navegação — independência lógica real)
- Passo 7 (smoke e2e) depende de todos os passos anteriores

## Paralelização

- **Passos 1 e 4** (reserva_types.go + api.ts) — arquivos diferentes, independentes → paralelos OK
- **Passos 5 e 6** (dividir/+page.svelte + caixa/+page.svelte) — arquivos diferentes, ambos dependem do Passo 4 → paralelos entre si OK após o Passo 4
- **Passos 2 e 3** — arquivo + teste do mesmo arquivo: sequenciais (lógica antes do teste)
- **Passo 7** (smoke) — serial, depende de tudo

## Riscos e questões em aberto

- **`$page.url.searchParams` em adapter-static — RESOLVIDO (Round 1).** Há precedente funcional: `frontend/src/routes/login/+page.svelte:26` já lê `$page.url.searchParams.get("redirect")` no top-level do `<script>`, sem guard, e o `vite build` passa. Com `ssr = false`, o bloco roda só no browser, onde o client router do SvelteKit já populou `$page.url` antes do script do componente. `const deCaixa = $page.url.searchParams.get('de') === 'caixa'` no top-level é o mesmo padrão — seguro, sem necessidade de `onMount` ou guard. A `/dividir` page já lê `$page.params.id`/`$page.params.reservaId` no top-level (L18-19) e builda.
- **Conflito de IDs de seed com suites paralelas:** `caixa-split.test.ts` usa `clearAllEventos` (limpa tudo) no `beforeAll`. Se rodar em paralelo com `caixa-tabela.test.ts`/`caixa-produtos-inline.test.ts`/`divisao.test.ts` no mesmo emulador, as suites interferem entre si. Sequencial via `just e2e` é o padrão; documentar.
- **`clearAllEventos`/`seedEvento`/`seedReserva` são helpers locais por arquivo (Round 1).** Não existe módulo de helpers compartilhado — cada arquivo e2e copia suas próprias definições (ver `divisao.test.ts` L32-176). O `caixa-split.test.ts` deve **copiar** o padrão, não importar. Imports compartilhados são só `test`/`expect` de `./fixtures/index.ts` e `EMULATOR_FIRESTORE`/`PROJECT_ID` de `./users.ts`.
- **Backward-compatibility do payload — confirmado (Round 1).** `CheckInNova bool` zero-value Go é `false`. Os testes de integração existentes (`split_integration_test.go`) constroem `SplitReservaPayload{Left:…, Right:…}` sem o campo → recebem `false` automaticamente. Nenhum ajuste necessário nos testes existentes. Sem breaking change.
- **Comentário desatualizado em `SplitReservaResult`:** O comentário atual diz `"checkedInAt = agora"` (sempre) — estava incorreto desde AD-029. Passo 1 corrige junto com a adição do campo.
- **Falha pré-existente em `divisao.test.ts:188` (Round 2 — 🟡).** STATE.md:465 registra "e2e 31/32, 1 falha pré-existente em `divisao.test.ts:188`". O `caixa-split.test.ts` (Passo 7) copia o mesmo padrão e pode herdar a flakiness. Se o novo smoke falhar de forma idêntica no `toHaveCount(2)` final, é provável a mesma root cause compartilhada (timing de `onSnapshot` pós-mutação), não bug do código novo — diagnosticar antes de tocar produção (Anti-Loop). Documentado no Passo 7.
- **Gap de doc fechado (Round 2):** `reservas.md:142` e a jornada J14 marcavam o fluxo de divisão pelo caixa como "ainda não construída"/`feature_necessaria`. Esta mordida o constrói; o Passo 8 desfaz essas notas stale. Sem isso, a doc contradiz o código (viola a disciplina de doc-update do projeto).
- **Cancel / seta "← Reservas" / redirect de not-found ainda vão para `/reservas` mesmo com `?de=caixa` (Round 1 — 🟢, fora de escopo).** O Analyst escopa apenas o redirect de **sucesso** para `/almoco/caixa`. Os botões Cancelar/voltar e o redirect de reserva-não-encontrada na `/dividir` permanecem apontando para `/almoco/eventos/{id}/reservas`. Um operador do caixa que cancela cai na lista de reservas, não no caixa — inconsistência menor de UX, deliberadamente fora de escopo para manter o blast radius mínimo. Não implementar agora; registrado como risco residual conhecido.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente (handler thin inalterado, lógica só no service)
- [x] Contrato de API definido antes de qualquer código (campo opcional backward-compatible)
- [x] Mudança de Firestore identificada — nenhuma (campo `checkedInAt` já existe)
- [x] Auth + checagem de role antes de I/O incluídas no plano (herdadas, sem mudança)
- [x] Mutação com audit usa transaction existente (AD-002) — sem nova escrita independente
- [x] CORS não afetado — nenhuma origem nova, nenhum endpoint novo
- [x] Plano de teste cobre: unidade sem emulator (sem novo — flag não altera validação estrutural), integração com emulator (2 novos testes de `CheckInNova`)
- [x] Smoke e2e decidido explicitamente: aplica + escopo definido (`caixa-split.test.ts`)
- [x] Nenhum passo modifica múltiplos arquivos não relacionados
- [x] Oportunidades de paralelização e file locks declarados
- [x] Frontend: nenhum `goto()` novo em `$effect` (navegação é em handler de evento — sem risco de SSR); `$page.url.searchParams` apenas no browser (adapter-static)
- [x] pt-BR em mensagens de erro retornadas — sem mensagem nova (lógica existente inalterada)
