# Delta: almoco-bugs (G2)

> Delta de especificação — o que muda em relação ao sistema atual.
> Brownfield: todos os sete itens modificam comportamento existente.

## ADICIONADO

- Telefone na folha de takeout (coluna/campo de telefone por pedido).
- Telefone + link de WhatsApp na listagem de reservas do evento (paridade com o Caixa).
- Invariante/armadilha: a UI sempre respeita o tema claro/escuro do usuário; proibido cor de
  fundo/texto fixa que ignore o tema. A registrar em `.claude/anti-patterns/` (e referenciar no
  self-reflection das telas que tocam cor).

## MODIFICADO

- **Totais de Reservas ao cancelar:** *hoje* os totais de "Carne/Vegana" no topo são carregados
  uma vez na montagem e ficam estáticos após cancelar uma reserva (a página não é realtime)
  → *novo* os totais são ressincronizados (refetch do evento) após o cancelamento bem-sucedido,
  refletindo a capacidade liberada sem refresh manual. A página permanece não-realtime.
- **Painel de Fundo de Caixa (cores):** *hoje* usa tokens `--md-sys-color-*` (inexistentes no
  projeto) com fallbacks fixos claros (`#f4f4f4`, `#fff`, `#000`), ficando ilegível no modo escuro
  → *novo* usa os tokens `--m3c-*` (canônicos, adaptam ao tema), legível em ambos os temas.
- **Linha "Novo pedido" walk-in no Caixa:** *hoje* nasce com 1 prato pré-preenchido
  (`tradicional/adulto/1`) → *novo* nasce sem pratos; "Adicionar" só habilita com ao menos 1
  prato ou produto.
- **Tipo de prato padrão e ordem dos seletores:** *hoje* a ordem exibida é `simples, tradicional,
  vegana` e o tipo semeado/padrão é `tradicional` → *novo* a ordem exibida é `tradicional, simples,
  vegana` e a opção padrão pré-selecionada é `simples`. Vale em todos os pontos que usam
  `ReservaItemsEditor` e em seeds de item (Caixa walk-in; demais conforme confirmação do bug 5).
- **Botões da tela de Divisão:** *hoje* o sucesso da divisão respeita `?de=caixa`, mas o botão
  "← Reservas" do cabeçalho e o "Cancelar" retornam sempre para Reservas → *novo* voltar/cancelar
  respeitam a origem (`Caixa` quando `?de=caixa`, Reservas caso contrário), incluindo o rótulo.

## REMOVIDO

- Nada removido. Nenhum requisito deixa de valer; apenas comportamentos defeituosos são corrigidos.
