# Architect: Catálogo de Pessoas — Merge de duplicatas (P4)

> Fase 2 — Decisões de design. Aprovado antes de começar a codar.
> Checklist de implementação em [tasks.md](tasks.md).

## Approach

A mesclagem é uma operação **composta**: lê e escreve em quatro coleções de três
módulos diferentes (`pessoas`, `membros`, `almoco`, `atendimento`), tudo numa
transaction só. Isso força a primeira decisão, e ela é estrutural.

### D0 — A mesclagem REAPROVEITA registros; não cria nenhum

Nenhum documento novo nasce da mesclagem (à parte dos docs de audit). A `Pessoa` **target
sobrevive com o mesmo ID**; a duplicata continua existindo como tombstone. Na consolidação,
o `Membro` do target sobrevive com o mesmo ID e o da duplicata é absorvido e removido.

Duas consequências que valem para o resto do desenho:

- Toda referência que já apontava para o **target** permanece válida e **não é tocada**.
  Só as da duplicata são reescritas — por isso a contagem de operações (D7) depende do
  volume de vínculos da *duplicata*, não da soma dos dois lados.
- A alternativa — criar um registro canônico limpo e sepultar os dois — foi descartada:
  dobraria as escritas e quebraria a estabilidade do ID do target, que módulos já
  referenciam.

### D1 — Pacote novo `internal/pessoasmerge` (o merge NÃO cabe em `pessoas`)

`membros` já importa `pessoas` (`membros/service.go` usa `pessoas.Collection`), e
`almoco` e `atendimento` também. Se `pessoas` importasse `membros` para consolidar o
registro de Membro, o build quebraria com **ciclo de import**.

A saída é um pacote **composidor** no topo da hierarquia: `internal/pessoasmerge`
importa `pessoas`, `membros`, `almoco` e `atendimento`; ninguém importa ele exceto
`cmd/server/main.go`. Mantém as camadas `handler/service/types` de AD-001 e não mexe na
direção de nenhuma dependência existente.

### D2 — Escolha por FONTE, não por VALOR

O `Analyst.md` exige que `Name`/`Phone`/`Endereco`/`AutorizaImagem` do resultado sejam
sempre **um dos dois valores originais** — nunca edição livre. Se o payload carregasse o
valor literal escolhido, essa regra viraria promessa da UI, não do servidor.

O payload carrega o **seletor de origem** — `"target"` ou `"duplicate"` — por campo. O
service lê os dois documentos dentro da transaction e aplica o valor do lado escolhido.
A regra passa a ser estruturalmente impossível de violar, e ganha-se de brinde imunidade
a valor obsoleto: se alguém editar uma das pessoas entre a comparação e a confirmação, o
merge grava o valor **corrente** da fonte escolhida, não um valor stale que a tela viu.

### D3 — Identificadores cross-módulo exportados

`pessoas.Collection` e `membros.Collection` já são exportados exatamente para consumo
cross-módulo (o comentário em `pessoas/types.go:9-11` diz isso com todas as letras). O
merge estende o mesmo precedente:

| Pacote | Passa a exportar | Por quê |
|---|---|---|
| `pessoas` | `FoldName`, `CanonPhone`, `PessoaData`, `MergedIntoFromSnap` | `MergedIntoFromSnap` é consumida pelos três módulos para rejeitar vínculo novo com tombstone (D16); as demais, recalcular `nameFold`/`phoneKey` do `Name`/`Phone` escolhidos, com a MESMA heurística de `CreatePessoa` — duplicar a função garantiria drift. `PessoaData` (hoje `pessoaData`, `service.go:135`) porque o merge reescreve os dois docs de `Pessoa` inteiros (D14) |
| `atendimento` | `Collection` (`"agendamentos"`) | hoje é `collection` privada em `service.go:21`; vira `const Collection` em `types.go` e `collection = Collection` no service (diff mínimo) |
| `almoco` | `EventosCollection`, `ReservasSubcollection` | idem, a partir de `service.go:19-20` |
| `membros` | `PapelSecretario`, `SnapToMembro`, `MembroData` | o merge precisa ler e reescrever um `Membro` tipado; duplicar o mapeamento snapshot↔struct é o tipo de coisa que silenciosamente diverge quando o módulo Membros ganhar um campo |

### D4 — Reservas são **subcoleção** → collection group query + índice novo

Descoberta na leitura do código, e ela contradiz uma imprecisão do `Analyst.md`:

- Reservas vivem em `eventos/{eventoId}/reservas/{reservaId}` (`almoco/service.go:19-20`),
  não numa coleção raiz. Achar toda reserva que aponta para a duplicata exige
  `CollectionGroup("reservas").Where("pessoaId","==",dup)` — e query de collection group
  **não** é servida pelo índice single-field automático (esse é `COLLECTION`-scoped).
  Exige entrada explícita `queryScope: "COLLECTION_GROUP"` em `firestore.indexes.json`.
  **Esse índice precisa estar deployado antes do código que o consulta** (ver *Risks* §5).
- O `Analyst.md` fala em re-apontar "`Left.pessoaId` e `Right.pessoaId`" do split. Isso
  não existe como shape persistido: `SplitReserva` cria **duas `Reserva` independentes**,
  cada uma com seu campo `pessoaId` plano (`almoco/split_service.go:347,413`). O
  re-apontamento é uniforme — uma query pega os dois lados sem tratamento especial.
  Divergência de spec anotada aqui em vez de reescrever o `Analyst.md` retroativamente.

`agendamentos` e `membros` são coleções raiz com filtro de igualdade em `pessoaId` →
índice automático, nada a fazer (`membros/service.go:377` já faz essa query hoje).

**Custo do índice (verificado, não estimado):** Firestore **Standard** — a edição deste
projeto — cobra por documento lido/escrito/deletado; entradas de índice **não** geram
cobrança de escrita própria, entram só no armazenamento. Cada entrada guarda ID da
coleção + valor do campo + nome do documento (~150–200 bytes). Dez mil reservas ≈ 2 MB,
dentro do free tier de 1 GiB. Na edição **Enterprise** isso mudaria (índices consomem
write units por escrita), mas não é o caso aqui. Custo real do índice é **operacional**,
não financeiro: ordem de deploy (*Risks* §5).

Alternativa sem índice nenhum, considerada e descartada: iterar `eventos` e consultar a
subcoleção `reservas` de cada um (aí o índice single-field automático basta). Funciona,
mas troca uma query por N dentro de uma transaction que tem teto de tempo. Como o índice
é gratuito, a troca não se paga.

### D5 — Tombstone: filtro em Go, não no Firestore

`Pessoa` ganha `MergedInto string` + `MergedAt *time.Time`. Documentos existentes não têm
os campos; `snapToPessoa` já lê tudo com `ok`-check e cai em zero value — **sem backfill**.

As buscas **não** ganham `Where("mergedInto","==","")`. Somar essa igualdade à range query
de dois bounds em `nameFold` exigiria índice composto e quebraria o desenho de AD-038
(dois bounds no mesmo campo = single-field automático); o mesmo vale para a igualdade em
`phoneKey`. O filtro roda **em memória**, depois do `GetAll()`, junto do `sort.Slice` que
já existe. O custo é nulo: o resultado já é um prefixo pequeno, e tombstones são raros.

### D6 — Dois endpoints: comparação (GET) e mesclagem (POST)

O `Analyst.md` exige que o bloqueio por falta de `secretario` apareça **antes** de o
operador escolher campo algum. Isso pede um endpoint de leitura próprio — a tela precisa
dos dois registros lado a lado de qualquer forma, para a escolha campo a campo.

A comparação é **informativa**; o portão real é o `POST`, que revalida tudo. Defesa em
profundidade — a UI nunca é a autorização (convenção frontend §5).

O `endereco` dos dois `Membro`s só entra na resposta da comparação se o chamador for
`secretario`.

**Correção R1-B1 — a resposta NÃO pode serializar `membros.Membro` direto.**
`membros.Membro.Endereco` é `string` com tag `json:"endereco"` (`membros/types.go:39`),
sem `omitempty` e sem ponteiro: qualquer `*membros.Membro` no wire emite a chave
`endereco` sempre, vazando o campo restrito para um ator só-`gestao`. O struct que já
resolve isso é o **`MembroView`** (`membros/types.go:57-58`, `Endereco *string` com
`omitempty`), mas ele carrega `Name`/`Phone`/`EmDia` que a comparação não precisa e cuja
derivação exige `anoCorrente`. A comparação usa um tipo **próprio do `pessoasmerge`**,
`MembroResumo`, com só o que a tela compara e `Endereco *string` `omitempty` —
preenchido exclusivamente quando `callerRoles["membros"] == membros.PapelSecretario`.
`BR-MBR-009` intacta.

O que sai restrito na comparação é **só `endereco`**. `Pessoa.Phone` sai sempre para
quem tem `roles.gestao`: escolher qual telefone sobrevive é o núcleo da operação, e o
telefone já é visível a esse ator pelas buscas do catálogo (`BR-ACL-018`).

### D7 — Teto de operações: contar dentro da transaction, antes de escrever

Transaction do Firestore aceita no máximo **500 escritas**. A conta é
`2 (as duas Pessoas) + nReservas + nAgendamentos + membroWrites (0..2) + nAudit (1..2)`.
O service faz todas as leituras, soma, e se estourar retorna `409` **antes da primeira
escrita** — a transaction aborta sem commit, então "nenhuma escrita parcial" sai de graça.

### D8 — Montagem no chi sem ciclo

`pessoas.Handler.Router()` passa a receber `mergeRoutes http.Handler`. `http.Handler` é
stdlib, então `pessoas` **não** importa `pessoasmerge` — sem ciclo — e a URL fica limpa
(`/api/v1/pessoas/merge`). O merge tem o seu próprio `InjectCallerRoles` (a chave de
context de `pessoas` é privada do pacote), mesma duplicação já aceita entre `pessoas` e
`atendimento`.

### D9 — Consolidação de `Membro`

Roda só quando **ambos** os lados têm registro. Sobrevive o `Membro` do target:

| Campo | Regra |
|---|---|
| `dataRegistro` | o **menor** (mais antigo) dos dois — a primeira filiação |
| `renovacoes` | união das duas listas, dedupada por `ano`; empate no mesmo ano → prevalece a de `data` mais antiga; empate duplo (mesmo `ano` e mesma `data`) → prevalece a do target, deterministicamente (Risk §7); ordenada por `ano` no fim |
| `endereco` | seletor de origem do payload (D2) |
| `autorizaImagem` | seletor de origem do payload (D2) |
| `pessoaId` | o do target (inalterado) |
| o `Membro` da duplicata | `tx.Delete` — conteúdo integralmente absorvido; o audit nomeia o ID absorvido |

`emDia` continua derivado (`BR-MBR-002`) — nada a gravar. `BR-MBR-001` e `BR-MBR-004`
saem preservadas por construção.

**Tipos (R1-W7).** `dataRegistro` e `Renovacao.Data` são `string` ISO `YYYY-MM-DD`
(`membros/types.go:28,40`), **não** `time.Time`. Comparar por `<` de string já dá ordem
cronológica no formato fixo — nada de `time.Parse` no caminho de decisão.

**Por que o `dataRegistro` mais antigo é obrigatório, e não só semântico (R1-W8).**
`validarAnoRenovacao` (`membros/service.go:108`) rejeita renovação de ano **anterior ao
ano de registro** — é a forma executável de `BR-MBR-004`. Se o consolidado ficasse com o
`dataRegistro` mais **novo**, a união de `renovacoes` conteria anos abaixo de
`anoRegistro`: um `Membro` persistido em estado que a própria API do módulo Membros
rejeitaria. Escolher o mais antigo não é preferência de leitura do histórico — é o que
mantém o registro consolidado válido. Não "otimizar" para o do target.

Quando **só a duplicata** tem `Membro`, é re-apontamento simples (`pessoaId` → target),
sem consolidação e **sem** exigir `secretario`.

### D10 — Audit

Um doc de audit `entityType: "pessoa"`, `targetUid: targetID`, descrevendo a mesclagem
(nome da duplicata, ID absorvido, contagem de referências re-apontadas).

**Um segundo doc `entityType: "membro"` sempre que o `Membro` foi tocado (R1-W2)** — não
só na consolidação. Os dois caminhos mutam o módulo Membros e os dois precisam ser
auditáveis pela trilha normal do módulo:

| Caso | Audit `membro` | `targetUid` |
|---|---|---|
| ambos têm `Membro` (consolidação) | sim — ação nomeia o ID absorvido | `Membro` do target |
| só a duplicata tem `Membro` (re-aponta `pessoaId`) | sim — ação nomeia a `Pessoa` de origem e a de destino | `Membro` re-apontado |
| só o target tem, ou nenhum tem | não — nada foi escrito | — |

Ambos no mesmo `RunTransaction` (AD-002). Isso mantém a conta de `nAudit` do D7 em
`1..2` — o segundo doc existe exatamente quando `membroWrites > 0`.

As transactions da varredura (D13) carregam **o seu próprio audit**, ver D13.

### D11 — Resolução de tombstone

Antes de qualquer decisão, tanto na comparação quanto na mesclagem: se o ID informado tem
`mergedInto` preenchido, segue o ponteiro **uma vez** e opera sobre o canônico. A
profundidade é 1 por invariante (`mergedInto` sempre aponta para registro vivo), mas a
implementação faz um laço com teto defensivo — dado corrompido não pode virar loop
infinito. A resposta devolve `resolvedTargetId`/`resolvedDuplicateId` para a tela mostrar
qual registro foi de fato usado. Se os dois resolverem para o mesmo ID → `400`.

### D12 — Lógica pura separada da transaction

União/dedup de nicknames e UIDs, dedup de renovações, escolha de `dataRegistro`, resolução
do seletor de origem e contagem de operações ficam em **funções puras** em
`pessoasmerge/merge.go`, sem `*firestore.Client`. É o que permite testar a regra inteira
sem emulator (AD-008, `testing.md` §1) — o `service.go` só orquestra I/O em volta delas.

### D13 — Varredura de reconciliação pós-commit (fecha o phantom read)

Decisão habilitada por uma restrição que a dona relaxou na revisão da Fase 2: **a
mesclagem pode demorar — é tarefa rara.** Isso torna barato o que antes não valeria.

Transaction do Firestore trava os documentos **lidos**, não o predicado da query (*Risks*
§1): uma `Reserva` criada para a duplicata entre a leitura e o commit escapa do
re-apontamento e vira referência órfã. Depois do commit, o service **re-executa as queries
de referência** para o ID da duplicata; se sobrou alguma, roda outra transaction
re-apontando só as retardatárias, repetindo até zerar, com teto de **3 rodadas**.

Converge rápido por construção: após a primeira rodada a duplicata está tombstoned e sumiu
da busca, então nenhuma origem nova consegue produzi-la — sobra só tela já aberta com o ID
em mãos. Se após 3 rodadas ainda restar algo (sinal de patologia), a resposta reporta a
contagem pendente em vez de mentir que ficou limpo.

A varredura fica **fora** da transaction principal, de propósito: o commit principal já é
atômico, e a reconciliação é convergência eventual sobre um resíduo raro. Enfiá-la dentro
só ampliaria a janela de contenção sem fechar a lacuna — o phantom é exatamente aquilo que
a transaction não enxerga.

**Audit da varredura (R1-W1).** Cada rodada de reconciliação re-aponta `pessoaId` em
documentos reais — é mutação de estado, e AD-002 não abre exceção para "escrita de
convergência". Cada transaction de rodada commita **um** doc de audit
`entityType: "pessoa"`, `targetUid: targetID`, ação nomeando a rodada e a contagem
re-apontada (ex.: `"mesclagem: reconciliação rodada 2 — 1 referência retardatária
re-apontada"`), no MESMO commit das escritas da rodada. Um audit por rodada, não por
documento — mesmo precedente das cópias de bebida em `CreateEvento` (AD-023): a
granularidade é a operação que o usuário percebe. Rodada que não encontra retardatária
não escreve nada e não gera audit.

### D14 — Mecânica de escrita: `tx.Update` de campo, não `tx.Set` de documento (R1-W3)

O re-apontamento toca documentos de módulos que o `pessoasmerge` **não** sabe serializar.
`Reserva` tem 12 campos, `snapToReserva`/`reservaData` são privados de `almoco`
(`almoco/reserva_service.go:289`), e `Agendamento` é análogo em `atendimento`. Reescrever
o doc inteiro exigiria exportar esse mapeamento dos dois pacotes — muita superfície nova,
e qualquer campo esquecido no round-trip vira perda silenciosa de dado.

Re-apontamento é escrita de **campo**:

```go
tx.Update(ref, []firestore.Update{
    {Path: "pessoaId",  Value: targetID},
    {Path: "updatedAt", Value: now},
})
```

Vale para `reservas`, `agendamentos` e para o `Membro` re-apontado sem consolidação.

Duas exceções, onde o doc é reescrito inteiro porque o pacote **já** expõe o mapeamento:

- **`Pessoa` target e duplicata** — `tx.Set(ref, pessoas.PessoaData(p))` com o struct lido
  na própria transaction e mutado. Requer exportar `pessoaData` → **`PessoaData`** junto
  de `FoldName`/`CanonPhone` (acréscimo ao D3).
- **`Membro` consolidado** — `tx.Set(ref, membros.MembroData(m))`, o `MembroData` já
  previsto no D3.

### D15 — As duas permissões rodam em momentos diferentes (R1-W4)

`roles.gestao` é checado **antes de qualquer I/O**, no topo de `Preview` e de `Merge` —
padrão de todos os services do repo.

`roles.membros == secretario` **não pode** rodar aí: saber se a operação consolida exige
ler os dois `Membro`s. O gate roda **dentro** da transaction, depois de todas as leituras
e **antes da primeira escrita** — retornar `*HTTPError` do closure aborta o
`RunTransaction` sem commit, então "nenhuma escrita, nem parcial" continua valendo de
graça (mesma propriedade que o D7 usa para o teto de 500).

Consequência de teste: a regra em si — *"consolida ⇒ exige secretario"* — vive numa função
**pura** (`podeConcluir(consolida bool, callerRoles map[string]string) error`) em
`merge.go`, testável sem emulator e sem cliente. `service_test.go` com cliente `nil` só
consegue cobrir os gates pré-I/O (`roles.gestao`, IDs iguais, seletor malformado); o 403
de consolidação **não** é testável ali (R1-B3).

### D16 — Tombstone tem que ser rejeitado nos QUATRO write paths que validam `pessoaId` (R2-B1)

O `mergedInto` só serve para alguma coisa se ninguém conseguir criar referência nova
apontando para o registro morto. Hoje, quatro caminhos validam o vínculo com um `tx.Get`
de mera existência — e um tombstone **existe**:

| Path | Onde |
|---|---|
| `CreateReserva` | `almoco/reserva_service.go:801` |
| `SplitReserva` (os dois lados) | `almoco/split_service.go:144` |
| `CreateAgendamento` | `atendimento/service.go:268` |
| `CreateMembro` | `membros/service.go:384` |

O último é o que sangra. `CreateMembro` checa unicidade com
`Where("pessoaId","==",pessoaID)` (`membros/service.go:377`) — escopado ao ID da
**duplicata**. Uma aba velha cria um `Membro` para a duplicata tombstoned e a pessoa
canônica passa a ter **dois** `Membro`s: exatamente o que o `Analyst.md` promete que vale
"em todo estado observável". A varredura do D13 não cobre isso — ela fecha uma janela de
segundos, e este é um buraco permanente.

**Decisão: rejeitar, não seguir o ponteiro.** O merge segue o ponteiro (D11) porque lá o
operador está deliberadamente mirando o registro; nestes quatro, o `pessoaId` veio de uma
tela cujo estado envelheceu. Seguir silenciosamente gravaria um vínculo que o usuário não
escolheu. Rejeitar com `400` força um re-search — e a busca já não devolve tombstone
(D5), então o re-search leva ao canônico sozinho.

Helper exportado por `pessoas` para os três pacotes consumirem, sem duplicar a leitura:

```go
// MergedIntoFromSnap devolve o ID canônico se o snapshot é um tombstone, ou "".
func MergedIntoFromSnap(snap *firestore.DocumentSnapshot) string
```

Cada site já tem o snapshot em mãos — a checagem é uma linha e uma mensagem em pt-BR
("esta pessoa foi mesclada com outra; busque novamente"). Continua sendo leitura antes de
escrita nas quatro transactions.

### D17 — Duas reservas da mesma pessoa no mesmo evento é saída legítima do merge (R2-W2)

`BR-ALM-RSV-027` (`docs/business-rules/almoco-fraterno/reservas.md:171`,
`almoco/reserva_service.go:813-821`) alerta sobre `pessoaId` repetido no mesmo evento —
`409` **dispensável por `force`**, ou seja, regra *soft*. Se as duas pessoas duplicadas
tinham reserva no mesmo evento, o merge produz esse estado por um caminho que nunca vê a
checagem.

Isso é **correto** e fica como está: as duas reservas eram reais, o alerta existe para
pegar dupla-digitação na criação, e transformá-lo em erro aqui obrigaria a rejeitar uma
mesclagem legítima ou a fundir reservas — bem além do escopo (`Analyst.md` §Excluded:
"qualquer mudança de semântica de negócio em `Reserva`… além do re-apontamento"). O que
falta é a documentação dizer isso, para ninguém tratar como bug depois (Step 29b).

### D18 — Contadores vivem DENTRO do closure da transaction (R2-W5)

`RunTransaction` **re-executa o closure** em contenção. Contador de referências
re-apontadas declarado fora do closure acumula entre tentativas: o audit passa a mentir a
contagem e o `Referencias` da resposta também. Todo contador usado para montar a string de
audit ou o corpo da resposta é declarado dentro do closure, ou zerado na primeira linha
dele. Vale igualmente para as transactions da varredura (D13).

### D19 — Ordem de revert (R2-W6)

Brownfield, e um dos passos é porta de mão única. Revert na ordem:

1. `cmd/server/main.go` — desmonta as rotas do merge (feature some da API).
2. `pessoasmerge/` inteiro + a mudança de assinatura em `pessoas.Router` e no
   `handler_test.go`.
3. Os exports cross-módulo (Steps 2, 5, 6, 7) — só depois de 2, senão nada compila.
4. O `fieldOverride` (Step 1) — por último, e opcional: índice sobrando não quebra nada.

**Não reverter o Step 4** (busca filtrando tombstoned) enquanto existir qualquer `Pessoa`
com `mergedInto` preenchido. Reverter faz os registros mesclados **reaparecerem** na busca
como duplicatas ressuscitadas, agora sem nenhuma referência apontando para eles — pior que
o estado original. Se for preciso reverter tudo, o Step 4 sai só depois de limpar os
tombstones à mão.

## API Contract

| Method | Route | Request body | Response | Auth |
|---|---|---|---|---|
| `GET` | `/api/v1/pessoas/merge/preview?targetId=<id>&duplicateId=<id>` | — | `MergePreview` | Bearer + `roles.gestao` |
| `POST` | `/api/v1/pessoas/merge` | `MergePessoasPayload` | `MergeResult` | Bearer + `roles.gestao`; **+ `roles.membros == "secretario"`** se `consolidaMembro` |

```go
// Seletor de origem — o único vocabulário aceito para campo em conflito (D2).
type Origem string // "target" | "duplicate"

type MergePessoasPayload struct {
    TargetID    string `json:"targetId"`
    DuplicateID string `json:"duplicateId"`
    Name        Origem `json:"name"`
    Phone       Origem `json:"phone"`
    // Só lidos quando a operação consolida Membro; ignorados caso contrário.
    Endereco       Origem `json:"endereco"`
    AutorizaImagem Origem `json:"autorizaImagem"`
}

type MergePreview struct {
    Target              *pessoas.Pessoa `json:"target"`
    Duplicate           *pessoas.Pessoa `json:"duplicate"`
    ResolvedTargetID    string          `json:"resolvedTargetId"`
    ResolvedDuplicateID string          `json:"resolvedDuplicateId"`
    ConsolidaMembro     bool            `json:"consolidaMembro"`
    PodeConcluir        bool            `json:"podeConcluir"`
    MotivoBloqueio      string          `json:"motivoBloqueio"` // "" quando PodeConcluir
    Referencias         Referencias     `json:"referencias"`
    // nil quando o lado não tem Membro. NUNCA é membros.Membro: aquele struct
    // serializa `endereco` incondicionalmente (R1-B1).
    MembroTarget    *MembroResumo `json:"membroTarget,omitempty"`
    MembroDuplicate *MembroResumo `json:"membroDuplicate,omitempty"`
}

// MembroResumo é o recorte de Membro que a comparação expõe. Endereco é *string
// com omitempty — preenchido só quando o chamador é secretario (BR-MBR-009);
// nil para qualquer outro papel, e a chave nem aparece no JSON.
type MembroResumo struct {
    ID             string              `json:"id"`
    DataRegistro   string              `json:"dataRegistro"` // ISO YYYY-MM-DD
    Renovacoes     []membros.Renovacao `json:"renovacoes"`
    AutorizaImagem bool                `json:"autorizaImagem"`
    Endereco       *string             `json:"endereco,omitempty"`
}

type Referencias struct {
    Reservas     int `json:"reservas"`
    Agendamentos int `json:"agendamentos"`
    Membros      int `json:"membros"`
}

// MergeResult é o corpo do POST. NÃO é pessoas.Pessoa (R2-B3): o Analyst exige
// informar qual registro foi de fato usado quando um dos IDs era tombstone
// (Analyst.md §Behaviour), e o D13 exige reportar honestamente o resíduo que a
// varredura não conseguiu convergir. Nenhum dos dois cabe numa Pessoa.
type MergeResult struct {
    Target              *pessoas.Pessoa `json:"target"`
    ResolvedTargetID    string          `json:"resolvedTargetId"`
    ResolvedDuplicateID string          `json:"resolvedDuplicateId"`
    // Referências efetivamente re-apontadas (transaction principal + varredura).
    Reapontadas Referencias `json:"reapontadas"`
    ConsolidouMembro bool   `json:"consolidouMembro"`
    // > 0 quando a varredura esgotou as 3 rodadas e ainda sobrou referência.
    // A tela avisa em pt-BR em vez de declarar sucesso limpo (D13).
    ResiduoPendente int `json:"residuoPendente"`
}
```

**Códigos de erro (mensagens em pt-BR):**

| Situação | Código |
|---|---|
| sem `roles.gestao` | `403` "acesso negado" |
| consolida `Membro` e ator não é `secretario` | `403` "Ambas as pessoas possuem registro de membro. Concluir esta mesclagem exige papel de secretário no módulo Membros." |
| `targetId` == `duplicateId`, ou iguais após resolver | `400` |
| qualquer um dos IDs não existe | `400` "pessoa não encontrada" |
| seletor de origem inválido (nem `target` nem `duplicate`) | `400` |
| total de operações > 500 | `409` |

## Data Model Changes

**`pessoas/{id}`** — dois campos aditivos, sem migração e sem backfill (ausente = zero
value, já tratado por `snapToPessoa`):

| Campo | Tipo | Semântica |
|---|---|---|
| `mergedInto` | `string` | `""` = registro vivo; senão, ID da `Pessoa` canônica |
| `mergedAt` | `*time.Time` | `nil` quando vivo |

**`membros/{id}`** — sem campo novo. `dataRegistro` e `renovacoes`, hoje imutáveis pós-criação,
passam a ser graváveis **exclusivamente** por este caminho (registrado no `Delta.md`).

**`firestore.indexes.json`** — um `fieldOverride` novo no array `fieldOverrides` (hoje
`[]`).

**Armadilha (R1-B5): `fieldOverrides` é substituição, não acréscimo.** O array `indexes`
de um override declara o conjunto **completo** de índices single-field daquele campo — o
que não estiver listado é **removido**, inclusive os automáticos que o Firestore mantinha
sozinho. Declarar só a entrada `COLLECTION_GROUP` apagaria os índices `COLLECTION`
ASCENDING/DESCENDING/`ARRAY_CONTAINS` de `reservas.pessoaId`. Nenhuma query de hoje usa
esses (nada em `almoco` faz `Where("pessoaId", ...)`), então a quebra não apareceria
agora — apareceria na próxima fatia que precisasse deles, sem pista da causa. Enumerar
os quatro:

```json
{
  "collectionGroup": "reservas",
  "fieldPath": "pessoaId",
  "indexes": [
    { "order": "ASCENDING", "queryScope": "COLLECTION" },
    { "order": "DESCENDING", "queryScope": "COLLECTION" },
    { "arrayConfig": "CONTAINS", "queryScope": "COLLECTION" },
    { "order": "ASCENDING", "queryScope": "COLLECTION_GROUP" }
  ]
}
```

## Files to Create

| File | Purpose |
|---|---|
| `backend/internal/pessoasmerge/types.go` | `MergePessoasPayload`, `MergePreview`, `Referencias`, `Origem`, `HTTPError` |
| `backend/internal/pessoasmerge/merge.go` | funções puras (D12): dedup, união, escolha, contagem |
| `backend/internal/pessoasmerge/service.go` | `Preview` + `Merge` (transaction) + varredura de reconciliação (D13), permissões antes de I/O |
| `backend/internal/pessoasmerge/handler.go` | rotas + `InjectCallerRoles` próprio |
| `backend/internal/pessoasmerge/merge_test.go` | unit das funções puras |
| `backend/internal/pessoasmerge/service_test.go` | unit de permissão/validação, cliente `nil` |
| `backend/internal/pessoasmerge/handler_test.go` | unit de parse/encode |
| `backend/internal/pessoasmerge/merge_integration_test.go` | emulator: tx completa |
| `frontend/src/routes/(app)/admin/pessoas/+page.svelte` | ferramenta de mesclagem |
| `frontend/e2e/pessoas-merge.test.ts` | smoke de mutação (AD-023) |

## Files to Modify

| File | Change |
|---|---|
| `firestore.indexes.json` | índice collection group `reservas.pessoaId` (4 entradas — R1-B5) |
| `.github/workflows/deploy.yaml` | rules+indexes **antes** do `gcloud run deploy` (R2-B2) |
| `backend/internal/almoco/reserva_service.go` | rejeitar `pessoaId` tombstoned (D16) |
| `backend/internal/almoco/split_service.go` | idem, nos dois lados (D16) |
| `backend/internal/atendimento/service.go` | idem (D16) |
| `backend/internal/membros/service.go` | idem — além dos exports do D3 (D16) |
| `backend/internal/pessoas/types.go` | `MergedInto`, `MergedAt` em `Pessoa` |
| `backend/internal/pessoas/service.go` | exportar `FoldName`/`CanonPhone`/`PessoaData`; `snapToPessoa`/`PessoaData` cobrem os 2 campos; buscas filtram tombstoned |
| `backend/internal/pessoas/handler.go` | `Router(mergeRoutes http.Handler)` |
| `backend/internal/pessoas/handler_test.go` | **5 call sites** de `NewHandler(NewService(nil)).Router()` (linhas 18, 30, 41, 53, 64) quebram com a nova assinatura — passar `http.NotFoundHandler()` (R1-B2) |
| `backend/internal/atendimento/types.go` | `const Collection = "agendamentos"` |
| `backend/internal/atendimento/service.go` | `collection = Collection` |
| `backend/internal/almoco/types.go` | `EventosCollection`, `ReservasSubcollection` |
| `backend/internal/almoco/service.go` | `collection`/`reservasSub` passam a aliasar os exportados |
| `backend/internal/membros/service.go` | exportar `PapelSecretario`, `SnapToMembro`, `MembroData` |
| `backend/cmd/server/main.go` | instanciar `pessoasmerge` e passar as rotas ao `pessoas.Router` |
| `backend/internal/pessoas/service_test.go` | cobrir filtro de tombstoned |
| `frontend/src/lib/types.ts` | `mergedInto`/`mergedAt` em `Pessoa`; tipos de merge |
| `frontend/src/lib/api.ts` | `previewMergePessoas`, `mergePessoas` |
| `frontend/src/lib/components/pessoas/PessoaPicker.svelte` | prop `allowCreate?: boolean` (default `true`) |
| `frontend/src/routes/(app)/admin/+page.svelte` | link para a ferramenta |
| `frontend/e2e/users.ts` | papel semeado `gestao-secretario` |
| `frontend/src/app.html` | ligatures novas do Material Symbols, se a tela usar ícone inédito |
| `docs/business-rules/controle-de-acesso.md` | gate do merge (mais restrito que `BR-ACL-018`) |
| `docs/business-rules/membros.md` | `BR-MBR-001`/`008`: segundo caminho de escrita; `dataRegistro`/`renovacoes` mutáveis pela consolidação |
| `docs/business-rules/almoco-fraterno/reservas.md` | `pessoaId` re-apontável pela mesclagem |
| `docs/business-rules/atendimento-fraterno/agendamentos.md` | idem |

## Dependencies Between Steps

- Steps 2–7 (exports e campos) antes de 8–12 — o pacote novo não compila sem eles.
- Step 1 (índice + reordenação do `deploy.yaml`) antes de 19 (integration que roda a query
  de collection group) e — em `test`/`main` — **num release anterior** ao do backend
  (Risks §5).
- Step 4 (busca filtra tombstoned) depende de 3 (campos existirem).
- Step 7b (rejeitar tombstone nos 4 write paths) depende de 3; independente de 8–13.
- Step 12 (varredura) depois de 11 — reconcilia o que a transaction principal deixou.
- Steps 14–15 (roteamento/wiring) depois de 13 (handler existir).
- Steps 16–24 (testes backend) depois de 13.
- Steps 25–29 (frontend) depois de 15 — a UI consome o contrato real.
- Step 26 depois de 25 (`api.ts` consome os tipos); Step 28 depois de 26 e 27.
- Steps 30–32 (testes frontend/e2e) depois de 29.

## Parallelisation Opportunities

- **Steps 5, 6, 7 são independentes entre si** (pacotes diferentes: `atendimento`,
  `almoco`, `membros`) — seguros em paralelo.
- **Step 1 é independente de tudo no backend** — pode rodar a qualquer momento antes de 19.
- **Steps 27 e 29 tocam arquivos distintos** (`PessoaPicker.svelte` × `admin/+page.svelte`)
  — paralelizáveis.
- **Step 24 é independente de 16–23** (arquivo de outro pacote).
- **File locks declarados:**
  - Steps 2, 3, 4 **todos** tocam `pessoas/service.go` / `pessoas/types.go` → **serializar**.
  - Steps 8–13 constroem o mesmo pacote, e 9→10→11→12 têm dependência lógica → **serializar**.
  - Steps 19–23 compartilham `merge_integration_test.go` → **serializar**.
  - Step 7b toca `membros/service.go`, também tocado pelo Step 7 → **serializar (7 → 7b)**.
    Os outros três arquivos do 7b (`almoco/reserva_service.go`, `almoco/split_service.go`,
    `atendimento/service.go`) não colidem com nada.

## Risks & Open Questions

1. **Phantom read — endereçado por D13, mas não provado.** Transaction do Firestore trava
   os documentos **lidos**, não o predicado da query, então uma `Reserva` criada para a
   duplicata entre a query e o commit escapa do re-apontamento. A varredura de
   reconciliação (D13) foi adicionada justamente para isso. O que resta para o Crítico:
   confirmar que 3 rodadas bastam, que a resposta comunica honestamente um resíduo não
   convergido, e que a varredura não reintroduz o problema que resolve (ela própria lê
   fora de transaction).
2. ~~**`tx.Documents` com query de collection group.**~~ **Resolvido no Round 1.**
   `firestore@v1.22.0/transaction.go:291` — `func (t *Transaction) Documents(q Queryer)`,
   e `Queryer` (`:285`) é satisfeito por qualquer `Query`, inclusive o que
   `client.CollectionGroup("reservas").Where(...)` devolve. Nada específico de collection
   group no caminho. Detalhe que reforça o desenho: `tx.Documents` devolve
   `errReadAfterWrite` se já houver escrita na transaction — leituras primeiro não é
   estilo, é obrigação do client. **Resíduo real:** o emulator não impõe índice, então
   Step 19 fica verde mesmo se o Step 1 estiver errado (ver R1-N2).
3. ~~**Teto de 500: escritas ou operações?**~~ **Resolvido no Round 1.** A quota do
   Firestore ("Maximum number of writes that can be passed to a Commit operation or
   performed in a transaction") conta **escritas**; leituras não entram. A conta do D7
   está certa como está.
4. **`409` para excesso de volume** é escolha discutível — não é conflito de estado no
   sentido usual. `422` seria mais literal. Mantive `409` por consistência com o resto do
   repo, que não usa `422` em lugar nenhum.
5. **Ordem de deploy — janela CONFIRMADA e fechada no Round 2 (R2-B2).** Verificado:
   `.github/workflows/deploy.yaml:101` publica o Cloud Run e só `:111-114` roda
   `firebase deploy --only firestore:rules,firestore:indexes`. O backend fica no ar
   **antes** do índice. E a janela não é só a do commit da mesclagem: o `Preview` (`GET`)
   também roda a query de collection group, então a primeira abertura da tela de admin
   falharia com `FAILED_PRECONDITION`.

   **Reordenar não basta sozinho.** `firebase deploy --only firestore:indexes` retorna
   assim que o índice é *aceito*, não quando termina de **construir** — e um
   `fieldOverride` novo entra em `CREATING` por minutos. Publicar índice-e-backend no
   mesmo release deixa janela mesmo com a ordem certa.

   Mitigação em duas partes, ambas no Step 1:
   - **Reordenar** `deploy.yaml`: o passo de rules+indexes passa para **antes** do
     `gcloud run deploy`. Custo zero, e passa a valer para toda mudança futura de índice.
   - **Publicar o índice num release anterior** ao do backend: o Step 1 é o primeiro da
     lista e é independente de tudo (§Parallelisation), então vai sozinho para `test` e
     `main`, e o estado `READY` é confirmado no console do Firestore antes de o backend
     do merge subir. É o que fecha a janela de construção.
6. **`PessoaPicker` com `allowCreate=false`.** Reuso economiza um componente, mas o picker
   foi desenhado para *entrada de dados* (campos editáveis, criar-se-não-achar), não para
   *seleção pura*. Se a tela ficar torta, a alternativa é um `PessoaSearchSelect` dedicado.
7. **Empate duplo em renovação.** Mesmo `ano` **e** mesma `data` nos dois registros: a
   regra do `Analyst.md` não desempata. Fixado no D9: fica a do target,
   deterministicamente. As duas entradas são indistinguíveis exceto por
   `registradaPor` — nenhuma perda de informação de negócio.
8. **Divulgação de existência de filiação.** Decisão da dona (registrada no `Analyst.md`
   e no `Delta.md`): a comparação diz a um ator só-`gestao` que ambas são membros.
   Crítico deve confirmar que o vazamento para no *fato* e que nenhum campo restrito
   escapa pela resposta da comparação.
9. ~~**`e2e` `gestao-secretario`.**~~ **Superestimado — rebaixado no Round 1.**
   `playwright.config.ts` tem **um** projeto (`"e2e"`), sem `storageState` por projeto; a
   autenticação é escolhida por teste via `test.use({ role: ... })` (ver
   `membros.test.ts:75-187`). Acrescentar uma entrada a `USERS` e ao union `Role`
   (`e2e/users.ts`) é aditivo — `global-setup.ts` itera o array. Bônus: o user `gestao`
   existente já é `{ gestao: "admin", almoco: "admin" }` — **sem** `roles.membros`, ou
   seja, é exatamente o ator "só-`gestao`" do caminho de bloqueio, sem seed novo.
10. **Ordem dos `Update` de `updatedAt` nos docs re-apontados (D14).** Mexer em
   `updatedAt` de `Reserva`/`Agendamento` faz a mesclagem aparecer como edição recente
   nas telas dos módulos. É o comportamento honesto (o doc mudou), mas se alguma tela
   ordenar por `updatedAt`, uma mesclagem grande reordena a lista. Aceito: mesclagem é
   rara e o campo reflete a verdade.

## Architect Checklist

- [x] Approach fits existing project patterns
- [x] API contract defined before any code
- [x] Schema changes identified (2 campos aditivos + 1 índice; sem migração)
- [x] Auth and ownership checks included in plan
- [x] No step requires modifying multiple unrelated files
- [x] Parallelisation opportunities and file locks declared
- [x] Notification/event needs considered — nenhuma: sem `onSnapshot` sobre `pessoas`,
      a tela de admin é request/response pura
