# Analyst: Deploy sem chave — Workload Identity Federation

> Fase 1 — Definição do problema. Aprovado pela dona em 2026-11-08.

## Objetivo

**Escopo:** Medium

Hoje o GitHub Actions entra no GCP com uma chave JSON de longa duração da SA de deploy, guardada no
secret `DEPLOY_SA_KEY` de cada environment (`test`, `prod`). Quem lê esse secret (workflow malicioso
aprovado por engano, vazamento de log, conta do GitHub comprometida) passa a ter a SA para sempre, de
qualquer lugar, até alguém perceber e revogar. Com o repositório indo a público (AGPL), esse é o maior
segredo restante. A mudança troca a chave por credencial efêmera, emitida só para execuções deste
repositório no environment certo (pendência registrada no AD-077). Atende à dona/mantenedora (Liz),
que deixa de guardar e rotacionar chave.

Não muda comportamento de nenhum papel do app: é infraestrutura de CI/CD.

## Escopo

**Incluído:**
- Os três pontos que hoje usam `DEPLOY_SA_KEY`: o job `Deploy` (`deploy.yaml`, usado por `test` e `prod`), e os jobs `preview` e `cleanup` (`preview.yaml`, em `test`). Isso cobre `gcloud`/Docker, `firebase deploy` de rules/indexes e o deploy de Hosting.
- Os dois projetos: `test-evinha` e `evinha-6fc89`, cada um com a sua própria identidade federada.
- Ordem: `test` primeiro (prova em deploy real), depois `prod`.
- Ao final: remover o secret `DEPLOY_SA_KEY` dos dois environments e revogar todas as chaves de usuário (user-managed) das SAs de deploy, as antigas e as recriadas em 2026-11-07.
- Atualizar a documentação que descreve a autenticação (runbook, convenção de CI, AD-077).

**Excluído (não-objetivos):**
- Alterar os papéis IAM da SA de deploy (AD-077 já os fixou) ou a SA de runtime `evinha-api@`.
- Mudar branch protection, regras de aprovação de PR de fork ou os gatilhos dos workflows.
- Federar qualquer outro acesso (Dependabot, outros repositórios, uso local da dona).
- Mudar o que o deploy publica.
- Aplicar a política de organização contra chaves de SA: a Fase 2 só verifica a viabilidade e propõe; aplicar depende de nova aprovação.

## Comportamento

- Quando um workflow deste repositório roda num job com `environment: test`, o sistema deve obter acesso ao projeto `test-evinha` sem nenhum secret de chave, agindo como a SA de deploy daquele projeto.
- Quando um job roda com `environment: prod`, o sistema deve obter acesso ao projeto `evinha-6fc89`, agindo como a SA de deploy de prod.
- Quando o job `Deploy` roda, devem funcionar sem alteração de resultado: build/push da imagem, `firebase deploy` de rules/indexes, `gcloud run deploy` e publicação do Hosting no canal `live`.
- Quando um PR roda `preview`, o sistema deve publicar o canal `pr-N` em `test-evinha`; quando o PR fecha, `cleanup` deve apagar o canal.
- Quando a execução vem de outro repositório, de outra organização ou de um fork, o sistema deve recusar emitir credencial.
- Quando a execução usa o environment `test`, o sistema não pode obter acesso ao projeto de prod; e o inverso.
- Quando o environment `prod` roda, só vale a partir da `main` (restrição que o environment já impõe; a federação não deve afrouxá-la).
- Quando a federação falha (configuração errada, serviço indisponível), o job deve falhar na etapa de autenticação, antes de qualquer publicação, sem fallback silencioso para a chave.

## Regras e restrições

- Nenhuma credencial de longa duração permanece em uso depois do corte: ao final não existem `DEPLOY_SA_KEY` nos environments nem chaves de usuário nas SAs de deploy.
- A confiança é restrita por repositório **e** por environment (não basta "qualquer coisa de `jassg-to/*`" nem "qualquer ref do repo").
- Os identificadores da federação (projeto, pool, provedor, e-mail da SA) não são segredo, mas ficam no environment como variáveis, não literais soltos nos workflows (regra já vigente: valores por ambiente vêm do GitHub Environment).
- Nunca trocar `preview.yaml` para `pull_request_target`; o job de preview continua sem acesso a secrets em PR de fork (hoje já depende de aprovação de workflow).
- Permissão mínima do `GITHUB_TOKEN`: `id-token: write` só nos jobs que autenticam, nunca no teto do repo.
- Corte reversível até o fim: a chave só é removida depois que `test` e `prod` publicarem com sucesso via federação.
- O deploy de Hosting (`FirebaseExtended/action-hosting-deploy`) hoje recebe o JSON da chave por input. A solução precisa funcionar sem JSON. Se a action não aceitar credencial ambiente, isso muda o desenho (resolver na Fase 2 com evidência da versão fixada, não por suposição).
- A criação da federação é mudança de IAM em projeto real e segue o fluxo de runbook one-time (`.claude/procedures/`).

## Edge cases

| Cenário | Comportamento esperado |
|----------|------------------------|
| PR vindo de fork dispara `preview.yaml` | Sem aprovação de workflow, não roda; aprovado, o fork não consegue credencial `test`. Quem garante isso é o GitHub (run de fork não recebe `id-token: write`), não a condição do provedor: num `pull_request` de fork o claim `repository` é o do repo base (Architect Riscos 3 e 9; corrigido na Fase 3, R2-N1) |
| Job `preview`/`cleanup` sem `id-token: write` | Falha na autenticação, não publica |
| `test.yaml` chamando `deploy.yaml` com `id-token` só no job interno | O teto do caller já declara `id-token: write` (hoje igual); mantém |
| Rerun de um deploy antigo depois do corte | Rerun de run disparado **depois** do commit dos workflows usa a federação. Rerun de run **anterior** ao commit reexecuta o workflow daquele commit (com `credentials_json`) e falha na autenticação, porque o secret não existe mais: nada é publicado. Para republicar, disparar um run novo (corrigido na Fase 3, R1-W2) |
| Prod rodar antes de a federação de prod existir | Falha na autenticação; `test` não é afetado |
| Repositório renomeado ou transferido de novo | A federação deixa de aceitar até ser atualizada (fail-closed); documentar no runbook |
| Dois deploys concorrentes (test + preview) | Credenciais independentes e efêmeras; sem conflito |
| Rollback necessário durante a migração | Reverter o commit dos workflows e recriar o secret; a chave só foi apagada depois da prova |

## Questões resolvidas

| Pergunta | Resposta |
|----------|----------|
| Ordem | `test` primeiro, depois `prod` (dona) |
| Repositório | `jassg-to/e-vinha` (privado hoje, vai a público) |
| As chaves atuais (`12a1459b…` test, `23651d8d…` prod) | São descartáveis: serão revogadas no fim, junto das do repo arquivado (`d954d9c6…`, `b863f4cd…`) |
| Mobile vs desktop | Não se aplica (CI/CD, sem UI) |
| Q1 — Prova de `prod` | (a): o primeiro merge `develop`→`main` com a federação é a prova; sem gatilho manual novo. Falha de federação quebra na autenticação, antes de publicar (dona, 2026-11-08) |
| Q2 — Organização GCP | A Fase 2 verifica se existe Organização e se a dona tem permissão, e propõe a política que proíbe criar chave de SA como item opcional (dona, 2026-11-08) |
| Papel afetado | Nenhum papel de app; só a mantenedora que opera o deploy |
| Audit no Firestore / `firestore.rules` / CORS | Não se aplicam |

## Baseline git

Registrado no início da Fase 1. Não atualizar depois.

- **Branch:** develop
- **HEAD:** 7253c9985ebc06c5006ce0fe97788a11af10173e
- **Upstream:** origin/develop
- **Estado de sync:** em sync
- **Working tree:** limpa

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — Q1 e Q2 respondidas
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada (não se aplica)
