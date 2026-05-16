# Critic Review: Folha de Preparo de Takeout

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica.
> Round 2 = fresh-eyes adversarial por agente independente.

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco (agente independente, opus) achou **1 blocker** e
**2 warnings** que Round 1 perdeu. Todos aplicados. O agente confirmou independentemente os pontos
de maior risco do plano (listeners module-level, AD-030, seleção de evento, coexistência de route
groups via fallback SPA).

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| B1 | Smoke happy-path falharia: `global-setup.ts` semeia só usuários, nenhum `eventos`. Sem evento `date ≥ hoje`, a folha cai em "Nenhum evento próximo encontrado" e o cabeçalho (asserido no Passo 9) não renderiza. A frase "nenhum doc Firestore novo necessário" confundia "evento sem reservas takeout" com "sem evento próximo". | Architect.md §Smoke (seção Seed reescrita) + tasks.md Passo 9 — semear evento `date ≥ hoje` via REST (`Bearer owner`), padrão `caixa.test.ts` (`beforeAll` clear-all + seed, `afterAll` clear). |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| W-A | `reservas.ts:19` importa só `{ collection, onSnapshot }` — `fetchReservasOnce` precisa adicionar `getDocs` ao import. As privadas (`normalizeReserva`) são reusáveis (correto). | tasks.md Passo 2 — import de `getDocs` explicitado. |
| W-B | Hub usa `<Card onclick={goto}>` (`(app)/almoco/+page.svelte:28-31`); não há padrão de âncora `target="_blank"` para copiar. Abrir nova aba exige padrão novo (embrulhar Card em âncora ou `<a>` puro). | tasks.md Passo 7 — nota para confirmar wrap do m3-svelte `Card`. |

### Round 2 Notes reconhecidas
- N-A — seed role `almoco` é `{ almoco: "trabalhador" }` (`users.ts:31`), valor fora de CLAUDE.md; guards só testam truthiness, então funciona. Sem ação.
- N-B — `(print)/almoco/+layout` redireciona sem-role para `/`, que atravessa para `/espera` via `(app)`. Smoke `not.toHaveURL(/folha-takeout/)` cobre. Sem ação.

### Round 2 Riscos residuais (não verificáveis offline)
- Coexistência de route groups `(app)/almoco/*` + `(print)/almoco/folha-takeout` via `npm run build` — leaf paths únicos, SvelteKit aceita em teoria; gate já é a verificação final do tasks.md. Confirmar no Coder.
- m3-svelte `Card`/`Button` embrulhado por `<a target="_blank">` estilizar/renderizar corretamente (W-B) — sem precedente no código; confirmar na implementação do Passo 7.

### Suposições verificadas verdadeiras (Round 2)
- Listeners `auth.ts:19`/`userDoc.ts:31` são module-level singletons → grupo `(print)` herda subscription.
- AD-030 read rule de `eventos/{id}/reservas` para `roles.almoco != null` existe (`firestore.rules`); write negada.
- `todayTorontoISO()` (`format.ts:33`), `api.listEventos()` (`api.ts:213`, Bearer via `refreshToken`), e a seleção de evento byte-idêntica ao Caixa (`caixa/+page.svelte:178-183`).
- Root `+layout.svelte` sem chrome nem `ssr`/`prerender`; `adapter-static` `fallback:"index.html"` torna `/almoco/folha-takeout` alcançável sem config extra.
- Enums `categoria`/`type`, fixtures `sem-role`/`almoco`/`gestao` e `authedPage{role}` casam com a matriz.

### Veredito Round 2
Aprovado após correções. Plano sólido e bem-aterrado; B1 era a única falha material e está corrigida.

---

## Round 1 (autocrítica) — findings

Escopo Medium, feature frontend-only de leitura pura (sem write/audit/endpoint/Firestore schema).
A superfície de risco é toda em: guard de auth do route group novo, seleção do próximo evento,
e o vocabulário de célula CXA-010.

### 🔴 Blockers
Nenhum material. Feature não escreve, não adiciona endpoint, não muda `firestore.rules`/indexes,
não toca backend. As invariantes que mais sangram (audit no mesmo batch, vars de emulator,
actorUID do middleware) não se aplicam.

### 🟡 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| W1 | Passo 6/Architect §3 diziam "como o Caixa" sem nomear `todayTorontoISO()`. `new Date()` cru usa UTC → escolhe evento errado perto da meia-noite (gate dia/véspera depende da data Toronto, CXA-003). | Architect.md §Abordagem (3) + tasks.md Passo 6 — nomeiam o helper e o filtro/sort exatos. |
| W2 | "Folha vazia ainda imprime" (evento existe, zero reservas takeout → cabeçalho zerado + 5 linhas) é estado distinto de "sem evento próximo". Passo 6 agrupava os estados. | tasks.md Passo 6 — estados separados e explícitos. |
| W3 | Passo 3 não testava entrada vazia (`totaisMarmita([])`/`linhasFolha([])`) nem célula sem item do tipo. | tasks.md Passo 3 — casos adicionados. |

### 🟢 Notes
- N1 — `name.localeCompare(other, "pt-BR")` para ordenação (CXA-009) é consistente com o padrão; sem ação.
- N2 — page-break de listas longas é nice-to-have, fora do escopo mínimo (Architect risco #6). Aceito.

### Suposições verificadas verdadeiras (Round 1)
- `auth.ts` e `userDoc.ts` iniciam os listeners em **module-load** (singletons), não em `(app)/+layout.svelte`.
  Logo o grupo `(print)` herda a subscription só por importar `userDocStore`/`authStore` — o guard
  reimplementado funciona. (Ponto de maior risco do plano; resolvido.)
- Enums `categoria` (`adulto|infantil|pote|takeout-completo`) e `type` (`tradicional|simples|vegana`)
  em `lib/types.ts` batem com o Architect.
- Caixa seleciona próximo evento com `api.listEventos()` + `e.date >= todayTorontoISO()` + `localeCompare`.

### Veredito Round 1
Precisa revisão leve (3 warnings, todos aplicados). Plano sólido; segue para Round 2 fresh-eyes.
