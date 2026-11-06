# Delta: membros-anuais

> Delta de especificação — o que muda em relação ao sistema atual.
> O módulo Membros é greenfield; este delta cobre o que a mordida **modifica** no
> sistema existente: o modelo de controle de acesso, o painel de gestão e o nav hub.

## ADICIONADO

- Módulo **Membros** (novo, separado de Almoço/Atendimento/Gestão): entidade Membro
  vinculada a `Pessoa` (P1), renovações por ano-calendário, listagem com status derivado.
- Chave **`roles.membros`** no mapa `roles` de `users/{uid}`, com valores
  `"voluntario" | "secretario"`.
- Família de regras **BR-MBR** (novo doc `docs/business-rules/membros.md`).
- Entrada **Membros** no nav hub para usuários com `roles.membros`.
- Primeiro caso de **visibilidade por campo/papel dentro de um módulo** — padrão novo no
  sistema (filtro de campos na resposta da API por endpoint, conforme papel).

## MODIFICADO

- **BR-ACL-001** (estrutura do mapa `roles` com `gestao`/`almoco`/`atendimento`) →
  ganha a chave `membros?: "voluntario" | "secretario"`. `docs/business-rules/controle-de-acesso.md`
  é atualizado, incluindo seção do módulo Membros com a semântica dos dois papéis.
- **Premissa "ACL é módulo-inteiro"** (todo papel de módulo vê tudo que o módulo expõe) →
  passa a existir módulo com **dois níveis internos**: `voluntario` vê subconjunto de campos,
  cadastra membros e registra renovações; `secretario` vê tudo e detém edição e exclusão.
  Os módulos existentes não mudam.
- **Painel de gestão — atribuição de papéis** (hoje oferece `gestao`/`almoco`/`atendimento`) →
  passa a oferecer também o módulo Membros com os valores `voluntario`/`secretario`, sob as
  mesmas regras de delegação (BR-ACL-009..013, inalteradas).
- **Nav hub** (hoje roteia para Almoço/Atendimento/Gestão conforme `roles`) →
  passa a exibir também a entrada Membros quando `roles.membros` presente.
- **`docs/user-personas.md`** → ganha as personas operadoras do módulo Membros
  (voluntario e secretario).

## REMOVIDO

- Nada. Nenhum comportamento existente deixa de valer; os papéis e módulos atuais ficam
  intactos.
