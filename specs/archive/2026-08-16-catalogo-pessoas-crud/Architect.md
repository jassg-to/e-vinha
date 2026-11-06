# Architect: catalogo-pessoas-crud (P9)

> Fase 2 — Decisões de design. Aprovadas antes de o código começar.
> Checklist de implementação em `tasks.md`.

## Approach

Dois verbos novos num recurso que já existe, e uma tela nova que absorve uma tela velha. Nada aqui
inaugura padrão: o `pessoas` já é um pacote `handler/service/types` completo, o PATCH com
`json.RawMessage` já tem três implementações no repo para copiar, e o `ResolveChain` que a leitura
por id precisa foi construído na P6 exatamente para ter um dono único.

O trabalho real está em três lugares onde o caminho óbvio está errado:

1. **A escrita do PATCH não pode reusar `PessoaData()`.** Esse serializador monta o documento
   **inteiro** — `roles`, `uids`, `mergedInto`, `createdBy`. É o certo para criação e para a
   mesclagem (que de fato reescreve o doc todo), e é veneno para um PATCH: uma edição de nome
   concorrente com uma atribuição de papel ou um vínculo de login sobrescreveria o outro
   silenciosamente. O PATCH grava **caminhos explícitos** via `[]firestore.Update`.
2. **A leitura precisa de transação, não de `Get` + `Update`.** Entre ler a Pessoa e gravar a
   edição, uma mesclagem concorrente pode transformá-la em tombstone. Ler-decidir-escrever dentro de
   `RunTransaction` é o que o `AD-002` já manda para esse formato, e é o que a proteção do último
   admin faz pelo mesmo motivo.
3. **A rota nova sob `/membros` não consegue alargar o próprio alcance.** O guard vive em
   `membros/+layout.svelte` e roda para toda subrota, redirecionando antes que qualquer guard de
   página autorize. A saída é reorganizar em **route group**: a guarda de `roles.membros` desce para
   um grupo `(filiacao)` que embrulha as telas de filiação, e a tela de catálogo fica irmã dela com
   guarda própria. Grupo de rota já é padrão do repo (`(app)`, `(print)`/`AD-034`) — não é invenção.

## API Contract

| Method | Route | Request body | Response | Auth |
|---|---|---|---|---|
| `GET` | `/api/v1/pessoas/{pessoaId}` | — | `200` `PessoaDetail` · `400` id vazio · `404` não encontrada · `500` cadeia corrompida | `requireCatalogo` |
| `PATCH` | `/api/v1/pessoas/{pessoaId}` | `UpdatePessoaPayload` | `200` `PessoaDetail` · `400` nome vazio/JSON inválido · `404` não encontrada · `409` tombstone | `requireCatalogo` |

**`UpdatePessoaPayload`** — `json.RawMessage` por campo (`AD-003`), não `*string`:

| Campo | Ausente | `null` | `"valor"` |
|---|---|---|---|
| `name` | no-op | **400** — nome é obrigatório | seta + recalcula `nameFold` |
| `phone` | no-op | limpa `phone` **e** `phoneKey` | seta + recalcula `phoneKey` (vazia se não-canonizável) |

Nenhum outro campo é aceito. `nicknames`, `uids`, `roles`, `createdAt`/`createdBy` e os campos de
tombstone não têm caminho de escrita nesta mordida; chave desconhecida no corpo é ignorada pelo
`encoding/json`, que é o comportamento já aceito nos outros PATCH do repo.

**`PessoaDetail`** — `*Pessoa` embutido (os campos inlinam no JSON, e `Roles` continua `json:"-"`,
que é o que impede o vazamento de papéis num endpoint de gate amplo) mais um campo irmão:

```go
type PessoaDetail struct {
    *Pessoa
    // RedirectedFrom é "" na leitura direta. Preenchido com o id PEDIDO quando
    // ele era tombstone e a cadeia resolveu para outra Pessoa — a tela precisa
    // dizer "essa pessoa foi mesclada", não trocar o registro em silêncio.
    RedirectedFrom string `json:"redirectedFrom"`
}
```

## Data Model Changes

**Nenhuma mudança de schema.** `pessoas/{id}` já tem todos os campos envolvidos. Nenhuma migração,
nenhum índice novo — a leitura é por id (`Doc().Get()`) e não emite query.

## Decisões

### D1 — Rotas no router existente, dentro do grupo que já exige `RequirePrincipal`

`pessoas.Handler.Router()` já tem um `r.Group` com `RequirePrincipal()` cobrindo `GET /` e `POST /`.
As duas rotas novas entram **nesse mesmo grupo** — fora dele o handler leria um `Principal` vazio.

**A ordem de registro no Chi é irrelevante aqui — e tentar "ordenar" quebra o gate** (R1-B1).
O estado real de `handler.go:41-47` é: o `r.Group(RequirePrincipal)` (`:41-45`) vem **primeiro**, e
`r.Mount("/merge", …)` (`:46`) + `r.Patch("/{pessoaId}/roles", …)` (`:47`) vêm **depois, fora do Group** (o merge
tem gate próprio, mais restrito). Logo é impossível ao mesmo tempo pôr as rotas novas dentro do
Group e registrá-las depois do Mount. Não tente: o Chi resolve por **prioridade de nó na trie**
(estático > regexp > parâmetro), não por ordem de registro, então `GET /pessoas/merge/preview`
casa o nó estático `merge` mesmo com `/{pessoaId}` registrado antes. Mover as rotas novas para
fora do Group para "respeitar a ordem" faria o handler ler `Principal{}` vazio e devolver **403 em
toda requisição** — falha silenciosa em teste unit que não passa pelo router.

`PATCH /{pessoaId}/roles` (já existente, fora do Group) e `PATCH /{pessoaId}` (novo, dentro)
coexistem por profundidade distinta e usam o mesmo nome de parâmetro — sem conflito de trie.

### D2 — `GET` resolve a cadeia; não devolve tombstone nem 404 mudo

Reusa `ResolveChain` (`pessoas/service.go:371`), passando `client.Doc(id).Get` como o `get`. Quatro
saídas, mapeadas assim:

| Situação | Sentinela do `ResolveChain` | Resposta |
|---|---|---|
| registro vivo, `canonicalID == id` pedido | — | `200`, `redirectedFrom: ""` |
| registro vivo, `canonicalID != id` pedido | — | `200` da Pessoa canônica, `redirectedFrom: <id pedido>` |
| id nunca existiu | `ErrPessoaNaoEncontrada` | `404` |
| **tombstone cujo `mergedInto` aponta para doc inexistente** | `ErrPessoaNaoEncontrada` | **`404`** — ver abaixo |
| cadeia circular ou > `MaxMergeHops` | `ErrCadeiaCorrompida` | `500` — dado corrompido é falha de servidor |

**O elo quebrado sai como 404, não como 500 — e o `Analyst.md` foi ajustado para dizer isso**
(R2-W1). A tabela de Edge Cases do Analyst tratava "cadeia aponta para Pessoa inexistente" e
"cadeia circular" como o **mesmo** estado terminal; o código não os iguala. `ResolveChain`
(`service.go:376-378`) devolve `ErrPessoaNaoEncontrada` no primeiro hop que dá `NotFound`, seja ele
o id pedido ou um elo do meio — só o esgotamento de `MaxMergeHops` produz `ErrCadeiaCorrompida`.
Igualar os dois exigiria mudar `ResolveChain`, que tem outros três consumidores
(`pessoasmerge`, `ResolvePrincipal`, `admin.resolverECurar`) — redesign fora desta mordida. O que
importa ao Analyst está preservado: **estado terminal, sem laço**. Só o status difere, e ambos são
honestos ("não achei a pessoa" / "os dados estão corrompidos").

**Não justificar o 404 por precedente do `pessoasmerge`** — ele mapeia `ErrPessoaNaoEncontrada`
para **400** (`pessoasmerge/service.go:119`), porque ali o id vem do corpo da requisição. Aqui vem
do path param, e 404 é o certo por conta própria (R2-N2).

**Devolver o tombstone cru seria pior que 404**: a tela mostraria um registro morto como se fosse
vivo.

### D3 — `PATCH` em `RunTransaction`, com escrita por caminho e audit no mesmo commit

```
tx.Get(ref)                        // existe?
  → NotFound                       → 404
MergedIntoFromSnap(snap) != ""     → 409 "esta pessoa foi mesclada com outra; busque novamente"
calcula updates                    // só os caminhos que mudaram + updatedAt
tx.Update(ref, updates)
tx.Create(auditRef, audit.Data(…)) // MESMO commit — AD-002
```

`tx.Update` com `[]firestore.Update` de caminhos nomeados (`name`, `nameFold`, `phone`, `phoneKey`,
`updatedAt`) — **nunca** `PessoaData()`. A mensagem de 409 é literalmente a mesma que
`CreateReserva`/`SplitReserva` já usam para tombstone, porque a operadora vê o mesmo problema.

**`parseNullableField` não existe no pacote `pessoas` e precisa ser copiado** (R1-B2). O helper é
não-exportado e vive em três cópias locais — `membros/service.go:172`, `atendimento/service.go:94`
e `admin` (como `parseRoleValue`). Cross-package não compila (símbolo minúsculo). Copiar para
`pessoas/service.go` com o mesmo comentário de precedente que as outras cópias carregam; é o padrão
declarado do repo, não duplicação acidental.

**O `GET` não entra em transação** — é leitura única, sem decisão dependente.

### D4 — No-op sem nenhum campo presente retorna antes da transação, sem audit

Se `name` e `phone` vêm ambos ausentes, o service devolve o estado atual e **não abre transação nem
grava audit**. Precedente direto: `UpdateMembro` faz o early-return por essa razão, e foi um finding
de eval (Finding 3 da `membros-anuais`) — repetir o padrão evita repetir o achado.

**Não há detecção de no-op por valor:** enviar o mesmo nome que já está lá é mutação normal e gera
audit. Comparar valores para suprimir audit esconderia tentativa de edição do histórico.

### D5 — Recanonização é a razão de existir do PATCH, e é onde ele quebra em silêncio

`name` → `FoldName(name)`; `phone` → `CanonPhone(phone)` com `phoneKey=""` quando não-canonizável.
Gravar `name` sem `nameFold` deixa a Pessoa **inencontrável pela busca** — o documento fica correto e
a operadora conclui que "sumiu". É o modo de falha central da mordida, e por isso ganha teste
dedicado que **busca** a Pessoa pelo nome novo depois de editar, em vez de só reler o documento.

### D6 — Route group `(filiacao)` — a guarda desce, a tela nova fica irmã

```
(app)/membros/
├── (filiacao)/
│   ├── +layout.svelte     ← guarda roles.membros (movida de membros/+layout.svelte)
│   ├── +page.svelte       ← movida; continua resolvendo /membros
│   └── [id]/+page.svelte  ← movida; continua resolvendo /membros/[id]
├── pessoas/
│   ├── +layout.svelte     ← guarda do catálogo (nova)
│   └── +page.svelte       ← a tela (nova)
└── +layout.svelte         ← DELETADO
```

Grupos não aparecem na URL, então `/membros` e `/membros/[id]` continuam idênticos para o usuário —
zero mudança de URL, zero link quebrado. A alternativa considerada era duplicar a guarda de
`roles.membros` inline nas duas páginas de filiação e deletar o layout; rejeitada porque guarda
duplicada é o tipo de coisa que diverge na terceira página.

A guarda nova espelha `requireCatalogo`: `almoco` **ou** `atendimento` **ou** `membros` **ou**
`gestao` presente, qualquer valor. Fica num helper compartilhado (`$lib/pessoasAcesso.ts`) em vez de
inline, para que o nav, o card do hub e a guarda leiam **a mesma função** — três cópias da mesma
disjunção divergiriam.

**A forma da guarda é cópia literal das duas existentes, incluindo o teste de `estado`** (R1-W2).
`membros/+layout.svelte` e `admin/+layout.svelte` são idênticos até a última linha:
`$effect` → `if (!browser) return` → `if (sessao.estado === "pronto" && !<condição>) goto("/")`.
O teste `estado === "pronto"` **não é decorativo**: em `estado === "sem-pessoa"` o `(app)/+layout`
já está mandando o usuário para `/espera`, e uma guarda que ignore o estado dispara um segundo
`goto("/")` concorrente. Omitir esse teste é a trava documentada em `frontend-svelte.md` §1
(2026-05-31) reaparecendo de lado.

### D7 — Nav e hub precisam da entrada nova, senão a tela é inalcançável

Buraco achado no levantamento: o nav só mostra Membros quando há `roles.membros`, então uma admin
só-`gestao` teria a rota liberada e **nenhum link para ela**. É exatamente o bug que a P8 acabou de
corrigir, reaparecendo em forma nova — liberar acesso sem entrada de navegação não é acesso.

Entrada "Pessoas" no drawer e card no hub, ambos condicionados ao **mesmo helper** do D6. A entrada
aponta para `/membros/pessoas` mesmo para quem não tem `roles.membros`; a URL conter "membros" é
consequência da organização e não afeta o alcance, que é decidido pela guarda.

**Ícone: `person_search`, e nenhum outro sem tocar `app.html`** (R1-B3). `NavItem.icon` e
`HubCard.icon` são ligatures do Material Symbols, e o `app.html:63` carrega a fonte com um
**subset explícito** (`&text=…`) mantido à mão. Um ligature fora do subset renderiza como o
**texto literal** ("groups", "contacts") — defeito visível que `lint`/`check`/`build`/`vitest`/e2e
todos deixam passar, mesma família de falso-verde do `L-001`. `person_search` já está no subset e
é semanticamente exato para "buscar uma pessoa no catálogo". Se o coder preferir outro ligature,
tem de **adicionar ao subset e ao comentário** do `app.html` no mesmo passo.

### D8 — A mesclagem vira componente antes de mudar de casa

`/admin/pessoas/+page.svelte` tem 624 linhas e três fases de fluxo. Mover isso para dentro da tela
nova produziria uma página impossível de ler. O fluxo vira `MergePessoasPanel.svelte` em
`$lib/components/pessoas/`, com o mesmo comportamento, e a tela nova o renderiza **condicionado a
`roles.gestao`** (defesa em profundidade: o gate real continua no servidor, `BR-ACL-019`).

Extrair **antes** de deletar a rota antiga, em passos separados, para que a extração seja verificável
contra a tela que ainda funciona.

**"Sem mudar comportamento" não inclui preservar o comentário de guarda** (R1-W4).
`admin/pessoas/+page.svelte:13-18` documenta hoje: *"O guard de roles.gestao vem de
admin/+layout.svelte … não duplicar aqui."* Depois da mudança de casa isso vira **falso** — o
componente passa a viver sob uma guarda que exige só `requireCatalogo`. O comentário do
`MergePessoasPanel` tem de dizer a verdade nova: quem gateia a renderização é o consumidor
(`roles.gestao`, D8) e o gate real continua no servidor (`BR-ACL-019`).

### D9 — Busca-primeiro: a tela não lista, o `PessoaPicker` acha

Sem endpoint de listagem (decisão do Analyst). A tela usa o `PessoaPicker` como localizador: ao
selecionar uma sugestão, `pessoaId` resolve e a tela carrega o detalhe via `GET`. O comportamento de
"editar o nome desvincula" do picker é **correto aqui** — nesta tela desvincular significa "voltar a
procurar", que é o que a operadora quer. É a P10 que precisa de um modo diferente, não a P9.

**`allowCreate={false}`, explicitamente** (R1-W7). A prop tem default `true`
(`PessoaPicker.svelte:47`) — omiti-la põe um botão "criar nova pessoa" no localizador de uma tela
cuja razão de existir é **eliminar** duplicatas. O precedente exato é a própria tela de mesclagem,
que passa `allowCreate={false}` por ser "seleção pura" (comentário do componente, linhas 21-25).
Criar Pessoa continua onde já está: nos forms de Atendimento, Membros e Almoço.

**O picker não emite callback de seleção** — `selecionar()` só escreve nas props `$bindable`
(`name`/`phone`/`pessoaId`). A tela reage a `pessoaId` mudar, e precisa tratar os dois sentidos:
`pessoaId !== ""` → carrega o detalhe; `pessoaId === ""` (a operadora voltou a digitar) → **descarta
o detalhe e o rascunho de edição**, senão o form fica editando uma Pessoa que não é mais a
selecionada.

### D10 — A correção de nome **não** reescreve o snapshot da reserva do Almoço

Levantado no Round 1 (R1-W3) e não coberto pelo Analyst. Das três superfícies que mostram o nome de
uma Pessoa vinculada, duas leem ao vivo e uma guarda cópia:

| Superfície | Como carrega o nome | Depois do PATCH |
|---|---|---|
| `agendamentos/{id}` (Atendimento) | **join na leitura**, nunca persistido (`atendimento/types.go:64`) | mostra o nome corrigido |
| `membros/{id}` (Membros) | **join na leitura** via `pessoaInfo`, "nunca persistidos no doc" (`membros/service.go:186-188`) | mostra o nome corrigido |
| `reservas/{id}` (Almoço) | **snapshot persistido**, string livre (`BR-ALM-RSV-027`, "Snapshot, não referência viva") | **continua com o nome antigo** |

Ou seja: a operadora que corrige "Maira" → "Maria" no catálogo conserta o Atendimento e o Membros de
graça, e a reserva do Almoço **continua exibindo o typo**. Isso é **deliberado e coerente com o
precedente**: a mesclagem também re-aponta `pessoaId` sem tocar em `name`/`contact` da reserva
(`pessoasmerge/service.go`, reconciliação). Propagar exigiria varredura cross-collection na mesma
transação — desenho da P10, não desta mordida.

**Fica registrado como non-goal explícito** no `Analyst.md` §Excluded e como nota na
`BR-ALM-RSV-027`, para que a Fase 5 não cobre uma promessa que a P9 não fez. Se a dona quiser a
propagação, é escopo novo.

## Files to Create

| Arquivo | Propósito |
|---|---|
| `frontend/src/lib/pessoasAcesso.ts` | Helper único do gate do catálogo no cliente (D6/D7) |
| `frontend/src/lib/pessoasAcesso.test.ts` | Unit do helper — a matriz de papéis |
| `frontend/src/lib/components/pessoas/MergePessoasPanel.svelte` | Fluxo de mesclagem extraído (D8) |
| `frontend/src/routes/(app)/membros/(filiacao)/+layout.svelte` | Guarda `roles.membros` movida |
| `frontend/src/routes/(app)/membros/pessoas/+layout.svelte` | Guarda do catálogo (D6) |
| `frontend/src/routes/(app)/membros/pessoas/+page.svelte` | A tela: buscar → detalhe → editar → mesclar |
| `frontend/e2e/catalogo-pessoas-crud.test.ts` | Smoke de mutação da edição (`AD-023`, `L-001`) |
| `frontend/e2e/catalogo-pessoas-alcance.test.ts` | Par D6/D7 fim-a-fim (`Step 24`), fixtures existentes |

## Files to Modify

| Arquivo | Mudança |
|---|---|
| `backend/internal/pessoas/types.go` | `UpdatePessoaPayload`, `PessoaDetail` |
| `backend/internal/pessoas/service.go` | `GetPessoaByID`, `UpdatePessoa` |
| `backend/internal/pessoas/handler.go` | Duas rotas + dois handlers no grupo com `RequirePrincipal` |
| `backend/internal/pessoas/service_test.go` | Unit: permissão sem I/O, parse, no-op |
| `backend/internal/pessoas/pessoas_integration_test.go` | Integration: GET (4 saídas) + PATCH (8 casos) |
| `frontend/src/lib/types.ts` | `PessoaDetail`, `UpdatePessoaPayload` |
| `frontend/src/lib/api.ts` | `getPessoa`, `updatePessoa` |
| `frontend/src/lib/nav.ts` | Entrada "Pessoas" pelo helper do D6 |
| `frontend/src/lib/nav.test.ts` | Matriz de alcance da entrada nova |
| `frontend/src/routes/(app)/+page.svelte` | Card "Pessoas" no hub pelo mesmo helper |
| `frontend/src/routes/(app)/admin/+page.svelte` | Remove o botão para `/admin/pessoas` |
| `frontend/e2e/pessoas-merge.test.ts` | Repontar de `/admin/pessoas` para a rota nova |
| `frontend/src/app.html` | Subset de ligatures: garantir o ícone da entrada nova; reatribuir `swap_horiz`, reavaliar `merge_type` (D7, R1-B3/R1-W9) |
| `docs/business-rules/controle-de-acesso.md` | `BR-ACL-018` passa a cobrir 5 endpoints; `BR-ACL-015` ganha a nota da primeira URL `/membros/*` alcançável sem `roles.membros` (R2-W2) |
| `docs/business-rules/almoco-fraterno/reservas.md` | `BR-ALM-RSV-027` bullet **Acesso** (lista de endpoints do gate) + nota de non-goal do D10 |
| `docs/business-rules/atendimento-fraterno/agendamentos.md` | `BR-AF-AGD-021:91` chama a mesclagem de "ferramenta **administrativa**" — deixa de ser verdade (R2-W2) |
| `.claude/conventions/frontend-svelte.md` | §1/§3: grupo `(filiacao)` e o padrão "subrota que alarga a guarda do layout hospedeiro" (AD-020) |
| `specs/STATE.md` | **`AD-043`** (grupo aninhado + guarda que alarga) — sem isso o hook de arquivamento bloqueia a mordida (R2-B1) |
| `specs/ROADMAP.md` | Linha 114: "`/admin/pessoas` vira redirect ou sai" → resolvido para **sai de vez** |

## Files to Delete

| Arquivo | Razão |
|---|---|
| `frontend/src/routes/(app)/membros/+layout.svelte` | Guarda desceu para `(filiacao)` (D6) |
| `frontend/src/routes/(app)/membros/+page.svelte` | Movida para `(filiacao)/+page.svelte` |
| `frontend/src/routes/(app)/membros/[id]/+page.svelte` | Movida para `(filiacao)/[id]/+page.svelte` |
| `frontend/src/routes/(app)/admin/pessoas/+page.svelte` | Rota sai de vez (decisão da dona) |

## Dependencies Between Steps

> **A numeração abaixo é a de `tasks.md` e foi reconciliada no Round 1 (R1-B4).** A versão anterior
> desta seção usava um rascunho de numeração fora de sincronia — falava em "Step 15 (deletar
> `/admin/pessoas`)" quando o Step 15 real é a tela, o que inverteria a ordem extrair→deletar que o
> Risco 4 existe para proteger. Se `tasks.md` for renumerado, esta seção muda junto.

- Steps 2–3 (service) dependem do Step 1 (tipos).
- Step 4 (handler) depende de 2–3.
- Steps 5–8 (testes de backend) dependem de 4.
- Steps 9–10 (`types.ts`, `api.ts`) dependem do Step 4 — o contrato precisa existir.
- Step 13 (guarda do catálogo) depende do Step 11 (helper) e do Step 12 (grupo `(filiacao)`).
- Step 15 (a tela) depende de 10 (`api.ts`), 13 (guarda) e 14 (painel de merge extraído).
- Steps 16–17 (nav, hub) dependem do Step 11 (helper).
- Step 19 (deletar `/admin/pessoas`) depende do Step 14 — **extrair antes de deletar** (D8, Risco 4).
- Step 22 (e2e de merge repontada) depende de 15 e 19.
- Step 24 (e2e de alcance) depende de 13, 15, 16.
- Step 18b (`app.html`) depende de 16–17 — o ícone tem de estar escolhido; e do 18, para saber se
  `merge_type` ficou órfão.
- Step 28 (ledger) é o **último**: o `AD-043` descreve o que de fato foi construído, e o hook de
  arquivamento (`AD-018`/`AD-019`) só libera com `specs/STATE.md` tocado.

## Parallelisation Opportunities

- Steps 1–8 (backend inteiro) e Step 12 (mover arquivos para o grupo de rota) são independentes:
  arquivos disjuntos, sem contrato compartilhado.
- Steps 25, 25b, 26, 27 (docs) não dependem de código nenhum. **Step 28 não** — ver acima.
- **Locks de arquivo:**
  - Steps 2 e 3 tocam ambos `pessoas/service.go` — serializar.
  - Steps 6, 7 e 8 tocam todos `pessoas_integration_test.go` — serializar.
  - Steps 16 e 21 tocam `nav.ts` e `nav.test.ts` — serializar.
  - Steps 16 e 17 tocam ambos o subset de `app.html` (D7) — serializar, ou concentrar a edição do
    `app.html` num dos dois.

## Risks & Open Questions

1. **Route group nested é o primeiro do repo.** `(app)` e `(print)` são de topo; `(filiacao)` dentro
   de `membros/` é aninhado. É SvelteKit padrão, mas o gate é o `npm run build` confirmando que
   `/membros` e `/membros/[id]` continuam resolvendo sem ambiguidade. **Se o build reclamar, a
   alternativa registrada é duplicar a guarda inline nas duas páginas de filiação e deletar o
   layout** — pior de manutenção, mas sem risco de roteamento.
2. **Dois guards podem correr na mesma navegação.** `(app)/+layout.svelte` (auth) e a guarda da
   subrota. O Critic deve verificar a ordem e que nenhum `goto()` reativo perdeu o `if (browser)`
   (`AD-005`/`AD-006`) — sem ele o `vite build` quebra, e é o tipo de coisa que some ao comprimir
   guards.
3. **`PessoaData()` continua existindo e continua sendo o caminho certo para criação e merge.** O
   risco é o coder reusá-lo no PATCH por parecer o serializador canônico. O teste que blinda isso é
   editar o nome de uma Pessoa **que tem `roles` e `uids` preenchidos** e verificar que ambos
   sobreviveram — sem essa asserção, o clobber passa verde.
4. **A extração do `MergePessoasPanel` é refactor sem rede.** O e2e de merge existente
   (`pessoas-merge.test.ts`) é a rede, mas ele aponta para a rota velha até o Step 17. Ordem
   importa: extrair (13) → tela nova (12) → repontar e2e (17) → deletar rota velha (15). Rodar o e2e
   contra a rota velha logo após a extração é o que prova que o componente não regrediu.
5. **`redirectedFrom` só é observável se alguém guardar um id que virou tombstone.** Nenhuma tela da
   P9 produz esse estado sozinha — o teste precisa mesclar duas Pessoas e **depois** pedir a
   absorvida. Sem esse arranjo o campo fica não-exercitado e o `ResolveChain` no `GET` vira código
   morto verde.
6. **O helper de acesso é a única cópia — se divergir, diverge em três lugares.** Guarda, nav e hub
   leem a mesma função de propósito (D6). O Critic deve verificar que nenhum dos três reimplementou
   a disjunção inline.
7. **`BR-ALM-RSV-027`: a frase que o rascunho deste Architect citava não existe** (corrigido no
   Round 1, R1-W8). `grep -rn "write-once" docs/` não retorna nada — a regra
   (`docs/business-rules/almoco-fraterno/reservas.md:167-176`) nunca disse "o catálogo é write-once
   para identidade". O que de fato envelhece nela é o bullet **Acesso** (linha 174), que enumera o
   gate `requireCatalogo` como valendo para "os endpoints de busca/criação (`GET /pessoas`,
   `POST /pessoas`)" e passa a estar incompleto. `pessoaId` da *reserva* continua imutável via PATCH
   — a P9 não mexe nisso, e a redação tem de deixar isso explícito para não sugerir o contrário
   (isso é P10). É também onde entra a nota de non-goal do D10.
8. **O subset de ligatures do `app.html` é o sensor que nenhum gate cobre** (R1-B3). É lista
   manual; ícone fora dela vira texto literal na tela e passa por `lint`, `check`, `build`, `vitest`
   e e2e. Verificar a olho no browser durante o Step 16/17, não só nos sensores.

## Architect Checklist

- [x] Approach fits existing project patterns
- [x] API contract defined before any code
- [x] Schema changes identified (explicitly none)
- [x] Auth and ownership checks included in plan
- [x] No step requires modifying multiple unrelated files
- [x] Parallelisation opportunities and file locks declared
- [x] Notification/event needs considered (nenhum — sem estado ao vivo afetado)
