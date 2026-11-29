# Delta: Telefone padronizado e busca pelos últimos dígitos

> Delta de especificação — o que muda em relação ao sistema atual.

## ADICIONADO

- Exibição formatada de telefone `+1`/`+55` (`+1 (AAA) PPP-NNNN`, `+55 (DD) 9NNNN-NNNN`, `+55 (DD) NNNN-NNNN`) em toda superfície que mostra o contato da Pessoa ou o telefone de filiação de Membros.
- Busca do `PessoaPicker` pelos últimos 4 ou mais dígitos do telefone, para entrada que não forma um número completo.
- Busca da lista de Membros por telefone (contato da Pessoa para todos; telefone de filiação só para secretário).
- Migração one-time (com dry-run, idempotente e auditada) que regrava em E.164 os contatos e telefones de filiação já gravados nos três ambientes.

- Omnibar no `PessoaPicker`, com passo de criação que abre Nome e Contato pré-preenchidos.

## MODIFICADO

- **`PessoaPicker` com dois campos (nome e contato) → caixa única** que classifica a entrada e busca por nome, contato, ou os dois quando a entrada é ambígua. As props `name`/`contact`/`pessoaId` e as telas consumidoras não mudam.

- **BR-AF-AGD-020 — contato gravado exatamente como veio** → contato que classifica como telefone **e** canoniza é gravado em E.164 puro. Os demais casos (telefone não canonizável, username, Instagram, livre) continuam gravados como vieram. A API continua aceitando qualquer string, sem validação nem recusa.
- **Quick fix 2026-09-23 (`CanonPhone` infere país) — "o contato cru continua gravado como veio; a inferência só vale para a chave"** → a inferência passa a valer também para o valor gravado.
- **Inferência de país, 11 dígitos sem `+` → sempre `+55`** → `+55`, exceto quando começa com `1` e o 3º dígito não é `9`, caso em que vira `+1`. Vale nos dois espelhos (Go e TypeScript).
- **`membros.telefone` gravado como veio** → mesma regra de normalização do contato da Pessoa.
- **`PessoaPicker`, saída do campo de contato com telefone canonizável → mostra E.164 puro** → mostra a forma formatada.
- **`PessoaPicker`, entrada de 4+ dígitos que não canoniza → sem resultado** → busca pelo final do número.
- **Busca da tabela do Caixa — substring do texto do contato** → termo só de dígitos casa pelos dígitos do contato, independentemente da formatação (alinhado com a lista de reservas).
- **Filtro da Recepção — só por nome** → nome, ou dígitos do contato da Pessoa.
- **Lista de Membros — busca só por nome** → nome, ou dígitos do telefone (com a visibilidade por papel).
- **Folha de take-out, coluna de contato (cabeçalho "Contato") — texto cru** → texto formatado.

- **Pessoa sintética do importador "Importação de dados reais (carga histórica)" → renomeada "Migrações de sistema"**, passando a ser o ator de audit também da migração de telefones. Audits antigos mantêm o nome histórico.

## REMOVIDO

- `GET /pessoas?nome=` e `GET /pessoas?contato=` (decisão da Liz, 2026-11-28): a busca passa a ser só `GET /pessoas?q=`. Único consumidor era o `PessoaPicker`.
