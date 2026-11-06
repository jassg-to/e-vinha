# Analyst: Check-in para todos os tipos de pedido na tela de caixa

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
>
> **Nome da feature:** `caixa-checkin-takeout` (segue a família `caixa-*` já usada por
> `caixa-checkin-pagamentos`, `caixa-tabela`, `caixa-divisao`, `caixa-split`,
> `caixa-produtos-inline`, `caixa-walkin-decremento`).
>
> **Estado:** questões de produto respondidas pela dona em 2026-09-04. Pronto para
> revisão e gate da Fase 2.

---

## Objetivo

**Escopo:** Large

No planejamento original do Almoço Fraterno decidiu-se que pedidos exclusivamente
take-out não teriam check-in: a reserva só-take-out aparece na tabela do caixa com um
traço (`—`) na coluna "Chegou?", sem botão para marcar nada. O raciocínio da época era
de **cozinha**: quem só leva marmita não ocupa lugar no salão, logo não entra na conta
de "não chegaram" que a cozinha usa pra saber quantos pratos ainda vão sair da panela.

Esse raciocínio está certo para a cozinha e **errado para o caixa**. A operação precisa
saber se a encomenda de take-out já foi **retirada** — é informação de balcão, não de
panela. Hoje, quando alguém aparece pra buscar a marmita, não há onde registrar; o caixa
não consegue responder "quem ainda não veio buscar?" nem provar depois que a entrega
aconteceu.

Esta feature **reverte a exclusão do take-out do check-in na tela de caixa**. Papel
afetado: `roles.almoco = "voluntario"` operando na persona **Caixa** (desktop — o caixa
é uma das duas telas explicitamente desktop do produto, junto com a Recepção).

### Reversão de decisão — não é feature nova

Não existe AD numerado em `specs/STATE.md` que registre "take-out sem check-in". A
decisão original mora, em ordem de canonicidade:

| Onde | O que diz |
|---|---|
| `docs/business-rules/almoco-fraterno/reservas.md` — **BR-ALM-RSV-016** | `checked_in_at` é o sinal da cozinha; reservas 100% take-out contribuem 0 para "não chegaram" |
| `docs/business-rules/almoco-fraterno/caixa.md` — **BR-ALM-CXA-004** _(revisado 2026-06-10)_ | Reservas somente take-out não afetam as contagens do modo dia |
| `docs/business-rules/almoco-fraterno/caixa.md` — **BR-ALM-CXA-005** | Coluna "Chegou?" definida como checkbox de `checked_in_at != null` |
| `specs/archive/2026-06-09-caixa-tabela/Architect.md` §Riscos **R2** | "Filtro *não chegaram* exclui só-takeout? RESOLVIDO (Critic Round 1): sim" — é aqui que a exclusão virou código |
| `specs/archive/2026-06-09-caixa-tabela/Analyst.md` (edge case) | "Reserva só-takeout → 'Chegou?' não é exigido" |
| `docs/design.md` | "Nenhum indicador de presença necessário — reservas somente takeout (…) contribuem 0" |

**AD-027** (classificação dine-in/take-out estrutural) permanece **válido e intocado**:
`{adulto, infantil}` continuam dine-in e `{pote, takeout-completo}` continuam take-out.
Esta feature não mexe no modelo de categorias — mexe apenas em **o que a tela de caixa
faz com essa classificação**.

O que se reverte é a inferência "take-out não conta pra cozinha ⇒ take-out não tem
check-in". A primeira metade continua verdadeira; a segunda cai.

### Achado que reduz o custo da mudança

**O backend já suporta check-in em qualquer reserva.** `SetCheckin`/`UnsetCheckin`
(`backend/internal/almoco/reserva_service.go`) não olham categoria nenhuma — não há
validação, gate ou 4xx para reserva só-take-out. A exclusão vive **inteiramente na UI do
caixa e nos helpers puros do frontend**, mais os documentos de regra de negócio.

### Inconsistência viva que esta feature conserta de brinde

Na **divisão pelo caixa** (`?de=caixa`, `checkInNova: true` — BR-ALM-RSV-022), o backend
já grava `checkedInAt = agora` numa reserva só-take-out, e a tela desenha `—` em cima.
O dado existe e a UI o esconde. Está declarado como comportamento aceito em
`specs/archive/2026-06-14-caixa-split/Analyst.md`. Após esta feature o estado passa a ser
visível e reversível pelo caixa.

---

## Escopo

**Incluído:**

- Toda reserva do evento — inclusive as 100% take-out — passa a ter o controle de
  check-in acionável na tabela do caixa, sem exceção por categoria de item.
- 🔄 **Coluna de presença NÃO é renomeada** — continua `Chegou?`. _(Este item dizia
  "renomeada para **Chegou/Retirou?**"; a dona reverteu em 2026-09-04, após a Fase 3.)_
  Continua sendo coluna única, sem rótulo condicional por linha, cobrindo os dois gestos
  (chegar para comer no salão / retirar encomenda) — só que sem anunciá-los no cabeçalho.
- Filtro de status do caixa passa a listar também as reservas só-take-out ainda não
  retiradas — o chip passa a significar "tudo que ainda não fez check-in".
- Atualização das regras de negócio canônicas afetadas (BR-ALM-RSV-016, BR-ALM-CXA-004,
  BR-ALM-CXA-005) e do trecho correspondente em `docs/design.md`, registrando a reversão
  com data e motivo — a nota de reversão é entregável, não opcional.
- Cobertura de teste proporcional: helpers puros (Vitest), e um caminho e2e que prove
  check-in e desfazer check-in numa reserva só-take-out.

**Excluído (não-objetivos):**

- **A cozinha não muda.** Os contadores "não chegaram" por tipo continuam medindo
  exclusivamente demanda dine-in. Decidido pela dona em 2026-09-04.
- **Nenhuma exceção de cancelamento para take-out.** Esta feature não cria, não relaxa e
  não condiciona BR-ALM-RSV-015. O efeito colateral está registrado em *Pontos em
  aberto* como ponto a revisitar, não como problema a resolver aqui.
- **A folha de preparo de take-out não muda.** Ela é documento de manhã, de separação de
  marmita; retirada é evento de balcão e não pertence à folha impressa
  (BR-ALM-CXA-007..011 intactos).
- Nenhuma mudança no modelo de dados: sem campo novo, sem distinguir "chegou" de
  "retirou" em campos separados no Firestore. `checked_in_at` continua sendo um único
  timestamp com um único significado ampliado.
- Nenhuma mudança no contrato da API, nas rotas, nas permissões, nas `firestore.rules`
  ou nos índices.
- Nenhuma mudança em AD-027 (dine-in/take-out estrutural) nem no vocabulário de
  categorias.
- Sem relatório, exportação ou métrica nova de retiradas.
- Sem controle de retirada parcial (reserva com 3 marmitas onde só 2 foram buscadas) —
  o check-in continua sendo binário por reserva. Se o negócio precisar disso, é feature
  própria.

---

## Comportamento

- Quando o caixa abre a tabela do evento, **toda** linha de reserva exibe um controle de
  check-in acionável, independentemente de a reserva ter itens dine-in, itens take-out,
  ou ambos. Nenhuma linha exibe mais o traço `—` no lugar do controle.
- Quando o caixa aciona o controle numa reserva só-take-out que ainda não foi retirada,
  o sistema deve registrar o momento da retirada e refletir o novo estado na tela sem
  recarregar a página.
- Quando o caixa aciona o controle numa reserva só-take-out já retirada, o sistema deve
  desfazer o registro, exatamente como já faz para dine-in (BR-ALM-RSV-014).
- Quando o caixa filtra por pendentes, o sistema deve listar tanto reservas dine-in sem
  chegada quanto reservas take-out sem retirada.
- Quando outro dispositivo registra a retirada, a tela do caixa aberta deve refletir a
  mudança ao vivo, pelo mesmo caminho de tempo real já existente (BR-ALM-CXA-001).
- Quando a cozinha consulta os contadores do dia, o sistema deve continuar reportando
  apenas demanda dine-in — uma retirada de take-out registrada não altera nenhum número
  da cozinha.
- Quando uma reserva só-take-out foi dividida pelo caixa e nasceu com check-in, o
  sistema deve exibir esse estado na tabela em vez de escondê-lo.

---

## Regras e restrições

- Toda mutação continua passando pelo backend; o SPA não escreve no Firestore.
- `actorUID` sempre do middleware; permissão (`roles.almoco`) verificada antes de
  qualquer I/O Firestore — os endpoints de check-in já fazem isso e não mudam.
- Mutação + audit permanecem na **mesma** transação. `SetCheckin`/`UnsetCheckin` já são
  `RunTransaction` com audit no mesmo escopo; nenhuma regressão desse invariante é
  aceitável ao mexer nesta área.
- A cura de carona de vínculo de pessoa embutida em `SetCheckin`/`UnsetCheckin`
  (AD-047, P12) fica intacta — inclusive porque, ampliando o check-in ao take-out, ela
  passa a curar mais vínculos, o que é ganho colateral desejado.
- `checked_in_at` continua sendo um único timestamp por reserva. O significado passa a
  ser "o pedido foi entregue ao convidado" — presencialmente (chegou) ou no balcão
  (retirou). **Não** se cria um segundo campo.
- **BR-ALM-RSV-015 continua valendo sem exceção:** reserva com check-in não pode ser
  cancelada. Nenhuma exceção por categoria é introduzida. Que uma reserva de take-out já
  retirada passe a ser não-cancelável é um efeito **derivado** dessa regra ao ampliar o
  alcance do check-in — a dona optou por deixar o comportamento como está por ora, sem
  fechá-lo como decisão de design. Ver *Pontos em aberto*.
- A separação dine-in/take-out permanece **estrutural** (AD-027): nada nesta feature
  introduz validação de categoria.
- A tela de caixa é **desktop**. Nenhuma adaptação mobile é requisito desta feature.
- Strings de UI e mensagens de erro em pt-BR.
- Os documentos de regra de negócio são canônicos: nenhuma linha de código pode ficar em
  contradição com BR-ALM-RSV-016 / BR-ALM-CXA-004 / BR-ALM-CXA-005 na versão revisada.

---

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Reserva 100% take-out (`pote` e/ou `takeout-completo`) | Controle de check-in acionável, igual a qualquer outra linha. É o coração da feature |
| Reserva mista (dine-in + take-out no mesmo pedido) | Um único controle por reserva, como hoje. Não se divide o check-in por item — a granularidade continua sendo a reserva |
| Reserva sem itens de prato (só produtos avulsos, ou vazia) | Controle acionável. Hoje `hasDineIn([]) === false`, então cai no traço; após a mudança deixa de haver linha sem controle |
| Reserva só-take-out já com `checkedInAt` vindo da divisão pelo caixa | Exibe estado "retirado" e permite desfazer. Corrige a inconsistência viva descrita acima |
| Walk-in criado pelo caixa | Continua nascendo presente (`checkedInAt = agora`); a célula deixa de ser o `✓` decorativo e passa a ser o mesmo controle acionável das demais linhas, permitindo desfazer |
| Reserva só-take-out com check-in feito | Cancelamento indisponível (BR-ALM-RSV-015), como em qualquer reserva com check-in. Comportamento mantido por ora, em aberto para revisão — ver *Pontos em aberto*. Não implementar exceção |
| Contador "não chegaram" da cozinha, com take-out retirado no evento | Inalterado. A cozinha nunca contou take-out e continua não contando |
| Filtro de pendentes num evento 100% take-out | Passa a listar as reservas não retiradas. Antes retornava vazio, o que era indistinguível de "tudo resolvido" |
| Dois caixas marcam a retirada da mesma reserva quase ao mesmo tempo | Última escrita vence; ambas as telas convergem pelo tempo real. Não é conflito — o resultado é idêntico |
| Janela de edição do evento fechada | `checkEditWindow` já barra `SetCheckin`; comportamento inalterado e igualmente aplicável ao take-out |
| Ordenação pela coluna de presença | Passa a ordenar sobre o conjunto completo de linhas, sem linhas "inordenáveis" |

---

## Questões resolvidas

> Q1..Q4 foram levantadas pelo Analyst e respondidas pela dona do produto em 2026-09-04.

| Pergunta | Resposta |
|---|---|
| **Q1 — Rótulo da coluna.** "Chegou?" é vocabulário de quem senta pra almoçar; para take-out o gesto é "retirou". Manter, renomear, ou condicionar por linha? | 🔄 **MANTER — `Chegou?`, texto original, inalterado.** A dona respondeu primeiro `"Chegou/Retirou?"` e **reverteu em 2026-09-04, depois da Fase 3**, optando por não renomear. Segue valendo o resto: coluna única, rótulo fixo, sem lógica condicional por linha. O vocabulário dual passa a viver na regra de negócio e no `aria-label` de ordenação, não no cabeçalho |
| **Q2 — Filtro "Não chegaram".** Hoje exclui só-take-out de propósito. Passa a incluir? | **Sim, passa a incluir** — vira "tudo que ainda não fez check-in", que é a lista de trabalho real do balcão. Rejeitada a alternativa de criar um segundo chip "Não retiraram" (mais superfície, mesma informação) |
| **Q3 — Contadores da cozinha.** Take-out retirado passa a aparecer em "não chegaram"? | **Não.** A cozinha mede panela; marmita já foi separada de manhã pela folha de take-out. A mudança fica confinada à tela de caixa |
| **Q4 — Cancelamento.** Com check-in, a reserva deixa de ser cancelável (BR-ALM-RSV-015). Take-out retirado fica não-cancelável. | **Comportamento mantido como está, sem criar exceção — e sem fechar como decisão.** A dona está indecisa e optou por não converter o efeito em trade-off deliberado agora. Para o implementador a instrução é inequívoca (não mexer em BR-ALM-RSV-015); o que fica em aberto é se o comportamento permanece. Ver *Pontos em aberto* |
| Precisa de mudança no backend? | **Não.** `SetCheckin`/`UnsetCheckin` já aceitam qualquer reserva, sem gate de categoria. A feature é de superfície, helpers e documentação. O Architect deve confirmar essa leitura antes de dimensionar as tarefas |
| Precisa de campo novo no Firestore ou migração? | **Não.** `checked_in_at` já existe em toda reserva e é `null` por padrão. Reservas take-out antigas simplesmente aparecem como não retiradas — leitura correta, sem backfill |
| Precisa de `onSnapshot` novo? | **Não.** A tabela do caixa já é realtime (AD-030). O estado novo trafega pelo listener existente |
| Afeta `firestore.rules`, índices ou CORS? | **Não.** Nenhuma coleção, consulta ou origem nova |
| Qual papel acessa? | `roles.almoco = "voluntario"`, como toda a tela do Almoço. Sem subdivisão — BR-ACL-005; Caixa é persona, não papel |
| Mobile ou desktop? | **Desktop.** A tela de caixa é desktop por decisão de produto, junto com a Recepção |
| Greenfield ou brownfield? | **Brownfield.** Ver `Delta.md` |

---

## Pontos em aberto

Não bloqueiam a implementação — o comportamento a construir está definido. Ficam
registrados para não virarem descoberta futura sem contexto.

| Ponto | Estado |
|---|---|
| **Cancelamento de take-out já retirado.** Ao ampliar o check-in ao take-out, uma encomenda registrada como retirada passa a ser não-cancelável por BR-ALM-RSV-015. | **Consequência aceita provisoriamente**, a pedido da dona (2026-09-04): mantém-se o comportamento sem criar exceção e **sem** declará-lo trade-off intencional. Revisitar depois de a operação usar a feature em evento real — o uso é que vai dizer se "encomenda entregue não se cancela" é rigor correto ou atrito. Se virar atrito, a mudança é de regra de negócio, não desta feature |
| Visibilidade de take-out pendente também na cozinha | Fora de escopo por decisão (Q3). Se o negócio pedir, é mordida própria |
| Retirada parcial (reserva com 3 marmitas, 2 buscadas) | Fora de escopo. Exigiria granularidade por item, que o modelo hoje não tem |

---

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (Caixa / `roles.almoco`)
- [x] Fronteiras de escopo explícitas — cozinha e folha de take-out declaradas fora
- [x] Todas as ambiguidades resolvidas — Q1..Q4 respondidas pela dona em 2026-09-04; o
      resíduo do Q4 é ponto de revisão futura, não ambiguidade de implementação
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep (retirada parcial, campo separado, relatórios)
- [x] Decisão mobile vs desktop registrada (desktop)
- [x] Reversão de decisão anterior identificada e rastreada até a origem
