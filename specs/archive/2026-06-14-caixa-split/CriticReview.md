# Critic Review: caixa-split

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica (ancorada no código).
> Round 2 = fresh-eyes adversarial por agente independente (zero contexto).

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco achou **0 blockers** e **2 warnings materiais** (+ 1 de convenção) que a Round 1 perdeu. Todos aplicados. Verificação de paths/símbolos/signatures/fidelidade ao AD-029 passou limpa — o spec é pequeno e bem ancorado.

### Round 2 Blockers (aplicados)

Nenhum. `p SplitReservaPayload` é o param do método (`split_service.go:99`); `orig` (L134), `now` (L277) e `p` em escopo na linha-alvo L386. JSON tag `checkInNova` consistente entre Go/TS/wire. `satisfies` em `dividir/+page.svelte:259` não quebra (campo opcional). Handler decodifica sem mudança. RunTransaction + 2 audits intactos (AD-002). AD-029 citado com fidelidade (oferecia exatamente `checkInNova bool` vs check-in separado).

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| B1 | **Passo de doc faltante.** `reservas.md:142` diz que o fluxo de divisão pelo caixa está "(ainda não construída)"; J14 + premissa P03 (`journeys-caixa-feijoada.yaml`) tratam-no como `feature_necessaria`/deferred. Esta mordida o constrói → docs ficam stale. O Architect não tinha nenhuma linha de doc em "Arquivos a modificar". | `tasks.md` Passo 8 (novo); `Architect.md` "Arquivos a modificar" (2 linhas de doc) + Riscos |
| B2 | **Flakiness pré-existente herdada.** `divisao.test.ts:188` tem falha pré-existente conhecida (STATE.md:465). O Passo 7 copia o arquivo wholesale (mesmo seed/qty-input/`toHaveCount(2)`) e pode nascer vermelho pela mesma root cause. | `tasks.md` Passo 7 (nota "Risco herdado" + Anti-Loop); `Architect.md` Riscos |

### Round 2 Notes reconhecidas mas não aplicadas

- **Prefixo de ID de regra (`BR-RSV-026` vs canônico `BR-ALM-RSV-026`).** Round 2 sugeriu usar o ID canônico longo nos comentários novos. **Não aplicado ao código** — o idioma estabelecido neste pacote usa o formato curto (`split_service.go:341,386` já grava `BR-RSV-026`; `reserva_types.go` usa `RSV-011/012`, `PRD-008`). "Write code that reads like surrounding code": forçar o ID longo divergiria do arquivo. Os IDs canônicos longos ficam só nas edições de doc do Passo 8. Decisão registrada no Passo 8 de `tasks.md`.
- **`BR-ALM-RSV-026` duplicado em `reservas.md`** (L144 split estrutural; outra ocorrência em restauração de product-item). Bug de doc pré-existente, não causado por esta feature. Fora de escopo.

### Round 2 Riscos residuais (não verificáveis offline)

- Smoke `caixa-split.test.ts` não foi executado (sem emulador/`vite build` no harden). Todos os símbolos/labels referenciados existem estaticamente; a confirmação real (`onSnapshot` pós-mutação refletindo as 2 linhas, redirect para `/almoco/caixa`) acontece no `just e2e` do `sdd-codificador`. Item 18/29/31 do checklist de harden cobre o restante.
- A coerção `<input type=number>` → `number` na `/dividir` é o padrão atual (`valueAsNumber`), não introduzida por esta mordida — sem regressão esperada (AD-023/L-001).

---

## Round 1 (autocrítica) — findings

Round 1 leu os 6 arquivos de código tocados pelo spec (`reserva_types.go`, `split_service.go`, `split_integration_test.go`, `api.ts`, `dividir/+page.svelte`, `caixa/+page.svelte`) + `divisao.test.ts` para ancorar a crítica. Verdito: **plano sólido, pequeno, bem ancorado**; sem blockers; refinamentos de robustez de teste, precisão de smoke e resolução de um risco aberto.

### Round 1 Blockers (aplicados)

Nenhum. Nenhuma falha de compilação ou de verificação. As dependências entre passos e os pontos de inserção batem com o código real.

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| W1 | Assert de timestamp distinto via `!=` é frágil (pode flakar se coincidirem). Trocar por `Nova.CheckedInAt.After(*Original.CheckedInAt)` + semear `checkedInAt` da original no passado (`-1h`). | `tasks.md` Passo 3 |
| W2 | `clearAllEventos`/`seedEvento`/`seedReserva` são helpers **locais por arquivo**, não imports compartilhados. O Architect dizia "helpers já existentes em caixa.test.ts" (induz a importar e falhar). | `tasks.md` Passo 7; `Architect.md` Riscos |
| W3 | Smoke deve usar a aria-label exata `"Dividir reserva"` (Passo 6), não `"Dividir"` (botão da tela de reservas) — evita acoplamento/ambiguidade de locator. Display name da reserva semeada deve ser explícito (`"Split Caixa E2E"`) e bater com as asserções. | `tasks.md` Passo 7 |

### Round 1 Notes (aplicadas / decididas)

- **Risco aberto do Architect resolvido:** `$page.url.searchParams` em adapter-static é seguro — precedente funcional em `login/+page.svelte:26` (mesmo padrão top-level, build passa). Atualizado em `Architect.md` Riscos para evitar over-engineering pelo coder.
- **Cancel / "← Reservas" / redirect de not-found** continuam indo para `/reservas` mesmo com `?de=caixa` (🟢). Fora do escopo do Analyst (só o redirect de **sucesso** muda). Registrado como risco residual conhecido em `Architect.md`; não implementar agora (blast radius mínimo).

### Round 1 — Suposições verificadas verdadeiras

- Linha-alvo `CheckedInAt: orig.CheckedInAt` é L386 com comentário BR-RSV-026; `now`/`p`/`orig` em escopo.
- Testes existentes em L216/L257; nomes novos (`..._CheckInNova_OriginalNull`/`..._OriginalCheckedIn`) não colidem; padrão de truncamento a µs em L294.
- `api.ts:111` interface `SplitReservaPayload` só com `left`/`right`; `splitReserva` em :386; goto pós-sucesso em :263.
- `caixa/+page.svelte`: `goto` importado (L3), `emAndamento` (L69), `.acoes-grupo`/`.btn-icone` (L811/L1323), `evento` é `$state<Evento|null>` (uso de `evento!` já presente, L159).
- Smoke alcançável: caixa seleciona "próximo evento" (date≥hoje, asc); seed +7 + `clearAllEventos` torna determinístico (L-003).
