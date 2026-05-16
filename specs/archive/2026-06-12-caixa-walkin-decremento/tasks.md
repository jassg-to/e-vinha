# Tasks: Caixa — ajuste automático das vagas de walk-in

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.
>
> ⚠️ **Cluster de compilação:** os Passos 1–8 mudam o tipo das pools (`*int`→`*float64`) e quebram a
> compilação do pacote até estarem todos feitos. Rodar `go build ./... && go vet ./...` só ao **fim** do
> Passo 8; só então `go test`. Checkpoints intermediários vermelhos são esperados.

### Camada: Backend — tipos e migração de tipo
- [x] Passo 1: `types.go` — `Evento`: os 3 campos `TradicionalWalkinRemaining`/`SimplesWalkinRemaining`/`VeganWalkinRemaining` de `*int` → `*float64`. Atualizar comentário (agora fracionário, peso 0.5 do infantil; pode ir negativo via ajuste do caixa — BR-ALM-EVT-019).
- [x] Passo 2: `service.go` — adicionar `toFloat64Ptr(v interface{}) *float64` (trata **só `float64`**; nil se ausente/null — dados antigos descartados, sem migração, então sem branch de `int64`); `snapToEvento` lê os 3 pools via `toFloat64Ptr`; **remover** `toIntPtr` (código morto após a migração).
- [x] Passo 3: `pools_service.go` — `UpdatePoolsPayload`: 3 campos `*int` → `*float64`. O **literal de slice da validação** muda junto: `for _, v := range []*int{...}` → `[]*float64{...}` (linha ~35); a checagem `*v < 0` permanece (a cozinha segue não podendo setar negativo). Atribuição direta `ev.* = p.*` volta a compilar (ambos `*float64`).

### Camada: Backend — ajuste de pool nas transações de reserva
- [x] Passo 4: `reserva_service.go` — numa única edição:
  - `dineInWeightByType(items []ReservaItem) (trad, simp, veg float64)` — `Σ quantidade × peso(categoria)` só sobre itens `isDineIn`, agrupado por tipo (`tradicional`/`simples`/`vegana`).
  - `walkinPoolUpdates(ev *Evento, oldItems, newItems []ReservaItem) []firestore.Update` — para cada tipo com `ev.pool != nil`, emite `{Path, Value: *ev.pool − (novoPeso − velhoPeso)}`; tipo nil omitido.
  - Fio: `CreateReserva` append `walkinPoolUpdates(ev, nil, reserva.Items)`; `UpdateReserva` append `walkinPoolUpdates(ev, old.Items, newItems)`; `DeleteReserva` append `walkinPoolUpdates(ev, reserva.Items, nil)` — em cada caso ao slice `[]firestore.Update` já passado a `tx.Update(eventoRef, ...)`.

### Camada: Backend tests — migração (acompanham o cluster)
- [x] Passo 5: `service_test.go` — adicionar `floatPtr(n float64) *float64` (manter `intPtr` — preços seguem `*int`).
- [x] Passo 6: `pools_service_test.go` — payloads `intPtr`→`floatPtr`; asserções de pool em `float64`.
- [x] Passo 7: `pools_integration_test.go` — `UpdatePoolsPayload` com `floatPtr`; asserções `*X != 30` → comparar `float64`.
- [x] Passo 8: `pools_handler_test.go` — payload/asserções de `UpdatePoolsPayload` em `float64`. **Checkpoint:** `go build ./... && go vet ./...` limpos.

### Camada: Backend tests — novos
- [x] Passo 9: `walkin_pool_test.go` (sem emulador) — `dineInWeightByType`: takeout excluído, infantil 0.5, por tipo, vazio = 0; `walkinPoolUpdates`: delta correto, pool nil omitida, resultado negativo permitido.
- [x] Passo 10: `reserva_walkin_integration_test.go` (emulador) — cenários: (a) criar dine-in em modo dia decrementa pool por tipo (adulto 1, infantil 0.5); (b) criar na véspera (pools nil) → pools seguem nil; (c) add item dine-in decrementa pelo delta; (d) remover item incrementa; (e) trocar tipo move duas pools; (f) cancelar restaura; (g) takeout-only não mexe; (h) decremento abaixo de zero persiste negativo; (i) pool + audit na mesma tx; (j) `SplitReserva` conserva a pool; (k) `force` sobre capacidade esgotada → pool ainda se move (negativa); (l) capacidade barra sem `force` → transação aborta → pool inalterada. **Checkpoint:** `just test` (emulador) verde. _(k+l adicionados 2026-06-12 fechando o gap do EvalReport — PARTIAL PASS → cobertura completa.)_

### Camada: Frontend
- [x] Passo 11: `caixa/+page.svelte` — os 3 `<span class="pool-chip">` (linhas ~547-549) ganham sinal visual de overbooking (`< 0`) e fechado (`=== 0`), espelhando o *comportamento* da cozinha (não as classes). ⚠️ O CSS é escopado por arquivo no Svelte — **não dá para reusar** `.pool-card--over`/`.pool-card--fechado` da cozinha (estrutura `.pool-card` ≠ `.pool-chip`). Criar classes **novas** no caixa (ex.: `.pool-chip--over`/`.pool-chip--fechado`) + diretivas `class:` inline com a condição por campo (`evento.tradicionalWalkinRemaining < 0` / `=== 0`, idem simples/vegana). Fracionário renderiza direto via interpolação `{evento.…}` — sem `.toFixed`/formatação inteira. Sem mudança de listener/dado. **Checkpoint:** `npm run lint && npm run check` limpos.

- [x] Passo 11b: `cozinha/+page.svelte` — `atualizarPool` (linha ~143): trocar `const atual = ...; if (atual + delta < 0) return; ... { [campo]: atual + delta }` por snap ao próximo inteiro com piso em zero: `const alvo = delta > 0 ? Math.floor(atual) + 1 : Math.ceil(atual) - 1; const novo = Math.max(0, alvo); if (novo === atual) return;` e enviar `{ [campo]: novo }`. Atualizar o comentário das linhas 147-148 (premissa "cozinha nunca produz negativo" não vale mais — o caixa pode; o snap normaliza). Resolve R1-W1. **Checkpoint:** `npm run lint && npm run check` limpos.

### Camada: Docs
- [x] Passo 12: `docs/business-rules/almoco-fraterno/eventos.md` — reescrever BR-ALM-EVT-018 e BR-ALM-EVT-019 conforme Delta.md; nota de cross-ref em `reservas.md` (RSV-024/025 add/remove item e RSV-017 cancelamento) apontando para o ajuste de pool em modo dia.
- [x] Passo 13: `specs/STATE.md` — registrar **AD-032** (mudança de prato dine-in no caixa em modo dia ajusta as pools na mesma tx; migração `*int`→`*float64` pelo peso 0.5 do infantil; pool não bloqueia, vai negativo — EVT-019; stepper da cozinha salta pro próximo inteiro + piso em zero; conversão de tipo sem migração — descarte total dos dados); atualizar "Próxima entrada disponível" para AD-033.

### Camada: Cutover — descarte de dados (sem migração)
- [x] Passo 14 _(executado 2026-06-12 a pedido da dona; `--project test` confirmado → `test-evinha` via `.firebaserc`)_: **Descartar os eventos existentes no `test`** (conversão `int`→`double` não migra; ver Architect §Firestore). Rodar, **só após o deploy do backend no `test`**:
  - `firebase firestore:delete eventos --recursive --force --project test`
  - ⚠️ **NUNCA** rodar contra `prod`/`evinha-6fc89` — almoço nunca foi a prod; não há o que limpar lá. Conferir o alias antes (`--project test` resolve para `test-evinha` via `.firebaserc`).
  - O emulador local é efêmero: reiniciar `just emulators` já zera; nenhum comando necessário ali.
  - **Validação:** após o delete, abrir a tela de cozinha/caixa no `test` e confirmar que não há eventos órfãos com pool `null` herdada do tipo antigo; criar um evento novo e abrir o dia para checar o ciclo limpo.
