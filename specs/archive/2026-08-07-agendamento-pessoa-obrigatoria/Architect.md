# Architect: agendamento-pessoa-obrigatoria (P7)

> Phase 2 — Design decisions. Approved before coding begins.
> Implementation checklist is in tasks.md.

## Approach

`Agendamento` passa a exigir `pessoaId` na criação e a ler `name`/`phone` sempre por **join
vivo** com a `Pessoa` vinculada — nunca de um snapshot gravado no próprio documento. É
exatamente o padrão já em produção para `Membro`/`MembroView` (`pessoaInfoFromSnap` +
`orfaoPlaceholder`, `backend/internal/membros/service.go`), replicado aqui com a mesma
duplicação-aceita-entre-módulos que `atendimento.parseNullableField` já usa (cópia local, não
import cruzado).

**Decisão de design que refina o Analyst: `Name`/`Phone` saem também de
`CreateAgendamentoPayload`, não só do documento persistido.** Meu texto original do Analyst.md
(§Scope) só falava em "sai do documento"; relendo o bloco do ROADMAP ("`CreateAgendamentoPayload
.PessoaID` obrigatório... e `Name`/`Phone` saem") e considerando o fluxo real: quando `pessoaId`
é obrigatório, o `POST` não precisa mais carregar nome/telefone — a `Pessoa` já existe (criada
via `POST /pessoas` pelo próprio `PessoaPicker`, no botão "Criar") antes do agendamento ser
submetido. Manter `Name`/`Phone` no payload seria campo morto que o backend ignoraria. Reflete
diretamente no formato do JSON aceito por `POST /atendimento/agendamentos` — é uma mudança de
contrato de API, então fica registrada aqui com destaque em vez de silenciosa. Se a dona preferir
manter os campos (ignorados) por algum motivo de compatibilidade não identificado, é reversível
num único arquivo (`types.go`) antes do Coder rodar.

O shape de resposta continua sendo `Agendamento` (decisão já confirmada pela dona) — `Name`/
`Phone` do struct Go deixam de ser "campo do documento" e passam a ser "campo populado no
momento da leitura", preenchidos depois de `snapToAgendamento` (que já não lê mais essas duas
chaves do documento) por uma função de join local, `pessoaIdentity`.

## API Contract

| Method | Route | Request body | Response | Auth required |
|--------|-------|-------------|----------|---------------|
| POST | `/api/v1/atendimento/agendamentos` | `{pessoaId: string (obrigatório), date, slot?, walkin, notes?}` — **sem** `name`/`phone` | `Agendamento` (name/phone via join) | `roles.atendimento` (qualquer valor) |
| PATCH | `/api/v1/atendimento/agendamentos/{id}` | `{phone, slot, date, status, notes}` — **sem** `name` (já não tinha `pessoaId`, continua sem) | `Agendamento` (name/phone via join) | `roles.atendimento` (qualquer valor) |
| GET | `/api/v1/atendimento/agendamentos?date=` | — | `Agendamento[]` (name/phone via join em lote) | `roles.atendimento` (qualquer valor) |

Sem rota nova. `UpdateAgendamentoPayload` perde `Phone` também (não só `Name`) — hoje é
`json.RawMessage` porque distinguia "apagar" de "não tocar"; sem campo, a distinção deixa de
existir. Confirmar com a dona só se ela quiser preservar "apagar telefone do agendamento" como
operação diferente de "editar telefone da Pessoa" — não há indicação disso no Analyst, então o
plano assume que não.

## Data Model Changes

Sem migração de schema (Firestore é schemaless). Mudança é de **disciplina de escrita**:
`agendamentos/{id}` deixa de receber as chaves `name`/`phone` em documentos novos.
Documentos antigos que já têm essas chaves (dado pré-lançamento, ver Analyst §Excluded) não são
tocados — ficam com chaves órfãs que o código novo simplesmente não lê mais.

## Files to Create

Nenhum arquivo novo — a mordida é inteiramente modificação de módulos existentes
(`atendimento` backend, componentes/rotas de `atendimento` no frontend).

## Files to Modify

### Backend

| File | Change |
|------|--------|
| `backend/internal/atendimento/types.go` | `CreateAgendamentoPayload`: remove `Name string`, `Phone *string`; `PessoaID *string` → `PessoaID string` (obrigatório). `UpdateAgendamentoPayload`: remove `Name *string`, `Phone json.RawMessage`. `Agendamento` struct: comentário de `Name`/`Phone` atualizado — "populado por join no momento da leitura, nunca persistido" (campos continuam existindo no struct Go, só muda a fonte). |
| `backend/internal/atendimento/service.go` | `agendamentoData()`: remove as chaves `"name"`/`"phone"` do map persistido. `snapToAgendamento()`: remove a leitura de `data["name"]`/`data["phone"]`. Novo: `const orfaoPlaceholder = "(pessoa não encontrada)"` + `func pessoaIdentity(snap *firestore.DocumentSnapshot) (name, phone string)` (cópia local do padrão `membros.pessoaInfoFromSnap`, idioma idêntico: `if snap == nil \|\| !snap.Exists()`). `CreateAgendamento()`: remove a validação de `name` vazio; `PessoaID` passa a ser checado como campo obrigatório (400 pré-I/O, `strings.TrimSpace(p.PessoaID) == ""`) na mesma posição onde a checagem de nome vazio estava (logo após `requireAtendimento`, antes de `validateDateFormat`); o `tx.Get(pessoas/{pessoaId})` que já existe dentro da transação deixa de ser condicional (`if novo.PessoaID != ""`) — roda sempre; depois do check de `mergedInto`, popula `novo.Name, novo.Phone = pessoaIdentity(pessoaSnap)` (usado depois no `agendamento criado: "+novo.Name` do audit). `ListAgendamentos()`: depois de montar o slice via `snapToAgendamento`, monta `refs` só para os agendamentos com `PessoaID != ""` (guardando o índice original — `Doc("")` não é uma ref válida), faz um `s.fs.GetAll(ctx, refs)` em lote, inicializa todo mundo com o placeholder e sobrescreve pelos índices resolvidos — mesmo padrão de `ListMembros`, adaptado para o caso em que nem todo agendamento tem `pessoaId` (dado antigo). `UpdateAgendamento()`: remove a aplicação de `p.Name`/`phonePresent` no `ag` (não fazem mais parte do payload); dentro da transação, logo depois de `ag := snapToAgendamento(snap)`, lê `pessoas/{ag.PessoaID}` (`tx.Get`, tolerando `NotFound` como o padrão de `membros.GetMembro`/`RenovarMembro` — `err != nil && status.Code(err) != codes.NotFound`) e popula `ag.Name, ag.Phone = pessoaIdentity(pessoaSnap)` antes de montar a string de audit (`"agendamento editado: "+ag.Name+...`). |
| `backend/internal/atendimento/handler.go` | Sem mudança — camada fina, decodifica o que existir no payload struct. |

### Backend Tests

| File | Change |
|------|--------|
| `backend/internal/atendimento/service_test.go` | Remove `TestCreateAgendamento_EmptyName` e `TestUpdateAgendamento_EmptyName` (campo não existe mais). Adiciona `TestCreateAgendamento_MissingPessoaId_Returns400` (pré-I/O, client nil, mesmo padrão dos outros 400 puros). Todos os `CreateAgendamentoPayload{...}` restantes (`RegularNotWednesday`, `RegularMissingSlot`, `RegularInvalidSlot`, `WalkinTooFarInPast`, `WalkinFutureDate`) ganham `PessoaID: "qualquer-id"` — sem isso, cairiam no 400 de pessoaId ausente antes de exercitar a validação que o teste quer provar. `TestCreateAgendamento_WithPessoaId_GateStillFirst` e `TestCreateAgendamento_WithPessoaId_NameValidationStillFirst`: o segundo é renomeado/reaproveitado — já que "nome vazio" não existe mais, vira `TestCreateAgendamento_DateValidationStillFirst_WithPessoaId` (prova que a validação de data ainda roda antes de qualquer I/O mesmo com `pessoaId` presente) ou similar; o Coder decide o nome exato mantendo a intenção de "prova de ordem". |
| `backend/internal/atendimento/handler_test.go` | `TestHandler_CreateAgendamento_NoUID_Returns403` e `TestHandler_CreateAgendamento_WithPessoaId_DecodesAndReaches403`: os corpos JSON crus (`map[string]interface{}`) trocam `"name": "Maria"` por só `"pessoaId"`/`"date"`/`"slot"` — cosmético (Go ignora chave desconhecida no decode, então os testes passariam do mesmo jeito, mas o corpo deve refletir o contrato novo). |
| `backend/internal/atendimento/agendamento_integration_test.go` | **Maior ponto de esforço mecânico da mordida.** Adiciona helper `seedPessoa(t, client, name, phone string) string` (cria doc em `pessoas`, devolve o ID) para não repetir boilerplate em ~10 testes. Todo `CreateAgendamentoPayload{Name: "...", ...}` existente troca `Name` por `PessoaID: seedPessoa(t, client, "...", "")` (a maioria dos testes não testa identidade — só precisa de um `pessoaId` válido para não cair no 400 novo). `TestIntegration_CreateAgendamento_WithMissingPessoaId_Returns400` renomeia para `TestIntegration_CreateAgendamento_PessoaIdInexistente_Returns400` (o nome atual colide semanticamente com o novo teste puro de campo ausente, que vive em `service_test.go` por não precisar do emulador). Novos testes: `TestIntegration_ListAgendamentos_JoinsPessoaIdentity` (name/phone vêm da Pessoa, não do doc), `TestIntegration_ListAgendamentos_PessoaIdVazioOuOrfao_MostraPlaceholder` (cobre tanto `pessoaId == ""` quanto um id que não resolve — Edge Case da Analyst), `TestIntegration_UpdateAgendamento_AuditUsaNomeDaPessoaAtual` (audit da edição reflete o nome corrente da Pessoa, não um snapshot velho). |

### Frontend

| File | Change |
|------|--------|
| `frontend/src/lib/api.ts` | `CreateAgendamentoPayload`: remove `name: string`, `phone?: string`; `pessoaId?: string` → `pessoaId: string` (obrigatório). `UpdateAgendamentoPayload`: remove `name?: string`, `phone?: string \| null`. |
| `frontend/src/lib/types.ts` | Comentário de `Agendamento.pessoaId` atualizado: deixa de dizer `"" = sem vínculo` como caso normal — passa a ser só resíduo de dado pré-lançamento/legado, não um estado que a UI precisa tratar como válido para registros novos. |
| `frontend/src/lib/components/pessoas/PessoaPicker.svelte` | Nova prop `requireVinculo?: boolean` (default `false`) — **não muda a semântica de `required`** (continua só o `TextField` de nome). Quando `requireVinculo && pessoaId === "" && (name.trim() !== "" \|\| phone.trim() !== "")`, mostra um parágrafo de aviso (mesmo padrão visual de `.vinculo`, cor de erro/aviso em vez de `primary`) — feedback visual (§5 frontend-svelte.md, defesa em profundidade), não é o que bloqueia o submit (isso é responsabilidade do form pai, ver abaixo — o picker não é dono do `<form>`). |
| `frontend/src/routes/(app)/atendimento/recepcao/+page.svelte` | `PessoaPicker` do walk-in ganha `requireVinculo`. `submitWalkin`: novo guard `if (walkinPessoaId === "") { snackbar erro pt-BR; return; }` antes de montar o payload (mesmo padrão do guard existente de `walkinDate === ""`) — e o payload deixa de enviar `name`/`phone` soltos (só `pessoaId`, `date`, `walkin`, `notes`). `gotoNovoPrefill`: adiciona `pessoaId` aos `URLSearchParams` (`params.set("pessoaId", ag.pessoaId)` quando não-vazio). |
| `frontend/src/routes/(app)/atendimento/agendamentos/+page.svelte` | Mesmo tratamento de `requireVinculo` + guard de submit + payload sem `name`/`phone` nos formulários de walk-in **e** "novo agendamento". `onMount`: lê `pessoaId` do query param (`novoPessoaId = params.get("pessoaId") ?? ""`) junto de `nome`/`telefone`. `handleRemarcar`: seta `novoPessoaId = ag.pessoaId` junto de `novoName`/`novoPhone`. **Form de edição** (`submitEdit`/`handleEditar`): remove os dois `TextField` (nome, telefone) e as atribuições `editName`/`editPhone`; `UpdateAgendamentoPayload` montado no submit não inclui mais `name`/`phone`. Nome/telefone deixam de ser estado editável nesta tela — o `AgendamentoCard` já os mostra (via join) sem exigir campo espelhado no form de edição. |
| `frontend/src/lib/components/atendimento/AgendamentoCard.svelte` | Sem mudança — já consome `agendamento.name`/`.phone` como se fossem parte da resposta; a origem (join vs. snapshot) é invisível pro componente. |

### Frontend Tests

| File | Change |
|------|--------|
| `frontend/src/lib/components/pessoas/PessoaPicker.test.ts` | Novos casos: `requireVinculo=true` + pessoaId vazio + nome preenchido → mostra o aviso; `requireVinculo=true` + pessoaId resolvido → aviso some; `requireVinculo` ausente/false → comportamento idêntico ao atual (sem regressão nos outros consumidores do componente). |
| Nenhum `.test.ts` dedicado às páginas de rota hoje (`recepcao`/`agendamentos` não têm Vitest próprio) — cobertura destas fica no smoke E2E abaixo, consistente com o padrão já usado no restante do módulo Atendimento. | — |

### E2E (Playwright — AD-023)

| File | Change |
|------|--------|
| `frontend/e2e/atendimento.test.ts` (existe — **não criar arquivo novo**) | **Três testes existentes quebram sob a P7 e precisam de reescrita, não só ajuste cosmético:** `"registra encaixe, confirma chegada e abre consulta seguinte pré-preenchida"`, `"cria agendamento regular pelo date picker..."` e `"Remarcar só marca o original..."` preenchem **só o campo de nome** do `PessoaPicker` e submetem — o comentário no próprio teste (linha ~147) documenta que hoje "sem match o encaixe é criado sem vínculo (comportamento #8a preservado)". É exatamente esse caminho que a P7 fecha. Os três precisam passar a **clicar em "Criar '<nome>'"** (botão que aparece nas sugestões do picker, `allowCreate` default true) antes de submeter, para resolver um `pessoaId` de verdade — senão o guard novo bloqueia o submit e os testes falham vermelho. Adicionar também um teste novo: `"registrar encaixe sem selecionar/criar pessoa não submete"` — preenche só o nome, tenta clicar em "Registrar" sem clicar em "Criar", e asserir que o form continua aberto / o agendamento não aparece na lista (prova o guard de `requireVinculo` end-to-end, não só a unidade). |

## Dependencies Between Steps

- Backend `types.go` antes de `service.go` (assinaturas dependem dos tipos).
- Backend `service.go` antes de qualquer test (unit ou integration) — os testes exercitam o
  service.
- Backend completo (types + service + tests verdes) antes do frontend — `api.ts`/`types.ts`
  espelham o contrato que o backend passa a aceitar/devolver; codar o frontend contra o payload
  antigo quebraria assim que o backend mudasse.
- `PessoaPicker.svelte` (prop `requireVinculo`) antes dos dois arquivos de rota que a consomem
  (`recepcao/+page.svelte`, `agendamentos/+page.svelte`).
- Frontend (rotas + componente) antes do smoke E2E — o teste exercita o form real.

## Parallelisation Opportunities

- Dentro do backend: `service_test.go` (unit) e `agendamento_integration_test.go` (integration)
  podem ser reescritos em paralelo por agentes diferentes **depois** que `service.go` estabilizar
  — não tocam o mesmo arquivo um do outro, só leem o `service.go` já pronto.
- Dentro do frontend, depois que `PessoaPicker.svelte` estiver pronto: `recepcao/+page.svelte` e
  `agendamentos/+page.svelte` são arquivos distintos, sem overlap — paralelizáveis entre si.
- `PessoaPicker.test.ts` pode ser escrito em paralelo a `recepcao/+page.svelte` /
  `agendamentos/+page.svelte` (mesma dependência de `PessoaPicker.svelte` pronto, mas arquivos
  diferentes entre si).
- **Lock explícito:** ninguém mais toca `agendamentos/+page.svelte` ao mesmo tempo — o arquivo
  tem três seções (walk-in, novo, editar) todas mudando na mesma mordida; um único agente/passo
  sequencial evita conflito de merge dentro do mesmo arquivo.

## Risks & Open Questions

- **Três smokes E2E existentes (`frontend/e2e/atendimento.test.ts`) dependem explicitamente do
  comportamento que a P7 remove** — criar agendamento/encaixe preenchendo só o nome, sem vínculo.
  O comentário no teste (linha ~147) já documenta essa dependência. Não é um risco teórico: rodar
  a suíte sem atualizar esses três testes dá vermelho garantido. Tratado como task explícita, não
  nota de rodapé — ver §Files to Modify → E2E.
- **Corte de `Name`/`Phone` do `CreateAgendamentoPayload`** (não só do documento) é uma decisão
  de design minha, não uma frase literal do Analyst.md aprovado — ver justificativa em
  §Approach. Se a dona não concordar no review deste Architect.md, é um revert pequeno (só
  `types.go` + os 3 formulários voltam a enviar `name`/`phone`, ignorados pelo backend).
- **`UpdateAgendamentoPayload` perde `Phone` inteiro**, não só `Name` — o Analyst.md original
  falava só em "Name/Phone saem" sem detalhar a granularidade de `Phone` (hoje é
  `json.RawMessage`, distinguia apagar de não-tocar). Assumi que a distinção deixa de fazer
  sentido porque o campo inteiro sai. Critic deve confirmar que não há um caso de uso de "limpar
  o telefone só deste agendamento, mantendo o da Pessoa" que eu esteja atropelando — não vejo
  nenhuma menção no Analyst, mas é o tipo de coisa que se prova pela ausência, não pela presença.
- **`pessoaIdentity` duplicada localmente** (não importada de `pessoas` — `snapToPessoa` é
  não-exportado) é o mesmo precedente de duplicação aceita entre módulos já documentado em
  `membros.pessoaInfoFromSnap` e `atendimento.parseNullableField`. Não é descuido — é convenção
  estabelecida (ver `.claude/conventions/backend-go.md` §1, comentário no próprio código-fonte).
- **`ListAgendamentos` com `pessoaId` misto** (alguns "", alguns válidos, dado de desenvolvimento
  coexistindo com dado novo) é o único ponto onde o padrão diverge do `ListMembros` 1:1 — a
  divergência (filtrar refs antes do `GetAll`, remapear por índice guardado) é necessária porque
  `Membro.PessoaID` nunca é vazio e `Agendamento.PessoaID` histórico pode ser. Testar
  explicitamente (`PessoaIdVazioOuOrfao_MostraPlaceholder`) para o Critic verificar que a
  reindexação está correta e não desalinha nomes entre agendamentos.
- **Aviso visual do `PessoaPicker` (`requireVinculo`) sem bloqueio nativo HTML5**: como
  `pessoaId` não é um `<input>` visível, não há `required` nativo possível nele — o bloqueio real
  de submit é sempre o `if (xPessoaId === "")` no handler de cada form (mesmo padrão já usado
  para `walkinDate`). Se um form novo reusar o `PessoaPicker` com `requireVinculo` e esquecer o
  guard próprio, o aviso visual aparece mas o submit não é bloqueado — risco de esquecimento que
  o Critic deve mirar nos 3 pontos de uso (walk-in Recepção, walk-in Gerência, novo Gerência).
  Mitigado no tasks.md Step 14 com um comentário na declaração da prop (Round 2 do harden).
- **Rollback**: se o deploy desta mordida precisar ser revertido, qualquer `agendamentos/{id}`
  criado **depois** do deploy (via `CreateAgendamento` já sem `name`/`phone` no
  `agendamentoData()`) não tem essas chaves no documento. Código pré-P7 revertido lê
  `data["name"]`/`data["phone"]` direto do doc (sem join) — esses registros voltariam a exibir
  nome/telefone em branco até um forward-fix. Como o sistema ainda não foi ao ar (Analyst.md
  §Goal), o dado em jogo num rollback é só o que foi criado na janela entre deploy e revert —
  aceitável sem runbook formal nesta fase pré-lançamento; se a decisão mudar antes do deploy,
  revisar este parágrafo.

## Architect Checklist

- [x] Approach fits existing project patterns (join `pessoaInfoFromSnap`/`ListMembros`, PATCH
      `json.RawMessage`, camadas handler/service/types)
- [x] API contract defined before any code
- [x] Schema changes identified (or explicitly none) — nenhuma, disciplina de escrita só
- [x] Auth and ownership checks included in plan — `requireAtendimento` inalterado, roda antes
      de qualquer I/O em todos os métodos tocados
- [x] No step requires modifying multiple unrelated files — cada step de tasks.md é 1 arquivo
- [x] Parallelisation opportunities and file locks declared
- [x] Notification/event needs considered for mutations affecting live state — nenhuma
      notificação nova; audit continua no mesmo batch/transaction (AD-002)
