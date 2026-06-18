# Tasks: UX/UI Mobile-First — e-vinha

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um componente/arquivo, uma mudança, um teste.
> Dependências, paralelização e contratos em Architect.md.
> **Modo colaborativo (Analyst Q6):** passos de Onda 0/1 são autônomos; passos de **aplicação por tela (Onda 2)** são checkpoints — o coder tira screenshot (light + dark) e aguarda aprovação do UX lead antes de fechar.

---

### Camada: Onda 0 — Fundação (identidade + tokens)

- [x] **Passo 1 — Reescrever paleta em `tokens.css`.** Substituir os ~61 roles `--m3c-*` por tema (**122 declarações no total**, blocos `:root[data-theme="light"]` e `:root[data-theme="dark"]`) pela identidade JASSG, ancorado nos hex do Analyst (primary `#1B6584`, primary-container `#BDD4E8`, tertiary `#E8C040`, surface `#F6FAFD`, on-primary `#FFFFFF`); demais roles derivados pelas relações tonais M3. Dourado = acento, nunca fundo/texto-sobre-claro. **Preservar manualmente os ~6 roles inventados pelo projeto (`*-container-subtle`, `on-on-primary`, `*-dim`) — o coverage check do gen-scheme NÃO os valida (R2 W4).** Done: todos os 122 roles preservados (nenhum removido); contraste `on-*`/fundo ≥4.5:1 conferido nas âncoras (medição manual via DevTools/contrast checker — R1).
- [x] **Passo 2 — Regenerar `scheme.css` + atualizar `theme-color`.** Rodar `node scripts/gen-scheme.mjs` (de `frontend/`); confirmar saída "coverage OK". Atualizar os dois `<meta name="theme-color">` de `app.html` (`#fffbfe`/`#1c1b1f` → novo `surface` light/dark). Done: `scheme.css` regenerado sem MISSING; build não quebra.
- [x] **Passo 3 — Asset de identidade.** Adicionar `frontend/static/logo.svg` (ou `.png`) + `frontend/static/favicon.png` (fornecidos pelo UX lead — ver Risco 1 do Architect). Se o asset ainda não existir, usar placeholder neutro e marcar pendência. Done: `app.html` referencia favicon existente; build inclui o asset.
- [x] **Passo 4 — Redesenhar `AppBar.svelte` (T1).** Nome do usuário deixa de ser chip que transborda (ícone `account_circle` + nome truncado com `title`, ou menu); logo/identidade no header; preservar ordem de logout `unsubscribeUserDoc → signOut → goto` e `{#if browser}`. Adicionar ligature nova ao subset `&text=` de `app.html` se usar ícone inédito. **Checkpoint:** screenshot light + dark, aprovação. Done: nome longo não transborda; logout intacto.
- [x] **Passo 5 — `nav.ts`: "Hub" → "Início".** Trocar `HUB.label`. **`nav.test.ts` quebra deterministicamente** (R2): assere `["Hub", "Admin"]`/`["Hub", "Almoço", "Admin"]` nas linhas 22,30,38,46 — atualizar todos os literais "Hub"→"Início". Done: drawer mostra "Início"; `nav.test.ts` verde.

### Camada: Onda 1 — Primitivas compartilhadas

- [x] **Passo 6 — `EmptyState.svelte` + `.test.ts`.** Props `{ icon, title, description?, children? }`. Ligature do ícone no subset de `app.html`. Teste: render com/sem CTA, ARIA. Done: Vitest verde.
- [x] **Passo 7 — `LoadingFeedback.svelte` + `.test.ts`.** Props `{ variant?, label?, size? }`; spinner reusa `LoadingIndicator` do m3-svelte. Teste: `aria-busy`/`aria-live`, label opcional. Done: Vitest verde.
- [x] **Passo 8 — `StatusBadge.svelte` + `.test.ts`.** Props `{ status, label, icon? }` com 5 variantes semânticas via tokens (zero hex literal). Teste: cada variante aplica classe/cor de token; contraste das âncoras. Done: Vitest verde.
- [x] **Passo 9 — `NavBack.svelte` + `.test.ts`.** Props `{ href, label }`; `<a>` real (SSR-safe), ícone `arrow_back`, alvo ≥44px. Ligature `arrow_back` no subset. Teste: renderiza `<a href>`, alvo medível. Done: Vitest verde.
- [x] **Passo 10 — `TouchTarget.svelte` + `.test.ts`.** **Componente wrapper** (decidido — R1, não classe utilitária): `{ children: Snippet; minSize?: 44 | 48 }` (default 44), garantindo área ≥ minSize via `min-width`/`min-height` + flex centralizado. Teste: dimensão renderizada ≥ minSize mesmo com conteúdo menor. Done: Vitest verde.

### Camada: Onda 2 — Componentes tela-específicos

- [x] **Passo 11 — `PaymentBadge.svelte` + `.test.ts`.** Props `{ pago, parcial?, saldo?, total? }`; compõe `StatusBadge`; valor CAD via `format.ts`; rótulo inequívoco pago/parcial/não-pago (RD1, CXD1). Depende do Passo 8. Done: três estados distintos; Vitest verde.
- [x] **Passo 12 — `ReservaCard.svelte` + derivação `.ts` + teste.** Encapsula card de reserva; compõe `StatusBadge`/`PaymentBadge`; lógica de rótulo/saldo extraída para `.ts` testável (RD1-RD3). Depende dos Passos 8, 11. Done: derivação testada; Vitest verde.
- [x] **Passo 13 — `UserRoleControl.svelte` + `.test.ts`.** Substitui os 3 `Select` (ADM1); compacto, alvos ≥44px (ADM3). **Serve AMBOS os layouts — `AdminUserCard.svelte` (mobile) e `AdminUserRow.svelte` (desktop) — e preserva a fiação de 3 callbacks por módulo `onAlmocoChange`/`onAtendimentoChange`/`onGestaoChange` (R2 W2); guard `canEdit` vem de `admin/+page.svelte`.** Props ≈ `{ user, canEdit, onAlmocoChange, onAtendimentoChange, onGestaoChange }`. `canEdit=false` desabilita (defesa em profundidade). Depende dos Passos 8, 10. Done: mutação de papel idêntica à atual em ambos layouts; Vitest verde.
- [x] **Passo 14 — `AuditFilter.svelte` + `.test.ts`.** Filtro por nome/ação, **sem UID** (AU1, AU2); carrega registros recentes por padrão (AU4); "ator" não "actor". Done: nenhum campo de UID; abre com dados; Vitest verde.
- [x] **Passo 15 — `WalkinControl.svelte` + `.test.ts`.** +/− da Cozinha; compõe `TouchTarget` (≥48px, CZD3); não toca regra de pool (AD-032). Depende do Passo 10. Done: alvos ≥48px; lógica de ajuste intacta; Vitest verde.

### Camada: Onda 2 — Aplicação por tela (cada passo é um checkpoint: screenshot light+dark + aprovação)

- [x] **Passo 16 — Login (L1–L4).** `LoadingFeedback` no botão "Entrar com Google"; identidade/logo; hierarquia (botão primário com peso); layout mobile (espaço vazio). **Checkpoint.** Done: feedback ao clicar; sem espaço morto.
- [x] **Passo 17 — Espera (E2–E6).** "Aguardando liberação"→"Aguardando aprovação"; microcopy acionável no lugar de "peça ao líder"; `EmptyState`/`LoadingFeedback`; affordance de refresh (fallback de listener — `refreshToken`+`refreshUserDoc` intactos, AD-006/§6). **NÃO existe `espera.test.ts`; `smoke.test.ts` só testa o redirect, não o conteúdo (R2 B2) — ESCREVER cobertura e2e nova da Espera** (texto "Aguardando aprovação"; botão de refresh dispara `refreshToken`+`refreshUserDoc`), não "ajustar" algo existente. **Checkpoint.** Done: cobertura e2e da Espera nova e verde.
- [x] **Passo 18 — Almoço Hub (AH3/AH5).** Linguagem; cards por persona apenas se aprovado como apresentação (Risco 4); `NavBack` se aplicável. **Checkpoint.** Done: linguagem pt-BR; sem mudança funcional.
- [x] **Passo 19 — Almoço Eventos lista (AED1/AED2/AE1).** Capacidade fracionária com contexto; alvos de Editar/Excluir ≥44px (`TouchTarget`); `EmptyState`; `NavBack`. **Checkpoint.** Done: alvos adequados; e2e `almoco-eventos.test.ts` verde.
- [x] **Passo 20 — Evento detalhe (EDD1).** Data formato pt-BR `dd/MM/yyyy` (não americano); melhor uso da largura desktop se aprovado. **Checkpoint.** Done: data pt-BR.
- [x] **Passo 21 — Reservas (RD1–RD4).** Integrar `ReservaCard`/`PaymentBadge`; reduzir densidade; chips de capacidade fracionária ("73.5") com contexto (AED1/RD4 — texto inline, não componente; não pular no checkpoint — R2 N3). **`reservas.test.ts` assere literais que o redesign muda (R2 B1): `getByText(/A pagar: \$10\.00/)` linha 228 + botões "Cancelar reserva"/"Registrar pagamento" linhas 250-268 — EDITAR as asserções** (ou preservar deliberadamente o texto no badge). **Checkpoint.** Done: estado de pagamento inequívoco; `reservas.test.ts` editado e verde.
- [x] **Passo 22 — Cozinha (AC*/CZD2-3).** `EmptyState` com contexto de próximo evento; `WalkinControl`; reduzir scroll/relance rápido. **Checkpoint.** Done: alvos ≥48px; e2e `cozinha.test.ts` verde. (Bugs CZD1/CZD5 são fora de escopo — não corrigir aqui.)
- [x] **Passo 23 — Caixa (CXD1).** `PaymentBadge` distinguindo pago/parcial/não-pago. **`caixa.test.ts` assere `/A pagar: \$25\.00/`, `/\$15\.00/`, `/\$10\.00/` (linhas 202-262) que o `PaymentBadge` muda (R2 B1) — EDITAR as asserções.** **Checkpoint (desktop ≥1280px + mobile).** Done: estados distintos; `caixa*.test.ts` editado e verde.
- [x] **Passo 24 — Admin Painel (ADM1–ADM3).** Integrar `UserRoleControl` em `AdminUserCard` (mobile) **e** `AdminUserRow` (desktop) — ambos os layouts; distinção visual pendente/aprovado via `StatusBadge` (ADM2). Ajustar asserção e2e do Admin (alterar papel + alvo) cobrindo os dois layouts. **Checkpoint.** Done: densidade mobile viável; mutação de papel intacta nos dois layouts; e2e do Admin verde.
- [x] **Passo 25 — Admin Auditoria (AU1/AU2/AU4).** Integrar `AuditFilter`; carga default de recentes; `AuditEntryCard` com "ator" sem UID. **Checkpoint.** Done: filtro sem UID; abre com dados.

### Camada: Onda 3 — Consolidação (docs + conventions + AD)

- [x] **Passo 26 — Inventário vivo `docs/ux/component-inventory.md`.** Lista dos 10 componentes com status (pendente/em progresso/feito) e onde são usados (deliverable #4). Mantido atualizado durante a execução. Done: arquivo existe e reflete o estado real.
- [x] **Passo 27 — Resultados/aprendizados `docs/ux/results.md`.** Decisões tomadas, o que funcionou, trade-offs (deliverable #3). Done: arquivo existe com conteúdo substantivo.
- [x] **Passo 28 — Atualizar `.claude/conventions/frontend-svelte.md` (+ verificar `frontend-component` SKILL).** Documentar as primitivas novas, o padrão de alvo tocável (≥44/48px) e os tokens de identidade JASSG + o passo obrigatório `gen-scheme.mjs` após editar `tokens.css`. **Conferir também `.claude/skills/frontend-component/SKILL.md` (R2 N1) — codifica padrões de componente; atualizar se algum exemplo/padrão ficou desatualizado pelas primitivas novas.** Validação: `grep -rn "EmptyState\|TouchTarget\|gen-scheme" .claude/conventions/frontend-svelte.md` retorna o arquivo. Done: convenção atualizada.
- [x] **Passo 29 — AD novo em `specs/STATE.md`.** Registrar AD-037: identidade visual JASSG + biblioteca de componentes mobile-first (paleta hand-authored ancorada na logo; primitivas; alvos tocáveis). Cross-ref AD-005/AD-021. Done: AD no ledger.
- [x] **Passo 30 — Gate final.** `npm run lint && npm run check && npm run build` limpos (0 errors, 0 warnings). Done: todos os sensores verdes.
