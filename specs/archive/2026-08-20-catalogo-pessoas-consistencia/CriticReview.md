# Critic Review: catalogo-pessoas-consistencia (P12)

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Três rodadas. Round 1 = autocrítica. Round 2 = fresh-eyes adversarial por agente independente.
> Round 3 = fresh-eyes sobre o **delta do F10**, acrescentado na reabertura de 2026-08-19.

## Round 3 (fresh-eyes sobre o delta do F10) — findings

A spec foi **reaberta em 2026-08-19** para acrescentar o F10 (a mesclagem mantém a cadeia de
`mergedInto` rasa, re-apontando os tombstones que apontam para a duplicata). Achado da própria dona,
aplicando a lógica do F2 à coleção `pessoas`, com o tratamento de redirecionamentos do MediaWiki como
referência. O delta nunca tinha sido criticado; esta rodada olhou **só** para ele.

**Veredito: precisa revisão → corrigido.** 1 blocker, 5 warnings. Todos aplicados. **O desenho do F10
sobrevive intacto** — a entrada na tabela de classes não muda. O que estava errado era *completude de
enumeração* e *justificativa de uma prova*.

> **Nota de processo:** a primeira tentativa de Round 3 foi cortada por limite de sessão da API antes
> de produzir qualquer achado. Foi registrada como falha em `status.json.errors` e re-executada — não
> tratada como "nada encontrado". O skill `sdd-fortalecer` exige isso explicitamente, e o valor da
> exigência ficou provado: a re-execução trouxe o blocker R3-B1.

### Round 3 Blockers (aplicados)

| ID | Finding | Aplicado em |
|---|---|---|
| **R3-B1** | **A enumeração "são seis lugares" estava incompleta, e os dois faltantes matam a classe do F10 em silêncio.** Dentro de `reconcileRound` existem dois sites que nenhum dos seis cobria. (1) O **curto-circuito de rodada vazia** (`pessoasmerge/service.go:622-624`): com a classe nova na tabela mas o guard intocado, uma rodada cujo **único** retardatário é um tombstone devolve `Referencias{}`, e `reconcileSweep` lê isso em `service.go:526` como **convergência**, dá `break`, e o tombstone vira **resíduo permanente** — a metade "varredura" da prevenção deixaria de existir exatamente para a classe que a spec disse depender dela. (2) `contarOperacoesRodada` (`merge.go:130`), soma de **arity fixa**, faria o teto da rodada subestimar. Agravante: o único sensor planejado era o caso "tombstone retardatário" do Passo 20b, **e ele ficaria verde** se a semeadura incluísse também uma reserva. O critério de aceite do R9 ("acrescentar uma classe = acrescentar uma entrada") é **literalmente falsificado** por esses dois sites. | `Architect.md` §A5 (bullet reescrito: seis → **oito** lugares, com os dois novos nomeados e o efeito sobre o R9); `tasks.md` Passo 15 (lugares 7 e 8, com a correção preferida — guard dirigido pela tabela — e a alternativa aceitável de reescrever o R9), Passo 16 (`contarOperacoesRodada` explícito), Passo 20b (o caso do retardatário passa a exigir **isolamento**: nada de reserva/agendamento/login junto, senão o sensor não sensoreia) |

### Round 3 Warnings (aplicados)

| ID | Finding | Aplicado em |
|---|---|---|
| **R3-W1** | **A prova de não-colisão do R11 estava certa pela razão errada — e a razão é o que vira comentário permanente no código.** A spec justificava com "os dois documentos estão vivos no momento da leitura, porque D11 resolve os ids pela cadeia". Isso **só vale na transação principal**: `reconcileRound` e `medirResiduo` rodam **pós-commit**, com a duplicata **já tombstoneada**, e a mesma tabela é percorrida lá. A justificativa correta, válida nos dois contextos: pós-commit a duplicata tem `mergedInto == resolvedTargetID`, e `resolvedTargetID != resolvedDuplicateID` é **imposto** em `service.go:275` — ela nunca casa com o próprio predicado. O invariante real é **"nenhum documento aponta para si mesmo, e auto-mesclagem é rejeitada"**. Consequência: o cenário de risco que a spec nomeava (se D11 saísse) também estava errado — o caso real é **alvo cru sendo tombstone que aponta para a duplicata**, que o D11 hoje converte em auto-mesclagem rejeitada. | `Architect.md` §A5c (bloco 🔴 reescrito com a prova certa, o cenário de risco certo, e a nota de que re-execução do closure **não** é caminho de colisão — `RunTransaction` zera `t.writes` antes de cada retry); §R11 (reescrito); `tasks.md` Passo 15 (o que ❌ não escrever e o que ✅ escrever no comentário) |
| **R3-W2** | **"`pessoasmerge.Merge` é o único escritor de `mergedInto` no repositório inteiro" é falso como escrito** — e era o fato que fundamentava a enforceability do desenho. `pessoas.PessoaData` (`pessoas/service.go:244`) sempre emite o campo, e é chamada em quatro sites fora do merge (`pessoas/service.go:293`, `admin/service.go:209`, `admin/service.go:260`, `admin/vinculo_service.go:187`). Todos são criação de `Pessoa` nova gravando `""`, então o **substantivo** sobrevive — "único caminho que transiciona uma `Pessoa` para tombstone", "único que grava valor não-vazio" —, mas a frase literal não. | `Architect.md` §A5c (afirmação reformulada + nota explícita de não repetir a versão errada no código, por ser o mesmo gênero de afirmação forte-e-quase-verdadeira que produziu o F10) |
| **R3-W3** | **A classe do F10 é a única cujo resultado pode conter um documento já lido por `tx.Get` na mesma transação.** `resolveTombstoneChain` (`service.go:263-273`) lê cada elo intermediário. Se a operadora informar `duplicateId = A` com `A → B`, então `resolvedDuplicateID = B` e a consulta `mergedInto == B` devolve **`A`** — o próprio id digitado. Read-then-Update é legal, mas: (i) `mesclagensAnteriores` passa a contar o id de entrada, o que é correto **e surpreendente**; (ii) a dedup por referência de documento precisa não gravar `A` duas vezes. A spec afirmava o oposto ("a dedup não a alcança na prática"). | `Architect.md` §A5c (bullet 🟡 novo), §R11 (corolário); `tasks.md` Passo 15 (nota), Passo 16 (nota anterior **corrigida** — a dedup importa sim), Passo 20b (caso de teste próprio) |
| **R3-W4** | **São quatro pontos no `MergePessoasPanel.svelte`, não três.** Além das três exibições, o bloco de resíduo é porteado por um **OR de quatro termos** (`:406`). Com sete campos e o gate intocado, um resíduo composto **só** das classes novas não dispara aviso nenhum — a operadora vê "Mesclagem concluída" e mais nada. Achado lateral: a linha "Re-apontados" (`:399-401`) **já omite `logins`** hoje. | `Architect.md` §Arquivos a modificar (linha do painel); `tasks.md` Passo 25 (gate + o nit pré-existente de `logins` consertado de carona) |
| **R3-W5** | **São dois parágrafos de `controle-de-acesso.md`, não um.** O parágrafo seguinte ao `BR-ACL-019` (`_(catalogo-pessoas-autorizacao, P5, D4)_`, ~linha 113) documenta que o **vínculo de segundo login** entra pelo **mesmo** `pessoasmerge.Merge` — herda, portanto, o re-apontamento de tombstones e a soma no teto de operações. O delta só citava a linha das "4 classes". | `Architect.md` §Documentação (linha de `controle-de-acesso.md`); `tasks.md` Passo 33 |

### Round 3 — suposições do delta que o agente verificou como VERDADEIRAS

- **Índice automático vale.** `firestore.indexes.json` (raiz) tem dois `indexes` (ambos `audit`) e um único `fieldOverrides` — `reservas.pessoaId` —, que **acrescenta** escopo `COLLECTION_GROUP` em vez de desabilitar indexação. Zero override sobre `pessoas`. Índice de campo único de `mergedInto` existe por padrão.
- **`firestore.rules` não é afetado.** `rules:15-18` autoriza leitura por `request.auth.uid in resource.data.uids`; o tombstone nasce com `uids: []` (`service.go:387`) e o F10 não toca `uids`.
- **`mergedAt` não tem consumidor que quebre.** Leituras em `pessoas/service.go:204,245`, `pessoasmerge/service.go:99`, `frontend/src/lib/types.ts:266` — e no frontend só aparece em **fixtures de teste**. Nenhum ramo de produção lê. `PessoaData()` só é aplicada a `targetSnap.Ref`/`duplicateSnap.Ref` (`service.go:376,389`), então o tombstone re-apontado por `tx.Update` preserva `mergedAt`, `roles: {}` e `uids: []`. Nenhuma query de `pessoas` ordena por `updatedAt`.
- **Ciclo é impossível**, como a spec afirma.
- **`frontend/e2e/pessoas-merge.test.ts` não quebra** — assere sobre `users/{uid}.pessoaId` e `pessoas/{alvo}.uids`, nada sobre `mergedInto` nem sobre o texto de referências.
- **Nenhuma AD contradiz o F10** (AD-041..AD-046 conferidas). A AD-042 dá dono único da cadeia a `pessoas`, que o F10 respeita.
- **Rollback por `git revert` puro continua valendo** para os tombstones re-apontados.
- **Re-execução do closure de `RunTransaction` não é caminho de colisão** — `t.writes` é zerado antes de cada retry (`firestore@v1.22.0/transaction.go:238`).
- **O nome `mesclagensAnteriores` está correto e não é impreciso:** cada mesclagem absorve exatamente uma duplicata, logo o número de tombstones apontando para ela **é** o número de mesclagens anteriores dela.

### Round 3 Notes reconhecidas

- O teto de 500 com sete classes: sem achado próprio além do R3-B1 (que corrige a contagem da rodada). O fan-in ilimitado da classe nova já estava declarado e tratado como as demais.
- Sequenciamento com a #9+P3: sem contradição nova. A sessão que trabalha nela foi avisada em 2026-08-19 de que encontrará **sete** classes.

### Round 3 — riscos residuais (não verificáveis offline)

- Se o emulador de fato serve `pessoas where mergedInto == <id>` sem pedir índice — exige execução. Já é o **Passo 17**.

---

## Round 1 (autocrítica) — findings

Passe adversarial sobre `Architect.md` + `tasks.md`, com verificação pontual contra o código real
(`almoco/reserva_service.go`, `atendimento/service.go`, `membros/service.go`,
`pessoasmerge/{service,merge,types}.go`, `pessoas/service.go`).

**Veredito: precisa revisão → corrigido.** 5 blockers, 7 warnings, 1 note. Todos aplicados.

O achado mais importante da rodada (**R1-B5**) é de um tipo incomum: **um dos nove achados da
auditoria de origem está factualmente errado**, e o plano o tinha herdado sem verificar. A Fase 1
tratou F1–F9 como confirmados porque a auditoria dizia ter lido o código; a verificação desta rodada
mostra que F7 não se sustenta.

### Round 1 Blockers (aplicados)

| ID | Finding | Aplicado em |
|---|---|---|
| **R1-B1** | **A cura podia apagar um vínculo obrigatório.** A condição de cura era "o id resolvido difere do persistido". `ResolveChainSoft` devolve `""` quando a cadeia não termina em registro vivo — e `"" != "abc"` é verdadeiro. O plano, como escrito, mandava gravar `pessoaId: ""` justamente no caso degenerado, num campo que é **obrigatório** desde a P11 (AD-046, item 1: "string vazia/ausente não é mais um estado alcançável"). A mordida que existe para consertar o vínculo passaria a destruí-lo, e em silêncio: a leitura continuaria mostrando o mesmo placeholder de antes. | `Architect.md` §A4 (condição 3 reescrita com a trava explícita e o porquê); `tasks.md` Passo 5 (guarda obrigatória + condição de *done* que exige o teste do caso irrecuperável) |
| **R1-B2** | **Uma cadeia corrompida derrubaria a listagem inteira.** O plano não dizia se `ResolveChainBatch` degrada por id ou falha o lote. A leitura natural (propagar como o `ResolveChain` faz) significaria que **uma** `Pessoa` com cadeia acima do teto quebra a listagem do Caixa inteira — exatamente a classe de falha que A1 existe para eliminar. | `Architect.md` §A1 (contrato de degradação por id, orçamento de saltos contado em rodadas); `tasks.md` Passos 1 e 2 (caso de teste dedicado: id corrompido no meio de um lote saudável) |
| **R1-B3** | **O conserto do F2 nasceria com o F1 dentro.** `nomeVoluntarioTx` — o join que monta o nome dentro da mensagem `403 "atendimento travado — apenas X pode editá-lo"` — não estava nomeado em lugar nenhum do plano. Sem migrá-lo, o blocker seria consertado (a atendente volta a editar) mas a mensagem continuaria nomeando o **registro absorvido**: o defeito original sobrevivendo dentro do próprio conserto dele. | `Architect.md` §A6 (bullet próprio, com o motivo); `tasks.md` Passo 7 (inclusão explícita + condição de *done*) |
| **R1-B4** | **`tasks.md` mandava executar um passo antes da dependência dele.** O Passo 17 (verificação de índice) estava na primeira camada do arquivo, mas depende do Passo 15. O Coder executa o arquivo de cima para baixo — numeração e ordem de execução tinham de concordar. | `tasks.md` (Passo 17 movido para o bloco `pessoasmerge`, com nota de por que a camada Firestore não tem passo próprio) |
| **R1-B5** | **A premissa do achado F7 é falsa, e apagar o ramo criaria um defeito pior do que o nit que fecha.** A auditoria afirma que "a UI não tem mais como produzir `atual === ''`". Verificação no código: o `PessoaPicker` **zera** `pessoaId` quando a operadora digita em vez de selecionar (Q6, deliberado desde a P10) — e é por isso que `atendimento/agendamentos/+page.svelte:498` carrega um guard explícito contra esse estado. Guard não se escreve contra estado inalcançável. Pior: as **duas** superfícies do Almoço **não** têm esse guard e dependem hoje do `400 "pessoa é obrigatória"` — explícito e correto. A "simplificação" natural ao apagar o ramo (vazio → `undefined`) trocaria esse erro explícito por um **no-op silencioso que preserva o vínculo antigo**: a operadora digita um nome, vê "Reserva atualizada." e nada mudou. Some ainda um segundo dano: `api.ts` tipa os dois payloads como `string \| null` com doc-comments explicando que remover o `\| null` derruba `npm run check` — e `api.ts` não estava na lista de arquivos a modificar. | `Architect.md` §A9 (decisão revista em 3 itens), §Arquivos a modificar, §R8 (risco reclassificado como materializado-e-resolvido); `tasks.md` Passo 27 (só doc-comment; proibição explícita de mexer no comportamento, no tipo e em `api.ts`), Passo 27b (novo — portar o guard para as duas superfícies do Almoço), Passo 29 (testes mantidos, cobertura do guard novo) |

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|---|---|---|
| **R1-W1** | Assinatura de `ResolveChainBatch` ambígua entre `ids` e `refs`. Baseá-la em refs vazaria a coleção para dentro do resolvedor e quebraria a simetria com `ResolveChain`. | `Architect.md` §A1; `tasks.md` Passo 1 |
| **R1-W2** | A tabela de classes do merge é percorrida em **dois contextos de execução** — `Preview`/`medirResiduo` fora de transação, transação principal/`reconcileRound` dentro. Tabela que assuma um dos dois serve metade dos quatro lugares e obriga a segunda cópia, que é o que ela existe para eliminar. | `Architect.md` §A5 (bullet novo); `tasks.md` Passo 15 |
| **R1-W3** | A leitura natural do plano ("todo join passa a atravessar a cadeia") revogaria a D16 por descuido — `CreateReserva` **rejeita** tombstone por decisão viva, e os dois `resolveVinculoChain` **hard** são de escrita. Faltava a lista do que **não** se toca. | `Architect.md` §A5b (seção nova); `tasks.md` Passo 3 |
| **R1-W4** | Sufixo de audit da cura sem dono declarado → três cópias de uma string sobre mesclagem, divergindo com o tempo. É o achado F1 em miniatura, e aqui **não** vale o precedente de duplicação aceita do `orfaoPlaceholder` (AD-003): aquele nasceu clonado e é estável, este nasce agora. | `Architect.md` §A4; `tasks.md` Passo 1 (constante exportada de `pessoas`, dona da cadeia por D1) |
| **R1-W5** | Brownfield sem ordem de revert declarada. | `Architect.md` §Modelo de dados → *Rollback* (revertível por `git revert` puro, com o argumento de por que a cura não deixa dado a limpar) |
| **R1-W6** | Nenhum passo verificava `.claude/` contra o comportamento novo. Varredura achou uma ocorrência real (`testing.md` §7, lista de arquivos e2e que deixam estado permanente). | `tasks.md` Passo 33b (novo) |
| **R1-W7** | **Path errado do arquivo de índices.** O plano dizia `firebase/firestore.indexes.json`; o arquivo vive na **raiz** do repositório. Somado a isso, o arquivo real revela uma assimetria que convida ao erro: existe `fieldOverrides` para `reservas.pessoaId` com escopo `COLLECTION_GROUP` — porque a mesclagem consulta `reservas` como collection group. As consultas novas são sobre `agendamentos`, coleção simples, e **não** precisam de override equivalente. Sem a nota, copiar o bloco de `reservas` por analogia é o erro provável. | `tasks.md` Passo 17 (path corrigido + nota da assimetria) |

### Round 1 Notes reconhecidas

| ID | Finding | Tratamento |
|---|---|---|
| **R1-N1** | Não está confirmado que o ramo no-op de `UpdateReserva` alcança o `tx.Set` — se houver early-return sem escrita, ali não há cura de carona, e forçar uma escrita violaria A4. | Aplicado como **verificação obrigatória antes de editar**, no Passo 5, em vez de suposição |

### Round 1 — o que foi verificado e está correto

- **F5 realmente dissolve como corolário de F1.** As duas resoluções do Caixa indexam por
  `pessoaId` **persistido**: `semearDeReservas` mapeia id-persistido → nome vindo do join do backend,
  e `resolverIdentidades` mapeia id-persistido → nome vindo de `getPessoa` (que segue a cadeia desde
  a P9). Com o backend passando a devolver o nome canônico, as duas viram a mesma entrada. Nenhum
  código próprio para F5 — a conclusão da Fase 1 se confirma no código.
- **A cura é de fato gratuita nos cinco caminhos do Almoço.** Todos fazem
  `tx.Set(reservaRef, reservaData(r))` — documento inteiro. Curar é uma atribuição antes do `Set`,
  zero operação nova, teto de escrita intacto.
- **`DeleteReserva` corretamente fora da cura** — `tx.Delete`, o documento está indo embora.
- **`membros.UpdateMembro` corretamente fora da cura** — usa batch com leitura fora de transação.
- **A afirmação de índice se sustenta:** as duas consultas novas são igualdade em campo único, mesmo
  formato de `agendamentos where pessoaId == <id>`, em produção desde a P4 sem entrada em
  `firestore.indexes.json`. Ainda assim o Passo 17 verifica contra o emulador em vez de confiar.

---

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco, por agente independente (despachado pelo operador —
o agente desta sessão não gera subagentes próprios). Veredito do agente: **NEEDS REVISION** —
3 blockers, 6 warnings, 4 notes. **Todas aplicadas.** A única pergunta que a rodada deixou aberta
(R2-B3, forma da defesa em profundidade) foi decidida pela dona em 2026-08-19: **manter as duas
camadas**, sem ajuste no que já estava aplicado.

**A sombra comum dos três blockers**, na leitura do próprio agente: o plano mapeava *sites de leitura*
com precisão e errava em *assinaturas e chamadores compartilhados*. Duas rodadas de crítica sobre o
mesmo plano quase deixaram passar, duas vezes, o mesmo defeito: **consertar o blocker F2 pela
metade** — o R1-B3 pegou a mensagem de erro ainda nomeando o registro absorvido, e o R2-B2 pegou o
campo ainda **guardando** o id absorvido. Vale como lição da mordida: num conserto de identidade,
"validou na canônica" e "gravou a canônica" são afirmações diferentes, e só a segunda é o conserto.

### Round 2 Blockers (3 de 3 aplicados)

| ID | Finding | Aplicado em |
|---|---|---|
| **R2-B1** | **`resolveVoluntario` é compartilhada com `CreateAgendamento`** (`:500,:506` criação; `:872,:880` edição). O Passo 9, como escrito, afrouxaria a função inteira — fazendo a **criação** passar a aceitar voluntário mesclado e revogando por efeito colateral a assimetria criação-rejeita / edição-resolve que o `Analyst.md` declara **intacta** e que A5b protege no módulo vizinho. Nem o Architect nem as tasks nomeavam `CreateAgendamento`. O plano teria destruído, no Atendimento, a decisão que ele próprio blinda no Almoço. | `Architect.md` §A6 (função **dividida** em `resolveVoluntarioCriacao` / `resolveVoluntarioEdicao`, com tabela de política), §A5b (linha nova); `tasks.md` Passo 9 (reescrito), Passo 19 (teste de regressão: criação com voluntário mesclado continua `400`) |
| **R2-B2** | **`resolveVoluntario` devolve `(string, error)` — só o nome, nunca o id.** Mesmo resolvendo a cadeia, as linhas de atribuição só tocam `...VolunteerName`, e `agendamentoData` grava o `...VolunteerPessoaID` **como veio do payload**. O blocker F2 renasceria dentro do conserto dele: validaria na canônica e persistiria o id morto. A ordem entre validação (Passo 9) e cura (Passo 10) também não estava definida — os dois podiam disputar o mesmo campo. | `Architect.md` §A6 (assinatura passa a devolver id canônico + nome; divisão de responsabilidade validação=campo tocado / cura=campos não tocados); `tasks.md` Passo 9, Passo 10, Passo 19 (asserção **relendo o documento**, não pela resposta — a resposta traz o nome certo mesmo com o id errado, que foi como o defeito original passou despercebido) |
| **R2-B3** | **Remover o ramo de `patchPessoaId` troca um `400` alto por um no-op silencioso.** ⚠️ **Já detectado independentemente pela Round 1 (R1-B5) e já corrigido** antes de a Round 2 voltar — as duas rodadas convergiram no mesmo achado por caminhos diferentes, o que reforça a gravidade. O fresh-eyes formulou a saída como escolha (*bloquear `""` na UI das duas telas do Almoço* **ou** *manter o `null` como defesa em profundidade*); o estado aplicado faz **as duas**. **Decisão da dona, 2026-08-19: manter as duas camadas** — guard na UI e o `400` do servidor como defesa em profundidade. Sem ajuste. | `Architect.md` §A9, §R8; `tasks.md` Passos 27, 27b, 29 — **aplicado e confirmado** |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|---|---|---|
| **R2-W1** | **São seis lugares que somam `Referencias`, não quatro.** Além dos quatro nomeados, `Merge` (`:497-501`) e `reconcileSweep` (`:520-524`) somam **campo a campo** — e **compilam mudos** com campos novos: as classes novas não seriam somadas e o relatório reportaria menos do que re-apontou. A frase de auditoria da transação principal (`:459`) também não estava no plano, só a da rodada. | `Architect.md` §A5 (soma vira método dirigido pela tabela); `tasks.md` Passo 15, Passo 20 (caso dirigido: re-apontamento **na varredura**) |
| **R2-W2** | A tabela de descritores **não cabe** em `membros` (duas consultas, ramo de consolidação, regra de papel) nem em `logins` (sem `updatedAt`, alimenta união de `uids`) — o *Done* do Passo 15 era inalcançável como escrito. | `Architect.md` §A5 (escopo da tabela = classes de vínculo simples; `membros`/`logins` à parte mas dentro da contagem e da soma); `tasks.md` Passo 15 |
| **R2-W3** | Path errado do arquivo de índices (raiz, não `firebase/`) e o check do Passo 17 não pode falhar contra o emulador. | Path já corrigido no R1-W7; mantido como verificação barata + nota da assimetria de `COLLECTION_GROUP` |
| **R2-W4** | **F1 sobrevivia em `membros`:** o Passo 12 migrava três joins, mas `UpdateMembro`, `DeleteMembro` e `CreateMembro` continuavam com get cru. Os dois primeiros usam a identidade para a **frase de auditoria** — mesmo defeito que o R1-B3 pegou em `nomeVoluntarioTx`. | `Architect.md` §Arquivos a modificar (cinco joins), §A5b (`CreateMembro` rejeita, fica); `tasks.md` Passo 12 |
| **R2-W5** | `api.ts` fora da lista de arquivos, com comentários que explicam o `\| null` que o plano removia. | **Resolvido por R1-B5**: o plano deixou de remover o `\| null`, e `api.ts` continua correto sem ser tocado. Registrado em `Architect.md` §A9 item 2 |
| **R2-W6** | e2e sem mecânica definida: REST do emulador ≠ API Go; `authedPage` fixa um papel por teste; escrever `pessoas` por REST pula `nameFold`/`phoneKey`. | `Architect.md` §Smoke → *Mecânica*; `tasks.md` Passo 30 |

### Round 2 Notes (aplicadas)

| ID | Finding | Aplicado em |
|---|---|---|
| **R2-N1** | Dois pontos de duplicidade (`CreateReserva` ~928 e `UpdateReserva` ~1204), não um. | `tasks.md` Passo 6 |
| **R2-N2** | `nomeVoluntario` em `ListAgendamentos` distingue `""` de irrecuperável; `ResolveChainBatch` colapsa os dois — sem preservar o guard, todo agendamento **sem** voluntário passaria a exibir "(pessoa não encontrada)". | `tasks.md` Passo 7 |
| **R2-N3** | `docs/business-rules/membros.md` fora da lista de documentação. | `Architect.md` §Documentação; `tasks.md` Passo 33c (novo) |
| **R2-N4** | Passo 9 não dizia se `ErrCadeiaCorrompida` vira 400 ou 500. | `tasks.md` Passo 9 — **500**, mesmo mapeamento do `resolveVinculoChain` existente |

### Round 2 — suposições que o agente verificou como verdadeiras

Índice automático (a afirmação do §Modelo de dados se confirma); `patchPessoaId` tem **exatamente**
três chamadores (R8 fecha — o problema não era um quarto chamador, era o efeito nos três); os cinco
`tx.Set(reservaData)` são reais e `DeleteReserva` é `tx.Delete`; **R1-N1 resolve positivamente** (o
ramo no-op de `UpdateReserva` alcança o `Set`, então a cura ali é de fato de carona);
`MaxMergeHops = 5` e os sentinelas como descritos; **AD-047 é a próxima entrada livre**;
`firestore.rules` sem coleção nova.

### Round 2 — riscos residuais (não verificáveis offline)

- Sinalização de índice faltante pelo emulador — o agente não subiu a stack. É o que o Passo 17 existe
  para fechar.
- Coverage de `src/lib/**` após as mudanças de teste.
- Se o `PessoaPicker` de fato zera `pessoaId` na digitação — o agente leu os comentários dos três
  consumidores, não o componente. **Nota:** a Round 1 verificou isto direto no código
  (`agendamentos/+page.svelte:493-498` documenta e guarda o comportamento), e é o alicerce do
  R1-B5/R2-B3. Vale reconfirmar no `PessoaPicker` durante o Passo 27b.

### Round 2 sobrescreveu Round 1

Nenhum caso. As duas rodadas **convergiram** em R1-B5 / R2-B3 por caminhos independentes; nenhuma
correção de Round 1 foi desfeita.
