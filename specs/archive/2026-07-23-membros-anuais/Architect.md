# Architect: Membros Anuais

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

**Novo pacote `backend/internal/membros/`** (`types.go` + `service.go` + `handler.go` + testes), coleção top-level nova `membros`. Espelha o padrão handler/service/types (AD-001) e a estrutura do pacote `pessoas` (P1): `InjectCallerRoles`/`CallerRoles`/`HTTPError` copiados (precedente de duplicação aceita entre módulos). Frontend ganha o grupo de rotas `(app)/membros/` com guard próprio, seguindo `atendimento`.

Decisões estruturais:

1. **Leitura via `apiFetch`, não `onSnapshot` (AD-038).** Listagem e detalhe são request/response — persona secretaria, sem necessidade realtime. Sem JS SDK, sem store, **sem mudança em `firestore.rules`** (coleção backend-only, default deny-all cobre) e **sem composite index** (única query com filtro é `Where("pessoaId","==",x)` — single-field automático; listagem ordena por nome em Go).

2. **Renovações como array embutido no doc do Membro, não subcoleção.** `renovacoes: [{ano, data, registradaPor}]`. Motivo: o status derivado do ano corrente é exigido **na listagem** — com array, um único fetch da coleção deriva status de todos; subcoleção exigiria N queries. Volume minúsculo por design (máx. 1 entrada/ano/membro). Append/validação dentro de transação (leitura-decisão-escrita).

3. **Identidade via join com `pessoas` na leitura — sem snapshot de nome/telefone no doc `membros`.** Diferente do `Agendamento` (que guarda snapshot), o registro de membros é registro oficial e deve **refletir o catálogo** — princípio da P1 levado à risca: identidade (nome, telefone, apelidos) vive só na `Pessoa`; o doc `membros` guarda só dado de domínio (endereço, registro, renovações, preferências). Join no backend: listagem usa `client.GetAll(refs)` (um RPC em lote); detalhe usa um `Get`. `Pessoa` não tem delete path (P1), então referência órfã não deve ocorrer — `toView` tolera ausência com placeholder e segue (não derruba a listagem).

4. **Status derivado no backend, nunca persistido.** Campo computado `emDia` na resposta: `anoRegistro == anoCorrente || renovacoes contém anoCorrente` (BR-MBR-002). Nada muda no banco na virada do ano. **Ano corrente em `America/Toronto`** (associação de Ontario; virada de ano na timezone local, não UTC) — `time.LoadLocation` + `import _ "time/tzdata"` (tzdata embutido no binário; independe do container). `Service` recebe `now func() time.Time` injetável para testar a virada de ano sem relógio real.

5. **Visibilidade por campo/papel — padrão novo (primeiro caso no sistema).** `toView(membro, pessoa, callerRole)` monta a resposta: `phone` (da Pessoa) e `endereco` são `*string` com `omitempty` — `nil` quando o caller é `voluntario`, preenchidos quando `secretario`. **Regra uniforme em todos os caminhos de resposta** (list, get, 201 do create, resposta da renovação): até o `voluntario` que acabou de criar o membro recebe o 201 **sem** os campos restritos (BR-MBR-007 — após a criação ele não os vê; ecoar no 201 seria vazamento por um caminho lateral). Nome, apelidos, status e preferências são visíveis para ambos os papéis.

6. **Unicidade de `pessoaId` via transação** (padrão last-admin do `admin`): `CreateMembro` roda `RunTransaction` com `tx.Documents(Where("pessoaId","==",id)).GetAll()` → já existe → 409; senão valida `tx.Get(pessoas/{id})` (inexistente → 400) → `tx.Create` do membro + audit na mesma tx. Duas criações concorrentes: no máximo uma vence (edge case do Analyst).

7. **Gates de papel antes de qualquer I/O** (convenção §5): `requireMembros` (qualquer valor) para GET/POST/renovações; `requireSecretario` (`== "secretario"`) para PATCH/DELETE. Renovação é **fato aditivo, não edição** (BR-MBR-007) — fica no gate base.

8. **PATCH com `json.RawMessage` para `endereco`** (null explícito = limpar, ausente = no-op — convenção §7) e `*bool` para `autorizaImagem`. Batch update + audit (sem leitura-decisão → batch basta).

9. **`roles.membros` no `admin` — espelho mecânico dos módulos existentes:** `validMembros = {"voluntario","secretario"}`, campo `Membros json.RawMessage` no `RolesPayload`, parse + validação + checagem de delegador (só atribui se possuir `roles.membros` — BR-ACL-011/012 valem sem mudança de semântica) + branch na tx com audit `roles.membros: old → new`. **Atenção ao que o espelho não cobre** *(Round 2 — B1)*: o guard de early-return combinado (`!gestaoPresent && !almocoPresent && !atendimentoPresent`, `service.go:203`) precisa ganhar `&& !membrosPresent` — sem isso, `PATCH {membros}` sozinho vira 200 no-op silencioso.

10. **UI: duas rotas.** `(app)/membros/+page.svelte` (listagem com filtro de nome client-side + form "Novo membro" com `PessoaPicker` — segunda integração da P1 — + endereço + data de registro + preferência) e `(app)/membros/[id]/+page.svelte` (detalhe: dados por papel, histórico de renovações, form de renovação para qualquer papel; editar/excluir só aparecem para `secretario` — defesa em profundidade §5, o backend continua sendo a barreira real). Precedente de rota dinâmica: `almoco/eventos/[id]`. Filtro de nome client-side com accent-fold JS (`normalize("NFD")` + drop de `\p{Mn}`) — a lista é pequena (dezenas/centenas), sem busca server-side.

11. **Preferências como campo plano `autorizaImagem bool`** (default `false` — não autorizado, seguro por padrão). Sem mapa genérico de preferências (YAGNI): preferência futura entra como campo novo, o modelo aceita adição sem migração.

12. **Gate do pacote `pessoas` amplia para `roles.membros`** *(Round 1 — B1)*. O `requireAtendimento` da P1 exige `roles.atendimento`; sem ampliação, o `PessoaPicker` do form "Novo membro" devolve 403 para quem só tem `roles.membros`. A P1 já documentou o gate como escopo-de-fatia a ampliar (comentário no próprio helper + Riscos §8 dela). Mudança: renomear para `requireCatalogo` aceitando `roles.atendimento` **ou** `roles.membros` (qualquer valor), atualizar o comentário de escopo (próxima ampliação: P2/almoco) e os testes do pacote. Sem mudança de rota ou contrato.

## Contrato de API

| Método | Rota | Request | Response | Auth | Papel mínimo |
|--------|------|---------|----------|------|--------------|
| GET | `/api/v1/membros` | — | `200` `[MembroView]` (ordenado por nome) | Bearer | `roles.membros` (qualquer) |
| GET | `/api/v1/membros/{id}` | — | `200` `MembroView` | Bearer | `roles.membros` (qualquer) |
| POST | `/api/v1/membros` | `{ pessoaId, endereco?, dataRegistro?, autorizaImagem? }` | `201` `MembroView` | Bearer | `roles.membros` (qualquer) |
| POST | `/api/v1/membros/{id}/renovacoes` | `{ ano, data? }` | `200` `MembroView` atualizado | Bearer | `roles.membros` (qualquer) |
| PATCH | `/api/v1/membros/{id}` | `{ endereco?, autorizaImagem? }` | `200` `MembroView` | Bearer | `roles.membros == "secretario"` |
| DELETE | `/api/v1/membros/{id}` | — | `204` | Bearer | `roles.membros == "secretario"` |

**`MembroView`** (campos por papel — decisão 5):
`{ id, pessoaId, name, nicknames[], phone?, endereco?, dataRegistro, renovacoes[], emDia, autorizaImagem, createdAt, createdBy, updatedAt }`
— `name`/`nicknames` vêm do join com `Pessoa`; `phone` (da Pessoa) e `endereco` **omitidos** (`nil`/ausentes no JSON) quando caller é `voluntario`; `renovacoes` ordenadas por `ano` asc; `emDia` computado (nunca persistido).

**Regras do POST `/membros`:**
- `pessoaId` obrigatório e deve existir em `pessoas` → inexistente `400` ("pessoa não encontrada"); já vinculado a outro membro → `409` ("esta pessoa já possui registro de membro") — checados **dentro da transação**.
- `dataRegistro` opcional, `YYYY-MM-DD`; default hoje (America/Toronto). Passada permitida sem limite inferior (transcrição do papel); **futura → `400`**. Malformada → `400`.
- `endereco` opcional (trim; `""` = não informado). `autorizaImagem` opcional, default `false`.
- Membro nasce coberto no ano de `dataRegistro` (`anoRegistro` derivado da data, não armazenado à parte).
- Mutação + audit (`entityType="membro"`, action `"membro criado: <nome da pessoa>"`) na mesma transação (AD-002).

**Regras do POST `/membros/{id}/renovacoes`:**
- `ano` obrigatório, int. Bounds: `anoRegistro ≤ ano ≤ anoCorrente+1` (BR-MBR-004 — retroativa livre até o registro; antecipada limitada a 1 ano à frente). Fora → `400`.
- Ano já coberto (existente em `renovacoes` ou `== anoRegistro`) → `409` ("renovação para <ano> já registrada"). O ano de registro conta como coberto — renovar o próprio ano do registro é duplicata.
- `data` opcional, `YYYY-MM-DD`, default hoje; futura → `400`; malformada → `400`.
- Transação: **todas as leituras antes de qualquer escrita** (exigência do client Go — Round 1 B2): `tx.Get(membro)` (inexistente → `404`) **e** `tx.Get(pessoas/{pessoaId})` (para o nome no audit) primeiro; depois valida bounds + duplicata (relendo `renovacoes` do snapshot, nunca do payload do cliente) → append em `renovacoes` (grava `registradaPor = actorUID`) + `updatedAt` + audit (`"renovação registrada: <nome> <ano>"`) na mesma tx.

**Regras do PATCH `/membros/{id}`:**
- `endereco`: `RawMessage` — ausente no-op; `null` limpa (`""`); string seta (trim).
- `autorizaImagem`: `*bool` — ausente no-op.
- Nenhum campo presente → `200` com o doc atual (espelha `PatchRoles`). Membro inexistente → `404`.
- Batch: update (incl. `updatedAt`) + audit (`"membro atualizado: <nome>"`). O nome vem de um `Get` da `Pessoa` **antes** do batch (batch não lê); o pre-check de existência do membro (→ `404`) também é `Get` prévio — a janela de race entre check e batch é aceita (mutação concorrente do mesmo membro pela secretaria é improvável; o pior caso é um update em doc recém-deletado, que o Firestore rejeita).
- **`pessoaId`, `dataRegistro` e `renovacoes` não são editáveis por PATCH** — vínculo e registro são imutáveis nesta fatia; renovação tem endpoint próprio.

**Regras do DELETE `/membros/{id}`:**
- Remove o doc inteiro (renovações vão junto — são embutidas). `Pessoa` intacta. Batch: delete + audit (`"membro excluído: <nome>"`). Inexistente → `404`. Confirmação explícita é responsabilidade da UI.

**Códigos:** `400` validação, `403` papel insuficiente, `404` membro inexistente, `409` conflito (pessoa já membro; ano já coberto), `201` criação, `204` exclusão.

## Modelo de dados Firestore

**Coleção nova `membros/{autoId}`** (top-level, camelCase no wire):

| Campo | Tipo | Semântica | Index |
|---|---|---|---|
| `pessoaId` | string | Referência à `Pessoa` (obrigatória, única na coleção — unicidade por transação, não por index). | single-field automático (`==` na checagem de unicidade) |
| `endereco` | string | Endereço livre. `""` = não informado. **Campo restrito** (só `secretario` na resposta). | — |
| `dataRegistro` | string `YYYY-MM-DD` | Data de registro na associação. Ano de registro é derivado dela. | — |
| `renovacoes` | array de map | `[{ano int, data string YYYY-MM-DD, registradaPor uid}]`. Máx. 1 por ano (validado em tx). | — |
| `autorizaImagem` | bool | Preferência: autorização de uso de imagem. Default `false`. | — |
| `createdAt` / `createdBy` / `updatedAt` | Timestamp / string / Timestamp | Padrão do projeto (`createdBy` = actorUID do middleware). | — |

**Sem mudança em `firestore.rules`** (backend-only via Admin SDK; SPA lê por `apiFetch`) e **sem mudança em `firestore.indexes.json`** (nenhuma query composta).

**Coleção `users/{uid}`** ganha a chave `roles.membros: "voluntario" | "secretario"` (BR-ACL-001 atualizada — sem migração: chave opcional, docs existentes seguem válidos).

**Audit:** `entityType="membro"` reusa o shape genérico `audit.Data` (composites existentes cobrem qualquer `entityType`). Actions: `"membro criado: <nome>"`, `"renovação registrada: <nome> <ano>"`, `"membro atualizado: <nome>"`, `"membro excluído: <nome>"`; mutações de papel geram o audit padrão do `admin` (`roles.membros: old → new`).

## Smoke end-to-end (Playwright)

**Aplica?** Sim — rota nova com guard novo + mutações de browser (AD-023, L-001). Novo arquivo `frontend/e2e/membros.test.ts`.

- **Seeds novos em `frontend/e2e/users.ts`:** `membros-voluntario@e2e.test` (`{membros:"voluntario"}`) e `membros-secretario@e2e.test` (`{membros:"secretario"}`); `Role` type ganha os dois valores; `MANUAL_ADMIN.firestoreRoles` ganha `membros:"secretario"` (conta de conveniência com todos os papéis).
- **Matriz de acesso:** `/membros` e `/membros/<id>` — `sem-role` → `/espera`; `almoco` (sem `roles.membros`) → redirect para `/`; `membros-voluntario` e `membros-secretario` → acessam.
- **Happy-path crítico (secretario):** criar membro via `PessoaPicker` ("criar nova" com nome inédito + telefone) com `dataRegistro` no **ano passado** → listagem mostra **pendente** → abrir detalhe → registrar renovação do ano corrente → status vira **em dia**. Verificação de unicidade: segunda tentativa de criar membro para a mesma pessoa → erro pt-BR visível.
- **Visibilidade por papel (voluntario):** logado como `membros-voluntario`, a listagem/detalhe **não exibem** telefone/endereço e os controles de editar/excluir não aparecem; registrar renovação funciona.
- Idempotente: cleanup das coleções `membros`, `pessoas` e `audit` relevantes via REST do emulador com `Bearer owner` (padrão dos smokes existentes).

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `backend/internal/membros/types.go` | `Collection`, `HTTPError` (cópia padrão), `Membro`, `Renovacao`, `MembroView`, `CreateMembroPayload`, `RenovacaoPayload`, `UpdateMembroPayload` |
| `backend/internal/membros/service.go` | `Service` (fs + `now` injetável + loc `America/Toronto`), gates `requireMembros`/`requireSecretario`, `CreateMembro`, `ListMembros`, `GetMembro`, `RegistrarRenovacao`, `UpdateMembro`, `DeleteMembro`, `CallerRoles`, helpers (`anoCorrente`, `parseDataISO`, `snapToMembro`, `membroData`, `toView`) |
| `backend/internal/membros/handler.go` | `Handler`, `Router`, `InjectCallerRoles` (cópia), rotas do contrato |
| `backend/internal/membros/service_test.go` | Unit sem emulator: gates 403 (`nil` client), validações (pessoaId vazio, datas malformadas/futuras, bounds de ano com `now` injetado — incl. virada de ano e antecipada corrente+1), `toView` esconde `phone`/`endereco` para voluntario em todos os caminhos |
| `backend/internal/membros/membros_integration_test.go` | Emulator: create + audit mesma tx; unicidade `pessoaId` (409); pessoa inexistente (400); renovação (append, duplicata 409, retroativa, antecipada, ano-registro-conta-como-coberto); patch (null limpa endereco) + audit; delete + audit; join com `Pessoa` na listagem |
| `backend/internal/membros/handler_test.go` | httptest: rotas, códigos, papel por rota |
| `frontend/src/lib/membros.ts` | Helpers puros: fold de nome client-side p/ filtro, label + valor da prop `status` do StatusBadge a partir de `emDia` |
| `frontend/src/lib/membros.test.ts` | Vitest dos helpers (fold com diacríticos pt-BR, filtro, labels) |
| `frontend/src/routes/(app)/membros/+layout.svelte` | Guard `roles.membros` (espelha `atendimento/+layout.svelte`) |
| `frontend/src/routes/(app)/membros/+page.svelte` | Listagem (cards: nome, StatusBadge em dia/pendente, telefone/endereço se secretario, filtro por nome) + form "Novo membro" (`PessoaPicker` + endereço + data de registro + checkbox uso de imagem) |
| `frontend/src/routes/(app)/membros/[id]/+page.svelte` | Detalhe por papel + histórico de renovações + form renovação (ano default corrente, data default hoje) + editar/excluir (só secretario visível; confirmação no excluir) |
| `frontend/e2e/membros.test.ts` | Matriz de acesso + happy-path + visibilidade por papel (ver Smoke) |
| `docs/business-rules/membros.md` | BR-MBR-001..010 promovidas do Analyst (+ índice em `docs/business-rules/README.md`) |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `backend/cmd/server/main.go` | `membrosSvc := membros.NewService(...)` + handler + `r.Mount("/membros", ...)` no grupo autenticado |
| `backend/internal/pessoas/service.go` + `service_test.go` | Gate `requireAtendimento` → `requireCatalogo` (`roles.atendimento` **ou** `roles.membros`, qualquer valor); comentário de escopo atualizado; unit tests do gate cobrem os dois papéis + negação (decisão 12 — Round 1 B1) |
| `backend/internal/admin/types.go` | `RolesPayload` ganha `Membros json.RawMessage \`json:"membros"\`` |
| `backend/internal/admin/service.go` | `validMembros`; parse + validação + checagem delegador + branch na tx do `PatchRoles` com audit |
| `backend/internal/admin/service_test.go` / `service_integration_test.go` / `handler_test.go` | Casos `membros`: valor válido/inválido, delegador sem `roles.membros` → 403, audit `roles.membros: null → secretario` |
| `frontend/src/lib/types.ts` | `Membro` (view), `Renovacao`; `roles.membros` onde o shape de roles for tipado |
| `frontend/src/lib/api.ts` | `CreateMembroPayload`, `RenovacaoPayload`, `UpdateMembroPayload` + helpers `listMembros`, `getMembro`, `createMembro`, `registrarRenovacao`, `updateMembro`, `deleteMembro` |
| `frontend/src/lib/components/UserRoleControl.svelte` + `UserRoleControl.test.ts` | Quarta linha "Membros" (`MEMBROS_OPTS`: voluntário/secretário) + `onMembrosChange`; grid 3→4 papéis (ver Riscos §7 — mobile) |
| `frontend/src/lib/components/AdminUserCard.svelte` + `AdminUserRow.svelte` | Passthrough da prop `onMembrosChange` |
| `frontend/src/routes/(app)/admin/+page.svelte` | Handler `onMembrosChange` → `PATCH roles {membros}` + caso `membros` no filtro por módulo do painel (`Filter`/`FILTERS`/`switch displayed` — Round 2 W1) |
| `frontend/src/routes/(app)/+page.svelte` | Card "Membros" no nav hub (`if u.roles?.membros`; ícone `card_membership`) |
| `frontend/src/app.html` | Ligature `card_membership` no subset Material Symbols (mesmo passo do hub — falha só visual se esquecer) |
| `frontend/e2e/users.ts` | Seeds + `Role` type + `MANUAL_ADMIN` (ver Smoke) |
| `docs/business-rules/controle-de-acesso.md` | BR-ACL-001 ganha `membros?`; seção "Módulo Membros" com BR-ACL novas dos dois papéis |
| `docs/user-personas.md` | Personas operadoras do módulo Membros (voluntário e secretário) |
| `CLAUDE.md` | Linha "Papéis" das Convenções gerais ganha `roles.membros: "voluntario" \| "secretario"` |
| `specs/ROADMAP.md` + `specs/STATE.md` | M1 sai do ROADMAP; AD nova (módulo membros: array de renovações, join com pessoas, visibilidade por campo, timezone) no fechamento |

## Dependências entre passos

(numeração do `tasks.md`)

- Passos 2–3 (service/handler) dependem do 1 (types). Passo 4 (mount) depende do 3.
- Passos 5–7 (testes backend membros) dependem do que testam (5→2, 6→2–4, 7→3).
- Passo 8 (admin roles) é independente do pacote `membros` (mexe só em `admin`); Passo 9 (testes admin) depende do 8.
- Passo 10 (types/api TS) depende do contrato fechado (1–4).
- Passos 11–12 (helpers + teste) dependem só do 10.
- Passo 13 (guard) é independente dos demais do frontend.
- Passos 14–15 (páginas) dependem de 10, 11, 13 (e reusam `PessoaPicker`, já existente).
- Passos 16–17 (UserRoleControl + wiring admin) dependem do 8 no contrato (campo `membros` no PATCH), arquivos distintos entre si.
- Passo 18 (hub + ligature) independe; fechar junto de 14 (ícone).
- Passo 19 (seeds e2e) antes do 20 (smoke). Passo 20 depende de tudo de pé (1–18).
- Passo 21 (docs de negócio) independe de código; antes do 22. Passo 22 (ROADMAP/STATE) por último.

## Paralelização

- **Backend (1–9) vs frontend (10–18):** camadas separadas; o frontend depende só do contrato, não do backend rodando. O smoke (20) precisa de tudo.
- **Backend interno:** 5, 6, 7 independentes entre si; o par admin (8–9) é paralelo ao pacote `membros` (1–7) — pacotes distintos.
- **Frontend:** 14 e 15 são arquivos distintos, paralelos após 10/11/13; 16 e 17 paralelos entre si.
- **File locks:** Passo 8 toca `admin/types.go` + `admin/service.go` (mesmo pacote, sequencial interno). Passo 17 toca 3 arquivos do fluxo admin (card/row/page) — sequencial interno.
- **Overlap cross-feature com a #8b (`af-agendamentos-atendente`):** ambas modificam `frontend/src/lib/types.ts`, `frontend/src/lib/api.ts`, `frontend/e2e/users.ts`, `specs/ROADMAP.md`, `specs/STATE.md`. **Resolvido por sequenciamento:** a #8b está suspensa (2026-07-19, B-001) — a M1 anda primeiro e a #8b faz grounding pass sobre o resultado ao retomar.

## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar.

1. **Timezone da virada de ano.** `anoCorrente` em `America/Toronto` via `time.LoadLocation` + `time/tzdata` embutido. Risco: esquecer o embed e o container de prod não ter tzdata (LoadLocation falha em runtime); ou algum caminho usar `time.Now().Year()` UTC direto e divergir na noite de 31/12. Todos os "hoje" do módulo (default de `dataRegistro`, default de `data` da renovação, validação de futuro, `anoCorrente`) devem passar pelo mesmo helper com `now` injetado. Comparações de "data futura" são **lexicais entre strings `YYYY-MM-DD`** (data do payload vs "hoje" formatado em America/Toronto) — nunca parse para `time.Time` em outra TZ (Round 1 W1). Critic: procurar caminho que escape do helper.

2. **Vazamento dos campos restritos por caminho lateral — o padrão novo é o risco novo.** `phone`/`endereco` devem sumir para `voluntario` em **todas** as respostas: list, get, 201 do create (mesmo o criador), resposta da renovação, e mensagens de erro (nunca ecoar endereço em erro). O teste unit de `toView` + integration por papel são o gate. Critic: conferir também que o frontend não guarda os campos em cache de estado acessível ao voluntario (não deve nem recebê-los).

3. **Unicidade `pessoaId` em transação** — query dentro de tx (`tx.Documents`) segue o precedente last-admin, mas o Firestore só garante serializabilidade com as leituras registradas na tx; confirmar no emulator que duas criações concorrentes de fato colidem (teste de integração com goroutines é flaky — aceitar teste sequencial: criar, tentar de novo, 409).

4. **Join com `Pessoa` na listagem** — `GetAll` com refs em lote é 1 RPC, mas com N membros grandes (centenas) o payload cresce; aceitável para o volume da associação (dezenas). Referência órfã (Pessoa sumiu) não deve ocorrer — `toView` com placeholder e sem erro. Critic: confirmar que o merge da P4 re-apontará `membros.pessoaId` (registrado lá; nada a fazer aqui além de não dificultar).

5. **`renovacoes` como array** — sem paginação nem limite; ~1 entrada/ano é minúsculo, mas validar que o append em tx relê o array do snapshot (não do cliente) para a checagem de duplicata. Ordenação por ano na resposta feita em Go.

6. **Delegador e `roles.membros`** — BR-ACL-011 vale automaticamente: delegador com `roles.membros` pode atribuí-lo (qualquer valor, incl. `secretario`). Intencional (sem exceção nova), mas explicitar no doc de controle de acesso para não parecer brecha.

7. **Densidade do `UserRoleControl` com 4 módulos** — grid atual é `repeat(3, 1fr)`; a quarta coluna aperta o mobile (achado ADM1 do audit UX). Nesta fatia: **paliativo mínimo** — `repeat(2, 1fr)` no card mobile (2×2), 4 colunas só no row desktop. O redesign de verdade (a dona projeta ≥10 módulos) é mordida própria no ROADMAP ("Reelaboração do UserRoleControl", Plataforma, 2026-07-19) — o Critic **não** deve expandir o escopo daqui; a M1 só adiciona a linha mecânica.

8. **Filtro de nome client-side** — sem busca server-side na listagem (lista pequena, já carregada). O fold JS deve casar o comportamento do `foldName` Go para não frustrar ("José" acha "jose"). Se a lista crescer muito, promove-se a busca para o backend em fatia futura.

9. **`dataRegistro` imutável por PATCH** — se a secretaria errar a data no cadastro, o caminho é excluir e recriar (aceito nesta fatia; edição de data mexeria no ano-coberto e nos bounds de renovação retroativa). Critic: confirmar que isso não é armadilha operacional inaceitável.

10. **Sequenciamento com a #8b** — resolvido em 2026-07-19: a #8b foi **suspensa** (B-001 no STATE.md), a M1 anda primeiro. O overlap de arquivos deixa de ser restrição para esta fatia; a #8b fará grounding pass sobre o código pós-M1 ao retomar.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente (pacote `membros` novo, espelha `pessoas`/`atendimento`)
- [x] Contrato de API definido antes de qualquer código
- [x] Mudança de Firestore identificada (coleção `membros` nova; chave `roles.membros` em `users`; **sem** composite index; **sem** mudança de rules)
- [x] Auth + checagem de papel antes de I/O incluídas no plano (`requireMembros`/`requireSecretario`; delegador via regras existentes do `admin`)
- [x] Mutação com audit usa batch/transaction (create/renovação = tx com leitura-decisão; patch/delete = batch)
- [x] CORS considerado — sem mudança (rotas novas sob o mesmo host)
- [x] Plano de teste cobre service (unit sem emulator), handler (httptest), integration (emulator), helpers frontend (Vitest)
- [x] Smoke e2e decidido explicitamente (aplica; matriz + happy-path + visibilidade por papel; seeds novos)
- [x] Nenhum passo modifica vários arquivos não relacionados (passos multi-arquivo declarados: 8, 17)
- [x] Oportunidades de paralelização e file locks declarados (incl. ⚠️ overlap com #8b)
- [x] Frontend: runes Svelte 5; guard novo espelha padrão; sem `onSnapshot`/store novo; defesa em profundidade nos controles de secretario
- [x] pt-BR em strings de UI e mensagens de erro retornadas
