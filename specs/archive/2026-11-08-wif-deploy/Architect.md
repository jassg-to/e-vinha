# Architect: Deploy sem chave — Workload Identity Federation

> Fase 2 — Decisões de design. Aprovado pela dona em 2026-11-08.
> Checklist de implementação está em tasks.md.

## Abordagem

### Evidências levantadas nesta fase (2026-11-08, só leitura)

| Fato | Evidência |
|---|---|
| `FirebaseExtended/action-hosting-deploy@v0` **não aceita** credencial federada | Tag `v0` → commit `500ac625`. `action.yml`: `firebaseServiceAccount` é `required: true` e descrito como "service account JSON". `src/index.ts` repete `getInput("firebaseServiceAccount", { required: true })`, `src/createGACFile.ts` grava a string num arquivo temporário e `src/deploy.ts` **sobrescreve** `GOOGLE_APPLICATION_CREDENTIALS` com esse arquivo, ignorando a credencial ambiente. Issues abertas: #174 (2021) e #399 (2024, comentário mais recente em 2026-03) |
| Organização GCP existe | `jassg.ca`, ID `13478653973`. Os dois projetos estão nela. A conta da Liz tem `roles/resourcemanager.organizationAdmin` |
| Política contra chave de SA hoje | `iam.disableServiceAccountKeyCreation` e `iam.managed.disableServiceAccountKeyCreation` com `enforce: false` explícito no nível da org |
| Nenhum pool de federação existe | `workload-identity-pools list` vazio nos dois projetos |
| APIs | `test-evinha`: `iam`, `iamcredentials` e `sts` **desligadas**. `evinha-6fc89`: `iam` e `iamcredentials` ligadas, `sts` desligada |
| Números de projeto | `test-evinha` = `966421180512`, `evinha-6fc89` = `463207212434` |
| Repo | `jassg-to/e-vinha`, `repository_id` `1448948631`, `repository_owner_id` `36610511`. O `sub` do OIDC usa o formato imutável (`repo:jassg-to@36610511/e-vinha@1448948631:...`) |
| Chaves de usuário nas SAs de deploy | `deploy@test-evinha`: `d954d9c6…` (2026-06-02), `12a1459b…` (2026-11-07). `evinha-deploy@evinha-6fc89`: `b863f4cd…` (2026-06-02), `23651d8d…` (2026-11-07) |
| Fork PR | `run_workflows_from_fork_pull_requests`, `send_write_tokens_to_workflows` e `send_secrets_and_variables` = `false` |
| Achado fora de escopo | `default_workflow_permissions` do repo novo = **`write`** (item "ainda não conferido" do checklist de abertura). `evinha-importador@evinha-6fc89` tem chave de usuário `0d74d181…` (2026-09-27) |
| `roles/iam.workloadIdentityUser` basta para `token_format: access_token` (Critic R1) | `gcloud iam roles describe`: inclui `iam.serviceAccounts.getAccessToken` e `getOpenIdToken`. README do `auth`: `serviceAccountTokenCreator` só aparece para domain-wide delegation |
| Org policy não bloqueia provedor OIDC (Critic R1) | `constraints/iam.workloadIdentityPoolProviders` efetiva = `allValues: ALLOW` nos dois projetos |
| `firebase-tools` 15.10.0 aceita `external_account` (Critic R1) | `lib/requireAuth.js`, `autoAuth`: `GoogleAuth.getAccessToken()` da ADC; a falha em ler `client_email` é só log de debug |
| Formato do `--json` do `hosting:channel:deploy` (Critic R1) | `lib/commands/hosting-channel-deploy.js` devolve `{ "<site ou target>": { site, url, version, expireTime } }`, que a CLI embrulha em `{"status":"success","result":…}`. A URL é `.result[].url` |
| `gh pr comment --edit-last --create-if-none` (Critic R1) | Flags presentes no `gh` 2.103 (`gh pr comment --help`); `--create-if-none` só vale junto de `--edit-last` |
| Required checks de `main` | `BRANCH_PROTECTION.md`: só `Archive gate`/`Secrets`/`Backend`/`Frontend`/`E2E`. O check-run "Deploy preview" da action não é required, então sumir com ele não trava merge |
| OIDC `sub` do repo | `gh api …/actions/oidc/customization/sub`: `use_immutable_subject: true`, prefixo `repo:jassg-to@36610511/e-vinha@1448948631` |
| Environments hoje (Critic R2) | `test`: sem protection rule nem política de branch; variáveis `CORS_PREVIEW_PREFIX`, `FIREBASE_PROJECT_ID`, `FRONTEND_ORIGINS`, `VITE_API_BASE_URL` (4, vão a 6 com D2). `prod`: política de branch custom só `main`, igual ao `ref` da condição de D1. Os dois com `DEPLOY_SA_KEY` + 6 `VITE_FIREBASE_*` |
| IAM das SAs de deploy hoje (Critic R2) | `get-iam-policy` de `deploy@test-evinha` e `evinha-deploy@evinha-6fc89` vazio (`etag: ACAB`): o Done "só esse membro nesse papel" dos Passos 4 e 16 é alcançável. Nenhum pool nos dois projetos |
| `hosting:channel:deploy` com os papéis do AD-077 (Critic R2) | Exige `firebase.projects.get` + `firebasehosting.sites.update` (`requirePermissions`), os dois em `roles/firebasehosting.admin`. O `syncAuthState` está em `try/catch` e só emite aviso (confirma o Risco 11) |
| `actionlint` local (Critic R2) | `actionlint` 1.7.12 + `shellcheck` 0.11.0 instalados no mise da máquina, sem versão global (o shim cru falha). Baseline nos workflows atuais: `runner-label` em todo `ubuntu-26.04` e 3 `SC2086:info` em `archive-gate`/`secrets` |

### D1 — Um pool e um provedor por projeto, com SA impersonada

Cada projeto ganha o pool `github` com o provedor OIDC `e-vinha` (issuer
`https://token.actions.githubusercontent.com`). O GitHub troca o token OIDC do job por uma credencial
federada, e essa credencial **impersona a SA de deploy existente** (`deploy@test-evinha`,
`evinha-deploy@evinha-6fc89`) via `roles/iam.workloadIdentityUser`.

Por que impersonação e não acesso direto do principal federado: os papéis do AD-077 ficam onde estão
(na SA), sem conceder nada novo ao pool. O Analyst exclui mexer nos papéis, e `gcloud run deploy
--service-account evinha-api@` continua exigindo `actAs` da SA de deploy, que já o tem.

Por que um pool por projeto e não um pool central: a fronteira entre test e prod passa a ser o
projeto, como já é para todo o resto (AD-025). O token de `test` não serve no provedor de prod nem
por engano de binding.

**Mapeamento de atributos (igual nos dois):**

```
google.subject                = assertion.sub
attribute.repository          = assertion.repository
attribute.repository_id       = assertion.repository_id
attribute.repository_owner_id = assertion.repository_owner_id
attribute.environment         = assertion.environment
attribute.ref                 = assertion.ref
```

**Condição do provedor (o filtro que decide se o token é aceito):**

- test: `assertion.repository == 'jassg-to/e-vinha' && assertion.repository_id == '1448948631' && assertion.repository_owner_id == '36610511' && assertion.environment == 'test'`
- prod: a mesma, com `assertion.environment == 'prod' && assertion.ref == 'refs/heads/main'`

Nome **e** IDs, de propósito: o ID impede que um repositório recriado com o mesmo nome (o que já
aconteceu neste projeto) herde a confiança. O nome faz renome ou transferência falharem fechado,
como pede o edge case do Analyst. O `ref` em prod repete a regra do environment (`prod` só aceita
`main`) no lado do GCP. Isso aperta a regra sem afrouxar nada. Num reusable workflow, o `ref` é o do
caller (`prod.yaml` em push na `main` → `refs/heads/main`). Em test não há restrição de `ref`,
porque o environment `test` serve tanto o push em `test` quanto o `refs/pull/N/merge` do preview.

**Binding na SA:** `principalSet://iam.googleapis.com/projects/<NUM>/locations/global/workloadIdentityPools/github/attribute.environment/<env>`
com `roles/iam.workloadIdentityUser`. Fica preso ao environment mesmo dentro do pool já filtrado.
Não foi usado `principal://…/subject/<sub>` porque o `sub` imutável tem formato novo, que muda se
o GitHub mudar a customização de `sub`. O `environment` é um claim estável.

### D2 — Identificadores como variáveis do environment

Duas variáveis novas em cada environment (não são secrets, porque não são segredo):

| Variável | `test` | `prod` |
|---|---|---|
| `GCP_WIF_PROVIDER` | `projects/966421180512/locations/global/workloadIdentityPools/github/providers/e-vinha` | `projects/463207212434/locations/global/workloadIdentityPools/github/providers/e-vinha` |
| `GCP_DEPLOY_SA` | `deploy@test-evinha.iam.gserviceaccount.com` | `evinha-deploy@evinha-6fc89.iam.gserviceaccount.com` |

### D3 — Passo de autenticação nos três jobs

```yaml
- name: Authenticate to Google Cloud
  uses: google-github-actions/auth@v3
  with:
    workload_identity_provider: ${{ vars.GCP_WIF_PROVIDER }}
    service_account: ${{ vars.GCP_DEPLOY_SA }}
    token_format: access_token
```

`token_format: access_token` está aí para atender a regra "falhar na autenticação, antes de qualquer
publicação". Sem ele, a action só grava o arquivo de configuração e a troca do token acontece no
primeiro uso (o `docker push` ou o deploy de rules). Com ele, a action troca o token e impersona a SA
**dentro do próprio passo**. Provedor, condição, binding ou API errados quebram ali. O token gerado
não é usado por ninguém e sai mascarado no log. O arquivo de credencial (`create_credentials_file`,
default `true`) continua sendo gravado e exportado como `GOOGLE_APPLICATION_CREDENTIALS` para
`gcloud`, Docker e `firebase`.

Sem `credentials_json` em lugar nenhum, não existe caminho de fallback para a chave. Se a variável
estiver vazia, a action falha por falta de input.

**`id-token: write`:**
- `deploy.yaml` job `deploy`: já tem. Os callers `test.yaml`/`prod.yaml` já declaram `id-token: write`
  no teto, como exige um reusable (o teto do caller limita o job chamado). Fica como está.
- `preview.yaml` job `preview`: entra `id-token: write`. Fica `pull-requests: write` (comentário,
  D4) e sai `checks: write` (o check-run era da action).
- `preview.yaml` job `cleanup`: ganha bloco próprio `permissions: { contents: read, id-token: write }`.
  Hoje ele herda só `contents: read` do teto.
- O teto do `preview.yaml` continua `contents: read`.

### D4 — Hosting pela CLI do Firebase, sem a action

A action é trocada por chamadas diretas à `firebase` CLI, que já está nos três jobs
(`mise-toolchain` com `npm:firebase-tools`, pinado em `15.10.0`) e já roda autenticada pela credencial
ambiente no passo de rules/indexes:

- `deploy.yaml` (canal `live`): `firebase deploy --only hosting --project ${{ vars.FIREBASE_PROJECT_ID }} --non-interactive`
- `preview.yaml` (canal `pr-N`): `firebase hosting:channel:deploy pr-${{ github.event.number }} --expires 7d --project ${{ vars.FIREBASE_PROJECT_ID }} --non-interactive --json`,
  com a URL extraída do JSON por `jq -r '.result[].url'` (o passo falha se a URL sair vazia ou
  `null`, em vez de comentar um link quebrado), escrita em `$GITHUB_STEP_SUMMARY` e comentada no PR por
  `gh pr comment ${{ github.event.number }} --edit-last --create-if-none --body …` (`GH_TOKEN:
  ${{ github.token }}`). Com `--edit-last`, cada `synchronize` atualiza o mesmo comentário em vez de
  empilhar outro, como a action fazia (decisão da dona, Q1 = manter o comentário)

É o que a action faz por dentro (`deploy --only hosting` para `live`, `hosting:channel:deploy` com
`--expires 7d`, que é o default dela), menos o check-run.

Alternativa descartada: ler o arquivo de credencial do `auth` e passá-lo como `firebaseServiceAccount`.
Funciona por acidente (o JSON `external_account` cai no `GOOGLE_APPLICATION_CREDENTIALS`), mas entrega a
uma action de terceiro, sem pin, uma configuração que aponta para o endpoint de token OIDC do job. A
action também roda `npx firebase-tools@latest`. Trocar a action pela CLI resolve de quebra dois itens
do checklist de abertura: a action de terceiro que recebia a chave, e a versão da CLI sem pin.

Perda de comportamento: só o check-run "Deploy preview" da action. O status do job já aparece como
check no PR.

### D5 — Corte por etapas, reversível até o fim

A mudança de workflow é uma só para os dois ambientes (`deploy.yaml` é compartilhado). Por isso a
federação de prod precisa existir **antes** do primeiro push na `main` com o workflow novo. A ordem:

1. **test, infraestrutura:** APIs, pool, provedor, binding e variáveis do environment `test`.
2. **Workflows e docs** em `develop` (commit do coder).
3. **Prova de test (dona):** push `develop`→`test`. O job `Deploy` precisa ficar verde.
4. **prod, infraestrutura:** o mesmo para `evinha-6fc89` e o environment `prod`, só depois da
   prova de test (se ela revelar falha de desenho, o conserto não é duplicado).
5. **AD-078 com a prova de test, depois eval** (Fase 5, Passos 1–17b; ver *Dependências*).
6. **Prova de prod e do preview (dona):** um PR `develop`→`main` exercita o job `preview`
   (environment `test`). O merge exercita o `Deploy` de prod (Q1 do Analyst) e o fechamento
   exercita o `cleanup`.
7. **Remoção (dona aprova):** apagar `DEPLOY_SA_KEY` dos dois environments e revogar as quatro chaves
   de usuário das duas SAs de deploy. Marcar o AD-077 como resolvido.

Até o passo 7, o secret `DEPLOY_SA_KEY` continua nos environments sem uso. O rollback é reverter o
commit dos workflows: a chave ainda vale.

### D6 — Política contra chave de SA: verificada e adiada

**Decisão da dona (2026-11-08, Q2): não incluir agora.** Fica fora de `tasks.md`. Fica registrado o
que a verificação achou, para retomar depois:

A proposta era aplicar `iam.managed.disableServiceAccountKeyCreation`
(constraint gerenciada; a legada `iam.disableServiceAccountKeyCreation` é a mesma regra no formato
antigo) **por projeto**, em `test-evinha` e `evinha-6fc89`, não na org inteira. Motivo: a org
`jassg.ca` tem outros cinco projetos (`evinha-etl`, `local-infra-jassg`, sites, `gen-lang-client-…`)
que este spec não conhece, e `enforce: false` explícito no nível da org sugere que alguém precisou de
chave em algum deles.

Impacto conhecido: a política bloqueia **criar** chave, não usar as existentes. A chave de
`evinha-importador@evinha-6fc89` continua valendo, mas não poderá ser recriada sem tirar a política.
Como `organizationAdmin`, Liz pode se dar `roles/orgpolicy.policyAdmin`, que é o papel exigido para
gravar política.

## Contrato de API

Não se aplica: nenhuma rota nova ou alterada. Mudança só de CI/CD e IAM.

## Modelo de dados Firestore

Sem mudança no schema, em `firestore.rules` ou em `firestore.indexes.json`. O deploy de rules/indexes
continua igual, só muda a credencial que o executa.

## Smoke end-to-end (Playwright)

**Aplica?** Não. Sem smoke e2e, porque a mudança não toca fluxo de browser (config/deploy puro). A
prova é o próprio deploy real: os jobs `Deploy` de test e prod, o `preview` e o `cleanup` verdes, e
`testinha.jassg.ca` e o canal `pr-N` respondendo 200 depois.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `.claude/procedures/WORKLOAD_IDENTITY.md` | Runbook one-time: habilitar APIs, criar pool, provedor e binding por projeto, setar as variáveis do environment, provar, remover o secret e revogar as chaves. Inclui a verificação de chaves residuais e a nota de fail-closed em rename/transferência do repo. Comandos bash + PowerShell, como os outros runbooks |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `.github/workflows/deploy.yaml` | Job `deploy`: passo de auth conforme D3; o passo "Deploy frontend to Firebase Hosting" vira `run: firebase deploy --only hosting …` (D4); comentário do auth deixa de falar em chave; o cabeçalho (linhas 9–10) aponta também para `WORKLOAD_IDENTITY.md` (Critic R2-N4) |
| `.github/workflows/preview.yaml` | Job `preview`: permissões (D3), auth (D3), Hosting via `hosting:channel:deploy` + URL no step summary e no comentário do PR (D4). Job `cleanup`: bloco `permissions` próprio + auth (D3). O comentário do teto (linha 13) continua dizendo que só o job `preview` escreve no GitHub, mas agora pelo `gh pr comment`, não pelo `action-hosting-deploy` (Critic R1-W3: o comentário no PR fica, Q1) |
| `.claude/conventions/git-workflow.md` | §3 reescrito: credencial federada por environment no lugar da chave, os 3 consumidores (gcloud/Docker, `firebase` rules/indexes, `firebase` hosting). §3 também corrige o nome da SA: hoje diz `evinha-deploy@<project>` para os dois, mas em `test-evinha` é `deploy@` (nota do Passo 8 do runbook). §2, linha "Não usar `action-hosting-deploy@v0` com `expires: 0d`": a action sai, então a regra vira o equivalente da CLI (não apagar canal por `--expires` curto; o cleanup é `hosting:channel:delete`). A regra contra `pull_request_target` fica |
| `.claude/procedures/GITHUB_ENVIRONMENTS.md` | Passo 8: tira a criação da chave (só o `gcloud iam service-accounts keys create` no fim de cada um dos dois blocos, bash e PowerShell; a criação das SAs e os papéis ficam, Critic R2-N2), o parágrafo "A mesma chave alimenta…" e o aviso "⚠️ A chave JSON é credencial sensível", e aponta para `WORKLOAD_IDENTITY.md`. Passo 11: sai `DEPLOY_SA_KEY` (bash e PowerShell), sai a nota sobre recriar a chave de `deploy@test-evinha`, e o título passa de "(7)" para "(6)". Passo 12: entram `GCP_WIF_PROVIDER`/`GCP_DEPLOY_SA`, título "(3 agora, +1…)" passa a "(5 agora, +1…)". Passo 16: sai "e o arquivo de chave por `evinha-deploy-prod.json`". Passo 17: sai `DEPLOY_SA_KEY`, entram as duas variáveis. Parte F: a nota "Environment secrets são acessíveis em PRs do mesmo repo, não de forks. Audiência interna (sem forks) ok." passa a falar da credencial federada (`id-token`) e aponta para as pré-condições de fork do `WORKLOAD_IDENTITY.md` (Critic R2-N3) |
| `.claude/procedures/README.md` | Entrada do `WORKLOAD_IDENTITY.md` na lista *Runbooks existentes*. O runbook novo segue a estrutura obrigatória descrita ali (Critic R2-W2) |
| `.claude/skills/sdd-critico/SKILL.md` | Lente *Deploy / CI* (linha ~184) cita `DEPLOY_SA_KEY` como exemplo de secret de environment; trocar pelos exemplos atuais (`GCP_WIF_PROVIDER`/`GCP_DEPLOY_SA` em `vars`) |
| `specs/STATE.md` | AD-078 novo registra D1–D6 com a prova de test (antes da eval). A linha **Pendente** do AD-077 aponta para o AD-078 e, depois da remoção da chave, vira resolvida. Cabeçalho "Próxima entrada disponível" (hoje diz AD-077, já desatualizado) passa a AD-079 |
| `.claude/memory/abertura-codigo.DNP.md` (gitignorado) | Itens de WIF, revogação e "action de terceiro recebe a chave" fechados; achado `default_workflow_permissions = write` registrado |

## Dependências entre passos

- A infraestrutura de test (APIs → pool → provedor → binding → variáveis) vem antes de qualquer push que
  use o workflow novo em `test`. Cada um desses depende do anterior.
- O runbook vem antes da infraestrutura: os comandos executados são os do runbook, e assim a prova
  também valida o documento.
- Os workflows (`deploy.yaml`, `preview.yaml`) dependem só de saber os nomes das variáveis (D2), não de
  a infraestrutura existir. Mas o push em `test` depende das duas coisas.
- A infraestrutura de prod depende da prova de test (D5 passo 4).
- O PR `develop`→`main` depende da infraestrutura de prod e da eval.
- A remoção de `DEPLOY_SA_KEY` e a revogação das chaves dependem das quatro provas: Deploy de test,
  `preview`, Deploy de prod e `cleanup`.
- AD-078 entra no `STATE.md` **antes** da eval, com a prova de test (Passo 17b). A eval (Passo 18)
  cobre os Passos 1–17b e arquiva o spec como as outras specs com prova pendente da dona (precedente:
  `mise-cicd`/AD-076, arquivada com o Passo 14 de runner pendente). Os Passos 19–23 são da dona,
  depois do arquivamento, e não são gap da eval. O fechamento do AD-077 e os links de prod/preview/
  cleanup no AD-078 entram no Passo 23, registrado em *Quick Tasks Completed* (Critic R1-B1).

## Paralelização

Escopo pequeno e com portões da dona no meio. A execução é sequencial e não precisa de worktree. Os
únicos pares independentes são:
- `deploy.yaml` × `preview.yaml` (arquivos diferentes)
- `git-workflow.md` × `GITHUB_ENVIRONMENTS.md`

Não há ganho que pague dois agentes. Os comandos de GCP e do GitHub mexem em estado real compartilhado
e nunca rodam em paralelo.

## Riscos e questões em aberto

**Para o Critic escrutinar:**

1. **`firebase-tools` 15.10.0 com `external_account` impersonado.** A CLI usa `google-auth-library`,
   que suporta esse tipo de credencial desde a v7. Há relato de sucesso na #174 desde a CLI 10.1.0.
   Não foi provado neste repo. O passo de rules/indexes (que já depende de ADC) é a primeira prova: se
   ele passar, o hosting também passa. Os dois usam o mesmo cliente.
2. **`token_format: access_token` exige que o principal federado consiga `getAccessToken` na SA.**
   `roles/iam.workloadIdentityUser` inclui `iam.serviceAccounts.getAccessToken` para principais
   federados, então não precisa de `serviceAccountTokenCreator` (que o AD-077 removeu de propósito).
   Conferir na doc da action e do IAM.
3. **Fork PR.** Num `pull_request` vindo de fork, o claim `repository` é o do repo **base**
   (`jassg-to/e-vinha`). A condição do provedor sozinha **não** distingue fork. A garantia vem do
   GitHub: run de fork não recebe `id-token: write`, e o repo está com
   `send_write_tokens_to_workflows: false`. Isso corrige a justificativa do edge case do Analyst ("a
   identidade só aceita este repositório"), mas o comportamento esperado se mantém. Mesmo cenário de
   hoje com secrets: fork também não recebe `DEPLOY_SA_KEY`. Registrar isso no runbook como
   pré-condição: **essas duas configurações do repo não podem ser ligadas**.
4. **Escopo do token de test.** A credencial de `test` vale para qualquer job com `environment: test`
   deste repo, inclusive um workflow novo que alguém com push adicione. É o mesmo alcance de hoje, já
   que o secret também é do environment. Restringir por `job_workflow_ref` amarraria cada workflow e
   não muda quem pode escrever no repo.
5. **`gh pr comment --create-if-none`** exige `gh` recente no runner (a flag é de 2025). O `ubuntu-26.04`
   traz `gh` atual, mas confirmar. Se faltar, comentar só no `opened` e editar depois.
6. **Variável vazia em prod antes do passo 4 de D5.** Se alguém fizer push na `main` entre a prova de
   test e a criação da federação de prod, o Deploy de prod falha na autenticação (fail-closed, edge
   case "Prod rodar antes de a federação de prod existir"). Nada é publicado.
7. **Fora de escopo, mas achado agora:** `default_workflow_permissions = write` no repo novo. Os
   workflows declaram `permissions` explícitas, então o efeito hoje é nulo, mas o checklist de
   abertura exige `read`. É uma configuração de uma linha (`gh api -X PUT
   repos/jassg-to/e-vinha/actions/permissions/workflow -f default_workflow_permissions=read`). Fica
   para a Liz decidir fora deste spec.
8. **Prod nunca rodou no repo novo** (Critic R1, `.claude/memory/abertura-codigo.DNP.md`). O merge
   do Passo 20 prova de uma vez a federação de prod **e** o environment `prod` recriado (variáveis,
   `VITE_*`). Se falhar, ler primeiro o passo de auth: falha ali é da federação; falha depois dele é
   do environment. O rollback (reverter o commit) usa a chave de prod, que também nunca rodou neste
   repo. A remoção (Passo 21) continua esperando o Deploy de prod verde.
9. **Repo público e fork** (Critic R1). As duas configurações do Risco 3 valem para repo privado.
   Quando o repo virar público, o GitHub nunca dá `id-token: write` nem secrets a run de fork em
   `pull_request`, independente delas. O runbook registra as duas situações.
10. **Pool e provedor apagados ficam em soft-delete por 30 dias** e o ID não pode ser reusado nesse
    prazo (`undelete` recupera). O runbook manda corrigir provedor com `update`, nunca com
    delete + create (Critic R1).
11. **Domínio autorizado do Auth no preview.** O `hosting:channel:deploy` tenta adicionar a URL do
    canal aos domínios autorizados do Firebase Auth (`syncAuthState`). A SA de deploy não tem papel de
    Auth (AD-077), então isso vira só um aviso no log, igual a hoje com a action, que roda o mesmo
    comando. Não muda nada; só não confundir o aviso com falha da federação.

**Questões resolvidas pela dona (2026-11-08):**

| Pergunta | Resposta |
|---|---|
| Q1 — URL do preview | Manter o comentário no PR (`gh pr comment`, mantém `pull-requests: write`) |
| Q2 — Política contra chave de SA | Não incluir agora (D6 só registra a verificação) |
| Aprovação do plano | Aprovado |

## Checklist do Architect

- [x] Abordagem encaixa no padrão existente (não se aplica handler/service/types: CI/CD; encaixa no reusable `deploy.yaml` + environments, AD-025/AD-077)
- [x] Contrato de API definido (nenhum)
- [x] Mudança de Firestore identificada (nenhuma)
- [x] Auth + checagem de role antes de I/O (não se aplica ao app; no CI, auth falha antes de publicar, D3)
- [x] Mutação com audit (não se aplica)
- [x] CORS considerado (sem mudança de origin)
- [x] Plano de teste: prova por deploy real em quatro pontos (D5); sem testes de código
- [x] Smoke e2e decidido explicitamente (não aplica, justificado)
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Paralelização e file locks declarados
- [x] Frontend (não se aplica)
- [x] pt-BR em mensagens de erro retornadas (não se aplica)
