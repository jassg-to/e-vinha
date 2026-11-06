# Eval Report: Importador com fonte Google Sheets

> Fase 5: avaliação pós-implementação, rodada depois do sdd-codificador.
> Avaliado no commit `2d31118` (develop), com contexto fresco e sem acesso ao raciocínio do Coder.
> Data: 2026-09-23. O avaliador semântico rodou inline, sem subagente, por instrução do operador
> desta sessão.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`) | ✅ 0 erros |
| Backend tests **sob emulador** (emulador Firestore subido só para este eval, porque não havia stack viva; derrubado no fim) | ✅ todos os pacotes `ok`, 0 FAIL, 0 SKIP (`EVINHA_REQUIRE_EMULATOR=1 go test -p 1 -count=1 -v -cover ./...`) |
| Integration tests (`TestIntegration_*` com `--- PASS`, nenhum SKIP) | ✅ `TestIntegration_Executar_Pipeline10Pontos` PASS (I7 / Passo 16) |
| Backend coverage, pacotes tocados | ⚠️ `importacao` 79.3% · `carga` 79.8% · **`googlesheets` 68.4% (<70%)** · `cmd/importar` 0% (sem testes, como já era antes) |
| Frontend lint / check / build / vitest | n/a: a feature não toca `frontend/` |
| E2E Playwright | n/a: ferramenta CLI, e o Architect decidiu explicitamente que não há smoke |
| Firestore rules | n/a: nenhuma coleção, índice ou rule nova |

Os 68.4% de `googlesheets` são o adaptador de rede inteiro com 0%: `NovoCliente`, `ListarAbas`
e `Baixar`. Detalhe em F2. `LidoEm()` também está em 0% dentro do pacote.

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ⚠️ | Todos os arquivos de §Arquivos a criar/modificar existem e fazem o que descrevem. Falta o timeout explícito de §D10 (F1) |
| COMPORTAMENTO | ✅ | Busca antes do destino (§D9, `main.go:197-209`), passo 0 completo (`main.go:116-186`), falha dura em `fontes.json`, 401 separado de 403 com `client_email`, guarda de abas com diagnóstico NFC/NFD, hash de snapshot com prefixo de comprimento, `fontes{hash,planilhaId,lidoEm}` no doc |
| EDGE CASES | ⚠️ | F3 (chave revogada provavelmente cai como "falha de rede"), F4 (aba com cabeçalho e zero linhas de dado não recusa), O2 (mês não reconhecido herda o mês anterior) |
| TESTS | ⚠️ | G1-G10, I1-I8 e C1 presentes e verdes. O adaptador `Baixar` (ValueRange → Snapshot, opções de render, assert de tamanho) não tem teste, e o "teste próprio" do escopo read-only (§D7) não existe (F2). O fixture de Setembro não afirma a data derivada (F5) |
| PADRÕES | ✅ | Pacote genérico sem domínio do e-vinha, `%w` nunca sobre `googleapi.Error` (só `.Code`), `carga/producao.go` só com rename e texto |
| SEGURANÇA | ✅ | `SpreadsheetsReadonlyScope` explícito (`cliente.go:28`), sem ADC, guarda de credencial compartilhada, nenhum valor de célula/link/chave ecoado nas mensagens. `excelize` só nas 3 funções puras |
| CONFIG | ✅ | `.env.example` com bloco só de comentário, `.gitignore` camada 3 com cabeçalho corrigido, comentário do `justfile`, nada em `internal/config` nem nos GitHub Environments |
| NO EXTRAS | ⚠️ | Quatro mudanças de parsing autorizadas pela dona em 2026-09-23 (Setembro, A1 serial, Membros b2, meses em inglês + guarda) contrariam o não-objetivo do Analyst ("parsing fica idêntico") e não estão registradas em nenhum lugar canônico (F6) |
| E2E | ✅ (n/a) | Não toca browser, e isso foi decidido explicitamente no Architect |

## Findings

**F1 · CONTRATO ⚠️: sem timeout na busca.** §D10 pede _"Timeout explícito no `context` da busca
(60s por fonte) para que uma rede pendurada falhe em vez de travar sem sinal"_. `cmd/importar/main.go:188`
usa `context.Background()` e ele segue sem prazo até `NovoCliente`/`BuscarFontes`. Não há
`WithTimeout` em `fontes.go` nem em `googlesheets`. Uma rede pendurada trava o processo
indefinidamente. Não há risco de escrita, porque isso acontece antes do destino.

**F2 · TESTS ⚠️: adaptador de rede sem teste, e uma alegação de teste que não se sustenta.**
- `googlesheets/cliente.go:83-136` (`Baixar`) está com 0%. O §Plano de testes diz que _"a fronteira
  testada é o adaptador (`ValueRange` → `Snapshot`), com `ValueRange` construído à mão"_, e o
  Passo 5 tem como "Done quando" que `batchGet` peça `UNFORMATTED_VALUE` + `SERIAL_NUMBER` + `ROWS`.
  Nenhum teste afirma as opções de render, o assert `len(ValueRanges) == len(faixas)` nem o
  casamento faixa↔resposta por índice. O §D3 chama `UNFORMATTED_VALUE` de _"o bug mais fácil de
  cometer nesta feature"_, e hoje ele está protegido só por revisão de código.
- §D7 diz que a linha `WithScopes(SpreadsheetsReadonlyScope)` _"tem teste próprio"_, e
  `status.json` afirma _"coberto por teste proprio ja verde no Passo 24"_. **Esse teste não existe.**
  `grep` por `Readonly`/`WithScopes` em `*_test.go` volta vazio, e `NovoCliente` está com 0%. (O
  próprio Architect se contradiz: §Plano de testes diz que o escopo "não é observável em teste
  unitário".) O Passo 22 ("a credencial **não consegue** escrever") foi fechado só por revisão de
  código, sem tentativa de escrita, e o runbook não traz o passo manual de verificação que o
  Architect previa.
- Por consequência, a coverage de `googlesheets` fica em 68.4%, abaixo do limiar de 70%.

**F3 · EDGE CASES ⚠️ (confiança média, não verificado ao vivo): chave revogada provavelmente vira
"falha de rede".** `ClassificarErro` (`googlesheets/erros.go:45-88`) só classifica
`*googleapi.Error`. Uma chave de service account revogada ou apagada costuma falhar na troca de
token OAuth2 (`oauth2.RetrieveError`, `invalid_grant`), antes de qualquer HTTP 401 da Sheets API.
Esse erro não é `*googleapi.Error` e cai no default, `ClasseTransporte` (_"falha de rede ao acessar
a API do Google Sheets"_). Isso contraria o requisito do Analyst de distinguir "não autenticou" de
outras classes, justamente no caso mais comum de credencial quebrada. Nenhum teste cobre esse caminho.

**F4 · EDGE CASES ⚠️: aba sem linhas de dado não é recusada.** Analyst §Edge cases: _"Planilha
vazia, ou aba existente sem nenhuma linha de dado → recusa clara nomeando a aba. Não importar zero
em silêncio"_. O Architect não desenhou isso. Uma aba de Almoço com cabeçalho e zero linhas vira
evento vazio sem aviso, e o próprio fixture de integração depende disso (5 abas "vazias",
`importacao_integration_test.go:64-90`). Só a aba totalmente vazia, sem cabeçalho, é recusada, via
`ResolverColunas`. O requisito saiu do Analyst e não chegou ao desenho, sem registro disso.

**F5 · TESTS ⚠️ (menor): a integração de Setembro não afirma a data.** O fixture põe A1 serial
`46292` em "Setembro" (`importacao_integration_test.go:84`), mas o teste só confere a **contagem**
de eventos (`:212`), e não que existe um evento `2026-09-27`. O parse do serial está coberto no
unitário (`TestParseCabecalhoDataAlmoco_SerialDeData`). O fim-a-fim cobre só "não aborta".
Comentário desatualizado em `:210`: "os outros 4 nascem vazios", quando agora são 5.

**F6 · NO EXTRAS ⚠️: mudanças de parsing fora do escopo declarado, sem registro canônico.** O
Analyst §Excluído lista _"Mudança na lógica de parsing, validação... Tudo isso fica idêntico"_. O
commit `2d31118` muda parsing em quatro pontos, todos por decisão da dona durante a verificação ao
vivo:
- `almoco.go:128`: aba "Setembro" entra na lista.
- `almoco.go:217-232`: A1 aceita serial de data com ano = `anoCarga2026`.
- `membros.go:160-176` e `:194-205` (opção b2): linha sem "Data membro desde" deixa de abortar e vira
  `Ocorrencia`. Linha com nome e sem e-mail deixa de sumir calada.
- `atendimento.go:247-251` e `:312-336`: meses em inglês, mais uma guarda nova que recusa a aba.

As quatro são corretas e têm teste. Mas elas só estão registradas em `status.json` (notes),
comentários de código e mensagem de commit. Não há entrada em `specs/STATE.md` (Quick Task/L), no
`Architect.md` nem nas BRs. O precedente de 2026-09-06 (quatro bugs do importador, em STATE.md
Quick Tasks) registrou isso lá. Em especial, "passes = 0 em silêncio desde o `.xlsx`" é lição
(L-xxx) de peso: a conferência de V2 no Architect afirmava que `atendimento.go` _"já casa sem
mudança de código"_, e o problema real estava no cabeçalho, não no marcador.

## Observações (não são gaps desta spec)

- **O1 · TOTAL da "Passe 2026" = 1187 vs soma das colunas = 1190.** O importador reproduz a soma
  coluna a coluna (1190), o que indica erro de fórmula na planilha, não bug de código. Está
  registrado no runbook §5 (`IMPORTACAO_DADOS_REAIS.md:153-155`), mas **como fato, não como
  pendência**: não há item em aberto para a dona conferir a fórmula. A decisão e a verificação são
  da Liz.
- **O2 · Mês não reconhecido herda o mês anterior (pré-existente).** Em `atendimento.go:292-294`,
  um rótulo de mês desconhecido (ex.: "Sept", typo) não zera `mesAtual`, então as colunas seguintes
  são datadas com o mês anterior **em silêncio**. A guarda nova (`:317`) só pega o caso de zero
  sessões. O dia também não é validado contra o mês (`:304-309`). Não foi introduzido por esta spec,
  mas é vizinho imediato do bug dos meses em inglês.
- **O3 · Regressão de teste vinda de outra spec (`contato-whatsapp-pessoa`, commit `01a371a`).**
  `importacao_integration_test.go:232` e `:247` ficaram `[]string{"name", "contact", "contact"}`,
  artefato de find-replace `phone → contact`. O teste do invariante AD-046/BR-ALM-RSV-027 (_"o
  invariante mais caro do projeto"_) perdeu um dos campos checados e agora checa `contact` duas
  vezes. Vale a spec dona decidir se `phone` ainda precisa ser checado.
- **O4 · `status.json` notes**: a primeira frase ainda diz "23 de 26 passos" e "Não commitei nada".
  O histórico em seguida corrige, mas a abertura está desatualizada.
- **O5 · Incidente do lefthook**: a entrada existe em `.claude/conventions/git-workflow.md` §6, é
  clara (mecanismo, incidente, recuperação, três regras). Reconfirmado sem rastro no código:
  `git grep` por marcadores de conflito em `2d31118` volta vazio, e não há `refs/backup/*` pendurado.

## Veredito

- [ ] **PASS**: todos os critérios ✅, pronto para arquivar
- [x] **PARTIAL PASS**: apenas ⚠️, arquivar com gaps anotados
- [ ] **FAIL**: um ou mais ❌, itens específicos devem voltar pro Coder

Nenhum ❌: sensores verdes sob emulador, integração exercida de verdade, e as seis barreiras
intactas. Os gaps que valem voltar ao Coder antes de arquivar, por ordem de custo/benefício: F1
(timeout, uma linha), F2 (teste do adaptador `Baixar` com `ValueRange` à mão, o que tira o pacote
dos 68%), F6 (registrar as quatro mudanças e a lição dos passes em STATE.md). F3 e F4 pedem decisão:
F3 precisa de confirmação de como o erro chega de fato, e F4 é requisito do Analyst que o Architect
não pegou.

## Follow-up (2026-09-23, mesmo dia)

Sessão separada corrigiu F1, F2 e F6, e documentou F4 como divergência aceita (sem mudar código).
F3 e F5 ficam pendentes — ver `status.json` bloco `eval.correcoes` para o detalhe de cada um.

- **F1 — corrigido.** `cmd/importar/main.go:188` (numeração pré-fix) passou a usar
  `context.WithTimeout(context.Background(), 60*time.Second)` com `defer cancel()`, escopado só à
  fase de busca (abrir cliente + guarda de abas + baixar as três fontes) — a fase de escrita segue
  com um `context.Background()` novo, para não herdar um prazo de rede na escrita em Firestore.
- **F2 — corrigido.** `backend/internal/googlesheets/cliente_test.go` ganhou testes de `Baixar`
  (opções `UNFORMATTED_VALUE`/`SERIAL_NUMBER`/`ROWS` na requisição capturada via um
  `http.RoundTripper` falso injetado com `option.WithHTTPClient`, erro quando
  `len(ValueRanges) < len(faixas)`, casamento por índice faixa↔`ValueRange`, conversão numérica sem
  notação científica, e classificação de erro de transporte sem vazar detalhe) e de `NovoCliente`
  (credencial sintaticamente válida constrói cliente; credencial inexistente e JSON inválido
  recusam). Cobertura do pacote: 68.4% → 88.0%. O escopo readonly em si continua não observável em
  teste unitário sem round-trip de token real — como o próprio `Architect.md` já registrava — a
  garantia continua sendo a leitura de código de `cliente.go:28`.
- **F6 — corrigido.** `specs/STATE.md` ganhou **AD-063** (as quatro mudanças de parsing de
  2026-09-23) e **L-017** (a lição "`passes = 0` em silêncio desde o `.xlsx`, corrigido só na
  verificação ao vivo").
- **F4 — aceito e documentado, sem mudança de código.** Decisão da dona: manter o comportamento
  atual (aba com cabeçalho e zero linhas de dado vira evento vazio em silêncio). Documentado como
  divergência deliberada em `Architect.md`, seção nova **D13**, com data, motivo e consequência.
- **F3 — pendente.** Não investigado nesta rodada; fica para confirmação de como uma chave revogada
  de fato chega em `ClassificarErro` (`oauth2.RetrieveError` vs `*googleapi.Error`).
- **F5 — fora do escopo desta rodada.** Não endereçado.

Gate desta rodada: `go vet` limpo; suíte completa verde sob emulador (`EVINHA_REQUIRE_EMULATOR=1`,
via `just test-emu`), incluindo `TestIntegration_Executar_Pipeline10Pontos` PASS; `googlesheets` a
88.0% de cobertura.

## Follow-up (2026-09-23, investigação ao vivo de F3)

Um subagente investigador confirmou AO VIVO (chamada real ao endpoint de token do Google, sem
credencial real, provocando `invalid_grant`/"account not found") que a troca de token OAuth2 falha
com `*oauth2.RetrieveError` — não `*googleapi.Error` — e que `ClassificarErro` não reconhecia esse
tipo: caía no fallback genérico e classificava como `ClasseTransporte` ("falha de rede") em vez de
`ClasseAutenticacao`.

- **F3 — corrigido.** `backend/internal/googlesheets/erros.go` ganhou um branch para
  `*oauth2.RetrieveError` (via `errors.As`), verificado ANTES do fallback genérico de Transporte,
  classificando sempre como `ClasseAutenticacao` com mensagem pt-BR
  ("não foi possível autenticar na API do Google Sheets — a chave pode ter sido revogada ou a
  service account desabilitada"). Mesma disciplina do `*googleapi.Error` já presente no arquivo:
  `.Body`/`.ErrorDescription`/`.Response` do `*oauth2.RetrieveError` original nunca são interpolados
  na mensagem. `golang.org/x/oauth2` promovido de dependência indireta a direta em `go.mod`/`go.sum`
  (`go mod tidy`). Testes novos em `erros_test.go`:
  `TestClassificarErro_RetrieveErrorEhAutenticacao` (classe correta + sentinela não vaza) e
  `TestClassificarErro_RetrieveErrorEnvolvidoComWrap_AindaClassifica` (`errors.As` enxerga através
  de `%w`, espelhando o teste equivalente de `*googleapi.Error`).

Com isso, todos os achados corrigíveis da Fase 5 (F1-F4, F6) estão resolvidos. Restam apenas F5
(fixture de integração não confere a data derivada do A1 serial de Setembro) e as observações
menores O1-O5, pendentes de decisão futura da Liz.

Gate desta rodada: `just be` (`go vet` + `go test -p 1 ./...`) verde em todos os pacotes, incluindo
`googlesheets`. Este pacote é mock de API externa e não depende do emulador Firestore.

---

# Eval Report: incremento AD-071 (Almoço: só a primeira aba visível)

> Fase 5, rodada em 2026-09-27 sobre os Passos 24a–29 (`Architect.md` §D15), commit `4710989`.
> Avaliador semântico em subagente com contexto fresco, sem acesso ao raciocínio do Coder.
> Os Passos 1–24 já tinham sido avaliados acima e só foram revisitados para checar regressão.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`) | ✅ 0 erros |
| Backend tests **sob emulador** (sem stack viva: `firebase emulators:exec`, `EVINHA_REQUIRE_EMULATOR=1 go test -p 1 -count=1 -v -cover ./...`) | ⚠️ todos os pacotes `ok`, **exceto `internal/admin`** (1 FAIL, fora de escopo, ver O7). 0 SKIP |
| Integration tests (`TestIntegration_*` com `--- PASS`, nenhum SKIP) | ✅ 374 PASS, 0 SKIP. Da feature: `TestIntegration_Executar_Pipeline10Pontos` (subtestes almoco/atendimento/membros), `…PorFonte_NaoTocaOutroModulo`, `…RecargaNaoDuplicaPessoas` |
| Backend coverage, pacotes tocados | ✅ `googlesheets` 88.9% · `importacao` 81.9% · `carga` 83.7% |
| Frontend lint / check / build / vitest | n/a: nada em `frontend/` foi tocado |
| E2E Playwright | n/a: CLI, sem browser |
| Firestore rules | n/a: nenhuma coleção, índice ou rule nova |
| Verificação ao vivo (`just importar --fonte almoco --simular`) | ⚠️ não re-rodada pelo eval (credencial de leitura ausente nesta máquina). O Coder registra em `status.json` exit 0 e exatamente 1 aviso `aba "Setembro" aceita como evento de 2026-09-27`. É evidência do Coder, não do eval |

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os arquivos de §D15 "Onde" foram tocados como descrito. `ListarAbasVisiveis` em `cliente.go:64-79` (`Fields("sheets.properties(title,hidden)")`, filtra `Hidden`, ignora `Properties == nil`, erro via `ClassificarErro`); `ListarAbas` inalterada (`:39-54`) |
| COMPORTAMENTO | ✅ | O interruptor `soPrimeiraAba` sozinho decide a listagem (`fontes.go:315-317`) e a faixa (`:266-280`). `FonteLida.Abas` vem das faixas (`:333-342`). A1/T4 são validados antes das linhas de dado (`almoco.go:123-174`). Aviso de aceitação uma vez (`executor_almoco.go:69`). Três mensagens fatais idênticas à tabela de §D15 (`almoco.go:131-153`); a quarta difere só no ponto final (O6) |
| EDGE CASES | ✅ | Cópia de impressão (T4), A1 de outro ano, todas ocultas e primeira oculta: todos cobertos. O hash cobre só a aba baixada. Na falha de parse, a trava é liberada: `Parsear` (`executar.go:526`) roda antes de `escritaIniciada = true` (`:602`), então o `defer` cai em `LiberarTrava` (`:475-479`) |
| TESTS | ✅ | `hidden` ausente = visível (`cliente_test.go:277-302`). Com A1 inválido + lixo em E2/E4, o erro é o de A1 (`almoco_test.go:399-414`). `executor_almoco_test` testa 1 evento, `idxReserva {{0,1,2}}` e uma segunda aba com lixo que nunca é lida (`:17-92`). Removidos exatamente os testes listados. Isolamento de Atendimento/Membros intocado |
| PADRÕES | ✅ | Mensagens em pt-BR; comentários atualizados; nenhum ainda descreve §D14 como vigente |
| SEGURANÇA | ✅ | Nenhuma mensagem interpola valor de célula. `redacao_test` põe sentinela em T4 e em A1 texto (`:132-163`); para A1 fora do ano, afirma que `46388` não aparece. Escopo readonly inalterado (`cliente.go:28`). Só a aba importada trafega |
| CONFIG | ✅ | Nenhuma env var ou config nova |
| NO EXTRAS | ✅ | Os 20 arquivos do commit são código e testes de §D15, runbook, `STATE.md` e docs da spec |
| E2E | ✅ (n/a) | Nada de frontend tocado |

Gates textuais conferidos: `grep -rn "MotivoAbaAlmoco\|diasEntreDatasISO\|abasPorConteudo\|abasPuladas" backend/`
volta vazio; `grep -c "^### AD-065" specs/STATE.md` = 1; AD-071 vem depois da AD-070; o cabeçalho diz
"próxima entrada AD-072"; a AD-064 termina com "Superada em parte por AD-071". No runbook, §3, a
tabela de erros, os números pré-AD-071, a recarga que apaga eventos, o reensaio e o `--simular`
contando só `pessoas` estão todos presentes.

## Findings

Nenhum ❌ nem ⚠️ dentro do escopo de AD-071.

## Observações (não são gaps desta spec)

- **O6 · Ponto final na mensagem "nenhuma aba visível".** `fontes.go:270` termina em "…ignora abas
  ocultas", e a tabela de §D15 (`Architect.md:1280`) termina em "…ignora abas ocultas.". A diferença
  é só textual: nenhum teste nem contrato depende do ponto, e a convenção Go para error string até
  prefere sem ele. As outras três mensagens terminam com ponto, então o conjunto fica inconsistente
  por um caractere.
- **O7 · `internal/admin` vermelho na suíte completa, fora do escopo.**
  `TestIntegration_UsuariosStream_PerdaDeGestaoEncerraEmAteCincoSegundos`
  (`admin/usuarios_stream_integration_test.go:172`) falha com `409: não é possível remover o último
  admin`. O teste promove o viewer a único admin e depois tenta rebaixá-lo, e a proteção do último
  admin barra. `internal/admin` não depende de `importacao`/`googlesheets` (`go list -deps`) e não
  está no commit. É defeito do teste da `realtime-painel-admin`. **A suíte do repo não está verde**
  enquanto isso não for tratado lá.
- **O8 · Verificação ao vivo não reproduzida pelo eval.** Ver sensores. Registrada só em
  `status.json` pelo Coder.

## Veredito

- [x] **PASS**: todos os 9 critérios ✅ para o incremento AD-071
- [ ] **PARTIAL PASS**
- [ ] **FAIL**

Ressalva: a suíte completa tem 1 FAIL em `internal/admin` (O7), que pertence à spec
`realtime-painel-admin`. Não bloqueia arquivar esta feature, mas bloqueia declarar o repo verde.
