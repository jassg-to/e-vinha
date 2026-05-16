# Architect: Folha de Preparo de Takeout

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

**Frontend-only, leitura pura.** Nenhuma escrita, nenhum endpoint, nenhuma entidade nova,
nenhuma mudança de `firestore.rules` — a folha lê a subcoleção `eventos/{id}/reservas` que já
tem regra de leitura para autenticado com `roles.almoco` (AD-030). É da mesma natureza de
`caixa-produtos-inline` (frontend-only).

Três peças:

1. **Página standalone em novo route group `(print)`.** O `(app)/+layout.svelte` renderiza a
   AppBar para todos os filhos; uma folha sem chrome não pode viver dentro de `(app)`. Crio um
   grupo irmão `(print)` com seu próprio `+layout.svelte` que faz **só** o guard de auth (sem
   AppBar, sem escape-hatch de perfil) e um `(print)/almoco/+layout.svelte` que espelha o guard
   de papel `roles.almoco` do `(app)/almoco/+layout.svelte`. A rota
   `(print)/almoco/folha-takeout/+page.svelte` resolve para `/almoco/folha-takeout` (route
   groups não aparecem na URL) — não colide com `(app)/almoco/*` porque o leaf path difere.
   Os botões Atualizar/Imprimir/Fechar são os únicos controles de tela; `@media print` os oculta.

2. **Lógica de derivação pura em `lib/folhaTakeout.ts`** (testável em Vitest sem emulator):
   filtro de takeout, totais de marmita por tipo (cabeçalho, CXA-008), vocabulário de célula
   (CXA-010, colchetes literais), e a lista ordenada alfabeticamente (CXA-009). A página é fina:
   carrega dados e renderiza o que o módulo deriva.

3. **Carga única reusando o data layer.** Adiciono `fetchReservasOnce(eventoId)` a
   `lib/realtime/reservas.ts` (usa `getDocs` + as mesmas funções de normalização privadas do
   módulo). Não é `onSnapshot` — a folha é instantâneo de início de dia (Analyst: carga única).
   O botão **Atualizar** re-chama `fetchReservasOnce`. O evento é o **próximo** (data ≥ hoje mais
   próxima), selecionado via `api.listEventos()` exatamente como o Caixa faz no `onMount`:
   `eventos.filter(e => e.date >= todayTorontoISO()).sort((a,b) => a.date.localeCompare(b.date))[0]`.
   **Reusar `todayTorontoISO()` de `$lib/format`** — `new Date()` cru usa UTC e pode escolher o
   evento errado perto da meia-noite (gate de modo dia/véspera depende da data Toronto, CXA-003).

**Pontos de entrada** (abrem nova aba): card no hub `(app)/almoco/+page.svelte` e botão no
cabeçalho do `(app)/almoco/caixa/+page.svelte`, ambos via `<a target="_blank" rel="noopener">`
(âncora a partir de clique do usuário não é bloqueada por popup blocker e é SSR-safe — sem
`goto` reativo).

Encaixa nos padrões: route group + guard reativo com `if (browser)` (AD-005/AD-006), reuso do
helper de normalização (AD-030), defesa em profundidade (guard de papel espelhando backend).

## Contrato de API

**Nenhum endpoint novo.** A folha não chama backend para os dados de reserva — lê o Firestore
via JS SDK (`getDocs` em `eventos/{id}/reservas`, regra de leitura já existente AD-030). Reusa
o endpoint **já existente** `GET /eventos` (via `api.listEventos()`) só para escolher o próximo
evento — sem mudança de contrato.

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| GET | `/eventos` (existente, sem mudança) | — | `Evento[]` | Bearer | `roles.almoco` |

Leitura direta do Firestore (não-API): `getDocs(eventos/{id}/reservas)` — autorizada pela rule
de AD-030 (`read` se autenticado com `roles.almoco != null`; `write` negada).

## Modelo de dados Firestore

**Sem mudança no schema.** Lê `eventos/{id}` (campo `date`) e a subcoleção
`eventos/{id}/reservas` (campos `name`, `items[]` com `type`/`categoria`/`quantidade`/`notes`)
— tudo já existente.

**Sem mudança em `firestore.rules`.** A regra de leitura de `eventos/{eventoId}/reservas` para
autenticado com `roles.almoco` já existe (AD-030). A folha não escreve nada → nenhuma regra de
write, nenhum audit, nenhum batch/transaction.

**Sem index secundário.** A ordenação alfabética por nome e o filtro de takeout são feitos no
cliente sobre o array carregado (CXA-009) — não há `query` com `orderBy`/`where` no Firestore.

## Smoke end-to-end (Playwright)

**Aplica?** Sim — adiciona rota nova em `/almoco/folha-takeout` com guard de papel próprio (novo
route group `(print)`) e novos pontos de entrada na navegação. Precisa cobrir que o guard do
grupo novo não vaza a folha para quem não tem `roles.almoco`.

- **Matriz de acesso por role** da rota `/almoco/folha-takeout`:

  | Rota | sem autenticação | sem-role | almoco | gestao (admin) |
  |------|------------------|----------|--------|----------------|
  | `/almoco/folha-takeout` | redireciona p/ `/login` | redireciona fora de `/almoco/folha-takeout` | acessa | acessa |

  (espelha a matriz de `smoke.test.ts`: `gestao` tem acesso amplo; `almoco` é o papel-alvo;
  `sem-role` cai em `/espera`/fora; sem auth cai em `/login`. O guard de papel vem do
  `(print)/almoco/+layout.svelte`, idêntico ao de `(app)/almoco/+layout.svelte`.)

- **Happy-path crítico:** logado como `almoco`, abrir `/almoco/folha-takeout` → a folha
  renderiza o cabeçalho (rótulos `Tradicional` / `Simples` / `Vegana`) e o botão **Imprimir**,
  **sem AppBar** (afirmar ausência do nav do app). Não semear reservas específicas — a folha
  funciona com o evento vazio (cabeçalho zerado + 5 linhas em branco). Asserção leve: título/botão
  presentes e não-redirecionado.

- **Seed necessário (R2/B1):** o happy-path **exige um evento com `date ≥ hoje`** semeado —
  sem ele, `api.listEventos()` volta vazio e a folha cai em "Nenhum evento próximo encontrado"
  (sem cabeçalho), e a asserção de cabeçalho falha. Seguir o padrão canônico de
  `frontend/e2e/caixa.test.ts`: `beforeAll` limpa **todos** os eventos do emulador (determinismo
  do "próximo evento") + semeia um evento via REST (`Bearer owner`, PATCH com `updateMask`);
  `afterAll` limpa só o semeado. **Não** semear reservas — o cabeçalho zerado + 5 linhas já
  validam a folha vazia. Os roles `sem-role`, `almoco`, `gestao` já existem em
  `frontend/e2e/users.ts` / `global-setup.ts`; só o doc `eventos/{seed}` é novo (efêmero, REST).

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/src/lib/folhaTakeout.ts` | Lógica pura: `isTakeoutItem`, `hasTakeout`, `totaisMarmita`, `celulaTakeout`, `linhasFolha`. Sem dependência de Firestore/Svelte — testável isolado. |
| `frontend/src/lib/folhaTakeout.test.ts` | Vitest (sem emulator): vocabulário de célula (CXA-010, colchetes literais), totais de marmita (CXA-008, pote conta), filtro presencial-only (CXA-007), ordenação alfabética (CXA-009). |
| `frontend/src/routes/(print)/+layout.svelte` | Guard de auth standalone (sem AppBar): loading → "Carregando…"; sem user → `/login?redirect`; gate de render até `userDoc !== null`. |
| `frontend/src/routes/(print)/almoco/+layout.svelte` | Guard de papel `roles.almoco`, espelhando `(app)/almoco/+layout.svelte`. |
| `frontend/src/routes/(print)/almoco/folha-takeout/+page.svelte` | A folha: seleciona próximo evento, `fetchReservasOnce`, cabeçalho de totais, tabela ordenada, 5 linhas em branco, 3 botões (Atualizar/Imprimir/Fechar), `@media print`. |
| `frontend/e2e/folha-takeout.test.ts` | Smoke: matriz de acesso por role + happy-path (folha renderiza sem AppBar para `almoco`). |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `frontend/src/lib/realtime/reservas.ts` | Adicionar `fetchReservasOnce(eventoId): Promise<RawReserva[]>` usando `getDocs`, reusando as funções de normalização privadas do módulo. Não altera `subscribeReservas`. |
| `frontend/src/routes/(app)/almoco/+page.svelte` | Adicionar card "Folha de takeout" que abre `/almoco/folha-takeout` em **nova aba** (âncora `target="_blank"`, não `goto`). |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | Adicionar botão "Folha de takeout" no cabeçalho, abrindo `/almoco/folha-takeout` em **nova aba** (âncora `target="_blank"`). |

**Contrato da derivação (`folhaTakeout.ts`):**

- `isTakeoutItem(item)` → `categoria === "pote" || categoria === "takeout-completo"`.
- `hasTakeout(reserva)` → `reserva.items.some(isTakeoutItem)`.
- `totaisMarmita(reservas)` → `{ tradicional, simples, vegana }`, cada um `Σ quantidade` dos
  itens takeout daquele `type` (pote **e** takeout-completo contam — CXA-008). Inteiros (infantil,
  único peso fracionário, é dine-in e nunca takeout).
- `celulaTakeout(reserva, type)` → string CXA-010: por `(type, categoria)` único (RSV-004) há no
  máximo um `takeout-completo` e um `pote`. Para o `takeout-completo` de qtd N: `notes` em branco
  → `"N completa"`; `notes` preenchida → `` `N [${notes}]` `` (**colchetes literais**). Para o
  `pote` de qtd M: `"M só pote"`. Entradas unidas por `" + "`, **takeout-completo antes de pote**.
  Sem item takeout do tipo → `""`.
- `linhasFolha(reservas)` → reservas com `hasTakeout`, ordenadas por
  `name.localeCompare(other, "pt-BR")`, mapeadas para `{ id, name, tradicional, simples, vegana }`
  (cada coluna via `celulaTakeout`).

## Dependências entre passos

- Passo 3 (test de `folhaTakeout`) depende do Passo 1 (`folhaTakeout.ts` existir).
- Passo 6 (página) depende do Passo 1 (importa a derivação) e do Passo 2 (`fetchReservasOnce`).
- Passos 4 e 5 (layouts do grupo `(print)`) devem existir para a rota do Passo 6 ser acessível
  com guard; tecnicamente a página renderiza sem eles, mas o grupo só fica correto com os três.
- Passos 7 e 8 (entradas no hub e no caixa) dependem da rota do Passo 6 existir (o link aponta
  para `/almoco/folha-takeout`).
- Passo 9 (smoke e2e) depende de toda a cadeia frontend (Passos 4–8) estar no lugar.

## Paralelização

- **Passo 1** (`folhaTakeout.ts`) e **Passo 2** (`fetchReservasOnce` em `reservas.ts`) são
  arquivos independentes → podem ser concorrentes.
- **Passos 4 e 5** (dois layouts distintos em `(print)/`) são arquivos distintos → concorrentes.
- **Passos 7 e 8** (hub `+page.svelte` e caixa `+page.svelte`) são arquivos distintos →
  concorrentes entre si, mas ambos **após** o Passo 6 (rota destino).
- **File locks:** cada passo toca um arquivo único; nenhum par de passos paralelos escreve no
  mesmo arquivo. `reservas.ts` (Passo 2) é o único toque nesse arquivo.

## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar:

1. **Coexistência de route groups `(app)/almoco/*` e `(print)/almoco/folha-takeout`.** Dois
   diretórios `almoco` em grupos distintos resolvem para `/almoco/...` com leaf paths únicos —
   SvelteKit permite, mas o Coder deve confirmar com `npm run build` (sem erro de rota
   ambígua/duplicada) antes de declarar done.
2. **Duplicação do guard de auth.** O `(print)/+layout.svelte` reimplementa o gate de auth do
   `(app)/+layout.svelte` (versão enxuta: sem espera-redirect, sem escape-hatch, sem AppBar).
   Risco de divergência futura. Mitigação: manter o gate mínimo e gatear o render até
   `userDoc !== null` para não vazar a folha antes do perfil resolver. Critic: confirmar que não
   há janela em que a folha aparece sem auth.
3. **Carga única vs realtime.** Decisão deliberada (Analyst): a folha é instantâneo de início de
   dia; `fetchReservasOnce` (não `onSnapshot`). Botão Atualizar é o refresh manual. Critic:
   validar que isso não conflita com a "postura de realtime" da operação do dia (a folha **não**
   é tela do dia — é artefato de preparo; ver ROADMAP §Dois contextos).
4. **Colchetes literais na nota (`N [nota]`).** Diverge do exemplo `1 sem arroz` no BR-ALM-CXA-010
   (que ali é ilustrativo). Decisão explícita do user. Critic/Coder **não** devem "corrigir" para
   remover colchetes.
5. **Nova aba e popup blocker.** Âncora `target="_blank"` a partir de clique direto não é
   bloqueada; usar `rel="noopener"`. Evitar `window.open` programático fora do handler de clique.
6. **Print CSS / quebra de página.** Garantir que `@media print` oculte só os 3 botões e que as 5
   linhas em branco e o cabeçalho saiam no papel. Paginação de listas longas (page-break) é
   nice-to-have, fora do escopo mínimo — não bloquear por isso.
7. **`roles.almoco` como gate.** Caixa é persona, não papel; o acesso à folha herda o mesmo gate
   do módulo Almoço (`roles.almoco`), consistente com Caixa/Cozinha. Sem subdivisão de papel.

## Checklist do Architect

- [x] Abordagem encaixa no padrão existente (route group + guards reativos + reuso de normalização)
- [x] Contrato de API definido — nenhum endpoint novo; reusa `GET /eventos`; leitura direta autorizada por AD-030
- [x] Mudança de Firestore identificada — explicitamente **nenhuma** (schema, rules, index)
- [x] Auth + checagem de papel antes de render: `(print)/+layout.svelte` (auth) + `(print)/almoco/+layout.svelte` (papel)
- [x] Mutação com audit — **N/A**, feature é leitura pura (sem write, sem batch/transaction)
- [x] CORS — sem mudança de origin
- [x] Plano de teste: unit Vitest do `folhaTakeout.ts` (sem emulator) + smoke e2e (matriz de acesso + happy-path)
- [x] Smoke e2e decidido: **aplica**, escopo (matriz + happy-path sem AppBar) fixado
- [x] Nenhum passo modifica vários arquivos não relacionados — cada passo é um arquivo
- [x] Paralelização e file locks declarados
- [x] Frontend: guards reativos com `if (browser)`, render gateado até `userDoc`, âncora SSR-safe (sem `goto` reativo nas entradas), stores subscribe-only
- [x] pt-BR em toda string de UI (sem mensagens de erro de API — leitura client-side)
