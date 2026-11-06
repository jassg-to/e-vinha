# Architect: Tela de login — identidade da casa e marcador de ambiente

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Feature 100% frontend + camada de build/deploy. Sem backend, sem Firestore, sem mutação. Três partes independentes: **(A) marcador de ambiente** (D1–D6), **(B) painel de identidade do login** (D7) e **(C) Material Symbols servido pelo próprio app** (D8, acrescentada após a revisão da dona em 2026-10-09).

### D1 — Uma variável explícita, `VITE_AMBIENTE`, resolvida no build

- Valores válidos: `prod`, `test`, `local`. Qualquer outra coisa (ausente, vazia, `production`, `PROD`, `teste`) resolve para **`desconhecido`**. Comparação **exata, sem normalizar caixa**, depois de `trim()`. Normalizar abriria a porta para "parece prod" ser tratado como prod. O modo de falha aceitável é o ruidoso.
- Só `prod` suprime o marcador. Nunca há inferência por hostname, por `VITE_FIREBASE_PROJECT_ID` nem por `import.meta.env.MODE`/`PROD` (Analyst: *resolvida no build, não inferida*).
- Módulo puro `$lib/ambiente.ts` (sem import de Svelte nem Firebase):
  - `type AmbienteId = "prod" | "test" | "local" | "desconhecido"`
  - `resolverAmbiente(raw: string | undefined): Ambiente`. Função pura, é ela que os testes exercitam.
  - `ambienteAtual(): Ambiente` = `resolverAmbiente(import.meta.env.VITE_AMBIENTE)`. É o **único** ponto do código que lê a variável.
  - `tituloAba(base: string, amb = ambienteAtual()): string` devolve `base` em prod e `` `${amb.prefixoTitulo}${base}` `` nos demais.
  - `Ambiente = { id: AmbienteId; rotulo: string | null; prefixoTitulo: string | null }`. `rotulo`/`prefixoTitulo` são `null` só em prod.

| id | Rótulo (tela e papel) | Prefixo da aba | Par de tokens (fundo / texto) |
|---|---|---|---|
| `prod` | (nada) | (nada) | (nada) |
| `test` | **Ambiente de teste** | `[Teste] ` | `--m3c-tertiary` / `--m3c-on-tertiary` (dourado) |
| `local` | **Ambiente local** | `[Local] ` | `--m3c-inverse-surface` / `--m3c-inverse-on-surface` |
| `desconhecido` | **Ambiente não identificado** | `[Não identificado] ` | `--m3c-error` / `--m3c-on-error` |

Três pares de cor distintos entre si e distintos da barra do app (teal), todos tokens existentes. Nenhum hex novo (frontend-svelte §8). A cor reforça, e o **texto** nomeia o ambiente (WCAG 1.4.1). Os seis pares (3 × tema claro/escuro) têm contraste ≥ 4.5:1 conferido por teste Vitest sobre `tokens.css` (ver Smoke, camada 1).

### D2 — Propagação nos quatro canais, sem herança de default

A armadilha registrada em git-workflow §4 (`npm run build` cai em `production` e carrega `.env.production` como base) é neutralizada por **não declarar `VITE_AMBIENTE` em `.env.production`**. Uma omissão no `env:` do deploy vira `desconhecido` (ruidoso), nunca `prod` silencioso.

| Canal | Onde é declarado | Valor | Se esquecer |
|---|---|---|---|
| `prod` (deploy.yaml via prod.yaml) | `env:` do step *Build frontend*: `VITE_AMBIENTE: ${{ inputs.environment }}` | `prod` | `desconhecido` |
| `test` (deploy.yaml via test.yaml) | mesmo step, mesma expressão | `test` | `desconhecido` |
| Preview de PR (preview.yaml) | `env:` do step *Build* (`vite build --mode development`): `VITE_AMBIENTE: test` **e** `.env.development` | `test` | `test` (herda do `.env.development`, que aponta test-evinha, então o rótulo continua verdadeiro) |
| Dev local com emulador | `.env.development.local` (gitignored, AD-009) | `local` | `test` (cai no `.env.development`) |
| E2E (scripts/e2e-ci.mjs) | `ENV` do script | `local` (passe 1) / `prod` (passe 2, ver Smoke) | (n/a) |

**Por que `inputs.environment` e não `vars.VITE_AMBIENTE` do GitHub Environment:** os nomes de environment já são literalmente `test` e `prod` (test.yaml:15, prod.yaml:19). A expressão não pode ser esquecida num environment e lembrada no outro, e não exige provisionamento manual nem ação fora do repo. Acoplar o rótulo ao nome do environment é aceitável: renomear environment já exige mexer em deploy inteiro. Essa escolha **diverge** da justificativa do Analyst ("variáveis do GitHub Environment"), que era sobre escopo e não requisito. Fica registrada aqui e no AD-074.

**Dev local sem override cai em `test`, não em `local`.** Isso é correto e não é falha: sem `.env.development.local` o SPA aponta para o Firebase real de test-evinha (é o que `.env.development` contém), e o rótulo acompanha o backend com que se fala.

### D3 — Ponto de montagem único: o layout raiz

`MarcadorAmbiente.svelte` é montado **uma vez**, em `src/routes/+layout.svelte`, antes de `SnackbarHost` e de `children`. O layout raiz envolve `/login`, `(app)` (incluindo as três telas de splash dos guards e `/espera`) e `(print)`. O "toda tela, sem exceção" do Analyst passa a valer **por construção**, sem lista de telas a lembrar. O componente fica fora de qualquer `{#if}` de guard, então aparece também em "Carregando…", "Carregando perfil…" e "Não conseguimos carregar seu perfil.". Nenhum guard reativo é tocado (AD-005/AD-006 intactos).

Em prod o componente não renderiza nada: `{#if amb.rotulo}` falso, nenhum nó no DOM.

### D4 — Forma na tela: faixa fina *sticky*, no fluxo (não overlay)

Alternativas avaliadas:

- **Overlay fixo (chip no canto/topo)**: zero mudança nos consumidores, mas cobre alguma coisa em alguma posição de rolagem (AppBar no mobile, FAB, snackbar). Viola "não cobrir conteúdo existente". Rejeitado.
- **Faixa no fluxo que rola junto**: some ao rolar, e o risco do Analyst mora justamente em telas longas (Caixa). Rejeitado.
- **Escolhido: faixa *sticky* no topo, no fluxo**, altura fixa `--ambiente-faixa-altura`, com o rótulo centralizado. Não cobre nada, porque empurra. Fica sempre visível porque é sticky.

Contrato CSS (global, em `global.css`):

```css
:root { --ambiente-faixa-altura: 0px; }
:root:has(.marcador-ambiente) { --ambiente-faixa-altura: calc(1.5rem + env(safe-area-inset-top, 0px)); }
```

A variável só vale diferente de zero quando o marcador **existe no DOM**. Em prod ela é `0px` e todo `calc(...)` abaixo vira no-op, então prod fica pixel-idêntico ao de hoje. **Só os consumidores leem a variável; o próprio componente não** *(Critic R1-W5)*. O componente usa altura **literal** `height: calc(1.5rem + env(safe-area-inset-top, 0px))` (mesma expressão da regra `:has`), `position: sticky; top: 0; z-index: 1000` (acima de AppBar 800, user-dropdown 901, scrim 900; nunca ocultável) e `padding-top: env(safe-area-inset-top)`. `app.html` não tem `viewport-fit=cover`, então hoje o inset é 0. O `env()` fica para o dia em que tiver, sem mudar o viewport agora (fora de escopo).

**Degradação sem `:has()` (Critic R1-W5).** Safari < 15.4, Chrome < 105 e **Firefox < 121** (dez/2023) não suportam `:has()`. Neles a variável fica `0px`. Se o componente lesse a variável, a faixa colapsaria para altura 0 e o rótulo transbordaria por cima da AppBar, violando "não cobrir conteúdo". Com a altura literal no componente, a faixa continua íntegra. Só os consumidores perdem o desconto: a AppBar gruda em `top: 0` e passa 24px sob a faixa ao rolar, e as telas `100dvh` rolam 24px. Nenhuma perda de marcação.

Consumidores que precisam descontar a faixa (todos os `100dvh`/sticky/fixed-top do repo, levantados por grep):

| Onde | Hoje | Passa a |
|---|---|---|
| `AppBar.svelte` `.app-bar` | `top: 0` | `top: var(--ambiente-faixa-altura, 0px)` (gruda **abaixo** da faixa) |
| `NavDrawer.svelte` `.sidebar` | `top: 0` | `top: var(--ambiente-faixa-altura, 0px)` (rail alinhado com a AppBar) |
| `(app)/+layout.svelte` `.splash` | `min-height: 100dvh` | `calc(100dvh - var(--ambiente-faixa-altura, 0px))` |
| `(app)/espera/+page.svelte` `.page` | `calc(100dvh - 64px)` | `calc(100dvh - 64px - var(--ambiente-faixa-altura, 0px))` |
| `login/+page.svelte` `.root` e `.panel-dark` (desktop) | `100dvh` | `calc(100dvh - var(--ambiente-faixa-altura, 0px))` |
| `login/+page.svelte` `.theme-toggle-fixed` | `top: 1rem` | `top: calc(1rem + var(--ambiente-faixa-altura, 0px))` (é `fixed`, senão ficaria sob a faixa) |
| `ReservaItemsEditor.svelte` `.resumo` (container ≥ 46rem; usado na Caixa e em reservas/[reservaId]) | `position: sticky; top: 1rem` | `top: calc(1rem + var(--ambiente-faixa-altura, 0px))` *(Critic R1-W2)* |

`global.css` `body { min-height: 100vh }` não muda, porque o body contém a faixa.

**`.resumo` e a AppBar (Critic R1-W2).** Faltava na tabela original. Hoje o `.resumo` já fica sob a AppBar sticky de 64px ao rolar (`top: 1rem` < 64px). Isso é preexistente. A correção **só desconta a faixa**: soma os 24px que a feature introduz e nada além. Somar também os 64px da AppBar mudaria prod, que precisa ficar pixel-idêntico (contrato acima). A sobreposição preexistente com a AppBar fica registrada como fora de escopo.

**Acessibilidade:** o componente é `<div class="marcador-ambiente" role="note" aria-label="Ambiente">` com o rótulo como texto real e `data-ambiente={id}` para os testes. Não é live region: anunciar em toda navegação seria ruído, e a faixa é o primeiro conteúdo da página na ordem de leitura, então quem navega por leitor de tela já a encontra primeiro.

### D5 — Impressão

Em `@media print` a faixa vira **bloco estático no fluxo** (`position: static; height: auto`), fundo branco, texto preto, borda sólida preta de 2px e peso 700. Legível em monocromático e sem depender de "imprimir fundos". Sai **no topo da primeira página** da folha, acima do cabeçalho.

- **Por que não repetir em toda página:** `position: fixed` repete por página no Chrome/Firefox, mas sobrepõe o `thead` repetido nas páginas 2+. As *margin boxes* de `@page` (`@top-center`) resolveriam, mas Firefox não suporta. A folha de takeout é de um evento e normalmente cabe numa página. Limite **aceito pela dona em 2026-10-09** (Q2 da Fase 2).
- Em prod nada é impresso (o componente não existe no DOM).

### D6 — Título da aba

- O layout raiz renderiza `<svelte:head><title>{tituloAba("e-vinha")}</title></svelte:head>` **somente quando o ambiente não é prod**. Prod continua **exatamente** como hoje: hoje nenhuma rota fora a folha define título, e o browser mostra a URL. "Inalterado em produção" vale de forma literal.
- A folha de takeout passa de `<title>Folha de takeout</title>` para `<title>{tituloAba("Folha de takeout")}</title>`.
- **Regra de convenção nova** (vai para frontend-svelte.md): todo `<title>` em `src/routes/` passa por `tituloAba()`. Um teste-sentinela de fonte garante isso (ver tasks).
- Ordem entre os dois `<title>` (raiz × folha): no Svelte 5, `<title>` em `<svelte:head>` vira atribuição a `document.title` em efeito. O filho monta depois do pai e vence. **Não verificado em código-fonte do Svelte.** A asserção `toHaveTitle` do smoke na folha, nos dois passes, é o que prova. Ver Riscos.

### D7 — Painel de identidade do login

- Sai: `.dark-pre` ("Sistema de gestão"), a headline de três linhas e os quatro `.orb` (markup **e** CSS).
- Entra: `<h1 class="dark-title">Você chegou no lugar certo.</h1>` + `<p class="dark-sub">Os dados de trabalho das atividades da casa ficam aqui.</p>`, dentro de `.dark-headline`, nada entre o logo e o `h1`. O `font-size` do `h1` cai um degrau para a frase mais longa caber sem corte em 320px (`clamp` ajustado pelo Coder, critério: sem overflow horizontal em 320/390). `.dark-sub` em **`white` sólido**: a hierarquia em relação ao `h1` vem de tamanho e peso, não de alfa. *(Critic R1-B1: com `white 80%` o tema escuro dá 4.03:1 sobre o painel mesmo sem marca-d'água, abaixo de 4.5 para texto de corpo.)*
- **Marca-d'água**: `<img class="videira" src="/videira-kardec.png" alt="" aria-hidden="true" data-decorativo width="2457" height="987" decoding="async">`, primeiro filho de `.panel-dark` (no lugar dos orbs), `position: absolute` ancorada à direita, largura maior que o painel e cortada pelo `overflow: hidden` já existente. Ser absoluta é o que garante que não aumenta a altura do painel no mobile. `pointer-events: none`. `.dark-body`/`.dark-footer` já são `position: relative` e ficam por cima.
- **A marca-d'água não passa sob o rodapé** *(Critic R1-W4)*. O rodapé "JASSG · Uso interno" (`white 40%`, NÃO MUDA) já está abaixo de AA hoje: 3.33:1 no claro, 2.17:1 no escuro. Com a videira por baixo, cairia para 3.08/2.03, e o Analyst veda "reduzir o contraste do texto que passa por cima". Por isso a borda inferior da imagem fica **acima** do topo do `.dark-footer`, com um `bottom` de **offset com folga** por breakpoint: `calc(<padding-bottom do breakpoint> + 1.5rem)`. Não é um cálculo exato, porque o rodapé não declara `line-height` e herda `normal` *(Critic R2-W1)*. O e2e #2 trava isso com bounding box e é o árbitro. O contraste baixo do rodapé em si é preexistente e fica fora de escopo (Delta: NÃO MUDA).
- **Tratamento do asset sem pré-processar**: a imagem é traço preto sobre fundo branco (2457×987, PNG, ~194 KB). `filter: invert(1); mix-blend-mode: screen; opacity: ≤ 0.06` *(Critic R1-B1: o teto era 0.12, mas no tema escuro o painel é `mix(#93cde3 55%, black)` = `#51717d`, e o pior caso com 0.12 dá 4.10:1 contra branco, o que reprova o próprio teste da camada 1. Com 0.06 dá 4.63:1; com 0.07, 4.54:1, sem margem)*. Invertida, vira traço branco sobre preto. Com `screen`, o preto não contribui e só o traço clareia o painel escuro. Funciona com fundo opaco **ou** transparente e dispensa ImageMagick/potrace (que exigiriam `nix` autorizado). O painel é escuro nos dois temas, então o mesmo tratamento serve para ambos.
- **Origem do asset**: baixado uma vez de `https://extras.ceallankardec.org.br/videira_kardec.png` (link do ROADMAP), conferido por **sha256 `83eb7eb1537e9b7b558fe022f96c82655b4ac8a8ebed7ddbaded88d141d4cb39`** e commitado em `frontend/static/videira-kardec.png`. A partir daí é servido pelo próprio app. Domínio público (1862, Analyst). A proveniência fica em comentário junto ao `<img>`. Otimizar o peso (194 KB) fica fora de escopo: sem tooling local sem `nix`, e o carregamento não bloqueia o login.
- "Exatamente um elemento decorativo" vira asserção: `.panel-dark [data-decorativo]` tem contagem 1 e `.orb` tem contagem 0.

### D8 — Material Symbols servido pelo próprio app (decisão da dona, 2026-10-09, Q1 da Fase 2)

O critério "nenhuma requisição sai para domínio de terceiro ao carregar `/login`" era falso antes desta feature: `app.html` carrega Material Symbols de `fonts.googleapis.com`/`fonts.gstatic.com`. A dona escolheu trazer a fonte de ícones para dentro do app (escopo cresce).

- **Pacote `@fontsource/material-symbols-outlined`** (v5.3.8, OFL-1.1). É o mesmo mecanismo do `@fontsource/roboto` já em uso: versão pinada em `package.json` + lock, servido pelo build do Vite com hash, sem asset copiado à mão. Import de `@fontsource/material-symbols-outlined/400.css` em `src/routes/+layout.svelte`, junto dos imports do Roboto.
- **Alternativas rejeitadas:**
  - `material-symbols` (npm, 13 MB, inclui as três famílias): pesado sem ganho.
  - `@fontsource-variable/...`: eixos variáveis que o app não usa.
  - Commitar um woff2 *subset* gerado a partir do Google: mantém o download pequeno, mas preserva o trabalho manual de regenerar a cada ícone novo, e regenerar exige rede até o Google e tooling de subset (`pyftsubset`) que a máquina não tem.
- **Custo:** um woff2 de ~324 KB (estático 400, ícones completos) contra o subset atual de poucos KB. Fica em cache depois da primeira visita. Em troca, **a regra "subset obrigatório" de frontend-svelte §8 deixa de existir**: toda ligature renderiza, e acaba a classe de bug "ícone novo invisível porque faltou no `&text=`", que já custou passos em várias features (caixa-tabela, caixa-split, af-recepcao-base…).
- **A classe `.material-symbols-outlined` passa para `global.css`.** Hoje ela vem do CSS do Google; o Fontsource só declara o `@font-face`. A regra é cópia literal do bloco servido pelo Google (`font-family`, `font-weight: normal`, `font-style: normal`, `font-size: 24px`, `line-height: 1`, `letter-spacing: normal`, `text-transform: none`, `display: inline-block`, `white-space: nowrap`, `word-wrap: normal`, `direction: ltr`) + `font-feature-settings: "liga"` explícito. Os overrides por componente (AppBar, NavDrawer, NavBack, SnackbarHost, ThemeToggle, PageHeader) continuam valendo, porque são mais específicos.
- **`app.html`:** saem os dois `preconnect`, o `<link>` do CSS do Google e o comentário de inventário do subset, que fica obsoleto. Entra uma linha apontando o import no layout raiz.
- **`font-display`:** o Fontsource declara `swap`; o CSS do Google não declarava nada, o que equivale a `auto`/block. Com `swap`, um ícone pode aparecer por um instante como texto (`menu`, `logout`) até a fonte carregar. Como a fonte agora é same-origin e fica em cache, a janela é curta. O Coder confere visualmente no primeiro carregamento sem cache. Plano B, se incomodar: `@font-face` próprio em `global.css` com `font-display: block`, apontando para o woff2 do pacote. Listado em Riscos.
- **"Origem do app" (definição usada no teste):** a origem do SPA. O critério do Analyst vale para **assets e fontes** (imagens, CSS, woff2, JS do bundle): todos same-origin. As exceções formam uma **lista fechada**, toda do fluxo de auth do Firebase, cuja mudança é não-objetivo *(Critic R1-W1)*:
  - `<projeto>.firebaseapp.com` (o `authDomain`; `getAuth()` com `browserPopupRedirectResolver` inicializa proativamente o iframe de auth, sobretudo no celular e no Safari);
  - `apis.google.com` (o `gapi` carregado por esse iframe);
  - `identitytoolkit.googleapis.com`, `securetoken.googleapis.com` e `firestore.googleapis.com` (endpoints do projeto Firebase);
  - a API do próprio app (`VITE_API_BASE_URL`).

  Qualquer outro domínio de terceiro ao carregar `/login` em prod é violação. No e2e, que roda todo em `localhost` com emulador e em Desktop Chrome, a asserção é **estrita**: todo request feito ao carregar `/login` tem host `localhost`/`127.0.0.1`, e há **zero** requests para `fonts.googleapis.com`, `fonts.gstatic.com` ou `ceallankardec`. A verificação automatizada é só essa (emulador, Desktop Chrome). As exceções acima não são exercitadas no e2e, e a lista fica registrada também no Analyst, junto ao critério.

### Encaixe na arquitetura

- Rotas, guards e stores intocados. Nenhum `goto` novo, então a regra `if (browser)` (AD-005) não é acionada. O layout raiz já roda em `vite build` e o componente novo não toca `window` no render (`import.meta.env` é substituído em build).
- Lógica testável em `$lib/ambiente.ts` (coberta pelo threshold de 70% de `src/lib/**`). O componente fica em `src/lib/components/`, excluído do coverage mas com teste de render próprio, como os demais.
- Nova decisão **AD-074**: `VITE_AMBIENTE` explícita, sem default em `.env.production`, prod derivado de `inputs.environment`, marcador montado só no layout raiz, contrato `--ambiente-faixa-altura`.
- Nova decisão **AD-075**: Material Symbols self-hosted via Fontsource. Supera a regra do subset `&text=` (frontend-svelte §8, STATE.md "Material Symbols subset"). As entradas históricas do STATE.md que citam o subset **não** são reescritas (são histórico).

## Contrato de API

Sem mudança. Nenhuma rota, nenhum handler, nenhum header novo. Marcação de ambiente no backend é não-objetivo explícito do Analyst. `CORS` intocado: nenhuma origem nova (o passe `prod` do e2e reusa `localhost:5173`).

## Modelo de dados Firestore

Sem mudança no schema. Nenhuma coleção, índice ou regra em `firestore.rules`. Nenhuma escrita, logo sem audit e sem batch/transaction.

## Smoke end-to-end (Playwright)

**Aplica?** Sim. A feature altera superfície que todo usuário percorre no browser (login e todas as telas via layout raiz). **Não há mutação**, e o Analyst pediu explicitamente para não inventar uma. AD-023 é cumprido pela forma equivalente que o Analyst definiu: asserção de DOM nas telas afetadas sob **dois valores de ambiente**, rodando no mesmo gate de CI que o resto do e2e.

### Veículo de verificação — decisão (tarefa explícita do Analyst)

Três camadas. Cada uma cobre o que as outras não alcançam.

**Camada 1 — Vitest (os 4 valores, sem browser).**
- `src/lib/ambiente.test.ts`: tabela `resolverAmbiente` com `"prod"`, `"test"`, `"local"`, `undefined`, `""`, `"  prod  "` (trim → prod), `"PROD"`, `"production"`, `"teste"` (os quatro últimos → desconhecido). `tituloAba` para os 4 ids.
- `src/lib/components/MarcadorAmbiente.test.ts`: render com a prop `ambiente` para os 4 ids. Em prod, `container` vazio (nenhum `.marcador-ambiente`). Nos demais, rótulo exato, `role="note"` e `data-ambiente`. O componente aceita a prop opcional `ambiente` (default `ambienteAtual()`) justamente para tornar isto testável sem `vi.stubEnv`. **Não** existe override em runtime: a prop só é passada em teste, e o layout raiz não passa nada.
- `src/lib/ambienteContraste.test.ts`: lê `src/lib/styles/tokens.css` (blocos `:root[data-theme="light"]` e `[data-theme="dark"]`) e calcula a razão de contraste WCAG dos 3 pares de D1 nos 2 temas. Exige ≥ 4.5 nos seis. Também calcula o pior caso da marca-d'água: fundo do painel = `mix(primary 55%, black)`, clareado por `screen` com branco a `opacity 0.06`, contra texto branco (cobre `h1` e `.dark-sub`, ambos `white` sólido, R1-B1). Exige ≥ 4.5 nos dois temas. O teste também confere que a cor declarada de `.dark-sub` é branco sólido: se alguém voltar a usar alfa, o número que o teste calcula deixa de valer. Garante o "nunca reduzir o contraste do texto" do Analyst com número, não com olho. A opacidade máxima 0.06 vira constante citada no teste e no comentário do CSS.
- `src/lib/ambienteSentinela.test.ts` (teste de fonte, `fs`): (a) `src/routes/+layout.svelte` contém `<MarcadorAmbiente`; (b) todo `<title>` em `src/routes/**/*.svelte` está na forma `<title>{tituloAba(`; (c) `src/app.html` não contém `fonts.googleapis.com` nem `fonts.gstatic.com` (D8); (d) a altura literal do `MarcadorAmbiente` é idêntica à expressão de `--ambiente-faixa-altura` no `global.css` (R2-N1). Rede contra regressão do "toda tela" e do "toda aba" que não depende de alguém lembrar de estender o e2e.

**Camada 2 — Playwright, passe `local` (suíte normal).** `e2e/ambiente.test.ts` roda dentro da suíte de sempre (`just e2e`, `just e2e-ci`, job E2E). O valor esperado vem de `process.env.E2E_AMBIENTE_ESPERADO ?? "local"`. Rodado local contra `just all`, depende de `.env.development.local` ter `VITE_AMBIENTE=local` (documentado em LOCAL_DEV.md). Se faltar, o teste falha dizendo qual rótulo viu.

**Camada 3 — Playwright, passe `prod` (segundo valor).** `scripts/e2e-ci.mjs` ganha um **segundo passe** depois da suíte: derruba o Vite, espera a 5173 liberar, sobe de novo com `VITE_AMBIENTE=prod` (mesmo `ENV`, mesmo emulador, mesma origem `localhost:5173`, então nada de CORS nem storage novo) e roda só `e2e/ambiente.test.ts` com `E2E_AMBIENTE_ESPERADO=prod`. O auth do fixture é por teste (`__testSignIn` em contexto novo) e o `global-setup` é idempotente, então o reseed do segundo passe é inofensivo. O segundo passe **roda mesmo se o primeiro falhar**, e o exit code é falha de qualquer um dos dois: dá diagnóstico completo num run de CI só. Custo estimado: ~30–40 s (boot do Vite + ~8 testes). Os jobs `E2E` de preview.yaml e deploy.yaml já chamam o script, então a **invocação** não muda.

**Artefatos do segundo passe (Critic R1-B3).** O Playwright limpa `test-results/` no início de cada execução, e o reporter `html` (ligado sob `CI`) reescreve `playwright-report/`. Esses dois diretórios são o artefato que os jobs `E2E` sobem (deploy.yaml `Upload Playwright report`, preview.yaml idem), e o `trace: retain-on-failure` é "a única janela para o que aconteceu dentro do browser do runner" (playwright.config.ts). Se o segundo passe reusasse os diretórios, uma falha do passe 1 perderia trace e relatório, e o "diagnóstico completo num run só" seria falso. Por isso o passe `prod` roda com `--output=test-results-prod` e `PLAYWRIGHT_HTML_OUTPUT_DIR=playwright-report-prod` (env lida pelo Playwright 1.60 instalado). Os dois diretórios novos entram no `path:` do upload dos dois workflows, no `.gitignore` raiz (ao lado de `frontend/test-results/` e `frontend/playwright-report/`) e no `frontend/.prettierignore`.

Por que não as alternativas:
- *Override em runtime* (`window.__evinhaAmbiente`, query param): cria em prod um caminho para mascarar o ambiente, o contrário do "resolvido no build". Rejeitado.
- *Segundo dev server em outra porta*: origem nova exige CORS no backend e o fixture teria que conhecer duas baseURLs. Mais peças por nenhum ganho. Rejeitado.
- *Só Vitest*: não prova que o layout raiz monta o marcador acima das telas reais, nem o título real, nem `@media print`. Insuficiente para o Analyst.
- *Verificar o bundle de deploy* (grep no `build/`): o literal `"prod"` aparece no próprio resolvedor e o teste seria ambíguo. Fica coberto por construção (D2: `inputs.environment` não pode ser omitido por environment) e pela falha ruidosa.

### Escopo de `e2e/ambiente.test.ts`

`ESPERADO` ∈ {`local`, `prod`}. Com `local`: marcador presente, `data-ambiente="local"`, texto "Ambiente local", título com prefixo `[Local] `. Com `prod`: `.marcador-ambiente` com contagem 0 e título sem `[`.

| # | Tela | Como chega | Asserção (passe `local`) | Asserção (passe `prod`) |
|---|---|---|---|---|
| 1 | `/login` | `page` sem auth | marcador visível com o rótulo. `toHaveTitle("[Local] e-vinha")` | sem marcador. `document.title` não começa com `[` |
| 2 | `/login`, identidade | idem | "Você chegou no lugar certo." antes de "Os dados de trabalho das atividades da casa ficam aqui." (ordem no DOM). Sem "Sistema de gestão", sem "Reservas.". `.orb` = 0. `.panel-dark [data-decorativo]` = 1, com `alt=""` e `aria-hidden="true"`. Request do asset da videira same-origin. Em 390×844 e 1280×800: `boundingBox` da `.videira` termina acima do topo do `.dark-footer` (`img.y + img.height ≤ footer.y`, R1-W4) | idem (independe de ambiente) |
| 2b | `/login`, rede (D8) | `page` sem auth; listener `page.on("request")` registrado **antes** do `goto`; espera `networkidle` | todo request tem host `localhost`/`127.0.0.1`. Zero requests para `fonts.googleapis.com`, `fonts.gstatic.com`, `ceallankardec`. A mensagem de falha lista as URLs ofensoras | idem |
| 7 | Ícones renderizam (D8) | `/almoco`, `role: "almoco"`, após `document.fonts.ready` Asserção principal: um ícone visível da AppBar tem largura ≤ 32px (ligature resolvida; o texto cru `account_circle`/`menu` seria bem mais largo). Auxiliar: `document.fonts` contém uma `FontFace` com `family` `Material Symbols Outlined` (sem aspas após normalizar) e `status === "loaded"`. **Não** usar `document.fonts.check(...)`: pela spec CSS Font Loading ele devolve `true` também quando nenhuma face casa (R1-W7) | idem |
| 3 | Tela interna `/almoco` | `role: "almoco"` | marcador visível. Bounding box da `.app-bar` começa em `y ≥` base do marcador (não sobreposta) | sem marcador. `.app-bar` em `y = 0` |
| 4 | `/espera` | `role: "sem-role"` | marcador visível | sem marcador |
| 5 | `/almoco/folha-takeout` | `role: "almoco"` | marcador visível. `toHaveTitle("[Local] Folha de takeout")`. Após `page.emulateMedia({ media: "print" })`, marcador **visível** com `color` computada `rgb(0, 0, 0)` | sem marcador nas duas mídias. `toHaveTitle("Folha de takeout")` |
| 6 | Sem rolagem nova | `/login` e `/espera` em 390×844 e 1280×800 | `scrollWidth ≤ clientWidth` (horizontal). Vertical: `/login`: `scrollHeight ≤ innerHeight`. `/espera`: `scrollHeight ≤ innerHeight + paddingTop + paddingBottom` do `main` do `(app)/+layout.svelte`, lidos de `getComputedStyle` (R1-B1/B2, ver nota abaixo) | idem: prova que prod não mudou |

**Nota R1-B2 (Critic):** `/espera` já rola 32px **hoje**. `main { padding: 1rem }` do `(app)/+layout.svelte` soma 2rem à `.page { min-height: calc(100dvh - 64px) }`. `scrollHeight ≤ innerHeight` reprovaria nos dois passes, inclusive em prod, por um transbordo anterior à feature. A asserção mede o que a feature promete, *nenhuma rolagem nova*, e tolera exatamente o transbordo preexistente, lido do CSS computado e não de um número mágico. Corrigir os 32px é fora de escopo (Delta: NÃO MUDA).

A folha (#5) **não precisa de seed de evento**: o marcador vive no layout raiz e aparece em "Carregando…"/"Nenhum evento próximo encontrado." igual. Asserção de cabeçalho fica fora deste arquivo (já coberta por `folha-takeout.test.ts`).

As telas de splash dos guards ("Carregando…" etc.) não são estáveis o bastante para asserção e2e: resolvem em milissegundos no emulador. A cobertura delas é estrutural (D3: marcador fora de qualquer `{#if}`) e travada pela sentinela da camada 1.

- **Matriz de acesso por role**: não muda. Nenhuma rota nova nem guard novo; a matriz existente de `smoke.test.ts` segue válida. O arquivo novo usa `almoco` e `sem-role` só como veículo para chegar às telas.
- **Happy-path crítico**: as linhas 1–5 da tabela, nos dois passes.
- **Seed novo?** Não. Reusa `almoco` e `sem-role` de `users.ts`.

### Ajuste nos testes e2e existentes

Com a faixa presente no passe `local`, qualquer asserção existente de geometria absoluta (ex.: `y === 0` da AppBar) quebraria. O Coder roda a suíte inteira depois da camada CSS. Uma quebra assim se conserta no teste, nunca removendo a faixa. Nenhuma foi identificada no grep, mas a suíte é a prova.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/src/lib/ambiente.ts` | `resolverAmbiente`, `ambienteAtual`, `tituloAba`, tipos (D1). Único leitor de `VITE_AMBIENTE` |
| `frontend/src/lib/ambiente.test.ts` | Tabela do resolvedor + `tituloAba` (camada 1) |
| `frontend/src/lib/ambienteContraste.test.ts` | Contraste WCAG dos 3 pares × 2 temas + pior caso da marca-d'água (camada 1) |
| `frontend/src/lib/ambienteSentinela.test.ts` | Sentinela de fonte: marcador no layout raiz + todo `<title>` via `tituloAba` (camada 1) |
| `frontend/src/lib/components/MarcadorAmbiente.svelte` | Faixa sticky + rótulo, CSS de tela e de impressão (D4/D5). Prop opcional `ambiente` |
| `frontend/src/lib/components/MarcadorAmbiente.test.ts` | Render nos 4 ids (camada 1) |
| `frontend/static/videira-kardec.png` | Asset da videira, sha256 conferido (D7) |
| `frontend/e2e/ambiente.test.ts` | Smoke parametrizado por `E2E_AMBIENTE_ESPERADO` (camadas 2/3) |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `frontend/package.json` + `frontend/package-lock.json` | Dependência `@fontsource/material-symbols-outlined` `^5.3.8` em `dependencies`, ao lado de `@fontsource/roboto` (via `npm install`, que atualiza os dois) (D8) |
| `frontend/src/app.html` | Remove os 2 `preconnect` do Google, o `<link>` do Material Symbols e o comentário de inventário do subset (D8) |
| `frontend/src/app.d.ts` | Declarar `interface ImportMetaEnv { readonly VITE_AMBIENTE?: string }` dentro do `declare global` (hoje o arquivo não tipa nenhuma `VITE_*`) |
| `frontend/src/lib/styles/global.css` | Classe `.material-symbols-outlined` (D8). `--ambiente-faixa-altura` em `:root` + regra `:root:has(.marcador-ambiente)` (D4) |
| `frontend/src/routes/+layout.svelte` | Import `@fontsource/material-symbols-outlined/400.css` (D8). Monta `<MarcadorAmbiente />` antes de `SnackbarHost`. `<svelte:head><title>` só fora de prod (D3/D6) |
| `frontend/src/lib/components/AppBar.svelte` | `.app-bar { top: var(--ambiente-faixa-altura, 0px) }` |
| `frontend/src/lib/components/NavDrawer.svelte` | `.sidebar { top: var(--ambiente-faixa-altura, 0px) }` |
| `frontend/src/routes/(app)/+layout.svelte` | `.splash` `min-height` desconta a faixa (só CSS; script e guards intocados) |
| `frontend/src/routes/(app)/espera/+page.svelte` | `.page` `min-height` desconta a faixa |
| `frontend/src/lib/components/ReservaItemsEditor.svelte` | `.resumo` `top` desconta a faixa (só CSS, R1-W2) |
| `frontend/src/routes/(print)/almoco/folha-takeout/+page.svelte` | `<title>{tituloAba("Folha de takeout")}</title>` |
| `frontend/src/routes/login/+page.svelte` | D7 (headline, linha de apoio, orbs → videira) + `min-height`/`theme-toggle` descontam a faixa |
| `frontend/.env.development` | `VITE_AMBIENTE=test` (+ comentário: vale para dev sem override e para o build do preview) |
| `frontend/.env.example` | Documenta `VITE_AMBIENTE` e os 3 valores. Corrige a menção a `.env.local` no cabeçalho para `.env.development.local` (AD-009), já que a linha é tocada |
| `frontend/.env.development.local` (gitignored, máquina local) | `VITE_AMBIENTE=local`. Não vai para o git |
| `frontend/.env.production` | **Nenhuma**: `VITE_AMBIENTE` fica deliberadamente ausente (D2). Registrado aqui para o Critic/Eval conferirem |
| `.github/workflows/deploy.yaml` | `VITE_AMBIENTE: ${{ inputs.environment }}` no `env:` de *Build frontend*. Comentário "8 VITE_*" → "9". `Upload Playwright report` também sobe `frontend/playwright-report-prod` e `frontend/test-results-prod` (R1-B3) |
| `.github/workflows/preview.yaml` | `env: VITE_AMBIENTE: test` no step *Build* do job `build`. `Upload Playwright report` também sobe os dois diretórios `-prod` (R1-B3) |
| `scripts/e2e-ci.mjs` | `VITE_AMBIENTE: 'local'` no `ENV`. Segundo passe com `prod` (camada 3), com `--output`/`PLAYWRIGHT_HTML_OUTPUT_DIR` próprios (R1-B3) |
| `.gitignore` (raiz) | `frontend/test-results-prod/` e `frontend/playwright-report-prod/` ao lado das entradas existentes (R1-B3) |
| `frontend/.prettierignore` | `test-results-prod/` e `playwright-report-prod/` ao lado das entradas existentes (R1-B3) |
| `.claude/procedures/LOCAL_DEV.md` | `VITE_AMBIENTE=local` nos dois templates de `.env.development.local` (bash e PowerShell) |
| `.claude/conventions/git-workflow.md` | §4: 8 → 9 `VITE_*`, `VITE_AMBIENTE` de `inputs.environment` e ausente de `.env.production` de propósito. A regra "valores por-ambiente vêm do GitHub Environment, nunca de literais no workflow" ganha **exceção explícita** para `VITE_AMBIENTE` (deriva do nome do environment no deploy; literal `test` no preview), citando AD-074 (R1-W8) |
| `.claude/conventions/frontend-svelte.md` | Nova subseção: marcador de ambiente (montagem única no layout raiz; contrato `--ambiente-faixa-altura` para toda tela nova com `100dvh`/sticky/fixed-top; `<title>` sempre via `tituloAba`). §8 "Material Symbols — subset obrigatório" reescrito: self-hosted via Fontsource, toda ligature renderiza, sem lista a manter (D8) |
| `.claude/conventions/testing.md` | §7: e2e de feature apresentacional = asserção de DOM sob ≥ 2 valores de build; mecanismo do segundo passe do `e2e-ci.mjs` |
| `.claude/skills/frontend-component/SKILL.md` | Linha ~135: tira "Material Symbols CDN" e a instrução de editar `text=`; passa a dizer "self-hosted via Fontsource, toda ligature disponível" |
| `.claude/skills/sdd-codificador/SKILL.md` | Linhas ~114 e ~270: remove as duas instruções/armadilhas do subset (obsoletas pela AD-075) |
| `.claude/skills/sdd-critico/SKILL.md` | Item 14 (~212): remove o check do subset `&text=`, ou o troca por "ícone vem de `.material-symbols-outlined` self-hosted; nada a checar além do nome da ligature existir" |
| `docs/ux/component-inventory.md` | Linha ~25: "subset declarado em `app.html &text=`" → "self-hosted via `@fontsource/material-symbols-outlined`" |
| `docs/ux/results.md` | Linha ~33 (tabela *Trade-offs documentados*): "Subset de Material Symbols em `app.html &text=`" → "Material Symbols self-hosted via Fontsource", vantagem "sem lista a manter; toda ligature renderiza", custo "+~324 KB no primeiro load" (AD-075, R1-W6) |
| `specs/STATE.md` | AD-074 (D1–D3) + AD-075 (D8; supera o item "Material Symbols subset") + bump de "Próxima entrada disponível" para AD-076 |

## Dependências entre passos

Numeração de `tasks.md`.

- **Bloco da fonte (P5–P8) é uma unidade:** P5 (pacote), depois P6 (classe em `global.css`) e P7 (import no layout raiz), e só então P8 (remover o Google do `app.html`). Remover antes deixaria os ícones quebrados entre passos.
- P1 (`ambiente.ts`) vem antes de tudo que o importa: P2, P9, P12 e P17.
- P4 (`global.css`, variável) define o contrato antes de qualquer consumidor (P13–P16b, P19). P9 não lê a variável (altura literal, R1-W5), mas a regra `:has(.marcador-ambiente)` do P4 depende da classe que o P9 cria.
- P9 (`MarcadorAmbiente`) antes de P10 (teste dele) e de P12 (layout raiz).
- P8 (`app.html`), P12 (layout raiz) e P17 (folha) antes de P20 (sentinela), que lê esses três fontes.
- P18 (asset) antes de P19 (login).
- P21 (gate de frontend) fecha o bloco P1–P20 antes da camada de build/deploy.
- P22–P26 (envs e workflows) antes de P27 (`e2e-ci.mjs`). O passe 1 depende de `VITE_AMBIENTE=local` no `ENV` do script e em `.env.development.local` (P24).
- P27b (artefatos do passe `prod`: workflows, `.gitignore`, `.prettierignore`) vem depois de P25/P26/P27 (R1-B3).
- P28 (`e2e/ambiente.test.ts`) depende de P1–P27b. P29 (suíte inteira, dois passes) roda por último no código.
- P30–P38 (docs, skills e STATE) no fim, refletindo o que foi efetivamente implementado.

## Paralelização

- Depois de P1/P4/P9: P13 (AppBar), P14 (NavDrawer), P15 (splash), P16 (espera), P16b (`ReservaItemsEditor`, R1-W2) e P17 (folha) são independentes entre si (um arquivo cada).
- P2, P10 e P11 (testes Vitest) são independentes entre si.
- P22–P26 (envs e workflows) são independentes do bloco de frontend e entre si.
- P30–P38 (docs e skills) são independentes entre si.
- **File locks (passos sequenciais, nunca paralelos):** `global.css` em P4 e P6. `routes/+layout.svelte` em P7 e P12. `login/+page.svelte` só em P19 (headline, videira e as correções de `min-height`/toggle no mesmo passo). `(app)/+layout.svelte` só em P15, `espera/+page.svelte` só em P16, `e2e-ci.mjs` só em P27, `deploy.yaml` em P25 e P27b, `preview.yaml` em P26 e P27b (R1-B3), `frontend-svelte.md` só em P32 (subseção do marcador + reescrita do §8 no mesmo passo).

## Riscos e questões em aberto

Para o Critic escrutinar:

1. **Ordem dos dois `<title>` (D6).** A premissa de que o `<title>` do filho vence o do layout raiz no Svelte 5 não foi verificada no fonte do compilador. Se for falsa, a folha mostraria `[Local] e-vinha` em vez de `[Local] Folha de takeout`. O e2e (#5) pega nos dois passes. Plano B, se cair: o layout raiz não renderiza `<title>` quando a rota já define o seu (ex.: `$page.route.id` começando com `/(print)`), ou cada rota passa a ter título próprio.
2. **Definição de "origem do app" (D8).** A dona escolheu self-host do Material Symbols (Q1 = b). Em prod, o SDK do Firebase Auth pode falar com endpoints do próprio projeto (`<authDomain>`, `googleapis` do Identity Toolkit) já no carregamento. Esses são backend do app, e mudar o fluxo de auth é não-objetivo. Por isso a definição exclui os backends do próprio app. No e2e (emulador) a asserção é estrita, só `localhost`. **Não verificado** se o SDK faz algum request ao emulador já no load de `/login`. Como é `localhost`, passa de qualquer forma. **Resolvido na Critic R1-W1:** as exceções viraram lista fechada em D8 e no Analyst. Em prod elas só são verificáveis manualmente.
3. **Impressão só na primeira página (D5).** **Aceito pela dona em 2026-10-09 (Q2 = a).** Fica registrado como limite conhecido, não como questão aberta.
4. **`:has()` como chave da variável.** Se o build-alvo tiver browser sem `:has` (Safari < 15.4, Chrome < 105, Firefox < 121), a variável fica `0px`: a faixa aparece íntegra (altura literal no componente, R1-W5), mas a AppBar gruda sob ela por 24px e as telas `100dvh` rolam 24px. É degradação, não perda de marcação. Audiência interna em celulares recentes.
5. **24px de altura útil permanentemente fora de prod.** Aceito pelo Analyst ("faixa fina"), mas a Caixa é desktop e densa. Critic avalia se 1.5rem é o tamanho certo.
6. **Dev local que esquece `.env.development.local` vê "Ambiente de teste".** É verdade semântica (fala com test-evinha), mas quem usa emulador sem a linha nova vê o rótulo errado até atualizar o arquivo. O `just e2e` local falha explicitamente nesse caso.
7. **Segundo passe do e2e.** Reiniciar o Vite na mesma porta exige esperar a 5173 liberar. No Windows, `taskkill /T /F` pode deixar a porta em TIME_WAIT por um instante. O Coder usa `stack-status --free=5173` em loop curto (até ~10 s) antes de subir. Validar o passe no Windows é "sob demanda" (CLAUDE.md) e fica fora do gate desta feature.
8. **Peso do asset (194 KB) no primeiro carregamento do login, no celular.** Não bloqueia (imagem absoluta, `decoding="async"`), mas é o maior arquivo estático do app. Otimizar exige tooling (`nix`) e fica de fora; candidato a quick task.
9. **Divergência registrada:** `inputs.environment` em vez de variável de GitHub Environment (D2). Não exige provisionamento nem ação fora do repo.
10. **FOUT dos ícones (D8).** O Fontsource declara `font-display: swap`; antes, o comportamento equivalia a block. Pode aparecer texto cru (`menu`) por um instante no primeiro carregamento sem cache. O plano B (`@font-face` próprio com `block`) está descrito em D8. Coder confere visualmente; Critic decide se o plano B entra já.
11. **Peso total novo no primeiro login sem cache:** ~324 KB (woff2 de ícones) + ~194 KB (videira). Ambos são same-origin e ficam em cache. A troca foi consciente: menos dependência de terceiro e fim da manutenção do subset.
12. **Skills SDD editadas (P34–P36).** Remover a regra do subset de `sdd-codificador`/`sdd-critico`/`frontend-component` muda o comportamento de sessões futuras. Também existem cópias em `.claude/worktrees/agent-*/`; essas **não** são tocadas (worktree alheia).

## Checklist do Architect

- [x] Abordagem encaixa no padrão existente. Sem backend; lógica em `$lib/*.ts` testável, componente em `$lib/components/`
- [x] Contrato de API definido antes de qualquer código: nenhum
- [x] Mudança de Firestore identificada: nenhuma
- [x] Auth + checagem de role antes de I/O: n/a (sem I/O novo; guards intocados)
- [x] Mutação com audit usa batch/transaction: n/a (sem mutação)
- [x] CORS considerado: sem origem nova (segundo passe reusa 5173)
- [x] Plano de teste: Vitest (resolvedor, componente, contraste, sentinela) + Playwright em dois valores de build; sem backend a testar
- [x] Smoke e2e decidido explicitamente: aplica, com escopo e veículo de dois passes definidos
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Paralelização e file locks declarados
- [x] Frontend: nenhum guard reativo novo nem alterado (`if (browser)` preservado onde existe); logout intocado; nenhum store novo
- [x] pt-BR em toda string nova (rótulos, prefixos, headline, linha de apoio)
- [x] Dependência nova (`@fontsource/material-symbols-outlined`) declarada em `package.json` + lock; nenhuma env var nova no backend
