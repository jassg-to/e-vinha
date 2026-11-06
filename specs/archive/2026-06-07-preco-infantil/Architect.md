# Architect: Preço infantil configurável

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Duas mudanças entrelaçadas, ambas sobre o documento `Evento`:

**(A) Novo campo `precoInfantil`** — `infantil` deixa de ser derivado (`floor(adulto/2)`) e ganha preço próprio, copiado e validado como os demais.

**(B) Unificação de vocabulário** — os campos de preço passam a casar **1:1 com as categorias de reserva**, na convenção `preco` + CamelCase(categoria). Renomeação em código, wire (JSON) e chaves Firestore:

| Antigo | Novo | Categoria | Rótulo UI |
|---|---|---|---|
| `PrecoPresencial` / `precoPresencial` | `PrecoAdulto` / `precoAdulto` | `adulto` | "Preço adulto" |
| — (novo) | `PrecoInfantil` / `precoInfantil` | `infantil` | "Preço infantil" |
| `PrecoTakeoutSoPote` / `precoTakeoutSoPote` | `PrecoPote` / `precoPote` | `pote` | "Preço só o pote" |
| `PrecoTakeoutCompleta` / `precoTakeoutCompleta` | `PrecoTakeoutCompleto` / `precoTakeoutCompleto` | `takeout-completo` | "Preço takeout completo" |

Depois disso, o `switch` de `aPagar()` lê cada categoria contra seu campo homônimo — `adulto→PrecoAdulto`, `infantil→PrecoInfantil`, `pote→PrecoPote`, `takeout-completo→PrecoTakeoutCompleto` —, eliminando o mapeamento mental "presencial = adulto".

**Não renomear** a palavra de domínio "presencial" (= dine-in) onde descreve a separação estrutural dine-in/takeout (EVT-022/023, RSV-005). Só o **identificador de campo** muda; o conceito permanece.

Pontos de integração:
- **Struct + payloads** (`types.go`): renomeia os 3 campos, adiciona `PrecoInfantil`; idem nos dois payloads (`*int`).
- **Persistência** (`service.go`): `eventoData()` (chaves Firestore novas) e `snapToEvento()` (lê chaves novas); loops `[]*int` de `> 0`, nil-check de 1º evento, `pickInt` de cópia, bloco de aplicação do PATCH.
- **Cálculo** (`reserva_service.go`): `switch` de `aPagar()` usa os 4 campos homônimos; `case "infantil"` deixa de dividir por 2. **Único ponto de comportamento que muda** — o resto é renomeação mecânica.
- **Frontend** (`types.ts`, `api.ts`, três `+page.svelte`, e2e): renomeia o campo em todo lugar, adiciona `precoInfantil`, reordena e relabela os formulários e a lista.

**Ordem dos campos no formulário e na lista:** adulto → infantil → só o pote → takeout completo (espelha a ordem das categorias em [ReservaItemsEditor.svelte](../../frontend/src/lib/components/ReservaItemsEditor.svelte)). Consequência no e2e: os inputs `inputmode="decimal"` reindexam para `adulto(0) · infantil(1) · só-o-pote(2) · takeout-completo(3)`.

Encaixe arquitetural: segue handler/service/types ([backend-go.md](../../.claude/conventions/backend-go.md)), a escrita atômica evento+audit já existente (AD-002, sem mudança na forma) e a cópia uniforme do EVT-003. A quebra do floor supersede o AD-027 (pricing); a renomeação é viável sem migração porque o ambiente é resetável — ambos registrados em novo AD no `STATE.md`.

**Risco-chave:** renomeação cross-cutting. Um identificador esquecido = build vermelho (Go/TS pegam) ou — pior — uma **chave Firestore** dessincronizada entre `eventoData`/`snapToEvento`/seeds e2e, que **não** quebra compilação e só aparece como preço `0` em runtime. A varredura precisa ser completa e os gates `just be`/`just web` + e2e ao vivo são obrigatórios.

## Contrato de API

**Sem rota nova.** Os endpoints existentes mudam o **shape do JSON**: 3 campos renomeados + 1 novo. Como o ambiente é resetável e o frontend é versionado junto, é um corte limpo (sem compat com nomes antigos).

JSON de evento (request e response), preços em centavos CAD:

| Campo JSON | Antes | Notas |
|---|---|---|
| `precoAdulto` | era `precoPresencial` | categoria `adulto` |
| `precoInfantil` | **novo** | categoria `infantil`; ausente no create → copia do mais recente; obrigatório no 1º evento |
| `precoPote` | era `precoTakeoutSoPote` | categoria `pote` |
| `precoTakeoutCompleto` | era `precoTakeoutCompleta` | categoria `takeout-completo` |

| Método | Rota | Auth | Papel mínimo |
|--------|------|------|--------------|
| POST | `/almoco/eventos` | Firebase | `roles.almoco` (coordenador/admin) — inalterado |
| PATCH | `/almoco/eventos/{id}` | Firebase | `roles.almoco` — inalterado |
| GET | `/almoco/eventos` | Firebase | `roles.almoco` — inalterado |

Validação (autoritativa na API, igual para os quatro preços):
- Qualquer preço presente e `<= 0` → `400 "preço deve ser maior que zero"` (mensagem existente, reusada).
- 1º evento do sistema com qualquer preço/capacidade ausente → `400 "o primeiro evento exige todos os preços e capacidades"` (mensagem existente, reusada).

Sem novos status codes. O cliente valida `> 0` só para UX (rótulos pt-BR no formulário).

## Modelo de dados Firestore

Sem coleção nova, sem índice secundário, sem mudança em `firestore.rules` (escrita continua só pelo backend; `eventos` não é lido por `onSnapshot` ainda).

**Coleção alterada:** `eventos/{id}` — chaves de preço renomeadas + uma nova. Todas `int` (number), centavos CAD, `> 0`, escritas por `eventoData()` e lidas por `snapToEvento()` via `toInt(...)`:

| Chave Firestore | Antes |
|---|---|
| `precoAdulto` | `precoPresencial` |
| `precoInfantil` | **nova** |
| `precoPote` | `precoTakeoutSoPote` |
| `precoTakeoutCompleto` | `precoTakeoutCompleta` |

`meatCapacity`/`veganCapacity`/`meatRemaining`/`veganRemaining`/`reservationsOpen`/timestamps — inalterados.

**Backfill:** nenhum. Ambiente resetado antes do cutover (decisão do Analyst). As chaves antigas simplesmente deixam de ser escritas/lidas; docs legados que sobrarem teriam chaves órfãs e os novos campos retornariam `0` em `toInt` — daí o passo de limpeza ser **obrigatório antes de qualquer verificação** (tasks.md, camada cleanup). Atenção: dessincronia de chave Firestore entre `eventoData`, `snapToEvento` e os seeds REST do e2e **não quebra build** — só vira preço `0` em runtime.

## Smoke end-to-end (Playwright)

**Aplica?** Sim — a feature altera superfície de browser (4º campo nos formulários de criação e edição de evento, fluxo que o admin percorre).

Escopo enxuto, alinhado ao Medium: **estender o smoke existente** em vez de criar arquivo novo.

- **Matriz de acesso por role:** inalterada. Nenhuma rota nova, nenhum guard novo — `/almoco/eventos/novo` e `/almoco/eventos/[id]` já têm cobertura de role no smoke vigente. Não re-testar a matriz.

- **Happy-path 1 — criar evento (estender [almoco-eventos.test.ts](../../frontend/e2e/almoco-eventos.test.ts)):** no teste "admin cria primeiro evento", preencher os **4 preços** incluindo infantil **distinto da metade do adulto** (ex.: adulto `25.00` → infantil `10.00`, não `12.50`) e confirmar criação. Reindexar os inputs `inputmode="decimal"`: `nth(0)=adulto · nth(1)=infantil · nth(2)=só-o-pote · nth(3)=takeout-completo`.

- **Happy-path 2 — reserva infantil reflete o novo valor (estender [reservas.test.ts](../../frontend/e2e/reservas.test.ts)):** o seed do evento fixa `precoAdulto` e `precoInfantil` com infantil **≠ metade** (ex.: adulto `2500`, infantil `1000`). O teste cria/edita uma reserva com um item de categoria `infantil` (qtde 1) e confere que o "A pagar" renderizado é `1000` (não `1250`). Prova ponta-a-ponta que a UI lê o preço configurado, sem floor. _(Decisão 2026-06-07: o user pediu a prova no browser além do teste Go.)_

- **Prova de pricing no backend (complementar, determinística):** `reserva_integration_test.go` com `precoInfantil` explícito ≠ `floor(precoAdulto/2)` → `aPagar` reflete o valor configurado. Cobre a conta sem depender do browser; o e2e acima cobre a renderização.

- **Seed novo?** Não, reusa role existente. **Mas** os seeds REST de [reservas.test.ts](../../frontend/e2e/reservas.test.ts), [caixa.test.ts](../../frontend/e2e/caixa.test.ts) e [almoco-produtos.test.ts](../../frontend/e2e/almoco-produtos.test.ts) plantam o evento listando `updateMask.fieldPaths` + campos tipados — **renomear** as três chaves de preço e **adicionar** `precoInfantil` em cada um dos três (URL `updateMask` **e** corpo). Esquecer uma chave aqui = preço `0` silencioso em runtime (não quebra build).

## Arquivos a criar

Nenhum. A feature é inteiramente extensão de arquivos existentes.

| Arquivo | Propósito |
|---------|-----------|
| — | — |

## Arquivos a modificar

Legenda: **[R]** = renomear os 3 campos de preço · **[+]** = adicionar `precoInfantil` · **[!]** = mudança de comportamento.

**Backend (Go):**

| Arquivo | Mudança |
|---------|---------|
| [types.go](../../backend/internal/almoco/types.go) | **[R][+]** `Evento`: `PrecoAdulto`, `PrecoInfantil`, `PrecoPote`, `PrecoTakeoutCompleto` (ordem das categorias). Idem `CreateEventoPayload`/`UpdateEventoPayload` (`*int`). Atualizar comentários. |
| [service.go](../../backend/internal/almoco/service.go) | **[R][+]** `eventoData()` (chaves Firestore novas), `snapToEvento()` (lê chaves novas), os dois loops `[]*int` de `> 0`, nil-check de 1º evento, os 4 `pickInt` de cópia, bloco de aplicação do PATCH. O bloco `"precoPresencial":` etc. do `eventoData` é o ponto mais sensível (chave Firestore). |
| [reserva_service.go](../../backend/internal/almoco/reserva_service.go) | **[R][+][!]** `aPagar()`: `switch` usa os 4 campos homônimos; `case "infantil"` → `item.Quantidade * ev.PrecoInfantil` (sem `/2`). Atualizar comentário (remover floor/EVT-021-derivado). |

**Backend tests (Go):**

| Arquivo | Mudança |
|---------|---------|
| [reserva_service_test.go](../../backend/internal/almoco/reserva_service_test.go) | **[R][!]** Remover `TestAPagar_InfantilFloor` (~347). **Atualizar `TestAPagar_Infantil` (~289)** — hoje espera `1250` sem setar `PrecoInfantil`; ficaria `0` (R2-B1). Todo `Evento{Preco...}` renomeado. Novo caso: `precoInfantil ≠ floor(precoAdulto/2)`. |
| [service_test.go](../../backend/internal/almoco/service_test.go) | **[R][+]** Renomear nos payloads; validação `<= 0` cobrindo `precoInfantil`; 1º evento exige `precoInfantil`. |
| [handler_test.go](../../backend/internal/almoco/handler_test.go) | **[R]** Renomear nos payloads de teste (`UpdateEventoPayload{PrecoPresencial:...}` → `PrecoAdulto`). |
| [service_integration_test.go](../../backend/internal/almoco/service_integration_test.go) | **[R][+]** Renomear seeds/payloads; cópia de `precoInfantil`; PATCH de `precoInfantil`; ajustar asserts de doc completo. |
| [reserva_integration_test.go](../../backend/internal/almoco/reserva_integration_test.go) | **[R][+][!]** Renomear seeds; reserva infantil com `precoInfantil` explícito (≠ metade) → `aPagar` reflete o configurado. |

**Frontend (TS/Svelte):**

| Arquivo | Mudança |
|---------|---------|
| [types.ts](../../frontend/src/lib/types.ts) | **[R][+]** `Evento`: 4 campos na convenção nova. |
| [api.ts](../../frontend/src/lib/api.ts) | **[R][+]** `CreateEventoPayload`/`UpdateEventoPayload`: 4 campos. |
| [eventos/novo/+page.svelte](../../frontend/src/routes/(app)/almoco/eventos/novo/+page.svelte) | **[R][+]** 4 `$state`, pré-preenche dos 4 campos do `latest`, `optionalCents(...)` x4, 4 `TextField` na ordem nova com rótulos "Preço adulto/infantil/só o pote/takeout completo (CAD)", `required={primeiroEvento}`. |
| [eventos/[id]/+page.svelte](../../frontend/src/routes/(app)/almoco/eventos/[id]/+page.svelte) | **[R][+]** idem edição: 4 `$state`, carrega dos 4 campos do `found`, `requiredCents(...)` x4, 4 `TextField` na ordem nova `required`. |
| [eventos/+page.svelte](../../frontend/src/routes/(app)/almoco/eventos/+page.svelte) | **[R][+]** Lista: renomear `ev.preco*` e os rótulos do `<dl>` ("Presencial"→"Adulto", "Takeout completa"→"Takeout completo", "Takeout só pote"→"Só o pote"); adicionar linha "Infantil". |

**Frontend tests / e2e:**

| Arquivo | Mudança |
|---------|---------|
| [api.test.ts](../../frontend/src/lib/api.test.ts) | **[R]** `precoPresencial`→`precoAdulto` nos payloads asseridos. |
| [almoco-eventos.test.ts](../../frontend/e2e/almoco-eventos.test.ts) | **[+]** Preencher 4º preço (infantil ≠ metade) no create; reindexar `decimal` inputs (adulto/infantil/pote/completo). |
| [reservas.test.ts](../../frontend/e2e/reservas.test.ts) | **[R][+][!]** Renomear chaves do seed + `precoInfantil`; novo fluxo: reserva infantil → assert "A pagar" = preço infantil configurado. |
| [caixa.test.ts](../../frontend/e2e/caixa.test.ts), [almoco-produtos.test.ts](../../frontend/e2e/almoco-produtos.test.ts) | **[R][+]** Renomear as 3 chaves de preço no `updateMask.fieldPaths` **e** nos campos tipados; adicionar `precoInfantil`. |

**Docs / specs (canônicos):**

| Arquivo | Mudança |
|---------|---------|
| [eventos.md](../../docs/business-rules/almoco-fraterno/eventos.md) | EVT-021 (tabela: `adulto→preco_adulto`, `infantil→preco_infantil`, `pote→preco_pote`, `takeout-completo→preco_takeout_completo`), EVT-022 (nuance: infantil independente), EVT-003 (renomear os campos copiados + incluir `preco_infantil`). |
| [reservas.md](../../docs/business-rules/almoco-fraterno/reservas.md) | RSV-009 (tabela com os 4 nomes novos; infantil = `quantidade × preco_infantil`, sem floor). |
| [STATE.md](../STATE.md) | Novo AD: supersede o floor do AD-027 **e** registra a renomeação de vocabulário (decisão 2026-06-07). |
| [ROADMAP.md](../ROADMAP.md) | Marcar `preco-infantil` ✅; atualizar a descrição que cita `floor(preco_presencial/2)`. |
| [docs/design.md](../../docs/design.md), [docs/journeys-reservador-feijoada.yaml](../../docs/journeys-reservador-feijoada.yaml) | **[R]** Se citarem os nomes antigos de campo, alinhar (verificar no passo; baixo risco — docs descritivos). |

## Dependências entre passos

- **`types.go` (Passo 1) primeiro:** define os nomes novos; todo o resto (Go) só compila depois. A renomeação dos campos do struct é o ponto de partida — o compilador Go vira a rede de segurança que aponta cada referência órfã em `service.go`/`reserva_service.go`/tests.
- **`service.go` + `reserva_service.go` (Passos 2–3) antes dos tests Go (Passos 4–7).**
- **`aPagar` (Passo 3) antes de remover/ajustar `TestAPagar_InfantilFloor` e demais (Passo 4).**
- **Backend verde (`just be`, Passo 7b) antes do frontend** — o contrato JSON precisa estar fixado.
- **Frontend tipos (Passo 8) antes dos formulários/lista (Passos 9–11)** e antes do e2e (Passo 12).
- **Tudo verde antes do e2e ao vivo (Passo 12)** — smoke exige backend+SPA reais rodando (`just all`) e dados limpos (Passo 14 antes da verificação manual).
- **Docs/BRs (Passo 13)** independentes do código; idealmente após o comportamento implementado para refletirem a verdade.

## Paralelização

- A renomeação faz o **Passo 1 (`types.go`) um gargalo duro** para todo o backend Go — nada compila antes dele. Depois dele, `service.go` (Passo 2) e `reserva_service.go` (Passo 3) são arquivos distintos e paralelizáveis.
- **Docs/BRs (Passo 13)** são independentes do código — paralelizáveis com qualquer coisa.
- **File locks a respeitar:**
  - `service.go` só pelo Passo 2; `reserva_service.go` só pelo Passo 3.
  - Cada `+page.svelte` (novo / `[id]` / lista) é arquivo separado → Passos 9, 10 e 11 paralelos entre si.
  - Os três seeds e2e (`reservas`/`caixa`/`almoco-produtos`) são arquivos separados → paralelos, mas todos após o backend verde.
- Na prática (um coder sequencial), a ordenação numérica já é segura; a paralelização acima é oportunidade, não exigência. Dada a natureza de renomeação, **rodar os gates de compilação cedo e com frequência** vale mais que paralelizar.

## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar:

1. **Dessincronia de chave Firestore (o risco mais perigoso).** A renomeação atravessa `eventoData()` (escreve), `snapToEvento()` (lê) e os seeds REST do e2e (reservas/caixa/produtos). Diferente dos identificadores Go/TS, uma **chave de string Firestore** errada ou esquecida **não quebra build** — vira preço `0` silencioso. Mitigação: tratar as chaves como conjunto único, conferir `eventoData`↔`snapToEvento`↔3 seeds lado a lado, e o e2e de reserva infantil (Passo 12) que falha se o preço vier 0.

2. **Renomeação incompleta em Go/TS.** Aqui o compilador ajuda: `just be` e `just web` ficam vermelhos em qualquer referência órfã. Risco baixo desde que os gates (Passos 7b/11b) rodem. O perigo é só se alguém pular os gates.

3. **Não renomear o conceito "presencial".** Em EVT-022/023 e RSV-005, "presencial" significa dine-in, não o campo. Um find-replace cego de "presencial"→"adulto" corromperia os BRs. A renomeação é do **identificador de campo** (`precoPresencial`/`preco_presencial`), não da palavra de domínio.

4. **Ordem do form ↔ índices do e2e.** A nova ordem (adulto/infantil/pote/completo) reindexa os inputs `decimal`. Form e e2e (`nth()`) precisam casar; descasados, o teste preenche o campo errado e pode passar por coincidência. Passos 9–10 e 12 devem ser revistos juntos. **(R2-B2) Os dois forms divergem na fiação de capacidade — `novo` usa `inputmode="numeric"`, `[id]` usa `type="number"` — mas em ambos o seletor `input[inputmode="decimal"]` conta só os preços. O campo infantil novo deve ser `type="text" inputmode="decimal"` como os outros preços; não uniformizar a fiação das capacidades (quebraria os índices `nth()` silenciosamente).**

5. **Backfill: confiar no reset.** Sem migração (decisão do Analyst). Evento legado vivo no ambiente do coder teria chaves antigas órfãs → todos os preços `0`. O Passo 14 (limpeza) é a salvaguarda e precisa rodar **antes** de qualquer verificação manual/e2e.

6. **AD-027 parcialmente superseded.** O AD-027 fixou pricing infantil = floor **e** os nomes `(type, categoria, quantidade)`. Só a parte de pricing é superseded; a remodelagem de item continua válida. O novo AD precisa ser cirúrgico — supersede o floor e registra a renomeação de campos de preço, sem tocar no resto do AD-027.

7. **Mensagem de erro genérica.** `"preço deve ser maior que zero"` não diz qual preço. Consistente com hoje (os preços já compartilham a mensagem) — mantido; registrado caso o Critic prefira granularidade.

8. **Escopo subiu para Large.** A pipeline completa (Critic, idealmente `sdd-fortalecer`) se justifica pela superfície ampla e pelo risco silencioso da chave Firestore — não pela complexidade conceitual, que é baixa.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente (extensão de campo, simétrica aos outros preços)
- [x] Contrato de API definido antes de qualquer código (sem rota nova; campo no body/resposta dos endpoints existentes)
- [x] Mudança de Firestore identificada (campo `precoInfantil` em `eventos/{id}`; sem índice/rule/coleção nova)
- [x] Auth + checagem de role antes de I/O incluídas no plano (inalteradas — `requireAlmoco` já cobre)
- [x] Mutação com audit usa batch/transaction (sem mudança — create/update já são atômicos com audit; só ganham o campo)
- [x] CORS considerado — sem mudança de origin
- [x] Plano de teste cobre service (sem emulator: `aPagar` puro, validação de preço), integration (cópia/PATCH/aPagar real)
- [x] Smoke e2e decidido explicitamente — aplica; estende `almoco-eventos.test.ts` (4 preços) + `reservas.test.ts` (reserva infantil → "A pagar"); integração Go complementar; 3 seeds renomeados
- [x] Nenhum passo modifica vários arquivos não relacionados (cada passo é um arquivo/uma camada)
- [x] Oportunidades de paralelização e file locks declarados
- [x] Frontend: sem novos guards reativos/logout/store; só campos de formulário — `if (browser)` não aplicável aqui
- [x] pt-BR em mensagens de erro retornadas (reuso das mensagens existentes de preço)
