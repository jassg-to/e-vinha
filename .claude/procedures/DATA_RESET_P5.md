# DATA RESET — Catálogo de Pessoas: Autorização por Pessoa (P5)

> Runbook [MANUAL] — limpeza total de dados como parte do corte de formato da P5
> (D10: corte, não migração). **Destrutiva e irreversível.** Roda em `test` **e**
> `prod`. Nunca é efeito colateral de deploy — é passo operacional deliberado,
> com autorização explícita da dona no momento da execução.
>
> Spec: `specs/archive/2026-08-03-catalogo-pessoas-autorizacao` (ver Analyst.md §Rules & Constraints,
> Architect.md D10/D13).

---

## Por que a limpeza existe

A P5 troca o sujeito de autorização de `users/{uid}.roles` para `pessoas/{id}.roles`,
renomeia campos de audit (`actorUid`→`actorPessoaId`, `targetUid`→`targetId`, +
`actorNome`) e passa a gravar `createdBy` como `pessoaId` em vez de `uid` cru, em
todos os módulos (`almoco`, `atendimento`, `membros`, `pessoas`). **Nenhum caminho
de leitura aceita o formato antigo** — não há suporte a dois formatos nem backfill.
Dado existente no formato antigo fica órfão/ilegível para o código novo. A
alternativa (migração campo-a-campo, dois formatos coexistindo) foi rejeitada
explicitamente pela dona: mais complexidade permanente por um corte que só
acontece uma vez.

## O que a limpeza apaga

Todas as coleções tocadas pelo formato antigo, em **`test` e `prod`**:

| Coleção | Motivo |
|---|---|
| `users` | Perde `roles`; ganha `pessoaId`. Documentos antigos não têm o campo novo. |
| `pessoas` | Ganha `roles`. Documentos antigos têm `roles` ausente (tratado como `{}` na leitura, mas sem `uids` vivos coerentes com o novo modelo de vínculo). |
| `eventos` (+ subcoleções `reservas`, `produtos`) | `createdBy` gravado como uid cru; código novo espera `pessoaId`. |
| `agendamentos` | Idem. |
| `membros` | Idem. |
| `audit` | Schema renomeado (`actorUid`→`actorPessoaId`, `targetUid`→`targetId`, +`actorNome`); os dois índices compostos (`firestore.indexes.json`) apontam para os campos novos — documentos antigos não aparecem em nenhuma query indexada. |

`firestore.rules` e `firestore.indexes.json` **não são apagados** — são reescritos
pelo deploy normal (`firebase deploy --only firestore:rules,firestore:indexes`),
antes da limpeza de dados.

## O que a limpeza NÃO apaga

Nenhuma outra coleção do projeto é tocada. Configuração de projeto, Firebase Auth
(contas de login) e Cloud Storage (se algum dia existir) ficam intactos — só os
logins perdem `roles` até o primeiro login pós-limpeza recriar tudo.

---

## Pré-requisitos

- `gcloud` CLI autenticado com permissão de escrita no projeto Firestore alvo
  (`roles/datastore.user` ou superior).
- `firebase-tools` autenticado (`firebase login`) com acesso ao projeto.
- **Autorização explícita da dona, no momento**, para o projeto e a janela de
  execução — nunca rodar por inferência de que "já é hora".
- Confirmar com a dona se alguém está no meio de um teste manual ou uso real do
  sistema (especialmente em `prod`) antes de prosseguir — a limpeza derruba acesso
  de todo mundo até o primeiro login pós-limpeza.

---

## Sequência (conduzida, não descoberta)

A ordem importa. Pular ou inverter passos deixa o sistema num estado pior do que
não ter feito nada — dados no formato antigo E `roles.almoco` que não sobe.

### 1. Avisar a dona — parada anunciada, não deploy silencioso

D13 (Architect): o `deploy.yaml` publica `firestore:rules,firestore:indexes`
**antes** do Cloud Run e do Hosting (`~linha 104` vs. `~108` vs. `~143`). Isso
abre uma janela de minutos em que:

- As rules novas leem `pessoas/{pessoaId}` via `users/{uid}.pessoaId`, que
  **nenhum documento tem ainda** (dados antigos) → Caixa/Cozinha caem em
  `permission-denied` no `onSnapshot`.
- O SPA antigo (sem o listener encadeado `userDoc → pessoaDoc`) conversa com o
  backend novo por alguns minutos → todo mundo cai em `/espera`.
- Os índices compostos renomeados (`actorPessoaId`, `targetId`) levam minutos
  para terminar de construir — `GET /audit` responde `FAILED_PRECONDITION` até lá.

Avisar a dona **antes** de iniciar o deploy: é uma parada de alguns minutos, não
uma falha.

### 2. Deploy do backend + frontend + rules/índices da P5

Deploy normal via `deploy.yaml` (push na branch que dispara o ambiente alvo) ou
manual, na ordem que o workflow já usa: `firestore:rules,firestore:indexes` →
Cloud Run (backend) → Hosting (frontend). Não inverter a ordem do workflow por
causa desta fatia — a janela do D13 é aceita, não eliminada.

Aguardar os índices compostos terminarem de construir (console Firebase →
Firestore → Índices) antes de seguir para o passo 3 — senão `GET /audit`
responde `FAILED_PRECONDITION` mesmo depois da limpeza.

### 3. Limpeza total das coleções (destrutiva)

Para **cada** projeto alvo (`test-evinha`, depois `evinha-6fc89` — nunca os dois
na mesma confirmação, para dar chance de abortar entre um e outro):

```bash
# linux/macOS/PowerShell — comando idêntico. Repetir para cada coleção da tabela
# acima. --recursive é obrigatório em eventos (apaga reservas/produtos junto).
gcloud firestore databases backup-schedules list --project <FIREBASE_PROJECT_ID> # confirmar backup automático existe, se houver
firebase firestore:delete users --recursive --force --project <FIREBASE_PROJECT_ID>
firebase firestore:delete pessoas --recursive --force --project <FIREBASE_PROJECT_ID>
firebase firestore:delete eventos --recursive --force --project <FIREBASE_PROJECT_ID>
firebase firestore:delete agendamentos --recursive --force --project <FIREBASE_PROJECT_ID>
firebase firestore:delete membros --recursive --force --project <FIREBASE_PROJECT_ID>
firebase firestore:delete audit --recursive --force --project <FIREBASE_PROJECT_ID>
```

`--force` pula a confirmação interativa do CLI — só usar depois que a dona já
confirmou a operação por fora (passo de pré-requisitos). Não adicionar `--force`
a um comando que a dona ainda não autorizou.

### 4. Primeiro login pós-limpeza — bootstrap do admin

A coleção `users` está vazia. `BR-AUTH-008`/`SyncUser` concede
`roles.gestao: "admin"` automaticamente à `Pessoa` do **primeiro** login que
acontecer depois da limpeza — em qualquer login, não só o da dona. A sequência
tem que ser **conduzida**:

1. Avisar a dona que a limpeza terminou e que o próximo login vira admin.
2. A dona (ou quem for designado) faz login **imediatamente** — não deixar a
   janela aberta para qualquer outro usuário se tornar admin por acidente.
3. Confirmar no painel `/admin` que o login apareceu como `Pessoa` com
   `roles.gestao: "admin"`.

### 5. Re-seed do admin manual `adm@in` (ambiente `test`, se aplicável) — L-005

O admin manual de teste (`adm@in`, conta Google dedicada — ver L-005/L-004 em
`specs/STATE.md`) também perde os papéis na limpeza. Diferente do bootstrap do
passo 4 (que só vale para o **primeiro** login), `adm@in` precisa de re-seed
explícito se for usado depois que outra pessoa já tiver virado admin.

**Shape mudou com a P5** — antes era um único `PATCH` em `users/{uid}.roles`;
agora são **dois documentos**:

1. `pessoas/{novoId}` — criar com `roles` contendo todos os papéis de teste do
   `MANUAL_ADMIN` (ver `frontend/e2e/global-setup.ts` para o conjunto de papéis
   esperado) e `uids: [<uid de adm@in>]`.
2. `users/{uid de adm@in}` — criar/atualizar apontando `pessoaId` para o
   documento criado em (1). **Não** gravar `roles` aqui — o campo não existe
   mais em `users/{uid}` (D1).

Caminho mais simples: re-rodar o `globalSetup` do Playwright (idempotente,
re-semeia os usuários de teste incluindo `adm@in`) em vez de escrever os
documentos à mão — mas o `globalSetup` só está atualizado para o shape novo
depois que o Step 46 desta spec (`frontend/e2e/global-setup.ts` + `e2e/users.ts`)
for implementado. Até lá, escrever os dois documentos manualmente via console
Firebase ou REST com uma conta de serviço, seguindo o shape acima.

---

## Sintomas de execução incompleta ou fora de ordem

| Sintoma | Causa provável |
|---|---|
| Todo mundo em `/espera` por mais de alguns minutos | SPA antigo ainda em cache (Hosting não propagou) ou rules não terminaram de propagar — normalmente resolve com hard-refresh após a janela do D13 |
| Caixa/Cozinha em `permission-denied` persistente (não só nos primeiros minutos) | Rules não foram deployadas antes da limpeza (passo 2 pulado ou fora de ordem), ou o predicado `pessoas` das rules não bate com o `pessoaId` gravado |
| `GET /audit` retorna `FAILED_PRECONDITION` | Índices compostos ainda construindo — aguardar; se persistir por >15min, conferir `firestore.indexes.json` foi deployado |
| Ninguém vira admin após o primeiro login | `users` não estava realmente vazia antes do login (limpeza incompleta) — conferir se o passo 3 rodou para `users` especificamente |
| `adm@in` preso em `/espera` | Re-seed do passo 5 não rodou, ou rodou no shape antigo (só `users.roles`, sem `pessoas`) |

---

## Quando marcar como executado

Este runbook não tem "status: COMPLETED" fixo como os runbooks de setup
one-time — ele é reexecutável (cada corte de formato futuro poderia reusar a
mecânica, embora a P5 seja o caso concreto que o motivou). Registrar cada
execução real como entrada em `specs/STATE.md` (Quick Tasks Completed ou nova
lição), com data, projeto(s) alvo e quem autorizou.

---

## Cross-references

- Architect.md da spec `catalogo-pessoas-autorizacao` — D10 (corte de formato),
  D13 (janela de deploy)
- Analyst.md da mesma spec — §Rules & Constraints (limpeza destrutiva, zera admins)
- `specs/STATE.md` — L-004/L-005 (conta `adm@in`, re-seed do admin manual)
- [.claude/conventions/git-workflow.md](../conventions/git-workflow.md) — branches → environments, ordem do `deploy.yaml`
