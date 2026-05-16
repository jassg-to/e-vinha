# Architect: Lista de pagamentos com revogação e edição

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Estender o módulo `almoco` existente — sem novo pacote. Os pagamentos já vivem em `payments[]` no doc
`eventos/{id}/reservas/{reservaId}`, manipulados por `RegisterPayment` (append-only, `RunTransaction` +
`reservaData` full-doc set + audit atômico). As duas novas operações — **revogar** e **editar** — seguem
exatamente o mesmo molde de `RegisterPayment`: `requireAlmoco` antes de I/O, `RunTransaction` que lê
evento + reserva, aplica a mutação no array, reescreve via `tx.Set(reservaData(r))` e grava audit na mesma
transação (AD-002), recomputando `aPagar` na resposta.

**Identidade posicional + concorrência otimista (decisão central).** Como `Payment = {method, amount}` não
tem ID nem timestamp (decisão do Analyst — quem/quando vive no audit), o pagamento alvo é identificado pela
**posição** no array (`{index}` na URL). Para detectar a race de "dois pontos editando os pagamentos da
mesma reserva" (requisito explícito do usuário), cada operação carrega no corpo **dois tokens** de
concorrência: o **valor esperado** naquela posição (`expected: {method, amount}`) e a **contagem esperada**
do array (`expectedCount`). Dentro da transação, o backend relê a reserva e verifica três coisas:
`len(payments) == expectedCount`, `index` em range, **e** `payments[index] == expected`. Se qualquer uma
divergir → **409 conflito**, sem mutar nada. A `RunTransaction` do Firestore já reexecuta a função em
contenção (re-leitura fresca a cada retry), então os guards rodam sempre contra o estado atual — o 409 é a
recusa semântica quando o array ou o alvo mudou.

Por que os dois tokens são necessários e complementares:
- **`expectedCount`** pega qualquer add/remove concorrente — inclusive o caso que o match-por-entrada
  sozinho deixa passar: dois pagamentos value-idênticos (`[dinheiro $10, dinheiro $10]`) em que uma remoção
  concorrente compõe com a do operador e zera o que ele esperava manter. Contagem encolhida → 409.
- **`payments[index] == expected`** pega edição in-place ou deslocamento posicional que **preserva** a
  contagem (ex.: remover índice 0 + append → mesmo tamanho, mas o alvo do operador mudou de posição).

Por que isso e não `updatedAt` da reserva: os dois tokens falham **só** quando os pagamentos mudaram, não
em qualquer edição concorrente de nome/itens — expressão mais precisa do requisito ("editando pagamentos").

**Onde `PaymentList` monta em cada tela (R2-W1).** Na tela de **reservas**, a área `.item-pagamento` só
renderiza quando `pagandoReservaId === r.id` (atrás do toggle "Registrar pagamento"). `PaymentList` monta
**dentro dessa área expandível, acima do `PaymentForm`** — alinhado ao Analyst ("lista... junto ao
formulário de pagamento") e simétrico ao caixa (área expandida de pagamento). Consequência aceita: para
ver/corrigir pagamentos numa reserva é preciso abrir a área de pagamento. Para a reserva **com pagamentos**,
relabelar o toggle de "Registrar pagamento" → "Pagamentos" quando `r.payments.length > 0` é melhoria
opcional de affordance (não bloqueia escopo). No **caixa** (desktop, superfície operacional primária) a linha
compacta já mostra chips por método; `PaymentList` na área expandida dá valor + ações sem alterar a linha
compacta.

**Frontend:** um componente novo `PaymentList.svelte` espelha a lista de pratos — uma linha por pagamento
(método em pt-BR + valor), com botão de editar (revela campos inline) e de revogar (confirmação inline,
BR-ALM-RSV-018-like). O componente é "burro": emite `onrevoke(index, expected)` e
`onedit(index, expected, novo)`; as páginas (`caixa` e lista de `reservas`) fazem a chamada de API +
snackbar + atualização de estado, exatamente como já fazem com `onRegisterPayment`. No caixa (realtime), o
`onSnapshot` reflete a mudança; na lista de reservas (não-realtime), a resposta substitui a reserva via
`replaceReserva`, e um 409 dispara `listReservas` para ressincronizar.

## Contrato de API

Duas rotas novas sob a reserva, ambas com `{index}` (posição no array `payments[]`) como path param.
`{index}` é parseado no handler via `strconv.Atoi` → 400 `"índice de pagamento inválido"` se não-numérico.
Ambas retornam a `Reserva` atualizada (com `aPagar` derivado), igual ao `RegisterPayment`.

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| DELETE | `/api/v1/almoco/eventos/{id}/reservas/{reservaId}/pagamentos/{index}` | `{ "expected": { "method", "amount" }, "expectedCount" }` | `200` `Reserva` | Bearer | `roles.almoco` (membro) |
| PATCH | `/api/v1/almoco/eventos/{id}/reservas/{reservaId}/pagamentos/{index}` | `{ "expected": { "method", "amount" }, "expectedCount", "method", "amount" }` | `200` `Reserva` | Bearer | `roles.almoco` (membro) |

**Códigos de status:**

| Código | Quando |
|--------|--------|
| `200` | Revogação/edição aplicada; retorna `Reserva` com `aPagar` recomputado |
| `400` | `{index}` não-numérico; corpo inválido; (edição) método ∉ {dinheiro,square,etransfer} ou `amount ≤ 0` |
| `403` | Sem `roles.almoco` (`requireAlmoco`) |
| `404` | Evento ou reserva não encontrados |
| `409` | **Conflito de concorrência** — `len(payments) != expectedCount` OU `index` fora de range (`index < 0 \|\| index >= len(payments)`) OU `payments[index] != expected` (mensagem: `"os pagamentos mudaram desde que você abriu — recarregue e tente de novo"`); **ou** evento fora da janela de edição de 90 dias (`checkEditWindow`, mensagem distinta: `"evento fora da janela de edição"`) |

> **Dois 409 com mensagens distintas (R1-W1).** Concorrência e janela-de-edição compartilham o status 409 mas têm mensagens diferentes. O frontend **não** deve hardcodar "recarregue" para todo 409 — deve exibir `err.message` (o `apiFetch` já anexa `body.error` à mensagem do `Error` lançado). Só a ressincronização (`listReservas` na lista não-realtime) é disparada por 409; a mensagem mostrada ao usuário vem do backend.

> **`index < 0` (R1-W2).** `strconv.Atoi("-1")` faz parse sem erro, então o guard de range no service deve ser `index < 0 || index >= len(payments)` — não só `>= len`.

> **Divergência com o Analyst (R1-W3).** A tabela de edge cases do Analyst lista "pagamento inexistente na posição → 404/400"; aqui um índice fora de range é tratado como **409** (sintoma de visão estale / concorrência), com mensagem "recarregue". Decisão deliberada: o caso real que produz índice fora de range é a visão desatualizada do cliente, e o 409 + reload é a orientação correta. Apenas `{index}` **não-numérico** (malformado de fato) → 400.

**Tipos novos (`reserva_types.go`):**

```go
// RevokePaymentPayload é o corpo de DELETE .../pagamentos/{index}.
// Expected = valor que o cliente vê na posição {index}; ExpectedCount = len(payments) visto pelo cliente.
// Os dois são a detecção otimista de concorrência (409 se divergir).
type RevokePaymentPayload struct {
    Expected      Payment `json:"expected"`
    ExpectedCount int     `json:"expectedCount"`
}

// EditPaymentPayload é o corpo de PATCH .../pagamentos/{index}.
// Expected/ExpectedCount = estado atual visto pelo cliente (concorrência); Method/Amount = novo valor.
type EditPaymentPayload struct {
    Expected      Payment `json:"expected"`
    ExpectedCount int     `json:"expectedCount"`
    Method        string  `json:"method"`
    Amount        int     `json:"amount"`
}
```

**Assinaturas de service** (espelham `RegisterPayment`; `index` vem do handler já parseado):

```go
func (s *Service) RevokePayment(ctx, actorUID string, callerRoles map[string]string,
    eventoID, reservaID string, index int, p RevokePaymentPayload) (*Reserva, error)
func (s *Service) EditPayment(ctx, actorUID string, callerRoles map[string]string,
    eventoID, reservaID string, index int, p EditPaymentPayload) (*Reserva, error)
```

**Validação reaproveitada:** extrair `validateSinglePayment(p Payment) error` (método válido + `amount > 0`)
e fazer `validatePaymentPayload` chamá-la no loop; `EditPayment` valida o novo valor com ela **antes** do
I/O (permite teste 400 com client `nil`). `RevokePayment` não tem validação de campo (só o match de
`expected`), então seu único gate pré-I/O é o 403.

**Ordem dos gates pré-I/O em `EditPayment` (R1-N1):** `requireAlmoco` **primeiro**, depois
`validateSinglePayment` — espelha `RegisterPayment` (403 antes de 400). Logo o teste de 400 com client `nil`
deve fornecer um papel `roles.almoco` válido, para que a validação (e não o 403) seja o que aflora.

**Audit descritivo** (a trilha de quem/quando — Analyst):
- Revogar: `fmt.Sprintf("pagamento revogado (%s, %d centavos) em reserva %s (evento %s)", exp.Method, exp.Amount, reservaID, eventoID)`
- Editar: `fmt.Sprintf("pagamento editado (%s %d → %s %d centavos) em reserva %s (evento %s)", old.Method, old.Amount, novo.Method, novo.Amount, reservaID, eventoID)`

**Frontend (`api.ts`):**

```ts
export interface RevokePaymentPayload {
  expected: { method: "dinheiro" | "square" | "etransfer"; amount: number };
  expectedCount: number; // payments.length que o cliente via
}
export interface EditPaymentPayload {
  expected: { method: "dinheiro" | "square" | "etransfer"; amount: number };
  expectedCount: number;
  method: "dinheiro" | "square" | "etransfer";
  amount: number;
}
// api.revokePayment(eventoId, reservaId, index, payload): Promise<Reserva>  → DELETE com body
// api.editPayment(eventoId, reservaId, index, payload): Promise<Reserva>    → PATCH com body
```

## Modelo de dados Firestore

**Sem mudança no schema.** `payments[]` já existe em `eventos/{id}/reservas/{reservaId}` e já é gravado por
`reservaData` como `[]map{method, amount}` (full-doc set). Revogar = array com a entrada removida; editar =
array com a entrada substituída — ambos persistidos pelo mesmo `tx.Set(reservaData(r))`. O modelo `Payment`
permanece `{method, amount}` (nenhum campo novo — decisão do Analyst).

**Sem mudança em `firestore.rules`.** O caixa já lê `reservas` via `onSnapshot`; a regra de leitura
existente cobre os pagamentos (subcampo do mesmo doc). Nenhuma coleção nova, nenhum index secundário.

**Sem mudança no audit schema.** `audit.Data(actorUID, "reserva", reservaID, action)` já é a forma usada
por `RegisterPayment`; só a string `action` muda (descritiva por operação).

## Smoke end-to-end (Playwright)

**Aplica?** Sim (leve) — a feature adiciona um fluxo de interação multi-passo observável (abrir pagamento →
ver lista → revogar com confirmação → lista/`A pagar` atualizam) numa rota já navegada no browser.

Não há rota nova nem guard/gate de role novo: `/almoco/caixa` e `/almoco/eventos/[id]/reservas` já existem
e já são cobertas pela matriz de acesso por role do `smoke.test.ts`. Logo, **não** reescrever matriz de
guards — reusar a cobertura existente. O acréscimo é **um happy-path crítico** da operação destrutiva
(revogação), no caixa.

- **Matriz de acesso por role:** sem mudança — rotas tocadas já guardadas e cobertas. (Sem nova linha.)
- **Happy-path crítico:** logado como usuário com `roles.almoco`, em `/almoco/caixa`: registrar um pagamento
  numa reserva → o pagamento aparece na lista (método + valor) → revogar → confirmar → a lista perde a
  entrada e `A pagar` volta ao valor anterior. Um cenário.
- **Seed novo?** Reusa seed existente — o fluxo do caixa (evento + reserva) já é montado pelo
  `frontend/e2e/caixa.test.ts`; estender esse arquivo, sem novo role/doc em `global-setup.ts`/`users.ts`.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/src/lib/components/PaymentList.svelte` | Lista de pagamentos (método pt-BR + valor) com editar inline + revogar com confirmação; emite `onrevoke`/`onedit` |
| `frontend/src/lib/components/PaymentList.test.ts` | Vitest: render, labels pt-BR, confirmação de revogação, emissão de edição, estado vazio |

Nenhum arquivo backend novo — as operações estendem o módulo `almoco` existente.

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/almoco/reserva_types.go` | Add `RevokePaymentPayload`, `EditPaymentPayload` |
| `backend/internal/almoco/reserva_service.go` | Add `validateSinglePayment` (refatorar `validatePaymentPayload` p/ usá-la), `RevokePayment`, `EditPayment` |
| `backend/internal/almoco/reserva_handler.go` | Add handlers `revokePayment`, `editPayment` (parse `{index}` → 400) |
| `backend/internal/almoco/handler.go` | Registrar `DELETE` e `PATCH` em `.../pagamentos/{index}` |
| `backend/internal/almoco/reserva_service_test.go` | 403 (sem almoco) p/ revoke+edit; 400 (validação) p/ edit — client `nil` |
| `backend/internal/almoco/handler_test.go` | `{index}` não-numérico → 400; roteamento + mapeamento HTTPError→status |
| `backend/internal/almoco/reserva_integration_test.go` | Revoke happy + 409 mismatch + 409 out-of-range; Edit happy + 409 mismatch; recálculo de `aPagar` + audit criado |
| `frontend/src/lib/api.ts` | Add interfaces `RevokePaymentPayload`/`EditPaymentPayload` + métodos `revokePayment`/`editPayment` |
| `frontend/src/lib/api.test.ts` | URL/método/body corretos p/ revoke+edit; 409 expõe `status` |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | Renderizar `PaymentList` na área expandida de pagamento; handlers revoke/edit (realtime, snackbar, 409) |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` | Renderizar `PaymentList` na área de pagamento; handlers revoke/edit (`replaceReserva`, 409 → `listReservas`) |
| `frontend/e2e/caixa.test.ts` | Happy-path de revogação no caixa (reusa seed existente) |

## Dependências entre passos

- Service (Passos 2–3) depende dos tipos (Passo 1).
- Handlers (Passo 4) dependem do service (Passos 2–3).
- Rotas (Passo 5) dependem dos handlers (Passo 4).
- Testes de backend (Passos 6–8) dependem dos seus alvos (service/handler/rotas).
- `api.ts` frontend (Passo 9) depende apenas do **contrato** (já fixado aqui) — não do backend compilado.
- `caixa` e `reservas` (Passos 11–12) dependem de `PaymentList` (Passo 10) **e** de `api.ts` (Passo 9).
- Testes de frontend (Passos 13–14) dependem dos seus alvos.
- Smoke e2e (Passo 15) depende de caixa wired (Passo 11) + backend rodando no emulador.

## Paralelização

- **Trilha backend** (Passos 1→8) e **`PaymentList.svelte` + teste** (Passos 10, 13) são independentes e
  podem correr em paralelo — `PaymentList` não importa backend.
- `api.ts` (Passo 9) é independente da trilha backend (só depende do contrato).
- **File locks:** `reserva_service.go` é tocado pelos Passos 2 e 3 — **serial entre si**. `caixa/+page.svelte`
  (Passo 11) e `reservas/+page.svelte` (Passo 12) são arquivos distintos → paralelos entre si, mas ambos
  dependem dos Passos 9 e 10. `reserva_types.go`/`reserva_handler.go`/`handler.go` são arquivos distintos,
  mas a cadeia de dependência (tipos→service→handler→rota) os serializa na prática.

## Riscos e questões em aberto

- **Guard de concorrência de dois tokens** — `len(payments) == expectedCount` **e** `payments[index] ==
  expected`. O `expectedCount` foi adicionado para fechar o buraco do match-por-entrada sozinho: dois
  pagamentos value-idênticos em que uma remoção concorrente compõe com a do operador (contagem encolhe sem
  o entry-match perceber). A alternativa `updatedAt` foi rejeitada por disparar 409 em edições não
  relacionadas (nome/itens). Critic: confirmar que os dois tokens cobrem todos os entrelaçamentos de
  add/remove/edit, e que o 409 de concorrência e o 409 de janela de edição têm mensagens distinguíveis.
- **DELETE com body** — `apiFetch` repassa `options` ao `fetch`, que aceita body em DELETE; alguns proxies
  descartam body de DELETE. Aqui o tráfego é direto SPA→Cloud Run (sem proxy intermediário conhecido), mas
  Critic deve validar. Plano B: mover `expected` para query params (`?method=&amount=`) sem mudar a semântica.
- **Edição inline no `PaymentList`** — método (select) + valor (`type="text" inputmode="decimal"` +
  `parseCADToCents`, nunca `type="number"` — R1-W1). `PaymentForm` **não** expõe parsing reutilizável (o
  parse está acoplado ao submit interno do componente); reusar diretamente `parseCADToCents` de
  `$lib/format` e replicar o guard `parseCADToCents(input) > 0` (rejeita `NaN`/zero) localmente — é a única
  peça reaproveitável (R2-W3).
- **Reserva pós-divisão** — revogar/editar opera só na entrada local; sem cascade. Já coberto pela
  semântica posicional; nenhum tratamento especial.
- **Lista de reservas não-realtime — re-render do `PaymentList` (R2-W2)** — `PaymentList` declara
  `payments` como prop reativa (`$props()`) e itera reativamente; no ramo de **sucesso**
  (`replaceReserva(updated)`), o `{#each reservas as r (r.id)}` mantém o mesmo key e o componente recebe o
  novo `r.payments` por reatividade de prop (não remonta) — suficiente. No ramo **409** o refetch via
  `listReservas` ressincroniza; remontar via `{#if}` é a salvaguarda se a reatividade de prop não pegar
  (padrão `ReservaItemsEditor`).
- **`emAndamento`/estado de submissão** — guardar revoke/edit por reserva como o registro já faz, para
  evitar duplo-clique disparar duas mutações.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente (espelha `RegisterPayment`)
- [x] Contrato de API definido antes de qualquer código (rotas, bodies, status)
- [x] Mudança de Firestore identificada (explicitamente nenhuma — schema/rules/audit inalterados)
- [x] Auth + checagem de role antes de I/O incluídas no plano (`requireAlmoco` pré-I/O)
- [x] Mutação com audit usa transação (não duas escritas independentes — `RunTransaction` + audit no mesmo tx)
- [x] CORS considerado — sem mudança de origin (rotas sob domínio existente)
- [x] Plano de teste cobre service (sem emulator: 403/400, client `nil`), handler (httptest **emulator-gated** — `buildHandlerRouter` aplica `InjectCallerRoles` que exige client real; seguir o padrão de `TestHandler_CreateEvento_MalformedBody_Returns400`, pula sem emulador — R2-B1), integration (happy + 409)
- [x] Smoke e2e decidido explicitamente (aplica: happy-path de revogação no caixa, reusa seed)
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Oportunidades de paralelização e file locks declarados (`reserva_service.go` serial; páginas paralelas)
- [x] Frontend: guards reativos não aplicáveis (sem `goto` novo em `$effect`); valor monetário `type="text"`+`parseCADToCents`; component subscribe-only/burro
- [x] pt-BR em mensagens de erro retornadas (400/409 em pt-BR; labels de método em pt-BR)
