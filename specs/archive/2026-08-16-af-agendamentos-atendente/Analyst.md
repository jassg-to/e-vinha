# Analyst: af-agendamentos-atendente

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
> Mordida #8b do [ROADMAP](../ROADMAP.md) — o "resto" da #8 original, carvada em AD-038.
> Depende da #8a (`af-recepcao-base`, arquivada em `specs/archive/2026-07-03-af-recepcao-base/`).

## Objetivo

**Escopo:** Complex

A #8a deu à Recepção o CRUD de agendamentos da porta, mas deixou de fora tudo que depende do papel `atendente`: agendamentos emergenciais, os campos de voluntário (planejado e efetivo) e o travamento pós-atendimento. Sem esta mordida, não há como registrar **quem realizou** um atendimento — e é esse registro que habilita as mordidas #9 (prescrições de passe, BR-AF-AGD-015) e #10 (serviços mensais).

Papéis atendidos:
- **Atendente** (`roles.atendimento = "atendente"`, mobile-first): registra atendimentos emergenciais e se identifica como voluntário efetivo do atendimento; ganha exclusividade de edição sobre seus atendimentos após a janela de correção.
- **Recepção** (`roles.atendimento ∈ {"membro","atendente"}`, desktop): registra emergência que chega na porta; indica voluntário planejado para continuidade de caso; corrige registros dentro da janela de 24h.

**Classificação Complex** (herdada do ROADMAP): travamento temporal com fronteira de tempo em fuso Toronto + trava imediata em emergenciais + validação de papel de usuário referenciado — três eixos com interação entre si. Critic deve focar no travamento e no gancho AGD-009.

## Escopo

**Incluído:**
- Agendamentos **emergenciais** (`isEmergency = true`): qualquer data (inclusive futura — literal ao BR-AF-AGD-005), sem slot, nascem com `status = realizado` (BR-AF-AGD-005).
- **`actualVolunteerUid`** opcional; quando informado deve referenciar usuário com `roles.atendimento = "atendente"` (BR-AF-AGD-006/012).
- **`plannedVolunteerUid`** opcional (preferência de continuidade, sem efeito de trava); mesma validação de papel do referenciado (BR-AF-AGD-011).
- **Travamento pós-atendimento** (BR-AF-AGD-013/014/016): registro com `actualVolunteerUid` definido trava após a janela de correção; travado, só o próprio `actualVolunteer` edita/cancela. Emergencial com `actualVolunteerUid` trava **imediatamente** (BR-AF-AGD-006).
- **Seleção e exibição de atendentes**: o sistema deve oferecer a lista de usuários com papel `atendente` (por nome) para preencher os campos de voluntário, e exibir o nome (não o UID) dos voluntários nos agendamentos.
- **UI**: form de gerência (`/atendimento/agendamentos`) ganha emergencial + campos de voluntário; tela da Recepção (`/atendimento/recepcao`) ganha atalho de criação de emergencial (decisão da dona, 2026-07-09).
- Gancho **BR-AF-AGD-009** permanece **inerte** (sem inscrições até #10) — documentado em comentário no código (convenção de spec divergence).

**Excluído (não-objetivos):**
- Prescrições de passe e encaminhamentos (#9/#10). BR-AF-AGD-015 só se torna *operável* lá; aqui apenas nasce o dado que a habilita.
- Ativação do bloqueio `realizado`→outro por inscrição vinculada (BR-AF-AGD-009) — fecha na #10.
- Autocomplete de contatos (#11, BR-AF-AGD-021) e entidade `Pessoa`.
- Mecanismo de override admin para registro travado — exclusão consciente do BR-AF-AGD-016.
- Sincronização realtime (`onSnapshot`) — leitura segue `apiFetch` + refetch (AD-038); nenhuma mudança de `firestore.rules`.
- Notificações ao voluntário planejado/efetivo.

## Comportamento

Declarativo — o *como* fica para a Fase 2.

**Emergenciais**
- Quando um usuário do módulo AF cria um agendamento marcado como emergencial, o sistema deve aceitar qualquer data (qualquer dia da semana, passado ou futuro), não deve exigir nem aceitar slot, e deve criar o registro já com `status = realizado`.
- Quando um emergencial é criado com `actualVolunteerUid` informado, o sistema deve validar que o UID referencia um atendente e deve aplicar o travamento **imediatamente** — a partir da criação, só o próprio voluntário efetivo edita o registro.
- Quando o usuário está prestes a salvar um emergencial cujo `actualVolunteerUid` aponta para **outra pessoa** (não ele mesmo), a UI deve exibir um aviso de que o registro travará imediatamente e só o voluntário indicado poderá editá-lo, antes de aceitar o dado (decisão da dona, 2026-07-09).
- Quando a tela da Recepção está aberta, o sistema deve oferecer um atalho para registrar emergencial que chega na porta.

**Voluntário planejado**
- Quando qualquer membro AF define `plannedVolunteerUid` (na criação ou edição, em qualquer status), o sistema deve validar que o UID referencia um usuário com papel `atendente` e gravar sem qualquer efeito de trava.
- Quando um agendamento tem voluntário planejado, o sistema deve exibir o nome dele no item da lista.

**Voluntário efetivo**
- Quando qualquer membro AF define `actualVolunteerUid` (não travado), o sistema deve validar que o UID referencia um atendente e que o status **resultante** do registro é `realizado`; caso contrário, deve rejeitar com erro explicativo em pt-BR.
- Quando o status de um registro sai de `realizado` para qualquer outro, o sistema deve limpar `actualVolunteerUid` automaticamente (o campo registra quem realizou; sem realização, não há voluntário efetivo).
- Quando o usuário preenche um campo de voluntário, o sistema deve oferecer a lista dos usuários com papel `atendente`, identificados por nome.

**Travamento (não-emergencial)**
- Quando um registro tem `actualVolunteerUid` definido e o momento atual (fuso `America/Toronto`) é anterior a 00:00 do dia `date + 2` (ou seja, durante todo o dia `date` e todo o dia seguinte), qualquer membro AF pode editar ou cancelar o registro (BR-AF-AGD-013 — janela de correção).
- Quando o momento atual é igual ou posterior a 00:00 de `date + 2`, o sistema deve rejeitar qualquer edição ou cancelamento cujo autor não seja o próprio `actualVolunteer`, com erro pt-BR explicando quem pode editar.
- Quando um registro travado é editado pelo próprio `actualVolunteer`, o sistema deve permitir qualquer alteração — inclusive trocar ou limpar `actualVolunteerUid` (limpar destrava o registro, BR-AF-AGD-014).
- Quando um registro não tem `actualVolunteerUid`, o sistema não deve aplicar trava alguma, mesmo com `status = realizado` (BR-AF-AGD-014).
- Quando a UI exibe um registro travado para quem não é o `actualVolunteer`, deve ocultar/desabilitar as ações de edição (defesa em profundidade; a API é a autoridade).

## Regras e restrições

- Sempre validar `actorUID` via `middleware.UIDFromContext` — a identidade do editor para a checagem de trava vem exclusivamente do middleware, nunca do body.
- Permissão de módulo (`roles.atendimento` presente) antes de qualquer I/O; a checagem de trava é adicional, por registro.
- Validação do papel `atendente` do UID referenciado acontece **na escrita** do campo; papel revogado depois não invalida o dado histórico (e mantém a trava — BR-AF-AGD-016, sem override).
- Toda mutação continua com audit no mesmo batch/transaction (AD-002); a limpeza automática de `actualVolunteerUid` faz parte da mutação auditada que a causou.
- `isEmergency` é definido na criação e **imutável** — não existe conversão regular↔emergencial (corrigiu errado = cancela e recria).
- Emergencial nunca tem slot; não participa da capacidade `(date, slot)` (BR-AF-AGD-003 não se aplica).
- As regras da #8a permanecem: quarta-feira/slots/capacidade para regulares, janela de 15 dias para walk-ins, transições de status livres (BR-AF-AGD-008), revalidação de capacidade por estado-resultante (AD-038).
- Strings de UI e erros da API em pt-BR.
- Feature de browser com mutação → exige smoke e2e Playwright do caminho feliz (AD-023); seed de usuário com papel `atendente` já existe em `e2e/users.ts` (#8a).

## Edge cases

| Cenário | Comportamento esperado |
|----------|------------------------|
| Membro X cria emergencial com `actualVolunteerUid = Y` | Criação OK; trava imediata — o próprio X não consegue mais editar o registro que acabou de criar (BR-AF-AGD-006; aceito pela dona em 2026-07-09, "ajusta se o cenário surgir"). A UI avisa antes de salvar |
| Emergencial sem `actualVolunteerUid` | Nunca trava; qualquer membro AF edita livremente mesmo `realizado` (BR-AF-AGD-014) |
| Emergencial editado depois para receber `actualVolunteerUid` | Validação normal (atendente + status `realizado`); trava aplica **imediatamente** ao gravar — a trava imediata é propriedade do emergencial, não do momento da criação |
| Setar `actualVolunteerUid` com status resultante ≠ `realizado` | Rejeitado com erro pt-BR |
| `realizado` → outro status com `actualVolunteerUid` preenchido | Aceito (AGD-009 inerte); campo limpo automaticamente na mesma mutação; audit único da edição |
| UID referenciado não tem `roles.atendimento = "atendente"` | Rejeitado na escrita (planned e actual) |
| Papel do `actualVolunteer` revogado após a trava | Registro permanece travado, sem override admin (BR-AF-AGD-016 — aceito conscientemente) |
| Papel do `plannedVolunteer` revogado depois | Dado persiste; validação é só na escrita; sem efeito de trava |
| Edição por terceiro às 23:59 do dia seguinte a `date` (Toronto) | Aceita — ainda na janela |
| Edição por terceiro às 00:00 de `date + 2` (Toronto) | Rejeitada — travado; só `actualVolunteer` |
| `actualVolunteer` edita registro travado e limpa o próprio campo | Aceito; registro destrava (volta a BR-AF-AGD-014) |
| Emergencial com slot no payload | Rejeitado — emergencial nunca tem slot |
| Emergencial em data futura | Aceito (literal BR-AF-AGD-005: "qualquer data") |
| Trava sobre registro cuja `date` foi editada | A fronteira de trava recalcula a partir da `date` corrente do registro |
| Registro travado: cancelamento por terceiro | Rejeitado — cancelar é edição de status, mesma regra |
| Lista de atendentes vazia (nenhum usuário com o papel) | Campos de voluntário sem opções; criação/edição segue possível sem voluntário |

## Questões resolvidas

| Pergunta | Resposta |
|----------|----------|
| Momento exato da trava (BR-013 diz "24h após a `date`", que não tem hora) | **Fim do dia seguinte** (dona, 2026-07-09): editável durante todo `date` e todo `date + 1`; trava às 00:00 de `date + 2`, fuso `America/Toronto`. Garante ≥24h de janela após qualquer momento da sessão. |
| Quem pode setar `actualVolunteerUid`? | **Qualquer membro AF** (dona, 2026-07-09), enquanto não travado. A restrição de papel é sobre o UID **referenciado** (deve ser atendente), não sobre o ator. |
| `actualVolunteerUid` atrelado ao status? | **Só em `realizado`; limpa ao sair** (dona, 2026-07-09). Setar exige status resultante `realizado`; `realizado`→outro limpa o campo automaticamente. |
| Onde na UI? Emergencial aceita data futura? | **Gerência + Recepção** (dona, 2026-07-09): form da gerência ganha emergencial + voluntários; Recepção ganha atalho de emergencial. Data futura aceita (literal BR-005). |
| Emergencial que recebe `actualVolunteerUid` em edição posterior trava imediatamente? | **Sim** — BR-006 vincula a trava imediata ao emergencial, não ao momento da criação. Confirmado no gate de revisão (2026-07-09): restrição mantida por ora; UI avisa antes de aceitar o dado quando o voluntário indicado não é o próprio ator. |
| `isEmergency` mutável? | **Imutável pós-criação** (interpretação do analyst, não contestada no gate de 2026-07-09): conversão regular↔emergencial não tem caso de uso; errou = cancela e recria. |
| Trava vale para o walk-in? | Walk-in é status; só trava se/quando virar `realizado` com `actualVolunteerUid` — mesmas regras de qualquer regular. |
| Precisa de `onSnapshot`/rules? | Não — leitura segue `apiFetch` (AD-038); atendentes são lidos via backend, não via SPA→Firestore. |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (atendente + recepção; habilita #9/#10)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — 4 pela dona (2026-07-09), 2 interpretações do analyst sinalizadas para confirmação no gate
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep (override admin, realtime, #9/#10/#11)
- [x] Decisão mobile vs desktop registrada (atendente mobile-first; Recepção desktop)
