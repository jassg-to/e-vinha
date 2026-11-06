# Tasks: catalogo-pessoas-consistencia (P12)

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências, locks de arquivo e paralelização em `Architect.md`.

> **Firestore (rules / indexes):** sem passo próprio de rules — nenhuma coleção nova, nenhum
> predicado alterado (`Architect.md` §Modelo de dados). A única verificação de índice é o **Passo
> 17**, que vive no bloco `pessoasmerge` porque depende do Passo 15 *(R1-B4: numeração e ordem de
> execução tinham de concordar — o Coder executa este arquivo de cima para baixo)*.
>
> **Reaberto em 2026-08-19 pelo F10** (`Architect.md` §A5c — a mesclagem mantém a cadeia rasa). O
> delta são as marcas *(F10)* nos Passos 1, 14, 15, 16, 17, 24, 25, 33 e 34, mais o **Passo 20b**
> novo. Os Passos 2–13, 18–19 e 21–23 não mudam. 🔴 **O F10 não encolhe nada de A1–A4:** a leitura
> continua atravessando a cadeia, e `MaxMergeHops` continua onde está (R10).

### Camada: Backend — núcleo da cadeia (raiz de tudo)

- [x] **Passo 1:** `backend/internal/pessoas/service.go` — `ResolveChainSoft(get, id)` e
      `ResolveChainBatch(getAll, ids)` ao lado do `ResolveChain`, compartilhando o laço de saltos e
      `MaxMergeHops`. Contrato literal: `id == ""`, `ErrPessoaNaoEncontrada` e `ErrCadeiaCorrompida`
      → par vazio; erro de infraestrutura **propaga**. `ResolveChainBatch` resolve por **rodadas**
      (uma leitura em lote por nível), nunca uma leitura por id. Doc-comment declarando por que
      existem duas formas (recusa vs. degrada) e por que a cadeia continua com dono único (D1).
      Assinatura injetada recebe **ids**, nunca refs (R1-W1); degradação é **por id**, nunca do lote
      inteiro (R1-B2) — uma cadeia corrompida não pode derrubar a listagem do Caixa. No mesmo passo,
      exportar a **constante única do sufixo de audit da cura** (R1-W4), dona em `pessoas` porque
      `pessoas` já é dona da cadeia (D1).
      🟡 **Mais o doc-comment do `MaxMergeHops`** *(F10)*: hoje afirma "o invariante de profundidade
      é 1 (`mergedInto` sempre aponta para registro vivo — P4/D11)" — afirmação que **nenhuma linha
      de código sustentava** até o Passo 15. Reescrever para o que passa a ser verdade: a
      profundidade **converge** para 1 (a mesclagem reaponta os tombstones de entrada, A5c), e o teto
      continua existindo por três motivos que a convergência não elimina — a janela de leitura
      fantasma da própria mesclagem, as cadeias profundas que já existem no banco (não varridas, por
      decisão) e dado corrompido/laço.
      🔴 **Não baixar `MaxMergeHops`, não encurtar o laço** (R10). O F10 é prevenção na escrita, não
      licença para simplificar a leitura. O valor do teto e a forma dos dois resolvedores ficam
      exatamente como especificados em A1.
      **Done:** `go build ./...` limpo; nenhum chamador ainda; nenhum comentário do arquivo afirma
      profundidade 1 como garantia instantânea.

- [x] **Passo 2:** `backend/internal/pessoas/chain_soft_test.go` — unit, sem emulador (`get`/`getAll`
      injetados): id vazio; registro vivo direto; cadeia de 1 salto; cadeia de 2+ saltos; elo
      inexistente → par vazio; cadeia acima de `MaxMergeHops` → par vazio; erro de infraestrutura
      **propaga** (não degrada); lote misto vivo+tombstone; **contagem de rodadas** do lote (50 ids
      com 1 tombstone ⇒ 2 rodadas — R1); **um id com cadeia corrompida no meio de um lote saudável
      degrada só ele**, sem derrubar o lote (R1-B2).
      **Done:** `go test ./internal/pessoas/` verde.

### Camada: Backend — `almoco` (trilha A, lock em `reserva_service.go`)

- [x] **Passo 3:** os **7 sites de join** de `reserva_service.go` migram de `tx.Get(pessoas/{id})` +
      `if err != nil { return err }` para `ResolveChainSoft` com o `get` **transacional**
      (`tx.Get` — nunca `.Get(ctx)`, R2): `RegisterPayment`, `RevokePayment`, `EditPayment`,
      `SetCheckin`, `UnsetCheckin`, `DeleteReserva`, ramo no-op de `UpdateReserva`.
      **Não tocar** (A5b): o join de resposta de `CreateReserva`, o `SplitReserva` e o
      `resolveVinculoChain` **hard** — são caminhos de escrita que rejeitam ou resolvem por decisão
      viva (D16/AD-046).
      **Done:** os 7 sites sem `codes.NotFound` alcançável; `go vet` limpo.

- [x] **Passo 4:** `ListReservas` migra o miolo `refs → GetAll → mapa` para `ResolveChainBatch`,
      preservando o join em lote e o remap por id.
      **Done:** listagem devolve identidade canônica; nenhuma leitura por reserva.

- [x] **Passo 5:** cura (A4) nos **5 caminhos de pagamento/check-in** — atribuir o id canônico ao
      campo antes do `tx.Set(reservaRef, reservaData(r))` já existente, **sem operação adicional** —
      e no ramo no-op de `UpdateReserva`. Sufixo de audit vindo da constante única de `pessoas`
      (Passo 1), aplicado **apenas** quando a cura aconteceu (R7).
      🔴 **Guarda obrigatória (R1-B1):** curar **somente** quando o id resolvido é **não-vazio** e
      difere do persistido. Cadeia irrecuperável devolve `""` — gravar isso apagaria um vínculo que
      é **obrigatório** desde a P11 (AD-046), silenciosamente. Cadeia que não resolve **não escreve
      nada**.
      **Verificar antes de editar (R1-N1):** o ramo no-op de `UpdateReserva` de fato alcança o
      `tx.Set` (se houver early-return sem escrita, ali não há cura de carona — e forçar uma escrita
      violaria A4).
      **Done:** documento relido tem o id canônico; audit sem cura byte a byte igual ao de hoje;
      teste de cadeia irrecuperável confirma que `pessoaId` **não** foi apagado.

- [x] **Passo 6:** comentários de `reserva_service.go` — `pessoaIdentity` para de chamar tombstone de
      documento inexistente e passa a descrever o comportamento real; o ponto da checagem de
      duplicidade ganha o comentário da **janela aceita** (A8/F6): uma reserva ainda não curada
      escapa do aviso *soft*, e fechar isso custaria N leituras no caminho mais quente do balcão.
      ⚠️ **São DOIS pontos de duplicidade, não um** *(R2-N1)*: `CreateReserva` (~928) e
      `UpdateReserva` (~1204, o 409 *soft* que a P10 acrescentou). Os dois recebem o comentário.
      **Done:** nenhum comentário do arquivo afirma que tombstone é documento inexistente; os dois
      pontos de duplicidade declaram a janela.

### Camada: Backend — `atendimento` (trilha B, lock em `service.go`)

- [x] **Passo 7:** joins de `atendimento/service.go` migram para `ResolveChainSoft` (com `get`
      transacional onde estiver em tx) e `ListAgendamentos` para `ResolveChainBatch`, com os **três**
      ids por documento (atendido + os dois voluntários) no **mesmo conjunto**, resolvidos uma vez.
      🔴 **Incluir `nomeVoluntarioTx` (R1-B3)** — é o join que monta o nome dentro da mensagem de
      `403` da trava. Deixá-lo de fora faz o conserto do F2 nascer com o próprio F1 dentro: a
      mensagem continuaria nomeando o registro absorvido.
      **Done:** os três nomes vêm da `Pessoa` canônica; uma resolução em lote por listagem; a
      mensagem de trava nomeia a `Pessoa` canônica.
      ⚠️ **Preservar o guard `if id == ""` de `nomeVoluntario` em `ListAgendamentos`** *(R2-N2)*: ele
      distingue "sem voluntário" (devolve `""`) de "voluntário irrecuperável" (devolve o placeholder).
      `ResolveChainBatch` colapsa os dois no par vazio — sem o guard, todo agendamento sem voluntário
      passaria a exibir "(pessoa não encontrada)" nos dois campos.

- [x] **Passo 8:** gate da trava do `UpdateAgendamento` compara `pr.PessoaID` com o **id canônico**
      do voluntário efetivo, resolvido no bloco de **leituras** (acima do gate, preservando a ordem
      posicional que a P10 fixou). Cadeia irrecuperável ⇒ ninguém é titular por aquele id — nunca o
      id pedido de volta (R6).
      **Done:** atendente mesclada edita o próprio atendimento travado.

- [x] **Passo 9:** 🔴 **DIVIDIR `resolveVoluntario` em duas funções — não alterá-la** *(R2-B1, R2-B2;
      ver `Architect.md` §A6 para a tabela)*. A função de hoje é chamada por `CreateAgendamento`
      (`:500,:506`) **e** por `UpdateAgendamento` (`:872,:880`); afrouxá-la faria a **criação** passar
      a aceitar voluntário mesclado, revogando por efeito colateral a assimetria que o `Analyst.md`
      declarou intacta e que A5b protege no módulo vizinho.
      - `resolveVoluntarioCriacao` — usada por `CreateAgendamento`, **rejeita** tombstone com o `400`
        de hoje. Comportamento idêntico ao atual.
      - `resolveVoluntarioEdicao` — usada por `UpdateAgendamento` no campo **tocado pelo patch**,
        resolve a cadeia e devolve **`(idCanônico, nome, error)`**. 🔴 A assinatura de hoje é
        `(string, error)` — só o nome; sem o id de volta, o campo continua guardando o registro morto
        e **o blocker F2 renasce dentro do próprio conserto**. Atribuir o id canônico a
        `ag.PlannedVolunteerPessoaID` / `ag.ActualVolunteerPessoaID` **antes** de `agendamentoData`.
      - Nas duas, `roles.atendimento == "atendente"` continua validado (na canônica, na de edição) —
        o `400 "voluntário inválido…"` tem de continuar alcançável (R5).
      - `ErrCadeiaCorrompida` → **500 "cadeia de mesclagem corrompida"**, mesmo mapeamento do
        `resolveVinculoChain` já existente. Não inventar um terceiro *(R2-N4)*.
      - Comentário cruzado entre as duas irmãs, declarando a assimetria criação-rejeita /
        edição-resolve — é a forma final do F9 (fecha por uniformização dentro do endpoint, não por
        eliminar toda assimetria).
      **Done:** criação com voluntário mesclado ainda é `400`; edição reenviando o gravado é `200`
      **e persiste o id canônico** (verificado relendo o documento); canônica sem papel ainda é `400`.

- [x] **Passo 10:** cura (A4) do `pessoaId` do atendido (ramo sem `pessoaId` no corpo) e dos **dois**
      campos de voluntário, na escrita que o `UpdateAgendamento` já faz; sufixo de audit condicional,
      mesma constante do Passo 5. Guarda de não-vazio do Passo 5 vale igual.
      ⚠️ **Divisão de responsabilidade com o Passo 9 (R2-B2):** a **validação** resolve o campo
      **tocado** pelo patch; a **cura** resolve os campos **não tocados** (os que caem em
      `nomeVoluntarioTx`). Os dois nunca escrevem o mesmo campo — se escreverem, um sobrescreve o
      outro dependendo da ordem, e o teste do Passo 19 não distingue.
      **Done:** documento relido tem os três ids canônicos, tanto no campo tocado quanto nos
      não tocados.

- [x] **Passo 11:** `atendimento/types.go` — doc-comment de `PlannedVolunteerPessoaID` e
      `ActualVolunteerPessoaID` passa a declarar que são re-apontados pela mesclagem e curados na
      escrita. *(Sai do lock de `service.go`.)*
      **Done:** os dois campos documentam o próprio ciclo de vida.

### Camada: Backend — `membros` (trilha C, lock em `service.go`)

- [x] **Passo 12:** 🟡 **cinco** joins, não três *(R2-W4 — o plano original deixaria F1 vivo em
      `membros`)*: `ListMembros` → `ResolveChainBatch`; `GetMembro`, `RegistrarRenovacao`,
      **`UpdateMembro`** e **`DeleteMembro`** → `ResolveChainSoft`. Os dois últimos usam a identidade
      só para a frase de auditoria — que hoje grava o nome do registro absorvido, o mesmo defeito que
      o R1-B3 pegou em `nomeVoluntarioTx`. **`CreateMembro` não migra**: rejeita tombstone com
      `400 "esta pessoa foi mesclada com outra; busque novamente"`, caminho de criação, D16 intacto
      (A5b). Comentário de `pessoaInfoFromSnap` corrigido.
      **Done:** identidade do membro vem da `Pessoa` canônica nas cinco respostas; `CreateMembro`
      inalterado.

- [x] **Passo 13:** cura (A4) em `RegistrarRenovacao` antes do `tx.Set(ref, MembroData(m))`, com o
      sufixo de audit condicional. `UpdateMembro` **não** cura — acrescentar o comentário declarando
      por quê (batch, leitura fora de transação; curar a partir de leitura não-transacional é escrita
      sobre estado que pode ter mudado).
      **Done:** renovação cura; `UpdateMembro` inalterado e com o porquê escrito.

### Camada: Backend — `pessoasmerge` (trilha D)

- [x] **Passo 14:** `pessoasmerge/types.go` — `Referencias` ganha **três** campos:
      `voluntariosPrevistos`, `voluntariosEfetivos` (F2) e **`mesclagensAnteriores`** *(F10)*
      (aditivo; nada renomeado ou removido).
      🟡 **Nome do terceiro, deliberado** *(F10, A5c)*: o código chama a coisa de *tombstone*, mas os
      quatro campos que já existem no wire são substantivos de domínio em pt-BR e o painel os exibe
      direto para a operadora de `gestao`. O descritor interno pode se chamar classe de tombstone; o
      **wire e o rótulo não vazam a palavra**.
      **Done:** `go build ./...` limpo.

- [x] **Passo 15:** `pessoasmerge/service.go` — as classes de referência viram **tabela** de
      descritores (nome para a frase de auditoria, consulta, campo a reescrever, contador em
      `Referencias`), percorrida nos **quatro** lugares: contagem do `Preview`, re-apontamento da
      transação principal, `reconcileRound` e `medirResiduo`. Acrescentar as duas classes de
      voluntário e **a classe de tombstone do F10** como **três entradas**. Frase de auditoria da
      rodada passa a enumerar a partir da tabela. **Critério de aceite (R9):** acrescentar uma classe
      = acrescentar uma entrada, sem tocar nos quatro lugares — e as **três** entradas novas deste
      passo são a prova de que ele foi cumprido, sendo a do F10 a mais exigente por ser de outra
      coleção.
      🔵 **Entrada do F10** *(A5c)*: consulta `pessoas where mergedInto == <resolvedDuplicateID>`;
      campo a reescrever `mergedInto` ← `resolvedTargetID` (mais `updatedAt`, como as outras);
      contador `mesclagensAnteriores`; nome na frase de auditoria "mesclagem(ns) anterior(es)
      re-apontada(s)".
      🔴 **`mergedAt` NÃO entra no conjunto de campos escritos** *(A5c)*: é a data em que **aquele**
      registro foi absorvido — histórico da mesclagem que o criou, não da que o reaponta.
      🔴 **Comentar a não-colisão com os dois `tx.Set` de `pessoas` que a transação já faz** *(R11)*:
      a transação escreve `pessoas/{target}` e `pessoas/{duplicate}` com `tx.Set` de documento
      inteiro; a classe nova escreve com `tx.Update`. Os conjuntos são disjuntos — **mas escreva a
      justificativa CERTA** *(R3-W1)*, porque é ela que vira comentário permanente:
      - ❌ **Não escrever** "os dois estão vivos no momento da leitura (D11 resolve pela cadeia)".
        Isso só vale na transação principal; `reconcileRound` e `medirResiduo` rodam **pós-commit**,
        com a duplicata **já tombstoneada**, e a mesma tabela é percorrida lá.
      - ✅ **Escrever:** o predicado é `mergedInto == duplicateID`; pós-commit a duplicata tem
        `mergedInto == resolvedTargetID`, e `resolvedTargetID != resolvedDuplicateID` é **imposto**
        em `service.go:275` (auto-mesclagem → `400`), logo ela nunca casa com o próprio predicado; o
        target é vivo (`mergedInto == ""`) e também não casa. O invariante real é **"nenhum documento
        aponta para si mesmo, e auto-mesclagem é rejeitada"**.
      - ✅ **Nomear o cenário de risco certo:** se a resolução prévia do D11 sair um dia, o que
        nasce não é "os dois deixam de estar vivos" — é **alvo cru sendo tombstone que aponta para a
        duplicata** (`T.mergedInto == duplicateID` + `tx.Set(T)`), que o D11 hoje converte em
        auto-mesclagem rejeitada.
      - 🔵 **Re-execução do closure não é caminho de colisão** (verificado): `RunTransaction` zera
        `t.writes` antes de cada retry — nenhuma tentativa vê o tombstone de uma anterior. Não gastar
        desenho defensivo com isso.
      Comentário no ponto da consulta + teste dedicado no Passo 20b.
      🟡 **A consulta pode devolver o id de ENTRADA que a operadora digitou** *(R3-W3)*:
      `resolveTombstoneChain` faz `tx.Get` em cada elo intermediário (`service.go:263-273`), então
      `duplicateId = A` com `A → B` resolve para `B`, e `mergedInto == B` devolve **`A`**.
      Read-then-Update é legal, e a contagem estar incluindo o id digitado é **correto** — mas é
      surpreendente, então precisa de caso no Passo 20b e de atenção da dedup do Passo 16.
      🔵 **Ciclo é impossível, e vale escrever isso:** o re-apontamento leva `X.mergedInto` de
      `duplicate` para `target`; `target` é vivo por construção e `X` é tombstone, logo `X ≠ target`.
      Todo revisor vai fazer a pergunta; a resposta cabe em duas linhas de comentário.
      ⚠️ **A consulta do descritor tem de ser parametrizável pelo executor (R1-W2):** `Preview` e
      `medirResiduo` leem **fora** de transação, a transação principal e `reconcileRound` leem
      **dentro**. Tabela que assuma um dos dois contextos serve metade dos lugares e obriga a segunda
      cópia — que é o que ela existe para eliminar. Mesmo princípio do `get` injetado do
      `ResolveChain`.
      🔴 **São OITO lugares, não quatro** *(R2-W1 + R3-B1)*: além dos quatro nomeados, `Referencias`
      é somada **campo a campo** em `Merge` (agregação varredura + transação principal) e em
      `reconcileSweep` (acumulação das rodadas). Os dois **compilam mudos** com campos novos — as
      classes novas simplesmente não seriam somadas, e o relatório reportaria menos do que
      re-apontou. Fazer a soma virar **método de `Referencias` dirigido pela mesma tabela**, para que
      acrescentar uma classe nunca exija achar um `+=` perdido. Incluir também a **frase de auditoria
      da transação principal** (enumera "%d reservas, %d agendamentos e %d login(s)"), que o plano só
      citava na rodada.
      🔴 **Os dois lugares 7 e 8 vivem DENTRO de `reconcileRound`, e são o blocker do Round 3**
      *(R3-B1)*. Nenhum dos seis anteriores os cobre:
      - **7. O curto-circuito de rodada vazia**, `pessoasmerge/service.go:622-624`:
        `if len(reservaSnaps)==0 && len(agendamentoSnaps)==0 && len(userSnaps)==0 && !podeReapontarMembro { return nil }`.
        Deixá-lo intocado com a classe do F10 na tabela: uma rodada cujo **único** retardatário é um
        tombstone devolve `Referencias{}`, `reconcileSweep` lê isso em `service.go:526` como
        **convergência**, dá `break`, e o tombstone vira **resíduo permanente**. A metade "varredura"
        da prevenção deixaria de existir exatamente para a classe que depende dela.
      - **8. `contarOperacoesRodada`**, `pessoasmerge/merge.go:130` — soma de **arity fixa**. A classe
        nova não entraria no total e o teto da rodada passaria a subestimar.
      **Correção preferida:** guard e contagem passam a ser dirigidos pela tabela (o guard vira "toda
      classe da tabela deu zero **e** nada de membro/login a fazer"). Alternativa aceitável: manter
      os dois manuais **e reescrever o critério de aceite do R9** para declarar as duas exceções —
      não é aceitável deixá-los como estão e manter a frase do R9, que eles falsificam.
      🟡 **Escopo real da tabela** *(R2-W2)*: as classes de **vínculo simples** — `reservas`, os três
      campos de `agendamentos` e o `mergedInto` de `pessoas` *(F10)*. `membros` (duas consultas +
      ramo de consolidação + regra de papel) e
      `logins` (sem `updatedAt`, alimenta a união de `uids`) **não cabem** no descritor e continuam
      tratados à parte — mas entram na estrutura de contagem e na soma pela mesma via. O critério de
      aceite do R9 vale para a família uniforme, que é onde a #9+P3 vai acrescentar.
      **Done:** as classes uniformes saem de uma lista só; nenhum `+=` de `Referencias` fora do
      método dirigido pela tabela; acrescentar uma classe uniforme = acrescentar uma entrada.

- [x] **Passo 16:** escritas **deduplicadas por referência de documento** e combinadas num único
      `tx.Update` multi-campo (um agendamento pode cair em 2–3 classes). `contarOperacoes` e
      `contarOperacoesRodada` passam a contar **documentos distintos**; comentário nos dois pontos
      explicando por que divergem de `Referencias`, que conta **por classe** (R4).
      🔴 **`contarOperacoesRodada` (`merge.go:130`) também tem arity fixa** *(R3-B1, lugar 8)* — não
      basta consertar `contarOperacoes`. As duas passam a contar documentos distintos **incluindo a
      classe do F10**, senão o teto da rodada subestima.
      🟡 **A classe do F10 entra no teto como as outras** *(F10)*: o fan-in é ilimitado em princípio
      (uma `Pessoa` que absorveu muitas duplicatas ao longo do tempo), e a recusa por teto continua
      sendo da mesclagem **inteira, sem escrita parcial**. Nenhuma exceção para ela.
      🟡 **A dedup POR REFERÊNCIA ainda importa para ela** *(R3-W3)* — a nota anterior de que "a
      dedup não a alcança na prática" está errada. A consulta pode devolver o **id de entrada** da
      operadora (`duplicateId = A` com `A → B` ⇒ `mergedInto == B` devolve `A`), documento que
      `resolveTombstoneChain` já leu com `tx.Get` na mesma transação. Garantir que `A` não seja
      escrito duas vezes.
      **Done:** documento em duas classes consome 1 escrita e conta 1 em cada classe; a classe do
      F10 soma nos totais das **duas** funções de contagem.

- [x] **Passo 17:** verificar que as **três** consultas novas rodam contra o emulador **sem pedir
      índice composto** (igualdade em campo único → índice automático, mesmo caso de
      `agendamentos where pessoaId == <id>`, em produção desde a P4):
      `agendamentos where plannedVolunteerPessoaId == <id>`,
      `agendamentos where actualVolunteerPessoaId == <id>` e
      **`pessoas where mergedInto == <id>`** *(F10)*. Se pedirem, acrescentar em
      `firestore.indexes.json` — **na raiz do repositório**, não em `firebase/` *(R1-W7)* — e
      registrar como divergência de spec.
      ⚠️ **Assimetria a não confundir:** o arquivo tem um `fieldOverrides` para `reservas.pessoaId`
      com escopo `COLLECTION_GROUP`, necessário porque a mesclagem consulta `reservas` como
      **collection group**. As consultas novas são sobre `agendamentos` e `pessoas`, coleções
      simples — não precisam de override equivalente. Não copiar o bloco de `reservas` por analogia.
      🔵 *(F10)* Verificado no desenho: **não existe nenhum `fieldOverrides` sobre `pessoas`**, e o
      único que existe (`reservas.pessoaId`) **acrescenta** escopo em vez de desabilitar indexação —
      então o índice automático de `mergedInto` vale. Desabilitar indexação de campo é a única forma
      de o automático não valer; confirmar que continua assim ao rodar o passo.
      **Done:** as três consultas retornam sem erro de índice.

### Camada: Backend tests

- [x] **Passo 18:** `backend/internal/almoco/reserva_cadeia_integration_test.go` — identidade
      canônica na listagem e nos 7 caminhos; `Pessoa` apagada **não** devolve `500` em pagamento,
      estorno, edição de pagamento, check-in, remoção de check-in e cancelamento (F3); cura
      verificada relendo o documento; sufixo de audit presente com cura e **ausente** sem cura (R7).
      **Done:** verde sob emulador, 0 skips.

- [x] **Passo 19:** `backend/internal/atendimento/voluntario_cadeia_integration_test.go` — atendente
      mesclada continua titular da trava (`200`, não `403`); voluntário efetivo com cadeia
      irrecuperável **não** destrava para terceiros (R6); reenviar voluntário gravado deixa de ser
      `400`; canônica sem papel de atendente **ainda** é `400` (R5); cura dos dois campos.
      🔴 **Dois casos de regressão que só existem por causa da Round 2:**
      - **`CreateAgendamento` com voluntário mesclado continua `400`** *(R2-B1)* — sem este teste, a
        divisão do Passo 9 pode ser desfeita por uma "simplificação" futura que reunifica as duas
        funções, e a assimetria cai em silêncio.
      - **A edição persiste o id CANÔNICO no campo tocado** *(R2-B2)* — asserir relendo o documento,
        não pela resposta. A resposta traz o nome certo mesmo quando o id gravado está errado; foi
        exatamente assim que o defeito original passou despercebido.
      **Done:** verde sob emulador, 0 skips.

- [x] **Passo 20:** `backend/internal/pessoasmerge/voluntarios_integration_test.go` — os dois campos
      re-apontados pela mesclagem; contagem nas três exibições (`referencias`, `reapontadas`,
      `residuo`); documento em duas classes conta 2 em `Referencias` e 1 em operações (R4);
      `reconcileRound` cobrindo as classes novas.
      🔴 **Caso dirigido ao R2-W1:** uma mesclagem que re-aponta voluntários **na varredura** (não só
      na transação principal) deve ver as classes novas somadas em `MergeResult.Reapontadas` — é a
      soma campo a campo de `Merge`/`reconcileSweep` que compila muda e reportaria a menos.
      **Done:** verde sob emulador, 0 skips.

- [x] **Passo 20b:** `backend/internal/pessoasmerge/cadeia_rasa_integration_test.go` *(F10, A5c)* —
      arquivo próprio, não dentro do de voluntários: a classe é da coleção `pessoas` e os cenários
      exigem mesclagens **encadeadas** na semeadura; misturar as duas famílias num arquivo torna a
      falha mais difícil de ler. Casos:
      - **O caso central:** semear `A`, `B`, `C`; mesclar `A` em `B` (`A` vira tombstone → `B`);
        mesclar `B` em `C`. Asserir que `A.mergedInto == C`.
      - 🔴 **Asserir relendo o campo `mergedInto`, nunca chamando `ResolveChain`.** Deliberado: pela
        resolução, um bug no re-apontamento e um bug no resolvedor produzem a mesma falha — e o
        Passo 20b existe para acusar o primeiro. Também é o que mantém a trilha D independente do
        Passo 1.
      - **`A.mergedAt` inalterado** pela segunda mesclagem (é a data em que `A` foi absorvida, não a
        de quando o ponteiro dela foi corrigido). `A.updatedAt` **muda**.
      - **Fan-in > 1:** `A` e `D` ambas absorvidas por `B`; mesclar `B` em `C` reaponta as duas, e
        `mesclagensAnteriores == 2`.
      - **Contagem nas três exibições:** `MergePreview.referencias`, `MergeResult.reapontadas` e
        `MergeResult.residuo`. Preview conta **antes** de escrever.
      - **O caso normal continua zero:** mesclar duas `Pessoa`s que nunca absorveram ninguém deixa
        `mesclagensAnteriores == 0` e **não** consome escrita.
      - 🔴 **Não-colisão (R11):** asserir que a consulta da classe **não** devolve nem o alvo nem a
        duplicata — os dois já são escritos com `tx.Set` de documento inteiro pela mesma transação, e
        um `tx.Update` sobre qualquer um deles faria a ordem decidir o resultado em silêncio. Verificar
        pelo efeito: depois da mesclagem, `duplicate.mergedInto == target` e o documento do target
        preserva os campos consolidados (nome/telefone/uids/roles resolvidos), sem sinal de update
        parcial por cima.
      - 🔴 **Tombstone retardatário pego pela varredura — e ele tem de ser o ÚNICO retardatário**
        *(R3-B1)*. Criar o tombstone apontando para a duplicata **depois** da transação principal e
        antes de chamar `reconcileSweep` diretamente (white-box, mesmo padrão de
        `reconcile_integration_test.go`), e asserir que ele aparece em `Reapontadas` — **não** em
        `residuo`. **A semeadura NÃO pode incluir também uma reserva, um agendamento ou um login
        retardatário:** com qualquer um deles junto, o curto-circuito de `service.go:622-624` não é
        acionado, o teste fica verde e o blocker R3-B1 passa despercebido. Este caso é o **único
        sensor** do lugar 7 do Passo 15 — se ele não estiver isolado, não sensoreia nada.
      - 🟡 **O id de entrada da operadora sendo devolvido pela consulta** *(R3-W3)*: mesclar passando
        `duplicateId = A` onde `A → B`, e asserir que `A` é re-apontado para o target, contado **1**
        em `mesclagensAnteriores`, e escrito **uma só vez** (a dedup do Passo 16 não pode gravá-lo
        duas vezes — `resolveTombstoneChain` já o leu com `tx.Get`).
      **Done:** verde sob emulador, 0 skips; o caso do retardatário isolado **falha** se o guard de
      `reconcileRound` não tiver sido estendido.

- [x] **Passo 21:** `reserva_pessoa_obrigatoria_integration_test.go` — o teste de `Pessoa` apagada
      deixa de exercitar só `ListReservas` (era o único caminho que já funcionava) e passa a cobrir
      ao menos um caminho de pagamento **e** um de check-in.
      **Done:** o teste falharia se o Passo 3 fosse revertido.

- [x] **Passo 22:** auditar **uma a uma** as comparações `!= (Referencias{})` em
      `pessoasmerge/{merge,reconcile}_integration_test.go` — elas continuam compilando com campos
      novos enquanto deixam de cobrir o que cobriam (R3). Ajustar as que precisam de valor esperado
      explícito em vez do zero. *(F10: são **sete** campos agora, não seis — o passo não muda de
      forma, só de tamanho.)*
      **Done:** nenhuma asserção de resíduo depende implicitamente do número de campos.

- [x] **Passo 23:** teste que **fixa a janela aceita** do aviso de duplicidade (A8/F6): reserva com
      vínculo ainda não curado não dispara o `409`, e isso é o comportamento esperado — para que um
      leitor futuro não o "conserte" pagando N leituras.
      **Done:** o comportamento aceito está ancorado, com o porquê no nome do teste.

### Camada: Frontend (stores/rotas/componentes)

- [x] **Passo 24:** `frontend/src/lib/types.ts` — `Referencias` ganha os **três** campos novos
      (`voluntariosPrevistos`, `voluntariosEfetivos`, **`mesclagensAnteriores`** — F10).
      **Done:** `npm run check` limpo.

- [x] **Passo 25:** `MergePessoasPanel.svelte` — as **três** classes novas nas **três** exibições (a
      re-apontar, re-apontadas, resíduo), seguindo o padrão condicional já usado por `membros`/
      `logins` (só aparece quando > 0). Strings em pt-BR.
      🟡 **Rótulo do F10 sem jargão:** a operadora de `gestao` não é audiência de "tombstone". Algo
      como "Mesclagens anteriores desta pessoa" — o que ela precisa entender é que a duplicata já
      tinha absorvido outros registros e que eles vão junto.
      🔴 **São QUATRO pontos no arquivo, não três** *(R3-W4)*: além das três exibições, o bloco de
      resíduo é porteado por um **OR de quatro termos** em
      `MergePessoasPanel.svelte:406`
      (`residuo.reservas > 0 || residuo.agendamentos > 0 || residuo.membros > 0 || residuo.logins > 0`).
      Com sete campos e o gate intocado, um resíduo composto **só** das classes novas não mostra
      aviso nenhum — a operadora vê "Mesclagem concluída" e nada mais. Estender o gate junto.
      🟢 **Nit pré-existente que vale consertar de carona** *(R3-W4)*: a linha "Re-apontados"
      (`:399-401`) enumera reservas, agendamentos e membros — e **omite `logins`**, que já existe hoje.
      Ao reescrever a linha para as classes novas, incluir o que já faltava.
      **Done:** painel mostra voluntários previstos/efetivos e mesclagens anteriores quando existem;
      resíduo composto só de classes novas **dispara** o aviso; mesclagem comum (todas em 0) fica
      visualmente idêntica à de hoje.

- [x] **Passo 26:** `VinculoPessoaControl.svelte` — terceiro estado (**vínculo mesclado**) via
      `redirectedFrom` de `api.getPessoa`, portando o bloco já escrito em
      `atendimento/agendamentos/+page.svelte`: correção inline indisponível, "Trocar" preservada,
      rótulo em pt-BR. Substituir o comentário do componente, que hoje afirma o oposto da verdade
      (a **leitura** atravessa a cadeia, a **escrita** não — AD-043/D2). Nota de alcance no estado
      "Sem vínculo" (F8): só alcançável por dado anterior à obrigatoriedade.
      **Done:** vínculo tombstoneado nunca produz mensagem crua de conflito.

- [x] **Passo 27:** `frontend/src/lib/vinculo.ts` — 🔴 **apenas o doc-comment** *(R1-B5; a premissa do
      achado F7 foi verificada e é falsa)*. O ramo **é alcançável**: o `PessoaPicker` zera `pessoaId`
      quando a operadora digita em vez de selecionar (Q6, deliberado desde a P10). **Não remover o
      ramo, não mudar o tipo de retorno, não tocar `api.ts`.** Reescrever o doc-comment: o ramo deixou
      de ser "desvincula: pedido explícito" (P11 fechou o desvínculo) e passou a ser *o valor que o
      servidor rejeita com mensagem clara — mantido de propósito para que digitar sem selecionar falhe
      alto em vez de virar no-op silencioso que preserva o vínculo antigo*.
      **Done:** `npm run check` limpo; comportamento idêntico ao de hoje; nenhum doc-comment
      contradizendo a AD-046.

- [x] **Passo 27b:** portar o guard de vazio do agendamento para as **duas** superfícies do Almoço
      *(escopo acrescentado, A9 item 3)*: `almoco/eventos/[id]/reservas/[reservaId]/+page.svelte` e
      `almoco/caixa/+page.svelte` chamam `patchPessoaId` sem checar `pessoaId === ""` — hoje a
      operadora que digita sem selecionar recebe o `400` cru do servidor. Espelhar o guard que
      `atendimento/agendamentos/+page.svelte` já tem, com mensagem em pt-BR equivalente
      ("Selecione uma pessoa para a reserva antes de salvar."). Defesa em profundidade sobre campo
      obrigatório, coerente com o objetivo do F4 (operadora nunca recebe erro cru que a UI podia ter
      tratado).
      **Done:** as três superfícies bloqueiam vazio no cliente; nenhuma delas depende do `400`.

### Camada: Frontend tests

- [x] **Passo 28:** `VinculoPessoaControl.test.ts` — casos do terceiro estado: resolvida (correção
      disponível), mesclada (correção indisponível, "Trocar" disponível), não encontrada
      (comportamento atual preservado).
      **Done:** `npm run test-web` verde.

- [x] **Passo 29:** `vinculo.test.ts` — **manter** os casos existentes (o comportamento não muda,
      R1-B5). Acrescentar, nos testes das duas superfícies do Almoço, a cobertura do guard novo do
      Passo 27b: digitar sem selecionar bloqueia no cliente e **não** chama `api.updateReserva`.
      **Done:** coverage de `src/lib/**` acima do threshold de 70%; nenhum teste do ramo removido
      (porque nada foi removido).

### Camada: Smoke e2e (Playwright)

- [x] **Passo 30:** `frontend/e2e/catalogo-pessoas-consistencia.test.ts` — os dois happy-paths do
      `Architect.md` §Smoke: (1) **F5** nome canônico no Caixa, estável **entre recargas**, com
      asserção negativa de que o nome do registro absorvido não aparece; (2) **F4** vínculo mesclado
      com marca visível, correção indisponível, "Trocar" disponível e **sem** mensagem crua de
      conflito. Limpeza idempotente via REST com `Authorization: Bearer owner`; as duas `Pessoa`s
      mescladas são fixtures criadas pelo teste, **nunca** a `Pessoa` de um login semeado. Papéis
      `almoco` e `gestao`, já existentes. Sem âncora em snackbar (auto-close de 5s).
      ⚠️ **Mecânica obrigatória** *(R2-W6)*: criar as duas `Pessoa`s **pela API**, nunca por REST cru
      (REST pula a canonização de `nameFold`/`phoneKey` e a `Pessoa` nasce inconsistente); a
      **mesclagem acontece pela UI** do painel em `/membros/pessoas`, como a operadora faria; e como
      `authedPage` fixa **um papel por teste**, são **dois testes no mesmo arquivo, em ordem** (o de
      `gestao` mescla, o de `almoco` observa o Caixa) — não um teste trocando de sessão no meio.
      Limpeza por REST continua segura; só a **criação** é que não pode ser por REST.
      **Done:** `just e2e-ci` verde de ponta a ponta, sem regressão nos arquivos existentes.

### Camada: Documentação

- [x] **Passo 31:** `docs/business-rules/almoco-fraterno/reservas.md` — `BR-ALM-RSV-027`: a promessa
      "corrigir o catálogo conserta a reserva" passa a valer para vínculo mesclado; a cura do vínculo
      entra como parte do contrato; a janela aceita do aviso de duplicidade fica escrita.
      **Done:** nenhuma afirmação da regra é falsa contra o código.

- [x] **Passo 32:** `docs/business-rules/atendimento-fraterno/agendamentos.md` — `BR-AF-AGD-021`
      passa a cobrir os **três** campos que a mesclagem re-aponta (foi escrita antes de os
      voluntários existirem); `BR-AF-AGD-013` registra que a titularidade da trava atravessa a
      cadeia de mesclagem.
      **Done:** o seam que a auditoria nomeou está fechado.

- [x] **Passo 33:** `docs/business-rules/controle-de-acesso.md` — `BR-ACL-019` deixa de afirmar que a
      varredura cobre "4 classes"; passa a **sete** (F2 acrescenta duas, F10 uma). A regra passa
      também a declarar que a mesclagem **mantém a cadeia rasa** *(F10)* — com a palavra
      **converge**, nunca *garante*: a profundidade 1 é resultado de re-apontamento mais varredura,
      não invariante instantâneo, e é exatamente essa imprecisão que produziu o achado F10.
      🟡 **São DOIS parágrafos do arquivo, não um** *(R3-W5)*: o parágrafo seguinte ao BR-ACL-019
      (`_(catalogo-pessoas-autorizacao, P5, D4)_`, ~linha 113) documenta que o **vínculo de um segundo
      login** entra pelo **mesmo** `pessoasmerge.Merge`. Ele herda, portanto, o re-apontamento de
      tombstones e a soma no teto de operações — e o delta só citava a linha das "4 classes".
      Acrescentar a herança lá, no mesmo idioma que o parágrafo já usa para a herança da consolidação
      de `Membro` ("não é bug: é a mesma regra chegando por outra porta").
      **Done:** contagem alinhada ao código; nenhuma frase da regra afirma garantia instantânea; o
      caminho de vínculo de login declara o que herda.

- [x] **Passo 33c:** `docs/business-rules/membros.md` *(R2-N3)* — a identidade do `Membro` passa a
      vir da `Pessoa` canônica, e as frases de auditoria de renovação/edição/remoção deixam de gravar
      o nome de um registro absorvido.
      **Done:** a regra descreve a identidade como join que atravessa a cadeia.

- [x] **Passo 33b:** varredura de documentação *(R1-W6)* — `grep -rn -iE "tombstone|mergedInto|
      mesclag|profundidade|por invariante" .claude/ CLAUDE.md specs/STATE.md docs/` e conferir cada
      ocorrência contra o comportamento novo. *(F10 acrescentou os dois últimos termos e o `docs/`:
      a afirmação de profundidade 1 é justamente a que ninguém procurou, porque ninguém a lia como
      afirmação sobre tombstones.)* Ocorrência conhecida no momento do desenho: `.claude/conventions/testing.md` §7, que lista
      os arquivos e2e que deixam estado permanente no run (`pessoas-merge` tombstoneia a `Pessoa` de
      `sessao-viva`). O arquivo e2e novo do Passo 30 **não** entra nessa lista — ele mescla apenas
      `Pessoa`s de fixture que ele mesmo cria, nunca a de um login semeado. **Se** a implementação
      divergir disso, a lista de `testing.md` precisa ganhar o arquivo novo.
      **Done:** nenhuma ocorrência em `.claude/` afirma comportamento que o código não tem, e a lista
      de arquivos e2e com estado permanente está correta.

- [x] **Passo 34:** `specs/STATE.md` — corrigir o **item 2 da AD-046** (afirma `orfaoPlaceholder`
      para tombstone, comportamento que o código nunca teve); AD nova desta mordida (`AD-047`, a
      próxima livre) registrando a postura *ler-segue / escrever-cura* estendida às referências de
      dado; linha em *Mordidas concluídas*.
      🟡 **A AD-047 registra também o F10** *(A5c)*: a mesclagem passa a **manter** a cadeia rasa
      re-apontando os tombstones de entrada, e o invariante de profundidade 1 — afirmado desde o D11
      da P4 **sem mecanismo que o sustentasse** — passa a existir de fato, na forma convergente.
      🔴 **Não reescrever o D11 da P4 retroativamente** (spec arquivada). A AD nova é que registra a
      correção, citando o D11 como origem da afirmação. Mesmo tratamento que o repositório já dá a
      divergência de spec.
      🔵 **Lição a registrar junto (L-nova):** o D11 é o caso puro de *invariante declarado sem
      mecanismo* — quatro mordidas o citaram como verdade, um comentário de produção o repetiu, e
      nenhuma linha de código o mantinha. O gatilho a fixar: **toda frase de spec que diga "por
      invariante" precisa nomear o código que o mantém**, ou vira dívida invisível com juros
      compostos.
      **Done:** nenhuma AD afirma comportamento que o código não tem; a AD-047 nomeia o mecanismo,
      não só o invariante.

- [x] **Passo 35:** `specs/ROADMAP.md` — registrar esta mordida como saída da auditoria de
      **2026-08-19** (a de 2026-08-04 continua fechada) e que a **#9+P3 espera por ela** por decisão
      de sequenciamento da dona.
      **Done:** ROADMAP reflete a ordem decidida.
