set windows-shell := ["pwsh.exe", "-NoLogo", "-NoProfile", "-Command"]

# Vars de emulator (AD-011): `export` do just é shell-agnóstico — funciona em sh e pwsh,
# diferente de `$env:VAR=...` (pwsh-only). Setá-las globalmente é o default seguro:
# Admin SDK sem elas escreve silenciosamente em prod. go test injeta-as via estas;
# integration skipa se o emulador estiver offline.
export FIRESTORE_EMULATOR_HOST := "localhost:8080"
export FIREBASE_AUTH_EMULATOR_HOST := "localhost:9099"

# --- Onboarding ---

# Idempotente: pode rodar de novo a qualquer momento (re-clone, worktree nova, bump de tool).
# `mise exec --` nos dois últimos passos é deliberado — esta é a única recipe que roda
# ANTES de o mise estar ativado no shell. O resto do justfile pode assumir ativação; esta
# não pode, ou `npm`/`lefthook` não resolvem num clone recém-feito.
# `lefthook install` é por-clone, não por-máquina, e sua ausência não tem sintoma: sem ele
# `git commit` segue funcionando, só que sem gofmt, gitleaks nem conflict-check (incidente
# de 2026-08-15, commit efc9a43). É por isso que ele vive aqui e não na cabeça de ninguém.
# Não cobre `backend/.env` nem `frontend/.env.development.local` — ver LOCAL_DEV.md §2-3.
# Prepara um clone novo: runtimes, deps do frontend e hooks do git.
setup:
    mise install
    mise exec -- npm --prefix frontend ci
    mise exec -- lefthook install

emulators:
    firebase emulators:start --project test-evinha

api:
    cd backend && go build -o bin/server.exe ./cmd/server && ./bin/server.exe

dev:
    cd frontend && npm run dev

all:
    npm --prefix frontend exec -- concurrently --names "emu,api,dev" --prefix-colors "magenta,cyan,green" --kill-others-on-fail "just emulators" "just api" "just dev"

# Verifica as portas da stack de dev (emu+api+frontend) numa passada. `just stack --wait` pola até subir.
stack *ARGS:
    node scripts/stack-status.mjs {{ARGS}}

# --- Backend checks ---

vet:
    cd backend && go vet ./...

test:
    cd backend && go test -p 1 ./...

cover:
    cd backend && go test -p 1 -cover ./...

# Confere que o FROM do backend/Dockerfile tem o mesmo Go MAJOR.MINOR do mise.toml (o CI roda o mesmo guarda).
check-go-docker:
    node --test scripts/check-dockerfile-go.test.mjs
    node scripts/check-dockerfile-go.mjs

# Use quando `just test` passar verde e você quiser saber se passou de verdade:
# sem emulador, `test` pula ~41% da suíte e ainda sai com código 0.
# O CI roda este mesmo comando com EVINHA_REQUIRE_EMULATOR=1 por cima; aqui a var é
# dispensável, porque `emulators:exec` já garante o emulador de pé (e setá-la de
# forma shell-agnóstica exigiria `export` global, que tornaria `just test` estrito).
# `-count=1` desliga o cache de teste: o skip por emulador offline depende de rede, que o
# cache do Go não enxerga, e as vars de emulador são as mesmas nos dois recipes — sem ele,
# um `just test` anterior (sem emulador) deixa resultados "(cached)" com a suíte pulada
# que este recipe repetiria como verde (verificação Windows, 2026-10-09).
# Sobe o emulador, roda a suíte inteira contra ele, derruba no fim.
test-emu:
    firebase emulators:exec --project test-evinha 'cd backend && go test -count=1 -p 1 ./...'

# Gate do backend: vet + test.
be: vet test

# --- Frontend checks ---

lint:
    cd frontend && npm run lint

check:
    cd frontend && npm run check

build:
    cd frontend && npm run build

test-web:
    cd frontend && npx vitest run

# Gate do frontend: lint + check + build.
web: lint check build

# --- Vulnerabilidades em dependências ---
# Nome `vuln`, não `audit`: neste projeto "audit" é a coleção de auditoria de
# mutações (CLAUDE.md, backend-go.md §6). Colidir os dois termos no justfile
# tornaria `just audit` ambíguo entre "escanear CVEs" e "algo com o audit log".

# govulncheck faz reachability analysis: só reporta CVE que o código realmente
# alcança, não tudo que está no go.mod.
# CVEs alcançáveis pelo código do backend.
vuln-api:
    cd backend && govulncheck ./...

# `--omit=dev` porque o SPA só entrega ao browser o que está em `dependencies`.
# Para as devDependencies (vite, vitest, playwright), rodar `npm audit` cru em frontend/.
# CVEs nas deps que chegam ao browser.
vuln-web:
    cd frontend && npm audit --omit=dev

# Gate de segurança: backend + frontend. Para no primeiro que falhar (idem `be`/`web`).
vuln: vuln-api vuln-web

# --- Importador de dados reais (specs/archive/2026-09-05-importacao-dados-reais-2026, fonte Google Sheets desde
# specs/archive/2026-09-27-importador-fonte-google-sheets) ---

# Lê as 3 fontes (Google Sheets, via dados-reais/fontes.json) para o EMULADOR. Nuvem e produção não
# têm recipe — ver Architect.md §D1: o `export` global deste justfile é de arquivo inteiro, então
# qualquer recipe herdaria FIRESTORE_EMULATOR_HOST setada, e um `just importar --producao` falaria
# com o emulador enquanto a operadora acredita escrever em produção. Os comandos crus de
# --nuvem/--producao vivem no runbook (.claude/procedures/IMPORTACAO_DADOS_REAIS.md).
# `--raiz` não é opcional aqui: toda recipe de backend faz `cd backend`, e sem ele a ferramenta
# procuraria `fontes.json` e os relatórios em backend/dados-reais/, que não cai na camada 1 do
# .gitignore (R1-B5) — não mais as planilhas em si, que a fonte viva substituiu por completo
# (AD-058). A recipe em si não muda: repassa `*ARGS` e `--raiz`, e `just` herda o resto do
# ambiente do shell — só as duas vars de emulador acima são exportadas globalmente, então
# EVINHA_CREDENCIAL_GOOGLE_SHEETS exportada uma vez no shell atravessa sem mais nada.
importar *ARGS:
    cd backend && go run ./cmd/importar --raiz "{{justfile_directory()}}" {{ARGS}}

# --- Migração de contatos (specs/archive/2026-11-28-telefone-padrao-busca-final) ---

# Padroniza os contatos/telefones já gravados (E.164) e preenche as chaves de busca, no EMULADOR.
# Sem --aplicar é SIMULAÇÃO: não grava nada. Nuvem (--nuvem) e produção (--producao) NÃO têm recipe,
# pelo mesmo motivo de `importar`: o `export` global deste justfile deixaria FIRESTORE_EMULATOR_HOST
# setada, e um `just migrar-contatos --producao` falaria com o emulador enquanto a operadora
# acredita escrever em produção. Os comandos crus vivem no runbook
# (.claude/procedures/MIGRACAO_CONTATOS.md).
migrar-contatos *ARGS:
    cd backend && go run ./cmd/migrar-contatos {{ARGS}}

# --- E2E (Playwright) ---
# Pré-requisito: `just all` rodando em outro terminal (emulators + api + dev)

# Os browsers (~113 MB) vivem em ~/.cache/ms-playwright, fora do node_modules — `npm ci`
# não os traz, e sem eles o e2e quebra num erro que não menciona browser nenhum (o
# global-setup fala com o emulador de Auth antes de subir qualquer página). Por isso `e2e` e
# `e2e-ui` dependem deste alvo em vez de o runbook pedir que alguém lembre: re-executar com
# os browsers já presentes custa 0,8s. Ver testing.md §7 — em NixOS o binário baixado NÃO
# executa (libglib ausente no nix-ld) e precisa dos browsers do nixpkgs.
# Instala browsers do Playwright (idempotente).
e2e-install:
    cd frontend && npx playwright install chromium

# Roda todos os testes E2E
e2e: e2e-install
    cd frontend && npx playwright test

# Reproduz o job `E2E` do CI: sobe emuladores + api + dev server, roda a suíte, derruba
# tudo. Está para o `e2e` como o `test-emu` está para o `test` — self-contained, não exige
# `just all` noutro terminal, e falha se as portas 5173/5172 já estiverem ocupadas em vez de
# rodar contra a stack alheia. Script em Node (scripts/e2e-ci.mjs): roda igual em Linux e no Windows nativo, sem bash.
# Sobe a stack inteira sozinho e roda o E2E como o CI roda.
e2e-ci: e2e-install
    firebase emulators:exec --project test-evinha 'node scripts/e2e-ci.mjs'

# Abre o Playwright UI (modo interativo)
e2e-ui: e2e-install
    cd frontend && npx playwright test --ui

# Gera código de teste via codegen (útil ao criar novos testes)
e2e-codegen:
    cd frontend && npx playwright codegen http://localhost:5173
