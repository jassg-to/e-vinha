# Tasks: Atendimento Fraterno — Hub de subtelas + tela de Recepção do dia

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.

### Camada: Frontend (rotas/componentes)

- [x] Passo 1: `git mv` de `frontend/src/routes/(app)/atendimento/+page.svelte` para `frontend/src/routes/(app)/atendimento/agendamentos/+page.svelte`, ajustando `PageHeader` (`backHref="/atendimento"`, `backLabel` do hub). Done: rota `/atendimento/agendamentos` renderiza a gerência intacta.
- [x] Passo 2: na gerência movida, ler `?novo=1&nome=&telefone=` no mount e abrir o form de novo agendamento pré-preenchido. Done: navegar com os params abre o form com nome/telefone.
- [x] Passo 3: criar o hub em `frontend/src/routes/(app)/atendimento/+page.svelte` (padrão do hub do Almoço: Recepção e Agendamentos ativos; Passes e Serviços mensais desabilitados "em breve") e adicionar `door_open`, `volunteer_activism`, `calendar_month`, `event_upcoming` ao subset em `frontend/src/app.html`. Done: `/atendimento` mostra os 4 cards com ícones renderizando.
- [x] Passo 4: `AgendamentoCard.svelte` — prop `variant: "gerencia" | "recepcao"` (default `"gerencia"`), chip de origem derivado de `slot`, ação "Consulta seguinte" (`onConsultaSeguinte`), ocultar data/Editar/Cancelar e opacidade reduzida de cancelado no modo recepção. Done: caller atual (gerência) sem mudança visual; modo recepção conforme Architect §Abordagem item 5.
- [x] Passo 6: criar `frontend/src/routes/(app)/atendimento/recepcao/+page.svelte`: lista do dia via `listAgendamentos(hoje)`, cards em modo recepção, ações rápidas de status com refetch, form de encaixe, atalhos "Remarcar" (PATCH `remarcado` + navegação) e "Consulta seguinte" (navegação pura) para a gerência pré-preenchida, `EmptyState` orientando encaixe, `todayLocal` extraída para `$lib` (única definição, gerência passa a importar). Done: fluxo completo manual no dev local.

### Camada: Frontend tests

- [x] Passo 5: criar `frontend/src/lib/components/atendimento/AgendamentoCard.test.ts` cobrindo a variant recepcao: chip de origem (com/sem slot), ações visíveis por status (incl. cancelado sem ações), disparo de `onConsultaSeguinte`. Done: `just test-web` verde.

### Camada: Smoke e2e (Playwright)

- [x] Passo 7: atualizar `frontend/e2e/atendimento.test.ts`: matriz de acesso das 3 rotas (`/atendimento`, `/atendimento/agendamentos`, `/atendimento/recepcao`) por role + happy-paths (hub navega; encaixe na Recepção aparece com origem e chegada confirmável; "Consulta seguinte" abre gerência pré-preenchida). Done: suíte e2e verde com emulators.

### Camada: Checks finais

- [x] Passo 8: `just web` (lint + check + build) e `just test-web` limpos; self-reflection do CLAUDE.md antes de declarar done. Done: lint/check/build verdes; Vitest 358 pass — as 3 falhas restantes (AuditFilter ×2, UserRoleControl ×1) são pré-existentes no HEAD do develop (verificado em worktree limpo, provável efeito do ambiente Node novo), fora do escopo desta feature; e2e 65 pass.
