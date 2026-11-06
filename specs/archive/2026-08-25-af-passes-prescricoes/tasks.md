# Tasks: af-passes-prescricoes (+ catalogo-pessoas-passes)

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências, paralelização e o **bloqueio entre specs** estão em `Architect.md`.
>
> ⛔ **Trilha C (Passos 17, 18, 18b, 18c, 19, 20) está bloqueada** até a spec
> `2026-08-19-catalogo-pessoas-consistencia` estar implementada e integrada — ela compete pelos mesmos
> três arquivos (`pessoasmerge/{types,service,merge}.go`). Ver `Architect.md` §Dependências e §Riscos R2.

### Camada: Backend — tipos e serviços (`atendimento`)

- [x] **Passo 1:** `passes_types.go` — `Prescricao`, `Passe`, `CheckinItem`, `ContextoPrescricao`,
      `ResultadoExclusaoPasse`, `HistoricoPessoa`, payloads de criação/patch; constantes
      `CollectionPrescricoes = "prescricoes"`, `CollectionPasses = "passes"` (exportadas —
      `pessoasmerge` as consome) e os status de série
      (`ativo` / `concluida` / `cancelado` — grafia feminina, a das BRs).
      ⚠️ **Nome de tipo não pode colidir com nome de método no mesmo pacote** (R1-B3): o tipo é
      `ContextoPrescricao`, o método será `ContextoParaPrescrever`. Conferir cada nome novo contra o
      pacote inteiro, não só contra este arquivo.
      ⚠️ Constantes de `entityType` para o audit: `"prescricao"` e `"passe"` (R1-W3) — o `audit.Data`
      recebe esse discriminador e hoje o pacote só usa `"agendamento"`.
      ⚠️ `Prescricao` tem `mergedInto` (string, `""` = viva) e `mergedAt` (`*time.Time`) — mesmos nomes
      e semântica de `Pessoa`, para o ramo de consolidação da mesclagem (R2-BB, decisão da dona).
      Comentar que **filtrar por `status` não substitui filtrar `mergedInto`**: a série absorvida
      mantém o status que tinha.
      ⚠️ Comentar, no estilo do `agendamentoData()` existente, **o que não é persistido**: `name`,
      `phone`, `prescritoPorNome` são join vivo. E comentar por que `passes.updatedAt` existe
      (caber na família uniforme do descritor de mesclagem — R8), senão vira campo morto e alguém o remove.
      **Done:** `go build ./...` limpo.

- [x] **Passo 2:** `prescricao_service.go` — helpers **puros** (sem cliente): validação de
      `totalPrescrito ≥ 1`, seleção da série ativa numa lista de snapshots, montagem do mapa
      persistido, `snapToPrescricao`. Mais `ContextoParaPrescrever` (leitura: agendamento + prescrição
      ativa + passe avulso do dia + `podePrescrever`).
      🔴 **O helper "série ativa desta pessoa" é UM só, e filtra `status == "ativo" && mergedInto == ""`**
      (R2-BB). Ele é chamado de quatro lugares (este passo, Passos 6, 7 e 8); duplicar a condição é
      como um dos quatro esquece o filtro de tombstone e a ambiguidade volta.
      ⚠️ `ContextoParaPrescrever` recebe `pr pessoas.Principal` — é leitura, mas `podePrescrever`
      compara `pr.PessoaID` com o `actualVolunteerPessoaId`, e id de ator nunca vem por parâmetro
      solto (`backend-go.md` §4). Os dois de leitura pura (`ListCheckin`, `Historico`) recebem
      `callerRoles map[string]string`, como `ListAgendamentos` (R1-N2).
      **Done:** funções puras testáveis com `nil` client.

- [x] **Passo 3:** `prescricao_service.go` — `CriarPrescricao` em `RunTransaction`.
      Leituras primeiro: agendamento; cadeia de mesclagem do `pessoaId` dele (**resolve**, não rejeita
      — A7); prescrições da pessoa (`where pessoaId ==`, filtro `ativo` em Go — A3); passe a vincular
      quando `vincularPasseId != ""`. Escritas: cria; conclui a anterior ativa na **mesma** tx
      (PSS-007); vincula o avulso e nasce com 1 recebido se pedido (PSS-017); audit no mesmo commit.
      ⚠️ Gate de identidade: `pr.PessoaID != actualVolunteerPessoaId` → `403` (PSS-004), depois de ler
      o agendamento — é o mínimo de I/O possível para essa checagem.
      ⚠️ Comentário cruzado com `CreateAgendamento` sobre a assimetria de tombstone (resolve × rejeita),
      nos dois sentidos — foi Finding do eval da P10 (AD-045).
      **Done:** prescrição criada conclui a anterior; nunca duas ativas.

- [x] **Passo 4:** `prescricao_service.go` — `CancelarPrescricao` em `RunTransaction`: só de `ativo`
      (senão `409`), status → `cancelado`, audit no mesmo commit. Payload aceita **apenas**
      `{"status":"cancelado"}`; qualquer outra chave ou valor → `400`.
      ⚠️ Este PATCH usa `*string`, **não** `json.RawMessage` (R1-N3) — a semântica de três estados do
      AD-003 existe para distinguir "ausente" de "null explícito que limpa", e aqui não há campo a
      limpar: o único patch válido é um valor. Comentar isso no payload, senão alguém "corrige" para
      RawMessage por analogia com os outros PATCH do repo.
      **Done:** cancelar duas vezes devolve `409` na segunda.

- [x] **Passo 5:** `passe_service.go` — helpers **puros**: validação da janela
      `[hoje−15d, hoje]` (reusar `walkinWindowFloor`/`todayToronto` do `service.go`, mesmo pacote),
      discriminação das três formas de payload, e o recálculo de `ultimoPasseEm` (maior `sessionDate`
      entre os passes restantes, desempate por `createdAt`, `""` se nenhum).
      ⚠️ `ultimoPasseEm` é **data de sessão**, não instante (A4) — comentar a divergência de
      `BR-AF-PSS-012` no ponto onde o valor é escolhido.
      **Done:** recálculo coberto por tabela de casos sem emulador.

- [x] **Passo 6:** `passe_service.go` — `RegistrarPasse` em `RunTransaction`, três formas (A6/contrato):
      via `pessoaId` (**rejeita** tombstone — vem do picker), via `prescricaoId` (série nomeada),
      e via `appointmentId` (**resolve** tombstone).
      🔴 **Vinculação uniforme por pessoa (R1-B5):** sempre que a chamada **não** nomeia uma série
      (`pessoaId` **e** `appointmentId`, não só o segundo), buscar a série `ativo` daquela pessoa
      dentro da tx e vincular se existir. Só nasce avulso quando ela não tem nenhuma. Sem isso, a
      pessoa com série ativa **oculta pela janela de 28 dias** recebe passe avulso e a série fica
      parada para sempre — a janela de visibilidade viraria cancelamento silencioso, contrariando
      PSS-003 e o edge case do `Analyst.md`.
      Escritas: cria o passe; incrementa `passesRecebidos`; atualiza `ultimoPasseEm`; conclui ao
      atingir `totalPrescrito` (PSS-009/012); audit no mesmo commit.
      ⚠️ Contador lido-e-escrito (`lido + 1`), nunca `firestore.Increment` — a decisão de concluir
      depende do valor resultante na mesma operação.
      **Done:** série de total 2 conclui sozinha no segundo passe.

- [x] **Passo 7:** `passe_service.go` — `ExcluirPasse` em `RunTransaction` (PSS-013/014).
      Leituras: passe; prescrição vinculada; passes restantes da série; **prescrições da pessoa**
      (para a regra do A8). Escritas: apaga; decrementa; recalcula `ultimoPasseEm`; reverte
      `concluida` → `ativo` **apenas se não houver outra série `ativo`** (A8 — PSS-007 vence);
      audit no mesmo commit.
      ⚠️ Responde `200` com `ResultadoExclusaoPasse{prescricaoId, revertidaParaAtiva, motivo}`, **não**
      `204` (R1-B4): quando a reversão é suprimida pela regra do A8, a operadora precisa ler por que a
      série não voltou. `motivo` em pt-BR, vazio quando não houve supressão.
      **Done:** excluir o passe que concluiu devolve a série a `ativo`; com outra série ativa, não
      devolve e o `motivo` explica.

- [x] **Passo 8:** `checkin_service.go` — montagem da lista: as três consultas (A3), a exclusão
      cruzada da fonte 3 (avulso com `appointmentId` de agendamento listado sai — PSS-001), a janela
      de 28 dias sobre `ultimoPasseEm` ou `createdAt` (PSS-003, **sem** tocar status), o conjunto de
      `pessoaId` com passe na data (marca `recebeuPasseHoje` nas três fontes — decisão do bônus), o
      join em lote das `Pessoa`s (um `GetAll`, padrão de `ListAgendamentos`) e a ordenação
      (agendamentos por slot, depois prescrições e avulsos por nome).
      ⚠️ **Fonte 1 = todos os agendamentos da data D, SEM filtro de status** (R2-BA). PSS-001 nomeia
      `agendado`/`confirmado`/`walk-in`, mas `ListAgendamentos` não filtra de propósito e o
      `AgendamentoCard` opera `cancelado`/`realizado`/`remarcado`. Filtrar aqui apagaria da tela: o
      **emergencial** criado pelo toolbar da própria Recepção (nasce `realizado` — some no refetch
      seguinte ao clique que o criou), o desfazer de **"não compareceu"** (jornada J10 fica
      inalcançável) e o atalho de **remarcação**. Os três status de PSS-001 dizem quem é *esperado*,
      não o que a tela mostra.
      🔴 **A fonte 2 filtra `mergedInto == ""`** além do status (R2-BB) — série absorvida por
      consolidação não aparece na porta.
      🔴 **A fonte 2 inclui a série concluída na própria data D (R1-B2):** `status = ativo` dentro da
      janela **ou** `status = concluida` com passe de `sessionDate == D`. Sem isso a série some da
      tela no instante em que o último passe a conclui, levando junto o único caminho de desfazer —
      e o passe não reaparece pela fonte 3 porque está vinculado, não avulso. A entrada aparece em
      estado terminal, sem "Recebeu passe" e com a ação de desfazer. Some sozinha no dia seguinte,
      sem nenhuma escrita.
      ⚠️ `passeHojeId` com **dois** passes da pessoa na mesma data: usar o mais recente por
      `createdAt` (R1-W1). Duplicata é visível no histórico; a lista não tenta representar as duas.
      ⚠️ Identidade órfã usa `pessoaIdentity`/`orfaoPlaceholder` já existentes e **não** derruba a
      lista.
      **Done:** as três fontes numa resposta só, sem duplicar quem tem agendamento + passe do dia.

      **Nota de correção (2026-08-20, achada ao escrever o Passo 14):** a primeira implementação deste
      passo escreveu a exclusão cruzada, `recebeuPasseHoje` e a extensão do R1-B2, mas **esqueceu o
      filtro da janela de 28 dias em si** — a fonte 2 consultava só `status == ativo`, sem checar
      `ultimoPasseEm`/`createdAt` contra `D − 28 dias`. Corrigido durante o Passo 14 (que exigia testar
      a janela com fixtures): `Janela28Floor`/`ReferenciaVisibilidadeJanela`/`PrescricaoVisivelNaJanela`
      extraídas como funções puras exportadas em `checkin_service.go`, aplicadas antes da extensão do
      R1-B2. Sem essa correção, séries abandonadas há meses continuariam aparecendo na porta para
      sempre — o oposto do que PSS-003 pede.

- [x] **Passo 9:** `historico_service.go` — `Historico`: resolve a cadeia do `pessoaId` pedido e
      responde pelo canônico (`404` se não existe, como `GET /pessoas/{id}` — AD-043 D2); devolve
      **todas** as prescrições e passes da pessoa, sem janela e sem filtro de status, do mais recente
      para o mais antigo.
      ⚠️ É a **exceção** ao filtro de `mergedInto` (R2-BB): mostra também as séries absorvidas por
      consolidação, sinalizadas como tal — é o único registro visível de que a consolidação aconteceu.
      **Done:** prescrição oculta pelos 28 dias e série absorvida aparecem aqui, ambas sinalizadas.

- [x] **Passo 10:** `passes_handler.go` — os sete handlers. Camada fina: parse → service → encode,
      zero `if` de negócio. `DELETE` responde `200` com corpo (Passo 7).
      **Done:** `go build ./...` limpo.

- [x] **Passo 10b:** `handler.go` — montar as sete rotas no `Router()` existente, dentro do mesmo
      `r.Group` que já aplica `pessoas.RequirePrincipal()` (R2-WB: passo próprio, porque é outro
      arquivo — o Passo 10 tocava dois).
      ⚠️ `GET /prescricoes/contexto` é irmã estática de `PATCH /prescricoes/{id}` — métodos
      diferentes, sem ambiguidade no chi; ainda assim, montar a estática antes da paramétrica.
      **Done:** `go vet ./...` limpo; rotas alcançáveis.

- [x] **Passo 10c:** `handler_test.go` — casos de handler das rotas novas, no padrão que o arquivo já
      usa (R1-W2): corpo inválido → `400`; erro de service mapeado pelo `writeServiceError`; `DELETE`
      devolvendo o corpo de resultado. Sem emulador.
      **Done:** zero skip; `go test ./internal/atendimento/` verde sem emulador para estes casos.

- [x] **Passo 11:** verificar contra o emulador que as quatro consultas novas
      (`prescricoes where status ==`, `prescricoes where pessoaId ==`, `passes where sessionDate ==`,
      `passes where pessoaId ==`) rodam **sem pedir índice composto**. Se alguma pedir, acrescentar em
      `firestore.indexes.json` — **na raiz do repositório** — e registrar como divergência de spec.
      ⚠️ **Não** copiar por analogia o `fieldOverrides` de `reservas.pessoaId`: aquilo existe porque
      `reservas` é subcoleção varrida como collection group; estas são coleções simples.
      🔴 **O emulador é falso-verde para esta pergunta** (R2-WA, mesmo defeito herdado da spec
      paralela): ele serve qualquer consulta sem índice e **nunca** devolve `FAILED_PRECONDITION`.
      Rodar contra o emulador prova apenas que a consulta é sintaticamente válida — não que produção a
      aceita. O sensor real é **inspecionar a forma da consulta**: igualdade em campo único, sem
      `OrderBy` de outro campo e sem segunda cláusula, é servida por índice automático; qualquer coisa
      além disso precisa de entrada em `firestore.indexes.json`. Registrar no passo qual das duas
      verificações foi feita — dizer "rodou no emulador" e concluir "não precisa de índice" é
      precisamente o erro que o AD-041 pagou em produção com os índices renomeados.
      **Done:** as quatro consultas conferidas **pela forma**, uma a uma, com o veredito escrito.

      **Veredito (2026-08-20):** as duas verificações foram feitas — emulador (teste temporário
      `TestZZTemp_Passo11_QuatroConsultasSemIndiceComposto`, rodado contra `localhost:8080` com
      `EVINHA_REQUIRE_EMULATOR=1`, `--- PASS` nas quatro, arquivo removido depois por ser só
      verificação) **e** inspeção de forma, que é a que decide:
      1. `prescricoes where status == "ativo"` — igualdade em campo único, sem `OrderBy` extra, sem
         segunda cláusula → índice automático. **Não precisa de entrada.**
      2. `prescricoes where pessoaId == X` — idem, campo único → índice automático. **Não precisa.**
      3. `passes where sessionDate == D` — idem, campo único → índice automático. **Não precisa.**
      4. `passes where pessoaId == X` — idem, campo único → índice automático. **Não precisa.**
      Nenhuma consulta desta mordida usa `OrderBy` de campo diferente do filtrado nem combina duas
      cláusulas — filtro de status/janela/mergedInto acontece em Go (A3), nunca na query. Nenhuma
      entrada nova em `firestore.indexes.json`; arquivo não tocado. `fieldOverrides` de
      `reservas.pessoaId` deliberadamente não copiado (`prescricoes`/`passes` são coleções simples,
      não varridas como collection group).

### Camada: Backend — testes

- [x] **Passo 12:** `prescricao_service_test.go` — **sem emulador** (`nil` client): `403` sem
      `roles.atendimento`; `403` para quem não é o `actualVolunteer`; `400` para total < 1; `400` para
      agendamento não `realizado` ou sem voluntário efetivo; seleção da ativa e montagem do mapa.
      **Done:** zero skip quando o emulador está fora.

- [x] **Passo 13:** `passe_service_test.go` — **sem emulador**: janela de data (hoje, −15d, −16d,
      futura), as três formas de payload e o corpo sem discriminador, e a tabela do recálculo de
      `ultimoPasseEm` (incluindo o caso "nenhum passe restante" → `""`).
      **Done:** zero skip.

- [x] **Passo 14:** `checkin_service_test.go` — **sem emulador**, sobre fixtures em memória: exclusão
      cruzada da fonte 3, janela de 28 dias nas duas variantes (`ultimoPasseEm` e `createdAt`),
      marcação de `recebeuPasseHoje` nas três fontes, ordenação.
      **Done:** zero skip.

- [x] **Passo 15:** `passes_integration_test.go` — sob emulador (`testsupport.NewClient`): as quatro
      transações de ponta a ponta, incluindo conclusão automática, reversão que devolve a `ativo`,
      reversão **suprimida** pela regra do A8, conversão de avulso (PSS-017) e audit gravado no mesmo
      commit de cada uma.
      ⚠️ Incluir o caso de **duas transações concorrentes** criando prescrição para a mesma pessoa
      (R5) — em vez de assumir que o conflito é detectado.
      **Done:** verde sob `just test-emu`, 0 skips.

- [x] **Passo 16:** `checkin_integration_test.go` — sob emulador: as três fontes contra Firestore
      real, a pessoa com agendamento + prescrição aparecendo nas duas entradas com a mesma marca de
      passe do dia, e a `Pessoa` apagada caindo no placeholder sem quebrar a listagem.
      **Done:** verde sob `just test-emu`, 0 skips.

### Camada: Backend — mesclagem (P3) ⛔ bloqueada pela spec paralela

- [x] **Passo 17:** `pessoasmerge/types.go` — `Referencias` ganha `prescricoes` e `passes` (7 → 9).
      Aditivo; nada renomeado ou removido.
      ⚠️ O ponto de partida passou de 6 para 7 por causa do achado F10 da P12 (campo
      `mesclagensAnteriores`, nome definitivo — confirmado pelo Round 3 do `sdd-fortalecer` da P12 em
      2026-08-19, ver `Architect.md` §A9).
      **Done:** `go build ./...` limpo.

- [x] **Passo 18:** `pessoasmerge/service.go` — **`passes` como UMA entrada** na tabela de descritores
      (família uniforme: igualdade em `pessoaId`, campo `pessoaId` a reescrever, `updatedAt`
      carimbado). `prescricoes` **não** entra na tabela — vai no Passo 18b.
      🔴 **Critério de parada (R2):** se a tabela não existir, ou se acomodar a classe nova exigir
      tocar em `Preview`, `reconcileRound`, `medirResiduo`, `Merge` ou `reconcileSweep`, **parar e
      reportar**. Não acrescentar blocos manuais — a promessa da spec paralela (R9 dela) é que isto é
      uma entrada por classe.
      ⚠️ **Correção (Round 3 do `sdd-fortalecer` da P12, 2026-08-19):** a contagem de lugares protegidos
      por este critério de parada era "seis" e está incompleta — são **oito**. Os dois que faltam vivem
      dentro de `reconcileRound`: o curto-circuito de rodada vazia (`pessoasmerge/service.go:622-624`)
      e a arity fixa de `contarOperacoesRodada` (`pessoasmerge/merge.go:130`). Sem eles dirigidos pela
      tabela, um retardatário isolado da classe nova (F10/`mesclagensAnteriores`) faz o sweep declarar
      falsa convergência e o registro vira resíduo permanente.
      **Done:** uma entrada; nenhum dos oito lugares tocado.

      **Verificação (2026-08-20):** confirmado no código real da P12, hoje já mesclada. Os oito lugares
      estavam MAIS avançados do que a nota do Round 3 previa — `contarOperacoes`/`contarOperacoesRodada`
      (`merge.go:127/149`) já recebem `documentosDistintos int` (contagem dinâmica do `len(plano)` de
      `planejarReapontamento`), não um parâmetro por classe — a P12 já tinha corrigido a arity fixa antes
      de fechar. `git diff --stat` do passo: só `classesUniformes` (nova entrada `passes`) e `somar`
      (linha manual para `Prescricoes`, mesma via de `Membros`/`Logins`) — `Preview`, `Merge`,
      `reconcileRound`, `medirResiduo`, `reconcileSweep` e as duas funções de `merge.go` **não**
      aparecem no diff. Critério de parada não disparado.

- [x] **Passo 18b:** `pessoasmerge/service.go` — **ramo de consolidação de `prescricoes`** (R2-BB,
      decisão da dona 2026-08-19: *"mesclar duas pessoas com série ativa deve mesclar as duas séries
      também"*). Fora do descritor, ao lado do ramo de `membros`, pelo mesmo motivo: unicidade por
      pessoa (PSS-007) não cabe numa tabela de vínculo simples.
      Prescrições `concluida`/`cancelado` re-apontam sempre. Quando **ambos** os lados têm série
      `ativo` (`mergedInto == ""`), consolidar — o desenho completo está em `Architect.md` §A9:
      sobrevive a de **criação mais recente**; `totalPrescrito` e `passesRecebidos` **somam**;
      `ultimoPasseEm` é a **maior** das duas; se a soma completa a série, marcar `concluida` na mesma
      transação (PSS-009); a absorvida ganha `mergedInto` + `mergedAt` e **não** é apagada (AD-041 D6
      — `appointmentId` e `createdBy` são a origem e a autoria).
      🔴 **Os `PasseSessao` da série absorvida são re-apontados** (`prescricaoId` reescrito) — sem
      isso, `passesRecebidos` deixa de ser a denormalização dos passes vinculados e PSS-008 quebra.
      🔴 **Esses passes recebem DUAS reescritas na mesma transação** (`pessoaId` pela entrada do Passo
      18, `prescricaoId` por este ramo): têm de virar **um** `tx.Update` multi-campo pela dedupe por
      referência de documento que a spec paralela construiu para `agendamentos`. Sem isso o documento
      consome duas escritas do teto e grava `updatedAt` duas vezes.
      **Done:** duas séries ativas viram uma; contador bate com a contagem de passes vinculados.

      **Implementação real (2026-08-20):** `consolidarPrescricoes` (novo método de `Service`,
      `service.go`) faz as próprias duas leituras (`prescricoes where pessoaId==target` e
      `==duplicate`, campo único), decide sobrevivente/absorvida via `atendimento.SerieAtivaDaPessoa`
      (exportada do atendimento pela mesma razão de `GatePodePrescrever`) e devolve um plano puro —
      não escreve nada, como `planejarReapontamento`. Dois helpers novos dão suporte: `mesclarPlano`
      (funde os updates extras de `prescricoes`/`passes` no `plano` das classes uniformes, MESMA dedup
      por referência de documento — resolve a exigência das duas reescritas do `passe` num só
      `tx.Update`) e `substituirOuAcrescentar` (troca a entrada simples de reapontamento pela versão
      completa quando a série é a sobrevivente/absorvida da consolidação).
      Chamado em TRÊS lugares, não só na transação principal — a mesma simetria que `membros` já tem
      entre `Merge` e `reconcileRound` (achado ao integrar, não estava explícito no tasks.md original):
      `Merge` (transação principal), `reconcileRound` (retardatária — sem isto, uma prescrição criada
      para `duplicateID` no phantom-read window de D13 nunca seria consolidada nem re-apontada, virando
      resíduo ou pior, uma segunda série ativa órfã) e `reconcileSweep` (resíduo — medição simples,
      sem lógica de consolidação, mesma disciplina de membros/logins). O curto-circuito de rodada vazia
      em `reconcileRound` ganhou `prescTocadas == 0` na condição, pelo mesmo motivo do F10: uma rodada
      cujo único retardatário é uma prescrição não pode ler como convergência. Audit "prescricao"
      separado (mesma disciplina D10 de "membro") em `Merge` e em `reconcileRound`; `fraseClasses` NÃO
      ganhou parâmetro para prescrições — permanece só para as classes uniformes + logins/membros,
      simetria mantida com o precedente de membros ter audit próprio.

- [x] **Passo 18c:** `pessoasmerge/merge.go` — `contarOperacoes` (~L111) e `contarOperacoesRodada`
      (~L130) passam a contar as classes novas **e** as escritas do ramo de consolidação (R2-BC).
      🔴 Os dois somam **posicionalmente**: acrescentar classes sem tocar aqui faz o teto de 500
      **subcontar** em silêncio — a transação estoura o limite do Firestore com a checagem que existe
      para evitar isso reportando que estava tudo bem. Contar **documentos distintos** (um passe com
      duas reescritas = 1), coerente com o que o Passo 16 da spec paralela estabeleceu.
      ⚠️ O "Done" do Passo 18 ("nenhum dos oito lugares tocado" — contagem corrigida pelo Round 3 da
      P12, ver o passo acima) **não** cobre a contagem de operações em si: `contarOperacoes` e
      `contarOperacoesRodada` continuam precisando de edição manual aqui, mesmo com a tabela cumprindo
      o contrato — é por isso que este passo existe separado do 18.
      🟡 **Nota de reconciliação pendente:** a correção do Round 3 da P12 no Passo 18 nomeia
      `contarOperacoesRodada` (`merge.go:130`) como um dos oito lugares do critério de parada (razão:
      convergência do sweep — um retardatário da classe nova falseia a convergência sem ele). Este
      Passo 18c já tocava o mesmo `contarOperacoesRodada` por outra razão (R2-BC: subcontagem do teto
      de 500). É o mesmo código, duas justificativas — não confirmado aqui se as duas coberturas
      realmente coincidem ou se sobra uma diferença. Fica para quem implementar os Passos 17–20
      reconferir na hora, com o código real da P12 em mãos.
      🟡 **TODO/pendência ligada ao F10 (não resolvido nesta spec).** Com sete classes de referência
      (em vez de seis) e com a classe nova do F10 (`mesclagensAnteriores`) tendo fan-in potencialmente
      ilimitado — uma `Pessoa` que absorveu muitas duplicatas —, reconferir as premissas deste cálculo
      (tipicamente "poucas referências por classe, por pessoa") quando o achado F10 for de fato
      aplicado na P12. Ver `Architect.md` §A9.
      **Done:** teto conta o ramo de consolidação; documento com duas reescritas conta 1.

      **Reconciliação confirmada (2026-08-20), com o código real da P12 em mãos.** A pendência 🟡 acima
      tinha razão em desconfiar, mas a resposta é a melhor possível: a P12 (Round 3 do `sdd-fortalecer`)
      já havia mudado `contarOperacoes(documentosDistintos, nUsers, membroWrites, nAudit int) int` e
      `contarOperacoesRodada(documentosDistintos, nUsers, nMembro, uidsUpdate, nAudit int) int`
      (`merge.go:127/149`) para receber `documentosDistintos` como um **inteiro já somado** —
      `len(plano)` — em vez de um parâmetro por classe. O comentário no código é explícito: *"Arity NÃO
      nomeia classes... Contar DOCUMENTOS em vez de campos nomeados é o que torna esta assinatura
      estável quando classesUniformes cresce."* Ou seja: a arity fixa que este passo foi escrito para
      consertar **já não existe** — a P12 chegou lá primeiro, pela mesma razão (R3-B1/R2-BC são a mesma
      família de bug, achada duas vezes, duas specs).
      Consequência prática: **nenhuma edição em `merge.go` foi necessária.** As escritas do ramo de
      consolidação de prescrições (Passo 18b) entram no teto automaticamente porque `Merge` e
      `reconcileRound` fazem `plano = mesclarPlano(plano, prescUpdates); plano =
      mesclarPlano(plano, passesExtra)` **antes** de `total := contarOperacoes(len(plano), ...)` —
      o dedup por documento de `mesclarPlano` é o que garante que um `passe` com duas reescritas
      (`pessoaId` + `prescricaoId`) conta 1, não 2, exatamente o critério do "Done". Verificado por
      inspeção de código (este passo) e por asserção direta no Passo 20
      (`TestIntegration_Merge_PasseComDuasReescritasContaUmaOperacao` ou equivalente).
      A pendência do F10 (fan-in ilimitado de `mesclagensAnteriores`) permanece genuinamente aberta —
      não é resolvida por esta reconciliação, é ortogonal a ela.

- [x] **Passo 19:** auditar **uma a uma** as comparações `!= (Referencias{})` em
      `pessoasmerge/{merge,reconcile}_integration_test.go` — agora valem sobre nove campos e
      continuam compilando enquanto mentem (é o R3 da spec paralela, um passo adiante).
      **Done:** cada comparação conferida; as que precisavam de campo novo, atualizadas.

      **Auditoria (2026-08-20):** 11 comparações encontradas (`grep -n "Referencias{}"` sobre o
      pacote), em 4 arquivos de teste: `cadeia_rasa_integration_test.go` (2), `voluntarios_integration_test.go`
      (2), `merge_integration_test.go` (1), `reconcile_integration_test.go` (4) — mais 2 no próprio
      `service.go` (o `if r == (Referencias{})` de convergência em `reconcileSweep`, e um comentário),
      que não são assertões de teste e não precisam de auditoria. Cada uma das 9 conferida
      individualmente: nenhum dos cenários semeia `prescricoes`/`passes` (todos giram em torno de
      reservas/agendamentos/voluntários/membros/logins/F10), então `Prescricoes`/`Passes` ficam
      genuinamente 0 em todas — **nenhuma comparação mentia**. As que carregavam comentário de auditoria
      anterior ("Passo 22 (auditoria R3)... 7 campos") foram atualizadas para "9 campos" com a nota
      explícita de que prescrições/passes também não entram no cenário; as duas sem comentário prévio
      (`voluntarios_integration_test.go`, `cadeia_rasa_integration_test.go`) ganharam um novo. Suite
      inteira roda verde depois (`go test -p 1 ./internal/pessoasmerge/...`).

- [x] **Passo 20:** `pessoasmerge/passes_integration_test.go` — prescrições e passes re-apontados na
      transação principal; contados no `Preview`, em `reapontadas` e em `residuo`; varredura de
      reconciliação cobrindo as classes novas.
      🔴 Mais o **cenário de consolidação** (Passo 18b), que é o caso que ninguém pensaria em semear:
      duas `Pessoa`s, cada uma com série `ativo` e passes próprios → mesclar → **uma** série viva, com
      `totalPrescrito` e `passesRecebidos` somados, `ultimoPasseEm` correto, a absorvida com
      `mergedInto` preenchido, e **todos** os passes das duas apontando para a sobrevivente.
      Asserção que fecha PSS-008: `passesRecebidos == count(passes where prescricaoId == sobrevivente)`.
      Mais o caso em que a soma **completa** a série (vira `concluida` no mesmo commit) e o caso em que
      só um dos lados tem série ativa (re-aponta, sem consolidar).
      **Done:** verde sob emulador, 0 skips.

      **Achado ao escrever este passo (2026-08-20): `Preview` não contava `Prescricoes`.**
      `TestIntegration_Preview_ContaPrescricoesEPasses` pegou de primeira: `Preview.Referencias.Prescricoes`
      voltava 0 mesmo com uma prescrição na duplicata, porque `prescricoes` não está em
      `classesUniformes` (de propósito, A9) e `Preview` só somava `Membros`/`Logins` manualmente — a
      mesma via nunca tinha sido estendida para `Prescricoes`. Corrigido em `Preview` (service.go):
      leitura extra `prescricoes where pessoaId==duplicateID` (campo único), `referencias.Prescricoes =
      len(...)`, mesma disciplina de `Logins`. Sem essa leitura a operadora veria "0 prescrições" no
      preview de uma mesclagem que na verdade ia re-apontar ou consolidar uma série — pior tipo de bug
      aqui, o preview mentindo sobre o que vai acontecer antes de confirmar.
      6 testes novos, todos verdes sob emulador (`go test -p 1 ./internal/pessoasmerge/...`, 76/76 no
      pacote, suite completa do backend também verde): reapontamento simples (concluida/cancelado/
      avulso), `Preview` contando, consolidação de duas ativas (sem completar), consolidação que
      completa e conclui, só um lado com ativa (sem colisão), e retardatária via `reconcileSweep`
      direto (a mesma prova indireta de dedup do Passo 18c: se `mesclarPlano` tivesse duplicado o
      `tx.Update` do mesmo passe, o Firestore teria rejeitado a transação inteira, não silenciosamente
      gravado dado errado).

### Camada: Frontend

- [x] **Passo 21:** `lib/types.ts` — `Prescricao` (com `mergedInto`), `Passe`, `CheckinItem` (união
      discriminada por `tipo`), `ContextoPrescricao`, `ResultadoExclusaoPasse`, `HistoricoPessoa`;
      `Referencias` ganha os dois campos.
      **Done:** `npm run check` limpo.

- [x] **Passo 22:** `lib/api.ts` — os sete métodos, no idioma de `apiFetch` já usado no módulo.
      **Done:** `npm run check` limpo.

- [x] **Passo 23:** `lib/checkin.ts` — derivações **puras**: ordenação de fallback, rótulo de
      progresso (`"1 de 2 passes"`), quais ações cada `tipo` oferece, estado "já recebeu hoje".
      Fica em `$lib` (não no componente) porque o coverage do Vitest é `src/lib/**`.
      **Done:** sem import de componente nem de store.

- [x] **Passo 24:** `lib/checkin.test.ts` — Vitest das derivações do Passo 23.
      **Done:** verde; coverage de `src/lib/**` acima do threshold.

- [x] **Passo 25:** `components/atendimento/CheckinPasseCard.svelte` — card das entradas de prescrição
      e de passe avulso: identidade, progresso, e as ações ("Recebeu passe", excluir passe, cancelar
      prescrição, abrir histórico pelo nome). Svelte 5 runes, alvo tocável 44px.
      **Done:** renderiza os dois tipos a partir de props, sem buscar nada sozinho.

- [x] **Passo 26:** `components/atendimento/CheckinPasseCard.test.ts` — progresso, ações por tipo,
      estado "já recebeu hoje" escondendo a ação.
      **Done:** verde.

- [x] **Passo 27:** `routes/(app)/atendimento/recepcao/+page.svelte` — **reescrita**: consome
      `GET /checkin` no lugar de `listAgendamentos(hoje)`; renderiza os três tipos (agendamento segue
      no `AgendamentoCard` existente); ganha "Nova pessoa para passe" (com `PessoaPicker`), filtro por
      nome com estado vazio acionável, e as ações de passe. **Mantém** encaixe e atalho de emergencial.
      ⚠️ Refetch pós-mutação, como hoje — sem `onSnapshot` (Q5 do `Analyst.md`).
      **Done:** a porta opera as três fontes numa tela só.

- [x] **Passo 28:** `components/atendimento/PrescreverPassesForm.svelte` — total de passes
      (`type="text" inputmode="numeric"`, **nunca** `type="number"` — armadilha de coerção da
      `testing.md` §7), aviso de que a série ativa anterior será concluída (PSS-007) e oferta de
      vincular o passe avulso do dia com confirmação explícita (PSS-015/016), a partir de
      `GET /prescricoes/contexto`.
      **Done:** os dois avisos aparecem só quando o contexto os traz.

- [x] **Passo 29:** `components/atendimento/AgendamentoCard.svelte` — ação "Prescrever passes",
      visível só com `status === "realizado" && actualVolunteerPessoaId === atorPessoaId` (a prop
      `atorPessoaId` já existe desde a #8b).
      **Done:** invisível nos dois eixos (status errado, ator errado).

      **Nota de escopo (2026-08-20):** este edit também adiantou a parte de PSS-019 que o Passo 27
      ("e as ações de passe") precisa de `AgendamentoCard` — duas props novas (`recebeuPasseHoje`,
      `onReceberPasse`/`onDesfazerPasseHoje`) só renderizadas em `variant="recepcao"` e só quando o
      caller passa os callbacks, com o mesmo confirm-inline de `confirmandoCancelamento`. Feito no
      mesmo arquivo/edit porque as duas mudanças (Prescrever passes na gerência, Recebeu/Excluir passe
      na recepção) tocam a mesma árvore de `{#if recepcao}...{:else}...{/if}` — separar em dois commits
      não separaria revisão de verdade. Testado junto no Passo 30.

- [x] **Passo 30:** `components/atendimento/AgendamentoCard.test.ts` — casos da ação nova.
      **Done:** verde. 13 testes novos (32 no arquivo, 19 preexistentes + 13): 6 para "Prescrever
      passes" (Passo 29, os dois eixos + variant + callback ausente + clique) e 7 para as ações de
      passe da recepção (Passo 27 adiantado — ver nota acima).

- [x] **Passo 31:** `routes/(app)/atendimento/agendamentos/+page.svelte` — fia o formulário do Passo 28
      à ação do Passo 29 e refaz o fetch depois de prescrever.
      **Done:** prescrever da gerência funciona ponta a ponta.

- [x] **Passo 32:** `routes/(app)/atendimento/passes/+page.svelte` — rota nova: `PessoaPicker` →
      histórico da pessoa (todas as séries com status e progresso, todos os passes com data).
      Sem guard próprio — o `+layout.svelte` de `/atendimento` já guarda o módulo.
      ⚠️ **Uma única ação de mutação: excluir passe** (R1-B1). É a única superfície onde um passe de
      data anterior é alcançável — a lista de check-in é sempre de um dia só —, e a exclusão é
      PSS-013, que já está no escopo. Nada mais muta aqui: não prescreve, não cancela série, não
      registra passe.
      **Done:** histórico mostra série oculta pelos 28 dias; passe de data anterior pode ser excluído.

- [x] **Passo 33:** `routes/(app)/atendimento/+page.svelte` — card "Passes" deixa de ser `disabled` e
      aponta para `/atendimento/passes`.
      ⚠️ Só depois do Passo 32 — habilitar antes é link para 404.
      **Done:** card ativo, sem o selo "em breve".

- [x] **Passo 34:** `src/app.html` — ligatures novas no subset Material Symbols (progresso/passe/
      histórico). Conferir os nomes contra o que os componentes usam.
      **Done:** nenhum quadrado vazio na UI.

- [x] **Passo 35:** `components/pessoas/MergePessoasPanel.svelte` — duas linhas novas nas três
      exibições (a re-apontar, re-apontadas, resíduo).
      ⚠️ Depende do Passo 21 (tipo) e do Passo 17 (campo no backend).
      🔴 **Quarto ponto de atenção, além das três exibições (achado do Round 3 da P12, 2026-08-19):**
      o gate de aviso de resíduo em `MergePessoasPanel.svelte:406` é um `{#if ...}` com OR de **quatro**
      termos (`residuo.reservas > 0 || residuo.agendamentos > 0 || residuo.membros > 0 ||
      residuo.logins > 0`). Com nove campos em `Referencias`, um resíduo formado só pelas classes
      novas (`prescricoes`, `passes`, `mesclagensAnteriores`) não aciona esse gate — o aviso some da
      tela mesmo havendo resíduo real. O gate precisa entrar nas quatro classes novas, não só as
      três linhas de exibição.
      **Done:** painel mostra prescrições e passes nas três seções **e** o gate de aviso de resíduo
      dispara quando o resíduo é só de uma classe nova.

### Camada: Smoke e2e (Playwright)

**RETOMADO E FECHADO (2026-08-25).** A pausa de 2026-08-20 (ver histórico abaixo) tinha o emulador
compartilhado com a spec irmã `af-servicos-mensais`; essa sessão não estava mais ativa nesta retomada
(nenhum processo `firebase`/`vite dev` de pé ao começar), então a janela estava livre e os Passos
36-38 rodaram e fecharam de verdade.

**A varredura de sanity (`just e2e-ci`) encontrou TRÊS bugs reais**, não só testes desatualizados —
os checkboxes tinham sido preenchidos antes de qualquer execução contra a stack real:

1. **`ListCheckin` (`checkin_service.go`) nunca juntava `PlannedVolunteerName`/`ActualVolunteerName`**
   nos itens `tipo=agendamento` — só `Name`/`Phone` do atendido. `ListAgendamentos` sempre fez esse
   join (`service.go:684-685`); a Recepção reescrita (Passo 27) trocou `listAgendamentos(hoje)` por
   `GET /checkin` e o join dos dois ids de voluntário ficou pra trás. Sintoma: "Realizado por" vazio
   e a trava do #8b sem o nome da atendente. Corrigido reproduzindo o MESMO padrão de
   `ListAgendamentos` (idSet com os dois ids + `nomeVoluntario` com guard de id vazio) em
   `checkin_service.go`. Regressão nova: `TestIntegration_ListCheckin_JuntaNomeDoVoluntarioEfetivo`
   (`checkin_integration_test.go`) — verde sob emulador.
2. **`acoesDoItem` (tipo `prescricao`, `checkin.ts`) gateava `podeReceberPasse` por
   `!item.recebeuPasseHoje`, não pelo status da série.** Escondia "Recebeu passe" depois do PRIMEIRO
   passe do dia mesmo com a série ainda `ativo` e `totalPrescrito` maior que 1 — contradiz
   `Architect.md` linha ~495 ("a API não bloqueia dois passes da mesma pessoa na mesma data", decisão
   explícita herdada do `Analyst.md`) e travava o próprio happy-path 2 do Passo 36 (progredir 0→1→2
   no mesmo dia). O unit test de `checkin.test.ts` (Passo 24) e o de `CheckinPasseCard.test.ts`
   (Passo 26) codificavam a MESMA suposição errada — corrigidos junto, não só o código de produção.
   Gate corrigido para `item.prescricao.status === "ativo"` (a entrada concluída já esconde a ação
   porque o status deixa de ser `ativo`, sem precisar de `recebeuPasseHoje`).
3. **`passes.test.ts` (Passo 36) usava `seedPessoa` (helper genérico de `global-setup.ts`) para uma
   pessoa que o happy-path 3 precisa achar por NOME no `PessoaPicker`.** `seedPessoa` grava só
   `name`/`phone`, DE PROPÓSITO sem `nameFold` (seu próprio docstring diz "nenhum seed de e2e
   exercita busca por nome" — verdade até este teste). A busca do backend
   (`pessoas.SearchByNome`) filtra por `nameFold`, não por `name`: `GET /pessoas?nome=...` devolvia
   `[]` e o teste travava esperando uma `<option>` que nunca chegava (30s de timeout + browser
   fechado — sintoma investigado via `--trace on`, non-óbvio à primeira vista). Corrigido com um
   helper local `seedPessoaBuscavel` (só em `passes.test.ts`, sem mudar o contrato do `seedPessoa`
   compartilhado) que também grava `nameFold`, usando `foldName` (agora exportado de
   `global-setup.ts` — antes só uso interno).

Também corrigida uma quarta discrepância, de teste (não de produto): `atendimento.test.ts` (Passo 37)
assumia que só "Serviços mensais" continuava `disabled` (`em breve` count 1) — mas a spec irmã
`af-servicos-mensais`, presente no mesmo working tree, já tinha desbloqueado esse card também. Os 4
cards do hub estão ativos; assertiva trocada para `em breve` count 0.

Depois das quatro correções, `just e2e-ci` (stack própria, como CI roda) fechou **128/128 verde**,
incluindo as suítes de `af-atendente.test.ts`/`atendimento.test.ts`/`pessoas-merge.test.ts` e todo o
resto do repositório (nenhuma regressão fora do escopo desta mordida). `go vet`/`go test -p 1 -cover
./...` (backend) e `npm run lint`/`check`/`build` (frontend) limpos antes e depois.

<details>
<summary>Histórico da pausa (2026-08-20)</summary>

O emulador Firestore compartilhado desta sessão estava sendo usado por outra sessão (spec irmã
`af-servicos-mensais`, Fase 4, editando os mesmos `frontend/src/lib/types.ts`/`api.ts` e rodando
`go test` contra `internal/pessoasmerge` no mesmo emulador). Instrução da coordenação: escrever o
Passo 36 sem rodar, não tocar mais `types.ts`/`api.ts`, adiantar documentação (Passos 39-43), e parar
antes de subir `just all`/`just e2e-ci`.

Trabalho feito nesta pausa, não verificado contra a stack real:
- Passo 37 (`atendimento.test.ts`): teste do hub atualizado — "Passes" deixou de ser "em breve"
  (Passo 33), ganhou asserção de navegação própria.
- Passo 38 (`af-atendente.test.ts`): duas asserções novas — "Prescrever passes" visível para a
  atendente dona da trava e ausente para a voluntária que criou o registro.
- Passo 36 (`passes.test.ts`): escrito por completo — matriz de acesso + os quatro happy-paths. `npx
  playwright test --list` confirmava 16 testes descobertos sem erro de sintaxe/tipo.

</details>

- [x] **Passo 36:** `frontend/e2e/passes.test.ts` — matriz de acesso das três rotas + os quatro
      happy-paths do `Architect.md` (passe avulso pela porta; prescrever → progredir → concluir;
      excluir passe → série volta; ação ausente para quem não é o voluntário efetivo).
      ⚠️ Idempotente: limpar `prescricoes`, `passes` e o agendamento semeado via REST com
      `Authorization: Bearer owner` antes de rodar. Asserção sobre **estado persistido**, nunca sobre
      snackbar (sensível a relógio em CI).
      ⚠️ **O `pessoaId` do `atendente` semeado tem de ser resolvido em runtime** (R1-W4), nunca
      hardcoded: `users.ts` cria o login e a `Pessoa` no setup, e o id é gerado pelo emulador. Buscar
      por REST em `pessoas` (ou pela API) antes de semear o agendamento `realizado` com
      `actualVolunteerPessoaId`.
      **Done:** verde sob `just e2e-ci` — 16/16, incluindo os dois bugs reais achados e corrigidos
      (join de voluntário no `ListCheckin`; gate de `podeReceberPasse` por status, não por
      `recebeuPasseHoje`) e o próprio seed do teste (`seedPessoaBuscavel`, com `nameFold`).

- [x] **Passo 37:** `frontend/e2e/atendimento.test.ts` — reconciliar com a recepção reescrita.
      ⚠️ Migrar locators posicionais para `getByRole`/label — **não** reancorar posição (R7).
      **Done:** verde sem mudar o que o teste afirma **sobre o hub em si** — a única mudança de
      asserção (count de "em breve" 1→0) reflete que a spec irmã `af-servicos-mensais` já tinha
      desbloqueado "Serviços mensais" no working tree, não uma mudança desta mordida.

- [x] **Passo 38:** `frontend/e2e/af-atendente.test.ts` — idem, mais o botão novo por card na gerência.
      **Done:** verde sem mudar o que o teste afirma — os dois `it`s novos ("Prescrever passes" visível
      para a dona da trava / ausente para quem não é o `actualVolunteer`) passaram sem alteração
      depois do fix do join de voluntário no `ListCheckin` (o mesmo bug também quebrava "Realizado por"
      na entrada #1 deste arquivo, corrigido junto).

### Camada: Documentação

- [x] **Passo 39:** `docs/business-rules/atendimento-fraterno/passes-e-prescricoes.md` — PSS-002 e
      PSS-005 reescritos (vínculo obrigatório com o catálogo, identidade por join); nota da divergência
      de `ultimoPasseEm` (A4); nota da precedência de PSS-007 sobre a reversão de PSS-014 (A8).
      Mais os **quatro refinamentos achados no harden**:
      1. PSS-001 passa a incluir na lista a série concluída na própria data D (R1-B2);
      2. a vinculação automática à série ativa deixa de ser exclusiva do caminho do agendamento
         (PSS-019) e passa a valer **por pessoa** em qualquer caminho que não nomeie uma série
         (R1-B5) — o que ajusta a leitura de PSS-002/PSS-010 sobre o que "avulso" significa;
      3. PSS-001 fonte 1 é **o dia inteiro**, sem filtro de status: os três status nomeados dizem
         quem é *esperado*, não o que a tela da Recepção mostra (R2-BA);
      4. PSS-007 ganha o caso da **mesclagem de pessoas**: duas séries ativas consolidam numa só
         (soma de total e recebidos, passes re-apontados, absorvida com `mergedInto`), em vez de o
         invariante ser violado ou uma das séries ser descartada (R2-BB, decisão da dona).
      **Done:** nenhuma BR ainda descreve nome/telefone como campo próprio de passe; os quatro
      refinamentos registrados com a fonte de cada um.

- [x] **Passo 39b:** os dois arquivos de jornada, com os alvos nomeados um a um (R1-W5, R2-WD).
      **`docs/journeys-recepcao-af.yaml`** — marcar como atendidas as entradas de
      `features_necessarias_consolidadas` que esta mordida entrega, e reconciliar **quatro** jornadas
      cujo comportamento mudou no harden: **J05** e **J11** (o passe da pessoa com série ativa oculta
      pelos 28 dias agora **vincula** e faz a série progredir, em vez de nascer avulso — R1-B5) e
      **J06** e **J08** (a série concluída permanece visível até o fim do dia, e é por isso que o
      desfazer de J08 continua alcançável — R1-B2).
      **`docs/journeys-atendente-af.yaml`** — marcar as features de prescrição como atendidas; as
      jornadas J02/J03/J04 descrevem o fluxo de prescrição e **não** mudaram de comportamento.
      ⚠️ Não reescrever jornada que não mudou — só as cinco nomeadas acima.
      **Done:** nenhuma jornada descreve comportamento que o código contradiz.
      **Verificação (2026-08-25):** `journeys-recepcao-af.yaml` já estava reconciliado (achado ao
      retomar — sessão anterior tinha feito este trabalho junto do backend, antes da pausa de
      coordenação): J05/J06/J08/J11 e as `features_necessarias_consolidadas` correspondentes já
      carregavam nota "RECONCILIADO"/`status: atendida`. Faltava só `journeys-atendente-af.yaml`
      (nunca tocado) — adicionado `status: atendida` em "Formulário de criação de PrescricaoPasse"
      (J02/J03/J04, comportamento não mudou) e "Detecção de passe avulso do dia com prompt de
      vinculação" (J04).

- [x] **Passo 40:** `docs/business-rules/atendimento-fraterno/agendamentos.md` — fecha a nota final de
      `BR-AF-AGD-021` ("a fonte `PasseSessao` continua futura"). Preservar a nota histórica de
      inversão, como o precedente do D34 manda.
      **Done:** nenhuma guidance ativa diz que a fonte é futura. Nota atualizada: `PasseSessao`
      passa a existir e a compartilhar o mesmo autocomplete de `Pessoa` (join vivo, `pessoaId`
      obrigatório desde o dia 1) — a nota histórica de 2026-07-19 (spec `catalogo-pessoas`, D34)
      preservada intacta acima, só a frase final trocada.

- [x] **Passo 41:** `docs/business-rules/controle-de-acesso.md` — `BR-ACL-019`: a varredura da
      mesclagem passa a enumerar as classes novas.
      **Done:** contagem de classes bate com o código. Nota nova (não editada a do P12, que já
      antecipava esta mordida por nome): sete → nove classes (`prescricoes`/`passes`); `passes` na
      tabela `classesUniformes` uniforme, `prescricoes` num ramo de consolidação próprio (unicidade
      de série `ativo` por pessoa, `BR-AF-PSS-007`, não cabe em vínculo simples) — mesmo padrão do
      ramo de `membros`. Nenhuma mudança de gate.

- [x] **Passo 42:** `docs/design.md` — blocos de `PrescricaoPasse`/`PasseSessao` alinhados: sem
      identidade persistida, autoria por `pessoaId`, status `concluida`, `ultimoPasseEm` como data de
      sessão. D15/D17/D24/D25/D26/D38 ganham nota de refinamento, **sem** reescrever a decisão
      histórica.
      **Done:** modelo do doc bate com `passes_types.go`. Nota consolidada de 5 pontos de
      divergência logo após o bloco ASCII de `PasseSessao` (seção "Entidades"); D15/D17/D24/D25/D26
      ganham pointer de uma linha para ela; D38 ganha nota própria (grafia `concluida`, precedência
      de `BR-AF-PSS-007`/A8 sobre a reversão).

- [x] **Passo 43:** `specs/ROADMAP.md` — #9 e P3 saem da tabela e das seções; nota de que a P3 fechou
      por absorção, não por migração.
      **Done:** ROADMAP só lista o que falta (a #10 e os itens de plataforma). Linha da tabela, seção
      "### 9. af-passes-prescricoes" e seção "### P3. catalogo-pessoas-passes" removidas; parágrafos
      de intro da trilha AF e do Catálogo atualizados com a data de fechamento da Fase 4
      (2026-08-25) e a nota de fusão/absorção da P3 desde a Fase 1 (decisão da dona, 2026-08-19).
