# Critic Review: Lançamento do Almoço: correções do pico e do caixa

> Fase 3 — Stress-test do plano, em rodadas. Rodada mais recente primeiro.

## Round 3 — 2026-12-04

**Resumo:** Os três blockers da rodada 2 conferem com o código. R2-B1: `podeSalvar` (edição, l. 66-70) e `podeConfirmar` (divisão, l. 228-235) estão nas linhas citadas e os Passos 54/55 os nomeiam; o `VinculoPessoaControl` da edição não passa `required` ao picker interno e só muda `pessoaId` ao escolher, e `patchPessoaId("", "")` devolve `undefined`, então a anônima salva sem mandar `pessoaId`. R2-B3: os outros testes unit com `NewService(nil)` que chamam `UpdateReserva`/`SplitReserva` (`reserva_service_test.go`, `split_service_test.go`, `reserva_handler_test.go`) voltam na validação estrutural antes da tx; os testes de `CreateReserva` com pessoa vazia não mandam `walkIn` e seguem com 400 pré-I/O. R2-B2 está certo em `modulo.go`, mas incompleto: o inventário é lido também por `verificarAlvo`, cujo teste unit fixa 9 descritores e ficaria vermelho, e a limpeza dos testes de reset tem a lista de subcoleções fixa (R3-B1). Mais: o Passo 26 mandava os payloads para `types.ts`, mas eles moram em `api.ts`, e `DeleteEventoResult` não existe no SPA; o Caixa não zeraria `compras` na troca de evento e o tratamento de erro do listener era ambíguo, com a Diferença errada sem aviso; e o exemplo de `mensagemEstouros` contradizia a ordem fixa. Nos pontos ambíguos (Complex): gate por fase e importador conferidos de novo (`executor_almoco` com `Force: true`; `reserva_walkin_integration_test.go`, não citado antes, usa evento em +1 dia sem `walkIn`, fica no gate de 2 grupos e não muda de sentido); os 409 de pessoa duplicada esperados por mensagem exata nos testes de integração usam data futura sem `walkIn` e continuam com a mensagem de hoje; AD-080 continua livre depois do `d052d0b`. Lentes sem achado: Segurança, Integridade (AD-002), Tooling/env, Deploy/CI, Contradição com STATE/memória.

### Herdado da Round 2
| Item | Resposta do user | Onde corrigido |
|------|------------------|----------------|
| — | Nenhuma decisão aberta na rodada 2 | — |

### Verificação dos blockers da Round 2
| ID | Estado | Evidência |
|----|--------|-----------|
| R2-B1 | Corrigido | `[reservaId]/+page.svelte` l. 66-70 e `dividir/+page.svelte` l. 228-235 batem com Architect D1 e tasks 54/55 |
| R2-B2 | Corrigido em `modulo.go`, incompleto | ver R3-B1 |
| R2-B3 | Corrigido | nenhum outro teste com cliente nil chega à checagem movida para a tx |

### Blockers (aplicados)
| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|
| R3-B1 | Verificação (D5, item 11) / Testes | `importacao/executar_test.go`, `TestVerificarAlvo_EstadoAntes_ContaTodosOsDescritores`, compara `len(estado.ContagensModulos)` com um `esperado` de 9 entradas. `verificarAlvo` conta todo descritor de todas as fontes, então o descritor de `compras` do Passo 16b leva a 10 e `just test` fica vermelho (o Done do 16b pedia `just test` verde e não citava esse teste). `limparParaReset` (`reset_integration_test.go` l. 47) limpa por collection group só `reservas` e `produtos`, e compras órfãs de uma execução anterior sobrariam no emulador. | tasks 16b; Architect D5 + Arquivos a modificar |

### Warnings
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R3-W1 | Verificação (paths) | O Passo 26 punha `CreateReservaPayload`/`UpdateReservaPayload` e `DeleteEventoResult` em `types.ts`. Os payloads moram em `api.ts` (l. 207, 222), e `deleteEvento` devolve um tipo inline (l. 530-534); não há `DeleteEventoResult` no SPA. `RawReserva` é `Omit<Reserva, ...>` e herda `anonimo` sozinha. | tasks 26, 27; Architect Arquivos a modificar + Dependências (27 antes de 46 e 54) |
| R3-W2 | Correção (D5, Caixa) | `ativarEvento` zera `reservasRaw`, `produtos` e os flags do fundo na troca de evento; o Passo 50 não zerava `compras`, então a Diferença do evento novo somaria as compras do anterior até o primeiro snapshot, e para sempre se o listener falhasse (R8, `permission-denied` antes do deploy das rules). "Mesmo tratamento de erro" era ambíguo: reservas mostram banner e "Recarregar"; produtos falham em silêncio, o que deixaria a Diferença errada sem aviso. O `disabled` do `SeletorEvento` (l. 988-991) é um terceiro lugar, separado de `escolherEvento`, que precisa do `salvando` das compras. | tasks 50; Architect D5 (Realtime, UI do Caixa) |
| R3-W3 | Consistência (D2) | D2 fixa a ordem "pessoa duplicada, vagas, produtos", mas o exemplo de `mensagemEstouros` punha a pessoa duplicada por último. O Passo 17 trava o texto exato. | Architect D2 (exemplo reordenado, nota) |

### Notes
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R3-N1 | UX (D3/D1) | O "Adicionar" do walk-in fica na linha recolhida. Com a expansão fechada, as recusas "Confira o valor do pagamento." e "Escolha a pessoa na lista..." apontariam para campos fora da tela. | tasks 48 (abre a expansão do walk-in nessas recusas) |
| R3-N2 | Correção (D1) | Na edição de uma anônima (página e Caixa), abrir "Vincular", digitar e salvar sem escolher mantém a reserva anônima e descarta o texto, porque o picker do `VinculoPessoaControl` é interno. | Pulado: é o mesmo comportamento do "Trocar" de hoje numa reserva com pessoa, nada é perdido além da intenção, e expor o rascunho do picker exige prop nova num componente compartilhado |
| R3-N3 | Convenção | Os comentários de `CreateReservaPayload` ("pessoaId passa a ser OBRIGATÓRIO") e `UpdateReservaPayload` ("o servidor sempre devolve 400") em `api.ts` ficariam falsos. | tasks 27 |

### Decisões (para o user)
| ID | Severidade | Finding | Opções | Recomendação |
|----|------------|---------|--------|--------------|
| — | — | Nenhuma. R3-W2 (erro do listener de compras com banner) aplica o que o Architect §Modelo de dados já dizia ("trata como os outros listeners: snackbar + Recarregar"). | — | — |

### Sobrescreve rodadas anteriores
- R2-B2 dizia que o descritor em `modulo.go` e a semeadura em `reset_integration_test.go` bastavam para o `just test`. Faltavam `executar_test.go` e `limparParaReset`. Estado final no Passo 16b.

### Riscos residuais (não verificáveis offline)
- Os das Rounds 1 e 2 continuam.
- `erroListener` é compartilhado: os callbacks de sucesso de evento e reservas o zeram a cada snapshot, então um erro só do listener de compras pode sumir do banner no próximo snapshot dos outros (mesma limitação que já existe entre reservas e evento). Conferir no browser com as rules de `compras` ausentes; o snackbar aparece de qualquer jeito.

### Veredito
Blockers corrigidos, verificar na próxima rodada

---

## Round 2 — 2026-12-04

**Resumo:** As correções da rodada 1 estão de pé no spec: o rascunho do pagamento é do chamador e o Caixa não tem `<form>` (o modo embutido sem submit é suficiente); `required` sai dos pickers do walk-in e da divisão de anônima; a regra "linha editável sempre à esquerda" da divisão bate com o markup atual; `Anonimo` está nos literais campo a campo de `UpdateReserva`/`SplitReserva`; AD-080 continua livre no `STATE.md`; o e2e roda com `workers: 1` e `timezoneId: America/Toronto`, então a limpeza no `beforeAll`/`afterAll` basta para isolar o evento de hoje. Nos pontos ambíguos (Complex), achei três blockers de verificação. (1) O anônimo continua impossível em duas telas por um `$derived` de `disabled` que exige pessoa (`podeConfirmar` na divisão, `podeSalvar` na edição), que os passos não citavam. (2) A constante nova `ComprasSubcollection` derruba `TestModulos_InventarioCobreTodaColecaoDeDominio` do importador e deixaria compras órfãs no reset. (3) Dois testes unit de PATCH com `NewService(nil)` entrariam em `RunTransaction` com cliente nil quando a checagem de pessoa for para dentro da tx. Mais: a guarda de anonimato por engano ignorava o telefone digitado, as linhas de pagamento da divisão ficariam invertidas pelo Caixa, a expansão de remoção herdaria o `pagamentoSujo` velho e a jornada da Cozinha ficou de fora dos docs. Gate por data: o pseudocódigo bate com o código (`todayToronto`, `ev.Date` ISO, `checkEditWindow` antes; importador com `Force: true`); os testes de integração existentes usam datas futuras (+1, +30) e não mudam de sentido; nenhum componente do SPA bloqueia item ou produto esgotado no cliente. Lentes sem achado: Segurança, Tooling/env, Deploy/CI, Contradição com STATE/memória.

### Herdado da Round 1
| Item | Resposta do user | Onde corrigido |
|------|------------------|----------------|
| — | Nenhuma decisão aberta na rodada 1 | — |

### Blockers (aplicados)
| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|
| R2-B1 | Verificação (D1) | Além das guardas manuais, os botões têm `$derived` de `disabled` que exigem pessoa: `podeConfirmar` na página `dividir` (l. 228-235, `leftPessoaId !== "" && rightPessoaId !== ""`) e `podeSalvar` na edição `[reservaId]/+page.svelte` (l. 66-70, `pessoaId !== ""`). Os Passos 54/55 só citavam a guarda (e o `required`): com original/reserva anônima, "Confirmar divisão" e "Salvar" ficariam desabilitados e o anônimo continuaria impossível nessas telas. Mesma classe da R1-B2. | Architect D1 (bullet novo) + Arquivos a modificar; tasks 54, 55 |
| R2-B2 | Verificação (D5, item 11) | `importacao/modulo_test.go` (`TestModulos_InventarioCobreTodaColecaoDeDominio`) falha para toda constante de coleção exportada pelo pacote `almoco` fora de `DescritoresPorFonte`. O Passo 11 cria `ComprasSubcollection` e nada a registrava: `just test` vermelho, e o reset do módulo Almoço deixaria `eventos/{id}/compras` órfãs. | Architect D5 + Arquivos a modificar + Dependências/Trilha B; tasks Passo 16b (novo) |
| R2-B3 | Testes (D1) | `TestUpdateReserva_PessoaIdNull_Returns400` e `..._PessoaIdVazio_Returns400` (`reserva_service_test.go`) usam `NewService(nil)` e esperam 400 pré-I/O. Com a checagem movida para dentro da tx (D1), entrariam em `s.fs.RunTransaction` com cliente nil e derrubariam o binário de teste do pacote com panic no Passo 8. O Passo 20 só olhava testes de integração. | Architect Arquivos a modificar; tasks 8 (remove os dois, coberto pelo 21 (c)) |

### Warnings
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R2-W1 | Correção (D1) | A guarda contra anonimato por engano olhava só `wiNome`. O `PessoaPicker` manda telefone, `@usuário` e `ig:` para `contact` com `name` vazio (`destino()`, l. 148-161): quem buscou pelo telefone e não escolheu ninguém criaria um anônimo em silêncio. Na divisão de anônima, o plano tirava `requireVinculo` e não tinha guarda nenhuma para lado digitado sem escolher. | Architect D1 (texto do snackbar ajustado); tasks 46, 55 |
| R2-W2 | Correção (D8) | A seção Pagamentos da divisão fica fora das colunas, mas cada linha é `método lq → [input rq]` (original à esquerda). Pelo Caixa, com "Agora" (nova) à esquerda, ficaria invertida, mesma falha da R1-W2. Os aria-labels do input de pagamento e da cobrança extra também dizem "para a nova reserva" e não estavam no helper. | Architect D8; tasks 38, 55, 58 |
| R2-W3 | Consistência entre arquivos | Arquivos a modificar ainda descrevia o `PaymentForm` com bindables `pagamentos`/`valido`, o desenho que a R1-B1 trocou pelo `rascunho` do chamador. | Architect Arquivos a modificar |
| R2-W4 | Correção (D4) | `expansaoAbertaSuja()` devolve `pagamentoSujo` para todo tipo que não é edição nem walk-in, e `pagamentoSujo` não é zerado por `fecharExpansao` (guarda o último valor do `PaymentForm` desmontado). A expansão `"remocao"` cairia nesse ramo e poderia travar troca de evento ou abertura de outra expansão. Faltavam também o destaque da linha e o lock de `emAndamento` durante o delete (é o que faz `escolherEvento` recusar a troca). | tasks 49 |
| R2-W5 | Completude (docs) | `docs/journeys-cozinha-feijoada.yaml` diz que walk-in com pool 0 é aceito porque "UI avisa mas API decrementa" (EVT-019 antiga, l. 22) e o cenário do dia (l. 58-64) não tem "falta servir". O Passo 63b cobria só as jornadas do Caixa e do Reservador. | Architect D9 + Arquivos a modificar; tasks 63b |

### Notes
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R2-N1 | Correção (D2) | D2 dizia que a Q6 (b) "muda só na edição" porque a criação tem `Δ ≥ 0`. Com `Δgrupo = 0` muda também: reserva só vegana com carne negativa deixa de receber 409 de carne. Coerente com a Q6 (b), mas sem teste. | Architect D2; tasks 21 (e6) |
| R2-N2 | Verificação | D2 dizia que `MOTIVO_PESSOA_DUPLICADA` "continua servindo às telas de Reservas"; o único consumidor é o Caixa. A constante fica (teste + espelho Go usado pelo importador), mas os comentários de `vinculoMensagens.ts` e `service.go` ficariam falsos. | Architect D2 + Arquivos a modificar; tasks 47 |
| R2-N3 | Convenção | Passo 50 não dizia que o listener de compras entra no `assinatura.trocar` com `vivo()` (frontend-svelte.md, seleção de evento). | tasks 50 |
| R2-N4 | Correção | Audits da divisão montam o texto com o nome; lado anônimo sairia com nome vazio. | tasks 10 |

### Decisões (para o user)
| ID | Severidade | Finding | Opções | Recomendação |
|----|------------|---------|--------|--------------|
| — | — | Nenhuma. R2-W1 (guarda olhando também o contato) e R2-W2 (linhas de pagamento) aplicam regras que o plano já tinha. | — | — |

### Sobrescreve rodadas anteriores
- R1-B2 dizia que `required` **e** `requireVinculo` dos pickers da divisão valem só para original não anônima. Agora só o `required` sai; `requireVinculo` fica (aviso visual), com a guarda nova de lado digitado sem escolher (R2-W1). Estado final em Architect D1 e Passo 55.
- R1-B2 trazia o snackbar `"Escolha a pessoa na lista ou apague o nome para registrar sem pessoa."`; passa a `"... apague o que foi digitado ..."`, porque a guarda agora cobre o contato.

### Riscos residuais (não verificáveis offline)
- Os da Round 1 continuam (re-render do `agora` a cada 30 s, `bind:` dentro de `{#snippet}` na divisão, ordem de deploy das rules de `compras`).
- `seedModuloAlmoco` em `importacao/reset_integration_test.go` ganha compras: conferir no `just test-emu` que a contagem do registro de execução (`apagados`) por coleção bate.

### Veredito
Blockers corrigidos, verificar na próxima rodada

---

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
