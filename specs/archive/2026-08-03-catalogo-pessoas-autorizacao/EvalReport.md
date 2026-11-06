# Eval Report: Catálogo de Pessoas — Autorização por Pessoa (P5)

> Fase 5 — avaliação pós-implementação, três rodadas.
> **Rodada 3** (2026-08-03), sobre o Step 51 — o fechamento do R2-1. Está logo abaixo.
> A Rodada 2 (Steps 48-50) devolveu **PARTIAL PASS** e está em `## Rodada 2`; a Rodada 1
> (commit `f0750f0`) devolveu **FAIL** e está em `## Rodada 1 — registro`.
> Avaliadores sem acesso ao raciocínio do coder — contexto fresco.
> Árvore avaliada: `f0750f0` + working tree (12 arquivos; **nenhuma linha de produção no
> backend** foi tocada em nenhuma das três rodadas de correção).

---

# Rodada 3 — Step 51

## Sensores Computacionais (Rodada 3)

Stack real de pé durante toda a avaliação.

| Check | Resultado |
|-------|-----------|
| Backend lint (`go vet ./...`) | ✅ 0 problemas |
| Backend tests (`go test -p 1 -count=1 ./...`, emulador ao vivo) | ✅ **556** testes, 0 falhas, **0 skips** |
| Backend coverage | ⚠️ `admin` **79,3%** · `atendimento` 72,1% · `audit` 0,0% — abaixo de 80%. `almoco` 83,6% · `membros` 89,5% · `middleware` 100% · `pessoas` 83,9% · `pessoasmerge` 85,6% ✅ |
| Frontend lint / check / build | ✅ limpos (613 arquivos, 0 erros, 0 avisos) |
| Frontend coverage (`vitest --coverage`) | ✅ 85,8% stmts / 94,35% branch / 83,84% funcs (limite 70) — 45/45 arquivos, 461/461 testes |
| E2E Playwright (stack real) | ✅ 83/83 |

### Mutação — as quatro, agora contra a suíte completa dos pacotes

O Step 34c estabeleceu que passar isolado não é passar na suíte (R2-B3). As mutações das
rodadas anteriores foram refeitas do zero **sem `-run`**, rodando os pacotes inteiros, em
cópia isolada do backend; repositório real intocado.

| Mutação | Testes derrubados |
|---|---|
| **A** — `createdBy = pr.PessoaID` → `pr.UID` (7 write sites) | ✅ **7**, nos 3 pacotes |
| **B** — some o `len(other.uids) == 0` do D7 | ✅ **2** |
| **C** — filtro por ator do `GetAudit` vira no-op (`if false`) | ✅ **1** (era 0 na Rodada 2) |
| **D** — `Where("actorPessoaId", …)` → `Where("actorUid", …)`, o rename do D8 pela metade | ✅ **1** (era 0) |

## Avaliação Semântica (Rodada 3)

| Critério | Verdito | Detalhe |
|-----------|---------|--------|
| CONTRACT | ✅ | Inalterado. Nada de produção mudou desde `f0750f0`. |
| BEHAVIOUR | ✅ | Inalterado desde a Rodada 2. |
| EDGE CASES | ✅ | Inalterado. |
| TESTS | ⚠️ | O R2-1 está fechado e verificado (mutações C e D). Sobram: o net inteiro invisível ao CI (R3-1), um teste vazio pré-existente (R3-2) e o pacote `audit` sem teste (R2-4). |
| PATTERNS | ✅ | O Step 51 é só teste, no arquivo e no estilo certos (integration em `*_integration_test.go`, AD-008). |
| COVERAGE | ⚠️ | `admin` 79,0% → **79,3%**, ainda abaixo de 80. `atendimento` 72,1%, `audit` 0,0%. |
| NO EXTRAS | ✅ | O Step 51 acrescenta um teste e nada mais. |

## Findings (Rodada 3)

### R3-1. ⚠️ **Toda a rede de regressão da P5 é invisível ao CI**

Achado novo, e o mais consequente das três rodadas — não porque algo esteja errado no
código, mas porque determina se tudo o que as rodadas 1-3 construíram vai pegar alguma
coisa no próximo PR.

O job de backend do CI é `checkout → setup-go → vet → build → go test ./...`
([preview.yaml:55](.github/workflows/preview.yaml#L55),
[deploy.yaml:43](.github/workflows/deploy.yaml#L43)). **Não há emulador Firestore**: nenhum
service container, nenhum `firebase emulators:start`, nenhum Java — e o `firebase-tools`
que aparece nos workflows está só nos passos de *deploy* (linhas 103/137/163), nunca no job
de teste. Sem emulador, `newTestClient` cai no
`net.DialTimeout("tcp", "localhost:8080", 2s)` e faz `t.Skipf`
([service_integration_test.go:33](backend/internal/admin/service_integration_test.go#L33)).

Consequência medida: **222 das 524 funções `Test` da árvore (~42%)** vivem em arquivos que
dependem do emulador. Entre elas, **100% do que as três rodadas construíram**:

| Teste | Rodada | Roda no CI? |
|---|---|---|
| `almoco/autoria_integration_test.go` (4 testes) | 1→2 | ❌ skip |
| `TestIntegration_CreateAgendamento_CreatedByIsPessoaID` | 1→2 | ❌ skip |
| `TestIntegration_CreateMembro_CreatedByIsPessoaID` | 1→2 | ❌ skip |
| `TestPatchRoles_LastAdminConflict_IgnoraAdminSemLogin` | 1→2 | ❌ skip |
| `TestDesvincularLogin_IgnoraAdminSemLogin` | 1→2 | ❌ skip |
| `TestGetAudit_FiltraPorActorPessoaID` | 2→3 | ❌ skip |

Dito de outro jeito: **as quatro mutações A/B/C/D passariam verdes no CI**. A rede existe e
funciona, mas só na máquina de quem lembrar de subir o emulador e rodar à mão. O e2e
também não está no CI (nenhum `playwright` nos workflows), então os 83 têm a mesma
natureza.

Isto é **pré-existente e fora do escopo da P5** — nenhum step prometeu cobertura de
integração no CI, e o AD-008 registra conscientemente o padrão de skip. O que não está
registrado em lugar nenhum é a *consequência*: que o gate de PR não exercita nada que toque
Firestore. Fica aqui porque uma rede de regressão que ninguém roda automaticamente é uma
rede pela metade, e as três rodadas foram gastas justamente construindo essa rede.

**Armadilha para quem for consertar:** o CI roda `go test ./...` **sem `-p 1`**, enquanto o
[justfile](justfile) usa `-p 1`. Acrescentar um emulador ao CI sem acrescentar também o
`-p 1` faria os pacotes rodarem em paralelo contra um único emulador compartilhado — e as
asserções de contagem exata que as Rodadas 2 e 3 introduziram (`len(todos) != 3`,
`len(audits) != 1`) passariam a piscar de forma intermitente.

### R3-2. ⚠️ Menor, pré-existente — `TestGetAudit_AdminCanList` não assere nada

[service_integration_test.go:650-663](backend/internal/admin/service_integration_test.go#L650-L663)
chama `GetAudit` e termina em `_ = entries`. Só verifica que a chamada não devolve erro
sobre uma coleção recém-limpa. Conta no total de testes e não segura nada — é o tipo de
teste que a Rodada 1 descreveu como "declarado e não coberto", numa forma mais branda.
Não é da P5 (é anterior), mas está na mesma função sob teste do Step 51.

### R3-3. ✅ Step 51 verificado — o R2-1 está genuinamente fechado

Reverificado sem confiar no relato. `TestGetAudit_FiltraPorActorPessoaID`
([service_integration_test.go:664](backend/internal/admin/service_integration_test.go#L664))
usa o write path real (`PatchRoles`) em vez de semear documentos — decisão certa e não
óbvia: seed manual casaria com o próprio seed e deixaria passar um descasamento entre o
campo gravado e o campo consultado, que é exatamente o modo de falha do rename do D8. As
asserções cobrem os quatro ângulos (só o autor pedido volta; contagens 1 e 2; o filtro
**estreita**; autor sem ações devolve vazio), e é a de estreitamento que mata o mutante C.
Passa isolado **e** dentro da suíte completa, com 0 skips. Sem `t.Parallel` em lugar nenhum
do backend, então a contagem exata é determinística.

### Carregados das rodadas anteriores, sem mudança

- **R2-2** ⚠️ — a carga inicial da auditoria ainda chama `getAudit({})`, e `GetAudit` sem
  filtro faz `GetAll()` sem teto ([service.go:513](backend/internal/admin/service.go#L513)).
  A frase imprecisa do `status.json` foi corrigida na nota do Step 51.
- **R2-3** ⚠️ — `atendimento` 72,1% e `audit` 0,0% seguem abaixo do limite; `admin` subiu
  para 79,3%.
- **R2-4 / R2-5 / R2-6 / R2-7** ⚠️ — unit de `audit.Data`, sequência composta do Step 39b,
  comentário do D7 no merge, `AppBar` na lista de arquivos. Abertos por decisão explícita.
- **R2-8 / R2-9** ⚠️ — o campo de telefone que o `PessoaPicker` traz para a tela de
  auditoria; o e2e do Step 47 sem a asserção "sem reload" (decisão registrada da dona).

## Verdict (Rodada 3)

- [ ] **PASS**
- [x] **PARTIAL PASS** — nenhum ❌. O R2-1 está fechado e verificado por mutação; o que
      sobra é ⚠️, e o mais importante deles é ambiental e pré-existente
- [ ] **FAIL**

As três rodadas fecharam tudo o que era promessa não cumprida. **Nenhuma linha de produção
do backend precisou mudar em nenhuma delas** — o que falhava era sempre a rede de
regressão, nunca o comportamento. Isso é um bom sinal sobre a Fase 4 e um mau sinal sobre o
quanto "os testes passam" valia como evidência antes das mutações.

Nada bloqueia o arquivamento. Se for para fazer mais alguma coisa nesta spec, a ordem por
retorno é:

1. **R3-1** — decidir se o CI ganha emulador. É a diferença entre ter uma rede e ter uma
   rede que alguém precisa lembrar de acionar. Se ganhar, entra junto o `-p 1`. É trabalho
   de infra, não desta spec — cabe uma entrada própria no `STATE.md`.
2. **R2-2** — teto na carga inicial da auditoria, ou registro explícito de que não tem.
3. **R2-4 / R2-5 / R2-6 / R2-7 / R3-2** — os menores, se e quando.

---

# Rodada 2 — Steps 48-50

## Sensores Computacionais

Stack real de pé durante toda a avaliação (emulador Firestore+Auth, backend, Vite) —
sem ela os integration tests pulariam em silêncio.

| Check | Resultado |
|-------|-----------|
| Backend lint (`go vet ./...`) | ✅ 0 problemas |
| Backend tests (`go test -p 1 -count=1 ./...`, emulador ao vivo) | ✅ **555** testes, 0 falhas, **0 skips** (eram 547) |
| Backend coverage | ⚠️ `admin` **79,0%** (era 77,3%) · `atendimento` 72,1% · `audit` 0,0% — abaixo de 80%. `almoco` 83,6% · `membros` 89,5% · `middleware` 100% · `pessoas` 83,9% · `pessoasmerge` 85,6% ✅ |
| Frontend lint (`prettier` + `eslint`) | ✅ limpo |
| Frontend check (`svelte-check`) | ✅ 0 erros / 0 avisos (613 arquivos) |
| Frontend build (`adapter-static`) | ✅ limpo |
| Frontend coverage (`vitest --coverage`) | ✅ 85,8% stmts / 94,35% branch / 83,84% funcs (limite 70) — 45/45 arquivos, **461/461** testes (eram 459) |
| E2E Playwright (stack real) | ✅ **83/83** (eram 81) |

### Testes de mutação — verificação independente dos três fechamentos

O `status.json` declara que os três itens devolvidos foram validados **por mutação**.
Essa declaração foi refeita aqui do zero, em cópia isolada do backend; repositório real
intocado. Foi exatamente a técnica que expôs os falsos-verdes da Rodada 1, então nenhuma
das afirmações do coder foi aceita sem repetir o experimento.

| Mutação | Rodada 1 | Rodada 2 | Leitura |
|---|---|---|---|
| **A** — `createdBy = pr.PessoaID` → `pr.UID` nos 7 write sites (`almoco`×4, `atendimento`, `membros`) | ❌ 1 teste falha | ✅ **7 testes falham, nos 3 pacotes** | Finding 1 fechado de verdade. |
| **B** — remover `len(other.uids) == 0` do filtro do D7 (`service.go:410` + `vinculo_service.go:154`) | ❌ nenhum teste falha | ✅ **2 testes falham** | Finding 3 fechado. |
| **C** — `if actorPessoaID != ""` → `if false` em `GetAudit` (filtro por ator vira no-op) | — | ❌ **`admin` continua verde** | Gap novo — ver Finding R2-1. |

Mutação reversa no frontend (a única forma de provar que o e2e novo é sensor, e não
decoração): `+page.svelte` revertido para `api.getAudit({})` →
`e2e/auditoria.test.ts:61` **falha** com `Received: "http://localhost:8081/api/v1/audit"`.
O arquivo foi restaurado em seguida; `git status` idêntico ao do início da avaliação.
O e2e pega o bug original da Rodada 1.

## Avaliação Semântica

| Critério | Verdito | Detalhe |
|-----------|---------|--------|
| CONTRACT | ✅ | Inalterado desde a Rodada 1. Os compostos de `audit` em `firestore.indexes.json` conferem (`actorPessoaId`+`timestamp DESC`, `targetId`+`timestamp DESC`) e agora têm consumidor real. |
| BEHAVIOUR | ✅ | O filtro por seleção no catálogo foi entregue (Analyst 113-114 / Delta AU1/AUD2): `AuditFilter` usa `PessoaPicker`, a página chama `getAudit({actorPessoaId})`, o backend usa o índice. Era o ❌ da Rodada 1. |
| EDGE CASES | ✅ | As duas metades do D7 agora têm rede (mutação B). Permanece só o D7 no merge, garantido por álgebra e sem comentário (R2-6, não bloqueante). |
| TESTS | ⚠️ | Step 34 agora entrega o que declara, em cada pacote e com `Principal` discriminante. Sobram lacunas não declaradas: o filtro por ator do `GetAudit` sem cobertura (R2-1) e o pacote `audit` sem teste (R2-4). |
| PATTERNS | ✅ | Nada de produção mudou no backend. No frontend: Svelte 5 runes, strings pt-BR, sem `goto` em `$:` (nenhum guard novo). `allowCreate={false}` segue o precedente da mesclagem. |
| COVERAGE | ⚠️ | Frontend folgado (85,8% vs. 70). Backend com 3 pacotes abaixo de 80% (`admin` subiu 77,3 → 79,0). |
| NO EXTRAS | ✅ | As mudanças ficam dentro dos Steps 48-50. |

## Findings

### R2-1. ✅ FECHADO pelo Step 51 — o filtro `actorPessoaId` do `GetAudit` não tinha rede nenhuma

> **Fechado depois da avaliação**, a pedido da dona.
> `TestGetAudit_FiltraPorActorPessoaID`
> ([service_integration_test.go:664](backend/internal/admin/service_integration_test.go#L664))
> monta dois admins agindo sobre um alvo pelo write path **real** (`PatchRoles`, não seed
> manual — documento semeado casaria com o próprio seed em vez de com o que o service
> grava, R2-N16) e exige que o filtro **estreite**: `len(deB) < len(todos)`, só o autor
> pedido volta, as contagens batem e autor que nunca agiu devolve vazio.
> Reverificado por mutação: **(C)** o ramo desligado (`if false`) e **(D)** o rename do D8
> feito pela metade (`Where("actorPessoaId", …)` → `Where("actorUid", …)`) agora **derrubam
> o teste** — antes nenhum dos dois derrubava nada.
> Backend depois do Step 51: `go vet` limpo, **556** testes, 0 skips, `admin` 79,0% → **79,3%**.
> Nada de produção mudou. O texto original do achado fica abaixo, para o registro.

Novo. É a funcionalidade central do Step 50 e **nada verifica que ela filtra**.

A mutação C desliga o ramo inteiro ([service.go:502-506](backend/internal/admin/service.go#L502-L506))
e o pacote `admin` continua verde. Os quatro `GetAudit` dos testes passam `""` no
parâmetro `actorPessoaID` — cobrem o caminho sem filtro e o `targetId`, nunca este:

| Call site | 3º arg (`actorPessoaID`) |
|---|---|
| [service_integration_test.go:524](backend/internal/admin/service_integration_test.go#L524) | `""` |
| [service_integration_test.go:605](backend/internal/admin/service_integration_test.go#L605) | `""` |
| [service_integration_test.go:659](backend/internal/admin/service_integration_test.go#L659) | `""` |
| [service_integration_test.go:689](backend/internal/admin/service_integration_test.go#L689) | `""` |

O e2e novo não tapa o buraco: ele assere sobre a **query string que sai**
([auditoria.test.ts:61](frontend/e2e/auditoria.test.ts#L61)), nunca sobre o conjunto que
volta. Um erro de nome de campo (`actorPessoaId` → `actorUid`, exatamente o rename do D8)
deixaria os 555 backend + 461 vitest + 83 e2e verdes e a tela devolvendo tudo para
qualquer autor escolhido.

Não é regressão de um passo declarado — nem o Step 43 nem o Step 50 prometem esse teste.
É a mesma classe de lacuna que a Rodada 1 apontou (comportamento sem rede de regressão),
uma camada abaixo.

### R2-2. ⚠️ A leitura sem teto continua na carga inicial — e o `status.json` diz que saiu

O `status.json` afirma: *"sai o getAudit({}) que puxava a colecao inteira"*. Não saiu.

[auditoria/+page.svelte:19](frontend/src/routes/(app)/admin/auditoria/+page.svelte#L19)
ainda faz `carregar({})` no `onMount`, e `GetAudit` sem filtro cai em
[service.go:513](backend/internal/admin/service.go#L513) — `GetAll()` sem `Limit`. O que
mudou é que **agora existe** um caminho com filtro; o default, que é o que todo mundo vê ao
abrir a tela, continua puxando a coleção de audit inteira, e ela só cresce.

Não é violação de contrato — o API Contract do Architect (linha 210) não especifica
paginação nem `limit`. Fica como ⚠️ de operação, e como correção do registro: a nota de
arquivamento está imprecisa nesse ponto.

### R2-3. ⚠️ COVERAGE — três pacotes abaixo de 80%

`admin` 79,0% (subiu de 77,3%, ainda abaixo) · `atendimento` 72,1% (inalterado) ·
`audit` 0,0%. (`config`, `firebase` e `cmd/server` em 0% são infra pré-existente.)

### R2-4 a R2-7. ⚠️ Abertos por decisão explícita — Findings 4/5/6/9 da Rodada 1

Reverificados nesta rodada; seguem como estavam. O pedido à Coder foi "corrija os
bloqueadores", e o `status.json` os registra em aberto — estão aqui para o registro, não
como achado novo.

- **R2-4** (era Finding 6): [backend/internal/audit/](backend/internal/audit/) tem só
  `audit.go`, sem arquivo de teste. `audit.Data()` foi de 4 para 5 parâmetros e teve três
  campos renomeados (D8), e o round-trip de casing do R2-N16 continua coberto só de lado.
- **R2-5** (era Finding 5): nenhum teste exercita a **sequência composta** do Step 39b
  (`refreshUserDoc()` → `refreshPessoaDoc()`); as duas metades seguem testadas isoladamente
  em [pessoaDoc.test.ts](frontend/src/lib/stores/pessoaDoc.test.ts).
- **R2-6** (era Finding 4): o D7 no merge continua garantido por álgebra
  ([pessoasmerge/service.go:365-366](backend/internal/pessoasmerge/service.go#L365-L366)),
  sem gate, sem teste e sem o comentário que registraria o raciocínio.
- **R2-7** (era Finding 9): `AppBar.svelte` segue listado em "Files to Modify" sem ter sido
  tocado — imprecisão da lista de arquivos, sem lacuna funcional.

### R2-8. ⚠️ Menor — o picker traz o campo de telefone para a tela de auditoria

`AuditFilter` reusa o `PessoaPicker`, que renderiza nome **e** telefone
([AuditFilter.svelte:44-50](frontend/src/lib/components/AuditFilter.svelte#L44-L50)). A
tela de log passa a exibir um campo "Número de telefone ou @instagram" que o Analyst não
pede. É consequência do reúso, não scope creep — e buscar o autor por telefone é
plausível. Fica anotado porque não há nota a respeito em lugar nenhum.

### R2-9. ⚠️ Aceito e já registrado — e2e do Step 47 não verifica "sem reload"

Inalterado desde a Rodada 1. [vinculo.test.ts](frontend/e2e/vinculo.test.ts) documenta que
a asserção de propagação realtime entre duas sessões foi retirada por um hang reproduzível
da fixture `browser` do Playwright — investigado e confirmado como **não sendo bug de
produto**, e registrado como decisão explícita da dona. A garantia de BR-AUTH-011 repousa
hoje na cobertura unitária de `pessoaDoc`/`sessao`.

## O que a Rodada 2 fechou

- **Finding 1 (❌) — retrofit de autoria sem rede.** Novo
  [almoco/autoria_integration_test.go](backend/internal/almoco/autoria_integration_test.go)
  cobre Evento, Produto, Reserva e os **dois** lados do split — inclusive a autoria
  histórica do lado original, com um `Principal` diferente do que criou a reserva, que é a
  única forma de provar que ela não é reescrita. Mais
  `TestIntegration_CreateAgendamento_CreatedByIsPessoaID` e
  `TestIntegration_CreateMembro_CreatedByIsPessoaID`. Todos com `UID` e `PessoaID`
  distintos e não-vazios — a asserção antiga discriminava por acidente, e essa correção foi
  entendida e aplicada. Cada teste checa retorno **e** documento persistido, e o `membros`
  ainda separa a Pessoa do membro da Pessoa do ator, que eram confundíveis.
- **Finding 3 (⚠️ bloqueante) — segunda metade do D7.**
  `TestPatchRoles_LastAdminConflict_IgnoraAdminSemLogin` e
  `TestDesvincularLogin_IgnoraAdminSemLogin` semeiam a pessoa-admin órfã (`roles.gestao:
  "admin"`, `uids: []`) e exigem 409. O primeiro traz **contraprova** — dar um login à órfã
  libera o rebaixamento —, garantindo que o 409 vem do motivo certo e não de um 409
  qualquer. É o risco #4 do Architect, fechado.
- **Finding 2 (❌) — filtro por catálogo.** `AuditFilter` troca o texto livre pelo
  `PessoaPicker` (`allowCreate={false}`, rótulo "Autor"); a página chama
  `getAudit({actorPessoaId})`; o índice composto do Step 25c ganha o consumidor que nunca
  teve. O `PessoaPicker` limpa o `pessoaId` ao editar o nome
  ([PessoaPicker.svelte:91](frontend/src/lib/components/pessoas/PessoaPicker.svelte#L91)),
  e a unit cobre justamente "digitar sem escolher no catálogo não filtra por autor" — o
  caso em que um filtro meia-boca voltaria a virar busca por substring.
- **O e2e novo é sensor de verdade**, não decoração: provado por mutação reversa. E a
  escolha de asserir sobre a requisição que sai — em vez do que a tela renderiza — é
  exatamente o que a unit não pegaria, e está justificado no cabeçalho do arquivo.
- **Nenhuma regressão**: os 8 pontos que as duas rodadas de crítica marcaram como armadilha
  seguem corretos, e os sensores subiram em todas as dimensões (555 backend, 461 vitest,
  83 e2e).

## Verdict (Rodada 2)

- [ ] **PASS**
- [x] **PARTIAL PASS** — os três itens devolvidos estão fechados e verificados por mutação
      independente; sobram só ⚠️
- [ ] **FAIL**

Os dois ❌ da Rodada 1 estão fechados, e fechados pelo motivo certo — não por "os testes
passam", mas porque a mutação que antes sobrevivia agora mata os testes. O trabalho da
Rodada 2 acertou inclusive as sutilezas que a Rodada 1 apontou de passagem (o `Principal`
que discriminava por acidente; a unit que não pegaria o bug de integração).

Nada aqui bloqueia o arquivamento.

**R2-1 foi fechado depois desta avaliação** (Step 51), e fechado pelo mesmo critério do
resto: os mutantes C e D, que antes sobreviviam, agora morrem. O que sobra:

1. **R2-2** — decidir se a carga inicial da auditoria ganha teto, ou registrar que não
   ganha. A frase imprecisa do `status.json` já foi corrigida na nota do Step 51.
2. **R2-4 / R2-5 / R2-6 / R2-7** — os não-bloqueantes herdados, se e quando.
3. **R2-3** — `atendimento` 72,1% e `audit` 0,0% seguem abaixo do limite.

---

## Rodada 1 — registro

> Preservado na íntegra para rastreabilidade. Os itens marcados aqui como fechados foram
> reverificados acima por mutação independente; os demais seguem válidos e reaparecem
> renumerados como R2-4 a R2-9.

Verdito: **FAIL** (2 ❌ + 7 ⚠️), sobre o commit `f0750f0`.

| Finding | Rodada 1 | Situação na Rodada 2 |
|---|---|---|
| 1 ❌ TESTS — Step 34 declara asserção "em cada pacote" e entrega uma só (existia **uma** asserção em toda a árvore, e ela discriminava por acidente porque o `UID` do `Principal` era vazio) | bloqueante | ✅ **fechado** (Step 48; mutação A) |
| 2 ❌ BEHAVIOUR — filtro de auditoria por catálogo não entregue: campo de texto livre com substring no cliente, backend e índice prontos e sem consumidor | bloqueante | ✅ **fechado** (Step 50; mutação reversa no e2e) |
| 3 ⚠️ EDGE CASES — a metade `len(uids) > 0` do D7 sem teste (risco #4 do Architect) | bloqueante por decisão | ✅ **fechado** (Step 49; mutação B) |
| 4 ⚠️ EDGE CASES — D7 no merge garantido por álgebra, sem checagem nem comentário | não bloqueante | ↦ **R2-6**, aberto |
| 5 ⚠️ TESTS — sequência composta do Step 39b não exercitada | não bloqueante | ↦ **R2-5**, aberto |
| 6 ⚠️ TESTS — pacote `audit` sem nenhum teste | não bloqueante | ↦ **R2-4**, aberto |
| 7 ⚠️ COVERAGE — `admin` 77,3% · `atendimento` 72,1% · `audit` 0,0% | não bloqueante | ↦ **R2-3**, `admin` em 79,0% |
| 8 ⚠️ e2e do Step 47 não verifica "sem reload" (decisão registrada da dona) | aceito | ↦ **R2-9**, inalterado |
| 9 ⚠️ `AppBar.svelte` listado no Architect e não tocado | não bloqueante | ↦ **R2-7**, aberto |

O que a Rodada 1 registrou como correto e a Rodada 2 confirma intacto: os oito pontos que
as duas rodadas de crítica marcaram como armadilha (R1-B3 reader local do merge lendo
`roles`; Step 17 tombstone com `roles: {}` **e** `uids: []`; Step 18 repointing na fase de
leitura dentro do teto de 500; D11/R2-B1 `/auth/sync` fora do gate; R2-N17 valor
desconhecido nunca vence; Step 3 `ResolvePrincipal` nega em vez de curar; Step 5/D12
`requireCatalogo` aceitando `gestao`; Step 11 gate `admin` sem tx nem audit próprios); o
fechamento do R2-B3 via `clearAllP5`; os riscos #5 e #6 do Architect com os dois bugs
achados ao vivo (L-008/L-009); os 11 write sites do retrofit; rules e índices batendo
literalmente com o Architect; e os docs canônicos com AD-041 no ledger, satisfazendo o
gate de arquivamento do AD-018.
