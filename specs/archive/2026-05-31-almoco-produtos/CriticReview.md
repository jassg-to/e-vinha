# Critic Review: Almoço Fraterno — Bebidas e Sobremesas (entidade Produto)

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica (mesma janela do autor do spec).
> Round 2 = fresh-eyes adversarial por agente independente (zero contexto).

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco achou **0 blockers e 3 warnings**
adicionais que Round 1 perdeu. Todas aplicadas. O agente verificou os 21 pontos
de risco contra o código real (helpers reusados, assinaturas, estrutura de
transação, roteamento Chi `{id}`+`{produtoId}`, deny-all das rules, ausência de
index) e confirmou que o spec é implementação-ready.

### Round 2 Blockers (aplicados)

Nenhum. Contrato, paths a modificar, helpers (`requireAlmoco`, `editWindowFloor`,
`toInt`, `audit.Data`, `mw.UIDFromContext`, `rolesFromCtx`, `writeServiceError`,
`HTTPError`), `tx.Documents(query)` em subcoleção (espelha `hasNearbyEvento` e a
cascade de `reservas`), reads-antes-de-writes e decisões de rules/index conferem
com o código existente.

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-W1 | Comentário de `entityType` vive em **três** lugares; o spec só atualizava dois. `backend/internal/admin/types.go:31` (`AuditEntry.EntityType`) ficaria stale com `"user" \| "evento"`. | tasks.md Passo 2 (3 lugares explícitos); Architect.md §Arquivos a modificar (linha de `admin/types.go`) |
| R2-W2 | Architect afirmava que o edit page renderiza inputs `inputmode="decimal"` (preços) **e de capacidade** — as capacidades do edit page são `type="number"` **sem** `inputmode`. Premissa do escopo imprecisa (a colisão real é só nos 3 preços decimais). | Architect.md §Smoke (texto corrigido); tasks.md Passos 11 e 14 |
| R2-W3 | `data-testid`/`getByTestId` são inéditos no repo; [testing.md §7](../../.claude/conventions/testing.md) recomenda localizar por `input[inputmode=...]`. Introduzir o testid é divergência de convenção — registrar como decisão consciente para o eval não sinalizar. | Architect.md §Smoke (nota de divergência consciente); tasks.md Passo 11 |

### Round 2 Notes reconhecidas
- `audit` é coleção top-level (não collection-group); adicionar `entityType="produto"` é puramente aditivo — confirma "sem index novo".
- Quirk de `Timestamp` (firebase.md §7) não afeta produtos — voltam ao SPA via `apiFetch` (JSON), nunca via `onSnapshot`/JS SDK.
- Cleanup da subcoleção no e2e (Passo 14) é necessário: DELETE via REST no doc do evento não faz cascade da subcoleção `produtos` no emulador. Já previsto.

### Round 2 Riscos residuais (não verificáveis offline)
- Compatibilidade fixture↔commit dos tests de produto: só confirma ao rodar com emulador (Passo 7/8b). Padrão escolhido (client `nil` + role stub para 403/400; emulador para CRUD/cascade/cópia) espelha o de eventos.
- Formato tipado dos campos REST no seed do evento e2e (`integerValue`/`stringValue`/`timestampValue`) — o coder espelha `global-setup.ts`.

---

## Round 1 (autocrítica) — findings

Primeiro passe na mesma janela do autor do spec. Achou **1 blocker + 4 warnings**.
Todas aplicadas.

### Round 1 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-B1 | **Colisão de seletores do smoke.** `ProdutosManager` é embutido em `/almoco/eventos/[id]`, que já renderiza 3 `input[inputmode="decimal"]` (preços do evento). O Passo 14 mandava localizar por `input[inputmode=...]` — pegaria os inputs do evento, não os do produto. | Passo 11 (container `data-testid="produtos-manager"`); Passo 14 (escopar via `getByTestId`); Architect.md §Smoke |

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-W1 | Metadados das bebidas copiadas não especificados (`createdAt`/`createdBy`/`updatedAt`) — o modelo de dados os exige. | Architect.md Decisão 1; tasks.md Passo 3 (`createdBy = actorUID`, `createdAt = updatedAt = now` da tx) |
| R1-W2 | Validação pré-I/O não explícita — o unit test do Passo 6 (client `nil`) só pega 400 se a validação de payload roda **antes** da transação. | Architect.md Decisão 6 (ordem 403→400→tx); tasks.md Passo 2 |
| R1-W3 | Comentário de doc de `audit.go` lista só `("user"\|"evento")` — adicionar `"produto"` não era tarefa. | tasks.md Passo 2 (depois ampliado a 3 lugares por R2-W1) |
| R1-N1 | `DeleteProdutoResult` (`{ produtoId }`) não tinha tipo definido. | Architect.md §Contrato + §Arquivos a criar; tasks.md Passo 1 |

### Lentes cobertas (Round 1)
Correctness/verification · data model/Firestore (subcoleção, reads-before-writes,
index) · audit atômico (AD-002) · permissões (403 pré-I/O, actorUID do middleware)
· tests (unit sem emulador, integration separado) · cross-file consistency
(Analyst↔Architect↔tasks) · defesa em profundidade na UI · L-001 (inputs
`type="text" inputmode`) · mobile-first · contagem de passos (15, bate com
status.json).

### Veredito
**Aprovado** após aplicação. Nenhuma finding exigiu redesign — todas foram
correções de verificação, metadados e escopo de teste, aplicadas direto a
`Architect.md` e `tasks.md`.
