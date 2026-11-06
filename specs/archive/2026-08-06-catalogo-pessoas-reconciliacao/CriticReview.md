# Critic Review: Reconciliação do catálogo de pessoas (P6)

> Fase 3 — stress-test do plano. Aprovado antes de a implementação começar.
> Duas rodadas. Round 1 = auto-crítica (mesma janela de contexto que escreveu o spec).
> Round 2 = passe adversarial de olhos frescos, por um agente independente sem contexto prévio.
> Data: 2026-08-04.

## Round 2 (olhos frescos) — findings

Um segundo passe adversarial com janela de contexto limpa achou **3 blockers, 5 warnings e 5 notes**
que a auto-crítica não viu. Todos aplicados. O padrão dos três blockers é o mesmo e é revelador: a
Round 1 pegou **um** arquivo de teste que quebra na compilação e parou ali, sem perguntar "e os
outros?". A Round 2 varreu a árvore e achou mais três — dois deles no frontend, onde a quebra não é
de tipo, é de *import*, e derruba o arquivo inteiro antes da primeira asserção.

Nenhum finding exigiu redesign. Todos são erros de verificação — o que a literatura desta skill
prevê para a Round 2 e a razão de ela existir.

### Round 2 Blockers (aplicados)

| ID | Finding | Onde foi consertado |
|----|---------|---------------------|
| R2-B1 | `reconcile_integration_test.go:151,221` chamam `reconcileSweep` destrinchando **3** valores e comparando `residuo != 0`. O Step 9 muda a assinatura para `(Referencias, Referencias)` — o pacote `pessoasmerge` não compila. Steps 17-19 só *acrescentam* testes ao arquivo; ninguém era dono da migração. Idêntico ao R1-B3, um arquivo adiante | tasks.md Step 9 (migração explícita dos dois call sites); Architect.md §Files to Modify (tabela dos 4 arquivos que quebram) |
| R2-B2 | `sessao.test.ts:48` usa `vi.mock("$lib/stores/pessoaDoc", () => ({ pessoaDocStore }))` — factory que **substitui** o módulo. Depois do Step 29, o `pessoaDocFalhaStore.subscribe(...)` de module init de `sessao.ts` roda sobre `undefined` e **todos** os testes do arquivo morrem no import, não numa asserção | tasks.md Step 34 (estender a factory antes de qualquer asserção nova); Architect.md §Files to Modify |
| R2-B3 | O Step 28 faz `pessoaDoc.ts` importar `$lib/api`, que puxa `$app/navigation` e `$lib/stores/auth` → `$lib/firebase` com `onAuthStateChanged` em module scope. `pessoaDoc.test.ts:27-40` mocka só `firebase/firestore`, `$lib/firebase` e `$lib/stores/userDoc` — quebra no import | tasks.md Step 33 (`vi.mock("$lib/api")` como primeira coisa do step); Architect.md §Files to Modify + nota sobre o `goto("/login")` de `apiFetch` em 401 dentro da escada |

### Round 2 Warnings (aplicados)

| ID | Finding | Onde foi consertado |
|----|---------|---------------------|
| R2-W1 | **BR-AUTH-011** (`docs/business-rules/auth.md:45`) documenta textualmente o contrato que o D10 destrói: "o listener de `pessoas/{pessoaId}` não desloga em erro de permissão — re-resolve a partir do `userDoc` em vez disso". O Step 38 só previa mexer na BR-AUTH-012. Deixar a 011 intacta é publicar a regra contrária à implementação. O ROADMAP também lista **AUTH-010** entre as BRs da P6, e a tela terminal é irmã da tela de espera que a 010 define | tasks.md Step 38 (BR-AUTH-011 reescrita + nota na 010); Architect.md §Files to Modify |
| R2-W2 | O Step 37 mesclaria a Pessoa de um fixture user compartilhado. `e2e/global-setup.ts:166-183` semeia cada entrada de `USERS` uma vez por run e `clearPessoasPreservandoFixtures` as poupa de propósito (conserto da L-009) — a Pessoa vira tombstone e o `pessoaId` fica re-apontado pelo resto do run, com `workers: 1` e sem re-seed. Envenena todos os testes seguintes | tasks.md Step 37 (usar papel descartável ou re-semear em `afterAll`) |
| R2-W3 | "Erro não vira silêncio" (Analyst §Edge cases) e "falha alta e legível" (D8) não tinham step. `reconcileSweep` engole o erro da rodada num `break` mudo (`service.go:507`); a única superfície é um resíduo indistinguível de não-convergência normal | tasks.md Step 9 (log antes do `break`) |
| R2-W4 | O mecanismo declarado no Step 25 estava errado: a contagem de último admin (`vinculo_service.go:139-160`) consulta `pessoas` por `roles.gestao=="admin"` + `len(uids)>0` + `mergedInto==""` e **nunca** lê `users/{uid}.pessoaId`. Só o conserto do **vínculo** (D3.2) muda a contagem; o do ponteiro (D3.1) não. Como estava, o teste passaria pelo motivo errado e não pegaria regressão do D3.2 | tasks.md Step 25 (cenário montado para que só a união de `uids` possa fazê-lo passar) |
| R2-W5 | `refreshPessoaDoc()` chama `getDoc` sem `try` (`pessoaDoc.ts:111`). O D12 manda os dois refreshes rodarem mesmo quando a re-resolução falha — que é justamente o caso 409, em que o ponteiro **continua** obsoleto: a rule nega e a promise rejeita, estourando `handleRefresh`. A página de espera também não importa `snackbarStore` hoje | tasks.md Step 31 (guarda no `refreshPessoaDoc` + import do snackbar) |

### Round 2 Notes (aplicadas)

| ID | Finding | Onde |
|----|---------|------|
| R2-N1 | `routes/(print)/+layout.svelte:32` ramifica só em `"carregando"` e cai no `{:else}` para qualquer outro estado — sob `irrecuperavel` imprimiria conteúdo com `roles: {}`. Não estava em Files to Modify | tasks.md Step 30; Architect.md §Files to Modify |
| R2-N2 | O Analyst §Excluído ("nenhuma regra de autorização muda") parece contradizer o Delta §MODIFIED linha 19 e o D2, que **mudam** o resultado da autorização para um login pousado em tombstone. Não é contradição real — o Analyst fala de *quem pode o quê*, o Delta de *como o sujeito é encontrado* — mas a frase, lida sozinha, promete mais imobilidade do que a fatia tem | Architect.md D2 (nota de leitura) |
| R2-N3 | L-011 continua valendo: 8 dos 11 steps de teste de backend são gated no emulador e o job de backend do CI não sobe emulador, então não rodam em PR. A P6 não piora nem conserta | Architect.md §Risks 10 |
| R2-N4 | Não havia nota de rollback. Reverter é seguro — os dados que a cura escreve continuam válidos sob o código antigo, nada de schema muda, nada é apagado; o único acoplamento é o wire de `residuo`, resolvido pelo deploy single-auth | Architect.md §Risks 8 |
| R2-N5 | A P6 diverge do ROADMAP, que sugeria "re-resolver via `POST /auth/sync`". O Analyst rejeitou reusar `/auth/sync` (carimba `lastLoginAt`) e o D6 criou rota própria. Divergência consciente, decidida na Fase 1 | Architect.md §Risks 9 |

### Round 2 — nada foi contraditado da Round 1

Nenhum finding da Round 2 desfez conserto da Round 1. Os três blockers **estendem** o R1-B3 (mesma
classe, mais arquivos) em vez de o revogarem.

### Round 2 — riscos residuais (não verificáveis offline)

- Se o hang da fixture `browser` do Playwright (L-010) ainda reproduz no cenário do Step 37. Só um
  run real com emulador responde.
- Nenhuma journey em `docs/ux/` descreve mesclagem-com-sessão-aberta, então o estado terminal novo
  não contradiz nenhuma journey existente — mas também não há uma para atualizar.

---

## Round 1 (auto-crítica) — findings

Oito lentes: Correctness, Architecture Fit, Data Integrity, Security, Testing, Parallelisation
Safety, Completeness, Scope. **4 blockers, 6 warnings, 2 notes.** Todos aplicados.

### Round 1 Blockers (aplicados)

| ID | Finding | Onde foi consertado |
|----|---------|---------------------|
| R1-B1 | **Completeness/Correctness.** `pessoaDocStore` é `Readable<PessoaDoc \| null>` e `set(null)` já carrega três significados (doc não existe, `detach()`, erro de listener); `sessao.ts:79` mapeia `latestPessoaRoles === null` → `"carregando"`. O Step 29 dizia "emitido quando `pessoaDoc` sinaliza que desistiu" sem definir **como**. Dois steps em arquivos diferentes dependiam de uma interface que nenhum passo criava — e empilhar um quarto significado em `null` é o L-008 outra vez | Architect.md D10 (contrato de `pessoaDocFalhaStore`); tasks.md Steps 28 e 29 |
| R1-B2 | **Correctness.** O `onError` zera `currentPessoaId` de propósito (conserto da L-010) — logo **todo** reattach pós-falha se apresenta como "troca de `pessoaId`". Um contador que resete no evento de attach volta a 0 a cada falha, nunca chega a 3, e a escada vira laço infinito com 500 ms de cortesia: o defeito que a P6 existe para matar, com outra roupa | Architect.md D10 (contador chaveado pelo *valor* do `pessoaId`); tasks.md Step 28 |
| R1-B3 | **Completeness.** `merge_integration_test.go:351` lê `result.ResiduoPendente`, apagado pelo Step 4 — o pacote `pessoasmerge` não compila. O arquivo não estava sequer na lista "Testes tocados" | Architect.md §Files to Modify; tasks.md Step 20 |
| R1-B4 | **Parallelisation Safety.** A numeração de `Architect.md` §Dependencies estava deslocada em 1 a partir do Step 25 ("Step 25 depende do Step 4 — o tipo TS espelha o Go", mas o Step 25 é um teste de backend e types.ts é o 26). A tabela de locks de arquivo tinha o mesmo deslocamento. Coder que paralelizasse pela tabela travaria o arquivo errado | Architect.md §Dependencies + §Parallelisation (tabela de locks corrigida e ampliada) |

### Round 1 Warnings (aplicados)

| ID | Finding | Onde foi consertado |
|----|---------|---------------------|
| R1-W1 | **Completeness.** O Step 7 faz o Preview contar logins, mas nenhum step mostrava a contagem: `admin/pessoas/+page.svelte:267-272` lista só reservas/agendamentos/membros. Contar sem mostrar é trabalho jogado fora | tasks.md Step 32 (b) |
| R1-W2 | **Testing.** `api.test.ts:626,649` tem fixtures com `referencias` sem `logins` e `residuoPendente: 0`; o Step 35 não dizia que elas quebram em `npm run check` | tasks.md Step 35 |
| R1-W3 | **Data Integrity.** `resolverECurar` devolve `*SessaoDoc`, mas os dois chamadores querem `LastLoginAt` diferentes — `SyncUser` carimba `now`, `ReresolveSessao` preserva. Se o helper carimbasse, `/auth/reresolve` responderia um valor que não está no banco: mentira no wire exatamente no campo que motivou o endpoint | Architect.md D3; tasks.md Steps 11 e 12 |
| R1-W4 | **Testing.** O Step 16 cobria ponteiro-para-tombstone e doc inexistente, mas não cadeia corrompida. O unit do Step 15 cobre a função; faltava o integration cobrir o mapeamento sentinela → negação | tasks.md Step 16 |
| R1-W5 | **Architecture Fit.** A string de audit da tx principal (`service.go:452`) nomeia só reservas e agendamentos. Os `userSnaps` já são re-apontados desde a P5 e agora os uids também são unidos (D9) — a auditoria seguia muda sobre logins | tasks.md Step 6 |
| R1-W6 | **Security/Scope.** `ReresolveSessao` sem rate limit era pergunta em aberto no Architect. Spec com pergunta em aberto não é implementation-ready | Architect.md §Risks 4 (aceito nesta fatia, com a razão registrada: uid de token verificado, zero escritas no chamador repetido, e infra de rate limit é feature própria) |

### Round 1 Notes

| ID | Finding | Decisão |
|----|---------|---------|
| R1-N1 | O Risco 3 (rodadas inúteis por membro bloqueado) superestimava o custo: o sweep para quando a rodada não re-aponta **nada**, então o membro bloqueado custa **uma** rodada extra, não duas | Aplicada — Risco 3 reescrito, sem detecção especial |
| R1-N2 | O Risco 1 (quebra de contrato sem versionamento) não se materializa: o deploy é single-auth e backend + frontend saem juntos, sem janela de versão cruzada | Aplicada — Risco 1 fechado |

### Round 1 — riscos residuais

- A escada do D10 só é testável em unit com timers falsos; o e2e do Step 37 é a rede que importa.

---

## Veredito

**Aprovado.** Os 7 blockers das duas rodadas foram consertados nos arquivos do spec, e as 11
warnings também. As 8 perguntas em aberto do `Architect.md` §Risks viraram decisões registradas —
nenhuma pergunta sobrou para o coder responder no meio da implementação.

Nenhum finding exigiu voltar ao `sdd-arquiteto`: o desenho se sustentou nas duas rodadas, e cada
símbolo, caminho e número de linha citado pelo spec foi verificado como real contra o código.
