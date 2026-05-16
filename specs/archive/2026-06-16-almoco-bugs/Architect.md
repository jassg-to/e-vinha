# Architect: almoco-bugs (G2)

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Sete correções frontend-only e independentes. Nenhuma toca backend, API ou Firestore — o
backend já recalcula `meat_remaining`/`vegan_remaining` ao cancelar (BR-ALM-RSV cancel) e já
persiste `contact`. O trabalho é todo na camada SvelteKit: ressincronização pontual, exibição de
dado já existente, tokens de cor, e defaults de componente.

Princípios:

- **Reutilizar, não duplicar.** Telefone usa `waMeUrl`/`guessE164` (`$lib/phone`); a folha de
  takeout usa o shape `FolhaReserva` (`$lib/folhaTakeout`); cores usam os tokens `--m3c-*`
  (`$lib/styles/tokens.css`). Nada novo é inventado.
- **Não regredir invariantes.** O telefone na listagem entra como elemento **irmão** do botão de
  navegação (nunca aninhado em `<button>`, R1-W2/A11y). A tela de Reservas permanece não-realtime
  (refetch pontual, não `onSnapshot`).
- **Bug 6 é regra cross-cutting num único ponto.** Ordem (`tradicional, simples, vegana`) e default
  (`simples`) são propriedade do `ReservaItemsEditor` (seletor) e dos *seeds* de item. Centralizar
  a mudança no componente cobre Nova reserva, edição e walk-in de uma vez; os seeds literais
  (`ITEM_PADRAO` no Caixa) também passam a `simples`.
- **Bug 4 vira armadilha registrada.** Além de corrigir o `FundoCaixaPanel`, registrar em
  `.claude/anti-patterns/` que usar `--md-sys-color-*` (namespace inexistente no projeto) com
  fallback hex claro ignora o tema e quebra o modo escuro — o projeto usa `--m3c-*`.

Cada bug encaixa numa camada/arquivo distinto, então a maioria dos passos é paralelizável (ver
seção Paralelização) com poucos locks de arquivo.

## Contrato de API

Sem mudança de contrato. Todos os endpoints consumidos já existem e retornam os dados necessários:

- `api.listEventos()` — fornece `meatRemaining`/`veganRemaining` atualizados (usado no refetch do bug 1).
- `api.deleteReserva(eventoId, reservaId)` — já recalcula os totais no backend; o cliente só precisa
  reler o evento depois.
- `contact` já vem em `Reserva`/`RawReserva` (sem campo novo).

Nenhuma rota nova, nenhum body novo, nenhum status code novo.

## Modelo de dados Firestore

Sem mudança no schema. Nenhuma coleção nova, nenhum index, nenhuma alteração em `firestore.rules`.
`contact` já é persistido e lido. Os totais do evento já são recalculados pelo backend no cancelamento.

## Smoke end-to-end (Playwright)

**Aplica?** Sim — parcialmente. A mordida toca fluxos de browser com mutação observável (AD-023/L-001),
mas nenhum bug altera matriz de acesso por role (sem rota/guard novo). Logo: **sem matriz de roles
nova**; o smoke cobre os dois fluxos de mutação/navegação com risco real de regressão, e o resto fica
em teste de unidade/componente (Vitest) ou verificação manual (CSS de tema).

Não criar arquivo novo — estender os smokes por-feature já existentes.

- **Matriz de acesso por role:** nenhuma. Nenhuma rota nova nem mudança de guard. Reusa seed existente
  (`frontend/e2e/users.ts`).

- **Happy-paths críticos a cobrir:**

  | Fluxo | Arquivo de smoke | Asserção |
  |---|---|---|
  | Bug 1 — cancelar reserva atualiza totais | `frontend/e2e/reservas.test.ts` | Após cancelar uma reserva, o chip "Carne"/"Vegana" no topo reflete a capacidade liberada **sem reload** |
  | Bug 7 — divisão volta à origem | `frontend/e2e/divisao.test.ts` | Vindo do Caixa (`?de=caixa`), o botão Voltar/Cancelar retorna ao Caixa; sem o param, retorna a Reservas |

- **Seed novo?** Reusa seed existente. Cuidado de seleção relativa "próximo evento" (L-003): se o teste
  cria evento, limpar/isolar como em `caixa.test.ts` (`clearAllEventos()`).

- **Cobertos por Vitest (não e2e):** bug 2 (`folhaTakeout` — telefone na linha), bug 6
  (`ReservaItemsEditor` — ordem + default). Bug 3 (link de telefone) e bug 5 (walk-in vazio) são
  exercícios de exibição/seed simples — asserção de componente/unit onde houver superfície pura;
  caso contrário, verificação manual.

- **Verificação manual (sem teste automatizado):** bug 4 (legibilidade no modo escuro) — inspeção
  visual no tema escuro, registrada no anti-pattern.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `.claude/anti-patterns/css-theming.md` | Registrar a armadilha do bug 4: `--md-sys-color-*` + fallback hex claro ignora o tema; usar `--m3c-*`. Invariante "respeitar tema do usuário". |

## Arquivos a modificar

| Arquivo | Mudança | Bug |
|---------|---------|-----|
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` | Após `onCancelar` bem-sucedido, refetch do evento (`api.listEventos()` → atualizar `eventoAtual`) para ressincronizar os totais do topo; tratar erro com snackbar sem reverter a remoção da lista | 1 |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` | Exibir telefone de `r.contact` (quando presente) como elemento **irmão** do botão de navegação; link WhatsApp via `waMeUrl`, fallback texto — espelhar o padrão do Caixa | 3 |
| `frontend/src/lib/folhaTakeout.ts` | Adicionar `contact: string` a `FolhaReserva` e `LinhaFolha`; `linhasFolha` mapeia `contact` | 2 |
| `frontend/src/routes/(print)/almoco/folha-takeout/+page.svelte` | Nova coluna "Telefone" na tabela (texto simples, sem link); incluir nas linhas em branco | 2 |
| `frontend/src/lib/components/FundoCaixaPanel.svelte` | Trocar todos os `--md-sys-color-*` (e fallbacks hex claros) por tokens `--m3c-*` equivalentes; remover fundos/cores fixas que ignoram o tema | 4 |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | `ITEM_PADRAO`/`SEED_WALKIN_VAZIO`/`wiItems`/`resetWalkIn`: walk-in nasce com `items: []`; "Adicionar" desabilita enquanto `wiItems.length === 0 && wiProductItems.length === 0`. `ITEM_PADRAO.type` (usado por edição/add) passa a `"simples"` | 5, 6 |
| `frontend/src/lib/components/ReservaItemsEditor.svelte` | `<select>` de tipo na ordem `tradicional, simples, vegana`; `addItem` semeia `type: "simples"` | 6 |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/novo/+page.svelte` | Seed inicial de `items` passa a `type: "simples"` (mantém 1 prato — bug 5 não se aplica aqui) | 6 |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/dividir/+page.svelte` | Botão "← Reservas" do cabeçalho e "Cancelar" respeitam `deCaixa` (destino + rótulo): Caixa quando veio do Caixa, Reservas caso contrário | 7 |
| `frontend/e2e/reservas.test.ts` | Smoke: cancelar reserva atualiza totais sem reload | 1 |
| `frontend/e2e/divisao.test.ts` | Smoke: voltar/cancelar respeita origem (`?de=caixa` → Caixa) | 7 |
| `frontend/src/lib/folhaTakeout.test.ts` | (Vitest) telefone presente na linha derivada | 2 |
| `frontend/src/lib/components/*` ou unit | (Vitest) default `simples` + ordem dos tipos, onde houver superfície pura | 6 |
| `specs/STATE.md` | Registrar fechamento da mordida G2 + referência ao novo anti-pattern (L/AD se aplicável) | — |

> Nota de lock: `reservas/+page.svelte` recebe **dois** bugs (1 e 3) e `caixa/+page.svelte` recebe
> dois (5 e 6) — os passos desses arquivos não podem rodar em paralelo entre si (ver Paralelização).

## Dependências entre passos

A maioria dos bugs é independente. Dependências reais:

- **Bug 2:** o passo da página da folha (coluna "Telefone") depende do passo do lib
  (`folhaTakeout.ts` expor `contact` em `LinhaFolha`) — lib antes da página.
- **Bug 2 (teste):** o Vitest de `folhaTakeout.test.ts` depende do lib alterado.
- **Bug 6:** o ajuste de `ReservaItemsEditor` (ordem + default) e o de `ITEM_PADRAO`/seed do
  Caixa e do `/novo` são independentes entre si, mas todos materializam a mesma regra — fazer juntos
  conceitualmente, conferir consistência ao final.
- **Smokes (bugs 1 e 7):** dependem da respectiva correção já aplicada na página.
- **Anti-pattern + STATE.md:** passos de documentação, dependem da correção do bug 4 estar feita
  (para descrever o "certo" corretamente).

## Paralelização

Independentes (podem ser feitos em qualquer ordem / concorrentes), **respeitando locks de arquivo**:

- Bug 4 (`FundoCaixaPanel.svelte`) — isolado.
- Bug 6 em `ReservaItemsEditor.svelte` — isolado (mas ver lock do Caixa abaixo).
- Bug 2 (`folhaTakeout.ts` → folha page → test) — cadeia interna sequencial, isolada do resto.
- Bug 7 (`dividir/+page.svelte`) — isolado.

**Locks de arquivo (NÃO paralelizar entre si):**

- `reservas/+page.svelte` — tocado por bug 1 **e** bug 3. Fazer sequencialmente no mesmo arquivo.
- `caixa/+page.svelte` — tocado por bug 5 **e** bug 6 (seed `ITEM_PADRAO`). Sequencial.

Ordem recomendada (minimiza retrabalho): bug 6 (componente + seeds) → bug 5 (Caixa walk-in, mesmo
arquivo do seed) → bug 1 + bug 3 (Reservas, mesmo arquivo) → bug 2 (folha) → bug 4 (Fundo) →
bug 7 (divisão) → smokes → docs.

## Riscos e questões em aberto

- **Bug 1 — refetch x concorrência:** `api.listEventos()` relê todos os eventos; reaproveitar a mesma
  seleção de `eventoAtual` por `id`. Risco baixo: se o refetch falhar, mostrar snackbar e **não**
  reverter a remoção da reserva da lista (a mutação já ocorreu no backend). Decidido: tolerar total
  momentaneamente defasado em caso de erro de rede, sem bloquear o fluxo.
- **Bug 3 — A11y/HTML:** o link WhatsApp é interativo e **não pode** ficar dentro do `<button>` de
  navegação da linha. Colocar como irmão (a tela já separa navegação de ações inline). Critic deve
  conferir que não há `<a>` aninhado em `<button>`.
- **Bug 4 — mapeamento de tokens:** `--md-sys-color-surface-container-low` → `--m3c-surface-container-low`;
  `--md-sys-color-surface` → `--m3c-surface`; `--md-sys-color-on-surface` → `--m3c-on-surface`;
  `--md-sys-color-outline(-variant)` → `--m3c-outline(-variant)`; `--md-sys-color-primary` →
  `--m3c-primary`; `--md-sys-color-error(-container)` → `--m3c-error(-container)`;
  `--md-sys-color-tertiary(-container)` → `--m3c-tertiary(-container)`; `--md-sys-color-on-surface-variant`
  → `--m3c-on-surface-variant`. Confirmar que cada token existe em `tokens.css` (todos vistos na
  inspeção). Remover os fallbacks hex.
- **Bug 5 — pedido vazio submetível:** garantir que "Adicionar" fique desabilitado sem pratos/produtos
  (paridade com o gate de Nova reserva/edição), senão o início vazio permitiria criar reserva sem
  substância (backend rejeita, mas a UI não deve sequer tentar).
- **Bug 6 — abrangência:** confirmar que não há outro ponto que semeia `type: "tradicional"` além de
  `ReservaItemsEditor.addItem`, `caixa ITEM_PADRAO` e `/novo`. (Grep no Coder antes de fechar.)
- **L-001/numeric bind:** os smokes devem **submeter e assertar** o efeito observável (total atualizado,
  destino de navegação), não só navegar.

## Checklist do Architect

- [x] Abordagem encaixa no padrão existente (frontend-only; reutiliza `phone`, `folhaTakeout`, tokens)
- [x] Contrato de API definido — sem mudança (endpoints existentes bastam)
- [x] Mudança de Firestore identificada — explicitamente nenhuma
- [N/A] Auth + checagem de role antes de I/O — sem mudança de permissão/rota
- [N/A] Mutação com audit (batch/transaction) — sem mutação nova; backend inalterado
- [N/A] CORS — sem mudança de origin
- [x] Plano de teste: Vitest para lógica pura (folhaTakeout, defaults), smoke e2e p/ fluxos de mutação/navegação
- [x] Smoke e2e decidido explicitamente: aplica parcial (bugs 1 e 7), sem matriz de role nova; resto Vitest/manual
- [x] Nenhum passo modifica vários arquivos não relacionados (locks de `reservas`/`caixa` declarados)
- [x] Paralelização e file locks declarados
- [x] Frontend: guards reativos com `if (browser)` mantidos; telefone como irmão do botão (A11y); página de Reservas continua não-realtime
- [x] pt-BR em strings de UI (colunas, rótulos, snackbars)
