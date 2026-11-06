# Delta: Catálogo de Pessoas — Autorização por Pessoa (P5)

> Delta de especificação — o que muda em relação ao sistema atual.
> Brownfield: a mordida altera o modelo de autorização vigente desde
> `unificacao-controle-acesso` (2026-05-27) e a autoria de registros de todos os módulos.

## ADDED

- **Vínculo login → `Pessoa` como write path.** `Pessoa.uids []string` existe desde a P1 e
  hoje só é escrito indiretamente pelo merge (P4, união de listas). Passa a ter operação
  própria: vincular e desvincular um login, privativa de `roles.gestao = "admin"`.
- **Criação automática de `Pessoa` no primeiro login**, na mesma operação atômica que hoje
  cria `users/{uid}`.
- **Papéis na `Pessoa`.** Novo portador do mapa `roles` — mesmas chaves e valores de
  BR-ACL-001.
- **Regra de união de papéis** no vínculo, com ordem de permissividade declarada por módulo.
- **Contagem de admins por pessoa** para a proteção de último admin.
- **Agrupamento por pessoa na lista de usuários do painel admin**, com os logins vinculados
  visíveis dentro da linha.
- **Filtro de auditoria por pessoa** (seleção pelo catálogo). Fecha AU1/AUD2 do audit de UX.
- **Passo operacional de limpeza total de dados** em `test` e `prod`, com autorização
  explícita da dona no momento da execução.

## MODIFIED

- **Sujeito da autorização:** **`users/{uid}.roles` como fonte única de papéis (BR-ACL-001)**
  → **os papéis pertencem à `Pessoa`; o login apenas aponta para ela.** O vocabulário de
  papéis não muda; muda quem os carrega.
- **Alteração de papéis:** **vale para um login** → **vale para todos os logins vinculados à
  mesma pessoa**, imediatamente.
- **Bootstrap do primeiro admin (BR-AUTH-008):** **`roles = { gestao: "admin" }` gravado em
  `users/{uid}`** → **gravado na `Pessoa` criada junto com o primeiro login.** A garantia é a
  mesma.
- **Usuário sem papéis (BR-AUTH-009/010, tela de espera):** **`users/{uid}.roles = {}`** →
  **`Pessoa` com `roles = {}`.** A experiência do usuário é idêntica.
- **Propagação de mudança de papéis sem reload (BR-AUTH-011):** **`onSnapshot` em
  `users/{uid}`** → **a mesma garantia comportamental, agora sobre papéis que vivem na
  pessoa.** O mecanismo é decisão de Fase 2.
- **Proteção do último admin (BR-ACL-010):** **conta documentos `users/{uid}` com
  `roles.gestao == "admin"`** → **conta pessoas distintas com `gestao == "admin"`**; dois
  logins da mesma pessoa contam como um.
- **Autoria dos registros:** **`createdBy` guarda o UID Firebase** → **guarda a `Pessoa`
  autora**, em `Evento`, `Reserva`, `Produto` (Almoço), `Agendamento` (Atendimento),
  `Membro` (Membros) e `Pessoa` (catálogo).
- **Audit:** **`actorUid` guarda o UID do ator** → **guarda a `Pessoa` do ator**; a tela de
  auditoria passa a ser lida e filtrada por pessoa em vez de por identificador técnico.
- **Merge de duas `Pessoa`s (P4):** **une `uids`, `nicknames` e escolhe os demais campos por
  seletor de origem** → **passa a resolver também `roles`**, sem perda silenciosa de acesso.
- **Gate de escrita mais restrito que os existentes no catálogo:** BR-ACL-018 (busca/criação
  no catálogo) aceita `atendimento` ∪ `membros` ∪ `almoco`; BR-ACL-019 (merge) exige
  `gestao` presente. **Vínculo/desvínculo exige `gestao == "admin"`** — nível novo, acima
  dos dois.

## REMOVED

- **Suporte a UID cru como autor de registro.** O formato antigo deixa de ser aceito e não
  há caminho de leitura para ele — não é depreciação, é corte. Viabilizado pela limpeza
  total dos dados, que substitui backfill e migração.
- **`roles` em `users/{uid}` como fonte de verdade.** Se o documento do login permanece
  carregando papéis como projeção mantida pelo backend é decisão de Fase 2; o que some é seu
  papel de **fonte**.
- **A possibilidade de um login existir sem `Pessoa`.** Descartado o "vínculo só sob
  demanda" considerado no início da Fase 1 (correção explícita da dona): sempre haverá
  `pessoaId`.
