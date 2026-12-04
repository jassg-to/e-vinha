# Tasks: Lançamento do Almoço: correções do pico e do caixa

> Saída da Fase 2: checklist de implementação.
> Cada passo é atômico: um arquivo (mais o seu teste, quando houver), uma mudança.
> Decisões referenciadas como D1 a D10 (Architect.md §Abordagem). Dependências e paralelização em Architect.md.

### Camada: Firestore (rules)

- [ ] Passo 1: `firestore.rules`: bloco `match /eventos/{eventoId}/compras/{compraId}` com o predicado literal de `roles.almoco` (copiado do bloco `produtos`) e `allow write: if false`, com comentário no estilo dos irmãos (D10). **Done:** arquivo editado e o emulador sobe sem erro de rules (`just emulators`).

### Camada: Backend (types/service/handler)

- [ ] Passo 2: `backend/internal/almoco/reserva_types.go`: adicionar `Reserva.Anonimo bool \`json:"anonimo"\`` (comentário: invariante `anonimo ⇒ pessoaId == ""`, ausente = false, D1); `ReservaPayload.Payments []Payment \`json:"payments"\`` (D3) e `ReservaPayload.Caixa bool \`json:"caixa"\`` (só o PATCH lê, D2); tipo `Estouro{Motivo, Nome}` (D2). Atualizar o comentário de `ReservaPayload.PessoaID`: no POST, vazio é aceito com `walkIn`. Atualizar também os comentários que ficam falsos (Critic R1-N5): `Reserva.PessoaID` ("Sempre não-vazio em documento novo") passa a citar o walk-in anônimo, `ReservaPayload.WalkIn` cita o anonimato e o gate do Caixa, e `SplitSide.PessoaID` cita a herança de `""` de original anônima. **Done:** arquivo editado (o pacote compila).
- [ ] Passo 3: `backend/internal/almoco/service.go`: `HTTPError` ganha `Estouros []Estouro` (comentário: presente só no 409 de estouro do gate de 3 tipos e discriminador de confirmação, D2). **Done:** `just vet` limpo.
- [ ] Passo 4: `backend/internal/almoco/handler.go`: `writeServiceError` escreve `{"error": msg, "estouros": [...]}` quando `len(he.Estouros) > 0`; senão o corpo fica idêntico ao de hoje. **Done:** `just vet` limpo.
- [ ] Passo 5: `backend/internal/almoco/reserva_service.go`, base do anônimo (D1):
  - `reservaData` grava `"anonimo"`; `snapToReserva` lê (ausente → false).
  - Helper `identidadeDaReserva(r *Reserva, snap *firestore.DocumentSnapshot) (name, contact string)`: anônimo → `"", ""`; senão `pessoaIdentity(snap)`.
  - Trocar `pessoaIdentity` por `identidadeDaReserva` em `RegisterPayment`, `RevokePayment`, `EditPayment`, `SetCheckin`, `SetCheckinEm`, `UnsetCheckin` e `ListReservas`.

  **Done:** `just be` verde.
- [ ] Passo 6: `backend/internal/almoco/reserva_service.go`, funções puras (D2, D4):
  - `estourosVagas(ev *Evento, oldItems, newItems []ReservaItem) []Estouro`: só pool não nil, `Δt > 0` e `pool − Δt < 0`, na ordem tradicional, simples, vegana.
  - `mensagemEstouros([]Estouro) string`, com a ordem e o texto do Architect §Contrato.
  - `detalheRemocao(r *Reserva) string`: o sufixo de check-in e o sufixo de pagamentos com total e métodos > 0.
  - Atualizar o comentário de `walkinPoolUpdates` ("nunca bloqueia operação", BR-ALM-EVT-019): a função continua sem bloquear, mas a vaga passa a ser o gatilho da confirmação via `estourosVagas` no gate de 3 tipos (Critic R1-N5).

  **Done:** `just vet` limpo.
- [ ] Passo 7: `backend/internal/almoco/reserva_service.go`, `CreateReserva` (D1, D2, D3):
  - pré-I/O: `pessoaId` vazio só passa com `p.WalkIn`, e cada `p.Payments[i]` passa por `validateSinglePayment`;
  - anônimo não lê `pessoas` nem checa duplicidade e grava `anonimo: true`;
  - gate por fase (Architect §Esquema de contadores + D2, pseudocódigo `gateDoisGrupos`/`gateTresTipos` com `todayToronto()` lido antes da tx e erro propagado): gate de 3 tipos quando `ev.Date <= hoje` (Q8 (a)) ou `p.WalkIn` (Caixa, exceção E), e a "vaga" só entra com as vagas abertas (Q7 (a)); sem `force`, coleta pessoa duplicada, `estourosVagas` e estoque, e devolve um único 409 com `Estouros` + `mensagemEstouros`; não checa carne/vegana;
  - com `force` grava como o override atual;
  - no período de reservas (`ev.Date > hoje`) fora do Caixa (gate de 2 grupos), mensagens inalteradas, mas a recusa de carne/vegana passa a exigir `meatΔ > 0`/`veganΔ > 0` (Q6 (b));
  - `Payments: p.Payments` (nil → `[]`);
  - audit com o texto do anônimo e o sufixo de pagamento.

  **Done:** `just be` verde.
- [ ] Passo 8: `backend/internal/almoco/reserva_service.go`, `UpdateReserva` (D1, D2, D3):
  - a recusa de `pessoaId` `null`/`""` sai do pré-I/O e vai para a tx, depois de ler `old`: anônimo continua anônimo, não anônimo dá 400 como hoje. Para a anônima, `pessoaId` presente com `null` ou `""` (após trim) segue o ramo no-op de vínculo (o `else` de hoje), nunca o ramo `if pessoaPresent`: esse ramo faz `strings.TrimSpace(*pessoaVal)`, e com `null` `pessoaVal` é `nil` (panic); com `""` chamaria `resolveVinculoChain("")` (Critic R4-W1);
  - anônimo com `"<id>"` vincula e grava `anonimo: false`;
  - mesmo gate por fase do Passo 7: gate de 3 tipos com `ev.Date <= hoje` (qualquer tela) ou com `p.Caixa` (exceção E), com `estourosVagas` sobre `old.Items`/`newItems` e estoque com `Δ > 0`, sem carne/vegana;
  - `Payments = append(old.Payments, p.Payments...)`, com validação pré-I/O;
  - `Anonimo` montado campo a campo (como o resto do `reserva` desta função): `old.Anonimo && newPessoaID == ""`. Sem isso o `tx.Set(reservaData(reserva))` grava `anonimo: false` e a reserva anônima vira órfã legada na primeira edição (Critic R1-W6);
  - no mesmo passo, `reserva_service_test.go`: `TestUpdateReserva_PessoaIdNull_Returns400` e `TestUpdateReserva_PessoaIdVazio_Returns400` usam `NewService(nil)` e esperam o 400 **antes** de I/O; com a checagem movida para a tx, eles chamariam `RunTransaction` num cliente nil e derrubariam o binário de teste do pacote com panic. Remover os dois (o caso passa a ser coberto pelo Passo 21 (c), sob emulador) e deixar um comentário apontando para lá; o teste de JSON inválido no PATCH (`"valor inválido para pessoaId"`) continua pré-I/O e fica (Critic R2-B3);
  - identidade e audit por `identidadeDaReserva`: o texto `"reserva editada em evento X: walk-in anônimo"` no lugar do nome vazio, mais o sufixo de pagamento;
  - no período de reservas fora do Caixa, o gate de 2 grupos com `meatΔ > 0`/`veganΔ > 0` (Q6 (b)), e mensagens inalteradas.

  **Done:** `just be` verde.
- [ ] Passo 9: `backend/internal/almoco/reserva_service.go`, `DeleteReserva` (D4):
  - remover o bloco RSV-015 (409 por check-in) e o comentário da função;
  - usar `identidadeDaReserva`;
  - mensagem de audit `"reserva removida em evento X: <nome | walk-in anônimo>" + detalheRemocao(r)`, num único `tx.Create`.

  **Done:** `just be` verde.
- [ ] Passo 10: `backend/internal/almoco/split_service.go` (D1):
  - `orig.Anonimo` + lado com `pessoaId` vazio: herda `""`, `anonimo: true` e sem 400;
  - lado com id: vincula (`anonimo: false`);
  - a resolução de cadeia e as leituras de `pessoas` só para ids não vazios;
  - `identidadeDaReserva` nos dois lados;
  - `!orig.Anonimo`: inalterado;
  - os dois `&Reserva{...}` (esquerda e direita) recebem `Anonimo` explicitamente, porque são montados campo a campo e regravados por `reservaData` (Critic R1-W6);
  - os dois audits da divisão usam `"walk-in anônimo"` no lugar do nome vazio do lado anônimo, como em create/update/delete (Critic R2-N4).

  **Done:** `just be` verde.
- [ ] Passo 11: `backend/internal/almoco/compra_types.go`: `ComprasSubcollection = "compras"`, `Compra`, `CompraPayload` e `DeleteCompraResult`, conforme o Architect §Contrato (D5). **Done:** `just vet` limpo.
- [ ] Passo 16b: `backend/internal/importacao/modulo.go` (D5, Critic R2-B2): em `DescritoresPorFonte[FonteAlmoco]`, adicionar `{Caminho: "eventos/{id}/compras/{id}", Colecao: almoco.ComprasSubcollection, CollectionGroup: true, EntityType: "compra"}`. Sem isso, `TestModulos_InventarioCobreTodaColecaoDeDominio` falha assim que o Passo 11 exporta a constante, e o reset do Almoço deixaria compras órfãs. Em `reset_integration_test.go`, `seedModuloAlmoco` semeia também 1 compra por evento e a asserção de contagem/coleção vazia cobre `compras`; `limparParaReset` (l. 47) tem a lista fixa `[]string{almoco.ReservasSubcollection, almoco.ProdutosSubcollection}` para a limpeza por collection group e ganha `almoco.ComprasSubcollection`, senão compras órfãs de uma execução anterior sobram no emulador (Critic R3-B1). Em `executar_test.go`, `TestVerificarAlvo_EstadoAntes_ContaTodosOsDescritores` (l. 44-84) compara `len(estado.ContagensModulos)` com um mapa `esperado` de 9 entradas: o descritor novo faz `verificarAlvo` contar 10 e o teste fica vermelho no `just test`. A `sondaFake` ganha `chaveContagem("compras", true)` e o `esperado` ganha `"compras"` (Critic R3-B1). Fazer logo depois do Passo 11 (numerado aqui para não renumerar). **Done:** `just test` verde (os testes de inventário e de `verificarAlvo` passam) e `just test-emu` verde no pacote `importacao`.
- [ ] Passo 12: `backend/internal/almoco/compra_service.go` (D5):
  - `validateCompraPayload`: trim, 1 a 200 runas, `valor > 0`, mensagens do §Contrato.
  - `ListCompras(ctx, callerRoles, eventoID)`: 404 para evento inexistente, `OrderBy createdAt`.
  - `CreateCompra`, `UpdateCompra` e `DeleteCompra`: `requireAlmoco` e validação antes de I/O; cada uma numa `RunTransaction` com `getEventoInTx`, `checkEditWindow`, a escrita e o audit (`"evento"`, eventoID, mensagem com compraId, descrição e valor; na edição, antes → depois) no mesmo tx; 404 `"compra não encontrada"`.

  **Done:** `just vet` limpo.
- [ ] Passo 13: `backend/internal/almoco/compra_handler.go`: `listCompras`, `createCompra` (201), `updateCompra` e `deleteCompra`, finos, no padrão de `produto_handler.go`. **Done:** `just vet` limpo.
- [ ] Passo 14: `backend/internal/almoco/handler.go`: registrar as 4 rotas `/eventos/{id}/compras[/{compraId}]` no grupo `RequirePrincipal`. **Done:** `just vet` limpo.
- [ ] Passo 15: `backend/internal/almoco/types.go`: `DeleteEventoResult.ComprasRemovidas int \`json:"comprasRemovidas"\``. **Done:** `just vet` limpo.
- [ ] Passo 16: `backend/internal/almoco/service.go`, `DeleteEvento`: ler `compras` na fase de leituras, `tx.Delete` de cada uma e contar em `comprasRemovidas` (zerado por tentativa, como os outros). **Done:** `just be` verde.

### Camada: Backend tests

- [ ] Passo 17: `backend/internal/almoco/estouro_caixa_test.go` (sem emulator):
  - `estourosVagas`: pool nil (véspera) nunca dispara; pool 0 + 1 vegana → `vegana`; infantil com pool 0,5 não dispara; pool −2 e edição que só tira itens não dispara; take-out não dispara; três tipos estourados na ordem fixa.
  - `mensagemEstouros`: ordem pessoa, vagas, produtos, e o texto exato (frase de pessoa = `MsgPessoaDuplicadaNoEvento` com inicial maiúscula, constante inalterada; Architect D2, Critic R4-N1).
  - `detalheRemocao`: sem nada → `""`; check-in; pagamentos mistos com total; os dois.

  **Done:** `just test` verde.
- [ ] Passo 18: `backend/internal/almoco/handler_test.go`: `writeServiceError` com `HTTPError{409, msg, Estouros}` → corpo JSON com `error` e `estouros`; sem `Estouros` → corpo sem a chave `estouros` (sem emulator, `httptest.NewRecorder`). **Done:** `just test` verde.
- [ ] Passo 19: `backend/internal/almoco/reserva_service_test.go` (`NewService(nil)`, sem emulator): 403 antes de tudo, com e sem `walkIn`; POST sem `walkIn` e sem `pessoaId` → 400 `"pessoa é obrigatória"`; POST/PATCH com `payments` de valor 0 ou método inválido → 400 antes de I/O. **Done:** `just test` verde.
- [ ] Passo 20: Testes existentes que afirmam comportamento revogado, em `backend/internal/almoco/`: delete com check-in → 409 (`reserva_integration_test.go`) passa a esperar 200 e a restauração de pool/capacidade; walk-in sem pessoa → 400 (`reserva_pessoa_obrigatoria_integration_test.go`) passa a esperar 201 anônimo, mantendo o 400 para POST sem `walkIn`; asserções de texto `"reserva cancelada"` passam para `"reserva removida"`. Localizar com `grep -rn "check-in\|pessoa é obrigatória\|reserva cancelada" backend/internal/almoco/*_test.go`. Ajustar a intenção, sem apagar o caso. **Done:** `just test-emu` verde.
- [ ] Passo 21: `backend/internal/almoco/lancamento_integration_test.go` (emulator):
  - (a) walk-in anônimo só com produto e com prato: doc com `anonimo: true`, `pessoaId: ""`, sem 409 de duplicidade com dois seguidos; resposta com `name: ""`; audit com "walk-in anônimo".
  - (b) `anonimo` sobrevive a `RegisterPayment`, `SetCheckin` e `UnsetCheckin` (Risco 2).
  - (c) PATCH de anônima sem `pessoaId`, com `null` ou com `""`, continua anônima (200, sem panic; Critic R4-W1); com id, vincula e grava `anonimo: false`; PATCH `null` em reserva com pessoa → 400.
  - (d) walk-in, evento de hoje com vagas abertas: pool de vegana 0 + 1 vegana → 409 com `estouros` `[{vaga, vegana}]` e nada gravado; com `force` → 201 e pool −1.
  - (e) walk-in no dia: `meatRemaining` 0 e pool de tradicional 5 → cria direto, e `meatRemaining` fica negativo.
  - (e2) **Nova reserva (sem `walkIn`), evento de hoje com vagas abertas:** `meatRemaining` 0 e vaga de tradicional 5 → 201 direto; vaga de tradicional 0 → 409 com `estouros` nomeando `tradicional`.
  - (e3) **PATCH sem `caixa`, evento de hoje**, que só tira itens com `meatRemaining` negativo → 200 sem 409 (efeito colateral R5 dissolvido).
  - (e4) **Evento de hoje, vagas `null`** (Q7 (a)): Nova reserva estourando carne → 201 direto; produto com estoque 0 → 409 só com `estoque`.
  - (e5) **Evento de data passada dentro da janela** (Q8 (a)): mesmo comportamento de (e2).
  - (e6) **Evento de data futura:** Nova reserva estourando carne → 409 com a mensagem de hoje, sem `estouros`; edição que só remove prato com carne negativa → 200 (Q6 (b)); edição que acrescenta carne com carne em 0 → 409 como hoje; Nova reserva só vegana com `meatRemaining` negativo e vegana sobrando → 201 (Δcarne = 0, Critic R2-N1).
  - (f) Caixa, evento de data futura (vagas nil) + produto com `remaining 0` → 409 só com `estoque`; com `force`, o estoque fica em 0.
  - (f2) Caixa, evento de data futura **com vagas abertas** (Cozinha abriu na véspera, Architect §Esquema, Critic R1-N4): walk-in com pool de simples 0 + 1 simples → 409 com `[{vaga, simples}]`; Nova reserva (sem `walkIn`) no mesmo evento segue o gate de 2 grupos.
  - (g) PATCH `caixa: true` que só tira itens, com pool negativa → 200 sem 409.
  - (g2) PATCH `caixa: true` que acrescenta 1 vegana com pool de vegana 0 e `meatRemaining`/`veganRemaining` 0 → 409 com `estouros` `[{vaga, vegana}]` e nada gravado; com `force` → 200, pool −1 e `veganRemaining` −1 (Critic R1-W6).
  - (g3) PATCH de reserva anônima (só itens, sem `pessoaId` no corpo) → o doc continua com `anonimo: true` e o audit diz "walk-in anônimo" (Critic R1-W6).
  - (h) período de reservas (data futura): PATCH sem `caixa` mantém o gate de carne de hoje (mesma mensagem, sem `estouros`); PATCH com `caixa: true` estourando carne → 200 (exceção E).
  - (i) POST walk-in com `payments` → doc com o pagamento e o audit com o sufixo; PATCH com `payments` faz append.
  - (j) PATCH com `payments` e estouro sem `force` → nada gravado (nem pagamento).
  - (k) DELETE de reserva com check-in e pagamento → 200, pools e capacidade restaurados, audit com `"; tinha check-in"` e o total.
  - (l) divisão de anônima com os dois lados vazios → os dois `anonimo: true`; com um lado com pessoa → aquele lado `anonimo: false`.
  - (m) checagem de pessoa duplicada no POST com pessoa não casa reserva anônima.
  - (n) janela de 90 dias com o gate de 3 tipos → 409 **sem** `estouros`.

  **Done:** `just test-emu` verde, com os casos executados (não `SKIP`) no `-v`.
- [ ] Passo 22: `backend/internal/almoco/compra_service_test.go` (sem emulator): 403 sem `almoco` nos 4 métodos; validação: valor 0, valor negativo, descrição vazia ou só espaços, 201 runas → 400 com as mensagens; 200 runas multibyte → ok. **Done:** `just test` verde.
- [ ] Passo 23: `backend/internal/almoco/compra_handler_test.go`: corpo malformado → 400 `"corpo inválido"`; sem papel → 403 (com emulator quando o `InjectPrincipal` precisar, no padrão de `produto_handler_test.go`). **Done:** `just test-emu` verde.
- [ ] Passo 24: `backend/internal/almoco/compra_integration_test.go` (emulator):
  - criar, listar ordenado, editar e remover, cada mutação com exatamente 1 audit com descrição e valor;
  - 404 em PATCH/DELETE de id inexistente;
  - evento fora da janela → 409;
  - `DeleteEvento` de evento futuro com compras → `comprasRemovidas` correto e subcoleção vazia.

  **Done:** `just test-emu` verde.
- [ ] Passo 25: `backend/internal/pessoasmerge/` (arquivo de integração existente da mesclagem): 1 caso em que o evento tem uma reserva anônima e uma reserva do duplicado; depois da mesclagem, a anônima fica byte a byte igual. **Done:** `just test-emu` verde.

### Camada: Frontend (tipos, API, libs puras)

- [ ] Passo 26: `frontend/src/lib/types.ts` (só os tipos de leitura, que moram aqui; os payloads moram em `api.ts` e vão no Passo 27, Critic R3-W1):
  - `Reserva.anonimo: boolean` (`RawReserva` em `realtime/reservas.ts` é `Omit<Reserva, ...>` e herda o campo sozinha).
  - Tipos novos `Estouro`, `Compra`.

  **Done:** `just check` aponta só os consumidores a ajustar nos passos seguintes, ou fica limpo.
- [ ] Passo 27: `frontend/src/lib/api.ts` + `api.test.ts`:
  - payloads, que moram neste arquivo e não em `types.ts` (Critic R3-W1): `CreateReservaPayload` (l. 207) com `pessoaId?` opcional e `payments?: Payment[]`; `UpdateReservaPayload` (l. 222) com `payments?: Payment[]` e `caixa?: boolean`; `CompraPayload` novo; o tipo de retorno inline de `deleteEvento` (l. 530-534) ganha `comprasRemovidas: number` (não existe `DeleteEventoResult` no SPA). Os comentários dos dois payloads de reserva que ficam falsos ("pessoaId passa a ser OBRIGATÓRIO", "o servidor sempre devolve 400") passam a citar o walk-in anônimo e a reserva anônima (Critic R3-N3);
  - `apiFetch` anexa `estouros` do corpo ao erro lançado (aditivo);
  - `listCompras`, `createCompra`, `updateCompra` e `deleteCompra`.
  - Teste: 409 com `estouros` → erro com `status` e `estouros`; 409 sem → `estouros` indefinido.

  **Done:** `just test-web` verde.
- [ ] Passo 28: `frontend/src/lib/realtime/reservas.ts` + `reservas.test.ts`: `normalizeReserva` lê `anonimo` (`=== true`; ausente → false). **Done:** teste verde.
- [ ] Passo 29: `frontend/src/lib/realtime/compras.ts` + `compras.test.ts`: `subscribeCompras(eventoId, onData, onError)`, espelhando `realtime/produtos.ts` (Timestamp → ISO, id do `doc.id`, ordenado por `createdAt`). **Done:** teste verde.
- [ ] Passo 30: `frontend/src/lib/identidadeReservas.ts` + teste: `aplicarIdentidade` devolve `name: ""`, `contact: ""` para `anonimo` sem consultar o cache; exportar `ROTULO_ANONIMO = "Walk-in anônimo"`; órfã legada (`pessoaId ""`, `anonimo` false) continua com o comportamento atual. **Done:** teste verde.
- [ ] Passo 31: `frontend/src/lib/format.ts` + `format.test.ts`: `idadeRelativa(createdAtISO, agoraMs)`:
  - < 60 s → `"há menos de 1 minuto"`
  - 1 min → `"há 1 minuto"`
  - N < 60 → `"há N minutos"`
  - ≥ 60 → `"há H h MM min"`
  - futuro (relógio adiantado) → `"há menos de 1 minuto"`

  **Done:** teste verde.
- [ ] Passo 32: `frontend/src/lib/caixaTable.ts` + `caixaTable.test.ts` (D7, D1): `resumoItensCaixa(r): string[]` (pratos, produtos, acréscimo), `totalPago(r)`; teste de que `filterBySearch` com termo não casa linha anônima e com termo vazio a mantém; `sortRows` com coluna `"nome"` (e com `ord` `null`, a ordem padrão) põe as anônimas depois das nomeadas, entre si por `createdAt` crescente, e `dir: "desc"` inverte tudo (Architect D1, Critic R1-W3). **Done:** teste verde.
- [ ] Passo 33: `frontend/src/lib/cozinhaPreparo.ts` + teste (D6): `naoChegaramPesoPorTipo(reservas)` (infantil 0,5, adulto 1, só dine-in não chegado) e `faltaServirPorTipo(naoChegaramPeso, evento)`: `null` em véspera; soma com pool negativa; 2 adultos + 1 infantil não chegados com pool 3 → 5,5; pool isolada `null` → `null` só naquele tipo. Reusar a constante `PESO` do próprio arquivo (Architect D6, Critic R1-N1/N2). `naoChegaramPorTipo` (contagem) inalterado. **Done:** teste verde.
- [ ] Passo 34: `frontend/src/lib/fundoCaixa.ts` + `fundoCaixa.test.ts` (D5): `calcularDiferenca` com `somaComprasCents` obrigatório nas duas variantes e `ResultadoDiferenca.somaComprasCents`; teste de regressão: compras = 0 dá o mesmo valor dos casos existentes. **Done:** teste verde (o `just check` aponta os chamadores dos Passos 36 e 41).
- [ ] Passo 35: `frontend/src/lib/compras.ts` + `compras.test.ts` (D5): `somaCompras(compras)`; `validarCompraDraft(descricao, valorTexto)`, que devolve a mensagem pt-BR ou null, espelhando as regras do servidor (via `parseCADToCents`). **Done:** teste verde.
- [ ] Passo 35b: `frontend/src/lib/pagamentoRascunho.ts` + `pagamentoRascunho.test.ts` (D3, Critic R1-B1): tipo `RascunhoPagamento` (`{dinheiro, square, etransfer}`, textos crus), `RASCUNHO_PAGAMENTO_VAZIO`, `pagamentosDoRascunho(r)` (só valores > 0, ordem dinheiro, square, etransfer), `rascunhoPagamentoValido(r)` (campo vazio é válido; texto que não vira número, ou que vira ≤ 0, é inválido) e `rascunhoPagamentoSujo(r)`. Teste: vazio → `[]`, válido, não sujo; `"10"` em dinheiro → `[{dinheiro, 1000}]`; `"abc"` → inválido; `"0"` → inválido; três métodos → três entradas na ordem fixa. **Done:** teste verde.
- [ ] Passo 36: `frontend/src/lib/relatorioFinanceiro.ts` + teste (D1, D5):
  - nome das linhas anônimas: `"Walk-in anônimo · HH:mm"` (Toronto, 24h);
  - ordenação: nomeados (pt-BR), depois anônimos por `createdAt`, em `secoesPagamento` e `pendencias`;
  - `resumoFundo(evento, reservas, compras)` repassa `somaCompras`;
  - `secaoCompras(compras)` devolve as linhas e o total.

  **Done:** teste verde.
- [ ] Passo 37: `frontend/src/lib/folhaTakeout.ts` + teste: linha anônima com `ROTULO_ANONIMO`; a ordenação por nome coloca os anônimos no fim. **Done:** teste verde.
- [ ] Passo 37b: `frontend/src/lib/reservasOrdenacao.ts` + teste existente (D1, Critic R1-W3): `compararNome` põe a reserva anônima (`anonimo === true`) depois das nomeadas e do placeholder de órfã, entre si por `createdAt` crescente; vale nas duas ordens (`"nome"` e o desempate de `"atualizacao"`). **Done:** teste verde.
- [ ] Passo 38: `frontend/src/lib/split.ts` + `split.test.ts` (D8): `rotulosDivisao(deCaixa)` com ordem, títulos, rótulos de anotação, sufixo de aria (quantidades, pagamento por método e cobrança extra), texto de pagamentos e os avisos de lado sem valor efetivo (valores no Architect D8, Critic R2-W2). **Done:** teste verde.
- [ ] Passo 39: `frontend/src/lib/remocaoReserva.ts` + teste (D4): `avisosRemocao(r)` sem avisos, só check-in, só pagamentos (com o total formatado `formatCAD`) e os dois. **Done:** teste verde.

### Camada: Frontend (componentes)

- [ ] Passo 40: `frontend/src/lib/components/OverrideConfirm.svelte`: props opcionais `titulo`, `pergunta` (vazia oculta o `<p>`) e `rotuloConfirmar`, com defaults iguais ao texto atual. **Done:** `just check` limpo; as telas de Reservas ficam visualmente iguais.
- [ ] Passo 41: `frontend/src/lib/components/FundoCaixaPanel.svelte` + `FundoCaixaPanel.test.ts` (D5): prop `somaComprasCents` passada a `calcularDiferenca`; linha `"+ Compras de emergência"` só quando > 0. Teste: com 0, o DOM da tabela fica igual ao de antes; com 1200, a linha aparece e a Diferença soma. **Done:** teste verde.
- [ ] Passo 42: `frontend/src/lib/components/PaymentForm.svelte` + `PaymentForm.test.ts` novo (D3, revisado na Critic R1-B1): `mostrarBotao` (default true) e, no modo embutido (`mostrarBotao={false}`), bindable `rascunho: RascunhoPagamento` dono dos três textos, sem `<form>` nem submit. O modo normal passa a usar `pagamentosDoRascunho` (Passo 35b) no `handleSubmit`, sem mudar comportamento. Teste: o modo atual não muda (submete e limpa); no modo embutido, digitar `10` em dinheiro atualiza o `rascunho` do harness; Enter num campo não limpa nada; desmontar e remontar com o mesmo `rascunho` mostra os valores de volta. **Done:** teste verde.
- [ ] Passo 43: `frontend/src/lib/components/RemoverReservaConfirm.svelte` + teste (D4): props `rotulo`, `avisos`, `disabled`, `onconfirm` e `oncancel`; botão `"Remover"` (filled, cor de erro) e `"Voltar"`; um `<li>` por aviso. **Done:** teste verde.
- [ ] Passo 44: `frontend/src/lib/components/ComprasEmergenciaPanel.svelte` + teste (D5):
  - props `eventoId`, `compras`, `disabled`; bindables `sujo` e `salvando`;
  - formulário com Descrição, Valor e "Registrar compra" (`validarCompraDraft` antes da API);
  - lista com editar inline e remover com confirmação; total;
  - erros da API em snackbar.

  **Done:** teste verde.
- [ ] Passo 45: `frontend/src/lib/components/ReservaCard.svelte` (+ teste existente): anônimo mostra `ROTULO_ANONIMO`. **Done:** teste verde.

### Camada: Frontend (rotas)

- [ ] Passo 46: `frontend/src/routes/(app)/almoco/caixa/+page.svelte`, walk-in anônimo e idade relativa (D1):
  - sai a guarda `wiPessoaId === ""` (na função **e** no `disabled` do botão "Adicionar" da linha recolhida); entra a guarda "digitou no picker sem escolher pessoa", que olha `wiNome` **e** `wiContato` (telefone e `@usuário` vão para `contact` com `name` vazio), com o snackbar do Architect D1 (Critic R2-W1); `pessoaId` só vai quando não vazio; o `PessoaPicker` do walk-in perde `required` e mantém `requireVinculo` (Critic R1-B2);
  - `agora` avança a cada 30 s (o `setInterval` é limpo no `onDestroy`);
  - célula Nome de linha anônima = `idadeRelativa(r.createdAt, agora)`;
  - a guarda de edição só exige pessoa se a reserva aberta não é anônima.

  **Done:** `just check` limpo.
- [ ] Passo 47: `frontend/src/routes/(app)/almoco/caixa/+page.svelte`, gate por estouros (D2):
  - sai `edForce`, a checkbox "Forçar" e o uso de `MOTIVO_PESSOA_DUPLICADA` como gatilho; a constante fica em `vinculoMensagens.ts` (ancorada pelo teste e espelho do Go), mas o comentário dela e o de `MsgPessoaDuplicadaNoEvento` (`backend/internal/almoco/service.go` l. 40-47) deixam de dizer que o Caixa decide o override por igualdade de texto (Critic R2-N2);
  - walk-in e edição mandam `caixa: true` no PATCH; um 409 com `estouros` → `OverrideConfirm` (`titulo "Confirmar mesmo assim?"`, `rotuloConfirmar "Confirmar e salvar"`, sem pergunta) com `err.message`;
  - confirmar reenvia o mesmo corpo com `force: true`; "Voltar" mantém o rascunho;
  - qualquer mudança no rascunho (itens, produtos, acréscimo, anotação, pessoa, pagamento) com a confirmação aberta fecha a confirmação, para nunca confirmar um estouro diferente do que foi mostrado (Critic R1-N7);
  - qualquer outro erro → snackbar.

  **Done:** `just check` limpo.
- [ ] Passo 48: `frontend/src/routes/(app)/almoco/caixa/+page.svelte`, pagamento junto (D3):
  - estados `wiPagamento` e `edPagamento` (`RascunhoPagamento`, Passo 35b) no Caixa; `PaymentForm` embutido com `bind:rascunho` na linha do walk-in e no rodapé da edição (Critic R1-B1);
  - `resetWalkIn` zera `wiPagamento`; `fecharExpansao` e `abrirEdicao` zeram `edPagamento`; recolher o walk-in **não** zera `wiPagamento` (mesma regra dos outros `wi*`);
  - o save manda `payments: pagamentosDoRascunho(...)` só quando não vazio, e é recusado com `!rascunhoPagamentoValido(...)` (snackbar `"Confira o valor do pagamento."`). No walk-in, o "Adicionar" fica na linha recolhida: quando essa recusa (ou a guarda de "digitou no picker sem escolher" do Passo 46) acontece com a expansão do walk-in fechada, ela é aberta por `tentarAbrir({tipo: "walkin"})`, para o campo citado no snackbar ficar à vista (Critic R3-N1);
  - o rascunho de pagamento entra em `walkInSujo`/`expansaoAbertaSuja` via `rascunhoPagamentoSujo`;
  - snackbar de sucesso com `"e pagamento registrado"` quando houve pagamento.

  **Done:** `just check` limpo.
- [ ] Passo 49: `frontend/src/routes/(app)/almoco/caixa/+page.svelte`, remover (D4): ação "Remover" em toda linha; expansão `{tipo: "remocao", id}` com `RemoverReservaConfirm` (rótulo = nome ou `"walk-in anônimo"`, avisos de `avisosRemocao`); `api.deleteReserva`; snackbar `"Reserva removida."` e `fecharExpansao()` no sucesso, para a expansão não ficar apontando para uma linha que sumiu (Critic R4-N2); erro → snackbar. Na máquina de expansão (Critic R2-W4):
  - `expansaoAbertaSuja()` ganha o ramo `"remocao"` → `false`. Hoje todo tipo que não é edição nem walk-in cai em `return pagamentoSujo`, e `pagamentoSujo` não é zerado por `fecharExpansao` (fica com o último valor do `PaymentForm` desmontado): uma remoção aberta poderia ser tratada como "suja" e travar a troca de evento ou a abertura de outra expansão.
  - `class:tr--expandido` da linha inclui a remoção aberta.
  - durante o `api.deleteReserva`, o id entra em `emAndamento` (como no check-in), o que já desabilita os botões da linha e faz `escolherEvento` recusar a troca de evento com a remoção em voo.

  **Done:** `just check` limpo.
- [ ] Passo 50: `frontend/src/routes/(app)/almoco/caixa/+page.svelte`, compras (D5):
  - `subscribeCompras` no mesmo ciclo de vida dos outros listeners: dentro da lista do `assinatura.trocar((vivo) => [...])` de `ativarEvento`, com `if (!vivo()) return;` nos dois callbacks (frontend-svelte.md, seleção de evento; Critic R2-N3);
  - erro do listener de compras com o tratamento do de reservas (`console.error`, snackbar e `erroListener = true`, que mostra o banner com "Recarregar"), não o silencioso do de produtos: sem compras a Diferença fica errada sem aviso nenhum (Architect §Modelo de dados, R8; Critic R3-W2);
  - o passo 1 de `ativarEvento` ("Zera o estado do evento anterior") zera também `compras = []`, junto de `reservasRaw` e `produtos`. Sem isso, na troca de evento a Diferença do evento novo soma as compras do anterior até o primeiro snapshot, e para sempre se o listener falhar (Critic R3-W2);
  - `ComprasEmergenciaPanel` acima do `FundoCaixaPanel`, dentro do mesmo `{#key}` (remonta por evento, como o fundo), com `bind:sujo`/`bind:salvando` (`comprasSujo`/`comprasSalvando`) nos três lugares que hoje olham `fundoSujo`/`fundoSalvando`: a recusa por gravação em voo e a recusa por rascunho sujo de `escolherEvento` (com scroll até o painel) e o `disabled` do `SeletorEvento` (l. 988-991); `ativarEvento` zera os dois como zera os do fundo (Critic R3-W2);
  - `somaComprasCents` passado ao `FundoCaixaPanel`.

  **Done:** `just check` limpo.
- [ ] Passo 51: `frontend/src/routes/(app)/almoco/caixa/+page.svelte`, lista completa (D7): `resumoItensCaixa` renderizado como itens que quebram linha (remover ellipsis/truncamento da célula), também no rascunho do walk-in; `"Pago $X"` na coluna A pagar quando `totalPago > 0`, nos dois ramos da célula (o de doação e o do `PaymentBadge`). O `{@const totalPago = r.payments.reduce(...)}` que existe hoje na célula (l. ~1189) passa a usar o helper `totalPago(r)` do Passo 32, sem um `{@const}` de mesmo nome sombreando o import (Critic R4-N3). **Done:** `just web` verde.
- [ ] Passo 52: `frontend/src/routes/(app)/almoco/cozinha/+page.svelte` (D6): `faltaServirPorTipo(naoChegaramPesoPorTipo(reservas), evento)` derivado; no modo dia, mostrar "Falta servir" por tipo com `formatCapacity` (tipo `null` → "—"), com a legenda `"não chegaram + vagas; infantil conta ½"` (Critic R1-N3), sem mudar os números atuais. **Done:** `just check` limpo.
- [ ] Passo 53: `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` (D4): botão `"Remover reserva"` (outlined, erro, ícone `delete`) sempre visível, sem o `{#if !r.checkedInAt}`; confirmação com `RemoverReservaConfirm` e `avisosRemocao`, com rótulo = nome ou `ROTULO_ANONIMO` (hoje a pergunta interpola `r.name`, vazio no anônimo); os dois snackbars (`"Reserva cancelada."` e `"Reserva cancelada, mas os totais..."`) passam a "removida"; sai o comentário RSV-015 do bloco (Critic R1-N6). **Done:** `just check` limpo.
- [ ] Passo 54: `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/+page.svelte` (D1): a guarda `"Selecione ou crie uma pessoa antes de salvar a reserva."` **e** o termo `pessoaId !== ""` do `$derived` `podeSalvar` (l. 66-70, que desabilita os dois "Salvar") só valem para reserva não anônima; anônima sem pessoa salva sem mandar `pessoaId` (Critic R2-B1). No mesmo passo, `frontend/src/lib/components/pessoas/VinculoPessoaControl.svelte`: só o comentário do ramo `pessoaId === ""` ("só alcançável por dado anterior") passa a citar o walk-in anônimo; o rótulo não muda (Critic R1-B2). **Done:** `just check` limpo.
- [ ] Passo 55: `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/dividir/+page.svelte` (D8, D1): colunas em `{#snippet}` renderizadas na ordem de `rotulosDivisao(deCaixa).ordem`; títulos, anotações, aria-labels, texto de pagamentos e avisos de lado inefetivo vindos do helper; a linha editável de quantidade fica sempre na coluna da esquerda, `rótulo lq | [input rq]` fora do Caixa e `rótulo [input rq] | lq` pelo Caixa, com a coluna da direita só leitura (Architect D8, Critic R1-W2); as linhas de pagamento seguem a mesma regra (`método lq → [input rq]` fora do Caixa, `método [input rq] ← lq` pelo Caixa, Critic R2-W2); o payload `left`/`right` fica inalterado. Para original anônima:
  - a guarda de pessoa nos dois lados, o prop `required` dos dois `PessoaPicker` (vira atributo HTML e o `<form onsubmit>` barraria o submit, Critic R1-B2) **e** os termos `leftPessoaId !== "" && rightPessoaId !== ""` do `$derived` `podeConfirmar` (l. 228-235, que desabilita "Confirmar divisão", Critic R2-B1) deixam de valer;
  - `requireVinculo` fica, e entra a guarda "lado com texto no picker e sem pessoa" com o snackbar do Architect D1 (Critic R2-W1). **Done:** `just check` limpo.
- [ ] Passo 56: `frontend/src/routes/(print)/almoco/folha-takeout/+page.svelte`: conferir que o nome exibido vem de `linhasFolha` (Passo 37); se a página monta o nome por conta própria, usar `ROTULO_ANONIMO`. **Done:** `just check` limpo (pode não ter mudança de código; anotar no `status.json`).
- [ ] Passo 57: `frontend/src/routes/(print)/almoco/relatorio-financeiro/+page.svelte` (D5): carregar `api.listCompras` junto das reservas, também no "Atualizar"; bloco "Compras de emergência" na seção Dinheiro (`secaoCompras`); `resumoFundo(evento, reservas, compras)`. **Done:** `just web` verde.

### Camada: Smoke e2e (Playwright)

- [ ] Passo 58: Ajustar os e2e existentes listados em Architect §Smoke (`vinculo-obrigatorio-almoco`, `reservas`, `caixa`, `caixa-tabela`, `divisao`, `caixa-split` e, se quebrarem, `fundo-caixa` e `relatorio-financeiro`), preservando a intenção de cada caso. Em `divisao`/`caixa-split`, os seletores por aria-label de quantidade, de pagamento e de cobrança extra (`"... para a nova reserva"`) mudam no modo `de=caixa` (Architect D8). Validação: `grep -n "Forçar (capacidade\|Cancelar reserva\|Confirmar cancelamento\|Selecione ou crie uma pessoa antes de adicionar" e2e/*.ts` sem resultado obsoleto. **Done:** esses arquivos verdes no `just e2e`.
- [ ] Passo 59: Criar `frontend/e2e/lancamento-almoco.test.ts` com os 9 happy-paths do Architect §Smoke, `role: "almoco"`, idempotente (`beforeEach` re-semeia evento, pools e produtos; `beforeAll` **e** `afterAll` limpam, incluindo as subcoleções `reservas`, `produtos` e `compras`), seguindo as regras de seed e navegação do Architect §Smoke (Critic R1-W4): data de hoje calculada em Toronto (nunca `toISOString().slice(0, 10)`), evento de hoje só no caminho 9, os demais em +7 dias com vagas semeadas, e toda navegação com `?evento=<id>`. **Done:** o arquivo verde 2× seguidas, e `caixa-tabela.test.ts` verde logo depois dele na mesma execução.

### Camada: Docs (BRs, AD)

- [ ] Passo 60: `docs/business-rules/almoco-fraterno/reservas.md`: revisar RSV-002, 007, 008, 017, 018, 020 (nota dos rótulos Agora/Depois), 024 e 027; RSV-015 marcada **revogada** (data, motivo, AD-080), com o texto antigo preservado. **Done:** arquivo editado.
- [ ] Passo 61: `docs/business-rules/almoco-fraterno/caixa.md`: revisar CXA-003, 005, 006, 015, 018, 020 a 023 e 027; BR nova de compras de emergência (próximo número livre). **Done:** arquivo editado.
- [ ] Passo 62: `docs/business-rules/almoco-fraterno/eventos.md`: revisar EVT-012 e 013 (2 grupos gateiam só no período de reservas, `date > hoje` em Toronto, fora do Caixa), 016 (nota: o modo de exibição é pelas vagas, a fase de gate é pela data) e 019 (do dia do evento em diante, a vaga por tipo é o gatilho da confirmação em qualquer tela); registrar o §Esquema de contadores com Q6 (b), Q7 (a) e Q8 (a). **Done:** arquivo editado.
- [ ] Passo 63: `specs/STATE.md`: AD-080 com o §Esquema de contadores (gate por fase) e D1 a D5 resumidos, revogação parcial do AD-046 (só walk-in) e da BR-ALM-RSV-015, e o novo bloco de rules de `compras`. Conferir antes o cabeçalho "Próxima entrada disponível" e atualizá-lo (Critic R1-W1). **Done:** arquivo editado.
- [ ] Passo 63b: Jornadas e personas (D9, Critic R1-W5):
  - `docs/journeys-caixa-feijoada.yaml`: o passo de walk-in (PessoaPicker como "única fonte de nome", ~l. 256-260) passa a dizer que a pessoa é opcional no Caixa; o fluxo de cancelamento (~l. 474-490) cita a RSV-015 como revogada, a remoção pelo Caixa com avisos e o vocabulário "remover".
  - `docs/journeys-reservador-feijoada.yaml`: as menções à RSV-015 (~l. 26, 200) e o cenário "Tentativa de cancelar reserva após check-in feito" (~l. 339) passam ao comportamento novo (remoção sempre permitida, com aviso de check-in).
  - `docs/journeys-cozinha-feijoada.yaml` (Critic R2-W5): a regra de walk-in com pool 0 ("UI avisa mas API decrementa", ~l. 22) passa à EVT-019 revisada (confirmação sob demanda, vaga pode ficar negativa), e o cenário "Visualizar painel no dia do evento com pools alocadas" (~l. 58-64) ganha o "falta servir" por tipo (infantil ½).
  - `docs/user-personas.md`: Cozinha no dia ganha "falta servir"; Caixa ganha walk-in sem pessoa, remoção, pagamento junto e compras de emergência.
  - Validação: `grep -n "RSV-015" docs/journeys-*.yaml` só devolve linhas que dizem "revogada".

  **Done:** arquivos editados.

### Camada: Gate final

- [ ] Passo 64: `just be`, `just test-emu`, `just web`, `just test-web` e a suíte e2e inteira (`just e2e`) verdes. Rodar o self-reflection do CLAUDE.md: AD-002 em cada transação tocada (create/update/delete reserva, compras e `DeleteEvento`), vars de emulador, pt-BR, `if (browser)` em guards reativos tocados e divergências comentadas no código. **Done:** tudo verde, com as contagens anotadas no `status.json`.
