# Branch Protection — proteção assimétrica (`main` PR-only, `develop`/`test` livres)

> ⚠️ **Só vale com o repo público** (ou em plano Pro/Team/Enterprise). Em repo privado na conta free, branch protection rules/rulesets são aceitas pela API mas não bloqueiam merge nem push. Aplicar logo depois de abrir o repositório.
>
> Defesa em profundidade efetiva hoje:
> 1. **Lefthook** (local) — `pre-commit`: gofmt/prettier/eslint (fix-mode), gitleaks, marcadores de conflito; `pre-push`: archive sem STATE.md, go vet, npm check
> 2. **GitHub Actions PR gate** (`preview.yaml`) — 5 status checks (`Archive gate`, `Secrets`, `Backend`, `Frontend`, `E2E`) ficam visíveis como red/green no PR, mas merge não é bloqueado pelo GitHub
>
> Repo público desde 2026-12-05: a proteção abaixo foi **aplicada nessa data** com o JSON da seção 3 (com dois desvios do plano original, explicados lá). Com ela, o GitHub bloqueia o merge enquanto os 5 checks não passarem.
>
> Runbook one-time. Aplicar com token de admin do repo `jassg-to/e-vinha`.
> Status: APLICADA em 2026-12-05 (desvios: `strict: false` e `required_linear_history: false`, ver §3). Para reaplicar, usar o JSON da seção 3, não o do histórico.

---

## Filosofia

- **`main`** é PR-only com 5 required checks (`Archive gate`, `Secrets`, `Backend`, `Frontend`, `E2E`). Push direto bloqueado, force-push bloqueado, deleção bloqueada. `enforce_admins: false` deixa o hotfix-path aberto via UI ("Merge without waiting for requirements"). Os 5 checks vêm dos jobs inline de `preview.yaml`, que dispara só em PRs com base `main`.
- **`develop`** e **`test`** ficam intencionalmente desprotegidos — push direto, force-push, deleção todos permitidos. `develop` é playground puro (nenhum workflow dispara); `test` é o gate de staging (push dispara `test.yaml` → deploy em `test-evinha`). Promoção canônica linear `develop → test → main`, mas é convenção, não trava: `test` aceita push direto sem passar por `develop`. Espaço de experimentação > enforcement nos dois.

Decisão da Liz (sessão de Critic review da Fase C, mantida em AD-025): as atividades do JASSG são semanais e algumas mudanças ficam em teste por períodos prolongados; aprovar/reprovar tudo numa rodada só não faz sentido fora de `main`. Não existe branch `dev` — renomeada para `develop` na migração AD-025.

---

## Pré-requisitos

```bash
gh auth status
```

Deve listar escopo `repo` e `admin:repo_hook`. Se faltar:

```bash
gh auth refresh -s admin:repo
```

---

## 1. Capturar nomes de status checks atuais

O GitHub deriva o nome do check do `name:` do job no workflow. Para garantir que os contexts da regra batem com o que vai aparecer, abrir um PR de teste **contra `main`** primeiro:

1. Criar branch teste: `git switch -c branch-protection-test`
2. Editar qualquer arquivo trivial (ex.: adicionar linha em branco em README), commitar e push
3. Abrir PR contra `main` via UI ou `gh pr create --base main`
4. Aguardar os 5 jobs de check do `preview.yaml` aparecerem (podem falhar — só queremos os nomes):
   ```bash
   gh pr checks <pr-number>
   ```
5. Confirmar que aparecem **exatamente**: `Archive gate`, `Secrets`, `Backend`, `Frontend`, `E2E`
6. Fechar o PR (não mergear): `gh pr close <pr-number>`

Se algum nome divergir, atualizar o array `contexts` abaixo para bater.

---

## 2. Backup da config atual (idempotência)

Antes de aplicar, capturar o estado atual de `main` para poder reverter:

```bash
# bash / git-bash
gh api /repos/jassg-to/e-vinha/branches/main/protection > main-protection-backup.json 2>/dev/null || echo "Sem proteção atual em main"
```

```powershell
# PowerShell
# `try/catch` não pega falha de programa nativo (gh sai com código != 0 sem lançar exceção): testar $LASTEXITCODE
gh api /repos/jassg-to/e-vinha/branches/main/protection 2>$null > main-protection-backup.json
if ($LASTEXITCODE -ne 0) { Remove-Item main-protection-backup.json -ErrorAction SilentlyContinue; Write-Host "Sem proteção atual em main" }
```

---

## 3. Aplicar proteção em `main`

**Aplicada em 2026-12-05** com o JSON abaixo (`gh` devolveu os 5 checks vinculados ao app_id 15368, GitHub Actions). Dois valores diferem do plano original, por decisão da Liz:

- **`required_linear_history: false`** (plano original: `true`). As promoções `test`→`main` são PR com merge commit (como nos PRs #1–#3). Com squash ou rebase, `main` divergiria de `test` a cada promoção.
- **`strict: false`** (plano original: `true`). Com promoção por merge commit, `main` sempre tem um merge commit que `test` não tem. Com `strict: true`, todo PR de promoção ficaria desatualizado e exigiria mergear `main` em `test`, o que dispara redeploy de `test`.

O JSON abaixo é o aplicado. Ele é a fonte da verdade para reaplicar.

### bash / git-bash

```bash
gh api -X PUT /repos/jassg-to/e-vinha/branches/main/protection --input - << 'EOF'
{
  "required_status_checks": {
    "strict": false,
    "contexts": ["Archive gate", "Secrets", "Backend", "Frontend", "E2E"]
  },
  "required_pull_request_reviews": {
    "required_approving_review_count": 0,
    "dismiss_stale_reviews": false,
    "require_code_owner_reviews": false
  },
  "enforce_admins": false,
  "restrictions": null,
  "required_linear_history": false,
  "allow_force_pushes": false,
  "allow_deletions": false
}
EOF
```

### PowerShell

```powershell
$body = @'
{
  "required_status_checks": {
    "strict": false,
    "contexts": ["Archive gate", "Secrets", "Backend", "Frontend", "E2E"]
  },
  "required_pull_request_reviews": {
    "required_approving_review_count": 0,
    "dismiss_stale_reviews": false,
    "require_code_owner_reviews": false
  },
  "enforce_admins": false,
  "restrictions": null,
  "required_linear_history": false,
  "allow_force_pushes": false,
  "allow_deletions": false
}
'@
$body | gh api -X PUT /repos/jassg-to/e-vinha/branches/main/protection --input -
```

### fish (Linux, shell primário da Liz)

Here-doc não existe em fish. Mesmo JSON, em uma linha, via `printf`:

```fish
printf '%s' '{"required_status_checks":{"strict":false,"contexts":["Archive gate","Secrets","Backend","Frontend","E2E"]},"required_pull_request_reviews":{"required_approving_review_count":0,"dismiss_stale_reviews":false,"require_code_owner_reviews":false},"enforce_admins":false,"restrictions":null,"required_linear_history":false,"allow_force_pushes":false,"allow_deletions":false}' | gh api -X PUT /repos/jassg-to/e-vinha/branches/main/protection --input -
```

> Alternativa cross-shell (sem here-doc): salvar o JSON em `main-protection.json` e usar `gh api -X PUT /repos/jassg-to/e-vinha/branches/main/protection --input main-protection.json`.

**Observação crítica:** `required_pull_request_reviews` é um **objeto presente** (não `null`) com `required_approving_review_count: 0`. Isso ativa "Require a pull request before merging" no GitHub, bloqueando push direto a `main`. Com `null`, GitHub permitiria push direto mesmo com required checks.

---

## 4. `develop` / `test` — NÃO aplicar proteção

Documentar explicitamente: `develop` e `test` são intencionalmente desprotegidos. **Não rodar `gh api PUT` nessas branches.**

Se houver proteção legada (de antes desta procedure), remover:

```bash
# bash / PowerShell — idêntico
gh api -X DELETE /repos/jassg-to/e-vinha/branches/develop/protection
gh api -X DELETE /repos/jassg-to/e-vinha/branches/test/protection
```

Se nunca houve proteção, o DELETE retorna 404 — comportamento esperado.

---

## 5. Verificação pós-aplicação

```bash
# main deve mostrar os 5 contexts + required_pull_request_reviews objeto presente
gh api /repos/jassg-to/e-vinha/branches/main/protection

# Verificação somente leitura (fish ou bash): resumo dos campos que importam
gh api /repos/jassg-to/e-vinha/branches/main/protection --jq '{contexts: .required_status_checks.contexts, strict: .required_status_checks.strict, app_ids: [.required_status_checks.checks[].app_id], linear: .required_linear_history.enabled, force_push: .allow_force_pushes.enabled, deletions: .allow_deletions.enabled, enforce_admins: .enforce_admins.enabled}'

# develop e test devem retornar 404 (sem proteção)
gh api /repos/jassg-to/e-vinha/branches/develop/protection
gh api /repos/jassg-to/e-vinha/branches/test/protection
```

Checklist visual no console:
- `required_status_checks.contexts` contém `Archive gate`, `Secrets`, `Backend`, `Frontend`, `E2E`
- `required_status_checks.strict` é `false` (desvio aplicado, ver §3)
- `required_pull_request_reviews` é um objeto (não `null`)
- `enforce_admins.enabled` é `false`
- `required_linear_history.enabled` é `false` (desvio aplicado, ver §3)
- `allow_force_pushes.enabled` é `false`
- `allow_deletions.enabled` é `false`

---

## 6. Desabilitar `main` temporariamente (e.g., emergência)

```bash
gh api -X DELETE /repos/jassg-to/e-vinha/branches/main/protection
```

Re-aplicar depois com o comando da seção 3.

---

## 7. Hotfix path

`enforce_admins: false` permite Liz mergear PR pra `main` mesmo com checks vermelhos via UI ("Merge without waiting for requirements to be met"). Use com parcimônia — defesa em profundidade existe para evitar acidentes, não para virar bypass de rotina.

---

## Cross-references

- `specs/STATE.md` AD-019 — Fase C do harness
- `.github/workflows/preview.yaml` — onde os 5 status checks são gerados
- `lefthook.yaml` — espelho local dos mesmos gates
