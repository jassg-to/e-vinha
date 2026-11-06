# Analyst: Limite de 2 por slot do AF vira aviso (não recusa)

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
> **Status:** Q1–Q5 respondidas pela dona em 2026-10-06 (1a, 2a, 3a, 4a, 5a). Pronto para revisão.

## Objetivo

**Escopo:** Medium (confirmado após Q1–Q5)

Pedido da dona (2026-10-06), citado literalmente:

> "Eu tava vendo o relatório de importação e vi a seguinte mensagem: 'terceiro agendamento no mesmo horário — só 2 agendamentos por slot'. Não quero que isso seja uma regra rigorosa: ela deve apenas gerar um warning na UI do atendimento fraterno mas permitir, e na importação deve aceitar sem warning."

Papel afetado: quem agenda no AF (`roles.atendimento` = `voluntario` | `atendente`, persona Reservador AF / Recepção). Necessidade: poder marcar um 3º (ou mais) atendimento no mesmo `(date, slot)` quando a realidade da sessão exige, sendo **avisado** e não barrado. Para a carga histórica (importador), a planilha é a verdade e um slot com mais de 2 pessoas não é anomalia que deva ser relatada.

Dispositivo: a tela `/atendimento/agendamentos` é usada pelo Reservador AF (mobile-first). A Recepção é desktop, mas só cria walk-in e emergencial, que não têm slot. O aviso tem que funcionar em largura de celular.

## Onde a regra vive hoje (levantamento)

| Camada | Local | O que faz |
|---|---|---|
| Regra de negócio | `docs/business-rules/atendimento-fraterno/agendamentos.md` — **BR-AF-AGD-003** + parágrafo de abertura ("máx. 2 por slot") | "DEVE ser no máximo 2. A API rejeita criação ou edição que violaria esse limite." |
| Backend, criação | `backend/internal/atendimento/service.go` ~L586–600 (`CreateAgendamento`) | Quando não é walk-in, não é emergencial e não tem `Force`, conta os não-cancelados do `(date, slot)` e responde 409 com `MsgSlotLotado` se já houver ≥2 |
| Backend, edição | `service.go` ~L1093–1108 (`UpdateAgendamento`) | Revalida a capacidade sempre que o estado resultante conta para o slot. Isso cobre troca de data, troca de slot e cancelado→ativo (CriticReview R1-B1 do `af-recepcao-base`) |
| Backend, helper/const | `service.go` `countActiveInSlot` (~L331); `types.go` `MsgSlotLotado` (L23–29); `CreateAgendamentoPayload.Force` / `UpdateAgendamentoPayload.Force` (`json:"-"`, só importador, AD-055) | |
| Importador | `backend/internal/importacao/executor_atendimento.go` L136–167 | Transforma o 409 `MsgSlotLotado` em **Recusa** `MotivoSlotLotado` ("terceiro agendamento no mesmo horário — só 2 agendamentos por slot", ref. BR-AF-AGD-003). Linhas sem horário (`HorarioForcado`) passam `Force:true` e ganham um **Aviso** "...slot 18:10 atribuído, ignorando o limite de 2 por slot (AD-055)" |
| Importador, const | `backend/internal/importacao/coordenada.go` L28 `MotivoSlotLotado`; comentários em L42 e `executor_membros.go` L71 que citam o padrão | O conjunto de motivos é FECHADO (Architect §D8 de `importacao-dados-reais-2026`). Um motivo sem gerador é removido (precedente AD-053/055) |
| Frontend | `frontend/src/routes/(app)/atendimento/agendamentos/+page.svelte` (forms Novo e Editar) | **Não há** indicação de ocupação por slot. O 409 só aparece como snackbar de erro depois do submit. A lista é plana (`{#each agendamentos}`), não agrupada por slot. `AgendamentoCard.svelte` mostra só o horário |
| Frontend, Recepção | `recepcao/+page.svelte` | Só cria walk-in e emergencial (sem slot), então **não é afetada** |
| Testes backend | `agendamento_integration_test.go`: `TestIntegration_CreateAgendamento_ThirdInSameSlot_Returns409` (L90), `..._CancelAgendamento_FreesSlot` (L113), `..._UpdateAgendamento_MovingToFullSlot_Returns409` (L181), `..._RevalidatesExcludingSelf` (L219), `..._UncancelIntoFullSlot_Returns409` (L253) | Afirmam a recusa. Precisam inverter ou sair |
| Testes importador | `importacao/atendimento_test.go` L50–65 (AD-055); `importacao_integration_test.go` Ponto 6 (texto do aviso AD-055) | O texto do aviso AD-055 perde o trecho "ignorando o limite de 2 por slot" (Q5) |
| Docs de jornada | `docs/journeys-reservador-af.yaml` L20, 47, 120, 286, 372, 427 | Descrevem a rejeição pela API e um "indicador de vagas 0/1/2 por slot" (que nunca foi implementado) |
| Specs/ADs | `specs/STATE.md` **AD-055** (bypass via `Force`, "porta fechada por design, sem caso de uso de produção para estourar a capacidade"); `specs/archive/2026-09-05-importacao-dados-reais-2026/Analyst.md` L282/L384 ("Terceiro agendamento no mesmo (date, slot) → Recusa, reporta"); `specs/archive/2026-10-06-import-modular-por-fonte/Architect.md` L893 (cita o padrão `MsgSlotLotado`); arquivados `af-recepcao-base` (origem da regra) e `af-agendamentos-atendente` | Esta feature **reverte** a premissa de AD-055 ("sem caso de uso de produção") e a linha do edge case do Analyst de `importacao-dados-reais-2026`. Exige um AD novo (próximo livre: **AD-072**) |

Não confundir com a capacidade de **Serviços Mensais** (AED com teto rígido, Irradiação com teto suave, `lotado`/`excedido`, SVC-003). É outra regra e fica **fora** do escopo. O padrão "teto suave + aviso" da Irradiação serve como precedente de produto.

## Escopo

**Incluído:**
- BR-AF-AGD-003 deixa de ser recusa e vira aviso, nos três caminhos: criação, edição de data/slot e reativação de cancelado.
- Na UI do AF (`/atendimento/agendamentos`, forms Novo e Editar): avisar quando o slot escolhido já tem 2 ou mais agendamentos não-cancelados, e permitir salvar.
- Importador: um 3º (ou mais) agendamento no mesmo `(date, slot)` é gravado e conta em `agendamentos`, sem Recusa e sem Aviso.
- Atualizar BR-AF-AGD-003 e o parágrafo de abertura de `agendamentos.md`, as jornadas em `docs/journeys-reservador-af.yaml` e registrar um AD em `STATE.md`.
- Ajustar ou remover os testes que afirmam a recusa.

**Excluído (não-objetivos):**
- Capacidade de Serviços Mensais (AED/Irradiação).
- Tornar o limite configurável (Q3: 2 fixo, nada configurável).
- Qualquer teto rígido (Q4: sem teto).
- Redesenho da lista em agrupamento por sessão/slot (o "seletor de data com vagas 0/1/2" das jornadas). Q1: o aviso fica só no form, ao salvar; a lista não muda.
- BR-AF-AGD-001/002 (quarta-feira, slots fixos). Continuam rígidas.
- Walk-in e emergencial. Já não participam da contagem.
- Re-rodar ou recarregar a importação real. Fica a cargo da dona, depois do deploy.

## Comportamento

- Quando alguém com `roles.atendimento` cria um agendamento regular num `(date, slot)` que já tem 2 ou mais agendamentos não-cancelados, o sistema deve **gravar** o agendamento (sem 409) e a UI deve **avisar** que o horário passa de 2. O aviso aparece **só no formulário, ao salvar** (Q1): o primeiro "Salvar" não grava e mostra um aviso inline de que o horário já tem 2 ou mais agendamentos; um segundo "Salvar" confirma e grava (Q2, mesmo padrão de dois passos do "aviso de trava" que já existe nessa tela). Cancelar ou mudar data/horário descarta a confirmação pendente.
- Quando uma edição move um agendamento para um `(date, slot)` que já tem 2 ou mais, ou reativa um cancelado num slot nessa situação, o sistema deve gravar e a UI deve avisar da mesma forma.
- Quando o slot tem menos de 2 agendamentos não-cancelados (excluindo o próprio registro, na edição), nenhum aviso aparece.
- Cancelados continuam fora da contagem do aviso, como hoje acontece na recusa.
- Quando o importador encontra um 3º (ou mais) agendamento no mesmo `(date, slot)`, ele deve gravar, contar em `agendamentos` e não gerar Recusa nem Aviso sobre ocupação.
- Quando o importador encontra uma linha sem horário reconhecível (AD-055), ela continua indo para 18:10. O Aviso de horário ausente continua, por coordenada, mas **sem** o trecho "ignorando o limite de 2 por slot" (Q5).
- O motivo de recusa `MotivoSlotLotado` deixa de ser gerado. Pela regra do conjunto fechado de motivos, ele sai do conjunto.

## Regras e restrições

- Permissão continua igual: `requireAtendimento` antes de qualquer I/O. Nada muda em quem pode agendar.
- Mutação + audit continuam na mesma transação. Gravar acima de 2 não cria um caminho de escrita novo.
- O 3º agendamento acima do limite **não** exige "forçar" explícito vindo do wire. O pedido da dona é aviso, não uma permissão especial. A confirmação em dois passos é só de UI (Q2).
- Mensagens novas em pt-BR.
- A contagem que alimenta o aviso usa a mesma semântica da regra antiga: mesmo `date`, mesmo `slot`, `status ≠ cancelado`, excluindo o próprio registro na edição.
- O texto de BR-AF-AGD-003 muda de "DEVE ser no máximo 2 / API rejeita" para "recomendado no máximo 2; acima disso a UI avisa e a API aceita".

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Slot com exatamente 1 ativo, cria o 2º | Sem aviso (igual hoje) |
| Slot com 2 ativos, cria o 3º | Grava e avisa |
| Slot com 3+ ativos, cria mais um | Grava e avisa (sem teto, Q4) |
| Slot com 2 ativos + N cancelados | Cancelados não contam. Avisa ao criar o 3º ativo |
| Editar só notas/voluntário de um agendamento num slot que já tem 3 | Sem aviso: o próprio registro é excluído da contagem e não houve mudança de ocupação. A Fase 2 precisa definir se edição que não move slot avisa (recomendo que não) |
| Reativar um cancelado num slot com 2 ativos | Grava e avisa |
| Duas pessoas criam ao mesmo tempo o 3º e o 4º | Os dois gravam. A ausência de teto elimina a corrida que a transação protegia. O aviso pode não refletir a gravação concorrente (aceitável) |
| Importador: 3 linhas reais com o mesmo horário | 3 agendamentos, 0 Recusa, 0 Aviso de ocupação |
| Importador: linha sem horário forçada para 18:10, que já tem 2 | Grava. O Aviso de horário ausente aparece sem menção ao limite (Q5) |
| Walk-in / emergencial | Inalterado (não contam, não avisam) |

## Questões respondidas pela dona (2026-10-06)

| # | Pergunta | Opções | Resposta da dona |
|---|---|---|---|
| Q1 | Onde o aviso aparece? | (a) só ao salvar, no form; (b) só na lista; (c) ambos | **(a)** só ao salvar, no form |
| Q2 | Como se comporta ao salvar? | (a) confirmação em dois passos, no padrão do "aviso de trava" existente; (b) grava direto + snackbar de aviso; (c) aviso inline ao escolher o slot, sem confirmação | **(a)** confirmação em dois passos |
| Q3 | O número 2 fica fixo ou vira configurável? | (a) fixo; (b) configurável | **(a)** 2 fixo, nada configurável |
| Q4 | Existe algum teto rígido? | (a) nenhum; (b) teto N | **(a)** sem teto rígido |
| Q5 | E o Aviso AD-055 (linha sem horário)? | (a) mantém e tira a parte "ignorando o limite de 2"; (b) remove; (c) mantém como está | **(a)** mantém o aviso de horário ausente, remove só o trecho do limite |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| A regra ainda bloqueia em algum caminho? | Não. Pedido explícito: "apenas gerar um warning... mas permitir" |
| Importação gera Recusa ou Aviso por ocupação? | Nenhum dos dois: "deve aceitar sem warning" |
| Onde mora a spec? | Spec nova `specs/archive/2026-10-06-af-slot-limite-aviso/`. A regra é do domínio AF (origem no `af-recepcao-base`, arquivado). Os specs do importador já passaram por eval e só são impactados lateralmente |

## Sizing

Medium. Mexe em backend (2 gates + const + testes), no importador (remoção de motivo + texto de aviso + testes), em uma tela do frontend (2 forms) e em docs/AD. Não há padrão novo: Q2 = (a) reaproveita a confirmação inline em dois passos que já existe na mesma tela, Q1 = (a) deixa a lista intocada e Q3 = (a) dispensa config. **Medium confirmado.**

## Recomendação para a próxima fase

Após a aprovação deste Analyst: `sdd-arquiteto`. Pontos que o Architect precisa decidir:
1. De onde a UI tira a contagem para o aviso. Opções: a lista que já é carregada (`listAgendamentos`) ou um sinal vindo do backend (ex.: a resposta indica "slot acima de 2"). Atenção à convenção de "derivados vêm do backend" que os Serviços Mensais usam.
2. Destino do `Force` (`json:"-"`) nos dois payloads. Sem gate, ele fica órfão e deve sair, junto com o uso em `executor_atendimento.go`.
3. Remoção de `MsgSlotLotado`/`MotivoSlotLotado` e dos comentários que citam esse padrão.
4. Novo AD-072 revertendo a premissa do AD-055 e a linha "Terceiro agendamento → Recusa" de `archive/2026-09-05-importacao-dados-reais-2026/Analyst.md` (anotar, sem reescrever retroativamente).

Pipeline: Medium → arquiteto → codificador (pula Critic/Harden). Se reclassificado para Large, inclui Critic.

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica
- [x] Fronteiras de escopo explícitas
- [x] Todas as ambiguidades resolvidas (Q1–Q5 respondidas em 2026-10-06)
- [x] Comportamento declarativo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada
