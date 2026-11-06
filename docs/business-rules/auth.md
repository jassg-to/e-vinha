# Autenticação e Sessão

Prefixo: `BR-AUTH`

---

## Login

**BR-AUTH-001** — O sistema DEVE permitir login exclusivamente via Google OAuth usando o Firebase Authentication. Nenhum login baseado em senha DEVE ser suportado.

**BR-AUTH-002** — Ao concluir o fluxo Google OAuth, o SPA obtém um token Firebase ID e redireciona o usuário para a rota de destino original (ou nav hub se não houver destino salvo).

**BR-AUTH-003** — Qualquer rota protegida solicitada por um usuário não autenticado DEVE preservar o destino no parâmetro de query `redirect` e redirecionar para a página de login.

---

## Sessão e Tokens

**BR-AUTH-004** — A API Go DEVE verificar o token Firebase ID em cada requisição autenticada via cabeçalho `Authorization: Bearer <token>`.

**BR-AUTH-005** — O SPA DEVE renovar silenciosamente o token Firebase ID se ele vencer em menos de 5 minutos, usando `user.getIdToken(true)`, antes de enviar qualquer requisição à API.

**BR-AUTH-006** — Requisições com token ausente, malformado ou expirado DEVEM ser rejeitadas pela API com HTTP 401. O SPA DEVE redirecionar o usuário para a página de login ao receber 401.

---

## Logout

**BR-AUTH-007** — O logout DEVE chamar `signOut()` do Firebase, cancelar todos os listeners Firestore ativos, limpar o estado local da sessão e redirecionar o usuário para a página de login.

---

## Bootstrap do Primeiro Administrador

**BR-AUTH-008** — _(reancorada por catalogo-pessoas-autorizacao, P5)_ O primeiro login a concluir o Google OAuth DEVE receber `roles = { gestao: "admin" }` automaticamente, sem configuração manual. A API verifica, dentro de uma transação Firestore, se a coleção `users` está vazia antes de criar o documento. Se estiver vazia, a mesma transação cria a `Pessoa` correspondente com `roles.gestao = "admin"` e o documento `users/{uid}` apontando para ela via `pessoaId`; caso contrário, a `Pessoa` nasce com `roles = {}`. `roles` nunca é gravado em `users/{uid}` — o campo não existe mais ali (ver `BR-ACL-001`). Nenhum campo `role` é gravado.

**BR-AUTH-009** — Todos os logins subsequentes (sem vínculo manual prévio a uma `Pessoa` existente) geram uma `Pessoa` nova com `roles = {}` no primeiro acesso daquele login.

---

## Tela de Espera

**BR-AUTH-010** — Logins cuja `Pessoa` vinculada tem `roles = {}` (mapa vazio ou ausente) DEVEM ser exibidos na tela de espera. A tela exibe: nome da pessoa, data de cadastro, tempo decorrido desde o cadastro e a mensagem "peça ao líder da equipe para liberar seu acesso". _(nota — catalogo-pessoas-reconciliacao, P6)_ Esta tela é irmã da tela terminal de `BR-AUTH-011`, e as duas não podem se confundir: `roles = {}` é "resolvemos sua identidade e você ainda não tem papéis" (`sem-pessoa`); a tela terminal é "não conseguimos nem verificar" (`irrecuperavel`). Mandar a segunda situação para a tela de espera afirmaria "você não tem acesso", que é falso — o SPA simplesmente não sabe.

**BR-AUTH-011** — _(reescrita por catalogo-pessoas-reconciliacao, P6 — substitui o contrato de retentativa sem teto reancorado na P5)_ O SPA mantém um listener encadeado: `onSnapshot` em `users/{uid}` (perfil + `pessoaId`) alimentando um segundo `onSnapshot` em `pessoas/{pessoaId}` (papéis), em paralelo ao listener de autenticação do Firebase (`lib/stores/userDoc.ts` → `pessoaDoc.ts` → `sessao.ts`). Quando `roles` for atualizado por um admin ou delegador — ou quando um vínculo/desvínculo/mesclagem reapontar `pessoaId` — o SPA navega automaticamente para o nav hub sem reload de página.

O listener de `pessoas/{pessoaId}` **não desloga** em erro de permissão (diferente do listener de `users/{uid}`, que desloga por `BR-AUTH-006`/`007`) — mas, diferente do contrato antigo, a retentativa não é mais indefinida. É uma escada com espaçamento e teto:

| Falha consecutiva | Espera | Ação |
|---|---|---|
| 1ª | 500 ms | Relê `users/{uid}` (`refreshUserDoc()`) — cobre o hiccup transitório de propagação de uma escrita legítima |
| 2ª | 1500 ms | Aciona a re-resolução sob demanda (`BR-AUTH-016`), depois relê `users/{uid}` de novo — o ponteiro pode estar obsoleto (mesclagem, por exemplo) |
| 3ª | — | Para. O SPA entra no estado terminal `irrecuperavel`: tela honesta em pt-BR ("não conseguimos carregar seu perfil") com botão **Sair**, sem redirecionar para a tela de espera |

O contador zera a cada snapshot bem-sucedido e a cada troca real de `pessoaId` (uma identidade nova não é continuação da falha anterior). Sem teto, a corrida entre uma mesclagem e a propagação do listener vira um ciclo de tentativa indefinido contra um ponteiro que nunca vai se corrigir sozinho — o defeito que motivou esta reescrita.

**BR-AUTH-012** — _(reescrita por catalogo-pessoas-reconciliacao, P6)_ A tela de espera DEVE oferecer um botão de atualização manual como fallback para abas em background, falhas de listener ou ponteiro obsoleto. O botão primeiro aciona a re-resolução sob demanda (`BR-AUTH-016`), e só então re-resolve a cadeia de leitura (`refreshUserDoc()` seguido de `refreshPessoaDoc()`) — sem o primeiro passo, o botão relê indefinidamente o mesmo ponteiro obsoleto, e é o único caminho de recuperação que uma pessoa presa tem na mão. A re-resolução falhando (ex.: 409, login sem identidade resolvível) **não aborta** os dois passos de leitura seguintes — o caso comum é nada estar obsoleto, e a pessoa aperta o botão só para ver se ganhou papéis; a falha vira aviso em pt-BR, nunca silêncio.

---

## Re-resolução sob Demanda

**BR-AUTH-016** — _(nova — catalogo-pessoas-reconciliacao, P6)_ `POST /api/v1/auth/reresolve` cura o ponteiro obsoleto de um login (`users/{uid}.pessoaId` apontando para um registro absorvido por mesclagem) **sem registrar isso como um novo login** — `lastLoginAt` não é tocado, diferente de `POST /api/v1/auth/sync`. Segue a cadeia de mesclagem (`mergedInto`) até o registro vivo, corrige o ponteiro e garante que o `uid` conste entre os vínculos (`uids`) da Pessoa canônica — os dois consertos na mesma transação, com auditoria (`AD-002`). Não cria `Pessoa`: criar é exclusivo do caminho de login (`BR-AUTH-009`); um endpoint fora de `RequirePrincipal` que cria `Pessoa` seria superfície nova não coberta por este documento. Respostas: `200` com a sessão resolvida (papéis da Pessoa canônica); `409` quando a identidade não resolve (login sem `Pessoa` associável — mensagem em pt-BR orientando novo login); `404` quando `users/{uid}` não existe. Gate: token Firebase válido, **fora** de `RequirePrincipal` — o chamador é exatamente quem não tem `Principal` resolvível. Detalhe em `specs/archive/2026-08-06-catalogo-pessoas-reconciliacao/`.

---

## Proteção de Rotas

**BR-AUTH-013** — Todas as rotas da aplicação, exceto a página de login, DEVEM exigir autenticação. Usuários não autenticados são redirecionados para login com `?redirect=<caminho original>`.

**BR-AUTH-014** — Rotas de módulo DEVEM verificar se o usuário possui o papel correspondente em `roles` antes de renderizar. Usuários sem o papel são redirecionados para o nav hub (ou para a tela de espera se `roles = {}`).

**BR-AUTH-015** — Rotas `/admin/*` DEVEM exigir `roles.gestao` presente (qualquer valor entre `"delegador"` e `"admin"`). Usuários sem `roles.gestao` são redirecionados para o nav hub.
