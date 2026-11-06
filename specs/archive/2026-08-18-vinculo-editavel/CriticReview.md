# Critic Review: Vínculo editável (P10)

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica (`sdd-critico`).
> Round 2 = fresh-eyes adversarial por agente independente, com zero contexto prévio.
> **Todas as findings das duas rodadas foram aplicadas a `Architect.md`, `tasks.md` e `Delta.md`.**
> `tasks.md` foi de 26 para **30 passos** (novos: 1b, 12b, 22b, 26b).

---

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco achou **1 blocker e 7 warnings** que o
Round 1 perdeu, mais 3 notes. Todos aplicados. O achado mais desconfortável é o B1: o
Round 1 declarou blocker um erro de contagem de literais no **backend** e cometeu o mesmo
erro, no mesmo dia, no **frontend** — evidência direta de que uma rodada só compartilha
blind spot com o autor.

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-B1 | `reservaDraft.test.ts` tem **12** literais tipados `ReservaDraft` (`:12, 22, 33, 44, 57, 68, 75, 83, 90, 98, 105, 113`), não um. Tornar `pessoaId` obrigatório quebra os 12; o Passo 18 nomeava só o `SEED_WALKIN_VAZIO` de `:12`. `npm run check` vermelho e Coder travado — gêmeo exato do R1-T1. | `tasks.md` Passo 18 — os 12 enumerados, com a decisão de **manter o campo obrigatório** registrada (tipar `?: string` custaria 11 edições a menos e reabriria em silêncio o buraco que o passo existe para fechar) |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-W1 | Passo 12 era inacionável: a asserção que mandava inverter **não existe**. `TestIntegration_Reserva_PessoaId_PatchPreserva` (`reserva_integration_test.go:1394-1433`) faz PATCH **sem** `pessoaId` (`:1416-1419`); os 7 literais do arquivo estão todos em `CreateReserva`. `Delta.md` afirmava o contrário e estava factualmente errado. | `tasks.md` Passo 12 (vira só atualização de doc-comment; a cobertura do valor enviado fica no Passo 10) + **correção explícita no `Delta.md` §REMOVIDO** |
| R2-W2 | Passo 22b mudava a assinatura para `salvarEdicao(force = false)` sem tocar a ligação `onclick={salvarEdicao}` (`caixa:984`). Svelte 5 passa o `MouseEvent` como arg 1 → `force` truthy → dispensa capacidade/estoque/nome em silêncio **e** o `OverrideConfirm` nunca aparece. O gêmeo walk-in já usa `onclick={() => adicionarWalkIn(false)}` (`:1089`) por isso. Invisível a `npm run check` e ao smoke — o request sai 200. | `tasks.md` Passo 22b |
| R2-W3 | Passos 3/7 diziam "closure sobre `s.fs...Doc(id)`", que se lê como `.Get(ctx)` — leitura **fora** do read-set da transação, e aí o edge case "mesclagem concorrente durante a troca → transação falha" para de valer sem nada ficar vermelho. Existe template pronto no repo que o plano ignorava. | `tasks.md` Passo 3 — corpo explícito `tx.Get(...)` + ponteiro para `pessoasmerge/service.go:112-127` (mapeamento dos sentinelas) e `:265-272` (forma in-tx) |
| R2-W4 | **Nenhum passo tocava `specs/ROADMAP.md`**, embora o Analyst mande "Registrar como P11 no ROADMAP" e todo spec arquivado do repo tenha passo próprio para isso (`archive/…crud/tasks.md:56`, `membros-anuais:48`, `catalogo-pessoas:47`). O ROADMAP ainda descreve a P10 como pendente (`:19, :24, :26, :28, :118-124`), incluindo o "Detalhe herdado da P7" que a Q6 fechou. | `tasks.md` **Passo 26b** (novo) |
| R2-W5 | São **três** bullets afirmando "imutável via PATCH" na `BR-ALM-RSV-027` (`reservas.md:169`, `:174`, `:176`), não dois. O terceiro (`:176`) faz referência cruzada ao primeiro e vira non-sequitur se só ele for reescrito. | `tasks.md` Passo 25 — os três enumerados, com a instrução de **preservar** a frase sobre merge legítimo no bullet 3 |
| R2-W6 | `status.json` dizia `total_steps: 26`; `tasks.md` já tinha 29 após o Round 1. | `status.json` — agora **30** |
| R2-W7 | Ambiguidade não resolvida: o `PATCH /pessoas/{id}` da correção inline endereça `ag.pessoaId` ou `editPessoaId`? As duas leituras são defensáveis — que é exatamente a ambiguidade que a **Q1 existe para eliminar**. | `tasks.md` Passo 23, exigência 0 — grava sempre no vínculo **persistido**, e a correção fica **desabilitada** enquanto houver troca pendente |

### Round 2 Notes (aplicadas)

- Alvo tocável de 44px nas três ações novas do `VinculoPessoaControl` — a decisão de dispositivo do Analyst (mobile-first para o Reservador) não tinha carregador em passo nenhum. → Passo 19.
- Assimetria não declarada: o Passo 3 mencionava a troca no audit da reserva **sem** condicional, enquanto o Passo 7 exige `pessoaTrocada` no agendamento. → Passo 3 alinhado ao mesmo predicado.
- Deriva de linha em `app.html` (comentário `:41-64`, `href` `:67`, não `:41-63`/`:66`). → Passo 17.

### Round 2 sobrescreveu Round 1

- **R2-W1 vs. Passo 12 como o Round 1 o deixou.** O Round 1 revisou o Passo 12 e **não** checou se a asserção que ele manda inverter existia — aceitou a afirmação do `Architect.md`/`Delta.md` de que o teste de D7 "muda de sentido". Não muda. Round 2 venceu por verificação direta do arquivo. Estado final: Passo 12 é só doc-comment; `Delta.md` ganhou nota de correção em vez de ser reescrito em silêncio.

### Round 2 Riscos residuais (não verificáveis offline)

- Se `just e2e-ci` passa de ponta a ponta (exige emulador de pé) — confirmar no Passo 24.
- Impacto do `.svelte` novo no threshold de 70% de coverage do Vitest (`include: ['src/lib/**']`, `testing.md §6`) — o `VinculoPessoaControl` entra no denominador. Confirmar ao rodar o Passo 20.

---

## Round 1 (autocrítica) — findings

## Resumo

Plano forte. As cinco decisões da §Abordagem são coerentes com o repo, as citações de
linha conferem uma a uma (`reserva_service.go:1146`, `types.ts:164`, `reserva_types.go:70`
e `:101-103`, o comentário obsoleto em `atendimento/service.go:223`), a análise de
Firestore ("explicitamente nenhuma mudança") está correta — `pessoaId` já é persistido
por `reservaData()`/`agendamentoData()`, o SPA lê identidade pelo backend e não por
`onSnapshot` — e a seção de riscos antecipa quase tudo que eu encontraria sozinho. O gate
`requireCatalogo` de fato aceita `roles.almoco` (`pessoas/service.go:65`), então a
premissa de "nenhum gate novo" se sustenta.

O problema real é de **completude do `tasks.md`, não de design**: a troca de
`ReservaPayload.PessoaID` para `json.RawMessage` quebra a compilação de três arquivos de
teste em **dois pacotes**, e o plano lista só um deles — inclusive um arquivo de
`pessoasmerge`, o que contradiz a afirmação de que as duas trilhas de backend "não
compartilham nenhum arquivo". Consequência direta: dois passos têm critério de *Done*
inalcançável como escrito. Além disso três clauses curtas do frontend escondem trabalho
não-trivial (o override de 409 na edição inline do Caixa; o `pessoaId` no rascunho do
walk-in) e há uma contradição de tipos entre o Passo 13 e o Passo 23 que o `npm run check`
derruba. Um blocker, oito warnings.

## Findings

### Correção

- 🟡 **C1 — `patchPessoaId` pode emitir `null` para o agendamento, e `null` ali é 400 garantido.**
  O `PessoaPicker` zera `pessoaId` quando a operadora digita em vez de selecionar (comportamento
  deliberado, Q6). No fluxo "Trocar pessoa", isso torna `editPessoaId === ""` alcançável, e
  `patchPessoaId(original, "")` com `original !== ""` devolve `null` → backend responde
  `pessoa é obrigatória`. O caminho de **criação** já se protege com guard manual
  (`if (xPessoaId === "")`, documentado nas props do `PessoaPicker.svelte:31-38`); o Passo 23
  não prevê o equivalente na edição.
- 🟡 **C2 — o happy-path 2 do e2e não pode passar como o Passo 23 está escrito.**
  O cenário asserta que "o card do agendamento passa a mostrar o nome novo" depois da correção
  inline. Mas `ag.name` é join vivo resolvido no **backend**, e a lista só é recarregada por
  `refetch()`, que hoje só roda dentro de `submitEdit`/`handleSetStatus`. O Passo 23 descreve a
  correção inline como "ação e snackbar próprios" e nunca menciona `refetch()`. Sem ele o card
  fica com o nome antigo e o e2e falha por motivo certo pela razão errada.
- 🟢 **C3 — POST com `pessoaId` de JSON inválido fica sem contrato.**
  A tabela de status codes cobre "JSON inválido → 400" só nos dois PATCH; o Passo 2 manda
  `CreateReserva` "colapsar ausente/`null`/`""` no mesmo `""`". Lido ao pé da letra,
  `POST {"pessoaId": 123}` cria reserva órfã em silêncio em vez de 400. Decidir explicitamente
  (400 é o mais coerente com o PATCH).

### Encaixe arquitetural

- 🟡 **A1 — `pessoas.ResolveChain(tx.Get, id)` não compila.**
  Está literal nos Passos 3 e 7 e na §Abordagem 2 ("aceita `tx.Get` como `get`"). A assinatura é
  `get func(id string) (*firestore.DocumentSnapshot, error)` (`pessoas/service.go:562-565`),
  enquanto `tx.Get` recebe `*firestore.DocumentRef`. Precisa de closure sobre
  `s.fs.Collection(pessoas.Collection).Doc(id)` — o próprio doc-comment de `ResolveChain` diz
  isso ("`tx.Get()` dentro"), mas o `tasks.md` é checklist literal e vai ser seguido literalmente.
- 🟡 **A2 — o lugar natural da re-resolução de identidade fica ANTES do gate de trava.**
  O join existente (`ag.Name, ag.Phone = pessoaIdentity(pessoaSnap)`) está em
  `atendimento/service.go:713-723`, **acima** do `IsLockedAt`. O Passo 7 manda "re-resolver
  `ag.Name`/`ag.Phone` … no bloco de leituras" e o Architect afirma em prosa que "o gate de trava
  permanece antes de tudo" — mas o Coder que colar o novo join ao lado do antigo viola a ordem sem
  perceber, e aí um `pessoaId` inexistente num agendamento travado devolve 400 (validação de
  pessoa) em vez do 403 que o Passo 11 asserta. A restrição posicional precisa estar **no passo**,
  não só na prosa.
- 🟢 **A3 — `detalheEdicao` muda de assinatura** (ganha o 5º parâmetro `pessoaTrocada`). Nenhum
  passo menciona; é trivial, mas o Passo 7 lista "detalheEdicao ganha a menção" sem dizer que a
  função é externa ao `UpdateAgendamento`.

### Integridade de dados

- 🟡 **D1 — o bloco de identidade do agendamento pode nascer pré-preenchido com o placeholder.**
  `pessoaIdentity` devolve a constante `"(pessoa não encontrada)"` quando o doc não existe
  (`atendimento/service.go:287-289`), e devolve o nome **obsoleto do tombstone** quando a Pessoa
  foi mesclada (o doc existe, só tem `mergedInto`). O Passo 23 seed a correção inline a partir de
  `ag.name`/`ag.phone` sem qualificar nenhum dos dois estados. O dano de escrita está contido — o
  `PATCH /pessoas/{id}` da P9 responde 404 (inexistente) ou 409 (tombstone, `pessoas/service.go`
  §UpdatePessoa) — mas a operadora vê um campo "corrigível" com uma string de sistema dentro. O
  `Analyst` cobriu o placeholder para a superfície de **reserva** (edge case "Pessoa apagada") e
  não para a do agendamento; o plano herdou o buraco.
- 🟢 **D2 — a correção inline gera audit mesmo sem mudança de valor.**
  `UpdatePessoa` documenta que não há detecção de no-op por valor ("enviar o mesmo nome que já
  está lá é mutação normal e gera audit"). Assimétrico com o cuidado — correto — de não mencionar
  a troca no audit quando `pessoaId` não muda. Aceitável (a ação tem botão próprio), mas vale
  saber que abrir a edição e clicar por reflexo suja o histórico.
- ✓ Mutação + audit no mesmo `RunTransaction` preservados nos dois módulos (AD-002). Sem schema,
  sem index, sem rule — verifiquei: `reservaData()` já grava `"pessoaId"` (`:1222`), `snapToReserva`
  já lê (`:290`), `firestore.rules` não tem regra por campo em `reservas`, e nenhuma leitura nova
  entra pelo JS SDK.
- ✓ Sem cascade a definir — nada é deletado por esta mordida.

### Segurança

- ✓ Rotas inalteradas, todas já dentro do grupo autenticado; `actorUID` continua vindo do
  `Principal` e nunca do body; nenhum endpoint novo.
- 🟢 **S1 — consumo novo de `GET /pessoas/{id}` a partir de superfícies `roles.almoco`.**
  Gate confere (`requireCatalogo` aceita `almoco`, `pessoas/service.go:65-67`) e o alcance já foi
  analisado na P9 (`e2e/catalogo-pessoas-alcance.test.ts` existe). Não é exposição nova, é
  consumidor novo de exposição existente. Registrar, não corrigir.
- 🟢 **S2 — ordenação 400-antes-de-403 vaza existência de `pessoaId` para não-dono de registro travado.**
  Consequência de A2. Severidade baixa (os dois lados são portadores de `roles.atendimento`), mas é
  o segundo motivo para fixar a ordem no passo.

### Testes

- 🔴 **T1 — a troca de tipo quebra a compilação de três arquivos de teste em dois pacotes; o plano lista um.**
  Literais `almoco.ReservaPayload{… PessoaID: <string> …}` vivem em:
  - `backend/internal/almoco/reserva_integration_test.go` — 7 ocorrências (`:1229`, `:1262`, `:1299`, `:1358`, `:1369`, `:1381`, `:1410`); o Passo 12 só trata a asserção de D7 (`:1424-1425`);
  - `backend/internal/almoco/split_integration_test.go` — `:774` e `:818` (não confundir com os `SplitSide.PessoaID` do mesmo arquivo, que permanecem `string`); **não aparece em lugar nenhum do plano**;
  - `backend/internal/pessoasmerge/merge_integration_test.go` — `:244`; **outro pacote, não aparece no plano**.

  Três consequências verificáveis:
  1. O *Done* do Passo 1 ("`go build ./...` falha só em `reserva_service.go`") é enganoso — `go build`
     ignora `_test.go`; `just vet` e `just test` não.
  2. O *Done* do Passo 2 ("os testes de criação existentes passam **sem alteração**") é impossível:
     o pacote não compila até os literais virarem `json.RawMessage`.
  3. A §Paralelização afirma que as trilhas Almoço e Atendimento "não compartilham nenhum arquivo".
     Verdade entre elas — mas a mudança de tipo alcança `pessoasmerge`, que não está em nenhuma
     trilha e cuja quebra só aparece quando alguém roda a suíte inteira.

  Isso não é estilo: é o Coder travado no Passo 2 sem instrução, e é a hipótese de "verde falso"
  invertida (vermelho por arquivo que ninguém mandou tocar).
- 🟡 **T2 — o acoplamento por string do `MOTIVO_PESSOA_DUPLICADA` fica sem âncora.**
  O próprio Architect (§Risco 7) escreve "vale um teste que ancore a string dos dois lados", e
  nenhum passo do `tasks.md` a entrega. A mensagem é comparada por igualdade em
  `caixa/+page.svelte:561-564` e produzida em `reserva_service.go` em **dois** sítios depois desta
  mordida (criação e edição). Mudar o texto de um lado desliga o override em silêncio, sem teste
  vermelho. O risco cresce nesta mordida, não diminui.
- ✓ Passos 8/9 são de fato sem-emulator com cliente `nil` (padrão de `reserva_service_test.go` e
  `service_test.go`); 10/11 em `*_integration_test.go` próprio; ramos de erro cobertos, não só
  caminho feliz.
- ✓ Testes de componente Svelte são viáveis — `@testing-library/svelte` está instalado e há 21
  `*.test.ts` de componente no repo (incl. `atendimento/AgendamentoCard.test.ts` e
  `pessoas/PessoaPicker.test.ts`). O Passo 20 não é contingente de upgrade nenhum.
- ✓ O smoke exercita **submit real** nos dois happy-paths e asserta estado pós-mutação, não
  navegação. O contrato de fixture está correto: `clearNonFixturePessoas` existe
  (`e2e/global-setup.ts:204`), o prefixo `pessoa-` está lá (`:88`), e `retries: 0` sem re-seed é
  fato confirmado em `testing.md §7`.

### Tooling e env

- ✓ Nada. Sem env var nova, sem secret, sem `.env.example`, sem `CORS_PREVIEW_PREFIX`. A camada
  "Config / deploy" declarar zero passos é a resposta certa, e conferi que é verdade.
- ✓ `just api`/`just test` já injetam `FIRESTORE_EMULATOR_HOST` e `FIREBASE_AUTH_EMULATOR_HOST`
  (AD-011); nenhum passo abre caminho fora deles.

### Paralelização

- 🟡 **P1 — `frontend/src/app.html` é tocado por dois passos e não está na tabela de file locks.**
  Passo 17 acrescenta `link`; Passo 19 acrescenta `link_off`. Os dois editam a mesma query string
  do `href` do Material Symbols (`app.html:66`). A §Paralelização declara 19 dependente apenas de
  13 e 14 — ou seja, 17 e 19 podem rodar concorrentes por construção. Some-se a isso a divergência
  interna: a tabela "Arquivos a modificar" do Architect coloca **as duas** ligatures no Passo 17, e
  o `tasks.md` as separa. Escolher um dos dois e pôr `app.html` no lock.
- ✓ O aviso de que `-p 1` é correção e não velocidade está certo e é a coisa mais útil daquela
  seção.

### Completude

- 🟡 **P2 — o `pessoaId` no `ReservaDraft` quebra o walk-in, e o plano só menciona o `SEED`.**
  Tornar `pessoaId` campo obrigatório de `ReservaDraft` (Passo 18) invalida **dois** literais que
  o plano não nomeia: o objeto de comparação do walk-in em `caixa/+page.svelte:306-314` e o
  `SEED_WALKIN_VAZIO` de `reservaDraft.test.ts:12`. O Passo 22 cita só o `SEED_WALKIN_VAZIO` do
  arquivo de rota. Pior que o erro de compilação: **semanticamente** o rascunho do walk-in deve
  contar `wiPessoaId`, senão fechar a expansão descarta uma Pessoa já selecionada sem avisar — que
  é exatamente o bug que o Passo 18 existe para impedir do lado da edição.
- 🟡 **P3 — "estender o override de 409 à edição inline" esconde uma superfície nova inteira.**
  A edição inline do Caixa **não tem** fluxo de override: tem um *checkbox* `force` pré-submit
  (`caixa/+page.svelte:133`, `:534`, `:971`). Estender significa variável de estado nova, linha de
  `OverrideConfirm` dentro da expansão de edição, e re-chamada de `salvarEdicao(true)` — e o plano
  não diz como isso convive com o checkbox (quem já marcou `force` nunca vê o 409; quem não marcou
  passa a ter dois caminhos de dispensa para o mesmo aviso). Uma cláusula do Passo 22 vale por um
  passo próprio.
- 🟡 **P4 — contradição de tipos entre o Passo 13 e o Passo 23.**
  Passo 13 declara `UpdateAgendamentoPayload.pessoaId?: string`; Passo 23 alimenta esse campo com
  `patchPessoaId`, que devolve `string | null | undefined` (Passo 14). `npm run check` derruba.
  Reconciliar: ou o agendamento ganha helper próprio que nunca emite `null` (e o guard de C1 vira
  parte dele), ou o tipo aceita `null` e o guard fica na tela.
- ✓ `status.json` com `total_steps: 26` bate com o `tasks.md`.
- ✓ Delta.md coberto: o único item de §REMOVIDO (D7) tem passo dedicado (12) e reescrita de docs
  (25). O que o Delta declara **não** removido (snapshot `name`/`contact`, opcionalidade do vínculo,
  `PessoaPicker`, `BR-ALM-RSV-028`) está intocado no plano — conferi contra a §"O que explicitamente
  NÃO muda".
- ✓ Nenhum `onSnapshot` novo; nada de `unsubscribe` a planejar. O `VinculoPessoaControl` lê por
  `apiFetch`, não por listener.

### Deploy / CI

- ✓ Nenhum secret, variable ou `environment` novo. Sem mudança em `firestore.rules` → sem deploy
  manual prévio.
- ✓ O job `E2E` já roda nos dois workflows; o arquivo novo entra a custo zero de configuração.
  Confirmei que ele não toca Pessoa de fixture, então a posição alfabética dele na suíte
  (`vinculo-editavel.test.ts` antes de `vinculo.test.ts`) é irrelevante.

### Escopo

- ✓ Sem creep. `SplitReserva`/`SplitSide` intocados, `PessoaPicker` intocado, `requireCatalogo`
  intocado, e todo item de §Excluído do Analyst (obrigatoriedade, propagação retroativa, backfill,
  modo novo do picker, vínculo em `Membro`) fica de fora de fato — não só na prosa.
- 🟢 A correção do comentário obsoleto em `atendimento/service.go:223` é limpeza fora de escopo,
  mas é uma linha, é verdadeira, e vira mentira ativa se ficar. Manter.

### Contradição com AD/MEMORY

- ✓ AD-003 (`json.RawMessage` por campo) é seguido, e o quinto clone de `parseNullableField` é
  declarado como duplicação aceita com precedente nomeado. AD-002 preservado. AD-011 não é tocado.
  AD-020 respeitado. Nenhum blocker ativo do STATE.md contradiz o plano.
- 🟢 **X1 — "D7" é ambíguo no STATE.md.** Existem pelo menos três decisões D7 distintas
  (proteção do último admin, `Referencias` do merge, e a preservação do vínculo no PATCH). O
  `Delta.md` qualifica corretamente ("da spec `2026-07-31-catalogo-pessoas-almoco`); o Passo 26 diz
  só "D7 como revogada". Carregar o qualificador para o passo — uma marcação errada no STATE.md
  fica errada para sempre.
- 🟢 **X2 — veredito sobre o Risco §1 (assimetria de tombstone), que o Architect pediu explicitamente.**
  Ficar com a opção (a): criação rejeita, edição resolve. A criação recebe id de um picker que
  acabou de buscar — tombstone ali é sinal de corrida e avisar é a resposta certa; a edição recebe
  id de um registro antigo e rejeitar transformaria "consertar o vínculo" em beco sem saída, que é
  o objetivo declarado da mordida. Estender a resolução à criação (opção b) revogaria D16 e mexeria
  em três write paths que o Analyst não abriu. Condição: o comentário no código precisa nomear as
  duas metades juntas, não só a local — e os Passos 10 e 11 já pinam as duas.
- 🟢 **X3 — veredito sobre o Risco §2 (`""` desvincula em silêncio).** Manter a simetria com `null`.
  Verifiquei a premissa: **nenhum** caller do frontend manda `pessoaId` no PATCH de reserva hoje
  (a página de edição monta o corpo campo a campo em `+page.svelte:86-96`, o Caixa em `:530-536`),
  então não há regressão, e `patchPessoaId` passa a ser produtor único. A mitigação alternativa
  (tratar `""` como no-op) divergiria do idioma de todos os outros `RawMessage` do repo por um risco
  hipotético.

## Veredito

- [ ] **Aprovado** — sem blockers, prosseguir para Fase 4 (Coder)
- [x] **Precisa revisão** — blockers encontrados, Architect.md deve ser atualizado

> **Resolvido sob `sdd-fortalecer`:** as 11 mudanças abaixo foram todas aplicadas, e o
> Round 2 rodou contra a versão já corrigida. Ver a tabela de cross-reference no fim
> desta seção.

## Mudanças necessárias

Um 🔴. Os 🟡 não bloqueiam, mas P2/P3/P4 vão custar retrabalho no meio da trilha de frontend
se não forem absorvidos agora.

1. **(🔴 T1) Acrescentar um passo de migração de literais de teste, imediatamente após o Passo 1
   e antes do Passo 2**, cobrindo os três arquivos e os dois pacotes:
   `almoco/reserva_integration_test.go` (7 literais), `almoco/split_integration_test.go` (`:774`,
   `:818` — não os `SplitSide`), `pessoasmerge/merge_integration_test.go` (`:244`). Corrigir junto:
   - o *Done* do Passo 1, que hoje diz "`go build ./...` falha só em `reserva_service.go`"
     (`go build` não compila `_test.go`; o sensor correto é `just vet`);
   - o *Done* do Passo 2, que hoje promete "os testes de criação existentes passam **sem
     alteração**";
   - a §Paralelização do `Architect.md`, que afirma que as duas trilhas de backend não compartilham
     arquivo — `pessoasmerge` entra na trilha do Almoço por dependência de tipo.

Recomendado tratar no mesmo round de edição (não bloqueantes, mas baratos agora):

2. (A1) Trocar `pessoas.ResolveChain(tx.Get, id)` pela forma com closure nos Passos 3 e 7 e na
   §Abordagem 2.
3. (A2 + S2) Escrever no Passo 7 que a resolução vai **abaixo** do gate de trava, não ao lado do
   join pré-existente de `service.go:713-723`.
4. (P4 + C1) Reconciliar `UpdateAgendamentoPayload.pessoaId` com o retorno de `patchPessoaId`, e
   decidir onde mora o guard de `pessoaId === ""` na edição do agendamento.
5. (P2) Nomear no Passo 22 o literal do rascunho de walk-in (`caixa/+page.svelte:306-314`) e o
   `SEED_WALKIN_VAZIO` de `reservaDraft.test.ts:12`; decidir se `wiPessoaId` conta como sujo.
6. (P3) Promover "estender o override de 409 à edição inline do Caixa" a passo próprio, dizendo
   como convive com o checkbox `edForce`.
7. (P1) Pôr `frontend/src/app.html` na tabela de file locks e consolidar `link` + `link_off` num
   único passo.
8. (C2) Dizer no Passo 23 que a correção inline dispara `refetch()` — senão o happy-path 2 do
   Passo 24 não pode passar.
9. (T2) Criar o passo de teste que ancora `MOTIVO_PESSOA_DUPLICADA` nos dois lados, como o próprio
   Risco §7 pede.
10. (D1) Definir o que o bloco de identidade do agendamento renderiza quando `ag.name` é
    `"(pessoa não encontrada)"` ou vem de tombstone.
11. (X1) Qualificar a D7 do Passo 26 com a spec de origem.

### Round 1 — cross-reference de aplicação

| # | Finding | Aplicado em |
|---|---------|-------------|
| 1 | 🔴 T1 — literais de teste em 3 arquivos / 2 pacotes | `tasks.md` **Passo 1b** (novo) + *Done* dos Passos 1 e 2 corrigidos + `Architect.md` §Paralelização (a trilha do Almoço atravessa a fronteira do pacote) + tabela §Arquivos a modificar (`split_integration_test.go`, `pessoasmerge/merge_integration_test.go`) |
| 2 | A1 — `ResolveChain(tx.Get, …)` não compila | `tasks.md` Passos 3 e 7 + `Architect.md` §Abordagem 2 (reescrito para a forma com closure) |
| 3 | A2 + S2 — ordem trava → resolução | `tasks.md` Passo 7 (restrição posicional explícita) + Passo 11 (os dois casos de precedência pinados) |
| 4 | P4 + C1 — tipo TS vs. `patchPessoaId` | `tasks.md` Passo 13 (`?: string \| null`) + Passo 23 exigência 2 (guard) + `Architect.md` tabela de arquivos a modificar |
| 5 | P2 — literais de `ReservaDraft` | `tasks.md` Passos 18 e 22 (ampliado pelo Round 2 — ver R2-B1) |
| 6 | P3 — override de 409 na edição inline | `tasks.md` **Passo 22b** (novo) |
| 7 | P1 — `app.html` em dois passos | `tasks.md` Passo 17 (dono único, as duas ligatures) + Passo 19 (proibido editar) + `Architect.md` tabela de file locks |
| 8 | C2 — `refetch()` após correção inline | `tasks.md` Passo 23 exigência 1 |
| 9 | T2 — âncora da string de 409 | `tasks.md` **Passo 12b** (novo) + `Architect.md` §Risco 7 marcado como fechado |
| 10 | D1 — estados degenerados da identidade | `tasks.md` Passo 23 exigência 4 + `Architect.md` **§Risco 11** (novo) |
| 11 | X1 — D7 ambígua | `tasks.md` Passo 26 (qualificada com a spec de origem) |
| — | C3 — JSON inválido no POST | `tasks.md` Passo 2 |
| — | X2 / X3 — vereditos pedidos pelo Architect | `Architect.md` §Riscos 1 e 2, com o raciocínio e a verificação registrados inline |
