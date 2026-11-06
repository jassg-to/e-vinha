# Architect: Limite de 2 por slot do AF vira aviso

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

A mudança é quase toda **remoção**. A regra BR-AF-AGD-003 deixa de existir no backend e passa a viver só como aviso de UI. Não aparece padrão novo. O aviso reaproveita o idioma de confirmação inline em dois passos que a mesma tela já usa para a trava do emergencial (`confirmandoNovoTrava` / `confirmandoEditTrava`, classe `.aviso-trava`).

### D1 — Backend: sai o gate de capacidade, e todo o maquinário dele junto

- `CreateAgendamento`: o bloco `if !p.Walkin && !p.Emergency && !p.Force { ... countActiveInSlot ... 409 }` sai inteiro, junto com a leitura `tx.Documents(Where("date","==",...))` que só existia para essa contagem. O audit continua no mesmo `RunTransaction`, intocado. Nenhum caminho de escrita novo aparece.
- `UpdateAgendamento`: o bloco `if !p.Force { ... countActiveInSlot ... 409 }` sai inteiro. **Ficam** as validações de quarta-feira (BR-AF-AGD-001) e de slot válido (BR-AF-AGD-002) dentro do mesmo `if ag.Slot != "" && ag.Status != StatusCancelado`. O critério "estado resultante" continua valendo para elas.
- `countActiveInSlot` (service.go ~L329) sai: fica sem chamador. Ele não tem teste unitário próprio (conferido por grep).
- `MsgSlotLotado` (types.go L23–29) sai: fica sem gerador e sem consumidor depois de D3.
- **Ponto aberto (2), decisão: `Force` sai dos dois payloads.** `CreateAgendamentoPayload.Force` e `UpdateAgendamentoPayload.Force` (`json:"-"`) existiam só para pular o gate. Sem gate, o campo vira no-op e funciona como armadilha: um leitor futuro acharia que ele "força" alguma coisa. Remover é seguro porque o único setter é `executor_atendimento.go`, que também muda (D3). Isso não afeta o `Force` do Almoço (`almoco.ReservaPayload.Force`, `json:"force"`), que é outro campo, em outro pacote, e continua.
- Os comentários que descrevem o limite são reescritos: o doc-comment de `UpdateAgendamento` (~L763–767) e o comentário "Emergencial não participa da capacidade..." (~L586–591), que sai junto com o bloco.

### D2 — Concorrência

Sem teto, não existe invariante para a transação proteger contra a corrida "3º e 4º ao mesmo tempo". Os dois gravam, e o Analyst já aceitou isso. A transação continua existindo pelos outros motivos (resolução de Pessoa, audit atômico, gancho AGD-009, trava). Nada muda nela além da remoção da leitura de contagem.

### D3 — Importador: aceita em silêncio

- `executor_atendimento.go`: o ramo `errors.As(err, &httpErr) && httpErr.Message == atendimento.MsgSlotLotado` → Recusa sai. Qualquer erro de `CreateAgendamento` volta a ser fatal, como os outros. Como não existe mais 409 de capacidade, um 3º agendamento real é gravado e conta em `rel.Contagens["agendamentos"]`, sem Recusa e sem Aviso.
- `Force: a.HorarioForcado` sai das duas chamadas (`CreateAgendamentoPayload` e `UpdateAgendamentoPayload`).
- **`HorarioForcado` fica.** Ele continua necessário para gerar o Aviso AD-055 de horário ausente (Q5a). Só o comentário do campo muda (atendimento.go ~L79–84): deixa de dizer que ele serve para pedir `Force:true`.
- Texto do Aviso AD-055 (Q5a), novo literal exato:
  `"%s/%q linha %d: sem horário reconhecível — slot %s atribuído (AD-055)"`.
  Sai só o fragmento `, ignorando o limite de 2 por slot`. Os argumentos de formatação são os mesmos e continuam só coordenada, nunca conteúdo de célula (disciplina R14).
- `MotivoSlotLotado` sai de `coordenada.go` (conjunto fechado, §D8 de `importacao-dados-reais-2026`, precedente AD-053/055: motivo sem gerador é removido). Os dois comentários que citam esse padrão passam a citar só o que sobra:
  - `coordenada.go` L42: "Mesmo padrão de MotivoReservaSemItem/MotivoSlotLotado" vira "Mesmo padrão de MotivoReservaSemItem".
  - `executor_membros.go` L70–71: "mesmo padrão de MsgReservaSemItem/MsgSlotLotado." vira "mesmo padrão de MsgReservaSemItem."
- Se `errors` ficar sem uso em `executor_atendimento.go` depois da remoção, o import sai (`go vet` / compilador acusam).

### D4 — Frontend: de onde vem a contagem (ponto aberto 1)

**Decisão: o frontend consulta `GET /atendimento/agendamentos?date=<data escolhida>` (endpoint e helper `api.listAgendamentos(date)` que já existem) no primeiro "Salvar", e conta no cliente com uma função pura em `$lib`.**

Alternativas descartadas:

| Opção | Por que não |
|---|---|
| (a) Contar na lista já carregada (`agendamentos`) | A tela carrega só `fromOnward` (hoje em diante). Uma data passada no Novo (o backend aceita data passada em regular) ou no Editar ficaria sem aviso. A lista também fica velha enquanto o form está aberto, porque outro dispositivo pode ter agendado nesse meio-tempo |
| (b) Sinal na resposta do POST/PATCH (ex.: `slotAcimaDoRecomendado: true`) | Chega **depois** de gravar. Q2a exige avisar **antes** de gravar (o primeiro Salvar não grava), então não atende |
| (c) Endpoint novo de ocupação/dry-run (`GET .../ocupacao?date&slot`) | Rota, handler, service e testes novos para algo que o `GET ?date=` já devolve. O conjunto de um dia é pequeno (no máximo dezenas de documentos) |

Por que (D4) não fere a convenção "derivados vêm do backend" (`lotado`/`excedido` dos Serviços Mensais): lá o derivado é **autoridade** de uma regra que o backend impõe (teto rígido do AED). Aqui não existe regra imposta pelo backend. O aviso é só UX, sem consequência de negócio, e a autoridade é "a API aceita". Os **dados** vêm do backend, frescos, na hora do salvar, e a única derivação local é uma contagem trivial. Essa contagem fica em `$lib` para ter cobertura no Vitest (`vitest.config.ts` cobre `src/lib/**` e exclui componentes).

Semântica da contagem (idêntica à regra antiga, Analyst §Regras): mesmo `date` (a query já garante, mas a função filtra `date` também, para não depender de quem a chama), mesmo `slot` (slot `""` nunca conta, devolve 0), `status !== "cancelado"`, excluindo `excludeId` (o próprio registro na edição; `null` na criação). O aviso dispara quando a contagem é **≥ 2**. O número 2 fica fixo em constante nomeada (`LIMITE_RECOMENDADO_POR_SLOT = 2`), não configurável (Q3a).

Falha da consulta: o aviso é consultivo e a API aceita de qualquer forma. Se `listAgendamentos(date)` lançar erro, o form **segue e grava sem aviso**, sem snackbar extra. Bloquear o agendamento por causa de uma falha num aviso inverteria a prioridade do pedido ("permitir"). Se a falha for de rede, o POST/PATCH seguinte provavelmente falha também e mostra o erro normal.

### D5 — Frontend: quando o aviso dispara (ponto aberto 3)

**Novo agendamento:** dispara quando não é emergencial, tem slot e `contarOcupacaoSlot(lista, novoSlot, null) >= 2`.

**Editar:** dispara só quando a edição **coloca** o registro no `(date, slot)`. Ou seja, o estado resultante conta (`editSlot !== "" && editStatus !== "cancelado"`) **e** pelo menos um destes vale:
- `editDate !== original.date`,
- `editSlot !== original.slot`,
- `original.status === "cancelado"` (reativação).

**Editar só notas, voluntário, pessoa ou status entre estados ativos num slot já com 3: sem aviso.** Isso confirma a recomendação do Analyst. Nessa edição a ocupação do slot não muda (o registro já estava contado), então avisar seria ruído toda vez que alguém corrige uma observação. Essa lógica vira função pura `edicaoEntraNoSlot(original, resultante)` em `$lib`, testável. A consulta ao backend só acontece quando ela devolve `true`, então editar notas não custa GET nenhum.

Para isso o form de edição passa a guardar `editDateOriginal`, `editSlotOriginal` e `editStatusOriginal`, preenchidos em `handleEditar`, no mesmo idioma dos `*Original` dos voluntários que já existem.

### D6 — Frontend: estado da confirmação em dois passos

Não é um booleano solto. É uma **chave** da situação confirmada, e a confirmação fica derivada dela:

- Novo: `novoSlotAvisoChave: string | null` e `confirmandoNovoSlot = $derived(novoSlotAvisoChave !== null && novoSlotAvisoChave === \`${novoDate}|${novoSlot}\`)`.
- Editar: `editSlotAvisoChave: string | null` e `confirmandoEditSlot = $derived(editSlotAvisoChave !== null && editSlotAvisoChave === \`${editDate}|${editSlot}|${editStatus}\`)`.

Isso cumpre "mudar data/horário descarta a confirmação pendente" (Analyst §Comportamento) **sem `$effect`**. Quando a data ou o slot muda, a chave deixa de casar e a confirmação some sozinha. O Salvar seguinte recalcula e, se ainda for preciso, avisa de novo com o número novo. Também guardamos `novoSlotAvisoQtd` / `editSlotAvisoQtd` (number) para o texto.

A chave é zerada (`= null`) em todo lugar onde as flags de trava já são zeradas: `openNovoForm`, `closeNovoForm`, sucesso de `submitNovo`, `handleRemarcar`, `handleEditar`, `fecharEdicao` e sucesso de `submitEdit`. Também nos outros abridores de form que já zeram `confirmandoNovoTrava` (o coder confere com grep `confirmandoNovoTrava = false` e `confirmandoEditTrava = false` e põe a linha nova ao lado de cada uma).

Ordem dentro de `submitNovo` / `submitEdit`: validações existentes → aviso de trava existente → **aviso de slot (novo)** → gravação. Trava e slot nunca coincidem, porque trava exige emergencial e emergencial não tem slot. Mesmo assim a ordem fica fixa para ser determinística.

Durante a consulta do aviso, `novoSubmitting` / `editSubmitting` = `true` (botão desabilitado contra duplo clique). O valor volta a `false` antes de retornar para mostrar o aviso.

Texto do aviso (pt-BR), no mesmo `<div class="aviso-trava"><p class="aviso-texto">`:

> O horário {slot} de {dd/MM/yyyy} já tem {n} agendamentos — o recomendado é no máximo 2. Você pode salvar mesmo assim.

A data usa `formatDateBR` (`$lib/format.ts`). O botão de submit mostra "Confirmar e salvar" quando `confirmandoNovoTrava || confirmandoNovoSlot` (Novo) ou `confirmandoEditTrava || confirmandoEditSlot` (Editar). Os rótulos padrão ("Criar agendamento" / "Salvar") não mudam. A lista e o `AgendamentoCard` também não mudam (Q1a).

### D7 — AD-072 e docs (ponto aberto 4)

Novo **AD-072** em `specs/STATE.md`, logo depois do AD-071. Ele reverte a premissa do AD-055 ("não existe caso de uso de produção para estourar a capacidade") e a linha "Terceiro agendamento → Recusa" do Analyst de `importacao-dados-reais-2026`. Também registra D1, D3, D4 e D5 em uma linha cada. O AD-055 **não é reescrito**: ganha só uma linha final `**Superada em parte por AD-072 (2026-10-06).**` como última linha do bloco do AD-055, logo antes do `### AD-056`. É o mesmo idioma que o AD-064 usa para "Superada em parte por AD-071". O `archive/2026-09-05-importacao-dados-reais-2026/Analyst.md` L384 recebe uma anotação na própria célula, sem apagar o texto original (o Analyst pede para anotar, não reescrever retroativamente).

Docs que o Analyst não listou e que esta fase achou (grep `2 por slot|máx. 2|AGD-003`):
- `docs/business-rules/atendimento-fraterno/agendamentos.md` **BR-AF-AGD-019** (L73): também afirma a revalidação de capacidade. Reescrever no mesmo espírito do BR-AF-AGD-003.
- `docs/design.md` L244 (parênteses "máx. 2 por slot") e **D16** (L523–527). D16 é decisão de design histórica: recebe um parágrafo `**Revisado (2026-10-06, AD-072):** ...` e o título continua o mesmo.
- `docs/journeys-reservador-af.yaml` L282 e L521, além das linhas que o Analyst já listou.
- `.claude/procedures/IMPORTACAO_DADOS_REAIS.md` L627–630: o resumo do AD-055 cita "ignorando o limite de 2 por slot".

Arquivos em `specs/archive/` **não** são tocados (histórico congelado).

## Contrato de API

Nenhuma rota nova e nenhum campo novo no wire. Só muda o comportamento de duas rotas que já existem:

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| POST | `/api/v1/atendimento/agendamentos` | inalterado | **201** também quando o `(date, slot)` já tem ≥2 não-cancelados (antes: 409 `MsgSlotLotado`) | Bearer (authMW) | `roles.atendimento` ∈ {voluntario, atendente} |
| PATCH | `/api/v1/atendimento/agendamentos/{id}` | inalterado | **200** também ao mover data/slot ou reativar cancelado num slot com ≥2 (antes: 409) | Bearer (authMW) | idem (+ regras de trava inalteradas) |
| GET | `/api/v1/atendimento/agendamentos?date=YYYY-MM-DD` | — | inalterado. O SPA passa a chamá-la no primeiro Salvar (D4) | Bearer (authMW) | idem |

Os 409 que **continuam** nessas rotas (gancho AGD-009 `MsgInscricaoVinculada` etc.) não mudam. Os 400 de BR-AF-AGD-001/002 também não. `Force` nunca esteve no wire (`json:"-"`), então removê-lo não muda o contrato.

## Modelo de dados Firestore

Sem mudança no schema. Sem index novo: a consulta `Where("date","==",d)` do GET já é de campo único. Sem mudança em `firestore.rules`: o SPA continua sem ler `agendamentos` direto, tudo passa por `apiFetch`.

## Smoke end-to-end (Playwright)

**Aplica?** Sim. A feature muda um fluxo de interação de vários passos no browser (confirmação em dois passos no form Novo).

- **Matriz de acesso por role:** inalterada, porque nenhuma rota ou guard muda. A matriz de `frontend/e2e/atendimento.test.ts` (`describe("matriz de acesso — rotas do módulo AF")`) já cobre `/atendimento/agendamentos` e não ganha caso novo.
- **Happy-path crítico** (novo `test.describe("gerência — aviso de slot acima de 2")` em `frontend/e2e/atendimento.test.ts`, role `atendimento`):
  1. `beforeAll`/`afterAll`: `clearAgendamentos`.
  2. Semear via REST do emulador (`Bearer owner`, mesmo idioma de `seedAgendamentoRealizado` em `servicos-mensais.test.ts`) **2** agendamentos com `date` = próxima quarta (mesmo cálculo `wedISO` dos testes vizinhos), `slot` = `"19:30"`, `status` = `"agendado"`, `isEmergency` = false, `walkin` = false, `pessoaId` = `""` e strings vazias nos demais campos. O GET aceita isso: `pessoaId` vazio cai no placeholder. Ids fixos (`e2e-slot-aviso-1`, `e2e-slot-aviso-2`) via `PATCH .../agendamentos/{id}`.
  3. Abrir Novo agendamento, criar a pessoa "Slot Aviso Teste AF" pelo PessoaPicker, escolher a quarta e o horário `19:30`, clicar "Criar agendamento".
  4. Esperar o texto `/já tem 2 agendamentos — o recomendado é no máximo 2/` visível e o botão "Confirmar e salvar" visível. Esperar `.agendamento-card` com "Slot Aviso Teste AF" com contagem **0** (ainda não gravou).
  5. Clicar "Confirmar e salvar". Esperar `.agendamento-card` com "Slot Aviso Teste AF" visível.
- **Endurecimento de teste existente:** o `describe("gerência — agendamento regular")` (atendimento.test.ts ~L224) cria em `18:10` da próxima quarta sem limpar. Numa segunda execução com dado residual ele bateria no aviso novo e não acharia o card. Ganha `test.beforeAll(clearAgendamentos)` + `test.afterAll(clearAgendamentos)`, igual ao describe da remarcação.
- **Seed novo?** Só os 2 docs de `agendamentos` semeados por REST dentro do próprio teste. `global-setup.ts` e `users.ts` reusam o seed existente.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/src/lib/ocupacaoSlot.ts` | Funções puras: `LIMITE_RECOMENDADO_POR_SLOT`, `contarOcupacaoSlot`, `edicaoEntraNoSlot` (D4/D5) |
| `frontend/src/lib/ocupacaoSlot.test.ts` | Vitest das três exportações |
O teste de integração novo do importador (3 linhas no mesmo `(date, slot)` + 1 linha sem horário → 4 agendamentos, 0 Recusa BR-AF-AGD-003, 1 Aviso com o texto novo exato) **não** ganha arquivo próprio. Ele entra em `backend/internal/importacao/importacao_integration_test.go`, que já tem os helpers (`newImportacaoTestClient`, `limparTudoParaIntegracao`, `snapshotDeCelulas`, `executarSimples`, `celulasAFMinimas`, `celulasPasseMinimas`, `mesclarCelulas`).

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/atendimento/types.go` | Remove `MsgSlotLotado` e os dois `Force` (com comentários) |
| `backend/internal/atendimento/service.go` | Remove `countActiveInSlot`, o gate de `CreateAgendamento`, o gate de `UpdateAgendamento`; reescreve o doc-comment de `UpdateAgendamento` |
| `backend/internal/atendimento/agendamento_integration_test.go` | Inverte 3 testes de 409 → sucesso; ajusta comentários de 2 |
| `backend/internal/importacao/executor_atendimento.go` | Remove ramo de Recusa e `Force`; texto novo do Aviso AD-055 |
| `backend/internal/importacao/coordenada.go` | Remove `MotivoSlotLotado`; ajusta comentário L42 |
| `backend/internal/importacao/executor_membros.go` | Ajusta comentário L70–71 |
| `backend/internal/importacao/atendimento.go` | Ajusta comentário de `HorarioForcado` |
| `backend/internal/importacao/atendimento_test.go` | Ajusta comentário L50–55 (deixa de citar Force) |
| `backend/internal/importacao/importacao_integration_test.go` | Novo teste de integração: slot com 3+ e linha sem horário |
| `frontend/src/routes/(app)/atendimento/agendamentos/+page.svelte` | Aviso de slot em dois passos nos forms Novo e Editar |
| `frontend/e2e/atendimento.test.ts` | Clear no describe regular + describe novo do aviso |
| `docs/business-rules/atendimento-fraterno/agendamentos.md` | Abertura, BR-AF-AGD-003, BR-AF-AGD-019 |
| `docs/journeys-reservador-af.yaml` | L20, 47, 120, J10 (277–295), 372, 427, P03 (521) |
| `docs/design.md` | L244 + parágrafo de revisão em D16 |
| `.claude/procedures/IMPORTACAO_DADOS_REAIS.md` | Resumo do AD-055 (L627–630) |
| `specs/STATE.md` | AD-072 novo; anotação no AD-055; linha em Quick Tasks |
| `specs/archive/2026-09-05-importacao-dados-reais-2026/Analyst.md` | Anotação na L384 |

## Dependências entre passos

- Os passos de backend `atendimento` (types/service) vêm antes do importador: `executor_atendimento.go` referencia `atendimento.MsgSlotLotado` e `Force`, e o pacote só compila de novo quando os dois lados mudam. **Atenção:** remover `MsgSlotLotado`/`Force` de `types.go` quebra a compilação de `importacao` até o passo do executor terminar. O coder roda `go vet ./...` só depois dos dois.
- A inversão dos testes de integração do `atendimento` depende do service sem gate.
- O teste de integração do importador depende do executor e do service.
- O frontend `+page.svelte` depende de `ocupacaoSlot.ts`. Não depende do backend para compilar, mas o e2e depende do backend sem 409 (sem isso o "Confirmar e salvar" bateria no 409).
- Docs e STATE não têm dependência de código e podem ir por último.

## Paralelização

- Trilha backend (Passos 1–9) e trilha frontend (Passos 10–13) são independentes em arquivos e podem rodar em paralelo. O e2e (Passo 14) espera as duas.
- Dentro do backend: `types.go` e `service.go` são do mesmo pacote e ficam em sequência. `coordenada.go`, `executor_membros.go`, `atendimento.go` e `executor_atendimento.go` são arquivos distintos, mas compilam juntos e convém fazer em sequência.
- Docs (Passos 15–20) e o gate final (Passo 21): cada passo de doc é um arquivo distinto e todos podem rodar em paralelo, exceto `STATE.md`, que recebe três edições no mesmo arquivo e fica num único passo.
- Lock: `+page.svelte` é um arquivo só e grande. Os passos de Novo e Editar ficam **sequenciais** (12 → 13).

## Riscos e questões em aberto

- **R1 — Aviso consultivo com dado velho.** Entre o GET do primeiro Salvar e o "Confirmar e salvar", outra pessoa pode agendar no mesmo slot. O aviso mostraria um número 1 abaixo do real. Aceito (Analyst §Edge cases, concorrência). Também por isso o aviso **não** reconsulta no segundo clique: a confirmação vale para a chave `(date|slot)`, não para o número.
- **R2 — Falha do GET grava sem aviso (D4).** É uma escolha deliberada a favor de "permitir". Se a dona preferir "na dúvida, avise", basta trocar por um aviso genérico. Fica registrado aqui para o Critic, mas não bloqueia.
- **R3 — Edição de agendamento de data passada.** A lista da tela não mostra passado, mas o form de edição pode **mudar** a data para o passado. O GET `?date=` cobre esse caso, e foi por isso que D4 descartou a lista em memória.
- **R4 — Remarcação.** Quando o Novo é aberto via "Remarcar", o original ainda está ativo no slot dele, e depois vira `remarcado`, que também conta (só `cancelado` sai da contagem, igual ao backend antigo). Se a remarcação for para o mesmo `(date, slot)` do original, o original entra na contagem. É a semântica literal da regra antiga, e o caso é raro. Fica como está.
- **R5 — Seed e2e com `pessoaId` vazio.** Cai no placeholder de nome no join. Se o card exigir pessoa resolvida para renderizar, o coder pode semear a pessoa também (`pessoas/{id}` via REST). Isso não muda o escopo do teste.
- **R6 — Re-rodar a importação real** fica fora do escopo (Analyst). O relatório antigo continua com as recusas `MotivoSlotLotado` até a dona recarregar.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente (só remoção no service; handler intocado)
- [x] Contrato de API definido antes de qualquer código (sem campo novo; 409 → 201/200)
- [x] Mudança de Firestore identificada (nenhuma: schema, rules e indexes iguais)
- [x] Auth + checagem de role antes de I/O incluídas no plano (`requireAtendimento` intocado)
- [x] Mutação com audit usa batch/transaction (transações existentes intocadas, só perdem uma leitura)
- [x] CORS considerado (sem mudança de origin)
- [x] Plano de teste cobre service (integração invertida), importador (integração nova) e frontend (Vitest de `$lib` + e2e)
- [x] Smoke e2e decidido explicitamente (aplica: happy-path do aviso em dois passos)
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Oportunidades de paralelização e file locks declarados
- [x] Frontend: sem guard reativo novo nem `goto` novo; store subscribe-only intocada; nenhum `$effect` (D6)
- [x] pt-BR no texto do aviso; nenhuma mensagem de erro de API nova
