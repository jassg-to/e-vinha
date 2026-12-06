# Git Workflow — Convenções

> Convenções de branches, GitHub Environments, preview channels e deploy CI/CD. Este arquivo é canônico para o domínio. `CLAUDE.md` mantém apenas índice + invariantes que sangraram (se aplicável) + convenções gerais. Histórico: AD-017 → AD-020 → AD-025. Implementação em `.github/workflows/`. Provisionamento one-time: [GITHUB_ENVIRONMENTS.md](../procedures/GITHUB_ENVIRONMENTS.md).

## 1. Branches → environments

| Branch | Environment | Projeto Firebase | URL | Workflow |
|---|---|---|---|---|
| `develop` | — (playground) | — | — | **nenhum** |
| `test` | `test` | `test-evinha` | testinha.jassg.ca | `test.yaml` → `deploy.yaml` |
| `main` | `prod` | `evinha-6fc89` | evinha.jassg.ca | `prod.yaml` → `deploy.yaml` |
| PR → `main` | `test` | `test-evinha` | preview channel `pr-N` | `preview.yaml` |

Três estágios: **`develop`** (playground — push não dispara nada), **`test`** (gate de staging), **`main`** (prod). Promoção canônica linear `develop → test → main`; `develop` e `test` aceitam push direto, `main` é o único PR-gated (proteção aplicada em 2026-12-05, 5 required checks, sem linear history e com `strict` off — desvios explicados em [BRANCH_PROTECTION.md](../procedures/BRANCH_PROTECTION.md) §3).

Cada branch é dona exclusiva do seu environment. **Não fazer deploy cross-branch** (AD-012). Não existe branch `dev` nem projeto `evinha-dev` — aposentados na migração AD-025 (eram a branch de trabalho + staging anteriores).

## 2. Preview channel — URL pattern

Firebase Hosting forma URLs como:

```
https://{siteId}--{channelId}-{hash}.web.app
ex: https://test-evinha--pr-1-dg913n9j.web.app
```

O `{siteId}` vem **primeiro**, daí `CORS_PREVIEW_PREFIX=https://test-evinha--` (com `https://` e `--` finais). O `{siteId}` é o do Hosting de `test-evinha` — **conferir o siteId real** no provisionamento ([GITHUB_ENVIRONMENTS.md](../procedures/GITHUB_ENVIRONMENTS.md) Passo 9); se o projeto ganhou sufixo, o prefixo rastreia o siteId, não o custom domain. O hash do Firebase é variável — suffix matching sozinho não funciona.

Preview channels sobem só em **PRs cuja base é `main`** (revisão visual final antes de prod), no projeto `test-evinha`. Cleanup ao fechar o PR (`cleanup` job em `preview.yaml`):
```bash
firebase hosting:channel:delete pr-$PR_NUMBER --project test-evinha --force
```
```powershell
# PowerShell (manual, fora do CI): $PR_NUMBER vira variável PowerShell
$PR_NUMBER = 123
firebase hosting:channel:delete "pr-$PR_NUMBER" --project test-evinha --force
```
O canal sobe com `firebase hosting:channel:deploy pr-$PR_NUMBER --expires 7d` (CLI direta, AD-078). Não tentar apagar canal encurtando `--expires`: quem remove é o `hosting:channel:delete` do `cleanup`.

## 3. Deploy — autenticação única (uma SA por ambiente)

Cada ambiente tem **uma** SA de deploy: `evinha-deploy@evinha-6fc89` em prod e `deploy@test-evinha` em test (nome histórico, ver nota do Passo 8 do runbook). Papéis mínimos: `run.admin`, `artifactregistry.writer`, `firebasehosting.admin`, `firebaserules.admin`, `datastore.indexAdmin`, `serviceusage.serviceUsageConsumer`, e `iam.serviceAccountUser` **só** na SA de runtime `evinha-api@`. O backend roda como `evinha-api@<project>` (`datastore.user` + `firebaseauth.viewer`; o segundo é pré-requisito do deploy de código que checa revogação de token, senão toda request dá 401 — AD-077), nunca como a SA default do Compute. Sem `firebase.admin` nem `serviceAccountTokenCreator` (AD-077; runbook em [GITHUB_ENVIRONMENTS.md](../procedures/GITHUB_ENVIRONMENTS.md) Passo 8).

**Sem chave de SA** (AD-078): o job entra no GCP por Workload Identity Federation. `google-github-actions/auth` recebe as variáveis `GCP_WIF_PROVIDER` e `GCP_DEPLOY_SA` do environment e troca o token OIDC do job (exige `permissions: id-token: write` no job) por uma credencial efêmera que age como a SA de deploy. O provedor de cada projeto só aceita este repositório (nome e IDs) no environment do próprio projeto, e prod só a partir da `main`. Setup e diagnóstico em [WORKLOAD_IDENTITY.md](../procedures/WORKLOAD_IDENTITY.md). A mesma credencial (arquivo exportado em `GOOGLE_APPLICATION_CREDENTIALS`) alimenta:

1. `gcloud`/Docker → build/push da imagem + `gcloud run deploy`
2. `firebase deploy --only firestore:rules,firestore:indexes` (ADC)
3. `firebase deploy --only hosting` (`live`) e `firebase hosting:channel:deploy` (preview), via CLI direta: a action `FirebaseExtended/action-hosting-deploy` não aceita credencial federada

Nunca reintroduzir `credentials_json`/chave JSON como fallback: a falha da federação deve quebrar no passo de auth (`token_format: access_token`).

**Não há mais passo de re-autenticação.** A separação anterior em duas SAs (`evinha-cicd@` + `evinha-hosting@`) com re-auth no meio do job foi consolidada (AD-025) — as duas já coexistiam na mesma fronteira de confiança, então a divisão somava manutenção sem reduzir blast radius. Não é a SA de runtime do Cloud Run (Compute Engine default, fora de escopo).

## 4. Workflows — responsabilidades

A sequência de publicação vive uma única vez em **`deploy.yaml`** (reusable, `on: workflow_call`, input `environment`): jobs `validate` (gitleaks + `gofmt`/`go vet`/`go build`/`go test` com emulador + `npm run lint`/`check`/`test`) e `E2E` (suíte Playwright contra a stack inteira, em paralelo com o `validate`) → job `deploy`, que declara `needs: [validate, e2e]` (`environment: ${{ inputs.environment }}`: build/push Docker → `gcloud run deploy` → `firebase deploy` rules/indexes → build frontend → Hosting channel `live`). O job `deploy` declarar `environment` é o que faz o GitHub resolver os secrets/variables do ambiente.

**`test.yaml`** (push em `test`) e **`prod.yaml`** (push em `main`) são callers finos: `uses: ./.github/workflows/deploy.yaml` com `environment: test`/`prod` + `secrets: inherit`. `secrets: inherit` é **necessário** — sem ele o reusable não recebe os secrets.

**`preview.yaml`** (PR com base `main`): jobs `archive-gate`/`secrets`/`backend`/`frontend`/`e2e` (checks `Archive gate`/`Secrets`/`Backend`/`Frontend`/`E2E`) ficam **inline** — NÃO extrair para reusable, senão o GitHub renomeia o context para `caller / job` e quebra branch protection. `build` builda o frontend (`vite build --mode development`, lê `.env.development` repointado para `test-evinha`); `preview`/`cleanup` deployam/removem o channel em `test-evinha` via `environment: test`.

O `build` depende de `archive-gate`/`backend`/`frontend` mas **não** do `E2E`: o preview channel existe para revisão visual e não deve esperar ~15min por um gate que já aparece como check próprio no PR. Bloquear merge é papel da branch protection, não da fila de deploy do preview.

**Valores por-ambiente vêm do GitHub Environment**, nunca de literais no workflow. **Exceção única: `VITE_AMBIENTE`** (marcador de ambiente, AD-074), que deriva do nome do environment (`inputs.environment`, no deploy) ou é o literal `test` (no preview):
- `--set-env-vars` do Cloud Run: `FIREBASE_PROJECT_ID`, `FRONTEND_ORIGINS`, `CORS_PREVIEW_PREFIX` (todos de `vars`).
- Build frontend injeta as **9** `VITE_*` no bloco `env:`: 6× `VITE_FIREBASE_*` de `secrets`, `VITE_API_BASE_URL` de `vars`, `VITE_USE_FIREBASE_EMULATOR: 'false'` constante e `VITE_AMBIENTE: ${{ inputs.environment }}` (`prod`/`test`). `VITE_AMBIENTE` fica **ausente de `.env.production` de propósito**: omissão no `env:` vira "Ambiente não identificado" (ruidoso), nunca prod silencioso. O preview (`preview.yaml`) declara `VITE_AMBIENTE: test`. **Todas obrigatórias** — `npm run build` é `vite build` sem `--mode`, cai no default `production` e carregaria `.env.production` (prod) como base; cada `VITE_*` omitida vaza o valor de prod no build de `test`.

## 5. `CORS_PREVIEW_PREFIX`

```
test: CORS_PREVIEW_PREFIX=https://test-evinha--   (siteId real)
prod: (não setado → vazio)
```

O `corsMiddleware` aceita origin de preview channel se:
- `strings.HasPrefix(origin, cfg.CORSPreviewPrefix)` **E**
- `strings.HasSuffix(origin, ".web.app")`

Ambas as âncoras são necessárias: prefix sozinho aceitaria `https://test-evinha--mal.evil.com`; `.web.app` sozinho aceitaria qualquer site Firebase no mundo. Passar o prefixo vazio em prod é seguro — o middleware guarda `previewPrefix != ""`, então o matching de preview fica desligado.

## 6. Commit com working tree compartilhado — nunca index temporário

O pre-commit do lefthook **esconde tudo que está fora do stage** (patch em `.git/info/lefthook-unstaged.patch` + `git checkout` dos arquivos), roda os hooks e reaplica o patch. "Fora do stage" é relativo ao index **em uso**: com `GIT_INDEX_FILE` apontando para um index temporário montado a partir do HEAD, todo trabalho não commitado de outra sessão vira "unstaged" e é revertido no disco. Se a reaplicação falhar (conflito no `--unidiff-zero`), o patch é apagado e as mudanças somem do working tree.

Incidente real (2026-09-23): commit de uma spec via index temporário, com o working tree carregando a outra spec ainda sem commit — ~99 arquivos voltaram ao HEAD. Recuperado do commit de stash órfão que o lefthook cria (`git fsck --no-reflogs --dangling` → `WIP on <branch>: …` com o horário do commit; `git restore --source=<stash> --worktree -- <arquivos>`).

Regras:
- **Nunca** `GIT_INDEX_FILE` temporário nem `--no-verify` para separar commits. Commitar pelo index real, com os hooks.
- Duas specs misturadas no working tree: **um commit por vez, arquivos inteiros**. Arquivo com trechos das duas vai inteiro no commit de uma delas, e a mensagem registra que leva o trecho da outra.
- Antes de commitar com trabalho alheio no disco, deixar um backup (`git stash create` + `git update-ref refs/backup/<nome> <hash>`, que não mexe no working tree).

## Cross-references

- Decisões aplicáveis: AD-004 (CORS), AD-012 (posse branch→ambiente, região permanente), AD-025 (single SA, GitHub Environments, develop/test/main, test-evinha) em [specs/STATE.md](../../specs/STATE.md)
- Provisionamento one-time: [GITHUB_ENVIRONMENTS.md](../procedures/GITHUB_ENVIRONMENTS.md)
- Este arquivo é canônico para o domínio. `CLAUDE.md` mantém apenas índice + invariantes que sangraram (se aplicável) + convenções gerais. Histórico: AD-017 (criação com débito de duplicação) → AD-020 (trim e inversão de canônico) → AD-025 (dedup via reusable, single SA, três estágios).
- Workflows: [.github/workflows/](../../.github/workflows/)
