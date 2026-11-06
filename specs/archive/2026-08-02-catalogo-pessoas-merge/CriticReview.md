# Critic Review: Catálogo de Pessoas — Merge de duplicatas (P4)

> Fase 3 — Stress-test do plano. Aprovado antes de começar a codar.
> Esta revisão passou por duas rodadas. Round 1 = auto-crítica.
> Round 2 = passe adversarial de olhos frescos, por agente independente.

## Round 2 (olhos frescos) — findings

Um segundo passe adversarial, com janela de contexto limpa e agente independente, achou
**3 blockers + 6 warnings + 4 notes** que a auto-crítica não viu. Todos aplicados.

O padrão dos três blockers é instrutivo: **nenhum estava dentro dos quatro pacotes que a
spec estava olhando.** R2-B1 mora nos *outros* módulos que consomem `pessoaId`; R2-B2
mora no CI, que a spec sinalizou como risco e nunca abriu; R2-B3 é a contradição entre o
§API Contract do próprio autor e o D13 do próprio autor. Auto-crítica não enxerga fora do
próprio campo de visão — é exatamente para isso que a segunda rodada existe.

### Round 2 Blockers (aplicados)

| ID | Finding | Onde foi corrigido |
|----|---------|--------------------|
| R2-B1 | **O tombstone não segura nada — `BR-MBR-001` continua quebrável depois do merge.** Quatro write paths validam `pessoaId` com um `tx.Get` de mera existência, e um tombstone **existe**: `almoco/reserva_service.go:801`, `almoco/split_service.go:144`, `atendimento/service.go:268`, `membros/service.go:384`. O último sangra: `CreateMembro` checa unicidade com `Where("pessoaId","==",pessoaID)` (`membros/service.go:377`) — escopado ao ID da **duplicata**. Uma aba velha cria um `Membro` para a duplicata tombstoned e a pessoa canônica passa a ter **dois**, contra o que o `Analyst.md:134-135` promete valer "em todo estado observável". A varredura do D13 fecha uma janela de segundos; este buraco é permanente. Nenhum dos quatro arquivos estava em *Files to Modify*, nenhum step existia, e não estava em *Excluded*. | `Architect.md` D16 (novo) + §Files to Modify + §D3 (`MergedIntoFromSnap`); `tasks.md` Step 7b (novo) |
| R2-B2 | **A janela de deploy do Risk §5 é real e ficou aberta.** Verificado: `.github/workflows/deploy.yaml:101` publica o Cloud Run e só `:111-114` roda `firebase deploy --only firestore:rules,firestore:indexes` — backend no ar **antes** do índice. E não é só a primeira mesclagem: o `Preview` também roda a query de collection group, então a primeira abertura da tela falha com `FAILED_PRECONDITION`. Agravante que o Round 1 não pegou: `firebase deploy` **retorna antes de o índice terminar de construir**, então reordenar sozinho não fecha a janela. `deploy.yaml` não estava em *Files to Modify*. | `Architect.md` Risks §5 (reescrito) + §Files to Modify; `tasks.md` Step 1 |
| R2-B3 | **O corpo de resposta do `POST` não cabe o que o próprio spec promete.** §API Contract dizia `Pessoa`; mas o D13 exige reportar o resíduo não convergido e o `Analyst.md:116-117` exige informar **qual** registro foi usado quando um dos IDs era tombstone. `pessoas.Pessoa` não carrega nenhum dos dois — `resolvedTargetId`/`referencias` só existiam em `MergePreview`, e o Step 8 não listava tipo de resultado. Um coder seguindo o contrato dropa duas exigências, em silêncio. | `Architect.md` §API Contract (`MergeResult`); `tasks.md` Steps 8, 11, 12, 25, 26, 28 |

### Round 2 Warnings (aplicados)

| ID | Finding | Onde foi corrigido |
|----|---------|--------------------|
| R2-W1 | `BR-MBR-009` está escopada "por endpoint **deste módulo**" (`docs/business-rules/membros.md:31`). O preview vive em `pessoasmerge`, fora do módulo — pelo texto atual a regra **não alcança** o endpoint novo, e o "BR-MBR-009 intacta" repetido no `Architect.md` é literalmente falso. O Step 29b emendava `001` e `008`, mas não `009`. | `tasks.md` Step 29b (alargar o escopo da regra) |
| R2-W2 | `BR-ALM-RSV-027` (`reservas.md:171`, `almoco/reserva_service.go:813-821`): uma reserva por `pessoaId` por evento, *soft* (`409` dispensável por `force`). Se as duas duplicatas tinham reserva no mesmo evento, o merge produz esse estado por um caminho que nunca vê a checagem. Não estava na tabela de edge cases nem no Step 29b. | `Architect.md` D17 (novo — é saída legítima, fica); `tasks.md` Step 29b |
| R2-W3 | Âncora inexistente: o Step 29b mandava anotar "onde o arquivo descreve `pessoaId` como imutável via PATCH", mas `atendimento-fraterno/agendamentos.md` **não** tem essa frase — a única menção ao vínculo é `BR-AF-AGD-021:91`. Instrução inacionável para um dos dois arquivos. | `tasks.md` Step 29b (âncora corrigida) |
| R2-W4 | **Limpeza dos integration tests não alcança a subcoleção.** `clearCollection` (`membros/membros_integration_test.go:43`, espelhado em `almoco`) apaga só docs de topo; o Firestore preserva `eventos/{id}/reservas/*` quando o pai é deletado. Uma query `CollectionGroup("reservas")` **vê** essas órfãs de runs anteriores — e esta é a primeira query de collection group do repo, então o padrão de limpeza nunca precisou disso. Asserção contada sem filtro nos Steps 19/22/23 fica flaky. | `tasks.md` Step 19 |
| R2-W5 | `RunTransaction` **re-executa o closure** em contenção. Contador declarado fora acumula entre tentativas — o audit e o `Referencias` da resposta passam a mentir a contagem. | `Architect.md` D18 (novo); `tasks.md` Steps 11, 12 |
| R2-W6 | Sem estratégia de revert, e um dos passos é porta de mão única: reverter o Step 4 faz `Pessoa`s tombstoned **reaparecerem** na busca como duplicatas ressuscitadas, agora sem nenhuma referência apontando para elas — pior que o estado original. A ordem também importa (assinaturas exportadas em cinco pacotes). | `Architect.md` D19 (novo) |

### Round 2 Notes

- **R2-N1** *(aplicada)* — R1-B1 citava `membros/types.go:38` para `Endereco`; a linha 38 é `PessoaID`, `Endereco` é a 39. Substância correta, citação torta. Corrigida no `Architect.md` D6.
- **R2-N2** *(aplicada)* — `docs/design.md` recebeu nota de superseded para `catalogo-pessoas` (linhas ~692, ~768; precedente AD-039) e o Step 29b não a cobria. Acrescentada.
- **R2-N3** *(reconhecida, não aplicada)* — com o Step 4 no ar, tombstone some da busca e o `PessoaPicker` é o único seletor da UI: o caminho de resolução de tombstone (`Analyst.md:114-117`) fica inalcançável pela tela, só por API. **Não é defeito** — é defesa em profundidade contra ID vindo de aba velha ou de chamada direta, e a resposta informa qual registro foi usado justamente para esse caso. Nenhuma mudança.
- **R2-N4** *(aplicada)* — `just e2e` exige os três serviços no ar (`just all`); nenhum step dizia. Acrescentado ao Step 32.

### Round 2 sobrepôs Round 1?

Não. Nenhum finding do Round 2 desfez correção do Round 1 — os dois conjuntos são
disjuntos. R2-N1 **refina** a citação de linha do R1-B1 sem tocar na correção, e R2-W1/W3
**estendem** o Step 29b que o R1-B4 criou, sem retirar nada dele.

### Verdict Round 2

**Needs revision** — 3 blockers, todos aplicados sem redesenho. R2-B1 virou um step novo
(7b) em pacotes que a spec não estava olhando; R2-B2 virou reordenação de CI mais
sequenciamento de release; R2-B3 virou um tipo de resposta. As decisões estruturais do
`Architect.md` (D0–D13) saem intactas; D14–D19 são acréscimos, não substituições.

---

## Round 1 (auto-crítica) — findings

Oito lentes: Correctness, Architecture Fit, Data Integrity, Security, Testing,
Parallelisation Safety, Completeness, Scope. **5 blockers + 10 warnings + 5 notes.**
Todos os blockers e warnings aplicados.

### Round 1 Blockers (aplicados)

| ID | Finding | Onde foi corrigido |
|----|---------|--------------------|
| R1-B1 | **Vazamento de campo restrito.** `MergePreview` serializava `*membros.Membro`, cujo `Endereco` é `string` com tag `json:"endereco"` sem `omitempty` (`membros/types.go:38`) — a chave sairia sempre, entregando o endereço a um ator só-`gestao`. O D6 afirmava usar "`*string` com `omitempty`, como `MembroView`", mas escolheu o tipo que não tem isso. `BR-MBR-009` quebrada na prática. | `Architect.md` D6 (correção + tipo novo) e §API Contract (`MembroResumo` com `Endereco *string` `omitempty`); `tasks.md` Step 8 |
| R1-B2 | **Quebra de compilação não endereçada.** Step 14 muda `pessoas.Handler.Router()` → `Router(http.Handler)`, mas `pessoas/handler_test.go` chama `NewHandler(NewService(nil)).Router()` em **5 lugares** (linhas 18, 30, 41, 53, 64). Nenhum step conserta — o pacote de teste não compila e `just be` fica vermelho no meio da implementação. | `Architect.md` §Files to Modify (linha nova); `tasks.md` Step 14 |
| R1-B3 | **Teste especificado é impossível de escrever.** Step 17 mandava cobrir "consolidação sem `secretario` → 403" com cliente `nil`. Decidir *se* consolida exige ler a coleção `membros` — com `fs == nil` o teste estoura antes do assert. A regra precisa de uma função pura para ser testável sem emulator (AD-008). | `Architect.md` D15 (novo); `tasks.md` Steps 9, 16, 17, 20 |
| R1-B4 | **Nenhum step atualiza documentação.** Toda spec anterior deste repo tem um step de business rules (precedente: Step 14b da P2, Steps 23-24 de `unificacao-controle-acesso`). Lacunas concretas: `BR-ACL-018` documenta `requireCatalogo` e ignora o gate novo; `BR-MBR-001` diz que a API rejeita segundo cadastro com `409` sem mencionar que a mesclagem **consolida**; `BR-MBR-008` não cita o segundo caminho de escrita; e `dataRegistro`/`renovacoes` virando mutáveis não está documentado em lugar nenhum. | `tasks.md` Step 29b (novo); `Architect.md` §Files to Modify |
| R1-B5 | **`fieldOverrides` é substituição, não acréscimo.** O array `indexes` de um `fieldOverride` declara o conjunto **completo** de índices single-field do campo — o que não estiver listado é apagado, inclusive os automáticos. O Step 1 listava só a entrada `COLLECTION_GROUP`, o que removeria os índices `COLLECTION` ASC/DESC/`ARRAY_CONTAINS` de `reservas.pessoaId`. Nada consulta esses hoje, então a perda seria silenciosa — e cobraria a conta numa fatia futura, sem pista da causa. | `Architect.md` §Data Model Changes (os 4 índices); `tasks.md` Step 1 |

### Round 1 Warnings (aplicados)

| ID | Finding | Onde foi corrigido |
|----|---------|--------------------|
| R1-W1 | Varredura de reconciliação (D13) escrevia sem audit — mutação de estado sem trilha, viola AD-002, que não abre exceção para "escrita de convergência". | `Architect.md` D13 (audit por rodada); `tasks.md` Steps 12, 23 |
| R1-W2 | D10 só criava audit de `membro` na consolidação. Re-apontar `Membro.pessoaId` (caso "só a duplicata tem") também muta o módulo Membros e ficava sem trilha. | `Architect.md` D10 (tabela dos 3 casos); `tasks.md` Steps 12, 20 |
| R1-W3 | Mecânica de escrita dos re-apontamentos não especificada. `tx.Set` de doc inteiro exigiria exportar `snapToReserva`/`reservaData` de `almoco` e equivalentes de `atendimento` (D3 exporta só nomes de coleção) — e qualquer campo esquecido no round-trip vira perda silenciosa. | `Architect.md` D14 (novo — `tx.Update` de campo); `tasks.md` Step 11 |
| R1-W4 | Step 11 dizia "permissão antes de qualquer I/O", verdade só para `roles.gestao`. O gate de `secretario` depende de leitura e só pode rodar dentro da transaction. | `Architect.md` D15; `tasks.md` Step 11 |
| R1-W5 | Seletores `Endereco`/`AutorizaImagem` chegam `""` nas chamadas sem consolidação. Step 17 mandava 400 para "seletor inválido" sem qualificar — produziria rejeição de merges válidos. | `tasks.md` Step 17 |
| R1-W6 | `Delta.md` afirmava que o telefone continua invisível ao ator só-`gestao`, mas a comparação necessariamente mostra `Pessoa.Phone` — escolher qual telefone sobrevive é o núcleo da operação. Só `endereco` é restrito. | `Delta.md` §MODIFIED; `Architect.md` D6 |
| R1-W7 | `Membro.DataRegistro` e `Renovacao.Data` são `string` ISO (`membros/types.go:28,40`), não `time.Time`. "O menor dos dois" precisa dizer que compara string, ou o coder alcança `time.Parse` sem necessidade. | `Architect.md` D9 |
| R1-W8 | Escolher o `dataRegistro` mais antigo é **estrutural**, não estético: `validarAnoRenovacao` (`membros/service.go:108`) rejeita renovação de ano anterior ao de registro. Com o `dataRegistro` mais novo, a união de `renovacoes` conteria anos que a própria API do módulo recusa — `Membro` persistido em estado inválido. Sem isso escrito, alguém "simplifica" para o do target. | `Architect.md` D9 |
| R1-W9 | `InjectCallerRoles` próprio (Step 13) precisa de `svc.CallerRoles(ctx, uid)`, que o Step 10 não previa. | `tasks.md` Step 10 |
| R1-W10 | Risk §9 superestimado: `playwright.config.ts` tem **um** projeto, sem `storageState` por projeto; auth é por teste via `test.use({ role })`. Acrescentar a `USERS` é aditivo. Bônus: o user `gestao` existente já é `{ gestao: "admin", almoco: "admin" }` — sem `roles.membros`, é exatamente o ator do caminho de bloqueio, sem seed novo. | `Architect.md` Risks §9; `tasks.md` Steps 31, 32 |

### Round 1 Notes

- **R1-N1** *(aplicada como registro)* — `409` × `422` para excesso de volume (Risk §4): o repo não usa `422` em lugar nenhum. Mantido `409`, decisão fechada.
- **R1-N2** *(aplicada)* — o emulator Firestore **não impõe índice**. Step 19 fica verde mesmo se o Step 1 estiver errado; o `FAILED_PRECONDITION` só apareceria em prod. Anotado no Step 19 para que o coder não leia teste verde como prova do índice.
- **R1-N3** *(aplicada — Risk §2 fechado)* — `tx.Documents(q Queryer)` (`firestore@v1.22.0/transaction.go:291`) aceita qualquer `Query`; `client.CollectionGroup(...).Where(...)` devolve uma. Nada específico de collection group no caminho. Reforço colhido de brinde: `tx.Documents` devolve `errReadAfterWrite` se já houver escrita — leituras primeiro é obrigação do client, não estilo.
- **R1-N4** *(aplicada — Risk §3 fechado)* — o teto de 500 conta **escritas**; leituras não entram. A conta do D7 estava certa.
- **R1-N5** *(aplicada)* — `docs/UX-Documents/` não existe neste repo; os journeys vivem em `docs/*.yaml`. Caminho certo fixado no Step 29b.

### Verdict Round 1

**Needs revision** — 5 blockers, todos aplicados nesta mesma sessão. Nenhum exigiu
redesenho: R1-B1 e R1-B5 são erros de verificação (tipo errado, semântica de config),
R1-B2 e R1-B4 são escopo faltando, R1-B3 é um teste impossível que virou reorganização de
camada (D15). O desenho central — pacote composidor, transaction única, tombstone,
varredura de reconciliação — sai intacto.
