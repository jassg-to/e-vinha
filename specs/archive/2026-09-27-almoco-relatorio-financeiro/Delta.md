# Delta: Relatório financeiro do Almoço

> Delta de especificação — o que muda em relação ao sistema atual.
> A feature é quase toda nova (greenfield). Este delta existe só porque ela acrescenta pontos de entrada em telas que já existem. Nenhum comportamento existente muda.
>
> Revisão 2026-09-27: respostas Q1–Q9 e N1–N3 da Liz incorporadas. Escopo **Large** (decisão da Liz — ver `Analyst.md` §Objetivo).

## ADICIONADO

- Nova folha imprimível "Relatório financeiro" por evento (novas regras de negócio a registrar em `docs/business-rules/almoco-fraterno/caixa.md`, próximas BR-ALM-CXA livres), com:
  - pagamentos em seções Dinheiro → Square → E-transfer, uma linha por pagamento, colunas Nome · Valor · Forma · ✓ (Q2, Q4, Q9), subtotais e total geral recebido;
  - bloco de fundo de caixa no topo da seção Dinheiro, só exibindo o que BR-ALM-CXA-015/018 já definem (Q3);
  - seção de pendências no fim da folha: todas as reservas com A pagar > 0, numa lista só, com colunas Nome · Telefone · A pagar · Chegou? · ✓, em ordem alfabética, e total pendente à parte, fora do total recebido (Q6, N1–N3).
- Seletor de evento na folha: por padrão o evento mais recente com data até hoje, e qualquer evento pode ser escolhido, inclusive antigos (Q1).
- Card "Relatório financeiro" no hub do Almoço, abrindo em aba nova (Q8).
- Link para o relatório na tela do Caixa, ao lado do link da folha de takeout (Q8).

## MODIFICADO

- _(nenhum)_ — o modelo de pagamento (`method`, `amount`) fica como está (Q5 = não). O cálculo do A pagar (BR-ALM-RSV-009), a Diferença do fundo de caixa (BR-ALM-CXA-015/018), o filtro "Não pagos" do Caixa e a folha de takeout ficam inalterados. O relatório só **reusa** esses cálculos, sem redefini-los.

## REMOVIDO

- _(nenhum)_
