# Inventário de Componentes UX/UI — e-vinha

> Gerado em 2026-06-17 — feature `ux-ui-mobile-first`. Atualizar ao adicionar ou remover usos.

## Status

| Componente | Status | Vitest | Usado em |
|---|---|---|---|
| `EmptyState` | ✅ Feito | Verde | espera, almoco/eventos, almoco/eventos/[id]/reservas, almoco/cozinha, admin/auditoria |
| `LoadingFeedback` | ✅ Feito | Verde | almoco/eventos, almoco/eventos/[id], almoco/eventos/[id]/reservas, almoco/cozinha, admin/auditoria |
| `StatusBadge` | ✅ Feito | Verde | PaymentBadge, ReservaCard, AdminUserCard, AdminUserRow |
| `NavBack` | ✅ Feito | Verde | almoco, almoco/eventos, almoco/eventos/[id], almoco/eventos/[id]/reservas, almoco/cozinha, admin/auditoria |
| `TouchTarget` | ✅ Feito | Verde | WalkinControl |
| `PaymentBadge` | ✅ Feito | Verde | ReservaCard, almoco/caixa |
| `ReservaCard` | ✅ Feito | Verde | almoco/eventos/[id]/reservas |
| `UserRoleControl` | ✅ Feito | Verde | AdminUserCard, AdminUserRow |
| `AuditFilter` | ✅ Feito | Verde | admin/auditoria |
| `WalkinControl` | ✅ Feito | Verde | almoco/cozinha |
| `DatePicker` | ✅ Feito | Verde | atendimento |
| `ConfirmarDescarteDialog` | ✅ Feito | Verde | almoco/eventos/[id]/reservas/[reservaId] |

## Padrões estabelecidos

- **Alvo tocável mínimo:** 44px (mobile), 48px para controles de incremento/decremento (WalkinControl)
- **Tokens:** zero hex literal; sempre `var(--m3c-*)` ou `color-mix(in srgb, …)`
- **Icons:** Material Symbols Outlined, self-hosted via `@fontsource/material-symbols-outlined` (AD-075)
- **Estado vazio:** sempre `EmptyState` com `icon`, `title`, `description`
- **Estado de carregamento:** sempre `LoadingFeedback variant="spinner"`
- **Navegação de volta:** sempre `NavBack` com `href` e `label` canônico da tela de origem
