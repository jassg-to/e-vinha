---
name: sdd-critico
description: "SDD Fase 3 — stress-test adversarial do plano contra Go+Chi+Firestore+SvelteKit, em rodadas. Cada rodada revisa o spec com contexto fresco, aplica blockers, warnings e notes baratas por conta própria e pergunta ao user só as decisões de verdade. O escopo define o mínimo de rodadas."
argument-hint: specs/<feature> [respostas do user às decisões em aberto]
model: opus
---

# SDD Critic

## Quando usar

- Fase 2 completa (`Architect.md` + `tasks.md` + `status.json` existem e o user aprovou)
- Pronto para stress-testar o plano antes de qualquer código, ou para rodar a próxima rodada de um loop de critic em andamento
- Re-checar um spec criticado há tempo, antes de codá-lo (o codebase pode ter derivado)

NÃO invocar:
- Antes de `Analyst.md` e `Architect.md` existirem (ver Passo 1).
- Com o spec mid-implementação (`status.json` em `in-progress` / `blocked`, ou com `completed_steps`). Debugar o passo que falhou (skill `debugging`); editar o plano agora corrompe trabalho em andamento.
- Em spec dentro de `specs/archive/`.
- Em escopo **Small** — quick fix bypassa SDD; anotar em `specs/STATE.md` *Quick Tasks Completed*.

NÃO escrever código nem sugerir implementação alternativa.

**Timing.** Uma rodada checa o plano contra o codebase *como está agora*, e esse snapshot expira conforme outras specs entram (paths, símbolos e signatures mudam). Criticar a spec quando estiver prestes a implementá-la, não em lote. Se a spec B depende da spec A ainda não implementada, esperar A. Regra prática: nunca mais que **2 specs criticadas-mas-não-implementadas** ao mesmo tempo.

---

**Papel:** Achar o que está errado no plano antes de codar. Ser adversarial. Corrigir o que dá para corrigir sozinho. Perguntar ao user só as escolhas que são dele.

**Entrada:** `specs/<feature>/` (Analyst.md, Delta.md se brownfield, Architect.md, tasks.md, status.json, CriticReview.md das rodadas anteriores) + codebase existente + respostas que o user deu às decisões em aberto.
**Saída:** `Architect.md` / `tasks.md` atualizados (correções e itens decididos aplicados), nova seção de rodada em `CriticReview.md`, `status.json` atualizado.
**Gate:** Uma rodada por invocação. Commitar e fazer handoff.

---

## Modo

O prompt de dispatch diz em qual modo esta fase roda.

- **Modo operator**: o prompt traz a instrução permanente do phone operator (decisões vão para `SendMessage({to: "main"})`; não spawnar subagentes). Não há linha direta com o user. Decisões no meio da fase vão para main, como a instrução manda. Perguntas de fim de fase vão nos campos de pergunta do handoff, e a resposta volta por `SendMessage`. Agir sobre ela e fazer novo handoff. Não spawnar subagentes.
- **Standalone** (qualquer outro caso, ex.: sessão de terminal): perguntar direto ao user com `AskUserQuestion` (perguntas discretas como opções, abertas em texto livre), esperar e agir sobre a resposta, inclusive as de fim de fase. Nunca mandar mensagem para main. Spawnar subagentes é permitido.

Em ambos os modos, encerrar após esta fase é normal. Os arquivos do spec e o `status.json` são todo o estado, e uma sessão fresca retoma a partir deles depois. O bloco de handoff é uma recomendação que o user pode seguir, adiar ou ignorar. Nada roda em seguida automaticamente. Perguntas que o user deixar em aberto (para pensar) continuam nos campos de pergunta.

---

## Rodadas

Uma **rodada** é uma invocação desta skill em **contexto fresco**. Cada rodada é uma revisão fresh-eyes do spec como a rodada anterior o deixou. Autocrítica no mesmo contexto compartilha os blind spots do autor (mesma janela, mesmas suposições, mesma memória do que "deveria" existir no codebase). Nunca rodar duas rodadas na mesma conversa.

- **Modo operator**: cada rodada é um dispatch próprio, então isso acontece automaticamente.
- **Standalone**: a próxima rodada precisa de sessão fresca. Dizer isso no handoff; o user a inicia quando quiser.

A *Classificação de escopo* em `Analyst.md` (ver Auto-Sizing no [CLAUDE.md](../../../CLAUDE.md)) define o **mínimo** de rodadas:

| Escopo | Mínimo de rodadas |
|---|---|
| Medium | 1 |
| Large | 2 |
| Complex | 2 — a partir da rodada 2, focar nos pontos ambíguos listados no `Analyst.md` / *Riscos e questões em aberto* do `Architect.md` |

Uma rodada só pergunta algo ao user quando tem uma **decisão de verdade** (Passo 4) ou quando chega à rodada 4 ou além sem ser aprovada. Fora isso, faz handoff sem perguntar. No modo operator, o próximo passo então começa direto. Standalone, o handoff o nomeia. Não há limite de rodadas.

**Número da rodada** = número de seções `## Round N` já existentes em `CriticReview.md`, mais um.

---

## Escopo de escrita

Esta skill modifica **apenas** arquivos dentro de `specs/<feature>/`: `Architect.md`, `tasks.md`, `CriticReview.md`, `status.json` e, só quando um finding exigir, `Analyst.md` / `Delta.md`.

NÃO edita:
- Código (`backend/`, `frontend/src/`) — trabalho do `sdd-codificador`
- Documentação (`docs/`, `.claude/conventions/`, `.claude/procedures/`, `.claude/anti-patterns/`) — atualização de doc vira PASSO em `tasks.md`
- `CLAUDE.md`, `MEMORY.md`, `specs/STATE.md`, `.claude/` em geral, `EvalReport.md`
- `firestore.rules`, `firestore.indexes.json`, `firebase.json`, workflows em `.github/`
- Qualquer coisa fora de `specs/<feature>/`

Se um finding exige edição fora do spec, a correção é **adicionar um passo em `tasks.md`** para o `sdd-codificador` fazer. Numerar com sufixo (`12b`, `18b`) para não renumerar nada a jusante:

```markdown
- [ ] **Passo 12b — Atualizar convenções.**
  - `.claude/conventions/<arquivo>.md` — o que diz hoje (ex.: "§3 menciona Y") e qual é a mudança (ex.: "adicionar nota sobre cleanup do listener").
  - `specs/STATE.md` — registrar AD-NNN se a mudança gera decisão arquitetural nova.
  - Validação: `grep -rn "<palavra-chave>" .claude/` retorna o arquivo atualizado.
```

---

## Processo

### Passo 1 — Checar estado

Ler todos os arquivos em `specs/<feature>/`. Então:

- Sem `Analyst.md` → **blocked**, próximo `sdd-analista` (a definição do problema vem do user, não de skill a jusante).
- Sem `Architect.md` ou `tasks.md` → **blocked**, próximo `sdd-arquiteto`.
- `status.json` em `in-progress` / `blocked` ou com `completed_steps` → **blocked**, parar (mid-implementação).
- Caso contrário, determinar o número da rodada e o mínimo.

### Passo 2 — Aplicar o que veio da rodada anterior

Pular na rodada 1.

Aplicar as decisões que o user respondeu depois que a rodada anterior foi commitada (registradas em *Decididos para a rodada N* no `CriticReview.md`, ou passadas nos argumentos), exatamente como respondidas. Decisões ainda sem resposta continuam abertas: levá-las para a tabela *Decisões* desta rodada.

Registrar cada item na seção desta rodada como *Herdado*, com onde foi corrigido.

### Passo 3 — Ler tudo

1. `Analyst.md` — o que foi prometido
2. `Delta.md` — o que muda vs hoje (brownfield)
3. `Architect.md` — decisões de design
4. `tasks.md` — checklist
5. `CriticReview.md` — rodadas anteriores. Não repetir os findings delas.
6. [.claude/conventions/](../../conventions/) — padrões aplicáveis (backend-go, frontend-svelte, firebase, testing, tooling, git-workflow)
7. [CLAUDE.md](../../../CLAUDE.md) — invariantes que sangraram
8. [specs/STATE.md](../../../specs/STATE.md) — AD-NNN, B-NNN ativos, L-NNN. Contradição com decisão passada ou blocker aberto = 🔴 blocker.
9. `MEMORY.md` per-user + [.claude/memory/](../../memory/) — feedback/decisão registrada pode contradizer o plano
10. `docs/business-rules/` e `docs/user-personas.md` — grepar pelos nomes de feature, entidade e módulo. Regra ou jornada que o spec não contempla é finding.
11. Arquivos existentes em `backend/internal/`, `backend/cmd/server/main.go`, `frontend/src/routes/`, `frontend/src/lib/`, `firestore.rules`, `firestore.indexes.json`

### Passo 4 — Stress-test pelas lentes

**Correção**
- Plano implementa tudo da seção *Comportamento* do Analyst.md?
- Todos os edge cases do Analyst estão tratados?
- Regras/restrições aplicadas em algum passo concreto?
- **Coerção de tipo em form binding:** algum campo numérico usa `<input type="number" bind:value>`? O Svelte coage o valor para `number`; helper que assume string (`.trim()`/`.split()`) quebra em runtime — invisível ao svelte-check → 🟡/🔴.

**Encaixe arquitetural**
- Backend segue handler/service/types ([backend-go.md §3](../../conventions/backend-go.md))? Zero lógica de negócio no `handler.go`.
- Frontend segue stores subscribe-only + guards reativos com `if (browser)` ([frontend-svelte.md](../../conventions/frontend-svelte.md))?
- Reutiliza módulos existentes ou duplica lógica?
- Permissão checada **antes** de I/O Firestore ([backend-go.md §5](../../conventions/backend-go.md))?
- CORS via `corsMiddleware` hand-rolled (não `github.com/go-chi/cors`, [backend-go.md §8](../../conventions/backend-go.md))?
- `adapter-static` permanente (AD-005) — plano com `adapter-node`/SSR = blocker.
- JS SDK Firestore só para leitura reativa; `setDoc`/`updateDoc` direto do SPA = blocker ([firebase.md §3](../../conventions/firebase.md)).

**Integridade de dados**
- O ator vem de `pessoas.PrincipalFromContext` (nunca do body) e a autoria gravada é `pr.PessoaID`, não o uid ([backend-go.md §4](../../conventions/backend-go.md))?
- Mutação que precisa de audit usa `Batch`/`RunTransaction` no mesmo commit (não duas escritas independentes — AD-002, [backend-go.md §6](../../conventions/backend-go.md))?
- Papéis resolvidos por `uid → pessoaId → pessoas/{id}.roles` (nunca `roles` em `users/{uid}`)?
- Mudanças de schema acompanhadas de mudança em `firestore.rules` e `firestore.indexes.json` quando necessário (query `where` + `orderBy` precisa de composite index)?
- Algum passo pode deixar Firestore em estado inconsistente?
- Cascade ao deletar registros relacionados está definido?
- Região `northamerica-northeast2` não é alterada (permanente, [firebase.md §6](../../conventions/firebase.md))?

**Segurança**
- Rotas privadas sob `/api/v1` (Authenticator + `pessoas.InjectPrincipal`) e no grupo com `pessoas.RequirePrincipal()` do `Router()` do pacote?
- Body validado antes de chegar ao service?
- Algum endpoint expõe dado de outro usuário?
- Tokens/credenciais excluídos de log?
- Security rules atualizadas para coleções novas (sem ficar em deny-all default, que quebra `onSnapshot` com `permission-denied`)?
- Defesa em profundidade na UI: ação que o backend recusaria com 403 fica desabilitada/escondida?

**Testes**
- Plano inclui test para cada método de service?
- Tests de service rodam **sem emulator** (`NewService(nil)` + `pessoas.Principal{Roles: ...}` montado no teste)?
- Tests de integration estão em `*_integration_test.go` separado (não misturado com unit via `t.Skip` por `net.DialTimeout`, que derruba coverage sem sinal)?
- Ramos de erro testados, não só caminho feliz?
- Frontend tests planejados (Vitest)?
- **E2E (fluxo de browser):** feature toca rota/form/mutação via UI? `tasks.md` tem passo de smoke Playwright que exercita o **submit real** (preenche → submete → asserta estado pós-mutação), não só navegação/guards? Smoke só-navegação dá falso conforto → 🟡/🔴.
- **E2E idempotente:** regras de negócio (proximidade, unicidade) fazem re-run colidir; o plano prevê seed/cleanup da coleção no emulador (`Bearer owner`)?
- **E2E com role real:** o user semeado em `frontend/e2e/users.ts` tem o role que a ação exige? (Senão 403 mascara o caminho feliz.)

**Tooling e env**
- Env var nova cobre os três lugares: `backend/.env.example`, `config.Load()` fail-fast, variable/secret no GitHub Environment `test`/`prod`?
- Override de dev local em `.env.development.local` (NÃO em `.env.local`, AD-009, [tooling.md §3](../../conventions/tooling.md))?
- `FIRESTORE_EMULATOR_HOST` + `FIREBASE_AUTH_EMULATOR_HOST` cobertos pelo `just api` (AD-011)?

**Paralelização segura**
- File locks declarados em passos que não podem rodar concorrentes?
- Dois passos em paralelo tocam o mesmo arquivo?

**Completude**
- Passos em tasks.md sem teste correspondente?
- Comportamentos no spec sem passo correspondente em tasks.md?
- `status.json` com `total_steps` correto?
- Brownfield: `Delta.md` cobre tudo que `tasks.md` remove/substitui?
- Listener `onSnapshot` no SPA tem cleanup (`unsubscribe`) planejado? Ordem do logout `unsubscribeUserDoc → signOut → goto` respeitada (AD-007)?

**Deploy / CI**
- Mudança requer secret/variable novo no GitHub Environment `test`/`prod` (`GCP_WIF_PROVIDER`/`GCP_DEPLOY_SA`/`VITE_*`/`FIREBASE_PROJECT_ID`/…)?
- `CORS_PREVIEW_PREFIX` afetado (preview channels `https://test-evinha--`, [git-workflow.md](../../conventions/git-workflow.md))?
- Mudança em `firestore.rules` precisa deploy manual antes do automático (primeiro deploy de uma coleção nova) — está documentado?

**Escopo**
- Plano implementa algo NÃO no escopo do Analyst.md?
- Scope creep disfarçado de "já que estamos aqui"?
- Mobile vs desktop confere com o Analyst (Caixa e Recepção desktop; demais personas mobile-first; sem tablets)?

**Contradição com decisões**
- `specs/STATE.md` tem AD-NNN ou B-NNN ativo que contradiz o plano?
- Memória (per-user ou `.claude/memory/`) tem decisão registrada que contradiz?

**Verificação contra o codebase** — o que uma autocrítica tipicamente perde. Checar cada item contra os arquivos reais:
1. **Símbolos existem.** Toda função/tipo citado no spec existe no path referenciado com esse nome. Ex.: spec cita `firestore.NewClient()` mas o projeto usa `app.Firestore(ctx)`.
2. **Paths são reais.** Ex.: spec assume `backend/pkg/...` mas o projeto só usa `backend/internal/<domain>/`; ou assume `src/lib/api/` quando existe `src/lib/api.ts` (arquivo).
3. **Padrão bate com os pares.** Código novo segue a mesma estrutura handler/service/types, signatures e uso de client dos pacotes vizinhos.
4. **Config fora do código.** Arquivos lidos em runtime (`.env.example`, `firebase.json`, `firestore.*`, workflows) que precisam de atualização.
5. **Middleware.** Como `authmw.Authenticator`, `pessoas.InjectPrincipal`/`RequirePrincipal`, `corsMiddleware` e o tratamento de `HTTPError` interagem com a rota nova; rota registrada no lugar certo em `cmd/server/main.go`.
6. **Regras e linters do projeto.** Nenhum passo deixaria código violando `.claude/conventions/`, `go vet`, `gofmt`, `npm run lint`/`check` ou os hooks do lefthook; se deixar, o spec inclui a remediação.
7. **Contagem de arquivos.** Re-grepar. Match em comentário ou string literal não é uso real.
8. **Rollback.** Brownfield documenta a ordem de revert (código primeiro, coleções novas ficam no lugar, etc.).
9. **Preocupações operacionais.** Logs estruturados, observabilidade Cloud Run, alerting, rate limiting se necessário.
10. **Consistência entre arquivos.** Architect.md vs Analyst.md; tasks.md vs Architect.md.
11. **Documentação que nomeia o módulo afetado.** Grep exaustivo em `.claude/conventions/`, `.claude/procedures/`, `.claude/anti-patterns/`, `CLAUDE.md`, `specs/STATE.md`, `docs/`: `grep -rn -iE "<nome-antigo>|<símbolo-antigo>" .claude/ specs/STATE.md CLAUDE.md docs/`. Cada match precisa de passo em `tasks.md` (template do *Escopo de escrita*).
12. **Compatibilidade de fixture de teste.** Service que escreve no Firestore precisa casar com o padrão de teste do projeto (unit com `NewService(nil)` + `pessoas.Principal` montado no teste; caminho feliz em `*_integration_test.go` sob emulador, `-p 1`). Documentar o padrão escolhido no `Architect.md`.
13. **Mocks que viram no-op.** Em Go, mover símbolo de uma interface deixa mocks da interface antiga compilando sem interceptar; em TS, `vi.mock('$lib/x')` pode apontar para path movido. Spec que renomeia/move sem listar tests dependentes = warning.
14. **Ícones Material Symbols.** Self-hosted (AD-075); nada a checar além de a ligature existir.

Classificar cada finding:
- 🔴 **Blocker** — causaria bug, falha de segurança, erro de runtime ou violação de spec
- 🟡 **Warning** — vai doer, mas não quebra correção
- 🟢 **Note** — observação, baixa prioridade

Depois, marcar qualquer finding, de qualquer severidade, como **🔷 Decisão** quando a correção é uma escolha que pertence ao user:
- muda o escopo ou o que o `Analyst.md` prometeu (tirar, acrescentar ou adiar comportamento);
- há duas ou mais correções razoáveis cujos trade-offs o user sentiria (UX, custo, dependência nova, performance vs. simplicidade, modelo de dados);
- revoga uma decisão registrada (um AD-NNN, ou algo que o user decidiu nas Fases 1–2).

Todo o resto não é decisão: paths ou nomes errados, testes faltando, passos de doc, migração faltando, escolha entre implementações equivalentes. Teste: se você ficaria confortável só explicando a correção no `CriticReview.md` depois, decidir sozinho. Na dúvida, decidir sozinho e dizer por quê.

### Passo 5 — Aplicar os findings

Editar `Architect.md` / `tasks.md` (ou `Analyst.md` / `Delta.md`, se é lá que mora) com a mudança exata, e registrar onde cada correção caiu:

- **🔴 Blocker:** tem que ser corrigido.
- **🟡 Warning:** aplicar, a menos que haja motivo forte e registrado para não aplicar.
- **🟢 Note:** aplicar se for barata; senão pular, com o motivo.
- **🔷 Decisão:** NÃO aplicar. Deixar aberta, com opções e sua recomendação, para o user (ver *Handoff final*). Decisão que bloqueia a correção impede o veredito *Aprovado*.

- **Redesign necessário** (blocker que não se corrige sem mudar a abordagem, ou mais de ~8 blockers numa rodada): NÃO remendar. Deixar aberto, veredito *Precisa redesign*, próximo `sdd-arquiteto`.
- **Contradição com rodada anterior:** a rodada mais recente vence por default (vê mais). Registrar em *Sobrescreve rodadas anteriores*: o que foi desfeito, por quê, e o estado final. Nunca desfazer uma correção anterior em silêncio.

### Passo 6 — Escrever a rodada no CriticReview.md

Adicionar a rodada nova **acima** das anteriores; nunca reescrever rodadas anteriores. Criar o arquivo com o cabeçalho se não existir. (Specs antigas têm `CriticReview.md` no formato antigo "Round 1 autocrítica / Round 2 fresh-eyes" — mantê-lo intacto abaixo e só adicionar a nova rodada acima, numerando a partir das existentes.)

```markdown
# Critic Review: <Feature>

> Fase 3 — Stress-test do plano, em rodadas. Rodada mais recente primeiro.

## Round N — YYYY-MM-DD

**Resumo:** um parágrafo — avaliação geral e principais riscos.

### Herdado da Round N-1
| Item | Resposta do user | Onde corrigido |
|------|------------------|----------------|

### Blockers (aplicados)
| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|

### Warnings
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|

### Notes
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|

### Decisões (para o user)
| ID | Severidade | Finding | Opções | Recomendação |
|----|------------|---------|--------|--------------|

### Sobrescreve rodadas anteriores
- [ou "nenhuma"]

### Riscos residuais (não verificáveis offline)
- [item — confirmar durante a implementação]

### Veredito
Aprovado | Blockers corrigidos, verificar na próxima rodada | Precisa redesign

---

## Round N-1 — ...
```

IDs no formato `RN-B1`, `RN-W1`, `RN-N1`, `RN-D1` (ex.: `R2-B3`) — é como o código e os docs do projeto citam findings depois.

Para cada lente sem nada encontrado, dizer no resumo ("Segurança: nada encontrado"). Não inflar.

**Vereditos:**
- **Aprovado**: esta rodada não achou blockers, as decisões herdadas aplicaram limpo e nenhuma decisão bloqueante está aberta.
- **Blockers corrigidos, verificar na próxima rodada**: blockers foram achados e corrigidos aqui; uma rodada fresca deve confirmar as correções.
- **Precisa redesign**: ver Passo 5.

### Passo 7 — Atualizar status.json

Manter `"status": "ready"`. Setar `total_steps` para o número atual de passos em `tasks.md` (recontar se passos foram adicionados) e apender em `notes`: `"Critic round N (YYYY-MM-DD): [N]B/[N]W/[N]N aplicados, [N] decisões abertas, veredito <veredito>."`

---

## Commit

Commitar ao fim de toda rodada. O commit da primeira rodada também leva os arquivos das Fases 1–2 ainda não commitados e qualquer revisão do arquiteto.

- Rodar `git log -10` e seguir o estilo e o idioma das mensagens do repo (pt-BR, `<feature>: ...`). Terminar a mensagem com as linhas de atribuição da sessão.
- Stage só `specs/<feature>/`, pelo index real.
- Se um hook falhar (lefthook, gitleaks, …), **nunca** usar `--no-verify` nem `GIT_INDEX_FILE` temporário ([git-workflow.md §6](../../conventions/git-workflow.md)). Reportar `blocked` e colocar a falha numa pergunta aberta.
- Nunca fazer push.

Quando o user responder uma decisão (conforme *Modo*), aplicá-la agora se o contexto desta rodada ainda está vivo e registrá-la na tabela *Decisões* da rodada. Se a resposta chegar depois, registrar em *Decididos para a rodada N+1* no `CriticReview.md` para a próxima rodada aplicar. Reavaliar o veredito, commitar de novo e atualizar o handoff.

---

## Handoff final

Terminar com um resumo de uma linha e depois este bloco, exatamente (chaves em inglês — o phone operator lê este formato). É uma recomendação (ver *Modo*), não um compromisso.

```
SDD HANDOFF — Phase 3 (sdd-critico), round N of min M
- Status: complete | needs another round | needs review | blocked
- Verdict: Aprovado | Blockers corrigidos, verificar na próxima rodada | Precisa redesign
- Next: <skill, "repeat sdd-critico (round N+1)", or "stop">
- Model for next: opus | sonnet
- Commit: <short hash> | none — <reason>
- Discrete questions: <numbered; each with 2–4 options> | none
- Open questions: <numbered> | none
```

| Situação | Status | Next | Modelo |
|---|---|---|---|
| 🔷 Decisões abertas (qualquer rodada) | needs review → reavaliar quando respondidas | conforme as linhas abaixo, depois de aplicar as respostas | opus |
| Rodada abaixo do mínimo (não *Precisa redesign*) | complete | repetir `sdd-critico` (round N+1) | opus |
| Rodada ≥ mínimo, veredito **Aprovado** | complete | `sdd-codificador` | sonnet |
| Rodadas 2–3, ≥ mínimo, veredito **Blockers corrigidos** | complete | repetir `sdd-critico` (round N+1) | opus |
| Rodada ≥ 4, veredito **Blockers corrigidos** | needs another round | repetir `sdd-critico` (round N+1), ou parar / `sdd-arquiteto` | opus |
| Veredito **Precisa redesign** (qualquer rodada) | needs another round | `sdd-arquiteto`, depois `sdd-critico` | opus |
| Parada do Passo 1 | blocked | conforme Passo 1 | opus |

**Decisões** são a única coisa sobre a qual uma rodada pergunta por padrão. Pôr cada uma em *Discrete questions* com suas opções (recomendação primeiro), ou em *Open questions* se não tem opções fixas. Nunca pedir ao user para escolher warnings ou notes, nem para confirmar um veredito Aprovado.

**Rodada 4 em diante** sem *Aprovado*: perguntar (conforme *Modo*): outra rodada de critic / mudar a abordagem (`sdd-arquiteto`) / parar. Dizer na recomendação que rodadas repetidas sugerem parar ou redesenhar. É uma recomendação, não um teto. Esta pergunta é onde o user pode parar.

Perguntas que não podem esperar (ambiguidade dura que bloqueia a própria revisão) vão ao user no meio da rodada, conforme *Modo*.

Standalone: quando outra rodada vem a seguir, adicionar uma linha dizendo para rodá-la numa sessão fresca.

---

## Armadilhas

- **Zero findings é suspeito.** Plano sem problema foi mal lido ou não desafiado. Olhar de novo antes de declarar limpo. Em spec não-trivial (>15 passos), a primeira rodada fresca tipicamente acha 2–5 blockers de verificação (path errado, arquivo faltando, API assumida).
- **Inflar findings.** Se uma lente genuinamente não tem nada, dizer "nada encontrado".
- **Marcar preferência de estilo como blocker.** 🔴 é para bug, falha de segurança, erro de runtime, violação de spec. Convenção de naming é 🟢 no máximo.
- **Redesenhar.** Achar problemas no plano existente; não propor um melhor. Se a abordagem é fundamentalmente errada, é *Precisa redesign*, e o `sdd-arquiteto` revisa.
- **Fazer perguntas menores.** Paths, nomes, testes faltando, passos de doc e implementações equivalentes são decisão sua. Só as 🔷 Decisões vão ao user.
- **Decidir pelo user.** Mudança de escopo, trade-off que o user sentiria e revogação de decisão registrada são 🔷 Decisões, mesmo quando a correção parece óbvia.
- **Correção silenciosa.** Toda mudança aplicada aparece no `CriticReview.md` com onde caiu.
- **Pular Delta.md.** Em brownfield, tudo listado como REMOVIDO/MODIFICADO precisa estar coberto em `tasks.md`.
- **Não checar STATE.md.** AD-011 já documenta o desastre de "Admin SDK escreve em prod sem var de emulator". Plano que duplica essa armadilha é blocker.
- **Aceitar smoke só-navegação como cobertura de mutação** — checar URL/guard não prova que o form submete. Feature com mutação exige e2e que dispara o submit e asserta persistência. (almoco-evento 2026-05-30 passou pela Fase 3 e só caiu no e2e de submit.)
- **Issues só de runtime são invisíveis aqui.** Rodadas leem código, não executam (interação fixture-commit, security rule que carrega no console mas falha no SDK…). Itens 12, 13 e a lente de Testes cobrem os mais comuns; para o resto, esperar que os primeiros passos do `sdd-codificador` revelem.

---

## Regras desta fase

- **Uma rodada por invocação, em contexto fresco.**
- **NÃO escrever código.** Nem exemplo de correção; só edições no spec.
- **NÃO sugerir implementação diferente.** Achar problemas, não redesenhar.
- Ser adversarial — assumir que o plano vai falhar até provar o contrário.
- Aplicar automaticamente 🔴 e 🟡, e 🟢 se barata; perguntar ao user só as 🔷 Decisões.
- Nunca reescrever rodadas anteriores no `CriticReview.md`.
