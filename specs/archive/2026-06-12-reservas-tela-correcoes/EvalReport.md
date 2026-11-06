# Eval Report: Correções da tela de reservas

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
> Feature 100% frontend (sem backend) → sensores de backend N/A.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet/test/coverage/integration | N/A — feature sem passo de backend |
| Frontend lint (`npm run lint`) | ✅ prettier + eslint limpos |
| Frontend svelte-check (`npm run check`) | ✅ 511 files, 0 errors, 0 warnings |
| Frontend build (`npm run build`) | ✅ built + adapter-static escreveu `build` |
| Frontend tests (`npx vitest run`) | ✅ 196 passou (15 files) |
| E2E Playwright (`npx playwright test reservas.test.ts`, sob `just all`) | ❌ 4 passou / **1 falhou** (cancelar na lista) |
| Firestore rules/indexes | N/A — sem alteração de rules/indexes/schema |

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | `OverrideConfirm.svelte` criado com props `motivo`/`disabled`/`onconfirm`/`oncancel` + `onMount`→`requestAnimationFrame`→`scrollIntoView`. Os 3 arquivos de rota modificados conforme Architect.md. `reservas.test.ts` estendido. |
| COMPORTAMENTO | ❌ | Override (criar/editar) implementado corretamente nos dois editores. **Cancelar na lista falha em runtime**: o botão e a confirmação inline aparecem, mas ao confirmar a reserva **não some da lista** — viola "refletir a remoção na lista" (Analyst.md §Comportamento, Lista). Ver Findings F-1. |
| EDGE CASES | ✅ | Guarda de loop de override `status === 409 && !force` ([reservaId]:93, novo:57); `overrideMotivo` limpo no início de `enviar()` ([reservaId]:77, novo:41); 400/404/outros → snackbar; RSV-015 oculta Cancelar via `{#if !r.checkedInAt}` ([+page.svelte:177]); erro de `deleteReserva` cai em snackbar no catch. Todos presentes no código. |
| TESTS | ⚠️ | Smokes e2e adicionados (cancelar, ausência de check-in/dividir, override). vitest verde. Sem unit de componente para `OverrideConfirm` (presentacional — aceitável). **Locator ambíguo** no teste de cancelar (ver F-2), secundário ao defeito real. |
| PADRÕES | ✅ | Svelte 5 runes (`$state`/`$props`); guards reativos intocados; nenhum `goto` em `$effect`; `OverrideConfirm` renderizado **fora** do `<form>` (evita duplo-submit); `type="button"` explícito; JS SDK não usado aqui. pt-BR em todas as strings. |
| SEGURANÇA | ✅ | Sem mudança de backend/rota/`firestore.rules`. Rotas já guardadas por `roles.almoco`. Sem token em log. |
| CONFIG | ✅ | Nenhuma env var nova; `VITE_API_BASE_URL` já coberto por `.env.development.local`. |
| NO EXTRAS | ✅ | Implementação alinhada ao escopo; "Registrar pagamento" mantido (decisão do user); nada além do spec. |
| E2E | ❌ | Smoke de submit da feature (cancelar na lista) **falha** de forma determinística. Override smoke passa. |

## Findings

### F-1 — ❌ Cancelar na lista: backend deleta (200) mas a UI não atualiza  *(BLOCKER)*

**Arquivo:** `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` — `onCancelar` ([+page.svelte:75-89])
**Teste que pega:** `reservas.test.ts:247` — "cancelar reserva na lista com confirmação inline → reserva some"

Reproduzido **3×, determinístico**, contra `just all` rodando (dev :5173, api :8081, emul :8080, auth :9099). Evidência colhida do trace do Playwright:

- Timeline: clique em **"Confirmar cancelamento"** (t=4926ms) → `DELETE /api/v1/almoco/eventos/e2e-reservas-smoke/reservas/{id}` (t=4981ms) → **resposta 200 OK**, body 69 bytes `application/json` válido (`{reservaId, eventoId}`), com headers CORS corretos. O backend **de fato apagou** a reserva (transação `DeleteReserva` retorna `StatusOK`).
- Apesar do 200, a **UI congela**: o último frame do screencast (no instante da conclusão do DELETE) e o snapshot DOM do `expect` que falha (t≈+5s) mostram **o item ainda presente** e **o card de confirmação ainda aberto** (`<strong>Cancelar E2E</strong>` renderizado → `cancelandoReservaId === r.id` nunca virou `null`). O snackbar continua "Reserva criada." — o toast de sucesso "Reserva cancelada." **nunca aparece**, e nenhum toast de erro aparece.
- Conclusão: após `await api.deleteReserva(...)` resolver com 200, a continuação de `onCancelar` (linhas `reservas = reservas.filter(...)` / `cancelandoReservaId = null` / snackbar) **não toma efeito** — nem o ramo de sucesso nem o `catch` completam. Não há exceção JS no console (só warnings não-relacionados do `onSnapshot` do Firestore).

**Impacto (usuário):** o reservador confirma o cancelamento, a reserva é apagada no servidor, mas a tela continua mostrando a reserva e a confirmação aberta — estado inconsistente e confuso (provável re-tentativa → 404). É exatamente o "falso verde" que o smoke de submit existe para pegar.

**Nota:** mesmo um locator perfeitamente escopado falharia aqui — o `<li>` persiste. O defeito é de comportamento/produto, não do teste. Não foi encontrada a causa-raiz JS exata por leitura (o código de `onCancelar` lê correto); o Coder deve reproduzir localmente e investigar por que a Promise resolvida com 200 não dá sequência ao handler. (Comparar com `onRegisterPayment`, mesmo arquivo, que segue o mesmo padrão e funciona.)

### F-2 — ⚠️ Locator ambíguo no teste de cancelar (qualidade de teste, secundário)

**Arquivo:** `frontend/e2e/reservas.test.ts:269`

`await expect(page.getByText("Cancelar E2E")).not.toBeVisible();` — "Cancelar E2E" casa **2 elementos** quando a confirmação está aberta (o `span.item-nome` da navegação **e** o `<strong>` dentro do card "Cancelar reserva de **Cancelar E2E**?"), disparando *strict mode violation* em vez de uma falha limpa. Escopar ao `<li>` removido (ex.: `await expect(item).toHaveCount(0)`). Independe de F-1, mas melhora o diagnóstico. (O Coder decide; não é blocker por si só.)

## Veredito ~~(original — SUPERSEDIDO, ver Re-verificação abaixo)~~

- [ ] **PASS**
- [ ] **PARTIAL PASS**
- [x] ~~**FAIL** — F-1 é ❌ em COMPORTAMENTO e E2E. NÃO arquivar.~~ **Verdito incorreto — F-1 era falso-positivo.**

**Retornar ao Coder (somente estes items):**

1. **F-1 (blocker):** consertar `onCancelar` em `.../reservas/+page.svelte` para que, após o `DELETE` 200, a reserva seja removida da lista e o card de confirmação feche. Reproduzir com `just all` + `npx playwright test reservas.test.ts -g "cancelar reserva na lista"` (falha determinística hoje).
2. **F-2 (oportuno, junto de 1):** desambiguar o locator do mesmo teste (escopar ao `<li>`).

Demais critérios (CONTRATO, EDGE CASES, PADRÕES, SEGURANÇA, CONFIG, NO EXTRAS) e os outros sensores (lint/check/build/vitest, override smoke) estão verdes — o retorno ao Coder é cirúrgico.

---

## Resolução do Coder (2026-06-12)

**Veredito após fix: todos os 5 testes e2e de `reservas.test.ts` passam (12.5s); lint + check limpos.**

### F-1 era um falso-positivo — root-cause da eval estava incorreto

A hipótese da eval ("a continuação de `onCancelar` não roda após o DELETE 200") foi
**refutada por instrumentação**. Adicionei `console.log` em cada ramo de `onCancelar` e
capturei o console do browser via `page.on("console")` rodando o teste sob `just all`. A
sequência observada foi **completa e determinística**:

```
[DBG] onCancelar start <id> emAndamento? false
[DBG] before deleteReserva
[DBG] after deleteReserva resolved
[DBG] filtered, len= 0          ← reservas filtrado para vazio
[DBG] success branch done       ← snackbar "Reserva cancelada." disparado
[DBG] finally
```

Ou seja: o `await` resolve, o array é filtrado, o ramo de sucesso e o `finally` rodam —
e a UI **atualiza** (o `{#each}` re-renderiza com `reservas` vazio). Não há defeito de
comportamento nem de reatividade. Nenhuma mudança em `onCancelar` foi necessária.

### A causa real era F-2 mascarando tudo

O `expect(page.getByText("Cancelar E2E")).not.toBeVisible()` casa **2 nós** enquanto o
card de confirmação está aberto (`span.item-nome` + `<strong>` do card). Locator com 2
matches dispara **strict mode violation imediata, sem retry** — então o `expect` falhava
no primeiro tick, **antes** do flush de re-render que remove o `<li>`. A eval interpretou
o snapshot da strict-violation como "DOM em t+5s com o item presente", mas era o snapshot
do tick inicial. F-2 não era secundário: era a **única** causa da falha.

**Fix aplicado (1 linha de teste):** escopar ao `<li>` e usar `expect(item).toHaveCount(0)`,
que faz retry limpo até a remoção. `onCancelar` e o restante do código de produção ficaram
intactos.

### Lição

Locator ambíguo num smoke de mutação pode **mascarar-se de bug de produto**: a strict-mode
violation rouba o retry e congela um snapshot enganoso. Smoke de submit deve escopar a
asserção de remoção ao container keyed (`toHaveCount(0)` no `<li>`), nunca a um `getByText`
global que também casa o card de confirmação.

---

## Re-verificação da Eval (2026-06-12) — **PASS**

Refiz a verificação com contexto fresco. O Coder está correto; meu veredito original estava errado.

**Prova decisiva:** o `git diff` mostra que `onCancelar` (`.../reservas/+page.svelte:75-89`)
está **byte-a-byte idêntico** ao que avaliei — nenhuma linha de produção mudou. A única
alteração foi a asserção do teste (`reservas.test.ts:272`): de
`expect(page.getByText("Cancelar E2E")).not.toBeVisible()` para `expect(item).toHaveCount(0)`
escopado ao `<li>`. Mudar **só o teste** fez o caso passar → o código de produto sempre
funcionou. Se F-1 fosse defeito real, trocar a asserção não consertaria.

**Onde minha eval errou:** interpretei o último frame do screencast (no instante do DELETE) e
o snapshot da strict-mode violation como "DOM em t+5s, UI congelada". Na verdade a violation
falhou no primeiro tick e **abortou o teste sem retry** — por isso não havia frames depois
(teste parou, não UI parada) e o "timeout 5000ms" era só boilerplate da mensagem, não espera
real. F-2 não era secundário a um F-1 inexistente; F-2 era a **única** causa. Os sensores
(screencast/trace) eram reais, mas a inferência causal a partir deles foi minha.

**Sensores re-rodados (verdes):**

| Check | Resultado |
|-------|-----------|
| `npm run lint` | ✅ limpo |
| `npm run check` | ✅ 511 files, 0 errors, 0 warnings |
| `npx playwright test reservas.test.ts` (sob `just all`) | ✅ **5/5 passou** (12.2s) |
| Instrumentação de debug removida (`grep DBG/console.log/page.on`) | ✅ nenhuma sobra em produção/e2e |

**Veredito final:**

- [x] **PASS** — todos os critérios ✅; F-1 retratado. Pronto para arquivar.
- [ ] PARTIAL PASS
- [ ] FAIL

Critérios COMPORTAMENTO e E2E, antes ❌ por causa de F-1, agora ✅. F-2 resolvido.
