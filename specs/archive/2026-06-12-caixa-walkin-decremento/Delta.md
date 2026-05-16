# Delta: Caixa — ajuste automático das vagas de walk-in

> Delta de especificação — o que muda em relação ao sistema atual.
> Brownfield sobre as transações de reserva (`reserva_service.go`) e o campo de pool introduzido em
> `cozinha-walkin`.

## ADICIONADO

- Ajuste automático das pools de walk-in em **modo dia** (`tradicionalWalkinRemaining != null`), na
  mesma transação das operações de reserva:
  - `CreateReserva`: pool do tipo `-=` `Σ quantidade × peso(categoria)` dos itens **dine-in** daquele tipo.
  - `UpdateReserva`: pool do tipo `±=` **delta** (peso dine-in novo − antigo) daquele tipo.
  - `DeleteReserva`: pool do tipo `+=` peso dine-in cancelado daquele tipo.
- Pool fracionária: o ajuste usa o peso de capacidade (`infantil = 0.5`), então as pools passam a
  comportar valores não-inteiros.
- Aviso de UI no caixa quando uma mudança empurra uma pool a negativo (informativo, não bloqueia).

## MODIFICADO

- **Tipo do campo das três pools** — `int | null` → **`number | null`** (Firestore `double`; backend
  `*int` → `*float64`; SPA já é `number | null`). Motivo: comportar `infantil = 0.5`. A edição manual
  da cozinha (`PATCH /eventos/{id}/pools`) continua aceitando inteiros ≥ 0; só o armazenamento e o
  display passam a tolerar fracionário. **Sem migração de dados:** os eventos existentes (dev/test —
  almoço não foi a prod) são **descartados** antes do cutover; não há leitura/reconciliação de docs com
  o tipo antigo. `toFloat64Ptr` trata só `float64`/`double` (+ nil) — sem branch de `int64` legado.

- **Stepper de +/− da cozinha** —
  **original:** cada clique faz `atual ± 1` e é bloqueado no cliente quando o resultado seria `< 0`
  (`if (atual + delta < 0) return;`), sob a premissa "a escrita da cozinha nunca produz negativo".
  **novo:** cada clique **salta para o próximo inteiro na direção do clique** — `+` → `floor(atual) + 1`,
  `−` → `ceil(atual) − 1` — com **piso em zero** (`max(0, alvo)`). Premissa antiga inválida: o caixa agora
  pode deixar a pool fracionária (4.5) ou negativa (overbooking); o snap devolve um inteiro limpo num
  clique. O endpoint e a validação de servidor (`< 0` → 400 nessa rota) não mudam.

- **BR-ALM-EVT-018** —
  **original:** "Ao registrar um walk-in dine-in do tipo X, o campo `{X}_walkin_remaining` é
  decrementado automaticamente em **1** via transação Firestore."
  **novo:** "Em modo dia (pools alocadas), **qualquer** mudança na quantidade de pratos **dine-in** de
  uma reserva feita pelo caixa ajusta `{tipo}_walkin_remaining` na mesma transação que atualiza a
  capacidade: criação e adição de item **decrementam**, remoção de item e cancelamento **incrementam**.
  O ajuste é `Σ quantidade × peso(categoria)` sobre os itens dine-in do tipo (`infantil → 0.5`,
  `adulto → 1.0`); itens takeout não entram. Na véspera (pools `null`) não há ajuste."

- **BR-ALM-EVT-019** —
  **original:** "Registrar um walk-in com pool = 0: a UI exibe aviso, mas a API aceita e decrementa o
  contador para valor negativo."
  **novo:** "Qualquer ajuste que levaria a pool abaixo de zero é **mesmo assim** persistido (valor
  negativo = sinal de overbooking); a pool nunca bloqueia a operação e é independente do gate de
  capacidade (`meatRemaining`/`veganRemaining`, que segue bloqueando salvo `force` — BR-ALM-RSV-007/008).
  A UI exibe aviso informativo quando a pool cruza para negativo."

## REMOVIDO

- Nada removido. A semântica estreita de BR-ALM-EVT-018 ("só o registro de walk-in, −1 por registro")
  é **superada** pela versão ampliada acima (consta em MODIFICADO), não removida.
