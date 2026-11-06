# LOCAL DEV SETUP

> Setup completo de ambiente de desenvolvimento local.
> Status: **VALIDADO** em 2026-08-15, num clone limpo em máquina recém-formatada (Linux/NixOS).
> Exercitados de ponta a ponta: passos 1 a 6, emuladores de pé, suíte Go completa (615 passes, 0 skips), `lint`/`check`/`build`/`test-web` do frontend.
> **Não** exercitados nessa validação: passo 1.5 (`lefthook install` — foi pulado, ver sintoma abaixo) e a seção *Verificação* (login no browser).

---

## Pré-requisitos

- `git` instalado
- `mise` instalado ([mise.jdx.dev](https://mise.jdx.dev)) — gerenciador de runtimes cross-platform
- **Windows:** PowerShell 7 (`pwsh.exe`) obrigatório e sem WSL — ver [Windows nativo](#windows-nativo-powershell-7-sem-wsl)
- `firebase login` feito (o binário `firebase-tools` vem do `mise install` — ver passo 1; não precisa instalar global)
- `gcloud` CLI — **não é necessário para o loop local**. Emuladores, backend, frontend e a suíte inteira rodam sem ele (validado em 2026-08-15 numa máquina sem `gcloud` instalado). Só é preciso para operações contra o projeto real (inspecionar Firestore de `test-evinha`/prod, Cloud Run). Deixe para quando precisar.

---

## Windows nativo (PowerShell 7, sem WSL)

> Seção **secundária**: o fluxo primário e validado do dia a dia é Linux/NixOS (todo o restante deste runbook). Windows nativo é suportado e verificado sob demanda; nada aqui substitui o fluxo Linux.

O projeto também roda em Windows nativo. O `justfile` usa `set windows-shell := ["pwsh.exe", ...]`, então **PowerShell 7 (`pwsh.exe`) é obrigatório** — o Windows PowerShell 5.1 que vem com o sistema (`powershell.exe`) não serve. Não há bash confiável no Windows nativo (`C:\Windows\System32\bash.exe` é o launcher do WSL), e nenhum script do loop de dev depende dele: o E2E self-contained é `scripts/e2e-ci.mjs` (Node). Checklist de verificação passo a passo: [VERIFICACAO_WINDOWS.md](VERIFICACAO_WINDOWS.md).

### Bootstrap (primeira vez)

```powershell
winget install Microsoft.PowerShell      # PowerShell 7 -> abra o "PowerShell 7" / pwsh daqui em diante
winget install Git.Git
winget install jdx.mise
Add-Content $PROFILE 'mise activate pwsh | Out-String | Invoke-Expression'
# feche e reabra o terminal (pwsh)
mise install                              # se falhar por ordem de instalação (npm/go), rode de novo
mise.exe exec -- just setup               # 1ª vez: `just` vem do mise.toml, e o mise ainda não está no PATH desta sessão
```

`mise.exe exec -- just setup` na primeira vez é o chicken-and-egg esperado: o `just` é instalado pelo próprio `mise install`. Depois que o terminal for reaberto com a ativação no `$PROFILE`, `just setup` direto funciona.

**`mise.exe`, não `mise`, antes de `exec --` no pwsh.** O `mise activate pwsh` define uma *função* PowerShell `mise`, e funções do PowerShell consomem o `--` como fim-de-parâmetros: `mise exec -- just setup` vira `mise exec just setup` e falha com `error: the following required arguments were not provided: <COMMAND>...` (ou `unexpected argument '--version'`). O `.exe` chama o binário nativo e o `--` passa intacto. Recipes do `justfile` não sofrem disso (rodam em `pwsh -NoProfile`, sem a função).

Clone em caminho curto (ex.: `C:\dev\evinha`): o limite histórico de 260 caracteres do Windows ainda morde em `node_modules` profundos.

### Armadilhas específicas do Windows

- **Fim de linha.** O repositório tem `.gitattributes` com `* text=auto eol=lf`: o checkout sai em LF mesmo com `core.autocrlf=true`. Sem isso, `npm run lint` (`prettier --check`) reprova todos os arquivos. **Quem clonou antes do `.gitattributes`** precisa renormalizar (ou re-clonar):

  ```powershell
  git add --renormalize .
  git status        # se sobrar modificação só de EOL, commite ou descarte (git restore .)
  ```
- **Firewall.** Na primeira subida o Windows Defender Firewall pergunta se libera o Java (emuladores Firestore/Auth) e o backend Go (`server.exe` / `e2e-server.exe`). Libere para redes **privadas**; negar deixa o processo de pé mas inalcançável, e o sintoma é timeout, não erro.
- **Portas reservadas.** O Windows (Hyper-V, WSL, Docker) reserva faixas de portas dinâmicas e o bind falha com `EACCES`/`EADDRINUSE` mesmo sem ninguém usando. Conferir 8080, 5172, 5173, 9099 e 4000:

  ```powershell
  netsh interface ipv4 show excludedportrange protocol=tcp
  node scripts/stack-status.mjs --free=5173,5172
  ```

  Se alguma porta do projeto cair numa faixa excluída, reiniciar o serviço `winnat` (`net stop winnat; net start winnat`, como administrador) costuma liberar.
- **Browsers do Playwright.** Ficam em `%LOCALAPPDATA%\ms-playwright` (não em `~/.cache`), instalados por `just e2e-install`. Para conferir: `Get-ChildItem $env:LOCALAPPDATA\ms-playwright`.
- **Commit pela GUI/IDE falha fechado.** O painel Git do VSCode (ou qualquer ferramenta que chame `git` sem herdar a shell) não tem o `mise activate` no PATH; o hook do `lefthook` roda `gitleaks`/`gofmt`/`npx` e o commit é **bloqueado** com `command not found`. Não passa sujo, mas confunde. Solução: commitar do terminal, ou pôr o diretório de shims do mise (`%LOCALAPPDATA%\mise\shims`) no PATH do usuário. Na verificação de 2026-10-09 (mise via `winget`) esse diretório **já estava** no PATH do usuário, então a GUI herda as ferramentas; e com o mise fora do PATH o bloqueio foi confirmado (`gofmt: command not found`, `exit status 127`).
- **Ctrl+C no `just all` devolve o prompt cedo (limitação conhecida).** O Windows entrega o Ctrl+C a todos os processos do console ao mesmo tempo: o `just` sai na hora e o prompt reaparece, enquanto o `concurrently` ainda está derrubando emuladores, API e Vite — as mensagens `exited with code ...` chegam depois, por cima do prompt. Funciona (nada fica órfão), só é feio; espere as mensagens antes de subir a stack de novo. Não corrigido: exigiria trocar o `concurrently` por um orquestrador próprio.
- **Pre-push e listas longas.** O lefthook no Windows fatia `{push_files}`/`{staged_files}` longos em várias execuções do mesmo comando (limite de linha de comando). Comando que precisa ver o conjunto inteiro (ex.: o archive gate, que cruza `specs/archive/` com `specs/STATE.md`) não pode receber a lista por argumento — o `archive-gate-mirror` lê o range do stdin do git (`use_stdin: true`).
- **Variáveis de ambiente no PowerShell alteram a sessão inteira.** `$env:VAR='x'` persiste até fechar o terminal (diferente do `VAR=x comando` do bash). Os runbooks que precisam *tirar* as vars de emulador (ex.: [IMPORTACAO_DADOS_REAIS.md](IMPORTACAO_DADOS_REAIS.md)) pedem para reabrir o terminal depois — o `justfile` reexporta as vars de emulador a cada `just`, então reabrir (ou limpar a var) basta.

---

## Caminho rápido

Os passos 1, 1.5 e 1.6 são um comando só:

```bash
just setup      # mise install + npm ci no frontend + lefthook install
```

É idempotente — rodar de novo depois de re-clone, worktree nova ou bump de ferramenta é o esperado, não desperdício. Os passos 2 e 3 (arquivos `.env`) ficam de fora porque pedem segredos que não estão no repo.

Os passos abaixo continuam válidos e explicam **por quê** cada um existe; leia-os na primeira vez, use o `just setup` nas seguintes.

---

## Passos

### 1. Instalar runtimes via mise

```bash
# linux/macOS/PowerShell — comando idêntico
mise install
```

Instala conforme `mise.toml` na raiz: Java Temurin 21, Go, Node, gitleaks, firebase-tools. Verificar:

```bash
java -version       # deve mostrar 21.x
go version
node --version
gitleaks version
firebase --version
```

**Java é obrigatório para o emulator de Firestore** — sem ele, `firebase emulators:start` falha com `Error: Could not spawn 'java -version'`.

### 1.5 Ativar lefthook (Fase C do harness)

O `mise install` do passo anterior já instalou o `lefthook` (pinado em `mise.toml`). Falta plugar nos hooks do git deste clone:

```bash
# linux/macOS/PowerShell — idêntico
lefthook install
```

Cria scripts em `.git/hooks/` (`pre-commit` + `pre-push`) que disparam o `lefthook.yaml` da raiz. Verificar:

```bash
# linux/macOS/git-bash
cat .git/hooks/pre-push     # deve mencionar "lefthook"
```

```powershell
# PowerShell
Get-Content .git/hooks/pre-push   # deve mencionar "lefthook"
```

A partir daí o gate fica em duas camadas:

- **`git commit`** (sequencial, só nos arquivos staged): gofmt `-w`, prettier `--write`, eslint `--fix` — que **corrigem e re-staged** em vez de só reclamar —, gitleaks (secrets) e `git diff --check` (marcadores de conflito). Roda em segundos.
- **`git push`** (paralelo, projeto inteiro): archive-gate-mirror, go vet, npm run check (svelte-check).

Se algum falhar, a operação é bloqueada com mensagem em pt-BR apontando o que fazer.

**Sintoma se pulado:** nenhum. É esse o problema — **`git commit` e `git push` continuam funcionando normalmente, só que sem gate nenhum**. Não há mensagem, aviso ou exit code diferente; um clone sem `lefthook install` é indistinguível de um clone com os hooks passando. Mais adiante, push para `test` ou `main` cai no CI sem ter passado lint/check local, e você descobre 2-3 minutos depois. (Push em `develop` é playground e não dispara CI.)

Aconteceu de verdade em 2026-08-15: máquina recém-formatada, `mise install` feito, este passo pulado, e o commit `efc9a43` entrou em `develop` sem gofmt, gitleaks nem conflict-check terem rodado. É a forma da [L-011](../../specs/STATE.md) aplicada ao ambiente local — gate ausente se apresenta exatamente como gate passando.

**Conferir antes de confiar** (não basta ter rodado `mise install`):

```bash
# linux/macOS/git-bash
ls .git/hooks/pre-push && grep -q lefthook .git/hooks/pre-push && echo "hooks ativos"
```

```powershell
# PowerShell
if (Select-String -Path .git/hooks/pre-push -Pattern lefthook -Quiet) { 'hooks ativos' }
```

Se não imprimir `hooks ativos`, o `lefthook install` não foi feito neste clone. Ele é **por clone**, não por máquina: reformatou, re-clonou ou criou worktree nova → rodar de novo.

**Bypass de emergência** (hotfix): `git push --no-verify`. O que o CI re-enforça e o que não re-enforça, sendo preciso — a frase "o CI cobre os mesmos gates" era falsa antes de 2026-08-15 e continua sendo parcial:

| Gate do hook | Re-enforçado no CI? |
|---|---|
| `gitleaks` (segredos) | **Sim**, desde 2026-08-15, em dois pontos complementares: job `Secrets` do `preview.yaml` varre o **range do PR** (pega segredo que foi adicionado e removido dentro do mesmo PR), e o step `Scan tree for secrets` do `deploy.yaml` varre a **árvore publicada** em push para `test`/`main` |
| `gofmt` | **Sim**, desde 2026-08-15 — step `Go fmt` nos dois workflows. Só verifica, não corrige: falha dizendo `gofmt -w .` |
| `go vet`, `npm run check` | Sim, nos jobs `Backend`/`Frontend` |
| `git diff --check` (marcadores de conflito) | **Não** — mas o build quebra alto se um marcador chegar ao código |

O gitleaks do CI usa a mesma versão (8.18.4) e a mesma config ([.gitleaks.toml](../../.gitleaks.toml)) do hook local, de propósito: se divergissem, um gate barraria o que o outro deixa passar e o vermelho viraria ruído.

E o mais importante: **`develop` não dispara workflow nenhum**. Nessa branch o hook é a única coisa que roda, ponto. O `--no-verify` em `develop` não tem rede de segurança alguma.

### 1.6 Instalar as dependências do frontend

```bash
# linux/macOS/PowerShell — idêntico
npm --prefix frontend ci
```

**O `mise install` não faz isso.** O mise instala runtimes e CLIs de infra (`go`, `node`, `java`, `gitleaks`, `lefthook`, `firebase-tools`, `govulncheck`); as dependências do app vivem em `frontend/package.json` e só chegam via `npm ci` — inclusive o `vite`, que todos os scripts de `npm run` invocam. Sem este passo, `just dev`, `just lint`, `just check`, `just build` e `just test-web` falham todos com `vite: command not found`, que parece problema de toolchain e não é.

Use `ci` e não `install`: respeita o `package-lock.json` exato e não reescreve o lockfile.

O backend não precisa de passo equivalente — `go build`/`go test` baixam os módulos sozinhos na primeira invocação.

### 2. Configurar `frontend/.env.development.local`

Criar `frontend/.env.development.local` (gitignored — **nunca commitar**):

```bash
# linux/macOS
cat > frontend/.env.development.local << 'EOF'
VITE_AMBIENTE=local
VITE_USE_FIREBASE_EMULATOR=true
VITE_API_BASE_URL=http://localhost:5172
VITE_FIREBASE_API_KEY=<valor do projeto test-evinha>
VITE_FIREBASE_AUTH_DOMAIN=<valor do projeto test-evinha>
VITE_FIREBASE_PROJECT_ID=test-evinha
VITE_FIREBASE_STORAGE_BUCKET=<valor>
VITE_FIREBASE_MESSAGING_SENDER_ID=<valor>
VITE_FIREBASE_APP_ID=<valor>
EOF
```

```powershell
# PowerShell
@'
VITE_AMBIENTE=local
VITE_USE_FIREBASE_EMULATOR=true
VITE_API_BASE_URL=http://localhost:5172
VITE_FIREBASE_API_KEY=<valor do projeto test-evinha>
VITE_FIREBASE_AUTH_DOMAIN=<valor do projeto test-evinha>
VITE_FIREBASE_PROJECT_ID=test-evinha
VITE_FIREBASE_STORAGE_BUCKET=<valor>
VITE_FIREBASE_MESSAGING_SENDER_ID=<valor>
VITE_FIREBASE_APP_ID=<valor>
'@ | Set-Content frontend/.env.development.local
```

`VITE_AMBIENTE=local` aciona a faixa "Ambiente local" (AD-074). Sem essa linha o `.env.development` vale e a faixa diz "Ambiente de teste"; o `just e2e` local falha dizendo qual rótulo viu.

Os valores `VITE_FIREBASE_*` estão nos secrets do GitHub Environment `test` (`VITE_FIREBASE_*`) ou no console Firebase do projeto `test-evinha`.

**Não use `.env.local`** (sem mode) — é sobrescrito por `.env.development` na precedência do Vite e foi a causa do "login não funciona" em maio/2026. Sempre use `.env.development.local`.

### 3. Configurar `backend/.env`

```bash
# linux/macOS/PowerShell — idêntico
cp backend/.env.example backend/.env
```

Preencher os valores (FIREBASE_PROJECT_ID, FRONTEND_ORIGINS, etc.) conforme comentários no `.env.example`. `just api` injeta as vars de emulator automaticamente — não precisam estar no `.env`.

### 4. Subir os emuladores

```bash
# linux/macOS/PowerShell — idêntico
just emulators
```

Aguardar `✔ All emulators ready!`. Manter rodando em terminal dedicado.

### 5. Subir o backend

```bash
# Em outro terminal
just api
```

Injeta automaticamente:
- `FIRESTORE_EMULATOR_HOST=localhost:8080`
- `FIREBASE_AUTH_EMULATOR_HOST=localhost:9099`

**Sem essas vars, o backend conecta silenciosamente em prod — zero log, zero erro.**

### 6. Subir o frontend

```bash
# Em outro terminal
just dev
```

Ou subir tudo de uma vez (requer `concurrently` instalado):

```bash
just all
```

### 7. Acessar o app

- **App:** `http://localhost:5173`
- **Emulator UI:** `http://localhost:4000` — confirma writes do Firestore em tempo real

---

## Verificação

1. Abrir `http://localhost:5173` — tela de login deve aparecer
2. Clicar em "Entrar com Google" — deve abrir o emulator de auth (não a conta Google real)
3. Após login, abrir `http://localhost:4000` → Firestore → verificar se o documento `users/{uid}` foi criado
4. Se o documento aparece no Emulator UI: backend está falando com o emulator corretamente ✔

---

## Sintomas de problemas comuns

| Sintoma | Causa | Solução |
|---|---|---|
| `vite: command not found` em qualquer recipe de frontend | `frontend/node_modules` não existe — o `mise install` não instala deps do app | `npm --prefix frontend ci` (passo 1.6) |
| `git commit` passa mas gofmt/gitleaks nunca rodaram | `lefthook install` não foi feito **neste clone** — falha sem sintoma | `lefthook install`; conferir com o `grep` do passo 1.5 |
| Hook **bloqueia** o commit com `gitleaks: command not found` (ou `gofmt`, `npx`) | O `lefthook` se resolve por caminho absoluto embutido no hook e sempre roda, mas os comandos *dentro* do `lefthook.yaml` dependem do PATH de quem chamou o `git`. Com `mise activate` (o modo padrão), esse PATH só existe na shell interativa — commit pelo painel do VSCode, por script ou por outra ferramenta não herda nada | Commitar do terminal, ou pôr `~/.local/share/mise/shims` no PATH da sessão: os shims são estáticos, funcionam sem ativação e o `mise install` já os cria (ver [tooling.md](../conventions/tooling.md) §1). **Falha fechada** — o commit é bloqueado, não passa sujo |
| `Error: Could not spawn 'java -version'` | Java não instalado | `mise install` e verificar `java -version` |
| `lefthook: command not found` | Lefthook não instalado | `mise install` (re-roda) ou ver `mise.toml` |
| `mise install` tenta **compilar** o Node e morre em `./configure: exec: python: not found` (exit 127) | Só em NixOS: o `mise` do nixpkgs traz `all_compile = true` como default de build, então baixa o tarball de *fonte* em vez do binário pré-compilado | `all_compile = false` em `~/.config/mise/config.toml` — a config global sobrepõe o default do binário (`MISE_NODE_COMPILE=0` resolve uma vez só). **Nunca** no `mise.toml` do repo: é config de máquina, e o mecanismo pertence ao repo de config dela, não a este |
| `auth/configuration-not-found` no browser | `.env.local` sobrescrevendo `.env.development.local` | Deletar `.env.local`; usar `.env.development.local` |
| Escrita não aparece no Emulator UI `localhost:4000` | Vars de emulator não setadas no backend | Usar `just api` em vez de `go run` direto |
| Login funciona mas dados vão para prod | Mesmo que acima | Verificar `FIRESTORE_EMULATOR_HOST` no processo do backend |
| `auth/unauthorized-domain: localhost` | Identity Platform não configurado | Ver `FIREBASE_AUTH_SETUP.md` |

---

## Cross-references

- AD-009, AD-010, AD-011 em [specs/STATE.md](../../specs/STATE.md)
- [.claude/conventions/testing.md](../conventions/testing.md) §7 — E2E Playwright: pré-requisito de browsers, armadilhas de diagnóstico e notas por plataforma. Fora do escopo deste runbook, que cobre o loop de dev e não a suíte e2e
- [VERIFICACAO_WINDOWS.md](VERIFICACAO_WINDOWS.md) — checklist manual de verificação em Windows nativo (PowerShell 7)
- [.claude/conventions/tooling.md](../conventions/tooling.md) — tooling do repositório (mise, justfile, prettier, lint)
- [CLAUDE.md](../../CLAUDE.md) "Invariantes que sangraram" (Vite env) + [.claude/conventions/tooling.md](../conventions/tooling.md) §3 — variáveis de ambiente do frontend
- [CLAUDE.md](../../CLAUDE.md) "Invariantes que sangraram" (Admin SDK) + [.claude/conventions/firebase.md](../conventions/firebase.md) §2 + [.claude/conventions/tooling.md](../conventions/tooling.md) §1 (Java) — emuladores Firebase
- [CLAUDE.md](../../CLAUDE.md) "Invariantes que sangraram" (Admin SDK) — backend em dev local (env vars do Admin SDK)
- [FIREBASE_AUTH_SETUP.md](FIREBASE_AUTH_SETUP.md) — se `auth/configuration-not-found`
- [FIRESTORE_BOOTSTRAP.md](FIRESTORE_BOOTSTRAP.md) — se o projeto Firebase é novo
