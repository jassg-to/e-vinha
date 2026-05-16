# Critic Review: harness-knowledge-trim (Fase D do LLM Harness)

> Phase 3 — Plan stress-test. Approved before coding begins.
> **Round 2 (2026-05-25):** re-review after Architect corrections. Verdict flipped to **Approved**. Original Round-1 findings retained below with resolution status.

## Summary

This is a high-quality, unusually well-verified plan. I checked every concrete assertion against the live files and the mechanical core holds up: all `§`-number cross-refs resolve correctly *after the planned renumber*; every AD line number cited in the STATE.md fix step is exact; every procedure/README/test cross-ref string the plan promises to edit exists verbatim; the AD-mapping is exhaustive; and there are no parallelisation file-lock collisions.

Round 1 found **one blocker** (backend package structure deleted into a destination that does not contain it — a verifiably false premise that also primed the diff-audit to wave the loss through) plus one warning and four notes. **The Architect has resolved all of them** in Round 2: a new Step 3 migrates both the backend package tree *and* the "permissions before I/O" rule into `backend-go.md` before the trim (symmetric with the frontend migration, honouring "move before delete"); the false premises in `Analyst.md:80`, `Delta.md:24` and `Delta.md:26` are now explicitly corrected; the Step 6 diff-audit gained a "danger zone" checklist that forbids accepting the phantom §2/§3/testing.md destinations; `status.json` is bumped to 15 steps; and the `if (browser)`, anti-patterns line-5, and supersession-format notes are all handled.

Round 2 surfaced **no new blockers**. The renumber math is sound and the authoritative checklist (`tasks.md`) is internally consistent and correct. Two summary sections of `Architect.md` were left with stale step/§ numbers after the renumber — cosmetic, since the coder executes `tasks.md` — flagged below so they get synced.

## Findings (Round 1 — all resolved)

### Correctness

🔴→✅ **Blocker RESOLVED — Backend package structure now migrated, not deleted into thin air.**
Round 1: `Analyst.md:75` / `Delta.md:22` asserted "Estrutura de pacotes — Backend já está em `backend-go.md §2`", which I verified false (§2 is layer roles only; the tree of `cmd/server` + `internal/{config,firebase,middleware}` had no home). Resolution: **Step 3 (new)** inserts `## 1. Estrutura de pacotes/módulos` into `backend-go.md` with the literal tree, *before* the CLAUDE.md rewrite (Step 5). `Analyst.md:80` and `Delta.md:24` now document the falsification explicitly. `Step 6` diff-audit adds: *"Não aceitar 'está em §2' — §2 é responsabilidades de camada."* Dependencies (Step 5 ⇐ Step 3) and the `backend-go.md` lock (Steps 3↔7 serial) are declared. Fully closed.

🟡→✅ **Warning RESOLVED — "Permissões — checagem antes de qualquer I/O" now has a single-hop home.**
Round 1: `Delta.md:24` mapped it to `§3`, but §3 is UID provenance, not the 403-before-I/O rule. Resolution: Step 3 migrates the rule into its own `backend-go.md` section (cross-ref to `testing.md §1` for the test example, no duplication). `Delta.md:26` corrected. Step 6 forbids both phantom destinations: *"Não aceitar 'está em §3'… Não aceitar 'está em testing.md §1 como consequência' — quebra a regra navegável em 1 hop."* Closed.

🟢→✅ **Note RESOLVED — `if (browser)` retention made load-bearing and explicit.** Step 5 bullet 4 now mandates the clause inline in the adapter-static invariant; Step 6 and Step 14 grep for it. This is what keeps the two active material-design refs valid.

### Architecture Fit / Data Integrity / Security

✓ No issues (Round 1) — unchanged. Doc-only; no schema/auth/endpoint surface. The 4-invariant inline criterion and the guards-reactive "cross-ref not 5th invariant" call remain coherent.

### Testing

✓ Acceptable — verification is human review + Eval Phase 4b, per Analyst. The Step 6 danger-zone checklist now gives the diff-audit teeth against exactly the loss Round 1 caught.

### Parallelisation Safety

✓ No issues. The new Step 3 joins the early parallel group (Steps 2+3+4, distinct files) and its `backend-go.md` lock vs Step 7 is correctly serialised. Later group (7+8+9+10) verified collision-free.

### Completeness

🟢→✅ **Note RESOLVED — `status.json`.** Struck through in "Files to Create"; Step 13 reframed to "verify/maintain/mark-complete"; file on disk now reads `total_steps: 15`. Matches.

🟢→✅ **Note RESOLVED — `anti-patterns/README.md` line 5.** Step 9 now lists it explicitly as an intentional skip so the coder doesn't think the audit missed it.

🟢→✅ **Note RESOLVED — supersession marker format.** Step 12 now uses the ledger's own documented format `Superseded by AD-020 em 2026-05-25` (no bold, no colon); Step 14 grep updated to match.

### Scope

🟢→✅ **Note RESOLVED — material-design ref count.** Risk #5 corrected to 4 refs (was 3) with the `if (browser)` dependency made explicit. Decision not to touch material-design stands and is now correctly justified.

## Findings (Round 2 — introduced by the corrections)

### Correctness

✓ Renumber math verified sound. The only by-*number* references to `backend-go.md` anywhere are AD-001 → §1 + §3 (both determinate and correct under Step 3's scheme). AD-002/003/004 (Step 11) and `firebase.md §1` reference by **section name**, so the §-shift cannot break them — provided the coder preserves section *names* during renumber (implicit in "sem perda", worth keeping in mind).

🟡→✅ **Warning RESOLVED — `Architect.md` "Files to Modify" table (line 58) synced to `tasks.md` Step 11.** Round 2 flagged stale §-numbers (`AD-001 → §2`, `AD-003 → §5`, `AD-004 → §6`) contradicting the corrected checklist. Now updated: AD-001 → §1 (pacotes) + §3 (camadas); AD-003/AD-004 mapped **by section name** ("PATCH `json.RawMessage`" / "CORS hand-rolled") to survive the renumber, matching Step 11. The table also now states explicitly that `tasks.md` Step 11 is authoritative on §-numbering.

### Completeness

🟢→✅ **Note RESOLVED — `Architect.md` "Architect Checklist" step numbers synced.** Line 115 now reads "Steps 2+3+4 paralelo; 7+8+9+10 paralelo; locks em frontend-svelte.md, backend-go.md e STATE.md serializados"; line 117 now cites "diff audit (Step 6) + verificação final (Step 14)".

🟢 **Note — Step 3 gives contradictory numbering hints for the Permissões section** ("Inserir `## 4. Permissões`" vs the renumber scheme's "(nova: §5 Permissões)" and "logo após §3 actorUID"). Harmless: the step explicitly delegates final numbering to the coder with the invariant "consistência; cross-refs internos não quebram", and **nothing references the Permissões section by number** (Steps 6/14 grep it by name). Pick one and stay consistent.

## Verdict

- [x] **Approved** — no blockers, proceed to Phase 4 (Coder)
- [ ] **Needs revision**

The Round-1 blocker and warning are fully resolved with the correct fix (symmetric migration + diff-audit teeth + corrected upstream premises). Round-2 items are documentation-consistency only and do not block coding. One actionable recommendation before/while coding: sync `Architect.md` line 58's §-numbers (and ideally the checklist step numbers) to match `tasks.md`, so the design doc can't mislead anyone reading it alongside the checklist. The coder should treat `tasks.md` as authoritative on all §/step numbers.
