# Delta: af-passes-prescricoes (+ catalogo-pessoas-passes)

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe apenas quando esta feature modifica comportamento existente.
> Brownfield em três frentes: a tela da Recepção (#8a/#8b), o catálogo de pessoas (P1..P11) e as regras de negócio de Passes, escritas antes de o catálogo existir.

## ADICIONADO

Requisitos inteiramente novos.

- **`PrescricaoPasse`** como entidade: série de passes prescrita a uma pessoa a partir de um atendimento realizado, com total prescrito, contador de recebidos, data do último passe e ciclo de vida `ativo` → `concluida` | `cancelado` (PSS-004..009, PSS-018).
- **`PasseSessao`** como entidade: ocorrência individual de passe numa data de sessão, avulsa ou vinculada a uma série, opcionalmente referenciando o agendamento do dia (PSS-010..014, PSS-019).
- **Criação de prescrição restrita por identidade**: só a partir de agendamento `realizado` com voluntário efetivo, e só pela Pessoa que consta como esse voluntário (PSS-004) — primeira restrição do repositório baseada em "ser o titular do registro de origem" para **criar outra entidade**, distinta da trava de edição da #8b.
- **Progressão transacional de série**: registrar passe vinculado incrementa o contador, atualiza a data do último passe e conclui a série ao atingir o total, tudo num commit (PSS-008/009/012).
- **Reversão transacional**: excluir passe vinculado decrementa, recalcula a data do último passe para a do passe anterior e devolve `concluida` → `ativo` quando aplicável (PSS-013/014).
- **Substituição de série na mesma transação**: nova prescrição conclui a anterior ativa, garantindo que nunca existam duas ativas para a mesma pessoa (PSS-007).
- **Conversão avulso → primeiro passe da série**, com confirmação explícita e nunca automática (PSS-015/016/017).
- **Janela de 28 dias como filtro de visibilidade**, sem qualquer alteração de status e sem job/cron (PSS-003).
- **Histórico de passes por pessoa** (só leitura): todas as séries com status e progresso, mais os passes recebidos — inclusive o que a janela de 28 dias oculta da lista.
- **Filtro por nome na lista de check-in com estado vazio acionável** (as duas ações globais alcançáveis sem sair da tela).
- **Sinalização de "já recebeu passe hoje"** em todas as entradas da mesma pessoa na lista, após o primeiro registro do dia.

## MODIFICADO

Requisitos que mudam comportamento existente.
Formato: **comportamento original** → **novo comportamento**

- **`/atendimento/recepcao` exibe a lista de agendamentos de hoje** (uma fonte: `agendamentos` com `date = hoje`) → **exibe a lista de check-in unificada da sessão**, combinando três fontes (agendamentos do dia em `agendado`/`confirmado`/`walk-in`, prescrições ativas dentro da janela de 28 dias, passes avulsos do dia sem agendamento já listado), com tipo visualmente distinguível por entrada e ações por tipo (PSS-001). As ações atuais da tela (confirmar chegada, no-show, encaixe walk-in, atalho de emergencial) permanecem.
- **Card "Passes" do hub de Atendimento desabilitado, rotulado "em breve"** → **habilitado**, levando à gestão de prescrições e ao histórico por pessoa — nunca a uma segunda lista de check-in concorrente com a da Recepção.
- **BR-AF-AGD-015 é uma promessa inerte** (a #8b criou o dado que habilita prescrições e encaminhamentos, mas nada os consome) → **passa a ser operável para passes**; o ponto de entrada da prescrição aparece no agendamento `realizado` com voluntário efetivo, para o próprio voluntário. Encaminhamentos de serviço mensal continuam inertes até a #10.
- **BR-AF-PSS-002 — "Nova pessoa para passe" cria `PasseSessao` avulso para pessoa não listada (nome obrigatório, telefone opcional)** → **a ação resolve a identidade pelo catálogo central**: busca a `Pessoa` existente ou cria uma nova a partir do que foi digitado, e o passe nasce vinculado a ela. Telefone continua opcional — mas como campo da `Pessoa`, não do passe.
- **BR-AF-PSS-005 — `attendeeName` e `phone` são copiados do agendamento para a prescrição** → **a prescrição herda o vínculo com a `Pessoa`** do agendamento de origem (resolvendo a cadeia de mesclagem antes de gravar); nome e telefone deixam de ser campos da prescrição e passam a ser leitura viva do catálogo no momento da resposta. Os demais valores iniciais (0 recebidos, sem data de último passe, `ativo`) permanecem.
- **BR-AF-AGD-021 — "a fonte `PasseSessao` continua futura (Passes ainda não construídos)"** → **fechada**. O autocomplete continua servido pelo catálogo (AD-039 já invertera a regra); `PasseSessao` participa dele por **referenciar** o catálogo, não por ser fonte de lookup paralela. A nota histórica de inversão permanece como histórico, não é reescrita (mesmo precedente do D34 em `design.md`).
- **Mesclagem de duplicatas cobre 4 classes de referência** (reservas, agendamentos, membros, logins — AD-042 D5/D7) → **cobre 9** (7, após a P12 incorporar o achado F10/`mesclagensAnteriores`, mais `prescricoes` e `passes` desta spec), incluindo prescrições e passes: na contagem prévia à mesclagem, no re-apontamento da transação principal, na varredura de reconciliação e na discriminação honesta entre re-apontado e resíduo. O shape único que serve os três papéis (referências existentes / re-apontadas / resíduo) ganha as duas classes em todos eles.
- **Modelo de `PrescricaoPasse` no `docs/design.md`** — campos `attendeeName`, `phone`, `prescritoPorUid`, status `concluido` → **sem campos de identidade** (vínculo com `Pessoa` + join na leitura), autoria por `pessoaId` (AD-041 já trocara o sujeito) e status `concluida`, a grafia que os próprios BRs usam.
- **Modelo de `PasseSessao` no `docs/design.md`** — campos `attendeeName`, `phone`, `registradoPorUid` → **sem campos de identidade**, autoria por `pessoaId`.
- **BR-AF-PSS-019 — a vinculação automática à série ativa é do caminho "Recebeu passe num item de Agendamento"** → **vale por pessoa, em qualquer caminho que não nomeie uma série explicitamente** (inclusive "Nova pessoa para passe"). Sem essa generalização, a pessoa com série ativa **oculta pela janela de 28 dias** recebe passe avulso e a série nunca mais progride — a janela de visibilidade (PSS-003) viraria cancelamento silencioso. Ajusta a leitura de PSS-002/PSS-010: `prescricaoId = null` passa a significar "a pessoa não tinha série ativa", nunca "por qual porta o passe entrou". _(achado no harden — Fase 3, R1-B5)_
- **BR-AF-PSS-001 — a fonte 2 da lista é `PrescricaoPasse` com `status = ativo`** → **mais a série `concluida` cuja conclusão tem passe na própria data D**. Ao pé da letra, a série sumiria da tela no instante seguinte ao passe que a concluiu, levando junto o único caminho de desfazer (o passe está vinculado, então também não reaparece pela fonte 3). A entrada fica em estado terminal até o fim do dia e some sozinha, sem nenhuma escrita e sem mudar status. _(achado no harden — Fase 3, R1-B2)_
- **BR-AF-PSS-001 — fonte 1 da lista é "agendamentos com `status ∈ {agendado, confirmado, walk-in}`"** → **todos os agendamentos da data**. Os três status nomeados dizem quem é *esperado na sessão*, não o que a tela da Recepção mostra: ela hoje exibe e opera `cancelado`, `realizado` e `remarcado`, e filtrar apagaria o emergencial que a própria tela cria (nasce `realizado`), o desfazer de "não compareceu" e o atalho de remarcação. _(achado no harden — Fase 3, R2-BA)_
- **BR-AF-PSS-007 — "nunca existem duas prescrições ativas para a mesma pessoa"** → **ganha o caso da mesclagem de duplicatas**: quando duas `Pessoa`s com série ativa são mescladas, as séries **consolidam numa só** (soma de `totalPrescrito` e `passesRecebidos`, `ultimoPasseEm` = a maior, passes re-apontados, série absorvida marcada com `mergedInto` em vez de apagada, conclusão automática se a soma completar). Antes, a regra só previa o caminho "nova prescrição sobre uma ativa"; a mesclagem podia produzir o estado que ela declara impossível. _(decisão da dona, 2026-08-19, no harden — Fase 3, R2-BB)_
- **Sequência do ROADMAP: "#9 e #10 liberadas; a P3 depois da #9"** → **#9 e P3 fundidas numa spec só** (decisão da dona, 2026-08-19). A P3 deixa de ser mordida separada; o ROADMAP perde a linha `P3. catalogo-pessoas-passes` quando esta spec fechar. A #10 segue independente e liberada.

## REMOVIDO

Requisitos que não se aplicam mais.

- **Nome e telefone como campos próprios de `PrescricaoPasse` e `PasseSessao`.** Nunca chegam a existir: as entidades nascem sem eles (a P3 embutida elimina a fatia intermediária que os teria).
- **A P3 como migração de dado.** Sem snapshot gravado, não há documento a reescrever nem identidade a reconciliar depois — a mordida herdeira da ex-#11 fecha por absorção, não por migração.
- **Passe ou prescrição sem dono.** Não existe caminho — nem de criação, nem de herança — que produza um registro de passe sem vínculo com o catálogo.
- **Autoria por UID de login** nos dois modelos do `design.md` (`prescritoPorUid`, `registradoPorUid`): já estava superseded pela AD-041 no resto do sistema; some aqui também, sem nunca ter sido implementada.

---

## Não muda (registrado para o Critic não procurar)

- `firestore.rules` e os índices de segurança — a leitura continua por `apiFetch`, o SPA não lê as coleções novas diretamente (AD-038 mantido; ver Q5 do `Analyst.md`).
- BR-AF-AGD-009/012 (bloqueio de `realizado` → outro status por inscrição vinculada) — **continuam inertes**; prescrição de passe não bloqueia mudança de status do agendamento. Fecha na #10.
- A trava temporal do agendamento (BR-AF-AGD-013) e todo o comportamento da #8b — prescrever é escrita numa entidade nova e não passa por ela.
- O contrato de `Agendamento`: nenhum campo novo, nenhuma mudança de semântica em `pessoaId`, voluntários ou status.
- O fluxo de `/atendimento/agendamentos` além do ponto de entrada da prescrição.
- O autocomplete do catálogo (`GET /pessoas?nome=` / `?telefone=`) e o `PessoaPicker` — usados como estão.
