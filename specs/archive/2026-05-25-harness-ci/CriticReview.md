# Critic Review: harness-ci (Fase C do LLM Harness)

> Phase 3 — Plan stress-test. Approved before coding begins.

## Summary

Plano sólido e bem alinhado com a filosofia de defesa em profundidade declarada no Analyst. As decisões grandes (mise install, top-level concurrency, script range-based separado, wrapper de stdin separado, gofmt em Node) estão fundamentadas e cada uma resolve um Open Question do Analyst de forma defensável. A decomposição em 10 steps é atômica e os file-locks são respeitados.

**O que mais me preocupa (atualizado após diálogo com a Liz):** dos quatro pontos de semântica frouxa, três foram resolvidos na conversa — (2) CI deve usar `merge-base` (Liz concordou), (3) branch protection vira **assimétrica** (`main` PR-only, `dev` livre — decisão da Liz), e o sub-item de `origin/HEAD` foi rebaixado pra 🟢 após teste dela. O que **resta como bloqueador** é (4): lefthook `parallel: true` + stdin do git, sem decisão fixa — se o Coder entregar `parallel: true` e o stdin for consumido por outro command, o archive-gate sai 0 sem ter rodado (fail-open silencioso). E (1) Step 2 ainda precisa eleger UMA estratégia de range pra branch nova, agora fixada na recomendação merge-base.

Plus uma observação operacional: as entregas dependem de Liz aplicar uma procedure manual (BRANCH_PROTECTION.md, agora só pra `main`) para a "definition of harness done" fechar. Isso é correto, mas o plano não tem um teste objetivo de que a procedure funciona ponta-a-ponta antes de a spec ser arquivada.

## Findings

### Correctness

- 🟡 **Step 2 — fallback de branch nova tem duas alternativas que se contradizem.** O passo diz: "calcular `base = git merge-base local-sha origin/HEAD`; se merge-base falhar, fallback para `base = primeiro commit alcançável de local-sha` (`git rev-list --max-parents=0`). **Ou simplesmente exit 0 com warning**." São duas semânticas diferentes (verificar todo o range vs. pular silenciosamente) e o Coder vai escolher uma sem ter contexto. Para "branch nova com 50 commits acumulados", as duas alternativas levam a resultados opostos. Escolher uma e fixar.
  - 🐦 Quais cenários vão causar esses problemas? Históricos não-relacionados eu não pretendo prever. Branch longa já é mais possível; o CI faz checkout com limite de profundidade? Eu entendo a ambiguidade, mas a questão que não entendo é quando ela se torna relevante.

- 🟡 **CI archive-gate usa `pull_request.base.sha` em vez de `merge-base`.** Em Step 6: `node .claude/hooks/spec-archive-gate-range.mjs --base ${{ github.event.pull_request.base.sha }} --head ${{ github.event.pull_request.head.sha }}`. Quando o base branch (`dev` ou `main`) avança depois de o PR ter sido aberto, `git diff base..head --name-only` inclui arquivos que foram modificados NO BASE BRANCH desde a divergência, não só os do PR. Para o gate específico ("PR arquivou spec sem mexer em STATE.md"), o caso onde isso prejudica é estreito (precisa que o base branch tenha arquivado e o PR tenha modificado STATE.md, ou inverso), mas é detectável e induz "red check" enganoso. Usar `git merge-base base.sha head.sha` como `--base` é a forma canônica.
  - 🐦 De acordo.

- 🟢 ~~**`merge-base local-sha origin/HEAD`** pode falhar silenciosamente quando `origin/HEAD` não está definido.~~ **Rebaixado após teste da Liz.** `git clone` (inclusive `--branch dev`) seta `origin/HEAD` por padrão. O cenário onde falta (`git remote add` manual, sem clone) não é o fluxo deste repo. Resolução: usar `merge-base` contra `origin/HEAD`; só se o merge-base falhar de verdade (histórico desconectado, imprevisível) → exit 0 com warning. Sem fallback elaborado pra `origin/main`.
  - 🐦 Acabei de testar aqui `git clone git@github.com:jassg-to/evinha.git --branch dev` e veio com `HEAD` e `origin/HEAD` setados. Não consigo pensar em outros cenários onde isso seria diferente. Tem certeza que tem problema?
  - ✅ Você tem razão — rebaixado pra 🟢. A relevância do Step 2 é outra (ver acima): o que importa é o gate disparar no **primeiro push de branch nova**, e merge-base contra `origin/HEAD` (que você confirmou existir) cobre isso. O histórico-desconectado fica como skip aceitável.

- 🟢 **Step 5 — `gofmt -l backend/` recursão.** `gofmt -l <dir>` recurse-por-padrão. Validado contra o comportamento padrão; sem ação.

### Architecture Fit

- 🟢 **`.claude/hooks/*.mjs`** segue exatamente o padrão AD-014 e o estilo do `spec-archive-gate.mjs` da Fase B (Node ESM nativo, stderr para warnings, mensagem pt-BR de erro com instrução de fix). Coerente.

- 🟢 **Job names em `preview.yaml`** em inglês (`Archive gate`, `Backend`, `Frontend`) seguem convenção dos workflows existentes (`Build frontend (dev)`, `Deploy preview channel`). Mensagens de erro em pt-BR ficam dentro dos scripts Node — consistente com Rules & Constraints do Analyst.

- 🟢 **Lefthook root: "backend/" / "frontend/"** evita lógica de `cd` em comando — idiomático.

### Data Integrity

- N/A — esta fase não toca banco.

### Security

- 🟡 **`required_pull_request_reviews: null` na BRANCH_PROTECTION.md pode não bloquear push direto.** O Analyst diz (linha 17): "Sem branch protection, nada impede `git push origin main --force` ou merge sem checks." O objetivo da regra é "merge só via PR". Mas com `required_pull_request_reviews: null`, GitHub permite push direto à branch — os status checks só são exigidos para mergear PRs. Para forçar PR-only no GitHub, o caminho é `required_pull_request_reviews: { required_approving_review_count: 0, dismiss_stale_reviews: false, require_code_owner_reviews: false }` (objeto presente mesmo com 0 reviews) — isso ativa o "requires pull request before merging" da UI. Step 8 deveria revisitar essa config.

  Caveat: como Architect Risk 6 admite que CI pode validar pushes pra `dev`/`main` via `dev.yaml`/`prod.yaml` que já existem, e como `enforce_admins: false` é intencional pra hotfixes, talvez Liz aceite que "push direto a dev passa pelo dev.yaml de qualquer jeito". Mas o Analyst foi explícito sobre "bloquear push direto" — convém alinhar com ela antes.

  - 🐦 Sim de fato eu só tô preocupada em bloquear o `main` (produção) e prefiro deixar o `dev` mais liberado pra poder experimentar e quebrar à vontade.
  - ✅ **RESOLVIDO — proteção assimétrica.** `dev` fica **totalmente livre** (sem branch protection: push direto, force-push, deleção, sem checks obrigatórios; CI roda em PR só como visibilidade). `main` fica **PR-only**: `required_pull_request_reviews: { required_approving_review_count: 0, dismiss_stale_reviews: false, require_code_owner_reviews: false }` (ativa "requires PR before merging") + 3 required checks + `required_linear_history: true` + `allow_force_pushes: false` + `allow_deletions: false` + `enforce_admins: false` (hotfix path). Isso resolve a ambiguidade: o objeto presente (não `null`) bloqueia push direto a `main`. Ver required change #4 reescrita.

- 🟡 **Status check `Archive gate` só existe em `preview.yaml` (PR event).** Se branch protection exige `Archive gate` e Liz push diretamente para `dev`/`main`, GitHub bloqueia merge mas não bloqueia o push em si (porque o status check `Archive gate` nunca é gerado fora de PRs). Isso pode produzir uma branch protegida que aceita pushes mas trava merges futuros — confuso. Relacionado ao item acima; merece doc explícito na procedure de "por que `dev.yaml`/`prod.yaml` não duplicam `Archive gate`".

  - 🐦 Não quero ser muito rigorosa quanto aos prazos de archiving porque algumas coisas vão ficar em fase de testes por períodos prolongados. As atividades do JASSG são semanais e não vai fazer sentido aprovar/reprovar certas mudanças numa rodada só.
  - ✅ **Esclarecimento + RESOLVIDO.** O `Archive gate` não impõe prazo algum: ele é mudo até você de fato mover uma spec pra `specs/archive/`, e só então exige STATE.md no mesmo range. Specs em teste por meses nunca tocam o gate. A "confusão de branch protegida que aceita push mas trava merge" também some com a decisão: `dev` não tem proteção (push direto livre), e `main` é PR-only — então o `Archive gate` (que só existe no evento de PR) sempre roda nos PRs pra `main`, nunca fica em limbo. Você escolheu mantê-lo **obrigatório em `main`**; em `dev` não há required check nenhum.

- 🟢 **`enforce_admins: false`** é decisão consciente para hotfix path. Documentado.

### Testing

- 🟡 **`spec-archive-gate-range.mjs` não tem testes unitários planejados.** Esta é a lógica compartilhada entre lefthook E CI — bugs aqui vazam para os dois enforcement points. Tests não são exigidos pelo Analyst, mas o argumento "lógica compartilhada para não derivar" é mais forte se houver uma suite que prova a equivalência das invocações. Consistência com a Fase B (que também não testou os hooks) é argumento para deixar; baixo risco. Note, não blocker.
  - 🐦 Dá uma olhada em volta pra confirmar que os testes unitários não tão previstos pra outro script, e caso contrário, vamos acrescentar sim.

- 🟢 **Step 10 (verificação manual)** cobre os 5 cenários relevantes (archive bloqueado, gofmt bloqueado, lint bloqueado, CI archive-gate em PR, branch protection bloqueando merge). Aceitável como verificação ponta-a-ponta.

### Parallelisation Safety

- 🟢 **File locks declarados explicitamente** em Architect.md (5 arquivos, cada um com 1 step). Verificado: `preview.yaml` só em Step 6, `LOCAL_DEV.md` só em Step 7, `mise.toml` só em Step 4, `STATE.md` só em Step 9. Sem colisão.

- 🟢 **Steps 1, 3, 4 podem rodar em paralelo** — confirmado, arquivos distintos.

- 🟢 **Step 2 depende de Step 1** — modulo conceitual mesmo, scripts diferentes mas wrapper invoca o gate. Sequência obrigatória.

### Completeness

- 🔴 **Step 5 — config de stdin do lefthook está quebrada de duas formas (confirmado por pesquisa em fonte primária).** Investigado contra docs + source + PR do mantenedor do lefthook (estável atual v2.1.8):
  1. **`parallel: true` corrompe stdin.** PR #732 do mantenedor: *"with `parallel: true` the read data may be incorrect... when you use `use_stdin` for more than one command, please consider not using `parallel: true`."* O `cachedReader` que replica stdin não tem mutex; leituras concorrentes fazem race.
  2. **Falta o flag `use_stdin: true` por completo.** A doc (`use_stdin.md`) diz que git stdin só chega a um comando que seta `use_stdin: true`; sem o flag o lefthook injeta um `NullReader` (vazio). O `lefthook.yaml` planejado no Step 5 **não tem esse flag** no `archive-gate-mirror` → o script leria stdin vazia → zero refs → `exit 0`. **Fail-open mesmo em modo serial** — não só em paralelo.

  Eleva para 🔴 porque "lefthook não dispara o gate" é falha silenciosa da Fase C inteira (lefthook executa, sai 0, mas archive-gate nunca rodou de verdade) — fail-open num gate de qualidade é o pior dos mundos. A suspeita do Architect Risk 1/Step 5 estava certa, mas subestimava o problema (não é só "talvez parallel quebre"; o flag obrigatório nem está no plano). Resolução concreta na required change #1.

- 🟡 **Step 10g (status.json para "completed") é manual.** O Coder marca completed na própria execução de Step 9 (modifica STATE.md), mas `status.json` só é atualizado pela mão de Liz. Inconsistente com o padrão SDD. Coder deveria atualizar `status.json` como último passo antes de devolver.
  - 🐦 Ah vai ser só dessa vez, tudo bem.

- 🟡 **AD-019 não menciona Risk 5 (concurrency cancelando build em curso) nem Risk 6 (PR-from-fork).** Architect lista no documento "para Critic stress-testar" mas Step 9 (texto da AD-019) só promete "decisões de implementação". Esses riscos são parte das decisões de implementação — Coder precisa saber que devem entrar na AD-019.

- 🟢 **`fetch-depth: 0`** está em Step 6 para o job `archive-gate`. Sem isso, o checkout de PR vem sem histórico e `git diff base..head` falha. Crítico, e está lá.

- 🟢 **`cleanup` job permanece independente** (Step 6: "**Job `cleanup` existente**: **não** modificar"). Consistente com Delta MODIFIED. ✓

### Scope

- 🟢 **Nada além do escopo Analyst.** Os 5 arquivos a criar e 4 a modificar correspondem 1:1 ao Definition of Done.

- 🟢 **Nenhuma extensão "while we're here"** em `dev.yaml`, `prod.yaml`, `CLAUDE.md`, ou setup files — Analyst foi explícito sobre "não modificar dev/prod.yaml" e Architect respeitou.

- 🟢 **Trim de CLAUDE.md fica para Fase D** — Analyst e Architect ambos respeitam essa separação.

## Verdict

- [x] **Approved** — após revisão do Architect, todos os 6 required changes foram absorvidos cleanly. Veja "Resolution status" abaixo.
- [ ] ~~**Needs revision**~~ — superado.

## Resolution status (após revisão do Architect)

| # | Required change | Status | Onde |
|---|---|---|---|
| 1 | Lefthook stdin/parallel (🔴 blocker) | ✅ Resolvido — Opção A (`{push_files}`) adotada com justificativa sourced (PR #732). `parallel: true` mantido legitimamente; nada lê stdin do git. | Architect.md "Decisões" §`{push_files}`; tasks.md Steps 1, 2, 4 (2.1.8), 5 |
| 2 | Step 2 merge-base (branch nova) | ✅ Resolvido por design — `{push_files}` elimina o cálculo de range no wrapper. | Architect.md Risk 4 ("risco eliminado") |
| 3 | Step 6 CI merge-base | ✅ Resolvido — step prévio com `git merge-base` adicionado e justificado. | tasks.md Step 6 |
| 4 | Step 8 proteção assimétrica | ✅ Resolvido — `main` PR-only com objeto `required_pull_request_reviews` presente; `dev` explicitamente sem proteção, com `DELETE` pra qualquer proteção legada. | tasks.md Step 8 |
| 5 | Step 9 AD-019 — listar (a)–(f) | ✅ Resolvido — itens (a) concurrency, (b) fork-PR nativo, (c) assimetria, (d) débito Cloud Run, (e) débito AR, (f) ausência de testes. | tasks.md Step 9 |
| 6 | Step 10g status.json automação | 🟡 Manual mantido por decisão consciente da Liz, registrado in-line. Aceito. | tasks.md Step 10g |

### Pendências menores (não-bloqueantes)

- 🟢 **Inconsistência em Architect.md "Decisões" §merge-base** — última frase ("Mesmo princípio aplicado localmente pelo lefthook: para branch nova, `merge-base local-sha origin/HEAD`...") é vestígio do design anterior de wrapper de stdin. Com `{push_files}`, o wrapper não faz merge-base local. Step 2 do tasks.md já está correto. **Ação:** remover a frase em Architect.md.
- 🟢 **Architect Checklist diz "Risks identificados (7 itens)"** — agora há 8 (Risks 7 Cloud Run + 8 AR foram adicionados). **Ação:** atualizar pra "8 itens".

Nenhuma das duas afeta correção do Coder (que segue tasks.md). São limpeza de prosa.

## Required changes (if revision needed)

1. **Step 5 — corrigir a config de stdin do lefthook (resolvido por pesquisa; duas opções sancionadas pela doc).** Escolher uma:
   - **Opção A (recomendada): `{push_files}`.** Trocar o design do wrapper de stdin pelo template built-in do lefthook `{push_files}` (= arquivos commitados mas não pushados). O lefthook consome o stdin do git internamente e passa a lista de arquivos como argumentos pro script; o script **nunca toca stdin** → 100% parallel-safe, os 5 comandos rodam em paralelo. Encaixa porque o archive gate precisa de uma *lista de arquivos*, não dos SHAs. **Implicação:** o `lefthook-prepush-archive-gate.mjs` (Step 2) deixa de parsear stdin e passa a receber paths como argv; o core de decisão ("path em `specs/archive/` presente E `STATE.md` ausente") fica num módulo compartilhado com o gate de CI (que continua obtendo a lista via `git diff --name-only`) — preserva a invariante "lógica única, sem deriva".
   - **Opção B (mínima mudança): `use_stdin: true` + serial.** Manter o design de stdin/SHAs, mas (i) **adicionar `use_stdin: true`** no comando `archive-gate-mirror` (sem isso ele recebe stdin vazia e fail-opena) e (ii) **remover `parallel: true`** do hook inteiro (o flag é hook-wide; não dá opt-out por comando). Custa ~1-2s de wall-time.
   - **Pin de versão (Step 4):** trocar `lefthook = "1.7.22"` por `lefthook = "2.1.8"` (ou 2.1.x corrente). O mecanismo de stdin existe desde 1.6.16, mas pinar o estável atual evita surpresa.

   Atualizar Architect.md "Decisões de implementação" + Step 2 + Step 4 + Step 5 do tasks.md conforme a opção escolhida.

2. **Step 2 — eleger UMA estratégia para branch nova (remote-sha = 000...).** Decisão: usar `base = git merge-base local-sha origin/HEAD` (a Liz confirmou que `origin/HEAD` existe nos clones deste repo). Isso faz o gate disparar já no **primeiro push** de qualquer branch nova — o caso comum. Só se o merge-base falhar de verdade (histórico desconectado, imprevisível) → exit 0 com warning explicativo em stderr ("base não determinável — gate skipped"). Remover do tasks.md a alternativa solta "ou simplesmente exit 0 com warning" e a elaboração de fallback pra `origin/main`.

3. **Step 6 — usar `git merge-base` para o `--base` do gate de CI.** Substituir `${{ github.event.pull_request.base.sha }}` por um step prévio que computa `MERGE_BASE=$(git merge-base ${{ github.event.pull_request.base.sha }} ${{ github.event.pull_request.head.sha }})` e passa pra `--base ${MERGE_BASE}`. Evita falso positivo quando `dev` avança sem que o PR seja rebased.

4. **Step 8 — reescrever para proteção ASSIMÉTRICA (decisão da Liz).** O plano atual aplica config idêntica em `dev` e `main`; trocar por:
   - **`dev`: SEM branch protection.** Remover `dev` da procedure de aplicação (ou documentar explicitamente "dev é intencionalmente desprotegido — experimento livre"). Push direto, force-push, deleção permitidos; nenhum required check. CI (`preview.yaml`) ainda roda em PRs pra `dev` como visibilidade, mas não bloqueia.
   - **`main`: PR-only + checks.** `required_pull_request_reviews: { required_approving_review_count: 0, dismiss_stale_reviews: false, require_code_owner_reviews: false }` (objeto presente → bloqueia push direto), `required_status_checks.contexts: ["Archive gate", "Backend", "Frontend"]`, `required_status_checks.strict: true`, `required_linear_history: true`, `allow_force_pushes: false`, `allow_deletions: false`, `enforce_admins: false` (hotfix path), `restrictions: null`.
   - A seção de captura de nomes de status checks (PR de teste + `gh pr checks`) continua válida — mas o PR de teste deve mirar `main` (não `dev`), já que é `main` que vai exigir os contexts.

5. **Step 9 — listar explicitamente no escopo da AD-019:** (a) Risk 5 (concurrency cancela builds em curso — aceitável e desejado; `preview.yaml` não toca Cloud Run, só Firebase Hosting channel, então não há Cloud Run órfão possível), (b) Risk 6 (fork PRs — secrets ausentes, jobs gate passam mas deploy preview falha — aceitável; se um dia aparecer contribuidor externo, **ligar fork-PR approval nativo** em Settings → Actions + Environments com required reviewers — sem `pull_request_target`, sem código custom), (c) **proteção assimétrica: `main` PR-only com 3 required checks; `dev` deliberadamente desprotegido para experimentação livre** (decisão da Liz, revisão #4), (d) **débito técnico estrutural (não desta fase):** Cloud Run **não tem preview channel** equivalente ao Firebase Hosting. O `dev.yaml` sobrescreve a única revisão do serviço `evinha-api` em `evinha-dev` a cada push, então o preview channel de frontend de qualquer PR aponta pro backend dev compartilhado — não é possível testar mudanças de backend isoladas por PR. Endereçar em spec futura (ex.: deploy de revisões nomeadas com tag-based traffic routing nativo do Cloud Run, ou serviço Cloud Run efêmero por PR com cleanup no `closed`), (e) **débito menor (anotar mas sem urgência):** imagens Docker no Artifact Registry acumulam por `github.sha` sem GC — storage cresce devagar; endereçar quando incomodar. Sem (a)–(e), AD-019 fica incompleta como ledger.

6. **Step 10g — promover atualização de `status.json` para "completed" para o último passo da automação do Coder (não manual).** Inserir Step 9.5 ou estender Step 9: "Atualizar `specs/harness-ci/status.json` para `status: completed`, `current_step: 10`, `completed_steps: [1..9]`". Step 10 (verificação manual de Liz) fica de fato manual; só a marcação de "código entregue" é Coder.