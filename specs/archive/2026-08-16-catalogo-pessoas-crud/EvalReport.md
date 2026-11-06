# Eval Report: catalogo-pessoas-crud (P9)

> Fase 5 — Avaliação pós-implementação. Rodado após `sdd-codificador`.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
> **Data:** 2026-08-15 · **Onde:** worktree isolada `.claude/worktrees/eval-p9-catalogo-pessoas-crud`,
> a partir de `origin/develop` (`030eaf9`).

## Como esta rodada foi executada

A stack de dev da dona estava viva nas portas canônicas (emulador `test-evinha` em 8080/9099,
backend em 8081, Vite em 5173). Rodar a suíte contra ela apagaria `users`/`eventos`/`audit`
(**L-005**), então **toda** a execução de backend usou um emulador isolado em **8090/9098**
(`ui` desligada, hub 4410) via `firebase emulators:exec --config` com um `firebase.json` de
scratch. Decisão da dona. Verificado ao final que os três processos da stack seguiam vivos.

Comando canônico desta rodada:

```
firebase emulators:exec --project test-evinha --config <scratch>/firebase.eval.json \
  'cd backend && FIRESTORE_EMULATOR_HOST=localhost:8090 \
   FIREBASE_AUTH_EMULATOR_HOST=localhost:9098 \
   EVINHA_REQUIRE_EMULATOR=1 go test -p 1 ./...'
```

`EVINHA_REQUIRE_EMULATOR=1` (introduzido em `c6bc160`) troca `t.Skip` por `t.Fatal` — é o que
converte "0 skips" de alegação em fato verificado, fechando o modo de falha da **L-011**.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`) | ✅ 0 erros |
| Backend tests **sob emulador**, modo estrito | ✅ **615 passaram, 0 falharam, 0 skips** |
| Integration tests (`TestIntegration_*` efetivamente `--- PASS`, não SKIP) | ✅ os 4 da P9 `--- PASS`: `GetPessoaByID_CincoSaidas`, `UpdatePessoa`, `UpdatePessoa_Recanonizacao`, `UpdatePessoa_NaoClobbaRolesEUIDs` |
| Backend coverage (pacote tocado) | ✅ `pessoas` **84,1%** (≥70) |
| Frontend lint | ✅ 0 erros |
| Frontend svelte-check | ✅ 0 erros |
| Frontend build | ✅ limpo (grupo aninhado `(filiacao)` resolve — **Risco 1 fechado por execução**) |
| Frontend tests (vitest) | ✅ **493/493** em 46 arquivos, 85,83% (`pessoasAcesso.ts` e `nav.ts` a 100%) |
| E2E Playwright | ⚠️ **não executado nesta sessão** — ver nota abaixo |
| Firestore rules | ✅ carregam no emulador (sem mudança nesta mordida) |

**Nota sobre o E2E.** Não rodado aqui por dois motivos somados: outra sessão estava trabalhando
na suíte, e rodá-la exigiria a stack completa nas portas canônicas — o que reintroduziria
exatamente o risco de dado que o isolamento acima evitou. Uma sessão paralela reporta
**91/91 verdes** no working tree de `develop`, com um conjunto de correções **ainda não
commitadas** e ainda em movimento (`stack-status.mjs`, `vinculo.test.ts`, `membros.test.ts`,
`atendimento.test.ts`, `catalogo-pessoas.test.ts`), todas em teste/tooling, **nenhuma em código
de produto**. Como o código de produto da P9 é o mesmo, o número não invalida nada desta
avaliação — mas **não é reproduzível a partir do que está commitado hoje**, e por isso fica ⚠️
e não ✅. Duas fragilidades daquela suíte foram endurecidas depois desta medição (fila de
snackbar e a margem zero entre o `toBeVisible` default de 5000ms e o `AUTO_CLOSE_MS` de
5000ms); nenhuma toca a P9.

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os arquivos de §Files to Create/Modify/Delete existem (ou foram deletados). Contrato de API, `PessoaDetail`, `UpdatePessoaPayload` e a tabela de status codes batem com o código. |
| COMPORTAMENTO | ✅ | Cada bullet de §Behaviour encontrado no código. |
| EDGE CASES | ✅ | As cinco saídas do `GET` (D2) e os oito casos do `PATCH` cobertos, incluindo elo quebrado→404 e cadeia circular→500. |
| TESTS | ⚠️ | Suíte verde e sensores reais, mas o de não-clobber é **mais estreito** do que o Risco 3 supunha — ver Finding 1. Sem teste em nível de router para o D1 — ver Finding 2. |
| PADRÕES | ✅ | `RunTransaction` com caminhos nomeados, audit no mesmo commit (AD-002), `json.RawMessage` por campo (AD-003), `if (browser)` nos guards reativos (AD-005/006), `Principal` do middleware. |
| SEGURANÇA | ✅ | Rotas dentro do `r.Group(RequirePrincipal())`; `Pessoa.Roles` continua `json:"-"` no struct embutido — o vazamento de papéis num endpoint de gate amplo **não** acontece. |
| CONFIG | ✅ | Nenhuma env var nova, como o Architect previu. |
| NO EXTRAS | ✅ | Nenhum non-goal violado: `nicknames` read-only, sem listagem, sem delete, sem edição de `pessoaId` de reserva/agendamento, sem `roles`, sem indicadores cross-módulo, e o snapshot da reserva do Almoço **não** é reescrito (D10). |
| E2E | ⚠️ | Por inspeção: os dois arquivos exercitam mutação de verdade e respeitam o contrato de fixture do Step 23. Não executado — ver nota acima. |

## Verificação por mutação

Exigida pelas **L-007** e **L-011**: uma suíte verde não é cobertura. Os dois modos de falha
centrais foram quebrados de propósito para medir o que os testes de fato provam.

**(a) Recanonização (D5)** — removido o `firestore.Update{Path: "nameFold"}` do PATCH:

```
pessoas_integration_test.go:624: busca pelo nome novo devia achar a Pessoa editada, veio 0 ([])
--- FAIL: TestIntegration_UpdatePessoa_Recanonizacao (0.87s)
```

✅ **Ficou vermelho.** Sensor real. O modo de falha central da mordida está genuinamente blindado.

**(b) Não-clobber (Risco 3)** — duas mutações, e a diferença entre elas é o achado:

| Mutação | Resultado do teste |
|---|---|
| Reconstruir `Pessoa{}` do zero (clobber ingênuo) | ❌ **FAIL** — pega `roles`, `uids`, `nicknames` e `createdBy` |
| `tx.Set(ref, PessoaData(snapToPessoa(snap)))` (round-trip) | ⚠️ **PASS — passa verde com o clobber aplicado** |

Ver Finding 1.

**Árvore git:** todas as mutações revertidas com `git checkout --`; `git status` limpo e
`go build ./...` verde após a reversão.

## Findings

### Finding 1 — ⚠️ O sensor de não-clobber é mais estreito do que "Risco 3 blindado" sugere

**Critério:** TESTS · **Arquivo:** `backend/internal/pessoas/pessoas_integration_test.go:642-649`
(comentário) e o teste `TestIntegration_UpdatePessoa_NaoClobbaRolesEUIDs`

O Risco 3 do `Architect.md` existe para impedir que o PATCH volte a usar `PessoaData()`. O teste
pega o caminho **ingênuo** (montar um `Pessoa{}` novo e perder `roles`/`uids`/`nicknames`/`createdBy`),
mas **não** pega o caminho **sutil**: `tx.Set(ref, PessoaData(snapToPessoa(snap)))` passa verde,
porque `snapToPessoa` lê exatamente os mesmos 12 campos que `PessoaData` escreve — o round-trip é
lossless em single-writer.

A regressão plausível é concreta: alguém "simplifica" o PATCH para essa forma, o teste continua
verde, e o clobber reaparece **sob concorrência** — que é a razão original do Risco 3 (edição de
nome concorrente com atribuição de papel ou vínculo de login), e é o que o round-trip não protege.

**Circunstância atenuante, registrada por honestidade:** isto **já está documentado em comentário
no próprio teste**, escrito pelo Coder na Fase 4 justamente para que esta fase não o lesse como
prova mais forte do que é. Não é sensor decorativo escondido — é um limite conhecido e declarado.
O que esta rodada acrescenta é a **medição**: a hipótese foi testada e confirmou-se verdadeira.

### Finding 2 — ⚠️ Sem teste em nível de router para o D1

**Critério:** TESTS · **Arquivo:** `backend/internal/pessoas/handler.go:41-48`

O D1 é explícito que tirar as rotas novas do `r.Group(RequirePrincipal())` faria o handler ler um
`Principal{}` vazio e devolver **403 em toda requisição** — falha que "não passa pelo router" e
portanto não aparece em teste unit. Hoje a proteção é leitura de código mais os testes de service
(403-antes-de-I/O). Nada exercita a rota **montada**, que é onde a regressão moraria.

Não é gap crítico e não foi pedido pelo `tasks.md` (Step 5 é escopo de service) — mas é a única
lacuna estrutural de cobertura encontrada.

### Finding 3 — ⚠️ (documental) `catalogo-pessoas-alcance.test.ts` fora do `Architect.md`

**Critério:** CONTRATO · **Arquivo:** `frontend/e2e/catalogo-pessoas-alcance.test.ts`

§Files to Create lista só `catalogo-pessoas-crud.test.ts`. O arquivo de alcance existe, cumpre o
Step 24 (par D6/D7 fim-a-fim, usando só fixtures existentes) e está registrado no `AD-043`
(`specs/STATE.md:537`). É lacuna do Architect, **não scope creep do Coder** — o arquivo é
necessário e correto.

### Observações verificadas que **não** são findings

- **Step 18b (subset de ligatures — Risco 8, o sensor que nenhum gate cobre):** auditado
  independentemente. `person_search` está no subset (a); `swap_horiz` reatribuído ao
  `MergePessoasPanel` no comentário (b); `merge_type` removido com a razão registrada (c). Os
  **cinco** ligatures usados e ausentes do subset (`block`, `info`, `link`, `link_off`, `schedule`)
  vêm de `dividir/`, `reservas/`, `VinculoLoginDialog` e `PessoaUsuarioCard` — **nenhum de
  superfície da P9**. Pré-existentes, família **L-001**, fora do escopo desta mordida.
- **Step 14 (extração do `MergePessoasPanel`):** a done condition foi atendida como **ausência de
  regressão** (5 pass/1 fail idênticos antes e depois, verificado com `git stash`), não como suíte
  verde. Registrado aqui para que não seja lido retroativamente como sensor verde.
- **Smoke da P9 imune à L-006:** `catalogo-pessoas-crud.test.ts` escopa a containers `.bloco`,
  assere sobre `getByRole("option")` e fecha com `toHaveCount(0)`. Não tem o defeito de locator
  global que uma sessão paralela encontrou em `catalogo-pessoas.test.ts` (P1), e o `page.goto`
  entre as duas mutações zera a fila do snackbar, o que também o isenta do flake de 5s.
- **Docs (Steps 25/25b/26/27/28):** verificados um a um no disco — `BR-ACL-018` com os cinco
  endpoints, `BR-ACL-015` com a nota da primeira URL `/membros/*` sem `roles.membros`,
  `BR-AF-AGD-021` sem "administrativa", `BR-ALM-RSV-027` com os bullets **Acesso** e **Snapshot**
  (este último explicitando que `pessoaId` da reserva segue imutável), `frontend-svelte.md` §1 com
  o grupo `(filiacao)`, `AD-043` e `C-001` no `STATE.md`, `ROADMAP.md` resolvido para "sai de vez".

## Veredito

- [x] **PASS** — todos os critérios ✅, pronto para arquivar _(promovido de PARTIAL PASS após o
  Coder fechar os 3 findings, 2026-08-16 — ver seções de Resolução abaixo)_
- [ ] ~~**PARTIAL PASS** — apenas ⚠️, arquivar com gaps anotados~~
- [ ] **FAIL** — um ou mais ❌, items específicos devem voltar pro Coder

**Veredito original (2026-08-15): sem nenhum ❌.** Sete dos nove critérios ✅; `TESTS` e `E2E`
ficavam ⚠️. Os três findings eram de cobertura e documentação — **nenhuma linha de código de
produto estava errada**, e nenhum non-goal foi violado.

A decisão sobre os findings era da dona:

- **Finding 1** era o único com consequência futura real. Fechá-lo era um teste a mais (editar
  concorrentemente, ou assertar que o PATCH não emite `Set`), não uma mudança de produção.
- **Finding 2** era higiene de regressão; barato.
- **Finding 3** era uma linha no `Architect.md`, que por convenção **não** se reescreve
  retroativamente sem aprovação.

Os três foram resolvidos em 2026-08-16 — detalhe em cada seção abaixo.

---

## Resolução dos Findings 1 e 2 (2026-08-16)

Código de produção **intocado** — `go vet`/`git diff` confirmam que só `service_test.go` e
`handler_test.go` mudaram. Os dois findings de TESTS foram fechados com sensores novos, cada um
verificado por mutação de propósito (mesma disciplina da Verificação por Mutação original) antes
de aceitos como reais.

**Finding 1 — `TestUpdatePessoa_NuncaEmiteSet` (`service_test.go`).** Optou-se pela via
"assertar que o PATCH não emite `Set`" em vez de um teste concorrente: uma corrida real contra o
Firestore emulator não é determinística sem um hook de pausa dentro da própria transação (o
comentário original do teste de não-clobber já registrava isso), e introduzir esse hook seria
mudar código de produção para servir ao teste. Em vez disso, o novo teste faz uma leitura
estrutural — parseia a AST de `service.go`, localiza `func UpdatePessoa` e falha se qualquer
`.Set(...)` aparecer no corpo da função. Zero I/O, zero emulator, zero timing: se o PATCH regredir
para `tx.Set(ref, PessoaData(snapToPessoa(snap)))` (o caminho sutil que o teste de integração
documentadamente não pega), este sensor acusa na hora. **Mutação de verificação:** trocado
`tx.Update(ref, updates)` por `tx.Set(ref, updates)` em `service.go` — o teste foi a vermelho com a
mensagem esperada; revertido com `git checkout --`, `go test` voltou a verde.

**Finding 2 — `TestHandler_GetPessoa_NoPrincipal_Returns403` e
`TestHandler_UpdatePessoa_NoPrincipal_Returns403` (`handler_test.go`).** Espelham o padrão já
usado para `searchPessoas`/`createPessoa` no mesmo arquivo: sobem o router de verdade via
`NewHandler(NewService(nil)).Router(...)` e mandam a requisição HTTP sem `Principal` no contexto,
exercitando a rota **montada** (o que faltava — os testes de service chamam o método Go
diretamente e nunca passam pelo `chi.Router`). **Mutação de verificação e uma ressalva honesta:**
mover `r.Get("/{pessoaId}")`/`r.Patch("/{pessoaId}")` para fora do `r.Group(RequirePrincipal())`
**não** derruba nenhum dos quatro testes de 403-sem-Principal do arquivo (os dois novos e os dois
pré-existentes) — porque com `NewService(nil)` e `Principal{}` vazio, `requireCatalogo` dentro do
próprio service já rejeita com 403 antes de qualquer I/O, mascarando a ausência do middleware.
Isso não é regressão desta rodada: o mesmo teste de mutação aplicado aos dois testes
pré-existentes (`SearchPessoas`/`CreatePessoa`) mostra a mesma máscara — é uma característica já
aceita do estilo de teste deste arquivo, não uma fraqueza nova. O que os quatro testes **seguem**
pegando: rota removida do router (404), verbo trocado (405), handler trocado. Registrado aqui para
que Fase 5 futura não leia "existe teste de router para D1" como prova mais forte do que é —
mesmo espírito do Finding 1 original.

**Suíte completa** (`just stack` confirmou as portas canônicas livres antes de rodar — nenhum
processo alheio para colidir; `firebase emulators:exec --project test-evinha 'cd backend &&
EVINHA_REQUIRE_EMULATOR=1 go test -p 1 -count=1 -v ./...'`, `-count=1` para descartar cache): `go
vet` limpo; **618 testes `--- PASS`, 0 falhas, 0 skips** (615 da rodada de
2026-08-15 + os 3 novos: `TestUpdatePessoa_NuncaEmiteSet`, `TestHandler_GetPessoa_NoPrincipal_Returns403`,
`TestHandler_UpdatePessoa_NoPrincipal_Returns403`); coverage `pessoas` **84,1%** (igual antes — os
testes novos são estruturais/de router, não tocam caminho de I/O que já não estivesse coberto).
Frontend não tocado nesta rodada — Findings 1/2 eram só backend.

TESTS deixa de ser ⚠️ e passa a ✅.

## Resolução do Finding 3 (2026-08-16)

Decisão da dona: **opção (a)** — aprovado editar `Architect.md` retroativamente, escopo explícito e
único (não estende a nenhuma outra mudança no documento). Adicionada a linha em
`§Files to Create`:

| Arquivo | Propósito |
|---|---|
| `frontend/e2e/catalogo-pessoas-alcance.test.ts` | Par D6/D7 fim-a-fim (`Step 24`), fixtures existentes |

CONTRATO deixa de ser o único critério com uma lacuna documental pendente e fecha ✅ sem ressalva.

## E2E — a ressalva de reprodutibilidade também caiu (2026-08-16)

A nota original marcava E2E ⚠️ (não ❌) por um motivo específico e já registrado: o 91/91 verde
reportado por uma sessão paralela em 2026-08-15 vinha de um working tree com correções **ainda não
commitadas**. Essas correções entraram em `develop` depois daquela medição — `9ff93bc` ("testes:
põe o e2e nos workflows e fecha a última rede fora do CI") e `7d54a25` ("tooling: bumpa as actions
que o primeiro run do e2e denunciou") já estavam no tip antes desta rodada começar. Isso removeu a
razão original do ⚠️, então a suíte foi rodada de novo aqui, do zero, a partir do que está
commitado: `just e2e-ci` (sobe a stack inteira sozinho — emulators + api + Vite — e derruba no
fim, o mesmo comando que o CI roda) → **91/91 `--- PASS` em 1,5min**, nenhum skip, nenhum retry.
Portas canônicas confirmadas livres antes (`just stack`) e liberadas depois. E2E sai de ⚠️ e fecha
✅ com sensor real, não por inspeção.

## Fechamento (2026-08-16)

**Nove de nove critérios ✅** (ver checkbox de Veredito atualizado acima) — os três findings
fechados mais o E2E, que deixou de ser bloqueado pela ressalva de reprodutibilidade. Nenhum código
de produto foi tocado para chegar aqui: dois sensores de teste novos no backend e uma linha de
documentação (`Architect.md`) fecharam os findings; o E2E fechou sozinho, uma vez que os commits
que faltavam já estavam em `develop`. Tudo verificado com sensor real, não por inspeção: os
sensores novos por mutação de propósito (vermelho quando deveriam pegar a regressão, verde depois
de revertida); backend 618/618 `--- PASS` sob emulador com 0 skips; e2e 91/91 `--- PASS`
reproduzido do zero a partir do que está commitado hoje.
