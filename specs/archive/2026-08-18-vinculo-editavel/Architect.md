# Architect: Vínculo editável (P10)

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Nenhum pacote novo, nenhuma rota nova, nenhuma coleção nova. A mordida é feita de
**cinco decisões**, todas dentro de write paths que já existem.

### 1. `pessoaId` ganha semântica de três estados no PATCH (`json.RawMessage`, AD-003)

O conflito central do Analyst é entre dois comportamentos que hoje o mesmo valor
`""` teria de expressar: *"não mexi no vínculo"* (edge case "PATCH que não mexe no
vínculo → vínculo preservado") e *"desvincula"* (adoção reversa). Com
`PessoaID string` num payload full-array-replace, os dois são indistinguíveis —
omitir o campo zeraria o vínculo de toda edição de itens feita pelo caixa.

A saída é a que o repo já usa em `atendimento`, `membros`, `admin` e `pessoas`:
`json.RawMessage` por campo (backend-go.md §7 / AD-003).

| Wire | `ReservaPayload.PessoaID` (POST e PATCH) | `UpdateAgendamentoPayload.PessoaID` |
|---|---|---|
| chave ausente | POST: sem vínculo · PATCH: **no-op**, preserva o atual | **no-op** |
| `null` | POST: sem vínculo · PATCH: **desvincula** | **400** — `pessoaId` é obrigatório (P7) |
| `""` | idem `null` | idem `null` (400) |
| `"<id>"` | valida + resolve cadeia + grava | valida + resolve cadeia + grava |

`almoco` passa a ter o seu próprio `parseNullableField` — é o **quinto** clone do
helper (o comentário em `atendimento/service.go:223` diz "almoco não usa
RawMessage" e fica obsoleto; corrigir no mesmo passo). Extrair um pacote comum
tocaria quatro módulos e está fora desta mordida (mesmo precedente de duplicação
aceita de `pessoaIdentity`/`orfaoPlaceholder`/`e164Re`).

**O campo é compartilhado entre POST e PATCH** (`ReservaPayload` serve os dois).
Isso é seguro porque a leitura do RawMessage na criação colapsa ausente/`null`/`""`
no mesmo `""` que ela já produzia — nenhuma mudança de comportamento no POST.

### 2. Tombstone resolve para a canônica na escrita, em vez de ser rejeitado

Hoje os quatro write paths que validam `pessoaId` fazem um `tx.Get` de existência
e **rejeitam** tombstone com 400 (`pessoas.MergedIntoFromSnap`, D16). O Analyst
inverte isso para os caminhos desta mordida: *"Tombstone nunca é gravado… resolve
para a canônica antes da gravação"*.

A travessia já tem dono único e é agnóstica ao modo de leitura:
`pessoas.ResolveChain(get, id)` recebe um `get func(id string) (*firestore.DocumentSnapshot, error)`
([pessoas/service.go:562-565](../../backend/internal/pessoas/service.go#L562-L565)) — **não**
`tx.Get` diretamente, que recebe `*firestore.DocumentRef`. Os dois services passam uma
closure sobre `s.fs.Collection(pessoas.Collection).Doc(id)` e a chamam **no bloco de
leituras** da transação (até `MaxMergeHops`=5 gets, todos antes de qualquer escrita),
mapeando os sentinelas para o próprio `HTTPError` do módulo:

- `ErrPessoaNaoEncontrada` → 400 `"pessoa não encontrada"` (mesma mensagem do
  caminho atual de criação)
- `ErrCadeiaCorrompida` → 500 `"cadeia de mesclagem corrompida"` (mesmo mapeamento
  de `GetPessoaByID`)

O que é gravado é o `canonicalID` devolvido, nunca o id pedido.

**Assimetria deliberada e declarada:** `CreateReserva`, `SplitReserva` e
`CreateAgendamento` continuam **rejeitando** tombstone (D16 intacto). O Delta só
revoga D7; D16 não está na lista de REMOVIDO. Na criação o id vem de um picker que
acabou de buscar (tombstone ali é sinal de corrida, e avisar é melhor que absorver
em silêncio); na edição o id pode vir de uma reserva antiga cuja Pessoa foi mesclada
depois — rejeitar seria transformar "conserta o vínculo" em beco sem saída. Risco
§1 registra a inconsistência para o Critic.

### 3. O aviso de duplicidade no evento vira condicional à **mudança** do vínculo

`CreateReserva` já emite o 409 *soft* `"já existe uma reserva vinculada a esta
pessoa neste evento"`, dispensável por `force`, **antes** das checagens de
nome/contato (R2-B1 — o picker copia nome/telefone da Pessoa e o 409 errado
apareceria primeiro). `UpdateReserva` replica exatamente isso, com duas diferenças:

- **só dispara quando o `pessoaId` resultante difere do gravado** e é não-vazio
  (Q3: "só dispara quando o `pessoaId` de fato muda") — reeditar itens de uma
  reserva vinculada não pode pedir confirmação;
- **exclui a própria reserva** do laço, como as checagens de nome/contato do
  `UpdateReserva` já fazem (`rs.Ref.ID == reservaID → continue`).

`SplitReserva` continua isenta (`BR-ALM-RSV-028`).

### 4. Agendamento: dois caminhos explícitos, dois recursos distintos

Q1 pede que nunca seja ambíguo se o operador está *corrigindo a Pessoa* ou
*trocando de Pessoa*. Isso cai naturalmente em duas superfícies porque são dois
recursos:

- **Correção inline** (nome/telefone) → `PATCH /pessoas/{id}` da P9, com botão e
  snackbar próprios dentro do bloco de identidade, **persistida na hora**. Zero
  código novo de backend — a recanonização de `nameFold`/`phoneKey` já é dele.
- **Troca de Pessoa** → campo do agendamento; a ação "Trocar pessoa" abre o
  `PessoaPicker` e só altera o payload pendente, persistido no "Salvar" do
  formulário junto com data/slot/status.

A assimetria (uma salva na hora, a outra no submit) é intencional e é o que torna
os dois caminhos legíveis: cada botão grava exatamente o recurso que o seu bloco
representa. Combiná-los num submit único encadearia duas escritas não-atômicas em
recursos diferentes — se a segunda falhasse, a primeira já teria persistido, com a
UI dizendo "erro".

Depois de uma troca, a resposta do PATCH precisa trazer `name`/`phone` da Pessoa
**nova** — são campos derivados por join (`atendimento/types.go:72-73`), e o join
de hoje roda sobre o `pessoaId` pré-patch. O service re-resolve a identidade
após aplicar o campo, ainda dentro do bloco de leituras.

**Troca para a mesma Pessoa é no-op sem ruído no audit:** o predicado
`pessoaTrocada = pessoaPresent && canonicalID != ag.PessoaID` governa só a menção
no `detalheEdicao`. O PATCH continua gravando doc + audit como qualquer outro
PATCH (não existe early-return em `UpdateAgendamento` hoje, e criar um mudaria o
comportamento de todos os outros campos) — o que a edge case do Analyst proíbe é
audit dizendo "pessoa alterada" quando nada mudou.

### 5. Frontend: um componente de vínculo para as duas superfícies do Almoço

`ReservaCard` só ganha um `StatusBadge` derivado de `pessoaId !== ""` (Q2: custo
zero, nenhuma leitura nova na listagem). Já a **superfície de edição** resolve
identidade de verdade, e existe em dois lugares — a página
`/almoco/eventos/[id]/reservas/[reservaId]` (mobile-first) e a linha expandida do
Caixa (desktop, Q9). Um componente único, `VinculoPessoaControl.svelte`, serve os
dois: recebe `pessoaId` bindable, resolve a identidade por `api.getPessoa` e expõe
trocar / desvincular / vincular. Guarda dupla contra divergência silenciosa entre
balcão e tela de edição — o mesmo raciocínio do helper compartilhado de
`pessoasAcesso.ts` (frontend-svelte.md §1).

Duas decisões dentro do componente:

- **O `PessoaPicker` não é ligado ao `name`/`contact` da reserva.** O picker
  reescreve os campos que recebe ao selecionar uma sugestão, e Q5 diz que trocar o
  vínculo **não** sobrescreve o snapshot da reserva. O componente dá ao picker um
  par de campos de rascunho próprios, pré-preenchidos com o snapshot atual (para
  que "Criar '<nome>'" na adoção de órfã funcione num clique) e descartados ao
  fechar. Só `pessoaId` sai do picker para o formulário.
- **A decisão do que mandar no PATCH é uma função pura em `$lib/vinculo.ts`**
  (`patchPessoaId(original, atual)` → `undefined` | `null` | `string`), não um
  ternário duplicado nas duas telas. Coverage do Vitest só enxerga `src/lib/**`
  (testing.md §6): lógica que mora em `.svelte` é lógica não testada.

### O que explicitamente NÃO muda

`SplitReserva`/`SplitSide`, o comportamento do `PessoaPicker` no fluxo do Almoço
(digitar desvincula — decisão da dona), `requireCatalogo` (nenhum gate novo:
`roles.almoco` e `roles.atendimento` já o satisfazem, então quem edita o registro
já pode ler e corrigir a Pessoa), o snapshot `name`/`contact` da reserva, e a
obrigatoriedade do vínculo no Almoço — que é a P11.

## Contrato de API

**Nenhuma rota nova.** Três rotas existentes mudam de contrato (duas no corpo, uma
só de consumo) e uma é reusada sem mudança.

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| PATCH | `/api/v1/almoco/eventos/{id}/reservas/{reservaId}` | `ReservaPayload` — **`pessoaId` passa a ser aceito**: ausente=no-op, `null`/`""`=desvincula, `"<id>"`=vincula/troca. `force` já existente dispensa o 409 *soft* | `Reserva` (200) | Bearer | `roles.almoco` (qualquer valor) |
| POST | `/api/v1/almoco/eventos/{id}/reservas` | `ReservaPayload` — `pessoaId` muda de tipo no Go (`string` → `json.RawMessage`), **sem mudança de comportamento no wire** | `Reserva` (201) | Bearer | `roles.almoco` |
| PATCH | `/api/v1/atendimento/agendamentos/{id}` | `UpdateAgendamentoPayload` — **ganha `pessoaId`**: ausente=no-op, `null`/`""`=**400**, `"<id>"`=troca | `Agendamento` (200) com `name`/`phone` já da Pessoa nova | Bearer | `roles.atendimento` + gate de trava (`BR-AF-AGD-013`) |
| GET | `/api/v1/pessoas/{id}` | — | `PessoaDetail` | Bearer | `requireCatalogo` (`BR-ACL-018`) |
| PATCH | `/api/v1/pessoas/{id}` | `UpdatePessoaPayload` (P9, inalterado) | `PessoaDetail` | Bearer | `requireCatalogo` |

As duas últimas são **consumo novo de contrato existente** (a correção inline e a
resolução de identidade na superfície de edição). Nenhuma linha de backend nova
para elas.

### Status codes novos ou realocados

| Situação | Status | Mensagem (pt-BR) | Onde |
|---|---|---|---|
| `pessoaId` enviado não existe (ou cadeia com elo quebrado) | 400 | `pessoa não encontrada` | ambos os PATCH |
| cadeia de mesclagem circular / > `MaxMergeHops` | 500 | `cadeia de mesclagem corrompida` | ambos os PATCH |
| `pessoaId` com JSON inválido (ex.: número) | 400 | `valor inválido para pessoaId` | ambos os PATCH |
| tentativa de remover o vínculo do agendamento (`null`/`""`) | 400 | `pessoa é obrigatória` | PATCH agendamento |
| troca aponta para Pessoa que já tem reserva no evento | 409 | `já existe uma reserva vinculada a esta pessoa neste evento` | PATCH reserva, só sem `force` e só quando o id muda |
| agendamento travado, ator ≠ voluntário efetivo | 403 | `atendimento travado — apenas <nome> pode editá-lo` | já existente; passa a cobrir a troca |

Duas mensagens são **reusadas literalmente** dos caminhos de criação
(`pessoa não encontrada`, `já existe uma reserva vinculada a esta pessoa neste
evento`) — a segunda é comparada por igualdade de string no Caixa
(`MOTIVO_PESSOA_DUPLICADA`, [caixa/+page.svelte:563](../../frontend/src/routes/(app)/almoco/caixa/+page.svelte#L563)) para decidir qual 409 ganha override. Mudar o texto de
um lado sem o outro quebra o override em silêncio.

## Modelo de dados Firestore

**Sem mudança no schema.** Os dois campos que esta mordida torna mutáveis já
existem e já são persistidos:

| Coleção | Campo | Tipo | Situação |
|---|---|---|---|
| `eventos/{id}/reservas/{reservaId}` | `pessoaId` | `string` (`""` = sem vínculo) | já persistido por `reservaData()`; passa de imutável-via-PATCH a mutável |
| `agendamentos/{id}` | `pessoaId` | `string` (nunca `""` pós-P7) | já persistido por `agendamentoData()`; passa a ser alterável |
| `pessoas/{id}` | `name`/`nameFold`/`phone`/`phoneKey` | `string` | escrita pelo `PATCH /pessoas/{id}` da P9, sem mudança |

**Sem index secundário novo.** A checagem de duplicidade no evento varre as
reservas do evento com o `tx.Documents(...).GetAll()` que `UpdateReserva` já
executa para a unicidade de nome/contato — nenhuma query nova, nenhum `Where` novo.
A resolução de cadeia é `Doc().Get()` por id.

**Sem mudança em `firestore.rules`.** Não há coleção nova nem leitura nova pelo JS
SDK: o SPA lê a identidade da Pessoa pelo backend (`GET /pessoas/{id}` via
`apiFetch`), nunca por `onSnapshot`. A regra de `eventos/{id}/reservas` já
entrega o documento inteiro ao Caixa (`roles.almoco != null`), e `pessoaId` já vem
nele — o mapeador `realtime/reservas.ts:115` já o lê.

**Sem mudança em `firestore.indexes.json`.**

## Smoke end-to-end (Playwright)

**Aplica? Sim** — a mordida inteira é superfície de browser com mutação
(controles novos em duas telas de edição + um bloco de identidade no formulário de
agendamento), e `unit + svelte-check + build` não renderizam form nem disparam
submit (L-001 / AD-023).

Arquivo único: `frontend/e2e/vinculo-editavel.test.ts`.

### Matriz de acesso por role

As rotas tocadas já existem e já têm guarda; a matriz existe para provar que os
**controles novos** não alargam nem estreitam acesso.

| Rota | `almoco` | `atendimento` | `atendente` | `sem-role` |
|------|----------|---------------|-------------|------------|
| `/almoco/eventos/[id]/reservas/[reservaId]` (bloco de vínculo visível) | acessa | redireciona | redireciona | redireciona (`/espera`) |
| `/almoco/caixa` (controle de vínculo na linha expandida) | acessa | redireciona | redireciona | redireciona |
| `/atendimento/agendamentos` (bloco de identidade no form de edição) | redireciona | acessa | acessa | redireciona |

A matriz é asserção de guarda (URL), barata; os dois happy-paths abaixo é que
carregam o valor.

### Happy-paths críticos

1. **Adoção + troca de vínculo na reserva** (role `almoco`): criar evento + reserva
   **sem** `pessoaId` → listagem mostra o card **sem** indicador → abrir a edição →
   vincular a uma Pessoa criada pelo teste → salvar → voltar à listagem e asserir
   que o card **agora** tem o indicador → reabrir a edição e asserir que a
   identidade resolvida (nome da Pessoa) aparece. Esse último passo é o que separa
   "gravou o campo" de "gravou o campo certo": um `pessoaId` gravado com o id
   errado passaria no indicador e falharia aqui.
2. **Correção inline da Pessoa a partir do agendamento** (role `atendimento`):
   criar Pessoa + agendamento pela UI → abrir a edição → corrigir o **nome** no
   bloco de identidade → salvar a correção → asserir que o **card do agendamento**
   passa a mostrar o nome novo (o `name` é join vivo; se a correção tivesse ido
   para o lugar errado, o card continuaria com o nome antigo).

Um terceiro cenário — trocar a Pessoa do agendamento — fica coberto por integration
test de backend, não por e2e: o valor marginal no browser é baixo e o custo de
mais um fluxo multi-passo na suíte não é.

### Seed novo?

**Reusa seed existente** (`almoco` e `atendimento` já em `e2e/users.ts`). As
Pessoas de trabalho são criadas pelo próprio teste, com sufixo único por execução.

⚠️ **Contrato de fixture obrigatório neste arquivo** (mesmo de
`catalogo-pessoas-crud.test.ts`, que já documenta a armadilha):

- **Nunca** `clearCollection` cru em `pessoas` — apagar a coleção orfaniza
  `users/{uid}.pessoaId` de **todos** os fixtures e derruba os outros arquivos da
  suíte. Usar `clearNonFixturePessoas` de `e2e/global-setup.ts`.
- Nunca editar/vincular uma Pessoa cujo id comece com `pessoa-` (prefixo de
  fixture) — mutação nela é permanente pelo resto da execução (`retries: 0` e sem
  re-seed entre arquivos).
- `eventos` e `agendamentos` podem ser limpos com o padrão `Bearer owner` já usado
  em `reservas.test.ts` / `atendimento.test.ts`.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/src/lib/vinculo.ts` | `patchPessoaId(original, atual)` — decide `undefined` (omitir) / `null` (desvincular) / `string` (vincular ou trocar). Função pura, dona única da semântica de três estados no lado do cliente; consumida pela página de reserva, pelo Caixa e pelo formulário de agendamento |
| `frontend/src/lib/vinculo.test.ts` | Vitest da matriz de três estados, incluindo `original === atual` → `undefined` e `atual === ""` com `original === ""` → `undefined` (não mandar `null` para quem já é órfã) |
| `frontend/src/lib/components/pessoas/VinculoPessoaControl.svelte` | Bloco de vínculo compartilhado pelas duas superfícies de edição de reserva: resolve a identidade por `api.getPessoa`, mostra nome/telefone (ou o placeholder de identidade ausente) e expõe vincular / trocar / desvincular. `pessoaId` bindable; **não** toca `name`/`contact` da reserva |
| `frontend/src/lib/components/pessoas/VinculoPessoaControl.test.ts` | Vitest do componente: estado órfão, vinculado, Pessoa apagada (placeholder), e emissão de `pessoaId` ao selecionar/desvincular |
| `backend/internal/almoco/reserva_vinculo_integration_test.go` | Integration da troca/adoção/desvínculo na reserva: preservação por omissão, 400 sem gravar nada, tombstone → canônica, 409 *soft* + `force`, audit no mesmo commit. Arquivo próprio para não inflar mais o `reserva_integration_test.go` (1434 linhas) |
| `backend/internal/atendimento/agendamento_vinculo_integration_test.go` | Integration da troca no agendamento: `name`/`phone` da resposta vindos da Pessoa nova, remoção rejeitada, tombstone → canônica, trava barrando a troca, no-op sem menção no audit |
| `frontend/e2e/vinculo-editavel.test.ts` | Smoke Playwright — matriz de guarda + os dois happy-paths da seção anterior |

## Arquivos a modificar

### Backend

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/almoco/reserva_types.go` | `ReservaPayload.PessoaID`: `string` → `json.RawMessage`. Reescrever o comentário do campo (:101-103) e o de `Reserva.PessoaID` (:70) — os dois dizem "imutável via PATCH" |
| `backend/internal/almoco/reserva_service.go` | (a) `parseNullableField` local (AD-003); (b) `CreateReserva` lê o novo tipo colapsando ausente/`null`/`""` em `""`; (c) `UpdateReserva` resolve cadeia + grava `pessoaId` + emite o 409 *soft* condicional à mudança; remover o `PessoaID: old.PessoaID // imutável via PATCH (D7)` (:1146); mencionar a troca no `detalhe` do audit |
| `backend/internal/atendimento/types.go` | `UpdateAgendamentoPayload` ganha `PessoaID json.RawMessage`, documentando que `null`/`""` é 400 (P7) e não limpeza — a exceção entre os campos RawMessage deste struct |
| `backend/internal/atendimento/service.go` | (a) `UpdateAgendamento` parseia/valida `pessoaId` **antes** da transação (remoção → 400 pré-I/O); (b) resolve a cadeia e re-resolve `name`/`phone` da Pessoa nova no bloco de leituras; (c) `detalheEdicao` ganha a menção da troca, condicionada a `pessoaTrocada`; (d) corrigir o comentário obsoleto de `parseNullableField` (:223, "almoco não usa RawMessage") |
| `backend/internal/almoco/reserva_service_test.go` | Testes sem emulator do parse/validação pré-I/O (nil client) |
| `backend/internal/atendimento/service_test.go` | Idem: `pessoaId: null` → 400 antes de qualquer I/O; JSON inválido → 400 |
| `backend/internal/almoco/reserva_integration_test.go` | Passo 1b: converter 7 literais `PessoaID:` de `ReservaPayload` para `json.RawMessage`. Passo 12: o teste de D7 (`PATCH com pessoaId preenchido → campo preservado`) muda de sentido — preservação por **omissão** continua; preservação apesar de valor **enviado** deixa de valer (Delta §REMOVIDO) |
| `backend/internal/almoco/split_integration_test.go` | Passo 1b: converter os literais de `ReservaPayload` em `:774` e `:818`. **Não tocar** nos `SplitSide.PessoaID` do mesmo arquivo — continuam `string` |
| `backend/internal/pessoasmerge/merge_integration_test.go` | Passo 1b: converter o literal de `ReservaPayload` em `:244`. **Pacote diferente** — a troca de tipo atravessa a fronteira do `almoco` |

### Frontend

| Arquivo | Mudança |
|---------|---------|
| `frontend/src/lib/api.ts` | `ReservaPayload.pessoaId?: string \| null` (ausente/`null` documentados); `UpdateAgendamentoPayload` ganha `pessoaId?: string \| null` — o `\| null` espelha o que o wire aceita (e 400a), não o que o cliente deve produzir; quem impede o `null` de sair do browser é o guard do passo 23, não o tipo |
| `frontend/src/lib/types.ts` | Comentário de `Reserva.pessoaId` (:164) deixa de dizer "imutável via PATCH" |
| `frontend/src/lib/components/reservaCard.ts` | `ReservaCardData` ganha `vinculada: boolean` derivado de `r.pessoaId !== ""` |
| `frontend/src/lib/components/ReservaCard.svelte` | `StatusBadge` de vínculo quando `data.vinculada` (Q2 — nada quando órfã) |
| `frontend/src/app.html` | Subset do Material Symbols ganha as ligatures novas (`link`, `link_off`). **Mesmo passo do ícone** — `npm run check` passa com o ícone faltando; a falha é só visual (frontend-svelte.md §8) |
| `frontend/src/lib/reservaDraft.ts` | `ReservaDraft` ganha `pessoaId`; `reservaDraftDirty` o compara — sem isso o Caixa fecha a expansão descartando uma troca de vínculo pendente sem avisar |
| `frontend/src/lib/reservaDraft.test.ts` | Caso novo de dirty por `pessoaId` |
| `frontend/src/lib/components/reservaCard.test.ts` (se existir) / novo caso | `vinculada` true/false |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/+page.svelte` | Monta `VinculoPessoaControl`; envia `pessoaId` via `patchPessoaId`; o 409 de pessoa duplicada entra no fluxo de `OverrideConfirm` que a tela já tem |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | Mesmo controle na linha expandida de edição; `edPessoaId` + `edPessoaIdOriginal` no estado e no `edSeed`; `SEED_WALKIN_VAZIO` ganha `pessoaId: ""`; o override de 409 duplicado passa a valer também na edição (hoje só no walk-in) |
| `frontend/src/routes/(app)/atendimento/agendamentos/+page.svelte` | Bloco de identidade no formulário de edição: nome/telefone editáveis com ação própria (`api.updatePessoa`) + ação "Trocar pessoa" abrindo o `PessoaPicker`; `editPessoaId`/`editPessoaIdOriginal` entram no payload via `patchPessoaId` |

### Docs e estado

| Arquivo | Mudança |
|---------|---------|
| `docs/business-rules/almoco-fraterno/*` (`BR-ALM-RSV-027`) | O bullet "Setável em dois momentos… **Imutável via PATCH**" é reescrito; o bullet de acesso herdado da P9 ("o `pessoaId` da reserva segue imutável via PATCH") também — era verdade sobre a P9 e deixa de ser |
| `docs/business-rules/atendimento-fraterno/*` (`BR-AF-AGD-021`) | Ganha a mutabilidade do `pessoaId` via PATCH e a semântica "correção inline não desvincula" |
| `specs/STATE.md` | AD novo (vínculo editável: três estados no PATCH + resolução de cadeia na escrita + assimetria com os caminhos de criação); D7 marcada como revogada |

## Dependências entre passos

Numeração conforme `tasks.md`.

**Dentro do backend**

- Passo 1b depende do 1 e **bloqueia todo o resto** — entre 1 e 1b a suíte de testes não compila em dois pacotes (`almoco`, `pessoasmerge`). Nenhum passo concorrente tem *Done* verificável nesse intervalo.
- Passo 2 depende do 1b — `CreateReserva` não compila enquanto o campo for `string`; trocar o tipo e não adaptar a criação deixa o pacote quebrado entre dois passos.
- Passos 3 e 4 dependem do 2 — os dois leem o `pessoaId` já parseado pelo helper.
- Passo 4 depende do 3 — o 409 é decidido comparando o id resolvido com o gravado, que é o que o passo 3 produz.
- Passo 7 depende do 6 — a resolução de cadeia só roda quando o campo passou pela validação de remoção.
- Passos 6 e 7 dependem do 5 (campo no payload).

**Testes**

- Passos 8 e 9 (unit, sem emulator) dependem de 4 e 7 respectivamente.
- Passos 10 e 11 (integration) dependem de 4 e 7 respectivamente.
- Passo 12 (ajuste do teste de D7) depende do 3 — antes disso o teste antigo está certo.

**Frontend**

- Passo 13 (tipos de payload) depende de 1 e 5 — o contrato TS espelha o Go; escrevê-lo antes arrisca espelhar um contrato que ainda vai mudar.
- Passo 15 depende do 14; 16 e 18 são independentes entre si.
- Passo 19 (`VinculoPessoaControl`) depende de 13 e 14 — usa `api.getPessoa` tipado e a função pura.
- Passo 20 depende do 19.
- Passos 21 e 22 dependem do 19; o 22 depende também do 18 (dirty com `pessoaId`). O 22b depende do 22 e toca o mesmo arquivo — sequenciais, nunca paralelos.
- Passo 12b depende do 4 (o segundo produtor da mensagem precisa existir antes de a constante ser extraída) e é pré-requisito honesto do 22b, que consome a mesma string.
- Passo 23 depende de 13 e 14 (payload + função pura); **não** depende do 19 — o agendamento usa `PessoaPicker` direto, não o controle de reserva.
- Passo 17 (badge) depende do 16 (campo derivado).

**Fim-a-fim**

- Passo 24 (smoke e2e) depende de **tudo** — 4, 7, 17, 21, 22 e 23. É o último passo de código.
- Passos 25, 26 e 26b (docs/estado/roadmap) dependem do comportamento final estar fechado (4 e 7); podem rodar em paralelo com o e2e e entre si (arquivos distintos: `docs/business-rules/`, `specs/STATE.md`, `specs/ROADMAP.md`).

## Paralelização

**Os dois módulos de backend são independentes.** A trilha do Almoço (1→1b→2→3→4) e a
do Atendimento (5→6→7) não compartilham nenhum arquivo e podem rodar concorrentes.
O único ponto comum é `pessoas.ResolveChain`, que é **lido**, nunca modificado.

⚠️ **Mas a trilha do Almoço atravessa a fronteira do pacote.** A troca de tipo do
passo 1 quebra a compilação de `backend/internal/pessoasmerge/merge_integration_test.go`
(`:244` constrói `almoco.ReservaPayload`), além de `split_integration_test.go` no próprio
`almoco`. O passo 1b existe só para fechar isso, e **nenhum passo pode rodar entre o 1 e o
1b** — no intervalo a suíte inteira não compila, o que invalida o critério de *Done* de
qualquer passo concorrente. Consequência prática: `just vet` é o sensor honesto de 1/1b/2,
nunca `go build`, que ignora `_test.go`.

Pares seguros de rodar juntos:

- 1→2→3→4 ∥ 5→6→7 (módulos distintos)
- 8 ∥ 9, 10 ∥ 11 (arquivos de teste distintos, módulos distintos)
- 14/15 ∥ 16/17 ∥ 18 (três áreas distintas de `src/lib/`)
- 21 ∥ 23 (rotas distintas), depois que 19 fechou
- 25 ∥ 26 ∥ 24

### File locks — pares que NÃO podem ser paralelos

| Arquivo | Passos que o tocam |
|---|---|
| `backend/internal/almoco/reserva_service.go` | 2, 3, 4, 12b |
| `backend/internal/atendimento/service.go` | 6, 7 |
| `backend/internal/almoco/reserva_integration_test.go` | 1b, 12 |
| `frontend/src/lib/components/reservaCard.ts` | 16 (e o test do mesmo passo) |
| `frontend/src/app.html` | **17 apenas** — dono único das duas ligatures (`link`, `link_off`); o 19 usa `link_off` mas não edita o arquivo |
| `frontend/src/lib/reservaDraft.ts` + `.test.ts` | 18 (os dois no mesmo passo — o campo é obrigatório) |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | 22 e 22b (sequenciais, nunca paralelos; 22 depende de 18 **e** 19) |

⚠️ **`just test` roda com `-p 1` por correção, não por velocidade** (testing.md §3):
os pacotes dividem um emulador. Paralelizar *passos de implementação* é seguro;
paralelizar *execuções de teste* não é. Rodar `go test ./internal/almoco/` e
`go test ./internal/atendimento/` em terminais simultâneos reproduz exatamente a
falha intermitente que o `-p 1` existe para evitar.

## Riscos e questões em aberto

Pontos para o Critic (Fase 3) escrutinar. Os três primeiros são os que eu levaria
para uma segunda opinião antes de codar.

**§1 — Assimetria de tombstone entre criar e editar.** Depois desta mordida, o
mesmo `pessoaId` de uma Pessoa mesclada é **rejeitado** por `CreateReserva`/
`SplitReserva`/`CreateAgendamento` (400) e **absorvido** por `UpdateReserva`/
`UpdateAgendamento` (grava a canônica). A justificativa está na §Abordagem 2 e
segue a leitura literal do Delta (D16 não está em REMOVIDO), mas é uma
inconsistência real dentro do mesmo módulo, e quem for ler o código daqui a seis
meses vai encontrá-la sem contexto. Alternativas que o Critic deveria pesar:
(a) manter como planejado, com comentário explicando; (b) estender a resolução
também à criação, revogando D16 nesta mordida — mais coerente, mas alarga o
escopo e mexe em write paths que o Analyst não abriu.

> **Veredito do Critic (Fase 3): opção (a).** Na criação o id vem de um picker que
> acabou de buscar — tombstone ali é sinal de corrida, e avisar é a resposta certa.
> Na edição o id vem de um registro antigo, e rejeitar transformaria "consertar o
> vínculo" em beco sem saída, que é o objetivo declarado da mordida. A (b) revogaria
> D16 e mexeria em três write paths fora do escopo do Analyst. **Condição:** o
> comentário no código nomeia as duas metades juntas, não só a local. Os passos 10 e
> 11 já pinam os dois lados por teste.

**§2 — `pessoaId: ""` no PATCH desvincula em silêncio.** Com três estados, o
`""` presente é um pedido de desvínculo. Hoje **nenhum** caller do frontend manda
`pessoaId` no PATCH de reserva (a página de edição e o Caixa montam o corpo campo
a campo), então não há regressão — mas um consumidor futuro que espelhe o payload
inteiro de uma `Reserva` lida do servidor (`{...reserva, items}`) desvincularia
toda reserva órfã e **preservaria** o engano em toda vinculada, sem erro. Duas
mitigações possíveis: tratar `""` como no-op e exigir `null` explícito para
desvincular (mais defensivo, diverge do idioma dos outros RawMessage do repo), ou
manter a simetria com `null` e concentrar a produção do campo em `patchPessoaId`.
O plano escolhe a segunda; o Critic decide se o risco compensa.

> **Veredito do Critic (Fase 3): manter a segunda.** A premissa foi verificada contra
> o código: **nenhum** caller do frontend manda `pessoaId` no PATCH de reserva hoje — a
> página de edição monta o corpo campo a campo
> ([+page.svelte:86-96](../../frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/+page.svelte#L86-L96))
> e o Caixa também ([caixa/+page.svelte:530-536](../../frontend/src/routes/(app)/almoco/caixa/+page.svelte#L530-L536)).
> Não há regressão possível, e `patchPessoaId` nasce produtor único. Divergir do idioma
> de todos os outros `RawMessage` do repo por um risco hipotético sairia mais caro.

**§3 — Correção inline persiste antes do "Salvar" do agendamento.** O bloco de
identidade grava na `Pessoa` no clique próprio, enquanto data/slot/status só vão
no submit. Um operador que corrija o nome e depois clique em "Cancelar" acha que
desfez a correção — e não desfez. É consequência direta de serem dois recursos
(§Abordagem 4), mas exige que a UI diga isso: rótulo de ação próprio ("Salvar
correção da pessoa") + snackbar de confirmação imediata, nunca um botão genérico
"Salvar" ao lado do outro.

**§4 — Trava do agendamento não alcança o `PATCH /pessoas/{id}`.** Q7 já aceita
isso: a trava protege o registro do atendimento, não a identidade. O caminho a
partir do agendamento some porque o formulário inteiro some (`AgendamentoCard`
esconde "Editar" quando `locked && actualVolunteerPessoaId !== atorPessoaId`).
Mas o próprio componente documenta que `locked` **pode envelhecer com a tela
aberta** — com o form já aberto, a correção inline continuaria funcionando após a
trava fechar. É comportamento aceito, não bug; registrar para não virar finding.

**§5 — O re-join de `name`/`phone` é invisível ao e2e.** Se o Coder esquecer de
re-resolver a identidade após a troca, a resposta do PATCH volta com o nome da
Pessoa **antiga** — e a tela de agendamentos faz `await refetch()` logo depois,
que corrige a UI e **mascara** o defeito. Só integration de backend pega
(passo 11). É o motivo de o cenário de troca do agendamento não estar no smoke.

**§6 — Leituras extras dentro da transação.** `ResolveChain` faz até
`MaxMergeHops` (5) `tx.Get` adicionais, e cada doc lido entra no read-set — mais
superfície de contenção num PATCH de reserva que já lê evento + reserva + todas as
reservas do evento + produtos. O caso normal é 1 leitura (profundidade da cadeia é
1 por invariante P4/D11); 5 só em dado corrompido. Avaliar se vale curto-circuitar
quando o id enviado é igual ao gravado (aí nem resolve — economiza a leitura no
caso mais comum, que é o operador não mexer no vínculo).

**§7 — Override de 409 no Caixa é comparação de string.** O Caixa decide qual 409
merece `OverrideConfirm` comparando `err.message === MOTIVO_PESSOA_DUPLICADA`
(deliberado — R2-B2, para que capacidade/estoque continuem em snackbar e não
virem overbooking aprovado por acidente). Estender isso à edição inline replica um
acoplamento frágil: mudar a mensagem no backend desliga o override sem quebrar
nenhum teste. Vale um teste que ancore a string dos dois lados.

> **Fechado pelo Critic (Fase 3):** virou o **passo 12b** — constante exportada única no
> Go (dois produtores depois desta mordida: criação e edição), teste Go do valor textual
> exato e asserção espelhada em Vitest sobre `MOTIVO_PESSOA_DUPLICADA`. Risco levantado e
> não entregue em `tasks.md` era, ele próprio, o achado.

**§8 — `force` é um flag só.** Confirmar o aviso de pessoa duplicada numa edição
manda `force: true`, que também dispensa capacidade, estoque e unicidade de
nome/contato no mesmo request. É exatamente o que a criação já faz, então o plano
mantém a simetria — mas o operador está confirmando um aviso e concedendo quatro.

**§9 — `SplitSide.PessoaID` fica com semântica diferente do irmão.** No mesmo
pacote, `ReservaPayload.PessoaID` passa a ter três estados e `SplitSide.PessoaID`
continua `string` autoritativo (ausente/`""` desvincula — D7). Fora de escopo por
decisão da dona, mas é uma armadilha de leitura dentro de um arquivo só.

**§10 — Fixtures do e2e.** A suíte roda com `retries: 0` e sem re-seed entre
arquivos; limpar `pessoas` ou mutar uma Pessoa de fixture derruba arquivos que
rodam depois. O contrato está escrito na seção do smoke — o Critic deve verificar
que o `tasks.md` não deixa isso implícito.

**§11 — O bloco de identidade do agendamento pode nascer com uma string de sistema
dentro.** `ag.Name`/`ag.Phone` são join derivado (`pessoaIdentity`,
[atendimento/service.go:287-289](../../backend/internal/atendimento/service.go#L287-L289)):
valem a constante literal `"(pessoa não encontrada)"` quando o documento sumiu, e o nome
**obsoleto do tombstone** quando a Pessoa foi mesclada — porque nesse caso o doc existe,
só carrega `mergedInto`. Semear o campo de correção inline com esses valores e gravar
escreveria lixo no catálogo. O backend contém o estrago (404 e 409 do
`PATCH /pessoas/{id}` da P9), mas a UI tem de tratar os dois estados: placeholder como
texto morto, edição desabilitada, só "Trocar pessoa" oferecida. Fechado no passo 23,
exigência 4. Achado da Fase 3 — o Analyst cobriu o placeholder para a superfície de
**reserva** e não para a do agendamento.

**Questão em aberto (não bloqueante):** o indicador do card usa `StatusBadge`
`info` com ícone `link`. A biblioteca de primitivas não tem um badge de "vínculo"
e a paleta semântica de `StatusBadge` é sucesso/alerta/erro/neutro/info — vínculo
não é nenhum dos cinco em sentido estrito. `neutro` pode ler melhor que `info`
numa listagem onde quase tudo será vinculado pós-P11. Decisão de UX, não de
arquitetura; o Coder escolhe e a dona ajusta na revisão visual.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente — nenhum pacote novo; handlers seguem finos (o parse de `RawMessage` fica no service, como em `atendimento`)
- [x] Contrato de API definido antes de qualquer código — incluindo a tabela de três estados por campo e os status codes novos
- [x] Mudança de Firestore identificada — **explicitamente nenhuma**: sem coleção, sem campo, sem index, sem rule
- [x] Auth + checagem de role antes de I/O incluídas no plano — `requireAlmoco`/`requireAtendimento` inalterados; a validação de remoção do agendamento acontece **pré-transação**
- [x] Mutação com audit usa batch/transaction — as duas mutações continuam dentro do `RunTransaction` existente, com o audit no mesmo commit (AD-002)
- [x] CORS considerado — sem mudança de origin, nenhuma rota nova
- [x] Plano de teste cobre service (sem emulator, passos 8-9), integration com I/O real (10-11) e smoke de browser (24)
- [x] Smoke e2e decidido explicitamente — **aplica**, com matriz de guarda + dois happy-paths + contrato de fixture
- [x] Nenhum passo modifica vários arquivos não relacionados — a exceção declarada é o passo 17 (badge + ligature no `app.html`), que a convenção **exige** no mesmo passo (frontend-svelte.md §8)
- [x] Oportunidades de paralelização e file locks declarados — inclusive o aviso de que testes não paralelizam (`-p 1`)
- [x] Frontend: guards reativos com `if (browser)` — nenhum `goto` reativo novo (os controles vivem dentro de rotas já guardadas); stores intocadas; o componente novo é subscribe-only sobre `api`
- [x] pt-BR em mensagens de erro retornadas — todas as mensagens novas ou reusadas estão na tabela do contrato
