# Eval Report: Membros Anuais

> Fase 5 — Avaliação pós-implementação. Rodada após o sdd-codificador completar (2026-07-20).
> Avaliador sem acesso ao raciocínio do coder — contexto fresco (subagent sonnet, adversarial).

## Computational Sensors

| Check | Result |
|-------|--------|
| Backend vet (`go vet ./...`) | ✅ 0 erros |
| Backend tests (`go test -p 1 ./...`) | ✅ todos passam (incl. 12 integration `membros` sob emulador, rodados verbose para confirmar que não skiparam) |
| Backend coverage | ✅ `membros` 86.1% ≥ 80% (`pessoas` 82.6%; `admin` 79.0% — pré-existente, ver nota em COVERAGE) |
| Frontend lint (prettier + eslint) | ✅ 0 erros |
| Frontend check (svelte-check) | ✅ 600 arquivos, 0 erros, 0 warnings |
| Frontend build (vite + adapter-static) | ✅ limpo |
| Frontend tests (vitest) | ✅ 412/412 (incl. `membros.test.ts` 16, `UserRoleControl.test.ts` 4) |
| Frontend coverage | ➖ tooling de coverage não configurado no projeto (lacuna pré-existente, não introduzida pela feature) |
| E2E smoke do módulo (`membros.test.ts`) | ✅ 8/8 |
| E2E suíte completa (regressão) | ✅ 75/75 |

## Semantic Evaluation

| Criterion | Verdict | Detail |
|-----------|---------|--------|
| CONTRACT | ✅ | Todos os arquivos das tabelas do Architect existem e implementam o descrito. Contrato de API bate rota a rota (códigos, shapes, `omitempty` em `phone`/`endereco`). Guard do `PatchRoles` inclui `!membrosPresent` (Round 2 B1 fechado, com teste de regressão nomeado). `requireCatalogo` ampliado corretamente (Round 1 B1). |
| BEHAVIOUR | ✅ | Todos os bullets do "Comportamento" do Analyst presentes no código, incl. status derivado na leitura (`toView`), voluntario cria/renova mas não edita/exclui nem vê campos restritos, card no hub gated por `u.roles?.membros`. |
| EDGE CASES | ⚠️ | Toda linha da tabela de edge cases está **implementada** (verificado por leitura direta da lógica); as lacunas são de **cobertura de teste** dos edge cases — ver Findings 1, 3, 4. |
| TESTS | ⚠️ | Base forte (unit + httptest + 12 integration + e2e), mas 5 lacunas específicas — ver Findings 1–6. Destaque: caso "valor inválido em `roles.membros`" reivindicado no Passo 9 do tasks.md e **não existe** nos testes do admin. |
| PATTERNS | ✅ | Gates antes de I/O em todo método; mutação + audit no mesmo batch/tx em todos os caminhos (AD-002); `json.RawMessage` correto no PATCH; runes Svelte 5; `if (browser)` no guard; sem `onSnapshot`/store novo (AD-038); defesa em profundidade por presença de campo no detalhe; pt-BR em toda string. Desvio menor no fold JS — Finding 7. |
| COVERAGE | ✅ | `membros` 86.1% ≥ 80%, sem exclusão artificial (único skip é o gate padrão de emulador, AD-008). `admin` 79.0% é estado pré-existente do pacote, não regressão da feature. Frontend sem tooling de coverage (pré-existente). |
| NO EXTRAS | ✅ | File list do commit bate exatamente com as tabelas do Architect (39 arquivos). Sem endpoint extra, sem mapa genérico de preferências (YAGNI §11 respeitado). |

## Findings

Nenhum ❌. Sete ⚠️ — todos lacunas de teste/verificação sobre comportamento que, por inspeção direta do código, está corretamente implementado:

1. **[EDGE CASES + TESTS]** Omissão de campos para voluntario não exercitada na camada Go fim-a-fim: nenhum teste chama `CreateMembro`/`ListMembros`/`GetMembro`/`RegistrarRenovacao` com papel voluntario assertando `Phone`/`Endereco == nil` na view retornada — só o unit puro de `toView` (`backend/internal/membros/service_test.go:233-244`). O Architect (§Riscos 2) nomeou exatamente esse par unit+integration como o gate do risco central da feature. Mitigado no browser por `frontend/e2e/membros.test.ts:186-234`.
2. **[TESTS]** Valor inválido em `roles.membros` (ex.: `"presidente"` → 400) sem nenhum teste em `backend/internal/admin/*_test.go`, apesar do Passo 9 do tasks.md reivindicar "valor válido/inválido". O caso análogo de delegador fora de escopo existe (`service_test.go:72-79`); o de validação de valor, não.
3. **[EDGE CASES + TESTS]** PATCH no-op (nenhum campo presente → 200 com doc atual, `backend/internal/membros/service.go:578-581`) sem cobertura em lugar nenhum do pacote.
4. **[EDGE CASES + TESTS]** `UpdateMembro`/`DeleteMembro` com membro inexistente → 404 não testados (só `GetMembro` e `RegistrarRenovacao` têm o caso, `membros_integration_test.go:377,386`).
5. **[TESTS]** `handler_test.go` sem happy-path HTTP 200/204 para `GET /`, `GET /{id}`, `POST /{id}/renovacoes`, `PATCH /{id}`, `DELETE /{id}` — o único positivo é o 201 do create; o resto do arquivo é 403/400/malformed. Os caminhos de sucesso estão verificados só via chamadas diretas de service nos integration.
6. **[TESTS]** Branch de erro `"valor inválido para endereco"` do `parseNullableField` (`backend/internal/membros/service.go:557`) sem teste.
7. **[PATTERNS, menor]** `foldNome` em `frontend/src/lib/membros.ts:12` usa `\p{Diacritic}`; o `foldName` Go usa NFD + drop de `\p{Mn}`. As propriedades não são idênticas no caso Unicode geral (convergem para os casos pt-BR testados: ç/ã/é/ü). O Architect pediu "casar o comportamento" — vale um follow-up se o fold for reusado fora do script latino.

## Resolução (2026-07-23)

Lacunas de teste dos Findings 1, 3, 4, 5, 6 fechadas. 14 testes novos, todos exercitados sob o emulador (verbose, sem skip). Cobertura de `membros` subiu de 86.1% → **91.8%**. Suíte backend completa verde, zero regressão.

- **Finding 1** — `TestIntegration_Voluntario_OmiteCamposRestritosFimAFim` cobre Create/List/Get/RegistrarRenovacao como voluntario assertando `Phone`/`Endereco == nil` na view, com secretario semeando o endereço (o par unit+integration que o Architect §Riscos 2 nomeou).
- **Finding 2** — **falso-positivo do eval**: `TestPatchRoles_AdminInvalidMembrosValue` (`admin/service_test.go:141`, `"presidente"` → 400) já existia no mesmo commit `e5d392c`. Nenhum teste novo necessário.
- **Finding 3** — `TestIntegration_UpdateMembro_NoOp_RetornaDocAtualSemAudit`: PATCH sem campos → 200 com doc atual e **0 audit** (valida o early-return antes do batch).
- **Finding 4** — `TestIntegration_UpdateMembro_NotFound_Returns404` + `TestIntegration_DeleteMembro_NotFound_Returns404`.
- **Finding 5** — happy-path HTTP para `GET /`, `GET /{id}`, `POST /{id}/renovacoes`, `PATCH /{id}`, `DELETE /{id}` (200/200/200/200/204) via router autenticado + emulador.
- **Finding 6** — `TestParseNullableField_*` (ausente/null/valor/tipo inválido) + `TestUpdateMembro_EnderecoInvalido_Returns400` (branch "valor inválido para endereco").
- **Finding 7** — não é lacuna de teste; segue como follow-up de comportamento (`foldNome` JS vs `foldName` Go) caso o fold seja reusado fora do script latino.

## Verdict

- [x] **PASS** — lacunas de teste (Findings 1,3,4,5,6) fechadas; Finding 2 era falso-positivo; só resta o follow-up menor do Finding 7. Arquivável.
- [ ] **PARTIAL PASS** — só ⚠️ warnings, sem blocker; arquivável com as lacunas anotadas
- [ ] **FAIL** — one or more ❌, specific items must go back to coder
