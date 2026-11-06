# VERIFICAÇÃO EM WINDOWS NATIVO

> Checklist manual de **regressão** para manter o suporte a Windows nativo (PowerShell 7, sem WSL). O ambiente primário e validado é Linux/NixOS; rode este checklist sob demanda (quando a Liz ou outro dev for usar Windows, ou após mudar justfile/scripts/hooks).
> Status: **EXECUTADO 2026-10-09** (Windows 11 Home 26200, PowerShell 7.6.6) — escrito em 2026-10-08 a partir de uma auditoria em NixOS. Falhas encontradas foram corrigidas no mesmo dia e revalidadas (pre-push do archive gate, `mise exec --` no pwsh, cache do `test-emu`, alteração trivial do passo 9). Pendência: só o passo 10 (opcional).
> Ao lado de cada passo, anote **ok / falhou + mensagem** (campo `Resultado:`). A mensagem exata de erro vale mais que "falhou".

**Passos de maior risco de falha** (olhar primeiro se o tempo for curto):

- **Passo 6 — `just lint`:** `prettier --check` reprova tudo se o checkout veio em CRLF (depende do `.gitattributes` do passo 1).
- **Passo 8 — `just e2e-ci`:** primeira execução do `scripts/e2e-ci.mjs` em Windows (`taskkill`, `.exe`, portas, firewall, Playwright).
- **Passo 9 — hooks de git:** `lefthook` chama `gofmt`, `gitleaks`, `npx` pelo PATH; commit pela GUI do VSCode deve **falhar fechado** se o mise não estiver no PATH.

Contexto e explicação das armadilhas: [LOCAL_DEV.md](LOCAL_DEV.md) §Windows nativo.

---

## Pré-requisitos

- Windows 10/11 com `winget`.
- Todos os comandos abaixo em **PowerShell 7** (`pwsh.exe`), não no Windows PowerShell 5.1 (`powershell.exe`).
- Nenhum WSL envolvido. Se `wsl` estiver instalado, não deve ser usado em nenhum passo.

---

## Passos

### 0. Pré-requisitos da máquina

```powershell
$PSVersionTable.PSVersion          # esperado: 7.x
git --version
git config --get core.autocrlf     # normalmente "true" no Git for Windows (o .gitattributes precisa funcionar COM isso)
winget install jdx.mise
Add-Content $PROFILE 'mise activate pwsh | Out-String | Invoke-Expression'
# feche e reabra o terminal (pwsh)
mise --version
```

Resultado: ok — PS 7.6.6, git 2.54.0, mise 2026.4.20 (já instalado via winget; `mise activate` adicionado ao `$PROFILE`). `core.autocrlf` desta máquina = `input`, não `true`.

### 1. Clone em diretório curto e conferência de fim de linha

```powershell
mkdir C:\dev -Force
cd C:\dev
git clone <URL do repositório> evinha
cd evinha
git switch develop

# Nada pode estar em CRLF no working tree (w/crlf). Saída vazia = ok.
git ls-files --eol | Select-String 'w/crlf|w/mixed'

# Scripts e configs não podem ter CR (0 = ok):
(Get-ChildItem scripts/*.mjs, lefthook.yaml, justfile | Where-Object { (Get-Content -Raw $_.FullName) -match "`r" }).Count
git status --short                 # esperado: limpo
```

Se `git ls-files --eol` mostrar `w/crlf`: o `.gitattributes` não foi aplicado (clone feito antes dele?). Corrigir com `git add --renormalize .` e anotar. Um `justfile` ou script com CR quebra o `just`/Node de formas confusas, por isso a segunda conferência.

Resultado: ok — clone existente em `C:\src\evinha` (não `C:\dev`): zero `w/crlf`/`w/mixed`, 0 arquivos com CR. Clone extra de teste com `-c core.autocrlf=true` também limpo → `.gitattributes` funciona com `true`.

### 2. Runtimes via mise

```powershell
mise install          # se falhar por ordem (npm/go), rodar de novo
mise doctor
java -version         # 21.x
go version            # 1.26.x
node --version        # v24.x
gitleaks version      # 8.18.4
firebase --version    # 15.10.0
lefthook version      # 2.1.8
just --version
```

Resultado: ok — Temurin 21.0.11, go 1.26.6, node v24.13.1, gitleaks 8.18.4, firebase 15.10.0, lefthook 2.1.8, just 1.58.0. `mise doctor`: sem problemas (só aviso de versão nova do mise).

### 3. Setup do clone e hook pre-push

```powershell
mise.exe exec -- just setup       # 1ª vez: mise install + npm ci (frontend) + lefthook install
                                  # `mise.exe`, não `mise`: a função criada pelo `mise activate` engole o `--`
Get-Content .git/hooks/pre-push   # deve mencionar "lefthook"
Get-Content .git/hooks/pre-commit # idem
```

Resultado: ok com contorno — **`mise exec -- just setup` falha no pwsh**: `error: the following required arguments were not provided: <COMMAND>...` (o PowerShell consome o `--`). Causa: o `mise activate pwsh` define uma função `mise`, e funções do PowerShell consomem o `--`. **Corrigido:** o comando acima passou a usar `mise.exe` (binário nativo), que funciona. Hooks pre-commit/pre-push instalados pelo lefthook.

### 4. Arquivos de ambiente

```powershell
Copy-Item backend/.env.example backend/.env
# editar backend/.env conforme os comentários do .env.example

@'
VITE_USE_FIREBASE_EMULATOR=true
VITE_API_BASE_URL=http://localhost:5172
VITE_FIREBASE_API_KEY=<valor do projeto test-evinha>
VITE_FIREBASE_AUTH_DOMAIN=<valor do projeto test-evinha>
VITE_FIREBASE_PROJECT_ID=test-evinha
VITE_FIREBASE_STORAGE_BUCKET=<valor>
VITE_FIREBASE_MESSAGING_SENDER_ID=<valor>
VITE_FIREBASE_APP_ID=<valor>
'@ | Set-Content frontend/.env.development.local

git status --short     # os dois arquivos NÃO podem aparecer (gitignorados)
```

**Nunca** `frontend/.env.local` (perde para `.env.development` na precedência do Vite). Valores `<...>` conforme [LOCAL_DEV.md](LOCAL_DEV.md) §2.

Resultado: ok — arquivos já existiam e estão gitignorados; estavam com porta antiga 8081 (backend `PORT` e `VITE_API_BASE_URL`), alinhados para 5172. Sem `frontend/.env.local`. `VITE_FIREBASE_*` vêm do `.env.development` versionado.

### 5. Portas

```powershell
netsh interface ipv4 show excludedportrange protocol=tcp   # 8080, 5172, 5173, 9099, 4000 NÃO podem cair numa faixa listada
node scripts/stack-status.mjs --free=5173,5172             # exit 0 = livres
$LASTEXITCODE
```

Se alguma porta cair em faixa excluída: anotar qual e a faixa (o runbook sugere `net stop winnat; net start winnat` como administrador).

Resultado: ok — faixas excluídas: 5357, 5700, 8884, 50000–50059; nenhuma das nossas portas. `stack-status --free` exit 0.

### 6. Checks sem emulador

```powershell
just vet
just test          # sem emulador, ~41% da suíte é pulada e sai com 0 — esperado aqui
just lint          # RISCO: prettier --check reprova tudo se houver CRLF
just check
just build
just test-web
```

Anotar o resultado de **cada** recipe separadamente.

Resultado: ok — vet, test, lint (prettier sem reclamar de CRLF), check (0 erros/0 warnings), build, test-web (690/690) — todos exit 0.

### 7. Stack de dev

Em **três terminais** (cada um `pwsh`, na raiz):

```powershell
just emulators     # terminal 1 — esperar "All emulators ready!" (firewall do Windows pode perguntar sobre Java: liberar em rede privada)
just api           # terminal 2 — compila bin/server.exe e sobe na 5172 (firewall pode perguntar sobre o server.exe)
just dev           # terminal 3 — Vite na 5173
```

Num quarto terminal:

```powershell
just stack         # esperado: todos os serviços core de pé
```

Abrir `http://localhost:5173` (tela de login) e `http://localhost:4000` (Emulator UI).

Depois derrubar tudo (Ctrl+C nos três) e testar a alternativa de um comando só:

```powershell
just all
# Ctrl+C
Get-NetTCPConnection -LocalPort 5173,5172,8080,9099,4000 -State Listen -ErrorAction SilentlyContinue   # esperado: vazio (nada órfão)
```

Limitação conhecida: o prompt volta **antes** das mensagens `exited with code ...` dos três processos — espere elas aparecerem antes de rodar o `Get-NetTCPConnection`. Se sobrar processo escutando depois disso: anotar a porta e `Get-Process -Id <OwningProcess>`.

Resultado: ok (parcial) — três recipes em processos separados: `just stack` todo verde, 5173 e 4000 respondem 200, API em `:5172`. `just all` também sobe tudo. Parado via kill da árvore (não deu para mandar Ctrl+C real pelo agente): nenhuma porta órfã. Ctrl+C manual no `just all` (Liz, 2026-10-09): funciona, com a limitação conhecida de o prompt voltar antes das mensagens de `exited` — ver LOCAL_DEV.md §Windows nativo. O firebase CLI loga `Authentication Error: ... firebase login --reauth` (login expirado nesta máquina), sem efeito nos emuladores. Nenhum prompt de firewall (tudo em localhost).

### 8. Testes com emulador e E2E

```powershell
just test-emu      # sobe emuladores, roda a suíte Go inteira, derruba
just e2e-install   # browsers do Playwright em %LOCALAPPDATA%\ms-playwright
just e2e           # exige `just all` de pé noutro terminal
just e2e-ci        # RISCO: scripts/e2e-ci.mjs (Node) — self-contained; as portas 5173/5172 têm de estar livres
```

Depois de `just e2e-ci`, conferir que não sobrou nada:

```powershell
Get-NetTCPConnection -LocalPort 5173,5172,8080,9099 -State Listen -ErrorAction SilentlyContinue   # esperado: vazio
Get-Content tmp/e2e-api.log -Tail 20   # logs da api e do vite ficam em tmp/ (e2e-api.log, e2e-dev.log)
```

Resultado: ok — `just test-emu` exit 0; repetido com `go test -count=1` também ok (o primeiro vinha com pacotes `(cached)` reaproveitados do `just test` sem emulador, ou seja, com a suíte pulada). **Corrigido:** o `test-emu` passou a usar `-count=1`. `just e2e` 154/154, `just e2e-ci` 154/154 (5.6 min), sem porta órfã depois, logs em `tmp/`.

### 9. Hooks de git (lefthook)

Numa branch de teste, nunca em `develop`:

```powershell
git switch -c teste/windows-hooks
# comentário num .go e num .ts para exercitar gofmt + prettier + eslint (não use linha em branco: o `git diff --check` reprova)
Add-Content -Path backend/cmd/server/main.go -Value "// teste hooks windows"
Add-Content -Path frontend/src/lib/admin.test.ts -Value "// teste hooks windows"
git add backend/cmd/server/main.go frontend/src/lib/admin.test.ts
git commit -m "teste: hooks no Windows"
```

Esperado no commit: `gofmt`, `frontend-format` (prettier), `frontend-lint` (eslint), `secrets` (gitleaks) e `conflicts` (`git diff --check`) executam sem `command not found`. Anotar qualquer erro de PATH.

```powershell
git push --dry-run origin teste/windows-hooks    # pre-push: go vet + npm run check + archive-gate — os três ✓
```

O `archive-gate-mirror` lê o range do stdin do git (`use_stdin`), não de `{push_files}` — ver [LOCAL_DEV.md](LOCAL_DEV.md) §Windows nativo, *Pre-push e listas longas*.

**Falha fechada pela GUI:** repetir uma alteração trivial e commitar pelo painel Source Control do VSCode (aberto fora do terminal com mise ativado). Esperado: ou funciona (PATH herdado), ou o commit é **bloqueado** com `command not found` — nunca passar sem os checks. Se bloquear, pôr `%LOCALAPPDATA%\mise\shims` no PATH do usuário e repetir (anotar se resolveu). Em 2026-10-09, com mise via `winget`, os shims já estavam no PATH do usuário..

Limpar:

```powershell
git switch develop
git branch -D teste/windows-hooks
git restore --staged . ; git restore .
git status --short     # esperado: limpo
```

Resultado: pre-commit ok / pre-push FALHOU (falso positivo). Commit: gofmt, frontend-format, frontend-lint, secrets, conflicts, area-de-dados rodam sem `command not found`. A alteração sugerida (`Add-Content docs/design.md "`n"`) é reprovada por `git diff --check` (`new blank line at EOF`) e não exercita gofmt/prettier — usei comentário em `.go` + `.ts`. Falha fechada: com mise fora do PATH o commit é bloqueado (`gofmt: command not found`, `exit status 127`); os shims (`%LOCALAPPDATA%\mise\shims`) já estão no PATH do usuário, então a GUI herda. Commit pelo painel Source Control do VSCode (Liz, 2026-10-09): funcionou normalmente, hooks rodaram com o PATH herdado. **Pre-push:** `archive-gate-mirror` bloqueia com `⛔ spec-archive-gate-range: archivamento bloqueado` porque o lefthook no Windows divide `{push_files}` em pedaços de ~7000 caracteres (5 execuções), e os pedaços sem `specs/STATE.md` reprovam. Agravante: branch nova sem upstream cai em `git diff HEAD main` contra o `main` **local** (desatualizado: 804 arquivos). go-vet e frontend-check ok. **Corrigido:** o wrapper `lefthook-prepush-archive-gate.mjs` passou a ler `<ref> <sha> <ref remoto> <sha remoto>` do stdin e chamar o gate com `--base/--head` por ref (branch nova: base = pai do commit mais antigo que nenhum remoto conhece). Revalidado: push de branch nova com archive + STATE ✓; com archive sem STATE ⛔; ref existente idem.

### 10. Importador (opcional)

Só com `dados-reais/fontes.json` e a credencial de leitura do Google Sheets no lugar (ver [IMPORTACAO_DADOS_REAIS.md](IMPORTACAO_DADOS_REAIS.md)). Contra o emulador, com `just emulators` de pé:

```powershell
$env:EVINHA_CREDENCIAL_GOOGLE_SHEETS = 'C:\caminho\para\credencial-leitura.json'
just importar --fonte membros --simular
Remove-Item Env:EVINHA_CREDENCIAL_GOOGLE_SHEETS     # não deixar a credencial na sessão
```

Resultado: pulado — sem `dados-reais/fontes.json` nem credencial nesta máquina.

---

## Verificação

Tudo ok quando os passos 0 a 9 estão marcados ok (o 10 é opcional) e `git status --short` termina limpo. Qualquer falha: copiar a mensagem exata para a Liz/Claude corrigir; não contornar com `--no-verify` nem com `.env.local`.

## Sintomas se faltar

| Sintoma | Causa provável |
|---|---|
| `just lint` reprova centenas de arquivos | CRLF no checkout — `.gitattributes` ausente/não aplicado (passo 1) |
| `just : command not found` na 1ª vez | `just` vem do mise; usar `mise.exe exec -- just setup` (passo 3) |
| `mise exec -- ...` falha com `required arguments were not provided: <COMMAND>` | A função `mise` do `mise activate` engole o `--`; usar `mise.exe exec -- ...` (passo 3) |
| `⛔ spec-archive-gate-range` num push que não toca `specs/archive/` | Gate recebendo lista de arquivos fatiada pelo lefthook; conferir `use_stdin: true` e ausência de `{push_files}` no `archive-gate-mirror` do `lefthook.yaml` (passo 9) |
| Emulador/API sobem mas o browser dá timeout | Firewall do Windows bloqueando Java / `server.exe` (passo 7) |
| `EACCES` / `address already in use` sem processo visível | Porta em faixa reservada (passo 5) |
| Commit pela GUI bloqueado com `command not found` | mise fora do PATH da GUI (passo 9) — falha fechada, esperado |

## Cross-references

- [LOCAL_DEV.md](LOCAL_DEV.md) §Windows nativo — bootstrap e armadilhas
- [.claude/conventions/testing.md](../conventions/testing.md) §7 — E2E (`scripts/e2e-ci.mjs`)
- AD-073 em [specs/STATE.md](../../specs/STATE.md)
