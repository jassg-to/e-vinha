# Eval Report: Excluir evento direto da lista (almoço)

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco (subagente sonnet).
> Feature frontend-only; sem passo de backend → sensores de Go não se aplicam.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet / tests / coverage | — N/A (feature frontend-only; sem passo de backend em tasks.md) |
| Frontend lint (prettier + eslint) | ✅ limpo — "All matched files use Prettier code style" |
| Frontend svelte-check | ✅ 0 erros / 0 warnings (510 arquivos) |
| Frontend build (adapter-static) | ✅ limpo — "built in 10.35s", site escrito em build/ |
| Frontend tests (vitest) | ✅ 196 passou (15 arquivos) |
| E2E Playwright (smoke de submit da feature, sob just all) | ✅ 2 passou — inclui "admin exclui evento pela lista" (cria → Excluir → confirma → estado vazio) |
| Firestore rules/indexes | — N/A (sem mudança de schema/rules/indexes) |

Stack viva durante o e2e: firestore:8080, auth:9099, api, dev:5173 — todos respondendo.

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Os 3 arquivos do Architect.md existem e implementam o descrito. `confirmingId: string \| null` ([+page.svelte:16](../../frontend/src/routes/(app)/almoco/eventos/+page.svelte#L16)), Card inline condicional a `confirmingId === ev.id` (L152), sem Dialog novo. Tela de edição sem botão Excluir / `startDelete` / `confirmDelete` / `confirmingDelete` / `futuro` / `mesAno` e sem imports órfãos (Card, formatDateBR, isEventoFuturo). |
| COMPORTAMENTO | ✅ | Excluir chama `startDelete(ev.id)` sem navegar (L145); confirmação mostra mês/ano + data (L156-158) e só total de reservas (L160-168); confirmar exclui + snackbar + `load()` + fecha (L66-83); cancelar fecha sem mutar (L181); estado vazio reaparece (L99). |
| EDGE CASES | ✅ | Falha na contagem → `reservasCount=null` sem bloquear (L57-59); falha na exclusão → snackbar erro pt-BR, evento permanece (L79-80); uma confirmação por vez (`confirmingId` único); reset de contagem obsoleta (L53); duplo-clique/corrida coberto por `deleting` nos botões Excluir (L144) e Confirmar/Cancelar (L174,181). |
| TESTS | ✅ | Smoke e2e cobre o caminho de mutação completo (não só navegação). Sem Vitest de componente — decisão registrada no Architect.md para Medium. |
| PADRÕES | ✅ | Svelte 5 runes (`$state`), atributos planos (`onclick`), sem `$:`, sem `goto()` em `$effect`; toda escrita via `api.deleteEvento` → `apiFetch` → backend; stores subscribe-only intocados. Sem violação de frontend-svelte.md. |
| SEGURANÇA | ✅ | Gate `isEventoFuturo` preservado (L141); cliente não escreve no Firestore; sem token/credencial em log/snackbar. |
| CONFIG | ✅ | N/A — nenhuma env var nova; nenhuma config nova não documentada. |
| NO EXTRAS | ✅ | Confirmação na lista NÃO menciona nem conta produtos (decisão do user). Snackbar de *resultado* reporta reservas+produtos — consistente com Analyst.md:79 e Architect.md. Sem scope creep. |
| E2E | ✅ | `almoco-eventos.test.ts:87-126` — cria evento via form, clica Excluir, asserta URL inalterada (não navegou), "Nenhuma reserva será afetada.", confirma, asserta estado vazio + data oculta. Idempotente (`clearEventos` via `Bearer owner`). |

## Findings

Nenhum ❌. Dois ⚠️ levantados pelo avaliador, ambos dissolvidos na revisão:

- **F-1 (avaliador) — "snackbar de resultado menciona produtos, possível divergência Analyst×Architect".**
  **Não é divergência.** Analyst.md:79 diz explicitamente: *"O snackbar de resultado pós-exclusão é outra mensagem e segue reportando o desfecho (reservas e produtos removidos)."* A restrição "só reservas / não conta produtos" aplica-se à **confirmação**, não ao snackbar de resultado. O código faz exatamente isso (confirmação L160-168 só reservas; snackbar L66-72 reservas+produtos). O avaliador não viu a linha 79 do Analyst. **Resolvido — comportamento correto.**

- **F-2 (avaliador) — "Confirmar exclusão clicável enquanto reservasCount é null (durante o fetch)".**
  Comportamento **explicitamente permitido** pelo spec: Analyst.md edge case "Falha ao carregar contagem… exibir a confirmação mesmo assim (sem bloquear)". `deleting` protege contra duplo-disparo do delete em si. **Resolvido — dentro do spec.**

## Veredito

- [x] **PASS** — todos os 9 critérios ✅, sensores computacionais verdes. Pronto para arquivar.
- [ ] PARTIAL PASS
- [ ] FAIL
