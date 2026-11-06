# Architect: Check-in para todos os tipos de pedido na tela de caixa

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em `tasks.md`.
>
> **Escopo:** Large (`Analyst.md`) — mas *raso*: a mudança de código são duas condições
> removidas e um rótulo. O peso está na documentação canônica e na reversão rastreada.
> Entrada: `Analyst.md` + `Delta.md` aprovados pela dona em 2026-09-04.

## Abordagem

**Feature de superfície, helpers puros e documentação. Zero backend, zero Firestore, zero API.**

A leitura do `Analyst.md` de que o backend já suporta check-in em qualquer reserva foi
**verificada no código**, não aceita por citação:

- `SetCheckin` (`backend/internal/almoco/reserva_service.go`) faz `requireAlmoco(pr.Roles)`
  → `RunTransaction` → `getEventoInTx` → `checkEditWindow` → `tx.Get(reservaRef)` →
  `ResolveChainSoft` → `r.CheckedInAt = &now` → `tx.Set` + `audit.Data` no mesmo escopo.
  **Nenhuma leitura de `r.Items`, nenhuma inspeção de `categoria`, nenhum gate de tipo de
  item em lugar nenhum do caminho.** `UnsetCheckin` é simétrico.
- Logo: a exclusão do take-out nunca existiu no backend. Ela é 100% frontend, em **dois
  sítios de código** e **quatro sítios de documentação**.

Os dois sítios de código:

1. **`frontend/src/routes/(app)/almoco/caixa/+page.svelte`** — o `{#if dineIn}` na célula
   `td-chegou` (linhas ~958–985) troca o `<button class="checkin-btn">` por
   `<span class="takeout-dash" title="Só takeout">—</span>`. Some o ramo, some o
   `{@const dineIn = hasDineIn(r)}`, some o `hasDineIn` da lista de imports.
2. **`frontend/src/lib/caixaTable.ts`** — `filterByStatus` no caso `"nao-chegaram"` usa
   `r.checkedInAt === null && hasDineIn(r)`. Cai o segundo conjunto: `r.checkedInAt === null`.

O design é **subtrativo**: nenhum tipo novo, nenhum helper novo, nenhum estado novo,
nenhum componente novo. O que sobra é o caminho que já existia para dine-in, agora sem o
ramo de exceção. Isso é o que torna a mudança segura: o botão, o handler `onCheckIn`, o
`emAndamento` (trava de duplo clique), o snackbar de erro, a propagação por `onSnapshot`
(AD-030) e a reversão por `UnsetCheckin` (BR-ALM-RSV-014) já estão construídos, testados
e em produção para a metade dine-in das reservas. Ampliar o alcance não exercita caminho
novo — exercita o mesmo caminho com mais linhas elegíveis.

**Encaixe arquitetural:** nada nesta feature entra em conflito com convenção existente.
`.claude/conventions/frontend-svelte.md` (guards reativos, `if (browser)`, store
subscribe-only) não é tocada — a página já está montada e não ganha rota, guard ou store.
`.claude/conventions/backend-go.md` não é tocada. AD-027 (dine-in/take-out estrutural),
AD-030 (`onSnapshot` em `eventos/{id}/reservas`), AD-002 (mutação + audit atômicos) e
AD-047 (cura de carona de vínculo em `SetCheckin`) permanecem válidos e intocados — a
cura de AD-047 inclusive passa a alcançar mais reservas, o que é ganho colateral.

**O que exige tanto cuidado quanto o código:** as quatro afirmações documentais que hoje
dizem o contrário do comportamento novo. `CLAUDE.md` declara `docs/business-rules/` e
`.claude/conventions/` canônicos; deixar BR-ALM-CXA-005 dizendo "checkbox para dine-in" com
o código fazendo outra coisa é exatamente a divergência que a camada canônica existe para
impedir. **A nota de reversão datada é entregável, não opcional** (`Analyst.md` §Escopo).

## Contrato de API

**Sem mudança no contrato.** Nenhuma rota nova, nenhum campo novo em request/response,
nenhum status code novo, nenhuma mudança de permissão.

Os dois endpoints já existentes passam a ser chamados para um conjunto maior de reservas,
com payload e resposta idênticos:

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| `POST` | `/almoco/eventos/{eventoID}/reservas/{reservaID}/checkin` | vazio | `Reserva` (com `checkedInAt` preenchido, `aPagar` derivado) | `authMW` (Firebase ID token) | `roles.almoco` (`requireAlmoco` — sem subdivisão, BR-ACL-005) |
| `DELETE` | `/almoco/eventos/{eventoID}/reservas/{reservaID}/checkin` | vazio | `Reserva` (com `checkedInAt: null`) | `authMW` | `roles.almoco` |

Erros já existentes e igualmente aplicáveis ao take-out, sem linha nova de código:
`403` (papel ausente), `404` (reserva inexistente), `409`/`4xx` de `checkEditWindow`
(janela de edição do evento fechada — `Analyst.md` §Edge cases confirma que o
comportamento é o mesmo para take-out).

**CORS:** inalterado — nenhuma origem nova.
**Config:** inalterada — nenhuma env var nova, nada a acrescentar em `backend/.env.example`.

## Modelo de dados Firestore

**Sem mudança no schema.**

- Nenhuma coleção nova, nenhum campo novo, nenhum índice secundário
  (`firestore.indexes.json` intocado).
- `checked_in_at: timestamp | null` já existe em toda reserva, dine-in ou não, e já é
  `null` por padrão. Reservas take-out antigas passam a ser lidas como "ainda não
  retiradas" — leitura correta. **Sem backfill, sem migração.**
- `firestore.rules` intocado: a leitura de `eventos/{id}/reservas` pelo SPA já é
  permitida (AD-030) e é a mesma consulta de sempre. A escrita continua exclusivamente
  pelo backend via Admin SDK.
- A semântica de `checked_in_at` se amplia (BR-ALM-RSV-013) sem mudar formato, tipo ou
  cardinalidade. **Um único timestamp, um único significado ampliado** — decisão explícita
  do `Analyst.md` §Regras: não se cria um segundo campo para distinguir "chegou" de
  "retirou". Consequência aceita: quem lê o dado cru não sabe qual dos dois gestos
  ocorreu — mas a categoria dos itens da reserva já responde isso derivadamente, então o
  campo separado seria redundante.

**Região:** `northamerica-northeast2`, inalterada e permanente.

## Decisões de design

### D1 — `hasDineIn` fica onde está, muda de dono semântico

Depois da mudança, `hasDineIn` perde os dois consumidores do caixa (o `{@const}` da
página e o `filterByStatus`) e sobra com **um único consumidor**:
`frontend/src/lib/cozinhaPreparo.ts:86` (`naoChegaramPorTipo`), que é justamente a metade
de BR-ALM-RSV-016 que **permanece verdadeira** — a cozinha mede panela dine-in.

Alternativa considerada e **rejeitada**: mover a função para `cozinhaPreparo.ts` (com
seus cinco casos de teste), já que ela vira predicado exclusivo da cozinha. O ganho é
semântico e o custo é churn em 4 arquivos (`caixaTable.ts`, `caixaTable.test.ts`,
`cozinhaPreparo.ts`, `cozinhaPreparo.test.ts`) por zero mudança de comportamento, numa
feature cujo valor está inteiro na subtração de duas condições. `caixaTable.ts` já é o
módulo de helpers puros compartilhado das tabelas do Almoço — `cozinhaPreparo.ts` importa
dele hoje, e essa direção de dependência não é anômala.

**Decisão:** a função permanece exportada de `caixaTable.ts`. O que muda é o **JSDoc**,
que hoje diz `Usado por filterByStatus "nao-chegaram" (RSV-016/CXA-004)` — afirmação que
a feature torna falsa e que, deixada ali, é o convite literal para alguém re-ligar o
predicado ao filtro do caixa daqui a seis meses. O comentário novo deve dizer: predicado
da **cozinha**; **não** usar como gate de check-in no caixa; e apontar a data e o motivo
da reversão. O `Delta.md` já antecipa isto — "O predicado em si não é removido do código:
ele continua sendo a base do contador da cozinha".

### D2 — Rótulo visível muda; identificadores internos e `aria-label` do botão não

Três camadas de texto, três decisões distintas:

| Camada | Hoje | Depois | Porquê |
|---|---|---|---|
| Cabeçalho `<th>` visível | `Chegou?` | **inalterado — `Chegou?`** | 🔄 **Revertido pela dona em 2026-09-04**, depois do harden. Ver nota abaixo |
| `aria-label` do botão de ordenação | `Ordenar por chegada` | **`Ordenar por chegada ou retirada`** | Descreve o **critério de ordenação**, que de fato se amplia (a coluna passa a ordenar sobre retiradas também). Continua valendo mesmo com o rótulo visível revertido |
| `aria-label` do botão de check-in | `Registrar check-in` / `Desfazer check-in` | **inalterados** | Ver abaixo |
| `type Coluna = "chegou"`, classes `th-chegou`/`td-chegou`, `StatusFiltro = "nao-chegaram"` | — | **inalterados** | Identificador interno, invisível ao usuário. Renomear é churn puro e alarga o diff sem alterar nada observável |

> 🔄 **Reversão da dona, 2026-09-04 (pós-harden) — a parte textual de D2 caiu.**
> A resposta original de Q1 renomeava a coluna para `Chegou/Retirou?`. A dona reverteu:
> **o rótulo visível volta a ser o texto original, `Chegou?`, byte a byte igual.** Não é
> mais um sítio de edição.
>
> **Leitura adotada:** "fica só *Chegou*, o texto original" foi lido como *manter o `<th>`
> exatamente como está hoje* — ou seja `Chegou?`, **com** o ponto de interrogação, já que
> "o texto original" é o que está no código. Se a intenção era literalmente `Chegou` sem o
> `?`, é a remoção de um caractere no sítio 5 do Passo 2 — registrar aqui para que a
> correção seja trivial e não silenciosa.
>
> **O que sobrevive de D2, intacto:** toda a parte funcional. O ramo `{#if dineIn}` sai, o
> controle passa a existir em toda linha, o `aria-label` de ordenação amplia, o filtro
> `Não chegaram` passa a incluir take-out. **Só o texto visível da coluna não muda.**
>
> **Consequência em cascata:** D10 fica sem objeto (o texto não cresce → a coluna não
> engorda → `.td-chegou` permanece `6rem`), e as edições de documentação que existiam
> *apenas* para acompanhar o rename deixam de ser necessárias. Cada uma está marcada no
> lugar. Consequência aceita e agora explícita: a coluna continua se chamando `Chegou?`
> enquanto abriga também retiradas — o vocabulário dual vive na regra de negócio e no
> `aria-label`, não no cabeçalho. Era exatamente o trade-off que Q1 tinha resolvido no
> sentido oposto; a dona trocou de lado, e é decisão dela.

Sobre os `aria-label` do botão de check-in: manter é decisão deliberada, com dois
motivos. **Semântico** — `checked_in_at` passa a significar "o pedido foi entregue ao
convidado" (BR-ALM-RSV-013 revisada), e "check-in" é o nome do gesto no domínio para
ambas as formas de entrega; o rótulo dual vive no cabeçalho da coluna, que é onde o
usuário lê o significado. **Prático** — esses dois textos são seletores de Playwright em
**dois arquivos e-2-e existentes** (`frontend/e2e/caixa-tabela.test.ts:215,221,332` e
`frontend/e2e/caixa.test.ts:237,242,255,260`). Trocá-los quebraria sete asserções em
testes que esta feature não tem motivo para tocar, e a quebra apareceria como falha de
e2e sem relação óbvia com a mudança. Se a dona quiser vocabulário dual também no botão,
é um follow-up de uma linha em cada sítio — não um custo desta feature.

### D3 — Chip do filtro mantém o rótulo `Não chegaram` (**resolvido pela dona em 2026-09-04**)

A Q1 do `Analyst.md` perguntou e a dona respondeu sobre **a coluna**. O `Delta.md`
registra que o **significado** do chip muda ("tudo que ainda não fez check-in") mas
**não** lista rename de rótulo do chip entre os itens MODIFICADOS de texto.

**Decisão:** implementar sem renomear (`FILTROS_STATUS` em
`caixa/+page.svelte:763-767` fica byte a byte igual). Guardar consistência com D2 seria
`Não chegaram/retiraram`, mas essa string não foi autorizada por ninguém e o argumento de
honestidade que a dona aplicou à coluna se aplica igualmente aqui — é dela a decisão, não
do Architect.

**Atualização (Round 1 do harden):** o que era Q-A1 — default conservador pendente de gate —
**foi decidido pela dona em 2026-09-04: o rótulo do chip fica INALTERADO.** Só o
comportamento por trás dele muda (passa a incluir take-out pendente). Não é mais questão
aberta: o Coder implementa `FILTROS_STATUS` byte a byte igual e o gate manual **não**
reabre o ponto. Ver §Riscos → Q-A1 (encerrada).

### D4 — A linha permanente de walk-in mantém o `✓` decorativo

`Delta.md` §MODIFICADO diz que a célula de presença do walk-in "exibe um `✓` estático e
decorativo → exibe o mesmo controle acionável das demais linhas". Lendo o código, há
**duas coisas diferentes** chamadas "linha de walk-in" e só uma delas é a do Delta:

1. **A reserva de walk-in já criada** — depois do `POST` com `walkIn: true`, ela chega
   pelo `onSnapshot` e é renderizada pelo `{#each visiveis}` como qualquer outra linha.
   Antes desta feature, um walk-in só-take-out caía no `—`; depois, ganha o controle
   acionável e o "desfazer" que o `Analyst.md` §Edge cases pede. **É este o caso do
   Delta, e ele é atendido pela remoção do `{#if dineIn}` — sem uma linha de código a
   mais.**
2. **A última linha permanente da tabela** (`<tr class="tr tr-walkin">`,
   `+page.svelte:1178-1240`) — o **formulário de rascunho** para criar um pedido novo.
   Não existe reserva, não existe `id`, não existe `checkedInAt`: o `✓` em
   `.walkin-presente` é **preview da política** "walk-in nasce presente", não display de
   estado. Não há o que alternar; um botão ali não teria alvo para `onCheckIn(r)`.

**Decisão:** a linha 2 fica intocada. O Coder **não** deve tentar tornar o `✓` do
rascunho acionável — seria um botão sem reserva. O e2e existente
(`caixa-tabela.test.ts:281-332`, "walk-in: linha permanente cria reserva já presente")
já cobre o caso 1 e continua passando sem edição, porque o walk-in que ele cria é
dine-in e já renderizava o botão.

### D5 — A inconsistência da divisão pelo caixa se resolve sozinha (confirmado)

`specs/archive/2026-06-14-caixa-split/Analyst.md:53` registra que, na divisão pelo caixa
(`?de=caixa`, `checkInNova: true`, BR-ALM-RSV-022), o backend grava
`checkedInAt = agora` na reserva nova mesmo quando ela é 100% take-out, e a UI desenha
`—` por cima — dado gravado, UI escondendo.

**Confirmado: nenhuma tarefa dedicada é necessária.** A cadeia é direta e verificável no
código:

- o backend grava `checkedInAt` sem olhar categoria (mesmo raciocínio de `SetCheckin`,
  §Abordagem) — **não muda**;
- a reserva chega ao caixa pelo `onSnapshot` já com `checkedInAt` não-nulo;
- a única razão pela qual o valor não aparecia era o ramo `{#if dineIn}` escolher o
  `<span class="takeout-dash">` em vez do `<button class="checkin-btn">`;
- removido o ramo, a mesma linha passa pelo `class:checkin-btn--chegou={!!r.checkedInAt}`
  e pelo `{#if r.checkedInAt}` interno, renderizando `check_circle` — e o `onclick`
  chama `UnsetCheckin`, tornando o estado **reversível**, que era a segunda metade do
  problema.

O bug era de renderização condicional, e a condição é exatamente a que esta feature
remove. Registrar aqui serve para que o Critic (Fase 3) e o Eval (Fase 5) saibam que a
ausência de tarefa é conclusão, não esquecimento. O smoke e2e (§Smoke) cobre o cenário
diretamente ao semear uma reserva só-take-out **já com `checkedInAt`**, provando que o
estado escondido virou visível.

### D6 — `sortRows` não muda

A ordenação pela coluna `"chegou"` (`caixaTable.ts:120-126`) já compara
`checkedInAt !== null` sobre **todas** as linhas recebidas — ela nunca excluiu take-out.
O que o `Analyst.md` §Edge cases descreve ("passa a ordenar sobre o conjunto completo,
sem linhas inordenáveis") é consequência do filtro deixar de esconder linhas, não uma
mudança em `sortRows`. **Zero edição, zero teste novo** — mas vale um caso de teste de
regressão barato (§Smoke/tests) provando que uma linha só-take-out com `checkedInAt`
ordena junto com as dine-in, para pinar que a semântica é uniforme.

### D7 — Forma das notas de reversão nas BRs

O repositório já tem um idioma para revisão de regra, usado em BR-ALM-CXA-003 e
BR-ALM-CXA-004: marcador `_(revisado AAAA-MM-DD)_` logo após o identificador, e um
parágrafo `_(Antes desta revisão: … — clarificado pela dona do domínio em AAAA-MM-DD.)_`
ao final. **Seguir esse idioma literalmente**, com data `2026-09-04` (a data em que a dona
respondeu Q1..Q4) e motivo explícito: *erro de planejamento corrigido a pedido da dona do
domínio* — não "melhoria", não "nova funcionalidade". O `Delta.md` exige o parêntese
explicando o que valia antes; uma revisão sem ele deixa o leitor futuro sem saber que
houve reversão.

Ponto de precisão que vale mais que o resto: **BR-ALM-RSV-016 e BR-ALM-CXA-004 não são
revogadas — são desmembradas.** Cada uma hoje empacota duas afirmações, e só a segunda
cai:

- **permanece:** reserva 100% take-out contribui 0 para o contador "não chegaram" da
  cozinha;
- **cai:** a inferência de que, por isso, take-out não tem check-in.

Escrever "BR-ALM-RSV-016 revogada" seria factualmente errado e quebraria o contador da
cozinha na cabeça do próximo leitor. A regra revisada precisa deixar explícito que a
invisibilidade do take-out para a cozinha passa a ser **por desenho**, não por ausência de
dado.

### D8 — Cancelamento pós check-in: não é decisão de design desta fase

BR-ALM-RSV-015 fica **byte a byte igual**. Que uma encomenda take-out registrada como
retirada passe a ser não-cancelável é efeito **derivado** da regra existente ao ampliar o
alcance do check-in — a dona decidiu em 2026-09-04 mantê-lo como está **sem** convertê-lo
em decisão de design fechada (`Analyst.md` §Pontos em aberto, `Delta.md` §NÃO MUDA).

Instrução explícita para as fases seguintes: o Coder **não** cria exceção, flag ou ramo de
cancelamento para take-out; o Critic (Fase 3) **não** trata isto como trade-off por
resolver nem cobra justificativa de design, e **não** deve propor uma solução — o ponto
está deliberadamente aberto, e uma "correção" aqui seria revogar uma decisão da dona.

### D9 — CSS `.takeout-dash` sobrevive

Detalhe pequeno com potencial de quebra visual: `.takeout-dash`
(`caixa/+page.svelte:1529-1532`) tem **dois** call sites — a célula `td-chegou` do
take-out (linha 983, que some) e a célula `td-metodos` da linha de rascunho de walk-in
(linha 1222, "métodos — n/a no walk-in", que fica). **Apagar a regra CSS junto com o ramo
quebraria a segunda célula.** A classe fica; só o uso na linha 983 desaparece.

### D10 — ~~`.td-chegou` sobe de `6rem` para `8.5rem`~~ — **SEM OBJETO** (revertida em 2026-09-04)

> **Esta decisão não se aplica mais.** Fica no documento, riscada, porque o Round 2 do
> harden a levantou como finding real (R2-W4) — apagá-la faria o audit trail mentir.

O raciocínio era: `Chegou?` (7 caracteres) viraria `Chegou/Retirou?` (15); o `<th>` tem
`white-space: nowrap` (`+page.svelte:1439`) e `.td-chegou` declara `width: 6rem`
(`:1501-1503`), então o conteúdo mediria ~8.5rem. Como a tabela usa `table-layout: auto`,
nada quebraria — a largura declarada viraria ficção e a coluna engordaria ~40% em silêncio,
numa tela cuja justificativa de design é **densidade** (`docs/design.md:431-435`, §D8 — "o
caixa escaneia 30+ nomes de uma vez").

**Com a reversão do rótulo (D2), o texto não cresce e o problema deixa de existir.**
`.td-chegou` permanece `width: 6rem`, **intocado**; o sítio correspondente saiu do Passo 2.

Nota de processo: a reversão da dona resolve R2-W4 pelo caminho que o próprio Round 2
considerou e descartou — "encurtar o rótulo" — descartado na época porque não era do
Architect reabrir decisão da dona. Era dela reabrir, e foi o que aconteceu.

## Smoke end-to-end (Playwright)

**Aplica? Sim.** A feature muda a superfície que o caixa percorre no browser — um controle
que não existia passa a existir e a mutar estado real — e L-001 é literalmente esta classe
de bug: `unit + svelte-check + build` não renderizam a célula nem disparam o `onclick`, e
a feature inteira **é** a célula.

**Arquivo novo:** `frontend/e2e/caixa-checkin-takeout.test.ts`, seguindo o padrão de
`caixa-tabela.test.ts` (fixture `authedPage`, `test.use({ role: "almoco" })`, seed/limpeza
via REST com `Authorization: Bearer owner`, `clearAllEventos()` no `beforeAll` por L-003).

**Mecânica verificada no Round 1 do harden — três pontos que o plano tratava como óbvios
e não são:**

- **`clearAllEventos` NÃO é importável** (R1-W4). Diferente de `seedPessoa` (esse sim
  `export`ado de `frontend/e2e/global-setup.ts:232`), `clearAllEventos` é um helper
  **local, copiado em cada arquivo e2e** — há **oito** cópias hoje (`caixa-tabela.test.ts:128`,
  `caixa-split.test.ts:142`, `caixa-produtos-inline.test.ts:148`, `folha-takeout.test.ts:127`,
  `cozinha-produtos.test.ts:131`, `divisao.test.ts:160`, `caixa.test.ts:142`,
  `fundo-caixa.test.ts:148`) e **zero** exports. _(Contagem corrigida no Round 2 — R2-N1: o
  Round 1 disse cinco porque seu `grep` de verificação saiu truncado por um `head`. A
  instrução — copiar, nunca importar — já estava correta.)_
  O Coder deve **copiar a função para o arquivo novo**,
  partindo de `caixa-tabela.test.ts:128`; um `import { clearAllEventos } from
  "./global-setup.ts"` não compila.
- **Semear `checkedInAt` não-nulo é uma mudança de shape do seed** (R1-W5). O `seedReserva`
  de `caixa-tabela.test.ts:76` grava `checkedInAt: { nullValue: null }` fixo. O happy-path 3
  precisa de `checkedInAt: { timestampValue: <ISO> }` — parametrizar o helper local
  (`checkedInAt` como argumento), **não** criar a reserva e depois chamar `POST /checkin`:
  o ponto do teste é provar que o estado **já gravado** aparece, que é exatamente o cenário
  da divisão pelo caixa (D5). Fazer via endpoint testaria outro caminho.
- **Sem risco de corrida com os outros arquivos do caixa.** `frontend/playwright.config.ts`
  fixa `workers: 1` e `fullyParallel: false`, então o `clearAllEventos` do arquivo novo não
  pode apagar o evento de `caixa-tabela` / `caixa-split` / `folha-takeout` no meio da
  execução deles. Verificado, não suposto — era o custo de acrescentar um sexto arquivo e2e
  que varre a coleção inteira.

### Matriz de acesso por role

| Rota | almoco | gestao | atendimento | sem-role |
|------|--------|--------|-------------|----------|
| `/almoco/caixa` | acessa | acessa (tem `almoco: "voluntario"` semeado) | redireciona | redireciona |

**Nenhuma linha desta matriz muda com a feature** — não há rota nova, guard novo, gate de
papel novo nem entrada nova no hub. A cobertura já existe em `frontend/e2e/smoke.test.ts`
(matriz de guards por role) e em `frontend/e2e/caixa.test.ts` / `caixa-tabela.test.ts`
(acesso à rota do caixa). **Não replicar a matriz no arquivo novo** — seria duplicação de
cobertura de guard que a feature não toca. O smoke novo é **happy-path puro**.

### Happy-paths críticos

Três, todos como `role: "almoco"` em `/almoco/caixa`, contra estado persistido de verdade:

1. **Check-in e desfazer numa reserva 100% take-out** — o coração da feature. Semear
   reserva com `items: [{ type: "vegana", categoria: "pote", quantidade: 1 }]` e
   `checkedInAt: null`. Esperar a linha aparecer pelo `onSnapshot` (nunca mutar antes do
   snapshot vivo — nota de idempotência W4 de `caixa-tabela.test.ts`), escopar à linha por
   nome (`getByRole("row").filter({ hasText: … })` — a página tem outras linhas e a
   walk-in permanente), clicar em `Registrar check-in`, esperar virar `Desfazer check-in`,
   clicar de novo, esperar voltar a `Registrar check-in`. Cobre o comportamento novo **e**
   a reversibilidade (BR-ALM-RSV-014 aplicada ao take-out).

   > Asserção que só faz sentido escrever agora: **antes** do primeiro clique, a linha
   > só-take-out **não** exibe `—`. É a asserção que teria falhado ontem e que prova que a
   > exclusão morreu, em vez de apenas provar que o botão funciona.

2. **Filtro `Não chegaram` inclui take-out pendente** — com duas linhas semeadas (uma
   dine-in sem check-in, uma só-take-out sem check-in), clicar no chip e afirmar que
   **ambas** permanecem visíveis. Este é o único happy-path que prova a mudança em
   `caixaTable.ts` no browser real; o Vitest prova o helper, o e2e prova a fiação.

3. **Reserva só-take-out semeada já com `checkedInAt` não-nulo** — reproduz o estado que a
   divisão pelo caixa produz (D5) sem precisar exercitar o fluxo de divisão. Afirmar que a
   linha renderiza `Desfazer check-in` (estado visível) em vez do `—` (estado escondido).
   É a prova executável de que a inconsistência de `caixa-split` morreu.

### Seed novo?

**Reusa seed existente.** Nenhum role novo em `frontend/e2e/users.ts`, nenhuma mudança em
`global-setup.ts` — `role: "almoco"` (`firestoreRoles: { almoco: "voluntario" }`) já tem
permissão para check-in, e `seedPessoa` já existe e é exportado de `global-setup.ts`
(vínculo obrigatório, AD-046 — **toda reserva semeada precisa de uma `Pessoa` antes**,
senão a linha nasce com identidade placeholder e o `filter({ hasText })` não acha nada).

Evento e reservas próprios, com ids prefixados (`e2e-caixa-checkin-takeout-*`), limpos no
`afterAll` — sem reusar os ids de `caixa-tabela.test.ts`, que roda no mesmo emulador.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/e2e/caixa-checkin-takeout.test.ts` | Smoke Playwright: check-in/desfazer em reserva 100% take-out, filtro `Não chegaram` incluindo take-out pendente, e take-out semeado com `checkedInAt` exibindo estado (D5) |

**Nenhum arquivo de código de produção é criado.** Feature subtrativa.

## Arquivos a modificar

### Código

| Arquivo | Mudança |
|---------|---------|
| `frontend/src/lib/caixaTable.ts` | `filterByStatus` caso `"nao-chegaram"`: `r.checkedInAt === null && hasDineIn(r)` → `r.checkedInAt === null`. JSDoc de `filterByStatus` e de `hasDineIn` reescritos (D1) — `hasDineIn` fica, marcada como predicado **da cozinha**, com aviso de não re-ligar ao filtro do caixa |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | **Cinco sítios** (eram cinco; +2 no Round 2; −2 na reversão de 2026-09-04). Remover o ramo `{#if dineIn} … {:else} <span class="takeout-dash">—</span> {/if}` (~958-985), deixando o `<button class="checkin-btn">` incondicional; remover `{@const dineIn = hasDineIn(r)}` (~923); remover `hasDineIn` do bloco de import de `$lib/caixaTable` (~24) — **import órfão quebra o `lint`/`check`**; `aria-label` do botão de ordenação → `Ordenar por chegada ou retirada` (~892); atualizar o comentário `<!-- Chegou? — checkbox para dine-in, traço para só-takeout (RSV-016) -->` (~958). **Não** tocar: **o texto `Chegou?` do `<th>` (~894) — revertido pela dona, fica byte a byte igual (D2)**; **`.td-chegou` `width: 6rem` (~1501) — D10 ficou sem objeto**; o comentário da linha de rascunho (~1190) — sem o rename, ele deixou de estar órfão; `FILTROS_STATUS` (D3); o conteúdo renderizado da linha `tr-walkin` (D4); a regra CSS `.takeout-dash` (D9); os `aria-label` do botão de check-in (D2) |

### Testes

| Arquivo | Mudança |
|---------|---------|
| `frontend/src/lib/caixaTable.test.ts` | **Dois** casos existentes afirmam o comportamento antigo e falham por desenho (R1-B1 — verificado no arquivo, não só o de ~204): (a) `"nao-chegaram" → exclui só-takeout (RSV-016)` (~204) vira `inclui só-takeout sem check-in`; (b) `"nao-chegaram" → inclui dine-in sem check-in (devendo e doação)` (~209) asserta `expect(r).toHaveLength(3)` — vira **4**, porque a fixture `soTakeout` (`r4`, `checkedInAt: null`) passa a entrar; o comentário inline que lista `r1/r3/r5` também precisa incluir `r4`. Acrescentar: take-out **com** `checkedInAt` continua fora do filtro; reserva sem itens (`items: []`) entra no filtro (edge case do `Analyst.md`: hoje `hasDineIn([]) === false` a excluía). Bloco `describe("hasDineIn")` **fica intacto** (a função não muda). Caso de regressão em `sortRows` (D6): linha só-take-out com `checkedInAt` ordena junto das dine-in |

### Documentação canônica

| Arquivo | Mudança |
|---------|---------|
| `docs/business-rules/almoco-fraterno/reservas.md` | **BR-ALM-RSV-013** (~94): significado de `checked_in_at` amplia para "entrega do pedido ao convidado — chegada presencial ou retirada de take-out". **BR-ALM-RSV-016** (~100): desmembrar em duas afirmações (D7) — permanece o 0 no contador da cozinha, cai a inferência de que take-out não tem check-in; nota `_(revisado 2026-09-04)_` + parêntese do que valia antes. **BR-ALM-RSV-015** (~98) **não muda** (D8) |
| `docs/business-rules/almoco-fraterno/caixa.md` | **BR-ALM-CXA-004** (~30): mantém a afirmação, ganha escopo explícito "contagens **da cozinha**" e a ressalva de que não implica ausência de check-in no caixa. **BR-ALM-CXA-005** (~36): o nome da coluna **não muda** (`Chegou?` — reversão da dona, D2); o que muda é que o controle passa a ser exibido em **toda** reserva sem exceção por categoria, e que o checkbox reflete chegada **ou** retirada. **BR-ALM-CXA-006** (~43): o chip `[Não chegaram]` passa a significar "tudo que ainda não fez check-in" (rótulo do chip inalterado — D3). Ambas com nota `_(revisado 2026-09-04)_`. **BR-ALM-CXA-007..011** (folha de take-out) **não mudam** |
| `docs/design.md` | **Um sítio** (o Round 1 tinha achado um segundo, que a reversão de 2026-09-04 tornou desnecessário). (a) Linha ~238 — `Nenhum indicador de presença necessário — reservas somente takeout … contribuem 0 para nao_chegaram_T automaticamente` → preservar a parte verdadeira (`nao_chegaram_T` de fato ignora take-out, e o bloco de fórmula das linhas 223-236 fica intocado) e remover a conclusão de que não há indicador a exibir. É seção da **visão da cozinha**: a correção é de escopo, não de conteúdo da fórmula. ~~(b) Linha ~437, §D8~~ — **caiu com a reversão de 2026-09-04.** Era blocker do Round 1 (R1-B2) **porque o rótulo mudava**: `**Colunas visíveis por linha (tabela desktop)**: nome · Chegou? (checkbox, checked_in_at != null) · …` ficaria contradizendo BR-ALM-CXA-005. Com o rótulo revertido, essa frase permanece **verdadeira palavra por palavra** — a coluna continua se chamando `Chegou?` e continua sendo um checkbox de `checked_in_at != null`; ela nunca chegou a mencionar a exceção por categoria. **Nenhuma edição necessária.** Registrado em vez de apagado para o Eval da Fase 5 não procurar uma edição que o plano prometia |
| `docs/journeys-caixa-feijoada.yaml` | R1-W1 — jornadas do caixa que **citam o texto das BRs revisadas** com `arquivo_origem` apontando para os arquivos do Passo 5/6; deixá-las intactas faz a citação divergir da fonte. **J02** (`Registrar check-in de convidado com reserva`, ~51): `job_to_be_done` "chegada física", a citação `BR-ALM-RSV-013 — checked_in_at registra timestamp de chegada física` e a citação `BR-ALM-CXA-005 — tabela exibe checkbox Chegou?` acompanham a redação nova. **J03** (`Desfazer check-in`, ~76): idem, o gesto passa a valer também para retirada. **J20** (`Filtrar reservas por Não chegaram`, ~449): as `pos_condicoes` já dizem "somente reservas com `checked_in_at = null`" — hoje isso está **errado** (o filtro exclui só-take-out) e passa a ficar **certo** com a feature; basta a citação de BR-ALM-CXA-006 refletir "dine-in ou take-out". Sem jornada nova: registrar retirada é a mesma J02 sob o significado ampliado |
| `docs/user-personas.md` | R1-W2 — linha ~146, "Fluxo típico" da persona **Caixa**: `2. Convidado chega → busca pelo nome → marca "Chegou?"` cita o rótulo antigo da coluna. Atualizar para o rótulo novo e cobrir os dois gestos (chegada para o salão / retirada de encomenda no balcão). `CLAUDE.md` lista `docs/user-personas.md` entre os buckets canônicos, então a divergência conta. **Não** criar persona nova — Caixa continua sendo a mesma persona, com um gesto a mais |
| `specs/STATE.md` | Entrada **AD-050** (próximo id livre, linha 8) registrando a reversão: qual inferência caiu, qual permanece, e a **supersessão explícita** do R2 de `specs/archive/2026-06-09-caixa-tabela/Architect.md` ("filtro *não chegaram* exclui só-takeout: sim", resolvido no Critic Round 1 em 2026-06-09). Atualizar a linha 8 (`Próxima entrada disponível: AD-050` → `AD-051`). **Arquivos em `specs/archive/` não são reescritos retroativamente** — a supersessão vive no AD (`Delta.md` §REMOVIDO) |

## Dependências entre passos

Feature rasa: a única cadeia real é *código antes do teste que o exercita*.

- **Passo 3** (Vitest de `caixaTable`) depende do **Passo 1** (`filterByStatus`) — o caso
  `exclui só-takeout` afirma o comportamento antigo e **falha por desenho** enquanto o
  Passo 1 não rodar. Inverter a ordem produz uma suíte vermelha que não significa nada.
- **Passo 4** (smoke e2e) depende dos **Passos 1 e 2** — o teste procura um botão que só
  existe depois da remoção do `{#if dineIn}`.
- **Passos 5, 6, 6b, 7 e 8** (documentação) não dependem de código para serem escritos, mas o
  `Analyst.md` os declara entregáveis: a feature **não está pronta** com o código verde e
  as BRs dizendo o contrário. Fazê-los por último é ordem de conveniência, não licença
  para omitir.
- **Passo 8** (AD-050 em `STATE.md`) depende dos Passos 5-7 e 6b apenas por coerência de
  redação — o AD cita as BRs revisadas.

Nenhum passo de backend, Firestore ou config. Nenhuma ordem imposta por rules, índice ou
env var.

## Paralelização

- **Passos 1 e 2 são independentes** — `caixaTable.ts` e `caixa/+page.svelte` são arquivos
  distintos, e a remoção do `{@const dineIn}` na página não depende da mudança no helper.
  Podem rodar concorrentes.
- **Passos 5, 6, 6b e 7 são independentes entre si** — `reservas.md`, `caixa.md`,
  (`journeys-caixa-feijoada.yaml` + `user-personas.md`) e `design.md`: quatro frentes, zero
  sobreposição de arquivo. O Passo 6b **cita** a redação decidida nos Passos 5 e 6, então
  escrevê-lo depois deles é ordem de conveniência (evita retrabalho de citação), não
  dependência técnica.
- **Passos 3 e 4 não podem começar antes de 1/2** (ver §Dependências).

**File locks a respeitar:**

- `caixa/+page.svelte` é tocado **só** pelo Passo 2. Nenhum outro passo abre esse arquivo —
  os **cinco** sítios de edição (import, `{@const}`, ramo `{#if}`, comentário da célula,
  `aria-label` de ordenação) ficam todos no mesmo passo justamente para não repartir um
  arquivo entre dois passos. Eram cinco antes do harden, subiram a sete no Round 2 (`width`
  por D10/R2-W4, comentário do rascunho por R2-N4) e voltaram a cinco com a reversão do
  rótulo em 2026-09-04 — que retirou o `<th>`, o `width` e o comentário do rascunho, e
  devolveu o `aria-label` de ordenação como sítio isolado.
- `caixaTable.ts` é tocado **só** pelo Passo 1; `caixaTable.test.ts` **só** pelo Passo 3.
- `specs/STATE.md` é tocado **só** pelo Passo 8 (duas edições: a linha 8 do contador de ids
  e a entrada AD-050 nova).
- `docs/journeys-caixa-feijoada.yaml` e `docs/user-personas.md` são tocados **só** pelo
  Passo 6b; `docs/design.md` **só** pelo Passo 7 (agora com dois sítios no mesmo passo, pelo
  mesmo motivo que os sete sítios de `+page.svelte` ficam no Passo 2).

## Riscos e questões em aberto

### Q-A1 — Rótulo do chip de filtro — **ENCERRADA (dona, 2026-09-04)**

Era: o chip acompanha a coluna (`Não chegaram/retiraram`) ou fica como está?
**Resposta: fica como está — `Não chegaram`, texto inalterado.** Só o comportamento por
trás do chip muda (passa a listar take-out ainda não retirado). Não há mais questão em
aberto para o gate manual, e o Critic/Eval **não** devem reabrir o ponto nem sugerir a
string alternativa. `FILTROS_STATUS` fica byte a byte igual (D3, tasks Passo 2).

### Riscos para o Critic (Fase 3) escrutinar

- **R1 — Regressão silenciosa na cozinha.** É o risco de maior consequência: se a mudança
  vazar para `naoChegaramPorTipo` (`cozinhaPreparo.ts:86`), o contador de panela passa a
  incluir marmita e a cozinha cozinha a mais. A rede que segura isso já existe —
  `cozinhaPreparo.test.ts:111,118` (`exclui reservas só-takeout`) — e **essas duas
  asserções continuam verdadeiras depois da feature**. Verificar: nenhum passo edita
  `cozinhaPreparo.ts` nem esses dois casos; se algum deles ficar vermelho, a mudança
  vazou. Este é o sensor de Q3.
- **R2 — Exatamente dois testes existentes falham por desenho, e só se as fixtures novas
  forem locais** _(corrigido no Round 1 — antes dizia "um teste"; qualificado no Round 2 —
  R2-B1)_. `caixaTable.test.ts:204` (`"nao-chegaram" → exclui só-takeout (RSV-016)`) afirma
  o comportamento revertido, e `caixaTable.test.ts:209` (`"nao-chegaram" → inclui dine-in
  sem check-in (devendo e doação)`) trava a contagem em `toHaveLength(3)`, que vira 4 quando
  a fixture `soTakeout` entra no filtro. Ambos previstos no Passo 3.

  **A regra "dois vermelhos" só vale sob a condição do Passo 3: os `const linhas`
  compartilhados dos dois `describe` ficam intocados e as fixtures novas vivem em arrays
  locais ao `it`.** Se o Coder anexar as fixtures novas aos arrays compartilhados, ~9
  asserções caem por aritmética de tamanho (incluindo os seis testes de `sortRows`, que esta
  feature não toca) e a contagem prescrita `3 → 4` também fica errada. Nesse cenário a
  cascata de vermelhos **não** significa que o Passo 1 está errado — significa que as
  fixtures foram para o lugar errado.

  Diagnóstico para o Coder ao rodar `just test-web` entre os Passos 1 e 3: **dois** vermelhos,
  ambos em `describe("filterByStatus")`, são o esperado. Vermelho em `describe("sortRows")`
  ou em `describe("hasDineIn")` = fixture no array compartilhado (voltar e localizar).
  **Qualquer** vermelho em `cozinhaPreparo.test.ts` = a mudança vazou para a cozinha (R1) —
  esse sim é motivo para parar e investigar.
- **R3 — Import órfão quebra `lint`/`check`.** Removido o `{@const dineIn}`, `hasDineIn`
  fica importado e não usado em `caixa/+page.svelte`. `npm run lint`/`check` acusam.
  Está no Passo 2, mas é o esquecimento típico de uma remoção de ramo.
- **R4 — Escopo de linha no e2e / strict mode.** A tabela do caixa tem sempre a linha
  permanente de walk-in além das reservas, e `getByRole("button", { name: "Registrar
  check-in" })` sem escopo pode casar múltiplas linhas assim que houver mais de uma reserva
  pendente — precisamente o cenário do happy-path 2. Escopar por
  `getByRole("row").filter({ hasText: <nome> })`, como `caixa-tabela.test.ts:203` já faz.
- **R5 — Coverage `src/lib` (threshold 70).** `filterByStatus` fica com **menos** ramos e
  `caixaTable.test.ts` ganha casos: a direção é favorável. Confirmar mesmo assim no
  fechamento, já que o threshold é gate de CI.
- **R6 — Divergência de leitura entre `Delta.md` e o código, resolvida em D4.** O Delta
  descreve a célula do walk-in virando acionável; no código há duas "linhas de walk-in" e a
  do rascunho não tem reserva para alternar. D4 documenta a leitura adotada. **Se o Critic
  discordar, é discussão de leitura do Delta — não de implementação.**
- **R7 — Não reabrir o cancelamento (D8).** BR-ALM-RSV-015 fica intocada por decisão
  explícita da dona. O Critic **não** deve tratar o efeito derivado ("take-out retirado não
  se cancela") como trade-off por resolver, nem propor exceção. Ponto deliberadamente
  aberto, registrado em `Analyst.md` §Pontos em aberto para revisão **depois** do primeiro
  evento real.

### Riscos investigados e descartados

- **Janela de edição vs. retirada tardia.** `docs/design.md:455` diz que o caixa fica
  aberto para retiradas de take-out "1–2 dias depois" do evento, e `SetCheckin` passa por
  `checkEditWindow`. Conferido: a janela é `editWindowDays = 90`
  (`backend/internal/almoco/service.go:24`), com piso `hoje-90d` em TZ Toronto. Uma
  retirada 1–2 dias após o evento cai folgadamente dentro. **Sem risco** — mas era o único
  ponto onde o caso de uso novo poderia bater num gate de backend, então fica registrado
  como verificado, não como suposto.
- **Strict mode dos e2e existentes que já usam o seletor de check-in sem escopo**
  (verificado no Round 1 do harden). `caixa.test.ts:242` e `:260` fazem
  `expect(page.getByRole("button", { name: "Desfazer check-in" })).toBeVisible()` **sem
  escopo de linha** — um `toBeVisible()` ambíguo estoura strict mode (L-014). O risco seria
  a feature fazer aparecer um botão onde antes havia `—`. Conferido arquivo a arquivo: dos
  e2e que navegam para `/almoco/caixa` (`caixa.test.ts`, `caixa-tabela.test.ts`,
  `caixa-split.test.ts`, `caixa-produtos-inline.test.ts`, `divisao.test.ts`), **todos**
  semeiam exclusivamente `categoria: "adulto"` — já renderizavam botão, e a contagem de
  botões por página não muda. O único e2e que semeia take-out (`folha-takeout.test.ts`,
  `categoria: "pote"`) navega só para `/almoco/folha-takeout`, que esta feature não toca.
  Somado a D4 (a linha permanente de rascunho **não** ganha botão), o "Done" do Passo 4
  ("os e2e do caixa passam sem edição") se sustenta.
- **Contrato `Reserva` / `RawReserva`.** Nenhum campo entra ou sai; `realtime/reservas.ts`,
  `identidadeReservas.ts` e `apagar.ts` não são tocados.
- **`specs/ROADMAP.md`.** Grepado por `takeout` / `check-in`: nenhuma entrada corresponde a
  esta feature, então não há item a mover de ROADMAP para STATE no Passo 8.
- **Cobertura Vitest.** `frontend/vite.config.ts` fixa `thresholds.lines: 70` sobre
  `include: ["src/lib/**"]` — R5 está correto quanto ao gate; a direção continua favorável
  (menos ramos em `filterByStatus`, mais casos em `caixaTable.test.ts`).
- **Concorrência entre dois caixas.** Última escrita vence e ambas as telas convergem pelo
  `onSnapshot` — mesmo comportamento de hoje para dine-in, sem caminho novo
  (`Analyst.md` §Edge cases).

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente — **nada a encaixar: zero
      backend.** Verificado no código (`SetCheckin`/`UnsetCheckin` sem gate de categoria),
      não aceito por citação do `Analyst.md`
- [x] Contrato de API definido antes de qualquer código — **inalterado**, os dois endpoints
      existentes tabelados em §Contrato
- [x] Mudança de Firestore identificada — **explicitamente nenhuma**: sem coleção, sem
      campo, sem índice, sem `firestore.rules`, sem backfill
- [x] Auth + checagem de role antes de I/O incluídas no plano — já vigentes
      (`requireAlmoco` antes do `RunTransaction`), inalteradas
- [x] Mutação com audit usa batch/transaction — `SetCheckin`/`UnsetCheckin` já são
      `RunTransaction` com `audit.Data` no mesmo escopo (AD-002); **nenhum passo os toca**,
      logo o invariante não pode regredir
- [x] CORS considerado — nenhuma origem nova
- [x] Plano de teste cobre a mudança na camada certa: helper puro em Vitest (Passo 3),
      fiação e render em Playwright (Passo 4). **Sem teste de backend novo** — nenhuma
      linha de Go muda; escrever um teste Go aqui testaria código não tocado
- [x] Smoke e2e decidido explicitamente — **aplica**, arquivo novo, 3 happy-paths, matriz
      de guards deliberadamente **não** replicada (nenhum guard muda)
- [x] Nenhum passo modifica vários arquivos não relacionados — um arquivo por passo; os
      sete sítios de `caixa/+page.svelte` ficam juntos no Passo 2 por serem o mesmo arquivo
- [x] Oportunidades de paralelização e file locks declarados — §Paralelização
- [x] Frontend: guards reativos com `if (browser)`, ordem do logout, store subscribe-only —
      **não aplicável**: sem rota nova, sem guard novo, sem store novo, sem `goto()` novo.
      Nenhum `$:`/`$derived` de navegação é tocado
- [x] pt-BR em mensagens de erro retornadas — inalteradas; as strings novas de UI
      é pt-BR. Após a reversão de 2026-09-04 sobrou **uma só**:
      `Ordenar por chegada ou retirada` (o `<th>` voltou a `Chegou?`, texto já existente)
- [x] Documentação canônica sincronizada com o comportamento (AD-020 / `CLAUDE.md`) —
      **6 arquivos** em §Arquivos a modificar (`reservas.md`, `caixa.md`, `design.md`,
      `journeys-caixa-feijoada.yaml`, `user-personas.md`, `STATE.md`), com forma da nota de
      reversão fixada em D7. Contagem corrigida no Round 1 do harden (eram 4) e o **escopo
      dentro de cada arquivo** reduzido pela reversão de 2026-09-04: caíram todos os sítios
      que existiam só para acompanhar o rename da coluna; sobraram os **semânticos** — o
      significado de `checked_in_at`, o alcance do filtro e a ausência de exceção por
      categoria. **Entregável, não opcional**
- [x] Reversão rastreada até a origem — AD-050 registra a supersessão do R2 de
      `specs/archive/2026-06-09-caixa-tabela/Architect.md`, sem reescrever o arquivo
      arquivado
