# Eval Report: catalogo-pessoas-consistencia (P12)

> Fase 5 — Avaliação pós-implementação. Rodado após `sdd-codificador` (39/39 passos, `status.json` = `complete`).
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco, sensores re-rodados do zero.
> Data: 2026-08-20.

**Nota de ambiente:** a stack da sessão anterior **não estava de pé** (portas 5173/8081/8080/9099 mudas
na abertura desta sessão). Subi uma stack nova via `just all` — emulador começou **vazio**, então
nenhum dado de teste manual da dona foi perdido nem sobrescrito. O `globalSetup` do Playwright
(último sensor a rodar) re-semeou os quatro logins fixture, incluindo `adm@in`.

---

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend build (`go build ./...`) | ✅ limpo |
| Backend vet (`go vet ./...`) | ✅ 0 erros |
| Backend tests **sob emulador** (`go test -p 1 -v -cover ./...`, `EVINHA_REQUIRE_EMULATOR=1`) | ✅ **720 PASS / 0 FAIL / 0 SKIP** |
| Integration tests (`TestIntegration_*` efetivamente `--- PASS`, não SKIP) | ✅ zero `--- SKIP` na saída inteira; os testes novos das quatro trilhas aparecem como `--- PASS` nominalmente |
| Backend coverage (com emulador, por pacote) | ✅ admin 80.2% · almoco 84.2% · **atendimento 73.4%** · membros 89.3% · middleware 100% · pessoas 85.6% · pessoasmerge 86.4% — todos ≥70% (ver Finding 3 sobre o 73.4%) |
| Frontend lint (`npm run lint`) | ✅ 0 erros |
| Frontend svelte-check (`npm run check`) | ✅ 0 erros / 0 warnings |
| Frontend build (`npm run build`) | ✅ limpo |
| Frontend tests (`vitest run --coverage`) | ✅ **540 PASS** / 50 arquivos; `src/lib/**` 86.85% linhas (threshold 70%); `vinculo.ts` 100% |
| E2E Playwright (`just e2e`, suíte inteira sob stack viva) | ✅ **112 passed (1.9m)**, incluindo os 3 testes de `catalogo-pessoas-consistencia.test.ts` (merge pela UI, F5, F4) — zero regressão |
| Firestore rules (carregam no emulator) | ✅ emulador subiu sem erro de compilação de rules; `firestore.rules` e `firestore.indexes.json` **sem diff** (como o Architect declarou) |

Verificação anti-falso-verde feita: contei `--- PASS`/`--- FAIL`/`--- SKIP` na saída `-v` completa
(720/0/0) em vez de aceitar as linhas `ok pkg coverage: N%`. O sensor do Passo 17
(`TestIntegration_TresConsultasNovasNaoPedemIndiceComposto`) existe e passa — as três consultas novas
rodam contra o emulador sem pedir índice composto, e `firestore.indexes.json` de fato não precisou de
entrada nova.

---

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Os 6 arquivos de *Arquivos a criar* existem; os 13 de *Arquivos a modificar* estão modificados (exceto `reservas/[reservaId]/+page.svelte` — divergência justificada, Finding 5). `Referencias` ganhou os 3 campos nos dois lados do wire, aditivo, nada renomeado. Nenhuma rota nova, nenhum gate alterado, sem mudança de schema — exatamente o contrato declarado. |
| COMPORTAMENTO | ✅ | Li os cinco blocos §Comportamento do `Analyst.md` contra o código. Identidade lida (F1/F5): `ResolveChainSoft`/`ResolveChainBatch` em 16 sites nos 4 módulos, com degradação para placeholder e erro de infra propagando. Cura na escrita (F1/A4): 5 caminhos do Almoço + ramo no-op do PATCH + `UpdateAgendamento` (atendido + 2 voluntários) + `RegistrarRenovacao`, todos de carona no `tx.Set`/`tx.Update` já existente, com sufixo de audit condicional. Voluntário (F2/F9): `resolveVoluntario` **dividida** em `Criacao` (rejeita) e `Edicao` (resolve + devolve o id canônico, atribuído antes de `agendamentoData`), gate da trava comparando id canônico. Cadeia rasa (F10): sétima entrada da tabela, `mergedAt` fora do conjunto escrito. Órfão no Almoço (F3): os sete `500` sumiram por construção. F4/F6/F7/F8 conforme. |
| EDGE CASES | ✅ | Percorri a tabela de 16 edge cases do `Analyst.md`; todos têm sensor. Os quatro mais escorregadios: cadeia de 2+ saltos (`TestResolveChainSoft_DoisSaltosEncadeados`), cadeia irrecuperável **não apaga** o vínculo obrigatório (guarda de não-vazio em `curarVinculo`, testada), documento em duas classes conta 2 em `Referencias` e 1 no teto (`TestIntegration_Merge_DocumentoEmDuasClassesContaUmaEscritaNoTeto`, prova diferencial 263 vs 523 operações), e o id de entrada da operadora voltando pela própria consulta do F10 (`TestIntegration_Merge_IdDeEntradaDaOperadora_ResolvidoEContadoUmaVez`). |
| TESTS | ✅ | `chain_soft_test.go` roda **sem emulador** (`get`/`getAll` injetados) e cobre os 11 casos do Passo 2 — inclusive a **contagem de rodadas** (`TestResolveChainBatch_ContagemDeRodadas`: 50 ids com 1 tombstone ⇒ exatamente 2 rodadas), que é o único sensor de R1 (N+1 passaria em todo teste de comportamento). Integração em `*_integration_test.go` separados. O sensor do R3-B1 (`TestIntegration_ReconcileSweep_TombstoneRetardatarioIsolado_PegoPelaVarredura`) está corretamente **isolado**: a semeadura tem só o tombstone retardatário, nenhuma reserva/agendamento/login junto — é o que faz o curto-circuito de rodada vazia ser de fato exercitado. |
| PADRÕES | ✅ | `backend-go.md`: nenhum handler mudou; toda a mudança é de service; permissão antes de I/O intacta; `actorUID` sempre do middleware; **cura + audit no mesmo `RunTransaction`**, nunca uma segunda escrita (AD-002); leituras da cadeia sempre com `tx.Get` injetado dentro de transação (R2 do Architect respeitado literalmente em todos os sites). `frontend-svelte.md`: `VinculoPessoaControl` continua componente puro de props; nenhum `goto` reativo novo; nenhum `if (browser)` entrou em jogo. |
| SEGURANÇA | ✅ | Nenhuma rota saiu de `r.Group(authMW)`; nenhum gate de papel mudou. A única mudança de autorização é o **sujeito** da trava (id canônico em vez do id persistido) — e o contrato `("", nil, nil)` de `ResolveChainSoft` é respeitado literalmente, então o R6 (soft-resolve devolvendo o id pedido, destravando para terceiros) não se materializa; há teste dedicado. `resolveVoluntarioEdicao` continua validando `roles.atendimento == "atendente"` **na canônica** (R5 fechado). Sem coleção nova ⇒ `firestore.rules` intocado, correto. Nenhum token/credencial em log. |
| CONFIG | ✅ | Nenhuma env var nova; `backend/.env.example` e os workflows sem diff — correto, a mordida não introduz configuração. `FIRESTORE_EMULATOR_HOST`/`FIREBASE_AUTH_EMULATOR_HOST` continuam cobertos por `just api`/`just test`. |
| NO EXTRAS | ⚠️ | Nada de scope creep **dentro do escopo P12** — o único acréscimo (guard de vazio no Caixa, Passo 27b) estava declarado no `Architect.md` §A9 item 3 e confirmado pela dona. **Mas a working tree carrega artefatos de OUTRA mordida** (`af-passes-prescricoes`), não produzidos por esta — ver Finding 3. |
| E2E | ✅ | `catalogo-pessoas-consistencia.test.ts` é smoke de **mutação real**, não só navegação: cria três Pessoas dirigindo a UI (nunca REST cru, preservando a canonização de `nameFold`/`phoneKey`), executa a mesclagem **pelo painel de `/membros/pessoas`** como a operadora faria, e asserta persistência (nome canônico no Caixa, estável entre recargas, com asserção negativa `toHaveCount(0)` sobre o nome absorvido). Idempotente (`clearAll` em `beforeAll`+`afterAll`, fixtures com sufixo por arquivo, nunca a `Pessoa` de um login semeado). Sem âncora em snackbar. Papéis `almoco`/`gestao` já existentes em `users.ts`. |

---

## Findings

### ⚠️ Finding 1 — Passo 34 marcado `[x]` com um sub-deliverable deliberadamente não entregue

`specs/2026-08-19-catalogo-pessoas-consistencia/tasks.md:503-506` pede três coisas ao Passo 34:
corrigir o item 2 da AD-046, criar a AD nova, e **"linha em *Mordidas concluídas*"**. As duas
primeiras estão feitas (`specs/STATE.md:607` AD-046 item 2 corrigido em linha com marcador explícito
`— **correção (catalogo-pessoas-consistencia, P12): nunca para tombstone.**`; `specs/STATE.md:607+`
AD-047 nova; `specs/STATE.md:786+` L-015 nova). A terceira **não** foi feita.

A razão está escrita no fim da AD-047 e no `status.json`: toda linha existente da tabela *Mordidas
concluídas* inclui o veredito da Fase 5, e adicionar uma sem veredito quebraria a convenção da
própria tabela. O raciocínio é bom e a omissão é declarada, não silenciosa — mas o passo está `[x]`
com um item aberto. **Ação após este relatório:** acrescentar a linha, agora que o veredito existe.

### ⚠️ Finding 2 — `specs/STATE.md:488` ainda repete a afirmação que o F10 desmentiu, sem cross-reference

A entrada AD-042 (P6) termina com: *"(o invariante de profundidade é 1; o teto é só defesa contra
dado corrompido)"*. É exatamente a frase que a AD-047 item 5 e a L-015 existem para corrigir — e ela
continua lá, sem nenhuma marca apontando para a correção.

O `Architect.md` §A10 e o Passo 34 proíbem reescrever **o D11 da P4** (spec arquivada) — e isso foi
respeitado. Mas a linha 488 não é a spec arquivada: é uma entrada da própria `STATE.md` viva, e o
Coder deu tratamento **diferente** a duas ocorrências da mesma família (AD-046 item 2 ganhou correção
em linha com marcador; AD-042 não ganhou nada). O resultado é que um leitor futuro que faça o mesmo
grep da L-015 (`"por invariante"`) acha primeiro a afirmação falsa e depois — ou nunca — a correção.
É uma instância residual, dentro da própria `STATE.md`, do defeito que a L-015 nomeia.

Não é blocker: a AD-047 e a L-015 corrigem o registro, e o comentário de **produção**
(`MaxMergeHops`, `backend/internal/pessoas/service.go:34-49`) foi reescrito corretamente para
*converge*. Sugestão de conserto de uma linha: um `— corrigido pela AD-047 (P12): converge para 1,
não é 1)` no fim da linha 488.

### ⚠️ Finding 3 — Working tree contaminada por outra mordida; coverage de `atendimento` diluída por ela

Não é produto desta mordida, mas afeta diretamente o `git status` e o commit:

- Untracked: `backend/internal/atendimento/passes_types.go` (223 linhas) e
  `backend/internal/atendimento/prescricao_service.go` (242 linhas)
- Modificado: `specs/2026-08-19-af-passes-prescricoes/status.json` (`current_step` 0 → 2,
  `completed_steps` `[]` → `[1]`) e `.../tasks.md` (Passo 1 marcado `[x]`)
- Untracked: `specs/2026-08-19-af-servicos-mensais/` (diretório inteiro)

Duas consequências:

1. **Esses arquivos NÃO podem entrar no commit da P12** — são da mordida #9+P3, que a própria P12
   decidiu que vem depois. Misturá-los desfaz o sequenciamento que a AD-047 e o ROADMAP acabaram de
   registrar.
2. O `status.json` de `af-passes-prescricoes` carrega, no próprio texto, **`GATE: Fase 4
   (sdd-codificador) não deve ser invocada sem aprovação explícita da dona`** — e o Passo 1 está
   marcado `[x]` com dois arquivos de produção no disco. Alguma sessão avançou a Fase 4 daquela spec
   apesar do gate. **Isso é decisão da dona, não minha** — só registro que está aí.
3. `prescricao_service.go` compila dentro do pacote `atendimento` sem nenhum teste — é a explicação
   mais provável para `atendimento` ser o pacote de coverage mais baixa (73.4%, contra 84–89% dos
   irmãos). Ou seja: **73.4% não é gap desta mordida**, é diluição pela outra.

### ⚠️ Finding 4 — O guard novo do Passo 27b não tem sensor nenhum

`frontend/src/routes/(app)/almoco/caixa/+page.svelte:647-655` (o guard de `edPessoaId === ""` em
`salvarEdicao`) não é coberto por Vitest nem por e2e:

- Vitest é estruturalmente impossível: `frontend/vite.config.ts:27,37` limita coverage a
  `src/lib/**` e exclui `src/lib/components/**`, e não existe **nenhum** `src/routes/**/*.test.ts`
  no repositório. O Coder verificou isso e documentou — a conclusão está certa.
- Mas o fallback natural (`.claude/conventions/testing.md`: guard de UI em rota é coberto por e2e)
  **também não foi feito**: `grep` pela mensagem `"Selecione uma pessoa para a reserva antes de
  salvar."` acha só o próprio `+page.svelte`, nada em `e2e/`.

O `Done:` do Passo 27b diz "as três superfícies bloqueiam vazio no cliente" — verifiquei por leitura
que bloqueiam, mas nada fica vermelho se alguém remover o guard. Atenuantes fortes: é um guard de 8
linhas espelhado de dois irmãos, é defesa em profundidade sobre um `400` do servidor que continua lá
(a rede de segurança real), e os guards pré-existentes das outras duas superfícies **também** não
têm e2e dedicado — ou seja, é a postura vigente do repo, não uma regressão introduzida aqui.

### ✅ Divergência 1 (Passo 30, e2e do F4) — **justificada, verificada independentemente, bem documentada**

Avaliei esta com atenção especial, como pedido, e **confirmei a premissa do Coder por leitura do
código, não pela palavra dele**: `reservas` é a primeira entrada de `classesUniformes`
(`backend/internal/pessoasmerge/service.go`, consulta `CollectionGroup(reservas).Where("pessoaId",
"==", duplicateID)`), e `planejarReapontamento`/`aplicarReapontamento` rodam **dentro da transação
principal** do `Merge`. Logo, no instante em que a mesclagem A→B commita, a reserva de A **já** tem
`pessoaId == B` (vivo). `GET /pessoas/B` devolve `redirectedFrom == ""`, e o
`VinculoPessoaControl` cai no estado "resolvida", nunca em "mesclada". **O cenário que o
`Architect.md` §Smoke item 2 descreve é genuinamente irreproduzível via UI** — não é o Coder
contornando dificuldade, é a spec pedindo um estado que a própria mordida acabou de tornar
inalcançável.

A solução (segundo par C/D, tombstone plantado por escrita direta em `mergedInto`) é a **mesma
técnica e a mesma justificativa** já usadas e documentadas nos testes de integração do backend desta
mordida (`tombstonear()` em `reserva_cadeia_integration_test.go` e
`voluntario_cadeia_integration_test.go`). E ela **não enfraquece o sinal**: o estado "mesclada" do
componente depende exclusivamente de `redirectedFrom` vir preenchido no `GET /pessoas/{id}`, que é
idêntico quer o tombstone tenha nascido de um `Merge` real ou de uma escrita direta. O teste continua
provando o que F4 precisa provar.

Documentação: comentário de 55 linhas no topo de
`frontend/e2e/catalogo-pessoas-consistencia.test.ts:14-36` **e** AD-047 item 6 em `specs/STATE.md`.
Correto nos dois lugares. A consequência de contagem (três `test()` em vez de dois, porque F4 virou
cenário independente e `authedPage` fixa um papel por teste) também está declarada.

**Veredito da divergência: aceita.**

### ✅ Divergência 2 (AD-047 + L-015 novas, AD-046 item 2 corrigida) — **correta**

- **AD-046 item 2** (`specs/STATE.md:607`): corrigida **em linha, com marcador explícito** — a frase
  original é preservada e anotada com o que ela nunca descreveu (`pessoaIdentity` devolvia o nome
  congelado do tombstone, nunca o placeholder, porque tombstone é `snap != nil`). É exatamente o que
  o Passo 34 pediu, e o tratamento certo: não é reescrita retroativa silenciosa.
- **AD-047**: seis itens numerados cobrindo os dois resolvedores, a cura A4, o F2, a tabela
  `classesUniformes` nos oito pontos, o F10 com a correção do D11, e a divergência do e2e. Traz seção
  `**Sensores:**` com os números reais e a nota de que a linha de *Mordidas concluídas* fica para
  depois da Fase 5. Não reescreve o D11 da P4 arquivada — conforme A10.
- **L-015**: bem construída, com gatilho acionável ("toda frase que use *por invariante*/*garante*
  precisa nomear a linha de código que o mantém") e distinção explícita da L-012. Consistente com o
  código: `MaxMergeHops` adotou *converge*, e `BR-ACL-019` também.

Ressalva única: o Finding 2 acima — a própria `STATE.md:488` continua sendo um contraexemplo vivo da
L-015 recém-escrita.

### 🟢 Nota informativa 1 — Divergência do Passo 27b, verificada e correta

O `Architect.md` afirma que as **duas** superfícies do Almoço chamam `patchPessoaId` sem guard.
Conferi: `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/+page.svelte:118` **já
tinha** o guard desde a P11, com a mensagem `"Selecione ou crie uma pessoa antes de salvar a
reserva."`. O Coder acrescentou só o guard que faltava (Caixa) e preservou o pré-existente sem
reescrever a mensagem. Decisão certa — reescrever teria sido churn sem ganho. A premissa errada é da
spec, não da implementação.

### 🟢 Nota informativa 2 — Critério de aceite do R9 cumprido, verificado por leitura

Tracei `classesUniformes` pelos oito lugares que o Architect enumera: `lerClasses` (Preview + tx
principal + `reconcileRound`), `contarClasses`, `planejarReapontamento`, o laço de `medirResiduo`, o
curto-circuito `todasClassesZero`, `Referencias.somar`, `fraseClasses`, e `contarOperacoes`/
`contarOperacoesRodada` (que trocaram arity-por-classe por `documentosDistintos`). **Nenhum dos oito
nomeia classe alguma.** Acrescentar uma sexta entrada uniforme (o que a #9+P3 vai fazer com passes) é
literalmente acrescentar um `classeReferencia{}` ao slice. A promessa feita em troca da precedência
sobre a #9+P3 foi cumprida, e a entrada do F10 — de uma **coleção diferente** das outras — é a prova
mais exigente disso.

### 🟢 Nota informativa 3 — Achado fora de escopo herdado, não mexido

`docs/journeys-admin-delegador.yaml` referencia `/admin/pessoas`, rota deletada desde a P9. Staleness
anterior a esta mordida inteira, fora da lista *Arquivos a Modificar* do `Architect.md`. O Coder o
registrou e não o tocou — correto. Fica como candidato a quick task.

---

## Veredito

- [ ] **PASS** — todos os critérios ✅, pronto para arquivar
- [x] **PARTIAL PASS** — apenas ⚠️, arquivar com gaps anotados
- [ ] **FAIL** — um ou mais ❌, items específicos devem voltar pro Coder

**Nenhum ❌.** Todos os sensores computacionais verdes com números re-verificados do zero (720/0/0
backend sob emulador, 540 Vitest, 112 e2e, lint/check/build limpos), e os nove critérios semânticos
atendidos — oito ✅ e um ⚠️ (NO EXTRAS, por contaminação da working tree vinda de outra mordida, não
por scope creep desta).

As **duas divergências de spec** que motivaram a atenção especial foram avaliadas com verificação
independente contra o código e **as duas se sustentam**. A do e2e (F4) é o caso mais interessante: a
spec pedia um cenário que a própria implementação tornou inalcançável, e o Coder descobriu isso
**rodando** o teste, não deduzindo — depois resolveu com a técnica que o resto da mordida já usava e
documentou nos dois lugares certos.

Os quatro ⚠️ são pequenos, dois deles nem são desta mordida:

| # | Gap | Custo do conserto |
|---|---|---|
| 1 | Linha em *Mordidas concluídas* da `STATE.md` (esperava por este veredito) | 1 linha — **fazer agora** |
| 2 | `STATE.md:488` sem cross-reference para a correção da AD-047 | 1 linha |
| 3 | Working tree com artefatos da `af-passes-prescricoes` (+ gate de Fase 4 daquela spec aparentemente ultrapassado) | decisão da dona — **não commitar junto** |
| 4 | Guard do Passo 27b (Caixa) sem sensor | e2e opcional; postura consistente com os guards irmãos |

**Recomendação:** fechar o Finding 1 (a linha da tabela, com o veredito PARTIAL PASS), opcionalmente
o Finding 2, e então arquivar. O Finding 3 é decisão de commit, não de implementação. O Finding 4
cabe como follow-up.
