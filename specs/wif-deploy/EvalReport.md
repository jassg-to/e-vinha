# Eval Report: Deploy sem chave — Workload Identity Federation

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador (2026-11-09), sobre os Passos 1–17b.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
> Os Passos 19–23 (PR → preview, merge → prod + cleanup, remoção do secret, revogação das chaves,
> fechamento do AD-077) são da dona, depois do arquivamento, e não são gap desta eval
> (Architect, *Dependências*; precedente `mise-cicd`/AD-076).

## Sensores computacionais

Feature de CI/CD + IAM + docs, sem código de app. Backend não foi tocado, então não roda backend sob
emulador. O frontend só mudou em dois e2e da quick task de 2026-11-08 (commit `c78aea1`, fora do spec).

| Check | Resultado |
|-------|-----------|
| Backend vet / tests / integration / coverage | — não se aplica (nenhum arquivo de `backend/` no diff desde a baseline `7253c99`) |
| Frontend lint (`just lint`) | ✅ prettier + eslint limpos |
| Frontend svelte-check (`just check`) | ✅ 663 arquivos, 0 erros, 0 warnings |
| Frontend build / vitest | — não se aplica (sem mudança em `src/`) |
| E2E Playwright | — não se aplica (Architect, *Smoke*: sem fluxo de browser). Os dois e2e da quick task passaram no CI do run 42556281009 (jobs Validate + E2E verdes) |
| Firestore rules | — sem mudança |
| actionlint 1.7.12 + shellcheck 0.11.0 (`-ignore` do label `ubuntu-26.04`) | ✅ só os 3 `SC2086:info` pré-existentes (`preview.yaml` 32/37/71, jobs `archive-gate`/`secrets`), igual ao baseline; nada em `deploy`/`preview`/`cleanup` |
| grep `DEPLOY_SA_KEY\|action-hosting-deploy\|firebaseServiceAccount\|credentials_json` (Done do Passo 11b) | ✅ zero nos workflows; só o runbook, sua entrada no README e duas menções intencionais em `git-workflow.md` §3 |
| Infra GCP ao vivo (só leitura) | ✅ `iam`/`iamcredentials`/`sts` ligadas nos dois projetos; provedor `e-vinha` `ACTIVE` nos dois, condição e mapeamento idênticos a D1 (prod com `ref == refs/heads/main`); `get-iam-policy` das duas SAs com **só** o principalSet `attribute.environment/<env>` em `workloadIdentityUser` |
| GitHub environments ao vivo | ✅ `GCP_WIF_PROVIDER`/`GCP_DEPLOY_SA` em `test` e `prod` com os valores de D2; `DEPLOY_SA_KEY` ainda nos dois (esperado até o Passo 21) |
| Prova de test (run 42556281009, `c78aea1`, branch `test`) | ✅ `success`, Validate/E2E/Deploy verdes; log do auth com `workload_identity_provider` + `service_account: deploy@…`; `firebase deploy --only hosting` até "release complete"; `testinha.jassg.ca` 200 |

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os arquivos de *Arquivos a criar/modificar* existem e implementam o descrito. `abertura-codigo.DNP.md` adiado ao Passo 23 por desenho |
| COMPORTAMENTO | ✅ | Auth federada nos três jobs, falha no passo de auth (`token_format: access_token`), sem fallback; isolamento test × prod por projeto + binding por environment; prod só da `main` |
| EDGE CASES | ✅ | Fork (privado/público), sem `id-token`, rerun pré-corte, prod antes da federação, rename/transferência, rollback e soft-delete cobertos no runbook (Pré-requisitos, Passos 2/5, *Sintomas se faltar*) |
| TESTS | ✅ | Sem teste de código por desenho; Done do Passo 13 atendido pelo run 42556281009. Caminhos de preview/cleanup/prod provados nos Passos 19–20 (ver O1–O2) |
| PADRÕES | ✅ | Runbook no formato obrigatório do README de procedures; `id-token: write` só nos jobs que autenticam; teto do `preview.yaml` segue `contents: read`; `checks: write` removido |
| SEGURANÇA | ✅ | Zero `credentials_json`/`pull_request_target`/action de Hosting; identificadores em `vars.*`; condição por repo (nome + IDs) + environment (+ `ref` em prod); o step novo do preview passa valores por `env:` e com aspas |
| CONFIG | ✅ | Variáveis no runbook (Passo 4) e no `GITHUB_ENVIRONMENTS.md` (Passos 12 e 17); títulos "(6)" e "(5 agora, +1…)" corretos |
| NO EXTRAS | ✅ | Só os dois e2e de `c78aea1`, commit separado e registrado como quick task, fora do AD-078 |
| E2E | ✅ | Não se aplica (CI/CD + IAM, sem fluxo de browser); a prova é o deploy real |

## Findings

Nenhum ❌ nem ⚠️. Observações de risco residual, todas já cobertas pelos passos da dona:

- **O1** — `preview.yaml`, step "Deploy to Firebase Hosting preview channel": `out=$(firebase … --json)` + `jq` sob `set -euo pipefail` assume stdout só com JSON; se a CLI escrever algo a mais no stdout, o `jq` quebra antes do `echo "$out"` amigável. E `gh pr comment --edit-last --create-if-none` com `github.token` (usuário bot) ainda não rodou. Os dois só são exercitados no Passo 19; uma falha ali para o job `preview` (environment `test`), sem efeito em prod, e o Passo 21 espera a prova.
- **O2** — Deploy de prod e `cleanup` não rodaram: a federação de prod está conferida ao vivo, e o environment `prod` recriado nunca rodou neste repo (Risco 8, já registrado). Prova nos Passos 19–20.
- **O3** — Comentário "o default do repo também é read" (`preview.yaml` e callers) segue falso enquanto `default_workflow_permissions = write` (Risco 7, fora de escopo; Critic R1-N8 pulada de propósito).
- **O4** — Runbook, Passo 5: a frase "Então repetir os Passos 1–4 com as variáveis de prod (Passo 6)" é redundante com o Passo 6; não induz erro.

## Triagem

| ID | Critério | Finding | Decisão |
|----|----------|---------|---------|
| O1 | TESTS | Script do preview e `gh --edit-last` não provados | aceitar — prova é o Passo 19 por desenho; falha é fail-closed e isolada em `test` |
| O2 | TESTS | Prod e cleanup não provados | aceitar — Passos 19–20 por desenho; remoção da chave espera as provas |
| O3 | PADRÕES | Comentário "default read" falso | aceitar — pré-existente e fora de escopo (Risco 7) |
| O4 | CONTRATO | Frase redundante no runbook | aceitar — cosmético, sem impacto |

### Escolhidos para a rodada de correção

Nenhum.

## Veredito

- [x] **PASS** — todos os critérios ✅, pronto para arquivar
- [ ] **PARTIAL PASS**
- [ ] **FAIL**
