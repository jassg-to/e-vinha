# Eval Report: Catálogo de Pessoas — Merge de duplicatas (P4)

> Fase 5 — Avaliação pós-implementação.
> **2ª rodada (2026-08-01)**, após o follow-up de testes do Coder (Steps F1–F5).
> A 1ª rodada, no mesmo dia, deu **FAIL** — resumo preservado abaixo.

**Ressalva de método, declarada de saída:** o skill pede avaliador de contexto fresco, sem acesso ao
raciocínio do coder. Esta rodada não tem isso — a mesma sessão avaliou, consertou e reavaliou.
A compensação foi não confiar em nenhuma afirmação anterior: todos os sensores foram re-executados do
zero, e o gate de mutação foi refeito de forma independente, a partir do `service.go` extraído do
`git show HEAD`, com **nove mutantes novos** que o follow-up não tinha mirado. Quem quiser a garantia
que o skill descreve precisa rodar a Fase 5 numa sessão limpa.

---

## Resumo da 1ª rodada (FAIL)

Sensores todos verdes, nenhum defeito funcional — e cinco mutações que invertiam regras centrais do
`Analyst.md` passavam com a suíte inteira verde: o seletor de origem de `Name`/`Phone`, o recálculo
de `NameFold`/`PhoneKey`, a união de `nicknames`/`uids`, o seletor de `endereco`/`autorizaImagem`, e
`showEndereco := true` (vazamento aberto de `BR-MBR-009`). `Preview` tinha 9.5% de cobertura e nenhum
teste de I/O. Veredito: FAIL no critério TESTS, com a ressalva explícita de que o reparo era de teste,
não de implementação.

## Integridade do follow-up

Checagem de primeira ordem para um follow-up declarado "só testes":

| Verificação | Resultado |
|---|---|
| `git diff` em código de produção | ✅ **vazio** |
| `service.go` idêntico ao `HEAD` (sem resíduo de mutante) | ✅ sim, byte a byte |
| Arquivos alterados | 2 de teste Go, 1 de teste e2e, 3 artefatos da spec |

## Computational Sensors

| Check | Result |
|-------|--------|
| Backend `go vet ./...` | ✅ 0 erros |
| Backend `go test -p 1 -count=1 ./...` | ✅ todos os pacotes `ok` |
| Integration de `pessoasmerge` executou (não skipou) | ✅ **0 skips** — verificado explicitamente |
| Backend coverage `pessoasmerge` | ✅ **86.0%** ≥ 80% (era 75.1%) |
| Backend coverage vizinhos | ✅ `membros` 91.8% · `almoco` 83.7% · `pessoas` 81.6% · `atendimento` 76.1% — sem regressão |
| Frontend `npm run lint` | ✅ prettier + eslint limpos |
| Frontend `npm run check` | ✅ 603 arquivos, 0 erros, 0 warnings |
| Frontend `npm run build` | ✅ adapter-static limpo |
| Frontend Vitest | ✅ 39 arquivos / 419 testes |
| E2E completa | ✅ **80/80** |

## Gate de mutação

Cada mutante inverte uma regra e a suíte tem de derrubar ao menos um teste. Baseline extraída do
`git show HEAD`; produção restaurada e conferida ao final.

| # | Mutação | Regra | Resultado |
|---|---|---|---|
| 1 | Ignora seletor de `Name`/`Phone` | D2 / Behaviour (a) | ☠️ morto |
| 2 | Não recalcula `NameFold`/`PhoneKey` | Rules | ☠️ morto |
| 3 | Não une `nicknames`/`uids` | Behaviour (b) | ☠️ morto |
| 4 | Ignora seletor de `endereco`/`autorizaImagem` | D9 | ☠️ morto |
| 5 | `showEndereco := true` | **BR-MBR-009** | ☠️ morto |
| 6 | Não re-aponta `agendamentos` na tx principal | AD-002 / D14 | ☠️ morto (pela contagem `Reapontadas`) |
| 7 | `dataRegistro` consolidado vira o do target | D9 / R1-W8 | ☠️ morto |
| 8 | Não grava o tombstone na duplicata | D5 / D11 | ☠️ morto (6 testes) |
| 9 | Remove o gate de `secretario` dentro da tx | D15 | ☠️ morto |
| 10 | Remove o teto de 500 escritas | D7 | ☠️ morto |
| 11 | Não grava o audit `entityType: "membro"` | D10 / R1-W2 | ☠️ morto (2 testes) |
| 12 | Consolidado fica só com renovações do target | D9 / BR-MBR-004 | ☠️ morto |
| 13 | Buscas param de filtrar tombstoned | D5 / Step 4 | ☠️ morto (4 testes) |
| 14 | Reader local deixa de ler `createdAt`/`createdBy` | Finding 3 desta rodada | ⚠️ **SOBREVIVEU** |

**13 de 14 mortos.** Os mutantes 6–13 nunca foram alvo do follow-up — são a metade da suíte que já
existia, e ela se sustenta. O 14 é o único buraco restante, tratado no Finding 3.

## Semantic Evaluation

| Criterion | Verdict | Detail |
|-----------|---------|--------|
| CONTRACT | ✅ | Todos os arquivos de *Files to Create* existem; os 24 de *Files to Modify* foram tocados. API bate com o contrato. Uma divergência de desenho documentada — Finding 3 |
| BEHAVIOUR | ⚠️ | Os 13 comportamentos do `Analyst.md` implementados e agora **provados por mutação**. Resta uma exigência do Step 28 não cumprida na tela de resultado — Finding 2 |
| EDGE CASES | ⚠️ | 17 dos 18 cenários cobertos em código e teste. `POST` com os dois IDs vazios devolve 500 em vez de 400 — Finding 1 |
| TESTS | ⚠️ | Era ❌. Reparado: `Preview` ganhou integration real, a escolha campo a campo é asseverada no doc persistido, e 13 de 14 mutantes morrem. Sobra um buraco nomeado — Finding 3 |
| PATTERNS | ✅ | AD-002 nas três transactions, leituras antes de escritas, camadas handler/service/types, gates nos momentos certos (D15), guard reativo herdado com `if (!browser)`, Svelte 5 runes, pt-BR em UI e erros |
| COVERAGE | ✅ | Backend `pessoasmerge` **86.0%** ≥ 80%; frontend 84.68% ≥ 70% |
| NO EXTRAS | ✅ | Nada além do spec; o follow-up não adicionou código de produção |

## Findings

> **Estado após o reparo de 2026-08-02:** Findings 1 e 3 **fechados**; Finding 2 **aceito como está**
> por decisão da dona (o `pessoaId` não é dado que o usuário manuseia, então a janela entre `Preview`
> e `POST` não vale a complexidade). Detalhe no rodapé.

### ✅ 1 — EDGE CASES: `POST` com os dois IDs vazios → 500 em vez de 400 — **FECHADO**

`backend/internal/pessoasmerge/service.go:247` — o atalho de IDs iguais é
`p.TargetID != "" && p.TargetID == p.DuplicateID`, então dois IDs vazios escapam e chegam ao
Firestore, que devolve `InvalidArgument`. Não sendo `*HTTPError`, `handler.go:114` mapeia para
**500 "erro interno"**. O handler do `GET` valida params vazios (`handler.go:43`); o do `POST` não.
Nenhuma escrita acontece e a UI não produz o caso. Inalterado desde a 1ª rodada (era Finding 4).

### ⬜ 2 — BEHAVIOUR (frontend): tela de resultado não relata ID resolvido — **ACEITO**

`frontend/src/routes/(app)/admin/pessoas/+page.svelte:388-410` — o Step 28 pede que, após o sucesso,
o `MergeResult` informe qual registro foi de fato usado quando `resolvedTargetId`/`resolvedDuplicateId`
diferem do enviado. O aviso existe só na fase de comparação (`:185`). Janela estreita (alguém mesclar
um dos dois entre o `Preview` e o `POST`), mas é a que o `MergeResult` foi desenhado para cobrir.
Inalterado desde a 1ª rodada (era Finding 5... 6).

### ✅ 3 — TESTS: o drift do reader local duplicado continua sem rede — **FECHADO**

`backend/internal/pessoasmerge/service.go:64` duplica o `snapToPessoa` privado de `pessoas`, contra o
que o D3 decidiu justamente para evitar drift. O `Merge` reescreve os **dois docs de `Pessoa` inteiros**
(`:352`, `:359`) a partir do struct montado por esse reader: campo que o reader local não lê é campo
que a mesclagem **zera em silêncio**.

Na 1ª rodada isto era risco futuro. O mutante 14 mostra que é verificável **hoje**: remover a leitura
de `createdAt`/`createdBy` do reader local — que faz toda mesclagem apagar a autoria e a data de
criação das duas `Pessoa`s — deixa a suíte inteira verde. Nenhum teste olha esses dois campos depois
de um merge.

Fecha com uma asserção no teste que já existe
(`merge_integration_test.go:TestIntegration_Merge_SeletorDuplicate_...`): capturar `createdAt`/`createdBy`
das duas `Pessoa`s antes do merge e conferir que sobreviveram — o que também instala a rede para o
próximo campo que entrar em `pessoas.Pessoa`.

**Por que ⚠️ e não ❌, sendo que a 1ª rodada reprovou por mutante sobrevivente:** a distinção é de
natureza, não de contagem. Na 1ª rodada o que sobrevivia era a inversão de comportamento que o
`Analyst.md` promete ao usuário — a escolha campo a campo e uma restrição de segurança. Aqui o que
sobrevive é metadado de documento que nenhuma linha do spec menciona no escopo da mesclagem. Nenhum
comportamento prometido está desguardado.

## Verdict

- [ ] **PASS**
- [x] **PARTIAL PASS** — 3 ⚠️, nenhum ❌. Pode arquivar com as ressalvas anotadas, ou fechá-las antes.
- [ ] **FAIL**

O veredito FAIL da 1ª rodada está **levantado**. O critério que reprovava (TESTS) foi reparado com
código de produção intocado — verificado por `git diff` vazio — e a suíte agora se sustenta sob
pressão adversarial: 13 de 14 mutantes morrem, incluindo os oito que exercitam a metade da suíte que
nunca foi alvo do reparo. Cobertura de `pessoasmerge` 75.1% → 86.0%; todos os sensores verdes,
integration confirmadamente executando sob emulator (0 skips) e 80/80 e2e.

As três ressalvas são pequenas e independentes entre si: uma de robustez a entrada malformada que a UI
não produz (1), um aviso de UI de janela estreita (2), e uma asserção de teste que fecha um risco de
manutenção nomeado desde a Fase 2 (3). Nenhuma bloqueia arquivamento.

Se a dona quiser fechar alguma antes de arquivar, a de melhor retorno é a **3** — é uma asserção em
teste que já existe, e é a única das três que protege contra perda silenciosa de dado.

---

## Reparo dos Findings 1 e 3 (2026-08-02)

Decisão da dona: fechar 1 e 3, **aceitar o 2** — `pessoaId` não é dado que o usuário manuseia, então
a janela entre `Preview` e `POST` não justifica a complexidade na tela de resultado.

**Finding 1 — código de produção.** Helper `requireIDs` novo em
`backend/internal/pessoasmerge/service.go`, chamado no topo de `Preview` **e** de `Merge`, antes de
qualquer I/O. Devolve `400 "informe targetId e duplicateId"` — a **mesma** mensagem que o handler do
`GET` já usava, para os dois endpoints responderem igual. Com o ID vazio barrado antes, a checagem de
IDs iguais perdeu a guarda `!= ""` que a tornava furada quando os dois vinham vazios. Testes novos em
`service_test.go` (`TestPreview_IDsVazios_Returns400`, `TestMerge_IDsVazios_Returns400`), com cliente
`nil` e três casos cada — os dois vazios, só o target, só o duplicate. Rodar com cliente `nil` **é** a
prova de que o 400 sai antes de tocar Firestore: qualquer I/O ali estouraria.

**Finding 3 — teste.** `TestIntegration_Merge_SeletorDuplicate_...` passou a capturar
`createdAt`/`createdBy` das duas `Pessoa`s antes da mesclagem e a conferir que sobreviveram ao
rewrite de doc inteiro (helper `snapCriacao` + tipo `criacao`). A asserção cobre os dois lados — o
sobrevivente e o tombstone — e é a rede genérica para o próximo campo que entrar em `pessoas.Pessoa`.

**Gate de mutação reaberto — 14 de 14 mortos**, incluindo os dois que interessam:

| # | Mutação | Antes | Agora |
|---|---|---|---|
| 14 | Reader local deixa de ler `createdAt`/`createdBy` | ⚠️ sobrevivia | ☠️ morto |
| 15 | Remove o gate novo de IDs vazios | — | ☠️ morto |

Os outros doze seguem mortos. Cobertura `pessoasmerge` 86.0% → **86.2%**. Sensores: `go vet` limpo,
backend completo sob emulator, `lint`/`check`/`build` limpos, 419 Vitest, **80/80 e2e**.

**Um susto no caminho, que vale como lição operacional.** A primeira suíte e2e após o reparo deu duas
falhas (`atendimento.test.ts:220`, `catalogo-pessoas.test.ts:63`), reproduzíveis em isolamento — o que
descarta flake. O log do backend mostrou `POST /atendimento/agendamentos` devolvendo `500` após **27
segundos**. Não era regressão: `CreateAgendamento` não toca nada que o reparo mudou. Era o **emulator
degradado** depois de horas de churn pesado (suíte completa dezenas de vezes, o teste de teto semeando
500 docs por execução, e subcoleções `reservas` órfãs acumuladas). Emulator reiniciado do zero: os
mesmos dois arquivos passam em **14s** contra 1.2min, e a suíte inteira volta a 80/80. Isso também
explica retroativamente o "flake" de `atendimento.test.ts:141` registrado na 1ª rodada. Regra prática:
e2e lenta com `500` em transaction é sinal de emulator saturado, não de código — reiniciar antes de
investigar.

**Verdict permanece PARTIAL PASS**, agora com **1 ⚠️ aceito** em vez de 3 em aberto. Nada bloqueia
arquivamento.
