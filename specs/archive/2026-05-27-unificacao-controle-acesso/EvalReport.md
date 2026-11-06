# Eval Report: Unificação do Controle de Acesso

> Fase 4b — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./internal/admin/...`) | ✅ 0 erros |
| Backend tests (`go test ./internal/admin/...`) | ✅ passou (unit roda com `nil` client; integration *skip* sem emulator — padrão AD-008) |
| Backend coverage | ⚠️ 22.2% — **unit-only**; ramos de I/O (transactions/queries) cobertos por integration tests emulator-gated que *skipam* neste ambiente. Não é falha: ramos de permissão/validação 100% cobertos por unit |
| Frontend lint (`prettier --check` + `eslint`) | ✅ 0 erros |
| Frontend svelte-check (`npm run check`) | ✅ 0 erros / 0 warnings (465 arquivos) |
| Frontend build (`npm run build`) | ✅ limpo (adapter-static, site escrito em `build`) |
| Frontend tests (`vitest run`) | ✅ 48 passou / 7 arquivos |
| Frontend coverage `src/lib/**` | ✅ 95.09% stmts / 86.95% branch (≥70%) |
| Firestore rules | ✅ N/A — Architect declara rules inalteradas; `git diff main...dev -- firestore.rules` vazio (confirmado) |
| Orphan `.role` no frontend (Step 22 regex) | ✅ ZERO MATCHES |
| Orphan removed-symbols (`PatchRole`/`RolePayload`/`validRoles`/`roleFromCtx`/`callerRoleKey`/`viewerRole`/`ViewerRole`) | ✅ none — remoção limpa em backend e frontend |

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os arquivos de Architect.md existem e implementam o descrito |
| COMPORTAMENTO | ✅ | Poderes admin, escopo delegador, self-demote livre, 409 último admin, tela de espera, card hub — todos presentes |
| EDGE CASES | ✅ | Self-demote, último admin (2 triggers), bloqueio gestao delegador, roles vazio, valor inválido, JSON malformado — tratados |
| TESTS | ✅ | Unit roda sem emulator (`nil` client); integration em `*_integration_test.go` separado; ramos de erro testados |
| PADRÕES | ✅ | handler/service/types; permissão antes de I/O; mutação+audit na mesma `RunTransaction`; `actorUID` via `mw.UIDFromContext`; guards `if (browser)` bidirecionais; stores subscribe-only; query último admin migrada |
| SEGURANÇA | ✅ | Rotas privadas em `r.Group(InjectCallerInfo)` sob authMW; body validado; sem coleção nova (rules intactas); sem token em log |
| CONFIG | ✅ | Feature não introduz env vars novas — nada a adicionar em `.env.example`/secrets. Emulator vars já cobertas por `just api` |
| NO EXTRAS | ✅ | Tests extras cobrem comportamento existente (não scope creep); zero código de produção fora do spec |

## Findings

Nenhum ❌. Os dois itens operacionais abaixo foram **confirmados pela dona do domínio (2026-05-26)** — deixam de ser pendência:

1. **✅ (resolvido) Step 25 — reset manual da coleção `users/`.** Executado manualmente em 2026-05-26. Registro adicionado a `specs/STATE.md` › Quick Tasks Completed nesta fase para fechar o loop de documentação.

2. **✅ (resolvido) Step 22b — validação manual no browser.** Os 6 cenários (a–f) foram executados manualmente em 2026-05-26 pela dona do domínio. Não verificável a partir do disco pelo avaliador, mas confirmado pela humana.

### Verificações de robustez (adversarial) — todas OK

- Query do último admin migrada para `Where("roles.gestao", "==", "admin")` em [service.go:224](../../backend/internal/admin/service.go#L224) — o ponto CRÍTICO do spec não foi esquecido.
- Exceção self-demote (`actorUID == targetUID && gestaoValue == nil`) em [service.go:183](../../backend/internal/admin/service.go#L183), antes do check admin.
- Self-demote delegador não dispara proteção último admin (target.gestao == "delegador" ≠ "admin"); auto-promoção delegador→admin bloqueada (403). Ambos com teste.
- `snapToUserDoc` ([service.go:361](../../backend/internal/admin/service.go#L361)) só lê o mapa `roles`, ignora `role` legado — defensivo para docs antigos.
- `AdminUserCard.svelte` removeu o par `<dt>Nível</dt>+<dd>` inteiro; grid `auto 1fr` intacto (sem `<dt>` órfão).
- BR-ACL-002 marcada `_Regra revogada._` (linha única) com numeração 001–014 preservada.

## Veredito

- [x] **PASS** — todos os 8 critérios ✅; sensores verdes. Dois itens operacionais ⚠️ (Step 25 STATE.md, Step 22b manual) são notas, não falhas de implementação.
- [ ] **PARTIAL PASS**
- [ ] **FAIL**
