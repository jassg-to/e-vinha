# Critic Review: Deploy sem chave — Workload Identity Federation

> Fase 3 — Stress-test do plano, em rodadas. Rodada mais recente primeiro.

## Round 1 — 2026-11-08

**Resumo:** O desenho técnico se sustenta. Verifiquei de forma independente, só leitura: `roles/iam.workloadIdentityUser` inclui `iam.serviceAccounts.getAccessToken` (`gcloud iam roles describe`), então `token_format: access_token` não precisa de `serviceAccountTokenCreator`. A org policy `iam.workloadIdentityPoolProviders` é `ALLOW` nos dois projetos. O `firebase-tools` 15.10.0 instalado autentica pela ADC com `GoogleAuth.getAccessToken()` e só loga a falta de `client_email` (`lib/requireAuth.js`). O `hosting:channel:deploy --json` devolve `result.<site>.url`, e as flags `--edit-last --create-if-none` existem no `gh`. Nenhum required check depende do check-run da action. O OIDC `sub` do repo usa o formato imutável. A condição em D1 é CEL válida (`assertion.*` pode ser usado sem mapear, e os claims `*_id` do GitHub são strings). O `principalSet` por `attribute.environment` também é válido. O único blocker é de sequência do pipeline: a eval (Passo 18) vinha antes de cinco passos (19–23), e um deles registrava o AD-078. A eval não teria como dar PASS, e o arquivamento deixaria a remoção da chave, que é o objetivo do spec, fora de qualquer trilha. O resto é cobertura de docs e acertos de texto. Integridade de dados, Firestore, frontend, testes de código e CORS: não se aplicam (CI/CD puro). Segurança: nada encontrado além do já registrado nos Riscos 3/4 do Architect.

### Blockers (aplicados)
| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|
| R1-B1 | Completude / Contradição com o pipeline | A eval (Passo 18) vinha antes dos Passos 19–23, e o Passo 23 era quem criava o AD-078. A `sdd-avaliador` arquiva em PASS e o archive gate exige mudança no `STATE.md` no mesmo range. Ou a eval falhava por passos que não podem rodar antes dela (PR e merge dependem dela), ou arquivava com a remoção do `DEPLOY_SA_KEY` e a revogação das chaves soltas num spec já arquivado | Passo 17b novo (AD-078 com a prova de test **antes** da eval, AD-077 "em andamento", cabeçalho do `STATE.md` para AD-079). Passo 18 cobre 1–17b e trata 19–23 como passos da dona pós-arquivamento, como no `mise-cicd`/AD-076. Passo 23 vira passo da dona/quick task. Architect *Dependências* e D5 passo 5 |

### Warnings
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R1-W1 | Verificação contra o codebase, item 11 | O grep de docs deixava referências de fora: `git-workflow.md` §2 linha 38 (`action-hosting-deploy@v0` com `expires: 0d`; o Passo 10 dizia "se citar"); `GITHUB_ENVIRONMENTS.md` Passo 16 ("arquivo de chave `evinha-deploy-prod.json`"), o parágrafo "A mesma chave alimenta…" e o aviso ⚠️ do Passo 8, e as contagens "(7)" e "(3 agora…)" nos títulos dos Passos 11/12; e `.claude/skills/sdd-critico/SKILL.md:184`, que usa `DEPLOY_SA_KEY` como exemplo | Architect *Arquivos a modificar* (linhas de `git-workflow.md`, `GITHUB_ENVIRONMENTS.md` e a nova linha da skill); tasks Passos 10, 11 e 11b novo (com grep de validação); Delta MODIFICADO |
| R1-W2 | Correção | Edge case "Rerun de um deploy antigo depois do corte → usa a federação" estava errado. Rerun reexecuta o workflow do commit original. Um run anterior ao corte tem `credentials_json` e falha na auth sem o secret. É fail-closed, mas o comportamento descrito não acontece | Analyst, linha do edge case reescrita; runbook passa a registrar isso (tasks Passo 1) |
| R1-W3 | Consistência entre arquivos | Architect mandava o comentário do teto de `preview.yaml` "deixar de citar o comentário no PR", mas a Q1 da Fase 2 manteve o comentário (agora via `gh pr comment`). O coder apagaria uma informação verdadeira | Architect *Arquivos a modificar*, linha do `preview.yaml`; tasks Passo 7 |
| R1-W4 | Correção | D4 não dizia como extrair a URL nem o que fazer se ela viesse vazia. Um `jq` errado comentaria `null` no PR com o job verde | Architect D4 (`jq -r '.result[].url'`, falha se vazia/`null`, conforme o formato verificado na CLI 15.10.0); tasks Passo 7 (também `checks: write` no Done) |
| R1-W5 | Tooling / docs | `git-workflow.md` §3 diz que a SA de deploy é `evinha-deploy@<project>` nos dois ambientes, mas em test é `deploy@test-evinha`. Como o §3 vai ser reescrito, a reescrita tem que corrigir isso, senão o runbook novo e a convenção divergem no nome da SA que recebe o binding | Architect, linha do `git-workflow.md`; tasks Passo 10 |

### Notes
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R1-N1 | Deploy / CI | Prod nunca rodou no repo novo (memória `abertura-codigo.DNP.md`). O merge do Passo 20 prova a federação e o environment `prod` recriado ao mesmo tempo, e o rollback usa uma chave de prod também não provada aqui | Architect Risco 8 (como ler a falha: auth vs. depois da auth) |
| R1-N2 | Segurança | O Risco 3 se apoia em configurações de fork que só valem para repo privado. Público, o GitHub nega `id-token: write` a fork por conta própria | Architect Risco 9; tasks Passo 1 |
| R1-N3 | Operacional | Pool/provedor apagado fica 30 dias em soft-delete e o ID não volta a ser usável. Um "apaga e recria" para corrigir a condição travaria o nome `github`/`e-vinha` | Architect Risco 10; tasks Passo 1 |
| R1-N4 | Operacional | `hosting:channel:deploy` tenta `syncAuthState` (domínio autorizado do Auth) e a SA não tem papel de Auth: aviso no log, igual a hoje com a action. Registrado para não ser confundido com falha da federação | Architect Risco 11 |
| R1-N5 | Verificação | Evidências levantadas nesta rodada (papel, org policy, CLI, `--json`, `gh`, required checks, `sub`) registradas na tabela de evidências | Architect, tabela *Evidências* |
| R1-N6 | Delta | Delta não listava a saída da action e do check-run, nem a troca de permissões do `preview` | Delta MODIFICADO/REMOVIDO |
| R1-N7 | Segurança | O README do `auth` recomenda pôr `gha-creds-*.json` no `.gitignore`/`.dockerignore`. Nada muda com a federação: o arquivo já é gravado hoje com a chave, o contexto do `docker build` é `backend/` e o `public` do Hosting é `frontend/build`, então o arquivo não entra em nenhum dos dois. Com a federação, o arquivo nem tem segredo | Pulado: fora do escopo e sem risco novo |
| R1-N8 | Escopo | Os comentários de `preview.yaml`/`test.yaml`/`prod.yaml` dizem "o default do repo é read", o que hoje é falso (`write`, Architect Risco 7) | Pulado: a correção é a configuração do repo, que o Architect deixou para a Liz fora do spec. Os comentários voltam a valer quando ela corrigir |

### Decisões (para o user)
| ID | Severidade | Finding | Opções | Recomendação |
|----|------------|---------|--------|--------------|

Nenhuma. O R1-B1 foi corrigido mantendo a ordem que a dona aprovou (eval antes do PR para `main`), seguindo o precedente do `mise-cicd`. Não muda escopo.

### Sobrescreve rodadas anteriores
- nenhuma

### Riscos residuais (não verificáveis offline)
- `gh pr comment --edit-last` com `GITHUB_TOKEN`: as flags existem, mas o "último comentário do usuário atual" com o bot `github-actions` só se prova no Passo 19. Se falhar, vale o fallback do Architect Risco 5.
- `firebase-tools` com `external_account` foi verificado no código, não em execução. A primeira prova real é o passo de rules/indexes do Passo 13.
- `ubuntu-26.04` trazer `gh` ≥ a versão com `--create-if-none` (2025): confirmar no log do Passo 19.

### Veredito
Blockers corrigidos, verificar na próxima rodada
