# Tasks: Fundo de Caixa — Acordeon + Inclusão do fundo inicial no final

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.

### Camada: Firestore (rules / indexes)
- _(nenhum — sem coleção/index/rule nova; campo bool no doc `eventos/{id}` já legível, AD-030)_

### Camada: Backend (types/service/handler)
- [x] Passo 1: `types.go` — adicionar `FundoFinalIncluiInicial bool` (tag `json:"fundoFinalIncluiInicial"`) em `Evento`, com comentário "ausente ⇒ false = não inclui (default)". `UpdateEventoPayload` não muda. Done: `go build ./...` ok.
- [x] Passo 2: `service.go` — `eventoData` emite `"fundoFinalIncluiInicial": e.FundoFinalIncluiInicial`; `snapToEvento` parseia o campo via coerção bool (espelha `reservationsOpen`, ausente→false). Done: round-trip preserva o campo.
- [x] Passo 3: `fundo_caixa_service.go` — `FundoCaixaPayload` ganha `FundoFinalIncluiInicial *bool`; guard de "≥1 campo" passa a exigir os **três** nil para 400; na transação aplicar `if p.FundoFinalIncluiInicial != nil { ev.FundoFinalIncluiInicial = *p.FundoFinalIncluiInicial }`. Audit inalterado. `handler.go` não muda. Done: `go vet ./...` ok.

### Camada: Backend tests
- [x] Passo 4: `fundo_caixa_service_test.go` — caso "payload só com a flag é válido" (não 400); ajustar o caso de guard 400 para exigir os três campos nil. Sem emulator (cliente nil). Done: `go test ./internal/almoco/...` ok.
- [x] Passo 5: `fundo_caixa_integration_test.go` — sob emulador: PATCH só-da-flag grava → GET = mesmo valor; `UpdateEvento` de preço **preserva** a flag (R2/R-F); evento sem o campo lê `false`. Done: integration `--- PASS` (não SKIP).

### Camada: Frontend (tipos/realtime/lógica)
- [x] Passo 6: `types.ts` — `fundoFinalIncluiInicial: boolean` em `Evento`. Done: `npm run check` ok.
- [x] Passo 7: `api.ts` — `FundoCaixaPayload` ganha `fundoFinalIncluiInicial?: boolean`. Método inalterado. (paralelo a 8)
- [x] Passo 8: `realtime/evento.ts` — `normalizeEvento` adiciona `fundoFinalIncluiInicial: Boolean(data.fundoFinalIncluiInicial)`. (paralelo a 7)
- [x] Passo 9: `fundoCaixa.ts` — `calcularDiferenca` recebe `incluiInicial: boolean` (obrigatório); ramo `false`: `esperado = totalConta(final)`, `completo = final != null`; ramo `true`: comportamento atual.

### Camada: Frontend tests
- [x] Passo 10: `fundoCaixa.test.ts` — casos dos dois modos da flag + tabela-verdade de `completo` (não-inclui disponível só com final; inclui exige ambos; ausente=não inclui). Atualizar casos existentes para a nova assinatura. Done: `vitest` verde.

### Camada: Frontend (componente)
- [x] Passo 11: `FundoCaixaPanel.svelte` — (a) acordeon `$state` expandido default + cabeçalho-botão `aria-expanded`, sem perder draft ao recolher; (b) checkbox "o fundo final inclui o fundo inicial" com save imediato via `api.updateFundoCaixa` + reverte em erro (display de `evento`); (c) passar `incluiInicial: evento?.fundoFinalIncluiInicial ?? false` a `calcularDiferenca`; (d) rótulos condicionais ("Variação física (final − inicial)" vs "Fundo final") e mensagem de parcial por modo. Done: `lint`+`check`+`build` ok.

### Camada: Smoke e2e (Playwright)
- [x] Passo 12: `frontend/e2e/fundo-caixa.test.ts` — estender: contar final → Diferença = `final − Σ dinheiro` (default); marcar a flag → recalc para `(final − inicial) − Σ dinheiro` sem reload; reload → flag persiste + fórmula mantém; assert leve do acordeon (recolhe/expande). Reusa seed existente. Done: e2e `2/2 PASS`.

### Camada: Docs / business rules / STATE
- [x] Passo 13: `docs/business-rules/almoco-fraterno/caixa.md` — modificar **BR-ALM-CXA-015** (fórmula condicional à flag) + adicionar **BR-ALM-CXA-018** (flag `fundoFinalIncluiInicial`, default não inclui; quando não inclui só o final é exigido).
- [x] Passo 14: `specs/STATE.md` — registrar **AD-035** (flag de inclusão do fundo inicial + acordeon do painel) e atualizar a linha "Próxima entrada disponível".
