# Tasks: Reservas do Almoço — ordenação da lista e Salvar/Descartar no topo da edição

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md. Decisões referenciadas como D1–D9.

Sem camadas Firestore, Backend, Backend tests nem Config/deploy — a feature é só frontend (Architect.md §Abordagem).

### Camada: Preparação da worktree

- [ ] **Passo 0b — Dependências na worktree** (R1-W3). A worktree `../.corkboard-wt/evinha-reservas-ordenacao-salvar` não tem `frontend/node_modules` (não é compartilhado com o checkout principal). Rodar `cd frontend && npm ci` na worktree antes do Passo 1; `mise.toml` da worktree já foi confiado (`mise trust`) na Fase 1. **Done:** `npm run check` executa (mesmo que ainda sem mudanças).

### Camada: Frontend — `$lib` (trilha A: ordenação)

- [ ] Passo 1: Criar `frontend/src/lib/reservasOrdenacao.ts` (D1): `OrdemReservas`, `ORDEM_PADRAO = "atualizacao"`, `ordenarReservas` (comparadores e desempates exatamente como D1; `Date.parse`, nunca comparação de string de `updatedAt`; placeholder via `PLACEHOLDER_IDENTIDADE_AUSENTE`), `lerOrdemSalva`/`salvarOrdem` (chave `"evinha:almoco:reservas:ordem"`, `if (!browser)`, `try/catch`, valor inválido → padrão). **Done:** `npm run check` limpo.
- [ ] Passo 2: Criar `frontend/src/lib/reservasOrdenacao.test.ts`. Casos mínimos: (a) `atualizacao` decrescente; (b) mesmo `updatedAt` → nome A–Z; (c) `"…:05.1Z"` vs `"…:05.12Z"` ordenados pelo instante, não pela string, e um `updatedAt` com 6 e outro com 9 casas de fração (`"…:05.123456Z"`, `"…:05.123456789Z"`) parseiam (R2-N3); (d) `updatedAt` zero do Go e inválido vão para o fim; (e) `nome` com "Álvaro"/"alvaro"/"Bruno" → os dois Álvaro juntos antes de Bruno; (f) placeholder antes de nomes com letra; (g) mesmo nome → `updatedAt` decrescente → `id`; (h) entrada não é mutada; (i) `lerOrdemSalva` sem chave → `"atualizacao"`, com `"nome"` → `"nome"`, com lixo → `"atualizacao"`, com `getItem` lançando → `"atualizacao"`; (j) `salvarOrdem` com `setItem` lançando não propaga. **Done:** `npm run test -- reservasOrdenacao` verde.
- [ ] Passo 3: Em `frontend/src/lib/format.ts`, adicionar `formatDiaMesHoraBR(d: Date): string` → `"dd/MM HH:mm"`, America/Toronto, `hourCycle: "h23"`, via `formatToParts` (D4; espelhar `formatDateTimeBR`). **Done:** `npm run check` limpo.
- [ ] Passo 4: Em `frontend/src/lib/format.test.ts`, casos de `formatDiaMesHoraBR`: instante `2026-11-27T03:30:00Z` → `"26/11 22:30"`; meia-noite de Toronto sai `"00:mm"`, nunca `"24:mm"`; um instante de julho (EDT, UTC−4). **Done:** teste verde.
- [ ] Passo 5: Em `frontend/src/lib/components/ReservaCard.svelte`, prop `mostrarAtualizacao?: boolean` (padrão `false`) e linha `"Atualizada " + formatDiaMesHoraBR(new Date(reserva.updatedAt))` só quando `true` e a data parseia (D4). Criar `frontend/src/lib/components/ReservaCard.test.ts`: sem a prop não há "Atualizada"; com a prop e data válida há "Atualizada dd/MM HH:mm"; com data inválida não há linha nem "Invalid". **Done:** teste verde, `npm run check` limpo.

### Camada: Frontend — rota da lista

- [ ] Passo 6: Em `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` (D2, D3): `let ordem = $state<OrdemReservas>(ORDEM_PADRAO)`; no `onMount`, `ordem = lerOrdemSalva()` antes da carga; `reservas = ordenarReservas(reservasData, ordem)` na carga e em `listReservas()`; `replaceReserva` e o `filter` do cancelamento **inalterados** (não reordenam — Q4); controle "Ordenar:" com os botões "Última atualização" e "Nome (A–Z)" (`aria-pressed`, `role="group"`, `aria-label="Ordenar reservas"`, 44px, CSS de pílula copiado dos filtros do Caixa, só tokens `--m3c-*`) entre a faixa de avisos e a lista, só com lista não vazia; clique → `salvarOrdem`, `ordem = o`, reordena, sem fechar pagamento/cancelamento; `<ReservaCard reserva={r} mostrarAtualizacao={ordem === "atualizacao"} />`. **Done:** `npm run lint && npm run check` limpos.

### Camada: Frontend — `$lib` (trilha B: edição)

- [ ] Passo 7: Criar `frontend/src/lib/components/ConfirmarDescarteDialog.svelte` (D8) sobre `Dialog` do `m3-svelte`: props `open` (bindable), `onconfirmar`, `oncontinuar`; headline "Descartar alterações?"; corpo exatamente como D8; botões "Continuar editando" (`text`) e "Descartar" (`filled`), ambos `type="button"`; sincronização por `onclose` nativo, não por `toggle` (R1-W1): `close` sem ter passado por "Descartar" chama `oncontinuar`; "Descartar" marca a flag antes de `onconfirmar`. **Done:** `npm run check` limpo.
- [ ] Passo 8: Criar `frontend/src/lib/components/ConfirmarDescarteDialog.test.ts`, com stub local de `HTMLDialogElement.prototype.showModal`/`close` (R6): renderiza headline e corpo; clicar "Descartar" chama `onconfirmar` uma vez e não chama `oncontinuar`; clicar "Continuar editando" chama `oncontinuar`; disparar o evento `close` no `<dialog>` sem clicar em nada chama `oncontinuar` (R1-W1); localizar o diálogo por `role="alertdialog"`. Se o `Dialog` não montar no jsdom mesmo com o stub, reduzir a asserções de texto e anotar em `status.json` `errors` (R6). **Done:** teste verde.

- [ ] **Passo 8b — `saidaSemPerguntar` em `frontend/src/lib/reservaDraft.ts` + testes em `reservaDraft.test.ts`** (D7, R1-B1). Função pura `saidaSemPerguntar(url: URL | null, sessao: { estado: string; roles: Record<string, string> }): boolean`, exatamente como D7 (destino `/login`/`/espera`, ou sessão não pronta, ou sem `roles.almoco`). Tipar `sessao` como `Pick<Sessao, "estado" | "roles">` com **`import type { Sessao } from "$lib/stores/sessao"`** — import só de tipo, obrigatório: `sessao.ts` é singleton que liga listeners do Firebase no import (frontend-svelte.md §1), e um import de valor faria o teste de `reservaDraft` puxar Firebase. Casos de teste listados no Architect.md §Arquivos a modificar. **Done:** `npm run test -- reservaDraft` verde.

### Camada: Frontend — rota da edição

- [ ] Passo 9: Em `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/+page.svelte` (D5–D7):
  - `listaHref` constante; `seed = $state<ReservaDraft | null>(null)` semeado no `onMount` com cópia profunda de `items`/`productItems` + `extraCharge` + `pessoaId`; `sujo = $derived(seed !== null && reservaDraftDirty({...}, seed))`.
  - `liberado` (flag), `sair(url)`, `salvar()` (guarda `pessoaId === ""` → snackbar atual; `!sujo` → `sair(listaHref)` sem API; senão `enviar(false)`), `descartar()`; `enviar` troca o `goto(lista)` de sucesso por `sair(listaHref)`. `onSubmit` = `preventDefault` + `salvar()`.
  - `podeSalvar = $derived(...)` (D5) usado nos dois "Salvar".
  - `PageHeader` sem `backHref`/`backLabel`; `children` com "Descartar" (`text`, `disabled={submitting}`, **sempre renderizado**, inclusive com a carga falhada, R2-W1) e "Salvar" (`filled`, `type="button"`, `disabled={!podeSalvar}`, só com `loaded && reserva`).
  - Pé: "Salvar" (`submit`) e "Descartar" (no lugar de "Voltar", chama `descartar()`).
  - `beforeNavigate` exatamente como D7: `saidaSemPerguntar(nav.to?.url ?? null, $sessaoStore)` antes do `cancel()` (R1-B1 — o guard do módulo `goto("/")` ao perder `roles.almoco` não pode ser cancelado), e `willUnload` → só `cancel()`.
  - `import { sessaoStore } from "$lib/stores/sessao"`.
  - `<ConfirmarDescarteDialog bind:open={confirmandoDescarte} onconfirmar={() => sair(destinoPendente ?? listaHref)} oncontinuar={() => { confirmandoDescarte = false; destinoPendente = null; }} />` fora do `<form>`.
  - Confirmar na versão instalada do SvelteKit o comportamento de `cancel()` em `popstate`/`willUnload` (R1); se divergir de D7, parar e reportar.
  **Done:** `npm run lint && npm run check && npm run build` limpos.

### Camada: Smoke e2e (Playwright)

- [ ] Passo 10: Em `frontend/e2e/vinculo-editavel.test.ts` (~linha 260), trocar `page.getByRole("button", { name: "Salvar" })` por `page.locator("form").getByRole("button", { name: "Salvar", exact: true })`. **Done:** com `just all` no ar, `cd frontend && npx playwright test e2e/vinculo-editavel.test.ts` verde (`just e2e` não aceita filtro — R1-W3).
- [ ] Passo 11: Criar `frontend/e2e/reservas-ordenacao-salvar.test.ts` com `test.use({ role: "almoco" })`, seed REST idempotente (evento + 3 pessoas + 3 reservas com `updatedAt` controlado, ids `e2e-ordenacao-*`, copiando o formato de `seedDivisao` em `e2e/divisao.test.ts`) e os seis cenários do Architect.md §Smoke — **seed em `beforeEach`, sem `addInitScript`**, cenário 4 abrindo a edição pelo clique no card (R1-W2, R1-W4); o diálogo é localizado por `getByRole("alertdialog")`. Os `updatedAt` do seed ficam no passado (R2-N1). Botões escopados: topo em `header.page-header`, pé em `form`, sempre com `exact: true` (R2-W3). O cenário 5 começa com "Descartar" do pé sem mudança, que volta sem diálogo (R2-W3). O cenário 6 asserta a ordem persistida, não o snackbar (R2-W2). Um cenário extra (R1-B1) não é exigido no e2e — a regra de sessão fica provada no Vitest do Passo 8b. **Done:** com `just all` no ar, `cd frontend && npx playwright test e2e/reservas-ordenacao-salvar.test.ts` verde, e verde rodando duas vezes seguidas (idempotência).

### Camada: Docs

- [ ] Passo 12: Em `docs/business-rules/almoco-fraterno/reservas.md`, nova seção "Lista e edição de reservas (telas)" com **BR-ALM-RSV-029** (ordenação: duas ordens, padrão "Última atualização" decrescente, desempates, persistência por aparelho, não reordena após ação na própria lista, carimbo só nessa ordem, o que conta como atualização = qualquer escrita) e **BR-ALM-RSV-030** (Salvar/Descartar no topo e no pé com o mesmo comportamento; Salvar sem mudança não grava; confirmação em toda saída suja, aviso nativo em recarregar/fechar aba; `/login`/`/espera` nunca bloqueados; correção/criação de `Pessoa` não é desfeita pelo Descartar). Citar a decisão da dona (2026-11-26, Q1–Q6) e esta spec. **Done:** texto sem link real de Drive/Forms.
- [ ] Passo 13: Em `.claude/conventions/frontend-svelte.md` §8, linha do `ReservaCard` passa a `reserva, mostrarAtualizacao?` (R1-N2); linha de `ConfirmarDescarteDialog` (`open, onconfirmar, oncontinuar` — "Confirmação de saída de formulário com rascunho"); parágrafo curto sobre o padrão `beforeNavigate` (`liberado` + exceção `/login`/`/espera` + `willUnload`) apontando a página de edição de reserva como referência.
- [ ] Passo 14: Em `docs/ux/component-inventory.md`, linha de `ConfirmarDescarteDialog` no formato da tabela existente.

### Camada: Verificação

- [ ] Passo 15: Rodar `just web` (lint + check + build), `cd frontend && npm run test:coverage` (Vitest **com** coverage ≥ 70 em `src/lib/**`; `just test-web` roda sem coverage — R1-W3) e a suíte e2e inteira `just e2e` sob `just all` (R7). Rodar o checklist *Self-reflection antes de done* do CLAUDE.md. **Done:** tudo verde; qualquer falha de e2e por ordem de lista corrigida no teste afetado (o teste segue a ordem nova, não o contrário) e registrada em `status.json`.
