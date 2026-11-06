# CLAUDE.md — Convenções do projeto e-vinha

> Regras estáveis que valem para qualquer feature deste repositório.
> Spec por feature: `specs/<feature>/Analyst.md` (o quê) e `Architect.md` (como).
> Convenções por domínio: [.claude/conventions/](.claude/conventions/) · Runbooks one-time: [.claude/procedures/](.claude/procedures/) · Anti-patterns forjados em incidente: [.claude/anti-patterns/](.claude/anti-patterns/) · Decisões (AD), blockers, lições: [specs/STATE.md](specs/STATE.md)

---

## Stack e identidade

- **Backend:** Go + Chi, módulo `github.com/jassg-to/e-vinha/backend` (slash entre `e-vinha` e `backend` — falha de import é típica)
- **Frontend:** SvelteKit SPA com `adapter-static`, Vite, TypeScript, Firebase JS SDK
- **Persistência:** Firestore (Firebase Admin SDK no backend; JS SDK no SPA apenas para `onSnapshot` em `users/{uid}`)
- **Auth:** Firebase Authentication (Google OAuth). Toda escrita passa pelo backend; o cliente não escreve no Firestore diretamente
- **Localização:** pt-BR para UI e mensagens de erro da API. Datas ISO-8601, hora 24h, CAD
- **Toolchain ([`mise`](https://mise.jdx.dev) via `mise.toml`, instalado com `mise install`):** Go 1.26 (backend), Node 24 (frontend), Java Temurin 21 (JDK obrigatório para o Firestore emulator), `lefthook` (git hooks), `gitleaks` (scan de segredos), `firebase-tools` (emulators + deploy). Pinning é a fonte da verdade — preferir `mise` a winget/choco. Detalhe e armadilha de bump multi-arquivo em [.claude/conventions/tooling.md](.claude/conventions/tooling.md) §1. Ambiente primário: Linux/NixOS. **Windows nativo** (PowerShell 7, sem WSL) continua suportado, verificado sob demanda: bootstrap e armadilhas em [LOCAL_DEV.md](.claude/procedures/LOCAL_DEV.md) §Windows nativo

---

## Onde encontrar o quê

Índice semântico — Claude descobre detalhe lazy quando precisa, sem inflar contexto inicial.

- Backend Go (estrutura de pacotes, camadas, escritas Firestore, permissões, PATCH, CORS, config): [.claude/conventions/backend-go.md](.claude/conventions/backend-go.md)
- Frontend SvelteKit (estrutura de rotas, guards reativos, logout, defesa em profundidade, stores): [.claude/conventions/frontend-svelte.md](.claude/conventions/frontend-svelte.md)
- Firebase (Admin SDK, JS SDK, Auth, security rules, região): [.claude/conventions/firebase.md](.claude/conventions/firebase.md)
- Testes (Go test + Vitest, emulator gate, mocks, coverage): [.claude/conventions/testing.md](.claude/conventions/testing.md)
- Tooling (mise, justfile, Vite env precedence, prettier, lint): [.claude/conventions/tooling.md](.claude/conventions/tooling.md)
- CI/CD + git workflow (branches→environments, deploy single-auth, preview channels): [.claude/conventions/git-workflow.md](.claude/conventions/git-workflow.md)
- Runbooks one-time (Firestore bootstrap, Auth setup, branch protection, local dev): [.claude/procedures/](.claude/procedures/)
- Decisões (AD), blockers (B), lições (L), quick tasks: [specs/STATE.md](specs/STATE.md)

---

## Comandos (justfile)

`just <recipe>` é o caminho canônico para o loop de dev — injeta vars de emulator (AD-011) e faz o `cd` por dentro, então é à prova das armadilhas. Preferir a `go`/`npm` crus.

- **Dev:** `just emulators` · `just api` · `just dev` · `just all` (sobe os três em paralelo)
- **Backend:** `just vet` · `just test` · `just cover` · `just be` (vet+test)
- **Frontend:** `just lint` · `just check` · `just build` · `just test-web` · `just web` (lint+check+build)

`just --list` lista tudo com descrição. **Ler o [justfile](justfile)** antes de inventar comando equivalente — é curto e é a fonte da verdade.

---

## Invariantes que sangraram

Quatro padrões forjados em incidente real. Ficam inline porque o custo de Claude não saber é alto — escrita silenciosa em prod, login quebrado, audit órfão, ou migração impossível.

**Admin SDK silenciosamente escreve em prod sem vars de emulator**
`FIRESTORE_EMULATOR_HOST=localhost:8080` e `FIREBASE_AUTH_EMULATOR_HOST=localhost:9099` precisam estar no env do backend; `just api` injeta automaticamente.
Sem elas, o Admin SDK conecta no projeto real configurado em `FIREBASE_PROJECT_ID` — zero log, zero erro, writes saem pra prod. É o failure mode mais perigoso do dev local.
Detalhe em [.claude/conventions/firebase.md](.claude/conventions/firebase.md) §2. AD-011.

**`.env.development` ganha de `.env.local` no Vite**
Usar `.env.development.local` (mode-específico, gitignored) para overrides locais; nunca `.env.local` (genérico, fica abaixo de `.env.development` na precedência).
Foi a causa real do "login não funciona" em 05/2026 — o browser caiu em Firebase real em vez de emulator porque `.env.local` foi silenciosamente ignorado.
Detalhe em [.claude/conventions/tooling.md](.claude/conventions/tooling.md) §3. AD-009.

**Mutação + audit no mesmo batch/transaction**
Toda mutação que precisa de audit deve commitar mutação + audit na **mesma** operação atômica. Usar `WriteBatch` para escritas simples + audit, ou `RunTransaction` quando há leitura-decisão-escrita (ex.: proteção do último admin).
Separar em duas escritas independentes = audit órfão se a segunda falhar.
Detalhe em [.claude/conventions/backend-go.md](.claude/conventions/backend-go.md) §6 (Escritas atômicas com audit). AD-002.

**`adapter-static` permanente, sem SSR**
Não migrar para `adapter-node` ou similar. Firebase Auth + `onSnapshot` são inerentemente client-side; SSR exigiria session cookies + Admin SDK no servidor de frontend, dobrando complexidade sem ganho funcional para audiência interna.
**`if (browser)` em `goto()` dentro de `$:` continua necessário** mesmo com SSR off: `vite build` executa componentes em Node para gerar o shell estático — sem o guard, build quebra com "Cannot call goto on the server". Não dropar essa cláusula ao comprimir guards reativos.
Detalhe em [.claude/conventions/frontend-svelte.md](.claude/conventions/frontend-svelte.md) §2 + §3. AD-005.

---

## Workflow do agente

Regras de comportamento para qualquer sessão de Claude neste repositório.

**Knowledge Verification Chain — esgotar antes de chutar**

1. **Codebase:** Grep/Read no código existente
2. **Project docs:** [.claude/conventions/](.claude/conventions/), [.claude/procedures/](.claude/procedures/), [.claude/anti-patterns/](.claude/anti-patterns/), [specs/STATE.md](specs/STATE.md)
3. **Memory:** MEMORY.md e memórias persistentes
4. **Web search:** docs oficiais, fontes reputáveis
5. **Flag uncertain:** "não tenho certeza, eis o raciocínio, verifica"

Nunca pular para 5 se 1-4 estão disponíveis. **Nunca fabricar API/pattern.** Se não encontrou, diz "não sei".

**Auto-Sizing — profundidade da revisão proporcional ao escopo**

| Tamanho | O que é | Pipeline |
|---|---|---|
| Small | ≤3 arquivos, 1 frase | Quick fix; anota em `Quick Tasks Completed` no STATE.md |
| Medium | <10 steps, sem novo pattern | analyst → architect → critic (mín. 1 rodada) → coder → eval |
| Large | Multi-componente (backend+frontend+Firestore+CI) | analyst → architect → critic (mín. 2 rodadas) → coder → eval |
| Complex | Ambiguidade ou domínio novo | igual Large; rodadas do critic a partir da 2 focam nos pontos ambíguos |

Quando em dúvida, **sobe** — nunca desce. As 4 fases do harness foram todas Large.

Cada fase SDD termina com um bloco `SDD HANDOFF` (status, próxima fase e modelo recomendados, commit, perguntas em aberto) — recomendação, não execução automática. Cada rodada do `sdd-critico` roda em contexto fresco. Fases 1–2 não commitam; o critic commita a cada rodada, o coder no fim, o eval o `EvalReport.md` e o arquivamento; só o eval faz push, e só em PASS completo fora de `test`/`main`.

Não usar worktree nas fases 1 a 3 do SDD. Usar worktree quando houver mais de um agente ativo nas fases 4 ou 5, e a worktree deve ser fechada assim que a spec for arquivada.

**Anti-Loop Protocol — parar após 2 falhas**

Falhou 2x na mesma coisa → PARA → lê o erro completo → pergunta "por quê?" 5 vezes → explica root cause → apresenta 2-3 opções → espera o user escolher. Cada tentativa adicional queima tokens, cache e confiança.

**Model Routing por fase**

| Quando | Modelo |
|---|---|
| SDD analyst/architect/critic, debug profundo, decisões arquiteturais | **opus** |
| Feature work, code review, refactors, implementação na maioria dos casos | **sonnet** (default) |
| Lint, rename, edits triviais, lookups rápidos | **haiku** |

Em chamadas de `Agent`, setar `model` explicitamente: Explore=haiku, Plan/sdd-*=opus, code-reviewer/tester/docs-writer=sonnet.

**Memória persistente — onde vive o quê**

Conhecimento de projeto vai pro git; conhecimento pessoal fica per-user. Meta-regras de quando salvar / tipos / formato vivem no system prompt do Claude Code — não duplicar.

- **No repo, em [.claude/memory/](.claude/memory/)** — contexto do projeto que não cabe em nenhum bucket canônico (convenção, AD/B/L, regra de negócio, runbook, skill). Tipicamente estado transiente ou meta-guidance cross-cutting. Critério em [.claude/memory/README.md](.claude/memory/README.md).
- **Per-user, em `~/.claude/projects/<endereço>/memory/`** — perfil pessoal, preferências individuais. Fora do git.

Ao salvar nova memória: primeiro checar se cabe em `.claude/conventions/X.md`, `specs/STATE.md` (AD/B/L), `docs/business-rules/`, `docs/user-personas.md`, ou `.claude/procedures/` — esses são canônicos. `.claude/memory/` é só pro que não cabe em nenhum. Datas relativas viram absolutas no save ("quinta" → "2026-03-05").

**Self-reflection antes de done**

Checklist binário, evinha-específico. Rodar antes de marcar tarefa concluída (Small) ou antes de invocar `sdd-avaliador` (Medium/Large/Complex — eval ainda roda depois, isto é gate de auto-controle, não substituto).

- [ ] **Invariantes que sangraram** aplicáveis ao escopo verificadas: vars de emulator no env do backend, overrides em `.env.development.local` (não `.env.local`), mutação + audit no mesmo batch/transaction, `if (browser)` em guards reativos
- [ ] **Convenção do domínio tocado** respeitada (`.claude/conventions/<domínio>.md` é canônica — AD-020)
- [ ] **Tests + checks** rodam limpos proporcional ao escopo: backend `go vet ./... && go test ./...`; frontend `npm run lint && npm run check`
- [ ] **Strings de UI e erros da API em pt-BR**
- [ ] **Audit no mesmo batch/transaction** para cada mutação que altera estado (se backend)
- [ ] **Spec divergence** anotada em comentário do código (se Large/Complex e tipo/decisão divergiu do `Architect.md`)

Falhou em algum item? Conserta antes de declarar done — não atalho via "vou anotar pra depois". Para Small, o checklist roda mentalmente e a tarefa é nota no `Quick Tasks Completed` do `STATE.md`.

---

## Convenções gerais

- **Pt-BR** em strings de UI e mensagens de erro retornadas ao cliente. Comentários técnicos em código podem ser en-CA ou pt-BR.
- **Datas:** ISO-8601 no wire, formato pt-BR (`dd/MM/yyyy`) na UI. 24h. CAD para valores monetários.
- **Links reais de Google Drive e Google Forms nunca entram no git** (o código é aberto, AGPL). Isso vale para planilhas, documentos, pastas e formulários (`docs.google.com`, `drive.google.com`, `forms.gle`, `forms.google.com`) e para IDs de arquivo, inteiros ou truncados, em código, testes, specs, docs, comentários e mensagens de commit. Em exemplos e fixtures, usar placeholder (`<ID>`, `<link do formulário>`) ou ID obviamente falso. Links reais vão em arquivo `*.DNP.*` (gitignorado) ou no apontador de fontes gitignorado.
- **Papéis:** mapa `roles` em `pessoas/{id}` (portadora dos papéis desde a P5/`catalogo-pessoas-autorizacao`, 2026-08), uma chave por módulo. `users/{uid}` (o login) é ponteiro via `pessoaId` — nunca carrega `roles` diretamente; a resolução é sempre `uid → pessoaId → pessoas/{id}.roles`. Valores: `roles.gestao: "delegador" | "admin"`, `roles.almoco: "voluntario"` (sem subdivisão — BR-ACL-005), `roles.atendimento: "voluntario" | "atendente"`, `roles.membros: "voluntario" | "secretario"`. `roles = {}` = tela de espera/desativado. Caixa/Cozinha/Reservador são *personas* (contexto + dispositivo), não papéis. `"membro"` é termo reservado ao associado oficial da nonprofit (registro ONCA, módulo Membros) — não é valor de papel de acesso (rename `papel-voluntario`, 2026-07-19). Modelo unificado em 2026-05-27 (`unificacao-controle-acesso`); troca do sujeito (login → pessoa) em 2026-08 (AD-041); canônico em `docs/business-rules/controle-de-acesso.md` + `docs/user-personas.md`.
- **Spec divergence:** se o coder diverge de `Architect.md` por motivo técnico (ex.: `json.RawMessage` em vez de `*string`), o tipo no código vale e fica documentado no comentário do tipo. Não mudar `Architect.md` retroativamente sem aprovação.
- **Camada canônica:** este `CLAUDE.md` é canônico para stack, índice de descoberta, invariantes que sangraram e convenções gerais cross-domain. `.claude/conventions/X.md` é canônica para o domínio X. `Architect.md` é por-feature. Quando regra de domínio diverge entre lugares, `.claude/conventions/X.md` vence (AD-020).
