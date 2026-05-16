# Architect: Fundo de Caixa — Acordeon + Inclusão do fundo inicial no final

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.
> Iteração brownfield sobre a feature `fundo-caixa` (concluída 2026-06-14).

## Abordagem

Mudança **majoritariamente aditiva** sobre o que já existe — sem pacote, coleção, rota ou guard
novo. Reusa integralmente o endpoint dedicado `PATCH /almoco/eventos/{id}/fundo-caixa` (AD-031), os
helpers de serialização (`denomData`/`toDenomPtr`/`eventoData`/`snapToEvento`) e o `FundoCaixaPanel`.

Duas frentes independentes:

### 1. Flag persistida "o fundo final inclui o fundo inicial"

Novo campo booleano `fundoFinalIncluiInicial` no documento `Evento`. **Zero-value `false` = "não
inclui"**, que é exatamente o default pedido pela dona do domínio — então eventos existentes sem o
campo são lidos como `false` sem nenhuma migração de dados (o `bool` do Go e o `Boolean(...)` do
normalize já coalescem ausente→false). Isso também faz o estado atual do emulador passar a "confere"
sob a fórmula `final − Σ dinheiro`, conforme a verificação que a dona do domínio descreveu.

A flag **anda junto das contagens no mesmo endpoint** `PATCH /fundo-caixa` — é estado intra-dia do
fundo de caixa, mesma categoria das contagens (AD-031). `FundoCaixaPayload` ganha um `*bool` (ausente
= no-op, como os outros campos). A mutação herda a transação + audit existente (`RunTransaction`,
audit `"fundo de caixa contado"`, AD-002) — **não criar caminho de escrita separado**. O `handler.go`
**não muda**: já decodifica `FundoCaixaPayload` e delega; o campo novo viaja no mesmo corpo.

**Fórmula da Diferença passa a depender da flag** (modifica BR-ALM-CXA-015), derivada no cliente em
`$lib/fundoCaixa.ts`:

| Flag | Fórmula da Diferença | `completo` exige |
|------|----------------------|------------------|
| `false` (não inclui, **default**) | `total final − Σ dinheiro` | apenas **final** contado |
| `true` (inclui) | `(total final − total inicial) − Σ dinheiro` | **inicial E final** contados |

O fundo inicial continua sempre contável/visível (controle de troco) mesmo quando `false`; ele só
não entra no cálculo nem é exigido para a Diferença aparecer.

**Persistência da flag = save imediato no toggle, sem draft/dirty-guard.** Diferente das contagens
(que precisam do guard R5 porque são 10 campos digitados ao longo do tempo — risco de clobber pelo
snapshot realtime), a flag é um único booleano: alterná-la dispara `api.updateFundoCaixa({
fundoFinalIncluiInicial })` na hora. O display espelha `evento.fundoFinalIncluiInicial` (verdade do
servidor); em falha, snackbar de erro + reverte para o valor do `evento`. Isso evita reintroduzir um
dirty-guard para a flag e mantém o realtime consistente entre dispositivos.

### 2. Acordeon no painel

Puramente local de UI, dentro do `FundoCaixaPanel`. Um `$state<boolean>` (default `true` =
expandido) controla a visibilidade do corpo (contagens + flag + Diferença). Cabeçalho vira botão
acessível (`aria-expanded`) que alterna. **Não persiste** — nem no Firestore (não é estado de
domínio, não gera audit) nem entre reloads; recarregar volta a expandido. Recolher **não descarta**
o rascunho de contagem em edição (o draft vive em `$state` do componente, independente da
visibilidade — só o `{#if}`/CSS do corpo muda). Sem `if (browser)`/localStorage para evitar
complexidade de SSR-build (AD-005) sem ganho real para a audiência interna.

**Encaixe na arquitetura:** segue handler/service/types (backend-go.md), normalização no boundary do
snapshot (AD-030/AD-031), componente Svelte 5 runes + m3-svelte (frontend-svelte.md), e smoke e2e de
mutação (AD-023). Registrado como **AD-035**.

## Contrato de API

**Sem rota nova.** Reusa `PATCH /api/v1/almoco/eventos/{id}/fundo-caixa` — só estende o corpo.

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| PATCH | `/api/v1/almoco/eventos/{id}/fundo-caixa` | `FundoCaixaPayload` estendido | `Evento` completo (agora inclui `fundoFinalIncluiInicial`) | Bearer (middleware) | `roles.almoco` (`requireAlmoco`) |

**`FundoCaixaPayload`** (em `fundo_caixa_service.go`) — ganha um terceiro campo opcional:

```
{ "fundoCaixaInicial":      ContaDenominacoes | omitido,
  "fundoCaixaFinal":        ContaDenominacoes | omitido,
  "fundoFinalIncluiInicial": bool             | omitido }   // novo — *bool, ausente = no-op
```

**Validação pré-I/O — guard de "≥1 campo" relaxa:** hoje rejeita 400 quando `inicial` e `final` são
nil. Passa a rejeitar 400 só quando **os três** campos são nil/ausentes (enviar só a flag é válido).
Mensagem inalterada: `"nenhuma contagem de fundo de caixa informada"`. Validação de denominação
negativa inalterada.

**Status codes:** idênticos ao atual (`200`/`400`/`401`/`403`/`404`). A flag não adiciona código novo.

**`Evento` na resposta** passa a carregar `"fundoFinalIncluiInicial": bool` (sempre presente; eventos
antigos retornam `false`). Total e Diferença seguem **fora do contrato** — derivados no cliente.

## Modelo de dados Firestore

Coleção `eventos/{id}` — **um campo novo**. Sem coleção nova, sem index, sem mudança em
`firestore.rules` (mesmo doc já legível pelo SPA — AD-030).

| Campo | Tipo | Index? | Notas |
|-------|------|--------|-------|
| `fundoFinalIncluiInicial` | `bool` | não | Ausente ⇒ `false` ("não inclui"). Sem backfill/migração. |

**Serialização (Admin SDK):**
- `eventoData(e)` adiciona `"fundoFinalIncluiInicial": e.FundoFinalIncluiInicial` (bool puro, igual a
  `reservationsOpen`). Como `UpdateEvento` e `UpdateFundoCaixa` fazem `tx.Set(ref, eventoData(ev))`
  (full-replace) a partir do snapshot lido, incluir o campo nos dois helpers garante que um PATCH de
  preço/contagem **não zere** a flag existente (R2 — mesma simetria das contagens).
- `snapToEvento(snap)` parseia `data["fundoFinalIncluiInicial"]` via coerção bool (espelha
  `reservationsOpen`; ausente → `false`).

**Region:** `northamerica-northeast2` — inalterada.

## Smoke end-to-end (Playwright)

**Aplica? Sim** — a flag é uma **mutação persistida via browser** que altera a Diferença (AD-023:
smoke de caminho-feliz de mutação é obrigatório; só-navegação não conta). O acordeon é UI pura sem
mutação — não exige smoke próprio (comportamento coberto por interação no mesmo teste, sem assert de
persistência).

**Não há rota nem guard novo** → matriz de roles inalterada (`/almoco/caixa` já gated por
`roles.almoco`, coberto por `caixa.test.ts`). Foco = happy-path de mutação da flag.

- **Matriz de acesso por role:** inalterada — não reescrever.

- **Happy-path crítico (estende `frontend/e2e/fundo-caixa.test.ts`, não cria arquivo novo):**
  logado como `roles.almoco`, com evento + reserva com pagamento em dinheiro semeados:
  1. abrir `/almoco/caixa` do evento;
  2. contar fundo **final** (e opcionalmente inicial);
  3. com a flag em **"não inclui"** (default), asserir Diferença = `total final − Σ dinheiro`;
  4. **marcar** a checkbox "o fundo final inclui o fundo inicial" → asserir que a Diferença recalcula
     para `(final − inicial) − Σ dinheiro` sem reload;
  5. **recarregar** a página → a flag persiste marcada e a Diferença permanece na fórmula "inclui".
  Cleanup idempotente de `eventos` via `Bearer owner` (helper `clearAllEventos`, L-003).

- **Acordeon (assert leve, mesmo teste):** acionar o cabeçalho recolhe o corpo (contagens somem do
  DOM/ficam ocultas); reabrir restaura. Sem assert de persistência (estado é efêmero por design).

- **Seed novo?** Reusa seed existente — `roles.almoco` já em `frontend/e2e/users.ts`; evento +
  reserva criados no setup do teste (padrão atual de `fundo-caixa.test.ts`). O seed REST de evento
  **não** precisa do campo novo (a flag nasce `false` por ausência; o teste a alterna pela UE).

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| _(nenhum)_ | Mudança totalmente aditiva sobre arquivos existentes. Nenhum arquivo novo. |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/almoco/types.go` | Campo `FundoFinalIncluiInicial bool` (tag `json:"fundoFinalIncluiInicial"`) em `Evento`. Comentário: ausente ⇒ false = "não inclui" (default). `UpdateEventoPayload` **não muda**. |
| `backend/internal/almoco/service.go` | `eventoData`: emite `"fundoFinalIncluiInicial": e.FundoFinalIncluiInicial`. `snapToEvento`: parseia o campo (coerção bool, espelha `reservationsOpen`). |
| `backend/internal/almoco/fundo_caixa_service.go` | `FundoCaixaPayload` ganha `FundoFinalIncluiInicial *bool`. Guard de "≥1 campo" passa a exigir os **três** nil para 400. Na transação: `if p.FundoFinalIncluiInicial != nil { ev.FundoFinalIncluiInicial = *p.FundoFinalIncluiInicial }`. Audit inalterado (`"fundo de caixa contado"`). |
| `backend/internal/almoco/fundo_caixa_service_test.go` | Caso novo: payload só com a flag é válido (não 400). Ajustar o teste do guard 400 para os três campos nil. |
| `backend/internal/almoco/fundo_caixa_integration_test.go` | Round-trip da flag (PATCH grava → GET = mesmo valor); `UpdateEvento` de preço **preserva** a flag (R2); default `false` quando ausente. Pode estender testes existentes. |
| `frontend/src/lib/types.ts` | `fundoFinalIncluiInicial: boolean` em `Evento`. `FundoCaixaPayload` (em `api.ts`, ver abaixo). |
| `frontend/src/lib/api.ts` | `FundoCaixaPayload` ganha `fundoFinalIncluiInicial?: boolean`. Método `updateFundoCaixa` inalterado (já manda o payload inteiro). |
| `frontend/src/lib/realtime/evento.ts` | `normalizeEvento`: `fundoFinalIncluiInicial: Boolean(data.fundoFinalIncluiInicial)` (ausente → false). |
| `frontend/src/lib/fundoCaixa.ts` | `calcularDiferenca` ganha parâmetro `incluiInicial: boolean` (obrigatório). Ramos: `false` → `esperado = totalConta(final)`, `completo = final != null`; `true` → comportamento atual. |
| `frontend/src/lib/fundoCaixa.test.ts` | Casos para os dois modos da flag + critério de `completo` (não-inclui disponível só com final; inclui exige ambos). Atualizar casos existentes para a nova assinatura. |
| `frontend/src/lib/components/FundoCaixaPanel.svelte` | (a) Acordeon: `$state` expandido (default true) + cabeçalho-botão `aria-expanded`. (b) Checkbox "o fundo final inclui o fundo inicial" → save imediato via `api.updateFundoCaixa`, display de `evento`, reverte em erro. (c) `calcularDiferenca` recebe `incluiInicial: evento?.fundoFinalIncluiInicial ?? false`. (d) Rótulo do componente: "Variação física (final − inicial)" (inclui) vs "Fundo final" (não inclui); mensagem de parcial conforme o modo. |
| `frontend/e2e/fundo-caixa.test.ts` | Estende o smoke: toggle da flag (recalc + persistência) + assert leve do acordeon (ver Smoke e2e). |
| `docs/business-rules/almoco-fraterno/caixa.md` | Modifica **BR-ALM-CXA-015** (fórmula condicional à flag) + adiciona **BR-ALM-CXA-018** (flag de inclusão, default não inclui). |
| `specs/STATE.md` | Registra **AD-035** (flag de inclusão + acordeon) e atualiza "Próxima entrada disponível". |

**`frontend/src/routes/(app)/almoco/caixa/+page.svelte` NÃO muda** — o `FundoCaixaPanel` já recebe
`evento` (de onde lê a flag); nenhuma prop nova.

## Dependências entre passos

- Backend: Passo 2 (`service.go` serialização) e Passo 3 (`fundo_caixa_service.go` payload+guard)
  dependem do Passo 1 (`types.go` campo no `Evento`). Passo 3 usa `snapToEvento`/`eventoData` do 2 → 3
  depende de 2.
- Testes backend: Passo 4 (service unit) e Passo 5 (integration) dependem de 1–2–3.
- Frontend: Passo 7 (`api.ts`) e Passo 8 (`realtime`) dependem do Passo 6 (`types.ts`). Passo 9
  (`fundoCaixa.ts`) depende do 6; Passo 10 (test) depende do 9. Passo 11 (componente) depende de 6,
  7, 9. Passo 12 (e2e) depende de backend (1–3) **e** frontend (6–11) integrados — roda por último.
- Docs/STATE (Passos 13–14) independem de código; podem rodar a qualquer momento, mas o conteúdo da
  BR deve casar com a fórmula implementada (9/11).

## Paralelização

- **Backend (1→2→3→4,5) e frontend (6→7,8,9→10,11) podem progredir em paralelo** até o e2e (12): o
  contrato de wire (`fundoFinalIncluiInicial` camelCase, mesmo endpoint) está fixado aqui.
- Passos 7 e 8 são paralelos (arquivos distintos `api.ts` × `realtime/evento.ts`), ambos só dependem
  do 6. Passos 4 e 5 paralelos (arquivos distintos).
- **File locks:** Passo 2 e Passo 1 tocam arquivos distintos (`service.go` × `types.go`), serial só
  pela dependência de tipo. Passo 11 é o único a tocar `FundoCaixaPanel.svelte`. Passo 9 e 10 tocam
  arquivos distintos. Docs (13) e STATE (14) são arquivos isolados.

## Riscos e questões em aberto

- **R-A — Default por ausência (o ponto central).** A flag DEVE ler `false` quando o campo não existe
  no doc, nos dois lados (`snapToEvento` bool-coerce, `normalizeEvento` `Boolean()`), e
  `calcularDiferenca` DEVE usar a fórmula "não inclui" nesse caso. É o que faz o estado atual do
  emulador virar "confere". Critic: confirmar que não há lugar que assuma `true`/`undefined`.
- **R-B — Assinatura de `calcularDiferenca` muda (breaking).** Tornar `incluiInicial` obrigatório
  força atualizar o componente (11) e os testes (10) juntos. Critic: garantir que nenhum chamador
  ficou com a assinatura antiga (svelte-check/vitest pegam).
- **R-C — `completo` sob "não inclui".** Com flag `false`, Diferença fica disponível só com `final`
  (inicial pode ser null). Não regredir o invariante "ausente ≠ $0,00": quando `final` é null, ainda
  é parcial/indisponível. Critic: checar a tabela-verdade dos dois modos × inicial/final presente.
- **R-D — Toggle da flag vs snapshot realtime (sem draft).** A flag salva imediato e o display espelha
  `evento`. Risco de flicker/estado preso se a UI otimisticamente mutar e o save falhar. Decisão:
  display derivado de `evento`; em erro, snackbar + manter valor do servidor. Critic: confirmar que
  não há `$effect` que copie a flag para um `$state` local sem guard de erro.
- **R-E — Guard "≥1 campo" relaxado.** Esquecer de incluir a flag no guard faria um PATCH só-da-flag
  retornar 400. Passo 3 + teste (4) cobrem; Critic confirma.
- **R-F — R2 (full-replace) para a flag.** Como contagens, a flag tem de estar em `eventoData` **e**
  `snapToEvento` ou um PATCH de preço a apagaria. Mesmo risco já resolvido para contagens; replicar.
- **Questão não-bloqueante:** rótulo exato da checkbox e dos componentes da Diferença em pt-BR fica a
  critério do Coder dentro do padrão m3-svelte; o comportamento (fórmula correta, ausente=não inclui)
  é o que importa.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente (reusa endpoint `/fundo-caixa`, AD-031)
- [x] Contrato de API definido antes de qualquer código (payload estendido com `*bool`; guard relaxado)
- [x] Mudança de Firestore identificada (1 campo bool no doc `eventos`; sem coleção/index/rules novos)
- [x] Auth + checagem de role antes de I/O incluídas no plano (`requireAlmoco` inalterado, primeiro passo)
- [x] Mutação com audit usa transação (reusa `RunTransaction` + audit `"fundo de caixa contado"`, AD-002)
- [x] CORS considerado — sem mudança de origin
- [x] Plano de teste cobre service sem emulator (guard relaxado) + integration (round-trip da flag + R2) + Vitest puro (`calcularDiferenca` nos dois modos)
- [x] Smoke e2e decidido: **aplica** (mutação da flag via browser), escopo = recalc + persistência + assert leve do acordeon
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Oportunidades de paralelização e file locks declarados
- [x] Frontend: Svelte 5 runes; Diferença via `$derived`; acordeon sem `if (browser)`/localStorage (estado efêmero); flag sem draft (save imediato)
- [x] pt-BR na UI e mensagens de erro (mensagens de erro inalteradas; rótulos da flag em pt-BR)
