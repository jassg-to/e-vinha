# Analyst: caixa-split

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Medium/Complex

Quando um grupo faz uma reserva única e chega em ondas separadas no caixa, o operador precisa dividir a reserva *durante* o atendimento da onda que chega — e essa divisão é o próprio check-in dessa onda. Hoje a tela de caixa não tem ação de dividir; o split existente é só estrutural (tela de reserva, BR-RSV-026). Esta mordida expõe o split-pelo-caixa: adiciona um botão "Dividir" por linha na tabela de caixa, reutiliza a tela `/dividir` existente com um parâmetro de contexto, e faz o backend marcar presença (`checkedInAt = agora`) na nova reserva atomicamente quando acionado pelo caixa. Resolve a dualidade latente do AD-029.

**Papéis afetados:** `roles.almoco` (Caixa — desktop).

## Escopo

**Incluído:**
- Adicionar `checkInNova bool` ao `SplitReservaPayload`; quando `true`, `checkedInAt` da nova reserva = timestamp da divisão (RSV-022)
- Botão "Dividir" na coluna de ações de cada linha da tabela de caixa; navega para `/almoco/eventos/{id}/reservas/{reservaId}/dividir?de=caixa`
- Tela `/dividir` detecta `?de=caixa` → envia `checkInNova: true` no payload → após sucesso navega de volta a `/almoco/caixa`
- Sem `?de=caixa` (contexto de planejamento), comportamento idêntico ao atual: `checkInNova` ausente ou `false`, nova herda `checkedInAt` (BR-RSV-026)
- Novos testes de integração backend cobrindo `checkInNova=true`: nova recebe `checkedInAt ≠ null`; original mantém seu `checkedInAt` inalterado

**Excluído (não-objetivos):**
- Não mudar a UI de duas colunas em si — reaproveitada sem alteração de layout ou lógica de conservação
- Não mudar a tela de reserva (`/dividir` sem `?de=caixa`) — comportamento estrutural BR-RSV-026 intocado
- Não validar se a reserva tem itens dine-in antes de aceitar `checkInNova=true` — o backend apenas grava o timestamp; a semântica de exibição do check-in (coluna "Chegou?") já é derivada de `checkedInAt` existente
- Não restringir o botão "Dividir" no caixa por status de check-in da original — disponível para qualquer reserva divisível

## Comportamento

- Quando o caixa clica em "Dividir" na linha de uma reserva, o sistema deve navegar para a tela `/dividir` com o parâmetro `?de=caixa` e o retorno configurado para `/almoco/caixa`.
- Quando a tela `/dividir` detecta `?de=caixa`, o botão de confirmação deve enviar `checkInNova: true` junto ao payload de divisão.
- Quando o backend recebe `checkInNova: true`, a nova reserva deve ser criada com `checkedInAt = agora` (timestamp da transação), na mesma transação atômica do split e dos dois audits.
- Quando o backend recebe `checkInNova: false` ou ausente, o comportamento atual se mantém: nova herda `checkedInAt` da original (BR-RSV-026).
- A reserva original mantém seu `checkedInAt` inalterado em ambos os casos (inclusive `null`).
- Nome e contato de cada lado permanecem pré-preenchidos com os valores originais e editáveis (RSV-022).
- Checagem de unicidade de nome/contato não se aplica (RSV-022).
- Após confirmação bem-sucedida com `?de=caixa`, o sistema deve redirecionar para `/almoco/caixa` (não para `/almoco/eventos/{id}/reservas`).
- A tabela de caixa deve refletir a divisão via `onSnapshot` sem ação adicional do operador.

## Regras e restrições

- `actorUID` validado via `middleware.UIDFromContext`; `requireAlmoco(callerRoles)` antes de qualquer I/O (existente, não muda)
- Todas as invariantes de conservação existentes (RSV-020) permanecem: cada lado deve ter ao menos um valor efetivo; soma de itens/produtos/extraCharge/pagamentos por método = original
- `checkInNova` não influencia nenhuma validação de conservação — é puramente semântica de `checkedInAt`
- Mutação + 2 audits + `checkedInAt` na mesma transação (AD-002)
- `checkInNova=true` não bloqueia a divisão se a original já tiver `checkedInAt` — a original mantém o seu e a nova recebe `agora`

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Original já tem `checkedInAt` + `checkInNova=true` | Original mantém seu timestamp; nova recebe `agora` (pode ser timestamp diferente, posterior) |
| Reserva só-takeout (sem itens dine-in) + `checkInNova=true` | Backend grava `checkedInAt = agora` normalmente; UI do caixa exibirá `—` na coluna "Chegou?" (derivação de `hasDineIn` existente, não afetada) |
| Divisão via tela de reserva (sem `?de=caixa`) | `checkInNova` não enviado → comportamento BR-RSV-026 inalterado |
| Reserva indivisível → caixa clica em "Dividir" | Navega para `/dividir?de=caixa`; tela exibe banner "Reserva indivisível" existente |
| `checkInNova=true` + reserva já cancelada/inválida | Validações existentes (janela de edição, reserva não encontrada) retornam erro antes de tocar `checkedInAt` |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| Flag atômica vs. check-in separado (AD-029)? | **Flag atômica `checkInNova bool`** — honra BR-RSV-022 ("a divisão É o check-in") e mantém atomicidade AD-002 |
| UX: inline, tela dedicada, ou modal? | **Tela dedicada** — reaproveitamento da `/dividir` existente com parâmetro de contexto; menor superfície de manutenção |
| Parâmetro de contexto: flag, query param, ou path? | **Query param `?de=caixa`** — simples, sem mudança de rota, sem novo componente |
| Redirecionamento pós-split pelo caixa? | Volta para `/almoco/caixa`; a tabela já reflete via `onSnapshot` |
| Restrição por status de check-in da original? | Não — split disponível independente do estado; BR-RSV-022 não proíbe split de reserva já checked-in |
| `checkInNova` afeta validações de conservação? | Não — apenas semântica de `checkedInAt`, zero impacto na lógica de conservação |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (Caixa, `roles.almoco`)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada (Caixa = desktop, herdado da tela de caixa existente)
