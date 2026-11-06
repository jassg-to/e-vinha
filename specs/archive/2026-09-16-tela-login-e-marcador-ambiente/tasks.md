# Tasks: Tela de login — identidade da casa e marcador de ambiente

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências, paralelização, file locks e o porquê de cada decisão (D1–D8) em Architect.md.

### Camada: Firestore (rules / indexes)

_Nenhum passo._ Feature sem leitura nem escrita nova.

### Camada: Backend

_Nenhum passo._ Marcação no backend é não-objetivo.

### Camada: Frontend — lógica e contrato CSS

- [x] **Passo 1:** criar `frontend/src/lib/ambiente.ts` com `AmbienteId`, `Ambiente`, `resolverAmbiente(raw)`, `ambienteAtual()` e `tituloAba(base, amb?)` (Architect D1). Comparação exata após `trim()`, sem normalizar caixa. Rótulos e prefixos exatamente os da tabela D1. Único ponto do código que lê `import.meta.env.VITE_AMBIENTE`. **Done:** `npm run check` limpo.
- [x] **Passo 2:** criar `frontend/src/lib/ambiente.test.ts`: tabela do resolvedor (`"prod"`, `"test"`, `"local"`, `undefined`, `""`, `"  prod  "` → prod; `"PROD"`, `"production"`, `"teste"` → desconhecido) + `tituloAba` para os 4 ids (prod devolve a base intacta). **Done:** `npx vitest run src/lib/ambiente.test.ts` verde.
- [x] **Passo 3:** `frontend/src/app.d.ts`: declarar `interface ImportMetaEnv { readonly VITE_AMBIENTE?: string }` dentro do `declare global`. **Done:** `npm run check` limpo.
- [x] **Passo 4:** `frontend/src/lib/styles/global.css`: `:root { --ambiente-faixa-altura: 0px; }` + `:root:has(.marcador-ambiente) { --ambiente-faixa-altura: calc(1.5rem + env(safe-area-inset-top, 0px)); }`, com comentário apontando o AD-074 (D4). **Done:** `npm run lint` limpo.

### Camada: Frontend — Material Symbols self-hosted (D8; P5–P8 em sequência, nunca parcial)

- [x] **Passo 5:** em `frontend/`, `npm install @fontsource/material-symbols-outlined@^5.3.8` (vai para `dependencies`, ao lado de `@fontsource/roboto`; atualiza `package.json` + `package-lock.json`). **Done:** `npm ls @fontsource/material-symbols-outlined` mostra 5.3.x; o arquivo `node_modules/@fontsource/material-symbols-outlined/400.css` existe.
- [x] **Passo 6:** `frontend/src/lib/styles/global.css`: classe `.material-symbols-outlined` com cópia literal do bloco do Google listado em D8 + `font-feature-settings: "liga"`. Comentário: "antes vinha do CSS do Google Fonts; AD-075". **Done:** `npm run lint` limpo.
- [x] **Passo 7:** `frontend/src/routes/+layout.svelte`: `import "@fontsource/material-symbols-outlined/400.css";` junto dos imports do Roboto. **Done:** `npm run check` limpo.
- [x] **Passo 8:** `frontend/src/app.html`: remover os dois `<link rel="preconnect">` do Google, o `<link rel="stylesheet">` do Material Symbols e o comentário de inventário do subset; deixar uma linha de comentário apontando o import do layout raiz (AD-075). **Done:** `grep -c "fonts.g" frontend/src/app.html` = 0; `npm run dev` mostra os ícones da AppBar/drawer renderizados (inclusive um ícone que **não** estava no subset antigo, ex.: abrir o DevTools e trocar o texto de um span para `favorite`, que deve virar glifo).

### Camada: Frontend — marcador de ambiente

- [x] **Passo 9:** criar `frontend/src/lib/components/MarcadorAmbiente.svelte` (D4/D5). Prop opcional `ambiente: Ambiente = ambienteAtual()`. Renderiza só se `ambiente.rotulo !== null`: `<div class="marcador-ambiente" role="note" aria-label="Ambiente" data-ambiente={id}>{rotulo}</div>`. Tela: `position: sticky; top: 0; z-index: 1000; height: calc(1.5rem + env(safe-area-inset-top, 0px)); padding-top: env(safe-area-inset-top, 0px)`. A altura é **literal**: o componente **não** lê `--ambiente-faixa-altura`, só os consumidores leem. Sem `:has()`, a variável fica 0 e a faixa precisa continuar íntegra (R1-W5). Comentário no CSS lembrando que a expressão tem que bater com a do P4. rótulo centralizado, `font: var(--m3-label-medium)`, par de tokens por id via classe. `@media print`: `position: static; height: auto`, fundo branco, texto preto, borda 2px preta, peso 700. Zero hex. **Done:** `npm run check` e `npm run lint` limpos.
- [x] **Passo 10:** criar `frontend/src/lib/components/MarcadorAmbiente.test.ts`: para cada um dos 4 ids, render com `ambiente: resolverAmbiente(...)`. Em prod, nenhum `.marcador-ambiente`; nos demais, texto exato do rótulo, `role="note"` e `data-ambiente`. **Done:** teste verde.
- [x] **Passo 11:** criar `frontend/src/lib/ambienteContraste.test.ts`: parser mínimo dos blocos claro/escuro de `src/lib/styles/tokens.css` (via `fs`) e função de contraste WCAG local ao teste. Exige ≥ 4.5 para `tertiary/on-tertiary`, `inverse-surface/inverse-on-surface` e `error/on-error` nos 2 temas. Pior caso da marca-d'água: `bg = mix(primary 55%, black)`, `bg' = bg + (1 − bg) × 0.06`, e contraste(branco, bg') ≥ 4.5 nos 2 temas. Constante `OPACIDADE_MAX_VIDEIRA = 0.06` nomeada no teste (R1-B1: com 0.12 o tema escuro dá 4.10 e o teste reprova; com 0.06, 4.63). Também lê `src/routes/login/+page.svelte` (via `fs`) e confere que `.dark-sub` declara `color: white` sólido, sem `color-mix`/alfa, porque o pior caso calculado só vale para branco sólido. **Done:** teste verde. Trocar temporariamente a constante para 0.12 faz o caso do tema escuro falhar (conferir e reverter).
- [x] **Passo 12:** `frontend/src/routes/+layout.svelte` (depois do P7, mesmo arquivo): importar `MarcadorAmbiente`, `ambienteAtual` e `tituloAba`. Renderizar `<MarcadorAmbiente />` antes de `<SnackbarHost />`, fora de qualquer `{#if}`. Título só fora de prod: `<svelte:head>{#if ambienteAtual().id !== "prod"}<title>{tituloAba("e-vinha")}</title>{/if}</svelte:head>`, ou forma equivalente aceita pelo Svelte 5. **Done:** `npm run check` limpo; `npm run dev` mostra a faixa **"Ambiente não identificado"** e a aba "[Não identificado] e-vinha". É o esperado neste ponto: `VITE_AMBIENTE` só entra em `.env.development` no P22 e em `.env.development.local` no P24, e é o P24 que confere "Ambiente local" (R1-W3).

### Camada: Frontend — consumidores do contrato `--ambiente-faixa-altura`

- [x] **Passo 13:** `frontend/src/lib/components/AppBar.svelte`: `.app-bar { top: var(--ambiente-faixa-altura, 0px); }`. **Done:** a AppBar gruda abaixo da faixa ao rolar (`/almoco/caixa` no dev).
- [x] **Passo 14:** `frontend/src/lib/components/NavDrawer.svelte`: `.sidebar { top: var(--ambiente-faixa-altura, 0px); }`. **Done:** rail alinhado à AppBar em ≥ 1024px.
- [x] **Passo 15:** `frontend/src/routes/(app)/+layout.svelte`: só o CSS de `.splash`, `min-height: calc(100dvh - var(--ambiente-faixa-altura, 0px))`. Script e guards intocados. **Done:** `npm run check` limpo.
- [x] **Passo 16:** `frontend/src/routes/(app)/espera/+page.svelte`: `.page { min-height: calc(100dvh - 64px - var(--ambiente-faixa-altura, 0px)); }`. **Done:** `/espera` sem rolagem vertical **nova** em 390×844. Hoje ela já rola 32px, por causa de `main { padding: 1rem }` + `.page { min-height: calc(100dvh - 64px) }`. Isso é preexistente e fica (R1-B2); o critério é a rolagem não crescer com a faixa.
- [x] **Passo 16b — `.resumo` do `ReservaItemsEditor` desconta a faixa (R1-W2).** `frontend/src/lib/components/ReservaItemsEditor.svelte` (~l.353, dentro de `@container (min-width: 46rem)`): `.resumo { top: calc(1rem + var(--ambiente-faixa-altura, 0px)); }`. Só desconta a faixa: **não** somar os 64px da AppBar. A sobreposição com a AppBar é preexistente e fora de escopo, e somar mudaria prod (Architect D4). **Done:** `npm run check`/`lint` limpos; em prod (variável 0) o `top` computado continua `16px`.
- [x] **Passo 17:** `frontend/src/routes/(print)/almoco/folha-takeout/+page.svelte`: `<title>{tituloAba("Folha de takeout")}</title>` (importa `tituloAba`). **Done:** `npm run check` limpo.

### Camada: Frontend — login

- [x] **Passo 18:** baixar `https://extras.ceallankardec.org.br/videira_kardec.png` para `frontend/static/videira-kardec.png` e conferir que o `sha256sum` é `83eb7eb1537e9b7b558fe022f96c82655b4ac8a8ebed7ddbaded88d141d4cb39`. Se o hash divergir, **parar e reportar** (a imagem mudou na origem), sem commitar outro arquivo. **Done:** arquivo presente e hash confere.
- [x] **Passo 19:** `frontend/src/routes/login/+page.svelte` (D7), num passo só por causa do file lock:
  - remover os 4 `.orb` (markup + CSS) e `.dark-pre` (markup + CSS);
  - `.dark-headline` passa a conter `<h1 class="dark-title">Você chegou no lugar certo.</h1>` + `<p class="dark-sub">Os dados de trabalho das atividades da casa ficam aqui.</p>`; ajustar o `clamp` do `.dark-title` para caber sem corte em 320px; `.dark-sub { color: white; }` sólido, com a hierarquia vindo de tamanho e peso (R1-B1);
  - `<img class="videira" src="/videira-kardec.png" alt="" aria-hidden="true" data-decorativo width="2457" height="987" decoding="async">` como primeiro filho de `.panel-dark`, com comentário de proveniência (URL de origem, sha256, domínio público 1862). CSS: `position: absolute` ancorada à direita, mais larga que o painel, com a **borda inferior acima do topo do `.dark-footer`**, para não passar sob o rodapé de `white 40%` (R1-W4). O `bottom` é um **offset com folga** por breakpoint, não um cálculo exato: `calc(<padding-bottom do breakpoint> + 1.5rem)` (mobile 1.75rem, desktop 2.5rem). O rodapé não declara `line-height` (herda `normal`), então a altura exata dele não é exprimível em CSS. A asserção de bounding box do e2e #2 é o árbitro; se reprovar, aumentar a folga. **Não** tocar o `line-height` do rodapé, que é NÃO MUDA (R2-W1), `pointer-events: none`, `filter: invert(1)`, `mix-blend-mode: screen`, `opacity` ≤ 0.06 (comentário citando `OPACIDADE_MAX_VIDEIRA` do Passo 11; R1-B1);
  - `.root` e `.panel-dark` (desktop): `min-height: calc(100dvh - var(--ambiente-faixa-altura, 0px))`; `.theme-toggle-fixed { top: calc(1rem + var(--ambiente-faixa-altura, 0px)); }`;
  - painel claro, fluxo de auth e rodapé intocados (Delta: NÃO MUDA).

  **Done:** `npm run check`/`lint` limpos; inspeção visual em 320, 390 e 1280px, tema claro e escuro.
- [x] **Passo 20:** criar `frontend/src/lib/ambienteSentinela.test.ts` (`fs` + varredura de `src/routes`): (a) `src/routes/+layout.svelte` contém `<MarcadorAmbiente`; (b) todo `<title>` em `src/routes/**/*.svelte` casa `/<title>\{tituloAba\(/`; (c) `src/app.html` não contém `fonts.googleapis.com` nem `fonts.gstatic.com`; (d) a expressão do `height` de tela em `src/lib/components/MarcadorAmbiente.svelte` é idêntica à de `--ambiente-faixa-altura` na regra `:root:has(.marcador-ambiente)` de `src/lib/styles/global.css`. Comparar depois de normalizar espaços, e ignorar o bloco `@media print` (`height: auto`). Isso evita que as duas cópias divirjam (R2-N1). **Done:** teste verde. Trocar temporariamente o `<title>` da folha por texto cru faz o teste falhar (conferir e reverter).
- [x] **Passo 21:** gate de frontend: `just lint`, `just check`, `just test-web`, `just build`. **Done:** os quatro limpos; o build não emite aviso de rota ambígua; o woff2 de ícones aparece em `build/_app/immutable/assets/`.

### Camada: Config / build / deploy

- [x] **Passo 22:** `frontend/.env.development`: `VITE_AMBIENTE=test` + comentário (vale para dev sem override e para o build do preview; aponta test-evinha). **Done:** arquivo atualizado.
- [x] **Passo 23:** `frontend/.env.example`: documentar `VITE_AMBIENTE` (`prod`/`test`/`local`; ausente ou outro valor = "não identificado"; **nunca** declarar em `.env.production`). Corrigir no cabeçalho a menção a `.env.local` para `.env.development.local` (AD-009). **Done:** `npm run lint` limpo (se o prettier cobrir o arquivo).
- [x] **Passo 24:** `frontend/.env.development.local` (gitignored, máquina local): acrescentar `VITE_AMBIENTE=local`. **Done:** `git status` não lista o arquivo; `npm run dev` mostra "Ambiente local".
- [x] **Passo 25:** `.github/workflows/deploy.yaml`, step *Build frontend*: acrescentar `VITE_AMBIENTE: ${{ inputs.environment }}` ao `env:`. Atualizar o comentário ("As 8 VITE_*" → "As 9 VITE_*") e explicar que `VITE_AMBIENTE` fica fora de `.env.production` de propósito, para que a omissão vire "não identificado" e não "prod". **Não** tocar `.env.production`. **Done:** YAML válido (`git diff` revisado); `.env.production` sem `VITE_AMBIENTE`.
- [x] **Passo 26:** `.github/workflows/preview.yaml`, job `build`, step *Build*: `env: VITE_AMBIENTE: test` + comentário curto. **Done:** YAML válido.
- [x] **Passo 27:** `scripts/e2e-ci.mjs`:
  - (a) `VITE_AMBIENTE: 'local'` no `ENV`, comentado junto das outras duas `VITE_*`;
  - (b) depois do Playwright principal, **segundo passe**: `killTree` do Vite; polar `stack-status --free=5173` por até ~10 s; subir o Vite de novo com `{ ...ENV, VITE_AMBIENTE: 'prod' }` (log separado `e2e-dev-prod.log`); `--wait`; aquecer `/login`; rodar `playwright test e2e/ambiente.test.ts --output=test-results-prod` com `E2E_AMBIENTE_ESPERADO=prod` e `PLAYWRIGHT_HTML_OUTPUT_DIR=playwright-report-prod` no env. Os dois diretórios são próprios para não apagar o trace e o relatório do passe 1 (R1-B3). `startLogged`/`runSync` hoje fixam `env: ENV`, então passam a aceitar um env explícito;
  - O segundo passe roda mesmo se o primeiro falhar, e o exit é 1 se qualquer um falhar. `dumpLogs` inclui o log do passe prod. `process.argv.slice(2)` vai só para o primeiro passe. Atualizar o cabeçalho do script.

  **Done:** `node --check scripts/e2e-ci.mjs` ok.
- [x] **Passo 27b — Artefatos do passe `prod` (R1-B3).**
  - `.github/workflows/deploy.yaml` (`Upload Playwright report`, ~l.172) e `.github/workflows/preview.yaml` (idem, ~l.226): acrescentar `frontend/playwright-report-prod` e `frontend/test-results-prod` ao `path:`.
  - `.gitignore` raiz (~l.91–92): `frontend/test-results-prod/` e `frontend/playwright-report-prod/`.
  - `frontend/.prettierignore`: `test-results-prod/` e `playwright-report-prod/`.
  - **Done:** depois de um `just e2e-ci` local, `git status` não lista os diretórios `-prod`; `npm run lint` limpo; os dois `path:` do upload listam os quatro diretórios.

### Camada: Smoke e2e (Playwright)

- [x] **Passo 28:** criar `frontend/e2e/ambiente.test.ts` cobrindo as linhas 1, 2, 2b, 3, 4, 5, 6 e 7 da tabela *Escopo de `e2e/ambiente.test.ts`* do Architect.md, parametrizado por `const ESPERADO = process.env.E2E_AMBIENTE_ESPERADO ?? "local"` (só `local`/`prod`; outro valor faz `throw` no topo do arquivo). Usa `test`/`authedPage` de `./fixtures/index.ts` com `role: "almoco"` (linhas 3, 5 e 7) e `"sem-role"` (linha 4); `page` sem auth para o login (linhas 1, 2, 2b). Linha 2: em 390×844 e 1280×800, `boundingBox` da `.videira` termina acima do topo do `.dark-footer` (R1-W4). Linha 2b: o listener de request é registrado antes do `goto`, e a falha lista as URLs ofensoras. Linha 7: a asserção principal é a largura do ícone (≤ 32px). A auxiliar é `document.fonts` conter uma face `Material Symbols Outlined` com `status === "loaded"`. **Não** usar `document.fonts.check()`, que devolve `true` também sem face nenhuma (R1-W7). Linha 6: a vertical de `/espera` tolera o padding vertical computado do `main` (transbordo preexistente, R1-B2); a de `/login` é estrita. Mensagens de falha dizem o rótulo e o título vistos. **Done:** `just e2e` (com `just all` rodando) verde no passe `local`.
- [x] **Passo 29:** rodar `just e2e-ci` (suíte inteira + passe `prod`). **Done:** os dois passes verdes, e nenhum teste pré-existente quebrou pela faixa ou pela troca de fonte. Se algum quebrar por geometria, consertar o teste, nunca a faixa (Architect, *Ajuste nos testes e2e existentes*).

### Camada: Documentação, skills e decisões

- [x] **Passo 30:** `.claude/procedures/LOCAL_DEV.md` §2: `VITE_AMBIENTE=local` nos dois templates de `.env.development.local` (bash e PowerShell), com uma linha explicando que sem ela o rótulo cai em "Ambiente de teste". **Done:** os dois templates atualizados.
- [x] **Passo 31:** `.claude/conventions/git-workflow.md` §4: 8 → 9 `VITE_*`; `VITE_AMBIENTE` vem de `inputs.environment`, não de `vars`, e fica ausente de `.env.production` de propósito; o preview declara `test`. A frase "Valores por-ambiente vêm do GitHub Environment, nunca de literais no workflow" (~l.60) ganha **exceção explícita**: `VITE_AMBIENTE` deriva do nome do environment (`inputs.environment`, deploy) ou é o literal `test` (preview), por AD-074. Assim a regra geral não parece violada (R1-W8). **Done:** seção atualizada; a exceção cita AD-074.
- [x] **Passo 32:** `.claude/conventions/frontend-svelte.md`, num passo só (file lock): (a) subseção "Marcador de ambiente": montagem única no layout raiz, contrato `--ambiente-faixa-altura` (toda tela nova com `100dvh`, sticky ou fixed-top desconta a variável; o **próprio** `MarcadorAmbiente` **não** lê a variável e usa altura literal de propósito, porque sem `:has()` a variável é 0 e a faixa colapsaria (R1-W5); a sentinela (d) do P20 trava a igualdade das duas expressões (R2-N2)) e `<title>` sempre via `tituloAba` (com sentinela); (b) §8 "Material Symbols — subset obrigatório" reescrito: self-hosted via `@fontsource/material-symbols-outlined`, classe em `global.css`, toda ligature disponível, nenhuma lista a manter (AD-075). **Done:** as duas mudanças escritas.
- [x] **Passo 33:** `.claude/conventions/testing.md` §7: feature apresentacional sem mutação usa asserção de DOM sob ≥ 2 valores de build; documentar o mecanismo `E2E_AMBIENTE_ESPERADO` + segundo passe do `e2e-ci.mjs`. **Done:** parágrafo escrito.
- [x] **Passo 34:** `.claude/skills/frontend-component/SKILL.md` (~linha 135): tirar "Material Symbols CDN" e a instrução de editar `text=` em `app.html`; passa a dizer "self-hosted via Fontsource, toda ligature disponível (AD-075)". **Done:** `grep -n "text=" .claude/skills/frontend-component/SKILL.md` não acha a instrução antiga.
- [x] **Passo 35:** `.claude/skills/sdd-codificador/SKILL.md`: remover a instrução do subset (~linha 114) e a armadilha "ícone ausente do subset" (~linha 270), ambas obsoletas pela AD-075. **Done:** `grep -n "subset" .claude/skills/sdd-codificador/SKILL.md` sem menção ao Material Symbols.
- [x] **Passo 36:** `.claude/skills/sdd-critico/SKILL.md`, item 14 (~linha 212): remover o check do subset `&text=`. Para não renumerar a lista, trocar o texto por "Ícones Material Symbols: self-hosted (AD-075); nada a checar além de a ligature existir". **Done:** item atualizado; a numeração da lista não muda.
- [x] **Passo 37:** docs de UX que citam o subset:
  - `docs/ux/component-inventory.md` (~linha 25): "subset declarado em `app.html &text=`" → "self-hosted via `@fontsource/material-symbols-outlined` (AD-075)";
  - `docs/ux/results.md` (~linha 33, tabela *Trade-offs documentados*): reescrever a linha "Subset de Material Symbols em `app.html &text=`" para "Material Symbols self-hosted via Fontsource (AD-075)", vantagem "sem lista a manter; toda ligature renderiza", custo "+~324 KB no primeiro load" (R1-W6).

  **Done:** `grep -rn "&text=" docs/ux/` sem match.
- [x] **Passo 38:** `specs/STATE.md`:
  - registrar **AD-074**: `VITE_AMBIENTE` explícita; ausente de `.env.production`; prod/test de `inputs.environment`; marcador montado só no layout raiz; contrato `--ambiente-faixa-altura`; verificação em dois passes;
  - registrar **AD-075**: Material Symbols self-hosted via Fontsource; supera a regra do subset; decisão da dona em 2026-10-09;
  - mudar "Próxima entrada disponível" para AD-076;
  - **não** reescrever as entradas históricas que citam o subset.

  **Done:** os dois ADs escritos e o contador atualizado.
