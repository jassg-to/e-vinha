# Tasks: Preço infantil configurável

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.
> Convenção de nomes: `preco` + CamelCase(categoria) → `precoAdulto`, `precoInfantil`, `precoPote`, `precoTakeoutCompleto`. Ordem em UI: adulto → infantil → só o pote → takeout completo.

### Camada: Backend (types/service/handler)
- [x] Passo 1: [types.go](../../backend/internal/almoco/types.go) — renomear no `Evento` e nos dois payloads: `PrecoPresencial`→`PrecoAdulto`, `PrecoTakeoutSoPote`→`PrecoPote`, `PrecoTakeoutCompleta`→`PrecoTakeoutCompleto`; adicionar `PrecoInfantil`. Ordenar adulto/infantil/pote/takeout-completo. Atualizar comentários.
- [x] Passo 2: [service.go](../../backend/internal/almoco/service.go) — `eventoData()` grava as 4 chaves novas (`precoAdulto`/`precoInfantil`/`precoPote`/`precoTakeoutCompleto`); `snapToEvento()` lê as 4; renomear+adicionar nos dois loops `[]*int` de `> 0`, no nil-check de 1º evento, nos `pickInt` de cópia e no bloco de aplicação do PATCH.
- [x] Passo 3: [reserva_service.go](../../backend/internal/almoco/reserva_service.go) — `aPagar()` `switch` usa os 4 campos homônimos; `case "infantil"` → `item.Quantidade * ev.PrecoInfantil` (sem `/2`); atualizar comentário (remover floor).

### Camada: Backend tests
- [x] Passo 4 (R2-B1): [reserva_service_test.go](../../backend/internal/almoco/reserva_service_test.go) — renomear todo `Evento{Preco...}` (o compilador pega: `PrecoPresencial`→`PrecoAdulto` etc.). **Dois testes de pricing infantil a tratar, não um:**
  - Remover `TestAPagar_InfantilFloor` (~linha 347) — o floor deixa de existir.
  - **Atualizar `TestAPagar_Infantil` (~linha 289):** hoje seta só `PrecoPresencial: 2500` e espera `1250` (= floor). Após o Passo 3, sem `PrecoInfantil` setado o `aPagar` retorna **0** e o teste fica vermelho. Setar `PrecoInfantil` explícito no fixture e ajustar o esperado.
  - Os demais `TestAPagar_*` (Adulto/Pote/TakeoutCompleto/ComProductItems/Payments) só precisam do rename de campo (compilação) — não setam infantil, valor inalterado.
  - Novo caso: `PrecoInfantil` explícito **≠** `floor(PrecoAdulto/2)` (ex.: `PrecoAdulto: 2500`, `PrecoInfantil: 1000` → `aPagar` de 1 infantil = `1000`, não `1250`) — prova que não é mais derivado.
- [x] Passo 5: [service_test.go](../../backend/internal/almoco/service_test.go) — renomear payloads; validação `<= 0` cobrindo `precoInfantil`; 1º evento exige `precoInfantil`.
- [x] Passo 6: [handler_test.go](../../backend/internal/almoco/handler_test.go) — renomear campos nos payloads de teste.
- [x] Passo 7: [service_integration_test.go](../../backend/internal/almoco/service_integration_test.go) + [reserva_integration_test.go](../../backend/internal/almoco/reserva_integration_test.go) — renomear seeds/payloads; cópia e PATCH de `precoInfantil`; reserva infantil com `precoInfantil` explícito (≠ metade) → `aPagar` reflete o configurado; ajustar asserts de doc completo.
- [x] Passo 7b (gate): `just be` (vet + test) limpo.

### Camada: Frontend (tipos/rotas/componentes)
- [x] Passo 8: [types.ts](../../frontend/src/lib/types.ts) + [api.ts](../../frontend/src/lib/api.ts) — renomear os 3 campos e adicionar `precoInfantil` na interface `Evento` e nos dois payloads.
- [x] Passo 9: [eventos/novo/+page.svelte](../../frontend/src/routes/(app)/almoco/eventos/novo/+page.svelte) — renomear os 3 `$state` de preço + **adicionar** `precoInfantil` (→ 4 `$state` de preço; capacidades carne/vegana permanecem). Pré-preenche os 4 dos campos do `latest`, `optionalCents(...)` para os 4, 4 `TextField` na ordem adulto/infantil/só o pote/takeout completo com rótulos "Preço adulto/infantil/só o pote/takeout completo (CAD)", `required={primeiroEvento}`. **O campo infantil novo usa `type="text" inputmode="decimal"` igual aos outros preços** (não `type="number"` — evita o trap L-001).
- [x] Passo 10: [eventos/[id]/+page.svelte](../../frontend/src/routes/(app)/almoco/eventos/[id]/+page.svelte) — idem edição: renomear 3 + adicionar `precoInfantil`, carrega os 4 do `found`, `requiredCents(...)` para os 4, 4 `TextField` na ordem nova `required`, campo infantil `type="text" inputmode="decimal"`.
- [x] **Passo 10-nota (R2-B2): NÃO uniformizar a fiação das capacidades.** Os dois forms divergem de propósito: `novo/+page.svelte` usa `inputmode="numeric"` nas capacidades; `[id]/+page.svelte` usa `type="number"`. Em **ambos**, o seletor e2e `input[inputmode="decimal"]` conta **só os preços**. Mexer nisso (ex.: trocar capacidade para `inputmode="decimal"`) quebraria os índices `nth()` do e2e silenciosamente. Tocar apenas os campos de preço.
- [x] Passo 11: [eventos/+page.svelte](../../frontend/src/routes/(app)/almoco/eventos/+page.svelte) — renomear `ev.preco*`, relabelar o `<dl>` (Adulto/Só o pote/Takeout completo), adicionar linha "Infantil".

### Camada: Frontend tests
- [x] Passo 11b: [api.test.ts](../../frontend/src/lib/api.test.ts) — renomear `precoPresencial`→`precoAdulto` nos payloads asseridos.
- [x] Passo 11c (gate): `just web` (lint + check + build) + `just test-web` limpos.

### Camada: Smoke e2e (Playwright)
- [x] Passo 12a: [almoco-eventos.test.ts](../../frontend/e2e/almoco-eventos.test.ts) — preencher 4 preços (infantil ≠ metade) no create; reindexar inputs `decimal` (adulto/infantil/pote/completo).
- [x] Passo 12b (R2-W1): [reservas.test.ts](../../frontend/e2e/reservas.test.ts) — renomear chaves do seed + adicionar `precoInfantil` (adulto `2500`, infantil `1000`). **O teste atual NÃO assere "A pagar" — isto é assert NOVO, não edição de um existente.** Adicionar fluxo: criar reserva com item categoria `infantil` (qtde 1) → a reserva cai em estado `devendo` → a lista (`reservas/+page.svelte`) renderiza `A pagar: $10.00`. Assertar `$10.00` (= infantil `1000`), provando que não é `$12.50` (floor). Conferir que o resumo de itens esperado bate com o novo conjunto de itens semeado.
- [x] Passo 12c: [caixa.test.ts](../../frontend/e2e/caixa.test.ts) + [almoco-produtos.test.ts](../../frontend/e2e/almoco-produtos.test.ts) — renomear as 3 chaves no `updateMask.fieldPaths` **e** nos campos tipados; adicionar `precoInfantil`.
- [x] Passo 12d: e2e de submit rodado ao vivo (`just all`) — AD-023, L-001. **14/14 passaram**, incl. `reserva infantil: A pagar reflete precoInfantil configurado (não floor)` ($10.00 = infantil 1000, não $12.50/floor) e `admin cria primeiro evento` (4 preços via inputmode=decimal).

### Camada: Docs / specs
- [x] Passo 13: atualizar **docs canônicas atuais**:
  - [eventos.md](../../docs/business-rules/almoco-fraterno/eventos.md) — EVT-021 (tabela: `adulto→preco_adulto`, `infantil→preco_infantil` sem floor, `takeout-completo→preco_takeout_completo`, `pote→preco_pote`), EVT-022 (nuance: infantil independente, sem vínculo com adulto), EVT-003 (renomear campos copiados + incluir `preco_infantil`).
  - [reservas.md](../../docs/business-rules/almoco-fraterno/reservas.md) — RSV-009 (4 nomes novos; `infantil = quantidade × preco_infantil`, **remover** a nota de floor/divisão inteira).
  - [STATE.md](../STATE.md) — novo AD: supersede **apenas** o bullet de pricing infantil (`precoPresencial/2` floor) do AD-027 + registra a renomeação de vocabulário (decisão 2026-06-07). Deixar intactos os outros dois bullets do AD-027 (dine-in/takeout estrutural; `float64`/peso 0.5).
  - [ROADMAP.md](../ROADMAP.md) — marcar `preco-infantil` ✅ + atualizar descrição que cita `floor(preco_presencial/2)`.
- [x] Passo 13b (R1-W1): **docs já obsoletas — NÃO fazer field-rename cego.** [docs/design.md](../../docs/design.md) e [docs/journeys-reservador-feijoada.yaml](../../docs/journeys-reservador-feijoada.yaml) descrevem o modelo **pré-AD-027** (`mode`/`adults`/`children`, meia-entrada condicional a modo presencial) — já superseded por `reservas-modos`. Renomear só o token de campo nesses arquivos seria maquiar doc stale e induziria a erro. Ação: **não** alterar o conteúdo de modelo; no máximo adicionar uma linha de nota de staleness no topo se ainda não houver. Registrar a decisão no comentário do passo. (Re-rotular o modelo inteiro é trabalho separado, fora desta mordida.)
  - **Decisão (2026-06-07):** Conforme instruído, **nenhum** field-rename feito nesses dois arquivos. Ambos já descreviam o modelo pré-AD-027 inteiro (`mode`/`adults`/`children`, `preco_presencial/2`) e não tinham nota de staleness. Adicionada uma nota de staleness no topo de cada um, apontando para `docs/business-rules/almoco-fraterno/` como fonte canônica e citando AD-027/AD-028. Conteúdo de modelo intacto — re-rotulagem completa fica para mordida separada.

### Camada: Config / cleanup
- [x] Passo 14: limpar dados de teste do emulador (reset) **antes** de qualquer verificação manual/e2e — chaves antigas órfãs em evento legado tornariam todos os preços `0`. **Satisfeito pelo restart limpo:** `just emulators` roda sem `--import` e `firebase.json` não define caminho de import → o emulador subiu vazio (porta 8080 estava livre antes do `just all`). Sem chaves legadas; cada smoke ainda limpa o próprio seed no `beforeAll`/`afterAll`.
