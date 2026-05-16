---
name: sdd-harden
description: "SDD Fase 3 — duas rodadas de critic com fresh-eyes pass + aplicação automática das correções. Leva o spec de 'Fase 2 completa' para 'implementação-ready' sem ping-pong manual."
model: opus
---

# SDD Harden

## Quando usar

Este skill é o **ponto único de entrada** para levar qualquer spec de "existe em `specs/`" até "pronto para `sdd-coder`". Detecta o estado atual e ou avança (preenchendo fases que faltam) ou roda uma rodada de verificação (se já está hardenado).

Usar quando:
- **Quer o spec implementação-ready em uma tacada.** Default após `sdd-analyst`. Harden detecta o que falta (Architect.md, tasks.md, CriticReview.md) e preenche — vai direto de "Analyst aprovado" para "pronto para sdd-coder" sem encadear skills manualmente.
- User re-invoca em spec já hardenado para confirmar que nada regrediu (verification pass — estado S2).
- Migrações brownfield em módulos novos onde o autor do spec teve que fazer muitas suposições sobre o código existente.

O escopo do *Auto-Sizing* (setado em `Analyst.md` Passo 0) informa a **profundidade** que harden aplica internamente — Medium recebe Round 1 leve, Large recebe as duas rodadas, Complex aperta Round 2 nas áreas ambíguas. NÃO decide *se* harden roda; harden é o orchestrador default após Fase 1 para tudo exceto Small.

Quando NÃO usar:
- **Escopo Small** (≤3 arquivos, descrição de uma frase). Quick fix bypassa SDD — fazer o fix, verificar, anotar em `specs/STATE.md` *Quick Tasks Completed*.
- Fase 1 não está pronta (sem `Analyst.md`) — invocar `sdd-analyst` primeiro.
- Spec em `specs/archive/` — tarde demais.
- Spec mid-implementação (`status.json` em `in-progress` ou `blocked`, ou alguns `completed_steps`) — debugar o passo que falhou em vez de re-rodar harden.

---

## State machine

Detectar o estado antes de qualquer coisa, a partir dos arquivos presentes em `specs/<feature>/` e do conteúdo de `status.json`:

| Estado | O que existe | Ação |
|--------|--------------|------|
| **S0** | Só `Analyst.md` (greenfield) ou `Analyst.md` + `Delta.md` (brownfield). Sem `Architect.md`. | **Propor auto-invocar `sdd-architect`.** Reportar estado com plano de uma linha: "Fase 2 faltando — vou invocar sdd-architect para produzir Architect.md + tasks.md, revisar a saída com você, depois rodar as duas rodadas de harden. OK?" Esperar confirmação explícita. |
| **S1** | `Analyst.md` (+ Delta.md) + `Architect.md` + `tasks.md`. Sem `CriticReview.md`, ou existe mas não é substancial (ver §Passo 2). | **Fluxo padrão de harden** — rodar as duas rodadas, aplicar correções, marcar ready. Sem confirmação. |
| **S2** | Todos os arquivos Fase 2 + `CriticReview.md` substancial com Round 1 e Round 2 no audit trail. `status.json` é `ready`. | **Verification pass.** Spec já foi hardenado. Rodar UMA Round 3 fresh-eyes com prompt "achar o que AMBAS as rodadas anteriores perderam". Se Round 3 não acha nada material, apenda linha de confirmação ao topo do `CriticReview.md`. Se acha algo, tratar como nova rodada. |
| **S3** | `status.json` em `in-progress`, `blocked`, ou com `completed_steps`. | **STOP.** Spec mid-implementação; harden é destrutivo nesse estado. Sugerir debugar o passo que falhou. |
| **S4** | Sem `Analyst.md` ou diretório vazio. | **STOP.** Invocar `sdd-analyst` primeiro — definição do problema deve vir do user, não de um skill downstream. |

---

## Timing — quando hardenar (NÃO em lote)

Round 2 tira um snapshot do código. **Esse snapshot expira.** Cada spec implementada muda paths, símbolos e signatures — invalidando asserções de Round 2 em qualquer outro spec hardenado antes.

| Situação | Fazer |
|----------|-------|
| Prestes a implementar uma spec | Hardenar agora (ou S2 verification pass se já hardenado) |
| 10 specs no backlog | Hardenar uma por vez, **conforme chega nela** — não tudo upfront |
| Spec B depende de Spec A (não implementada ainda) | Não hardenar B ainda. Esperar A completar, então hardenar B contra o novo estado |
| Hardenado semanas atrás, agora pronto pra codar | Re-rodar `sdd-harden` — entra em S2, confirma sem drift, barato |

Regra prática: nunca mais que **2 specs hardenadas-mas-não-implementadas** ao mesmo tempo. Além disso, está pagando tokens para verificar contra estado que não vai existir quando codar.

---

**Papel:** Tornar um spec à prova de bala antes de implementar. Duas rodadas adversariais, com todas as findings aplicadas de volta aos arquivos do spec na mesma sessão.

**Entrada:** Spec Fase 2 em `specs/<feature>/` contendo `Architect.md` + `tasks.md`.

**Saída:**
- `Architect.md` + `tasks.md` atualizados com correções de blockers e warnings aplicadas direto
- `CriticReview.md` com o audit trail completo das duas rodadas
- `status.json` em `"ready"` com `total_steps` batendo com `tasks.md` e `notes` resumindo o que cada rodada achou

**Gate:** Quando este skill completa, o spec está pronto para `sdd-coder` sem revisão manual adicional.

---

## Safety — o que este skill pode editar

Este skill modifica **apenas** arquivos dentro de `specs/<feature>/`:
- `Analyst.md`, `Delta.md`, `Architect.md`, `tasks.md`, `CriticReview.md`, `status.json`

NÃO edita:
- Arquivos de código (`backend/`, `frontend/src/`) — trabalho do `sdd-coder`
- Documentação (`docs/`, `.claude/conventions/`, `.claude/procedures/`) — atualizações de doc viram STEPS em `tasks.md` para o `sdd-coder` executar
- `CLAUDE.md`, `MEMORY.md`, `.claude/` em geral
- `firestore.rules`, `firestore.indexes.json`, `firebase.json`, workflows em `.github/`
- Qualquer coisa fora de `specs/<feature>/`

Se uma finding sugere editar algo fora do spec, a correção é **adicionar um passo em `tasks.md`** instruindo `sdd-coder` a fazer a edição depois — não fazer agora.

**Template de passo de atualização de doc** (usar quando adicionar tarefa de doc a `tasks.md`):

```markdown
- [ ] **Passo Nb — Atualizar convenções.**
  - `.claude/conventions/<file>.md` — qual seção atualmente diz X (ex.: "§3 menciona Y"), e qual é a mudança (ex.: "adicionar nota sobre cleanup do listener").
  - `specs/STATE.md` — registrar AD-NNN se a mudança gera decisão arquitetural nova.
  - Validação: `grep -rn "<keyword>" .claude/` retorna o arquivo atualizado.
```

Numerar passo de doc com sufixo (`12b`, `18b`) para encaixar sem renumerar.

---

## Por que duas rodadas?

Uma autocrítica compartilha blind spots com o autor do spec — mesma janela de contexto, mesmas suposições, mesma memória do que "deveria" existir no codebase. Round 1 (sdd-critic, autocrítica) pega erros de lógica, tests faltando, gaps estruturais e inconsistências entre arquivos. Round 2 (Agent fresh-eyes com zero contexto) pega erros de verificação: nomes de função que não existem, paths errados, signatures que não batem com peers existentes, arquivos que ficaram fora da lista de modificar.

Padrão observado em outras pipelines SDD: para specs >15 passos, Round 2 acha tipicamente 2–5 blockers que Round 1 não pegou — quase sempre verification errors (path errado, API assumida que não existe, arquivo de config esquecido). Uma rodada só não basta.

---

## Processo

### Passo 1 — Detectar estado e propor plano

Ler cada arquivo presente em `specs/<feature>/`:

1. `Analyst.md` — o que foi prometido
2. `Delta.md` — o que muda vs hoje (brownfield)
3. `Architect.md` — decisões de design
4. `tasks.md` — checklist
5. `CriticReview.md` (se existe)
6. `status.json` — fase atual / contagem de passos

Classificar S0–S4. Então:

- **S4 (sem Analyst):** imprimir STOP, instruir invocar `sdd-analyst`. Sair.
- **S3 (in-progress/blocked):** imprimir STOP, sugerir debugar o passo. Sair.
- **S0 (só Fase 1):** "Fase 2 faltando — vou invocar sdd-architect para produzir Architect.md + tasks.md, você revisa a saída, depois rodo as duas rodadas de harden. OK?" Esperar confirmação. Se sim → Passo 1a. Se não → sair.
- **S1 (Fase 2 pronta, sem harden):** "Fase 2 em ordem, sem Critic substancial. Rodando harden padrão — Round 1 + Round 2 + aplicar correções." Ir para Passo 2.
- **S2 (já hardenado):** "Spec já hardenado (Round 1 + Round 2 em CriticReview.md). Rodando verification pass — uma Round 3 fresh-eyes para confirmar que nada foi perdido. Sem mudanças destrutivas a menos que apareça material novo." Ir para Passo 1b.

### Passo 1a — (S0) Invocar sdd-architect

Após confirmação:

1. Invocar via Skill:
   ```
   Skill(skill: "sdd-architect", args: "specs/<feature>")
   ```
   O skill é carregado como instruções; você (Claude) executa — lê Analyst.md, desenha, escreve `Architect.md` + `tasks.md` + `status.json`.

2. Após `sdd-architect` completar, ler os novos arquivos para verificar sanidade (não-vazios, seguem templates).

3. Resumo de 3 linhas do que foi decidido ("padrão handler/service/types em internal/atendimento, coleção atendimentos nova, N passos gerados") e pedir via `AskUserQuestion` com **duas opções**:
   - "Sim, segue pro harden" — Passo 2.
   - "Quero ajustar antes" — sair; user itera com `sdd-architect` ou dá feedback inline.

Este checkpoint humano existe porque `sdd-architect` toma decisões de design (escolha de coleção Firestore, naming, estratégia de batch/transaction) que o user precisa aprovar — auto-aplicar harden sobre arquitetura não revisada amplifica risco.

### Passo 1b — (S2) Setup do verification pass

O spec já tem CriticReview.md completo com as duas rodadas. NÃO sobrescrever.

O prompt do Agent para o verification pass difere de um Round 2 padrão em uma coisa: dizer ao Agent que DUAS rodadas anteriores aconteceram, e o trabalho dele é achar o que AMBAS perderam. Passar o `CriticReview.md` existente como contexto para evitar findings duplicadas.

Após o verification pass:
- **Round 3 nada material:** apender linha de uma frase ao topo do `CriticReview.md` — `> Verification pass em YYYY-MM-DD: sem novos findings; as duas rodadas anteriores permanecem autoritativas.` Atualizar `status.json.notes`. Parar.
- **Round 3 acha material novo:** tratar como Round 3 real. Aplicar correções (Passos 3 e 5). Apender seção "Round 3 (verification pass) — findings" acima da Round 2 existente em `CriticReview.md`. Atualizar `status.json.notes`.

Pular Passos 2–5 para S2 (verification pass substitui).

### Passo 2 — Round 1: autocrítica

Um `CriticReview.md` pré-existente conta como Round 1 só se for **substancial**:
- Pelo menos uma finding (🔴, 🟡, ou 🟢) em pelo menos três das lentes do `sdd-critic`, E
- Veredito claro ("Aprovado" ou "Precisa revisão"), E
- Sem blockers OU todos os blockers com cross-reference de onde foram aplicados

Um `CriticReview.md` que diz "sem problemas" em tudo, ou lista findings sem veredito, NÃO conta — re-rodar Round 1.

Caso contrário, invocar `sdd-critic` (ou fazer o passe adversarial direto), produzindo a tabela de findings (🔴 / 🟡 / 🟢) cobrindo todas as lentes do `sdd-critic`.

### Passo 3 — Aplicar findings de Round 1

Editar `Architect.md` e/ou `tasks.md` para cada finding:

- **🔴 Blocker:** corrigir. Cross-reference no CriticReview.md ("aplicado em: tasks.md Passo X").
- **🟡 Warning:** aplicar a menos que haja motivo forte registrado.
- **🟢 Note:** aplicar se barato; pular caso contrário. Documentar a decisão.

### Passo 4 — Round 2: fresh-eyes

Spawnar um Agent `general-purpose` (NÃO `sdd-critic` de novo — o ponto é janela fresca). O prompt deve ser autocontido porque o Agent começa com zero contexto:

```
Você está fazendo uma revisão fresh-eyes adversarial de um spec SDD em
`specs/<feature>/`. O spec foi escrito e autocriticado por outra instância
de Claude, mas autocrítica compartilha blind spots com o autor. Seu trabalho
é achar o que ele perdeu.

Contexto — o que a feature faz:
[1-2 frases]

O que ler (nesta ordem):
1. specs/<feature>/Analyst.md — problema
2. specs/<feature>/Delta.md — o que muda vs sistema atual (brownfield)
3. specs/<feature>/Architect.md — decisões, contratos
4. specs/<feature>/tasks.md — checklist
5. specs/<feature>/CriticReview.md — critic existente (não repetir suas findings)

Então spot-checkar o codebase para verificar suposições:
[Derivar a lista por grep no spec por paths absolutos (`backend/internal/...`,
`src/routes/...`, `src/lib/...`) e pegar os 4–7 mais referenciados. SEMPRE
incluir, independente do grep:
- `CLAUDE.md` na raiz do projeto
- Convenções aplicáveis em `.claude/conventions/`:
  - backend-go.md (se toca backend)
  - frontend-svelte.md (se toca frontend)
  - firebase.md (se mexe Firestore/Auth)
  - testing.md (se tem passo de teste)
  - tooling.md (se mexe env vars / Vite)
  - git-workflow.md (se afeta deploy / CORS)
- `specs/STATE.md` — ADs (AD-NNN), blockers ativos (B-NNN), lessons (L-NNN).
  Decisão passada ou blocker pode contradizer o spec. Contradição = 🔴 blocker.
- `~/.claude/projects/c--src-evinha/memory/MEMORY.md` mais qualquer memory
  referenciada no índice — feedback passado pode contradizer o spec.
- `firestore.rules` e `firestore.indexes.json` se o spec adiciona/altera coleção
- `cmd/server/main.go` para verificar onde a rota deve ser registrada e que CORS
  vai aceitar a origem]

Também grepar essas fontes para regra ou jornada dependente do que está sendo
migrado, para garantir que o spec cobre atualizações de doc:
- `.claude/conventions/*.md` — convenções de domínio
- `.claude/procedures/*.md` — runbooks que possam referenciar o módulo
- `.claude/anti-patterns/*.md` — anti-patterns forjados em incidente
- `specs/STATE.md` — ADs e Quick Tasks Completed

Reportar qualquer documento que o spec NÃO menciona mas que precisaria ser
atualizado/preservado.

O que procurar — coisas que autocrítico tipicamente perde:
[Usar o checklist de Round 2 abaixo — listar cada item]

Formato de saída:
## Findings que o critic existente perdeu
### 🔴 Blockers
### 🟡 Warnings
### 🟢 Notes
## Suposições do spec que VERIFIQUEI serem verdadeiras
## Suposições do spec que NÃO consegui verificar
## Veredito geral

Ser específico. "Parece bom" não serve. Se não acha nada em uma categoria,
dizer "nada encontrado" — não fabricar. Limitar findings a coisas que
materialmente afetam a implementação. Alvo: menos de 600 palavras.
```

### Passo 5 — Aplicar findings de Round 2

Mesma disciplina do Passo 3. Blockers de Round 2 são normalmente verification errors — corrigem por path/nome/signature no spec, não redesign.

Se Round 2 levanta finding que exige redesign genuíno (raro), NÃO aplicar silenciosamente — chutar o spec de volta para `sdd-architect` e parar.

**Conflito Round 1 vs Round 2:**

Às vezes Round 2 contradiz Round 1 (Round 1 disse "fazer X", Round 2 diz "não fazer X" ou "fazer Y"). **Round 2 vence por default** porque:
1. Tem mais informação — vê Round 1 E fresh-eyes do codebase.
2. Blind spots de Round 1 são exatamente o que Round 2 existe para pegar.

Ao aplicar a correção de Round 2, localizar a correção de Round 1 que foi desfeita e adicionar nota ao `CriticReview.md` sob sub-seção "Round 2 sobrescreveu Round 1": "Round 1 finding X foi [aplicada / não aplicada] mas Round 2 contradisse porque [razão]. Estado final: [Y]."

Nunca desfazer correção de Round 1 silenciosamente.

**Fallback se Agent de Round 2 falha:**

Se o Agent retorna nada, dá timeout, retorna formato não-parseável, ou recusa:
1. NÃO ir para Passo 6 com `status: ready`.
2. Surfacing o fail para o user com o que foi recuperado.
3. Oferecer duas opções: (a) re-spawnar com prompt mais estreito; (b) fazer Round 2 manualmente nesta conversa (reconhecendo o risco de blind spot).
4. NÃO tratar "Agent falhou" como "Round 2 não achou nada" silenciosamente.

### Passo 6 — Atualizar CriticReview.md como audit trail

Estrutura:

```markdown
# Critic Review: <Feature>

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica.
> Round 2 = fresh-eyes adversarial por agente independente.

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco achou [N] blockers e [N] warnings
adicionais que Round 1 perdeu. Todas aplicadas.

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| B1 | [descrição] | [arquivo + seção] |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|

### Round 2 Notes reconhecidas mas não aplicadas
- [item] — [razão]

### Round 2 Riscos residuais (não verificáveis offline)
- [item] — confirmar durante implementação

---

## Round 1 (autocrítica) — findings

[conteúdo original do CriticReview.md]
```

### Passo 7 — Atualizar status.json

```json
{
  "feature": "<feature>",
  "status": "ready",
  "current_step": 0,
  "total_steps": <contagem de tasks.md>,
  "completed_steps": [],
  "errors": [],
  "notes": "<depende do estado — ver abaixo>"
}
```

`total_steps` deve bater com o número real de `- [ ] **Passo ...**` em `tasks.md`. Se alguma rodada adicionou passos, recontar.

`notes` por caminho:
- **De S0 (auto-architect):** `"Fase 2 gerada por sdd-architect sob sdd-harden. Fase 3 duas rodadas: Round 1 [N]B+[N]W, Round 2 [N]B+[N]W. Todas aplicadas."`
- **De S1 (harden padrão):** `"Fase 1 + Fase 2 + Fase 3 (duas rodadas) completas. Round 1: [N]B + [N]W. Round 2 (fresh-eyes): [N]B + [N]W. Todas aplicadas."`
- **De S2 (verification, sem findings):** manter `notes` existente, apender `" | Verification pass em YYYY-MM-DD: sem novos findings."`
- **De S2 (verification, com findings):** manter `notes` existente, apender `" | Round 3 verification em YYYY-MM-DD: [N] finding(s) nova(s) aplicada(s)."`

---

## Checklist de Round 2 — o que pedir ao Agent fresh-eyes verificar

Categorias que autocrítico tipicamente perde no contexto deste projeto:

1. **APIs/símbolos assumidos existem.** Ex.: spec cita `firestore.NewClient()` mas o projeto usa `app.Firestore(ctx)`. Função renomeada ou nunca existiu.

2. **Paths são reais.** Subdiretórios assumidos podem não existir. Ex.: spec assume `backend/pkg/...` mas o projeto usa só `backend/internal/<domain>/`. Ou assume `src/lib/api/` quando o projeto tem `src/lib/api.ts` (arquivo).

3. **Padrão bate com código existente.** Código novo deve seguir o mesmo padrão handler/service/types em `backend/internal/`. Ex.: Architect.md propondo lógica de negócio no `handler.go` quando convenção é zero lógica em handler ([backend-go.md §3](../../conventions/backend-go.md)).

4. **`actorUID` vem do middleware, nunca do body.** Spec que aceita `user_id` do payload = blocker imediato ([backend-go.md §4](../../conventions/backend-go.md)).

5. **Permissão antes de I/O Firestore.** Se a função lê Firestore antes de checar role, test sem emulator quebra e a permissão fica intestável ([backend-go.md §5](../../conventions/backend-go.md)).

6. **Mutação + audit no mesmo batch/transaction.** Duas escritas independentes deixam audit órfão se a segunda falhar ([backend-go.md §6](../../conventions/backend-go.md)). Spec que separa = blocker.

7. **Vars de emulator cobertas.** Plano que adiciona código que toca Firestore no backend mas não menciona `FIRESTORE_EMULATOR_HOST` + `FIREBASE_AUTH_EMULATOR_HOST` para dev local — risco de escrita silenciosa em prod (AD-011, [firebase.md §2](../../conventions/firebase.md)). Confirmar que `just api` cobre.

8. **`.env.development.local` vs `.env.local`.** Plano de frontend que adiciona override de env deve usar `.env.development.local` — `.env.local` é silenciosamente sobrescrito por `.env.development` (AD-009, [tooling.md §3](../../conventions/tooling.md)).

9. **CORS hand-rolled, sem libs.** Spec que sugere adicionar `github.com/go-chi/cors` ou similar = blocker. `corsMiddleware` em `cmd/server/main.go` é a única camada ([backend-go.md §8](../../conventions/backend-go.md)).

10. **`firestore.rules` cobre coleção nova.** Coleção nova sem regra explícita fica em deny-all default → `onSnapshot` no SPA falha com `permission-denied`. Plano que adiciona coleção mas não menciona rules = warning ou blocker dependendo do caso.

11. **`firestore.indexes.json` cobre query nova.** Query com `orderBy` + `where` precisa de composite index — runtime joga link pra criar, mas spec deveria já planejar.

12. **`adapter-static` permanente.** Plano que sugere `adapter-node` ou SSR = blocker. AD-005 documenta a decisão; rever exigiria reabertura de discussão.

13. **`if (browser)` em `$:` com `goto()`.** Mesmo com SSR off, `vite build` executa em Node para gerar shell estático. Sem o guard, build quebra ([frontend-svelte.md §2-3](../../conventions/frontend-svelte.md)).

14. **Ordem do logout.** `unsubscribeUserDoc → signOut → goto`. Inverter dispara `onSnapshot` com doc deletado ([frontend-svelte.md §4](../../conventions/frontend-svelte.md)).

15. **Stores: só `{ subscribe }`.** Spec que exporta `set`/`update` direto = warning (quebra encapsulamento).

16. **Defesa em profundidade na UI.** Botão que dispara ação que o backend retornaria 403 deve estar desabilitado/escondido. UI só confiando no 403 = warning.

17. **JS SDK Firestore só para leitura reativa.** Spec que faz `setDoc` ou `updateDoc` direto do SPA = blocker. Toda escrita via `apiFetch` ([firebase.md §3](../../conventions/firebase.md)).

18. **Tests de service sem emulator.** Plano que faz unit tests dependentes do emulator = blocker. Permissão usa `nil` client; caminho feliz usa fake. Integration em arquivo separado ([testing.md §1, §3](../../conventions/testing.md)).

19. **`emulator-skip-everywhere` em unit tests.** Anti-padrão: misturar unit e integration no mesmo arquivo com `t.Skip` por `net.DialTimeout`. Coverage cai de ~65% para ~17% sem sinal. Spec que sugere isso = blocker.

20. **Região Firestore.** `northamerica-northeast2` (Montreal) é permanente — compliance CAD. Plano que sugere outra região = blocker, exige reabertura ([firebase.md §6](../../conventions/firebase.md)).

21. **Env var nova cobre os três lugares.** (a) `backend/.env.example`, (b) `config.Load()` fail-fast, (c) variable/secret no GitHub Environment `test`/`prod` (consumido por `deploy.yaml`). Faltando algum = blocker para deploy.

22. **`CORS_PREVIEW_PREFIX` se mudou origem.** Preview channels do Firebase Hosting precisam de prefixo `https://test-evinha--` (siteId real) ([git-workflow.md §2, §5](../../conventions/git-workflow.md)). Spec que muda origem sem mencionar = blocker.

23. **Inconsistências entre arquivos do spec.** Architect.md contradiz Analyst.md em alguma coisa? `tasks.md` pula algo que Architect descreveu?

24. **Contagem de arquivos correta.** Re-grepar. Falso positivo comum: arquivo aparece no grep mas o match é em comentário ou string literal, não em código real.

25. **Estratégia de rollback.** Para brownfield, spec deveria documentar ordem de revert (código primeiro, deixar coleções novas no lugar, etc).

26. **Preocupações operacionais.** Logs estruturados, observabilidade Cloud Run, alerting, rate limiting se necessário.

27. **Mobile vs desktop confere.** Caixa e Recepção são desktop; demais personas mobile-first; sem tablets. Plano que assume tablets ou ignora mobile-first em persona aplicável = warning.

28. **Documentação que nomeia o módulo afetado.** Grep exaustivo:
    - `.claude/conventions/*.md` — convenções que possam mencionar o módulo
    - `.claude/procedures/*.md` — runbooks
    - `.claude/anti-patterns/*.md` — anti-patterns
    - `CLAUDE.md` (raiz) e `.claude/CLAUDE.md`
    - `specs/STATE.md` — ADs e Quick Tasks
    - `specs/archive/` — specs anteriores que possam referenciar

    Para cada match, adicionar passo a `tasks.md` (template Safety) instruindo `sdd-coder` a atualizar. Check concreto: `grep -rn -iE "<nome-antigo>|<símbolo-antigo>" .claude/ specs/STATE.md CLAUDE.md`.

29. **Compatibilidade de fixture de teste (gotcha runtime).** Se o spec adiciona service que escreve no Firestore, verificar que o padrão de teste casa com o fluxo do projeto (test de service sem emulator usando `nil` client + role stub). Este tipo de incompatibilidade não aparece em análise estática — só quando os tests rodam. Documentar o padrão escolhido no Architect.md.

30. **Mocks que viram no-op silencioso.** Em Go, se o spec migra um símbolo de uma interface, tests que mockam a interface antiga continuam compilando mas o mock nunca intercepta. Em TS, `vi.mock('$lib/x')` aponta para um path que pode ter sido movido. Spec que renomeia/move sem listar tests dependentes = warning.

31. **Smoke e2e cobre fluxo de browser com mutação.** Se a feature toca rota/form/mutação via UI, o Architect.md decidiu o smoke (aplica + escopo) e `tasks.md` tem a camada Smoke e2e? O smoke exercita o **submit real** (preenche → submete → asserta estado pós-mutação), não só guard/navegação? É idempotente (seed/cleanup da coleção no emulador via `Bearer owner`)? Smoke ausente ou só-navegação para feature com mutação = 🟡/🔴. Lembrar a coerção `<input type="number" bind:value>` → `number` no Svelte: helper com `.trim()` quebra no submit e é invisível ao svelte-check (almoco-evento 2026-05-30).

---

## Armadilhas

- **Não redesenhar.** Round 2 acha verification errors e gaps de escopo, não design alternativo. Se Round 2 propõe arquitetura diferente, push back — é trabalho do Architect num ciclo Fase 2 novo.
- **Não pular Round 2 para economizar tempo.** O ponto deste skill é que uma rodada só compartilha blind spots. Se for fazer uma só, usar `sdd-critic` direto.
- **Não aplicar correção silenciosamente.** Todo blocker/warning corrigido deve aparecer no audit trail do `CriticReview.md`.
- **Não marcar "ready" com findings abertas.** Se Round 2 acha algo que muda design (raro), chutar para `sdd-architect` em vez de marcar ready.
- **Não invocar Round 2 na mesma conversa do Round 1 sem spawnar Agent fresco.** Mesmo contexto = mesmos blind spots.
- **Não inflar findings.** Se uma rodada genuinamente não acha nada, dizer "nada encontrado". Tentação de fabricar para parecer thorough produz ruído.
- **Não auto-invocar `sdd-architect` sem confirmação.** S0 → S1 é checkpoint humano. Decisões de design pertencem ao user.
- **Não sobrescrever `CriticReview.md` no verification pass.** S2 apenda; não reescreve histórico.
- **Não tratar verification pass como harden fresco.** Se detecção S2 errar e você re-rodar Round 1 + Round 2 em spec já hardenado, queima tokens e polui audit trail.

---

## Blind spot conhecido — issues runtime-only

Ambas as rodadas verificam contra estado atual do código mas NÃO executam. Issues que só aparecem quando tests/código rodam (interação fixture-commit, container hostname mismatch, security rule que carrega no console mas falha no SDK) são invisíveis ao harden. Mitigação: itens 18, 19, 29 do checklist acima cobrem os mais comuns; para o resto, aceitar que uma rodada de fricção em runtime é inevitável e o primeiro passo do `sdd-coder` normalmente revela.

---

## Handoff

A mensagem depende do caminho:

**De S0 (auto-architect + harden):**
> **Fases 2 + 3 completas.** `sdd-architect` produziu Architect.md + tasks.md (você revisou e aprovou). Então duas rodadas harden: Round 1 achou [N]B + [N]W, Round 2 (fresh-eyes) achou [N] adicionais. Todas aplicadas. `specs/<feature>/CriticReview.md` tem o audit trail.
>
> Spec pronto. Invocar `sdd-coder` para executar `tasks.md`.

**De S1 (harden padrão):**
> **Fase 3 completa.** Round 1 achou [N] blocker(s) + [N] warning(s). Round 2 achou [N] adicionais. Todas aplicadas. `specs/<feature>/CriticReview.md` tem audit trail das duas rodadas.
>
> Spec pronto. Invocar `sdd-coder`.

**De S2 (verification pass, sem novidades):**
> **Verification pass completo.** Round 3 fresh-eyes não achou nada material. As duas rodadas anteriores permanecem autoritativas. `CriticReview.md` atualizado com timestamp.
>
> Spec continua pronto. Invocar `sdd-coder` quando quiser.

**De S2 (verification pass, com novidades):**
> **Verification pass achou [N] finding(s) nova(s).** Aplicadas a Architect.md / tasks.md. CriticReview.md tem nova seção "Round 3 (verification pass)". As três rodadas preservadas.
>
> Spec pronto (mais robusto que antes). Invocar `sdd-coder`.

**De S3 (mid-implementação — skill para):**
> **Spec mid-implementação.** `status.json` mostra [in-progress / blocked / completed_steps]. Harden é destrutivo nesse estado. Debugar o passo que falhou (usar skill `debugging`) em vez de re-hardenar.

**De S4 (sem Analyst — skill para):**
> **Fase 1 ausente.** Sem `Analyst.md` (ou diretório vazio). Problema deve ser definido com você, não por skill downstream. Invocar `sdd-analyst <feature>` primeiro.
