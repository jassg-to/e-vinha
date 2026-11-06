# Critic Review: Relatório financeiro do Almoço

> Fase 3 — Stress-test do plano, em rodadas. Rodada mais recente primeiro.

## Round 2 — 2026-10-12

**Resumo:** As correções da rodada 1 estão bem aplicadas e coerentes entre `Architect.md` e `tasks.md`: opção-placeholder do `<select>` (R1-B1), `?evento` lido uma vez com estado local como fonte (R1-W1, reconferido em `@sveltejs/kit` `client.js` L2481–2511: `replaceState` grava `page.url.href` antigo em `PAGE_URL_KEY` e só troca `page.state`; num reload real `page.url` vem de `location`, então a persistência no reload continua valendo), `formatToParts` + `h23` (R1-W2, `TORONTO_TZ` existe em `format.ts`), regions por seção (R1-W3), `test:coverage` (R1-W4, script existe em `package.json`), texto preto na impressão (R1-W5), Passo 9b com âncoras reais (`README.md` L19, persona 5 em `user-personas.md` L122, `frontend-svelte.md` L37–41). Reconferidos contra o código: `filterByStatus(Linha[])` com `Linha = Reserva` (tipo de `api.listReservas`), `Evento.fundoCaixa*: ContaDenominacoes | null`, `validPaymentMethods` do Go restrito às 3 formas (nenhum pagamento cai fora das seções e some do total), `aPagar()` Go, vocabulário de `FundoCaixaPanel` L343–360, `resolve_url` sem `<base>` em `app.html`, card do hub com `newTab`, `.folha-link` no `PageHeader` do Caixa, `seedPessoa`/`clearAllEventos`/users `gestao` (= `gestao: admin` + `almoco`). Os achados novos são de precisão do e2e: a estrutura do bloco de fundo (aninhado ou irmão de Dinheiro) estava aberta e, aninhado, `$35.00` aparece duas vezes na region Dinheiro; e o happy-path não exercitava pagamento parcial nem "Chegou? = Sim". Lentes sem achado: Segurança, Integridade de dados, Tooling/env, Deploy/CI, Paralelização (sem arquivo compartilhado entre passos paralelos), Escopo, Contradição com decisões (HEAD = commit da rodada 1, sem drift no codebase; R1 da Liz mantida: A pagar vem do backend).

### Herdado da Round 1
| Item | Resposta do user | Onde corrigido |
|------|------------------|----------------|
| Plano aprovado | Liz aprovou | — |
| R1: A pagar das pendências | Vem do backend (`r.aPagar`) | Já registrado em Architect §Riscos R1; nada a mudar |

### Blockers (aplicados)
| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|
| — | — | Nenhum. | — |

### Warnings
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R2-W1 | Testes (e2e) | Estrutura do bloco de fundo de caixa não fixada. Seguindo o Analyst ("no topo da seção Dinheiro") ele fica dentro da region Dinheiro, que então contém `$35.00` duas vezes (Σ dinheiro = subtotal, por invariante); `getByText("$35.00")` na region dá erro de strict mode, e uma asserção ambígua poderia passar olhando o número errado. | Architect §5 Corpo (fundo = `<section>` aninhada no topo de Dinheiro; asserção de valor por linha); Architect §Smoke (cabeçalho das asserções, item 3); tasks Passos 5 e 8 |
| R2-W2 | Testes (e2e) | Happy-path só tinha reserva quitada (Ana) e reserva sem pagamento (Bruno): o edge case central de conferência "paga parcialmente → aparece na seção da forma **e** nas pendências" e o "Chegou?" = "Sim" não passavam pela página real, e a lista de pendências com uma só linha não testava a ordem. | Architect §Smoke (Pessoa C "Carla Relfin E2E": `adulto×1`, `square 1000`, com check-in; asserções 2 e 4 recalculadas — Square `$25.00`/2, total recebido `$60.00`, pendências Bruno→Carla, total pendente `$40.00`; E-transfer continua vazia para cobrir a seção vazia); tasks Passo 8 |

### Notes
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R2-N1 | Correção (pt-BR) | "Subtotal …: $X (N pagamentos)" sairia "(1 pagamentos)" para uma forma com um pagamento. | Architect §5 Corpo e tasks Passo 5 (plural "0 pagamentos" / "1 pagamento" / "N pagamentos"); asserção 2 do Smoke confere "2 pagamentos" e "0 pagamentos" |
| R2-N2 | Testes (e2e) | O plano não nomeava os ids das Pessoas semeadas; `global-setup.ts` exige que nunca comecem com `pessoa-` (prefixo de fixture). | Architect §Smoke e tasks Passo 8 (`e2e-pessoa-relfin-{ana,bruno,carla}`) |
| R2-N3 | Testes (e2e) | As Pessoas semeadas não são removidas no `afterAll`. | Pulado: mesmo padrão de `folha-takeout.test.ts`; `clearNonFixturePessoas` já limpa ids não-fixture nos arquivos que dependem do catálogo vazio |
| R2-N4 | Correção | A coluna se chama "Telefone" (N2), mas `Pessoa.contact` pode ser username/Instagram/texto livre (`classificarContato`); a folha de takeout chama a coluna de "Contato". | Pulado: rótulo decidido pela Liz em N2, e o valor exibido é o contato como vem (sem perda). Registrado como risco residual |

### Decisões (para o user)
| ID | Severidade | Finding | Opções | Recomendação |
|----|------------|---------|--------|--------------|
| — | — | Nenhuma decisão nova. | — | — |

### Sobrescreve rodadas anteriores
- nenhuma (R2-W2 recalcula os números do Smoke que a rodada 1 não tocou; as asserções 5, 5b e 6 da rodada 1 ficam como estavam)

### Riscos residuais (não verificáveis offline)
- Herdados da rodada 1 (`<select>` com placeholder `disabled` + `value` no Svelte 5; impressão em tema escuro; `emulateMedia` + `toBeHidden`) continuam valendo.
- R2-N4: se aparecer na conferência uma Pessoa com contato não-telefone, o rótulo "Telefone" pode confundir; ajuste de rótulo seria quick task.

### Veredito
Aprovado

---

## Round 1 — 2026-10-12

**Resumo:** Plano sólido e bem ancorado no codebase. Conferidos contra o código: `api.listEventos`/`api.listReservas`, `filterByStatus` (`caixaTable.ts`), `somaDinheiro`/`calcularDiferenca`/`totalConta` (`fundoCaixa.ts`), vocabulário da Diferença em `FundoCaixaPanel.svelte` (L343–360), `PLACEHOLDER_IDENTIDADE_AUSENTE`/`orfaoPlaceholder`, `requireAlmoco` antes de I/O em `ListEventos`/`ListReservas`, normalização `payments: nil → []` no Go (`reserva_service.go:350`, então `payments` nunca chega `null`), `toDenomPtr` (contagem parcial no seed vira zeros), filtro de pagamento zero no split, guards do `(print)`, hub com `newTab`, link do Caixa fora do `{#if evento}`, BR-ALM-CXA-019+ livres e `## Localização` em `caixa.md`. Um blocker de UX no `<select>` nativo (sem opção-placeholder o evento mais recente fica inescolhível). O risco R3 se confirmou de forma concreta: o `replaceState` do SvelteKit 2.61.1 **não** atualiza `page.url`, o que quebraria o Atualizar se o coder re-derivasse o evento da URL. Os demais achados são precisão de teste/e2e e legibilidade da impressão em tema escuro. Lentes sem achado: Segurança (só leitura, guards herdados, `requireAlmoco` antes de I/O), Integridade de dados (sem mutação, sem audit, sem schema/rules/índice), Tooling/env (nenhuma env nova), Deploy/CI (nada), Escopo (sem scope creep; desktop + impressão confere com o Analyst), Contradição com decisões (AD-005, AD-034, AD-074, AD-075 respeitados; nenhum B-NNN ativo).

### Herdado das Fases 1–2 (decisões da Liz no dispatch)
| Item | Resposta do user | Onde corrigido |
|------|------------------|----------------|
| Plano aprovado para o critic | Liz aprovou | — |
| R1: A pagar das pendências | Vem do backend (`r.aPagar`), como no plano; não recalcular no navegador | Architect §Riscos R1 (marcado como decidido) |

### Blockers (aplicados)
| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|
| R1-B1 | Correção | `<select>` nativo sem opção-placeholder: quando não há evento selecionado (nenhum evento ≤ hoje, ou `?evento` desconhecido), o navegador mostra o **primeiro** `<option>` (o evento mais recente) como escolhido; escolher esse mesmo evento não dispara `change`, e o voluntário não consegue abrir o evento mais recente. Viola "permite escolher qualquer evento" e "abrir sem evento selecionado e pedir que se escolha" (Analyst §Seleção de evento). | Architect §5 Seletor (opção `value="" disabled` + `<select>` refletindo o estado); tasks Passo 5 |

### Warnings
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R1-W1 | Verificação (R3) | `replaceState` em `@sveltejs/kit` 2.61.1 (`client.js`) só atualiza `history` e `page.state`; `page.url` continua com a URL da carga. Um Atualizar que re-derivasse o evento de `page.url`/`$page.url` voltaria ao `?evento` original (ou ao padrão), desfazendo a escolha. O texto "A URL guarda a escolha … no Atualizar" induzia esse erro. | Architect §5 (`?evento` lido uma vez no mount; estado `eventoId` é a fonte; Atualizar usa o estado; evento sumido → "Evento não encontrado"; `seq` cobre Atualizar; `encodeURIComponent`); Architect §Riscos R3; Smoke asserção 5b; tasks Passos 5 e 8 |
| R1-W2 | Correção | `formatDateTimeBR` com `hour12: false` pode sair `24:05` à meia-noite em alguns motores ICU, e `format()` em pt-BR insere `", "` entre data e hora (verificado: `12/10/2026, 00:05`), divergindo do `dd/MM/yyyy HH:mm` pedido. | Architect §Arquivos a modificar (`formatToParts` + `hourCycle: "h23"`); tasks Passos 1 e 2 (caso de meia-noite) |
| R1-W3 | Testes (e2e) | "Ana" aparece nas seções Dinheiro e Square, mas não pode aparecer em Pendências. Asserções sem escopo por seção (`getByText`) não distinguem as seções e dariam falso positivo/negativo. O plano não dava às seções nome acessível. | Architect §5 Corpo (`aria-labelledby` em cada seção); Smoke (locators por `getByRole("region", { name })`); tasks Passos 5 e 8 |
| R1-W4 | Testes | Passo 4 exigia coverage ≥ 70, mas `just test-web` é `npx vitest run` sem `--coverage`; o threshold de `vite.config.ts` não seria aplicado. | tasks Passo 4 (`npm run test:coverage`) |
| R1-W5 | Correção (impressão) | `global.css` declara `color-scheme: light dark`; com o tema escuro ativo, o texto usa o token claro e o navegador não imprime fundo: valores quase invisíveis no papel de um relatório financeiro. | Architect §5 (`@media print` com `color: #000; background: #fff` no contêiner, precedente das bordas `#000` da folha); tasks Passo 5 |

### Notes
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R1-N1 | Correção (R4) | Confirmado que `"(pessoa não encontrada)"` ordena antes dos nomes com letra em `localeCompare(…, "pt-BR")`. O Analyst não fixa posição; o topo deixa o caso anômalo visível. Mantido. | Architect §Riscos R4; tasks Passo 4 (teste trava a posição) |
| R1-N2 | Correção (R1) | Fórmulas de `aPagar()` (Go, `reserva_service.go:206`) e `computeAPagarReserva` (TS) conferidas: idênticas hoje. Teste "cruzado" em Vitest pulado: o valor do Go só existiria como fixture escrita à mão e não detectaria divergência real. | Architect §Riscos R1 |
| R1-N3 | Completude (docs) | `docs/business-rules/README.md` descreve `caixa.md` sem o relatório; persona Caixa em `docs/user-personas.md` não lista a conferência. | tasks Passo 9b; Architect §Arquivos a modificar |
| R1-N4 | Completude (convenção) | Primeiro uso de shallow routing (`replaceState`) no repo; `frontend-svelte.md` §1 cita só a folha-takeout no `(print)`. A armadilha do R1-W1 merece registro. | tasks Passo 9b; Architect §Arquivos a modificar |
| R1-N5 | Verificação | A folha de takeout tem o mesmo problema de texto claro na impressão em tema escuro (R1-W5). Fora do escopo desta spec (Delta: nada existente muda). | Pulado; registrado em Riscos residuais |

### Decisões (para o user)
| ID | Severidade | Finding | Opções | Recomendação |
|----|------------|---------|--------|--------------|
| — | — | Nenhuma decisão nova. R1 já decidida pela Liz. | — | — |

### Sobrescreve rodadas anteriores
- nenhuma

### Riscos residuais (não verificáveis offline)
- Comportamento real do `<select>` com opção `disabled` + `value` controlado no Svelte 5: confirmar no e2e (asserção 1 e 5) e manualmente no cenário sem evento ≤ hoje.
- Impressão em tema escuro: confirmar no "Imprimir" do Chrome com o tema escuro ativo que o texto sai preto. A folha de takeout (pré-existente) tem o mesmo gap (R1-N5); vale um quick task separado.
- `page.emulateMedia({ media: "print" })` + `toBeHidden` depende de `.tela-only` estar fora de qualquer `display` inline; confirmar na execução do e2e.

### Veredito
Blockers corrigidos, verificar na próxima rodada
