# Critic Review: Deploy sem chave — Workload Identity Federation

> Fase 3 — Stress-test do plano, em rodadas. Rodada mais recente primeiro.

## Round 2 — 2026-11-08

**Resumo:** As correções da Round 1 estão certas e coerentes entre os quatro arquivos: o Passo 17b (AD-078 antes da eval) bate com D5 passo 5 e com *Dependências*; a eval cobre 1–17b e o archive gate (`spec-archive-gate-range.mjs`) só exige `STATE.md` no mesmo range do arquivamento, o que o 17b garante; as linhas de `git-workflow.md`, `GITHUB_ENVIRONMENTS.md` e da skill citam trechos que existem nos arquivos reais (contagens "(7)" e "(3 agora…)" conferem com os 7 secrets e as 4 variáveis do environment `test` hoje); o edge case de rerun e o comentário do teto do `preview.yaml` estão consistentes; `total_steps` = 25 confere. Revalidei contra o estado real, só leitura: nenhum pool nos dois projetos, IAM das duas SAs de deploy vazio (os Done dos Passos 4/16 são alcançáveis), `prod` restrito a `main` (igual à condição de D1), `test` sem política de branch (por isso a condição de test não tem `ref`), `hosting:channel:deploy` pede só permissões que `firebasehosting.admin` tem e o `syncAuthState` é só aviso. Nenhum blocker. Os achados são um critério de Done impossível (o `actionlint` acusa erros pré-existentes no repo inteiro) e cobertura de doc que a Round 1 não pegou (`.claude/procedures/README.md`). Integridade de dados, Firestore, frontend, testes de código, CORS: não se aplicam. Segurança: nada encontrado além dos Riscos 3/4/9 já registrados. Contradição com AD/B: nada (AD-025 e AD-077 respeitados; o cabeçalho do `STATE.md` tem `B-002`/`L-018` corretos, só o AD está defasado, e o 17b já corrige).

### Herdado da Round 1
| Item | Resposta do user | Onde corrigido |
|------|------------------|----------------|

Nenhum: a Round 1 não deixou decisão aberta.

### Blockers (aplicados)
| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|

Nenhum.

### Warnings
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R2-W1 | Tooling / Verificação item 6 | O Done do Passo 9 ("sem erro") é inalcançável. Rodei `actionlint` 1.7.12 nos workflows **atuais**: acusa `runner-label` em todos os 13 `runs-on: ubuntu-26.04` (a versão não conhece o label) e 3 `SC2086:info` nos jobs `archive-gate`/`secrets` do `preview.yaml`, fora do escopo. O coder ou falharia o passo, ou "consertaria" jobs que o spec não toca. Além disso, o `actionlint` do PATH é um shim do mise sem versão setada, que falha com `No version is set for shim`; e o caminho `nix` pedia autorização que um subagente não tem como obter | tasks Passo 9: comando exato via `mise exec actionlint@1.7.12 shellcheck@0.11.0 -- actionlint -ignore … -oneline` (já instalados, sem `nix`) e Done = só os 3 `SC2086` pré-existentes, nada nos jobs `deploy`/`preview`/`cleanup`. Architect, tabela *Evidências* (baseline) |
| R2-W2 | Verificação item 11 | `.claude/procedures/README.md` define a **estrutura obrigatória** de runbook (`> Status:`, `## Pré-requisitos`, `## Passos`, `## Verificação`, `## Sintomas se faltar`, `## Cross-references`) e mantém a lista *Runbooks existentes*. O Passo 1 não citava nenhum dos dois: o runbook novo sairia fora do formato e sem entrada no índice | tasks Passo 1 (formato + entrada no README, com grep no Done); Architect *Arquivos a modificar* (linha nova do README); Delta ADICIONADO |

### Notes
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R2-N1 | Consistência entre arquivos | O edge case de fork no Analyst ainda dava como motivo "a identidade só aceita este repositório", que o Architect Risco 3 mostra ser falso (o claim `repository` de um PR de fork é o do repo base). Comportamento igual, justificativa errada | Analyst, linha do edge case |
| R2-N2 | Correção | "tira a criação da chave (os dois blocos bash/PowerShell)" podia ser lido como apagar os dois blocos inteiros do Passo 8, que também criam as SAs e dão os papéis | Architect, linha do `GITHUB_ENVIRONMENTS.md` (só o `keys create` de cada bloco) |
| R2-N3 | Verificação item 11 | `GITHUB_ENVIRONMENTS.md` Parte F: "Environment secrets são acessíveis em PRs do mesmo repo, não de forks. Audiência interna (sem forks) ok." fica desatualizado (a credencial passa a ser `id-token`, e o repo vai a público) | Architect, linha do `GITHUB_ENVIRONMENTS.md`; tasks Passo 11; Delta MODIFICADO |
| R2-N4 | Verificação item 11 | O cabeçalho do `deploy.yaml` (linhas 9–10) aponta o bootstrap só para `GITHUB_ENVIRONMENTS.md`; quem lê o workflow não acharia o runbook da federação | Architect, linha do `deploy.yaml`; tasks Passo 6 |
| R2-N5 | Escopo / outras specs | `specs/dump-producao-teste/Analyst.md:165` ("Credenciais hoje") descreve a credencial de CI como `secrets.DEPLOY_SA_KEY`. Fica desatualizado depois do Passo 21, mas aquela spec usa ADC da dona, não a credencial de CI, então não há dependência | Pulado: fora do escopo de escrita desta rodada (outra spec). A Fase 2 daquela spec relê o estado real |
| R2-N6 | Verificação | Evidências desta rodada (environments, IAM vazio das SAs, permissões do `hosting:channel:deploy`, baseline do `actionlint`) | Architect, tabela *Evidências* |

### Decisões (para o user)
| ID | Severidade | Finding | Opções | Recomendação |
|----|------------|---------|--------|--------------|

Nenhuma.

### Sobrescreve rodadas anteriores
- nenhuma

### Riscos residuais (não verificáveis offline)
- Os três da Round 1 continuam (`gh pr comment --edit-last` com o bot, `firebase-tools` com `external_account` em execução, versão do `gh` no runner).
- `jq -r '.result[].url'` assume que o `--json` do `hosting:channel:deploy` sai limpo no stdout (avisos como o do `syncAuthState` vão para o logger, não para o JSON). Verificado no código da 15.10.0, não em execução: a primeira prova é o Passo 19, e o passo já falha fechado se a URL vier vazia.

### Veredito
Aprovado

---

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
