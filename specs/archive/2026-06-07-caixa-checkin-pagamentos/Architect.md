# Architect: caixa-checkin-pagamentos (Almoço Fraterno)

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Brownfield: estende o pacote `backend/internal/almoco` e a rota de lista de reservas existentes. **Nenhum pacote ou coleção nova.** Os campos `payments[]` e `checkedInAt` já existem no doc `eventos/{id}/reservas/{reservaId}` (nascidos vazio/null na mordida #1) e nos espelhos TS (`Reserva`, `Payment`). Esta mordida ativa os caminhos de mutação que faltavam.

**Backend** — três operações novas, todas sub-rotas de `/eventos/{id}/reservas/{reservaId}`, seguindo o padrão handler→service→types já estabelecido em `reserva_handler.go`/`reserva_service.go`:

- **Registrar pagamento** (`POST .../pagamentos`): append-only de um ou mais pares `(method, amount)` em `payments[]`. Read-modify-write (precisa ler o array atual para concatenar) ⇒ `RunTransaction`.
- **Check-in** (`POST .../checkin`): seta `checkedInAt = now`. Toggle modelado como dois verbos REST.
- **Desfazer check-in** (`DELETE .../checkin`): seta `checkedInAt = null`.

Cada uma roda `requireAlmoco` antes de qualquer I/O, lê o evento (`getEventoInTx`) para recomputar `aPagar` na resposta, aplica `checkEditWindow` (consistente com edição de reserva; trivialmente satisfeito no dia do evento), e commita mutação + audit na **mesma** transação (AD-002). Nenhuma é gateada por `reservationsOpen` — são operações do dia do evento, com reservas tipicamente já fechadas (mesma decisão da edição de reserva, decisão 7 da #1).

**Modificação de `DeleteReserva`** — ativa a trava RSV-015: após `snapToReserva`, se `checkedInAt != nil`, retorna 409 e remove o comentário de divergência temporária da #1.

**Frontend** — o botão "Caixa" do hub é ativado e aponta para uma rota dedicada `/almoco/caixa` que, espelhando `/almoco/reservas`, redireciona para a lista de reservas do próximo evento (`/almoco/eventos/[id]/reservas`). Rota separada para não confundir o persona Caixa com o Reservador e para divergir limpo na #5 (view própria do Caixa). A lista de reservas do evento ganha, por linha, o `aPagar` dinâmico com indicador visual de estado (devendo/quitado/doação) e ações inline de check-in (toggle) e registro de pagamento. O formulário de pagamento segue o padrão de confirmação inline via `Card` já usado no cancelamento da página de detalhe (não introduz `Dialog`, componente ainda não usado no projeto). O botão "Cancelar reserva" da página de detalhe fica escondido quando `checkedInAt != null` (defesa em profundidade — backend já rejeita).

**Dois gotchas de implementação no frontend (R1):**
- **R1-W1 — input monetário do `PaymentForm`.** Os campos de valor de pagamento são dinheiro, então seguem o padrão de preço do projeto (`eventos/novo/+page.svelte`, `eventos/[id]/+page.svelte`): `TextField` com `inputmode="decimal"`, `bind:value` a uma **string**, convertida por `parseCADToCents` no submit. **NÃO** usar `<input type="number" bind:value>` (binding a `number`): `parseCADToCents` faz `.trim()` e quebra em runtime com valor numérico — gotcha invisível ao `svelte-check` (memória almoco-evento 2026-05-30). `type="number" bind:value` é reservado a contadores inteiros (capacidades), não a moeda.
- **R1-W2 — interativo aninhado na linha da lista.** A linha atual de `eventos/[id]/reservas/+page.svelte` é um único `<button class="item-btn">` que navega ao detalhe. Botões inline de check-in/pagamento **não podem** ficar dentro desse `<button>` (interativo aninhado = warning de a11y/hydration, `svelte-check` flagga). Reestruturar a linha: a área navegável e as ações inline ficam como irmãos (ex.: `<div class="item">` contendo o `<button>` de navegação + um bloco de ações ao lado), não aninhados.

Encaixa nos ADs: AD-002 (mutação+audit atômico), AD-005 (`if (browser)` em `goto` reativo — aqui os `goto` ficam em handlers `onclick`/`onMount`, fora de `$:`, então não exigem guard, mas o redirect de `/almoco/caixa` segue o padrão de `/almoco/reservas`).

## Contrato de API

Prefixo: `/api/v1/almoco`. Todas exigem auth (Firebase) + `roles.almoco`. Erros em pt-BR.

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| POST | `/eventos/{id}/reservas/{reservaId}/pagamentos` | `{ "payments": [ { "method": "dinheiro\|square\|etransfer", "amount": <centavos> } ] }` | `200` `Reserva` (com `aPagar` recomputado) | sim | almoco |
| POST | `/eventos/{id}/reservas/{reservaId}/checkin` | _(vazio)_ | `200` `Reserva` (`checkedInAt` setado) | sim | almoco |
| DELETE | `/eventos/{id}/reservas/{reservaId}/checkin` | _(vazio)_ | `200` `Reserva` (`checkedInAt: null`) | sim | almoco |

**Validação do POST de pagamento** (antes do I/O):
- `payments` não-vazio → senão `400 "informe ao menos um valor de pagamento"`.
- cada `method` ∈ {dinheiro, square, etransfer} → senão `400 "método de pagamento inválido"`.
- cada `amount > 0` → senão `400 "o valor do pagamento deve ser maior que zero"`.
- O frontend filtra entradas com `amount == 0` antes de enviar (os 3 campos de método ficam zerados por default); array vazio resultante cai no 400 acima — satisfaz o edge case "amount = 0 em todos os métodos → rejeitado" mantendo `payments[]` limpo (sem entradas zero).
- **Sem teto:** excesso sobre `aPagar` é aceito (doação implícita, RSV-010); `aPagar` da resposta pode ficar negativo.

**Status codes herdados do padrão:**
- `403 "acesso negado"` sem `roles.almoco`.
- `404 "evento não encontrado"` / `404 "reserva não encontrada"`.
- `409 "evento fora da janela de edição de 90 dias"` (`checkEditWindow`).
- `400 "corpo inválido"` para JSON malformado (só pagamento; check-in não tem body).

**Modificação de DELETE reserva:**
- `409 "não é possível cancelar uma reserva com check-in"` quando `checkedInAt != null` (RSV-015).

## Modelo de dados Firestore

**Sem mudança no schema.** Os campos já existem em `eventos/{id}/reservas/{reservaId}`:
- `payments[]` (array de `{ method, amount }`) — nascia sempre vazio na #1; agora recebe append.
- `checkedInAt` (timestamp ou null) — nascia sempre null; agora setável/limpável.

`snapToReserva` e `reservaData` (em `reserva_service.go`) já serializam/deserializam ambos — nenhuma mudança no mapeamento. `aPagar` continua derivado (RSV-009): a fórmula `aPagar()` já subtrai `Σ payments`, então passa a refletir pagamentos reais sem alteração.

**Sem index secundário** — nenhuma query nova por campo (operações são por path direto ao doc).

**Sem mudança em `firestore.rules`** — o SPA não lê reservas direto do Firestore; tudo passa pelo backend (Admin SDK). As regras default deny-all permanecem.

**Escrita atômica (AD-002):**
- **Forma de escrita — usar `tx.Set(reservaRef, reservaData(r))`, NÃO `tx.Update` com path `payments`/`checkedInAt` por valor de struct.** Motivo (R1-B1): `Payment` só tem tags `json:`, sem `firestore:`. Um `tx.Update{Path:"payments", Value: []Payment{...}}` serializa pelos nomes de campo Go (`Method`/`Amount`, maiúsculos), mas `reservaData` grava minúsculas (`method`/`amount`) e `snapToReserva` lê minúsculas — divergência = pagamento gravado e lido como vazio, corrupção silenciosa invisível ao compilador. Padrão correto (espelha `UpdateReserva`): carregar a reserva via `snapToReserva` dentro da tx, mutar o campo no struct (`r.Payments = append(...)` / `r.CheckedInAt = &now` ou `nil`), setar `r.UpdatedAt = now`, e `tx.Set(reservaRef, reservaData(r))` — reusa o serializador que já produz a forma minúscula correta e preserva os demais campos.
- Pagamento: `RunTransaction` — lê reserva (404 se ausente) + evento (`getEventoInTx`), `r.Payments = append(r.Payments, novos...)`, `r.UpdatedAt = now`, `tx.Set(reservaRef, reservaData(r))` + `tx.Create` audit (`entityType="reserva"`, msg "pagamento registrado em reserva …"). `aPagar` recomputado na resposta via `aPagar(r, ev)`.
- Check-in / desfazer: `RunTransaction` — lê reserva + evento, `r.CheckedInAt = &now` (check-in) ou `nil` (desfazer), `r.UpdatedAt = now`, `tx.Set(reservaRef, reservaData(r))` + `tx.Create` audit ("check-in" / "check-in desfeito"). `aPagar` recomputado na resposta.
- DeleteReserva: trava adicionada na seção de LEITURAS da transação existente (sem nova escrita).

## Smoke end-to-end (Playwright)

**Aplica?** Sim — adiciona rota `/almoco/caixa` e ações de browser novas (check-in inline, registro de pagamento) na lista de reservas.

- **Matriz de acesso por role** (rota nova `/almoco/caixa`; guard herdado do `(app)/almoco/+layout.svelte`, idêntico a `/almoco/reservas`):

  | Rota | trabalhador (sem almoco) | almoco | admin | sem-role |
  |------|--------------------------|--------|-------|----------|
  | `/almoco/caixa` | redireciona p/ `/` (guard do layout) | acessa → redireciona p/ lista de reservas do próximo evento | acessa | redireciona p/ `/` → guard global → `/espera` |

  **Correção R2-W3:** o `(app)/almoco/+layout.svelte` redireciona para `/` (não direto para `/espera`) quando `roles.almoco` falta — o guard global `(app)/+layout.svelte` então leva o sem-role a `/espera` num segundo salto. O destino final é correto, mas via dois redirects. O smoke deve assertar o estado final, não um único `goto`.

  Reusa o padrão de matriz já em `smoke.test.ts` (role `almoco` vs fora). Não precisa duplicar toda a matriz — um caso "almoco acessa /almoco/caixa e cai na lista de reservas" cobre a ativação; os redirects fora-de-role já são exercitados genericamente para `/almoco/*` no `smoke.test.ts`.

- **Happy-path crítico** (vai além de guard — feature tem fluxo de operação): em `frontend/e2e/caixa.test.ts`, seguindo o padrão de seed/cleanup de `reservas.test.ts`:
  1. Seed evento + 1 reserva (via REST do emulador Firestore, como em `reservas.test.ts`).
  2. Logado como `almoco`, abrir `/almoco/eventos/{id}/reservas`.
  3. Registrar pagamento parcial numa reserva → asserta `aPagar` exibido diminuiu.
  4. Fazer check-in da reserva → asserta indicador de check-in visível e que a ação de cancelar não aparece para ela (RSV-015).
  5. Desfazer check-in → asserta que volta ao estado não-confirmado.

- **Seed novo?** Reusa o padrão de seed de evento de `reservas.test.ts`; adiciona seed de **uma reserva** na subcoleção (via REST do emulador) já com itens, para ter alvo de pagamento/check-in. Role `almoco` já semeada em `users.ts`. Sem novo role.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | Rota dedicada do Caixa — redireciona para a lista de reservas do próximo evento (espelha `almoco/reservas/+page.svelte`) |
| `frontend/src/lib/components/PaymentForm.svelte` | Formulário inline de registro de pagamento (3 métodos × valor); filtra zeros; emite evento ao submeter. Reutilizável pela linha da lista |
| `frontend/e2e/caixa.test.ts` | Smoke do happy-path do Caixa (pagamento + check-in + desfazer) e acesso a `/almoco/caixa` |

> Testes de backend novos vão para os arquivos `*_test.go` existentes do pacote `almoco` (`reserva_service_test.go`, `reserva_handler_test.go`, `reserva_integration_test.go`) — não criam arquivos novos, ficam em "modificar".

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/almoco/reserva_types.go` | `RegisterPaymentPayload{ Payments []Payment }` (reusa `Payment`). Atualizar comentários de `Payment`/`Reserva` que dizem "sempre vazio/null nesta mordida" |
| `backend/internal/almoco/reserva_service.go` | `RegisterPayment`, `SetCheckin`, `UnsetCheckin` (RunTransaction + audit); validação `validatePaymentPayload`; trava RSV-015 em `DeleteReserva` (remove comentário de divergência) |
| `backend/internal/almoco/reserva_handler.go` | Handlers `registerPayment`, `checkIn`, `undoCheckIn` (parse → service → encode) |
| `backend/internal/almoco/handler.go` | 3 rotas novas em `Router()` dentro do grupo `InjectCallerRoles` |
| `backend/internal/almoco/reserva_service_test.go` | Testes de service sem emulator: validação de payload, 403 sem role, trava de cancelamento com check-in |
| `backend/internal/almoco/reserva_handler_test.go` | Testes httptest: status codes, body inválido, roteamento das 3 rotas |
| `backend/internal/almoco/reserva_integration_test.go` | Caminho feliz com emulator: pagamento muda `payments[]` + `aPagar`; check-in/undo mudam `checkedInAt`; cancelar com check-in → 409; audit gravado |
| `frontend/src/lib/api.ts` | Métodos `registerPayment`, `checkIn`, `undoCheckIn`; tipo `RegisterPaymentPayload` |
| `frontend/src/routes/(app)/almoco/+page.svelte` | Card "Caixa": remove `disabled: true`, adiciona `href: "/almoco/caixa"` |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` | Por linha: `aPagar` com indicador de estado (devendo/quitado/doação), botão check-in (toggle) e botão/área de registro de pagamento; atualiza a reserva local com a resposta da API |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/+page.svelte` | Esconde "Cancelar reserva" quando `reserva.checkedInAt != null` |
| `frontend/src/lib/format.ts` | Helper opcional para classificar `aPagar` (devendo/quitado/doação) se não houver equivalente — verificar antes de criar |

## Dependências entre passos

- **Backend antes de frontend** — `api.ts` e a lista só fazem sentido com as 3 rotas existindo.
- Service (`RegisterPayment`/`SetCheckin`/`UnsetCheckin`) antes dos handlers (handler chama service).
- Handlers antes do registro de rotas em `handler.go` (rota referencia o método do handler).
- Tipos (`RegisterPaymentPayload`) antes de service e handler.
- Trava RSV-015 em `DeleteReserva` é independente das 3 operações novas — pode ir em qualquer ordem no backend.
- Testes de backend depois das implementações que cobrem.
- Frontend: `api.ts` antes da lista e do `PaymentForm`. `PaymentForm` antes da lista (a lista o consome).
- Smoke e2e por último — exige rota `/almoco/caixa` + ações na lista + endpoints reais (roda contra `just all`).
- Esconder cancelar na detalhe (RSV-015 UI) só depende do tipo `Reserva.checkedInAt` já existente — independente.

## Paralelização

- A trava RSV-015 em `DeleteReserva` e o esconder-cancelar na página de detalhe são independentes das 3 operações novas — podem ser feitos em paralelo com o resto.
- Dentro do backend, `RegisterPayment`, `SetCheckin`/`UnsetCheckin` são lógica independente, **mas** tocam o mesmo arquivo `reserva_service.go` → **não paralelizar** (file lock). Idem handlers no mesmo `reserva_handler.go` e rotas no mesmo `handler.go`.
- `PaymentForm.svelte` (arquivo novo) e `api.ts` são arquivos distintos → podem ser escritos em paralelo, desde que a lista (que os consome) venha depois.
- `caixa/+page.svelte` (novo) e a edição do hub `+page.svelte` são arquivos distintos → paralelizáveis.

**Atenção a file locks:** `reserva_service.go`, `reserva_handler.go`, `handler.go` cada um recebe múltiplas mudanças — serializar as edições por arquivo.

## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar:

- **R1 — Forma do `payments[]` para múltiplos pares no mesmo evento de pagamento.** Decisão: appendar cada par como `Payment` individual; sem campo de agrupamento ("evento de pagamento" é só a UX da chamada, não persiste). O edge case "payments[] acumula múltiplos eventos: cada evento preservado" é satisfeito por entradas individuais. Risco: se a #4/#5 precisar agrupar pagamentos por transação (ex.: estorno de um evento de pagamento inteiro), faltará o vínculo. Aceito para esta mordida (escopo exclui deletar/editar pagamento).
- **R2 — `amount == 0` rejeitado vs filtrado.** Backend rejeita `amount <= 0`; frontend filtra zeros antes de enviar. Mantém `payments[]` limpo. Risco: divergência se outro cliente (não-SPA) enviar zeros — mas só o SPA escreve. OK.
- **R3 — `checkEditWindow` em check-in/pagamento.** Incluído por consistência; no dia do evento `date == hoje >= hoje-90d`, trivialmente passa. Risco: bloquearia operar em evento arquivado (>90d) — comportamento desejado. Confirmar que não há cenário legítimo de pagamento tardio >90d.
- **R4 — Concorrência no append de pagamento.** `RunTransaction` relê `payments[]` e reescreve o array completo; dois caixas registrando ao mesmo tempo → a transação Firestore reexecuta em conflito, sem perda. OK por desenho do `RunTransaction`.
- **R5 — Atualização da UI após ação inline.** A resposta da API devolve a `Reserva` completa com `aPagar` recomputado; a lista substitui o item local pela resposta (sem refetch da lista inteira). Risco: estado de outra reserva fica stale — aceito (sem realtime nesta mordida, #4 traz `onSnapshot`).
- **R6 — `tx.Update` com `checkedInAt: nil`.** Confirmar que `firestore.Update{Path:"checkedInAt", Value:nil}` grava null (e `snapToReserva` lê de volta como `*time.Time` nil). Padrão do SDK; validar no integration test.
- **R7 — Indicador visual de `aPagar` negativo.** Decisão de UX (cor/prefixo "doação") deixada para o Coder dentro do critério do Analyst (distinguir devendo>0 / quitado=0 / doação<0). Não bloqueia o backend.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente (estende `reserva_*`)
- [x] Contrato de API definido antes de qualquer código (3 rotas + validação + status codes)
- [x] Mudança de Firestore identificada (nenhuma — campos já existem, sem index, sem rules)
- [x] Auth + checagem de role antes de I/O incluídas no plano (`requireAlmoco` em cada operação)
- [x] Mutação com audit usa transaction (não duas escritas independentes) — AD-002
- [x] CORS considerado (sem mudança de origin)
- [x] Plano de teste cobre service (sem emulator), handler (httptest), integration (emulator)
- [x] Smoke e2e decidido explicitamente (aplica + escopo definido)
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Oportunidades de paralelização e file locks declarados
- [x] Frontend: `goto` em handlers/`onMount` (fora de `$:`); store subscribe-only (snackbar); redirect espelha `/almoco/reservas`
- [x] pt-BR em mensagens de erro retornadas
