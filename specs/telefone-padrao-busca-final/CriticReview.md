# Critic Review: Telefone padronizado e busca pelos últimos dígitos

> Fase 3 — Stress-test do plano, em rodadas. Rodada mais recente primeiro.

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
| R1-D1 | 🟡 | A omnibar troca o rótulo de todos os pickers por "Buscar pessoa por nome ou telefone". No filtro da Auditoria, o campo hoje se chama "Autor" (`nameLabel="Autor"`), ao lado do campo "Ação"; como o filtro não cria pessoa, "Autor" nunca mais apareceria. O Analyst diz que nenhuma tela consumidora muda. | (a) `AuditFilter` passa `label="Autor"` (uma linha; única tela consumidora que muda); (b) manter o rótulo padrão também na Auditoria (sem mudança de consumidor; o campo perde o "Autor"); (c) o picker usa `nameLabel` como rótulo da caixa sempre que `allowCreate={false}` e o consumidor passou um (sem mudança de consumidor, regra implícita) | (a) — o plano já assume (a) até a resposta |

### Sobrescreve rodadas anteriores
- nenhuma

### Riscos residuais (não verificáveis offline)
- R2 (sincronização da omnibar com resets do pai) continua sendo o ponto mais frágil do frontend: só os testes de componente do passo 23 e os smokes migrados vão mostrar se há laço de efeitos ou texto apagado durante a digitação.
- O número de documentos de produção afetados e a distribuição de países inferidos só aparecem no dry-run real (R1).
- `Catalogo.Digital` muda depois da migração: confirmar no ensaio em `test-evinha` que o importador recusa conferência antiga com a mensagem esperada, e não com erro confuso.

### Veredito
Blockers corrigidos, verificar na próxima rodada

---
