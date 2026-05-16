# Critic Review: harness-automation (Fase B do LLM Harness)

> Phase 3 — Plan stress-test. Approved before coding begins.

## Summary

O plano é sólido em arquitetura e cobertura de features: os dois hooks implementam exatamente o que o Analyst pediu, a migração de permissões está bem mapeada, e as decisões técnicas (Node ESM, cross-platform, falha aberta) são corretas. Três blockers encontrados — nenhum envolve refazer a arquitetura, todos são correções cirúrgicas em tasks.md. O mais grave é o smoke test do archive gate: a instrução de cleanup do "caso allow" não desfaz o `mv` do diretório da spec.

---

## Findings

### Correctness

🔴 **BLOCKER-1 — Instrução de cleanup do "caso allow" não desfaz o `mv`**

Step 7 instrui o Coder a rodar `mv specs/harness-automation specs/archive/2026-05-24-harness-automation` no caso de allow, e depois "desfazer o mv — `git restore specs/STATE.md`". O problema: `git restore specs/STATE.md` desfaz apenas a edição temporária em STATE.md — ele não move o diretório de volta. Depois da execução, `specs/harness-automation/` permanece em `specs/archive/2026-05-24-harness-automation/`; tasks.md, Architect.md e demais arquivos da spec ficam inacessíveis no path original.

Fix: complementar o cleanup com a restauração do diretório antes do `git restore`:
```
mv specs/archive/2026-05-24-harness-automation specs/harness-automation && git restore specs/STATE.md
```
Ou usar um diretório descartável para o teste em vez da spec ativa.

---

🔴 **BLOCKER-2 — Smoke test "caso block" é não-funcional se Step 6 correu antes**

O tasks.md declara Steps 1, 2, 3 e 6 como independentes — um Coder sequencial os executa nessa ordem antes de Step 4. Step 6 modifica `specs/STATE.md` (adiciona AD-018, não commitado). Quando Step 7 roda o "caso block", o hook verifica `git status --porcelain -- specs/STATE.md` — e encontra a mudança uncommitted do Step 6. O gate **permite** em vez de bloquear. O "caso block" nunca é testado.

Fix: mover Step 6 para depois dos smoke tests (Steps 7 e 8), ou adicionar instrução explícita no Step 7 para commitar ou stashar as mudanças do Step 6 antes de testar o caso de bloqueio.

---

🔴 **BLOCKER-3 — `status.json` exigido pelo DoD do Analyst não tem step correspondente em tasks.md**

O Analyst (linha 125-126) inclui na Definition of Done:
> `specs/harness-automation/status.json` exists with initial status of the spec

Nenhum dos 8 steps em tasks.md cria esse arquivo. O Coder completará todos os steps e o DoD ficará unsatisfied.

---

### Architecture Fit

✓ Sem issues. Node ESM com `for await (const chunk of process.stdin)` é cross-platform e correto (DA-3). `execSync` com git commands funciona em Windows cmd.exe. Estrutura do settings.json (`permissions.allow` + `hooks.PreToolUse`) está alinhada com o formato do Claude Code e com o `settings.local.json` existente. Path do hook relativo à raiz do projeto (DA-8) é correto.

---

### Data Integrity

N/A — nenhuma operação de banco de dados.

---

### Security

N/A — hooks de configuração local, sem dados de usuário ou endpoints expostos.

---

### Testing

🟡 **WARNING-4 — Smoke test Step 7 tem instrução de cleanup ambígua**

A instrução "e então desfazer o mv — `git restore specs/STATE.md`" pode ser lida como "restore vai desfazer o mv também". A instrução deveria explicitar dois passos separados: (1) mover diretório de volta, (2) restaurar STATE.md.

🟢 **NOTE — Nenhum teste automatizado**
Todos os testes são smoke tests manuais. Decisão consciente (CI entra na Fase C). Hooks têm zero proteção contra regressão se editados no futuro.

---

### Parallelisation Safety

✓ Sem conflitos de arquivo. Steps 1–3 e 6 tocam arquivos distintos; Steps 4 e 5 tocam arquivos distintos entre si e dos anteriores. Steps 7 e 8 são read-only. Nenhum lock necessário.

---

### Completeness

🔴 Vide BLOCKER-3 acima (`status.json`).

🟡 **WARNING-5 — `Bash(where java *)` removido sem cobertura explícita**

A tabela DA-7 lista `Bash(where java *)` como "consolidado em `Bash(java *)`", mas `where java` e `java` são comandos distintos — `Bash(java *)` cobre comandos que começam com `java`, não com `where`. A cobertura parcial existe via `Bash(where.exe *)`, mas apenas se o usuário usar `where.exe java`, não `where java` (sem extensão). Baixo risco porque bootstrap está completo, mas a justificativa "consolidado" no DA-7 é tecnicamente incorreta — deveria estar na coluna "Removidos sem migração". Se verificação de Java for necessária novamente, Claude precisará de re-aprovação.

---

### Scope

✓ Sem scope creep. O plano implementa exatamente o que o Analyst pediu. Exclusões (Fase C, destructive guard, agents concretos) estão respeitadas.

---

## Verdict

- [x] **Approved** — blockers resolvidos, pronto para Phase 4 (Coder)
- [ ] **Needs revision** — blockers found, tasks.md must be updated before coding

### Revisão pós-Architect (2026-05-24)

BLOCKER-1 ✅ — cleanup explícito em dois passos adicionado no Step 6 (tasks.md).
BLOCKER-2 ✅ — smoke tests movidos para Steps 6/7; STATE.md para Step 8; aviso de pré-condição adicionado.
BLOCKER-3 ✅ — Step 9 criado para `status.json`.
WARNING-4 ✅ — resolvido implicitamente pelo fix do BLOCKER-1.

🟡 **WARNING residual — Architect.md tem numeração de steps desatualizada**
A seção "Dependências entre steps" e "Oportunidades de paralelização" do Architect.md ainda referenciam a numeração antiga (Step 6 = STATE.md, Steps 7/8 = smoke tests). tasks.md é a fonte de verdade para o Coder — não bloqueia a execução — mas gera confusão se os dois arquivos forem lidos em paralelo. Corrigir em momento oportuno.

---

## Round 2 — Revisão pós-Arquiteto (2026-05-24)

### Novos achados

🔴 **[BLOCKER-R2-1] `tasks.md` Step 2 — git commands sem filtro de path `-- specs/STATE.md`**

DA-4 especifica explicitamente:
```
git status --porcelain -- specs/STATE.md
git log --oneline --since="12 hours ago" -- specs/STATE.md
```

O `tasks.md` Step 2 diz apenas:
> "verifica STATE.md via `git status --porcelain` e `git log --since="12 hours ago"`"

Sem `-- specs/STATE.md`, ambos os comandos operam sobre o repositório inteiro:

- `git status --porcelain` retorna **todos** os arquivos com mudanças — qualquer step anterior já executado pelo Coder (ex: os hooks criados em Steps 2 e 3 ainda não commitados) tornaria a saída não-vazia. O gate passaria sempre que o Coder estiver no meio da execução.
- `git log --since="12 hours ago"` retorna **todos** os commits recentes — neste repositório ativo (5 commits recentes visíveis no git log de abertura de sessão), o gate nunca bloquearia.

Impacto: o archive gate seria implementado como um gate que nunca bloqueia. O propósito central da feature ficaria comprometido.

O fix do BLOCKER-1 da Round 1 adicionou o cleanup correto no Step 6, mas não tocou nos comandos git abreviados do Step 2. Esse gap não foi coberto.

**Correção obrigatória em `tasks.md` Step 2:** Substituir:
> `git status --porcelain` e `git log --since="12 hours ago"`

Por:
> `git status --porcelain -- specs/STATE.md` e `git log --oneline --since="12 hours ago" -- specs/STATE.md`

---

🟡 **[WARNING-R2-2] Smoke test Step 7 "caso allow" não pode ser executado pelo Coder sem risco de hang**

O Step 7 instrui: "interromper com Ctrl+C logo após o hook passar." O Coder (Claude) executa Bash via tool call com timeout fixo de 120s — não há Ctrl+C disponível. `go run ./cmd/server` não termina espontaneamente quando o emulador não está rodando; dependendo de quando o Admin SDK tenta conectar, o processo pode ficar suspenso até o timeout.

**Correção recomendada:** substituir o `go run` real por um teste direto do hook via pipe, sem invocar o processo de longa duração:

```bash
echo '{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"FIRESTORE_EMULATOR_HOST=localhost:8080 go run ./cmd/server"}}' | node .claude/hooks/emulator-guard.mjs; echo "exit: $?"
```

Confirmar exit 0 (permitido). Alternativa: usar `timeout 5 go run ./cmd/server` no comando.

---

### Revisão pós-Round 2 (2026-05-24)

BLOCKER-R2-1 ✅ — `tasks.md` Step 2 atualizado com `-- specs/STATE.md` em ambos os comandos git.
WARNING-R2-2 ✅ — Step 7 reescrito com pipe-based testing; `go run` real não é mais invocado.

### Verdict Round 2

- [x] **Approved** — sem blockers abertos; pronto para Phase 4 (Coder)
