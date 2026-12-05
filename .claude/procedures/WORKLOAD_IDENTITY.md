# WORKLOAD IDENTITY — deploy do GitHub Actions sem chave de SA

> Status: **VALIDADO** em 2026-12-03 em test, preview e prod (deploys por WIF verdes; `DEPLOY_SA_KEY` removido e chaves revogadas em 2026-11-16). A confirmar: que o canal `pr-N` some de `hosting:channel:list` após o cleanup (o job `cleanup` roda verde). Provas e links no AD-078 de [specs/STATE.md](../../specs/STATE.md).

Troca o secret `DEPLOY_SA_KEY` (chave JSON de longa duração) por **Workload Identity Federation**: o
job do GitHub Actions apresenta o token OIDC dele ao GCP, o GCP confere de qual repositório e
environment ele vem e devolve uma credencial efêmera que age como a SA de deploy do projeto. Desenho e
porquês: `specs/archive/2026-11-08-wif-deploy/Architect.md` (D1–D5) e AD-078 em [specs/STATE.md](../../specs/STATE.md).

Um pool e um provedor **por projeto**. A confiança fica restrita ao repositório (nome **e** IDs), ao
environment e, em prod, à branch `main`:

| | `test` | `prod` |
|---|---|---|
| Projeto | `test-evinha` (nº `966421180512`) | `evinha-6fc89` (nº `463207212434`) |
| SA de deploy | `deploy@test-evinha.iam.gserviceaccount.com` | `evinha-deploy@evinha-6fc89.iam.gserviceaccount.com` |
| Pool / provedor | `github` / `e-vinha` | `github` / `e-vinha` |
| Condição extra | — | `assertion.ref == 'refs/heads/main'` |

Repositório: `jassg-to/e-vinha`, `repository_id` `1448948631`, `repository_owner_id` `36610511`
(`gh api repos/jassg-to/e-vinha --jq '.id, .owner.id'`).

## Pré-requisitos

- `gcloud` logado com conta que administra IAM nos dois projetos (`gcloud config list account`) e `gh`
  logado com admin no repositório.
- Os papéis da SA de deploy já aplicados ([GITHUB_ENVIRONMENTS.md](GITHUB_ENVIRONMENTS.md) Passo 8, AD-077).
  A federação **não** concede papel nenhum: ela só deixa o job agir como a SA.
- **Fork PR (repo privado):** as configurações de Actions para fork continuam desligadas:
  `gh api repos/jassg-to/e-vinha/actions/permissions/fork-pr-workflows-private-repos` deve mostrar
  `run_workflows_from_fork_pull_requests`, `send_write_tokens_to_workflows` e `send_secrets_and_variables`
  em `false`. Num `pull_request` de fork o claim `repository` é o do repo **base**, então a condição do
  provedor sozinha não distingue fork: a garantia é o GitHub não emitir `id-token` para o run de fork.
  **Nunca** ligar essas opções nem trocar `preview.yaml` para `pull_request_target`.
- **Fork PR (repo público):** o GitHub nunca dá `id-token: write` nem secrets a run de fork em
  `pull_request`, independente dessas opções.

## Passos

Ordem do corte (reversível até o Passo 8): **test** (1–4) → workflows novos em `develop` → push em
`test` e Deploy verde (5) → **prod** (6) → PR `develop`→`main` (prova do preview) → merge (prova de prod
e do cleanup) → remoção (7–8). Até o Passo 7 o `DEPLOY_SA_KEY` fica nos environments sem uso: o
rollback é reverter o commit dos workflows.

Os blocos abaixo usam variáveis de shell. Rodar primeiro o bloco de variáveis do ambiente.

**Variáveis — test:**

```bash
P=test-evinha; NUM=966421180512; ENV=test
SA=deploy@test-evinha.iam.gserviceaccount.com
COND="assertion.repository == 'jassg-to/e-vinha' && assertion.repository_id == '1448948631' && assertion.repository_owner_id == '36610511' && assertion.environment == 'test'"
```

```powershell
$P = 'test-evinha'; $NUM = '966421180512'; $ENV_NAME = 'test'
$SA = 'deploy@test-evinha.iam.gserviceaccount.com'
$COND = "assertion.repository == 'jassg-to/e-vinha' && assertion.repository_id == '1448948631' && assertion.repository_owner_id == '36610511' && assertion.environment == 'test'"
```

**Variáveis — prod** (só depois do Deploy de test verde pela federação):

```bash
P=evinha-6fc89; NUM=463207212434; ENV=prod
SA=evinha-deploy@evinha-6fc89.iam.gserviceaccount.com
COND="assertion.repository == 'jassg-to/e-vinha' && assertion.repository_id == '1448948631' && assertion.repository_owner_id == '36610511' && assertion.environment == 'prod' && assertion.ref == 'refs/heads/main'"
```

```powershell
$P = 'evinha-6fc89'; $NUM = '463207212434'; $ENV_NAME = 'prod'
$SA = 'evinha-deploy@evinha-6fc89.iam.gserviceaccount.com'
$COND = "assertion.repository == 'jassg-to/e-vinha' && assertion.repository_id == '1448948631' && assertion.repository_owner_id == '36610511' && assertion.environment == 'prod' && assertion.ref == 'refs/heads/main'"
```

### Passo 1 — Habilitar as APIs

```bash
gcloud services enable iam.googleapis.com iamcredentials.googleapis.com sts.googleapis.com --project=$P
```

```powershell
gcloud services enable iam.googleapis.com iamcredentials.googleapis.com sts.googleapis.com --project=$P
```

### Passo 2 — Pool e provedor

```bash
gcloud iam workload-identity-pools create github \
  --project=$P --location=global --display-name="GitHub Actions"

gcloud iam workload-identity-pools providers create-oidc e-vinha \
  --project=$P --location=global --workload-identity-pool=github \
  --display-name="jassg-to/e-vinha" \
  --issuer-uri="https://token.actions.githubusercontent.com" \
  --attribute-mapping="google.subject=assertion.sub,attribute.repository=assertion.repository,attribute.repository_id=assertion.repository_id,attribute.repository_owner_id=assertion.repository_owner_id,attribute.environment=assertion.environment,attribute.ref=assertion.ref" \
  --attribute-condition="$COND"
```

```powershell
gcloud iam workload-identity-pools create github `
  --project=$P --location=global --display-name="GitHub Actions"

gcloud iam workload-identity-pools providers create-oidc e-vinha `
  --project=$P --location=global --workload-identity-pool=github `
  --display-name="jassg-to/e-vinha" `
  --issuer-uri="https://token.actions.githubusercontent.com" `
  --attribute-mapping="google.subject=assertion.sub,attribute.repository=assertion.repository,attribute.repository_id=assertion.repository_id,attribute.repository_owner_id=assertion.repository_owner_id,attribute.environment=assertion.environment,attribute.ref=assertion.ref" `
  --attribute-condition="$COND"
```

> ⚠️ Provedor com condição ou mapeamento errado se corrige com
> `gcloud iam workload-identity-pools providers update-oidc e-vinha …` (mesmas flags), **nunca** com
> delete + create: pool e provedor apagados ficam em soft-delete por 30 dias e o ID não pode ser
> reusado nesse prazo (`undelete` recupera).

### Passo 3 — Deixar o environment agir como a SA de deploy

```bash
gcloud iam service-accounts add-iam-policy-binding $SA --project=$P \
  --role=roles/iam.workloadIdentityUser \
  --member="principalSet://iam.googleapis.com/projects/$NUM/locations/global/workloadIdentityPools/github/attribute.environment/$ENV"
```

```powershell
gcloud iam service-accounts add-iam-policy-binding $SA --project=$P `
  --role=roles/iam.workloadIdentityUser `
  --member="principalSet://iam.googleapis.com/projects/$NUM/locations/global/workloadIdentityPools/github/attribute.environment/$ENV_NAME"
```

`workloadIdentityUser` já inclui `iam.serviceAccounts.getAccessToken`: **não** dar
`serviceAccountTokenCreator` (o AD-077 o removeu de propósito).

### Passo 4 — Variáveis do GitHub Environment

Não são segredo, por isso vão em *variables*, não em *secrets*:

```bash
gh variable set GCP_WIF_PROVIDER --env $ENV --repo jassg-to/e-vinha \
  --body "projects/$NUM/locations/global/workloadIdentityPools/github/providers/e-vinha"
gh variable set GCP_DEPLOY_SA --env $ENV --repo jassg-to/e-vinha --body "$SA"
```

```powershell
gh variable set GCP_WIF_PROVIDER --env $ENV_NAME --repo jassg-to/e-vinha `
  --body "projects/$NUM/locations/global/workloadIdentityPools/github/providers/e-vinha"
gh variable set GCP_DEPLOY_SA --env $ENV_NAME --repo jassg-to/e-vinha --body "$SA"
```

### Passo 5 — Provar test

Push `develop`→`test` com os workflows já federados. O passo "Authenticate to Google Cloud" do job
`Deploy` (com `token_format: access_token`) troca o token e impersona a SA dentro do próprio passo:
erro de provedor, condição, binding ou API aparece **ali**, antes de qualquer publicação. Então repetir
os Passos 1–4 com as variáveis de **prod** (Passo 6).

> Rerun de um run **anterior** ao corte repete o workflow do commit original, que ainda lê
> `DEPLOY_SA_KEY`: depois do Passo 7 ele falha na autenticação. Disparar um run novo (push), não rerun.

### Passo 6 — prod

Passos 1–4 com o bloco de variáveis de prod. `iam` e `iamcredentials` já estavam ligadas em
`evinha-6fc89`; o `enable` é idempotente. A prova é o PR `develop`→`main` (job `preview`, environment
`test`) e o merge (Deploy de prod + `cleanup` do canal).

### Passo 7 — Remover o secret (só depois das quatro provas: Deploy de test, preview, Deploy de prod, cleanup)

```bash
gh secret delete DEPLOY_SA_KEY --env test --repo jassg-to/e-vinha
gh secret delete DEPLOY_SA_KEY --env prod --repo jassg-to/e-vinha
```

```powershell
gh secret delete DEPLOY_SA_KEY --env test --repo jassg-to/e-vinha
gh secret delete DEPLOY_SA_KEY --env prod --repo jassg-to/e-vinha
```

### Passo 8 — Revogar todas as chaves de usuário das SAs de deploy

```bash
for pair in deploy@test-evinha.iam.gserviceaccount.com:test-evinha \
            evinha-deploy@evinha-6fc89.iam.gserviceaccount.com:evinha-6fc89; do
  SA=${pair%%:*}; P=${pair##*:}
  for K in $(gcloud iam service-accounts keys list --iam-account=$SA --project=$P --managed-by=user --format='value(name.basename())'); do
    gcloud iam service-accounts keys delete $K --iam-account=$SA --project=$P --quiet
  done
done
```

```powershell
foreach ($pair in @(@('deploy@test-evinha.iam.gserviceaccount.com','test-evinha'),
                    @('evinha-deploy@evinha-6fc89.iam.gserviceaccount.com','evinha-6fc89'))) {
  $SA, $P = $pair
  gcloud iam service-accounts keys list --iam-account=$SA --project=$P --managed-by=user --format='value(name.basename())' |
    ForEach-Object { gcloud iam service-accounts keys delete $_ --iam-account=$SA --project=$P --quiet }
}
```

## Verificação

```bash
# Provedor: condição e mapeamento exatos, state ACTIVE
gcloud iam workload-identity-pools providers describe e-vinha --project=$P --location=global --workload-identity-pool=github
# Binding: só o principalSet do environment no papel workloadIdentityUser
gcloud iam service-accounts get-iam-policy $SA --project=$P
# Variáveis do environment
gh api repos/jassg-to/e-vinha/environments/$ENV/variables --jq '.variables[] | "\(.name)=\(.value)"'
# Depois do Passo 7: sem DEPLOY_SA_KEY
gh api repos/jassg-to/e-vinha/environments/$ENV/secrets --jq '.secrets[].name'
# Depois do Passo 8: vazio nas duas SAs
gcloud iam service-accounts keys list --iam-account=$SA --project=$P --managed-by=user
```

No run: o passo "Authenticate to Google Cloud" loga o provedor e a SA, e todos os passos seguintes
(Docker, `firebase deploy`, `gcloud run deploy`, Hosting) passam sem nenhum secret de chave.

## Sintomas se faltar

| Sintoma no passo de auth | Causa provável |
|---|---|
| `the input "workload_identity_provider" is required` (ou vazio) | Variáveis do Passo 4 ausentes no environment do job |
| `Unable to acquire impersonated credentials` / `iam.serviceAccounts.getAccessToken` `PERMISSION_DENIED` | Binding do Passo 3 ausente, ou para o environment errado |
| `The given credential is rejected by the attribute condition` | Condição do provedor não bate: outro repo, environment, ref (prod fora da `main`), ou repo **renomeado/transferido** (falha fechada de propósito: atualizar nome na condição com `update-oidc`) |
| `Permission 'iam.serviceAccounts.getAccessToken' denied` logo após criar | Propagação de IAM (minutos); rerodar o job |
| `IAM Service Account Credentials API has not been used` / `sts.googleapis.com` desabilitada | Passo 1 |
| `Unable to get ACTIONS_ID_TOKEN_REQUEST_URL` | Job sem `permissions: id-token: write` |
| Run antigo re-executado falha pedindo `credentials_json` | Rerun de commit anterior ao corte depois do Passo 7: disparar run novo |

## Cross-references

- [GITHUB_ENVIRONMENTS.md](GITHUB_ENVIRONMENTS.md) — SAs de deploy, papéis (Passo 8) e environments
- [.claude/conventions/git-workflow.md](../conventions/git-workflow.md) §3 — autenticação do deploy
- [specs/STATE.md](../../specs/STATE.md) — AD-077 (IAM mínimo), AD-078 (esta federação)
- `.github/workflows/deploy.yaml` (job `deploy`) e `.github/workflows/preview.yaml` (jobs `preview`, `cleanup`)
