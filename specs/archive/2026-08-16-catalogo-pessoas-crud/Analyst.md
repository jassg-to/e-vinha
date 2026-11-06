# Analyst: catalogo-pessoas-crud (P9)

> Fase 1 — Definição do problema. Aprovada antes da arquitetura começar.

## Goal / Outcome

**Scope classification:** Large

O catálogo de Pessoas é hoje **write-once para identidade**. Existem `GET /pessoas?nome=`,
`GET /pessoas?telefone=` e `POST /pessoas` — e mais nada. Não há `GET /pessoas/{id}` nem
`PATCH /pessoas/{id}`.

Duas consequências concretas, ambas levantadas pela auditoria de consistência de 2026-08-04:

1. **Corrigir um nome digitado errado exige criar outra Pessoa e mesclar.** O catálogo, cuja razão
   de existir é eliminar duplicatas, obriga a *gerar* uma duplicata para consertar um typo. A
   operadora que erra "Maira" em vez de "Maria" no `PessoaPicker` não tem caminho de conserto.
2. **Nada resolve um `pessoaId` → identidade.** Sem endpoint de leitura por id, nenhuma tela
   consegue partir de um vínculo e mostrar de quem ele é. Essa é a raiz do "vínculo invisível" que
   a P10 (`vinculo-editavel`) precisa resolver, e é por isso que a P10 depende desta mordida.

A P9 fecha os dois: leitura e edição de identidade por id, e uma superfície de UI dedicada onde
gerenciar o catálogo — incluindo a mesclagem, que hoje mora num canto do painel admin.

## Scope

**Included:**

- **Leitura de Pessoa por id.** Dado um `pessoaId`, o sistema devolve a identidade correspondente.
- **Edição de identidade.** Nome e telefone de uma Pessoa existente podem ser corrigidos, com as
  chaves derivadas (`nameFold`, `phoneKey`) recanonizadas junto — senão a Pessoa editada some da
  busca que a encontrava.
- **Tela dedicada de catálogo**, sob o módulo Membros e **separada das telas de filiação** — os dois
  catálogos não se misturam. Nela: buscar uma Pessoa, ver o detalhe, corrigir nome/telefone, e
  mesclar duplicatas.
- **Absorção da mesclagem.** A ferramenta de merge sai do painel admin e passa a viver nesta tela.
  Não podem existir dois lugares de mesclar.
- **Dois níveis de permissão convivendo na mesma tela:** ver/editar segue o gate do catálogo;
  mesclar continua exigindo `roles.gestao` (BR-ACL-019).

**Excluded (non-goals):**

- **Edição de `nicknames`.** Decisão da dona: fica de fora por ora. Registrar que a premissa "o
  Google controla os apelidos" vale **só para logins** — a maioria das Pessoas nunca terá conta —
  então quando o formulário existir a decisão será "expõe ou não o campo", não "o Google resolve".
  Os apelidos existentes continuam sendo exibidos e preservados; só não são editáveis.
- **Endpoint de listagem do catálogo.** A tela é *search-first*: o `PessoaPicker` acha a Pessoa e o
  detalhe abre. Casa com a decisão da dona de manter acesso completo ao catálogo por ora e revisitar
  quando a lista crescer a ponto de a busca merecer atenção.
- **Exclusão de Pessoa.** Não há caminho de delete nesta fatia. O caminho de "essa Pessoa não devia
  existir" continua sendo a mesclagem.
- **Edição de `pessoaId` em reserva/agendamento** e **visibilidade do vínculo no card** — é a P10.
- **Edição de `roles`** por esta tela. Papéis continuam no painel admin, com seu próprio gate.
- **Indicadores de presença cross-módulo** no detalhe (é membro? tem login? tem reserva?).
  Decisão da dona: **só identidade**. Ver §Open Questions.
- **Propagação do nome corrigido para o snapshot da reserva do Almoço.** _(non-goal acrescentado na
  Fase 3, R1-W3/D10 — não estava previsto na Fase 1.)_ Corrigir o nome no catálogo conserta
  **Atendimento e Membros de graça** (as duas telas leem o nome por join, nunca persistem cópia),
  mas a **reserva do Almoço guarda um snapshot** (`BR-ALM-RSV-027`, "Snapshot, não referência viva")
  e continua exibindo o nome antigo. Coerente com o precedente: a mesclagem também re-aponta
  `pessoaId` sem tocar em `name`/`contact` da reserva. Propagar exigiria varredura cross-collection
  transacional — escopo da P10, não desta mordida.
- **Fusão dos módulos `gestao` e `membros`.** Levantada pela dona durante a Fase 1 e **descartada
  para esta mordida** — é spec própria, `Complex`, e mexe em ACL. Registrada como consideração
  aberta no `STATE.md`. Ver §Open Questions para as três razões de não fundir.

## Behaviour

- Quando um usuário autorizado pelo gate do catálogo solicita uma Pessoa por id, o sistema deve
  devolver a identidade dessa Pessoa.
- Quando a Pessoa solicitada por id **não existe**, o sistema deve responder que não foi encontrada.
- Quando a Pessoa solicitada por id é um **tombstone** (foi absorvida numa mesclagem), o sistema
  deve resolver a cadeia até a Pessoa sobrevivente e devolvê-la, sinalizando que houve
  redirecionamento — para que a tela possa dizer à operadora que a pessoa que ela procurava foi
  mesclada, em vez de mostrar um registro morto ou um 404 inexplicável.
- Quando a cadeia de mesclagem não resolve (aponta para uma Pessoa inexistente, ou é circular), o
  sistema deve tratar como registro irrecuperável, sem entrar em laço — o mesmo estado terminal que
  a P6 já reconhece.
- Quando um usuário autorizado corrige o **nome** de uma Pessoa, o sistema deve persistir o novo
  nome e recalcular a chave de busca derivada dele, de modo que a busca por prefixo encontre a
  Pessoa pelo nome novo e não mais pelo antigo.
- Quando um usuário autorizado corrige o **telefone** de uma Pessoa, o sistema deve persistir o novo
  telefone e recalcular a chave canônica derivada dele. Quando o telefone informado não é
  canonizável, o valor cru deve ser preservado e a chave de busca deve ficar vazia — mesmo
  comportamento da criação.
- Quando um usuário autorizado **remove** o telefone de uma Pessoa, o sistema deve aceitar a
  ausência de telefone como estado válido (uma Pessoa sem telefone é legítima desde a P1) e limpar
  a chave derivada junto.
- Quando uma edição é submetida **sem nenhum campo presente**, o sistema deve devolver o estado
  atual sem gravar nada — inclusive sem gravar auditoria.
- Quando uma edição tenta apagar o **nome** (deixá-lo vazio), o sistema deve rejeitar: nome é
  obrigatório, como já é na criação.
- Quando uma edição é aplicada a um **tombstone**, o sistema deve rejeitar — editar um registro que
  já foi absorvido não faz sentido e produziria dado que ninguém lê.
- Toda edição que efetivamente altera estado deve gravar auditoria **na mesma operação atômica** que
  a alteração.
- Quando um usuário autorizado pelo gate do catálogo navega até a tela de catálogo, ele deve
  alcançá-la — **mesmo sem `roles.membros`**. O alcance da tela deve espelhar o gate da API, não o
  do módulo que a hospeda.
- Quando um usuário **sem** nenhum dos papéis do gate do catálogo navega até a tela, ele deve ser
  mandado embora, como qualquer rota guardada do sistema.
- Quando a operadora abre a tela de catálogo, ela deve poder buscar uma Pessoa e abrir seu detalhe.
- Quando a operadora está no detalhe de uma Pessoa, ela deve poder corrigir nome e telefone.
- Quando a operadora tem `roles.gestao`, ela deve poder acionar a mesclagem de duplicatas a partir
  desta tela. Quando **não** tem, o acionamento não deve ser oferecido.
- Quando alguém acessa a antiga rota de mesclagem do painel admin, essa rota não deve mais existir.

## Rules & Constraints

- **Gate de leitura e edição = gate de criação.** Simétrico e deliberado: quem pode criar uma Pessoa
  pode corrigir o nome dela. Decisão da dona: edição menor é permitida de qualquer parte do sistema.
  Isso mantém `BR-ACL-018` como a regra única do catálogo, agora cobrindo mais dois verbos.
- **Gate de mesclagem inalterado.** `roles.gestao` (`BR-ACL-019`), mais restrito que o do catálogo,
  incluindo a exigência adicional de `roles.membros == "secretario"` quando a mesclagem consolida
  dois registros de Membro. A P9 muda **onde** o botão fica, não quem pode apertá-lo.
- **`roles` da Pessoa nunca sai na resposta de identidade.** `Pessoa.Roles` é deliberadamente não
  serializado porque o gate do catálogo é amplo — expor papéis ali diria a qualquer voluntária quem
  é admin. O endpoint novo de leitura por id tem **o mesmo gate amplo**, logo herda a mesma
  proibição. Quem precisa de papéis lê pela superfície do admin, que tem gate de `gestao`.
- **Chaves derivadas nunca são entrada.** `nameFold` e `phoneKey` são calculados pelo servidor a
  partir de `name`/`phone`; o cliente não os envia e não pode influenciá-los. Uma edição que
  persistisse `name` sem recalcular `nameFold` deixaria a Pessoa inencontrável pela busca — é o modo
  de falha central desta mordida.
- **Auditoria no mesmo batch/transaction** de toda mutação (`AD-002`).
- **Mesclagem continua em um lugar só.** É a razão de a tela nova absorver a ferramenta em vez de
  conviver com ela.
- **Os dois catálogos não se misturam.** A tela de Pessoas fica sob Membros mas separada das telas
  de filiação: Pessoas é identidade operacional, Membros é registro de filiação (`BR-MBR-009`,
  reescrita na P8).
- **UI escondida não é autorização.** Esconder o botão de mesclar de quem não tem `roles.gestao` é
  usabilidade; o gate real roda no servidor. Mesmo padrão de defesa em profundidade que o
  `PessoaUsuarioCard` já aplica ao vínculo de login.
- **Alcance de UI espelha gate de API.** A tela mora sob Membros por organização, mas seu guard é o
  do catálogo, não o do módulo hospedeiro. É **exceção deliberada** ao padrão de guard-por-layout
  (hoje uniforme: `/membros/*` exige `roles.membros`, `/admin/*` exige `roles.gestao`), e a razão
  precisa ficar registrada no código: a `Pessoa` é entidade de plataforma, não de Membros — herdar o
  guard do hospedeiro tornaria o acesso à identidade refém de onde a tela por acaso foi pendurada.
- **Restrição herdada do roteamento, não uma escolha:** o guard de Membros vive hoje em
  `membros/+layout.svelte` e **roda para toda subrota**, redirecionando quem não tem
  `roles.membros` antes que qualquer guard de página possa autorizar. Uma tela pendurada sob
  `/membros` não consegue, portanto, simplesmente *alargar* o alcance por conta própria — o layout
  hospedeiro precisa saber da exceção. **O mecanismo é decisão do Architect** (o layout reconhecer a
  subrota, ou o guard descer do layout para as páginas de filiação); o que o Analyst fixa é o
  resultado observável: quem passa no gate do catálogo alcança a tela, quem não passa, não. Qualquer
  `goto()` em efeito reativo continua exigindo `if (browser)` (`AD-005`/`AD-006`) — sem ele o
  `vite build` quebra.
- **Nenhum papel novo é concedido a ninguém por esta mordida.** A alternativa considerada — dar
  `roles.membros` à gestão para devolver-lhe a mesclagem — foi descartada porque `roles.membros` não
  é chave de acesso ao catálogo: é o módulo Membros inteiro, incluindo cadastrar associado e
  registrar renovação (`BR-MBR-007`). Conceder escrita no catálogo de filiação para resolver alcance
  de tela seria pagar em privilégio o que o guard resolve de graça.

## Edge Cases

| Cenário | Comportamento esperado |
|---|---|
| `GET` de id inexistente | Não encontrado. |
| `GET` de id vazio ou malformado | Requisição inválida, sem chegar ao banco. |
| `GET` de tombstone | Resolve a cadeia e devolve a Pessoa sobrevivente, sinalizando o redirecionamento. |
| `GET` de tombstone cuja cadeia aponta para Pessoa inexistente | Estado terminal, sem laço: reportado como **não encontrada**. _(Precisado na Fase 3, R2-W1: o `ResolveChain` não distingue "id nunca existiu" de "elo do meio sumiu" — os dois dão o mesmo sentinela. Igualar ao caso circular exigiria mudar uma função com outros três consumidores.)_ |
| `GET` de tombstone com cadeia circular | Estado terminal, sem laço: reportado como **dado corrompido** (falha de servidor). É o esgotamento do teto de saltos. |
| Edição sem nenhum campo presente | Estado atual devolvido, nada gravado, **sem auditoria**. |
| Edição com nome vazio ou só espaços | Rejeitada — nome é obrigatório. |
| Edição só do telefone | Nome intocado; `phoneKey` recalculado. |
| Edição só do nome | Telefone intocado; `nameFold` recalculado. |
| Edição que remove o telefone | Aceita; telefone e chave derivada ficam vazios. |
| Edição com telefone não-canonizável (ex.: `@instagram`) | Valor cru preservado, chave de busca vazia — igual à criação. |
| Edição de tombstone | Rejeitada. |
| Edição que não muda nada de fato (mesmo nome, mesmo telefone) | Tratada como mutação normal; auditoria gravada. Não há detecção de no-op por valor — só por ausência de campo. |
| Nome novo colide com o de outra Pessoa | **Aceito.** O catálogo nunca impôs unicidade de nome; homônimos são reais e a mesclagem é o caminho de consolidar quando forem a mesma pessoa. |
| Telefone novo colide com o de outra Pessoa | **Aceito**, mesma razão. A busca por telefone passa a devolver as duas, que é exatamente o insumo da mesclagem. |
| Operadora sem `roles.gestao` abre a tela | Vê e edita; não vê o acionamento de mesclagem. |
| Admin só-`gestao`, sem `roles.membros` | **Alcança a tela e mescla normalmente.** É o caso que motivou o guard próprio: sem ele, a saída de `/admin/pessoas` tiraria dessa pessoa uma ferramenta que ela tinha. |
| Voluntária só-`almoco` | Alcança a tela, busca, vê e corrige nome/telefone; não vê mesclagem. Ganha na P9 a UI de correção que a decisão de alcance anterior adiava para a P10. |
| Usuária sem nenhum papel do gate do catálogo (`roles = {}`, ou só um módulo futuro fora do gate) | Não alcança a tela — mandada embora pelo guard, como qualquer rota guardada. |
| Usuária com `roles.membros` navegando pelo módulo Membros | Alcança normalmente — `membros` está no gate do catálogo. O guard próprio **alarga**, nunca restringe em relação ao layout hospedeiro. |
| Duas operadoras editam a mesma Pessoa ao mesmo tempo | Última escrita vence. Sem trava otimista nesta fatia — o campo é curto, o conflito é raro e o audit registra as duas edições. |

## Open Questions

| Pergunta | Resposta |
|---|---|
| O detalhe mostra presença cross-módulo (é membro? tem login? tem reserva?) | **Não — só identidade.** Nome, telefone, apelidos read-only, datas. Decisão da dona. Mantém a P9 em CRUD + merge e não abre superfície de vazamento num endpoint cujo gate é amplo. |
| Quem alcança a UI? A API aceita `almoco`/`atendimento`/`membros`/`gestao`, mas `/membros/*` é guardado por `roles.membros` | **A tela fica sob `/membros` mas com guard próprio espelhando o `requireCatalogo` da API.** Revisado durante a Fase 1: a resposta inicial foi "alcance estreito", até ficar claro que cruzá-la com "a rota antiga sai de vez" tirava a mesclagem de uma admin só-`gestao`. Corrigido antes de qualquer código. Ninguém ganha papel novo, o alcance de UI passa a bater com o de API, e a voluntária só-`almoco` ganha a UI de correção que ficaria para a P10. Custo aceito: exceção ao padrão de guard-por-layout, documentada no código. |
| Não seria melhor fundir os módulos `gestao` e `membros`, já que ambos são back-office? | **Não.** Três razões. (1) **Sujeitos diferentes:** `gestao` administra *quem usa o sistema*; `membros` administra *quem é associado pagante* (obrigação legal ONCA) — o próprio `membros.md` abre avisando que "Membro" é dado, não usuário. (2) **Os eixos de valor não são ordenáveis:** `roleRank` exige ordem total por módulo (o `UnionRoles` a aplica em toda mesclagem de pessoa), mas `admin > delegador` é escada de escopo de atribuição enquanto `voluntario`/`secretario` é visibilidade de campo — `user-personas.md:293` diz isso explicitamente. Fundir obrigaria a inventar uma ordem entre `secretario` e `delegador` que não existe. (3) **Seria escalação de privilégio por refactor:** `gestao` é o único módulo que concede papéis; fundido, quem mantém o registro de filiação passaria a poder tornar alguém admin, e a proteção de último admin + `BR-ACL-011`/`012`/`013` + o gate de vínculo todos dependem de `gestao` ser chave distinta. O que a pergunta acerta é que **o gate partido da mesclagem é estranho** — mas ele é partido porque a operação é: mesclar Pessoas é ato de catálogo, consolidar Membros no processo é escrita de filiação. Registrado como consideração aberta no `STATE.md`; se for reaberto, é spec própria `Complex`. |
| A rota antiga de mesclagem vira redirect ou sai? | **Sai de vez.** Decisão da dona. Rota deletada; link salvo quebra em 404. |
| `nicknames` entra no formulário? | Não nesta fatia (decisão da dona registrada no ROADMAP). Exibidos read-only, preservados na edição. |
| Nome/telefone duplicado bloqueia a edição? | Não. O catálogo nunca impôs unicidade nesses campos e a mesclagem existe justamente para consolidar depois. |
| Precisa de trava otimista na edição concorrente? | Não nesta fatia. Última escrita vence; o audit preserva o histórico. |

## Analyst Checklist

- [x] Goal is tied to a specific user need
- [x] Scope boundaries are explicit — what's in and what's out
- [x] All ambiguities resolved — no open questions remain
- [x] Behaviour is declarative, not prescriptive
- [x] Edge cases are identified and handled
- [x] Non-goals prevent scope creep
