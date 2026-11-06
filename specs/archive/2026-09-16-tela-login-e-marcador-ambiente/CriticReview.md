# Critic Review: Tela de login — identidade da casa e marcador de ambiente

> Fase 3 — Stress-test do plano, em rodadas. Rodada mais recente primeiro.

## Round 2 — 2026-10-09

**Resumo:** os 8 warnings da rodada 1 (escolha da Liz: todos) aplicaram limpo e não introduziram contradição com os blockers R1-B1..B3. Três deles tinham opções, e a escolha foi a que mantém prod pixel-idêntico e não mexe no que o Delta marca como NÃO MUDA. **W2:** o `.resumo` desconta só a faixa, sem os 64px da AppBar. **W3:** muda o Done do P12, sem reordenar passos. **W4:** opção (a), a videira não passa sob o rodapé. Releitura fresca contra o codebase:
- Os `.env` da máquina confirmam o Done novo do P12. Nem `.env.development` nem `.env.development.local` declaram `VITE_AMBIENTE` hoje.
- `playwright.config.ts` usa `["html", { open: "never" }]` sem `outputFolder`, então o `PLAYWRIGHT_HTML_OUTPUT_DIR` do R1-B3 vale de fato.
- Os outros `position: fixed` estão cobertos: `.menu-backdrop` e `.scrim` são `inset: 0` com z 900, abaixo da faixa (1000), e servem como overlay de clique. O `.sidebar` já está na tabela de D4. O `.snackbar-host` fica ancorado em `bottom`.
- Toda menção ao subset `&text=` no repo tem passo: P32, P34–P37 (incluindo o `docs/ux/results.md` do W6).

Lentes sem achado: Firestore, backend, integridade de dados, segurança, CORS, deploy/CI (R1-B3 conferido de novo), escopo e contradição com AD/memória. O STATE.md ainda diz "Próxima entrada disponível: AD-074". Nenhum blocker novo.

### Herdado da Round 1
| Item | Decidido por | Onde corrigido / por que pulado |
|------|--------------|---------------------------------|
| R1-W1 | Liz (todos os W) | Architect D8 ("Origem do app": lista fechada de exceções do auth Firebase, verificação só sob emulador/Desktop Chrome) + risco 2 marcado resolvido; Analyst, sub-item do critério de aceite da videira |
| R1-W2 | Liz | Architect D4 (linha nova na tabela de consumidores + parágrafo *`.resumo` e a AppBar*), Arquivos a modificar, Dependências, Paralelização; tasks **P16b** novo. Opção escolhida: descontar só a faixa. A sobreposição com a AppBar é preexistente e fica fora de escopo, porque somar 64px mudaria prod |
| R1-W3 | Liz | tasks P12 Done: espera "Ambiente não identificado". "Ambiente local" é conferido no P24. Sem reordenar passos |
| R1-W4 | Liz | Opção (a). Architect D7 (bullet *A marca-d'água não passa sob o rodapé*) + linha 2 da tabela do e2e (bounding box em 390×844 e 1280×800); tasks P19 (CSS do `bottom`) e P28 (asserção da linha 2) |
| R1-W5 | Liz | Architect D4 (altura literal no componente; só consumidores leem a variável; parágrafo *Degradação sem `:has()`* com Firefox < 121) + risco 4; tasks P9 |
| R1-W6 | Liz | Architect Arquivos a modificar (`docs/ux/results.md`); tasks P37 estendido, Done `grep -rn "&text=" docs/ux/` sem match |
| R1-W7 | Liz | Architect linha 7 da tabela do e2e (largura é a asserção principal; auxiliar = `FontFace` com `status === "loaded"`; `document.fonts.check` proibido); tasks P28 |
| R1-W8 | Liz | Architect Arquivos a modificar (`git-workflow.md`); tasks P31 (exceção explícita à regra "nunca de literais no workflow", citando AD-074) |
| R1-N1..N8 | Liz (não escolhidas) | Não aplicadas. Seguem listadas na Round 1 |

### Blockers (aplicados)
| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|
| (nenhum) | n/a | n/a | n/a |

### Warnings (para o user escolher)
| ID | Lente | Finding | Mudança sugerida |
|----|-------|---------|------------------|
| R2-W1 | Correção (efeito do R1-W4) | A fórmula do `bottom` da videira no P19 ("padding inferior + altura da linha do rodapé + `gap`, em `calc()`") não é exprimível como está. O `.dark-footer` não declara `line-height` (herda `normal`, que depende da fonte), e nenhum CSS em `global.css` ou nos estilos do m3-svelte fixa o valor. O desktop tem `gap: 0` com `space-between` e padding `2.5rem`. O mobile tem `gap: 1.5rem` e padding-bottom `1.75rem`. O Coder pode gastar iterações tentando um `calc` exato. | No P19, trocar "calculado" por "offset com folga" (ex.: `bottom: calc(<padding-bottom do breakpoint> + 1.5rem)`, valor por breakpoint). A asserção de bounding box do e2e #2 é o árbitro. Não tocar o `line-height` do rodapé (NÃO MUDA). |

### Notes (para o user escolher)
| ID | Lente | Finding | Mudança sugerida |
|----|-------|---------|------------------|
| R2-N1 | Testes (efeito do R1-W5) | A expressão `calc(1.5rem + env(safe-area-inset-top, 0px))` agora vive em dois lugares: a regra `:has` do P4 e a altura literal do P9. Se divergirem, os consumidores descontam um valor diferente da altura real da faixa, e o erro é de poucos px, só visual. | Acrescentar ao P20 (sentinela) um item (d): a expressão do `height` em `MarcadorAmbiente.svelte` é idêntica à de `--ambiente-faixa-altura` em `:root:has(.marcador-ambiente)` no `global.css`. |
| R2-N2 | Completude (efeito do R1-W5) | O P32 (convenção do marcador em frontend-svelte.md) diz que "toda tela nova com `100dvh`/sticky/fixed-top desconta a variável", mas não registra que o **próprio** `MarcadorAmbiente` não pode lê-la. Um refactor futuro "simplificando" para `var()` reintroduz o colapso sem `:has()`. | No P32 (a), uma frase: o componente usa altura literal de propósito (R1-W5), e só os consumidores leem a variável. |
| R2-N3 | Encaixe (efeito do R1-W2) | Na Caixa, o `ReservaItemsEditor` da edição inline (caixa:~1091) fica dentro de `.tabela-wrapper { overflow-x: auto }`, que é scroll container. Ali o `sticky` do `.resumo` é relativo ao wrapper, e tanto o `top: 1rem` de hoje quanto o desconto novo são inertes. O efeito real é no editor de caixa:~1274 e em `reservas/[reservaId]`. Nenhuma regressão. | Nenhuma mudança. Registrado para o Coder não estranhar no P16b. |

### Sobrescreve rodadas anteriores
- nenhuma. As correções R1-B1..B3 continuam intactas. O R1-W4 apenas restringe a posição da videira, que o R1-B1 já tratava quanto à opacidade.

### Riscos residuais (não verificáveis offline)
- Bounding box da videira em relação ao rodapé (R1-W4): o e2e #2 é a prova, e a folga depende do `line-height` real renderizado.
- `FontFace.family` pode vir com ou sem aspas conforme o browser. O teste normaliza, e a largura do ícone continua sendo a asserção que decide.
- Seguem valendo os riscos residuais da Round 1 (ordem do `<title>` sob SSR de dev, `/login` sem rolagem em 390×844, "intercepts pointer events" em e2e existentes, ligatures por renderização).

### Veredito
Aprovado

### Escolhidos após a Round 2 (Liz, 2026-10-09)
Spec **aprovada** pela Liz e **pausada antes do `sdd-codificador`**: ela não mandou seguir ainda. Os itens escolhidos já estão escritos no plano, então o Coder só segue os passos:
| Item | Escolha | Onde ficou |
|------|---------|------------|
| R2-W1 | aplicar | tasks P19 (offset com folga por breakpoint; e2e #2 é o árbitro) + Architect D7 |
| R2-N1 | aplicar | tasks P20 item (d) + Architect Smoke camada 1 (sentinela) |
| R2-N2 | aplicar | tasks P32 (a) |
| R2-N3 | não aplicar (só aviso) | sem mudança; o Coder lê a nota ao fazer o P16b |

Contagem de passos inalterada (40).

---

## Round 1 — 2026-10-09

**Resumo:** plano sólido e bem amarrado ao codebase. Símbolos, paths, nomes de environment (`test.yaml:15`/`prod.yaml:19`), `inputs.environment` do `deploy.yaml`, a estrutura do `e2e-ci.mjs`, o fixture e a idempotência do `global-setup` (PATCH de `pessoas` reseta roles) conferem. Três números do plano não fecham com a realidade, e os três são blockers de teste. (1) O teto de opacidade da marca-d'água (0.12) reprova o próprio teste de contraste no tema escuro, e a `.dark-sub` a 80% de branco reprova mesmo sem marca-d'água. (2) A linha 6 do e2e exige "zero rolagem vertical" em `/espera`, que já rola 32px hoje. (3) O segundo passe do `e2e-ci.mjs` sobrescreveria o trace e o relatório do primeiro, que são o artefato de CI. Os riscos que o Architect deixou abertos foram checados empiricamente onde dava:
- **Risco 1 (ordem dos `<title>`) resolvido:** compilado e montado com o Svelte 5.55.9 instalado em jsdom. O `<title>` do filho vence o do layout raiz independentemente da posição do `<svelte:head>`. O cliente compila `<title>` para `$.effect(() => document.title = …)`, e o SSR usa `$$renderer.title` (último vence).
- **D8 conferido no tarball** `@fontsource/material-symbols-outlined@5.3.8`: `400.css` só declara `@font-face` (`font-display: swap`, sem `unicode-range`, **sem a classe** `.material-symbols-outlined`, o que confirma que P6 é necessário). O woff2 tem 323.740 bytes. As 50 ligatures do subset atual (e mais `info`/`block`, achadas no markup) existem na tabela `post` da fonte.
- **Asset da videira conferido:** sha256 `83eb7eb1…cb39` bate, 2457×987, PNG RGBA.
- **Contraste dos 3 pares de D1:** todos passam, de 6.54 a 13.56 nos dois temas.

Lentes: Firestore, backend, integridade de dados, segurança e CORS: nada encontrado (feature sem I/O). Escopo: sem scope creep além do D8, que foi decisão da dona.

### Herdado da Round 0
| Item | Decidido por | Onde corrigido / por que pulado |
|------|--------------|---------------------------------|
| (rodada 1, nada herdado) | n/a | n/a |

### Blockers (aplicados)
| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|
| R1-B1 | Correção / Acessibilidade | O teste de contraste da camada 1 (P11) reprova como especificado. No tema escuro o painel é `mix(#93cde3 55%, black)` = `#51717d`. Branco sobre ele dá 5.26 sem marca-d'água e **4.10** com `screen` a 0.12 (< 4.5). A `.dark-sub` nova, em `white 80%`, dá **4.03** no tema escuro *sem* marca-d'água: texto de corpo novo abaixo de AA. Com 0.06: branco 4.63 (0.07 = 4.54, sem margem). | Architect D7 (`opacity ≤ 0.06`; `.dark-sub` em `white` sólido) e Smoke camada 1; tasks P11 (constante 0.06 + checagem de fonte de que `.dark-sub` é branco sólido + prova de falha com 0.12) e P19 |
| R1-B2 | Testes | A linha 6 do e2e (`scrollHeight ≤ innerHeight` em `/espera`) reprova nos **dois** passes, inclusive em prod. `main { padding: 1rem }` de `(app)/+layout.svelte` + `.page { min-height: calc(100dvh - 64px) }` já transbordam 32px hoje. O Done do P16 ("sem rolagem vertical") também é falso. | Architect tabela do e2e linha 6 + nota R1-B2 (tolerância = padding vertical computado do `main`; `/login` segue estrito); tasks P16 (Done "sem rolagem **nova**") e P28 |
| R1-B3 | Testes / CI | O segundo passe do `e2e-ci.mjs` roda `playwright test` de novo no mesmo `frontend/`. O Playwright limpa `test-results/` no início e o reporter `html` (sob `CI`) reescreve `playwright-report/`. São exatamente os diretórios que `deploy.yaml:172` e `preview.yaml:226` sobem como artefato. Uma falha do passe 1 perderia trace e relatório, contradizendo o "diagnóstico completo num run só" do Architect. | Architect camada 3 (parágrafo *Artefatos do segundo passe*), Arquivos a modificar, Dependências, File locks; tasks P27 (`--output=test-results-prod`, `PLAYWRIGHT_HTML_OUTPUT_DIR=playwright-report-prod`, env explícito em `startLogged`/`runSync`) + **P27b** novo (upload nos 2 workflows, `.gitignore`, `.prettierignore`) |

### Warnings (para o user escolher)
| ID | Lente | Finding | Mudança sugerida |
|----|-------|---------|------------------|
| R1-W1 | Correção (risco 5 do Architect) | A definição de "origem do app" é aceitável, mas está vaga demais para valer em prod. No celular (e no Safari), `getAuth()` com `browserPopupRedirectResolver` inicializa proativamente o iframe de `<authDomain>`, que carrega `apis.google.com/js/api.js` (gapi), um domínio Google que não é "backend do app" no sentido estrito. O critério do Analyst ("nenhuma requisição a terceiro ao carregar `/login`") só é *verificado* sob emulador, em Desktop Chrome. | Em D8, enumerar a lista fechada de exceções: `<projeto>.firebaseapp.com`, `apis.google.com` (gapi do iframe de auth), `identitytoolkit`/`securetoken`/`firestore.googleapis.com`. Registrar no Analyst, junto ao critério, que ele vale para assets/fontes, que as exceções do fluxo de auth são não-objetivo e que a verificação automatizada é só sob emulador. |
| R1-W2 | Encaixe (verificação contra o codebase) | A tabela de consumidores de D4 se diz completa ("levantados por grep"), mas falta `ReservaItemsEditor.svelte:353` `.resumo { position: sticky; top: 1rem }` (≥ 46rem de container). Ele já fica sob a AppBar sticky de 64px hoje, e a faixa soma mais 24px de sobreposição. | Registrar na tabela de D4 como consumidor conhecido. Decidir entre consertar já (`top: calc(1rem + 64px + var(--ambiente-faixa-altura, 0px))`, um arquivo) e registrar como preexistente fora de escopo. |
| R1-W3 | Completude (ordem dos passos) | O Done do P12 ("`npm run dev` mostra a faixa 'Ambiente local'") depende de P22/P24, que vêm depois. Até lá `.env.development` não tem `VITE_AMBIENTE` e o `.env.development.local` da máquina (hoje só `VITE_API_BASE_URL` + `VITE_USE_FIREBASE_EMULATOR`) também não, então o dev mostra "Ambiente não identificado" e o Coder lê como falha. | Mover P24 (só o `.env.development.local` local) para antes do P12, ou trocar o Done do P12 para "mostra 'Ambiente não identificado' (P22/P24 ainda não aplicados)". |
| R1-W4 | Acessibilidade | O rodapé "JASSG · Uso interno" (`white 40%`, NÃO MUDA) já está abaixo de AA: 3.33 no claro, **2.17** no escuro. A marca-d'água ancorada no canto inferior direito e "mais larga que o painel" tende a passar por baixo dele e piora para 3.08/2.03. É exatamente o que o Analyst veda: "nunca reduzir o contraste do texto que passa por cima". | Escolher: (a) recortar/posicionar a marca-d'água para não ficar sob o rodapé (asserção de bounding box no e2e #2), ou (b) aceitar explicitamente e registrar como limite. Corrigir a cor do rodapé é fora de escopo pelo Delta. |
| R1-W5 | Encaixe (risco 3 do Architect) | A degradação sem `:has()` é pior que a descrita e atinge mais browsers. Também falta **Firefox < 121** (dez/2023). Sem `:has`, a variável fica `0px` e o **próprio componente** usa `height: var(--ambiente-faixa-altura)`, então a faixa colapsa para 0 e o rótulo transborda por cima do conteúdo (AppBar), violando "não cobrir conteúdo". | O componente usa altura literal `calc(1.5rem + env(safe-area-inset-top, 0px))` e só os consumidores leem a variável. Sem `:has`, a faixa continua íntegra e só os consumidores perdem o desconto (24px de rolagem/sobreposição sob a faixa, sem perda de marcação). |
| R1-W6 | Completude (item 11) | `docs/ux/results.md:33` tem a linha de trade-off "Subset de Material Symbols em `app.html &text=`", que fica falsa com a AD-075 e não está em nenhum passo. | Estender o P37 para incluir `docs/ux/results.md:33` (riscar ou reescrever a linha para "self-hosted via Fontsource, +~324 KB no primeiro load, sem lista a manter"). |
| R1-W7 | Testes | No P28 linha 7, `document.fonts.check('24px "Material Symbols Outlined"')` devolve `true` também quando **nenhuma** face casa (comportamento da spec CSS Font Loading), então sozinho não prova nada. Quem prova é a largura do ícone. | Manter a largura como asserção principal e trocar o `check` por `document.fonts` conter uma face `Material Symbols Outlined` com `status === "loaded"`, ou só documentar no teste que o `check` é auxiliar. |
| R1-W8 | Deploy / convenção | git-workflow §4 diz "valores por-ambiente vêm do GitHub Environment, **nunca de literais no workflow**". O `VITE_AMBIENTE: test` do preview.yaml é literal, e `inputs.environment` também não é `vars`. O P31 atualiza o §4, mas não diz que a regra ganha exceção. | No P31, escrever a exceção explicitamente: `VITE_AMBIENTE` deriva do nome do environment (deploy) ou é literal `test` (preview), por AD-074, para a regra geral não parecer violada. |

### Notes (para o user escolher)
| ID | Lente | Finding | Mudança sugerida |
|----|-------|---------|------------------|
| R1-N1 | Correção (D6) | O título fica velho depois de navegar para fora da folha: o `$.effect` do `<title>` do layout raiz não tem dependência e não roda de novo quando a folha desmonta. Impacto prático nulo: a folha abre em aba nova (`target="_blank"` em `caixa/+page.svelte:811`), e fora de prod o título velho ainda tem o prefixo. | Registrar em D6 como comportamento conhecido. Nenhuma mudança. |
| R1-N2 | Correção (risco 6 do Architect, FOUT) | Com `swap`, o texto cru (`account_circle`, `light_mode`) pode aparecer por um instante e alargar a AppBar e o ThemeToggle no primeiro load sem cache. Same-origin e com cache, a janela é curta. | Manter o plano B como está (Coder confere). Não adotar já: um `@font-face` próprio apontando para o woff2 do pacote precisa resolver o caminho via Vite em CSS, o que é mais uma peça. |
| R1-N3 | Escopo (risco 2 do Architect, 24px) | Rótulo em `--m3-label-medium` (~16px de linha) cabe com folga em 1.5rem. Na Caixa desktop (densa), 24px num viewport ≥ 800px é ~3%. Nada a mudar. | Nenhuma. |
| R1-N4 | Tooling | Com argumentos (`node scripts/e2e-ci.mjs e2e/smoke.test.ts`, uso de depuração), o passe `prod` roda mesmo assim e soma ~30–40s. | Pular o passe 2 quando `process.argv.slice(2)` não é vazio e não inclui `ambiente.test.ts`, com uma linha no log dizendo que ele foi pulado. |
| R1-N5 | Tooling (risco 4 do Architect) | Segundo passe no Windows fora do gate: coerente com a AD-073 ("verificado sob demanda"). O loop em `stack-status --free=5173` cobre o atraso do `taskkill`. | Nenhuma. Registrar no runbook Windows (LOCAL_DEV.md) que o `e2e-ci` agora reinicia o Vite uma vez. |
| R1-N6 | Operacional (risco 7 do Architect) | Primeiro login sem cache: +324 KB (woff2) + 194 KB (PNG). O build também emite o `.woff` de fallback (380 KB), que browsers modernos não baixam. Aceitável para audiência interna. | Nenhuma. A otimização do PNG continua candidata a quick task. |
| R1-N7 | Decisões | O AD-037 item 4 (`STATE.md:394`) é a origem da regra do subset. A AD-075 deve citá-lo nominalmente ("supera AD-037 item 4") para quem lê o AD-037 achar a substituição. Outra spec em andamento (`specs/cadastro-voluntarios/`, não versionada) pode disputar a numeração AD-074/075. | No P38, citar "supera AD-037 §4" e reler "Próxima entrada disponível" na hora de escrever (não confiar no número do spec). |
| R1-N8 | Testes | A sentinela (P20 b) casa `<title>\{tituloAba\(`. Um `<title>` dentro de componente em `src/lib/` escaparia. Hoje não há nenhum. | Estender a varredura para `src/**/*.svelte`, ou documentar que título é responsabilidade de rota. |

### Sobrescreve rodadas anteriores
- nenhuma

### Riscos residuais (não verificáveis offline)
- Ordem do `<title>` sob **hidratação de SSR em dev** (`vite dev` faz SSR, porque não há `ssr = false` em nenhum `+layout.ts`): verificada só no cliente puro e por leitura do compilador SSR. O e2e #5 continua sendo a prova.
- `/login` em 390×844 e 1280×800 sem rolagem vertical hoje: estimado por leitura do CSS (~600px de conteúdo no mobile), não medido. Se já rolar, a linha 6 de `/login` precisa do mesmo tratamento do R1-B2.
- Faixa sticky + AppBar sticky podem aumentar a chance de "element intercepts pointer events" em e2e pré-existentes que rolam até alvos perto do topo. O P29 é a prova.
- Ligatures conferidas por nome de glyph na tabela `post`, não por renderização. A linha 7 do e2e é a prova real.

### Veredito
Blockers corrigidos, verificar na próxima rodada
