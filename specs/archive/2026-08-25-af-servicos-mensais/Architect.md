# Architect: af-servicos-mensais

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em [tasks.md](tasks.md).
> Fase 1 em [Analyst.md](Analyst.md) + [Delta.md](Delta.md). Mordida **#10** do [ROADMAP](../ROADMAP.md), escopo **Complex**.

## Abordagem

### A1 — Estender o pacote `atendimento` em arquivos satélite; não criar pacote novo

Mesma conclusão (e mesma razão) da #9. Serviço mensal é do módulo AF: mesmo gate (`roles.atendimento`), mesma persona, e a regra central desta mordida — a inscrição só nasce de um agendamento `realizado` com voluntário efetivo — **lê agendamento** de dentro do próprio caminho de escrita. Um pacote `internal/servicosmensais` teria de importar `atendimento` para isso, enquanto `atendimento` teria de importar ele de volta para o gancho AGD-009 do `UpdateAgendamento`: **ciclo de import garantido**, não hipotético.

`service.go` do `atendimento` já tem ~37 KB, então nada disto entra nele: entra em arquivos satélite do mesmo pacote, precedente literal de `almoco` (`reserva_service.go`, `split_service.go`, `produto_service.go`, `fundo_caixa_service.go`, `pools_service.go` num pacote só) e da #9 (`prescricao_service.go`, `passe_service.go`, …). Os helpers já existentes (`requireAtendimento`, `pessoaIdentity`, `resolveVinculoChain`, `orfaoPlaceholder`, `rolesFromSnap`, a constante `torontoTimezone`) são reusados por estarem no mesmo pacote — zero duplicação nova. De fora do pacote vem `pessoas.ResolveChainSoft`, que é o helper de identidade dos dois caminhos de leitura desta mordida (A6b, §Semântica dos campos). `todayToronto()` **não** é reusável aqui — ver A7.

A **única** mudança em `service.go` é o gancho AGD-009 dentro do `UpdateAgendamento` (A9), que por definição não tem outro lugar onde morar.

### A2 — Duas coleções top-level; a inscrição **não** é subcoleção do mês

`servicosMensais/{id}` e `inscricoesServicoMensal/{autoId}`, ambas top-level.

A inscrição é consultada por **três** chaves independentes, e nenhuma delas é “o mês”:

| Consulta | Quem precisa |
|---|---|
| por `servicoMensalId` | lista de inscritos do mês (Q2) |
| por `appointmentId` | **o gancho AGD-009** — dentro da transação do `UpdateAgendamento` |
| por `pessoaId` | a ferramenta de mesclagem (A10) |

> **O campo chama-se `appointmentId`, em todos os lugares** (R1-B1). É o nome que
> BR-AF-SVC-010 usa, e é o nome que a spec irmã #9 **já gravou no mesmo pacote**
> (`atendimento/passes_types.go`: `Prescricao.AppointmentID`, `Passe.AppointmentID`,
> os dois com tag `json:"appointmentId"`). Uma versão anterior deste documento
> escrevia `agendamentoId` no modelo de dados e no contrato enquanto A2/A9 já
> diziam `appointmentId` — e uma consulta `Where("appointmentId", ...)` contra
> documentos gravados com `agendamentoId` devolve **vazio, sem erro**: o gancho
> AGD-009 nunca dispara e todo teste de caminho feliz continua verde. Divergir de
> letra aqui é a falha silenciosa mais barata de cometer desta mordida.

Se a inscrição fosse subcoleção de `servicosMensais`, as duas últimas virariam **collection-group queries**, e collection group exige `fieldOverrides` explícito em `firestore.indexes.json` — índice de escopo de grupo **não** é criado automaticamente (só o de escopo de coleção é). É exatamente a pegadinha que `reservas.pessoaId` já paga hoje, e é a classe de configuração que some sem sintoma até rodar em produção (o sabor da L-013: o índice que nunca foi instalado é indistinguível do que passou). Top-level, as três consultas são de **campo único** e o Firestore as indexa sozinho — zero entrada em `firestore.indexes.json`.

O contra-argumento seria localidade para cascata ao apagar o mês; apagar mês é não-objetivo declarado.

### A3 — ID determinístico `{tipo}_{periodo}` no `ServicoMensal` — unicidade estrutural, não consultada

**Esta é a decisão que faz SVC-016 funcionar sob concorrência**, e é padrão novo no repositório (todas as coleções de domínio usam `NewDoc()` hoje), então fica justificada aqui.

O documento do mês tem id derivado: `irradiacao_2026-09`, `aed_2026-09`.

O problema que resolve: Firestore **não tem constraint de unicidade**, e a defesa óbvia — consultar `(tipo, periodo)` dentro da transação e criar se vier vazio — **não fecha a corrida**. Transação do Firestore trava os documentos que a consulta **devolveu**; ela não trava a ausência deles. Duas transações concorrentes que consultam “existe irradiação de setembro?”, ambas recebem vazio, ambas criam — e nascem **dois** meses de setembro, cada um com o seu contador, cada um com metade das inscrições. Sem erro, sem log. Com auto-criação (SVC-005) isso deixa de ser hipótese de laboratório: são dois atendentes encaminhando para o mesmo mês novo na mesma noite de quarta-feira, que é literalmente o cenário de uso.

Com id determinístico, a corrida desaparece por construção:

- `tx.Get(ref)` num documento **inexistente** é uma leitura válida e entra no read set com a condição “não existe”. Se outra transação criar esse mesmo documento antes do commit, a precondição falha e o `RunTransaction` **repete** — e na repetição o `tx.Get` já encontra o mês, seguindo pelo ramo “existe”. Isto é a semântica documentada do Firestore para leitura de documento ausente, e é o que a consulta não oferece.
- Unicidade de (tipo, período) passa a ser **o caminho do documento**, não uma regra que alguém precisa lembrar de checar num caminho novo.
- O picker calcula o id de cada célula da janela **sem consultar** — a janela é aritmética de calendário, não uma query.

Restrições que o formato precisa respeitar, e respeita: `tipo` é de um conjunto fechado de dois valores em minúsculas sem separador (`irradiacao`, `aed` — sem acento, para não pôr diacrítico em path), `periodo` é `YYYY-MM`, o separador `_` não ocorre em nenhum dos dois, o id resultante não é `.`/`..`, não tem `/`, e fica muito abaixo de 1500 bytes. A validação de `tipo` e de `periodo` acontece **antes** de montar o id, então nunca se constrói um path a partir de entrada não validada.

`tipo` e `periodo` continuam **também** como campos do documento — o id é conveniência de escrita e trava de unicidade, não desculpa para o documento não se descrever sozinho (uma exportação do Firestore precisa fazer sentido sem parser de id).

**Os dois caminhos que criam mês usam `tx.Create`, nunca `tx.Set`** (R2-F7) — vale para a
criação manual (`CriarServicoMensal`) e para a auto-criação dentro de `CriarInscricao`.

A distinção nunca é acidental num id determinístico. `tx.Set` sobre `{tipo}_{periodo}` que
**já existe** sobrescreve o documento: `vagasRestantes` volta a `capacidade`, as inscrições
vivas ficam órfãs de contador, e o invariante `vagasRestantes = capacidade − inscrições`
morre **sem erro nenhum**. `tx.Create` falha alto (`AlreadyExists`) no mesmo cenário, e
esse erro vira o 409 de SVC-016.

O detalhe que faz isto importar: `tx.Set` é o hábito do pacote — é o que
`UpdateAgendamento` usa (~L1036), porque lá o documento sempre existe. Copiar o hábito para
cá é o erro natural. `tx.Create` com ref conhecido já tem precedente no repositório
(`almoco/produto_service.go` ~L76).

E é a **segunda linha de defesa de A3**: se a premissa de contenção do `tx.Get` ausente
(R1) não se sustentar no ambiente real, `tx.Create` ainda transforma o segundo setembro
num erro visível em vez de num sobrescrito silencioso. Escolher `Set` aqui seria apostar
tudo numa premissa que este documento declara não aceitar por raciocínio.

### A4 — `vagasRestantes` por leitura-modificação-escrita; **nunca** `firestore.Increment`

O contador é atualizado lendo o documento na transação, calculando o novo valor em Go e gravando o valor absoluto. **`firestore.Increment` é proibido neste caminho** e o comentário no código precisa dizer por quê, porque parece uma otimização óbvia e é uma regressão de correção:

1. **O hard cap do AED exige decidir a partir do valor lido.** “Rejeitar se `vagasRestantes == 0`” só é honesto se o valor lido for o que vai ser decrementado. `Increment` é uma escrita cega — ela nem lê.
2. **A leitura do mês é o que serializa as inscrições concorrentes.** Toda inscrição naquele mês lê e escreve o mesmo documento, então duas inscrições simultâneas colidem no write-set e uma repete. Essa serialização é o que fecha a corrida de **inscrição duplicada** (Q6): a segunda transação, ao repetir, enxerga a inscrição que a primeira acabou de criar. Trocar para `Increment` tornaria as transações não-conflitantes, a consulta de duplicata voltaria a ser um *phantom read*, e a duplicata que a Q6 recusa passaria a nascer em silêncio quando o atendente desse dois toques no botão.

Ou seja: a propriedade que o Analyst pediu (recusar duplicata) e a que o BR pediu (hard cap do AED) **dependem da mesma leitura**. Elas não são duas regras independentes que por acaso convivem.

### A5 — `inscritos` é derivado de `capacidade − vagasRestantes`; a lista vem de consulta

O invariante do Analyst (“`vagasRestantes` = capacidade − inscrições vivas”) é mantido por construção pelos quatro caminhos de escrita. Consequências:

- **SVC-004/014** (“reduzir abaixo do número de inscritos”) é decidido com **uma** leitura, sem contar documentos: `novaCapacidade < capacidade − vagasRestantes` → recusa, e a mensagem já sabe dizer o mínimo (`capacidade − vagasRestantes`).
- **Ajustar para o valor que já estava é no-op bem-sucedido, sem menção na auditoria** (R2-N3 — o Analyst tem o edge case e nem A5 nem o Passo 4 tinham contrapartida). Predicado `novaCapacidade == capacidade` avaliado sobre o valor lido, antes de qualquer escrita: devolve 200 com o mês inalterado e **não grava audit**. Mesmo predicado de "trocar o vínculo para a mesma Pessoa não menciona nada no audit" (AD-045), e mesma razão — auditoria de não-mudança é ruído que esconde a mudança real.
- A **lista de inscritos** (Q2) é uma consulta por `servicoMensalId`, servida por um endpoint próprio — não infla a resposta do picker, que é chamada a cada abertura e só precisa de contadores.
- Como a inscrição cancelada **deixa de existir** (Q3), “inscrições vivas” é só “inscrições”, sem filtro de estado (regra do Analyst).

### A6 — `tipo` e `periodo` denormalizados na inscrição

A inscrição guarda `servicoMensalId` **e** `tipo`/`periodo`. Denormalização deliberada, e segura porque **os dois são imutáveis**: mudar tipo ou período de um mês existente é não-objetivo declarado, e o id determinístico (A3) os congela de qualquer forma — um mês não consegue mudar de tipo sem mudar de documento.

O que ela compra: a lista de inscrições **de um agendamento** (que o detalhe do agendamento precisa exibir, e que o gancho AGD-009 já consulta) mostra “Irradiação — setembro/2026” sem uma leitura por inscrição. Sem isso seria N+1 no lugar mais quente da tela.

Identidade (`nome`/`telefone`) **não** entra nessa lista: essa é join vivo com o catálogo (Q1), nunca denormalizada. A diferença entre os dois casos é o que justifica cada escolha — `tipo`/`periodo` são imutáveis por regra, nome e telefone mudam e precisam herdar correção.

### A7 — A janela é função pura + uma consulta

`GET /atendimento/servicos-mensais` devolve a janela já montada. A parte difícil é aritmética de calendário e cabe numa **função pura testável sem emulador**:

- `periodoAtual(now, loc)` → `YYYY-MM` em `America/Toronto`.
- `janelaPeriodos(periodoAtual, ultimoTemInscricao bool)` → a lista de períodos: 3 fixos, mais 1 quando o predicado é verdadeiro.
- `montarJanela(periodos, reais []ServicoMensal, herdada map[tipo]int)` → as células (2 por período), cada uma real ou virtual. Minúsculo: nada disto sai do pacote (R2-N1).

O I/O é **uma** consulta: `Where("periodo", ">=", primeiroPeriodoDaJanela)` **e**
`Where("periodo", "<=", ultimoPeriodoPossivel)` — campo único nos dois lados, índice
automático, ainda uma consulta só. O teto existe porque sem ele a consulta devolve todo
mês futuro já criado, para sempre: um atendente que criou manualmente dezembro/2027
faria o picker ler e descartar aquele documento em toda abertura (R1-N2).
`ultimoPeriodoPossivel` é o **quarto** período (o extra de SVC-007), calculado pela mesma
aritmética pura — pedir 4 e usar 3 é mais barato que uma segunda consulta condicional.

Meses reais anteriores ao mês atual não entram na janela e não são lidos aqui — só a herança de capacidade (A8) olha para trás.

`periodoAtual` **não reusa `todayToronto()`** (R1-N1): aquele helper chama `time.Now()` por
dentro e não é injetável, e R6 exige instante por parâmetro. O que se reusa dele é a
constante de fuso (`torontoTimezone`, `service.go`), não a função.

**O mês extra de SVC-007** é decidido por período, não por tipo: o extra entra quando **qualquer um** dos dois serviços do último período já tem inscrição (`vagasRestantes < capacidade`). A janela é uma lista de períodos e o picker agrupa por período — esticá-la por tipo produziria uma janela com buraco (setembro para Irradiação, agosto para AED), que é justamente o que SVC-008/011 mandam evitar. Um período **virtual** nunca satisfaz o predicado (não tem inscrição), então a janela cresce no máximo uma vez, como o BR diz.

### A8 — Herança de capacidade: consulta por tipo, dentro da transação

A consulta é `Where("tipo","==",t).OrderBy("periodo", Desc).Limit(1)` → `capacidade` do documento, ou o padrão do tipo (Irradiação 3, AED 2) se não houver nenhum. “Mais recente” = maior `periodo` (Q7), que é ordenação lexicográfica sobre `YYYY-MM` — correta sem parse porque o formato é zero-padded e de largura fixa.

**A função devolve a `firestore.Query`; quem decide o modo de leitura é o chamador** (R1-W2).
Ela tem duas chamadoras com modos **incompatíveis**: a auto-criação lê **dentro** da
transação (`tx.Documents(q)`), o picker lê **fora** (`q.Documents(ctx)`). Uma assinatura
`capacidadeHerdada(tx, tipo)` só serve a primeira, e a segunda acabaria com uma consulta
duplicada escrita à mão — que é como as duas divergem depois.

O repositório já tem o padrão exato e o registrou como correção de rodada:
`pessoasmerge.classeReferencia.consulta` devolve só a `firestore.Query` porque *"Preview e
`medirResiduo` leem FORA de transação; a transação principal e `reconcileRound` leem
DENTRO — o descritor devolve só a query, quem decide o modo é o chamador via `lerClasses`"*.
Seguir literalmente:

- `queryCapacidadeHerdada(fs, tipo) firestore.Query` — pura, sem I/O, sem `tx`.
- `capacidadeDeSnaps(snaps, tipo) int` — pura: o `capacidade` do primeiro snap, ou o padrão do tipo se a lista vier vazia. Testável sem emulador.
- Cada chamadora executa a query no seu modo e passa os snaps para o puro.

Roda **dentro** da transação de auto-criação, não antes: a capacidade herdada é gravada na mesma operação atômica que a lê. Fora da transação, uma criação concorrente gravaria capacidade obtida de um estado já vencido.

Esta é a **única** consulta desta mordida que precisa de índice composto (`tipo` ASC + `periodo` DESC) — declarado em `firestore.indexes.json`, ver §Modelo de dados. O picker também a usa (fora de transação) para preencher a capacidade das células virtuais: uma vez por tipo, não por célula.

### A9 — O gancho AGD-009: onde entra no `UpdateAgendamento`, e em que ordem

O bloqueio vive no **bloco de leituras** da transação que já existe, depois do estado resultante estar calculado e antes de qualquer escrita. Três decisões de posicionamento, todas com consequência observável:

> **A janela é estreita e tem endereço** (R2-F2). "Depois do gate de trava" (o que este
> documento e o Passo 7 diziam antes) é condição **necessária e insuficiente**, e aplicá-la
> ao pé da letra reintroduz exatamente a falha silenciosa que R3.1 nomeia. Conferido no
> código em 2026-08-20:
>
> | Linha | O que acontece |
> |---|---|
> | ~857 | gate de trava (403) — o piso, A9.1 |
> | ~926-928 | `ag.Status` recebe o patch — **antes disto `saiuDeRealizado` compara `realizado` consigo mesmo** |
> | ~935-940 | `ag.ActualVolunteerPessoaID` recebe o patch |
> | ~957-963 | auto-clear de AGD-012 |
> | ~995-1010 | resolução do voluntário → **só aqui existe o canônico resultante** |
> | ~1014-1035 | bloco de slot/quarta-feira (contém um `tx.Documents`, ainda leitura) |
> | ~1036 | `tx.Set` — **a primeira escrita** |
>
> O gancho vai **logo após o `if err != nil { return err }` que fecha a resolução do
> voluntário (~1013) e antes do bloco de slot**. É a primeira posição onde os *dois*
> predicados são computáveis, e continua a ~23 linhas de qualquer escrita.
>
> Antes do bloco de slot, e não depois, de propósito: a recusa do gancho é sobre o
> **histórico** do registro (o operador não consegue mudá-la editando o corpo), enquanto o
> 409 de slot é sobre um campo que ele pode corrigir. Mandar a pessoa arrumar o slot de um
> PATCH que ia ser recusado de qualquer jeito é o pior dos dois erros de ordem.

1. **Depois do gate de trava (403), nunca antes.** Mesmo raciocínio já registrado em comentário no código para o bloco de vínculo da P10 (CriticReview R1-A2/S2): quem não pode editar o agendamento não deve descobrir, pela diferença entre 403 e 409, que aquele atendimento gerou encaminhamento. A trava responde primeiro.
2. **A consulta só roda quando algum dos dois campos protegidos muda.** `Where("appointmentId","==",id)` é uma leitura a mais em toda edição de agendamento se rodar incondicionalmente — e a maioria das edições não toca status nem voluntário. O predicado é calculado sobre valores já em memória, então a consulta é feita só quando pode importar.
3. **Os valores originais são capturados logo após o `snapToAgendamento`**, antes de o patch mutar `ag` em memória. O código existente muta a struct no lugar; sem capturar antes, “saiu de `realizado`” compara o valor novo com ele mesmo e o gancho nunca dispara — falha silenciosa que nenhum teste de caminho feliz pega.

Os dois predicados:

- `saiuDeRealizado` := `statusOriginal == "realizado"` **e** `ag.Status != "realizado"`.
- `mexeuNoVoluntario` := **`actualPresent`** **e** o id canônico resultante ≠ o id canônico original.

**O segundo é escopado a `actualPresent`, NUNCA a `actualSetExplicito`** (R2-F1). Uma versão
anterior deste documento dizia `actualSetExplicito`, e isso **deixava a remoção passar** —
contradizendo diretamente a Q4 do Analyst, que é decisão da dona e diz "trocar **ou
remover**".

O furo, conferido no código: `actualSetExplicito` (~L794) exige valor **não-vazio**
(`actualPresent && actualValue != nil && TrimSpace != ""`). Um PATCH
`{"actualVolunteerPessoaId": null}` com o status continuando `realizado` percorre: ~L935
zera o campo; ~L957 não dispara (o campo já é `""` *e* o status ainda é `realizado`);
`actualSetExplicito` é `false`, logo o predicado antigo é `false`; e `saiuDeRealizado`
também é `false`, porque ninguém mexeu no status. **Nenhuma das duas guardas fecha** — a
inscrição sobrevive apontando para um agendamento cuja procedência de SVC-009 não aponta
mais para ninguém, que é precisamente o estado que a Q4 existe para impedir.

`actualPresent` fecha o furo **sem** perder nada do que R3.2 protegia, porque a cura de
carona roda no ramo `actualPresent == false` (~L1001, o `else` do campo não tocado pelo
patch) — ela nunca tem `actualPresent` verdadeiro, então nunca é lida como mexida da
operadora. Os quatro casos, verificados um a um:

| PATCH | `actualPresent` | canônico resultante vs original | Gancho |
|---|---|---|---|
| remove (`null`/`""`) | ✅ | `""` ≠ `X` | **dispara** ✅ (era o furo) |
| troca para outra Pessoa | ✅ | `Y` ≠ `X` | **dispara** ✅ |
| troca para a **mesma** Pessoa | ✅ | `X` == `X` | não dispara ✅ (no-op, AD-045) |
| campo ausente + cura de carona | ❌ | — | não dispara ✅ (R3.2 preservado) |

Comparar **canônico contra canônico** continua sendo o que faz “trocar para a mesma Pessoa”
ser no-op bem-sucedido, e é o que separa a consolidação de identidade de uma troca real.

Uma consulta serve os dois predicados (é a mesma pergunta: “este agendamento tem inscrição?”), então roda no máximo uma vez. Existindo inscrição, o erro é 409 com **uma** mensagem para os dois casos, exportada como constante — a mesma disciplina de string única que o eval da P10 cobrou (`MsgPessoaDuplicadaNoEvento`), aqui porque o e2e e o Vitest vão ancorar nela.

Nada é gravado na recusa: retornar erro de dentro da closure do `RunTransaction` aborta a transação inteira, então o agendamento e o audit não saem — que é o comportamento que o Analyst pediu.

### A10 — Mesclagem: **uma** entrada na tabela de descritores

`pessoasmerge` foi desenhado para isto (comentário do `classeReferencia`: “acrescentar uma classe nova é acrescentar uma ENTRADA em `classesUniformes` — nunca tocar os OITO lugares que a tabela dirige”). A inscrição é a classe mais simples possível — coleção top-level, campo `pessoaId`, sem consolidação — então cabe inteira no descritor, ao lado de `agendamento(s)`:

```
nome: "inscrição(ões) em serviço mensal", campo: "pessoaId",
consulta: Collection(atendimento.CollectionInscricoes).Where("pessoaId","==",duplicateID)
contador: &r.InscricoesServicoMensal
```

Mais um campo em `Referencias`. Nenhuma vaga é recalculada pela mesclagem: re-apontar `pessoaId` não muda quantas inscrições existem nem em que mês (edge case do Analyst).

`atendimento.CollectionInscricoes` precisa ser **exportada**, pelo mesmo motivo que `atendimento.Collection` já é (import uma via, `pessoasmerge` → `atendimento`, sem ciclo).

**`merge.go` NÃO é tocado** (R1-W1). Uma versão anterior deste documento listava
`contarOperacoes`/`contarOperacoesRodada` como "passam a contar a classe nova" — o
oposto do que o código diz. O doc-comment de `contarOperacoes` é explícito:

> *"Arity NÃO nomeia classes (R3-B1, lugar 8 do Round 3): a versão anterior desta função
> tinha um parâmetro por classe, e uma classe nova simplesmente não entraria no total,
> subestimando o teto silenciosamente. Contar DOCUMENTOS em vez de campos nomeados é o
> que torna esta assinatura estável quando `classesUniformes` cresce."*

`documentosDistintos` já vem do plano de `planejarReapontamento`, que itera a tabela;
`Referencias.somar` e `fraseClasses` também iteram a tabela. Acrescentar um parâmetro
seria **desfazer** a correção que uma rodada anterior de harden pagou para existir.

Logo, a mordida inteira em `pessoasmerge` são **dois** arquivos: o campo em
`Referencias` (`types.go`) e a entrada na tabela (`service.go`). O passo que era edição
de `merge.go` vira **verificação**: confirmar que a classe nova entra no teto de 500 e
nas frases de auditoria **sem** mudança de assinatura. Se não entrar, o problema é a
entrada na tabela, não a aritmética.

### A11 — Nomes novos são conferidos contra o pacote inteiro

Herdando a correção R1-B3 da #9: arquivos satélite dividem o namespace de `atendimento`, e `Collection` já está tomada por `agendamentos`. Daí `CollectionServicos` e `CollectionInscricoes`, e nunca um tipo com o mesmo nome de um método de service (`ServicoMensal` o tipo; `ListarServicosMensais`/`CriarServicoMensal` os métodos — não `ServicoMensal` como método).

### A12 — Frontend: uma rota nova, um picker, e o card do hub

- **`/atendimento/servicos-mensais`** — a área de administração: os meses da janela em diante, criar mês, ajustar capacidade, ver a lista de inscritos, cancelar inscrição. Guard de rota igual ao resto do módulo (`roles.atendimento` presente); as **ações de escrita** aparecem só para `atendente`, com a API como autoridade (defesa em profundidade, AD-006).
  - **Sem guard próprio na página** (R2-N2): `(app)/atendimento/+layout.svelte` já guarda `roles.atendimento` para todo o módulo, e nenhuma página irmã repete o guard. Acrescentar um aqui seria divergir do padrão da rota — a defesa em profundidade que esta tela precisa é sobre as **ações de escrita** (esconder o que não é `atendente`), não sobre o acesso à rota. Se o layout for tocado, o `if (browser)` no `goto()` continua obrigatório lá (AD-005).
  - **Célula virtual não oferece “ver inscritos” nem “ajustar capacidade”** (R1-W3). As duas rotas são chaveadas por `{id}`, e `ServicoMensalCelula.id` é `""` quando `virtual` — não há documento. A única ação de uma célula virtual na tela de administração é **criar o mês** (`POST /servicos-mensais`), que é o caminho manual e já existe. O backend continua devolvendo 404 se alguém chamar `{id}` inexistente, mas a UI não deve produzir essa chamada. Nota: isto vale **só** para a administração — no **picker** a paridade virtual/real de SVC-008/011 é absoluta, porque lá a ação é `POST /inscricoes`, que é chaveada por `(tipo, periodo)` e não por id (é exatamente para isso que a §"A inscrição é criada por (tipo, periodo)" existe).
- **Picker de encaminhamento** — componente aberto a partir de um agendamento `realizado` com voluntário efetivo, em `/atendimento/agendamentos`. Os dois tipos agrupados por período, célula virtual idêntica à real, `[+]` na Irradiação em excesso, “LOTADO” sem ação no AED esgotado.
- **Card “Serviços mensais” do hub** deixa de ser `disabled` e ganha `href`.
- Leitura por `apiFetch` + refetch pós-mutação (Q10) — sem `onSnapshot`, sem store nova. Nada em `firestore.rules`, porque o SPA não lê estas coleções direto.

### A13 — Coordenação com a #9, que está em execução no mesmo pacote

Não há conflito de regra (o Analyst fechou isso), mas há **arquivos disputados**, e o plano precisa dizer onde. A #9 toca, e esta mordida também: `atendimento/handler.go` (as duas montam rotas no mesmo `Router()`), `pessoasmerge/{types,service,merge}.go` (as duas acrescentam classes — a #9 leva `Referencias` de 7 para 9, esta leva para 10), `atendimento/+page.svelte` do hub (a #9 liga o card “Passes”, esta liga “Serviços mensais”), `agendamentos/+page.svelte` (as duas acrescentam ação ao agendamento realizado) e `frontend/src/lib/{types,api}.ts`.

Consequência para a execução, não para o design: esses arquivos são **pontos de merge**, não de reescrita. Quem chegar depois acrescenta ao que encontrar em vez de assumir a forma que este documento descreve — em particular a contagem de campos de `Referencias`, que este plano cita como “10” assumindo a #9 já integrada. Está registrado em §Riscos.

## Contrato de API

Tudo sob `/api/v1/atendimento`, no mesmo `r.Group` com `pessoas.RequirePrincipal()` que as rotas de agendamento já usam. “Papel mínimo” abaixo é o gate do service, checado **antes de qualquer I/O** (backend-go.md §5).

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|---|---|---|---|---|---|
| `GET` | `/servicos-mensais` | — | `{ periodos: [ { periodo, celulas: [ServicoMensalCelula×2] } ] }` | Bearer | `roles.atendimento` presente |
| `POST` | `/servicos-mensais` | `{ tipo, periodo, capacidade }` | `ServicoMensal` (201) | Bearer | `roles.atendimento == "atendente"` |
| `PATCH` | `/servicos-mensais/{id}` | `{ capacidade }` | `ServicoMensal` (200) | Bearer | `roles.atendimento == "atendente"` |
| `GET` | `/servicos-mensais/{id}/inscricoes` | — | `[InscricaoView]` | Bearer | `roles.atendimento` presente |
| `POST` | `/inscricoes` | `{ appointmentId, tipo, periodo }` | `InscricaoView` (201) | Bearer | `roles.atendimento == "atendente"` **+** voluntário efetivo daquele agendamento |
| `DELETE` | `/inscricoes/{id}` | — | 204 | Bearer | `roles.atendimento == "atendente"` |
| `GET` | `/agendamentos/{id}/inscricoes` | — | `[InscricaoView]` | Bearer | `roles.atendimento` presente |

### A inscrição é criada por `(tipo, periodo)`, não por `servicoMensalId`

É a consequência prática do id determinístico (A3), e é o que torna o mês virtual implementável sem um segundo endpoint: **a célula que o atendente toca no picker pode não ter documento nenhum por trás**. Se o corpo exigisse `servicoMensalId`, o cliente teria de decidir entre “inscrever” e “criar mês e inscrever” — decisão de regra de negócio vazando para o SPA, e um caminho de duas chamadas que SVC-005 proíbe (tem de ser uma transação só).

Com `(tipo, periodo)` o servidor deriva o ref sozinho, e o ramo “existe / não existe” é interno à transação. O cliente manda a mesma coisa nos dois casos e não sabe a diferença — que é literalmente o que SVC-008/011 pedem da UI.

### Semântica dos campos e códigos de status

`ServicoMensalCelula` (item do picker e da lista de administração): `{ id, tipo, periodo, capacidade, vagasRestantes, inscritos, virtual, lotado, excedido }`.

- `id` é `""` quando `virtual` — não há documento. Os três derivados (`inscritos`, `lotado`, `excedido`) são calculados no backend, não na UI: são regra de negócio (SVC-002/003), e duplicá-los em TypeScript é como uma política de limite passa a divergir entre as duas pontas sem nada ficar vermelho.
- `lotado` só é verdadeiro para AED (`vagasRestantes <= 0`); `excedido` só para Irradiação (`vagasRestantes < 0`) e é o que acende o `[+]`.

`InscricaoView`: `{ id, servicoMensalId, tipo, periodo, pessoaId, nome, telefone, appointmentId, createdAt, createdBy }`. `nome`/`telefone` são **join vivo** com `pessoas/{pessoaId}` no momento da resposta (Q1) — nunca lidos do documento da inscrição, que não os tem.

**A identidade resolve a CADEIA de mesclagem, nunca cai direto no placeholder** (R1-B3).
Uma versão anterior deste documento dizia "`orfaoPlaceholder` para tombstone/ausente", o
que contradiz o Analyst: *"quando a Pessoa vinculada a uma inscrição foi absorvida por
uma mesclagem, o sistema deve exibir a identidade da Pessoa que a absorveu"*. Tombstone e
ausência não são o mesmo caso: a cadeia é atravessada até o registro vivo, e só se degrada
para `orfaoPlaceholder` quando o id é vazio, o elo foi apagado ou a cadeia estourou.

**Qual helper, em qual caminho** (R2-F4 — corrige a atribuição que a Round 1 tinha feito):

| Caminho | Helper | Por quê |
|---|---|---|
| `ListarInscritosDoServico` (roster do mês) | **`pessoas.ResolveChainBatch`** | é **listagem** — N inscrições |
| `ListarInscricoesDoAgendamento` | **`pessoas.ResolveChainBatch`** | idem |
| `CriarInscricao` (resolver o `pessoaId` a gravar, A6b) | **`pessoas.ResolveChainSoft`** | documento **único**, e dentro da tx |

`ResolveChainSoft` numa listagem é **N+1** e contraria a convenção do módulo. Toda listagem
do repositório usa a forma em lote — `ListAgendamentos` (`atendimento/service.go` ~L658),
`ListReservas` (`almoco/reserva_service.go` ~L880), `ListMembros` (`membros/service.go`
~L463), `listCheckin` (`atendimento/checkin_service.go` ~L276) — e o doc-comment de
`ResolveChainBatch` nomeia essas listagens como a razão de ele existir ("resolve por
RODADAS — uma leitura em lote por nível de cadeia"). A Round 1 escreveu que "é literalmente
o que `ListAgendamentos` já faz": a conclusão (atravessar a cadeia) estava certa, a citação
estava errada — lá é **Batch**; `Soft` é o caminho de **documento único** do
`UpdateAgendamento`.

| Situação | Código | Mensagem (pt-BR, no `{"error": ...}` de sempre) |
|---|---|---|
| Sem `roles.atendimento` | 403 | `acesso negado` |
| Escrita sem ser `atendente` | 403 | `apenas atendente pode <ação>` |
| Inscrever sem ser o voluntário efetivo | 403 | mensagem única, ver §Riscos |
| Agendamento não `realizado` / sem voluntário efetivo | 409 | encaminhamento só a partir de atendimento realizado |
| `tipo` fora do conjunto, `periodo` malformado, capacidade ≤ 0 | 400 | específica por campo |
| Período passado na criação manual (Q8) | 400 | específica |
| Mês/inscrição/agendamento inexistente | 404 | `<entidade> não encontrado(a)` |
| `(tipo, periodo)` já existe na criação manual | 409 | já existe serviço deste tipo neste período |
| AED sem vaga (SVC-003) | 409 | mensagem de lotação |
| Inscrição duplicada da mesma pessoa (Q6) | 409 | específica |
| Capacidade abaixo dos inscritos (SVC-004) | 409 | informa o mínimo aceitável |
| **Gancho AGD-009** (status ou voluntário efetivo) | 409 | **constante exportada única**, ver A9 |

Uma precedência que já existe e não muda (R2-N4): um PATCH que seta o voluntário
explicitamente **e** tira o registro de `realizado` leva o **400** pré-existente
(`"voluntário efetivo só pode ser registrado em atendimento realizado"`, ~L959) antes de
chegar ao 409 do gancho, porque aquela guarda roda no bloco de estado resultante, acima da
posição do gancho. Está certo assim — o corpo é incoerente consigo mesmo, e apontar o campo
é mais útil que explicar a inscrição. O Analyst não cobre o caso; fica registrado aqui para
o teste do Passo 11 asserir o 400 e não estranhar a ausência do 409.

409 (e não 400) para o grupo de baixo é deliberado e segue o precedente do módulo: são conflitos com o **estado atual** do recurso, não corpos malformados — a UI trata os dois de forma diferente (400 aponta campo, 409 explica situação e oferece a saída).

## Modelo de dados Firestore

Duas coleções novas, ambas top-level (A2). Nenhuma coleção existente muda de shape.

### `servicosMensais/{tipo}_{periodo}`

Id determinístico (A3), ex.: `irradiacao_2026-09`.

| Campo | Tipo | Notas |
|---|---|---|
| `tipo` | string | `"irradiacao"` \| `"aed"` — conjunto fechado, sem acento (entra no id) |
| `periodo` | string | `YYYY-MM`, zero-padded (ordenação lexicográfica = cronológica) |
| `capacidade` | int | > 0 sempre |
| `vagasRestantes` | int | pode ser **negativo** em Irradiação (soft cap, SVC-002); nunca negativo em AED |
| `createdAt` / `updatedAt` | timestamp | |
| `createdBy` | string | `pr.PessoaID` (AD-041), nunca uid |
| `criadoAutomaticamente` | bool | `true` quando nasceu de uma inscrição (SVC-005). Não é regra de negócio — é rastro para a auditoria e para responder “de onde veio este mês com esta capacidade?” |

Não persistidos, derivados na resposta: `inscritos`, `lotado`, `excedido`, `virtual`.

### `inscricoesServicoMensal/{autoId}`

Id automático — o determinístico seria enganoso aqui, porque `pessoaId` **muda** quando a mesclagem re-aponta, e um id que codifica a chave de unicidade ficaria mentindo depois da primeira mesclagem (é o edge case em que duas inscrições da mesma pessoa canônica passam a conviver legitimamente).

| Campo | Tipo | Notas |
|---|---|---|
| `servicoMensalId` | string | ref ao mês |
| `tipo` / `periodo` | string | denormalizados (A6) — imutáveis por regra |
| `pessoaId` | string | herdado do agendamento, **já resolvido para a canônica** (A6b); **re-apontado pela mesclagem** (A10) |
| `appointmentId` | string | sempre preenchido nesta mordida (Q5). Nome fixado em A2 — nunca `agendamentoId` |
| `createdAt` | timestamp | |
| `createdBy` | string | `pr.PessoaID` — é o voluntário efetivo, por SVC-009 |
| `updatedAt` | timestamp | nasce igual a `createdAt`; **só a mesclagem o move** — ver abaixo |

Nunca persistidos: `nome`, `telefone` (join vivo, Q1).

> **`updatedAt` não é campo morto — sem ele a inscrição não cabe em `classesUniformes`** (R1-B2).
> A inscrição nunca é editada in-place (não há edição de inscrição — não-objetivo declarado),
> então o campo parece supérfluo. Não é: `pessoasmerge/service.go` (~L317) acrescenta
> `firestore.Update{Path: "updatedAt", Value: now}` a **todo** documento re-apontado por
> uma classe uniforme, e é justamente a **ausência** de `updatedAt` que manteve `logins`
> fora do descritor (R1-W2 da `catalogo-pessoas-consistencia`, registrada no doc-comment
> de `classeReferencia`). A #9 acrescentou `Passe.UpdatedAt` pelo mesmo motivo, com uma
> nota "NÃO REMOVER" que vale igual aqui: sem o campo declarado no tipo Go, o `tx.Update`
> cria um campo fantasma que nenhuma leitura enxerga, e a quebra só aparece meses depois
> na varredura de reconciliação, sem nada vermelho.

### A6b — `pessoaId` é gravado **canônico**, nunca cru do agendamento

O `pessoaId` persistido no agendamento **pode ser um tombstone**: a "cura de carona"
(F2/A4 da `catalogo-pessoas-consistencia`) só regrava o campo para a canônica quando
alguém faz um PATCH naquele agendamento. Um agendamento que não foi tocado desde a
mesclagem continua guardando o id absorvido.

Se `CriarInscricao` copiar o valor cru, a recusa de duplicata da **Q6 fura em silêncio**:
uma inscrição gravada com o id absorvido e outra com o canônico não colidem na consulta
`(servicoMensalId, pessoaId)`, e a mesma pessoa queima duas vagas — em AED, tirando a
vaga de alguém. Nada fica vermelho.

Portanto: `CriarInscricao` resolve a cadeia com `pessoas.ResolveChainSoft` **dentro da
transação** (leitura, logo antes de qualquer escrita — R4) e persiste o id canônico; a
consulta de duplicata compara **canônico contra canônico**. Mesmo predicado que o gate
de trava do `UpdateAgendamento` já usa para o voluntário efetivo, e mesma razão.

Soft e não hard: uma cadeia irrecuperável degrada para o id gravado (a inscrição nasce
com o vínculo que o agendamento tem), nunca transforma o encaminhamento num erro — a
identidade cai no placeholder na leitura, que é o comportamento que o Analyst pede.

### Índices

Uma única entrada nova em `firestore.indexes.json`:

```json
{
  "collectionGroup": "servicosMensais",
  "queryScope": "COLLECTION",
  "fields": [
    { "fieldPath": "tipo", "order": "ASCENDING" },
    { "fieldPath": "periodo", "order": "DESCENDING" }
  ]
}
```

Serve **só** a herança de capacidade (A8). Auditoria **consulta por consulta** de tudo que esta mordida executa — nenhuma outra entrada é necessária (R2-F6):

| Consulta | Onde | Precisa de índice composto? |
|---|---|---|
| `Where("tipo","==") + OrderBy("periodo", Desc) + Limit(1)` | herança de capacidade (A8) | **Sim** — igualdade + `OrderBy` em campo diferente. É a entrada declarada abaixo |
| `Where("periodo",">=") + Where("periodo","<=")` | janela do picker (A7) | Não — range nos dois lados do **mesmo** campo, índice de campo único |
| `Where("servicoMensalId","==")` | roster do mês | Não — campo único |
| `Where("appointmentId","==")` | **gancho AGD-009** e roster do agendamento | Não — campo único |
| `Where("pessoaId","==")` | mesclagem (A10) | Não — campo único |
| `Where("servicoMensalId","==") + Where("pessoaId","==")` | **recusa de duplicata (Q6)** | Não — dois filtros de **igualdade**, servidos por *index merging* dos dois índices de campo único |

> ⚠️ A linha da duplicata é a frágil (R2-F6). Ela só dispensa índice composto enquanto for
> **igualdade pura e sem ordenação**. Acrescentar um `OrderBy` a ela — ou a qualquer um dos
> dois endpoints de roster, que hoje não definem ordenação nenhuma — passa a exigir índice
> composto, e a falta dele **passa no emulador e quebra em produção** (L-013). Se a lista de
> inscritos precisar de ordem estável, ordenar **em Go** sobre o resultado (são dezenas por
> mês, Analyst §não-objetivos) em vez de acrescentar `OrderBy` à consulta.

É a economia que A2 comprou ao manter a inscrição top-level: subcoleção teria exigido `fieldOverrides` de `COLLECTION_GROUP` para `appointmentId` e `pessoaId`, do jeito que `reservas.pessoaId` já precisa hoje.

> ⚠️ O índice composto precisa estar deployado **antes** da primeira auto-criação em ambiente real, senão a consulta de herança falha e a inscrição inteira aborta (a herança roda dentro da transação). No emulador o índice é ignorado, então **o teste local passa e o ambiente real quebra** — exatamente a assimetria da L-013. O passo de índice vem antes de tudo em [tasks.md](tasks.md), e o deploy de índices já é parte do `deploy.yaml` (`firestore:rules,firestore:indexes`).

### `firestore.rules`

**Sem mudança.** O SPA não lê nem escreve estas coleções direto — leitura por `apiFetch`, escrita pelo Admin SDK via backend (Q12, firebase.md §3). O default deny-all é o comportamento correto e desejado para as duas coleções novas.

### `entityType` do audit — constantes, não literais

`entityTypeServicoMensal = "servicoMensal"` e `entityTypeInscricao = "inscricaoServicoMensal"`,
em `servicos_types.go` (R1-W5). Não exportadas — só o próprio pacote as usa.

Hoje o pacote `atendimento` escreve `"agendamento"` como literal, porque aparece num
lugar só. Estas duas aparecem nos **quatro** caminhos de escrita (criar mês, ajustar
capacidade, inscrever, cancelar) espalhados por dois arquivos de service, e divergir de
letra entre eles cria discriminador quebrado na tela de auditoria sem nada quebrar no
build. É exatamente o raciocínio que a #9 já registrou ao criar
`entityTypePrescricao`/`entityTypePasse` — mesmo pacote, mesma rodada, mesma regra.

### `docs/design.md` já descreve estas entidades — e diverge em cinco pontos

Os blocos existem desde o desenho original e precisam ser **reescritos**, não completados
(R1-W4). O que está lá hoje vs. o que este plano decide:

| `docs/design.md` hoje | Este plano | Por quê |
|---|---|---|
| `tipo: irradiacao \| **AED**` (maiúsculo) | `"irradiacao"` \| `"aed"` | o valor entra no **id do documento** (A3); maiúsculo tornaria o id sensível a caixa e quebraria o cálculo do id pelo picker |
| `InscricaoServicoMensal.servicoId` | `servicoMensalId` | nome usado por A2/A6 e pela consulta do roster |
| `attendeeName: string` + `phone: string` **persistidos** | **não existem** | Q1/AD-044/AD-046 — identidade é join vivo, nunca cópia. É a dívida de migração que a P11 acabou de pagar no Almoço |
| `inscritoPorUid` | `createdBy` = `pr.PessoaID` | AD-041: autoria é por Pessoa, nunca por uid de login |
| `appointmentId: string \| null` | `appointmentId`, sempre preenchido | Q5 — a opcionalidade é tolerância de modelo, não caminho de UI, e o gancho AGD-009 depende da referência existir |

`ServicoMensal` no design.md também não menciona `updatedAt`, `createdBy` nem
`criadoAutomaticamente` — os três entram.

**E há uma sexta divergência, fora dos dois blocos de modelo** (R2-F5): a decisão **D21**
(`docs/design.md` §"ServicoMensal — criação otimista por demanda") descreve a janela de um
jeito que este plano contradiz em três pontos, e o Passo 22 não a alcançava:

| D21 hoje | Este plano | Onde |
|---|---|---|
| `GET /servicos-mensais?tipo=...` — janela **por tipo** | uma janela **unificada**, os dois tipos agrupados por período | §Contrato de API, SVC-011 |
| "todos os meses reais com `periodo ≥ mês atual`" | `>=` **e** `<=` do quarto período — sem teto a consulta devolve todo mês futuro já criado | A7 (R1-N2) |
| mês extra decidido **por tipo** | mês extra decidido **por período** (entra quando qualquer um dos dois serviços do último período já tem inscrição) | A7 — esticar por tipo produz janela com buraco, que é o que SVC-008/011 mandam evitar |

D21 também repete `AED = 2` em maiúsculo, mesmo conserto de caixa do bloco de modelo.

## Smoke end-to-end (Playwright)

**Aplica? Sim** — rota nova em `src/routes/(app)/`, guard novo, mudança de navegação do hub e um fluxo de mutação multi-passo que `unit + svelte-check + build` não exercitam (L-001, AD-023).

### Matriz de acesso por role

Rota nova: `/atendimento/servicos-mensais`. Roles já semeados em `frontend/e2e/users.ts` — **reusa seed existente**, nenhum role novo.

| Role | `roles` semeados | `/atendimento/servicos-mensais` | Ações de escrita visíveis |
|---|---|---|---|
| `sem-role` | `{}` | redireciona (tela de espera) | — |
| `almoco` | `{ almoco: "voluntario" }` | redireciona (sem `roles.atendimento`) | — |
| `atendimento` | `{ atendimento: "voluntario" }` | **acessa** | **não** — lê meses e inscritos, sem criar/ajustar/cancelar |
| `atendente` | `{ atendimento: "atendente" }` | **acessa** | sim |

A linha `atendimento` é a que mais paga: ela prova os **dois níveis de gate** que o Analyst separou (ler é do módulo, escrever é do atendente) — o erro fácil aqui é colapsar os dois num guard só, e um smoke que só testasse `sem-role` × `atendente` passaria com o bug dentro.

### Happy-paths críticos

Dois fluxos, os dois com asserção sobre **estado persistido**, não sobre aviso transitório (o snackbar tem auto-close de 5s e já produziu falha por relógio em CI):

1. **Encaminhar para um mês que ainda não existe → aparece na lista de inscritos.** Como `atendente`, a partir de um agendamento `realizado` cujo `actualVolunteerPessoaId` é a própria: abrir o picker, escolher uma célula **virtual** de Irradiação, confirmar; então ir a `/atendimento/servicos-mensais` e asserir que o mês passou a existir **e** que a pessoa está na lista de inscritos. Cobre de uma vez a auto-criação (SVC-005), a herança de capacidade (SVC-006), a transação única e a paridade virtual/real (SVC-008).
2. **O gancho AGD-009 bloqueando.** Com a inscrição do fluxo 1 viva, tentar mudar o status daquele agendamento de `realizado` para outro: asserir a mensagem de recusa **e** que o status continua `realizado` após recarregar. A segunda metade é o que separa “a UI mostrou um erro” de “a API recusou de verdade”.

O caso negativo de procedência (inscrever num agendamento de **outra** atendente) fica no **integration test em Go**, não no e2e: exigiria semear uma segunda atendente só para isso, e a regra é de backend puro — o e2e não acrescenta confiança que o teste de Go não dê mais barato.

### Idempotência

O arquivo limpa `servicosMensais` e `inscricoesServicoMensal` no emulador antes de cada run, pelo padrão REST com `Authorization: Bearer owner` já usado por `frontend/e2e/global-setup.ts` — sem isso o segundo run colide em 409 (duplicata de `(tipo, periodo)` e de inscrição). O agendamento `realizado` de origem também é semeado pelo arquivo, não reaproveitado de outro teste: `retries: 0` e sessão de emulador compartilhada significam que estado deixado por outro arquivo é dependência oculta.

## Arquivos a criar

| Arquivo | Propósito |
|---|---|
| `backend/internal/atendimento/servicos_types.go` | `ServicoMensal`, `ServicoMensalCelula`, `PeriodoJanela`, `InscricaoServicoMensal`, `InscricaoView` e os payloads; constantes `CollectionServicos`/`CollectionInscricoes`, os dois tipos, os defaults de capacidade e a mensagem única do gancho |
| `backend/internal/atendimento/servico_service.go` | `ListarJanela`, `CriarServicoMensal`, `AjustarCapacidade`, `ListarInscritosDoServico` + os puros: `periodoAtual`, `janelaPeriodos`, `montarJanela`, `validarPeriodo`, `docIDServico`, `capacidadeDeSnaps` — mais `queryCapacidadeHerdada`, que devolve `firestore.Query` sem executar (A8/R1-W2). **Não** existe `capacidadeHerdada`: o nome foi dividido em dois por R1-W2 e sobreviveu por engano nesta tabela até R2-N1. Nomes não-exportados em minúscula (`montarJanela`, não `MontarJanela`) — nada disto sai do pacote |
| `backend/internal/atendimento/inscricao_service.go` | `CriarInscricao` (a transação de auto-criação + hard/soft cap + duplicata), `CancelarInscricao`, `ListarInscricoesDoAgendamento` |
| `backend/internal/atendimento/servicos_handler.go` | As sete rotas novas — camada fina, sem regra |
| `backend/internal/atendimento/servico_service_test.go` | Unit sem emulador: gates de papel (`nil` client), validação de tipo/período/capacidade, e os puros de janela e de id determinístico |
| `backend/internal/atendimento/inscricao_service_test.go` | Unit sem emulador: gate de papel, discriminadores de payload, predicados de lotação/excesso |
| `backend/internal/atendimento/servicos_integration_test.go` | Integração: auto-criação na mesma tx, herança de capacidade, hard cap do AED, soft cap negativo da Irradiação, duplicata, cancelamento devolvendo vaga, ajuste de capacidade nos dois sentidos, unicidade sob concorrência |
| `backend/internal/atendimento/gancho_agd009_integration_test.go` | Integração do gancho: bloqueio por status, bloqueio por troca de voluntário efetivo, liberação após cancelar, e os três casos que **não** bloqueiam (patch de outro campo, troca para a mesma Pessoa, cura de carona pós-mesclagem) |
| `backend/internal/pessoasmerge/servicos_integration_test.go` | Integração da classe nova: inscrições contadas no preview, re-apontadas na transação, cobertas pela varredura de resíduo |
| `frontend/src/routes/(app)/atendimento/servicos-mensais/+page.svelte` | Área de administração: janela de meses, criar, ajustar capacidade, lista de inscritos, cancelar |
| `frontend/src/lib/components/atendimento/ServicoMensalPicker.svelte` | Picker de encaminhamento — dois tipos agrupados por período, `[+]`, `LOTADO` |
| `frontend/src/lib/components/atendimento/ServicoMensalPicker.test.ts` | Vitest do picker: paridade virtual/real, ação ausente no AED lotado, indicador de excesso |
| `frontend/src/lib/servicosMensais.ts` | Helpers puros de apresentação: rótulo de tipo, formatação de período (`2026-09` → `setembro/2026`), texto de vagas |
| `frontend/src/lib/servicosMensais.test.ts` | Vitest dos helpers puros |
| `frontend/e2e/servicos-mensais.test.ts` | Smoke: matriz de acesso por role + os dois happy-paths |

## Arquivos a modificar

| Arquivo | Mudança |
|---|---|
| `backend/internal/atendimento/service.go` | **Só o gancho AGD-009** dentro do `UpdateAgendamento` (A9): captura dos valores originais logo após `snapToAgendamento`, os dois predicados, a consulta condicional e o 409. Nenhuma outra lógica |
| `backend/internal/atendimento/handler.go` | Montar as sete rotas novas no `Router()` existente, dentro do mesmo `r.Group` com `RequirePrincipal` |
| `backend/internal/pessoasmerge/types.go` | `Referencias` ganha `inscricoesServicoMensal` |
| `backend/internal/pessoasmerge/service.go` | **Uma entrada** em `classesUniformes` (A10) |
| `firestore.indexes.json` | O índice composto `tipo` ASC + `periodo` DESC |
| `frontend/src/routes/(app)/atendimento/+page.svelte` | Card “Serviços mensais” perde `disabled`, ganha `href` |
| `frontend/src/routes/(app)/atendimento/agendamentos/+page.svelte` | Ação “Encaminhar para serviço mensal” no agendamento `realizado` com voluntário efetivo + lista das inscrições daquele agendamento com cancelar |
| `frontend/src/lib/types.ts` | Tipos das duas entidades e das views |
| `frontend/src/lib/api.ts` | Os sete endpoints novos |
| `docs/business-rules/atendimento-fraterno/servicos-mensais.md` | SVC-009/013/006/016 reescritos + as três regras novas (Q6/Q8/capacidade positiva) |
| `docs/business-rules/atendimento-fraterno/agendamentos.md` | AGD-009 deixa de ser futura e passa a nomear os dois campos |
| `docs/design.md` | Blocos de modelo das duas entidades — **reescrita, não acréscimo** (R1-W4): os blocos de §`ServicoMensal`/§`InscricaoServicoMensal` já existem e contradizem este plano em cinco pontos, listados abaixo |
| `specs/ROADMAP.md` | Mordida #10 sai do arquivo (fecha) |
| `specs/STATE.md` | AD nova + linha em “Mordidas concluídas” |

## Dependências entre passos

Cadeia principal — cada elo só faz sentido com o anterior de pé:

- **Passo 1 (índice) antes de tudo.** É a única peça cuja ausência só aparece em ambiente real (o emulador ignora índices). Primeiro para não ficar por último.
- **Passo 2 (types) antes de todo o backend** — as constantes de coleção e os tipos são o vocabulário dos outros passos.
- **Passos 3–5 (services) antes do Passo 6 (handler)** — rota sem service para chamar não compila. Dentro deles, o Passo 3 (puros) antes do Passo 4, que os consome.
- **Passo 7 (gancho em `service.go`) depende do Passo 2**, não dos services: só precisa da constante `CollectionInscricoes`, do campo **`appointmentId`** e da mensagem. Independente dos Passos 3–6, e é o que o permite andar em paralelo (§Paralelização).
- **Passos 8–11 (testes de backend) depois dos respectivos alvos** — 8/9 depois de 3–5, 10 depois de 5, 11 depois de 7.
- **Passos 12–15 (mesclagem) depois do Passo 2** — a entrada na tabela referencia `atendimento.CollectionInscricoes`; o Passo 15 (integração) depois de 12–14 **e** do Passo 5, porque semeia inscrições reais.
- **Passo 16 (types.ts/api.ts) depois do Passo 6** — o cliente precisa do contrato existindo de verdade, não do que este documento diz que ele será.
- **Passos 17–20 (helpers, componente e telas) depois do Passo 16**; o Passo 18 (picker) depois do 17, que ele consome.
- **Passo 21 (e2e) por último de código** — exercita a pilha inteira; rodar antes só produz vermelho sem informação.
- **Passo 22 (docs, ROADMAP, STATE) por último**, e o STATE **antes** de qualquer `mv` para `specs/archive/` (os hooks bloqueiam o contrário, AD-018).

## Paralelização

Podem correr concorrentes, sem tocar o mesmo arquivo:

- **Passo 7 (gancho AGD-009 em `service.go`) × Passos 3–6 (services e handler novos em arquivos satélite).** Arquivos distintos do mesmo pacote; o gancho só depende dos types. É a maior fatia paralelizável desta mordida.
- **Passos 12–14 (`pessoasmerge`) × todo o resto do backend.** Pacote diferente, dependência só na constante do Passo 2.
- **Passo 22 (docs de regra de negócio) × qualquer passo de código.** Nenhuma sobreposição.
- **Passo 17 (helpers puros de apresentação) × qualquer passo de backend.** Arquivo novo, sem dependência de contrato.

**File locks a respeitar** — passos que NÃO podem correr juntos:

| Arquivo | Passos que o disputam |
|---|---|
| `backend/internal/atendimento/servicos_types.go` | 2 é o único; todos os outros só leem |
| `backend/internal/atendimento/servico_service.go` | 3 e 4 — **sequenciais, mesmo arquivo** |
| `backend/internal/atendimento/handler.go` | 6 sozinho — **e é ponto de merge com a #9** (A13) |
| `backend/internal/atendimento/service.go` | 7 sozinho — **e há trabalho concorrente de outra mordida neste arquivo** (`catalogo-pessoas-consistencia`, trilha B) |
| `backend/internal/pessoasmerge/{types,service}.go` | 12 e 13 — um por arquivo, **os dois são ponto de merge com a #9**. `merge.go` não é editado (R1-W1); o Passo 14 só o verifica |
| `frontend/src/lib/{types,api}.ts` | 16 sozinho — ponto de merge com a #9 |
| `frontend/src/routes/(app)/atendimento/{agendamentos/+page.svelte,+page.svelte}` | 20 sozinho — os dois são ponto de merge com a #9 |

Regra para os pontos de merge: **acrescentar ao que estiver no arquivo**, nunca reescrever para a forma descrita aqui. Em particular a contagem de campos de `Referencias` — este plano diz “10” assumindo a #9 já integrada; se ela ainda não estiver, é 8.

## Riscos e questões em aberto

Ordenados por quanto custa errar. Os quatro primeiros são onde o Critic deve gastar a rodada.

### R1 — A premissa que sustenta A3: `tx.Get` de documento **ausente** protege contra criação concorrente

Todo o desenho de unicidade (A3) repousa nisto: ler um documento inexistente dentro de `RunTransaction` põe a condição “não existe” no read set, e o commit falha (com retry) se outra transação criar aquele documento no meio. É o comportamento documentado do Firestore, e é a diferença entre o id determinístico e a consulta — mas é **premissa de infraestrutura, não código nosso**, e se estiver errada a mordida nasce com dois setembros.

**Não aceitar por raciocínio: exigir teste.** O `servicos_integration_test.go` precisa de um caso que dispare duas `CriarInscricao` concorrentes para o mesmo período inexistente contra o emulador e asserte **um** documento de mês e **duas** inscrições. Se o emulador não reproduzir a semântica de contenção (é uma reimplementação, não o serviço), isso vira questão para a dona: aceitar o risco ou trocar por uma estratégia de duas fases.

**Duas goroutines, não vinte** (R1-N3). `RunTransaction` do client Go tem `MaxAttempts`
default 5: um teste com contenção alta esgota as tentativas e falha por **limite de
retry**, não por violação de unicidade — e as duas falhas são indistinguíveis no
assert. Com duas goroutines a contenção é exatamente uma repetição, que é a semântica
sob teste. Se o caso falhar, distinguir os dois diagnósticos antes de concluir qualquer
coisa sobre o emulador.

### R2 — O contador não pode virar `Increment` (A4), e nada no código impede isso hoje

O comentário no service precisa dizer que a leitura-modificação-escrita é **correção, não estilo**, e nomear as duas propriedades que caem com ela (hard cap do AED, recusa de duplicata). Sem isso é a otimização que qualquer revisor de boa-fé sugere daqui a seis meses, e as duas regressões são silenciosas. Pergunta ao Critic: existe um teste que **falharia** se alguém trocasse por `Increment`? O caso concorrente de duplicata é o candidato natural.

### R3 — O gancho AGD-009 tem três modos de falhar em silêncio

1. **Capturar os valores originais tarde.** O código existente muta `ag` em memória; capturar depois do patch compara o valor novo consigo mesmo, o gancho nunca dispara, e todo teste de caminho feliz continua verde. É a falha mais provável desta mordida.
2. **Escopar mal o predicado de voluntário — e há erro dos DOIS lados.** Frouxo demais (sem escopo nenhum): a cura de carona pós-mesclagem passa a ser lida como troca, e o sistema recusa uma edição que ninguém pediu — bug que só aparece depois de uma mesclagem, longe da mudança. Apertado demais (`actualSetExplicito`, o que este documento dizia antes de R2-F1): a **remoção** do voluntário escapa, e a inscrição fica órfã de procedência contra a Q4. O predicado correto é `actualPresent`, que é o único que erra para nenhum dos dois lados — tabela dos quatro casos em A9.
3. **Pôr a consulta antes do gate de trava.** Vaza, pela diferença entre 403 e 409, que aquele atendimento gerou encaminhamento, para quem não pode nem abrir o registro.

Os três têm caso em `gancho_agd009_integration_test.go`, incluindo os **negativos** (o que não deve bloquear) — que são o que separa um gancho correto de um gancho paranoico.

### R4 — Reads-before-writes e closures com efeito colateral em retry

A transação de `CriarInscricao` encadeia quatro leituras (agendamento → mês → duplicata → herança de capacidade) antes de qualquer escrita. Duas armadilhas do Firestore que precisam de atenção na revisão:

- **Toda leitura precisa vir antes de toda escrita** na mesma transação. O ramo de auto-criação é onde é fácil escorregar (criar o mês e só então consultar a herança).
- **A closure roda de novo em cada retry.** Qualquer estado acumulado fora dela (uma slice que recebe `append`, um contador, a variável que guarda o resultado) precisa ser reatribuído, não incrementado. O precedente do pacote é atribuir (`updated = ag`), e vale seguir literalmente.

### R5 — A trava do agendamento (AGD-013) **não** governa inscrição — e vai parecer que deveria

O Analyst decidiu que inscrever e cancelar têm gate próprio (SVC-009/013), não o da trava. Antes da fronteira temporal, qualquer voluntário AF pode editar o agendamento, mas só o voluntário efetivo pode inscrever — as duas regras discordam nessa janela, de propósito. É provável que a revisão sugira “aplicar a trava aqui também por consistência”: seria mudança de escopo, e recusar inscrição de quem SVC-009 autoriza. Registrado para que a discussão aconteça uma vez.

### R6 — Fronteira de mês e fuso

`periodoAtual` é resolvido em `America/Toronto`. Duas consequências a testar com relógio injetado, nunca com `time.Now()` real: a janela vira à meia-noite de Toronto (não UTC), e um teste que rode nos últimos minutos de um mês pode ver a janela deslizar entre duas asserções. Os puros de janela recebem o instante por parâmetro — mesmo padrão de `IsLockedAt` na #8b, que existe exatamente por isto.

### R7 — Invariante `inscritos = capacidade − vagasRestantes` sob ajuste de capacidade

O ajuste move os dois lados na mesma medida, então o derivado não muda — e é isso que mantém SVC-004 decidível com uma leitura (A5). Vale checar na revisão que os dois sentidos (aumentar e reduzir) escrevem **os dois** campos; escrever só `capacidade` num deles quebra o invariante de forma que só aparece na próxima inscrição, como vaga a mais ou a menos.

Corolário útil: a guarda de SVC-004 (`novaCapacidade ≥ inscritos`) é o que garante `vagasRestantes ≥ 0` depois de uma redução — inclusive no AED, onde negativo seria estado ilegal.

### R8 — Coordenação com a #9 (A13)

`Referencias`, `classesUniformes`, `handler.go`, o hub e `agendamentos/+page.svelte` são tocados pelas duas mordidas. O risco não é conflito de git — é **asserção de contagem**: os testes de `pessoasmerge` comparam `Referencias` inteiras (`!= (Referencias{})`), então o número de campos aparece em asserções espalhadas. Quem integrar por último audita uma a uma.

Contagem verificada contra o código em 2026-08-20: `Referencias` tem **7** campos hoje
(reservas, agendamentos, membros, logins, voluntários previstos, voluntários efetivos,
mesclagens anteriores). A #9 leva a 9 (`passes` + `prescricoes`), e esta mordida a 10 —
mas **só se a #9 já estiver integrada**; se não estiver, esta mordida faz 8. O `status.json`
da #9 registra que só `passes` é entrada uniforme da tabela; `prescricoes` ganha ramo de
consolidação próprio, fora dela. Isso não afeta esta mordida (a inscrição é uniforme), mas
afeta a contagem de entradas de `classesUniformes`, que é diferente da contagem de campos
de `Referencias` — não confundir as duas ao auditar.

### Questões em aberto

**Nenhuma que bloqueie a Fase 3.** As quatro decisões que precisavam da dona foram tomadas na Fase 1 (Q1–Q4 do Analyst) e estão refletidas aqui. R1 é a única que pode virar pergunta, e só se o emulador não reproduzir a semântica de contenção — caso em que o Coder para e reporta, em vez de escolher sozinho entre aceitar o risco e redesenhar.

## Checklist do Architect

- [x] **Abordagem encaixa no padrão handler/service/types existente** — extensão do pacote `atendimento` em arquivos satélite (A1), precedente literal de `almoco` e da #9; handler fino, regra toda no service
- [x] **Contrato de API definido antes de qualquer código** — sete rotas, payloads, e a decisão de chavear a inscrição por `(tipo, periodo)` em vez de id, que é o que torna o mês virtual implementável
- [x] **Mudança de Firestore identificada** — duas coleções top-level novas, um índice composto, `firestore.rules` explicitamente **sem mudança** (o SPA não lê estas coleções direto)
- [x] **Auth + checagem de role antes de I/O incluídas no plano** — dois níveis (ler = módulo, escrever = `atendente`), mais o gate de procedência de SVC-009, todos antes da primeira leitura
- [x] **Mutação com audit usa batch/transaction** — os quatro caminhos de escrita commitam mutação + contador + audit numa transação só (AD-002); no cancelamento a audit é a única memória do removido
- [x] **CORS considerado** — sem mudança de origin; rotas novas sob `/api/v1` já coberto
- [x] **Plano de teste cobre service (sem emulator), handler, integration** — unit com `nil` client para gates e puros; integração para as transações, a concorrência (R1) e o gancho; `pessoasmerge` com arquivo próprio
- [x] **Smoke e2e decidido explicitamente** — aplica; matriz de 4 roles (incluindo a linha que prova os dois níveis de gate) + 2 happy-paths com asserção sobre estado persistido; reusa seed existente
- [x] **Nenhum passo modifica vários arquivos não relacionados** — o único passo que toca arquivo pré-existente de lógica é o 7 (gancho), restrito ao `UpdateAgendamento`
- [x] **Oportunidades de paralelização e file locks declarados** — três frentes paralelas, seis arquivos travados, com os pontos de merge da #9 e da mordida concorrente nomeados
- [x] **Frontend: guards reativos, defesa em profundidade, sem store nova** — guard da rota igual ao módulo; ações de escrita ocultas para não-atendente com a API como autoridade; leitura por `apiFetch` + refetch (sem `onSnapshot`)
- [x] **pt-BR em mensagens de erro retornadas** — tabela completa no contrato; a mensagem do gancho é constante exportada única, ancorada por teste dos dois lados
