# Critic Review: caixa-checkin-takeout

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica.
> Round 2 = fresh-eyes adversarial por agente independente.
>
> **Estado: as duas rodadas completas, todas as findings aplicadas.** Spec
> implementação-ready; Fase 4 (`sdd-codificador`) **em espera por decisão da dona** — ela
> priorizou a feature de importação de dados. Não despachar Coder.
>
> ⚠️ **Ler primeiro a seção "Reversão pós-harden" abaixo:** uma decisão da dona em
> 2026-09-04, posterior às duas rodadas, tornou parte das findings **sem objeto**. O audit
> trail das rodadas foi preservado como estava (é registro do que se sabia na época); as
> findings afetadas estão marcadas lá onde se aplicam.

---

## Reversão pós-harden (dona, 2026-09-04) — o rótulo da coluna não muda

**Decisão:** o cabeçalho da coluna de presença **volta ao texto original, `Chegou?`**, em
vez de virar `Chegou/Retirou?`. Reverte a parte **textual** de D2 e, com ela, a resposta
original de Q1 no `Analyst.md`.

**Leitura adotada:** "fica só *Chegou*, o texto original" foi lido como *manter o `<th>`
exatamente como está no código* — ou seja `Chegou?`, **com** interrogação. Se a intenção
era literalmente `Chegou` sem o `?`, a correção é um caractere no sítio 5 do Passo 2.
Registrado para ser trivial de corrigir, e não uma suposição silenciosa.

**O que NÃO mudou** — toda a parte funcional segue idêntica: remoção do `{#if dineIn}`, o
controle de check-in em toda linha, o `aria-label` de ordenação ampliando para
`Ordenar por chegada ou retirada`, o filtro `Não chegaram` passando a incluir take-out, e
as revisões semânticas das BRs.

### Findings das duas rodadas que a reversão tornou sem objeto

| Finding | O que era | Estado agora |
|---|---|---|
| **R1-B2** (blocker) | `docs/design.md:437` §D8 repete `Chegou? (checkbox, checked_in_at != null)` e contradiria BR-ALM-CXA-005 depois do rename | **Sem objeto.** Sem o rename, a frase permanece verdadeira palavra por palavra — a coluna segue se chamando `Chegou?` e segue sendo checkbox de `checked_in_at != null`, e ela nunca mencionou a exceção por categoria. `design.md` volta a ter **um** sítio (~238), não dois |
| **R2-W4** (warning) → **D10** | `.td-chegou` declara `width: 6rem`; `Chegou/Retirou?` mediria ~8.5rem e a coluna engordaria ~40% em silêncio | **Sem objeto.** O texto não cresce. `.td-chegou` fica `6rem`, intocado. D10 riscada no `Architect.md`, mantida como registro. Nota: a reversão resolveu R2-W4 pelo caminho que o Round 2 considerou e descartou por não ser sua alçada — encurtar o rótulo |
| **R2-N4** (note) | Comentário órfão `<!-- Chegou? — walk-in nasce presente -->` (`:1190`) dentro da faixa "não tocar" | **Sem objeto.** Só ficava órfão porque o rótulo mudava. Linha de rascunho volta a ser intocada por inteiro |
| **R2-B2** (blocker) | 9 sítios divergentes em `journeys-caixa-feijoada.yaml`, incluindo `:625-628` fora do bloco `jornadas:` | **Parcialmente sem objeto.** Sobrevivem **3 sítios semânticos** (J02 `job_to_be_done`, citação de BR-ALM-RSV-013, e J20). Os outros 6 — inclusive `:625-628` — eram consequência do rename e permanecem verdadeiros; `:625-628` fica inclusive **mais** verdadeiro (passa a valer para toda linha). Enumerados como "dispensados" no Passo 6b para o Eval não procurar edição prometida |
| **R2-W1 / R2-W2a** (warnings) | O sensor `grep -rn "Chegou?" docs/` (e sua lista de resíduos) | **Substituído.** Com o rótulo intacto, **todos** os matches viraram legítimos e o comando parou de distinguir qualquer coisa. Trocado por `grep -rni "chegada física" docs/` (deve vir vazio), que é a marca textual do significado antigo de `checked_in_at`. R2-W2b (o `--exclude='*.test.ts'` no grep de `hasDineIn`) **continua valendo integralmente** |

### Findings que a reversão NÃO afeta

**R1-B1** e **R2-B1** (os dois testes Vitest que quebram por desenho + o requisito de
fixtures locais), **R1-W1..W5**, **R2-W3**, **R2-W5**, **R2-W6** e as notes aplicadas
**R2-N1/N3/N5/N6** seguem válidas e aplicadas — todas dizem respeito a comportamento,
testes ou semântica, não ao texto do cabeçalho. **R2-W3** (os dois sítios de
`user-personas.md`) sobrevive porque ambos são de **narrativa** dine-in-only, não de rótulo.

### Impacto agregado

`tasks.md` continua com **11 passos**. O Passo 2 caiu de 7 para **5 sítios** e passou a ser
**puramente funcional — nenhum texto visível da tabela muda**. `design.md` voltou a 1 sítio;
o Passo 6b caiu de 11 para 5 sítios. As duas decisões anteriores da dona (cancelamento pós
check-in; rótulo do chip `Não chegaram`) seguem intactas e não foram reabertas.

---

---

## Escopo declarado como NÃO-REVISÁVEL nesta fase

Registrado no topo porque duas decisões da dona do produto delimitam o que o Critic pode
tocar, e um Critic que as reabrisse estaria revogando decisão de quem manda:

1. **Cancelamento pós check-in em take-out (BR-ALM-RSV-015).** Que uma encomenda registrada
   como retirada deixe de ser cancelável é efeito **derivado** da regra existente. A dona
   decidiu em 2026-09-04 mantê-lo **sem** convertê-lo em decisão de design fechada. Não é
   buraco de design; não se propõe solução; não se cobra justificativa. Ver `Architect.md`
   D8 / R7 e `Analyst.md` §Pontos em aberto. **Nenhuma finding das duas rodadas pode
   incidir aqui.**
2. **Rótulo do chip `Não chegaram`.** Era Q-A1 (default conservador pendente de gate);
   **a dona resolveu em 2026-09-04: o texto fica inalterado**, só o comportamento por trás
   muda. Deixou de ser questão aberta — Q-A1 foi reescrita como encerrada em
   `Architect.md` §Riscos, e o Passo 2 de `tasks.md` ganhou a confirmação inline.

Adicionalmente, a nomenclatura de **BR-ALM-RSV-016 / BR-ALM-CXA-004 como *desmembradas*,
não *revogadas*** (`Architect.md` D7) foi re-verificada nesta rodada contra o texto real
das BRs e está **correta**: cada uma de fato empacota duas afirmações, e só a segunda cai.
`docs/business-rules/almoco-fraterno/reservas.md:100` enuncia o contador da cozinha **e** a
inferência; `caixa.md:30` enuncia a exclusão do modo dia **e** implica ausência de check-in.
A redação prescrita nos Passos 5 e 6 preserva a primeira metade e derruba a segunda,
deixando explícito que a invisibilidade para a cozinha passa a ser **por desenho**. Nenhuma
correção necessária neste ponto.

---

## Round 1 (autocrítica) — findings

Passe adversarial com verificação linha a linha contra o código, não contra a citação do
spec. **2 blockers + 5 warnings + 3 notes. Todos aplicados.**

### Round 1 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-B1 | **Um segundo teste Vitest quebra por desenho e não estava previsto.** `Architect.md` §R2 e `tasks.md` Passo 3 nomeavam só `caixaTable.test.ts:204`. Mas `:209` (`"nao-chegaram" → inclui dine-in sem check-in (devendo e doação)`) trava `expect(r).toHaveLength(3)`, e a fixture `soTakeout` (`r4`, `checkedInAt: null`) passa a entrar no filtro → 4. O Coder que seguisse `tasks.md` ao pé da letra consertaria um teste, rodaria `just test-web`, veria um segundo vermelho não documentado e cairia exatamente na dúvida "reverter o Passo 1?" que R2 existe para prevenir | `Architect.md` §Arquivos a modificar → Testes; `Architect.md` §Riscos R2 (reescrito para "dois testes", com o sinal de que um **terceiro** vermelho significa desvio); `tasks.md` Passo 3 (enumera os dois casos, a contagem 3→4 e o comentário inline que lista `r1/r3/r5`) |
| R1-B2 ⚠️**SEM OBJETO** | _(a reversão de 2026-09-04 anulou esta finding — ver topo. Linha preservada como registro; **não agir sobre ela**: `design.md:437` fica intocado.)_ **`docs/design.md` tem um SEGUNDO sítio contraditório, fora do plano.** O Passo 7 mirava só a linha ~238 (visão da cozinha). A linha ~437, §D8 "Visão do caixa é uma tabela densa", diz `**Colunas visíveis por linha (tabela desktop)**: nome · Chegou? (checkbox, checked_in_at != null) · …` — literalmente a mesma afirmação que BR-ALM-CXA-005 está sendo revisada para corrigir. Sem essa edição a feature termina com `design.md` contradizendo a BR canônica, e o item "Documentação canônica sincronizada" do checklist do Architect seria falso | `Architect.md` §Arquivos a modificar → Documentação canônica (linha `design.md` reescrita para dois sítios); `Architect.md` §Checklist (4 arquivos → 6); `tasks.md` Passo 7 (dividido em (a) ~238 e (b) ~437, com *Done* cobrindo os dois) |

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-W1 | **`docs/journeys-caixa-feijoada.yaml` cita o texto das BRs revisadas e ficaria divergindo da fonte.** J02 (`Registrar check-in`, ~51) tem `job_to_be_done` "chegada física" e cita `BR-ALM-RSV-013 — … timestamp de chegada física` + `BR-ALM-CXA-005 — tabela exibe checkbox Chegou?`, ambas com `arquivo_origem` apontando para os arquivos dos Passos 5 e 6. J03 (~76) idem. J20 (~449) é mais sutil: suas `pos_condicoes` já dizem "somente reservas com `checked_in_at = null`", o que **hoje está errado** (o filtro exclui só-take-out) e passa a ficar certo com a feature — falta só a citação de CXA-006 refletir "dine-in ou take-out" | `tasks.md` **Passo 6b** (novo); `Architect.md` §Arquivos a modificar (linha nova) |
| R1-W2 | **`docs/user-personas.md:146` usa o rótulo antigo.** "Fluxo típico" da persona Caixa: `2. Convidado chega → busca pelo nome → marca "Chegou?"`. `CLAUDE.md` lista `docs/user-personas.md` entre os buckets canônicos, então a divergência conta. Persona não muda — ganha um gesto (retirada no balcão) | `tasks.md` Passo 6b; `Architect.md` §Arquivos a modificar (linha nova) |
| R1-W3 | **`Delta.md` contradiz D4 e ficava de pé.** `Architect.md` R6 reconhece a divergência sobre a "linha de walk-in" mas a resolve só do lado do Architect. O `Delta.md` §MODIFICADO continuava afirmando que a célula do rascunho "exibe o mesmo controle acionável das demais linhas" — item que a implementação (corretamente) não vai satisfazer, e que o `sdd-avaliador` da Fase 5 leria como entregável faltando | `Delta.md` §MODIFICADO — nota inline distinguindo as duas "linhas de walk-in": a reserva já criada (ganha o controle de graça) e a linha permanente de rascunho (sem `id`, sem `checkedInAt`, nada para `onCheckIn(r)` alternar; fica intocada) |
| R1-W4 | **`clearAllEventos` não é importável.** `Architect.md` §Smoke e `tasks.md` Passo 4 citam `clearAllEventos()` lado a lado com `seedPessoa`, que **é** exportado de `global-setup.ts:232`. `clearAllEventos` não é: é helper **local, copiado em cada arquivo e2e** — **oito** cópias, zero exports _(contagem corrigida pelo Round 2, R2-N1; o Round 1 disse cinco por `grep` truncado)_. Um `import { clearAllEventos } from "./global-setup.ts"` não compila | `Architect.md` §Smoke → "Mecânica verificada"; `tasks.md` Passo 4 (manda copiar de `caixa-tabela.test.ts:128`) |
| R1-W5 | **Happy-path 3 exige mudar o shape do seed, e isso não estava dito.** O `seedReserva` de `caixa-tabela.test.ts:76` grava `checkedInAt: { nullValue: null }` **fixo**. Semear o estado da divisão pelo caixa exige `{ timestampValue: <ISO> }` — parametrizar o helper. Sem a instrução, o caminho fácil é criar a reserva e chamar `POST /checkin`, o que **anularia o teste**: o ponto é provar que um `checkedInAt` já persistido aparece na tela (D5), não que o endpoint funciona | `Architect.md` §Smoke → "Mecânica verificada"; `tasks.md` Passo 4 |

### Round 1 Notes (aplicadas)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-N1 | Q-A1 estava redigida como pendência de gate; a dona já resolveu (chip inalterado). Deixá-la aberta faria o gate manual reabrir questão fechada | `Architect.md` D3 (parágrafo "Atualização") e §Riscos Q-A1 (reescrita como ENCERRADA); `tasks.md` Passo 2 |
| R1-N2 | `docs/ux/audit-findings.md:287` e `docs/journeys-recepcao-af.yaml:76` também citam "Chegou?"/os chips, mas o primeiro é registro **datado** de auditoria de UX (não se reescreve histórico) e o segundo é da **Recepção**, outro módulo. Sem uma exclusão explícita, o Eval da Fase 5 os trataria como docs esquecidos | `tasks.md` Passo 6b — bloco "Fora de escopo, deliberadamente" |
| R1-N3 | O fechamento não tinha sensor documental — `just web` / `just test-web` / `just e2e-ci` não detectam doc divergente | `tasks.md` Passo 9 — `grep -rn "Chegou?" docs/` e `grep -rn "hasDineIn" frontend/src` (o segundo pega o import órfão de R3 direto) |

### Suposições do spec que VERIFIQUEI serem verdadeiras

O `Architect.md` afirma ter verificado no código em vez de aceitar por citação. Re-conferido
de forma independente — **todas confirmadas**:

- **Backend sem gate de categoria.** `SetCheckin` (`backend/internal/almoco/reserva_service.go:615-660`):
  `requireAlmoco(pr.Roles)` → `RunTransaction` → `getEventoInTx` → `checkEditWindow` →
  `tx.Get(reservaRef)` → `ResolveChainSoft` → `r.CheckedInAt = &now` → `tx.Set(reservaData(r))`
  + audit no mesmo escopo. **Zero leitura de `r.Items`, zero inspeção de `categoria`.** A
  premissa central da feature (zero backend) se sustenta. AD-002 e AD-047 intactos.
- **Os cinco sítios do Passo 2 então conhecidos existem nas linhas declaradas** em
  `caixa/+page.svelte` (o Round 2 acrescentaria dois — o `width` de `.td-chegou` e o
  comentário da linha de rascunho):
  import de `hasDineIn` (24), `{@const dineIn = hasDineIn(r)}` (923), `aria-label="Ordenar
  por chegada"` (892), texto `Chegou?` (894), ramo `{#if dineIn} … {:else} <span
  class="takeout-dash" title="Só takeout">—</span> {/if}` (960-984).
- **D9 correto.** `.takeout-dash` tem exatamente **dois** call sites: a célula `td-chegou`
  (983, que some) e a célula `td-metodos` da linha de rascunho de walk-in (1222, que fica).
  Regra CSS em 1529. Apagá-la quebraria a segunda célula.
- **D1 correto.** Depois da mudança o único consumidor de `hasDineIn` é
  `cozinhaPreparo.ts:86` (`naoChegaramPorTipo`).
- **D6 correto.** `sortRows` caso `"chegou"` (`caixaTable.ts:120-126`) compara
  `checkedInAt !== null` sobre todas as linhas — nunca excluiu take-out.
- **D4 correto.** A linha permanente `<tr class="tr tr-walkin">` (1178) tem `.walkin-presente`
  (1190-1194) sem `id`, sem `checkedInAt` e sem reserva: não há alvo para `onCheckIn(r)`.
- **Sensor de R1 existe.** `cozinhaPreparo.test.ts:111` e `:118` (`exclui reservas
  só-takeout`) continuam verdadeiros depois da feature — o Passo 3b é sensor válido de Q3.
- **R5 correto.** `frontend/vite.config.ts` fixa `thresholds.lines: 70` sobre
  `include: ["src/lib/**"]`.
- **AD-050 é o próximo id livre** (`specs/STATE.md:8`). `specs/ROADMAP.md` grepado por
  `takeout` / `check-in`: nenhuma entrada correspondente, nada a mover de lá no Passo 8.

### Riscos investigados no Round 1 e DESCARTADOS

- **Corrida entre arquivos e2e.** Acrescentar um sexto arquivo que roda `clearAllEventos`
  (varre a coleção `eventos` inteira) parecia ameaçar `caixa-tabela` / `caixa-split` /
  `folha-takeout` / `caixa-produtos-inline` / `cozinha-produtos`, que fazem o mesmo.
  `frontend/playwright.config.ts` fixa `workers: 1` e `fullyParallel: false` — execução
  serial, sem sobreposição. **Sem risco.**
- **Strict mode nos e2e existentes.** `caixa.test.ts:242` e `:260` fazem
  `expect(page.getByRole("button", { name: "Desfazer check-in" })).toBeVisible()` **sem
  escopo de linha**; um locator ambíguo estoura strict mode (L-014). O risco seria a feature
  fazer nascer um botão onde antes havia `—`. Conferido arquivo a arquivo: de todos os e2e
  que navegam para `/almoco/caixa` (`caixa`, `caixa-tabela`, `caixa-split`,
  `caixa-produtos-inline`, `divisao`), **todos** semeiam exclusivamente `categoria: "adulto"`
  — já renderizavam botão e a contagem por página não muda. O único que semeia take-out
  (`folha-takeout.test.ts`, `categoria: "pote"`) navega só para `/almoco/folha-takeout`, que
  a feature não toca. Somado a D4, o *Done* do Passo 4 se sustenta. Registrado em
  `Architect.md` §Riscos investigados e descartados.
- **`.claude/conventions/`, `.claude/procedures/`, `.claude/anti-patterns/`.** Grepados por
  `caixa` / `takeout` / `check-in`. Os matches (`frontend-svelte.md:40-41` sobre route
  groups da folha-takeout; `firebase.md:31,62,88` sobre a regra de leitura de
  `eventos/{id}/reservas` e o `toIso`; `anti-patterns/css-theming.md:37` sobre
  `FundoCaixaPanel`) descrevem mecânica que esta feature **não toca**. Nenhum passo de
  atualização de convenção é necessário.

### Riscos residuais do Round 1 (não verificáveis offline)

- Nenhum dos dois blockers e nenhum dos warnings é runtime-only — todos foram fechados por
  leitura de código. O blind spot conhecido do harden (§ da skill) permanece: nem esta
  rodada nem a próxima **executam** nada. A primeira execução real de `just test-web` entre
  os Passos 1 e 3 é o momento em que R2 se confirma como dois vermelhos, e não três.

---

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco, executado por agente independente
(despachado pelo operador). Leitura dos 5 documentos do spec **sem** o contexto do Round 1,
seguida de verificação linha a linha contra o código real. Achou **2 blockers, 6 warnings e
8 notes** que o Round 1 perdeu. **Todos os blockers e warnings aplicados; das notes,
5 aplicadas e 3 registradas sem ação.**

Antes de aplicar, cada afirmação do Round 2 foi re-verificada contra o código nesta sessão —
inclusive as que contradiziam o Round 1. **Nenhuma se mostrou falsa.**

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-B1 | **As fixtures novas do Passo 3 quebram ~9 asserções se forem para os arrays compartilhados — e nesse caminho o `toHaveLength(4)` prescrito pelo próprio Round 1 fica errado.** O Passo 3 mandava acrescentar três casos sem dizer **onde** as fixtures vivem. Os dois `describe` de `caixaTable.test.ts` têm `const linhas` compartilhados cujo tamanho está cravado nas asserções: `filterByStatus` (~178-186, 5 elementos) → `toHaveLength(5)`/`(2)`/`(3)`; `sortRows` (~222-237, 4 elementos) → três `toEqual([4 ids])`, dois blocos indexando `r[0..3]`, dois fatiando `slice(0,2)`/`slice(2)`. Anexar ao array existente derruba os seis testes de `sortRows` — que esta feature **não toca** — e faz a contagem virar 5, não 4. Isso desmontaria justamente o que R1-B1 protegia, e a regra "um terceiro vermelho = desvio" mandaria o Coder parar diante de ~9 vermelhos e concluir erradamente que precisa reverter o Passo 1 | `tasks.md` Passo 3 — bloco 🔴 novo, exigindo fixtures em array **local ao `it`** e os `const linhas` compartilhados byte a byte iguais, com a condicional explícita de que só assim `3 → 4` é o valor certo; `Architect.md` §Riscos R2 reescrito com a mesma qualificação **mais** tabela de diagnóstico por `describe` (ver R2-W5) |
| R2-B2 ⚠️**PARCIALMENTE SEM OBJETO** | _(a reversão de 2026-09-04 dispensou 6 dos 9 sítios — sobrevivem os 3 semânticos; ver topo e Passo 6b.)_ **O Passo 6b cobria 3 de 9 sítios divergentes em `docs/journeys-caixa-feijoada.yaml`, e o mais grave estava fora de qualquer jornada.** Ficavam de fora: `:58` (`pos_condicoes` "checkbox Chegou? marcado"), `:67`, `:70`, `:87` (coberto só por um "idem" solto), `:451` (vocabulário dine-in-only de J20, onde o plano mandava ajustar apenas a citação) e — crucialmente — **`:625-628`**, no bloco `features_necessarias_consolidadas`, **fora do bloco `jornadas:`**: `Checkbox Chegou? por linha da tabela que preenche/limpa checked_in_at`. É a **mesma afirmação literal** que o Round 1 escalou a blocker ao encontrá-la em `design.md:437`. O arquivo terminaria auto-contraditório, e o `Done` do passo não pegaria (ver R2-W1) | `tasks.md` Passo 6b — os nove sítios enumerados um a um, com o `(9)` marcado 🔴 e a advertência de que um `grep` restrito a `jornadas:` não o encontra |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-W1 ⚠️**SUBSTITUÍDA** | _(o sensor inteiro foi trocado na reversão de 2026-09-04 — ver topo. A crítica era correta; o comando que ela consertava deixou de existir.)_ `Done` do Passo 6b usava `grep -n "Chegou?" docs/` — **sem `-r`**, GNU grep sai com "Is a directory" e código 2. O sensor nunca rodaria | `tasks.md` Passo 6b → `grep -rn` |
| R2-W2 ⚠️**(a) SUBSTITUÍDA, (b) VÁLIDA** | _(a reversão de 2026-09-04 trocou o sensor de `Chegou?` por `chegada física`, anulando a parte (a); a parte (b) — o `--exclude='*.test.ts'` — continua integralmente em vigor.)_ **Os dois sensores do Passo 9 estavam quebrados.** (a) A lista de "resíduos legítimos" (`audit-findings.md`, `journeys-recepcao-af.yaml`) está errada: **nenhum dos dois casa a string `Chegou?`** — o primeiro tem `Não chegaram`, o segundo `botão Chegou` sem `?`. Com a lista errada, o Coder veria `journeys-caixa-feijoada.yaml:627` (R2-B2) e concluiria que "sempre esteve lá". A lista de resíduos esperados é **vazia**. (b) `grep -rn "hasDineIn" frontend/src` "deve retornar apenas `caixaTable.ts` e `cozinhaPreparo.ts`" é falso por construção — retorna também `caixaTable.test.ts` (8×) e `cozinhaPreparo.test.ts` (2×), que os Passos 3 e 3b mandam preservar; o sensor acusaria falha sobre código correto | `tasks.md` Passo 9 — resíduos esperados declarados **vazios**; segundo grep ganhou `--include='*.ts' --exclude='*.test.ts'` com a razão inline |
| R2-W3 | `docs/user-personas.md:133` (`Registrar check-in de convidados à medida que chegam`) é uma **segunda** ocorrência de vocabulário dine-in-only no mesmo bloco da persona Caixa; o plano só nomeava `:146` | `tasks.md` Passo 6b — persona passa a ter dois sítios explícitos |
| R2-W4 ⚠️**SEM OBJETO** | _(a reversão de 2026-09-04 anulou esta finding — ver topo. Linha preservada como registro do que se sabia no Round 2; **não agir sobre ela**.)_ **A coluna engorda ~40% em silêncio.** `.td-chegou` declara `width: 6rem` (`:1501-1503`) e o `<th>` é `white-space: nowrap` (`:1439`); `Chegou/Retirou?` + `sort-icon` + padding mede ~8.5rem. Com `table-layout: auto` nada quebra — a largura declarada simplesmente vira ficção, numa tela cuja justificativa de design é **densidade** (`design.md:431-435`) | **`Architect.md` D10 (nova decisão)**: `6rem → 8.5rem`, no mesmo Passo 2 (file lock íntegro). Preferido a aceitar o crescimento silencioso (custa uma linha, mantém o CSS honesto) e a encurtar o rótulo (`Chegou/Retirou?` foi decidido pela dona em Q1 — não é do Architect reabrir). Sítio 6 do Passo 2 |
| R2-W5 | A regra "3º vermelho = desvio do plano" (`Architect.md` R2) precisava ser reescrita **junto** com a correção de R2-B1, senão manda o Coder parar num cenário que o plano corrigido ainda poderia produzir | `Architect.md` §Riscos R2 — diagnóstico por `describe`: dois vermelhos em `filterByStatus` = esperado; vermelho em `sortRows`/`hasDineIn` = fixture no array compartilhado; vermelho em `cozinhaPreparo.test.ts` = vazamento para a cozinha (único caso de parar e investigar) |
| R2-W6 | Passo 4 não declarava isolamento entre os happy-paths: HP1 **muta** estado persistido sobre a linha só-take-out e HP2 **lê** estado equivalente pelo filtro. Passaria hoje por ordem determinística (`workers: 1`), quebrando em silêncio quando a ordem mudar | `tasks.md` Passo 4 — uma reserva distinta por happy-path, ids e nomes próprios (o escopo de linha é por `hasText: <nome>`, R4) |

### Round 2 Notes aplicadas

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-N1 | A contagem de cópias de `clearAllEventos` estava errada: **oito**, não cinco (faltavam `divisao.test.ts:160`, `fundo-caixa.test.ts:148`, `caixa.test.ts:142`). O Round 1 errou porque seu `grep` de verificação saiu truncado por um `head -20` — a instrução em si (copiar, nunca importar) estava correta | `Architect.md` §Smoke; corrigido também em R1-W4 desta review |
| R2-N3 | `docs/journeys-cozinha-feijoada.yaml:45` cita `BR-ALM-CXA-004 (revisada 2026-06-10)` e **continua correto após a revisão do Passo 6** — a metade que cita é justamente a que permanece. Sem a menção explícita, o Eval da Fase 5 o leria como doc esquecido | `tasks.md` Passo 6b — bloco "Fora de escopo, deliberadamente" |
| R2-N4 ⚠️**SEM OBJETO** | _(anulada pela reversão de 2026-09-04 — ver topo; a linha de rascunho volta a ser intocada por inteiro.)_ Comentário órfão `<!-- Chegou? — walk-in nasce presente -->` (`+page.svelte:1190`), **dentro** da faixa que o Passo 2 manda não tocar | `tasks.md` Passo 2 — sítio 7, com a ressalva de que só o comentário muda (o `✓` e o `<td>` ficam, D4); a lista "não tocar" foi reconciliada para não se contradizer |
| R2-N5 | `Delta.md` lista BR-ALM-CXA-006 em MODIFICADO, mas o texto real da regra (`caixa.md:43`) **nunca enunciou** a exclusão do take-out — só lista os chips. A edição do Passo 6 é aditiva/esclarecedora, não corretiva | `Delta.md` — nota de precisão sob o item; o item permanece em MODIFICADO porque o **comportamento** muda |
| R2-N6 | `cozinhaPreparo.ts:86` é parcialmente redundante com `:88` — o tipo de higiene que um Coder atento remove de passagem, o que seria exatamente o vazamento para a cozinha que R1 monitora | `tasks.md` Passo 3b — instrução explícita de não mexer |

### Round 2 Notes reconhecidas e NÃO aplicadas

- **R2-N2** — a auditoria de strict mode do Round 1 examinou 5 dos 9 arquivos e2e que navegam
  para `/almoco/caixa`; o Round 2 verificou os 4 restantes de forma independente e **a
  conclusão do Round 1 se sustenta** (nenhum semeia take-out numa página do caixa). Só a
  enumeração era parcial. Não corrigida por não alterar nenhuma instrução ao Coder.
- **R2-N7** — nomenclatura "desmembradas" vs "revogadas" re-verificada de forma
  independente pelo Round 2: **correta**. Nada a fazer (é a terceira verificação
  concordante do ponto, contando a do operador).
- **R2-N8** — sem subagentes criados pelo Round 2, sem necessidade de fan-out. Registro
  de processo, sem ação.

### Round 2 sobrescreveu Round 1

Um caso, e é **refinamento, não reversão**:

- **R1-B1 vs R2-B1.** O Round 1 estabeleceu que `caixaTable.test.ts:209` passa de
  `toHaveLength(3)` para `4` — correção real e necessária, que continua valendo. O Round 2
  mostrou que ela é **condicional**: só é 4 se as fixtures novas ficarem locais ao `it`. Se
  forem para o `const linhas` compartilhado, o valor certo seria 5 e mais seis testes de
  `sortRows` cairiam junto. **Estado final:** a correção do Round 1 permanece aplicada, com
  a condição que a torna verdadeira agora escrita ao lado dela, tanto em `tasks.md` Passo 3
  quanto em `Architect.md` R2. Nada do Round 1 foi desfeito.

### Round 2 — riscos residuais (não verificáveis offline)

- O blind spot estrutural do harden persiste e vale registrar: **nenhuma das duas rodadas
  executa código.** Os pontos que só a execução resolve são (a) a contagem exata de
  vermelhos entre os Passos 1 e 3 — agora com tabela de diagnóstico para não virar decisão
  no escuro; (b) a largura real da coluna após D10, que só o browser confirma; (c) o
  comportamento do `onSnapshot` sob os três happy-paths do e2e novo.
- `just e2e-ci` roda a suíte inteira num emulador compartilhado. A ausência de corrida foi
  provada por configuração (`workers: 1`, `fullyParallel: false`), não por execução.

---

## Veredito

**Aprovado.** Duas rodadas, 4 blockers e 11 warnings no total, todos aplicados. O spec
saiu de 10 para **11 passos**; o Passo 2 saiu de 5 para 7 sítios; a documentação canônica
saiu de 4 para 6 arquivos e de ~6 para ~17 sítios enumerados. As duas decisões da dona
(cancelamento pós check-in; rótulo do chip) foram preservadas intactas pelas duas rodadas,
e a nomenclatura "desmembradas, não revogadas" foi verificada três vezes de forma
independente e está correta.

**Fase 4 não foi iniciada** — gate manual da dona.
