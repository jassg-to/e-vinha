# Analyst: Dump de produção para teste

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
> **Fechado em 2026-09-04.** As cinco questões que dependiam da dona voltaram respondidas no mesmo
> dia (§Questões resolvidas, Q1..Q5) — nenhuma pergunta e nenhum insumo em aberto.

## Objetivo

**Escopo:** Complex

A dona (`gestao: admin`) quer uma ferramenta de administração — **script rodado à mão na máquina
dela** — que leia o Firestore de **produção** e reproduza aquele dado num **ambiente de teste**,
para poder exercitar o sistema contra o dado que existe de verdade em vez do seed sintético do
`frontend/e2e/global-setup.ts`.

Ela já identificou o obstáculo central e pediu explicitamente que o script fosse "inteligente"
sobre ele: **os UIDs do Firebase Auth são por-projeto**. A mesma conta Google recebe um UID
diferente em `evinha-6fc89` (prod) e em `test-evinha`/emulador, então copiar `users/{uid}` ao pé
da letra produz logins que não existem no destino e pessoas cujos vínculos apontam para o nada.

O que torna isto **Complex** e não Large:

1. **Domínio novo no repositório.** Não existe nenhuma ferramenta de movimentação de dado entre
   projetos, nenhum cliente Firestore fora do backend em execução, nenhum `cmd/` além do servidor.
2. **Superfície de risco que o projeto nunca teve.** Até hoje, nada na máquina da dona tinha
   credencial de produção, e a única doutrina escrita sobre prod (AD-011) é *como evitar tocá-la
   por acidente*. Esta feature precisa tocá-la de propósito — de leitura — e isso obriga a escrever,
   pela primeira vez, como uma credencial de prod entra na máquina e como ela é impedida de virar
   uma credencial de escrita.
3. **Ambiguidade real, não estética.** Cinco decisões dependiam da dona e chutá-las errado
   desperdiçaria o trabalho inteiro. Todas fechadas em 2026-09-04 (§Questões resolvidas), a
   começar pela mais básica: **o que existe em produção hoje.**

### O que a resposta da Q1 muda — ler antes de estimar valor

**Produção não tem uso real ainda** _(dona, 2026-09-04: "só teste meu, sem uso real")_ — o que
confirma a memória `project_lancamento_banco_limpo` e reposiciona a feature inteira. Isto **não é
ferramenta de urgência operacional**; é **infraestrutura de teste**, e três consequências caem
direto disso:

1. **O valor imediato é o mecanismo, não a carga.** Rodar o dump hoje copia pouco. A ferramenta
   passa a valer de verdade depois do lançamento, quando prod acumular o dado que ninguém
   inventaria. Construí-la agora é construir antes de precisar — legítimo, desde que ninguém a
   avalie pelo tamanho do que ela copia na primeira execução.
2. **O risco inverte de lado.** Com prod quase vazia, o perigo deixa de ser "trazer muito dado" e
   passa a ser **destruir o destino em troca de quase nada**: a opção de limpar o destino (Q5)
   apagaria as fixtures do `global-setup.ts` e o `adm@in` para instalar um punhado de documentos.
   O caminho destrutivo é a superfície mais afiada desta feature hoje, não a leitura de prod.
3. **A armadilha do bootstrap fica mais provável, não menos.** Se prod tem só os logins de teste
   da própria dona, o dump povoa `users` com um ou dois documentos — o suficiente para **desligar**
   o bootstrap de primeiro-admin — e o remapeamento tem de acertar justamente esses. Errar com dois
   documentos tranca tanto quanto errar com duzentos. §A armadilha do bootstrap.

## Escopo

**Incluído:**

- **Ferramenta de linha de comando, rodada à mão pela dona na própria máquina.** Sem UI, sem
  endpoint HTTP, sem CI, sem agendamento.
- **Leitura do Firestore de produção** (`evinha-6fc89`), somente leitura, autenticada por
  **Application Default Credentials da identidade Google da dona** (`gcloud auth
  application-default login`) — nunca chave de service account em disco (Q4). Colocar o `gcloud`
  ao alcance da máquina (pin no `mise`, ou `nix` com autorização explícita no momento) **é parte
  do escopo** desta feature, não pré-requisito de outra pessoa.
- **Escrita do dado lido num ambiente de teste, com dois alvos assimétricos por construção** (Q2,
  mesmo padrão da feature irmã): o **emulador local é o default** — dado nunca sai da máquina; o
  projeto **`test-evinha` na nuvem** é alcançável só por intenção explícita **mais confirmação
  digitada**, porque nesse caminho dado pessoal real sai da máquina. **Produção continua
  estruturalmente inalcançável como destino** — não é uma terceira opção com mais confirmações; é
  um caminho que não existe.
- **Todas as coleções por default, `audit` incluída, com opt-out por flag** (Q3).
- **Limpeza opcional do destino antes de escrever** _(decisão da dona, Q5 — contra a proposta mais
  conservadora deste Analyst)_: o processo **oferece** limpar as coleções alvo do destino, atrás de
  confirmação explícita, em vez de exigir destino vazio e recusar. Ver §Limpeza do destino.
- **Remapeamento de identidade de login**: os documentos do destino têm de fazer sentido com os
  UIDs que existem *no destino*, não com os de prod. §Estratégia de remapeamento.
- **Relatório de execução** com contagens por coleção, o que foi remapeado, o que não casou e o
  que precisa de ação humana — em contagens e coordenadas, nunca em conteúdo de campo pessoal.
- **Recusa dura de alvo perigoso**, no mesmo idioma da feature irmã: o destino vem de um conjunto
  fechado onde produção **não é membro**.
- **Preservação literal de todos os ids de documento**, exceto os de `users` (§Levantamento).
- **Reexecutabilidade**: rodar de novo produz um destino equivalente, nunca um destino duplicado.

**Excluído (não-objetivos):**

- **Escrita em produção — não-objetivo duro.** O processo lê prod e nunca escreve nela. Não é
  "desencorajado": tem de ser incapaz. A direção nunca se inverte — não existe modo "restaurar
  teste em prod", nem por flag, nem por confirmação, nem por variável de ambiente.
- **Leitura do Firebase Auth de produção.** Não é necessária e por isso fica fora: o e-mail de
  todo login já está em `users/{uid}.email` **dentro do Firestore**. O processo nunca chama o
  Identity Platform de prod. _(Ressalva honesta: com a ADC da dona, a credencial **poderia** —
  a fronteira é do código, não do IAM. §Assimetria.)_ O Auth que o processo consulta é o **do
  destino**, para descobrir qual UID corresponde a cada e-mail.
- **Cópia de contas do Firebase Auth de prod para a nuvem de teste.** Criar contas reais de
  pessoas reais num segundo projeto é criar identidade, não copiar dado.
- **Anonimização, mascaramento ou geração de dado sintético a partir do dado de prod.** Se a
  necessidade for "dado realista sem ser real", isso é outra feature — e derivar fake de real é o
  vetor de vazamento mais sedutor que existe (mesmo não-objetivo da feature irmã).
- **Backup ou disaster recovery de produção.** Isto não é estratégia de backup e não deve ser
  citado como se fosse. Backup de prod é `gcloud firestore export` com agendamento, outro assunto.
- **Interface no SPA, endpoint HTTP, ou qualquer superfície permanente no app.**
- **Migração de esquema.** O dump copia o formato que prod tem para o destino. Se os dois lados
  divergirem de formato, isso é achado a reportar, não conserto a aplicar.
- **Dump parcial "inteligente" por regra de negócio** (só os últimos N eventos, só pessoas ativas).
  O recorte, se existir, é por coleção (Q3), nunca por conteúdo — filtro semântico é lógica de
  negócio duplicada fora do backend, e diverge no dia seguinte.
- **Fusão com `importacao-dados-reais-2026`.** São coisas diferentes; §Relação com a feature irmã.

## Levantamento do estado atual

> Feito por leitura do código em 2026-09-04. É o que sustenta a estratégia de remapeamento — sem
> isto, a Fase 2 desenharia um remapeamento genérico e caro para um problema que é estreito.

### Inventário de coleções

| Coleção | Id do documento | Referências que carrega | Dado pessoal |
|---|---|---|---|
| `users/{uid}` | **UID do Firebase Auth — por-projeto** | `pessoaId` | `displayName`, `email`, `photoURL` |
| `pessoas/{autoId}` | auto | `uids[]` (**UIDs por-projeto**), `mergedInto` | `name`, `nameFold`, `phone`, `phoneKey`, `nicknames` |
| `membros/{autoId}` | auto | `pessoaId`, `createdBy` | `endereco` (campo restrito a `secretario`) |
| `agendamentos/{autoId}` | auto | `pessoaId`, `plannedVolunteerPessoaId`, `actualVolunteerPessoaId`, `createdBy` | **`notes` — prosa livre escrita durante atendimento** |
| `prescricoes/{autoId}` | auto | `pessoaId`, `appointmentId`, `mergedInto`, `createdBy` | quem recebeu série de passes, quando |
| `passes/{autoId}` | auto | `pessoaId`, `prescricaoId`, `appointmentId`, `createdBy` | idem |
| `servicosMensais/{tipo}_{periodo}` | **determinístico** (AD-048) | `createdBy` | — |
| `inscricoesServicoMensal/{autoId}` | auto | `pessoaId`, `servicoId`, `createdBy` | — |
| `eventos/{autoId}` | auto | `createdBy`; `fundoCaixa*` embutido | — |
| `eventos/{id}/reservas/{autoId}` | auto | `pessoaId`, `createdBy` | o que a pessoa comeu e pagou |
| `eventos/{id}/produtos/{autoId}` | auto | `createdBy` | — |
| `audit/{autoId}` | auto | `actorPessoaId`, `targetId` | histórico nominal de quem fez o quê |

Nome e telefone **não são espelhados** em nenhum registro de módulo desde a P5/P7/P11 (AD-039,
AD-041, AD-046): identidade vive só em `pessoas` e é join vivo na leitura. Isso é o que torna o
dump tratável — a identidade tem um dono único, e o dump só precisa acertar esse dono.

### O achado que define a feature

**O UID do Firebase Auth aparece em exatamente três lugares no banco inteiro** (verificado por
varredura de todos os campos com `uid` no nome, em `backend/internal/`):

1. o **id do documento** `users/{uid}`;
2. o campo `uid` dentro desse mesmo documento;
3. o array `pessoas/{id}.uids`.

Todo o resto — `pessoaId`, `createdBy`, `actorPessoaId`, `targetId`, `appointmentId`,
`prescricaoId`, `servicoId`, `mergedInto` — referencia documentos cujos ids são **gerados pelo
Firestore e independentes de projeto**. Um id de `pessoas` copiado literalmente de prod para o
destino continua sendo um alvo válido para todas as outras referências.

**Consequência declarativa:** o dump copia tudo preservando os ids, e a única coisa que precisa
ser reescrita é o vínculo login↔pessoa. Não há remapeamento em cascata, não há tabela de
tradução de ids por coleção, não há reescrita de referência dentro de documento de módulo.

Esta afirmação é um invariante, e por L-015 ela precisa de mecanismo, não de fé: a Fase 2 deve
**verificar** a lista de campos que contêm UID contra o código, e a verificação precisa falhar
alto quando um campo novo aparecer. Um campo de UID acrescentado ao modelo depois desta spec, e
não remapeado, produz vínculo quebrado silencioso — exatamente o defeito que a feature existe
para evitar.

### Credenciais hoje

- O backend usa **Application Default Credentials** (`firebase.NewApp` sem `option.WithCredentials`,
  `backend/internal/firebase/client.go`) e escolhe o projeto por `FIREBASE_PROJECT_ID`.
- O emulador é escolhido por **variável de ambiente do processo** (`FIRESTORE_EMULATOR_HOST`,
  `FIREBASE_AUTH_EMULATOR_HOST`), não por código. `just` as exporta globalmente (AD-022).
- Em CI, a credencial é uma chave de service account em `secrets.DEPLOY_SA_KEY`, por ambiente.
- Na máquina da dona **não há credencial de produção hoje**, e não há `gcloud` instalado.
- O `.gitignore` já ignora `*-service-account*.json` e `service-account*.json`.

**A armadilha que a Fase 2 vai encontrar, registrada aqui porque muda o desenho:** a variável
`FIRESTORE_EMULATOR_HOST` é **global ao processo**. Se ela estiver setada, *todo* cliente Firestore
daquele processo fala com o emulador — inclusive o que deveria ler prod, que passaria a ler um
banco vazio e reportar "produção não tem nada". Se ela não estiver setada, *todo* cliente fala com
projeto real — inclusive o de escrita. **As duas configurações erradas falham em direções opostas
e nenhuma delas grita.** É o AD-011 elevado a dois clientes no mesmo processo. Não decido aqui como
resolver (dois processos, dump em arquivo intermediário, conexão explícita ao emulador sem a var);
decido que **o processo não pode depender de uma variável global para distinguir origem de
destino**.

## Comportamento

- **Quando** o operador dispara o dump e o ambiente não prova que o **destino** é um banco de
  teste, o sistema deve **abortar antes de qualquer I/O** — antes de ler uma linha de produção —
  com mensagem em pt-BR dizendo o que faltou.
- **Quando** o operador dispara o dump sem credencial de produção disponível, o sistema deve
  abortar com mensagem nomeando o que falta e como obter, **sem** cair em nenhum default.
- **Quando** o operador dispara o dump com origem e destino corretos, o sistema deve ler as
  coleções de produção, reproduzi-las no destino preservando todos os ids de documento exceto os
  de `users`, remapear os vínculos de login, e emitir um relatório de execução.
- **Quando** um documento de `users` de produção tem e-mail que corresponde a uma conta existente
  no Auth do destino, o sistema deve gravar aquele documento **sob o UID do destino**, com o campo
  `uid` correspondente, e trocar o UID de prod pelo UID do destino no array `uids` da Pessoa
  vinculada.
- **Quando** um documento de `users` de produção **não** tem correspondente no destino, o sistema
  deve **omitir aquele documento** e **omitir aquele UID** do array `uids` da Pessoa — nunca gravar
  um `users/{uidDeProd}` que ninguém consegue autenticar, e nunca deixar um UID de prod pendurado
  em `pessoas.uids`. A Pessoa é gravada mesmo assim, com seus papéis: ela existe, só não tem login
  no destino. O relatório lista essas pessoas como **pendentes de vínculo manual**.
- **Quando** o alvo é o emulador local, o sistema **pode** reconstituir as contas de Auth com os
  mesmos UIDs de produção, caso em que o remapeamento é a identidade e nenhum login é omitido.
  Contra um projeto real isso não é possível: o UID de uma conta que já existe não muda.
- **Quando** o dump termina, o destino deve ter **pelo menos um login que resolva para uma Pessoa
  com `roles.gestao = "admin"`**. Se não tiver, o sistema deve dizê-lo em voz alta no relatório,
  como falha, nomeando o que fazer — ver §A armadilha do bootstrap.
- **Quando** o destino já contém dado, o sistema deve **dizer o que encontrou** (coleção e
  contagem) e **oferecer limpá-lo**, aguardando confirmação explícita do operador. Sem confirmação,
  não escreve. Nunca mescla dump por cima de dado existente em silêncio, e nunca limpa sem
  perguntar.
- **Quando** o operador confirma a limpeza, o sistema deve apagar **somente as coleções que ele
  próprio vai escrever**, nomeando-as antes — nunca varrer o banco de destino por completo.
- **Quando** uma coleção de produção está vazia, o sistema deve reportá-la como vazia e continuar
  — coleção vazia é informação, não erro.
- **Quando** a leitura de produção falha no meio (rede, permissão, cota), o sistema deve parar,
  dizer onde parou e **não deixar o destino num estado que se pareça com um dump completo**.
- **Quando** o processo grava qualquer artefato em disco (relatório, arquivo intermediário, mapa
  de UIDs), ele deve gravá-lo **dentro da área ignorada pelo git**, nunca fora.
- **Quando** o sistema reporta qualquer coisa, o relatório identifica documentos por **coleção e
  id**, nunca por conteúdo de campo pessoal — sem nome, sem telefone, sem endereço, sem `notes`.

## Regras e restrições

### Assimetria origem↔destino — a regra que sangra nesta feature

- **Origem e destino nunca vêm da mesma configuração.** Não existe um parâmetro "projeto" usado
  pelos dois lados, nem um par `--de/--para` simétrico onde inverter a ordem inverte a direção.
  Origem é sempre produção; destino vem de um conjunto fechado que **não contém produção**.
- **O identificador de produção não é um valor recusado por comparação no lado do destino: é um
  valor que o destino não tem como assumir.** Um `if destino == prod → aborta` é uma linha que
  alguém remove ou contorna. Mesma doutrina da feature irmã, aplicada ao lado que escreve.
- **A credencial de produção é usada só para leitura — e o trade-off da Q4 tem de ser dito em voz
  alta, não escondido.** A escolha da dona (ADC da própria identidade Google, sem chave em disco)
  é a melhor opção contra **vazamento**: não existe segredo em disco para commitar, copiar ou
  esquecer. Mas ela é a **pior** opção contra **privilégio**: a identidade dela é dona do projeto,
  então a credencial que o processo carrega *pode* escrever em prod e *pode* ler o Identity
  Platform — ela simplesmente não é usada para isso. A alternativa (chave de service account com
  papel de leitura) inverteria exatamente os dois lados: incapaz por IAM, e um segredo a mais no
  disco.
  **Consequência para a Fase 2, e é uma consequência dura:** como a restrição de escrita em prod
  **não** é imposta pelo IAM nesta configuração, ela tem de ser imposta pela estrutura do código —
  o cliente de origem nunca é passado a nenhuma função que escreve, e não existe caminho em que
  destino e origem sejam a mesma variável. Um `if` que compara identificadores de projeto não
  serve (L-015: invariante declarado sem mecanismo). Se a Fase 2 não conseguir uma prova
  estrutural, a decisão volta para a dona com a opção da chave de leitura em cima da mesa.
- **A ausência de configuração é falha dura, nunca default silencioso.** Precedentes do
  repositório que esta feature segue e não contradiz: `justfile` (AD-022), `internal/testsupport`,
  `.claude/hooks/emulator-guard.mjs`.

### Identidade

- **Todos os ids de documento são preservados literalmente, exceto os de `users`.** É o que
  mantém válidas todas as referências cruzadas sem tabela de tradução.
- **O e-mail é a chave de junção entre os dois ambientes** — é o mesmo em prod e em teste porque é
  a mesma conta Google, e já está no Firestore (`users/{uid}.email`). O UID nunca é chave.
- **O dump não concede papéis a ninguém que não os tivesse em produção.** Os papéis vêm de
  `pessoas/{id}.roles` como estão em prod. O dump não promove, não rebaixa, não "garante acesso".
  A única exceção é a verificação de admin do §bootstrap, que **detecta e reporta**, não conserta
  sozinha.
- **Cadeias de mesclagem (`mergedInto`) são copiadas como estão.** Tombstone é estado legítimo do
  modelo (AD-042/AD-047); "limpar" a cadeia no dump é reescrever história.

### A armadilha do bootstrap — a mais provável de todas

`BR-AUTH-008`: o primeiro login a acontecer com a coleção `users` **vazia** recebe
`roles.gestao = "admin"` automaticamente. `BR-AUTH-009`: qualquer login posterior sem vínculo
prévio gera uma `Pessoa` **nova** com `roles = {}`.

Consequência direta e não-óbvia: **um dump bem-sucedido desliga o bootstrap.** Com `users` povoada
pelo dump, o login seguinte da dona no ambiente de teste só funciona se o UID **dela naquele
ambiente** estiver entre os documentos gravados. Se não estiver, o `SyncUser` cria uma Pessoa nova
vazia e ela cai em `/espera` — trancada fora do ambiente de teste pelo próprio dump, com o dado
todo lá dentro e nenhum jeito de olhar. É a mesma classe de incidente da L-005, chegando por outra
porta.

Por isso a regra: **o dump não é bem-sucedido enquanto pelo menos um login do destino não resolver
para uma Pessoa com `roles.gestao = "admin"`.** O sistema verifica isso e reporta; a saída do
relatório diz explicitamente qual login é esse.

### Limpeza do destino — decisão da dona, e por que ela é a parte mais afiada

_(Q5, 2026-09-04. Este Analyst propôs "exigir destino vazio e recusar"; a dona escolheu
**oferecer limpar**. Registrado como decisão dela, não como default do processo — quem ler isto
depois precisa saber que a opção destrutiva foi pedida, não herdada por conveniência.)_

- A limpeza **nunca é implícita**. É oferecida, nomeando cada coleção e a contagem de documentos
  que serão apagados, e só acontece após confirmação explícita.
- A limpeza alcança **somente as coleções que o dump escreve**. Nunca "limpar o banco".
- **A limpeza não toca o Firebase Auth do destino.** As contas continuam existindo — é justamente
  delas que sai o remapeamento por e-mail, e apagá-las tornaria o dump impossível de completar.
- **O que a limpeza custa no emulador, e que precisa ser dito antes, não descoberto depois:** ela
  apaga as fixtures do `frontend/e2e/global-setup.ts` (as `Pessoa`s com id `pessoa-<uid>`) e o
  admin manual `adm@in`. Sem eles, o e2e falha e a dona perde o login de teste manual — o mesmo
  dano da L-005, agora por um caminho deliberado em vez de acidental. O re-seed é conhecido e
  barato (re-rodar o `globalSetup`, idempotente), mas tem de sair no relatório como passo
  pendente, não ficar na memória de quem rodou.
- **Com produção quase vazia (Q1), esse custo pode superar o ganho.** A ferramenta não decide isso
  pela dona: ela mostra o que vai apagar e o que vai trazer, **nesta ordem**, e deixa ela escolher
  com o número na frente.

### Privacidade

- **Coleção e id, nunca conteúdo.** Nenhuma mensagem, log, relatório ou `println` de depuração
  reproduz `name`, `phone`, `email`, `endereco` ou `notes`. Diagnóstico é
  `agendamentos/abc123: pessoaId sem correspondente`.
- **`agendamentos.notes` é o campo mais sensível do banco** — prosa livre escrita durante
  atendimento, pode conter informação de saúde ou de vida pessoal. É copiado como qualquer outro
  campo e **nunca** é ecoado, nem truncado, nem "só para conferir o encoding". A mesma disciplina
  que a feature irmã fixou para o mesmo campo (R14 de lá).
- **Todo artefato gerado fica dentro da área ignorada pelo git.** `gitleaks` não cobre nada disto,
  pelo mesmo motivo já escrito no `.gitignore`: PII não tem assinatura.
- **Nenhuma fixture de teste é derivada do dado de prod.** As fixtures do dumper são construídas à
  mão, com nomes obviamente inventados.
- **Nenhum valor de campo pessoal entra em artefato de spec, PR, issue ou mensagem de commit.**
  Vale para `Architect.md`, `tasks.md` e para qualquer transcrição de sessão de agente — este
  último vetor não é mitigável por `.gitignore`, só por disciplina.

### Convenções do projeto

- Mensagens do processo em **pt-BR**. Datas ISO-8601 no wire, `dd/MM/yyyy` na exibição, 24h, CAD.
- **Mobile vs desktop: não se aplica.** Ferramenta de linha de comando, sem superfície de UI.
  Registrado explicitamente para que a Fase 2 não invente tela.
- A ferramenta é operação de dev com risco de alvo, e o `justfile` é o caminho canônico do loop de
  dev — ficar de fora dele empurraria a dona para um comando cru, que é o failure mode do AD-011.
  A forma concreta é da Fase 2.

## Estratégia de remapeamento de identidade

> Declarativa. O **quê** precisa casar; o **como** é Fase 2.

**O que precisa ser verdade no destino para `pessoas`/`users` fazerem sentido:**

1. Toda `Pessoa` de prod existe no destino **com o mesmo id**, porque todo o resto do banco aponta
   para ele.
2. Todo documento `users` do destino tem como id um UID que **existe no Auth do destino** — do
   contrário é um login que ninguém consegue autenticar, e um registro que só serve para desligar
   o bootstrap.
3. `users/{uid}.pessoaId` e `pessoas/{id}.uids` são **espelhos um do outro**. Um UID que aparece
   num sem aparecer no outro é o defeito que a P6 (`AD-042`) existiu para consertar — o dump não
   pode reintroduzi-lo. Toda omissão de login tem de remover as duas pontas, não uma.
4. A proteção de último admin (`BR-ACL-010`) conta pessoas-admin **com `len(uids) > 0`**. Um
   remapeamento que esvazie `uids` de todas as pessoas-admin produz um destino sem nenhum admin
   contável — e é exatamente o cenário do §bootstrap.

**A ponte entre os dois ambientes é o e-mail**, e ela é assimétrica por natureza:

| Situação em prod | Situação no destino | O que precisa acontecer |
|---|---|---|
| login com e-mail E | existe conta com e-mail E | grava `users/{uidDestino}`, troca o UID em `pessoas.uids` |
| login com e-mail E | não existe conta com e-mail E, destino = **emulador** | pode reconstituir a conta (o emulador aceita UID escolhido) e o remapeamento vira identidade |
| login com e-mail E | não existe conta com e-mail E, destino = **projeto real** | omite o login das duas pontas; a Pessoa fica sem vínculo e entra no relatório como pendente de vínculo manual |
| — | conta no destino cujo e-mail não existe em prod | não é tocada; se o destino for limpo antes, o login volta a ser "novo" e cai em `BR-AUTH-009` |

**Recuperação já existe e não precisa ser inventada:** o painel de admin tem
`POST /users/{uid}/vinculo` (`BR-ACL-019`, gate `gestao: admin`), que liga um login a uma Pessoa
existente pela mesma mecânica de mesclagem. Um login que o dump não conseguiu casar é conserto de
um clique, feito por gente, com audit — desde que **alguém consiga entrar como admin**, o que
fecha de volta no §bootstrap.

**A verificar na Fase 2, não afirmado aqui:** contra um projeto real, criar uma conta de Auth com
e-mail E e UID escolhido *antes* de a pessoa logar com Google pode fazer o provider Google ser
vinculado à conta existente no primeiro login (comportamento de "uma conta por e-mail"), o que
tornaria o remapeamento desnecessário também na nuvem. Isso depende de configuração do projeto e
**não deve ser assumido** — se a Fase 2 quiser esse caminho, tem de comprová-lo contra o projeto
real antes de desenhar em cima.

## Riscos de privacidade e vetores de vazamento

Em ordem aproximada de probabilidade. Comparados explicitamente com a feature irmã, que já
estabeleceu o padrão do repositório — o que muda aqui é que o dado **não é escolhido pela dona**:
ela põe três planilhas numa pasta lá; aqui vem tudo o que estiver em prod, incluindo o que ela não
lembra que está.

| # | Vetor | Coberto por | Novo em relação à feature irmã? |
|---|---|---|---|
| 1 | Credencial de produção na máquina | **Fechado por Q4 na forma mais segura**: ADC da identidade Google da dona, nenhuma chave em disco. O `.gitignore` já cobre `*service-account*.json` caso alguém regrida para chave | **Sim — vetor inteiramente novo** |
| 2 | Credencial de prod com permissão maior que leitura — **é o caso**: a ADC da dona é dona do projeto e pode escrever | **Não coberto por IAM nesta configuração** (consequência declarada da Q4). Só a estrutura do código separa origem de destino; ver §Assimetria. É o risco residual mais alto desta feature | **Sim** |
| 3 | Dado de prod subindo para `test-evinha` na nuvem, visível a quem tem acesso ao ambiente de teste | **Vetor aceito, não eliminado** (Q2): o caminho existe porque a dona o quer. Nunca default, sempre com confirmação digitada — decisão consciente a cada execução, nunca efeito colateral | Mesmo vetor da irmã, com dado pior (endereço + `notes`) |
| 4 | Arquivo intermediário do dump (JSON, mapa de UIDs, cache) nascendo fora da área ignorada | regra "todo artefato dentro da área ignorada" | Igual à irmã |
| 5 | Relatório com conteúdo de campo pessoal, colado em issue, PR, commit ou prompt | regra "coleção e id, nunca conteúdo", aplicada **no código que gera a mensagem** | Igual |
| 6 | `agendamentos.notes` ecoado em log de erro | mesma regra, com o campo nomeado | Igual (a irmã já nomeou este campo) |
| 7 | Transcrição de sessão de agente com dado real no contexto | não mitigável por ferramenta; disciplina: agregado, nunca listagem | Igual |
| 8 | Snapshot exportado do emulador com o dado dentro (`emulator-data/`) | já ignorado — **verificar que continua e que o caminho bate** | Igual |
| 9 | Artefato de Playwright rodado contra o banco dumpado (trace, screenshot) | já ignorado; só vira risco se alguém rodar e2e contra o destino povoado | Igual |
| 10 | Fixture de teste do dumper derivada do dado de prod | não-objetivo explícito + fixtures sintéticas | Igual |

**O que a feature irmã já resolveu e esta herda sem redesenhar:** as duas camadas de `.gitignore`
(pasta inteira + extensão em qualquer caminho) e o gate de commit que recusa arquivo de dado
mesmo com `git add -f` (mitigação 2 de lá, ainda pendente de implementação). Se o dump gerar
arquivo intermediário, o formato dele (`.json`? `.ndjson`?) **não está coberto pelas camadas
atuais**, que só listam extensões de planilha — isso é item concreto para a Fase 2, não detalhe.

## Riscos de escala e performance

**Hoje o volume é pequeno** (Q1: prod sem uso real), e é exatamente por isso que esta seção
importa: a ferramenta vai ser escrita e testada contra um banco quase vazio, e depois usada, meses
adiante, contra um banco que acumulou temporadas de almoço e de atendimento. Um dumper que só
funciona no volume em que foi escrito falha na única execução que valia a pena — e falha longe da
sessão que o escreveu.

Por isso a regra vale desde já: **contar documentos por coleção antes de copiar qualquer um**, e
projetar para o volume que não existe ainda. Nenhum dos itens abaixo deve ser adiado com "hoje
cabe na memória".

- **Custo e cota de leitura em produção.** Um dump completo é uma leitura por documento, num
  projeto real, faturada. `audit` é a coleção que mais cresce e provavelmente vai dominar o total
  — ela entra por default (Q3), e o opt-out existe justamente para quando esse custo aparecer.
- **Subcoleções exigem travessia por pai.** `eventos/{id}/reservas` e `eventos/{id}/produtos` não
  são alcançáveis por uma varredura de coleções de topo. Existe índice de collection group para
  `reservas.pessoaId` (`firestore.indexes.json`), mas isso é para consulta por campo, não para o
  dump — a estratégia de travessia é decisão da Fase 2, e "esqueci as subcoleções" é o modo de
  falha mais silencioso possível (o dump termina verde com eventos sem reservas nenhuma).
- **Teto de 500 operações por batch/transação do Firestore.** Já mordeu o projeto (P12, teto de
  mesclagem). Escrita em lotes é obrigatória, não otimização.
- **Limite de escrita do destino.** O emulador guarda dado em memória — um dump grande pode
  derrubá-lo, e ele não avisa antes. Um projeto real tem rampa de escrita sustentada.
- **Paginação obrigatória na leitura.** Carregar uma coleção inteira em memória antes de escrever
  qualquer coisa transforma o volume de prod em requisito de RAM da máquina da dona.
- **O dump não é um instantâneo consistente.** Não há transação entre coleções, e prod pode estar
  sendo usada durante a leitura. Para um banco de teste isso é aceitável; o que **não** é
  aceitável é o relatório afirmar consistência que não tem. Se um instantâneo real for necessário,
  isso é decisão de arquitetura própria (PITR), não um detalhe.
- **Retomada.** Uma execução longa que morre no meio deixa o destino parcial. Ou o processo é
  retomável, ou ele deixa o destino explicitamente marcado como incompleto. As duas são
  aceitáveis; "parcial e indistinguível de completo" não é.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Login em prod cujo e-mail não tem conta no destino | Documento `users` omitido **e** UID removido de `pessoas.uids`; Pessoa gravada com os papéis; reportado como pendente de vínculo manual |
| Duas contas no destino com o mesmo e-mail | Não deve acontecer (Firebase impede por padrão); se acontecer, recusa reportada — nunca escolher uma por heurística |
| Login em prod sem `email` no documento | Recusa reportada. Não há outra chave de junção; adivinhar por `displayName` é fabricar identidade |
| `users/{uid}.pessoaId` apontando para Pessoa inexistente ou tombstone em prod | Copia o estado como está e reporta; a cura é do `SyncUser`/`reresolve`, que já sabem fazer isso (AD-042). O dump não cura |
| `pessoas.uids` contendo UID sem documento `users` correspondente em prod | Reporta a inconsistência de origem; o UID não é remapeável e sai do array no destino |
| Nenhum login remapeado tem `roles.gestao = "admin"` | **Falha reportada em voz alta** com instrução — o destino é inutilizável sem isso (§bootstrap) |
| Destino já povoado | Reporta coleção e contagem do que existe, **oferece limpar**, aguarda confirmação. Sem confirmação, não escreve. Nunca mescla (Q5) |
| Destino é o emulador com as fixtures do e2e e o `adm@in` dentro | A limpeza os apaga. Tem de ser dito **antes** da confirmação e sair no relatório como re-seed pendente (L-005) |
| Operador confirma a limpeza e o dump falha logo depois | Destino fica vazio e sem dump — pior que o estado inicial. O relatório tem de dizer isso sem rodeio, e o re-seed do e2e vira ação imediata |
| Coleção nova em prod que a ferramenta não conhece | Reportada como não copiada, nomeando a coleção. Nunca ignorada em silêncio — é como o dump apodrece com o tempo |
| Campo novo contendo UID, acrescentado ao modelo depois desta spec | A verificação da Fase 2 tem de falhar alto; sem isso o vínculo quebra em silêncio (L-015) |
| Valores monetários em centavos (int) atravessando serialização intermediária | Precisam continuar inteiros no destino. Round-trip por JSON genérico transforma número em `float64` e grava `double` onde havia `integer` — corrupção silenciosa de tipo que nenhuma tela mostra |
| Campos de tempo (`time.Time` → `Timestamp` nativo) | Precisam voltar como `Timestamp`, não como string ISO. O boundary já mordeu o projeto uma vez (firebase.md §7, "Invalid Date") |
| Campos `*float64` (capacidade, pools de walk-in) e mapas aninhados (`fundoCaixa*`, `roles`) | Copiados com o tipo preservado; `null` explícito é diferente de campo ausente e os dois têm significado no modelo |
| Documento com campo do tipo referência do Firestore | Não existe no modelo hoje (todas as referências são string), mas uma serialização genérica quebraria nele — reportar, não converter |
| Emulador reiniciado no meio do dump | Estado parcial no destino; o relatório diz onde parou. Não há rollback |
| Dump rodado com o emulador da dona de pé e em uso | O destino é o emulador vivo dela: sobrescreve o estado de teste manual, inclusive o `adm@in`. Precisa ser dito antes, não descoberto depois (L-005) |
| Ids de fixture do e2e (`pessoa-<uid>`) no emulador | Um dump que limpa `pessoas` derruba as fixtures do `global-setup.ts`; re-semear é passo conhecido, mas tem de estar no relatório |
| Produção vazia ou quase vazia | **É o estado de hoje** (Q1). Reporta contagens e termina; não é erro. Mas se o operador tiver confirmado a limpeza do destino, apagar muito para trazer pouco é o resultado ruim — por isso a oferta de limpeza mostra os dois números antes de pedir confirmação |
| Credencial de prod expirada ou sem permissão | Falha clara nomeando o que falta, antes de qualquer escrita no destino |

## Questões resolvidas

As cinco que dependiam da dona foram enviadas e respondidas em **2026-09-04**. Quatro confirmaram
a proposta; **a Q5 foi contra ela**, e isso está registrado como escolha dela.

| # | Pergunta | Resposta da dona |
|---|---|---|
| **Q1** | O que existe em produção hoje? | **"Só teste meu, sem uso real ainda."** Confirma a memória `project_lancamento_banco_limpo`. A feature é infraestrutura de teste, não urgência operacional — consequências em §O que a resposta da Q1 muda |
| **Q2** | Destino: só emulador, ou também a nuvem? | **Os dois, assimétricos** — emulador default, `test-evinha` atrás de flag explícita + confirmação digitada, prod estruturalmente inalcançável. Mesmo padrão da feature irmã |
| **Q3** | Todas as coleções, ou tudo menos `audit`? | **Tudo por default, `audit` incluída**, com flag de opt-out disponível |
| **Q4** | Como o script autentica em produção? | **`gcloud auth application-default login`** — identidade Google dela, **nenhuma chave em disco**. Instalar/pinar o `gcloud` (mise, ou nix com autorização no momento) entra no escopo das Fases 2/4 |
| **Q5** | O que acontece se o destino já tiver dado? | **Oferecer limpar, atrás de confirmação explícita** — não exigir destino vazio e recusar. _Contrária à proposta conservadora deste Analyst; é decisão dela._ §Limpeza do destino |

E as que o levantamento fechou sozinho, sem precisar dela:

| Pergunta | Resposta |
|---|---|
| O dump pode escrever em produção? | **Não.** Não-objetivo duro e estruturalmente impedido, não meramente desencorajado. A direção nunca se inverte |
| Precisa remapear ids de outras coleções além de `users`? | **Não.** Todo id fora de `users` é gerado pelo Firestore e independente de projeto; a única identidade por-projeto é o UID do Auth, e ele vive em três lugares (§Levantamento) |
| Qual é a chave de junção entre prod e teste? | **O e-mail**, que já está em `users/{uid}.email` no Firestore. O UID nunca é chave |
| Precisa ler o Firebase Auth de produção? | **Não** — e é por isso que fica fora do escopo. O e-mail já está no Firestore; a credencial de prod não precisa alcançar Identity Platform |
| O dump concede papéis? | **Não.** Copia `roles` como estão em prod. A verificação de admin detecta e reporta; não promove |
| Copia `mergedInto`/tombstones? | **Sim**, como estão. Tombstone é estado legítimo (AD-042/AD-047) |
| Precisa de `onSnapshot`, mudança em `firestore.rules` ou índice novo? | **Não.** Escreve nas coleções que já existem, por fora do SPA |
| É mobile ou desktop? | **Nenhum dos dois** — ferramenta de linha de comando, sem UI |
| Isto é backup de produção? | **Não**, e não deve ser citado como se fosse |
| Isto é a mesma coisa que `importacao-dados-reais-2026`? | **Não.** §Relação com a feature irmã |
| `gitleaks` protege o dado dumpado? | **Não** — PII não tem assinatura. Já registrado no `.gitignore` do repositório |

## Relação com `importacao-dados-reais-2026`

**São features distintas e não devem ser fundidas.** A irmã traz dado **de fora** do sistema (três
planilhas de 2026, layout visual, mapeamento incerto, regra de negócio aplicada linha a linha,
recusas que são o achado do exercício). Esta espelha dado que **já está no modelo**, já validado
pelas regras quando foi criado: não há parser, não há mapeamento, não há recusa por regra de
negócio. O trabalho difícil de lá (reconstruir modelo a partir de grade) não existe aqui; o
trabalho difícil daqui (credencial de produção e remapeamento de identidade) não existe lá.

**O que se reaproveita, e é bastante:**

- **A doutrina de alvo seguro** — destino de conjunto fechado sem prod, ausência de configuração é
  falha dura, confirmação digitada para a nuvem. Copiar a postura, e de preferência o mecanismo.
- **As camadas de `.gitignore`** já instaladas e testadas com arquivos-isca, mais o gate de commit
  ainda pendente lá. Se esta feature gerar arquivo intermediário, a extensão dele precisa entrar
  na camada 2 — hoje ela só lista extensões de planilha.
- **A disciplina de relatório** — coordenada/id, nunca conteúdo; `agendamentos.notes` nomeado
  explicitamente como campo a nunca ecoar.
- **A área de trabalho ignorada** (`dados-reais/`) como precedente de onde artefato de dado
  pessoal vive. Se esta feature usa a mesma pasta ou uma irmã é decisão da Fase 2.

**Onde as duas se encontram de verdade:** a lógica de *conectar com segurança ao destino de teste*
é a mesma nas duas, e é o único candidato honesto a utilitário compartilhado. Quem implementar
primeiro deve deixá-la extraível; quem implementar depois deve usá-la em vez de escrever a
segunda cópia — é exatamente o erro que `FoldName`/`CanonPhone` já cometeram uma vez neste
repositório (a terceira cópia da função de dobra).

**Ordem sugerida:** a irmã está com a Fase 1 completa aguardando gate de Fase 2. Se as duas forem
implementadas, a irmã primeiro — ela já instalou as camadas de proteção e não precisa de
credencial de produção, então é a mordida mais barata das duas para estabelecer o mecanismo de
alvo seguro que esta aqui vai herdar.

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica — a dona (`gestao: admin`), ver o
      sistema de teste sob o dado que existe de verdade em produção
- [x] Fronteiras de escopo explícitas — escrita em prod, leitura do Auth de prod, anonimização,
      backup e migração de esquema ficam fora
- [x] **Todas as ambiguidades resolvidas** — as cinco questões que dependiam da dona (Q1..Q5)
      voltaram respondidas em 2026-09-04, quatro confirmando a proposta e **uma contra ela** (Q5,
      limpeza do destino), registrada como decisão dela. Nenhuma pergunta e nenhum insumo em aberto
- [x] Comportamento declarativo, não prescritivo — nenhum arquivo, pacote, biblioteca ou mecanismo
      concreto prescrito; a armadilha do `FIRESTORE_EMULATOR_HOST` está registrada como restrição,
      não como solução
- [x] Edge cases identificados — 19, com os de tipo (centavos, `Timestamp`, `*float64`) que só
      aparecem quando dado atravessa serialização
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada — não se aplica, ferramenta de linha de comando

---

## Cross-references

- `CLAUDE.md` §Invariantes que sangraram — AD-011 (vars de emulador; esta feature é o caso
  inverso), AD-002 (mutação + audit)
- `specs/archive/2026-09-05-importacao-dados-reais-2026/Analyst.md` — feature irmã: doutrina de alvo seguro, camadas
  de `.gitignore`, disciplina de relatório, `agendamentos.notes` (R14)
- `specs/STATE.md` — AD-039/AD-041/AD-046 (catálogo central e identidade por join), AD-042
  (cadeia de mesclagem, cura do vínculo), AD-047 (consistência pós-mesclagem), AD-048 (id
  determinístico de `servicosMensais`), AD-025 (`test-evinha` e ambientes), L-005 (suíte
  destrutiva contra o emulador vivo da dona; `adm@in`), L-013 (gate não instalado é
  indistinguível de gate que passou), L-015 (invariante sem mecanismo)
- `docs/business-rules/auth.md` — `BR-AUTH-008` (bootstrap do primeiro admin), `BR-AUTH-009`
  (login novo nasce com `roles = {}`), `BR-AUTH-016` (`/auth/reresolve`)
- `docs/business-rules/controle-de-acesso.md` — `BR-ACL-001` (shape de `pessoas`), `BR-ACL-010`
  (proteção de último admin conta `uids`), `BR-ACL-019` (vínculo de login, a via de recuperação)
- `.claude/procedures/DATA_RESET_P5.md` — formato de runbook para operação destrutiva conduzida;
  a Fase 2 provavelmente precisa de um irmão dele
- `.claude/conventions/firebase.md` §2 (vars de emulador), §7 (`Timestamp` no boundary)
- `backend/internal/admin/service.go` — `SyncUser`, o bootstrap e a cura do vínculo
- `backend/internal/admin/types.go` — `UserDoc` (`email` está aqui: a chave de junção)
- `backend/internal/pessoas/types.go` — `Pessoa.UIDs`, `Pessoa.Roles`, `mergedInto`
- `backend/internal/firebase/client.go` — Application Default Credentials, projeto por env
- `frontend/e2e/global-setup.ts` — como contas do emulador são semeadas hoje (`signInWithIdp` com
  `sub` estável); precedente do que "reconstituir conta no emulador" significa
