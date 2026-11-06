# Tasks: Limite de 2 por slot do AF vira aviso

> Saída da Fase 2: checklist de implementação.
> Cada passo é atômico: um arquivo (ou um ajuste de comentário no mesmo assunto), uma mudança, uma verificação.
> Decisões (D1–D7), dependências e paralelização estão em Architect.md. Os números de linha são aproximados: localize pelo texto citado.
> Os comandos são sempre `just <recipe>`. Pipeline Medium: depois de tudo verde, Fase 5 (`sdd-avaliador`).

### Camada: Backend: `atendimento` (D1)

- [x] **Passo 1: `backend/internal/atendimento/types.go`**: remover três coisas:
  - o bloco de comentário + `const MsgSlotLotado = "esse horário já tem 2 agendamentos — escolha outro slot"` (L23–29);
  - em `CreateAgendamentoPayload`, o comentário "Force ignora BR-AF-AGD-003 ..." + `Force bool \`json:"-"\`` (L155–163);
  - em `UpdateAgendamentoPayload`, o comentário "Force ignora BR-AF-AGD-003 na revalidação ..." + `Force bool \`json:"-"\`` (L194–199).
  Não tocar em nenhum outro campo. O pacote `importacao` deixa de compilar até o Passo 3, e isso é esperado: ainda não rodar `go vet`.

- [x] **Passo 2: `backend/internal/atendimento/service.go`**:
  - (a) Remover a função `countActiveInSlot` inteira, com o doc-comment (~L329–347).
  - (b) Em `CreateAgendamento`, remover o comentário "Emergencial não participa da capacidade de (date, slot) ..." e o bloco `if !p.Walkin && !p.Emergency && !p.Force { snaps, err := tx.Documents(...date...).GetAll() ... MsgSlotLotado ... }` inteiro (~L586–600). A linha seguinte (`ref := s.fs.Collection(collection).NewDoc()`) e tudo depois, incluindo o `tx.Create` do audit, ficam **iguais**.
  - (c) Em `UpdateAgendamento`, dentro de `if ag.Slot != "" && ag.Status != StatusCancelado { ... }`, remover só o bloco `if !p.Force { snaps ... countActiveInSlot(snaps, ag.Slot, id) >= 2 ... MsgSlotLotado }` (~L1100–1108). As checagens `isWednesday` e `validSlots` dentro do mesmo `if` **ficam**.
  - (d) Reescrever o doc-comment de `UpdateAgendamento` (~L763–767) para:
    ```go
    // UpdateAgendamento aplica um patch parcial. Revalida quarta-feira + slot
    // válido (BR-AF-AGD-001/002) sempre que o estado RESULTANTE conta para o
    // slot (slot != "" && status != cancelado) — cobre mudança de date, de slot
    // e o caminho cancelado→ativo. Capacidade do (date, slot) NÃO é mais
    // validada aqui: BR-AF-AGD-003 virou aviso de UI (AD-072).
    ```
  - Done: `grep -n "countActiveInSlot\|MsgSlotLotado\|p.Force" backend/internal/atendimento/service.go` não retorna nada. `firestore` continua importado (outros usos). Se o compilador apontar algum import sem uso, remover.

### Camada: Backend: importador (D3)

- [x] **Passo 3: `backend/internal/importacao/executor_atendimento.go`** (`Escrever`, ~L136–170):
  - Trocar o literal do Aviso por exatamente:
    `"%s/%q linha %d: sem horário reconhecível — slot %s atribuído (AD-055)",`
    (mesmos quatro argumentos: `a.Coord.Arquivo, a.Coord.Aba, a.Coord.Linha, slotForcadoSemHorario`).
  - No `CreateAgendamentoPayload{...}`, remover a linha `Force: a.HorarioForcado,`.
  - Substituir o bloco `if err != nil { // "Terceiro agendamento..." var httpErr ... MotivoSlotLotado ... continue } return fmt.Errorf(...) }` por só:
    ```go
    if err != nil {
        return fmt.Errorf("importacao: criando agendamento em %s: %w", a.Data, err)
    }
    ```
  - No `UpdateAgendamentoPayload{ Status: &status, Force: a.HorarioForcado }`, deixar só `Status: &status`.
  - Se `errors` ficar sem uso no arquivo, remover do import.
  - Done: `grep -n "Force\|MsgSlotLotado\|MotivoSlotLotado\|limite de 2" backend/internal/importacao/executor_atendimento.go` vazio.

- [x] **Passo 4: `backend/internal/importacao/coordenada.go`**:
  - Remover a linha `MotivoSlotLotado = "terceiro agendamento no mesmo horário — só 2 agendamentos por slot"` (L28). Rodar `gofmt` para realinhar o bloco `const`.
  - No comentário ~L42, trocar `Mesmo padrão de MotivoReservaSemItem/MotivoSlotLotado —` por `Mesmo padrão de MotivoReservaSemItem —`.

- [x] **Passo 5: `backend/internal/importacao/executor_membros.go`**: no comentário de `Escrever` (~L70–71), trocar `mesmo padrão de MsgReservaSemItem/\n// MsgSlotLotado.` por `mesmo padrão de MsgReservaSemItem.` (pode refluir a quebra de linha).

- [x] **Passo 6: comentários de `HorarioForcado`** (só comentário, mesmo assunto, dois arquivos):
  - `backend/internal/importacao/atendimento.go` (~L79–84): o comentário do campo passa a ser:
    ```go
    // HorarioForcado marca uma linha SEM horário reconhecível (não-walkin)
    // cujo Slot foi atribuído para slotForcadoSemHorario em vez de recusada
    // (AD-055) — o escritor usa isto só para gerar o Aviso correspondente.
    // Capacidade do slot não é mais barreira (AD-072), então não há bypass.
    ```
  - `backend/internal/importacao/atendimento_test.go` (~L50–55): no comentário de `TestParseAtendimentoAF_SemHorarioNaoWalkin_ForcaSlotPadrao`, trocar `para o escritor saber que\n// precisa Force:true (ignora BR-AF-AGD-003) e o relatório saber que precisa\n// avisar.` por `para o relatório saber que precisa avisar.` O corpo do teste não muda.

- [x] **Passo 7: gate de compilação**: `just vet`. Depois, varredura de órfãos: `grep -rn "MsgSlotLotado\|MotivoSlotLotado\|countActiveInSlot\|ignorando o limite" backend/` precisa voltar **vazio**. `grep -rn "\.Force\b\|Force:" backend/internal/atendimento backend/internal/importacao/executor_atendimento.go` também vazio (o `Force` do `almoco` e o `executor_almoco.go` continuam e **não** se tocam).

### Camada: Backend: testes

- [x] **Passo 8: `backend/internal/atendimento/agendamento_integration_test.go`**:
  - `TestIntegration_CreateAgendamento_ThirdInSameSlot_Returns409` vira **`TestIntegration_CreateAgendamento_TerceiroEQuartoNoMesmoSlot_Aceita`**. Mantém o setup (2 em `18:10`). O 3º e um 4º `CreateAgendamento` no mesmo `(date, "18:10")` devem voltar `err == nil` (`t.Fatalf` se não). Depois, `svc.ListAgendamentos(ctx, atendimentoRoles(), date, false)` precisa ter **4** itens com `Slot == "18:10"` (Q4: sem teto). Doc-comment: `// BR-AF-AGD-003 virou aviso de UI (AD-072): a API aceita o 3º e o 4º no mesmo (date, slot).`
  - `TestIntegration_CancelAgendamento_FreesSlot`: **remover** o teste inteiro. A premissa "cancelar libera vaga" deixou de existir no backend. A semântica "cancelado não conta" agora está coberta no Vitest de `ocupacaoSlot` (Passo 11).
  - `TestIntegration_UpdateAgendamento_MovingToFullSlot_Returns409` vira **`TestIntegration_UpdateAgendamento_MoverParaSlotComDois_Aceita`**. Mesmo setup e mesmo PATCH. Troca `expectHTTPError(t, err, 409)` por: `err == nil` e o retorno com `Slot == "19:30"` e `Date == date`. Comentário: `// AD-072: mover para um slot que já tem 2 é aceito (o aviso é só de UI).`
  - `TestIntegration_UpdateAgendamento_RevalidatesExcludingSelf` vira **`TestIntegration_UpdateAgendamento_NotasNumSlotComDois_Aceita`**. Corpo igual. Doc-comment reescrito: `// Editar só notas de um agendamento num slot com 2 continua aceito (regressão; desde AD-072 não há mais contagem no backend).` O comentário interno "slot já está 2/2, mas A é o próprio doc" passa a ser "slot com 2 — edição aceita".
  - `TestIntegration_UpdateAgendamento_UncancelIntoFullSlot_Returns409` vira **`TestIntegration_UpdateAgendamento_ReativarNumSlotComDois_Aceita`**. Mesmo setup. Troca o `expectHTTPError(t, err, 409)` final por `err == nil` e retorno com `Status == "agendado"`. Doc-comment e comentário interno: `// AD-072: reativar um cancelado num slot com 2 ativos é aceito (antes: 409, R1-B1 do af-recepcao-base).`
  - Se `expectHTTPError`/`json` ficarem sem uso no arquivo, o compilador avisa. Conferir (`expectHTTPError` mora em outro arquivo do pacote e provavelmente continua usado).

- [x] **Passo 9: `backend/internal/importacao/importacao_integration_test.go`**: adicionar `TestIntegration_Executar_AF_SlotComTresOuMais_SemRecusaNemAvisoDeOcupacao`:
  - Monta uma `FonteLida` de Atendimento no idioma de `fonteAtendimentoSimples` (`snapshotDeCelulas` com abas `"AF 2026"` + `"Passe 2026"`, `mesclarCelulas(celulasAFMinimas, ...)`, `celulasPasseMinimas`) com **4** linhas de dado, todas `D = "2026-06-24"` (quarta), nomes e telefones distintos (`+1514555010N`):
    - linhas 3, 4 e 5: `E = "6:10 PM - 6:35 PM"` (→ `18:10`);
    - linha 6: `E` vazio (sem horário → forçado para `18:10`, AD-055).
  - `limparTudoParaIntegracao`. Depois `rel, err := executarSimples(t, client, FonteAtendimento, fonteLida, nil)`. Exigir `err == nil` e `rel.Status == "concluida"`.
  - Asserções:
    - `rel.Contagens["agendamentos"] == 4`;
    - nenhuma `rel.Recusas[i].BR == "BR-AF-AGD-003"`;
    - **exatamente um** item de `rel.Avisos` contém `"sem horário reconhecível"`, e ele é **igual** a `fmt.Sprintf("%s/%q linha %d: sem horário reconhecível — slot %s atribuído (AD-055)", <arquivo da coordenada>, "AF 2026", 6, "18:10")`. Para o arquivo, usar o mesmo valor que a coordenada recebe no fluxo `executarSimples`. Se não for óbvio, asserir `strings.HasSuffix(aviso, "linha 6: sem horário reconhecível — slot 18:10 atribuído (AD-055)")`;
    - nenhum item de `rel.Avisos` contém `"limite"`;
    - `client.Collection("agendamentos").Documents(ctx).GetAll()` → 4 docs, todos com `slot == "18:10"`.
  - Gate: `just test-emu` (suíte inteira contra o emulador. `just test` sem emulador pula integração e daria falso verde).

### Camada: Frontend: lógica pura (D4/D5)

- [x] **Passo 10: criar `frontend/src/lib/ocupacaoSlot.ts`**. Cabeçalho: comentário curto citando AD-072 e que isto fica em `$lib` por causa do coverage, no mesmo idioma do topo de `$lib/checkin.ts`. Exporta exatamente:
  ```ts
  import type { Agendamento } from "$lib/types";

  // BR-AF-AGD-003 (AD-072): recomendado, não imposto. Fixo (Q3a).
  export const LIMITE_RECOMENDADO_POR_SLOT = 2;

  // Conta agendamentos não-cancelados no (date, slot), excluindo excludeId.
  // slot "" (walk-in/emergencial) nunca conta → 0.
  export function contarOcupacaoSlot(
    agendamentos: Pick<Agendamento, "id" | "date" | "slot" | "status">[],
    date: string,
    slot: string,
    excludeId: string | null,
  ): number;

  export interface EstadoSlot {
    date: string;
    slot: string;
    status: string;
  }

  // true quando a edição COLOCA o registro no (date, slot) resultante:
  // resultante conta (slot !== "" && status !== "cancelado") E
  // (date mudou || slot mudou || original.status === "cancelado").
  export function edicaoEntraNoSlot(
    original: EstadoSlot,
    resultante: EstadoSlot,
  ): boolean;
  ```
  O coder implementa os dois corpos (filtro + contagem; expressão booleana acima). Nada de import de store/componente.

- [x] **Passo 11: criar `frontend/src/lib/ocupacaoSlot.test.ts`** (Vitest, `describe` por função). Casos mínimos:
  - `contarOcupacaoSlot`: lista vazia → 0; 2 no slot → 2; 2 no slot + 1 `cancelado` → 2; status `remarcado`/`realizado`/`no-show` contam; slot diferente não conta; date diferente não conta; `excludeId` exclui o próprio; `slot === ""` → 0 mesmo com walk-ins no dia.
  - `edicaoEntraNoSlot`: só notas (date/slot/status iguais, ativo) → false; mudou date → true; mudou slot → true; cancelado → agendado mesmo slot → true; resultante `cancelado` → false; resultante slot `""` → false; walk-in (slot `""`) → slot `"18:10"` → true; `agendado` → `confirmado` no mesmo slot → false.
  - `LIMITE_RECOMENDADO_POR_SLOT === 2`.
  - Gate: `just test-web`.

### Camada: Frontend: tela `/atendimento/agendamentos` (D4/D5/D6)

- [x] **Passo 12: `frontend/src/routes/(app)/atendimento/agendamentos/+page.svelte`, form Novo**:
  - Imports: `formatDateBR` junto de `todayLocalISO` (de `$lib/format`); `contarOcupacaoSlot`, `LIMITE_RECOMENDADO_POR_SLOT` (e `edicaoEntraNoSlot`, para o Passo 13) de `$lib/ocupacaoSlot`.
  - Estado novo, logo abaixo de `confirmandoNovoTrava`:
    ```ts
    // Aviso de slot acima do recomendado (BR-AF-AGD-003, AD-072): confirmação
    // em dois passos amarrada a (date|slot) — mudar data/horário descarta.
    let novoSlotAvisoChave = $state<string | null>(null);
    let novoSlotAvisoQtd = $state(0);
    let confirmandoNovoSlot = $derived(
      novoSlotAvisoChave !== null &&
        novoSlotAvisoChave === `${novoDate}|${novoSlot}`,
    );
    ```
  - Zerar `novoSlotAvisoChave = null;` ao lado de **toda** linha `confirmandoNovoTrava = false;` do arquivo (conferir com grep: `openNovoForm`, `closeNovoForm`, sucesso de `submitNovo`, `handleRemarcar` se tiver, e os outros abridores de form).
  - Em `submitNovo`, logo **depois** do bloco `if (novoTravaParaTerceiro && !confirmandoNovoTrava) { ... return; }` e **antes** de `novoSubmitting = true; try {`:
    ```ts
    if (!novoEmergencial && !confirmandoNovoSlot) {
      novoSubmitting = true;
      let qtd = 0;
      try {
        const doDia = await api.listAgendamentos(novoDate);
        qtd = contarOcupacaoSlot(doDia, novoDate, novoSlot, null);
      } catch {
        // Aviso é consultivo (AD-072, Architect D4): falha na consulta não
        // bloqueia — a API aceita de qualquer forma.
        qtd = 0;
      } finally {
        novoSubmitting = false;
      }
      if (qtd >= LIMITE_RECOMENDADO_POR_SLOT) {
        novoSlotAvisoQtd = qtd;
        novoSlotAvisoChave = `${novoDate}|${novoSlot}`;
        return;
      }
    }
    ```
  - Markup: logo depois do `{#if confirmandoNovoTrava}...{/if}` do form Novo:
    ```svelte
    {#if confirmandoNovoSlot}
      <div class="aviso-trava">
        <p class="aviso-texto">
          O horário {novoSlot} de {formatDateBR(novoDate)} já tem {novoSlotAvisoQtd}
          agendamentos — o recomendado é no máximo {LIMITE_RECOMENDADO_POR_SLOT}. Você
          pode salvar mesmo assim.
        </p>
      </div>
    {/if}
    ```
    Atenção: o texto precisa renderizar como `já tem 2 agendamentos — o recomendado é no máximo 2` numa linha lógica (o e2e casa por regex). Evitar quebra entre `{novoSlotAvisoQtd}` e `agendamentos` que gere espaço duplo ou nenhum espaço. O whitespace do Svelte colapsa para um espaço, então está OK.
  - Rótulo do botão de submit: `{confirmandoNovoTrava || confirmandoNovoSlot ? "Confirmar e salvar" : "Criar agendamento"}`.
  - Sem CSS novo (reusa `.aviso-trava`/`.aviso-texto`).

- [x] **Passo 13: mesmo arquivo, form Editar**:
  - Estado novo, perto de `editPlannedVolunteerOriginal`:
    ```ts
    let editDateOriginal = $state("");
    let editSlotOriginal = $state("");
    let editStatusOriginal = $state("");
    let editSlotAvisoChave = $state<string | null>(null);
    let editSlotAvisoQtd = $state(0);
    let confirmandoEditSlot = $derived(
      editSlotAvisoChave !== null &&
        editSlotAvisoChave === `${editDate}|${editSlot}|${editStatus}`,
    );
    ```
  - `handleEditar`: depois de `editStatus = ag.status;`, preencher `editDateOriginal = ag.date; editSlotOriginal = ag.slot; editStatusOriginal = ag.status;`. Ao lado de `confirmandoEditTrava = false;`, pôr `editSlotAvisoChave = null;`. Fazer o mesmo em **toda** outra linha `confirmandoEditTrava = false;` (sucesso de `submitEdit`) e em `fecharEdicao`.
  - Em `submitEdit`, logo **depois** de `if (editTravaParaTerceiro && !confirmandoEditTrava) { ... return; }` e **antes** de `editSubmitting = true; try {`:
    ```ts
    const entraNoSlot = edicaoEntraNoSlot(
      { date: editDateOriginal, slot: editSlotOriginal, status: editStatusOriginal },
      { date: editDate, slot: editSlot, status: editStatus },
    );
    if (entraNoSlot && !confirmandoEditSlot) {
      editSubmitting = true;
      let qtd = 0;
      try {
        const doDia = await api.listAgendamentos(editDate);
        qtd = contarOcupacaoSlot(doDia, editDate, editSlot, editingId);
      } catch {
        // Aviso consultivo (AD-072, Architect D4) — falha não bloqueia.
        qtd = 0;
      } finally {
        editSubmitting = false;
      }
      if (qtd >= LIMITE_RECOMENDADO_POR_SLOT) {
        editSlotAvisoQtd = qtd;
        editSlotAvisoChave = `${editDate}|${editSlot}|${editStatus}`;
        return;
      }
    }
    ```
    (Editar só notas/voluntário/pessoa não entra no slot, então não consulta nem avisa. Architect D5.)
  - Markup: logo depois do `{#if confirmandoEditTrava}...{/if}` do form Editar, o mesmo bloco do Passo 12 com `editSlot`, `editDate` e `editSlotAvisoQtd`.
  - Rótulo do submit: `{confirmandoEditTrava || confirmandoEditSlot ? "Confirmar e salvar" : "Salvar"}`.
  - Gate frontend: `just lint && just check && just test-web && just build`.

### Camada: Smoke e2e (Playwright)

- [x] **Passo 14 (e2e rodado: `just e2e-ci` 153/154, a falha era o regex do próprio teste; reexecução de `e2e/atendimento.test.ts` 18/18): `frontend/e2e/atendimento.test.ts`**:
  - No `test.describe("gerência — agendamento regular", ...)` (~L224), acrescentar `test.beforeAll(clearAgendamentos); test.afterAll(clearAgendamentos);` logo depois do `test.use(...)`.
  - Novo `test.describe("gerência — aviso de slot acima de 2", () => { ... })` no fim do arquivo, `test.use({ role: "atendimento" })`, `beforeAll`/`afterAll` com `clearAgendamentos`, e um teste `"3º agendamento no mesmo horário avisa e grava ao confirmar"`:
    1. Calcula `wedISO` (próxima quarta) igual aos testes vizinhos.
    2. Semeia 2 docs via `fetch(\`${AGENDAMENTOS_URL}/e2e-slot-aviso-${n}\`, { method: "PATCH", headers: { "Content-Type": "application/json", Authorization: "Bearer owner" }, body })` com os mesmos campos de `seedAgendamentoRealizado` (`frontend/e2e/servicos-mensais.test.ts`), mas: `date = wedISO`, `slot = "19:30"`, `status = "agendado"`, `isEmergency = false`, `pessoaId = ""`, voluntários `""`.
    3. `page.goto("/atendimento/agendamentos")` → "Novo agendamento" → preencher "Slot Aviso Teste AF" → `Criar "Slot Aviso Teste AF"` → esperar "Vinculado ao catálogo" → date picker no `wedISO` → `page.locator("select").first().selectOption("19:30")` → clicar "Criar agendamento".
    4. `await expect(page.getByText(/já tem 2 agendamentos — o recomendado é no máximo 2/)).toBeVisible();` e `await expect(page.getByRole("button", { name: "Confirmar e salvar", exact: true })).toBeVisible();` e `await expect(page.locator(".agendamento-card", { hasText: "Slot Aviso Teste AF" })).toHaveCount(0);`.
    5. Clicar "Confirmar e salvar" → `await expect(page.locator(".agendamento-card", { hasText: "Slot Aviso Teste AF" })).toBeVisible();`.
  - Atualizar o docblock do topo do arquivo: acrescentar "aviso de slot acima de 2 (af-slot-limite-aviso)" na lista de happy-paths.
  - Se o card com `pessoaId=""` não renderizar a lista (R5 do Architect), semear também `pessoas/e2e-slot-aviso-p` via REST e apontar `pessoaId` para ele. Não mudar mais nada.
  - Gate: `just e2e` com `just all` rodando, ou `just e2e-ci` (self-contained, sobe a stack sozinho). No NixOS, ver testing.md §7 sobre os browsers.

### Camada: Docs

- [x] **Passo 15: `docs/business-rules/atendimento-fraterno/agendamentos.md`**:
  - Abertura (L5): trocar `(máx. 2 por slot)` por `(recomendado até 2 por slot — acima disso a UI avisa, não bloqueia)`.
  - BR-AF-AGD-003 (L15), texto novo integral:
    `**BR-AF-AGD-003** — Para uma dada combinação \`(date, slot)\`, o RECOMENDADO é no máximo 2 agendamentos com \`status ≠ cancelado\`. Não é limite rígido: a API aceita criação ou edição acima disso, e a UI de agendamentos avisa antes de salvar (confirmação em dois passos) quando o slot já tem 2 ou mais. O importador aceita sem aviso. Sem teto; o número 2 é fixo. (Revisada em 2026-10-06, AD-072 — antes a API rejeitava.)`
  - BR-AF-AGD-019 (L73), texto novo integral:
    `**BR-AF-AGD-019** — Ao editar \`date\` ou \`slot\` de um agendamento existente, ou reativar um cancelado, a UI DEVE reaplicar o aviso de ocupação de BR-AF-AGD-003 (sem bloquear). Editar só outros campos não avisa. (Revisada em 2026-10-06, AD-072.)`

- [x] **Passo 16: `docs/journeys-reservador-af.yaml`**:
  - L20: `"Cada combinação (date, slot) recomenda no máximo 2 agendamentos com status ≠ cancelado; acima disso a UI avisa e a API aceita (BR-AF-AGD-003, AD-072)"`.
  - L47 e L120: `"BR-AF-AGD-003 — recomendado no máximo 2 agendamentos não-cancelados por (date, slot); aviso, não bloqueio"`.
  - J10 (~L277–295): `nome: Criar agendamento num slot que já tem 2`; `job_to_be_done: Criar agendamento num horário que já tem 2 ou mais agendamentos`; `pos_condicoes: - Agendamento gravado após confirmação; usuário avisado de que o horário passa do recomendado`; regra: `"BR-AF-AGD-003 — acima de 2 a UI avisa e a API aceita (AD-072)"`; etapas: passo 1 `acao_do_usuario: Preenche o form com data e horário que já têm 2+ e clica Salvar`, `expectativa: Form não grava e mostra aviso inline com a ocupação; botão vira "Confirmar e salvar"`, `feature_necessaria: Aviso de ocupação em dois passos no form`; passo 2 `acao_do_usuario: Clica "Confirmar e salvar" (ou muda data/horário, o que descarta o aviso)`, `expectativa: Agendamento gravado normalmente`, `feature_necessaria: Confirmação em dois passos`.
  - L372: `"BR-AF-AGD-003 — ocupação do slot (recomendado até 2) — a lista NÃO mostra ocupação; aviso só no form (AD-072, Q1)"`.
  - L427 (`justificativa`): `Regra BR-AF-AGD-001 deve ser refletida visualmente; BR-AF-AGD-003 virou aviso no form (AD-072) e não exige indicador no calendário`.
  - P03 (~L521): `descricao: (Revisado AD-072) Slots com 2+ agendamentos NÃO são desabilitados — o form avisa ao salvar e permite confirmar`.
  - Done: `grep -n "rejeita\|desabilitad" docs/journeys-reservador-af.yaml` não pode apontar para BR-AF-AGD-003. Ocorrências de BR-AF-AGD-001 continuam.

- [x] **Passo 17: `docs/design.md`**:
  - L244: `(máx. 2 por slot)` → `(recomendado até 2 por slot — aviso, não bloqueio)`.
  - D16 (~L523–527): o título e os parágrafos existentes ficam. Antes do `---` que fecha a seção, acrescentar:
    `**Revisado (2026-10-06, AD-072)**: o limite de 2 por \`(date, slot)\` deixou de ser rejeitado pela API. A UI de agendamentos avisa antes de salvar (confirmação em dois passos) e a API aceita; o importador aceita sem aviso. Sem teto; o número 2 é fixo.`

- [x] **Passo 18: `.claude/procedures/IMPORTACAO_DADOS_REAIS.md`** (~L627–630): no resumo do AD-055, trocar `horário reconhecível vira agendamento no slot \`18:10\`, ignorando o limite\n  de 2 por slot só para essas linhas — some no relatório como \`Aviso\`` por `horário reconhecível vira agendamento no slot \`18:10\` — some no relatório como \`Aviso\``. Logo depois de `AD-070 — ...` na mesma enumeração, acrescentar `; AD-072 limite de 2 por slot do AF vira aviso de UI — o importador aceita o 3º+ agendamento no mesmo horário sem Recusa nem Aviso`. Fazer `grep -n "limite de 2\|MotivoSlotLotado\|terceiro agendamento" .claude/procedures/IMPORTACAO_DADOS_REAIS.md` e ajustar qualquer outra ocorrência no mesmo espírito.

- [x] **Passo 19: `specs/archive/2026-09-05-importacao-dados-reais-2026/Analyst.md`** L384: a célula da direita vira `Recusa (\`BR-AF-AGD-003\`), reporta — **revertido em 2026-10-06 (AD-072): grava e conta, sem Recusa nem Aviso**`. O texto original fica, só se acrescenta a anotação.

- [x] **Passo 20: `specs/STATE.md`** (três edições no mesmo arquivo):
  - (a) **AD-072** novo, inserido depois da última linha do bloco do AD-071 e antes do `---` que precede `## Considerações abertas (C)`. Formato dos ADs vizinhos:
    ```markdown
    ### AD-072: Limite de 2 por slot do AF vira aviso de UI — API e importador aceitam; supera em parte AD-055 (`af-slot-limite-aviso`)

    **Data:** 2026-10-06
    **Status:** implementado em <data> (tasks.md Passos 1–20)
    **Pedido da dona, citado literalmente:** _"Não quero que isso seja uma regra rigorosa: ela deve apenas gerar um warning na UI do atendimento fraterno mas permitir, e na importação deve aceitar sem warning."_
    **Decisão revertida:** a premissa do AD-055 — "não existe caso de uso de produção para estourar a capacidade de um slot" — e a linha "Terceiro agendamento no mesmo (date, slot) → Recusa (BR-AF-AGD-003), reporta" de `specs/archive/2026-09-05-importacao-dados-reais-2026/Analyst.md` (§Edge cases). BR-AF-AGD-003/019 passam de "DEVE / API rejeita" para "recomendado / UI avisa".
    **O que muda:** (1) backend: `CreateAgendamento`/`UpdateAgendamento` não contam mais ocupação do `(date, slot)` — saem `countActiveInSlot`, `MsgSlotLotado` e os dois `Force` (`json:"-"`) que só existiam para pular essa contagem; transações e audit intocados. (2) Importador: 3º+ agendamento no mesmo horário grava e conta, sem Recusa nem Aviso; `MotivoSlotLotado` sai do conjunto fechado; o Aviso AD-055 de horário ausente fica, sem o trecho "ignorando o limite de 2 por slot" (Q5a). (3) SPA: forms Novo/Editar de `/atendimento/agendamentos` consultam `GET ?date=` no primeiro Salvar e, com ≥2 não-cancelados no slot, mostram aviso inline e pedem "Confirmar e salvar" (dois passos, chave `date|slot`); edição que não coloca o registro no slot (só notas/voluntário/pessoa) não avisa. Falha na consulta grava sem aviso. Lista inalterada.
    **Fixo:** 2, não configurável (Q3a); sem teto (Q4a).
    **Onde:** `backend/internal/atendimento/{types,service}.go`; `backend/internal/importacao/{executor_atendimento,coordenada,executor_membros,atendimento}.go`; `frontend/src/lib/ocupacaoSlot.ts`; `frontend/src/routes/(app)/atendimento/agendamentos/+page.svelte`; testes `agendamento_integration_test.go`, `importacao_integration_test.go`, `ocupacaoSlot.test.ts`, `e2e/atendimento.test.ts`; docs `agendamentos.md` (BR-AF-AGD-003/019), `journeys-reservador-af.yaml`, `design.md` D16. Detalhe em `specs/archive/2026-10-06-af-slot-limite-aviso/Architect.md`.
    ```
    (Trocar `<data>` pela data real em que o coder terminar.)
  - (b) AD-055: como última linha do bloco (logo antes de `### AD-056`), acrescentar `**Superada em parte por AD-072 (2026-10-06).**`. Não reescrever nada do AD-055.
  - (c) Quick Tasks Completed: uma linha no fim, no formato das vizinhas: `- <data> — **Limite de 2 por slot do AF vira aviso** (Medium, \`af-slot-limite-aviso\`, AD-072). <1–2 frases: backend aceita, importador aceita em silêncio, form avisa em dois passos; sensores: just vet, just test-emu, just lint/check/test-web/build, just e2e>.`

### Camada: Gate final

- [x] **Passo 21 (gates executados: vet, test, lint, check, test-web, build, greps; e2e verde, ver Passo 14): verificação final + self-reflection do CLAUDE.md**:
  - `just vet`, `just test-emu`, `just lint`, `just check`, `just test-web`, `just build` todos verdes. `just e2e` verde (ou o motivo de não ter rodado anotado no Quick Task, nunca omitido).
  - `grep -rn "MsgSlotLotado\|MotivoSlotLotado\|countActiveInSlot\|ignorando o limite de 2" backend/ frontend/src docs/ .claude/procedures/` vazio.
  - Checklist do CLAUDE.md: mutação + audit continuam na mesma transação (nenhuma escrita nova); strings novas em pt-BR; `if (browser)` não se aplica (nenhum guard ou `goto` novo); nenhum `.env` tocado.
  - Atualizar `specs/archive/2026-10-06-af-slot-limite-aviso/status.json`.
