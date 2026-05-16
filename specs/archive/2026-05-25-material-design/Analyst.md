# Analyst: Material Design Overhaul

> Phase 1 — Problem definition. Approved before architecture begins.

## Goal / Outcome

**Scope classification:** Complex

O sistema e-vinha está funcionando ponta-a-ponta (bootstrap concluído em 2026-05-23) mas a UI é HTML cru sem design system: títulos `<h1>`, botões nativos, tabelas sem estilo, mensagens de erro como `<p class="error">`. Não há tokens, tipografia, espaçamento ou padrão visual.

Esta feature aplica **Material Design 3 (Material You)** a todas as telas existentes para o sistema parecer um produto coeso ao invés de um protótipo. O resultado esperado é uma experiência consistente, mobile-first (com adaptação para desktop nos papéis que precisam), e visualmente alinhada às convenções que o público brasileiro já reconhece de apps Android / Gmail / Google Workspace.

A migração também introduz suporte a **tema escuro** com toggle manual no header, decisão tomada agora porque o custo de inserir depois (refatorar todos os componentes para usar tokens role-based ao invés de cores hard-coded) é maior que incluir junto.

Por fim, esta feature **implica o upgrade Svelte 4 → 5**, porque a biblioteca escolhida (`m3-svelte`) exige Svelte 5 como peer dependency. Não é um non-goal — é trabalho obrigatório no caminho crítico.

## Scope

**Included:**

- Aplicar Material Design 3 a **todas as 7 telas existentes**:
  - `/login`
  - `/(app)/` (hub de navegação)
  - `/(app)/espera`
  - `/(app)/almoco`
  - `/(app)/atendimento`
  - `/(app)/admin`
  - `/(app)/admin/auditoria`
- Upgrade da toolchain frontend para Svelte 5 (runes ou modo legacy, decisão do Architect)
- Adoção da biblioteca `m3-svelte` como fonte de componentes Material 3
- Tema **claro + escuro** com toggle manual visível no top app bar; preferência persistida no cliente
- Paleta default do Material 3 (source color roxo padrão); decisão de cor da JASSG fica fora de escopo desta feature
- Top app bar persistente nas rotas autenticadas, com:
  - Nome/logo do sistema
  - Toggle de tema (claro/escuro)
  - Identificação do usuário (avatar ou nome)
  - Botão de logout
- Navegação primária mobile-first: padrão M3 responsivo (navigation bar / rail / drawer conforme viewport — decisão do Architect)
- Estados de loading via M3 progress indicators (linear ou circular)
- Mensagens de erro via M3 snackbar com fila de até 5 mensagens, deduplicação bump+counter e um snackbar visível por vez (M3-strict), substituindo os atuais `<p class="error">`
- Componentes M3 substituem nativos onde aplicável: button, text field, select / dropdown menu, checkbox, card, data table (admin / auditoria), dialog (se confirmações forem necessárias — caso surjam)
- Tipografia Material 3 (Roboto Flex via Google Fonts ou Roboto bundled — Architect decide)
- Material Symbols como sistema de ícones
- A11y baseline preservada (focus rings M3, contraste suficiente em ambos os temas, labels pt-BR mantidos)
- Adaptação da tabela do admin / auditoria para mobile: padrão Material (cards empilhados em viewports pequenos, tabela em médios/grandes)

**Excluded (non-goals):**

- Qualquer mudança no **backend** (Go / Firestore / API contracts). Esta feature é puramente frontend.
- Novas funcionalidades de negócio (novos campos, novos fluxos, novas regras de permissão).
- Telas que ainda não existem (Caixa, Recepção, escalas, agendamento, etc.) — quando forem criadas, já nascerão Material 3.
- Auditoria completa de acessibilidade (WCAG AA explícito) — fica como follow-up. A11y baseline do M3 é o piso.
- Personalização de paleta com cores da JASSG (verde/azul institucional). Default M3 agora; trocar cor-fonte depois é trabalho de 10 min.
- Internacionalização (i18n) — sistema continua pt-BR-only.
- Otimização de performance além do que `m3-svelte` entrega por default (tree-shaking).
- Splash screen, animações elaboradas, transições de página customizadas — usar defaults do M3.
- Testes E2E novos. Tests unitários existentes devem continuar passando após o upgrade.
- Mudanças em CI/CD, deploy, Cloud Run, Firebase Hosting config.

## Behaviour

Statements declarativos do que o sistema deve fazer. Implementação fica para Phase 2.

### Sistema visual

- Quando uma rota autenticada renderiza, o sistema deve exibir um **top app bar persistente** com identificação do produto, toggle de tema, identificação do usuário e ação de logout.
- Quando o usuário acessa `/login`, o sistema **não deve** exibir o app bar nem nenhum elemento de navegação autenticada — a tela é standalone.
- Quando o usuário ativa o toggle de tema, o sistema deve trocar imediatamente entre os temas claro e escuro em todas as telas, sem flash de tema antigo (FOUC) em recargas futuras.
- Quando o usuário recarrega a página, o sistema deve restaurar o tema previamente escolhido. Na primeira visita (sem preferência salva), o sistema deve usar a preferência do SO (`prefers-color-scheme`) como padrão inicial.
- Quando um componente apresenta estado de carregamento, o sistema deve exibir um indicador de progresso Material 3 (linear ou circular) ao invés de apenas desabilitar controles.
- Quando uma operação retorna erro, o sistema deve enfileirar um **snackbar** Material 3 com a mensagem em pt-BR ao invés de exibir texto inline vermelho.
- Quando há snackbars enfileirados, o sistema deve exibir **apenas um por vez** (M3-strict). O próximo entra em cena quando o anterior auto-fecha ou é dismissado.
- Quando uma nova mensagem chega e há uma **mensagem idêntica** (mesmo texto + mesma severidade) na fila ou visível, o sistema deve **não duplicar** o snackbar; em vez disso, deve incrementar um contador no snackbar existente (badge `×N`) e resetar seu timer de auto-fecho.
- Quando a fila já contém 5 mensagens distintas e uma sexta mensagem distinta chega, o sistema deve **descartar a mais antiga ainda não exibida** (ou recusar a nova — Architect decide qual estratégia preserva melhor a UX). Mensagem atualmente visível não é descartada por overflow.
- Cada snackbar deve ser dismissível manualmente e auto-fechar após o timeout padrão M3.

### Navegação

- Quando o viewport for **mobile** (largura < breakpoint M3 de "expanded"), o sistema deve apresentar navegação primária em padrão mobile (navigation bar inferior, drawer modal, ou ambos — Architect decide).
- Quando o viewport for **desktop / larga**, o sistema deve apresentar navegação adequada (navigation rail ou drawer permanente — Architect decide), mantendo o app bar.
- Quando o usuário trabalhador estiver sem nenhum papel atribuído (`role === 'trabalhador'` e `roles === {}`), o sistema deve direcioná-lo para `/espera` com navegação reduzida (sem links de módulos, apenas tema toggle + logout).

### Tela `/login`

- Quando o usuário não autenticado acessa `/login`, o sistema deve exibir uma tela centralizada com:
  - Nome do produto em tipografia M3 display ou headline
  - Subtítulo curto explicando o sistema
  - Botão M3 "Entrar com Google" (filled button com ícone Google opcional)
  - Toggle de tema (porque o usuário pode preferir abrir o sistema já no tema escolhido)
  - Mensagens de erro via snackbar
- Estado de loading durante autenticação: progress indicator + botão desabilitado + label "Entrando…" (mantém comportamento atual).

### Tela `/(app)/` (hub)

- Quando o usuário autenticado tem múltiplos papéis, o sistema deve exibir cards M3 (um por módulo acessível), substituindo os `<a class="card">` atuais.
- Cada card deve mostrar título do módulo, ícone Material Symbols apropriado, e ser clicável inteiro (não só o texto).
- Saudação ("Olá, {nome}") em tipografia M3 body large ou title.

### Tela `/(app)/espera`

- Quando o trabalhador acessa `/espera`, o sistema deve exibir uma mensagem de espera centrada, informações de cadastro, e botão "Atualizar" como **filled tonal button** ou similar.
- O botão "Atualizar" deve mostrar progress indicator inline durante o refresh.

### Tela `/(app)/admin` e `/(app)/admin/auditoria`

- Quando o viewport é desktop, o sistema deve exibir os dados em uma **tabela Material 3** (data table) preservando todas as colunas atuais.
- Quando o viewport é mobile, o sistema deve adaptar a tabela em **cards empilhados** (uma linha = um card com pares label/valor) — padrão M3 para data-heavy em mobile.
- Os `<select>` nativos devem ser substituídos por componentes M3 (dropdown menu ou select chip — Architect decide).
- O checkbox "Mostrar apenas aguardando aprovação" deve ser um M3 checkbox componente.
- O link para `/admin/auditoria` deve ser um M3 button (outlined ou text).

### Tela `/(app)/almoco` e `/(app)/atendimento`

- Aplicar os mesmos primitivos M3 (botões, text fields, cards) ao conteúdo existente, preservando 100% do comportamento funcional.

## Rules & Constraints

- **Zero mudança de comportamento funcional.** Toda interação que funciona hoje deve continuar funcionando após o overhaul. Esta é uma migração visual + de toolchain (Svelte 4→5), não de funcionalidade.
- **Zero mudança no backend.** Nenhuma rota, payload, contrato ou regra de permissão é alterada.
- **Tipografia, espaçamento e cores devem vir exclusivamente dos tokens Material 3.** Sem valores hard-coded de pixel ou hex.
- **Pt-BR preservado em todos os textos visíveis** ao usuário (CLAUDE.md regra estável).
- **Datas e formatos** mantidos: `dd/MM/yyyy`, 24h, CAD. M3 não muda isso.
- **Mobile-first** para todas as telas (memória do projeto: todas as personas exceto Caixa/Recepção são mobile; Caixa/Recepção ainda nem existem).
- **A11y baseline M3 mantida**: focus rings visíveis, contraste WCAG AA em ambos os temas, labels e ARIA do `m3-svelte` preservados.
- **Build estático preservado**: continua `adapter-static` com `fallback: 'index.html'`. M3 não pode introduzir nenhum runtime de servidor (CLAUDE.md decisão arquitetural permanente).
- **CORS e auth flow inalterados.** A feature não toca em `firebase.ts`, `api.ts`, stores de auth ou middleware backend.
- **Justfile / CI / deploy inalterados** — exceto pelo que `m3-svelte` exigir de toolchain (ex.: Svelte 5 no `package.json`, eventual ajuste em `svelte.config.js`).
- **Vite build em modo SSR-shell** deve continuar funcionando. Componentes M3 não podem quebrar o pre-render de shell estático (todo `goto()` em `$:` continua atrás de `if (browser)`).
- **Bundle size sem orçamento formal.** A audiência é interna e cativa (~5-50 usuários), download não é gargalo. O Architect não precisa otimizar bytes a menos que isso impacte runtime.
- **Compatibilidade com dispositivos de ~10 anos atrás é o constraint real.** O sistema deve permanecer **utilizável** (sem travas, sem crashes de aba, sem jank perceptível durante interação primária) em hardware classe Moto G4 / iPhone 6s / Galaxy S6 — ~1-2 GB de RAM total, CPUs ARMv7-v8 antigas, ~500 MB-1 GB disponíveis ao navegador. "Utilizável" não significa "rápido"; significa que abrir o app, navegar e completar operações primárias funciona sem regredir em relação à versão atual (HTML cru). Memória em uso e custo de animações são as métricas que importam — não o tamanho do bundle.
- **Dark mode persistente**: chave em `localStorage`, com fallback em `prefers-color-scheme` na primeira visita. Sem persistência no Firestore (over-engineering para esta feature; pode virar follow-up).
- **Tests existentes devem continuar passando** após o upgrade Svelte 5 + M3. Falhas em testes durante a migração são bloqueio, não opção de skip.

## Edge Cases

| Cenário | Comportamento esperado |
|---|---|
| Svelte 4 → 5: componentes usam `export let` / `$:` | Migrar para runes (`$state`, `$derived`, `$effect`) ou manter modo legacy via `compatibility.componentApi: 4`. Architect decide o trade-off (futuro-proofing vs custo). |
| `vite build` executa componentes em Node para gerar shell estático | `m3-svelte` precisa ser SSR-safe nesse caminho. Se quebrar, isolar imports M3 atrás de `if (browser)` ou `onMount`. |
| Toggle de tema antes do JS carregar | Aplicar tema via script inline `<head>` no `app.html` baseado em `localStorage` + `prefers-color-scheme`. Evita FOUC. |
| Usuário em `/espera` (trabalhador sem roles) | Navegação reduzida: app bar tem só tema + logout, sem links de módulos. |
| Tabela do admin em mobile | Adaptação para card list (uma linha = um card empilhado). Inputs (select de papel, select de módulo) ficam dentro do card. |
| Snackbar idêntico já visível ou na fila quando nova mensagem chega | Não duplicar. Incrementar contador `×N` no existente e resetar seu timer. |
| 6ª mensagem distinta chega com 5 já na fila | Descartar a mais antiga ainda **não exibida** (estratégia drop-tail-of-queue). Snackbar atualmente visível nunca é descartado por overflow. Estratégia exata fica para o Architect se a UX justificar diferente (ex.: drop-head). |
| Loading indicator durante chamada de API rápida (<100ms) | Aceitável piscar brevemente. Não vale a pena debouncing nesta primeira leva. |
| Roboto Flex / Material Symbols offline (sem internet) | Fonts hospedadas via Google Fonts CDN — comportam-se como hoje (sistema é online-first). Sem fallback offline nesta feature. |
| Memória / runtime em dispositivos de ~10 anos (Moto G4-class) | Custos a vigiar pelo Architect: (a) variable fonts (Roboto Flex, Material Symbols variable) consomem mais RAM ao parsear que fonts estáticas — pesar trocar por Roboto estático + ícones subsetados; (b) ripple effects do M3 criam DOM + animações em cada toque, considerar `prefers-reduced-motion` ou versão reduzida; (c) box-shadows complexas (elevation) são caras no compositor — alternativa M3 é usar tonal surfaces; (d) data table do admin com muitos usuários: avaliar virtualização (render só rows visíveis) se a lista crescer; (e) `contain: layout style paint` em cards repetidos pode ajudar. Architect escolhe o subset de mitigações conforme medição. |
| FOUC do tema em dispositivos lentos (JS demora a hidratar) | Script inline no `<head>` do `app.html` aplica `data-theme` no `<html>` antes do JS rodar, baseado em `localStorage` + `prefers-color-scheme`. Tema correto desde o primeiro paint. |
| `m3-svelte` quebra em alguma versão do Vite/SvelteKit atual | Architect deve verificar compatibilidade antes de comitar a escolha. Plano B: SMUI ou MWC (já listados como alternativas). |
| Caixa e Recepção (ainda não existem) | Fora de escopo. Quando forem criadas, herdarão o design system desktop-friendly da Architect. |
| Auditoria (`/admin/auditoria`) | Mesma adaptação do admin: tabela em desktop, cards em mobile. Os dados são read-only, então sem inputs M3. |

## Open Questions

| Pergunta | Resposta |
|---|---|
| Biblioteca Material? | **m3-svelte** (Material 3 nativo em Svelte). Implica upgrade Svelte 4 → 5 dentro do escopo. |
| Escopo da primeira leva? | **Todas as 7 telas de uma vez.** Um PR só, consistência total na saída. |
| Versão Material 2 ou 3? | **Material 3** (Material You). Padrão atual do Google; M2 está em manutenção. |
| Dark mode entra agora? | **Sim**, com **toggle manual no header**. Preferência salva em `localStorage` com fallback em `prefers-color-scheme`. |
| Cores da paleta? | **Default Material 3** (source color roxo padrão). Trocar para cor da JASSG fica como tarefa pequena follow-up. |
| Roboto Flex via CDN ou bundled? | Decisão do Architect. CDN é mais simples; bundled garante consistência offline. |
| Componentes não cobertos por `m3-svelte` | Decisão do Architect: fallback para HTML nativo estilizado com tokens M3, ou compor a partir dos primitivos da biblioteca. |
| Modo Svelte 5 (runes vs legacy)? | Decisão do Architect. Recomendação: runes para todos os arquivos novos (`+layout.svelte` raiz, app bar) e legacy compat para os existentes para minimizar diff. |
| Comportamento da fila de snackbars? | **Fila de até 5, 1 visível por vez (M3-strict), deduplicação bump+counter** (mensagens idênticas viram `×N` no existente em vez de duplicar). Estratégia de overflow (drop-tail) é o default; Architect pode ajustar se a UX justificar. |
| Orçamento de bundle? | **Sem orçamento formal.** Audiência interna (~5-50 usuários cativos) — download não é o gargalo. Constraint real é **runtime / memória em dispositivos ~10 anos atrás** (Moto G4-class). O Architect escolhe mitigações (fonts estáticas em vez de variable, subset de Material Symbols, ripple reduzido, tonal surfaces, virtualização da tabela, etc.) conforme medição. |

## Analyst Checklist

- [x] Goal é amarrado a uma necessidade do usuário (sistema parecer produto, não protótipo; consistência visual; suporte a dark mode demandado por uso prolongado)
- [x] Scope boundaries explícitos — todas as 7 telas in, backend e telas inexistentes out
- [x] Todas as ambiguidades resolvidas — biblioteca, versão, escopo, dark mode, paleta confirmados
- [x] Behaviour é declarativo, não prescritivo — "o sistema deve exibir snackbar" sem dizer qual componente exato
- [x] Edge cases identificados — Svelte 5 upgrade, SSR shell, FOUC do tema, mobile da tabela, bundle size
- [x] Non-goals previnem scope creep — backend, novas features, telas novas, i18n, perf custom, paleta JASSG todos explicitamente fora
