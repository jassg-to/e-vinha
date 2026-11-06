# Eval Report: Almoço Fraterno — Bebidas e Sobremesas (entidade Produto)

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
> Data: 2026-05-31.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet`) | ✅ 0 erros |
| Backend tests **sob emulador** (`firebase emulators:exec`) — pacote `almoco` | ✅ `ok` 84.0% — todos PASS |
| Integration tests produto (`TestIntegration_Produto_*` efetivamente `--- PASS`, não SKIP) | ✅ rodaram sob emulador (CRUD, cópia-bebidas, primeiro-evento, cascade, 409, 404, remaining=0) |
| Backend coverage (pacote `almoco`, com emulador) | ✅ 84.0% ≥ 70% |
| Frontend lint (prettier + eslint) | ✅ 0 erros |
| Frontend svelte-check | ✅ 0 erros / 0 warnings (477 arquivos) |
| Frontend build (`adapter-static`) | ✅ limpo |
| Frontend tests (vitest) | ✅ 70/70 passou (api.test.ts inclui 4 casos de produto) |
| E2E Playwright (smoke de **submit** da feature, sob `just all`) | ✅ **1 passed** — `almoco-produtos.test.ts` rodado ao vivo (preenche nome+preço → "Adicionar" → item aparece via refetch) |
| Firestore rules (carregam no emulator) | ✅ sem mudança (deny-all permanece); emulador subiu limpo |

### Nota sobre a suíte `admin` (não-bloqueante, fora de escopo)

Ao rodar `almoco + audit + admin` juntos sob um único emulador, 2 testes do pacote **`admin`** falharam: `TestSyncUser_FirstUserBecomesAdmin` e `TestPatchRoles_LastAdminConflict_OnGestaoDemote`. **Investigado:** rodando o pacote `admin` **isolado** sob emulador, passa 100% (`ok admin 2.292s`). As falhas são **poluição de estado cross-pacote** na coleção compartilhada `users` (testes do `admin` assumem coleção controlada; outro binário de teste a sujou no emulador compartilhado) — **não** uma regressão do produto. A feature tocou `admin` apenas num **comentário de doc** (`admin/types.go:31`), zero mudança de lógica. O pacote `almoco` (onde vive 100% do código de produto) passa integralmente.

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | 4 handlers (`produto_handler.go`), 4 métodos service (`produto_service.go`), types (`produto_types.go`), rotas (`handler.go:35-38`), payloads+métodos TS (`api.ts:35-46,148-186`), interface `Produto` (`types.ts:22-31`). |
| COMPORTAMENTO | ✅ | Cópia de bebidas na tx (`service.go:197-228`, `category=="bebida"`, `remaining=-1` sempre, sobremesas não); primeiro evento sem cópia (`if latest != nil`); CRUD completo; `category` ausente do update; cascade (`service.go:394-410`, `ProdutosRemovidos`); janela na tx; audit atômico (`produto_service.go:78,132,172`); cópias sem audit individual. |
| EDGE CASES | ✅ | preço≤0/ausente→400; nome vazio pós-trim→400; categoria inválida→400; `remaining<-1`→400; `remaining=0` aceito; fora-janela→409; evento inexistente→404; produto inexistente→404 (update+delete). |
| TESTS | ✅ | Unit sem emulador (client `nil`, regras pré-I/O): 4×403 + 7 create + 3 update. Integration em arquivo `_integration_test.go` separado: 8 cenários. Handler httptest: 401/403/400/lifecycle. Ramos de erro cobertos. |
| PADRÕES | ✅ | handler/service/types; permissão antes de I/O; audit na mesma tx; `actorUID` via `mw.UIDFromContext`. `ProdutosManager.svelte` 100% L-001 (todos `type="text"`+`inputmode`). Svelte 5 runes corretas; refetch sem onSnapshot; `goto` só em `onMount`/async (sem `$effect` → guard não exigido). |
| SEGURANÇA | ✅ | 4 rotas dentro de `r.Group(InjectCallerRoles)` (`handler.go:29-40`); `requireAlmoco` é o 1º check; body validado pré-I/O; `actorUID` nunca do body; sem rules nova (Admin SDK only); sem credencial em log. |
| CONFIG | ✅ | Sem env var nova, sem secret, sem mudança de workflow/CORS — confere com o spec. |
| NO EXTRAS | ✅ | Nenhum endpoint/campo extra; sem lógica de reservas/decremento (corretamente fora de escopo); `DeleteProdutoResult` só `produtoId`. |
| E2E | ✅ | `almoco-produtos.test.ts` exercita o **submit** real, escopado em `[data-testid="produtos-manager"]`, role `gestao`, idempotente (`Bearer owner`). **Rodado ao vivo: 1 passed.** A asserção pós-`Adicionar` lê a lista via `api.listProdutos` (GET real → Firestore), logo confirma persistência (round-trip pelo backend), não DOM otimista. |

## Findings

**F-01 — ⚠️ (FORA DE ESCOPO, pré-existente) L-001 em `+page.svelte:184-194`**
Os inputs de **capacidade do evento** (`meatCapacity`, `veganCapacity`) usam `type="number" bind:value` — o anti-padrão L-001. **Não pertence à superfície de produto:** são campos do CRUD de evento (mordida `almoco-evento`), e o único trecho que esta feature adicionou ao arquivo (`import` + `<ProdutosManager …>`) já está commitado e não toca esses inputs. O componente de produto (`ProdutosManager.svelte`) é totalmente conforme. Surfaceado como dívida técnica do escopo de evento, **não** como gap do produto. Os `requiredInt`/validações (`+page.svelte:99,114-115`) tratam o valor via `Number(str)`, mas o casamento `type="number"` + `$state("")` string é exatamente o padrão que sangrou em 2026-05-30 — vale uma verificação separada na mordida de evento.

**F-02 — ⚠️ (menor) Cobertura do smoke E2E**
`almoco-produtos.test.ts` cobre o happy-path de **criação** (o que o spec exige). A persistência **é** confirmada (a lista é relida do backend após o submit). Não há smoke para **editar** nem **excluir** produto, e não há um reload de página explícito. Ambos são reforços opcionais — o spec pediu o submit da mutação, que está coberto e passou ao vivo.

## Veredito

- [ ] **PASS** — todos os critérios ✅, pronto para arquivar
- [x] **PARTIAL PASS** — apenas ⚠️, arquivar com gaps anotados
- [ ] **FAIL** — um ou mais ❌, items específicos devem voltar pro Coder

**Os 9 critérios da rubric passam (✅).** Os dois ⚠️ são: F-01 (dívida L-001 **fora do escopo** desta feature, na superfície de evento) e F-02 (reforços opcionais de smoke). Nenhum bloqueia o arquivamento da mordida de produto. Recomendação: arquivar; abrir um quick-task separado para F-01 na mordida de evento.
