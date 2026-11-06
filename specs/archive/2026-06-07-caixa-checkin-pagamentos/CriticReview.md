# Critic Review: caixa-checkin-pagamentos (Almoço Fraterno)

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica (mesma janela do autor do spec).
> Round 2 = fresh-eyes adversarial por agente independente (janela limpa).

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco achou 1 blocker (rebaixado) + 4 warnings
que Round 1 perdeu. As aplicáveis foram aplicadas; uma finding foi rejeitada como
incorreta sobre o comportamento do SDK (ver Riscos residuais).

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-B2 | Trava RSV-015 em `DeleteReserva` deve checar `reserva.CheckedInAt != nil` (campo do struct, após `snapToReserva`, antes das escritas) — não `data["checkedInAt"]`. Originalmente listado como blocker elevado; cheap clarification. | tasks.md Passo 4 |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-W1 | `actorUID := mw.UIDFromContext(r.Context())` nos 3 handlers — nunca do body; compilador não pega UID esquecido → audit órfão com UID vazio. Passo 5 não mencionava. | tasks.md Passo 5 |
| R2-W2 | Seed de reserva em subcoleção para o smoke e2e não tem padrão pré-existente (`reservas.test.ts` semeia só o evento via REST; a reserva lá vem da UI). Coder precisa do formato Firestore REST de subcoleção ou criar a reserva pela UI como passo 0. | tasks.md Passo 18 |
| R2-W3 | Matriz de acesso: `(app)/almoco/+layout.svelte` redireciona p/ `/` (não `/espera`) quando falta `roles.almoco`; sem-role chega a `/espera` via guard global num 2º salto. Matriz do Architect estava imprecisa. | Architect.md §Smoke (matriz) |
| R2-W4 | Testes de `validatePaymentPayload` (unexported) exigem `package almoco` (interno); `reserva_service_test.go` já é — não mover p/ `almoco_test`. | tasks.md Passo 7 |

### Round 2 Notes reconhecidas mas não aplicadas
- R2-W5 (roteamento chi das 3 rotas): verificado SEM conflito (`DELETE .../checkin` ≠ `DELETE .../reservas/{reservaId}`, paths distintos). Nada a mudar — confirmação, não finding.
- R2-N1/N2/N3/N4: confirmações (Payment sem tag `firestore:` → valida R1-B1; comentários "sempre vazio/null" a atualizar já no Passo 1; `checkedInAt` string|null compatível; `total_steps=18` bate). Nada a aplicar.

### Round 2 Riscos residuais (não verificáveis offline)
- **R2-B1 REJEITADO como blocker.** O agente afirmou que `map[string]interface{}` com valor `nil` via `tx.Set` **apaga** o campo no Firestore. Incorreto para o SDK Go do Admin: `nil` num map serializa como **Null**; só o sentinela `firestore.Delete` apaga. Além disso, `CreateReserva` já persiste `checkedInAt: nil` pela mesma via `reservaData`→`tx.Create` e a feature reservas-base funciona — risco novo zero. Mantido como risco residual: o integration test de `UnsetCheckin` deve assertar `snapToReserva` lê `CheckedInAt == nil` no read-back (já coberto por R6 do Architect). Não é mudança de design.
- R6 (Architect): comportamento de `checkedInAt` null no read-back — confirmar no integration test. A escolha de `tx.Set(reservaData(r))` (R1-B1) torna o caminho idêntico ao de `CreateReserva`/`UpdateReserva`, que já exercitam isso.

---

## Round 1 (autocrítica) — findings

Primeira rodada (mesma janela do autor) achou 1 blocker + 2 warnings, todos aplicados
antes do Round 2. Foco: corretude de serialização Firestore e gotchas de runtime
frontend invisíveis ao toolchain estático.

### Round 1 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-B1 | Append de `payments[]` via `tx.Update{Path:"payments", Value: []Payment{}}` corromperia o dado: `Payment` só tem tag `json:`, sem `firestore:` → SDK serializa `Method`/`Amount` maiúsculos, mas `reservaData`/`snapToReserva` usam minúsculas → pagamento gravado e lido vazio, invisível ao compilador. Forma correta: `tx.Set(reservaRef, reservaData(r))` reusando o serializador (espelha `UpdateReserva`). Aplicado uniformemente às 3 ops. | Architect.md §Modelo de dados (Escrita atômica); tasks.md Passos 2 e 3 |

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-W1 | Input monetário do `PaymentForm`: usar `TextField inputmode="decimal"` + `bind:value` a string + `parseCADToCents` (padrão de preço do projeto), nunca `type="number" bind:value` — `parseCADToCents` faz `.trim()` e quebra em runtime com `number`, invisível ao `svelte-check` (memória almoco-evento 2026-05-30). | Architect.md §Frontend; tasks.md Passo 12 |
| R1-W2 | Linha da lista de reservas é hoje um único `<button class="item-btn">` de navegação; botões inline de check-in/pagamento aninhados dentro = interativo aninhado (a11y/hydration). Reestruturar: navegação e ações como irmãos. | Architect.md §Frontend; tasks.md Passo 15 |

### Round 1 Notes
- AuditEntry.entityType em `types.ts` lista só `"user"|"evento"|"produto"` (comentário), sem `"reserva"` — pré-existente (DeleteReserva/CreateReserva já gravam `entityType="reserva"`), cosmético, fora de escopo. Não aplicado.

---

## Veredito geral

**Aprovado.** Duas rodadas, 2 blockers + 6 warnings materiais aplicados ao spec; 1 blocker
de Round 2 rejeitado por análise incorreta do SDK (documentado). O spec ancora-se no padrão
`handler→service→types` de `reserva_*`, reusa `reservaData`/`snapToReserva`/`getEventoInTx`/
`requireAlmoco` (todos verificados existirem com as signatures esperadas), e respeita
AD-002 (mutação+audit no mesmo `RunTransaction`). Pronto para `sdd-codificador`.
