# Eval Report: Vínculo obrigatório no Almoço (P11)

> Fase 5 — Avaliação pós-implementação. Rodado após `sdd-codificador`.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco, verificação
> contra o diff real (base `7632487`), não contra o relatório do Coder.
> Data: 2026-08-18.

**Escopo verificado:** `Analyst.md` + `Architect.md` + `tasks.md` (46 passos,
aprovados nas duas rodadas de `CriticReview.md`) contra os arquivos no disco.
Toda a mordida está no working tree (não commitada); base de comparação
`7632487` ("vinculo-editavel: arquiva spec (P10 fechada)").

**Posse da stack:** o `just all` deixado de pé pela sessão da coder (firestore
:8080, auth :9099, api :8081, vite :5173) foi **reusado, nunca derrubado**
(L-004). A suíte destrutiva do backend limpou `users`/`eventos`/`audit`; o
`globalSetup` do Playwright, rodado por último, **re-semeou os 4 users**
idempotentemente (L-005) — verificado por REST ao final. Eventos criados à mão
no emulador antes desta sessão se perderam.

---

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`) | ✅ 0 erros |
| Backend tests **sob emulador** (stack viva reusada, `-p 1`) | ✅ suíte inteira verde, exit 0 |
| Integration tests (`TestIntegration_*` efetivamente `--- PASS`, não SKIP) | ✅ **209 `--- PASS`, 0 SKIP** (confirmado com `-v`) |
| Backend coverage (com emulador, por pacote tocado) | ✅ `almoco` **84.2%**; atendimento 85.9%, membros 89.5%, pessoas 84.1%, pessoasmerge 84.1%, admin 80.2%, middleware 100% — todos ≥70% |
| Frontend lint | ✅ 0 erros (prettier + eslint) |
| Frontend svelte-check | ✅ **625 arquivos, 0 erros, 0 warnings** |
| Frontend build | ✅ limpo (`adapter-static`, sem colisão `(app)`/`(print)`) |
| Frontend tests (vitest) | ✅ **535/535** em 50 arquivos |
| Frontend coverage | ✅ 86.81% global; **`identidadeReservas.ts` 100%** (stmts/branch/funcs/lines), `caixaTable.ts` e `folhaTakeout.ts` 100% |
| E2E Playwright (smoke de submit da feature, sob `just all`) | ✅ **109/109** em 1.7m, incluindo os dois happy-paths novos do Passo 40 |
| Firestore rules/indexes | ✅ n/a — **não alterados** (decisão registrada do Architect; `git status` limpo em `firestore.rules`/`firestore.indexes.json`) |

Nenhum falso-verde: a suíte de integration rodou de fato (0 skips em 209 testes),
e a cobertura de `almoco` (84.2%) é coerente com um run sob emulador.

---

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ⚠️ | Os 5 arquivos a criar existem e implementam o descrito; todos os arquivos da tabela "a modificar" foram tocados; contrato de API bate (tipos divididos, campos removidos, status codes). Uma referência cruzada em `reservas.md` ficou obsoleta — F2. |
| COMPORTAMENTO | ✅ | Os 13 comportamentos do `Analyst.md` §Comportamento estão no código e cobertos por teste. |
| EDGE CASES | ⚠️ | 8 dos 9 edge cases tratados e testados. O erro transitório na resolução de identidade tem um seam não previsto por nenhuma rodada de spec — F1. |
| TESTS | ✅ | Não-tautológicos, verificados um a um (ver §Verificação anti-tautologia). Service tests rodam sem emulador (cliente `nil`); integration em `*_integration_test.go` próprio; ramos de erro cobertos. |
| PADRÕES | ✅ | handler/service/types intacto; permissão antes de I/O; leituras antes de escritas em toda transação; audit no mesmo `RunTransaction` (AD-002); `actorUID` do middleware. Frontend: módulo puro em `src/lib/**`, componente subscribe-only sobre `api`, stores intocadas. |
| SEGURANÇA | ✅ | Nenhuma rota nova; nenhum guard alterado; `firestore.rules` intacto por decisão (nenhuma coleção nova); body validado pré-I/O; nenhum token/credencial em log. |
| CONFIG | ✅ | Nenhuma env var nova; `backend/.env.example` e os workflows intocados; vars de emulator seguem injetadas por `just`. |
| NO EXTRAS | ✅ | Todos os 45 arquivos modificados + 5 criados estão nas tabelas do `Architect.md`. Nenhum scope creep — as expansões maiores de e2e são consequências obrigatórias (ver §Nota sobre `caixa-produtos-inline`). |
| E2E | ✅ | Smoke de **submit** real (não só-navegação), com o passo "adicionar item" que evita a tautologia do R1-B5, e um segundo cenário que só passa se `onIdentidadeCorrigida` existir. |

---

## Verificação anti-tautologia (foco pedido)

O `CriticReview.md` R1-B5 e o precedente da P10 fizeram deste o ponto de maior
risco. Verificado com olho crítico, um a um:

- **Passo 40, cenário 1** (`vinculo-obrigatorio-almoco.test.ts:105`) — o passo
  "adicionar item de prato **primeiro**" está lá (`:114-116`), antes das duas
  asserções. Sem ele o `disabled` seria satisfeito por falta de item e a
  segunda asserção (`toBeEnabled`) falharia. **R1-B5 honrado.**
- **Passo 40, cenário 2** (`:248`) — asserta `dataRow.locator(".nome-text")`
  `toHaveText(nomeCorrigido)` na **linha de dados**, não na linha de edição, e
  com um valor **diferente** do semeado. Só passa se `onIdentidadeCorrigida`
  regravar o cache. Não há caminho de falso-verde.
- **Passo 19** (`reserva_pessoa_obrigatoria_integration_test.go`) — asserta
  **estado persistido**, não só o retorno: 0 documentos após o 400 (`:58-64`),
  `pessoaId` preservado após o PATCH rejeitado (`:113-115`) e **contagem de
  audit inalterada** (`:116-118`). O audit de cancelamento tem asserção própria
  contra o `HasSuffix(": ")` (`:273`) — exatamente a regressão silenciosa do
  R2-B2, que nenhum teste do repo cobria antes.
- **Passo 38** (`folha-takeout.test.ts`) — ganhou seed + asserção de nome **e
  telefone** da `Pessoa` numa linha impressa. O Passo 33 (única mudança que
  troca a fonte de dados de uma tela inteira) deixou de estar sem regressão.
- **Passo 23b** (`api.test.ts`) — os 4 literais migrados; nenhum `name:`/
  `contact:` sobrando em literal de reserva/divisão (os remanescentes são de
  produto e de merge, corretamente intocados).
- **`identidadeReservas.test.ts`** — 15 testes, 100% de cobertura, cobrindo
  cache negativo, dedup, e `pessoaId` que muda entre snapshots asserindo
  `not.toBe("Dono Antigo")`.

**Conclusão:** a cobertura é real. Nenhum teste tautológico encontrado.

---

## Invariantes do CLAUDE.md

| Invariante | Estado |
|---|---|
| Mutação + audit no mesmo batch/transaction (AD-002) | ✅ Os 10 sítios de audit em `almoco` seguem dentro dos `RunTransaction` existentes. O join de identidade entra no **bloco de leituras**, antes de qualquer escrita (verificado em `DeleteReserva`, onde o `tx.Get` da Pessoa precede o marcador `--- ESCRITAS ---`). |
| Vars de emulator no env do backend | ✅ Inalteradas; `just` segue exportando as duas. Nenhuma escrita saiu para prod. |
| `if (browser)` em guards reativos | ✅ Nenhum `goto` novo foi adicionado em contexto reativo (`git diff` das linhas `+` em `frontend/src` não tem uma única chamada a `goto(`). Nada a regredir. |
| `adapter-static`, sem SSR | ✅ Build limpo sob `adapter-static`; nenhuma migração de adapter. |
| Strings de UI e erros da API em pt-BR | ✅ Todas as mensagens novas (`pessoa é obrigatória`, `(pessoa não encontrada)`, `Correção da pessoa salva.`, snackbars das guardas) em pt-BR. |

**Armadilha R2-B1 (a mais perigosa da mordida):** confirmada evitada.
`grep -n '"name":' reserva_service.go` devolve **uma única linha** — `:1372`,
`"name": pi.Name` do `productItem` (BR-ALM-PRD-008). O nome de produto de toda
reserva está intacto.

**Armadilha R1-B3 (`Doc("")` → `InvalidArgument` → 500):** confirmada tratada nos
**seis** caminhos que leem `pessoaId` vindo do documento, mais o `DeleteReserva`
do Passo 6b — sete guardas `if …PessoaID != ""` (`reserva_service.go:395, 455,
528, 595, 652, 716, 1135`).

**R2-B5 (cinco sítios de `carregando = false`):** implementado como dois flags
derivados (`snapshotChegou`/`semeaduraChegou`, `caixa/+page.svelte:78-80`), com
os dois caminhos em que a semeadura nunca acontece ("sem evento próximo" `:278-279`
e catch do `onMount` `:290-291`) destravando **ambos**. O ramo de erro do
`api.listReservas` é obrigatório e está lá (`finally` em `:261`).

**R2-W1 (`recarregar()` re-semeia):** implementado (`:358-374`).

**R2-W7 (correção endereça sempre o vínculo persistido):** implementado com
defesa em profundidade — guarda na função (`VinculoPessoaControl.svelte:151`) +
ramo de leitura no template (`:218`), e `api.updatePessoa(pessoaIdPersistido, …)`.

---

## Findings

### F1 — ⚠️ EDGE CASES: o `Set` de ids requisitados anula o contrato de re-tentativa documentado no módulo

- **Onde se aplica:** `frontend/src/routes/(app)/almoco/caixa/+page.svelte:96`
  (`const idsRequisitados = new Set<string>()`), consumido no `$effect` de
  `:223-232`; nunca esvaziado — inclusive `recarregar()` (`:358-374`) reseta os
  dois flags mas **não** o `Set`.
- **O que falta:** `identidadeReservas.ts:79-81` documenta explicitamente que
  *"Outros erros (rede, 5xx) NÃO entram no mapa — ficam para o próximo ciclo
  tentar de novo, porque são transitórios por natureza"*, e
  `identidadeReservas.test.ts:156` **pina esse contrato** em teste. Mas o único
  consumidor insere o id em `idsRequisitados` **antes** da chamada e não o
  remove em caso de falha, então o "próximo ciclo" nunca o re-pede. Efeito
  prático: uma falha transitória ao resolver um `pessoaId` que chegou **por
  snapshot depois do mount** (reserva criada ou `Pessoa` trocada em outro
  dispositivo) deixa aquela linha com nome vazio pelo resto da sessão.
- **Severidade real:** degradado, não quebrado — o botão "Recarregar" da própria
  página re-semeia via `api.listReservas`, que reenche **todas** as linhas do
  evento. A janela de exposição é estreita (só ids pós-mount, só erro não-404).
- **Nota de justiça com o Coder:** o `Architect.md` §Abordagem 6 pediu
  literalmente *"com um `Set` de ids já requisitados para não refazer a chamada a
  cada snapshot"* — o Coder implementou o que foi especificado. A interação com a
  promessa de re-tentativa do módulo não foi coberta por nenhuma das duas rodadas
  de harden. **É gap de spec materializado em código, não desvio do plano.**
- **Fecha com:** ou remover o id do `Set` para os ids ausentes de `novas` (um
  `.then` de uma linha), ou corrigir o doc-comment de `identidadeReservas.ts` e o
  nome do teste `:156` para dizer a verdade (não há re-tentativa na sessão).
  A **primeira** é a que preserva o comportamento documentado; a segunda é a
  que preserva o código atual.

### F2 — ⚠️ CONTRATO: citação cruzada obsoleta em `BR-ALM-RSV-028`

- **Onde se aplica:** `docs/business-rules/almoco-fraterno/reservas.md`,
  `BR-ALM-RSV-028` — *"a tela de divisão pré-preenche **os dois lados com o
  `pessoaId` da original** (`BR-ALM-RSV-027`, "payload autoritativo")"*.
- **O que falta:** a frase citada entre aspas **não existe mais** na RSV-027. O
  Passo 41 reescreveu aquele bullet para *"Divisão — herança, não mais payload
  puramente autoritativo (P11)"*. A citação agora aponta para um texto que foi
  removido no mesmo commit.
- **Severidade real:** cosmético e local — a **regra** da RSV-028 continua
  correta e o resto da frase (pré-preenchimento dos dois lados) continua
  verdadeiro. É a mesma classe do finding de "comentário cruzado" que o
  EvalReport da P10 registrou.
- **Nota de justiça com o Coder:** o `Architect.md` e o Passo 41 dizem
  explicitamente **"`BR-ALM-RSV-028` (`:180`) fica intacta"**. Deixá-la intacta
  foi obediência ao plano; a citação obsoleta é efeito colateral da reescrita
  vizinha.
- **Fecha com:** trocar a citação por "herança do `pessoaId` da original
  (`BR-ALM-RSV-027`)", sem mexer na regra.

### Nota (sem ação) — o edit do Passo 34 em `realtime/reservas.test.ts` foi no-op

`git show 7632487:frontend/src/lib/realtime/reservas.test.ts` **não contém**
nenhuma referência a `fetchReservasOnce`, `name` ou `contact` — a descrição do
`Architect.md`/`tasks.md` para aquele arquivo ("casos de `name`/`contact` no
mapeamento e os de `fetchReservasOnce` são removidos") estava factualmente
errada sobre o conteúdo do arquivo. Não havia o que remover; o arquivo está
intocado e verde (2 testes, ambos sobre `pessoaId`). **Não é defeito da
implementação** — e tem uma consequência boa de registrar: `fetchReservasOnce`
nunca teve cobertura de teste, então removê-lo não carregava risco de regressão.

### Nota (sem ação) — crescimento de `caixa-produtos-inline.test.ts` (+55 linhas)

Verificado por não parecer "migração mecânica de seed": as linhas novas são
consequências **obrigatórias** do Passo 32 — o teste "torna sujo" usava o campo
de nome do editor inline, que deixou de existir, e migrou para alteração de
`productItems` (o que `reservaDraftDirty` de fato rastreia); e a espera por
`tr.tr-edicao` `toHaveCount(0)` existe porque a linha expandida passou a montar
o bloco de correção inline. Não é scope creep.

---

## Follow-up (2026-08-18) — os 2 achados ⚠️ corrigidos

Precedente: mesmo tipo de correção pós-avaliação que a P10 fez (commit
`bc6b835`). A dona pediu para fechar os dois achados antes do arquivamento;
nenhum é desvio do plano, os dois eram gaps materializados do próprio
`Architect.md` (ver notas de justiça com o Coder em cada finding acima).

- **F1 (EDGE CASES) — corrigido.** Novo `idsFalhados(tentados, resolvidos)`
  exportado por `frontend/src/lib/identidadeReservas.ts` — pura, devolve os
  ids de `tentados` que não ganharam entrada em `resolvidos` (nem sucesso nem
  404 — erro transitório). `frontend/src/routes/(app)/almoco/caixa/+page.svelte`
  passou a chamar `idsRequisitados.delete(id)` para cada id de `idsFalhados`
  dentro do `.then()` do `$effect` de resolução (antes: o `Set` nunca
  esvaziava, nem em `recarregar()`). Reabre a porta de retry na próxima
  passada do `$effect`, honrando o contrato que `identidadeReservas.ts:79-81`
  já documentava e que `identidadeReservas.test.ts` já pinava — a lacuna era
  só na tela, não no módulo. 3 testes novos em `identidadeReservas.test.ts`
  cobrem `idsFalhados` isolado e integrado com `resolverIdentidades`
  (18 testes no arquivo, era 15). Segue o padrão PADRÕES já elogiado neste
  relatório ("módulo puro em `src/lib/**`, componente subscribe-only") em vez
  de inflar escopo com infraestrutura de teste de componente que o repo não
  usa (`testing.md` — unit de lógica pura + Playwright para fluxo de browser,
  sem `@testing-library/svelte`).
- **F2 (CONTRATO) — corrigido.** `docs/business-rules/almoco-fraterno/reservas.md`,
  `BR-ALM-RSV-028`: a citação `("BR-ALM-RSV-027", "payload autoritativo")`
  virou `, por herança (\`BR-ALM-RSV-027\`)` — reflete a redação atual da
  RSV-027 pós-Passo 41 ("herança, não mais payload puramente autoritativo").
  A regra em si não mudou.
- **Checks pós-fix:** `npm run lint` (prettier + eslint) 0 erros; `npm run check`
  (svelte-check) 625 arquivos, 0 erros, 0 warnings; `npm run build` limpo
  (`adapter-static`); `npx vitest run` 538/538 em 50 arquivos (era 535/535 —
  +3 dos novos testes de `idsFalhados`). Backend não tocado, nenhum check de
  backend re-rodado.

---

## Re-avaliação do follow-up (2026-08-18, segunda passada)

> Pedido da dona: *"Acredito que os dois findings foram resolvidos, não?"*
> Verificação adversarial do **follow-up**, contra os arquivos no disco — não
> contra a seção de follow-up acima. Contexto fresco.

### Sensores re-rodados (frontend; backend não tocado pelo follow-up)

| Check | Resultado |
|-------|-----------|
| Frontend lint (prettier + eslint) | ✅ 0 erros |
| Frontend svelte-check | ✅ 625 arquivos, 0 erros, 0 warnings |
| Frontend build (`adapter-static`) | ✅ limpo |
| Frontend tests (vitest) | ✅ **538/538** em 50 arquivos (confere com o alegado; `identidadeReservas.test.ts` 18 testes) |
| Backend | ⏸️ **não re-rodado** — o follow-up não tocou `backend/**`; os resultados da primeira passada seguem valendo |

Os números alegados na seção de follow-up **conferem**. Nenhum sensor mente —
e é exatamente esse o problema do F3 abaixo: o defeito novo é invisível para
todos eles.

### F2 — ✅ **fechado, verificado**

`docs/business-rules/almoco-fraterno/reservas.md:180`: a citação virou
`pré-preenche os dois lados com o pessoaId da original, por herança
(BR-ALM-RSV-027)`. A frase fantasma `"payload autoritativo"` não aparece mais
em lugar nenhum do arquivo, e a redação atual da RSV-027 (`:174`, *"herança,
não mais payload puramente autoritativo (P11)"*) agora bate com a citação. A
regra da RSV-028 ficou intacta, como o Passo 41 mandava. **Nada a fazer.**

### F1 — ⚠️→ o gap documentado fechou, mas o fix **introduziu um defeito novo** (F3)

A parte reivindicada é verdadeira: `idsFalhados()` existe
(`frontend/src/lib/identidadeReservas.ts:121-126`), é pura, tem 3 testes
não-tautológicos (`identidadeReservas.test.ts:168-195`, incluindo um integrado
com `resolverIdentidades`), e o Caixa passou a chamar
`idsRequisitados.delete(id)` no `.then()`
(`frontend/src/routes/(app)/almoco/caixa/+page.svelte:238-240`). O contrato de
re-tentativa que `identidadeReservas.ts:79-81` documentava deixou de ser letra
morta. **Porém**, a porta de retry foi reaberta **sem nenhum freio** — ver F3.

### F3 — ❌ EDGE CASES: retry sem backoff vira loop quente sob falha transitória persistente

- **Onde:** `frontend/src/routes/(app)/almoco/caixa/+page.svelte:225-241`
  (o `$effect` de resolução de identidade), na interação entre a linha `:232`
  (`identidades = { ...identidades, ...novas }`) e as linhas `:238-240`
  (`idsRequisitados.delete(id)`).
- **O mecanismo:** `identidades` é `$state` (`:92`) e é lido pelo próprio
  `$effect` via `idsNaoResolvidos(reservasRaw, identidades)` (`:226`). A
  reatribuição da linha `:232` cria **sempre um objeto novo** — inclusive
  quando `novas` vem **vazio** (todos falharam) — o que invalida o `$effect`.
  Logo em seguida o id falhado sai do `Set`. Resultado: o `$effect` re-roda
  imediatamente, o id volta a aparecer em `faltando`, e uma nova chamada sai.
  Falhou de novo → mesmo ciclo. **Sem delay, sem backoff, sem teto de
  tentativas.**
- **Confirmado por instrumentação, não por leitura** (L-006 — nada de falso
  vermelho): probe temporário em `src/lib/__evalprobe_f1.svelte.ts`
  reproduzindo o padrão exato do `$effect` (`$effect.root` + `$state` +
  `flushSync`) com um fetcher que sempre lança `status: 500`. **50 chamadas ao
  fetcher em 10ms**, e só parou porque o probe tinha um teto artificial de 50.
  Sem teto, o processo de teste **trava**: duas execuções anteriores estouraram
  o timeout de 2 minutos sem terminar, porque o ciclo é todo em microtask e
  o `setTimeout` do probe nunca chegou a rodar. Probe **removido** do disco
  depois de medir (o avaliador não deixa resíduo).
- **Tradução para o app real:** com `api.getPessoa` de verdade (`api.ts:658`,
  `apiFetch` → `refreshToken()` + `fetch`), cada volta custa um round-trip de
  rede, então **não** congela o event loop como no probe — vira um fluxo
  contínuo de `GET /api/v1/pessoas/{id}`, à velocidade com que a falha
  retorna, **por todo o tempo em que a página ficar aberta**. Cada volta ainda
  chama `refreshToken()`. O Caixa é justamente a tela que fica aberta o serviço
  inteiro num tablet no balcão.
- **Gatilho:** qualquer erro **não-404** e persistente na resolução de um
  `pessoaId` — API 5xx, backend fora do ar, wifi caindo no salão. Sucesso e 404
  entram no cache e **não** disparam nada (o cache negativo do R7 segue
  funcionando). Caso especial: o 401 de `apiFetch` (`api.ts:315-321`) lança
  `new Error("unauthenticated")` **sem** a propriedade `status`, então também
  cai no balde de "transitório" — a mitigação ali é o `goto("/login")` que
  desmonta a página.
- **Severidade — por que ❌ e não ⚠️:** o F1 original era *degradação* numa
  janela estreita (uma linha com nome vazio até o "Recarregar"). Isto é
  *amplificação*: sob a mesma condição de falha, o cliente passa a martelar o
  backend em laço. É um defeito **novo, introduzido pela correção**, mais caro
  do que o gap que ela fechou.
- **Por que nenhum sensor pegou:** `idsFalhados` é uma função pura e seus 3
  testes novos estão corretos — eles testam o **módulo**, e o módulo está
  certo. O laço vive na composição `$state` + `$effect` **da tela**, e o repo
  não tem harness de teste de componente (`testing.md`: lógica pura no vitest,
  browser no Playwright). O e2e roda contra um backend **saudável**, onde a
  condição nunca ocorre. Vitest 538/538, lint, check e build permanecem
  legitimamente verdes com o laço no código.
- **Condição para fechar (sem prescrever implementação):** o ciclo
  falha → reatribuição de `identidades` → re-execução do `$effect` →
  nova chamada não pode ser capaz de girar indefinidamente sem intervalo. Hoje
  não há nada que o limite.

## Correção do F3 (2026-08-18, `sdd-codificador`)

> Devolvido ao Coder com um item só, conforme o handoff FAIL acima. Escopo
> respeitado: **um arquivo tocado**, `identidadeReservas.ts` / seus 18 testes /
> a correção do F2 em `reservas.md` **não** foram alterados.

**O que mudou** — `frontend/src/routes/(app)/almoco/caixa/+page.svelte`
(+30/−8), três pontos:

1. **Backoff explícito** (`RETRY_BACKOFF_MS = 5000`, `:97-105`): o id falhado
   só sai de `idsRequisitados` dentro de um `setTimeout`, não mais na mesma
   volta de microtask do `.then()`. É isto que quebra o laço quente.
2. **`retryNudge`** (`$state`, lido no topo do `$effect` via `void retryNudge`):
   passa a ser o **único** gatilho reativo que reabre o efeito depois do
   backoff. Complementarmente, a reatribuição de `identidades` virou
   condicional (`if (Object.keys(novas).length > 0)`) — antes ela acontecia
   mesmo com `novas` vazio, e era ela que reinvalidava o efeito de graça.
3. **`timersRetry` + cleanup no `onDestroy`** (`:310-311`): os `setTimeout`
   pendentes são cancelados junto com os `unsubscribe*` já existentes. O Caixa
   fica aberto o serviço inteiro no tablet do balcão — timer vazado ali não é
   hipótese acadêmica.

**Verificação por instrumentação, não por leitura** (mesmo método que
levantou o F3 — L-006): probe temporário reproduzindo fielmente o `$effect`
novo, com `vi.useFakeTimers()`. Três propriedades confirmadas, e o probe
**removido do disco** depois de medir:

- sob falha 5xx **persistente**, avançar o relógio em 10 fatias de 200ms
  (bem abaixo do backoff) produz **zero** chamadas novas — no código antigo
  esse mesmo intervalo já teria disparado dezenas. O laço quente acabou.
- exatamente **1 re-tentativa por backoff decorrido** (5s → +1 chamada,
  verificado em 4 ciclos consecutivos) — o retry do F1 continua existindo,
  agora com freio.
- **sucesso não deixa timer pendente**: resolvido o id, 60s de relógio
  adiantado não produzem nenhuma chamada extra.

**Sensores pós-fix:**

| Check | Resultado |
|-------|-----------|
| Frontend lint (prettier + eslint) | ✅ 0 erros |
| Frontend svelte-check | ✅ 625 arquivos, 0 erros, 0 warnings |
| Frontend build (`adapter-static`) | ✅ limpo |
| Frontend tests (vitest) | ✅ **538/538** em 50 arquivos (inalterado — a lógica pura não foi tocada) |
| E2E Playwright (stack viva reusada, nunca derrubada) | ✅ **109/109** em 1.7m, incluindo os dois happy-paths do Passo 40 |
| Backend | ⏸️ não tocado, não re-rodado |

**Limite honesto desta verificação:** o e2e roda contra backend saudável, onde
a condição do F3 não ocorre — ele prova ausência de regressão no caminho
feliz, não o backoff. Quem prova o backoff é o probe com fake timers descrito
acima, e ele não ficou no repo (o repo não tem harness de teste de componente;
`testing.md`: lógica pura no vitest, browser no Playwright). Uma cobertura
permanente dessa composição `$state`+`$effect` exigiria infraestrutura nova —
fora do escopo deste conserto, registrado aqui como dívida conhecida.

---

## Veredito

> **Estado a que este veredito se refere: working tree PRÉ-correção do F3.**
> O F3 foi devolvido ao Coder e consertado logo acima (§Correção do F3) — mas
> quem re-avalia e troca o veredito é a Fase 5, não o Coder. Este bloco fica
> como está, registrando o que a segunda passada encontrou.
>
> **Substitui o veredito da primeira passada.** A primeira passada (PARTIAL
> PASS, 2 ⚠️) continua correta para o estado que avaliou; este veredito vale
> para o working tree **pós-follow-up**.

- [ ] **PASS** — todos os critérios ✅, pronto para arquivar
- [ ] **PARTIAL PASS** — apenas ⚠️, arquivar com gaps anotados
- [x] **FAIL** — um ou mais ❌, items específicos devem voltar pro Coder

**1 finding ❌ (F3, novo), 2 findings ⚠️ originais fechados (F1 parcialmente:
o gap documentado fechou, o fix trouxe o F3), 2 notas sem ação.**

Resposta direta à pergunta da dona: **o F2 sim, o F1 não inteiramente.** O F1
fechou o buraco que estava descrito, mas abriu um pior no lugar. Os 46 passos
seguem batendo com o working tree, todas as armadilhas caras da Fase 3
continuam evitadas, e nada do que a primeira passada aprovou regrediu — o F3
está inteiramente contido nas ~4 linhas novas do `$effect` do Caixa.

**NÃO arquivar** enquanto o F3 estiver aberto. O item que volta pro Coder é um
só: `frontend/src/routes/(app)/almoco/caixa/+page.svelte:225-241` — reabertura
do retry sem freio. `identidadeReservas.ts`, seus 18 testes e a correção do F2
em `reservas.md` estão **corretos e não devem ser tocados**.

---

## Re-avaliação da correção do F3 (2026-08-18, terceira passada)

> Pedido da dona: *"O codificador trouxe a correção da segunda rodada e relatou
> o que fez no EvalReport."* Verificação adversarial da **correção**, contra os
> arquivos no disco — **não** contra o relato do Coder na §Correção do F3.
> Contexto fresco. Regra aplicada: o relato do Coder é hipótese, não evidência.

### Posse da stack

O `just all` da sessão da coder (firestore :8080, auth :9099, api :8081,
vite :5173) foi encontrado **de pé e reusado, nunca derrubado** (L-004).
A suíte de backend é destrutiva; o `just e2e` rodou **por último** e o
`globalSetup` re-semeou os users. Re-seed do `adm@in` **verificado por REST**
ao final (L-005): `users/{j2jTGm5q…}` presente com `pessoaId` apontando para
`pessoas/pessoa-j2jTGm5q…`, cujo `roles` é
`{gestao: admin, almoco: voluntario, atendimento: atendente, membros: secretario}`.

### Sensores — sweep completo, não só o frontend

Diferente da segunda passada (que confiou nos resultados de backend da
primeira), esta re-rodou **tudo**. Motivo: a mordida inteira está no working
tree não-commitada, então nada prova por construção que o backend seguia no
estado avaliado na primeira passada — só re-rodar prova.

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`) | ✅ 0 erros |
| Backend tests sob emulador, **uncached + gate estrito** | ✅ **629 `--- PASS`, 0 SKIP, 0 FAIL**, exit 0 |
| Integration (`TestIntegration_*` efetivamente `--- PASS`) | ✅ **209**, nenhum SKIP |
| Backend coverage (por pacote tocado) | ✅ `almoco` 84.2%; atendimento 85.9%, membros 89.5%, pessoas 84.1%, pessoasmerge 84.1%, admin 80.2%, middleware 100% |
| Frontend lint (prettier + eslint) | ✅ 0 erros |
| Frontend svelte-check | ✅ 625 arquivos, 0 erros, 0 warnings |
| Frontend build (`adapter-static`) | ✅ limpo |
| Frontend tests (vitest) | ✅ **538/538** em 50 arquivos |
| E2E Playwright (stack viva) | ✅ **109/109** em 1.7m, incluindo os dois happy-paths do Passo 40 |
| Firestore rules/indexes | ✅ n/a — não alterados |
| tasks.md | ✅ 46 `[x]`, 0 `[ ]` |

**Armadilha do falso-verde, evitada nesta passada:** o primeiro `just test`
voltou `ok … (cached)` em **todos** os 7 pacotes — resultado de cache do Go,
que não prova nada sobre o estado atual do emulador. Foi descartado e
substituído por um run com `-count=1 -v -cover` **e** `EVINHA_REQUIRE_EMULATOR=1`
(o gate de `testsupport/emulator.go:47`, que troca o `t.Skip` por falha).
Sob esse gate, 0 skips em 629 testes é prova positiva de que os integration
rodaram de fato contra o emulador — não a ausência de sinal que `ok (cached)`
oferece.

### F3 — ✅ **fechado, confirmado por instrumentação própria**

A correção está no disco como descrita, em um arquivo só
(`frontend/src/routes/(app)/almoco/caixa/+page.svelte`): backoff de 5s
(`:106`), `retryNudge` como único gatilho reativo de reabertura (`:107`, lido
em `:238`), reatribuição de `identidades` condicionada a `novas` não-vazio
(`:245-247`), `timersRetry` cancelado no `onDestroy` (`:328-329`).

Mas ler não é medir — e o Coder removeu o probe com que mediu, então a
alegação chegou **sem evidência anexa**. Esta passada refez a medição do zero,
com um probe próprio (`__evalprobe_f3.svelte.ts` + `.test.ts`, réplica fiel do
`$effect` novo sob `$effect.root` + `$state` + fake timers), **e com um
controle positivo** — uma segunda réplica do `$effect` **antigo** — para provar
que o probe é sensível ao defeito antes de aceitar o verde do novo:

| Cenário | Código antigo (controle) | Código novo |
|---|---|---|
| Falha 5xx persistente, **relógio parado** (0ms) | **40 chamadas** (só parou no teto artificial do probe) | **1 chamada** |
| 10 fatias de 200ms (2s < backoff) | — | **1 chamada** (nenhuma nova) |
| 4 backoffs consecutivos de 5s | — | **exatamente +1 por ciclo** (2, 3, 4, 5) |
| Sucesso, +60s de relógio | — | 1 chamada, **0 timers pendentes** |
| 404 (cache negativo), +60s | — | 1 chamada, **nenhum retry** |

O controle positivo é o que dá valor ao resto: o mesmo probe que mede **40
chamadas em zero tempo de relógio** no código antigo mede **1** no novo. O laço
quente existia (o F3 não era falso vermelho), acabou, e o retry do F1
**continua existindo** com freio — não foi fechado desligando a funcionalidade.
Probe **removido do disco** após medir; `git status` de `frontend/src/lib/`
sem resíduo.

### Verificação de que a correção é *completa*, não só local

O doc-comment de `identidadeReservas.ts` afirma que **duas** telas consomem
identidade por HTTP (Caixa e folha de takeout). Se a folha repetisse o padrão
`Set` + `$effect`, o F3 estaria fechado num sítio e aberto no outro. Verificado:
`grep` de `resolverIdentidades|idsNaoResolvidos|idsFalhados` em todo
`frontend/src` devolve **apenas** o Caixa (`:36-38, 239, 244, 253`); a folha
(`(print)/almoco/folha-takeout/+page.svelte:44`) faz **carga única** via
`api.listReservas`, onde o join já vem pronto do backend — sem `Set`, sem
`$effect` incremental, sem retry. **A classe do defeito está confinada ao
Caixa e fechada lá.**

### O que a correção *não* podia tocar — verificado intacto

- `frontend/src/lib/identidadeReservas.ts` — `idsFalhados` inalterada; os
  **18** testes de `identidadeReservas.test.ts` seguem lá (era 15 + 3 do F1).
- `docs/business-rules/almoco-fraterno/reservas.md:180` (correção do F2) —
  segue `por herança (BR-ALM-RSV-027)`; a frase fantasma `"payload
  autoritativo"` não aparece em nenhum ponto do arquivo.
- Backend — não tocado e, agora, **re-verificado verde por run próprio**.

### Nota (sem ação) — retry de intervalo fixo, sem teto de tentativas

Sob indisponibilidade **persistente** do backend, o retry roda a cada 5s pelo
tempo em que a página ficar aberta, sem backoff exponencial nem limite de
tentativas. No pior caso plausível — `semearIdentidades` falhando
(`caixa/+page.svelte`, catch que só mostra snackbar e segue), deixando o cache
vazio — a re-tentativa cobre todos os `pessoaId` distintos do evento, um
`GET /api/v1/pessoas/{id}` por id a cada 5s.

Isto **não reabre o F3** e não é achado: a condição de fechamento era que o
ciclo não pudesse girar *sem intervalo*, e o intervalo existe, é medido, e o
Caixa se recupera sozinho quando a rede volta — que é o comportamento certo
para um tablet de balcão aberto o serviço inteiro. Fica registrado só como
característica conhecida do desenho, caso um dia a telemetria mostre custo.

### Nota (sem ação) — dívida de cobertura, honestamente declarada pelo Coder

A composição `$state` + `$effect` de tela continua sem cobertura permanente: o
vitest cobre lógica pura, o Playwright cobre browser contra backend **saudável**,
e o repo não tem harness de teste de componente (`testing.md`). Foi por isso
que tanto o F3 quanto a sua correção precisaram de probe descartável para
serem medidos. O Coder declarou esse limite em vez de escondê-lo — está certo
em não inflar o escopo de um conserto de um item com infraestrutura de teste
nova. Fica como dívida conhecida, não como achado.

### Veredito da terceira passada

> **Substitui o veredito FAIL da segunda passada**, que se referia ao working
> tree pré-correção. Este vale para o working tree atual.

- [x] **PASS** — todos os critérios ✅, pronto para arquivar
- [ ] **PARTIAL PASS** — apenas ⚠️, arquivar com gaps anotados
- [ ] **FAIL** — um ou mais ❌, items específicos devem voltar pro Coder

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | F2 fechado e verificado; arquivos e contrato de API conforme `Architect.md`. |
| COMPORTAMENTO | ✅ | Inalterado desde a 1ª passada; 109/109 e2e re-confirmam. |
| EDGE CASES | ✅ | F1 (retry inexistente) e F3 (retry sem freio) **ambos** fechados; medido, não lido. |
| TESTS | ✅ | 629 backend (0 skip, 209 integration), 538 vitest, 109 e2e. |
| PADRÕES | ✅ | Cleanup no `onDestroy`; `Set`s de controle fora do `$state` com justificativa; módulo puro intocado. |
| SEGURANÇA | ✅ | Nenhuma rota/guard/rule alterada pela correção. |
| CONFIG | ✅ | Nenhuma env var nova. |
| NO EXTRAS | ✅ | Correção contida em 1 arquivo; `retryNudge`/`timersRetry` são consequência necessária do F3, anotados em comentário com rastro ao EvalReport. |
| E2E | ✅ | Smoke de submit real, 109/109. |

**0 findings ❌, 0 findings ⚠️ em aberto.** Os três findings do ciclo (F1, F2,
F3) estão fechados e verificados individualmente. Nada do que as passadas
anteriores aprovaram regrediu — o backend foi re-rodado do zero, não herdado.

**Pronto para arquivar.**
