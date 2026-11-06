# Tasks: Vínculo obrigatório no Almoço (P11)

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências, paralelização e o **porquê** de cada decisão estão em `Architect.md`.
>
> ⚠️ **Leia isto antes do passo 2.** A suíte de `internal/almoco` fica **vermelha
> por comportamento** entre os passos 2 e 17 — toda criação de reserva sem
> `pessoaId` passa a devolver 400, e os testes existentes ainda não sabem disso.
> É esperado e declarado. O pacote **compila** o tempo todo nesse intervalo
> (literal Go com campos nomeados aceita campo faltando). O *Done* dos passos
> 9-17 é **o arquivo daquele passo verde**, nunca a suíte inteira.
>
> ⚠️ **Sensores de completude.** Não confie nas contagens de literais deste
> documento como critério de pronto — elas existem só para dimensionar. Quem
> enumera o que ficou para trás é o **passo 18** (`just vet`, Go) e o **passo
> 34** (`npm run check`, TypeScript).
>
> ⚠️ **Citações de linha: base `7632487`** (HEAD de `develop`), re-baseadas na
> Fase 3 — a Fase 2 escreveu contra `9515360` e ficou dois commits atrás
> (**R2-B1 desta spec**, não o R2-B1 da P10, que é sobre literais de
> `ReservaDraft` — ver a nota de desambiguação no topo do `CriticReview.md`).
> **O número de linha é dica; o símbolo é o alvo.** Confirmar por `grep` o
> conteúdo de qualquer linha antes de apagá-la: uma das citações da versão
> anterior apontava para um campo homônimo de outro struct (Passo 4).
>
> ⚠️ **Duas citações do Passo 2 ficaram fora da re-base** (R2-N2): `normalizeContact`
> está em `:791` (o passo diz `:797`) e `nome não pode ser vazio` em `:796-799` (o
> passo diz `:802-805`). As demais citações do Passo 2 estão exatas. Reforço de que
> o alvo é o símbolo.

---

### Camada: Backend — comportamento (structs de payload intactos)

- [x] **Passo 1:** `backend/internal/almoco/reserva_service.go` — acrescentar
  `orfaoPlaceholder = "(pessoa não encontrada)"` e
  `pessoaIdentity(snap *firestore.DocumentSnapshot) (name, contact string)`,
  cópia literal do idioma de
  [`atendimento/service.go:280-300`](../../backend/internal/atendimento/service.go#L280):
  nil-safe, `snap == nil || !snap.Exists()` → placeholder + `""`. Comentar que é
  o **quarto clone** entre módulos (`atendimento`, `membros`, `pessoas`),
  duplicação aceita com o mesmo precedente que a P10 usou para o quinto clone de
  `parseNullableField` (AD-003).
  **Done:** `just vet` limpo. Sem chamador ainda — é esperado (Go não acusa
  função não usada).

- [x] **Passo 2:** mesmo arquivo — `CreateReserva`:
  1. Trocar a leitura tolerante do `pessoaId` (`:806-813`) por **obrigatória**:
     `parseNullableField` → erro de JSON continua 400 `valor inválido para pessoaId`;
     **ausente, `null` ou `""` (após `TrimSpace`) → 400 `pessoa é obrigatória`**,
     antes de qualquer I/O.
  2. Remover `normalizeContact(p.Contact)` (`:797`) e a validação
     `nome não pode ser vazio` (`:802-805`).
  3. Remover o laço de duplicidade por nome/contato (`:885-893`) inteiro **e a
     linha `normName := normalizeIdentity(p.Name)` de `:872`**, que vive **fora**
     do `if !p.Force` e não está na faixa do laço (R1-W6 — sem removê-la o passo
     8 não compila). Manter o 409 por `pessoaId` (`:877-884`). **Reescrever**,
     não apagar, o comentário R2-B1 de `:868-870`: a razão histórica (ordem antes
     das outras checagens) continua explicando por que ele vem antes de
     capacidade.
  4. `pessoaID` deixa de poder ser `""` — o `if pessoaID != ""` de `:852` vira
     incondicional.
  5. Preencher `reserva.Name, reserva.Contact = pessoaIdentity(pessoaSnap)` com o
     snapshot **já lido** na validação de existência — zero leitura nova.
  6. O audit (`:976`) passa a interpolar o nome resolvido.
  **Done:** `just vet` limpo; `go test ./internal/almoco/ -run TestCreateReserva`
  compila (falhas de comportamento nos testes antigos são esperadas — passo 9).

- [x] **Passo 3:** mesmo arquivo — `UpdateReserva`:
  1. Após `parseNullableField` (`:1018`), **pré-transação**: se
     `pessoaPresent` e o valor (após `TrimSpace`) é vazio ou `nil` → 400
     `pessoa é obrigatória`. Ausente continua no-op. Dentro da transação o ramo
     `trimmedPessoaID == "" → newPessoaID = ""` (`:1065-1071`) **deixa de
     existir**.
  2. Remover `normalizeContact` (`:1003`) e `nome não pode ser vazio`
     (`:1010`).
  3. Remover o laço de duplicidade por nome/contato (`:1150-1161`) **e a linha
     `normName := normalizeIdentity(p.Name)` de `:1132`** (mesmo motivo do passo
     2.3 — fora do `if !p.Force`, R1-W6), mantendo o 409 por `pessoaId`
     (`:1140-1149`) **e o seu condicional de mudança efetiva**, que é da P10 e
     não se toca.
  4. Preencher a identidade da resposta: quando o campo veio com valor, do snap
     devolvido por `resolveVinculoChain` (hoje descartado com `_` em `:1072`);
     quando ausente (no-op), com um `tx.Get` de `old.PessoaID` no bloco de
     leituras. **Nunca** depois das escritas.
     ⚠️ **O `tx.Get` do ramo no-op é condicional** (R1-B3): se
     `old.PessoaID == ""` (doc pré-P11 ou fixture semeada à mão), **não ler** —
     `pessoaIdentity(nil)` devolve o placeholder. `Doc("")` não dá `NotFound`,
     dá `InvalidArgument` → 500 (`Architect.md` §Abordagem 4, nota R1-B3).
  5. O `detalhe` do audit (`:1285`) passa a interpolar o nome resolvido; o ramo
     `newPessoaID == "" → "vínculo com pessoa removido"` (`:1287-1290`) sai —
     não há mais desvínculo.
  **Done:** `just vet` limpo.

- [x] **Passo 4:** mesmo arquivo — parar de persistir e de ler a identidade:
  `reservaData` perde `"name"` e `"contact"` — **linhas `:1339-1340`**;
  `snapToReserva` perde os dois blocos de leitura (`:266-271`). Comentar em
  `snapToReserva` que
  a ausência é **deliberada**: um caminho de resposta que esqueça o join devolve
  nome vazio (defeito visível) em vez de um valor antigo plausível.
  🔴 ⚠️ **NÃO apagar `:1326`** (**R2-B1 desta spec** — não confundir com o R2-B1 da
  P10, citado no Passo 25, que é sobre contagem de literais de `ReservaDraft`).
  A versão anterior deste passo citava
  `:1326-1327`, número da base antiga (`9515360`); em `7632487` essa linha é
  `"name": pi.Name` **do `productItem`** — o snapshot do nome do produto
  (BR-ALM-PRD-008), que esta mordida não toca. Apagá-la compila, passa no `vet`
  e destrói silenciosamente o nome de todo produto de toda reserva. As duas
  linhas certas são as do `map` de retorno de `reservaData`, `"name": r.Name` e
  `"contact": r.Contact`. **Confirmar por `grep -n '"name":\s*r\.Name'` antes de
  editar** — o símbolo é o alvo, o número é só dica.
  **Done:** `just vet` limpo; `grep -n '"name":' reserva_service.go` ainda
  devolve a linha do `productItem`, e só ela.

- [x] **Passo 5:** mesmo arquivo — `ListReservas` (`:741`) ganha o join em lote,
  copiando o padrão de
  [`ListAgendamentos`](../../backend/internal/atendimento/service.go#L584):
  `map[string]bool` dos `pessoaId` distintos e não-vazios → `refs` →
  `s.fs.GetAll(ctx, refs)` → `byID` → `r.Name, r.Contact = pessoaIdentity(byID[r.PessoaID])`.
  Fora de transação (é leitura pura). Um `GetAll` por listagem, nunca um `Get`
  por reserva.
  **Done:** `just vet` limpo.

- [x] **Passo 6:** mesmo arquivo — os **cinco** caminhos que devolvem `*Reserva` e
  ainda não resolvem identidade: `RegisterPayment` (`:379`), `RevokePayment`
  (`:433`), `EditPayment` (`:494`), `SetCheckin` (`:558`), `UnsetCheckin`
  (`:607`). Em cada um, `tx.Get(s.fs.Collection(pessoas.Collection).Doc(r.PessoaID))`
  **no bloco de leituras** (antes de qualquer escrita) + `pessoaIdentity`.
  Motivo de ser in-tx e não pós-commit em `Architect.md` §Abordagem 4 — resolver
  depois do commit obrigaria a um fallback best-effort sobre mutação já
  persistida. `DeleteReserva` fica fora (devolve `DeleteReservaResult`).
  ⚠️ **A leitura é condicional em `r.PessoaID != ""`** (R1-B3): o id vem do
  **documento**, não do payload, e `Collection(...).Doc("")` devolve um ref de id
  vazio cujo `Get` responde `InvalidArgument` — **500 no caminho mais quente do
  balcão**, não `NotFound`. Com id vazio, `pessoaIdentity(nil)` → placeholder +
  `""`, sem leitura nenhuma.
  **Done:** `just vet` limpo; os cinco métodos devolvem `Name` preenchido, e um
  documento com `pessoaId == ""` devolve o placeholder em vez de 500.

- [x] **Passo 6b:** mesmo arquivo — **`DeleteReserva` (`:656`) também interpola
  identidade no audit** (R2-B2). O Architect §Abordagem 4 tirava `DeleteReserva`
  do escopo pelo critério "devolve `DeleteReservaResult`, não `Reserva`" — mas o
  critério certo não é o tipo de retorno, é **quem interpola identidade numa
  string de audit**. `:731` faz
  `fmt.Sprintf("reserva cancelada em evento %s: %s", eventoID, reserva.Name)`
  sobre o `reserva := snapToReserva(rSnap)` de `:678`; depois do Passo 4
  `snapToReserva` não lê mais `name`, então **todo cancelamento passa a gravar
  audit com nome vazio** (`"reserva cancelada em evento evt-1: "`). Compila,
  passa no `just vet` e **nenhum teste fica vermelho** — verificado:
  `grep -rn "reserva cancelada em evento" backend/` só devolve a própria linha
  de produção. É degradação silenciosa do histórico, o modo de falha que a
  mordida existe para eliminar (mesmo espírito do `Architect.md` §Risco 6).
  1. `tx.Get(s.fs.Collection(pessoas.Collection).Doc(reserva.PessoaID))` no bloco
     de leituras (a reserva já é lida in-tx em `:671`), **condicional em
     `reserva.PessoaID != ""`** — mesma armadilha do `Doc("")` → `InvalidArgument`
     do Passo 6 (R1-B3).
  2. `reserva.Name, reserva.Contact = pessoaIdentity(pessoaSnap)` antes do audit.
  3. Custo: +1 documento no read-set de um caminho **frio** (cancelamento não é o
     balcão em hora de pico), então o trade-off do §Abordagem 4 vale aqui com
     folga.
  **Done:** `just vet` limpo; audit de um cancelamento cita o nome da `Pessoa`
  vinculada, e o placeholder (nunca string vazia) quando ela não resolve.

- [x] **Passo 7:** `backend/internal/almoco/split_service.go` — divisão:
  1. `validateSplitStructural` perde a validação de nome vazio (`:45-47`) e a de
     contato (`:48-50`) dos dois lados, e as duas mensagens somem do contrato.
  2. `leftContact`/`rightContact`/`leftName`/`rightName` (`:111-114`) saem.
  3. **Herança**: dentro da transação, depois de ler `orig`, cada lado com
     `pessoaId` vazio herda `orig.PessoaID`. Se o valor herdado for `""` (só
     possível em documento pré-P11) → 400 `pessoa é obrigatória` para aquele
     lado.
  4. **Cadeia de mesclagem resolvida nos dois lados**, explícito ou herdado: o
     bloco `:140-154` deixa de rejeitar tombstone e passa a chamar
     `resolveVinculoChain` com a closure `tx.Get` — **corpo explícito
     `tx.Get(...)` dentro da transação**, nunca leitura fora dela (R2-W3 da P10;
     template em `pessoasmerge/service.go:265-272`). Grava sempre o
     `canonicalID`. Comentar que isto **revoga D16 só para o split** e por quê
     (a tela pré-preenche os dois lados com o id da original — o id "explícito"
     é quase sempre antigo), nomeando a metade que **continua** rejeitando
     (`CreateReserva`), como o Critic da P10 exigiu para a assimetria dela.
  5. `leftReserva.Name/Contact` e `rightReserva.Name/Contact` passam a vir de
     `pessoaIdentity` sobre os snaps já lidos (uma leitura só quando os dois
     lados compartilham `pessoaId`).
  6. Os dois audits (`:436`, `:441`) interpolam o nome resolvido.
  **Done:** `just vet` limpo.

- [x] **Passo 8:** `backend/internal/almoco/reserva_service.go` **+**
  `reserva_service_test.go` — limpeza que só é possível agora. Os **dois**
  arquivos no mesmo passo, pelo mesmo motivo do passo 25: apagar uma função e
  deixar o teste dela para outro passo não compila (R1-B2).
  1. Apagar `normalizeIdentity` (`:188-193`), `normalizeContact` (`:195-217`), a
     var `e164Re` (`:27`) e os imports que ficam órfãos (`regexp`, `unicode`,
     `golang.org/x/text/runes|transform|unicode/norm`).
  2. **No mesmo passo**, apagar de `reserva_service_test.go` os testes de função
     pura desses dois símbolos: `TestNormalizeIdentity` e os
     `TestNormalizeContact*` (`:366-430`). Eles chamam as funções **diretamente**;
     `go vet` type-checka `_test.go`, então sem esta metade o *Done* abaixo é
     inalcançável. ⚠️ **Não** é o mesmo trabalho do passo 9 (que migra literais de
     `ReservaPayload` no mesmo arquivo): aqui só somem os dois blocos de função
     pura. O passo 9 vem **depois** e assume estes blocos já removidos.
  3. Conferir com
     `grep -rn "normalizeIdentity\|normalizeContact\|e164Re" internal/almoco/`
     que não sobrou chamador nenhum, `_test.go` incluído. `internal/pessoas` tem
     o **seu próprio** `e164Re` (`service.go:46`) e não é afetado.
  **Done:** `just vet` limpo, sem import não usado, e o grep acima sem resultado
  em `internal/almoco/`.

---

### Camada: Backend — migração de literais de teste

> Nove arquivos independentes (paralelizáveis como **edição**; nunca rodar
> `go test` de dois em terminais simultâneos — `-p 1`, emulador compartilhado).
> Em todos: remover `Name:`/`Contact:` dos literais de `ReservaPayload` e
> `SplitSide`, e dar a cada criação um `pessoaId` real.
>
> **Reusar os helpers que já existem** em `reserva_integration_test.go`:
> `seedPessoa(t, client, nome) string` (`:1202`) e `rawID(id) json.RawMessage`
> (`:22`). Não criar helper novo, não movê-los de arquivo.

- [x] **Passo 9:** `internal/almoco/reserva_service_test.go` (19 literais) — unit
  **sem emulator** (cliente `nil`). ⚠️ Os testes de função pura de
  `normalizeIdentity`/`normalizeContact` **já saíram no passo 8** — não procurar
  por eles aqui. Os casos de `nome não pode ser vazio` e de contato inválido
  **somem** (a validação não existe mais); entram os de 400 pré-I/O: `pessoaId`
  ausente, `null`, `""` e `"  "` no POST; `null` e `""` no PATCH; JSON inválido
  nos dois. Todos devem falhar **antes** de qualquer I/O — é o que o cliente
  `nil` prova.
  **Done:** `go test ./internal/almoco/ -run TestReserva -count=1` verde para
  este arquivo (sem emulator).

- [x] **Passo 10:** `internal/almoco/split_service_test.go` (1 + 2 literais) — os
  casos de nome/contato por lado somem; entram os de herança e o 400 quando a
  herança viria vazia (esse precisa de emulator → vai para o passo 20; aqui
  ficam só os puros).
  **Done:** o arquivo verde isoladamente.

- [x] **Passo 11:** `internal/almoco/reserva_handler_test.go` (3 literais) —
  httptest; corpo JSON perde `name`/`contact` e ganha `pessoaId`.
  **Done:** o arquivo verde isoladamente.

- [x] **Passo 12:** `internal/almoco/reserva_integration_test.go` (**47**
  literais) — o maior. Cada teste que cria reserva chama `seedPessoa` antes e
  passa `PessoaID: rawID(pessoaID)`. Asserções sobre `Name`/`Contact` da
  resposta passam a esperar **o nome da `Pessoa` semeada**. ⚠️ Não mover
  `seedPessoa`/`rawID` deste arquivo — a suíte inteira depende deles.
  **Done:** o arquivo verde isoladamente.

- [x] **Passo 13:** `internal/almoco/split_integration_test.go` (**38** de
  `ReservaPayload` + **38** de `SplitSide`) — os dois structs no mesmo arquivo.
  Lados que hoje testam nome/contato editável por lado perdem a asserção; entram
  os de herança apenas onde já havia caso natural (a cobertura nova mora no
  passo 20).
  **Done:** o arquivo verde isoladamente.

- [x] **Passo 14:** `internal/almoco/reserva_walkin_integration_test.go` (16 + 2)
  — walk-in passa a exigir `Pessoa` e **continua não exigindo telefone**
  (`seedPessoa` com telefone vazio em ao menos um caso, ancorando
  `BR-ALM-RSV-002`).
  **Done:** o arquivo verde isoladamente.

- [x] **Passo 15:** `internal/almoco/reserva_vinculo_integration_test.go` (21) —
  arquivo da P10. ⚠️ **Um teste inverte de sentido**: o do desvínculo por `PATCH`
  (`pessoaId: null`/`""` gravava `""`) passa a asserir **400 `pessoa é
  obrigatória` e nenhuma escrita** — reler o documento depois do erro e conferir
  que `pessoaId` continua o de antes. Os casos de troca, tombstone→canônica, 409
  *soft* + `force` e audit no mesmo commit continuam válidos e só perdem
  `Name`/`Contact` do payload.
  **Done:** o arquivo verde isoladamente.

- [x] **Passo 16:** `internal/almoco/autoria_integration_test.go` (3 + 2) — a
  autoria (`createdBy`) não muda; só o payload.
  **Done:** o arquivo verde isoladamente.

- [x] **Passo 17:** `internal/pessoasmerge/merge_integration_test.go` (1 literal,
  `:244`) — **outro pacote**. A troca de tipo atravessa a fronteira, como na P10
  (R1-T1). O teste de re-apontamento de reservas continua válido; só o payload
  muda.
  **Done:** `go test ./internal/pessoasmerge/ -count=1` verde.

---

### Camada: Backend — remoção dos campos + cobertura nova

- [x] **Passo 18:** `backend/internal/almoco/reserva_types.go` — **o gate**.
  Remover `Name`/`Contact` de `ReservaPayload` (`:94-95`) e de `SplitSide`
  (`:123-124`). Redocumentar: `Reserva.Name`/`.Contact` (`:62-63`) como
  **derivados por join com `pessoas/{id}`, nunca persistidos** (mesmo idioma de
  `Agendamento.Name`/`Phone` desde a P7); `Reserva.PessoaID` (`:73`) deixa de
  dizer `"" = sem vínculo`; `ReservaPayload.PessoaID` (`:104-110`) recebe a
  tabela de três estados **pós-P11** (ausente no POST = 400); `SplitSide.PessoaID`
  (`:129-131`) troca "payload autoritativo — ausente/`""` desvincula (D7)" pela
  regra de herança.
  **Done:** `just vet` limpo **e** `just test` verde na suíte inteira. Se `vet`
  apontar literal com `Name:`/`Contact:`, é um arquivo que o bloco 9-17 deixou
  passar — corrigir ali, não aqui. `go build` **não** serve de sensor: ignora
  `_test.go`.

- [x] **Passo 19:** criar
  `backend/internal/almoco/reserva_pessoa_obrigatoria_integration_test.go` —
  integration do contrato novo: (a) POST sem a chave, com `null`, com `""` e com
  `"   "` → 400 `pessoa é obrigatória` e **nenhuma reserva criada**; (b) PATCH
  com `null`/`""` → 400 e documento intacto; (c) `name`/`contact` da resposta
  vêm da `Pessoa` em criação, edição, listagem, pagamento e check-in — cinco
  asserções, uma por caminho, porque é exatamente onde um join esquecido passa
  despercebido; (d) `Pessoa` apagada depois da criação → placeholder
  `(pessoa não encontrada)`, não string vazia; (e) audit citando o nome
  resolvido, no mesmo commit da mutação (AD-002) — **incluindo o audit de
  cancelamento** (`DELETE`, Passo 6b): asserção própria de que
  `"reserva cancelada em evento …: <nome da Pessoa>"` não termina em string
  vazia. Hoje **nenhum** teste do repo asserta esse texto (R2-B2), e é a única
  coisa que impediria a regressão de voltar em silêncio.
  **Done:** arquivo verde com emulator de pé.

- [x] **Passo 20:** criar
  `backend/internal/almoco/split_pessoa_obrigatoria_integration_test.go` —
  (a) lado sem `pessoaId` herda o da original; (b) os **dois** lados sem
  `pessoaId` herdam (nunca fica vazio); (c) lado com `pessoaId` explícito é
  autoritativo; (d) os dois lados com o mesmo `pessoaId` **não** disparam 409
  (`BR-ALM-RSV-028`); (e) tombstone → canônica nos dois caminhos (explícito e
  herdado), pinando também a metade que **rejeita** (`CreateReserva` com o mesmo
  id → 400), como o Critic da P10 exigiu para assimetrias declaradas;
  (f) original sem vínculo (documento semeado à mão) + lado omisso → 400.
  **Done:** arquivo verde com emulator de pé.

---

### Camada: Frontend — `src/lib/` (módulos puros)

- [x] **Passo 21:** criar `frontend/src/lib/identidadeReservas.ts` — dono único da
  resolução de identidade no SPA:
  - `export interface IdentidadePessoa { name: string; contact: string }`
  - `export const PLACEHOLDER_IDENTIDADE_AUSENTE = "(pessoa não encontrada)"`
    (mesmo texto do `orfaoPlaceholder` do backend)
  - `semearDeReservas(reservas: Reserva[]): Record<string, IdentidadePessoa>`
  - `idsNaoResolvidos(raws: { pessoaId: string }[], cache): string[]` — dedup,
    ignora `""`
  - `resolverIdentidades(ids, buscar: (id) => Promise<{name, phone}>): Promise<Record<string, IdentidadePessoa>>`
    — fetcher **injetado** (nada de importar `api` aqui, senão o Vitest precisa
    de mock de módulo); **404 grava a entrada-placeholder** (cache negativo: um
    id órfão nunca é re-tentado a cada snapshot)
  - `aplicarIdentidade(raws: RawReserva[], cache): Omit<Reserva, "aPagar">[]` —
    preenche `name`/`contact`; id ainda não resolvido → `""` nos dois.
    ⚠️ **O retorno NÃO é `Reserva[]`** (R1-B1): `Reserva.aPagar` é obrigatório
    (`types.ts:158`) e vem de `computeAPagarReserva(r, evento)` — informação que
    este módulo puro não tem. Quem acrescenta `aPagar` continua sendo o
    `$derived` de `linhas` do Caixa (`caixa/+page.svelte:180-187`), como hoje.
  **Done:** `npm run check` limpo. Sem consumidor ainda.

- [x] **Passo 22:** criar `frontend/src/lib/identidadeReservas.test.ts` —
  semeadura a partir de uma listagem; dedup de ids repetidos; **cache negativo**
  (segunda chamada não re-busca o id que deu 404); `aplicarIdentidade` com id não
  resolvido → `""`; `pessoaId` que muda entre snapshots resolve para a identidade
  nova e **nunca** mantém a anterior.
  **Done:** `just test-web` verde; coverage do arquivo alto (é módulo puro —
  entra no denominador de `src/lib/**`, threshold 70, testing.md §6).

- [x] **Passo 23:** `frontend/src/lib/api.ts` — espelhar o Go do passo 18.
  🔴 ⚠️ **O `ReservaPayload` tem de ser DIVIDIDO em dois** (R2-B3). A redação
  anterior deste passo — "`pessoaId` deixa de ser opcional na criação" **e** "no
  PATCH continua `?: string | null`" — é **impossível numa interface só**, e
  `api.ts` tem exatamente uma: `ReservaPayload` (`:168`) serve `createReserva`
  (`:474`) **e** `updateReserva` (`:484`). Obrigatório → os dois call sites de
  PATCH quebram, porque passam `patchPessoaId(...)`, que devolve
  `string | null | undefined`, e o no-op por omissão fica intipável. Opcional →
  a obrigatoriedade não é expressa em lugar nenhum e o passo não entrega nada.
  **O precedente é do próprio repo, no módulo irmão:** o agendamento resolve com
  **dois tipos** — `CreateAgendamentoPayload` (`:190`, `pessoaId: string`
  obrigatório) e `UpdateAgendamentoPayload` (`:261`, `pessoaId?: string | null`
  com o comentário longo que explica por que o `| null` é deliberado). A reserva
  passa a seguir o mesmo padrão:
  1. `CreateReservaPayload` — sem `name`/`contact`; **`pessoaId: string`
     obrigatório**; `walkIn?: boolean` (só a criação o respeita, como o
     comentário atual de `:175-177` já diz).
  2. `UpdateReservaPayload` — sem `name`/`contact`; `pessoaId?: string | null`,
     com o comentário copiado do `UpdateAgendamentoPayload` (`null` é válido no
     wire, o servidor sempre responde 400, o cliente **nunca** deve produzi-lo,
     o guard fica na tela, e `| null` existe para `patchPessoaId` typecheckar).
  3. `api.createReserva`/`api.updateReserva` trocam de tipo de parâmetro;
     `ReservaPayload` deixa de existir — **nenhum outro arquivo o importa**
     (verificado: `grep -rn "ReservaPayload" src/ e2e/` só devolve `api.ts`).
  4. `SplitReservaPayload`/`SplitSidePayload` (`:137`) perdem `name`/`contact` e
     `pessoaId?: string` ganha a nota da herança (ausente/`""` = **herda** o da
     original; nunca desvincula).
  **Done:** `npm run check` — os erros que aparecerem são as telas dos passos
  28-33 **e `src/lib/api.test.ts`** (passo 23b); anotá-los, não corrigi-los aqui.

- [x] **Passo 23b:** `frontend/src/lib/api.test.ts` — migrar os literais de
  payload (R2-B4). O arquivo **não estava em passo nenhum** nem na tabela
  §Arquivos a modificar do `Architect.md`, embora carregue quatro literais com
  `name`/`contact`: `:403` e `:436` (criação), `:459` (edição) e `:492-511`
  (divisão, com `name` nos dois lados — `:494`/`:503`).
  ⚠️ **O `npm run check` sozinho não é sensor confiável aqui:** os literais são
  atribuídos a `const payload = {…}` e só depois passados à função, então deixam
  de ser *fresh object literals* e o excess-property check do TS **não dispara**
  pelos campos a mais. O que fica vermelho é a **falta** de `pessoaId` no literal
  de criação (obrigatório desde o passo 23). Sem este passo, os testes de edição
  e de divisão ficariam **verdes asserindo `body: JSON.stringify(payload)` com um
  shape que o backend não aceita mais** — verde falso, o padrão que a
  testing.md §"Verde falso" existe para nomear.
  Cada literal perde `name`/`contact` e ganha `pessoaId`; as asserções de corpo
  passam a esperar o payload novo.
  **Done:** `just test-web` verde; nenhuma linha `name:`/`contact:` sobrando
  dentro dos literais de reserva e de divisão (as de produto e de merge
  continuam, e não se tocam).

- [x] **Passo 24:** `frontend/src/lib/types.ts` — `Reserva.name`/`.contact`
  (`:153-154`) redocumentados como derivados do catálogo, preenchidos pelo
  backend na resposta e **ausentes do documento Firestore**.
  **Done:** `npm run check` sem erro novo.

- [x] **Passo 25:** `frontend/src/lib/reservaDraft.ts` **+**
  `reservaDraft.test.ts` (mesmo passo — o campo removido é obrigatório nos
  literais):
  - `ReservaDraft` perde `name` e `contact`; `reservaDraftDirty` perde as duas
    comparações. O rascunho representa **o que a reserva persiste**, e identidade
    deixou de ser isso.
  - entra `rascunhoIdentidadeSujo(nome: string, contato: string): boolean` —
    `true` se algum dos dois tem conteúdo após `trim`. É o que impede o walk-in
    de descartar em silêncio um nome digitado no `PessoaPicker` sem `Pessoa`
    resolvida (o consumidor é o passo 32).
  - ⚠️ **13 literais** de `ReservaDraft` no arquivo de teste — linhas
    `12, 23, 35, 47, 61, 73, 81, 89, 97, 105, 113, 121, 137` no estado atual
    (`develop` `9515360`); a lista de 12 linhas da versão anterior deste passo
    estava desatualizada (R1-W2 — o mesmo erro de contagem que gerou o R2-B1 da
    P10). Conferir com `grep -n "ReservaDraft" src/lib/reservaDraft.test.ts`
    (**`-n`, não `-c`**: `-c` devolve **14**, porque conta também a linha do
    `import type`).
  **Done:** `just test-web` verde; `npm run check` sem erro **neste** arquivo.

---

### Camada: Frontend — componente de vínculo

- [x] **Passo 26:** `frontend/src/lib/components/pessoas/VinculoPessoaControl.svelte`
  — quatro mudanças, todas no mesmo componente:
  0. **Regra R2-W7 herdada da P10, não-negociável:** a correção inline endereça
     **sempre o vínculo persistido**. Entra a prop `pessoaIdPersistido: string`
     ao lado do `pessoaId` bindable (que é a seleção pendente). Quando
     `pessoaId !== pessoaIdPersistido`, a correção fica **desabilitada** e a
     identidade recém-escolhida aparece em leitura com a dica de salvar primeiro.
  1. **Sai** a ação "Desvincular" e a função `desvincular()` (`:119-121`,
     `:165-170`). ⚠️ **`frontend/src/app.html` NÃO muda** — verificado (R1-W1):
     `link_off` continua com consumidor em
     `frontend/src/lib/components/VinculoLoginDialog.svelte:98`. O que muda é o
     **comentário** de `app.html:58`, que hoje atribui a ligature só ao
     `VinculoPessoaControl` e passa a nomear o `VinculoLoginDialog` — edição de
     uma linha de comentário, ainda no dono único do subset (P10 R1-P1).
  2. **Saem** as props `snapshotName`/`snapshotContact` (`:28-29`, `:97-98`): a
     semente do rascunho do picker passa a ser a **identidade resolvida**
     (`identidadeNome`/`identidadeTelefone`), para que `Criar "<nome>"` continue
     funcionando num clique. ⚠️ `identidadeNome` é `string | null` (`:39`) —
     semear com `identidadeNome ?? ""` (R1-N3); `pickerNome` é `string`.
  3. **Entra** o bloco de correção inline: dois `TextField` (nome, telefone)
     semeados da identidade resolvida + botão **"Salvar correção da pessoa"**
     (rótulo próprio — nunca um "Salvar" genérico ao lado do outro, P10 §Risco 3)
     + snackbar de confirmação, chamando `api.updatePessoa`. Em sucesso, atualiza
     o estado local **e** chama `onIdentidadeCorrigida?.(pessoaIdPersistido, { name, contact })`.
  4. **Estado degenerado:** só o 404 precisa de tratamento (`api.getPessoa`
     atravessa a cadeia de mesclagem — `api.ts:633` —, então não existe aqui o
     "nome obsoleto de tombstone" que assombrou o agendamento, P10 §Risco 11).
     No 404: placeholder importado de `$lib/identidadeReservas` como texto morto,
     correção desabilitada, só "Trocar pessoa" oferecida.
  ⚠️ **Svelte 5 (R2-W2 da P10):** `onclick={fn}` passa o `MouseEvent` como
  primeiro argumento. Todo handler com parâmetro vai como
  `onclick={() => fn(arg)}`. Invisível a `npm run check` e ao smoke.
  ⚠️ Alvo tocável de **44px** nas ações — herdado da decisão de dispositivo
  (Reservador é mobile-first); o CSS já existe em `.acoes :global(button)`,
  estender ao botão novo.
  **Done:** `npm run check` limpo neste arquivo.

- [x] **Passo 27:** `frontend/src/lib/components/pessoas/VinculoPessoaControl.test.ts`
  — remover os casos de desvincular; acrescentar: correção inline chama
  `api.updatePessoa` com o **`pessoaIdPersistido`** (não com o pendente);
  correção **desabilitada** quando há troca pendente; `onIdentidadeCorrigida`
  emitido com o par `(id, identidade)` em sucesso; 404 → placeholder + correção
  desabilitada.
  **Done:** `just test-web` verde.

---

### Camada: Frontend — telas

- [x] **Passo 28:** `.../almoco/eventos/[id]/reservas/novo/+page.svelte` — payload
  sem `name`/`contact` (`:56-57`); `pessoaId` sempre presente (some o
  `...(pessoaId !== "" && …)` de `:62`); guarda de submit **dupla**: botão
  `disabled` enquanto `pessoaId === ""` (`:121`) **e** guarda manual no início de
  `onSubmit` com snackbar em pt-BR. Os `bind:name`/`bind:phone` do
  `PessoaPicker` continuam — viraram rascunho de criação de `Pessoa`, não campos
  da reserva; comentar isso.
  **Done:** `npm run check` limpo neste arquivo.

- [x] **Passo 29:** `.../reservas/[reservaId]/+page.svelte` — remover os
  `TextField` de nome e contato (`:137-142`) e o `onContactBlur`/`guessE164`;
  `VinculoPessoaControl` perde `snapshotName`/`snapshotContact` e **ganha**
  `pessoaIdPersistido={pessoaIdOriginal}` (`:154-157`); payload sem
  `name`/`contact` (`:98-99`); guarda de submit por `pessoaId !== ""`. O
  `patchPessoaId(pessoaIdOriginal, pessoaId)` de `:104` **não muda** — com a
  guarda, o ramo `null` deixa de ser alcançável daqui.
  **Done:** `npm run check` limpo neste arquivo.

- [x] **Passo 30:** `.../reservas/[reservaId]/dividir/+page.svelte` — os dois
  `PessoaPicker` (`:334`, `:462`) viram coletores só de `pessoaId`; `leftName`/
  `leftContact`/`rightName`/`rightContact` deixam de ir no payload (`:245-246`,
  `:267-268`) e ficam como rascunho do picker; `pessoaId` de cada lado vai
  **sempre** (some o `...(x !== "" ? … : {})` de `:264` e `:286`).
  ⚠️ **Guarda nos dois lados** (`leftPessoaId !== "" && rightPessoaId !== ""`),
  botão + guarda manual: é ela que impede a herança de virar armadilha — sem
  ela, digitar um nome novo sem selecionar zera o `pessoaId` daquele lado e o
  backend **herda a original**, atribuindo o pedido à pessoa errada sem erro
  nenhum (`Architect.md` §Abordagem 8).
  🟢 **Não estranhar `SplitSideState`** (R2-N1): os dois literais
  `satisfies SplitSideState` (`:134-136` e `:171-173`) continuam citando
  `name`/`contact` e **continuam compilando** — `SplitSideState`
  (`$lib/split.ts:20-22`) é interface própria do cálculo de `computeAPagar`, não
  o payload da API. Os dois campos ficam vestigiais ali (o cálculo não os lê);
  **não** removê-los neste passo — seria mexer em `split.ts` + `split.test.ts`,
  fora do escopo. Registrado para o Coder não achar que esqueceu um call site.
  **Done:** `npm run check` limpo neste arquivo.

- [x] **Passo 31:** `.../almoco/caixa/+page.svelte` — **resolução de identidade**
  (primeira metade; o arquivo tem 1619 linhas e o passo 32 mexe em regiões
  vizinhas — **sequenciais, nunca paralelos**):
  1. Estado novo: `identidades = $state<Record<string, IdentidadePessoa>>({})` e
     um `Set` de ids já requisitados (fora do `$state` — é controle, não
     renderização).
  2. `onMount`: disparar `api.listReservas(evento.id)` **uma vez**, em paralelo
     com o `subscribeReservas` que já existe, e semear via `semearDeReservas`.
  3. `$effect`: para cada `idsNaoResolvidos(reservasRaw, identidades)` ainda não
     requisitado, chamar `resolverIdentidades(ids, api.getPessoa)` e mesclar.
     É este ramo que cobre "troca de `Pessoa` feita em outro dispositivo": o
     `pessoaId` novo chega pelo `onSnapshot` e a identidade certa entra logo
     depois — o nome antigo **nunca** persiste na linha, porque o cache é
     indexado por `pessoaId`.
  4. As linhas passam a sair de `aplicarIdentidade(reservasRaw, identidades)`.
     `caixaTable.ts` (busca e ordenação) **não muda uma linha**.
  5. ⚠️ Manter o estado `carregando` da página até **a semeadura** chegar, não
     só até o primeiro snapshot: sem isso há uma janela em que as linhas têm
     `name === ""` e a busca por nome não acha nada (`Architect.md` §Risco 8).
     **Mecanismo concreto** (R1-W3): dois flags — `snapshotChegou` e
     `semeaduraChegou` —, com `carregando = !(snapshotChegou && semeaduraChegou)`.
     ⚠️ **São CINCO sítios de `carregando = false` hoje, não três** (R2-B5):
     `:212` (nenhum evento próximo), `:220` (catch do `onMount`), `:240`
     (primeiro snapshot), `:253` (`onError` do listener) e `:295` (catch do
     `recarregar`). Os dois primeiros são caminhos em que **a semeadura nunca vai
     acontecer** — `:212` porque não há evento, `:220` porque `listEventos`
     falhou —, então precisam setar **os dois** flags. Deixá-los de fora prende o
     Caixa em "Carregando…" no caminho normal "sem evento próximo", que é a
     regressão que este item existe para impedir, reintroduzida por um ramo não
     enumerado. Enumerar os cinco por `grep -n "carregando = false"` antes de
     começar.
     ⚠️ **O ramo de erro do `api.listReservas` é obrigatório:** `catch` →
     `semeaduraChegou = true` + snackbar em pt-BR. Sem ele, backend fora do ar
     deixa o Caixa preso em "Carregando…". O `onError` do `subscribeReservas`
     (`:250-254`) já tem o equivalente e é o modelo.
  6. ⚠️ **`recarregar()` (`:289-296`) também re-semeia** (R2-W1). Hoje só o
     `onMount` semeia; sem isto, o operador que clica "Recarregar" — o botão que
     a própria página oferece — **nunca** vê um nome corrigido em outro
     dispositivo, e o "pode levar um refresh" que a dona aceitou (`Analyst.md`,
     tabela de edge cases) viraria "só com F5". Extrair a semeadura para uma
     função chamada pelos dois, resetando os flags no início do `recarregar`.
  **Done:** `npm run check` limpo; Caixa mostra nomes com o backend de pé; sai de
  "Carregando…" com o backend fora do ar **e** no caminho "sem evento próximo"
  (verificar os dois à mão: `just dev` + `just emulators` sem `just api`, e um
  dia sem evento futuro); "Recarregar" traz nome corrigido em outra aba.

- [x] **Passo 32:** `.../almoco/caixa/+page.svelte` — **edição inline e walk-in**
  (segunda metade, depois do 31):
  1. `edNome`/`edContato` saem do estado, do `edSeed` (`:373-378`), do literal de
     rascunho (`:306-314`), do `fecharExpansao` e do payload de `salvarEdicao`
     (`:554-555`); a validação `if (!edNome.trim())` (`:539-540`) some.
     `VinculoPessoaControl` na linha expandida (`:989-992`) perde `snapshotName`
     e ganha `pessoaIdPersistido={edPessoaIdOriginal}` **e**
     `onIdentidadeCorrigida={(id, ident) => identidades = { ...identidades, [id]: ident }}`
     — sem isso, corrigir o nome na linha deixa a **própria célula "Nome"**
     exibindo o valor antigo até um refresh, e a defasagem que a dona aceitou é
     a de outro dispositivo, não a da ação que o operador acabou de fazer.
  2. Walk-in: `SEED_WALKIN_VAZIO` (`:88-95`) perde `name`/`contact`; **o payload
     do walk-in é `:622-623`** (`name: wiNome.trim()`, `contact: wiContato`)
     ⚠️ **e não `:319-320`, como a versão anterior deste passo dizia** (R2-W8):
     `:319-320` é o literal de *rascunho* do ramo walk-in de
     `expansaoAbertaSuja`, que o item 3 abaixo reescreve — dois construtos com
     conteúdo idêntico, e o número apontava para o errado (mesmo modo de falha
     do R2-B1 no Passo 4). Aqui o tipo salva (o gate do passo 23 acusa o payload
     esquecido), mas confirmar por `grep -n "wiNome.trim()"` antes de editar;
     a validação `if (!wiNome.trim())` (`:602`) vira
     `if (wiPessoaId === "")` com mensagem pt-BR; o `disabled` do botão
     (`:1132`) passa a exigir `wiPessoaId`; `wiPessoaId` vai **sempre** no
     payload (some o `...(wiPessoaId !== "" && …)` de `:629`). O botão que abre o
     editor (`:1090`) continua mostrando `wiNome || "+ Novo pedido"` — é rascunho
     do picker, e continua útil como rótulo.
  3. `expansaoAbertaSuja()` no ramo walk-in passa a ser
     `reservaDraftDirty(...) || rascunhoIdentidadeSujo(wiNome, wiContato)`.
  ⚠️ **Svelte 5 (R2-W2 da P10):** nenhum handler novo pode ser ligado como
  `onclick={fn}` se receber parâmetro — `salvarEdicao(force)` já é chamado como
  `onclick={() => salvarEdicao(false)}` desde o passo 22b da P10; não regredir.
  **Done:** `npm run check` limpo; `just test-web` verde.

- [x] **Passo 33:** `.../(print)/almoco/folha-takeout/+page.svelte` — trocar
  `fetchReservasOnce(proximo.id)` por `api.listReservas(proximo.id)` (`:40`) e o
  tipo de `reservas` de `RawReserva[]` para `Reserva[]` (`:9`, `:18`). A folha já
  é carga única sob botão "Atualizar" e já usa `api.listEventos()`; o backend já
  entrega a identidade resolvida na listagem. `folhaTakeout.ts` **não muda de
  código** — mas o doc-comment de `FolhaReserva` (`folhaTakeout.ts:16`,
  "RawReserva satisfaz isto") fica **falso** no passo 34 e é corrigido aqui, no
  passo que troca a fonte: passa a dizer que o consumidor é `Reserva` (a
  listagem já traz `name`/`contact` resolvidos) e que `RawReserva` deixou de
  satisfazer a interface (R1-W7).
  **Done:** `npm run check` limpo; a folha imprime nome e telefone.

- [x] **Passo 34:** `frontend/src/lib/realtime/reservas.ts` **+**
  `reservas.test.ts` — **o gate do frontend**:
  `RawReserva = Omit<Reserva, "aPagar" | "name" | "contact">`; `normalizeReserva`
  para de mapear os dois campos (`:104-105`); **`fetchReservasOnce` é removido**
  (`:84-92`) junto com os seus casos de teste — ficou sem chamador no passo 33
  (verificado: os únicos consumidores hoje são a própria definição e a folha).
  ⚠️ Corrigir também o doc-comment de `caixaTable.ts:5-11`, que afirma
  `RawReserva = Omit<Reserva, "aPagar">` — o **código** de `caixaTable.ts` não
  muda (`Linha` continua `Reserva`), só a frase que descreve o tipo (R1-W7).
  **Done:** `npm run check` limpo **na suíte inteira**. Qualquer erro aqui é um
  consumidor de identidade que os passos 31-33 deixaram para trás — corrigir lá,
  não afrouxar o tipo aqui.

- [x] **Passo 44:** remoção da badge "Vinculada" (decisão da dona, 2026-08-18 —
  fecha a questão em aberto do `Architect.md`): pós-P11 `pessoaId` é sempre
  não-vazio, então `vinculada` (`reservaCard.ts:42`) é sempre `true` e a
  `StatusBadge status="neutro" label="Vinculada"` (`ReservaCard.svelte:33`)
  nunca varia — indicador morto.
  1. `frontend/src/lib/components/reservaCard.ts` — remover o campo `vinculada`
     derivado (`:42`) e o import de `StatusBadge` deixa de ser necessário só por
     causa dele (conferir outros usos antes de tocar o import no `.svelte`).
  2. `frontend/src/lib/components/ReservaCard.svelte` — remover o bloco da
     badge (`:33`); manter a badge de "Check-in" (`:26`), que **varia** e
     continua com sinal.
  3. `frontend/src/lib/components/reservaCard.test.ts` — remover os dois casos
     de `vinculada` (`:83-91`).
  **Done:** `npm run check` limpo; `just test-web` verde; nenhuma referência a
  `vinculada`/"Vinculada" sobrando em `frontend/src/lib/components/`.

---

### Camada: E2E (Playwright)

- [x] **Passo 35:** `frontend/e2e/global-setup.ts` — exportar
  `seedPessoa(id: string, name: string, phone: string): Promise<void>`, ao lado
  de `clearNonFixturePessoas` (`:204`), que já é dono da limpeza. O documento
  carrega **só `name` e `phone`** — é tudo que `pessoaIdentity` lê no backend e
  que `api.getPessoa` devolve. `nameFold`/`phoneKey` ficam de fora de propósito:
  nenhum seed exercita busca por nome, e canonizar à mão criaria uma segunda
  implementação da recanonização da P9.
  ⚠️ Ids semeados **nunca** começam com `pessoa-` (`FIXTURE_PESSOA_PREFIX`,
  `:88`) — usar `e2e-pessoa-<slug>`. `clearNonFixturePessoas` os limpa; uma
  `Pessoa` de fixture mutada permanece mutada pelo resto da execução
  (`retries: 0`, sem re-seed entre arquivos).
  ⚠️ **`seedPessoa` é um helper exportado, nunca uma ação do `globalSetup`**
  (R1-N5). Seis arquivos chamam `clearNonFixturePessoas` no seu próprio
  `beforeAll` (`catalogo-pessoas`, `catalogo-pessoas-crud`, `membros`,
  `pessoas-merge`, `vinculo-editavel`, `af-atendente`) — qualquer `Pessoa`
  semeada uma vez no globalSetup seria apagada por eles no meio da execução, e as
  reservas dos arquivos seguintes cairiam em `(pessoa não encontrada)`. Cada
  arquivo semeia a sua `Pessoa` no **próprio `beforeAll`, depois de qualquer
  limpeza**. Isso é seguro porque `playwright.config.ts` fixa `workers: 1` +
  `fullyParallel: false` — os arquivos rodam em série, um `clear` de arquivo
  posterior nunca alcança um arquivo já concluído.
  **Done:** `npm run check` limpo; nenhum teste ainda usa.

- [x] **Passo 36:** cluster do Caixa — `caixa.test.ts` (5 seeds),
  `caixa-tabela.test.ts` (2), `caixa-produtos-inline.test.ts` (2),
  `caixa-split.test.ts` (2). Cada `seedReserva` chama `seedPessoa` antes,
  acrescenta `pessoaId` aos `fields` **e ao `updateMask.fieldPaths`**, e
  **remove** `name`/`contact` dos dois. As asserções de nome passam a esperar o
  nome da `Pessoa`.
  **Done:** `just e2e` verde nos quatro arquivos.

- [x] **Passo 37:** cluster de reserva/divisão. ⚠️ **Os dois arquivos NÃO têm a
  mesma mecânica** — a descrição anterior ("`reservas.test.ts` (6 seeds)… cada
  `seedReserva` chama `seedPessoa` antes, acrescenta `pessoaId` aos `fields`")
  era inacionável para o primeiro (R2-B6):

  1. **`reservas.test.ts` — zero seeds de reserva.** Verificado: as únicas
     escritas REST do arquivo (`:29` e `:90`) são de **evento**; as cinco
     ocorrências de `/reservas/` (`:233`, `:259`, `:297`, `:328`, `:378`) são
     `page.goto(.../reservas/novo)`. **Os seis testes criam reserva pela UI.**
     O trabalho aqui é de outra natureza e é o maior do passo: **cada fluxo de
     criação passa a exigir vínculo resolvido no `PessoaPicker`** antes do
     submit — sem isso o botão "Criar reserva" fica `disabled` e o POST responde
     400. Só o teste de `:375`
     ("cria Pessoa nova via PessoaPicker e vincula à reserva") já faz isso; os
     outros cinco (`:151`, `:200`, `:229`, `:255`, `:283`, mais o de override em
     `:324`) precisam ganhar o passo `Criar "<nome>"` no picker.
     ⚠️ As asserções que esperam o nome digitado continuam válidas **desde que**
     a `Pessoa` seja criada com esse mesmo nome pelo próprio picker — é o join
     que passa a alimentar o card, não o formulário.
     ⚠️ O `test.describe("override: 409 …")` (`:316`) é de **capacidade**, não de
     nome duplicado (`grep -rn "já existe uma reserva com este" e2e/` = **0
     ocorrências**), então sobrevive à remoção da checagem de nome/contato — não
     confundir os dois 409.
  2. **`divisao.test.ts` — seed de verdade**, e aí sim a mecânica prevista: o
     seed REST de `:72-73` já grava `updateMask.fieldPaths=name&contact`, que
     passa a `pessoaId` (com `seedPessoa` antes). Além disso, os dois lados
     passam a exigir vínculo no formulário (guarda do passo 30).
  **Done:** `just e2e` verde nos dois arquivos.

- [x] **Passo 38:** cluster de leitura — `folha-takeout.test.ts` e
  `fundo-caixa.test.ts` (1 seed). ⚠️ **A descrição anterior deste passo estava
  errada em dois pontos, ambos verificados** (R1-B4 / R1-W5):
  1. **`cozinha-produtos.test.ts` sai do passo.** Não semeia reserva nenhuma —
     `grep -c "/reservas/" e2e/cozinha-produtos.test.ts` = **0**; o arquivo só
     *limpa* a subcoleção no `beforeAll` e testa produtos. A tabela do
     `Architect.md` contava 1 seed. Nada a fazer nele.
  2. **`folha-takeout.test.ts` não tem nem seed de reserva nem asserção de nome
     impresso** (`grep -c "/reservas/"` = **0**; o único teste checa cabeçalho,
     `columnheader`s e ausência de AppBar). A frase "a asserção de nome impresso
     já existe e só muda de valor esperado" era falsa — e sem ela o **passo 33
     ficaria sem regressão nenhuma**, sendo a única mudança da mordida que troca
     a fonte de dados de uma tela inteira (`fetchReservasOnce`/Firestore →
     `api.listReservas`/HTTP). Este passo **acrescenta**: `seedPessoa` +
     `seedReserva` com `pessoaId` e ao menos um item de categoria takeout
     (`pote` ou `takeout-completo` — `isTakeoutItem`, senão a linha não aparece
     na folha) + asserção de que a linha impressa mostra **o nome e o telefone
     da `Pessoa`**, não o que foi semeado no documento da reserva.
  `fundo-caixa.test.ts` é mecânico: o seed ganha `pessoaId`, perde
  `name`/`contact`, e as asserções (que são sobre dinheiro) não mudam.
  **Done:** `just e2e` verde nos dois arquivos, e o teste da folha falha se o
  passo 33 for revertido.

- [x] **Passo 39:** `frontend/e2e/vinculo-editavel.test.ts` — o happy-path 1
  (`:206-240`) cria reserva **sem** `pessoaId` e asserta card sem indicador;
  isso responde 400 depois da P11. Reescrever para: criar **com** vínculo →
  abrir a edição → **trocar** a `Pessoa` → asserir que a identidade resolvida
  muda. A matriz de acesso (`:99-195`) e o happy-path 2 do agendamento
  (`:268+`) **não são tocados**.
  **Done:** `just e2e` verde no arquivo.

- [x] **Passo 40:** criar `frontend/e2e/vinculo-obrigatorio-almoco.test.ts`
  (role `almoco`, sem repetir a matriz — já existe na P10):
  1. **Criação bloqueada sem vínculo:** `/almoco/eventos/{id}/reservas/novo` →
     **adicionar ao menos um item de prato primeiro** → digitar nome **sem**
     selecionar → "Criar reserva" **desabilitado** → `Criar "<nome>"` no picker →
     botão **habilita** → submeter → o card na listagem mostra **o nome da
     `Pessoa`**.
     ⚠️ **O passo "adicionar item" não é decoração — sem ele o teste é
     tautológico e depois quebra** (R1-B5). O `disabled` de hoje já é
     `submitting || (items.length === 0 && productItems.length === 0)`
     (`novo/+page.svelte:121-122`): com o formulário vazio a primeira asserção
     passaria pelo motivo errado (falta de item, não falta de vínculo) e a
     segunda — "habilita ao resolver o vínculo" — **falharia**, porque o botão
     continuaria desabilitado por falta de item. É o mesmo formato de achado que
     o EvalReport da P10 registrou para a mensagem de 409.
  2. **Correção inline no Caixa aparece na tabela sem refresh:** reserva
     vinculada semeada → abrir a linha → corrigir o nome → "Salvar correção da
     pessoa" → a célula **Nome da própria linha** mostra o nome novo, **sem
     recarregar**. Se o `onIdentidadeCorrigida` do passo 32 for esquecido, este
     teste fica vermelho e nenhum outro fica.
  ⚠️ Escopar locators ao `.picker-area` / à linha expandida — a página tem
  outros `input[type="text"]` antes no DOM (armadilha já documentada em
  `vinculo-editavel.test.ts:230-236`).
  **Done:** `just e2e-ci` verde de ponta a ponta.

---

### Camada: Docs e estado

- [x] **Passo 41:** `docs/business-rules/almoco-fraterno/reservas.md` —
  `pessoa_id` (`:17`) deixa de ser "vínculo opcional"; **BR-ALM-RSV-002**
  (`:19`) separa explicitamente "walk-in não exige **telefone**" de "walk-in
  exige **`Pessoa`**"; **BR-ALM-RSV-022** (`:141`) e a nota de `:143` perdem a
  edição de nome/contato por lado e a menção à unicidade que deixou de existir,
  ganhando a herança de `pessoaId`; **BR-ALM-RSV-026** (`:147`, o da divisão
  estrutural — **não** o homônimo de `remaining` em `:161`) tem o mesmo trecho
  reescrito; **BR-ALM-RSV-027** (`:167`) troca "PODE ter vínculo opcional / string
  vazia = sem vínculo" por vínculo obrigatório, e o bullet de duplicidade
  (`:173`) perde a referência às checagens de nome/contato; **BR-ALM-RSV-028**
  (`:180`) fica intacta.

  🔴 ⚠️ **Mais QUATRO bullets da própria BR-ALM-RSV-027 ficam factualmente
  invertidos e a versão anterior deste passo não os citava** (R2-W5). Nenhum
  deles contém "vínculo opcional" nem "unicidade", então o *Done* antigo não os
  pegava. `docs/business-rules/` é canônico para regra de negócio neste repo —
  deixá-los é publicar o oposto do que a mordida entrega:
  - **`:169` "Setável em três momentos"** — termina em "Nos três, string
    vazia/ausente = sem vínculo". Passa a: criação e divisão exigem vínculo
    (ausente/`""` → 400 na criação; ausente/`""` = **herda a original** na
    divisão), edição preserva por omissão.
  - **`:170` "Mutável via PATCH… `null` ou `""` presente = desvincula"** — passa a
    **400 `pessoa é obrigatória`**, sem escrita (fim do desvínculo, Analyst Q7).
    O resto do bullet (no-op por omissão, três estados, audit) continua válido.
  - **`:172` sub-bullet do tombstone** — "Na criação/**divisão** … continua
    **rejeitado** com 400 (D16 intacto)". Passa a nomear a divisão do lado que
    **resolve para a canônica**, deixando só `CreateReserva` na metade que
    rejeita. Mesma correção que o Passo 42 faz no AD-045 — as duas têm de contar
    a mesma história.
  - **`:174` "Divisão — payload autoritativo"** — diz literalmente "se um lado for
    enviado sem `pessoaId`, esse lado é gravado sem vínculo (desvínculo)" e
    "**Não há fallback server-side para o `pessoaId` original**". A herança desta
    mordida **é** exatamente esse fallback. Reescrever inteiro.
  - **`:175` "Snapshot, não referência viva"** — a tese central invertida:
    "`name`/`contact` da reserva continuam string livre … **não passam a ser
    derivados ao vivo da `Pessoa` vinculada**", com o parágrafo que explica por
    que corrigir "Maira"→"Maria" **não** alcança a reserva. Passa a dizer o
    contrário, e a citar a divisão de responsabilidade da dona (`pessoaId` ao
    vivo por `onSnapshot`, identidade por HTTP com um refresh de defasagem
    aceito nas telas realtime).

  Conferir também
  `docs/business-rules/almoco-fraterno/caixa.md` **BR-ALM-CXA-005/006**
  (`:36`, `:42`): busca e coluna por nome continuam verdade, agora sobre
  identidade resolvida por HTTP — acrescentar a nota de proveniência **sem**
  mudar a regra.
  **Done:** nenhuma ocorrência de "vínculo opcional" ou de unicidade de
  nome/contato sobrando em `reservas.md`; **e** os cinco bullets nomeados acima
  (`:169`, `:170`, `:172`, `:174`, `:175`) reescritos — conferir por
  `grep -n "sem vínculo\|desvincula\|Não há fallback\|não passam a ser derivados" docs/business-rules/almoco-fraterno/reservas.md`,
  que não deve devolver nenhuma linha ainda descrevendo o comportamento antigo.

- [x] **Passo 42:** `specs/STATE.md` — **AD-046: Vínculo obrigatório no Almoço
  (P11)**: identidade da reserva vira derivada por join com `pessoas/{id}` (fim
  do snapshot próprio, revoga a Q5 da P10); resolução por HTTP com cache por
  `pessoaId` nas duas telas realtime, com `pessoaId` ao vivo e identidade não
  (decisão da dona, 2026-08-18); herança de `pessoaId` na divisão; **D16 revogada
  só para o split**, com `CreateReserva` continuando a rejeitar tombstone; fim do
  desvínculo por `PATCH` que a P10 tinha aberto. Qualificar cada decisão herdada
  com a spec de origem (lição X1 da P10 — "D7" era ambígua entre três decisões).
  Mais duas edições **fora** do bloco novo (R1-W4):
  1. **Anotar a revogação em AD-045.** `STATE.md:578` (bullet 2 do AD-045) diz
     literalmente que `CreateReserva`/**`SplitReserva`**/`CreateAgendamento`
     "continuam rejeitando tombstone com 400 (D16 intacto)" — a P11 torna isso
     falso para `SplitReserva`. Acrescentar a anotação inline no mesmo idioma já
     usado em `STATE.md:805` (`**revogada em … pela …, AD-0NN**`), **sem**
     reescrever a decisão histórica.
  2. **Corrigir o contador do topo.** `STATE.md:8` diz "Próxima entrada
     disponível: AD-045" — já está errado por um (AD-045 existe, `:572`). Passa
     a **AD-047** depois deste passo.
  **Done:** AD-046 escrito, sem renumerar nada; `STATE.md:8` diz AD-047; AD-045
  carrega a anotação de revogação parcial do D16.

- [x] **Passo 43:** `specs/ROADMAP.md` — P11 sai de pendente: linhas `:19`,
  `:24`, `:26`, `:118-124` e a seção `:135-151`. Todo spec arquivado do repo tem
  passo próprio para isto (R2-W4 da P10, que nasceu de esquecerem).
  ⚠️ Reconciliar o **nome**: `:19` e `:137` chamam a mordida de
  `forcar-vinculo-almoco`, mas o diretório do spec é
  `vinculo-editavel-almoco-obrigatorio` (R1-N2). O nome do diretório vale — é
  ele que vai para `specs/archive/`.
  **Done:** nenhuma linha do ROADMAP descreve a P11 como não iniciada.
