# Critic Review: Reservas do Almoço — ordenação da lista e Salvar/Descartar no topo da edição

> Fase 3 — Stress-test do plano, em rodadas. Rodada mais recente primeiro.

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
| R1-D1 (= R3 do Architect) | 🟢 | Logout, sessão expirada, 401 e perda de acesso descartam o rascunho sem perguntar. Com R1-B1 a regra ficou explícita e cobre também a perda de `roles.almoco`. | (a) Aceitar: sair sem perguntar nesses casos. (b) Perguntar antes do **logout voluntário** (exige mexer no fluxo de logout do AppBar, fora do escopo atual) | **(a)**: bloquear navegações de sessão prende o usuário; (b) amplia o escopo para o AppBar. **Não bloqueia** a implementação: (a) é o que está no plano |
| R1-D2 (= R4 do Architect) | 🟢 | "Criar pessoa" no `PessoaPicker` da edição grava a `Pessoa` na hora. "Descartar" não a apaga, e ela fica no catálogo sem reserva. | (a) Aceitar (mesmo caso da correção inline de nome já aceito na Fase 1). (b) Pedir uma limpeza futura de `Pessoa` sem vínculo (outra feature) | **(a)**. **Não bloqueia**: o texto do diálogo já avisa que mudanças no cadastro de pessoa ficam |

### Sobrescreve rodadas anteriores
- nenhuma

### Riscos residuais (não verificáveis offline)
- `cancel()` em `popstate` no SvelteKit 2.61.1 restaura a entrada de histórico (R1 do Architect). Provado só no smoke 4, durante a implementação.
- A aparência do `Dialog` no modo escuro (primeiro uso; tokens `--m3-scheme-*` existem, mas ninguém o viu renderizado). Conferir visualmente na Fase 5 ou pela dona.
- O comportamento do aviso nativo (`willUnload`) varia por navegador e não é testável no Playwright de forma confiável. Fica coberto só pelo código.

### Veredito
Blockers corrigidos, verificar na próxima rodada
