# FIRESTORE BOOTSTRAP

> One-time setup para criar o banco Firestore num projeto Firebase novo.
> Status: COMPLETED em 2026-06-02 para `test-evinha` (migração AD-025 — ver [GITHUB_ENVIRONMENTS.md](GITHUB_ENVIRONMENTS.md) Passo 5). `evinha-6fc89` (prod) já existe.
>
> **Alvos atuais:** `test-evinha` (staging, testinha.jassg.ca) e `evinha-6fc89` (prod, evinha.jassg.ca). O antigo `evinha-dev` é aposentado no cutover da AD-025.

---

## Pré-requisitos

- `gcloud` CLI instalado e autenticado (`gcloud auth login`)
- Projeto Firebase criado no console
- `FIREBASE_PROJECT_ID` do projeto alvo em mãos (ex.: `test-evinha` ou `evinha-6fc89`)

Verificar autenticação:
```bash
gcloud auth list
gcloud config get-value project
```

---

## Passos

### 1. Habilitar a API do Firestore

```bash
# linux/macOS/PowerShell — comando idêntico
gcloud services enable firestore.googleapis.com --project <FIREBASE_PROJECT_ID>
```

### 2. Criar o banco Firestore

```bash
# linux/macOS/git-bash — a continuação de linha `\` é bash
gcloud firestore databases create \
  --location=northamerica-northeast2 \
  --project <FIREBASE_PROJECT_ID>
```

```powershell
# PowerShell — a continuação de linha é a crase (`), não `\`
gcloud firestore databases create `
  --location=northamerica-northeast2 `
  --project <FIREBASE_PROJECT_ID>
```

- **`--location=northamerica-northeast2`** (Montreal) é obrigatório e **permanente** — não pode ser alterado após criação. Por compliance de dados canadenses (CAD).
- Modo padrão é Native (correto para este projeto). Não usar Datastore mode.

### 3. Habilitar a API do Cloud Run (se o projeto recebe deploy de `deploy.yaml`)

```bash
gcloud services enable run.googleapis.com --project <FIREBASE_PROJECT_ID>
```

> **Por quê (L-002):** o `gcloud run deploy` do `deploy.yaml` tenta auto-habilitar `run.googleapis.com`, mas a **SA de deploy não consegue** — tem `run.admin`, não `serviceusage.serviceUsageAdmin`. Sem habilitar antes com a conta owner, o 1º deploy morre com `Permission denied to enable service [run.googleapis.com]` (`AUTH_PERMISSION_DENIED`). `firestore`/`artifactregistry`/`firebasehosting`/`firebaserules` geralmente já vêm on; `run.googleapis.com` num projeto novo **não**. As outras já vinham habilitadas em `test-evinha`.

---

## Verificação

```bash
# linux/macOS/PowerShell — comando idêntico
gcloud firestore databases describe '(default)' --project <FIREBASE_PROJECT_ID>
```

Esperado: saída mostra `locationId: northamerica-northeast2` e `type: FIRESTORE_NATIVE`.

Alternativa: console GCP → Firestore → banco `(default)` deve aparecer na região correta.

---

## Sintomas de problemas comuns

- Backend devolve **500 "erro interno"** em qualquer rota que toca o Firestore (sem log específico de "banco não encontrado")
- Emulator funciona normalmente — a falha só aparece em dev/prod contra o Firebase real

---

## Quando marcar como COMPLETED

Quando o passo de verificação retornar sucesso para o projeto alvo, adicionar no topo deste arquivo:

```
## Status: COMPLETED em YYYY-MM-DD (projeto: <FIREBASE_PROJECT_ID>)
```

Manter o conteúdo abaixo para referência histórica — não deletar.

---

## Cross-references

- AD-012 em [specs/STATE.md](../../specs/STATE.md) — CI/CD per branch, região permanente
- [.claude/conventions/firebase.md](../conventions/firebase.md) §6 (Região — `northamerica-northeast2` permanente)
- [.claude/conventions/git-workflow.md](../conventions/git-workflow.md) — branches → environments, deploy de rules por env
