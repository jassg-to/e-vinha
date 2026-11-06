# Critic Review: af-agendamentos-atendente

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Esta revisão passou por duas rodadas. Round 1 = self-critique (grounded no código pós-`catalogo-pessoas`).
> Round 2 = fresh-eyes adversarial por agente independente.

## Round 2 (fresh-eyes) — findings

Segunda passada adversarial com contexto fresco (agente independente, opus, 2026-07-19) encontrou **0 blockers adicionais, 4 warnings e 3 notes** que o Round 1 não viu. Todos aplicados. Zero blockers num spec de 17 passos normalmente é suspeito (baseline do harden: 2-5), mas aqui o Round 1 já rodou grounded no código pós-`catalogo-pessoas` na mesma sessão e o agente verificou ativamente as assunções como verdadeiras (com citações arquivo:linha) em vez de só não achar erro — resultado aceito.

### Round 2 Blockers (applied)

Nenhum.

### Round 2 Warnings (applied)

| ID | Finding | Onde corrigido |
|----|---------|----------------|
| W-a | `frontend/src/app.html` ausente da tabela de arquivos: o subset de Material Symbols é allow-list explícita (glifo faltante renderiza como texto literal; AD-038/AD-039 tocaram o arquivo por isso). Chip/trava vão querer `emergency`/`lock` — não estão no subset; `warning`/`volunteer_activism` estão | Architect.md §Arquivos a modificar (linha nova); tasks.md Passo 10 |
| W-b | Passo 16b cobria só 2 de ~5 superfícies de docs com a regra antiga de trava: `journeys-atendente-af.yaml` (~19/46/61), `journeys-recepcao-af.yaml` (~27/357/362/485-486) e `docs/design.md` (~263 + D14 ~470-476, que afirma trava **imediata** sem janela — contradição direta) ficavam contradizendo o comportamento | tasks.md Passo 16b (três superfícies + validação por grep) |
| W-c | Acoplar `AgendamentoCard` ao `authStore` quebra o unit test sem mock: `auth.ts` importa `$lib/firebase` e chama `onAuthStateChanged` no load; nenhum unit test de componente do repo importa `authStore` hoje. Exige `vi.mock("$lib/stores/auth", ...)` | tasks.md Passo 13 |
| W-d | O happy-path e2e precisa de dois usuários autenticados numa narrativa, mas o fixture `authedPage` é single-role por teste (`test.use({role})`) — teste linear com re-login briga com o fixture; estruturar como `describe`s sequenciais por role compartilhando estado do emulador (workers=1, cleanup em `afterAll`) | tasks.md Passo 15 |

### Round 2 Notes (applied)

| ID | Finding | Onde corrigido |
|----|---------|----------------|
| N1 | "Dialog de confirmação, padrão AGD-018" superestimava o reuso: não existe componente `Dialog`; AGD-018 é bloco de confirmação **inline** (`{#if}`) dentro do `AgendamentoCard` — o aviso pré-save é re-implementado inline em cada form panel | Architect.md item 6 |
| N2 | Os integration tests existentes de agendamento não semeiam `users/{uid}` — `resolveVolunteer`/`ListAtendentes` leem `users` no emulator; helper de seed novo necessário no arquivo | tasks.md Passo 7 |
| N3 | `status.json` com `total_steps: 16` desatualizado após o Passo 16b do Round 1 | status.json → 17 |

### Round 2 — assunções verificadas TRUE (amostra)

`PessoaPicker` com bind `name`/`phone`/`pessoaId` (PessoaPicker.svelte:24-31); `authStore` expõe `user.uid`; `just e2e` existe (justfile:65); `Role` union + seed automático via global-setup sem mudança no playwright.config; cleanup de `agendamentos`+`pessoas` via Bearer owner real em catalogo-pessoas.test.ts:26-51; `parseNullableField`/AD-003, reads-before-writes na tx, mount de `/atendimento` em main.go:58; `pessoaId` já validado in-tx (service.go:267); `time/tzdata` importado.

### Round 2 Residual risks (couldn't be verified offline)

- Correção DST de `lockBoundary` via `time.Date(..., loc)` — só verificável nos testes de fronteira do Passo 6 (alvo já declarado).
- Precedente `Where("roles.gestao","==","admin")` — o agente do R2 não abriu `admin/service.go` e confiou na citação do R1 (que verificou em admin/service.go:226).

---

## Round 1 (self-critique) — findings

### Resumo

O plano é sólido no eixo pedido pelo ROADMAP (travamento + gancho AGD-009): a filosofia por estado-resultante (AD-038) está bem estendida, a trava vive numa função pura testável, e a ordem leituras-antes-de-escritas da transação Go está respeitada em todos os passos. O risco principal é **expiração do snapshot**: o spec foi escrito antes de `catalogo-pessoas` (AD-039, implementado 2026-07-19) aterrissar exatamente nos mesmos arquivos — os forms de criação agora embutem `PessoaPicker` e o payload tem `pessoaId`, e o spec ainda descreve forms de texto livre. Segundo risco: a regra "400 se `actualVolunteerUid` setado explicitamente com status ≠ realizado" colide com o form de edição real, que envia todos os campos incondicionalmente.

### Correção

- 🔴 **B1 — Spec expirou contra `catalogo-pessoas` (AD-039).** Passo 12 especifica mini-form emergencial com "nome/telefone/obs" em texto livre, mas os três forms de criação existentes agora embutem `PessoaPicker` (bind `name`/`phone`/`pessoaId`) e `CreateAgendamentoPayload` já tem `pessoaId` validado na transação. Um quarto form de criação sem o picker regride o catálogo (pessoas re-digitadas como texto livre) e contradiz AD-039. O smoke da #8a foi reconciliado ("o 1º input de texto passou a ser o campo do picker") — o e2e novo (Passo 15) precisa interagir via picker, não via TextField de nome. **Onde corrigido:** Architect.md §Abordagem item 6 + §Smoke; tasks.md Passos 12 e 15.
- 🔴 **B2 — Form de edição envia todos os campos; auto-clear viraria 400.** O form de edição real (`agendamentos/+page.svelte` `submitEdit`) monta o payload com name/phone/slot/date/status/notes **incondicionalmente**. Com os selects novos, editar um registro `realizado`+voluntário mudando só o status para `no-show` enviaria `actualVolunteerUid` explícito não-nulo + status ≠ realizado → 400, quando a intenção era o auto-clear. O spec precisa definir a construção do payload: `actualVolunteerUid` só entra no PATCH quando o select está visível (status resultante `realizado`); quando o status resultante sai de `realizado`, o campo é **omitido** e o backend auto-limpa. **Onde corrigido:** Architect.md §Abordagem item 6; tasks.md Passo 11.
- 🟡 **W1 — "Ações de edição ocultas" precisa enumerar.** O `AgendamentoCard` tem 5 callbacks; travado para o ator deve ocultar tudo que gera PATCH no registro: `onSetStatus` (ações rápidas de status), `onRemarcar` (PATCHa o original para `remarcado` ao criar o novo), `onEditar`, `onCancelar` — nas **duas** variants (gerencia e recepcao). `onConsultaSeguinte` é navegação pura e permanece. **Onde corrigido:** Architect.md item 6; tasks.md Passo 10.
- 🟢 N2 — Risco #4 do Architect (dono edita `date` de registro travado → janela reabre para todos): **aceito**. Coerente com BR-AF-AGD-014 — o dono pode até limpar o próprio campo e destravar; reabrir a janela é subconjunto disso. Documentado como aceito no Architect §Riscos.

### Encaixe arquitetural

- ✓ Ordem leituras-antes-de-escritas na tx Go respeitada (pessoa → capacidade → `resolveVolunteer` → `tx.Set`/`tx.Create`+audit) nos Passos 3-4.
- ✓ `_ "time/tzdata"` já importado em `service.go` — `LoadLocation("America/Toronto")` seguro em distroless (assunção verificada).
- 🟢 N1 — Passo 10 diz "store `user`"; o store real é `authStore` (`lib/stores/auth.ts`, expõe `user.uid`) / `userDoc`. Nomeado corretamente no passo.

### Integridade de dados

- ✓ Mutação + audit no mesmo tx (AD-002) nos Passos 3-4; auto-clear faz parte da mutação auditada.
- ✓ Sem coleção/index/rules novos; `Where("roles.atendimento","==","atendente")` coberto por index automático — precedente **verificado** em `admin/service.go:226` (`Where("roles.gestao","==","admin")`).

### Segurança

- ✓ `actorUID` sempre de `middleware.UIDFromContext`; gate de trava usa exclusivamente esse UID.
- ✓ `requireAtendimento` antes de qualquer I/O; `GET /atendentes` expõe só uid+displayName (risco #7 aceito, consistente com app interno).

### Testes

- ✓ Unit sem emulator (`nil` client) + fronteiras DST de `isLockedAt` (Passo 6); integration em arquivo separado (Passo 7); httptest (Passo 8); e2e com submit real (Passo 15, AD-023).
- 🟡 **W2 — Seed novo exige valor novo no union `Role`.** `authFile(role)` chaveia o storage-state por `role`; reusar `"atendimento"` colidiria com o membro existente. O seed `atendente@e2e.test` precisa de um valor novo (`"atendente"`) no union `Role` de `e2e/users.ts`. **Onde corrigido:** tasks.md Passo 14.
- 🟡 **W3 — Cleanup do e2e deve incluir `pessoas`.** Com o picker no fluxo, criar agendamento pode criar Pessoa nova; re-run colidiria com a regra anti-duplicata do picker. Cleanup via `Bearer owner` deve limpar `agendamentos` **e** `pessoas` (padrão de `catalogo-pessoas.test.ts`). **Onde corrigido:** tasks.md Passo 15.

### Tooling e env

- ✓ Sem env var nova; emulator vars via `just api`/`just e2e` (AD-011/AD-022).

### Paralelização

- ✓ File locks declarados (Passos 2-5 sequenciais em `service.go`); Passos 10-12 paralelos após o 9 com props do Card decididas antes.

### Completude

- ✓ Delta.md coberto por tasks.md; `total_steps` = 16 confere (vira 17 com o Passo 16b adicionado).
- 🟡 **W4 — Doc-update ausente.** `docs/business-rules/atendimento-fraterno/agendamentos.md` BR-AF-AGD-013 diz "24 horas após a data" — a dona fixou a fronteira precisa (00:00 Toronto de `date + 2`, editável durante todo `date` e `date+1`); a BR deve registrar a interpretação decidida. `docs/journeys-reservador-af.yaml` (linha ~412) descreve o form emergencial com "campos nome, telefone" — reconciliar com o `PessoaPicker` (mesmo ajuste que o catalogo fez nas journeys). **Onde corrigido:** tasks.md Passo 16b (novo).

### Deploy / CI

- ✓ Sem secret/variable novo; sem mudança de rules → sem deploy manual prévio.

### Escopo

- ✓ `GET /atendentes` e nomes denormalizados justificados pelo Analyst ("seleção e exibição de atendentes"; BR-AF-AGD-016 exige nome exibível pós-revogação). Sem scope creep detectado.

### Contradição com AD/MEMORY

- 🔴 (mesma raiz do B1) AD-039 pós-data o spec e contradiz os Passos 11/12/15 como escritos. Nenhuma outra AD conflita: AD-002/AD-003/AD-023/AD-038 respeitadas.

### Veredito Round 1

- [x] **Precisa revisão** — 2 blockers (B1, B2) + 4 warnings (W1-W4). Todos aplicados nesta sessão de harden (cross-refs acima).
