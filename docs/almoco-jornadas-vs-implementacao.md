# Almoço Fraterno — Jornadas × Implementação

> Relatório de conferência, **2026-06-15**. Compara as regras de negócio (jornadas, fonte da verdade
> em `docs/business-rules/almoco-fraterno/`) com o que foi de fato entregue ao longo das mordidas de
> implementação (`specs/archive/2026-05-30-almoco-evento` … `2026-06-15-fundo-caixa`).
>
> **Objetivo:** identificar o que foi discutido e ficou de fora — não propor mudanças. Nada de código
> foi alterado. Divergências intencionais conhecidas (ex.: `takeout-completo` ASCII, full-array PATCH)
> não são tratadas como problema.
>
> **Método:** cada BR dos quatro arquivos de jornada foi cruzado com o backend
> (`backend/internal/almoco/`) e o frontend (`frontend/src/routes/(app)/almoco/`,
> `(print)/almoco/`, e componentes em `frontend/src/lib/`).

---

## Veredito em uma linha

A cobertura é **alta e fiel**. De ~70 BRs, encontrei **2 lacunas reais** e um punhado de pontos
menores a confirmar. As duas lacunas têm origem rastreável nas discussões de mordida — uma foi
**adiada explicitamente** e nunca retomada; a outra é um **flag meio-cabeado** (gate existe no
backend, mas não há como acioná-lo).

---

## Cobertura por domínio

| Domínio | BRs | Situação |
|---|---|---|
| Eventos (`BR-ALM-EVT`) | 001–028 | ✅ exceto **EVT-011** e **EVT-020** (ver abaixo) |
| Produtos (`BR-ALM-PRD`) | 001–011 | ✅ completo (`ProdutosManager`, gates de `remaining`, snapshots PRD-008) |
| Reservas (`BR-ALM-RSV`) | 001–026 | ✅ completo (capacidade `float64`, `force`, divisão, pagamentos, check-in, cancelamento, E.164) |
| Caixa/Operação (`BR-ALM-CXA`) | 001–017 | ✅ completo (realtime, tabela 3 modos, cozinha véspera/dia, folha takeout, fundo de caixa) |

---

## Lacuna 1 — Fechar reservas manualmente (`reservationsOpen = false`) não tem superfície

**Jornada.** `BR-ALM-EVT-011`: *"Coordenadores PODEM fechar reservas manualmente definindo
`reservations_open = false` a qualquer momento."* E `BR-ALM-EVT-014`: o formulário público rejeita
quando fechado; o caixa pode ignorar com aviso.

**O que existe.**
- O gate de criação **está** no backend: [reserva_service.go:797](../backend/internal/almoco/reserva_service.go#L797) rejeita `POST` com 409 se `!force && !ev.ReservationsOpen` (decisão 7 da mordida `reservas-base` — `reservationsOpen` gateia só criação, não edição).
- `reservationsOpen` nasce `true` na criação ([service.go:188](../backend/internal/almoco/service.go#L188)).
- O fluxo do Reservador/Caixa já trata 409 oferecendo override (`force`), então a parte "caixa ignora o bloqueio" funcionaria.

**O que falta.** Não há **nenhuma forma de tornar `reservationsOpen` falso depois da criação:**
- `UpdateEventoPayload` **não inclui** o campo — [types.go:93-101](../backend/internal/almoco/types.go#L93-L101). O `PATCH /eventos/{id}` não consegue alterá-lo.
- Nenhuma tela referencia `reservationsOpen` (busca em `frontend/src/routes` retorna só `types.ts`/`realtime/evento.ts`). A tela de edição de evento [eventos/[id]/+page.svelte](../frontend/src/routes/(app)/almoco/eventos/[id]/+page.svelte) não tem toggle.

**Consequência.** Como o flag é sempre `true` e imutável, o gate do backend é, na prática, código
inalcançável, e **EVT-011 não está entregue**. O coordenador não consegue encerrar reservas.

**Onde foi discutido.** A mordida `reservas-base` debateu longamente o *comportamento* do gate
(`Architect.md` decisão 7, "ponto mais ambíguo da mordida"), mas a discussão girou em torno de
*se o gate trava edição* — a **superfície do coordenador para virar o flag** não foi designada a
nenhuma mordida e nunca apareceu.

> **Decisão (2026-06-15).** Não queremos a flag — fechamento deve ser **derivado das contagens**, não
> guardado (evita inconsistência). O fechamento por esgotamento já é derivado (`remaining == 0`,
> EVT-008); fica só isso. `reservationsOpen` e o gate órfão serão **removidos**; EVT-011/014 serão
> reconciliados na jornada. Trabalho rastreado no item **G1 `reservas-fechamento`** do
> [ROADMAP](../specs/ROADMAP.md), antes dos demais pendentes; detalhes a decidir ao pegar.
>
> Nota de UX (mesmo item): a tela de reservas não mostra vagas restantes — o Reservador só descobre o
> esgotamento via 409 no envio. Surfacer `meatRemaining`/`veganRemaining` ali cabe no escopo.

---

## Lacuna 2 — Cozinha editar `veganRemaining`/disponibilidades diretamente (adiada e não retomada)

**Jornada.** `BR-ALM-EVT-020` (revisada 2026-06-10): *"A cozinha PODE editar `vegan_remaining`
diretamente, do mesmo jeito que edita as disponibilidades das outras modalidades."* A regra anterior
proibia isso e foi **retratada pela dona do domínio** como erro de spec.

**O que existe.** A tela da cozinha [cozinha/+page.svelte](../frontend/src/routes/(app)/almoco/cozinha/+page.svelte)
edita apenas as **três pools de walk-in** (`tradicional/simples/veganWalkinRemaining`) via
`PATCH /pools`. `meatRemaining`/`veganRemaining` continuam sendo atualizados só transacionalmente
pelas reservas — não há superfície de edição direta.

**O que falta.** Nenhum caminho de escrita permite à cozinha ajustar `veganRemaining` (ou
`meatRemaining`) diretamente. `UpdatePools` só toca pools de walk-in.

**Onde foi discutido.** Adiamento **explícito e documentado** na mordida `cozinha-walkin`:
- `Analyst.md`: *"A edição direta de `veganRemaining` pela cozinha é permitida pela BR-ALM-EVT-020
  … Sem superfície nesta mordida; o caminho de escrita cobre só os três pools."*
- `Delta.md`: *"superfície fica para mordida futura."*
- `EvalReport.md` registrou como "NO EXTRAS": *"sem surface de edição de `veganRemaining`"*.

Ou seja: a permissão foi reconhecida, a superfície foi conscientemente postergada — e **nenhuma
mordida posterior a retomou**. É a "mordida futura" que ainda não aconteceu.

> **Decisão (2026-06-15).** Deixar **como está** por ora. A implementação atual (pools de walk-in
> separadas) é funcional; havia a dúvida de UX se não seria melhor mesclar com as reservas a chegar,
> mas isso aguarda **feedback dos usuários** antes de mexer. Sem ação.

---

## Pontos menores — decididos (2026-06-15)

1. **Override de "reservas encerradas" no caixa (`BR-ALM-EVT-014`).** O fluxo Reservador/Caixa trata
   409 oferecendo `force` com a mensagem do backend, o que cobriria o "aviso + override". Como o flag
   nunca fica `false` (Lacuna 1), o caminho é hoje inacessível. **Decisão:** dobrado no item **G1** do
   ROADMAP — some junto com o flag (não é caminho separado).

2. **`reservationsOpen` não é editável — é intencional?** **Decisão: sim, intencional — a flag será
   removida.** Não queremos um estado guardado que pode ser derivado das contagens. EVT-011/EVT-014
   serão marcados como descartados (ou reescritos para o modelo derivado) na jornada, e o gate
   `!ev.ReservationsOpen` no backend será removido como código morto. Executado dentro do item **G1**.

3. **Re-entrar em modo véspera (`BR-ALM-EVT-016`).** `UpdatePools` aceita `0` e positivos mas não
   volta a `null` ([pools_service.go:37-41](../backend/internal/almoco/pools_service.go#L37-L41)) —
   a transição véspera→dia é de mão única (não há "desfazer abertura do dia"). **Decisão: aceitar o
   risco.** Se a cozinha abrir o dia por engano, hoje não há reversão; aceito por ora.

---

## O que está sólido (amostra do que foi conferido e bate)

- **Proximidade de 15 dias** (EVT-001) via janela `±14d` inclusiva em transação, criação e edição
  ([service.go:64-74](../backend/internal/almoco/service.go#L64-L74), [service.go:339-351](../backend/internal/almoco/service.go#L339-L351)).
- **Cópia uniforme de preços/capacidades/bebidas** do evento mais recente (EVT-003/005/006).
- **Capacidade `float64` com peso 0.5 do infantil** (EVT-009, RSV-006) em todos os caminhos.
- **Pools de walk-in ajustadas pelo delta dine-in** na mesma transação, indo a negativo em
  overbooking (EVT-018/019), com chips de aviso no caixa e card de overbooking na cozinha.
- **Venda a descoberto** de produto com piso em 0 e reembolso aditivo no cancelamento (RSV-008/017/026).
- **Divisão** com conservação por item/produto/extra/pagamento-por-método, efetividade RSV-020,
  e a dualidade `checkInNova` (RSV-022 caixa × RSV-026 estrutural) — backend e tela de duas colunas.
- **Fundo de caixa** completo: 10 denominações CAD, total, Diferença reativa via `onSnapshot`,
  indicador confere/atenção e estado "não contado" ≠ zero (CXA-012..017,
  [FundoCaixaPanel.svelte](../frontend/src/lib/components/FundoCaixaPanel.svelte)).
- **Folha de takeout** standalone com totais de marmita, 5 linhas em branco e print sem AppBar
  (CXA-007..011).
- **Auditoria na mesma transação** em toda mutação (AD-002), conferida em todos os services.

---

## Resumo acionável — decidido (2026-06-15)

| # | Item | BR | Decisão |
|---|---|---|---|
| 1 | Sem superfície para fechar reservas | EVT-011/014 | **Remover a flag**, derivar das contagens → item **G1** no [ROADMAP](../specs/ROADMAP.md), antes dos pendentes. Inclui o ex-Menor 1 (override do caixa) e surfacer vagas na tela de reservas. Detalhes ao pegar. |
| 2 | Cozinha não edita `veganRemaining` direto | EVT-020 | **Deixar como está**, aguardar feedback de UX dos usuários. |
| 3 | Irreversibilidade véspera→dia | EVT-016 | **Aceitar o risco** por ora. |
