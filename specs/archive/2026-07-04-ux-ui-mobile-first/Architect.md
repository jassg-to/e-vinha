# Architect: UX/UI Mobile-First — e-vinha

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Natureza desta spec (ler antes de tudo)

Esta **não é** uma feature SDD típica que decompõe em passos atômicos backend→frontend executados de cabo a rabo pelo `sdd-codificador` sem intervenção. É uma **iniciativa de UX/UI colaborativa, humano-no-loop**, abrangendo ~10 telas e 11 componentes, cujo modo de trabalho foi fixado pelo Analyst (Q6): *"Discutir → Documentar → Definir critérios → Atualizar spec → Implementar. Nenhum código antes do plano aprovado"*, com **screenshot + aprovação do UX lead antes de cada mudança de tela** (Comportamento declarado, Analyst.md §112-118).

Consequência para o desenho:

- **O que o Architect fixa concretamente agora:** as decisões de *fundação* (paleta de tokens, identidade, AppBar, dark mode), os *contratos de API de cada componente da biblioteca*, e o *processo*. Essas são decidíveis e estáveis.
- **O que é deliberadamente diferido para o loop colaborativo:** as escolhas de pixel por tela (qual primitiva entra onde, microcopy final, ajuste fino de densidade). Fingir enumerá-las aqui seria precisão falsa.
- **`tasks.md` reflete isso:** passos de fundação e de construção de primitivas são **autônomos** (critério de aceite objetivo + teste unitário). Passos de aplicação por tela são **checkpoints** — cada um carrega no done-condition o "screenshot → aprovação do UX lead", consistente com o Comportamento declarado. O `sdd-codificador` pausa nesses pontos.

**Backend:** nenhum. **Firestore:** nenhuma mudança de schema/rules/indexes. **Os 3 bugs funcionais (AR1, CZD1, CZD5) estão FORA do escopo** (Analyst.md §64-69) — reportados ao desenvolvedor, não corrigidos aqui. Exceção: edge case do Analyst ("bug bloqueante encontrado durante redesign de componente → corrigir na mesma PR") permanece válido se um bug *impedir* o redesign de uma primitiva; nesse caso o coder sinaliza e o UX lead decide.

## Abordagem

Quatro ondas, em ordem de dependência. Cada onda assenta sobre a anterior.

**Onda 0 — Fundação (identidade + tokens).** Reescreve a paleta de `tokens.css` (light + dark) para a identidade JASSG, regenera `scheme.css` via o `gen-scheme.mjs` existente, atualiza os `theme-color` meta de `app.html`, adiciona o asset de logo + favicon, e redesenha a `AppBar` (T1, T2). Toca **toda** tela via tokens — por isso vem primeiro. A auditoria de dark mode (T3) é validada aqui, com as duas variantes já corretas por construção.

**Onda 1 — Primitivas compartilhadas (biblioteca).** Constrói os componentes *cross-cutting* da biblioteca (`EmptyState`, `LoadingFeedback`, `StatusBadge`, `NavBack`, `TouchTarget`/chip acessível) — cada um com contrato fixo, dark-mode-aware, alvos ≥44px, e teste unitário Vitest. São as peças usadas em muitas telas; existir antes de aplicar.

**Onda 2 — Aplicação por tela.** Migra cada tela para usar as primitivas + resolve os achados específicos daquela tela (Espera, Login, Reservas, Cozinha, Admin Painel, Auditoria, etc.). Cada tela é um **checkpoint** com screenshot + aprovação. Componentes tela-específicos (`ReservaCard`, `UserRoleControl`, `AuditFilter`, `PaymentBadge`, `WalkinControl`) nascem aqui, junto da tela que os usa.

**Onda 3 — Consolidação.** Atualiza o inventário vivo de componentes (deliverable #4), documenta aprendizados (deliverable #3), e promove os novos padrões para `.claude/conventions/frontend-svelte.md` + AD novo em `specs/STATE.md` (deliverable #5). Garante que a suíte e2e existente continua verde (gate de regressão) e ajusta os smokes das 2 telas cuja interação muda (Espera, Admin).

Encaixa na arquitetura existente: `adapter-static` permanente (AD-005), Svelte 5 runes (`$props`/`$derived`/`$state`), componentes em `src/lib/components/`, stores subscribe-only, tokens `--m3c-*` hex como fonte da verdade + `scheme.css` triplets para m3-svelte@5 (AD-021). Nenhum padrão novo de arquitetura — só novos componentes e nova paleta dentro dos trilhos atuais.

## Decisão 1 — Identidade visual e paleta de tokens

**Correção de premissa do Analyst (importante).** O Analyst diz: *"O Architect define os valores exatos dos tokens usando `scripts/gen-scheme.mjs` com a `primaryKey` derivada da logo."* Isto é **impreciso e o coder não deve segui-lo ao pé da letra**. Verificado no código:

- `gen-scheme.mjs` **não recebe `primaryKey` nem gera paleta tonal**. Ele só lê os hex `--m3c-*` de `tokens.css` e os espelha como triplets RGB `--m3-scheme-*` em `scheme.css` (para m3-svelte@5 — AD-021). Fonte da verdade = hex em `tokens.css`.
- `@material/material-color-utilities` **não está instalado**; m3-svelte@5 **não traz** gerador de scheme a partir de source color.
- O arquivo `JASSG_NewLogo_Grande.png` **não está no repositório** (`find` não acha). Não há imagem para extrair source color programaticamente — mas o Analyst já forneceu os hex de âncora (§160-168), então não precisamos da imagem para a paleta.

**Abordagem escolhida: hand-author da paleta em `tokens.css`, ancorada nos hex de referência do Analyst; regenerar `scheme.css` com o `gen-scheme.mjs` existente (sem modificá-lo).** Razões:

1. **Sem dependência nova.** Respeita AD-021 (estabilidade Vite 6 / minimalismo de deps). MCU está ausente e não é necessário — temos os hex de âncora.
2. **Mapa de roles não é 1:1 com MCU.** `tokens.css` tem ~61 roles por tema (**122 declarações `--m3c-*` no total** — light + dark), incluindo roles inventados pelo projeto (`*-container-subtle`, `on-on-primary`, `*-dim`) que nenhum `Scheme`/`DynamicScheme` do MCU emite. Um gerador exigiria tabela de mapeamento manual de qualquer forma — hand-author do conjunto de roles exato que já existe tem menor superfície de erro.
3. **gen-scheme.mjs já é o passo canônico pós-edição** e tem *coverage check* embutido — **mas a rede é PARCIAL** (Round 2 W4): o `walk()` só varre `node_modules/m3-svelte/package`, então ele só valida os ~58 roles que m3-svelte@5 lê; se o coder remover um role que **só componentes do projeto** usam (`*-container-subtle`, `on-on-primary`, `*-dim`), o coverage check **não acusa**. Portanto: preservar manualmente os ~6 roles inventados pelo projeto — não confiar no check para eles.
4. **Verificação é screenshot + WCAG spot-check** — o modo de trabalho declarado do Analyst — que pega problemas de contraste que um gerador "garantiria por construção" mas que ainda precisariam de olho humano.

**Âncoras (Analyst.md §160-168), tema light:**

| Role `--m3c-*` | Papel | Hex |
|---|---|---|
| `primary` | Azul-teal profundo | `#1B6584` |
| `primary-container` | Azul-periwinkle claro | `#BDD4E8` |
| `tertiary` | Dourado / acento | `#E8C040` |
| `surface` | Branco levemente azulado | `#F6FAFD` |
| `on-primary` | Branco puro | `#FFFFFF` |

Os demais ~56 roles derivados de light e os ~61 de dark (≈122 declarações no total) são gerados pelo coder a partir dessas âncoras seguindo as relações tonais M3 (containers mais claros/escuros, `on-*` com contraste ≥4.5:1, `outline`/`outline-variant`, superfícies `surface-container-*` em degraus). O dourado é **acento pontual** (ações de destaque, badges), nunca fundo — `secondary` permanece teal-derivado, não dourado. A regeneração de `scheme.css` é obrigatória ao final (`node scripts/gen-scheme.mjs`), conforme Comportamento declarado do Analyst.

**`app.html` `theme-color` meta** (linhas hardcoded `#fffbfe` light / `#1c1b1f` dark) devem ser atualizados para o novo `surface` light/dark — senão a barra do browser mantém o roxo M3 antigo.

> **Questão aberta para o UX lead** (ver §Riscos): se preferir geração tonal programática reprodutível (MCU + script), é viável como alternativa — muda o *conteúdo* dos passos de token, não a estrutura. Recomendação do Architect é hand-author pelas 4 razões acima.

## Decisão 2 — Biblioteca de componentes: primitivas vs. refactors de tela

O inventário preliminar do Analyst (11 componentes) mistura dois tipos com ciclos de vida diferentes. O Architect os separa:

**Primitivas cross-cutting (Onda 1)** — reusáveis, sem conhecimento de domínio, construídas e testadas isoladamente antes de qualquer tela:

| Componente | Substitui achado | Por que primitiva |
|---|---|---|
| `EmptyState` | E4, AC1, AC2, AE1, AC3 | Empty state com ícone + título + descrição + slot de CTA opcional; usado em ~todas as telas |
| `LoadingFeedback` | L1, T (loading) | Spinner/skeleton para operação de rede; usado em Login, Espera, e qualquer fetch |
| `StatusBadge` | AED3, RD3, ADM2 | Badge de status com variantes semânticas (sucesso/alerta/erro/neutro); base do `PaymentBadge` |
| `NavBack` | T5, T6, AE2, AC3 | Link de volta consistente, alvo ≥44px, posição padronizada abaixo da AppBar |
| `TouchTarget` (wrapper/util de chip) | T6, E5, AED2, ADM3, CZD3 | Garante área tocável ≥44px (≥48px para personas em movimento) em chips/ícones-botão |

**Componentes tela-específicos (Onda 2)** — nascem com a tela, encapsulam regra de apresentação daquela tela. Podem *compor* primitivas:

| Componente | Tela | Achado | Compõe |
|---|---|---|---|
| `ReservaCard` | Reservas | RD1, RD2, RD3 | `StatusBadge`, `PaymentBadge` |
| `PaymentBadge` | Caixa, Reservas | RD1, CXD1 | `StatusBadge` |
| `UserRoleControl` | Admin Painel | ADM1, ADM3 | `TouchTarget` |
| `AuditFilter` | Auditoria | AU1, AU4 | — (filtro por nome/ação, não UID) |
| `WalkinControl` | Cozinha | CZD3 | `TouchTarget` |

> `AppBar` do inventário do Analyst é tratado na **Onda 0** (fundação/identidade — T1), não como primitiva nova; é redesenho do componente existente.

**Convenção de implementação** (segue `frontend-svelte.md`): Svelte 5 runes (`let { ... } = $props()`, `$derived`, `$state`); eventos com atributos planos (`onclick`); cores via `--m3c-*` (nunca hex literal); tipografia via `--m3-*` tokens; sem hard-code de tamanho de fonte abaixo dos mínimos (body ≥16px, label ≥14px). Cada primitiva tem `*.test.ts` Vitest com `@testing-library/svelte` (render + asserção de papel/ARIA/alvo). Componentes tela-específicos com lógica de apresentação pura extraída para `.ts` testável quando couber (padrão `caixaTable.ts`, `folhaTakeout.ts`).

## Decisão 3 — Dark mode (T3)

Dark mode já existe (toggle `ThemeToggle` → `themeStore` → `:root[data-theme]`; inicialização anti-flash inline em `app.html`). Não há infra nova a criar — o requisito é que o **redesign esteja correto em dark desde o início**, não retrofitado (Analyst Q4).

Mecânica: cada role tem variante light em `:root[data-theme="light"]` e dark em `:root[data-theme="dark"]` em `tokens.css`. A Onda 0 reescreve **ambos** os blocos na mesma tarefa — dark não é tarefa separada. O dourado de acento em dark mantém o vocabulário invertido (teal claro sobre fundo muito escuro, dourado um pouco dessaturado para não vibrar excessivamente em fundo escuro).

Verificação: **toda tela tocada é screenshotada em light E dark antes de fechar o ciclo** (edge case do Analyst: "Dark mode quebra com novo token → screenshot em dark mode antes de fechar"). Componentes da biblioteca usam só roles `--m3c-*` (zero hex literal), então herdam dark automaticamente — o teste unitário não precisa cobrir dark, mas o checkpoint visual da tela sim.

`gen-scheme.mjs` regenera os triplets de **ambos** os temas (lê os dois blocos `[data-theme]`) — rodar uma vez cobre light + dark.

## Decisão 4 — Linguagem e ícones

**Linguagem** (achados T4, AH3, AU2, E6 + critério Analyst §139-142): termos de UI viram pt-BR; gíria operacional (walk-in, takeout, check-in) permanece. Mudanças concretas confirmadas:

- `nav.ts`: label `"Hub"` → `"Início"` (HUB.label). "Hub" é interno (AH3, T4).
- "Voltar ao hub" / "← Voltar ao X" inconsistentes → componente `NavBack` com label padronizado por tela (T5).
- Auditoria: "UID do actor"/"actor" → vocabulário pt-BR sem UID exposto ("ator", filtro por nome/ação — AU1, AU2).
- Espera: "Aguardando liberação" → "Aguardando aprovação" (E6); "Peça ao líder da equipe" → microcopy acionável (E2, definido no checkpoint da tela).

Microcopy final por tela é decidido no checkpoint colaborativo, não pré-fixado aqui (exceto os itens estruturais acima).

**Ícones (gotcha real).** Material Symbols carrega via Google Fonts CSS com **subset `&text=` hardcoded em `app.html`** (lista explícita de ligatures). **Qualquer ícone novo usado por um componente DEVE ser adicionado a essa lista `&text=`** — senão o glifo não baixa e aparece o texto da ligature (ex.: "check_circle" literal). O próprio `app.html` tem TODO reconhecendo a fragilidade. Todo passo que introduz ícone novo inclui, no done-condition, "adicionar ligature ao subset de `app.html`". Ligatures candidatas para as primitivas (confirmar no uso): `inbox`/`hourglass_empty` (EmptyState), `notifications` (Espera), `info`, `arrow_back` (NavBack), `account_circle` (AppBar). As já presentes não precisam: a lista atual cobre menu, logout, close, light/dark_mode, home, restaurant, partner_heart, admin_panel_settings, point_of_sale, edit, event, skillet, forum, warning, search, error, check_circle, radio_button_unchecked, unfold_more, arrow_upward/downward, expand_more/less, chat, call_split, print.

## Contrato de API

**Nenhum.** Esta spec é 100% frontend de apresentação. Não adiciona/altera rota Chi, não toca `cmd/server/main.go`, não muda CORS, não adiciona env var, não toca `backend/`. Toda leitura/escrita de dados continua pelos caminhos existentes (`apiFetch`, `onSnapshot` em `users/{uid}` e `eventos/{id}/reservas`). Os achados que *parecem* de dados (E1 "notificar admin", E3 "polling manual") são resolvidos com UX dentro do que o estado atual já fornece (reframe da tela de espera, affordance de refresh), **sem** novo endpoint — qualquer ambição de notificação real ao admin seria feature funcional nova, explicitamente fora de escopo (Analyst §49-50).

## Modelo de dados Firestore

**Sem mudança no schema.** Nenhuma coleção nova, nenhum campo novo, nenhuma alteração em `firestore.rules` ou `firestore.indexes.json`. Estado puramente de apresentação. O único "estado" novo que aparece é UI-efêmero (ex.: `$state` local de loading/expandido em componentes), nunca persistido — consistente com AD-035 (estado efêmero de UI não vai ao Firestore).

## Smoke end-to-end (Playwright)

**Aplica? Sim — em forma de gate de regressão + ajuste pontual.** A feature toca superfície de browser percorrida por usuário (todas as telas), mas é majoritariamente *restyle* (token + componente) sem novo fluxo/guard/rota. Per AD-023 / `testing.md §7`, smoke é obrigatório para feature de browser; aqui o valor está em **(a)** garantir que a suíte e2e existente continua verde após o restyle (nenhum seletor/fluxo quebrou) e **(b)** atualizar/adicionar asserções só nas 2 telas cuja *interação* muda de semântica.

**Verificação visual primária é o loop de screenshot do Analyst, não snapshot do Playwright.** Não existe infra de visual-snapshot no projeto e adicioná-la está fora de escopo. Playwright cobre estrutura/interação (papel, ARIA, alvo, presença de botão), não aparência.

- **Matriz de acesso por role (rotas/guards):** **inalterada** — nenhuma rota nova, nenhum guard novo. A matriz de *acesso* em `frontend/e2e/smoke.test.ts` permanece autoritativa; o gate é "continua passando". **MAS isto NÃO significa que as suítes e2e ficam intocadas** — ver abaixo.

- **🔴 Suítes e2e que assertam strings literais que o restyle REESCREVE — precisam de EDIÇÃO, não só "rodar verde" (Round 2 B1, verificado no código):**
  - **`reservas.test.ts`** — assere `page.getByText(/A pagar: \$10\.00/)` (linha 228) e botões por nome `"Cancelar reserva"`/`"Registrar pagamento"` (linhas 250-268). O **Passo 21 (RD1)** introduz `PaymentBadge` com rótulo "inequívoco", o que muda esse texto. O coder **deve atualizar essas asserções** (ou preservar deliberadamente o texto "A pagar: $X.00" dentro do badge). Decisão de microcopy no checkpoint, mas o teste **será editado**.
  - **`caixa.test.ts`** — assere `/A pagar: \$25\.00/`, `/\$15\.00/`, `/\$10\.00/` (linhas 202-262). O **Passo 23 (CXD1)** muda a apresentação de pagamento via `PaymentBadge`. Mesma disciplina: atualizar asserções.
  - **`nav.test.ts`** (Vitest, não e2e) — assere `labels` `["Hub", ...]` (linhas 22,30,38…). O **Passo 5** troca "Hub"→"Início" e **quebra esse teste deterministicamente** — atualizar os literais.

- **🔴 Espera: NÃO existe `espera.test.ts`; `smoke.test.ts` só testa o REDIRECT para `/espera` (linha 29), nunca o conteúdo (Round 2 B2).** Logo "ajustar a asserção da Espera" do Passo 17 = **escrever cobertura nova** (texto "Aguardando aprovação", botão de refresh chama `refreshToken`+`refreshUserDoc`), não ajustar algo existente. Tratar como teste novo.

- **Admin Painel:** `UserRoleControl` substitui 3 dropdowns (ADM1) — asserção de que alterar papel ainda dispara a mutação (não quebrar PATCH de role) e que o alvo é tocável; cobre ambos os layouts (Card mobile / Row desktop).

- **Outras suítes a manter verdes (gate de regressão):** `almoco-eventos.test.ts`, `cozinha.test.ts`, `caixa-*.test.ts`, mais os testes Vitest de componentes que renderizam os arquivos tocados (`PaymentList.test.ts`, `VagasRestantes.test.ts`, `ProdutosManager.test.ts`). Ao migrar a tela correspondente, rodar a suíte e ajustar seletores quebrados.

- **Seed novo?** Reusa seed existente (`frontend/e2e/global-setup.ts` / `users.ts`). Nenhum role ou doc novo.

> Regra para o coder: ao migrar uma tela, **rodar a suíte (Vitest + e2e) tocada e mantê-la verde antes de fechar o checkpoint**, editando asserções de string que o redesign legitimamente alterou. Falha pré-existente conhecida (`divisao.test.ts:188`, STATE.md) não é regressão — confirmar com mudanças stashed se em dúvida.

## Inventário de componentes (contratos)

Contrato = props (Svelte 5 `$props`), comportamento, critério de aceite. O ajuste fino visual é do checkpoint; o contrato é estável. Todos: cores `--m3c-*`, tipografia `--m3-*`, dark-aware por herança, alvos ≥44px (≥48px em personas em movimento).

### Primitivas (Onda 1)

**`EmptyState`** — `{ icon: string; title: string; description?: string; children?: Snippet }` (slot opcional para CTA). Renderiza ícone centralizado + título + descrição + CTA. Aceite: sem CTA renderiza só texto; com CTA o slot aparece abaixo; `role`/aria adequados; ligature do ícone presente no subset de `app.html`. Substitui empty states de E4, AC1/AC2/AC3, AE1.

**`LoadingFeedback`** — `{ variant?: 'spinner' | 'skeleton'; label?: string; size?: number }`. Spinner usa `LoadingIndicator` do m3-svelte (já em uso na Espera). Aceite: `aria-busy`/`aria-live` para leitor de tela; `label` visível opcional ("Carregando…"); não trava layout (skeleton mantém altura). Resolve L1 e feedback de rede transversal.

**`StatusBadge`** — `{ status: 'sucesso' | 'alerta' | 'erro' | 'neutro' | 'info'; label: string; icon?: string }`. Pill com cor semântica derivada de tokens (sucesso→teal/secondary container; alerta→tertiary/dourado; erro→error container; neutro→surface-variant). Aceite: contraste ≥4.5:1 label/fundo em light e dark; nunca usa hex literal; é a base de `PaymentBadge`. Resolve AED3, base de ADM2/RD3.

**`NavBack`** — `{ href: string; label: string }`. Link de volta padronizado: ícone `arrow_back` + label, posicionado consistentemente abaixo da AppBar, alvo ≥44px. Aceite: `<a>` real (navegação SSR-safe, sem `goto` reativo); alvo medível ≥44px; mesmo posicionamento em todas as telas. Resolve T5, T6, AE2, AC3 (hierarquia de volta).

**`TouchTarget`** — **componente wrapper** (decidido — Round 1: deixar "componente ou classe" ambíguo torna o passo não-atômico). Props `{ children: Snippet; minSize?: 44 | 48 }` (default 44). Garante área tocável ≥ `minSize` mesmo quando o conteúdo visual é menor (área expandida via `min-width`/`min-height` + `display: inline-flex` centralizado, ou `::before` invisível). Aceite: alvo medível ≥ `minSize`; teste renderiza e confere a dimensão mínima. Resolve T6, E5, AED2, ADM3, CZD3.

### Componentes tela-específicos (Onda 2)

**`ReservaCard`** — encapsula o card de uma reserva (Reservas). Props espelham a reserva já carregada. Compõe `StatusBadge` + `PaymentBadge`. Aceite: estado de pagamento visualmente distinto (RD1/RD3); densidade reduzida vs. atual (RD2); botões de ação com alvo adequado. Lógica de derivação (ex.: rótulo de saldo) extraída para `.ts` testável.

**`PaymentBadge`** — `{ pago: boolean; parcial?: boolean; saldo?: number; total?: number }`. Resolve a ambiguidade "A pagar" (RD1, CXD1): distingue pago / parcial / não-pago e deixa explícito se o número é total ou saldo devedor. Compõe `StatusBadge`. Aceite: rótulo inequívoco em pt-BR; valor monetário CAD formatado (reusa `format.ts`); três estados visualmente distintos.

**`UserRoleControl`** — substitui os 3 dropdowns empilhados por usuário (ADM1). **Fiação verificada (Round 2 W2):** os 3 `Select` do m3-svelte vivem em DOIS componentes — `AdminUserCard.svelte` (layout mobile) **e** `AdminUserRow.svelte` (layout desktop) — recebendo de cima 3 callbacks por módulo (`onAlmocoChange`/`onAtendimentoChange`/`onGestaoChange`); o guard de papel (pode alterar?) está em `admin/+page.svelte` (`$userDocStore?.roles?.gestao === "admin"`), não no componente. Portanto `UserRoleControl` **deve servir ambos os layouts e preservar exatamente essa fiação de 3 callbacks** — não inventar contrato novo. Props ≈ `{ user, canEdit, onAlmocoChange, onAtendimentoChange, onGestaoChange }`. Forma visual compacta (chips toggláveis ou controle adensado) decidida no checkpoint. Aceite: densidade viável em mobile (lista 20+ navegável); alvos ≥44px (ADM3); mutação de papel idêntica à atual; `canEdit=false` desabilita (defesa em profundidade); distinção aprovado vs. pendente (ADM2) via `StatusBadge`.

**`AuditFilter`** — substitui filtro por UID (AU1, AU2). Filtra por nome/e-mail do usuário e/ou tipo de ação — **sem expor UID** ao usuário; a tradução nome→UID acontece no cliente a partir dos dados já carregados (ou o filtro opera sobre campos legíveis das entradas de audit). Carrega registros recentes por padrão (AU4). Aceite: nenhum campo pede UID; abre com dados; "ator" (não "actor").

**`WalkinControl`** — encapsula os +/− de walk-in da Cozinha (CZD3). Compõe `TouchTarget`. Aceite: botões +/− medem ≥48px (persona em movimento, possivelmente com luvas); mantém a lógica de ajuste de pool existente (não tocar regra de negócio AD-032).

> O `AppBar` (T1) é redesenho na Onda 0: nome do usuário deixa de ser chip que transborda — vira ícone `account_circle` com nome truncado/`title`, ou menu; logo/identidade no header. Forma final no checkpoint da fundação.

## Arquivos a criar

| Arquivo | Propósito |
|---|---|
| `frontend/src/lib/components/EmptyState.svelte` + `.test.ts` | Primitiva empty state |
| `frontend/src/lib/components/LoadingFeedback.svelte` + `.test.ts` | Primitiva loading |
| `frontend/src/lib/components/StatusBadge.svelte` + `.test.ts` | Primitiva badge semântico |
| `frontend/src/lib/components/NavBack.svelte` + `.test.ts` | Primitiva voltar |
| `frontend/src/lib/components/TouchTarget.svelte` + `.test.ts` | Primitiva alvo tocável |
| `frontend/src/lib/components/ReservaCard.svelte` (+ `.ts` de derivação + teste) | Card de reserva |
| `frontend/src/lib/components/PaymentBadge.svelte` + `.test.ts` | Badge de pagamento |
| `frontend/src/lib/components/UserRoleControl.svelte` + `.test.ts` | Controle de papel compacto |
| `frontend/src/lib/components/AuditFilter.svelte` + `.test.ts` | Filtro de auditoria sem UID |
| `frontend/src/lib/components/WalkinControl.svelte` + `.test.ts` | Controle +/− walk-in |
| `frontend/static/logo.svg` (ou `.png`) + `frontend/static/favicon.png` | Asset de identidade JASSG (a fornecer pelo UX lead; ver Riscos) |
| `docs/ux/component-inventory.md` | Inventário vivo de componentes (deliverable #4) |
| `docs/ux/results.md` (ou seção nesta spec) | Aprendizados e decisões (deliverable #3) |

> `static/` está vazio hoje; `app.html` referencia `%sveltekit.assets%/favicon.png` que precisa existir no build. Adicionar favicon é parte da Onda 0.

## Arquivos a modificar

| Arquivo | Mudança |
|---|---|
| `frontend/src/lib/styles/tokens.css` | Reescrever paleta light + dark para identidade JASSG (Onda 0) |
| `frontend/src/lib/styles/scheme.css` | **Gerado** — `node scripts/gen-scheme.mjs` após editar tokens (não editar à mão) |
| `frontend/src/app.html` | `theme-color` meta light/dark → novo surface; estender subset `&text=` do Material Symbols com ligatures novas |
| `frontend/src/lib/components/AppBar.svelte` | Redesenho T1/identidade (nome→ícone+truncado, logo no header) |
| `frontend/src/lib/nav.ts` | Label "Hub" → "Início" (T4/AH3) |
| `frontend/src/routes/login/+page.svelte` | L1–L4: loading no botão, identidade, hierarquia, layout mobile |
| `frontend/src/routes/(app)/espera/+page.svelte` | E2–E6: copy, affordance de refresh, layout, `EmptyState`/`LoadingFeedback` |
| `frontend/src/routes/(app)/almoco/+page.svelte` | AH3/AH5: linguagem, cards por persona (se aprovado) |
| `frontend/src/routes/(app)/almoco/eventos/+page.svelte` | AED1/AED2/AE1: capacidade fracionária, alvos, empty state, `NavBack` |
| `frontend/src/routes/(app)/almoco/eventos/[id]/+page.svelte` | EDD1: data pt-BR; layout desktop |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` | RD1–RD4: `ReservaCard`, `PaymentBadge`, densidade |
| `frontend/src/routes/(app)/almoco/cozinha/+page.svelte` | AC*/CZD2-3: `EmptyState`, `WalkinControl`, scroll/relance |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | CXD1: `PaymentBadge` distinguindo estados |
| `frontend/src/routes/(app)/admin/+page.svelte` | ADM1–ADM3: `UserRoleControl`, distinção pendente/aprovado |
| `frontend/src/routes/(app)/admin/auditoria/+page.svelte` | AU1/AU2/AU4: `AuditFilter`, carga default, "ator" |
| `frontend/src/lib/components/AdminUserCard.svelte` / `AdminUserRow.svelte` | Integrar `UserRoleControl`/`StatusBadge` |
| `frontend/src/lib/components/AuditEntryCard.svelte` | Linguagem "ator", sem UID exposto |
| `frontend/e2e/*` (Espera, Admin) | Ajuste de asserção das 2 telas com interação alterada |
| `.claude/conventions/frontend-svelte.md` | Onda 3: documentar primitivas + padrão de alvo tocável + tokens de identidade |
| `specs/STATE.md` | Onda 3: AD novo (identidade + biblioteca mobile-first) |

> A lista de telas/arquivos de Onda 2 é **indicativa** — cada tela é um checkpoint e a ordem/escopo fino é negociado com o UX lead. O coder não precisa tocar todas numa sessão.

## Dependências entre passos

- **Onda 0 antes de tudo.** Tokens + scheme regenerado são base de toda cor; nenhuma primitiva/tela deve ser validada visualmente antes da paleta nova existir (senão screenshot mostra a paleta antiga). Exceção: contratos/testes unitários de primitivas que usam só roles `--m3c-*` são agnósticos à paleta e podem ser escritos em paralelo, mas o screenshot de aceite espera a Onda 0.
- `scheme.css` (gerado) depende de `tokens.css` (editado) — sempre rodar `gen-scheme.mjs` **depois** de editar tokens, **antes** de fechar a Onda 0.
- Primitivas (Onda 1) antes dos componentes tela-específicos que as compõem: `StatusBadge` antes de `PaymentBadge` antes de `ReservaCard`; `TouchTarget` antes de `WalkinControl`/`UserRoleControl`.
- Telas (Onda 2) dependem das primitivas que consomem estarem prontas e das âncoras de cor (Onda 0).
- Onda 3 (docs/inventário/AD/conventions) por último — descreve o que foi efetivamente construído.
- `app.html` `&text=` deve ganhar a ligature **antes** do componente que a usa ser screenshotado (senão glifo quebrado).

## Paralelização

- **As 5 primitivas (Onda 1) são independentes entre si** exceto a cadeia de composição (`StatusBadge`→`PaymentBadge`). `EmptyState`, `LoadingFeedback`, `NavBack`, `TouchTarget`, `StatusBadge` podem ser construídas em qualquer ordem / concorrentemente — arquivos distintos, sem lock.
- **Telas da Onda 2 são majoritariamente independentes** (arquivos de rota distintos) **uma vez que as primitivas existam** — mas o modo colaborativo serializa de fato (um checkpoint por vez com o UX lead). Tratar como sequencial na prática.
- **File locks a observar:** `tokens.css` e `scheme.css` são tocados só na Onda 0 (um passo) — não paralelizar com nada que dependa de cor. `app.html` é tocado pela Onda 0 (theme-color) e por vários passos que adicionam ligature — **serializar edições de `app.html`** para evitar conflito. `frontend-svelte.md` e `STATE.md` (Onda 3) são um passo cada, no fim.
- `AdminUserCard.svelte` / `AdminUserRow.svelte` são tocados pelo mesmo bloco da tela Admin — não paralelizar entre si.

## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar e para o UX lead decidir:

1. **🟢 Asset de logo — o UX lead vai fornecer (confirmado 2026-06-17).** `JASSG_NewLogo_Grande.png`/`.svg` ainda não está no repo, mas o UX lead confirmou que vai trazê-lo. **Não-bloqueante.** O Passo 3 consome o asset quando chegar; tokens (âncoras hex) e demais ondas avançam independentemente. Se o coder chegar no Passo 3/4 antes do asset existir, usa placeholder neutro e segue — não trava a fila.

2. **🟡 Geração de paleta: hand-author vs. MCU.** Architect recomenda hand-author (Decisão 1, 4 razões). Alternativa: `@material/material-color-utilities` + script gerador (`primaryKey` #1B6584). Trade-off: reprodutibilidade/contraste-por-construção vs. dep nova + mapeamento manual dos ~6 roles inventados pelo projeto. *Questão para o UX lead.* Default se sem resposta: hand-author.

3. **🟡 Contraste do dourado (#E8C040) como `on-*` / texto.** Dourado é acento de **fundo/ícone**, não de texto sobre claro (contraste insuficiente). Garantir que `tertiary` nunca vira cor de texto sobre surface clara sem checar 4.5:1. Verificar no screenshot + WCAG spot-check.

4. **🟡 `cards por persona` no Hub (AH5).** Mostrar só cards relevantes ao papel exige lógica de filtro por `roles` — risco de virar mudança funcional (não só apresentação). Manter como *apresentação* (esconder card que o usuário não tem papel para usar, espelhando defesa em profundidade já existente) ou deixar fora do escopo. Decidir no checkpoint do Hub.

5. **🟡 Espera E1/E3 sem backend.** "Notificar o admin" e "parar de fazer polling manual" sugerem mecânica de dados. Resolvido só com UX (reframe + `onSnapshot` que já existe em `users/{uid}` cobre a liberação automática — o botão "Atualizar" é fallback, AD-006/§6). Não criar endpoint. Confirmar que o reframe não promete o que o sistema não faz.

6. **🟢 Volume.** ~10 telas × (light+dark screenshot + aprovação) + 10 componentes é grande. O `sdd-codificador` não fecha tudo numa sessão; o `status.json`/`tasks.md` rastreiam progresso parcial. Aceitar execução multi-sessão.

7. **🟢 Regressão de teste por seletor.** Restyle pode quebrar seletores de e2e/Vitest existentes (ex.: classe CSS, estrutura DOM, texto de botão). Mitigação: rodar suíte tocada por tela antes de fechar o checkpoint; preferir seletores por papel/aria nos componentes novos.

8. **🟢 `theme-color` e favicon esquecidos.** Fáceis de pular; estão em `app.html`/`static/` e não em componente. Incluídos explicitamente na Onda 0.

## Checklist do Architect

- [x] Abordagem encaixa no padrão existente (componentes em `src/lib/components/`, runes, tokens `--m3c-*`, adapter-static)
- [x] Contrato de API definido — **nenhum** (frontend puro), justificado
- [x] Mudança de Firestore identificada — **nenhuma**, justificada
- [x] Auth + checagem de role — inalterada; defesa em profundidade preservada nos controles tocados (UserRoleControl desabilita quando ator não pode)
- [x] Mutação com audit — N/A (sem mutação nova; fluxos existentes intactos)
- [x] CORS — N/A (sem mudança de origin)
- [x] Plano de teste cobre componentes (Vitest + testing-library), e2e como gate de regressão + ajuste das 2 telas com interação alterada
- [x] Smoke e2e decidido explicitamente (aplica em forma de regressão+pontual; verificação visual via screenshot loop)
- [x] Nenhum passo modifica vários arquivos não relacionados (primitiva = 1 componente + 1 teste; tela = 1 rota + componentes que ela usa)
- [x] Paralelização e file locks declarados (`tokens.css`/`scheme.css`/`app.html` serializados)
- [x] Frontend: guards reativos com `if (browser)` preservados; ordem de logout intacta (AppBar); stores subscribe-only; `NavBack` usa `<a>` SSR-safe
- [x] pt-BR em UI; gíria operacional preservada por critério explícito
- [x] Premissa imprecisa do Analyst sobre `gen-scheme.mjs`/`primaryKey` corrigida e documentada
- [x] Natureza colaborativa humano-no-loop refletida em checkpoints, não fingindo precisão de pixel upfront
