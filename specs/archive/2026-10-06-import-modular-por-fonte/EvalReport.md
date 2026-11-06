# Eval Report: Importação modular por fonte (reavaliação)

> Fase 5, 2ª rodada (2026-10-06). Reavalia o estado do código após o commit `2cbb895`
> (correção dos findings 1, 2 e 4). Contexto novo, sem assumir nada do coder.
> Substitui o relatório da 1ª rodada (2026-10-05, FAIL).

## Sensores computacionais

Emulador via `firebase emulators:exec --project test-evinha` (nada de pé nas portas),
`EVINHA_REQUIRE_EMULATOR=1`, `go test -p 1 -cover -v ./...`. Portas 8080/9099/5173 livres no fim.

| Check | Resultado |
|-------|-----------|
| `go vet ./...` / `go build ./...` | ✅ limpo |
| Backend sob emulador, REQUIRE_EMULATOR=1 | ✅ todos os pacotes ok |
| `TestIntegration_*` | ✅ 380 `--- PASS`, 0 `SKIP`, 0 `FAIL` |
| Cobertura | ✅ importacao 84,3% · pessoas 87,0% · carga 83,7% · membros 89,7% · almoco 84,0% · pessoasmerge 86,5% · googlesheets 88,9% · ⚠️ atendimento 78,6% (≥70%) · `cmd/importar` 3,3% (era 0%) |
| Frontend / E2E / rules | n/a (fora do escopo) |

## Reconferência dos findings da rodada anterior

| # | Status | Evidência |
|---|--------|-----------|
| 1 (conferência em `--producao`) | ✅ RESOLVIDO | `runProducao` usa `montarExecucaoProducao` (`cmd/importar/main.go`), que recebe a `ConferenciaGravada` de `MontarOpcoesProducao` (agora devolve a conferência) e a põe em `OpcoesExecucao.Conferencia`. Além disso `Executar` recusa produção sem conferência (`executar.go:554`, depois do ramo `Simular`, então o ensaio não é afetado). Testes: `TestMontarExecucaoProducao_CarregaAConferencia`, `..._SemConferenciaLegivel_Recusa`, passando. |
| 2 (`ContatosDivergentes` fixo em 0) | ✅ RESOLVIDO | `AplicarDecisoes` calcula `Resolucao.Divergentes` (existente com contato preenchido e telefone almoço/atendimento fora dos phoneKeys conhecidos, só pessoaId + coordenada, sem valor). `Executar` popula `rel.ContatosDivergentes` e `PessoasStats.ContatosDivergentes`; o relatório lista por pessoaId/coordenada. `TestIntegration_Decisoes_AprovarLigaEContatoDivergenteEhRegistrado` confere relatório e `importacoes/{id}.pessoas.contatosDivergentes`; passa. |
| 3 (nome normalizado no relatório) | ➖ ACEITO pela dona | Importação é rara e exige conferência detalhada. Continua presente, não é regressão. |
| 4 (lacunas de teste) | ✅ RESOLVIDO | Existem e passam: `Trava_PerdaDePosseAbortaEscrita` (ponta a ponta, ladrão de trava real, `ErroExecucaoInterrompida`), `Executar_ProcedenciaAntesDosRegistros_E_PosseACada100`, `ValidarConferenciaLocal` (2 testes), `Decisoes_RecusarCriaPessoaNovaComDesafioRecalculado`, `Conferencia_ContagemDoModuloMudouRecusa`, fio de produção do CLI. |
| 5 e 7 | 5 ⏸ ADIADO (limitação conhecida); 7 trava presa ✅ CORRIGIDO | Barreira 5c adiada; divergências menores da conferência `.md` e resíduos de código seguem fora de escopo. Trava: recusa de produção antes de adquirir, falha pré-escrita libera (testado). |
| 6 (audit sem fonte/`execucaoId`) | ✅ CORRIGIDO | `PreencherContatoSeVazio(ctx, pr, id, contato, fonte, execucaoID)` grava na mesma transação o audit `"contato preenchido pela importação <fonte> (<execucaoId>)"` (§D11); `Executar` passa `opts.Fonte` e o `execucaoID` da trava. Teste de integração confere o texto do audit. Comentário de divergência removido. |
| 8 (Passo 24 manual) | ✅ VERIFICADO pela dona via spot checks | Verificação manual com credencial real do Sheets feita pela Liz. |

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ⚠️ | Barreira 5c ausente e divergências menores (findings 5 e 7, adiados) |
| COMPORTAMENTO | ✅ | `--producao` aplica decisões, Barreira 3b e desafio recalculado; contatos divergentes registrados |
| EDGE CASES | ✅ | "Catálogo muda entre ensaio e execução → recusa" e "contato divergente → registra por coordenada" agora cobertos |
| TESTS | ✅ | Lacunas do finding 4 fechadas |
| PADRÕES | ⚠️ | Nome normalizado no relatório (aceito); audit de preenchimento agora com fonte/`execucaoId` (finding 6 corrigido) |
| SEGURANÇA | ✅ | Divergentes sem valor de contato; produção exige conferência |
| CONFIG | ✅ | Sem env novas |
| NO EXTRAS | ✅ | |
| E2E | n/a | Sem frontend |

## Findings abertos

Nenhum ❌. Regressões: nenhuma encontrada (suíte inteira verde, 0 skips).

Observações:
- ✅ (corrigido, finding 7 — parte da trava presa) A recusa de produção sem conferência agora acontece ANTES de adquirir a trava (`recusarProducaoSemConferencia`, `executar.go`); falhas pré-escrita já liberavam a trava via `defer` e agora têm testes de integração (conferência obsoleta e desafio recusado → trava livre, sem `ErroExecucaoInterrompida`).
- Passo 24 (verificação manual com credencial real do Sheets) foi verificado pela dona via spot checks (finding 8). Nenhum teste automatizado cobre a leitura real do Sheets.

## Veredito

- [ ] PASS
- [x] **PARTIAL PASS**: sem ❌. Findings 1, 2, 4 e 6 resolvidos; 3 aceito; 8 verificado pela dona; 7 corrigido; 5 (Barreira 5c) adiado como limitação conhecida (⚠️). Pode arquivar, anotando os adiados.
- [ ] FAIL
