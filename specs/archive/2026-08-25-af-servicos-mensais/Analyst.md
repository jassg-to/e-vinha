# Analyst: af-servicos-mensais

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
> Mordida **#10** do [ROADMAP](../ROADMAP.md).
> Depende da #8b (`af-agendamentos-atendente`, arquivada em `specs/archive/2026-08-16-af-agendamentos-atendente/`, AD-044) e da trilha do catálogo (P1/P5/P9/P10/P11 — AD-039, AD-041, AD-043, AD-045, AD-046).
> Fecha o gancho **BR-AF-AGD-009**, deixado inerte de propósito desde a #8b.

## Objetivo

**Escopo:** Complex

A consulta do Atendimento Fraterno raramente termina nela mesma. Na maioria dos casos o atendente encaminha a pessoa para um dos dois **serviços mensais** da casa — **Irradiação** ou **Atendimento Espiritual à Distância (AED)** — que são listas mensais de vagas limitadas. Hoje esse encaminhamento não existe no sistema: o atendente termina o atendimento, marca `realizado`, e o que ele combinou com a pessoa (“vou te colocar na Irradiação de setembro”) sai da sala num papel ou não sai. Quem conduz a Irradiação no dia não tem de onde tirar a lista, e ninguém sabe quantas vagas sobraram antes de prometer a próxima.

Esta mordida cria as duas entidades que faltam — o **mês de serviço** (com sua capacidade e o contador de vagas) e a **inscrição** de uma pessoa nele — e liga o encaminhamento ao atendimento que o originou. Junto, fecha o único gancho que a #8b deixou declaradamente inerte: a partir daqui, tirar um agendamento de `realizado` deixa de ser livre quando ele já gerou encaminhamento.

Papéis atendidos:

- **Atendente** (`roles.atendimento = "atendente"`; **mobile-first**, o próprio celular no consultório): encaminha para Irradiação ou AED a pessoa do atendimento que **ele mesmo** realizou, comparando a disponibilidade dos dois serviços lado a lado antes de prometer o mês.
- **Atendente, no papel de quem administra os serviços** (mesmo papel, superfície diferente; **mobile-first**): cria meses antecipadamente, ajusta a capacidade de um mês quando a casa decide comportar mais ou menos gente, consulta quem está inscrito e cancela inscrição de quem não vai poder ir.
- **Voluntário AF sem `atendente`** (`roles.atendimento` presente com outro valor): **nenhuma** ação nesta mordida. Toda escrita de serviço mensal é privativa do atendente (SVC-013/014/015 + SVC-009, que exige ser o voluntário efetivo — e o voluntário efetivo é necessariamente um atendente por BR-AF-AGD-012).

**Classificação Complex** (herdada do ROADMAP, mantida). Três razões concretas, que são onde o Critic deve focar:

1. **Um contador denormalizado com duas políticas opostas de limite.** `vagasRestantes` é a fonte de verdade da disponibilidade e é escrito em transação por quatro caminhos diferentes (inscrever, cancelar, aumentar capacidade, reduzir capacidade). Irradiação aceita ultrapassar; AED não. Errar a transação aqui não dá erro visível — dá vaga fantasma.
2. **Auto-criação de mês dentro da transação da inscrição.** O mês que ainda não existe é criado pela própria inscrição que o descobriu (SVC-005), com capacidade herdada de outro documento (SVC-006). Isso é ler-decidir-escrever sobre uma coleção inteira dentro de uma tx, com duas inscrições simultâneas no mesmo mês inexistente como corrida real.
3. **Meses virtuais.** O picker mostra meses que **não existem** como se existissem (SVC-008/011), e a janela cresce sozinha conforme o último mês enche (SVC-007). O que é lido e o que é gravado deixam de ter a mesma cardinalidade — a fonte de ambiguidade mais provável desta mordida.

## Sequenciamento — o gancho AGD-009 que fecha aqui

O ROADMAP registrou uma **dependência circular aparente** entre agendamentos e serviços mensais: BR-AF-AGD-009 manda bloquear a saída de `realizado` quando há inscrição vinculada, mas inscrição é justamente o que só passa a existir nesta mordida. A resolução escolhida foi deixar o gancho **inerte** na #8/#8b e ativá-lo aqui.

A divergência temporária está **declarada em comentário no código** desde a #8b, exatamente como a convenção de *spec divergence* do `CLAUDE.md` manda — `backend/internal/atendimento/service.go`, no doc-comment do `Service`:

> `SPEC DIVERGENCE (gancho BR-AF-AGD-009, inerte até a mordida #10 do ROADMAP): o bloqueio de realizado→outro status quando há inscrição vinculada NÃO está implementado — não existe inscrição a vincular antes da #10.`

**Esta mordida remove esse comentário e implementa o bloqueio.** A remoção do comentário é parte do escopo, não limpeza opcional: enquanto ele estiver lá, a próxima pessoa a ler o arquivo vai acreditar que o gancho continua inerte. A spec irmã **#9** (`af-passes-prescricoes`, em execução em paralelo) reafirma nos seus não-objetivos que o gancho continua inerte lá e fecha aqui — as duas specs concordam sobre de quem é a responsabilidade.

O ROADMAP escreve “fecha AGD-009/012”. **AGD-012** não é um segundo gancho a implementar: é a regra que já existe (voluntário efetivo opcional ao marcar `realizado`, e obrigatoriamente uma `Pessoa` com papel de atendente). Ela entra aqui porque é a **origem da procedência** da inscrição — SVC-009 diz que só o voluntário efetivo inscreve — e porque o campo dela é mutável pelo PATCH de hoje. Ver §Questões resolvidas Q4.

## Escopo

**Incluído:**

*Mês de serviço*

- **`ServicoMensal`** como entidade nova: um mês de um dos dois tipos (Irradiação ou AED), com uma capacidade e um contador de vagas restantes mantido em transação (SVC-001).
- **Duas políticas de limite, por tipo** (SVC-002/003): Irradiação tem limite **flexível** — a inscrição é aceita mesmo sem vaga e o contador fica negativo, com sinalização visual de excesso; AED tem limite **rígido** — sem vaga, a inscrição é recusada e a UI mostra o mês como lotado, sem oferecer a ação.
- **Criação manual** por atendente, com a combinação (tipo, período) única — mês repetido é recusado (SVC-015/016).
- **Ajuste de capacidade** por atendente: aumentar libera vagas na mesma proporção; reduzir abaixo do número de inscritos é recusado com mensagem que diz qual é o mínimo (SVC-004/014).

*Auto-criação de meses*

- Quando alguém se inscreve num período que ainda não tem mês criado, o mês **nasce na mesma operação atômica** da inscrição (SVC-005).
- A capacidade do mês auto-criado é **herdada do mês real mais recente do mesmo tipo**; sem nenhum mês real, os padrões são Irradiação = 3 e AED = 2 (SVC-006).
- O picker oferece uma **janela de pelo menos 3 meses** (o atual e os dois seguintes) e **acrescenta um mês extra** quando o último da janela já recebeu ao menos uma inscrição (SVC-007).
- Meses que ainda não existem aparecem no picker **indistinguíveis** dos que já existem — mesma aparência, mesma ação, mesma informação de vagas (SVC-008/011).

*Inscrição*

- **`InscricaoServicoMensal`** como entidade nova, criada **somente** a partir de um agendamento com `status = realizado` **e** voluntário efetivo definido, e **somente pela Pessoa que consta como voluntário efetivo** desse agendamento (SVC-009, BR-AF-AGD-015).
- A inscrição **referencia o agendamento de origem** (SVC-010) e **herda dele o vínculo com o catálogo de pessoas** (Q1): guarda o `pessoaId`, nunca nome nem telefone.
- **Picker único com os dois tipos agrupados por período**, para o atendente comparar Irradiação e AED lado a lado antes de escolher (SVC-011).
- **Cancelamento** por atendente, **removendo o registro** e restaurando a vaga na mesma operação atômica, com auditoria junto (SVC-013, Q3).

*Lista de inscritos*

- Visualização somente-leitura de **quem está inscrito** em cada mês de serviço, com nome e telefone resolvidos pelo catálogo no momento da leitura (Q2). O cancelamento é alcançável a partir dela, além do detalhe do agendamento.

*Catálogo de pessoas*

- A **ferramenta de mesclagem de duplicatas passa a enxergar as inscrições**: elas entram na contagem de referências exibida antes de mesclar, são re-apontadas na transação principal e entram na varredura de resíduo — como já acontece com reservas, agendamentos, membros, logins e os dois campos de voluntário (consequência de Q1).
- Os caminhos de leitura reconhecem o **tombstone**: uma inscrição cuja Pessoa foi absorvida exibe a identidade da Pessoa canônica.

*Fechamento do gancho no Agendamento*

- Tirar um agendamento de `realizado` passa a ser **recusado** enquanto houver inscrição vinculada a ele, com mensagem em pt-BR que instrui a cancelar as inscrições primeiro (BR-AF-AGD-009, SVC-012).
- **Trocar ou remover o voluntário efetivo** de um agendamento com inscrição vinculada é recusado pela mesma razão e com a mesma mensagem (Q4) — refinamento desta spec sobre a letra de AGD-009, que fala só de `status`.
- O comentário de *spec divergence* que declara o gancho inerte é **removido** do código.

*Superfície*

- A área de serviços mensais liga o card **"Serviços mensais"** que já existe desabilitado (“em breve”) no hub do módulo AF.

*Documentação*

- `docs/business-rules/atendimento-fraterno/servicos-mensais.md`: **SVC-009** reescrito para o vínculo com o catálogo (Q1); **SVC-013** explicita que o cancelamento remove o registro (Q3); **SVC-006** desambiguado (“mais recente” = maior período, Q7); **SVC-016** passa a valer também para o mês auto-criado; nota de recusa de duplicata (Q6) e de período passado (Q8).
- `docs/business-rules/atendimento-fraterno/agendamentos.md`: **AGD-009** deixa de ser regra futura e passa a nomear os **dois** campos bloqueados (Q4).
- `docs/design.md`: blocos de modelo de `ServicoMensal` e `InscricaoServicoMensal` (sem nome/telefone persistidos, autoria por `pessoaId` desde AD-041).

**Excluído (não-objetivos):**

- **Passes e prescrições (#9)** — entidades, lista de check-in e histórico por pessoa são da mordida irmã, em execução em paralelo. Esta spec não toca em `PrescricaoPasse` nem `PasseSessao`, e o encaminhamento para serviço mensal **não** interage com prescrição de passe: uma pessoa pode ter os dois, e nenhum bloqueia o outro.
- **Presença/comparecimento no serviço mensal.** A inscrição registra que a pessoa foi encaminhada, não que ela participou. Não há check-in de Irradiação nem de AED, nem contagem de faltas.
- **Edição de inscrição.** Uma inscrição é criada ou cancelada; não se muda o mês nem o tipo de uma inscrição existente. Errou o mês, cancela e inscreve de novo — mesmo precedente de `isEmergency` (#8b) e de prescrição (#9).
- **Mudar o tipo ou o período de um `ServicoMensal` existente.** Só a capacidade é ajustável (SVC-014). Mês criado errado fica; a unicidade (tipo, período) impede criar o certo por cima, mas não é caso de uso real numa base pré-lançamento.
- **Apagar um `ServicoMensal`.** Nenhum BR pede, e apagar um mês com inscritos abriria uma cascata que nenhuma regra descreve.
- **Encerramento ou arquivamento de mês passado.** Meses antigos simplesmente saem da janela do picker; não há transição de estado, não há “fechar o mês”.
- **Inscrição avulsa**, sem agendamento de origem. SVC-009 admite um único caminho de criação, e esta mordida não inventa um segundo. (A opcionalidade de `appointmentId` em SVC-010 é tolerância de modelo, não caminho de UI — ver Q5.)
- **Auto-inscrição pela pessoa atendida.** Não há superfície de autoatendimento no sistema; quem inscreve é sempre o atendente.
- **Lista de espera** para AED lotado. O BR manda recusar e pronto; a alternativa oferecida pela jornada J07 é considerar a Irradiação, que é decisão humana na sala.
- **Notificação** a quem foi inscrito, a quem conduz o serviço, ou lembrete de mês cheio.
- **Relatório** de inscrições por período/ano. Esta mordida cria a fonte de verdade; relatório é mordida própria.
- **Sincronização realtime** (`onSnapshot`), regra nova em `firestore.rules`, ou leitura direta do SPA no Firestore. A leitura continua por `apiFetch` + refetch pós-mutação, como o resto do módulo AF desde a #8a (AD-038).
- **Paginação.** Volumes de dezenas por mês.
- **Backfill / migração.** Banco limpo pré-lançamento (memória de projeto: não há dado legado a preservar).
- **Override administrativo** sobre “só o próprio voluntário efetivo inscreve” (SVC-009), pelo mesmo precedente consciente de BR-AF-AGD-016.
- **Alteração do fluxo de agendamentos** além do ponto de entrada do encaminhamento e do bloqueio novo de status.

## Comportamento

Declarativo — o *como* fica para a Fase 2.

**Disponibilidade e picker**

- Quando um atendente abre o encaminhamento a partir de um agendamento realizado, o sistema deve apresentar os dois tipos de serviço agrupados por período, numa lista única, cobrindo pelo menos o mês atual e os dois seguintes.
- Quando o último período da janela já tem ao menos uma inscrição, o sistema deve acrescentar um período extra ao final da janela.
- Quando um período ainda não existe como mês criado, o sistema deve exibi-lo com a mesma aparência e as mesmas informações de um mês já criado, incluindo a capacidade que ele terá se for criado.
- Quando um mês de Irradiação está com as vagas esgotadas ou excedidas, o sistema deve continuar oferecendo a inscrição e sinalizar visualmente o excesso.
- Quando um mês de AED está com as vagas esgotadas, o sistema deve exibi-lo como lotado e **não** oferecer a ação de inscrever.

**Inscrição**

- Quando o voluntário efetivo de um agendamento `realizado` escolhe um período e um tipo, o sistema deve registrar a inscrição da mesma pessoa vinculada ao agendamento, referenciando o agendamento de origem, e descontar uma vaga do mês.
- Quando o período escolhido ainda não tem mês criado, o sistema deve criar o mês e registrar a inscrição **na mesma operação atômica**, de modo que nunca exista um mês criado sem a inscrição que o motivou nem uma inscrição sem mês.
- Quando o mês é criado automaticamente, o sistema deve dar a ele a capacidade do mês real mais recente do mesmo tipo, ou a capacidade padrão do tipo se nenhum mês real existir.
- Quando quem aciona o encaminhamento **não é** a Pessoa registrada como voluntário efetivo daquele agendamento, o sistema deve recusar com erro explicativo em pt-BR.
- Quando o agendamento não está `realizado` ou não tem voluntário efetivo, o sistema deve recusar a inscrição, e a UI não deve oferecer a ação (defesa em profundidade; a API é a autoridade).
- Quando a inscrição é para um mês de AED sem vagas, o sistema deve recusar com erro em pt-BR.
- Quando a inscrição é para um mês de Irradiação sem vagas, o sistema deve aceitá-la e deixar o contador negativo.
- Quando a pessoa já está inscrita naquele mesmo tipo e período, o sistema deve recusar a segunda inscrição com erro em pt-BR (ver Q6).

**Administração dos meses**

- Quando um atendente cria um mês manualmente, o sistema deve iniciá-lo com todas as vagas livres.
- Quando um atendente tenta criar um mês para um tipo e período que já existem, o sistema deve recusar.
- Quando um atendente aumenta a capacidade de um mês, o sistema deve liberar a mesma quantidade de vagas que foi acrescentada.
- Quando um atendente tenta reduzir a capacidade de um mês para menos que o número de inscritos, o sistema deve recusar e informar qual é o mínimo aceitável.
- Quando um atendente reduz a capacidade para um valor ainda maior ou igual ao número de inscritos, o sistema deve descontar a mesma quantidade de vagas que foi retirada.
- Quando qualquer usuário sem o papel de atendente tenta criar mês, ajustar capacidade ou cancelar inscrição, o sistema deve recusar antes de qualquer leitura ou escrita.

**Cancelamento**

- Quando um atendente cancela uma inscrição, o sistema deve devolver a vaga ao mês na mesma operação atômica em que remove a inscrição.
- Quando o cancelamento devolve uma vaga a um mês de Irradiação que estava excedido, o sistema deve deixar o contador menos negativo, sem tratamento especial.

**Bloqueio no agendamento (o gancho que fecha)**

- Quando alguém tenta tirar de `realizado` um agendamento que tem inscrição vinculada, o sistema deve recusar a mudança e informar, em pt-BR, que as inscrições precisam ser canceladas primeiro.
- Quando alguém tenta trocar ou remover o voluntário efetivo de um agendamento que tem inscrição vinculada, o sistema deve recusar pela mesma razão (ver Q4).
- Quando o agendamento **não** tem inscrição vinculada, o sistema deve continuar permitindo tudo que permite hoje, inclusive a limpeza automática do voluntário efetivo ao sair de `realizado`.
- Quando a mudança é recusada por esse motivo, o sistema **não** deve gravar nada — nem o agendamento, nem registro de auditoria.

**Identidade**

- Quando o sistema exibe uma inscrição, o nome e o telefone devem ser a verdade atual do catálogo de pessoas no momento da resposta, nunca uma cópia gravada junto da inscrição.
- Quando a Pessoa vinculada a uma inscrição foi absorvida por uma mesclagem de duplicatas, o sistema deve exibir a identidade da Pessoa que a absorveu.
- Quando a Pessoa vinculada não existe mais, o sistema deve exibir o mesmo texto de identidade ausente já usado pelos outros módulos, sem quebrar a listagem.

## Regras e restrições

- **Permissão antes de qualquer I/O.** O gate de papel roda antes da primeira leitura do Firestore, como já faz `requireAtendimento` hoje.
- **Dois níveis de gate, nunca colapsados.** Ler a disponibilidade dos meses exige apenas acesso ao módulo AF (`roles.atendimento` presente, qualquer valor). **Escrever** qualquer coisa — inscrever, cancelar, criar mês, ajustar capacidade — exige `roles.atendimento = "atendente"`.
- **Procedência mais estrita que o papel.** Ter o papel de atendente não basta para inscrever: é preciso ser a Pessoa registrada como voluntário efetivo *daquele* agendamento (SVC-009). Cancelar, ao contrário, é de qualquer atendente (SVC-013) — a assimetria é do BR e é deliberada.
- **A trava do agendamento (BR-AF-AGD-013) não governa a inscrição.** Inscrição e cancelamento são escritas em recursos próprios, com gate próprio. Na prática a trava e a regra de procedência apontam para a mesma pessoa, mas são regras independentes e não devem ser fundidas.
- **`vagasRestantes` é sempre igual a capacidade menos o número de inscrições vivas.** Esse é o invariante; todo caminho de escrita o preserva, e ele é o que torna “número de inscritos” (SVC-004/014) computável sem varrer a coleção.
- **Toda escrita que muda vaga é atômica.** Mês + inscrição + contador + auditoria numa única transação. Uma inscrição que decrementa fora da transação que a cria é o defeito silencioso desta mordida.
- **Auditoria na mesma operação atômica da mutação** (AD-002), para inscrever, cancelar, criar mês e ajustar capacidade. Recusa não gera auditoria. No cancelamento a auditoria é a **única** memória do que foi removido (Q3), então precisa carregar quem cancelou, quando, de quem era a inscrição e de que mês.
- **O bloqueio de AGD-009 é sobre existência, não sobre estado.** Como a inscrição cancelada deixa de existir (Q3), a pergunta que o gancho faz é “existe alguma inscrição apontando para este agendamento?” — sem filtro de estado que um caminho novo possa esquecer.
- **O gancho protege dois campos, não um.** `status` saindo de `realizado` e `actualVolunteerPessoaId` sendo trocado ou removido (Q4). Os dois com a mesma mensagem e a mesma instrução de saída.
- **A autoria é por `pessoaId`**, não por uid de login (AD-041). Dois logins da mesma Pessoa são a mesma pessoa para todos os efeitos, inclusive para a regra de procedência de SVC-009 — mesma consequência já aceita e testada na #8b.
- **Identidade nunca é copiada.** Nome e telefone jamais são persistidos na inscrição; são join vivo com o catálogo (AD-044, AD-046, AD-040).
- **Mensagens de erro e strings de UI em pt-BR.**
- **Períodos são meses civis**, referenciados de forma ordenável, e a noção de “mês atual” é resolvida no fuso `America/Toronto` — o mesmo fuso que já governa a data de hoje e a fronteira de travamento no módulo (BR-AF-AGD-013).
- **Mobile-first.** O atendente opera do próprio celular, no consultório, tanto para encaminhar quanto para administrar os meses. A Recepção (desktop) não tem nenhuma superfície de serviço mensal nesta mordida.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Duas inscrições simultâneas no **mesmo período inexistente** | Um único mês é criado, com as duas inscrições contabilizadas. Nunca dois meses do mesmo (tipo, período) — a unicidade de SVC-016 vale para o mês auto-criado exatamente como para o manual. |
| Duas inscrições simultâneas na **última vaga de AED** | Uma é aceita, a outra é recusada por lotação. O contador nunca fica negativo em AED. |
| Duas inscrições simultâneas na **última vaga de Irradiação** | As duas são aceitas; o contador fica negativo. É o comportamento correto do limite flexível, não uma corrida perdida. |
| Inscrição concorrente com **redução de capacidade** do mesmo mês | Uma das duas falha e é refeita ou recusada; o estado final nunca viola “capacidade ≥ inscritos”. |
| **Nenhum mês real existe** e alguém se inscreve | O mês nasce com a capacidade padrão do tipo (Irradiação 3, AED 2). |
| O mês real mais recente é **futuro** em relação ao que está sendo criado | A capacidade é copiada dele mesmo assim — “mais recente” é o de maior período, não o mais próximo (Q7). |
| O mês real mais recente é do **outro tipo** | Irrelevante: a herança é sempre dentro do mesmo tipo. Irradiação nunca herda de AED. |
| Último mês da janela **não existe** (é virtual) | Não recebe mês extra: um mês virtual não tem inscrição, e a condição de SVC-007 é ter ao menos uma. |
| O mês extra acrescentado **também** está cheio | A janela não cresce de novo. SVC-007 acrescenta **um** mês, não uma cadeia. |
| Capacidade reduzida **exatamente** para o número de inscritos | Aceito; o mês fica com zero vagas restantes. Só *abaixo* é recusado. |
| Capacidade de Irradiação reduzida com o contador **já negativo** | Recusado se o novo valor for menor que o número de inscritos — que é o caso sempre que o contador está negativo. O excesso não é “perdoado” por uma redução. |
| Capacidade ajustada para o **mesmo valor** que já tinha | No-op bem-sucedido, sem menção na auditoria — mesmo predicado da troca de vínculo para a mesma Pessoa (AD-045). |
| Capacidade **zero ou negativa** na criação ou no ajuste | Recusado. Um mês precisa de capacidade positiva; zero vaga se expressa deixando o mês encher. |
| Sair de `realizado` depois de **cancelar todas** as inscrições vinculadas | Permitido. Cancelada, a inscrição deixou de existir (Q3) e não há o que bloquear — é exatamente o caminho de saída que a mensagem de recusa instrui. Vale igual para voltar a trocar o voluntário efetivo. |
| Agendamento com inscrição vinculada recebe PATCH que **não** toca status nem voluntário efetivo | Permitido normalmente. O bloqueio é sobre os dois campos nomeados, não sobre o documento inteiro — editar observação, data ou vínculo de pessoa continua livre. |
| PATCH que sai de `realizado` **sem** mencionar o voluntário efetivo, com inscrição vinculada | Recusado pelo bloqueio de status — o auto-clear de AGD-012 nem chega a acontecer, e nada é gravado. |
| PATCH que troca o voluntário efetivo **para a mesma Pessoa** já registrada, com inscrição vinculada | Permitido: não há troca efetiva. Mesmo predicado de “trocar para a mesma Pessoa é no-op” já usado no vínculo de pessoa (AD-045). |
| Voluntário efetivo de um agendamento com inscrição é absorvido por uma **mesclagem** | A mesclagem re-aponta o campo (comportamento já existente desde a F2 da `catalogo-pessoas-consistencia`); isso **não** é a troca que o gancho bloqueia. O bloqueio é sobre a operadora trocar de pessoa pelo PATCH, não sobre a identidade da mesma pessoa ser consolidada. |
| Mesclagem de duplicatas envolvendo Pessoa **com inscrições** | A contagem exibida antes de mesclar informa quantas inscrições serão movidas; a transação as re-aponta para a canônica. Nenhuma vaga é recalculada — a inscrição continua sendo uma, no mesmo mês. |
| Mesclagem que faria a **mesma pessoa ficar inscrita duas vezes** no mesmo mês (as duas duplicatas estavam inscritas) | As duas inscrições sobrevivem, re-apontadas. Q6 governa a **criação**, não a mesclagem: recusar aqui deixaria a mesclagem pela metade, e desfazer uma inscrição silenciosamente devolveria vaga sem ninguém pedir. Fica visível na lista de inscritos, e cancelar uma é decisão humana. |
| Pessoa vinculada à inscrição foi **absorvida numa mesclagem** | A leitura resolve para a Pessoa canônica e exibe a identidade dela; a contagem de referências da ferramenta de mesclagem enxerga a inscrição e a re-aponta. |
| Pessoa vinculada à inscrição **não existe mais** | A listagem não quebra; a identidade cai no mesmo placeholder de ausência dos outros módulos, e a vaga continua ocupada — cancelar é decisão humana. |
| Agendamento de origem tem seu **vínculo de pessoa trocado** (P10/AD-045) depois da inscrição | A inscrição **não** acompanha a troca. Ela guarda o vínculo herdado no momento em que foi criada; consertar significa cancelar e inscrever de novo. Fronteira deliberada — a alternativa (cascatear) faria uma correção de identidade mexer silenciosamente em vagas de outro mês. |
| Criação manual de mês para período **passado** | Recusado (Q8). |
| Inscrição num mês **passado** | Inalcançável: a janela do picker começa no mês atual, e o backend valida o período. |
| Usuário com `roles.atendimento` sem ser `atendente` abre a área de serviços mensais | Vê os meses e os inscritos; nenhuma ação de escrita é oferecida, e a API recusa se for chamada mesmo assim. |
| Usuário sem `roles.atendimento` | Recusado em qualquer caminho, inclusive leitura, como já acontece no resto do módulo. |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| **Q1.** A inscrição guarda nome e telefone próprios, ou vincula-se ao catálogo? | **Vincula-se ao catálogo** (decisão da dona, 2026-08-19). A inscrição guarda o `pessoaId` **herdado do agendamento de origem** e nunca persiste nome nem telefone — identidade é join vivo com `pessoas/{id}` no momento da resposta. BR-AF-SVC-009 diz “nome e telefone são pré-preenchidos do agendamento”, mas o Agendamento não tem mais esses campos desde a P7/AD-044 (também join vivo), então a única leitura coerente da regra hoje é “herda o vínculo”. É o precedente uniforme do repositório — Reserva (AD-046), Agendamento (AD-044), Membro (AD-040) — e é a mesma decisão que a #9 tomou para passes e prescrições no mesmo dia. **Consequência de escopo aceita:** a ferramenta de mesclagem de duplicatas ganha uma classe de referência nova (contar antes de mesclar, re-apontar na transação, incluir na varredura de resíduo); `pessoasmerge` já foi desenhado para receber classes sem mexer na aridade das funções (R3-B1). Alternativa recusada: snapshot próprio, mais barato agora, que recriaria a dívida de migração que a P11 (AD-046) acabou de pagar no Almoço em 2026-08-18 — e faria “corrigir Maira→Maria” não alcançar a inscrição. |
| **Q2.** Existe lista de inscritos por mês nesta mordida, ou só contadores? | **Existe** (decisão da dona, 2026-08-19). Lista somente-leitura de quem está inscrito em cada mês, com identidade resolvida pelo catálogo, na área de serviços mensais; o cancelamento é alcançável a partir dela, além do detalhe do agendamento (J10). Nenhum BR pede a lista explicitamente, mas sem ela o dado entra e não sai: ninguém consegue ver quem está na Irradiação de setembro, que é o artefato pelo qual a casa opera o serviço. É também o que a jornada J12 pressupõe — a atendente só decide reduzir capacidade se puder conferir contra quem já está inscrito. |
| **Q3.** “Cancelar inscrição” remove o registro ou marca um estado de cancelada? | **Remove o registro** (decisão da dona, 2026-08-19), com a devolução da vaga e o registro de auditoria na **mesma** transação — a auditoria preserva quem cancelou, quando, e de quem era a inscrição, que é a informação que justificaria manter o documento. Sem estado morto, “existe inscrição vinculada” (o gancho de AGD-009) vira pergunta simples de existência, sem filtro que alguém possa esquecer num caminho novo. Mesmo idioma que a #9 escolheu para `PasseSessao` (exclusão, não status). Alternativa recusada: estado `cancelado` preservado, que obrigaria toda consulta de vaga, de lista e do gancho a filtrar — e um filtro esquecido devolve vaga fantasma sem erro visível. |
| **Q4.** O gancho AGD-009 bloqueia só a saída de `realizado`, ou também a troca/remoção do voluntário efetivo? | **Bloqueia os dois** (decisão da dona, 2026-08-19). Literalmente AGD-009 só fala de `status`, mas o PATCH de hoje também deixa trocar e limpar `actualVolunteerPessoaId`, e SVC-009 amarra a inscrição a **quem** era o voluntário efetivo. Trocar esse campo com inscrição viva faria a procedência da inscrição passar a apontar, em silêncio, para uma pessoa que nunca a criou — e a regra “só o próprio voluntário efetivo inscreve” deixaria de ser verificável a posteriori. As duas recusas usam a mesma mensagem e a mesma instrução (cancele as inscrições primeiro). Como é leitura mais apertada que a letra do BR, **BR-AF-AGD-009 é reescrito** por esta mordida para dizer os dois campos — divergência resolvida no documento, não deixada em comentário. |
| **Q5.** SVC-009 diz que a inscrição só nasce de agendamento; SVC-010 diz que a referência ao agendamento é opcional. Contradição? | Não, mas a redação engana. Nesta mordida existe **um único caminho de criação**, e por ele a referência ao agendamento está **sempre presente**. A opcionalidade de SVC-010 fica registrada como tolerância do modelo a um caminho futuro (uma inscrição avulsa que nenhuma regra descreve hoje), nunca como caminho de UI. O bloqueio de AGD-009 depende dessa referência existir — se ela fosse de fato opcional no caminho atual, o gancho teria buracos. |
| **Q6.** A mesma pessoa pode ser inscrita duas vezes no mesmo tipo e período? | **Não.** Nenhum BR trata do caso, e as duas leituras possíveis são ruins de formas diferentes: aceitar queima duas vagas para uma pessoa só (e em AED, tira a vaga de alguém), e o registro duplicado não significa nada — não há “duas participações” no mesmo mês. A segunda tentativa é recusada com erro em pt-BR. Diferente do 409 *soft* do Almoço (AD-045, dispensável por `force`): lá a duplicata podia ser duas pessoas homônimas de verdade; aqui a comparação é por vínculo de catálogo, então duplicata é sempre erro. |
| **Q7.** “Mês real mais recente” de SVC-006 é o de maior período ou o criado por último? | **O de maior período.** É a leitura literal de “mês” e a que dá resultado estável: se um atendente criou manualmente novembro com capacidade 5, uma inscrição para setembro herda 5, porque 5 é a decisão de capacidade mais atual que a casa tomou. Ordenar por data de criação faria a herança depender da ordem em que alguém mexeu na tela, que não é informação de domínio. Meses **virtuais** nunca são fonte de herança — só os reais, como SVC-006 diz. |
| **Q8.** Criação manual aceita período passado? | **Não.** Recusado, com erro em pt-BR. Criar retroativamente um mês que ninguém pode mais usar (a janela do picker começa no mês atual) só produz documento morto, e o único efeito colateral real seria envenenar a herança de capacidade de Q7 com um valor antigo. Base pré-lançamento, sem histórico a reconstituir. |
| **Q9.** Onde vive a superfície de administração dos meses? | Numa área própria do módulo AF, ligada ao card **“Serviços mensais”** que já existe desabilitado com “em breve” no hub (`frontend/src/routes/(app)/atendimento/+page.svelte`). O card foi colocado lá pela #8a antecipando esta mordida; esta mordida o liga. O **encaminhamento**, por outro lado, vive junto do agendamento realizado — é lá que a jornada J05 o coloca, e é lá que o atendente está quando decide encaminhar. |
| **Q10.** A leitura precisa de `onSnapshot`? | **Não.** O módulo AF lê por `apiFetch` com refetch pós-mutação desde a #8a (AD-038), e a disponibilidade de vaga não é um dado que várias pessoas observam ao mesmo tempo — é consultado por um atendente, no momento em que ele decide. A corrida real (duas inscrições na última vaga) é resolvida pela transação no backend, não por realtime na tela. |
| **Q11.** Mobile ou desktop? | **Mobile-first** nas duas superfícies. O atendente usa o próprio celular no consultório, e é ele quem administra os meses também. A Recepção — a única persona desktop do módulo — não tem ação de serviço mensal nesta mordida. |
| **Q12.** Isso mexe em `firestore.rules` ou em índices? | **Não em regras**: o SPA não lê o Firestore direto neste módulo, toda escrita passa pelo backend. Índices de consulta são decisão de Fase 2 — a Fase 1 só registra que as consultas necessárias são por tipo e período (mês), e por agendamento de origem (o bloqueio de AGD-009). |
| **Q13.** A #9 e esta mordida colidem? | Não em regra de negócio: passe e serviço mensal são independentes, e nenhuma prescrição bloqueia ou é bloqueada por uma inscrição. Colidem em **superfície**: as duas acrescentam ação ao agendamento realizado, e a #9 está em execução em paralelo. É coordenação de execução (Fase 4), não conflito de escopo — registrado aqui para a Fase 2 não desenhar como se o agendamento realizado tivesse uma ação só. |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta (Q1..Q4 decididas pela dona em 2026-08-19; Q5..Q13 resolvidas pelo analyst com justificativa)
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada
