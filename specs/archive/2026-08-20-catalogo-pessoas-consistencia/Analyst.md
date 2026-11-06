# Analyst: catalogo-pessoas-consistencia (P12)

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
> Origem: auditoria de consistência do catálogo de pessoas, 2026-08-19 (read-only, contexto fresco,
> achados confirmados contra o código, não contra as specs). Veredito da auditoria:
> **parcialmente-consistente-com-achados** — 1 blocker, 4 partial, 4 nits (F1..F9).
>
> **Reaberta em 2026-08-19 (mesma data), por decisão da dona**, para acrescentar **F10** — achado
> encontrado pela própria dona ao reler §Comportamento, aplicando a lógica do F2 à coleção `pessoas`.
> O padrão de referência é o do MediaWiki para redirecionamentos: em vez de conviver com saltos
> duplos, **prevenir** que nasçam, e ter varredura para os que escapam.

## Objetivo

**Escopo:** Complex

A espinha dorsal do catálogo está sã: a resolução `uid → pessoaId → pessoas/{id}.roles`, o PATCH por
caminhos nomeados e a escrita atômica com audit funcionam e são uniformes. O que não fechou é a
**cadeia de mesclagem (`mergedInto`) no lado da leitura**, e uma classe inteira de referência a
`pessoas/{id}` que nunca entrou no re-apontamento do merge.

Três consequências reais, com donos diferentes:

1. **A atendente perde a titularidade da trava dos próprios atendimentos, para sempre.** Quando a
   `Pessoa` de uma atendente é absorvida numa mesclagem, os campos de voluntário do agendamento
   continuam apontando para o registro absorvido. O ator resolve para o id canônico (a resolução de
   papéis segue a cadeia), o agendamento guarda o id morto, e a comparação nunca mais bate. Nenhum
   caminho do sistema conserta esse campo. A mensagem de erro ainda diz o nome dela. **Este é o
   blocker desta mordida** (F2).
2. **Quem lê um vínculo vê o nome de um registro morto, sem nenhum sinal.** Todo caminho que hidrata
   uma `Pessoa` a partir de um `pessoaId` armazenado devolve o nome congelado no momento da
   mesclagem — nunca o nome canônico, nunca o placeholder de ausência. A correção de identidade que
   a P9/P11 prometeram ("corrigir Maira → Maria no catálogo conserta a reserva também") **não
   alcança** um vínculo tombstoneado, e nada avisa (F1, com F5 e F6 como sintomas).
3. **A cadeia de mesclagem cresce sem limite, e o teto de saltos é a única coisa entre ela e o
   sumiço de um nome da tela.** O sistema afirma — em comentário de código e na decisão de desenho
   que o instituiu — que a cadeia tem profundidade 1, que `mergedInto` sempre aponta para registro
   vivo. **Nada no código sustenta essa afirmação.** Quando `A` é absorvida por `B` e depois `B` é
   absorvida por `C`, ninguém reaponta `A`: ela fica apontando para um registro morto. A cada
   mesclagem de uma pessoa que já absorveu outras, a cadeia ganha um degrau. Ao passar do teto, a
   identidade some da tela e vira placeholder. É o mesmo achado do F2 — uma classe de referência a
   `pessoas/{id}` que a mesclagem nunca re-apontou —, só que a referência mora dentro da própria
   coleção `pessoas` (F10).

Papéis afetados: `roles.atendimento == "atendente"` (F2, o blocker — perde uma capacidade que tinha),
as personas Caixa/Reservador sob `roles.almoco` (F1/F3/F5 — nome errado na tela, e 500 no balcão),
`roles.membros` (F1 nas listagens de membro), `roles.gestao` (F2 e F10 — a operadora do merge recebe
uma contagem de resíduo que omite duas classes inteiras, uma delas dentro da própria coleção que ela
está mesclando).

Esta mordida **não introduz capacidade nova**. Ela fecha a distância entre o que o sistema afirma
(nas ADs, nas BRs e nos comentários do próprio código) e o que ele faz.

## Escopo

**Incluído:**

- **F1 (partial, sistêmico) — leitura que atravessa a cadeia + cura na escrita.** Toda leitura que
  hidrata uma `Pessoa` a partir de um `pessoaId` armazenado passa a apresentar a identidade da
  `Pessoa` **canônica**. Todo caminho de escrita que já abre e já grava o documento que carrega o
  vínculo passa a regravar o `pessoaId` canônico de carona.
- **F2 (blocker) — os dois voluntários do Atendimento entram na mesclagem e na trava.** As duas
  referências a `pessoas/{id}` criadas pela #8b/AD-044 passam a ser re-apontadas pela mesclagem,
  medidas como resíduo, e resolvidas pela cadeia no gate da trava e na validação do voluntário.
- **F3 (partial) — vínculo órfão não derruba mais o balcão.** Os caminhos de pagamento, estorno,
  edição de pagamento, check-in, remoção de check-in e cancelamento do Almoço deixam de devolver
  erro interno quando a `Pessoa` vinculada não existe.
- **F4 (partial) — a correção inline reconhece o vínculo mesclado.** A superfície de edição do
  vínculo da reserva ganha o mesmo tratamento que a superfície irmã do agendamento já tem.
- **F5 (partial) — fonte única do nome no Caixa.** Corolário de F1: com a leitura atravessando a
  cadeia, as duas resoluções de identidade do Caixa passam a concordar.
- **F6 (nit) — aviso de duplicidade compara identidades canônicas** (com limite declarado, ver
  *Regras e restrições*).
- **F10 (blocker latente) — a mesclagem mantém a cadeia rasa.** Quando uma `Pessoa` é absorvida, os
  registros já absorvidos que apontavam para ela passam a apontar para a sobrevivente — na mesma
  mesclagem, medidos como as outras classes. É prevenção na escrita, não substituição da travessia
  na leitura: as duas ficam, e o porquê está em *Regras e restrições*.
- **F7, F8, F9 (nits) — comentários e estados que contradizem a AD vigente.** Um caminho de
  desvínculo documentado que não existe mais; um estado "sem vínculo" sem nota de alcance; duas
  políticas opostas de tombstone no mesmo endpoint sem citação cruzada.
- **Documentação que a auditoria pegou mentindo:** o item da AD-046 que afirma um comportamento de
  placeholder que o código não tem; os quatro comentários de join que chamam tombstone de
  "documento inexistente"; as BRs que descrevem a mesclagem cobrindo só as classes antigas; a BR do
  Almoço que promete que corrigir o catálogo alcança a reserva; **e a afirmação de que a cadeia tem
  profundidade 1 "por invariante"** — declarada na decisão de desenho da mesclagem e repetida no
  comentário do teto de saltos, sem uma linha de código que a sustentasse (F10).

**Excluído (não-objetivos):**

- **Migração ou backfill de dado existente.** Banco pré-lançamento, sem dado legado a preservar
  (memória do projeto; mesmo precedente das P2/P7/P11). A cura acontece com o uso, nunca por varredura.
- **Mudar o `PATCH /pessoas/{id}` para seguir a cadeia.** O 409 em tombstone é decisão viva
  (AD-043/D2) e continua valendo — F4 existe justamente para a UI parar de mostrar esse 409 cru.
- **Trocar o `pessoaId` devolvido nas respostas de reserva/agendamento pelo id canônico.** A
  identidade exibida passa a ser a canônica; o `pessoaId` continua sendo **o que está persistido**.
  Trocá-lo criaria uma terceira verdade, e a tela do Caixa continuaria vendo o id cru pelo
  `onSnapshot` de qualquer jeito.
- **Elevar o resíduo do merge a "desconhecido" no wire.** Limitação consciente já declarada em
  `medirResiduo` (erro de medição reporta 0); mudar isso é mudança de contrato, spec própria.
- **Prescrições e passes no re-apontamento do merge.** É a mordida #9+P3, em desenho paralelo — ver
  *Riscos e dependências*.
- **Deixar de atravessar a cadeia na leitura porque a escrita passou a mantê-la rasa (F10).** As duas
  metades ficam. A prevenção na escrita não é atômica em relação a mesclagens concorrentes, e a
  leitura é a única coisa que continua correta na janela em que a prevenção ainda não convergiu.
  Trocar uma pela outra reintroduz o F1 num caso mais raro e mais difícil de reproduzir.
- **Baixar o teto de saltos, ou proibir a leitura de seguir mais de um.** O teto continua sendo
  `MaxMergeHops`, exatamente como hoje. Ele é defesa contra dado corrompido e contra laço, não uma
  política de quantos saltos são "permitidos".
- **Varrer as cadeias profundas que já existem.** Mesma razão de toda a mordida: banco
  pré-lançamento. A prevenção vale da próxima mesclagem em diante; o que já é profundo continua
  sendo resolvido pela leitura, dentro do teto.
- **Endpoint novo, coleção nova, mudança de gate de permissão.** Nenhum dos dez achados pede isso.
- **Rediscutir a assimetria criação-rejeita / edição-resolve** (AD-045/AD-046). Ela fica intacta.

## Comportamento

### Identidade lida (F1, F5)

- Quando o sistema precisa exibir a identidade de uma `Pessoa` a partir de um `pessoaId`
  armazenado, ele deve apresentar o nome e o contato da `Pessoa` **canônica** — seguindo a cadeia de
  mesclagem até o registro vivo.
- Quando a cadeia não termina em registro vivo (elo apagado, ou cadeia mais longa que o teto de
  saltos), o sistema deve exibir o placeholder de identidade ausente. Nunca um nome antigo, nunca um
  erro para o operador.
- Quando o `pessoaId` armazenado está vazio (dado anterior à obrigatoriedade do vínculo), o
  comportamento atual é preservado: placeholder, sem leitura nenhuma.
- Quando duas superfícies da mesma tela resolvem a identidade da mesma `Pessoa` por caminhos
  diferentes, elas devem chegar ao mesmo nome — a ordem de chegada não pode decidir o que aparece.

### Cura na escrita (F1)

- Quando uma operação de escrita já abre um documento que carrega um `pessoaId` apontando para um
  registro absorvido, e já vai gravar nesse documento por outro motivo, ela deve **também** gravar o
  `pessoaId` canônico — na mesma operação atômica, sem escrita adicional.
- Quando a cura acontece, o registro de auditoria daquela operação deve mencioná-la. Uma troca de
  identidade não pode ser invisível.
- Quando a operação não escreveria no documento de qualquer forma (leitura pura, ou no-op), o
  sistema **não** deve inventar uma escrita só para curar. A cura é carona, nunca migração.

### Voluntário do Atendimento (F2, F9)

- Quando uma `Pessoa` é absorvida numa mesclagem, os agendamentos que a referenciam como voluntário
  previsto ou voluntário efetivo devem passar a referenciar a `Pessoa` sobrevivente — como já
  acontece com o vínculo do atendido.
- Quando a mesclagem reporta quantas referências encontrou, re-apontou e deixou como resíduo, essas
  duas classes devem aparecer na contagem — antes, durante e depois. Uma classe que não é medida não
  pode ser reportada como zero.
- Quando o sistema avalia quem é o titular da trava de um atendimento, ele deve comparar a `Pessoa`
  do ator com a `Pessoa` **canônica** do voluntário efetivo. Um voluntário efetivo cujo registro foi
  absorvido continua sendo a mesma pessoa.
- Quando um agendamento é editado reenviando um voluntário cujo registro foi absorvido, o sistema
  deve resolver para a `Pessoa` canônica e validar o papel de atendente **nela** — não recusar por
  encontrar um registro morto. Se a `Pessoa` canônica não tem o papel de atendente, a recusa
  permanece, com a mensagem que já existe.
- Consequência declarada: as duas políticas opostas de tombstone dentro do mesmo endpoint de edição
  do agendamento (uma absorve, a outra rejeita) deixam de existir — as duas passam a absorver.

### Cadeia de mesclagem mantida rasa (F10)

- Quando uma `Pessoa` é absorvida numa mesclagem, todo registro que **já havia sido absorvido por
  ela** deve passar a apontar para a `Pessoa` sobrevivente. É a mesma operação de re-apontamento que
  já vale para reservas, agendamentos, membros e logins — só que a referência mora dentro da própria
  coleção de pessoas.
- Quando a mesclagem reporta quantas referências encontrou, re-apontou e deixou como resíduo, essa
  classe deve aparecer na contagem, como as outras — antes, durante e depois.
- Quando um registro é re-apontado assim, a data em que **ele** foi absorvido não muda. Ela é o
  registro histórico de quando aquela pessoa deixou de ser um registro próprio, e nenhuma mesclagem
  posterior a reescreve.
- Quando o re-apontamento acontece, a cadeia daquele registro volta a ter **um** salto. O resultado
  observável é que a identidade que ele resolvia continua sendo a mesma pessoa, por um caminho mais
  curto.
- Quando uma mesclagem concorrente cria um novo registro absorvido depois de a mesclagem em curso já
  ter medido a classe, a varredura de reconciliação que já existe deve alcançá-lo — como já alcança
  as outras classes retardatárias.
- **O que este comportamento não é:** ele **não** dispensa a leitura de atravessar a cadeia. A
  profundidade passa a **convergir** para 1, não a ser 1 em todo instante — e é a leitura que
  continua correta enquanto ela não convergiu.

### Vínculo órfão nos caminhos quentes do Almoço (F3)

- Quando um caminho de pagamento, estorno, edição de pagamento, check-in, remoção de check-in,
  cancelamento ou edição de reserva encontra um `pessoaId` cuja `Pessoa` não existe, a operação deve
  **prosseguir normalmente** e apresentar o placeholder de identidade ausente — o mesmo que a
  listagem já apresenta hoje para a mesma reserva.
- Nenhum desses caminhos deve devolver erro interno por causa de um vínculo órfão.

### Correção inline do vínculo da reserva (F4)

- Quando a superfície de edição do vínculo da reserva resolve uma identidade e descobre que o
  `pessoaId` persistido aponta para um registro absorvido, ela deve informar isso à operadora e
  oferecer a troca de pessoa em vez da correção inline.
- Quando a operadora tenta corrigir nome/telefone de um vínculo nessa condição, ela nunca deve ver
  a mensagem crua do conflito de servidor.

### Aviso de duplicidade no evento (F6)

- Quando o sistema avisa que já existe uma reserva vinculada a esta pessoa no mesmo evento, a
  comparação deve ser entre identidades canônicas sempre que a identidade canônica das reservas
  existentes já for conhecida no ponto da checagem.

### Contrato do vínculo no cliente (F7, F8)

- O código que traduz o vínculo para o formato de envio não deve documentar nem oferecer um caminho
  de desvínculo — ele não existe mais em nenhum dos dois consumidores.
- O estado "sem vínculo" que a interface ainda sabe renderizar deve declarar que só é alcançável por
  dado anterior à obrigatoriedade do vínculo.

## Regras e restrições

- **Resolver a cadeia numa leitura nunca pode falhar a leitura.** O caminho que atravessa a cadeia
  hoje devolve erro sentinela quando o registro não existe ou a cadeia estoura o teto. No lado da
  leitura, esses dois casos devem degradar para o placeholder — a listagem do Caixa não pode morrer
  porque uma `Pessoa` sumiu. Esta é a diferença central entre o uso de escrita (já existente) e o
  uso de leitura (novo desta mordida).
- **O teto de saltos da cadeia não muda.** Cadeia mais longa que o teto continua sendo estado
  corrompido, não um convite a aumentar o teto — nem, depois do F10, um convite a diminuí-lo.
- **A profundidade 1 é convergência, nunca garantia instantânea (F10).** A prevenção na escrita
  encolhe a cadeia a cada mesclagem, mas a classe nova sofre a mesma janela de leitura fantasma que
  todas as outras — é para isso que a varredura de reconciliação existe. Qualquer caminho que passe
  a **assumir** profundidade 1 (parar de resolver, ler só um salto, remover o teto) troca um defeito
  frequente e visível por um raro e invisível. Nenhum caminho de leitura pode assumir isso.
- **Toda mutação continua commitando mutação + audit na mesma operação atômica** (AD-002). A cura de
  `pessoaId` entra nessa mesma operação, nunca numa segunda.
- **Leitura dentro de transação continua acontecendo antes de qualquer escrita.** Seguir a cadeia
  acrescenta leituras; elas pertencem ao bloco de leituras.
- **Permissão antes de qualquer I/O**, e `actorUID` sempre pelo middleware. Nenhum gate muda nesta
  mordida.
- **Limite declarado do aviso de duplicidade (F6):** o aviso é *soft* e dispensável por `force`
  desde a P2, e a mesclagem já produz duplicatas legítimas por desenho (BR-ALM-RSV-027). O sistema
  **não** deve pagar leituras adicionais no caminho mais quente de criação para fechar a janela em
  que uma reserva ainda não curada escapa do aviso. A janela fecha com a cura, e a limitação fica
  escrita.
- **A cura não pode virar uma escrita nova em caminho de leitura pura.** Listagens não curam.
- **Nenhuma mensagem de UI ou de erro de API sai do pt-BR.**
- **Mobile vs desktop:** as superfícies tocadas são o Caixa (desktop, por decisão), a página de
  edição de reserva e a tela de agendamentos (mobile-first). Nenhuma superfície nova é criada — só
  estados de superfícies existentes.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| `pessoaId` aponta para um registro absorvido, e a canônica está viva | Toda leitura exibe o nome/contato da canônica. A primeira escrita que já toca o documento regrava o `pessoaId` canônico e menciona no audit. |
| `pessoaId` aponta para um registro absorvido cuja canônica também foi absorvida (cadeia de 2+ saltos) | Segue até o registro vivo, dentro do teto. Comportamento idêntico ao de um salto. |
| Cadeia mais longa que o teto de saltos, ou elo apagado no meio | Leitura exibe o placeholder de identidade ausente. Nenhuma escrita falha por isso. Escrita que já rejeitava cadeia corrompida continua rejeitando. |
| `pessoaId` vazio (dado anterior à obrigatoriedade) | Placeholder, sem leitura — comportamento atual preservado, inclusive a ausência de leitura com id vazio. |
| `pessoaId` de uma `Pessoa` apagada manualmente (console, restore, runbook de reset) | Todos os caminhos — listagem **e** pagamento/check-in/estorno/cancelamento/edição — apresentam o placeholder e prosseguem. Nenhum erro interno. |
| Voluntário efetivo cuja `Pessoa` foi absorvida, agendamento já travado | A atendente continua sendo a titular da trava e consegue editar. A cura regrava o campo na mesma operação. |
| Voluntário efetivo cuja `Pessoa` foi absorvida por uma canônica que **não** tem papel de atendente | Continua sendo titular da trava (o dado histórico não é invalidado por papel revogado — regra vigente do Atendimento). Reenviar esse voluntário num PATCH continua sendo recusado, com a mensagem existente. |
| Mesclagem cujo agendamento tem a **mesma** `Pessoa` absorvida como atendido e como voluntário efetivo | Os dois campos são re-apontados na mesma operação; a contagem reporta as classes separadamente, sem contar o documento duas vezes na mesma classe. |
| Mesclagem em que uma classe de referência falha ao ser medida | Comportamento atual preservado: a falha é logada e a contagem pode subestimar. Não é objetivo desta mordida (ver *Excluído*). |
| Mesclar uma `Pessoa` que já absorveu outras (F10) | Os registros absorvidos por ela passam a apontar para a sobrevivente, contados como classe própria. A data de absorção de cada um permanece a original. |
| Mesclar uma `Pessoa` que nunca absorveu nenhuma (o caso normal) | A classe nova conta zero e não custa escrita nenhuma. O comportamento é idêntico ao de hoje. |
| Cadeia profunda que já existe no banco quando o F10 entra | Continua sendo resolvida pela leitura, dentro do teto. Nenhuma varredura a encurta; a próxima mesclagem de qualquer elo dela a encurta de carona. |
| Duas mesclagens concorrentes que tornariam a cadeia profunda de novo | A varredura de reconciliação alcança o retardatário, como já faz para as outras classes. Enquanto não alcança, a leitura atravessa — que é exatamente o motivo de as duas metades coexistirem. |
| Mesclagem cuja duplicata absorveu tantos registros que a classe nova estoura o teto de operações | Mesmo comportamento das outras classes: a mesclagem inteira é recusada sem escrita parcial. A classe nova não ganha exceção. |
| Reserva com vínculo tombstoneado aberta na correção inline do Caixa | A operadora vê que a pessoa foi mesclada e é direcionada à troca de pessoa; a correção inline fica indisponível. Nunca um erro cru de servidor. |
| Duas reservas no mesmo evento, uma com vínculo já curado e outra ainda tombstoneada, apontando para a mesma pessoa | O aviso de duplicidade **pode** não disparar. Aceito e documentado — o aviso é dispensável por desenho, e a cura fecha a janela com o uso. |
| Correção de nome no catálogo enquanto o Caixa está aberto | O nome corrigido aparece no próximo ciclo de resolução de identidade. A defasagem de um refresh nas duas telas realtime permanece aceita (decisão de 2026-08-18). |
| Mesclagem concorrente com uma escrita que está curando o mesmo documento | A transação em curso falha e é reexecutada — comportamento herdado de a resolução da cadeia acontecer dentro da transação, com a leitura transacional. |
| Listagem grande em que várias reservas apontam para registros absorvidos | A resolução deve continuar sendo em lote, sem virar uma leitura por reserva. A cadeia acrescenta rodadas de leitura só para os ids que de fato são tombstone. |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| F1: resolver a cadeia na leitura, ou aceitar a defasagem e apenas declará-la? | **Resolver na leitura E curar na escrita** (opção (c), decisão da dona, 2026-08-19). É a postura *autorizar-segue / curar-escreve* que AD-041/AD-042 já declararam para o resto do catálogo — não é padrão novo, é a extensão do padrão existente às referências de dado. A alternativa de só declarar a defasagem deixaria o repo correto no papel e errado na tela. |
| F5 precisa de correção própria? | **Não.** É corolário direto de F1: com a leitura atravessando a cadeia, as duas resoluções de identidade do Caixa (a semeada pela listagem e a buscada por id) passam a devolver a mesma coisa. Some sem código próprio — mas ganha teste próprio, porque é o sintoma que a dona veria. |
| F2: re-apontar no merge, ou resolver a cadeia no gate da trava? | **Os dois.** Re-apontar conserta daqui para frente; resolver no gate conserta o resíduo que AD-042/D5 admite que vai existir por desenho (o membro retardatário aponta para o registro absorvido **de propósito**). Só o primeiro deixa a atendente de hoje trancada; só o segundo deixa a contagem de resíduo mentindo. |
| F6..F9 entram nesta mordida ou ficam para depois? | **Entram.** São todos edições de poucas linhas ou de comentário, nos mesmos arquivos que a mordida já abre. Adiá-los custa uma segunda visita a arquivos que já estarão abertos, e F9 desaparece de graça como consequência de F2. |
| A cura na escrita precisa de audit próprio? | **Não — precisa de menção no audit que já existe.** Escrita própria só para curar seria uma segunda operação (violaria AD-002 na prática ou custaria uma transação a mais). Mas uma troca silenciosa de identidade não é aceitável: a ação já auditada deve dizer que curou. |
| O `pessoaId` devolvido nas respostas passa a ser o canônico? | **Não.** A identidade exibida vira canônica; o `pessoaId` continua sendo o persistido. O Caixa lê o documento cru pelo `onSnapshot` e veria o id persistido de qualquer forma — divergir criaria uma terceira verdade. |
| O `PATCH /pessoas/{id}` passa a seguir a cadeia? | **Não.** O conflito em tombstone é decisão viva (AD-043/D2). F4 existe para a interface deixar de mostrar esse conflito cru — não para removê-lo. |
| Precisa de migração/backfill dos vínculos já tombstoneados? | **Não.** Banco pré-lançamento, sem dado legado a preservar; mesmo precedente das mordidas anteriores do catálogo. A cura com o uso é suficiente, e a leitura já mostra a verdade desde o primeiro dia. |
| Precisa de listener novo no cliente, ou muda `firestore.rules`? | **Não.** Nenhuma coleção nova, nenhum campo novo lido pelo cliente diretamente, nenhum gate alterado. |
| F10: prevenir na escrita, atravessar na leitura, ou os dois? | **Os dois** (decisão da dona, 2026-08-19, ao reabrir a spec). Só prevenir deixa a janela de concorrência e as cadeias já existentes descobertas; só atravessar deixa a cadeia crescer sem limite até o nome sumir da tela. É a mesma resposta que o F2 já tinha recebido ("re-apontar no merge **e** resolver a cadeia no gate"), pelo mesmo motivo. |
| F10 permite baixar o teto de saltos, ou parar de resolver na leitura? | **Não.** A prevenção não é atômica em relação a mesclagens concorrentes; a profundidade **converge** para 1 em vez de ser 1 sempre. O teto e a travessia ficam intactos — a analogia com o MediaWiki vale para a metade da prevenção, não para a de proibir seguir mais de um salto. |
| F10 precisa de varredura das cadeias já profundas? | **Não.** Banco pré-lançamento, mesmo precedente das outras exclusões desta mordida. A leitura já mostra a verdade; a próxima mesclagem de qualquer elo encurta a cadeia de carona. |
| F10 entra nesta mordida ou vira mordida própria? | **Entra** (decisão da dona, 2026-08-19). É a mesma classe de defeito do blocker F2 — referência a `pessoas/{id}` que a mesclagem nunca re-apontou —, cai exatamente nos arquivos que a mordida já abre, e é a terceira prova de que a tabela de classes do desenho aceita classe nova sem reescrita, **antes** de a #9+P3 chegar cobrando isso. Custo: reabrir as Fases 2 e 3. |
| Tamanho? | **Complex.** Toca quatro pacotes do backend, duas superfícies do frontend, documentação canônica em três lugares, e carrega uma colisão de sequenciamento com outra mordida em desenho. Pela regra "em dúvida, sobe", não é Large. |

## Riscos e dependências

### R1 — Colisão de código com a mordida #9+P3 (`af-passes-prescricoes`), em desenho paralelo

**O risco.** As duas mordidas estendem **o mesmo contrato**: a estrutura de contagem de referências
da mesclagem de duplicatas (`pessoasmerge`), que hoje tem quatro classes.

- **#9+P3** a leva de 4 para 6 classes (prescrições e passes) — já aprovado pela dona, registrado no
  `Delta.md` daquela spec.
- **Esta mordida (F2)** a estende com as referências de voluntário do Atendimento.
- **Esta mordida (F10)** a estende de novo, com os tombstones que apontam para a duplicata.
  Contando: a #9+P3 vai encontrar **sete** classes, não quatro.

Os dois deltas caem nos mesmos pontos: a contagem prévia à mesclagem, o re-apontamento da transação
principal, a varredura de reconciliação, a medição de resíduo, o teto de operações por transação e o
formato de resposta de preview e de resultado. Nenhuma das duas specs consegue ser aplicada em cima
da outra sem conflito manual.

**Decidido pela dona (2026-08-19): esta mordida vai primeiro.** A #9+P3 fica parada no gate da Fase 1
até esta aqui avançar, para que ela desenhe a extensão de prescrições/passes já encontrando os
voluntários do Atendimento na estrutura, em vez de colidir. Razão: o blocker F2 trava uma atendente
hoje; a #9 é feature nova.

**O que fica registrado para a #9+P3 não colidir em silêncio.** Chegando **segunda**, ela deve tratar
a estrutura de referências como *já mexida*, reler o estado real do código antes de planejar o delta,
e conferir três coisas que o conflito de texto **não** sinaliza sozinho: (a) o teto de operações por
transação, que passa a ser dividido por mais classes; (b) a frase de auditoria da rodada de
reconciliação, que enumera as classes por extenso; (c) os testes que comparam a estrutura inteira com
o valor zero — eles passam a valer sobre mais campos e continuam compilando enquanto mentem.

**Obrigação desta mordida em troca da precedência:** deixar a extensão da estrutura de referências
num formato que aceite classes novas sem reescrita — a #9+P3 acrescenta duas logo depois.

### R2 — Custo de leitura da resolução de cadeia nas listagens

Seguir a cadeia acrescenta rodadas de leitura para os ids que são tombstone. A listagem do Almoço e
a do Atendimento resolvem identidade em lote hoje, e precisam continuar assim: o risco é a resolução
virar uma leitura por registro em vez de uma rodada por nível da cadeia. Duas mitigações naturais, e
nenhuma delas é desculpa para a implementação errada: a cura na escrita faz a população de tombstones
encolher com o uso, em vez de crescer; e o F10 faz o **número de níveis** parar de crescer, o que na
prática mantém a resolução em duas rodadas.

### R2b — F10 lido como licença para simplificar a leitura

O risco específico da metade preventiva: alguém — o Coder desta mordida, ou um leitor daqui a seis
meses — conclui que, com a cadeia mantida rasa na escrita, a travessia na leitura virou código morto.
Não virou. A prevenção tem a mesma janela de leitura fantasma que todas as outras classes da
mesclagem, e as cadeias profundas que já existem no banco não são varridas por decisão. O sintoma de
ter caído nesse risco é silencioso — o nome certo continua aparecendo em quase todo caso, e o caso em
que ele some é raro e não reprodutível sob demanda. Por isso a declaração de que as duas metades
coexistem está em *Regras e restrições*, e não só aqui.

### R3 — A cura muda dado como efeito colateral de outra operação

Registrar um pagamento passa a poder reescrever o vínculo da reserva. É o comportamento desejado
(é o que "curar-escreve" significa), mas é uma escrita que a operadora não pediu. Por isso a menção
obrigatória no audit — sem ela, a mudança é indistinguível de uma troca de vínculo feita por alguém.

### R4 — Precedente de leitura tolerante que engole erro real

Fazer a leitura degradar para placeholder em vez de propagar erro é correto para "registro não
existe" e "cadeia corrompida". Não pode virar tolerância a erro de infraestrutura (rede, permissão,
indisponibilidade) — esses continuam subindo. A distinção é a mesma que a auditoria mostrou já estar
certa em dois módulos e errada num terceiro (F3).

### R5 — Documentação que já mentiu uma vez

Quatro dos dez achados são documentação afirmando comportamento que o código não tem, e o único lugar
do repositório que descrevia a verdade era um comentário de frontend. O risco de repetir é alto
justamente porque o conserto é a parte menos verificável da mordida: nenhum teste falha se um
comentário continuar errado.

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica — atendente (blocker), Caixa/Reservador,
      secretária/voluntária de membros, gestão
- [x] Fronteiras de escopo explícitas — o que entra (F1..F10 + documentação) e o que fica fora
      (migração, PATCH de pessoa, prescrições/passes, resíduo "desconhecido", gates)
- [x] Todas as ambiguidades resolvidas — a bifurcação de F1 foi levada à dona e decidida (opção (c));
      nenhuma questão aberta resta
- [x] Comportamento declarativo, não prescritivo — sem tipos, rotas, arquivos ou coleções
- [x] Edge cases identificados — incluindo os que a auditoria não nomeou (cadeia de 2+ saltos, mesma
      pessoa como atendido e voluntário, mesclagem concorrente com cura)
- [x] Não-objetivos previnem scope creep — doze exclusões explícitas
- [x] Decisão mobile vs desktop registrada — Caixa desktop, edição de reserva e agendamentos
      mobile-first, nenhuma superfície nova
- [x] Risco de sequenciamento com a mordida paralela registrado e rastreável (R1)
