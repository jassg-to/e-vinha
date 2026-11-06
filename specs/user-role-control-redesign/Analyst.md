# Analyst: Reelaboração do UserRoleControl — superfície de atribuição de papéis

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
> Mordida do [ROADMAP](../ROADMAP.md) §PLATAFORMA → "Reelaboração do UserRoleControl".

## Objetivo

**Escopo:** Medium

O painel administrativo (`/admin`) é onde admin e delegador concedem e revogam papéis. A superfície
atual foi desenhada para **três** módulos e hoje carrega **quatro**; a visão da dona é de **≥10 no
longo prazo**. Ela não escala em duas frentes simultâneas:

- **Custo por linha cresce com o número de módulos, não com o que a pessoa tem.** Desktop é uma
  `<table>` com **uma coluna por módulo** (`AdminUserRow`) — 10 módulos = 11 colunas. Mobile é um
  card com grid 2×2 (`UserRoleControl`) que exibe **todos** os módulos mesmo quando a pessoa não tem
  papel em nenhum — 10 módulos = 5 linhas de chips por pessoa, quase todas vazias. O audit UX já
  marcou densidade inviável no mobile com **3** módulos (ADM1, `docs/ux/audit-findings.md`), e a M1
  (`membros-anuais`) acrescentou o quarto declarando o grid 2×2 explicitamente **paliativo**, com o
  redesign remetido a esta mordida (`specs/archive/2026-07-23-membros-anuais/Architect.md` §7).
- **Custo de acrescentar um módulo cresce no código.** A lista dos quatro módulos está escrita à mão
  em ~6 lugares no frontend: `UserRoleControl` (rótulos + opções + 4 `canEdit`), `AdminUserRow`
  (4 colunas + 4 `canEdit`), `AdminUserCard` (resumo de papéis ativos), `admin/+page.svelte`
  (4 handlers quase idênticos, 4 cabeçalhos de tabela, 4 chips de filtro, 4 ramos do `displayed`).

A necessidade servida é a de **quem administra acesso** (`roles.gestao = "admin"` ou `"delegador"`,
BR-ACL-009..013): ver rapidamente o que cada pessoa pode fazer, conceder acesso a uma voluntária
recém-chegada e revogar acesso, numa lista que continue utilizável no telemóvel quando houver dez
módulos e dezenas de pessoas.

**Nada de semântica muda.** Nenhuma BR-ACL é tocada, nenhum papel novo existe, o contrato da API
fica idêntico. Esta mordida é inteiramente de superfície e de escalabilidade do frontend.

## Escopo

**Incluído:**

1. **Registro único de módulos no frontend** — uma enumeração só, com chave do módulo, rótulo em
   pt-BR, e os valores possíveis com os respectivos rótulos. Passa a ser a fonte de verdade para o
   editor de papéis, o resumo por pessoa, os chips de filtro da toolbar e os testes.
2. **Nova superfície de atribuição, inline na lista:** por pessoa, exibir **apenas os módulos em que
   ela tem papel**, cada um como um chip que identifica módulo e valor; mais um chip de **adicionar
   módulo**.
3. **Modelo de interação em dois toques:** acionar o chip de um módulo atribuído abre a escolha entre
   os valores daquele módulo (com o atual marcado) e a ação de **remover o acesso**; acionar o chip
   de adicionar abre a escolha entre os módulos que a pessoa **ainda não tem** e que o operador
   **pode conceder**, já com o valor a conceder na mesma escolha.
4. **Unificação dos dois layouts num só.** A tabela desktop com uma coluna por módulo deixa de
   existir; desktop e mobile passam a usar **a mesma lista responsiva**, com diferenças apenas de
   densidade (CSS), não de árvore de componentes. `AdminUserRow` e `AdminUserCard` deixam de existir
   na forma atual.
5. **Colapso da fiação de callbacks:** um único callback `(pessoaId, módulo, valor)` no lugar dos
   quatro por módulo, e um único handler em `admin/+page.svelte` no lugar das quatro funções
   idênticas.
6. **Chips de filtro da toolbar derivados do registro** (hoje enumerados à mão junto com "Todos",
   "Ativos" e "Aguardando").
7. **Estados explícitos:** pessoa sem nenhum papel (aguardando aprovação) e módulo atribuído que o
   operador não tem permissão para alterar (visível, legível, inerte).
8. **Testes:** unit Vitest do componente novo (incluindo a matriz de permissão admin × delegador) e
   o **primeiro smoke e2e de mutação da matriz de papéis** — hoje `/admin` só tem cobertura de guarda
   de rota (`smoke.test.ts`) e de vínculo de login (`vinculo.test.ts`); conceder e revogar papel pela
   UI nunca foi exercitado no browser, o que é exatamente o buraco que AD-023 / L-001 existem para
   fechar.
9. **Documentação de acompanhamento no mesmo passo:** `docs/ux/component-inventory.md` e a tabela de
   primitivas em `.claude/conventions/frontend-svelte.md` §8 (que ainda descreve `UserRoleControl`
   com os props antigos e sem o módulo Membros).
10. **Subset de Material Symbols** em `frontend/src/app.html`, se algum ícone novo entrar.

**Excluído (não-objetivos):**

- **Qualquer mudança no backend.** `RolesPayload`, o gate de permissão, o formato do audit e as
  BR-ACL ficam exatamente como estão. **Consequência assumida e registrada:** como `RolesPayload` é
  um struct Go de quatro campos fixos, acrescentar um módulo novo vai continuar exigindo mexer no
  backend (campo do struct + validação). O que esta mordida entrega é reduzir o custo **no frontend**
  de ~6 pontos para 1. Tornar o payload um mapa genérico é mordida separada, se e quando a dona
  quiser.
- **Acrescentar um módulo novo de verdade.** O redesign é exercitado com os quatro que existem.
- **Agrupamento, busca ou hierarquia de módulos** — nem nos filtros da toolbar, nem no menu de
  adicionar. Revisitar quando o registro passar de ~7 entradas.
- **Dialog ou página dedicada de edição por pessoa.** Avaliada e descartada (ver *Questões
  resolvidas*).
- **Busca de pessoa por nome, paginação e ordenação** da lista do admin. É o eixo "usuários", não o
  eixo "módulos"; a lista continua com os filtros que já tem.
- **Edição em lote** (selecionar várias pessoas e aplicar um papel).
- **Vínculo de login.** `PessoaUsuarioCard` / `VinculoLoginDialog` continuam como estão; apenas são
  reposicionados dentro do layout novo, sem mudança de comportamento nem de props.
- **Realtime da lista.** Continua refetch/atualização a partir da resposta da própria mutação, como
  hoje — sem `onSnapshot` na lista do admin.
- **Tela de auditoria** (`/admin/auditoria`) e o formato das entradas de audit.
- **Confirmação destrutiva ao revogar** (ver *Questões resolvidas*).

## Comportamento

### Lista

- Quando a página `/admin` carrega, o sistema deve exibir uma lista única de pessoas, renderizada
  pelo **mesmo componente** em qualquer largura de tela.
- Quando a viewport é estreita, a lista deve permanecer legível **sem rolagem horizontal**.
- Quando uma pessoa tem mais de um login vinculado, o sistema deve continuar avisando que os papéis
  valem para todos os logins dela.
- Quando o operador filtra por um módulo, as opções de filtro devem ser exatamente os módulos do
  registro, mais "Todos", "Ativos" e "Aguardando".

### Chips de papel

- Quando uma pessoa tem papel num módulo, o sistema deve exibir um chip que identifica **módulo e
  valor** em pt-BR (ex.: "Almoço · voluntário").
- Quando uma pessoa **não** tem papel num módulo, o sistema **não** deve exibir nada referente a esse
  módulo na linha dela.
- Quando uma pessoa não tem nenhum papel, o sistema deve indicar explicitamente que ela está
  aguardando acesso, e ainda assim oferecer a ação de conceder.
- A ordem dos chips deve ser **estável** — a ordem do registro, não a ordem das chaves no mapa
  `roles` — para que a linha não se reorganize a cada mutação.

### Edição

- Quando o operador aciona o chip de um módulo que pode editar, o sistema deve oferecer os valores
  possíveis daquele módulo, indicando qual é o atual, mais a ação de **remover o acesso**.
- Quando o operador escolhe um valor diferente do atual, o sistema deve solicitar a alteração ao
  servidor e refletir o estado devolvido por ele.
- Quando o operador escolhe o valor que já está em vigor, o sistema **não** deve solicitar nada — sem
  requisição, sem entrada de audit.
- Quando o operador aciona remover, o sistema deve solicitar a remoção daquele módulo.
- Quando o operador aciona o chip de adicionar, o sistema deve oferecer os módulos que a pessoa ainda
  não tem **e** que o operador pode conceder, de modo que **uma única escolha** conceda módulo e
  valor de uma vez.
- Quando não resta nenhum módulo que o operador possa conceder àquela pessoa, o chip de adicionar não
  deve convidar a uma ação impossível.
- Cada interação deve produzir **uma** mutação, de **um** módulo — nunca acumular alterações para
  gravar depois.

### Permissão (defesa em profundidade — espelha BR-ACL-009..013)

- Quando o operador não tem permissão para alterar um módulo que a pessoa já tem, o chip deve
  aparecer, legível, **sem oferecer ação**.
- Quando o operador é delegador, o módulo `gestao` nunca deve aparecer entre os concedíveis; se a
  pessoa-alvo o tiver, ele o vê sem poder alterá-lo.
- Quando o operador é delegador, apenas módulos que ele próprio possui devem aparecer entre os
  concedíveis.

### Erro

- Quando o servidor rejeita a mutação, o sistema deve exibir a mensagem devolvida pela API e manter
  o estado exibido igual ao do servidor — o chip nunca deve ficar mostrando um valor que não foi
  aceite.

### Acessibilidade e toque

- Todo alvo acionável deve ter área mínima tocável de **44px**.
- Todo chip e toda escolha devem ser operáveis por teclado e anunciar módulo + valor atual a leitor
  de tela.
- Quando uma escolha está aberta, ela deve fechar com `Esc` e devolver o foco ao chip que a abriu.

## Regras e restrições

- **Contrato inalterado:** `PATCH /api/v1/pessoas/{pessoaId}/roles`, uma chave por módulo, `null`
  remove, chave ausente é no-op (AD-003). _Nota: o bloco do ROADMAP cita `PATCH /users/{uid}/roles`
  — a rota real migrou para `/pessoas/{pessoaId}/roles` na P5, quando `roles` passou a pertencer à
  `Pessoa` (AD-041). O contrato citado é o certo; o caminho, não._
- **Uma mutação por interação.** O contrato aceita várias chaves de uma vez, mas o audit grava uma
  entrada por chave (`"roles.almoco: null → voluntario"`); gravar em lote borraria a granularidade
  sem ganho para o operador.
- **Vocabulário de valores é o de BR-ACL-001** — `gestao: delegador|admin`, `almoco: voluntario`,
  `atendimento: voluntario|atendente`, `membros: voluntario|secretario`. Nenhum valor novo, nenhum
  removido, nenhuma renomeação.
- **`canEditModule` (`$lib/admin.ts`) continua a única cópia da regra de delegação no cliente.** O
  registro de módulos descreve *o que existe*, nunca *quem pode conceder o quê* — duas cópias dessa
  regra divergiriam.
- **O registro é a única enumeração de módulos do frontend.** Nenhum arquivo novo pode repetir a
  lista. (`RolesPayload` em `types.ts` permanece: é o espelho do struct Go, contrato, não enumeração
  de UI.)
- **Defesa em profundidade permanece** (frontend-svelte.md §5): a UI restringe visualmente o que o
  backend recusaria; nunca oferece ação que daria 403.
- **Toda string de UI em pt-BR.**
- **Zero hex literal** — cores sempre `var(--m3c-*)`, derivadas via `color-mix` (frontend-svelte.md
  §8).
- **Ícone novo exige atualizar o subset de Material Symbols** em `frontend/src/app.html` no mesmo
  passo — `npm run check` passa mesmo faltando, a falha é só visual.
- **Svelte 5 runes** — `$props()`, `$derived`, `onclick={}`; nada de `export let`, `$:` ou `on:`.
- **Nenhuma escrita direta no Firestore pelo cliente** — toda mutação passa pelo backend.
- **Smoke e2e de mutação obrigatório** (AD-023, L-001, testing.md §7): conceder → asserir persistido
  → revogar → asserir persistido, idempotente, com role semeado em `frontend/e2e/users.ts`.
- **Desktop e mobile compartilham o mesmo componente** — a diferença é densidade em CSS, não uma
  segunda árvore.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Pessoa com `roles = {}` (aguardando) | Linha marcada como aguardando; nenhum chip de módulo; ação de conceder presente e alcançável |
| Operador remove o último papel de uma pessoa | Permitido; a linha passa a aguardando e a pessoa cai em `/espera` (BR-ACL-003/004). Sem confirmação extra nesta fatia |
| Última pessoa-admin (BR-ACL-010) | API responde 409; a mensagem dela é exibida; o chip permanece no valor antigo |
| Delegador vê pessoa com `roles.gestao` | Chip de Gestão visível e inerte — nunca escondido |
| Delegador cujo único papel é `gestao: "delegador"` | Nenhum módulo concedível; a ação de adicionar não convida a uma ação impossível |
| Módulo com um único valor possível (`almoco`) | Mesma escolha uniforme: o único valor (marcado) + remover acesso. Sem caso especial |
| Valor gravado fora do vocabulário (dado sujo) | O chip exibe o valor cru; a escolha ainda oferece os valores conhecidos + remover. Nunca esconder um papel que existe |
| Chave de módulo presente em `roles` que o registro não conhece (backend à frente do frontend) | Chip exibe a chave crua, inerte. Nunca sumir silenciosamente com um acesso concedido |
| Pessoa com vários logins | Os chips valem para a pessoa; o aviso de que os papéis valem para todos os logins permanece |
| Operador editando a própria pessoa | Mesmas regras. Auto-rebaixamento de `gestao` por delegador é permitido (BR-ACL-013); 409 se for a última admin |
| Lista longa (50+ pessoas) | Rolagem vertical simples; sem paginação nesta fatia. Os filtros existentes continuam sendo a ferramenta de redução |
| Falha de rede na mutação | Estado exibido não muda; mensagem de erro |
| Duas abas do mesmo admin abertas | Última escrita vence; a lista reflete a resposta da própria mutação. Comportamento atual, mantido |
| Escolha aberta e a lista recarrega por baixo | A escolha aberta pertence a uma pessoa e a um módulo identificados — nunca aplicar a escolha a outra linha |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| Mostrar só os módulos atribuídos, ou todos com estado vazio? | **Só os atribuídos**, mais uma ação de adicionar (ideia da dona). O custo por linha passa a crescer com o que a pessoa **tem** (~1–3) e não com quantos módulos existem (≥10). A candidata do ROADMAP — uma linha por módulo, sempre visível — preserva o modelo de interação atual com o menor delta de testes, mas é literalmente a queixa ADM1 multiplicada por dez |
| Se os não-atribuídos somem, como se descobre quais módulos existem? | Pela escolha que a ação de adicionar abre — que lista exatamente os módulos concedíveis. É mais informativo que hoje: o delegador deixa de ver chips desabilitados de módulos que nunca poderá conceder |
| Edição inline no card, ou dialog/página dedicada por pessoa? | **Inline unificado** (decisão da dona, 2026-08-26). O dialog deixaria a lista mais densa e teria espaço para busca de módulos, mas cobra +1 clique em **toda** edição, inclusive na mais comum (aprovar uma voluntária nova). Com "só os atribuídos", a linha já fica curta o bastante para editar no lugar |
| Manter a tabela do desktop? | **Não** (decisão da dona, 2026-08-26). Ela é a estrutura que não escala (uma coluna por módulo). Desktop e mobile passam a ser a mesma lista responsiva. Perde-se a varredura vertical "quem tem Almoço?" — mitigada pelos chips de filtro que já existem na toolbar |
| Os filtros da toolbar entram no escopo? | **Sim** (decisão da dona, 2026-08-26): passam a derivar do registro único. **Agrupamento e busca de módulos ficam de fora** |
| O backend muda? | **Não.** Contrato, gate, audit e BR-ACL intactos. Como `RolesPayload` é struct de campos fixos, acrescentar módulo continua custando uma mudança no backend — registrado como resíduo, não resolvido aqui |
| Uma mutação por interação, ou acumular e gravar? | Uma por interação — preserva a granularidade do audit por chave |
| Mobile ou desktop? | **Ambos, o mesmo componente.** Dimensionamento mobile-first (ADM1 é achado de mobile e o painel é usado no telemóvel); o desktop ganha densidade por CSS. Não é uma das telas desktop-only (Caixa, Recepção) |
| Confirmação ao revogar? | **Não** nesta fatia. Revogar é reversível em dois toques, o erro é visível na hora, e uma confirmação encareceria o fluxo mais comum. A proteção que importa de verdade — a última admin — já é imposta pelo servidor (409) |
| Conceder via ação de adicionar escolhe módulo e valor em quantos passos? | **Um.** A escolha oferece as combinações módulo+valor concedíveis; ajustar depois é abrir o chip do módulo |

## Nota de escopo para a Fase 2

Classificado **Medium** (frontend apenas, sem padrão arquitetural novo, sem camada nova), alinhado ao
pré-escopo do ROADMAP. **Gatilho de reclassificação para Large:** se o Architect concluir que a
escolha aberta pelo chip exige uma primitiva compartilhada nova com gestão de foco não-trivial
(portal, focus trap, posicionamento), ou se o `tasks.md` passar de 10 passos atômicos, **subir** e
rodar `sdd-critico` antes do coder. Nunca descer.

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (admin e delegador — BR-ACL-009..013)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada (ambos, mesmo componente, mobile-first no dimensionamento)
