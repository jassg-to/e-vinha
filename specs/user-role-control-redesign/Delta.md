# Delta: Reelaboração do UserRoleControl

> Delta de especificação — o que muda em relação ao sistema atual.
> Brownfield: substitui a superfície de atribuição de papéis do painel `/admin`.
> Nenhuma linha deste delta toca o backend, o contrato da API ou as BR-ACL.

## ADICIONADO

- **Registro único de módulos no frontend** — enumeração com chave, rótulo pt-BR e valores possíveis
  (com rótulos). Fonte de verdade para o editor de papéis, o resumo por pessoa, os chips de filtro da
  toolbar e os testes. Hoje não existe: a lista dos quatro módulos está escrita à mão em ~6 pontos.
- **Ação de adicionar módulo** ("+") por pessoa, oferecendo os módulos que ela ainda não tem **e**
  que o operador pode conceder, com módulo e valor escolhidos de uma só vez. Não existe hoje —
  conceder é sempre tocar num chip que já estava na tela.
- **Escolha explícita de valor por módulo**, aberta a partir do chip do módulo, com o valor atual
  marcado e a ação "remover acesso" listada. Substitui a revogação implícita por segundo toque.
- **Estado "aguardando acesso" explícito** para pessoa com `roles = {}` — hoje o sinal é apenas
  `opacity: 0.55` na linha mais um ícone `schedule` junto ao nome, com quatro grupos de chips vazios
  ocupando a área de edição.
- **Tratamento de módulo desconhecido pelo registro** (chave presente em `roles` que o frontend não
  conhece): chip com a chave crua, inerte, nunca omitido. Hoje o módulo simplesmente não aparece,
  porque a UI só desenha os quatro que estão hardcoded.
- **Smoke e2e da matriz de papéis** — conceder e revogar pela UI com asserção de persistência. Não
  existe hoje: `/admin` só tem e2e de guarda de rota (`smoke.test.ts`) e de vínculo de login
  (`vinculo.test.ts`); o caminho de mutação de papel nunca foi exercitado no browser (AD-023, L-001).

## MODIFICADO

- **Quais módulos aparecem por pessoa:** *todos os módulos, sempre, com chips vazios para os não
  atribuídos* → **apenas os módulos em que a pessoa tem papel**, mais a ação de adicionar.
- **Layout desktop:** *`<table>` com uma coluna por módulo (`AdminUserRow`), cabeçalhos "Pessoa /
  Almoço / Atendimento / Gestão / Membros"* → **a mesma lista responsiva do mobile**, com densidade
  ajustada por CSS.
- **Layout mobile:** *card com toggle de expandir/recolher revelando um grid 2×2 de módulos
  (`AdminUserCard` + `UserRoleControl`)* → **linha com os chips dos papéis atribuídos visíveis
  diretamente**, sem passo de expansão para ler o acesso de alguém.
- **Como se concede um papel:** *tocar num chip de valor que já estava na tela* → **abrir a ação de
  adicionar e escolher módulo+valor**.
- **Como se revoga um papel:** *tocar de novo no chip ativo (comportamento não descoberto até se ler
  a dica no rodapé da página)* → **ação "remover acesso" nomeada, dentro da escolha do módulo**.
- **Como se altera o valor de um papel existente:** *tocar no outro chip do mesmo grupo* → **abrir a
  escolha do módulo e escolher o outro valor**; escolher o valor atual passa a ser no-op explícito
  (hoje tocar no chip ativo revoga).
- **Fiação de callbacks:** *quatro props por módulo (`onAlmocoChange`, `onAtendimentoChange`,
  `onGestaoChange`, `onMembrosChange`) atravessando página → card/row → controle, e quatro funções
  quase idênticas em `admin/+page.svelte`* → **um callback `(pessoaId, módulo, valor)` e um handler
  único**.
- **Chips de filtro da toolbar:** *enumerados à mão (`FILTERS`) e filtrados por um `switch` com um
  ramo por módulo* → **derivados do registro**, mantendo "Todos", "Ativos" e "Aguardando".
- **Resumo de papéis ativos por pessoa:** *lista de valores concatenada com `·`, sem dizer de que
  módulo cada valor é (`"voluntario · admin"`)* → **os próprios chips identificam módulo e valor**.
- **Ordem de exibição dos papéis:** *ordem fixa mas hardcoded em cada componente, e no resumo do card
  dependente da ordem em que os `if` foram escritos* → **a ordem do registro**, uma vez só.
- **Documentação:** a linha de `UserRoleControl` em `docs/ux/component-inventory.md` e na tabela de
  primitivas de `.claude/conventions/frontend-svelte.md` §8 (que ainda lista props `user, viewerRoles,
  canEdit, onAlmocoChange, onAtendimentoChange, onGestaoChange` — desatualizada desde a M1, sem
  Membros e com `user` em vez de `pessoa`) passa a descrever o componente novo.

## REMOVIDO

- **A tabela do desktop com uma coluna por módulo** — a estrutura que não escala. `AdminUserRow`
  deixa de existir.
- **O card mobile separado com toggle de expandir/recolher** — `AdminUserCard` deixa de existir na
  forma atual; a duplicação de duas árvores de componentes para a mesma informação acaba.
- **O grid 2×2 de módulos sempre visíveis** (`UserRoleControl` na forma atual), paliativo declarado
  da M1.
- **A revogação por segundo toque no chip ativo** e a dica de rodapé que a explicava ("Clique num
  papel para conceder acesso · Clique novamente para revogar") — a ação passa a ser nomeada.
- **Os quatro callbacks por módulo** e as quatro funções `on<Módulo>Change` de `admin/+page.svelte`.
- **A enumeração manual dos quatro módulos** em cada um dos ~6 pontos do frontend.

## NÃO MUDA (fronteira explícita)

Registrado porque a tentação de "já que estamos aqui" é real e o Critic precisa poder verificar:

- `PATCH /api/v1/pessoas/{pessoaId}/roles` — rota, payload (`json.RawMessage` por módulo, `null`
  remove, ausente é no-op), respostas e códigos de erro.
- `RolesPayload` em `backend/internal/admin/types.go` e o seu espelho em `frontend/src/lib/types.ts`.
- O gate de permissão do backend, a proteção da última admin (BR-ACL-010) e o formato das entradas de
  audit.
- `canEditModule` em `frontend/src/lib/admin.ts` — a regra de delegação no cliente permanece nessa
  única cópia.
- `PessoaUsuarioCard`, `VinculoLoginDialog` e todo o fluxo de vínculo/desvínculo de login: mesmos
  props, mesmo comportamento, apenas reposicionados dentro do layout novo.
- A tela `/admin/auditoria`.
- A ausência de realtime na lista do admin (continua refetch, sem `onSnapshot`).
