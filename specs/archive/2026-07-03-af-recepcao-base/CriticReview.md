# Critic Review: Atendimento Fraterno — Recepção base (agendamentos)

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica.
> Round 2 = fresh-eyes adversarial por agente independente.

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco (agente `general-purpose`, zero contexto do autor) achou **1 blocker** e **2 warnings** adicionais que Round 1 perdeu — todos verification errors de frontend, não redesign. Todas aplicadas.

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-B1 | **`frontend/src/lib/phone.ts` já existe, é compartilhado e o spec planejava um duplicado em path inexistente.** O helper existente (`guessE164` com `CA_EXCEPTIONS`+3º-dígito ajustado em prod, `waMeUrl`, teste `phone.test.ts`) é importado por 5 telas do Almoço e seu próprio comentário já cita AGD-020. O spec criava `frontend/src/lib/utils/phone.ts` — mas `src/lib/utils/` **não existe** (convenção do repo é flat `src/lib/*.ts`) e o existente não cobre o caso Instagram `@`. Seguir o spec literalmente quebraria a convenção e duplicaria a heurística. Verificado: `utils/` ausente; `phone.ts` presente sem ramo `@`/letra. | Architect §Arquivos a criar (removido phone.ts/test.ts da lista "criar" + nota R2-B1), §Arquivos a modificar (entrada "estender phone.ts/phone.test.ts"); tasks.md Passo 10 e Passo 13a (reescritos para **estender** o arquivo existente, preservando `guessE164`/`waMeUrl`/`CA_EXCEPTIONS`) |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-W1 | **PATCH `json.RawMessage` espelha `admin`, não `almoco`.** O spec repete "espelhando `almoco`", mas `almoco` não usa `json.RawMessage` em lugar nenhum (só `*string`/`*int`). O padrão ausente-vs-null-vs-valor vive em `admin/service.go:parseRoleValue` (`string(raw)=="null"`). Um coder olhando o almoco não acharia o modelo. | Architect §Decisões estruturais (nova bullet: modelo é `admin.parseRoleValue`); tasks.md Passo 1 (cita `admin/service.go:parseRoleValue`, não almoco) |
| R2-W2 | **Heurística AF diverge entre a tabela literal BR-AF-AGD-020 e o `guessE164` de prod.** A tabela da BR diz "10 díg→+1, 11→+55" simples; o `phone.ts` aplica `CA_EXCEPTIONS` + lógica de 3º-dígito (8/9→BR). Estendendo o arquivo compartilhado, os testes da BR-AF-AGD-020 (Passo 13a) podem conflitar com o comportamento atual. Decisão registrada: a heurística de prod é autoritativa; a tabela da BR é aproximada — não reescrever os casos existentes. | Architect §Arquivos a modificar (nota W2 em phone.test.ts); tasks.md Passo 13a (não reescrever casos atuais) |

### Round 2 Notes reconhecidas

- **N1 (`utils/` subdir sem precedente):** absorvida em R2-B1 (manter flat `src/lib/`).
- **N2 (ROADMAP linha 19 lista #8 como AGD-001..020):** Passo 15 já atualiza ROADMAP; reforçado que a carvação move AGD-005/006/009/011..016 para a mordida seguinte.

### Round 2 Riscos residuais (não verificáveis offline)

- `status="realizado"` sem trava 24h / AGD-009 não vazando: o código ainda não existe; só dá para confirmar que AGD-009/013 estão fora de escopo (estão). Verificação real só no primeiro passe do `sdd-codificador`.

### Suposições do spec que Round 2 VERIFICOU verdadeiras

`firestore.rules` sem mudança (deny-all cobre `agendamentos`; sem onSnapshot) · sem index composto (`Where(date==d)` single-field) · `audit.Data(actorUID,entityType,targetID,action)` assinatura exata · padrão handler/service (`requireAlmoco`/`todayToronto`/`snapToEvento`/`eventoData`/`CallerRoles`/`InjectCallerRoles`/`writeServiceError`/`HTTPError`/`mw.UIDFromContext` existem) · `main.go` mount coerente com almoco · `StatusBadge` genérico 5 variantes · subset Material Symbols em `app.html` (status-icons presentes; `add`/`person_off`/`event_busy`/`undo` ausentes → Passo 12b necessário) · guard layout com `if(browser)` · seed e2e (`Role` type + `USERS` iterado por global-setup) · `.test.ts` convenção e2e · `admin.RolesPayload.Atendimento json.RawMessage` já vivo.

---

## Round 1 (autocrítica) — findings

Autocrítica do autor (mesma janela de contexto). Foco em lógica, fidelidade às BRs e consistência entre arquivos do spec. **1 blocker + 4 warnings + 2 notes.** Todas aplicadas.

### Round 1 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-B1 | **Invariante de capacidade (BR-AF-AGD-003) pode ser violada por un-cancel.** O gatilho de revalidação do PATCH ("se date e/ou slot mudam") perde o caminho `status: cancelado→ativo` com date/slot inalterados: un-cancelar um 3º registro num slot com 2 ativos passa para 3 ativos sem checagem. BR-AF-AGD-003 é THE regra central da fatia. Correção: gatilho por **estado-resultante** (registro com `slot!=""` e `status!=cancelado` ⇒ sempre reconta `(date,slot,status≠cancelado)` excluindo o próprio doc), não por "que campo mudou". | Architect §Contrato PATCH (predicado reescrito); tasks.md Passo 2 |

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-W1 | **`StatusBadge` é genérico (5 variantes semânticas), não renderiza a string de status crua.** O spec referenciava `StatusBadge` sem definir o mapa dos 7 status AF → variante+label+icon. | Architect nova §UI (tabela de mapeamento); tasks.md Passo 11 |
| R1-W2 | **Material Symbols é subset declarado em `app.html` via `&text=`.** Ícone fora da lista renderiza como texto literal. (a) `app.html` faltava em "Arquivos a modificar"; (b) `whatsapp`/`instagram` não são glifos — Passo 10 pedia ícone de marca inexistente. | Architect §UI + §Arquivos a modificar (app.html); tasks.md novo Passo 12b + Passo 10 (ícone genérico) |
| R1-W3 | **Atalho de remarcação (BR-AF-AGD-010), em escopo no Analyst, ausente de tasks.md.** | tasks.md Passo 12 (atalho explícito) |
| R1-W4 | **Tipos do `UpdateAgendamentoPayload` não enumerados** (quais campos são `json.RawMessage` vs `*string`) — risco de cair na armadilha de AD-003 no campo errado. | Architect §Contrato PATCH (tipos por campo); tasks.md Passo 1 |

### Round 1 Notes reconhecidas

- **R1-N1:** Architect tinha uma segunda seção "Arquivos a modificar _(pendente)_" duplicada (leftover de template) — removida.
- **R1-N2:** seed e2e do `almoco` usa `firestoreRoles:{almoco:"trabalhador"}` (valor canônico é `membro`) — pré-existente, fora de escopo; o seed novo `atendimento:"membro"` está correto e não copia o erro.

---

## Veredito

**Aprovado.** Round 1 endereçou um furo de correção na regra central (capacidade vs un-cancel) e quatro lacunas de UI/contrato. Round 2 pegou o que a autocrítica não veria: o `phone.ts` compartilhado já existente e o path `utils/` inexistente (B1), mais a atribuição errada do padrão RawMessage a `almoco` (W1) e a tensão de heurística (W2) — todas correções de verificação, nenhuma exige novo ciclo de Architect. Spec implementação-ready.
