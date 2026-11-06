# Analyst: Catálogo de Pessoas — Autorização por Pessoa (P5)

> Fase 1 — definição do problema. Aprovada antes de a arquitetura começar.

## Goal / Outcome

**Scope classification:** Complex

Hoje o sujeito de autorização do sistema é o **login**: `users/{uid}.roles` é a fonte única
de papéis (BR-ACL-001), cada requisição resolve permissão lendo `users/{uid}`, e o SPA lê os
papéis por `onSnapshot` no mesmo documento (BR-AUTH-011). A consequência é que **uma pessoa
com dois logins Google é duas pessoas para o sistema**: quem entra com a conta pessoal e
depois com a do trabalho nasce de novo com `roles = {}`, cai na tela de espera e depende de
um admin reatribuir tudo à mão — sem que ninguém, nem o admin, veja que se trata da mesma
pessoa.

A P1 já deixou o modelo pronto para resolver isso: `Pessoa` é o registro de identidade
compartilhada e carrega `uids []string` — **sem nenhum write path** (`pessoas/types.go`:
_"Nasce []; sem write path nesta fatia (P5)"_). A P5 é a mordida que consome esse vínculo:
**a autorização passa a pertencer à Pessoa, não ao login.**

Duas necessidades da dona movem a fatia:

1. **Mesma pessoa, dois logins Google** — os dois logins têm exatamente o mesmo acesso, e
   alterar papéis uma vez vale para ambos.
2. **Saber quem é o usuário logado no catálogo** — o sistema resolve o UID da sessão para
   uma `Pessoa`, e os registros de módulo passam a atribuir autoria à **pessoa**, não ao
   login. Fecha, de quebra, o achado de UX **AU1/AUD2** (prioridade Alta): o filtro da tela
   de auditoria exige UIDs que ninguém memoriza.

## Scope

Mordida de **mudança de modelo de autorização + retrofit de autoria**. Toca backend inteiro
(todos os pacotes gravam `createdBy`), frontend (painel admin + guardas + leitura realtime
de papéis), Firestore (schema, rules) e operação (limpeza de dados).

**Incluído:**

- **A `Pessoa` passa a ser o sujeito de autorização.** O conjunto de papéis é único por
  pessoa e vale para todos os logins vinculados a ela. Os valores e a semântica de cada
  papel (`gestao`, `almoco`, `atendimento`, `membros`) ficam **exatamente** como estão em
  `docs/business-rules/controle-de-acesso.md` — muda o **sujeito** que os carrega, não o
  vocabulário.
- **Todo login tem uma Pessoa, sempre.** No primeiro login, o sistema cria a `Pessoa`
  correspondente automaticamente (a partir da identidade do Google) e a vincula ao UID.
  Não existe login sem Pessoa, nem registro de módulo sem pessoa autora.
- **Vínculo de um segundo login a uma Pessoa existente**, como ação manual e explícita de
  admin no painel de gestão: o admin encontra a pessoa no catálogo e anexa aquele login a
  ela. Os papéis resultantes são a **união** dos dois conjuntos.
- **Desvínculo** de um login, também por admin, devolvendo aquele login à condição de
  identidade separada e **sem acesso**.
- **Retrofit de autoria: os registros de módulo passam a referenciar a `Pessoa` autora em
  vez do UID cru.** Alcança todo campo `createdBy` (`Evento`, `Reserva`, `Produto`,
  `Agendamento`, `Membro`, `Pessoa`) e o `actorUid` do audit. **Formato único** — o UID cru
  deixa de ser aceito e não há caminho de leitura para o formato antigo.
- **Limpeza total dos dados** (`test` **e** `prod`, todas as coleções) como parte do
  corte para o formato único, em vez de migração/backfill ou suporte a dois formatos.
  Decisão explícita da dona.
- **Painel admin agrupado por pessoa**: a lista de usuários passa a ter uma linha por
  pessoa, com os logins dela listados dentro, e os papéis atribuídos ali valem para todos.
- **Filtro da auditoria por pessoa** em vez de por UID digitado (fecha AU1/AUD2).

**Excluído (não-objetivos):**

- **Retrofit dos campos de voluntário do Atendimento** (`plannedVolunteerUid`,
  `actualVolunteerUid`): não existem hoje — a #8b, que os cria, está suspensa (B-001). O
  requisito é **empurrado para a #8b** (decisão da dona nesta sessão): quando a #8b for
  retomada, esses campos nascem apontando `Pessoa`, não UID. Registrar na spec da #8b ao
  retomar, no grounding pass já previsto por B-001.
- **Match automático de um login novo com uma `Pessoa` existente** por e-mail ou telefone.
  O vínculo é sempre ato manual de admin — um match errado concederia acesso indevido.
- **Auto-declaração de vínculo pelo próprio usuário** ("este outro login também é meu").
  É superfície de escalonamento de privilégio; fica fora.
- **Account linking do Firebase Auth** (múltiplos provedores sob um mesmo UID). O vínculo
  desta fatia é do domínio — duas contas Firebase distintas apontando para a mesma `Pessoa`.
- **Exibir o nome canônico do catálogo em toda a UI** (cabeçalho, perfil, telas de módulo).
  Só onde o sistema hoje expõe ou filtra por UID (auditoria) a identidade passa a aparecer.
- **Redesign do `UserRoleControl`** — item próprio do ROADMAP (`Medium`). A lista do admin
  passa a agrupar por pessoa, mas o controle de atribuição de papéis em si não é redesenhado
  nesta fatia.
- **Migração de dados de qualquer natureza.** Substituída pela limpeza.

## Behaviour

- **Quando** um usuário faz login pela primeira vez, **o sistema deve** criar uma `Pessoa`
  para ele e vincular aquele UID a ela, na mesma operação atômica em que cria o registro do
  login.
- **Quando** a coleção de usuários está vazia e alguém faz o primeiro login, **o sistema
  deve** conceder `gestao = "admin"` à `Pessoa` recém-criada — a garantia de bootstrap de
  BR-AUTH-008 é preservada, apenas passa a valer sobre a pessoa.
- **Quando** um usuário faz login em um UID já vinculado, **o sistema deve** reconhecê-lo
  como a `Pessoa` vinculada e conceder exatamente os papéis dela.
- **Quando** os papéis de uma pessoa são alterados, **o sistema deve** fazer a mudança valer
  imediatamente para **todos** os logins vinculados a ela — nenhuma escrita pode deixar dois
  logins da mesma pessoa com acesso diferente.
- **Quando** os papéis de uma pessoa mudam enquanto ela está com o sistema aberto, **o
  sistema deve** refletir a mudança na sessão sem exigir reload — a garantia de BR-AUTH-011
  (tela de espera que libera sozinha) é preservada.
- **Quando** um admin vincula um login a uma `Pessoa` existente, **o sistema deve** atribuir
  à pessoa a **união** dos papéis dos dois lados; onde o mesmo módulo aparece dos dois lados
  com valores diferentes, **o sistema deve** manter o valor mais permissivo.
- **Quando** um admin vincula um login a uma `Pessoa` existente, **o sistema deve** garantir
  que não sobrem duas identidades vivas para a mesma pessoa no catálogo.
- **Quando** um admin desvincula um login de uma pessoa, **o sistema deve** deixar aquele
  login sem nenhum papel — o usuário passa a ver a tela de espera (BR-AUTH-010) até que
  alguém lhe conceda acesso de novo.
- **Quando** um login é desvinculado, **o sistema deve** preservar a autoria dos registros
  que ele criou enquanto vinculado: a autoria pertence à pessoa da época e não é reescrita.
- **Quando** qualquer registro de módulo é criado, **o sistema deve** gravar como autor a
  `Pessoa` do usuário que o criou, não o UID.
- **Quando** uma mutação é auditada, **o sistema deve** registrar como ator a `Pessoa`,
  de modo que a auditoria possa ser lida e filtrada por pessoa.
- **Quando** um operador filtra a auditoria, **o sistema deve** permitir escolher a pessoa
  pelo catálogo, sem exigir que ele conheça ou digite um identificador técnico.
- **Quando** um admin abre a lista de usuários, **o sistema deve** apresentar uma linha por
  pessoa, revelando quais logins pertencem a ela, e deixar explícito que os papéis editados
  ali valem para todos eles.
- **Quando** há tentativa de remover ou rebaixar o papel `gestao = "admin"` da última
  **pessoa** que o possui, **o sistema deve** rejeitar (BR-ACL-010, HTTP 409) — dois logins
  da mesma pessoa contam como **um** admin.
- **Quando** duas `Pessoa`s são mescladas (P4), **o sistema deve** resolver também os papéis
  das duas, sem que a mesclagem faça ninguém perder acesso silenciosamente.

## Rules & Constraints

- **Papéis são um atributo da pessoa, não do login.** Não pode existir mais de uma fonte de
  verdade de papéis para a mesma pessoa; o vocabulário de `roles` permanece o de
  BR-ACL-001 (uma chave por módulo, mesmos valores).
- **Vincular e desvincular exigem `roles.gestao = "admin"`** — gate mais restrito que o do
  catálogo (BR-ACL-018) e que o do merge (BR-ACL-019, que aceita qualquer `gestao`). Razão:
  a união pode conceder `gestao` a um login que não o tinha, e BR-ACL-011/012 reserva
  qualquer mutação de `gestao` ao admin. Um delegador não vincula.
- **Ordem de permissividade para a união**, por módulo: `gestao`: `admin` > `delegador`;
  `atendimento`: `atendente` > `voluntario`; `membros`: `secretario` > `voluntario`;
  `almoco`: valor único (`voluntario`), sem ordenação.
- **Tombstone não recebe vínculo.** Uma `Pessoa` mesclada (`mergedInto` preenchido, P4) não
  pode ser alvo de vínculo de login — mesma regra que já vale para os outros write paths que
  referenciam `pessoaId`.
- **Toda mutação de vínculo, de papéis e de autoria vai com seu audit na mesma
  operação atômica** (invariante do CLAUDE.md, AD-002).
- **Nenhum registro pode existir sem pessoa autora.** Como não há formato legado após a
  limpeza, a ausência de pessoa autora é erro, não caso a tolerar.
- **A limpeza de dados é destrutiva, irreversível e abrange `test` e `prod`** — todas as
  coleções (`users`, `pessoas`, `eventos` + subcoleções, `agendamentos`, `membros`,
  `audit`). Executá-la é passo operacional deliberado, com autorização explícita da dona no
  momento, nunca efeito colateral de deploy.
- **A limpeza zera os admins.** Depois dela, o primeiro login recria o bootstrap de
  BR-AUTH-008 — quem entrar primeiro vira admin. A sequência precisa ser conduzida, não
  descoberta.
- Mensagens de erro e strings de UI em pt-BR.

## Edge Cases

| Cenário | Comportamento esperado |
|---|---|
| Login novo, ninguém vinculou nada | Ganha `Pessoa` própria com `roles = {}` → tela de espera, exatamente como hoje. A P5 não muda a experiência de quem tem um login só. |
| Admin vincula login a uma `Pessoa` que só existia como cliente (criada pelo Atendimento ou Almoço) | Permitido e esperado — é o ponto da identidade compartilhada: a voluntária também pode ser atendida. A pessoa passa a ter login e papéis sem deixar de ser a mesma do catálogo. |
| Vínculo entre dois logins com papéis conflitantes (`gestao: delegador` × `gestao: admin`) | União com o mais permissivo → `admin`. É ato deliberado de admin; por isso o gate é `admin`, não `gestao` presente. |
| Vínculo eleva um login que estava na tela de espera | Comportamento esperado: passa a ver o sistema imediatamente, sem reload (BR-AUTH-011). |
| Desvínculo do único login de uma pessoa | A pessoa fica sem login vinculado; continua existindo no catálogo (é identidade, não conta). O login sai sem acesso. |
| Desvínculo de um login que criou registros | Registros mantêm a pessoa autora da época. Nada é reescrito — autoria é histórica. |
| Último admin com dois logins vinculados | Conta como **um** admin: rebaixá-lo é rejeitado com 409. Contar UIDs deixaria o sistema sem nenhum humano admin. |
| Admin tenta se auto-desvincular / rebaixar via vínculo | Passa pelas mesmas travas de BR-ACL-010/013 aplicadas à pessoa; auto-rebaixamento de `gestao` segue permitido, exceto se for o último admin. |
| Merge de duas pessoas (P4) em que ambas têm papéis | A mesclagem resolve os papéis das duas; ninguém perde acesso sem que a operação diga isso. Qual regra — união, ou o seletor de origem campo a campo já usado pela P4 — é decisão de Fase 2. |
| Duas abas do mesmo usuário, uma delas com o vínculo já alterado | A sessão reflete o estado corrente da pessoa; papéis são resolvidos por requisição, não fixados no login. |
| Registro criado logo após a limpeza, antes de qualquer vínculo manual | Funciona: a `Pessoa` do autor existe desde o primeiro login, então há sempre pessoa autora. |
| Auditoria de uma pessoa que teve logins vinculados e desvinculados ao longo do tempo | As entradas ficam atribuídas à pessoa que era a autora no momento de cada ação; a tela mostra o nome, não o UID. |

## Open Questions

| Questão | Resposta |
|---|---|
| Qual problema concreto a P5 resolve? | Dois: (a) mesma pessoa com dois logins Google mantendo o mesmo acesso; (b) o sistema saber que pessoa é o usuário logado, atribuindo autoria à pessoa. Reconhecimento automático no primeiro login **não** entra (vínculo é manual). |
| Depois da P5, papéis pertencem à pessoa ou ao login? | **À Pessoa — fonte única.** Alterar vale imediatamente para todos os logins vinculados. |
| Quem cria o vínculo e por onde? | **Admin, no painel de gestão.** Manual, explícito e auditável; sem heurística de match. |
| Usuários sem `Pessoa` continuam existindo? | **Não.** Descartado o "vínculo só sob demanda" (correção da dona nesta sessão): **sempre teremos `pessoaId`**. Toda `Pessoa` de login nasce automaticamente no primeiro login. |
| Papéis conflitantes no momento do vínculo? | **União automática dos dois**, com o valor mais permissivo por módulo. A dona aceitou explicitamente que o vínculo é, por construção, um caminho de ganho de privilégio — por isso a operação é privativa de admin. |
| Desvínculo — o que acontece com o login que sai? | **Perde tudo** → tela de espera (BR-AUTH-010). Desvincular nunca deixa acesso órfão vivo. |
| BR-ACL-010 (último admin) passa a contar o quê? | **Pessoas distintas.** Dois logins da mesma pessoa contam como um admin. |
| Quanto do "saber quem é o usuário logado" entra nesta fatia? | **Retrofit dos módulos** (opção mais ampla, escolhida deliberadamente): a autoria dos registros passa a ser da pessoa. |
| O retrofit é resolução na leitura ou gravação de `pessoaId`? | **Gravação de `pessoaId`, formato único.** Sem suporte ao formato antigo e sem caminho duplo de leitura. |
| E os dados existentes no formato antigo? | **Limpeza total do banco, `test` e `prod`** (decisão da dona), em vez de backfill. Ver as duas travas em *Rules & Constraints* (autorização explícita no momento; o primeiro login pós-limpeza vira admin). |
| Como fica a lista de usuários do painel? | **Agrupada: uma linha por pessoa**, com os logins dentro. |
| E `actualVolunteerUid`/`plannedVolunteerUid` do Atendimento? | Não existem (a #8b está suspensa). **Empurrados para a #8b** — decisão da dona: quando a #8b for retomada, nascem apontando `Pessoa`. |
| O vínculo pode reusar o merge da P4? | A P4 já une `uids` de duas `Pessoa`s e deixa tombstone; o requisito aqui é só *"não sobrar duas identidades vivas"*. Se o vínculo se apoia no merge existente ou é caminho próprio é **decisão de Fase 2**. |
| Onde o SPA passa a ler os papéis, já que hoje lê `users/{uid}` por `onSnapshot`? | Requisito é comportamental — refletir mudança sem reload (BR-AUTH-011). **Como** (ler a `Pessoa` com nova regra de leitura, ou manter `users/{uid}` como projeção escrita pelo backend) é **decisão de Fase 2**, e é o principal risco arquitetural da mordida. |

## Analyst Checklist

- [x] Goal is tied to a specific user need
- [x] Scope boundaries are explicit — what's in and what's out
- [x] All ambiguities resolved — no open questions remain
- [x] Behaviour is declarative, not prescriptive
- [x] Edge cases are identified and handled
- [x] Non-goals prevent scope creep
