# Critic Review: Anotação da reserva, nova reserva vazia, vagas "N / M", busca nas Reservas e folha de take-out

> Fase 3 — Stress-test do plano, em rodadas. Rodada mais recente primeiro.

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
