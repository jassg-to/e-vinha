# Critic Review: Mise em CI/CD

> Fase 3 — Stress-test do plano, em rodadas. Rodada mais recente primeiro.

## Round 1 — 2026-10-09

**Resumo:** O plano bate com o repo. Os 23 sítios de versão (go 4, node 8, java 4, firebase-tools 7) estão exatamente nos 10 jobs da matriz D2, os flags de cache reproduzem o que `setup-go`/`setup-node` dão hoje, e o job `Secrets` e o gitleaks ficam intocados. O guarda roda no `Backend` (PR) e no `Validate`, e `Deploy` tem `needs: [validate, e2e]`, então o `docker build` não roda com drift nem em push direto em `test`/`main`. Conferi as premissas externas na fonte: `jdx/mise-action@v5` (`action.yml` + `src/index.ts`) e `actions/cache` v6.1.0 existem. A ordem de `addPath` do action deixa os dirs de instalação à frente dos shims, o que sustenta a comparação de `realpath` do D4 e fecha a R2. `MISE_TRUSTED_CONFIG_PATHS` aponta para o workspace, então o `[env]` do `mise.toml` não trava em prompt de trust. Não há `mise.lock`. Nenhum blocker. Os três warnings são da mesma família, falha fechada que não seria verificada antes do runner: (W1) o actionlint não linta os `run:` de dentro de uma composite, então a lógica do D4 ficaria sem shellcheck e sem teste local; (W2) o regex do `FROM` sem âncora aceitaria `-alpine3.20`, contrariando a decisão "só `-alpine`"; (W3) `FROM` só em maiúsculas deixaria passar um `from golang:1.27-alpine`.
Lentes sem achado: Correção (Comportamento e edge cases do Analyst todos com passo), Integridade de dados, Segurança de app, Testes de backend/frontend/E2E (N/A, sem superfície de app, justificado no Architect), env/emulador (AD-011 intocado), Paralelização (locks de arquivo corretos), Escopo (nada além do Analyst; o P2 segue fora), Contradição com AD/B (AD-010/016/020/022/025/073 respeitados; nenhum B-NNN aberto). Docs: só `tooling.md` §1 e `testing.md` §7 descrevem a toolchain do CI, e os dois já têm passo (11 e 12). `CLAUDE.md`, `LOCAL_DEV.md` e `git-workflow.md` continuam corretos depois da mudança.

### Herdado da Round 0 (decisões da dona antes do Critic, 2026-10-09)
| Item | Resposta do user | Onde corrigido |
|------|------------------|----------------|
| R1 / Questão discreta 1 da Fase 2: prova do `deploy.yaml` em runner real | Depois do PASS da Fase 5, a dona autoriza e faz o push `develop → test` (publica em testinha). É pendência pós-eval, fora do Coder e do Avaliador | Architect §Riscos R1; tasks.md Passo 14 (reescrito: não conta para o veredito da Fase 5; a prova do `preview.yaml` vem no próximo PR da dona contra `main`) |
| Plano aprovado para o Critic | Architect.md + tasks.md aprovados como estão | Nada a aplicar |
| R4: pinar `version:` do binário do mise | **Não pinar** (criaria sítio de versão fora do `mise.toml`; o atraso de 24h do v5 protege) | Architect D1 + §Riscos R4 marcados como fechados |
| R9: guarda aceita só `-alpine` | Só `-alpine`, literal ao Analyst; falha sempre que não conseguir ler a versão | Architect D5 + §Riscos R9 marcados como fechados; a âncora do R1-W2 faz o "literal" valer de fato |

### Blockers (aplicados)
| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|
| — | — | Nenhum | — |

### Warnings
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R1-W1 | Testes / Verificação #6 | O Done do Passo 4 dizia "`actionlint` sem erro" na composite, mas o actionlint só valida os `with:` de quem chama uma action local. Os `run:` de dentro do `action.yml` não passam por ele (conferido em `docs/checks.md` do actionlint). A verificação D4, a única lógica de falha fechada da mordida, ficaria sem shellcheck e sem nenhum teste antes do primeiro runner, e a prova em runner agora é pós-eval. É o mesmo risco de verde vazio do incidente do `gofmt` (2026-08-15) | Architect D4: script vai para `.github/actions/mise-toolchain/verify-path.sh`, chamado via `bash "$GITHUB_ACTION_PATH/…"` com `TOOLS` por `env:`; `TOOLS` vazia falha. §Arquivos a criar, dependências e paralelização atualizados. tasks.md: novo **Passo 4b** (shellcheck + positivo + nome sem mapa + `TOOLS` vazia + binário falso à frente do PATH); Passo 4 com Done corrigido; Passo 10(a) reescrito e 10(f) novo |
| R1-W2 | Correção (decisão R9) | `golang:(\d+)\.(\d+)(\.\d+)?-alpine` sem âncora casa parcialmente `golang:1.26-alpine3.20` / `-alpinefoo`. O D5 prometia que "qualquer outro formato falha", e a dona decidiu "só `-alpine`" | Architect D5: âncora explícita (depois de `-alpine` só `@sha256:…`, ` AS nome` ou fim de linha); D6: casos `-alpine3.20` → falha e `-alpine@sha256:` → ok |
| R1-W3 | Correção (falha fechada) | Instruções de Dockerfile não distinguem caixa. Um regex só para `FROM` maiúsculo ignoraria um segundo estágio `from golang:1.27-alpine` e passaria verde com drift | Architect D5: casamento sem distinção de caixa; D6: caso de segundo estágio em minúsculas divergente → falha |

### Notes
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R1-N1 | Tooling (AD-073) | Detectar "executado direto" comparando path cru de `process.argv[1]` falha no Windows nativo (separador e letra de drive) | Architect D5: comparar `import.meta.url` com `pathToFileURL(process.argv[1]).href` |
| R1-N2 | Testes | D6 só assertava exit code; o Analyst exige que a falha diga "qual é cada valor e qual arquivo ajustar" | Architect D6: asserção sobre o texto da mensagem de divergência |
| R1-N3 | Operacional | Passo 10(d) edita o `backend/Dockerfile` real e reverte com `git checkout`, o que apagaria mudança não commitada de outra pessoa | tasks.md Passo 10(d): pré-condição `git diff --quiet backend/Dockerfile`; se não estiver limpo, pular e registrar |

### Decisões (para o user)
| ID | Severidade | Finding | Opções | Recomendação |
|----|------------|---------|--------|--------------|
| — | — | Nenhuma | — | — |

### Sobrescreve rodadas anteriores
- nenhuma

### Riscos residuais (não verificáveis offline)
- **Comportamento no runner** (R1): só o push `develop → test` da dona (pós-eval) prova o `deploy.yaml`. O `preview.yaml` se prova no próximo PR dela contra `main`.
- **`just = "latest"` com `env: true`** (R5): o `mise env` do action pode avisar sobre ferramentas ausentes ou consultar o GitHub para resolver `latest`. O action passa `github_token`, então rate limit não deveria pegar. Esperado: só aviso.
- **`JAVA_HOME`** (R3): o plugin core de java do mise o define no `mise env`, e `env: true` o exporta. O `emulators:exec` acha o Java pelo PATH de qualquer jeito, então D4 cobre o caso que importa.
- **`FirebaseExtended/action-hosting-deploy@v0`** resolve `npx` pelo PATH. Nos jobs `Deploy preview channel` e `Deploy` ele passa a usar o Node 24 do mise em vez do Node do runner ou do `setup-node`. Mesma major, então nenhum efeito esperado.
- **Confiança no binário do mise** (R4): sem `version:` nem `sha256:`. Mesmo nível de confiança que o `npm install -g firebase-tools` de hoje, por decisão da dona.

### Veredito
Aprovado
