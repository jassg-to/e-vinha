# Critic Review: Cozinha — gestão de produtos + realtime de produtos

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica (mesma janela do autor).
> Round 2 = fresh-eyes adversarial por agente independente (janela limpa).

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco achou **0 blockers e 3 warnings** adicionais que Round 1
perdeu — todos verification-level (estrutura de render, helper de teste, mock), sem redesenho. Todas
aplicadas.

### Round 2 Blockers (aplicados)

Nenhum. O agente confirmou que paths/símbolos/signatures batem e que o spec está implementação-ready.

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| W-A | A tela da cozinha é uma cadeia `{#if carregando}{:else if !evento}{:else if modoVespera}{:else}` — não há `{#if evento}` standalone "abaixo das seções". Renderizar `<ProdutosManager>` numa única branch o esconde no outro modo (criar sobremesa do dia acontece na **véspera**). Maior risco funcional. | `tasks.md` Passo 6 — instrução de reestruturar: `{#if evento}` externo + componente uma vez após a sub-cadeia de modos |
| W-B | `clearAllEventos` de `caixa.test.ts` só varre `reservas`, não `produtos`; copiá-lo cru deixa produtos órfãos (emulador não cascateia) → teste flaky entre runs | `tasks.md` Passo 8 — adaptar o helper copiado para varrer `eventos/{id}/produtos` |
| W-C | `userDoc.test.ts` (teste-base) mocka `doc`/`onSnapshot`/`getFirestore`/`Timestamp`, mas `subscribeProdutos` usa `collection(db, …)` — sem `collection: vi.fn()` no mock, o setup quebra | `tasks.md` Passo 3 — adicionar `collection: vi.fn()` ao `vi.mock("firebase/firestore")` |

### Round 2 Notes reconhecidas
- N-A — Inputs `type="number" bind:value` existem na cozinha (véspera: `abrirTrad/Simp/Veg`, L263-271) mas
  fora do `ProdutosManager`; o testid escopado do smoke os isola. Sem ação.
- N-B — `eventos/[id]/+page.svelte:196` usa `<ProdutosManager>` **sem** prop `produtos` → modo não
  controlado preservado byte-idêntico (desde que a prop tenha default `undefined`). Confirmado.

### Round 2 — Suposições VERIFICADAS verdadeiras (destaque)
- `firestore.rules` predicado novo == irmãs `eventos`/`reservas`; não cascateia (AD-031).
- `Produto.updatedAt` exposto no wire (produto_types.go:15; types.ts:30) → comparação R2 viável.
- Cozinha popula `evento` só via callback de `subscribeEvento` (W4 correto: usar param `eventoId`).
- Caixa: fetch único em L193; derivações toleram `produtos=[]` (R4).
- Labels reais "Esgotado"/"Ilimitado"/"N restantes" (N2); inputs `type="text"` (N1).
- `clearAllEventos`, `Bearer owner`, seed date>=hoje existem nos e2e peers.
- Nenhum doc em `.claude/` nomeia produtos/cozinha que precise atualização.

### Round 2 Riscos residuais (não verificáveis offline)
- Comportamento ao vivo do `onSnapshot` real do emulador com a regra nova (só com `just all`).
- Se `loading=false` no modo controlado destrava o render — depende da edição concreta do Passo 4
  (mapeado por B1/R1).

---

## Round 1 (autocrítica) — findings

Primeiro passe adversarial na mesma janela do autor, ancorado em leitura do código real
(`ProdutosManager.svelte`, `reservas.ts`, páginas cozinha/caixa, `produto_service.go`, `firestore.rules`).
Achou **1 blocker + 4 warnings + 3 notes**. Todas aplicadas.

### Round 1 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| B1 | Modo controlado nunca vira `loading=false`: `carregar()` (única atribuição de `loading=false`) só roda no self-load do `onMount`; controlado pula → componente preso em "Carregando…" para sempre | `tasks.md` Passo 4(b); `Architect.md` decisão 1 |

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| W1 | Derivações `bebidas`/`sobremesas` e estado-vazio precisam filtrar de `lista = produtos ?? selfProdutos`, não do `selfProdutos` cru | `tasks.md` Passo 4(a); `Architect.md` decisão 1 |
| W2 | Caixa silencia hoje falha de carga de produtos (`catch { produtos = [] }`); o listener do Passo 7 deve preservar a tolerância (logar + `produtos=[]`, sem banner global nem signOut) | `tasks.md` Passo 7 |
| W3 | Passo 3 dizia "testar `normalizeProduto` pura", mas nada exporta normalizador e nenhum teste de listener existe; o único teste-base com mock de `onSnapshot` é `userDoc.test.ts` | `tasks.md` Passo 3 |
| W4 | Passo 6 dizia `subscribeProdutos(evento.id)`, mas a cozinha popula `evento` só via snapshot — assinar dentro de `iniciarListeners(eventoId)` com o param; `unsubscribeProdutos` no cancel e no `onDestroy` | `tasks.md` Passo 6 |

### Round 1 Notes (aplicadas)
- N1 — A advertência recorrente "type=number bind:value coercion" (Analyst, self-reflection) **não se
  aplica**: o `ProdutosManager` usa `type="text"` + `parseCADToCents`/`Number(str.trim())`; Fechar/Reabrir
  usam literais numéricos. Clarificado no Passo 8 para o coder não caçar bug inexistente.
- N2 — Label real é "Esgotado" (remaining 0), não "FECHADO" (Analyst). Asserções do smoke alinhadas no Passo 8.
- N3 — Fechar uma bebida ilimitada (→0) e Reabrir (→1) a torna finita=1 (perde "ilimitado"); cozinha
  restaura via editor. Já previsto como não-objetivo no Analyst — nota apenas.

### Round 1 — Suposição VERIFICADA verdadeira (evitou falso blocker)
- O struct Go `Produto` tem só tags `json:` (sem `firestore:`), o que sugeriria campos PascalCase no
  Firestore — **mas** a persistência usa `produtoData()`, um `map[string]interface{}` com chaves
  **camelCase** (`name`/`price`/`updatedAt`…). Logo `subscribeProdutos` normalizando `data.updatedAt`/
  `data.price` (espelhando `reservas.ts`) funciona. Falso positivo descartado.

## Veredito geral

Aprovado. Frontend-only + 1 regra de `firestore.rules`, reusando endpoints prontos (AD-024) e espelhando
o padrão de listener AD-030/AD-031. Sem rota/service/type novo no backend. As duas rodadas convergiram:
1 blocker (B1) e 7 warnings, todos verification/precision, nenhum exigindo redesenho. Pronto para
`sdd-codificador`.
