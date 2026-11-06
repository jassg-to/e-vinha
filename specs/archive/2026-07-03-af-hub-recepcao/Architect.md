# Architect: Atendimento Fraterno — Hub de subtelas + tela de Recepção do dia

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Feature **frontend-only**: reorganização de rotas SvelteKit dentro de `(app)/atendimento/` mais uma tela nova que consome API existente. Zero mudança em backend, Firestore ou config.

1. **Hub em `/atendimento`** — réplica do padrão do hub do Almoço (`(app)/almoco/+page.svelte`): grid de `Card` m3-svelte com ícone/label/descrição, suporte a `disabled` com "em breve". Cards: **Recepção** (`/atendimento/recepcao`), **Agendamentos** (`/atendimento/agendamentos`), **Passes** (desabilitado, mordida #9), **Serviços mensais** (desabilitado, mordida #10). O guard de papel já vive em `(app)/atendimento/+layout.svelte` e cobre todas as subrotas sem mudança.

2. **Gerência movida** — `(app)/atendimento/+page.svelte` atual vira `(app)/atendimento/agendamentos/+page.svelte` via `git mv` (preserva histórico). Únicas mudanças no arquivo: `backHref`/`backLabel` do `PageHeader` apontando para o hub, e leitura de query params de pré-preenchimento (abaixo).

3. **Pré-preenchimento via query params** — os atalhos da Recepção ("remarcar", "consulta seguinte") navegam para `/atendimento/agendamentos?novo=1&nome=<name>&telefone=<phone>`. A gerência lê os params no mount (`page.url.searchParams`): se `novo=1`, abre o form de novo agendamento com nome/telefone preenchidos. Não há limpeza de URL — refresh reabre o form pré-preenchido, comportamento aceitável e mais simples que `replaceState`. Isso substitui a duplicação de formulário na Recepção, conforme decisão do user (2026-07-03).

4. **Tela de Recepção** — `(app)/atendimento/recepcao/+page.svelte` chama `api.listAgendamentos(todayLocal())` (param `date` já existente no client e no backend) e renderiza a lista do dia com `AgendamentoCard` em modo recepção. A ordenação vem pronta do backend (slots cronológicos, walk-ins ao fim, empate por criação). O form de encaixe é o mesmo padrão da gerência (mesmos campos e payload `walkin: true`).

5. **`AgendamentoCard` ganha `variant: "gerencia" | "recepcao"`** (default `"gerencia"`, zero mudança para o caller atual) em vez de um componente novo — convenção §8 "use antes de inventar". No modo recepção: oculta a data (a tela é só hoje), oculta "Editar" e "Cancelar" (exclusivos da gerência), adiciona ação "Consulta seguinte" (navegação pura, sem PATCH) e um **chip de origem** — derivado de `slot`: vazio → "Encaixe", presente → "Agendamento". Derivar de `slot` (imutável na prática) em vez de `status` (livre) mantém a origem estável quando um walk-in muda de status; passes na #9 entram como terceira origem vinda de outra fonte. Cancelado: badge de erro existente + opacidade reduzida no modo recepção, sem ações de chegada (lógica `quickActionsVisible` atual já cobre).

6. **Remarcar na Recepção** — mesma semântica da gerência (BR-AF-AGD-010): PATCH `status: "remarcado"` primeiro, depois navega para a gerência com os params de pré-preenchimento. "Consulta seguinte" só navega, sem PATCH.

## Contrato de API

Nenhum endpoint novo. A Recepção reutiliza os três já existentes (todos atrás do auth middleware, papel `roles.atendimento ∈ {membro, atendente}`):

| Método | Rota | Uso na Recepção |
|--------|------|------------------|
| GET | `/api/v1/atendimento/agendamentos?date=YYYY-MM-DD` | Lista do dia (`date` = hoje local) |
| POST | `/api/v1/atendimento/agendamentos` | Registrar encaixe (`walkin: true`) |
| PATCH | `/api/v1/atendimento/agendamentos/{id}` | Ações rápidas de status (`confirmado`/`agendado`/`no-show`/`remarcado`) |

## Modelo de dados Firestore

Sem mudança no schema, nas rules ou nos indexes. A origem do item é **derivada** no cliente (`slot` vazio → encaixe), não persistida.

## Smoke end-to-end (Playwright)

**Aplica?** Sim — duas rotas novas, mudança de navegação do hub e fluxo de interação multi-passo (encaixe → chegada → atalho).

O teste existente `frontend/e2e/atendimento.test.ts` **quebra com esta feature** (asserta a lista/walk-in direto em `/atendimento`, que vira hub) — atualizá-lo, não criar arquivo paralelo.

- **Matriz de acesso por role** (mesmas asserções para as três rotas: `/atendimento`, `/atendimento/agendamentos`, `/atendimento/recepcao`):

  | Rota | sem-role | almoco | atendimento | gestao (admin) |
  |------|----------|--------|-------------|----------------|
  | as três | redireciona `/espera` | redireciona `/` | acessa | redireciona `/` (não tem `roles.atendimento`) |

- **Happy-path crítico** (logado como `atendimento`):
  1. Hub: `/atendimento` mostra os 4 cards; clicar em Recepção → `/atendimento/recepcao`; clicar em Agendamentos → `/atendimento/agendamentos`.
  2. Recepção: registrar encaixe (nome único por execução) → aparece na lista do dia com origem "Encaixe" → "Confirmar chegada" → badge "Confirmado".
  3. Atalho: "Consulta seguinte" em um item → navega para `/atendimento/agendamentos?novo=1&nome=…` → form de novo agendamento aberto com nome pré-preenchido.

- **Seed novo?** Reusa seed existente (`users.ts` já tem role `atendimento`). Manter o padrão de idempotência do teste atual (limpeza/nome único por execução).

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/src/routes/(app)/atendimento/agendamentos/+page.svelte` | Tela de gerência (movida via `git mv` da rota atual; não é criação do zero) |
| `frontend/src/routes/(app)/atendimento/recepcao/+page.svelte` | Tela de Recepção do dia |
| `frontend/src/lib/components/atendimento/AgendamentoCard.test.ts` | Vitest do componente: variant recepcao (chip de origem, ações visíveis/ocultas por status, consulta seguinte) |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `frontend/src/routes/(app)/atendimento/+page.svelte` | Conteúdo substituído pelo hub de cards (após o `git mv` do conteúdo atual) |
| `frontend/src/routes/(app)/atendimento/agendamentos/+page.svelte` | Pós-move: `backHref`/`backLabel` → hub; leitura de `?novo=1&nome=&telefone=` no mount |
| `frontend/src/lib/components/atendimento/AgendamentoCard.svelte` | Prop `variant`, ação "Consulta seguinte", chip de origem, ocultar data/Editar/Cancelar e dim de cancelado no modo recepção |
| `frontend/src/app.html` | Subset Material Symbols: adicionar `door_open`, `volunteer_activism`, `calendar_month`, `event_upcoming` (convenção frontend §8 — mesmo passo do ícone) |
| `frontend/e2e/atendimento.test.ts` | Matriz das 3 rotas + happy-paths novos (ver seção Smoke) |

## Dependências entre passos

Numeração conforme tasks.md:

- Passo 2 (prefill na gerência) depende do Passo 1 (o arquivo precisa estar na rota nova antes de ser editado)
- Passo 3 (hub) depende do Passo 1 (o hub ocupa o path do arquivo movido)
- Passo 5 (Vitest do card) depende do Passo 4 (variant precisa existir)
- Passo 6 (tela de Recepção) depende dos Passos 2 e 4 (atalhos usam os query params da gerência; lista usa a variant do card)
- Passo 7 (e2e) depende dos Passos 3 e 6 (rotas e fluxos precisam existir)
- Passo 8 (checks) é o último

## Paralelização

- Trilha A (Passos 1 → 2 → 3, rotas) e Trilha B (Passos 4 → 5, componente) são independentes entre si e podem rodar concorrentes — nenhum arquivo em comum.
- Passo 6 sincroniza as duas trilhas (precisa de 2 e 4).
- File locks: Passos 1, 2 e 3 tocam os paths de `(app)/atendimento/+page.svelte` / `agendamentos/+page.svelte` — estritamente sequenciais. Passo 3 também toca `app.html` (subset), que nenhum outro passo toca.

## Riscos e questões em aberto

- ~~Divergência no `no-show`~~ **resolvido pelo user (2026-07-03):** `no-show` é estado próprio, setado explicitamente; não há reversão para `agendado`. O comportamento existente do card ("Confirmar chegada" disponível em item `no-show`) permanece. Analyst.md corrigido.
- **Query params como contrato interno:** `?novo=1&nome=&telefone=` é um contrato implícito entre Recepção e gerência dentro do mesmo app; se a gerência renomear os params, o atalho quebra silenciosamente. Mitigação: o e2e do happy-path 3 cobre exatamente esse contrato.
- **`todayLocal()` duplicada:** a gerência já tem `todayLocal()` local ao componente; a Recepção precisa da mesma função. Extrair para `$lib` (ex.: `$lib/format.ts` ou helper próprio) em vez de copiar — decidir no Passo 6 conforme onde couber melhor; qualquer que seja, uma única definição.
- **Encaixe pela Recepção com data ≠ hoje:** o form permite ajustar a data (regra dos 15 dias), e o item some da lista do dia após criar. Comportamento previsto no Analyst (edge case), mas pode surpreender o voluntário — o snackbar de sucesso já dá o feedback de criação.
- **Virada de dia com tela aberta:** sem tratamento automático (Analyst). A lista só atualiza em refetch pós-mutação ou reload.

## Checklist do Architect

- [x] Abordagem encaixa no padrão existente (hub do Almoço, guard por layout, componente com variant)
- [x] Contrato de API definido — nenhum endpoint novo; os três reutilizados documentados
- [x] Mudança de Firestore identificada — explicitamente nenhuma
- [x] Auth + checagem de role antes de I/O — guard existente em `atendimento/+layout.svelte` cobre as subrotas; backend já valida papel
- [x] Mutação com audit — todas as mutações reutilizam endpoints existentes que já commitam audit atômico
- [x] CORS — sem mudança de origin
- [x] Plano de teste cobre componente (Vitest) — sem service/handler novos para testar
- [x] Smoke e2e decidido: aplica, escopo fixado (matriz 3 rotas + 3 happy-paths), atualiza teste existente
- [x] Nenhum passo modifica vários arquivos não relacionados (exceção declarada: ícone + subset no mesmo passo, exigência da convenção §8)
- [x] Paralelização e file locks declarados
- [x] Frontend: guards reativos com `if (browser)` já existentes e intocados; sem store novo; nenhuma mudança de logout
- [x] pt-BR em todas as strings de UI novas
