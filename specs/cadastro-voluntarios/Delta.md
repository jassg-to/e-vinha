# Delta: Cadastro central de voluntários

> Delta de especificação: o que muda em relação ao sistema atual.
> O módulo é novo (greenfield). O Delta existe porque a feature mexe em regras de plataforma que
> já existem: o mapa de papéis, o gate do catálogo, a mesclagem e as personas.

## ADICIONADO

- **Módulo Voluntários**: registro central de voluntários ligado a `Pessoa`, com entrada pelas
  respostas do Google Form, conciliação com o catálogo, ciclo de status e pilares (ver
  `Analyst.md` §Comportamento). Regras novas em `docs/business-rules/voluntarios.md`, prefixo
  `BR-VOL`.
- **Chave nova no mapa `roles`** de `pessoas/{id}`: `roles.voluntarios: "secretario"`, com um
  valor só (Q2, decidido pela Liz). A delegação segue `BR-ACL-011`..`013` sem exceção, como
  `BR-ACL-017` já faz para `membros`.
- **Persona nova** em `docs/user-personas.md`: Secretaria de Voluntários (Governança), com
  dispositivo conforme a Q11.
- **Primeira leitura de planilha Google feita pelo servidor em execução.** Até hoje só o
  importador de linha de comando lê planilhas (`AD-058`/`AD-059`). A leitura é acionada pela
  Secretaria no módulo (Q1). A planilha de origem vira configuração por ambiente: produção lê a
  planilha real, e `test` lê uma cópia com dados fictícios (Q10).
- **Regra de consolidação na mesclagem de Pessoas**: quando as duas `Pessoa`s mescladas têm ficha de
  voluntário, as duas viram uma só, de forma análoga ao Membro (`BR-MBR-011`). O detalhe fica para a
  Fase 2.

## MODIFICADO

- **`BR-ACL-001` (estrutura de `roles`)**: o mapa lista quatro chaves (`gestao`, `almoco`,
  `atendimento`, `membros`) → passa a listar **cinco**, com a chave do módulo Voluntários.
  O texto do CLAUDE.md (§Convenções gerais, "Papéis") também lista os valores e precisa da mesma
  atualização.
- **`BR-ACL-018` (gate do catálogo de Pessoas)**: autoriza quem tem `roles.atendimento` OU
  `membros` OU `almoco` OU `gestao` → passa a autorizar **também** quem tem a chave do módulo
  Voluntários. A própria regra já prevê isso ("outros módulos que futuramente integrarem o catálogo
  ampliam este gate de novo"). Sem isso, a Secretaria com só o papel de Voluntários não conseguiria
  buscar nem criar a `Pessoa` na conciliação.
- **`BR-ACL-019` / mesclagem de Pessoas**: a varredura e a consolidação cobrem nove classes de
  referência → passam a cobrir também a **ficha de voluntário**. Se a consolidação de duas fichas
  vai exigir o papel de Voluntários do ator, como `membros == "secretario"` exige para Membro, é
  decisão da Fase 2, com o mesmo raciocínio do `BR-MBR-008`.
- **`roleRank` / `UnionRoles`** (ordem total por módulo, usada na mesclagem e no vínculo de login):
  conhece quatro módulos → precisa conhecer o novo. Como o módulo tem um valor só (Q2), a ordem é
  trivial. Se um segundo valor surgir no futuro, ele vai precisar de ordem total (ver `C-001` em
  STATE.md, razão 1).
- **ROADMAP**: o item "NOVOS MÓDULOS → Voluntários" sai do ROADMAP quando a feature fechar, e o
  DocuSign continua lá como pesquisa pendente (Q5).

## REMOVIDO

- Nada.
