# Architect: Catálogo central de pessoas

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

**Novo pacote `backend/internal/pessoas/`** (`types.go` + `service.go` + `handler.go` + testes), coleção top-level nova `pessoas`. A `Pessoa` é entidade de plataforma (comum a todos os módulos por design), então nasce em pacote próprio — não é estendida a partir de `atendimento`. O `atendimento` **importa** `pessoas` (uma via, sem ciclo) apenas para referenciar a coleção ao validar o vínculo na criação do Agendamento. Encaixa no padrão handler/service/types (AD-001) e espelha o `atendimento`: `InjectCallerRoles` copiado (mesmo precedente de duplicação aceita entre módulos — `parseNullableField`, `InjectCallerRoles`).

Decisões estruturais:

1. **Leitura via `apiFetch`, não `onSnapshot` (AD-038).** A busca é request/response — autocomplete dispara `GET /pessoas`. Sem JS SDK, sem store realtime, **sem mudança em `firestore.rules`**: `pessoas` é backend-only (Admin SDK ignora rules; default deny-all cobre a coleção). Mesma postura da recepção AF.

2. **Duas chaves de busca derivadas e persistidas, ambas single-field (sem composite index).**
   - **Nome** → `nameFold` (lowercase + accent-fold via `golang.org/x/text/unicode/norm` NFD + drop de runas `Mn`). Busca por **prefixo** com range query `Where(nameFold, ">=", q).Where(nameFold, "<", q+"")` — dois bounds no mesmo campo = index automático. Query normaliza a entrada com a **mesma** função `foldName`. Accent-fold porque pt-BR digita acento de forma inconsistente ("jose" deve casar "José").
   - **Telefone** → `phoneKey` (E.164 canônico, ou `""` se não-canonizável). Busca por **igualdade** `Where(phoneKey, "==", canon)` — index automático. Assimetria do Analyst: nome sugere incrementalmente (prefixo); telefone canoniza **antes** de comparar (número normalizado vs chave normalizada).

3. **Canonização soft do telefone.** Função `canonPhone(raw) (key string, ok bool)` no pacote `pessoas`: strip de não-dígitos preservando `+` líder, valida contra `e164Re` (mesmo regex `^\+[1-9]\d{7,14}$` de `almoco.normalizeContact`). Canonizável → `key`, `ok=true`; não-canonizável → `""`, `ok=false` (armazena o `phone` cru como informado, sem chave determinística — edge case do Analyst). **Diferença de semântica vs `almoco.normalizeContact` (que retorna erro):** o catálogo aceita telefone não-E.164, por isso função própria em vez de reuso. Regex duplicado com comentário apontando a origem (precedente de duplicação aceita); extrair um pacote `phone` compartilhado tocaria `almoco` — fora de escopo, questão para o Critic.

4. **`phone` do catálogo é dois campos: `phone` (cru como informado) + `phoneKey` (chave).** O que o operador digitou fica visível/exibível; a chave é derivada. Não confundir com o `phone` do `Agendamento`, que permanece string livre sem validação (BR-AF-AGD-020 intacta — a canonização vive **só** no catálogo).

5. **Integração = só a criação de Agendamento (POST).** `CreateAgendamentoPayload` ganha `pessoaId *string` opcional. Quando presente e não-vazio, `CreateAgendamento` valida a existência da `Pessoa` via `tx.Get(pessoas/{id})` **dentro da transação** já existente e grava `pessoaId` no agendamento. `name`/`phone` do agendamento continuam snapshot do módulo (o operador pode ter digitado nome diferente do catálogo — edge case). Editar o vínculo em PATCH fica fora desta fatia. Pessoa inexistente → 400.

6. **Vínculo multi-UID existe no modelo, sem write path nesta fatia.** Campo `uids []string` nasce `[]`. Vincular UID de usuário do sistema é operação admin/futura (P5); o `POST /pessoas` desta fatia (dirigido pelo operador do Atendimento) **não** popula `uids`. Sem endpoint de link agora.

7. **Componente `PessoaPicker.svelte` reutilizável** em `frontend/src/lib/components/pessoas/` (não em `atendimento/` — é peça de plataforma, futuras P2/P3 reusam). Encapsula: input de nome com busca incremental **debounced**; input de telefone canonizado client-side via `guessE164` (já existe em `phone.ts`, mesmo palpite do fluxo do almoço) antes de buscar; lista de sugestões; "criar nova" a partir do que foi digitado; emite `{ pessoaId, name, phone }` (snapshot + vínculo). **Props de valor inicial** (`initialName`/`initialPhone` ou equivalente): as superfícies consumidoras prefilam nome/telefone por query-param (`?novo=1&nome=&telefone=` — contrato dos atalhos da Recepção) e por remarcação; prefill entra como texto solto com `pessoaId` vazio (registros brownfield não têm vínculo) e o operador pode buscar/vincular a partir dele. Svelte 5 runes (`$props`/`$state`/`$derived`). Consome `api.searchPessoas*` / `api.createPessoa`.

   **Superfícies exatas desta fatia:** os **três forms de criação** — walk-in e regular em `agendamentos/+page.svelte`, walk-in inline em `recepcao/+page.svelte`. O form de **edição** de agendamento NÃO recebe picker (sem PATCH de vínculo nesta fatia); o "atalho de novo agendamento" da Recepção (`gotoNovoPrefill`) é navegação por query-param e fica como está.

8. **Permissão desta fatia: `roles.atendimento` presente (membro+).** O gate do service `pessoas` exige `roles.atendimento != nil` — a única superfície de escrita ligada agora é o Atendimento. Fatias futuras (P2 Almoço) ampliam o gate. Documentado no código como escopo deliberado.

## Contrato de API

| Método | Rota | Request | Response | Auth | Papel mínimo |
|--------|------|---------|----------|------|--------------|
| GET | `/api/v1/pessoas?nome=<q>` | — | `200` `[Pessoa]` (prefixo em `nameFold`, ordenado por nome) | Bearer | `roles.atendimento` (qualquer) |
| GET | `/api/v1/pessoas?telefone=<q>` | — | `200` `[Pessoa]` (igualdade em `phoneKey`) | Bearer | `roles.atendimento` (qualquer) |
| POST | `/api/v1/pessoas` | `{ name, phone?, nicknames? }` | `201` `Pessoa` | Bearer | `roles.atendimento` (qualquer) |
| POST | `/api/v1/atendimento/agendamentos` | + `pessoaId *string` | `201` `Agendamento` (+ `pessoaId`) | Bearer | `roles.atendimento` (qualquer) |

**Resposta `Pessoa`:** `{ id, name, phone, phoneKey, nicknames[], uids[], createdAt, createdBy, updatedAt }`. `phone`/`phoneKey` = `""` quando ausente; `nicknames`/`uids` = `[]`.

**Regras do GET `/pessoas`:**
- Exatamente **um** de `nome` / `telefone` deve vir preenchido → senão `400` ("informe nome ou telefone para buscar"). Ambos preenchidos → `400`.
- `nome`: normaliza a entrada com `foldName` e faz prefix range. `nome` só com espaços/vazio após fold → `400`. Ordenação por `name` em Go (pt-BR, `sort.Slice`).
- `telefone`: canoniza com `canonPhone`. **Não** canonizável (parcial/estranho) → `200 []` (sem sugestão determinística — edge case do Analyst), não é erro.
- Resultado sempre lista (pode ser vazia) — a UI oferece "criar nova" sobre lista vazia.

**Regras do POST `/pessoas`:**
- `name` obrigatório (trim); vazio → `400` ("nome é obrigatório").
- `phone` opcional: `canonPhone` → grava `phone` (cru, trim) + `phoneKey` (canônico ou `""`). Ausente/`""` → ambos `""`.
- `nicknames` opcional: array de strings trimadas, vazias descartadas; ausente → `[]`.
- `uids` **não** é aceito no payload desta fatia (nasce `[]`).
- **Sem checagem de unicidade** — duplicata em race é aceita (Analyst; merge é P4). Sem transação global de unicidade.
- Mutação + audit (`entityType="pessoa"`, action `"pessoa criada: <name>"`) no **mesmo** batch (AD-002). Criação simples sem leitura-decisão → `WriteBatch` basta.

**Regras do POST `/atendimento/agendamentos` (só o acréscimo):**
- `pessoaId` ausente/`""` → agendamento sem vínculo (comportamento atual preservado).
- `pessoaId` preenchido → `tx.Get(pessoas/{pessoaId})` na transação já existente do Create; inexistente → `400` ("pessoa não encontrada"). Existente → grava `pessoaId` no doc. `name`/`phone` do agendamento seguem o payload (snapshot do módulo), independentes do catálogo.
- **Ordem na transação:** o `tx.Get` da `Pessoa` vem **antes** de qualquer `tx.Create` — o client Go do Firestore exige todas as leituras antes das escritas dentro de uma transação. No caminho regular ele soma à leitura de slots já existente; no caminho walk-in (hoje write-only) ele passa a ser a primeira operação.

**Códigos:** `400` validação, `403` sem `roles.atendimento`, `404` — (não usado; pessoa inexistente no vínculo é `400` de payload, não rota), `201` criação, `200` busca.

**Sem PATCH/DELETE de `Pessoa` nesta fatia.** O contrato é só GET + POST. Os comportamentos de *edição* do Analyst ("editar nome/telefone não altera snapshots de módulo") são regra para quando a edição existir (mordida futura, junto do merge P4) — nesta fatia não há write path de edição, e o audit só conhece a action `"pessoa criada"`.

## Modelo de dados Firestore

**Coleção nova `pessoas/{autoId}`** (top-level, camelCase no wire):

| Campo | Tipo | Semântica | Index |
|---|---|---|---|
| `name` | string | Nome como cadastrado (trim). Exibição humana primeiro. | — |
| `nameFold` | string | Derivado: lowercase + accent-fold. Chave de busca por prefixo. | single-field automático (range) |
| `phone` | string | Telefone cru como informado. `""` = sem telefone. | — |
| `phoneKey` | string | Derivado: E.164 canônico, ou `""` se não-canonizável. Chave de busca por igualdade. | single-field automático (`==`) |
| `nicknames` | []string | Apelidos/nomes alternativos. `[]` = nenhum. **Armazenado, não pesquisado nesta fatia** (busca é sobre `nameFold`). | — |
| `uids` | []string | UIDs Firebase vinculados. Nasce `[]`; sem write path nesta fatia (P5). | — |
| `createdAt` | Timestamp | Escrito pelo Admin SDK (`time.Time`). | — |
| `createdBy` | string | `actorUID` (do middleware). | — |
| `updatedAt` | Timestamp | — | — |

**Sem composite index** → `firestore.indexes.json` **não** muda: ambas as buscas são single-field (prefix range em `nameFold`; igualdade em `phoneKey`), servidas por index automático — mesma lógica de AD-038 (`Where("date", ...)` sem composite).

**Sem mudança em `firestore.rules`.** `pessoas` é lido/escrito **só** pelo backend (Admin SDK bypassa rules); a leitura do SPA vai por `apiFetch`, não `onSnapshot`. O default deny-all (`match /{document=**}`) cobre a coleção. Se algum dia o SPA precisar de `onSnapshot` em `pessoas`, aí sim entra regra + AD (não é o caso).

**Coleção `agendamentos/{id}`** ganha 1 campo:

| Campo | Tipo | Semântica |
|---|---|---|
| `pessoaId` | string | `""` = sem vínculo. Referência à `Pessoa`. Docs da #8a sem o campo continuam válidos (`snapToAgendamento` tolera ausência por type-assertion). |

**Audit:** `entityType="pessoa"` reusa o shape genérico de `audit.Data` (sem index novo — os composites `(actorUid,timestamp)` e `(targetUid,timestamp)` já cobrem qualquer `entityType`).

## Smoke end-to-end (Playwright)

**Aplica?** Sim — adiciona superfície de browser nova (autocomplete de pessoa embutido no form de novo Agendamento) com interação multi-passo: digitar → sugerir → selecionar/criar → agendamento vinculado.

- **Matriz de acesso por role:** **sem rota nova** — o `PessoaPicker` é embutido nos forms de `/atendimento/agendamentos` e `/atendimento/recepcao`, que já são cobertos pela matriz de `frontend/e2e/atendimento.test.ts` (#8a). Nenhuma linha nova de guard. A permissão de `GET/POST /pessoas` (`roles.atendimento`) é a mesma já semeada; um teste de API negando `sem-role`/`almoco` pode ir no integration backend, não precisa de matriz e2e nova.

- **⚠️ Smoke da #8a precisa de reconciliação (Passo 16b):** `atendimento.test.ts` preenche nome via `page.locator('input[type="text"]').first().fill(...)` e asserta prefill com `toHaveValue` — locators que apontam para os `TextField` que o picker substitui. Trocar o mecanismo de entrada sem atualizar o smoke = quebra determinística (cenário L-001/AD-023). A reconciliação mantém as asserções de persistência e adapta só a interação de entrada.

- **Happy-path crítico** (novo arquivo `frontend/e2e/catalogo-pessoas.test.ts`), logado como **membro** (`atendimento@e2e.test`):
  1. Novo agendamento (regular ou walk-in), campo de pessoa: digita um nome inédito → **nenhuma sugestão** → aciona "criar nova" → cria `Pessoa` + agendamento vinculado; o agendamento aparece na lista.
  2. Segundo novo agendamento: digita o **mesmo nome** → **sugestão aparece** → seleciona → vincula à `Pessoa` existente (sem duplicata). Verificação de não-duplicata: contar os docs da coleção `pessoas` **direto no REST do emulador Firestore com `Bearer owner`** (mesmo mecanismo do cleanup — o backend API exigiria ID token Firebase; não usar `GET /pessoas` para o assert).
  3. Busca por **telefone**: cria pessoa com telefone; nova busca digitando o telefone (canonizado por `guessE164`) → sugere a mesma pessoa.
  - Idempotente: cleanup das coleções `pessoas` **e** `agendamentos` no emulador via `Bearer owner` (padrão dos smokes existentes; ver `clearAllEventos` como referência).

- **Seed novo?** **Reusa seed existente.** `atendimento@e2e.test` (membro) já existe em `frontend/e2e/users.ts`. As pessoas do teste são criadas pelo próprio happy-path (self-contained) — sem seed de `Pessoa` no `global-setup`.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `backend/internal/pessoas/types.go` | `Pessoa`, `CreatePessoaPayload`, `HTTPError` (cópia local do padrão) |
| `backend/internal/pessoas/service.go` | `Service`, `NewService`, `CreatePessoa`, `SearchByNome`, `SearchByTelefone`, `CallerRoles`, gate `requireAtendimento`, `foldName`, `canonPhone`, helpers `snapToPessoa`/`pessoaData` |
| `backend/internal/pessoas/handler.go` | `Handler`, `Router`, `InjectCallerRoles` (cópia), rotas GET/POST `/pessoas` |
| `backend/internal/pessoas/service_test.go` | Unit sem emulator: gate 403 (`nil` client), `foldName` (acentos/caixa), `canonPhone` (canonizável/não), validação de payload |
| `backend/internal/pessoas/pessoas_integration_test.go` | Emulator: create + audit na mesma tx; busca por prefixo de nome (fold); busca por telefone (igualdade de `phoneKey`); telefone não-canonizável não vira chave |
| `backend/internal/pessoas/handler_test.go` | httptest: rotas GET (um-de-dois params, 400), POST |
| `frontend/src/lib/debounce.ts` | Util de debounce genérico para a busca incremental (não existe hoje) |
| `frontend/src/lib/components/pessoas/PessoaPicker.svelte` | Autocomplete reutilizável nome/telefone + criar nova; emite `{ pessoaId, name, phone }` |
| `frontend/src/lib/components/pessoas/PessoaPicker.test.ts` | Vitest do picker (debounce, sugestão, criar-nova, emissão) |
| `frontend/e2e/catalogo-pessoas.test.ts` | Smoke e2e (happy-path acima) |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `backend/cmd/server/main.go` | `pessoasSvc := pessoas.NewService(...)` + `pessoasHandler` + `r.Mount("/pessoas", pessoasHandler.Router())` dentro do grupo `authMW` |
| `backend/internal/atendimento/types.go` | `Agendamento` ganha `PessoaID string \`json:"pessoaId"\``; `CreateAgendamentoPayload` ganha `PessoaID *string` |
| `backend/internal/atendimento/service.go` | `CreateAgendamento`: valida `pessoas/{pessoaId}` via `tx.Get` (import `pessoas.Collection`) quando `pessoaId` preenchido → 400 se inexistente; `snapToAgendamento`/`agendamentoData` incluem `pessoaId` |
| `backend/internal/atendimento/service_test.go` | Unit: `pessoaId` vazio = no-op (sem I/O) |
| `backend/internal/atendimento/agendamento_integration_test.go` | Emulator: create com `pessoaId` válido (vincula) e inválido (400) |
| `backend/internal/atendimento/handler_test.go` | httptest: payload com `pessoaId` passa direto |
| `frontend/src/lib/types.ts` | `Pessoa`; `pessoaId?` em `Agendamento` |
| `frontend/src/lib/api.ts` | `CreatePessoaPayload` + `pessoaId?` em `CreateAgendamentoPayload` (payloads vivem em `api.ts` — ver `CreateAgendamentoPayload` em `api.ts:162`); `searchPessoasByNome(q)`, `searchPessoasByTelefone(q)`, `createPessoa(payload)` |
| `frontend/src/routes/(app)/atendimento/agendamentos/+page.svelte` | `PessoaPicker` nos dois forms de **criação** (walk-in + regular); edição fica sem picker; prefill por query-param preservado via props de valor inicial; `pessoaId` no submit |
| `frontend/src/routes/(app)/atendimento/recepcao/+page.svelte` | `PessoaPicker` no form inline de **walk-in** (o atalho `gotoNovoPrefill` é navegação, fica como está) |
| `frontend/e2e/atendimento.test.ts` | Reconciliar locators/fluxo do smoke #8a com o picker (Passo 16b — L-001/AD-023) |
| `frontend/src/app.html` | Ligatures `person_search` + `person_add` no subset Material Symbols |
| `docs/business-rules/atendimento-fraterno/agendamentos.md` + `docs/journeys-reservador-af.yaml` + `docs/design.md` | BR-AF-AGD-021 reescrita (autocomplete servido pelo catálogo; entidade `Pessoa` existe) + journeys retargetadas de `/contatos/lookup` + nota de supersede em D34/L766 do design.md (Passo 18b) |
| `specs/ROADMAP.md` + `specs/STATE.md` | P1 sai como concluída; AD nova (pacote/coleção `pessoas`, inversão de AGD-021, integração com Agendamento) no fechamento |

*(Fora da fatia: chip "vinculado ao catálogo" no `AgendamentoCard` — cosmético, sem passo em tasks.md; a dona pede depois se quiser.)*

## Dependências entre passos

(numeração do `tasks.md`)

- Passos 2-3 (service/handler `pessoas`) dependem do Passo 1 (types `pessoas`).
- Passo 4 (mount) depende do 3 (handler existe).
- Passos 5-7 (testes backend `pessoas`) dependem do que testam (5→2, 6→2-4, 7→3).
- Passo 8 (integração no `atendimento`: types+service) depende do Passo 1 **e** de `pessoas.Collection` existir (Passo 1). Passos 9-10 (testes `atendimento`) dependem do 8.
- Passo 11 (types/api TS) depende do contrato fechado (Passos 1-4 e 8 implementados).
- Passo 12 (`debounce.ts`) é independente (util puro) — pode vir a qualquer momento antes do 13.
- Passo 13 (`PessoaPicker`) depende de 11 + 12. Passo 14 (teste do picker) depende de 13.
- Passos 15-16 (forms de agendamentos/recepção) dependem de 13 (importam o picker) e de 11.
- Passo 17 (subset `app.html`) independe, mas deve fechar junto de 13 (senão ícone não renderiza — falha só visual).
- Passo 16b (reconciliação de `atendimento.test.ts`) depende de 15-16 (os forms mudaram) e roda junto do 18 (mesma sessão de e2e).
- Passo 18 (smoke e2e) depende de 15-16 **e** do backend (1-8) de pé.
- Passo 18b (docs business-rules/journeys/design.md) independe de código; antes do 19.
- Passo 19 (docs ROADMAP/STATE) por último.

## Paralelização

- **Backend vs frontend:** Passos 1-10 (backend) e 11-17 (frontend) são camadas separadas; o frontend só depende do **contrato** (types), não de o backend estar rodando — TS pode ser escrito em paralelo assim que o contrato fecha (após Passo 8). O smoke (18) precisa de tudo de pé.
- **Testes backend:** Passos 5, 6, 7 (arquivos distintos) são independentes entre si. Passos 9, 10 idem.
- **Frontend:** Passos 15 e 16 são arquivos distintos e podem ser paralelos **após** o 13; ambos importam o `PessoaPicker`, então as props do picker (13) precisam estar decididas antes.
- **File locks:**
  - Passos 2 e 3 tocam ambos arquivos distintos (`service.go`/`handler.go`) — ok paralelo, mas 3 usa símbolos de 2.
  - Passo 8 toca `atendimento/types.go` **e** `atendimento/service.go` — sequencial internamente.
  - **⚠️ Overlap cross-feature com #8b** (`af-agendamentos-atendente`, também `ready`): Passos 8, 15, 16 e 19, mais `frontend/src/lib/types.ts`/`api.ts`, tocam **exatamente** os mesmos arquivos que a #8b modifica. Ver Riscos — implementação **não** deve rodar em paralelo com a #8b nesses arquivos.

## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar.

1. **⚠️ Overlap de arquivos com a #8b (`af-agendamentos-atendente`) — sequenciamento.** Ambas as specs estão `ready` (nenhuma implementada) e editam os **mesmos** arquivos: `atendimento/types.go` (`Agendamento` + `CreateAgendamentoPayload`), `atendimento/service.go` (`CreateAgendamento`, `snapToAgendamento`, `agendamentoData`), `atendimento/handler_test.go`, `atendimento/agendamento_integration_test.go`, `frontend/.../agendamentos/+page.svelte`, `frontend/.../recepcao/+page.svelte`, `frontend/src/lib/{types,api}.ts`, `frontend/e2e/users.ts` (a #8b acrescenta seed; P1 não), `ROADMAP.md`/`STATE.md`. As mudanças são **aditivas e ortogonais** (P1 adiciona `pessoaId`; #8b adiciona `isEmergency`/voluntários/trava), o merge é mecânico — mas **não pode ser cego**. **Recomendação:** implementar as duas **em série, não em paralelo**, e a segunda a entrar faz rebase consciente sobre a primeira nesses arquivos. Ordem sugerida (a confirmar pela dona): **#8b primeiro** (mordida natural do Atendimento, superfície maior sobre o Agendamento), P1 rebasa em cima; ou o inverso, desde que sequencial. Este plano foi desenhado contra o **estado atual** do código (sem #8b) — se a #8b entrar antes, os Passos 8/15/16 rebasam sobre os campos dela.

2. **Ordenação/index da busca por nome (prefix range).** `Where(nameFold,">=",q).Where(nameFold,"<",q+"")` é dois bounds no mesmo campo (single-field, index automático). Confirmar que o emulador serve isso sem pedir composite. A ordenação de resultado é feita em Go (`sort.Slice` por `name` pt-BR) — não confiar na ordem do Firestore. Verificar comportamento de `q` vazio pós-fold (deve dar 400, não varrer a coleção inteira).

3. **`foldName` — profundidade do accent-fold.** NFD + drop de `Mn` cobre acentos latinos comuns (á→a, ç→c? — atenção: cedilha é `ç`, cujo fold vira `c` só se decompuser; `ç` **não** decompõe em NFD para c+cedilha em todos os casos — validar `ç`, `ã`, `õ`, `é`, `ü` explicitamente no unit test). Se algum não foldar como esperado, a busca por prefixo perde recall silenciosamente. Test de fold é obrigatório e deve cobrir os diacríticos pt-BR.

4. **`canonPhone` vs `guessE164` — consistência backend/frontend.** O frontend canoniza com `guessE164` (adivinha DDI +55/+1) **antes** de enviar; o backend `canonPhone` faz strip + valida `e164Re` sem adivinhar DDI. Se o usuário digita um número local sem DDI, o `guessE164` adiciona o país e o backend aceita a chave resultante — mas se o frontend enviar cru (sem passar pelo guess), o backend não adivinha e a chave pode divergir da usada na criação. **Regra:** a busca e a criação no `PessoaPicker` **sempre** passam o telefone por `guessE164` antes de mandar, para que chave-de-criação e chave-de-busca coincidam. Critic: confirmar que os dois caminhos (criar / buscar) usam o mesmo pré-processamento.

5. **Duplicata de identidade em race** (dois operadores criam a "mesma" pessoa) — **aceita** nesta fatia (Analyst; merge é P4). Sem transação global de unicidade. Confirmar que nada no código assume `phoneKey`/`nameFold` únicos.

6. **`phoneKey` vazio como valor de busca.** Duas pessoas sem telefone teriam `phoneKey=""`. A busca por telefone **só** dispara com entrada canonizável (senão retorna `[]` sem query), então nunca consulta `phoneKey==""` — mas confirmar que o handler curto-circuita antes de emitir `Where(phoneKey,"==","")` (que casaria todos os sem-telefone).

7. **Snapshot vs catálogo no Agendamento.** O agendamento guarda `name`/`phone` do que foi digitado **e** `pessoaId`. Editar a `Pessoa` depois não altera o snapshot (Analyst edge case). Como não há PATCH de `pessoaId` nesta fatia, não há caminho de "desvincular" um agendamento — aceito (fora de escopo). Critic: confirmar que isso não trava um fluxo esperado da Recepção.

8. **Permissão `roles.atendimento` no `pessoas`** — a coleção é "de plataforma" mas o gate desta fatia é específico do Atendimento. Quando a P2 (Almoço) ligar, o gate precisa ampliar para `roles.almoco` também. Deixar isso claro no comentário do `requireAtendimento` para não virar barreira surpresa. Critic: o nome do helper deve sinalizar que é escopo-de-fatia, não regra permanente do módulo.

9. **`nicknames` armazenado mas não pesquisado.** O modelo aceita apelidos, mas a busca é só sobre `nameFold`. Alguém pode esperar que digitar um apelido sugira a pessoa — **não** nesta fatia. Registrado como não-objetivo implícito; confirmar que a UI não promete busca por apelido.

10. **Extrair pacote `phone` compartilhado?** `canonPhone` (soft) e `almoco.normalizeContact` (hard) compartilham o regex `e164Re` e a lógica de strip. Duplicar segue o precedente do projeto; extrair um pacote `internal/phone` reduziria drift mas tocaria `almoco` (fora de escopo). Decisão: **duplicar com comentário** apontando a origem; Critic decide se vale o refactor agora.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente (pacote `pessoas` novo, espelha `atendimento`)
- [x] Contrato de API definido antes de qualquer código
- [x] Mudança de Firestore identificada (coleção `pessoas` nova; campo `pessoaId` em `agendamentos`; **sem** composite index; **sem** mudança de rules — Admin SDK only)
- [x] Auth + checagem de role antes de I/O incluídas no plano (`requireAtendimento` no `pessoas`; validação de vínculo dentro da tx do Create)
- [x] Mutação com audit usa batch/transaction (create de `Pessoa` = `WriteBatch` mutação+audit; vínculo entra na tx já existente do Agendamento)
- [x] CORS considerado — sem mudança de origin (rota nova sob o mesmo host)
- [x] Plano de teste cobre service (sem emulator: gate, `foldName`, `canonPhone`, validação), handler (httptest), integration (emulator: busca + audit)
- [x] Smoke e2e decidido explicitamente (aplica; escopo fixado — happy-path criar/sugerir/vincular + busca por telefone)
- [x] Nenhum passo modifica vários arquivos não relacionados (Passo 8 toca types+service do `atendimento` — relacionados; declarado)
- [x] Oportunidades de paralelização e file locks declarados (incl. ⚠️ overlap cross-feature com #8b)
- [x] Frontend: `PessoaPicker` com runes Svelte 5; sem rota/guard novo; sem `onSnapshot`/store; sem mudança de logout
- [x] pt-BR em mensagens de erro retornadas
