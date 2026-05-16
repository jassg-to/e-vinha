# Tasks: almoco-bugs (G2)

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md. Frontend-only — sem Firestore/backend.

### Camada: Componente compartilhado (bug 6)
- [x] Passo 1: Em `frontend/src/lib/components/ReservaItemsEditor.svelte`, reordenar o `<select>` de tipo para `tradicional, simples, vegana` e fazer `addItem` semear `type: "simples"`. Done: ordem das `<option>` correta e novo prato adicionado nasce `simples`.

### Camada: Caixa (bugs 5 e 6 — mesmo arquivo, sequencial)
- [x] Passo 2: Em `frontend/src/routes/(app)/almoco/caixa/+page.svelte`, `ITEM_PADRAO.type = "simples"` (bug 6). Done: edição/add no Caixa default `simples`.
- [x] Passo 3: No mesmo arquivo (bug 5), walk-in nasce sem pratos: `SEED_WALKIN_VAZIO.items = []`, `wiItems = []`, `resetWalkIn` → `[]`; desabilitar "Adicionar" enquanto `wiItems.length === 0 && wiProductItems.length === 0`. Done: linha de novo pedido começa "Sem itens" e "Adicionar" só habilita com ≥1 prato/produto e nome preenchido.

### Camada: Nova reserva (bug 6)
- [x] Passo 4: Em `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/novo/+page.svelte`, seed inicial de `items` passa a `type: "simples"` (mantém 1 prato). Done: form de nova reserva abre com prato `simples`.

### Camada: Reservas listagem (bugs 1 e 3 — mesmo arquivo, sequencial)
- [x] Passo 5: Em `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` (bug 1), após `onCancelar` bem-sucedido, refetch `api.listEventos()` e reatribuir `eventoAtual` pelo `id`, atualizando os totais do topo; erro de refetch → snackbar, sem reverter a remoção da lista. Done: cancelar uma reserva atualiza os chips Carne/Vegana sem reload.
- [x] Passo 6: No mesmo arquivo (bug 3), exibir `r.contact` (quando houver) como elemento irmão do botão de navegação; link WhatsApp via `waMeUrl`, fallback texto — espelhando o padrão do Caixa. Done: linhas com contato mostram telefone clicável (ou texto se não conversível); sem `<a>` aninhado em `<button>`.

### Camada: Folha de takeout (bug 2 — lib antes da página)
- [x] Passo 7: Em `frontend/src/lib/folhaTakeout.ts`, adicionar `contact: string` a `FolhaReserva` e `LinhaFolha`; `linhasFolha` mapeia `contact`. Done: tipo compila e linha derivada carrega telefone.
- [x] Passo 8: Em `frontend/src/routes/(print)/almoco/folha-takeout/+page.svelte`, adicionar coluna "Telefone" (texto simples, sem link) ao `<thead>`, às linhas de dados e às linhas em branco. Done: folha exibe/imprime telefone por pedido.

### Camada: Fundo de Caixa (bug 4)
- [x] Passo 9: Em `frontend/src/lib/components/FundoCaixaPanel.svelte`, trocar todos os `--md-sys-color-*` (e fallbacks hex claros) pelos `--m3c-*` equivalentes (mapeamento em Architect.md §Riscos); remover cores de fundo/texto fixas. Done: painel legível no tema escuro e claro; nenhuma var `--md-sys-color-*` remanescente.

### Camada: Divisão (bug 7)
- [x] Passo 10: Em `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/dividir/+page.svelte`, botão "← Reservas" do cabeçalho e "Cancelar" respeitam `deCaixa` (destino + rótulo): Caixa quando `?de=caixa`, Reservas caso contrário. Done: voltar/cancelar retorna à origem; sucesso já respeitava.

### Camada: Frontend tests (Vitest)
- [x] Passo 11: Em `frontend/src/lib/folhaTakeout.test.ts`, cobrir telefone presente na linha derivada por `linhasFolha`. Done: teste passa.
- [x] Passo 12: Cobrir (Vitest) default `simples` e ordem dos tipos do `ReservaItemsEditor` onde houver superfície pura testável; caso a superfície seja só markup, anotar verificação manual. Done: teste passa ou justificativa registrada.

### Camada: Smoke e2e (Playwright)
- [x] Passo 13: Estender `frontend/e2e/reservas.test.ts` — cancelar uma reserva e assertar que o chip Carne/Vegana do topo reflete a liberação sem reload (isolar evento conforme L-003). Done: smoke verde.
- [x] Passo 14: Estender `frontend/e2e/divisao.test.ts` — vindo do Caixa (`?de=caixa`), Voltar/Cancelar retorna ao Caixa; sem o param, retorna a Reservas. Done: smoke verde.

### Camada: Documentação / fechamento
- [x] Passo 15: Criar `.claude/anti-patterns/css-theming.md` registrando a armadilha do bug 4 (`--md-sys-color-*` + fallback hex claro ignora tema; usar `--m3c-*`; respeitar tema do usuário), com referência ao incidente (G2, 2026-06-16). Done: arquivo no formato ❌/✅/Por quê.
- [x] Passo 16: Atualizar `specs/STATE.md` — fechamento da mordida G2 (entrada no mapa de mordidas + Quick Task com referência ao anti-pattern `css-theming.md`; "Estado em 2026-06-16" inclui almoco-bugs); remover G2 do `specs/ROADMAP.md` (linha da tabela + seção + nota de sequência). Done: STATE registra o fechamento, ROADMAP não menciona mais G2, Almoço de operação 100% fechado. Liberado pelo EvalReport.md PASS (2026-06-16).

### Verificação final (proporcional ao escopo)
- [x] Passo 17: `cd frontend && npm run lint && npm run check`; rodar Vitest e os smokes tocados. Resultado: lint ✓, check 0 erros, build ✓, Vitest 284/284 ✓, e2e completo 46/46 ✓.
