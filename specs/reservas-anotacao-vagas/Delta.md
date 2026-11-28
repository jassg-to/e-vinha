# Delta: Anotação da reserva, nova reserva vazia, vagas "N / M" busca nas Reservas e folha de take-out

> Delta de especificação — o que muda em relação ao sistema atual.

## ADICIONADO

- A reserva ganha uma anotação: texto livre, opcional, até 500 caracteres, sem espaços nas pontas. Reservas antigas valem como anotação vazia.
- Criar, editar e dividir reserva aceitam a anotação. Acima de 500 caracteres o servidor recusa com "A anotação pode ter no máximo 500 caracteres."
- A anotação aparece e é editável em Nova reserva, Edição, Divisão (cada lado), expansão de edição do Caixa e walk-in. Aparece (só leitura) no card da lista (inteira), na linha do Caixa e na Folha de takeout (só nas reservas já presentes).
- Mudar a anotação liga o "sujo" das edições (BR-ALM-RSV-030 e guardas do Caixa, BR-ALM-CXA-025).
- Estado "acabando" nos chips de vagas (restante > 0 e ≤ 10% da capacidade).
- Busca por nome e contato na lista de Reservas, no cliente, com estado vazio próprio.

## MODIFICADO

- **Chip de vagas `Carne N` / `Vegana N`, com etiqueta "esgotada" quando ≤ 0** → **`Carne N / M vagas`, com três estados: normal, acabando (≤10%), esgotada (≤0).** A conta não muda.
- **Nova reserva abre com 1 Simples·Adulto marcado** → **abre sem nenhum prato marcado.** "Criar reserva" continua exigindo pelo menos um prato ou produto.
- **Divisão copia pessoa, itens e pagamentos conforme a tela** → **também copia a anotação da original para os dois lados, editável antes de confirmar.**
- **Folha de takeout: totais por tipo num bloco acima da tabela** → **inline nos rótulos das colunas da tabela principal (`Tradicional ×30`).**
- **Folha de takeout: linhas em branco com altura própria, diferente das comuns** → **mesma altura das linhas comuns.**
- **Folha de takeout: célula `takeout-completo` mostra `N completa` ou `N [texto da nota]`** → **mostra só `N completa`**; a anotação da reserva é mostrada à parte.

## REMOVIDO

- O item padrão Simples·Adulto da Nova reserva.
- A observação por linha de prato (campo `notes` do item, botão "Obs." e campo de texto em todas as telas, texto de nota na Folha de takeout, regras de negócio correspondentes). Sem migração: não há dado a preservar.
