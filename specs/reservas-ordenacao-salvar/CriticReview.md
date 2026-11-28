# Critic Review: Reservas do Almoço — ordenação da lista e Salvar/Descartar no topo da edição

> Fase 3 — Stress-test do plano, em rodadas. Rodada mais recente primeiro.

## Round 2 — 2026-11-26

**Resumo:** Esta é a primeira rodada em contexto fresco. A correção R1-B1 confere com o código. `(app)/almoco/+layout.svelte` faz `goto("/")` com `estado === "pronto" && !roles.almoco`, `(app)/+layout.svelte` manda para `/login?redirect=…` e `/espera`, e o `Sessao` de `stores/sessao.ts` tem `estado`/`roles` com os valores que `saidaSemPerguntar` usa. O critério de sessão cobre todos esses casos. Também conferi o que poderia sujar o rascunho sozinho logo depois da carga, e nada suja. O `$effect` de `extraChargeStr` no `ReservaItemsEditor` regrava o mesmo valor em centavos inteiros. O `VinculoPessoaControl` só escreve `pessoaId` a partir do picker, nunca na resolução nem na mesclagem. Então a Q6 ("Salvar sem mudança não grava") e o "Descartar" limpo funcionam como D6 assume. `ReservaCard` exibe `r.name` (via `deriveReservaCardData`), o mesmo campo que o comparador de nome usa. O `{#key $page.params.id}` em `reservas/+layout.svelte` remonta a lista na troca de evento, então o `onMount` relê a ordem salva. O `Dialog` do m3-svelte 5.15.5 repassa `...extra` (logo, `onclose`) e o `role="alertdialog"`. Só `vinculo-editavel.test.ts:260` clica "Salvar" na edição de reserva; os outros "Salvar" do e2e são de outras telas. Nenhum e2e existente depende da ordem de criação da lista: todos localizam por nome.

Os achados são de robustez. O header perdia a saída quando a carga falhava. O cenário 6 assertava um snackbar transitório. E faltava cobertura e2e do caminho "Descartar" limpo e do pé.

Lentes sem achado: **Integridade de dados**, **Segurança**, **Deploy/CI**, **Escopo**, **Paralelização** e **Contradição com decisões**. Não há AD/B ativo contra o plano. O único `localStorage` em `src/lib` é o `theme.ts`, e o prefixo `evinha:` bate.

### Herdado da Round 1
| Item | Resposta do user | Onde corrigido |
|------|------------------|----------------|
| R1-D1 (logout/401/perda de acesso sem perguntar) | Sem resposta ainda. O plano já segue a recomendação (a) | Continua aberta, não bloqueante (Decisões abaixo) |
| R1-D2 (`Pessoa` criada no picker fica no catálogo) | Sem resposta ainda. O plano já segue a recomendação (a) | Continua aberta, não bloqueante (Decisões abaixo) |
| R1-B1 e R1-W1..W5 | n/a: correções aplicadas, conferidas nesta rodada contra o código | Sem mudança |

### Blockers (aplicados)
Nenhum.

### Warnings
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R2-W1 | Correção (UX/regressão) | D5 renderizava os dois botões do header só com `loaded && reserva`, e a seta some. Se a carga cai no `catch` genérico do `onMount` (rede, 500), a tela fica vazia e o header fica sem nenhuma saída. Hoje a seta sempre existe. | Architect.md D5 ("Descartar" do header sempre renderizado; com `seed === null` sai sem diálogo); tasks.md Passo 9 |
| R2-W2 | Testes (e2e) | O cenário 6 assertava o snackbar "Reserva atualizada.", e testing.md §7 registra falha de CI por `expect` de 5s contra o auto-close de 5s. | Architect.md §Smoke cenário 6 (assertar a ordem persistida); tasks.md Passo 11 |
| R2-W3 | Testes (e2e) | Faltavam três coberturas. Nenhum cenário provava "Descartar" sem mudança, que sai sem diálogo. Nenhum usava os botões do pé, que pela Q3 devem ser idênticos aos do topo. E não havia escopo de locator: com "Salvar"/"Descartar" duplicados, o `getByRole` global viola o strict mode do Playwright (o mesmo problema que o Passo 10 corrige no teste antigo). | Architect.md §Smoke (cenário 5 começa com "Descartar" do pé limpo; bullet de locators `header.page-header` / `form` + `exact: true`); tasks.md Passo 11 |

### Notes
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R2-N1 | Testes (e2e) | O cenário 6 só passa se o `updatedAt` gravado pelo PATCH for mais novo que o de Carla no seed. Um seed com instantes no futuro inverteria o resultado. | Architect.md §Smoke (seed no passado); tasks.md Passo 11 |
| R2-N2 | Correção | Com o `onclose` de R1-W1, "Continuar editando" dispara `oncontinuar` duas vezes: no clique e no `close` que vem depois de `open = false`. É inofensivo hoje, mas um efeito colateral futuro nele duplicaria. | Architect.md D8 (`oncontinuar` idempotente, documentado) |
| R2-N3 | Correção (navegador) | O `updatedAt` vem com 6–9 casas de fração. O Vitest (Node/V8) prova o parse; o WebKit do iPhone não é testado (o Playwright roda só Chromium). Se falhar, a ordem degrada e o carimbo some, sem perda de dado. | tasks.md Passo 2 (c) com 6 e 9 casas; Architect.md R10 (risco residual) |
| R2-N4 | Verificação contra o codebase | Conferi símbolos e paths desta rodada: `Sessao`/`SessaoEstado` (`stores/sessao.ts:21,27`), o guard `goto("/")` (`almoco/+layout.svelte`), `{#key}` em `reservas/+layout.svelte`, `PageHeader` (`back-placeholder`, slot `children` com `flex-wrap`), `deriveReservaCardData` (`nome: r.name`), `test:coverage` em `package.json`, as receitas `e2e`/`test-web`/`all` do justfile, a linha 221 de `frontend-svelte.md` §8 (`ReservaCard` / `reserva`) e a linha 15 de `docs/ux/component-inventory.md`. | Nada a corrigir |

### Decisões (para o user)
| ID | Severidade | Finding | Opções | Recomendação |
|----|------------|---------|--------|--------------|
| R1-D1 (herdada) | 🟢 | Logout, sessão expirada, 401 e perda de acesso descartam o rascunho sem perguntar | (a) aceitar; (b) perguntar antes do logout voluntário (mexe no AppBar, amplia o escopo) | **(a)**, que é o que o plano faz. Não bloqueia |
| R1-D2 (herdada) | 🟢 | A `Pessoa` criada no picker da edição fica no catálogo mesmo depois de "Descartar" | (a) aceitar; (b) feature futura de limpeza de `Pessoa` sem vínculo | **(a)**, que é o que o plano faz. Não bloqueia |

### Sobrescreve rodadas anteriores
- D5 (escrito na Fase 2 e mantido na Round 1) dizia que os dois botões do header só aparecem com `loaded && reserva`. Pela R2-W1, isso agora vale só para "Salvar"; "Descartar" aparece sempre. Motivo: com a carga falhada, o header não tinha saída nenhuma.

### Riscos residuais (não verificáveis offline)
- Os da Round 1 continuam valendo: `cancel()` em `popstate` no SvelteKit 2.61.1, o `Dialog` no modo escuro e o aviso nativo em `willUnload`.
- O parse de `updatedAt` com micro/nanossegundos no Safari/iOS (R10). Conferir num iPhone.

### Veredito
Aprovado

---

## Round 1 — 2026-11-26

**Resumo:** O plano é pequeno e bem encaixado: só frontend, reusa `reservaDraftDirty`, o PATCH existente (audit no mesmo batch, AD-002) e o `updatedAt` que toda escrita já grava. O risco real estava na parte nova, a interceptação de saída com `beforeNavigate`. A lista de saídas que passam sem perguntar só olhava URL (`/login`, `/espera`), e o guard do módulo Almoço redireciona para `/` quando a pessoa perde `roles.almoco`. Esse redirect seria cancelado e deixaria um usuário sem acesso preso na tela com o diálogo (R1-B1, corrigido). O resto são ajustes de robustez: sincronização do `<dialog>` por um evento que Safari/iOS mais antigos não disparam, um seed de e2e que apagaria a própria prova de persistência e comandos que não funcionam como escritos na worktree.

Lentes sem achado: **Integridade de dados** (nenhuma escrita nova; Q6 só *remove* uma escrita), **Segurança** (sem endpoint, regra ou dado novo exposto; o localStorage guarda só a preferência de ordem), **Deploy/CI** (sem env, secret, CORS ou rules), **Escopo** (nada além do Analyst; "Nova reserva"/"Dividir" ficam de fora como a Q3 decidiu), **Paralelização** (locks declarados e corretos depois do Passo 8b).

**Limitação desta rodada:** ela rodou na **mesma conversa** que escreveu as Fases 1 e 2, por instrução do operador. Isso contraria a regra de contexto fresco da skill: a autocrítica compartilha os pontos cegos do autor. Por isso o veredito não é *Aprovado*, e a Rodada 2 deve rodar numa sessão nova.

### Herdado da Round 0
Não se aplica (rodada 1).

### Blockers (aplicados)
| ID | Lente | Finding | Onde corrigido |
|----|-------|---------|----------------|
| R1-B1 | Correção / verificação contra o codebase | O `beforeNavigate` de D7 só liberava os destinos `/login` e `/espera`. `frontend/src/routes/(app)/almoco/+layout.svelte` faz `goto("/")` quando `sessao.estado === "pronto" && !roles.almoco`, e esse destino seria cancelado: quem perde o papel com rascunho sujo fica preso na edição com o diálogo. Não dá para liberar `/` por URL, porque o logo/menu também leva a `/` e esse clique deve perguntar. | Architect.md D7 (código e bullet `saidaSemPerguntar`: libera também quando a sessão não está pronta ou não tem `roles.almoco`, com a lista dos cinco disparadores reais e suas linhas); §Arquivos a modificar (`reservaDraft.ts` + testes); §Dependências e §Paralelização; tasks.md **Passo 8b** (novo) e Passo 9 |

### Warnings
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R1-W1 | Correção (navegador) | D8 sincronizava `open` pelo `ontoggle` do `Dialog` do m3-svelte. O evento `toggle` em `<dialog>` é recente, e Safari/iOS mais antigos (o Reservador usa celular) não o disparam. Nesse caso um Esc fecha o `<dialog>` mas `open` fica `true`, e as confirmações seguintes nunca reabrem. Além disso, os botões ficam num `<form method="dialog">` do próprio `Dialog`. | Architect.md D8 (sincronizar pelo evento nativo `close`, repassado por `...extra`; flag para "Descartar" não chamar também `oncontinuar`; `type="button"` justificado); tasks.md Passos 7 e 8 (teste do `close` sem clique) |
| R1-W2 | Testes (e2e) | O seed previa `addInitScript` para limpar a chave do localStorage. Ele roda em toda navegação, inclusive no `page.reload()` do cenário 2, e apagaria a escolha que o cenário quer provar persistida. Os cenários 3–6 também mudam ou dependem do estado (o 6 grava Bruno) e não eram independentes entre si. | Architect.md §Smoke (seed em `beforeEach`, sem `addInitScript`; contexto novo por teste já zera o storage); tasks.md Passo 11 |
| R1-W3 | Tooling | A worktree não tem `frontend/node_modules`, então todo `npm run …` dos passos falharia. A receita `just e2e` não aceita filtro de arquivo ("filtrado" nos Passos 10/11 não executa), e `just test-web` roda Vitest **sem** coverage, mas o Passo 15 o usava para provar o threshold. | tasks.md **Passo 0b** (novo: `npm ci` na worktree); Passos 10 e 11 (`npx playwright test e2e/<arquivo>` com `just all` no ar); Passo 15 (`npm run test:coverage`) |
| R1-W4 | Testes (e2e) | O cenário 4 (voltar do navegador) não dizia como abrir a edição. Com `page.goto` direto, o `goBack` sai do SPA e cai no aviso nativo (`willUnload`), não no diálogo, e o teste falharia pelo motivo errado. | Architect.md §Smoke cenário 4 (abrir pelo clique no card); tasks.md Passo 11 |
| R1-W5 | Encaixe arquitetural | Para tipar a sessão, a função nova importaria `$lib/stores/sessao`, um singleton que liga listeners do Firebase no import (frontend-svelte.md §1). Um import de valor faria o teste puro de `reservaDraft` puxar o Firebase. | tasks.md Passo 8b (`import type { Sessao }` obrigatório, `Pick<Sessao, "estado" \| "roles">`) |

### Notes
| ID | Lente | Finding | Onde corrigido / por que pulado |
|----|-------|---------|---------------------------------|
| R1-N1 | Testes | R8 dizia que os componentes contam para a coverage, mas `vite.config.ts` exclui `src/lib/components/**`. Os testes dos componentes continuam valendo pelo comportamento. | Architect.md R8 |
| R1-N2 | Completude (docs) | A tabela de primitivas de `frontend-svelte.md` §8 lista `ReservaCard` com props `reserva`. Com a prop nova, a tabela fica desatualizada. | Architect.md §Arquivos a modificar; tasks.md Passo 13 |
| R1-N3 | Correção (Q4) | A ressincronização `listReservas()` depois de um 409 de pagamento é uma recarga, então reordena. A reserva pode mudar de lugar logo após o toque nesse caso raro. | Registrado como risco aceito R9 (é justamente a recarga com dados de outra pessoa); sem mudança de comportamento |
| R1-N4 | Verificação contra o codebase | R2 (falso "sujo") conferido em `$lib/reservaItens.ts`: "+1 −1" preserva a posição. Só zerar um item e adicioná-lo de novo o move para o fim (e perde as `notes`). | Architect.md R2 refinado; continua aceito |
| R1-N5 | Contradição com decisões | `specs/STATE.md:356` registra "Sem `localStorage`" para o acordeão do `FundoCaixaPanel`. É decisão local daquela feature, não um AD. Aqui a dona decidiu explicitamente persistir no aparelho (Q1), e não há SSR em jogo (D1 tem `if (!browser)`). | Sem conflito; nada a mudar |
| R1-N6 | Verificação contra o codebase | Símbolos e paths citados conferidos: `PLACEHOLDER_IDENTIDADE_AUSENTE` (`$lib/identidadeReservas.ts:33`, igual ao `orfaoPlaceholder` do backend), `reservaDraftDirty`, `formatDateTimeBR`/`TORONTO_TZ` (`format.ts`), `PageHeader` sem `backHref` (cai no placeholder), `Dialog` do m3-svelte (props `open`/`headline`/`buttons`, `role="alertdialog"`, `...extra` no `<dialog>`), `@sveltejs/kit` 2.61.1 instalado (`beforeNavigate` com `cancel`/`willUnload`), Playwright `workers: 1`, a linha `vinculo-editavel.test.ts:260` e o seed de `divisao.test.ts`. As cores do `Dialog` (`--m3-scheme-*`) existem em `scheme.css`, sem hex. | Nada a corrigir |

### Decisões (para o user)
| ID | Severidade | Finding | Opções | Recomendação |
|----|------------|---------|--------|--------------|
| R1-D1 (= R3 do Architect) | 🟢 | Logout, sessão expirada, 401 e perda de acesso descartam o rascunho sem perguntar. Com R1-B1 a regra ficou explícita e cobre também a perda de `roles.almoco`. | (a) Aceitar: sair sem perguntar nesses casos. (b) Perguntar antes do **logout voluntário** (exige mexer no fluxo de logout do AppBar, fora do escopo atual) | **(a)**: bloquear navegações de sessão prende o usuário; (b) amplia o escopo para o AppBar. **Não bloqueia** a implementação: (a) é o que está no plano. **Respondida pela Liz em 2026-11-28: (a).** |
| R1-D2 (= R4 do Architect) | 🟢 | "Criar pessoa" no `PessoaPicker` da edição grava a `Pessoa` na hora. "Descartar" não a apaga, e ela fica no catálogo sem reserva. | (a) Aceitar (mesmo caso da correção inline de nome já aceito na Fase 1). (b) Pedir uma limpeza futura de `Pessoa` sem vínculo (outra feature) | **(a)**. **Não bloqueia**: o texto do diálogo já avisa que mudanças no cadastro de pessoa ficam. **Respondida pela Liz em 2026-11-28: (a).** |

### Sobrescreve rodadas anteriores
- nenhuma

### Riscos residuais (não verificáveis offline)
- `cancel()` em `popstate` no SvelteKit 2.61.1 restaura a entrada de histórico (R1 do Architect). Provado só no smoke 4, durante a implementação.
- A aparência do `Dialog` no modo escuro (primeiro uso; tokens `--m3-scheme-*` existem, mas ninguém o viu renderizado). Conferir visualmente na Fase 5 ou pela dona.
- O comportamento do aviso nativo (`willUnload`) varia por navegador e não é testável no Playwright de forma confiável. Fica coberto só pelo código.

### Veredito
Blockers corrigidos, verificar na próxima rodada
