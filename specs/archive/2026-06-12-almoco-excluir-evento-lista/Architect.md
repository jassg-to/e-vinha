# Architect: Excluir evento direto da lista (almoço)

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Mudança **frontend-only**. Migra o fluxo de confirmação+exclusão que hoje vive na
tela de edição (`eventos/[id]/+page.svelte`) para a lista (`eventos/+page.svelte`),
e remove esse fluxo da tela de edição. Nenhuma mudança de backend, contrato de API
ou Firestore — o endpoint `DELETE /eventos/{id}` (via `api.deleteEvento`) e a
cascata atômica permanecem idênticos.

O fluxo é reusado quase verbatim do que já existe (`startDelete` → `api.listReservas`
para a contagem → Card de confirmação → `confirmDelete` → `api.deleteEvento`),
adaptado para o contexto de lista (vários eventos):

- **Targeting por id.** A lista tem N eventos; o estado de confirmação guarda o
  **id do evento acionado** (`confirmingId: string | null`), não um booleano. O
  Card de confirmação é renderizado **dentro do card do próprio evento**
  (condicional a `confirmingId === ev.id`), eliminando ambiguidade sobre qual
  evento será removido — atende à regra do Analyst de identificação inequívoca.
- **Uma confirmação por vez.** Como `confirmingId` é um único valor, clicar
  "Excluir" em outro card move a confirmação para ele (a anterior fecha). Resolve o
  edge case "abrir confirmação e clicar Excluir em outro card".
- **Sem navegação pós-exclusão.** Já estamos na lista; após sucesso, recarrega via
  `load()` (mesmo helper do `onMount`) e fecha a confirmação. O estado vazio
  reaparece naturalmente se era o único evento.
- **Convenção de confirmação.** Reusa o `<Card variant="outlined">` inline já usado
  na tela de edição e no `ProdutosManager` — sem introduzir `Dialog`/modal novo
  (decisão aprovada na Fase 1). `Card` já está importado na lista.
- **Defesa em profundidade preservada.** O botão "Excluir" continua gated por
  `isEventoFuturo(ev.date)` (condição `futuro` atual) — sem mudança nessa regra
  (frontend-svelte §5).

Na tela de edição, remove-se o botão "Excluir", o Card de confirmação, as funções
`startDelete`/`confirmDelete`, o estado `confirmingDelete`/`reservasCount`, o
derivado `futuro`, a função `mesAno` e os imports que ficam órfãos
(`Card`, `formatDateBR`, `isEventoFuturo`).

## Contrato de API

**Sem mudança.** Reusa os endpoints existentes, consumidos pela lista em vez da
tela de edição:

| Método | Rota | Uso | Auth | Papel mínimo |
|--------|------|-----|------|--------------|
| GET | `/eventos/{id}/reservas` (`api.listReservas`) | contar reservas para o aviso de cascata | Bearer | almoco (delegador/admin) |
| DELETE | `/eventos/{id}` (`api.deleteEvento`) | excluir o evento + cascata atômica | Bearer | almoco (delegador/admin) |

Resposta de `deleteEvento` (inalterada): `{ reservasRemovidas, produtosRemovidos }`
— usada no snackbar de resultado.

## Modelo de dados Firestore

Sem mudança no schema. Sem novas coleções, indexes ou regras em `firestore.rules`.

## Smoke end-to-end (Playwright)

**Aplica? Sim.** A feature altera um fluxo de interação multi-passo no browser
(clicar "Excluir" na lista → confirmar → evento some) e já existe
`frontend/e2e/almoco-eventos.test.ts` como base — estender é barato e o delete pela
lista é o coração da mudança.

- **Matriz de acesso por role:** sem mudança. Nenhuma rota nova, nenhum guard novo.
  A matriz de acesso a `/almoco/eventos` já é coberta por `smoke.test.ts`. Não
  re-testar guards aqui.

- **Happy-path crítico** (novo teste no describe existente, role `gestao` =
  `almoco:admin`):
  1. Criar um evento futuro pela UI (reusa os passos do teste atual) — ou semear via
     `Bearer owner`, à escolha do Coder; criar pela UI é o caminho já pronto no arquivo.
  2. Na lista, clicar "Excluir" no card do evento.
  3. A confirmação aparece **sem navegar** para `/almoco/eventos/{id}` (URL
     permanece em `/almoco/eventos`) e exibe a contagem de reservas (0 → "Nenhuma
     reserva será afetada").
  4. Clicar "Confirmar exclusão".
  5. Evento some da lista; estado vazio "Nenhum evento ainda. Crie o primeiro."
     reaparece (era o único evento).

  Assertion adicional opcional: navegar para `/almoco/eventos/{id}` de um evento e
  confirmar que **não** há botão "Excluir" na tela de edição.

- **Seed novo?** Reusa seed existente (`gestao` já semeado; `clearEventos` via
  `Bearer owner` já no arquivo). Nenhuma reserva precisa ser semeada — caso 0
  reservas é suficiente para o happy-path.

## Arquivos a criar

Nenhum.

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `frontend/src/routes/(app)/almoco/eventos/+page.svelte` | Adicionar estado `confirmingId: string \| null`, `reservasCount: number \| null`, `deleting: boolean`. `startDelete(id)` (seta `confirmingId`, busca `api.listReservas` para a contagem, tolerante a falha → `null`), `confirmDelete()` (`api.deleteEvento` → snackbar de resultado com reservas+produtos → `load()` → fecha confirmação), cancelar (`confirmingId = null`). Botão "Excluir" do card passa a chamar `startDelete(ev.id)` em vez de `goto`. Renderizar `<Card>` de confirmação inline dentro do card quando `confirmingId === ev.id`, mostrando **só o total de reservas**. Desabilitar botões durante `deleting`. |
| `frontend/src/routes/(app)/almoco/eventos/[id]/+page.svelte` | Remover botão "Excluir", o `<Card>` de confirmação, funções `startDelete`/`confirmDelete`, estado `confirmingDelete`/`reservasCount`, derivado `futuro`, função `mesAno`, e imports órfãos (`Card`, `formatDateBR`, `isEventoFuturo`). Manter `submitting` (usado pelo Salvar). |
| `frontend/e2e/almoco-eventos.test.ts` | Adicionar teste "admin exclui evento pela lista" no describe existente, cobrindo o happy-path acima. |

## Dependências entre passos

- Passos 1 (lista) e 2 (tela de edição) são **independentes** — arquivos distintos.
- Passo 3 (e2e) depende de 1 e 2 prontos (exercita o comportamento novo ponta-a-ponta).
- Passo 4 (lint+check) depois de 1–2.

## Paralelização

- Passos 1 e 2 mexem em arquivos diferentes → podem ser concorrentes (sem file lock
  compartilhado).
- Passo 3 e Passo 4 só após 1–2.

## Riscos e questões em aberto

- **Layout da confirmação inline em lista longa.** Renderizar o Card dentro do
  card do evento empurra os cards abaixo. Aceitável (a confirmação é efêmera e
  ancorada ao evento certo); alternativa seria scroll-into-view, fora de escopo.
- **`reservasCount` por-evento.** O estado é único (uma confirmação por vez), então
  a contagem sempre reflete o `confirmingId` atual. Resetar `reservasCount = null`
  ao abrir nova confirmação para não exibir contagem obsoleta do evento anterior
  durante o carregamento.
- **Duplo-clique / corrida.** Desabilitar "Confirmar exclusão" enquanto `deleting`
  evita disparar `deleteEvento` duas vezes. Botões "Excluir" dos cards também
  devem respeitar `deleting`.
- **Sem cobertura Vitest de componente** nessas páginas hoje — a verificação de
  comportamento fica no smoke e2e + `npm run check` (type-check). Não introduzir
  harness Vitest novo para Medium.

## Checklist do Architect

- [x] Abordagem encaixa no padrão existente (reusa fluxo de confirmação inline)
- [x] Contrato de API definido — sem mudança, reusa `listReservas`/`deleteEvento`
- [x] Mudança de Firestore identificada — nenhuma
- [x] Auth + checagem de role — inalterada (backend já valida; UI mantém gate `futuro`)
- [x] Mutação com audit — inalterada (cascata atômica já no backend)
- [x] CORS — sem mudança de origin
- [x] Plano de teste — smoke e2e estende `almoco-eventos.test.ts`; sem Vitest novo
- [x] Smoke e2e decidido — aplica, escopo (happy-path delete pela lista) definido
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Paralelização e file locks declarados (passos 1 e 2 independentes)
- [x] Frontend: guards reativos não afetados; sem `goto()` novo em `$effect`; store inalterado
- [x] pt-BR em mensagens (reusa strings existentes em pt-BR)
