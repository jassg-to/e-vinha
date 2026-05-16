# Delta: Almoço Fraterno — Ciclo de vida do Evento

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe apenas quando esta feature modifica comportamento existente.
> Gerado na Fase 3 (R3-W1 do CriticReview) a partir do `Analyst.md` + tabela "Arquivos a modificar" do `Architect.md`.

## ADICIONADO

Requisitos inteiramente novos — não tinham equivalente no sistema.

- **Criar Evento** (`POST /api/v1/almoco/eventos`): data hoje-ou-futura, três preços e duas capacidades; cópia uniforme de todos os campos configuráveis do evento mais recente (primeiro evento exige tudo manual, sem default); inicializa `meatRemaining`/`veganRemaining` = capacidade e `reservationsOpen = true`.
- **Listar Eventos** (`GET /api/v1/almoco/eventos`): todos, ordenados por `date` decrescente; UI distingue editável (dentro de 90 dias ou futuro) de somente-leitura.
- **Editar Evento** (`PATCH /api/v1/almoco/eventos/{id}`): data, preços e capacidades; revalida proximidade (ignorando o próprio); ajusta `remaining` pelo delta de capacidade; restrito à janela de 90 dias.
- **Excluir Evento futuro** (`DELETE /api/v1/almoco/eventos/{id}`): apenas `date > hoje`; cascade atômico evento + reservas (no-op nesta mordida); relatório de confirmação obrigatório.
- **Regra de proximidade mínima de 15 dias** entre datas de eventos, checada via range query `[date−14d, date+14d]` dentro da transação da mutação.
- **Coleção Firestore `eventos/{autoId}`** (camelCase): `date`, três preços em centavos, duas capacidades, dois contadores `remaining`, `reservationsOpen`, `createdAt`/`createdBy`/`updatedAt`.
- **Pacote backend compartilhado `internal/audit`**: `Collection` const + `Data(actorUID, entityType, targetID, action)`.
- **Audit universal de eventos**: criar/editar/excluir gravam entrada de audit (`entityType:"evento"`, `targetUid:eventoId`) na mesma transação da mutação.
- **Páginas SvelteKit** sob `(app)/almoco/eventos/`: lista, `novo/`, `[id]/` (editar + excluir com confirmação).
- **Helpers de formatação frontend** (`format.ts`): `formatCAD`/`parseCADToCents`/`formatDateBR`/`todayTorontoISO`/`isEventoFuturo`/`isEventoEditavel`.
- **Métodos de API frontend** (`api.ts`): `listEventos`/`createEvento`/`updateEvento`/`deleteEvento`.

## MODIFICADO

Requisitos que mudam comportamento existente.
Formato: **comportamento original** → **novo comportamento**

- **Módulo Almoço:** `GET/POST/... /api/v1/almoco/*` respondia `501 "módulo em desenvolvimento"` (stub `almoco.Router()`) → passa a servir os endpoints reais de evento via `almocoHandler.Router()` com `InjectCallerRoles`.
- **Coleção `audit/{autoId}`:** documento modelado só para mutações sobre `users` (`actorUid`/`targetUid`/`action`/`timestamp`) → ganha campo discriminador `entityType` (`"user"`|`"evento"`); `targetUid` permanece mas vira **genérico** (id da entidade alvo, podendo ser `eventoId`). Aditivo — campos e índices existentes inalterados.
- **Escritas de audit do admin:** usavam o helper local `auditData(actorUID, targetUID, action)` → passam a usar `audit.Data(actorUID, "user", targetUID, action)` do pacote compartilhado, emitindo `actorUid`/`targetUid`/`action`/`timestamp` **byte-a-byte idênticos** + `entityType:"user"`.
- **Struct `admin.AuditEntry` (Go) e `AuditEntry` (TS):** sem `entityType` → ganham `EntityType string \`json:"entityType"\`` / `entityType?: string`, cabeando o tipo de ponta a ponta até a página de auditoria.
- **Página de auditoria admin** (`(app)/admin/auditoria/+page.svelte` + `AuditEntryCard.svelte`): não exibia tipo de entidade → exibe `entityType` (coluna/linha "Tipo").
- **Hub do Almoço** (`(app)/almoco/+page.svelte`): placeholder → hub mobile-first com link/card para "Eventos" (espaço reservado para Reservas/Caixa/Cozinha em mordidas futuras).
- **Regra de unicidade de evento (BR-ALM-EVT-001):** "no máximo um evento por mês de calendário" → "**distância mínima de 15 dias** entre datas de eventos" (revisado 2026-05-29; barrava eventos legítimos em meses adjacentes).
- **Capacidades na criação (BR-ALM-EVT-005):** default hardcoded `meat=90`/`vegan=10` → seguem a regra de cópia do mais recente; primeiro evento informa manual, sem default (revisado 2026-05-28).
- **Janela de edição (BR-ACL-014):** "os 3 eventos mais recentes são editáveis" → "eventos com `date` dentro dos últimos 90 dias (`date >= hoje − 90d`), mais os futuros" (revisado 2026-05-28).

## REMOVIDO

Requisitos / artefatos que não se aplicam mais.

- **Resposta stub `501 "módulo em desenvolvimento"`** para `/api/v1/almoco/*` — substituída pelos endpoints reais.
- **Helper local `auditData` em `admin/service.go`** — removido em favor de `audit.Data` no pacote compartilhado.
- **Capacidades default `meat=90`/`vegan=10`** — sem mais valores hardcoded (substituídos por cópia/manual).
- **Restrição de calendário "um evento por mês"** — substituída pela distância de 15 dias.
- **Critério de edição "3 mais recentes"** — substituído pela janela de 90 dias.

## Não muda (confirmado)

- `firestore.rules` — sem `onSnapshot` cliente nesta mordida; cliente nunca lê `eventos` direto (deny-all permanece; backend usa Admin SDK).
- `firestore.indexes.json` — lista e proximidade usam só o campo único `date` (single-field automático); audit mantém os índices existentes.
- Região `northamerica-northeast2`, CORS origins, e padrão handler/service/types — inalterados.
