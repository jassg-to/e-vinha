# Critic Review: UX/UI Mobile-First — e-vinha

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica (mesmo contexto do autor do spec).
> Round 2 = fresh-eyes adversarial por agente independente (opus, contexto fresco).

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco achou **2 blockers** e **3 warnings** que Round 1 perdeu — todos *verification errors* de cobertura de teste (não redesign). Todos aplicados. O agente confirmou independentemente as decisões de fundação (gen-scheme só converte hex→triplet; MCU ausente; logo ausente; ligatures fora do subset).

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| B1 | A afirmação "matriz de acesso inalterada / só 2 telas com interação alterada" é **falsa**. `reservas.test.ts:228` (`/A pagar: \$10\.00/` + botões "Cancelar reserva"/"Registrar pagamento") e `caixa.test.ts:202-262` (`/A pagar: \$X\.00/`) assertam strings literais que RD1/CXD1 reescrevem. Precisam de **edição**, não só "rodar verde". | Architect §Smoke (reescrita: nova subseção 🔴 listando reservas/caixa/nav); tasks.md Passos 21 e 23 (reconhecem edição do teste) |
| B2 | `espera.test.ts` **não existe**; `smoke.test.ts` só assere o redirect para `/espera` (linha 29), nunca o conteúdo. "Ajustar a asserção da Espera" (Passo 17) = **escrever teste novo**, não ajustar — done-condition antigo era vacuamente satisfeito. | Architect §Smoke (item 🔴 Espera); tasks.md Passo 17 (reframe: "ESCREVER cobertura nova") |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| W1 | Contagem de roles errada em todos os docs: "~60" vs. **122 declarações reais** (61 por tema). Importa porque "preservar todos os ~60" subconta. | Architect Decisão 1 (×2 menções); tasks.md Passo 1 |
| W2 | Os 3 `Select` vivem em **DOIS** componentes (`AdminUserCard` mobile + `AdminUserRow` desktop) com 3 callbacks por módulo; guard `canEdit` está em `admin/+page.svelte`. `UserRoleControl` deve servir ambos e preservar a fiação — contrato era vago. | Architect §Inventário (UserRoleControl); tasks.md Passos 13 e 24 |
| W4 | O coverage check do `gen-scheme.mjs` é **parcial**: só valida os ~58 roles que m3-svelte lê; remover um role inventado pelo projeto (`*-container-subtle`, `on-on-primary`, `*-dim`) **não acusa**. O spec tratava o check como rede total. | Architect Decisão 1 (razão 3 reescrita); tasks.md Passo 1 (preservar manualmente) |

### Round 2 Notes reconhecidas

- **N1** — `.claude/skills/frontend-component/SKILL.md` também codifica padrões de componente; **aplicado** como verificação adicional no Passo 28.
- **N3** — capacidade fracionária "73.5" (AED1/RD4) é texto inline sem componente; risco de pular no checkpoint. **Aplicado** como lembrete explícito no Passo 21.
- **Correção a uma imprecisão do próprio Round 2:** o agente afirmou que `format.ts` e `nav.test.ts` não existiam — **ambos existem** (verificado: `format.ts` tem `formatCAD`; `nav.test.ts:22,30,38` assere o literal "Hub"). Isso *reforça* o Passo 5 (quebra determinística de `nav.test.ts`), aplicado.

### Round 2 Riscos residuais (não verificáveis offline)
- Conteúdo dos screenshots de baseline (`screenshots/baseline/*.png`) — achados de pixel dependem deles; confirmados no loop visual durante implementação.
- Contraste exato de cada role derivado — medição manual (DevTools/contrast checker) por tela, no checkpoint.

---

## Round 1 (autocrítica) — findings

Autocrítica pelas lentes do `sdd-critico`, mesmo contexto do autor. Achou **0 blockers + 4 warnings/notes** — a fundação estava sólida, mas Round 1 compartilhou o blind spot de cobertura de teste que só o Round 2 pegou.

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-W1 | Contrato de `TouchTarget` deixava "componente wrapper OU classe utilitária" em aberto — torna o Passo 10 não-atômico. Decidido: **componente wrapper** `{ children: Snippet; minSize? }`. | Architect §Inventário (TouchTarget); tasks.md Passo 10 |
| R1-W2 | Critério de contraste WCAG ("spot-check") sem método. Explicitado: medição manual via DevTools/contrast checker nas âncoras, por tela no checkpoint. | tasks.md Passo 1 (done-condition) |

### Round 1 Notes

- **R1-N1** — Inventário preliminar do Analyst tem 11 itens; o do Architect tem 10 (AppBar tratado como redesenho da Onda 0, não primitiva nova). O Passo 26 (`component-inventory.md`) reconcilia/substitui o preliminar — sem duas listas divergentes. *Reconhecida, sem mudança estrutural.*
- **R1-N2** — `status.json` tem `current_step` único; não captura progresso parcial dentro de uma tela multi-checkpoint. Aceito; `notes` rastreia o estado fino numa execução multi-sessão (Risco 6 do Architect).

### Veredito Round 1
Aprovado com warnings. Fundação (tokens hand-authored, dark mode por construção, identidade, ligatures, correção da premissa do Analyst sobre gen-scheme) sólida. Decomposição em 4 ondas + checkpoints colaborativos coerente com a natureza humano-no-loop da spec.

---

## Resolução do conflito entre rodadas

Sem conflito Round 1 vs Round 2 — as rodadas atacaram superfícies distintas (R1: contratos/ambiguidade; R2: cobertura de teste/verification). R2 não contradisse nenhuma correção de R1.

## Veredito final
**Aprovado para `sdd-codificador`.** 2 blockers + 5 warnings + 3 notes aplicados a Architect.md e tasks.md. O risco da logo foi rebaixado a não-bloqueante (UX lead confirmou que vai fornecer o asset, 2026-06-17). A spec é frontend-only, sem backend/Firestore/CORS/env — superfície de risco concentrada em (a) regressão de seletor de teste pelo restyle (coberto: suítes a editar listadas) e (b) verificação visual humano-no-loop (coberta: checkpoints por tela em light+dark).
