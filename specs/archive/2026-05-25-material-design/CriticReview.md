# Critic Review: Material Design Overhaul

> Phase 3 — Plan stress-test (round 2, fresh-eyes pass).

## Summary

The plan is largely sound. Round 1's findings were resolved structurally — snackbar algorithm numbered with FIFO eviction vocabulary, `admin.ts` extraction for "casca fina" policy, dependency phasing decoupled from `tasks.md` numbering, status.json (now 40) matches tasks.md (Steps 1-40). However, a fresh adversarial pass against the **actual code state** of [(app)/+layout.svelte](frontend/src/routes/(app)/+layout.svelte) surfaces two real gaps in Step 24 that round 1 missed, plus a handful of cosmetic carry-overs the previous review already noted but were not fixed. None rise to blocker — they are warnings about completeness of the migration instructions, not correctness of the design.

## Findings

### Correctness

- 🟡 **Warning — Step 24 omits the unauthenticated redirect branch from its "bidirectional guard" warning.** The actual code at [(app)/+layout.svelte:14-32](frontend/src/routes/(app)/+layout.svelte#L14-L32) has **three** `goto` branches inside the `$:` block, not two:
  1. `!auth.user` → `goto('/login?redirect=...')` — auth gate
  2. `waiting && pathname !== '/espera'` → `goto('/espera')` — waiting gate
  3. `!waiting && pathname === '/espera'` → `goto('/')` — release gate

  Step 24's "Cuidado crítico (Critic)" only enumerates branches 2 and 3. A coder converting `$:` → `$effect` with only the warning in view could legitimately read the warning as "the two cases to preserve are 2 and 3" and inadvertently flatten or omit branch 1, breaking unauthenticated access. The `redirect` query-param construction (`?redirect=${encodeURIComponent(redirect)}`) also matters — it preserves deep-link return-after-login. Add branch 1 to the explicit preservation list in Step 24 and to the smoke checks.

- 🟡 **Warning — Step 24 silently drops the loading-state templates.** Current [(app)/+layout.svelte:35-41](frontend/src/routes/(app)/+layout.svelte#L35-L41) renders three distinct shells gated by auth/userDoc readiness:
  - `auth.loading || !auth.user` → `<p>Carregando…</p>`
  - `userDoc === null` → `<p>Carregando perfil…</p>`
  - ready → `<slot />`

  Step 24's prescribed structure — `<AppBar {sections}/> + <main>{@render children?.()}</main>` — has no equivalent of those guards. Consequence: between auth restore and userDoc snapshot resolution, the user sees a fully rendered app bar (with `displayName` undefined → blank chip) and an empty main, instead of "Carregando perfil…". Worse, AppBar will subscribe to `userDocStore` during this window and could render avatar/chip with `null` data. Step 24 needs an explicit "preserve loading branches" instruction, either by keeping the `{#if}` ladder wrapping `<AppBar/>` + main, or by routing the loading state through AppBar itself.

- 🟢 **Note — Vocabulary regression carried over from round 1.** [Architect.md:144](specs/material-design/Architect.md#L144) (purpose of `snackbar.ts`) still says "overflow drop-tail"; line 145 says "6ª distinta dropa tail". Risk #6 (line 231) explicitly declared "drop-tail" / "drop-head" as **avoid** vocabulary in favour of "drop `queue[0]`" / "drop oldest queued". Cosmetic divergence with no implementation impact (Step 10's algorithm is correct), but the previous critic already flagged this and it was not fixed. Honour your own rule.

- 🟢 **Note — Risk #4 references the wrong step for m3-svelte API consultation.** [Architect.md:227](specs/material-design/Architect.md#L227) says "Coder consulta a doc da `m3-svelte` no início do **Step 11**" — but Step 11 in current `tasks.md` is `snackbar.test.ts` creation, which doesn't touch the lib. The first place m3-svelte component names are needed is Step 17 (`SnackbarHost.svelte`), followed by Steps 18-22 (other components). Update the reference to "início da camada Componentes compartilhados (Steps 16-22)" or similar.

### Architecture Fit

- ✓ **Casca fina policy enforced.** `admin.ts` (Step 14) extracts `canEditModule` from the current inline definition at [admin/+page.svelte:25-29](frontend/src/routes/(app)/admin/+page.svelte#L25-L29). `AdminUserRow`/`AdminUserCard` import it. Mirrors `nav.ts` pattern. Coverage exclude in Step 4 is justified by this extraction — the threshold 70% stays meaningful.

- ✓ **adapter-static + SSR-shell safety acknowledged.** Step 3 explicitly verifies `vite build`, Step 17 wraps `SnackbarHost` in `{#if browser}`, Step 19 wraps `AppBar` in `{#if browser}`. CLAUDE.md AD-005 (`if (browser)` permanente) preserved across the migration steps (25-27 all reference it).

- 🟢 **Note — `@fontsource/roboto` import location ambiguous.** Step 6 says "Importar `@fontsource/roboto` (pesos 400/500/700) no topo do arquivo." If "no arquivo" means `global.css`, this requires Vite's CSS `@import "@fontsource/roboto/400.css"` resolution (PostCSS path-resolving from `node_modules`). It works, but the more conventional pattern in SvelteKit projects is to import in a `.ts` (e.g., root `+layout.svelte` `<script>` block) so Vite handles it as a JS import. Either works; Step 6 should say which.

### Data Integrity

- ✓ N/A — frontend-only feature, no schema, no Firestore writes.

### Security

- ✓ **Risk #12 explicitly registers the 401 cleanup gap as non-regression.** Step 36 adds a snackbar to the 401 path but does NOT add `unsubscribeUserDoc()` / `signOut()`. Pre-existing behaviour preserved; follow-up acknowledged. Acceptable for this feature's scope.

- ✓ **Risk #13 + Step 40 smoke includes PII inspection in backend error messages.** Snackbar deduplication will visually collapse repeated errors with `×N`, making any leaked PII more conspicuous. Smoke check planned.

- 🟢 **Note — `text=` query parameter for Material Symbols.** Risk #7 calls out empirical verification. Worth flagging that for the **variable** Material Symbols Outlined, Google Fonts' `text=` subsetter behaves inconsistently across icon-font endpoints — the icon-names-as-ligatures path works but is not officially documented. If subsetting silently fails, Step 7's link will pull the full ~10 MB font. Step 40's smoke should include "verify Material Symbols requests are KB-sized, not MB-sized" via DevTools Network panel.

### Testing

- ✓ **`vi.hoisted` snackbar mock declared mandatory in two places.** Step 35 has the full mock shape for `userDoc.test.ts`; Step 36 mirrors it for `api.test.ts`. The defensive shape (`subscribe`, `show`, `dismiss`, `clear`) covers all callers even though `userDoc` only uses `clear` and `api` only uses `show`. Good — won't break if implementation grows.

- ✓ **Snackbar test branches mapped 1:1 to algorithm steps.** Step 11's eight tests (a-h) cover all five branches of the `show()` algorithm + timer reset + auto-close + dismiss-promotes + clear. The trace for test (e) is correct: 5 distinct → `[1 (current), 2, 3, 4, 5]`; 6th → drop `queue[0] = 2`, push 6 → `[1 (current), 3, 4, 5, 6]`.

- 🟡 **Warning — Step 35 mock includes `subscribe: vi.fn()` returning `undefined`.** `vi.fn()` by default returns `undefined`. If any code path in `userDoc.ts` (now or later) invokes `snackbarStore.subscribe(...)` expecting the standard Svelte store contract — which returns an unsubscribe `() => void` — and assigns that result, callers will throw on cleanup. Today the only call is `clear()`, so this is theoretical. Mitigation: make the `subscribe` mock return a no-op unsubscribe (`vi.fn(() => () => {})`) by default; document the convention once in the testing-specialist skill (Step 39). Not blocking, but the round 2 fresh-eyes pass would catch this in maintenance.

### Parallelisation Safety

- ✓ **File locks explicit and respected.** `package.json` (Steps 1, 2 sequential), `vite.config.ts` (Steps 3, 4 sequential), root `+layout.svelte` (single Step 23), `(app)/+layout.svelte` (single Step 24), `app.html` (single Step 7). Page migrations (Steps 28-34) touch distinct files — parallelisable.

- ✓ **Skill/convention docs (Steps 37-39) gated behind code stabilisation.** Architect.md justifies "documentação técnica de agente vem APÓS migrações estarem estáveis"; tasks.md notes the same. Avoids documenting a form that may still change.

### Completeness

- ✓ **Every behaviour in `Delta.md` ADDED/MODIFIED list has a task step.** Cross-checked:
  - "Top app bar persistente" → Step 19
  - "Tema escuro com toggle" → Steps 7, 8, 16
  - "Snackbar M3" → Steps 10, 11, 17, plus integrations 35, 36
  - "Material Symbols" → Step 7 link + Steps 16, 19, 29
  - "Tipografia Material 3" → Steps 6, 28, 29, 33, 34
  - "Adaptação responsiva tabela ↔ cards" → Steps 20, 21, 22, 31, 32
  - "Script inline `app.html`" → Step 7
  - "m3-svelte dep" → Step 2
  - "Upgrade Svelte 4 → 5" → Step 1 + cascading runes conversions in every `.svelte` step
  - "REMOVED: `<p class="error">`" → replaced in Steps 28, 31, 32 via snackbar

- ✓ **status.json `total_steps: 40` matches tasks.md** (Steps 1-40, no skips).

- 🟢 **Note — Material Symbols subset (Step 7) only lists ~10 icons.** When page migrations (Steps 28-34) start, the actual icon list will expand (e.g., `arrow_back` for "Voltar ao hub", error/info severity icons for snackbar, `expand_more` for select). Step 7 says "Coder ajusta a lista exata" but does not re-list. Coder needs to revisit Step 7 after page migrations if any new ligature names are used — flag explicitly or split the subset adjustment into a step after migrations land.

- 🟢 **Note — Step 5 tokens.css does not mention m3-svelte CSS variable name verification.** Architect.md Approach (line 29) says "caso a lib use nomes diferentes, mapeamos no mesmo arquivo." Step 5 just lists "primary, on-primary, surface, on-surface, error, etc." without telling the Coder to verify the lib's expected names. If `m3-svelte` reads `--m3-primary` instead of `--md-sys-color-primary`, the visual result silently breaks. Add a verification sub-bullet to Step 5.

### Scope

- ✓ **No backend touches, no contract changes, no new business behaviour.** Analyst.md non-goals preserved.

- ✓ **No premature optimisation.** Virtualisation deferred to follow-up (acknowledged in Architect.md Approach). Bundle budget intentionally absent (Analyst.md Rules).

- ✓ **CI/CD/deploy/Cloud Run/Hosting config untouched.** Confirmed by absence of any `firebase.json`, `cloudbuild.yaml`, `.github/workflows/*` step.

## Verdict

- [x] **Approved with warnings** — no blockers, proceed to Phase 4 (Coder)
- [ ] **Needs revision** — blockers found, Architect.md must be updated before coding

## Required changes (if revision needed)

No blockers. The two 🟡 warnings should be addressed in Architect.md / tasks.md before Coder starts, because they describe completeness gaps in the migration recipe that a junior implementer could miss:

1. **Step 24 — preserve all three reactive redirect branches AND loading-state templates.**
   - Add explicit enumeration of the unauthenticated branch (`!auth.user → goto('/login?redirect=...')` with `encodeURIComponent` on the current pathname) to the "Cuidado crítico" block.
   - Add explicit instruction to preserve (or route through AppBar) the three template branches: `auth.loading || !auth.user` → "Carregando…", `userDoc === null` → "Carregando perfil…", ready → render children.
   - Extend Step 40 smoke checks: (iii) unauthenticated direct hit on `/almoco` should redirect to `/login?redirect=%2Falmoco`; (iv) initial load should show "Carregando perfil…" briefly, not a blank app bar.

2. **Step 35 — make `subscribe: vi.fn()` return a no-op unsubscribe by default.** Change the mock shape from `subscribe: vi.fn()` to `subscribe: vi.fn(() => () => {})`. Mirror in Step 36. Document the convention in Step 39's "Mocks obrigatórios" template.

The 🟢 Notes are cosmetic / hardening — not bound to this gate, but worth folding in:
- Architect.md lines 144-145 "drop-tail" → "drop oldest queued" / "drop `queue[0]`" (round-1 carry-over).
- Architect.md line 227 Step 11 reference → Steps 16-22.
- Step 5 — add "verify m3-svelte's expected CSS variable names; map if divergent" sub-bullet.
- Step 6 — clarify location of `@fontsource/roboto` import (CSS `@import` vs TS import).
- Step 7 — instruct Coder to revisit the icon list after page migrations.
- Step 40 — add "Material Symbols request size is KB-not-MB" to smoke checks.

---

**Phase 3 complete.** `specs/material-design/CriticReview.md` is ready.

**Verdict: Approved with warnings.**

Two 🟡 warnings about Step 24 (missing unauth-redirect branch and loading templates) and Step 35 (mock subscribe shape). Neither blocks coding, but both deserve a small revision to Architect.md / tasks.md before Coder starts — they are correctness gaps in the migration recipe that fresh-eyes round caught after round 1 approved.

Suggested next move: either update tasks.md inline now (5-minute edit) or accept the warnings and have Coder address them when reaching Step 24 / Step 35. Then invoke `sdd-codificador` to execute `tasks.md` one step at a time.
