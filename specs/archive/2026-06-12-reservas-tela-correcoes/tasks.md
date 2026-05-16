# Tasks: Correções da tela de reservas

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.

### Camada: Frontend (componentes)
- [x] Passo 1: Criar `frontend/src/lib/components/OverrideConfirm.svelte` — card pt-BR com props `motivo`/`disabled`/`onconfirm`/`oncancel`; `bind:this` na raiz + `onMount` chamando `scrollIntoView({ behavior: "smooth", block: "center" })` (envolver em `requestAnimationFrame` se o elemento não estiver em layout). Botões "Forçar mesmo assim" (onconfirm) e "Voltar" (oncancel). Done: `npm run check` passa; componente importável.

### Camada: Frontend (rotas)
- [x] Passo 2: `.../reservas/+page.svelte` (lista) — remover botões Check-in e Dividir, handler `onCheckIn` e imports `checkIn`/`undoCheckIn`. Adicionar `cancelandoReservaId` + botão **Cancelar reserva** (oculto se `r.checkedInAt`) + bloco de confirmação inline por item + `onCancelar` (chama `api.deleteReserva`, filtra do array `reservas`, snackbar de erro no catch). Manter Registrar pagamento. Done: lista mostra Registrar pagamento + Cancelar reserva; `npm run check` limpo. **(independente — paralelo a 1/3/4)**
- [x] Passo 3: `.../reservas/[reservaId]/+page.svelte` (editor existente) — remover checkbox `force`, botão Cancelar reserva, card de confirmação e `confirmarCancelamento`/`confirmingCancel`. Refatorar `onSubmit` para `enviar(force: boolean)` (limpar `overrideMotivo` no início; `force=false` na 1ª; `catch`: `status===409 && !force` → `overrideMotivo = e.message`, senão snackbar). Renderizar `OverrideConfirm` quando `overrideMotivo`. Rodapé: **Salvar** + **Voltar**. Done: salvar com 409 mostra confirmação com scroll; confirmar reenvia com force; `npm run check` limpo. **(depende do Passo 1)**
- [x] Passo 4: `.../reservas/novo/+page.svelte` (nova reserva) — mesmo refactor `enviar(force)` + `overrideMotivo` + `OverrideConfirm`. Renomear botão "Cancelar" → **Voltar** (navegação idêntica à lista). Done: criar com 409 mostra confirmação; `npm run check` limpo. **(depende do Passo 1; paralelo ao Passo 3)**

### Camada: Smoke e2e (Playwright)
- [x] Passo 5: `frontend/e2e/reservas.test.ts` — adicionar (a) cancelar na lista com confirmação inline → reserva some; (b) asserir ausência de "Check-in"/"Dividir" e presença de "Cancelar reserva" na lista; (c) override: 2º evento semeado com `veganRemaining=0`, criar reserva vegana → confirmação de override com motivo → confirmar → sucesso. Limpar o 2º evento em `beforeAll`/`afterAll`. Reusa role `almoco`. Done: `just test-web`/e2e passam (com `just all` rodando); testes existentes intactos. **(depende de 2/3/4)**

### Validação final
- [x] Passo 6: `npm run lint && npm run check` limpos; e2e verde. Self-reflection checklist do CLAUDE.md (pt-BR, defesa em profundidade RSV-015, guards reativos intocados).
