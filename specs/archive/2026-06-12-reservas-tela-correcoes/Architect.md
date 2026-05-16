# Architect: Correções da tela de reservas

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Mudança **100% frontend** (SvelteKit SPA, Svelte 5 runes). Nenhum endpoint, type Go,
`firestore.rules` ou regra de negócio muda. Reorganização de UI sobre os endpoints já
existentes (`createReserva`, `updateReserva`, `deleteReserva`) e troca do controle de override
por um fluxo de confirmação-e-retentativa.

Três frentes:

1. **Lista de reservas** — remover os botões **Check-in** e **Dividir** de cada item (e o
   handler `onCheckIn` + imports `checkIn`/`undoCheckIn`). **Registrar pagamento** permanece.
   Adicionar **Cancelar reserva** por item, com confirmação **inline na própria lista**,
   reusando o padrão de expansão por-item que a tela já usa para pagamento (`pagandoReservaId`
   → novo `cancelandoReservaId`). O botão de cancelar fica **oculto** quando `r.checkedInAt`
   está preenchido (BR-ALM-RSV-015, defesa em profundidade — §5 frontend-svelte). Ao confirmar,
   chama `api.deleteReserva` e remove o item do array `reservas`.

2. **Override sob demanda nos dois editores** (novo e existente) — remover a checkbox `force`.
   O submit passa a uma função `enviar(force: boolean)`: a primeira tentativa usa `force=false`;
   no `catch`, se `e.status === 409` **e** `force` ainda era `false`, guarda a mensagem de erro
   do backend em `overrideMotivo` e renderiza uma confirmação; se o usuário confirmar, chama
   `enviar(true)`. Qualquer outro erro (400/404/…) ou um 409 que volte **com** `force=true` vai
   para o snackbar — isso fecha o loop (edge case do Analyst.md). O trigger é estritamente
   `status === 409` porque, nas rotas de create/update do backend, **todos** os 409 são gates
   dispensáveis por `force` (capacidade, estoque, duplicidade nome/contato, reservas encerradas);
   `item duplicado` é 400 (não dispensável) e corretamente não oferece override.

3. **Confirmação de override com auto-scroll** — encapsular a confirmação num componente
   apresentacional reusável `OverrideConfirm.svelte` que, **ao montar**, rola a si próprio para a
   viewport (`bind:this` na raiz + `onMount` → `scrollIntoView({ behavior: "smooth", block:
   "center" })`, mesmo padrão do caixa em [caixa/+page.svelte:361]). Montar o componente = ele se
   mostra. Isso centraliza o "não esquece o scroll" num único lugar e evita duplicar o ref/tick
   nos dois editores. Props: `motivo`, `disabled`, `onconfirm`, `oncancel`.

4. **Rodapés** — editor existente: `Salvar` + `Voltar` (remover `Cancelar reserva` e seu card
   de confirmação, que migram para a lista). Nova reserva: `Criar reserva` + `Voltar` (renomear o
   atual botão "Cancelar" de navegação, comportamento idêntico).

Guards reativos não são tocados (nenhuma navegação nova em `$effect`); os `goto` continuam em
handlers de clique/submit. Svelte 5 runes em todo código novo (§3 frontend-svelte).

## Contrato de API

**Sem mudança de contrato.** A feature reusa endpoints existentes; muda apenas quando/como o
campo `force` é enviado e como o frontend reage ao 409.

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| POST | `/api/v1/eventos/{id}/reservas` | `{name, contact, items, productItems, extraCharge, force}` | `Reserva` ou `409` (gate dispensável por `force`) | Bearer | `roles.almoco` |
| PUT/PATCH | `/api/v1/eventos/{id}/reservas/{reservaId}` | idem | `Reserva` ou `409` | Bearer | `roles.almoco` |
| DELETE | `/api/v1/eventos/{id}/reservas/{reservaId}` | — | `204`/`Reserva` ou `409` (reserva com check-in, RSV-015) | Bearer | `roles.almoco` |

Semântica do 409 relevante ao fluxo de override (já implementada no backend, ver
`reserva_service.go`): capacidade de carne/vegana insuficiente, estoque de produto insuficiente,
nome/contato duplicado, reservas encerradas. Todos são dispensados quando `force=true`. O client
`apiFetch` já anexa `status` ao erro lançado ([api.ts:153-155]) — é o que o fluxo consome.

## Modelo de dados Firestore

Sem mudança no schema. Sem coleções novas, sem indexes secundários, sem alteração de
`firestore.rules`. Nenhuma escrita nova no Firestore — as mutações já existentes
(`deleteReserva`, `updateReserva`, `createReserva`) já fazem capacidade/estoque + audit em
transação no backend e não são tocadas.

## Smoke end-to-end (Playwright)

**Aplica?** Sim — a feature altera a superfície de interação que o reservador percorre no
browser (ações por item na lista, fluxo de override multi-passo no editor). Estende o arquivo
existente `frontend/e2e/reservas.test.ts`.

**Matriz de acesso por role:** inalterada. As rotas (`/almoco/eventos/{id}/reservas` e filhas)
já são guardadas por `roles.almoco` e cobertas pelo guard existente; esta feature não adiciona
rota nem gate novo. Não re-testar a matriz — focar nos happy-paths novos.

| Rota | almoco | demais roles |
|------|--------|--------------|
| `/almoco/eventos/{id}/reservas*` | acessa (guard existente) | redireciona (já coberto) |

**Happy-paths críticos** (novos, role `almoco`, reusam `SEED_EVENTO_ID`):

1. **Cancelar na lista** — criar reserva → na lista, acionar **Cancelar reserva** → confirmação
   inline aparece → confirmar → reserva some da lista.
2. **Lista sem ações de caixa** — após criar, asserir que **Check-in** e **Dividir** não estão
   na lista e **Cancelar reserva** está (defesa: também que Registrar pagamento permanece).
3. **Override** (stretch, alto valor — cobre a lógica mais arriscada) — semear evento com
   `veganRemaining` baixo (ex.: 0), criar reserva vegana que excede → confirmação de override
   com o motivo aparece → confirmar → sucesso, reserva na lista. Usa seed dedicado para não
   colidir com o `SEED_EVENTO_ID` dos testes de capacidade cheia.

**Seed novo?** Reusa `SEED_EVENTO_ID` para (1) e (2). Para (3), um segundo evento semeado com
capacidade vegana esgotada, limpo em `beforeAll`/`afterAll` como o existente. Sem novos roles no
Auth emulator (`role: "almoco"` já semeado).

**Regressão:** os dois testes existentes em `reservas.test.ts` permanecem válidos — usam botão
"Criar reserva" (inalterado) e não dependem de Check-in/Dividir/checkbox de override.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/src/lib/components/OverrideConfirm.svelte` | Card de confirmação de override, reusável pelos dois editores. Props `motivo: string`, `disabled: boolean`, `onconfirm: () => void`, `oncancel: () => void`. Auto-scroll para a viewport no `onMount` (`bind:this` + `scrollIntoView`). Strings pt-BR. |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` | Remover botões Check-in e Dividir + handler `onCheckIn` + imports `checkIn`/`undoCheckIn`. Adicionar estado `cancelandoReservaId` + botão **Cancelar reserva** (oculto se `r.checkedInAt`) + bloco de confirmação inline por item + handler `onCancelar` (chama `api.deleteReserva`, remove do array). Manter Registrar pagamento. |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/+page.svelte` | Remover checkbox `force`, botão **Cancelar reserva**, card de confirmação de cancelamento e `confirmarCancelamento`/`confirmingCancel`. Refatorar submit para `enviar(force)`. Adicionar estado `overrideMotivo` + render de `OverrideConfirm`. Rodapé: **Salvar** + **Voltar** (navega à lista). |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/novo/+page.svelte` | Refatorar submit para `enviar(force)`. Adicionar `overrideMotivo` + `OverrideConfirm`. Renomear botão "Cancelar" → **Voltar** (navegação idêntica). |
| `frontend/e2e/reservas.test.ts` | Adicionar smoke: cancelar na lista, ausência de Check-in/Dividir, override (com 2º evento semeado de capacidade esgotada). |

## Dependências entre passos

- **Passo 1** (criar `OverrideConfirm.svelte`) deve preceder **Passos 3 e 4** (editores que o importam) — dependência de compilação.
- **Passo 2** (lista) é independente do componente — não usa `OverrideConfirm`.
- **Passo 5** (e2e) depende de 2, 3 e 4 estarem prontos (exercita os comportamentos no browser).
- Validação final (`npm run lint && npm run check`) depois de todos os passos de código.

## Paralelização

- **Passo 2** (lista) é independente de **Passos 1/3/4** — arquivo distinto, sem import compartilhado. Pode rodar concorrente.
- **Passos 3 e 4** (editor existente e novo) tocam arquivos distintos e podem ser paralelos **entre si**, mas ambos dependem do Passo 1.
- **File locks:** cada passo mexe num único arquivo distinto; sem dois passos no mesmo arquivo. Passo 5 é o único a tocar `reservas.test.ts`.

## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar:

- **Loop de override:** a guarda `status === 409 && !force` é o que impede reabrir a confirmação
  infinitamente. Confirmar que nenhuma rota de create/update retorna 409 **sob** `force=true`
  (a leitura de `reserva_service.go` indica que não — produtos têm piso em 0, não erro). Se
  existir, o fallback (snackbar) ainda evita loop, mas vale validar.
- **Abrangência do gate 409:** assumimos que todo 409 de create/update é dispensável por `force`.
  Se algum 409 novo não-dispensável for introduzido no futuro, a UI ofereceria override que o
  backend rejeitaria de novo → cairia no snackbar (degradação aceitável, não loop).
- **Timing do scroll:** `OverrideConfirm` rola no `onMount`. Como ele só monta quando
  `overrideMotivo` passa a não-nulo, o `onMount` ocorre após o DOM existir — sem necessidade de
  `tick()` manual nos editores. Validar que `scrollIntoView` no `onMount` pega o elemento já no
  layout (caso contrário, envolver em `requestAnimationFrame`).
- **Estado residual de override:** ao corrigir o formulário e reenviar, `overrideMotivo` deve ser
  limpo no início de `enviar()` para não exibir confirmação obsoleta.
- **Cancelar na lista vs. check-in concorrente:** a reserva pode ter ganho `checkedInAt` (via
  caixa) entre o load e o clique. A UI esconde o botão por `r.checkedInAt`, mas o backend é a
  autoridade (409 RSV-015) — tratar o erro do `deleteReserva` com snackbar.
- **Duplicação do fluxo `enviar(force)`** entre os dois editores: aceita como duplicação pequena
  (Medium). O componente compartilhado cobre a parte visual+scroll; a control-flow fica por-página
  por estar acoplada a `createReserva` vs `updateReserva`. Critic pode propor extração se julgar.

## Checklist do Architect

- [x] Abordagem encaixa no padrão existente (expansão por-item da lista; componente apresentacional; runes Svelte 5)
- [x] Contrato de API definido — **sem mudança**, reusa endpoints; 409 documentado
- [x] Mudança de Firestore identificada — **nenhuma** (sem schema, rules ou index)
- [x] Auth + checagem de role: inalterada; rotas já guardadas por `roles.almoco`
- [x] Mutação com audit: nenhuma mutação nova no frontend; backend já atômico
- [x] CORS: sem mudança de origin
- [x] Plano de teste: `lint`+`check` + smoke e2e estendendo `reservas.test.ts`; sem backend = sem go test
- [x] Smoke e2e decidido — **aplica**, escopo definido (cancelar na lista, ausência de check-in/dividir, override)
- [x] Nenhum passo modifica vários arquivos não relacionados — 1 arquivo por passo
- [x] Paralelização e file locks declarados
- [x] Frontend: guards reativos intocados; sem `goto` novo em `$effect`; sem store novo
- [x] pt-BR em todas as strings de UI novas
