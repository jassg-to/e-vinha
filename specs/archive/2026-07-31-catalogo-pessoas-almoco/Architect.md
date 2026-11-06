# Architect: catalogo-pessoas-almoco (P2)

> Phase 2 — Design decisions. Approved before coding begins.
> Implementation checklist is in tasks.md.

## Approach

Fatia **estritamente aditiva** que liga o Almoço ao catálogo de Pessoas (P1), replicando o
padrão já provado no Atendimento (`CreateAgendamento` valida `pessoaId` na mesma transação —
`backend/internal/atendimento/service.go:264-275`). Nada de novo é inventado: reusa o
`PessoaPicker.svelte` no frontend e o mesmo gate `requireCatalogo` no backend.

Três eixos:

1. **Modelo** — `pessoaId string` (`""` = sem vínculo) entra em `Reserva`, `ReservaPayload` e
   `SplitSide`. Persistido como mais um campo do doc `reservas/{id}` (sem escrita separada — audit
   já vem no mesmo batch/tx, AD-002 satisfeito de graça). Retrocompat: `snapToReserva` lê campo
   ausente como `""`, sem backfill.

2. **Validação em transação** — quando `pessoaId` vem preenchido, a `Pessoa` DEVE existir antes de
   qualquer escrita. `CreateReserva` e `SplitReserva` ganham um `tx.Get(pessoas.Collection.Doc(id))`
   na seção de LEITURAS (Firestore Go exige todas as leituras antes das escritas). NotFound → 400
   "pessoa não encontrada" — idêntico ao Atendimento. `almoco` passa a importar `pessoas` (import
   uma-via, sem ciclo: `pessoas` não importa `almoco`).

3. **ACL** — `requireCatalogo` (`backend/internal/pessoas/service.go`) soma `roles.almoco` às roles
   aceitas. O comentário do gate já antecipa exatamente esta extensão ("Quando a P2 (Almoço) ligar,
   este gate amplia de novo"). Sem subdivisão de papel (BR-ACL-005).

Frontend: as superfícies de **criação** (nova reserva, walk-in do caixa) e os **dois lados** da
**divisão** trocam os `TextField` livres de nome/contato pelo `PessoaPicker`, que já embute
busca/vínculo/criação e a invariante "editar nome/telefone desvincula" (`pessoaId = ""`). O `phone`
do picker mapeia para o `contact` do payload (mesmo precedente do Atendimento: picker usa `phone`,
o wire usa `contact`).

## Decisões de design

**D1 — `pessoaId` é `string` (não `*string`) em todos os payloads.**
Diverge de `CreateAgendamentoPayload.PessoaID *string`, mas alinha com o resto de `ReservaPayload`/
`SplitSide`, que são full-array replace **sem ponteiros** (comentário em `reserva_types.go:88`).
`""` = sem vínculo; o service faz `strings.TrimSpace` e trata vazio como ausência. No wire TS o
campo é `pessoaId?: string` (opcional) para retrocompat de chamadas existentes.

**D2 — Validação da Pessoa entra na seção de LEITURAS existente, não abre transação nova.**
`CreateReserva` já roda `RunTransaction` (lê evento + reservas + produtos, decide, escreve). O
`tx.Get` da Pessoa é só mais uma leitura antes das escritas. `SplitReserva` já lê a reserva original
(`rSnap`) antes de escrever — as validações de `Left.PessoaID`/`Right.PessoaID` entram junto, antes
de qualquer `tx.Set`/`tx.Create`. Zero mudança na estrutura atômica; audit segue no mesmo tx.

**D3 — Walk-in do caixa: Nome da linha vira trigger; `PessoaPicker` é a única fonte de nome+contato
(Opção B, aprovada pela dona 2026-07-24).**
A linha permanente do walk-in tinha o `wiNome` num `<td>` compacto e o `wiContato` só na área
expandida — o `PessoaPicker` é um bloco nome+telefone+sugestões que não cabe fatiado numa célula de
tabela. Decisão: a célula de Nome da linha permanente vira um **botão/rótulo** que mostra `wiNome`
(ou o placeholder "+ Novo pedido") e **expande** o editor ao clicar (`tentarAbrir({tipo:"walkin"})`);
o `PessoaPicker` mora na **expansão** e é o **único** campo de nome+contato, fornecendo
busca/vínculo/criação. Sem campo de nome duplicado e sem lógica de reset manual — a invariante
"editar nome/telefone desvincula" já é nativa do picker. O botão "Adicionar" da linha permanece
(habilitado quando `wiNome.trim()` e há itens). Custo aceito: para digitar o nome é preciso expandir
a linha (perde o "digita direto na linha"), em troca de zero ambiguidade de estado. **R1 resolvido.**

**D6 — `pessoaId` duplicado no evento é warning overridável, não bloqueio (refino do R5, dona
2026-07-24).**
Reusa o mecanismo que `CreateReserva` já tem para nome/contato duplicado: dentro da tx, sob
`!p.Force`, se alguma reserva do evento já tem o mesmo `pessoaId` (não-vazio) → **409 "já existe uma
reserva vinculada a esta pessoa neste evento"**, dispensável com `force: true`. Objetivo: evitar
reserva duplicada / walk-in indevido, mas deixar passar quando registrar duas entradas separadas é o
certo (ex.: a pessoa já chegou). Escopo: **só `CreateReserva`** (regular e walk-in). `SplitReserva`
**não** ganha esse warning — os dois lados herdam o mesmo `pessoaId` do original por design
(BR-ALM-RSV-022), o que seria falso-positivo garantido. A validação de **existência** (400) continua
**não-dispensável** (integridade, não warning); a de duplicidade (409) é dispensável. Frontend: a
tela "nova reserva" já tem o fluxo `OverrideConfirm` (409→force), cobre de graça; o walk-in do caixa
ganha um confirm inline de override (hoje só mostra snackbar).
**Refinos do Round 2:** (a) a checagem de `pessoaId` entra **antes** das de nome/contato no loop —
o picker preenche nome/contato do snapshot da Pessoa, então reselecionar a mesma Pessoa dispararia
primeiro o 409 de nome duplicado e D6 ficaria quase-inalcançável (R2-B1); (b) o override do walk-in
é **gateado na mensagem do D6** — os demais 409 (capacidade, estoque, nome/contato) mantêm snackbar,
senão o caixa ganharia poder de overbooking não aprovado (R2-B2; relaxável em 1 linha se a dona
preferir paridade com a tela "nova").

**D4 — `phoneLabel` explícito no picker das telas de reserva.**
O default do picker é "Número de telefone ou @instagram" (herdado do Atendimento, cujo `phone` é
string livre). Reserva `contact` é E.164-hard (`normalizeContact` retorna 400 em não-canonizável).
Passar `phoneLabel="Contato (telefone)"` evita sugerir @instagram onde só telefone canoniza. Sem
regressão de comportamento: hoje o campo `contact` livre já retorna 400 em telefone não-E.164 —
o picker canoniza no blur via `guessE164` igual ao handler `onContactBlur` que ele substitui.

**D7 — PATCH preserva `PessoaID` explicitamente na montagem do `UpdateReserva` (R1-B1).**
"Imutável via PATCH" não sai de graça: `UpdateReserva` **reconstrói** a `Reserva` a partir do payload
(full-array replace) e, com `reservaData` passando a persistir `pessoaId` (Step 2), qualquer PATCH
apagaria o vínculo silenciosamente. A montagem ganha `PessoaID: old.PessoaID`, no mesmo grupo dos
campos já preservados (`Payments`/`CheckedInAt`/`CreatedAt`/`CreatedBy`). Os demais services que
regravam o doc (`RegisterPayment`/`RevokePayment`/`EditPayment`/`SetCheckin`/`UnsetCheckin`) fazem
round-trip via `snapToReserva` → preservam de graça com o Step 2; só o `UpdateReserva` reconstrói.
**Split é diferente por desenho (R2-W5):** em `SplitReserva` o payload é **autoritativo** —
`left.pessoaId`/`right.pessoaId` ausentes/`""` gravam `""` mesmo que a original tivesse vínculo.
Não é wipe acidental: é o caminho de desvínculo (o picker inicializa cada lado com
`found.pessoaId` e zera ao editar); fallback server-side para `orig.PessoaID` quebraria o
desvínculo-ao-editar. Semântica pinada por teste (Step 7e).

**D5 — `pessoaId` enviado condicionalmente (`omitido quando ""`).**
Segue o precedente do `recepcao/+page.svelte` (`if (walkinPessoaId !== "") payload.pessoaId = …`).
Mantém payloads limpos e retrocompat; o backend trata ausente e `""` de forma idêntica.

## API Contract

Nenhuma rota nova. Contrato dos endpoints existentes ganha um campo opcional:

| Method | Route | Request body (delta) | Response (delta) | Auth |
|--------|-------|----------------------|------------------|------|
| POST | `/api/v1/almoco/eventos/{id}/reservas` | `+ pessoaId?: string` | `Reserva + pessoaId` | `roles.almoco` |
| POST | `/api/v1/almoco/eventos/{id}/reservas/{reservaId}/divisao` | `left/right + pessoaId?: string` | `original/nova + pessoaId` | `roles.almoco` |
| GET | `/api/v1/pessoas?nome=` \| `?telefone=` | — | — | **+ `roles.almoco`** |
| POST | `/api/v1/pessoas` | — | — | **+ `roles.almoco`** |
| PATCH | `/api/v1/almoco/eventos/{id}/reservas/{reservaId}` | **inalterado** — `pessoaId` imutável via PATCH simples | inclui `pessoaId` persistido | `roles.almoco` |

Semântica: `pessoaId` preenchido → validado na tx (400 "pessoa não encontrada" se sumiu). Ausente/
`""` → reserva criada/dividida sem vínculo (retrocompat). Em `CreateReserva`, `pessoaId` já usado por
outra reserva do evento → **409 dispensável por `force`** (warning de duplicidade, D6) — não se
aplica à divisão.

## Data Model Changes

Sem migração e sem backfill (decisão da dona — Analyst). Campo novo, opcional, aditivo:

- `reservas/{id}.pessoaId: string` — `""` default; docs pré-feature leem `""` sem erro.

## Files to Create

Nenhum. Fatia 100% aditiva sobre arquivos existentes.

## Files to Modify

### Backend
| File | Change |
|------|--------|
| `backend/internal/almoco/reserva_types.go` | `+ PessoaID string \`json:"pessoaId"\`` em `Reserva`, `ReservaPayload`, `SplitSide` |
| `backend/internal/almoco/reserva_service.go` | `snapToReserva` lê `pessoaId`; `reservaData` persiste `pessoaId`; `CreateReserva` trima + valida existência na tx (import `pessoas`) + warning 409 de `pessoaId` duplicado sob `!force` (D6), seta `reserva.PessoaID`; **`UpdateReserva` preserva `PessoaID: old.PessoaID` na montagem (D7)** |
| `backend/internal/almoco/split_service.go` | `SplitReserva` valida `Left.PessoaID`/`Right.PessoaID` na tx (antes das escritas), propaga para `leftReserva`/`rightReserva` |
| `backend/internal/pessoas/service.go` | `requireCatalogo` aceita `roles.almoco`; comentário atualizado (P2 ligada) |

### Frontend
| File | Change |
|------|--------|
| `frontend/src/lib/types.ts` | `Reserva` ganha `pessoaId: string` |
| `frontend/src/lib/api.ts` | `ReservaPayload` ganha `pessoaId?: string`; `SplitSidePayload` ganha `pessoaId?: string` |
| `frontend/src/lib/realtime/reservas.ts` | `normalizeReserva` mapeia `pessoaId: String(data.pessoaId ?? "")` |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/novo/+page.svelte` | `TextField` Nome/Contato → `PessoaPicker`; `+ pessoaId` state; payload envia `pessoaId`; remove `onContactBlur` + import `guessE164`. `OverrideConfirm` (409→force) já existente cobre o warning D6 |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | walk-in (D3, Opção B): Nome da linha vira botão/rótulo que expande; `PessoaPicker` na expansão como única fonte de nome+contato; `+ wiPessoaId` state (zerado em `resetWalkIn`/seed); `adicionarWalkIn` envia `pessoaId`. `+` confirm inline de override no 409 → reenvia com `force` (D6) |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/dividir/+page.svelte` | dois `PessoaPicker` (esq/dir); `+ leftPessoaId`/`rightPessoaId` state init `found.pessoaId ?? ""` no `onMount`; payload envia `pessoaId` em `left`/`right`; remove os dois blur handlers + import `guessE164` |

### Tests
| File | Change |
|------|--------|
| `backend/internal/almoco/reserva_integration_test.go` | criação com `pessoaId` válido (persistido), inexistente (400, nada gravado), sem `pessoaId` (`""`), duplicado no evento (409 sem force / criado com force — D6), PATCH preserva `pessoaId` (D7) |
| `backend/internal/almoco/split_integration_test.go` | divisão com `pessoaId` válido nos dois lados (persistido em ambos os docs), inexistente num lado (400, nenhum lado escrito), sem `pessoaId` (default `""`) |
| `backend/internal/pessoas/service_test.go` | `requireCatalogo` autoriza `roles.almoco` sozinho (unit, sem emulator) |
| `frontend/src/lib/api.test.ts` (+ realtime) | `pessoaId` flui no payload de criação/divisão; `normalizeReserva` mapeia `pessoaId` |
| `frontend/src/lib/split.test.ts` | `makeReserva` (fixture literal de `Reserva`) ganha `pessoaId: ""` — sem isso `npm run check` quebra no Step 9 (R1-W1) |
| `frontend/src/lib/components/reservaCard.test.ts` | `makeReserva` (segundo literal completo de `Reserva`, linha ~5-24) ganha `pessoaId: ""` (R2-B4) |
| `frontend/e2e/caixa-tabela.test.ts` | fluxo walk-in reescrito — o input `+ Novo pedido (nome)` inline sai (D3); nome passa a ser preenchido no picker da expansão (R1-B2) |
| `frontend/e2e/{caixa,reservas,divisao,caixa-split}.test.ts` | reconciliação de seletores com o picker + smoke novo de criação com vínculo (Step 16) |

### Docs
| File | Change |
|------|--------|
| `docs/business-rules/almoco-fraterno/reservas.md` | regra nova de `pessoaId` (numeração: atenção à BR-ALM-RSV-026 duplicada — R2-W8) + `pessoaId` na composição em BR-ALM-RSV-001 (R2-W7a) + anotação em BR-ALM-RSV-022 |
| `docs/business-rules/controle-de-acesso.md` | subseção **nova** documentando o gate do catálogo (hoje não documentado nesse arquivo — R2-W6), agora com `roles.almoco` |
| `docs/journeys-reservador-feijoada.yaml` + `docs/journeys-caixa-feijoada.yaml` | retargetar passos que descrevem os forms de nome/contato e o walk-in do caixa (precedente AD-039 — R2-W7b) |

## Dependencies Between Steps

- Step 3 (CreateReserva: existência + warning D6) depende de Step 1 (campo `PessoaID`) e Step 2
  (round-trip persiste/lê).
- Step 4 (SplitReserva) depende de Step 1 (`SplitSide.PessoaID`) e Step 2 (reservaData persiste).
- Steps 6/7 (integração backend) dependem de 1-4; Step 8 (unit ACL) depende só de 5.
- Steps 10-14 (frontend pages + realtime) dependem de Step 9 (tipos TS).
- Step 13 (override do walk-in no 409) depende de Step 12 (mesmo arquivo `caixa/+page.svelte`).
- Step 14b (docs) é independente de código — paralelizável com qualquer passo após decisões fixadas.
- Step 15 (testes frontend) depende de 9, 10 e 13.
- Step 16 (e2e) depende de 11-14 (as superfícies precisam estar migradas antes de reconciliar seletores).

## Parallelisation Opportunities

- **Step 5** (`pessoas/service.go`) é independente de tudo no backend — pode rodar em paralelo com
  1-4.
- **Steps 11 e 14** (`novo` e `dividir`) tocam arquivos `+page.svelte` distintos — paralelizáveis
  entre si e com 12/13 **após** Step 9.
- **File lock (backend):** Steps 2 e 3 tocam ambos `reserva_service.go` — **NÃO paralelizar**;
  Step 3 depende de Step 2, sequencial no mesmo arquivo.
- **File lock (frontend):** Steps 12 e 13 tocam ambos `caixa/+page.svelte` — **NÃO paralelizar**;
  Step 13 depende de Step 12.
- Steps 1, 2, 3, 4 tocam o pacote `almoco`; rodar 1 primeiro, depois 2→3 (mesmo arquivo, sequencial)
  e 4 em paralelo a 2/3 (arquivo distinto).

## Risks & Open Questions

**R1 — RESOLVIDO (dona 2026-07-24, Opção B).** Walk-in do caixa: Nome da linha vira trigger que
expande; `PessoaPicker` na expansão é o único campo de nome+contato (D3). Sem campo duplicado, sem
reset manual — o picker já desvincula ao editar. Custo aceito: digitar nome exige expandir a linha.
Critic: garantir que o botão "Adicionar" da linha continua habilitado por `wiNome.trim() && itens`
mesmo com o nome vindo do picker na expansão (o estado `wiNome` é compartilhado).

**R2 — `phone` do picker (soft) vs `contact` da reserva (E.164-hard).**
O picker aceita telefone não-canonizável (não bloqueia); o backend `normalizeContact` retorna 400.
Comportamento idêntico ao campo `contact` livre de hoje — sem regressão, mas o operador vê 400 se
digitar algo não-E.164 e não corrigir no blur. D4 (label explícito) mitiga a expectativa. Confirmar
que não queremos afrouxar `normalizeContact` nesta fatia (Analyst diz que não — `contact` intacto).

**R3 — Ordem leitura-antes-de-escrita na tx.**
Firestore Go aborta se um `tx.Get` vier depois de um `tx.Set`. Garantir que o `tx.Get` da Pessoa em
`CreateReserva`/`SplitReserva` fique na seção LEITURAS, antes de qualquer `tx.Update`/`tx.Set`/
`tx.Create`. Critic: verificar posicionamento em ambos os services.

**R4 — Import cycle.**
`almoco` passa a importar `pessoas`. Confirmado que `pessoas` não importa `almoco` (só duplica
`e164Re` por decisão AD-017). Sem ciclo — mas o Coder deve rodar `go vet ./...` para garantir.

**R5 — RESOLVIDO (dona 2026-07-24) — `pessoaId` duplicado é warning overridável (D6).**
Refino da resposta do Analyst ("sem checagem de unicidade"): `CreateReserva` passa a avisar (409
dispensável por `force`) quando o `pessoaId` já está vinculado a outra reserva do evento — evita
duplicata/walk-in indevido sem bloquear registros legítimos separados. **Não** se aplica à divisão
(os dois lados herdam o mesmo `pessoaId` do original — falso-positivo). Critic: confirmar que o
warning só dispara com `pessoaId != ""` (walk-ins sem vínculo nunca conflitam entre si) e que o
walk-in do caixa tem caminho de override (Step 13), senão o warning vira beco sem saída.

## Architect Checklist

- [x] Approach fits existing project patterns (espelha `CreateAgendamento` + `PessoaPicker`)
- [x] API contract defined before any code (campo opcional aditivo, sem rota nova)
- [x] Schema changes identified (campo aditivo, sem migração, sem backfill)
- [x] Auth and ownership checks included in plan (`requireCatalogo + roles.almoco`)
- [x] No step requires modifying multiple unrelated files (steps 2/3 no mesmo arquivo, sequenciais)
- [x] Parallelisation opportunities and file locks declared (R: reserva_service.go lock)
- [x] Notification/event needs considered (audit já no mesmo tx — AD-002, sem escrita nova)
