# Eval Report: Tela de login — identidade da casa e marcador de ambiente

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador (commit `7048237`), 2026-10-09.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco. Revisão semântica feita por agente
> sonnet separado (modo operator), com os achados conferidos no disco pelo avaliador.

## Sensores computacionais

| Check | Resultado |
|-------|-----------|
| Backend vet (go vet) | n/a — nenhum passo de backend em tasks.md |
| Backend tests sob emulador | n/a — idem |
| Integration tests | n/a — idem |
| Backend coverage | n/a — idem |
| Frontend lint (`just lint`) | ✅ prettier + eslint limpos |
| Frontend svelte-check (`just check`) | ✅ 0 erros / 0 warnings (650 arquivos) |
| Frontend build (`just build`) | ✅ limpo; woff2 do Material Symbols (323.74 kB) em `build/_app/immutable/assets/` |
| Frontend tests (vitest, `just test-web`) | ✅ 61 arquivos / 718 testes |
| E2E Playwright, passe `local` (`just e2e` contra o `just all` vivo) | ✅ 166/166, incluindo `e2e/ambiente.test.ts` |
| E2E Playwright, passe `prod` (`just e2e-ci`) | ⚠️ não re-executado: exige as portas 5173/5172 livres, e o `just all` da dona estava de pé (não derrubado, L-004). Substituído por probe (abaixo); a Coder relatou os dois passes verdes (166 + 12) |
| Probe de build real (`vite build` + `vite preview :4199`, Playwright em `/login` 390×844) | ✅ sem `VITE_AMBIENTE` → "Ambiente não identificado", `data-ambiente=desconhecido`, aba `[Não identificado] e-vinha`; `prod` → 0 marcadores, título vazio; `test` → "Ambiente de teste", `[Teste] e-vinha`; `PROD` → desconhecido. Sem rolagem horizontal nem vertical em nenhum |
| Firestore rules | n/a — não tocadas |
| Asset da videira | ✅ sha256 `83eb7eb1…4cb39` confere |
| `.env.production` sem `VITE_AMBIENTE` | ✅ |

Este sensor não tem mutação por desenho (Analyst, *Nota de verificação*): a cobertura equivalente é asserção de DOM sob dois valores de build. O passe `local` foi rodado aqui; o passe `prod` está coberto pelo probe acima e roda no gate de CI (`E2E` de preview.yaml/deploy.yaml).

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ⚠️ | Todos os arquivos de *Arquivos a criar/modificar* existem e implementam D1–D8. Exceção: `.claude/procedures/LOCAL_DEV.md` (E1, E2) |
| COMPORTAMENTO | ✅ | Headline e apoio exatos; 1 elemento decorativo, orbs e kicker removidos; prod sem nó no DOM nem `<title>`; ausente/desconhecido → "Ambiente não identificado"; prefixo da aba; impressão monocromática; sem override em runtime |
| EDGE CASES | ✅ | Build sem a variável, preview, local, espera, splashes (montagem única fora de `{#if}`), folha, prod limpo, safe-area, tema escuro, tela estreita, aba em prod |
| TESTS | ✅ | Resolvedor (9 entradas) + `tituloAba`; render nos 4 ids; contraste 6 pares + pior caso da marca-d'água + `.dark-sub` branco sólido; sentinela (a)–(d) |
| PADRÕES | ✅ | Guards intocados, nenhum store novo, zero hex novo, `VITE_AMBIENTE` lido só em `ambiente.ts`, `<title>` via `tituloAba` |
| SEGURANÇA | ✅ | Sem caminho de mascarar prod (sem window/query param; prop só em teste); comparação exata; sem inferência por hostname/MODE |
| CONFIG | ⚠️ | deploy.yaml (`inputs.environment`), preview.yaml (`test`), `.env.development`, `.env.example`, e2e-ci ENV, artefatos `-prod` corretos. Template PowerShell do LOCAL_DEV.md sem a linha (E2) |
| NO EXTRAS | ✅ | Tudo mapeado em D1–D8 / passos 1–38 |
| E2E | ✅ | `ambiente.test.ts` cobre as linhas 1, 2, 2b, 3, 4, 5, 6, 7; `throw` fora de {local, prod}; segundo passe do `e2e-ci.mjs` com `--output`/`PLAYWRIGHT_HTML_OUTPUT_DIR` próprios, roda mesmo se o primeiro falhar, exit 1 se qualquer um falhar |

## Findings

- **E1 (CONTRATO/CONFIG, ⚠️)** — `.claude/procedures/LOCAL_DEV.md:183-184`: `VITE_AMBIENTE=local` duplicado no template bash de `.env.development.local`. Inofensivo em runtime, errado como documento.
- **E2 (CONFIG, ⚠️)** — `.claude/procedures/LOCAL_DEV.md:197-207` (template PowerShell): não contém `VITE_AMBIENTE=local`. O Passo 30 (marcado `[x]`) e o Architect exigem a linha nos dois templates. Quem segue o template no Windows nativo vê "Ambiente de teste" e o passe `local` do `e2e/ambiente.test.ts` falha.
- **E3 (sensor, ⚠️)** — passe `prod` do `just e2e-ci` não re-executado pelo avaliador (ver Sensores).
- *Observação (sem critério violado):* `ambienteContraste.test.ts:7` `OPACIDADE_MAX_VIDEIRA` é constante independente do CSS; mudar o `opacity` do login não quebra o teste. O spec pede só a constante citada no teste e no comentário do CSS, o que está feito.

## Triagem

| ID | Critério | Finding | Decisão |
|----|----------|---------|---------|
| E1 | CONTRATO/CONFIG | Linha duplicada no template bash do LOCAL_DEV.md | corrigir |
| E2 | CONFIG | Template PowerShell sem `VITE_AMBIENTE=local` (Passo 30 incompleto) | corrigir |
| E3 | Sensor E2E | Passe `prod` não re-executado | aceitar — rodá-lo exigiria derrubar o `just all` da dona (L-004); o probe de build real cobriu os 4 valores em `/login`, a leitura do `e2e-ci.mjs` confere o mecanismo, a Coder relatou verde e o job `E2E` do CI roda os dois passes antes de qualquer deploy |

## Escolhidos para a rodada de correção

Rodada de correção 1. Corrigir **somente**:

1. **E1** — `.claude/procedures/LOCAL_DEV.md:183-184`: remover a linha `VITE_AMBIENTE=local` duplicada do template bash (fica uma).
2. **E2** — `.claude/procedures/LOCAL_DEV.md` template PowerShell (~l.197-207): acrescentar `VITE_AMBIENTE=local`, como no bash.

Depois, `sdd-avaliador` de novo (reavaliação leve: só esses dois itens + `just lint`).

## Veredito

- [x] **PASS** — reavaliação leve após rodada de correção 1 (32b681d): E1 e E2 verificados; E3 aceito (CI roda os dois passes)
- [ ] **PARTIAL PASS** — veredito anterior (cc68263), superado
- [ ] **FAIL** — um ou mais ❌

Push: não elegível nesta rodada (veredito não é PASS completo; além disso o `Analyst.md` não tem seção *Baseline git*, então mesmo um PASS posterior não habilita push por esta fase).

## Reavaliação (rodada de correção 1, 2026-10-09)

- E1 ✅ — `LOCAL_DEV.md` template bash tem uma só `VITE_AMBIENTE=local` (l.183).
- E2 ✅ — template PowerShell tem `VITE_AMBIENTE=local` (l.198).
- `just lint` ✅ (prettier + eslint limpos). Commit 32b681d toca só `LOCAL_DEV.md`; nada mais regrediu. E2E completo não re-executado (só docs mudaram).
- E3 aceito (motivo na Triagem). Veredito final: PASS.
- Push: não realizado — `Analyst.md` sem seção *Baseline git*.
