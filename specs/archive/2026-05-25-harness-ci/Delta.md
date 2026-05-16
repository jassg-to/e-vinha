# Delta: harness-ci

> Specification delta — o que muda relativo ao sistema atual.
> Esta spec é brownfield: modifica `preview.yaml` (existente desde 2026-05-23) e `LOCAL_DEV.md` (criado na Fase A).

## ADDED

Requisitos inteiramente novos.

- **`lefthook.yaml` na raiz** — não existe hoje; primeiro framework de git hooks locais do projeto. Define um único bloco `pre-push` com 5 hooks (archive-gate mirror, gofmt, go vet, npm run lint, npm run check).
- **Job `archive-gate` em `preview.yaml`** — não existe equivalente em CI hoje. Espelha o hook Phase B (`.claude/hooks/spec-archive-gate.mjs`), mas operando sobre o range de commits do PR (diff base..HEAD) em vez de "modificado na sessão atual".
- **Job `backend` em `preview.yaml`** — `go vet` + `go build` + `go test ./...` rodando em PR. Hoje só rodam em push para `dev`/`main`.
- **Job `frontend` em `preview.yaml`** — `npm run lint` + `npm run check` + `npm test` rodando em PR. Hoje só rodam em push para `dev`/`main`.
- **`.claude/procedures/BRANCH_PROTECTION.md`** — runbook one-time com `gh api` para configurar regras de proteção em `dev` e `main` exigindo os 3 status checks novos. Hoje não há doc canônico de branch protection.
- **`specs/STATE.md` AD-019** — registra decisões de implementação desta fase (mecanismo de install do lefthook, estratégia de concorrência do workflow, mapeamento exato dos status checks).

## MODIFIED

Requisitos que mudam comportamento existente.

- **`preview.yaml` — gating de jobs `build` e `preview`** → adicionar `needs: [archive-gate, backend, frontend]` nesses jobs. **Hoje:** `preview` tem só `needs: build`; nenhum gate prévio. **Depois:** preview/build só rodam se os 3 gates passarem. Em PR com lint quebrado, nem o preview channel é criado.

- **`preview.yaml` — job `cleanup`** → permanece **inalterado** semanticamente (não recebe `needs:` dos novos gates). **Hoje:** roda quando `action == 'closed'`, independente. **Depois:** mesmo comportamento — cleanup roda mesmo se PR foi fechado com gates falhando (garantia: nunca deixar channel órfão).

- **`preview.yaml` — trigger `on: pull_request`** → ganha um campo `concurrency:` no top-level (ou per-job, escolha do Architect) para cancelar runs antigos quando o PR é re-pushado rapidamente. **Hoje:** sem `concurrency`; cada push acumula runs em paralelo. **Depois:** runs antigos são cancelados (exceto `cleanup`, que precisa rodar até o fim mesmo se cancelado em outro lugar).

- **`.claude/procedures/LOCAL_DEV.md`** → ganha seção "Lefthook (Fase C)". **Hoje:** documenta `mise install`, `just emulators`, `just api`, `just dev`, vars críticas. **Depois:** adiciona passo `lefthook install` (cria scripts em `.git/hooks/`) após `mise install`; documenta sintoma se pulado (push de `main` falha em CI por validação não-feita localmente).

- **`mise.toml`** → potencialmente ganha pinning de `lefthook` se Architect optar por mise como mecanismo de instalação. **Hoje:** pina Node, Go, Java Temurin 21. **Depois (condicional):** adiciona `lefthook = "X.Y.Z"`. Se Architect optar por outro mecanismo (npm devDependency, brew, scoop), `mise.toml` não muda.

## REMOVED

Requisitos que deixam de se aplicar.

- Nenhum. Esta fase é puramente aditiva — não remove arquivos, não remove jobs, não remove convenções existentes. A defesa em profundidade entre Fase B (hooks Claude Code) e Fase C (lefthook + CI) é intencional: hooks Phase B protegem dentro da sessão Claude; lefthook protege em qualquer `git push`; CI protege contra `--no-verify` e push via UI/web.
