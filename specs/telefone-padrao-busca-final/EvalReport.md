# Eval Report: Telefone padronizado e busca pelos últimos dígitos

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador (commit `b1a70c9`).
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco. Revisão semântica por subagente sonnet em contexto fresco + checagens próprias.
> Data: 2026-11-28.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (go vet) | ✅ 0 erros |
| Backend tests **sob emulador** (stack viva reusada, `EVINHA_REQUIRE_EMULATOR=1`, `-p 1 -count=1 -v -cover`) | ✅ 13/13 pacotes ok, 0 FAIL |
| Integration tests (`TestIntegration_*` efetivamente `--- PASS`, não SKIP) | ✅ 411 `--- PASS: TestIntegration*`, 0 `--- SKIP` (incl. `InspecionarAtor_TresCasosSemEscrever`, `TravaEmAndamento`, `Ator_PessoaAntigaComControle_EhReusadaERenomeadaUmaVez`, `Ator_SemControle_AdotaLegado…`, `Membro_Telefone_GravadoENormalizado`, `Telefone_FormatadoVoluntarioNuncaRecebe`) |
| Backend coverage (com emulador, por pacote tocado) | ✅ pessoas 89.7%, pessoasmerge 86.6%, membros 89.7%, migracaocontatos 81.2%, importacao 84.4%, carga 85.0% · ⚠️ `cmd/migrar-contatos` 64.7% (E4) |
| Frontend lint | ✅ 0 erros (prettier + eslint) |
| Frontend svelte-check | ✅ 0 erros, 0 warnings (757 arquivos) |
| Frontend build | ✅ limpo (adapter-static) |
| Frontend tests (vitest) | ✅ 963/963 (74 arquivos); coverage `src/lib` 89% linhas / 94.5% branches / 85% funções |
| E2E Playwright (smoke de submit da feature, sob just all) | ✅ 216/216 na 2ª execução completa (ver E5 sobre a 1ª) |
| Firestore rules (carregam no emulator) | ✅ sem mudança (Architect: nenhuma coleção nova, nenhum índice) |
| Gate de grep do passo 56 (`DerivarChavesContato|searchPessoasBy*|SearchBy*|pessoas?(nome|contato)=`) | ✅ vazio |

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os arquivos de "criar"/"modificar" existem e batem: `DerivarContato` struct única, `DerivarChavesContato`/`SearchByNome`/`SearchByContato` removidos, `snapToPessoa` local de `pessoasmerge` lê `phoneKeyRev` (R1-W1), helper único `ehNomeAtorSintetico` em `ator.go` e `catalogo.go` (R1-B1), `InspecionarAtor`/`TravaEmAndamento` exportados, AD-079 no STATE. |
| COMPORTAMENTO | ✅ | Gravação E.164 no service em todos os caminhos; exibição formatada nas superfícies listadas; busca pelo final; omnibar; filtros client-side; migração. Ver E1 (aceito). |
| EDGE CASES | ✅ | Tabela do Analyst coberta (`+1 416 555`, `1 416 555 1234`, `123`, `+1 416`, `maria` união dedup, `Maria Silva`, criar com contato → nome obrigatório, passo de criação persiste, voluntário não casa por telefone de filiação, migração idempotente/interrompida). |
| TESTS | ⚠️ | Passo 6 promete teste de service sem emulador + `handler_test` do contrato de `telefone` em `membros`; só há integração (E2). |
| PADRÕES | ✅ | Normalização no service; `requireCatalogo` antes de I/O; mutação + audit no mesmo `tx` na migração (`tx.Update` caminhos explícitos + `tx.Create` do audit); renome do ator via `UpdatePessoa` (atômico). Comentários com símbolos inexistentes (E3). |
| SEGURANÇA | ✅ | Sem rota nova; `?q=` vazio → 400 pt-BR; `phoneKeyRev` `json:"-"`; relatório só contagens/ids (teste `TestRelatorio_NaoContemValorDeContato`); dry-run nunca chama `ResolverAtor`; barreiras de produção com teste por barreira; `--aplicar` aborta com trava ativa. |
| CONFIG | ✅ | Sem env var nova; `just migrar-contatos` herda os `export` de emulador do topo do justfile; nuvem/produção só no runbook. |
| NO EXTRAS | ✅ | `PessoaPickerHarness.svelte` não estava listado, mas é scaffolding só de teste (E6, aceito). |
| E2E | ✅ | `telefone-padrao-busca-final.test.ts`: caminho 2 cria pela omnibar, confere blur formatado e reencontra pelo final `7392` (prova gravação E.164 + `phoneKeyRev`); caminho 5 registra encaixe pela UI; cleanup com Bearer owner antes/depois; roles existentes em `users.ts`. 17 smokes migrados para `picker.ts`. |

## Findings

- **E1 — COMPORTAMENTO (⚠️):** Analyst §Exibição diz "Quando a pessoa sai de um campo de contato que contém um telefone canonizável, o campo deve passar a mostrar a forma formatada". Só o campo Contato do modo criação do `PessoaPicker` faz isso (`frontend/src/lib/components/pessoas/PessoaPicker.svelte:334`, `onblur={onContatoCriacaoBlur}`). Os campos de edição `editContact` (`routes/(app)/membros/pessoas/+page.svelte`), `editIdentContact` (`routes/(app)/atendimento/agendamentos/+page.svelte`) e `correcaoTelefone` (`VinculoPessoaControl.svelte`) abrem formatados, mas não reformatam ao sair.
- **E2 — TESTS (⚠️):** `tasks.md` passo 6 pede "testes de service sem emulador para a função de normalização no payload + handler_test do contrato (`telefone` volta E.164)". O commit não acrescenta nenhum teste de unidade em `backend/internal/membros/` (em `service_test.go` só mudou um comentário, `:343`). A normalização em `membros/service.go:396` (`CreateMembro`) e `:686` (`UpdateMembro`) só é exercida em `membros_integration_test.go`.
- **E3 — PADRÕES (⚠️, higiene):** comentários apontam para funções que não existem:
  - `backend/internal/pessoas/service.go:572`: "BuscaPorNome (:306) e SearchByTelefone (:340)". As irmãs reais são `buscarPorNome` (`:424`) e `SearchOmnibar` (`:488`), e os números de linha também estão errados.
  - `backend/internal/pessoas/contato.go:196`: "BuscaPorContato, Passo 8". O nome real é `buscarContato`.
  - O passo 55c pede atualizar os comentários que citam símbolos antigos. Esses nomes escaparam do grep porque foram trocados por nomes que também não existem. Os nomes de teste `TestIntegration_BuscaPor*` e `TestBuscaPorContato_*` descrevem comportamento e ficam como estão.
- **E4 — TESTS (⚠️):** `cmd/migrar-contatos` tem 64.7% de cobertura, abaixo de 70%. Sem cobertura ficam `main` (0%) e os ramos `--nuvem`/`--producao` de `run`/`abrirDestino`/`destino`, que abrem cliente de nuvem real.
- **E5 — E2E (⚠️, infra):** a 1ª execução completa do `just e2e` deu 214/216. As duas falhas foram `atendimento.test.ts:147` e `:198`, em `getByText("Ninguém marcado para hoje")` com timeout de 5s. Essa execução rodou em paralelo com o `vitest --coverage` do avaliador. Nas reexecuções sem contenção, o arquivo sozinho deu 18/18, a sequência `af-atendente`…`atendimento` deu 54/54 e a suíte completa deu 216/216.
- **E6 — NO EXTRAS (⚠️):** `frontend/src/lib/components/pessoas/PessoaPickerHarness.svelte` não aparece em "Arquivos a criar". É um harness usado só por `PessoaPicker.test.ts` para escrever as props por fora, o que cobre o risco R2 (reset/prefill do pai).
- **Observação, sem ID:** "Criar pessoa" aparece também quando há sugestões na lista (`PessoaPicker.svelte` ~`:373`), igual ao picker anterior. O Analyst diz quando oferecer, não proíbe oferecer além disso, então não é regressão.

## Triagem

| ID | Critério | Finding | Decisão |
|----|----------|---------|---------|
| E1 | COMPORTAMENTO | blur formata só no picker | **aceitar**: o `Delta.md` delimita a frase do Analyst ("**`PessoaPicker`**, saída do campo de contato com telefone canonizável → mostra E.164 puro → mostra a forma formatada"), e o "(hoje mostra o E.164 puro)" do Analyst só descreve o picker. Architect D6 idem. Os campos de edição iniciam formatados (D7) e o backend normaliza. Não é divergência de spec. |
| E2 | TESTS | passo 6 sem teste de unidade/handler em `membros` | **corrigir**: teste prometido no tasks.md e marcado `[x]`. |
| E3 | PADRÕES | comentários citam símbolos inexistentes | **corrigir**: barato, e o passo 55c pedia exatamente isso. |
| E4 | TESTS | `cmd/migrar-contatos` 64.7% | **aceitar**: binário fino. O que falta cobrir é `main()` e a abertura de cliente de nuvem/produção real, que não roda em teste. A lógica fica em `migracaocontatos` (81.2%) e `carga` (85.0%, teste por barreira). O precedente é `cmd/importar`, com 3.3%. Não rebaixa padrão: não há threshold de backend por pacote `cmd/`. |
| E5 | E2E | flake sob contenção de CPU na 1ª execução | **aceitar**: não reproduz em três reexecuções, e o produto não muda nada em `atendimento.test.ts:147-202` além do helper do picker, que passou. Foi infra do próprio avaliador, que rodou coverage em paralelo. |
| E6 | NO EXTRAS | `PessoaPickerHarness.svelte` não listado | **aceitar**: scaffolding de teste, sem comportamento de produto, a serviço do R2 que o Architect pedia testar. |

## Escolhidos para a rodada de correção

Uma sessão fresca do `sdd-codificador` deve corrigir **só** estes:

1. **E2:** acrescentar em `backend/internal/membros/` os testes prometidos no passo 6:
   - teste de service **sem emulador** cobrindo a normalização de `telefone` no payload de `CreateMembro`/`UpdateMembro` (`service.go:396`, `:686`): canonizável → E.164; não canonizável → trim; `null`/vazio → `""`. Se a forma de testar sem emulador exigir extrair um helper puro, extrair o mínimo;
   - um teste `httptest` do contrato (`telefone` volta E.164 na resposta para secretário), no padrão do `handler_test.go` do pacote, se houver; senão, registrar no comentário do teste por que a integração `TestIntegration_Membro_Telefone_GravadoENormalizado` cobre o contrato.
2. **E3:** corrigir os comentários:
   - `backend/internal/pessoas/service.go:572`: citar as irmãs reais (`buscarPorNome`/`SearchOmnibar`), sem número de linha;
   - `backend/internal/pessoas/contato.go:196`: `BuscaPorContato, Passo 8` → `buscarContato`.

Gate depois da correção: `just vet` + `just test` sob emulador (sem SKIP). Depois, `sdd-avaliador` de novo.

## Veredito

- [ ] **PASS**
- [x] **PARTIAL PASS**, com 2 itens a corrigir (E2, E3). Não arquivado. E1, E4, E5 e E6 foram aceitos com motivo.
- [ ] **FAIL**

**Push:** não elegível. O veredito não é PASS completo, e o *Baseline git* do Analyst registra o estado de sync "à frente (2 commits)", não "em sync".
