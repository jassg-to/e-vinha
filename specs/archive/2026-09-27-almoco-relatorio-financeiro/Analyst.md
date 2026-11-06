# Analyst: Relatório financeiro do Almoço (conferência pós-evento)

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
>
> **Insumo:** `specs/almoco-relatorio-financeiro/Rascunho.md` (commit `c949c9b`), usado **por inteiro** — o rascunho trata de um único assunto (o relatório financeiro do almoço); nada ficou de fora.
>
> **Revisão 2026-09-27:** a Liz respondeu Q1–Q9 e depois N1–N3 (tabela *Questões resolvidas*). Ela divergiu da proposta em **Q6** (incluir pendências) e em **Q9** (acrescentar a coluna Forma). Também reclassificou o escopo para **Large**. Nenhuma questão em aberto.

## Objetivo

**Escopo:** Large _(decisão da Liz, 2026-09-27 — ver abaixo)_

**Fluxo (Large, conforme a tabela de Auto-Sizing do `CLAUDE.md`):** `sdd-analista` → `sdd-arquiteto` → `sdd-critico` (mín. 2 rodadas — o antigo `sdd-fortalecer` foi fundido nele em 2026-10-08) → `sdd-codificador` → `sdd-avaliador`.

Depois de cada Almoço Fraterno, a equipe confere o dinheiro recebido em dois momentos diferentes:

1. **Dinheiro:** conferido **no mesmo dia**, para confirmar que o dinheiro que entrou e saiu da gaveta fecha com os pagamentos em dinheiro registrados.
2. **Square e e-transfer:** conferidos **alguns dias depois, na mesma semana**, comparando os nomes das transações do Square e do banco com os nomes registrados no e-vinha.

Além disso, a conferência precisa saber **quem ainda deve** (Q6).

Hoje não existe uma visão que liste os pagamentos de um evento agrupados por forma de pagamento. O Caixa mostra saldo por reserva, e a Diferença do fundo de caixa (BR-ALM-CXA-015) só dá o agregado do dinheiro. Sem essa lista, a conferência tem que ser montada à mão, reserva por reserva.

Quem usa: voluntários do Almoço (`roles.almoco`, sem subdivisão — BR-ACL-005), na persona **Caixa/tesoureiro**. É um documento **imprimível**, no mesmo estilo da folha de takeout (BR-ALM-CXA-007..011): folha standalone, sem navegação do app, para conferir com caneta.

**Por que Large:** pelos critérios técnicos o escopo caberia em Medium:
- nenhum dado novo: o A pagar (BR-ALM-RSV-009), o critério "Não pagos" do Caixa (A pagar > 0) e o fundo de caixa (BR-ALM-CXA-012..018) já existem;
- Q5 = não, então o modelo de pagamento não muda;
- só leitura, sem audit e sem mudança em regras de segurança;
- uma página de impressão nova no padrão da folha de takeout, mais dois pontos de entrada;
- cerca de 8–9 passos.

Mesmo assim, a Liz pediu **Large** para ter a rodada de Critic/Harden. É um relatório **financeiro**: um número errado (subtotal, Diferença ou pendência diferente do que o Caixa mostra) só aparece na conferência com o dinheiro real. Isso segue a regra "quando em dúvida, sobe".

## Escopo

**Incluído:**
- Uma folha imprimível, por evento, com:
  - **Pagamentos** agrupados em seções por forma de pagamento: Dinheiro → Square → E-transfer (BR-ALM-RSV-011). Uma linha por pagamento registrado, com as colunas **Nome · Valor · Forma · ✓**. A forma se repete em cada linha, mesmo dentro da seção (decisão Q9). O ✓ é uma caixa em branco para ticar à caneta (Q4).
  - **Fundo de caixa** no topo da seção Dinheiro: fundo inicial, fundo final, Σ dinheiro e Diferença, conforme BR-ALM-CXA-015/018 (Q3).
  - Subtotal por forma (valor e quantidade de pagamentos) e **total geral recebido**.
  - **Pendências** (Q6, N1–N3): no fim da folha, depois do total geral recebido, uma lista única com **todas** as reservas do evento com A pagar > 0. Colunas **Nome · Telefone · A pagar · Chegou? · ✓**, em ordem alfabética de nome, com o total pendente à parte.
- Seletor de evento. Por padrão abre no **evento mais recente com data até hoje**, e permite escolher **qualquer** evento, inclusive antigos, só para leitura (Q1).
- Ponto de entrada no hub do Almoço (card "Relatório financeiro", abre em aba nova) e link na tela do Caixa, ao lado do link da folha de takeout (Q8).
- Estilo de impressão sem a navegação do app (mesmo padrão da folha de takeout).

**Excluído (não-objetivos):**
- **Qualquer escrita.** O relatório não marca pagamento nem pendência como "conferido" no sistema (Q4), não edita, não estorna e não cobra.
- **Mudar o modelo de pagamento:** nada de data/hora, quem registrou ou nome do pagador (Q5 = não).
- **Integração com Square ou com o banco** (importar extrato, casar transações automaticamente). A conferência dos nomes continua manual.
- **Ação de cobrança:** enviar mensagem ou WhatsApp para quem deve, marcar pendência como perdoada ou baixar dívida. A lista de pendências só informa.
- **Tratar reserva cancelada com pagamento** (Q7 — aceito como está: o pagamento some junto com a reserva).
- Relatórios multi-evento, mensais ou anuais. Exportação CSV/planilha. Gráficos.
- Mudar a regra ou a tela do fundo de caixa: o relatório só **exibe** o que BR-ALM-CXA-015/018 já definem.
- Tempo real: é uma folha para imprimir, com carga única (como a folha de takeout).

## Comportamento

**Seleção de evento**
- Quando um voluntário do Almoço abre o relatório sem escolher evento, o sistema deve mostrar o evento mais recente cuja data é até hoje (fuso de Toronto, como o resto do Almoço).
- Quando o voluntário escolhe outro evento no seletor, o sistema deve mostrar o relatório desse evento, seja ele passado ou futuro.
- Quando não existe nenhum evento com data até hoje, o sistema deve abrir sem evento selecionado e pedir que se escolha um no seletor, sem mostrar erro.

**Pagamentos**
- O sistema deve mostrar os pagamentos do evento em três seções fixas, nesta ordem: Dinheiro, Square, E-transfer.
- Dentro de cada seção, cada pagamento registrado ocupa **uma linha**, com Nome (identidade da `Pessoa` vinculada à reserva), Valor (CAD), Forma e uma caixa ✓ em branco. As linhas ficam em ordem alfabética de nome.
- Quando uma reserva tem mais de um pagamento na mesma forma, cada um aparece em uma linha própria.
- Quando uma reserva tem pagamentos em mais de uma forma (BR-ALM-RSV-012), cada pagamento aparece na seção da sua forma. O mesmo nome pode aparecer em mais de uma seção.
- Cada seção deve terminar com o subtotal da forma (soma dos valores e quantidade de pagamentos). Depois das três seções, o relatório mostra o total geral recebido.
- Quando uma forma não tem nenhum pagamento no evento, a seção aparece assim mesmo, com "nenhum pagamento" e subtotal $0.00.

**Fundo de caixa (topo da seção Dinheiro)**
- O sistema deve mostrar o fundo inicial, o fundo final, o Σ dinheiro e a Diferença, com a mesma fórmula e a mesma opção `fundoFinalIncluiInicial` da tela do Caixa (BR-ALM-CXA-015/018). O valor tem que ser idêntico ao que o Caixa mostra para o mesmo evento.
- Quando uma contagem exigida pela fórmula não foi feita, o sistema deve mostrar "não contado" no lugar do total e da Diferença, e **não** $0.00 (mesma semântica "não contado ≠ zero" do Caixa).
- A Diferença deve ter indicação visual de "confere" ou "atenção" que continue legível impressa em preto e branco. Não pode depender só de cor.

**Pendências (Q6)**
- A seção de pendências deve ficar **no fim da folha**, depois do total geral recebido (N3).
- O sistema deve listar, numa **lista única**, **todas** as reservas do evento cujo A pagar (BR-ALM-RSV-009, já calculado para cada reserva) é **maior que zero**. É o mesmo critério do filtro "Não pagos" do Caixa (BR-ALM-CXA-006). Entram tanto quem chegou e não pagou tudo quanto quem nunca chegou ou não retirou o takeout (N1).
- Cada linha deve mostrar **Nome · Telefone · A pagar · Chegou? · ✓** (N2):
  - **Nome:** identidade da `Pessoa` vinculada.
  - **Telefone:** o contato da `Pessoa`. Fica em branco se não houver (BR-ALM-RSV-002).
  - **Chegou?:** sim ou não, conforme o check-in da reserva (BR-ALM-RSV-013). É o que distingue quem veio de quem nunca veio.
  - **✓:** caixa em branco para ticar à caneta.
- As linhas ficam em ordem alfabética de nome (N3).
- Reservas quitadas (A pagar = 0) e com pagamento a mais (A pagar < 0, doação implícita — BR-ALM-RSV-010) **não** aparecem nas pendências.
- A lista de pendências deve terminar com o **total pendente**. Esse total é mostrado **à parte** e **não** entra no total geral recebido (N3).
- Quando nenhuma reserva deve, a seção aparece com "nenhuma pendência" e total $0.00.

**Geral**
- O cabeçalho deve identificar o evento (data em formato pt-BR) e a data/hora em que o relatório foi gerado, porque ele reflete o estado **no momento em que foi aberto**.
- Quando o voluntário imprime, a página impressa deve sair sem a navegação do app e sem o seletor de evento, só com o relatório.
- Quando uma reserva tem vínculo com uma `Pessoa` que não resolve, a linha (de pagamento ou de pendência) aparece assim mesmo, com o placeholder de identidade ausente (BR-ALM-RSV-027, F3). O valor nunca some de um total por falta de nome.
- Quem não tem `roles.almoco` não deve conseguir abrir o relatório. Vale o mesmo guard de papel da folha de takeout.

## Regras e restrições

- Acesso: qualquer valor de `roles.almoco` (BR-ACL-005). Nenhuma permissão nova, nenhum papel novo. Sujeito resolvido por `uid → pessoaId → pessoas/{id}.roles`.
- Toda leitura que passa pelo backend valida o ator (`actorUID` via middleware) e a permissão antes de qualquer I/O no Firestore.
- Só leitura: sem mutação, portanto sem audit (AD-002 não se aplica). Consultar evento antigo **não** esbarra na janela de edição dos 3 eventos recentes (BR-ACL-014), porque essa janela governa edição.
- Valores em CAD, formato `$25.00` (BR-ALM-CXA-017). Soma exata em centavos: todo subtotal e total impresso tem que bater com a soma das linhas impressas.
- **Uma fonte da verdade por número.** O A pagar das pendências é o mesmo que o Caixa mostra (BR-ALM-RSV-009). A Diferença é a mesma que o Caixa mostra (BR-ALM-CXA-015). O relatório não pode ter uma fórmula própria que divirja das telas existentes.
- O relatório lista **pagamentos**, não A pagar: excesso pago entra pelo valor efetivamente pago.
- Nomes vêm da identidade resolvida da `Pessoa` (BR-ALM-RSV-027), inclusive atravessando cadeia de mesclagem. Nunca de um snapshot.
- Strings de UI em pt-BR. Rótulos das formas: "Dinheiro", "Square", "E-transfer".
- Dispositivo: **desktop + impressão** (persona Caixa é desktop; o artefato final é papel). Não precisa ser otimizado para celular, mas não pode quebrar se aberto num.

## Edge cases

| Cenário | Comportamento esperado |
|----------|------------------------|
| Evento sem nenhum pagamento | Três seções vazias ("nenhum pagamento"), subtotais e total $0.00. Pendências listam todo mundo que deve |
| Reserva com 2 pagamentos em dinheiro | Duas linhas na seção Dinheiro |
| Reserva paga parte em dinheiro, parte em Square | Uma linha em cada seção, mesmo nome |
| Reserva paga parcialmente | Seus pagamentos aparecem nas seções de forma **e** ela aparece nas pendências com o saldo restante |
| Reserva que pagou a mais (A pagar < 0) | Pagamentos aparecem pelo valor pago. **Não** aparece nas pendências |
| Reserva dividida (split) | Cada reserva resultante tem seus próprios pagamentos (conservados — BR-ALM-RSV-021) e seu próprio A pagar. Os dois lados podem ter o mesmo nome (BR-ALM-RSV-028) |
| Reserva cancelada que tinha pagamento | Some do relatório e da Σ dinheiro (Q7 — aceito como está) |
| Pagamento editado ou revogado depois de impresso | A folha impressa fica desatualizada. Reabrir gera o estado novo. O horário de geração no cabeçalho deixa isso visível |
| Takeout pago 1–2 dias depois do evento (BR-ALM-EVT-024) | Entra normalmente, sem corte de data. Enquanto não pagar, aparece nas pendências |
| Fundo final não contado | Fundo de caixa mostra "não contado" e a Diferença fica indisponível. O resto do relatório sai normal |
| `fundoFinalIncluiInicial = true` e fundo inicial não contado | Diferença indisponível ("não contado"), igual ao Caixa |
| Duas reservas no mesmo evento vinculadas à mesma `Pessoa` | Linhas separadas com o mesmo nome (estado legítimo — BR-ALM-RSV-027 merge / BR-ALM-RSV-028) |
| `Pessoa` vinculada não resolve | Linha com placeholder de identidade ausente, valor contado no total |
| Nome no extrato do banco diferente do nome da reserva | Resolvido à mão por quem confere. O pagamento não guarda nome do pagador (Q5 = não) |
| Evento futuro escolhido no seletor | Mostra normalmente (provavelmente com poucos pagamentos e muitas pendências) |
| Usuário sem `roles.almoco` | Não acessa (redirecionado como nas outras telas do Almoço) |
| Reserva que nunca veio / takeout não retirado, com A pagar > 0 | Entra nas pendências com "Chegou?" = não (N1) |
| Reserva que veio e pagou só parte | Entra nas pendências com "Chegou?" = sim e o saldo restante (N1) |
| `Pessoa` da pendência sem telefone | Coluna Telefone em branco. A linha continua lá |

## Questões resolvidas

| Pergunta | Resposta |
|----------|----------|
| O rascunho cobre mais de uma feature? | Não — só o relatório financeiro do almoço. Usado por inteiro |
| Quem acessa? | Qualquer `roles.almoco` (BR-ACL-005, sem subdivisão) |
| Precisa de audit? | Não — só leitura |
| Precisa de `onSnapshot`/tempo real? | Não — folha de impressão, carga única (como a folha de takeout) |
| Mobile ou desktop? | Desktop + impressão (persona Caixa) |
| Que dados o pagamento tem hoje? | Só `method` (`dinheiro`/`square`/`etransfer`) e `amount` (centavos). Sem data/hora, sem quem registrou, sem nome do pagador |
| Afeta `firestore.rules` / CORS? | Não previsto — só leitura sobre dado que o Almoço já lê |
| **Q1** Qual evento o relatório mostra? | Por padrão o evento mais recente com data até hoje, com seletor para qualquer outro evento, inclusive antigos _(Liz, 2026-09-27 — aceitou a proposta)_ |
| **Q2** Linha por pagamento ou por reserva? Ordem? | Uma linha por pagamento, em ordem alfabética de nome _(Liz — aceitou)_ |
| **Q3** Seção Dinheiro mostra fundo de caixa? | Sim: fundo inicial, fundo final, Σ dinheiro e Diferença (BR-ALM-CXA-015/018) _(Liz — aceitou)_ |
| **Q4** Coluna ✓ para ticar à mão? | Sim, caixa em branco no papel. Nada de "conferido" no sistema _(Liz — aceitou)_ |
| **Q5** Guardar mais dados do pagamento? | **Não** — o modelo de pagamento fica como está _(Liz — aceitou)_ |
| **Q6** Incluir quem ainda deve? | **Sim, incluir** _(Liz — **divergiu** da proposta, que era não incluir)_. Critério adotado: A pagar > 0, igual ao filtro "Não pagos" do Caixa. Detalhes em N1–N3 |
| **Q7** Reserva cancelada com pagamento some do relatório? | Aceitar como está _(Liz — aceitou)_ |
| **Q8** Onde fica o acesso? | Card "Relatório financeiro" no hub do Almoço (aba nova) + link no Caixa ao lado da folha de takeout _(Liz — aceitou)_ |
| **Q9** Colunas da linha de pagamento? | **Nome · Valor · Forma · ✓** — a Forma se repete em cada linha, mesmo dentro da seção agrupada _(Liz — **divergiu** da proposta, que era só Nome/Valor/✓)_ |
| **N1** Quem entra nas pendências? (nasceu da Q6) | **Todas** as reservas com A pagar > 0, numa lista só, com a coluna **Chegou?** para distinguir quem veio e não pagou tudo de quem nem chegou _(Liz — aceitou a proposta)_ |
| **N2** Colunas das pendências? | **Nome · Telefone · A pagar · Chegou? · ✓** _(Liz — aceitou)_ |
| **N3** Posição e ordem da seção de pendências? | No **fim da folha**, depois do total geral recebido, em ordem alfabética, com o total pendente à parte (sem somar ao recebido) _(Liz — aceitou)_ |
| Classificação de escopo | **Large** — a Liz quer a rodada de Critic/Harden, mesmo sem endpoint novo _(Liz, 2026-09-27)_ |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (Caixa/tesoureiro, `roles.almoco`, conferência pós-evento)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — Q1–Q9 e N1–N3 respondidas pela Liz (2026-09-27); nenhuma questão em aberto
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada (desktop + impressão)
