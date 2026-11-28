# Tasks: Anotação da reserva, nova reserva vazia, vagas "N / M", busca nas Reservas e folha de take-out

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo (mais o seu teste), uma mudança.
> Dependências e paralelização em Architect.md. Decisões referenciadas como D1–D12.

Sem camadas Firestore (rules/indexes) nem Config/deploy: nenhuma mudança (Architect.md §Modelo de dados).

### Camada: Backend (types/service)

- [x] Passo 1: `backend/internal/almoco/reserva_types.go`: remover `Notes` de `ReservaItem` e `ReservaItemPayload`; adicionar `Anotacao string \`json:"anotacao"\`` em `Reserva`, `ReservaPayload` (comentário: full replace, ausente = `""`, D3) e `SplitSide` (comentário: autoritativo por lado, sem herança, D3). **Done:** arquivo editado (o pacote só compila no Passo 5).
- [x] Passo 2: `backend/internal/almoco/service.go`: `const MsgAnotacaoLonga = "A anotação pode ter no máximo 500 caracteres."`, com comentário, ao lado de `MsgReservaSemItem`. **Done:** arquivo editado.
- [x] Passo 3: `backend/internal/almoco/reserva_service.go` (D1, D2, D4, D5):
  - `normalizarAnotacao(s string) (string, error)`: `strings.TrimSpace` e `utf8.RuneCountInString > 500` → `&HTTPError{400, MsgAnotacaoLonga}`.
  - `snapToReserva` lê `anotacao` (ausente → `""`) e deixa de ler `items[].notes`. `reservaData` grava `"anotacao"` e deixa de gravar `notes`, com um comentário dizendo que todo campo persistido precisa entrar nos dois (Risco 2). `payloadToItems` fica sem `Notes`.
  - `CreateReserva` e `UpdateReserva` chamam `normalizarAnotacao` logo depois de `validateReservaPayload`, antes de qualquer I/O, sem mudar o resto da ordem (no `CreateReserva` o `pessoaId` continua checado antes de `validateReservaPayload`; no `UpdateReserva`, depois; R1-W1). Gravam o valor normalizado em `Reserva.Anotacao` (no `UpdateReserva`, no literal `reserva := &Reserva{...}`, que é montado campo a campo e não a partir de `old`).
  - Em `UpdateReserva`, `detalhe += "; anotação alterada"` quando o novo valor ≠ `old.Anotacao`, antes do sufixo de cura.

  **Done:** arquivo editado.
- [x] Passo 4: `backend/internal/almoco/split_service.go`: `validateSplitStructural` chama `normalizarAnotacao` em cada lado (erro devolvido como está). `leftReserva.Anotacao` e `rightReserva.Anotacao` recebem o valor normalizado do lado (`validateSplitStructural` só devolve `error`: chamar `normalizarAnotacao` de novo ao montar cada lado; R1-N2). Saem as cópias de `Notes` (~L324 e ~L388). **Done:** arquivo editado.
- [x] Passo 5: Remover `Notes:` de todo `*_test.go` de `backend/internal/almoco/` e `backend/internal/importacao/` que o compilador apontar. Na crítica (R1-N1) não havia nenhum: o único uso nos testes é o mapa cru de `reserva_vinculo_integration_test.go:148`, que fica (dado legado). O passo vira gate de compilação. Mapas crus com `"notes"` gravados direto no Firestore ficam. **Done:** `just vet` limpo e `just test` verde (sem emulator).

### Camada: Backend tests

- [x] Passo 6: `reserva_service_test.go`:
  - Tabela de `normalizarAnotacao`: `""`; `"   \n "` → `""`; `"  a  "` → `"a"`; 500 runas → ok; 500 runas + espaços nas pontas → ok; 501 → erro com `MsgAnotacaoLonga` e código 400; 500 × `"ç"` (multibyte) → ok.
  - `CreateReserva` e `UpdateReserva` com `NewService(nil)`, item válido e anotação de 501 → 400 com a mensagem, sem I/O. No `CreateReserva` o payload precisa de `pessoaId` não-vazio, senão "pessoa é obrigatória" responde antes (R1-W1).
  - Payload só com anotação e sem itens → `MsgReservaSemItem` (no `CreateReserva`, também com `pessoaId` não-vazio, pelo mesmo motivo do caso anterior; R2-N1).

  **Done:** `just test` verde.
- [x] Passo 7: `split_service_test.go`: `validateSplitStructural` com a anotação de 501 no lado esquerdo e, em outro caso, no direito → 400 `MsgAnotacaoLonga`. Anotação de 500 → nil. **Done:** `just test` verde.
- [x] Passo 8: `reserva_handler_test.go`: POST e PATCH com `"anotacao"` de 501 caracteres (com item válido e, no POST, `pessoaId` não-vazio) → 400 com corpo de erro em pt-BR, no padrão de httptest do arquivo. Esses casos **precisam do emulador**: com papel `almoco`, o `pessoas.InjectPrincipal` resolve o papel lendo `users`/`pessoas` no Firestore, como nos testes `..._NoAlmocoRole_Returns403`/`..._MalformedBody_Returns400` do mesmo arquivo (`newTestClient` + `seedUserDoc`). Sem emulador, `testsupport.NewClient` pula o teste, e o `just test` fica verde sem ter rodado nada (R2-W1). **Done:** `just test-emu` verde, com os dois testes novos executados (não `SKIP`) no `-v`.
- [x] Passo 9: `reserva_integration_test.go` (emulator):
  - (a) Criar com `"  chega às 13h  "` → doc e resposta com `"chega às 13h"`.
  - (b) PATCH só mudando a anotação → `updatedAt` maior e o último audit da reserva termina com `"; anotação alterada"`. Caso negativo: PATCH mudando só os itens, com a mesma anotação (inclusive com espaços nas pontas, que a normalização corta) → o audit **não** contém `"anotação alterada"` (R3-N1).
  - (c) PATCH sem a chave → `""`.
  - (d) Doc gravado cru com `items[0].notes = "x"` → `ListReservas` sem erro; depois de um PATCH, o doc não tem mais `notes`.
  - (e) Anotação preservada depois de `RegisterPayment`, `SetCheckin` e `UnsetCheckin`.

  **Done:** `just test-emu` verde.
- [x] Passo 10: `split_integration_test.go`: dividir uma reserva com anotação, mandando `left.anotacao = "a"` e `right.anotacao = ""` → original com `"a"`, nova com `""`. **Done:** integração verde.

### Camada: Frontend (`$lib`)

- [x] Passo 11: Contrato TS. `frontend/src/lib/types.ts`: `ReservaItem` sem `notes`; `Reserva.anotacao: string`. `frontend/src/lib/api.ts`: `ReservaItemPayload` sem `notes`; `anotacao: string` **obrigatório** em `CreateReservaPayload`, `UpdateReservaPayload` e `SplitSidePayload` (R1-W3, D1). **Done:** os dois arquivos sem erro próprio no `svelte-check` (outros arquivos quebram até o Passo 30, como previsto).
- [x] Passo 12: `frontend/src/lib/realtime/reservas.ts`: `normalizeItems` sem `notes`; `normalizeReserva` com `anotacao: String(data.anotacao ?? "")`. **Done:** arquivo sem erro próprio.
- [x] Passo 13: `frontend/src/lib/reservaItens.ts` + `.test.ts`: remover `setItemNotes` e os testes dele; `addItem` sem `notes`; ajustar o comentário do `decrementItem`. **Done:** `npm run test -- reservaItens` verde.
- [x] Passo 14: `frontend/src/lib/reservaDraft.ts` + `.test.ts` (D6): `anotacao: string` obrigatório em `ReservaDraft`; `reservaDraftDirty` compara `anotacao.trim()` e não compara mais `notes`. Casos: anotação diferente → sujo; só espaços nas pontas diferentes → limpo; voltar ao original → limpo; fixtures sem `notes`. **Done:** `npm run test -- reservaDraft` verde.
- [x] Passo 15: `frontend/src/lib/split.ts` + `.test.ts`: `SplitSideState.items` sem `notes`; fixtures ajustadas. **Done:** `npm run test -- split` verde.
- [x] Passo 16: `frontend/src/lib/folhaTakeout.ts` + `.test.ts` (D5, D8): `anotacao` em `FolhaReserva` e `LinhaFolha` (copiada em `linhasFolha`); `celulaTakeout` sempre `N completa` para `takeout-completo`; comentário CXA-010 atualizado. Casos: anotação copiada para a linha; reserva só dine-in com anotação não entra; casos "com nota" removidos. **Done:** `npm run test -- folhaTakeout` verde.
- [x] Passo 17: Criar `frontend/src/lib/vagas.ts` + `vagas.test.ts` (D9): `estadoVagas`, `formatRestante`, `rotuloVagas`. Casos: 9/90 acabando; 10/90 normal; 0.5/90 acabando e `"0.5"`; 0/90 esgotada; −3/90 esgotada e `"−3"` (U+2212); 0/0 esgotada; −2.5 → `"−2.5"`; capacidade 1 → `"vaga"`. **Done:** `npm run test -- vagas` verde.
- [x] Passo 18: Criar `frontend/src/lib/reservasBusca.ts` + `reservasBusca.test.ts` (D11): `filtrarReservas`. Casos:
  - `"mar"` casa "Maria" e "Omar"; `"joão"` casa "Joao"; `"MARIA"` casa.
  - `"5550142"` e `"555-0142"` casam `"(416) 555-0142"`; `"416 555"` casa (dois termos).
  - `"maria 416"` exige os dois; `"   "` devolve tudo.
  - Contato vazio só considera o nome; `"a1"` não casa por dígito.
  - A ordem da entrada é preservada e a entrada não é mutada.

  **Done:** `npm run test -- reservasBusca` verde.
- [x] Passo 19: Varredura das fixtures de teste restantes em `frontend/src/**/*.test.ts`: remover `notes` de itens de reserva e acrescentar `anotacao: ""` onde o literal é `Reserva`/`RawReserva` **ou** um payload que passou a exigi-la (`CreateReservaPayload`, `UpdateReservaPayload`, `SplitSidePayload`, ex.: `api.test.ts` ~L416–502), guiado pelo `svelte-check`. Pula os quatro arquivos dos Passos 13–16 e também `ReservaItemsEditor.test.ts` (dono: Passo 22) e `VagasRestantes.test.ts` (dono: Passo 21) (Risco 7, R2-N2). **Done:** nenhum erro do `svelte-check` vindo de `*.test.ts` de `$lib`.

### Camada: Frontend (componentes)

- [x] Passo 20: Criar `frontend/src/lib/components/AnotacaoField.svelte` + `AnotacaoField.test.ts` (D7): props `value` (bindable), `label = "Anotação"`, `id?`; id efetivo `id ?? uid` com `const uid = $props.id();` em declaração própria no topo (nunca como default na desestruturação de `$props()`, que não compila: `props_id_invalid_placement`; R2-B1); `<label for>`, `<textarea maxlength={500} rows={2}>` com `min-height: 44px`, placeholder `"Ex.: chega às 13h"`, contador `"{n}/500"`; região `aria-live="polite"` sempre presente no DOM, com texto anunciado só acima de 450 (R1-N4). Testes: label associado (`getByLabelText("Anotação")`), atributo `maxlength="500"`, contador reflete o valor, digitar atualiza o bind; dois `AnotacaoField` renderizados juntos sem `id` têm ids distintos e cada label aponta para o seu `textarea` (caso da Divisão). Para o bind e para os dois campos juntos, usar um harness `.svelte` como o precedente `FundoCaixaPanelHarness.svelte` (`src/lib/components/**` fica fora da coverage, então o harness não pesa no threshold; R3-N2). **Done:** teste verde.
- [x] Passo 21: `frontend/src/lib/components/VagasRestantes.svelte` + `.test.ts` (D9): props `meatCapacity`/`veganCapacity`; texto `Carne N / M vagas`; classes `chip--acabando`/`chip--esgotada`; etiquetas "acabando"/"esgotada"; usa `$lib/vagas`; só tokens `--m3c-*`; o `<span class="valor">` envolve só o restante (o e2e G2-1 o lê, R1-W5). Testes: os três estados com texto e etiqueta; negativo com U+2212; `1 / 1 vaga`. **Done:** teste verde.
- [x] Passo 22: `frontend/src/lib/components/ReservaItemsEditor.svelte` + `.test.ts`: remover o botão "Obs.", o `textarea` por linha, `obsAbertas`/`toggleObs`/`SvelteSet` (se ficar sem uso) e o import de `setItemNotes`; remover os testes de Obs. e acrescentar um que garante que não existe botão "Obs.". **Done:** teste verde.
- [x] Passo 23: `frontend/src/lib/components/ReservaCard.svelte` + criar `ReservaCardAnotacao.test.ts` (D8): `<span class="anotacao">` em bloco, com `pre-wrap`, só quando a anotação não está vazia. Testes: texto com `\n` renderizado inteiro; vazio → sem `.anotacao`; `"<b>x</b>"` aparece literal e não há elemento `b`. **Done:** teste verde.

### Camada: Frontend (rotas)

- [x] Passo 24: `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` (D9, D11): chips com `meatCapacity`/`veganCapacity`; `busca` + `visiveis` (`$derived`); barra com busca (44px, `aria-label`, botão "Limpar busca" 44×44, "x" nativo escondido) e "Ordenar:"; `{#each visiveis}`; estado vazio da busca com o título exato e o botão "Limpar busca" (`style="height: 44px;"`, Alvo tocável; R3-W2); "Nenhuma reserva" inalterado (sem barra). Os dois "Limpar busca" (o "x" da barra e o do estado vazio) coexistem quando a busca não acha nada: os testes escopam o locator (D11, R3-W1). **Done:** `svelte-check` sem erro neste arquivo.
- [x] Passo 25: `.../reservas/novo/+page.svelte` (D7, D10): `items = []`; chips com capacidade; `let anotacao = $state("")`; `<AnotacaoField bind:value={anotacao} />` logo depois do `PessoaPicker`; `anotacao` no `createReserva`. **Done:** sem erro neste arquivo.
- [x] Passo 26: `.../reservas/[reservaId]/+page.svelte` (D6, D7): `let anotacao = $state("")` semeado de `found.anotacao`; `seed.anotacao`; `reservaDraftDirty({ ..., anotacao }, seed)`; `AnotacaoField` logo depois do `VinculoPessoaControl`, que nesta tela fica abaixo do `ReservaItemsEditor` (não mover o controle; R1-W2, D7); `anotacao` no `updateReserva`; sai `notes` do map de itens. **Done:** sem erro neste arquivo.
- [x] Passo 27: `.../reservas/[reservaId]/dividir/+page.svelte` (D3, D7): `leftAnotacao`/`rightAnotacao` semeados de `reserva.anotacao` na carga; um `AnotacaoField` em cada lado, com rótulo que distinga os lados no padrão da tela; `left.anotacao`/`right.anotacao` no payload; saem as 4 cópias de `notes`. **Done:** sem erro neste arquivo.
- [x] Passo 28: `frontend/src/routes/(app)/almoco/caixa/+page.svelte` (D6, D7, D8):
  - Estado: `edAnotacao`, `wiAnotacao`; `SEED_WALKIN_VAZIO.anotacao = ""`.
  - Funções: `abrirEdicao` (semeia `edAnotacao` e `edSeed.anotacao`; sai `notes`), `fecharExpansao` e `resetWalkIn` (zeram), `expansaoAbertaSuja` e `walkInSujo` (passam `anotacao`), `salvarEdicao` e `adicionarWalkIn` (mandam `anotacao`).
  - Marcação: `AnotacaoField` depois do `VinculoPessoaControl` (edição) e depois do `PessoaPicker` (walk-in); `.anotacao-linha` com `title` na `td-nome` quando não vazia (D8, Risco 5).

  **Done:** sem erro neste arquivo.
- [x] Passo 29: `frontend/src/routes/(print)/almoco/folha-takeout/+page.svelte` (D8, D12): na `td.col-nome`, `{linha.name}` + `{#if linha.anotacao}<span class="anotacao">…</span>{/if}` (bloco, 0.85em, itálico, `pre-wrap`); `break-inside: avoid` no `tr` se faltar (Risco 6). **Não** desfazer os totais inline nem o `&nbsp;` já presentes. **Done:** sem erro neste arquivo.
- [x] Passo 30: **Gate do frontend.** `just web` (lint + check + build) e `just test-web` limpos. Conferir visualmente no `just all`: chips (os três estados), card com anotação longa, linha do Caixa cortada (Risco 5) e pré-visualização de impressão da Folha. **Done:** os quatro comandos limpos e a checagem visual anotada no `status.json`.

### Camada: Docs (regras de negócio)

- [x] Passo 31: `docs/business-rules/almoco-fraterno/reservas.md`:
  - RSV-003 sem `notes`.
  - BRs novas na sequência (a partir de BR-ALM-RSV-031): anotação da reserva (500 caracteres depois do trim, mensagem, divisão copia e é editável, onde aparece, texto puro, não entra em conta); Nova reserva abre vazia; chips `N / M vagas` com normal/acabando (≤10%, inclusive)/esgotada e negativo real; busca da lista (nome/contato, acentos, dígitos, multi-termo, estado vazio, zera ao sair e ao trocar de evento).

  **Done:** arquivo editado, IDs sem colisão.
- [x] Passo 32: `docs/business-rules/almoco-fraterno/caixa.md`:
  - CXA-008: totais inline no cabeçalho das colunas, sem bloco nem linha dedicada.
  - CXA-009: colunas Nome (com a anotação abaixo do nome), Contato, Tradicional, Simples, Vegana.
  - CXA-010: saem as linhas "com nota"; o exemplo vira `1 completa + 2 só pote`.
  - CXA-011: as linhas em branco têm a mesma altura de uma linha comum.
  - BR nova **BR-ALM-CXA-027** (a 026 já existe; R1-N3): anotação na linha do Caixa (uma linha com reticências, completa ao passar o mouse e na expansão), editável na expansão e no walk-in, e mudança de anotação conta para a guarda BR-ALM-CXA-025.

  **Done:** arquivo editado.
- [x] Passo 32b: Outros docs que nomeiam a observação por item (R1-W4).
  - `docs/design.md` — ~L127 descreve `notes: string` no item ("sem arroz", "só couve") e ~L447 diz que cada item é `(…, notes)`: trocar pela anotação da reserva (campo de topo, até 500 caracteres) e dizer que a observação por item saiu.
  - `docs/journeys-reservador-feijoada.yaml` — ~L24 (definição do item com `notes`), ~L119–121 (ação "adiciona nota (ex.: sem arroz)", expectativa "nota salva em item.notes" e `feature_necessaria` "Campo de nota opcional por item de prato"), ~L417 ("nota opcional" na descrição da tela) e ~L482–488 (feature "Campo de nota opcional por item de prato takeout" e a justificativa do campo `notes`): passar para a anotação da reserva (R2-W2).
  - Validação: `grep -n -iE "notes|\bnota\b" docs/design.md docs/journeys-reservador-feijoada.yaml` não mostra mais nota/`notes` como campo do item de reserva (as "notas de $100" do fundo de caixa em `design.md` ~L67 ficam).
- [x] Passo 32c: `specs/STATE.md` — AD-036 item 4 descreve o contrato atual do `VagasRestantes.svelte` (recebe só `meatRemaining`/`veganRemaining`, estado único "esgotada"). Acrescentar abaixo dele uma nota de refinamento datada (sem reescrever o texto histórico): props de capacidade, formato `N / M vagas`, estado "acabando" (≤10%, inclusive), BRs novas do Passo 31. Registrar também a anotação da reserva substituindo `items[].notes` (D1/D5) como AD nova ou nota no mesmo bloco, conforme o padrão do arquivo (R2-N3). **Done:** `grep -n "acabando" specs/STATE.md` acha a nota.

### Camada: Smoke e2e (Playwright)

- [x] Passo 33: Regressões da Nova reserva vazia (Architect §Smoke, lista completa em R1-B1): em `e2e/reservas.test.ts`, L178–216, L235–241, L262–268, L290–320 (G2-1; confere `.valor`), L341–342 (override) e L396–403, mais os chips L157–171; `e2e/contato-whatsapp.test.ts` (L227: adicionar 1 Simples Adulto antes de criar); `e2e/caixa-produtos-inline.test.ts` (L332–351: só conferir). Conferir `catalogo-pessoas-consistencia`, `vinculo-obrigatorio-almoco` e `vinculo-editavel`. Validação: `grep -n "Criar reserva\"" e2e/*.ts`, e todo clique precedido de um item ou produto adicionado no próprio teste. **Done:** esses arquivos verdes no `just e2e`.
- [x] Passo 34: Criar `frontend/e2e/reservas-anotacao-vagas.test.ts` com o seed e os 8 cenários do Architect §Smoke, `role: "almoco"`, idempotente (`beforeEach` re-semeia, `afterAll` limpa). **Done:** o arquivo verde 2× seguidas.

### Camada: Gate final

- [x] Passo 35: `just be`, integração com emulator, `just web`, `just test-web` e a suíte e2e inteira (`just e2e`) verdes. Rodar o self-reflection do CLAUDE.md (AD-002 nas transações tocadas, pt-BR, divergências comentadas no código). **Done:** tudo verde, com as contagens anotadas no `status.json`.
