# LOCAL DEV SETUP

> Setup completo de ambiente de desenvolvimento local.
> Status: PENDING (atualizar para COMPLETED ao rodar pela primeira vez com sucesso)

---

## Pré-requisitos

- `git` instalado
- `mise` instalado ([mise.jdx.dev](https://mise.jdx.dev)) — gerenciador de runtimes cross-platform
- `gcloud` CLI instalado e autenticado (`gcloud auth login`)
- `firebase login` feito (o binário `firebase-tools` vem do `mise install` — ver passo 1; não precisa instalar global)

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

**Sintoma se pulado:** push para `test` ou `main` cai no CI sem ter passado lint/check local — o run remoto fica vermelho e você descobre 2-3 minutos depois. (Push em `develop` é playground e não dispara CI.)

**Bypass de emergência** (hotfix): `git push --no-verify` — o CI ainda enforça os mesmos gates em PR (defesa em profundidade).

### 2. Configurar `frontend/.env.development.local`

Criar `frontend/.env.development.local` (gitignored — **nunca commitar**):

```bash
# linux/macOS
cat > frontend/.env.development.local << 'EOF'
VITE_USE_FIREBASE_EMULATOR=true
VITE_API_BASE_URL=http://localhost:8081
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
VITE_USE_FIREBASE_EMULATOR=true
VITE_API_BASE_URL=http://localhost:8081
VITE_FIREBASE_API_KEY=<valor do projeto test-evinha>
VITE_FIREBASE_AUTH_DOMAIN=<valor do projeto test-evinha>
VITE_FIREBASE_PROJECT_ID=test-evinha
VITE_FIREBASE_STORAGE_BUCKET=<valor>
VITE_FIREBASE_MESSAGING_SENDER_ID=<valor>
VITE_FIREBASE_APP_ID=<valor>
'@ | Set-Content frontend/.env.development.local
```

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
| `Error: Could not spawn 'java -version'` | Java não instalado | `mise install` e verificar `java -version` |
| `lefthook: command not found` | Lefthook não instalado | `mise install` (re-roda) ou ver `mise.toml` |
| `auth/configuration-not-found` no browser | `.env.local` sobrescrevendo `.env.development.local` | Deletar `.env.local`; usar `.env.development.local` |
| Escrita não aparece no Emulator UI `localhost:4000` | Vars de emulator não setadas no backend | Usar `just api` em vez de `go run` direto |
| Login funciona mas dados vão para prod | Mesmo que acima | Verificar `FIRESTORE_EMULATOR_HOST` no processo do backend |
| `auth/unauthorized-domain: localhost` | Identity Platform não configurado | Ver `FIREBASE_AUTH_SETUP.md` |

---

## Cross-references

- AD-009, AD-010, AD-011 em [specs/STATE.md](../../specs/STATE.md)
- [.claude/conventions/tooling.md](../conventions/tooling.md) — tooling do repositório (mise, justfile, prettier, lint)
- [CLAUDE.md](../../CLAUDE.md) "Invariantes que sangraram" (Vite env) + [.claude/conventions/tooling.md](../conventions/tooling.md) §3 — variáveis de ambiente do frontend
- [CLAUDE.md](../../CLAUDE.md) "Invariantes que sangraram" (Admin SDK) + [.claude/conventions/firebase.md](../conventions/firebase.md) §2 + [.claude/conventions/tooling.md](../conventions/tooling.md) §1 (Java) — emuladores Firebase
- [CLAUDE.md](../../CLAUDE.md) "Invariantes que sangraram" (Admin SDK) — backend em dev local (env vars do Admin SDK)
- [FIREBASE_AUTH_SETUP.md](FIREBASE_AUTH_SETUP.md) — se `auth/configuration-not-found`
- [FIRESTORE_BOOTSTRAP.md](FIRESTORE_BOOTSTRAP.md) — se o projeto Firebase é novo
