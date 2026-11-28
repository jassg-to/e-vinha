# Agendamentos — Atendimento Fraterno

Prefixo: `BR-AF-AGD`

Sessões ocorrem toda quarta-feira das 18:00 às 20:00. Cada sessão comporta até 6 consultas distribuídas em 4 slots de horário (recomendado até 2 por slot — acima disso a UI avisa, não bloqueia), mais walk-ins ilimitados.

---

## Criação

**BR-AF-AGD-001** — A data do agendamento DEVE ser uma quarta-feira, exceto quando `isEmergency = true`.

**BR-AF-AGD-002** — O slot DEVE ser um dos quatro fixos: `18:10`, `18:35`, `19:00`, `19:30`. Exceto quando `isEmergency = true`, que não exige slot.

**BR-AF-AGD-003** — Para uma dada combinação `(date, slot)`, o RECOMENDADO é no máximo 2 agendamentos com `status ≠ cancelado`. Não é limite rígido: a API aceita criação ou edição acima disso, e a UI de agendamentos avisa antes de salvar (confirmação em dois passos) quando o slot já tem 2 ou mais. O importador aceita sem aviso. Sem teto; o número 2 é fixo. (Revisada em 2026-10-06, AD-072 — antes a API rejeitava.)

---

## Walk-ins

**BR-AF-AGD-004** — Walk-ins (`status = walk-in`) NÃO exigem slot. A data pode ser a sessão atual ou até 15 dias no passado. Qualquer dia da semana é aceito — a restrição a quartas-feiras não se aplica a walk-ins. _(Nota 2026-09-04: existe um caminho de carga histórica — o importador de dados reais 2026 — em que o limite de 15 dias no passado é suspendível por configuração nomeada, com default `aplicar` idêntico ao de produção; o limite futuro nunca é suspensível. Ver AD-051 em `specs/STATE.md`.)_

---

## Agendamentos Emergenciais

**BR-AF-AGD-005** — Agendamentos emergenciais (`isEmergency = true`) aceitam qualquer data, não exigem slot e são criados diretamente com `status = realizado`.

**BR-AF-AGD-006** — Em agendamentos emergenciais, `actualVolunteerPessoaId` é opcional. Se informado, DEVE referenciar uma `Pessoa` com `roles.atendimento = "atendente"` (AD-041) e aplica travamento imediatamente (ver `BR-AF-AGD-013`).

---

## Status e Transições

**BR-AF-AGD-007** — Os status possíveis são: `agendado`, `confirmado`, `walk-in`, `realizado`, `cancelado`, `remarcado`, `no-show`.

**BR-AF-AGD-008** — O sistema NÃO exige rigidez de transição de estados. Qualquer status PODE ser alterado para qualquer outro, com a exceção de `BR-AF-AGD-009`.

**BR-AF-AGD-009** — Dois gatilhos, uma recusa (409): (1) alterar o `status` de `realizado` para qualquer outro, ou (2) trocar ou remover o `actualVolunteerPessoaId` de um agendamento `realizado` (inclusive via `{"actualVolunteerPessoaId": null}` ou `""`) — os dois são bloqueados pela API se o agendamento possuir `InscricaoServicoMensal` vinculada. O usuário deve cancelar as inscrições vinculadas primeiro.

> **Por que os dois campos** *(Analyst Q4, decisão da dona, 2026-08-19)*. A letra original do BR só falava de `status`, mas `BR-AF-SVC-009` amarra a inscrição a **quem** era o voluntário efetivo — trocar esse campo com a inscrição viva faria a procedência apontar, em silêncio, para alguém que nunca a criou, e "só o próprio voluntário efetivo inscreve" deixaria de ser verificável a posteriori. As duas recusas usam a mesma mensagem e a mesma instrução. Não bloqueia: PATCH de outro campo (observação/data), troca para a **mesma** Pessoa, e a cura de carona pós-mesclagem (campo ausente do PATCH). Uma PATCH que troca o voluntário **e** sai de `realizado` ao mesmo tempo devolve o 400 pré-existente ("voluntário efetivo só pode ser registrado em atendimento realizado"), não este 409 — a validação de campo roda antes do gancho.

**BR-AF-AGD-010** — Ao marcar o status como `remarcado`, o sistema DEVE oferecer um atalho para abrir o formulário de novo agendamento pré-preenchido com nome, contato e `pessoaId` do atendido — o vínculo com o catálogo já resolvido não precisa ser re-buscado pelo operador _(agendamento-pessoa-obrigatoria)_.

---

## Voluntário Planejado

**BR-AF-AGD-011** — O campo `plannedVolunteerPessoaId` é opcional e representa o voluntário preferido para continuidade de caso. Quando informado, DEVE referenciar uma `Pessoa` com `roles.atendimento = "atendente"` (AD-041). Não aplica travamento — é apenas uma indicação de preferência, sem efeito no controle de acesso.

---

## Atendente e Travamento Pós-Atendimento

**BR-AF-AGD-012** — `actualVolunteerPessoaId` é opcional ao marcar `realizado`. Quando informado, DEVE referenciar uma `Pessoa` com `roles.atendimento = "atendente"` (AD-041).

**BR-AF-AGD-013** — O travamento do registro entra em vigor às **00:00 (fuso `America/Toronto`) do dia `date + 2`**. Interpretação decidida pela dona do produto em 2026-07-09: o agendamento permanece editável durante todo o dia `date` e todo o dia seguinte (`date + 1`) — a fronteira em `date + 2` garante pelo menos 24 horas de janela após qualquer momento da sessão, não apenas após o horário exato do slot. Durante essa janela, qualquer voluntário com acesso ao módulo AF PODE editar o agendamento, mesmo que `actualVolunteerPessoaId` esteja definido (exceto agendamentos emergenciais — `BR-AF-AGD-006` — cujo travamento é imediato, sem janela). Após a fronteira, somente a `Pessoa` identificada como `actualVolunteer` PODE editar ou cancelar esse agendamento. Detalhamento técnico (função pura `isLockedAt`, cobertura de fronteiras de DST) e log da decisão em `specs/af-agendamentos-atendente/Architect.md`. _(catalogo-pessoas-consistencia, P12, F2)_ **A titularidade da trava atravessa a cadeia de mesclagem:** o gate compara o ator com o id **canônico** do `actualVolunteer`, resolvido pela cadeia no momento da checagem — uma atendente cuja `Pessoa` foi absorvida numa mesclagem continua sendo a titular e continua conseguindo editar o próprio agendamento travado (antes desta mordida, ela levava `403` porque o id gravado já não era o mesmo id do login dela). Um `actualVolunteer` com cadeia **irrecuperável** (elo apagado) não destrava o registro para ninguém — o gate nunca trata "não resolveu" como "bate com qualquer um".

**BR-AF-AGD-014** — Sem `actualVolunteerPessoaId`, qualquer voluntário com acesso ao módulo AF PODE continuar editando o registro mesmo após `status = realizado`.

**BR-AF-AGD-015** — Prescrições de passe e encaminhamentos para serviços mensais SOMENTE ficam disponíveis em agendamentos com `status = realizado` e `actualVolunteerPessoaId` definido.

**BR-AF-AGD-016** — Se o `actualVolunteer` identificado tiver seu acesso revogado posteriormente, o registro permanece travado sem mecanismo de override admin. Aceito conscientemente — correções com mais de uma semana de atraso são extremamente raras na prática do JASSG.

---

## Edição e Cancelamento

**BR-AF-AGD-017** — Qualquer usuário com acesso ao módulo AF PODE editar ou cancelar agendamentos com `status ≠ realizado`.

**BR-AF-AGD-018** — Cancelamento DEVE exibir diálogo de confirmação antes de prosseguir.

**BR-AF-AGD-019** — Ao editar `date` ou `slot` de um agendamento existente, ou reativar um cancelado, a UI DEVE reaplicar o aviso de ocupação de BR-AF-AGD-003 (sem bloquear). Editar só outros campos não avisa. (Revisada em 2026-10-06, AD-072.)

---

## Contato e WhatsApp

**BR-AF-AGD-020** — O campo `contact` (renomeado de `phone`, feature `contato-whatsapp-pessoa`, D1) é string livre. A API NÃO valida o formato — aceita qualquer string, **mas a normaliza ao gravar**: quando o valor classifica como **telefone** e **canoniza** (`pessoas.CanonPhone`), é gravado em **E.164 puro** (`+14165551234`); username, `ig:`, texto livre e telefone que não canoniza (ex.: `555-1234`, `+1 416 555`) são gravados **como vieram** (só `trim`). A normalização é feita no service (`pessoas.NormalizarContato`/`DerivarContato`) e vale para todo caminho de escrita (criar, editar, preencher pela importação, mesclar) e para `membros.telefone` (telefone de filiação). Na **tela** o telefone aparece **formatado** (`+1 (AAA) PPP-NNNN`, `+55 (DD) 9NNNN-NNNN`, `+55 (DD) NNNN-NNNN`); qualquer outro valor aparece como está. _(telefone-padrao-busca-final, 2026-11-28 — supersede o "gravado exatamente como veio" original e a nota do quick fix de 2026-09-23 de que "o contato cru continua gravado como veio; a inferência só vale para a chave": a inferência de país agora vale também para o valor gravado, com a correção dos 11 dígitos — sem `+`, 11 dígitos começando com `1` e 3º dígito ≠ `9` é `+1`, os demais 11 dígitos são `+55`.)_ A UI classifica o valor (`classificarContato`, `$lib/contato.ts`, espelhado em Go por `pessoas.ClassificarContato`) e monta o link correspondente:

| Valor do contato | Destino |
|---|---|
| Só dígitos, ou começa com `+` | **WhatsApp por número** — heurística de inferência de país e aviso fora de `+1`/`+55` preservados |
| `@<username>` | **WhatsApp por username** (`wa.me/<handle>`) — o `@` é removido antes de montar o link; caixa baixada |
| `<username>` pelado, casando a gramática oficial (3–30 chars, minúsculas/dígitos/`.`/`_`, ao menos uma letra, sem espaço) | **WhatsApp por username** |
| `ig:<handle>` (case-insensitive) | **Instagram** (`instagram.com/<handle>`) |
| Qualquer outra coisa | **Texto livre, sem link** |

O `@` **deixou de significar Instagram** (decisão da dona, 2026-09-16): é assim que um username de WhatsApp é copiado/compartilhado, e WhatsApp é o canal de trabalho real do JASSG. Instagram passa a exigir o marcador explícito `ig:`. Ruptura reconhecida e aceita para contatos `@handle` cadastrados antes desta mudança — o valor gravado não muda, só o destino do link (ver `specs/STATE.md`, AD da feature).

---

## Autocomplete de Nome e Contato

**BR-AF-AGD-021** — O sistema DEVE sugerir pessoas já cadastradas ao digitar em campos de nome ou contato. A sugestão é servida pelo **catálogo central de pessoas** (entidade `Pessoa`, coleção `pessoas`) via **`GET /pessoas?q=<texto>`** (telefone-padrao-busca-final: o **servidor** decide a estratégia a partir do texto — nome por prefixo; telefone completo que canoniza por igualdade de `phoneKey`; **final do telefone** por prefixo de `phoneKeyRev` quando a entrada tem **4 ou mais dígitos**, sem `+` e não canoniza; username por igualdade de `usernameKey`, com ou sem `@` e sem diferenciar maiúsculas; um username pelado como `maria` busca **também** por nome; entrada que não casa estratégia nenhuma — ex.: menos de 4 dígitos, `+` incompleto — devolve `[]` sem varrer a coleção; `q` ausente ou vazio → 400). `?nome=` e `?contato=` **foram removidos**. O `PessoaPicker` é uma **omnibar**: uma única caixa que busca por nome ou telefone (rótulo padrão "Buscar pessoa por nome ou telefone"); "Criar pessoa" abre os campos Nome e Contato já preenchidos com o que foi digitado. O operador vincula a uma `Pessoa` existente ou cria uma nova a partir do que digitou; o `Agendamento` referencia a `Pessoa` via `pessoaId`. _(agendamento-pessoa-obrigatoria, 2026-08)_ `pessoaId` é **obrigatório** em `POST /atendimento/agendamentos` — não há mais criação sem vínculo. `name`/`contact` deixaram de ser snapshot gravado no documento: passam a ser leitura viva (join) da `Pessoa` vinculada no momento da resposta (`GET`/`POST`/`PATCH`), nunca persistidos em `agendamentos/{id}`. Um `pessoaId == ""` só ocorre em dado legado pré-lançamento (anterior a esta mordida) — a listagem trata esse caso, e o de `pessoaId` órfão (documento apagado), com o mesmo placeholder de identidade `"(pessoa não encontrada)"` usado por `Membro`/`MembroView`, sem quebrar a query em lote. _(catalogo-pessoas-merge; realocada por catalogo-pessoas-crud, P9)_ A ferramenta de mesclagem de duplicatas do catálogo re-aponta esse `pessoaId` quando a `Pessoa` vinculada é absorvida — sem tocar em nenhuma outra semântica do `Agendamento`, esta regra intacta. A ferramenta deixou de ser **administrativa**: saiu do painel admin (`/admin/pessoas`, rota deletada) e passou a ser uma seção da tela de catálogo em `/membros/pessoas`. O gate de servidor é o mesmo de sempre (`BR-ACL-019`, `roles.gestao`); só a superfície mudou de casa. _(catalogo-pessoas-consistencia, P12, F2)_ **Esta regra foi escrita antes de os dois campos de voluntário existirem — passa a cobrir os TRÊS**: a mesclagem re-aponta igualmente `plannedVolunteerPessoaId` e `actualVolunteerPessoaId`, contados como duas classes próprias em `Referencias` (`voluntariosPrevistos`/`voluntariosEfetivos`) ao lado da classe de `pessoaId` do atendido. Os dois campos de voluntário também são resolvidos pela cadeia na leitura (`ResolveChainSoft`) e curados de carona (A4) sempre que o `UpdateAgendamento` já regrava o documento por outro motivo, com o mesmo sufixo de audit condicional documentado em `BR-ALM-RSV-027` para a reserva do Almoço.

_(vinculo-editavel, P10)_ **`pessoaId` passa a ser mutável via `PATCH /atendimento/agendamentos/{id}` — só troca, nunca remoção.** Semântica de três estados (AD-003): chave `pessoaId` ausente no corpo = *no-op* (preserva o vínculo atual); `null` ou `""` presente = **400 "pessoa é obrigatória"** — a EXCEÇÃO entre os campos deste PATCH, porque `pessoaId` continua obrigatório desde a P7 e este endpoint não tem caminho de remoção; um id válido = troca, resolvendo a cadeia de mesclagem antes de gravar (mesmo tratamento do tombstone que `BR-ALM-RSV-027` documenta para a reserva do Almoço — nunca grava o registro absorvido). A resposta do PATCH traz `name`/`contact` já da `Pessoa` **nova** (re-join após a troca, não o valor pré-patch). Trocar para a mesma `Pessoa` já vinculada é *no-op* bem-sucedido, sem menção no `audit` — só uma troca que de fato muda o `pessoaId` é auditada.

**Dois caminhos explícitos e nunca ambíguos** (decisão da dona, 2026-08-16 — Q1 da spec `vinculo-editavel`): corrigir o **nome/telefone** da `Pessoa` vinculada é o `PATCH /pessoas/{id}` já existente (P9), persistido **na hora**, independente do "Salvar" do agendamento — **não desvincula**, é uma escrita num recurso diferente (`Pessoa`, não `Agendamento`). Trocar a `Pessoa` vinculada é a mutação de `pessoaId` deste PATCH, que só persiste no "Salvar" do formulário, junto com data/slot/status. Os dois nunca compartilham um botão nem um rótulo genérico — a UI precisa dizer qual dos dois está acontecendo a cada clique, porque um persiste antes do "Salvar" e o outro só depois. A trava do agendamento (`BR-AF-AGD-013`) governa a troca (é uma escrita no `Agendamento`); não alcança tecnicamente a correção inline (é uma escrita na `Pessoa`, com o próprio gate do catálogo), mas na prática o formulário inteiro fica inacessível quando travado, então não há caminho a partir do agendamento em nenhum dos dois casos.

> **Inversão registrada (2026-07-19, spec `specs/catalogo-pessoas`):** esta regra originalmente previa um lookup agregador de pares `(nome, telefone)` sobre `Agendamento`/`PasseSessao`, *sem* entidade `Pessoa` dedicada (ver D34 em `docs/design.md` para o registro histórico). A mordida `catalogo-pessoas` criou a entidade `Pessoa` como registro de identidade comum aos módulos e passou o autocomplete a se apoiar nela. A fonte `PasseSessao` deixou de ser futura: `af-passes-prescricoes` (2026-08-19) construiu `PrescricaoPasse`/`PasseSessao` sobre o mesmo catálogo — join vivo de `name`/`contact`, `pessoaId` obrigatório desde o dia 1 (sem período de campo snapshot a migrar, ao contrário do `Agendamento`) — então o autocomplete deste `BR-AF-AGD-021` já cobre as duas entidades pelo mesmo `GET /pessoas?q=` (antes `?nome=`/`?contato=`); não há lookup separado por fonte.
