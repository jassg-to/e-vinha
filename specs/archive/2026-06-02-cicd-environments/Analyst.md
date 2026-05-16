# Analyst: CI/CD — branches `develop`/`test`, projeto `test-evinha` e ambientes GitHub

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Complex

Dois problemas no CI/CD atual, atacados juntos:

1. **Duplicação de deploy.** A pipeline cresceu como três workflows (`dev.yaml`, `prod.yaml`, `preview.yaml`); os jobs de deploy de `dev.yaml` e `prod.yaml` são ~90% idênticos — mesma sequência de build/push Docker → Cloud Run → re-auth Firebase → rules/indexes → build/deploy frontend — divergindo só em valores por-ambiente. Toda mudança de procedimento precisa ser feita em dois lugares, com risco de drift silencioso.

2. **A branch de trabalho não é um playground.** Hoje todo push na branch `dev` valida e publica em devinha.jassg.ca. Isso atrita com a forma de trabalho do JASSG (atividades semanais; mudanças ficam em teste por períodos prolongados — [BRANCH_PROTECTION.md](../../.claude/procedures/BRANCH_PROTECTION.md)): a dona do domínio quer empurrar livremente para a branch de trabalho, sem disparar validação séria nem publicar, e ter um ponto explícito de "agora vai pro ar de teste".

A solução introduz três estágios de branch (`develop` playground → `test` staging → `main` prod). A branch `dev` atual é **renomeada para `develop`** e deixa de existir — no estado final não há branch `dev`. Como há três estágios mas a infra tinha só dois projetos Firebase, evitar confusão de nome (uma branch `test` controlando um projeto chamado `evinha-dev`) motivou **criar um projeto Firebase dedicado `test-evinha`** com subdomínio próprio `testinha.jassg.ca`, e **aposentar `evinha-dev`** depois que `test-evinha` for validado. Assim branch, projeto e URL ficam alinhados em todos os estágios.

Atende a necessidade do papel **admin/mantenedor** (Liz) de: playground real em `develop` sem custo de CI/deploy; gate explícito de staging (`test`) com nome consistente ponta a ponta; e definição de deploy única, parametrizada por ambiente do GitHub.

## Escopo

**Incluído:**
- **Renomear a branch `dev` para `develop`** — no estado final não existe branch `dev`. `develop` é o playground.
- Tornar `develop` um playground: push em `develop` não dispara nenhum workflow de CI/CD.
- Introduzir a branch `test` como gate de staging: push em `test` valida (backend + frontend) e, passando, publica backend (Cloud Run), frontend (Firebase Hosting `live`) e Firestore rules/indexes em **`test-evinha`** (testinha.jassg.ca).
- **Provisionar o projeto Firebase `test-evinha`** do zero (sem migração de dados do evinha-dev): Artifact Registry, service accounts, Firestore database na região `northamerica-northeast2`, Firebase Auth (Google sign-in, nome público "e-Vinha", support email), e authorized domain `testinha.jassg.ca`.
- **Provisionar o subdomínio `testinha.jassg.ca`**: DNS + hosting site + authorized domain no Auth.
- **Aposentar `evinha-dev`** (e `devinha.jassg.ca`) **após** `test-evinha` ser validado (critério de validação abaixo).
- Eliminar a duplicação entre o deploy de staging (`test`→test-evinha) e o de produção (`main`→evinha-6fc89): a sequência de publicação passa a ser definida uma única vez e parametrizada por ambiente.
- Mover os valores por-ambiente para **GitHub Environments** `test` e `prod`: projeto Firebase, registry, `FRONTEND_ORIGINS`, modo de build do Vite, `CORS_PREVIEW_PREFIX` (só `test`), e os secrets de service account e `VITE_FIREBASE_*` com nomes idênticos entre ambientes.
- **Consolidar para uma única service account de deploy por ambiente:** uma SA com a união dos papéis (Cloud Run + Artifact Registry + Firebase + Hosting) substitui o par `evinha-cicd@`/`evinha-hosting@`. Remove o passo de re-autenticação no meio do job e reduz para um secret de credencial por ambiente. A mesma chave alimenta tanto `google-github-actions/auth` quanto o input `firebaseServiceAccount` do `action-hosting-deploy`.
- Mover os **preview channels** para `test-evinha`, disparados em PRs **para `main`** (revisão visual final antes de prod), com os checks `Archive gate`, `Backend`, `Frontend` preservados.
- Atualizar a documentação de intenção de branch protection para refletir `develop` e `test` (ambos livres) e `main` (PR-only), sem alterar o status de enforcement (segue DEFERRED no tier free).

**Excluído (não-objetivos):**
- **Sem migração de dados** do evinha-dev: `test-evinha` nasce vazio; contas de teste, papéis e eventos são recriados conforme necessário.
- Não muda alvo nem região de **prod**: `evinha-6fc89` e `northamerica-northeast2` permanecem (AD-012). `test-evinha` usa a mesma região por consistência/compliance.
- Não muda a sequência de publicação em si (build/push → Cloud Run → Firestore rules/indexes → Hosting) nem o conjunto de papéis necessários — só consolida as duas credenciais de deploy numa só por ambiente (ver Incluído).
- Não muda a lógica de CORS hand-rolled nem a semântica de `CORS_PREVIEW_PREFIX` (AD-004) — só o valor do prefixo muda (de `https://evinha-dev--` para `https://test-evinha--`).
- Não ativa branch protection de fato — segue DEFERRED no tier free ([BRANCH_PROTECTION.md](../../.claude/procedures/BRANCH_PROTECTION.md)).
- Não adiciona `test` como gate obrigatório antes de `main` por enforcement automático; a promoção `develop → test → main` é convenção, não trava (`test` aceita push direto).
- Não preserva `devinha.jassg.ca` — a URL é aposentada com o projeto; bookmarks da equipe migram para `testinha.jassg.ca`.

## Comportamento

- **Quando** há push em `develop`, **o sistema deve** não disparar nenhum workflow de CI/CD.
- **Quando** há push em `test`, **o sistema deve** validar backend (vet, build, test) e frontend (lint, check, test) e, passando, publicar backend, frontend e Firestore rules/indexes no ambiente `test` (`test-evinha` / testinha.jassg.ca).
- **Quando** há push em `main`, **o sistema deve** validar e publicar no ambiente `prod` (`evinha-6fc89` / evinha.jassg.ca).
- **Quando** um PR para `main` é aberto, atualizado ou reaberto, **o sistema deve** rodar `Archive gate`, `Backend`, `Frontend` e publicar um preview channel `pr-N` no projeto `test-evinha`.
- **Quando** um PR para `main` é fechado, **o sistema deve** remover o preview channel `pr-N` em `test-evinha`.
- **Quando** o deploy de `test` e o de `main` executam, **o sistema deve** usar a mesma definição de sequência de publicação, diferindo só pelos valores do ambiente alvo.
- **Quando** um valor é específico de ambiente (projeto, registry, origins, secrets, modo de build, prefixo de CORS de preview), **o sistema deve** obtê-lo do GitHub Environment correspondente, não de literais embutidos no workflow.
- **Quando** `test-evinha` é validado (deploy ponta-a-ponta verde + testinha.jassg.ca carrega + Google sign-in funciona + smoke de uma mutação passa), **o sistema deve** permitir aposentar `evinha-dev`; **antes disso, não** apagar `evinha-dev`.

## Regras e restrições

- **Posse exclusiva branch→ambiente preservada:** `test` é dono de `test-evinha`; `main` é dono de `evinha-6fc89`. Sem deploy cross-branch (AD-012).
- **Região de Firestore de `test-evinha` é `northamerica-northeast2` e é permanente** — escolha certa na criação; não há migração in-place (AD-012). Errar a região exige recriar o projeto.
- **`CORS_PREVIEW_PREFIX` só no ambiente `test`,** com valor `https://test-evinha--` (rastreia o **siteId** do Firebase Hosting, não o custom domain — conferir o siteId real no provisionamento; git-workflow.md §2). O ambiente `prod` omite o prefixo.
- **Nomes de status check estáveis:** jobs `Archive gate`, `Backend`, `Frontend` mantêm exatamente esses nomes — branch protection e [BRANCH_PROTECTION.md](../../.claude/procedures/BRANCH_PROTECTION.md) referenciam por string.
- **`develop` e `test` ambos livres para push direto;** `main` é o único alvo PR-gated (enforcement DEFERRED). Promoção canônica `develop → test → main`.
- **Secrets por ambiente com nome idêntico:** o mesmo identificador resolve para o valor certo via o ambiente selecionado — é o que permite a definição única de deploy.
- **Uma SA de deploy por ambiente, com a união dos papéis:** `run.admin`, `artifactregistry.writer`, `iam.serviceAccountUser`, `firebase.admin`, `firebasehosting.admin`, `iam.serviceAccountTokenCreator`. Aceita-se uma credencial mais ampla porque as duas SAs já coexistiam na mesma fronteira de confiança (mesmo job/runner/secrets store) — a separação anterior não reduzia blast radius, só somava manutenção. Não é a SA de execução (runtime) do Cloud Run, que segue sendo a Compute Engine default, fora de escopo.
- **`test-evinha` nasce vazio:** sem export/import; `firestore.rules` deployadas pelo primeiro deploy (antes dele, `onSnapshot` falharia com permission-denied — default deny-all).
- **Cutover ordenado:** `evinha-dev` só é apagado depois do gate de validação de `test-evinha`. Durante a transição, `evinha-dev` fica órfão (nenhuma branch deploya nele) mas vivo.
- **ID de projeto pode precisar de sufixo:** o ID desejado é `test-evinha`; se indisponível globalmente, o Firebase sugere sufixo (como `evinha-6fc89`). Usar o ID efetivo em todos os refs.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Push em `test` falha na validação | Nenhum deploy; testinha.jassg.ca mantém versão anterior |
| Push direto em `test` sem passar por `develop` | Permitido; mesmo pipeline de validação+deploy roda |
| PR para `main` aberto | Checks + preview channel `pr-N` em `test-evinha` |
| Preview channel chama o backend de staging | Origin `https://test-evinha--…web.app` aceito porque o backend de `test` tem `CORS_PREVIEW_PREFIX=https://test-evinha--` |
| Secret/variável ausente no GitHub Environment | Step que usa o valor falha explicitamente; sem fallback que publique no projeto errado |
| Push em `develop` | Nada dispara; nenhum minuto de Actions, nenhum deploy |
| PR aberto contra `develop` ou `test` | Não dispara preview channel (preview só para PRs em `main`) |
| `test-evinha` ainda não validado | `evinha-dev` permanece; cutover não conclui |
| Região de `test-evinha` criada errada | Recriar o projeto (sem migração in-place) — daí a checagem no runbook |
| siteId de Hosting de `test-evinha` ≠ `test-evinha` | Ajustar `CORS_PREVIEW_PREFIX` para o siteId real; senão preview channels quebram CORS |
| Referência residual à branch `dev` em workflow/doc | Tratada como bug — no estado final não existe branch `dev` |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| Nome da branch de playground? | **`develop`** — a branch `dev` é renomeada e deixa de existir |
| Fluxo entre branches? | Promoção linear `develop → test → main`; `test` é staging gate |
| O que roda no push de `develop`? | Nada — playground puro |
| Preview channels continuam? Em PRs para qual branch? | Mantidos, em PRs para `main`, publicados em `test-evinha` |
| Como `test` recebe código? | Push direto permitido (como `develop`); `main` é o único alvo PR-gated |
| Projeto Firebase para `test`? | **Novo `test-evinha`**, subdomínio `testinha.jassg.ca`; `evinha-dev`/`devinha.jassg.ca` aposentados após validação |
| Migrar dados do evinha-dev? | Não — `test-evinha` começa do zero |
| Subdomínio? | Novo `testinha.jassg.ca` (não repointa devinha) |
| Mecanismo de deduplicação? | GitHub Environments `test`/`prod` com secrets/variáveis de nome idêntico; sequência única parametrizada — detalhe é do Architect |
| Uma ou duas SAs de deploy por ambiente? | **Uma** — SA única com a união dos papéis; remove o re-auth e reduz a 1 secret de credencial por ambiente |
| Branch protection muda de fato? | Não; DEFERRED no tier free. Só a intenção documentada muda |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (admin/mantenedor: playground + gate explícito com naming consistente + deploy sem duplicação)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada — N/A (mudança de infra/CI; sem superfície de UI)
