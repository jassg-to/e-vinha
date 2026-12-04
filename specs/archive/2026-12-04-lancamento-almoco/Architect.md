# Architect: Lançamento do Almoço: correções do pico e do caixa

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.
> Entrada: [Analyst.md](Analyst.md) + [Delta.md](Delta.md), aprovados pela dona após a Fase 1 (2026-12-03). Escopo: Complex.

## Abordagem

Tudo cabe no pacote existente `backend/internal/almoco` (handler/service/types) e nas telas existentes do SPA. Um pacote novo não se justifica: compras de emergência são uma subcoleção do evento, como produtos, e seguem o mesmo molde de `produto_*.go`. Nenhum documento existente muda de formato. Os campos novos são aditivos, e ausente vale o zero value (sem migração; produção tem dado real desde ~2026-09-28).

Decisões numeradas D1 a D10. Tasks e o Critic se referem a elas pelo número.

### Esquema de contadores: 2 vs 3

> Revisão de 2026-12-03, depois da Fase 2. Dona: "no dia do evento, os 3 contadores sobrepujam os 2 contadores. os 2 contadores só são relevantes durante o período de reservas."
>
> **Decidido pela dona (2026-12-03):** a tabela fase × tela bate com o que ela quer (Open 1); a decisão E fica, e o Caixa nunca checa carne/vegana (Q3 (a)); **"dia do evento" é a data do evento ser hoje**, mesmo com a Cozinha sem ter aberto as vagas (Q4 (b)); os chips de Reservas ficam como hoje, e só o gate e a mensagem mudam (Q5 (a)).
>
> **Decidido pela dona (2026-12-03), as três recomendações:**
> - Q7 (a): dia do evento sem vagas abertas não tem gate de prato; só estoque e pessoa duplicada, em todas as telas.
> - Q8 (a): datas passadas, dentro da janela de 90 dias, seguem a regra do dia.
> - Q6 (b): o gate de 2 grupos só pede confirmação quando a operação aumenta o grupo (`Δgrupo > 0`).

**Como o servidor decide a fase:**

- O evento tem `date` ISO `YYYY-MM-DD` (date-only). O "hoje" é `todayToronto()` (`service.go`, `America/Toronto`, já usado por `DeleteEvento` e pela janela de 90 dias).
- `ev.Date > hoje` é o **período de reservas**.
- `ev.Date <= hoje` é o **dia do evento**. Datas passadas, que são correções dentro da janela de 90 dias, seguem a regra do dia (Q8 (a)).
- A comparação é de strings ISO, como em `DeleteEvento`. Ela acontece dentro da transação, sobre o evento lido.

**A fase (por data) não é o mesmo que o modo de exibição (pelas vagas):**

- O modo de **exibição** da Cozinha e do Caixa (véspera × dia, BR-ALM-CXA-003/EVT-016) continua decidido pelas vagas `null` × abertas, sem mudança. Com vagas `null`, a Cozinha mostra os totais de véspera mesmo no dia do evento, até abrir o dia.
- O **gate** usa a fase por data.
- A automação das vagas (`walkinPoolUpdates`: consumo e devolução) continua só quando as vagas estão abertas, sem mudança.

| Fase | Vagas de walk-in | Tela | Contador que gateia | O que a tela mostra | O que pede confirmação (nunca bloqueio duro) |
|------|------------------|------|---------------------|---------------------|-----------------------------------------------|
| Período de reservas (`date > hoje`) | `null` (normal) | Reservas | **2 grupos** (carne, vegana) | chips "Carne N / M", "Vegana N / M" | grupo abaixo de 0 só quando a operação aumenta o grupo (Q6 (b)), estoque, pessoa duplicada: "Forçar mesmo assim" (como hoje) |
| Período de reservas | `null` | Caixa | **nenhum contador de prato** (E) | chips de vaga sem valor | só estoque e pessoa duplicada |
| Período de reservas | `null` | Cozinha | — | totais de véspera (CXA-003) | — |
| Dia do evento (`date <= hoje`) | **abertas** | Reservas | **3 tipos** (vagas de walk-in) | chips de 2 grupos, inalterados (Q5 (a)) | vaga do tipo abaixo de 0 quando a operação aumenta aquele tipo, estoque, pessoa duplicada: mesma tela de "Forçar", com mensagem que nomeia o tipo |
| Dia do evento | **abertas** | Caixa | **3 tipos** | chips das 3 vagas (podem ficar negativos) | mesmos gatilhos; uma confirmação só, listando tudo |
| Dia do evento | **abertas** | Cozinha | — (edita as 3 vagas, EVT-017) | não chegaram, vagas, **falta servir** (D6) | — |
| Dia do evento | **`null`** (Cozinha ainda não abriu) | Reservas e Caixa | **nenhum contador de prato** (Q7 (a)) | Reservas: chips de 2 grupos; Caixa: chips sem valor | só estoque e pessoa duplicada |
| Dia do evento | `null` | Cozinha | — | totais de véspera até abrir o dia (CXA-003) | — |

**Em todas as fases**, toda operação continua **atualizando** carne/vegana e, com vagas abertas, as 3 vagas. Do dia do evento em diante, carne/vegana podem ficar negativos em silêncio e nunca gateiam.

**Vagas abertas antes da data (Critic R1-N4):** `UpdatePools` não tem guarda de data, então a Cozinha pode abrir as vagas na véspera. Pelo pseudocódigo da D2, nesse caso a tela de Reservas continua no gate de 2 grupos (`date > hoje`, fora do Caixa) e o Caixa passa a gatear pelas 3 vagas (gate de 3 tipos com vagas abertas). É o mesmo comportamento da linha "Dia do evento / abertas / Caixa" da tabela e coerente com a decisão E ("sem vagas definidas, sem gatilho por tipo"). Fica registrado para não ser tratado como bug; o Passo 21 (f2) trava.

**Importador (Critic R1, verificação):** `importacao/executor_almoco.go` chama `CreateReserva` sempre com `Force: true` e sem `walkIn`. Com `force`, nenhum dos dois gates dispara, então a carga histórica (datas passadas, que agora caem na "regra do dia") não muda de comportamento.

**Impacto em BRs (Passos 60 a 62):**

- **BR-ALM-EVT-012/013:** "rejeita... exceto quando forçado pelo caixa" passa a "gateia (com confirmação) só no período de reservas (`date > hoje`), fora do Caixa".
- **BR-ALM-EVT-019:** "a vaga nunca bloqueia" passa a "do dia do evento em diante, vaga do tipo abaixo de 0 com aumento daquele tipo pede confirmação em qualquer tela; nunca bloqueio duro".
- **BR-ALM-CXA-003/EVT-016:** sem mudança de exibição. Ganham uma nota: o modo de exibição é pelas vagas, a fase de gate é pela data.
- **BR-ALM-RSV-024:** "na visão de caixa, DEVE oferecer opção de forçar" a capacidade de 2 grupos passa a seguir o gate da fase, e o Caixa nunca usa os 2 grupos.
- **BR-ALM-RSV-007/008:** ganham a nota de fase.

**Pontos onde o código atual, o Analyst.md, o Delta.md ou as BRs contradizem o esquema:**

1. **Código:** `CreateReserva`/`UpdateReserva` gateiam pelos 2 grupos **em toda fase e toda tela**, sem olhar a data; as vagas **nunca** gateiam (`walkinPoolUpdates`: "nunca bloqueia operação"); o modo do Caixa e da Cozinha é pelas vagas, não pela data.
2. **BR-ALM-EVT-019** contradiz o esquema no dia. **BR-ALM-EVT-012/013** e **RSV-024** não distinguem fase.
3. **Analyst.md §1 / §Excluído** e **Delta.md** recortam por **tela** ("nas Reservas continuam valendo como gate", "nada muda na API de reservas"), e a dona recorta por **fase**. A API de reservas passa a mudar do dia do evento em diante também para a tela de Reservas; a UI da tela não muda (Q5 (a)).
4. **Analyst decisão E** ("véspera = vagas nulas"): o Analyst identificava véspera com vagas `null`. Agora "véspera/período de reservas" é por data, e a E vale para o Caixa em qualquer fase sem vagas.
5. **Gap "dia do evento sem vagas abertas"** (Q7), que não existia quando fase = vagas.

**Consequências para D2:**

- **O gate é decidido pelo servidor**, por data + vagas. O flag `caixa` do PATCH (e `walkIn` no POST) só serve à exceção E: Caixa no período de reservas sem gate de prato.
- **Com a Q7 (a)**, "dia do evento sem vagas" e "Caixa no período de reservas" têm o mesmo comportamento, sem gate de prato. O código fica `gateDoisGrupos = ev.Date > hoje && !caixa`, `gateTresTipos = !gateDoisGrupos && vagas abertas`, e o resto é só estoque e duplicidade.
- **O efeito colateral R5 some:** do dia do evento em diante, os 2 grupos não gateiam, e no período de reservas o gate de 2 grupos só olha aumentos (Q6 (b)).

### D1. Reserva anônima = campo persistido `anonimo: true`, só nascido do walk-in

- **Campo novo `anonimo bool`** em `reservas/{id}` (Go `Reserva.Anonimo`, JSON `anonimo`). Ausente = `false`. **Invariante:** `anonimo == true ⇒ pessoaId == ""`.
- **Por que persistir em vez de derivar de `pessoaId == ""`:** `pessoaId == ""` já tem significado hoje: reserva órfã legada, mostrada com o placeholder `"(pessoa não encontrada)"` (`orfaoPlaceholder`, BR-ALM-RSV-027). O Analyst exige que o anônimo seja "distinguível do placeholder de pessoa não encontrada". Com um flag explícito, uma órfã legada continua órfã e nunca vira anônima em silêncio.
- **Risco 2 de `reservaData`/`snapToReserva`:** o campo entra nos **dois** (todo caminho que regrava o documento passa por esse par; esquecer um lado apaga o flag no próximo pagamento ou check-in). Também entra em `normalizeReserva` (`frontend/src/lib/realtime/reservas.ts`, `data.anonimo === true`) e nos tipos TS `Reserva`/`RawReserva`.
- **Criação (`CreateReserva`):**
  - `walkIn == true` com `pessoaId` ausente, `null` ou `""` (após trim) grava `anonimo: true` e `pessoaId: ""`, sem ler `pessoas` e sem a checagem de pessoa duplicada (BR-ALM-RSV-027 não se aplica ao anônimo).
  - `walkIn == false` com `pessoaId` vazio continua 400 `"pessoa é obrigatória"`, antes de I/O, como hoje. Nova reserva e importador ficam intactos: o importador nunca manda `walkIn`, conferido por grep.
  - `walkIn == true` com `pessoaId` preenchido segue o caminho atual.
- **Identidade na resposta:** helper novo `identidadeDaReserva(r *Reserva, snap) (name, contact string)`. Com `r.Anonimo` devolve `"", ""`; senão delega a `pessoaIdentity(snap)`. Substitui as chamadas diretas a `pessoaIdentity` nos caminhos que montam resposta de reserva: `RegisterPayment`, `RevokePayment`, `EditPayment`, `SetCheckin`, `SetCheckinEm`, `UnsetCheckin`, `DeleteReserva`, `ListReservas`, `UpdateReserva` e `SplitReserva`. Para anônimo, `ResolveChainSoft("")` já não lê nada. O helper só evita o placeholder. `curarVinculo` já é no-op com `""`.
- **Edição (`UpdateReserva`):** a checagem `null`/`""` → 400 sai do pré-I/O e vai para dentro da transação, logo após ler `old`, porque agora depende do estado atual:
  - `old.Anonimo` com `pessoaId` ausente, `null` ou `""`: continua anônima, no-op de vínculo. Presente com `null`/`""` vai para o mesmo ramo do ausente: o ramo atual de `pessoaPresent` desreferencia `pessoaVal` (nil com `null`) e chamaria `resolveVinculoChain("")` (Critic R4-W1).
  - `old.Anonimo` com `"<id>"`: vincula pela regra de edição de hoje (`resolveVinculoChain`, tombstone vira a canônica). Grava `anonimo: false`, e o 409 soft de pessoa duplicada vale, porque o vínculo mudou.
  - `!old.Anonimo` com `null` ou `""`: 400 `"pessoa é obrigatória"`, como hoje. O anonimato só nasce na criação.
  - A permissão (`requireAlmoco`) e a validação estrutural continuam antes de qualquer I/O.
  - **Campo a campo (Critic R1-W6):** `UpdateReserva` e `SplitReserva` não partem de `old`/`orig`: montam o `&Reserva{...}` campo a campo e regravam tudo com `tx.Set(reservaData(...))`. O `Anonimo` precisa entrar explicitamente nesses literais (`old.Anonimo && newPessoaID == ""` na edição; por lado na divisão). Esquecê-lo grava `anonimo: false` e a anônima vira órfã legada na primeira edição, sem erro. Os caminhos de pagamento e check-in partem de `snapToReserva`, então o par `reservaData`/`snapToReserva` basta para eles.
- **Divisão (`SplitReserva`):** com `orig.Anonimo`, um lado com `pessoaId` vazio herda `""` e nasce `anonimo: true`, sem o 400 de "pessoa é obrigatória". Um lado com `"<id>"` vincula (`anonimo: false`). Com `!orig.Anonimo`, nada muda (P11). A resolução de cadeia só roda para ids não vazios.
- **Audit:** o texto usa `"walk-in anônimo"` no lugar do nome, por exemplo `"reserva walk-in anônima criada (já presente) em evento X"`.
- **Mesclagem de pessoas:** a consulta de `pessoasmerge` é `pessoaId == <duplicado>`, que nunca casa `""`. Nada a mudar, só um teste de regressão.
- **SPA:** `aplicarIdentidade` (`identidadeReservas.ts`) devolve `name: ""`, `contact: ""` para `anonimo` sem pedir `getPessoa` (`idsNaoResolvidos` já pula `pessoaId == ""`). Exibição:
  - **Caixa:** célula Nome = idade relativa (`idadeRelativa(createdAt, agora)`, função pura nova em `format.ts`), atualizada por um `agora` que avança a cada 30 s (`setInterval` no `onMount`, limpo no `onDestroy`).
  - **Reservas, Folha de takeout, Relatório financeiro:** rótulo fixo `"Walk-in anônimo"` (constante `ROTULO_ANONIMO` em `identidadeReservas.ts`). No Relatório, o rótulo leva a hora de criação (`"Walk-in anônimo · 12:34"`, Toronto 24h) para a conferência distinguir linhas.
  - **Ordenação no Relatório:** nomeados primeiro (pt-BR), depois anônimos por `createdAt`.
  - **Ordenação no Caixa e nas Reservas (Critic R1-W3):** a mesma regra vale para a ordem por nome do Caixa (`sortRows`, coluna `"nome"`, que é a ordem padrão) e das Reservas (`compararNome` em `reservasOrdenacao.ts`). Sem isso, `name: ""` cai no topo pelo `localeCompare` e, no pico, os anônimos empurram as reservas nomeadas para baixo. Anônimos vêm depois dos nomeados (e depois do placeholder de órfã nas Reservas, que hoje vem primeiro), entre si por `createdAt` crescente; com `dir: "desc"` no Caixa a ordem inteira inverte, como hoje.
- **Busca do Caixa:** `filterBySearch` com termo não vazio nunca casa linha anônima (`name`/`contact` vazios já não casam; o teste trava isso).
- **Walk-in do Caixa sem pessoa:** o botão "Adicionar" deixa de exigir `wiPessoaId`. Para evitar anonimato por engano, se `(wiNome.trim() !== "" || wiContato.trim() !== "")` e `wiPessoaId === ""` (a pessoa digitou algo no picker mas não escolheu ninguém), o save é recusado com o snackbar `"Escolha a pessoa na lista ou apague o que foi digitado para registrar sem pessoa."`. O `wiContato` entra porque o `PessoaPicker` manda telefone, `@usuário` e `ig:` digitados para `contact` com `name` vazio (`destino()`, `PessoaPicker.svelte` l. 148-161): só com `wiNome`, quem buscou pelo telefone e não escolheu ninguém criaria um anônimo em silêncio (Critic R2-W1). Com os dois vazios, o walk-in sai anônimo e `pessoaId` não vai no corpo. O botão "Adicionar" da linha recolhida perde a condição `wiPessoaId === ""` do `disabled`, e o `PessoaPicker` do walk-in perde `required` (fica `requireVinculo`, que só dá o aviso visual de "digitou sem escolher", coerente com a guarda acima) (Critic R1-B2).
- **Divisão com original anônima no SPA (Critic R1-B2):** a página `dividir` está dentro de um `<form onsubmit>` e os dois `PessoaPicker` têm `required`, que vira o atributo HTML `required` do input de busca (`PessoaPicker.svelte` l. 263). Com original anônima e os dois lados vazios, o browser barra o submit antes da guarda manual. `required` passa a valer só quando a original **não** é anônima (Passo 55). `requireVinculo` fica sempre: é só o aviso visual de "digitou sem escolher".
- **Condições de `disabled` derivadas, não só as guardas (Critic R2-B1):** além das guardas manuais, os botões têm um `$derived` próprio que exige pessoa e precisa da mesma exceção, senão o botão fica desabilitado e o anônimo continua impossível:
  - página `dividir`: `podeConfirmar` (l. 228-235) exige `leftPessoaId !== "" && rightPessoaId !== ""`; com original anônima, esses dois termos saem;
  - página de edição `[reservaId]/+page.svelte`: `podeSalvar` (l. 66-70) exige `pessoaId !== ""`; com reserva anônima, esse termo sai.
- **Divisão de anônima, lado digitado sem escolher (Critic R2-W1):** com original anônima, um lado com texto no picker (`name` ou `contact` não vazio) e `pessoaId` vazio é recusado com o snackbar `"Escolha a pessoa na lista ou apague o que foi digitado para manter o lado sem pessoa."`, pela mesma razão do walk-in. Lado com picker vazio = anônimo.
- **Comentário obsoleto:** `VinculoPessoaControl.svelte` (ramo `pessoaId === ""`) diz que o estado "só é alcançável por dado anterior" à P11. Passa a citar também o walk-in anônimo; o rótulo "Sem vínculo com o catálogo" + "Vincular" serve aos dois casos e não muda (Passo 54).

### D2. Gate por fase (2 vs 3 contadores), estouros estruturados, confirmação única

> Revisada em 2026-12-03 pelo §Esquema de contadores. Antes, o gate era por tela ("modo caixa"); agora é por fase, com a exceção E.

- **Fase e gate decididos no servidor**, dentro da transação, pelo §Esquema de contadores:
  ```
  hoje := todayToronto()
  caixa := (POST: p.WalkIn) | (PATCH: p.Caixa)
  vagasAbertas := ev.TradicionalWalkinRemaining != nil
  gateDoisGrupos := ev.Date > hoje && !caixa     // período de reservas, fora do Caixa
  gateTresTipos  := !gateDoisGrupos              // dia do evento ou depois (Q8) ou Caixa
  // em gateTresTipos, estourosVagas só gera "vaga" se vagasAbertas (sem vagas: só estoque e pessoa; Q7)
  ```
- **Gate de 2 grupos (o de hoje):** mesmas mensagens, primeiro erro vence, sem `estouros`. A tela de Reservas continua com o `OverrideConfirm` por `err.message`. **Mudança decidida (Q6 (b)):** passa a exigir `Δgrupo > 0` (`meatΔ > 0 && newMeat < 0`; idem vegana). Só remover prato com o contador já negativo não pede mais "Forçar". Na criação muda também o caso `Δgrupo = 0`: uma reserva só vegana com carne já negativa deixa de receber 409 de carne (hoje recebe, porque o teste é só `newMeat < 0`). Era "muda só na edição" até a Critic R2-N1; o Passo 21 (e6) trava o caso.
- **Flag `caixa`:** só o Caixa manda (`PATCH`; no `POST` vale `walkIn`). Só muda algo no período de reservas (exceção E).
- **`todayToronto()` com erro** (infraestrutura) propaga como hoje em `DeleteEvento`. Nunca cai num default silencioso.
- **Com o gate de 3 tipos sem `force`**, o service coleta **todos** os estouros antes de decidir, para que uma confirmação liste tudo (edge case "vaga de vegana e estoque do doce estourados → uma confirmação lista os dois"):
  1. **Pessoa duplicada:** mesma condição de hoje (só com pessoa; o anônimo nunca dispara).
  2. **Vaga de walk-in, por tipo `t ∈ {tradicional, simples, vegana}`:** estoura quando a pool de `t` não é `nil`, `Δt > 0` e `pool_t − Δt < 0`. `Δt` é o peso dine-in novo menos o velho (`dineInWeightByType`), e `Δt > 0` quer dizer que a operação consome mais vaga de `t`. A condição `Δt > 0` é deliberada: uma edição que só tira itens, ou só mexe na anotação, numa pool que já está negativa **não** pede confirmação (edge case "editar só tirando itens → salva direto"). Pool `nil` (véspera) nunca dispara (decisão E).
  3. **Estoque de produto:** estoura quando `remaining != -1`, `Δ > 0` e `remaining − Δ < 0`, mesma condição de hoje (`remaining` nunca é negativo, então já exige `Δ > 0`).
  4. **2 grupos (carne/vegana): nunca checados.** Os contadores continuam sendo gravados e podem ficar negativos em silêncio (decisão D da dona).
- **Estouros não vazios → 409** com `HTTPError.Estouros` preenchido e `Message` em pt-BR composta por `mensagemEstouros`. Exemplo: `"Já existe uma reserva vinculada a esta pessoa neste evento. Sem vaga de walk-in: vegana. Estoque esgotado: Pudim."`. Ordem fixa: pessoa duplicada, vagas (tradicional, simples, vegana), produtos na ordem do payload. (O exemplo seguia outra ordem até a Critic R3-W3; vale a ordem fixa, que o Passo 17 trava pelo texto exato.) Cada motivo é uma frase com inicial maiúscula terminada em ponto, separadas por um espaço. A frase de pessoa duplicada é `MsgPessoaDuplicadaNoEvento` com a inicial maiúscula; a constante continua em minúscula e inalterada, porque o gate de 2 grupos, o importador, `TestMsgPessoaDuplicadaNoEvento_ValorTextualExato` e o espelho `vinculoMensagens.test.ts` dependem dela (Critic R4-N1).
- **Com o gate de 3 tipos e `force`:** grava como o override atual, com pool negativa, produto com piso em 0 e carne/vegana negativos. Uma vaga consumida por outra operadora entre o aviso e a confirmação não pede uma segunda confirmação (edge case).
- **Funções puras novas, testáveis sem emulador:**
  - `estourosVagas(ev *Evento, oldItems, newItems []ReservaItem) []Estouro`
  - `mensagemEstouros([]Estouro) string`
  - O estouro de produto fica no laço de produto que já existe, e a coleta acontece dentro da transação.
- **Contrato de erro:**
  - `HTTPError` ganha o campo `Estouros []Estouro`.
  - `writeServiceError` passa a escrever `{"error": msg, "estouros": [...]}` quando `len(Estouros) > 0`. Com a lista vazia, o corpo fica idêntico ao de hoje.
  - `Estouro{Motivo string \`json:"motivo"\`; Nome string \`json:"nome"\`}`, com `motivo ∈ {"vaga","estoque","pessoa-duplicada"}` e `nome` igual ao tipo, ao nome do produto ou a `""`.
- **Por que lista estruturada e não só a mensagem:** a janela de 90 dias também responde 409 (`checkEditWindow`) e **não** pode ser confirmada. A presença de `estouros` é o discriminador: 409 com `estouros` abre a confirmação, e qualquer outro 409 vai para o snackbar. Assim o Caixa nunca oferece "confirmar" para um erro sem saída.
- **SPA:**
  - `apiFetch` anexa `estouros` (quando houver) ao `Error` lançado, junto de `status`. É aditivo, e os outros chamadores ignoram.
  - O Caixa (walk-in e edição) sempre manda primeiro sem `force`. Um 409 com `estouros` mostra o `OverrideConfirm` com `err.message`. Confirmar reenvia o mesmo corpo com `force: true`. Desistir não grava nada e mantém o rascunho.
  - `OverrideConfirm` ganha props opcionais `titulo`, `pergunta` e `rotuloConfirmar`. Os defaults atuais ficam, e a tela de Reservas não muda. O Caixa usa `"Confirmar mesmo assim?"`, sem pergunta extra, e `"Confirmar e salvar"`.
- **Sai a checkbox `"Forçar (capacidade/disponibilidade esgotada)"`** da edição no Caixa, junto com o estado `edForce`. Sai também o `MOTIVO_PESSOA_DUPLICADA` como gatilho no Caixa, substituído por `estouros`. O Caixa é hoje o **único** consumidor da constante no SPA (as telas de Reservas não a usam; Critic R2-N2). Ela fica, ancorada por `vinculoMensagens.test.ts` e espelhando `MsgPessoaDuplicadaNoEvento`, que segue em uso no backend (gate de 2 grupos e `importacao/executor_almoco.go`). Os comentários que dizem que o Caixa decide o override por igualdade de texto (`vinculoMensagens.ts`, `service.go` l. 40-47) passam a dizer que o Caixa decide por `estouros` (Passo 47).

### D3. Pagar em um passo = `payments` opcional no corpo de POST/PATCH da reserva

- **Campo novo:** `ReservaPayload.Payments []Payment` (JSON `payments`), opcional. Cada entrada é validada com `validateSinglePayment` **antes de qualquer I/O**: método válido e `amount > 0`. Lista vazia ou ausente = sem pagamento.
- **`CreateReserva`:** `reserva.Payments = p.Payments`. **`UpdateReserva`:** `reserva.Payments = append(old.Payments, p.Payments...)`. Tudo na mesma transação do pedido e do audit, então "os dois ou nenhum" vale por construção. Um 409 de estouro aborta antes de qualquer escrita, então desistir da confirmação não grava pagamento.
- **Audit** da criação/edição ganha o sufixo `"; pagamento registrado (dinheiro 2500, square 1000 centavos)"` quando há pagamentos. Continua um registro de audit só.
- **Sem flag de modo:** o campo é aceito em qualquer tela, porque é inofensivo. A tela de Reservas não o manda. `POST .../pagamentos` continua existindo (BR: o passo separado continua disponível).
- **`PaymentForm.svelte` ganha modo embutido** (revisado na Critic R1-B1):
  - prop `mostrarBotao` (default `true`, sem mudança para quem já usa);
  - no modo embutido, o **rascunho é do chamador**: bindable `rascunho: RascunhoPagamento` (`{dinheiro: string, square: string, etransfer: string}`, os textos crus dos três campos). O componente não guarda os textos em `$state` próprio nesse modo.
  - no modo embutido não há `<form>` nem submit: Enter num campo não faz nada. Hoje o `handleSubmit` limpa os três campos depois de chamar `onsubmit?.()`, então um Enter no modo embutido apagaria o rascunho em silêncio.
  - **Por quê:** a expansão do walk-in é desmontada ao recolher (`{#if expansao?.tipo === "walkin"}`), mas o rascunho `wi*` sobrevive de propósito (R2-B1 da spec do Caixa), e o "Adicionar" fica na linha recolhida, sempre clicável. Com os textos dentro do componente, recolher e reabrir zeraria os campos enquanto um `pagamentos` bindado no pai continuaria com o valor antigo: o "Adicionar" mandaria um pagamento que ninguém vê na tela. Com o rascunho no pai, recolher preserva o pagamento junto com os itens, e `resetWalkIn`/`fecharExpansao`/`abrirEdicao` o zeram junto com o resto.
  - **Lib pura nova** em `frontend/src/lib/pagamentoRascunho.ts`: `RASCUNHO_PAGAMENTO_VAZIO`, `pagamentosDoRascunho(r): Payment[]` (só valores > 0, ordem dinheiro, square, etransfer, mesmo critério do `handleSubmit` atual), `rascunhoPagamentoValido(r): boolean` (falso quando algum campo não vazio não vira número; vazio é válido) e `rascunhoPagamentoSujo(r): boolean`. O `PaymentForm` no modo normal passa a usar as mesmas funções, sem mudança de comportamento.
- **No Caixa:**
  - O `PaymentForm` embutido aparece na linha de walk-in expandida e no rodapé da edição, com `bind:rascunho={wiPagamento}` / `bind:rascunho={edPagamento}` (estado do Caixa).
  - O save manda `payments: pagamentosDoRascunho(...)` (omitido quando vazio) e é recusado com snackbar se `!rascunhoPagamentoValido(...)`.
  - O rascunho de pagamento entra no "sujo" (`walkInSujo`, `expansaoAbertaSuja`) via `rascunhoPagamentoSujo`.
  - O snackbar de sucesso diz `"... e pagamento registrado."` quando houve pagamento.

### D4. Remover reserva: sempre permitido, audit rico, confirmação com avisos

- **`DeleteReserva`:** sai o bloco RSV-015 (409 por check-in). Restauração de capacidade, pools e estoque inalterada. A remoção com check-in em modo dia devolve o peso dine-in à pool, conforme a decisão do Analyst.
- **Audit:** `"reserva removida em evento X: <nome | walk-in anônimo>"`, mais, quando for o caso, `"; tinha check-in"` e `"; pagamentos removidos: total N centavos (dinheiro A, square B, etransfer C)"`. Só os métodos com valor > 0 entram nos parênteses. Função pura `detalheRemocao(r *Reserva) string`, testável sem emulador. Continua um só `tx.Create` de audit, na mesma transação do `tx.Delete`.
- **Vocabulário da UI:** "Remover reserva" (não "Cancelar"). Snackbar `"Reserva removida."`.
- **Lib pura nova `frontend/src/lib/remocaoReserva.ts`:** `avisosRemocao(r: {checkedInAt, payments}) → string[]`.
  - Com check-in: `"Esta reserva já tem check-in: a pessoa pode já estar no salão."`
  - Com pagamentos: `"Pagamentos de $X deixam de aparecer no Relatório financeiro e na conta do fundo de caixa (Σ dinheiro)."`, com X = total pago.
- **Componente novo `RemoverReservaConfirm.svelte`:** recebe o rótulo da reserva, os avisos, `onconfirm`, `oncancel` e `disabled`. Usado nas duas telas.
- **Caixa:** ação "Remover" (ícone `delete` + texto) no grupo de ações de **toda** linha. Abre uma expansão nova `{tipo: "remocao", id}` na máquina de expansão única, que fica mutuamente exclusiva com edição/pagamento/walk-in como hoje. Um 404 concorrente vira o snackbar `"reserva não encontrada"`, e o `onSnapshot` ressincroniza a lista.
- **Reservas:** o link de texto "Cancelar reserva" vira botão visível `"Remover reserva"` (variante outlined, cor de erro, ícone `delete`), **sem** o `{#if !r.checkedInAt}`. A área de confirmação expandível usa `RemoverReservaConfirm`.

### D5. Compras de emergência = subcoleção `eventos/{id}/compras`, realtime no Caixa

- **Documento:**
  - `descricao` (string, trim, 1 a 200 runas)
  - `valor` (int, centavos CAD, > 0)
  - `createdAt`, `createdBy` (`pr.PessoaID`), `updatedAt`
- **Por que subcoleção e não array no evento:** `UpdateFundoCaixa`/`UpdateEvento` regravam o evento inteiro via `eventoData`, e um array novo ali seria mais um campo que um dos lados esquece (Risco 2). Editar ou remover por id também é mais simples que por índice.
- **Arquivos novos** `compra_types.go`, `compra_service.go` e `compra_handler.go`, no molde de `produto_*.go`.
- **Mutações:**
  - Cada uma é uma `RunTransaction`: `requireAlmoco` e validação antes de I/O, depois `getEventoInTx` + `checkEditWindow` (BR-ACL-014), depois a escrita e o audit no mesmo `tx`.
  - O audit usa entidade `"evento"` e id do evento, para o registro aparecer junto do evento. A mensagem leva compraId, descrição e valor (decisão P4).
  - `PATCH` é substituição completa (descrição e valor obrigatórios).
  - `PATCH`/`DELETE` de compra inexistente → 404 `"compra não encontrada"`.
- **`DeleteEvento`** passa a apagar `compras` em cascata, na mesma transação, e `DeleteEventoResult` ganha `comprasRemovidas` (aditivo).
- **Inventário do reset do importador (Critic R2-B2):** `importacao/modulo.go` (`DescritoresPorFonte[FonteAlmoco]`) lista toda coleção do módulo, e `TestModulos_InventarioCobreTodaColecaoDeDominio` (`importacao/modulo_test.go`) falha para qualquer constante de coleção exportada pelo pacote `almoco` que não esteja lá. A constante nova `ComprasSubcollection` derrubaria `just test`, e o reset do módulo Almoço deixaria `eventos/{id}/compras` órfãs ao apagar os eventos. Entra o descritor `{Caminho: "eventos/{id}/compras/{id}", Colecao: almoco.ComprasSubcollection, CollectionGroup: true, EntityType: "compra"}` (Passo 16b). Collection group é seguro: nenhuma outra subcoleção se chama `compras` no código. O inventário é lido por mais três caminhos, e um deles tem teste que fixa o tamanho (Critic R3-B1): `verificarAlvo` conta todo descritor de todas as fontes (`TestVerificarAlvo_EstadoAntes_ContaTodosOsDescritores` espera exatamente 9 hoje), a verificação pós-escrita do `Executar` compara a contagem de cada descritor da fonte com `rel.Contagens` (compras = 0 depois do reset, e o importador não escreve compras, então bate) e `CarregarContagemModulo` só soma. A limpeza dos testes de reset (`limparParaReset`) tem a lista de subcoleções fixa e também precisa de `compras`.
- **Realtime:** a regra nova em `firestore.rules` usa o mesmo predicado dos irmãos (rules não cascateiam, AD-031). `realtime/compras.ts` espelha `realtime/produtos.ts`. O Caixa assina no `onMount`/troca de evento, como reservas, evento e produtos. Na troca de evento, `ativarEvento` zera `compras` junto de `reservasRaw` e `produtos`; o erro do listener segue o de reservas (snackbar e banner "Recarregar"), não o silencioso de produtos, porque sem compras a Diferença fica errada sem aviso (Critic R3-W2).
- **Relatório:** carga HTTP única via `api.listCompras` (`GET`), como já faz com reservas.
- **Diferença:**
  - `calcularDiferenca` ganha o parâmetro **obrigatório** `somaComprasCents`. Obrigatório para o compilador apontar todo chamador: `FundoCaixaPanel` e `resumoFundo`.
  - Fórmula: `valor = esperado − somaDinheiro + somaCompras`, nas duas variantes. Com 0 compras, o valor é idêntico ao de hoje.
  - `ResultadoDiferenca` ganha `somaComprasCents`.
  - Função pura `somaCompras(compras)`.
- **UI do Caixa:**
  - Componente novo `ComprasEmergenciaPanel.svelte`, logo acima do `FundoCaixaPanel`.
  - Conteúdo: lista (descrição, valor, editar e remover com confirmação inline), total, e formulário (Descrição, Valor `$`, "Registrar compra").
  - Bindables `sujo`/`salvando` entram na guarda de troca de evento, como `fundoSujo`/`fundoSalvando`: as duas recusas de `escolherEvento` e o `disabled` do `SeletorEvento`. O painel fica dentro do mesmo `{#key}` do `FundoCaixaPanel` (Critic R3-W2).
- **`FundoCaixaPanel`** recebe a prop `somaComprasCents` e mostra a linha `"+ Compras de emergência"` na tabela da Diferença **só quando > 0**. Sem compras, o painel fica visualmente idêntico.
- **Relatório:** a seção Dinheiro ganha o bloco "Compras de emergência" (descrição e valor, mais o total). `resumoFundo(evento, reservas, compras)` repassa a soma, e o valor fica idêntico ao do Caixa (BR-ALM-CXA-021).

### D6. Subtotal "falta servir" da Cozinha: frontend puro

- **Decidido pela dona (2026-12-03, Q1 (b)):** dentro do subtotal, o infantil conta **0,5**, para bater com a comida na panela.
- **Funções puras** em `cozinhaPreparo.ts`:
  - `naoChegaramPesoPorTipo(reservas)`: mesmo filtro de `naoChegaramPorTipo`, mas somando `quantidade × peso(categoria)`. Usa a constante `PESO` que já existe em `cozinhaPreparo.ts` (espelho de `categoriaWeight`: adulto 1, infantil 0,5), sem criar outra (Critic R1-N1).
  - `faltaServirPorTipo(naoChegaramPeso, evento) → Record<tipo, number | null> | null`. Devolve `null` em véspera (o mesmo critério do `modoVespera` da Cozinha: `tradicionalWalkinRemaining === null`); senão, por tipo, `naoChegaramPeso[t] + pool_t`, com pool negativa somando o valor real. Uma pool isolada `null` (a API aceita PATCH parcial de pools) dá `null` naquele tipo, exibido como "—" (Critic R1-N2).
- **O número "Não chegaram" exibido hoje não muda:** continua uma contagem, com infantil = 1. Só o subtotal usa peso.
- **Exibição:** no modo dia, a Cozinha mostra o terceiro número "Falta servir" por tipo, ao lado de "Não chegaram" e da `WalkinControl`, formatado com `formatCapacity` (a fração aparece como nos outros contadores). Como "Não chegaram" conta infantil como 1 e o subtotal como ½, os números não somam exatamente quando há infantil; a seção "Falta servir" leva a legenda fixa `"não chegaram + vagas; infantil conta ½"` (Critic R1-N3, responde ao R3).
- **Tempo real:** vem dos `onSnapshot` de reservas e evento que já existem. Walk-in no Caixa consome a pool; check-in tira de "não chegaram"; remover devolve os dois.
- **Take-out** já está fora de `naoChegaramPorTipo` e das pools.

### D7. Lista do Caixa completa

- **`resumoItensCaixa(r) → string[]`** em `caixaTable.ts`. Lista, nesta ordem:
  - pratos, no formato de hoje (`"2× tradicional (adulto)"`);
  - produtos (`"1× Pudim"`);
  - o acréscimo avulso (`"Acréscimo $5.00"`) quando `extraCharge > 0`.
- **Renderização:** cada item num `<span>` em contêiner `flex-wrap`, sem `text-overflow: ellipsis` nem corte, para que 6 ou mais itens quebrem linha. Substitui `formatResumoItens`.
- **`totalPago(r) → number`** (soma de `payments`). Na coluna A pagar, quando `> 0`, aparece `"Pago $X"` junto do que já existe hoje (badge de estado e métodos). Doação e forma continuam como estão.

### D8. Rótulos da divisão: helper puro + ordem de colunas por snippet

- **`rotulosDivisao(deCaixa: boolean)`** em `split.ts`. Devolve:
  - `ordem: ["nova","original"]` com `deCaixa`, ou `["original","nova"]` sem;
  - títulos `"Agora"`/`"Depois"` com `deCaixa`, ou `"Nova"`/`"Original"` sem;
  - rótulos das anotações, sufixo dos aria-labels de quantidade (`"para a reserva de agora"` vs `"para a nova reserva"`), o texto de pagamentos (`"... vai para a reserva de agora (à esquerda)"` vs o texto atual) e os dois avisos de lado sem valor efetivo (hoje `"⚠ Lado esquerdo sem valor efetivo."` / `"⚠ Lado direito sem valor efetivo."`, fixos por posição; passam a nomear a coluna, ex. `"⚠ Agora sem valor efetivo."`) (Critic R1-W2).
- **Página `dividir`:** cada coluna vira um `{#snippet}` (Svelte 5), renderizado na ordem de `ordem`. O payload **não muda** (`left` = original, `right` = nova, `checkInNova: deCaixa`). Só a apresentação muda, e o DOM fica na ordem visual (acessível, sem `order` de CSS).
- **Onde ficam os inputs de quantidade (Critic R1-W2).** Fato do código: os inputs que decidem quanto vai para a nova (`rightItemQty`, `rightProdQty`, `rightExtra`) moram hoje na coluna **Original**, na forma `rótulo  lq | [input rq]`: o que fica à esquerda do `|` é da coluna da esquerda e o input à direita do `|` é o que vai para a coluna da direita. A coluna Nova só mostra `rq`. Trocar a ordem das colunas sem mexer nisso deixaria os inputs na coluna "Depois" (direita) editando a quantidade de "Agora" (esquerda), com o `|` apontando para o lado errado. Regra: a linha editável fica **sempre na coluna da esquerda**, com o valor daquela coluna à esquerda do `|` e o da coluna da direita à direita:
  - fora do Caixa (`Original` à esquerda): `rótulo  lq | [input rq]`, como hoje;
  - pelo Caixa (`Agora` = nova à esquerda): `rótulo  [input rq] | lq`; a coluna "Depois" (original) mostra `lq` só leitura.
  - O estado (`rightItemQty` etc.) e o payload não mudam: o input continua editando a quantidade da **nova**. Os aria-labels acompanham pelo helper.
  - **Linhas de pagamento (Critic R2-W2):** a seção Pagamentos fica fora das colunas, mas cada linha hoje é `método  lq → [input rq] / total` (o valor da original à esquerda, o input da nova à direita, l. 575-596). Pelo Caixa, com "Agora" (nova) à esquerda, a mesma regra vale: `método  [input rq] ← lq / total`, ou seja, o valor de cada coluna do lado em que a coluna está. Os aria-labels do input de pagamento (`"<método> para a nova reserva (centavos)"`) e do input de cobrança extra (`"Cobrança extra para a nova reserva (centavos)"`) também vêm do helper (`"... para a reserva de agora ..."` pelo Caixa).
- **Anônimo na divisão:** a guarda `"Selecione ou crie uma pessoa nos dois lados"` passa a valer só quando a original **não** é anônima. Com original anônima, lado vazio = anônimo (D1).

### D9. BRs, AD e STATE

- **AD-080** (novo; era "AD-081" até a Critic R1-W1: o cabeçalho do `specs/STATE.md` diz "Próxima entrada disponível: AD-080" e não há AD-080 gravado. Conferir de novo no Passo 63 e usar o próximo livre) registra o pacote de decisões D1 a D5: anônimo persistido, gate por fase (2 grupos no período de reservas, 3 tipos no dia) com estouros estruturados, pagamento junto no corpo, remoção sempre permitida e compras em subcoleção. Revoga em parte o AD-046 (só no walk-in) e revoga a BR-ALM-RSV-015, sem apagar o histórico.
- **BRs revisadas**, conforme a lista do Analyst §Regras e do Delta, em `docs/business-rules/almoco-fraterno/{reservas,caixa,eventos}.md`:
  - RSV-002, 007, 008, 015 (revogada, com nota), 017, 018, 020, 024, 027
  - EVT-012, 013, 019
  - CXA-003, 005, 006, 015, 018, 020 a 023, 027
  - BR nova para compras de emergência (CXA, próximo número livre)
- **Jornadas e personas** (Critic R1-W5): `docs/journeys-caixa-feijoada.yaml` e `docs/journeys-reservador-feijoada.yaml` citam a BR-ALM-RSV-015 ("check-in não pode ser cancelada", "botão não exibido") e o walk-in com pessoa como única fonte de nome; `docs/user-personas.md` descreve a Cozinha no dia só com "não chegaram + pools" e o Caixa sem compras nem walk-in anônimo. `docs/journeys-cozinha-feijoada.yaml` diz que walk-in com pool 0 é aceito porque a "UI avisa mas API decrementa" (l. 22, EVT-019 antiga) e o cenário do dia do evento (l. 58-64) não tem "falta servir" (Critic R2-W5). Passam a refletir o comportamento novo (Passo 63b).

### D10. Rules e deploy

- **`firestore.rules`** ganha o bloco `match /eventos/{eventoId}/compras/{compraId}` (read com o predicado de `roles.almoco`, write false). O deploy de rules é feito pelo `deploy.yaml` em cada env (firebase.md §5), antes do frontend. Nenhum passo manual novo.
- **Sem env var nova, sem index composto** (lista de compras ordenada por `createdAt` usa index de campo único automático) e **sem mudança de CORS**.

## Contrato de API

Todas as rotas ficam sob `/api/v1/almoco`, no grupo com `pessoas.RequirePrincipal()`. Papel mínimo em todas: `roles.almoco` (qualquer valor), checado antes de I/O (`requireAlmoco`). Erros em pt-BR, com corpo `{"error": "..."}` e, só no 409 de estouro do gate de 3 tipos (D2), `"estouros": [...]`.

| Método | Rota | Request body | Response | Mudança |
|--------|------|--------------|----------|---------|
| POST | `/eventos/{id}/reservas` | `ReservaPayload` + `payments?: Payment[]`; `pessoaId` pode faltar quando `walkIn: true` | 201 `Reserva` (+ `anonimo`) | D1, D2, D3 |
| PATCH | `/eventos/{id}/reservas/{reservaId}` | `ReservaPayload` + `payments?: Payment[]` + `caixa?: bool` | 200 `Reserva` | D1, D2, D3 |
| DELETE | `/eventos/{id}/reservas/{reservaId}` | — | 200 `{reservaId, eventoId}` | D4: sem 409 por check-in |
| POST | `/eventos/{id}/reservas/{reservaId}/divisao` | `SplitReservaPayload` (inalterado) | 200 `{original, nova}` (+ `anonimo` em cada) | D1: lado vazio de original anônima fica anônimo |
| GET | `/eventos/{id}/compras` | — | 200 `Compra[]` ordenado por `createdAt` | **nova** (D5) |
| POST | `/eventos/{id}/compras` | `{descricao: string, valor: int}` | 201 `Compra` | **nova** (D5) |
| PATCH | `/eventos/{id}/compras/{compraId}` | `{descricao: string, valor: int}` (substituição completa) | 200 `Compra` | **nova** (D5) |
| DELETE | `/eventos/{id}/compras/{compraId}` | — | 200 `{compraId, eventoId}` | **nova** (D5) |
| DELETE | `/eventos/{id}` | — | 200 `{..., comprasRemovidas}` | D5: cascata |

**Tipos novos e alterados (Go → JSON):**

```go
// reserva_types.go
type Reserva struct { ...; Anonimo bool `json:"anonimo"` }          // D1
type ReservaPayload struct {
    ...                                                              // campos atuais intactos
    Payments []Payment `json:"payments"` // D3: opcional; validado pré-I/O
    Caixa    bool      `json:"caixa"`    // D2: só o PATCH lê; POST usa WalkIn
}
type Estouro struct {                                                // D2
    Motivo string `json:"motivo"` // "vaga" | "estoque" | "pessoa-duplicada"
    Nome   string `json:"nome"`   // tradicional|simples|vegana | nome do produto | ""
}

// service.go
type HTTPError struct { Code int; Message string; Estouros []Estouro } // D2

// compra_types.go                                                   // D5
type Compra struct {
    ID        string    `json:"id"`
    Descricao string    `json:"descricao"`
    Valor     int       `json:"valor"` // centavos CAD, > 0
    CreatedAt time.Time `json:"createdAt"`
    CreatedBy string    `json:"createdBy"`
    UpdatedAt time.Time `json:"updatedAt"`
}
type CompraPayload struct { Descricao string `json:"descricao"`; Valor int `json:"valor"` }
type DeleteCompraResult struct { CompraID string `json:"compraId"`; EventoID string `json:"eventoId"` }
```

**Status e mensagens novas ou alteradas:**

| Caso | Status | Mensagem (pt-BR) |
|------|--------|------------------|
| Gate de 3 tipos (`date <= hoje`, ou Caixa em qualquer data), estouro sem `force` | 409 + `estouros` | composta por `mensagemEstouros` (D2), ex.: `"Sem vaga de walk-in: vegana. Estoque esgotado: Pudim."` |
| POST sem `walkIn` e sem `pessoaId` | 400 | `"pessoa é obrigatória"` (inalterado) |
| PATCH `pessoaId: null/""` em reserva não anônima | 400 | `"pessoa é obrigatória"` (inalterado, mas agora decidido dentro da tx) |
| `payments[i]` inválido em POST/PATCH | 400 | as de `validateSinglePayment` (inalteradas) |
| DELETE de reserva com check-in | **200** (antes 409) | — |
| Compra com `valor <= 0` | 400 | `"o valor da compra deve ser maior que zero"` |
| Compra com descrição vazia (após trim) | 400 | `"informe o que foi comprado"` |
| Compra com descrição > 200 runas | 400 | `"a descrição da compra pode ter no máximo 200 caracteres"` |
| PATCH/DELETE de compra inexistente | 404 | `"compra não encontrada"` |
| Evento fora da janela de 90 dias (compras) | 409 | `"evento fora da janela de edição de 90 dias"` (mensagem existente) |
| Evento inexistente (compras) | 404 | `"evento não encontrado"` |

**No período de reservas (`date > hoje`), fora do Caixa** (gate de 2 grupos), o comportamento de 409 é byte a byte o de hoje, exceto que só dispara quando a operação aumenta o grupo (Q6 (b)): mesmas mensagens, sem `estouros`, primeiro erro vence.

## Modelo de dados Firestore

**Alterado: `eventos/{eventoId}/reservas/{reservaId}`**

| Campo | Tipo | Mudança |
|-------|------|---------|
| `anonimo` | bool | **novo, aditivo.** Ausente = `false` (toda reserva existente em produção). `true` só em walk-in criado sem pessoa, sempre com `pessoaId: ""`. Gravado e lido em `reservaData`/`snapToReserva` (D1, Risco 2) |
| `pessoaId` | string | Sem mudança de tipo. `""` agora pode significar anônimo (`anonimo: true`) ou órfã legada (`anonimo` ausente/false) |

Sem migração. Leitura de doc antigo: `anonimo` ausente → `false` (Go: type assertion falha → zero value; TS: `data.anonimo === true`).

**Nova: `eventos/{eventoId}/compras/{compraId}`**

| Campo | Tipo | Notas |
|-------|------|-------|
| `descricao` | string | trim, 1 a 200 runas |
| `valor` | int | centavos CAD, > 0 |
| `createdAt` | timestamp | |
| `createdBy` | string | `pr.PessoaID` (AD-001) |
| `updatedAt` | timestamp | |

Evento sem a subcoleção = "nenhuma compra" (soma 0), sem migração. Index: nenhum composto. `GET` ordena por `createdAt` no servidor (`OrderBy("createdAt", Asc)`, index de campo único automático).

**Inalterado:** `eventos/{eventoId}`. Capacidades, pools e fundo de caixa ficam com os mesmos campos (modelo de capacidade inalterado, decisão C).

**`firestore.rules`: bloco novo**, irmão de `produtos`, com predicado literal repetido (rules não cascateiam, AD-031):

```
match /eventos/{eventoId}/compras/{compraId} {
  allow read: if request.auth != null
    && get(/databases/$(database)/documents/pessoas/$(
         get(/databases/$(database)/documents/users/$(request.auth.uid)).data.pessoaId
       )).data.roles.almoco != null;
  allow write: if false;
}
```

Deploy pelo `deploy.yaml` (firebase.md §5). Até o deploy das rules num env, o listener de compras do Caixa falha com `permission-denied`. O Caixa trata como os outros listeners (snackbar + "Recarregar") e o resto da tela segue funcionando.

## Smoke end-to-end (Playwright)

**Aplica?** Sim. A feature muda fluxos multi-passo que o voluntário percorre no browser: walk-in, confirmação, pagamento junto, remoção, compras, subtotal da Cozinha e divisão.

**Matriz de acesso por role:** nenhuma rota nova e nenhum guard novo. As rotas tocadas (`/almoco/caixa`, `/almoco/cozinha`, `/almoco/eventos/[id]/reservas`, `.../dividir`, `/almoco/relatorio-financeiro`) já estão cobertas por `smoke.test.ts` (`almoco` acessa; `roles = {}` e papéis sem `almoco` são redirecionados). Sem linha nova na matriz.

| Rota | almoco: voluntario | gestao: admin + almoco | atendimento: * (sem almoco) | roles = {} |
|------|--------------------|------------------------|-----------------------------|------------|
| rotas tocadas (acima) | acessa (inalterado) | acessa (inalterado) | redireciona (inalterado) | redireciona (inalterado) |

**Happy-paths críticos** (9; arquivo novo `frontend/e2e/lancamento-almoco.test.ts`, role `almoco`; o arquivo semeia os próprios eventos via Admin REST com `Bearer owner`, no padrão de upsert por id fixo de `caixa-tabela.test.ts`).

**Regras de seed e navegação (Critic R1-W4).** O `caixa-tabela.test.ts` semeia em **+7 dias**, não hoje, então o padrão não cobre "evento de hoje":

- **Data de "hoje" em Toronto.** Os e2e existentes calculam a data com `d.toISOString().slice(0, 10)`, que é UTC: depois das 19h/20h em Toronto ela já é amanhã, e o evento "de hoje" cairia no período de reservas (gate de 2 grupos). O caminho 9 falharia só à noite. A data de hoje vem de um helper em Toronto (`Intl.DateTimeFormat("en-CA", {timeZone: "America/Toronto"})`, como `todayTorontoISO` do SPA).
- **Só os caminhos que dependem da data usam hoje:** o 9 (Nova reserva no dia). Os caminhos do Caixa (1 a 4, 6) e da Cozinha (7) dependem de vagas abertas, não da data, e usam um evento em +7 dias com vagas semeadas. O 5 e o 8 não dependem de nenhum dos dois.
- **Navegação sempre com `?evento=<id>`** (`/almoco/caixa`, `/almoco/cozinha`, `/almoco/eventos/<id>/reservas/...`). Caixa e Cozinha escolhem por padrão o evento mais próximo de hoje. Um evento de hoje que sobre de uma execução interrompida passaria a ser o padrão e quebraria os e2e que abrem `/almoco/caixa` sem parâmetro (`caixa-tabela`, `caixa`, `caixa-produtos-inline`).
- **Limpeza no `beforeAll` e no `afterAll`**, incluindo `reservas`, `produtos` e `compras` dos eventos semeados. A limpeza no `beforeAll` cobre a execução anterior que morreu antes do `afterAll`.

1. **Walk-in anônimo + pagamento junto:** no Caixa, sem escolher pessoa, adicionar 1 sobremesa e $X em dinheiro, depois "Adicionar". A linha aparece com `"há"` na célula Nome, o resumo mostra o doce e a coluna A pagar mostra `"Pago $X"`.
2. **Estouro com confirmação:** com a pool de vegana em 0, criar walk-in com 1 vegana adulto. Aparece a confirmação com o texto `"vegana"`. "Voltar" não cria nada e o rascunho continua. "Confirmar e salvar" cria, e o chip de vagas de vegana mostra `-1`.
3. **Edição no Caixa sem checkbox:** abrir a edição de uma linha. O texto `"Forçar (capacidade/disponibilidade esgotada)"` não existe. Acrescentar um item e salvar.
4. **Remover com check-in no Caixa:** numa reserva com check-in e pagamento, "Remover" mostra os dois avisos (check-in e pagamentos). Confirmar faz a linha sumir.
5. **Remover em Reservas:** numa reserva com check-in, o botão `"Remover reserva"` está visível. Confirmar remove o card.
6. **Compra de emergência:** registrar "Farinha" $12.00. Aparece na lista com o total, e a Diferença do `FundoCaixaPanel` (com fundo final contado) muda em +$12.00. Editar para $10.00 e depois remover, conferindo que a Diferença acompanha.
7. **Cozinha:** com uma reserva dine-in não chegada (2 tradicional) e pool de tradicional = 3, aparece "Falta servir" = 5. Depois de um walk-in de 1 tradicional no Caixa, o valor vira 4 sem reload. Isso cobre o tempo real. A reserva não chegada e a pool são semeadas direto por Admin REST: criada pela API com as vagas abertas, a reserva consumiria 2 da pool (`walkinPoolUpdates`) e o valor inicial seria 3, não 5 (Critic R4-N4).
8. **Divisão pelo Caixa:** abrir `.../dividir?de=caixa`. O primeiro cabeçalho de coluna é `"Agora"` e o segundo `"Depois"`. Por `/reservas` (sem `de=caixa`), os cabeçalhos são `"Original"` e `"Nova"`.
9. **Nova reserva no dia do evento (§Esquema de contadores):** com evento de hoje e vagas abertas, `meatRemaining` 0 e vaga de tradicional 3, criar pela Nova reserva 1 tradicional adulto. Salva sem confirmação. Com a pool de tradicional em 0, a confirmação aparece nomeando `"tradicional"`.

**Testes e2e existentes que mudam** (o Coder ajusta e não apaga a intenção):

- `vinculo-obrigatorio-almoco.test.ts`: os casos que provam "walk-in no Caixa exige pessoa" passam a provar o oposto (walk-in sem pessoa é aceito; nome digitado sem selecionar → snackbar de D1). Os casos da Nova reserva continuam exigindo pessoa.
- `reservas.test.ts`: "Cancelar reserva" vira "Remover reserva" e aparece também com check-in. O fluxo de "Forçar mesmo assim" da Nova reserva fica intacto. Conferir que o caso de capacidade de carne roda com evento de **data futura** (período de reservas): num evento de hoje, o gate passa a ser o de 3 tipos (§Esquema de contadores) e o caso mudaria de sentido. Os e2e que semeiam o evento de hoje para Nova reserva com estouro de carne precisam passar para data futura.
- `caixa.test.ts`: remoção e vocabulário.
- `caixa-tabela.test.ts`: resumo de itens completo e A pagar com "Pago".
- `fundo-caixa.test.ts` e `relatorio-financeiro.test.ts`: só se algum seletor quebrar. Sem compras, a Diferença é idêntica.
- `divisao.test.ts` e `caixa-split.test.ts`: cabeçalhos "Agora"/"Depois" quando `de=caixa`.

**Seed novo:** nenhum role novo (reusa `almoco` de `users.ts`). As limpezas que apagam eventos semeados (ex.: `clearEventoSemeado` em `almoco-produtos.test.ts`, `clearEventos` em `almoco-eventos.test.ts`) precisam apagar também a subcoleção `compras` onde o teste a cria. Isso vale para o teste novo, e os helpers existentes só se o teste criar compras.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `backend/internal/almoco/compra_types.go` | `Compra`, `CompraPayload`, `DeleteCompraResult`, `ComprasSubcollection = "compras"` (D5) |
| `backend/internal/almoco/compra_service.go` | `ListCompras`, `CreateCompra`, `UpdateCompra`, `DeleteCompra`, `validateCompraPayload` (D5) |
| `backend/internal/almoco/compra_handler.go` | 4 handlers finos (D5) |
| `backend/internal/almoco/compra_service_test.go` | permissão/validação sem emulador |
| `backend/internal/almoco/compra_handler_test.go` | httptest (403/400 de corpo inválido), padrão de `produto_handler_test.go` |
| `backend/internal/almoco/compra_integration_test.go` | CRUD + audit na mesma tx + janela 90d + cascata de `DeleteEvento` (emulator) |
| `backend/internal/almoco/estouro_caixa_test.go` | tabela de `estourosVagas`/`mensagemEstouros`/`detalheRemocao` (sem emulator) |
| `backend/internal/almoco/lancamento_integration_test.go` | anônimo, gate por fase, pagamento junto, remoção com check-in, divisão de anônima (emulator) |
| `frontend/src/lib/realtime/compras.ts` (+ `.test.ts`) | listener `onSnapshot` de `eventos/{id}/compras` (D5) |
| `frontend/src/lib/compras.ts` (+ `.test.ts`) | `somaCompras`, `validarCompraDraft` (puro) (D5) |
| `frontend/src/lib/remocaoReserva.ts` (+ `.test.ts`) | `avisosRemocao` (D4) |
| `frontend/src/lib/pagamentoRascunho.ts` (+ `.test.ts`) | rascunho de pagamento do chamador: `pagamentosDoRascunho`, `rascunhoPagamentoValido`, `rascunhoPagamentoSujo` (D3, Critic R1-B1) |
| `frontend/src/lib/components/PaymentForm.test.ts` | não existe hoje; criado no Passo 42 |
| `frontend/src/lib/components/RemoverReservaConfirm.svelte` (+ `.test.ts`) | confirmação de remoção com avisos (D4) |
| `frontend/src/lib/components/ComprasEmergenciaPanel.svelte` (+ `.test.ts`) | lista/registro/edição/remoção de compras no Caixa (D5) |
| `frontend/e2e/lancamento-almoco.test.ts` | smoke dos 9 happy-paths |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/almoco/service.go` | `HTTPError.Estouros`; `DeleteEvento` apaga `compras` em cascata |
| `backend/internal/almoco/types.go` | `DeleteEventoResult.ComprasRemovidas` |
| `backend/internal/almoco/handler.go` | `writeServiceError` emite `estouros`; 4 rotas de compras no `Router()` |
| `backend/internal/almoco/reserva_types.go` | `Reserva.Anonimo`, `ReservaPayload.Payments`/`.Caixa`, `Estouro` |
| `backend/internal/almoco/reserva_service.go` | D1 (anônimo em create/update, `identidadeDaReserva`, `reservaData`/`snapToReserva`), D2 (gate por fase, `estourosVagas`, `mensagemEstouros`), D3 (payments), D4 (sem RSV-015, `detalheRemocao`) |
| `backend/internal/almoco/split_service.go` | D1: original anônima → lado vazio anônimo; `identidadeDaReserva` |
| `backend/internal/almoco/*_test.go` existentes | os que afirmam o comportamento revogado: delete com check-in → 409 (`reserva_integration_test.go`), walk-in sem pessoa → 400 (`reserva_pessoa_obrigatoria_integration_test.go`), mensagem de audit "reserva cancelada" |
| `backend/internal/almoco/reserva_service_test.go` | `TestUpdateReserva_PessoaIdNull_Returns400` e `..._PessoaIdVazio_Returns400` usam `NewService(nil)` e esperam o 400 pré-I/O; com a checagem dentro da tx (D1) eles entrariam em `RunTransaction` com cliente nil (panic). Saem do unit e o caso vira integração (Passo 21 (c)) (Critic R2-B3) |
| `backend/internal/importacao/modulo.go` (+ `reset_integration_test.go`, `executar_test.go`) | descritor de `compras` no inventário do reset do Almoço (D5, Critic R2-B2); `limparParaReset` limpa também `compras` por collection group, e `TestVerificarAlvo_EstadoAntes_ContaTodosOsDescritores` passa a esperar 10 descritores contados (Critic R3-B1) |
| `backend/internal/pessoasmerge/*_integration_test.go` | 1 caso: mesclagem não toca reserva anônima |
| `firestore.rules` | bloco `compras` (D10) |
| `frontend/src/lib/types.ts` | `Reserva.anonimo` (`RawReserva` herda por `Omit`); `Compra`; `Estouro` |
| `frontend/src/lib/api.ts` | payloads, que moram aqui e não em `types.ts` (Critic R3-W1): `CreateReservaPayload`/`UpdateReservaPayload` com `payments?`, `caixa?`, `pessoaId?` opcional no create, e comentários de obrigatoriedade revistos; `CompraPayload`; retorno inline de `deleteEvento` com `comprasRemovidas`. `apiFetch` anexa `estouros`; `listCompras`/`createCompra`/`updateCompra`/`deleteCompra` |
| `frontend/src/lib/realtime/reservas.ts` | `normalizeReserva` lê `anonimo` |
| `frontend/src/lib/identidadeReservas.ts` | anônimo → `name/contact ""`; `ROTULO_ANONIMO` |
| `frontend/src/lib/format.ts` | `idadeRelativa(createdAtISO, agoraMs)` |
| `frontend/src/lib/caixaTable.ts` | `resumoItensCaixa`, `totalPago`; anônimo não casa busca; `sortRows` por nome com anônimos no fim (Critic R1-W3) |
| `frontend/src/lib/reservasOrdenacao.ts` | `compararNome` com anônimos no fim, por `createdAt` (Critic R1-W3) |
| `frontend/src/lib/components/pessoas/VinculoPessoaControl.svelte` | só o comentário do ramo `pessoaId === ""` (Critic R1-B2) |
| `frontend/src/lib/cozinhaPreparo.ts` | `naoChegaramPesoPorTipo`, `faltaServirPorTipo` |
| `frontend/src/lib/fundoCaixa.ts` | `calcularDiferenca` com `somaComprasCents` |
| `frontend/src/lib/relatorioFinanceiro.ts` | nome/ordem do anônimo; `resumoFundo(evento, reservas, compras)`; bloco de compras |
| `frontend/src/lib/folhaTakeout.ts` | rótulo do anônimo |
| `frontend/src/lib/split.ts` | `rotulosDivisao` |
| `frontend/src/lib/components/OverrideConfirm.svelte` | props opcionais `titulo`, `pergunta`, `rotuloConfirmar` |
| `frontend/src/lib/components/PaymentForm.svelte` | modo embutido (`mostrarBotao={false}` + bindable `rascunho: RascunhoPagamento`, sem `<form>`; D3 revisada na Critic R1-B1, tabela corrigida na R2-W3) |
| `frontend/src/lib/vinculoMensagens.ts` | só o comentário: o Caixa deixa de comparar a mensagem (D2, Critic R2-N2) |
| `frontend/src/lib/components/FundoCaixaPanel.svelte` | prop `somaComprasCents` e linha condicional |
| `frontend/src/lib/components/ReservaCard.svelte` | rótulo do anônimo |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | D1 a D5, D7: walk-in sem pessoa, idade relativa, gate por `estouros`, sem checkbox, pagamento junto, Remover, compras, resumo completo |
| `frontend/src/routes/(app)/almoco/cozinha/+page.svelte` | "Falta servir" (D6) |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` | botão "Remover reserva" sempre visível + `RemoverReservaConfirm` (D4) |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/+page.svelte` | salvar sem pessoa quando a reserva é anônima: guarda **e** `podeSalvar` (D1, Critic R2-B1) |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/dividir/+page.svelte` | snippets por coluna + `rotulosDivisao`, linhas de pagamento na mesma regra (D8, Critic R2-W2); guarda de pessoa, `required` e `podeConfirmar` só para não anônima (D1, Critic R2-B1) |
| `frontend/src/routes/(print)/almoco/folha-takeout/+page.svelte` | rótulo do anônimo (se a página monta nome fora de `folhaTakeout.ts`) |
| `frontend/src/routes/(print)/almoco/relatorio-financeiro/+page.svelte` | carga de compras + bloco Compras na seção Dinheiro |
| `frontend/e2e/*.test.ts` listados na seção Smoke | ajuste ao comportamento novo |
| `docs/business-rules/almoco-fraterno/{reservas,caixa,eventos}.md` | revisão de BRs (D9) |
| `docs/journeys-caixa-feijoada.yaml`, `docs/journeys-reservador-feijoada.yaml`, `docs/journeys-cozinha-feijoada.yaml`, `docs/user-personas.md` | RSV-015 revogada, walk-in anônimo, remoção, compras, "falta servir", EVT-019 revisada (D9, Critic R1-W5, R2-W5) |
| `specs/STATE.md` | AD-080 (D9) |

## Dependências entre passos

Numeração de `tasks.md`.

- **Backend em cadeia no mesmo pacote:**
  - Passos 2 e 3 antes de 4 a 10, que usam `Estouro`, `Anonimo`, `Payments`, `Caixa` e `HTTPError.Estouros`.
  - Passo 5 (`identidadeDaReserva`, `reservaData`) antes de 7 a 10.
  - Passo 6 (funções puras) antes de 7 a 9.
  - Passo 11 antes de 12, 12 antes de 13, e 13 antes de 14.
  - Passo 11 (`ComprasSubcollection`) antes de 16 (cascata) e de 16b (inventário do reset). O 16b precisa entrar antes de qualquer `just test` depois do 11, senão `TestModulos_InventarioCobreTodaColecaoDeDominio` fica vermelho (Critic R2-B2).
  - Passo 15 antes de 16.
- **Testes backend:**
  - 17 depende de 6; 18 de 4; 19 de 7 e 8.
  - 20 e 21 dependem de 5 a 10.
  - 22 a 24 dependem de 12 a 16.
  - 25 depende de 7.
- **Rules:** Passo 1 antes de 29 (listener) e de 59 (e2e de compras no emulador).
- **Frontend:**
  - Passo 26 (tipos) antes de todos os passos frontend.
  - Passo 27 (API e, desde a Critic R3-W1, os payloads de reserva) antes de 44, 46 a 50, 53, 54 e 57.
  - 29 antes de 50.
  - 30 antes de 36, 37, 45 e 46.
  - 31 antes de 46.
  - 32 antes de 51.
  - 33 antes de 52.
  - 34 antes de 36 e 41.
  - 35 antes de 36 e 44.
  - 38 antes de 55.
  - 39 antes de 43, 49 e 53.
  - 40 antes de 47.
  - 41 antes de 50.
  - 35b antes de 42 e 48; 42 antes de 48.
  - 37b sem dependentes de rota (a página de Reservas já chama `ordenarReservas`).
  - 43 antes de 49 e 53.
  - 44 antes de 50.
- **Backend antes do consumidor:** os Passos 7 a 10 e 12 a 16 precedem as rotas 46 a 57, que dependem do contrato para o `just e2e`.
- **Caixa:** os Passos 46 a 51 mexem no mesmo arquivo e são estritamente sequenciais.
- **E2E:** 58 e 59 dependem de todo o backend e frontend (2 a 57) e do Passo 1.
- **Docs:** 60 a 63 (e 63b) só dependem de as decisões estarem estáveis e podem ir a qualquer momento depois do Passo 21 (comportamento provado).
- **Gate:** 64 é o último.

## Paralelização

Com mais de um agente na Fase 4, usar worktree (CLAUDE.md §Workflow). **File locks:** dois passos no mesmo arquivo nunca rodam juntos.

- `reserva_service.go`: Passos 5 a 9 sequenciais.
- `service.go`: Passos 3 e 16. `handler.go`: Passos 4 e 14.
- Caixa `+page.svelte`: Passos 46 a 51 sequenciais.

**Trilhas independentes**, que podem correr em paralelo:

- **Trilha A (backend de reserva):** 2 → 3 → 4 → 5 → 6 → 7 → 8 → 9 → 10, depois os testes 17 a 21 e 25.
- **Trilha B (backend de compras):** 11 → 16b → 12 → 13 → 15 → 16, depois 22 a 24 (o 16b vai logo depois do 11 para o `just test` não ficar vermelho). A trilha A segura os locks de `handler.go` e `service.go` primeiro, então os Passos 14 e 16 esperam os Passos 4 e 3. Na prática, B pode adiantar 11 a 13 enquanto A anda.
- **Trilha C (libs puras do frontend):** 26 e 27 primeiro, depois 28 a 39 em paralelo entre si (cada um no seu arquivo e no seu teste).
- **Trilha D (componentes):** 40 a 45 em paralelo entre si, depois das libs de que dependem.
- **Trilha E (rotas):**
  - o Caixa (46 a 51) é uma só sequência;
  - 52 a 57 rodam em paralelo entre si e com o Caixa (arquivos distintos).
- **Trilha F (docs):** 60 a 63b em paralelo entre si e com a trilha E.
- **Rules:** o Passo 1 é independente de tudo e pode ir primeiro.

## Riscos e questões em aberto

Riscos para o Critic (Fase 3) escrutinar:

- **R1. Anônimo persistido vs. derivado (D1).** O campo `anonimo` é mais uma chave no par `reservaData`/`snapToReserva` (Risco 2 histórico: esquecer um lado apaga o flag no próximo pagamento). O Passo 21(b) trava isso. A alternativa (derivar de `pessoaId == ""`) eliminaria o campo, mas confundiria anônimo com órfã legada, que o Analyst manda distinguir. O Critic deve confirmar que nenhum outro escritor de reservas (importador, carga, `pessoasmerge`, migrações em `scripts/`) regrava o documento inteiro por um mapa próprio. Pelo grep, a mesclagem só atualiza `pessoaId` e o importador usa `CreateReserva`.
- **R2. Flag `caixa` do cliente (D2).** O gate é decidido pelo servidor (data + vagas). O flag só muda algo no período de reservas (exceção E, mantida pela dona, Q3 (a)). O cliente pode mandar o flag fora do Caixa, mas todo cliente já é um voluntário `almoco` com `force` à disposição, então o flag não abre poder novo.
- **R3. Unidade do subtotal da Cozinha (D6). Resolvido (dona, 2026-12-03, Q1 (b)):** o subtotal usa peso (infantil = 0,5). O "Não chegaram" exibido continua como contagem. O Critic confere se a tela deixa claro que os números exibidos não somam exatamente quando há infantil.
- **R4. Gate por `Δt > 0` (D2).** A confirmação só dispara quando a operação consome mais vaga do tipo. Uma edição que **troca** tipo (tira 1 simples e põe 1 tradicional) avalia cada tipo separadamente: dispara se tradicional ficar negativo, mesmo com simples sobrando. É coerente com "as vagas por 3 tipos contam" e com as pools serem independentes (BR-ALM-EVT-015).
- **R5. Assimetria do gate de 2 grupos.** O gate de hoje compara `newMeat < 0` sem `Δ > 0`. **Do dia do evento em diante, o efeito some:** os 2 grupos não gateiam. No período de reservas, o Caixa (E) pode deixar carne/vegana negativos, e a tela de Reservas pede "Forçar" ao só tirar um prato. **Resolvido (Q6 (b)):** o gate de 2 grupos passa a exigir `Δgrupo > 0`.
- **R6. Remoção com check-in devolve pool (D4).** Decidido no Analyst (edge case). Registrado aqui só porque muda o "falta servir" ao vivo. O audit traz `"tinha check-in"` para a conferência.
- **R7. Compras e janela de 90 dias. Resolvido (dona, 2026-12-03, Q2 (a)):** as compras seguem a janela de 90 dias (`checkEditWindow`), como as reservas.
- **R8. Ordem de deploy.** As rules de `compras` são deployadas pelo `deploy.yaml` antes do frontend, no mesmo workflow. Se o frontend subir antes num env sem o deploy das rules, só o painel de compras do Caixa falha (snackbar), e o resto segue.
- **R9. Superfície grande do Caixa (`+page.svelte`, ~1.900 linhas).** Seis passos sequenciais no mesmo arquivo. A máquina de expansão ganha o tipo `"remocao"`, e as guardas de "sujo" ganham o pagamento embutido e as compras. É o maior risco de regressão. Por isso a e2e cobre walk-in, edição, remoção e compras, e as guardas de troca de evento já têm e2e (`almoco-seletor-evento.test.ts`).
- **R10. `OverrideConfirm` com textos do Caixa.** O título e o botão mudam só via props, e os defaults ficam. Os e2e de Reservas que clicam "Forçar mesmo assim" seguem válidos.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente (compras no molde de produtos; reserva estende o service atual)
- [x] Contrato de API definido antes de qualquer código
- [x] Mudança de Firestore identificada: `reservas.anonimo` (aditivo) e a subcoleção `compras` + rule
- [x] Auth + checagem de role antes de I/O incluídas no plano (`requireAlmoco` e validações de payload/pagamento/compra pré-I/O; a decisão de `pessoaId` null que depende de `old` vai para a tx, depois do 403)
- [x] Mutação com audit usa batch/transaction: create/update/delete de reserva, pagamento junto, as 3 mutações de compra e a cascata de `DeleteEvento`, todas numa `RunTransaction` com um `tx.Create` de audit
- [x] CORS considerado: sem mudança de origin
- [x] Plano de teste cobre service (sem emulator), handler (httptest), integration (emulator)
- [x] Smoke e2e decidido explicitamente: aplica, 9 happy-paths, sem matriz nova
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Oportunidades de paralelização e file locks declarados
- [x] Frontend: nenhum guard reativo novo (rotas existentes); o `setInterval` do `agora` no `onMount`/`onDestroy` (não roda no build); store subscribe-only inalterado
- [x] pt-BR em mensagens de erro retornadas (tabela em §Contrato)
- [x] Fase de gate por data (`todayToronto`), modo de exibição pelas vagas (inalterado): §Esquema de contadores. Q6, Q7 e Q8 decididas pela dona
