# Analyst: af-passes-prescricoes (+ catalogo-pessoas-passes)

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
> Mordida **#9** do [ROADMAP](../ROADMAP.md) **fundida com a P3** (`catalogo-pessoas-passes`) — decisão da dona, 2026-08-19: uma spec só, não duas.
> Depende da #8b (`af-agendamentos-atendente`, arquivada em `specs/archive/2026-08-16-af-agendamentos-atendente/`, AD-044) e da trilha do catálogo (P1/P5/P9/P10/P11 — AD-039, AD-041, AD-043, AD-045, AD-046).

## Objetivo

**Escopo:** Complex

O Atendimento Fraterno sabe registrar **consultas** (quem vem, quando, com quem foi atendido — #8a/#8b), mas não sabe registrar **passes**, que é o que a maior parte das pessoas vem receber na sessão de quarta-feira. Hoje a Recepção opera uma lista que só enxerga agendamentos: quem chega dizendo "vim tomar passe" não existe em lugar nenhum do sistema, e o atendente que acabou de realizar uma consulta não tem como encaminhar a pessoa para uma série de passes semanais. As duas pontas — a porta e o consultório — ficam sem registro.

Esta mordida cria as duas entidades que faltam (`PrescricaoPasse` e `PasseSessao`), a lista de check-in unificada que a Recepção opera na porta, e liga as duas ao catálogo central de pessoas **desde o primeiro registro gravado** (a P3 embutida — ver §Sequenciamento interno).

Papéis atendidos:

- **Recepção** (`roles.atendimento` presente, qualquer valor; **desktop**, computador fixo na porta): opera a lista de check-in de três fontes, confirma chegadas, registra passes recebidos, cria walk-ins e passes avulsos, corrige erros de registro, cancela prescrições, consulta o histórico de uma pessoa.
- **Atendente** (`roles.atendimento = "atendente"`; **mobile-first**, o próprio celular no consultório): prescreve uma série de passes a partir do atendimento que **ele mesmo** realizou, e decide se o passe avulso que a pessoa já recebeu naquele dia conta como o primeiro da série.

**Classificação Complex** (herdada do ROADMAP, mantida após a fusão): três transações com estado derivado que precisam ser reversíveis (progressão, conclusão automática, exclusão com recálculo), uma lista que combina três fontes heterogêneas com regra de exclusão entre elas, e a extensão do catálogo para uma quinta e sexta classe de referência na mesclagem de duplicatas. O Critic deve focar nas transações de progressão/reversão e na lista de três fontes.

## Sequenciamento interno — a P3 embutida (divergência declarada do ROADMAP)

O ROADMAP sugeria **"#9 e #10 liberadas; P3 depois da #9"**, com a P3 (`catalogo-pessoas-passes`, `Small/Medium`) como mordida separada que faria `PasseSessao` passar a referenciar `Pessoa` depois que os passes já existissem. **A dona optou por fundir em vez de sequenciar** (2026-08-19), e o analyst refinou a fronteira assim:

**`PrescricaoPasse` e `PasseSessao` nascem com o vínculo obrigatório ao catálogo — não existe fatia intermediária em que um passe grava nome próprio.** As duas entidades referenciam uma `Pessoa` desde o primeiro documento escrito; `name`/`phone` nunca são persistidos nelas, e sim resolvidos por leitura viva do catálogo no momento da resposta.

Por que a fusão é mais barata que a sequência:

1. **Não há dado a migrar.** Se a #9 fechasse com snapshot próprio, a P3 seria uma migração de dado real (reescrever documentos existentes + reconciliar identidade), exatamente a dívida que a P11 (AD-046) acabou de pagar no Almoço em 2026-08-18. Fundir troca uma migração por uma decisão de modelagem.
2. **Duas regras de negócio de #9 dependem de saber "a mesma pessoa".** PSS-007 (nunca duas prescrições ativas para a mesma pessoa) e PSS-015 (passe avulso do mesmo dia para a mesma pessoa) são inexprimíveis sem uma identidade estável — com snapshot de nome, "a mesma pessoa" viraria comparação de string digitada. A P3 não é um enfeite posterior: ela é a **precondição semântica** de duas regras da própria #9.
3. **É o precedente do repositório, não uma invenção desta spec.** Agendamento (P7/AD-044) e Reserva do Almoço (P11/AD-046) já resolvem identidade por join vivo com `pessoas/{id}`; `Membro` (AD-040) nasceu assim. Um passe com snapshot próprio seria a única entidade nova andando na contramão.

**Consequência documental:** BR-AF-PSS-002 e BR-AF-PSS-005 descrevem hoje nome/telefone livres e "copiados do agendamento"; passam a descrever vínculo com o catálogo. BR-AF-AGD-021 tem uma nota final dizendo *"a fonte `PasseSessao` continua futura (Passes ainda não construídos)"* — essa pendência **fecha aqui**, e fecha por absorção: o autocomplete continua servido pelo catálogo (AD-039 já inverteu a regra), e `PasseSessao` alimenta o catálogo por referenciá-lo, não por ser uma fonte de lookup paralela. O bloco de modelo do `docs/design.md` (PrescricaoPasse/PasseSessao) segue a mesma reescrita.

## Escopo

**Incluído:**

*Prescrição de passes (atendente)*

- **`PrescricaoPasse`** como entidade nova: série de passes prescrita a uma pessoa, com total prescrito, quantos já foram recebidos, quando foi o último e um status de ciclo de vida (`ativo` / `concluida` / `cancelado`).
- Criação **somente** a partir de um agendamento com `status = realizado` **e** `actualVolunteerPessoaId` definido, e **somente pela Pessoa que consta como voluntário efetivo** desse agendamento (PSS-004, BR-AF-AGD-015).
- Total prescrito **≥ 1**; valores zero, negativos ou não-inteiros rejeitados (PSS-006).
- Criar uma prescrição para quem já tem uma **ativa** conclui a anterior **na mesma transação**, registrando quantos passes ela tinha até ali; nunca existem duas ativas para a mesma pessoa (PSS-007).
- **Cancelamento** de prescrição ativa por qualquer voluntário AF, com confirmação prévia (PSS-018).

*Registro de passes (recepção)*

- **`PasseSessao`** como entidade nova: uma ocorrência individual de passe numa data de sessão, vinculada a uma prescrição ou avulsa.
- Passe **avulso** (sem prescrição) criado por qualquer voluntário AF (PSS-010); data da sessão aceita de hoje até 15 dias no passado, qualquer dia da semana (PSS-011).
- Passe **vinculado**: incrementa o contador da prescrição, atualiza a data do último passe e conclui a série automaticamente ao atingir o total — tudo **na mesma transação** (PSS-008/009/012).
- Ação **"Recebeu passe" num item de Agendamento** da lista: registra o passe referenciando o agendamento e, se existir prescrição ativa para a mesma pessoa, vincula-a e incrementa na mesma transação (PSS-019).
- **Exclusão** de passe por qualquer voluntário AF, com confirmação simples; se era vinculado, a transação decrementa o contador, recalcula a data do último passe para a do passe vinculado imediatamente anterior (ou vazio) e reverte `concluida` → `ativo` quando o passe excluído era o que fechara a série (PSS-013/014).
- **Conversão de passe avulso em primeiro passe da série**: ao criar a prescrição, se existir passe avulso do mesmo dia para a mesma pessoa, o sistema oferece vinculá-lo, com **confirmação explícita** (nunca automática); confirmado, a série nasce com 1 passe recebido; recusado, nasce com 0 (PSS-015/016/017).

*Lista de check-in da sessão (recepção)*

- A tela `/atendimento/recepcao` **passa a ser** a lista de check-in unificada, combinando para a data de hoje as **três** fontes de PSS-001 (agendamentos do dia em `agendado`/`confirmado`/`walk-in`; prescrições ativas dentro da janela de 28 dias; passes avulsos do dia, exceto os que referenciam um agendamento já listado), com renderização visualmente distinta por tipo.
- Ações **globais** da lista: **"Nova pessoa para passe"** e **"Walk-in AF"** (PSS-002).
- Ações **por item**: confirmar chegada / no-show (já existentes), "Recebeu passe", excluir passe, cancelar prescrição.
- **Janela de 28 dias**: prescrição ativa sem comparecimento há mais de 28 dias some da lista **sem** ter o status alterado (PSS-003).
- Filtro por nome sobre a lista, com estado vazio que oferece as duas ações globais (jornada J11 da Recepção — a pessoa que não está na lista precisa ser criável sem sair da tela).

*Histórico por pessoa (versão mínima, só leitura)*

- Visualização, a partir do nome na lista de check-in, do histórico de passes de uma pessoa: todas as suas prescrições (ativas, concluídas, canceladas — **inclusive as ocultas pela janela de 28 dias**) e os passes recebidos (jornadas J11/J13/J16 da Recepção).
- Leitura, com **uma** exceção: excluir um passe (PSS-013) também é alcançável daqui. Não é mutação nova — é a mesma da lista de check-in — e esta é a única superfície onde um passe de **data anterior** existe, já que a lista é sempre de um dia só. Sem ela, passe registrado na data errada fica sem conserto assim que o dia vira. Nada mais muta no histórico: não se prescreve, não se cancela série, não se registra passe. _(fronteira fechada no harden — Fase 3, R1-B1)_

*Catálogo de pessoas (a P3 embutida)*

- As duas entidades novas nascem **obrigatoriamente vinculadas** a uma `Pessoa`; identidade exibida (nome/telefone) resolvida por **join vivo** com o catálogo em toda resposta, nunca persistida no documento do passe ou da prescrição.
- "Nova pessoa para passe" resolve a identidade **pelo catálogo** (busca a pessoa existente ou cria uma nova a partir do que foi digitado), do mesmo jeito que o walk-in de AF já faz hoje.
- **A mesclagem de duplicatas passa a re-apontar prescrições e passes** — a contagem de referências que a ferramenta mostra antes de mesclar, o re-apontamento na transação principal e a varredura de reconciliação ganham as duas classes novas.
- Reconhecimento do tombstone nos caminhos de leitura e nos que **herdam** um vínculo de um registro antigo (a prescrição herda o vínculo do agendamento de origem).

*Documentação*

- `docs/business-rules/atendimento-fraterno/passes-e-prescricoes.md`: PSS-002 e PSS-005 reescritos para o vínculo obrigatório; nota de fechamento da P3.
- `docs/business-rules/atendimento-fraterno/agendamentos.md`: a nota final de BR-AF-AGD-021 ("a fonte `PasseSessao` continua futura") fecha.
- `docs/design.md`: blocos de modelo de `PrescricaoPasse`/`PasseSessao` alinhados (sem `attendeeName`/`phone` persistidos, autoria por `pessoaId` desde AD-041), e a fórmula da lista de check-in confirmada.

**Excluído (não-objetivos):**

- **Serviços mensais (#10)** — Irradiação/AED, inscrições, capacidade. O gancho **BR-AF-AGD-009/012** (bloquear `realizado` → outro status quando há inscrição vinculada) **continua inerte** e fecha lá. Prescrição de passe **não** bloqueia mudança de status do agendamento: nenhum BR pede isso, e a reversão de estado dos passes tem caminho próprio (cancelar a prescrição, excluir o passe).
- **Relatório anual de passes** (o "total de passes no ano" que o `design.md` cita como derivável). Esta mordida cria a fonte de verdade; o relatório é mordida própria.
- **Edição de prescrição.** Total prescrito não é editável — errou, cancela e prescreve de novo. Mesmo precedente de `isEmergency` na #8b.
- **Edição de passe.** Um passe só é criado ou excluído; não há correção in-place de data, pessoa ou vínculo.
- **Reabrir prescrição concluída ou cancelada por ação direta.** A única volta de `concluida` → `ativo` é a reversão automática da exclusão do passe que fechou a série (PSS-014). Cancelada não volta.
- **Anotação clínica/espiritual do passe** — o que aconteceu no passe não é registrado; a entidade é de comparecimento.
- **Sincronização realtime** (`onSnapshot`), regra nova em `firestore.rules`, leitura direta do SPA no Firestore. A leitura continua por `apiFetch` + refetch pós-mutação (AD-038, decisão da dona nesta spec — ver §Questões resolvidas Q5).
- **Notificações** a quem prescreveu, à pessoa atendida, ou lembrete de série em aberto.
- **Deduplicação automática** de linhas na lista de check-in: quem tem agendamento **e** prescrição ativa aparece nas duas fontes, que é o que PSS-001 literalmente descreve. O tratamento é de estado visual, não de fusão de linhas (ver §Edge cases).
- **Override administrativo** sobre a restrição "só o próprio voluntário efetivo prescreve" (PSS-004) — mesmo precedente consciente de BR-AF-AGD-016.
- **Backfill / migração de dado.** Banco limpo pré-lançamento; não há passe legado.
- **Paginação** da lista de check-in ou do histórico por pessoa — volumes de uma sessão (dezenas de itens) e de uma pessoa (poucas séries).
- **Alteração do fluxo de agendamentos** (`/atendimento/agendamentos`) além do ponto de entrada da prescrição num agendamento realizado.

## Comportamento

Declarativo — o *como* fica para a Fase 2.

**Lista de check-in da sessão**

- Quando um usuário com acesso ao módulo AF abre a tela da Recepção, o sistema deve exibir a lista de check-in da **data de hoje** (fuso `America/Toronto`), combinando as três fontes de PSS-001 numa visualização única, com o tipo de cada entrada visualmente distinguível.
- Quando um passe avulso do dia referencia um agendamento que já está listado, o sistema **não** deve exibi-lo como entrada separada — a pessoa aparece uma vez, pela entrada do agendamento (PSS-001, fonte 3).
- Quando uma prescrição está ativa mas o último passe (ou, se nunca houve passe, a criação) é anterior a 28 dias da data da lista, o sistema deve **ocultá-la da lista** e **manter** o status `ativo` (PSS-003).
- Quando a lista é exibida, o sistema deve mostrar, na entrada de uma prescrição, o progresso da série (recebidos e total prescrito).
- Quando o usuário filtra a lista por nome e nada corresponde, o sistema deve exibir estado vazio oferecendo as duas ações globais, sem exigir sair da tela.
- Quando o usuário aciona **"Walk-in AF"**, o sistema deve criar um agendamento com status `walk-in` (comportamento que já existe hoje), e ele deve aparecer imediatamente na lista se a data for a de hoje.
- Quando o usuário aciona **"Nova pessoa para passe"**, o sistema deve resolver a identidade pelo catálogo (selecionar pessoa existente ou criar nova a partir do que foi digitado) e registrar um passe avulso para a data informada.
- Quando qualquer mutação da lista é concluída, o sistema deve refletir o novo estado da lista para quem a executou, sem exigir recarga manual da página.

**Prescrição — criação**

- Quando o voluntário efetivo de um agendamento `realizado` aciona a prescrição, o sistema deve criar uma série para a **mesma pessoa vinculada ao agendamento**, referenciando o agendamento de origem, com zero passes recebidos, sem data de último passe e status `ativo`.
- Quando quem aciona a prescrição **não é** a Pessoa registrada como voluntário efetivo daquele agendamento, o sistema deve rejeitar com erro explicativo em pt-BR.
- Quando o agendamento não está `realizado` ou não tem voluntário efetivo definido, o sistema deve rejeitar a criação, e a UI não deve oferecer a ação (defesa em profundidade; a API é a autoridade).
- Quando o total prescrito informado é menor que 1 ou não é um inteiro, o sistema deve rejeitar com erro em pt-BR.
- Quando a pessoa já tem uma prescrição `ativo`, o sistema deve concluí-la **na mesma transação** em que cria a nova, preservando quantos passes ela havia recebido; ao final, exatamente uma prescrição ativa existe para aquela pessoa.
- Quando existe um passe **avulso do mesmo dia** para a mesma pessoa, o sistema deve **perguntar** se ele conta como primeiro passe da nova série, e só vinculá-lo mediante confirmação explícita; confirmado, a série nasce com 1 recebido e a data do último passe é a desse passe; recusado, nasce com 0 e sem data.
- Quando a prescrição é criada, o sistema deve gravar quem prescreveu, e a mutação e o registro de auditoria devem ser commitados atomicamente.

**Prescrição — cancelamento**

- Quando qualquer voluntário AF cancela uma prescrição `ativo`, após confirmação, o sistema deve marcá-la `cancelado` e removê-la da lista de check-in, preservando os passes já registrados.
- Quando a prescrição alvo não está `ativo` (já concluída ou já cancelada), o sistema deve rejeitar o cancelamento com erro em pt-BR.

**Passe — registro**

- Quando qualquer voluntário AF registra um passe **avulso**, o sistema deve criá-lo sem vínculo com prescrição, para a pessoa e a data informadas.
- Quando a data da sessão informada é futura ou anterior a 15 dias, o sistema deve rejeitar com erro em pt-BR (janela igual à do walk-in, BR-AF-AGD-004).
- Quando o usuário aciona "Recebeu passe" numa entrada de **prescrição**, o sistema deve, **na mesma transação**: criar o passe vinculado, incrementar o contador da série, atualizar a data do último passe e — se o contador atingir o total prescrito — marcar a série `concluida`.
- Quando o usuário aciona "Recebeu passe" numa entrada de **agendamento**, o sistema deve criar o passe referenciando esse agendamento; se a mesma pessoa tem prescrição `ativo`, deve vinculá-lo a ela e aplicar a mesma transação de progressão do item anterior; se não tem, o passe nasce avulso.
- Quando uma série é concluída pelo passe recém-registrado, o sistema deve sinalizar a conclusão a quem registrou e a entrada deve sair da lista de check-in a partir daí.
- Quando a pessoa **já recebeu um passe na data da lista**, o sistema deve indicar isso em **todas** as entradas dela na lista e não deve oferecer novamente a ação de registrar passe (a API não bloqueia; a proteção contra duplo registro é da UI — ver §Questões resolvidas).

**Passe — exclusão**

- Quando qualquer voluntário AF exclui um passe, após confirmação simples, o sistema deve removê-lo.
- Quando o passe excluído era **avulso**, nenhum contador é afetado.
- Quando o passe excluído era **vinculado**, o sistema deve, **na mesma transação**: decrementar o contador da prescrição, recalcular a data do último passe como a do passe vinculado imediatamente anterior (ou deixá-la vazia se não houver nenhum), e reverter o status de `concluida` para `ativo` quando o passe excluído era o que havia fechado a série.
- Quando a reversão devolve a prescrição a `ativo`, ela deve voltar a aparecer na lista de check-in se cair dentro da janela de 28 dias.

**Identidade e catálogo**

- Quando uma prescrição ou um passe é criado, o sistema deve exigir vínculo com uma `Pessoa` do catálogo; ausência de vínculo é erro, nunca um registro sem dono.
- Quando qualquer resposta carrega uma prescrição ou um passe, o nome e o telefone devem vir do catálogo **no momento da resposta**, nunca de cópia gravada no registro.
- Quando a `Pessoa` vinculada foi absorvida por uma mesclagem, o sistema deve exibir a identidade da pessoa **canônica**; quando um vínculo herdado (do agendamento de origem para a prescrição) aponta para uma pessoa absorvida, o sistema deve gravar a **canônica**, nunca o registro absorvido.
- Quando a `Pessoa` vinculada não existe mais, o sistema deve exibir o mesmo marcador de identidade órfã já usado nos outros módulos, sem derrubar a listagem.
- Quando duas `Pessoa`s são mescladas, o sistema deve re-apontar as prescrições e os passes da absorvida para a canônica, contá-los na comparação prévia à mesclagem, e reportá-los honestamente entre re-apontados e resíduo — pelo mesmo mecanismo que já cobre reservas, agendamentos, membros e logins.
- Quando o sistema compara "a mesma pessoa" para decidir prescrição ativa duplicada (PSS-007), passe avulso do dia convertível (PSS-015) ou prescrição ativa a vincular (PSS-019), a comparação deve ser pelo **vínculo canônico com o catálogo**, nunca por nome digitado.

**Histórico por pessoa**

- Quando o usuário aciona o nome de uma pessoa na lista de check-in, o sistema deve exibir o histórico dela: todas as prescrições, com status e progresso, e os passes recebidos com suas datas.
- Quando a pessoa tem prescrição ativa **oculta pela janela de 28 dias**, o histórico deve exibi-la — é o único lugar do sistema em que esse estado é visível.

## Regras e restrições

- **Gate de módulo antes de qualquer I/O**: toda operação exige `roles.atendimento` presente (qualquer valor — BR-ACL); a checagem acontece antes de qualquer leitura ou escrita no Firestore.
- **A identidade do ator vem exclusivamente do middleware**, nunca do corpo da requisição, e é a **Pessoa** do ator (`pessoaId`), não o UID do login (AD-041). Consequência aceita e já precedente na #8b: dois logins Google da mesma Pessoa são a mesma pessoa para efeito de "só o próprio voluntário efetivo prescreve".
- **A restrição de PSS-004 é de identidade, não de papel corrente nem de tempo.** Quem prescreve é a Pessoa que consta como voluntário efetivo do agendamento; a validação do papel `atendente` aconteceu na escrita daquele campo (BR-AF-AGD-012) e não é re-verificada aqui — mesmo precedente de BR-AF-AGD-016. A trava temporal do agendamento (BR-AF-AGD-013) **não** governa a prescrição: prescrever é escrita numa entidade nova, e a restrição de PSS-004 já é mais estrita que a trava (não expira, e sempre foi só do próprio).
- **Toda mutação de estado commita mutação + auditoria na mesma operação atômica** (AD-002), sem exceção: criação/cancelamento de prescrição, criação/exclusão de passe, conclusão automática e reversão.
- **Progressão e reversão são transacionais e nunca parciais.** O contador da série só muda junto com a criação ou a exclusão do passe que a causa; não existe caminho que altere o contador diretamente (PSS-008).
- **Nunca duas prescrições ativas para a mesma pessoa** — invariante verificada dentro da mesma transação que cria a nova, não antes dela.
- **Leitura antes de escrita** dentro de cada transação (exigência do client Go), como já é disciplina no repositório.
- **Vínculo com o catálogo é obrigatório** nas duas entidades novas; identidade nunca é persistida no registro (precedente P7/AD-044 e P11/AD-046).
- **Janela de datas**: passe aceita de hoje até 15 dias no passado, qualquer dia da semana (PSS-011); data futura é rejeitada, como no walk-in (BR-AF-AGD-004).
- **Janela de 28 dias é de visibilidade, jamais de status** (PSS-003) — nenhum processo altera status por decurso de prazo; não há job/cron nesta mordida.
- **Leitura por `apiFetch` + refetch pós-mutação**; nenhuma mudança em `firestore.rules`, nenhum listener no SPA (AD-038 mantido — a decisão que o AD-038 delegou a esta mordida está tomada em §Questões resolvidas Q5).
- **Strings de UI e mensagens de erro da API em pt-BR**; datas ISO-8601 no wire e `dd/MM/yyyy` na UI.
- **Mobile vs desktop**: a lista de check-in é **desktop-first** (Recepção, computador fixo na porta — decisão de persona registrada); a prescrição é **mobile-first** (atendente com o próprio celular); o histórico por pessoa é alcançado pelas duas e precisa funcionar nos dois. Sem tablets.
- **Feature de browser com mutação exige smoke e2e Playwright do caminho feliz** (AD-023, L-001); os papéis `voluntario` e `atendente` do módulo AF já existem no seed de e2e desde a #8a/#8b.
- **Defesa em profundidade na UI**: ocultar/desabilitar ação que a API rejeitaria (prescrever em agendamento não realizado, prescrever agendamento de outro voluntário, registrar passe já registrado no dia) — sem nunca tratar isso como a barreira real.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Pessoa tem agendamento do dia **e** prescrição ativa | Aparece nas duas fontes, em duas entradas (literal de PSS-001). Registrado o passe por qualquer uma delas, **ambas** passam a indicar "já recebeu passe hoje" e a ação some das duas |
| "Recebeu passe" na entrada do **agendamento**, com prescrição ativa | Passe criado referenciando o agendamento **e** vinculado à prescrição; contador incrementa na mesma transação (PSS-019) |
| "Recebeu passe" na entrada do **agendamento**, sem prescrição ativa | Passe criado referenciando o agendamento, avulso. **Não** aparece como entrada separada na lista (fonte 3 o exclui) |
| Passe registrado leva a série ao total | Prescrição vira `concluida` na mesma transação; conclusão sinalizada a quem registrou. A entrada **permanece na lista até o fim do dia**, em estado terminal e sem a ação de registrar passe, para que o desfazer continue alcançável; some sozinha no dia seguinte _(fechado no harden — R1-B2)_ |
| Pessoa com série ativa **oculta pelos 28 dias** aparece na porta e recebe passe | O passe **vincula** à série oculta e a faz progredir — a vinculação automática vale por pessoa, em qualquer caminho que não nomeie uma série, não só no caminho do agendamento (PSS-019). "Avulso" passa a significar "a pessoa não tinha série ativa" _(fechado no harden — R1-B5)_ |
| Excluir o passe que concluiu a série | Contador decrementa, status volta a `ativo`, data do último passe recua para a do passe anterior; a entrada reaparece na lista se estiver dentro dos 28 dias |
| Excluir o **único** passe de uma série | Contador vai a 0 e a data do último passe fica vazia; a visibilidade volta a ser medida pela data de criação da prescrição |
| Excluir passe avulso | Some; nenhum contador afetado |
| Excluir passe avulso **que havia sido convertido** em primeiro da série | É um passe vinculado — segue a reversão completa (decrementa, recalcula, reverte status se aplicável) |
| Nova prescrição para quem já tem uma ativa | A anterior vira `concluida` na mesma transação, com o total recebido até ali preservado; nunca duas ativas |
| Nova prescrição, existe passe avulso do dia, atendente **recusa** vincular | Série nasce com 0 recebidos; o passe avulso continua avulso e continua na lista do dia |
| Nova prescrição, existe passe avulso do dia, atendente **confirma** | Passe passa a pertencer à série; série nasce com 1 recebido e data do último passe = a desse passe |
| Existe passe do dia **já vinculado à série anterior** ao prescrever a nova | Não é oferecido para conversão (a oferta é só de avulso, PSS-015); permanece na série antiga, que é concluída com ele contado |
| Prescrição ativa há mais de 28 dias sem passe | Sumida da lista, `status` intacto (PSS-003); visível no histórico por pessoa; registrar um passe para ela (via histórico ou nova entrada do dia) a traz de volta |
| Pessoa não está na lista e não é achada pelo filtro | Estado vazio com as duas ações globais; escolher "passe" ou "walk-in" é decisão do operador na porta (jornada J12) |
| Voluntário que não é o efetivo tenta prescrever | Rejeitado com erro pt-BR; a UI não oferece a ação naquele agendamento |
| Agendamento `realizado` **sem** voluntário efetivo | Prescrição indisponível (BR-AF-AGD-015); nenhuma ação oferecida |
| Agendamento **emergencial** realizado com voluntário efetivo | Prescrição disponível normalmente — emergencial nasce `realizado` (BR-AF-AGD-005); nada em PSS-004 o exclui |
| Papel `atendente` do voluntário efetivo revogado depois | Ele continua podendo prescrever sobre o próprio agendamento enquanto tiver acesso ao módulo; perdido o acesso ao módulo, o gate de módulo barra — sem override admin |
| Agendamento já **travado** (BR-AF-AGD-013) e o voluntário efetivo prescreve | Aceito — prescrever não é editar o agendamento; a trava não alcança a entidade nova, e PSS-004 já restringe ao próprio |
| Status do agendamento muda de `realizado` para outro **depois** de prescrito | Aceito (AGD-009 segue inerte até a #10). A prescrição permanece; desfazer é cancelá-la explicitamente |
| Total prescrito = 0, negativo ou fracionário | Rejeitado com erro pt-BR (PSS-006) |
| Data de passe futura | Rejeitada |
| Data de passe com 16 dias | Rejeitada; 15 dias é aceito |
| Pessoa vinculada foi mesclada em outra | Prescrições e passes re-apontados pela mesclagem; a lista e o histórico mostram a identidade canônica; o vínculo herdado do agendamento é gravado já resolvido |
| Mesclagem de duas pessoas que têm **série ativa cada** | As duas séries **consolidam numa só**: total prescrito e passes recebidos somam, os passes das duas passam a apontar para a sobrevivente, a absorvida fica registrada como tal (não é apagada), e a série conclui automaticamente se a soma a completar. O invariante de PSS-007 continua valendo depois da mesclagem _(decisão da dona, 2026-08-19, no harden — R2-BB)_ |
| Pessoa vinculada apagada (vínculo órfão) | Marcador de identidade órfã já usado nos outros módulos; a lista **não** quebra |
| Dois passes avulsos no mesmo dia para a mesma pessoa | Ambos existem (a API não bloqueia); a UI já sinalizava "recebeu hoje" — a correção é excluir o excedente |
| Cancelar prescrição já `concluida` ou já `cancelado` | Rejeitado com erro pt-BR |
| Cancelar prescrição com passes já registrados | Aceito; os passes permanecem no histórico, o contador não é zerado |
| Prescrição cancelada e pessoa volta a receber passe | O passe nasce avulso (não há série ativa a vincular) |
| Sessão sem nenhum agendamento, prescrição ou passe do dia | Lista vazia com as duas ações globais disponíveis |
| Excluir um passe de outra data pelo histórico | Aceito — a exclusão é sobre o passe, não sobre a lista do dia; a reversão transacional é a mesma |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| **Q1** — `PrescricaoPasse`/`PasseSessao` nascem com vínculo obrigatório ao catálogo e identidade por join, ou com snapshot como os BRs descrevem hoje? | **Vínculo obrigatório desde o dia 1, identidade só por join vivo** (dona, 2026-08-19). A P3 entra embutida, não como migração posterior. PSS-002/005 e o bloco de modelo do `design.md` são reescritos nesta mordida. Racional completo em §Sequenciamento interno |
| **Q2** — Mesclar duplicatas re-aponta prescrições e passes? | **Sim, no escopo desta mordida** (dona, 2026-08-19). A contagem prévia, o re-apontamento transacional e a varredura de reconciliação passam a cobrir as duas classes novas, além das quatro atuais. Sem isso, mesclar uma pessoa partiria o histórico de passes dela no registro absorvido |
| **Q3** — Onde vive a lista de check-in? | **`/atendimento/recepcao` vira a lista de check-in unificada** (dona, 2026-08-19). Uma tela só na porta, como as jornadas J01/J14 da Recepção descrevem. O card "Passes" do hub, hoje desabilitado, passa a levar à gestão de prescrições e ao histórico — **não** a uma segunda lista concorrente |
| **Q4** — Tela de histórico por pessoa entra ou é não-objetivo? | **Entra, versão mínima só leitura** (dona, 2026-08-19). Sem ela, a janela de 28 dias (PSS-003) cria um estado que a Recepção não enxerga de lugar nenhum: a pessoa some da lista e ninguém descobre que ela tem série ativa. Jornadas J11/J13/J16 dependem dela |
| **Q5** — A lista precisa de realtime (`onSnapshot`)? | **Não — `apiFetch` + refetch pós-mutação** (dona, 2026-08-19). Fecha a decisão que o AD-038 delegou explicitamente a esta mordida. Nenhuma mudança em `firestore.rules`, nenhum listener, nenhum índice para leitura do SPA. A Recepção é um computador fixo; o que o atendente prescreve do celular aparece no próximo refresh da porta |
| Duas linhas para quem tem agendamento **e** prescrição — bloquear o segundo passe no servidor? | **Não bloquear** (proposta do analyst, aceita 2026-08-19). Nenhum BR proíbe dois passes no mesmo dia, e inventar a proibição criaria regra sem fonte. A proteção é de UI: registrado o passe do dia, todas as entradas da pessoa mostram "já recebeu hoje" e a ação some. Erro real se corrige excluindo o passe (PSS-013) |
| Data de passe **futura** é aceita? | **Não.** PSS-011 só fala do passado ("até 15 dias"); a interpretação literal deixaria futuro livre, o que não faz sentido para um registro de comparecimento. Espelha a janela do walk-in (BR-AF-AGD-004: sessão atual até 15 dias atrás) |
| Quem pode registrar passe **vinculado** — só atendente? | **Qualquer voluntário AF.** PSS-010 libera explicitamente o avulso e PSS-012 não restringe o vinculado; registrar comparecimento é trabalho da porta, e a Recepção pode ser `voluntario`. A restrição de papel/identidade existe só na **criação da prescrição** (PSS-004) |
| Prescrever expira com a trava do agendamento (BR-AF-AGD-013)? | **Não.** A trava governa escritas no `Agendamento`; prescrever cria entidade nova. E PSS-004 já é mais estrito: sempre foi só do próprio voluntário efetivo, com ou sem janela |
| "A mesma pessoa" em PSS-007/015/019 é o quê, exatamente? | **O vínculo canônico com o catálogo** (cadeia de mesclagem resolvida), nunca o nome digitado. É a razão semântica de a P3 vir junto e não depois |
| Vínculo herdado do agendamento que virou tombstone: rejeita ou resolve? | **Resolve para a canônica e grava a canônica.** Precedente direto de AD-046 item 5 (a herança de `pessoaId` no split da reserva): rejeitar tornaria a herança inútil justamente no caso mais comum — registro antigo cuja `Pessoa` foi mesclada depois. Os caminhos de **criação a partir de picker** continuam rejeitando tombstone (D16 intacto) |
| Grafia do status de série concluída — `concluida` ou `concluido`? | **`concluida`** (feminino, concorda com "prescrição"), como os BRs PSS-007/009/012/014 escrevem. O `design.md` diz `concluido` num bloco de modelo; é ele que se alinha, não o contrário |
| Prescrição bloqueia mudança de status do agendamento, como a inscrição de serviço mensal fará? | **Não.** BR-AF-AGD-009/012 falam exclusivamente de `InscricaoServicoMensal`; estender aos passes seria regra nova sem fonte. O gancho segue inerte até a #10 |
| Como a lista é ordenada? | **Agendamentos primeiro, por slot** (walk-ins e emergenciais sem slot ao final do grupo), depois **prescrições e passes avulsos, por nome**. Ordem estável e previsível para operar a porta; `design.md` já sugeria "por nome ou slot" sem fechar |
| Paginação da lista ou do histórico? | **Não.** Uma sessão tem dezenas de itens; uma pessoa tem poucas séries. Reavaliar só se o volume real desmentir |
| Precisa de job/cron para a janela de 28 dias? | **Não.** É filtro de leitura sobre a data da lista; PSS-003 é explícito que o status **não** muda |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (Recepção na porta + Atendente no consultório; fecha BR-AF-AGD-015, que a #8b só habilitou)
- [x] Fronteiras de escopo explícitas — inclusos e não-objetivos, com a fusão #9+P3 justificada em §Sequenciamento interno
- [x] Todas as ambiguidades resolvidas — 5 pela dona (2026-08-19) + 1 proposta do analyst aceita + 10 interpretações do analyst registradas para confirmação no gate
- [x] Comportamento declarativo, não prescritivo (sem tipos, rotas ou coleções)
- [x] Edge cases identificados — 28 cenários, com foco nas transações de progressão/reversão e nas três fontes da lista
- [x] Não-objetivos previnem scope creep (#10 e o gancho AGD-009, relatório anual, edição de prescrição/passe, realtime, notificações, override admin, backfill)
- [x] Decisão mobile vs desktop registrada (lista de check-in desktop-first; prescrição mobile-first; histórico nos dois)
