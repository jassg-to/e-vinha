# Tasks: harness-knowledge (Fase A do LLM Harness)

> Phase 2 output — implementation checklist.
> Cada step é atômico: um arquivo criado ou uma edição cirúrgica.
> Dependências e oportunidades de paralelização estão em [Architect.md](Architect.md).

> **Resumo de paralelização:** T01–T13 são todas independentes (arquivos distintos). T14 depende de T01–T13. T15 depende de T14. T16 depende de T15. Coder pode disparar T01–T13 em paralelo com múltiplos sub-agents se quiser.

---

### Layer: Foundations (STATE.md + READMEs)

- [x] **T01** — Criar `specs/STATE.md` com header completo + seção `Architectural Decisions` populada com AD-001 a AD-017 (conteúdo + datas + razões + onde, conforme tabela em Architect.md "Source Mapping > ADs definitivos") + seções `Blockers`, `Lessons`, `Quick Tasks Completed` com header + exemplo HTML-comentado. Done condition: arquivo existe, `grep -c "^### AD-" specs/STATE.md` retorna 17, todas as 4 seções principais presentes.

- [x] **T02** — Criar `.claude/conventions/README.md` seguindo esqueleto "READMEs" em Architect.md (≤30 linhas). Done: arquivo existe, ≤30 linhas, contém pelo menos "Propósito", "Quando adicionar", "Formato esperado", "Cross-references".

- [x] **T03** — Criar `.claude/anti-patterns/README.md`. Conteúdo: explicar filosofia "só registrar incidentes reais — não erros teóricos", formato ❌ (errado) → ✅ (certo) → **Por quê** (razão técnica), mencionar que enforcement via hook é Fase B. ≤30 linhas. Done: arquivo existe, contém os três marcadores ❌/✅/Por quê no formato.

- [x] **T04** — Criar `.claude/procedures/README.md` explicando: runbook manual one-time, quando criar (>3 comandos OU >2 steps UI), formato (pre-req → comandos → verificação → sintomas), naming SCREAMING_SNAKE_CASE, "Status: COMPLETED" quando done. ≤30 linhas.

### Layer: Conventions content (extrair de CLAUDE.md + bootstrap memory)

> **Constraint geral:** ≤200 linhas por arquivo. Cross-ref pra seção canônica em CLAUDE.md no rodapé. Quando em dúvida sobre redação, copiar literalmente do CLAUDE.md (paráfrase ≠ "melhorar").

- [x] **T05** — Criar `.claude/conventions/backend-go.md` com 7 sub-seções conforme Architect.md "Source Mapping > Convention files". Cross-refs: AD-001 a AD-004, AD-008, AD-011 em `specs/STATE.md`. Fontes: CLAUDE.md "Estrutura de pacotes — Backend", "Padrões críticos > Backend". Done: arquivo existe, ≤200 linhas, todas as 7 sub-seções presentes, cross-refs no rodapé.

- [x] **T06** — Criar `.claude/conventions/frontend-svelte.md` com 6 sub-seções (SSR off, guards reativos, logout, defesa em profundidade, fallback listener, stores). Cross-refs: AD-005, AD-006, AD-007 em `specs/STATE.md`. Fontes: CLAUDE.md "Estrutura de rotas — Frontend", "Padrões críticos > Frontend". ≤200 linhas.

- [x] **T07** — Criar `.claude/conventions/firebase.md` com 6 sub-seções (Firestore atômico, Admin SDK env vars, JS SDK escopo restrito, Auth Google, security rules deploy gate, region Montreal permanente). Cross-refs: AD-002, AD-011, AD-012 em `specs/STATE.md`; procedures `FIRESTORE_BOOTSTRAP.md` e `FIREBASE_AUTH_SETUP.md`. ≤200 linhas.

- [x] **T08** — Criar `.claude/conventions/testing.md` com 6 sub-seções (regra de ouro backend, mock TokenVerifier, integration tests separados com t.Skip, vitest jsdom+globals, vi.mock vs vi.hoisted, coverage src/lib/** threshold 70). Cross-refs: AD-008 em `specs/STATE.md`. Fontes: CLAUDE.md "Testes". ≤200 linhas.

- [x] **T09** — Criar `.claude/conventions/tooling.md` com 6 sub-seções (mise runtimes, justfile recipes, Vite env precedence trap, .prettierignore obrigatório, emulator UI localhost:4000, lint frontend prettier+eslint). Cross-refs: AD-009, AD-010, AD-011 em `specs/STATE.md`; procedure `LOCAL_DEV.md`. Fontes: CLAUDE.md "Tooling do repositório", "Emuladores Firebase", "Variáveis de ambiente". ≤200 linhas.

- [x] **T10** — Criar `.claude/conventions/git-workflow.md` com 5 sub-seções (branches→environments map, preview channel URL pattern, deploy dual auth Cloud Run SA + Firebase SA, workflows dev/prod/preview responsabilidades, CORS_PREVIEW_PREFIX). Cross-refs: AD-004, AD-012, AD-016 em `specs/STATE.md`. Fontes: CLAUDE.md "CI/CD — invariantes" + `.github/workflows/`. ≤200 linhas.

### Layer: Procedures content (runbooks one-time)

> **Constraint:** mostrar variante PowerShell **e** bash quando o comando difere. Quando idêntico, mostrar uma vez só.

- [x] **T11** — Criar `.claude/procedures/FIRESTORE_BOOTSTRAP.md`. Pré-req: gcloud autenticado + projeto selecionado. Passos: `gcloud services enable firestore.googleapis.com --project <PID>`, `gcloud firestore databases create --location=northamerica-northeast2 --project <PID>`. Verificação: console GCP ou `gcloud firestore databases describe '(default)' --project <PID>`. Sintomas se faltar: 500 "erro interno" em qualquer rota Firestore. Cross-ref: AD-012. Done: arquivo existe, todas 4 sub-seções (pré-req, passos, verificação, sintomas), Status "PENDING" no topo.

- [x] **T12** — Criar `.claude/procedures/FIREBASE_AUTH_SETUP.md`. Pré-req: acesso ao console Firebase, projeto criado. Passos numerados no console (Authentication → Get started → provider Google → support email → Settings → Authorized domains → adicionar custom domain). Verificação: tentar login Google no SPA do env correspondente. Sintomas: `auth/configuration-not-found` (provider faltando) ou `auth/unauthorized-domain` (domain faltando). Cross-ref: AD-012. Status "PENDING" no topo.

- [x] **T13** — Criar `.claude/procedures/LOCAL_DEV.md`. Pré-req: mise, git, gcloud, firebase-tools, node 20+. Passos: (1) `mise install` (instala Java 21, Go, Node conforme `mise.toml`); (2) configurar `frontend/.env.development.local` com `VITE_USE_FIREBASE_EMULATOR=true` + `VITE_API_BASE_URL=http://localhost:8081` + 6 vars `VITE_FIREBASE_*`; (3) configurar `backend/.env` conforme `backend/.env.example`; (4) `just emulators` num terminal, `just api` em outro (ou `just all` com concurrently); (5) login Google → app em `http://localhost:5173`. Env vars críticas pro Admin SDK: `FIRESTORE_EMULATOR_HOST=localhost:8080`, `FIREBASE_AUTH_EMULATOR_HOST=localhost:9099` (`just api` já injeta). Verificação: emulator UI em `http://localhost:4000` mostra writes em real-time. Gotchas: (a) sem Java → emulator falha; (b) `.env.local` (sem mode) sobrescrito por `.env.development` → use `.env.development.local`; (c) sem vars Admin SDK → backend silenciosamente escreve em prod. **Nota de segurança:** `.env.development.local` é gitignored — nunca commitar. Valores reais ficam em secrets do GitHub (CI) ou no shell de cada dev. Variantes Windows/PS: `$env:VAR = 'x'` em vez de `export VAR=x`. Cross-refs: AD-009, AD-010, AD-011. ≤200 linhas se possível (este é o mais denso — pode ir até 250 se necessário).

### Layer: Cross-reference wiring

- [x] **T14** — Editar `CLAUDE.md` adicionando 5 linhas ao blockquote do topo (após linha 5, antes do `---` na linha 7), conforme texto literal em Architect.md "CLAUDE.md cross-ref — texto exato". Done: `CLAUDE.md` tem 255 linhas (estava 250), pointers para 4 destinos presentes no blockquote, zero deleção (verificável via `git diff CLAUDE.md` mostrando só insertions).

### Layer: Validation & tracker

- [x] **T15** — Validar Definition of Done:
  - `.claude/conventions/` tem 7 arquivos (README + 6 conventions)
  - `.claude/anti-patterns/` tem exatamente 1 arquivo (README)
  - `.claude/procedures/` tem 4 arquivos (README + 3 runbooks)
  - `specs/STATE.md` existe; `grep -c "^### AD-" specs/STATE.md` retorna 17; seções Blockers, Lessons, Quick Tasks presentes
  - `CLAUDE.md` tem 255 linhas; `grep -c "^> -" CLAUDE.md` >= 4 (os 4 novos pointers)
  - Todos os arquivos UTF-8 LF (checar via `git diff --check` na branch atual)
  - Convention files ≤200 linhas cada (`wc -l .claude/conventions/*.md`)
  - Nenhum arquivo fora do escopo modificado (verificar via `git diff --name-only` — deve listar só os criados + CLAUDE.md)
  - **Cross-refs internos batem**: rodar `grep -rhoE 'AD-[0-9]{3}' .claude/conventions/ .claude/procedures/ | sort -u` e confirmar que cada AD-NNN citado realmente existe em `specs/STATE.md` (pega cross-refs pendurados que viraram digitação errada). Falha esperada zero.
  - Done: relatório breve no chat listando counts de cada bullet acima.

- [x] **T16** — Marcar Fase A como concluída em dois lugares:
  - (a) Atualizar `specs/harness-knowledge/status.json` para:
    ```json
    {"feature": "harness-knowledge", "status": "completed", "current_step": 16, "total_steps": 16, "completed_steps": [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16], "errors": []}
    ```
    (lista explícita; sem shorthand `[1..16]` — JSON não aceita).
  - (b) Appendar uma linha à seção `Quick Tasks Completed` de `specs/STATE.md`:
    `- 2026-05-23 — Fase A do harness concluída (\`specs/harness-knowledge/\`, ver AD-013 para plano completo das 3 fases)`
    Isso fecha o gap da DoD literal do Analyst (que pedia marcação explícita de "fase concluída") sem precisar de um AD novo — ver nota de supersession em Architect.md "Source Mapping > ADs definitivos".
  - Done: ambos arquivos refletindo conclusão; `grep "Fase A do harness concluída" specs/STATE.md` retorna 1 linha.
