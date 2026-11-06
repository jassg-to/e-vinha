# Critic Review: Catálogo de Pessoas — Autorização por Pessoa (P5)

> Fase 3 — stress-test do plano. Aprovado antes de a implementação começar.
> Esta revisão passou por duas rodadas. Round 1 = autocrítica (mesma janela de contexto
> que escreveu o `Architect.md`). Round 2 = passe adversarial de olhos frescos, por um
> agente independente com zero contexto prévio.
> Total: **12 blockers + 22 warnings**, todos aplicados. 47 → 56 passos.

---

## Round 2 (olhos frescos) — findings

Um segundo passe adversarial, com janela de contexto nova, achou **4 blockers e 12
warnings/notes** que a Round 1 não viu. O padrão é revelador: a Round 1 achou os buracos
*estruturais* (o que quebra no deploy); a Round 2 achou os buracos de *fiação e de sensor*
— um passo impossível de executar como escrito, e dois testes que passariam sem exercitar
nada.

### Round 2 Blockers (aplicados)

| ID | Finding | Onde foi corrigido |
|----|---------|--------------------|
| R2-B1 | `RequirePrincipal` "montado por dentro" em `main.go` é inexecutável: `/auth/sync` vive **dentro** de `adminHandler.Router()` (`main.go:64` + `admin/handler.go:31`) e é invisível daquele nível. Nenhum passo dizia quem, afinal, isenta a rota. | `Architect.md` D11 (parágrafo "Onde `RequirePrincipal` é montado"); `tasks.md` Step 13 (o gate entra no `Group` de cada pacote) e Step 15 (`main.go` só injeta) |
| R2-B2 | BR-AUTH-012 quebra em silêncio: o botão de atualização manual da tela de espera (`espera/+page.svelte:29`) chama `refreshUserDoc()`, que relê `users/{uid}` — documento que deixa de ter papéis. Nenhum passo criava o `refreshPessoaDoc()` equivalente. | `tasks.md` Step 36 (exporta `refreshPessoaDoc`) + **Step 39b novo**; `Architect.md` Files to Modify |
| R2-B3 | Contaminação de fixture → **falso verde garantido** no teste do último admin. A proteção migra de `users.Where(...)` para `pessoas.Where(...)`, mas 42 call sites limpam `"users"` contra só 15 que limpam `"pessoas"` (`admin/service_integration_test.go:57-58`). Pessoas-admin residuais fazem `otherAdmins > 0` e o 409 dos Steps 30/32 nunca dispara. | **`tasks.md` Step 34c novo**, com validação por remoção deliberada da proteção |
| R2-B4 | As camadas canônicas do projeto contradizem o plano e nenhum passo as tocava: `CLAUDE.md` §Convenções ("papéis em `users/{uid}`"), `conventions/backend-go.md` §4, `conventions/firebase.md`, `conventions/frontend-svelte.md`. Por **AD-020** elas vencem sobre o spec; por **AD-018** o archive gate bloqueia o fechamento sem entrada em `STATE.md`. | **`tasks.md` Step 26c novo** (inclui a entrada AD-041) |

### Round 2 Warnings (aplicados)

| ID | Finding | Onde foi corrigido |
|----|---------|--------------------|
| R2-W5 | `Architect.md` §Dependencies e §Parallelisation usavam numeração morta (pessoaDoc como 35, e2e como 42–43, types/api como 34). | Ambas as seções reescritas |
| R2-W6 | File lock do Step 1 errado: `PessoaData` (`pessoas/service.go:151`) e `snapToPessoa` (`:93`) vivem em **`service.go`**, não em `types.go` — Step 1 colide com 2/3/5. | §Parallelisation, lock `pessoas/service.go` = 1, 2, 3, 5 serial |
| R2-W7 | Step 1 (`Roles` com `json:"-"`) contradiz Step 35 (`Pessoa.roles` em TS): pelo `GET /pessoas` o campo nunca chega. | Step 35 — TS `Pessoa` sem `roles`; o listener declara `PessoaDoc` próprio |
| R2-W8 | `SessaoDoc` estava no contrato de API mas em nenhum passo de frontend; `api.ts:279` devolve `Promise<UserDoc>`. | Step 35 |
| R2-W9 | Ordem do CI é hostil à fatia: `deploy.yaml` publica rules+índices (:101) **antes** do Cloud Run (:108) e do Hosting (:144) → janela de `permission-denied` + todo mundo em `/espera` + `FAILED_PRECONDITION` no `/audit`. | `Architect.md` **D13 novo** (janela aceita e conduzida, não eliminada) + Step 26 |
| R2-W10 | Tombstone mantém `uids`: `service.go:369` une em `target` mas nunca zera `duplicate.UIDs` → o uid vive em dois docs `pessoas` e a regra nova dá leitura do tombstone. A R1-W3 só tinha zerado `roles`. | Step 17 + D5 |
| R2-W11 | `contarOperacoes` (`merge.go:120`) muda de assinatura no Step 18, mas `pessoasmerge/merge_test.go` não estava na varredura. | Step 34b |
| R2-W12 | Regras de negócio fora do Step 26b: BR-ACL-003/004/013, BR-AUTH-012/014/015 e `almoco-fraterno/reservas.md:174`. | Step 26b |
| R2-N16 | `GetAudit` usa `snap.DataTo` (`service.go:355`) e `AuditEntry` não tem tags `firestore` — o rename só funciona por casamento case-insensitive dos nomes Go. | Step 7, com teste de round-trip |
| R2-N17 | `e2e/users.ts:38/45` semeia `almoco: "trabalhador"` e `almoco: "admin"`, fora do vocabulário de BR-ACL-005. Os gates de hoje só testam presença da chave, então o lixo passa — mas `UnionRoles` ranqueia por **valor**. | Step 2 (rank 0 para valor desconhecido) + Step 46 (corrigir os seeds) |
| R2-N14 | `almoco/fundo_caixa_handler.go` não tem `InjectCallerRoles` próprio (o middleware é montado só em `handler.go:30`). | Files to Modify corrigido |
| R2-N15 | `lib/components/admin/` não existe; os componentes de admin são flat. | `VinculoLoginDialog.svelte` e `PessoaUsuarioCard.svelte` movidos para a raiz de `components/` |

### Round 2 sobrepôs a Round 1

- **R1-W5 estava parcialmente errada.** A Round 1 mandou `admin/pessoas/+page.svelte` e
  `membros/[id]/+page.svelte` consumirem `sessaoStore`, com base num grep por `roles` que
  casou a palavra **"Controles"** em comentários e nomes de classe CSS, não o campo. Os dois
  arquivos não leem papéis — o gate deles vem do `+layout.svelte`. Round 2 (N13) re-grepou
  e desmentiu. **Estado final:** os dois arquivos saíram do Step 39 e da Files to Modify, com
  a nota do engano registrada no próprio passo para o coder não os re-adicionar.
- Nenhuma outra correção da Round 1 foi desfeita.

### Round 2 — riscos residuais (não verificáveis offline)

- Se `r.Patch("/{pessoaId}/roles", …)` preserva `chi.URLParam` através do `Mount("/pessoas")`
  externo. Mitigado por construção: o Step 14 registra um `http.HandlerFunc` folha em vez de
  sub-router, que é o caso trivial do chi. Confirmar no primeiro teste de handler.
- Comportamento das rules com `get()` aninhado quando `pessoaId` está ausente (erro de
  avaliação vs. `false`). Só o emulador responde — validação embutida no Step 25b.
- Se `firebase deploy --only firestore:indexes` em CI não-interativo **remove** os compostos
  antigos ou só adiciona os novos. Se só adiciona, sobram dois índices órfãos sobre campos
  que não existem mais — custo, não quebra. Confirmar no primeiro deploy.

---

## Round 1 (autocrítica) — findings

Passe adversarial sobre as oito lentes, aterrado no código real (não só nos arquivos do
spec). **8 blockers + 10 warnings.** Concentração em Correctness e Data Integrity: a fatia
troca o sujeito da autorização, e quase todo achado é uma consequência de segunda ordem
dessa troca que o `Architect.md` não tinha seguido até o fim.

### Round 1 Blockers (aplicados)

| ID | Finding | Onde foi corrigido |
|----|---------|--------------------|
| R1-B1 | **As 3 regras do Almoço quebram no deploy.** `firestore.rules` autoriza leitura de `eventos`, `eventos/*/reservas` e `eventos/*/produtos` com `get(users/$(uid)).data.roles.almoco != null` (AD-030/AD-031). Removendo `roles` de `users/{uid}` (D1) o predicado vira `null != null` = false e **todo `onSnapshot` do Caixa e da Cozinha morre com `permission-denied`**. O Step 25 só adicionava a regra nova de `pessoas`. | `Architect.md` §firestore.rules (snippet do salto `users → pessoas`) + **Step 25b novo** |
| R1-B2 | **O primeiro login fica trancado para fora.** `POST /auth/sync` é montado na raiz de `/api/v1` (`main.go:64` + `admin/handler.go:31`). Sem `users/{uid}` nem `pessoa`, `ResolvePrincipal` devolve `Principal` vazio e o gate do Step 15 responderia 403 **na rota que criaria a Pessoa**. Chicken-and-egg total. | `Architect.md` **D11 novo**; Steps 4, 13, 15 |
| R1-B3 | **Toda mesclagem apagaria os papéis dos dois lados.** `pessoasmerge/service.go:77` tem uma **cópia local** de `snapToPessoa` (o de `pessoas` não é exportado) e o merge grava com `tx.Set(ref, pessoas.PessoaData(...))` (`:371`/`:378`) — `Set`, não `Update`, sobrescreve o doc inteiro. Reader local sem `roles` + `Set` = papéis zerados. Ninguém mandava atualizar o reader. | **Step 16b novo**, declarado pré-requisito do Step 17 |
| R1-B4 | **Delegar o vínculo ao `Merge` não fecha.** `Merge` exige `MergePessoasPayload` com quatro seletores de origem, que `{pessoaId}` não tem, e `podeConcluir` 403 quando os dois lados têm `Membro` e o ator não é `secretario`. O nome da pessoa resultante ficava indefinido. | `Architect.md` D4 (§"Como o vínculo chama o merge"): `OrigemTarget` nos quatro; o 403 herdado é documentado como comportamento, não bug; sem tx própria e sem audit próprio |
| R1-B5 | **O `PessoaPicker` do vínculo devolve 403 ao admin.** `requireCatalogo` (BR-ACL-018) aceita `atendimento` ∪ `membros` ∪ `almoco` — **não** `gestao`. Um admin de `gestao` puro não busca ninguém no catálogo. Bug latente que a tela de mesclagem já tem hoje. | `Architect.md` **D12 novo**; Step 5; BR-ACL-018 no Step 26b |
| R1-B6 | **Nenhum passo atualizava `docs/business-rules/`**, canônica por `CLAUDE.md`, mesmo com a fatia reescrevendo BR-ACL-001/010/018/019, BR-AUTH-008/009/010/011 e BR-MBR-008. | **Step 26b novo**, rule a rule, com linha citada |
| R1-B7 | **Vazamento de papéis.** `Pessoa` é o corpo de resposta de `GET /pessoas?nome=`, aberto a qualquer voluntário de Atendimento/Membros/Almoço. Com `roles` no struct, qualquer um lê o mapa de quem é admin. | Step 1 — `json:"-"`; papéis só por `PessoaUsuario`, sob gate de `gestao` |
| R1-B8 | **`Architect.md` afirmava "Índices: nenhum composto novo" — e estava errado.** `firestore.indexes.json` tem dois compostos sobre `actorUid` e `targetUid`; renomear os campos (D8) sem renomear os `fieldPath` quebra `GET /audit` em produção com `FAILED_PRECONDITION`. O emulador serve qualquer query e não acusa. | §Data Model Changes reescrita + **Step 25c novo** |

### Round 1 Warnings (aplicados)

| ID | Finding | Onde foi corrigido |
|----|---------|--------------------|
| R1-W1 | Steps 11 e 18 reapontavam ambos `users/{uid}.pessoaId` — escrita dupla no vínculo. | Step 11 cede a responsabilidade ao 18 |
| R1-W2 | `contarOperacoes`/`checkOperacaoTeto` (teto de 500 escritas da tx) não contavam os novos writes de `users`. | Step 18 |
| R1-W3 | Tombstone herdava `roles` no `tx.Set`; um tombstone com `gestao: admin` é munição para a próxima query que esquecer o filtro. | Step 17 (ampliado pela R2-W10) |
| R1-W4 | D2 dizia "cinco pacotes" e listava seis; `admin` usa `InjectCallerInfo`/`getUserDoc`, não `InjectCallerRoles`. | D2 reescrito |
| R1-W5 | Arquivos de frontend faltando, incl. os testes existentes que quebram (`userDoc.test.ts`, `api.test.ts`, `UserRoleControl.test.ts`, `AuditFilter.test.ts`). | Files to Modify + **Step 45b novo**. *(A parte sobre `admin/pessoas` e `membros/[id]` foi desmentida pela R2-N13 — ver acima.)* |
| R1-W6 | Cinco suítes e2e dependem dos seeds de `users.roles` e não estavam citadas. | Step 46 |
| R1-W7 | **L-005** documenta o re-seed do admin manual `adm@in` via PATCH em `users/{uid}.roles` — deixa de existir. | Step 26 |
| R1-W8 | `r.Mount("/{pessoaId}/roles", …)` no chi trunca o prefixo casado e deixa `chi.URLParam` frágil. | Step 14 (resolvido de vez com handler folha, após R2) |
| R1-W10 | Step 10 não mencionava as duas regras existentes do `PatchRoles` que precisam ser reancoradas na pessoa: auto-rebaixamento (`actorUID == targetUID` → `pr.PessoaID == pessoaID`) e "delegador só toca módulo que possui". | Step 10 |
| R1-W11 | Nenhum passo removia `Service.CallerRoles` de `almoco`/`atendimento`/`membros`/`pessoasmerge` nem os testes que os exercitam (`almoco/handler_test.go:341`). | D2 + **Step 34b novo** |

### Round 1 — notas reconhecidas e não aplicadas

- `nav.ts` não tem item de menu para Membros (`buildNavSections` cobre almoco/atendimento/
  gestao). **Pré-existente e fora do escopo** da P5 — não é regressão desta fatia. Fica
  registrado aqui para não se perder.

---

## Veredito

**Aprovado.** Nenhum finding aberto. Os quatro blockers da Round 2 viraram passos concretos
(13, 15, 26c, 34c, 39b); os oito da Round 1, idem. O único achado que exigiria redesenho —
R1-B4, a delegação ao merge — foi resolvido dentro do desenho existente (seletores fixos e
403 herdado como comportamento documentado), sem devolver a spec para a Fase 2.

O spec cresceu de **47 para 56 passos**. O crescimento é quase todo em duas famílias: o que
quebra no deploy (rules, índices, ordem do CI) e o que quebra em silêncio (fixtures
contaminadas, botão de refresh mudo, papéis apagados na mesclagem). Nenhum passo novo é
funcionalidade — todos são a mesma fatia, seguida até o fim.
