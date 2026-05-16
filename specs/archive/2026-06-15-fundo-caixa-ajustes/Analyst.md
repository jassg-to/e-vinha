# Analyst: Fundo de Caixa — Acordeon + Inclusão do fundo inicial no final

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
> Iteração brownfield sobre a feature `fundo-caixa` (concluída e avaliada em 2026-06-14, eval em
> [specs/fundo-caixa/EvalReport.md](../fundo-caixa/EvalReport.md)). Delta em [Delta.md](Delta.md).

## Objetivo

**Escopo:** Large

Dois ajustes pedidos pela operadora do caixa (persona Caixa, desktop, papel `roles.almoco`) sobre o
painel de Fundo de Caixa já em produção:

1. **Tornar o painel ocultável (acordeon)** — a tela de caixa fica densa; o operador quer poder
   recolher o painel de Fundo de Caixa quando não está conciliando, para focar na tabela de reservas.
2. **Tornar explícito se o fundo final inclui o fundo inicial no cálculo da Diferença.** A fórmula
   atual (BR-ALM-CXA-015) sempre subtrai o fundo inicial do final, assumindo que a gaveta nunca foi
   esvaziada. Mas o fluxo real frequentemente é outro: o troco vem de outro caixa e é **devolvido em
   notas grandes antes da contagem final** — então, na contagem final, o fundo inicial **já não está**
   na gaveta. Nesse caso subtrair o inicial está errado; a Diferença correta é `final − Σ dinheiro`.

BRs tocadas: modifica **BR-ALM-CXA-015**; adiciona **BR-ALM-CXA-018** (proposta — flag de inclusão).
Canônico em [docs/business-rules/almoco-fraterno/caixa.md](../../docs/business-rules/almoco-fraterno/caixa.md).

## Escopo

**Incluído:**

- Painel de Fundo de Caixa recolhível (acordeon) na tela de caixa: cabeçalho clicável que expande/
  recolhe o corpo (contagens + Diferença). Default **expandido**.
- Uma opção (checkbox/toggle) por evento: **"O fundo final inclui o fundo inicial"**, que decide se o
  cálculo da Diferença subtrai ou não o fundo inicial.
- A escolha é **persistida no evento** e **auditada** (decisão da dona do domínio): reabrir o evento
  ou abrir em outro dispositivo reflete a mesma escolha, sincronizada em tempo real.
- Default da opção para evento ainda não configurado: **NÃO inclui** (Diferença = `final − Σ dinheiro`).
  Eventos existentes sem o campo são tratados como "não inclui" — sem migração de dados.
- Quando a opção está "não inclui", a Diferença fica disponível com **apenas a contagem final**; o
  fundo inicial permanece opcional (continua registrável como controle do troco) e não entra no cálculo.
- Componentes da Diferença adaptam-se à opção escolhida (rótulos refletem a fórmula em uso).

**Excluído (não-objetivos):**

- Mudança na contagem em si (`ContaDenominacoes`, denominações, totais) — inalterada.
- Persistência da Diferença — continua derivada/somente-leitura, nunca gravada (EVT-024).
- Persistência do estado do acordeon no backend — recolher/expandir é preferência local de UI, não
  vai para o Firestore nem gera audit.
- Conciliação de pagamentos não-dinheiro (Square, e-transfer) — segue fora da Diferença.
- Travar edição após fechamento, histórico de contagens, relatório/exportação, múltiplos eventos.
- Qualquer mudança no fluxo de pagamentos (`payments`).

## Comportamento

**Acordeon**

- Quando o operador abre a tela de caixa, o painel de Fundo de Caixa deve aparecer **expandido** por
  padrão.
- Quando o operador aciona o cabeçalho do painel, o sistema deve recolher (ocultar contagens +
  Diferença) ou re-expandir o corpo, sem perder rascunho de contagem em edição nem disparar escrita.
- O estado recolhido/expandido é preferência local do navegador; não é persistido no evento.

**Opção "fundo final inclui o fundo inicial"**

- Quando o operador abre a tela de caixa, o sistema deve exibir a opção com o valor persistido no
  evento (ou o default "não inclui" se o evento ainda não tem a escolha registrada).
- Quando o operador altera a opção, o sistema deve persistir a escolha no evento (com audit) e
  recalcular a Diferença exibida conforme a nova fórmula, sem recarregar a página.
- Quando a opção muda em outro dispositivo, a tela de caixa deve refletir a nova escolha e a nova
  Diferença em tempo real (via o store realtime de evento já presente).

**Cálculo da Diferença conforme a opção**

- Quando "inclui o fundo inicial" está ativo, a Diferença é `(total final − total inicial) − Σ
  dinheiro` e só está disponível com **inicial E final** contados.
- Quando "não inclui o fundo inicial" está ativo (default), a Diferença é `total final − Σ dinheiro`
  e está disponível com **apenas o final** contado; o inicial não entra no cálculo nem é exigido.
- Quando a Diferença é exatamente $0,00, o sistema deve sinalizar "confere".
- Quando a Diferença é diferente de $0,00, o sistema deve sinalizar para atenção, indicando **sobra**
  (físico maior que o esperado) ou **falta**, e exibir os componentes que produziram o valor.
- Quando a Diferença está indisponível (faltam contagens exigidas pela opção em vigor), o sistema deve
  deixar claro o que falta, em vez de exibir $0,00 real.
- Quando o sistema exibe os componentes da Diferença, os rótulos devem refletir a fórmula em uso:
  "inclui" → "Variação física (final − inicial)"; "não inclui" → "Fundo final".

## Regras e restrições

- Acesso: qualquer usuário com `roles.almoco` (sem subdivisão — BR-ACL-005). Persona Caixa é desktop.
- A escrita da opção passa pelo backend (cliente nunca escreve no Firestore). Validar `actorUID` via
  `middleware.UIDFromContext` antes de qualquer I/O.
- A mutação que grava a opção precisa de **audit no mesmo batch/transaction** — deve entrar pelo mesmo
  caminho atômico das contagens (PATCH dedicado de fundo de caixa, que já roda `RunTransaction` com
  audit), herdando o audit. Não criar caminho de escrita separado sem audit.
- A opção é um booleano persistido no evento. Ausência do campo (eventos antigos) ⇒ **não inclui**
  (`false`). Não há backfill/migração; a leitura trata ausente como `false`.
- A Diferença permanece **derivada/somente-leitura** — nunca persistida; sempre recalculada do estado
  corrente (contagens + opção + pagamentos) (EVT-024).
- A Diferença só considera pagamentos com `method = "dinheiro"`; Square e e-transfer são ignorados.
- O estado do acordeon não é estado de domínio: não persistir no Firestore, não auditar.
- Localização: CAD com ponto decimal (`$25.00`), datas ISO-8601, 24h, pt-BR.

## Edge cases

| Cenário | Comportamento esperado |
|----------|------------------------|
| Evento sem o campo de opção (dado existente) | Tratado como "não inclui"; Diferença = `final − Σ dinheiro`. |
| "Não inclui" + só final contado, inicial ausente | Diferença disponível (`final − Σ dinheiro`); inicial não exigido. |
| "Não inclui" + nenhum final contado | Diferença indisponível; UI deixa claro que falta o final. |
| "Inclui" + falta inicial ou final | Diferença parcial/indisponível; UI deixa claro o que falta. |
| Operador troca a opção com a tela aberta | Persiste no evento (audit) e Diferença recalcula em tempo real. |
| Opção trocada em outro dispositivo | Snapshot realtime reflete nova opção + nova Diferença. |
| Acordeon recolhido enquanto há rascunho de contagem em edição | Recolher não descarta rascunho; reexpandir mostra o rascunho preservado. |
| Pagamento em dinheiro muda com a tela aberta | Diferença recalcula em tempo real, conforme a opção em vigor. |
| Contagem com todas as quantidades em 0 | Contagem válida de total $0,00 (distinta de "não contado"). |

## Questões resolvidas

| Pergunta | Resposta |
|----------|----------|
| A opção é persistida ou só toggle de tela? | Persistida por evento, com audit (decisão da dona do domínio). |
| Default da opção para evento novo / dado antigo? | "Não inclui" (`false`); ausente ⇒ não inclui. |
| Com "não inclui", o fundo inicial é exigido para a Diferença? | Não — só o final basta. Inicial fica opcional/registrável. |
| Onde a opção é gravada? | Campo booleano no documento `Evento`, pelo PATCH dedicado de fundo de caixa (audit herdado). |
| A Diferença passa a ser persistida? | Não — segue derivada/somente-leitura. |
| O estado do acordeon é persistido? | Não — preferência local de UI; default expandido. |
| Como apresentar os componentes da Diferença em cada modo? | Rótulo "Variação física (final − inicial)" (inclui) vs "Fundo final" (não inclui). |
| Precisa de migração de dados dos eventos existentes? | Não — leitura trata ausente como "não inclui". |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (operadora do caixa, persona Caixa, `roles.almoco`)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada (Caixa = desktop)
