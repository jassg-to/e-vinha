# Delta: Deploy sem chave — Workload Identity Federation

## ADICIONADO

- Identidade federada por projeto (`test-evinha`, `evinha-6fc89`), aceitando só este repositório e o environment correspondente.
- Variáveis de environment com os identificadores da federação.
- Runbook de criação e de recuperação (repo renomeado/transferido), com entrada no índice `.claude/procedures/README.md`.

## MODIFICADO

- Autenticação do job `Deploy` (`deploy.yaml`) e dos jobs `preview`/`cleanup` (`preview.yaml`): **chave JSON em `DEPLOY_SA_KEY`** → **credencial efêmera por execução**.
- Deploy de Hosting: **recebe o JSON da chave** → **usa a credencial federada** (sujeito à verificação da action na Fase 2).
- `git-workflow.md` §2 (nota sobre `action-hosting-deploy` com `expires: 0d`) e §3, e `GITHUB_ENVIRONMENTS.md` (Passos 8, 11, 12, 16 e 17, com as contagens dos títulos, e a nota de fork da Parte F): descrevem a federação, não mais a chave.
- Permissões do job `preview`: sai `checks: write`, entra `id-token: write`. Job `cleanup` ganha bloco `permissions` próprio.
- Exemplo de secret na lente *Deploy / CI* da skill `sdd-critico` (`DEPLOY_SA_KEY` → variáveis da federação).
- AD-077: pendência "substituir a chave por WIF" vira concluída; AD-078 novo registra a federação.

## REMOVIDO

- Secret `DEPLOY_SA_KEY` em `test` e `prod`.
- Todas as chaves de usuário das SAs `deploy@test-evinha` e `evinha-deploy@evinha-6fc89`.
- `FirebaseExtended/action-hosting-deploy@v0` nos dois workflows, e com ele o check-run "Deploy preview" que a action criava (não é required check: os 5 de `BRANCH_PROTECTION.md` são `Archive gate`/`Secrets`/`Backend`/`Frontend`/`E2E`).
