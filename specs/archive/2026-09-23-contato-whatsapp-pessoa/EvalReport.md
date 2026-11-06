# Eval Report: Contato de Pessoa e links de WhatsApp por username

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
> Rodado em 2026-09-23 sobre `develop` @ `2d31118` (implementação em `01a371a`).
> Desvio de processo: a skill manda spawnar um subagente avaliador (Passo 3). Nesta
> sessão isso não foi permitido pelo operador. A avaliação semântica foi feita pelo
> próprio agente da Fase 5, que também tinha contexto fresco (não participou da Fase 4).

## Sensores computacionais

Nenhuma stack estava de pé (8080/9099/5173/8081 livres). O `firebase emulators:exec`
foi bloqueado pelo sandbox do agente, então o emulador foi subido à mão
(`emulators:start --only firestore,auth`), usado e derrubado no fim pelo próprio avaliador.

| Check | Resultado |
|-------|-----------|
| Backend vet (go vet) | ✅ 0 erros |
| Backend tests **sob emulador** (`EVINHA_REQUIRE_EMULATOR=1 go test -p 1 -v -cover ./...`) | ✅ 1129 `--- PASS`, 0 FAIL, 0 SKIP |
| Integration tests (`TestIntegration_*` efetivamente `--- PASS`) | ✅ 337 `--- PASS`, nenhum SKIP |
| Backend coverage (pacotes tocados) | ✅ pessoas 87.0% · membros 89.7% · pessoasmerge 86.5% · atendimento 78.7% · almoco 84.0% · admin 80.2% · importacao 79.3% |
| Frontend lint | ✅ 0 erros |
| Frontend svelte-check | ✅ 0 erros, 0 warnings (638 arquivos) |
| Frontend build | ✅ limpo |
| Frontend tests (vitest) | ✅ 639/639 |
| E2E Playwright (suíte inteira, emulador limpo) | ✅ 152/152, incluindo os 15 de `contato-whatsapp.test.ts` (smoke de submit: reserva com `@maria.silva` → `href` `wa.me/maria.silva`; busca `Maria.Silva`; asserção negativa do telefone de filiação) |
| Firestore rules/indexes | ✅ não tocados no diff; rules carregaram no emulador |

Observação sobre o E2E: a primeira rodada, no mesmo emulador em que a suíte Go acabara
de rodar, deu 150/152. As duas falhas estavam em `atendimento.test.ts:146` e `:199`
(`"Ninguém marcado para hoje"` não aparece porque ficou uma prescrição de passe órfã
deixada pelos testes Go). Depois de limpar o emulador, a suíte deu 152/152. As falhas
vieram do estado compartilhado do emulador entre as duas suítes, não desta feature.
Ver F7.

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ⚠️ | Todos os arquivos do Architect existem e implementam o descrito. `contato.go`, `DerivarChavesContato`, `SearchByContato`, `?contato=`, `usernameKey`, `Membro.Telefone`, `TelefoneMembro` em merge e `VincularLogin`, e D6 do importador estão presentes. Faltam os rótulos do Passo 22b (F1). |
| COMPORTAMENTO | ✅ | Os cinco destinos do roteamento estão em Go e TS na mesma ordem. `@` vira WhatsApp e Instagram exige `ig:`. Caixa e Reservas passaram a usar `contactLink`. Busca por username funciona com ou sem `@` e em qualquer caixa. O curto-circuito sem query está preservado. O telefone de Membros fica sob o mesmo `if` do `endereco` em `toView` e `membroResumoFromMembro`, sem fallback. |
| EDGE CASES | ✅ | Vetores Go/TS cobrem `@` sozinho, `ig:` sozinho, 30/31 caracteres, maiúscula/espaço como `livre` e a ordem `ig:maria`. A limpeza zera as duas chaves (round-trip integration). O voluntário cria com telefone e não o recebe de volta (integration + e2e). A consolidação de merge cobre o telefone dos dois lados. |
| TESTS | ✅ | Unit sem emulador (classificação, curto-circuito com client `nil`, `toView`), integration para I/O real, cobertura acima de 70% em todo pacote tocado. `CanonPhone` pós-quick-fix tem vetores para +1, +55, exceção canadense e caso degenerado. |
| PADRÕES | ✅ | Camadas handler/service/types mantidas. Nenhuma escrita nova: os campos entram nos batches e transactions existentes (AD-002). PATCH de três estados via `json.RawMessage` (AD-003). Permissão antes de I/O inalterada. |
| SEGURANÇA | ✅ | Nenhuma rota nova e nenhum gate afrouxado. `telefone` ausente (não vazio) para quem não é `secretario` em list, get, create, renovação, update e preview de merge. |
| CONFIG | ✅ | Nenhuma env var, secret ou CORS novo. `.env.example` e workflows intocados. |
| NO EXTRAS | ⚠️ | O quick fix `CanonPhone` (inferência de país) está fora do Architect D2. Foi decidido pela Liz e está registrado em STATE.md (Quick Tasks), no comentário do código e em nota no Architect.md:67. Ficaram comentários e docs velhos (F2, F3). O commit `01a371a` também leva um trecho de `importacao_integration_test.go` de outra spec (declarado na mensagem de commit; F6). |
| E2E | ✅ | O smoke exercita o submit (reserva criada → link persistido e renderizado), usa `clearNonFixturePessoas` e roles semeados corretos. A asserção negativa de privacidade usa um valor distinto do contato (L-006). |

## Findings

**F1 (CONTRATO, ⚠️): rótulos do Almoço ainda dizem "telefone", apesar de o Passo 22b constar como `[x]`.**
O Passo 22b (e o Architect, "PessoaPicker — props e callers", R1-W1) lista estes callers
como rótulos que hoje dizem telefone e precisam mudar. Eles só receberam o rename da prop:
- `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/novo/+page.svelte:121` → `contactLabel="Contato (telefone)"`
- `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/dividir/+page.svelte:358` e `:487` → `contactLabel="Contato (telefone)"`
- `frontend/src/routes/(app)/almoco/caixa/+page.svelte:1270` → `contactLabel="Contato (telefone, opcional)"`

O critério de "done" do 22b (grep de `instagram` e de `inputmode="tel"`) não pega esses
casos, por isso passou. O efeito é real: a tela de nova reserva é justamente o fluxo 1
do smoke, onde o username é digitado, e o rótulo continua pedindo telefone.

**F2 (NO EXTRAS / consistência, ⚠️): comentário em `contato.ts` contradiz o quick fix.**
`frontend/src/lib/contato.ts:72-75` diz *"guessE164 infere país; CanonPhone em Go exige
"+" explícito — divergência deliberada"*. Desde o quick fix isso é falso: as duas
funções inferem país com a mesma heurística e a mesma lista de exceções canadenses. O
Quick Task do STATE.md lista `contato.go (comentário)` entre os arquivos tocados, mas
este espelho em TS ficou de fora. `contato_test.go:10-12` já foi atualizado.

**F3 (NO EXTRAS / consistência, ⚠️): a nota do Architect.md cobre só parte do texto que ficou velho.**
A nota do quick fix existe (`Architect.md:67`), é clara e aponta o STATE.md. Diz que *"o
parágrafo abaixo descreve o estado anterior"*, o que cobre a linha 69. A linha 85
(*"`4165551234` … Go deriva `phoneKey=""` (não canoniza, comportamento atual
preservado)"*) está depois da tabela, é outro parágrafo e também ficou falsa. Um leitor
atento deduz isso, mas a nota não o diz.

**F4 (registro, ⚠️): `status.json` e `tasks.md` se contradizem sobre o Passo 31c.**
- `status.json` `pending_owner_decisions[1]` ainda diz que o 31c está *"bloqueado por falta de credencial/acesso; ver blocked_steps acima"*, mas `blocked_steps` está vazio e o 31c aparece em `completed_steps`.
- `status.json` `notes` diz *"36/37 passos … Passo 31c bloqueado por ambiente (ver blocked_steps)"* e, no mesmo campo, *"Passo 31c concluído em 2026-09-23"*.
- `status.json` `notes` (resultado do 31c) diz *"117 telefone sem + (sem phoneKey — CanonPhone exige +, comportamento pré-existente)"*, o que o quick fix tornou falso.
- `tasks.md:77` marca `[x]` com o resultado (5 de 152), mas `tasks.md:78` mantém o parágrafo *"Motivo do bloqueio"* dizendo que o número *"fica pendente da dona"*.

O resultado em si confere: 5 `@` + 0 `ig:` + 21 `+` + 117 sem `+` + 9 livre = 152. A
decisão de varredura manual está registrada.

**F5 (pendência humana, não é gap do código): validação empírica de `wa.me/<username>`.**
> **RESOLVIDO em 2026-10-07 — verificado pela dona (Liz), testando no celular: o link `wa.me/<username>` abre a conversa no WhatsApp.** Texto abaixo é o registro original de 2026-09-23.

Continua em aberto (`tasks.md:95`, `status.json` `pending_owner_decisions[0]`). O Analyst
(`:215`, `:279`) e o Architect (`:470`) pediam que fosse feita *antes de a Fase 4
fechar*, e ela é o único gatilho que manda a feature para Complex. Não bloqueia este
veredito, mas precisa estar feita antes do release.

**F6 (histórico, observação): `01a371a` depende de `2d31118`.**
A mensagem de commit declara que `01a371a` leva o trecho de `importacao_integration_test.go`
da spec `importador-fonte-google-sheets` (fixture da aba Setembro com A1 serial), que
depende do `almoco.go` do commit seguinte. Em `01a371a` isolado, `go vet
./internal/importacao/` passa (compila). Não foi verificado se o teste de integração
correspondente falha nesse commit isolado. Na ponta de `develop` está tudo verde. Fora
isso, nenhum rastro do incidente lefthook/index temporário: nenhum marcador de
conflito, `.orig`/`.rej` ou arquivo estranho no diff.

**F7 (observação, fora do escopo da feature): E2E sensível a resíduo da suíte Go no mesmo emulador.**
Rodar `go test` e em seguida o Playwright no mesmo emulador sem limpar gera 2 falhas em
`atendimento.test.ts` (prescrição de passe órfã do dia). O `just e2e-ci` usa um emulador
novo e não tem esse problema. Fica registrado para quem reusar uma stack viva depois de
rodar a suíte Go.

**Risco aceito, registrado:** o quick fix herda o caso degenerado de `guessE164`: 11
dígitos começando com `1` (NANP digitado sem `+`) viram `+55…`. A chave fica errada, mas
é igual no front e no back, então a busca casa. Isso também muda a Regra 1 de identidade
do importador (mesmo número com e sem `+` vira a mesma Pessoa). Ambos estão documentados
em `pessoas/service.go:177-185` e no Quick Task do STATE.md.

## Veredito

- [ ] **PASS**: todos os critérios ✅, pronto para arquivar
- [x] **PARTIAL PASS**: apenas ⚠️, arquivar com gaps anotados
- [ ] **FAIL**: um ou mais ❌, itens específicos devem voltar pro Coder

Sem blockers. F1 é o único gap de produto (rótulo de UI). F2 a F4 são coerência de
comentários e registros. F5 é o passo humano pendente antes do release.

## Veredito atualizado (2026-10-07)

F5 fechado: a dona confirmou em 2026-10-07, no celular, que `wa.me/<username>` abre a
conversa no WhatsApp (a única premissa externa da feature, gatilho de Complex). Com isso
**F1–F5 estão todos fechados** (F1–F4 no follow-up de 2026-09-23; F5 em 2026-10-07).
F6/F7 seguem apenas como observações, sem ação. O veredito original **PARTIAL PASS**
(2026-09-23) fica preservado acima como histórico; o estado atual é: sem gaps abertos,
spec arquivada em 2026-10-07 (pasta datada pelo fechamento da Fase 5, 2026-09-23).

## Follow-up (2026-09-23, rodada pós-avaliação)

F1, F2, F3 e F4 foram corrigidos nesta rodada de follow-up, direto em `develop`:

- **F1** — os 4 rótulos ainda presos ao texto antigo (`novo/+page.svelte:121`,
  `dividir/+page.svelte:358,487`, `caixa/+page.svelte:1270`) passaram a usar o mesmo
  texto que os callers já corrigidos (`"Telefone ou usuário do WhatsApp"`; a variante
  do Caixa mantém o sufixo `(opcional)`, já que o campo lá é opcional).
- **F2** — o comentário de `frontend/src/lib/contato.ts:69-77` foi reescrito: não fala
  mais em "CanonPhone exige `+` explícito — divergência deliberada"; agora registra que
  as duas canonizações convergiram no quick fix de 2026-09-23 (CanonPhone passou a
  inferir `+1`/`+55`, igual `guessE164`).
- **F3** — a nota de `Architect.md` (linha 67) foi estendida para cobrir também o
  exemplo antigo da linha 85 (`4165551234` → `phoneKey=""`), e esse exemplo foi
  corrigido para o valor real pós-quick-fix (`phoneKey="+14165551234"`).
- **F4** — `status.json`: removida a entrada de `pending_owner_decisions` que apontava
  31c como bloqueado; `notes` reescrito para não afirmar mais "31c bloqueado" nem
  "CanonPhone exige +" (o trecho da contagem por telefone agora explica que a medição é
  anterior ao quick fix). `tasks.md:78` — removido o parágrafo "Motivo do bloqueio",
  que não fazia mais sentido com o Passo 31c já concluído.

**F5** (validação empírica de `wa.me/<username>` num celular de verdade) continuava
pendente nesta rodada (fechado depois, em 2026-10-07 — ver "Veredito atualizado") — é passo humano, fora do escopo deste follow-up, não mexido.

Veredito não muda de **PARTIAL PASS** para **PASS** nesta rodada porque F5 (a única
pendência que resta) é deliberadamente humana e fora do escopo de qualquer follow-up de
agente; a spec segue não-arquivada até a Liz decidir isso separadamente.
