# Eval Report: almoco-bugs (G2 — bugs restantes do almoço fraterno)

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
> Data: 2026-06-16. Escopo: Medium (7 fixes frontend-only).

## Sensores computacionais

Feature frontend-only — sem passo de backend em tasks.md, logo sem `firebase emulators:exec`
de Go. Stack de dev (emulators 8080/9099, API 8081, Vite 5173) confirmada de pé; e2e rodado
contra ela.

| Check | Resultado |
|-------|-----------|
| Frontend lint (prettier + eslint) | ✅ 0 erros — "All matched files use Prettier code style" |
| Frontend svelte-check | ✅ 0 erros / 0 warnings (556 arquivos) |
| Frontend build (adapter-static) | ✅ limpo — "built in 10.03s", site escrito em `build/` |
| Frontend tests (vitest) | ✅ 284/284 (22 arquivos), inclui ReservaItemsEditor.test.ts (2) e folhaTakeout contact (2) |
| E2E Playwright — reservas.test.ts + divisao.test.ts | ✅ 9/9 passou (23.5s), inclui smoke bug G2-1 e dois smokes bug G2-7 |
| Backend (N/A — sem passo backend) | — nenhuma mudança em Go/Firestore/rules |
| Firestore rules/indexes (N/A) | — Architect declara explicitamente nenhuma mudança |

Smokes de submit/mutação (não só-navegação), conforme L-001:
- **Bug G2-1** (`reservas.test.ts:286-316`): cria reserva → confirma decremento do chip Carne →
  cancela → assert `toHaveText(carne0)` (total volta ao original **sem reload**). Efeito observável real.
- **Bug G2-7** (`divisao.test.ts:193-233`): clica Voltar/Cancelar e assert `toHaveURL` no destino
  final (Caixa com `?de=caixa`; Reservas sem o param). Exercita o clique, não só o estado inicial.

## Avaliação semântica

(Subagente `general-purpose`, sonnet, contexto fresco — leu spec + arquivos reais.)

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | 13 arquivos do Architect existem e implementam o descrito. Único desvio: nome `ITEM_PADRAO` (citado no Architect/tasks) não existe literalmente — ver Findings. |
| COMPORTAMENTO | ✅ | Os 7 bugs presentes no código (refs por arquivo:linha abaixo). |
| EDGE CASES | ✅ | Sem contato, não-E.164, walk-in vazio, sem `?de=caixa` — todos tratados. |
| TESTS | ✅ | Vitest para folhaTakeout (contact) e ReservaItemsEditor (ordem/default); smokes e2e exercitam mutação observável. |
| PADRÕES | ✅ | Telefone irmão do `<button>` (nunca aninhado); Reservas continua não-realtime; sem JS SDK fora de onSnapshot; sem `goto()` novo em reativo exigindo guard. |
| SEGURANÇA | ✅ | Sem rota/permissão nova; sem token/credencial em log; `<a>` não aninhado em `<button>` (HTML5/A11y válido). |
| CONFIG | ✅ | Nenhuma env var nova. |
| NO EXTRAS | ✅ | Bug 5 NÃO aplicado a `novo/+page.svelte` (mantém 1 prato `simples`); nenhum seed de produção com `type:"tradicional"`; nenhum `--md-sys-color-*` remanescente. |
| E2E | ✅ | Smokes bug 1 e bug 7 com efeito observável (total revertido / URL de destino). |

Referências de comportamento (verificadas no disco):
- Bug 1 — `reservas/+page.svelte:169-177` (refetch `listEventos()` + reassign `eventoAtual`; erro → snackbar, não reverte remoção).
- Bug 2 — `folhaTakeout.ts:21,38,109-113` (contact em `FolhaReserva`/`LinhaFolha`/`linhasFolha`); `folha-takeout/+page.svelte:91,101,110` (coluna Telefone no thead/linhas/linhas em branco, texto simples).
- Bug 3 — `reservas/+page.svelte:303-324` (telefone irmão do `.item-btn`; `waMeUrl` com fallback texto).
- Bug 4 — `FundoCaixaPanel.svelte` (100% `--m3c-*`, zero `--md-sys-color-*`).
- Bug 5 — `caixa/+page.svelte:79-90` (`SEED_WALKIN_VAZIO.items=[]`, `wiItems=[]`), `545-552` (`resetWalkIn`→[]), `1054-1056` (gate disabled), `563-569` (guard runtime).
- Bug 6 — `ReservaItemsEditor.svelte:25-30` (addItem seed `simples`), `72-74` (ordem `tradicional, simples, vegana`); `novo/+page.svelte:23-25` (seed `simples`, mantém 1 prato).
- Bug 7 — `dividir/+page.svelte:20-25` (`voltarHref`/`voltarLabel` por `deCaixa`), `307-309` (header), `577` (Cancelar), `295` (sucesso já respeitava).

## Findings

Nenhum ❌. Nenhum ⚠️ bloqueante. Notas de baixo impacto:

1. **Divergência de nomenclatura vs. Architect.md** (impacto baixo, não funcional):
   Architect.md (linha 93) e tasks.md (Passo 2) citam `ITEM_PADRAO.type = "simples"` em
   `caixa/+page.svelte`. No código final não há variável `ITEM_PADRAO` — o walk-in usa
   `SEED_WALKIN_VAZIO` (`caixa/+page.svelte:79-85`) e `abrirEdicao` copia `r.items` direto da
   reserva (`328-353`), sem seed nomeado. O default `simples` vive uma única vez em
   `ReservaItemsEditor.addItem`. Funcionalmente equivalente e correto (grep confirma zero
   `type:"tradicional"` como default de produção). É divergência de nome de variável interno;
   CLAUDE.md só exige anotação de spec-divergence em código para Large/Complex e quando o
   tipo/decisão diverge — aqui não há divergência de tipo nem de comportamento. Sem ação exigida.

2. **Passo 16 deferido** (esperado): atualizar `specs/STATE.md` + remover G2 do `ROADMAP.md` está
   corretamente diferido para pós-eval pela regra da skill sdd-codificador. Não é lacuna — é o gate.

3. **Suíte e2e destrutiva**: `divisao.test.ts` roda `clearAllEventos()` no `beforeAll`. Eventos
   criados manualmente no emulador de dev foram apagados. `users` não é tocado (sem re-seed de
   admin necessário). Avisar a dona se havia teste manual em andamento.

## Veredito

- [x] **PASS** — todos os 9 critérios ✅, sensores computacionais verdes. Pronto para arquivar.
- [ ] PARTIAL PASS
- [ ] FAIL
