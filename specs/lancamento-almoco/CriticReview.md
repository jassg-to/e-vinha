# Critic Review: Lançamento do Almoço: correções do pico e do caixa

> Fase 3 — Stress-test do plano, em rodadas. Rodada mais recente primeiro.

## Round 1 — 2026-12-03

**Resumo:** O plano cobre o Analyst e respeita as decisões da dona: modelo de capacidade, gate por fase, decisão E, Q6 (b), Q7 (a), Q8 (a), remoção sempre permitida, anônimo em todo walk-in do Caixa e rótulos "Agora"/"Depois" só pelo Caixa. Os símbolos e paths citados existem: `todayToronto`, `checkEditWindow`, `getEventoInTx`, `walkinPoolUpdates`, `dineInWeightByType`, `ResolveChainSoft("")` sem leitura, `patchPessoaId("", "") → undefined`, `just e2e`/`test-emu`. O risco real está no SPA. (1) O rascunho do pagamento embutido mora dentro do `PaymentForm`, mas a expansão do walk-in é desmontada ao recolher enquanto o "Adicionar" segue clicável: um pagamento invisível poderia ser enviado ou perdido. (2) O `required` HTML dos `PessoaPicker` barraria a divisão de reserva anônima antes de qualquer guarda. (3) A troca de colunas da divisão deixaria os inputs de quantidade no lado errado. (4) O e2e do "evento de hoje" seria instável à noite (data em UTC) e poderia sequestrar o evento padrão de outros e2e. Mais: número de AD errado, edição anônima sem instrução de preservar o flag e ordenação dos anônimos no topo. Tudo corrigido no spec. Lentes sem achado: Segurança (rotas no grupo `RequirePrincipal`, `requireAlmoco` antes de I/O, rule de `compras` igual à das irmãs); Tooling/env (nenhuma env var nova; `just` cobre emuladores); Deploy/CI (rules pelo `deploy.yaml`, sem secret novo, sem CORS); Contradição com STATE (nenhum B-NNN ativo; AD-046 revogado em parte de forma explícita). Integridade: AD-002 coberto em todas as transações. O importador usa `Force: true` e não é afetado pelo gate por fase.

### Blockers (aplicados)
| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|
| R1-B1 | Correção (D3) | `PaymentForm` embutido guardava os textos dos valores em `$state` interno e expunha `pagamentos`/`valido` por bind. A expansão do walk-in é `{#if}` (desmonta ao recolher), o rascunho `wi*` sobrevive ao recolher de propósito e o "Adicionar" fica na linha recolhida: recolher e reabrir zera os campos visíveis enquanto o pai mantém `pagamentos` antigo, e o "Adicionar" mandaria um pagamento que ninguém vê. Além disso, Enter num campo dispara o `handleSubmit` atual, que limpa os três campos mesmo sem `onsubmit`. | Architect D3 (rascunho do chamador, sem `<form>` no modo embutido, lib `pagamentoRascunho.ts`); Arquivos a criar; tasks Passo 35b (novo), 42, 48 |
| R1-B2 | Correção (D1/D8) | Divisão de reserva anônima impossível no SPA: a página `dividir` é um `<form onsubmit>` e os dois `PessoaPicker` têm `required`, que vira atributo HTML do input (`PessoaPicker.svelte` l. 263). Com os dois lados vazios, o browser barra o submit antes da guarda manual que o plano ajustava. No Caixa, o `disabled={wiPessoaId === "" ...}` do "Adicionar" também segurava o walk-in anônimo e não estava no passo. Comentário de `VinculoPessoaControl` ("só alcançável por dado anterior") fica falso. | Architect D1; tasks Passo 46, 54, 55 |

### Warnings
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R1-W1 | Verificação (STATE) | O plano criava "AD-081", mas o cabeçalho do `STATE.md` diz "Próxima entrada disponível: AD-080" e não há AD-080 gravado (nem reservado por specs em andamento). | AD-081 → AD-080 em Architect D9 e tasks 60/63; Passo 63 confere e atualiza o cabeçalho |
| R1-W2 | Verificação (D8) | Na página `dividir`, os inputs que decidem quanto vai para a nova moram na coluna **Original** (`rótulo lq \| [input rq]`); a coluna Nova só exibe. Trocar a ordem das colunas por snippets deixaria os inputs em "Depois" (direita) editando "Agora" (esquerda), com o `\|` invertido. Os avisos "Lado esquerdo/direito sem valor efetivo" também ficam errados. | Architect D8 (regra da linha editável sempre à esquerda, avisos no helper); tasks 38, 55, 58 |
| R1-W3 | Correção/UX | `name: ""` do anônimo cai no topo do `localeCompare`: na ordem padrão do Caixa (`sortRows` por nome) e na ordem por nome das Reservas (`compararNome`), os anônimos do pico empurrariam as reservas nomeadas para baixo. Aplicada a mesma regra que o Architect já definia para o Relatório (nomeados primeiro, anônimos por `createdAt`). Decidido aqui por consistência com uma regra já no plano; não muda escopo. | Architect D1 + Arquivos a modificar; tasks 32, 37b (novo) |
| R1-W4 | Testes (e2e) | O §Smoke dizia "evento de hoje no padrão de `caixa-tabela`", mas esse padrão usa +7 dias, e todos os e2e calculam a data com `toISOString().slice(0, 10)` (UTC). Um evento "de hoje" semeado depois das 19h/20h em Toronto cai amanhã e o caminho 9 falha só à noite. E um evento de hoje que sobre viraria o padrão do Caixa e quebraria `caixa-tabela`/`caixa`/`caixa-produtos-inline`, que abrem `/almoco/caixa` sem `?evento=`. | Architect §Smoke (regras de seed e navegação); tasks 59 |
| R1-W5 | Completude (docs) | `docs/journeys-caixa-feijoada.yaml` e `docs/journeys-reservador-feijoada.yaml` citam a RSV-015 e o walk-in com pessoa como única fonte; `docs/user-personas.md` descreve Cozinha/Caixa sem o comportamento novo. Sem passo no plano. | Architect D9 + Arquivos a modificar; tasks Passo 63b (novo) |
| R1-W6 | Integridade | `UpdateReserva` e `SplitReserva` montam `&Reserva{...}` campo a campo (não partem de `old`) e regravam com `tx.Set(reservaData)`. O Passo 8 não mandava propagar `Anonimo`, então a primeira edição de uma anônima gravaria `anonimo: false` e a transformaria em órfã legada em silêncio. Faltavam testes de PATCH `caixa: true` que estoura vaga e de audit anônimo na edição. | Architect D1 (bullet "Campo a campo"); tasks 8, 10, 21 (g2, g3) |
| R1-W7 | Consistência entre arquivos | O Analyst §Excluído ("telas de Reservas ficam como estão", "nada muda na API de reservas") e o Delta não refletiam a revisão pós-Fase 2 (gate por fase também nas Reservas, Q6 (b), Q7 (a), Q8 (a)), que o Architect registrava só como "pontos de contradição". | Analyst §Excluído (sub-bullet de revisão); Delta §MODIFICADO (item novo de EVT-012/013 e RSV-007/024 por fase) |

### Notes
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R1-N1 | Reuso | `cozinhaPreparo.ts` já tem a constante `PESO` (adulto 1, infantil 0,5); o plano mandava "espelhar `categoriaWeight`" de novo. | Architect D6; tasks 33 |
| R1-N2 | Correção | `UpdatePools` aceita PATCH parcial; `faltaServirPorTipo` não definia pool isolada `null` em modo dia. | Architect D6 (`null` por tipo, exibido "—"); tasks 33, 52 |
| R1-N3 | UX (R3) | O Architect pedia ao Critic para conferir se a Cozinha deixa claro que "não chegaram" (infantil = 1) e "falta servir" (infantil = ½) não somam. Não deixava. | Architect D6 (legenda fixa); tasks 52 |
| R1-N4 | Correção | `UpdatePools` não tem guarda de data: com vagas abertas na véspera, o Caixa passa a gatear pelas vagas e as Reservas seguem no gate de 2 grupos. Coerente com o pseudocódigo e com a E, mas não estava registrado. | Architect §Esquema (parágrafo novo); tasks 21 (f2) |
| R1-N5 | Convenção | Comentários que ficam falsos: `Reserva.PessoaID` ("sempre não-vazio"), `ReservaPayload.WalkIn`, `SplitSide.PessoaID`, `walkinPoolUpdates` ("nunca bloqueia"); o Passo 3 falava em "modo caixa" (termo anterior ao gate por fase). | tasks 2, 3, 6 |
| R1-N7 | Correção | "Confirmar reenvia o mesmo corpo": se a operadora mexe no rascunho com a confirmação aberta, ficava indefinido se o reenvio leva o corpo antigo ou o atual, e ela poderia confirmar um estouro diferente do que viu. | tasks 47 (mudar o rascunho fecha a confirmação) |
| R1-N6 | Completude | Reservas: a confirmação interpola `r.name` (vazio no anônimo); dois snackbars dizem "cancelada"; o comentário RSV-015 do bloco fica obsoleto; o grep de validação do Passo 58 não cobria "Confirmar cancelamento". | tasks 53, 58 |

### Decisões (para o user)
| ID | Severidade | Finding | Opções | Recomendação |
|----|------------|---------|--------|--------------|
| — | — | Nenhuma decisão de verdade nesta rodada. R1-W3 (ordem dos anônimos) e R1-W2 (posição dos inputs na divisão) foram decididos aqui por aplicarem regras já presentes no plano. | — | — |

### Sobrescreve rodadas anteriores
- nenhuma

### Riscos residuais (não verificáveis offline)
- `idadeRelativa` com `setInterval` de 30 s numa tabela de ~100 linhas: re-render a cada tick é barato, mas conferir no browser que não reabre/fecha expansões nem perde foco de input (o `agora` só deve alimentar a célula Nome).
- Svelte 5 `{#snippet}` com `bind:` dentro (PessoaPicker, AnotacaoField) na página `dividir`: binds em snippet funcionam sobre estado do componente, mas confirmar no `just check` e no e2e de divisão que a troca de ordem não remonta os pickers e perde o rascunho.
- Ordem de deploy das rules de `compras` vs frontend (R8): só verificável no primeiro deploy em `test`.

### Veredito
Blockers corrigidos, verificar na próxima rodada
