# Tasks: Unificação dos modos de prato da reserva

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.

---

### Camada: Pré-requisito — limpeza de dados de teste

- [x] **Passo 0** — Limpar coleção `eventos` do emulador Firestore
  - Com o emulador rodando (`just emulators`), apagar todos os documentos de `eventos` (e subcoleções `reservas`, `produtos`) via REST API do emulador:
    ```powershell
    $BASE = "http://localhost:8080/v1/projects/test-evinha/databases/(default)/documents"
    $headers = @{ Authorization = "Bearer owner" }
    $docs = (Invoke-RestMethod -Uri "$BASE/eventos" -Headers $headers).documents ?? @()
    foreach ($d in $docs) {
      Invoke-RestMethod -Method DELETE -Uri "http://localhost:8080/v1/$($d.name)" -Headers $headers
    }
    ```
  - Alternativa: reiniciar o emulador (`Ctrl+C` em `just emulators` → `just emulators` novamente) — apaga tudo automaticamente.
  - **Por que:** documentos de evento/reserva gravados no formato antigo `(type, mode, adults, children)` pelos testes anteriores causam leituras incoerentes no `snapToReserva` novo, podendo mascarar bugs nos integration tests sem nenhum sinal de erro.
  - **Done when:** `GET http://localhost:8080/v1/projects/test-evinha/databases/(default)/documents/eventos` retorna `{}` (sem `documents`), ou emulador recém-iniciado.

---

### Camada: Backend types

- [x] **Passo 1** — `backend/internal/almoco/reserva_types.go`
  - Em `ReservaItem`: remover campos `Mode string`, `Adults int`, `Children int`; adicionar `Categoria string` (json:`"categoria"`) e `Quantidade int` (json:`"quantidade"`).
  - Em `ReservaItemPayload`: mesma troca.
  - **(R2-W3)** Reescrever o comentário de divergência de wire format em `reserva_types.go:6-7` por inteiro — hoje ele fala de "`mode` usa ASCII `takeout-so-pote`", mas `mode` deixa de existir. Novo comentário deve referir-se a `categoria` ASCII (`takeout-completo`, sem acento), sem deixar a palavra `mode` órfã.
  - **Done when:** `go build ./...` compila com os novos campos.

- [x] **Passo 2** — `backend/internal/almoco/types.go`
  - Em `Evento`: `MeatRemaining int` → `MeatRemaining float64`; `VeganRemaining int` → `VeganRemaining float64`.
  - `MeatCapacity` e `VeganCapacity` permanecem `int`.
  - **Done when:** `go build ./...` compila.

---

### Camada: Backend service helpers (Evento)

- [x] **Passo 3** — `backend/internal/almoco/service.go`
  - Ler o arquivo completo antes de editar (Architect não leu — risco 1).
  - Adicionar `toFloat64(v interface{}) float64` (trata `float64` e `int64`; devolve 0 caso contrário).
  - Atualizar `snapToEvento`: ler `meatRemaining`/`veganRemaining` com `toFloat64` em vez de `toInt`.
  - Atualizar `CreateEvento`: inicializar `MeatRemaining: float64(meatCapacity)` e `VeganRemaining: float64(veganCapacity)`.
  - Atualizar `UpdateEvento` (linhas ~335-343): hoje `consumo := ev.MeatCapacity - ev.MeatRemaining` vira `int - float64` → **não compila**. Corrigir para `consumo := float64(ev.MeatCapacity) - ev.MeatRemaining` e `ev.MeatRemaining = float64(*p.MeatCapacity) - consumo`. **(R2-W1)** Aplicar o **mesmo cast nos DOIS blocos** — `MeatCapacity`/`MeatRemaining` E `VeganCapacity`/`VeganRemaining`. Fácil corrigir só o meat e deixar o vegan quebrando o build.
  - **Done when:** `go vet ./...` passa.

---

### Camada: Backend service reservas

- [x] **Passo 4** — `backend/internal/almoco/reserva_service.go` — helpers puros
  - Adicionar `categoriaWeight(cat string) float64`: `"infantil" → 0.5`, resto → `1.0`.
  - Adicionar `isDineIn(cat string) bool`: `"adulto"|"infantil" → true`, resto → `false`.
  - Substituir `validModes` por `validCategorias` com os 4 valores.
  - Reescrever `capacityDelta(items []ReservaItem) (meat, vegan float64)`: usa `categoriaWeight(item.Categoria) * float64(item.Quantidade)`.
  - Reescrever `aPagar`: switch em `item.Categoria`, usa `item.Quantidade`.
  - **Done when:** `go vet ./...` passa; funções puras existem e têm assinaturas corretas.

- [x] **Passo 5** — `backend/internal/almoco/reserva_service.go` — validação e persistência
  - Reescrever `validateReservaPayload`: unicidade key `item.Type+"|"+item.Categoria`; checar `validCategorias[item.Categoria]`; checar `item.Quantidade < 1`; remover o check "children em takeout". Mensagens 400 em pt-BR.
  - Reescrever `snapToReserva`: ler `"categoria"` e `"quantidade"` do mapa Firestore.
  - Reescrever `payloadToItems`: mapear `Categoria`/`Quantidade`.
  - Reescrever `reservaData`: persistir `"categoria"` e `"quantidade"` nos mapas de items.
  - **Done when:** `go vet ./...` passa.

- [x] **Passo 6** — `backend/internal/almoco/reserva_service.go` — service methods (floating capacity)
  - `CreateReserva`, `UpdateReserva`, `DeleteReserva`: atualizar as variáveis locais `newMeat`/`newVegan`/`meatΔ`/`veganΔ` para `float64` (elas virão de `capacityDelta` que agora retorna float64). Atualizar as `firestore.Update` para escrever os valores float64 (`{Path: "meatRemaining", Value: newMeat}`).
  - **Done when:** `go build ./...` compila sem erros de tipo.

---

### Camada: Backend tests

- [x] **Passo 7** — `backend/internal/almoco/reserva_service_test.go`
  - Reescrever todos os `ReservaItemPayload` usados nos testes para usar `Categoria`/`Quantidade` (remover `Mode`/`Adults`/`Children`).
  - Remover `TestCreateReserva_TakeoutWithChildrenRejected` e `TestUpdateReserva_TakeoutWithChildrenRejected` (validação eliminada).
  - Renomear/reescrever `TestCreateReserva_InvalidModeRejected` → `TestCreateReserva_InvalidCategoriaRejected`.
  - Reescrever `TestCapacityDelta_*`: novos itens com `Categoria`/`Quantidade`; adicionar:
    - `TestCapacityDelta_InfantilHalfWeight`: `{Type:"tradicional", Categoria:"infantil", Quantidade:1}` → `meat=0.5, vegan=0`.
    - `TestCapacityDelta_MixedAdultoInfantil`: adulto 2 + infantil 1 → `meat=2.5`.
    - `TestCapacityDelta_Takeout`: `pote` e `takeout-completo` → peso 1.0 cada.
  - Reescrever `TestAPagar_*`: novas categorias, sem `Adults`/`Children`/`Mode`.
    - `TestAPagar_Adulto`: quantidade 2 adulto → `2 × precoPresencial`.
    - `TestAPagar_Infantil`: quantidade 1 infantil → `1 × (precoPresencial/2)`.
    - `TestAPagar_Pote`: quantidade 3 pote → `3 × precoTakeoutSoPote`.
    - `TestAPagar_TakeoutCompleto`: quantidade 2 takeout-completo → `2 × precoTakeoutCompleta`.
    - **(R2-B2 — preservar regressão de piso)** Adaptar `TestAPagar_CriancaFloor1501` (linha 288) → `TestAPagar_InfantilFloor`: `Categoria:"infantil"`, `Quantidade:1`, com `PrecoPresencial` **ímpar** (ex.: 1501) → esperar piso por divisão inteira (`750`). O Analyst (linha 58) e o Delta (linha 20) prometem "infantil = precoPresencial/2 (piso) como hoje" — sem esse teste a regressão de piso fica descoberta. Não apenas remover o teste antigo.
  - **(R2-W2 — verbos de formato)** Ao reescrever os `TestCapacityDelta_*`, `capacityDelta` agora retorna `float64`. As comparações `!= 6` compilam (constante não-tipada), mas os `t.Fatalf`/`t.Errorf` existentes com `%d` (ex.: linhas ~205, 208, 217, 220, 228) sobre os retornos float64 **quebram `go vet`** — trocar `%d` → `%g` (ou `%v`) nesses formatadores.
  - **Done when:** `go test ./internal/almoco/...` (sem emulator) passa verde **e** `go vet ./...` passa.

- [x] **Passo 7b** — `backend/internal/almoco/reserva_handler_test.go` **(R1-B1 — blocker)**
  - Atualizar os `ReservaItemPayload` literais nas linhas 41, 133, 172: de `{Type: "tradicional", Mode: "aqui", Adults: N}` para `{Type: "tradicional", Categoria: "adulto", Quantidade: N}`.
  - **Por que:** este arquivo de teste de handler não está no escopo original mas referencia `Mode`/`Adults`, removidos no Passo 1. Sem a atualização o pacote `almoco_test` não compila e **todo** `go test ./...` falha (não só os testes de handler).
  - **Done when:** `go vet ./...` e `go test ./internal/almoco/...` (sem emulator) compilam.

- [x] **Passo 8** — `backend/internal/almoco/reserva_integration_test.go`
  - Atualizar todos os `ReservaItemPayload` para usar `Categoria`/`Quantidade`.
  - **Done when:** `just test` (com emulator) passa.

- [x] **Passo 9** — `backend/internal/almoco/service_integration_test.go` **(R1-W2 — escopo afinado)**
  - As comparações `!= 90` / `!= 10` (linhas 116, 206, 209) **compilam normalmente** com `float64` (constante não-tipada converte) — não precisam mudar.
  - O que **quebra `go vet`** são os verbos `%d` aplicados a `float64`: linha 117 (`meat=%d vegan=%d`, args `created.MeatRemaining`/`created.VeganRemaining`) e linhas 210-211 (`copied.MeatRemaining`/`copied.VeganRemaining`). Trocar `%d` → `%g` (ou `%v`) nesses `t.Errorf`.
  - **Done when:** `go vet ./...` passa e `just test` passa.

---

### Camada: Frontend types/API

- [x] **Passo 10** — `frontend/src/lib/types.ts`
  - `ReservaItem`: remover `mode`, `adults`, `children`; adicionar `categoria: "adulto" | "infantil" | "pote" | "takeout-completo"` e `quantidade: number`.
  - `Evento.meatRemaining` e `Evento.veganRemaining` já são `number` em TS — sem mudança de tipo (TS `number` cobre float).
  - **Done when:** `npm run check` compila.

- [x] **Passo 11** — `frontend/src/lib/api.ts`
  - `ReservaItemPayload`: remover `mode`, `adults`, `children`; adicionar `categoria: "adulto" | "infantil" | "pote" | "takeout-completo"` e `quantidade: number`.
  - **Done when:** `npm run check` compila.

---

### Camada: Frontend componentes

- [x] **Passo 12** — `frontend/src/lib/format.ts`
  - Adicionar e exportar `formatCapacity(n: number): string`:
    - Se `n % 1 === 0` → `String(Math.round(n))` (ex.: `90`)
    - Caso contrário → `n.toFixed(1)` (ex.: `89.5`) — ponto como decimal (JavaScript nativo)
  - **Done when:** função exportada; `npm run check` compila.

- [x] **Passo 13** — `frontend/src/lib/components/ReservaItemsEditor.svelte`
  - Remover `<select>` de Modo e os inputs `Adultos`/`Crianças` (com o condicional `{#if item.mode === "aqui"}`).
  - Adicionar `<select name="categoria">` de Categoria com 4 `<option>`: `adulto → "Adulto"`, `infantil → "Infantil"`, `pote → "Só o pote"`, `takeout-completo → "Takeout completo"`. **(R1-W1)** O atributo `name="categoria"` é necessário para o smoke (Passo 18) distinguir este `<select>` do `<select>` de Tipo, que também vive em `.item-row`.
  - Adicionar `<input type="text" inputmode="numeric" name="quantidade">` para Quantidade (mínimo 1). **(R1-W1)** `name="quantidade"` idem.
  - Atualizar `addItem()` para default `{type:"tradicional", categoria:"adulto", quantidade:1, notes:""}`.
  - Atualizar `updateItem()` para lidar com `"categoria"` e `"quantidade"`.
  - **Done when:** `npm run check` compila; componente não referencia mais `mode`/`adults`/`children`.

- [x] **Passo 14** — `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte`
  - Linha 97: atualizar o template literal de exibição de item:
    De: `` `${i.adults}A${i.children > 0 ? `+${i.children}C` : ""} ${i.type} (${i.mode})` ``
    Para: `` `${i.quantidade}× ${i.type} (${i.categoria})` ``
  - **Done when:** `npm run check` compila; nenhuma referência a `adults`/`children`/`mode` permanece no arquivo.

- [x] **Passo 15** — `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/novo/+page.svelte`
  - Linha 16: atualizar `$state` inicial de `items`:
    De: `[{ type:"tradicional", mode:"aqui", adults:1, children:0, notes:"" }]`
    Para: `[{ type:"tradicional", categoria:"adulto", quantidade:1, notes:"" }]`
  - **Done when:** `npm run check` compila.

- [x] **Passo 16** — `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/+page.svelte`
  - Linhas 51-57: atualizar mapeamento de `found.items.map`:
    De: `{ type: i.type, mode: i.mode, adults: i.adults, children: i.children, notes: i.notes }`
    Para: `{ type: i.type, categoria: i.categoria, quantidade: i.quantidade, notes: i.notes }`
  - **Done when:** `npm run check` compila.

---

### Camada: Frontend tests

- [x] **Passo 17** — Frontend Vitest **(R1-W4)**
  - `frontend/src/lib/api.test.ts` referencia os campos antigos nas linhas 385-387 e 419-421 (`mode`/`adults`/`children`). Atualizar esses objetos para `{ type, categoria, quantidade, notes }`.
  - Executar `just test-web` (ou `npm run test`) e varrer qualquer outro test que ainda referencie `ReservaItem`/`ReservaItemPayload` com campos antigos.
  - **Done when:** `just test-web` passa verde.

---

### Camada: Smoke e2e (Playwright)

- [x] **Passo 18** — `frontend/e2e/reservas.test.ts` **(R1-W1 — seletores corrigidos)**
  - Atualizar seletores de formulário: substituir seletores de `Modo`/`Adultos`/`Crianças` pelos novos campos `Categoria`/`Quantidade`.
  - Happy-path: criar reserva com `categoria="adulto", quantidade=2` + `categoria="infantil", quantidade=1`; verificar que a lista exibe os itens com o novo formato.
  - **Usar seletores por `name`** (não `.first()` cego — `.item-row` tem dois `<select>`: Tipo e Categoria):
    ```ts
    await page.locator('.item-row select[name="categoria"]').first().selectOption('adulto');
    await page.locator('.item-row input[name="quantidade"]').first().fill('2');
    ```
  - Atualizar a asserção da lista (linha 109): de `/2A tradicional \(aqui\)/` para o novo formato escolhido no Passo 14, ex.: `/2× tradicional \(adulto\)/`.
  - Manter limpeza idempotente de coleção antes de cada run (padrão existente). A seed (`seedEvento`) escreve `meatRemaining`/`veganRemaining` com `integerValue` — OK, pois `toFloat64` (Passo 3) lê `int64` e converte; não precisa trocar para `doubleValue`.
  - **Done when:** `just e2e` passa para o teste de reservas.

---

### Camada: Documentação

- [x] **Passo 19** — `docs/business-rules/almoco-fraterno/reservas.md`
  - BR-ALM-RSV-003: atualizar tabela de campos do item para `(type, categoria, quantidade, notes)`.
  - BR-ALM-RSV-004: unicidade por `(type, categoria)`.
  - BR-ALM-RSV-005: remover (regra absorvida pela estrutura — `infantil` não existe em takeout).
  - BR-ALM-RSV-006: atualizar fórmula para `Σ quantidade × peso(categoria)`.
  - BR-ALM-RSV-009: atualizar cálculo de aPagar para as 4 categorias.
  - BR-ALM-RSV-017: atualizar restauração para delta float64.
  - **(R2-N2)** Varrer o arquivo inteiro: BRs vizinhas (ex.: RSV-016 e quaisquer que digam "modos takeout"/"modo") devem trocar "modo(s)" por "categoria(s)" mesmo quando o conceito sobrevive (takeout = `pote`|`takeout-completo`). Cosmético, mas evita vocabulário órfão.
  - **Done when:** business rule atualizada, sem referências a `mode`/`adults`/`children` nem "modo" como eixo do item.

- [x] **Passo 20** — `docs/business-rules/almoco-fraterno/eventos.md`
  - BR-ALM-EVT-009: atualizar fórmula de `meat_remaining`/`vegan_remaining` para `Σ quantidade × peso(categoria)`; anotar que remaining pode ser fracionário.
  - BR-ALM-EVT-021: atualizar tabela de preços por categoria (adulto/infantil/pote/takeout-completo).
  - BR-ALM-EVT-023: reescrever — `infantil` não existe em modos takeout (structural, não validação).
  - **Done when:** docs refletem o novo modelo.

- [x] **Passo 21** — `docs/business-rules/almoco-fraterno/caixa.md` **(R2-B1 — doc órfão)**
  - Este doc descreve telas futuras (cozinha, tabela do caixa, folha de takeout) que esta mordida **não constrói**, mas várias BRs referenciam o modelo de dado antigo (`adults`/`children`/`mode`) que deixa de existir. O Analyst (linha 34) diz que esta feature **define** como as 4 categorias se classificam para essas telas — então os BRs devem refletir o novo modelo, mesmo que as telas venham depois.
  - `caixa.md` — alterações concretas:
    - **CXA-001** (linha 21): `Σ (adults + children)` dos itens com `mode = aqui` → `Σ quantidade × peso(categoria)` das categorias dine-in (`adulto`, `infantil`), refletindo o peso `0.5` do infantil.
    - **CXA-006/008/010** (linhas 35-60): trocar o vocabulário "modo"/"modos takeout"/`takeout-completa`/`takeout-só-pote` por "categoria"/"categorias takeout"/`takeout-completo`/`pote`, consistente com o enum novo (ASCII).
    - **CXA-003/004/007** ("presencial"/"dine-in"/"takeout"): confirmar que a separação dine-in (`adulto|infantil`) vs takeout (`pote|takeout-completo`) bate com `isDineIn` (Passo 4); ajustar redação se citar `mode`.
  - `specs/STATE.md` — registrar AD se a classificação dine-in/takeout virar decisão arquitetural nova referenciável pelas mordidas de cozinha/caixa.
  - **Validação:** `grep -rn -iE "adults|children|\bmode\b" docs/business-rules/almoco-fraterno/` não retorna mais referências ao modelo antigo (exceto, se houver, contexto histórico explicitamente marcado).
  - **Done when:** `caixa.md` reflete `categoria`/`quantidade` e a classificação dine-in/takeout.

---

### Gate de auto-controle (antes de invocar sdd-avaliador)

- [x] `just vet` passa (backend)
- [x] `just test` passa (backend, com emulator)
- [x] `just web` passa (lint + check + build)
- [x] `just test-web` passa (Vitest frontend)
- [x] `just e2e` passa para `reservas.test.ts`
- [x] Nenhuma referência a `mode`/`adults`/`children` permanece em arquivos de aplicação **nem de teste** (pode usar `grep -rn "adults\|\.mode\|Mode\|children\|Adults\|Children" backend/internal/almoco/ frontend/src/ frontend/e2e/`) — inclui `reserva_handler_test.go`, `api.test.ts` e `reservas.test.ts`
