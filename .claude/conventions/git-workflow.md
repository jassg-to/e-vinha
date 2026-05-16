# Git Workflow — Convenções

> Convenções de branches, GitHub Environments, preview channels e deploy CI/CD. Este arquivo é canônico para o domínio. `CLAUDE.md` mantém apenas índice + invariantes que sangraram (se aplicável) + convenções gerais. Histórico: AD-017 → AD-020 → AD-025. Implementação em `.github/workflows/`. Provisionamento one-time: [GITHUB_ENVIRONMENTS.md](../procedures/GITHUB_ENVIRONMENTS.md).

## 1. Branches → environments

| Branch | Environment | Projeto Firebase | URL | Workflow |
|---|---|---|---|---|
| `develop` | — (playground) | — | — | **nenhum** |
| `test` | `test` | `test-evinha` | testinha.jassg.ca | `test.yaml` → `deploy.yaml` |
| `main` | `prod` | `evinha-6fc89` | evinha.jassg.ca | `prod.yaml` → `deploy.yaml` |
| PR → `main` | `test` | `test-evinha` | preview channel `pr-N` | `preview.yaml` |

Três estágios: **`develop`** (playground — push não dispara nada), **`test`** (gate de staging), **`main`** (prod). Promoção canônica linear `develop → test → main`; `develop` e `test` aceitam push direto, `main` é o único PR-gated (enforcement DEFERRED — [BRANCH_PROTECTION.md](../procedures/BRANCH_PROTECTION.md)).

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
Não usar `action-hosting-deploy@v0` com `expires: 0d` — workaround não-documentado.

## 3. Deploy — autenticação única (uma SA por ambiente)

Cada ambiente tem **uma** SA de deploy, `evinha-deploy@<project>`, com a união dos papéis (`run.admin`, `artifactregistry.writer`, `iam.serviceAccountUser`, `firebase.admin`, `firebasehosting.admin`, `iam.serviceAccountTokenCreator`). A mesma chave (secret `DEPLOY_SA_KEY` do environment) alimenta:

1. `google-github-actions/auth` → build/push Docker + `gcloud run deploy`
2. `firebase deploy --only firestore:rules,firestore:indexes` (via ADC da mesma auth)
3. `firebaseServiceAccount` do `action-hosting-deploy` (Hosting)

**Não há mais passo de re-autenticação.** A separação anterior em duas SAs (`evinha-cicd@` + `evinha-hosting@`) com re-auth no meio do job foi consolidada (AD-025) — as duas já coexistiam na mesma fronteira de confiança, então a divisão somava manutenção sem reduzir blast radius. Não é a SA de runtime do Cloud Run (Compute Engine default, fora de escopo).

## 4. Workflows — responsabilidades

A sequência de publicação vive uma única vez em **`deploy.yaml`** (reusable, `on: workflow_call`, input `environment`): job `validate` (`go vet`/`go build`/`go test` + `npm run lint`/`check`/`test`) → job `deploy` (`environment: ${{ inputs.environment }}`: build/push Docker → `gcloud run deploy` → `firebase deploy` rules/indexes → build frontend → Hosting channel `live`). O job `deploy` declarar `environment` é o que faz o GitHub resolver os secrets/variables do ambiente.

**`test.yaml`** (push em `test`) e **`prod.yaml`** (push em `main`) são callers finos: `uses: ./.github/workflows/deploy.yaml` com `environment: test`/`prod` + `secrets: inherit`. `secrets: inherit` é **necessário** — sem ele o reusable não recebe os secrets.

**`preview.yaml`** (PR com base `main`): jobs `archive-gate`/`backend`/`frontend` (checks `Archive gate`/`Backend`/`Frontend`) ficam **inline** — NÃO extrair para reusable, senão o GitHub renomeia o context para `caller / job` e quebra branch protection. `build` builda o frontend (`vite build --mode development`, lê `.env.development` repointado para `test-evinha`); `preview`/`cleanup` deployam/removem o channel em `test-evinha` via `environment: test`.

**Valores por-ambiente vêm do GitHub Environment**, nunca de literais no workflow:
- `--set-env-vars` do Cloud Run: `FIREBASE_PROJECT_ID`, `FRONTEND_ORIGINS`, `CORS_PREVIEW_PREFIX` (todos de `vars`).
- Build frontend injeta as **8** `VITE_*` no bloco `env:`: 6× `VITE_FIREBASE_*` de `secrets`, `VITE_API_BASE_URL` de `vars`, `VITE_USE_FIREBASE_EMULATOR: 'false'` constante. **Todas obrigatórias** — `npm run build` é `vite build` sem `--mode`, cai no default `production` e carregaria `.env.production` (prod) como base; cada `VITE_*` omitida vaza o valor de prod no build de `test`.

## 5. `CORS_PREVIEW_PREFIX`

```
test: CORS_PREVIEW_PREFIX=https://test-evinha--   (siteId real)
prod: (não setado → vazio)
```

O `corsMiddleware` aceita origin de preview channel se:
- `strings.HasPrefix(origin, cfg.CORSPreviewPrefix)` **E**
- `strings.HasSuffix(origin, ".web.app")`

Ambas as âncoras são necessárias: prefix sozinho aceitaria `https://test-evinha--mal.evil.com`; `.web.app` sozinho aceitaria qualquer site Firebase no mundo. Passar o prefixo vazio em prod é seguro — o middleware guarda `previewPrefix != ""`, então o matching de preview fica desligado.

## Cross-references

- Decisões aplicáveis: AD-004 (CORS), AD-012 (posse branch→ambiente, região permanente), AD-025 (single SA, GitHub Environments, develop/test/main, test-evinha) em [specs/STATE.md](../../specs/STATE.md)
- Provisionamento one-time: [GITHUB_ENVIRONMENTS.md](../procedures/GITHUB_ENVIRONMENTS.md)
- Este arquivo é canônico para o domínio. `CLAUDE.md` mantém apenas índice + invariantes que sangraram (se aplicável) + convenções gerais. Histórico: AD-017 (criação com débito de duplicação) → AD-020 (trim e inversão de canônico) → AD-025 (dedup via reusable, single SA, três estágios).
- Workflows: [.github/workflows/](../../.github/workflows/)
