# Eval Report: caixa-split

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
> Data: 2026-06-14.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`) | ✅ 0 erros |
| Backend tests **sob emulador** (live 8080 reusado, L-005) | ✅ pacote `almoco` PASS |
| Integration tests (`TestIntegration_SplitReserva_*` efetivamente `--- PASS`) | ✅ 13/13 `--- PASS`, incl. 2 novos `CheckInNova_OriginalNull` / `_OriginalCheckedIn` (nenhum SKIP) |
| Backend coverage (pacote `almoco`, sob emulador) | ✅ 83.1% ≥ 70% |
| Frontend lint (`npm run lint` = prettier + eslint) | ❌ **prettier falha** em `e2e/caixa-split.test.ts` |
| Frontend svelte-check (`npm run check`) | ✅ 0 erros / 0 warnings (542 arquivos) |
| Frontend build (`npm run build`) | ✅ limpo (adapter-static) |
| Frontend tests (vitest) | ✅ 223 passou (18 arquivos) |
| E2E Playwright (smoke de submit, sob stack viva 5173/8081/8080) | ✅ 2/2 passou (UI + happy-path com submit real → `toHaveCount(2)`) |
| Firestore rules | N/A — `firestore.rules` inalterado (endpoint usa Admin SDK; sem coleção nova) |

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os arquivos do Architect.md existem e implementam o descrito. `reserva_types.go:125-128` (`CheckInNova bool`), `split_service.go:386-391` (`CheckedInAt` condicional), `api.ts:111-115` (`checkInNova?`), `caixa/+page.svelte:836-849` (botão `call_split`), `dividir/+page.svelte:20,260,265`. |
| COMPORTAMENTO | ✅ | Todos os 7 comportamentos do Analyst presentes (navegação `?de=caixa`, `checkInNova:deCaixa`, `&now` condicional, herança `BR-RSV-026`, original inalterada, redirect `/almoco/caixa`, onSnapshot). |
| EDGE CASES | ✅ | Original-null + true, original-checkedIn + true (nova posterior via `.After()`), false zero-value, solo-takeout sem validação de dine-in — todos cobertos. |
| TESTS | ✅ | 2 integration novos cobrem ambos os ramos do condicional; `--- PASS` sob emulador; coverage 83.1%; e2e exercita submit real. |
| PADRÕES | ✅ (⚠️ menor) | `requireAlmoco` antes de I/O; mutação + 2 audits na mesma transação (AD-002); `actorUID` do middleware; runes Svelte 5; sem `$effect` com `goto` (handlers/`onMount` só rodam no browser); IDs de comentário curtos. |
| SEGURANÇA | ✅ | Rota sob authMW; `actorUID` do contexto, nunca do body; `validateSplitStructural` valida corpo; sem token em log. |
| CONFIG | ✅ | Nenhuma env var nova; `CheckInNova` zero-value `false` = backward-compatible. |
| NO EXTRAS | ✅ (⚠️ menor) | Sem validação de dine-in, sem restrição de botão, layout intocado. Cancelar/"← Reservas" continuam apontando `/reservas` mesmo com `?de=caixa` — **deliberadamente FORA de escopo** (Architect.md:114), não scope creep. |
| E2E | ✅ | `caixa-split.test.ts`: role `almoco` semeado, idempotente (`clearAllEventos`), submit real → `toHaveURL(/\/almoco\/caixa$/)` + `toHaveCount(2)`. 2/2 PASS sob stack viva. |

## Findings

### ✅ FRONTEND LINT — `frontend/e2e/caixa-split.test.ts` — **RESOLVIDO (Coder follow-up, 2026-06-14)**
~~`npm run lint` falha no passo `prettier --check`. A linha 221~~
```ts
const btnConfirmar = page.getByRole("button", { name: "Confirmar divisão" });
```
~~excede o print-width do Prettier (80) e precisa ser quebrada em múltiplas linhas.~~ Único arquivo afetado; svelte-check, build e eslint passavam. As notas do `status.json` reivindicavam "svelte-check 0 erros; build ok" mas **não mencionavam lint** — o gate `npm run lint` não foi rodado/observado (CLAUDE.md self-reflection exige `npm run lint && npm run check` limpos).
**Correção aplicada:** `npx prettier --write e2e/caixa-split.test.ts` (apenas reformatação, sem mudança de lógica). `npm run lint` agora passa limpo (`All matched files use Prettier code style!` + eslint, exit 0); `npm run check` re-confirmado em 0 erros / 0 warnings (542 arquivos).

### ⚠️ PADRÕES (observacional, não-bloqueador)
Convenções backend/frontend respeitadas. Sem desvio real — apenas anotação de que `goto()` aparece só em `onMount`/handlers de evento (não em `$effect`), então o guard `if (browser)` não se aplica aqui.

### ⚠️ NO EXTRAS — UX de cancelar/voltar (in-spec, decisão consciente)
`dividir/+page.svelte:277` ("← Reservas") e `:524` ("Cancelar") sempre vão para `/almoco/eventos/{id}/reservas`, ignorando `deCaixa`. O Architect.md:114 marca isso explicitamente como **risco residual fora de escopo** (blast radius mínimo). Não é bug nem scope creep — registrado como gap de UX conhecido para follow-up futuro, não para esta mordida.

## Notas operacionais

- O emulador de dev da dona (8080/9099/4000/5173/8081) estava de pé; a suíte de integração é destrutiva (`clearCollection` em `users`/`eventos`/`audit`). Re-seed obrigatório executado via `globalSetup` do Playwright (L-005) — os 4 users de teste + admin manual `adm@in` restaurados idempotentemente. **Eventos criados à mão no emulador foram perdidos** (pela suíte de integração e pelo `clearAllEventos` do e2e) — avisar a dona se havia teste manual em andamento.

## Veredito

- [x] **PASS** — todos os critérios ✅, pronto para arquivar *(após Coder follow-up de 2026-06-14 que fechou o ❌ de lint)*
- [ ] **PARTIAL PASS** — apenas ⚠️, arquivar com gaps anotados
- [ ] ~~**FAIL** — um ❌ (frontend lint). Item único e trivial deve voltar ao Coder antes de arquivar.~~

> A avaliação semântica estava limpa (9/9, sem ❌) e todos os outros sensores verdes. O único bloqueador era a formatação Prettier de uma linha no smoke e2e — correção de 1 comando, sem tocar lógica. **Resolvido pelo Coder em 2026-06-14** (`prettier --write`; `npm run lint` e `npm run check` agora limpos, exit 0). Veredito final: **PASS**. As 2 notas ⚠️ permanecem como gaps de UX conhecidos fora de escopo (Cancelar/voltar apontando `/reservas`, Architect.md:114), não bloqueadores.
