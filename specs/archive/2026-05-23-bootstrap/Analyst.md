# Analyst: Bootstrap do Sistema e-vinha

> Phase 1 — Problem definition. Approved before architecture begins.

## Goal / Outcome

**Scope classification:** Complex

Estabelece o esqueleto operacional do e-vinha: fluxo de autenticação Google, gerenciamento de sessão, hub de navegação por papéis, painel de administração funcional (gestão de usuários) e placeholders para os dois módulos de atividade. Uma pipeline de CI/CD via GitHub Actions mantém o deployment em Firebase sincronizado com a branch `main`. Ao final deste bootstrap, o time do JASSG consegue fazer login, o primeiro admin é criado automaticamente, membros podem ser aprovados pelo painel, e a navegação entre as seções do sistema já funciona — mesmo que os módulos de atividade ainda não tenham funcionalidade real.

## Scope

**Included:**
- Fluxo completo de login via Google OAuth (Firebase Authentication)
- Gerenciamento de sessão: renovação silenciosa de token, listener `onSnapshot` em `users/{uid}`, logout limpo
- Tela de espera para usuários sem módulos aprovados, com auto-redirecionamento ao receber papel
- Bootstrap do primeiro admin: primeiro usuário a fazer login recebe `role = "admin"` (transação Firestore atômica)
- Nav hub: exibe os cards/links de módulos e painel admin de acordo com o `role` e os `roles` do usuário autenticado
- Painel admin funcional: listagem de usuários, filtro de pendentes, atribuição/revogação de papéis de módulo (`roles.almoco`, `roles.atendimento`), promoção/rebaixamento de nível de permissão (`role`)
- Acesso de delegador ao painel admin com permissões reduzidas (escopo restrito aos módulos que o delegador possui)
- Proteção de rotas: todas as rotas requerem autenticação; rotas de módulo requerem o papel correspondente; rotas `/admin/*` requerem `role = "admin"` ou `role = "delegador"`
- Stub do módulo Almoço Fraterno: tela placeholder protegida por papel
- Stub do módulo Atendimento Fraterno: tela placeholder protegida por papel
- **API Go+Chi**: estrutura base do backend com middleware de autenticação (verificação de token Firebase ID), roteamento por módulo e tratamento de erros padronizado
- **Log de auditoria**: toda ação de escrita do painel admin (atribuição/revogação de papel de módulo, promoção/rebaixamento de nível de permissão) deve ser registrada com timestamp, uid do actor, uid do alvo e descrição da mudança
- **Firestore Security Rules**: regras base que garantem que nenhum cliente leia ou escreva fora do que a API autoriza (defesa em profundidade; a lógica de negócio permanece na API Go)
- Pipeline CI/CD: workflow GitHub Actions com dois ambientes:
  - PR aberta → deploy de preview do SvelteKit SPA no projeto Firebase `dev` (`evinha-dev`) via Hosting Preview Channels; o preview é plenamente funcional e aponta para a API de dev; canal removido ao fechar PR
  - Merge em `main` → deploy da API Go no Cloud Run e do frontend no Firebase Hosting de **ambos** os projetos: `dev` (`evinha-dev`) e `prod` (`evinha-6fc89`) de forma independente e em paralelo
  - A API de dev é sempre o estado mais recente de `main`; previews de PR consomem essa API estável

**Excluded (non-goals):**
- Qualquer tela funcional do Almoço Fraterno (reservas, caixa, cozinha)
- Qualquer tela funcional do Atendimento Fraterno (agendamentos, check-in, passes, serviços mensais)
- Autenticação por senha (excluída permanentemente do sistema)
- PWA / suporte offline
- Notificações por e-mail ou SMS

## Behaviour

### Autenticação

- Quando um usuário não autenticado acessa qualquer rota protegida, o sistema deve redirecionar para `/login` preservando o caminho original no parâmetro `?redirect=`.
- Quando o usuário clica em "Entrar com Google", o sistema deve iniciar o fluxo de popup Google OAuth via Firebase.
- Quando o OAuth completa com sucesso e este é o primeiro usuário (verificado via transação Firestore na coleção `users`), o sistema deve criar `users/{uid}` com `role = "admin"`, `roles = {}`, `displayName`, `email`, `photoURL`, `createdAt` e `lastLoginAt`.
- Quando o OAuth completa com sucesso e este não é o primeiro usuário, o sistema deve criar `users/{uid}` com `role = "trabalhador"`, `roles = {}` e os campos de perfil acima. Se o documento já existir (usuário retornando), apenas `lastLoginAt` deve ser atualizado.
- Quando o usuário faz login e tem `roles = {}` e `role = "trabalhador"`, o sistema deve exibir a tela de espera.
- Quando o usuário faz login e tem pelo menos um módulo em `roles` ou `role != "trabalhador"`, o sistema deve navegar para o nav hub (ou para o caminho em `?redirect=` se presente).

### Sessão

- Quando um token Firebase ID está a menos de 5 minutos de expirar, o sistema deve renová-lo silenciosamente via `user.getIdToken(true)` antes de enviar qualquer requisição à API.
- Quando a API retorna HTTP 401, o sistema deve redirecionar o usuário para a página de login.
- O SPA deve manter um listener `onSnapshot` em `users/{uid}` durante toda a sessão autenticada.
- Quando os campos `roles` ou `role` do usuário autenticado mudam (detectado via listener), o sistema deve reavaliar o acesso à rota atual e navegar conforme necessário, sem reload de página.

### Logout

- Quando o usuário aciona o logout, o sistema deve: chamar `signOut()` do Firebase, cancelar todos os listeners Firestore ativos, limpar o estado local da sessão e redirecionar para `/login`.

### Tela de espera

- Quando um usuário está na tela de espera, o sistema deve exibir: nome de exibição do usuário, data de cadastro, tempo decorrido desde o cadastro e a mensagem "Peça ao líder da equipe para liberar seu acesso".
- Quando os campos `roles` ou `role` do usuário mudam enquanto ele está na tela de espera (via listener ativo), o sistema deve navegar automaticamente para o nav hub sem ação manual.
- A tela de espera deve oferecer um botão de atualização manual como fallback (abas em background ou falha de listener).

### Nav hub

- Quando um usuário autenticado com pelo menos um módulo em `roles` ou `role != "trabalhador"` visita o nav hub, o sistema deve exibir um card ou link para cada módulo que o usuário pode acessar, mais o link para o painel admin se `role = "admin"` ou `role = "delegador"`.
- Quando o usuário tem `roles.almoco`, o sistema deve exibir o card "Almoço Fraterno".
- Quando o usuário tem `roles.atendimento`, o sistema deve exibir o card "Atendimento Fraterno".
- O nav hub deve ser responsivo e usável em dispositivos móveis.

### Painel admin

- Quando um admin navega para `/admin`, o sistema deve exibir a lista completa de usuários registrados.
- Quando um admin filtra por "Aguardando aprovação", o sistema deve exibir apenas usuários com `roles = {}` e `role = "trabalhador"`.
- Quando um admin atribui `roles.almoco = "membro"` ou `roles.atendimento = "membro" | "atendente"` a um usuário, o sistema deve atualizar o documento Firestore do usuário.
- Quando um admin remove todos os papéis de `roles` de um usuário (com `role = "trabalhador"`), o sistema deve efetivamente desativar esse usuário (ele cairá na tela de espera na próxima navegação).
- Quando um admin promove um usuário alterando seu `role` para `"admin"`, o sistema deve atualizar o documento Firestore.
- Quando um admin tenta rebaixar a si mesmo e ele é o único usuário com `role = "admin"`, a API deve rejeitar a operação com HTTP 409.
- Quando um admin altera o `role` de um usuário para `"delegador"` ou o rebaixa para `"trabalhador"`, o sistema deve atualizar o documento Firestore.
- Quando um delegador (`role = "delegador"`) acessa o painel admin, o sistema deve exibir a lista de usuários mas restringir as operações de escrita aos módulos que o delegador possui em `roles`.
- Quando um delegador tenta atribuir um papel em um módulo que não possui, a API deve rejeitar com HTTP 403.
- Admins e delegadores podem atribuir papéis a si mesmos dentro dos limites de suas permissões.

### Stubs de módulos

- Quando um usuário com `roles.almoco` navega para `/almoco`, o sistema deve renderizar o stub do módulo Almoço Fraterno.
- Quando um usuário com `roles.atendimento` navega para `/atendimento`, o sistema deve renderizar o stub do módulo Atendimento Fraterno.
- Quando um usuário sem o papel necessário navega para uma rota de módulo, o sistema deve redirecionar para o nav hub.
- Cada tela stub deve identificar o nome do módulo e indicar que a funcionalidade está em desenvolvimento. O nível mínimo é: nome do módulo como título + mensagem "em desenvolvimento" + link de volta ao nav hub.

### Log de auditoria

- Quando um admin ou delegador realiza qualquer operação de escrita no painel (atribuir papel de módulo, revogar papel de módulo, promover a admin, rebaixar admin, promover a delegador, rebaixar delegador), o sistema deve registrar um documento de auditoria contendo: timestamp, `uid` do actor, `uid` do alvo, descrição legível da mudança (ex.: `"roles.almoco: null → membro"`).
- Registros de auditoria são imutáveis — não podem ser editados ou excluídos pelo painel.
- Quando um admin acessa o painel, o sistema deve permitir consultar o log de auditoria filtrado por usuário alvo ou por actor.

### Firestore Security Rules

- Quando um cliente tenta ler `users/{uid}` de outro usuário sem ser o próprio `uid`, as Security Rules devem negar o acesso.
- Quando um cliente tenta escrever diretamente em qualquer documento (bypassing a API Go), as Security Rules devem negar o acesso — toda escrita passa pelo backend com Firebase Admin SDK.
- Quando um cliente lê seu próprio `users/{uid}`, as Security Rules devem permitir (necessário para o listener `onSnapshot` do SPA).
- As Security Rules do Firestore devem ser versionadas no repositório e deployadas pelo CI/CD junto com o frontend.

### CI/CD

- Quando código é mergeado em `main`, o sistema deve fazer deploy da API Go no Cloud Run e do frontend no Firebase Hosting de ambos os projetos `dev` (`evinha-dev`) e `prod` (`evinha-6fc89`) de forma independente.
- Quando uma pull request é aberta ou atualizada, o sistema deve fazer deploy de preview do SvelteKit SPA no projeto Firebase `dev` (`evinha-dev`) via Hosting Preview Channels; o frontend do preview deve ser construído apontando para a URL estável da API de dev; o sistema deve postar o URL do preview como comentário na PR.
- O preview de PR deve ser plenamente funcional: autenticação, painel admin e navegação devem funcionar apontando para a API de dev e o Firestore do projeto `evinha-dev`.
- A API de dev deve aceitar requisições CORS de qualquer origin no domínio `*.evinha-dev.web.app` (cobre previews de PR) e de `devinha.jassg.ca` (domínio customizado do projeto dev).
- A API de prod deve aceitar requisições CORS apenas de `evinha.jassg.ca` (domínio customizado do projeto prod).
- Credenciais dos projetos `dev` e `prod` (service accounts Firebase + GCP para Cloud Run) devem ser armazenadas como GitHub Secrets.
- Se qualquer etapa de build ou validação falhar, nenhum deploy deve ocorrer.
- Quando uma PR é fechada (mergeada ou descartada), o canal de preview associado deve ser removido automaticamente.

## Rules & Constraints

- Login exclusivamente via Google OAuth; autenticação por senha não é suportada.
- Todas as rotas da API devem verificar o token Firebase ID; requisições sem token válido são rejeitadas com HTTP 401.
- O bootstrap do primeiro admin deve ser atômico — transação Firestore que verifica se `users` está vazia antes de escrever `role = "admin"`.
- O último admin não pode se auto-rebaixar; a API rejeita com HTTP 409.
- Delegadores não podem atribuir papéis além do próprio escopo de `roles`; a API rejeita com HTTP 403.
- Todas as rotas exceto `/login` exigem autenticação.
- Rotas de módulo (`/almoco/*`, `/atendimento/*`) exigem o papel correspondente em `roles`.
- Rotas de admin (`/admin/*`) exigem `role = "admin"` ou `role = "delegador"`.
- O listener Firestore em `users/{uid}` deve ser cancelado no logout para evitar memory leaks e leituras não autorizadas.
- Credenciais do Firebase nunca devem ser commitadas no repositório.
- Registros de auditoria são somente-leitura para qualquer papel; somente a API Go (Admin SDK) pode escrever na coleção de auditoria.
- Firestore Security Rules devem negar toda escrita direta de cliente; toda escrita passa pelo backend.
- Firestore Security Rules são parte do repositório e deployadas pelo CI/CD.
- Localização: interface em português, datas ISO-8601, formato 24h, CAD.

## Edge Cases

| Cenário | Comportamento esperado |
|---------|------------------------|
| Dois logins simultâneos de primeiros usuários (race condition) | Transação Firestore garante que exatamente um recebe `role = "admin"`; o outro recebe `role = "trabalhador"` e cai na tela de espera |
| Usuário retornante (documento já existe no Firestore) faz login | Apenas `lastLoginAt` é atualizado; `role` e `roles` existentes são preservados |
| Admin remove todos os seus próprios papéis de `roles` mas mantém `role = "admin"` | `role = "admin"` é preservado; usuário vê apenas o link do painel admin no nav hub |
| Admin se rebaixa quando há outros admins ativos | Permitido; `role` do documento alterado; usuário redirecionado para nav hub (ou tela de espera se `roles = {}` e rebaixado para `"trabalhador"`) |
| Usuário navega diretamente para URL de módulo sem o papel necessário | Redirecionado para nav hub |
| Usuário navega para `/admin` sem `role = "admin"` ou `role = "delegador"` | Redirecionado para nav hub |
| Aba em background — listener pode ter caído | Botão de atualização manual na tela de espera; `onSnapshot` reconecta automaticamente ao restaurar rede |
| Push em `main` sem PR anterior | Workflow de produção dispara (valida build); sem preview channel a remover |
| Admin consulta log de auditoria de usuário sem histórico | Sistema exibe lista vazia, sem erro |
| PR aberta sem mudanças no frontend | Preview channel ainda é criado (comportamento padrão do Firebase Hosting GHA action) |
| Build falha no CI | Deploy não ocorre; PR/commit fica marcado como falho no GitHub |
| PR fechada/mergeada | Preview channel do Firebase Hosting é removido automaticamente pelo workflow |

## Open Questions

Todas as questões resolvidas antes da aprovação da Fase 1.

| # | Questão | Resposta |
|---|---------|----------|
| OQ-1 | Onde a API Go é deployada? | **Cloud Run** (projeto GCP vinculado ao Firebase `prod`) |
| OQ-2 | Um ou dois projetos Firebase? | **Dois projetos:** `dev` (ID: `evinha-dev`) e `prod` (ID: `evinha-6fc89`). O ID original `e-vinha-test` foi descartado — o projeto estava sendo alvo de scanbots. Ambos os projetos foram criados e activados durante o bootstrap. |
| OQ-3 | PRs disparam Firebase Hosting Preview Channels? | **Sim** — preview no projeto `test` a cada PR; canal removido ao fechar PR |
| OQ-4 | Nível de detalhe dos stubs? | **Mínimo** — nome do módulo + "em desenvolvimento" + link de volta ao nav hub |

## Analyst Checklist

- [x] Goal is tied to a specific user need
- [x] Scope boundaries are explicit — what's in and what's out
- [x] All ambiguities resolved — no open questions remain
- [x] Behaviour is declarative, not prescriptive
- [x] Edge cases are identified and handled
- [x] Non-goals prevent scope creep
