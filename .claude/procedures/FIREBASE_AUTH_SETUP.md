# FIREBASE AUTH SETUP

> One-time setup do Identity Platform + Google OAuth para um projeto Firebase.
> Status: PENDING para `test-evinha` (migração AD-025 — ver [GITHUB_ENVIRONMENTS.md](GITHUB_ENVIRONMENTS.md) Passo 6). `evinha-6fc89` (prod) já configurado.
>
> **Alvos atuais:** `test-evinha` (domínio autorizado `testinha.jassg.ca`) e `evinha-6fc89` (`evinha.jassg.ca`). O antigo `evinha-dev`/`devinha.jassg.ca` é aposentado no cutover da AD-025.

---

## Pré-requisitos

- Acesso ao console Firebase com permissão de Owner ou Editor no projeto alvo
- Projeto Firebase criado (ver `FIRESTORE_BOOTSTRAP.md` se o banco ainda não foi criado)
- Custom domain do environment disponível (ex.: `evinha.jassg.ca` para prod, `testinha.jassg.ca` para staging)

---

## Passos

### 1. Habilitar Identity Platform

1. Abrir [console.firebase.google.com](https://console.firebase.google.com)
2. Selecionar o projeto alvo (`test-evinha` ou `evinha-6fc89`)
3. Menu lateral → **Authentication**
4. Clicar em **"Get started"**

### 2. Habilitar provider Google

1. Na aba **Sign-in method**, clicar em **Google**
2. Habilitar o toggle
3. Preencher:
   - **Project public-facing name:** nome legível (ex.: `e-vinha`)
   - **Project support email:** email do administrador do projeto
4. Clicar em **Save**

### 3. Adicionar domínio autorizado

1. Na mesma tela Authentication, clicar na aba **Settings**
2. Seção **Authorized domains**
3. Clicar em **Add domain**
4. Adicionar o custom domain do environment (ex.: `evinha.jassg.ca`)
   - `localhost` já vem pré-autorizado (para dev local)
   - Preview channels (`*.web.app`) são cobertos por wildcard implícito do Firebase

---

## Verificação

Tentar login Google no SPA do environment correspondente:
- `http://localhost:5173` (dev local)
- URL do preview channel (dev PR)
- Custom domain (prod)

Login deve completar sem erros e redirecionar para a rota autenticada.

---

## Sintomas de problemas comuns

- **`auth/configuration-not-found`** → provider Google não foi habilitado (Passo 2 incompleto)
- **`auth/unauthorized-domain`** → domínio não foi adicionado em Authorized Domains (Passo 3 incompleto)
- **`auth/operation-not-allowed`** → Identity Platform não foi habilitado (Passo 1 incompleto)

---

## Quando marcar como COMPLETED

Após verificação bem-sucedida para o projeto alvo, adicionar no topo:

```
## Status: COMPLETED em YYYY-MM-DD (projeto: <FIREBASE_PROJECT_ID>)
```

Manter conteúdo para referência histórica.

---

## Cross-references

- AD-012 em [specs/STATE.md](../../specs/STATE.md) — CI/CD per branch, bootstrap manual
- [.claude/conventions/firebase.md](../conventions/firebase.md) §4 (Auth Google + Identity Platform)
- [FIRESTORE_BOOTSTRAP.md](FIRESTORE_BOOTSTRAP.md) — pré-requisito (banco Firestore)
