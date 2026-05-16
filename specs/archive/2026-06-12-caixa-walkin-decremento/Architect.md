# Architect: Caixa — ajuste automático das vagas de walk-in

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Brownfield puro, **sem endpoint nem listener novo**. O ajuste das pools pega carona nas três
transações de reserva que já mexem em `meatRemaining`/`veganRemaining` + audit
(`CreateReserva`/`UpdateReserva`/`DeleteReserva` em `reserva_service.go`). Três frentes:

**1. Migração `*int` → `*float64` nas três pools.** A decisão "infantil = 0.5" (Analyst) força as pools
a comportar fracionário. Os campos `TradicionalWalkinRemaining`/`SimplesWalkinRemaining`/
`VeganWalkinRemaining` no struct `Evento` passam de `*int` para `*float64`, espelhando `MeatRemaining`
(que já é `float64` pelo mesmo motivo). `snapToEvento` lê via novo helper `toFloat64Ptr` (análogo ao
`toIntPtr`, que vira código morto e sai); `eventoData` grava o ponteiro direto (nil → null, `*float64`
→ `double`) — já funciona, sem mudança. **Sem dados em prod (almoço não foi a prod) → zero migração de
dados.** O `UpdatePoolsPayload` da cozinha **também** migra para `*float64`: o stepper da cozinha faz
`atual + delta` e, com pool fracionária (ex.: 4.5), enviaria `3.5` — que num `*int` quebraria o decode
JSON (`cannot unmarshal 3.5 into int`). Validação `< 0` e semântica de ponteiro (ausente = no-op)
permanecem.

**2. Ajuste de pool dentro das transações de reserva.** Dois helpers puros novos em
`reserva_service.go`, ao lado de `capacityDelta`:
- `dineInWeightByType(items) (trad, simp, veg float64)` — `Σ quantidade × peso(categoria)` só sobre
  itens **dine-in** (`isDineIn`, já existe), agrupado por **tipo** (não por meat/vegan — a pool é por
  tipo de prato). `infantil → 0.5` via `categoriaWeight` (já existe).
- `walkinPoolUpdates(ev, oldItems, newItems) []firestore.Update` — para cada tipo cujo pool é **não-nil**
  (modo dia), emite `{Path: "<tipo>WalkinRemaining", Value: *ev.pool - (novoPeso - velhoPeso)}`. Pool
  nil (véspera) → tipo omitido → no-op. Fórmula unificada: criação passa `oldItems=nil`; cancelamento
  passa `newItems=nil`; edição passa os dois → consumo = `Σqtd×peso(novo) − Σqtd×peso(velho)`.

O gate de modo é **implícito e por tipo**: testar `ev.pool[tipo] != nil` antes de dereferenciar cobre
ao mesmo tempo (a) o gate canônico de modo dia (BR-ALM-CXA-003 — em véspera os três são nil) e (b)
robustez contra nil-deref se um tipo estiver nil isolado. Em modo dia os três são não-nil por
construção ("abrir o dia" seta os três juntos — `cozinha-walkin`), então na prática todos ajustam.

A chamada entra nos três services append-ando o resultado de `walkinPoolUpdates` ao slice
`[]firestore.Update` que já é passado a `tx.Update(eventoRef, ...)` junto de `meatRemaining`/
`veganRemaining`. **Mesma transação, mesmo audit** (AD-002) — nada de escrita separada. A pool **nunca
bloqueia** (sem gate de "vaga insuficiente"); o gate de capacidade (`meatRemaining < 0` salvo `force`,
RSV-007/008) fica intacto e independente. Se a capacidade barra, a transação inteira falha e a pool
também não se move — correto.

`SplitReserva` **não** é tocado: já é conservativo (não mexe em `meatRemaining`), logo conserva a pool
de graça. Um teste de integração trava essa invariante.

**3. Frontend mínimo.** O fio realtime (`subscribeEvento`/`onSnapshot` no doc do evento) já existe desde
`cozinha-walkin` e propaga a pool atualizada ao caixa e à cozinha sem reload — **sem mudança de dado**.
A interface `Evento` no SPA já tipa as pools como `number | null` (JS não distingue int/float) — **sem
mudança de tipo**. Único toque: os chips de pool no cabeçalho do caixa ganham sinal visual de
overbooking (`< 0`) e fechado (`=== 0`), espelhando o que a cozinha já faz — materializa o "avisar"
informativo do Analyst (BR-ALM-EVT-019). A cozinha já trata `< 0` (overbooking) e `=== 0` (FECHADO) e
renderiza fracionário sem mudança.

Único toque adicional na cozinha: o **stepper de +/−** (`atualizarPool` em `cozinha/+page.svelte:143`).
Hoje faz `atual + delta` e corta no cliente quando `< 0`, sob a premissa (comentário linha 147) de que
"a escrita da cozinha nunca produz negativo". Essa premissa morre com esta mordida — o caixa pode deixar
a pool fracionária ou negativa. Nova lógica: `alvo = delta > 0 ? Math.floor(atual) + 1 : Math.ceil(atual) - 1`,
depois `novo = Math.max(0, alvo)` (piso em zero), e `if (novo === atual) return` (no-op em 0+`−`). O snap
devolve um inteiro limpo num clique mesmo partindo de 4.5 ou de negativo. O backend não muda: `UpdatePools`
segue rejeitando `< 0` nessa rota; a cozinha sempre envia inteiro ≥ 0. **Isto resolve o R1-W1** (antes
risco residual): a pool negativa do caixa deixa de travar o stepper.

**4. Docs.** BR-ALM-EVT-018/019 reescritas (Delta.md); AD-032 em STATE.md registra a decisão
(mudanças de prato dine-in no caixa em modo dia ajustam as pools na mesma tx + migração para float64).

## Contrato de API

**Sem rota nova.** As rotas afetadas já existem; o comportamento muda **dentro** delas (a transação
passa a ajustar as pools em modo dia). Nenhuma mudança de assinatura HTTP, request ou response — o
`Evento`/`Reserva` retornados já carregam os campos.

| Método | Rota | Mudança |
|--------|------|---------|
| POST | `/api/v1/almoco/eventos/{id}/reservas` (`CreateReserva`) | Em modo dia, decrementa as pools dos tipos dine-in criados, na mesma tx |
| PATCH | `/api/v1/almoco/eventos/{id}/reservas/{rid}` (`UpdateReserva`) | Em modo dia, ajusta as pools pelo delta de peso dine-in por tipo, na mesma tx |
| DELETE | `/api/v1/almoco/eventos/{id}/reservas/{rid}` (`DeleteReserva`) | Em modo dia, restaura as pools dos tipos dine-in cancelados, na mesma tx |
| PATCH | `/api/v1/almoco/eventos/{id}/pools` (`UpdatePools`) | Payload migra de `*int` para `*float64` (cozinha pode ajustar pool fracionária via stepper) |

- Auth/papel inalterados: `Bearer + InjectCallerRoles`, `requireAlmoco` (BR-ACL-005) — já validado no
  início de cada service.
- Status codes inalterados. A pool nunca introduz um novo código de erro (nunca bloqueia, BR-ALM-EVT-019).
- `UpdatePoolsPayload` (migrado):

```go
type UpdatePoolsPayload struct {
    TradicionalWalkinRemaining *float64 `json:"tradicionalWalkinRemaining"`
    SimplesWalkinRemaining     *float64 `json:"simplesWalkinRemaining"`
    VeganWalkinRemaining       *float64 `json:"veganWalkinRemaining"`
}
```

## Modelo de dados Firestore

**Coleção alterada: `eventos/{id}`** — mudança de **tipo** dos três campos de pool, sem campo novo,
sem index, sem mudança de rules.

| Campo | Tipo antes | Tipo depois | Default criação | Significado |
|-------|-----------|-------------|-----------------|-------------|
| `tradicionalWalkinRemaining` | `int \| null` | `double \| null` | `null` | Vagas walk-in tradicional; `null` = véspera (gate de modo) |
| `simplesWalkinRemaining` | `int \| null` | `double \| null` | `null` | Vagas walk-in simples |
| `veganWalkinRemaining` | `int \| null` | `double \| null` | `null` | Vagas walk-in vegana |

- No struct Go: `*float64`. Leitura via novo `toFloat64Ptr(v interface{}) *float64` (nil se ausente/null).
  Trata **só `float64`** — todos os caminhos de escrita (`eventoData`, `UpdatePools`, as três transações
  de reserva) gravam `double`, e os dados antigos são descartados (ver abaixo), então **não há branch de
  `int64`** a carregar. `eventoData` grava os três ponteiros direto — código atual já faz, sem mudança.
- `toIntPtr` perde seus únicos três usos (linhas 103–105 de `service.go`) → **remover** (código morto).
- Valores podem ser **fracionários** (infantil 0.5) e **negativos** (overbooking, BR-ALM-EVT-019). `double`
  do Firestore comporta ambos.
- **Sem migração de dados — descarte total.** Decisão do user (2026-06-12): os eventos existentes
  (dev/test; almoço não foi a prod) são **descartados**, não migrados in-place. Como ninguém lê o tipo
  antigo, `toFloat64Ptr` não precisa tolerar `int64`. O descarte é um **passo do coder** (Passo 14):
  apagar a coleção `eventos` recursivamente no `test` (alias `test` → `test-evinha`) via
  `firebase firestore:delete`; o emulador local é efêmero (limpa ao reiniciar). **Nunca rodar contra
  `prod`/`evinha-6fc89`** — almoço nunca foi a prod, não há o que limpar lá. Sem esse descarte, um doc
  com pool `int64` legado leria como `nil` → modo véspera silencioso.
- Subcoleções `reservas`/`produtos` inalteradas. Sem mudança em `firestore.rules` (o doc do evento já
  tem read para `roles.almoco` desde `cozinha-walkin`/AD-030; write segue só via Admin SDK).
- Sem index secundário (pools não são consultadas por query; vêm com o doc).

## Smoke end-to-end (Playwright)

**Aplica?** **Não** — não adiciona rota nova, guard, nem fluxo de navegação. A única mudança de SPA é um
sinal visual passivo (classe CSS de overbooking/fechado) em chips já existentes no caixa, sobre dado já
propagado em realtime. Sem superfície de browser nova que um usuário percorre.

Sem smoke e2e — não toca fluxo de browser. A cobertura do comportamento (decremento/incremento de pool
em modo dia) vive nos **testes de integração de backend** (emulador) + nos **unit tests** do helper
puro; a propagação realtime ao caixa fica para verificação manual (`/verify`), como já decidido em
`cozinha-walkin` (seed de evento em e2e foi considerado desproporcional lá e segue valendo).

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `backend/internal/almoco/walkin_pool_test.go` | Unit test (sem emulador) dos helpers puros `dineInWeightByType` (dine-in only, por tipo, infantil 0.5, takeout excluído, vazio = 0) e da fórmula de `walkinPoolUpdates` (delta, pool nil omitida, negativo permitido) |
| `backend/internal/almoco/reserva_walkin_integration_test.go` | Integração (emulador): decremento na criação em modo dia; no-op na véspera; delta no add/remove de item; troca de tipo move duas pools; restauração no cancelamento; takeout-only não mexe; negativo persiste; pool + audit na mesma tx; split conserva pool |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/almoco/types.go` | `Evento`: 3 pools `*int` → `*float64` (atualizar comentário: agora fracionário + pode ir negativo via caixa) |
| `backend/internal/almoco/service.go` | Adicionar `toFloat64Ptr` (só `float64`+nil — sem `int64`, dados antigos descartados); `snapToEvento` lê os 3 pools via ele; **remover** `toIntPtr` (código morto). `UpdatePools`/payload já migrado em `pools_service.go` |
| `backend/internal/almoco/pools_service.go` | `UpdatePoolsPayload` 3 campos `*int` → `*float64`; validação `< 0` permanece (compara `*float64`); atribuição direta a `ev.*` (agora ambos `*float64`) |
| `backend/internal/almoco/reserva_service.go` | Adicionar helpers `dineInWeightByType` e `walkinPoolUpdates`; em `CreateReserva` (oldItems=nil), `UpdateReserva` (old.Items, newItems) e `DeleteReserva` (newItems=nil), append-ar `walkinPoolUpdates(ev, ...)` ao slice `[]firestore.Update` do `tx.Update(eventoRef, ...)` |
| `backend/internal/almoco/service_test.go` | Adicionar helper `floatPtr(n float64) *float64` (o `intPtr` permanece — preços seguem `*int`) |
| `backend/internal/almoco/pools_service_test.go` | Migrar payloads de `intPtr` → `floatPtr`; asserções de pool comparam `float64` |
| `backend/internal/almoco/pools_integration_test.go` | Migrar `intPtr` → `floatPtr` nos `UpdatePoolsPayload`; asserções `*X != 30` → `!= 30` em `float64` |
| `backend/internal/almoco/pools_handler_test.go` | Migrar payload/asserções para `float64` no que tocar `UpdatePoolsPayload` |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | Chips de pool no cabeçalho: classes **novas** `.pool-chip--over` (`< 0`) e `.pool-chip--fechado` (`=== 0`) + `class:` inline por campo (CSS escopado não reusa as da cozinha). Sem mudança de dado/listener |
| `frontend/src/routes/(app)/almoco/cozinha/+page.svelte` | `atualizarPool` (linha ~143): substituir `atual + delta` (cortado em `< 0`) por snap ao próximo inteiro na direção do clique com piso em zero — `alvo = delta > 0 ? Math.floor(atual)+1 : Math.ceil(atual)-1`, `novo = Math.max(0, alvo)`, `if (novo === atual) return`. Atualizar o comentário das linhas 147-148 (premissa "cozinha nunca produz negativo" não vale mais). Sem mudança de listener/endpoint |
| `docs/business-rules/almoco-fraterno/eventos.md` | Reescrever BR-ALM-EVT-018 e BR-ALM-EVT-019 (Delta.md); nota de cross-ref em RSV-024/025 (add/remove item) e RSV-017 (cancelamento) apontando para o ajuste de pool em modo dia |
| `specs/STATE.md` | Registrar **AD-032** (mudanças de prato dine-in no caixa em modo dia ajustam pools na mesma tx; migração `*int`→`*float64` por causa do peso 0.5 do infantil) e atualizar "Próxima entrada disponível" |

## Dependências entre passos

Numeração segue `tasks.md`.

- **Passo 1 (`Evento` pools → `*float64`)** é a raiz: quebra a compilação do pacote até que o tipo do
  payload (Passo 3) e os testes de pool (Passos 6–8) sejam migrados juntos. Tratar 1+2+3 + a migração
  de testes como um **cluster de compilação** — rodar `go build ./...` só ao final do cluster.
- **Passo 2 (`toFloat64Ptr` + `snapToEvento` + remover `toIntPtr`)** depende do Passo 1 (lê para o tipo
  novo).
- **Passo 3 (`UpdatePoolsPayload` → `*float64`)** depende do Passo 1 (atribui a `ev.*` que é `*float64`).
- **Passo 4 (helpers `dineInWeightByType`/`walkinPoolUpdates` + fio nas 3 transações)** depende do Passo 1
  (dereferencia `ev.pool` como `*float64`).
- **Passo 5 (`floatPtr` em `service_test.go`)** antes dos Passos 6–8 (testes de pool usam o helper).
- **Passos 6–8 (migrar `pools_*_test.go`)** acompanham o cluster do Passo 1 — sem eles o pacote de teste
  não compila.
- **Passos 9–10 (unit + integração novos)** dependem dos helpers do Passo 4 existirem.
- **Passo 11 (chips do caixa)** independe de tudo no backend (consome `Evento` que já tipa `number|null`).
- **Passos 12–13 (docs BR + AD-032)** sem dependência de código.

## Paralelização

- **Backend, frontend e docs** são independentes: Passo 11 (caixa) e Passos 12–13 (docs) podem correr em
  paralelo com o cluster de backend, pois não compartilham arquivo.
- **Dentro do backend**, o cluster de compilação (Passos 1–4 + migração de testes 5–8) é fortemente
  acoplado por tipo — tratar como sequência, não paralelizar entre si. Passos 9–10 (testes novos) podem
  ser escritos em paralelo um do outro (arquivos distintos) depois que o Passo 4 existe.
- **File locks:**
  - `service.go` (Passo 2) é tocado por um único passo.
  - `reserva_service.go` (Passo 4) concentra os dois helpers + os três pontos de fio numa edição — um só
    passo, um só arquivo; não reabrir em paralelo.
  - `service_test.go` (Passo 5) só ganha o `floatPtr` — não paralelizar com nada que reabra o arquivo.
  - Cada `pools_*_test.go` (6/7/8) é um arquivo só, um passo.

## Paralelização
_(pendente)_

## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar:

1. **`UpdatePoolsPayload` migrado p/ `*float64` — interação com o stepper da cozinha.** Motivo de mudar
   o payload (não só o storage): o stepper faz `atual + delta` e, sobre pool fracionária, enviaria `3.5`,
   que num `*int` quebra o decode (`cannot unmarshal 3.5 into int`). Com `*float64` round-trip é limpo.
   Confirmar que nada no front assume inteiro (o guard `atual + delta < 0` e o display `{campo}` toleram
   float). Risco baixo.

   **R1-W1 — RESOLVIDO (decisão do user 2026-06-12).** Round 1 flagou que o caixa, ao empurrar pools a
   negativo, travaria o guard `if (atual + delta < 0) return;` do stepper da cozinha. A decisão da dona
   do domínio fecha isso: o stepper passa a saltar pro próximo inteiro na direção do clique com piso em
   zero (ver Abordagem ponto 3), então uma pool negativa/fracionária vinda do caixa é normalizada a um
   inteiro limpo num clique. Não é mais risco residual — virou requisito implementado (Passo 11b).

2. **Gate de modo por-tipo vs gate canônico.** A implementação usa `ev.pool[tipo] != nil` por tipo
   (omite o tipo nil). É equivalente ao gate canônico `tradicionalWalkinRemaining != null` (BR-ALM-CXA-003)
   **porque** "abrir o dia" seta os três juntos. Se uma mordida futura permitir setar pools por tipo
   isolado a partir de `null`, o comportamento "só o tipo setado ajusta" é o desejado — mas vale o Critic
   confirmar que isso não cria um estado de modo ambíguo. Escolha defensiva: evita nil-deref.

3. **Pool nunca bloqueia, mas a tx pode falhar pela capacidade.** Se `meatRemaining < 0` sem `force`, a
   transação inteira aborta e a pool não se move — correto, mas significa que o ajuste de pool é
   "all-or-nothing" junto da capacidade. Confirmar que não há expectativa de "decrementa a pool mesmo
   quando a capacidade barra". (Não há — barrar = nada acontece.)

4. **Conservação no split.** `SplitReserva` não toca a pool por não tocar `meatRemaining`. O teste de
   integração trava isso, mas o Critic deve confirmar que nenhum caminho de split chama os novos helpers.

5. **Precisão float.** Somas de 0.5 são exatas em `float64` para as magnitudes reais (dezenas/centenas).
   Sem risco de drift. Mencionado por completude.

6. **Edição que troca o tipo de um item.** `dineInWeightByType` por tipo + delta `novo − velho` move duas
   pools (uma sobe, outra desce) naturalmente. Edge coberto por teste; Critic confirma o sinal.

7. **Audit não menciona a pool.** O ajuste de pool entra no `tx.Update(eventoRef, ...)` coberto pelo audit
   existente ("reserva criada/editada/cancelada"). Decisão: **não** criar audit separado nem detalhar a
   pool na mensagem — a mudança de pool é consequência determinística da mudança de itens já auditada.
   Critic pode questionar se a rastreabilidade exige mais; avaliação atual diz que não.

8. **Migração de testes acoplada à mudança de tipo.** Mudar `Evento.*WalkinRemaining` para `*float64`
   quebra a compilação dos `pools_*_test.go` (usam `intPtr`) até migrarem. O cluster de compilação
   (Passos 1–8) deve ser concluído antes de qualquer `go test`. Risco de checkpoint intermediário
   vermelho — esperado; rodar `go build`/`go vet` só ao fim do cluster.

## Checklist do Architect

- [x] Abordagem encaixa no padrão existente (estende transações de reserva; helpers ao lado de `capacityDelta`; sem endpoint novo)
- [x] Contrato de API definido — sem rota nova; só o payload de `UpdatePools` migra para `*float64`
- [x] Mudança de Firestore identificada (tipo dos 3 pools `int`→`double`; sem campo/index/rule novos)
- [x] Auth + checagem de papel antes de I/O — inalterados (`requireAlmoco` no topo de cada service)
- [x] Mutação com audit usa transação — o ajuste de pool entra no `tx.Update` existente, mesmo commit do audit (AD-002)
- [x] CORS não afetado (sem nova origem)
- [x] Plano de teste cobre helper puro (sem emulador), integração (emulador) e migração dos testes de pool existentes
- [x] Smoke e2e decidido explicitamente — **não aplica** (sem rota/guard/navegação nova), justificado
- [x] Nenhum passo modifica vários arquivos não relacionados (cluster de compilação declarado e justificado)
- [x] Paralelização e file locks declarados
- [x] Frontend: só sinal visual passivo nos chips do caixa; sem listener novo, guards/logout/stores intocados
- [x] pt-BR em mensagens — nenhuma mensagem de erro nova (pool não bloqueia)
