# Architect: Vínculo obrigatório no Almoço (P11)

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.
>
> Depende da **P10 (`vinculo-editavel`)**, fechada e commitada em `develop`.
>
> ⚠️ **Base das citações de linha: `7632487` (HEAD de `develop`), re-baseada na
> Fase 3 (R2-B1 **desta** spec — não o R2-B1 da P10, que trata de literais de
> `ReservaDraft`; ver a nota de desambiguação no topo do `CriticReview.md`).**
> A Fase 2 foi escrita contra `9515360` e `develop` já estava
> dois commits à frente — `bc6b835` mexeu em `reserva_service.go` (+13 linhas),
> `atendimento/service.go` e `caixa/+page.svelte`. Um dos números deslocados
> apontava para **outro campo com o mesmo nome** (ver Passo 4 em `tasks.md`).
> Regra permanente para o Coder: **o número de linha é dica, o símbolo é o
> alvo.** Antes de apagar qualquer linha citada, confirmar por `grep` que o
> conteúdo é o esperado — as contagens de literais e os nomes de símbolo são os
> critérios de completude, nunca a linha.

## Abordagem

Nenhum pacote novo, nenhuma rota nova, nenhuma coleção nova, nenhum campo novo.
A mordida é **subtrativa no dado** (`name`/`contact` saem do documento e dos
payloads de escrita) e **aditiva na leitura** (join com `pessoas/{id}` em toda
resposta que carrega uma `Reserva`, e uma resolução HTTP nova nas duas telas do
Almoço que hoje leem o documento cru). São **oito decisões**.

O eixo que governa todas elas: **o compilador e o `svelte-check` são os sensores
de completude**, não a contagem de call sites feita à mão nesta fase. A P10
sangrou exatamente aí duas vezes (R1-T1 e R2-B1 — literais de teste contados a
menos, Coder travado com o pacote sem compilar). Aqui a superfície é uma ordem de
grandeza maior — **~150 literais de `ReservaPayload`/`SplitSide` em 9 arquivos
Go, mais 10 arquivos de e2e** —, então o plano é desenhado para que a ferramenta
enumere o que sobrou, em vez de o Coder confiar numa lista. As decisões 2 e 6
existem em boa parte por isso.

### 1. Obrigatoriedade expressa nos três estados, e sempre **pré-I/O**

O campo já é `json.RawMessage` com `parseNullableField` local desde a P10
([reserva_service.go:39](../../backend/internal/almoco/reserva_service.go#L39)) —
esta mordida não muda o tipo, muda o que cada estado significa:

| Wire | `CreateReserva` | `UpdateReserva` |
|---|---|---|
| chave ausente | **400** `pessoa é obrigatória` | no-op, preserva o vínculo atual |
| `null` ou `""` | **400** `pessoa é obrigatória` | **400** `pessoa é obrigatória` |
| `"<id>"` | valida + resolve cadeia + grava | valida + resolve cadeia + grava |
| JSON inválido | **400** `valor inválido para pessoaId` (já existe) | idem (já existe) |

As três rejeições acontecem **antes de qualquer I/O**, junto do parse que já roda
fora da transação nos dois métodos ([:806](../../backend/internal/almoco/reserva_service.go#L806)
e [:1012](../../backend/internal/almoco/reserva_service.go#L1012)). Isso espelha
a decisão que a P10 tomou no agendamento ("a validação de remoção acontece
pré-transação", P10 Architect §Checklist) e evita o vazamento de ordenação que o
Round 1 da P10 registrou como S2 — nenhuma rejeição de campo obrigatório custa
uma leitura Firestore.

`CreateReserva` perde as duas validações que hoje abrem o método
(`nome não pode ser vazio` e `normalizeContact`), e ganha a de `pessoaId`. A
ordem de rejeição no POST passa a ser: permissão → `pessoaId` obrigatório →
`validateReservaPayload` → transação.

### 2. `name`/`contact` saem dos payloads; o compilador enumera o resto

`ReservaPayload.Name`/`.Contact` e `SplitSide.Name`/`.Contact` são **removidos
dos structs**. `Reserva.Name`/`.Contact` **ficam** — como campos de resposta
derivados, documentados como tal, exatamente o que `Agendamento.Name`/`.Phone`
são desde a P7.

Três remoções acompanham, e são o que torna a mordida verificável:

- **`reservaData()` deixa de persistir** `"name"` e `"contact"`
  ([:1326-1327](../../backend/internal/almoco/reserva_service.go#L1326)).
- **`snapToReserva()` deixa de ler** os dois do documento
  ([:266-271](../../backend/internal/almoco/reserva_service.go#L266)). Decisão
  deliberada de **não** manter a leitura como rede: se um caminho de resposta
  esquecer o join, o nome volta **vazio** (defeito visível) em vez de um valor
  antigo plausível (defeito silencioso). Com o banco limpo pré-lançamento não há
  documento com esses campos para ler de qualquer forma.
- **`normalizeIdentity` e `normalizeContact` morrem** junto com `e164Re` e os
  imports `regexp`/`unicode`/`golang.org/x/text/*` — depois da decisão 3 não
  sobra chamador nenhum dos dois no pacote (`grep` confirma: todas as chamadas
  atuais são das checagens de duplicidade e da validação estrutural do split).
  `go vet` não acusa função morta; deixá-las é convite a alguém "consertar" a
  unicidade de nome mais tarde.

**Por que isso resolve o risco de migração.** Um literal Go com campos nomeados
compila com campos faltando, mas **não** compila com campo inexistente. Então a
ordem dos passos é: (i) muda o comportamento do service com os structs
intactos — o pacote compila, os testes ficam vermelhos por *comportamento*, o
que é esperado e declarado; (ii) migra os literais arquivo a arquivo, cada um com
*Done* próprio (`go test -run` do arquivo verde); (iii) só então remove os campos
dos structs — e aí `just vet` **nomeia** qualquer literal que a fase (ii) tenha
esquecido. A completude deixa de depender de eu ter contado certo.

### 3. Duplicidade por nome/contato: dois write paths, quatro mensagens

Some de `CreateReserva` ([:879-887](../../backend/internal/almoco/reserva_service.go#L879))
**e** de `UpdateReserva` ([:1137-1148](../../backend/internal/almoco/reserva_service.go#L1137)) —
o laço inteiro nos dois casos, com as duas mensagens de cada
(`já existe uma reserva com este nome neste evento` /
`…com este contato neste evento`). Sem `name`/`contact` no documento não há o que
comparar.

O que **fica** nos dois caminhos é o 409 *soft* por `pessoaId`
(`MsgPessoaDuplicadaNoEvento`), com o condicional de mudança efetiva que a P10
entregou no `UpdateReserva` — a P11 não o toca. Consequência de ordem: a checagem
de `pessoaId` deixa de ser "a primeira das três" e passa a ser a única, o que
torna obsoleto o comentário R2-B1 sobre ordem (reescrever, não apagar: a razão
histórica continua explicando por que ela roda antes das checagens de capacidade).

O laço de leitura de todas as reservas do evento (`tx.Documents(...).GetAll()`)
**continua existindo** nos dois métodos — é ele que alimenta o 409 por `pessoaId`.
Nenhuma economia de leitura aqui, e nenhuma regressão.

### 4. Join de identidade: **dentro** da transação nos write paths, em lote na listagem

`almoco` ganha o seu próprio `pessoaIdentity(snap) (name, contact)` +
`orfaoPlaceholder = "(pessoa não encontrada)"` — quarto clone entre módulos
(`atendimento`, `membros`, `pessoas`), duplicação aceita com o mesmo precedente
que a P10 usou para o quinto clone de `parseNullableField` (AD-003).

**Nove caminhos** devolvem uma `Reserva` e todos passam a preencher a identidade.
Não é uma escolha estética: a listagem de reservas **substitui a linha pela
resposta** de pagamento/estorno/edição de pagamento
(`reservas/+page.svelte:96,124,144`), então um caminho sem join apaga o nome da
tela no clique seguinte.

| Caminho | Como resolve | Custo |
|---|---|---|
| `CreateReserva` | reusa o `pessoaSnap` que a validação de existência já lê in-tx | **zero** leitura nova |
| `UpdateReserva` | reusa o snap devolvido por `resolveVinculoChain`; quando o campo é ausente (no-op), lê o `old.PessoaID` in-tx | 0 ou 1 |
| `SplitReserva` | reusa os snaps dos dois lados (1 leitura quando os lados compartilham `pessoaId`) | 0 |
| `RegisterPayment`, `RevokePayment`, `EditPayment`, `SetCheckin`, `UnsetCheckin` | `tx.Get` da `pessoas/{id}` no bloco de leituras | +1 doc no read-set |
| `ListReservas` | dedup dos `pessoaId` distintos + **um** `s.fs.GetAll(ctx, refs)` fora de transação | 1 round-trip por listagem |

**Por que in-tx e não depois do commit** nos cinco caminhos de pagamento/check-in:
resolver depois do commit obrigaria a um fallback *best-effort* (a mutação já
está persistida — falhar a resposta seria mentir para o cliente), e um
best-effort silencioso é justamente o modo de falha que esta mordida existe para
eliminar. In-tx, o erro de leitura aborta tudo antes de gravar e o cliente recebe
um erro honesto. O preço é um documento a mais no read-set de um `SetCheckin` —
contenção só existe contra uma escrita concorrente na **mesma** `Pessoa`
(correção de identidade), que o retry automático do Firestore resolve. Registrado
como Risco §5.

`ListReservas` copia literalmente o padrão de `ListAgendamentos`
([atendimento/service.go:584-624](../../backend/internal/atendimento/service.go#L584)) —
mapa de ids distintos → `refs` → `GetAll` → `byID` → preenchimento. Sem
transação: é leitura pura.

⚠️ **`DeleteReserva` NÃO fica fora** (R2-B2). A versão anterior desta seção o
excluía pelo critério "devolve `DeleteReservaResult`, não `Reserva`" — critério
errado. O que importa é **quem interpola identidade numa string de audit**, e
`DeleteReserva` interpola: `reserva_service.go:731` grava
`"reserva cancelada em evento %s: %s"` com `reserva.Name`, vindo do
`snapToReserva` de `:678`. Depois da decisão 2 esse campo é sempre `""`, então
todo cancelamento passaria a gravar audit sem nome — compilando, com `vet` limpo
e **sem um único teste vermelho** (`grep -rn "reserva cancelada em evento"` no
backend só devolve a linha de produção). É a degradação silenciosa que a mordida
existe para eliminar. Ele entra no mesmo padrão dos cinco caminhos de
pagamento/check-in — `tx.Get` **condicional** em `r.PessoaID != ""` no bloco de
leituras, `pessoaIdentity`, audit com o nome resolvido —, e o custo de +1
documento no read-set é irrelevante num caminho frio. Passo 6b em `tasks.md`; a
asserção de regressão mora no passo 19. A **resposta** de `DeleteReserva`
continua sendo `DeleteReservaResult` e não ganha identidade — o join aqui existe
só para o audit.

⚠️ **Nenhum desses `tx.Get` pode ser incondicional** (R1-B3). Seis caminhos leem
`pessoas/{r.PessoaID}` a partir de um id que veio do **documento**, não do
payload: os cinco de pagamento/check-in e o ramo no-op do `UpdateReserva`.
Verificado em [`firestore@v1.22.0/collref.go:100`](file:///home/liz/go/pkg/mod/cloud.google.com/go/firestore@v1.22.0/collref.go):
`CollectionRef.Doc("")` **não** devolve `nil` nem entra em `NotFound` — devolve
um ref de id vazio, e o `Get` volta `InvalidArgument`. Ou seja: reserva com
`pessoaId == ""` viraria **500** no caminho mais quente do balcão em vez do
placeholder. Documento assim existe hoje (fixture semeada à mão — é o que o
passo 20(f) exercita) e existiria em qualquer restauração pré-P11. Todos os seis
guardam `if r.PessoaID == ""` → `pessoaIdentity(nil)` (placeholder + `""`), sem
leitura.

**Audit.** As mensagens de audit hoje interpolam `reserva.Name`
(`"reserva criada em evento %s: %s"`). Como o snapshot da `Pessoa` já está em mão
nos três write paths, o audit passa a interpolar o **nome resolvido da Pessoa** —
custo zero e o histórico continua legível por humano. Onde a identidade não
resolve, entra o placeholder, nunca uma string vazia.

### 5. Split: obrigatório com herança, e a cadeia de mesclagem resolvida nos dois lados

`SplitSide.PessoaID` continua `string` simples — **não** ganha três estados. O
espaço de valores é suficiente: `""` (ausente ou vazio) = **herda o `pessoaId` da
reserva original**; `"<id>"` = autoritativo. A herança é o que a Q3 do Analyst
fixou e é segura porque a original é, pós-P11, obrigatoriamente vinculada.

Duas consequências que precisam estar no código, não só aqui:

- **Se o valor herdado for `""`** (só possível em documento pré-P11 restaurado de
  backup), o split responde **400** `pessoa é obrigatória` para aquele lado. A
  herança nunca produz uma reserva órfã.
- **A cadeia de mesclagem é resolvida nos dois lados, explícito ou herdado** —
  `SplitReserva` deixa de rejeitar tombstone (D16 revogada **só para o split**).
  Isto **diverge** do que a P10 fixou para os caminhos de criação, e a divergência
  é deliberada: o argumento da P10 era "na criação o id vem de um picker que
  acabou de buscar, então tombstone ali é sinal de corrida". Na divisão isso é
  falso — a tela pré-preenche **os dois lados com o `pessoaId` da original**
  (`BR-ALM-RSV-028`), de modo que o id "explícito" que chega no payload é quase
  sempre um id antigo. Rejeitá-lo transformaria "dividir uma reserva de alguém
  que foi mesclado" em beco sem saída, que é exatamente o efeito que a P10
  recusou para a edição. `CreateReserva` **continua rejeitando** (D16 intacta lá).
  Risco §2 registra a assimetria para o Critic.

`BR-ALM-RSV-028` (dois lados com o mesmo `pessoaId` é normal) fica intacta, e a
herança a reforça em vez de contradizê-la.

### 6. Frontend: o tipo do snapshot perde `name`/`contact` — e o `svelte-check` enumera o resto

Espelho exato da decisão 2, do outro lado do wire. `RawReserva` deixa de ser
`Omit<Reserva, "aPagar">` e passa a ser
`Omit<Reserva, "aPagar" | "name" | "contact">`; `normalizeReserva` para de mapear
os dois campos do documento
([realtime/reservas.ts:104-105](../../frontend/src/lib/realtime/reservas.ts#L104)).
A partir daí **qualquer tela que leia identidade de um snapshot fica vermelha no
`npm run check`** — que é como o plano garante ter achado as duas telas (Caixa e
folha) sem depender de eu ter olhado todas.

A resolução em si vive num módulo puro novo,
`frontend/src/lib/identidadeReservas.ts` — em `src/lib/**` porque é o único lugar
que o coverage do Vitest enxerga (testing.md §6) e porque lógica em `.svelte` é
lógica não testada (mesmo argumento da P10 para `vinculo.ts`):

| Export | Papel |
|---|---|
| `IdentidadePessoa = { name, contact }` | shape resolvido |
| `PLACEHOLDER_IDENTIDADE_AUSENTE` | dono único do `"(pessoa não encontrada)"` no SPA; `VinculoPessoaControl` passa a importá-lo em vez de declarar o seu |
| `semearDeReservas(reservas)` | extrai `pessoaId → identidade` de uma resposta de `api.listReservas` (aquecimento em lote) |
| `idsNaoResolvidos(raws, cache)` | dedup dos `pessoaId` do snapshot que ainda não estão no cache |
| `resolverIdentidades(ids, buscar)` | injeta o fetcher; 404 → grava a entrada-placeholder (**cache negativo**: um id órfão nunca é re-tentado a cada snapshot) |
| `aplicarIdentidade(raws, cache)` | `RawReserva[] + cache → Omit<Reserva, "aPagar">[]`, preenchendo `name`/`contact` (não resolvido ainda → `""`) |

⚠️ **`aplicarIdentidade` NÃO devolve `Reserva[]`** (R1-B1). `Reserva.aPagar` é
obrigatório ([types.ts:158](../../frontend/src/lib/types.ts#L158)) e é derivado
de `computeAPagarReserva(r, evento)` — informação que este módulo puro não tem e
não deve ter. O tipo de saída é `Omit<Reserva, "aPagar">` (= `RawReserva` pós-34
**mais** `name`/`contact`), e quem acrescenta `aPagar` continua sendo o
`$derived` de `linhas` do Caixa
([caixa/+page.svelte:180-187](../../frontend/src/routes/(app)/almoco/caixa/+page.svelte#L180)),
exatamente como hoje. `Linha` continua sendo `Reserva` e `caixaTable.ts` segue
intocado.

Com `aplicarIdentidade` no boundary, **`caixaTable.ts` e `folhaTakeout.ts` não
mudam uma linha de código**: `Linha` continua sendo `Reserva`, e busca
(`filterBySearch`) e ordenação (`sortRows`) seguem operando sobre
`name`/`contact` como hoje.

⚠️ **Mas os dois têm doc-comment que fica falso** (R1-W7) — e comentário falso
sobre tipo é a semente do próximo `RawReserva` mal entendido:
[`caixaTable.ts:5-11`](../../frontend/src/lib/caixaTable.ts#L5) afirma
`RawReserva = Omit<Reserva, "aPagar">`, e
[`folhaTakeout.ts:16`](../../frontend/src/lib/folhaTakeout.ts#L16) afirma
"RawReserva satisfaz isto" sobre `FolhaReserva` (que exige `name`/`contact`).
As duas frases deixam de ser verdade no passo 34. A correção é **só de
comentário**, e mora nos passos 33 e 34.

**Fluxo por tela:**

- **Caixa** — `onMount`: dispara `api.listReservas(eventoId)` **uma vez**, em
  paralelo com o `subscribeReservas` que já existe, e semeia o cache. O
  `onSnapshot` continua sendo a fonte do documento (inclusive `pessoaId`,
  ao vivo). Um `$effect` observa `idsNaoResolvidos(reservasRaw, cache)` e resolve
  os que faltam por `api.getPessoa`, com um `Set` de ids já requisitados para não
  refazer a chamada a cada snapshot. É esse ramo que cobre a linha do edge case
  "troca de `Pessoa` feita em outro dispositivo": o `pessoaId` novo chega ao
  vivo, o nome antigo **nunca** persiste na linha porque o cache é indexado por
  `pessoaId`, e a identidade nova entra logo depois.
- **Folha de takeout** — troca `fetchReservasOnce` por `api.listReservas`. A
  folha já é carga única sob botão "Atualizar", já usa `api.listEventos()`, e o
  backend já entrega a identidade resolvida na listagem: some a única razão de a
  folha falar Firestore direto. `fetchReservasOnce` fica **sem chamador e é
  removido** (com o seu teste).
- **Cozinha** — fora do escopo, sem uma linha alterada: subscreve reservas e não
  lê `name`/`contact` em lugar nenhum (verificado na página e em
  `cozinhaPreparo.ts`).

**Correção de identidade feita na própria tela atualiza o cache na hora.** Sem
isso, corrigir o nome de uma Pessoa na linha expandida do Caixa deixaria a célula
"Nome" da mesma linha exibindo o valor antigo até um refresh — a defasagem que a
dona aceitou é a de *outro* dispositivo, não a da ação que o operador acabou de
fazer na tela. `VinculoPessoaControl` ganha um callback
`onIdentidadeCorrigida?(pessoaId, identidade)`; o Caixa o usa para regravar a
entrada do cache, a página de detalhe o ignora.

### 7. `VinculoPessoaControl`: ganha correção inline, perde desvincular e perde o snapshot como semente

O componente entregue pela P10 muda em quatro pontos:

- **Sai a ação "Desvincular"** e a função `desvincular()` (Q7). Com ela sai a
  ligature `link_off` do subset de Material Symbols em `app.html` — se nenhum
  outro consumidor a usar (verificar no passo; `app.html` é dono único do subset,
  P10 R1-P1).
- **Saem as props `snapshotName`/`snapshotContact`.** A fonte de semente do
  rascunho do picker era o snapshot da reserva, que deixou de existir; a semente
  passa a ser a **identidade resolvida** da `Pessoa` vinculada, que o próprio
  componente já tem em `identidadeNome`/`identidadeTelefone`. Os dois call sites
  perdem os argumentos.
- **Entra a prop `pessoaIdPersistido`** ao lado do `pessoaId` bindable. É o que
  materializa a regra **R2-W7** herdada da P10: a correção inline endereça
  **sempre** o vínculo persistido. Quando `pessoaId !== pessoaIdPersistido`
  (troca pendente), a correção fica **desabilitada** e a identidade recém-escolhida
  aparece em leitura com a dica de salvar primeiro. Os dois call sites já mantêm
  o valor persistido em estado (`pessoaIdOriginal`, `edPessoaIdOriginal`) — é só
  passá-lo.
- **Entra o bloco de correção inline**: dois `TextField` (nome, telefone)
  semeados da identidade resolvida + ação própria rotulada
  **"Salvar correção da pessoa"** (nunca um "Salvar" genérico — P10 §Risco 3) +
  snackbar, chamando `api.updatePessoa`. Persiste na hora, como no agendamento.
  Alvo tocável de 44px, herdado.

**Estado degenerado.** `api.getPessoa` **atravessa a cadeia de mesclagem**
(documentado em `api.ts:633`), então o caso "nome obsoleto de tombstone" que
assombrou o agendamento (P10 §Risco 11) **não existe** aqui — um id absorvido
resolve para a canônica e a correção grava no lugar certo. Sobra só o 404: nesse
caso o placeholder é texto morto, a correção fica desabilitada e apenas "Trocar
pessoa" é oferecida.

### 8. Guarda de submit nas três telas de criação/divisão — a herança nunca é caminho de UI

`patchPessoaId` (`$lib/vinculo.ts`) **não muda**. O Delta deixava a escolha entre
"guard de submit" e "modo obrigatório na função"; fica o guard, por duas razões:
a função é compartilhada com a tela de agendamentos (onde o guard equivalente já
existe desde a P10, passo 23 exigência 2), e um "modo obrigatório" duplicaria a
política em dois lugares para não mudar comportamento nenhum. O ramo que devolve
`null` deixa de ser alcançável a partir das telas de reserva — some o botão que o
produzia — e isso é registrado no doc-comment da função, não no seu corpo.

Nas três telas o padrão é o mesmo já usado por Recepção e Agendamentos: botão
`disabled` enquanto `pessoaId === ""` **mais** guarda manual no início do submit
(defesa em profundidade — o `PessoaPicker` zera `pessoaId` quando o operador
digita em vez de selecionar, então o estado inválido é alcançável a qualquer
momento).

Na **divisão** a guarda exige `pessoaId` resolvido nos **dois** lados. É a regra
que impede a herança de virar armadilha de UI: a tela pré-preenche os dois lados
com o id da original, o operador digita um nome novo do lado direito sem
selecionar sugestão, o `PessoaPicker` zera aquele `pessoaId` — e, sem a guarda, o
backend **herdaria a original** e atribuiria o pedido à pessoa errada, sem erro
nenhum. A herança existe para cliente de API que omite a chave; nenhuma tela a
exercita.

### O que explicitamente NÃO muda

`PessoaPicker` (nem props nem comportamento de zerar `pessoaId` ao digitar), a
lógica de capacidade/pagamento/check-in, o 409 *soft* por `pessoaId` e o seu
condicional de mudança efetiva, `MsgPessoaDuplicadaNoEvento` e o override por
string no Caixa (P10 passo 12b — a constante e a âncora de teste continuam
válidas), `BR-ALM-RSV-028`, `firestore.rules`, `firestore.indexes.json`,
`requireCatalogo`/`requireAlmoco`, a Cozinha, `caixaTable.ts`, `folhaTakeout.ts`,
`cozinhaPreparo.ts`, `reservaProdutos.ts`, e a mutabilidade do vínculo que a P10
entregou.

## Contrato de API

**Nenhuma rota nova.** Não existe `GET` de reserva individual no repo (confirmado
em [almoco/handler.go:38-47](../../backend/internal/almoco/handler.go#L38)) — a
tela de detalhe lê a listagem e filtra por id, então a listagem é a única porta
de leitura e é ela que carrega o join.

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| POST | `/api/v1/almoco/eventos/{id}/reservas` | `ReservaPayload` — **perde `name` e `contact`**; `pessoaId` passa a ser **obrigatório** (ausente/`null`/`""` → 400) | `Reserva` (201) com `name`/`contact` da `Pessoa` | Bearer | `roles.almoco` |
| PATCH | `/api/v1/almoco/eventos/{id}/reservas/{reservaId}` | `ReservaPayload` — **perde `name` e `contact`**; `pessoaId` ausente = no-op, `null`/`""` → **400**, `"<id>"` = troca | `Reserva` (200) com identidade já da `Pessoa` **nova** | Bearer | `roles.almoco` |
| GET | `/api/v1/almoco/eventos/{id}/reservas` | — | `[]Reserva` com `name`/`contact` resolvidos em lote | Bearer | `roles.almoco` |
| POST | `.../reservas/{reservaId}/divisao` | `SplitReservaPayload` — os dois `SplitSide` **perdem `name`/`contact`**; `pessoaId` ausente/`""` = **herda o da original**, `"<id>"` = autoritativo | `SplitReservaResult` com identidade nos dois lados | Bearer | `roles.almoco` |
| POST/DELETE/PATCH | `.../pagamentos[/{index}]`, `.../checkin` | inalterados | `Reserva` — **passa a trazer `name`/`contact` resolvidos** (hoje viriam vazios após a remoção do campo) | Bearer | `roles.almoco` |
| GET | `/api/v1/pessoas/{id}` | — | `PessoaDetail` | Bearer | `requireCatalogo` |
| PATCH | `/api/v1/pessoas/{id}` | `UpdatePessoaPayload` (P9, inalterado) | `PessoaDetail` | Bearer | `requireCatalogo` |

As duas últimas são **consumo novo de contrato existente** — a resolução
incremental de identidade no Caixa e a correção inline. Zero linha de backend
nova para elas, e nenhum gate novo: `requireCatalogo` já aceita `roles.almoco`
([pessoas/service.go:65](../../backend/internal/pessoas/service.go#L65)),
verificação que a P10 já tinha feito e que continua valendo para a folha de
takeout (que vive sob o guard de auth de `routes/(print)/+layout.svelte`).

### Status codes novos ou realocados

| Situação | Status | Mensagem (pt-BR) | Onde |
|---|---|---|---|
| `pessoaId` ausente, `null` ou `""` na criação | 400 | `pessoa é obrigatória` | POST reserva |
| `pessoaId` `null` ou `""` na edição | 400 | `pessoa é obrigatória` | PATCH reserva |
| lado da divisão sem `pessoaId` e original sem vínculo | 400 | `pessoa é obrigatória` | POST divisão |
| `pessoaId` não existe (ou elo quebrado na cadeia) | 400 | `pessoa não encontrada` | POST/PATCH reserva, divisão |
| cadeia de mesclagem circular / > `MaxMergeHops` | 500 | `cadeia de mesclagem corrompida` | idem |
| `pessoaId` com JSON inválido | 400 | `valor inválido para pessoaId` | POST/PATCH reserva (já existe) |
| `pessoaId` já vinculado a outra reserva do evento | 409 | `MsgPessoaDuplicadaNoEvento` (inalterado) | POST/PATCH, dispensável por `force` |

**Mensagem reusada de propósito:** `pessoa é obrigatória` é literalmente a do
`UpdateAgendamento` desde a P7 — mesma semântica, mesmo texto, três write paths
novos. Não vira constante compartilhada entre pacotes (`almoco` e `atendimento`
não compartilham strings hoje; o precedente do repo é duplicar), mas **é** citada
nos testes dos dois lados.

### Que **deixam** de acontecer

| Situação | Antes | Depois |
|---|---|---|
| `name` vazio no POST/PATCH | 400 `nome não pode ser vazio` | inexistente — o campo não existe |
| `contact` fora de E.164 | 400 `contato inválido: …` | inexistente (a validação de telefone vive no `POST /pessoas`) |
| nome repetido no evento | 409 `já existe uma reserva com este nome neste evento` | inexistente |
| contato repetido no evento | 409 `já existe uma reserva com este contato neste evento` | inexistente |
| lado da divisão sem nome | 400 `nome do lado <x> não pode ser vazio` | inexistente |
| contato inválido num lado da divisão | 400 `contato do lado <x> inválido: …` | inexistente |

As quatro últimas linhas são a superfície que os testes existentes asseguram
hoje; cada uma tem teste dedicado a remover, não só a adaptar.

## Modelo de dados Firestore

**Dois campos saem do documento; nenhum entra.**

| Coleção | Campo | Antes | Depois |
|---|---|---|---|
| `eventos/{id}/reservas/{reservaId}` | `name` | `string` persistido | **removido** — derivado de `pessoas/{pessoaId}.name` na resposta |
| `eventos/{id}/reservas/{reservaId}` | `contact` | `string` persistido (E.164 ou `""`) | **removido** — derivado de `pessoas/{pessoaId}.phone` |
| `eventos/{id}/reservas/{reservaId}` | `pessoaId` | `string`, `""` = sem vínculo | `string` **sempre não-vazio** em documento novo |
| `pessoas/{id}` | `name`/`nameFold`/`phone`/`phoneKey` | — | sem mudança (escrita pelo `PATCH /pessoas/{id}` da P9) |

**Sem migração, sem backfill, sem script.** O banco é limpo antes do lançamento
(Analyst Q1, e é pré-condição operacional de deploy, não entregável desta
mordida). `tx.Set` em `UpdateReserva`/`SplitReserva` é full-replace, então
qualquer documento que sobrevivesse perderia os dois campos na primeira edição de
qualquer forma.

**Sem index secundário novo.** O join é `Doc().Get()` por id (write paths) e
`GetAll(refs)` por lista — nenhuma query nova, nenhum `Where` novo. O
`CollectionGroup("reservas").Where("pessoaId","==",…)` que o `pessoasmerge` usa
para re-apontar continua servido pelo mesmo index de campo único, e passa a valer
para **todas** as reservas em vez de só as vinculadas.

**Sem mudança em `firestore.rules`** — e isto é uma decisão, não uma constatação.
O caminho óbvio para o Caixa continuar mostrando nomes seria abrir `pessoas/{id}`
ao SPA e fazer o join por `onSnapshot`; a dona fechou contra (Q6), e a regra atual
(`request.auth.uid in resource.data.uids` — cada login lê só a própria `Pessoa`)
**fica intacta**. Quem faz o join é o backend. A regra de
`eventos/{id}/reservas` já entrega o documento inteiro a `roles.almoco != null`,
e `pessoaId` já vem nele — nada a alterar lá também.

**Sem mudança em `firestore.indexes.json`.**

## Smoke end-to-end (Playwright)

**Aplica? Sim** — a mordida muda o que o operador consegue submeter em três telas
e troca a fonte de identidade de duas outras; `unit + svelte-check + build` não
renderizam formulário nem disparam submit (L-001 / AD-023). Mas o trabalho de
e2e aqui é **mais de migração do que de cobertura nova**: 10 arquivos existentes
semeiam reservas e 8 deles não conhecem `pessoaId`.

### Matriz de acesso por role

**Não se repete.** Nenhuma rota nova, nenhum guard alterado, e a matriz das três
rotas envolvidas já está em `vinculo-editavel.test.ts` (P10). Duplicá-la seria
custo de suíte sem asserção nova. O arquivo novo entra direto nos happy-paths.

### Happy-paths críticos — `frontend/e2e/vinculo-obrigatorio-almoco.test.ts`

1. **Criação bloqueada sem vínculo, liberada com vínculo** (role `almoco`):
   abrir `/almoco/eventos/{id}/reservas/novo` → **acrescentar um item de prato**
   (obrigatório: o `disabled` do botão já inclui
   `items.length === 0 && productItems.length === 0` —
   [novo/+page.svelte:121-122](../../frontend/src/routes/(app)/almoco/eventos/[id]/reservas/novo/+page.svelte#L121);
   sem o item a 1ª asserção passa pelo motivo errado e a 2ª falha — R1-B5) →
   digitar um nome **sem** selecionar
   sugestão → asserir que "Criar reserva" está **desabilitado** → clicar
   `Criar "<nome>"` no `PessoaPicker` (cria a `Pessoa`) → asserir que o botão
   **habilita** → submeter → o card na listagem mostra **o nome da `Pessoa`**.
   O último passo é o que separa "gravou" de "gravou certo": o nome exibido não
   vem mais do que foi digitado no formulário, vem do join.
2. **Correção inline no Caixa aparece na tabela sem refresh** (role `almoco`):
   com uma reserva vinculada semeada, abrir a linha do Caixa → corrigir o nome
   no bloco de identidade → "Salvar correção da pessoa" → asserir que a célula
   **Nome da própria linha** passa a mostrar o nome novo, **sem recarregar a
   página**. É a prova de ponta a ponta do mecanismo inteiro: join HTTP + cache
   por `pessoaId` + atualização local do cache pela ação do operador (§Abordagem
   6, último parágrafo). Se o callback `onIdentidadeCorrigida` for esquecido,
   este teste fica vermelho e nenhum outro fica.

Um terceiro cenário — divisão exigindo vínculo nos dois lados — fica em
integration de backend + um teste de guarda do botão: o fluxo de divisão no
browser é multi-passo e caro, e o que importa nele (herança vs. guarda) é
decisão de service.

### Migração dos e2e existentes — obrigatória, e é a maior parte do trabalho

Depois desta mordida, **toda reserva precisa de uma `Pessoa`**, inclusive as
semeadas direto no emulador. Os seeds atuais gravam `name`/`contact` como campos
do documento via REST do Firestore (`updateMask.fieldPaths=name&…`), o que passa
a ser dado morto: a tela lê a identidade de `pessoas/{pessoaId}`.

| Arquivo | Seeds de reserva | Tem `pessoaId` hoje |
|---|---|---|
| `caixa.test.ts` | 5 | não |
| `reservas.test.ts` | **0 — cria pela UI** (R2-B6) | n/a |
| `caixa-produtos-inline.test.ts` | 2 | não |
| `caixa-split.test.ts` | 2 | não |
| `caixa-tabela.test.ts` | 2 | não |
| `divisao.test.ts` | 2 | não |
| ~~`cozinha-produtos.test.ts`~~ | **0** — não semeia reserva (R1-W5) | n/a |
| `folha-takeout.test.ts` | **0 hoje** — o seed é *acrescentado* (R1-B4) | n/a |
| `fundo-caixa.test.ts` | 1 | não |
| `vinculo-editavel.test.ts` | 1 | sim (P10) |

⚠️ **`reservas.test.ts` não semeia reserva nenhuma — ele as cria pela UI**
(R2-B6, terceira linha errada da tabela). As duas escritas REST do arquivo
(`:29`, `:90`) são de **evento**; as cinco ocorrências de `/reservas/` são
`page.goto(.../reservas/novo)`. Consequência: a migração dele não é "acrescentar
`pessoaId` ao seed", é **fazer cada um dos seis testes resolver um vínculo no
`PessoaPicker` antes do submit** — senão o botão fica `disabled` e o POST responde
400. Só o teste de `:375` já faz isso. É o mesmo formato do R1-B4 (folha), num
arquivo que a Round 1 não re-verificou. Nota colateral verificada: o
`describe("override: 409 …")` de `:316` é de **capacidade**, não de nome duplicado
(`grep -rn "já existe uma reserva com este" e2e/` = 0), então sobrevive.

⚠️ **Duas outras linhas desta tabela estavam erradas e foram corrigidas contra o
código** (`grep -c "/reservas/" e2e/<arquivo>`): `cozinha-produtos.test.ts` **não semeia
reserva nenhuma** (só limpa a subcoleção no `beforeAll` e testa produtos) e
`folha-takeout.test.ts` **também não** — nem semeia, nem asserta nome impresso.
A consequência da segunda é grave e está tratada em §Migração abaixo: sem
acrescentar seed + asserção, o passo 33 (a única mudança da mordida que troca a
fonte de dados de uma tela inteira) fica **sem regressão nenhuma**.

**Decisão: um semeador de `Pessoa` compartilhado, com dono único.** Entra
`seedPessoa(id, name, phone)` exportado de `frontend/e2e/global-setup.ts` — ao
lado de `clearNonFixturePessoas`, que já é o dono da limpeza. O documento semeado
carrega **só `name` e `phone`**: é tudo que `pessoaIdentity` lê no backend e que
`api.getPessoa` devolve ao SPA. `nameFold`/`phoneKey` ficam de fora de propósito
— seed nenhum exercita busca por nome, e canonizar à mão no e2e criaria uma
segunda implementação da recanonização da P9, que divergiria em silêncio.

⚠️ **Contrato de fixture (herdado da P9/P10, vale sem exceção):**

- Ids semeados **nunca** começam com `pessoa-` (`FIXTURE_PESSOA_PREFIX`) — usar
  `e2e-pessoa-<slug>`. `clearNonFixturePessoas` os limpa; uma `Pessoa` de
  fixture mutada permanece mutada pelo resto da execução (`retries: 0`, sem
  re-seed entre arquivos).
- **Nunca** `clearCollection` cru em `pessoas`.
- Cada seed de reserva passa a gravar `pessoaId` (campo novo no `updateMask`) e
  **deixa de gravar** `name`/`contact`. Manter os dois campos "porque não custa"
  é o que faz o próximo leitor acreditar que a reserva ainda carrega identidade.

### `vinculo-editavel.test.ts` (P10) precisa de conserto, não de remoção

O happy-path 1 daquele arquivo cria uma reserva **sem** `pessoaId` e asserta que
o card nasce **sem** indicador de vínculo (`:206-240`). Depois da P11 esse fluxo
responde **400** e o teste fica vermelho por motivo certo. O cenário é reescrito
para "criar **com** vínculo → abrir a edição → **trocar** a `Pessoa` → a
identidade resolvida muda", que é o que sobra de verdadeiro da mordida anterior
(o vínculo continua editável). A matriz de acesso e o happy-path 2
(agendamento) do mesmo arquivo **não são tocados**.

### Seed novo?

**Reusa os roles existentes** (`almoco` já está em `e2e/users.ts`). O que é novo
é o semeador de `Pessoa` acima, e as `Pessoa`s de trabalho criadas pelos próprios
testes com sufixo único por execução.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/src/lib/identidadeReservas.ts` | Dono único da resolução de identidade no SPA: `IdentidadePessoa`, `PLACEHOLDER_IDENTIDADE_AUSENTE`, `semearDeReservas`, `idsNaoResolvidos`, `resolverIdentidades` (fetcher injetado, 404 → cache negativo) e `aplicarIdentidade` (`RawReserva[] + cache → Reserva[]`). Puro/injetado — mora em `src/lib/**` porque é o único diretório que o coverage do Vitest enxerga (testing.md §6) |
| `frontend/src/lib/identidadeReservas.test.ts` | Vitest: semeadura a partir de uma listagem, dedup de ids, cache negativo (id 404 não é re-tentado), `aplicarIdentidade` com identidade ausente → `""`, e com `pessoaId` que mudou entre snapshots |
| `backend/internal/almoco/reserva_pessoa_obrigatoria_integration_test.go` | Integration do contrato novo: 400 nos três estados de ausência (POST), 400 em `null`/`""` (PATCH) **sem gravar nada**, join de `name`/`contact` na criação/edição/listagem/pagamento/check-in, `Pessoa` ausente → placeholder, e audit citando o nome resolvido. Arquivo próprio — `reserva_integration_test.go` já tem 47 literais de payload e `reserva_vinculo_integration_test.go` é da P10 |
| `backend/internal/almoco/split_pessoa_obrigatoria_integration_test.go` | Integration da divisão: herança quando o lado omite, payload autoritativo quando envia, os dois lados com o mesmo `pessoaId` (BR-ALM-RSV-028), tombstone resolvido para a canônica nos dois caminhos, e 400 quando a herança viria vazia |
| `frontend/e2e/vinculo-obrigatorio-almoco.test.ts` | Smoke: submit bloqueado sem vínculo + criação com vínculo mostrando o nome da `Pessoa`; correção inline no Caixa refletida na tabela sem refresh |

## Arquivos a modificar

### Backend — código

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/almoco/reserva_service.go` | (a) `CreateReserva`: 400 pré-I/O quando `pessoaId` ausente/`null`/`""`; remove a validação de nome e o `normalizeContact`; remove o laço de duplicidade por nome/contato (`:879-887`); preenche a identidade do snapshot já lido; audit com o nome resolvido. (b) `UpdateReserva`: 400 pré-I/O em `null`/`""`; remove o laço de duplicidade (`:1137-1148`); preenche a identidade (snap de `resolveVinculoChain`, ou leitura do `old.PessoaID` quando o campo é ausente). (c) `snapToReserva` para de ler `name`/`contact` (`:266-271`); `reservaData` para de gravá-los (`:1326-1327`). (d) `ListReservas` ganha o join em lote (`GetAll`, padrão de `ListAgendamentos`). (e) `pessoaIdentity` + `orfaoPlaceholder` locais. (f) apaga `normalizeIdentity`, `normalizeContact`, `e164Re` e os imports que ficam órfãos (`regexp`, `unicode`, `golang.org/x/text/*`) |
| `backend/internal/almoco/reserva_types.go` | `ReservaPayload` perde `Name`/`Contact`; `SplitSide` perde `Name`/`Contact` e ganha o doc-comment da herança; `Reserva.Name`/`.Contact` são redocumentados como **derivados por join, nunca persistidos**; `Reserva.PessoaID` deixa de dizer `"" = sem vínculo` |
| `backend/internal/almoco/split_service.go` | `validateSplitStructural` perde as validações de nome e contato dos dois lados; herança do `pessoaId` da original quando o lado vem vazio (400 se a herança viria vazia); resolução da cadeia de mesclagem nos dois lados (deixa de rejeitar tombstone — §Abordagem 5); identidade preenchida nos dois lados da resposta; audit com o nome resolvido |
| `backend/internal/almoco/*_service.go` (pagamentos/check-in) | Os cinco caminhos que devolvem `*Reserva` (`RegisterPayment`, `RevokePayment`, `EditPayment`, `SetCheckin`, `UnsetCheckin`) ganham o `tx.Get` da `Pessoa` no bloco de leituras + `pessoaIdentity`. Todos vivem em `reserva_service.go` |

### Backend — testes (a migração de literais)

`ReservaPayload{…}` aparece **149 vezes** em 9 arquivos e `SplitSide{…}` **45
vezes** em 5; a maioria carrega `Name:`/`Contact:`. Contagens por `grep -c` no
estado atual do `develop` (`9515360`) — o Coder **não** deve confiar nelas como
critério de completude: o critério é `just vet` limpo depois da remoção dos
campos (§Abordagem 2).

| Arquivo | `ReservaPayload{` | `SplitSide{` | Natureza da mudança |
|---|---|---|---|
| `internal/almoco/reserva_integration_test.go` | 47 | — | maior superfície; cada criação precisa de uma `Pessoa` semeada |
| `internal/almoco/split_integration_test.go` | 38 | 38 | os dois structs no mesmo arquivo |
| `internal/almoco/reserva_vinculo_integration_test.go` | 21 | — | arquivo da P10; o teste de desvínculo por `PATCH` **inverte de sentido** (passa a asserir 400) |
| `internal/almoco/reserva_service_test.go` | 19 | — | unit sem emulator; ganha os casos de 400 pré-I/O e perde os de nome/contato |
| `internal/almoco/reserva_walkin_integration_test.go` | 16 | 2 | walk-in exige `Pessoa`, não telefone (BR-ALM-RSV-002) |
| `internal/almoco/reserva_handler_test.go` | 3 | — | httptest |
| `internal/almoco/autoria_integration_test.go` | 3 | 2 | autoria não muda; só o payload |
| `internal/almoco/split_service_test.go` | 1 | 2 | unit da validação estrutural — os casos de nome/contato **somem** |
| `internal/pessoasmerge/merge_integration_test.go` | 1 | — | **outro pacote** — a mudança de tipo atravessa a fronteira, como na P10 |
| `internal/almoco/produto_*_test.go` | — | — | têm `Name:` de **produto**, não de reserva — **não tocar** |

### Frontend

| Arquivo | Mudança |
|---------|---------|
| `frontend/src/lib/realtime/reservas.ts` | `RawReserva = Omit<Reserva, "aPagar" \| "name" \| "contact">`; `normalizeReserva` para de mapear os dois campos; **`fetchReservasOnce` é removido** (fica sem chamador quando a folha passa a usar `api.listReservas`) |
| `frontend/src/lib/realtime/reservas.test.ts` | Casos de `name`/`contact` no mapeamento e os de `fetchReservasOnce` são removidos |
| `frontend/src/lib/api.ts` | ⚠️ **`ReservaPayload` é DIVIDIDO em dois** (R2-B3): uma interface só não consegue ser `pessoaId` obrigatório no POST **e** `?: string \| null` no PATCH, e hoje ela serve os dois (`:168`, usada em `:474` e `:484`). Entram `CreateReservaPayload` (`pessoaId: string`, `walkIn?`) e `UpdateReservaPayload` (`pessoaId?: string \| null`), **exatamente o par que o agendamento já tem** (`CreateAgendamentoPayload:190` / `UpdateAgendamentoPayload:261`). Os dois perdem `name`/`contact`; `SplitReservaPayload`/`SplitSidePayload` idem, com a nota da herança |
| `frontend/src/lib/api.test.ts` | ⚠️ **Estava fora do plano** (R2-B4): quatro literais de payload com `name`/`contact` — `:403`, `:436` (criação), `:459` (edição), `:492-511` (divisão). Como são `const payload = {…}` passados adiante (não *fresh literals*), o excess-property check **não** dispara: sem migrar, os testes de edição e divisão ficam **verdes asserindo um corpo que o backend rejeita** |
| `frontend/src/lib/types.ts` | `Reserva.name`/`.contact` redocumentados como derivados do catálogo (`:153-154`) |
| `frontend/src/lib/reservaDraft.ts` + `.test.ts` | `ReservaDraft` perde `name`/`contact` (o rascunho representa o que a reserva persiste); entra `rascunhoIdentidadeSujo(nome, contato)` para o walk-in não descartar em silêncio um nome digitado no picker. **12 literais** de `ReservaDraft` no arquivo de teste (`:12, 22, 33, 44, 57, 68, 75, 83, 90, 98, 105, 113` no estado da P10 — R2-B1) |
| `frontend/src/lib/components/pessoas/VinculoPessoaControl.svelte` | Sai "Desvincular"; saem `snapshotName`/`snapshotContact`; entra `pessoaIdPersistido` e o bloco de correção inline (R2-W7 da P10: grava sempre no persistido, desabilitado com troca pendente); entra `onIdentidadeCorrigida`; importa `PLACEHOLDER_IDENTIDADE_AUSENTE` em vez de declarar o seu |
| `frontend/src/lib/components/pessoas/VinculoPessoaControl.test.ts` | Casos de desvincular **removidos**; casos novos de correção inline, de correção desabilitada com troca pendente, e de emissão do callback |
| `.../almoco/eventos/[id]/reservas/novo/+page.svelte` | Payload sem `name`/`contact`; guarda de submit por `pessoaId !== ""` (botão + guarda manual) |
| `.../almoco/eventos/[id]/reservas/[reservaId]/+page.svelte` | Some o par de `TextField` nome/contato; `VinculoPessoaControl` recebe `pessoaIdPersistido`; payload sem `name`/`contact`; guarda de submit |
| `.../almoco/eventos/[id]/reservas/[reservaId]/dividir/+page.svelte` | Dois `PessoaPicker` viram coletores só de `pessoaId`; payload dos lados sem `name`/`contact`; guarda exigindo vínculo nos **dois** lados (§Abordagem 8) |
| `.../almoco/caixa/+page.svelte` | Semeadura do cache (`api.listReservas` no mount) + `$effect` de resolução incremental + `aplicarIdentidade` no boundary das linhas; `edNome`/`edContato` saem da edição inline; `wiNome`/`wiContato` viram rascunho do picker; guarda do walk-in por `wiPessoaId`; `SEED_WALKIN_VAZIO` e o literal de rascunho (`:306-314`, `:373-378`) perdem `name`/`contact`; `onIdentidadeCorrigida` regrava o cache |
| `.../(print)/almoco/folha-takeout/+page.svelte` | `fetchReservasOnce` → `api.listReservas`; `RawReserva[]` → `Reserva[]` |

### E2E

| Arquivo | Mudança |
|---------|---------|
| `frontend/e2e/global-setup.ts` | Exporta `seedPessoa(id, name, phone)` — dono único do shape do documento semeado (`name` + `phone`, nada mais) |
| `frontend/e2e/{caixa,caixa-produtos-inline,caixa-split,caixa-tabela,divisao,fundo-caixa}.test.ts` | Cada seed de reserva ganha `pessoaId` (com `Pessoa` semeada) e perde `name`/`contact`; asserções de nome passam a esperar o nome da `Pessoa` |
| `frontend/e2e/reservas.test.ts` | ⚠️ **Trabalho de outra natureza** (R2-B6): não tem seed de reserva — os seis testes criam pela UI, e cada fluxo passa a exigir vínculo resolvido no `PessoaPicker` antes do submit |
| `frontend/e2e/folha-takeout.test.ts` | **Ganha o que não tinha** (R1-B4): `seedPessoa` + seed de reserva com `pessoaId` e item takeout + asserção de nome/telefone impressos. É a única regressão do passo 33 |
| ~~`frontend/e2e/cozinha-produtos.test.ts`~~ | **Fora** — não semeia reserva (R1-W5) |
| `frontend/e2e/vinculo-editavel.test.ts` | Happy-path 1 reescrito (criar **com** vínculo → trocar → identidade muda); matriz e happy-path 2 intocados |

### Docs e estado

| Arquivo | Mudança |
|---------|---------|
| `docs/business-rules/almoco-fraterno/reservas.md` | Campo `pessoa_id` (`:17`) deixa de ser "opcional"; **BR-ALM-RSV-002** (`:19`) separa "não exige telefone" de "exige `Pessoa`"; **BR-ALM-RSV-022** (`:141`) e **BR-ALM-RSV-026** (`:147`) perdem a edição de nome/contato por lado e a menção à unicidade que deixou de existir; **BR-ALM-RSV-027** (`:167`, `:173`) passa a descrever vínculo obrigatório e o fim do caminho de reserva órfã; **BR-ALM-RSV-028** (`:180`) intacta, mas a nota de `:143` é reescrita. ⚠️ **Mais cinco bullets da própria RSV-027 ficam invertidos e faltavam no plano** (R2-W5): `:169` ("nos três, string vazia/ausente = sem vínculo"), `:170` (`null`/`""` = desvincula → 400), `:172` (tombstone rejeitado também na **divisão** → passa a resolver), `:174` ("**não há fallback server-side para o `pessoaId` original**" → a herança é esse fallback) e `:175` (**"Snapshot, não referência viva"** — a tese central que a mordida inverte). Nenhum contém "vínculo opcional" nem "unicidade", então o *Done* antigo do passo não os alcançava |
| `docs/business-rules/almoco-fraterno/caixa.md` | Verificar **BR-ALM-CXA-005/006** (`:36`, `:42`): busca e coluna por nome continuam verdade, agora sobre identidade resolvida por HTTP — acrescentar a nota de proveniência, sem mudar a regra |
| `specs/STATE.md` | **AD-046** (vínculo obrigatório no Almoço: identidade derivada por join, resolução HTTP com cache por `pessoaId` nas telas realtime, herança na divisão, D16 revogada só para o split). **Mais duas edições fora do bloco novo** (R1-W4): anotar a revogação parcial do D16 dentro do **AD-045** (`:578` afirma que `SplitReserva` continua rejeitando tombstone — deixa de ser verdade), e corrigir o contador de `:8`, que hoje diz "Próxima entrada disponível: AD-045" com AD-045 já existindo (`:572`) → passa a **AD-047** |
| `specs/ROADMAP.md` | P11 sai de pendente (`:19`, `:24`, `:26`, `:118-124`, `:135-151`) — todo spec arquivado do repo tem passo próprio para isto (R2-W4 da P10). Reconciliar o nome: o ROADMAP chama de `forcar-vinculo-almoco` (`:19`, `:137`), o diretório é `vinculo-editavel-almoco-obrigatorio` (R1-N2) |

## Dependências entre passos

Numeração conforme `tasks.md` (**46 passos** — 44 mais os dois que a Round 2
acrescentou, 6b e 23b).

**A espinha da mordida são dois gates, um por linguagem.** Passo 18 (remoção dos
campos dos structs Go) e passo 34 (estreitamento de `RawReserva`) são os
momentos em que a ferramenta enumera o que ficou para trás. Tudo é sequenciado
para que os dois cheguem **depois** de as superfícies consumidoras já terem sido
migradas — assim o vermelho que eles produzem é um achado, não um bloqueio.

**Backend — comportamento**

- Passos 2-7 dependem do 1 (`pessoaIdentity`/`orfaoPlaceholder` precisam existir
  antes de terem chamador).
- Passo 6b (audit do `DeleteReserva`) depende do 1, como 2-7; toca
  `reserva_service.go`, logo entra na fila sequencial por lock daquele arquivo.
- Passo 8 (matar `normalizeIdentity`/`normalizeContact`/`e164Re`) depende de
  **2, 3 e 7** — antes disso ainda há chamadores e o passo não compila.
  ⚠️ **E arrasta `reserva_service_test.go` junto** (R1-B2): `:366-430` testa as
  duas funções puras **diretamente**, e `go vet` type-checka `_test.go`. Apagar a
  função no passo 8 e o teste dela no passo 9 deixaria o passo 8 sem *Done*
  alcançável — a instrução anterior ("resolver lá e voltar aqui") criava um
  ciclo. Os dois arquivos ficam **no mesmo passo 8**, mesmo precedente do passo
  25. O passo 9 vem depois e assume os blocos de função pura já removidos.
- Passos 1-8 tocam **três arquivos** (`reserva_service.go`, `split_service.go`,
  `reserva_service_test.go`) e a maioria o mesmo: são sequenciais por lock, não
  por lógica.

**Backend — migração de literais**

- Passos 9-17 dependem do bloco 1-8 estar fechado. Escrever a expectativa nova
  contra um service ainda em movimento é retrabalho garantido.
- ⚠️ **A suíte fica vermelha entre o passo 2 e o passo 17, e isso é esperado.**
  Não é o "vermelho por arquivo que ninguém mandou tocar" da P10 (T1) — é
  vermelho de comportamento, previsto e declarado: toda criação de reserva sem
  `pessoaId` passa a devolver 400. O *Done* de cada passo 9-17 é **o seu próprio
  arquivo verde** (`go test ./internal/almoco/ -run <prefixo do arquivo>`), não a
  suíte inteira. O pacote **compila** o tempo todo nesse intervalo, porque
  literal Go com campos nomeados aceita campo faltando.
- Passo 18 depende de **todos** os passos 9-17. É o único que quebra compilação
  se algum literal ficou para trás — e é para isso que ele existe.
- Passos 19 e 20 (integration novos) dependem do 8; compilam igual antes e depois
  do 18, então podem ser escritos em paralelo com a migração.

**Frontend**

- Passo 21 (`identidadeReservas.ts`) não depende de nada — é módulo puro; 22 é o
  seu Vitest.
- Passo 23 (`api.ts`) depende do **18**: o contrato TS espelha o Go, e escrevê-lo
  antes arrisca espelhar um contrato que ainda vai mudar (mesma regra do passo 13
  da P10).
- Passo 23b (`api.test.ts`) depende do **23** e nada mais — é o espelho de teste
  do contrato TS. Paralelizável com 24, 25 e 26.
- Passo 26 (`VinculoPessoaControl`) depende de 21 (importa o placeholder) e 23;
  27 é o seu teste.
- Passos 28, 29 e 30 (criação, detalhe, divisão) dependem do 23; o 29 depende
  também do 26.
- Passo 31 (identidade no Caixa) depende de 21 e 23. Passo 32 (edição inline +
  walk-in no Caixa) depende de **25, 26 e 31**.
- Passo 33 (folha) depende do 23 apenas — é a troca de uma chamada.
- Passo 34 (`realtime/reservas.ts`) depende de **31, 32 e 33**: enquanto qualquer
  consumidor ainda ler `name` do snapshot, estreitar o tipo trava o Coder em vez
  de informá-lo. Depois deles, `npm run check` vermelho = consumidor esquecido.

**E2E**

- Passo 35 (`seedPessoa` no `global-setup.ts`) precede 36-40.
- Passos 36-39 dependem de 35 **e** de todo o backend/frontend (18 e 34): e2e roda
  a stack inteira, e um seed novo contra a API antiga passaria por acidente.
- Passo 40 (smoke novo) depende de **tudo**. É o último passo de código.

**Docs e estado**

- Passos 41, 42 e 43 dependem do comportamento final estar fechado (8 e 18);
  podem rodar em paralelo com o e2e e entre si — arquivos distintos.

## Paralelização

O ganho real está na **migração de literais** (9-17): nove arquivos distintos,
nenhum compartilhado, todos independentes entre si depois que o bloco 1-8 fechou.
É o único trecho largo desta mordida.

Pares seguros:

- 9 ∥ 10 ∥ 11 ∥ 12 ∥ 13 ∥ 14 ∥ 15 ∥ 16 ∥ 17 (arquivos distintos; ver a ressalva
  de `-p 1` abaixo)
- 19 ∥ 20 (arquivos novos distintos), e ambos ∥ com a migração
- 21/22 ∥ 25 ∥ 23/24 (três áreas distintas de `src/lib/`)
- 28 ∥ 30 ∥ 33 (rotas distintas), depois que 23 fechou
- 36 ∥ 37 ∥ 38 (clusters de e2e sem arquivo comum)
- 41 ∥ 42 ∥ 43 ∥ 40

⚠️ **A trilha do backend atravessa a fronteira do pacote**, como na P10: o passo
17 é em `internal/pessoasmerge`, e o passo 18 quebra a compilação **daquele**
pacote se o 17 não tiver rodado. `just vet` é o sensor honesto de 18 — nunca
`go build`, que ignora `_test.go`.

⚠️ **`just test` roda com `-p 1` por correção, não por velocidade** (testing.md
§3): os pacotes dividem um emulador. Paralelizar *edições* dos passos 9-17 é
seguro; rodar `go test` de dois deles em terminais simultâneos reproduz
exatamente a falha intermitente que o `-p 1` existe para evitar.

### File locks — pares que NÃO podem ser paralelos

| Arquivo | Passos que o tocam |
|---|---|
| `backend/internal/almoco/reserva_service.go` | 1, 2, 3, 4, 5, 6, 8 — **sequenciais** |
| `backend/internal/almoco/reserva_types.go` | **18 apenas** — dono único da remoção dos campos e dos doc-comments dos três structs |
| `backend/internal/almoco/split_service.go` | 7 |
| `backend/internal/almoco/reserva_integration_test.go` | 12 (é também onde vivem `seedPessoa` e `rawID`, usados por toda a suíte — não movê-los) |
| `frontend/src/lib/reservaDraft.ts` + `.test.ts` | 25 (os dois no mesmo passo — o campo removido é obrigatório nos 12 literais) |
| `frontend/src/lib/realtime/reservas.ts` + `.test.ts` | **34 apenas** |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | 31 e 32 — **sequenciais, nunca paralelos** (o arquivo tem 1619 linhas e os dois passos mexem em regiões vizinhas) |
| `frontend/src/lib/components/pessoas/VinculoPessoaControl.svelte` | 26 |
| `frontend/e2e/global-setup.ts` | 35 |
| `backend/internal/almoco/reserva_service_test.go` | 8 e 9 — **sequenciais** (8 remove os testes de função pura; 9 migra os literais de payload) |
| `frontend/src/app.html` | 26 **apenas**, e só o comentário de `:58` — o subset **não muda**: `link_off` continua consumida por `VinculoLoginDialog.svelte:98` (verificado, R1-W1). Dono único do subset de Material Symbols (P10 R1-P1) |

## Riscos e questões em aberto

Pontos para o Critic (Fase 3). Os três primeiros são os que eu levaria a uma
segunda opinião antes de codar.

**§1 — A migração é maior que a feature.** O comportamento novo cabe em oito
passos de service; a migração de literais e de fixtures ocupa **vinte e um**
(9-17, 35-39). ~150 literais de `ReservaPayload` e ~45 de `SplitSide` em 9
arquivos Go, mais 9 arquivos de e2e que semeiam reservas sem `Pessoa`. Isso levanta
uma pergunta legítima de escopo: **vale carvar a P11 em duas mordidas** — (a)
contrato de backend + migração de testes Go, (b) identidade por HTTP no
frontend + e2e? O plano aposta que **não**: as duas metades não têm valor
isolado (o backend sozinho deixa o Caixa sem nomes na tela; o frontend sozinho
não tem o que resolver) e o intervalo entre elas seria uma janela com o Caixa
quebrado. Mas a decisão é da dona/Critic, não minha, e o custo de errar é alto.
Registrado como a primeira coisa a checar.

✅ **Veredito da Round 2: mordida única, como o plano propõe.** O argumento se
sustenta na verificação — a metade "só backend" deixa o Caixa e a folha sem nome
na tela (as duas leem identidade do documento cru, que some no passo 4), e a
metade "só frontend" não tem o que resolver porque a listagem ainda não faz o
join. Não é uma divisão em duas mordidas com valor isolado; é uma janela com a
tela do balcão quebrada no meio. O que **de fato** reduz o risco de tamanho já
está no plano: os dois gates de ferramenta (18 e 34) e o *Done* por arquivo nos
passos 9-17.

**§2 — Assimetria de tombstone entre criar e dividir.** Depois desta mordida
`CreateReserva` **rejeita** `pessoaId` de `Pessoa` mesclada (D16, 400) e
`SplitReserva` **absorve** (resolve para a canônica). O argumento está na
§Abordagem 5 — na divisão o id vem pré-preenchido da reserva original, não de uma
busca fresca, então rejeitar viraria beco sem saída.

✅ **RESOLVIDO pela Round 2 — a assimetria está correta, opção (a).** A
verificação que o Architect pediu foi feita: a busca **filtra tombstone dos dois
lados**, em memória, antes de devolver — `SearchByNome`
([pessoas/service.go:324-328](../../backend/internal/pessoas/service.go#L324)) e
`SearchByTelefone` ([:355-359](../../backend/internal/pessoas/service.go#L355))
ambas só acumulam `p.MergedInto == ""`. Logo **um id recém-escolhido no picker
nunca é tombstone**, e o único caminho por onde um tombstone chega ao split é o
pré-preenchimento a partir da reserva original — exatamente o caso que a
§Abordagem 5 quer absorver. A opção (b) (restringir a resolução ao lado herdado)
protegeria contra um cenário que não existe, ao custo de dois caminhos de código.
Nenhuma mudança no plano.

**§3 — A herança da divisão só é segura por causa de uma guarda de UI.** No wire,
lado sem `pessoaId` = herda o da original. A tela nunca produz isso (§Abordagem
8), mas um consumidor futuro que monte o payload de outro jeito atribui o pedido à
pessoa errada **sem erro nenhum** — o mesmo formato de risco que o §2 da P10
levantou para `""` no PATCH, e que lá foi aceito porque `patchPessoaId` virou
produtor único. Aqui não há produtor único equivalente. Alternativa que o Critic
deve pesar: dar a `SplitSide.PessoaID` os mesmos três estados do irmão
(`json.RawMessage`: ausente = herda, `null`/`""` = **400**, `"<id>"` =
autoritativo), o que torna "herdar" um pedido explícito de omissão em vez de um
efeito colateral de string vazia. Custo: mais um clone de `parseNullableField`
e mais literais migrados. **Isto fecharia também a assimetria §9 da P10** (os dois
campos `PessoaID` do mesmo arquivo com semânticas diferentes), que continua
aberta neste plano.

✅ **Veredito da Round 2: manter `string` simples, risco aceito e registrado.**
Nenhum caminho produz **reserva órfã** — a herança de `""` responde 400 (passo
7.3) e a guarda dos dois lados (passo 30) impede a UI de omitir. O que sobra é
"cliente de API futuro atribui o pedido à pessoa errada em silêncio", e hoje não
existe cliente de API fora do SPA. Trocar para três estados é redesign de
contrato, não correção de verificação — fora do mandato da Round 2 e caro
(mais um clone de `parseNullableField` + os 45 literais de `SplitSide` migrados
com sintaxe nova). Fica como risco residual explícito; se algum dia houver
consumidor externo, é a primeira coisa a apertar.

**§4 — A janela vermelha do backend é longa.** Entre os passos 2 e 17 a suíte de
`almoco` fica vermelha por comportamento. É previsto e declarado, mas cria um
estado onde "vermelho esperado" e "vermelho novo" se confundem — exatamente o
tipo de ambiguidade que fez a P10 travar o Coder. Mitigação no plano: cada passo
9-17 tem *Done* por arquivo (`go test -run`), e o passo 18 tem *Done* de
compilação. O Critic deve julgar se isso basta ou se algum passo intermediário
precisa de um "estado esperado da suíte" escrito por extenso.

**§5 — Leituras extras no read-set dos caminhos quentes.** `SetCheckin` e os três
de pagamento passam a ler `pessoas/{id}` **dentro** da transação, só para
preencher a resposta. É +1 documento no read-set do caminho mais disputado do
balcão. A alternativa (resolver depois do commit) foi recusada porque exigiria
fallback *best-effort* sobre uma mutação já persistida. Vale o Critic pesar um
terceiro caminho: **não** preencher identidade nessas cinco respostas e fazer a
listagem ser a única fonte de identidade — o que quebraria a tela de listagem,
que substitui a linha pela resposta do pagamento (`reservas/+page.svelte:96,124,144`).

**§6 — O audit passa a citar o nome resolvido da `Pessoa`.** É melhor que citar
um id, mas cria uma dependência nova: se a `Pessoa` não resolver no momento da
escrita, o histórico grava o placeholder. É aceitável (o audit é um instantâneo
do momento, e o `pessoaId` continua no documento), mas é mudança de significado
de uma string que alguém pode estar lendo em relatório.

**§7 — Cache negativo nunca é re-tentado na sessão.** Um `pessoaId` que devolveu
404 fica marcado como ausente até o refresh da página. É o preço de não
re-disparar a chamada a cada snapshot, e o caso só existe defensivamente (não há
caminho de produto que apague uma `Pessoa`). Se algum dia houver, a linha do
Caixa mostra o placeholder até o F5.

**§8 — Busca do Caixa durante a janela de resolução.** Entre o `onMount` e a
chegada da semeadura, as linhas têm `name === ""` e a busca por nome não acha
nada. Mitigação prevista: manter o estado `carregando` da página até a semeadura
chegar (a página já tem esse estado para o primeiro snapshot). O Critic deve
verificar que o passo 31 diz isso, e não só "semeia o cache".

**§9 — Correção inline não conta como rascunho sujo.** Fechar a linha expandida do
Caixa com uma correção de nome digitada e não salva descarta o texto sem avisar.
É consequência direta de serem dois recursos com dois botões (P10 §Abordagem 4 /
§Risco 3) e o plano aceita, apoiado no rótulo explícito da ação
("Salvar correção da pessoa"). O `ReservaDraft` deliberadamente **não** cresce
para cobrir campos de outro recurso.

**§10 — Efeito colateral no `pessoasmerge`.** Com toda reserva vinculada, o sweep
de re-apontamento (`CollectionGroup("reservas").Where("pessoaId","==",…)`) passa
a alcançar um volume maior de documentos e o "resíduo" de uma mesclagem passa a
contar reservas que antes eram órfãs e invisíveis. Nenhuma linha de código muda
lá — mas o comportamento observável de uma mesclagem muda de escala, e há um
teste de merge (`merge_integration_test.go:244`) que atravessa a fronteira.

**§11 — Svelte 5: `onclick={fn}` passa `MouseEvent` como primeiro argumento.**
Achado R2-W2 da P10, que aqui volta a ter alvo: o botão novo de correção inline e
qualquer handler do Caixa que ganhe parâmetro. Regra carregada para os passos 26 e
32 — sempre `onclick={() => fn(false)}`. Invisível ao `npm run check` e ao smoke.

**Questão em aberto — resolvida (2026-08-18).** O `StatusBadge` "Vinculada" do
`ReservaCard` (P10, Q2) ficaria **sempre ligado** depois desta mordida —
indicador que nunca varia é ruído. A dona decidiu remover: entrou o **Passo 44**
em `tasks.md` (remove `vinculada` de `reservaCard.ts`, o bloco da badge em
`ReservaCard.svelte` e os dois casos correspondentes em `reservaCard.test.ts`;
a badge de "Check-in", que varia, fica).

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente — nenhum pacote novo, nenhuma rota nova; o join copia `ListAgendamentos` e o helper de identidade é o quarto clone declarado
- [x] Contrato de API definido antes de qualquer código — incluindo a tabela de três estados por método, os status novos e a tabela do que **deixa** de acontecer
- [x] Mudança de Firestore identificada — dois campos **saem** do documento; sem coleção, sem index, sem rule (e a não-mudança de `firestore.rules` é decisão registrada, não omissão)
- [x] Auth + checagem de role antes de I/O incluídas no plano — `requireAlmoco` inalterado; as três rejeições de `pessoa é obrigatória` acontecem **pré-transação**
- [x] Mutação com audit usa batch/transaction — as mutações continuam nos `RunTransaction` existentes, com audit no mesmo commit (AD-002); o join de identidade entra no bloco de **leituras**, antes de qualquer escrita
- [x] CORS considerado — sem mudança de origin, nenhuma rota nova
- [x] Plano de teste cobre service sem emulator (passo 9), integration com I/O real (19, 20 + os nove arquivos migrados) e smoke de browser (40)
- [x] Smoke e2e decidido explicitamente — **aplica**, com dois happy-paths e a matriz deliberadamente **não** repetida (já existe na P10), mais o contrato de fixture e a migração dos 9 arquivos que semeiam reservas
- [x] Nenhum passo modifica vários arquivos não relacionados — as exceções declaradas são o passo 25 (`reservaDraft.ts` + teste, campo obrigatório) e os passos 36-38 (clusters de e2e mecanicamente idênticos)
- [x] Oportunidades de paralelização e file locks declarados — inclusive o aviso de que testes não paralelizam (`-p 1`) e que o passo 17 atravessa a fronteira do pacote
- [x] Frontend: guards reativos com `if (browser)` — nenhum `goto` reativo novo (os controles vivem em rotas já guardadas); stores intocadas; o módulo novo é puro e o componente é subscribe-only sobre `api`
- [x] pt-BR em mensagens de erro retornadas — todas as mensagens novas ou reusadas estão na tabela do contrato
