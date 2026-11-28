# Architect: Reservas do Almoço — ordenação da lista e Salvar/Descartar no topo da edição

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

**Só frontend.** Nenhuma rota, service, coleção, regra ou índice muda. A API já devolve a lista inteira do evento com `name` resolvido (BR-ALM-RSV-027) e `updatedAt` (RFC 3339, UTC, gravado por toda escrita — Q2 (a)), e o PATCH de edição já existe com audit no mesmo batch (AD-002). As duas mudanças são de tela.

### D1 — Ordenação: módulo puro `$lib/reservasOrdenacao.ts`

Lógica fora do `.svelte` para ser testável por Vitest e entrar na coverage de `src/lib/**` (testing.md §6), no mesmo espírito de `caixaTable.ts` (`sortRows`) e `reservaDraft.ts`. O módulo expõe:

- `type OrdemReservas = "atualizacao" | "nome"`; `ORDEM_PADRAO: OrdemReservas = "atualizacao"` (Q1).
- `ordenarReservas(reservas, ordem): Reserva[]` — cópia nova, nunca muta a entrada. Comparadores:
  - **`atualizacao`**: `Date.parse(updatedAt)` decrescente → nome (comparador abaixo) → `id` crescente. **Não comparar `updatedAt` como string:** o Go serializa `time.Time` em RFC 3339 *Nano* com zeros finais cortados (`…:05.1Z` vs `…:05.12Z`), então a ordem lexicográfica erra no mesmo segundo. Valor que não parseia (`NaN`) ou o zero do Go (`0001-01-01T00:00:00Z`) vai para o fim.
  - **`nome`**: placeholder de identidade ausente (`PLACEHOLDER_IDENTIDADE_AUSENTE` de `$lib/identidadeReservas.ts`, idêntico ao `orfaoPlaceholder` do backend) primeiro, explicitamente — não confiar em onde o ICU põe "(" —; depois `a.name.localeCompare(b.name, "pt-BR", { sensitivity: "base" })` (junta caixa e acento, Analyst §Edge cases); empate → `updatedAt` decrescente → `id` crescente.
- `lerOrdemSalva(): OrdemReservas` / `salvarOrdem(o): void` — `localStorage`, chave `"evinha:almoco:reservas:ordem"` (prefixo `evinha:` como `stores/theme.ts`). Guardas: `if (!browser)` → padrão; `try/catch` em volta de get/set (storage desativado ou cheio → padrão, sem erro); valor desconhecido → padrão. **Não é store**: a escolha só é lida no `onMount` e escrita no clique, numa única tela; um store `writable` seria cerimônia sem consumidor (frontend-svelte.md §7 trata de stores compartilhados).

### D2 — Q4 (b) "não pula debaixo do dedo": ordenar em pontos de carga, não com `$derived`

A lista exibida é o próprio array `reservas` já ordenado. Ele é ordenado **só** em três pontos: (1) carga do `onMount`, (2) ressincronização `listReservas()` após 409 (é uma recarga), (3) troca de ordem pelo controle. `replaceReserva()` (pagamento registrado/editado/revogado na lista) continua fazendo `map` no lugar — a reserva atualiza dados e carimbo sem mudar de posição. Cancelar continua com `filter`. Um `$derived(ordenarReservas(reservas, ordem))` violaria a Q4: reordenaria a cada `replaceReserva`.

Voltar da edição remonta a página (rota diferente) → `onMount` → reordena → a reserva salva sobe. É o comportamento pedido.

### D3 — Controle de ordenação

Grupo de dois botões-pílula logo abaixo do `SeletorEvento` (e da faixa de avisos), acima da lista, rotulado "Ordenar:" — mesmo padrão visual dos filtros de status do Caixa (`.filtro-btn` / `--ativo`, caixa/+page.svelte), copiado como CSS local (o Caixa não exporta componente). Ordem dos botões: **"Última atualização"** primeiro (é o padrão), depois **"Nome (A–Z)"**. Cada botão tem `aria-pressed`, `min-height: 44px` (frontend-svelte.md §8) e o grupo tem `role="group"` com `aria-label="Ordenar reservas"`. Renderizado só quando `!loading && !naoEncontrado && reservas.length > 0` (Analyst: lista vazia não mostra controle). Fica inline na página — não vira componente de `$lib`, porque só esta tela usa e a lógica testável já está em D1.

Troca de ordem: `salvarOrdem(o)`, `ordem = o`, `reservas = ordenarReservas(reservas, o)`. Não fecha `pagandoReservaId`/`cancelandoReservaId` (Analyst §1) — os blocos expandidos seguem a reserva pelo `id` no `{#each … (r.id)}`. Não desabilitar durante `emAndamento`: só reordena no cliente e a resposta em voo cai por `id` via `replaceReserva`.

### D4 — Carimbo "Atualizada dd/MM HH:mm"

- Novo `formatDiaMesHoraBR(d: Date): string` em `$lib/format.ts`, irmão de `formatDateTimeBR` (mesmo `formatToParts`, `TORONTO_TZ`, `hourCycle: "h23"` — o comentário de lá explica a armadilha do "24:05"), sem o ano: `"dd/MM HH:mm"`. O ano é omitido porque a lista é de um evento só, de no máximo alguns meses (Analyst §1).
- `ReservaCard` ganha prop opcional `mostrarAtualizacao?: boolean` (padrão `false` — Caixa e demais usos não mudam). Quando `true` e `updatedAt` parseia, renderiza uma linha `"Atualizada " + formatDiaMesHoraBR(new Date(updatedAt))` em `--m3-body-small`/`--m3c-on-surface-variant`; quando não parseia, não renderiza a linha (nunca "Invalid Date"). A lista passa `mostrarAtualizacao={ordem === "atualizacao"}`.

### D5 — Edição de reserva: Salvar/Descartar no topo e no pé (Q3 (b))

- `PageHeader` **sem** `backHref` (some a seta; o componente já cai no `back-placeholder`) e com `children` = `[Descartar (text)] [Salvar (filled)]`. Nenhuma mudança em `PageHeader.svelte`: o slot `children` já existe, alinha à direita e quebra linha (`flex-wrap`) em 360px (Analyst §Edge cases "Tela estreita"). **"Salvar" do header só aparece com `loaded && reserva`** (antes disso não há o que salvar). **"Descartar" do header aparece sempre** (R2-W1): se a carga falhar no `catch` genérico do `onMount` (rede, 500), `loaded` fica `false` e a tela fica vazia. Sem a seta e sem nenhum botão, o header não teria saída. Com `seed === null`, `sujo` é `false`, então "Descartar" sai direto para a lista, sem diálogo.
- Pé do form: `[Salvar (filled, type="submit")] [Descartar (text, type="button")]` — mesma ordem de hoje, "Voltar" renomeado.
- **Uma função para os dois "Salvar"**: o corpo atual de `onSubmit` vira `salvar(): void` (guarda de `pessoaId === ""` + Q6 + `enviar(false)`); `onsubmit` do form chama `e.preventDefault(); salvar()`; o "Salvar" do topo, fora do `<form>`, chama `salvar()` no `onclick` (`type="button"`). Uma função para os dois "Descartar": `descartar()`. Disponibilidade num `$derived` só: `podeSalvar = !submitting && pessoaId !== "" && (items.length > 0 || productItems.length > 0)`; "Descartar" `disabled={submitting}`. Mesmo rótulo, comportamento e disponibilidade nos dois lugares (Analyst §2).

### D6 — Q6: "Salvar" sem mudança não grava

`seed: ReservaDraft` capturado no `onMount`, logo depois de montar `items`/`productItems`/`extraCharge`/`pessoaId` a partir da reserva (cópia profunda dos arrays — o editor faz `bind`, então o seed não pode compartilhar referência). `sujo = $derived(seed !== null && reservaDraftDirty({items, productItems, extraCharge, pessoaId}, seed))` — reusa `$lib/reservaDraft.ts` (o mesmo critério do Caixa, Analyst §2). Em `salvar()`, depois da guarda de `pessoaId`: se `!sujo` → `sair(listaHref)` sem chamar a API (sem `updatedAt`, sem audit — Q6), sem snackbar "Reserva atualizada.".

Ordem das guardas em `salvar()`: `pessoaId === ""` primeiro (vínculo vazio já é sujo, então nunca cai no "sem mudança"), depois `!sujo`, depois `enviar(false)`.

### D7 — Q5: confirmação em toda saída suja (`beforeNavigate`)

Primeiro uso de `beforeNavigate` no projeto. Registrado no topo do `<script>` da página de edição:

```
beforeNavigate((nav) => {
  if (liberado || !sujo) return;
  if (saidaSemPerguntar(nav.to?.url ?? null, $sessaoStore)) return; // /login, /espera, sessão sem acesso ao módulo (R1-B1)
  nav.cancel();
  if (nav.willUnload) return;                    // recarregar/fechar aba/link externo → aviso nativo
  destinoPendente = nav.to?.url ?? null;
  confirmandoDescarte = true;
});
```

- **`liberado`** (flag local): vira `true` imediatamente antes de qualquer saída intencional — sucesso do salvamento, "Salvar" sem mudança, confirmação do descarte. Sem ela, o `goto` da própria tela seria interceptado.
- **`sair(url)`**: `liberado = true; goto(url)` (mesma origem). Toda saída intencional passa por ela.
- **`descartar()`**: se `!sujo` → `sair(listaHref)`; senão `destinoPendente = listaHref; confirmandoDescarte = true`.
- **Confirmar no diálogo** → `sair(destinoPendente ?? listaHref)`. **Continuar editando** → fecha o diálogo, `destinoPendente = null`, edição intacta.
- **`popstate`** (voltar do celular/navegador, gesto): `cancel()` em `beforeNavigate` faz o SvelteKit restaurar a entrada de histórico; ao confirmar, `goto(destinoPendente)` navega para a URL que o usuário pediu (para "voltar", é a lista). Aceito: a entrada de histórico vira um push novo em vez de um pop; o usuário chega na tela certa.
- **`willUnload`** (recarregar, fechar aba, link para fora do SPA): o navegador só permite o aviso nativo — `cancel()` dispara o `beforeunload` do SvelteKit (Analyst §2: "vale o aviso nativo"). Não há diálogo próprio nesses casos.
- **`saidaSemPerguntar(url, sessao)`** (função pura em `$lib/reservaDraft.ts`, testada — R1-B1): devolve `true` quando (a) o destino é `/login` ou `/espera` (pathname exato ou com query), **ou** (b) `sessao.estado !== "pronto"` **ou** `!sessao.roles.almoco`. Motivo: navegações disparadas por guard/sessão **não podem ser canceladas** — senão o usuário sem sessão ou sem acesso fica preso numa tela de edição com um diálogo na frente. Os disparadores reais no código: logout (`(app)/+layout.svelte:42`, `goto("/login")` depois do `signOut` — frontend-svelte.md §4), sessão expirada (`(app)/+layout.svelte:55`, `/login?redirect=…`), 401 do `api.ts:409` (`/login`), tela de espera (`(app)/+layout.svelte:63`, `/espera`) e **o guard do módulo, `(app)/almoco/+layout.svelte`, que faz `goto("/")` quando a pessoa perde `roles.almoco`** — destino `/`, que não dá para liberar por URL (o logo/menu também leva a `/` e esse clique tem que perguntar). Por isso o critério (b) olha a sessão, não a URL. Perder o rascunho nesses casos é aceito (ver Riscos R3).
- **Durante `submitting`**: `sujo` ainda é `true`, então uma navegação no meio do salvamento pede confirmação — correto (a resposta cairia numa tela desmontada). "Descartar" já fica desabilitado.
- **Depois de 409 com override aberto**: nada especial — a edição continua suja; "Descartar" confirma e sai sem forçar (Analyst §Edge cases).

### D8 — Diálogo `ConfirmarDescarteDialog.svelte`

Componente novo em `$lib/components/`, sobre o `Dialog` do `m3-svelte` (já dependência; `<dialog>` nativo com `showModal()` → modal, foco preso, Esc fecha). Primeiro uso de `Dialog` no projeto — escolhido em vez do padrão `Card` inline do `OverrideConfirm` porque a confirmação de saída precisa aparecer **por cima** da tela de qualquer posição de rolagem, inclusive quando disparada pelo voltar do celular.

Props: `open: boolean` (bindable), `onconfirmar: () => void`, `oncontinuar: () => void`. Textos (pt-BR, fixos):

- headline: **"Descartar alterações?"**
- corpo: **"As alterações desta reserva não foram salvas e serão perdidas. Correções feitas no cadastro da pessoa já foram gravadas e continuam valendo."** (Analyst §Edge cases: a confirmação não promete desfazer a correção inline da `Pessoa`.)
- botões: **"Continuar editando"** (`text`) e **"Descartar"** (`filled`), ambos `type="button"` (o `Dialog` do m3-svelte envolve os botões num `<form method="dialog">`; `type="button"` impede que o clique feche o `<dialog>` nativamente antes do handler). Esc ou clique fora = continuar editando.
- **Sincronização de `open` pelo evento nativo `close`, não pelo `toggle`** (R1-W1): o `Dialog` só atualiza `open` via `ontoggle`, e o evento `toggle` em `<dialog>` é recente nos navegadores (Safari/iOS mais antigos não o disparam). Sem ele, um Esc fecha o `<dialog>` mas `open` fica `true`, e o próximo `open = true` não reabre nada (o `$effect` do `Dialog` não re-roda) — o usuário perderia a confirmação nas tentativas seguintes. O componente passa `onclose` (o `Dialog` repassa `...extra` ao `<dialog>`; `close` é suportado em todo navegador com `<dialog>`) e, nele, se a saída não foi por "Descartar", chama `oncontinuar`. "Descartar" marca uma flag local antes de chamar `onconfirmar`, para o `close` subsequente não chamar `oncontinuar` também. **"Continuar editando" chama `oncontinuar` duas vezes** (R2-N2): uma no clique e outra no `close` que o `Dialog` dispara quando o pai põe `open = false`. Por isso `oncontinuar` tem que ser idempotente. O da página só zera `confirmandoDescarte`/`destinoPendente`, então é. Não adicionar efeito colateral nele.
- O `Dialog` renderiza `role="alertdialog"` — testes Vitest e e2e localizam por esse papel.

### D9 — Regras de negócio e docs

Comportamento de tela, mas estável e pedido pela dona → vira BR para não ser "consertado" por alguém depois: **BR-ALM-RSV-029** (ordenação da lista: duas ordens, padrão, desempates, persistência por aparelho, sem reordenar ao vivo, carimbo) e **BR-ALM-RSV-030** (edição: Salvar/Descartar no topo e no pé, Salvar sem mudança não grava, confirmação em toda saída suja, exceção de `/login`/`/espera`) em `docs/business-rules/almoco-fraterno/reservas.md`. 027/028 são os últimos números usados; 029/030 estão livres (a colisão antiga de 026 não se repete). O novo componente entra na tabela de primitivas de `frontend-svelte.md` §8 e em `docs/ux/component-inventory.md`.

## Contrato de API

**Sem mudança.** Consumidos como estão:

| Método | Rota | Uso nesta feature | Auth | Papel mínimo |
|--------|------|-------------------|------|--------------|
| GET | `/api/v1/almoco/eventos/{id}/reservas` | Lista; campos usados: `id`, `name`, `updatedAt` | Bearer (Firebase) | `roles.almoco` (qualquer valor) |
| PATCH | `/api/v1/almoco/eventos/{id}/reservas/{reservaId}` | "Salvar" com mudança — mesmo payload de hoje (`items`, `productItems`, `extraCharge`, `force`, `pessoaId` via `patchPessoaId`). **Não é chamado** quando não há mudança (D6) | Bearer | `roles.almoco` |

A ordem em que a API devolve a lista (`createdAt` crescente) deixa de importar para a tela, mas não muda (Analyst §Não-objetivos). Mensagens de erro são as do backend, já em pt-BR.

## Modelo de dados Firestore

**Sem mudança no schema.** `eventos/{id}/reservas/{reservaId}.updatedAt` (timestamp) já existe e é gravado por criação, edição, pagamentos, check-in, divisão e mesclagem (Analyst §Questões resolvidas; Q2 (a)). Sem índice novo (ordenação no cliente), sem mudança em `firestore.rules` (o SPA não lê reservas por Firestore nesta tela).

Estado novo só no cliente: `localStorage["evinha:almoco:reservas:ordem"] = "atualizacao" | "nome"` (D1).

## Smoke end-to-end (Playwright)

**Aplica? Sim** — muda interação multi-passo de duas telas (controle de ordem, guard de saída, dois "Salvar"). unit + check + build não provam `beforeNavigate` nem `<dialog>` (L-001).

- **Matriz de acesso por role:** nenhuma rota nova nem guard novo. As duas rotas tocadas já estão na matriz de `e2e/vinculo-editavel.test.ts` (edição de reserva: `almoco` acessa; `atendimento`/`atendente` redirecionam; `roles = {}` → `/espera`) e em `e2e/reservas.test.ts` (lista com `almoco`). **Não duplicar** — o arquivo novo roda só com `role: "almoco"`.

  | Rota | almoco: voluntario | atendimento: voluntario | atendimento: atendente | roles = {} |
  |------|--------------------|-------------------------|------------------------|------------|
  | `/almoco/eventos/{id}/reservas` | acessa (reservas.test.ts) | redireciona (guard do módulo `/almoco`, smoke.test.ts) | redireciona (idem) | `/espera` (guard central) |
  | `/almoco/eventos/{id}/reservas/{reservaId}` | acessa (vinculo-editavel.test.ts) | redireciona (idem) | redireciona (idem) | `/espera` (idem) |

- **Happy-paths** (`frontend/e2e/reservas-ordenacao-salvar.test.ts`, evento e reservas semeados por REST com `Bearer owner`, copiando `seedDivisao` de `e2e/divisao.test.ts`; idempotente — limpa subcoleção + evento + pessoas do seed antes/depois):
  - Seed: 3 `Pessoa` + 3 reservas cuja ordem alfabética difere da ordem por `updatedAt` — ex.: "Carla E2E Ord" (`updatedAt` mais novo), "Ana E2E Ord" (meio), "Bruno E2E Ord" (mais antigo). **Re-semear em `beforeEach`** (R1-W2): os cenários 3–6 alteram ou dependem do estado das reservas (o 6 grava Bruno), então cada teste começa do mesmo seed, independente da ordem de execução. **Sem `addInitScript`** para limpar o `localStorage`: ele roda em toda navegação, inclusive no `page.reload()` do cenário 2, e apagaria a escolha que o cenário quer provar persistida; cada teste já ganha um contexto de browser novo (fixture `authedPage`), então a chave começa ausente.
  1. **Padrão e carimbo:** abrir a lista → ordem Carla, Ana, Bruno; "Última atualização" com `aria-pressed="true"`; cada card mostra "Atualizada ".
  2. **Nome e persistência:** clicar "Nome (A–Z)" → Ana, Bruno, Carla; sem "Atualizada "; `page.reload()` → continua Ana, Bruno, Carla com "Nome (A–Z)" pressionado.
  3. **Descartar sujo:** abrir Bruno → aumentar uma quantidade → "Descartar" do **topo** → diálogo "Descartar alterações?" → "Continuar editando" → continua na edição com a quantidade alterada → "Descartar" do topo → "Descartar" no diálogo → lista; reabrir Bruno → quantidade original.
  4. **Voltar do navegador sujo:** abrir Ana **clicando no card da lista** (não `page.goto` direto — o voltar precisa de uma entrada de histórico dentro do SPA; sem ela o `goBack` sai do app e cai no aviso nativo, `willUnload`) → alterar → `page.goBack()` → diálogo aparece e a URL continua na edição → "Descartar" → lista.
  5. **Descartar e Salvar sem mudança não gravam:** abrir Bruno (o mais antigo) → "Descartar" do **pé**, sem mudar nada → volta à lista **sem** `alertdialog` (R2-W3: prova o caminho limpo e o botão do pé). Reabrir Bruno → "Salvar" do topo → lista, Bruno **continua por último** em "Última atualização" (prova que nada foi gravado).
  6. **Salvar com mudança:** abrir Bruno → alterar → "Salvar" do **topo** → lista com Bruno **primeiro** em "Última atualização". A asserção é sobre a ordem persistida, **não** sobre o snackbar "Reserva atualizada." (R2-W2, testing.md §7: o auto-close de 5s corre contra o timeout de 5s do `expect`).
- **Locators de botão** (R2-W3): "Salvar" e "Descartar" existem no topo e no pé, e o `getByRole` sem escopo viola o strict mode. Topo: `page.locator("header.page-header").getByRole("button", { name: …, exact: true })`. Pé: `page.locator("form").getByRole(…, { exact: true })`. O `exact: true` evita casar "Salvar correção da pessoa".
- **`updatedAt` do seed no passado** (R2-N1): os três instantes ficam antes de agora (ex.: agora −3h/−2h/−1h). O cenário 6 depende de o `updatedAt` gravado pelo PATCH ser mais novo que o de Carla.
- **Seed novo?** Nenhum role novo — reusa `almoco` de `e2e/users.ts`. Dados (evento/pessoas/reservas) semeados pelo próprio arquivo, ids com prefixo `e2e-ordenacao-`.
- **Regressão no e2e existente:** `e2e/vinculo-editavel.test.ts:260` faz `getByRole("button", { name: "Salvar" })` na edição — passa a casar dois botões (strict mode do Playwright). Ajustar para o "Salvar" do pé, escopado ao `form` (`page.locator("form").getByRole("button", { name: "Salvar", exact: true })`). Rodar a suíte e2e inteira (`just e2e`) no fim: outros testes podem depender da ordem de criação da lista.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/src/lib/reservasOrdenacao.ts` | D1 — tipo `OrdemReservas`, `ORDEM_PADRAO`, `ordenarReservas`, `lerOrdemSalva`, `salvarOrdem` |
| `frontend/src/lib/reservasOrdenacao.test.ts` | Vitest de D1: os dois comparadores, desempates, placeholder, acentos, `updatedAt` com fração de segundo de tamanhos diferentes, zero do Go/`NaN`, não-mutação, storage (vazio, inválido, `setItem` lançando) |
| `frontend/src/lib/components/ConfirmarDescarteDialog.svelte` | D8 — diálogo de confirmação de descarte |
| `frontend/src/lib/components/ConfirmarDescarteDialog.test.ts` | Vitest de D8: textos, "Descartar" chama `onconfirmar`, "Continuar editando" chama `oncontinuar`. jsdom não implementa `HTMLDialogElement.showModal`/`close` — stub no próprio teste (`HTMLDialogElement.prototype.showModal = vi.fn()` etc.), não em `test-setup.ts` |
| `frontend/src/lib/components/ReservaCard.test.ts` | Vitest do carimbo (D4): com/sem `mostrarAtualizacao`, `updatedAt` inválido não renderiza linha |
| `frontend/e2e/reservas-ordenacao-salvar.test.ts` | Smoke e2e (seção acima) |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `frontend/src/lib/format.ts` | + `formatDiaMesHoraBR(d)` (D4) |
| `frontend/src/lib/format.test.ts` | + casos de `formatDiaMesHoraBR`: fuso de Toronto (instante UTC que cai no dia anterior em Toronto), meia-noite como `00:`, horário de verão |
| `frontend/src/lib/reservaDraft.ts` | + `saidaSemPerguntar(url: URL \| null, sessao)` (D7, R1-B1) — pura, sem `goto` |
| `frontend/src/lib/reservaDraft.test.ts` | + casos de `saidaSemPerguntar`: `/login`, `/login?redirect=…`, `/espera` → `true`; `/`, `/almoco/eventos/x/reservas` com sessão pronta e `roles.almoco` → `false`; qualquer destino com `estado !== "pronto"` ou sem `roles.almoco` → `true`; `url` nulo com sessão válida → `false` |
| `frontend/src/lib/components/ReservaCard.svelte` | + prop `mostrarAtualizacao?: boolean` e a linha do carimbo (D4) |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` | Estado `ordem` (de `lerOrdemSalva()` no `onMount`), ordenação nos três pontos de carga (D2), controle de ordem (D3), `mostrarAtualizacao` no `ReservaCard` |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/+page.svelte` | D5–D7: header sem seta com Descartar/Salvar, pé Salvar/Descartar, `salvar()`/`descartar()`/`sair()`, `seed` + `sujo`, `beforeNavigate`, `ConfirmarDescarteDialog` |
| `frontend/e2e/vinculo-editavel.test.ts` | Linha ~260: "Salvar" escopado ao `form` com `exact: true` |
| `docs/business-rules/almoco-fraterno/reservas.md` | + seção "Lista e edição de reservas (telas)" com BR-ALM-RSV-029 e BR-ALM-RSV-030 (D9) |
| `.claude/conventions/frontend-svelte.md` | §8 tabela de primitivas: + `ConfirmarDescarteDialog`; linha do `ReservaCard` passa a listar `reserva, mostrarAtualizacao?` (R1-N2); nota curta: primeiro uso de `beforeNavigate` (padrão `liberado` + exceção `/login`/`/espera`) com ponteiro para a página de edição de reserva |
| `docs/ux/component-inventory.md` | + linha `ConfirmarDescarteDialog` |

Nenhum arquivo de backend, `firestore.rules`, `firestore.indexes.json`, env ou workflow.

## Dependências entre passos

- Página da lista (Passo 6) depende de `reservasOrdenacao.ts` (Passo 1) e do `ReservaCard` com o carimbo (Passo 5), que depende de `formatDiaMesHoraBR` (Passo 3).
- Página de edição (Passo 9) depende do `ConfirmarDescarteDialog` (Passo 7) e de `saidaSemPerguntar` (Passo 8b).
- Passo 0b (dependências da worktree) antes de qualquer passo que rode `npm`.
- Ajuste do `vinculo-editavel.test.ts` (Passo 10) e smoke novo (Passo 11) dependem das duas páginas (6, 9).
- Docs (Passos 12–14) depois do código, para descrever o que foi feito de fato.
- Verificação final (Passo 15) por último.

## Paralelização

- Trilha A (ordenação: Passos 1–6) e trilha B (edição: Passos 7–9) são independentes — arquivos disjuntos.
- Dentro da trilha A, Passos 1–2 (`reservasOrdenacao.*`) e 3–4 (`format.*`) são independentes.
- **File locks:** `reservaDraft.ts`/`reservaDraft.test.ts` só no Passo 8b; `ReservaCard.svelte` só no Passo 5; `format.ts`/`format.test.ts` só nos Passos 3–4; cada página `+page.svelte` num único passo. Passos 12–14 tocam arquivos distintos e podem rodar juntos.
- Um coder só basta (Medium); a paralelização é informativa.

## Riscos e questões em aberto

- **R1 — `beforeNavigate` + `popstate` + `cancel()`:** primeiro uso no projeto. Comportamento esperado (SvelteKit 2): em `popstate`, `cancel()` restaura a entrada de histórico; em `willUnload`, `cancel()` dispara o `beforeunload` nativo. O Coder confirma na versão instalada (`frontend/package.json`) e o smoke 4 prova o caso do voltar. Se o restauro do histórico falhar na versão instalada, **parar e reportar** (Anti-Loop) em vez de inventar manipulação manual de `history`.
- **R2 — Falso "sujo" por ordem de array:** `reservaDraftDirty` compara `items`/`productItems` posição a posição. Verificado na Rodada 1 (`$lib/reservaItens.ts`): "+1 −1" preserva a posição (`map`), então não suja; só **zerar um item (ele sai da lista) e adicioná-lo de novo** o põe no fim do array (e perde as `notes`), deixando o rascunho sujo com conteúdo equivalente — o pior efeito é um diálogo a mais ou um PATCH idempotente; nunca perda de dado. Aceito; o Critic decide se vale normalizar a ordem na comparação.
- **R3 — Logout/401/guard descartam o rascunho sem perguntar** (exceção `/login`/`/espera`, D7). Deliberado: bloquear essas navegações prende um usuário sem sessão numa tela inútil. Registrado na BR-ALM-RSV-030.
- **R4 — "Criar pessoa" no `PessoaPicker` dentro da edição** grava uma `Pessoa` nova no catálogo na hora (como a correção inline). "Descartar" não apaga essa `Pessoa`; ela fica no catálogo sem reserva. Mesmo caso da correção inline já coberto no Analyst; o texto do diálogo ("Correções feitas no cadastro da pessoa já foram gravadas") cobre os dois de forma aproximada. Aceito.
- **R5 — `updatedAt` de reservas importadas:** a carga do importador grava todas as reservas no mesmo intervalo de segundos → em "Última atualização" elas caem quase em ordem de importação, desempatando por nome só quando o instante é idêntico. Esperado (Analyst §Edge cases).
- **R6 — `Dialog` do m3-svelte em jsdom:** sem `showModal`; stub local no teste (Arquivos a criar). Se o `Dialog` não montar ou não expuser os botões por papel no jsdom, cair para teste do comportamento via e2e (smoke 3) e manter só os testes de texto no Vitest — anotar no `status.json`.
- **R7 — Testes e2e existentes que dependem da ordem de criação na lista** (ex.: `.first()` em botões da lista com várias reservas). Varredura na Fase 2 só achou `.first()` em cenários de uma reserva; a suíte inteira roda no Passo 15 para confirmar.
- **R9 — Ressincronização após 409 reordena** (R1-N3): `listReservas()` depois de um 409 de pagamento na própria lista é uma recarga (D2), então a lista se reordena nesse caso raro de conflito — a reserva pode mudar de lugar logo após o toque. Aceito: é o único caminho em que dados de outra pessoa entram na tela, e mostrar a lista atualizada (na ordem atual) é o objetivo da ressincronização.
- **R10 — `Date.parse` de `updatedAt` com 6–9 casas de fração** (R2-N3): o Go serializa microssegundos ou nanossegundos (`…:05.123456Z`). V8 e Node aceitam, e o Vitest do Passo 2 cobre. O Playwright do projeto roda só Chromium, então nada prova o WebKit (Safari/iOS). Se ele devolver `NaN`, a ordem "Última atualização" degrada (tudo empata no fim e desempata por nome) e o carimbo some, mas nada quebra nem perde dado. Conferir num iPhone na Fase 5 ou com a dona.
- **R8 — Coverage:** a página não conta (fora de `src/lib/**`), e `src/lib/components/**` também está **excluído** da coverage em `vite.config.ts` (R1-N1 — `ReservaCard`/`ConfirmarDescarteDialog` têm teste pelo comportamento, não pelo número). Os módulos `.ts` novos/alterados de `$lib` (`reservasOrdenacao.ts`, `format.ts`, `reservaDraft.ts`) têm teste próprio, então o threshold 70 não deve cair.

Sem questões em aberto para a dona.

## Checklist do Architect

- [x] Abordagem encaixa no padrão existente (só frontend; lógica pura em `$lib` como `caixaTable.ts`/`reservaDraft.ts`)
- [x] Contrato de API definido antes de qualquer código (sem mudança; uso documentado)
- [x] Mudança de Firestore identificada (nenhuma)
- [x] Auth + checagem de role antes de I/O — sem endpoint novo; guards existentes intactos
- [x] Mutação com audit usa batch/transaction — PATCH existente (AD-002); "Salvar" sem mudança não escreve
- [x] CORS considerado (sem mudança de origin)
- [x] Plano de teste: Vitest dos módulos de `$lib` + componente; backend sem mudança (sem testes Go novos); smoke e2e
- [x] Smoke e2e decidido explicitamente (aplica, escopo definido)
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Oportunidades de paralelização e file locks declarados
- [x] Frontend: `goto` só em handlers/`beforeNavigate` (nenhum `goto` novo em `$effect`, então sem guard `if (browser)` novo; `lerOrdemSalva` tem o seu `if (!browser)`); logout intacto e nunca bloqueado (D7); sem store novo
- [x] pt-BR em todos os textos novos de UI
