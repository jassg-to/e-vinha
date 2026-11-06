# Architect: Catálogo de Pessoas — Autorização por Pessoa (P5)

> Fase 2 — decisões de design. Aprovadas antes de a implementação começar.
> O checklist de implementação está em `tasks.md`.

## Approach

A mordida troca o **sujeito da autorização**: sai `users/{uid}.roles`, entra `pessoas/{id}.roles`.
Tudo o mais decorre disso.

**D1 — `Pessoa` carrega `roles`; `users/{uid}` vira ponteiro.**
`users/{uid}` mantém o perfil do login (`displayName`, `email`, `photoURL`, `createdAt`,
`lastLoginAt`) e ganha `pessoaId`. Perde `roles`. Uma pessoa, um mapa de papéis, N logins
apontando para ela — a garantia do Analyst ("nenhuma escrita pode deixar dois logins com
acesso diferente") passa a ser **estrutural**, não mantida por disciplina de escrita.

> **R1-B1 — consequência não-óbvia:** três regras de `firestore.rules` (eventos, reservas,
> produtos — AD-030/AD-031) autorizam leitura com
> `get(users/$(request.auth.uid)).data.roles.almoco != null`. Sem `roles` em `users/{uid}`
> o predicado vira `null != null` = **false** e todo `onSnapshot` do Caixa/Cozinha morre com
> `permission-denied`. As três regras têm de saltar `users → pessoas` na mesma fatia
> (Step 25 abaixo). Ver §`firestore.rules`.

> **R1-B7 — `roles` NÃO é serializado na busca do catálogo.** `Pessoa` é o corpo de resposta
> de `GET /pessoas?nome=|telefone=`, aberto a qualquer `atendimento`/`membros`/`almoco`
> (BR-ACL-018). Expor `roles` ali entregaria a qualquer voluntário o mapa de quem é admin.
> O campo leva `json:"-"` em `pessoas.Pessoa`; quem precisa dos papéis (painel admin) lê
> `PessoaUsuario`, que os expõe sob gate de `gestao`.

**D2 — Ponto único de resolução: `pessoas.Principal` + `InjectPrincipal`.**
Hoje **seis** pacotes duplicam a mesma resolução de papéis lendo `users/{uid}.roles`:
`almoco`, `atendimento`, `membros`, `pessoas` e `pessoasmerge` com
`CallerRoles`/`InjectCallerRoles`, e `admin` com `getUserDoc`/`InjectCallerInfo` (nome
diferente, mesma função — R1-W4). Com a indireção a mais (uid → `users/{uid}.pessoaId` →
`pessoas/{id}.roles`), manter seis cópias é convite a divergência. Todas somem — o método
`Service.CallerRoles` de **cada** um dos cinco pacotes e o `Service.getUserDoc` do `admin`
inclusive, junto dos testes que os exercitam (`almoco/handler_test.go:341`
`TestCallerRoles_NonexistentUser_ReturnsError` e irmãos) —, substituídas por **um**
middleware montado uma vez em `/api/v1`, que injeta:

```go
type Principal struct {
    UID      string            // login autenticado (do middleware de auth)
    PessoaID string            // identidade canônica
    Nome     string            // snapshot do nome, para audit
    Roles    map[string]string // papéis DA PESSOA
}
```

O `Principal` substitui o par `(actorUID string, callerRoles map[string]string)` em **toda**
assinatura de service — dois parâmetros viram um, e `actorUID` deixa de ser o que se grava
como autor.

**Por que o resolvedor mora no pacote `pessoas`:** ele precisa ler `pessoas/{id}`, e todo
módulo que valida `pessoaId` já importa `pessoas` numa via só, sem ciclo (precedente
declarado em `pessoas/types.go`). Um pacote `authz` separado inverteria a dependência —
`pessoas` também consome o `Principal`, então `authz → pessoas → authz` seria ciclo.

**D3 — `admin` sobe para o topo da hierarquia de pacotes.**
Papéis agora vivem em `pessoas`, e o vínculo precisa absorver uma `Pessoa` na outra —
trabalho que o `pessoasmerge` da P4 já faz inteiro (tombstone, repointing dos write paths,
reconciliação). Então `admin` passa a importar `pessoas` e `pessoasmerge`. A hierarquia
continua acíclica, com `admin` onde `pessoasmerge` estava:

```
pessoas  ←  almoco, atendimento, membros  ←  pessoasmerge  ←  admin
```

**D4 — Vincular é mesclar.** `POST /users/{uid}/vinculo` resolve a `Pessoa` atual do login e
chama o merge da P4 com `target` = pessoa de destino e `duplicate` = pessoa do login. Sai de
graça: tombstone, repointing de reservas/agendamentos/membros, reconciliação em 3 rodadas,
audit. O que a P5 acrescenta ao merge é **união de `roles`** (D5) e **repointing de
`users/{uid}.pessoaId`** — um 5º write path que não existia porque `users` não tinha
`pessoaId`. Esse repointing é obrigatório para o merge em geral, não só para o vínculo:
mesclar duas pessoas que ambas têm login precisa reapontar os dois logins.

**Como o vínculo chama o merge (R1-B4).** `pessoasmerge.Merge` exige um
`MergePessoasPayload` com seletores de origem, e o corpo do vínculo é só `{pessoaId}`. O
`VincularLogin` monta o payload com **`OrigemTarget` para os quatro seletores**
(`Name`, `Phone`, `Endereco`, `AutorizaImagem`): a pessoa do catálogo é a identidade
canônica e a pessoa do login foi criada automaticamente a partir do `displayName` do Google
— manter o lado do login seria trocar o cadastro curado pelo nome cru do provedor.

Duas consequências de delegar, ambas aceitas explicitamente:

- **`podeConcluir` continua valendo.** Se os dois lados têm registro de `Membro`, o merge
  exige `roles.membros == "secretario"` (BR-MBR-008/BR-ACL-019) e o vínculo herda esse 403.
  Um admin sem `membros: secretario` **não** vincula um login a uma pessoa que já é membro
  quando o próprio login também já é. Não é bug: é a mesma regra de consolidação de dados de
  filiação, chegando por outra porta. A mensagem de erro do merge é reaproveitada como está.
- **Transações não aninham.** `VincularLogin` roda os pré-checks (gate `admin`, tombstone,
  login já pertencente, último admin) **fora** de transação, e então chama `Merge`, que abre
  a sua. O audit da mudança de identidade é o do próprio merge — AD-002 é satisfeito lá
  dentro. `VincularLogin` **não** abre transação própria e **não** grava audit separado.

**D5 — União com o mais permissivo, uma regra só.** `pessoas.UnionRoles` é função pura com
rank por módulo (`gestao`: `admin` 2 > `delegador` 1; `atendimento`: `atendente` 2 >
`voluntario` 1; `membros`: `secretario` 2 > `voluntario` 1; `almoco`: valor único). Serve o
vínculo **e** a mesclagem — o Delta exige que o merge resolva papéis, e ter duas regras
diferentes para a mesma operação subjacente seria armadilha.

> **R1-B3 — o reader local do `pessoasmerge` tem de aprender `roles`.**
> `pessoasmerge/service.go:77` mantém uma **cópia local** de `snapToPessoa` (o de `pessoas`
> não é exportado), e o merge grava com `tx.Set(ref, pessoas.PessoaData(...))` — `Set`, não
> `Update`, sobrescreve o documento inteiro. Com `roles` novo em `Pessoa`/`PessoaData` e o
> reader local ignorando o campo, **toda mesclagem zeraria os papéis dos dois lados**. O
> reader local passa a ler `roles`; a união do D5 entra depois disso.
>
> **Tombstone nasce com `roles: {}` e `uids: []` (R1-W3 + R2-W10).** O lado absorvido é
> gravado com `tx.Set(PessoaData(duplicate))`; `duplicate.Roles` e `duplicate.UIDs` são
> explicitamente zerados antes. O D7 já filtra tombstones da contagem de admin, mas deixar
> `gestao: "admin"` num tombstone é munição para a próxima query que esquecer o filtro — e
> deixar os `uids` (hoje `service.go:369` só une em `target`, nunca limpa `duplicate`)
> faria o mesmo uid viver em dois documentos `pessoas`, dando ao usuário leitura do
> tombstone pela regra nova `request.auth.uid in resource.data.uids`.

**D6 — Desvincular cria `Pessoa` nova.** Como sempre haverá `pessoaId`, o login que sai não
pode ficar órfão: a mesma transação remove o uid de `pessoas/{antiga}.uids`, cria
`pessoas/{nova}` com `roles: {}` (nome vindo do `displayName` do login), aponta
`users/{uid}.pessoaId` para ela e grava o audit. O usuário cai na tela de espera por
BR-AUTH-010, sem caminho novo. Registros criados antes seguem apontando a pessoa antiga —
autoria é histórica (Analyst).

**D7 — Proteção do último admin conta pessoas *com login*.** Query
`pessoas.Where("roles.gestao","==","admin")` dentro da tx, tombstones filtrados em memória
(evita índice composto — precedente da P4), e **`len(uids) > 0`** no filtro. Sem a segunda
condição, desvincular o último login do último admin deixaria uma pessoa-admin sem ninguém
capaz de logar como ela: o sistema ficaria adminless com a proteção "satisfeita". Vale nos
três caminhos: `PatchRoles`, `DesvincularLogin` e o merge.

**D8 — Audit guarda `actorPessoaId` **e** `actorNome`.** O nome é snapshot no momento da
ação, como já se faz com `name`/`phone` nos módulos. Duas consequências boas: a tela de
auditoria mostra gente em vez de identificador técnico **sem** N leituras de `pessoas` no
render (fecha AU1/AUD2), e o registro histórico não muda de sentido se a pessoa for renomeada
ou mesclada depois. Como o banco vai ser limpo, os campos são renomeados de vez:
`actorUid` → `actorPessoaId`, `targetUid` → `targetId` (que sempre foi id genérico de
entidade, nunca um uid — a P5 só para de mentir no nome).

**D9 — Frontend: listener encadeado, sem espelho.**
`users/{uid}` (perfil + `pessoaId`) → `pessoas/{pessoaId}` (papéis). Duas alternativas foram
descartadas:
- **Espelhar `roles` de volta em `users/{uid}`** — frontend e rules ficariam intocados, mas
  reintroduz exatamente a duplicação que o D1 elimina; qualquer write path que esquecesse o
  fan-out produziria dois logins com acesso diferente.
- **Custom claims do Firebase Auth** — mataria a leitura extra por requisição, mas claims só
  propagam no refresh do token (até 1h). BR-AUTH-011 exige que a liberação de acesso apareça
  **sem reload**; a tela de espera voltaria a depender de re-login.

O custo aceito é **uma leitura Firestore a mais por requisição** no backend (users → pessoas)
e **um listener a mais** no SPA.

**D11 — `/auth/sync` é isento do gate de `Principal` (R1-B2).**
`POST /auth/sync` é montado por `adminHandler.Router()` na raiz de `/api/v1`
(`main.go:64` + `admin/handler.go:31`) e hoje já fica **fora** do `Group` que aplica
`InjectCallerInfo` — de propósito: no primeiro login não existe `users/{uid}`. Com a P5 o
buraco fica maior: não existe nem `users/{uid}` nem `pessoas/{id}`, então
`ResolvePrincipal` devolve `Principal` vazio. Se o middleware único respondesse 403 em
`Principal` vazio **antes** de `/auth/sync`, a rota que cria a Pessoa nunca rodaria e
ninguém mais entraria no sistema.

Divisão: `InjectPrincipal` é montado em `/api/v1` e apenas **injeta** (nunca barra) — a
mesma tolerância dos middlewares de hoje. O 403 de `Principal` vazio vive em um
`RequirePrincipal` separado. `SyncUser` usa o `uid` do auth middleware direto
(`mw.UIDFromContext`), como já faz.

**Onde `RequirePrincipal` é montado (R2-B1).** *Não* em `main.go`: `main.go:64` faz
`r.Mount("/", adminHandler.Router())` e `/auth/sync` está **dentro** desse router
(`admin/handler.go:31`) — de `main.go` a rota é invisível e não há como excluí-la. Cada
`Router()` de pacote aplica `RequirePrincipal` no seu próprio `Group`, exatamente onde hoje
aplica `InjectCallerRoles`; o `admin.Router()` o aplica no `Group` que já existe
(`handler.go:32-37`), deixando `r.Post("/auth/sync", …)` fora, como já está. Só
`InjectPrincipal` sobe para `/api/v1`.

**D13 — Ordem de deploy (R2-W9).** `.github/workflows/deploy.yaml` publica
`firestore:rules,firestore:indexes` (linha 101) **antes** do Cloud Run (108) e do Hosting
(144). Nesta fatia essa ordem é hostil: as rules reescritas leem `users/{uid}.pessoaId`,
que nenhum documento tem até o backend novo rodar e a limpeza acontecer → janela de
`permission-denied` no Caixa/Cozinha; e o SPA antigo (ainda sem o listener encadeado) roda
contra o backend novo por alguns minutos → todo mundo cai em `/espera`. Somam-se os
compostos renomeados, que levam minutos para construir (`/audit` responde
`FAILED_PRECONDITION` até lá).

Decisão: **a janela é aceita e conduzida**, não eliminada — o deploy da P5 é uma parada
anunciada, não um deploy silencioso. O runbook (Step 26) trata o deploy inteiro como um
único evento com aviso prévio à dona, e a limpeza roda imediatamente depois. Mudar a ordem
do workflow por causa de uma fatia seria otimizar o CI permanente para um evento único.

**D12 — `requireCatalogo` passa a aceitar `gestao` (R1-B5).**
O `VinculoLoginDialog` acha a pessoa de destino pelo `PessoaPicker`, que chama
`GET /pessoas?nome=` — gate `requireCatalogo`, hoje `atendimento` ∪ `membros` ∪ `almoco`
(BR-ACL-018). Um admin de `gestao` puro **não passa**, e o dialog não busca ninguém. O
mesmo buraco já existe hoje na tela de mesclagem (`admin/pessoas/+page.svelte` usa o mesmo
picker sob gate de `gestao`) — a P5 conserta os dois de uma vez adicionando `gestao`
presente ao gate. BR-ACL-018 é atualizada junto (Step 26b).

**D10 — Corte de formato, não migração.** Nenhum caminho de leitura aceita UID cru em
`createdBy`/`actorPessoaId`. Viabilizado pela limpeza total de `test` e `prod` (decisão da
dona, Analyst). O runbook fica em `.claude/procedures/`, com a sequência conduzida:
deploy → limpeza → primeiro login (que vira admin por BR-AUTH-008).

## API Contract

| Method | Route | Request body | Response | Auth |
|---|---|---|---|---|
| POST | `/api/v1/auth/sync` | `{displayName, email, photoURL}` | `SessaoDoc` `{uid, pessoaId, nome, roles, createdAt, lastLoginAt}` | token válido |
| GET | `/api/v1/users` | — | `PessoaUsuario[]` — uma entrada por pessoa, com `logins[]` dentro | `roles.gestao` presente |
| PATCH | `/api/v1/pessoas/{pessoaId}/roles` | `RolesPayload` (`json.RawMessage` por módulo — §7 backend-go) | `PessoaUsuario` | `gestao` presente; `admin` para mexer em `gestao` |
| POST | `/api/v1/users/{uid}/vinculo` | `{pessoaId}` | `PessoaUsuario` (pessoa resultante) | `gestao == "admin"` |
| DELETE | `/api/v1/users/{uid}/vinculo` | — | `PessoaUsuario` (pessoa nova do login) | `gestao == "admin"` |
| GET | `/api/v1/audit` | `?actorPessoaId=&targetId=` | `AuditEntry[]` com `actorNome` | `gestao == "admin"` |

**Rotas removidas:** `PATCH /api/v1/users/{uid}/roles` (papéis não são do login).

**Montagem (chi):** `PATCH /pessoas/{pessoaId}/roles` é servido por um `http.Handler` que o
`admin` expõe e o `pessoas.Router` monta — mesmo precedente da P4, que injeta o router do
`pessoasmerge` em `/merge` para não inverter a dependência. `pessoas.Router` passa a receber
dois handlers.

**Códigos de erro (pt-BR):** 403 `"acesso negado"` / `"apenas admin pode vincular logins"`;
409 `"não é possível remover o último admin"` (também no desvínculo); 400 `"pessoa não
encontrada"`, `"informe pessoaId"`, `"pessoa mesclada não pode receber vínculo"`; 409
`"login já pertence a esta pessoa"`.

## Data Model Changes

**`pessoas/{id}`** — campo novo:

| Campo | Tipo | Semântica |
|---|---|---|
| `roles` | `map[string]string` | Papéis da pessoa. Nasce `{}`. Mesmas chaves/valores de BR-ACL-001. |

`createdBy` passa a guardar **pessoaId** (era uid).

**`users/{uid}`** — muda de forma:

| Campo | Mudança |
|---|---|
| `roles` | **removido** — não é mais fonte nem espelho |
| `pessoaId` | **novo**, sempre preenchido |

**`audit/{id}`** — renomeado e acrescido:

| Campo | Mudança |
|---|---|
| `actorUid` | → `actorPessoaId` |
| `actorNome` | **novo** — snapshot do nome no momento da ação |
| `targetUid` | → `targetId` (sempre foi id genérico) |

**`createdBy` passa a guardar pessoaId** em `almoco.Evento`, `almoco.Reserva`,
`almoco.Produto`, `atendimento.Agendamento`, `membros.Membro`, `pessoas.Pessoa`.

**Índices (R1-B8 — corrige "nenhum composto novo"):** nenhum composto **novo**, mas os dois
compostos existentes de `audit` em `firestore.indexes.json` são definidos sobre `actorUid` e
`targetUid`. Renomear os campos (D8) sem renomear os `fieldPath` deixa
`GET /audit?actorPessoaId=` quebrando em produção com `FAILED_PRECONDITION` (índice
ausente) — o emulador não acusa, ele serve qualquer query. Os dois blocos viram
`actorPessoaId + timestamp DESC` e `targetId + timestamp DESC`.
`roles.gestao` é igualdade single-field (índice automático); a query de `users` por
`pessoaId` idem; tombstone e `len(uids)` são filtrados em memória, mesmo padrão da P4.

**Migração:** nenhuma. Corte de formato + limpeza total (D10).

**`firestore.rules`:** duas mudanças, não uma.

1. **Regra nova** de leitura em `pessoas/{pessoaId}` para o dono do vínculo
   (`request.auth.uid in resource.data.uids`), `write: if false` como todas as outras. É a
   3ª coleção lida pelo JS SDK (AD-030 registrou a 2ª).
2. **Reescrita obrigatória** (R1-B1) das três regras de `eventos/{id}`,
   `eventos/{id}/reservas/{id}` e `eventos/{id}/produtos/{id}`, hoje ancoradas em
   `get(/databases/$(database)/documents/users/$(request.auth.uid)).data.roles.almoco != null`.
   O predicado passa a saltar `users → pessoas`:

   ```
   allow read: if request.auth != null
     && get(/databases/$(database)/documents/pessoas/$(
          get(/databases/$(database)/documents/users/$(request.auth.uid)).data.pessoaId
        )).data.roles.almoco != null;
   ```

   Custo: **2 `get()` por documento avaliado** em vez de 1 — dentro do teto de 10 lookups
   por regra, mas as regras não cascateiam (AD-031), então o predicado é repetido literal
   nos três blocos. Sem esta reescrita, o Caixa e a Cozinha perdem todo o realtime com
   `permission-denied` no instante do deploy.

## Files to Create

| Arquivo | Propósito |
|---|---|
| `frontend/src/lib/stores/pessoaDoc.ts` | Listener encadeado em `pessoas/{pessoaId}`; expõe papéis + estado explícito (`carregando`/`pronto`/`sem-pessoa`) |
| `frontend/src/lib/stores/sessao.ts` | Store derivada `{uid, pessoaId, nome, roles, estado}` — superfície única que guards, nav e AppBar consomem |
| `frontend/src/lib/components/VinculoLoginDialog.svelte` | Vincular login a uma pessoa (reusa `PessoaPicker`) e desvincular, com confirmação |
| `frontend/src/lib/components/PessoaUsuarioCard.svelte` | Linha agrupada por pessoa, com os logins dentro |
| `.claude/procedures/DATA_RESET_P5.md` | Runbook [MANUAL] da limpeza total (`test` + `prod`), com sequência, gate de autorização e a janela de deploy do D13 |
| `backend/internal/admin/vinculo_service.go` | `VincularLogin` / `DesvincularLogin` (mantém `service.go` legível) |
| `backend/internal/admin/vinculo_integration_test.go` | Integração dos dois caminhos sob emulador |

## Files to Modify

| Arquivo | Mudança |
|---|---|
| `backend/internal/pessoas/types.go` | `Roles` em `Pessoa`; `Principal`; `PessoaData` grava `roles` |
| `backend/internal/pessoas/service.go` | `UnionRoles` + rank; `ResolvePrincipal`; `requireCatalogo(Principal)`; `CreatePessoa` grava `createdBy=pessoaId` |
| `backend/internal/pessoas/handler.go` | `InjectPrincipal`/`PrincipalFromContext` exportados; some `InjectCallerRoles`; `Router` recebe 2 handlers injetados |
| `backend/internal/audit/audit.go` | `Data(actorPessoaID, actorNome, entityType, targetID, action)`; campos renomeados |
| `backend/internal/admin/types.go` | `UserDoc` sem `Roles`, com `PessoaID`; `PessoaUsuario`+`LoginInfo`; `SessaoDoc` |
| `backend/internal/admin/service.go` | `SyncUser` cria Pessoa na mesma tx + bootstrap admin; `ListUsers` agrupado; `PatchRoles` sobre `pessoas`; `GetAudit` com novos filtros |
| `backend/internal/admin/handler.go` | Rotas novas; `RolesRouter()` exportado; some `InjectCallerInfo` |
| `backend/internal/pessoasmerge/service.go` | Consome `Principal`; **`snapToPessoa` local lê `roles`** (R1-B3); tombstone com `roles: {}`; repoint de `users/{uid}.pessoaId`; some `CallerRoles` |
| `backend/internal/pessoasmerge/merge.go` | União de `roles` na mesclagem; `contarOperacoes` passa a contar os `users` re-apontados (R1-W2) |
| `backend/internal/almoco/{service,reserva_service,produto_service,fundo_caixa_service,split_service,pools_service}.go` | `Principal`; `createdBy = PessoaID`; chamadas de audit |
| `backend/internal/almoco/handler.go`, `reserva_handler.go`, `produto_handler.go` | Some `InjectCallerRoles` (montado só em `handler.go:30`); lê `Principal` do context. `fundo_caixa_handler.go` não tem middleware próprio (R2-N14) — só muda se ler `actorUID` |
| `backend/internal/atendimento/{service,handler}.go` | Idem |
| `backend/internal/membros/{service,handler}.go` | Idem |
| `backend/cmd/server/main.go` | `InjectPrincipal` (injeta) + `RequirePrincipal` (barra) em `/api/v1`, com `/auth/sync` isento (D11); fiação dos routers |
| `firestore.rules` | Leitura de `pessoas/{id}` para uid vinculado **+ reescrita dos 3 predicados de `eventos`/`reservas`/`produtos` para saltar `users → pessoas`** (R1-B1) |
| `firestore.indexes.json` | `fieldPath` dos 2 compostos de `audit`: `actorUid` → `actorPessoaId`, `targetUid` → `targetId` (R1-B8) |
| `docs/business-rules/controle-de-acesso.md`, `docs/business-rules/auth.md` | BR-ACL-001/010/018/019, BR-AUTH-008/009/010/011 passam a falar de `Pessoa` (R1-B6) |
| `frontend/src/lib/types.ts` | `UserDoc` sem `roles` + `pessoaId`; `Pessoa.roles`; `PessoaUsuario`; `AuditEntry` renomeado |
| `frontend/src/lib/api.ts` | `patchRoles(pessoaId, …)`, `vincularLogin`, `desvincularLogin`, `listUsers` agrupado, `getAudit` novo filtro |
| `frontend/src/lib/stores/userDoc.ts` | Deixa de expor `roles`; expõe `pessoaId` |
| `frontend/src/routes/(app)/+layout.svelte` + guards de `admin`/`almoco`/`atendimento`/`membros` + `(print)/*` | Consomem `sessaoStore` |
| `frontend/src/lib/nav.ts`, `AppBar.svelte`, `(app)/+page.svelte`, `espera/+page.svelte` | Idem |
| `frontend/src/routes/(app)/admin/+page.svelte` | Lista agrupada por pessoa + ações de vínculo |
| `frontend/src/lib/components/{AdminUserCard,AdminUserRow,UserRoleControl}.svelte` | Recebem pessoa em vez de user |
| `frontend/src/routes/(app)/admin/auditoria/+page.svelte`, `AuditEntryCard.svelte`, `AuditFilter.svelte` | Exibem/filtram `actorNome` |
| `frontend/src/routes/(app)/espera/+page.svelte` | O botão de atualização manual (BR-AUTH-012) chama `refreshUserDoc()`; passa a re-resolver a cadeia inteira (R2-B2) |
| `frontend/src/lib/stores/userDoc.test.ts`, `lib/api.test.ts`, `components/UserRoleControl.test.ts`, `components/AuditFilter.test.ts`, `lib/nav.test.ts` | Testes existentes que assumem `roles` em `UserDoc` / `actorUid` no audit (R1-W5) |
| `CLAUDE.md`, `.claude/conventions/{backend-go,frontend-svelte,firebase}.md`, `specs/STATE.md` | Camadas canônicas por AD-020; entrada AD-041 no ledger por AD-018 (R2-B4) |
| `frontend/e2e/users.ts`, `frontend/e2e/global-setup.ts` | Semeiam `pessoas` (com `roles`) + `users.pessoaId`; `MANUAL_ADMIN` idem |
| `frontend/e2e/atendimento.test.ts`, `membros.test.ts`, `fundo-caixa.test.ts`, `folha-takeout.test.ts`, `pessoas-merge.test.ts` | Suítes que dependem dos seeds de `users.roles` (R1-W6) |

## Dependencies Between Steps

> Numeração revisada na Fase 3 — os passos com sufixo (`16b`, `25b`, `25c`, `26b`, `34b`,
> `39b`, `45b`) entraram nas duas rodadas de crítica e as dependências abaixo já os
> refletem (R2-W5).

- **1–6 (base) antes de tudo.** `Principal`, `UnionRoles` e o novo `audit.Data` são consumidos
  por todos os outros passos; sem eles nada compila.
- **6 (audit) antes de 19–24 (retrofit dos módulos)** — a assinatura de `audit.Data` muda de
  4 para 5 parâmetros e há **29 call sites em 11 arquivos**.
- **11 (vincular) depende de 16, 16b, 17, 18** — o vínculo delega ao merge, que precisa já
  saber ler/unir `roles` e reapontar `users`.
- **16b antes de 17** — sem o reader local lendo `roles`, a união do 17 escreve vazio.
- **15 (main.go) depois de 4, 13, 14** — a fiação só fecha quando o middleware único e os
  routers existem.
- **25 + 25b (rules) antes de 36 (pessoaDoc)** — sem a regra de leitura o listener falha com
  `permission-denied`; sem o 25b o Almoço perde o realtime que já tinha.
- **35–43 (frontend) depois de 15** — o contrato precisa existir. Dentro do bloco,
  **35 (types+api) antes de 36–43**.
- **44–45b (testes de frontend) depois de 35–43**; **46–47 (e2e) por último** — dependem de
  backend e frontend inteiros.
- **34b e 45b (limpeza de testes órfãos) depois** dos passos que removem os símbolos que
  eles exercitam.
- **26 (runbook), 26b (regras de negócio) e 39b (camadas canônicas) são independentes** de
  código; a **execução** da limpeza é [MANUAL] e fica fora do checklist.

## Parallelisation Opportunities

- **19–24 (retrofit por pacote)** são independentes entre si — `almoco`, `atendimento` e
  `membros` não se importam. Seguros em paralelo **depois** de 1–6.
- **25/25b/25c (rules + índices), 26 (runbook), 26b (regras de negócio) e 39b (camadas
  canônicas)** não colidem com nada.
- **Testes de backend (27–34b)** paralelizam por pacote.
- **File locks declarados:**
  - `pessoas/service.go` é tocado por **1, 2, 3 e 5 → serial**. (R2-W6: `PessoaData`
    (`service.go:151`) e `snapToPessoa` (`service.go:93`) vivem em **`service.go`**, não em
    `types.go` — o Step 1 encosta nos dois arquivos e não é paralelizável com 2/3/5, ao
    contrário do que a versão anterior desta seção afirmava.)
  - `pessoas/handler.go` por 4 e 14 → **serial**.
  - `admin/service.go` por 8, 9, 10 → **serial**; 11 e 12 vão para `vinculo_service.go`
    justamente para poderem correr em paralelo com eles.
  - `pessoasmerge/service.go` por 16, 16b e 18 → **serial**; 17 fica em `merge.go`.
  - `firestore.rules` por 25 e 25b → **serial**.
  - `almoco/*` tem 6 arquivos de service distintos → paralelizáveis entre si, mas
    `handler.go` do almoço é tocado por um passo só.
  - `frontend/src/lib/types.ts` e `api.ts` são tocados por **35** → um passo só, antes de
    36–43.

## Risks & Open Questions

Pontos que a Fase 3 (Critic) deve atacar:

1. **Ordem de leitura na transação do vínculo.** Firestore Go exige todas as leituras antes
   de qualquer escrita na tx. O vínculo lê `users/{uid}`, as duas `Pessoa`s e faz a contagem
   de admins — e o merge da P4 já tem sua própria sequência interna. Delegar ao merge de
   dentro de uma tx aberta pelo `admin` **não funciona** (transações não aninham); a divisão
   correta entre "o que o admin faz" e "o que o merge faz" precisa ser desenhada com cuidado.
2. **Janela entre `SyncUser` e a existência da `Pessoa`.** Dois logins simultâneos do mesmo
   uid (duas abas) não podem criar duas `Pessoa`s. A tx precisa ser idempotente por uid.
3. **`pessoaId` órfão.** Decisão: o caminho de login (`SyncUser`) **cura** criando pessoa nova
   com `roles: {}`; o caminho de autorização (`InjectPrincipal`) **nega** (sem papéis). Curar
   na autorização mascararia bug; negar no login trancaria o usuário para fora.
4. **Desvínculo do último login do último admin** (D7) — o cenário mais fácil de deixar
   passar, porque a pessoa continua `admin` e a contagem ingênua não acusa nada.
5. **Corrida do listener no desvínculo.** O SPA pode receber `permission-denied` na `Pessoa`
   antiga antes de o `users/{uid}` re-apontar. O `pessoaDoc` **não** pode chamar `signOut` no
   erro (diferente do `userDoc.ts`, que chama por BR-AUTH-006/007): tem que re-resolver a
   partir do `userDoc`. Precedente: o listener de reservas da AD-030 também não desloga.
6. **Estado de carregamento com dois listeners.** Hoje `userDoc !== null` é o gate de
   "Carregando perfil…". Com dois documentos, `null` deixa de distinguir "carregando" de
   "sem pessoa" — daí o estado explícito no `sessaoStore`. Errar aqui reproduz a trava eterna
   de 2026-05-31 (Quick Task) ou pisca a tela de espera para quem tem acesso.
7. **União concede privilégio.** É decisão consciente da dona (Analyst), mitigada pelo gate
   `admin`. O Critic deve confirmar que **nenhum** caminho de vínculo aceita `delegador`.
8. **Ator sem `Principal`.** Se `InjectPrincipal` falha silenciosamente (hoje os middlewares
   engolem erro e seguem sem roles), o service grava `createdBy: ""`. Como não há formato
   legado, isso é corrupção silenciosa — o `Principal` vazio deve virar 401/403 explícito,
   não seguir adiante.
9. **Volume do retrofit.** ~6 pacotes de backend e ~20 arquivos de frontend mudam de
   assinatura. O risco não é conceitual, é de passo esquecido: `go vet` pega assinatura, mas
   não pega `createdBy` gravado com o campo errado.
10. **Limpeza de `prod` é irreversível** e zera os admins. A sequência (deploy → limpeza →
    primeiro login vira admin) precisa estar no runbook, com autorização explícita no
    momento — nunca como efeito de deploy.

## Architect Checklist

- [x] Approach fits existing project patterns
- [x] API contract defined before any code
- [x] Schema changes identified
- [x] Auth and ownership checks included in plan
- [x] No step requires modifying multiple unrelated files
- [x] Parallelisation opportunities and file locks declared
- [x] Notification/event needs considered for mutations affecting live state
