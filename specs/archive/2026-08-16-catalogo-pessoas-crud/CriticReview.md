# Critic Review: catalogo-pessoas-crud (P9)

> Fase 3 — Stress-test do plano. Aprovado antes de o código começar.
> Duas rodadas. Round 1 = auto-crítica com grounding no código corrente.
> Round 2 = passe adversarial de olhos-frescos, contexto zero, agente independente (opus).
>
> Entrada: S1 (Fase 1 + Fase 2 completas, sem `CriticReview.md`).
> Saída: 30 passos (eram 27; +3 acrescentados pelas duas rodadas).

---

## Round 2 (olhos-frescos) — findings

Contexto novo, sem nenhuma herança da conversa que escreveu o spec. Achou **2 blockers +
3 warnings + 4 notes** que a auto-crítica não pegou. O núcleo técnico que o Round 1 endureceu
(trie do chi, reuso do `ResolveChain`, forma da transação+audit, grupo de rota) **passou na
verificação** — o que faltava era a cauda: o ritual do ledger que os próprios hooks do repo
exigem, o contrato de fixture do e2e, e duas superfícies de doc que a mordida torna falsas.

### Round 2 Blockers (aplicados)

| ID | Finding | Onde foi corrigido |
|----|---------|--------------------|
| R2-B1 | Nenhum passo tocava `specs/STATE.md` nem `specs/ROADMAP.md`. **Três hooks independentes bloqueiam o arquivamento sem isso** (`.claude/hooks/spec-archive-gate.mjs`, pre-push do `lefthook.yaml`, job "Archive gate" do `preview.yaml` — `AD-018`/`AD-019`). Precedente: P6 Step 40, P7 idem. Além disso o `AD-043` (grupo aninhado + guarda que alarga) ficaria não-registrado, e o `ROADMAP.md:114` continuaria dizendo "`/admin/pessoas` vira redirect ou sai" depois de a dona ter resolvido para "sai de vez". | `tasks.md` **Step 28** (novo); `Architect.md` §Files to Modify (+`specs/STATE.md`, +`specs/ROADMAP.md`) e §Dependencies |
| R2-B2 | Steps 23/24 não especificavam seed nem cleanup de e2e. O Step 23 **renomeia** uma Pessoa e o `global-setup.ts` **não** re-semeia entre arquivos: renomear um doc de fixture (`pessoa-{uid}`) é permanente para toda a execução, e o `clearNonFixturePessoas` pula justamente esse prefixo (`global-setup.ts:216`) — não desfaz. E um `clearCollection` cru em `pessoas` orfanizaria `users/{uid}.pessoaId` de todos os fixtures. `AD-023` exige o cleanup idempotente. | `tasks.md` Steps 23 (contrato de fixture em 3 cláusulas) e 24 |

### Round 2 Warnings (aplicados)

| ID | Finding | Onde foi corrigido |
|----|---------|--------------------|
| R2-W1 | `Analyst.md` tratava "cadeia aponta para Pessoa inexistente" e "cadeia circular" como o **mesmo** estado terminal; o código não os iguala. `ResolveChain:376-378` devolve `ErrPessoaNaoEncontrada` no primeiro hop `NotFound` (→404); só o esgotamento de `MaxMergeHops` dá `ErrCadeiaCorrompida` (→500). O Step 6 pulava o caso do elo quebrado por completo. Igualar exigiria mudar uma função com outros 3 consumidores — fora de escopo. | `Analyst.md` §Edge Cases (as duas linhas, precisadas); `Architect.md` D2 (tabela de 3 → 5 saídas + a razão); `tasks.md` Step 6 (5 casos) |
| R2-W2 | Três docs que a mordida torna falsos e o plano não tocava: `BR-ACL-015` (`controle-de-acesso.md:64`) é a declaração canônica do que `roles.membros` gateia, e a P9 cria a **primeira** URL `/membros/*` alcançável sem ele; `BR-AF-AGD-021` (`agendamentos.md:91`) chama a mesclagem de "ferramenta **administrativa**"; `ROADMAP.md:114` (ver R2-B1). | `tasks.md` Step 25 (b), **Step 25b** (novo), Step 28; `Architect.md` §Files to Modify |
| R2-W3 | Step 9 punha `UpdatePessoaPayload` em `lib/types.ts`, mas o irmão `CreatePessoaPayload` vive em `lib/api.ts:191` — a divisão do repo é entidades em `types.ts`, payloads junto das chamadas em `api.ts`. Não é estética: `vite.config.ts` exclui `types.ts` da cobertura e não exclui `api.ts`. | `tasks.md` Step 9 (dois arquivos, com a razão) |

### Round 2 Notes (aplicados — todos baratos)

| ID | Finding | Onde |
|----|---------|------|
| R2-N1 | Deriva de números de linha: `handler.go` era 41-47, não 44-52; comentário de guarda do merge é 13-18, não 15-18; comentário "seleção pura" do picker é 21-25, não 23-25. | `Architect.md` D1/D8/D9; `tasks.md` Steps 4, 14, 15 |
| R2-N2 | D2 justificava o 404 dizendo "espelha o `pessoasmerge`" — que na verdade mapeia `ErrPessoaNaoEncontrada` para **400** (`pessoasmerge/service.go:119`), porque ali o id vem do corpo. 404 é certo por conta própria (path param), só não por esse precedente. | `Architect.md` D2 |
| R2-N3 | Step 2 citava `backend-go.md` §4 como autoridade para "leitura recebe `callerRoles`" — a convenção diz o oposto (o par foi *substituído* por `Principal` em toda assinatura, sem carve-out). O precedente real é local: `SearchByNome:306` / `SearchByTelefone:340`. | `tasks.md` Step 2 |
| R2-N4 | Nem o Step 16 nem o 17 fixavam a posição da entrada nova, mas o Step 21 pedia "ordem estável" — e as duas superfícies já divergem entre si (`nav.ts:44-48` põe gestão por último; `(app)/+page.svelte:17-43` põe gestão antes de membros). | `tasks.md` Steps 16 e 17 |

### Round 2 — o que foi verificado e está CERTO

Vale registrar, porque são as suposições cuja falsidade teria custado passos inteiros:

- **O grupo de rota aninhado `(filiacao)` funciona.** O manifesto já construído
  (`.svelte-kit/generated/client-optimized/app.js`) lista `"/(app)/almoco/eventos/novo"` **antes**
  de `"/(app)/almoco/eventos/[id]"` — prova empírica de que estático vence dinâmico entre irmãos,
  logo `/membros/pessoas` não é sombreado por `/membros/[id]`. Grupos resolvendo por leaf path é
  precedente documentado (`AD-034`, `frontend-svelte.md` §1). As duas páginas movidas importam só
  por alias `$lib`/`$app` — nenhum caminho relativo quebra. Nada no repo referencia os **caminhos
  de arquivo** movidos, só URLs, que não mudam.
- **Chi:** `r.Group` compartilha a trie do pai, então `GET`/`PATCH /{pessoaId}` dentro do Group
  coexiste com `PATCH /{pessoaId}/roles` fora. O D1 (já corrigido no Round 1) está certo.
- **Todo símbolo Go citado existe** onde o spec diz: `ResolveChain:371`, `MergedIntoFromSnap:220`,
  `FoldName:129`, `CanonPhone:139`, `snapToPessoa:162`, `requireCatalogo:57`, `PessoaData:228`,
  `RequirePrincipal` (`handler.go:122`), `audit.Data` com 5 args. `Pessoa.Roles` é `json:"-"`
  (`types.go:56`), então embutir `*Pessoa` em `PessoaDetail` mantém os papéis fora do wire.
- **`person_search` já está no subset do `app.html:63`** (usado pelo `PessoaPicker.svelte:213`);
  `merge_type` tem exatamente um consumidor, o botão que o Step 18 remove (`admin/+page.svelte:142`);
  `swap_horiz` só o painel de merge. O Step 18b está certo. `goto` continua usado em
  `admin/+page.svelte:147`, então remover o botão não gera import órfão.
- **Nenhum arquivo de config precisa mudar:** `firestore.rules` intacta (toda escrita passa pelo
  backend), `firestore.indexes.json` intacta (`Doc().Get()` não emite query), `playwright.config.ts`
  varre `./e2e` sozinho, nenhum workflow enumera rotas. Cobertura folgada: `vite.config.ts:27-33`
  exige `lines: 70` sobre `src/lib/**` (hoje ~86%, com `components/**` e `types.ts` excluídos);
  backend não tem threshold.

### Round 2 Riscos residuais (não verificáveis offline)

- **O gate do Risco 1 continua sem execução.** O agente foi impedido pelo classificador de
  permissões de criar os arquivos de `(filiacao)` e rodar `npm run build`. A evidência acima é forte
  mas indireta — o `npm run build` verde continua sendo a **done condition** do Step 12, e a
  alternativa registrada (duplicar a guarda inline nas duas páginas de filiação) segue de pé.
- **Se o `MergePessoasPanel` extraído preserva comportamento** só o e2e do Step 14, rodado contra a
  rota velha ainda viva, pode mostrar.

---

## Round 1 (auto-crítica) — findings

Auto-crítica com grounding: cada afirmação do spec foi conferida contra o código corrente antes de
virar finding. **4 blockers + 9 warnings + 2 notes.**

### Round 1 Blockers (aplicados)

| ID | Finding | Onde foi corrigido |
|----|---------|--------------------|
| R1-B1 | `tasks.md` Step 4 e `Architect.md` D1 davam duas instruções **mutuamente inexequíveis**: pôr as rotas novas no `r.Group(RequirePrincipal)` **e** registrá-las depois do `r.Mount("/merge")`. No `handler.go` real o Group vem primeiro e o Mount depois, fora dele. Satisfazer a segunda cláusula tira as rotas do Group → `Principal{}` vazio → **403 em toda requisição**, falha que teste unit sem router não pega. A cláusula era desnecessária de todo jeito: o chi resolve por prioridade de nó na trie (estático > parâmetro), não por ordem de registro. | `Architect.md` D1 (reescrito com a proibição explícita); `tasks.md` Step 4 |
| R1-B2 | Step 3 usava `parseNullableField` como se existisse no pacote `pessoas`. Não existe. É não-exportado, em três cópias locais (`membros/service.go:172`, `atendimento/service.go:94`, `admin.parseRoleValue`) — importar cross-package não compila. | `Architect.md` D3 (bloco novo); `tasks.md` Step 3 (copiar primeiro) |
| R1-B3 | `frontend/src/app.html` fora de todas as listas de arquivos. A linha 63 carrega o Material Symbols com um **subset explícito mantido à mão**; toda entrada de nav e card de hub tem `icon`. Ligature fora do subset renderiza como **o texto literal** — defeito visível que lint, check, build, vitest e e2e **todos** deixam passar. Família `L-001`. | `Architect.md` D7 + Risco 8 + §Files to Modify; `tasks.md` **Step 18b** (novo) e Step 16 |
| R1-B4 | `Architect.md` §Dependencies e §Parallelisation usavam uma numeração de rascunho fora de sincronia com `tasks.md`: diziam "Step 15 (deletar `/admin/pessoas`)" quando o 15 real é a tela, "Step 12 (tela)" quando o 12 é mover as telas de filiação, "Steps 14 e 16 tocam `nav.ts`". Quem paralelizasse pelo Architect serializaria os pares errados e **rodaria o delete antes da extração** — exatamente a ordem que o Risco 4 existe para proibir. | `Architect.md` §Dependencies e §Parallelisation (reconciliados, com nota do porquê) |

### Round 1 Warnings (aplicados)

| ID | Finding | Onde foi corrigido |
|----|---------|--------------------|
| R1-W1 | Step 2 prometia 400 para id vazio numa rota onde id vazio é **inalcançável** (`/pessoas/` casa `r.Get("/")`, a busca). O guard de service é defensável, mas faltava o `TrimSpace` — `/pessoas/%20` chegaria como espaço e viraria `Doc(" ")`. | `tasks.md` Step 2 |
| R1-W2 | Step 13 não mencionava `estado`. As duas guardas existentes (`membros/+layout.svelte`, `admin/+layout.svelte`) são idênticas e testam `sessao.estado === "pronto"` antes de redirecionar. Omitir isso dispara um `goto("/")` concorrente com o `goto("/espera")` do `(app)/+layout` em `estado === "sem-pessoa"`. | `Architect.md` D6 (bloco novo); `tasks.md` Step 13 (forma literal) |
| R1-W3 | **A correção de nome não conserta o que a história motivadora do Analyst promete inteiro.** Das três superfícies que exibem o nome de uma Pessoa vinculada, `agendamentos` e `membros` leem por **join** (nunca persistem cópia) e mostram a correção de graça; a **reserva do Almoço guarda snapshot** (`BR-ALM-RSV-027`) e **continua com o typo**. Coerente com o precedente (a mesclagem também não reescreve `name` da reserva), mas não estava dito em lugar nenhum — a Fase 5 cobraria a promessa inteira. | `Analyst.md` §Excluded (non-goal novo); `Architect.md` **D10** (novo, com a tabela das três superfícies); `tasks.md` Step 26 (b) |
| R1-W4 | Step 14 dizia "extrair sem mudar comportamento", o que ao pé da letra preserva o comentário de `admin/pessoas/+page.svelte:13-18` — *"o guard de roles.gestao vem de admin/+layout.svelte … não duplicar aqui"* — que fica **falso** assim que o componente muda de casa. | `Architect.md` D8; `tasks.md` Step 14 |
| R1-W5 | Step 24 pedia "uma usuária só-`gestao`", fixture que **não existe**: `e2e/users.ts:47` é `{ gestao: "admin", almoco: "voluntario" }`. Induziria a semear um user novo (caro, `users.ts` é compartilhado) ou a escrever asserção que não prova o que diz. O que importa — não ter `roles.membros` — o fixture existente já satisfaz. | `tasks.md` Step 24 (fixtures nomeados, +3ª asserção com `sem-role`) |
| R1-W6 | `Architect.md` §Files to Modify não listava `.claude/conventions/frontend-svelte.md`, que o Step 27 edita, nem `app.html`. Inconsistência entre os dois arquivos da Fase 2. | `Architect.md` §Files to Modify |
| R1-W7 | Step 15 não fixava `allowCreate` do `PessoaPicker`. O default é `true` — deixaria um botão "criar nova pessoa" no localizador de uma tela cuja razão de existir é **eliminar** duplicatas. O precedente exato é a própria tela de mesclagem, que passa `false` por ser "seleção pura". | `Architect.md` D9; `tasks.md` Step 15 |
| R1-W8 | Step 26 mandava editar a frase "o catálogo é write-once para identidade" na `BR-ALM-RSV-027`. **Essa frase não existe** — `grep -rn "write-once" docs/` não retorna nada. O Risco 7 do Architect apoiava-se na mesma frase inventada. O que de fato envelhece é o bullet **Acesso** (linha 174), que enumera os endpoints do gate. | `Architect.md` Risco 7; `tasks.md` Step 26 (duas edições cirúrgicas nomeadas por linha) |
| R1-W9 | `merge_type` e `swap_horiz` no subset do `app.html` ficam órfãos/deslocados depois dos Steps 18 e 19 (o comentário atribui `swap_horiz` a "admin/pessoas", rota deletada, e `merge_type` ao botão removido). | `tasks.md` Step 18b (c) |

### Round 1 Notes

- **R1-N1** — `/membros/pessoas` passa a sombrear `/membros/[id]` com `id="pessoas"`. Inofensivo:
  ids de Pessoa/Membro são autoID do Firestore (20 chars). Não aplicado — custo maior que o risco.
  *(Round 2 confirmou empiricamente que a resolução estático-vence-dinâmico é a correta.)*
- **R1-N2** — `api.test.ts` não testa as funções de `api.ts` uma a uma (tem um único
  `describe("api")`), então `getPessoa`/`updatePessoa` não precisam de teste dedicado. Nada a
  aplicar; registrado para o Coder não inventar cobertura fora do padrão.

### Round 2 sobrepôs Round 1?

Não. Nenhum finding do Round 2 contradisse ou desfez um fix do Round 1 — as duas rodadas atacaram
camadas diferentes (Round 1: o que o código contradiz; Round 2: o que o processo e os docs exigem).
O único ponto de contato foi o D1, que o Round 2 **confirmou** depois da correção do Round 1.

---

## Veredito

**Aprovado.** 4 + 2 = 6 blockers e 9 + 3 = 12 warnings, todos aplicados a `Analyst.md`,
`Architect.md` e `tasks.md` nesta mesma sessão. `tasks.md` foi de 27 para **30 passos**
(+Step 18b `app.html`, +Step 25b `BR-AF-AGD-021`, +Step 28 ledger/`AD-043`/ROADMAP).

Duas coisas ficam para a Fase 4 provar, ambas por execução e nenhuma redesenhável offline: o
`npm run build` verde depois do grupo `(filiacao)` (done condition do Step 12, com alternativa
registrada no Risco 1) e o e2e de merge passando contra a rota velha logo após a extração (done
condition do Step 14).
