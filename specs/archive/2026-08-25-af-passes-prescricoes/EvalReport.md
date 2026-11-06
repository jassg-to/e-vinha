# Eval Report: af-passes-prescricoes (+ catalogo-pessoas-passes)

> Fase 5 — Avaliação pós-implementação. Rodada em 2026-08-25, após `sdd-codificador`
> fechar 48/48 passos (commits `12e2f07`, `bd59b8c`, `7863d74`).
> Avaliador com contexto fresco, sem acesso ao raciocínio do Coder. Sensores
> re-executados pelo avaliador — nenhum resultado aceito por relato.

## Sensores computacionais

Stack encontrada **vazia** (portas 8080/9099/5173/8081 livres): usado o fallback
`emulators:exec` para o backend e `just e2e-ci` (self-contained) para o E2E — nenhuma
stack alheia derrubada.

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`, sob emulador) | ✅ 0 erros |
| Backend tests sob emulador (`emulators:exec` + `go test -p 1 -v -cover ./...`) | ✅ 0 falhas, exit 0 |
| Integration tests (`TestIntegration_*` efetivamente `--- PASS`, não SKIP) | ✅ **310 `--- PASS`, 0 `--- SKIP`** |
| Backend coverage (pacotes tocados) | ✅ `atendimento` 75.9% · `pessoasmerge` 86.5% (≥70%) |
| Frontend lint | ✅ 0 erros |
| Frontend svelte-check | ✅ 0 erros |
| Frontend build | ✅ limpo |
| Frontend tests (vitest) | ✅ 54 arquivos / **598 testes** passaram |
| E2E Playwright (`just e2e-ci`) | ✅ **128/128 passaram** (2.1m), incluindo os 4 happy-paths de submit de `passes.test.ts` |
| Firestore rules | ✅ **sem mudança** (A3/Q5 prometiam zero) — carregam no emulador do `e2e-ci` |
| Firestore indexes | ✅ **zero menção** a `passes`/`prescricoes` (A3 cumprido; o `+8` no arquivo é da spec irmã `servicosMensais`) |

Os 4 happy-paths do `passes.test.ts` exercitam mutação real (não só navegação):
avulso pela porta (`233`), prescrever→progredir→concluir (`272`),
excluir→reverter pelo histórico (`331`), ação ausente para não-voluntário (`386`).

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Os **19** arquivos de §Arquivos a criar existem e implementam o descrito; as 7 rotas do contrato estão montadas; shapes de wire conferem com §Formas de `Prescricao` e `Passe` |
| COMPORTAMENTO | ⚠️ | Um comportamento do `Analyst.md` §Comportamento não está no código — **F1** (gate de duplo registro na entrada de prescrição) |
| EDGE CASES | ⚠️ | 27 dos 28 cenários cobertos; a reversão de PSS-014 é mais larga que a BR — **F2** |
| TESTS | ✅ | Unit sem emulador (`nil` client / funções puras exportadas), integration em `*_integration_test.go` separado, ramos de erro cobertos; a asserção de PSS-008 que fecha o R3b existe (`pessoasmerge/passes_integration_test.go:277`) |
| PADRÕES | ✅ | handler/service/types; permissão (`requireAtendimento`) antes de qualquer I/O; 4 `RunTransaction` com audit no mesmo commit; contador lido-e-escrito, nunca `firestore.Increment`; leituras antes de escritas; sem `goto` reativo novo (nenhum `if (browser)` entra em jogo, como A11 previa) |
| SEGURANÇA | ✅ | As 7 rotas dentro do `r.Group` com `RequirePrincipal()` (`handler.go:26-42`); ator sempre de `pessoas.PrincipalFromContext`, nunca do body (`CreatePrescricaoPayload` não tem campo `pessoaId`, de propósito); body validado; `firestore.rules` intocado com default deny-all correto para as coleções novas; sem token/credencial em log |
| CONFIG | ✅ | Nenhuma env var nova (nada a acrescentar em `.env.example` nem em secrets); vars de emulador cobertas por `just api`/`just test` |
| NO EXTRAS | ✅ | Nada fora do spec nos arquivos da #9. Os arquivos da spec irmã `af-servicos-mensais` interleaved nos commits são esperados (index compartilhado de sessão anterior) e não contradizem `Analyst.md`/`Architect.md` da #9 |
| E2E | ✅ | Matriz de acesso (4 papéis × 3 rotas) + os 4 happy-paths do `Architect.md`, idempotentes, com submit real e asserção sobre estado pós-mutação |

## Findings

### F1 — ✅ RESOLVIDO (2026-08-25) — a ação "Recebeu passe" **não** some da entrada de prescrição quando a pessoa já recebeu passe no dia

**Decisão da dona: Analyst vence.** O gate de `checkin.ts` (`acoesDoItem`, caso `"prescricao"`) passou a ser `item.prescricao.status === "ativo" && !item.recebeuPasseHoje` — simétrico ao gate de agendamento. `checkin.test.ts` e `CheckinPasseCard.test.ts` foram ajustados para o novo comportamento. O happy-path 2 de `frontend/e2e/passes.test.ts` (que projetava dois cliques em "Recebeu passe" no mesmo dia) foi reescrito: o primeiro passe entra pela lista, o segundo (que progride a série de 1 para 2 e a conclui) entra pelo fluxo avulso ("Nova pessoa para passe", que vincula automaticamente à série ativa da pessoa por R1-B5) — sem inventar caminho novo. O happy-path 3 (excluir pelo histórico) também foi ajustado: com um dos dois passes do dia ainda restando, `recebeuPasseHoje` continua `true` e "Recebeu passe" continua escondido (comportamento correto sob o gate simétrico). Todos os testes (backend, frontend, e2e) verdes.

<details>
<summary>Achado original (Fase 5, antes da resolução)</summary>

**Arquivo:** `frontend/src/lib/checkin.ts:78` (travado pelo teste `frontend/src/lib/checkin.test.ts:239`)

```ts
podeReceberPasse: item.prescricao.status === "ativo",
```

O `Analyst.md` enuncia a regra **três vezes**, sempre igual:

- §Comportamento, "Passe — registro", último bullet: *"Quando a pessoa já recebeu um passe na data da lista, o sistema deve indicar isso em **todas** as entradas dela na lista e **não deve oferecer novamente a ação de registrar passe** (a API não bloqueia; a proteção contra duplo registro é da UI)"*
- §Edge cases, 1ª linha: *"Registrado o passe por qualquer uma delas, **ambas** passam a indicar 'já recebeu passe hoje' e **a ação some das duas**"*
- §Questões resolvidas, "Duas linhas para quem tem agendamento e prescrição": *"A proteção é de UI: registrado o passe do dia, todas as entradas da pessoa mostram 'já recebeu hoje' e a ação some"*

Hoje o comportamento é **assimétrico**: a entrada de `agendamento` esconde a ação
(`checkin.ts:63`, `podeReceberPasse: !item.recebeuPasseHoje`) e a entrada de
`prescricao` da mesma pessoa continua oferecendo. É exatamente o cenário da 1ª linha
da tabela de edge cases (pessoa com agendamento **e** prescrição ativa), onde a spec
pede que a ação suma **das duas**.

**Isto não é descuido do Coder — é contradição interna do próprio spec, e o Coder
escolheu um lado.** O `Architect.md` §Happy-paths críticos, fluxo 2 (linha 332),
projeta o smoke e2e assim:

> prescrever total 2 → ir a `/atendimento/recepcao` → a prescrição aparece com progresso `0 de 2` → "Recebeu passe" → progresso `1 de 2` → "Recebeu passe" **de novo** → a entrada some da lista

Registrar dois passes **no mesmo dia** pela lista é impossível sob a regra do
`Analyst.md`. As duas rodadas do harden não pegaram o conflito; o Coder o encontrou
ao rodar o smoke contra o app real (Passo 36) e resolveu a favor do `Architect.md`,
documentando a escolha em comentário (`checkin.ts:69-77`).

**Nenhuma BR é violada** — nenhuma de PSS-001..019 manda esconder a ação; a regra vive
só no `Analyst.md`, e a própria spec declara que a API não bloqueia (decisão mantida e
correta no backend). Não há corrupção de dado, e o caminho de correção
("Excluir passe de hoje", PSS-013) permanece alcançável nas duas entradas.

**Decisão que sobra para a dona:** a sessão real é semanal, então dois passes na mesma
data é artefato de teste, não fluxo de porta. Se a regra do `Analyst.md` vencer, o gate
volta a `!item.recebeuPasseHoje` e o happy-path 2 do e2e precisa ser reprojetado
(duas datas, ou progressão via API); se o `Architect.md` vencer, o bullet do
`Analyst.md` e a 1ª linha da tabela de edge cases precisam ser reescritos.

</details>

### F2 — ✅ RESOLVIDO (2026-08-25) — a reversão de PSS-014 não confere se o passe excluído era o que fechou a série

**Decisão da dona:** a reversão só reabre a prescrição se ela for a **mais recente** (a vigente) da pessoa — nenhuma prescrição criada depois dela, mesmo já cancelada, pode existir. `ExcluirPasse` (`backend/internal/atendimento/passe_service.go`) ganhou o helper `PrescricaoFoiSobrepostaPorMaisRecente` e um novo ramo no `switch` que checa isso ANTES de reverter, mantendo intacto o guard A8 (outra série `ativo`) que já existia. `docs/business-rules/atendimento-fraterno/passes-e-prescricoes.md` (`BR-AF-PSS-014`) ganhou um parágrafo de refinamento documentando a regra, no mesmo idioma do parágrafo do A8. Novo teste de integração `TestIntegration_ExcluirPasse_ReversaoSuprimidaQuandoSobrepostaPorSerieCancelada` cobre a sequência exata dos 4 passos (A forçada a `concluida` por B via PSS-007, B cancelada, exclui passe de A, assert A permanece `concluida`); os dois testes existentes (caso comum reabre, A8 suprime com sucessora ainda ativa) continuam verdes sem alteração de asserção.

<details>
<summary>Achado original (Fase 5, antes da resolução)</summary>

**Arquivo:** `backend/internal/atendimento/passe_service.go:373`

```go
if presc.Status == PrescricaoStatusConcluida {
```

`BR-AF-PSS-014`, 3º bullet (`docs/business-rules/atendimento-fraterno/passes-e-prescricoes.md:89`):

> Se a prescrição estava `concluida` **e o passe excluído era o que havia completado a série**, reverter `status` para `ativo`

A condição implementada é só "estava `concluida`" (mais o guard correto do A8, que
suprime a reversão quando já existe outra série `ativo`). Falta a segunda metade —
que o passe excluído tenha sido o completador, verificável com os dados já em mãos
(`presc.PassesRecebidos == presc.TotalPrescrito`).

**Sequência que produz estado errado:**

1. Série A: `totalPrescrito 5`, `passesRecebidos 2`, `ativo`
2. O atendente prescreve a série B → A vira `concluida` com 2 de 5 (PSS-007); B nasce `ativo`
3. B é cancelada (PSS-018) → a pessoa fica sem série `ativo`
4. A Recepção exclui um passe de A → o guard do A8 não dispara (não há outra ativa) e **A ressuscita para `ativo` com 1 de 5**

A série A foi encerrada deliberadamente por ter sido substituída, nunca foi completada,
e volta a aparecer na lista de check-in. Pela BR ela deveria permanecer `concluida`,
com o contador corrigido.

**Alcance:** exige 4 passos, incluindo um cancelamento. O caso comum (o passe excluído
**era** o completador) funciona e está coberto por
`TestIntegration_ExcluirPasse_ReverteConcluidaParaAtiva`; a supressão do A8 está coberta
por `TestIntegration_ExcluirPasse_ReversaoSuprimidaComOutraSerieAtiva`. O cenário acima
não tem teste. Correção é local a esta transação e reversível pela UI (cancelar A).

</details>

### Verificações que passaram e mereciam dúvida

Registradas porque o `Architect.md` as marcou como risco ou pendência aberta:

- **Gate de resíduo do `MergePessoasPanel`** (pendência explícita da nota A9, "a resolver quando o Passo 35 acontecer"): **resolvido** — o `{#if}` de `MergePessoasPanel.svelte:428` enumera as **nove** classes, incluindo `prescricoes` e `passes`. *(Nota lateral, fora do escopo da #9: o 10º campo `inscricoesServicoMensal`, da spec irmã, ainda não está nesse gate — dívida da #10, não desta.)*
- **Teto de 500 escritas (R2-BC)**: `contarOperacoes`/`contarOperacoesRodada` foram refatorados pela spec paralela para contar **documentos distintos** (`len(plano)`), ficando agnósticos a classe — e as escritas do ramo de consolidação (`prescUpdates` + `passesExtra`) entram no plano via `mesclarPlano` **antes** do `checkOperacaoTeto` (`pessoasmerge/service.go:836,856`). O risco previsto não se materializou.
- **Dedupe "um documento em duas classes" (A5, correção pós-R2-BB)**: um passe da série absorvida recebe `pessoaId` (entrada uniforme) e `prescricaoId` (ramo de consolidação) num **único** `tx.Update` multi-campo, via `mesclarPlano`.
- **R2 (a tabela de descritores cumpre o contrato?)**: cumpre — `passes` entrou como **uma** linha em `classesUniformes` (`pessoasmerge/service.go:254-268`), e `prescricoes` ganhou ramo próprio (`consolidarPrescricoes`), exatamente como A9 previu. Nenhum dos oito lugares precisou de edição manual.
- **A7 (assimetria de tombstone)**: `RegistrarPasse`/`FormaPessoa` **rejeita** com o texto literal reusado ("esta pessoa foi mesclada com outra; busque novamente"); `CriarPrescricao` e `FormaAgendamento` **resolvem** a cadeia. Os dois lados se citam em comentário, como o eval da P10 exigiu.
- **PSS-016 (confirmação explícita, nunca automática)**: `PrescreverPassesForm.svelte:33` — `vincularAvulso` nasce `false` mesmo com `contexto.passeAvulsoHoje` preenchido.
- **R5 (concorrência de PSS-007)**: coberto por `TestIntegration_CriarPrescricao_ConcorrenciaNuncaProduzDuasAtivas`, que exercita as duas transações em vez de assumir.
- **A4 (`ultimoPasseEm` como data)**: divergência documentada em comentário do tipo (`passes_types.go:61-69`), na BR reescrita (PSS-012) e na nota consolidada do `docs/design.md`.
- **Docs**: `passes-e-prescricoes.md` (PSS-002/005/010/012/014/019 reescritos + notas do harden), `agendamentos.md` (AGD-021 fecha), `controle-de-acesso.md` (BR-ACL-019, sete→nove classes), `docs/design.md` (nota consolidada de 5 divergências após o bloco `PasseSessao`), jornadas de Recepção e Atendente com `status: atendida`, `ROADMAP.md` sem #9 e sem P3 na tabela (só a #10 permanece).

> Observação menor sobre `docs/design.md`: os blocos ASCII de `PrescricaoPasse`/`PasseSessao`
> continuam com `ultimoPasseEm: timestamp` e `concluido`, e são corrigidos pela nota logo
> abaixo em vez de reescritos in-place. É leitura fiel do histórico (o esboço original + o
> que a implementação decidiu), não engano — mas exige ler os dois blocos juntos.

## Veredito

- [ ] **PASS**
- [x] **PARTIAL PASS** — sem falhas; 2 achados residuais documentados (F1, F2)
- [ ] **FAIL**

Todos os sensores computacionais verdes e re-executados pelo avaliador. Nenhum ❌:
não há arquivo faltando, BR ausente, transação quebrada, rota desprotegida nem
regressão de teste. Os dois achados são ⚠️ — F1 é uma **contradição interna do spec**
que precisa da decisão da dona antes de virar código, e F2 é um guard mais largo que
a letra de uma BR, alcançável só por uma sequência de 4 passos.

**Arquivar é seguro**, com F1 e F2 registrados em `specs/STATE.md` como follow-ups.

---

## Follow-up (2026-08-25) — F1 e F2 fechados

Ambos os achados residuais foram implementados no mesmo dia do arquivamento, com decisão
já tomada pela dona (não uma nova rodada de avaliação): **F1 — Analyst vence** (gate
simétrico); **F2 — só a prescrição mais recente da pessoa reabre**. Ver as seções ✅
RESOLVIDO acima para o detalhe de cada um. `just be`, `just web` e `just e2e-ci` verdes
após a mudança, sob emulador: backend **812 `--- PASS`, 0 `SKIP`, 0 `FAIL`** (inclui o
teste de integração novo de F2, `TestIntegration_ExcluirPasse_ReversaoSuprimidaQuandoSobrepostaPorSerieCancelada`);
frontend 598 vitest; e2e **134/134** via `just e2e-ci`, incl. `passes.test.ts` reescrito
(happy-path 2 progride via fluxo avulso, happy-path 3 ajustado ao gate simétrico).
Commit: `5826b9c`.

## Follow-up (2026-08-25) — `GatePodePrescrever` canonicalizado (achado F2 da Fase 5 da #10)

A Fase 5 (`sdd-avaliador`, contexto fresco) sobre a spec irmã **#10** (`af-servicos-mensais`)
apontou, no seu próprio `EvalReport.md` (F2), que o gate de procedência de SVC-009
(`inscricao_service.go:97`) comparava o voluntário efetivo **cru**, divergindo do gate de
trava e do gancho AGD-009 (que canonicalizam). O mesmo achado apontou `GatePodePrescrever`
(`prescricao_service.go:179`, desta spec) como a mesma comparação crua, deliberadamente
alinhada na época — a inconsistência era entre **quatro** gates irmãos, não dois.

**Decisão da dona, 2026-08-25: canonicalizado sempre.** `GatePodePrescrever` permanece PURA
(sem leitura à Firestore) — os dois call sites (`ContextoParaPrescrever` e `CriarPrescricao`)
agora resolvem `ActualVolunteerPessoaID` via `pessoas.ResolveChainSoft` numa cópia local do
`Agendamento` antes de invocar o gate, mesmo padrão do `service.go:856`. Cobertura nova:
`TestIntegration_CriarPrescricao_AtendenteMescladaContinuaProcedencia`
(`passes_integration_test.go`), cobrindo `ContextoParaPrescrever` e `CriarPrescricao`.
Suíte completa re-executada sob emulador, 0 FAIL. Detalhe completo no `EvalReport.md` da
`af-servicos-mensais` (F2). Commit: `e0a0cf5`.
