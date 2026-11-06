# Tooling — Convenções

> Convenções de mise, justfile, Vite env, prettier e lint. Este arquivo é canônico para o domínio. `CLAUDE.md` mantém apenas índice + invariantes que sangraram (se aplicável) + convenções gerais. Histórico: AD-017 → AD-020.

## 1. `mise` para pinning de runtimes

Runtimes são declarados em `mise.toml` na raiz. **Preferir `mise` sobre winget/chocolatey** ao sugerir instalação de toolchains.

> ⚠️ **Bump _minor_ de Go toca 3 arquivos — atualizar todos juntos** (incidente 2026-06-14: `Dockerfile` ficou pra trás num bump 1.25→1.26 e quebrou o build de imagem): `mise.toml`, `backend/go.mod` (diretiva `go`) e `backend/Dockerfile` (`FROM golang:X-alpine`). Os workflows **não** são mais sítio de bump: leem o `mise.toml` (ver abaixo). Esquecer o `Dockerfile` agora **falha o CI**: `scripts/check-dockerfile-go.mjs` compara o MAJOR.MINOR do `FROM` com o `go` do `mise.toml` no job `Backend` (PR) e no `Validate` do deploy; conferir local com `just check-go-docker`. Bump de **Node, Java ou firebase-tools** = só `mise.toml`. **gitleaks** continua `mise.toml` + os 2 workflows (`curl` + sha256, fora desta mecânica).
>
> **Bump de _patch_ de Go = `mise.toml` + `backend/go.mod`** (constatado no bump 1.26.0→1.26.6 de 2026-08-15). O `Dockerfile` (`golang:1.26-alpine`) segue com tag flutuante e pega o patch de segurança da imagem sozinho; o guarda ignora patch. Mudança de comportamento: antes os workflows usavam tag flutuante e o CI compilava com patch mais novo que o local; agora o CI usa exatamente a versão do `mise.toml`, então **patch de segurança de Go/Node no CI exige editar o `mise.toml`**. Grep continua sendo o gate.

**O CI lê o `mise.toml`.** A composite `.github/actions/mise-toolchain` (sobre `jdx/mise-action`) instala só o subconjunto de ferramentas que o job pede (`tools: go node java npm:firebase-tools`) e confere que o PATH aponta para elas (`verify-path.sh`). Ferramenta nova no `mise.toml` não entra no CI até alguém pô-la no `tools` de um job e no mapa de binários do `verify-path.sh`. Spec: AD-076.

### `mise.toml` × `package.json` — onde cada coisa entra

Pergunta recorrente ("`vite: command not found`, põe no mise?"). A linha divisória:

| Vai no `mise.toml` | Vai no `package.json` |
|---|---|
| Runtimes (`go`, `node`, `java`) | Tudo que o app importa |
| CLIs de infra que precisam existir **antes** do `npm ci` — `firebase-tools`, `gitleaks`, `lefthook`, `govulncheck` | Tudo que os scripts de `npm run` invocam (`vite`, `svelte-check`, `eslint`, `prettier`, `vitest`) |

**Regra prática: se aparece num `import`, é `package.json`. Se é pré-requisito para rodar o `package.json`, é `mise.toml`.**

Por que não duplicar: `vite` já está pinado em `frontend/package.json` **e** no `package-lock.json`. Um terceiro pin no mise dessincroniza no primeiro `npm update`, e nem seria usado — SvelteKit e os plugins de `vite.config.ts` importam o `vite` como módulo de `node_modules` de qualquer jeito, então o binário do mise ficaria por fora, só confundindo o diagnóstico.

`npm:firebase-tools` é a exceção que confirma a regra: sobe emulators e faz deploy, não é importado pelo app, e precisa funcionar num checkout sem `node_modules` (CI antes do install, `just emulators` em clone limpo).

```bash
mise install        # instala Java Temurin 21, Go, Node conforme mise.toml
java -version       # verificar — JDK 17+ obrigatório para Firestore emulator
```

**`mise activate` vs. shims — importa para os git hooks.** O mise resolve ferramentas de dois jeitos: `mise activate` (injeta os diretórios de instalação no PATH via hook de prompt, só dentro da shell interativa) e os **shims** (diretório estático em `~/.local/share/mise/shims`, criado pelo `mise install`, que funciona sem ativação nenhuma). Quem usa só `activate` tem as ferramentas no terminal e **não** as tem em processos que não descendem dele. Isso atinge o `lefthook`: o binário dele é achado por caminho absoluto embutido no hook e sempre roda, mas os comandos declarados no `lefthook.yaml` (`gitleaks`, `gofmt`, `npx`) resolvem pelo PATH de quem chamou o `git` — commit pelo painel do VSCode ou por script morre com `command not found`. Falha fechada (o commit é bloqueado, não passa sujo), mas o erro parece bug do hook. Contorno no repo: `mise exec -- git commit`. Conserto de verdade é na máquina, pondo o dir de shims no PATH da sessão — fora do escopo deste repositório, mas é a causa quando o sintoma aparece.

Sintoma se Java faltar: `Error: Could not spawn 'java -version'. Please make sure Java is installed and on your system PATH.` — o emulator de Auth é Node puro e não precisa de Java; a falha só aparece ao subir Firestore.

## 2. `justfile` recipes

```
just emulators   → firebase emulators:start (auth + firestore); injeta Java via mise
just api         → cd backend && go run ./cmd/server; injeta FIRESTORE_EMULATOR_HOST + FIREBASE_AUTH_EMULATOR_HOST
just dev         → cd frontend && npm run dev
just all         → concurrently: emulators + api + dev
just stack       → node scripts/stack-status.mjs: probe TCP das portas da stack (dev 5173, api 5172, firestore 8080, auth 9099, UI 4000); exit 0 sse os core estão de pé. `just stack --wait` pola até subir (substitui o loop manual de ss/curl ao preparar o E2E)
```

**Sem as vars de emulator no recipe `api`, o backend conecta silenciosamente em prod.** `just api` injeta as duas. Se invocar `go run ./cmd/server` direto, setar manualmente:

```bash
# linux/macOS/git-bash
export FIRESTORE_EMULATOR_HOST=localhost:8080
export FIREBASE_AUTH_EMULATOR_HOST=localhost:9099
```

```powershell
# PowerShell (vale para a sessão inteira até fechar o terminal)
$env:FIRESTORE_EMULATOR_HOST = 'localhost:8080'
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
- `.env.development.local` (gitignored) → overrides locais: `VITE_USE_FIREBASE_EMULATOR=true`, `VITE_API_BASE_URL=http://localhost:5172`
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
