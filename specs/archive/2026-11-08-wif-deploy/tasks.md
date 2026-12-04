# Tasks: Deploy sem chave — Workload Identity Federation

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança ou um conjunto de comandos de um recurso.
> Dependências e paralelização em Architect.md. Os passos marcados **⏸ dona** são executados ou
> autorizados pela Liz: push em `test`/`main`, PR e remoção de credencial. O coder para neles e espera.
> Comandos de GCP e do GitHub alteram estado real: rodar exatamente os do runbook, um recurso por vez,
> e conferir o resultado antes do próximo.

### Camada: Runbook
- [x] Passo 1: criar `.claude/procedures/WORKLOAD_IDENTITY.md` no formato obrigatório de `.claude/procedures/README.md` (linha `> Status: PENDING`, `## Pré-requisitos`, `## Passos`, `## Verificação`, `## Sintomas se faltar`, `## Cross-references`) e acrescentar a entrada dele na lista *Runbooks existentes* do mesmo README (Critic R2-W2). Conteúdo: pré-condições (as configurações de fork PR do repo continuam `false` enquanto privado; público, o GitHub já nega `id-token` a fork — Architect Riscos 3 e 9), nota de que provedor errado se corrige com `update`, nunca delete + create (soft-delete de 30 dias, Risco 10), nota de que rerun de run anterior ao corte falha na auth e pede run novo (Analyst, edge case de rerun), habilitar APIs, pool `github`, provedor `e-vinha` com o mapeamento e a condição de D1 (test e prod), binding `workloadIdentityUser` por `attribute.environment`, as variáveis de D2, a ordem de corte de D5, remoção do secret, revogação das chaves com verificação (`keys list --managed-by=user` vazio), a nota de fail-closed em rename/transferência. Done: cada comando do Architect está no runbook, em bash e PowerShell; `grep -n WORKLOAD_IDENTITY .claude/procedures/README.md` mostra a entrada.

### Camada: GCP + GitHub — test
- [x] Passo 2: habilitar `iam`, `iamcredentials` e `sts` em `test-evinha`. Done: `gcloud services list --enabled` lista as três.
- [x] Passo 3: criar o pool `github` e o provedor `e-vinha` em `test-evinha` com a condição de test. Done: `describe` do provedor mostra a condição e o mapeamento exatos de D1, `state: ACTIVE`.
- [x] Passo 4: binding `roles/iam.workloadIdentityUser` em `deploy@test-evinha` para `principalSet://…/966421180512/…/attribute.environment/test`. Done: `get-iam-policy` da SA mostra só esse membro nesse papel.
- [x] Passo 5: setar `GCP_WIF_PROVIDER` e `GCP_DEPLOY_SA` no environment `test`. Done: `gh api …/environments/test/variables` lista as duas com os valores de D2. `DEPLOY_SA_KEY` **continua** lá.

### Camada: Workflows
- [x] Passo 6: `deploy.yaml`, job `deploy`: auth conforme D3 e Hosting via `firebase deploy --only hosting` (D4); o cabeçalho (linhas 9–10, "Bootstrap … ver GITHUB_ENVIRONMENTS.md") passa a citar também `WORKLOAD_IDENTITY.md` (Critic R2-N4). Done: nenhuma ocorrência de `DEPLOY_SA_KEY` nem de `action-hosting-deploy` no arquivo.
- [x] Passo 7: `preview.yaml`, job `preview`: permissões (D3: `contents: read`, `pull-requests: write`, `id-token: write`), auth (D3) e `hosting:channel:deploy` com a URL (`jq -r '.result[].url'`, falha se vazia ou `null`) no step summary e no comentário do PR via `gh pr comment --edit-last --create-if-none` com `GH_TOKEN: ${{ github.token }}` (D4). Comentário do teto (linha 13) passa a citar o `gh pr comment` no lugar da action. Done: nenhuma ocorrência de `DEPLOY_SA_KEY`, `action-hosting-deploy` nem `checks: write` no arquivo.
- [x] Passo 8: `preview.yaml`, job `cleanup`: bloco `permissions` próprio + auth (D3). Done: `grep DEPLOY_SA_KEY .github/` vazio.
- [x] Passo 9: validar os workflows com `mise exec actionlint@1.7.12 shellcheck@0.11.0 -- actionlint -ignore 'label "ubuntu-26.04" is unknown' -oneline` (já instalados no mise da máquina; não precisa de `nix`). Não usar o `actionlint` cru do PATH: o shim global existe, mas sem versão setada ele falha com `No version is set for shim`. Done: a saída tem **só** os 3 `SC2086:info` pré-existentes dos jobs `archive-gate` e `secrets` do `preview.yaml` (baseline medido na Critic R2, fora de escopo); nenhum achado nos jobs `deploy`, `preview` e `cleanup`. O `-ignore` cobre o `runner-label`: a versão 1.7.12 não conhece `ubuntu-26.04` e acusa os 13 `runs-on` do repo (Critic R2-W1).

### Camada: Docs
- [x] Passo 10: `.claude/conventions/git-workflow.md` §3 (consumidores + nome da SA de test `deploy@`) e §2 (linha "Não usar `action-hosting-deploy@v0` com `expires: 0d`"), conforme Architect.
- [x] Passo 11: `.claude/procedures/GITHUB_ENVIRONMENTS.md`, Passos 8/11/12/16/17, a nota da chave de test, as contagens nos títulos dos Passos 11 e 12 e a nota de fork da Parte F, conforme Architect.
- [x] Passo 11b: `.claude/skills/sdd-critico/SKILL.md`, lente *Deploy / CI*: trocar o exemplo `DEPLOY_SA_KEY` por `GCP_WIF_PROVIDER`/`GCP_DEPLOY_SA`. Done: `grep -rn -E "DEPLOY_SA_KEY|action-hosting-deploy|firebaseServiceAccount|credentials_json" .claude/conventions .claude/procedures .claude/skills .claude/anti-patterns CLAUDE.md docs .github` só retorna o `WORKLOAD_IDENTITY.md` (que cita o secret ao mandar removê-lo). _(Coder: além do runbook, o grep também acha o índice em `.claude/procedures/README.md` e duas menções em `git-workflow.md` §3 que explicam por que a action saiu e proíbem `credentials_json` como fallback; são referências intencionais, não uso.)_
- [x] Passo 12: commit do coder (workflows + runbook + docs) em `develop`.

### Camada: Prova de test
- [x] Passo 13 **⏸ dona**: push `develop`→`test`. Done: run do `Test` verde nos três jobs, o passo de auth mostra impersonação de `deploy@test-evinha`, `testinha.jassg.ca` responde 200. Anotar o link do run.
  - *Prova: https://github.com/jassg-to/e-vinha/actions/runs/42556281009 (`c78aea1`, 2026-11-08), auth com `workload_identity_provider` + `service_account: deploy@…`, Docker/rules/Cloud Run/Hosting verdes, `testinha.jassg.ca` 200. O run 42553295393 (`2b835e1`) não chegou ao Deploy: dois E2E dependentes de timing, corrigidos em `c78aea1` (quick task no STATE.md).*

### Camada: GCP + GitHub — prod (só depois do Passo 13)
- [x] Passo 14: habilitar `sts` em `evinha-6fc89` (`iam`/`iamcredentials` já ligadas). Done: `services list` lista as três.
- [x] Passo 15: pool `github` + provedor `e-vinha` em `evinha-6fc89` com a condição de prod (com `ref == refs/heads/main`). Done: `describe` confere com D1.
- [x] Passo 16: binding em `evinha-deploy@evinha-6fc89` para `principalSet://…/463207212434/…/attribute.environment/prod`. Done: `get-iam-policy` confere.
- [x] Passo 17: `GCP_WIF_PROVIDER` e `GCP_DEPLOY_SA` no environment `prod`. Done: variáveis listadas; `DEPLOY_SA_KEY` continua lá.

- [x] Passo 17b: `specs/STATE.md`: AD-078 novo (D1–D6, link do run do Passo 13 como prova de test, prod/preview/cleanup "pendente — Passos 19–20, dona"); a linha **Pendente** do AD-077 passa a "em andamento, ver AD-078"; cabeçalho "Próxima entrada disponível" passa a AD-079. Commit do coder. Done: `grep -n "AD-078" specs/STATE.md` mostra a entrada e a referência no AD-077.

### Camada: Eval → prova de prod
- [x] Passo 18 _(PASS em 2026-11-09)_: `sdd-avaliador` (Fase 5) sobre os Passos 1–17b. Os Passos 19–23 são da dona, depois do arquivamento (precedente `mise-cicd`/AD-076), e não contam como gap (Architect, *Dependências*).
- [x] Passo 19 **⏸ dona** _(2026-11-28/29; runs de preview 46160836000, 46177641598, 46221270584, links no AD-078)_: abrir PR `develop`→`main`. Done: job `Deploy preview channel` verde, URL do canal no resumo do run responde 200.
- [x] Passo 20 **⏸ dona** _(2026-11-28/29; prod 46162146116, 46188556273, 46222057216; job `cleanup` verde nos runs de fechamento 46162146761, 46188556447, 46222057615. **Ressalva, a confirmar:** o sumiço do canal `pr-N` em `hosting:channel:list` não foi conferido separadamente)_: merge do PR. Done: run do `Prod` verde, `cleanup` verde (canal `pr-N` some de `firebase hosting:channel:list`), app de prod responde 200. Anotar os links.

### Camada: Remoção da credencial longa (só depois dos Passos 13, 19 e 20)
- [x] Passo 21 **⏸ dona** _(2026-11-16)_: `gh secret delete DEPLOY_SA_KEY --env test` e `--env prod`. Done: os secrets dos dois environments não listam mais `DEPLOY_SA_KEY`.
- [x] Passo 22 **⏸ dona** _(2026-11-16)_: revogar `d954d9c6…` e `12a1459b…` (`deploy@test-evinha`), `b863f4cd…` e `23651d8d…` (`evinha-deploy@evinha-6fc89`). Done: `keys list --managed-by=user` vazio nas duas SAs.
- [x] Passo 23 **⏸ dona** _(2026-12-03; AD-077/AD-078 e Quick Tasks atualizados; `.claude/memory/abertura-codigo.DNP.md` não tocado)_ (ou sessão de quick task): `specs/STATE.md`: links dos runs de preview, prod e cleanup no AD-078; linha Pendente do AD-077 resolvida, apontando para o AD-078; entrada em *Quick Tasks Completed*. Atualizar `.claude/memory/abertura-codigo.DNP.md` (o spec já está em `specs/archive/`).
