# Delta: catalogo-pessoas-crud (P9)

> Delta de especificação — o que muda em relação ao sistema atual.
> Brownfield: a mordida acrescenta verbos a um recurso existente e **move** uma tela que já existe.

## ADDED

- **Leitura de `Pessoa` por id.** Não existe hoje nenhum caminho de `pessoaId` → identidade. O
  catálogo só é legível por busca (`?nome=` / `?telefone=`), o que resolve "quem é a pessoa chamada
  X" mas nunca "quem é a pessoa cujo id é Y" — exatamente o que qualquer tela que parte de um
  vínculo precisa.
- **Edição de identidade de `Pessoa`.** Nome e telefone passam a ser corrigíveis, com `nameFold` e
  `phoneKey` recanonizados na mesma escrita.
- **Rejeição explícita de edição em tombstone.** Estado que hoje não pode ocorrer porque não há
  edição nenhuma; passa a precisar de regra.
- **Resolução de cadeia na leitura por id.** O `ResolveChain` da P6 existe e é usado no fluxo de
  autenticação; passa a servir também à leitura do catálogo, para que um id obsoleto guardado por
  outro documento não vire 404 mudo.
- **Tela de catálogo de Pessoas sob o módulo Membros**, separada das telas de filiação: busca →
  detalhe → correção, com a mesclagem embutida.
- **Auditoria de edição de `Pessoa`.** Hoje o catálogo audita criação e mesclagem; ganha o terceiro
  verbo.

## MODIFIED

- **`BR-ACL-018`** — o gate `requireCatalogo` cobre hoje **busca e criação**
  (`GET /pessoas?nome=`, `GET /pessoas?telefone=`, `POST /pessoas`) → passa a cobrir também
  **leitura por id e edição**. O conjunto de papéis autorizados (`atendimento` OU `membros` OU
  `almoco` OU `gestao`, qualquer valor) **não muda** — muda a lista de endpoints que a regra governa.
- **Superfície da mesclagem** — hoje é uma rota do painel admin (`/admin/pessoas`, guardada por
  `roles.gestao` no layout do módulo) → passa a ser uma seção da tela de catálogo sob Membros,
  com **guard próprio de `requireCatalogo`** na subrota e o acionamento condicionado a
  `roles.gestao`. O gate de servidor (`BR-ACL-019`) é o mesmo.
- **Alcance efetivo da mesclagem** — hoje qualquer `roles.gestao` chega à tela → **continua sendo
  qualquer `roles.gestao`**. Preservado de propósito: o guard próprio existe justamente para que a
  saída de `/admin/pessoas` não tire a ferramenta de uma admin só-`gestao`. Sem ele, herdando o
  layout de Membros, passaria a exigir `roles.gestao` **e** `roles.membros`.
- **Padrão de guard-por-layout** — hoje uniforme (`/membros/*` → `roles.membros`, `/admin/*` →
  `roles.gestao`, ambos via `$effect` + `if (!browser)` + `goto("/")` no `+layout.svelte`) → ganha
  a primeira exceção: uma subrota cujo guard **alarga** o do layout que a hospeda. **Este é o ponto
  de maior impacto do delta** e o que o Critic deve stress-testar primeiro — em especial a ordem de
  avaliação dos dois guards (layout e subrota rodam ambos; o do layout redirecionaria antes) e o
  `if (browser)` obrigatório em `goto()` dentro de efeito reativo (`AD-005`/`AD-006`), sob pena de
  quebrar o `vite build`.
- **`Pessoa` como registro write-once para identidade** → passa a ser editável em nome e telefone.
  `nicknames`, `uids`, `roles`, `createdAt`/`createdBy` e os campos de tombstone continuam fora de
  qualquer caminho de escrita por esta mordida.

## REMOVED

- **A rota `/admin/pessoas`** (624 linhas, `frontend/src/routes/(app)/admin/pessoas/+page.svelte`).
  Deletada, não redirecionada — decisão da dona. Link salvo quebra em 404. A funcionalidade não
  some: migra inteira para a tela nova.
- **Qualquer entrada de navegação que aponte para essa rota** no painel admin.
