# Eval Report: Limite de 2 por slot do AF vira aviso

> Fase 5 — avaliação pós-implementação (2026-10-06). Rodou depois do sdd-coder, sobre o commit 216f0ac
> (HEAD atual 2cbb895, que traz só o fix do import-modular por cima).
> Avaliador de contexto fresco: o `status.json` do coder não foi tomado como prova. Tudo abaixo foi
> reconferido no código e nos sensores.

## Sensores computacionais

Stack compartilhada estava fora do ar (portas livres). Backend rodou via `firebase emulators:exec`
(mesmo comando de `just test-emu`), que sobe e derruba o próprio emulador. Portas conferidas livres no fim.

| Check | Resultado |
|-------|-----------|
| `go vet ./...` (`just vet`) | ✅ limpo |
| `go build ./...` | ✅ rc=0 |
| `just test-emu` (suíte inteira, `-p 1`) | ✅ todos os pacotes ok |
| Integration de agendamento sob emulador (`EVINHA_REQUIRE_EMULATOR=1`, `-v`) | ✅ `CreateAgendamento_TerceiroEQuartoNoMesmoSlot_Aceita`, `UpdateAgendamento_MoverParaSlotComDois_Aceita`, `..._NotasNumSlotComDois_Aceita`, `..._ReativarNumSlotComDois_Aceita`, `Executar_AF_SlotComTresOuMais_SemRecusaNemAvisoDeOcupacao` — todos `--- PASS`, nenhum SKIP |
| Cobertura backend (com emulador) | ✅ atendimento 78,6% · importacao 84,3% |
| Frontend lint (prettier + eslint) | ✅ limpo |
| Frontend `svelte-check` | ✅ 0 erros, 0 warnings (644 arquivos) |
| Frontend build | ✅ limpo |
| Vitest | ✅ 690/690 (57 arquivos), inclui `ocupacaoSlot.test.ts` |
| E2E Playwright | ⚠️ não re-rodado (custo alto: sobe a stack toda). O relato do coder é 153/154 e depois `atendimento.test.ts` 18/18. O teste novo cobre o submit de Novo em dois passos. Confirmado só por leitura do spec, não por execução |
| Firestore rules | n/a (sem coleção nova) |

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRACT | ✅ | Todos os arquivos do Architect existem e fazem o descrito. `countActiveInSlot`, `MsgSlotLotado`, `MotivoSlotLotado` e os dois `Force` (`json:"-"`) foram removidos. O `Force` do `almoco` ficou intacto. `ocupacaoSlot.ts` exporta exatamente a API prevista |
| BEHAVIOUR | ✅ | Ver "Pontos checados" abaixo. Nenhum caminho 409/slot-lotado restante |
| EDGE CASES | ✅ | Walk-in/emergencial (slot `""`) não conta. Cancelado não conta. A edição exclui o próprio id. Falha na consulta grava sem aviso. Mudar data/horário descarta o aviso (chave `date\|slot`) |
| TESTS | ⚠️ | Backend e lógica pura bem cobertos. Gaps menores: o form Editar e o caminho "consulta falhou" não têm teste automatizado (o e2e cobre só o Novo; o Vitest cobre só a lógica pura em `$lib`) |
| PATTERNS | ✅ | Transações e audit intocados no backend. Lógica pura em `$lib` (coverage). Strings em pt-BR. Sem `goto` nem guard novo. Reaproveita `.aviso-trava` sem CSS novo |
| COVERAGE | ✅ | atendimento 78,6% e importacao 84,3%, ambos ≥ 70% com integration rodando |
| NO EXTRAS | ✅ | Só o previsto no spec. As mudanças em `executor_membros.go` e `atendimento_test.go` são só comentário |

### Pontos checados

- **Backend, sem 409 de lotação.** `service.go` não conta mais ocupação em `CreateAgendamento` nem em `UpdateAgendamento`. O `UpdateAgendamento` mantém só a validação de quarta e de slot válido. Cobre criação, edição de data/slot e reativação. Os integration tests correspondentes passam.
- **Importador.** O 3º e o 4º agendamento no mesmo `(date, slot)` gravam e contam. `executor_atendimento.go` não tem mais o ramo de Recusa. O novo integration test afirma:
  - 4 agendamentos gravados;
  - nenhuma Recusa `BR-AF-AGD-003`;
  - nenhum Aviso com "limite".
- **AD-055 mantido.** O Aviso passa a ser `... sem horário reconhecível — slot 18:10 atribuído (AD-055)`, sem o trecho "ignorando o limite de 2 por slot". É exatamente 1 aviso por linha sem horário.
- **Form em dois passos.**
  - Novo: consulta `listAgendamentos(date)` no 1º "Criar agendamento". Com ≥2 não-cancelados no slot, mostra o aviso e o botão vira "Confirmar e salvar". Emergencial não consulta.
  - Editar: só consulta e avisa quando `edicaoEntraNoSlot` é true (mudou date, mudou slot, ou cancelado → ativo). Editar só notas, voluntário ou pessoa não consulta nem avisa.
  - `catch` zera `qtd`, então a falha da consulta salva sem aviso.
  - A chave `date|slot` (e `date|slot|status` no Editar) é zerada no abrir/fechar e no sucesso.
- **Strings.** Texto do aviso: "O horário X de dd/MM/yyyy já tem N agendamentos — o recomendado é no máximo 2. Você pode salvar mesmo assim." Em pt-BR, com data via `formatDateBR`.
- **Docs.** AD-072 (STATE.md), AD-055 marcado "Superada em parte", BR-AF-AGD-003/019, journeys (incluindo J10, P03 e a tela de lista), `IMPORTACAO_DADOS_REAIS.md` e `Analyst.md` do importador anotados. Quick Task registrado.
- **Greps de resíduo.**
  - `MsgSlotLotado|MotivoSlotLotado|countActiveInSlot|ignorando o limite de 2` em `backend/ frontend/src docs/ .claude/procedures/` → vazio.
  - `limite de 2` → só a menção legítima no AD-072 / `design.md` / procedimento.
  - Os `Force` restantes são todos do `almoco`.

## Findings

1. **⚠️ Docs — `docs/design.md` ainda afirma que a API rejeita.** O coder só atualizou o L244 e o parágrafo "Revisado" do D16. Ficaram três trechos desatualizados:
   - `docs/design.md:267` — "Regra de slot: ... DEVE ser ≤ 2. A API rejeita criação ou edição que violaria esse limite." Contradiz BR-AF-AGD-003 e o AD-072.
   - `docs/design.md:525` — "**Decisão**: ... A API rejeita criação ou edição que coloca mais de 2 ...". O parágrafo "Revisado" logo abaixo anota a reversão, então este é parcialmente mitigado.
   - `docs/design.md:807` — "Resolvido — 4 slots fixos, máx. 2 por slot (ver D16)". Item de questões resolvidas.

   O Passo 17 do tasks.md cobria só L244 e o D16, e o grep do Passo 21 não casa essas frases (`API rejeita`, `máx. 2`). Inconsistência de docs, sem impacto em código.
2. **⚠️ Testes — lacunas menores.**
   - O e2e cobre só o form Novo. O form Editar (`edicaoEntraNoSlot` + `confirmandoEditSlot`) é verificado só pela lógica pura no Vitest, sem teste de componente nem e2e.
   - O caminho "consulta falhou → salva sem aviso" não tem teste.
   - O spec previa o e2e só do Novo (tasks.md Passo 14), então isso é gap de cobertura e não desvio.
3. **ℹ️ E2E não re-rodado nesta avaliação.** Fica o relato do coder (153/154, depois 18/18 após o fix do regex `\s+`). O teste novo está no arquivo e é consistente com o markup, mas não foi executado aqui.

Nenhum ❌.

## Veredito

- [ ] **PASS**
- [x] **PARTIAL PASS** — todos os comportamentos pedidos estão implementados e verificados por sensores. Os gaps são só docs desatualizadas em `design.md` (finding 1) e testes de form Editar/falha de consulta ausentes (finding 2). Pode arquivar anotando os gaps, ou corrigir o `design.md:267/525/807` antes.
- [ ] **FAIL**
