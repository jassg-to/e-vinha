# Analyst: Fundo de Caixa

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Medium

Fechar o Almoço Fraterno do ponto de vista do dinheiro físico. O operador do caixa (persona
Caixa, desktop, papel `roles.almoco`) precisa conciliar a gaveta de dinheiro do dia: na abertura
conta o troco inicial, no fechamento conta o caixa, e confere se a variação física de cédulas e
moedas bate com a soma dos pagamentos registrados em dinheiro. É a última peça operacional do
módulo Almoço (#7 do ROADMAP).

BRs: BR-ALM-CXA-012..017.

## Escopo

**Incluído:**

- Registro de duas contagens físicas de dinheiro por evento: **fundo inicial** (troco antes do
  evento) e **fundo final** (encerramento) — BR-CXA-012.
- Cada contagem é uma `ContaDenominacoes`: número de cédulas/moedas por uma das 10 denominações
  CAD (`c100, c50, c20, c10, c5, c2, c1, c025, c010, c005`) — BR-CXA-013.
- Total de uma contagem derivado das quantidades × denominação — BR-CXA-014.
- **Diferença do caixa** = `(total final − total inicial) − Σ pagamentos com method = "dinheiro"
  de todas as reservas do evento` — BR-CXA-015.
- Diferença atualiza em tempo real conforme pagamentos em dinheiro mudam ao longo do dia
  (reaproveita o store realtime de reservas + evento já presente na tela de caixa).
- Indicador visual da Diferença: estado "confere" quando $0,00; estado de atenção quando ≠ 0,
  mostrando **direção** (sobra × falta) e os **componentes** da conta (físico esperado vs Σ
  dinheiro) para o operador do caixa reconciliar — BR-CXA-016, estendido por decisão do usuário.
- Toda a interação (contar inicial, contar final, ver Diferença) vive na **tela de caixa**.
- Localização CAD / ISO-8601 / 24h / pt-BR — BR-CXA-017.

**Excluído (não-objetivos):**

- Conciliação de pagamentos não-dinheiro (Square, e-transfer) — fora da Diferença por definição
  do BR-CXA-015; só o dinheiro físico é conferido contra contagem.
- Histórico/versionamento de contagens (quem contou, quantas vezes) além do audit já gravado na
  mutação do evento — não há tela de auditoria nesta mordida.
- Bloqueio temporal de edição (travar contagem após encerrar) — as contagens permanecem
  editáveis; recontar é uma operação legítima.
- Relatório/exportação de fechamento, fechamento de múltiplos eventos, ou conciliação entre dias.
- Qualquer mudança no fluxo de pagamentos existente (registro/edição/revogação de `payments`).

## Comportamento

- Quando o operador do caixa abre a tela de caixa de um evento, o sistema deve exibir as contagens de
  fundo inicial e final já registradas (ou estado vazio/não-contado) e a Diferença corrente.
- Quando o operador do caixa insere ou altera as quantidades por denominação de uma contagem e confirma,
  o sistema deve persistir aquela contagem no evento e refletir o novo total.
- Quando o sistema exibe uma contagem, deve mostrar o total derivado das quantidades (não um valor
  digitado livremente).
- Quando qualquer pagamento em dinheiro de qualquer reserva do evento muda (registrado, editado,
  revogado, check-in/split que mova pagamento), o sistema deve recalcular a Diferença exibida sem
  recarregar a página.
- Quando a Diferença é exatamente $0,00, o sistema deve sinalizar visualmente "confere".
- Quando a Diferença é diferente de $0,00, o sistema deve sinalizá-la para atenção, indicando se é
  **sobra** (dinheiro físico maior que o esperado) ou **falta**, e exibir os componentes
  (variação física esperada e Σ pagamentos em dinheiro) que produziram o valor.
- Quando uma contagem ainda não foi feita (inicial e/ou final ausente), o sistema deve deixar
  claro que a Diferença é parcial/indisponível em vez de tratar contagem ausente como $0,00 real.

## Regras e restrições

- Acesso: qualquer usuário com `roles.almoco` (sem subdivisão — BR-ACL-005). Persona Caixa é
  desktop.
- A escrita das contagens passa pelo backend (cliente nunca escreve no Firestore). Validar
  `actorUID` via `middleware.UIDFromContext` antes de qualquer I/O.
- A mutação que grava uma contagem precisa de **audit no mesmo batch/transaction** — a edição do
  evento já roda em transação com audit ([service.go:285](../../backend/internal/almoco/service.go#L285)),
  então as contagens devem entrar por esse mesmo caminho e herdar o audit. Não criar caminho de
  escrita separado sem audit.
- Quantidades de denominação são inteiros ≥ 0. Nenhuma quantidade pode ser negativa.
- Valores monetários em centavos de CAD (int), consistente com `Payment.Amount` e demais campos
  de preço. O total de uma contagem é derivado, nunca armazenado como verdade primária editável.
- A Diferença é **derivada/somente-leitura** — nunca persistida; sempre recalculada do estado
  corrente (contagens do evento + pagamentos das reservas) para não enganar com valor parado
  (EVT-024).
- A Diferença só considera pagamentos com `method = "dinheiro"`; Square e e-transfer são ignorados.
- Localização: separador decimal por ponto (`$25.00`), datas ISO-8601, 24h, dias/meses em pt-BR.

## Edge cases

| Cenário | Comportamento esperado |
|----------|------------------------|
| Nenhuma contagem feita | Diferença indisponível/parcial; não tratar contagem ausente como zero. |
| Só inicial contado, final não | Diferença parcial/indisponível; UI deixa claro o que falta. |
| Contagem com todas as quantidades em 0 | Contagem válida de total $0,00 (distinta de "não contado"). |
| Pagamento em dinheiro muda com a tela aberta | Diferença recalcula em tempo real via store. |
| Diferença > 0 (sobra física) | Atenção, rotulado "sobra", com componentes. |
| Diferença < 0 (falta física) | Atenção, rotulado "falta", com componentes. |
| Dois dispositivos editando a contagem | Última escrita confirmada vence; sem corrupção de dados (detalhe de concorrência é decisão de Fase 2). |
| Reservas sem nenhum pagamento em dinheiro | Σ dinheiro = $0,00; Diferença = variação física pura. |
| Quantidade negativa enviada | Rejeição (400) — quantidades são ≥ 0. |

## Questões resolvidas

| Pergunta | Resposta |
|----------|----------|
| Onde o operador do caixa conta e vê a Diferença? | Tudo na tela de caixa (reaproveita stores realtime de evento + reservas). |
| Como apresentar Diferença não-zero? | Direção (sobra/falta) + componentes (físico esperado vs Σ dinheiro), além do indicador zero × não-zero do BR-016. |
| Onde as contagens são persistidas? | Dois campos `ContaDenominacoes` no documento `Evento`, gravados pelo caminho de edição de evento já existente (audit herdado). |
| Representação monetária? | Centavos de CAD (int) por denominação como contagem; total derivado. |
| Quem pode contar? | Qualquer `roles.almoco` (BR-ACL-005). |
| Contagem ausente conta como zero? | Não — ausente ≠ $0,00; Diferença vira parcial/indisponível. |
| Diferença é persistida? | Não — derivada/somente-leitura, recalculada do estado corrente. |
| Travar edição após fechamento? | Não nesta mordida — recontar é legítimo. |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (operador do caixa, persona Caixa, `roles.almoco`)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada (Caixa = desktop)
