# Critic Review: agendamento-pessoa-obrigatoria (P7)

> Phase 3 — Plan stress-test. Approved before coding begins.
> This review went through two rounds. Round 1 = self-critique (grounded against the actual
> current codebase, not just the spec files). Round 2 = fresh-eyes adversarial pass by an
> independent agent with zero prior context.

## Round 2 (fresh-eyes) — findings

A second adversarial pass with a fresh context window found 1 additional blocker and 3 warnings
that Round 1 missed. All have been applied.

### Round 2 Blockers (applied)

| ID | Finding | Where fixed |
|----|---------|-------------|
| B1 | `docs/business-rules/atendimento-fraterno/agendamentos.md` BR-AF-AGD-021 (linha 91) documents `pessoaId` as optional (`""` = sem vínculo) and `name`/`phone` as "snapshot do módulo" — the exact opposite of what P7 delivers. BR-AF-AGD-010 also needs a `pessoaId` mention. Neither Analyst.md, Delta.md, Architect.md nor tasks.md referenced this canonical doc, even though AD-039 in STATE.md shows the precedent of updating this same file when `pessoaId` was originally introduced. | New `tasks.md` Step 21 (Layer: Documentation) — instructs `sdd-codificador` to rewrite BR-AF-AGD-021 and BR-AF-AGD-010, plus add a note to `specs/STATE.md` B-001 (`af-agendamentos-atendente` #8b, suspended) warning that its frozen spec was built against the pre-P7 contract. |

### Round 2 Warnings (applied)

| ID | Finding | Where fixed |
|----|---------|-------------|
| W1 | No rollback strategy documented. If the P7 deploy is reverted, `agendamentos/{id}` docs created post-deploy (no `name`/`phone` keys) would render blank under pre-P7 code (which reads those keys directly, no join). | `Architect.md` §Risks & Open Questions — new paragraph explaining the hazard and why it's accepted without a formal runbook (system pre-launch, bounded blast radius). |
| W2 | B-001 (`specs/STATE.md`, suspended #8b `af-agendamentos-atendente`) already mandates a "grounding pass" before resuming — P7 compounds that debt by changing exactly the contract (`CreateAgendamentoPayload`, `Agendamento.Name`/`.Phone` semantics) #8b's frozen spec was built against, but nothing records this. | Folded into new `tasks.md` Step 21 — adds a line to B-001's "Retomada" section. |
| W3 | `requireVinculo`'s "visual warning but no real submit block" risk was correctly identified in Architect.md Risks §5 but not mitigated in tasks.md — nothing stops a future 4th `PessoaPicker` consumer from wiring the prop without the manual guard. | `tasks.md` Step 14 — added an inline comment requirement at the prop declaration warning future maintainers that submit-blocking is the consuming form's job. |

### Round 2 Notes acknowledged and applied (cheap)

- `UpdateAgendamento`'s planned `pessoaIdentity(pessoaSnap)` call was only reachable when
  `ag.PessoaID != ""` — a legacy agendamento with `PessoaID == ""` edited via PATCH would get
  `Name == ""` instead of the `orfaoPlaceholder`, diverging from what `ListAgendamentos` shows for
  the same record. Fixed in `tasks.md` Step 5 — `pessoaIdentity` is now called unconditionally
  (nil-safe), consistent with Step 4's placeholder handling.
- Step 10's two integration-test cases never actually exercise `refs` being fully empty (both
  cases mix an empty-`pessoaId` doc with a valid one) — the most likely real-world case given the
  admittedly-discardable pre-launch dev dataset (Analyst.md §Goal). Added a third case/variant
  requirement to Step 10.
- Cosmetic: Step 16's cross-reference said "Step 20/21" for the E2E confirmation, off by one
  (E2E steps are 19/20). Corrected while touching the file.

### Round 2 Residual risks (couldn't be verified offline)

- Whether `GetAll` with an empty `refs` slice behaves identically against live (non-emulator)
  Firestore — only the client-side Go source was inspected, not exercised against a live backend.
  To be confirmed during Step 4/10 implementation.
- Whether `docs/journeys-recepcao-af.yaml` / `journeys-atendente-af.yaml` (describing an unbuilt
  PasseSessao/check-in module) pin any currently-shipped contract needing an update — judged
  out of scope, not exhaustively audited.

---

## Round 1 (self-critique) — findings

Grounded directly against the current `backend/internal/atendimento/{types,service,handler}.go`,
`*_test.go`, `backend/internal/membros/service.go` (reference join pattern), and the three
frontend route/component files — not just the spec's own prose. Found 3 blockers and 2 warnings,
all in the "verification error" category (things that would break compilation or silently degrade
test intent if the Coder followed tasks.md literally).

### Round 1 Blockers (applied)

| ID | Finding | Where fixed |
|----|---------|-------------|
| B1 | `CreateAgendamento()`: Step 3 said "remove a validação de name vazio" but the line `name := strings.TrimSpace(p.Name)` (and its use in `novo := &Agendamento{Name: name, ...}`) references `p.Name`, a field Step 1 already removes from `CreateAgendamentoPayload`. Left as written, the package would not compile. | `tasks.md` Step 3 — explicit instruction to remove the `name :=` line and drop `Name: name` from the struct literal. |
| B2 | `UpdateAgendamento()`: Step 5 only mentioned removing the *application* of `p.Name` onto `ag`, not the earlier pre-I/O validation `if p.Name != nil && strings.TrimSpace(*p.Name) == "" {...}` (lines ~352-354 of the current `service.go`). Both reference the now-removed `UpdateAgendamentoPayload.Name` field. | `tasks.md` Step 5 — explicit instruction to remove **both** occurrences. |
| B3 | Three integration tests reference the dead `CreateAgendamentoPayload.Name` field and were absent from Step 8's explicit modify list: `TestIntegration_CreateAgendamento_WithValidPessoaId_Links` (line ~426), `TestIntegration_CreateAgendamento_WithMissingPessoaId_Returns400`/renamed (line ~457), `TestIntegration_CreateAgendamento_PessoaTombstoned_Returns400` (line ~495). Additionally, `TestIntegration_UpdateAgendamento_RevalidatesExcludingSelf` (line ~203-232) patches via `UpdateAgendamentoPayload{Name: strPtr("A Editado")}` and asserts on `updated.Name` — both the payload and the assertion needed a semantic rewrite (not just field deletion) once `Name` leaves `UpdateAgendamentoPayload`, since the test's whole point is proving self-exclusion from slot-capacity revalidation. | `tasks.md` Step 8 — explicit list of the 3 missed `Create` tests plus a full rewrite prescription for `RevalidatesExcludingSelf` (patch `Notes` instead, assert no error instead of `.Name`) and a note for `TestIntegration_UpdateAgendamento_NonExistent_Returns404`'s dead-field swap. |

### Round 1 Warnings (applied)

| ID | Finding | Where fixed |
|----|---------|-------------|
| W1 | `TestCreateAgendamento_InvalidDateFormat` (service_test.go line ~66) has no `PessoaID` in its payload. Once the new "PessoaID obrigatório" check runs before `validateDateFormat` (per Architect's own ordering decision), this test would still pass (400) but for the wrong reason — silently stops testing date-format validation. | `tasks.md` Step 6 — explicit call-out to add `PessoaID: strPtr("qualquer-id")` to this test specifically, with the reasoning spelled out so the Coder doesn't skip it. |
| W2 | `TestIntegration_UpdateAgendamento_NonExistent_Returns404` (line ~339) uses `UpdateAgendamentoPayload{Name: strPtr("Qualquer")}` — mechanically dead once `Name` is removed, but low-risk since any field value works (the doc lookup fails first). | `tasks.md` Step 8 — swap to an existing field (e.g. `Status`). |

### Round 1 Notes

None manufactured — the grounding pass surfaced only verification-category issues (all promoted
to Blocker/Warning above since they'd all cause compile failures or silent test-intent
degradation, not merely stylistic gaps).

---

## Overall verdict

**Approved for `sdd-codificador`.** Both rounds found only verification-category issues (compile
breaks, missed test updates, a stale business-rule doc) — no findings required a redesign or
contradicted the Architect's core approach (live join, mirroring `Membro`/`pessoaInfoFromSnap`).
All blockers and warnings from both rounds are applied directly to `Architect.md`/`tasks.md`.
`tasks.md` now has 21 steps (was 20 — Round 2 added Step 21 for the business-rule/STATE.md doc
updates).
