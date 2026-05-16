# Firebase — Convenções

> Convenções de Firestore + Firebase Auth (Admin SDK e JS SDK). Este arquivo é canônico para o domínio. `CLAUDE.md` mantém apenas índice + invariantes que sangraram (se aplicável) + convenções gerais. Histórico: AD-017 → AD-020.

## 1. Firestore atômico — batch e transaction

Mutação + audit sempre no mesmo batch ou transaction. Ver detalhes em [.claude/conventions/backend-go.md](backend-go.md) seção "Escritas atômicas com audit".

Regra geral:
- **`WriteBatch`** para mutações simples onde não há leitura-decisão-escrita
- **`RunTransaction`** quando a decisão de escrita depende de leitura atual (ex.: proteção do último admin)

## 2. Admin SDK — vars de env obrigatórias em dev local

O Firebase Admin SDK (backend Go) só usa o emulator se essas vars estiverem no ambiente do processo:

```
FIRESTORE_EMULATOR_HOST=localhost:8080
FIREBASE_AUTH_EMULATOR_HOST=localhost:9099
```

**Sem elas, o backend conecta silenciosamente no Firestore/Auth de produção — zero log, zero erro.**

`just api` injeta as duas automaticamente. Se invocar `go run ./cmd/server` direto, setar manualmente no shell.

## 3. JS SDK — escopo restrito ao cliente

O JS SDK é usado para `onSnapshot` em **duas** subcoleções autorizadas:
1. `users/{uid}` — perfil/papéis do usuário logado (`userDoc.ts`)
2. `eventos/{id}/reservas` — reservas do evento ativo para a tabela do Caixa (`realtime/reservas.ts`, AD-030)

Toda **escrita** passa pelo backend via `apiFetch` — o cliente não escreve no Firestore diretamente.

```ts
// ✅ leitura reativa (JS SDK — correto)
onSnapshot(doc(db, 'users', uid), (snap) => { ... });
onSnapshot(collection(db, 'eventos', eventoId, 'reservas'), (snap) => { ... });

// ❌ escrita direta pelo cliente — nunca
setDoc(doc(db, 'users', uid), data);
```

## 4. Auth Google + Identity Platform

Setup via console (não há API segura para isso):
1. Authentication → "Get started"
2. Habilitar provider Google com public-facing name + support email
3. Settings → Authorized domains → adicionar custom domain do env

Sintomas se faltar:
- `auth/configuration-not-found` → provider não habilitado
- `auth/unauthorized-domain` → domínio não cadastrado

Ver runbook completo em [.claude/procedures/FIREBASE_AUTH_SETUP.md](../procedures/FIREBASE_AUTH_SETUP.md).

## 5. Security rules — deploy gate por env

Rules são deployadas pelo `deploy.yaml` em cada env (`firebase deploy --only firestore:rules,firestore:indexes --project ${{ vars.FIREBASE_PROJECT_ID }}`). Num projeto novo (ex.: `test-evinha` nasce vazio), o **primeiro deploy** é quem cria as rules — antes dele o `onSnapshot` do SPA falha com `permission-denied` (default rules são deny-all).

Subcoleções com read via JS SDK (AD-030): além de `users/{uid}`, o `match /eventos/{eventoId}/reservas/{reservaId}` tem **read** para `roles.almoco != null` (tabela do Caixa) e **write: if false** (toda mutação passa pelo Admin SDK via backend).

- `test.yaml` (push em `test`) → `deploy.yaml` environment `test` → deploya para `test-evinha`
- `prod.yaml` (push em `main`) → `deploy.yaml` environment `prod` → deploya para `evinha-6fc89`
- `preview.yaml` (PR → `main`) → deploya rules + preview channel para `test-evinha`

Ver [.claude/conventions/git-workflow.md](git-workflow.md) §3–§4 e o runbook [GITHUB_ENVIRONMENTS.md](../procedures/GITHUB_ENVIRONMENTS.md).

## 6. Região — `northamerica-northeast2` (Montreal) — permanente

Região do Firestore é escolhida na criação do banco e **não pode ser alterada** sem recriar o banco (sem migração in-place). Por compliance de dados canadenses (CAD), todos os bancos usam Montreal.

Ver runbook de bootstrap em [.claude/procedures/FIRESTORE_BOOTSTRAP.md](../procedures/FIRESTORE_BOOTSTRAP.md).

## 7. Quirks no boundary backend↔frontend

### Firestore `Timestamp` vs ISO string

O backend escreve `time.Time` via Admin SDK (ex.: `users/{uid}.createdAt`, `lastLoginAt`). O Firestore armazena como **objeto `Timestamp` nativo**, não string ISO. Quando o JS SDK lê via `onSnapshot`/`getDoc`, esses campos voltam como instâncias `Timestamp` do `firebase/firestore`.

**Sintoma se não normalizar:** `new Date(timestampObject)` retorna `Invalid Date`. Foi a causa real do "Cadastrado em Invalid Date (há NaN dias)" no `/espera` em 2026-05-25 (bug latente — admin/delegador nunca veem essa tela, e não houve trabalhador novo desde que o campo foi adicionado).

**Regra:**
- Normalizar no boundary do snapshot — não confiar no contrato TS (`createdAt: string`) que é aspiracional, não enforçado
- Padrão estabelecido em [`frontend/src/lib/stores/userDoc.ts`](../../frontend/src/lib/stores/userDoc.ts) via `normalize()` que chama `value.toDate().toISOString()`
- Ao adicionar nova coleção com campos de tempo no JS SDK, espelhar o padrão; ao adicionar novo campo de tempo a coleção existente, estender o `normalize()` em vez de deixar o `Timestamp` cru vazar pra consumers
- **`toIso` compartilhado extraído em `frontend/src/lib/firestoreTime.ts`** (AD-030, caixa-tabela): `userDoc.ts` e `realtime/reservas.ts` consomem o helper comum. Ao adicionar uma 4ª coleção, usar o mesmo `toIso`/`toIsoOrNull` de lá.

## Cross-references

- Decisões aplicáveis: AD-002, AD-011, AD-012, AD-025, AD-030 em [specs/STATE.md](../../specs/STATE.md)
- Este arquivo é canônico para o domínio. `CLAUDE.md` mantém apenas índice + invariantes que sangraram (se aplicável a este domínio) + convenções gerais. Histórico: AD-017 (criação com débito de duplicação) → AD-020 (trim e inversão de canônico) → AD-025 (test-evinha, environments de deploy test/prod).
- Runbooks relacionados: [FIRESTORE_BOOTSTRAP.md](../procedures/FIRESTORE_BOOTSTRAP.md), [FIREBASE_AUTH_SETUP.md](../procedures/FIREBASE_AUTH_SETUP.md)
