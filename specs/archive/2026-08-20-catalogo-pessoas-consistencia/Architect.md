# Architect: catalogo-pessoas-consistencia (P12)

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.
>
> **Reaberta em 2026-08-19** para acomodar o **F10** (a mesclagem mantém a cadeia rasa), acrescentado
> ao `Analyst.md` na mesma data. O delta de Fase 2 está em **A5c**, e o que ele obriga a mexer nas
> outras seções está marcado com *(F10)*. Nada de A1–A4 muda: o F10 é prevenção na escrita e **não**
> substitui a travessia na leitura.

## Abordagem

Dez decisões numeradas — A5 carrega dois adendos (A5b, A5c). As três primeiras carregam a mordida; o
resto encaixa nelas.

### A1 — A cadeia continua com **um dono só**: `pessoas` ganha dois resolvedores de *leitura*, irmãos do `ResolveChain` existente

O achado F1 tem uma causa mecânica: `pessoas.ResolveChain` (D1, AD-042) devolve **erro sentinela**
(`ErrPessoaNaoEncontrada`, `ErrCadeiaCorrompida`) quando a cadeia não termina em registro vivo. Isso
é exatamente o certo para os três consumidores atuais, que são todos caminhos de **escrita ou de
autorização** — lá, não resolver é motivo para recusar. Nenhum caminho de leitura pôde adotá-lo,
porque uma listagem não pode morrer porque uma `Pessoa` sumiu. O resultado foi cada módulo
implementar o seu próprio "join tolerante" com `tx.Get` cru — e todos os quatro trataram tombstone
como documento inexistente.

A saída **não** é um quinto clone. É dar a `pessoas` a forma de leitura que faltava, mantendo D1
intacto:

- **`ResolveChainSoft(get, id)`** — mesma travessia do `ResolveChain`, mesmo teto `MaxMergeHops`, mas
  degradando em vez de recusar: `id == ""` → `("", nil, nil)`; `ErrPessoaNaoEncontrada` e
  `ErrCadeiaCorrompida` → `("", nil, nil)`; **erro de infraestrutura continua subindo**. Devolve o id
  canônico junto com o snapshot, porque quem cura (A4) precisa do id, e quem só exibe ignora.
- **`ResolveChainBatch(getAll, ids)`** — a forma em lote, para as três listagens. Resolve por
  **rodadas** (uma leitura em lote por nível da cadeia, no máximo `MaxMergeHops` rodadas), não uma
  leitura por registro. Devolve, para cada id **pedido**, o id canônico e o snapshot vivo — ou o par
  vazio quando não resolve.

Implementar as duas ao lado do `ResolveChain` no mesmo arquivo, compartilhando o laço de saltos, é o
que impede a terceira semântica de nascer. `get`/`getAll` continuam injetados (a função é agnóstica a
transação vs. leitura solta), como o `ResolveChain` já é.

🔴 **A1 não é encolhido pelo F10** *(F10)*. A5c faz a mesclagem manter a cadeia rasa, e a leitura
natural disso é "então a travessia virou código morto". **Não virou**, por três razões independentes:
a prevenção tem a mesma janela de leitura fantasma que todas as outras classes da mesclagem; as
cadeias já profundas no banco não são varridas, por decisão; e `MaxMergeHops` continua sendo defesa
contra dado corrompido e contra laço, que nenhuma prevenção elimina. Os dois resolvedores, o laço e o
teto ficam **literalmente como especificados acima**. O que o F10 muda em A1 é uma coisa só: o
**doc-comment do `MaxMergeHops`**, que hoje afirma "o invariante de profundidade é 1" — passa a
afirmar o que passa a ser verdade, que a profundidade **converge** para 1.

**Por que `("", nil, nil)` e não um erro tipado que o chamador ignora:** o `pessoaIdentity` de cada
módulo já é nil-safe e já devolve o placeholder para `snap == nil`. Devolver nil faz os quatro
helpers de identidade continuarem valendo **sem alteração** — só a origem do snapshot muda. É a
mudança de menor superfície possível para o maior dos dez achados.

**Dois detalhes de contrato que parecem cosméticos e não são** *(R1-B2, R1-W1)*:

- **A assinatura injetada recebe `ids`, nunca `refs`.** `ResolveChainBatch(getAll func([]string)
  ([]*firestore.DocumentSnapshot, error), ids []string)` — simétrica ao `get func(id string)` do
  `ResolveChain`. Quem monta `Collection(pessoas.Collection).Doc(id)` é o **chamador**, exatamente
  como hoje. Uma assinatura baseada em `refs` obrigaria `pessoas` a devolver refs prontas e vazaria
  a coleção para dentro do resolvedor.
- **A degradação é por id, nunca do lote inteiro.** Um único id com cadeia corrompida **não pode**
  fazer `ResolveChainBatch` devolver erro — a listagem inteira do Caixa morreria por causa de uma
  `Pessoa` ruim. Cada id pedido resolve ou degrada **individualmente**; só erro de infraestrutura
  (que atinge a leitura toda de qualquer forma) sobe. O orçamento de saltos é o mesmo
  `MaxMergeHops`, contado em **rodadas de leitura em lote**: um id que ainda não chegou a registro
  vivo depois da última rodada degrada, e os outros seguem resolvidos.

### A2 — Trocar `tx.Get(pessoas/{id})` por `ResolveChainSoft` fecha F1 **e** F3 no mesmo movimento

Os sete sites do `almoco` que hoje fazem `if err != nil { return err }` (F3) e os sites equivalentes
de `atendimento`/`membros` passam todos a chamar `ResolveChainSoft`. Consequências que caem juntas:

- O nome exibido passa a ser o da `Pessoa` canônica (F1).
- `codes.NotFound` deixa de existir para o chamador — vira o par vazio → placeholder (F3). Os sete
  `500` do balcão somem **por construção**, não por um `if` a mais em sete lugares.
- O ramo `!snap.Exists()` de `pessoaIdentity`, hoje código morto nesses sete caminhos, volta a ser
  alcançável — e passa a ser o único caminho para o placeholder.

Isto é o coração da mordida: um helper novo, sete sites de `almoco`, dois de `atendimento`, dois de
`membros`, todos com a mesma edição mecânica.

### A3 — As três listagens migram para `ResolveChainBatch`, preservando o join em lote

`almoco.ListReservas`, `atendimento.ListAgendamentos` e `membros.ListMembros` já montam `refs` →
`GetAll` → mapa por id. A migração troca esse miolo pelo `ResolveChainBatch` e mantém o mapa. O
contrato de custo fica declarado: **uma leitura em lote por nível de cadeia presente no conjunto**,
não uma por registro. Conjunto sem nenhum tombstone (o caso normal) custa exatamente o que custa
hoje: uma rodada.

`ListAgendamentos` é o único que resolve **três** campos por documento (atendido + dois voluntários):
os ids dos três entram no mesmo conjunto, uma vez, e a resolução é compartilhada.

### A4 — Cura de carona, **só dentro de transação**

Regra única, fácil de verificar: um caminho cura o `pessoaId` quando — e apenas quando — as três
condições valem juntas.

1. O snapshot da `Pessoa` foi lido **transacionalmente** no mesmo bloco de leituras.
2. O documento que carrega o vínculo **já vai ser gravado** por outro motivo, na mesma transação.
3. O id resolvido é **não-vazio** e difere do persistido.

🔴 **A condição 3 é uma trava de segurança, não uma otimização** *(R1-B1)*. `ResolveChainSoft`
devolve `("", nil, nil)` quando a cadeia não termina em registro vivo. Curar sem exigir
**não-vazio** gravaria `pessoaId: ""` num documento cujo vínculo é **obrigatório** desde a P11
(AD-046, item 1: "string vazia/ausente não é mais um estado alcançável") — a mordida que existe para
consertar a consistência do vínculo passaria a **destruí-lo**, exatamente no caso degenerado, e
silenciosamente, porque a leitura continuaria mostrando o placeholder que já mostrava. Formulação
literal da regra: **cadeia que não resolve exibe placeholder e não escreve nada.**

Isto sai de graça no `almoco`: os cinco caminhos de pagamento/check-in já fazem
`tx.Set(reservaRef, reservaData(r))` — documento inteiro. Curar é atribuir o id canônico ao campo
antes do `Set`, **zero operação adicional**, teto de escrita inalterado.

Onde **não** cura, e por quê:

| Caminho | Cura? | Razão |
|---|---|---|
| `almoco` — 5 caminhos de pagamento/check-in | ✅ | `tx.Set` de documento inteiro já acontece |
| `almoco.UpdateReserva`, ramo com `pessoaId` presente | já curava | `resolveVinculoChain` desde a P10 (AD-045) |
| `almoco.UpdateReserva`, ramo sem `pessoaId` no corpo | ✅ | grava o documento de qualquer forma |
| `almoco.DeleteReserva` | ❌ | o documento está sendo apagado |
| `atendimento.UpdateAgendamento` — atendido e os 2 voluntários | ✅ | grava o documento de qualquer forma |
| `membros.RegistrarRenovacao` | ✅ | `tx.Set` de documento inteiro dentro de tx |
| `membros.UpdateMembro` | ❌ | usa **batch**, com leitura fora de transação — curar a partir de leitura não-transacional é escrita baseada em estado que pode ter mudado. A janela de corrida já aceita ali vale para o *nome do audit*, não para reescrever um vínculo |
| Qualquer listagem | ❌ | leitura pura não escreve |

**Auditoria da cura.** A ação já auditada da operação ganha um sufixo quando a cura acontece — nunca
um registro de audit próprio (seria uma segunda operação, e a cura não é um ato da operadora). Sem
cura, a ação fica byte a byte como está hoje — nenhum teste de audit existente muda.

O sufixo é `" · vínculo de pessoa atualizado para o registro canônico após mesclagem"`, e o **dono é
o pacote `pessoas`** *(R1-W4)* — uma constante exportada, importada pelos três módulos. Aqui **não**
vale o precedente de duplicação aceita do `orfaoPlaceholder` (AD-003, quatro clones): aquele texto
nasceu clonado e é estável; este nasce agora, e é literalmente o achado F1 em miniatura — três
cópias de uma string sobre mesclagem, divergindo com o tempo, é o defeito que esta mordida existe
para consertar. `pessoas` é o dono porque já é o dono da cadeia (D1).

### A5 — Mesclagem: as classes de referência viram **tabela**, e os dois voluntários entram

Hoje as quatro classes estão escritas à mão em quatro lugares (contagem do preview, re-apontamento da
transação principal, rodada de reconciliação, medição de resíduo). Acrescentar duas classes copiando
o padrão significaria seis blocos manuais em quatro lugares — e é exatamente o formato que fez a
#8b criar dois campos novos sem ninguém notar que o merge não os cobria.

A refatoração é declarativa: **uma lista de descritores de classe** (nome para a frase de auditoria,
consulta que acha as referências, campo a reescrever, ponteiro para o contador em `Referencias`), e
os quatro lugares passam a percorrer a lista. Acrescentar uma classe passa a ser acrescentar uma
entrada — que é a obrigação que esta mordida assumiu em troca da precedência sobre a #9+P3
(`Analyst.md` §R1).

Duas armadilhas que a tabela precisa resolver, e que não existiam com quatro classes:

- **Um documento pode cair em mais de uma classe.** Um agendamento cuja `Pessoa` absorvida é ao mesmo
  tempo a atendida e a voluntária efetiva aparece em duas (ou três) consultas. As escritas devem ser
  **deduplicadas por referência de documento** e combinadas num único `tx.Update` com os vários
  campos. Sem isso, o mesmo documento consome duas escritas do teto e o `updatedAt` é escrito duas
  vezes.
- **Contagem de classe ≠ contagem de operação.** `Referencias` conta **por classe** (o agendamento
  acima conta 1 em cada uma — é o que a operadora precisa ver). `contarOperacoes` conta **documentos
  distintos**. Os dois números divergem de propósito, e a divergência precisa estar comentada onde
  ela é calculada, senão o próximo leitor "conserta" um dos dois.

- 🔴 **São OITO lugares, não seis — e os dois últimos derrubam a classe do F10 em silêncio**
  *(R2-W1 + R3-B1)*. Além dos quatro nomeados, `Referencias` é somada **campo a campo** em mais dois:
  `Merge` (agregando o resultado da varredura ao da transação principal) e `reconcileSweep`
  (acumulando as rodadas). Esses dois **compilam mudos** com campos novos — as classes novas
  simplesmente não seriam somadas, e o relatório reportaria menos do que re-apontou. É a mesma
  família do R3 (o zero-value que continua compilando enquanto mente).
  **Correção estrutural:** a soma vira um método de `Referencias` dirigido pela mesma tabela, para
  que acrescentar uma classe nunca exija achar um `+=` perdido. Some-se a isso a **frase de auditoria
  da transação principal** (que enumera "%d reservas, %d agendamentos e %d login(s)"), que o plano
  também não citava — só a frase da rodada.

  🔴 **Os dois lugares que o Round 3 acrescentou, e por que são de gravidade diferente**
  *(R3-B1)* — os dois vivem **dentro** de `reconcileRound`, e nenhum dos seis anteriores os cobre:

  1. **O curto-circuito de rodada vazia**, [`service.go:622-624`](../../backend/internal/pessoasmerge/service.go):
     `if len(reservaSnaps)==0 && len(agendamentoSnaps)==0 && len(userSnaps)==0 && !podeReapontarMembro { return nil }`.
     Com a classe do F10 na tabela mas este guard intocado, uma rodada cujo **único** retardatário
     é um tombstone retorna `Referencias{}` → `reconcileSweep` lê isso em `service.go:526` como
     **convergência** e dá `break` → o tombstone nunca é re-apontado e vira **resíduo permanente**.
     A metade "varredura" da prevenção deixa de existir para a única classe que a spec disse que
     dependia dela.
  2. **`contarOperacoesRodada`**, [`merge.go:130`](../../backend/internal/pessoasmerge/merge.go) —
     soma de **arity fixa** (`nReservas, nAgendamentos, nUsers, nMembro, uidsUpdate, nAudit`). A
     classe nova não entra no total, e o teto da rodada passa a subestimar.

  **Efeito sobre o critério de aceite do R9:** ele é **literalmente falsificado** por esses dois
  sites — acrescentar uma classe exige tocá-los. Ou o guard e a contagem passam a ser dirigidos pela
  tabela (correção estrutural, preferida), ou o critério do R9 precisa ser reescrito para declarar as
  exceções. Não é aceitável deixar os dois como estão e manter a frase do R9.
- 🟡 **A tabela cobre as classes *uniformes*, não todas as seis** *(R2-W2)*. `membros` (duas
  consultas, ramo de consolidação, regra de papel própria) e `logins` (sem `updatedAt`, e alimenta a
  união de `uids` no target) **não cabem** no descritor — forçá-los para dentro produziria um
  descritor com tantas exceções que deixaria de ser tabela. Escopo real: as classes de vínculo
  simples — `reservas`, os **três** campos de `agendamentos` e o `mergedInto` de `pessoas` *(F10,
  A5c)*. `membros` e `logins` continuam tratados à parte, mas **entram na estrutura de contagem e na
  soma** pela mesma via. O critério de aceite do R9 vale para a família uniforme, que é exatamente
  onde a #9+P3 vai acrescentar (prescrições e passes são vínculos simples).
- **A tabela é percorrida em dois contextos de execução diferentes** *(R1-W2)*. `Preview` e
  `medirResiduo` leem **fora** de transação (`.Documents(ctx)`); a transação principal e
  `reconcileRound` leem **dentro** (`tx.Documents`). O descritor de classe precisa expor a consulta
  de forma parametrizável pelo executor — mesmo princípio do `get` injetado do `ResolveChain`. Uma
  tabela que assuma um dos dois contextos serve metade dos quatro lugares e obriga a segunda cópia,
  que é justamente o que ela existe para eliminar.

`Referencias` ganha **três** campos: `voluntariosPrevistos`, `voluntariosEfetivos` (F2) e
`mesclagensAnteriores` *(F10, A5c)*. Acréscimo de campo é compatível para o cliente; o painel de
mesclagem ganha as três linhas nas três exibições que já tem.

**Sobre o nome do terceiro campo:** o código chama a coisa de *tombstone*, mas os quatro campos que
já existem no wire são substantivos de domínio em pt-BR (`reservas`, `agendamentos`, `membros`,
`logins`) e o painel os exibe direto para a operadora de `gestao`. `mesclagensAnteriores` mantém a
língua e descreve o que ela precisa entender — "esta pessoa já tinha absorvido N registros, e eles
vão junto". O descritor interno pode continuar se chamando de classe de tombstone; o **wire** e o
rótulo não vazam a palavra.

### A5b — O que **não** é tocado, declarado para não ser "unificado" por engano

*(R1-W3)* Três coisas parecem candidatas óbvias a entrar na migração e **não** entram. Sem esta nota,
a leitura natural do plano ("todo join passa a atravessar a cadeia") revoga decisões vivas por
descuido:

| Site | Fica como está | Porquê |
|---|---|---|
| `almoco.CreateReserva` — join de identidade da resposta | intacto | `CreateReserva` **rejeita** tombstone (D16 intacto, AD-045/AD-046 item 5). O snapshot ali é sempre de registro vivo; trocar por resolvedor soft não muda nada e sugere que a rejeição caiu. |
| `almoco.SplitReserva` | intacto | Já resolve a cadeia na escrita desde a P11 (`resolveVinculoChain` hard). |
| `resolveVinculoChain` em `almoco` e em `atendimento` | intactos | São os resolvedores **hard** dos caminhos de escrita. A forma soft é para leitura. Fundir os dois é reintroduzir o problema original com o sinal trocado: uma escrita que degrada em silêncio. |
| `atendimento.CreateAgendamento` — validação de voluntário | **rejeita**, como hoje | *(R2-B1)* Caminho de criação: o id vem de um select que acabou de listar atendentes vivos, tombstone ali é corrida. Passa a usar `resolveVoluntarioCriacao`, com o mesmo `400`. |
| `membros.CreateMembro` — validação de `pessoaId` | **rejeita**, como hoje | Mesma política: já responde `400 "esta pessoa foi mesclada com outra; busque novamente"`. Caminho de criação, D16 intacto. |

### A5c — F10: os tombstones que apontam para a duplicata viram a **sétima** classe de referência

*(F10)* O achado é o do F2 aplicado à coleção `pessoas`: `mergedInto` é uma referência a
`pessoas/{id}`, armazenada num documento, que a mesclagem nunca re-apontou e nunca mediu. `A → B`, e
depois `B` mesclada em `C`, deixa `A` apontando para um registro morto — e a decisão de desenho que
instituiu o `mergedInto` (P4/D11) já afirmava, sem código que sustentasse, que isso não acontecia.

**Verificação que fundamenta o desenho** (feita no código, não nas specs): `pessoasmerge.Merge` é o
**único caminho que transiciona uma `Pessoa` para tombstone** — o único que grava `mergedInto` com
valor **não-vazio**. Um único ponto de transição é o que torna o invariante enforceable de um lugar
só.

⚠️ **Precisão exigida pelo Round 3 (R3-W2):** a formulação "único escritor de `mergedInto` no
repositório" seria **falsa**. `pessoas.PessoaData` ([`pessoas/service.go:244`](../../backend/internal/pessoas/service.go))
sempre emite o campo, e é chamada em quatro sites fora do merge —
`pessoas/service.go:293`, `admin/service.go:209`, `admin/service.go:260`,
`admin/vinculo_service.go:187`. Todos são **criação de `Pessoa` nova gravando `""`**, o que preserva
o argumento; mas a frase literal não. Não repetir a versão errada no comentário do código: é
exatamente o gênero de afirmação forte-e-quase-verdadeira que produziu o próprio F10.

**A decisão: uma entrada a mais na tabela do A5.** A classe é de vínculo simples e cabe na família
uniforme sem exceção:

| Descritor | Valor |
|---|---|
| Consulta | `pessoas where mergedInto == <resolvedDuplicateID>` |
| Campo a reescrever | `mergedInto` ← `resolvedTargetID` (mais `updatedAt`, como as outras) |
| Contador em `Referencias` | `mesclagensAnteriores` |
| Nome na frase de auditoria | "mesclagem(ns) anterior(es) re-apontada(s)" |

Ela entra nos **oito** lugares do A5 pela mesma via — ver §A5 para a lista completa. É a terceira prova de que a tabela
aceita classe nova sem reescrita, e ela chega **antes** da #9+P3, que é quem cobrou a promessa
(`Analyst.md` §R1).

**Três detalhes que a uniformidade esconde e que a implementação precisa acertar:**

- 🔴 **`mergedAt` NÃO é reescrito.** É a data em que **aquele** registro foi absorvido — dado
  histórico da mesclagem que o criou, não da que o re-aponta. Só `mergedInto` e `updatedAt` mudam. O
  descritor uniforme escreve "o campo + `updatedAt`", e é exatamente isso que se quer aqui; o risco é
  o Coder achar que "atualizar o tombstone" significa refazer o carimbo.
- 🔴 **A consulta não pode colidir com os dois `tx.Set` que a transação já faz em `pessoas`.** A
  transação principal já escreve `pessoas/{target}` e `pessoas/{duplicate}` com `tx.Set` de documento
  inteiro. Se a consulta devolvesse qualquer um dos dois, teríamos `tx.Set` e `tx.Update` sobre o
  mesmo documento na mesma transação, e o resultado dependeria da ordem — silenciosamente.

  🔴 **A prova está certa, mas a justificativa original estava errada, e é a justificativa que vira
  comentário no código** *(R3-W1/R3-P1)*. A versão anterior desta seção dizia "os dois estão vivos no
  momento da leitura, porque D11 resolve os ids pela cadeia antes de decidir". Isso **só vale na
  transação principal**. `reconcileRound` e `medirResiduo` rodam **pós-commit**, quando a duplicata
  **já é tombstone** — e a mesma tabela é percorrida lá. A justificativa certa, que vale nos dois
  contextos:

  > A consulta é `mergedInto == duplicateID`. Pós-commit, a duplicata tem
  > `mergedInto == resolvedTargetID` ([`service.go:383`](../../backend/internal/pessoasmerge/service.go)),
  > e `resolvedTargetID != resolvedDuplicateID` é **imposto** em `service.go:275` (auto-mesclagem é
  > rejeitada com `400`). Logo a duplicata nunca casa com o próprio predicado. O target é vivo
  > (`mergedInto == ""`) e também não casa. O invariante que segura a não-colisão é **"nenhum
  > documento aponta para si mesmo, e auto-mesclagem é rejeitada"** — não "os dois estão vivos".

  Consequência que a versão errada também escondia: o caso perigoso de verdade, se a resolução prévia
  do D11 saísse um dia, **não** é "os dois deixariam de estar vivos". É **alvo cru sendo um tombstone
  que aponta para a duplicata** (`T.mergedInto == duplicateID`, com `tx.Set(T)` na mesma transação) —
  que é precisamente o que o D11 hoje converte em auto-mesclagem rejeitada. É esse o cenário que o
  comentário deve nomear.

  **Re-execução do closure não é caminho de colisão** *(verificado)*: `RunTransaction` zera
  `t.writes` antes de cada retry (`cloud.google.com/go/firestore@v1.22.0/transaction.go:238`) — as
  escritas são bufferizadas no cliente e descartadas, então nenhuma tentativa enxerga o tombstone
  produzido por uma anterior.
- 🟡 **A classe do F10 é a única cujo resultado pode conter um documento que a transação já leu com
  `tx.Get`** *(R3-W3)*. `resolveTombstoneChain` (`service.go:263-273`) faz `tx.Get` em cada elo
  intermediário das duas cadeias. Se a operadora informar `duplicateId = A` com `A → B`, então
  `resolvedDuplicateID = B` e a consulta `mergedInto == B` devolve **`A`** — o próprio id que ela
  digitou. Read-then-Update é legal no Firestore, então não é defeito; mas duas consequências
  precisam estar escritas: (i) `mesclagensAnteriores` passa a **contar o id de entrada**, o que é
  correto e surpreendente, e precisa de caso de teste próprio; (ii) a dedup por referência de
  documento (A5/Passo 16) tem de garantir que `A` não seja escrito duas vezes.
- **Não há como criar ciclo.** O re-apontamento leva `X.mergedInto` de `duplicate` para `target`, e
  `target` é vivo por construção (cadeia de comprimento 0). `X ≠ target`, porque `X` é tombstone e
  `target` não é. Vale escrever no comentário: a pergunta "isso pode fechar um laço?" vai ser feita
  por todo revisor, e a resposta é curta.

**O que o F10 explicitamente NÃO faz** — as três coisas que a analogia com o MediaWiki convida a
fazer e que aqui estariam erradas:

| Convite | Decisão | Porquê |
|---|---|---|
| Parar de atravessar a cadeia na leitura | **não** | Ver A1. A prevenção é convergente, não atômica. |
| Baixar `MaxMergeHops` para 1 ou 2 | **não** | O teto é defesa contra corrupção e laço, não política de saltos permitidos. Baixá-lo transforma a janela de concorrência em nome sumido da tela. |
| Varrer as cadeias já profundas do banco | **não** | Banco pré-lançamento (mesmo precedente de toda a mordida). A leitura já mostra a verdade; a próxima mesclagem de qualquer elo encurta de carona. |

O MediaWiki tem duas metades — prevenir saltos duplos e varrer os que escapam. Aqui a segunda metade
**já existe**: é o `reconcileSweep` (D13), que re-executa as consultas pós-commit exatamente para
pegar o retardatário. A classe nova entra nela pela tabela, sem mecanismo novo.

### A6 — A trava do Atendimento e a validação de voluntário passam a atravessar a cadeia

Dois pontos, duas formas diferentes do resolvedor — e a diferença é deliberada:

- **Gate da trava** (`UpdateAgendamento`): compara `pr.PessoaID` com o **id canônico** do voluntário
  efetivo, resolvido no bloco de leituras com `ResolveChainSoft`. Soft, não hard: um voluntário
  efetivo cuja cadeia não resolve não pode transformar a edição num erro — cai no comportamento de
  hoje (ninguém é titular por aquele id), que é o mesmo de um campo vazio.
- **`nomeVoluntarioTx`** — o join que monta o **nome dentro da mensagem de 403** *(R1-B3)*. Migra
  junto, e não é detalhe: sem ele, o conserto do F2 deixa a mensagem "atendimento travado — apenas X
  pode editá-lo" continuando a nomear o **registro absorvido**. Seria o mesmo defeito que a auditoria
  descreveu, sobrevivendo dentro do próprio conserto dele.
- **`resolveVoluntario` — precisa ser DIVIDIDO em dois, não alterado** *(R2-B1, R2-B2)*. O plano
  original dizia "`resolveVoluntario` passa a resolver a cadeia", e isso estava errado por duas
  razões independentes, ambas verificadas no código:

  1. **A função é compartilhada com `CreateAgendamento`** (`service.go:500,506` na criação;
     `:872,880` na edição). Afrouxá-la faria a **criação** passar a aceitar voluntário mesclado —
     revogando por efeito colateral a assimetria criação-rejeita / edição-resolve que o `Analyst.md`
     declarou **intacta** e que A5b protege para `CreateReserva`. O plano teria destruído, num
     módulo, a decisão que ele próprio protege no módulo vizinho.
  2. **A assinatura é `(string, error)` — devolve só o nome, nunca o id.** Mesmo resolvendo a cadeia
     internamente, as linhas de atribuição só tocam `...VolunteerName`, e `agendamentoData` grava o
     `...VolunteerPessoaID` **como veio do payload**. O blocker F2 renasceria dentro do próprio
     conserto dele: validaria na canônica e persistiria o id morto. É a mesma família do R1-B3, e a
     segunda vez que este plano quase consertou F2 pela metade.

  **Desenho corrigido — duas funções com política explícita no nome**, o mesmo idioma que o
  repositório já usa para separar o resolvedor hard do soft:

  | Função | Chamada por | Tombstone | Devolve |
  |---|---|---|---|
  | `resolveVoluntarioCriacao` | `CreateAgendamento` | **rejeita** com o `400` de hoje (D16 intacto) | nome |
  | `resolveVoluntarioEdicao` | `UpdateAgendamento`, só no campo tocado pelo patch | **resolve** para a canônica | **id canônico + nome** |

  O id canônico devolvido pela variante de edição é atribuído de volta a
  `ag.PlannedVolunteerPessoaID` / `ag.ActualVolunteerPessoaID` **antes** de `agendamentoData` — é
  isso, e não a validação, que faz o campo parar de guardar um registro morto. **Ordem obrigatória:**
  validação (esta) resolve o campo **tocado pelo patch**; a cura (A4) resolve os campos **não
  tocados**. Os dois nunca disputam o mesmo campo.

  Nas duas variantes, `roles.atendimento == "atendente"` continua sendo validado — na canônica, na de
  edição. A recusa `400 "voluntário inválido — selecione uma pessoa com papel de atendente"` continua
  alcançável (R5). `ErrCadeiaCorrompida` mapeia para **500 "cadeia de mesclagem corrompida"**, mesmo
  mapeamento que `resolveVinculoChain` já usa nos dois módulos — não inventar um terceiro.

  **Efeito sobre F9, com precisão:** o achado era a contradição **dentro** do `UpdateAgendamento`
  (o vínculo do atendido absorve, o voluntário rejeita). Ela desaparece — na edição, os dois
  absorvem. O que permanece é a assimetria **entre criação e edição**, que agora vale igual para os
  três campos e é a decisão viva de AD-045/AD-046. F9 fecha por uniformização, não por eliminação de
  toda assimetria; o comentário cruzado que ele pedia passa a ser entre as duas funções irmãs.

A ordem posicional que a P10 fixou (o bloco de resolução de vínculo vem **abaixo** do gate de trava,
para que um agendamento travado devolva 403 e não 400) permanece — a resolução do voluntário para o
gate entra no bloco de **leituras**, acima de tudo, e não altera essa ordem.

### A7 — F4: portar o bloco irmão, não inventar um novo

`VinculoPessoaControl.svelte` passa a distinguir três estados em vez de dois, usando o
`redirectedFrom` que `GET /pessoas/{id}` já devolve desde a P9: resolvida (correção inline
disponível), **mesclada** (correção indisponível, só "Trocar"), não encontrada (comportamento atual).
É o mesmo bloco que `agendamentos/+page.svelte` já tem escrito e testado — portar, não reescrever.
O comentário do componente que afirma o contrário ("`api.getPessoa` atravessa a cadeia … então nome
obsoleto de tombstone não existe aqui") é substituído pela verdade: a **leitura** atravessa, a
**escrita** (`PATCH /pessoas/{id}`) não, por decisão viva (AD-043/D2) — e é por isso que o estado
existe.

### A8 — F6 fica como está, com o limite escrito e **fixado por teste**

Decisão da dona (2026-08-19): o aviso de reserva duplicada no evento é *soft* e dispensável por
`force`; não vale pagar N leituras no caminho mais quente do balcão para canonizar o `pessoaId` de
cada reserva já existente. Entrega desta mordida para F6: **comentário no ponto da checagem**
declarando a janela (uma reserva ainda não curada escapa do aviso) e **um teste que fixa esse
comportamento como aceito** — para que um leitor futuro não o "conserte" pagando as leituras. A cura
(A4) fecha a janela com o uso.

### A9 — F7/F8: contrato do cliente para de documentar o que não existe

🔴 **A premissa do achado F7 é falsa, e o plano original a herdou.** *(R1-B5)* A auditoria afirma que
"a UI não tem mais como produzir `atual === ''`", logo o ramo seria inalcançável. Verificação no
código: **o estado é alcançável e existe de propósito.** O `PessoaPicker` **zera** `pessoaId` quando a
operadora digita em vez de selecionar — comportamento deliberado desde a P10 (Q6), e é exatamente por
isso que `atendimento/agendamentos/+page.svelte` carrega um guard explícito
(`if (editPessoaId === "")` → "Selecione uma pessoa para o agendamento antes de salvar."). Um guard
não é escrito contra um estado inalcançável.

Pior: **as duas superfícies do Almoço não têm esse guard.** A página de edição de reserva e a linha
expandida do Caixa chamam `patchPessoaId` direto. Hoje isso produz `null` → `400 "pessoa é
obrigatória"` — feio, mas **explícito e correto**.

Consequência para o desenho: apagar o ramo é a mudança de maior risco de toda a mordida, porque a
"simplificação" natural (tratar vazio como ausente → `undefined`) transforma um **erro explícito** num
**no-op silencioso que preserva o vínculo antigo** — a operadora digita um nome, aperta salvar, vê
"Reserva atualizada." e o vínculo não mudou. Seria um defeito novo, pior que o nit que fecha.

**Decisão revista:**

1. **`patchPessoaId` mantém o comportamento e o tipo.** O que estava errado é o **doc-comment**, que
   chama o ramo de "desvincula: pedido explícito" — isso deixou de ser verdade na P11. Reescrever
   para o que ele de fato é: *o valor que o servidor rejeita com mensagem clara, mantido de propósito
   para que digitar sem selecionar falhe alto em vez de virar no-op.* Isso é o achado F7 de verdade
   (doc-comment contradizendo a AD vigente), sem o dano.
2. **`api.ts` não é tocado.** Os dois payloads tipam `pessoaId?: string | null` com doc-comments que
   explicam que o `| null` espelha **o que o wire aceita**, não o que o cliente deve produzir, e que
   removê-lo derrubaria `npm run check`. Continuam corretos.
3. **Escopo acrescentado, pequeno e justificado — confirmado pela dona em 2026-08-19** (as **duas**
   camadas ficam: guard na UI *e* o `400` do servidor): portar o guard de vazio do agendamento para as
   duas superfícies do Almoço, para que as três se comportem igual. É defesa em profundidade sobre um
   campo obrigatório e é coerente com o próprio F4 desta mordida — cujo objetivo declarado é a
   operadora nunca receber erro cru de servidor por um estado que a UI podia ter tratado.

O estado "Sem vínculo" do componente **fica** (dado anterior à obrigatoriedade ainda renderiza), mas
ganha a nota de alcance que hoje falta (F8).

### A10 — Documentação: consertar as quatro afirmações que a auditoria pegou mentindo

Não é acessório — quatro dos dez achados **são** documentação errada, e o único lugar do repositório
que descrevia a verdade era um comentário de frontend. Alvos: os quatro comentários de join que
chamam tombstone de documento inexistente; o item 2 da AD-046; a regra do Almoço que promete que
corrigir o catálogo alcança a reserva; as regras que enumeram as classes cobertas pela mesclagem;
**e a afirmação de profundidade 1 "por invariante"** *(F10)*, que aparece em dois lugares — o
doc-comment do `MaxMergeHops` e o D11 da P4. Este é o alvo mais instrutivo do conjunto: as outras
quatro afirmam um comportamento que o código nunca teve; esta afirma um invariante que o código
nunca **manteve** — e a mordida a conserta pelos dois lados, escrevendo o mecanismo (A5c) *e*
corrigindo a frase para dizer *converge* em vez de *é*.

## Contrato de API

**Nenhuma rota nova, nenhuma rota removida, nenhum gate alterado.** Esta mordida muda o *conteúdo* de
respostas existentes e um único *shape* de resposta (aditivo).

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|---|---|---|---|---|---|
| — | *(nenhuma rota nova)* | — | — | — | — |

### Mudanças de conteúdo em respostas existentes (shape inalterado)

| Rota | O que muda |
|---|---|
| `GET/POST/PATCH /almoco/eventos/{id}/reservas…` (listagem, criação, edição, os 5 caminhos de pagamento/check-in, cancelamento) | `name`/`contact` passam a vir da `Pessoa` **canônica**. Vínculo órfão deixa de produzir `500` e passa a produzir o placeholder. `pessoaId` continua sendo o persistido — e pode ter sido **curado** pela própria requisição. |
| `GET/POST/PATCH /atendimento/agendamentos…` | `name`/`phone`, `plannedVolunteerName`, `actualVolunteerName` passam a vir das `Pessoa`s canônicas. `locked` inalterado; **quem** pode editar um travado passa a ser avaliado pela `Pessoa` canônica. |
| `PATCH /atendimento/agendamentos/{id}` com voluntário tombstoneado | Antes: `400 "voluntário inválido — selecione uma pessoa com papel de atendente"`. Agora: resolve para a canônica e valida o papel **nela** — `200` se a canônica é atendente, o mesmo `400` se não é. |
| `PATCH /atendimento/agendamentos/{id}` num agendamento travado, ator = voluntário efetivo cuja `Pessoa` foi absorvida | Antes: `403 "atendimento travado — apenas X pode editá-lo"`. Agora: `200`. **É o conserto do blocker F2.** |
| `GET /membros`, `GET /membros/{id}`, `POST /membros/{id}/renovacoes` | `name`/`phone`/`nicknames` passam a vir da `Pessoa` canônica. A frase de auditoria da renovação deixa de gravar o nome do registro absorvido. |

### Mudança de shape (aditiva, compatível)

`Referencias` — o mesmo objeto serve os três papéis (`MergePreview.referencias`,
`MergeResult.reapontadas`, `MergeResult.residuo`) em `GET /pessoas/merge/preview` e
`POST /pessoas/merge`:

```
{ reservas, agendamentos, membros, logins }
  → { reservas, agendamentos, membros, logins,
      voluntariosPrevistos, voluntariosEfetivos,   // F2
      mesclagensAnteriores }                        // F10
```

Campos **acrescentados**; nenhum renomeado ou removido. Cliente antigo continua lendo o que lia.

*(F10)* `mesclagensAnteriores` conta os registros que a duplicata já havia absorvido e que passam a
apontar para o alvo. Numa mesclagem de duas pessoas que nunca absorveram ninguém — o caso normal —
ele vale `0` nas três exibições, e o painel não mostra a linha (mesmo padrão condicional de
`membros`/`logins`).

### Nota de contrato — o que deliberadamente **não** muda

- `PATCH /pessoas/{id}` continua respondendo `409` para um id tombstoneado (AD-043/D2). F4 faz a UI
  parar de mostrar esse `409` cru; não o remove.
- `pessoaId` nas respostas de reserva/agendamento/membro continua sendo **o persistido**, nunca o
  canônico resolvido. Divergir criaria uma terceira verdade, e o Caixa lê o documento cru pelo
  `onSnapshot` de qualquer forma.
- Nenhuma mensagem de erro em pt-BR muda de texto. O `409` de duplicidade
  (`MsgPessoaDuplicadaNoEvento`) continua ancorado dos dois lados (Go + Vitest).

## Modelo de dados Firestore

**Sem mudança de schema.** Nenhuma coleção nova, nenhum campo novo, nenhum campo removido.

O que muda é **quem escreve campos que já existem**:

| Coleção | Campo | Mudança |
|---|---|---|
| `almoco/…/reservas` | `pessoaId` (string) | Passa a poder ser reescrito para o id canônico pelos 5 caminhos de pagamento/check-in e pelo ramo sem `pessoaId` do PATCH (cura, A4). O campo, o tipo e o significado são os mesmos. |
| `agendamentos` | `pessoaId`, `plannedVolunteerPessoaId`, `actualVolunteerPessoaId` (string) | Os dois de voluntário passam a ser reescritos pela **mesclagem** e pela cura; o de atendido já era. |
| `membros` | `pessoaId` (string) | Passa a poder ser curado em `RegistrarRenovacao`. |
| `pessoas` | `mergedInto` (string) | *(F10)* Passa a poder ser **reescrito pela mesclagem** num tombstone que já existia, quando a `Pessoa` para a qual ele aponta é ela própria absorvida (A5c). O tombstone continua **nascendo** como nasce hoje (preserva `name`/`phone`, zera `roles`/`uids`); o que muda é que ele deixa de ser imutável depois de nascer. `mergedAt` **não** é reescrito — é a data da absorção dele, não da mesclagem que o re-aponta. |
| `audit` | `action` (string) | Ganha um sufixo quando a operação curou um vínculo. Shape do documento inalterado. |

### Índices secundários

**Três consultas novas** na mesclagem e na varredura de reconciliação:

```
agendamentos where plannedVolunteerPessoaId == <id>     // F2
agendamentos where actualVolunteerPessoaId  == <id>     // F2
pessoas      where mergedInto               == <id>     // F10
```

As três são de igualdade em **campo único** — o Firestore serve com índice de campo único
automático. **Não requerem entrada em `firestore.indexes.json`**, pelo mesmo motivo que
`agendamentos where pessoaId == <id>` (já em produção desde a P4) não requer. Passo de verificação
declarado nas tasks: rodar as três consultas contra o emulador e confirmar que não pedem índice
composto.

*(F10)* Ponto verificado no desenho e que vale registrar, porque é a única forma de o automático
**não** valer: o `fieldOverrides` do arquivo tem uma única entrada, para `reservas.pessoaId`, e ela
**acrescenta** escopo de collection group — não desabilita indexação de nada. Não existe nenhum
override sobre `pessoas`, então o índice de campo único de `mergedInto` existe por padrão.

### `firestore.rules`

**Sem mudança.** Nenhuma coleção nova é lida pelo SPA, e nenhum predicado existente depende dos
campos tocados. O SPA continua com `onSnapshot` apenas em `users/{uid}` e nas coleções do Almoço já
liberadas — e continua sem escrever direto.

⚠️ **Armadilha adjacente, verificada e descartada:** os três predicados irmãos do Almoço saltam
`users → pessoas` (P5, AD-031 — regras não cascateiam). Eles leem `uids`, não `mergedInto`, e a cura
não toca `uids`. O realtime do Caixa e da Cozinha não é afetado.

### Migração de dado

**Nenhuma.** Banco pré-lançamento, sem dado legado a preservar (decisão registrada no `Analyst.md`
§Excluído; mesmo precedente das P2/P7/P11). A leitura mostra a verdade desde o primeiro deploy; a
cura converge com o uso. Nenhum script, nenhuma varredura, nenhum runbook novo.

### Rollback

*(R1-W5)* Brownfield exige ordem de revert declarada. Esta mordida é **revertível por código puro** —
propriedade que vale a pena preservar de propósito, e que a decisão "nenhuma migração" é o que
garante:

1. **Reverter o código.** Nada mais é necessário para o comportamento voltar ao de hoje.
2. **Não desfazer a cura.** Os `pessoaId` já curados apontam para a `Pessoa` **canônica** — que é o
   estado que o merge sempre quis produzir e que o código antigo também sabe ler. Um vínculo curado
   é indistinguível de um vínculo que nunca precisou de cura; não há "dado novo" a limpar.
3. **Os campos de voluntário re-apontados pela mesclagem também ficam.** Mesmo argumento: apontam
   para o registro vivo, que é o que o código antigo lê sem saber que foi re-apontado.
4. **Os tombstones re-apontados pelo F10 também ficam** *(F10)*. Mesmo argumento, e é o caso mais
   forte dos três: um tombstone apontando direto para o registro vivo é **exatamente** o estado que
   o `ResolveChain` de hoje já sabe ler, e é o estado que a P4/D11 afirmava produzir. Reverter o
   código deixa uma cadeia mais curta do que o código antigo esperava — nunca mais longa.
5. **Único resíduo observável:** frases de auditoria com o sufixo da cura, e as frases de mesclagem
   que enumeram as classes novas. São registros históricos, por definição imutáveis, e não têm
   caminho de leitura que quebre.

Ou seja: **rollback é `git revert`**, sem passo de dado. Se algum passo da implementação introduzir
escrita que não satisfaça essa propriedade, isso é divergência de spec e precisa ser registrado.

## Smoke end-to-end (Playwright)

**Aplica? Sim** — dois dos dez achados são estados que só existem no browser (F4: a correção inline
morrendo num `409` cru; F5: o nome no Caixa dependendo de qual resolução chegou primeiro), e nenhum
deles é observável por `check`/`lint`/`build`/Vitest (L-001).

**Escopo deliberadamente estreito.** O e2e cobre **F4 e F5**, e só. O blocker **F2 não vai para o
e2e**: ele é uma decisão de autorização do backend (`403` vs `200`), provada com precisão por teste
de integração contra o emulador, e levá-lo ao browser exigiria um papel semeado novo cuja `Pessoa`
fosse tombstoneada — estado permanente numa suíte que roda com `retries: 0` sobre uma sessão de
emulador compartilhada (o mesmo motivo pelo qual `sessao-viva` e `vinculo-b` são exclusivos dos seus
arquivos). Custo alto, sinal já obtido de forma mais barata e mais exata.

*(F10)* **O F10 também fica fora do e2e**, pelo mesmo critério e com uma razão a mais: ele não tem
estado observável no browser — o que ele muda é o valor de um campo em `pessoas` e uma linha a mais
no painel de mesclagem. A linha do painel é coberta por Vitest; o re-apontamento, por integração sob
emulador (Passo 20b). Levá-lo ao browser exigiria encadear **duas** mesclagens pela UI numa suíte com
`retries: 0` — e mesclagem é irreversível, então a segunda execução do arquivo encontraria um estado
diferente da primeira.

### Matriz de acesso por role

Nenhuma rota nova e nenhum guard novo — a matriz vigente permanece válida e **não é reescrita**. As
rotas tocadas (`/almoco/caixa`, `/almoco/eventos/[id]/reservas/[reservaId]`, `/membros/pessoas`) já
têm a sua matriz em `caixa*.test.ts`, `vinculo-editavel.test.ts` e `catalogo-pessoas-alcance.test.ts`.

| Rota | Cobertura de guard |
|---|---|
| `/almoco/caixa` | já coberta — `caixa.test.ts` |
| `/almoco/eventos/[id]/reservas/[reservaId]` | já coberta — `vinculo-editavel.test.ts` |
| `/membros/pessoas` | já coberta — `catalogo-pessoas-alcance.test.ts` |

### Happy-paths críticos (arquivo novo)

Arquivo: `frontend/e2e/catalogo-pessoas-consistencia.test.ts`.

1. **F5 — nome canônico no Caixa, sem corrida.** Semear `Pessoa` A e `Pessoa` B com nomes
   distinguíveis; criar uma reserva vinculada a A no evento do dia; mesclar A em B (A vira
   tombstone); abrir `/almoco/caixa`. **Asserção:** a linha mostra o nome de **B**, e o nome de A não
   aparece em lugar nenhum da tabela. Recarregar e reasserir — é a recarga que hoje pode trocar o
   nome exibido, porque muda quem chega primeiro entre a semeadura da listagem e a resolução por id.
2. **F4 — vínculo mesclado não morre em erro cru.** Na mesma reserva, abrir a superfície de edição do
   vínculo. **Asserção:** aparece a marca de pessoa mesclada, o botão de salvar correção está
   indisponível, e "Trocar" continua disponível. Asserção negativa que dá o sinal real: a mensagem
   crua do conflito de servidor **não** aparece.

### Seeds

**Reusa seed existente.** Papéis usados: `almoco` (Caixa e edição de reserva) e `gestao` (mesclagem)
— ambos já em `frontend/e2e/users.ts`. As duas `Pessoa`s mescladas são **fixtures criadas pelo
próprio teste**, nunca a `Pessoa` de um login semeado: nenhum papel é tombstoneado, nenhum estado
compartilhado da suíte é mutado permanentemente. Por isso o arquivo **não** entra na lista de
`testing.md` §7 (arquivos que deixam estado permanente no run).

**Mecânica, que o plano original deixou implícita e não é óbvia** *(R2-W6)*:

- **Criar as duas `Pessoa`s pela API, nunca por REST cru no emulador.** Escrever direto em `pessoas`
  pelo REST pula a canonização de `nameFold`/`phoneKey` que o backend faz — a `Pessoa` nasceria
  inconsistente e a busca do `PessoaPicker` não a acharia.
- **A mesclagem acontece pela UI do painel de mesclagem** (`/membros/pessoas`), como a operadora
  faria — não por REST. É também o que garante que o `Referencias` novo é exercitado de verdade.
- **`authedPage` fixa um papel por teste** (`test.use({ role })`). Os dois happy-paths precisam de
  papéis diferentes (`gestao` para mesclar, `almoco` para o Caixa), então são **dois testes no mesmo
  arquivo, em ordem**, com o primeiro deixando o estado que o segundo observa — e não um único teste
  trocando de sessão no meio.

**Idempotência** pelo padrão de `testing.md` §7: limpar as `Pessoa`s de fixture e as reservas do
evento via REST com `Authorization: Bearer owner` antes de semear (limpar por REST é seguro; **criar**
é que não é). A mesclagem é irreversível, então o teste **cria as duas `Pessoa`s a cada execução**
com nomes marcados por sufixo do arquivo, em vez de reaproveitar registros de uma execução anterior —
reaproveitar significaria mesclar um tombstone na segunda execução.

⚠️ **Sensível a relógio, não usar snackbar como âncora.** A asserção de F4 é sobre o estado
persistente do bloco de vínculo (marca de mesclada, botão indisponível), nunca sobre um aviso
transitório — o snackbar tem auto-close de 5s e já causou falha em CI por margem de tempo.

## Arquivos a criar

| Arquivo | Propósito |
|---|---|
| `backend/internal/pessoas/chain_soft_test.go` | Testes de unidade dos dois resolvedores de leitura (A1): degradação em não-encontrada e em cadeia estourada, propagação de erro de infraestrutura, id vazio, cadeia de 1 e de 2+ saltos, lote com mistura de vivos e tombstones, número de rodadas do lote. Sem emulador — `get`/`getAll` são funções injetadas. |
| `backend/internal/almoco/reserva_cadeia_integration_test.go` | Integração do `almoco` (F1/F3/F5): identidade canônica na listagem e nos 7 caminhos quentes; `Pessoa` apagada não devolve mais `500` em pagamento/check-in/estorno/cancelamento; cura verificada relendo o documento; sufixo de audit presente com cura e ausente sem cura. |
| `backend/internal/atendimento/voluntario_cadeia_integration_test.go` | Integração do blocker F2: atendente mesclada continua titular da trava (`200`, não `403`); reenviar o voluntário já gravado deixa de ser `400`; recusa preservada quando a canônica não é atendente; cura dos dois campos verificada relendo o documento. |
| `backend/internal/pessoasmerge/voluntarios_integration_test.go` | Integração da extensão da mesclagem (F2): os dois campos de voluntário re-apontados; contagem no preview, em `reapontadas` e em `residuo`; documento que cai em duas classes conta 1 em cada classe mas consome **1** escrita; varredura de reconciliação cobrindo as classes novas. |
| `backend/internal/pessoasmerge/cadeia_rasa_integration_test.go` | *(F10)* Integração da A5c: mesclar uma `Pessoa` que já absorveu outras reaponta os tombstones dela; `mergedAt` de cada um **preservado**; `ResolveChain` volta a resolver em **1 salto**; contagem de `mesclagensAnteriores` nas três exibições; tombstone retardatário pego pela varredura; a consulta **não** devolve nem o alvo nem a duplicata. Arquivo próprio, e não dentro do de voluntários, porque a classe é da coleção `pessoas` e os cenários de semeadura são de mesclagem encadeada — misturar as duas famílias num arquivo torna a falha mais difícil de ler. |
| `frontend/e2e/catalogo-pessoas-consistencia.test.ts` | Smoke de F5 (nome canônico no Caixa, estável entre recargas) e F4 (vínculo mesclado sem erro cru), conforme §Smoke. |

**Nenhum arquivo de produção novo.** Os dois resolvedores nascem ao lado do `ResolveChain` existente,
no arquivo que já é dono da cadeia — criar um arquivo novo para eles seria o primeiro passo para a
terceira semântica que A1 existe para impedir.

## Arquivos a modificar

### Backend — núcleo da cadeia

| Arquivo | Mudança |
|---|---|
| `backend/internal/pessoas/service.go` | **A1.** `ResolveChainSoft` e `ResolveChainBatch` ao lado do `ResolveChain`, compartilhando o laço de saltos e o teto `MaxMergeHops`. Doc-comment declarando a diferença de contrato (recusa vs. degrada) e por que existem duas. **Mais o doc-comment do `MaxMergeHops`** *(F10)*: hoje afirma "o invariante de profundidade é 1 (`mergedInto` sempre aponta para registro vivo — P4/D11)", afirmação que nenhuma linha de código sustentava. Passa a declarar que a profundidade **converge** para 1 (A5c reaponta os tombstones de entrada) e que o teto continua existindo por causa da janela de convergência, das cadeias pré-existentes e de dado corrompido. |

### Backend — `almoco` (F1, F3, F5, F6, cura)

| Arquivo | Mudança |
|---|---|
| `backend/internal/almoco/reserva_service.go` | **7 sites de join** (`RegisterPayment`, `RevokePayment`, `EditPayment`, `SetCheckin`, `UnsetCheckin`, `DeleteReserva`, ramo no-op de `UpdateReserva`) migram para `ResolveChainSoft`; **5 deles ganham a cura** antes do `tx.Set` já existente, mais o ramo no-op do PATCH. `ListReservas` migra para `ResolveChainBatch`. Comentário de `pessoaIdentity` corrigido (para de chamar tombstone de documento inexistente). Comentário do `409` de duplicidade declarando a janela aceita (**A8**). Sufixo de audit da cura nos caminhos que curam. |

### Backend — `atendimento` (F1, F2, F9, cura)

| Arquivo | Mudança |
|---|---|
| `backend/internal/atendimento/service.go` | Joins migram para `ResolveChainSoft`; `ListAgendamentos` para `ResolveChainBatch` (os três ids por documento no mesmo conjunto). **Gate da trava** compara com o id canônico do voluntário efetivo (**A6**). **`resolveVoluntario`** passa a resolver a cadeia e validar o papel na canônica — some a política de rejeição e com ela **F9** inteiro. Cura do atendido (ramo sem `pessoaId`) e dos dois voluntários. Comentário de `pessoaIdentity` corrigido; comentário da assimetria de tombstone **removido** (a assimetria deixou de existir). |
| `backend/internal/atendimento/types.go` | Doc-comment dos dois campos de voluntário: passam a declarar que são re-apontados pela mesclagem e curados na escrita. |

### Backend — `membros` (F1, cura)

| Arquivo | Mudança |
|---|---|
| `backend/internal/membros/service.go` | **Cinco** joins de leitura migram *(R2-W4 — o plano original citava três e deixaria F1 vivo em `membros`)*: `ListMembros` → `ResolveChainBatch`; `GetMembro`, `RegistrarRenovacao`, **`UpdateMembro`** e **`DeleteMembro`** → `ResolveChainSoft`. Os dois últimos usam a identidade só para a frase de auditoria — que hoje grava o nome do registro absorvido, exatamente o defeito que o R1-B3 pegou em `nomeVoluntarioTx`. `CreateMembro` **não** migra (rejeita tombstone, A5b). Cura só em `RegistrarRenovacao` (dentro da tx); `UpdateMembro`/`DeleteMembro` migram a leitura mas **não** curam — comentário declarando por quê (batch, leitura não-transacional). Comentário de `pessoaInfoFromSnap` corrigido. |

### Backend — `pessoasmerge` (F2)

| Arquivo | Mudança |
|---|---|
| `backend/internal/pessoasmerge/types.go` | `Referencias` ganha `voluntariosPrevistos`, `voluntariosEfetivos` e `mesclagensAnteriores` *(F10)*. |
| `backend/internal/pessoasmerge/service.go` | **A5 + A5c.** As classes de referência viram tabela, percorrida nos quatro lugares (contagem do preview, re-apontamento da transação principal, rodada de reconciliação, medição de resíduo). Escritas **deduplicadas por referência de documento** e combinadas. Frase de auditoria da rodada passa a enumerar a partir da tabela. **Três entradas novas**: os dois voluntários (F2) e o `mergedInto` de `pessoas` (F10), esta última com o comentário da não-colisão com os dois `tx.Set` de `pessoas` que a transação já faz, e com `mergedAt` deliberadamente fora do conjunto de campos escritos. |
| `backend/internal/pessoasmerge/merge.go` | `contarOperacoes`/`contarOperacoesRodada` passam a contar **documentos distintos**, com o comentário explicando por que divergem de `Referencias` (que conta por classe). |

### Frontend (F4, F5, F7, F8)

| Arquivo | Mudança |
|---|---|
| `frontend/src/lib/components/pessoas/VinculoPessoaControl.svelte` | **A7.** Terceiro estado (vínculo mesclado) via `redirectedFrom`; correção inline indisponível nele, "Trocar" preservada. Comentário do componente corrigido — hoje afirma o oposto do que o módulo irmão afirma. Nota de alcance no estado "Sem vínculo" (**F8**). |
| `frontend/src/lib/vinculo.ts` | **A9.** Apenas o **doc-comment** — o ramo é alcançável e fica (R1-B5). `api.ts` **não** é tocado. |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/+page.svelte` | Guard de `pessoaId === ""` antes do envio (A9 item 3), espelhando o do agendamento. |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | Mesmo guard, na linha expandida de edição. |
| `frontend/src/lib/types.ts` | `Referencias` ganha os **três** campos novos *(F10 acrescenta `mesclagensAnteriores`)*. |
| `frontend/src/lib/components/pessoas/MergePessoasPanel.svelte` | As **três** classes novas nas três exibições (a re-apontar, re-apontadas, resíduo). Rótulo do F10 em pt-BR sem a palavra "tombstone" — a operadora de `gestao` não é a audiência desse jargão. **Mais o gate do bloco de resíduo** *(R3-W4)*: `:406` é um OR de quatro termos, e resíduo composto só das classes novas não dispararia aviso nenhum. E a linha "Re-apontados" (`:399-401`) já omite `logins` hoje — consertar de carona. |

### Testes existentes a ajustar

| Arquivo | Mudança |
|---|---|
| `frontend/src/lib/components/pessoas/VinculoPessoaControl.test.ts` | Casos do terceiro estado. |
| `frontend/src/lib/vinculo.test.ts` | Remoção dos casos do ramo de desvínculo; caso que **fixa** a ausência de `null` no contrato. |
| `backend/internal/almoco/reserva_pessoa_obrigatoria_integration_test.go` | O teste de `Pessoa` apagada deixa de exercitar só a listagem (era o único caminho que já funcionava). |
| `backend/internal/pessoasmerge/{merge,reconcile}_integration_test.go` | As comparações com `Referencias{}` passam a valer sobre mais campos — **conferir uma a uma**: elas continuam compilando enquanto mentem (§Riscos R3). |

### Documentação (A10)

| Arquivo | Mudança |
|---|---|
| `specs/STATE.md` | Item 2 da AD-046 corrigido (afirma um placeholder para tombstone que o código nunca teve); AD nova desta mordida; linha em *Mordidas concluídas*. **Mais a correção do D11 da P4** *(F10)*: a decisão que instituiu o `mergedInto` afirma "a profundidade é 1 por invariante" sem mecanismo que a sustentasse. Não reescrever a decisão arquivada — a AD nova registra que o invariante passou a ser **mantido** (A5c) e que ele é convergente, não instantâneo. |
| `docs/business-rules/almoco-fraterno/reservas.md` | `BR-ALM-RSV-027`: a promessa "corrigir o catálogo conserta a reserva" passa a valer para vínculo mesclado; cura do vínculo documentada; janela aceita do aviso de duplicidade. |
| `docs/business-rules/atendimento-fraterno/agendamentos.md` | `BR-AF-AGD-021` (a mesclagem re-aponta "esse `pessoaId`" — escrita antes de os voluntários existirem) passa a cobrir os três campos; `BR-AF-AGD-013` registra que a titularidade da trava atravessa a cadeia. |
| `docs/business-rules/controle-de-acesso.md` | `BR-ACL-019`: a varredura deixa de cobrir "4 classes" — passa a **sete** (F2 acrescenta duas, F10 acrescenta uma). E a regra passa a declarar que a mesclagem mantém a cadeia rasa, com a palavra *converge* em vez de *garante* *(F10)*. **Mais o parágrafo seguinte** *(R3-W5)*: o vínculo de segundo login (P5/D4) entra pelo **mesmo** `pessoasmerge.Merge` e herda o re-apontamento de tombstones e a soma no teto — mesmo idioma da herança de consolidação de `Membro` que o parágrafo já usa. |
| `docs/business-rules/membros.md` | *(R2-N3)* A identidade do `Membro` passa a vir da `Pessoa` canônica, e a frase de auditoria de renovação/edição/remoção deixa de gravar o nome de um registro absorvido. |
| `specs/ROADMAP.md` | A afirmação de que a trilha do Catálogo fechou todas as mordidas da auditoria de 2026-08-04 continua verdadeira; acrescentar esta mordida como saída da auditoria de **2026-08-19**, e registrar que a #9+P3 espera por ela. |

## Dependências entre passos

**O Passo 1 é a raiz de tudo no backend.** Nenhum dos quatro blocos de módulo compila sem os
resolvedores existirem.

- Passo 2 (unit dos resolvedores) depende do Passo 1 — e deve rodar **antes** dos blocos de módulo:
  é a rede que pega um resolvedor errado enquanto o erro ainda é barato.
- Passos 3–6 (`almoco`), 7–11 (`atendimento`), 12–13 (`membros`) dependem do Passo 1.
- Passos 14–16 (`pessoasmerge`) **não** dependem do Passo 1 — a extensão do merge é ortogonal à
  cadeia de leitura. Podem começar a qualquer momento.
- Passo 17 (verificação de índice) depende do Passo 15 — as consultas precisam existir para serem
  rodadas contra o emulador.
- Passo 18 depende de 3–6; Passo 19 depende de 7–11; Passos 20 e **20b** dependem de 14–16.
- Passo 20b (integração do F10) **não** depende do Passo 1, de propósito: a asserção de "a cadeia
  voltou a ter 1 salto" é feita **relendo o campo `mergedInto` do tombstone**, não chamando um
  resolvedor. Assim a trilha D inteira continua independente do núcleo da cadeia, e o teste falha
  pelo motivo certo — se ele passasse por `ResolveChain`, um bug no re-apontamento e um bug no
  resolvedor produziriam a mesma falha.
- Passo 21 (ajuste do teste de `Pessoa` apagada) depende de 3–5.
- Passo 22 (auditoria das comparações com `Referencias{}`) depende do Passo 14 — só faz sentido
  depois de o struct ter campos novos.
- Passos 24–25 (frontend do merge) dependem do Passo 14 — o tipo do cliente espelha o do servidor.
- Passos 26–27 (frontend do vínculo) **não** dependem de backend nenhum: `redirectedFrom` já existe
  desde a P9, e `patchPessoaId` é lógica pura do cliente.
- Passos 28–29 dependem de 26–27.
- Passo 30 (e2e) depende de 26 (F4 no browser) **e** de 3–5 (F1/F5 vindos do backend). É o último
  passo de código.
- Passos 31–35 (documentação) por último, quando o comportamento real já está fixado por teste —
  documentar antes é como a AD-046 passou a afirmar um placeholder que nunca existiu.

## Paralelização

Depois do Passo 1, os quatro blocos de backend são **independentes entre si** e podem rodar
concorrentes. Dentro de cada bloco, os passos são estritamente sequenciais por **lock de arquivo**.

| Trilha | Passos | Arquivo travado |
|---|---|---|
| A — `almoco` | 3 → 4 → 5 → 6 | `almoco/reserva_service.go` |
| B — `atendimento` | 7 → 8 → 9 → 10 → 11 | `atendimento/service.go` (11 é `types.go`, sai do lock) |
| C — `membros` | 12 → 13 | `membros/service.go` |
| D — `pessoasmerge` | 14 → 15 → 16 → 17 | `pessoasmerge/{types,service,merge}.go` |
| E — frontend do vínculo | 26 → 27 → 28 → 29 | arquivos disjuntos dos de A–D |

⚠️ **Locks reais, não teóricos:**

- Passos 3, 4, 5 e 6 mexem todos em `reserva_service.go` — e os Passos 3 e 5 mexem nas **mesmas
  linhas** (o Passo 5 acrescenta a cura exatamente onde o Passo 3 trocou a leitura). Nunca paralelos.
- Passos 7 a 10 mexem todos em `atendimento/service.go`, e 8 e 10 disputam o corpo do
  `UpdateAgendamento`. Nunca paralelos.
- Passo 15 (tabela de classes) reescreve os quatro lugares de `pessoasmerge/service.go`; o Passo 16
  encosta em `merge.go` mas **lê** as decisões do 15. Sequenciais.
- A trilha E é a única que pode rodar do começo ao fim sem esperar o Passo 1.

## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar.

### R1 — `ResolveChainBatch` virando N+1 sem nada ficar vermelho

A implementação errada (um `ResolveChainSoft` por id, em laço) **passa em todos os testes de
comportamento** — devolve exatamente os mesmos nomes. A regressão é só de custo, e custo não tem
asserção natural. Mitigação exigida: o teste de unidade do lote deve contar **rodadas de `getAll`**,
não só conferir o resultado. Um conjunto de 50 ids com 1 tombstone deve custar 2 rodadas, nunca 51.

### R2 — Cura escrevendo em cima de uma mesclagem concorrente

A cura lê a cadeia dentro da transação e escreve o canônico. Se uma mesclagem commita entre a leitura
e o commit, a transação falha e reexecuta — é o comportamento correto, e é **exatamente por isso** que
a leitura da cadeia tem de ser `tx.Get`, nunca `.Get(ctx)` solto dentro do bloco. A P10 já pisou
nessa mina (AD-045, item 2: "sem isso a corrida para de valer sem nada ficar vermelho"). Risco de
repetição alto, porque `ResolveChainSoft` recebe o `get` injetado e **aceita os dois** sem reclamar.

### R3 — Os testes que comparam `Referencias{}` continuam compilando enquanto mentem

`if residuo != (Referencias{})` passa a valer sobre **sete** campos em vez de quatro. Nenhum desses
testes quebra ao acrescentar campos — eles simplesmente param de cobrir o que achavam que cobriam
quando o valor esperado deixa de ser o zero. Passo 22 existe só para isso. É a mesma família da L-012
(o código que mede o invariante escapa da revisão que blinda o invariante).

### R4 — Contagem por classe vs. contagem por documento

`Referencias` conta por classe; `contarOperacoes` conta documentos distintos. Um agendamento cuja
`Pessoa` absorvida é atendida **e** voluntária efetiva conta 2 em `Referencias` e 1 em operações. Os
dois estão certos, e é quase irresistível "consertar" um deles. Precisa de comentário nos dois pontos
e de um teste que fixe a divergência com um caso concreto.

### R5 — `resolveVoluntario` afrouxando mais do que deveria

A mudança é: rejeitar tombstone → resolver e validar o papel **na canônica**. O erro fácil é resolver
e **parar de validar o papel**, o que abriria gravar como atendente alguém que não é. A recusa
`400 "voluntário inválido — selecione uma pessoa com papel de atendente"` tem de continuar
alcançável, com teste dedicado.

### R6 — O gate da trava afrouxando a trava

O gate passa a comparar ids canônicos. O erro fácil é fazer o soft-resolve devolver o id **pedido**
quando não resolve — nesse caso um `actualVolunteerPessoaId` órfão passaria a "bater" com um
`pr.PessoaID` órfão e destravaria o registro para quem não é dono. O contrato de A1 (`("", nil, nil)`
quando não resolve) tem de ser respeitado literalmente, e o teste precisa cobrir "voluntário efetivo
com cadeia irrecuperável" separadamente de "sem voluntário efetivo".

### R7 — Sufixo de audit vazando para operações que não curaram

O sufixo tem de aparecer **só** quando a cura aconteceu. Se ele virar incondicional, todo audit de
pagamento passa a afirmar uma mudança de vínculo que não houve — e nenhum teste existente de audit
pega, porque eles conferem o prefixo. Teste dedicado nos dois sentidos (com cura e sem).

### R8 — ~~Remover `null` de `patchPessoaId`~~ → **risco materializado e resolvido no Round 1**

Era: "confirmar que não existe um terceiro chamador antes de apagar o ramo". A verificação foi feita
e **o risco se materializou**: existem os três chamadores, o estado `""` é alcançável de propósito
(o `PessoaPicker` zera ao digitar — Q6), e apagar o ramo trocaria um erro explícito por um no-op
silencioso. O plano foi corrigido (A9 revisto, Passos 27/27b/29). **Fica como risco residual apenas
isto:** o Coder pode "simplificar" `patchPessoaId` por conta própria ao mexer no doc-comment. O
Passo 27 diz explicitamente para não tocar no comportamento, e o Passo 29 mantém os testes que o
fixam.

### R9 — Colisão de sequenciamento com a #9+P3 (herdado do `Analyst.md` §R1)

Resolvido pela dona: esta mordida vai primeiro. **A obrigação assumida em troca é a tabela do A5** —
se a implementação acabar hardcodando **sete** classes em vez de percorrer uma lista, a mordida
cumpriu o próprio escopo e quebrou a promessa feita à seguinte. Critério de aceite explícito:
acrescentar uma classe deve ser acrescentar **uma entrada**, sem tocar nos quatro lugares.

*(F10)* O F10 muda esse risco de duas formas, e as duas são boas: a #9+P3 vai encontrar **sete**
classes (não seis), e a promessa passa a ter **três** provas em vez de duas — a terceira entrada
(A5c) é de uma coleção diferente das outras, o que é o teste real de se a tabela é tabela ou só um
laço sobre duas coisas parecidas. Se acrescentar o F10 exigir mexer nos oito lugares, a tabela falhou
o próprio critério de aceite **dentro desta mordida**, e isso é sinal para consertá-la agora, não
para a #9+P3 descobrir depois.

### R10 — F10 lido como licença para simplificar a leitura *(F10, herdado do `Analyst.md` §R2b)*

O risco de maior consequência do F10, e o mais difícil de pegar em revisão: com a mesclagem mantendo
a cadeia rasa, a travessia de A1 **parece** redundante. Três formas concretas de o defeito entrar,
todas verdes em teste:

1. `ResolveChainSoft`/`ResolveChainBatch` "otimizados" para seguir no máximo um salto.
2. `MaxMergeHops` baixado para 1 ou 2, "já que a profundidade agora é 1".
3. Um join novo escrito direto com `tx.Get`, porque "o tombstone já aponta para o vivo".

Os três produzem o nome certo em praticamente todo caso e o placeholder num caso raro: mesclagens
concorrentes dentro da janela do `reconcileSweep`, ou uma cadeia profunda que já existia no banco
antes desta mordida (que **não** é varrida, por decisão). Sintoma raro, não reprodutível sob demanda,
e indistinguível de "a pessoa foi apagada". Mitigação: a declaração explícita em A1 e em A5c, mais o
caso de cadeia de 2+ saltos que o Passo 2 já cobre — ele é a única coisa que fica **vermelha** se
alguém encurtar o resolvedor.

### R11 — O re-apontamento do F10 colidindo com os `tx.Set` de `pessoas` da própria transação *(F10)*

A transação principal escreve `pessoas/{target}` e `pessoas/{duplicate}` com `tx.Set` de documento
inteiro. A classe nova escreve `pessoas/{x}` com `tx.Update`. Os conjuntos são disjuntos, e a prova
está em A5c — **mas o Round 3 mostrou que a justificativa que esta spec dava estava errada**
*(R3-W1)*, e a justificativa é o que vira comentário no código.

Errado: "os dois estão vivos no momento da leitura, porque D11 resolve pela cadeia". Vale só na
transação principal; `reconcileRound` e `medirResiduo` rodam pós-commit, com a duplicata **já
tombstoneada**. Certo: **nenhum documento aponta para si mesmo, e auto-mesclagem é rejeitada**
(`service.go:275`) — pós-commit a duplicata tem `mergedInto == resolvedTargetID ≠ duplicateID`, então
não casa com o próprio predicado, e o target é vivo.

O risco residual, agora nomeado com precisão: se a resolução prévia do D11 sair um dia, o cenário de
colisão **não** é "os dois deixariam de estar vivos" — é **alvo cru sendo um tombstone que aponta
para a duplicata**, que o D11 hoje converte em auto-mesclagem rejeitada. Por isso a não-colisão
precisa de **comentário no ponto da consulta nomeando esse cenário, e de teste dedicado** (Passo
20b). É a única armadilha do F10 que não é uniforme com as outras seis classes, justamente porque é
a única classe cuja coleção a transação já escreve por outro motivo.

**Corolário verificado, que a spec não tinha:** a consulta **pode legitimamente devolver o id de
entrada** que a operadora digitou (`duplicateId = A` com `A → B` resolve para `B`, e
`mergedInto == B` devolve `A`). Read-then-Update é legal; o que isso exige é caso de teste próprio e
atenção da dedup — ver A5c.

### Questões em aberto

**Nenhuma.** A única bifurcação da Fase 1 (F1: resolver na leitura vs. declarar a defasagem) foi
decidida pela dona em 2026-08-19 (opção (c)), e F6 foi confirmado como está no mesmo dia.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente — nenhum handler muda; toda a
      mudança é de service, e a cadeia continua com dono único em `pessoas` (D1/AD-042)
- [x] Contrato de API definido antes de qualquer código — nenhuma rota nova; uma mudança de shape,
      aditiva e compatível; mudanças de conteúdo tabeladas
- [x] Mudança de Firestore identificada — **nenhuma de schema**; três consultas de igualdade em campo
      único, servidas por índice automático, com passo de verificação declarado; um campo existente
      (`pessoas.mergedInto`) passa a ter um segundo escritor, declarado na tabela de modelo de dados
- [x] Auth + checagem de role antes de I/O incluídas no plano — nenhum gate muda; a única mudança de
      autorização é *quem* é o sujeito da trava (id canônico), não *se* há checagem
- [x] Mutação com audit usa batch/transaction — a cura entra na transação que já existe, sem operação
      adicional; nunca uma segunda escrita (AD-002)
- [x] CORS considerado — sem mudança de origem
- [x] Plano de teste cobre service sem emulador (Passo 2, resolvedores com `get` injetado), handler
      (inalterado) e integração (Passos 18–20 sob emulador)
- [x] Smoke e2e decidido explicitamente — **aplica**, escopo fixado em F4 e F5, com a exclusão de F2
      justificada e o seed declarado como reuso
- [x] Nenhum passo modifica vários arquivos não relacionados — 39 passos atômicos, um arquivo cada
- [x] Oportunidades de paralelização e file locks declarados — cinco trilhas, com os locks reais
      (Passos 3/5 nas mesmas linhas; 8/10 no mesmo corpo de função) nomeados
- [x] Frontend: sem rota nova, sem guard novo, sem `goto` reativo — nenhum `if (browser)` entra em
      jogo; `VinculoPessoaControl` continua componente puro de props
- [x] pt-BR em mensagens de erro retornadas — nenhuma mensagem muda de texto; o sufixo de audit novo
      é pt-BR
