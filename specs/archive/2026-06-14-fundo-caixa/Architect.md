# Architect: Fundo de Caixa

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Feature **puramente aditiva** sobre o documento `Evento` e a tela de caixa já existentes.
Nenhum pacote, coleção, rota ou guard novo.

**Persistência — endpoint dedicado `PATCH /almoco/eventos/{id}/fundo-caixa`, seguindo AD-031.**
As duas contagens (`fundoCaixaInicial`, `fundoCaixaFinal`) são **estado intra-dia** do evento —
exatamente a categoria que [AD-031](../../specs/STATE.md) separou em endpoint próprio para as
walk-in pools, com o razão explícito de **não poluir o payload de edição de preço/data com campos
de estado intra-dia** e de permitir **audit específico + validação própria**. Reusar
`UpdateEventoPayload` foi **considerado e rejeitado por contradizer AD-031** (e por dar audit
genérico `"evento editado"`, indistinguível de uma edição de preço — ruim para uma feature de
conciliação de caixa). A decisão foi tomada pela dona do domínio no harden (Round 2).

O caminho espelha `UpdatePools` byte-a-byte ([pools_service.go](../../backend/internal/almoco/pools_service.go)):
novo `fundo_caixa_service.go` com `FundoCaixaPayload` + `Service.UpdateFundoCaixa`, rota
`r.Patch("/eventos/{id}/fundo-caixa", h.updateFundoCaixa)` em `handler.go`, e
`UpdateFundoCaixa` rodando **`RunTransaction` com mutação + audit na mesma transação** (AD-002):
lê o doc fresco via `snapToEvento`, aplica os ponteiros presentes, `tx.Set(ref, eventoData(ev))`,
e grava audit `"fundo de caixa contado"`. Papel mínimo `requireAlmoco` (idêntico a pools).

Os campos do payload são **ponteiros** (`*ContaDenominacoes`): ausente = no-op. O caixa que conta
só o final envia só `fundoCaixaFinal` — não toca o inicial. **Validação pré-I/O** (espelha pools):
pelo menos um campo informado, senão 400 `"nenhuma contagem de fundo de caixa informada"`; qualquer
denominação < 0 → 400 `"quantidade de denominação não pode ser negativa"`. Duas contagens
simultâneas do **mesmo** campo: last-write-wins serializado pela transação — aceitável (edge case
do Analyst).

**R2 vale para os DOIS endpoints.** `eventoData`/`snapToEvento` ganham os campos no mesmo passo
(Passo 2). Como `UpdateEvento` (preço/data) também faz `tx.Set(ref, eventoData(ev))` full-replace,
incluir as contagens nos dois helpers garante que um PATCH de preço **não apaga** uma contagem
existente — exatamente o que `TestIntegration_UpdatePools_UpdateEventoPreservesPool` protege para
pools. O integration test do fundo de caixa cobre a simetria nos dois sentidos.

**Diferença — derivada no cliente, nunca persistida.** Backend só armazena as contagens; não
calcula nem grava a Diferença (evita valor parado, EVT-024). A tela de caixa já assina
`subscribeEvento` (doc do evento) e `subscribeReservas` (subcoleção) — as duas fontes da
Diferença. Um módulo puro `$lib/fundoCaixa.ts` deriva total de uma contagem (BR-CXA-014), Σ
pagamentos `method="dinheiro"` sobre as reservas, e a Diferença (BR-CXA-015) com estado
`completo|parcial` e direção `sobra|falta|confere`. Lógica pura = testável em Vitest sem DOM,
fechando o buraco do L-001 na parte calculável.

**Money em centavos (int).** Cada denominação é uma **contagem** de cédulas/moedas (int ≥ 0); o
total é derivado em centavos de CAD, consistente com `Payment.Amount` e os campos de preço. O
total nunca é armazenado — é sempre recalculado da contagem.

**Tabela canônica denominação→centavos** (fonte de verdade duplicada em Go `ContaDenominacoes.Total()`
e TS `DENOMINACOES` — W1; um teste em cada lado assere os 10 valores para travar divergência):

| Chave | `c100` | `c50` | `c20` | `c10` | `c5` | `c2` | `c1` | `c025` | `c010` | `c005` |
|-------|-------:|------:|------:|------:|-----:|-----:|-----:|-------:|-------:|-------:|
| Centavos | 10000 | 5000 | 2000 | 1000 | 500 | 200 | 100 | 25 | 10 | 5 |

`Total() = Σ (quantidade_chave × centavos_chave)`. As 10 chaves cobrem cédulas ($100..$5) e
moedas ($2, $1 — *toonie/loonie* — e $0.25/$0.10/$0.05); não há $0.01 (penny retirado de
circulação no CAD). Mesma tabela, mesma ordem desc, nos dois lados.

**Encaixe na arquitetura:** segue handler/service/types (backend-go.md §3), normalização no
boundary do snapshot (AD-030/AD-031, espelhando `realtime/evento.ts`), componente Svelte 5 runes
+ m3-svelte (frontend-svelte.md), e smoke e2e de mutação (AD-023).

## Contrato de API

**Rota nova dedicada** (espelha `PATCH .../pools`, AD-031). Não toca `UpdateEventoPayload`.

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| PATCH | `/api/v1/almoco/eventos/{id}/fundo-caixa` | `FundoCaixaPayload` — `fundoCaixaInicial?: ContaDenominacoes` e `fundoCaixaFinal?: ContaDenominacoes` (ambos opcionais; ausente = no-op; pelo menos um obrigatório) | `Evento` completo (já inclui as duas contagens) | Bearer (middleware) | `roles.almoco` (`requireAlmoco`) |

**`FundoCaixaPayload`** (em `fundo_caixa_service.go`, espelha `UpdatePoolsPayload`):

```
{ "fundoCaixaInicial": ContaDenominacoes | omitido,
  "fundoCaixaFinal":   ContaDenominacoes | omitido }
```

**`ContaDenominacoes`** (em `types.go`; 10 campos int ≥ 0, camelCase no wire):

```
{ "c100": int, "c50": int, "c20": int, "c10": int, "c5": int,
  "c2": int, "c1": int, "c025": int, "c010": int, "c005": int }
```

**Status codes** (espelha `UpdatePools`):
- `200` — sucesso, retorna o `Evento` atualizado com as contagens.
- `400` — nenhuma contagem informada (`"nenhuma contagem de fundo de caixa informada"`) **ou** alguma quantidade de denominação negativa (`"quantidade de denominação não pode ser negativa"`).
- `401` — sem token (middleware).
- `403` — sem `roles.almoco`.
- `404` — evento não encontrado.

Nota: este endpoint **não** herda a janela de edição de 90 dias nem a validação de data do
`UpdateEvento` — é mutação de estado intra-dia do evento corrente (igual a pools, que também não
revalida data). Sem `409`.

**Total e Diferença não estão no contrato** — são derivados no cliente. A resposta carrega só as
contagens brutas; o cliente computa via `$lib/fundoCaixa.ts`.

## Modelo de dados Firestore

Coleção `eventos/{id}` — **dois campos novos**, ambos mapas aninhados opcionais. Sem coleção
nova, sem index secundário, sem mudança em `firestore.rules`.

| Campo | Tipo | Index? | Notas |
|-------|------|--------|-------|
| `fundoCaixaInicial` | mapa `ContaDenominacoes` ou `null` | não | `null`/ausente = não contado. ≠ contagem com todos os campos em 0. |
| `fundoCaixaFinal` | mapa `ContaDenominacoes` ou `null` | não | idem. |

Cada mapa tem 10 chaves int (`c100`..`c005`).

**Serialização (Admin SDK):**
- `eventoData(e)` adiciona `"fundoCaixaInicial": denomData(e.FundoCaixaInicial)` e idem final,
  onde `denomData(nil) → nil` (Firestore grava `null`) e `denomData(&c) →` mapa de 10 ints.
  Como **tanto `UpdateFundoCaixa` quanto `UpdateEvento`** fazem `tx.Set(ref, eventoData(ev))`
  (full replace) a partir do snapshot lido na transação, o round-trip preserva contagens não
  tocadas — e um PATCH de preço via `UpdateEvento` não apaga uma contagem existente (R2).
- `snapToEvento(snap)` parseia os dois campos via helper `toDenomPtr(data["..."])` →
  `*ContaDenominacoes` (`nil` se ausente/`null`).

**Rules:** a leitura do doc `eventos/{id}` pelo SPA já é autorizada (AD-030, mesma regra que
`subscribeEvento` usa hoje). Campos novos no mesmo doc não exigem regra nova. Escrita continua
só via backend (Admin SDK ignora rules).

**Region:** `northamerica-northeast2` — inalterada.

## Smoke end-to-end (Playwright)

**Aplica? Sim** — a feature adiciona um fluxo de **mutação via browser** (contar → salvar →
persistir) na tela de caixa. AD-023/L-001 tornam o smoke de caminho-feliz de mutação obrigatório;
smoke só-navegação/guard não conta.

Não há rota nem guard novo (o painel vive em `/almoco/caixa`, já coberto pela matriz de acesso do
`(app)/almoco` layout). Logo o foco do smoke é o **happy-path de mutação**, não a matriz de roles.

- **Matriz de acesso por role:** inalterada — `/almoco/caixa` já é gated por `roles.almoco` no
  `(app)/almoco/+layout.svelte` e coberto pelo smoke existente (`caixa.test.ts`). Não reescrever.

- **Happy-path crítico (mutação):** logado como usuário `roles.almoco`, com um evento semeado:
  1. abrir `/almoco/caixa` do evento;
  2. no painel de fundo de caixa, preencher quantidades de denominação do **fundo inicial** e do
     **fundo final**;
  3. salvar;
  4. asserir persistência: recarregar a página e confirmar que os totais/quantidades reaparecem
     **e** que a Diferença exibida bate com `(total final − total inicial) − Σ dinheiro` (com pelo
     menos um pagamento em dinheiro semeado na reserva para a Diferença não ser trivialmente a
     variação pura). Idempotente: cleanup de `eventos` via `Bearer owner` (helper `clearAllEventos`
     de `frontend/e2e/caixa.test.ts`, L-003).

- **Seed novo?** Reusa seed existente — usuário `roles.almoco` já está em `frontend/e2e/users.ts`;
  o evento e a reserva com pagamento em dinheiro são criados no setup do próprio teste (padrão de
  `caixa.test.ts`). Sem novo role/doc no `global-setup.ts`.

- **Nota de seed (Round 2 #2):** o seed REST de evento em `caixa.test.ts` enumera
  `updateMask.fieldPaths` campo a campo e **não** inclui `fundoCaixaInicial`/`fundoCaixaFinal`. Isso
  é intencional para o happy-path — a contagem **nasce pela UI** (contar → salvar via
  `updateFundoCaixa`), então o seed não precisa pré-popular as contagens. O Coder não deve assumir
  que o evento semeado já traz contagens; se algum caso futuro precisar pré-popular, adicionar os
  dois fieldPaths ao seed.

Arquivo: `frontend/e2e/fundo-caixa.test.ts`.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `backend/internal/almoco/fundo_caixa_service.go` | `FundoCaixaPayload` (2 `*ContaDenominacoes`) + `Service.UpdateFundoCaixa` — espelha `pools_service.go`: `requireAlmoco`, validação pré-I/O (≥1 campo; nenhuma denominação < 0), `RunTransaction` (snapToEvento → aplica ponteiros → `tx.Set(eventoData)` → audit `"fundo de caixa contado"`). Helpers `denomData`/`toDenomPtr` podem morar aqui ou em service.go. |
| `backend/internal/almoco/fundo_caixa_service_test.go` | Sem emulator (cliente `nil`, espelha `pools_service_test.go`): sem `roles.almoco` → 403; nenhuma contagem → 400; denominação negativa → 400. Mais teste puro de `ContaDenominacoes.Total()` (tabela canônica W1). |
| `backend/internal/almoco/fundo_caixa_handler_test.go` | Espelha `pools_handler_test.go`: sem token → 401; corpo malformado → 400; happy-path → 200 (handler delega ao service). |
| `backend/internal/almoco/fundo_caixa_integration_test.go` | Sob emulador (espelha `pools_integration_test.go`): PATCH grava `fundoCaixaInicial`+`fundoCaixaFinal` → GET idêntico; campo não enviado permanece `nil` (R1); `UpdateEvento` de preço **não apaga** contagem (R2, espelha `TestIntegration_UpdatePools_UpdateEventoPreservesPool`); evento inexistente → 404; audit na mesma tx. |
| `frontend/src/lib/fundoCaixa.ts` | Lógica pura: `totalConta(c)` (BR-CXA-014), `somaDinheiro(reservas)` (Σ `method="dinheiro"`), `calcularDiferenca({inicial, final, somaDinheiroCents})` → `{ valor, esperado, somaDinheiroCents, completo, direcao }`. Constante `DENOMINACOES` (centavos por chave, tabela canônica, desc). |
| `frontend/src/lib/fundoCaixa.test.ts` | Vitest do módulo puro: `DENOMINACOES` = tabela canônica; total (incl. todos-zero ≠ não-contado), Σ dinheiro ignora square/etransfer, Diferença sobra/falta/confere, estado parcial quando falta inicial e/ou final. |
| `frontend/src/lib/components/FundoCaixaPanel.svelte` | Painel na tela de caixa: dois editores de contagem (inicial/final) por denominação, totais derivados, bloco Diferença (zero × não-zero + direção + componentes). Owna o draft (guard R5) + chama `api.updateFundoCaixa` + snackbar. Props: `eventoId`, `evento`, `somaDinheiroCents`. |
| `frontend/e2e/fundo-caixa.test.ts` | Smoke Playwright de mutação (ver seção Smoke e2e). |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/almoco/types.go` | Novo tipo `ContaDenominacoes` (10 ints + tags JSON `c100`..`c005`) com método `Total() int` (centavos). Campos `FundoCaixaInicial`/`FundoCaixaFinal *ContaDenominacoes` em `Evento`. **`UpdateEventoPayload` NÃO muda** (contagem não entra no payload de preço/data — AD-031). |
| `backend/internal/almoco/service.go` | `snapToEvento`: parse dos dois mapas via `toDenomPtr`. `eventoData`: emite os dois via `denomData`. Helpers `denomData` + `toDenomPtr` (se não em `fundo_caixa_service.go`). **`UpdateEvento` não muda** além do round-trip herdado dos helpers. |
| `backend/internal/almoco/handler.go` | Rota `r.Patch("/eventos/{id}/fundo-caixa", h.updateFundoCaixa)` (junto da linha de pools) + handler `updateFundoCaixa` (espelha `updatePools`: decode `FundoCaixaPayload`, `mw.UIDFromContext`, `rolesFromCtx`, delega, `writeJSON`). |
| `frontend/src/lib/types.ts` | Interface `ContaDenominacoes` (10 `number`); campos `fundoCaixaInicial`/`fundoCaixaFinal: ContaDenominacoes \| null` em `Evento`. |
| `frontend/src/lib/api.ts` | Interface `FundoCaixaPayload` (`fundoCaixaInicial?`/`fundoCaixaFinal?: ContaDenominacoes`) + método `updateFundoCaixa(eventoId, payload): Promise<Evento>` (espelha `updatePools`). **`UpdateEventoPayload` NÃO muda.** |
| `frontend/src/lib/realtime/evento.ts` | `normalizeEvento`: parse dos dois mapas → objeto `ContaDenominacoes` ou `null` (nunca tratar ausente como zeros — R1). |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | Derivar `somaDinheiroCents` das reservas (já no estado, via `$derived` — R4); renderizar `<FundoCaixaPanel>` com `evento`, `eventoId`, `somaDinheiroCents`. |

## Dependências entre passos

- Passo 2 (service: serialização `eventoData`/`snapToEvento` + helpers) e Passo 2b
  (`fundo_caixa_service.go` + rota no handler) dependem do Passo 1 (types: `ContaDenominacoes` +
  campos no `Evento`) — referenciam os tipos novos. 2b depende de 2 (usa `snapToEvento`/`eventoData`).
- Passos 3, 3b, 4 (testes backend: service unit, handler, integration) dependem de 1–2–2b.
- Passo 6 (api.ts `FundoCaixaPayload` + `updateFundoCaixa`) e Passo 7 (realtime normalize) dependem
  do Passo 5 (types.ts `ContaDenominacoes`).
- Passo 8 (`fundoCaixa.ts`) depende do Passo 5 (usa `ContaDenominacoes`/`Payment`); Passo 9 (test)
  depende do 8.
- Passo 10 (componente) depende dos Passos 5, 6, 8 (tipos + api + lógica pura).
- Passo 11 (wire na page) depende do Passo 10.
- Passo 12 (smoke e2e) depende do backend (1–2b) **e** do frontend (10–11) já integrados — é o
  gate fim-a-fim, roda por último.

## Paralelização

- **Backend (1→2→2b→3,3b,4) e frontend de tipos (5→6,7) podem começar em paralelo** até o ponto de
  integração: o contrato do wire (`ContaDenominacoes` camelCase, rota `/fundo-caixa`) é fixado neste
  Architect, então Go e TS podem ser escritos sem se bloquear. O smoke (12) reconcilia.
- Passos 3, 3b e 4 (testes backend) são paralelos entre si — arquivos distintos.
- Passos 6 e 7 são paralelos entre si (`api.ts` × `realtime/evento.ts`), ambos só dependem do 5.
- **File locks:** Passo 2 toca `service.go`; Passo 2b cria `fundo_caixa_service.go` e toca
  `handler.go` — arquivos distintos do Passo 2, mas 2b lê o que 2 escreveu, logo serial 2→2b.
  Passo 11 é o único a tocar `caixa/+page.svelte` — serial.

## Riscos e questões em aberto

- **R1 — Ausente vs zeros.** `*ContaDenominacoes nil` (não contado) deve sobreviver round-trip
  Firestore como `null`, não virar `{c100:0,...}`. `denomData(nil)→nil` e `toDenomPtr` retornando
  `nil` para ausente são o ponto crítico; o normalize do frontend também não pode coalescer para
  zeros. Edge case do Analyst "contagem todos-zero ≠ não-contado" depende disso. Critic: checar
  os dois boundaries.
- **R2 — `tx.Set` full-replace e regressão de campos.** `UpdateEvento` reescreve o doc inteiro a
  partir do snapshot; se `snapToEvento`/`eventoData` não incluírem as contagens, um PATCH de
  preço **apagaria** uma contagem existente. Os dois helpers têm de ganhar os campos no mesmo
  passo (Passo 2). Critic: confirmar simetria snap↔data.
- **R3 — Coerção `bind:value` number (L-001).** Inputs de quantidade por denominação são
  `type="number"`; garantir que o componente trate o valor como número (não string) e que o
  smoke e2e exercite o submit real — é exatamente o falso-verde que o AD-023 existe para pegar.
- **R4 — Diferença realtime.** A Diferença tem de reagir a mudanças de pagamento em dinheiro sem
  reload (deriva de `reservasRaw` reativo). Risco de derivar de cópia estática; usar `$derived`
  sobre o estado já reativo da página.
- **R5 — Draft de contagem vs snapshot realtime (clobber).** `FundoCaixaPanel` owna um rascunho
  editável das quantidades, mas a page reassina `subscribeEvento` e o `evento` (logo as contagens
  persistidas) muda ao vivo — inclusive por outro dispositivo. Se o componente re-semeasse o draft
  de `evento` a cada snapshot, sobrescreveria o que o caixa está digitando (pior caso: salva zeros).
  Mesma classe do dirty-guard `edSeed` já usado na edição inline de reserva
  ([caixa/+page.svelte](../../frontend/src/routes/(app)/almoco/caixa/+page.svelte#L275)). Decisão:
  o draft é semeado de `evento` **na montagem / quando o painel não está sujo**; enquanto sujo, um
  snapshot novo **não** reescreve os campos em edição (apenas a Diferença derivada e os totais
  persistidos exibidos lado-a-lado atualizam). Critic: confirmar que o componente não faz
  `$effect` que copie `evento → draft` incondicionalmente.
- **Questão em aberto (não-bloqueante):** indicador visual de "parcial" (falta inicial/final) —
  texto vs ícone — fica a critério do Coder dentro do padrão m3-svelte; o comportamento (não
  mostrar Diferença como $0,00 real) é o que importa.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente (endpoint dedicado espelhando `pools_service.go`, AD-031)
- [x] Contrato de API definido antes de qualquer código (rota `/fundo-caixa` + `FundoCaixaPayload` + `ContaDenominacoes`)
- [x] Mudança de Firestore identificada (2 campos no doc `eventos`; sem coleção/index/rules novos)
- [x] Auth + checagem de role antes de I/O incluídas no plano (`requireAlmoco` é o primeiro passo de `UpdateFundoCaixa`; validação ≥1 campo + denominação negativa é pré-I/O)
- [x] Mutação com audit usa transação (`RunTransaction` + audit `"fundo de caixa contado"` na mesma tx, AD-002)
- [x] CORS considerado — sem mudança de origin
- [x] Plano de teste cobre service sem emulator (validação 400/403) + integration sob emulador (round-trip + audit) + Vitest puro (`fundoCaixa.ts`)
- [x] Smoke e2e decidido explicitamente: **aplica** (mutação via browser, AD-023), escopo = happy-path de contagem→salvar→persistir + Diferença
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Oportunidades de paralelização e file locks declarados
- [x] Frontend: componente Svelte 5 runes; Diferença via `$derived` sobre estado reativo; sem novo guard (reusa layout `(app)/almoco`)
- [x] pt-BR em mensagens de erro retornadas (`"quantidade de denominação não pode ser negativa"`) e na UI
