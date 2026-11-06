# Eval Report: Importação de dados reais 2026

> Fase 5 — Avaliação pós-implementação.
> **Rodada 2 (2026-09-05)** — revalidação independente das correções F1-F6 da Rodada 1.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco, sensores re-rodados do zero.
> **O avaliador reporta, não conserta.** Nada neste relatório foi corrigido por esta sessão.

## Contexto desta rodada

A Rodada 1 fechou **FAIL**: 1 blocker (F1) + 5 warnings (F2-F6). O `status.json` do Coder afirma
que, ao abrir o código para aplicar as correções, **as seis já estavam presentes** na árvore de
trabalho, e que só faltou a nota de divergência no `Architect.md` §D3.

Essa afirmação é exatamente o tipo de coisa que não se aceita sem verificar — um Coder que
"não achou nada para consertar" é indistinguível, de fora, de um Coder que não olhou. Esta rodada
re-verifica os seis achados **contra os arquivos reais**, com reprodução empírica do blocker.

**Veredito da revalidação: as seis correções estão presentes e são reais.** O F1 foi confirmado
por teste de reprodução com caso-controle.

## Sensores computacionais

Nada estava de pé quando esta sessão começou (`curl` nas portas 8080/9099/8081 → todas mortas).
Logo, o ciclo de vida do emulador foi meu: `emulators:exec` subiu e derrubou. **Nenhuma stack
alheia foi tocada** (L-004).

Comando: `EVINHA_REQUIRE_EMULATOR=1 firebase emulators:exec --only firestore,auth --project
test-evinha "cd backend && go vet ./... && go test -p 1 -count=1 -v -cover ./..."`
— a var troca o `t.Skip` por `t.Fatal`, então um integration que pulasse **derrubaria** a suíte
em vez de imprimir `ok`.

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`) | ✅ 0 erros |
| Backend tests **sob emulador** (`EVINHA_REQUIRE_EMULATOR=1`) | ✅ **920 PASS / 0 FAIL / 0 SKIP** |
| Integration tests (`--- PASS` de fato, não SKIP) | ✅ **289 `--- PASS`**, incl. `TestIntegration_Executar_Pipeline10Pontos` |
| Backend coverage (pacotes tocados) | ✅ `carga` 79,8% · `importacao` 79,1% · `almoco` 84,0% · `atendimento` 78,6% · `membros` 89,3% — todos ≥70% |
| Frontend lint / check / build / vitest | ➖ não aplica — a feature não toca o SPA (`Architect.md` §Checklist) |
| E2E Playwright | ➖ não aplica, decidido na Fase 2 (`Architect.md` §Smoke); a contrapartida é o integration fim-a-fim, que existe e passa |
| `firestore.rules` | ✅ `match /{document=**}` é `allow read, write: if false`; `importacoes` cai no deny-all |

**920 PASS contra 919 da Rodada 1** — o teste a mais é `TestCheckinAoMeioDia_MeioDiaTorontoNaoMeiaNoite`,
exatamente o que o F3 pedia. A contagem confirma, de forma independente do diff, que houve
acréscimo real de rede de teste.

### Prova de linker — re-executada no binário recompilado

| Verificação | Resultado |
|---|---|
| `strings bin/server \| grep -c evinha-6fc89` | ✅ **0** |
| `strings bin/server \| grep -c xuri/excelize` | ✅ **0** |
| `go tool nm bin/server \| grep -c AbrirProducao` | ✅ **0** |
| `go tool nm bin/server \| grep -c internal/importacao` | ✅ **0** |
| `go tool nm bin/server \| grep internal/carga` | ✅ **1 símbolo, e é o certo:** `carga.Politica.Suspensa` |

Aquele único símbolo de `carga` **é o desenho, não um vazamento**: é a função que as quatro guardas
de data chamam. O zero value de `Politica` é produção (nunca suspende), então o servidor linka o
*ponto de consulta* sem linkar nenhuma capacidade de conexão a produção. Nenhuma função que
devolve client/token de produção entrou no binário.

### Gate de commit (`scripts/no-planilhas.mjs`), 5 casos

| Caso | Exit | Esperado |
|---|---|---|
| `--extensao a.xlsx` | 2 | ✅ recusa |
| `--extensao a.go` | 0 | ✅ passa |
| `--area dados-reais/relatorios/conferencia.json` | 2 | ✅ recusa |
| `--area dados-reais/notas.md` | 2 | ✅ recusa |
| `--area backend/main.go` | 0 | ✅ passa |

`git ls-files | grep -icE '\.(xls|xlsx|csv|ods)$'` → **0**. Nenhuma planilha versionada.

## Avaliação semântica

| Critério | Rodada 1 | Rodada 2 | Detalhe |
|----------|---|---|---|
| CONTRATO | ❌ | ✅ | F1 fechado; os 24 arquivos de §Arquivos a criar existem e implementam o descrito |
| COMPORTAMENTO | ✅ | ✅ | 5 fases, 3 destinos, 6 barreiras, política por BR, fluxo `--simular` |
| EDGE CASES | ✅ | ✅ | Template, `Canc`/`NAO`, fracionária, datas mistas, dinheiro inexato, capacidade ausente/menor, cabeçalho divergente |
| TESTS | ⚠️ | ✅ | F2/F3/F4 fechados — as asserções reivindicadas agora existem e são sensíveis |
| PADRÕES | ✅ | ✅ | Escrita pelos services (audit atômico, AD-002); `FoldName`/`CanonPhone` reusadas |
| SEGURANÇA | ✅ | ✅ | Interface selada; 4 sítios de suspensão canônicos; zero value = produção; sem rota HTTP nova |
| CONFIG | ✅ | ✅ | Sem env var nova no servidor; `emulator-guard.mjs` estendido; `justfile` com `--raiz` absoluto |
| NO EXTRAS | ⚠️ | ✅ | F6 fechado — divergência registrada no comentário do tipo **e** no `Architect.md` §D3 |
| E2E | ➖ | ➖ | Não aplica, decidido na Fase 2 |

## Verificação dos seis achados

### ✅ F1 (era BLOCKER) — fechado, confirmado empiricamente

[`cmd/importar/main.go:173`](backend/cmd/importar/main.go#L173) agora passa `dadosDir`, não o valor
cru da flag:

```go
dadosDir := resolverContraRaizCLI(raiz, dados)                    // :132
caminhoConf, err := importacao.EmitirConferencia(dadosDir, conf)  // :173 — corrigido
```

**Reproduzido com caso-controle** (teste temporário, criado, executado e removido — árvore limpa,
`git status | grep zz_eval` → 0). Com CWD ≠ `--raiz`, como no runbook (`cd backend`):

```
raiz      = /tmp/.../001
CWD       = /tmp/.../002
CORRIGIDO = /tmp/.../001/dados-reais/relatorios/conferencia-...json   ← sob --raiz ✅
ANTIGO    = /tmp/.../002/dados-reais/relatorios/conferencia-...json   ← sob CWD (o bug)
```

O caso-controle importa: ele prova que **o teste é sensível ao bug**. A forma antiga ainda cai no
CWD, a corrigida não. Não é um verde vazio.

**Os dois caminhos de invocação documentados foram conferidos:**
- `justfile:111` passa `--raiz {{justfile_directory()}}` — **absoluto**, `filepath.Abs` vira no-op.
- Runbook §§123/164/188 usam `--raiz ..` com CWD em `backend/` → `join("..", "dados-reais")` →
  Abs → `<repo>/dados-reais`. Correto: com `--raiz` relativo a âncora é o CWD **por definição**,
  e o runbook manda rodar de `backend/`, então bate.

Todos os sítios que emitem artefato (`:173` e `finalizarRelatorio:230`) resolvem antes de chamar.
Não sobrou nenhuma chamada com valor cru.

### ✅ F2 — asserção de `createdBy` existe e é sensível

[`importacao_integration_test.go:278-300`](backend/internal/importacao/importacao_integration_test.go#L278-L300).
Acha a Pessoa do ator sintético, **falha se não achar** (`t.Fatal` — não passa vazio por vacuidade),
exige `createdBy == ""` só nela e `createdBy == atorPessoaID` em todas as outras. É a verificação
da ordem de bootstrap (§D4, R1-W3) que faltava.

### ✅ F3 — asserção de valor, e o teste unitário que faltava

Dois níveis, e o de baixo é o que sustenta:
- Integration ([:312-329](backend/internal/importacao/importacao_integration_test.go#L312-L329)):
  faz type-assert para `time.Time` e compara com `checkinAoMeioDia("2026-05-31")`. Sozinho seria
  levemente auto-referente (usa a função sob teste para derivar o esperado).
- Unitário ([`executar_test.go:179-211`](backend/internal/importacao/executar_test.go#L179-L211)):
  **fecha essa brecha** — pina o valor de forma independente com
  `time.Date(2026,5,31,12,0,0,0, loc).UTC()`, rejeita explicitamente meia-noite UTC, confere um
  segundo caso em EST (2026-01-15) para provar que o fuso não ficou fixo, e exige erro em data
  inválida.

Uma regressão que gravasse `time.Now()` falha nos dois. Fechado.

### ✅ F4 — ponto 3 estendido a `contact`/`phone` e à reserva

[`:229-234`](backend/internal/importacao/importacao_integration_test.go#L229-L234) cobre a **reserva**
nos três campos, citando `BR-ALM-RSV-027`/AD-046; [`:245-251`](backend/internal/importacao/importacao_integration_test.go#L245-L251)
cobre o agendamento nos três. O invariante mais caro do projeto agora tem asserção nos dois
destinos, não só `name` no agendamento.

### ✅ F5 — os três comentários existem

`grep "sem desvio"` → 3 ocorrências, em [`almoco/service.go`](backend/internal/almoco/service.go)
`:357`, `:378`, `:475`, na forma pedida (`sem desvio: fora do caminho de carga`), citando
`Architect.md` §D4 e R1-W1. A marca que impede um futuro "conserto da inconsistência" está lá.

### ✅ F6 — divergência registrada nos dois lugares

- Comentário do tipo em [`carga/producao.go:199-229`](backend/internal/carga/producao.go#L199-L229):
  explica por que a Barreira 3 não se aplica, que nunca escreve, e por que duplica as Barreiras 1-2
  em vez de extrair helper. Cita `EvalReport.md F6`.
- [`Architect.md` §D3](specs/archive/2026-09-05-importacao-dados-reais-2026/Architect.md#L509), nova subseção
  **"Divergência registrada na Fase 4"** — que era o gap que o `status.json` admite ter fechado.

Confere com `CLAUDE.md` §Convenções gerais: divergência documentada, `Architect.md` não reescrito
retroativamente (a nota é aditiva e datada).

## Findings

**Nenhum ❌. Nenhum ⚠️ novo.** Os seis achados da Rodada 1 estão fechados e verificados
independentemente.

### Observação (não é finding, não exige ação)

O `status.json` afirma que as seis correções "já estavam presentes" quando o Coder foi aplicá-las.
Não consigo — nem preciso — distinguir se foram escritas na sessão de codificação ou na de
correção: **o que importa é o estado do disco, e o disco está certo.** Registro só porque a
contagem de testes (919 → 920) mostra que ao menos o F3 é acréscimo posterior à Rodada 1, o que
torna a afirmação de "já estava tudo lá" imprecisa quanto ao histórico, ainda que inofensiva
quanto ao resultado.

## Veredito

- [x] **PASS** — todos os critérios aplicáveis ✅, pronto para arquivar
- [ ] **PARTIAL PASS**
- [ ] **FAIL**

O blocker que motivou o FAIL da Rodada 1 está fechado, e fechado no lugar certo: uma linha, no
caminho de produção, confirmada por reprodução com controle. A espinha de segurança continua
íntegra sob re-verificação do zero — seis barreiras, quatro guardas canônicas, binário do servidor
sem capacidade de produção (provado pelo linker, com o único símbolo de `carga` sendo o esperado),
gate de commit 5/5, suíte 920 verde sem um único skip.

---

## Nota operacional

O emulador foi subido e derrubado por esta sessão via `emulators:exec` — **nenhuma stack da dona
foi derrubada**, porque não havia nenhuma de pé. Os dados do `emulators:exec` são efêmeros e já se
foram com o teardown; não houve o que re-semear, e o `adm@in` volta com `just all` + `just e2e`
(ou o `globalSetup` do Playwright) quando a dona for testar à mão.
