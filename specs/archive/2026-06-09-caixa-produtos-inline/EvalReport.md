# Eval Report: caixa-produtos-inline

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco (sonnet).
> Feature **100% frontend** (zero backend, zero Firestore rules/indexes — confirmado no Architect).

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (go vet) | n/a — feature não toca backend |
| Backend tests **sob emulador** | n/a — sem passo de backend em tasks.md |
| Integration tests | n/a |
| Backend coverage | n/a |
| Frontend lint (prettier + eslint) | ✅ limpo ("All matched files use Prettier code style") |
| Frontend svelte-check | ✅ 0 erros, 0 warnings, 505 arquivos |
| Frontend build (adapter-static) | ✅ limpo (built in 6.94s, site escrito em `build/`) |
| Frontend tests (vitest) | ✅ 182 passou (14 arquivos), incl. 8 `reservaProdutos` + 9 `reservaDraft` |
| E2E Playwright (sob `just all`) | ✅ 3 passou (13.4s) — incl. submit de mutação (edição→produto→Salvar→snapshot $35.00) |
| Firestore rules | n/a — `firestore.rules`/indexes inalterados |

Stack `just all` (emulators + api + dev) subida localmente; os 3 smokes rodaram contra o emulador real e passaram, incluindo os dois caminhos de mutação (`updateReserva` no Caixa e `createReserva` no Reservador). Stack derrubada após o run.

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os 5 arquivos a criar + 4 a modificar existem e implementam o descrito. |
| COMPORTAMENTO | ✅ | Todos os comportamentos do Analyst mapeados no código (abrir/toggle/recusa-suja/pristina-fecha/produto±/Salvar/nome-vazio/override/walk-in/preview). |
| EDGE CASES | ✅ | Evento sem produtos, reduzir a 0, nome vazio, override force, suja-recusa, pristina-fecha, fechar-descarta — todos tratados. (Ver F1: o "bug" de `pagamentoSujo` levantado pelo avaliador foi investigado e é falso positivo.) |
| TESTS | ✅ | Ramos cobertos: add/incrementa/reduz/remove-em-0/imutável; pristino/cada-campo/length-diff/walk-in-vazio. |
| PADRÕES | ✅ | Runes corretos; `bind:` inalterado; helpers órfãos do dropdown removidos; helpers de prato mantidos; montar/desmontar via `{#if}` (não CSS); `goto` só em handler de clique (guard `if browser` não exigido fora de `$effect`); JS SDK só p/ `onSnapshot`. |
| SEGURANÇA | ✅ | Escrita só via backend (`updateReserva`/`createReserva`/`registerPayment`); `.trim()` só no payload, não no diff; sem credencial em log. |
| CONFIG | ✅ | `edit` no comentário **e** no `text=` do subset Material Symbols (app.html:39, :46). Sem env var/secret novo. |
| NO EXTRAS | ✅ | Pratos continuam seletores; zero backend; zero campo/coleção fora do spec. |
| E2E | ⚠️ | 3 smokes passam, mutação coberta (AD-023 satisfeito). Gap menor: o smoke de exclusividade-suja não asserta o snackbar pt-BR de recusa (só asserta que o editor permanece aberto). Ver F2. |

## Findings

**F1 — REPORTADO PELO AVALIADOR, RECLASSIFICADO PARA NÃO-FALHA (critério EDGE CASES).**
O avaliador alegou que `fecharExpansao()` não reseta os campos internos do `PaymentForm`, deixando `pagamentoSujo` preso em `true` e causando recusa falsa na próxima abertura. **Investigado contra o fluxo real — falso positivo:**
- `expansaoAbertaSuja()` (`+page.svelte:257-269`) só retorna `pagamentoSujo` quando a expansão **atualmente aberta** é `tipo === "pagamento"`.
- Ela só é consultada no **Case 3** de `tentarAbrir` (outra expansão já aberta, `:334-345`). Com nada aberto (`expansao === null`), o **Case 1** (`:318-326`) abre direto sem nunca chamar `expansaoAbertaSuja()`.
- O `PaymentForm` é montado via `{#if expandidoPagamento}` (`:808`); enquanto `tipo === "pagamento"`, o componente está montado e seu `$effect` mantém `pagamentoSujo` **vivo e exato**.
- O valor "preso" só persiste **depois** que o painel de pagamento fecha (`expansao = null`) — e nesse estado `pagamentoSujo` **nunca é lido**, pois o único leitor exige que a expansão corrente seja pagamento (o que implica form montado e valor fresco).
- Logo, o cenário "fechar via toggle → tentar abrir outra → recusa falsa" não ocorre: após fechar, `expansao` é `null` e a próxima abertura cai no Case 1, que ignora o check de sujo. Estado morto, nunca consultado enquanto stale. **Não é bug.**

**F2 — ⚠️ WARNING (critério E2E).** `e2e/caixa-produtos-inline.test.ts:288-293` (smoke "exclusividade dirty") asserta que o editor da primeira linha permanece aberto após a recusa, mas **não asserta o snackbar de aviso pt-BR** ("Salve ou descarte a edição aberta antes de abrir outra."). O comportamento está implementado e emite o snackbar (`+page.svelte:337-340`); apenas a cobertura de teste desse ramo é parcial. Não é falta de comportamento — é asserção ausente. Sem blocker.

## Veredito

- [ ] **PASS** — todos os critérios ✅, pronto para arquivar
- [x] **PARTIAL PASS** — apenas 1 ⚠️ (F2: cobertura E2E não asserta o snackbar de recusa-suja). Sem blockers. Comportamento implementado; só a asserção de teste é parcial.
- [ ] **FAIL** — um ou mais ❌

Pode arquivar agora e tratar F2 como follow-up, ou adicionar a asserção do snackbar ao smoke de exclusividade antes de arquivar. F1 (alegado pelo avaliador) foi verificado e descartado como falso positivo.
