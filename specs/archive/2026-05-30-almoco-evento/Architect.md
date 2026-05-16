# Architect: Almoço Fraterno — Ciclo de vida do Evento

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Novo pacote backend `internal/almoco` (substitui o stub `501`) seguindo o padrão handler/service/types do `internal/admin` (AD-001): handler fino, service dono da regra, types só structs. Permissão (`roles.almoco` presente) checada antes de qualquer I/O Firestore (convenção backend-go §5). Mutação + audit no mesmo `RunTransaction` (AD-002, invariante).

Frontend mobile-first sob `(app)/almoco/eventos/`, consumindo a API via `apiFetch` (sem `onSnapshot` nesta mordida — coordenador opera pré-evento, refetch após mutação basta; o realtime cozinha↔caixa de BR-ALM-CXA-001 é de outra mordida). Como o SPA não lê `eventos` direto pelo JS SDK, **`firestore.rules` não muda** (deny-all ao cliente permanece; backend usa Admin SDK que bypassa rules).

**Decisões-chave:**

1. **Identidade estável + distância mínima de 15 dias via query de proximidade.** Evento é `eventos/{autoId}` (id surrogate estável — futura subcoleção `eventos/{id}/reservas` depende disso). A regra de não-duplicação (BR-ALM-EVT-001 revisado: ≥15 dias entre eventos) é checada por uma **range query** sobre `date` na janela `[date − 14d, date + 14d]` (excluindo o próprio evento na edição); se a janela tem qualquer outro evento, rejeita 409. A query roda dentro do `RunTransaction` da mutação para leitura consistente; a atomicidade contra escrita concorrente é best-effort (phantom-read não é prevenido) — **risco aceito como desprezível** (alvo é erro humano de duplicação, não corrida de escrita; um coordenador opera o setup). Não há doc sentinela — a regra de proximidade não é chaveável por ponto.

2. **`date` como string ISO date `YYYY-MM-DD`** (date-only). Evita complexidade de timezone/hora: ordenação e range query lexicográficos = cronológicos. "Hoje" e os limites da janela de 15/90 dias são computados em **America/Toronto** (timezone do centro), não UTC. O label de mês ("maio/2026") é derivado da `date` no frontend — não há campo `yearMonth` persistido.

3. **Dinheiro em centavos inteiros** (`int`). `precoPresencial: 2500` = CAD $25.00. Evita erro de ponto-flutuante em somas (pagamentos virão). UI formata para `$25.00` e faz parse de volta a centavos.

4. **Audit universal, generalização aditiva.** Novo pacote compartilhado `internal/audit` com `audit.Data(actorUID, entityType, targetID, action)` e `audit.Collection`. Adiciona o campo discriminador `entityType` (`"user"` | `"evento"`) ao doc de audit; **mantém** o campo `targetUid` (= id da entidade alvo, genérico) e portanto **não muda índices nem queries do admin**. Admin migra seu `auditData` local para o helper compartilhado (passando `entityType:"user"`). Eventos escrevem `entityType:"evento"`, `targetUid:eventoId`. Rename completo `targetUid→entityId` foi deliberadamente **não** feito para conter blast radius — ver *Riscos*. **Cabear de ponta a ponta:** para `entityType` chegar ao frontend, o struct Go `admin.AuditEntry` ganha `EntityType string \`json:"entityType"\`` (flui via `DataTo`); senão `GetAudit` nunca o emite e o campo fica sempre `undefined`. O display na página de auditoria é atualizado para mostrar o tipo.

5. **JSON/Firestore em camelCase** (consistente com `admin` — `displayName`, `lastLoginAt`). Os nomes snake_case nos docs de regra de negócio (`preco_presencial`) são naming de documentação; o wire/Firestore usa `precoPresencial` etc.

6. **Campos opcionais via ponteiro (`*int`/`*string`), não `json.RawMessage`.** Não há semântica de "null = remover" aqui (não se anula um preço) — só "ausente vs presente": no create, ausente → copia do mais recente; no update, ausente → no-op. Ponteiro `nil` expressa isso. (AD-003/RawMessage é para null-removal, que não se aplica.)

7. **Semântica da data no PATCH (resolve contradição data-futura × janela de edição).** BR-ALM-EVT-002/025 exige data hoje-ou-futura, mas BR-ACL-014 deixa editável qualquer evento dentro de 90 dias — *incluindo passado recente*. Para não travar a edição de um evento de ontem: no PATCH, **`date` omitido (`*string` nil) → mantém a data existente, mesmo se passada (OK)**; **`date` fornecido → deve ser hoje-ou-futura** (senão 400). Reenviar a mesma data passada explicitamente é rejeitado — basta omitir o campo. No create, `date` é sempre obrigatório e hoje-ou-futura.

8. **Timezone — embed de tzdata.** O backend resolve "hoje" via `time.LoadLocation("America/Toronto")`, que falha em container mínimo sem zoneinfo. O pacote `almoco` (ou `main`) deve fazer `import _ "time/tzdata"` para embutir a base de timezones no binário. Round 2 confirma o Dockerfile.

## Contrato de API

Base: `/api/v1/almoco/eventos`. Auth: middleware Firebase (já aplicado em `/api/v1`). Papel mínimo: `roles.almoco` presente (qualquer valor) — checado por middleware de injeção de roles + service.

| Método | Rota | Request body | Response | Status sucesso | Erros |
|---|---|---|---|---|---|
| `GET` | `/almoco/eventos` | — | `Evento[]` (ordem `date` desc) | 200 | 403 |
| `POST` | `/almoco/eventos` | `CreateEventoPayload` | `Evento` | 201 | 400, 403, 409 (a <15 dias de outro / primeiro evento sem preços) |
| `PATCH` | `/almoco/eventos/{id}` | `UpdateEventoPayload` | `Evento` | 200 | 400, 403, 404, 409 (fora da janela 90d / a <15 dias de outro) |
| `DELETE` | `/almoco/eventos/{id}` | — | `{ eventoId, reservasRemovidas }` | 200 | 403, 404, 409 (evento não-futuro) |

`CreateEventoPayload`: `{ date: "YYYY-MM-DD", precoPresencial?: int, precoTakeoutCompleta?: int, precoTakeoutSoPote?: int, meatCapacity?: int, veganCapacity?: int }` — campos `?` ausentes copiam do evento mais recente; no primeiro evento do sistema, ausência → 400.

`UpdateEventoPayload`: mesmos campos, todos opcionais (`*`); ausente → no-op.

**Mapa de status (palette existente 400/403/404/409/500):** validação → 400; `roles.almoco` ausente → 403; proximidade <15 dias / fora da janela 90d / exclusão de não-futuro → 409 (conflito de estado); id inexistente → 404; erro de transação → 500. Mensagens em pt-BR.

## Modelo de dados Firestore

**Coleção nova `eventos/{autoId}`** (camelCase):

| Campo | Tipo | Notas |
|---|---|---|
| `date` | string | ISO `YYYY-MM-DD` (date-only); base da ordenação e da range query de proximidade |
| `precoPresencial` | int | centavos CAD |
| `precoTakeoutCompleta` | int | centavos CAD |
| `precoTakeoutSoPote` | int | centavos CAD |
| `meatCapacity` | int | |
| `veganCapacity` | int | |
| `meatRemaining` | int | init = `meatCapacity`; edição de capacidade ajusta pelo delta |
| `veganRemaining` | int | init = `veganCapacity` |
| `reservationsOpen` | bool | default `true` |
| `createdAt` | timestamp | |
| `createdBy` | string | actorUID |
| `updatedAt` | timestamp | setado em edição |

**Sem coleção sentinela** — a regra de proximidade (≥15 dias) é uma range query sobre `date`, não chaveável por doc-ponto.

**Coleção `audit/{autoId}` (alterada — aditiva):** acrescenta `entityType: string` (`"user"`|`"evento"`). Campos existentes (`actorUid`, `targetUid`, `action`, `timestamp`) inalterados.

**Indexes:** `firestore.indexes.json` **sem mudança**. Lista (`OrderBy date desc`) e proximidade (`Where date >= lo AND date <= hi`) usam só o campo único `date` — índice single-field automático nos dois sentidos, sem composto. Audit mantém os índices `actorUid+timestamp` e `targetUid+timestamp` existentes (a query de audit por evento usa `targetUid`).

**`firestore.rules`:** sem mudança (sem `onSnapshot` cliente nesta mordida).

## Arquivos a criar

| Arquivo | Propósito |
|---|---|
| `backend/internal/audit/audit.go` | Helper compartilhado: `Collection` const + `Data(actor, entityType, targetID, action)` |
| `backend/internal/almoco/types.go` | `Evento`, `CreateEventoPayload`, `UpdateEventoPayload`, `DeleteEventoResult` |
| `backend/internal/almoco/service.go` | `Service`, `HTTPError`, `CreateEvento`/`ListEventos`/`UpdateEvento`/`DeleteEvento` + helpers (cópia de config, range de proximidade ±14d, "hoje" Toronto, role check, snapToEvento) |
| `backend/internal/almoco/handler.go` | Router real + `InjectCallerRoles` middleware + handlers finos (substitui stub) |
| `backend/internal/almoco/service_test.go` | Unit sem emulator: permissão (nil client → 403), validação (preço ≤0, data passada, primeiro-evento-sem-preço, delete não-futuro, edit fora da janela) |
| `backend/internal/almoco/service_integration_test.go` | Emulator (`t.Skip` via DialTimeout): create/list/edit/delete happy path, unicidade de mês, cascade (vazio nesta mordida) |
| `frontend/src/lib/format.ts` | `formatCAD(cents)`, `parseCADToCents(str)`, `formatDateBR(iso)`, `todayTorontoISO()`, `isEventoEditavel(date)`, `isEventoFuturo(date)` |
| `frontend/src/lib/format.test.ts` | Vitest dos helpers de format/data |
| `frontend/src/routes/(app)/almoco/eventos/+page.svelte` | Lista de eventos (badges editável/somente-leitura; ações novo/editar/excluir) |
| `frontend/src/routes/(app)/almoco/eventos/novo/+page.svelte` | Form criar (pré-preenche cópia se houver evento; manual no primeiro) |
| `frontend/src/routes/(app)/almoco/eventos/[id]/+page.svelte` | Form editar + excluir (diálogo de confirmação com relatório) |

## Arquivos a modificar

| Arquivo | Mudança |
|---|---|
| `backend/internal/admin/service.go` | Migrar `auditData`/escritas de audit para `audit.Data(..., "user", ...)` + `audit.Collection`; remover helper local |
| `backend/cmd/server/main.go` | Construir `almoco.NewService(fs)` + `almoco.NewHandler(svc)`; trocar `r.Mount("/almoco", almoco.Router())` por handler real |
| `frontend/src/lib/types.ts` | Adicionar `Evento`; adicionar `entityType?: string` a `AuditEntry` |
| `frontend/src/lib/api.ts` | Adicionar `listEventos`/`createEvento`/`updateEvento`/`deleteEvento`; export de `Evento` |
| `frontend/src/routes/(app)/almoco/+page.svelte` | Virar hub: link para "Eventos" (placeholders de Reservas/Caixa/Cozinha viram mordidas futuras) |
| `frontend/src/routes/(app)/admin/auditoria/+page.svelte` + `AuditEntryCard.svelte` | (opcional, baixo custo) exibir `entityType` |

## Dependências entre passos

- Backend `service.go` (P4) depende de `audit.go` (P1) e `types.go` (P3).
- `handler.go` (P5) depende de `service.go` (P4).
- `main.go` (P6) depende de `handler.go` (P5).
- Admin migration (P2) depende de `audit.go` (P1).
- Unit tests (P7) dependem de `service.go` (P4); integration (P8) de `handler.go`/`main.go`.
- Frontend `api.ts` (P12) depende de `types.ts` (P9) e `format.ts` (P10).
- Páginas (P13–P16) dependem de `api.ts` (P12), `types.ts` (P9), `format.ts` (P10).
- Páginas consomem a API real → idealmente após backend (P1–P6), mas podem ser escritas em paralelo contra o contrato fixado.

## Paralelização

- Trilha backend (P1→P2, P3→P4→P5→P6, testes P7/P8) e trilha frontend (P9, P10→P11, P12→P13–P16) são independentes após o contrato de API estar fixado neste Architect.
- **File locks:** `main.go` tocado só por P6; `admin/service.go` só por P2; cada página Svelte é arquivo próprio. Nenhum passo escreve em arquivo de outro.
- `audit.go` (P1) é gargalo: P2 e P4 dependem dele.

## Riscos e questões em aberto

1. **Proximidade de 15 dias via query (não atômica).** A range query `[date−14d, date+14d]` dentro da transação dá leitura consistente mas **não** previne phantom-read (dois creates concorrentes a 10 dias de distância poderiam ambos passar). Risco aceito como desprezível: o alvo declarado pela dona do domínio é duplicação acidental por erro humano, não corrida de escrita simultânea; um único coordenador opera o setup pré-evento. Se algum dia houver necessidade de garantia dura, opções: (a) sentinela por "bucket" de datas, (b) constraint server-side. Critic: confirmar que o risco é aceitável para o domínio. **Limite de fronteira a validar:** "≥15 dias" ⇒ conflito quando distância ≤14 ⇒ janela inclusiva `[date−14d, date+14d]`; 15 dias exatos cai fora da janela (permitido).
2. **Audit aditivo vs rename completo.** Mantido `targetUid` (genérico) + novo `entityType`, para não mexer em índices/queries do admin. Wart: nome `targetUid` carrega `eventoId`. Rename `targetUid→entityId` (mais limpo) foi adiado — fácil de fazer depois (sem dados de audit valiosos, é dev/interno). Critic/dona: aceitar o débito ou subir o rename para esta mordida?
3. **Timezone de "hoje".** Validação de futuro/janela usa data local America/Toronto. Se o servidor/SDK divergir, eventos perto da meia-noite podem classificar errado. Critic: confirmar a fonte de TZ.
4. **Limite de 500 ops por transação no cascade de delete.** Hoje cascade é no-op (sem reservas). Quando reservas existirem em volume, delete-em-transação pode estourar 500 ops → exigirá bulk-delete em lotes. Fora do escopo desta mordida; anotado para a mordida de Reservas.
5. **Middleware de roles duplicado.** `almoco` terá seu próprio `InjectCallerRoles` espelhando o `InjectCallerInfo` do admin (~15 linhas). Dedup para um `middleware.InjectRoles` compartilhado foi adiado para não tocar o admin além do necessário. Débito menor.
6. **Ajuste de `remaining` na edição de capacidade.** Implementado como `novoRemaining = novaCapacidade - (capacidadeAntiga - remainingAntigo)` (preserva consumo). Sem reservas, consumo = 0 → `remaining = novaCapacidade`. Critic: validar a fórmula do delta.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente
- [x] Contrato de API definido antes de qualquer código
- [x] Mudança de Firestore identificada (coleção `eventos`; audit aditivo; sem sentinela; rules/indexes sem mudança — justificado)
- [x] Auth + checagem de role antes de I/O incluídas no plano
- [x] Mutação com audit usa transaction (não duas escritas independentes)
- [x] CORS considerado — sem mudança de origin
- [x] Plano de teste cobre service (sem emulator), integration com emulator (`t.Skip`)
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Oportunidades de paralelização e file locks declarados
- [x] Frontend: sem `onSnapshot` (justificado); guards reativos já no `(app)/almoco/+layout.svelte`; sem logout novo; sem store novo (fetch direto como na página de auditoria)
- [x] pt-BR em mensagens de erro retornadas
