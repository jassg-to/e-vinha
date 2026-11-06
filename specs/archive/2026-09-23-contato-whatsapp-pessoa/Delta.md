# Delta: Contato de Pessoa e links de WhatsApp por username

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe apenas quando esta feature modifica comportamento existente.

Companion de [`Analyst.md`](Analyst.md). Fase 1.

## ADICIONADO

Requisitos inteiramente novos.

- **Link de WhatsApp por username.** O sistema passa a montar link de conversa a partir de um username de WhatsApp, além do link por número que já existe.
- **Reconhecimento de username pela gramática oficial.** Um contato que case 3–30 caracteres, minúsculas/dígitos/`.`/`_`, ao menos uma letra e sem espaços passa a ser reconhecido como username — com ou sem `@` na frente.
- **Marcador explícito de Instagram `ig:<handle>`.** Forma nova de indicar Instagram, já que o `@` deixa de servir para isso.
- **Campo `telefone` próprio do módulo Membros.** Dado de filiação, separado do contato da `Pessoa`, com a restrição de papel de `BR-MBR-009` (só `secretario` vê e edita) replicada integralmente. Vazio = "não informado", **sem** fallback para o contato da `Pessoa`.
- **Busca de catálogo alcançando username.** Hoje inexistente: uma `Pessoa` cujo contato é username não é encontrável por busca de contato. A busca passa a achá-la com ou sem `@` digitado. Preserva o curto-circuito que hoje impede varrer a coleção quando a entrada não é reconhecível, e não deve exigir índice composto (`AD-038`).

## MODIFICADO

Formato: **comportamento original** → **novo comportamento**.

- **`@handle` abre o Instagram** → **`@handle` abre o WhatsApp por username.** Mudança de significado de um prefixo já em uso. O valor gravado não muda; o destino do link muda. Ruptura conhecida, aceita no gate — ver *Consideração de rollout* no `Analyst.md`.
- **Instagram tem link automático pelo `@`** → **Instagram exige o marcador `ig:`**; sem marcador, não há link de Instagram.
- **Contato que começa com letra é texto livre, sem link** → **contato que começa com letra vira link de WhatsApp se casar a gramática de username**; o que não casa continua texto livre.
- **O dado básico de identidade da `Pessoa` é "nome + telefone"** → **"nome + contato"**, onde contato é telefone **ou** username. Semântica, rótulos pt-BR e textos de ajuda acompanham. O campo persistido continua string livre.
- **Caixa e lista de Reservas montam o link de WhatsApp por conta própria, só a partir de dígitos** → **passam a usar a mesma regra central de roteamento das demais telas.** Consequência prática: hoje essas duas telas não produzem link algum para `@handle` ou texto; passam a produzir link para username como o resto do sistema.
- **`Reserva.contact` documentado como "se preenchido, E.164"** → **documentado como string livre derivada do contato da `Pessoa`.** Correção de afirmação que já era falsa antes desta feature (`BR-AF-AGD-020` sempre permitiu não-telefone) e que fica ostensivamente falsa com username.
- **`BR-AF-AGD-020`** → tabela de roteamento reescrita (quatro destinos: WhatsApp por número, WhatsApp por username, Instagram por marcador, texto livre). A cláusula central — *a API não valida formato, aceita qualquer string* — **permanece intacta**.
- **`BR-MBR-007` / `BR-ACL-015`** ("`voluntario` vê nome, telefone, status e preferências") → redação passa a distinguir **contato da `Pessoa`** (o `voluntario` continua vendo, incondicional desde a P8) de **telefone de Membros** (o `voluntario` **não** vê). Não é regressão de acesso: é campo novo nascendo restrito.
- **`BR-MBR-008` / `BR-ACL-016`** ("`secretario` vê todos os campos e é o único que edita endereço e preferências") → passam a incluir o telefone de Membros no conjunto que só ele vê e edita.
- **`BR-MBR-009`** ("o campo restrito é `endereco`, e só ele") → passa a ser **`endereco` e o telefone de Membros**. A nota da P8 sobre `phone` ter saído do filtro **permanece válida e não é revertida**: ela trata do contato da `Pessoa`, servido por `GET /pessoas`; o campo novo vive em `membros/{id}`, que `GET /pessoas` não serve.
- **`BR-MBR-011`** (consolidação de `Membro` na mesclagem de duplicatas) → passa a precisar de regra de precedência para o telefone de Membros quando os dois lados o têm preenchido. Gate de `BR-ACL-019` inalterado.
- **`BR-AF-AGD-021`** ("autocomplete por nome ou telefone", servido por `GET /pessoas?nome=` e `GET /pessoas?telefone=`) → passa a cobrir **busca por contato**, incluindo username. A regra deixa de falar em "telefone" como se fosse o único conteúdo pesquisável do campo.

## REMOVIDO

Requisitos que não se aplicam mais.

- **A associação `@` → Instagram.** Deixa de existir como regra de roteamento; o `@` é reatribuído ao WhatsApp. O Instagram não é removido do sistema — muda de forma de indicação (`ig:`).
- **A premissa de que o contato de uma `Pessoa` é um telefone.** Deixa de valer em rótulos, textos de ajuda e semântica. Onde o telefone real continua necessário — filiação/ONCA — ele passa a ter campo próprio no módulo Membros, em vez de ser presumido do contato operacional.

### Explicitamente NÃO removido

Registrado porque são as confusões prováveis na Fase 2 e no Critic:

- A cláusula "a API não valida formato de contato" (`BR-AF-AGD-020`) **fica**.
- A heurística de inferência de país (`+1`/`+55`) e o aviso para outros códigos **ficam**, sem alteração.
- O ícone genérico (`chat`/`forum`) dos links de contato **fica** — WhatsApp e Instagram não são glifos do Material Symbols.
- A visibilidade **incondicional** do contato da `Pessoa` a qualquer chamador do catálogo (`BR-ACL-018`, nota P8 de `BR-MBR-009`) **fica**. Esta feature não fecha `GET /pessoas`.
- `endereco` como campo restrito **fica**, com a mesma mecânica.
- O campo persistido continua **string livre** — nenhum tipo estruturado com discriminador.
