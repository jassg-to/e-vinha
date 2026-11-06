# Analyst: Catálogo central de pessoas

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Complex

Hoje "pessoa" é representada de quatro formas desconexas, sem nenhuma entidade
compartilhada:

- **Usuários / voluntários do sistema** — documento `users/{uid}` no Firestore, keyed
  por Firebase Auth UID + mapa `roles`.
- **Clientes do Almoço** — cada `Reserva` carrega `name` + `contact` (E.164 validado ou
  `""`) como strings soltas; nenhuma reserva compartilha identidade com outra.
- **Clientes do Atendimento** — `Agendamento` (e futuramente `PasseSessao`) com
  `name`/`phone` soltos; `phone` é string livre **sem validação** (BR-AF-AGD-020).
- **Voluntários do Atendimento** — são usuários do sistema, citados por UID
  (`plannedVolunteerUid`, `actualVolunteerUid`).

A ideia de um **catálogo central de pessoas** foi deliberadamente engavetada: a mordida
#11 `af-contatos-lookup` (ROADMAP) e a regra **BR-AF-AGD-021** decidiram *"Não existe
entidade `Pessoa` dedicada nesta fase"* — apenas um lookup que agrega pares
`(nome, telefone)` de registros existentes. **Esta feature reativa e inverte essa
decisão:** cria a entidade `Pessoa` como registro de identidade **comum a todos os
módulos**, servindo os quatro perfis acima a partir de um único cadastro.

A necessidade que isso atende: parar de re-digitar (e duplicar) as mesmas pessoas em cada
módulo; permitir reconhecer que dois logins Firebase diferentes são a **mesma pessoa**
para fins de autorização futura; e dar base para autocomplete humanizado na entrada de
dados de qualquer persona que registra pessoas (Reservador da Feijoada, Reservador/Recepção
do AF).

## Escopo

Esta é uma mordida de **fundação + 1 integração** (decisão da dona). O *modelo* da
`Pessoa` é desenhado desde já para ser comum aos quatro perfis; apenas **uma** superfície
de escrita é ligada nesta fatia.

**Incluído:**

- Entidade `Pessoa` como **registro de identidade compartilhada**: nome, telefone e
  apelidos/nomes alternativos. Nada de dado sensível de módulo (ver *Regras*).
- O modelo suporta vincular **≥0 UIDs Firebase** a uma mesma `Pessoa` (uma pessoa pode ter
  mais de um login e continuar sendo a mesma pessoa para autorização).
- Busca / autocomplete de pessoas por **nome e por telefone**, com sugestão de match ao
  digitar.
- **Uma** integração de escrita: a criação de **Agendamento do Atendimento** passa a ser
  assistida pelo catálogo — o operador vincula a uma pessoa existente ou cria uma nova; o
  agendamento passa a poder referenciar a `Pessoa`. Substitui o lookup free-text de
  BR-AF-AGD-021 pela busca sobre o catálogo.
- Canonização própria do telefone no catálogo (E.164) para servir como chave suave e
  determinística de matching.
- Audit de toda mutação do catálogo, no mesmo batch/transaction.

**Excluído (não-objetivos):**

- **Backfill** dos registros existentes (reservas, agendamentos, passes, usuários) em
  `Pessoa`. Fica para mordidas seguintes; nesta fatia o catálogo nasce e cresce pela
  entrada do Atendimento.
- **Consumir o vínculo de UID para autorização** — resolver papéis/permissão através da
  `Pessoa` (juntar os papéis de múltiplos logins). O *vínculo existe no modelo*, mas a
  autorização continua sendo resolvida por `users/{uid}` como hoje. Habilitar isso é
  trabalho futuro.
- **Integração com Almoço (Reserva) e com Passes** — só o Agendamento do Atendimento é
  ligado nesta fatia. Reserva e `PasseSessao` como fontes/consumidores do catálogo ficam
  para depois.
- **Ferramenta de merge de duplicatas** existentes (além do "vincular ou criar" no momento
  da entrada). Merge explícito de dois registros já criados é mordida própria.
- **Perfil agregado cross-módulo** — visão única juntando reservas + atendimentos + passes
  de uma pessoa. O catálogo compartilha **só identidade**; histórico de módulo permanece
  siloado (ver *Regras* e *Questões resolvidas*).
- **Alterar semântica de travamento / histórico clínico** do Atendimento.

## Comportamento

Declarativo. "Quando X acontece, o sistema deve Y."

- **Quando** um operador digita um nome ou um telefone num campo de identificação de
  pessoa (nesta fatia: o formulário de novo Agendamento), **o sistema deve** sugerir
  pessoas já existentes no catálogo que casam com o que foi digitado, buscando tanto por
  nome quanto por telefone.
- **Quando** o operador seleciona uma pessoa sugerida, **o sistema deve** vincular o novo
  registro àquela `Pessoa` existente, sem criar duplicata.
- **Quando** nenhuma pessoa existente corresponde e o operador confirma, **o sistema deve**
  criar uma nova `Pessoa` no catálogo e vincular o registro a ela.
- **Quando** uma `Pessoa` é criada ou alterada, **o sistema deve** registrar a mutação e
  seu audit na mesma operação atômica.
- **Quando** um telefone informado pode ser canonizado para E.164, **o sistema deve**
  armazená-lo canonizado no catálogo para servir de chave de matching; **quando** não pode
  ser canonizado, **o sistema deve** aceitar e armazenar o valor como informado, sem usá-lo
  como chave determinística.
- **Quando** a mesma pessoa possui mais de um login Firebase, **o sistema deve** permitir
  que ambos os UIDs apontem para a mesma `Pessoa`.
- **Quando** um operador busca no catálogo, **o sistema deve** priorizar apresentar o nome
  (interação mais humana) e permitir refinar pelo telefone (mais ágil e determinístico).
- **As duas buscas são assimétricas por natureza:** **quando** o operador digita um
  **nome**, **o sistema deve** sugerir incrementalmente a cada tecla (match por prefixo);
  **quando** o operador digita um **telefone**, **o sistema deve** canonizar a entrada para
  E.164 (mesma heurística do catálogo) **antes** de comparar com as chaves canonizadas —
  a busca por telefone opera sobre o número normalizado, não sobre a digitação crua.
- **Quando** o nome/telefone de uma `Pessoa` é editado no catálogo, **o sistema deve**
  deixar inalterados os registros de módulo já criados (o catálogo é identidade
  compartilhada, não fonte retroativa dos snapshots de cada módulo — ver *Edge cases*).

## Regras e restrições

- Sempre validar `actorUID` via `middleware.UIDFromContext`; permissão **antes** de
  qualquer I/O no Firestore.
- Toda mutação do catálogo commita mutação + audit no **mesmo** batch/transaction (AD-002).
- O catálogo guarda **apenas identidade de contato** (nome, telefone, apelidos, vínculos de
  UID). **Nunca** dado sensível de módulo: passes/prescrições (histórico clínico do AF),
  reservas, pagamentos permanecem siloados nas suas coleções, com a ACL de hoje. Esta é a
  fronteira de privacidade que separa o Almoço (casual) do Atendimento (clínico).
- **Sem auto-merge silencioso.** Vincular a pessoa existente ou criar nova é sempre ação
  explícita do operador; o sistema sugere, o operador decide.
- Telefone no catálogo é canonizado para E.164 quando possível (chave de matching). Isso
  **não** altera BR-AF-AGD-020: o `phone` do próprio `Agendamento` continua string livre
  sem validação; a canonização vive no catálogo.
- Strings de UI e mensagens de erro da API em **pt-BR**.
- A superfície de entrada desta fatia (formulário de Agendamento) é usada pelo Reservador
  do AF — **mobile-first** (também acessível no desktop da Recepção). O autocomplete deve
  funcionar em toque.
- Permissão para **buscar/criar** `Pessoa`: qualquer usuário com papel operacional que
  registra pessoas (nesta fatia, `roles.atendimento` membro+). Vincular UID de usuário do
  sistema e futuro merge são operações mais restritas (a nível de detalhe fica para a Fase
  2 / mordidas futuras, mas o *default* é admin).

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Duas pessoas com o mesmo nome | Telefone desambigua na sugestão; se o operador ainda assim quiser, pode criar nova `Pessoa`. Homônimos legítimos coexistem. |
| Mesmo nome **e** mesmo telefone | Forte sinal de duplicata: sugerir a existente com destaque; criar nova exige confirmação explícita. |
| Pessoa sem telefone (walk-in só com nome) | Permitir criar `Pessoa` sem telefone; sem chave determinística, aceita-se o risco de duplicata (resolvido por merge manual futuro). |
| Telefone não-canonizável (formato estranho) | Armazenar como informado; não usar como chave de match. Não bloquear a criação. |
| Telefone parcialmente digitado (ainda não canonizável) | Sem sugestão determinística por telefone até a entrada ser canonizável; a sugestão por nome continua ativa. Match parcial best-effort por dígitos é decisão da Fase 2, não requisito. |
| Mesma pessoa com dois logins Firebase | Uma `Pessoa`, dois UIDs vinculados. Autorização ainda resolvida por `users/{uid}` nesta fatia (consumo do vínculo é futuro). |
| Operador seleciona pessoa existente mas digita nome diferente do cadastrado | O agendamento guarda o que foi digitado (snapshot do módulo); o nome do catálogo **não** muda sozinho. Edição do catálogo é ação à parte. |
| Editar nome/telefone de uma `Pessoa` | Registros de módulo já criados ficam inalterados (identidade compartilhada ≠ fonte retroativa dos snapshots). |
| Dois operadores criam a "mesma" pessoa simultaneamente | Duplicata possível e aceita nesta fatia; sem transação global de unicidade. Merge manual é mordida futura. |
| Busca sem resultados | Oferecer criar nova pessoa a partir do que foi digitado, sem fricção. |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| Usuários/voluntários do sistema entram no catálogo? | Sim, via **vínculo**: uma `Pessoa` pode referenciar **≥1** UID Firebase, porque a mesma pessoa às vezes tem mais de um login e deve ser tratada como uma só para fins de autorização. O modelo suporta isso desde já; consumir o vínculo para autorização é futuro. |
| Qual o escopo desta mordida? | **Fundação + 1 integração.** Cria a entidade + busca/dedup-assistido; liga **uma** superfície de escrita (criação de Agendamento do AF). Backfill e demais módulos são futuros. |
| O que o catálogo compartilha entre módulos? | **Só identidade** (nome, telefone, apelidos, vínculos de UID). Dado de módulo (passes clínicos, reservas, pagamentos) permanece siloado e com ACL como hoje. Preserva a privacidade do histórico clínico do AF. |
| Como tratar duplicatas? | Autocomplete por **nome e telefone**; telefone é chave determinística (canonizado E.164), nome vem primeiro por ser interação mais humana. Sugerir match; **sem auto-merge**; operador vincula à existente ou cria nova. |
| Qual a "1 integração"? | **Criação de Agendamento do Atendimento** (proposta do Analyst) — é exatamente a superfície da ideia engavetada (BR-AF-AGD-021 / ROADMAP #11), já construível pois `af-recepcao-base` (#8a) existe. *A confirmar no gate.* |
| Telefone determinístico vs `phone` free-text do AGD-020 | O catálogo canoniza para E.164 por conta própria; o `phone` do `Agendamento` continua string livre (BR-AF-AGD-020 intacta). Tensão registrada como decisão. |
| Busca por telefone é incremental como a de nome? | **Não** (confirmado pela dona, 2026-07-10). Nome sugere ao digitar; telefone é canonizado para E.164 antes de pesquisar — compara número normalizado contra chave normalizada. |
| Onde vive a continuação (backfill, Almoço, merge, autorização multi-UID)? | Registrada como mordidas pré-escopadas no `specs/ROADMAP.md` (seção Catálogo de Pessoas), na aprovação desta Fase 1. |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (personas que registram pessoas; dedup de login para autorização)
- [x] Fronteiras de escopo explícitas — fundação + 1 integração; backfill/merge/perfil-agregado fora
- [x] Todas as ambiguidades resolvidas — 4 decisões da dona + escolha de integração proposta e sinalizada ao gate
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados (homônimos, sem telefone, multi-UID, snapshot vs catálogo, race)
- [x] Não-objetivos previnem scope creep (o "comum a tudo" não vira "tudo de uma vez")
- [x] Decisão mobile vs desktop registrada (formulário de Agendamento é mobile-first)
