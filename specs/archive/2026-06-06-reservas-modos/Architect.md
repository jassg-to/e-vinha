# Architect: Unificação dos modos de prato da reserva

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Mudança brownfield que toca três camadas: **types Go**, **service Go** e **frontend SvelteKit**. Nenhuma rota nova, nenhuma coleção Firestore nova. Todos os handlers (`POST`, `PATCH`, `DELETE` em `/almoco/eventos/{id}/reservas[/{id}]`) continuam intactos — só o shape do `items[]` no body e na resposta muda.

**Decisão central — representação de capacidade fracionária:**
Os campos `meatRemaining`/`veganRemaining` do Evento passam de `int` para `float64` em Go e de `int64` para `double` no Firestore. O peso `0.5` de `infantil` é exatamente representável em IEEE 754 — sem drift acumulativo. Os campos de _capacidade_ (`meatCapacity`/`veganCapacity`) permanecem `int`: o administrador sempre informa números inteiros, e o máximo teórico de fracionamento se aplica apenas ao remaining (que parte de `float64(capacity)` na criação). Na exibição (SPA), JavaScript `number` cobre ambos sem distinção de tipo; o helper `formatCapacity` formata `89.5` com ponto decimal canadense e `90` como inteiro puro.

**Pesos de categoria — apenas em código:**
A função `categoriaWeight(cat string) float64` (no pacote `almoco`) mapeia `"infantil" → 0.5`, todo o resto → `1.0`. Não é persistida, não é editável pela UI. Futura extensão de peso para `pote`/`takeout-completo` requer apenas trocar a constante nessa função.

**Classificação dine-in/takeout — apenas em código:**
A função `isDineIn(cat string) bool` mapeia `{adulto, infantil} → true`, `{pote, takeout-completo} → false`. Usada pelas telas consumidoras futuras (cozinha, check-in) para separar presencial de takeout — não persiste.

**Wire format das categorias (ASCII):**
`adulto | infantil | pote | takeout-completo` — sem acentos, consistente com a convenção ASCII já adotada em `takeout-so-pote` (ver divergência anotada em `reserva_types.go`).

**Sem dados legados:** O formato antigo `(type, mode, adults, children, notes)` é eliminado. Ambiente de teste resetado (Q3 do Analyst).

**Padrão existente mantido:** handler/service/types; mutação + audit em transação (AD-002); permissão via `requireAlmoco` antes de qualquer I/O (§5 de backend-go.md).

## Contrato de API

Nenhuma rota nova. Nenhum método ou path muda. Apenas o shape de `items[]` no request body e na response muda.

| Método | Rota | Mudança no body/response |
|--------|------|--------------------------|
| `POST` | `/api/v1/almoco/eventos/{id}/reservas` | `items[].{mode,adults,children}` → `items[].{categoria,quantidade}` |
| `PATCH` | `/api/v1/almoco/eventos/{id}/reservas/{reservaId}` | idem |
| `GET` | `/api/v1/almoco/eventos/{id}/reservas` | response `items[]` e campos `meatRemaining`/`veganRemaining` do `Evento` usados em contexto mudam de int para float |
| `DELETE` | `/api/v1/almoco/eventos/{id}/reservas/{reservaId}` | sem mudança de shape |
| `GET` | `/api/v1/almoco/eventos` | `Evento.meatRemaining`/`veganRemaining` passam de int para float64 no JSON |

**Shape do item após a mudança:**

```json
// Antes
{ "type": "tradicional", "mode": "aqui", "adults": 2, "children": 1, "notes": "" }

// Depois
{ "type": "tradicional", "categoria": "adulto", "quantidade": 2, "notes": "" }
{ "type": "tradicional", "categoria": "infantil", "quantidade": 1, "notes": "" }
```

`(type, mode, adults, children)` → `(type, categoria, quantidade)`. Unicidade passa a ser por `(type, categoria)`.

**Categorias válidas no wire:** `adulto | infantil | pote | takeout-completo`

**Validações que mudam:**
- `validModes` → `validCategorias` com os 4 valores
- "children deve ser 0 em takeout" → eliminada (structural: infantil não existe em takeout)
- "adults ≥ 1 ou children ≥ 1" → "quantidade ≥ 1"
- unicidade key: `item.Type + "|" + item.Categoria`

**Mensagens de erro 400 em pt-BR:**
- `"categoria de item inválida: use adulto, infantil, pote ou takeout-completo"`
- `"item duplicado: (tipo, categoria) deve ser único na reserva"`
- `"quantidade deve ser pelo menos 1"`

## Modelo de dados Firestore

### Coleção `eventos/{id}`

| Campo | Antes | Depois | Justificativa |
|-------|-------|--------|---------------|
| `meatRemaining` | `int64` | `double` (float64) | Peso 0.5 do infantil torna o remaining fracionário |
| `veganRemaining` | `int64` | `double` (float64) | Idem |
| `meatCapacity` | `int64` | `int64` (sem mudança) | Admin sempre informa inteiro |
| `veganCapacity` | `int64` | `int64` (sem mudança) | Idem |

Na criação do evento: `meatRemaining = float64(meatCapacity)`, armazenado como `double` (90 → `90.0`). Firestore aceita `float64` nativo.

Leitura retrocompatível: o helper `toFloat64(v interface{}) float64` consegue ler tanto `int64` (valores antigos) quanto `float64` (valores novos) — importante para o ciclo de transição no emulador.

### Subcoleção `eventos/{id}/reservas/{id}` — campo `items[]`

| Campo | Antes | Depois |
|-------|-------|--------|
| `type` | `string` | `string` (sem mudança) |
| `mode` | `string` | **removido** |
| `adults` | `int64` | **removido** |
| `children` | `int64` | **removido** |
| `categoria` | (inexistente) | `string` — novo |
| `quantidade` | (inexistente) | `int64` — novo |
| `notes` | `string` | `string` (sem mudança) |

### Security rules
Sem mudança em `firestore.rules`. As rules de `eventos` e `reservas` não inspecionam campos internos de `items[]` — operam em nível de documento (só Admin SDK escreve). Nenhum `onSnapshot` novo no SPA para essas coleções.

### Indexes
Sem novos indexes. Nenhuma query nova — `listReservas` continua sem filtro por item.

## Smoke end-to-end (Playwright)

**Aplica?** Sim — a feature modifica o formulário de criação/edição de reserva (`ReservaItemsEditor.svelte`) e o texto de exibição de itens na lista de reservas. Ambos são fluxos de browser observáveis. O teste existente `frontend/e2e/reservas.test.ts` precisa ser atualizado para usar os novos campos.

**Ação:** Atualizar `frontend/e2e/reservas.test.ts` (não criar novo arquivo). O Coder adapta os seletores de formulário para os novos campos `categoria`/`quantidade` e verifica o estado pós-mutação.

**Matriz de acesso por role** (sem mudança — igual ao smoke existente de reservas):

| Rota | trabalhador | delegador | admin |
|------|-------------|-----------|-------|
| `/almoco/eventos/{id}/reservas` | acessa (almoco) | acessa (almoco) | acessa |
| `/almoco/eventos/{id}/reservas/novo` | acessa (almoco) | acessa (almoco) | acessa |

**Happy-path crítico (atualizar no smoke existente):**
1. Logado como role com `almoco` → navegar para `/almoco/eventos/{id}/reservas/novo`
2. Preencher nome; selecionar `categoria = "adulto"`, `quantidade = 2`, `type = "tradicional"`
3. Adicionar segundo item: `categoria = "infantil"`, `quantidade = 1`, `type = "tradicional"`
4. Submeter → snackbar "Reserva criada" → redireciona para lista
5. Na lista, verificar que o item aparece com formato `2× tradicional (adulto), 1× tradicional (infantil)` (ou equivalente ao que o Coder escolher)

**Seletores robustos ao m3-svelte:** usar `select[name="categoria"]` ou `select` + posição dentro de `.item-row`, não `getByLabel("Categoria")` (a fiação de label pode variar). Usar `input[inputmode="numeric"]` para `quantidade`.

**Idempotência:** O smoke existente já limpa a coleção de reservas antes de cada run — manter o mesmo padrão.

**Seed:** Reusa seed existente (usuario `almoco` já semeado em `frontend/e2e/users.ts`).

**Novo seletor de categoria (R1-W1 — corrigido):**
Após a mudança, cada `.item-row` de prato tem **dois** `<select>`: Tipo (primeiro no DOM) e Categoria (segundo). Por isso `.item-row select').first()` selecionaria o **Tipo**, não a Categoria — e `selectOption('adulto')` falharia (Tipo só aceita tradicional/simples/vegana). O Coder deve, no `ReservaItemsEditor.svelte` (Passo 13), adicionar `name="categoria"` ao `<select>` de Categoria e `name="quantidade"` ao `<input>` de Quantidade, e o smoke (Passo 18) usa seletores por `name`:
```ts
await page.locator('.item-row select[name="categoria"]').first().selectOption('adulto');
await page.locator('.item-row input[name="quantidade"]').first().fill('2');
```
A asserção de lista também muda: de `/2A tradicional \(aqui\)/` para o novo formato, ex.: `/2× tradicional \(adulto\)/`.

## Arquivos a criar

Nenhum arquivo novo de aplicação. Todos os arquivos modificados já existem.

| Arquivo | Propósito |
|---------|-----------|
| `specs/reservas-modos/status.json` | Tracker de progresso do Coder |

## Arquivos a modificar

### Backend Go

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/almoco/reserva_types.go` | `ReservaItem`: substituir `Mode string`, `Adults int`, `Children int` por `Categoria string`, `Quantidade int`. Idem em `ReservaItemPayload`. |
| `backend/internal/almoco/types.go` | `Evento`: `MeatRemaining int` → `MeatRemaining float64`; `VeganRemaining int` → `VeganRemaining float64`. |
| `backend/internal/almoco/service.go` | Adicionar `toFloat64(v interface{}) float64` helper. Atualizar `snapToEvento` para ler `meatRemaining`/`veganRemaining` com `toFloat64`. Atualizar `CreateEvento` para inicializar remaining como `float64(capacity)`. Atualizar `UpdateEvento` para usar aritmética float64 no delta de remaining. |
| `backend/internal/almoco/reserva_service.go` | (1) Adicionar `categoriaWeight` e `isDineIn`. (2) Reescrever `capacityDelta` → retorna `(float64, float64)`. (3) Reescrever `aPagar` → usa `Categoria`/`Quantidade`. (4) Reescrever `validateReservaPayload` → `validCategorias`, nova unicidade `(type,categoria)`, `quantidade ≥ 1`. (5) Reescrever `snapToReserva`, `payloadToItems`, `reservaData` → campos novos. (6) Atualizar `CreateReserva`, `UpdateReserva`, `DeleteReserva` para operar com `float64` em `ev.MeatRemaining`/`ev.VeganRemaining`. |
| `backend/internal/almoco/reserva_service_test.go` | Reescrever todos os testes: novos campos nos payloads, novos testes `capacityDelta` com `infantil` (0.5), `aPagar` por categoria, remover test "takeout + children". |
| `backend/internal/almoco/reserva_handler_test.go` | **(R1-B1)** Atualizar os `ReservaItemPayload` literais (linhas 41, 133, 172: `{Type:"tradicional", Mode:"aqui", Adults:N}`) para `{Type:"tradicional", Categoria:"adulto", Quantidade:N}`. Sem esses campos novos o pacote de teste não compila e `go test ./...` falha em massa. |
| `backend/internal/almoco/reserva_integration_test.go` | Atualizar todos os `ReservaItemPayload` para usar `Categoria`/`Quantidade`. |
| `backend/internal/almoco/service_integration_test.go` | Verificar e atualizar se houver assertions em `meatRemaining`/`veganRemaining` (podem falhar por type mismatch int→float64). |

### Frontend

| Arquivo | Mudança |
|---------|---------|
| `frontend/src/lib/types.ts` | `ReservaItem`: remover `mode`, `adults`, `children`; adicionar `categoria: "adulto" \| "infantil" \| "pote" \| "takeout-completo"` e `quantidade: number`. |
| `frontend/src/lib/api.ts` | `ReservaItemPayload`: idem. Tipos de `Evento.meatRemaining`/`veganRemaining` em `types.ts` já são `number` — sem mudança (TS `number` cobre float). |
| `frontend/src/lib/format.ts` | Adicionar `formatCapacity(n: number): string` — retorna `"90"` ou `"89.5"` (período como decimal, sem zeros à direita). Exportada para uso futuro. |
| `frontend/src/lib/components/ReservaItemsEditor.svelte` | Remover `<select>` de Modo + inputs `Adultos`/`Crianças` condicionais. Adicionar `<select>` de Categoria (4 opções) + `<input inputmode="numeric">` de Quantidade. Default novo item: `{type:"tradicional", categoria:"adulto", quantidade:1, notes:""}`. |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` | Linha 97: atualizar exibição do item — de `adults/children/mode` para `quantidade/type/categoria`. Formato sugerido: `"Nq tipo (categoria)"` ex. `"2× tradicional (adulto)"`. |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/novo/+page.svelte` | Linha 16: atualizar `$state` inicial dos items para `{type:"tradicional", categoria:"adulto", quantidade:1, notes:""}`. |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/+page.svelte` | Linhas 51-57: atualizar mapeamento `found.items.map` de `{mode, adults, children}` para `{categoria, quantidade}`. |

### Documentação

| Arquivo | Mudança |
|---------|---------|
| `docs/business-rules/almoco-fraterno/reservas.md` | Atualizar BR-ALM-RSV-003 (item agora `(type, categoria, quantidade, notes)`), -004 (unicidade por `(type, categoria)`), -005 (removida — não mais necessária), -006 (fórmula ponderada com `categoriaWeight`), -009 (aPagar por categoria), -017 (restauração com delta float64). |
| `docs/business-rules/almoco-fraterno/eventos.md` | Atualizar BR-ALM-EVT-009 (remaining fracionário, fórmula ponderada), -021 (tabela de preços por categoria), -023 (reescrita: `infantil` não existe em takeout — structural). |
| `docs/business-rules/almoco-fraterno/caixa.md` | **(R2-B1)** Doc de telas futuras (cozinha/caixa/takeout) que ainda referencia `adults`/`children`/`mode`. Atualizar CXA-001 (`Σ adults+children` → `Σ quantidade×peso`), CXA-006/008/010 (vocabulário "modo" → "categoria", `takeout-completa`/`takeout-só-pote` → `takeout-completo`/`pote`), e a separação dine-in/takeout coerente com `isDineIn`. |

## Dependências entre passos

> **R1-W3:** A numeração abaixo é um esboço de dependências; a numeração **canônica** é a de `tasks.md` (Passo 0–20). Mapeamento: `format.ts` = Passo 12 (não 15), `novo/+page.svelte` = Passo 15, `[reservaId]/+page.svelte` = Passo 16, smoke e2e = Passo 18. Ler `tasks.md` para a ordem real de execução.

```
Passo 1 (reserva_types.go)
  └→ Passo 4 (validateReservaPayload, snapToReserva, payloadToItems, reservaData)
  └→ Passo 5 (capacityDelta, aPagar)
  └→ Passo 6 (CreateReserva, UpdateReserva, DeleteReserva — tipos Go)

Passo 2 (types.go: Evento float64)
  └→ Passo 3 (service.go: toFloat64, snapToEvento, CreateEvento, UpdateEvento)
  └→ Passo 6 (tipos usados nas operações de remaining nas service calls)

Passos 1 + 2 + 3 concluídos
  └→ Passo 7 (testes de unidade: compilam)
  └→ Passo 8 (testes de integração: compilam)

Passo 9 (frontend types.ts)
  └→ Passo 10 (frontend api.ts — ReservaItemPayload usa tipos de types.ts)
  └→ Passo 11 (ReservaItemsEditor.svelte — importa ReservaItemPayload)
  └→ Passo 12 (reservas/+page.svelte — usa ReservaItem)
  └→ Passo 13 (reservas/novo/+page.svelte — usa ReservaItemPayload)
  └→ Passo 14 ([reservaId]/+page.svelte — usa ReservaItem e ReservaItemPayload)

Passos 9-14 concluídos
  └→ Passo 16 (smoke e2e: UI compilada e funcional)

Passo 15 (format.ts: formatCapacity)
  — independente de tudo; pode acontecer a qualquer momento
```

Regra geral:
- Backend types vêm antes de qualquer service
- Service vem antes dos testes de service
- Frontend types vêm antes de qualquer componente/page
- Tudo de backend + frontend antes do smoke e2e

## Paralelização

**Podem rodar em paralelo:**
- Passos 1–2 (tipos Go: `reserva_types.go` e `types.go` são arquivos diferentes — sem lock)
- Passo 3 (service.go) após Passo 2 — pode andar em paralelo com Passos 4–6 desde que o compilador lide com os erros intermediários (ou: terminar 1+2+3 antes de 4-6)
- Passo 9 (`types.ts`) pode começar assim que Passo 1 estiver definido — frontend e backend são independentes no filesystem
- Passo 15 (`format.ts: formatCapacity`) é independente de tudo — pode ir a qualquer momento
- Passo 16 (documentação de business rules) é independente de código — pode ir em paralelo com qualquer passo

**File locks — NÃO paralelizar:**
- Passos 4 e 5 e 6 todos tocam `reserva_service.go` — executar sequencialmente (ou editar o arquivo em uma passagem)
- Passos 11, 12, 13, 14 tocam arquivos diferentes de frontend — podem ser paralelos entre si (arquivo separado cada)
- Passos 7 e 8 tocam testes diferentes (`reserva_service_test.go` e `reserva_integration_test.go`) — podem ser paralelos

## Riscos e questões em aberto

1. **Dados de teste legados no emulador** — Documentos de `eventos/{id}/reservas/{id}` gravados pelo `reservas-base` têm campos `mode`/`adults`/`children`. O `snapToReserva` novo ignora esses campos silenciosamente (Go: campo ausente = zero value), então os integration tests leriam itens com `Categoria = ""` e `Quantidade = 0` sem erro explícito — falso verde. **Passo 0** dos tasks elimina isso antes de qualquer implementação.

2. **`UpdateEvento` e delta de remaining float64** — A lógica atual em `service.go` provavelmente calcula `consumed = oldCapacity - oldRemaining` e `newRemaining = newCapacity - consumed`. Com `oldRemaining` agora `float64`, essa aritmética funciona em Go, mas o Coder deve verificar o `UpdateEvento` no `service.go` antes de editá-lo (o arquivo não foi lido pelo Architect — ler antes de editar).

3. **`toFloat64` lendo dados legados do emulador** — Se o emulador tiver documentos de evento com `meatRemaining` armazenado como `int64` (do formato antigo), o `toFloat64` precisa tratar ambos os tipos. A implementação sugerida:
   ```go
   func toFloat64(v interface{}) float64 {
       switch n := v.(type) {
       case float64: return n
       case int64:   return float64(n)
       }
       return 0
   }
   ```
   Crítico para que o emulador não quebre na leitura pós-reset.

4. **`service_integration_test.go` — assertions em remaining** — Não foi lido pelo Architect. O Coder deve verificar se há assertions como `ev.MeatRemaining == 90` (int comparison) que falhariam após a mudança para float64. Identificar e atualizar antes de rodar `just test`.

5. **Gate de esgotamento com float64** — `newMeat < 0` (comparação float64) é correto para verificar se a reserva estouraria a capacidade. Não usar `==` para comparar com 0 em float64 — usar `< 0` (já é o padrão atual). O Coder não deve mudar a semântica do gate.

6. **`remainingNegativo` no `[id]/+page.svelte`** — O cálculo `nova - (capAntiga - remAntigo) < 0` funciona naturalmente com `remAntigo` float64 em JavaScript. Sem mudança necessária nessa lógica.

7. **Formatação de remaining na UI** — `meatRemaining`/`veganRemaining` não são atualmente exibidos como texto ao usuário em nenhuma tela ativa (só usados em cálculo de `remainingNegativo`). O helper `formatCapacity` é adicionado agora por completude, mas nenhuma tela existente precisa dele imediatamente — o Critic deve confirmar se deve exibir remaining em algum lugar ou apenas adicionar a função.

8. **Compatibilidade do formato de exibição de itens na lista** — Linha 97 de `reservas/+page.svelte` usa `i.adults`/`i.children`/`i.mode` com template literal. Após a mudança para `i.quantidade`/`i.categoria`, o Coder escolhe o formato de texto. Sugestão: `${i.quantidade}× ${i.type} (${i.categoria})`. O Critic pode validar se este formato é suficientemente informativo.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente — sem rota nova, sem handler novo
- [x] Contrato de API definido antes de qualquer código — shape do item especificado com exemplos de JSON
- [x] Mudança de Firestore identificada — `meatRemaining`/`veganRemaining` de `int64` para `double`
- [x] Auth + checagem de role antes de I/O incluídas no plano — `requireAlmoco` permanece intacto; sem mudança de permissão
- [x] Mutação com audit usa batch/transaction — CreateReserva/UpdateReserva/DeleteReserva mantêm transação única com audit
- [x] CORS não afetado — nenhuma origem nova, nenhuma rota nova
- [x] Plano de teste cobre service (sem emulator), handler (httptest), integration com emulator — passos 7 e 8 explícitos
- [x] Smoke e2e decidido explicitamente — aplica, escopo definido (happy-path com 2 categorias, seletores especificados)
- [x] Nenhum passo modifica vários arquivos não relacionados — cada passo tem um arquivo claro
- [x] Oportunidades de paralelização e file locks declarados
- [x] Frontend: sem goto novo, sem guards novos; sem mudança de SSR/adapter — não aplicável ao escopo desta feature
- [x] pt-BR em mensagens de erro retornadas — listadas no Contrato de API
