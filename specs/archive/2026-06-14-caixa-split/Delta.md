# Delta: caixa-split

> Delta de especificação — o que muda em relação ao sistema atual.

## ADICIONADO

- Campo `checkInNova bool` (opcional, default `false`) no `SplitReservaPayload`; quando `true`, `checkedInAt` da nova reserva = timestamp da transação (RSV-022)
- Botão "Dividir" na coluna de ações de cada linha da tabela de caixa (`/almoco/caixa`); navega para `/dividir?de=caixa`
- Testes de integração backend: `checkInNova=true` → nova tem `checkedInAt ≠ null`; original mantém seu `checkedInAt` inalterado

## MODIFICADO

- `POST .../divisao` — payload ganha campo opcional `checkInNova bool`; comportamento sem o campo = identicamente ao atual (BR-RSV-026, backward-compatible)
- Tela `/dividir` — detecta `?de=caixa`: (a) passa `checkInNova: true` no payload; (b) redireciona para `/almoco/caixa` após sucesso em vez de `/almoco/eventos/{id}/reservas`
- `split_service.go` — lógica de `checkedInAt` da nova: **`orig.CheckedInAt` (quando `!checkInNova`)** → **`&now` (quando `checkInNova`)** — nenhuma outra mudança

## REMOVIDO

- Dualidade latente não-resolvida do AD-029 — após esta mordida o endpoint tem comportamento explícito para ambos os contextos
