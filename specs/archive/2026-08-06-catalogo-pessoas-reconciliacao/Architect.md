# Architect: Reconciliação do catálogo de pessoas (P6)

> Fase 2 — decisões de design. Aprovadas antes de a implementação começar.
> O checklist de implementação está em `tasks.md`.

## Approach

A P4 construiu a varredura de retardatários e a P5 acrescentou `users` como 5º write path da
transação principal — mas **não** ao sweep. A P6 fecha essa assimetria e trata a consequência:
um login preso num tombstone.

O trabalho se divide em três frentes que se tocam em exatamente um ponto (a cadeia `mergedInto`):

1. **Varredura completa** — `reconcileRound` passa a cobrir 4 classes de referência em vez de 2,
   e o resíduo passa a ser um `Referencias` por tipo em vez de um `int`.
2. **Seguir a cadeia** — `ResolvePrincipal` (autoriza, **não** grava) e `SyncUser` (grava, cura)
   passam a atravessar `mergedInto` até o registro vivo, com a mesma função.
3. **Saída para quem ficou preso** — `POST /auth/reresolve` cura o ponteiro sem registrar login,
   e o SPA para de retentar contra o mesmo ponteiro: escala para a re-resolução e, se ela não
   resolver, para num estado honesto em vez de laço indefinido.

Nada disso inventa padrão novo. A cadeia já existe (`pessoasmerge.resolveTombstoneChain`), o
sweep já existe, o gate `/auth/sync`-fora-do-`RequirePrincipal` já existe, e o estado explícito
de sessão (`SessaoEstado`) já existe — a P6 estende cada um deles.

---

**D1 — A cadeia `mergedInto` vira função exportada de `pessoas`, com um único dono.**

Hoje `resolveTombstoneChain` é privada de `pessoasmerge` ([`service.go:118`](../../backend/internal/pessoasmerge/service.go#L118)).
A P6 acrescenta **dois** consumidores novos — `pessoas.ResolvePrincipal` e `admin.SyncUser` —
e `pessoas` não pode importar `pessoasmerge` (a hierarquia é `pessoas ← … ← pessoasmerge ← admin`,
P5/D3). Uma terceira cópia do laço de hops seria a divergência esperando acontecer, justamente na
função cuja correção decide se alguém entra no app.

Sobe para `pessoas`, exportada, com **erros sentinela** em vez de `*HTTPError` (o pacote `pessoas`
não pode impor o status HTTP dos outros dois):

```go
var (
    ErrPessoaNaoEncontrada = errors.New("pessoa não encontrada")
    ErrCadeiaCorrompida    = errors.New("cadeia de mesclagem corrompida")
)

const MaxMergeHops = 5

// get abstrai o modo de leitura: client.Doc().Get() fora de tx, tx.Get() dentro.
func ResolveChain(get func(id string) (*firestore.DocumentSnapshot, error), id string) (
    canonicalID string, snap *firestore.DocumentSnapshot, err error)
```

Os três consumidores mapeiam os sentinelas para o que cada um precisa:

| Consumidor | `ErrPessoaNaoEncontrada` | `ErrCadeiaCorrompida` | Grava? |
|---|---|---|---|
| `pessoasmerge` (Preview/Merge) | `*HTTPError{400, "pessoa não encontrada"}` | `*HTTPError{500, "cadeia de mesclagem corrompida"}` | — |
| `pessoas.ResolvePrincipal` | `Principal{}` (nega, 403 no `RequirePrincipal`) | `Principal{}` (nega) | **nunca** |
| `admin` (`SyncUser` / `ReresolveSessao`) | cai no caminho de cura | idem | sim |

`MaxMergeHops = 5` preserva o teto defensivo existente. Ele cobre os dois casos da tabela de edge
cases de uma vez: cadeia longa demais **e** laço (`A → B → A` esgota os hops).

> **Por que o teto e não detecção de ciclo por conjunto visitado:** o invariante de profundidade é
> 1 (`mergedInto` sempre aponta para registro vivo — P4/D11); o teto existe só para que dado
> corrompido não vire laço infinito. Um `map[string]bool` de visitados custa mais e responde a
> mesma coisa. Se um dia o invariante cair, o teto ainda protege.

**D2 — Autorizar segue, nunca grava. `ResolvePrincipal` atravessa a cadeia e usa os papéis do
registro vivo.**

`ResolvePrincipal` ([`pessoas/service.go:353`](../../backend/internal/pessoas/service.go#L353))
hoje lê `users/{uid}` → `pessoaId` → `pessoas/{id}` e devolve `Principal{}` se o doc não existe.
Passa a chamar `ResolveChain` no lugar do `Doc(pessoaID).Get(ctx)` cru. O `Principal.PessoaID`
resultante é o **canônico**, não o do ponteiro — é ele que vai virar `createdBy` e `actorPessoaId`
de audit, então gravar a autoria no tombstone seria o mesmo defeito com outra roupa.

> **Leitura do "não muda nenhuma regra de autorização" do Analyst (R2-N2).** O Analyst §Excluído diz
> que BR-ACL-010/018/019 ficam como estão, mas o Delta §MODIFIED (linha 19) e este D2 **mudam sim o
> resultado** da autorização para um login pousado num tombstone: antes negava, agora concede o
> acesso da pessoa viva. Os dois não se contradizem de fato — o Analyst fala de *quem pode o quê*
> (nenhum papel novo, nenhum papel concedido a mais), o Delta fala de *como o sujeito é encontrado*.
> Vale a nota porque a frase do Analyst, lida sozinha, promete mais imobilidade do que a fatia tem.

Erro de cadeia (não encontrada, corrompida, laço) → `Principal{}` → 403 em `RequirePrincipal`.
**Nunca** conceder por omissão (Analyst §Resolução de identidade), e **nunca** gravar: a postura da
P5 (Architect Riscos §3) fica intacta — curar no caminho de autorização mascara defeito.

**D3 — Curar escreve, e a cura é uma só, compartilhada por dois caminhos.**

`SyncUser` (login) e `ReresolveSessao` (re-resolução sob demanda) precisam do mesmo conserto.
Duplicar seria repetir exatamente o erro que o D1 evita, num código com escrita. Sai um helper
tx-escopado em `admin`:

```go
// resolverECurar roda DENTRO de uma tx já aberta. Devolve a identidade viva e
// se algo foi consertado. Toda leitura antes de toda escrita (regra da tx Go).
func (s *Service) resolverECurar(ctx context.Context, tx *firestore.Transaction,
    uid string, existing *UserDoc) (out *SessaoDoc, curou bool, err error)
```

Três consertos, todos condicionais e todos na **mesma** tx do chamador:

1. **Ponteiro obsoleto** — `pessoaId` leva a tombstone → `tx.Update(users/{uid}, pessoaId = canônico)`.
2. **Vínculo ausente** — `uid ∉ pessoas/{canônico}.uids` → `tx.Update(pessoas/{id}, uids = uids ∪ {uid})`.
3. **Audit** — se (1) ou (2) escreveu, um `audit.Data(...)` na mesma tx (AD-002).

Nada obsoleto ⇒ **zero escritas, zero audit** (Analyst: "Rodada que não escreve não audita";
"Re-resolução é acionada e nada estava obsoleto → operação inócua").

Cadeia que não termina em registro vivo ⇒ `curou = false`, `out = nil`, sem erro: cada chamador
decide (o login cria Pessoa nova, a re-resolução responde 409 — D6).

**`LastLoginAt` do `out` é o valor LIDO de `users/{uid}`, nunca `now` (R1-W3).** Os dois chamadores
querem coisas diferentes e o helper não pode escolher por eles: `SyncUser` grava
`lastLoginAt = now` e **sobrescreve** o campo do `out` depois; `ReresolveSessao` devolve o `out`
como veio. Se o helper carimbasse `now`, `/auth/reresolve` responderia um `lastLoginAt` que não
está no banco — mentira no wire exatamente no campo que motivou o endpoint a existir (D6).

> **O conserto (2) não é detalhe.** O edge case do Analyst é explícito: ponteiro certo + login fora
> de `pessoas/{id}.uids` ⇒ o backend autoriza normalmente e o SPA **não consegue ler** — a rule
> `request.auth.uid in resource.data.uids` ([firestore.rules](../../firestore.rules)) nega. O
> sintoma é idêntico ao do ponteiro obsoleto e a pessoa fica presa com um ponteiro "correto".
> Consertar (1) sem (2) é entregar meia cura.

**Ator do audit:** a Pessoa canônica resolvida (`actorPessoaId = actorNome = ` da pessoa viva),
`entityType = "pessoa"`, `targetId` = a pessoa canônica. Não há `Principal` neste caminho — ele roda
antes de existir um — e o sistema agiu em nome daquele login. Ação em pt-BR, nomeando o registro
absorvido de origem para a auditoria ser rastreável até a mesclagem que causou.

**D4 — `SyncUser` ganha um quarto caminho, entre os dois que já existem.**

Ordem dos casos em [`admin/service.go:95`](../../backend/internal/admin/service.go#L95) passa a ser:

| Caso | Hoje | Depois |
|---|---|---|
| uid inédito | cria Pessoa + user | inalterado |
| `pessoaId` válido e **vivo** | só `lastLoginAt` | `lastLoginAt` + garantia de vínculo (D3.2) |
| `pessoaId` válido e **tombstone** | só `lastLoginAt` — **o bug** | `resolverECurar` + `lastLoginAt` |
| `pessoaId` ausente / doc inexistente | cria Pessoa nova, `roles: {}` | inalterado |

O caminho novo é o terceiro. Os outros três só mudam no que herdam do D3.

**D5 — A varredura cobre 4 tipos; membro tem regra própria; resíduo é medido por tipo.**

`reconcileRound` ([`service.go:538`](../../backend/internal/pessoasmerge/service.go#L538)) passa a
ler e re-apontar, na mesma tx da rodada:

| Tipo | Query | Re-aponta quando |
|---|---|---|
| Reserva | `CollectionGroup(reservas).Where(pessoaId==dup)` | sempre (inalterado) |
| Agendamento | `Collection(agendamentos).Where(pessoaId==dup)` | sempre (inalterado) |
| **Login** | `Collection(users).Where(pessoaId==dup)` | sempre — **novo** |
| **Membro** | `Collection(membros).Where(pessoaId==dup)` **e** `…==target` | **só se o target não tem nenhum** — **novo** |

**A regra do membro, exatamente.** Se o target já tem registro de membro, a rodada **não escreve
nada** para o membro retardatário e ele conta como resíduo do tipo `membros`. Re-apontar criaria
dois registros de filiação para a mesma pessoa — o mesmo estado que `CreateMembro` rejeita com 409
([`membros/service.go:382`](../../backend/internal/membros/service.go#L382)) — e consolidar exige
as escolhas de origem (`endereco`, `autorizaImagem`) que só existem na tela da mesclagem.

**No máximo um membro re-apontado por rodada**, e só quando o target tem zero. Se por dado sujo a
duplicata tiver dois, o segundo vira resíduo em vez de virar o problema que a regra existe para
evitar. Escolha estrutural, não estética: `if len(membroTarget) == 0 && len(membroDup) > 0 →
re-aponta membroDup[0]`.

**O re-apontamento de login também une o uid.** Pelo mesmo motivo do D3.2: um login retardatário
nunca esteve em `pessoas/{dup}.uids` (ele chegou depois da leitura), então a união que a transação
principal faz não o alcança. A rodada acumula os uids dos logins que re-apontou e faz **um**
`tx.Update(pessoas/{target}, uids = uids ∪ {…})` — uma escrita por rodada, não uma por login.
Sem isso a varredura conserta o ponteiro e a pessoa continua sem conseguir ler o próprio registro.

> **Ler `pessoas/{target}` dentro da rodada é obrigatório** para calcular a união — e é leitura,
> então vem **antes** de qualquer escrita da tx (regra do client Go, a mesma que
> [`service.go:266`](../../backend/internal/pessoasmerge/service.go#L266) já respeita). A rodada só
> escreve esse `tx.Update` quando há login retardatário; rodada limpa continua com zero escritas.

**D6 — `POST /auth/reresolve`: cura sem registrar login.**

Reusar `/auth/sync` foi descartado pelo Analyst com motivo concreto: ele marca `lastLoginAt`, campo
**exibido na tela de espera** ("Cadastrado em…", e o `elapsed()` que a operadora lê como sinal de
atividade) e usado para decidir a quem cobrar acesso. Re-resolver não é logar.

| | `/auth/sync` | `/auth/reresolve` |
|---|---|---|
| Escreve `lastLoginAt` | sim | **não** |
| Cria Pessoa quando não há | sim | **não** — 409 |
| Cura ponteiro/vínculo | sim (D4) | sim |
| Gate | auth middleware, fora do `RequirePrincipal` | idem |
| Resposta | `SessaoDoc` | `SessaoDoc` |

Fica ao lado de `/auth/sync` no `admin.Router()`, **fora** do `Group` de `RequirePrincipal` — o
chamador é exatamente quem não tem `Principal` resolvível. O `InjectPrincipal` de `/api/v1` roda e
não barra (P5/D11); o `uid` vem de `mw.UIDFromContext`.

**Por que 409 e não 404 quando não há Pessoa:** `users/{uid}` existe, o token é válido, o login é
real — o que está errado é o **estado**, não o recurso. 404 diria "esse login não existe", que é
falso e manda o SPA para o caminho errado. A mensagem em pt-BR precisa dizer o que fazer:
`"não foi possível resolver a identidade deste login — faça login novamente"`. E a re-resolução
**não cria Pessoa**: criar é do caminho de login, e um endpoint sem `RequirePrincipal` que cria
Pessoa é superfície nova que o Analyst não pediu.

**D7 — Resíduo passa a ser `Referencias`, e `Referencias` ganha `logins`.**

`MergeResult.ResiduoPendente int` → `Residuo Referencias`. Um `int` que soma reserva com login é
exatamente a informação inútil que o Analyst aponta: "1 resíduo" pode ser "uma reserva ficou solta"
(irrelevante hoje) ou "uma voluntária está trancada fora do app" (urgente agora).

`Referencias` ganha `Logins int` e passa a servir os três usos com o mesmo shape — `Preview.Referencias`
(o que existe antes), `MergeResult.Reapontadas` (o que foi movido), `MergeResult.Residuo` (o que
sobrou). Um tipo só, três papéis, sem tradução entre eles. O `Preview` passa a contar `users` também,
o que a operadora nunca teve e é informação legítima antes de confirmar.

**Quebra de contrato consciente:** `residuoPendente` sai do wire. Não há cliente além deste SPA, e
manter os dois seria carregar um campo que mente por composição.

**D8 — Teto de escritas vale para a rodada, não só para a transação principal.**

Hoje `checkOperacaoTeto` guarda só a tx principal (P4/D7). Com 4 tipos + união de uids + audit, uma
rodada pode passar de 500 escritas e ser rejeitada pelo Firestore com um erro opaco. O invariante
"Nenhuma escrita parcial" (Analyst §Regras) se mantém de qualquer jeito — a tx aborta inteira —
mas o **motivo** vira ruído. A rodada checa o teto antes de escrever e devolve erro; o `sweep`
quebra o laço, mede o resíduo real e reporta. Falha alta e legível, não silêncio.

**D9 — A transação principal também une os uids dos logins que re-aponta.**

Achado ao ler o código com a lente do D3.2:
[`service.go:365`](../../backend/internal/pessoasmerge/service.go#L365) une `target.UIDs` com
`duplicate.UIDs`, e a linha 401 re-aponta os `userSnaps` — mas se um `users/{uid}` apontava para a
duplicata **sem** que o uid estivesse em `duplicate.uids` (drift já possível hoje), depois do merge
o uid não está em Pessoa nenhuma. Como `target` já está sendo escrito, unir os uids dos `userSnaps`
não custa escrita adicional. Uma linha, fecha um edge case da tabela do Analyst na origem.

**D10 — O SPA escala em vez de retentar, e tem um estado terminal.**

Hoje o `onError` de [`pessoaDoc.ts:45`](../../frontend/src/lib/stores/pessoaDoc.ts#L45) faz
`set(null)` → `currentPessoaId = null` → `setTimeout(refreshUserDoc, 500)`. Com o ponteiro obsoleto,
`refreshUserDoc()` relê o **mesmo** `pessoaId`, reanexa no doc negado, falha de novo: 2 tentativas
por segundo, para sempre. É o cenário do L-010 com uma causa que não se resolve sozinha — território
que a lição manda desenhar em torno, não retentar.

Escada de recuperação, com espaçamento e teto (Analyst §Regras: "Toda retentativa tem espaçamento"):

| Falha consecutiva | Espera | Ação |
|---|---|---|
| 1ª | 500 ms | `refreshUserDoc()` — hiccup transitório de propagação (o caso do L-010) |
| 2ª | 1500 ms | `api.reresolverSessao()` → `refreshUserDoc()` — o ponteiro pode estar obsoleto |
| 3ª | — | para. Estado terminal `irrecuperavel` |

O contador zera a cada snapshot bem-sucedido e a cada troca de `pessoaId` — um `pessoaId` novo é uma
identidade nova, não a continuação da falha anterior.

> **O contador é chaveado pelo *valor* do `pessoaId`, nunca pelo evento de `attach()` (R1-B2).** O
> `onError` de hoje zera `currentPessoaId` de propósito — é o conserto do L-010, sem ele a
> subscription compara `userDoc.pessoaId !== currentPessoaId`, dá falso e o listener quebrado nunca
> reabre. Consequência: **todo** reattach depois de uma falha se apresenta como "troca de
> `pessoaId`". Um contador que resete no evento volta a 0 a cada falha, nunca chega a 3, e a escada
> vira um laço infinito com espaçamento — o mesmo defeito da P6, com 500 ms de cortesia. Guardar
> `ultimoPessoaIdComFalha: string | null` e só zerar quando `pessoaId !== ultimoPessoaIdComFalha`.

**O sinal terminal precisa de um canal próprio (R1-B1).** `pessoaDocStore` é
`Readable<PessoaDoc | null>` e `set(null)` já carrega três significados (doc não existe, `detach()`,
erro de listener); `sessao.ts` mapeia `latestPessoaRoles === null` → `"carregando"`
([sessao.ts:79](../../frontend/src/lib/stores/sessao.ts#L79)). Empilhar um quarto significado em
`null` é literalmente o L-008 outra vez. `pessoaDoc.ts` passa a exportar um segundo store:

```ts
// true quando a escada esgotou as tentativas e o listener desistiu. Zera em
// todo attach bem-sucedido e em toda troca real de pessoaId.
export const pessoaDocFalhaStore: Readable<boolean>;
```

`sessao.ts` subscreve os dois e checa a falha **antes** do ramo `latestPessoaRoles === null`, senão
o estado terminal fica escondido atrás de `"carregando"`.

**Por que a re-resolução destrava sem novo login:** ela escreve `users/{uid}.pessoaId` no backend; o
`onSnapshot` de `users/{uid}` (que **não** está quebrado — a rule de `users` é `uid == uid`, imune ao
merge) emite o valor novo, e o listener encadeado existente (`userDocStore.subscribe`, D9 da P5)
reanexa em `pessoas/{novo}` sozinho. Nenhuma fiação nova: o mecanismo já está lá, só faltava alguém
consertar o ponteiro. O `refreshUserDoc()` explícito é rede para a aba que não recebeu a emissão.

**D11 — `SessaoEstado` ganha `"irrecuperavel"`.**

Sem um quarto estado, "desisti de ler a Pessoa" é indistinguível de "ainda carregando" e o SPA fica
em "Carregando perfil…" para sempre — o resultado que o Analyst proíbe ("nunca ficar em ciclo
indefinido nem em carregamento perpétuo"). É exatamente a forma do L-008 (dois significados no mesmo
valor) e a resposta é a mesma que a P5 já usou: estado explícito.

```ts
export type SessaoEstado = "carregando" | "sem-pessoa" | "pronto" | "irrecuperavel";
```

`(app)/+layout.svelte` renderiza, para `irrecuperavel`, uma tela honesta em pt-BR com botão **Sair**
— reusando o `.splash-escape` que já existe para o escape de 4 s, agora sem timer, porque aqui não
há dúvida de que travou. O guard de rota ignora `irrecuperavel` (não redireciona para `/espera`):
não sabemos os papéis, então mandar para a tela de espera seria afirmar "você não tem acesso", que é
justamente a mentira que a P6 existe para acabar.

**D12 — O botão da tela de espera re-resolve antes de reler (altera BR-AUTH-012).**

`handleRefresh` passa a ser `refreshToken()` → `api.reresolverSessao()` → `refreshUserDoc()` →
`refreshPessoaDoc()`. Sem o primeiro passo o botão relê o mesmo ponteiro obsoleto indefinidamente —
e é o único caminho de recuperação que a pessoa presa tem na mão.

A re-resolução falhando **não** aborta os dois `refresh` seguintes: o caso comum é nada estar
obsoleto, e a pessoa aperta o botão para ver se ganhou papéis. O 409 (login sem Pessoa) vira
snackbar em pt-BR — honesto, não silencioso.

---

## API Contract

| Method | Route | Request body | Response | Auth |
|---|---|---|---|---|
| `POST` | `/api/v1/auth/reresolve` | — (vazio) | `200 SessaoDoc` · `409 {error}` se a identidade não resolve · `404 {error}` se `users/{uid}` não existe | Firebase ID token. **Sem** `RequirePrincipal` |
| `POST` | `/api/v1/pessoas/merge` | `MergePessoasPayload` (inalterado) | `200 MergeResult` — **`residuo: Referencias` substitui `residuoPendente: number`** | `roles.gestao` presente |
| `GET` | `/api/v1/pessoas/merge/preview` | — | `200 MergePreview` — **`referencias` ganha `logins`** | `roles.gestao` presente |

`SessaoDoc` é o shape já existente (`uid`, `pessoaId`, `nome`, `roles`, `createdAt`, `lastLoginAt`).
Em `/auth/reresolve`, `lastLoginAt` vem do documento **sem ser reescrito**.

```go
type Referencias struct {
    Reservas     int `json:"reservas"`
    Agendamentos int `json:"agendamentos"`
    Membros      int `json:"membros"`
    Logins       int `json:"logins"` // novo
}

type MergeResult struct {
    // … inalterado …
    Reapontadas Referencias `json:"reapontadas"`
    Residuo     Referencias `json:"residuo"` // era ResiduoPendente int
}
```

## Data Model Changes

**Sem mudança de schema.** Nenhum campo novo em `pessoas`, `users`, `membros`, `agendamentos` ou
`reservas`; nenhum índice novo (todas as queries da varredura são igualdade single-field, já
usadas hoje). Nenhuma migração, nenhum backfill (Analyst §Excluído).

**`firestore.rules` inalterado.** A regra de `pessoas` (`uid in resource.data.uids`) é justamente o
que a cura passa a satisfazer — o conserto é no dado, não na regra. A regra de `users`
(`request.auth.uid == uid`) já é imune ao merge, e é por isso que o D10 funciona.

## Files to Create

| File | Purpose |
|---|---|
| `backend/internal/admin/reresolve_service.go` | `ReresolveSessao` — cura sob demanda sem `lastLoginAt` (D6) |
| `backend/internal/admin/reresolve_integration_test.go` | Cobertura de `ReresolveSessao` contra emulador |
| `backend/internal/pessoas/chain_test.go` | Unit de `ResolveChain` (hops, laço, não encontrada) sem emulador |

## Files to Modify

| File | Change |
|---|---|
| `backend/internal/pessoas/service.go` | `ErrPessoaNaoEncontrada`/`ErrCadeiaCorrompida`/`MaxMergeHops`/`ResolveChain` (D1); `ResolvePrincipal` segue a cadeia (D2) |
| `backend/internal/pessoasmerge/service.go` | `resolveTombstoneChain` delega a `pessoas.ResolveChain`; Preview conta logins; tx principal une uids (D9); `reconcileRound`/`reconcileSweep` cobrem 4 tipos e medem resíduo por tipo (D5) |
| `backend/internal/pessoasmerge/types.go` | `Referencias.Logins`; `MergeResult.Residuo` no lugar de `ResiduoPendente` (D7) |
| `backend/internal/pessoasmerge/merge.go` | `contarOperacoesRodada` + teto na rodada (D8) |
| `backend/internal/admin/service.go` | `resolverECurar` (D3); `SyncUser` cura tombstone e garante vínculo (D4) |
| `backend/internal/admin/handler.go` | `POST /auth/reresolve` fora do `Group` de `RequirePrincipal` (D6) |
| `frontend/src/lib/types.ts` | `Referencias.logins`; `MergeResult.residuo` (D7) |
| `frontend/src/lib/api.ts` | `reresolverSessao()` (D6) |
| `frontend/src/lib/stores/pessoaDoc.ts` | Escada de recuperação com espaçamento, teto e escalada; exporta `pessoaDocFalhaStore` (D10/R1-B1) |
| `frontend/src/lib/stores/sessao.ts` | `"irrecuperavel"`, alimentado por `pessoaDocFalhaStore` (D11/R1-B1) |
| `frontend/src/routes/(app)/+layout.svelte` | Tela honesta para `irrecuperavel`; guard ignora o estado (D11) |
| `frontend/src/routes/(print)/+layout.svelte` | Ramo para `irrecuperavel` — hoje cai no `{:else}` e imprime com `roles: {}` (R2-N1) |
| `frontend/src/routes/(app)/espera/+page.svelte` | Botão re-resolve antes de reler (D12) |
| `frontend/src/routes/(app)/admin/pessoas/+page.svelte` | Resíduo discriminado por tipo em pt-BR (D7) |
| `docs/business-rules/auth.md` | **BR-AUTH-011** reescrita (a regra que hoje documenta a retentativa sem teto — R2-W1); nota em **BR-AUTH-010**; **BR-AUTH-012** reescrita; BR nova para `/auth/reresolve` |
| `docs/business-rules/controle-de-acesso.md` | Resolução segue `mergedInto`; nota em BR-ACL-010 |
| `specs/STATE.md` | ADs da P6 + fechamento no ROADMAP |

**Testes tocados:** `pessoas/service_test.go`, `pessoas/pessoas_integration_test.go`,
`pessoasmerge/reconcile_integration_test.go`, **`pessoasmerge/merge_integration_test.go`**,
`pessoasmerge/merge_test.go`, `pessoasmerge/service_test.go`, `admin/service_integration_test.go`,
`admin/handler_test.go`, `frontend/src/lib/stores/pessoaDoc.test.ts`, `sessao.test.ts`,
`api.test.ts`, `frontend/e2e/espera.test.ts`, `frontend/e2e/pessoas-merge.test.ts`.

> **Quatro arquivos de teste quebram na compilação/import antes de qualquer asserção nova.** Não são
> "testes a atualizar depois" — são pré-requisitos do step que muda a assinatura:
>
> | Arquivo | O que quebra | Dono |
> |---|---|---|
> | `pessoasmerge/merge_integration_test.go:351` | lê `result.ResiduoPendente`, apagado pelo Step 4 | Step 20 (R1-B3) |
> | `pessoasmerge/reconcile_integration_test.go:151,221` | destrincham **3** retornos de `reconcileSweep`, que passa a devolver 2 | Step 9 (R2-B1) |
> | `frontend/src/lib/stores/sessao.test.ts:48` | `vi.mock` **substitui** o módulo `pessoaDoc`; sem `pessoaDocFalhaStore` na factory, o module init de `sessao.ts` roda sobre `undefined` e o arquivo inteiro morre no import | Step 34 (R2-B2) |
> | `frontend/src/lib/stores/pessoaDoc.test.ts:27-40` | o Step 28 faz `pessoaDoc.ts` importar `$lib/api` → `$app/navigation` + `$lib/stores/auth` → `$lib/firebase`, nenhum deles mockado | Step 33 (R2-B3) |
>
> Mais brando, mas do mesmo tipo: `frontend/src/lib/api.test.ts:626,649`, cujas fixtures trazem
> `referencias` sem `logins` e `residuoPendente: 0` (R1-W2) — falha em `npm run check`, não no import.
>
> **Efeito colateral do import novo em `pessoaDoc.ts` (R2-B3):** `apiFetch` faz `goto("/login")` em
> 401. Um 401 dentro da escada de recuperação passa a navegar a partir de um store. É o
> comportamento certo (token morto ⇒ login), mas é fiação nova entre camadas — vale o comentário no
> código.

## Dependencies Between Steps

- **Step 2 e Step 3 dependem do Step 1** — `ResolveChain` precisa existir antes de os dois
  consumidores a chamarem.
- **Steps 11-14 dependem do Step 1** — a cura atravessa a mesma cadeia.
- **Step 12 depende do Step 11** e **Step 13 depende do Step 11** — `SyncUser` e `ReresolveSessao`
  compartilham `resolverECurar`.
- **Step 14 depende do Step 13** — a rota precisa do método.
- **Steps 8-10 dependem do Step 4** — a varredura devolve `Referencias`, que precisa ter `Logins`.
- **Step 9 depende do Step 8**, **Step 10 depende do Step 9** — sweep chama round, `Merge` chama sweep.
- **Step 8 depende do Step 5** — a rodada checa o teto que o Step 5 cria.
- **Steps 15-25 (testes de backend) dependem dos steps que cobrem.**
- **Step 26 depende do Step 4** — o tipo TS espelha o Go.
- **Step 27 depende do Step 14** — o cliente precisa da rota.
- **Steps 28-32 dependem dos Steps 26-27.**
- **Step 28 antes do Step 29, Step 29 antes do Step 30** — `pessoaDoc` exporta o sinal
  de falha terminal, `sessao` o consome, o layout renderiza o estado (R1-B1).
- **Steps 33-37 (testes de frontend) dependem dos Steps 26-32.**
- **Steps 38-40 (docs) por último** — documentam o que foi entregue, não o planejado.

## Parallelisation Opportunities

**Podem correr em paralelo** (arquivos disjuntos):

- **Trilha A — varredura:** Steps 4→5→8→9→10 (`pessoasmerge/*`)
- **Trilha B — cura:** Steps 11→12→13→14 (`admin/*`)
- **Trilha C — frontend:** Steps 28→29→30, 31, 32 (arquivos distintos entre si; a cadeia
  28→29→30 é serial porque carrega o contrato do sinal de falha terminal — R1-B1)

**Locks de arquivo declarados** — dois steps no mesmo arquivo **nunca** correm concorrentes:

| Arquivo | Steps que o travam |
|---|---|
| `pessoas/service.go` | 1, 2 |
| `pessoasmerge/service.go` | 3, 6, 7, 8, 9, 10 |
| `pessoasmerge/types.go` | 4 |
| `admin/service.go` | 11, 12 |
| `admin/handler.go` | 14 |
| `frontend/src/lib/types.ts` | 26 |
| `frontend/src/lib/stores/pessoaDoc.ts` | 28 |
| `backend/internal/pessoasmerge/reconcile_integration_test.go` | 17, 18, 19 |
| `backend/internal/admin/service_integration_test.go` | 22, 25 |

**Serializações obrigatórias:** Step 1 antes de tudo (A e B dependem dele). Step 3 é da Trilha A mas
depende do Step 1 — é o ponto de junção. Steps 15-25 depois das trilhas A e B; Steps 33-37 depois da
C. Todos os testes de backend rodam com `-p 1` contra o emulador (armadilha registrada em L-011).

## Risks & Open Questions

1. **Contrato quebrado sem versionamento — RESOLVIDO (R1-N2).** `residuoPendente` sai do wire (D7),
   e um SPA mais velho que o backend leria `undefined > 0` = `false`, sumindo com o aviso de
   resíduo. Não acontece: o deploy deste projeto é single-auth e sai com backend e frontend juntos
   (`.claude/conventions/git-workflow.md`), então não existe janela de versão cruzada. Registrado,
   sem passo extra.

2. **Audit do caminho de login: a P6 acrescenta, mas o buraco antigo continua — ACEITO.** `SyncUser`
   cura `pessoaId` órfão criando Pessoa nova **sem audit** hoje ([`service.go:167`](../../backend/internal/admin/service.go#L167)).
   O D3 audita a cura nova (ponteiro/vínculo) e deixa a antiga como está. Fechar o buraco antigo é
   mudança de comportamento em caminho que o Analyst não cita — vira quick task própria, não carona
   nesta fatia.

3. **Rodada que não converge por regra — custo menor do que parecia (R1-N1).** Membro retardatário
   com target já possuindo registro nunca converge, mas o `reconcileSweep` para quando uma rodada
   não re-aponta **nada**: o membro bloqueado custa **uma** rodada extra, não duas, e só quando ele
   é a única coisa que sobrou. Não vale detecção especial.

4. **`ReresolveSessao` sem rate limit — ACEITO NESTA FATIA, com razão registrada (R1-W6).** É POST
   autenticado sem `RequirePrincipal`, e o teto do D10 (3 tentativas) é client-side. Aceito porque:
   o `uid` vem de token Firebase verificado (não é superfície anônima); o caminho lê 2 documentos e
   escreve **zero** quando não há o que curar, que é o caso de todo chamador repetido — o segundo
   POST de um laço já não escreve nada; e o projeto não tem hoje nenhuma infra de rate limit
   server-side, então introduzir uma é feature própria, não detalhe desta. O precedente do L-010 é
   sobre retentativa **sem espaçamento** vinda do nosso próprio código, e é isso que o D10 corrige.
   Se aparecer abuso real, o lugar é middleware, não este handler.

5. **`Preview` ganha uma query a mais.** Contar `users` custa uma leitura de coleção por preview
   (D7). Volume é baixo (dezenas de logins) e a tela já faz 4 queries. Aceito, registrado.

6. **A escada do D10 é testável só com timers falsos.** `pessoaDoc.test.ts` vai depender de
   `vi.useFakeTimers()` para os 500 ms / 1500 ms. O L-008 avisa: mock síncrono nunca expõe a janela
   real. O e2e do Step 37 é a rede que importa — o unit sozinho é falso conforto.

7. **`irrecuperavel` pode aparecer onde não deveria — ACEITO.** Se a rule de `pessoas` negar por um
   motivo transitório e não relacionado a merge, a escada consome as 3 tentativas em ~2 s e mostra a
   tela terminal a quem só teve azar de rede. Aceito: a tela é honesta ("não conseguimos carregar
   seu perfil") e tem saída na mão da pessoa (botão **Sair** → login → `/auth/sync`, que cura). O
   custo do falso positivo é uma tela feia; o custo de exigir "mesmo `pessoaId` de volta" antes de
   declarar terminal é reintroduzir a possibilidade de laço indefinido, que é o defeito que a P6
   existe para matar. Errar para o lado do estado honesto.

8. **Rollback (R2-N4).** Reverter é seguro e a ordem importa pouco: os dados que a cura escreve
   (`users/{uid}.pessoaId` re-apontado, `uid` acrescentado a `pessoas/{id}.uids`) continuam
   **válidos** sob o código antigo — são exatamente o estado que a mesclagem deveria ter deixado.
   Nada de schema muda, nada é apagado. O único acoplamento é o wire de `residuo` (Risco 1), e o
   deploy single-auth resolve: reverter backend e frontend no mesmo commit. Auditoria escrita pela
   cura fica no histórico, que é o objetivo dela.

9. **A P6 diverge do ROADMAP num ponto, de propósito (R2-N5).** O
   [ROADMAP](../ROADMAP.md) sugere "re-resolver via `POST /auth/sync` após N negações seguidas". O
   Analyst rejeitou reusar `/auth/sync` com motivo concreto — ele carimba `lastLoginAt`, campo
   exibido na tela de espera e lido como sinal de atividade — e o D6 criou rota própria. Divergência
   consciente, decidida na Fase 1, registrada aqui para não parecer descuido na eval.

10. **L-011 continua valendo e a P6 não o resolve (R2-N3).** Oito dos onze steps de teste de backend
    são gated no emulador e o job de backend do CI não sobe emulador — então eles não rodam em PR. A
    P6 não piora nem conserta isso; a verificação real é local, via `just test` com os emuladores no
    ar. Registrado para a eval não confundir "passou no CI" com "coberto".

11. **Não há teste de que o SPA sobrevive a uma mesclagem com a sessão aberta.** É o cenário central
   do Analyst e a fixture `browser` do Playwright já travou nele uma vez (L-010, Step 47 da P5). O
   Step 37 vai encostar exatamente aí. Se travar de novo, a decisão da P5 foi verificar via estado
   persistido em vez de esperar propagação — precedente disponível, mas o cenário aqui é justamente
   a propagação.

## Architect Checklist

- [x] Approach fits existing project patterns
- [x] API contract defined before any code
- [x] Schema changes identified (explicitamente nenhuma)
- [x] Auth and ownership checks included in plan (D2/D6 — autorizar nega, curar escreve)
- [x] No step requires modifying multiple unrelated files
- [x] Parallelisation opportunities and file locks declared
- [x] Notification/event needs considered for mutations affecting live state (D10 — o listener
      encadeado da P5 é o canal; nenhum mecanismo novo)
