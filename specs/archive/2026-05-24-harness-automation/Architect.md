# Architect: harness-automation (Fase B do LLM Harness)

> Phase 2 — Design decisions. Approved before coding begins.
> Implementation checklist is in tasks.md.

## Approach

Esta feature é puramente de configuração do Claude Code — sem toque no backend Go nem no frontend Svelte. O trabalho é em 3 eixos independentes que se unem no `settings.json`:

1. **Hook scripts** (`.claude/hooks/*.mjs`) — lógica de detecção e bloqueio em Node ESM
2. **Settings** (`.claude/settings.json`) — wiring entre Claude Code e os scripts; permissions baseline
3. **Placeholder de agents** (`.claude/agents/README.md`) — estrutura para crescimento futuro

A ordem de execução importa: criar os scripts antes do `settings.json` garante que os hooks estão disponíveis quando o Claude Code carrega a configuração. O `settings.local.json` é limpo por último, quando já se sabe exatamente o que migrou.

---

## Decisões arquiteturais desta fase

### DA-1: Hook stdin — formato JSON do Claude Code

O Claude Code entrega o contexto do tool call via **stdin** ao processo do hook como um objeto JSON. Estrutura relevante para os dois hooks:

```json
{
  "hook_event_name": "PreToolUse",
  "tool_name": "Bash",
  "tool_input": {
    "command": "mv specs/feat specs/archive/2026-05-24-feat",
    "description": "Move spec to archive"
  }
}
```

Para o hook `Write`:
```json
{
  "hook_event_name": "PreToolUse",
  "tool_name": "Write",
  "tool_input": {
    "file_path": "specs/archive/2026-05-24-feat/Analyst.md",
    "content": "..."
  }
}
```

Os scripts lêem stdin com `process.stdin` (event-driven, cross-platform) e fazem `JSON.parse`. **Não usar** `readFileSync('/dev/stdin')` — não funciona em Windows.

### DA-2: Hook bloqueante — exit code e mensagem

- **Exit 0**: tool call prossegue normalmente
- **Exit 2**: tool call é bloqueado. O `stdout` do hook é exibido como motivo do bloqueio ao usuário
- `console.log()` antes de `process.exit(2)` é suficiente — o Claude Code captura stdout

### DA-3: Leitura assíncrona de stdin — top-level await em .mjs

Node ESM (`.mjs`) suporta `for await (const chunk of process.stdin)` em top-level, sem wrapper de função async. Funciona em Node 14+; o projeto pina Node via `mise.toml`, então não há risco.

```javascript
let data = '';
process.stdin.setEncoding('utf8');
for await (const chunk of process.stdin) data += chunk;
const input = JSON.parse(data);
```

### DA-4: archive gate — detecção de archiving e verificação de STATE.md

**Detecção (quais operações disparam o gate):**

O gate precisa interceptar dois caminhos de archivamento:
1. **Bash**: `mv`/`cp`/`mkdir` apontando para `specs/archive/` — o caminho principal
2. **Write**: `file_path` contendo `specs/archive/` — caminho alternativo que Claude pode usar

Regex para Bash (cobre os casos reais sem falso positivo em `cat`/`ls`/`grep`):
```
/\b(mv|cp|mkdir)\b[^|;#]*specs\/archive\//
```
O `[^|;#]*` impede match em comandos encadeados onde `specs/archive/` aparece apenas no segundo comando (ex: `cat file | grep specs/archive/result`).

**Verificação de STATE.md ("foi atualizado nesta sessão"):**

Combinação de duas verificações via `execSync` — qualquer uma suficiente para liberar:
- `git status --porcelain -- specs/STATE.md`: output não-vazio = arquivo tem mudanças uncommitted (foi editado e não commitado ainda)
- `git log --oneline --since="12 hours ago" -- specs/STATE.md`: output não-vazio = há commit nas últimas 12h tocando STATE.md

12 horas é uma janela conservadora que cobre uma sessão de trabalho típica. Sessões mais longas podem exigir que o usuário commite STATE.md para re-validar — comportamento aceitável.

**Falha do git (ex: repo corrupto, PATH errado):** hook deve **falhar aberto** (exit 0) para não bloquear trabalho legítimo em ambientes inesperados. O erro fica no stderr para auditoria.

### DA-5: emulator guard — detecção e verificação de env var

**Detecção** do entrypoint do backend:
```
/\bgo\s+run\b.*\bcmd\/server\b/
```
Cobre: `go run ./cmd/server`, `go run ./cmd/server/main.go`, `go run cmd/server`. **Não** cobre `go test`, `go build`, `just api` (que invoca go run internamente — mas `just api` não bate o regex).

**Verificação do emulador:**
1. Comando contém `FIRESTORE_EMULATOR_HOST=` inline → usuário está setando a var na mesma linha → permitido
2. `process.env.FIRESTORE_EMULATOR_HOST` está definida → sessão do Claude Code herdou a var → permitido

Se nem 1 nem 2: bloquear com mensagem clara.

### DA-6: settings.json — matcher de hooks

O `settings.json` usa a chave `hooks` com eventos e matchers. O archive gate precisa de dois matchers (Bash e Write); o emulator guard precisa apenas de Bash:

```json
{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [
          { "type": "command", "command": "node .claude/hooks/spec-archive-gate.mjs" },
          { "type": "command", "command": "node .claude/hooks/emulator-guard.mjs" }
        ]
      },
      {
        "matcher": "Write",
        "hooks": [
          { "type": "command", "command": "node .claude/hooks/spec-archive-gate.mjs" }
        ]
      }
    ]
  }
}
```

O hook `spec-archive-gate.mjs` é invocado para ambos os matchers mas só age quando `tool_name` é Bash (e bate o regex) ou Write (e o `file_path` contém `specs/archive/`). Verificação de `tool_name` dentro do script garante que o hook é no-op quando invocado por matcher errado.

### DA-7: settings.json — permissions baseline

Migram de `settings.local.json` para `settings.json` (projeto-wide):

| Entrada antiga | Entrada nova em settings.json |
|---|---|
| `Bash(npm *)`, `Bash(npx *)` | `Bash(npm *)`, `Bash(npx *)` |
| `Bash(firebase *)` | `Bash(firebase *)` |
| `Bash(java *)` | `Bash(java *)` |
| `Bash(curl -s *)` | `Bash(curl -s *)` |
| `PowerShell` | `PowerShell` |
| `Bash(mise ls *)`, `Bash(mise plugins *)`, `Bash(mise ls-remote *)`, `Bash(mise install *)`, `Bash(mise use *)` | `Bash(mise *)` (consolidado) |
| `Bash(just all *)` | `Bash(just *)` (alargado) |
| `Bash(gh auth *)`, `Bash(gh secret *)`, `Bash(gh run *)` | `Bash(gh *)` (consolidado) |
| `Bash(gcloud auth *)`, `Bash(gcloud config *)`, `Bash(gcloud projects *)`, `Bash(gcloud artifacts *)`, `Bash(gcloud run *)` | `Bash(gcloud *)` (consolidado) |
| `Bash(netstat -ano)` | `Bash(netstat -ano)` |
| `Bash(findstr "LISTENING")`, `Bash(findstr ":9099 ...")` | `Bash(findstr *)` (consolidado) |
| `Bash(where.exe grep *)`, `Bash(where.exe wc *)` | `Bash(where.exe *)` (consolidado) |

Adicionado como novo (necessário para debugar/testar hooks):
- `Bash(node *)` — invocar scripts Node manualmente quando necessário

Removidos sem migração (artefatos de uma única sessão ou paths de máquina):
- `Bash(echo "EXIT:$?")`, `Bash(echo "exit: $?")` — artefatos de debug
- `Bash(python -c ...)` com YAML — one-time
- `Bash(node -e ...)` com path hardcoded — one-time
- `Bash(cat "/c/Users/Liz/AppData/Local/Temp/...")` — path de máquina
- `Read(//c/Users/Liz/AppData/Local/Temp/...)` — path de máquina
- `Bash(ls "/c/Users/Liz/.claude/.../memory/")` — path de máquina
- `Read(//c/Users/Liz/.claude/.../memory//**)` — path de máquina
- `Bash(nslookup devinha.jassg.ca)`, `Bash(nslookup evinha.jassg.ca)` — one-time
- `Bash(findstr ":9099 :8080 :5173 :8081 :4000")` — coberto por `Bash(findstr *)`
- `Bash(where java *)` — verificação de Java já foi one-time (bootstrap concluído); coberto por `Bash(where.exe *)` se necessário novamente

Após migração, `settings.local.json` fica com `allow: []` (skeleton para overrides futuros de máquina).

### DA-8: Path do hook command — relativo ao projeto

O Claude Code executa hooks com CWD = raiz do projeto. `"command": "node .claude/hooks/spec-archive-gate.mjs"` funciona porque o path é relativo à raiz. Pré-requisito: `node` deve estar no PATH quando Claude Code é iniciado — garantido pelo `mise` que pina a versão de Node.

### DA-9: Resolução dos open questions do Analyst

| Questão | Decisão |
|---|---|
| Como verificar STATE.md "nesta sessão"? | `git status --porcelain` (uncommitted) OR `git log --since="12h"` (commits recentes). Qualquer um suficiente. |
| Hook cobre apenas Bash ou também Write? | **Ambos.** Bash via regex `mv|cp|mkdir`; Write via check de `file_path`. Mesmo script, dois matchers em settings.json. |

---

## Arquivos a criar

| Arquivo | Propósito |
|---|---|
| `.claude/agents/README.md` | Placeholder: propósito, quando adicionar agent, formato |
| `.claude/hooks/spec-archive-gate.mjs` | Hook PreToolUse — archive gate |
| `.claude/hooks/emulator-guard.mjs` | Hook PreToolUse — emulator guard |
| `.claude/settings.json` | Permissions baseline + hook wiring |

## Arquivos a modificar

| Arquivo | Mudança |
|---|---|
| `.claude/settings.local.json` | Remover entradas migradas para settings.json; resultado: `allow: []` |
| `specs/STATE.md` | Adicionar AD-018; atualizar "Próxima entrada disponível" para AD-019, B-001, L-001 |

---

## Dependências entre steps

```
Step 1 (agents/README.md)      — independente
Step 2 (spec-archive-gate)     — independente
Step 3 (emulator-guard)        — independente
Step 4 (settings.json)         — depende de 2 e 3 (referencia os hook scripts)
Step 5 (settings.local.json)   — depende de 4 (sabe o que migrou)
Step 6 (smoke: archive gate)   — depende de 2 e 4 (script + wiring)
Step 7 (smoke: emulator guard) — depende de 3 e 4 (script + wiring)
Step 8 (STATE.md)              — independente; por convenção roda após os smoke tests
Step 9 (status.json)           — depende de todos os anteriores (wrap-up)
```

## Oportunidades de paralelização

- **Steps 1, 2, 3** são completamente independentes — podem ser escritos em paralelo
- **Steps 4 e 5** devem rodar em sequência após 2 e 3
- **Steps 6 e 7** podem rodar em paralelo entre si, mas após 4 e 5
- **Step 8** é independente mas sequenciado por convenção após os smoke tests (confirma o que vai no AD-018)
- Lock de arquivo: nenhum step toca o mesmo arquivo que outro (sem risco de conflito)

---

## Por que NÃO houve decisão X

**Por que não usar Python para os hooks?**
AD-014 decidiu Node `.mjs` para esta fase. Node já está pinado no `mise.toml`; Python não está no projeto. Adicionar Python só para hooks criaria dependência nova sem benefício.

**Por que não cobrir `Bash(Edit)` no archive gate?**
Edit modifica arquivo existente — não cria arquivo em `specs/archive/`. Write cria. Os dois únicos caminhos de archivamento são Bash (`mv`) e Write (criar arquivo direto). Edit não é um vetor de archivamento.

**Por que `git log --since="12h"` e não verificar o transcript da sessão?**
O transcript path é entregue pelo Claude Code no JSON do hook (`transcript_path`), mas parsear o transcript para saber se STATE.md foi editado é frágil e acoplado ao formato interno do Claude Code. `git log` é estável e suficiente.

---

## Riscos para o Critic revisar

1. **Archive gate dispara em arquivo avulso** (`mv file.md specs/archive/file.md`), não só em diretórios de feature. Comportamento **aceito**: forçar atualização do STATE.md antes de qualquer escrita em `specs/archive/` é correto mesmo para arquivos avulsos. Documentado no código com comentário. Surfaced pelo Eval (2026-05-24).

2. **Hook falha se `git` não está em PATH** quando Claude Code é iniciado. Raro no ambiente de desenvolvimento (git está sempre disponível), mas possível em ambiente CI. Mitigado por falha aberta (exit 0) no catch.

3. **`just api` invoca `go run ./cmd/server` internamente** via recipe. O emulator guard recebe o comando `just api`, não o `go run` expandido — então não dispara. Comportamento correto: `just api` injeta as vars, então o backend não vai para prod.

4. **Janela de 12h é arbitrária.** Se alguém trabalha por mais de 12h sem commitar, um commit anterior a STATE.md ficará fora da janela e o gate pode bloquear indevidamente. Mitigado por: (a) verificação de uncommitted changes não tem janela; (b) 12h cobre sessões típicas.

5. **`process.env.FIRESTORE_EMULATOR_HOST` no hook reflete o ambiente do Claude Code**, não o ambiente do shell onde o comando Bash vai rodar. Se o usuário abre Claude Code sem a var e depois seta em outro terminal — o hook não vê a mudança. Mitigado por: a mensagem de bloqueio orienta a usar `just api`, que sempre injeta corretamente.

6. **Emulator guard falso positivo em pipe-tests** (surfaced pelo Eval, 2026-05-24): a regex original `/\bgo\s+run\b.*\bcmd\/server\b/` batia em `echo '{"command":"go run ./cmd/server"}' | node ...`, bloqueando o próprio smoke test. **Resolvido** na implementação: regex atualizada para `/(?:^|&&|\|\||;)\s*(?:[A-Z_]+=\S+\s+)*go\s+run\s+.*\bcmd\/server\b/` — só bate em `go run` no início de um segmento de comando, não dentro de strings.

---

## Architect Checklist

- [x] Abordagem cabe inteiramente na camada de config do Claude Code (sem toque em Go/Svelte)
- [x] Formato do stdin de hook definido (JSON via process.stdin)
- [x] Regex de detecção definidas para ambos os hooks (com racionalização)
- [x] Estratégia de verificação STATE.md definida (git status OR git log 12h)
- [x] Cross-platform confirmado (Node.js APIs, sem shell-specific constructs)
- [x] Dependências entre steps mapeadas
- [x] Oportunidades de paralelização identificadas
- [x] Riscos listados para o Critic (5 riscos identificados)
- [x] Open questions do Analyst resolvidas (DA-9)
- [x] settings.json permissions mapeadas com tabela de migração completa
