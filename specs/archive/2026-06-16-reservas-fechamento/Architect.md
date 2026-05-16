# Architect: reservas-fechamento

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Duas frentes independentes, ambas dentro do pacote `almoco` existente — **sem novo pacote, sem nova
rota, sem novo contrato de API**.

**Frente A — remoção do `reservationsOpen` (a maior parte).** O campo é deletado de toda a stack na
ordem leitura→escrita→consumo, sempre de baixo (Firestore mapper) para cima (UI/seeds), para que
nenhum passo intermediário deixe referência órfã que quebre `go build` ou `svelte-check`:

- Backend: remover o field da struct `Evento`, a leitura em `snapToEvento`, a inicialização `true` em
  `CreateEvento`, a serialização em `eventoData`, e o gate morto `!ev.ReservationsOpen` em
  `CreateReserva`. Os dois comentários de `reserva_service.go` que explicam "reservationsOpen não
  gateia edição" perdem o referente — viram comentário sobre o gate de capacidade ou somem.
- Backend tests: o gate de flag deixa de existir, então `TestIntegration_Reserva_Gate_ReservationsClosed`
  e o helper `seedEventoClosed` são removidos; `seedEventoOpen` perde o campo; a asserção
  `created.ReservationsOpen` em `service_integration_test.go` sai.
- Frontend: remover do type `Evento`, do mapper `normalizeEvento`, e dos fixtures de teste unitário
  (`apagar.test.ts`, `split.test.ts` — excess-property error de TS se ficarem). Remover dos seeds e2e.

A remoção é **tolerante a dados legados**: documentos de evento já persistidos com `reservationsOpen`
continuam válidos — `snapToEvento` simplesmente para de ler o campo (AD: sem migração, campo órfão
inócuo). Isso espelha como `toFloat64` já tolera `int64` legado (AD-027).

**Frente B — surfacar vagas para o Reservador (a parte aditiva).** Um componente compartilhado novo
`VagasRestantes.svelte` recebe `meatRemaining`/`veganRemaining` e renderiza um par de chips compactos
(mobile-first), com estado "esgotada" quando `remaining ≤ 0`. É **read-only** — lê do `Evento` já
carregado, não dispara mutação nem listener novo. Decisões de exibição (goddess, 2026-06-16):
- **Formatação canadense — ponto como separador decimal** (`87.5`, nunca `87,5`). Counts são pequenos
  (≤ ~90), sem milhar. `Number.isInteger(v) ? String(v) : v.toFixed(1)` já produz ponto naturalmente.
- **Esgotada exibe o número real, inclusive negativo.** Quando `remaining ≤ 0`, o chip ganha o estado
  "esgotada" (estilo + rótulo) **e mostra o valor cru** — `0` ou `-3` aparecem (overbooking via `force`
  é informação útil ao Reservador, não algo a esconder).

Usado em dois lugares:

- **Lista de reservas** ([reservas/+page.svelte](../../frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte)):
  a página já chama `api.listEventos()` e localiza `eventoAtual` por id — hoje descarta o resultado.
  Passa a guardá-lo em `$state` e renderiza `<VagasRestantes>` no header.
- **Form de nova reserva** ([novo/+page.svelte](../../frontend/src/routes/(app)/almoco/eventos/[id]/reservas/novo/+page.svelte)):
  hoje só carrega produtos. Passa a carregar o evento via `api.listEventos().find()` (mesmo padrão da
  lista — evita um endpoint novo) e renderiza `<VagasRestantes>` no topo.

Encaixe arquitetural: segue o padrão de componente compartilhado em `src/lib/components/` (como
`OverrideConfirm`, `PaymentForm`). Sem `onSnapshot` — ambas as telas já são fetch-on-mount não-realtime
(o realtime fica no Caixa). Guards reativos não se aplicam (nenhum `goto` reativo novo).


## Contrato de API

**Nenhuma rota nova. Nenhum método novo.** Mudanças são na **forma** das respostas/erros existentes:

| Método | Rota | Mudança |
|--------|------|---------|
| `GET` | `/almoco/eventos` e `/almoco/eventos/{id}` | Response do `Evento` **deixa de incluir** o campo `reservationsOpen`. |
| `POST` | `/almoco/eventos` (criar) | Não inicializa mais `reservationsOpen`. |
| `PATCH` | `/almoco/eventos/{id}` | Inalterado (o campo nunca esteve no `UpdateEventoPayload`). |
| `POST` | `/almoco/eventos/{id}/reservas` (criar reserva) | **Deixa de retornar** 409 `"reservas encerradas para este evento"`. Os 409 de capacidade (`"capacidade de carne insuficiente"` / `"...vegana..."`) e de duplicidade permanecem. |

Auth e papel mínimo: inalterados (membro `roles.almoco` via middleware, como hoje). O override
(`force`) do caixa permanece — só perde um dos seus gatilhos.

A frente B **não adiciona endpoint**: ambas as telas reusam `GET /almoco/eventos` (`api.listEventos()`).


## Modelo de dados Firestore

Coleção `eventos/{id}`: o campo **`reservationsOpen: bool` é removido** do modelo escrito. Nenhuma
coleção nova, nenhum index secundário (a coleção nunca indexou esse campo), nenhuma mudança em
`firestore.indexes.json`.

**`firestore.rules`: sem mudança.** A coleção `eventos` permanece deny-all (Admin SDK only); o SPA lê
via API, não via `onSnapshot` direto nessas telas. Remover um campo não toca regra.

**Migração: nenhuma.** Documentos de evento já gravados continuam com o campo `reservationsOpen`
órfão. `snapToEvento` para de lê-lo (não é mais mapeado para a struct), então o valor é simplesmente
ignorado na leitura. Eventos criados após a mudança não terão o campo. Esse estado misto é inócuo —
nenhum caminho de código consulta o campo depois desta mordida. Confirmado com a goddess que prod
nunca teve `reservationsOpen:false` (a flag era imutável), então não há comportamento a preservar.


## Smoke end-to-end (Playwright)

**Aplica? Sim (leve) — sem arquivo novo, sem nova matriz de role.** Justificativa: a frente B altera
superfície que o Reservador percorre no browser (lista + form), mas **não** adiciona rota, guard ou
mutação nova — a mutação "criar reserva" já é coberta por `frontend/e2e/reservas.test.ts`. As rotas e
os gates de role são idênticos aos de hoje, então **não há matriz de acesso a refazer**. O smoke aqui
serve a dois propósitos:

1. **Regressão da remoção:** garantir que o smoke de criação de reserva (`reservas.test.ts`) segue
   verde depois que o flag e seu seed somem — é a prova de que a remoção não quebrou o caminho feliz.
2. **Cobertura da frente B:** assertar que as vagas restantes (`meatRemaining`/`veganRemaining`)
   aparecem renderizadas na lista e no topo do form.

**Escopo concreto** (estender `frontend/e2e/reservas.test.ts`, **não** criar arquivo):

- Remover `reservationsOpen` do seed do evento (e dos demais seeds e2e — ver "Arquivos a modificar").
- Após a criação de reserva já testada, adicionar asserção de que o header da lista exibe as vagas
  (ex.: texto contendo o número de `meatRemaining` semeado). Opcional: navegar para `/reservas/novo` e
  assertar o mesmo chip no topo.

**Matriz de acesso por role:** N/A — nenhuma rota ou guard novo. Rotas tocadas
(`/almoco/eventos/{id}/reservas` e `.../novo`) mantêm o gate `roles.almoco` existente, já coberto pelo
smoke base.

**Seed novo?** Não — reusa o seed de evento existente (menos o campo removido).

A regra esgotada (`remaining ≤ 0`, exibindo o valor cru inclusive negativo) e a formatação fracionária
canadense (`87.5`, ponto decimal) são cobertas por **teste unitário Vitest** do componente
`VagasRestantes` (sem emulator, mais barato que e2e para variação de estado).


## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/src/lib/components/VagasRestantes.svelte` | Componente compartilhado read-only: recebe `meatRemaining`/`veganRemaining`, renderiza par de chips com estado "esgotada" (≤ 0) e formatação fracionária (87,5). Mobile-first. |
| `frontend/src/lib/components/VagasRestantes.test.ts` | Teste Vitest (jsdom + `@testing-library/svelte`, padrão de `PaymentList.test.ts`): assere número, estado esgotada para 0 e negativo, e formatação de `87.5`. |


## Arquivos a modificar

**Backend (remoção do campo + gate):**

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/almoco/types.go` | Remover `ReservationsOpen bool` da struct `Evento` (linha 56). |
| `backend/internal/almoco/service.go` | Remover leitura em `snapToEvento` (91-93), init `ReservationsOpen: true` em `CreateEvento` (191), serialização em `eventoData` (590). |
| `backend/internal/almoco/reserva_service.go` | Remover o gate `if !p.Force && !ev.ReservationsOpen { 409 }` (797-799). Atualizar/remover os comentários "reservationsOpen não gateia edição" (911, 1005) — perdem o referente. |
| `backend/internal/almoco/reserva_integration_test.go` | Remover helper `seedEventoClosed` (44-68) e o teste `TestIntegration_Reserva_Gate_ReservationsClosed` (335-350). Remover `"reservationsOpen": true` de `seedEventoOpen` (34) e do `seedEventoModoDia` em `reserva_walkin_integration_test.go` (41). |
| `backend/internal/almoco/service_integration_test.go` | Remover seed `"reservationsOpen": true` (81) e a asserção `if !created.ReservationsOpen` (121-123). |

**Frontend (remoção do campo):**

| Arquivo | Mudança |
|---------|---------|
| `frontend/src/lib/types.ts` | Remover `reservationsOpen: boolean` (66) do type `Evento`. |
| `frontend/src/lib/realtime/evento.ts` | Remover `reservationsOpen: Boolean(...)` (63) de `normalizeEvento`. |
| `frontend/src/lib/apagar.test.ts` | Remover `reservationsOpen: true` (19) do fixture `eventoBase` (senão TS excess-property error). |
| `frontend/src/lib/split.test.ts` | Remover `reservationsOpen: true` (25) do fixture. |

**Frontend (frente B — surfacar vagas):**

| Arquivo | Mudança |
|---------|---------|
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` | Guardar `eventoAtual` em `$state` (hoje calculado e descartado) e renderizar `<VagasRestantes meatRemaining veganRemaining>` no header. |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/novo/+page.svelte` | Carregar o evento via `api.listEventos().find(e => e.id === eventoId)` no `onMount` (junto do load de produtos) e renderizar `<VagasRestantes>` no topo do form. |

**Frontend e2e (remover campo dos seeds):** `reservas.test.ts` (+ asserção de vagas), `almoco-produtos.test.ts`, `divisao.test.ts`, `cozinha-produtos.test.ts`, `caixa.test.ts`, `caixa-tabela.test.ts`, `fundo-caixa.test.ts`, `caixa-split.test.ts`, `caixa-produtos-inline.test.ts`, `folha-takeout.test.ts` — remover `reservationsOpen` do `updateMask.fieldPaths` e do bloco de valores do seed.

**Docs / jornada / ledger:**

| Arquivo | Mudança |
|---------|---------|
| `docs/business-rules/almoco-fraterno/eventos.md` | Marcar **EVT-011 e EVT-014 como descartados (2026-06-15)**, com nota: fechamento é derivado de `remaining == 0` (EVT-008); override de capacidade vive em EVT-012/013. Remover a seção "Fechamento de Reservas" como flag ou reescrever seu cabeçalho para o modelo derivado. |
| `specs/STATE.md` | Adicionar **AD-036** registrando a remoção do flag + modelo derivado + surfacer de vagas; bumpar "próxima entrada disponível". |
| `specs/ROADMAP.md` | (No fechamento/arquivamento) remover o item **G1** e o registrá-lo no mapa de mordidas concluídas do STATE — parte do ritual de archive, último passo. |


## Dependências entre passos

- **Backend remoção é auto-contida e deve ser commit-coerente**: remover o field da struct (types.go)
  obriga a remover, no mesmo conjunto, toda leitura/escrita/asserção que o referencia (service.go,
  reserva_service.go, ambos os `_test.go`), senão `go build`/`go vet` quebra. Tratar como um bloco
  ordenado: struct → service → reserva_service → tests.
- **Frontend remoção do type** (`types.ts`) obriga a limpar `realtime/evento.ts` e os fixtures
  (`apagar.test.ts`, `split.test.ts`) no mesmo bloco — excess-property/missing-property de TS quebra
  `svelte-check` se ficarem dessincronizados.
- **Frente B depende do componente existir**: criar `VagasRestantes.svelte` (+ teste) antes de usá-lo
  na lista e no form.
- **Frente B é independente da Frente A** no nível de código: o componente lê `meatRemaining`/
  `veganRemaining`, que não mudam. Pode ser feita antes, depois ou em paralelo à remoção — desde que
  não toquem os mesmos arquivos (não tocam).
- **e2e**: a remoção dos seeds pode ser feita junto da remoção backend/frontend; a asserção de vagas no
  `reservas.test.ts` depende da Frente B já renderizar o componente.
- **Docs/STATE**: independentes do código; podem ser escritos a qualquer momento. ROADMAP/STATE-map é o
  **último** passo (ritual de archive, gate de hook).


## Paralelização

Dois fluxos genuinamente independentes (arquivos disjuntos):

- **Fluxo A (remoção)**: types.go → service.go → reserva_service.go → backend tests; em paralelo
  types.ts → realtime/evento.ts → fixtures unitários. Backend e frontend da remoção não compartilham
  arquivo → podem ir concorrentes.
- **Fluxo B (surfacar vagas)**: VagasRestantes.svelte + teste → uso na lista + uso no form.

**File locks a respeitar:**
- `reservas/+page.svelte` é tocado só pela Frente B (não pela remoção) — sem conflito.
- Os seeds e2e são arquivos distintos entre si → removíveis em paralelo; mas `reservas.test.ts` recebe
  **duas** mudanças (remover seed + asserção de vagas) — fazer em sequência no mesmo passo, não paralelo.
- `eventos.md` e `STATE.md` são arquivos distintos → paralelos entre si e com o código.

Na prática (Medium), a sequência linear Fluxo A → Fluxo B → e2e/docs é segura e simples; a
paralelização acima é oportunidade, não exigência.


## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar:

- **Referência órfã esquecida.** O risco dominante. O grep de `[Rr]eservationsOpen|reservations_open`
  deve voltar **vazio** em `backend/` e `frontend/src/` (e só docs históricos/archive remanescentes)
  ao fim. Um `go build ./...` + `svelte-check` limpos são o sensor. Verificar que nenhum outro arquivo
  além dos listados referencia o campo (a varredura inicial cobriu `.go/.ts/.svelte`).
- **Comentários de `reserva_service.go` (911, 1005).** Explicam "reservationsOpen NÃO gateia edição
  (decisão 7)". Ao remover o flag, decidir: o comentário vira sobre o gate de **capacidade** em edição
  (que continua valendo a mesma lógica) ou some. Não deixar comentário apontando para conceito
  inexistente.
- **Formatação fracionária e locale — RESOLVIDO (goddess, 2026-06-16).** Convenção canadense: **ponto**
  como separador decimal (`87.5`). `Number.isInteger(v) ? String(v) : v.toFixed(1)`. Sem vírgula.
- **Semântica de "esgotada" com negativo — RESOLVIDO (goddess, 2026-06-16).** `remaining ≤ 0` aplica o
  estado "esgotada" **e exibe o valor real, inclusive negativo** (`-3` aparece). Overbooking é
  informação útil ao Reservador, não é escondido.
- **e2e seed órfão inócuo vs. limpeza.** Deixar `reservationsOpen` nos seeds e2e seria tecnicamente
  inócuo (Firestore aceita campo extra), mas o Delta pede remoção por higiene. Risco baixo; só não
  esquecer algum dos 10 arquivos (sensor: grep vazio em `frontend/e2e/`).
- **Coverage backend.** Remover `TestIntegration_Reserva_Gate_ReservationsClosed` reduz um teste, mas
  ele cobria código que deixa de existir — não há perda de cobertura real. O gate de capacidade
  permanece testado por `TestIntegration_Reserva_Gate_CapacidadeEsgotada`.
- **Jornada EVT-008/012/013.** Ao marcar EVT-011/014 como descartados, garantir que os cross-refs em
  EVT-012/013 (que mencionam "exceto quando forçado pelo caixa") e EVT-008 ("não existe estado fechado
  separado") continuam coerentes — EVT-008 já antecipa o modelo derivado.


## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente (remoção dentro do pacote `almoco`; componente em `lib/components/`)
- [x] Contrato de API definido antes de qualquer código (sem rota nova; só remoção de campo e de um 409)
- [x] Mudança de Firestore identificada (remoção de campo, sem index, sem rules, sem migração)
- [x] Auth + checagem de role antes de I/O incluídas no plano (inalteradas — membro `roles.almoco`)
- [x] Mutação com audit usa batch/transaction (inalterado — `CreateReserva` já é transacional; nada novo)
- [x] CORS considerado (sem mudança de origin)
- [x] Plano de teste cobre service (sem emulator) + integration (gate de capacidade permanece) + componente Vitest
- [x] Smoke e2e decidido explicitamente (aplica leve: regressão + asserção de vagas; sem arquivo/role novo)
- [x] Nenhum passo modifica vários arquivos não relacionados (blocos coerentes por dependência de compilação)
- [x] Oportunidades de paralelização e file locks declarados (`reservas.test.ts` recebe 2 mudanças sequenciais)
- [x] Frontend: sem `goto` reativo novo; componente é subscribe-free read-only; ordem do logout não afetada
- [x] pt-BR em mensagens (o 409 removido era pt-BR; rótulos do componente "Carne"/"Vegana"/"esgotada" em pt-BR)
