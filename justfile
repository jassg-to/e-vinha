set windows-shell := ["pwsh.exe", "-NoLogo", "-NoProfile", "-Command"]

# Vars de emulator (AD-011): `export` do just é shell-agnóstico — funciona em sh e pwsh,
# diferente de `$env:VAR=...` (pwsh-only). Setá-las globalmente é o default seguro:
# Admin SDK sem elas escreve silenciosamente em prod. go test injeta-as via estas;
# integration skipa se o emulador estiver offline.
export FIRESTORE_EMULATOR_HOST := "localhost:8080"
export FIREBASE_AUTH_EMULATOR_HOST := "localhost:9099"

emulators:
    firebase emulators:start --project test-evinha

api:
    cd backend && go build -o bin/server.exe ./cmd/server && ./bin/server.exe

dev:
    cd frontend && npm run dev

all:
    npm --prefix frontend exec -- concurrently --names "emu,api,dev" --prefix-colors "magenta,cyan,green" --kill-others-on-fail "just emulators" "just api" "just dev"

# --- Backend checks ---

vet:
    cd backend && go vet ./...

test:
    cd backend && go test -p 1 ./...

cover:
    cd backend && go test -p 1 -cover ./...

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

# --- E2E (Playwright) ---
# Pré-requisito: `just all` rodando em outro terminal (emulators + api + dev)

# Instala browsers do Playwright (rodar uma vez)
e2e-install:
    cd frontend && npx playwright install chromium

# Roda todos os testes E2E
e2e:
    cd frontend && npx playwright test

# Abre o Playwright UI (modo interativo)
e2e-ui:
    cd frontend && npx playwright test --ui

# Gera código de teste via codegen (útil ao criar novos testes)
e2e-codegen:
    cd frontend && npx playwright codegen http://localhost:5173
