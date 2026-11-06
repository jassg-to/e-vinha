# Tasks: agendamento-pessoa-obrigatoria (P7)

> Phase 2 output — implementation checklist.
> Cada step é atômico. Dependências e paralelização estão em Architect.md.

### Layer: Backend Types

- [x] Step 1: `backend/internal/atendimento/types.go` — `CreateAgendamentoPayload`: remove `Name
      string` e `Phone *string`; `PessoaID *string` → `PessoaID string` (obrigatório, sem
      ponteiro). `UpdateAgendamentoPayload`: remove `Name *string` e `Phone json.RawMessage`.
      Comentário de `Agendamento.Name`/`.Phone` atualizado para "populado por join no momento da
      leitura — nunca persistido em `agendamentos/{id}`" (os campos do struct continuam
      existindo, só muda a fonte). Done: `go build ./...` passa (assinaturas ainda vão quebrar
      `service.go` até o Step 2 — esperado, não é gate deste step).

### Layer: Backend

- [x] Step 2: `backend/internal/atendimento/service.go` — `snapToAgendamento()`: remove a leitura
      de `data["name"]`/`data["phone"]`. `agendamentoData()`: remove as chaves `"name"`/`"phone"`
      do map persistido. Novo: `const orfaoPlaceholder = "(pessoa não encontrada)"` e `func
      pessoaIdentity(snap *firestore.DocumentSnapshot) (name, phone string)` — mesmo idioma de
      `membros.pessoaInfoFromSnap` (`if snap == nil || !snap.Exists() { return orfaoPlaceholder,
      "" }`). Done: função nova compila e tem pelo menos um comentário citando o precedente em
      `membros/service.go`.
- [x] Step 3: `backend/internal/atendimento/service.go`, `CreateAgendamento()` — remove a linha
      `name := strings.TrimSpace(p.Name)` e a validação de `name` vazio que a segue (ambas
      referenciam `p.Name`, campo que o Step 1 já removeu de `CreateAgendamentoPayload` — sem
      remover essa linha o pacote não compila). O literal `novo := &Agendamento{Name: name, Date:
      p.Date, CreatedBy: pr.PessoaID}` perde o campo `Name: name` (fica só `Date`/`CreatedBy`;
      `Name` é preenchido depois, pós-join). Adiciona checagem pré-I/O:
      `strings.TrimSpace(p.PessoaID) == ""` → 400 pt-BR, na mesma posição onde a checagem de nome
      vazio estava (logo após `requireAtendimento`, antes de `validateDateFormat`). Dentro da
      transação, o `tx.Get(pessoas/{pessoaId})` deixa de estar dentro de `if novo.PessoaID != ""`
      — roda sempre. Depois do check de `mergedInto`, adiciona `novo.Name, novo.Phone =
      pessoaIdentity(pessoaSnap)`. A string de audit (`"agendamento criado: "+novo.Name+...`)
      passa a usar esse valor. Done: `go build ./...` limpo (prova que `p.Name` não sobrevive);
      `go vet ./...` limpo; nenhuma referência a `p.Name`/`novo.Name` (payload) sobrevive nesta
      função além do uso pós-join.
- [x] Step 4: `backend/internal/atendimento/service.go`, `ListAgendamentos()` — depois de montar
      o slice via `snapToAgendamento`, monta `refs []*firestore.DocumentRef` só para os
      agendamentos com `PessoaID != ""`, guardando o índice original de cada ref num slice
      paralelo (`Doc("")` não é uma ref válida — pular, não tentar). Faz `s.fs.GetAll(ctx, refs)`
      em lote (zero leitura por documento em loop). Inicializa todo `Agendamento` com
      `orfaoPlaceholder`/`""` e sobrescreve só os índices resolvidos com `pessoaIdentity(snap)`.
      Done: revisão manual confirma que nenhum `tx.Get`/`.Get()` roda dentro de um `for` sobre
      agendamentos (só o `GetAll` em lote).
- [x] Step 5: `backend/internal/atendimento/service.go`, `UpdateAgendamento()` — remove **as duas**
      referências a `p.Name` (campo que o Step 1 já removeu de `UpdateAgendamentoPayload` — sem
      remover ambas o pacote não compila): a validação no topo da função (`if p.Name != nil &&
      strings.TrimSpace(*p.Name) == "" { ...nome não pode ser vazio... }`) **e** a aplicação mais
      abaixo (`if p.Name != nil { ag.Name = strings.TrimSpace(*p.Name) }`). Remove também o bloco
      `phonePresent`/`phoneValue` sobre `ag` (campo não existe mais no payload). Dentro da
      transação, logo após `ag := snapToAgendamento(snap)`, lê `pessoas/{ag.PessoaID}` via `tx.Get`
      só se `ag.PessoaID != ""` (senão deixa `pessoaSnap` como `nil` — não pula a chamada de
      `pessoaIdentity` em si), tolerando `NotFound` (`err != nil && status.Code(err) !=
      codes.NotFound` — mesmo padrão de `membros.GetMembro`/`RenovarMembro`). Em **ambos** os
      casos (`PessoaID == ""` ou tombstone/`NotFound`), popula `ag.Name, ag.Phone =
      pessoaIdentity(pessoaSnap)` — `pessoaIdentity(nil)` devolve `orfaoPlaceholder`/`""` (nil-safe
      por definição do Step 2), consistente com o placeholder que `ListAgendamentos` (Step 4) já
      usa para o mesmo caso. Sem essa chamada incondicional, um agendamento legado com
      `PessoaID == ""` editado via PATCH voltaria `Name == ""` (string vazia) em vez do
      placeholder — divergindo do que a mesma listagem mostraria para o mesmo registro. Isso
      alimenta a string de audit (`"agendamento editado: "+ag.Name+...`). Done: `go build ./...`
      limpo em todo o pacote
      `atendimento`.

### Layer: Backend Tests

- [x] Step 6: `backend/internal/atendimento/service_test.go` — remove
      `TestCreateAgendamento_EmptyName` e `TestUpdateAgendamento_EmptyName`. Adiciona
      `TestCreateAgendamento_MissingPessoaId_Returns400` (client `nil`, payload sem `PessoaID`,
      espera 400 pré-I/O). Atualiza todo `CreateAgendamentoPayload{...}` restante (removendo o
      campo `Name`, que não existe mais no tipo — o compilador aponta cada ocorrência) para
      incluir `PessoaID: strPtr("qualquer-id")` — **inclusive `TestCreateAgendamento_
      InvalidDateFormat`** (linha ~69, hoje sem `PessoaID`): sem o campo, esse teste passa a
      receber 400 de "pessoaId obrigatório" em vez de 400 de "data inválida" — verde pela razão
      errada, deixa de provar o que o nome promete. Todo teste de validação de data/slot/walkin
      precisa de `PessoaID` presente para não cair no 400 novo antes de exercitar o que testam.
      Renomeia `TestCreateAgendamento_WithPessoaId_NameValidationStillFirst` para uma versão que
      prova ordem com a validação de **data** (não mais nome, que não existe) — ex.
      `TestCreateAgendamento_WithPessoaId_DateValidationStillFirst`. Done: `go test ./internal/
      atendimento/...` verde sem emulator (`go test -run TestCreateAgendamento -run
      TestUpdateAgendamento ./internal/atendimento/...`).
- [x] Step 7: `backend/internal/atendimento/handler_test.go` — nos corpos JSON crus de
      `TestHandler_CreateAgendamento_NoUID_Returns403` e
      `TestHandler_CreateAgendamento_WithPessoaId_DecodesAndReaches403`, troca `"name": "Maria"`
      por só os campos do contrato novo (`pessoaId`, `date`, `slot`). Done: os dois testes
      continuam verdes (403, não 400) — Go ignora chave desconhecida no decode, então isto é
      alinhamento de contrato, não correção de bug.
- [x] Step 8: `backend/internal/atendimento/agendamento_integration_test.go` — adiciona helper
      `func seedPessoa(t *testing.T, client *firestore.Client, name, phone string) string` (cria
      doc em `pessoas` com `name`/`nameFold`/`phone`/`phoneKey`, devolve o ID). Atualiza **todo**
      `CreateAgendamentoPayload{Name: "...", ...}` existente nos testes que não testam identidade
      (`ThirdInSameSlot`, `CancelAgendamento_FreesSlot`, `AuditInSameTx`,
      `MovingToFullSlot_Returns409`, `RevalidatesExcludingSelf`, `UncancelIntoFullSlot_Returns409`,
      `ListAgendamentos_FromOnwardIncludesFuture`, `UpdateAgendamento_NonExistent_Returns404`,
      `CreatedByIsPessoaID`) para `PessoaID: seedPessoa(t, client, "...", "")` — removendo `Name`
      do payload.

      **Três testes adicionais têm `CreateAgendamentoPayload{Name: "...", PessoaID: strPtr(...),
      ...}` que o Step 8 original não cobria** (já têm `PessoaID` válido — só o campo morto
      `Name` precisa sair, sem precisar de `seedPessoa`, já que criam a `Pessoa` diretamente via
      `pref.Set` no próprio corpo do teste): `TestIntegration_CreateAgendamento_
      WithValidPessoaId_Links` (linha ~426), `TestIntegration_CreateAgendamento_
      WithMissingPessoaId_Returns400`/renomeado (linha ~457), `TestIntegration_CreateAgendamento_
      PessoaTombstoned_Returns400` (linha ~495). Remove `Name: "..."` dos três.

      Renomeia `TestIntegration_CreateAgendamento_WithMissingPessoaId_Returns400` →
      `TestIntegration_CreateAgendamento_PessoaIdInexistente_Returns400` (o nome antigo colide
      semanticamente com o Step 6).

      **`TestIntegration_UpdateAgendamento_RevalidatesExcludingSelf` (linha ~203-232) quebra
      semanticamente, não só mecanicamente:** o teste faz `svc.UpdateAgendamento(..., a.ID,
      atendimento.UpdateAgendamentoPayload{Name: strPtr("A Editado")})` e depois assere
      `updated.Name != "A Editado"` — `Name` não existe mais em `UpdateAgendamentoPayload` (Step
      1), então tanto o payload quanto a asserção precisam mudar de verdade, não só perder um
      campo. Troca o campo patchado por algo inofensivo que não IDêntico slot/date/status — ex.
      `UpdateAgendamentoPayload{Notes: json.RawMessage(`+"`"+`"nota qualquer"`+"`"+`)}` — e troca a
      asserção para provar a mesma coisa que o teste sempre provou (revalidação exclui o próprio
      doc da contagem do slot): `err != nil` deveria ser `nil` (o PATCH não deve ser rejeitado por
      capacidade, já que A é o próprio doc do slot cheio) em vez de comparar `.Name`. Mantém o
      comentário "Edita A ... sem mudar date/slot/status — slot já está 2/2, mas A é o próprio
      doc" — só troca o que é editado e o que é comparado.

      `TestIntegration_UpdateAgendamento_NonExistent_Returns404` (linha ~339) usa
      `UpdateAgendamentoPayload{Name: strPtr("Qualquer")}` só para ter *algum* campo no PATCH —
      troca por qualquer campo que ainda exista no tipo (ex. `Status: strPtr("cancelado")`); o
      valor não importa, o `tx.Get` falha com `NotFound` antes de examinar qualquer campo.

      Done: `go build ./...` limpo (prova que nenhum `Name`/`Phone` de payload sobrevive nos
      testes); `go test ./internal/atendimento/...` verde **com** emulador rodando (`just test` ou
      `FIRESTORE_EMULATOR_HOST=localhost:8080 go test -p 1 ./internal/atendimento/...`).
- [x] Step 9: `backend/internal/atendimento/agendamento_integration_test.go` — novo teste
      `TestIntegration_ListAgendamentos_JoinsPessoaIdentity`: semeia uma `Pessoa` com nome/telefone
      conhecidos, cria um `Agendamento` vinculado a ela, chama `ListAgendamentos`, e assere que o
      `name`/`phone` retornados vêm da `Pessoa` — inclusive depois de mudar o nome da `Pessoa` via
      escrita direta no doc entre a criação do agendamento e a listagem (prova que não é
      snapshot). Done: teste passa e falha propositalmente se `snapToAgendamento` voltar a ler
      `name` do doc (checar manualmente comentando o Step 4 antes de commitar, se quiser
      confiança extra — opcional).
- [x] Step 10: `backend/internal/atendimento/agendamento_integration_test.go` — novo teste
      `TestIntegration_ListAgendamentos_PessoaIdVazioOuOrfao_MostraPlaceholder`: cria um
      `Agendamento` com `pessoaId == ""` (escrita direta no Firestore, simulando dado
      pré-lançamento) e outro com `pessoaId` apontando para um doc inexistente; chama
      `ListAgendamentos` e assere que ambos aparecem na lista com `name ==
      "(pessoa não encontrada)"`, sem erro na query em lote. Um dos dois casos existentes já cobre
      `refs` parcialmente vazio (nem todo item tem ref válida) — cobre também, num terceiro caso
      ou variante, uma lista onde **nenhum** agendamento tem `pessoaId` válido (`refs` monta com
      tamanho zero): é exatamente o formato do dataset de desenvolvimento pré-lançamento hoje (ver
      Analyst.md, dado descartável) e o caminho mais provável de bater em produção-de-fato no dia
      1 pós-deploy. Done: teste cobre os dois casos do Edge Case da Analyst (vazio e órfão) numa
      função só ou em duas funções irmãs — decisão do Coder; inclui o caso `refs` totalmente
      vazio.
- [x] Step 11: `backend/internal/atendimento/agendamento_integration_test.go` — novo teste
      `TestIntegration_UpdateAgendamento_AuditUsaNomeDaPessoaAtual`: semeia uma `Pessoa`, cria um
      `Agendamento` vinculado, muda o nome da `Pessoa` via escrita direta, faz um `PATCH` (ex.
      mudar `status`), e assere que a mensagem de audit da edição contém o nome **atual** da
      `Pessoa`, não o nome de quando o agendamento foi criado. Done: teste passa; prova a
      afirmação do Analyst "nunca de um snapshot gravado no próprio documento".

### Layer: Frontend Types/API

- [x] Step 12: `frontend/src/lib/api.ts` — `CreateAgendamentoPayload`: remove `name: string` e
      `phone?: string`; `pessoaId?: string` → `pessoaId: string` (obrigatório).
      `UpdateAgendamentoPayload`: remove `name?: string` e `phone?: string | null`. Done: `npm run
      check` aponta os call-sites que ainda passam `name`/`phone` (esperado — corrigidos nos
      Steps 17-19).
- [x] Step 13: `frontend/src/lib/types.ts` — comentário de `Agendamento.pessoaId` atualizado:
      `"" = sem vínculo"` deixa de ser descrito como estado normal — vira nota de que só ocorre em
      dado legado pré-lançamento, não em registros criados depois desta mordida. Done: comentário
      revisado, sem mudança de tipo (`pessoaId: string` continua string simples).

### Layer: Frontend Component

- [x] Step 14: `frontend/src/lib/components/pessoas/PessoaPicker.svelte` — nova prop
      `requireVinculo?: boolean` (default `false`). Quando `requireVinculo && pessoaId === "" &&
      (name.trim() !== "" || phone.trim() !== "")`, renderiza um parágrafo de aviso (mesmo padrão
      visual do `.vinculo` existente, cor de erro/`--m3-scheme-error` em vez de `primary`) tipo
      "Selecione ou crie uma pessoa do catálogo para continuar". **Não muda a semântica da prop
      `required` existente** (continua só o `TextField` de nome) — outros consumidores do
      componente (vínculo de login no admin) ficam inalterados por omitirem `requireVinculo`. Na
      declaração da prop, adiciona um comentário curto avisando que ela é só feedback visual — o
      bloqueio real de submit é responsabilidade do form consumidor (guard manual
      `if (xPessoaId === "")`, ver Steps 16-17); um 4º consumidor futuro que ligue
      `requireVinculo` sem replicar o guard manual teria aviso visível mas submit não bloqueado
      (Architect Risks §5). Done: `npm run check` limpo; visual confirmado manualmente ou via
      Step 15.

### Layer: Frontend Component Tests

- [x] Step 15: `frontend/src/lib/components/pessoas/PessoaPicker.test.ts` — novos casos:
      `requireVinculo=true` + nome preenchido + `pessoaId` vazio → aviso visível;
      `requireVinculo=true` + `pessoaId` resolvido (após selecionar sugestão) → aviso não
      aparece/some; `requireVinculo` omitido (default false) → nenhum aviso em nenhum cenário,
      igual ao comportamento pré-P7 (prova de não-regressão para os outros consumidores). Done:
      `npm run test-web` (ou `vitest run` do arquivo) verde; coverage do componente não cai abaixo
      do threshold de 70% (testing.md §6).

### Layer: Frontend Routes

- [x] Step 16: `frontend/src/routes/(app)/atendimento/recepcao/+page.svelte` — `PessoaPicker` do
      walk-in ganha `requireVinculo`. `submitWalkin`: guard novo `if (walkinPessoaId === "") {
      snackbarStore.show({text: "Selecione ou crie uma pessoa para continuar.", severity:
      "error"}); return; }` antes de montar o payload (mesmo padrão do guard existente de
      `walkinDate === ""`). Payload deixa de enviar `name`/`phone` (só `pessoaId`, `date`,
      `walkin`, `notes`). `gotoNovoPrefill`: adiciona `if (ag.pessoaId) params.set("pessoaId",
      ag.pessoaId)`. Done: `npm run check` limpo; fluxo manual (ou Step 19/20) confirma que
      Encaixe sem vínculo não submete.
- [x] Step 17: `frontend/src/routes/(app)/atendimento/agendamentos/+page.svelte` — mesmo
      tratamento do Step 16 nos formulários de **walk-in** e **"novo agendamento"**
      (`requireVinculo`, guard de submit, payload sem `name`/`phone`). `onMount`: lê `pessoaId` do
      query param (`novoPessoaId = params.get("pessoaId") ?? ""`) junto de `nome`/`telefone`.
      `handleRemarcar`: seta `novoPessoaId = ag.pessoaId` junto de `novoName`/`novoPhone`. Done:
      `npm run check` limpo; os dois forms (walk-in, novo) bloqueiam submit sem vínculo.
- [x] Step 18: `frontend/src/routes/(app)/atendimento/agendamentos/+page.svelte` — form de
      **edição** (`submitEdit`/`handleEditar`): remove os `TextField` de nome e telefone e as
      atribuições `editName = ag.name` / `editPhone = ag.phone` em `handleEditar`.
      `UpdateAgendamentoPayload` montado em `submitEdit` deixa de incluir `name`/`phone`. Done:
      `npm run check` limpo; editar um agendamento existente não mostra mais campos de nome/
      telefone — só status/data/slot/observação.

### Layer: E2E

- [x] Step 19: `frontend/e2e/atendimento.test.ts` — reescreve os três testes que hoje preenchem só
      o nome e submetem sem vínculo: `"registra encaixe, confirma chegada e abre consulta
      seguinte pré-preenchida"`, `"cria agendamento regular pelo date picker..."` e `"Remarcar só
      marca o original..."`. Cada um passa a clicar em `page.getByRole("button", { name: /^Criar/
      })` (ou selecionar uma sugestão, conforme o caso) **antes** de clicar em
      "Registrar"/"Criar agendamento" — resolvendo um `pessoaId` de verdade, igual ao padrão já
      usado em `catalogo-pessoas.test.ts`/`pessoas-merge.test.ts` (que não quebram, servem de
      referência). Done: `just e2e` (ou o comando equivalente do Playwright) verde nos três
      testes.
- [x] Step 20: `frontend/e2e/atendimento.test.ts` — novo teste: preenche o nome no form de
      Encaixe, **não** clica em "Criar"/seleciona sugestão, clica em "Registrar" e assere que o
      agendamento não aparece na lista (ou que o form continua aberto) — prova o guard de
      `requireVinculo` end-to-end. Done: teste novo passa; falha propositalmente se o guard do
      Step 16 for removido (checar manualmente antes de commitar, opcional).

### Layer: Documentation

- [x] Step 21 — Atualizar business rules e nota de blocker (Round 2 do harden — a regra
      canônica hoje documenta o comportamento oposto ao que esta mordida entrega).
  - `docs/business-rules/atendimento-fraterno/agendamentos.md` — **BR-AF-AGD-021** (linha ~91,
    seção "Autocomplete de Nome e Telefone") hoje diz "o `Agendamento` referencia a `Pessoa` via
    `pessoaId` (`""` = sem vínculo), mantendo `name`/`phone` como snapshot do módulo". Reescrever
    para refletir P7: `pessoaId` obrigatório na criação (sem `""` para registros novos — dado
    pré-P7 com `pessoaId == ""` é legado, tratado com placeholder, não um estado válido para
    escrita futura); `name`/`phone` deixam de ser snapshot do módulo e passam a ser leitura viva
    (join) da `Pessoa` vinculada no momento da resposta, nunca gravados em
    `agendamentos/{id}`. Manter a nota do parágrafo sobre `catalogo-pessoas-merge` reapontando
    `pessoaId` — isso não muda. **BR-AF-AGD-010** (linha ~41) — "atalho pré-preenchido com nome e
    telefone do atendido" ganha menção a `pessoaId` (o atalho Remarcar/Consulta Seguinte passa a
    levar o vínculo também, não só texto solto).
  - `specs/STATE.md` — B-001 (linha ~512, `af-agendamentos-atendente` #8b suspensa) recebe uma
    linha adicional na seção **Retomada**: o `grounding pass` já mandatado ali precisa considerar
    que a P7 (`agendamento-pessoa-obrigatoria`) mudou o contrato de `CreateAgendamentoPayload`
    (`pessoaId` obrigatório, `name`/`phone` removidos do payload e do documento) depois que a
    #8b foi congelada — a spec frozen da #8b provavelmente cita o contrato antigo.
  - Validation: `grep -n "AGD-021\|AGD-010" docs/business-rules/atendimento-fraterno/agendamentos.md`
    mostra o texto atualizado; `grep -n "B-001" -A10 specs/STATE.md` mostra a nova linha em
    Retomada; `cd frontend && npm run lint` (nenhuma string de UI mudou nesta mordida, mas roda
    por hábito já que o step toca markdown adjacente ao código).
