# Critic Review: Anotação da reserva, nova reserva vazia, vagas "N / M", busca nas Reservas e folha de take-out

> Fase 3 — Stress-test do plano, em rodadas. Rodada mais recente primeiro.

## Round 3 — 2026-11-28

**Resumo:** A correção da R2-B1 confere. D7 e o Passo 20 mandam `const uid = $props.id();` em declaração própria e `id ?? uid`, e proíbem explicitamente o default na desestruturação. Re-verifiquei contra o código o que as rodadas anteriores não cobriram. Todas as escritas em `reservas` passam por `reservaData`, inclusive `RevokePayment`, `EditPayment` e `SetCheckinEm`, que o Passo 9 não lista, mas que usam o mesmo `snapToReserva` → `tx.Set(reservaData(r))`. Nenhum outro pacote grava reserva (`pessoasmerge` só faz `Update` de `pessoaId`; o `importacao` só chama `CreateReserva`). O `UpdateReserva` monta `&Reserva{...}` campo a campo (L1467), como o Passo 3 já diz. A linha do Caixa é `Linha = Reserva`, e `identidadeReservas` faz spread (`...r`), então a `anotacao` chega à `td-nome` sem código extra. O `resetInteracao` da troca de evento no Caixa chama `fecharExpansao` e `resetWalkIn`, os dois cobertos no Passo 28. Os e2e que digitam no form usam `input[type="text"]`, e o `textarea` novo não os desloca. Nenhum e2e usa "Obs.". O `columnheader` "Tradicional" do `folha-takeout.test.ts` continua casando por substring com `Tradicional ×N`. A `BR-ALM-RSV-031` e a `BR-ALM-CXA-027` estão livres. O `status.json` (37 passos) confere. Achados novos: dois botões "Limpar busca" coexistem no estado vazio da busca, o que derruba o cenário 5 do smoke por strict mode (W1); o botão do `EmptyState` ficaria com 40px (W2); e duas notas baratas de teste. Lentes sem achado: Correção, Integridade de dados, Segurança, Tooling/env, Deploy/CI, Escopo, Paralelização, Contradição com decisões.

### Herdado da Round 2
| Item | Resposta do user | Onde corrigido |
|------|------------------|----------------|
| — | Nenhuma decisão pendente | — |

### Blockers (aplicados)
Nenhum. A R2-B1 foi confirmada (Architect D7, tasks Passo 20).

### Warnings
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R3-W1 | Testes (e2e) | Com busca sem resultado, a barra continua visível (D11) com o "x" `aria-label="Limpar busca"`, e o `EmptyState` traz o `Button` "Limpar busca". São dois botões com o mesmo nome acessível. No cenário 5, um `getByRole("button", { name: "Limpar busca" })` global falharia em strict mode. | Architect D11 (coexistência aceita + locator escopado ao `role="status"` do `EmptyState`), Architect §Smoke cenário 5 (locator escopado + caso extra limpando pelo "x"), tasks Passo 24 |
| R3-W2 | Encaixe arquitetural (Alvo tocável) | O `Button` "Limpar busca" do estado vazio é um controle novo, e o `Button` padrão do m3-svelte tem 40px (frontend-svelte.md §Alvo tocável). O Analyst exige ≥44px em todo controle novo. | Architect D11 e tasks Passo 24 (`style="height: 44px;"`) |

### Notes
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R3-N1 | Testes | O Passo 9(b) só prova que o sufixo `"; anotação alterada"` aparece. Um bug que acrescentasse o sufixo sempre (por exemplo, comparando com o valor não normalizado) passaria. | tasks Passo 9(b): caso negativo (PATCH só de itens, mesma anotação com espaços nas pontas → sem sufixo) |
| R3-N2 | Testes | Testar `bind:value` de um `$bindable` e dois campos juntos com `@testing-library/svelte` pede um harness `.svelte`. Há precedente no repo (`FundoCaixaPanelHarness.svelte`). | tasks Passo 20 |
| R3-N3 | Testes (e2e) | Criar um walk-in com anotação no Caixa não tem cenário e2e. | Pulado: o payload é garantido pelo tipo (`CreateReservaPayload.anotacao` obrigatório, R1-W3), e a exibição na linha e o "sujo" do walk-in já são exercitados pelos cenários 7 (linha, expansão) e pelos testes de `reservaDraftDirty`. O custo de mais um fluxo de Caixa no smoke não compensa |

### Decisões (para o user)
Nenhuma.

### Sobrescreve rodadas anteriores
- nenhuma

### Riscos residuais (não verificáveis offline)
- Risco 5 do Architect (ellipsis numa `<td>`): continua dependendo da conferência visual.
- Pessoas criadas pelo picker no cenário 2 do smoke não são limpas pelo prefixo (já registrado na Round 2; confirmar no "verde 2× seguidas").
- Ordem de deploy: se o SPA novo subir antes do backend, a `anotacao` enviada na janela é ignorada pelo backend antigo (sem `DisallowUnknownFields`). Como não há anotação antes do deploy, o efeito é nulo na prática, igual ao Risco 1.

### Veredito
Aprovado

## Round 2 — 2026-11-28

**Resumo:** As correções da rodada 1 se sustentam contra o código. B1: o grep de `"Criar reserva"` em `e2e/` bate com a lista do §Smoke. `catalogo-pessoas-consistencia`, `vinculo-obrigatorio-almoco` e `vinculo-editavel` já adicionam um item antes de submeter e não assertam quantidade. B2: Maria fica com 2 unidades, e o lado esquerdo continua efetivo. W1: a ordem de validação de `CreateReserva`/`UpdateReserva` confere. W2: na Edição, o `VinculoPessoaControl` fica depois do `ReservaItemsEditor`. W5: o G2-1 lê `.vagas .chip` → `.valor`. O risco residual de `checkEditWindow` da rodada 1 está resolvido: a janela só recusa eventos com mais de 90 dias **no passado**, então o evento em +7 dias passa (`produto_service.go:293`). Achados novos: um blocker de compilação no `AnotacaoField` (B1). O critério de done dos testes de handler deixaria passar uma suíte que só deu skip (W1). Faltavam menções a "nota" por item na jornada do Reservador (W2). Lentes sem achado: Integridade de dados (todas as mutações passam por `snapToReserva` → `reservaData`; `pessoasmerge` só faz `Update` de `pessoaId`; nenhum outro pacote escreve em `reservas`), Segurança, Tooling/env, Deploy/CI, Escopo, Contradição com decisões (AD-036 descreve o `VagasRestantes` atual, mas a mudança tem aprovação da Liz; só falta registrar, N3).

### Herdado da Round 1
| Item | Resposta do user | Onde corrigido |
|------|------------------|----------------|
| — | Nenhuma decisão pendente | — |

### Blockers (aplicados)
| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|
| R2-B1 | Verificação contra o codebase | D7/Passo 20 mandavam `id = $props.id()` como valor padrão na desestruturação de `$props()`. O Svelte 5.55 recusa isso com `props_id_invalid_placement` (o rune só vale como inicializador de uma declaração de variável no topo do componente; `CallExpression.js` exige `parent.type === 'VariableDeclarator'` com `Identifier`). O `AnotacaoField` não compilaria. | Architect D7 (`const uid = $props.id()` em declaração própria + `id ?? uid`), tasks Passo 20 (instrução + teste de dois campos sem `id` com ids distintos) |

### Warnings
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R2-W1 | Testes | Passo 8: POST/PATCH com papel `almoco` passam pelo `InjectPrincipal`, que lê `users`/`pessoas` no Firestore. Os testes vizinhos do arquivo usam `newTestClient` → `testsupport.NewClient`, que dá `t.Skip` sem emulador. Com o done "`just test` verde", os testes novos passariam sem rodar (o falso conforto da testing.md). | tasks Passo 8 (done = `just test-emu` com os testes executados, não `SKIP`), Architect tabela de arquivos |
| R2-W2 | Completude (item 11, docs) | `docs/journeys-reservador-feijoada.yaml` também fala de nota por item em ~L119, ~L121, ~L417 e ~L482, como "nota", e não como `notes`. Por isso a validação do Passo 32b (grep só por `notes`) não as pegaria. | tasks Passo 32b (linhas + grep `notes\|\bnota\b`), Architect tabela de arquivos |

### Notes
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R2-N1 | Testes | Passo 6, caso "só anotação, sem itens → `MsgReservaSemItem`": no `CreateReserva`, sem `pessoaId` quem responde é "pessoa é obrigatória" (mesmo motivo da R1-W1, que só cobria o caso de 501). | tasks Passo 6 |
| R2-N2 | Paralelização | O Passo 19 varre `frontend/src/**/*.test.ts`, o que inclui `ReservaItemsEditor.test.ts` (Passo 22) e `VagasRestantes.test.ts` (Passo 21), que podem correr em paralelo. Além disso, a varredura só falava de literais `Reserva`/`RawReserva`, mas `api.test.ts` monta `CreateReservaPayload`/`UpdateReservaPayload`/`SplitSidePayload`, que passam a exigir `anotacao`. | tasks Passo 19, Architect §Paralelização |
| R2-N3 | Contradição com decisões | AD-036 (item 4) em `specs/STATE.md` descreve o contrato atual do `VagasRestantes` (só `meatRemaining`/`veganRemaining`, estado único "esgotada"). Não há contradição (a mudança tem aprovação da Liz), mas o AD fica desatualizado sem uma nota. A crítica não edita o STATE.md. | tasks Passo 32c novo (nota de refinamento + registro da anotação), Architect tabela de arquivos e §Dependências |
| R2-N4 | Encaixe arquitetural | Nenhum `<textarea>` no frontend hoje. O m3-svelte tem `TextFieldMultiline` (aceita `maxlength` via `HTMLTextareaAttributes`), e o Atendimento usa `TextField` para "Observação". | Pulado: D7 (textarea própria, com placeholder e contador) foi aprovada pela Liz. O `TextFieldMultiline` força `placeholder=" "` para o rótulo flutuante e mudaria a UX aprovada. O Coder pode usá-lo se mantiver label, placeholder e contador, mas não é exigido |

### Decisões (para o user)
Nenhuma.

### Sobrescreve rodadas anteriores
- nenhuma (a R1-N1 a R1-N7 e a R1-W1 a R1-W5 continuam válidas; o R2-N1 estende a R1-W1 a um caso que ela não cobria)

### Riscos residuais (não verificáveis offline)
- Risco 5 do Architect (ellipsis numa `<td>`): continua dependendo da conferência visual.
- Smoke cenário 2: a Pessoa criada pelo picker tem id automático, e a limpeza por prefixo `e2e-anotacao-` não a apaga. Os testes vizinhos (`vinculo-obrigatorio-almoco`) já recriam Pessoas com o mesmo nome a cada execução sem problema (o "Criar …" do picker sempre aparece). Confirmar no "verde 2× seguidas" do Passo 34.
- Removido: o `checkEditWindow` com o evento em +7 dias (verificado: a janela só barra o passado).

### Veredito
Blockers corrigidos, verificar na próxima rodada

## Round 1 — 2026-11-28

**Resumo:** O plano é sólido no backend. Conferi no código: todas as mutações de reserva (criar, editar, dividir, pagamentos, check-in) regravam via `tx.Set(reservaData(r))` a partir de `snapToReserva`. A mesclagem de pessoas só faz `Update` de `pessoaId`. O handler não usa `DisallowUnknownFields`. O `+layout.svelte` com `{#key}` remonta a lista ao trocar de evento. Também conferi `foldNome`, `EmptyState` com `children` e `$props.id()` (Svelte 5.55.9). Os riscos reais estão no **e2e**. Primeiro, o levantamento de regressões da "Nova reserva vazia" pegou 2 dos 7 testes de `reservas.test.ts` que submetem contando com o item semeado (B1). Segundo, o cenário de divisão do smoke novo esbarraria na regra de efetividade RSV-020 (B2). No resto, ajustei textos que afirmavam uma ordem de validação que não existe no `CreateReserva` (W1) e uma posição do campo que a tela de Edição não tem (W2). Também tornei a `anotacao` obrigatória nos tipos dos payloads TS, porque o servidor trata ausente como apagar (W3). Lentes sem achado: Segurança (rota, papel e permissão inalterados, permissão antes de I/O, texto fora do audit e de log, nenhum `{@html}`). Tooling/env (nenhuma env var). Deploy/CI (sem rules, indexes nem secrets). Escopo (nada além do Analyst). Contradição com decisões (nenhum AD/B ativo contraria; AD-002 respeitado pelo sufixo no mesmo `tx.Create`).

### Herdado da Round 0
Não se aplica (rodada 1).

### Blockers (aplicados)
| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|
| R1-B1 | Testes (e2e) | A lista de regressões da Nova reserva vazia estava incompleta. Além de L178–216, `e2e/reservas.test.ts` clica "Criar reserva" sem adicionar item em L241 ("Visibilidade E2E"), L268 ("Cancelar E2E"), L307 (G2-1 "Totais E2E") e L403 ("Catálogo E2E", "Submete com o seed padrão"). A L342 clica em "Remover um Simples Adulto", que deixa de existir. Com o botão desabilitado, todos falham por timeout. | Architect §Smoke (Regressões, lista completa por linha) e tasks Passo 33 (linhas + validação por grep) |
| R1-B2 | Testes (e2e) | Cenário 6 do smoke: a reserva de Maria tinha um único item (take-out tradicional ×1). Movê-lo para a direita deixa o lado esquerdo sem valor efetivo, e o servidor responde 400 "lado esquerdo precisa de ao menos um valor efetivo" (`split_service.go` ~L287, RSV-020). O cenário nunca passaria. | Architect §Smoke (seed: Maria ganha também 1 Simples Adulto dine-in; a Folha continua `1 completa` na coluna Tradicional) |

### Warnings
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R1-W1 | Verificação contra o codebase | O plano dizia "anotação validada logo depois de `validateReservaPayload`, antes do `pessoaId`, no POST e no PATCH". No `CreateReserva` real, o `pessoaId` é checado **antes** de `validateReservaPayload`. O texto de precedência estava errado, e os testes sem emulador do Passo 6/8 sem `pessoaId` receberiam "pessoa é obrigatória" em vez de `MsgAnotacaoLonga`. | Architect D2 (ordem real por endpoint), Contrato §Precedência, tasks Passos 3, 6 e 8 |
| R1-W2 | Encaixe arquitetural | D7 dizia "depois do controle de pessoa e antes da grade, em todas as telas", mas na Edição o `VinculoPessoaControl` fica **depois** do `ReservaItemsEditor`. As duas metades não cabem juntas ali. Mantive a decisão da Liz ("logo após a pessoa"): o campo fica logo depois do `VinculoPessoaControl`, sem mover o controle (mover seria fora de escopo). | Architect D7 (Posição), tasks Passo 26 |
| R1-W3 | Integridade de dados | Nos tipos TS, `anotacao?: string` era opcional nos payloads, mas o servidor faz full replace (ausente = `""` = apaga). Um chamador futuro que esquecesse o campo apagaria a anotação em silêncio, e o `satisfies` da Divisão não pegaria. | Architect D1 e tabela de arquivos (`api.ts`), tasks Passo 11: `anotacao: string` obrigatório nos três payloads |
| R1-W4 | Completude (item 11, docs) | `docs/design.md` (~L127, ~L447) e `docs/journeys-reservador-feijoada.yaml` (~L24, ~L120, ~L488) descrevem `notes` por item, e o plano só atualizava `reservas.md`/`caixa.md`. | tasks Passo 32b novo; Architect tabela de arquivos e §Dependências |
| R1-W5 | Testes (e2e) | O teste G2-1 (`reservas.test.ts` ~L290) lê `.vagas .chip` → `.valor` e compara o texto. Se o redesenho do chip renomeasse `.valor` ou o fizesse abranger `/ M vagas`, o teste quebraria ou perderia o sentido. | Architect D9, tasks Passo 21 (`.valor` envolve só o restante) |

### Notes
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R1-N1 | Verificação contra o codebase | O Passo 5 pressupunha `Notes:` em `*_test.go`. Não há nenhum em `almoco` nem em `importacao`; o único uso é o mapa cru de `reserva_vinculo_integration_test.go:148` (dado legado, fica). | tasks Passo 5 (vira gate de compilação, com o achado registrado) |
| R1-N2 | Correção | `validateSplitStructural` só devolve `error`, então não entrega o valor normalizado aos lados. | Architect D2 e tasks Passo 4 (normalizar de novo ao montar cada lado; função pura) |
| R1-N3 | Completude | A BR nova do Caixa não tinha ID. A última existente é `BR-ALM-CXA-026`. | tasks Passo 32 e Architect (BR-ALM-CXA-027) |
| R1-N4 | Acessibilidade | Acrescentar `aria-live` a um elemento que já existe (quando o contador passa de 450) é ignorado por vários leitores de tela. | Architect D7 e tasks Passo 20 (região sempre presente; só o texto anunciado muda) |
| R1-N5 | Testes (e2e) | Cenário 4 ("Omar primeiro em Última atualização"): se o seed não fixar o `updatedAt`, a asserção pode passar sem provar a subida. | Architect §Smoke (Omar com `updatedAt` mais antigo) |
| R1-N6 | Consistência | "10 arquivos" e2e com `notes` não confere: o grep acha mais, inclusive `notes` de agendamento. | Architect D5 (texto sem contagem) |
| R1-N7 | Tooling | "`just test-emu` (ou o recipe de integração)": o recipe existe com esse nome. | tasks Passo 9 |

### Decisões (para o user)
Nenhuma. A W2 manteve a decisão já registrada (campo logo após a pessoa) sem mudar escopo.

### Sobrescreve rodadas anteriores
- nenhuma

### Riscos residuais (não verificáveis offline)
- Risco 5 do Architect (ellipsis numa `<td>` com `table-layout: auto`): só a conferência visual no `just dev` resolve.
- O `checkEditWindow` precisa aceitar o evento semeado em +7 dias para os cenários de edição, divisão e Caixa do smoke. O padrão de `caixa-produtos-inline.test.ts` sugere que sim; confirmar ao rodar.
- `strings.TrimSpace` (Go) e `String.prototype.trim` (JS) divergem em alguns espaços Unicode raros (ex.: U+FEFF, U+0085). O efeito máximo é o "sujo" diferir do que o servidor gravaria em casos patológicos, sem perda de dado. Aceito sem mudança.

### Veredito
Blockers corrigidos, verificar na próxima rodada
