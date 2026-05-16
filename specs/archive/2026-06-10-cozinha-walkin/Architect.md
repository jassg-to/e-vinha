# Architect: Cozinha — visão de preparo, pools de walk-in e realtime

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Brownfield sobre o módulo `almoco` existente. Três frentes, encaixando nos padrões atuais:

**Backend — pools como campos do doc `Evento`, endpoint dedicado de escrita.**
Os três walk-in pools (`tradicionalWalkinRemaining`, `simplesWalkinRemaining`, `veganWalkinRemaining`)
são `*int` no struct `Evento` (nil = `null` = modo véspera; distinguir `null` de `0` é o gate de modo,
então ponteiro, não `int`). `snapToEvento`/`eventoData` ganham os três campos — assim os fluxos
existentes (`CreateEvento`, `UpdateEvento`) os preservam de graça: criação grava `null`, e o
`tx.Set(ref, eventoData(ev))` da edição de preços reescreve os pools inalterados (a struct vem
completa de `snapToEvento`).

A escrita das pools vai num **endpoint dedicado** `PATCH /almoco/eventos/{id}/pools`, **não** numa
extensão do `PATCH /eventos/{id}` de evento. Justificativa: o PATCH de evento carrega janela de 90
dias, proximidade ±14d e validação de data — regras de metadados de evento (persona Gestão) que não
fazem sentido para a edição de pool de alta frequência da cozinha. Endpoint próprio dá payload
focado, audit com ação própria ("pools de walk-in atualizadas") e zero acoplamento com aquela lógica.
Semântica de ponteiro: campo ausente = no-op (editar uma pool isolada — BR-ALM-EVT-017); "abrir o dia"
envia os três juntos. Permissão `requireAlmoco` (qualquer `roles.almoco` — BR-ACL-005), idêntica aos
demais métodos do módulo. Mutação + audit na mesma transação (AD-002), espelhando `UpdateEvento`
(read-modify-write com `tx.Get` para 404 → `tx.Set` doc completo → `tx.Create` audit).

**Firestore — primeira leitura realtime do _doc_ do evento.** Nova regra de read em
`eventos/{eventoId}` com o mesmo predicado da regra de reservas (`roles.almoco != null`, AD-030);
write permanece `false`. Regras do Firestore não cascateiam: a regra do doc não afeta a subcoleção
`reservas` (mantém a sua) nem `produtos` (segue deny-all — Admin SDK only, produtos-realtime fora de
escopo). O doc expõe preços/capacidades ao SPA — aceito pelo Analyst para `roles.almoco`.

**Frontend — rota nova + listener novo + fio realtime no caixa.**
- Novo listener `realtime/evento.ts` (`subscribeEvento`), espelhando `realtime/reservas.ts`:
  `onSnapshot` em `doc(eventos/{id})`, normalização Timestamp→ISO no boundary, `onError` **sem**
  `signOut` (doc de sessão é `users/{uid}`, autoridade à parte). **O normalizador mapeia o `Evento`
  completo** (todos os `preco*`, `meatCapacity`/`veganCapacity`, `meatRemaining`/`veganRemaining` como
  `number`, `reservationsOpen`, `createdAt`/`updatedAt` ISO, `id` do `doc.id`) **mais os 3 pools**
  (`number|null`) — não só os pools. Razão: o caixa deriva `aPagar` dos campos de preço do `evento`
  (`computeAPagarReserva`); um objeto parcial vindo do listener quebraria o cálculo. Espelhar campo a
  campo o `normalizeReserva` de `realtime/reservas.ts`.
- Nova rota `/almoco/cozinha/+page.svelte` (mobile-first), espelhando a separação que `/almoco/caixa`
  tem da lista do Reservador. Seleciona o evento `date >= hoje` mais próximo (mesma regra do caixa),
  abre `subscribeEvento` + reusa `subscribeReservas`. Modo (véspera/dia) **derivado** de
  `tradicionalWalkinRemaining === null`.
- Lógica de agregação pura em `lib/cozinhaPreparo.ts` (testável com Vitest, sem emulator), espelhando
  `lib/caixaTable.ts`/`lib/apagar.ts`: totais da véspera (tipo × categoria, `Σ quantidade × peso`) e
  "não chegaram" por tipo. Peso reusa a mesma regra da capacidade (`infantil → 0.5`, demais `→ 1.0`,
  BR-ALM-EVT-009) — replicada no front como constante local (o back tem `categoriaWeight`; o front não
  importa Go).
- Caixa: adiciona `subscribeEvento` para receber as pools em tempo real (BR-ALM-CXA-001/002) +
  **display read-only mínimo** das vagas no modo dia. Edição de pool permanece exclusiva da cozinha.
  Decisão de escopo detalhada em §Arquivos a modificar.

## Contrato de API

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| PATCH | `/api/v1/almoco/eventos/{id}/pools` | `UpdatePoolsPayload` | `Evento` (200) | Bearer + `InjectCallerRoles` | `requireAlmoco` |

**`UpdatePoolsPayload`** — três `*int`, semântica de ponteiro (ausente = no-op):

```go
type UpdatePoolsPayload struct {
    TradicionalWalkinRemaining *int `json:"tradicionalWalkinRemaining"`
    SimplesWalkinRemaining     *int `json:"simplesWalkinRemaining"`
    VeganWalkinRemaining       *int `json:"veganWalkinRemaining"`
}
```

**Status codes:**

| Código | Quando |
|--------|--------|
| 200 | Sucesso — devolve o `Evento` atualizado (mesmo que o SPA receba via `onSnapshot`, mantém simetria com os outros handlers) |
| 400 | Corpo inválido; **ou** nenhum dos três campos informado (`"nenhuma vaga de walk-in informada"`); **ou** algum valor `< 0` (`"vaga de walk-in não pode ser negativa"`) |
| 403 | Sem `roles.almoco` (`"acesso negado"`) |
| 404 | Evento inexistente (`"evento não encontrado"`) |
| 500 | Erro interno (transação) |

**Notas de contrato:**
- `null` explícito no JSON (`"tradicionalWalkinRemaining": null`) decodifica para `*int` nil em Go →
  tratado como **ausente/no-op** (a cozinha nunca volta uma pool para `null` nesta mordida; só o ciclo
  de vida do doc nasce `null`). Não é preciso a distinção `json.RawMessage` (backend-go.md §7) porque
  "voltar para null" não é uma operação suportada — `*int` basta.
- "Abrir o dia": o cliente envia os três campos com valores `≥ 0` numa única chamada → o gate
  `tradicionalWalkinRemaining` sai de `null` e o modo transiciona para dia.
- Edição de uma pool isolada: envia só aquele campo; os outros dois ficam intactos (BR-ALM-EVT-017).
- Pool `= 0` é válida (indicador "FECHADO"); pool `< 0` é **rejeitada na escrita** (a cozinha não gera
  overbooking nesta mordida), mas o **display tolera** negativo vindo de dado legado/futuro.

## Modelo de dados Firestore

**Coleção alterada: `eventos/{id}`** — três campos novos, sem index secundário (não há query por
eles; são lidos com o doc).

| Campo | Tipo no doc | Default na criação | Significado |
|-------|-------------|--------------------|-------------|
| `tradicionalWalkinRemaining` | `int \| null` | `null` | Vagas walk-in do prato tradicional; `null` = modo véspera (gate canônico de modo) |
| `simplesWalkinRemaining` | `int \| null` | `null` | Vagas walk-in do prato simples |
| `veganWalkinRemaining` | `int \| null` | `null` | Vagas walk-in do prato vegano |

- No struct Go: `*int` (nil ↔ `null`). `snapToEvento` lê via novo helper `toIntPtr(v interface{}) *int`
  (nil se ausente/null; senão `*int`). `eventoData` grava os três (nil → Firestore Null).
- `CreateEvento` não precisa setar nada explícito: os campos do struct nascem nil → `eventoData` grava
  `null`. (Equivalente a "campos ausentes"; o gate de modo trata ambos como véspera.)
- `UpdateEvento` (edição de preços/data) preserva os pools: `ev` vem completo de `snapToEvento`, e o
  `tx.Set(eventoData(ev))` reescreve os mesmos valores. **Verificar no Coder** que nenhum caminho
  zera os pools ao editar preço.
- Sem mudança nas subcoleções `reservas`/`produtos`.

**`firestore.rules` — regra nova para o doc do evento:**

```
match /eventos/{eventoId} {
  allow read: if request.auth != null
    && get(/databases/$(database)/documents/users/$(request.auth.uid)).data.roles.almoco != null;
  allow write: if false;
}
```

- Mesmo predicado da regra de `eventos/{eventoId}/reservas/{reservaId}` (AD-030). Colocar **antes** do
  `match /{document=**}` deny-all.
- Regras não cascateiam: esta regra cobre **apenas o documento** `eventos/{eventoId}`. A subcoleção
  `reservas` mantém a sua regra; `produtos` segue no deny-all (correto — produtos-realtime fora de
  escopo).
- Deploy: `firestore.rules` exige runbook de deploy (firebase.md §5) — passo de config/deploy.

## Smoke end-to-end (Playwright)

**Aplica?** Sim — adiciona rota nova `/almoco/cozinha` em `src/routes/(app)/` sob o guard de
`roles.almoco`; superfície de browser nova que um usuário percorre.

**Escopo:** matriz de acesso por role da rota nova. O guard efetivo é o
`(app)/almoco/+layout.svelte` (redireciona quem não tem `roles.almoco`); o smoke confirma que a rota
herda esse guard, espelhando os testes já existentes para `/almoco` em `smoke.test.ts`.

- **Matriz de acesso por role** (rota `/almoco/cozinha`):

  | Rota | sem-role | almoco (`trabalhador`) | gestao (tem `almoco: admin`) |
  |------|----------|------------------------|------------------------------|
  | `/almoco/cozinha` | redireciona fora de `/almoco` | acessa | acessa |

- **Happy-path crítico:** **fora do smoke.** O fluxo fim-a-fim "cozinha abre o dia → caixa vê a pool
  sem reload" exige semear um evento no Firestore emulator e dirigir duas páginas em realtime — o
  `global-setup.ts` atual semeia usuários, **não** eventos. Cobrir isso pediria infra de seed de
  evento desproporcional a esta mordida; fica para verificação manual (`/verify`) + os testes de
  integração de backend (transação de pool) e os unit tests de `cozinhaPreparo.ts`. O smoke cobre
  guard + render básico ("Nenhum evento próximo encontrado" para `almoco` sem evento semeado, provando
  que a página monta sob o role correto).
- **Seed novo?** Não — reusa `almoco` (`roles.almoco = "trabalhador"`) e `gestao` (tem `almoco`) de
  `frontend/e2e/users.ts`. A cozinha é qualquer `roles.almoco`; nenhum role/doc novo necessário.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `backend/internal/almoco/pools_service.go` | `UpdatePools(ctx, actorUID, callerRoles, id, payload)` — valida (`requireAlmoco`, `≥0`, ao menos um campo), transação read-modify-write com `tx.Set` doc completo + audit (AD-002). `UpdatePoolsPayload` mora aqui (espelha o padrão de `split_service.go`, que mantém o tipo do payload junto do service da sua área; **não** existe `reserva_types.go` — os tipos de reserva moram em `types.go`) |
| `backend/internal/almoco/pools_service_test.go` | Service sem emulator: 403 sem role (client `nil`), 400 corpo vazio/negativo, validações pré-I/O |
| `backend/internal/almoco/pools_integration_test.go` | Integração com emulator: abrir o dia (3 pools de `null`→valor), editar 1 pool isolada, pool=0, 404, audit na mesma tx |
| `backend/internal/almoco/pools_handler_test.go` | Handler httptest: decode do payload, status codes, role injetado |
| `frontend/src/lib/realtime/evento.ts` | `subscribeEvento(eventoId, onData, onError)` — `onSnapshot` em `doc(eventos/{id})`, normalização Timestamp→ISO, pools `number\|null`, `onError` sem `signOut`. Espelha `realtime/reservas.ts` |
| `frontend/src/lib/cozinhaPreparo.ts` | Agregações puras: `totaisVespera(reservas)` (tipo × categoria + total por tipo, `Σ qtd × peso`) e `naoChegaramPorTipo(reservas)` (dine-in não-chegados, por tipo). Constante de peso local (`infantil → 0.5`) |
| `frontend/src/lib/cozinhaPreparo.test.ts` | Vitest das agregações: peso de infantil, takeout conta na véspera mas não em "não chegaram", reserva só-takeout, vazio = 0 |
| `frontend/src/routes/(app)/almoco/cozinha/+page.svelte` | Painel mobile-first de dois modos; `subscribeEvento` + `subscribeReservas`; "abrir o dia"; edição de pool por tipo; estados de erro/recarregar |
| `frontend/e2e/cozinha.test.ts` | Smoke: matriz de acesso por role de `/almoco/cozinha` (sem-role redireciona; almoco/gestao acessam) |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/almoco/types.go` | Adicionar 3 campos `*int` ao struct `Evento` (`tradicionalWalkinRemaining`, `simplesWalkinRemaining`, `veganWalkinRemaining`) com comentário do gate de modo |
| `backend/internal/almoco/service.go` | `snapToEvento`: ler os 3 pools via novo helper `toIntPtr`. `eventoData`: gravar os 3 (nil→null). Adicionar `toIntPtr`. **Não** alterar `CreateEvento`/`UpdateEvento` (preservam pools de graça) |
| `backend/internal/almoco/handler.go` | Adicionar rota `r.Patch("/eventos/{id}/pools", h.updatePools)` no grupo `InjectCallerRoles` + handler fino `updatePools` (decode → `svc.UpdatePools` → 200) |
| `frontend/src/lib/types.ts` | Adicionar 3 campos `number \| null` à interface `Evento` |
| `frontend/src/lib/api.ts` | Adicionar `UpdatePoolsPayload` + `api.updatePools(eventoId, payload)` (PATCH `/eventos/{id}/pools`) |
| `frontend/src/routes/(app)/almoco/+page.svelte` | Habilitar o card "Cozinha" do hub: `href: "/almoco/cozinha"`, remover `disabled` e "em breve" |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | Adicionar `subscribeEvento(proximo.id)` para receber pools em realtime (BR-ALM-CXA-001/002) + display **read-only mínimo** das vagas walk-in no modo dia. Ver decisão de escopo abaixo |
| `firestore.rules` | Adicionar `match /eventos/{eventoId}` com read para `roles.almoco`, write `false`, antes do deny-all |

**Decisão de escopo — caixa (Delta deixou em aberto):**
O Delta fixa como requisito firme só "o *dado* das pools chegar ao caixa em realtime" e deixa a
*exibição* na tabela do caixa para o Architect decidir. **Decisão: incluir o display read-only
mínimo**, não só o fio de dados. Razão: o valor de BR-ALM-CXA-001 ("eliminar a coordenação verbal") só
se materializa quando o caixa **vê** as vagas que a cozinha setou — o fio sozinho seria dado invisível.
Escopo mínimo e contido:
- Trocar a carga one-shot do `evento` por `subscribeEvento` (mantém `listEventos` no `onMount` só para
  escolher o evento mais próximo; o listener mantém `evento` fresco).
- No modo dia (`tradicionalWalkinRemaining !== null`), um indicador compacto **read-only** das vagas por
  tipo (ex.: chips no cabeçalho: "Walk-in — Tradicional 5 · Simples 2 · Vegana 0 (Fechado)").
- **Sem** edição de pool no caixa (exclusiva da cozinha) e **sem** decremento (registro de walk-in com
  decremento é mordida própria, fora de escopo). O caixa apenas lê.

## Dependências entre passos

Numeração segue `tasks.md` (1–19).

- **Passo 2 (struct `Evento` +3 pools)** antes do **Passo 3 (snap/data)** e do **Passo 4 (UpdatePools)**
  — ambos referenciam os campos do struct.
- **Passo 3 (`snapToEvento`/`eventoData`/`toIntPtr`)** antes do **Passo 4 (UpdatePools usa
  `eventoData`)** e do **Passo 5 (handler)**.
- **Passo 4 (`UpdatePools`)** antes do **Passo 5 (handler chama `svc.UpdatePools`)**.
- **Passos 2–5 (backend código)** antes dos **Passos 6–8 (backend tests)** — testam o que existe.
- **Passos 9–10 (types.ts + api.ts)** antes do **Passo 13 (cozinha)** e do **Passo 14 (caixa)** — a UI
  consome o tipo `Evento` com pools e o `api.updatePools`.
- **Passo 11 (realtime/evento.ts)** antes do **Passo 13 (cozinha)** e do **Passo 14 (caixa)** — ambas as
  páginas usam `subscribeEvento`.
- **Passo 12 (cozinhaPreparo.ts)** antes do **Passo 13 (cozinha)** e do **Passo 16 (teste de preparo)**.
- **Passo 13 (rota cozinha)** antes do **Passo 17 (smoke e2e)** — a rota precisa existir.
- **Passo 5 (rota /pools)** é pré-requisito lógico do front que escreve pool, mas como o front fala com a
  API por HTTP, o desenvolvimento do front pode começar em paralelo desde que a rota exista antes do
  teste de integração manual.
- **Passo 18 (deploy de rules)** depende do **Passo 1 (`firestore.rules`)** estar escrito.
- **Passo 19 (AD-031 em STATE.md)** é doc, sem dependência de código — pode ir por último.

## Paralelização

- **Backend e frontend** são independentes até o teste de integração end-to-end: o contrato de API
  (§Contrato) é o único acoplamento. Passos 2–8 (backend) e 9–17 (frontend) podem correr concorrentes.
- **Dentro do frontend**, arquivos distintos → paralelos: `types.ts` (9), `api.ts` (10),
  `realtime/evento.ts` (11), `cozinhaPreparo.ts` (12) não compartilham arquivo. O hub
  `almoco/+page.svelte` (15) é independente de tudo.
- **File locks — não paralelizar:**
  - Passos 2 e 3 mexem em arquivos diferentes (`types.go` vs `service.go`), mas 3 depende de 2 → sequencial por dependência, não por lock.
  - `service.go` (Passo 3) concentra `snapToEvento` + `eventoData` + `toIntPtr` numa única edição — um só passo, um só arquivo.
  - `caixa/+page.svelte` (14) é tocado por um único passo; não paralelizar com nada que reabra o mesmo arquivo.
  - `firestore.rules` (1) é um arquivo só, um passo.

## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar:

1. **Unidade de "não chegaram por tipo" — RESOLVIDO (aprovado pela dona do domínio, 2026-06-10).**
   O Analyst diz "contagem de não chegaram = reservas com pelo menos um item dine-in e
   `checkedInAt = null`", mas pede exibição "por tipo", e uma reserva pode ter itens de tipos
   diferentes. **Decisão aprovada:** "não chegaram por tipo" = `Σ (quantidade × peso(categoria))`
   sobre itens de **categoria dine-in** (adulto/infantil) dos tipos respectivos, restrito a reservas
   com `checkedInAt === null` que tenham ao menos um item dine-in (`hasDineIn`). Ou seja, **contagem
   de pratos** (consistente com a véspera e com a capacidade), não headcount de reservas. Itens
   takeout dessas reservas não entram; reserva só-takeout não conta (BR-ALM-CXA-004).

2. **Escopo do display de pool no caixa — RESOLVIDO (aprovado pela dona do domínio, 2026-06-10).**
   Display read-only mínimo incluído (não só o fio de dados). Mantido mínimo e read-only; o Critic
   deve apenas confirmar que a implementação não vaza para edição/decremento (mordidas futuras).

3. **`eventoData` reescreve pools no PATCH de evento.** Se o Coder esquecer de incluir os pools em
   `snapToEvento`, o `tx.Set(eventoData(ev))` do `UpdateEvento` os zeraria para `null` ao editar preço
   — regressão silenciosa que reabre o modo véspera. Mitigação: passo de service inclui ambos
   `snapToEvento` (ler) e `eventoData` (gravar) numa edição; teste de integração deve cobrir "editar
   preço preserva pools".

4. **`*int` vs `json.RawMessage`.** Escolhi `*int` porque "voltar pool para null" não é operação
   suportada (a cozinha só sai de null, nunca volta). Se uma mordida futura precisar "reabrir a
   véspera" (resetar para null via API), aí sim exigirá `json.RawMessage` (backend-go.md §7). Risco
   baixo e localizado; documentado para o futuro.

5. **Peso de categoria duplicado front/back.** `categoriaWeight` existe no Go; o front replica a
   constante (`infantil → 0.5`) em `cozinhaPreparo.ts`. Duplicação aceita (o front não importa Go, e o
   caixa já faz cálculo de `aPagar` no front via `lib/apagar.ts`). Se as duas divergirem, véspera mostra
   total diferente da capacidade. Mitigação: comentário cruzado + teste unit cobrindo infantil = 0.5.

6. **Listener do doc + listener de reservas na mesma página.** Dois `onSnapshot` independentes na
   cozinha (e mais um no caixa). Ambos com `onError` sem `signOut`. Cleanup no `onDestroy` precisa
   cancelar **os dois**. Risco de listener órfão se só um for desinscrito — checar no Coder.

7. **Render do smoke depende do estado "sem evento".** O smoke valida render via "Nenhum evento
   próximo encontrado". Se o `global-setup` futuramente semear um evento, a asserção quebra. Manter a
   asserção tolerante (verificar que a página montou sob o role, não o texto exato) ou documentar a
   dependência.

8. **Proposta de AD (registrar na implementação):** endpoint dedicado `PATCH /eventos/{id}/pools`
   separado do PATCH de evento — decisão de design que vale uma AD nova em `STATE.md` (**AD-031**, a
   próxima livre — STATE.md §topo). Separa metadados de evento da escrita de pool de alta frequência da
   cozinha; reforça AD-002 e AD-030. **Registro virou passo de doc no `tasks.md` (Passo 19).**

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente (estende `almoco`; endpoint dedicado)
- [x] Contrato de API definido antes de qualquer código (PATCH `/eventos/{id}/pools`)
- [x] Mudança de Firestore identificada (3 campos no doc `eventos/{id}` + regra de read; sem index)
- [x] Auth + checagem de role antes de I/O incluídas no plano (`requireAlmoco` no início de `UpdatePools`)
- [x] Mutação com audit usa transação (não duas escritas independentes) — AD-002
- [x] CORS não afetado (sem nova origem)
- [x] Plano de teste cobre service (sem emulator), handler (httptest), integração (emulator) e preparo (Vitest)
- [x] Smoke e2e decidido explicitamente (aplica + matriz de acesso; happy-path cross-page fora de escopo, justificado)
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Oportunidades de paralelização e file locks declarados
- [x] Frontend: guards reativos herdados do `(app)/almoco/+layout.svelte`; listeners com `onError` sem `signOut`; cleanup dos dois listeners no `onDestroy`; stores subscribe-only
- [x] pt-BR em mensagens de erro retornadas
