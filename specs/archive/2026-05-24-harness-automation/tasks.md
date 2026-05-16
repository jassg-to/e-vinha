# Tasks: harness-automation (Fase B do LLM Harness)

> Phase 2 output — implementation checklist.
> Cada step é atômico: um arquivo criado ou modificado.
> Dependências e paralelização documentadas em Architect.md.
>
> **Ordem de execução:** Steps 1, 2, 3 são independentes entre si (paralelos).
> Step 4 depende de 2 e 3. Step 5 depende de 4.
> Steps 6 e 7 (smoke tests) dependem de 4 e 5.
> Step 8 (STATE.md) e Step 9 (status.json) rodam após os smoke tests.

---

### Layer: Claude Config — Agents

- [x] **Step 1:** Criar `.claude/agents/README.md` — placeholder (≤30 linhas) com: propósito da pasta, quando adicionar um agent, formato esperado de arquivo de agent (YAML frontmatter + prompt de sistema). Seguir mesmo estilo do README de `.claude/anti-patterns/`.

---

### Layer: Claude Config — Hooks

- [x] **Step 2:** Criar `.claude/hooks/spec-archive-gate.mjs` com a lógica de bloqueio:
  - Lê stdin como JSON (`tool_name`, `tool_input`)
  - Detecta archiving em Bash (regex `\b(mv|cp|mkdir)\b[^|;#]*specs\/archive\/`) e em Write (`file_path` contendo `specs/archive/`)
  - Se archiving detectado: verifica STATE.md via `git status --porcelain -- specs/STATE.md` e `git log --oneline --since="12 hours ago" -- specs/STATE.md`
  - Se STATE.md não foi atualizado: `console.log(mensagem_pt_br)` + `process.exit(2)`
  - Falha do git → `process.exit(0)` (falha aberta)
  - Mensagem de bloqueio deve explicar: o que fazer (atualizar STATE.md), onde (seções AD/B/L), e tentar novamente

- [x] **Step 3:** Criar `.claude/hooks/emulator-guard.mjs` com a lógica de bloqueio:
  - Lê stdin como JSON
  - Verifica se `tool_name === 'Bash'`; sai com 0 caso contrário
  - Detecta servidor Go: regex `/\bgo\s+run\b.*\bcmd\/server\b/`
  - Verifica presença de var: `FIRESTORE_EMULATOR_HOST=` inline no comando OU `process.env.FIRESTORE_EMULATOR_HOST`
  - Se ausente: `console.log(mensagem_pt_br)` + `process.exit(2)`
  - Mensagem deve incluir: risco (writes silenciosos em prod), opção 1 (`just api`), opção 2 (setar manualmente — PowerShell E bash/zsh), referência a `LOCAL_DEV.md`

---

### Layer: Claude Config — Settings

- [x] **Step 4:** Criar `.claude/settings.json` com:
  - `permissions.allow` com as entradas listadas em Architect.md DA-7 (npm, npx, firebase, java, curl, PowerShell, mise, just, gh, gcloud, netstat, findstr, where.exe, node)
  - `hooks.PreToolUse` com dois matchers:
    - matcher `"Bash"`: archive gate + emulator guard
    - matcher `"Write"`: archive gate
  - Formato JSON válido, indentação 2 espaços

- [x] **Step 5:** Modificar `.claude/settings.local.json` — remover todas as entradas listadas em Architect.md DA-7 como "removidas sem migração" e as consolidadas em `settings.json`. Resultado final: `{"permissions": {"allow": []}}` (skeleton para overrides futuros).

---

### Layer: Smoke Tests (manual, Coder executa)

> ⚠️ Execute os smoke tests **antes** do Step 8. STATE.md não deve ter mudanças uncommitted durante os casos de bloqueio — qualquer edição prévia deve ser commitada ou stashada antes de iniciar o Step 6.

- [x] **Step 6:** Smoke test do `spec-archive-gate.mjs`:
  - **Pré-condição:** confirmar que `git status --porcelain -- specs/STATE.md` não retorna nada (STATE.md limpo, sem uncommitted changes e sem commits nas últimas 12h).
  - **Caso block:** pedir a Claude para rodar `mv specs/harness-automation specs/archive/2026-05-24-harness-automation-test`. Confirmar que o hook bloqueia com a mensagem esperada.
  - **Caso allow:**
    1. Fazer uma edição mínima em `specs/STATE.md` (ex: adicionar um espaço em branco — sem commitar)
    2. Repetir o mesmo `mv`. Confirmar que o hook **permite**.
    3. Cleanup em dois passos explícitos:
       - `mv specs/archive/2026-05-24-harness-automation-test specs/harness-automation` (restaura o diretório)
       - `git restore specs/STATE.md` (descarta a edição temporária)
    4. Confirmar que `specs/harness-automation/tasks.md` está acessível novamente.

- [x] **Step 7:** Smoke test do `emulator-guard.mjs` (testar o hook diretamente via pipe — sem invocar `go run` de longa duração):
  - **Caso block:** confirmar que `FIRESTORE_EMULATOR_HOST` não está no ambiente, então executar:
    ```bash
    echo '{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"go run ./cmd/server"}}' | node .claude/hooks/emulator-guard.mjs; echo "exit: $?"
    ```
    Confirmar que o hook imprime a mensagem de bloqueio e o exit code é 2.
  - **Caso allow (inline var):** executar:
    ```bash
    echo '{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"FIRESTORE_EMULATOR_HOST=localhost:8080 go run ./cmd/server"}}' | node .claude/hooks/emulator-guard.mjs; echo "exit: $?"
    ```
    Confirmar exit 0 (sem mensagem de bloqueio).
  - **Caso allow (env var):** executar com a var no ambiente do Claude Code (se `FIRESTORE_EMULATOR_HOST` estiver setada):
    ```bash
    echo '{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"go run ./cmd/server"}}' | node .claude/hooks/emulator-guard.mjs; echo "exit: $?"
    ```
    Confirmar exit 0.
  - **Verificação just:** confirmar que o hook não bloqueia `just api` via pipe:
    ```bash
    echo '{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"just api"}}' | node .claude/hooks/emulator-guard.mjs; echo "exit: $?"
    ```
    Confirmar exit 0 (comando não bate o regex de `go run`).

---

### Layer: Knowledge

- [x] **Step 8:** Atualizar `specs/STATE.md`:
  - Adicionar `AD-018: Fase B do harness — hooks Node .mjs + settings.json versionado` com data 2026-05-24, razão (DA-4, DA-5, DA-7 desta fase), e onde (`.claude/hooks/`, `.claude/settings.json`)
  - Atualizar header "Próxima entrada disponível" para `AD-019, B-001, L-001`

---

### Layer: Wrap-up

- [x] **Step 9:** Atualizar `specs/harness-automation/status.json` — marcar como completado:
  ```json
  {
    "feature": "harness-automation",
    "status": "completed",
    "current_step": 9,
    "total_steps": 9,
    "completed_steps": [1, 2, 3, 4, 5, 6, 7, 8, 9],
    "errors": []
  }
  ```
