# Tasks: Catálogo central de pessoas

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências e paralelização em Architect.md.
> ⚠️ Overlap de arquivos com a spec `af-agendamentos-atendente` (#8b) — implementar em série, não em paralelo. Ver Riscos §1.

### Camada: Backend — pacote `pessoas` (types/service/handler)
- [x] Passo 1: `backend/internal/pessoas/types.go` — `Pessoa`, `CreatePessoaPayload`, `HTTPError`; const `Collection = "pessoas"` (exportada para o `atendimento` importar)
- [x] Passo 2: `backend/internal/pessoas/service.go` — `Service`/`NewService`; `requireAtendimento` (gate `roles.atendimento`, comentado como escopo-de-fatia); `foldName` (NFD+drop Mn+lower); `canonPhone` (soft, regex `e164Re`); `CreatePessoa` (batch mutação+audit `entityType="pessoa"`); `SearchByNome` (prefix range em `nameFold`, sort pt-BR em Go); `SearchByTelefone` (curto-circuita se não-canonizável; `Where(phoneKey,"==",canon)`); `CallerRoles`; `snapToPessoa`/`pessoaData`
- [x] Passo 3: `backend/internal/pessoas/handler.go` — `Handler`/`Router`; `InjectCallerRoles` (cópia); `GET /pessoas` (exatamente um de nome/telefone → senão 400); `POST /pessoas`
- [x] Passo 4: `backend/cmd/server/main.go` — instancia `pessoas.NewService`/`NewHandler` + `r.Mount("/pessoas", ...)` no grupo `authMW`

### Camada: Backend tests — `pessoas`
- [x] Passo 5: `backend/internal/pessoas/service_test.go` — sem emulator: gate 403 (`nil` client); `foldName` (á/ã/õ/é/ü/ç explícitos — Riscos §3); `canonPhone` (canonizável e não); validação de payload (nome vazio); `SearchByTelefone` com entrada não-canonizável curto-circuita **antes** de I/O (`nil` client, retorna `[]` sem panic)
- [x] Passo 6: `backend/internal/pessoas/pessoas_integration_test.go` — emulator: `CreatePessoa` grava doc + audit na mesma tx; `SearchByNome` casa prefixo com acento; `SearchByTelefone` casa por `phoneKey`; telefone não-canonizável armazena `phone` cru com `phoneKey=""` e não é encontrado por busca de telefone
- [x] Passo 7: `backend/internal/pessoas/handler_test.go` — httptest: GET sem params → 400; GET nome e telefone juntos → 400; POST cria (201)

### Camada: Backend — integração no `atendimento`
- [x] Passo 8: `atendimento/types.go` (`PessoaID` em `Agendamento` + `CreateAgendamentoPayload`) **e** `atendimento/service.go` (`CreateAgendamento` valida `pessoas/{id}` na tx → 400 se inexistente — o `tx.Get` deve vir **antes** de qualquer `tx.Create`: Firestore Go exige todas as leituras antes das escritas na transação; `snapToAgendamento`/`agendamentoData` incluem `pessoaId`) — ⚠️ arquivo compartilhado com #8b
- [x] Passo 9: `atendimento/agendamento_integration_test.go` — emulator: create com `pessoaId` válido vincula; `pessoaId` inexistente → 400
- [x] Passo 10: `atendimento/service_test.go` + `atendimento/handler_test.go` — `pessoaId` vazio = no-op; payload com `pessoaId` passa pelo handler

### Camada: Frontend — contrato + util
- [x] Passo 11: `frontend/src/lib/types.ts` (`Pessoa`; `pessoaId?` em `Agendamento`) + `frontend/src/lib/api.ts` (`CreatePessoaPayload` e `pessoaId?` em `CreateAgendamentoPayload` — payloads vivem em `api.ts`, não `types.ts`, ver `CreateAgendamentoPayload` em `api.ts:162`; `searchPessoasByNome`/`searchPessoasByTelefone`/`createPessoa`) — ⚠️ arquivo compartilhado com #8b
- [x] Passo 12: `frontend/src/lib/debounce.ts` — util de debounce genérico (+ debounce.test.ts: convenção do repo + gate de coverage src/lib)

### Camada: Frontend — componente
- [x] Passo 13: `frontend/src/lib/components/pessoas/PessoaPicker.svelte` — autocomplete nome (debounced) + telefone (via `guessE164` antes de buscar) + criar-nova; emite `{ pessoaId, name, phone }`; runes Svelte 5; alvo tocável 44px
- [x] Passo 14: `frontend/src/lib/components/pessoas/PessoaPicker.test.ts` — vitest: debounce dispara busca, sugestão renderiza, criar-nova, emissão do vínculo

### Camada: Frontend — integração nas telas
- [x] Passo 15: `frontend/src/routes/(app)/atendimento/agendamentos/+page.svelte` — `PessoaPicker` nos **dois forms de criação** (walk-in `walkinName` ~L322 **e** regular `novoName` ~L348); o form de **edição** NÃO recebe picker (sem PATCH de vínculo nesta fatia); preservar o contrato de prefill `?novo=1&nome=&telefone=&remarcarDe=` (~L56-64) e o prefill de remarcação (~L286-287) via props de valor inicial do picker (prefill = texto solto, `pessoaId` vazio — brownfield sem vínculo); `pessoaId` no submit — ⚠️ arquivo compartilhado com #8b
- [x] Passo 16: `frontend/src/routes/(app)/atendimento/recepcao/+page.svelte` — `PessoaPicker` no **form inline de walk-in** (`walkinName`/`walkinPhone`, ~L37-77/L132-136) — o "atalho de novo agendamento" (`gotoNovoPrefill`) é navegação por query-param, não form, e fica como está — ⚠️ arquivo compartilhado com #8b
- [x] Passo 16b: `frontend/e2e/atendimento.test.ts` — reconciliar o smoke da #8a com o novo mecanismo de entrada de nome: os fills `page.locator('input[type="text"]').first().fill(...)` (~L147, L191, L223) e o assert de prefill `toHaveValue` (~L238) apontam para os `TextField` que os Passos 15/16 substituem pelo `PessoaPicker`; atualizar locators/fluxo (digitar no picker → criar/sugerir) mantendo as asserções de persistência — cenário L-001/AD-023
- [x] Passo 17: `frontend/src/app.html` — ligatures `person_search` + `person_add` no subset Material Symbols

### Camada: Smoke e2e (Playwright)
- [x] Passo 18: `frontend/e2e/catalogo-pessoas.test.ts` — happy-path do Architect.md (criar nova → sugerir/reusar → busca por telefone; cleanup `pessoas`+`agendamentos` via Bearer owner)

### Camada: Docs / fechamento
- [x] **Passo 18b — Atualizar business rules + journeys.**
  - `docs/business-rules/atendimento-fraterno/agendamentos.md` — linha 91 (BR-AF-AGD-021) diz "sugerir pares `(nome, telefone)` via `GET /contatos/lookup?q=` ... Não existe entidade `Pessoa` dedicada nesta fase"; reescrever: o autocomplete é servido pelo catálogo `Pessoa` (`GET /pessoas?nome=|telefone=`), entidade dedicada existe a partir desta feature; fonte `PasseSessao` continua futura. Backlink para `specs/catalogo-pessoas`.
  - `docs/journeys-reservador-af.yaml` — ~7 referências a `/contatos/lookup` / "agrega Agendamento e PasseSessao" (linhas ~24, 60-63, 133-152, 426-428, 507): retarget para busca no catálogo `Pessoa` (sugestão por nome incremental; telefone canonizado antes de comparar). `journeys-recepcao-af.yaml` não referencia o lookup (verificado) — não tocar.
  - `docs/design.md` — linha 688 (D34: "GET /contatos/lookup ... Sem entidade `Pessoa` dedicada nesta fase") e linha 766 ("Registro central de Pessoa? Adiado"): anotar a inversão — a entidade `Pessoa` existe a partir de `catalogo-pessoas`; o autocomplete é servido pelo catálogo. Não reescrever o histórico da decisão; adicionar nota de supersede com backlink.
  - Validação: `grep -rn "contatos/lookup" docs/` retorna zero.
- [x] Passo 19: `specs/ROADMAP.md` (P1 concluída) + `specs/STATE.md` (AD nova: pacote/coleção `pessoas`, inversão de AGD-021, integração Agendamento) — ⚠️ arquivo compartilhado com #8b
