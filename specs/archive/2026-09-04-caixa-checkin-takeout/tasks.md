# Tasks: caixa-checkin-takeout

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências, paralelização e o **porquê** de cada decisão em `Architect.md`.
>
> **Sem camada de Firestore, backend ou config** — `SetCheckin`/`UnsetCheckin` já aceitam
> qualquer reserva sem gate de categoria (verificado; `Architect.md` §Abordagem).

---

### Camada: Frontend (helpers puros)

- [x] **Passo 1 — `frontend/src/lib/caixaTable.ts`: o filtro para de excluir take-out.**
  - Em `filterByStatus`, caso `"nao-chegaram"`: `rows.filter((r) => r.checkedInAt === null && hasDineIn(r))` → `rows.filter((r) => r.checkedInAt === null)`.
  - Atualizar o JSDoc de `filterByStatus` — hoje documenta a exclusão (`"nao-chegaram"→ checkedInAt == null E tem ao menos um item dine-in (exclui reservas só-takeout — RSV-016/CXA-004)`).
  - Atualizar o JSDoc de `hasDineIn` (D1): a função **fica**, mas deixa de ter relação com o caixa. Novo comentário deve dizer que é o predicado do contador da **cozinha** (`cozinhaPreparo.ts`, único consumidor), citar BR-ALM-RSV-016 na versão revisada, e avisar explicitamente para **não** re-ligá-la ao filtro do caixa (revertido em 2026-09-04).
  - **Não** remover `hasDineIn` nem sua exportação.
  - *Done:* `filterByStatus(rows, "nao-chegaram")` devolve toda linha com `checkedInAt === null`, independente de categoria.

### Camada: Frontend (rota do caixa)

- [x] **Passo 2 — `frontend/src/routes/(app)/almoco/caixa/+page.svelte`: o controle deixa de ser condicional.** **Cinco** sítios no mesmo arquivo (por isso um único passo — file lock, `Architect.md` §Paralelização). Eram cinco, subiram a sete no Round 2 do harden e voltaram a cinco com a reversão do rótulo em 2026-09-04 — **a mudança aqui é puramente funcional, nenhum texto visível da tabela muda**:
  1. Bloco de import de `$lib/caixaTable` (~linha 24): remover `hasDineIn` — **import órfão quebra `lint`/`check`** (R3).
  2. `{@const dineIn = hasDineIn(r)}` (~923): remover.
  3. Célula `td-chegou` (~958-985): remover o `{#if dineIn} … {:else} <span class="takeout-dash" title="Só takeout">—</span> {/if}`, deixando o `<button class="checkin-btn">` renderizado incondicionalmente. Todo o conteúdo do `<button>` (classes, `disabled={emAndamento.has(r.id)}`, `onclick`, `aria-label`, `aria-pressed`, ícones `check_circle`/`radio_button_unchecked`) fica **byte a byte igual**.
  4. Comentário `<!-- Chegou? — checkbox para dine-in, traço para só-takeout (RSV-016) -->` (~958): reescrever para o comportamento novo (controle em toda reserva; `checked_in_at` = chegada ou retirada; citar a reversão de 2026-09-04).
  5. Cabeçalho da coluna (~892): **só** o `aria-label` do botão de ordenação — `aria-label="Ordenar por chegada"` → **`aria-label="Ordenar por chegada ou retirada"`**. O `aria-label` descreve o **critério de ordenação**, que de fato se amplia. 🔄 **O texto visível `Chegou?` (~894) NÃO muda** — a dona reverteu o rename em 2026-09-04 (D2). Deixar o `<th>` byte a byte igual.
  - **Não tocar** (decisões explícitas — `Architect.md` D2/D3/D4/D9): `FILTROS_STATUS` e o rótulo `Não chegaram` (~766) — **confirmado pela dona em 2026-09-04, não é mais questão aberta** (Q-A1 encerrada): só o comportamento por trás do chip muda; os `aria-label` `Registrar check-in`/`Desfazer check-in` (são seletores de e2e existentes); **o texto `Chegou?` do `<th>` (~894) — revertido pela dona, D2**; **o `width: 6rem` de `.td-chegou` (~1501) — D10 ficou sem objeto quando o rótulo parou de crescer**; a linha `<tr class="tr tr-walkin">` de rascunho por inteiro, comentário incluído (~1190-1195) — sem o rename, o comentário `<!-- Chegou? — walk-in nasce presente -->` deixou de estar órfão; a regra CSS `.takeout-dash` (~1529 — ainda usada pela célula de métodos do rascunho, ~1222); `type Coluna = "chegou"` e as classes `th-chegou`/`td-chegou`.
  - *Done:* nenhuma linha da tabela renderiza `—` na coluna de presença; **`git diff` do arquivo não contém nenhuma mudança de texto visível** (só o `aria-label` de ordenação, o comentário da célula e as três remoções); `npm run lint && npm run check && npm run build` limpos.

### Camada: Frontend tests

- [x] **Passo 3 — `frontend/src/lib/caixaTable.test.ts`: pinar o comportamento novo.** (depende do Passo 1)
  - **Dois** casos existentes falham por desenho (R2 — verificado no arquivo durante o harden; o plano original só previa um):
    1. `it("nao-chegaram → exclui só-takeout (RSV-016)")` (~204) — afirma o comportamento revertido. Vira `inclui só-takeout sem check-in`, com a reserva só-take-out do fixture (`soTakeout`, id `r4`) presente no resultado.
    2. `it("nao-chegaram → inclui dine-in sem check-in (devendo e doação)")` (~209) — trava a contagem em `expect(r).toHaveLength(3)`, que passa a ser **4** porque `soTakeout` (`r4`, `checkedInAt: null`) entra no filtro. Atualizar a contagem, o `arrayContaining` e o comentário inline que hoje enumera só `r1/r3/r5`.
  - 🔴 **ONDE as fixtures novas vivem — ler antes de acrescentar qualquer caso** (R2-B1). Os dois `describe` deste arquivo têm um `const linhas` **compartilhado** cujo tamanho está cravado em asserções: `describe("filterByStatus")` (~178-186, 5 elementos) alimenta `toHaveLength(5)` (~184), `toHaveLength(2)` (~195) e `toHaveLength(3)` (~215); `describe("sortRows")` (~222-237, 4 elementos) alimenta três `toEqual([<4 ids>])` (~241/246/251), dois blocos que indexam `r[0..3]` (~257-260, ~266-269) e dois que fatiam `slice(0,2)`/`slice(2)` (~283-284, ~297-298).
    **Anexar as fixtures novas a esses arrays quebra ~9 asserções** — `"todos"` viraria 7, `"nao-pagos"` 3 ou 4, os seis testes de `sortRows` todos, e o `toHaveLength(4)` prescrito acima viraria 5, ou seja o próprio número deste plano ficaria errado. O Coder veria uma cascata de vermelhos e concluiria (erradamente) que precisa reverter o Passo 1 — exatamente o desfecho que R2 existe para prevenir.
    **Portanto:** os dois `const linhas` compartilhados ficam **byte a byte iguais**; cada caso novo declara suas fixtures em array **local ao próprio `it`** (ou num `describe` próprio). Só sob essa condição o `toHaveLength(3) → 4` do item anterior é o valor certo.
  - Acrescentar (fixtures locais): take-out **com** `checkedInAt` não-nulo continua **fora** do filtro (prova que o critério passou a ser só o check-in, não "tudo").
  - Acrescentar (fixtures locais): reserva sem itens (`items: []`) **entra** no filtro — edge case do `Analyst.md` (hoje `hasDineIn([]) === false` a excluía silenciosamente).
  - Acrescentar (fixtures locais) regressão de `sortRows` (D6): linha só-take-out com `checkedInAt` ordena junto das dine-in na coluna `"chegou"`, sem tratamento especial.
  - **Não tocar** o `describe("hasDineIn")` (~36-79): a função não mudou e seus 5 casos continuam corretos.
  - *Done:* `just test-web` verde; coverage de `src/lib` ≥ 70.

- [x] **Passo 3b — verificar (sem editar) `frontend/src/lib/cozinhaPreparo.test.ts`.** Sensor de Q3/R1: os casos `exclui reservas só-takeout (hasDineIn false)` (~111) e `exclui reservas só-takeout-completo` (~118) **devem continuar verdes sem nenhuma edição**. Se algum ficar vermelho, a mudança vazou para a cozinha — parar e investigar, não ajustar o teste.
  - **Não "simplificar" `cozinhaPreparo.ts` de passagem** (R2-N6): o `if (!hasDineIn(r)) continue` da linha ~86 é parcialmente redundante com o filtro da linha ~88, e é o tipo de coisa que um Coder atento remove por higiene. Nenhum passo desta feature toca esse arquivo, o código está correto como está, e mexer nele é justamente o vazamento para a cozinha que R1 monitora. Deixar quieto.
  - *Done:* ambos passam, arquivo não modificado (`git diff --stat frontend/src/lib/cozinhaPreparo.ts` vazio).

### Camada: Smoke e2e (Playwright)

- [x] **Passo 4 — `frontend/e2e/caixa-checkin-takeout.test.ts` (novo).** (depende dos Passos 1 e 2)
  - Padrão-base: `frontend/e2e/caixa-tabela.test.ts` — fixture `authedPage`, `test.use({ role: "almoco" })`, seed/limpeza REST com `Authorization: Bearer owner`, `clearAllEventos()` no `beforeAll` (L-003), limpeza no `afterAll`. Ids próprios prefixados `e2e-caixa-checkin-takeout-*`.
  - **`clearAllEventos` é helper local, não importável** (verificado no harden): copiar a função de `caixa-tabela.test.ts:128` para o arquivo novo. Só `seedPessoa` vem de `./global-setup.ts`. Um `import { clearAllEventos } from "./global-setup.ts"` **não compila** — há **oito** cópias locais dessa função no diretório e zero exports.
  - `seedPessoa` antes de cada reserva (AD-046 — vínculo obrigatório; sem ele a linha nasce com identidade placeholder e o filtro por nome não acha).
  - O `seedReserva` copiado de `caixa-tabela.test.ts:76` grava `checkedInAt: { nullValue: null }` **fixo** — parametrizar `checkedInAt` (aceitar `{ timestampValue: <ISO> }`) para o happy-path 3. **Não** substituir por "criar a reserva e chamar `POST /checkin`": o teste precisa provar que um `checkedInAt` **já persistido** aparece na tela, que é o cenário da divisão pelo caixa (D5); via endpoint testaria outro caminho.
  - Aguardar a linha semeada ficar visível (snapshot vivo) **antes** de clicar ou mutar (nota de idempotência W4).
  - Escopar sempre por `getByRole("row").filter({ hasText: <nome> })` (R4 — a linha permanente de walk-in e outras reservas casam os mesmos `aria-label`).
  - **Uma reserva distinta por happy-path** (R2-W6): o HP1 **muta** estado persistido (check-in → desfazer) sobre a linha só-take-out, e o HP2 **lê** estado equivalente pelo filtro. Compartilhar a mesma reserva entre eles cria acoplamento por ordem de execução — que hoje passaria por acidente (`workers: 1`, ordem determinística), e quebraria em silêncio no dia em que a ordem mudar. Semear ids próprios por happy-path (`…-hp1`, `…-hp2-dinein`, `…-hp2-takeout`, `…-hp3`) e nomes distintos, já que o escopo de linha é por `hasText: <nome>` (R4).
  - **Happy-path 1 — check-in e desfazer em reserva 100% take-out:** semear reserva com `items: [{ type: "vegana", categoria: "pote", quantidade: 1, notes: "" }]` e `checkedInAt: null`. Afirmar que a linha **não** exibe `—`; clicar `Registrar check-in`; esperar `Desfazer check-in`; clicar; esperar `Registrar check-in` de volta.
  - **Happy-path 2 — filtro inclui take-out pendente:** com uma linha dine-in sem check-in e uma só-take-out sem check-in, clicar no chip `Não chegaram` e afirmar que **as duas** permanecem visíveis.
  - **Happy-path 3 — estado vindo da divisão (D5):** semear reserva só-take-out com `checkedInAt` **não-nulo**; afirmar que a linha renderiza `Desfazer check-in` (estado visível e reversível) em vez de `—`. Prova executável de que a inconsistência de `caixa-split` morreu.
  - **Não** replicar matriz de acesso por role (nenhum guard muda; já coberta por `smoke.test.ts` e `caixa.test.ts`).
  - *Done:* `just e2e-ci` verde, incluindo os arquivos e2e pré-existentes do caixa **sem edição** (`caixa.test.ts`, `caixa-tabela.test.ts` — se algum quebrar, um `aria-label` foi trocado indevidamente, D2).

### Camada: Documentação canônica

> Entregável, não opcional (`Analyst.md` §Escopo; `CLAUDE.md` §Camada canônica).
> Forma da nota de reversão fixada em `Architect.md` D7: `_(revisado 2026-09-04)_` + parêntese final dizendo o que valia antes e que foi **erro de planejamento corrigido a pedido da dona do domínio**.

- [x] **Passo 5 — `docs/business-rules/almoco-fraterno/reservas.md`.**
  - **BR-ALM-RSV-013** (~94): `checked_in_at` deixa de ser "a chegada física do convidado" e passa a ser "a entrega do pedido ao convidado — chegada presencial para comer no salão, ou retirada da encomenda no balcão". `null` continua significando que ainda não aconteceu.
  - **BR-ALM-RSV-016** (~100): **desmembrar em duas afirmações** (D7), não revogar. Permanece: reserva 100% take-out contribui 0 para o contador "não chegaram" **da cozinha**. Cai: a inferência de que, por isso, take-out não tem check-in — o check-in do take-out existe, é registrado no caixa, e é invisível para a cozinha **por desenho**, não por ausência de dado.
  - **BR-ALM-RSV-014** e **BR-ALM-RSV-015**: **não tocar** (D8).
  - *Done:* nenhuma linha do arquivo contradiz o comportamento implementado; a reversão está datada e justificada.

- [x] **Passo 6 — `docs/business-rules/almoco-fraterno/caixa.md`.**
  - **BR-ALM-CXA-004** (~30): mantém a afirmação, ganha escopo explícito — vale para as contagens **da cozinha** no modo dia, e **não** implica ausência de check-in na tela de caixa.
  - **BR-ALM-CXA-005** (~36): 🔄 **o nome da coluna NÃO muda** — continua `Chegou?` (reversão da dona em 2026-09-04, D2). O que muda: o controle passa a ser exibido para **toda** reserva sem exceção por categoria (some a leitura "checkbox só para quem tem item dine-in"), e o checkbox reflete chegada **ou** retirada. A regra fica explícita quanto a isso, já que o rótulo sozinho não carrega mais o significado dual.
  - **BR-ALM-CXA-006** (~43): na tabela de modos, o chip `[Não chegaram]` passa a significar "toda reserva sem check-in — dine-in ou take-out". Rótulo do chip **inalterado** (D3 / Q-A1). Os três modos e sua exclusividade mútua não mudam.
  - **BR-ALM-CXA-003** e **BR-ALM-CXA-007..011** (cozinha e folha de take-out): **não tocar**.
  - *Done:* idem Passo 5.

- [x] **Passo 6b — jornadas e persona do caixa.** (acrescentado no harden, Round 1 — dois documentos que citam o texto das BRs revisadas e ficariam divergindo da fonte)
  > 🔄 **Escopo reduzido pela reversão de 2026-09-04.** O Round 2 tinha enumerado **nove** sítios em `journeys-caixa-feijoada.yaml` (R2-B2). Com o rótulo da coluna revertido, os sítios que existiam **só para acompanhar o rename** deixam de precisar de edição — as frases do tipo "checkbox Chegou? marcado" continuam literalmente verdadeiras. Sobram os **semânticos**: os que afirmam que o check-in é sobre *chegada física*, e os que descrevem o alcance do filtro. Os sítios dispensados ficam listados como tal, para o Eval da Fase 5 não procurar edição que o plano prometia.

  - `docs/journeys-caixa-feijoada.yaml` — **três sítios semânticos** (dos nove que o Round 2 mapeou):
    - **J02** `Registrar check-in de convidado com reserva`: (1) `job_to_be_done` (~53) "Confirmar a chegada física do convidado" → cobrir também a retirada de encomenda; (2) citação (~60) `BR-ALM-RSV-013 — checked_in_at registra timestamp de chegada física` → espelhar a redação nova do Passo 5 (entrega do pedido: chegada **ou** retirada).
    - **J20** `Filtrar reservas por Não chegaram`: (3) vocabulário dine-in-only em ~451 **mais** a citação de BR-ALM-CXA-006 → "dine-in ou take-out". As `pos_condicoes` já dizem "somente reservas com `checked_in_at = null`", o que hoje está **errado** (o filtro exclui só-take-out) e passa a ficar certo. Nome do filtro **inalterado** (D3).
    - **Dispensados pela reversão** (verificados um a um; permanecem verdadeiros com o rótulo intacto): `:58` `pos_condicoes` "checkbox Chegou? marcado na tabela"; `:62` citação de BR-ALM-CXA-005 ("tabela exibe checkbox Chegou? refletindo `checked_in_at != null`" — a regra é revisada, mas *esta frase* dela continua exata); `:67` e `:70` (J02, passos 1 e 2); `:87` (J03); e `:625-628`, a entrada `Ação inline de check-in reversível na tabela` no bloco `features_necessarias_consolidadas` — que o Round 2 escalou a blocker por espelhar `design.md:437`, e que pelo mesmo motivo que aquele agora dispensa edição: `Checkbox Chegou? por linha da tabela que preenche/limpa checked_in_at` fica **mais** verdadeira depois da feature, não menos (passa a valer para toda linha).
    - **Não** criar jornada nova: registrar retirada é a própria J02 sob o significado ampliado.
  - `docs/user-personas.md`, persona **Caixa** — **dois sítios** (R2-W3), ambos semânticos e ambos mantidos: (a) `Principais tarefas` (~133) `Registrar check-in de convidados à medida que chegam` — vocabulário dine-in-only; (b) `Fluxo típico` (~146) `2. Convidado chega → busca pelo nome → marca "Chegou?"` — a citação do rótulo fica como está (não muda), mas a **narrativa** é dine-in-only e precisa cobrir a retirada de encomenda no balcão. Persona **não** muda; ganha um gesto.
  - **Fora de escopo, deliberadamente** (registrado para o Eval da Fase 5 não os ler como esquecidos):
    - `docs/ux/audit-findings.md:287` — registro **datado** de auditoria de UX, não documento canônico de comportamento; não se reescreve histórico.
    - `docs/journeys-recepcao-af.yaml:76` — módulo **Recepção**, não Caixa.
    - `docs/journeys-cozinha-feijoada.yaml:45` (R2-N3) — cita `BR-ALM-CXA-004 (revisada 2026-06-10)` e **continua correto após a revisão do Passo 6**: a metade que ela cita (take-out não afeta as contagens do modo dia; na véspera conta normalmente) é justamente a que **permanece**. Nenhuma edição.
  - *Done:* 🔄 **o sensor mudou com a reversão.** `grep -rn "Chegou?" docs/` deixou de servir: o rótulo não muda, então **todos** os matches são legítimos e o comando não distingue nada. O sensor certo agora é semântico — `grep -rni "chegada física" docs/` deve retornar **vazio** (a expressão é a marca do significado antigo de `checked_in_at`, e os Passos 5 e 6b a eliminam).

- [x] **Passo 7 — `docs/design.md` — um sítio (~238).**
  - **(a) ~238**, seção da visão da cozinha: `Nenhum indicador de presença necessário — reservas somente takeout têm zero itens presenciais e portanto contribuem 0 para nao_chegaram_T automaticamente.` → preservar a metade verdadeira (`nao_chegaram_T` de fato ignora take-out) e remover a conclusão de que não há indicador a exibir, apontando que a tela de caixa registra a retirada desde 2026-09-04.
  - 🔄 **~~(b) ~437~~ — dispensado pela reversão de 2026-09-04.** O Round 1 escalou este sítio a blocker (R1-B2) **porque o rótulo mudava**: `Colunas visíveis por linha (tabela desktop): nome · Chegou? (checkbox, checked_in_at != null) · …` contradiria BR-ALM-CXA-005. Com o rename revertido, a frase continua **verdadeira palavra por palavra** — a coluna segue se chamando `Chegou?` e segue sendo um checkbox de `checked_in_at != null`, e ela nunca chegou a mencionar a exceção por categoria. **Não editar.** Registrado em vez de apagado para o Eval não procurar a edição prometida.
  - O bloco de fórmula (~223-236) e a linha ~455 (§D6, caixa aberto para retiradas 1–2 dias depois) **não mudam** — a segunda inclusive ganha coerência com a feature.
  - *Done:* `docs/design.md` não afirma mais que take-out não tem indicador de presença. A §D8 fica intocada.

- [x] **Passo 8 — `specs/STATE.md`: AD-050.** (redação depende dos Passos 5-7 e 6b; `AD-050` confirmado como o próximo id livre em `specs/STATE.md:8`. `specs/ROADMAP.md` não tem entrada correspondente — nada a mover de lá)
  - Entrada **AD-050** na seção de decisões, registrando: (a) que a exclusão do take-out do check-in foi **reversão de erro de planejamento**, não feature nova; (b) qual inferência caiu e qual permanece (cozinha inalterada — Q3); (c) que `checked_in_at` amplia de significado **sem** campo novo nem migração; (d) que BR-ALM-RSV-015 fica intocada e o efeito no cancelamento é **ponto em aberto** por decisão da dona, não trade-off fechado; (e) a **supersessão explícita** do §Riscos R2 de `specs/archive/2026-06-09-caixa-tabela/Architect.md` ("filtro *não chegaram* exclui só-takeout: sim", Critic Round 1, 2026-06-09) e do edge case aceito em `specs/archive/2026-06-14-caixa-split/Analyst.md:53`.
  - Atualizar a linha 8: `Próxima entrada disponível: AD-050` → `AD-051`.
  - **Não** reescrever arquivos em `specs/archive/` (`Delta.md` §REMOVIDO — a supersessão vive no AD).
  - *Done:* AD-050 existe, o contador está incrementado, nenhum arquivo arquivado foi editado.

### Camada: Fechamento

- [x] **Passo 9 — sensores e autoavaliação.**
  - `just web` (lint + check + build) limpo.
  - `just test-web` verde, coverage `src/lib` ≥ 70.
  - `just e2e-ci` verde (suíte inteira, não só o arquivo novo).
  - Backend **não** foi tocado: confirmar `git diff --stat backend/` vazio. Se houver diff, algo saiu do plano.
  - Varredura documental de fechamento (acrescentada no harden; comandos corrigidos no Round 2 — as duas formas anteriores estavam quebradas, R2-W2):
    - 🔄 `grep -rni "chegada física" docs/` — **deve retornar vazio.** Substitui o antigo `grep -rn "Chegou?" docs/`, que a reversão do rótulo (2026-09-04) tornou inútil: como a coluna continua se chamando `Chegou?`, todos os matches daquele comando passaram a ser legítimos e ele deixou de distinguir qualquer coisa. "Chegada física" é a marca textual do significado antigo de `checked_in_at`, eliminada pelos Passos 5 e 6b — é o que resta de verificável por grep.
    - `grep -rn --include='*.ts' --exclude='*.test.ts' "hasDineIn" frontend/src` deve retornar **apenas** `caixaTable.ts` (definição + JSDoc) e `cozinhaPreparo.ts`. Se aparecer `caixa/+page.svelte`, o import órfão ficou (R3). **O `--exclude` é obrigatório:** sem ele o comando também retorna `caixaTable.test.ts` (8 ocorrências) e `cozinhaPreparo.test.ts` (2), que os Passos 3 e 3b mandam explicitamente preservar — o sensor acusaria falha sobre código correto.
  - Self-reflection do `CLAUDE.md`: invariantes aplicáveis (nenhuma mutação nova → nada a verificar em batch/audit; nenhum guard reativo tocado), convenção do domínio (`frontend-svelte.md`), strings de UI em pt-BR, docs canônicas sincronizadas.
  - *Done:* três sensores verdes + `backend/` intocado.
