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

**BR-AUTH-008** — O primeiro usuário a concluir o Google OAuth DEVE receber `roles = { gestao: "admin" }` automaticamente, sem configuração manual. A API verifica, dentro de uma transação Firestore, se a coleção `users` está vazia antes de criar o documento. Se estiver vazia, o documento é criado com `roles.gestao = "admin"`; caso contrário, com `roles = {}`. Nenhum campo `role` é gravado.

**BR-AUTH-009** — Todos os usuários subsequentes iniciam com `roles = {}` (sem campo `role`).

---

## Tela de Espera

**BR-AUTH-010** — Usuários autenticados com `roles = {}` (mapa vazio ou ausente) DEVEM ser exibidos na tela de espera. A tela exibe: nome do usuário, data de cadastro, tempo decorrido desde o cadastro e a mensagem "peça ao líder da equipe para liberar seu acesso".

**BR-AUTH-011** — O SPA DEVE manter um listener `onSnapshot` em `users/{uid}` em paralelo ao listener de autenticação do Firebase. Quando `roles` for atualizado por um admin ou delegador, o SPA DEVE navegar automaticamente para o nav hub sem reload de página.

**BR-AUTH-012** — A tela de espera DEVE oferecer um botão de atualização manual como fallback para abas em background ou falhas de listener.

---

## Proteção de Rotas

**BR-AUTH-013** — Todas as rotas da aplicação, exceto a página de login, DEVEM exigir autenticação. Usuários não autenticados são redirecionados para login com `?redirect=<caminho original>`.

**BR-AUTH-014** — Rotas de módulo DEVEM verificar se o usuário possui o papel correspondente em `roles` antes de renderizar. Usuários sem o papel são redirecionados para o nav hub (ou para a tela de espera se `roles = {}`).

**BR-AUTH-015** — Rotas `/admin/*` DEVEM exigir `roles.gestao` presente (qualquer valor entre `"delegador"` e `"admin"`). Usuários sem `roles.gestao` são redirecionados para o nav hub.
