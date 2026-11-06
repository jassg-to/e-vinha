# Eval Report: Mise em CI/CD

> Fase 5 — Avaliação pós-implementação. **Re-eval após a rodada de correção 3** (commit 29dfd8d).
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
> Modo operator. Sem fork de revisor semântico nesta re-eval: o delta desde a eval anterior
> (c1699dc → 29dfd8d) é só `scripts/check-dockerfile-go.mjs` + `.test.mjs` + `status.json`/`tasks.md`
> (`git diff --stat c5beea6 HEAD -- .github justfile .claude mise.toml backend frontend` vazio).
> O avaliador leu e sondou o delta direto. A avaliação semântica dos demais critérios é a da eval
> original (c5beea6), e nenhuma mudança de código desde então a invalida.
>
> Histórico: FAIL (E1, c5beea6) → 1944b8f · FAIL (E3/E4, 86e90d3) → 53b3283 · FAIL (E5/E6, c1699dc)
> → 29dfd8d · **esta passada: PARTIAL PASS, só E2 (aceito)**.

## Sensores computacionais

Feature de CI pura: backend, frontend, E2E e rules seguem **n/a** (sem diff em `backend/`,
`frontend/`, `firestore.rules`; Architect §Smoke: "sem smoke e2e").

| Check | Resultado |
|-------|-----------|
| Backend vet/tests/integration/coverage | n/a — `backend/` sem diff |
| Frontend lint/check/build/vitest | n/a — `frontend/` sem diff |
| E2E Playwright | n/a — Architect: config de CI pura, sem smoke |
| Firestore rules | n/a — intocadas |
| `node --test scripts/check-dockerfile-go.test.mjs` (Node 24.13.1) | ✅ 36/36 |
| `just check-go-docker` | ✅ `ok: mise.toml go 1.26.6 ~ Dockerfile golang:1.26-alpine (1.26)`, exit 0 |
| **Mutação: testes atuais contra o guarda anterior** (`git show 53b3283:scripts/check-dockerfile-go.mjs` + test file de HEAD em cópia no scratchpad, repo intocado) | ✅ E5 e E6 (NBSP, VT, FF) **falham** contra o guarda anterior (32 pass / 4 fail) e passam contra o atual. E5b/E6b (regressão de caminho aceito) passam nos dois, como esperado |
| Prettier (`frontend/node_modules/.bin/prettier` `--no-config --single-quote --print-width 100 --check`) nos dois scripts | ✅ "All matched files use Prettier code style!" |
| actionlint / shellcheck / `verify-path.sh` | Herdados da eval original (arquivos sem diff desde então); E2 segue aceito |
| **Sonda adversarial com oráculo** (programa Go sobre `github.com/moby/buildkit` **v0.34.0** `frontend/dockerfile/parser` + `instructions`, mesmo binário da rodada anterior; **61 Dockerfiles** = os 47 da rodada anterior + 14 novos; 1º estágio `golang:1.26-alpine`, 2º `golang:1.27-alpine`, `mise.toml` 1.26.6) | ✅ **0 fail-open.** Nenhum Dockerfile que o BuildKit lê com estágio golang 1.27 passa verde no guarda. 3 falsos positivos, todos falha fechada por desenho (abaixo) |

### Sonda: E5 e E6 re-verificados contra o oráculo

- **E5** (`# foo=bar` + `` # escape=` `` + `FROM \` / `golang:1.27-alpine AS b`): guarda agora falha
  (`diretiva desconhecida "foo" no topo`). Variante com chave alfanumérica (`# foo1=bar`) também falha:
  a regex do guarda não a reconhece como diretiva, encerra a leitura de diretivas como o BuildKit,
  mantém `\` e enxerga o 1.27 (divergência).
- **E6** (`RUN echo hi \` + U+00A0 / `\v` / `\f` antes de `FROM golang:1.27-alpine`): os três falham
  (`escape seguido de espaço não ASCII no fim da linha`). `\` + tab segue concordando com o BuildKit
  (emenda, 1 estágio, guarda ok).

### Sonda: 14 casos novos desta passada (todos sem fail-open)

Mirando o código novo de E5/E6 e os vizinhos dele: linha só com NBSP ou só com VT dentro de continuação
(BuildKit e guarda concordam: emendam, 1 estágio); comentário com NBSP à esquerda dentro da continuação
(concordam); `\` + espaço + NBSP (falha); `\` + NEL U+0085 (falha: `trim()` do JS não remove NEL, então
o guarda não emenda e enxerga o 1.27); `\` + U+2028 (falha); CR solitário como quebra de linha
(concordam: 1 estágio); `\` + CR + espaço + LF (falha); `# escape=` vazio (falha); `# SYNTAX=` maiúsculo
antes de `` # escape=` `` (falha por divergência, crase adotada como no BuildKit); `` # escape=` `` com
`` ` `` + NBSP (falha); e três falsos-positivos candidatos (abaixo).

### Sonda: falsos positivos

- **Dockerfile real (`backend/Dockerfile`)**: ✅ passa. `# syntax=docker/dockerfile:1.7` no topo de um
  Dockerfile real-like: ✅ passa. Comentário de cabeçalho comum (`# Build do backend`): ✅ passa.
- Falham por desenho fail-closed (Analyst l.182 e l.210, sem achado): `FROM alpine:${X}` (imagem com
  `$`, regra de E3); heredoc com `FROM golang:1.27-alpine` **no corpo**; e, novo com E5, **comentário de
  cabeçalho no formato `# chave = valor`** (ex.: `# author = liz`) na 1ª linha, que o guarda agora lê como
  diretiva desconhecida e recusa. O BuildKit o trata como comentário. Realismo baixo neste repo (o
  Dockerfile real não tem cabeçalho assim) e a falha é ruidosa, nomeando a chave. É o comportamento que o
  Analyst prescreve para formato não lido. Observação, não finding.

### Paridade com o BuildKit: vale continuar?

**Não.** A paridade nunca foi o contrato. O contrato (Analyst §Regras l.182, §Edge cases l.210) é
**nunca passar verde sem ter lido**, e o desenho atual chega lá por outro caminho: em vez de imitar o
BuildKit em cada canto, o guarda **recusa** o que é ambíguo (diretiva fora de `syntax`/`escape`/`check`,
escape seguido de espaço não ASCII, imagem com `$`, FROM fora da gramática estrita). As três rodadas de
correção converteram toda divergência achada em falha fechada, e 61 casos dirigidos não acham nova
fresta. As divergências que ainda possam existir estão no território dos caracteres invisíveis e dos
encodings exóticos, que ninguém escreve por acidente num Dockerfile deste projeto. E o propósito do
guarda é pegar **drift acidental** de versão entre `backend/Dockerfile` e `mise.toml` (o incidente de
2026-06-14), não resistir a um Dockerfile construído para enganá-lo. Mais rodadas de caça custariam
complexidade no guarda sem reduzir risco real. Recomendação: parar aqui. Se um Dockerfile futuro
legítimo for recusado, a mensagem já diz onde estender.

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Inalterado; guarda mantém as funções exportadas de D5 |
| COMPORTAMENTO | ✅ | Inalterado; mensagens e exit codes do guarda iguais; Dockerfile real passa |
| EDGE CASES | ✅ | E5 e E6 corrigidos (provados por mutação e pelo oráculo); 0 fail-open em 61 casos |
| TESTS | ✅ | E5, E5b, E6 ×3, E6b presentes; os 4 de falha provados por mutação contra 53b3283 |
| PADRÕES | ✅ | Prettier limpo nos dois scripts |
| SEGURANÇA | ✅ | Inalterado |
| CONFIG | ✅ | Inalterado |
| NO EXTRAS | ✅ | Fix restrito ao guarda e aos testes |
| E2E | ✅ | n/a por decisão do Architect |

## Findings

**E5 — ✅ resolvido** em 29dfd8d. Diretiva fora de `syntax`/`escape`/`check` no topo falha fechado
(`scripts/check-dockerfile-go.mjs` l.63–68). Teste E5 falha contra 53b3283.

**E6 — ✅ resolvido** em 29dfd8d. Só espaço/tab após o escape emenda; escape seguido de outro espaço
Unicode no fim da linha falha fechado (l.80–86). Testes E6 ×3 falham contra 53b3283.

**E2 — ⚠️ sensor actionlint — `preview.yaml` l.27/32/66, SC2086 info.** Inalterado, segue aceito.

## Triagem

| ID | Critério | Finding | Decisão |
|----|----------|---------|---------|
| E1 | EDGE CASES / TESTS | Fail-open com continuação, registry, várias flags | **resolvido** em 1944b8f |
| E2 | sensor actionlint | 3 SC2086 info pré-existentes | **aceitar**: anteriores à feature, fora do escopo, um no job `Secrets` intocável |
| E3 | EDGE CASES / TESTS | Fail-open via `${BASE}`, comentário/linha vazia na continuação, `# escape=` | **resolvido** em 53b3283 |
| E4 | PADRÕES | l.63 fora do estilo prettier | **resolvido** em 53b3283 |
| E5 | EDGE CASES / TESTS | Diretiva desconhecida antes de `# escape=` | **resolvido** em 29dfd8d (mutação + oráculo) |
| E6 | EDGE CASES / TESTS | `\` + NBSP/VT/FF | **resolvido** em 29dfd8d (mutação + oráculo) |

## Escolhidos para a rodada de correção

Rodada 1 (resolvida em 1944b8f): **E1**.

Rodada 2 (resolvida em 53b3283): **E3**, **E4**.

Rodada 3 (resolvida em 29dfd8d): **E5**, **E6**.

Nada a corrigir nesta passada.

## Pendência pós-eval (não conta para o veredito)

**tasks.md Passo 14 — prova em runner real** (decisão da dona, 2026-10-09). Com este veredito, a
Liz faz o push `develop → test` (roda `test.yaml` → `deploy.yaml`). Conferir: `Validate`, `E2E`
e `Deploy` verdes; step do guarda imprimindo `ok: …`; step "Verify mise tools are first on PATH"
mostrando paths do mise em cada job; `E2E` com contagem de testes conferida no log (L-011).
`preview.yaml`: no próximo PR da dona contra `main`, os 5 checks verdes, mesmas conferências.
Links dos runs vão no AD-076. Nenhum workflow rodou em runner até aqui; só verificação local.

## Veredito

- [ ] **PASS**
- [x] **PARTIAL PASS** — 9/9 critérios semânticos ✅; único ⚠️ é E2 (sensor actionlint, pré-existente),
  aceito com motivo registrado. Nada volta ao Coder. Arquivar.
- [ ] **FAIL**
