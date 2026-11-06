# Delta: Vínculo obrigatório no Almoço (P11)

> Delta de especificação — o que muda em relação ao sistema atual (pós-P10).
> Depende da P10 (`vinculo-editavel`) estar fechada — esta mordida assume que o
> vínculo já é visível, corrigível e adotável antes de forçá-lo.
>
> **Reconciliado com a Architect.md/CriticReview.md da P10 em 2026-08-18** — ver a
> nota de proveniência no topo de `Analyst.md`.

## ADICIONADO

- **Validação de `pessoaId` obrigatório** em `CreateReserva` (regular e walk-in) e
  nos dois lados de `SplitReserva`.
- **Herança de `pessoaId`** por `SplitReserva`: lado sem o campo no payload herda o
  da reserva original, em vez de gravar sem vínculo.
- **Leitura de `name`/`contact` por join** com a `Pessoa` vinculada, preenchida na
  resposta (`GET`/`POST`/`PATCH`/listagem) — mesmo padrão de
  `Agendamento.Name`/`Phone` desde a P7.
- **Resolução de identidade por HTTP na tabela do Caixa e na folha de takeout** —
  as duas telas que hoje leem `name`/`contact` do documento cru por `onSnapshot`
  passam a buscá-los no backend, sem subscription, mantendo o `pessoaId` ao vivo
  pelo snapshot. É superfície de trabalho nova desta mordida, não um efeito
  colateral do join do backend (ver §MODIFICADO e `Analyst.md` Q6).
- **Guarda de submit sem vínculo resolvido** nas três telas de criação/divisão
  (reserva, walk-in do Caixa, divisão), mesmo padrão `requireVinculo` + guarda
  manual que Recepção e Agendamentos já usam.
- **Correção inline de `Pessoa` + ação separada de troca** nas telas de edição de
  reserva (detalhe, Caixa) — extensão do padrão que a P10 construiu para o
  agendamento. Concretamente: o `VinculoPessoaControl.svelte` que a P10 entrega
  (Architect §Abordagem 5, `tasks.md` passos 19-22) **ganha** o bloco de correção
  inline, que hoje só existe no formulário de agendamento. Herda a regra **R2-W7**
  da Fase 3 da P10: a correção grava sempre no **vínculo persistido** e fica
  desabilitada enquanto houver troca pendente.
- **Rejeição da remoção de vínculo no `PATCH` de reserva** — `pessoaId` como `null`
  ou `""` passa a devolver 400 `"pessoa é obrigatória"`, sem gravar. Mesmo
  tratamento que `UpdateAgendamento` tem desde a P7 e que a P10 já implementou lá
  (Architect §Abordagem 1, tabela de três estados).

## MODIFICADO

- **`Reserva.Name`/`Reserva.Contact`: persistidos** → **derivados**. Deixam de
  fazer parte do documento `eventos/{id}/reservas/{reservaId}`; passam a ser
  preenchidos na resposta por leitura de `pessoas/{pessoaId}`.
- **`ReservaPayload.Name`/`.Contact`** (POST/PATCH) e **`SplitSide.Name`/`.Contact`**
  — removidos dos payloads de escrita. O nome/telefone digitados no
  `PessoaPicker` continuam existindo como entrada da criação de `Pessoa`
  (`POST /pessoas`), não como campo da reserva.
- **`ReservaPayload.PessoaID`**: opcional → **obrigatório** em `CreateReserva`.
  ⚠️ **O campo já não é `string` pós-P10**: virou `json.RawMessage` com semântica de
  três estados e um `parseNullableField` local no pacote `almoco` (P10 Architect
  §Abordagem 1 + `tasks.md` passos 1 e 2). A obrigatoriedade tem de ser expressa
  nesses três estados, não como "campo vazio":

  | Wire | `CreateReserva` (pós-P11) | `UpdateReserva` (pós-P11) |
  |---|---|---|
  | chave ausente | **400** `pessoa é obrigatória` | no-op, preserva o vínculo atual |
  | `null` ou `""` | **400** `pessoa é obrigatória` | **400** `pessoa é obrigatória` |
  | `"<id>"` | valida + resolve cadeia + grava | valida + resolve cadeia + grava |

  A P11 **não** muda a mutabilidade do vínculo (trocar continua valendo) — muda a
  obrigatoriedade na criação **e fecha o desvínculo** que a P10 tinha aberto.
- **`frontend/src/lib/vinculo.ts` — `patchPessoaId`** (criado pela P10, passo 14):
  o ramo que devolve `null` (desvincular) deixa de ser alcançável a partir das telas
  de reserva. Ou o guard de submit passa a barrá-lo como já faz o agendamento
  (P10 `tasks.md` passo 23, exigência 2), ou a função ganha um modo obrigatório —
  decisão de Fase 2. O `null` nunca deve sair do browser.
- **`SplitSide.PessoaID`**: opcional (payload autoritativo, vazio = desvínculo) →
  **obrigatório com herança** (payload ausente = herda o original; nunca fica
  vazio).
- **Checagem de duplicidade por nome/contato** — **removida**. Superada pela
  checagem por `pessoaId` (`BR-ALM-RSV-027`, inalterada). ⚠️ **São dois write paths
  e duas mensagens distintas, não um e uma:** `CreateReserva`
  (`reserva_service.go:862` `já existe uma reserva com este nome neste evento` e
  `:865` `…com este contato neste evento`) **e** `UpdateReserva` (`:1071` e `:1074`,
  os mesmos dois textos). A versão anterior deste bullet só previa a da criação. A
  da edição some pela mesma razão: sem `name`/`contact` no documento não há o que
  comparar. O que **fica** nos dois caminhos é o 409 *soft* por `pessoaId` — na
  edição ele nasce na P10 (`tasks.md` passo 4), condicionado à mudança efetiva do
  vínculo e excluindo a própria reserva do laço; a P11 não o toca.
- **Superfícies de leitura realtime do Almoço** (tabela do Caixa e folha de takeout
  impressa) — **ganham resolução de identidade por HTTP**, ao contrário do que a
  versão anterior desta spec supunha ("continuam funcionando sem mudança"). Elas não
  leem resposta de API: consomem o documento cru do Firestore pelo JS SDK
  (`realtime/reservas.ts:104-105` mapeia `name`/`contact` do doc; `subscribeReservas`
  no Caixa, `fetchReservasOnce` na folha). A **Cozinha fica fora** — subscreve
  reservas mas não lê `name`/`contact` em lugar nenhum.

  **Divisão fixada pela dona (2026-08-18, `Analyst.md` Q6):**

  | Dado | Caminho | Vivo? |
  |---|---|---|
  | documento da reserva, **inclusive `pessoaId`** | `onSnapshot` (como hoje) | **sim** — troca de `Pessoa` propaga na hora |
  | `name`/`contact` | chamada HTTP ao backend, sem subscription | **não** — refresh de atraso é aceitável |

  Consequências explícitas: **nenhuma cópia de `name`/`contact` no documento**
  (a `Pessoa` continua fonte de verdade única) e **nenhuma mudança em
  `firestore.rules`** (o catálogo não é aberto ao SPA; o join é do backend, que já o
  faz em `listReservas` e no `GET` da reserva). Mecanismo — fetch on-mount,
  re-resolução quando um `pessoaId` muda ou entra no snapshot, cache por evento,
  batch — é decisão da **Fase 2**.
- **`BR-ALM-RSV-002`** — "Reservas walk-in criadas na porta NÃO exigem número de
  contato" continua verdade (telefone da `Pessoa` pode ser vazio); o texto precisa
  deixar claro que isso não é mais o mesmo que "não exige vínculo" — walk-in
  exige `Pessoa`, só não exige telefone dela.
- **`BR-ALM-RSV-022`** — "Nome e contato de cada lado são pré-preenchidos... e
  PODEM ser editados pelo caixa durante a divisão" e "a checagem de unicidade de
  nome/contato não se aplica à divisão" — reescritos: não há mais nome/contato
  editável por lado, só `pessoaId` (com herança); a checagem que a frase excetuava
  deixou de existir em qualquer forma.
- **`BR-ALM-RSV-026`** — o trecho "a edição de nome/contato sem checagem de
  unicidade aplicam-se igualmente" — mesma reescrita da RSV-022, propagada aqui.
- **`BR-ALM-RSV-027`** — o bullet "String vazia = sem vínculo... nenhuma reserva
  fica bloqueada por identidade ausente do catálogo" deixa de ser verdade;
  reescrito para refletir vínculo obrigatório. Os bullets de validação de
  existência, duplicidade por `pessoaId`, resolução de mesclagem e o gate
  `requireCatalogo` continuam valendo sem mudança de substância.

## REMOVIDO

- **Persistência de `name`/`contact` no documento da reserva.** Saem do documento de
  vez — nem como campo editável, nem como espelho denormalizado (dona, 2026-08-18):
  a `Pessoa` vinculada é fonte de verdade única, e as duas telas que liam os campos
  do doc cru passam a resolvê-los por HTTP (ver §MODIFICADO).
- **Checagem de duplicidade por nome/contato** — nos **dois** write paths (criação
  e edição), com a cobertura de teste correspondente.
- **Capacidade de criar reserva sem vínculo.** Toda reserva nova (POST) e todo
  lado de divisão exige `pessoaId` resolvido — não há mais caminho de reserva
  órfã a partir desta mordida em diante.
- **Ação "desvincular" do `VinculoPessoaControl`** e o desvínculo por `PATCH`
  (`null`/`""` → grava `""`), ambos entregues pela P10. Eram o último caminho de
  reserva órfã que sobrava depois de POST e divisão fecharem — sem removê-los, o
  bullet acima seria falso.
- **Snapshot próprio da reserva como fonte de verdade de identidade** (decisão Q5
  da P10) — superado; a reserva passa a se comportar como o agendamento desde a
  P7.
