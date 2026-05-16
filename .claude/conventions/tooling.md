# Tooling — Convenções

> Convenções de mise, justfile, Vite env, prettier e lint. Este arquivo é canônico para o domínio. `CLAUDE.md` mantém apenas índice + invariantes que sangraram (se aplicável) + convenções gerais. Histórico: AD-017 → AD-020.

## 1. `mise` para pinning de runtimes

Runtimes são declarados em `mise.toml` na raiz. **Preferir `mise` sobre winget/chocolatey** ao sugerir instalação de toolchains.

> ⚠️ **Bump de versão do Go toca 5 lugares — atualizar todos juntos** (incidente 2026-06-14: `Dockerfile` ficou pra trás num bump 1.25→1.26 e quebrou o build de imagem): `mise.toml`, `backend/go.mod` (diretiva `go`), `.github/workflows/deploy.yaml`, `.github/workflows/preview.yaml` (ambos `go-version`) e `backend/Dockerfile` (`FROM golang:X-alpine`). Node toca: `mise.toml` + os mesmos 2 workflows (`node-version`). Grep o número da versão antiga antes de declarar feito.

```bash
mise install        # instala Java Temurin 21, Go, Node conforme mise.toml
java -version       # verificar — JDK 17+ obrigatório para Firestore emulator
```

Sintoma se Java faltar: `Error: Could not spawn 'java -version'. Please make sure Java is installed and on your system PATH.` — o emulator de Auth é Node puro e não precisa de Java; a falha só aparece ao subir Firestore.

## 2. `justfile` recipes

```
just emulators   → firebase emulators:start (auth + firestore); injeta Java via mise
just api         → cd backend && go run ./cmd/server; injeta FIRESTORE_EMULATOR_HOST + FIREBASE_AUTH_EMULATOR_HOST
just dev         → cd frontend && npm run dev
just all         → concurrently: emulators + api + dev
```

**Sem as vars de emulator no recipe `api`, o backend conecta silenciosamente em prod.** `just api` injeta as duas. Se invocar `go run ./cmd/server` direto, setar manualmente:

```bash
export FIRESTORE_EMULATOR_HOST=localhost:8080        # linux/macOS
export FIREBASE_AUTH_EMULATOR_HOST=localhost:9099

$env:FIRESTORE_EMULATOR_HOST = 'localhost:8080'      # PowerShell
$env:FIREBASE_AUTH_EMULATOR_HOST = 'localhost:9099'
```

## 3. Vite env precedence — armadilha conhecida

Vite carrega `.env*` nesta ordem (cada posterior sobrescreve o anterior):
1. `.env`
2. `.env.local`
3. `.env.[mode]` ← `vite dev` usa `mode=development`
4. `.env.[mode].local`

**`.env.development` ganha de `.env.local`** — contraintuitivo. Resultado: overrides em `.env.local` são silenciosamente ignorados em `vite dev`.

Convenção do projeto:
- `.env.development` → aponta o Firebase real de `test-evinha` (Cloud Run + Firebase). **Não colocar valores locais aqui** — além do dev local, o job `build` de `preview.yaml` (`vite build --mode development`) lê este arquivo. O CI de **deploy** (`deploy.yaml`) NÃO depende dele: injeta as 8 `VITE_*` pelo bloco `env:` sourçado do GitHub Environment (ver [git-workflow.md](git-workflow.md) §4).
- `.env.development.local` (gitignored) → overrides locais: `VITE_USE_FIREBASE_EMULATOR=true`, `VITE_API_BASE_URL=http://localhost:8081`
- **Não usar `.env.local`** — fica abaixo de `.env.development` na precedência; foi a causa do "login não funciona" em maio/2026

## 4. `.prettierignore` obrigatório

`npm run lint` = `prettier --check . && eslint .`. Sem `.prettierignore` no diretório `frontend/`, prettier flagga 100+ arquivos de build/.svelte-kit e o script vira inútil.

Conteúdo mínimo:
```
build/
.svelte-kit/
coverage/
node_modules/
package-lock.json
*.d.ts
```

## 5. Emulator UI — verificação rápida

`http://localhost:4000` mostra writes do Firestore em tempo real. Se uma operação que você esperava não aparece lá, o backend está falando com prod (vars de emulator não estão setadas).

## 6. Lint frontend

```bash
npm run lint        # prettier --check . && eslint .
npm run check       # svelte-check (TypeScript + Svelte type safety)
npm run build       # confirma zero erros de tipo no build
```

Rodar `lint + build` após qualquer mudança de frontend antes de commitar.

## Cross-references

- Decisões aplicáveis: AD-009, AD-010, AD-011 em [specs/STATE.md](../../specs/STATE.md)
- Este arquivo é canônico para o domínio. `CLAUDE.md` mantém apenas índice + invariantes que sangraram (se aplicável a este domínio) + convenções gerais. Histórico: AD-017 (criação com débito de duplicação) → AD-020 (trim e inversão de canônico).
- Runbook relacionado: [.claude/procedures/LOCAL_DEV.md](../procedures/LOCAL_DEV.md)
