# Delta: caixa-checkin-takeout

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe apenas quando esta feature modifica comportamento existente.
>
> Reflete as decisões de produto tomadas pela dona em 2026-09-04 (`Analyst.md`, Q1..Q4).

---

## ADICIONADO

- **Reserva 100% take-out passa a ter check-in acionável na tela de caixa.** O gesto
  registrado é a **retirada da encomenda** no balcão.
- **Semântica ampliada de `checked_in_at`:** deixa de significar exclusivamente "o
  convidado chegou fisicamente para comer" e passa a significar "o pedido foi entregue
  ao convidado" — presencialmente ou por retirada. Mesmo campo, mesmo formato, sem
  campo novo e sem migração.
- **Nota de reversão datada** nas regras de negócio afetadas, no padrão já usado pelo
  repositório (`_(revisado AAAA-MM-DD)_` + parêntese explicando o que valia antes),
  registrando que a exclusão do take-out do check-in foi um erro de planejamento
  corrigido a pedido da dona do domínio.

---

## MODIFICADO

- **BR-ALM-CXA-005 (coluna da tabela do caixa)** — "Chegou?" exibido como controle
  **apenas** para reservas com ao menos um item dine-in, e traço `—` para só-take-out
  → controle exibido para **toda** reserva, sem exceção por categoria. 🔄 **O rótulo da
  coluna NÃO muda: continua `Chegou?`.** _(Este item dizia que a coluna passaria a se
  chamar "Chegou/Retirou?"; a dona reverteu o rename em 2026-09-04, depois da Fase 3.
  A mudança de comportamento — controle em toda linha — permanece integral; só o texto
  visível fica como está. O significado dual de `checked_in_at` continua registrado em
  BR-ALM-RSV-013 e no `aria-label` de ordenação.)_

- **BR-ALM-CXA-006 (filtro de status do caixa)** — o filtro de pendentes lista apenas
  reservas dine-in sem chegada → lista **toda** reserva sem check-in, dine-in ou
  take-out; o chip passa a significar "tudo que ainda não fez check-in". Os três modos
  de interação (busca / filtros / ordenação) e sua exclusividade mútua permanecem
  inalterados.

  > **Precisão de rótulo (Fase 3, Round 2 — R2-N5):** o texto atual de BR-ALM-CXA-006
  > (`caixa.md:43`) nunca chegou a **enunciar** a exclusão do take-out — ele só lista os
  > chips `[Todos] [Não pagos] [Não chegaram]`. A exclusão vivia no código e em
  > BR-ALM-RSV-016. Logo a edição do Passo 6 sobre esta regra é **aditiva/esclarecedora**
  > (torna explícito o que o chip abrange), não corretiva de texto errado. O item continua
  > em MODIFICADO porque o **comportamento** muda; só a natureza da edição é outra.

- **BR-ALM-RSV-013 (significado de `checked_in_at`)** — "chegada física do convidado"
  → "entrega do pedido ao convidado: chegada presencial ou retirada de take-out".
  `null` continua significando que ainda não aconteceu.

- **BR-ALM-RSV-016** — hoje enuncia uma regra só (take-out não tem presença a registrar,
  logo não conta) → passa a enunciar **duas afirmações separadas**, porque só uma delas
  continua verdadeira:
  1. **Permanece:** reservas 100% take-out contribuem 0 para o contador "não chegaram"
     da **cozinha** — a cozinha mede demanda de panela dine-in.
  2. **Cai:** a inferência de que, por isso, take-out não tem check-in. O check-in do
     take-out existe, é registrado no caixa, e é invisível para a cozinha **por
     desenho**, não por ausência de dado.

- **BR-ALM-CXA-004** — "reservas somente take-out não afetam as contagens do modo dia"
  → mantém a afirmação, mas ganha escopo explícito: vale para **as contagens da
  cozinha**, e não implica ausência de check-in na tela de caixa.

- **`docs/design.md`** — o trecho "Nenhum indicador de presença necessário — reservas
  somente takeout (…) contribuem 0 para `nao_chegaram_T` automaticamente" → reescrito
  para preservar a parte da cozinha (`nao_chegaram_T` de fato ignora take-out) e
  remover a conclusão de que não há indicador a exibir.

- **Linha de walk-in na tabela do caixa** — célula de presença exibe um `✓` estático e
  decorativo ("walk-in entra já presente") → exibe o mesmo controle acionável das demais
  linhas, permitindo desfazer um walk-in marcado por engano. Walk-in continua nascendo
  com check-in; só a célula deixa de ser somente-leitura.

  > **Precisão acrescentada na Fase 3 (harden, Round 1) — leia junto com `Architect.md` D4.**
  > Existem **duas** coisas chamadas "linha de walk-in" no código, e este item só descreve
  > a primeira: **(1) a reserva de walk-in já criada**, que volta pelo `onSnapshot` e é
  > renderizada como qualquer outra linha — é ela que ganha o controle acionável, e ganha
  > de graça, pela remoção do `{#if dineIn}`; **(2) a última linha permanente da tabela**
  > (`<tr class="tr tr-walkin">`), que é o **formulário de rascunho** de um pedido que ainda
  > não existe — sem `id`, sem `checkedInAt`, sem reserva para `onCheckIn(r)` alternar. O
  > `✓` dela é preview da política "walk-in nasce presente", não display de estado, e
  > **permanece intocado**. Este item do Delta está satisfeito quando (1) acontece; (2) fora
  > do escopo por impossibilidade, não por omissão.

- **Edge case declarado em `specs/archive/2026-06-14-caixa-split/Analyst.md`** — divisão
  pelo caixa de reserva só-take-out com `checkInNova: true` grava `checkedInAt` no
  backend enquanto a UI exibe `—` → o estado gravado passa a ser exibido. O backend
  não muda; a inconsistência era só de superfície.

---

## REMOVIDO

- **A exclusão do take-out do check-in na tela de caixa**, em todas as suas
  materializações:
  - o ramo de UI que troca o controle de check-in por um traço `—` quando a reserva não
    tem item dine-in;
  - o predicado de "tem item dine-in" como condição do filtro de pendentes do caixa.

  O predicado **em si não é removido do código**: ele continua sendo a base do contador
  da cozinha, que não muda (Q3). O que se remove é o seu uso como gate de check-in na
  tela de caixa.

- **A decisão registrada em `specs/archive/2026-06-09-caixa-tabela/Architect.md` §Riscos
  R2** ("filtro *não chegaram* exclui só-takeout: sim", resolvida na rodada 1 do Critic
  em 2026-06-09). Fica **superseded** por esta feature. O arquivo arquivado não é
  reescrito retroativamente — a supersessão é registrada no AD desta feature em
  `specs/STATE.md`.

- **O tratamento do take-out como caso de exceção na tabela do caixa.** Após esta
  mudança não existe mais nenhuma linha da tabela sem controle de check-in — o que
  também elimina a classe de bug "linha que a busca encontra mas o filtro nunca mostra".

---

## NÃO MUDA — registrado por ser contra-intuitivo

- **BR-ALM-RSV-015 (reserva com check-in não pode ser cancelada)** fica **byte a byte
  igual**. Nenhuma exceção por categoria é adicionada.

  Ampliar o alcance do check-in faz com que uma encomenda de take-out registrada como
  retirada passe a cair sob essa regra e deixe de ser cancelável. Isso é efeito
  **derivado** da regra existente, não requisito desta feature.

  A dona do produto está indecisa quanto a esse efeito e decidiu (2026-09-04) mantê-lo
  como está por ora, **sem** convertê-lo em decisão de design fechada. Portanto:

  - o implementador **não** cria exceção, flag ou ramo de cancelamento para take-out;
  - o revisor **não** trata o efeito como trade-off já resolvido, nem exige justificativa
    de design para ele;
  - o ponto fica registrado em `Analyst.md` §*Pontos em aberto* para revisão depois do
    primeiro evento real usando a feature.

- **Contadores da cozinha** e a **folha de preparo de take-out** permanecem intactos.
  A folha continua sendo documento de separação matinal; retirada é evento de balcão.
