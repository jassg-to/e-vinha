# Delta: CI/CD — branches `develop`/`test`, projeto `test-evinha` e ambientes GitHub

> Delta de especificação — o que muda em relação ao sistema atual.
> Sistema atual: branch `dev` + `dev.yaml` (push dev → valida + deploy evinha-dev / devinha.jassg.ca), `prod.yaml` (push main → valida + deploy evinha-6fc89 / evinha.jassg.ca), `preview.yaml` (qualquer PR → preview channel evinha-dev). Mapeamento em [git-workflow.md](../../.claude/conventions/git-workflow.md) §1, AD-012.

## ADICIONADO

- **Branch `develop`** como playground: push em `develop` não dispara nenhum workflow.
- **Projeto Firebase `test-evinha`** provisionado do zero: Artifact Registry, service accounts, Firestore database (região `northamerica-northeast2`, permanente), Firebase Auth (Google sign-in + nome público + support email), authorized domain.
- **Subdomínio `testinha.jassg.ca`**: DNS + hosting site + authorized domain.
- **Branch `test`** como gate de staging: push em `test` valida e publica em `test-evinha` (testinha.jassg.ca).
- **GitHub Environments `test` e `prod`** guardando os valores por-ambiente (projeto, registry, `FRONTEND_ORIGINS`, modo de build Vite, `CORS_PREVIEW_PREFIX` só em `test`) e secrets de nome idêntico (service accounts, `VITE_FIREBASE_*`).
- **Definição única e parametrizada** da sequência de publicação, reutilizada por `test` e `main` (mecanismo concreto — reusable workflow / composite action / matrix — é decisão do Architect).
- **Uma única SA de deploy por ambiente** (`test` e `prod`), com a união dos papéis dos antigos `evinha-cicd@` + `evinha-hosting@`; a mesma chave serve o `auth` do gcloud e o `firebaseServiceAccount` do hosting.
- **Runbook one-time** para: renomear `dev`→`develop`, provisionar `test-evinha` + `testinha.jassg.ca` (com a SA única), provisionar os GitHub Environments, migrar secrets, validar `test-evinha`, e aposentar `evinha-dev`.
- **Critério de validação + cutover ordenado:** `evinha-dev` só é apagado após `test-evinha` passar no gate (deploy verde + site carrega + sign-in + smoke de mutação).

## MODIFICADO

- **Branch de trabalho chama-se `dev` e seu push valida + publica em evinha-dev** → **a branch de trabalho chama-se `develop` e seu push não dispara nada** (playground puro). A branch `dev` é renomeada; no estado final não existe `dev`.
- **`dev.yaml` produz o deploy de staging em evinha-dev** → **a branch `test` produz o deploy de staging em `test-evinha`**, via a definição única parametrizada por ambiente.
- **`prod.yaml` carrega literais de ambiente embutidos** → **`main` consome esses valores do GitHub Environment `prod`**, eliminando a duplicação com o caminho de staging.
- **`preview.yaml` dispara em qualquer `pull_request` e publica em evinha-dev** → **dispara só em PRs cuja base é `main` e publica em `test-evinha`**. Jobs e nomes de check (`Archive gate`/`Backend`/`Frontend`) inalterados.
- **`CORS_PREVIEW_PREFIX=https://evinha-dev--`** → **`https://test-evinha--`** (rastreia o siteId real de Hosting de `test-evinha`), agora como variável do ambiente `test`.
- **Duas SAs de deploy por ambiente** (`evinha-cicd@` + `evinha-hosting@`) com re-autenticação no meio do job → **uma SA por ambiente** com a união dos papéis; o passo "Re-authenticate as Firebase SA" deixa de existir.
- **Padrão documentado de dupla autenticação** (Cloud Run SA → Firebase SA — git-workflow.md §3, AD-012) → **autenticação única** com a SA consolidada; a doc de git-workflow é atualizada e a nota do 403 vira histórico.
- **Secrets referenciados por nome sufixado** (`GCP_SA_KEY_DEV`/`_PROD`, `FIREBASE_SERVICE_ACCOUNT_DEV`/`_PROD`, `DEV_VITE_*`/`PROD_VITE_*`) → **referenciados por nome único** resolvido pelo ambiente; o par de secrets de credencial colapsa em um (ex.: `DEPLOY_SA_KEY`).
- **Intenção documentada de branch protection cobre `dev` (livre) e `main` (PR-only)** → **passa a cobrir `develop` e `test` (ambos livres) e `main` (PR-only)**; enforcement permanece DEFERRED.
- **Ambiente de teste = evinha-dev / devinha.jassg.ca** → **= test-evinha / testinha.jassg.ca** em toda a documentação ([git-workflow.md](../../.claude/conventions/git-workflow.md), [BRANCH_PROTECTION.md](../../.claude/procedures/BRANCH_PROTECTION.md), header de bootstrap).

## REMOVIDO

- A **branch `dev`** — renomeada para `develop`; no estado final não existe `dev`.
- O **projeto `evinha-dev`** e a **URL `devinha.jassg.ca`** — aposentados após o cutover (sem migração de dados; estado descartado).
- O gatilho de deploy associado a push na branch de trabalho (`dev.yaml` na forma atual deixa de existir).
- A duplicação de steps de deploy entre os dois caminhos de publicação (fonte única passa a valer).
- Os nomes de secret sufixados por ambiente no nível do workflow (substituídos por secrets de ambiente; os valores de prod migram, os de evinha-dev são descartados e recriados como `test-evinha`).
- A **segunda SA de deploy** (`evinha-hosting@`) e o **passo de re-autenticação** — uma SA por ambiente passa a cobrir as duas metades do deploy.
