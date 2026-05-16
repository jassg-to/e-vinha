# Critic Review: Correções da tela de reservas

> Fase 3 — Stress-test do plano. Aprovado antes de codar.

## Resumo

Plano sólido e bem escopado para uma mudança 100% frontend. As três premissas
arriscadas foram verificadas no código e se sustentam: (1) `apiFetch` anexa `status` ao
erro lançado ([api.ts:153-155]), então o gatilho `status === 409` é consumível; (2)
**todos** os 409 de create/update no backend são gated por `!p.Force`
([reserva_service.go:603-648] create, [810-887] update) — nenhum 409 retorna sob
`force=true`, fechando o loop de override; (3) toda falha de integridade é 400 (item
duplicado, categoria inválida, etc.) e o produtoId novo inexistente é 404
([reserva_service.go:716]) — ambos corretamente caem no snackbar sem oferecer override.
O padrão de scroll do caixa ([caixa/+page.svelte:361]) e a estrutura de seed/cleanup do
e2e existente também conferem. **Nenhum blocker.** Os riscos reais são de execução do
Coder: tipo dos botões dentro do `<form>`, o seed do teste de override, e a perda de
acesso à divisão estrutural no intervalo até o caixa existir.

## Findings

### Correção

- 🟡 **Botões da confirmação de override podem re-submeter o form.** O m3-svelte `Button`
  renderiza um `<button>` nativo; sem `type` explícito, dentro de um `<form>` ele assume
  `type="submit"`. O próprio codebase já trata isso como convenção ([novo/+page.svelte:78]
  usa `type="submit"`, [novo/+page.svelte:81] usa `type="button"` no Cancelar). Se
  `OverrideConfirm` for renderizado **dentro** do `<form>` e seus botões não forem
  `type="button"`, "Forçar mesmo assim" dispararia `onconfirm` (→ `enviar(true)`) **e** o
  submit do form (→ `enviar(false)`) no mesmo clique — duplo envio. Mitigação: ou renderizar
  `OverrideConfirm` como irmão fora do `<form>` (como já faz o card de cancelamento atual em
  [reservas/[reservaId]/+page.svelte:159-184], que é sibling do `</form>`), ou marcar os
  botões internos como `type="button"`. Garantir um dos dois no Passo 1/3/4.

- 🟢 **Re-envio idêntico exceto `force`.** O Analyst exige "sem revalidação divergente". A
  refatoração `enviar(force)` deve continuar enviando `name: name.trim()` (como o `onSubmit`
  atual em [reservas/[reservaId]/+page.svelte:78]) e ler `items`/`productItems`/`contact` do
  `$state` corrente — sem normalização extra só na 2ª tentativa. Coder detail; tasks já dizem
  "mesma operação".

- 🟢 **Limpar `overrideMotivo` no início de `enviar()`** (já capturado no Architect risco #4 e
  no Passo 3): impede confirmação obsoleta reaparecer ao corrigir o form e reenviar.

### Encaixe arquitetural

- 🟢 Reusa o padrão de expansão por-item da lista (`pagandoReservaId` → `cancelandoReservaId`),
  componente apresentacional para a confirmação, runes Svelte 5. Sem store novo, sem `goto` em
  `$effect` — guards reativos intocados. Conforme [.claude/conventions/frontend-svelte.md].

- 🟢 **Imports órfãos após remoção.** Passo 3 remove o card de cancelamento; se `OverrideConfirm`
  passar a render fora do `<form>`, o import de `Card` em
  [reservas/[reservaId]/+page.svelte:5] pode ficar sem uso → `svelte-check`/eslint reclama. Idem
  imports `checkIn`/`undoCheckIn` na lista (Passo 2 já prevê removê-los). Limpeza trivial; o
  `npm run check` final pega.

### Integridade de dados

- 🟢 Nenhuma escrita nova no Firestore; nenhuma mudança de schema/rules/index/região. As mutações
  (`createReserva`/`updateReserva`/`deleteReserva`) já fazem capacidade/estoque + audit em
  transação no backend e não são tocadas. Conforme AD-002 e AD-026 (override Opção C inalterado).

- 🟢 **Cancelar na lista vs. check-in concorrente** (Architect risco): a UI esconde o botão por
  `r.checkedInAt`, mas o backend é autoridade (409 RSV-015, [reserva_service.go:445]). O Passo 2
  trata o erro de `deleteReserva` com snackbar — degradação correta, não corrompe estado.

### Segurança

- 🟢 Sem rota nova, sem gate novo. As rotas `/almoco/eventos/{id}/reservas*` já são guardadas por
  `roles.almoco`. `actorUID` continua vindo do middleware no backend. Nada exposto.

### Testes

- 🟡 **Seed do e2e de override (Passo 5c) precisa de cuidado para o motivo ser determinístico.**
  Para o 409 vir do gate de **capacidade vegana** (e não de "reservas encerradas"), o 2º evento
  semeado deve ter `reservationsOpen=true` **e** `veganRemaining=0`; e o teste precisa selecionar
  `type=vegana` no `ReservaItemsEditor` (o e2e atual só mexe em `select[name="categoria"]`, então
  o seletor de `type` ainda não está exercitado em teste — o Coder terá que descobri-lo). Se o
  evento ficar `reservationsOpen=false`, o backend retorna 409 "reservas encerradas" **antes** do
  gate de capacidade ([reserva_service.go:603-604]) e a asserção do motivo passa a verificar a
  mensagem errada. Asserir a mensagem específica de capacidade (ou no mínimo presença do card) e
  fixar o seed deixa o teste estável.

- 🟢 Os 3 happy-paths cobrem **submit real + asserção pós-mutação** (cancelar→some;
  override→confirma→sucesso na lista), não só navegação — atende o critério anti-falso-conforto.
  Idempotência via `beforeAll`/`afterAll` com `Bearer owner` (espelha o padrão de
  [reservas.test.ts:55-86]). Sem unit Vitest é coerente com o stub de testing frontend; a
  control-flow do override fica coberta só pelo e2e — aceitável para Medium.

- 🟢 Regressão: os 2 testes existentes usam "Criar reserva" e asserções de texto que sobrevivem à
  mudança de botões da lista.

### Tooling e env

- 🟢 Sem env var nova, sem secret novo, sem `.env.*`. `just check`/`just lint` cobrem a validação.

### Paralelização

- 🟢 File locks corretos: 1 arquivo por passo. Passo 2 (lista) independente; Passos 3/4 paralelos
  entre si e ambos dependentes do Passo 1 (compilação de `OverrideConfirm`); Passo 5 toca só
  `reservas.test.ts` e depende de 2/3/4. Sem dois passos no mesmo arquivo.

### Completude

- 🟢 `status.json.total_steps = 6` bate com `tasks.md`. Delta REMOVIDO (check-in/dividir, checkbox
  `force`, botão+card de cancelar no editor) e MODIFICADO/ADICIONADO estão todos cobertos por
  passos. Sem listener `onSnapshot` novo (a lista usa fetch em `onMount`, não realtime aqui).

### Deploy / CI

- 🟢 Nada de novo: sem coleção nova, sem `firestore.rules`, sem variable de GitHub Environment.

### Escopo

- 🟡 **Divisão estrutural fica inacessível no intervalo.** AD-029 registra que a divisão pela
  **tela de reserva** é "o único contexto ligado hoje" — a rota
  [reservas/[reservaId]/dividir/+page.svelte] existe e funciona. Remover o botão "Dividir" da
  lista (Passo 2) deixa essa capacidade **sem nenhum ponto de entrada na UI** até o fluxo do
  caixa existir (que o Analyst confirma não implementado). O Analyst resolve isso explicitamente
  ("check-in e divisão passam a ser exclusivos do caixa"), então é **intencional e em escopo** —
  mas vale a confirmação consciente: o reservador perde a divisão estrutural na interface durante
  o intervalo. Sem cleanup necessário (rota e endpoint permanecem para o caixa reusar). Não
  bloqueia; sinalizado para visibilidade.

- 🟢 "Registrar pagamento" preservado (decisão do usuário); nada além do Analyst é implementado.

### Contradição com AD/MEMORY

- 🟢 Nenhum AD/blocker em [specs/STATE.md] contradiz o plano. AD-026 (override Opção C) e AD-029
  (semântica da divisão) são respeitados — o backend não é tocado. AD-027 (estrutura
  `type/categoria/quantidade`) compatível com o `enviar(force)`.

## Veredito

- [x] **Aprovado** — sem blockers, prosseguir para Fase 4 (Coder)
- [ ] **Precisa revisão** — blockers encontrados, Architect.md deve ser atualizado

## Mudanças necessárias (se revisão)

Nenhum blocker 🔴. Os 🟡 são instruções de execução para o Coder, não revisão do plano:

1. **Passo 1/3/4** — garantir que `OverrideConfirm` renderize fora do `<form>` **ou** que seus
   botões sejam `type="button"`, evitando duplo-submit (segue a convenção de
   [novo/+page.svelte:81]).
2. **Passo 5c** — semear o 2º evento com `reservationsOpen=true` **e** `veganRemaining=0`,
   selecionar `type=vegana` no editor, e asserir a mensagem de capacidade vegana (não só presença
   genérica do card) para o teste de override ser determinístico.
3. **Passo 2 (nota de escopo)** — confirmar com o usuário, se ainda não confirmado, que a divisão
   estrutural ficar inacessível na UI até o caixa existir é aceitável (decisão já registrada no
   Analyst; nenhuma ação de código além de remover o botão).
