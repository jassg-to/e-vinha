# Eval Report: reservas-fechamento

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
> Data: 2026-06-16. Sensores rodados ao vivo (emulador + stack completo `just all`).

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`) | ✅ 0 erros |
| Backend tests **sob emulador** (`firebase emulators:exec`) | ✅ PASS (exit 0; 0 FAIL, 0 SKIP) |
| Integration tests (`TestIntegration_*` efetivamente `--- PASS`, não SKIP) | ✅ 0 SKIP; cobertura 83.5% só atingível com I/O real no emulador |
| Backend coverage (pacote `almoco`, com emulador) | ✅ 83.5% ≥ 70% |
| Frontend lint (`prettier --check` + eslint) | ✅ limpo (débito de prettier mencionado no status.json já saldado) |
| Frontend svelte-check | ✅ 0 erros |
| Frontend build | ✅ limpo (`adapter-static` escreveu `build/`) |
| Frontend tests (vitest) | ✅ 280/280 (incl. `VagasRestantes.test.ts` 7/7) |
| E2E Playwright (smoke de submit da feature, sob `just all`) | ⚠️ smoke da feature (`reservas.test.ts` — vagas na lista **e** no form) **PASS**; suíte total 41/43 com 2 falhas **fora do escopo** (ver Findings) |
| Firestore rules | N/A — Architect.md não altera `firestore.rules`/`indexes` |

**Detalhe do run e2e:** `41 passed, 2 failed` (2.3m). As 2 falhas reproduzem em isolamento (não são flake de cascata):
- `caixa.test.ts:327` — `toBeVisible(/Revogar Square \$15\.00\?/)` timeout 5s.
- `divisao.test.ts:199` — `getByRole('button', { name: 'Dividir' })` → "Target page has been closed" (timeout 30s).

Nenhuma das duas toca a remoção de `reservationsOpen` nem o `VagasRestantes`; ambas são fluxos do **Caixa** (pagamento/divisão).

## Avaliação semântica

(Subagente sonnet, contexto fresco, leu os arquivos reais.)

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os arquivos de "Arquivos a criar/modificar" existem e implementam o descrito. |
| COMPORTAMENTO | ✅ | Sem toggle manual; vagas na lista + form; gate de capacidade + override `force` intactos. |
| EDGE CASES | ✅ | Fracionário `87.5` (ponto), negativo `-3` exibido como esgotado, carne/vegana independentes — todos cobertos por teste. |
| TESTS | ✅ | `VagasRestantes.test.ts` cobre inteiro/fracionário/esgotada-zero/esgotada-negativo. `TestIntegration_Reserva_Gate_CapacidadeEsgotada` permanece; `_ReservationsClosed` e `seedEventoClosed` removidos. |
| PADRÕES | ✅ | Componente read-only subscribe-free, `$props`/`$state`, sem `onSnapshot`/`goto` reativo novo. Gate de capacidade transacional intacto. |
| SEGURANÇA | ✅ | Auth/role inalterados (`roles.almoco`). Nenhuma rota nova. Sem token em log. |
| CONFIG | ✅ | Nenhuma env var nova (correto). |
| NO EXTRAS | ✅ | Sem botão de fechar reservas, sem endpoint novo, sem edição de pools, sem mudança em rules/indexes. |
| E2E | ⚠️ | Smoke da feature (vagas na lista + topo do form) presente e **verde**; mas 2 testes vermelhos no tip do `develop` (fora do escopo) — ver Findings. |

## Findings

### ⚠️ F1 — `caixa.test.ts:327` (revogar pagamento) vermelho no tip do `develop`

- **Sintoma:** `await expect(page.getByText(/Revogar Square \$15\.00\?/)).toBeVisible()` falha com "element(s) not found" após 5s.
- **Snapshot ARIA no momento da falha mostra o texto renderizado correto:** `text: Revogar Square $15.00?` — com o espaço. Ou seja, o produto renderiza o texto esperado.
- **Correlação:** o commit tip `02f48d1 "prettier"` (autor Liz, após os 2 commits `reservas-fechamento`) reformatou `PaymentList.svelte`, quebrando
  `Revogar {labelMetodo(p.method)} {formatCAD(p.amount)}?` em duas linhas (linhas 137-138 atuais).
  Isso é **exatamente** a regressão que o `status.json` (notes) diz ter sido diagnosticada e corrigida revertendo `PaymentList.svelte` ao HEAD no Passo 15 — o commit `02f48d1` (limpeza de débito de prettier repo-wide) **re-aplicou** o split.
- **Ambiguidade não resolvida (não consertei — eval só reporta):** como o snapshot mostra o texto renderizado **correto**, isto pode ser (a) sensibilidade do `getByText` regex ao texto fragmentado em múltiplos text-nodes pelo split, ou (b) um falso-vermelho de timing (cf. armadilha L-006). Reproduz 2× (run completo + isolado), então **não é flake de cascata**. Recomenda-se a dona decidir: re-unir a linha do `Revogar` em `PaymentList.svelte` (1 linha) e re-rodar `caixa.test.ts` confirma/refuta em 1 passo.
- **Atribuição:** o arquivo `PaymentList.svelte` **não** faz parte do escopo de `reservas-fechamento` (Frente A/B não o tocam). A regressão entrou pela limpeza de prettier entrelaçada ao fechamento desta mordida, não pela lógica da feature.

### ⚠️ F2 — `divisao.test.ts:199` (botão "Dividir") vermelho — PRE-EXISTENTE

- **Sintoma:** `getByRole('button', { name: 'Dividir' })` nunca encontrado → 30s timeout → "Target page closed".
- **Documentado no `status.json`:** falha **pré-existente no `develop`**, confirmada no baseline via `git stash` pelo Coder — o teste clica um botão "Dividir" que é operação de **divisão do Caixa**, não da lista de reservas. Independente desta mordida.
- **Atribuição:** fora do escopo de `reservas-fechamento`. Não introduzida aqui.

### Sensor da remoção (Passo 20)

- ✅ `grep [Rr]eservationsOpen|reservations_open` volta **vazio** em `backend/`, `frontend/src/` e `frontend/e2e/`. Removção completa, sem referência órfã.

## Veredito

- [ ] **PASS** — todos os critérios ✅, pronto para arquivar
- [x] **PARTIAL PASS** — feature corretamente implementada e seu próprio smoke e2e **verde**; 8/9 critérios ✅ e E2E ⚠️ por 2 testes vermelhos **fora do escopo** da mordida (F1 regressão de prettier em `PaymentList.svelte` no commit tip `02f48d1`; F2 pré-existente em `divisao.test.ts`). Nenhum bloqueia o mérito de `reservas-fechamento`.
- [ ] **FAIL**

**Recomendação:** A feature em si está pronta para arquivar. Antes/junto do arquivamento, a dona deveria triar **F1** — é um teste vermelho real no tip do `develop` que não estava vermelho no handoff do Coder, e a correção provável é trivial (re-unir a linha do `Revogar` em `PaymentList.svelte:137-138`). F2 já está rastreado como dívida pré-existente.

## Resolução (2026-06-16, pós-eval)

Ambos os findings tratados; suíte e2e agora **43/43 PASS** (run completo, exit 0, sob `just all`).

- **F1 — resolvido.** Causa: commit `02f48d1 "prettier"` (repo-wide) re-quebrou `Revogar {método} {valor}?` em duas linhas no `PaymentList.svelte`, alterando o whitespace renderizado. Em vez de só re-unir a linha (que o prettier voltaria a quebrar), o texto virou uma **única template-literal** — `{`Revogar ${labelMetodo(p.method)} ${formatCAD(p.amount)}?`}` — uma só expressão mustache que o prettier não fragmenta (confirmado: `prettier --write` idempotente) e que renderiza um único text-node. `caixa.test.ts:265` (revogar) volta a passar (2/2). Fix **prettier-estável** — imune a futuros sweeps repo-wide.
- **F2 — resolvido (teste stale migrado).** Diagnóstico: não era a divisão quebrada, mas o `divisao.test.ts` desatualizado. O commit `31d3445` ("realinha tela ao papel do reservador") removeu o botão "Dividir" da lista do Reservador — divisão passou a ser operação do **Caixa** (`caixa/+page.svelte`, botão `aria-label="Dividir reserva"`, navega com `?de=caixa`). O teste continuava entrando pela lista. Migrado para o fluxo atual: entra por `/almoco/caixa`, clica "Dividir reserva" na linha, e como `de=caixa` retorna ao Caixa pós-confirmação (e marca a nova reserva como check-in, BR-RSV-022), as asserções pós-mutação passaram a contar linhas na **tabela do Caixa**. As asserções intermediárias de aPagar ($15/$25) seguem válidas (a sugestão de split com target=0 independe de `de=caixa`). Passa (1/1).

Arquivos tocados na resolução (ambos **fora** do escopo original de `reservas-fechamento` — fallout/dívida pré-existente): `frontend/src/lib/components/PaymentList.svelte`, `frontend/e2e/divisao.test.ts`.
