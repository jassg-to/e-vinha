# Critic Review: Telefone padronizado e busca pelos últimos dígitos

> Fase 3 — Stress-test do plano, em rodadas. Rodada mais recente primeiro.

## Round 2 — 2026-11-28

**Resumo:** As correções da Round 1 estão nos arquivos e batem com o código: `catalogo.go:207` (exclusão por nome), `ResolverAtor` que escreve nos casos 2 e 3 (`ator.go`), `seedPessoa` só com `name`/`contact` (`global-setup.ts:232`), o `snapToPessoa` local de `pessoasmerge/service.go:59`, os `vi.mock` com `searchPessoasBy*` (inclusive `VinculoPessoaControl.test.ts:136`) e as linhas de comentário que o grep final pegaria. Esta rodada não achou blocker. Os problemas estão na **ordem dos passos**: dois deles deixam a build vermelha no meio. O passo 7 privatizava `SearchByNome`/`SearchByContato` enquanto `handler.go` e os dois arquivos de integração, que não têm build tag e são compilados por `go vet ./...`, ainda os chamam. O passo 21 removia funções de `api.ts` que o picker e sete arquivos de teste ainda usam. No e2e, dois smokes fora da lista conferem o E.164 cru por texto. Uma asserção negativa de `contato-whatsapp` passaria a valer sempre. O número do happy-path 2 colide com o de `membros.test.ts`, e os happy-paths 3–5 não diziam role nem seed. Também faltavam uma superfície de exibição (o bloco "Troca pendente" de agendamentos) e um leitor só-leitura do ator para o dry-run. Conferido contra os seeds reais: `atendimento`, `almoco`, `membros-secretario` e `membros-voluntario` existem em `users.ts` e passam em `requireCatalogo`; `MembroView` não traz `telefone` ao voluntário; `/membros` abre para o voluntário. Os 8 itens do Analyst §Incluído têm passo (gravação 2/4/5, membros 6, exibição 24–33 + 31b/31c, busca 7–9 + 20 + 34–37, lista de Membros 35–36, migração 11–18, inferência 1/19, omnibar 22–23). Lentes sem achado: segurança (permissão antes de I/O, vazamento do telefone de filiação), CORS/config/env, `firestore.rules`/índices, região, `adapter-static`, invariantes do CLAUDE.md (as vars de emulador barram `just migrar-contatos --producao` pela Barreira 1; audit atômico em toda mutação, incluindo o renome do ator via `UpdatePessoa`; pt-BR; `.env.development.local` não se aplica), deploy/CI (`deploy.yaml` publica Cloud Run e Hosting no mesmo job, como D9 diz), contradição com STATE/memória (nenhum AD ou B ativo contradiz; nenhum outro spec criticado e não implementado). A contagem de passos sobe de 63 para 64 (54c).

### Herdado da Round 1
| Item | Resposta do user | Onde corrigido |
|------|------------------|----------------|
| R1-D1 (rótulo do filtro da Auditoria) | (a) `AuditFilter` passa `label="Autor"` explicitamente | Architect D6 (bullet "Rótulo da caixa por consumidor", agora decidido) e §Questões resolvidas; tasks Passo 23 (sem condicional) e Passo 54b (`getByLabel(/autor/i)` continua valendo); marca de pendente da Round 1 anotada como decidida |
| R1-B1…B3, R1-W1…W10, R1-N1…N8 | (correções da rodada, sem decisão) | Conferidas uma a uma contra o código; todas presentes e corretas. R1-N9 (memória per-user desatualizada) continua fora do escopo de escrita |

### Blockers (aplicados)
Nenhum.

### Warnings
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R2-W1 | Paralelização / ordem (build) | O passo 7 tornava `SearchByNome`/`SearchByContato` privados, mas `handler.go` (passo 8), `pessoas_integration_test.go` (passo 9, 38 chamadas) e `pessoasmerge/merge_integration_test.go` (passo 9b, 14 chamadas, pacote externo `pessoasmerge_test`) continuam chamando. Os `*_integration_test.go` não têm build tag, então `go vet ./...` falharia do passo 7 ao 9b. | Architect D5 (wrappers públicos até o 9b); Dependências; file lock de `pessoas/service.go` inclui 9b; tasks Passos 7 e 9b |
| R2-W2 | Paralelização / ordem (build) | O passo 21 removia `searchPessoasByNome`/`ByContato` de `api.ts`, mas o picker só deixa de usá-los no 22, e os `vi.mock`/asserções de 7 arquivos de teste, no 23. `npm run check` quebraria do 21 ao 23. | Architect §Dependências (R2-W2) e file lock `api.ts` (21, 23); tasks Passo 21 (só adiciona) e Passo 23 (remove por último, com grep) |
| R2-W3 | Testes (E2E) | `folha-takeout.test.ts:238` e `relatorio-financeiro.test.ts:351,355` fazem `toContainText` do E.164 cru e quebram com os passos 26–27; não estavam em nenhum passo. Em `contato-whatsapp.test.ts:348`, `getByText(TELEFONE_FILIACAO).toHaveCount(0)` com o cru passaria **sempre** depois da formatação (falso conforto na prova de não vazamento do telefone de filiação). | Architect §Smoke e §Arquivos a modificar; tasks Passo 54c (novo), Passos 45 e 46 explícitos |
| R2-W4 | Correção (superfícies) | `atendimento/agendamentos/+page.svelte:962` exibe `{trocaContact}` cru no bloco "Troca pendente". Depois da omnibar, `trocaContact` recebe o E.164 da sugestão. A superfície é do escopo ("cards e formulários de agendamento"). | Architect D7; tasks Passo 31c |
| R2-W5 | Integridade / AD-011 | O dry-run precisa informar o estado do ator sem chamar `ResolverAtor` (R1-B2), mas os leitores desse estado (`atorReusavel`, `legadaMaisAntiga`) são privados de `importacao`, e o 13a não exportava nenhum. O coder teria de duplicar o reconhecimento do ator (a lista de nomes que o R1-B1 unificou) ou chamar `ResolverAtor`. | Architect D9 (`InspecionarAtor`) e §Arquivos a modificar; tasks Passos 13a e 13 |
| R2-W6 | Testes (E2E idempotente) | O happy-path 2 usava `416 555 9876`, que é o `TELEFONE` de `membros.test.ts` (`+14165559876`). A busca por `9876` poderia devolver duas sugestões. A Pessoa criada pela UI também não tinha limpeza prevista (o plano só limpava as semeadas). | Architect §Smoke (número `416 555 7392`, conferido por nome, `clearNonFixturePessoas` no `afterAll`); tasks Passo 39 |
| R2-W7 | Testes (E2E com role real) | Os happy-paths 3–5 não diziam role nem seed. O Caixa exige `almoco` + evento + reserva (take-out para a folha). Membros exige Pessoa + `membros/{id}` com contato e filiação distintos (L-006). A Recepção exige agendamento do dia. | Architect §Smoke (roles e seeds, com os smokes de referência); tasks Passo 39 |

### Notes
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R2-N1 | Verificação (contagem) | O passo 31b dizia "três `identidade-tel`"; `VinculoPessoaControl.svelte` tem dois (linhas ~263 e ~279). | Architect D7; tasks Passo 31b |
| R2-N2 | Verificação (nomes) | O cabeçalho da coluna da folha de take-out é "Contato" (classe `col-telefone`), não "Telefone". | Delta §MODIFICADO; tasks Passo 26 |
| R2-N3 | Correção | `lerTravaAtual` devolve o `NotFound` do `Get` quando não há trava; `TravaEmAndamento` precisa traduzir isso para "sem trava", senão `--aplicar` abortaria sempre no caso normal. | Architect D9 §Trava; tasks Passo 13a (+ teste) |
| R2-N4 | Correção / regressão | D8 dizia "nome por fold" sem dizer trecho ou prefixo. Os três filtros de hoje (Caixa, Recepção, Membros) casam por trecho (`includes`). Prefixo regrediria "Silva" achando "Maria Silva". | Architect D8; tasks Passo 20 (+ caso) |
| R2-N5 | Correção (R2 do Architect) | D6 não dizia o que a caixa mostra quando o pai escreve as props (prefill `?nome=&contato=`, `dividir`, reset). | Architect D6 (`name` se não vazio, senão `contact`); tasks Passo 22 |
| R2-N6 | Correção (limitação) | Entrada completa vai só por igualdade (Analyst). Um fixo BR gravado com `+55` explícito, buscado pelos 10 dígitos nacionais, canoniza como `+1` e não acha. Os últimos 4–9 dígitos acham. É a mesma raiz de D3/R3, já decidida. | Architect Riscos R13 (registrado, sem mudança de comportamento) |

### Decisões (para o user)
Nenhuma. R1-D1 foi respondida e aplicada; D10, R3, R4, R5, a remoção de `?nome=`/`?contato=`, os textos da omnibar e o termo "omnibar" seguem como decididos.

### Sobrescreve rodadas anteriores
- R1-W8 / Passo 54b: a Round 1 deixava o rótulo da Auditoria condicionado à R1-D1; agora é definitivo (`label="Autor"`). Nenhuma correção anterior foi desfeita.

### Riscos residuais (não verificáveis offline)
- R2 do Architect (sincronização da omnibar com o pai) continua sendo o ponto mais frágil; a regra de texto da caixa (R2-N5) reduz a ambiguidade, mas só os testes de componente do passo 23 e os smokes migrados mostram laço de efeitos ou texto apagado.
- `InspecionarAtor` (R2-W5) e `ResolverAtor` precisam concordar nos três casos; o teste do 13a cobre os três, mas a equivalência entre os dois só é provada na integração do passo 18.
- O número de documentos de produção afetados e a distribuição de países inferidos continuam aparecendo só no dry-run real.

### Veredito
Aprovado

---

## Round 1 — 2026-11-28

**Resumo:** O desenho se sustenta (struct `DerivarContato` como fonte única, chave reversa com range de prefixo sem composite, omnibar decidida no servidor, migração por documento em transação). Os problemas estão na verificação contra o código. (1) O renome do ator sintético esqueceu o segundo lugar que reconhece o ator pelo nome: a exclusão em `CarregarCatalogo`. (2) O dry-run chamaria `ResolverAtor`, que escreve, e poderia criar uma Pessoa em produção numa simulação. (3) O smoke principal semearia a Pessoa com `seedPessoa`, que não grava nenhuma chave derivada, então a busca nunca a acharia. Além disso: superfícies de exibição e mocks de teste não listados, dois smokes fora da lista, uma ordem de rollout incompatível com o pipeline (backend e frontend saem juntos), e uma comparação de "sujo" que dispara em dado não migrado. Lentes sem achado: CORS/config/env (nada muda, conferido), `firestore.rules`/índices (range em campo único, AD-038, nada a mudar), região, `adapter-static`/SSR, permissão antes de I/O (`requireCatalogo` continua primeiro em `SearchOmnibar`), vazamento do telefone de filiação (filtro client-side sobre `MembroView`, que já não traz `telefone` ao voluntário). R4 (reparo só de chaves sem audit) é compatível com AD-002: AD-002 exige atomicidade de mutação de negócio + audit, e o STATE já tem precedente de efeito derivado sem entrada própria de audit (cópias de bebidas no `CreateEvento`).

### Herdado da Round 0
Nenhum (rodada 1).

### Blockers (aplicados)
| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|
| R1-B1 | Verificação (símbolos) | `nomeAtorSintetico` é usado também em `importacao/catalogo.go:207` para **excluir** o ator do índice de correspondência. O plano só fazia `legadaMaisAntiga` reconhecer os dois nomes. Com a constante trocada, um ator legado de nome antigo sem o doc de controle entraria no índice e desalinharia o Plano entre ensaio e execução (o motivo do harden R1-N3). | Architect D9 (helper único `ehNomeAtorSintetico`), §Arquivos a modificar (`catalogo.go`), tasks Passo 13a (+ caso em `catalogo_test.go`) |
| R1-B2 | Integridade / AD-011 | `ResolverAtor` escreve nos casos adotar/criar (`gravarAtor`, `bootstrapAtor`). O Passo 13 resolvia o ator antes de olhar o modo, então o dry-run (inclusive `--producao` sem `--aplicar`) podia criar uma Pessoa em produção. | Architect D9 §Dry-run nunca resolve o ator; tasks Passo 13 (+ teste: banco sem ator continua sem ator após dry-run) |
| R1-B3 | Testes (E2E) | `seedPessoa` (`global-setup.ts:232`) grava só `name`/`contact` via REST, sem `nameFold`/`phoneKey`/`phoneKeyRev`. O happy-path 1 ("busca por final no picker") nunca acharia a Pessoa semeada. | Architect §Smoke (helper `seedPessoaBuscavel`, número distintivo `+14165557391`); tasks Passos 38 e 39 |

### Warnings
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R1-W1 | Integridade | `pessoasmerge` tem `snapToPessoa` **local** e grava o tombstone com `PessoaData` inteiro. Sem ler `phoneKeyRev`, toda mesclagem zera o campo na duplicata (mesmo modo de falha do harden R1-B1 com `usernameKey`). | Architect D2; §Arquivos a modificar; tasks Passo 5 |
| R1-W2 | Integridade / concorrência | O contrato de `ResolverAtor` é "chamada com a trava na mão" e a migração não adquire a trava. Mitigação barata e só leitura: `--aplicar` aborta se `importacaoControle/trava` indicar execução do importador. R5-3 (corrida inversa) continua no runbook. | Architect D9 §Trava; tasks Passos 13a (leitor exportado) e 13 (+ teste) |
| R1-W3 | Deploy / CI | A ordem "backend → migração → frontend" é impossível: `deploy.yaml` publica Cloud Run e Hosting juntos, e precisam sair juntos (`?nome=`/`?contato=` removidos). Preview channels de PR para `main` falam com o backend de `test-evinha`. A migração também invalida conferências do importador anteriores a ela (`Catalogo.Digital` inclui `phoneKey`/`nameFold`). | Architect D9 §Ordem de rollout; tasks Passo 17 (runbook) |
| R1-W4 | Correção (cobertura de superfícies) | Duas superfícies que mostram o contato da Pessoa não estavam no plano: `VinculoPessoaControl.svelte` (edição de reserva e linha expandida do Caixa, `identidade-tel` cru) e o formulário de edição de identidade em `agendamentos/+page.svelte`. Ambas estão no escopo de exibição do Analyst. | Architect D7; §Arquivos a modificar; tasks Passos 31b e 31c (novos) |
| R1-W5 | Correção | `membros/pessoas`: "sujo" por `normalizarContato(campo) !== detalhe.contact` abre sujo qualquer Pessoa ainda não migrada (ex.: gravada `416 555 1234`). | Architect D7 (comparar normalizado com normalizado, mesmo critério no payload); tasks Passo 33 |
| R1-W6 | Correção (Analyst §Migração) | O plano regravava sempre que `contact ≠ NormalizarContato(contact)`, o que inclui só-trim de não-telefone. Analyst: só telefone canonizável é regravado; não-telefone fica inalterado. | Architect D9 (R1-W6); tasks Passo 11 (+ vetores `"Recado "`, `" 555-1234"`) |
| R1-W7 | Integridade | A migração não dizia como escreve. Escrever `PessoaData`/`MembroData` inteiros sobrescreveria papéis/vínculos concorrentes (o motivo documentado no comentário de `UpdatePessoa`). | Architect D9 (`tx.Update` de caminhos explícitos); tasks Passo 13 |
| R1-W8 | Testes (E2E) | `auditoria.test.ts` (`getByLabel(/autor/i)`) e `vinculo.test.ts` (`.vinculo-panel input` + `option`) usam o picker e não estavam na lista de 15 smokes. | Architect §Smoke e §Arquivos a modificar (17 arquivos); tasks Passo 54b (novo) |
| R1-W9 | Testes (mocks no-op, item 13) | `vi.mock("$lib/api")` com `searchPessoasByNome`/`ByContato` em `VinculoPessoaControl.test.ts` (com teste que depende do mock, ~linha 136), `AdminUserRow.test.ts`, `AdminUserCard.test.ts` e `PessoaUsuarioCard.test.ts`. Depois do passo 21 o picker chamaria `searchPessoas`, indefinido no mock. | Architect §Arquivos a modificar; tasks Passo 23 |
| R1-W10 | Completude (docs, item 11) | Nenhum passo registrava em `specs/STATE.md` a decisão que supersede o quick fix 2026-09-23 ("o contato cru continua gravado como veio") e BR-AF-AGD-020. Comentários com as rotas/símbolos antigos (`membros/service.go:318`, `membros/service_test.go:343`, `e2e/passes.test.ts`, `e2e/pessoas-merge.test.ts`, `e2e/global-setup.ts`) fariam o grep do gate final falhar sem passo que os limpe. | tasks Passo 55c (novo); Architect §Arquivos a modificar |

### Notes
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R1-N1 | Correção | D5 não dizia se a classificação da omnibar é sobre a entrada baixada para minúsculas (`Maria` × `maria` cairiam em ramos diferentes, porque o username pelado é case-sensitive). | Architect D4 (classifica sobre `ToLower`, como `SearchByContato` hoje) |
| R1-N2 | Correção | Depois de criar pela omnibar, o plano não dizia o que as props recebem. | Architect D6 (props = resposta do backend, já normalizada) |
| R1-N3 | Correção / regressão | `casaNomeOuContato` (passo 20) casa por nome ou dígitos; usado sozinho no Caixa perderia o casamento por substring do contato de hoje (ex.: `@maria`). D8 também não citava `casaNomeOuContato`. | Architect D8; tasks Passo 34 (+ teste de regressão) |
| R1-N4 | Segurança (dado pessoal) | Texto do audit da migração não estava definido; não pode carregar dígitos do telefone. | Architect D9 (textos fixos); tasks Passo 13 |
| R1-N5 | Integridade | Reparo só de chaves: `updatedAt` indefinido. | Architect D9 (não toca `updatedAt`); tasks Passo 13 |
| R1-N6 | Segurança / tooling | Barreiras de `--producao` em simulação × aplicar não estavam separadas; frase do desafio indefinida; frase de `--nuvem` herdada do importador fala de "subir dados reais". | Architect D9; tasks Passos 14 e 17 |
| R1-N7 | Completude (docs) | `caixa.md:46` diz "Busca por nome"; `membros.md` não registra a busca da lista. | tasks Passo 55c |
| R1-N8 | Completude | `contato_test.go` chama `DerivarChavesContato`; `pessoas_integration_test.go` tem 38 chamadas a `SearchByNome`/`SearchByContato` que nenhum passo migrava. | tasks Passos 2 e 9; Architect §Arquivos a modificar |
| R1-N9 | Memória | A memória per-user `project_lancamento_banco_limpo` ("banco limpo antes do lançamento") está desatualizada, como o Analyst já registra. Não é arquivo do spec. | Pulado (fora do escopo de escrita); fica para a sessão principal atualizar |

### Decisões (para o user)
| ID | Severidade | Finding | Opções | Recomendação |
|----|------------|---------|--------|--------------|
| R1-D1 | 🟡 | A omnibar troca o rótulo de todos os pickers por "Buscar pessoa por nome ou telefone". No filtro da Auditoria, o campo hoje se chama "Autor" (`nameLabel="Autor"`), ao lado do campo "Ação"; como o filtro não cria pessoa, "Autor" nunca mais apareceria. O Analyst diz que nenhuma tela consumidora muda. | (a) `AuditFilter` passa `label="Autor"` (uma linha; única tela consumidora que muda); (b) manter o rótulo padrão também na Auditoria (sem mudança de consumidor; o campo perde o "Autor"); (c) o picker usa `nameLabel` como rótulo da caixa sempre que `allowCreate={false}` e o consumidor passou um (sem mudança de consumidor, regra implícita) | (a) — o plano já assume (a) até a resposta. **Decidido pela Liz (2026-11-28): (a)**; aplicado na Round 2 |

### Sobrescreve rodadas anteriores
- nenhuma

### Riscos residuais (não verificáveis offline)
- R2 (sincronização da omnibar com resets do pai) continua sendo o ponto mais frágil do frontend: só os testes de componente do passo 23 e os smokes migrados vão mostrar se há laço de efeitos ou texto apagado durante a digitação.
- O número de documentos de produção afetados e a distribuição de países inferidos só aparecem no dry-run real (R1).
- `Catalogo.Digital` muda depois da migração: confirmar no ensaio em `test-evinha` que o importador recusa conferência antiga com a mensagem esperada, e não com erro confuso.

### Veredito
Blockers corrigidos, verificar na próxima rodada

---
