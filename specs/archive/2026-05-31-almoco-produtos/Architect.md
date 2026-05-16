# Architect: Almoço Fraterno — Bebidas e Sobremesas (entidade Produto)

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.
> Base: mordida `almoco-evento` entregue (Evento CRUD) + `Analyst.md`/`Delta.md` desta feature.

## Abordagem

Estender o pacote `backend/internal/almoco` existente — **não** criar um pacote novo. `Produto` é uma entidade de posse do `Evento`; vive como **subcoleção** `eventos/{id}/produtos/{produtoId}` no Firestore. Isso de-risca o padrão de subcoleção para as mordidas de Reservas e Cozinha (objetivo explícito do Analyst) e mantém a cascade de exclusão trivial (subcoleção sob o doc do evento).

Encaixe na arquitetura atual (AD-001 handler/service/types; AD-002 mutação+audit atômico):
- **Service** (`almoco.Service`) ganha métodos de produto em arquivo novo `produto_service.go` (mesmo `*Service`, mesmo `*firestore.Client`). Reusa `requireAlmoco`, `editWindowFloor`, `HTTPError`, `toInt`, `audit.Data`.
- **Handler** (`almoco.Handler`) ganha 4 handlers de produto em `produto_handler.go` e registra as rotas no `Router()` existente, dentro do mesmo `r.Group` com `InjectCallerRoles` — herda auth + roles do chamador sem fiação nova.
- **Types** ganham `Produto`, `CreateProdutoPayload`, `UpdateProdutoPayload` em `produto_types.go`; `DeleteEventoResult` ganha o campo `ProdutosRemovidos`.
- **Modificações** em `service.go`: `CreateEvento` passa a copiar bebidas do evento mais recente (BR-ALM-EVT-006); `DeleteEvento` estende a cascade à subcoleção de produtos.

Padrão de subcoleção é **somente-backend** (Admin SDK). O SPA nunca lê produtos via `onSnapshot` — refetch após mutação basta (Analyst: "Real-time fora de escopo"). Logo `firestore.rules` permanece deny-all (Delta confirma) e **nenhum index secundário** é necessário (ver Modelo de dados).

Frontend: a superfície de gestão fica **embutida na página de edição do evento** (`/almoco/eventos/[id]`), via componente novo `$lib/components/ProdutosManager.svelte` — consistente com a convenção de componentes em `$lib/components/` (AdminUserCard, AuditEntryCard etc.). Decisão sobre sub-rota vs seção embutida: **seção embutida** — setup mobile-first num só lugar (evento + seus produtos juntos), sem navegação extra; o componente isola a complexidade do CRUD para manter a página de edição legível.

## Contrato de API

Todas as rotas sob `r.Group(InjectCallerRoles)` em `/api/v1/almoco`. Auth: Firebase ID token (middleware). Papel mínimo: `roles.almoco` presente (qualquer valor) — idêntico ao CRUD de eventos (BR-ACL-005/006), checado **antes** de qualquer I/O.

> **Nota de roteamento Chi (correção de design):** o param do evento **reusa `{id}`** (mesmo nome das rotas de evento existentes). Chi entra em pânico se dois nomes de wildcard diferentes ocuparem a mesma posição na árvore de rotas. Por isso é `/eventos/{id}/produtos`, **não** `{eventoId}`. O id do produto é `{produtoId}`.

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| GET | `/almoco/eventos/{id}/produtos` | — | `200` `[]Produto` (ordenado por category, depois name) | Bearer | `almoco` |
| POST | `/almoco/eventos/{id}/produtos` | `CreateProdutoPayload` | `201` `Produto` | Bearer | `almoco` |
| PATCH | `/almoco/eventos/{id}/produtos/{produtoId}` | `UpdateProdutoPayload` | `200` `Produto` | Bearer | `almoco` |
| DELETE | `/almoco/eventos/{id}/produtos/{produtoId}` | — | `200` `DeleteProdutoResult` (`{ "produtoId": "<id>" }`) | Bearer | `almoco` |

**`CreateProdutoPayload`** (todos obrigatórios):
```jsonc
{
  "name": "Guaraná",        // string não-vazia após trim → senão 400
  "category": "bebida",     // "bebida" | "sobremesa" → senão 400
  "price": 250,             // *int, centavos CAD, > 0 → ausente ou ≤0 → 400
  "remaining": -1           // *int, -1 (ilimitado) ou ≥0 → ausente ou < -1 → 400
}
```

**`UpdateProdutoPayload`** (todos opcionais; ausente → no-op; `category` **não** editável):
```jsonc
{
  "name": "Guaraná Zero",   // *string, se presente: não-vazio após trim → senão 400
  "price": 300,             // *int, se presente: > 0 → senão 400
  "remaining": 12           // *int, se presente: -1 ou ≥0 → senão 400
}
```

Status codes: `400` validação; `403` sem `roles.almoco`; `404` evento ou produto inexistente; `409` evento fora da janela de edição de 90 dias; `201`/`200` sucesso.

## Modelo de dados Firestore

Coleção nova: **subcoleção** `eventos/{id}/produtos/{produtoId}` (auto-id). Sem mudança em `eventos` (campos inalterados). Sem mudança em `firestore.rules` (cliente não lê produtos direto — Admin SDK only; deny-all permanece). **Sem index secundário** — justificativas abaixo.

Documento `produtos/{produtoId}` (camelCase no wire, igual a `eventoData`):

| Campo | Tipo | Regra |
|-------|------|-------|
| `name` | string | não-vazio após trim |
| `category` | string | `"bebida"` \| `"sobremesa"` — **fixo após criação** |
| `price` | int | centavos CAD, > 0 |
| `remaining` | int | `-1` (ilimitado) ou `≥ 0` (`0` = esgotado/fechado) |
| `createdAt` | timestamp | UTC |
| `createdBy` | string | actorUID |
| `updatedAt` | timestamp | UTC |

**Por que sem index:**
- **List** (`GET produtos`): `GetAll()` da subcoleção + ordenação por `category`/`name` **em Go** (em memória), espelhando como `ListEventos` faz `GetAll`. Coleção pequena (dezenas de itens). Evita index composto `(category ASC, name ASC)`.
- **Cópia de bebidas** no create de evento: query `eventos/{latest}/produtos` com `Where("category","==","bebida")` — filtro de **igualdade em campo único**, não exige index. Não é collection-group query (é subcoleção de um pai específico).

**Audit (`audit` collection):** discriminador `entityType` ganha o valor `"produto"` (aditivo; AD-002). Shape: `audit.Data(actorUID, "produto", produtoId, "<ação> em evento <eventoId>: <name>")`. `targetUid` carrega o `produtoId`; o `eventoId` e o `name` ficam no texto de `action` (audit tem um só campo de alvo). pt-BR.

## Decisões de design relevantes

1. **Cópia de bebidas na criação do evento (BR-ALM-EVT-006).** Dentro da transação de `CreateEvento`, **após** os reads existentes (`hasNearbyEvento`) e **antes** das writes (Firestore exige reads-antes-de-writes): se `latest != nil`, ler `eventos/{latest.ID}/produtos where category=="bebida"` e criar uma cópia de cada sob o evento novo, com `name`+`price` herdados e `remaining = -1` **sempre** (independente do source). As cópias recebem **metadados frescos**: `createdBy = actorUID`, `createdAt = updatedAt = now` (o mesmo `now` da tx) — não herdam timestamps/autor do produto-fonte. Sobremesas nunca copiadas. Primeiro evento (`latest == nil`) → nenhuma cópia. Tudo na **mesma transação** que cria evento + audit.
   - **As cópias NÃO geram entradas de audit individuais.** São efeito colateral atômico da criação do evento, já coberto pelo audit `"evento criado"`. Adicionar N audits de produto para uma ação que o usuário percebe como "criar evento" seria ruído. (Ponto para o Critic escrutinar.)
   - `latest` é computado fora da transação (como a lógica de cópia de campos já faz hoje) e seu `.ID` é reusado para o read dentro da tx. Race aceitável e consistente com o comportamento atual.

2. **Cascade de exclusão (DeleteEvento).** Acrescentar, na transação existente, o read+delete da subcoleção `produtos` (espelhando o que já é feito com `reservas`). Reads de `reservas` e `produtos` ocorrem antes de qualquer delete. `DeleteEventoResult` ganha `ProdutosRemovidos int`.

3. **Janela de edição herdada.** Mutações de produto (create/update/delete) leem o doc do evento **dentro da transação**, checam `ev.Date >= editWindowFloor()` (hoje−90d, TZ Toronto) → senão `409`. Evento inexistente → `404`. **List não** exige janela (produtos de evento somente-leitura ainda são listáveis, só-leitura).

4. **`remaining` obrigatório no create.** `*int` para distinguir ausente de `0`/`-1`. Ausente → `400` (UI sempre envia: toggle ilimitado=`-1` ou quantidade). Decisão: explícito > default silencioso. (Ponto leve para o Critic.)

5. **`category` imutável.** Não entra em `UpdateProdutoPayload`. Edição altera só `name`/`price`/`remaining` (Analyst edge case explícito).

6. **Ordem de checagem nos services de produto (unit-testabilidade).** Espelha `CreateEvento`: (1) `requireAlmoco` (403); (2) validação de payload (400) — category, name, price, remaining; **ambas pré-I/O**, antes de abrir a transação. Só depois a tx lê o evento e checa janela/existência (409/404). Isso mantém os casos 403 e 400 testáveis com client `nil` sem emulador (Passo 6, [testing.md §1](../../.claude/conventions/testing.md)). No update, validar só os campos presentes (ponteiros não-nil).

## Smoke end-to-end (Playwright)

**Aplica?** **Sim** — a feature adiciona superfície que o usuário percorre no browser (gestão de produtos embutida na página de edição do evento) com **mutação via UI** (criar produto → persistir → aparecer na lista). L-001/AD-023: checks estáticos não provam o submit do form.

Escopo (o Coder copia o padrão de `frontend/e2e/almoco-eventos.test.ts` + `testing.md` §7):

- **Matriz de acesso por role:** a gestão de produtos **não adiciona rota nova** — vive em `/almoco/eventos/[id]`, atrás do guard `(app)/almoco` já existente. A matriz de acesso de `/almoco` já é coberta por `frontend/e2e/smoke.test.ts` (sem-role redireciona; `almoco` e `gestao` acessam). **Nenhum guard novo** → não reescrever a matriz; o foco do smoke é o **happy-path de mutação**.

  | Rota/superfície | trabalhador (`almoco`) | delegador/admin (`gestao`) | sem-role |
  |---|---|---|---|
  | `/almoco/eventos/[id]` (+ produtos) | acessa | acessa | redireciona (coberto por smoke.test.ts) |

- **Happy-path crítico:** logado como `gestao` (tem `almoco:admin`), abrir um evento editável → adicionar uma **bebida** (nome, preço, marcar ilimitado) → submeter → asserir que o produto aparece na lista de produtos da página. (Opcional, se barato: editar preço e excluir, assertando o reflexo na lista.)

  **Escopo de seletores (correção do Critic):** o `ProdutosManager` é embutido na página de edição do evento, que já renderiza **3 inputs `inputmode="decimal"`** (os preços do evento) — estes colidem com o input de preço do produto (também `inputmode="decimal"`). (As capacidades do edit page são `type="number"` **sem** `inputmode` — não colidem com a quantidade `inputmode="numeric"` do produto, mas o escopo cobre os dois por robustez.) O componente expõe `data-testid="produtos-manager"` no elemento raiz; o smoke escopa **todos** os seletores dentro desse container (`page.getByTestId("produtos-manager")`).
  **Divergência consciente de [testing.md §7](../../.claude/conventions/testing.md):** a convenção recomenda localizar por `input[inputmode=...]`, e `data-testid`/`getByTestId` não são usados em nenhum e2e/componente hoje. A introdução do testid é deliberada — é a forma estável de escopar o container quando o componente coabita uma página com inputs do mesmo `inputmode`. Registrado para o eval não sinalizar como anti-padrão.

- **Seed novo?** **Reusa role existente** (`gestao` em `e2e/users.ts` — `almoco:admin`). Precisa de **dado semeado**: um evento editável para anexar produtos. O smoke semeia um doc `eventos/{id}` futuro via REST `Bearer owner` (mesmo padrão de bypass do `global-setup.ts`) no `beforeAll`. **Idempotência:** limpar no `beforeAll`/`afterAll` a subcoleção `eventos/{id}/produtos` **e** o doc do evento semeado (subcoleções não são deletadas em cascade pela REST do emulador — limpar produtos explicitamente antes de deletar o evento).

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `backend/internal/almoco/produto_types.go` | `Produto`, `CreateProdutoPayload`, `UpdateProdutoPayload`, `DeleteProdutoResult` |
| `backend/internal/almoco/produto_service.go` | `ListProdutos`/`CreateProduto`/`UpdateProduto`/`DeleteProduto` + helpers (`snapToProduto`, `produtoData`, validações) |
| `backend/internal/almoco/produto_handler.go` | 4 handlers HTTP de produto (camada fina) |
| `backend/internal/almoco/produto_service_test.go` | Unit: permissão (403) + validação (400) sem emulator |
| `backend/internal/almoco/produto_integration_test.go` | Integração: CRUD, cascade, cópia-de-bebidas, janela-90d (Skip sem emulator) |
| `backend/internal/almoco/produto_handler_test.go` | httptest: rotas, 401/403/400, lifecycle |
| `frontend/src/lib/components/ProdutosManager.svelte` | UI de gestão de produtos (lista por categoria, add, edit inline, delete) |
| `frontend/e2e/almoco-produtos.test.ts` | Smoke do happy-path de mutação |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/almoco/types.go` | `DeleteEventoResult` ganha `ProdutosRemovidos int` |
| `backend/internal/audit/audit.go` | Comentário de doc (linhas 2-3) inclui `"produto"` na lista de `entityType` (aditivo; sem mudança de código) |
| `backend/internal/admin/types.go` | Comentário de `AuditEntry.EntityType` (linha 31) inclui `"produto"` — terceiro lugar onde a enumeração vive (aditivo; sem mudança de código) |
| `backend/internal/almoco/service.go` | `CreateEvento` copia bebidas do `latest` (na tx); `DeleteEvento` cascade na subcoleção `produtos` + contagem |
| `backend/internal/almoco/handler.go` | `Router()` registra as 4 rotas de produto; `deleteEvento` já devolve `DeleteEventoResult` (sem mudança de fiação) |
| `backend/internal/almoco/service_integration_test.go` | Ajustar assert de cópia (eventos copiados agora podem ter bebidas) / DeleteEventoResult — se algum teste existente quebrar |
| `frontend/src/lib/types.ts` | `Produto` interface; comentário de `entityType` inclui `"produto"` |
| `frontend/src/lib/api.ts` | Payloads + métodos `listProdutos`/`createProduto`/`updateProduto`/`deleteProduto`; `deleteEvento` return type ganha `produtosRemovidos` |
| `frontend/src/lib/api.test.ts` | Casos dos novos métodos de produto |
| `frontend/src/routes/(app)/almoco/eventos/[id]/+page.svelte` | Importar/renderizar `ProdutosManager` (passa `eventoId` + `editable`); mensagem de confirmação de exclusão pode mencionar contagem de produtos (opcional) |

## Dependências entre passos

- Passos 2–5 (backend service/handler) dependem do Passo 1 (types).
- Passo 5 (handler) depende do Passo 2 (service de produto).
- Passos de teste backend (6–8) dependem dos seus alvos (2/3/4/5).
- Passo 10 (api.ts) depende do contrato (Passo 1, mas é só espelho TS — pode andar em paralelo ao backend).
- Passo 11 (ProdutosManager) depende do Passo 10 (api.ts).
- Passo 12 (integração na página) depende do Passo 11.
- Passo 14 (smoke e2e) depende de **todo** o backend + frontend prontos e `just all` rodando.

## Paralelização

- **Backend e frontend são independentes** uma vez fixado o contrato (Passo 1 + tabela acima). Podem andar em trilhas paralelas.
- `produto_service.go` (Passo 2, arquivo novo) e as modificações em `service.go` (Passos 3 e 4) tocam **arquivos diferentes** → podem ser paralelos entre si, mas **3 e 4 editam o mesmo `service.go`** → **não** paralelizar 3 com 4 (file lock).
- `handler.go` é editado só no Passo 5 (registro de rotas) — não colide com `produto_handler.go` (arquivo novo).
- Testes (6/7/8) são arquivos novos independentes entre si → paralelos, após seus alvos.

## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar:
- **Conflito de wildcard Chi `{id}` vs `{eventoId}`** — confirmado que reusar `{id}` evita o panic. Validar que `chi.URLParam(r,"id")` e `"produtoId"` resolvem corretamente nas rotas aninhadas.
- **Reads-antes-de-writes na tx de `CreateEvento`** — a cópia de bebidas adiciona um read (subcoleção do latest) que **deve** vir antes das writes. Garantir ordenação correta dentro do closure da transação.
- **Cópias de bebidas sem audit individual** — decisão deliberada (efeito do "evento criado"). Confirmar que satisfaz AD-002 (a transação inteira é atômica e auditada como criação de evento).
- **`remaining` obrigatório no create** vs default `-1` — confirmar com a expectativa (UI sempre envia).
- **Testes de integração existentes de evento** podem assumir contagens/ausência de subcoleção; `TestIntegration_CopyFieldsFromLatest` não cria produtos, então a cópia de bebidas será no-op (latest sem bebidas) — não deve quebrar, mas validar.
- **Coerção de input numérico (L-001)** — `remaining` e `price` na UI devem usar `type="text" inputmode="numeric"/"decimal"`, nunca `type="number" bind:value`.
- **Limpeza de subcoleção no e2e** — deletar `eventos` via REST não remove `produtos` aninhados; o smoke precisa limpar a subcoleção explicitamente.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente
- [x] Contrato de API definido antes de qualquer código
- [x] Mudança de Firestore identificada (subcoleção nova; sem rules; sem index — justificado)
- [x] Auth + checagem de role antes de I/O incluídas no plano
- [x] Mutação com audit usa transação (cópia de bebidas e cascade na mesma tx)
- [x] CORS considerado — sem mudança de origin
- [x] Plano de teste cobre service (sem emulator), handler (httptest), integration (emulator)
- [x] Smoke e2e decidido explicitamente (aplica + escopo: happy-path de mutação, reusa guard de `/almoco`)
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Oportunidades de paralelização e file locks declarados (Passos 3 e 4 não-paralelos — mesmo `service.go`)
- [x] Frontend: refetch após mutação (sem onSnapshot); defesa em profundidade (UI só-leitura quando evento não-editável); inputs `type="text"` para evitar L-001
- [x] pt-BR em mensagens de erro retornadas
