# Architect: Importação modular por fonte

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.
> Estende `specs/archive/2026-09-05-importacao-dados-reais-2026/Architect.md` e `specs/archive/2026-09-27-importador-fonte-google-sheets/Architect.md`;
> tudo o que lá está vale, salvo onde este documento diga o contrário.
> Q-A (§D5) decidida pela dona em 2026-09-24: opção B, desempate por procedência.
> **Fase 3 (sdd-fortalecer) em 2026-09-24:** correções aplicadas no lugar, marcadas "harden R1-…"/
> "harden R2-…"; audit trail em `CriticReview.md`. As duas questões que o harden levantou foram
> decididas pela dona em 2026-09-24: Q-B = (1), aprovações entram na procedência (§D5); Q-C = janela
> da Barreira 3a passa de 60 para 120 min (§D7, trade-off consciente).

## Abordagem

A feature cabe **dentro do pacote que já existe** (`backend/internal/importacao`) e do binário
fino `cmd/importar`. Não cria pacote de domínio, rota HTTP nem tela. As mudanças fora do
importador são poucas e todas pequenas:

- um método novo em `pessoas.Service` (`PreencherContatoSeVazio`, §D11);
- uma coleção nova de controle, `importacaoControle`, usada só pelo backend (§D8, §D11);
- mudanças de texto em `carga/producao.go` (§D10) e a janela da conferência de 60 para 120 min (Q-C, §D7).

O desenho se organiza em volta de uma estrutura central, o **Plano** (§D6). O Plano é o resultado
**determinístico** de três entradas:

1. o snapshot da fonte escolhida;
2. o estado atual do catálogo de pessoas;
3. o estado atual do módulo daquela fonte.

O ensaio calcula o Plano e o grava como conferência, com um id de conteúdo. A execução real
**recalcula o Plano já segurando a trava** e exige que o id recalculado seja igual ao gravado. Só
depois aplica as decisões item a item que a dona escreveu na conferência. É esse mecanismo que
responde, de uma vez, a três dos quatro pontos que o Analyst deixou para esta fase:

- "recusar se a planilha ou o catálogo mudaram";
- "decisões amarradas à conferência que as gerou";
- "nada de reset intercalado com escrita" (junto com a trava).

O quarto ponto, o inventário de módulos, está em §D2.

Encaixe na arquitetura existente:

- **Barreiras 1-4 e a Barreira 6 continuam as mesmas funções**, reformuladas por fonte (§D10). A
  Barreira 5 troca de conteúdo ("banco vazio" → "só o módulo da fonte") e ganha um mecanismo
  estrutural: cada fonte é escrita por um executor que só recebe o service do próprio módulo
  (§D1).
- **AD-002** continua valendo: cada deleção do reset vai no mesmo lote que o seu registro de audit
  (§D3). O preenchimento de contato é uma transação com audit (§D11). As escritas de domínio
  continuam passando pelos services, como hoje.
- **AD-048** (id determinístico + `tx.Create` como árbitro) **deixa de ser o mecanismo de
  concorrência**. Recarregar a mesma fonte com a mesma planilha passou a ser legítimo, então o id
  determinístico colidiria com a carga anterior. O papel passa para uma trava única por destino
  (§D8), que também usa `tx.Create` como árbitro — mesmo idioma, outra chave.
- **AD-062** continua integralmente: o contato só é preenchido a partir de Almoço/Atendimento, e
  `Membro.Telefone` só entra como evidência de comparação (§D5, §D11).

---

### D1 · Uma fonte por execução, um executor por fonte

`--fonte almoco|atendimento|membros` é **obrigatória**. O modo "três juntas" some por completo
(Q10): `FontesLidas`, `Hashes()` com três chaves, `idDeterministicoImportacao` e
`colecoesQueDevemEstarVazias` saem do código.

`BuscarFontes` vira `BuscarFonte(ctx, cliente, caminhoFontes, fonte, cred) (FonteLida, error)`.
Só a fonte nomeada é lida, validada (guarda de abas / validação por conteúdo, sem mudança) e
baixada. As outras não recebem nenhuma requisição.

Sobre `fontes.json`:

- a chave da fonte escolhida é exigida;
- as outras duas chaves passam a ser **opcionais**, mas, se estiverem presentes, continuam sendo
  validadas (não podem ser vazias);
- chave desconhecida continua sendo recusada.

Assim a dona pode manter o arquivo com as três chaves, como hoje, sem que uma fonte ausente
bloqueie as outras.

Cada fonte vira um **executor**: um tipo com três responsabilidades.

1. **Parsear**: as funções `Parse*` de hoje, sem mudança de regra (única exceção de forma: `CoordAtendente` no AF, abaixo).
2. **Produzir as ocorrências de identidade**, cada uma com o índice que liga o registro à sua
   ocorrência.
3. **Escrever os registros do módulo**, recebendo um `map[int]string`
   (índice de ocorrência → `pessoaId` final).

```go
type executorDeFonte interface {
    Fonte() Fonte
    Parsear(FonteLida, *Relatorio) error
    Ocorrencias() []OcorrenciaIdentidade
    Escrever(ctx context.Context, pr pessoas.Principal, pessoaDe func(idxOcorrencia int) string, verificarPosse func() error, obs *observadorDeGuarda, rel *Relatorio) error
}
```

`verificarPosse` entra na assinatura (harden R1-W7) porque é o executor quem conta as escritas e
precisa chamá-la a cada 100 (§D8). O teste de unidade passa um fechamento que conta chamadas.

Os três executores são construídos por `novoExecutor(fonte, client, token, pol)`, que entrega a
cada um **só o service do seu módulo**:

- `executorAlmoco` recebe `*almoco.Service`;
- `executorAtendimento` recebe `*atendimento.Service`;
- `executorMembros` recebe `*membros.Service`.

Com isso, "carregar Almoço não escreve em Atendimento" deixa de ser disciplina e passa a ser
estrutura: o executor do Almoço não tem uma referência para o service de outro módulo. Este é o
núcleo da nova Barreira 5 (§D10).

O fechamento `pessoaIDPara()` sequencial de hoje (`executar.go:452`) é **substituído** por um
índice explícito de ocorrência. O motivo é que ele dependia de as escritas consumirem as
ocorrências exatamente na ordem em que foram montadas. Com os atendentes entrando na
correspondência (Q7a), a mesma linha do AF passa a produzir duas ocorrências (atendido e
atendente), e o contador sequencial desalinharia em silêncio. Cada registro parseado passa a
guardar o `idxOcorrencia` de cada papel, atribuído no momento em que a ocorrência é montada.

`OcorrenciaIdentidade` ganha o campo `Papel string` (`"atendido"`, `"atendente"`, `"reservante"`,
`"membro"`, `"passe"`). O campo serve só para diagnóstico e para a coordenada. A coordenada do
atendente leva `Coluna` preenchida, para que as duas ocorrências da mesma linha nunca tenham a
mesma coordenada.

**Atendentes (Q7a).** Cada linha do AF com `Atendente != ""` produz uma ocorrência
`{Origem: "atendimento", Papel: "atendente", NomeCru: a.Atendente, TelefoneCru: ""}`.

**Exceção ao "Parsear sem mudança" (harden R2-B4).** Hoje `AgendamentoAF.Coord` sai com
`Coluna: ""` (`atendimento.go:202`), e a letra da coluna "Atendente" só existe dentro de
`ParseAtendimentoAF` (mapa `col` de `ResolverColunas`). O executor não tem como montar a coordenada
do atendente sem ela. `ParseAtendimentoAF` ganha um campo `CoordAtendente Coordenada` em
`AgendamentoAF`: mesma linha, `Coluna: col[colAtendente]`. O `Atendente` é **herdado por
preenchimento** (`atendimento.go:67`, a célula costuma estar vazia nas linhas de baixo), então a
coordenada aponta para a linha do agendamento, não para a célula onde o nome foi escrito. É o que
mantém a coordenada única por ocorrência; o `.md` da conferência diz "(atendente, herdado)" ao
lado dessas coordenadas para a dona não procurar um nome numa célula vazia. Essa
ocorrência entra na escada como qualquer outra. O agendamento continua **não** referenciando o
atendente (`PlannedVolunteerPessoaID`/`ActualVolunteerPessoaID` continuam nil — o importador não
concede papel, R8). O efeito da mudança é só que o atendente vira uma pessoa do catálogo
**correspondida**, em vez de uma pessoa criada por nome cru a cada execução.

---

### D2 · Inventário dos módulos e prova de não-referência

**Inventário — o que cada reset apaga.** O inventário é uma tabela de descritores em
`importacao/modulo.go`, construída **só com as constantes exportadas pelos pacotes de domínio**.
Nenhum literal de nome de coleção aparece nela.

| Fonte | Coleção (caminho) | Constante | Origem do dado |
|---|---|---|---|
| `almoco` | `eventos/{id}` | `almoco.EventosCollection` | importador + app |
| `almoco` | `eventos/{id}/reservas/{id}` | `almoco.ReservasSubcollection` | importador + app |
| `almoco` | `eventos/{id}/produtos/{id}` | `almoco.ProdutosSubcollection` (**exportar** — hoje `produtosSub` é privada) | importador + app |
| `atendimento` | `agendamentos/{id}` | `atendimento.Collection` | importador + app |
| `atendimento` | `passes/{id}` | `atendimento.CollectionPasses` | importador (avulsos) + app |
| `atendimento` | `prescricoes/{id}` | `atendimento.CollectionPrescricoes` | só app |
| `atendimento` | `inscricoesServicoMensal/{id}` | `atendimento.CollectionInscricoes` | só app |
| `atendimento` | `servicosMensais/{tipo}_{periodo}` | `atendimento.CollectionServicos` | só app |
| `membros` | `membros/{id}` (renovações são array inline) | `membros.Collection` | importador + app |

**Nunca apagados por nenhum reset:** `pessoas`, `users`, `audit`, `importacoes`,
`importacaoControle`. Os papéis `roles.<módulo>` em `pessoas/{id}` são controle de acesso e não
dado do módulo, então também não são tocados.

**Por que Atendimento apaga também o que o importador nunca escreve.** `prescricoes`,
`inscricoesServicoMensal` e `servicosMensais` referenciam agendamentos (`appointmentId`) ou dependem
de inscrições (`vagasRestantes` é mantido por leitura-e-escrita a partir das inscrições, AD-048).
Existem três formas de lidar com isso:

- **Apagar `agendamentos` e manter o resto.** Deixaria prescrições, passes e inscrições apontando
  para agendamentos inexistentes.
- **Apagar as inscrições e manter os meses.** Deixaria `vagasRestantes` mentindo.
- **Apagar as cinco coleções.** É a única forma consistente e é a leitura literal do Analyst
  ("todo dado daquele módulo sai").

Ficamos com a terceira. Consequência que o runbook e o desafio precisam dizer: **recarregar
Atendimento também apaga as capacidades mensais configuradas** (Irradiação/AED). Elas voltam ao
padrão (`capacidadePadrao*`) no primeiro mês que alguém inscrever. A conferência lista a contagem
por coleção, inclusive essas.

**Prova de não-referência — nada fora do módulo aponta para o que o reset apaga.** Levantamento no
código (grep de `eventoId|reservaId|membroId|agendamentoId|appointmentId|prescricaoId|servicoMensalId`
em `internal/`, fora de `_test`):

| Referência | Quem guarda | Dentro do mesmo módulo? |
|---|---|---|
| `reservas.productItems[].produtoId` → `produtos` | almoco | sim |
| reserva dividida → reserva de origem (`split_service.go`) | almoco | sim |
| `prescricoes.appointmentId` → `agendamentos` | atendimento | sim |
| `passes.prescricaoId`, `passes.appointmentId` | atendimento | sim |
| `inscricoesServicoMensal.servicoMensalId`, `.appointmentId` | atendimento | sim |
| `*.pessoaId`, `*VolunteerPessoaId`, `createdBy` → `pessoas` | todos | referência **de saída** para `pessoas`, que nunca é apagada |
| `audit.targetId` → qualquer entidade | audit | **histórica** — ver abaixo |

- **`pessoasmerge`** lê e re-aponta `pessoaId` dentro das coleções dos módulos, mas **não guarda**
  id de entidade de módulo em nenhum documento próprio.
- **`users`** guarda só `pessoaId`.
- **`pessoas`** não guarda nenhum id de módulo (`pessoas/types.go`: nome, contato, chaves, uids,
  cadeia, papéis).
- **`membros`** não referencia nada de Almoço nem de Atendimento, e vice-versa.

**`audit.targetId` pendente é aceito, e é o comportamento que já existe.** `DeleteEvento`,
`DeleteReserva`, `DeleteMembro` e `ExcluirPasse` já deixam audit apontando para entidade apagada.
A tela de auditoria (`frontend/src/lib/types.ts:58`) mostra `targetId` como id cru, sem fazer join.
O audit continua append-only e nunca é apagado.

**A prova vira teste**, para não depender deste parágrafo:

- `TestModulos_InventarioCobreTodaColecaoDeDominio` enumera as constantes exportadas de coleção de
  `almoco`, `atendimento` e `membros` e afirma que cada uma aparece em **exatamente um** descritor.
  **Como enumerar (harden R1-W6):** Go não enumera constantes em tempo de execução, e uma lista
  escrita à mão no teste repetiria o inventário em vez de conferi-lo. O teste usa `go/parser` +
  `go/ast` sobre os arquivos não-`_test` dos três pacotes (localizados por `runtime.Caller` +
  caminho relativo) e coleta: (a) todo `const`, exportado **ou não**, cujo valor é um literal
  string e cujo identificador contém `collection` (sem diferenciar caixa) ou termina em `Sub`
  (ex.: `EventosCollection`, `CollectionPasses`, `ReservasSubcollection`, `Collection`, e o
  `produtosSub` privado de hoje). Aliases como `collection = EventosCollection` não têm valor
  literal e são ignorados; (b) todo literal string passado diretamente a
  `.Collection(`/`.CollectionGroup(`. Hoje (b) é vazio nos três pacotes fora de `_test`
  (verificado no harden); o teste mantém isso. Isso também é a mitigação de R3.
- O mesmo teste afirma que nenhum descritor contém `pessoas`, `users`, `audit`, `importacoes` ou
  `importacaoControle`.

Se alguém acrescentar uma coleção nova a um módulo **e exportar a constante**, o teste falha até o
inventário ser atualizado. O risco residual (coleção nova com literal não exportado) está em
§Riscos R3.

---

### D3 · Reset do módulo — motor genérico, audit por documento, em lotes

**Por que não usar os services de domínio.** Os services não cobrem o reset:

- `DeleteEvento` só apaga evento futuro (`almoco/service.go:486`);
- não existe exclusão de agendamento, prescrição, inscrição nem mês;
- `DeleteReserva` e `ExcluirPasse` têm efeitos colaterais de regra de negócio (devolver pool,
  recontar série) que não fazem sentido quando tudo vai ser apagado.

O Analyst permite "mecanismo cuja rastreabilidade a Fase 2 justifique". A justificativa segue
abaixo.

**Mecanismo.** `resetarModulo(ctx, fs, pr, execucaoID, desc, verificarPosse) (ContagemReset, error)`
em `importacao/reset.go`:

1. **Lista** todos os documentos do módulo:
   - Almoço: `reservas` e `produtos` por **collection group**
     (`CollectionGroup(almoco.ReservasSubcollection)` / `CollectionGroup(almoco.ProdutosSubcollection)`,
     filtrando os que têm `eventos` como coleção avó), depois `eventos`. Collection group, e não
     "para cada evento, as subcoleções" (harden R1-W5): pega também subdocumento órfão cujo pai
     já não existe (queda no meio de um reset anterior, apagamento manual no console), que a
     travessia por pai nunca veria e que continuaria aparecendo no collection group que
     `pessoasmerge` já usa (`pessoasmerge/service.go:176`). É também a mesma consulta que a
     contagem do módulo usa (§D4), então "o que foi contado" e "o que é apagado" coincidem;
   - Atendimento: as cinco coleções de topo;
   - Membros: `membros`.

   Filhos são apagados antes dos pais: todas as reservas/produtos, depois os eventos.
2. **Apaga em lotes**, cada lote uma **transação** (`RunTransaction`) com **no máximo 200 deleções
   + 200 audits** (400 escritas, abaixo do limite de 500 escritas por transação, com folga). Em
   cada lote, cada `tx.Delete(ref)` vai acompanhado de um
   `tx.Create(auditRef, audit.Data(pr.PessoaID, pr.Nome, <entityType>, <id>, "apagado pelo reset do módulo <fonte> (importação <execucaoID>)"))`.
   Deleção e audit vão no mesmo commit (AD-002), um audit por documento apagado.
3. **Posse verificada dentro do lote (harden R1-W4).** A primeira operação de cada transação é
   `tx.Get(importacaoControle/trava)` conferindo `execucaoId`. Se a trava mudou de dono, a
   transação aborta sem apagar nada daquele lote. Por ser leitura dentro da mesma transação, uma
   tomada de trava concorrente faz o lote falhar por contenção em vez de passar: para o reset, a
   janela de R4 cai de "um lote" para zero. Transação e não `WriteBatch` também porque `WriteBatch`
   está marcado `Deprecated` no SDK pinado (`cloud.google.com/go/firestore v1.22.0`). O
   parâmetro `verificarPosse func() error` do motor fica para os testes sem trava; em produção o
   motor recebe a referência da trava e faz a checagem transacional.
4. Devolve a contagem por coleção. Ela vai para `apagados` no registro de execução.

`entityType` do audit segue os literais que os módulos já usam: `"evento"`, `"reserva"`,
`"produto"`, `"agendamento"`, `"passe"`, `"prescricao"`, `"inscricaoServicoMensal"`,
`"servicoMensal"`, `"membro"`. A tabela de descritores carrega esse literal ao lado de cada coleção.

**Rastreabilidade do reset em massa — três camadas:**

1. **Audit por documento**, no mesmo lote da deleção: responde "quem apagou este evento?" pelo
   caminho de sempre (filtro por `targetId` na tela de auditoria).
2. **O registro de execução** (`importacoes/{id}`) guarda, com contagem, o estado antes (Barreira 6)
   e as quantidades apagadas: "quanto sumiu nesta carga".
3. **O backup** (`--backup`, obrigatório em produção, sem mudança) é o único caminho de volta
   *para o conteúdo* apagado. O runbook passa a dizer isso explicitamente, porque agora o backup
   protege dado registrado pelo app, e não só dado importado.

**Alternativa recusada: um audit por reset**, só com a contagem. Gasta menos escrita, mas um
evento apagado ficaria sem audit próprio e o filtro por `targetId` não o acharia. No volume
esperado (centenas a poucos milhares de documentos por módulo), um audit por documento custa
pouco e não cria um caso especial na tela de auditoria.

**Alternativa recusada: `firestore.BulkWriter` / recursive delete.** Não aceita audit no mesmo
commit e não dá um ponto natural para a verificação de posse entre lotes.

**Nota de volume:** uma transação lê a trava e escreve 400 documentos. Com a trava na mão, nenhum
outro escritor disputa esses documentos (só o app, que numa janela quieta não toca módulo em
reset), então contenção é rara. Se o lote falhar por contenção, o SDK repete a transação
(comportamento padrão de `RunTransaction`); a leitura da trava é refeita a cada tentativa.

**Atomicidade do reset como um todo: não existe, e isso é aceito.** O reset é uma sequência de
lotes. Se a execução for interrompida no meio, o módulo fica parcialmente apagado. O caminho de
volta é o mesmo do Analyst: recarregar a mesma fonte (§D8, "assumir a trava"). O reset seguinte
apaga o que sobrou e reescreve tudo. O registro de execução fica `em-andamento` até a retomada o
marcar `interrompida`.

---

### D4 · Catálogo existente — o que é lido, como vira índice, e a impressão digital

`CarregarCatalogo(ctx, leitor LeitorDeCatalogo) (Catalogo, error)`. `LeitorDeCatalogo` é uma
interface mínima: `Pessoas(ctx)` e `Membros(ctx)`, que devolvem structs planas. É o mesmo seam de
`SondaDeAlvo`, para testar sem emulador. O adaptador Firestore é fino (dois `GetAll`).

**Lido:**

- **todos** os documentos de `pessoas`, inclusive tombstones: id, `name`, `nameFold`, `contact`,
  `phoneKey`, `mergedInto`, `createdBy`, `createdAt` (este último só para a adoção do ator
  legado, §D11). `mergedInto` ausente no documento vale `""` (vivo): o campo não tem backfill
  (`pessoas/types.go`);
- **todos** os de `membros`: id, `pessoaId`, `telefone`.

Dois `GetAll` sobre coleções de centenas a poucos milhares de documentos, feitos uma vez por
execução. O volume não justifica consulta indexada por nome/telefone.

**Índice.** Para cada pessoa **canônica** (viva), `Catalogo` guarda:

- `Fones(c)`: conjunto de `phoneKey` que contém
  - o `phoneKey` dela;
  - o `phoneKey` de cada tombstone cuja cadeia resolve para ela;
  - `pessoas.CanonPhone(membro.telefone)` de cada membro cujo `pessoaId` resolve para ela. É a
    **evidência** de Q9: entra só neste conjunto, nunca em estrutura exibível nem gravável.
- `Nomes(c)`: conjunto de `nameFold` com o dela e o de cada tombstone da cadeia. O nome de um
  registro absorvido continua sendo evidência de que é a mesma pessoa, e isso cobre o edge case
  "pessoa existente é tombstone → liga à canônica".
- `ContatoVazio(c)`: `contact == ""` (para Q7c).
- `NomeExibicao(c)`: `name`, usado **só** para a conferência (Q4i).

A cadeia é resolvida **em memória** sobre o mapa lido, com o mesmo teto `pessoas.MaxMergeHops`.
Um elo quebrado ou uma cadeia corrompida viram erro fatal da execução, com mensagem pt-BR nomeando
o id. Esse é dado corrompido, que a dona precisa ver antes de qualquer escrita.

O **ator sintético** (§D11) fica fora do índice. Como o índice é montado no passo 6 e o ator só é
resolvido no passo 9 (§D9), o passo 6 lê `importacaoControle/ator` (um `Get`) e exclui esse id.
Exclui também toda pessoa com `name == nomeAtorSintetico` e `createdBy == ""` (os atores legados
das execuções "três juntas", que a adoção do §D11 pode escolher). A exclusão vale igual no ensaio
e na execução real, então não desalinha o Plano (harden R1-N3).

**Impressão digital do catálogo** (`Catalogo.Digital()`): sha256 sobre as linhas ordenadas

```
p|<id>|<mergedInto>|<nameFold>|<phoneKey>|<contatoVazio 0/1>
m|<membroId>|<pessoaId>|<phoneKey do telefone ou "">
```

Entram só campos que mudam o resultado da correspondência ou do preenchimento de contato. Mudar
`updatedAt`, apelidos ou papéis **não** invalida a conferência. Criar uma pessoa, mesclar, mudar
nome ou contato, ou criar um membro **invalida**. Essa é a leitura operacional de "o catálogo mudou
desde o ensaio" (§Riscos R5).

**Estado do módulo** (`ContagemModulo`): contagem por coleção do descritor, via agregação
`Count()` do Firestore (`NewAggregationQuery().WithCount`). Não lê documentos. Para `reservas` e
`produtos` a contagem é sobre o **collection group** (a mesma consulta do reset, §D3). Entra no
Plano, porque o que será apagado precisa ser o que a dona conferiu.

---

### D5 · Correspondência contra o catálogo — a escada, em duas etapas

**Etapa A — dentro da execução, sem mudança.** `ResolverIdentidade(ocorrencias)` roda como hoje
sobre as ocorrências da fonte escolhida (agora incluindo atendentes) e devolve os grupos
(`PessoaResolvida`) e os candidatos internos (regra 3 + heurísticas). Um único acréscimo ao
retorno: cada grupo passa a expor `FoneEvidencia`, a `phoneKey` de **qualquer** ocorrência do grupo,
**inclusive** as de origem `membros`. Por construção da escada, um grupo tem no máximo uma
`phoneKey` distinta. `PhoneKey`/`Telefone` continuam excluindo `membros` (AD-062): `FoneEvidencia`
serve para comparar, os outros dois campos alimentam o contato.

**Etapa B — cada grupo contra o catálogo** (`corresponder(grupos, candInternos, catalogo)`), na
ordem dos grupos. As regras 1-3 da escada são aplicadas entre um grupo `g` e uma pessoa canônica
`c`, tratando todas as evidências de `c` como a mesma pessoa.

`FoldName(g)` é **`PessoaResolvida.FoldName`**, o fold do nome escolhido por precedência
(`montarPessoa`), um valor só. É assimétrico com `Nomes(c)`, que é um conjunto (pessoa +
tombstones). A assimetria é deliberada: é o mais próximo da Etapa A, que também agrupa um
componente por **um** fold só (o da primeira ocorrência, `identidade.go:131`), e evita que um
grupo formado por telefone com dois nomes diferentes ligue por nome a duas existentes distintas
(harden R1-N1).

1. **Regra 1 (telefone).** `C1 = {c : FoneEvidencia(g) ≠ "" e FoneEvidencia(g) ∈ Fones(c)}`.
   - `|C1| = 1` → **liga** `g → c`.
   - `|C1| ≥ 2` → **ambíguo** (motivo `"telefone de mais de uma pessoa existente"`).
2. **Regra 2/3 (nome)**, só se `C1 = ∅`. `C2 = {c : FoldName(g) ∈ Nomes(c)}`.
   - `g` é **elegível** para `c` se `FoneEvidencia(g) = ""` ou `Fones(c) = ∅`. Com `C1 = ∅`, os
     dois terem telefone implica telefones diferentes, que é a regra 3.
   - Se `g` já participa de um candidato interno de regra 3 (outro grupo desta execução com o
     mesmo nome e outro telefone), `g` **não liga por nome**. Numa carga única esses grupos também
     não se fundiriam, e ligar os dois à mesma existente sem telefone fundiria por tabela os
     telefones distintos que a regra 3 separou. Com `C2 ≠ ∅` → ambíguo.
   - `|C2| = 1` e elegível → **liga** `g → c` (regra 2).
   - `|C2| = 1` e não elegível → ambíguo (`"mesmo nome, telefones distintos"`, regra 3).
   - `|C2| ≥ 2` → ambíguo (`"mesmo nome de mais de uma pessoa existente"`), salvo o desempate de
     procedência abaixo.
3. **Heurísticas**, só se `C1 = C2 = ∅`. São os mesmos dois padrões de `candidatosPorHeuristica`
   (prefixo; primeiro+último token), avaliados entre `FoldName(g)` e cada `Nomes(c)`. Cada acerto
   gera um candidato. `g` vira pessoa nova.
4. Nada disso → pessoa nova, sem candidato.

**Ambíguo** significa: `g` vira pessoa nova (Q3) e gera **um item por pessoa existente
envolvida** (§D6). Nenhum teto.

**Desempate de procedência na recarga — decisão da dona (Q-A = B, 2026-09-24).** Sem ele, os ramos "mais de uma existente" (`|C1| ≥ 2` ou
`|C2| ≥ 2`) **não são idempotentes**. A carga 1 cria a pessoa nº 3 porque empatou com duas. A
recarga empata com três e cria a nº 4, e assim a cada recarga sem decisão, contrariando "a
correspondência deve reencontrá-las em vez de duplicar". Os outros ramos ambíguos já são
idempotentes pela própria escada: a pessoa criada na carga 1 carrega o telefone ou o nome exato e
é reencontrada pela regra 1 ou 2.

**Regra (opção B, confirmada pela dona; precisada no harden).** Seja `C` o conjunto ambíguo do
ramo em que `g` caiu: `C1` quando `|C1| ≥ 2`; senão `C2`. O desempate vale para **todo** ramo
ambíguo das regras 1-2: `|C1| ≥ 2`, `|C2| ≥ 2` **e** "g em regra 3 interna com `C2 ≠ ∅`". Não vale
para o ramo `|C2| = 1` não-elegível nem para as heurísticas, que já são idempotentes pela escada.

`ProcedenciaUltimaCarga(fonte)` é a lista das pessoas finais de **todos** os grupos da última
carga da fonte, qualquer que tenha sido o caminho: **criadas** por ela, **ligadas pelo desempate**,
**ligadas por aprovação** da dona na conferência (Q-B = (1), decisão da dona em 2026-09-24) ou
**ligadas automaticamente pela escada**. Ligações pelo desempate são obrigatórias (harden R1-B1b):
se a lista guardasse só as criadas, a carga 2 (que liga pelo desempate e não cria ninguém) gravaria
listas vazias, e a carga 3 voltaria a empatar e duplicar. Aprovações e ligações pela escada entram
por Q-B: a recarga **repete a resposta da carga anterior** dentro do conjunto ambíguo, em vez de
perguntar de novo o que a dona já decidiu. Continuam valendo os limites da regra: o desempate só
age dentro de um conjunto que a escada já declarou ambíguo, e itens novos continuam pendentes. A
lista é gravada **separada por estado de telefone do grupo**: `{comTelefone: []pessoaId, semTelefone: []pessoaId}`. O desempate usa só a lista
do mesmo estado de `g` (`semTelefone` se `FoneEvidencia(g) = ""`, senão `comTelefone`), com cada
id **resolvido pela cadeia de mesclagem até a canônica** antes de comparar com `C` (a pessoa
criada pode ter sido mesclada desde então). Se, dentro de `C`, **exatamente uma** pessoa está
nessa lista, `g` **liga** a ela. Os demais pares continuam gerando itens pendentes, como na
carga 1. A procedência só desempata dentro do que a escada já declarou ambíguo: não liga nada que
a escada não ligaria a *alguma* existente, então não cria critério novo de correspondência.

**Por que a separação por telefone (harden R1-B1).** Sem ela o desempate não cumpre o próprio
teste de idempotência. Caso: a planilha tem "Maria" com telefone A, "Maria" com telefone B e
"Maria" sem telefone (regra 3 interna), e o catálogo já tem uma "Maria" `c`. A carga 1 cria
`n1` (A), `n2` (B) e `n3` (sem telefone). Na recarga, `n1` e `n2` são reencontradas pela regra 1,
mas o grupo sem telefone cai em `C2 = {c, n1, n2, n3}`, com **três** criadas pela última carga, e o
desempate "exatamente uma" não decide: nasce `n4`, `n5`… a cada recarga. Numa carga, a Etapa A
produz no máximo **um** grupo sem telefone por fold, então na lista `semTelefone` há no máximo uma
pessoa por nome e o desempate volta a ser decidível. O booleano "o grupo tinha telefone" não é
conteúdo (§D8 da spec-mãe): é do mesmo tipo das contagens que o registro já guarda.

A lista vem do registro de execução apontado por `importacaoControle/ultimaCarga_<fonte>`
(§Modelo de dados), com um `Get`. **O ponteiro avança no fim da fase de pessoas**, e não no fim
da execução (§D9 passo 11b, harden R1-W1 sobre R12). Ponteiro ausente, registro apontado
ausente (destino de teste resetado à mão) ou id que já não existe no catálogo → lista vazia /
id ignorado, com aviso no relatório, nunca erro. O `execucaoId` apontado e a lista entram no
Plano e no `conferenciaId` como componente próprio (§D6).

Alternativas recusadas pela dona: (A) aceitar a duplicação progressiva, contornável só aprovando o
item a cada recarga; (C) recusar a recarga até decidir o item, o que contradiz Q3.

**Q-B — aprovação sobrevive à recarga (decisão da dona, 2026-09-24, opção 1).** Se na carga 1 a
dona **aprovou** `g ↔ c1`, `c1` está na procedência daquela carga. Na recarga, `g` empata entre
`c1` e `c2`, exatamente uma delas (`c1`) está na procedência com o mesmo estado de telefone, e `g`
liga a `c1` sem pergunta nova. O par `(g, c2)` continua como item pendente, como na carga 1. Se a
dona quiser **mudar** a escolha, ela recusa ou aprova outro par na conferência da recarga: uma
aprovação explícita que conflite com a ligação do desempate cai na regra "duas existentes num
componente" do §D6 e recusa com mensagem, o que obriga a decisão a ser consciente.

**Residual aceito.** Como agora entram também ligações por aprovação a pessoas de outro nome, a
lista `semTelefone` pode ter mais de uma pessoa dentro do mesmo `C2` (ex.: a linha "Maria S", sem
telefone, aprovada para a "Maria Silva" `c`, e a linha "Maria Silva", sem telefone, que criou `n`).
Nesse caso "exatamente uma" não decide, o item fica pendente e, sem decisão, nasce uma pessoa nova,
visível na conferência. O caso comum (um nome, uma linha) continua decidido.

**Paridade — o que não muda.** `nameFold`/`phoneKey` vêm só de `pessoas.FoldName`/`CanonPhone`,
sem terceira cópia. Telefone de família compartilhado liga ocorrências diferentes à mesma pessoa,
como hoje (consequência aceita, Analyst §Regras). Apelidos não entram.

---

### D6 · O Plano, os itens de conferência e a aplicação das decisões

**Plano** (`importacao/plano.go`) é o valor puro que o ensaio grava e a execução recalcula:

```go
type Plano struct {
    Destino, Fonte       string
    HashFonte            string            // sha256 do snapshot (AD-058)
    DigitalCatalogo      string            // §D4
    ContagemModulo       map[string]int    // o que será apagado (§D4)
    Politica             map[string]string // guardas de data
    UltimaCarga          ProcedenciaCarga  // §D5: execucaoId apontado + listas comTelefone/semTelefone (ids ordenados)
    Grupos               []PessoaResolvida // Etapa A
    LigacaoAuto          []string          // por grupo: pessoaId existente ou "" (Etapa B)
    Itens                []ItemConferencia // candidatos, pareados
    PreenchimentosPrevistos int            // contatos vazios que seriam preenchidos com as decisões padrão
    ColisoesPrevistas    []Ocorrencia      // §D13, com as decisões padrão
}
```

**Itens são sempre pares** (`ItemConferencia{Codigo, ID, Motivo, LadoA, LadoB}`). Cada lado é um
grupo desta carga (`Lado{Grupo: i}`) ou uma pessoa existente (`Lado{PessoaID: id}`):

- um candidato interno de regra 3 com N grupos vira os N·(N−1)/2 pares;
- um ambíguo de `g` contra K existentes vira K pares `(g, c_k)`.

O par é a unidade que a dona consegue aprovar sem ambiguidade de destino ("esta linha é aquela
pessoa"). Aprovar um grupo contra K pessoas de uma vez exigiria dizer *qual* delas, e isso já é um
par.

- `ID` = sha256 truncado (16 hex) de `Motivo|chave(LadoA)|chave(LadoB)`, onde
  `chave(Grupo) = coordenadas ordenadas das ocorrências` e `chave(Pessoa) = "p:"+id`. Estável
  enquanto a planilha e o catálogo forem os mesmos.
- `Codigo` = `C-001…` na ordem canônica (ordenado por `ID`). É o nome humano do item.

**`ConferenciaID`** = sha256 da serialização canônica (JSON com chaves ordenadas) de
`{Destino, Fonte, HashFonte, DigitalCatalogo, ContagemModulo, Politica, UltimaCarga, versaoPlano, [ID de cada item], LigacaoAuto, len(Grupos)}`.
`UltimaCarga` entra explicitamente (harden R1-W3), e não só por tabela via `LigacaoAuto`, para
que o diagnóstico da Barreira 3b (§D7) possa nomear "a última carga desta fonte mudou" em vez de
cair no genérico "o importador mudou".
`versaoPlano` é uma constante do pacote, incrementada quando a escada ou o formato mudam. Ela
repõe a mesma proteção que o hash do snapshot tinha contra "importador recompilado desde a
conferência" (`carga/producao.go:185`).

**`AplicarDecisoes(plano, decisoes map[ID]Decisao) (Resolucao, error)`**, pura e testada sem
emulador:

1. Union-find sobre os grupos. Para cada par **aprovado** grupo–grupo, junta os dois. Para cada par
   aprovado grupo–existente, anota a existente no componente.
2. Por componente: `existentes = ⋃ LigacaoAuto(g) ∪ existentes aprovadas`.
   - `|existentes| ≥ 2` → **erro**:
     `"as aprovações C-004 e C-009 ligariam duas pessoas que já existem (…) — isso é mesclagem, faça em /pessoas/merge e rode o ensaio de novo"`.
     Mesclar existentes é não-objetivo (Analyst §Excluídos). Quando uma das duas existentes vem de
     ligação automática (escada ou desempate de procedência) e não de aprovação, a mensagem diz
     isso e nomeia só o código aprovado: `"a aprovação C-004 ligaria a linha a uma segunda pessoa
     existente — ela já foi ligada automaticamente a outra (…)"` (harden R1-N5).
   - `|existentes| = 1` → o componente **liga** a ela.
   - `|existentes| = 0` → **uma** pessoa nova, com nome/contato de `montarPessoa` sobre todas as
     ocorrências do componente (mesma precedência de hoje).
3. Candidatos a registrar: pares **pendentes** cujos lados terminaram em pessoas finais
   *diferentes*. Pares **recusados** não são registrados (a dona já decidiu que são pessoas
   diferentes). Pares cujos lados terminaram na mesma pessoa (por transitividade) somem.
4. Preenchimentos de contato (Q7c), **um por pessoa existente final**, nunca um por componente
   (harden R1-W2): dois componentes distintos podem terminar na mesma existente (um ligado por
   nome, outro por telefone, ou dois aprovados), cada um com um telefone diferente. Para cada
   existente final com `ContatoVazio` e fonte ∈ {almoco, atendimento}, o valor é o `Telefone` de
   `montarPessoa` sobre a **união** das ocorrências de todos os componentes ligados a ela — mesma
   precedência de hoje, determinístico. Vazio → não preenche. Sem isso, a ordem das chamadas a
   `PreencherContatoSeVazio` decidiria qual telefone vence (a segunda chamada devolve
   `JaTinhaContato`), e o `conferenciaId` não descreveria o resultado.

`Resolucao` dá, por grupo, "nova #k" ou "existente id". O `map[idxOcorrencia]pessoaId` final só se
completa depois das criações (§D9).

**Decisão sem conferência.** Nos destinos de teste, `--conferido` continua opcional. Sem ele, todas
as decisões são `pendente` (Q3), que é o padrão da carga de hoje. Em produção, `--conferido` já é
obrigatório.

---

### D7 · Conferência — arquivo, nomes, decisões e a Barreira 3 em duas metades

**Todo `--simular`, em qualquer destino**, emite
`<dados>/relatorios/conferencia-<fonte>-<ts>.json` e `.md`. Hoje isso só acontece em produção.
Emitir sempre deixa a dona ensaiar o fluxo de decisões no emulador e em `test-evinha`.

**Formato JSON** (`ConferenciaGravada`, reescrita):

```json
{
  "versao": 2,
  "conferenciaId": "…",
  "destino": "producao", "fonte": "almoco", "geradoEm": "…",
  "hashFonte": "…", "digitalCatalogo": "…",
  "contagemModulo": {"eventos": 5, "reservas": 431, "produtos": 17},
  "politica": {"BR-…": "aplicar"},
  "previsto": {"pessoasNovas": 41, "ligadasAExistentes": 212, "contatosPreenchidos": 30, "colisoes": 2},
  "desafio": "recarregar almoco em evinha-6fc89 · apagar 453 documentos · 41 pessoas novas",
  "itens": [
    {"codigo": "C-001", "id": "9f2c…", "motivo": "mesmo nome, telefones distintos",
     "ladoA": {"tipo": "planilha", "nome": "Maria Silva", "coordenadas": ["almoco/Março linha 14"]},
     "ladoB": {"tipo": "existente", "nome": "Maria Silva", "pessoaId": "abc123"},
     "decisao": "pendente"}
  ]
}
```

**Nomes dos dois lados (Q4i), só aqui.** A exceção a "coordenada, nunca conteúdo" vale para os
**dois arquivos de conferência**: numa ferramenta de linha de comando, eles *são* a tela de
conferência. Aparecem **nomes, e nada além de nomes**. Nenhum telefone ou contato aparece, nem
Almoço/Atendimento, e nunca `Membro.Telefone` (Q9). O teste de redação (§Plano de testes) planta
sentinelas nos telefones e nos contatos e exige zero ocorrências **também** na conferência. Os
nomes sentinela têm de aparecer na conferência e **não** podem aparecer no relatório nem no
registro de execução. O relatório final, o registro de execução e as mensagens de erro continuam
sem nome.

**O `desafio` do JSON é prévia, não contrato (harden R1-B2).** O número de pessoas novas depende das
decisões: cada aprovação grupo–existente ou grupo–grupo tira uma pessoa nova. O ensaio só conhece
as decisões padrão, então o `desafio` gravado descreve o cenário "tudo pendente" e o `.md` o rotula
assim ("com as decisões padrão; o texto final é mostrado na execução"). Hoje `cmd/importar` pega o
desafio esperado **do JSON** (`MontarOpcoesProducao` devolve `conf.Desafio`, `main.go:319-339`); isso
muda: a execução real recalcula o desafio no passo 8 (§D9) a partir da `Resolucao` (depois de
`AplicarDecisoes`), imprime-o e confere o digitado contra **esse** texto. `OpcoesExecucao.ConfirmarDesafio`
passa a ser `func(desafio string) error`, e `MontarOpcoesProducao` deixa de devolver o desafio. Sem
isso, a dona digitaria uma contagem de pessoas novas que não é a que vai acontecer, e o desafio
deixaria de ser "derivado da carga".

**Superfície de edição.** A dona edita **só** o campo `decisao` de cada item no JSON:
`"pendente" | "aprovar" | "recusar"`. O nome do lado planilha e o do lado existente estão ao lado
do campo, então ela não precisa cruzar dois arquivos. O `.md` é a mesma lista, legível, com o
resumo e o desafio.

Alternativa recusada: um arquivo separado de decisões. Criaria um segundo artefato a amarrar
(`conferenciaId` dentro dele) e obrigaria a dona a cruzar códigos entre dois arquivos. A amarração
dentro do próprio arquivo sai de graça: o `conferenciaId` é **recalculado** e os `id`s dos itens
são conferidos contra o Plano recalculado, então qualquer edição fora de `decisao` é detectada.

**Validação das decisões** (`ValidarDecisoes(conf, planoAgora)`), toda com mensagem pt-BR nomeando
o `codigo`:

- valor fora do conjunto → recusa;
- item do Plano ausente no arquivo → recusa. `pendente` explícito é o padrão, e apagar a linha
  não é;
- item no arquivo que não existe no Plano → recusa;
- par `codigo`↔`id` trocado → recusa.

Depois disso, `AplicarDecisoes` pode recusar pela regra das duas existentes (§D6).

**Barreira 3 — duas metades**, porque parte dela só pode ser conferida com o destino aberto e a
trava na mão:

- **3a · antes de abrir o destino** (sem mudança de lugar):
  - `MontarOpcoesProducao` passa a conferir `conf.Fonte == --fonte` e `conf.Versao == 2`;
  - `carga.AbrirProducao` confere, como hoje, destino, janela de tempo, `hashFonte` (mapa de uma
    chave, com o nome da fonte) e política. **A janela passa de 60 para 120 min** (Q-C, decisão da
    dona em 2026-09-24): a constante `janelaConferencia` em `carga/producao.go:41`.

    **Trade-off consciente da dona.** A janela curta da Barreira 3a (AD-052) limita quanto tempo uma
    conferência aprovada continua valendo. Dobrá-la **enfraquece** essa barreira: uma conferência
    velha de até 2h ainda passa na 3a. A dona aceitou isso porque a revisão item a item de uma
    conferência grande pode levar mais de uma hora, e perder a revisão por tempo obrigaria a refazê-la
    do zero. O que compensa em parte: a Barreira 3b continua recalculando o Plano sob a trava e
    recusa se planilha, catálogo, módulo ou última carga mudaram, **qualquer** que seja a idade da
    conferência. O que a janela ainda protege sozinha (importador recompilado, política trocada,
    "esqueci que tinha essa conferência") fica protegido por 2h em vez de 1h.

    **Fora do escopo desta versão:** a flag `--decisoes-de <conferencia-antiga.json>` (copiar
    decisões por `id` de item para um ensaio novo) foi a recomendação do harden e **não** foi
    escolhida. Fica anotada como possível melhoria futura, se uma revisão passar de 2h na prática ou
    se um primeiro login no meio (R5) invalidar conferências com frequência.
  - Nos destinos de teste com `--conferido`, as mesmas checagens rodam em
    `importacao.ValidarConferenciaLocal`, sem a janela de tempo (não há risco a proteger ali, e
    ensaiar decisões no emulador sem pressa é o ponto).
- **3b · sob a trava** (nova, em `Executar`): recalcula o Plano (catálogo + módulo lidos **depois**
  de adquirir a trava) e compara `conferenciaId`. Se forem diferentes, a recusa diz **qual
  componente** divergiu, comparando campo a campo com o JSON:
  - `hashFonte` → "a planilha mudou";
  - `digitalCatalogo` → "o catálogo de pessoas mudou desde o ensaio (pessoa criada, mesclada ou
    editada)";
  - `contagemModulo` → "o módulo tem N documentos agora, o ensaio viu M";
  - `ultimaCarga` → "a última carga desta fonte mudou desde o ensaio";
  - senão → "o importador mudou desde o ensaio".

  Para isso o JSON v2 grava também `ultimaCarga` (o `execucaoId` apontado; as listas de ids vão
  só no hash, não no arquivo).

  Nos quatro casos: "rode o ensaio de novo". Só depois disso roda `ValidarDecisoes`.

---

### D8 · Concorrência — uma trava por destino, assumida só por nome

**A trava** é o documento `importacaoControle/trava`, criado por `tx.Create` dentro de uma
transação (o árbitro é o `AlreadyExists`, mesmo idioma de AD-048). Campos: `execucaoId`, `fonte`,
`destino`, `iniciadaEm`, `escritaIniciada` (bool, nasce `false`). `escritaIniciada` vira `true`
numa transação que confere o dono, no passo 8 (§D9), logo depois do desafio e antes da primeira
escrita de dado (harden R1-B3).

- **Uma trava única para todas as fontes.** Duas execuções de fontes diferentes também escrevem em
  `pessoas`, e rodando juntas as duas criariam a mesma "Maria" nova. Uma trava por fonte não
  impediria isso.
- **É adquirida antes de qualquer leitura que decide** (catálogo, módulo, última carga) **e antes de
  qualquer escrita.** Toda a Barreira 3b, a Barreira 4 e a escrita acontecem com a trava na mão.
  Isso fecha "duas execuções não produzem duplicata" e "reset não intercala com escrita" entre
  importadores.
- **Liberação.** Se a execução termina bem, a trava é apagada numa transação que confere
  `execucaoId`, junto com a marcação `concluida`. Se a execução falha **antes da primeira escrita
  de dado** (conferência divergente, desafio errado, decisão inválida), a trava também é liberada:
  nada foi tocado. Se falha **depois** (ou o processo morre), a trava **fica**. Isso é
  intencional: o módulo está parcial, e a trava presente obriga o próximo passo a ser a recarga da
  mesma fonte.
- **Assumir a trava** — `--assumir-trava <execucaoId>`. Se já existe trava, a execução recusa
  nomeando `execucaoId`, `fonte` e `iniciadaEm` da dona anterior e explicando o que fazer. Para
  assumir, a operadora **digita o id** da execução interrompida. A transação de tomada:
  1. confere que o id bate com o da trava;
  2. se `escritaIniciada == true`, confere que a **fonte é a mesma** da execução interrompida
     (assumir para outra fonte deixaria o módulo parcial esquecido). Se `false`, **qualquer fonte**
     pode assumir: nada foi escrito, não há módulo parcial a proteger;
  3. marca `importacoes/{anterior}.status = "interrompida"` (escrita iniciada) ou
     `"falhou-antes-de-escrever"` (não iniciada);
  4. regrava a trava com o novo dono (`escritaIniciada: false`).

  **Por que o campo (harden R1-B3).** `cmd/importar` não trata sinal (`main.go` usa
  `context.Background()`, sem `signal.NotifyContext`). Um Ctrl+C no prompt do desafio, que é o
  jeito natural de desistir, mata o processo com a trava presa e **nada escrito**. Com a regra
  "só a mesma fonte", o único caminho seguinte seria recarregar aquela fonte, ou seja, resetar um
  módulo que a dona acabou de decidir **não** resetar. O campo deixa a regra de mesma fonte só
  onde ela protege algo.

  **Alternativa recusada: trava com prazo de validade (lease + heartbeat).** Um notebook que dorme
  durante uma carga e acorda depois do prazo voltaria escrevendo por cima da execução que assumiu.
  A tomada por nome é um ato humano deliberado, como as outras barreiras. Não é um `--forçar`:
  não pula nenhuma barreira, só declara qual execução morreu, e todas as barreiras rodam de novo.
- **Posse verificada durante a escrita.** `verificarPosse()` é uma leitura da trava que confere o
  `execucaoId`. No reset ela é **transacional**, dentro de cada lote (§D3). Fora do reset, roda
  antes da fase de pessoas, a cada 100 `CreatePessoa`/`PreencherContatoSeVazio` e a cada 100
  escritas de módulo. Se a dona assumir a trava por engano enquanto a execução antiga ainda vive, a
  antiga para no próximo lote do reset (sem apagar nada dele) ou em no máximo 100 escritas. Esse é
  o risco residual nomeado em §Riscos R4.
- **Ensaio não pega a trava** (ele só lê). Se houver trava ativa, o ensaio **avisa** na saída e na
  conferência ("há execução em andamento — esta conferência pode ficar obsoleta"), nomeando
  `execucaoId`, `fonte` e se a escrita já tinha começado, para a dona saber se a próxima execução
  terá de ser da mesma fonte. A Barreira 3b da
  execução real pega o caso de qualquer jeito.

**Fora do alcance da trava — risco aceito e nomeado.** Escritas do **app** durante a carga não
passam pela trava:

- primeiro login cria pessoa;
- voluntário cria reserva durante a recarga do Almoço;
- mesclagem.

O que existe contra isso:

- a Barreira 3b pega o que mudou **até** a trava;
- a verificação pós-escrita (§D9, passo 11) compara a contagem final do módulo com a esperada e
  marca a execução `concluida-com-divergencia`, com aviso, se algo entrou no meio;
- o runbook pede uma janela quieta para recarregar módulo já lançado.

Uma mesclagem concorrente que transforme em tombstone uma pessoa ligada faz a escrita do registro
falhar ("esta pessoa foi mesclada"), o que é fatal para a execução. O caminho de volta é a
recarga.

---

### D9 · Ordem de execução

`cmd/importar` (passos 0-2) e `Executar` (passos 3-12):

0. Pré-checagens locais (sem mudança) + `--fonte` válida.
1. `BuscarFonte`: só a fonte nomeada. **Daqui em diante nenhuma leitura de planilha acontece.**
2. Abrir o destino. Em produção real, `AbrirProducao`: Barreiras 1, 2 e 3a.
3. Assert de coerência token × client (sem mudança).
4. **Adquirir a trava** (ou assumi-la, §D8). Não vale para o ensaio. Cria
   `importacoes/{autoId}` com `status: em-andamento` na **mesma transação** da trava.
5. Barreira 5/6: sonda do alvo por fonte + estado antes (§D10).
6. Ler o catálogo, `importacaoControle/ator`, a contagem do módulo e a última carga da fonte;
   parsear; Etapas A e B → **Plano**.
   - **Ensaio:** emite a conferência + relatório e retorna aqui.
7. Barreira 3b: `conferenciaId` recalculado == gravado; `ValidarDecisoes`; `AplicarDecisoes`.
8. Barreira 4 (produção): desafio **recalculado da `Resolucao`** (§D7), impresso e digitado. É o
   último ato antes da escrita. Em seguida, numa transação que confere o dono, a trava recebe
   `escritaIniciada: true` (§D8); em memória, `escritaIniciada = true`. Nos destinos de teste (sem
   desafio) a marcação acontece no mesmo ponto.
9. Ator sintético (§D11).
10. **Reset do módulo** (§D3).
11. **Pessoas**: criar as novas (`CreatePessoa`) → montar `map[idxOcorrencia]pessoaId` → preencher
    contatos vazios (`PreencherContatoSeVazio`, um por existente final, §D6).
11b. **Gravar a procedência** (harden R1-W1, mitigação de R12): numa transação que confere o dono
    da trava, grava `procedencia {comTelefone, semTelefone}` (§D5: pessoa final de cada grupo,
    por qualquer caminho) no registro de execução e aponta `importacaoControle/ultimaCarga_<fonte>` para ele.
    A partir daqui, uma queda no passo 12 ou 13 não perde a procedência: a recarga seguinte
    desempata pelas pessoas que esta execução criou ou reusou.
12. **Registros do módulo** (`executor.Escrever`), com `verificarPosse` a cada 100.
13. Verificação pós-escrita: contagem do módulo == soma do que foi escrito (`rel.Contagens` do
    módulo), e contagem **total** de documentos de `pessoas` ≥ antes + criadas. Total, e não
    "vivas": `mergedInto` não tem backfill, então um filtro `mergedInto == ""` perderia os
    documentos sem o campo. Divergência → `concluida-com-divergencia` + aviso (não desfaz nada).
14. Finaliza o registro de execução e libera a trava, **numa transação** que confere o dono.

Por que o reset vem **depois** do desafio e **antes** das pessoas: o desafio precisa ser o último
ato antes de *qualquer* escrita, e o reset é uma escrita. Pessoas antes dos registros é a ordem de
hoje (o registro precisa do `pessoaId`). Criar pessoas **antes** do reset também funcionaria, mas
deixaria pessoas órfãs criadas para uma carga cujo reset falhou. Na ordem escolhida, uma falha no
reset não deixa nada novo em `pessoas`.

**Por que a procedência avança no 11b e não no 14.** `ultimaCarga_<fonte>` só serve ao desempate
(§D5), e o que o desempate precisa é "quem esta fonte já criou", não "a última carga que terminou
inteira". Avançar no 14 deixava de fora as pessoas de toda carga que caísse nos passos 12-13 (R12).
Avançar no 11b reduz o furo a uma queda **durante** o próprio passo 11. Nesse caso residual,
a pessoa extra aparece na conferência da recarga como item pendente contra a criada pela carga
caída, e a dona pode aprová-lo.

---

### D10 · As seis barreiras, por fonte

| # | Hoje | Agora |
|---|---|---|
| 1 | Ambiente coerente (`FIRESTORE_EMULATOR_HOST` ausente) | Sem mudança |
| 2 | Credencial deliberada, sem ADC | Sem mudança |
| 3 | Conferência revalidada: destino, 60 min, hashes das 3 fontes, política | **3a** mesmas checagens + `fonte` + `versao`, com o hash de **uma** fonte e janela de **120 min** (Q-C). **3b** (nova) `conferenciaId` recalculado sob a trava + decisões válidas (§D7) |
| 4 | `escrever N documentos em evinha-6fc89 · ultimo evento <data>` | `recarregar <fonte> em evinha-6fc89 · apagar <A> documentos · <P> pessoas novas` — existe para as três fontes, sempre nomeia o reset (inclusive `apagar 0 documentos` na primeira carga) e não depende de data de evento |
| 5 | As cinco coleções vazias; em produção, nenhuma coleção de topo fora de `users`/`audit`/`importacoes` | (a) **estrutural**: só o executor e o descritor da fonte existem na execução (§D1, §D2). (b) **sonda**: em produção, toda coleção de topo com documentos tem de pertencer ao conjunto conhecido (`pessoas`, `users`, `audit`, `importacoes`, `importacaoControle` + todas as coleções de topo dos três descritores). Coleção desconhecida → aborta antes de qualquer escrita. Isso preserva a proteção de "banco que não é o que eu penso". (c) **verificação pós-escrita** (§D9, passo 13): coleções de topo de **outros** módulos têm a mesma contagem de antes, senão aviso `outro módulo mudou durante a execução` |
| 6 | `estadoAntes` com contagens das cinco + coleções de topo | `estadoAntes`: contagem por coleção de **todos** os descritores (não só o da fonte) + `pessoas` + coleções de topo, via `Count()`. Passa a guardar informação útil de verdade, já que antes era sempre zero |

`SondaDeAlvo` troca `ColecaoVazia` por `Contar(ctx, caminho) (int, error)` (agregação) e
`ColecoesDeTopo` passa a devolver contagens por agregação, em vez do `GetAll` de hoje, que num
banco vivo leria o `audit` inteiro. `verificarAlvo(ctx, sonda, destino, fonte)` continua pura em
relação a I/O e testável com fake.

Continua **não existindo `--forçar`** (§D8 explica por que `--assumir-trava` não é um).

---

### D11 · Pessoas: criar, ligar, preencher contato; o ator único

**Criar.** Sem mudança: `pessoas.Service.CreatePessoa` (batch + audit). Só para componentes sem
existente.

**Ligar.** Não escreve nada em `pessoas`. O registro do módulo recebe o `pessoaId` da existente
canônica, e o service de domínio já valida que ela não é tombstone.

**Preencher contato vazio (Q7c)** — método novo em `pessoas.Service`:

```go
// PreencherContatoSeVazio grava contact (+ phoneKey/usernameKey derivados) SÓ se o contact
// atual for "". Transação ler-decidir-escrever com audit (AD-002).
func (s *Service) PreencherContatoSeVazio(ctx context.Context, pr Principal, id, contato string) (ResultadoPreenchimento, error)
// ResultadoPreenchimento: Preenchido | JaTinhaContato | Tombstone
```

- **Por que não `UpdatePessoa`.** Ele sobrescreve sem condição, e a condição "só se vazio" tem de
  ser decidida **dentro** da transação. Entre o Plano e a escrita, o app pode ter preenchido o
  contato, e ele não pode ser sobrescrito.
- `requireCatalogo(pr.Roles)` antes de I/O; `contato` vazio → 400.
- `JaTinhaContato`/`Tombstone` **não são erro**: viram contagem no relatório
  (`contatosNaoPreenchidos`), por `pessoaId`.
- A fonte do valor é `PessoaResolvida.Telefone` do componente, que por construção (`montarPessoa`)
  vem só de almoco/atendimento. O executor de Membros **nunca** chama este método (AD-062,
  confirmação residual). Isso fica garantido por teste, não só por comentário.
- Pessoa existente com contato preenchido e diferente do da planilha: **nada muda**. O relatório
  registra `contatosDivergentes` por `pessoaId` + coordenada, sem valor.
- Audit: `"contato preenchido pela importação <fonte> (<execucaoId>)"`.

**Ator sintético único (Q7b).** O documento `importacaoControle/ator` guarda `{pessoaId}`. Na
execução real (com a trava na mão, então sem corrida entre importadores):

1. `ator` existe e a pessoa existe e está viva → reusa.
2. Senão, **adota** uma legada: a pessoa mais antiga (`createdAt`) com
   `name == nomeAtorSintetico` e `createdBy == ""`. Isso cobre os atores que as execuções "três
   juntas" já criaram em `test-evinha`/emulador e o órfão de uma queda entre os passos 3 e 4.
3. Senão, cria (bootstrap de hoje) e grava `ator`.

O ator fica fora do índice de correspondência (§D4). Seu `Principal` continua montado em memória
com os quatro papéis, como hoje (R1-W3).

---

### D12 · Registro de execução e relatório

`importacoes/{autoId}` (antes, id determinístico). **Sem nome, sem valor de célula**, como hoje:

| Campo | Conteúdo |
|---|---|
| `status` | `em-andamento` → `concluida` \| `concluida-com-divergencia` \| `falhou-antes-de-escrever` \| `interrompida` (este último só é gravado pela execução que assume a trava; a tomada de uma trava com `escritaIniciada: false` grava `falhou-antes-de-escrever` na anterior, §D8) |
| `fonte`, `destino`, `iniciadoEm`, `terminadoEm` | — |
| `fonteLida` | `{hash, planilhaId, lidoEm}` |
| `conferenciaId`, `digitalCatalogo`, `backup`, `politicaGuardas` | — |
| `estadoAntes` | contagens (§D10, Barreira 6) |
| `apagados` | contagem por coleção (§D3) |
| `contagens` | registros escritos por coleção |
| `pessoas` | `{criadas, ligadas, contatosPreenchidos, contatosNaoPreenchidos, contatosDivergentes}` |
| `procedencia` | `{comTelefone: []pessoaId, semTelefone: []pessoaId}` — pessoa final de cada grupo desta execução (criada, ligada pela escada, pelo desempate ou por aprovação, §D5/Q-B), separadas pelo estado de telefone do grupo. Gravado no passo 11b. Alimenta o desempate de procedência (§D5). Só ids e um booleano implícito, sem conteúdo |
| `candidatos` | `{aprovados, recusados, pendentes}` (contagens) + `registrados: [{a: pessoaId, b: pessoaId, motivo}]` |
| `assumiuDe` | `execucaoId` da execução interrompida, se houve tomada |

`registrados` é o "candidato a mesclagem registrado" do Analyst: pares de `pessoaId` para a dona
levar a `/pessoas/merge`. Não existe hoje coleção de candidatos no app, e criar uma é escopo novo.
O relatório Markdown lista os mesmos pares com as coordenadas das ocorrências, como já faz.

**Relatório Markdown**: mesmas seções de hoje + `Fonte`, `Apagados`, `Pessoas (criadas/ligadas)`,
`Contatos`, `Decisões da conferência`. `UltimoEvento` sai (servia só para o desafio antigo).

---

### D13 · Colisões de unicidade provocadas pela ligação

Ligar a pessoas existentes deixa mais provável que dois registros da planilha terminem na **mesma**
pessoa final em lugares onde o domínio exige unicidade:

- **Almoço:** duas reservas da mesma pessoa no mesmo evento
  (`almoco.MsgPessoaDuplicadaNoEvento`).
- **Membros:** dois membros para a mesma pessoa (`"esta pessoa já possui registro de membro"` →
  exportar como `membros.MsgMembroDuplicado`).

Tratamento, no mesmo padrão de `MsgReservaSemItem` e `MsgSlotLotado` de hoje:

- o **Plano detecta** essas colisões com as decisões padrão e as mostra na conferência
  (`previsto.colisoes` + lista por coordenada), para a dona ver antes de aprovar;
- na escrita, o erro com essa mensagem vira `Ocorrencia` de recusa (`MotivoPessoaDuplicadaNoEvento`,
  `MotivoMembroDuplicado`) e **não aborta** a carga;
- qualquer outro erro continua fatal.

---

### D14 · O que sai do código

- `FontesLidas`, `FontesLidas.Hashes`, `fontesParaDoc`, `idDeterministicoImportacao` e o teste que
  o cobre.
- `colecoesQueDevemEstarVazias`, `allowlistProducaoTopo` (substituída pelo conjunto conhecido de
  §D10), `travarAlvoECriarDoc` (substituída pela trava).
- `EstadoAntes.ContagensCincoColecao`.
- `GerarDesafio(total, ultimoEvento)` → `GerarDesafio(fonte, apagar, pessoasNovas)`;
  `Relatorio.UltimoEvento`.
- O fechamento `pessoaIDPara` sequencial.
- A criação de atendente por nome cru em `escreverAgendamentosAF`.

## Contrato de CLI

Sem rota HTTP: a feature é só de linha de comando (Analyst §Regras, "Destino").

| Flag | Muda? | Contrato |
|---|---|---|
| `--fonte almoco\|atendimento\|membros` | **nova, obrigatória** | Ausente ou fora do conjunto → exit 1 antes de qualquer rede: `importar: --fonte é obrigatória — escolha almoco, atendimento ou membros` |
| `--assumir-trava <execucaoId>` | **nova** | Só tem efeito sem `--simular`. Recusa se não houver trava, se o id não bater ou, quando a escrita da anterior já tinha começado, se a fonte for diferente (§D8) |
| `--conferido <json>` | semântica ampliada | Continua obrigatório em `--producao` sem `--simular`. **Opcional nos destinos de teste**: se vier, aplica 3a (sem janela) + 3b + decisões; se não vier, tudo fica `pendente` |
| `--simular` | ampliada | Emite a conferência **em todo destino**, não só em produção |
| `--raiz`, `--dados`, `--fontes`, `--nuvem`, `--producao`, `--guardas-de-data`, `--guarda-de-data`, `--backup` | sem mudança | — |

Exit codes: sem mudança (0 sucesso · 1 fatal antes de escrever · 2 interrompida no meio). Passa a
existir um critério explícito para "no meio": `escritaIniciada` (§D9, passo 8). Falha antes dele →
1 e trava liberada; falha depois → 2 e trava mantida.

`just importar` sem mudança (repassa `*ARGS`). O exemplo do runbook vira
`just importar --fonte membros --simular`.

## Modelo de dados Firestore

Sem mudança de schema em coleção de domínio. Sem índice novo: todas as leituras são `GetAll` de
coleção inteira, `Count()` ou igualdade num campo só, tudo coberto por índice automático. Sem
mudança em `firestore.rules`: as coleções novas são escritas e lidas só pelo Admin SDK (que ignora
rules), e a regra padrão deny-all do cliente é exatamente o que queremos para elas.

**Coleção nova `importacaoControle`** (só backend/importador):

| Documento | Campos | Escrito por |
|---|---|---|
| `trava` | `execucaoId`, `fonte`, `destino`, `iniciadaEm`, `escritaIniciada` | aquisição/tomada/marcação de escrita/liberação (§D8), sempre em transação |
| `ator` | `pessoaId` | bootstrap/adoção do ator (§D11) |
| `ultimaCarga_<fonte>` | `execucaoId`, `gravadaEm` | fim da fase de pessoas (§D9, passo 11b), em transação que confere o dono da trava; lido pelo desempate de procedência (§D5) |

**`importacaoControle` e outras ferramentas (harden R2-W10).** A spec `dump-producao-teste`
(Fase 1 fechada, sem Fase 2) decidiu copiar "todas as coleções por default". Copiar
`importacaoControle/trava` de produção para teste deixaria o destino de teste travado por uma
execução que lá não existe, e `ultimaCarga_*` apontaria para registros de outro banco. Isto não
bloqueia esta feature, mas vira registro no `STATE.md` (passo 26) para a Fase 2 daquela spec
excluir `importacaoControle` do dump (ou pelo menos a `trava`). O mesmo vale para o reset manual de
`test-evinha` (runbook §8): apagar `importacaoControle` junto com as coleções dos módulos.

**`importacoes/{id}`**: o id passa de determinístico para `NewDoc()`. Os campos estão em §D12.
Documentos antigos (modo "três juntas") continuam lá. Não são lidos por nada, então não precisam
de migração.

**Audit**: novos `action` (reset por documento, contato preenchido). O shape não muda (`audit.Data`).

**Ordem de deploy:** nenhuma. Não há rules nem índices a publicar antes do código, e o importador
roda da máquina da operadora.

## Smoke end-to-end (Playwright)

**Aplica?** Não.

Sem smoke e2e: não toca fluxo de browser. A feature é inteira no CLI `cmd/importar`, sem rota,
guard, store ou tela nova. A tela de auditoria só ganha linhas de `action` novas no mesmo shape.

Ponto de contato com o e2e, **só no runbook**: pessoas semeadas pelo `global-setup.ts` entram na
correspondência quando se importa no mesmo emulador (Analyst, último edge case). Continua valendo
"importar e e2e não convivem no mesmo banco" como recomendação, embora a carga não exija mais
alvo vazio.

## Plano de testes

**Unidade, sem emulador** (padrão da casa, `testing.md` §1):

| Arquivo | O que prova |
|---|---|
| `modulo_test.go` | Inventário: cada constante de coleção exportada de `almoco`/`atendimento`/`membros` está em exatamente um descritor; nenhum descritor contém `pessoas`/`users`/`audit`/`importacoes`/`importacaoControle`; `entityType` de cada descritor não é vazio |
| `catalogo_test.go` | Com `LeitorDeCatalogo` fake: tombstone → canônica, inclusive cadeia de 2 saltos; `Fones(c)` inclui o de tombstone e o de `Membro.Telefone`; elo quebrado e cadeia circular → erro; ator fora do índice; `Digital()` é determinística em N repetições, **muda** com nome/contato/mesclagem/membro novo e **não muda** com `updatedAt`/apelidos/papéis |
| `correspondencia_test.go` | **Tabela = os edge cases do Analyst**, um caso por linha: Membros primeiro e depois Almoço com telefone (liga por nome **e** por `Membro.Telefone`); duas existentes com o mesmo nome e linha sem telefone → ambíguo, 2 itens; telefone igual e nome diferente → liga; mesmo nome e telefones diferentes → ambíguo; tombstone → canônica; grupo em regra 3 interna não liga por nome; heurística de prefixo contra existente → novo + item; atendente liga pela escada. **Idempotência em três cargas** (harden R1-B1): aplicar o resultado da carga 1 ao catálogo, rodar a carga 2, aplicar, rodar a carga 3 → zero pessoas novas na 2 **e** na 3, nos casos "duas existentes" (`|C1| ≥ 2` e `|C2| ≥ 2`) **e** "regra 3 interna com telefone A, telefone B e sem telefone contra uma existente de mesmo nome"; a procedência da carga 2 contém as pessoas ligadas pelo desempate (não fica vazia). **Q-B:** carga 1 com o item `g ↔ c1` aprovado (duas existentes `c1`, `c2`) → carga 2 sem conferência (tudo pendente) liga `g` a `c1`, zero pessoas novas; e o residual "duas da procedência no mesmo `C2`" fica pendente. O desempate não liga nada fora do conjunto ambíguo, ignora outra fonte, resolve id mesclado até a canônica, e trata ponteiro/registro ausente como lista vazia |
| `plano_test.go` | IDs e códigos determinísticos e estáveis sob reordenação de entrada; `ConferenciaID` muda com cada componente (fonte, hash, digital, contagem, política, versão, itens); `AplicarDecisoes`: aprovação grupo–grupo funde e usa `montarPessoa` sobre a união; aprovação grupo–existente liga; transitividade; **duas existentes num componente → erro nomeando os códigos** (e a variante "aprovação + ligação automática"); recusado não é registrado; pendente é registrado; par que termina na mesma pessoa some; preenchimento só para almoco/atendimento; **dois componentes ligados à mesma existente com telefones diferentes → um único preenchimento, determinístico sob reordenação**; colisões previstas (§D13); `ConferenciaID` muda com `UltimaCarga` |
| `conferencia_test.go` (reescrito) | Round-trip do JSON v2; `ValidarDecisoes`: valor inválido, item faltando, item sobrando, `codigo`↔`id` trocado; diagnóstico de divergência nomeia o componente certo, **inclusive `ultimaCarga`**; `GerarDesafio` no formato exato para as três fontes, inclusive `apagar 0`; o `.md` rotula o desafio como prévia com as decisões padrão |
| `executar_test.go` (reescrito) | `verificarAlvo` por fonte com sonda fake: coleção de topo desconhecida em produção aborta; conjunto conhecido passa; estado antes registra todos os descritores |
| `redacao_test.go` (estendido) | Sentinelas em **nome**, **contato** (Almoço/AF) e **`Membro.Telefone`**: telefones/contatos → zero ocorrências no relatório, no registro de execução, nos erros **e na conferência**; nomes → **presentes** na conferência e **ausentes** no relatório e no registro |
| `pessoas/service_test.go` | `PreencherContatoSeVazio`: sem papel de catálogo → 403 antes de I/O (client nil); contato vazio → 400 |
| `fontes_test.go` | `lerFontes` exige só a chave escolhida; chave opcional vazia recusa; chave desconhecida recusa |
| `cmd/importar` | Não tem teste de binário hoje e continua sem (é fino por design). `--fonte` ausente é coberto pela verificação manual do runbook |

**Integração, com emulador** (`importacao_integration_test.go` + novos, `testsupport.NewClient`):

| Teste | O que prova |
|---|---|
| `TestIntegration_Reset_ApagaSoOModuloComAuditPorDocumento` | Semeia os três módulos + pessoas + users; reseta Almoço → `eventos`/`reservas`/`produtos` vazias, **nº de audits novos == nº de documentos apagados**, outros módulos, `pessoas` e `users` intactos (comparação documento a documento). Repete para Atendimento (as cinco coleções) e Membros |
| `TestIntegration_Executar_PorFonte_NaoTocaOutroModulo` | Execução real de cada fonte sobre um banco com os outros dois módulos semeados → contagem dos outros inalterada |
| `TestIntegration_Executar_RecargaNaoDuplicaPessoas` | Carga de Membros, depois Almoço (liga + preenche contato), depois Almoço de novo → contagem de `pessoas` estável na segunda carga de Almoço; módulo == planilha |
| `TestIntegration_Trava_DuasExecucoesSimultaneas` | Duas goroutines adquirindo a trava → exatamente uma vence, e a outra recusa nomeando a execução. Mesma fonte e fontes diferentes |
| `TestIntegration_Trava_AssumirSoPorNomeEMesmaFonte` | Trava órfã com `escritaIniciada: true`: sem flag → recusa; id errado → recusa; fonte diferente → recusa; id certo + mesma fonte → assume, e a anterior fica `interrompida`. Trava órfã com `escritaIniciada: false`: id certo + **outra** fonte → assume, e a anterior fica `falhou-antes-de-escrever` |
| `TestIntegration_Trava_PerdaDePosseAbortaEscrita` | Trocar o dono da trava no meio do reset → o lote seguinte falha **sem apagar nenhum documento dele** (checagem transacional, §D3) |
| `TestIntegration_Conferencia_CatalogoMudouRecusa` | Ensaio → cria uma pessoa pelo service → execução recusa com a mensagem "catálogo mudou". Idem contagem do módulo |
| `TestIntegration_Decisoes_AprovacaoLigaERecusaSepara` | Conferência com dois itens: um aprovado liga (zero pessoa nova para ele), um recusado cria nova e não é registrado. **Q-B:** recarga da mesma fonte sem `--conferido` → o item aprovado antes liga de novo à mesma pessoa, sem pessoa nova. O `ConfirmarDesafio` de teste captura o texto recebido e ele traz o número de pessoas novas **depois** da aprovação (diferente do `desafio` gravado no JSON) |
| `TestIntegration_Procedencia_GravadaAntesDosRegistros` | Um executor de teste que falha no passo 12 → `ultimaCarga_<fonte>` já aponta para a execução caída, com a procedência dela; a recarga (com `--assumir-trava`) desempata por ela e não cria pessoa nova |
| `TestIntegration_Reset_PegaSubdocumentoOrfao` | Uma reserva semeada sob um `eventos/{id}` inexistente é contada no ensaio e apagada pelo reset (collection group, §D3) |
| `TestIntegration_Ator_ReusaEAdotaLegado` | Duas execuções → um ator só; banco com ator legado (sem `importacaoControle/ator`) → adota o mais antigo |
| `TestIntegration_PreencherContatoSeVazio` (em `pessoas`) | Vazio → preenche + audit no mesmo commit; já preenchido → `JaTinhaContato`, nada escrito; tombstone → `Tombstone` |
| `TestIntegration_Executar_Pipeline10Pontos` (existente) | Reescrito como três execuções, uma por fonte, na mesma sequência de asserts |

## Runbook — o que muda

`.claude/procedures/IMPORTACAO_DADOS_REAIS.md`:

- **§1 (garantia).** "Nunca escreve num banco vivo" vira: "apaga e reescreve **só o módulo da fonte
  escolhida**; nunca apaga pessoa; nunca toca outro módulo; **recarregar um módulo já lançado apaga
  o que foi registrado nele pelo app**". Incluir a tabela de §D2 (o que cada fonte apaga), com
  destaque para **Atendimento apaga prescrições, passes, inscrições e as capacidades mensais**.
  Na tabela de destinos, a linha de Produção deixa de dizer "**Uma vez, no lançamento**" e passa a
  dizer "uma vez por fonte, no lançamento de cada módulo, e em cada recarga".
- **§3 (`fontes.json`).** Só a chave da fonte escolhida é obrigatória.
- **§4-§7 (fluxo por fonte).**
  1. Ensaio → ler o `.md` → editar `decisao` no `.json`.
  2. Execução com `--conferido`.
  3. O que significa aprovar e o que significa recusar.
  4. O erro "duas existentes" (mesclar primeiro em `/pessoas/merge`).
  5. Janela quieta ao recarregar módulo já lançado.
  6. Ensaio e execução próximos, porque um login no meio invalida a conferência.
- **§7.6 (abortos).** Mensagens novas: trava ocupada, conferência divergente por componente
  (inclusive "a última carga desta fonte mudou"), decisões inválidas. A linha da Barreira 5 troca
  "alvo vazio / allowlist" por "coleção de topo desconhecida". A ordem real de execução, citada no
  topo da seção, passa de `1 → 2 → 3 → 5 → 6 → 4` para `1 → 2 → 3a → trava → 5 → 6 → 3b → 4`.
- **§7.3/§7.5 (desafio).** O desafio do `.md` da conferência é prévia com as decisões padrão; o
  texto a digitar é o que a execução imprime, já com as decisões aplicadas.
- **§7.5 e §7.6 (janela).** "dentro dos 60 minutos" / "vencida (>60min)" → **120 minutos** (Q-C).
  Dizer por quê (revisão item a item) e que um primeiro login de conta nova no meio ainda invalida a
  conferência, qualquer que seja a idade (Barreira 3b).
- **§4-§7 (recarga e aprovações, Q-B).** O que a dona aprovou numa carga é repetido na recarga
  seguinte da mesma fonte; para mudar, recusar ou aprovar outro par na nova conferência.
- **§7.6c (novo), "execução interrompida".** Ler `execucaoId` na mensagem. Se a escrita **tinha
  começado**: novo ensaio da **mesma** fonte → execução com `--assumir-trava <id>`. Se **não
  tinha** (ex.: Ctrl+C no prompt do desafio): qualquer fonte pode assumir, com o mesmo flag.
- **§7.7 (depois).** Item 1: `status` pode ser `concluida-com-divergencia`, e o que fazer.
  Item 3 continua (candidatos → `/pessoas/merge`).
- **§8 (reset).** O reset de destino de teste deixa de ser necessário entre cargas: recarregar a
  fonte basta. Continua a instrução de derrubar o emulador para separar do e2e. O reset manual de
  `test-evinha` passa a listar as coleções de todos os descritores (§D2) **e `importacaoControle`**.
  O parágrafo "a carga exige alvo vazio" sai.
- **Caminho de volta em produção** (hoje implícito em §7.6 Barreira 5 e §8, "não há procedimento
  de reset para produção"; o "R6" é da spec-mãe, não do runbook). Recarregar a fonte. O backup é o
  único caminho de volta para dado registrado pelo app.
- **§10 (higiene).** Os arquivos de conferência agora têm **nomes** (Q4i). Apagar depois da
  execução, como os relatórios.
- **§11.** Sai "não roda de novo". Entra "não mescla pessoas existentes — isso é `/pessoas/merge`".

## Arquivos a criar

| Arquivo | Propósito |
|---|---|
| `backend/internal/importacao/modulo.go` (+ `_test`) | Tipo `Fonte`, descritores de módulo (§D2), conjunto conhecido de coleções de topo (§D10) |
| `backend/internal/importacao/catalogo.go` (+ `_test`) | `LeitorDeCatalogo`, adaptador Firestore, `Catalogo` (índice + `Digital()`), `ContagemModulo` (§D4) |
| `backend/internal/importacao/correspondencia.go` (+ `_test`) | Etapa B (§D5), incluindo o desempate de procedência (Q-A = B) |
| `backend/internal/importacao/plano.go` (+ `_test`) | `Plano`, `ItemConferencia`, `ConferenciaID`, `AplicarDecisoes`, `Resolucao`, colisões previstas (§D6, §D13) |
| `backend/internal/importacao/trava.go` (+ `trava_integration_test.go`) | Adquirir/assumir/liberar/verificar posse (§D8), criando o registro de execução na mesma transação |
| `backend/internal/importacao/ator.go` (+ integração no mesmo arquivo de teste de trava) | Ator único: reusar/adotar/criar (§D11) |
| `backend/internal/importacao/reset.go` (+ `reset_integration_test.go`) | Motor de reset em lotes com audit por documento (§D3) |
| `backend/internal/importacao/executor_almoco.go` | `executorAlmoco`: parse → ocorrências (com índice) → escrita. Absorve `escreverAlmoco` |
| `backend/internal/importacao/executor_atendimento.go` | `executorAtendimento`: AF + Passe, atendentes como ocorrência (Q7a). Absorve `escreverAgendamentosAF`/`escreverPasses` |
| `backend/internal/importacao/executor_membros.go` | `executorMembros`. Absorve `escreverMembros`; nunca preenche contato |

## Arquivos a modificar

| Arquivo | Mudança |
|---|---|
| `backend/internal/almoco/produto_service.go` | Exportar `ProdutosSubcollection` (hoje `produtosSub` é privada); o uso interno passa a usar a exportada |
| `backend/internal/membros/service.go` | Exportar `MsgMembroDuplicado` e usá-la no `HTTPError` de `CreateMembro` |
| `backend/internal/pessoas/service.go` (+ `types.go`, `service_test.go`, `pessoas_integration_test.go`) | `PreencherContatoSeVazio` + `ResultadoPreenchimento` (§D11) |
| `backend/internal/importacao/atendimento.go` (+ `_test`) | `AgendamentoAF.CoordAtendente` preenchido por `ParseAtendimentoAF` (§D1, harden R2-B4); nenhuma regra de parse muda |
| `backend/internal/importacao/fontes.go` (+ `_test`) | `lerFontes` por fonte; `BuscarFonte` substitui `BuscarFontes` (§D1) |
| `backend/internal/importacao/identidade.go` (+ `_test`) | `OcorrenciaIdentidade.Papel`; `PessoaResolvida.FoneEvidencia`; a lógica da escada não muda |
| `backend/internal/importacao/conferencia.go` (+ `_test`) | JSON v2 com itens/nomes/decisões; `EmitirConferencia` (json+md com nomes); `ValidarDecisoes`; diagnóstico de divergência; `GerarDesafio` novo; `MontarOpcoesProducao` e `ValidarConferenciaLocal` com fonte (§D7); `MontarOpcoesProducao` deixa de devolver o desafio esperado |
| `backend/internal/importacao/relatorio.go` | Campos de §D12; `Candidatos` por par de `pessoaId`; sai `UltimoEvento` |
| `backend/internal/importacao/executar.go` (+ `executar_test.go`) | Reescrita da orquestração (§D9); `OpcoesExecucao` ganha `Fonte`, `Conferencia *ConferenciaGravada` (nil = tudo pendente), `AssumirTrava string` e `ConfirmarDesafio func(desafio string) error`; `SondaDeAlvo` com `Contar`; `verificarAlvo` por fonte (§D10); saem os símbolos de §D14 e os escritores (vão para os executores) |
| `backend/internal/importacao/redacao_test.go` | Sentinelas de §Plano de testes, incluindo a conferência |
| `backend/internal/importacao/importacao_integration_test.go` | Reescrito por fonte + recarga + decisões + conferência divergente |
| `backend/internal/carga/producao.go` (+ `_test`) | `janelaConferencia` de `60 * time.Minute` para `120 * time.Minute` (Q-C, §D7) + comentário da constante citando a decisão; `producao_test.go:109-112` (hoje `-61 min` = vencida) passa a testar os dois lados do novo limite. Texto: mensagens de "três fontes" → "a fonte"; comentário da Barreira 5; comentário de `Conferencia.Desafio` (prévia, não mais o texto conferido, §D7). A lógica de comparação de mapa já serve para uma chave |
| `backend/cmd/importar/main.go` | `--fonte`, `--assumir-trava`, conferência em todo `--simular`, `--conferido` opcional em teste, leitura das decisões, exit code por `escritaIniciada`; `ConfirmarDesafio` recebe o desafio recalculado (§D7) em vez de ler `conf.Desafio` |
| `.claude/procedures/IMPORTACAO_DADOS_REAIS.md` | §Runbook — o que muda |
| `.claude/conventions/testing.md` | §7 (nota no topo da seção E2E, linha "Importar dados reais … e rodar o e2e **não convivem no mesmo banco** … a carga exige alvo vazio"): a carga não exige mais alvo vazio; a recomendação de não misturar continua, com o motivo novo (pessoas do seed entram na correspondência) (harden R2-W10) |
| `.claude/procedures/README.md` | Descrição do runbook de importação: "carga histórica" → "carga por fonte (e recarga)" |
| `specs/STATE.md` | AD-066 a AD-070 de §ADs propostos + reversão explícita da "garantia que sobrevive" do AD-052 (linha 681) + nota cruzada para `dump-producao-teste` sobre `importacaoControle` |

## Dependências entre passos

(Números = passos de `tasks.md`.)

- **Exports e o método de `pessoas` vêm antes de quem os usa:**
  - 1 (`ProdutosSubcollection`) → 5;
  - 2 (`MsgMembroDuplicado`) → 17;
  - 3 (`PreencherContatoSeVazio`) → 19.
- **5 (`modulo.go`)** → 8 (o catálogo conta os módulos pelo descritor), 11 (reset), 19
  (`verificarAlvo`).
- **Cadeia da correspondência:** 6 (`fontes.go`) e 7 (`identidade.go`) → 9 (correspondência) → 10
  (plano) → 12 (conferência). O 8 (catálogo) também entra antes do 9.
- **11 (reset)** recebe `verificarPosse` como `func() error` injetada, então **não** depende do 13.
  O 13 (trava) é o que fornece a implementação real, no 19.
- **13 (trava)** → 14 (ator: só roda com a trava na mão; o teste de integração usa a trava).
- **15-17 (executores)** dependem de 7 (Papel/índice de ocorrência) e de 10 (motivos de colisão
  compartilhados, §D13).
- **18 (relatório)** → 19 (executar).
- **19** depende de 3, 5, 8, 10, 11, 12, 13, 14, 15-18. 20 (`executar_test`), 21 (redação) e 22
  (integração) dependem de 19.
- **23 (`carga`)** é independente. 24 (`cmd/importar`) depende de 6, 12, 19 e 23.
- **Texto por último:** 25 (runbook) depende de 24 (texto das flags e mensagens). 25b
  (`testing.md` + README de procedures) não depende de nada além do desenho. 26 (STATE) é o
  último.

## Paralelização

- **Onda 1, em paralelo:** 1 (`almoco/produto_service.go`) · 2 (`membros/service.go`) ·
  3-4 (`pessoas/*`) · 23 (`carga/producao.go`). São pacotes distintos, sem lock compartilhado.
- **Onda 2, em paralelo:** 5 (`modulo.go`) · 6 (`fontes.go`) · 7 (`identidade.go`) · 13
  (`trava.go`). Arquivos distintos do mesmo pacote. Compilam juntos, então quem rodar em paralelo
  tem de aceitar que o pacote fica sem compilar entre commits. **Recomendação: sequencial dentro de
  `importacao`**, porque o ganho é pequeno e o pacote é um só.
- **Locks de arquivo:**
  - `executar.go` é tocado só pelo passo 19. Os passos 15-17 **copiam** os escritores para os
    executores e **não** os apagam de `executar.go`: a remoção acontece no 19, para o pacote
    continuar compilando entre passos.
  - `importacao_integration_test.go` só no 22.
  - `redacao_test.go` só no 21.
  - `relatorio.go` só no 18.
- `tasks.md` 25 (runbook), 25b (convenções) e 26 (STATE) são texto e podem ir em paralelo entre si
  depois do 24.

## ADs propostos

Numeração a partir de **AD-066**: a spec paralela `realtime-painel-admin` reservou o AD-065
(confirmado pela orquestração em 2026-09-24). Os ADs são registrados no `STATE.md` no passo 26.

- **AD-066 · Importação modular por fonte: reset do módulo + mescla de pessoas; reverte a garantia
  "nunca escreve em banco vivo" do AD-052.**
  - **Revertido, citado:** "a ferramenta consegue popular um banco de produção vazio e nunca
    consegue sobrescrever um banco de produção vivo — não existe `--forçar`. Um pedido futuro para
    acrescentar um volta para a dona como mudança de escopo" (AD-052).
  - **Razão da dona (Q6):** "Mescla Pessoas, mas reseta dados do módulo".
  - **O que substitui:** Barreira 5 estrutural por executor + descritor (§D1/§D2/§D10); trava
    única (§D8); Barreira 3b amarrando catálogo, módulo e decisões (§D7). Continua sem `--forçar`.
- **AD-067 · Reset em massa rastreável por audit por documento, fora dos services de domínio** (§D3).
- **AD-068 · Concorrência do importador por trava única em `importacaoControle/trava`, assumida só
  por nome; só para a mesma fonte quando a escrita da anterior já tinha começado
  (`escritaIniciada`).** Substitui o id determinístico do AD-048 nesse papel (§D8). No reset, a
  posse é conferida dentro da transação de cada lote (§D3).
- **AD-069 · Conferência com nomes (Q4i) e decisões item a item no próprio JSON, amarradas por
  `conferenciaId` recalculado sob a trava** (§D6/§D7). O desafio da Barreira 4 é recalculado depois
  das decisões; o do JSON é prévia. **A janela da Barreira 3a passa de 60 para 120 min** (Q-C, dona,
  2026-09-24): enfraquece de propósito a barreira do AD-052, para caber a revisão item a item; a 3b
  compensa em parte. `--decisoes-de` registrada como melhoria futura, fora do escopo.
- **AD-070 · Desempate por procedência na recarga** (§D5): dentro do conjunto que a escada declarou
  ambíguo (todos os ramos ambíguos das regras 1-2), liga à única pessoa da procedência da última
  carga da mesma fonte, com o mesmo estado de telefone do grupo. A procedência é a pessoa final de
  todo grupo daquela carga (criada, ligada pela escada, pelo desempate ou por **aprovação**, Q-B),
  gravada no fim da fase de pessoas. Decisões da dona (Q-A = B e Q-B = 1, 2026-09-24); precisões
  do harden (R1-B1, R1-B1b, R1-W1).

## Riscos e questões em aberto

### Questão resolvida nesta fase

- **Q-A · Recarga de caso "mais de uma existente" (§D5) — decidida pela dona em 2026-09-24:
  opção B** (desempate por procedência).
- **R12 · Procedência de carga interrompida — tratado no harden (R1-W1).** Antes: a procedência só
  avançava com a execução `concluida`, e uma queda nos passos 12-13 deixava as pessoas criadas fora
  do desempate. Agora ela avança no passo 11b (§D9), logo depois das pessoas. Resta a queda
  **durante** o passo 11: as pessoas criadas até ali ficam fora da procedência, a recarga cria no
  máximo uma pessoa extra por grupo ambíguo afetado, e essa pessoa aparece na conferência da
  recarga como item pendente contra a da carga caída (a dona pode aprovar). Aceito como residual:
  exige queda numa janela de segundos, e o sintoma é visível antes de escrever.

### Questões levantadas no harden — decididas pela dona (2026-09-24)

- **Q-B · A aprovação item a item deveria sobreviver à recarga? → Sim, opção (1).** A procedência
  inclui a pessoa final de todo grupo da última carga (criada, ligada pela escada, pelo desempate ou
  por aprovação). A recarga repete a resposta anterior dentro do conjunto ambíguo (§D5).
- **Q-C · Janela de 60 minutos × revisão item a item → janela de 120 min.** A dona **não** escolheu
  a recomendação do harden (flag `--decisoes-de`); escolheu dobrar a janela da Barreira 3a, como
  trade-off consciente (§D7, AD-069). `--decisoes-de` fica como possível melhoria futura, fora do
  escopo desta versão.

### Riscos para o Critic (Fase 3) — veredito do harden

- **R1 · Regras da Etapa B como "levantamento" da escada.** Conferido contra `identidade.go` e os
  edge cases do Analyst. A escada interna já usa telefone de Membros na regra 1
  (`identidade.go:76`, `CanonPhone` sobre toda origem), então `FoneEvidencia` incluindo `membros`
  é paridade, não critério novo. "Um grupo tem no máximo uma `phoneKey`" é verdade por construção
  (regra 1 une por telefone; regras 2/3 nunca juntam telefones diferentes). A regra "grupo em regra 3
  interna não liga por nome" está correta e é necessária. Precisado no harden: `FoldName(g)` é um
  valor só (R1-N1); o desempate cobre também o ramo "regra 3 interna com `C2 ≠ ∅`" (R1-B1).
  Residual aceito: o `phoneKey` gravado passa por `ClassificarContato` (`DerivarChavesContato`), e
  o da planilha é `CanonPhone` direto; se um valor canoniza mas não classifica como telefone, a
  pessoa criada fica sem `phoneKey`, e a recarga a reencontra pela regra 2 (nome), não pela 1.
- **R2 · Explosão de itens pareados.** Aceito (Q3). Mitigação de apresentação mantida; o `.md` abre
  com a contagem de itens por nome, para a dona ver onde está o volume antes de rolar a lista.
- **R3 · Inventário depende de constante exportada.** Fechado no harden (R1-W6): o teste lê o
  código dos três pacotes com `go/parser`, cobrindo constantes privadas e literais passados a
  `.Collection(`/`.CollectionGroup(`. Verificado: hoje não há literal de coleção fora de `_test`
  nesses pacotes, e não há subcoleção fora de `eventos/{id}/{reservas,produtos}`.
- **R4 · Tomada de trava por engano com a execução antiga viva.** Reduzido no harden (R1-W4): no
  reset a posse é transacional, então a antiga não apaga mais nada depois da tomada. Fora do reset,
  continua "no máximo 100 escritas" de pessoa ou de módulo. Aceito.
- **R5 · Rigidez da impressão digital do catálogo.** Mais estreito do que parecia: a digital só
  muda com pessoa criada/mesclada, nome ou contato alterado, ou membro criado. Um login de conta que
  **já** tem pessoa não mexe em nenhum campo da digital; só o **primeiro** login de uma conta nova
  (que cria pessoa, `admin/service.go:197`) invalida. Nesse caso a revisão item a item se perde e
  tem de ser refeita (Q-C decidiu por janela maior, não por reaproveitar decisões). Mitigação: runbook
  (ensaio e execução em sequência, janela quieta).
- **R6 · Escritas do app durante a carga.** Aceito como está (detecta e avisa; recarga resolve).
- **R7 · Reset não atômico.** Aceito. A queda no meio do reset agora deixa a trava com
  `escritaIniciada: true`, o que obriga a próxima execução a ser a recarga da mesma fonte: o estado
  parcial não fica esquecido.
- **R8 · Atendimento apaga `servicosMensais`.** Aceito; runbook e `.md` dizem em voz alta (passo 25).
- **R9 · Nomes em disco.** Aceito; sem mudança.
- **R10 · Limite de escritas.** Os lotes agora são transações (§D3), com o mesmo limite de 500
  escritas; 200+200 continua com folga.
- **R11 · Emulador e `Count()`.** Risco baixo, mas não verificado em execução: o SDK pinado
  (`cloud.google.com/go/firestore v1.22.0`) tem `NewAggregationQuery().WithCount`, e o
  `firebase-tools` pinado é o 15.10.0 (`mise.toml`), bem posterior ao suporte a agregação no
  emulador. A verificação no passo 8 continua obrigatória, inclusive `Count()` sobre collection
  group (§D4).
- **R13 · Dump de produção para teste copiaria `importacaoControle`** (harden R2-W10, §Modelo de
  dados). Não afeta esta feature; vira nota no `STATE.md` para a Fase 2 de `dump-producao-teste`.
- **R14 · Maturidade do projeto.** `.claude/memory/maturity.md` diz "sem usuários reais" e manda ser
  reavaliado no go-live. O lançamento do primeiro módulo por esta ferramenta **é** esse go-live.
  Fora do escopo desta spec (não é passo do coder), mas vale lembrar a dona no fechamento.

## Checklist do Architect

- [x] Abordagem encaixa no padrão existente: pacote `importacao` + service de `pessoas`; sem
      handler novo (CLI)
- [x] Contrato definido antes de código (§Contrato de CLI; sem API HTTP)
- [x] Mudança de Firestore identificada: `importacaoControle` (backend-only), `importacoes` com
      id automático; sem rules nem índices
- [x] Auth + role antes de I/O: `PreencherContatoSeVazio` chama `requireCatalogo` antes de I/O. O
      importador segue com `carga.Autorizacao` como capacidade
- [x] Mutação com audit em batch/transação: reset (lote com delete + audit), contato (transação),
      pessoas (batch existente), trava + registro de execução (transação)
- [x] CORS não afetado
- [x] Plano de teste cobre unidade sem emulador + integração com `testsupport`
- [x] Smoke e2e decidido: não aplica (CLI)
- [x] Nenhum passo modifica vários arquivos não relacionados (ver `tasks.md`)
- [x] Paralelização e locks declarados
- [x] Frontend: não aplicável
- [x] pt-BR nas mensagens de erro (todas as recusas novas nomeiam o componente e o próximo passo)
- [x] Q-A decidida pela dona (opção B, §D5); ADs numerados a partir de AD-066
