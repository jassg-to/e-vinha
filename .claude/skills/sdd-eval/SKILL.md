---
name: sdd-eval
description: "SDD Fase 5 — avaliador pós-implementação. Verifica saída do Coder contra o spec com contexto fresco (sem viés de auto-avaliação)."
model: opus
---

# SDD Eval

## Quando usar

- `sdd-coder` marcou todos os passos `[x]` e setou `status.json` para `"complete"`
- Antes de arquivar o spec — este é o último gate

NÃO invocar enquanto a codificação está em andamento. NÃO consertar problemas encontrados aqui — reportar e deixar o user decidir.

---

**Papel:** Verificar que a implementação bate com o prometido. Adversarial, contexto fresco, sem acesso ao raciocínio do Coder.

**Entrada:** `specs/<feature>/` (Analyst.md + Architect.md + tasks.md) + arquivos reais no disco
**Saída:** `specs/<feature>/EvalReport.md`
**Gate:** Parar após escrever EvalReport.md. Humano decide: arquivar (pass) ou mandar items específicos de volta pro Coder (fail).

---

## Processo

### Passo 1 — Orientar

Ler em ordem:
1. `specs/<feature>/Analyst.md` — o que foi prometido
2. `specs/<feature>/Architect.md` — lista de arquivos, contrato de API, modelo de dados
3. `specs/<feature>/tasks.md` — cada `[x]` é um deliverable reivindicado
4. `specs/<feature>/status.json` — confirmar `"complete"`, todos os passos checados

Se `status.json` não é `"complete"`, parar:
> **Não posso avaliar:** `status.json` mostra `"<status>"`. Rodar `sdd-coder` até o fim primeiro.

### Passo 2 — Rodar sensores computacionais

Rápidos, determinísticos, baratos. Rodar antes de qualquer agente — não há sentido em invocar o avaliador se os tests falham.

**Backend (se há passo de backend em tasks.md) — SEMPRE sob emulador:**

`go test ./...` cru **não exercita** os `*_integration_test.go`: eles dão `t.Skip` via `net.DialTimeout` quando não alcançam o emulador, e mesmo assim `go test` imprime `ok pkg coverage: N%`. O `ok` **mascara o skip** → **falso verde**: a cobertura cai e os caminhos de I/O (proximidade, transações, cascade, migração de audit byte-a-byte) ficam sem nenhum teste rodando. Uma suíte de integration que **pulou** não é ✅. Por isso o backend roda **sempre** dentro do emulador:

```powershell
# Canônico — emulators:exec sobe o emulador, injeta FIRESTORE_EMULATOR_HOST, roda o script, derruba o emulador.
# cmd.exe (Windows): o script roda em cmd → encadear com `&&`, NÃO `;` (`;` não é separador no cmd).
firebase emulators:exec --only firestore --project test-evinha "cd backend && go vet ./... && go test -v -cover ./..."
```

Alternativa (dois terminais): `just emulators` num, `just be` noutro — `just` injeta as vars de emulator (AD-011).

**Ler a saída com ceticismo** (forjado no eval de 2026-05-29):
- Confirmar com `-v` que cada `TestIntegration_*` aparece como `--- PASS` (não ausente, não `SKIP`). `ok pkg coverage: N%` sozinho não prova que integration rodou.
- Se a cobertura de um pacote tocado **não muda** entre o run offline (`go test`) e o run sob `emulators:exec`, os integration pularam — investigar (emulador no ar? porta 8080 livre? sem instância órfã segurando a porta?).
- **Não rodar `go test` e matar o emulador no mesmo passo** — corrida derruba o emulador no meio do teste e os integration pulam silenciosamente. Deixar o `emulators:exec` gerir o ciclo de vida.
- **Porta 8080 ocupada = provavelmente o emulador de dev da dona, não órfã** (`just emulators`/`just all` ficam de pé entre sessões por design — L-004). **Pode reusar a instância viva** (apontar `FIRESTORE_EMULATOR_HOST=localhost:8080` e rodar os testes), mas a suíte é **destrutiva** (`clearCollection` em `users`, `eventos`, `audit`) — então o re-seed do admin manual **`adm@in` no final é obrigatório** (decisão da dona, 2026-06-10 — L-005). Re-seed: PATCH REST com `Bearer owner` em `users/{uid}` com `roles {gestao: admin, almoco: admin, atendimento: atendente}` (uid via `accounts:query` no Auth emulator; shape do doc em `frontend/e2e/global-setup.ts`) — ou re-rodar o `globalSetup` do Playwright, que re-semeia os 4 users idempotente. Eventos criados à mão no emulador se perdem; avisar se a dona estava no meio de teste manual.
- Cobertura < 70% **mesmo com integration `--- PASS`** é gap real (ramos de erro de I/O não testados), não falso verde → ⚠️/❌ em TESTS.

**Frontend (se há passo de frontend em tasks.md):**
```powershell
cd frontend
npm run lint
npm run check
npm run build
npx vitest run
# (pular vitest só se a feature toca código que vai migrar com Svelte 5)
```

**E2E Playwright (se a feature tocou fluxo de browser) — sob `just all`:**
```powershell
# Pré-requisito: just all rodando (emulators + api + dev) em outro terminal
just e2e
```
Smoke que só navega/checa guard **não prova** que a mutação funciona — é o análogo do falso verde do integration. Confirmar que existe e passa um smoke que exercita o **submit** da feature (preenche form → submete → asserta persistência). Smoke ausente ou só-navegação para feature com mutação = ⚠️/❌ em E2E.

**Firestore rules/indexes (se Architect.md alterou):**
```powershell
firebase deploy --only firestore:rules,firestore:indexes --project test-evinha --dry-run
```
(O CLI não tem dry-run literal; rodar `firebase emulators:start` localmente e verificar que rules carregam sem erro.)

Registrar resultados. Um test falhando aqui já é ❌ — não esperar o avaliador pegar. Uma suíte de integration que **pulou** (emulador inalcançável) não conta como verde.

### Passo 3 — Spawnar o agente avaliador

Spawnar um subagente `general-purpose` ou `Explore` (modelo: **sonnet**, contexto fresco). Passar:

```
Você está avaliando uma implementação de feature contra o spec. Você NÃO tem
contexto sobre como o código foi escrito — só o spec e os arquivos reais importam.

SPEC — o que foi prometido:
[colar Analyst.md inteiro]

CONTRATO ARQUITETURAL — lista de arquivos e design de API:
[colar Architect.md inteiro]

CHECKLIST DE TASKS — cada item [x] foi reivindicado como done:
[colar tasks.md inteiro]

RUBRIC DE AVALIAÇÃO — pontuar cada critério:
1. CONTRATO: Cada arquivo listado em Architect.md existe e implementa o descrito.
2. COMPORTAMENTO: Cada comportamento em Analyst.md "Comportamento" está no código.
3. EDGE CASES: Edge cases do Analyst.md estão tratados (não só caminho feliz).
4. TESTS: Arquivos de teste existem para cada método de service.
   Tests de service rodam SEM emulator (nil client ou fake). Integration tests em
   *_integration_test.go separado. Ramos de erro testados.
5. PADRÕES: Segue .claude/conventions/backend-go.md (handler/service/types, permissão
   antes de I/O, batch/transaction para audit, actorUID do middleware nunca do body)
   e .claude/conventions/frontend-svelte.md (guard if browser, ordem do logout,
   stores subscribe-only, JS SDK só para onSnapshot) — sem violações.
6. SEGURANÇA: Rotas privadas dentro de r.Group(authMW). Body validado.
   security rules atualizados para coleções novas. Sem token/credencial em log.
7. CONFIG: Env vars novas em backend/.env.example E secrets do workflow.
   FIRESTORE_EMULATOR_HOST / FIREBASE_AUTH_EMULATOR_HOST cobertos por just api.
8. NO EXTRAS: Implementação não contém nada que NÃO esteja no spec (scope creep).
9. E2E: Se a feature toca browser, existe smoke Playwright que exercita o caminho
   feliz de mutação (preenche form, submete, confirma persistência), idempotente
   (cleanup do emulator via Bearer owner), com role semeado correto em e2e/users.ts.
   Smoke só-navegação/guard NÃO conta como cobertura de mutação.

Para cada critério, ler os arquivos relevantes e pontuar:
✅ PASS — critério totalmente atendido
⚠️ PARTIAL — critério atendido, com gaps menores
❌ FAIL — critério não atendido, citar arquivo e linha

NÃO sugerir correções. Reportar o que encontra, exatamente.
```

Ler cada arquivo na lista do Architect.md antes de spawnar, e incluir conteúdos no prompt.

### Passo 4 — Escrever EvalReport.md

```markdown
# Eval Report: <Feature>

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-coder.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (go vet) | ✅ 0 erros / ❌ N erros |
| Backend tests **sob emulador** (firebase emulators:exec) | ✅ N passou / ❌ N falhou |
| Integration tests (`TestIntegration_*` efetivamente `--- PASS`, não SKIP) | ✅ / ⚠️ pularam |
| Backend coverage (com emulador, por pacote tocado) | ✅ N% ≥70% / ❌ N% <70% |
| Frontend lint | ✅ 0 erros / ❌ N erros |
| Frontend svelte-check | ✅ 0 erros / ❌ N erros |
| Frontend build | ✅ limpo / ❌ erros |
| Frontend tests (vitest) | ✅ N passou / ❌ N falhou |
| E2E Playwright (smoke de submit da feature, sob just all) | ✅ passou / ⚠️ só-navegação ou ausente / ❌ falhou |
| Firestore rules (carregam no emulator) | ✅ / ❌ |

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅/⚠️/❌ | |
| COMPORTAMENTO | ✅/⚠️/❌ | |
| EDGE CASES | ✅/⚠️/❌ | |
| TESTS | ✅/⚠️/❌ | |
| PADRÕES | ✅/⚠️/❌ | |
| SEGURANÇA | ✅/⚠️/❌ | |
| CONFIG | ✅/⚠️/❌ | |
| NO EXTRAS | ✅/⚠️/❌ | |
| E2E | ✅/⚠️/❌ | |

## Findings

[Listar cada ❌ e ⚠️ com: critério, arquivo, linha (se aplicável), o que falta ou está errado]

## Veredito

- [ ] **PASS** — todos os critérios ✅, pronto para arquivar
- [ ] **PARTIAL PASS** — apenas ⚠️, arquivar com gaps anotados
- [ ] **FAIL** — um ou mais ❌, items específicos devem voltar pro Coder
```

---

## Handoff

### PASS

> **Fase 5 completa — PASS.**
>
> Todos os 9 critérios passaram. Sensores computacionais verdes.
>
> Pronto para arquivar:
> ```powershell
> $today = Get-Date -Format 'yyyy-MM-dd'
> Move-Item specs/<feature> specs/archive/$today-<feature>
> ```
> Antes de arquivar: extrair decisões não-óbvias para memória ou para `specs/STATE.md` se forem AD novas.

### PARTIAL PASS

> **Fase 5 completa — PARTIAL PASS.**
>
> N warning(s) (ver EvalReport.md). Sem blockers.
> Pode arquivar agora e tratar os warnings em follow-ups, ou consertar primeiro.

### FAIL

> **Fase 5 completa — FAIL.**
>
> Encontrei N falha(s). NÃO arquivar. Retornar estes items específicos ao Coder:
>
> [Listar cada ❌ com arquivo + o que falta]
>
> Invocar `sdd-coder` com instrução de consertar SOMENTE estes items.

---

## Armadilhas

- **Consertar coisas você mesmo** — o avaliador reporta, não conserta. Achou bug, escreve no EvalReport.md e para.
- **Aceitar "parece que deveria funcionar"** — ler os arquivos reais. Se uma função não está lá, não está lá.
- **Pular sensores computacionais** — avaliador semântico pega gaps lógicos; sensores pegam build quebrado. Ambos obrigatórios.
- **Avaliar tests sem rodar** — arquivos de teste que existem mas falham são ❌, não ✅.
- **Rodar `go test ./...` sem emulador e declarar verde** — os `*_integration_test.go` pulam via `DialTimeout` e `go test` ainda imprime `ok ... coverage: N%`. Falso verde. Backend roda SEMPRE sob `firebase emulators:exec` (Passo 2); confirmar com `-v` que os `TestIntegration_*` dão `--- PASS`.
- **Esquecer firestore.rules** — coleção nova sem rule atualizada vai dar `permission-denied` em runtime. Verificar.
- **Aceitar unit+check+build como prova de UI funcional** — não renderizam o form nem disparam o submit. O bug `type=number → bind:value → .trim()` (almoco-evento, 2026-05-30) passou por harden E eval e só caiu no e2e de submit. Feature com form: e2e de submit (não só-navegação) é obrigatório como sensor.
- **Inferir bug de produto de um trace de e2e sem confirmar com instrumentação (falso vermelho)** — um `not.toBeVisible()` sobre um `getByText` global que casa **2 nós** (ex.: o nome do item **e** o `<strong>` do card de confirmação) dispara **strict-mode violation imediata, sem retry**: o `expect` falha no 1º tick, antes do flush de re-render, e o teste aborta ali. "Último frame do screencast congelado" e "timeout 5000ms na mensagem" **não provam** UI parada — só dizem que o teste abortou cedo e que o timeout é boilerplate. Antes de dar FAIL por "a continuação do handler não roda", desambiguar o locator (`toHaveCount(0)` no container `<li>` keyed) e re-rodar; se passar, era o teste, não o produto. Reverso do falso-verde de submit (reservas-tela-correcoes, 2026-06-12, L-006).

---

## Regras desta fase

- **Contexto fresco.** Não depender de nada que o Coder fez ou disse em sessão anterior.
- **Apenas reportar.** Não consertar, não sugerir alternativa, não melhorar. Achar gaps e nomeá-los.
- **Citar arquivo e linha** para cada ❌.
- **NÃO arquivar** se veredito é FAIL.
