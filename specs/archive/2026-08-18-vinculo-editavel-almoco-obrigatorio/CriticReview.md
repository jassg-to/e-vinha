# Critic Review: Vínculo obrigatório no Almoço (P11)

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica.
> Round 2 = fresh-eyes adversarial por agente independente.

---

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial, contexto fresco, verificação direta contra `7632487`
(HEAD de `develop`). Achou **4 blockers, 3 warnings e 2 notes** novos que a Round 1
perdeu. Todos aplicados.

O padrão dos achados é o mesmo que o skill prevê para uma Round 2: nenhum é
redesign, todos são **erro de verificação** — um critério de escopo errado
(`DeleteReserva`), um tipo TS impossível de escrever, um arquivo inteiro fora do
plano, um passo de e2e que descreve trabalho que não existe, e cinco bullets de
regra de negócio que a mordida inverte sem que o plano os nomeasse.

### Nota de desambiguação — três IDs órfãos herdados (R2-W6)

Antes desta sessão, `Architect.md` e `tasks.md` já citavam **R2-B1**, **R2-B5** e
**R2-W1** sem que existisse entrada correspondente em nenhum lugar deste arquivo
— resultado de um passe de re-base feito na Fase 3 cujo audit trail nunca foi
escrito. Pior: no `CriticReview.md` da **P10**, `R2-B1` e `R2-W1` são achados
**diferentes** (literais de `ReservaDraft` e "Passo 12 inacionável"), e o Passo
25 desta spec cita "o R2-B1 da P10" **nesse outro sentido** — o mesmo rótulo
apontando para dois achados dentro do mesmo `tasks.md`. Um Coder conferindo a
razão do 🔴 do Passo 4 (o passo mais perigoso da mordida) cairia no achado
errado.

Resolução: os três foram **verificados de novo por mim, contra o código**, e
estão registrados abaixo com os seus IDs originais, de modo que toda citação do
plano resolve. Os achados **novos** desta sessão recebem números que não colidem
nem com os órfãos nem com os da P10 citados no mesmo `tasks.md`: blockers
**B2-B4 e B6**, warnings **W5, W6 e W8**, notes **N1-N2**. As citações ambíguas
em `Architect.md`/`tasks.md` ganharam "desta spec" / "da P10" explícito.

Mapa rápido para quem for conferir uma citação no plano:

| ID citado | Onde nasceu | Sobre o quê |
|---|---|---|
| `R2-B1` (sem sufixo) | **desta spec**, herdado | re-base das linhas; `:1326` é o `name` do `productItem` |
| `R2-B1 da P10` | P10 | contagem de literais de `ReservaDraft` |
| `R2-B5` | **desta spec**, herdado | os cinco sítios de `carregando = false` no Caixa |
| `R2-W1` (sem sufixo) | **desta spec**, herdado | `recarregar()` também tem de re-semear |
| `R2-W1 da P10` | P10 | "Passo 12 inacionável" (não citado aqui) |
| `R2-W2 da P10` | P10 | Svelte 5: `onclick={fn}` passa `MouseEvent` |
| `R2-W3 da P10` | P10 | closure `tx.Get(...)` explícita dentro da transação |
| `R2-W4 da P10` | P10 | todo spec arquivado atualiza o `ROADMAP.md` |
| `R2-W7 da P10` | P10 | correção inline grava sempre no vínculo persistido |
| `R2-B2..B4`, `R2-B6`, `R2-W5`, `R2-W6`, `R2-W8`, `R2-N1..N2` | **desta spec**, novos | esta rodada |

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-B1 | *(herdado, re-verificado)* **Citações de linha da Fase 2 estavam duas commits atrás**, e uma delas apontava para um campo homônimo de outro struct: em `7632487`, `reserva_service.go:1326` é `"name": pi.Name` do **`productItem`** (snapshot do nome do produto, BR-ALM-PRD-008). Apagá-la compila, passa no `vet` e destrói silenciosamente o nome de todo produto de toda reserva. As linhas certas são `"name": r.Name`/`"contact": r.Contact` no `map` de retorno de `reservaData` (`:1338-1339`). ✅ Confirmado por leitura direta do arquivo. | `Architect.md` cabeçalho; `tasks.md` cabeçalho + Passo 4 (com a desambiguação de ID acrescentada agora) |
| R2-B2 | **`DeleteReserva` passa a gravar audit sem nome, e nada fica vermelho.** O `Architect.md` §Abordagem 4 o excluía do join pelo critério "devolve `DeleteReservaResult`, não `Reserva`" — critério errado: o que importa é **quem interpola identidade numa string de audit**, e ele interpola (`reserva_service.go:731`, `"reserva cancelada em evento %s: %s"` com `reserva.Name` vindo do `snapToReserva` de `:678`). Depois do Passo 4 esse campo é sempre `""`. Compila, `vet` limpo, e **nenhum teste do repo asserta esse texto** (`grep -rn "reserva cancelada em evento" backend/` devolve só a linha de produção) — degradação silenciosa do histórico, exatamente o modo de falha que a mordida existe para eliminar. | `Architect.md` §Abordagem 4 (nota substituindo a exclusão); `tasks.md` **Passo 6b novo** + Passo 19(e) (asserção de regressão) |
| R2-B3 | **O Passo 23 pede um tipo TypeScript impossível.** Mandava "`pessoaId` deixa de ser opcional na criação" **e** "no PATCH continua `?: string \| null`" — numa interface só. E `api.ts` tem uma só: `ReservaPayload` (`:168`) serve `createReserva` (`:474`) **e** `updateReserva` (`:484`). Obrigatório → os dois call sites de PATCH quebram (passam `patchPessoaId(…)`, que devolve `string \| null \| undefined`) e o no-op por omissão fica intipável; opcional → o passo não entrega nada. O repo já resolveu isso no módulo irmão, com **dois tipos**: `CreateAgendamentoPayload` (`:190`) e `UpdateAgendamentoPayload` (`:261`). | `Architect.md` §Arquivos a modificar/Frontend; `tasks.md` Passo 23 reescrito (split em `CreateReservaPayload`/`UpdateReservaPayload`, com o precedente citado) |
| R2-B4 | **`frontend/src/lib/api.test.ts` não estava em passo nenhum** nem na tabela de arquivos, e tem quatro literais de payload com `name`/`contact` (`:403`, `:436` criação; `:459` edição; `:492-511` divisão). Agravante: são `const payload = {…}` passados adiante, não *fresh object literals*, então o excess-property check do TS **não** dispara pelos campos a mais — sob a leitura "manter opcional" o arquivo ficaria **verde asserindo `body: JSON.stringify(payload)` com um shape que o backend rejeita**. O *Done* do Passo 23 afirmava que os únicos erros seriam "as telas dos passos 28-33". | `Architect.md` §Arquivos a modificar/Frontend (linha nova); `tasks.md` **Passo 23b novo** + *Done* do Passo 23 corrigido |
| R2-B5 | *(herdado, re-verificado)* **São CINCO sítios de `carregando = false` no Caixa, não três** — `:212` (nenhum evento próximo), `:220` (catch do `onMount`), `:240` (primeiro snapshot), `:253` (`onError` do listener) e `:295` (catch do `recarregar`). Os dois primeiros são caminhos em que a semeadura **nunca** acontece, então precisam setar os dois flags; deixá-los de fora prende o Caixa em "Carregando…" no caminho normal "sem evento próximo". ✅ Confirmado por `grep -n "carregando = false"`: exatamente cinco, nas cinco linhas citadas. | `tasks.md` Passo 31.5 (já aplicado antes desta sessão; registrado agora) |
| R2-B6 | **O Passo 37 descreve trabalho que não existe em `reservas.test.ts`.** O arquivo **não semeia reserva nenhuma**: as duas escritas REST (`:29`, `:90`) são de **evento**, e as cinco ocorrências de `/reservas/` são `page.goto(.../reservas/novo)`. Os seis testes **criam reserva pela UI**. "Cada `seedReserva` chama `seedPessoa` antes, acrescenta `pessoaId` aos `fields`" é inacionável ali. O trabalho real é maior e de outra natureza: cinco fluxos de criação passam a exigir vínculo resolvido no `PessoaPicker` (senão o botão fica `disabled` e o POST responde 400) — só o teste de `:375` já faz isso. Mesmo formato do R1-B4 (folha), num arquivo que a Round 1 não re-verificou. | `Architect.md` §Migração dos e2e (tabela + parágrafo) e §Arquivos a modificar/E2E; `tasks.md` Passo 37 reescrito em dois itens |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-W1 | *(herdado, re-verificado)* **`recarregar()` também tem de re-semear o cache de identidade.** Só o `onMount` semeava; sem isto o operador que clica "Recarregar" — o botão que a própria página oferece — nunca veria um nome corrigido em outro dispositivo, e o "pode levar um refresh" que a dona aceitou viraria "só com F5". ✅ Confirmado: `recarregar()` existe em `caixa/+page.svelte:287-297` e hoje só chama `refreshToken` + `iniciarListeners`. | `tasks.md` Passo 31.6 (já aplicado antes desta sessão; registrado agora) |
| R2-W5 | **Cinco bullets da BR-ALM-RSV-027 ficam factualmente invertidos e o Passo 41 citava só dois** (`:167`, `:173`). Ficavam publicando o oposto do que a mordida entrega: `:169` ("nos três, string vazia/ausente = sem vínculo"), `:170` (`null`/`""` = desvincula → vira 400), `:172` (tombstone rejeitado também na **divisão** → passa a resolver para a canônica), `:174` ("**Não há fallback server-side para o `pessoaId` original**" — a herança *é* esse fallback) e `:175` (**"Snapshot, não referência viva"**, a tese central que a mordida inverte, com o parágrafo que explica por que corrigir "Maira"→"Maria" não alcança a reserva). Nenhum contém "vínculo opcional" nem "unicidade", então o *Done* do passo não alcançava nenhum deles. `docs/business-rules/` é canônico para regra de negócio neste repo. | `Architect.md` §Docs e estado; `tasks.md` Passo 41 (cinco bullets enumerados + *Done* com `grep` verificável) |
| R2-W6 | **Três IDs de finding órfãos no plano** — ver a nota de desambiguação acima. `R2-B1`/`R2-B5`/`R2-W1` eram citados sem entrada, e dois deles colidem com achados **diferentes** da P10 citados no mesmo `tasks.md`. | Este arquivo (nota + tabelas); `Architect.md` cabeçalho e `tasks.md` cabeçalho/Passo 4 com "desta spec" / "da P10" explícito |
| R2-W8 | **O Passo 32.2 cita a linha errada do payload do walk-in.** Dizia "o payload (`:319-320`)"; `:319-320` é o literal de **rascunho** do ramo walk-in de `expansaoAbertaSuja` (que o item 32.3 reescreve). O payload de verdade é `:622-623` (`name: wiNome.trim()`, `contact: wiContato`). Dois construtos com conteúdo idêntico e o número apontando para o errado — o mesmo modo de falha do R2-B1, na região que o passo manda editar cirurgicamente. Aqui o gate do Passo 23 acabaria acusando, mas o passo ficava ambíguo. | `tasks.md` Passo 32.2 |

### Round 2 Notes (aplicadas)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-N1 | `SplitSideState` (`$lib/split.ts:20-22`) mantém `name`/`contact` e os dois literais `satisfies SplitSideState` de `dividir/+page.svelte` (`:134-136`, `:171-173`) **continuam compilando** — é interface própria do `computeAPagar`, não o payload da API. Os campos ficam vestigiais. Sem o aviso, o Coder pode achar que esqueceu um call site (ou, pior, "consertar" `split.ts` fora de escopo). | `tasks.md` Passo 30 |
| R2-N2 | Duas citações do Passo 2 ficaram **fora da re-base** do R2-B1: `normalizeContact` está em `:791` (o passo diz `:797`) e `nome não pode ser vazio` em `:796-799` (o passo diz `:802-805`). As demais citações do mesmo passo (`:806-813`, `:852`, `:872`, `:877-884`) estão exatas. Sem consequência prática dada a regra "o símbolo é o alvo", mas o cabeçalho afirma re-base completa. | `tasks.md` cabeçalho |

### Round 2 — riscos abertos do `Architect.md` que esta rodada FECHOU

Duas das três perguntas que o Architect deixou explicitamente para o Critic
foram respondidas por verificação, não por opinião:

- **§Risco 2 — "`searchPessoas` pode devolver tombstone?"** → **Não.** As duas
  buscas filtram em memória antes de devolver: `SearchByNome`
  (`pessoas/service.go:324-328`) e `SearchByTelefone` (`:355-359`) só acumulam
  `p.MergedInto == ""`. Logo um id recém-escolhido no picker **nunca** é
  tombstone, e o único caminho por onde um tombstone chega ao split é o
  pré-preenchimento a partir da reserva original — exatamente o caso que a
  §Abordagem 5 quer absorver. A assimetria criar-vs-dividir está **correta**,
  opção (a). Nenhuma mudança no plano.
- **§Risco 1 — "vale carvar a P11 em duas mordidas?"** → **Não.** Verificado que
  a metade "só backend" deixa Caixa e folha sem nome na tela (as duas leem
  identidade do documento cru, que some no Passo 4) e a metade "só frontend" não
  tem o que resolver. Não são duas mordidas com valor isolado; é uma janela com
  a tela do balcão quebrada no meio.
- **§Risco 3 — três estados em `SplitSide.PessoaID`?** → **Manter `string`
  simples.** Nenhum caminho produz reserva órfã (herança vazia → 400 no Passo
  7.3; guarda dos dois lados no Passo 30). O que sobra é "cliente de API futuro
  atribui o pedido à pessoa errada em silêncio", e não há cliente fora do SPA.
  Trocar seria redesign de contrato — fora do mandato da Round 2. Fica como
  risco residual explícito.

### Round 2 — suposições do plano que VERIFIQUEI serem verdadeiras

- **Não existe `GET` de reserva individual** (`almoco/handler.go:38-47`) — a
  listagem é mesmo a única porta de leitura, e a tela de detalhe lê por
  `api.listReservas` (`[reservaId]/+page.svelte:49`).
- **A listagem substitui a linha pela resposta de pagamento** —
  `reservas/+page.svelte:96`, `:124`, `:144`, exatamente as três linhas citadas.
  O argumento do join in-tx nos cinco caminhos de pagamento/check-in é real.
- **`snapToReserva` (`:266-271`) e `reservaData` (`:1338-1339`)** são mesmo os
  dois pontos de leitura/persistência de `name`/`contact`, e `validateReservaPayload`
  **não** toca nenhum dos dois (nada a mudar lá).
- **`pessoaIdentity`/`orfaoPlaceholder` não existem ainda em `almoco`** — o
  quarto clone não colide com símbolo nenhum do pacote.
- **`SetCheckin` e irmãos têm bloco de LEITURAS explícito** antes de qualquer
  escrita — o `tx.Get` novo entra sem reordenar nada.
- **A Cozinha realmente não lê `name`/`contact`** — nem a página nem
  `cozinhaPreparo.ts` mencionam os campos. Fica fora, como o plano diz.
- **`fetchReservasOnce` tem exatamente um chamador** (a folha,
  `folha-takeout/+page.svelte:40`), e o tipo `RawReserva[]` está em `:9`/`:18` —
  as três citações do Passo 33 estão exatas.
- **`PessoaPicker` zera `pessoaId` ao digitar** (`:103`, `:110`), mas **o
  `VinculoPessoaControl` isola isso**: o picker interno é ligado a rascunho
  próprio (`pickerPessoaId`) e só propaga quando `!== ""` (`:112-117`). Ou seja,
  a afirmação da §Abordagem 8 de que o `null` deixa de ser alcançável nas telas
  de **edição** com a saída do botão "Desvincular" está **correta** — cheguei a
  suspeitar do contrário e o código desmentiu. Nas telas de **criação/divisão**,
  onde o picker é ligado direto, a guarda dos passos 28/30 é mesmo necessária.
- **13 literais de `ReservaDraft`** nas linhas que o R1-W2 lista, e `grep -c`
  devolve 14 por causa do `import type` — exato.
- **Os cinco sítios de `carregando = false` no Caixa** (`:212`, `:220`, `:240`,
  `:253`, `:295`) — exato.
- **`workers: 1` + `fullyParallel: false` + `retries: 0`** em
  `playwright.config.ts`, `FIXTURE_PESSOA_PREFIX` em `global-setup.ts:88` e
  `clearNonFixturePessoas` em `:204` — o contrato de fixture do Passo 35 fecha.
- **`STATE.md:8`** diz "Próxima entrada disponível: AD-045" com AD-045 já em
  `:572`, e o bullet 2 do AD-045 (`:578`) afirma que `SplitReserva` continua
  rejeitando tombstone — as duas edições do Passo 42 são necessárias e o idioma
  de revogação existe em `:805`.
- **`cozinha-produtos.test.ts` e `folha-takeout.test.ts` não semeiam reserva** —
  R1-B4/R1-W5 confirmados.
- **`testing.md` §6**: coverage só de `src/lib/**`, threshold 70 — a decisão de
  pôr `identidadeReservas.ts` em `src/lib/` está certa pelo motivo declarado.

### Round 2 — riscos residuais (não verificáveis offline)

- **Contenção de read-set** em `SetCheckin`/pagamentos contra uma correção
  concorrente da mesma `Pessoa` (Architect §Risco 5) — só carga real mostra.
- **`$effect` de resolução incremental no Caixa** lê e escreve `identidades`; o
  `Set` de ids já requisitados é o que faz terminar. Correto no papel, mas o
  comportamento de re-execução do Svelte 5 só se confirma rodando.
- **Ordem alfabética de execução dos arquivos e2e** continua sendo convenção do
  Playwright, não garantia documentada — a segurança do seed por-arquivo depende
  disso (herdado da Round 1).
- **Contagens de "seeds de reserva" por arquivo e2e** na tabela do Architect são
  aproximadas: cada arquivo tem o seu próprio semeador *ad hoc* (só dois definem
  `seedReserva`). Os números que **importam** foram verificados um a um (0 em
  `cozinha-produtos`, `folha-takeout` e `reservas`); os demais o Coder confirma
  ao abrir o arquivo.

### Veredito

**Aprovado.** Depois dos 9 achados novos aplicados (mais os 3 herdados agora registrados), o plano está implementação-ready:
contrato coerente nas duas linguagens, ordenação de passos com os dois gates de
ferramenta no lugar certo, cobertura de teste **verificada** (não presumida) —
incluindo as três regressões que faltavam (audit de cancelamento, `api.test.ts`,
e os fluxos de UI de `reservas.test.ts`) — e a camada de docs cobrindo todas as
regras que a mordida inverte. Nenhum achado exigiu redesign; nenhum foi devolvido
ao `sdd-arquiteto`.

---

## Round 1 (autocrítica) — findings

Passe adversarial com verificação contra o `develop` (`9515360`). Foco nas
lentes de contrato, ordenação de passos, tipos TS, e cobertura de teste
realmente existente (não a presumida).

### Round 1 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-B1 | **`aplicarIdentidade` tem assinatura impossível.** Architect §Abordagem 6 e o passo 21 declaram `aplicarIdentidade(raws: RawReserva[], cache): Reserva[]`. `Reserva.aPagar` é obrigatório (`types.ts:158`) e só existe via `computeAPagarReserva(r, evento)` — que um módulo puro não tem. Pós-passo 34 `RawReserva` perde ainda `name`/`contact`, então a função nunca poderia produzir `Reserva`. O Coder trava no `npm run check` do passo 21. | `Architect.md` §Abordagem 6 (tabela de exports + nota); `tasks.md` Passo 21 |
| R1-B2 | **O passo 8 não tem *Done* alcançável na posição em que está.** `reserva_service_test.go:366-430` chama `normalizeIdentity`/`normalizeContact` **diretamente** (testes de função pura). `go vet` type-checka `_test.go`, então apagar as funções no passo 8 e os testes delas no passo 9 deixa o passo 8 vermelho — e a instrução "resolver lá e voltar aqui" fechava um ciclo entre os dois passos. | `tasks.md` Passo 8 (absorve `reserva_service_test.go`, mesmo precedente do passo 25) + Passo 9 (nota de não-procurar); `Architect.md` §Dependências + §File locks |
| R1-B3 | **Seis `tx.Get` de `pessoas/{id}` são incondicionais sobre um id que vem do documento.** Verificado em `firestore@v1.22.0/collref.go:100`: `Collection(...).Doc("")` **não** devolve `nil` nem cai em `NotFound` — devolve ref de id vazio e o `Get` responde `InvalidArgument`. Reserva com `pessoaId == ""` (fixture semeada à mão — é o que o próprio passo 20(f) exercita — ou doc pré-P11) viraria **500** em `SetCheckin`/pagamentos e no ramo no-op do `UpdateReserva`, em vez do placeholder. | `Architect.md` §Abordagem 4 (nota); `tasks.md` Passo 3.4 e Passo 6 |
| R1-B4 | **A folha de takeout troca de fonte de dados sem nenhuma cobertura e2e — e o plano acreditava ter.** `e2e/folha-takeout.test.ts` **não semeia reserva** (`grep -c "/reservas/"` = 0) e **não asserta nome impresso**: testa cabeçalho, `columnheader`s e ausência de AppBar. O passo 38 dizia "a asserção de nome impresso já existe e só muda de valor esperado" — falso. O passo 33 é a única mudança da mordida que troca a fonte de dados de uma tela inteira (`fetchReservasOnce`/Firestore → `api.listReservas`/HTTP) e ficaria sem regressão. | `tasks.md` Passo 38 (reescrito: acrescenta `seedPessoa` + seed com item takeout + asserção de nome/telefone); `Architect.md` §Migração dos e2e + §Arquivos a modificar/E2E |
| R1-B5 | **Happy-path 1 do smoke é tautológico como escrito, e depois quebra.** O botão "Criar reserva" já é `disabled={submitting \|\| (items.length === 0 && productItems.length === 0)}` (`novo/+page.svelte:121-122`). Com o formulário vazio, "desabilitado sem vínculo" passa pelo motivo errado e "habilita ao resolver o vínculo" **falha**. Mesmo formato do achado de teste tautológico do EvalReport da P10. | `tasks.md` Passo 40.1; `Architect.md` §Happy-paths críticos |

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-W1 | **`link_off` continua com consumidor** — `VinculoLoginDialog.svelte:98`. O passo 26.1 deixava a remoção da ligature de `app.html` condicional a um grep que o Coder faria; a resposta já é conhecida: `app.html` **não** muda de subset. O que muda é o comentário de `app.html:58`, que atribui a ligature só ao `VinculoPessoaControl`. | `tasks.md` Passo 26.1; `Architect.md` §File locks |
| R1-W2 | **Contagem e linhas de `ReservaDraft` erradas.** São **13** literais (12, 23, 35, 47, 61, 73, 81, 89, 97, 105, 113, 121, 137), não 12 nas linhas listadas; e o `grep -c` sugerido devolve **14** (conta o `import type`), então o comando de conferência não bateria com o número esperado — reproduzindo exatamente o R2-B1 da P10 que o passo cita. | `tasks.md` Passo 25 |
| R1-W3 | **`carregando` pode nunca sair.** O passo 31.5 mandava segurar o `carregando` até a semeadura chegar, sem mecanismo nem ramo de erro: `api.listReservas` falhando (backend fora do ar) prenderia o Caixa em "Carregando…" para sempre — regressão pior que a janela sem nomes que o passo existe para fechar. | `tasks.md` Passo 31.5 (dois flags + `catch` obrigatório + *Done* verificável) |
| R1-W4 | **AD-045 fica factualmente falso e o contador do STATE está errado.** `STATE.md:578` afirma que `CreateReserva`/`SplitReserva`/`CreateAgendamento` "continuam rejeitando tombstone (D16 intacto)" — a P11 revoga para o split. E `STATE.md:8` diz "Próxima entrada disponível: AD-045" com AD-045 já existindo (`:572`). | `tasks.md` Passo 42; `Architect.md` §Docs e estado |
| R1-W5 | **`cozinha-produtos.test.ts` não semeia reserva nenhuma** (`grep -c "/reservas/"` = 0 — só limpa a subcoleção e testa produtos). A tabela do Architect contava 1 seed e o passo 38 o incluía: passo vazio. | `tasks.md` Passo 38; `Architect.md` §Migração dos e2e |
| R1-W6 | **`normName := normalizeIdentity(p.Name)` vive fora do `if !p.Force`** (`reserva_service.go:872` e `:1132`) e não está nas faixas que os passos 2.3/3.3 mandavam apagar. Sem removê-lo o passo 8 não compila. As faixas citadas também estavam deslocadas em ~1-12 linhas. | `tasks.md` Passos 2.3 e 3.3 (faixas corrigidas + `normName` explícito) |
| R1-W7 | **Dois doc-comments ficam falsos** e o Architect afirmava que os arquivos "não mudam uma linha": `caixaTable.ts:5-11` documenta `RawReserva = Omit<Reserva, "aPagar">` e `folhaTakeout.ts:16` afirma "RawReserva satisfaz isto" sobre `FolhaReserva` (que exige `name`/`contact`). Comentário falso sobre tipo é a semente do próximo mal-entendido. | `tasks.md` Passos 33 e 34; `Architect.md` §Abordagem 6 |

### Round 1 Notes (aplicadas)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-N2 | `ROADMAP.md:19`/`:137` chamam a mordida de `forcar-vinculo-almoco`; o diretório do spec é `vinculo-editavel-almoco-obrigatorio`. | `tasks.md` Passo 43; `Architect.md` §Docs e estado |
| R1-N3 | `identidadeNome` é `string \| null` (`VinculoPessoaControl.svelte:39`); semear `pickerNome` com ele exige `?? ""`. | `tasks.md` Passo 26.2 |
| R1-N5 | `seedPessoa` tem de ser helper chamado no `beforeAll` de cada arquivo, nunca ação do `globalSetup`: seis arquivos rodam `clearNonFixturePessoas` no meio da execução e apagariam uma semeadura global. É seguro porque `playwright.config.ts` fixa `workers: 1` + `fullyParallel: false`. | `tasks.md` Passo 35 |

### Round 1 Notes reconhecidas mas não aplicadas

- **R1-N1** — o tipo TS chama-se `SplitSidePayload` (`api.ts:137`), não `SplitSide`;
  o spec usa o nome Go em alguns pontos. Ambiguidade nula na prática (só existe um
  em cada linguagem) e o passo 23 aponta o arquivo certo. Não vale a edição.
- **R1-N4** — `status.json.total_steps` dizia 43 com `tasks.md` em 44 passos.
  Corrigido no Passo 7 do harden, não em `tasks.md`.

### Round 1 — suposições que VERIFIQUEI serem verdadeiras

- **As contagens de literais Go estão exatas.** `ReservaPayload{` = **149** em 9
  arquivos e `SplitSide{` = **45** em 5 (incluindo 1 em `split_service.go`, que é
  produção), batendo com a tabela do Architect arquivo a arquivo.
- **`pessoaIdentity`/`orfaoPlaceholder` existem no idioma citado** —
  `atendimento/service.go:283` e `:289`, nil-safe, assinatura `(name, phone)`.
  `membros/service.go:26` é o outro clone. O quarto clone é legítimo.
- **`api.getPessoa` pode ser passada sem `bind`** — `api` é um object literal
  (`api.ts:322`) e `getPessoa` (`:637`) não usa `this`. O fetcher injetado do
  passo 31.3 funciona como escrito.
- **`api.getPessoa` atravessa a cadeia de mesclagem** (`api.ts:632-636`), então o
  caso "nome obsoleto de tombstone" realmente não existe no `VinculoPessoaControl`.
- **`PessoaDetail extends Pessoa`** tem `name` e `phone` (`types.ts:248-273`) — o
  contrato do fetcher `(id) => Promise<{name, phone}>` fecha.
- **A folha vive sob dois guards** — `(print)/+layout.svelte` (auth) e
  `(print)/almoco/+layout.svelte` (`roles.almoco`); `requireCatalogo` aceita
  `roles.almoco` (`pessoas/service.go:65`). Nenhum gate novo, como o Architect diz.
- **`internal/pessoas` tem o seu próprio `e164Re`** (`service.go:46`) — apagar o
  do `almoco` não atravessa a fronteira do pacote.
- **`fetchReservasOnce` tem exatamente um chamador** (a folha), então a remoção do
  passo 34 é limpa.

### Round 1 — riscos residuais (não verificáveis offline)

- Contenção do read-set em `SetCheckin` com a `Pessoa` sendo corrigida ao mesmo
  tempo (Architect §Risco 5) — só um teste de carga mostraria.
- Ordem de execução dos arquivos e2e é alfabética por convenção do Playwright, não
  por garantia documentada; a segurança do seed por-arquivo depende disso.
