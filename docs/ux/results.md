# Resultados e Aprendizados — UX/UI Mobile-First

> Feature `ux-ui-mobile-first` · Ciclo: Analyst → Architect → Critic/Harden → Coder (Fase 4)

## Decisões tomadas durante a execução

**Split-panel no login (Passo 16)**
O Analyst propunha layout simples. Implementado split-panel com painel esquerdo de identidade JASSG + painel direito de autenticação, inspirando-se no padrão enterprise premium. Decisão do UX lead. Trade-off: mais markup, mas elimina o "espaço morto" em telas wide.

**Cards por persona fora de escopo (Passo 18)**
`almoco/+page.svelte` tem apenas `roles.almoco: "membro"` sem subdivisão. AH5 (cards por persona) seria ficção de dados — descartado nesta feature. Será retomado se o modelo de papéis evoluir.

**totalCents em `reservaCard.ts` (Passo 21)**
Bug descoberto durante implementação: `totalCents` era computado de `productItems.reduce(...)` que não tem snapshot de preço na Reserva. Corrigido para `totalPago + aPagarCents`, que é o único total consistente disponível no dado.

**Auditoria sem displayName (Passo 25)**
`AuditEntry` não carrega nome do ator (só `actorUid`). Para cumprir AU2 (sem UID exposto), removemos os campos Ator/Alvo do card e da tabela. Filtro por nome (`AuditFilter`) pesquisa contra o campo `action` enquanto o backend não expõe displayName. Dívida: backend pode popular `actorName` no AuditEntry futuramente.

**Splash screen inline vs LoadingFeedback (Passo layout)**
`LoadingFeedback` dentro do splash criava dois elementos visuais (spinner m3-svelte + mandala SVG). Solução: splash construído inline com `logo-mandala.svg` + `<p>` + animação CSS puro, sem dependência do componente.

## O que funcionou bem

- `npm run check` como gate rígido após cada passo eliminou surpresas no final
- Derivar `ReservaCardData` em `.ts` separado (não no componente) tornou a lógica de badge testável sem montar o DOM
- `WalkinControl` substituiu 80+ linhas de pool card + CSS por 6 linhas de template — trade-off claro a favor da primitiva
- `UserRoleControl` consolidou os 3 `Select` duplicados entre `AdminUserCard` e `AdminUserRow` sem mudar nenhum callback

## Trade-offs documentados

| Decisão | Vantagem | Custo |
|---|---|---|
| Material Symbols self-hosted via Fontsource (AD-075) | Sem lista a manter; toda ligature renderiza | +~324 KB no primeiro load |
| `adapter-static` permanente | Firebase Auth client-side trivial | Sem SSR; `if (browser)` obrigatório em `goto()` dentro de `$:` |
| Audit sem actorName | Sem endpoint extra | Ator não identificável na UI |
| `TouchTarget` como componente wrapper | Área garantida por CSS, não dependente de caller | Wrapper extra no DOM |
