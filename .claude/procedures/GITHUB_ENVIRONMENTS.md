# GITHUB ENVIRONMENTS — provisionamento de `test-evinha`, SA única e cutover

> Runbook one-time para a migração CI/CD `cicd-environments`: criar o projeto
> `test-evinha` + subdomínio `testinha.jassg.ca`, os GitHub Environments
> `test`/`prod` (fonte única dos valores por-ambiente), a SA de deploy única por
> ambiente, e o cutover ordenado que aposenta `evinha-dev`.
>
> Executado pela **dona do domínio** (console Firebase, DNS, settings do GitHub).
> Os arquivos de workflow já estão no repo (`deploy.yaml`, `test.yaml`, caller
> de `prod.yaml`, `preview.yaml` retargetado). Este runbook é o estado externo.
>
> Status: COMPLETED em 2026-06-02 (todos os passos executados via CLI — gcloud/gh/Firebase
> Management API — ver AD-025 e L-002 em [STATE.md](../../specs/STATE.md)). Conteúdo mantido
> como referência histórica e para o próximo projeto novo atrás desta pipeline.
>
> A cadeia é **serial**: provisionar → environment/secrets → 1º deploy → ajustar
> `VITE_API_BASE_URL` → validar → cutover. Não pular etapas; o cutover (apagar
> `evinha-dev`) só roda **depois** do gate de validação (seção 6).

---

## Convenções de naming (estado final)

| Branch | Environment | Projeto Firebase | URL | Workflow |
|---|---|---|---|---|
| `develop` | — (playground) | — | — | nenhum |
| `test` | `test` | `test-evinha`¹ | testinha.jassg.ca | `test.yaml` → `deploy.yaml` |
| `main` | `prod` | `evinha-6fc89` | evinha.jassg.ca | `prod.yaml` → `deploy.yaml` |
| PR → `main` | `test` | `test-evinha`¹ | preview channel `pr-N` | `preview.yaml` |

¹ O ID desejado é `test-evinha`; se indisponível globalmente o Firebase sugere
sufixo (como `evinha-6fc89`). **Usar o ID efetivo** em `vars.FIREBASE_PROJECT_ID`
e em todos os comandos abaixo.

Pré-requisito de auth para a seção de GitHub:
```bash
gh auth status   # precisa de escopo repo
```

---

## Parte A — Provisionar `test-evinha` (Passos 4–9)

### Passo 4 — Criar o projeto Firebase

1. [console.firebase.google.com](https://console.firebase.google.com) → **Add project**.
2. Nome do projeto: `test-evinha`. **Anotar o ID efetivo** (pode ganhar sufixo) e o
   **projectNumber** (aparece em Project settings → General).

Daqui em diante, `<PROJECT>` = ID efetivo.

### Passo 5 — Firestore (segue [FIRESTORE_BOOTSTRAP.md](FIRESTORE_BOOTSTRAP.md))

```bash
gcloud services enable firestore.googleapis.com --project <PROJECT>
gcloud firestore databases create --location=northamerica-northeast2 --project <PROJECT>

# OBRIGATÓRIO (L-002): a API do Cloud Run NÃO vem habilitada num projeto novo, e a SA
# de deploy não consegue auto-habilitar (tem run.admin, não serviceUsageAdmin). Sem isto
# o 1º deploy (Passo 13) morre com "Permission denied to enable service [run.googleapis.com]".
gcloud services enable run.googleapis.com --project <PROJECT>
```
- **Região `northamerica-northeast2` é PERMANENTE** (AD-012). Errar exige recriar o projeto.
- Database nasce vazio; as `firestore.rules`/indexes são deployadas no 1º deploy (Passo 13).
- `artifactregistry`/`firebasehosting`/`firebaserules` geralmente já vêm on; só `run.googleapis.com` precisou ser habilitada à mão em `test-evinha`.

Verificar:
```bash
gcloud firestore databases describe '(default)' --project <PROJECT>
# esperado: locationId: northamerica-northeast2, type: FIRESTORE_NATIVE
```

### Passo 6 — Firebase Auth (segue [FIREBASE_AUTH_SETUP.md](FIREBASE_AUTH_SETUP.md))

1. Authentication → Get started.
2. Sign-in method → Google → Enable. Public-facing name: **"e-Vinha"**;
   Support email: **gestao@example.com**.
3. Settings → Authorized domains → Add domain: **`testinha.jassg.ca`**.
   (`localhost` já vem; preview channels `*.web.app` são cobertos por wildcard.)

### Passo 7 — Artifact Registry

```bash
gcloud artifacts repositories create evinha \
  --repository-format=docker \
  --location=northamerica-northeast2 \
  --project <PROJECT>

gcloud artifacts repositories describe evinha \
  --location=northamerica-northeast2 --project <PROJECT>   # verificar
```
O nome do repo (`evinha`) e a região são os mesmos que `deploy.yaml` deriva em
`REGISTRY` — não mudar.

### Passo 8 — SA única de deploy `evinha-deploy@<PROJECT>`

```bash
gcloud iam service-accounts create evinha-deploy \
  --display-name="Deploy (CI/CD)" --project <PROJECT>

SA=evinha-deploy@<PROJECT>.iam.gserviceaccount.com
for ROLE in \
  roles/run.admin \
  roles/artifactregistry.writer \
  roles/iam.serviceAccountUser \
  roles/firebase.admin \
  roles/firebasehosting.admin \
  roles/iam.serviceAccountTokenCreator ; do
  gcloud projects add-iam-policy-binding <PROJECT> \
    --member="serviceAccount:$SA" --role="$ROLE"
done

gcloud iam service-accounts keys create evinha-deploy-test.json \
  --iam-account="$SA"
```
A união dos seis papéis substitui o par `evinha-cicd@`/`evinha-hosting@` e remove
o passo de re-auth. A mesma chave alimenta `gcloud auth`, `firebase deploy` (ADC)
e `firebaseServiceAccount` do hosting. **Não** é a SA de runtime do Cloud Run
(Compute Engine default, fora de escopo).

Verificar papéis:
```bash
gcloud projects get-iam-policy <PROJECT> \
  --flatten="bindings[].members" \
  --filter="bindings.members:evinha-deploy@<PROJECT>.iam.gserviceaccount.com" \
  --format="value(bindings.role)"
```

> ⚠️ A chave JSON é credencial sensível. Subir só nos secrets do GitHub (Passo 11)
> e apagar o arquivo local depois. Não commitar.

### Passo 9 — Hosting + DNS + custom domain + Web App

0. **Registrar um Web App** (L-002) — o *site de Hosting* (`<proj>.web.app`) **não** é a fonte
   dos 6 `VITE_FIREBASE_*`; isso vem de um **Web App registrado** (entidade separada). Console:
   Project settings → General → Your apps → Add app → Web. Ou via Management API com a SA:
   ```bash
   TOK=$(gcloud auth print-access-token)
   # criar (retorna uma LRO; fazer poll do operations/... até done):
   curl -s -X POST -H "Authorization: Bearer $TOK" -H "Content-Type: application/json" \
     -d '{"displayName":"e-Vinha"}' \
     "https://firebase.googleapis.com/v1beta1/projects/<PROJECT>/webApps"
   # depois GET .../webApps/<appId>/config → entrega apiKey/authDomain/appId/etc (Passo 11).
   ```
   Sem Web App, `GET .../webApps` retorna `{}` e o Passo 11 não tem o que preencher.
1. Firebase console → Hosting → criar site (se necessário). **Anotar o `siteId` real.**
2. Add custom domain → `testinha.jassg.ca` → seguir as instruções de DNS (registros
   A/TXT no provedor de DNS de `jassg.ca`).
3. Aguardar o domínio provisionar (status "Connected") e o cert SSL emitir.

> **siteId entra no `CORS_PREVIEW_PREFIX`** (Passo 12). O preview channel forma a URL
> como `https://{siteId}--pr-N-<hash>.web.app`. Se o siteId ≠ `test-evinha` (projeto
> com sufixo), o prefixo precisa rastrear o siteId real, **não** o custom domain.
> Ver [git-workflow.md](../conventions/git-workflow.md) §2.

---

## Parte B — GitHub Environment `test` (Passos 10–12)

Settings → Environments no repo `jassg-to/e-vinha` (ou via `gh`).

### Passo 10 — Criar environment `test` SEM protection rules

```bash
gh api -X PUT /repos/jassg-to/e-vinha/environments/test
```
**Não** adicionar required reviewers nem wait timer: protection rules deixariam
todo push em `test` e todo preview channel *pending approval* — `test` deixaria
de ser livre. Confirmar no console que não há "Required reviewers".

### Passo 11 — Secrets do environment `test` (7)

```bash
gh secret set DEPLOY_SA_KEY --env test --repo jassg-to/e-vinha < evinha-deploy-test.json
# As 6 VITE_FIREBASE_* do test-evinha (Project settings → General → SDK config):
gh secret set VITE_FIREBASE_API_KEY            --env test --repo jassg-to/e-vinha
gh secret set VITE_FIREBASE_AUTH_DOMAIN        --env test --repo jassg-to/e-vinha
gh secret set VITE_FIREBASE_PROJECT_ID         --env test --repo jassg-to/e-vinha
gh secret set VITE_FIREBASE_STORAGE_BUCKET     --env test --repo jassg-to/e-vinha
gh secret set VITE_FIREBASE_MESSAGING_SENDER_ID --env test --repo jassg-to/e-vinha
gh secret set VITE_FIREBASE_APP_ID             --env test --repo jassg-to/e-vinha
```
Nomes **sem sufixo** — é o ambiente selecionado que resolve o valor. Depois apagar
`evinha-deploy-test.json` do disco.

### Passo 12 — Variables do environment `test` (3 agora, +1 no Passo 14)

```bash
gh variable set FIREBASE_PROJECT_ID  --env test --repo jassg-to/e-vinha --body "<PROJECT>"
gh variable set FRONTEND_ORIGINS     --env test --repo jassg-to/e-vinha --body "https://testinha.jassg.ca"
gh variable set CORS_PREVIEW_PREFIX  --env test --repo jassg-to/e-vinha --body "https://<siteId>--"
```
`VITE_API_BASE_URL` fica para o Passo 14 (só conhecido após o 1º deploy).

---

## Parte C — 1º deploy de staging + URL (Passos 13–14)

### Passo 13 — Criar a branch `test` e disparar o deploy

`deploy.yaml` + `test.yaml` **já precisam estar no ref** de onde `test` nasce —
senão o `push` não casa com `on: push: [test]`. Criar `test` a partir de um commit
que já contém os Passos 1–2 mergeados:

```bash
git switch develop          # (ou o branch que tem os workflows)
git switch -c test
git push -u origin test      # dispara test.yaml → deploy.yaml
```
Acompanhar em Actions. **Captar a URL do Cloud Run** gerada:
```bash
gcloud run services describe evinha-api \
  --region northamerica-northeast2 --project <PROJECT> \
  --format="value(status.url)"
# formato: https://evinha-api-<projectNumber>.northamerica-northeast2.run.app
```
> Neste 1º deploy `vars.VITE_API_BASE_URL` ainda está vazio → o frontend é buildado
> apontando errado. É esperado; o Passo 14 corrige e redeploya.

### Passo 14 — Setar `VITE_API_BASE_URL` e redeployar

```bash
gh variable set VITE_API_BASE_URL --env test --repo jassg-to/e-vinha \
  --body "<URL do Passo 13>"
# Re-disparar o workflow (re-run em Actions, ou um push vazio em `test`)
git commit --allow-empty -m "ci: rebuild test frontend com VITE_API_BASE_URL" && git push
```
Confirmar que testinha.jassg.ca fala com a API de test-evinha.

---

## Parte D — Gate de validação (Passo 15) — BLOQUEIA o cutover

Validação manual ponta-a-ponta (precondição dos Passos 22–24). Todos verdes:

- [ ] Deploy de `test` concluiu verde (validate + deploy).
- [ ] `testinha.jassg.ca` carrega.
- [ ] Google sign-in completa.
- [ ] Uma mutação real persiste (ex.: criar um evento de almoço aparece/persiste).
- [ ] `firestore.rules`/indexes deployados (o `onSnapshot` de `users/{uid}` funciona).

Falhou algum → **não** prosseguir ao cutover; `evinha-dev` permanece.

---

## Parte E — Migrar o caminho de produção (Passos 16–19)

> ⚠️ **Janela de quebra:** entre refatorar `prod.yaml` (Passo 18, já no repo) e ter
> o environment `prod` + SA prontos, um merge em `main` quebraria o deploy de prod.
> Ordem obrigatória: Passos 16–17 **antes** de mergear o `prod.yaml` novo em `main`.

### Passo 16 — SA `evinha-deploy@evinha-6fc89`

Mesma sequência do Passo 8, trocando `<PROJECT>` por `evinha-6fc89` e o arquivo de
chave por `evinha-deploy-prod.json`.

### Passo 17 — Environment `prod`

```bash
gh api -X PUT /repos/jassg-to/e-vinha/environments/prod    # sem protection rules

gh secret set DEPLOY_SA_KEY --env prod --repo jassg-to/e-vinha < evinha-deploy-prod.json
# 6× VITE_FIREBASE_* de PROD (valores que hoje vivem nos secrets PROD_VITE_*)
gh secret set VITE_FIREBASE_API_KEY             --env prod --repo jassg-to/e-vinha
# ... (as 5 restantes, idem Passo 11)

gh variable set FIREBASE_PROJECT_ID --env prod --repo jassg-to/e-vinha --body "evinha-6fc89"
gh variable set FRONTEND_ORIGINS    --env prod --repo jassg-to/e-vinha --body "https://evinha.jassg.ca"
gh variable set VITE_API_BASE_URL   --env prod --repo jassg-to/e-vinha --body "<URL atual de prod>"
# CORS_PREVIEW_PREFIX NÃO é setado em prod (preview channels só em test).
```

### Passo 18 — `prod.yaml` (Coder, já no repo)

Refatorado para caller fino de `deploy.yaml` (`environment: prod`). Sem ação manual.

### Passo 19 — Mergear em `main` e validar

Após 16–17 prontos, mergear o `prod.yaml` novo em `main`. Confirmar que o deploy de
prod roda verde e evinha.jassg.ca segue no ar.

---

## Parte F — Preview channels (Passo 21)

Validação (a edição do `preview.yaml` é Coder, Passo 20):
- [ ] Abrir um PR de teste **contra `main`** → checks `Archive gate`/`Backend`/`Frontend`
      aparecem + preview channel `pr-N` sobe em `test-evinha`.
- [ ] Fechar o PR → cleanup remove o channel.

> Environment secrets são acessíveis em PRs do **mesmo repo**, não de forks.
> Audiência interna (sem forks) ok.

> ⚠️ **`.env.development` é dependência de build do preview (L-002).** O job `build` do
> `preview.yaml` roda `vite build --mode development` **sem `env:` block** — a config Firebase
> vem 100% do `frontend/.env.development` **commitado** em `develop`. Se o repoint (Passo 27)
> ficar só no working tree, o preview channel (hospedado em test-evinha) bakeia a apiKey do
> projeto antigo e dá `400 API key not valid` no login. Confirmar: `git show HEAD:frontend/.env.development`
> e a apiKey no bundle servido (`curl <channel>/ | grep -oE 'AIzaSy[A-Za-z0-9_-]+'`).

---

## Parte G — Cutover (Passos 22–23) — só após o gate (Parte D)

> Pré-condições: Passo 15 verde **e** Passo 20 mergeado (preview já aponta
> `test-evinha`) **e** Passos 25–26 (branch `dev` renomeada, `dev.yaml` deletado —
> senão um push em `dev` tentaria deployar num projeto apagado).

### Passo 22 — Aposentar `evinha-dev`

```bash
# Remover o mapeamento de DNS de devinha.jassg.ca no provedor primeiro.
gcloud projects delete evinha-dev    # irreversível após o período de graça
```
Confirmar: devinha.jassg.ca não resolve; nenhum workflow vivo referencia `evinha-dev`
(validação por grep no Passo 33b).

### Passo 23 — Remover SAs e secrets legados

```bash
# SAs antigas de prod (após Passo 19 validar o caminho novo):
gcloud iam service-accounts delete evinha-cicd@evinha-6fc89.iam.gserviceaccount.com --project evinha-6fc89
gcloud iam service-accounts delete evinha-hosting@evinha-6fc89.iam.gserviceaccount.com --project evinha-6fc89

# Secrets sufixados no nível do repo (não mais referenciados pelos workflows):
for S in GCP_SA_KEY_DEV GCP_SA_KEY_PROD FIREBASE_SERVICE_ACCOUNT_DEV FIREBASE_SERVICE_ACCOUNT_PROD \
  DEV_VITE_FIREBASE_API_KEY PROD_VITE_FIREBASE_API_KEY \
  DEV_VITE_FIREBASE_AUTH_DOMAIN PROD_VITE_FIREBASE_AUTH_DOMAIN \
  DEV_VITE_FIREBASE_PROJECT_ID PROD_VITE_FIREBASE_PROJECT_ID \
  DEV_VITE_FIREBASE_STORAGE_BUCKET PROD_VITE_FIREBASE_STORAGE_BUCKET \
  DEV_VITE_FIREBASE_MESSAGING_SENDER_ID PROD_VITE_FIREBASE_MESSAGING_SENDER_ID \
  DEV_VITE_FIREBASE_APP_ID PROD_VITE_FIREBASE_APP_ID ; do
  gh secret delete "$S" --repo jassg-to/e-vinha 2>/dev/null || true
done
```
Confirmar que as pipelines (`test`, `prod`, `preview`) seguem verdes após a remoção.

---

## Quando marcar como COMPLETED

Quando o cutover concluir (Parte G) e as três pipelines rodarem verdes contra o
estado final, adicionar no topo:

```
## Status: COMPLETED em YYYY-MM-DD
```

Manter o conteúdo para referência histórica.

---

## Cross-references

- [Architect.md](../../specs/cicd-environments/Architect.md) — design dos 5 eixos
- [git-workflow.md](../conventions/git-workflow.md) — branches → environments (estado final)
- [FIRESTORE_BOOTSTRAP.md](FIRESTORE_BOOTSTRAP.md) · [FIREBASE_AUTH_SETUP.md](FIREBASE_AUTH_SETUP.md)
- [BRANCH_PROTECTION.md](BRANCH_PROTECTION.md) — develop/test livres, main PR-only (DEFERRED)
- AD-012 e a nova AD em [specs/STATE.md](../../specs/STATE.md)
