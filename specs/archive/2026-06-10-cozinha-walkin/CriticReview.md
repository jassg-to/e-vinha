# Critic Review: Cozinha — visão de preparo, pools de walk-in e realtime

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica (mesma janela do autor do spec).
> Round 2 = fresh-eyes adversarial por agente independente (janela limpa, verificou o codebase).
> Veredito: **Aprovado.** Nenhum blocker de arquitetura; correções pontuais aplicadas direto.

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco verificou o codebase real e achou **1 inconsistência
material entre arquivos do spec + 4 verification/tightening warnings + 2 notes** que Round 1 perdeu.
Todas as materiais aplicadas.

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| B1 | **§Dependências e §Paralelização do Architect usavam numeração de passo desatualizada** — referenciavam "Passo 8–9 (types.ts+api.ts)", "Passo 10 (realtime)", "Passo 11 (cozinha)" etc., mas `tasks.md` finalizado numera types.ts=9, api.ts=10, realtime=11, cozinha=13. Cross-file inconsistency que confundiria o Coder ao seguir as dependências. | `Architect.md` §Dependências + §Paralelização reescritas para a numeração real 1–19 de `tasks.md` |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| W1 | **Referência a arquivo peer inexistente:** `Architect.md` dizia `UpdatePoolsPayload` "espelha `reserva_types.go`" — esse arquivo não existe; os tipos de reserva moram em `types.go`. O padrão correto de "tipo do payload junto do service da área" é `split_service.go`. Coder procuraria um arquivo fantasma. | `Architect.md` §Arquivos a criar — corrigida para `split_service.go` + nota de que `reserva_types.go` não existe |
| W2 | **Passo 3 descrevia preservação de pool "de graça", mascarando um sub-item crítico:** o `eventoData` atual **não** tem os pools; se o Coder editar só a metade `snapToEvento` (ler) e esquecer `eventoData` (gravar), o `tx.Set` do `UpdateEvento` zera os pools ao editar preço (Risco 3). | `tasks.md` Passo 3 — (b) e (c) marcados como done-criteria **independentes** com o aviso explícito do failure mode |
| W3 | **Posição da regra em `firestore.rules` subespecificada** ("antes do deny-all" só) — risco de aninhar dentro do bloco de `reservas` (indentação errada quebra ambas as regras). | `tasks.md` Passo 1 — "inserir como bloco irmão entre `match /audit` e `match /eventos/{eventoId}/reservas`" |
| W4 | **Passo 12 não mandava reusar `hasDineIn`** (existe em `caixaTable.ts:31`, aceita `Pick<Reserva,"items">`) — risco de re-implementar inline e divergir da definição dine-in. | `tasks.md` Passo 12 — "importar `hasDineIn` de `$lib/caixaTable`, não re-implementar" |
| W5 | **Passo 14 dava o resultado ("reinicia os dois") sem a mecânica:** hoje `iniciarListener` só inicia `subscribeReservas`; precisa virar `iniciarListeners` (plural) e ser chamado por `recarregar()`, senão o listener do evento fica órfão no reload. | `tasks.md` Passo 14 — mecânica de refactor `iniciarListener`→`iniciarListeners` explicitada |

### Round 2 Notes (aplicadas como tightening)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| N1 | Smoke (Passo 17) deve copiar o padrão exato de `smoke.test.ts` (`test` do fixture, `test.use({role})`, `authedPage`, `await expect(page).toHaveURL`/`not.toHaveURL` pós-`goto` — guard assíncrono). | `tasks.md` Passo 17 — padrão de asserção explicitado |

### Round 2 Notes reconhecidas mas NÃO aplicadas

- **Seed `almoco` = `{ almoco: "trabalhador" }`** (`e2e/users.ts:31`) usa um valor (`"trabalhador"`) não
  listado no CLAUDE.md como válido para `roles.almoco` (que documenta `"membro"`). **Dívida técnica
  pré-existente, não introduzida por esta mordida** — `requireAlmoco` (Go) checa só presença da chave,
  então o smoke passa de qualquer forma. Fora de escopo aqui; não corrigir no spec da cozinha. Se virar
  prioridade, é um fix de seed independente.

### Round 2 — suposições VERIFICADAS verdadeiras (destaques)

- `frontend/src/lib/realtime/` existe (`reservas.ts`); path de `evento.ts` válido.
- `hasDineIn` em `caixaTable.ts:31`; `categoriaWeight` (`infantil→0.5`) em `reserva_service.go:32`.
- `subscribeReservas` segue `(eventoId, onData, onError) => unsubscribe` — `subscribeEvento` espelha.
- `rolesFromCtx`, `writeServiceError`, `mw.UIDFromContext`, `InjectCallerRoles`, `requireAlmoco` (checa
  só presença da chave) existem em `handler.go`/`service.go`.
- Padrão de integração AD-008 (`net.DialTimeout` → `t.Skip`) confirmado nos `*_integration_test.go`.
- `AD-031` é a próxima entrada livre (`STATE.md:7`). Card "Cozinha" `disabled:true` em `almoco/+page.svelte:17`.
- Interface `Evento` (`types.ts`) sem os 3 pools — modificação do Passo 9 necessária e correta.
- `firestore.rules`: deny-all `/{document=**}` no fim; regra de reservas (AD-030) é subcoleção, não cascateia com a do doc.

### Round 2 Riscos residuais (não verificáveis offline)

- Round 2 não rodou os testes; a interação fixture↔commit do `pools_integration_test.go` e o
  comportamento real do `onSnapshot` do doc no SPA só se confirmam em runtime (blind spot conhecido do
  harden). Primeiro passo do `sdd-codificador` normalmente revela.
- Colisão do endpoint `PATCH /eventos/{id}/pools` com rotas futuras do ROADMAP não foi verificada (ROADMAP não lido).

---

## Round 1 (autocrítica) — findings

Primeira rodada, mesma janela de contexto do autor do spec, ancorada na leitura dos peers
(`service.go`, `handler.go`, `types.go`, `realtime/reservas.ts`, `caixaTable.ts`, `caixa/+page.svelte`,
`firestore.rules`, `firestoreTime.ts`, `smoke.test.ts`, `docs/business-rules/almoco-fraterno/*`).

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| W1 | **`realtime/evento.ts` precisa normalizar o `Evento` COMPLETO**, não só pools+timestamps — o caixa deriva `aPagar` dos campos de preço do `evento` (`computeAPagarReserva`); objeto parcial quebra o cálculo. | `Architect.md` §Frontend + `tasks.md` Passo 11 — normalização campo a campo de todo o `Evento` |
| W2 | **Faltava passo para registrar a AD proposta** (Architect Risco 8: endpoint dedicado de pools). STATE.md diz próxima = AD-031. | `tasks.md` Passo 19 (novo, camada Documentação) + `Architect.md` Risco 8 nomeia AD-031 |
| W3 | **Caixa `recarregar()` só reinicia o listener de reservas** — com o 2º listener (evento), ambos precisam de cobertura no reload/cleanup. | `tasks.md` Passo 14 (depois reforçado por Round 2 W5) |

### Round 1 Notes (aplicadas)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| N1 | Teste de `cozinhaPreparo` deveria cobrir **reserva mista** (item dine-in + takeout no mesmo doc): ambos contam na véspera, só o dine-in conta em "não chegaram". | `tasks.md` Passo 16 |
| N2 | Teste de integração (Passo 8) deve manter a separação unit↔integration com guard de emulator (AD-008). | `tasks.md` Passo 8 |

### Round 1 — suposições VERIFICADAS verdadeiras (destaque)

- **Business rules já revisadas (2026-06-10):** `docs/business-rules/almoco-fraterno/eventos.md`
  (BR-ALM-EVT-015–020) e `caixa.md` (BR-ALM-CXA-003/004) já carregam a semântica do spec (véspera conta
  takeout; cozinha pode editar `vegan_remaining`). **Nenhuma task de reescrita de doc necessária** — só
  verificação de coerência (coberta no Passo 19). Item 28 do checklist Round 2 = limpo.
- `snapToEvento`/`eventoData`/`UpdateEvento` seguem o padrão read-modify-write com `tx.Get` 404 →
  `tx.Set(eventoData)` → `tx.Create(audit)` que o `UpdatePools` deve espelhar (AD-002).

### Round 1 — veredito

Spec sólido e bem ancorado; fronteiras de escopo claras (registro de walk-in, sobremesas e
produtos-realtime explicitamente fora). Sem blockers de design. Findings concentrados em (a) completude
do normalizador realtime, (b) cobertura de doc/STATE, (c) lifecycle de duplo listener.
