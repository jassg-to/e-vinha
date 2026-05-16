# Tasks: Excluir evento direto da lista (almoço)

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.

### Camada: Frontend (rotas/componentes)

- [x] Passo 1: `frontend/src/routes/(app)/almoco/eventos/+page.svelte` — exclusão pela lista.
  - Adicionar estado: `confirmingId = $state<string | null>(null)`, `reservasCount = $state<number | null>(null)`, `deleting = $state(false)`.
  - `startDelete(id)`: seta `confirmingId = id`, `reservasCount = null`, busca `api.listReservas(id)` e seta `reservasCount = reservas.length` (catch → `null`).
  - `confirmDelete()`: `deleting = true`; `api.deleteEvento(confirmingId)`; snackbar de resultado em pt-BR com reservas+produtos removidos (mesmo formato da tela de edição); `await load()`; `confirmingId = null`; `finally deleting = false`.
  - Botão "Excluir" do card (bloco `{#if futuro}`): trocar `onclick={() => goto(...)}` por `onclick={() => startDelete(ev.id)}`; `disabled={deleting}`.
  - Renderizar `<Card variant="outlined">` de confirmação **dentro** do card quando `confirmingId === ev.id`: título "Confirmar exclusão", corpo com `mesAno(ev.date)` + `formatDateBR(ev.date)`, e **só o total de reservas** (`reservasCount === null` → "Carregando reservas…"; `0` → "Nenhuma reserva será afetada."; `1` → "1 reserva também será removida."; `>1` → "N reservas também serão removidas."). Botões "Confirmar exclusão" (`onclick={confirmDelete}` `disabled={deleting}`) e "Cancelar" (`onclick={() => (confirmingId = null)}`).
  - Done: card mostra confirmação ancorada ao evento certo; confirmar exclui e recarrega a lista; cancelar fecha sem efeito.

- [x] Passo 2: `frontend/src/routes/(app)/almoco/eventos/[id]/+page.svelte` — remover exclusão da tela de edição.
  - Remover botão "Excluir" (bloco `{#if futuro}` dentro de `.actions`).
  - Remover o `<Card>` de confirmação (`{#if confirmingDelete}` … `{/if}`).
  - Remover funções `startDelete` e `confirmDelete`.
  - Remover estado `confirmingDelete`, `reservasCount`, e derivado `futuro`.
  - Remover função `mesAno` e imports órfãos: `Card` (de `m3-svelte`), `formatDateBR` e `isEventoFuturo` (de `$lib/format`). Manter `submitting`, `isEventoEditavel`, `parseCADToCents`.
  - Done: tela de edição salva normalmente e não oferece exclusão; `npm run check` sem erros de import/var não usados.

### Camada: Smoke e2e (Playwright)

- [x] Passo 3: `frontend/e2e/almoco-eventos.test.ts` — teste "admin exclui evento pela lista".
  - Novo `test()` no describe existente (role `gestao`), seguindo o padrão do arquivo.
  - Criar um evento futuro (reusar passos do teste de criação ou semear), ir à lista, clicar "Excluir" no card.
  - Assertir: URL permanece `/almoco/eventos` (não navegou para `/{id}`); confirmação visível com "Nenhuma reserva será afetada.".
  - Clicar "Confirmar exclusão"; assertir que o evento some e reaparece "Nenhum evento ainda. Crie o primeiro.".
  - Done: `just test-web` (ou Playwright) passa com emulators rodando.

### Camada: Checks

- [x] Passo 4: `npm run lint && npm run check` limpos (frontend). Sem imports/vars órfãos remanescentes da remoção do Passo 2.
