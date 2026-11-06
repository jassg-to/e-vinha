# Critic Review: Seletor de evento nas telas do Almoço

> Fase 3 — Stress-test do plano, em rodadas. Rodada mais recente primeiro.

## Round 3 — 2026-10-13

**Resumo:** As correções da R2 estão certas e batem com o código atual (HEAD 0bf13c8, sem drift). R2-B1: `expansaoAbertaSuja()` (`caixa/+page.svelte:408-439`) só olha o walk-in quando `expansao?.tipo === "walkin"`, `fecharExpansao()` (`:448-458`) não zera `wi*`, e o botão da linha mostra `wiNome` (`:1200`). Então a guarda `expansaoAbertaSuja() || walkInSujo() || fundoSujo` está correta e o passo 5 do e2e é viável. R2-B2: `relatorio-financeiro.test.ts:401` existe, com `EVENTO_PASSADO` em −3 e `EVENTO_FUTURO` em +7 (`:158-162`), e o passo 17c está certo. R2-W1/W2/N2/N4 estão no lugar. Esta rodada não achou blocker. Achou uma lacuna de produto criada pela Q-A1 = (a): o rascunho do fundo de caixa **não tem como ser descartado** (R3-D1, aberta para a Liz). Também faltava e2e da recusa por fundo (R3-W1), e há três notes baratas. Lentes sem achado: Segurança, Integridade de dados no backend, Tooling/env, Deploy/CI, Contradição com AD/B, Escopo e Paralelização. Também foram conferidos sem achado: botão "Cancelar" do Dividir renderizado mesmo com a reserva indivisível (o passo 7 do e2e funciona com o item único de Bruno); `isEventoAtivo` com janela de 15 dias (o passo 10 dá banner só em P e aviso só em F); e `page.route` no mesmo molde do relatório.

### Herdado da Round 2
| Item | Resposta do user | Onde corrigido |
|------|------------------|----------------|
| — | A R2 não deixou decisão aberta. Q-A1 = (a), Q-A2 = (a) e S1–S5 foram reconfirmadas na dispatch. | — |

### Blockers (aplicados)
| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|
| — | — | Nenhum. | — |

### Warnings
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R3-W1 | Testes | A recusa da troca por fundo de caixa sujo (Q-A1 = (a)) não tinha e2e. O passo 5 testa só o walk-in, e com o walk-in sujo a recusa não prova nada sobre o fundo. | Architect §Smoke passo 5b novo (remonta em F, preenche "$20 fundo inicial" sem salvar, a troca é recusada); tasks passo 19 |

### Notes
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R3-N1 | Regras/linters | Ao sair o `evento-badge`, a regra CSS `.evento-badge` fica sem uso (Caixa `:1316`, Cozinha `:381`; aviso no svelte-check), e o import `formatDateBR` da Cozinha (`:6`, usado só no badge `:229`) derruba o `just lint` (no-unused-vars). | tasks passos 7 e 10 (remover a regra CSS e o import; Done do passo 10 com `just lint`) |
| R3-N2 | Consistência | `catalogo-pessoas-consistencia.test.ts:234` comenta "próximo evento — é o que a Caixa mostra". Com o passo 16, o comentário fica falso. | tasks passo 16; Architect, tabela de arquivos |
| R3-N3 | Correção / UX | `MSG_TROCA_RECUSADA` dizia "a edição aberta", mas a recusa também vale para o walk-in recolhido (R2-B1) e para o fundo, que não estão abertos. | Architect §1: "Salve ou descarte as alterações não salvas antes de trocar de evento." |

### Decisões (para o user)
| ID | Severidade | Finding | Opções | Recomendação |
|----|------------|---------|--------|--------------|
| R3-D1 | 🟡 | O `FundoCaixaPanel` não tem descarte. `iniHasEdits`/`finalHasEdits` só voltam a `false` ao salvar (`FundoCaixaPanel.svelte:112,131`), e digitar de novo o valor original não limpa. Com Q-A1 = (a), a troca recusada diz "salve ou descarte", mas as únicas saídas são salvar (gravando no evento atual uma contagem talvez indesejada) ou F5. Hoje isso já é verdade para o walk-in (descarte manual, campo a campo), mas lá é possível. | (a) Botão "Descartar" em cada seção do painel (re-semeia do evento, zera o sujo); (b) sem controle novo, mensagem própria para o fundo: "Salve a contagem do fundo de caixa ou recarregue a página (F5) para descartá-la."; (c) rever a Q-A1 para (b) (o fundo não bloqueia e é descartado em silêncio) | (a). **Respondida pela Liz em 2026-10-13: (a).** Aplicada em Architect §4 (botão Descartar), tabela de arquivos (`FundoCaixaPanel.test.ts` novo), §Smoke passo 5b (descarte libera a troca); tasks passos 6 e 19 |

### Sobrescreve rodadas anteriores
- R1/Fase 2, §1: o texto de `MSG_TROCA_RECUSADA` mudou (R3-N3).

### Riscos residuais (não verificáveis offline)
- Os mesmos da R2 (barreira do passo 3, `{#key $page.params.id}`, `<select value>` com opções tardias).

### Veredito
Aprovado. A R3-D1 foi respondida e aplicada nesta mesma rodada, e nenhuma decisão ficou aberta.

---

## Round 2 — 2026-10-13

**Resumo:** As correções da R1 caíram certas e batem com o código atual. O helper `assinaturaEvento` (§1b, passo 5b), o Recarregar lendo `eventoId` depois do `await`, o estado `erro`, a semente de `evento` na Cozinha, a barreira no doc do e2e passo 3, os três `toHaveURL` do Dividir (constantes `SEED_EVENTO_ID` conferidas em `caixa-split.test.ts:32` e `divisao.test.ts:37`), o passo 9b e a toolbar fixa da Folha estão no lugar. A única sobra foi a linha da tabela de arquivos do layout, ainda com `children()` (R2-N4). Esta rodada achou dois blockers. (1) O rascunho de walk-in **recolhido** escapava da guarda de troca. `fecharExpansao()` não zera os campos `wi*`, então o `resetWalkIn()` da troca descartaria em silêncio um walk-in digitado, contra o Analyst. (2) Um quarto e2e existente quebra: `relatorio-financeiro.test.ts:401` asserta o `href` do link do Caixa sem `?evento`. Os riscos que a dispatch pediu para olhar: **barreira do B5**, o raciocínio se sustenta (ver *Riscos residuais*), mas o seed não criava as Pessoas de Carla e Davi (R2-W2); **remontagem por `{#key}`**, nada novo, e o layout fica sob `eventos/[id]/reservas/` sem `+layout` concorrente em `eventos/[id]/`; **opções que chegam depois do valor**, no Caixa e na Cozinha `eventos` e `eventoId` são gravados no mesmo flush, e o relatório já usa o mesmo `<select value>`; **`$bindable` escrito por `$effect`**, tem precedente no `PaymentForm` (`dirty = $bindable(false)`, `caixa-produtos-inline`), que passa no svelte-check, e são primitivos reatribuídos, não objetos mutados, então `ownership_invalid_mutation` não se aplica. Lentes sem achado: Segurança, Integridade de dados no backend (nenhuma escrita nova), Tooling/env, Deploy/CI, Contradição com AD/B (nenhum B ativo; AD-075 confirma que `event_busy` renderiza sem subset), Escopo, Paralelização.

### Herdado da Round 1
| Item | Resposta do user | Onde corrigido |
|------|------------------|----------------|
| — | A R1 não deixou decisão aberta. Q-A1 = (a) e Q-A2 = (a) já estavam aplicadas, e S1–S5 foram reconfirmadas na dispatch. | — |

### Blockers (aplicados)
| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|
| R2-B1 | Correção | O rascunho de walk-in sobrevive com a expansão recolhida. O caso 2 do `tentarAbrir` (segundo clique em "+ Novo pedido") chama `fecharExpansao()`, que zera só `ed*`, e o botão da linha permanente passa a mostrar o `wiNome` (`caixa/+page.svelte:448-458, 1194-1200`). `expansaoAbertaSuja()` só olha o walk-in com `expansao?.tipo === "walkin"`, então a troca seria aceita e o `resetWalkIn()` do `ativarEvento` descartaria o rascunho sem aviso. Viola o Analyst/Caixa ("walk-in com alterações não salvas … recusar a troca"). | Architect §4 (`walkInSujo()` extraído e usado na guarda; scroll até `.tr-walkin`), tabela de arquivos e §Smoke passo 5 (nova tentativa com o walk-in recolhido); tasks passos 8 e 19 |
| R2-B2 | Completude / e2e | `relatorio-financeiro.test.ts:401` asserta `href="/almoco/relatorio-financeiro"` no link do Caixa. Com o Caixa no padrão (`e2e-relfin-passado`, −3, contra +7), o `href` ganha `?evento=` e o teste quebra. A lista de e2e afetados da R1 não o tinha. | Architect §Smoke (e2e existentes) e tabela de arquivos; tasks passo 17c novo |

### Warnings
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R2-W1 | Testes | O smoke localiza o seletor com `getByLabel("Evento")`, que casa por substring sem caixa, incluindo `aria-label`. No Caixa colide com a tabela `aria-label="Reservas do evento"` (`:882`), na Cozinha com o `LoadingFeedback` "Carregando evento…" e nas Reservas com o link "Voltar — Evento" do `PageHeader`. O resultado é strict mode violation logo no passo 1. | Architect §Smoke (bloco "Localizador do seletor": `getByLabel("Evento", { exact: true })`); tasks passo 19 |
| R2-W2 | Testes | O passo 3 espera ver "Davi Seletor E2E" na tabela, mas o seed só criava as Pessoas Ana e Bruno. O nome vem da resolução por `api.getPessoa`, então sem a Pessoa a barreira (a) nunca fecharia. | Architect §Smoke (seed com as quatro Pessoas); tasks passo 19 |

### Notes
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R2-N1 | Correção | Na Cozinha, a semente da lista (R1-B4) traz pools do momento do mount. Se as reservas de B chegam antes do doc, a tela mostra por milissegundos modo e pools possivelmente defasados. O id está certo, e nenhuma escrita vai para o evento errado. | Registrado como Architect §Riscos R9 e aceito. Destravar só no doc travaria a tela quando o doc some (`subscribeEvento` ignora `!snap.exists()`) |
| R2-N2 | Testes | O passo 9 conferia a impressão em P, que é o padrão. Lá o aviso não é renderizado e `toBeHidden()` passaria sem provar o S5. | Architect §Smoke passo 9 (impressão conferida em F, com o aviso visível antes); tasks passo 19 |
| R2-N3 | Correção | Os guards de `(app)` e `(print)` redirecionam ao login só com o `pathname`, então um link com `?evento=` aberto sem sessão cai no padrão. | Registrado como Architect §Riscos R10. Pulado: o limite já existe no relatório e mexer no redirect de login afeta todas as rotas (fora do escopo) |
| R2-N4 | Consistência | A tabela *Arquivos a criar* ainda mostrava `{@render children()}` no layout. O R1-N7 só tinha corrigido §8 e o passo 12. | Architect, tabela de arquivos |

### Decisões (para o user)
| ID | Severidade | Finding | Opções | Recomendação |
|----|------------|---------|--------|--------------|
| — | — | Nenhuma. O R2-B1 aplica a regra que o Analyst já pede para o walk-in, sem escolha nova. | — | — |

### Sobrescreve rodadas anteriores
- R1, §Smoke passo 5: "Depois fecha a expansão para limpar" foi substituído. Recolher a expansão não limpa o rascunho do walk-in (R2-B1). O passo agora recolhe e tenta de novo, e a limpeza é o `page.goto` do passo 6.
- R1, §Smoke passo 9: a checagem de impressão passou de P para F (R2-N2).

### Riscos residuais (não verificáveis offline)
- **Barreira do e2e passo 3:** o raciocínio se sustenta. O SDK aplica cada snapshot global do watch stream a todas as queries ativas do cliente na mesma passada, e o Svelte só faz flush depois. Se o listener de F tivesse vazado, o commit (b) já teria sido aplicado a `reservasRaw` quando o chip `T: 7` do commit (c) aparece, e nada de P reescreve `reservasRaw` depois de (c). Confirmar no primeiro run. Se ficar instável, vale o plano B da R1.
- **`{#key $page.params.id}`:** confirmar no e2e passo 10 (`goBack`) e nos smokes de reservas, nova reserva e divisão, como na R1.
- **`<select value>` com opções tardias e `$bindable` via `$effect`:** rebaixados de risco, com precedente no código (ver Resumo). O e2e passo 1 e o `just check` confirmam.

### Veredito
Blockers corrigidos, verificar na próxima rodada

## Round 1 — 2026-10-13

**Resumo:** O plano está bem ancorado no código real. Os símbolos, paths e moldes citados existem (`replaceState`/`seq` do relatório, `iniciarListeners`, `semearIdentidades`, `expansaoAbertaSuja`, `$page.params.id` em `const` nas quatro páginas de `eventos/[id]/reservas/`), e o diagnóstico do `{#key}` no layout das Reservas está correto. Os problemas estão nas bordas da troca. (1) A Cozinha destrava `carregando` no primeiro snapshot e não zerava `evento`, o que abria uma janela para gravar pools no evento anterior. (2) O Recarregar com `await refreshToken()` podia religar o evento antigo se o id fosse capturado antes do `await`. (3) A falha de `listEventos` deixava o Caixa e a Cozinha presos no spinner. (4) O smoke de "isolamento ao vivo" passaria mesmo com um listener vazado, porque cada listener reescreve `reservasRaw` inteiro e quem chega por último ganha. (5) Três asserções de e2e existentes (`/almoco\/caixa$/`) quebram com a volta do Dividir levando `?evento`. Resposta à pergunta do arquiteto (R1): **sim, extrair `$lib/realtime/assinaturaEvento.ts`**, porque a guarda de geração não é verificável por e2e. Lentes sem achado: Segurança (rotas, guards e rules intactos; ids da URL só chegam ao Firestore depois de validados contra a lista), Integridade de dados no backend (nenhuma escrita nova), Tooling/env, Deploy/CI, Contradição com AD/B (nenhum B ativo; AD-005, AD-030/031, AD-034 e AD-043 respeitados), Escopo (sem scope creep; mobile/desktop conferem com o Analyst).

### Herdado da Round 0 (decisões da Fase 2)
| Item | Resposta do user | Onde corrigido |
|------|------------------|----------------|
| Q-A1 (rascunho do fundo de caixa bloqueia a troca no Caixa) | (a) conta, troca recusada com aviso (Liz, 2026-10-12) | Architect §4 (`escolherEvento`) e §Riscos marcados como escolhidos; tasks passo 6 sem o ramo condicional |
| Q-A2 (bloquear a troca no Caixa durante gravação em voo) | (a) seletor desabilitado enquanto salva (Liz, 2026-10-12) | Architect §4 e §Riscos; tasks passo 8 |

### Blockers (aplicados)
| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|
| R1-B1 | Testes | A regra do Analyst "listeners do evento anterior são encerrados antes dos do novo" e a guarda de geração (camada b do R1) não tinham teste capaz de detectar violação: a lógica ficava inline em duas páginas (6 callbacks cada), e o e2e não distingue (ver R1-B5). É a resposta à pergunta do arquiteto: extrair o helper. | Architect §1b novo (`criarAssinaturaPorEvento` → `{ trocar(iniciar), encerrar }`, puro, sem `firebase/*`), §4 passos 1–4 reescritos sobre ele, §6, §Riscos R1 marcado como resolvido, tabela de arquivos; tasks passo 5b novo, passos 7 e 10 |
| R1-B2 | Correção | Recarregar (Caixa e Cozinha) faz `await refreshToken()` com o seletor habilitado. Com o id capturado antes do `await`, uma troca no meio religaria o evento **anterior**: o seletor mostraria B, os listeners e `evento.id` (fonte das escritas) seriam de A. Viola "a tela nunca pode mostrar um evento e gravar em outro". | Architect §4 (Recarregar: `eventoId` lido depois do `await`, com justificativa) e §6; tasks passos 7, 10 e 22 (nota na convenção) |
| R1-B3 | Correção | O plano tinha estados `carregando`/`sem-eventos`/`nao-encontrado`/`ok`, mas nenhum para a falha de `listEventos` no mount. O Caixa e a Cozinha ficariam em `carregando` para sempre, regressão do R2-B5 da P11 (hoje o catch destrava os flags). | Architect §1 (`MSG_ERRO_EVENTOS`), §4 (estado `erro`, mount e estados de tela), §6; §Smoke (describe com `page.route` → 500); tasks passos 2, 7, 10 e 19 |
| R1-B4 | Integridade (frontend) | A Cozinha põe `carregando = false` no **primeiro** snapshot (reservas ou doc). O plano só zerava `erroListener`/`carregando` na troca. Se as reservas de B chegassem antes do doc de B, a tela mostraria B com o modo e as pools de A, e "+/−"/"Abrir o dia" gravariam em **A** (`atualizarPool`/`abrirDia` leem `evento.id`). | Architect §6 (zera `reservas`, `produtos` e semeia `evento` da lista antes de reassinar); tasks passo 10 |
| R1-B5 | Testes | O e2e passo 3 ("Carla em F, depois Davi em P, espera Davi, Carla ausente") passa **com** o vazamento. Cada listener substitui `reservasRaw` inteiro, então o snapshot de P (Davi), que chega depois, apaga a evidência de Carla. Falso conforto exatamente no risco central. | Architect §Smoke passo 3 redesenhado: Davi em P → Carla em F → barreira no **doc** de P (pools = 7, espera o chip `T: 7`, que não reescreve `reservasRaw`) → Carla ausente → pools de P de volta a `null` para o passo 8; tasks passo 19 |
| R1-B6 | Completude / e2e | `caixa-split.test.ts:234`, `divisao.test.ts:222` e `:305` assertam `toHaveURL(/\/almoco\/caixa$/)`. Com `voltarHref` = `/almoco/caixa?evento=…` (passo 9), as três quebram. O plano listava os dois arquivos só como "verdes" no passo 12. | Architect §Smoke (e2e existentes afetados) e tabela de arquivos; tasks passo 17b novo; Done do passo 12 ajustado |

### Warnings
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R1-W1 | Correção | Em `nao-encontrado`, o plano não dizia o que vale `eventoId`. Se ficasse o id inválido da URL, o `<select>` receberia `value="nao-existe"` sem opção correspondente (o navegador mostra vazio, não o placeholder; o e2e passo 6 falharia) e os links levariam `?evento=nao-existe`. Faltava também levar `estadoSelecao` a `"ok"` ao escolher a partir de `nao-encontrado`, senão o `EmptyState` continuaria na tela com os listeners ligados. | Architect §3 (regra "selecionadoId só aponta para evento resolvido" + "escolher a partir de um estado sem seleção"), §4 e §6 (`estadoSelecao = "ok"`), §7 (`evento?.id ?? null` na Folha); tasks passos 7, 8, 10 e 11 |
| R1-W2 | Correção | Analyst/Cozinha: "quando há um salvamento em andamento, a troca deve esperar o fim ou ser bloqueada". O `ProdutosManager` grava com o próprio `submitting`, invisível à página. O plano só bloqueava com `salvando` (pools). | Architect §6 (`$bindable` `salvando` no `ProdutosManager`, guarda `salvando || produtosSalvando`), tabela de arquivos, dependências e paralelização; tasks passo 9b novo e passo 10 |
| R1-W3 | Correção / UX | Na Folha, a `.toolbar` (onde o plano põe o seletor) só existe no ramo `{:else}` do `{#if carregando}`. Cada troca e cada Atualizar desmontariam e remontariam o seletor (perde o foco e some durante a carga). O relatório financeiro deixa a toolbar sempre renderizada. | Architect §7; tasks passo 11 |

### Notes
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R1-N1 | Correção | `bind:sujo`/`bind:salvando` guardam o último valor de uma instância desmontada (ex.: Recarregar durante uma gravação do fundo). A instância nova reescreve no primeiro `$effect`, mas zerar no `ativarEvento` é mais barato que depender disso. | Architect §4 passo 1 (`fundoSujo`/`fundoSalvando`), §6 (`produtosSalvando`); tasks passos 7 e 10 |
| R1-N2 | Encaixe | `ativarEvento` zera `snapshotChegou`, então o `{#if carregando}` já desmonta tabela e painel na troca. O `{#key eventoId}` fica redundante na prática, mas é mantido como defesa explícita. O seletor tem que ficar fora do `{#if carregando}`. | Architect §4 (nota na posição do seletor); sem mudança de abordagem |
| R1-N3 | Completude | A posição da faixa única de avisos nas Reservas não estava definida (hoje os banners ficam acima do `PageHeader`). | Architect §8 (logo abaixo do seletor; ícone `warning` com "muito longe", senão `info`); tasks passo 13 |
| R1-N4 | Testes | Nenhum arquivo de `frontend/e2e/` importa de `$lib`. O alias é do Vite, e `eventoSelecao.ts` importa `$lib/format`, então "ler as strings de `$lib` quando funcionar" não funciona. | Architect §1 e §Smoke (literais com comentário); tasks passo 19 |
| R1-N5 | Testes | Os casos de `textoAvisoReservas` não incluíam "só banner Há reservas abertas" nem "só muito longe" (selecionado = padrão), que são os casos mais comuns na tela. | tasks passo 3 |
| R1-N6 | Consistência | "Terceiro uso do molde `replaceState`/`seq`": pela frontend-svelte.md §1, o relatório financeiro é o **primeiro** uso de shallow routing, e esta feature é o segundo. | Architect (linha da convenção na tabela de arquivos); tasks passo 22 |
| R1-N7 | Encaixe | Os layouts do repo usam `{@render children?.()}`. O plano usava `children()`. | Architect §8; tasks passo 12 |

### Decisões (para o user)
| ID | Severidade | Finding | Opções | Recomendação |
|----|------------|---------|--------|--------------|
| — | — | Nenhuma decisão nova. Q-A1/Q-A2 já respondidas. A extração do helper (R1) era escolha entre implementações equivalentes e foi decidida aqui. | — | — |

### Sobrescreve rodadas anteriores
- Nenhuma (primeira rodada). Sobre a Fase 2: a camada (b) do R1 do Architect, antes "guarda `minha !== geracao` inline na página, sem teste unitário", passa ao helper `assinaturaEvento.ts` com Vitest (R1-B1). O texto antigo do R1 foi substituído por "Resolvido na Critic R1".

### Riscos residuais (não verificáveis offline)
- **Barreira do e2e passo 3:** supõe que o SDK do Firestore emite snapshots de listeners distintos do mesmo cliente num ponto consistente do watch stream, de modo que o chip `T: 7` (commit posterior) só aparece depois de qualquer snapshot do commit de Carla. Confirmar no primeiro run. Se ficar instável, a trava continua sendo o Vitest do helper, e o passo 3 rebaixa a asserção negativa para um comentário.
- **`{#key $page.params.id}` com `$app/stores`** remontando a página na navegação para a mesma rota com outro parâmetro e no `goBack()`: confirmar no e2e passo 10 e nos smokes de reservas, nova reserva e divisão.
- **Svelte 5 `<select value>` com opções que chegam depois do valor** (o seletor monta antes de `listEventos` responder): o relatório já usa o padrão e funciona, mas conferir no passo 1 do e2e que o padrão aparece selecionado.
- **`$bindable` escrito por `$effect` no filho** (`FundoCaixaPanel`, `ProdutosManager`): confirmar que o `svelte-check` não acusa `ownership_invalid_mutation` nem um aviso equivalente.

### Veredito
Blockers corrigidos, verificar na próxima rodada
