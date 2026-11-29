# Procedures

**Propósito:** Runbooks manuais one-time para setup que `firebase deploy` e CI não cobrem. Documentam sequências que, se puladas, causam falha silenciosa ou estado inconsistente.

**Quando criar um runbook aqui:**
- A sequência tem >3 comandos OU >2 passos em UI de console
- É one-time (ou rara o suficiente para esquecer entre execuções)
- Ausência do runbook já causou ou poderia causar escrita silenciosa em prod / falha de auth

**Formato esperado:**
- Filename: `SCREAMING_SNAKE_CASE.md`
- Estrutura obrigatória:
  1. Título + linha de status `> Status: PENDING | COMPLETED em YYYY-MM-DD`
  2. `## Pré-requisitos`
  3. `## Passos` (numerados; variante PowerShell/bash quando diferem)
  4. `## Verificação` (como confirmar que funcionou)
  5. `## Sintomas se faltar` (erros ou comportamentos que indicam que esse setup está faltando)
  6. `## Cross-references`
- Encoding: UTF-8 sem BOM, line endings LF
- Quando um runbook é executado: adicionar `## Status: COMPLETED em YYYY-MM-DD` no topo — **não deletar**, manter para referência histórica

**Runbooks existentes:**
- [BRANCH_PROTECTION.md](BRANCH_PROTECTION.md) — branch protection rules (aplicar logo depois que o repo ficar público)
- [DATA_RESET_P5.md](DATA_RESET_P5.md) — limpeza total de dados (corte de formato P5), destrutiva e reexecutável
- [FIREBASE_AUTH_SETUP.md](FIREBASE_AUTH_SETUP.md) — one-time setup do Identity Platform + Google OAuth
- [FIRESTORE_BOOTSTRAP.md](FIRESTORE_BOOTSTRAP.md) — one-time setup do banco Firestore num projeto novo
- [GITHUB_ENVIRONMENTS.md](GITHUB_ENVIRONMENTS.md) — migração CI/CD `cicd-environments`
- [IMPORTACAO_DADOS_REAIS.md](IMPORTACAO_DADOS_REAIS.md) — carga de dados reais (Almoço/Atendimento Fraterno/Membros) para Firestore, **por fonte, com recarga**, nos três destinos (emulador/nuvem/produção)
- [LOCAL_DEV.md](LOCAL_DEV.md) — setup completo de ambiente de desenvolvimento local (Linux/NixOS primário; seção secundária de Windows nativo/PowerShell 7)
- [MIGRACAO_CONTATOS.md](MIGRACAO_CONTATOS.md) — migração one-time dos contatos/telefones já gravados para E.164 + chave de busca pelo final (`cmd/migrar-contatos`), simulação por padrão, nos três destinos
- [VERIFICACAO_WINDOWS.md](VERIFICACAO_WINDOWS.md) — checklist de regressão, sob demanda, para manter o suporte a Windows nativo (PowerShell 7)
- [WORKLOAD_IDENTITY.md](WORKLOAD_IDENTITY.md) — deploy do GitHub Actions sem chave de SA (Workload Identity Federation por projeto, remoção do `DEPLOY_SA_KEY`)

**Cross-references:**
- [.claude/conventions/git-workflow.md](../conventions/git-workflow.md) — deploy/preview workflows
- [.claude/conventions/firebase.md](../conventions/firebase.md) §4 (Auth), §5 (security rules), §6 (região) — bootstrap manual por env
- [specs/STATE.md](../../specs/STATE.md) — decisões arquiteturais relacionadas
