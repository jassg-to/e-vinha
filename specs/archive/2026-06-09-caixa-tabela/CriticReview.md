# Critic Review: caixa-tabela — Visão do Caixa (modo desktop)

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica.
> Round 2 = fresh-eyes adversarial por agente independente.

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco achou **1 blocker** e **3 warnings**
adicionais que Round 1 perdeu. Todas aplicadas. O agente também verificou e
confirmou ~12 suposições do spec contra o código (api.ts, types.ts, firebase.ts,
userDoc.ts, split.ts, PaymentForm, reserva_service.go, fixture e2e, firestore.rules).

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| B1 | `firebase.md §3` (linha 28) afirma que o JS SDK lê **apenas** `users/{uid}` via `onSnapshot`. A feature adiciona a 2ª leitura realtime (`eventos/{id}/reservas`), tornando a convenção canônica (AD-020) factualmente errada após o deploy. O spec não listava firebase.md como doc a atualizar. | tasks.md **Passo 10** (novo, template Safety: atualiza firebase.md §3+§4 e registra AD em STATE.md) + Architect.md tabela "Arquivos a modificar" |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| W1 | Colisão de nome: `split.ts` já exporta `computeAPagar(side, evento)`; o novo helper com mesma assinatura superficial (shape incompatível `Reserva` vs `SplitSideState`) é armadilha de import silencioso. | Renomeado p/ `computeAPagarReserva` em Architect.md (§Derivação, §fluxo reativo, tabela Arquivos a criar) + tasks.md Passos 2/3/6 |
| W3 | Tipo das `rows` nos helpers de `caixaTable.ts` ambíguo: `filterByStatus`/`sortRows` dependem de `aPagar`, então operam sobre `Linha` (= `RawReserva & { aPagar }`), não `RawReserva`. Coder podia tipar errado e quebrar `nao-pagos`. | Architect.md §Helpers (nota de tipo `Linha`) + §fluxo reativo (def. de `Linha`) + tasks.md Passo 4 |
| W4 | Smoke realtime externo (Passo 9d) tem race: se o REST `Bearer owner` mutar antes do `onSnapshot` estar vivo, a asserção falha (flaky em CI, emulador mais lento). | tasks.md Passo 9d: sequenciar — `await` linha visível (snapshot vivo) **antes** da mutação REST |

### Round 2 Notes reconhecidas e aplicadas
- N2 — `toIso` é função **local** de `userDoc.ts` (não exportada); firebase.md §7 sugere extrair um `toIso` compartilhado quando uma 3ª coleção usar o padrão. Esta é a 3ª. tasks.md Passo 7 agora instrui extrair `frontend/src/lib/firestoreTime.ts` (alternativa: duplicar, se inflar escopo).

### Round 2 Riscos residuais (não verificáveis offline)
- `docs/user-personas.md` pode ter texto descrevendo `/almoco/caixa` como redirect — agente não verificou exaustivamente. Confirmar durante a implementação (Passo 6); se houver, alinhar.
- Latência do snapshot pós-mutação no e2e (R6) — runtime-only; o `expect(...).toBeVisible({timeout})` mitiga (padrão já em caixa.test.ts).

### Suposições VERIFICADAS verdadeiras pelo Round 2
`firebase.ts` (`db` conecta emulador via `connectFirestoreEmulator`), `userDoc.ts` (padrão listener/onError/normalize/injeção de id), `api.ts` (listEventos/checkIn/undoCheckIn/registerPayment com as assinaturas certas), `types.ts` (Reserva/Evento completos, `aPagar` obrigatório), `format.ts: classificarAPagar`, `split.ts: computeAPagar`, `PaymentForm.svelte` (reusável via `onsubmit`), `reserva_service.go: aPagar` (fórmula bate), `firestore.rules` (deny-all exceto users/audit), **fixture e2e `users.ts:31` `almoco: "trabalhador"`** → a rule `roles.almoco != null` passa (smoke não quebra), `frontend-svelte.md §6` (fallback manual de listener com `refreshToken` — padrão do escape existe), `firestore.indexes.json` não muda.

---

## Round 1 (autocrítica) — findings

Primeiro passe achou **0 blockers** e **2 warnings**, mais 2 notes que resolveram
as questões em aberto R1/R2 do Architect.

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| W1 | `subscribeReservas` deve injetar `id` do `doc.id` (doc data não contém `id`; `RawReserva` exige `id` e `api.checkIn(eventoId, reservaId)` depende dele). O spec descrevia normalização de Timestamp mas não a injeção de id. | Architect.md §Listener (bullet novo) + tasks.md Passo 7 |
| W2 | `Architect.md` tinha `## Arquivos a modificar` duplicado (um preenchido + um `_(pendente)_`). Artefato de template. | Removido o heading vazio |

### Round 1 Notes (resoluções de questão aberta)
- **N1 (resolve R1 do Architect):** `onError` do listener = escape manual, **sem** `signOut`. O `userDoc.ts` é a autoridade de validade de sessão (token revogado ⇒ ele desloga); `permission-denied` só na subcoleção não deve deslogar do app inteiro. "Espelhar userDoc.ts" = espelhar o **padrão de tratar onError**, não o `signOut` literal. Aplicado: Architect.md §Riscos R1 marcado RESOLVIDO.
- **N2 (resolve R2 do Architect):** filtro "não chegaram" exclui só-takeout (`checkedInAt==null && hasDineIn`). Verificado que cancelamento é **hard-delete** (`reserva_service.go: DeleteReserva` → `tx.Delete`), então "linha some ao vivo" funciona sem soft-delete filter. Aplicado: Architect.md §Riscos R2 marcado RESOLVIDO.

### Veredito Round 1
Plano sólido, frontend-only, reaproveitando endpoints da #2. Nenhum redesign
necessário; as 2 questões abertas do Architect resolvidas com verificação de código.
