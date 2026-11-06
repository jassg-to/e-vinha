# Delta: Vínculo editável (P10)

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe apenas quando esta feature modifica comportamento existente.

## ADICIONADO

**Almoço — reserva**

- `pessoaId` passa a ser alterável na edição de reserva: trocar por outra `Pessoa`,
  vincular uma reserva órfã (adoção) ou desvincular.
- A superfície de edição de reserva passa a **resolver e exibir a identidade** da
  `Pessoa` vinculada (nome/telefone do catálogo), ao lado do `name`/`contact`
  snapshot da própria reserva. Hoje nenhuma tela sabe para quem o `pessoaId` aponta.
- O card de reserva passa a exibir **indicador de vínculo** quando `pessoaId` está
  preenchido. Sem indicador quando órfã.
- A edição inline de reserva no **Caixa** recebe o mesmo controle de vínculo.
- O aviso de duplicidade de `pessoaId` no mesmo evento (hoje só na criação) passa a
  valer também na troca via edição — 409 *soft*, dispensável por `force`, disparado
  apenas quando o `pessoaId` de fato muda.

**Atendimento — agendamento**

- `pessoaId` passa a ser alterável na edição de agendamento (troca; nunca remoção).
- O formulário de edição de agendamento ganha **campo de identidade editável**
  (nome/telefone da `Pessoa` vinculada), gravando via `PATCH /pessoas/{id}`.
- O formulário ganha uma **ação separada de "trocar pessoa"**, distinta da correção
  inline.

**Cross-cutting**

- Resolução de cadeia de mesclagem na escrita: um `pessoaId` que aponte para uma
  `Pessoa` absorvida resolve para a canônica antes de ser gravado, nos dois módulos.

## MODIFICADO

- **`pessoaId` da reserva imutável via PATCH (D7, `BR-ALM-RSV-027`)** → **mutável
  via PATCH**. `UpdateReserva` deixa de preservar cegamente o valor antigo
  ([reserva_service.go:1146](../../backend/internal/almoco/reserva_service.go#L1146)); o comentário do campo em
  [reserva_types.go:70](../../backend/internal/almoco/reserva_types.go#L70) e [:101-103](../../backend/internal/almoco/reserva_types.go#L101-L103) deixa de dizer "imutável via PATCH".
  A divisão continua sendo um caminho válido de re-vínculo, mas deixa de ser o
  **único**.
- **`UpdateAgendamentoPayload` sem `pessoaId`** ([types.go:152-159](../../backend/internal/atendimento/types.go#L152-L159)) → **com
  `pessoaId`**, aceito como troca e rejeitado como remoção.
- **Formulário de edição de agendamento sem nenhum campo de identidade** (só data,
  slot, status, observação, voluntários) → **com bloco de identidade**: correção
  inline + ação de troca.
- **`ReservaCard` sem sinal de vínculo** → **com indicador quando vinculada**.
- **`BR-ALM-RSV-027`** — o bullet "Setável em dois momentos: criação e divisão.
  **Imutável via PATCH**" é reescrito. O bullet de acesso da P9, que reforça
  "o `pessoaId` da **reserva** segue imutável via PATCH", precisa ser reescrito junto —
  era verdade sobre a P9, deixa de ser verdade agora.
- **`BR-AF-AGD-021`** — ganha a mutabilidade do `pessoaId` do agendamento via PATCH
  e a semântica de correção-inline-não-desvincula.

## REMOVIDO

- **Decisão D7** (`pessoaId` da reserva imutável via PATCH), da spec
  `2026-07-31-catalogo-pessoas-almoco`. Revogada por esta mordida.

  > **Correção da Fase 3 (Round 2):** a versão anterior deste bullet dizia que o teste
  > que cobre a D7 "muda de sentido". **Não muda.**
  > `TestIntegration_Reserva_PessoaId_PatchPreserva`
  > ([reserva_integration_test.go:1394-1433](../../backend/internal/almoco/reserva_integration_test.go#L1394-L1433))
  > faz o PATCH **sem** `pessoaId` no corpo — ele asserta preservação por **omissão**, que
  > continua correta. Não existe no repo nenhuma asserção de "valor enviado é ignorado"
  > a inverter; os 7 literais `PessoaID:` daquele arquivo estão todos em `CreateReserva`.
  > O que a mordida remove é o **comportamento** de ignorar o valor enviado
  > (`reserva_service.go:1146`), não uma asserção existente. A cobertura nova do valor
  > enviado nasce em `reserva_vinculo_integration_test.go` (passo 10); o passo 12 fica
  > sendo só a atualização do doc-comment obsoleto.
- Nada mais é removido. Em particular, **não** são removidos: o snapshot
  `name`/`contact` da reserva, a opcionalidade de `pessoaId` na reserva, o
  comportamento do `PessoaPicker`, nem a isenção de duplicidade da divisão
  (`BR-ALM-RSV-028`) — todos são alvo da **P11**, não desta mordida.
