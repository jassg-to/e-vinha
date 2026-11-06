# Critic Review: harness-knowledge (Fase A do LLM Harness)

> Phase 3 — Plan stress-test. Approved before coding begins.

## Summary

A spec é pequena em blast radius (zero código de aplicação, ~13 markdowns novos + 1 edição cirúrgica) e o Architect.md já fez a maior parte do trabalho duro: mapeou cada arquivo à sua fonte canônica, declarou paralelismo seguro, listou explicitamente o que NÃO tocar, e antecipou 10 riscos próprios. A abordagem (extrair sem reescrever, satélites ao redor de CLAUDE.md como centro canônico) é defensável e alinhada com o guia do mentor + bootstrap memory.

Os achados abaixo são quase todos de **fidelidade ao Analyst.md** (numeração de AD que o Analyst especificou na DoD vs. numeração que o Architect escolheu) e pequenas inconsistências de descrição (linhas 3-9 vs 3-10) que não bloqueiam corretude técnica mas vão produzir ruído no Coder ou na Eval. Nenhum risco de segurança, integridade de dados ou regressão de feature — esperado dado que é spec de pura documentação.

---

## Findings

### Correctness

- 🟡 **AD numbering não casa com a DoD literal do Analyst.** Analyst DoD diz: *"AD-007 (phasing do harness) e AD-008 (esta fase concluída) presentes no STATE.md, abrindo caminho para Fases B e C"*. O Architect renumera o phasing AD para **AD-013** (era AD-007 na intenção do Analyst) e **não cria nenhum AD ou Quick Task representando "esta fase concluída"**. A *Behaviour* do Analyst dá discrição ao Architect sobre "número final e ordenamento", mas a DoD é literal e fica insatisfeita como escrita.
  - **Implicação:** sdd-avaliador vai falhar checando "AD-008 (esta fase concluída)" porque não existe.
  - **Mitigação possível (a critério do Architect):** ou (a) renumerar para colocar phasing em AD-007 e adicionar AD-008 = "Fase A concluída em 2026-05-23" sob seção própria, ou (b) declarar explicitamente no Architect.md que a DoD do Analyst está superseded com justificativa e adicionar uma Quick Task em STATE.md marcando Fase A concluída (T16 expandido).

- 🟢 **"Esta fase concluída" não tem casa óbvia.** Mesmo que o Architect classifique como Quick Task em vez de AD, a Quick Task entry só pode ser escrita *depois* de T15 passar. T16 só toca status.json. Não há step explícito que adicione a linha de Quick Task em STATE.md. Considerar: T16 também appendar uma linha à seção `Quick Tasks Completed` de STATE.md ("2026-05-23 — Fase A do harness concluída (specs/harness-knowledge/)").

### Architecture Fit

- ✓ **Sem código de aplicação.** Padrões FastAPI/SQLAlchemy/Angular do template-base do skill não se aplicam — o Architect.md acertadamente substituiu seções por equivalentes documentação (Content Layout, Source Mapping, Cross-references) e isso está justificado no preâmbulo.
- ✓ **CLAUDE.md como ponte preservada.** Edit cirúrgica de 5 linhas, zero deleção. Alinha com Analyst Rule "Sem deleção do CLAUDE.md".
- ✓ **Anti-patterns vazio é intencional** e ecoa a filosofia do guia ("só forjado em batalha").

### Data Integrity

- ✓ **N/A** — não há banco, mutação, transação. Nenhuma migration, nenhum estado compartilhado.

### Security

- ✓ **N/A** — nenhuma rota nova, nenhum input externo, nenhum token/secret manipulado. Os runbooks documentam comandos `gcloud`/console-clicks que já são manualmente operados por Liz.
- 🟢 **`.env.development.local` no LOCAL_DEV.md já é gitignored** (per CLAUDE.md "Variáveis de ambiente do frontend"); T13 cita os 6 vars `VITE_FIREBASE_*` mas não diz "valores reais ficam fora do repo". Adicionar uma frase explícita no runbook ("nunca commitar este arquivo; use secrets do GitHub para CI") fortalece a procedure sem custar nada.

### Testing

- ✓ **N/A para testes de aplicação.** A "validação" desta spec é T15 (DoD checklist), o que é apropriado pra docs.
- 🟢 **T15 não verifica conteúdo, só estrutura.** Checks são `grep -c "^### AD-"` (conta ADs), `wc -l` (caps de linha), `git diff --name-only` (arquivos tocados). Nenhum check valida que os cross-refs internos batem (e.g., `firebase.md` cita AD-002 — STATE.md tem AD-002 falando de batch atômico? Em teoria sim per Source Mapping, mas T15 não verifica). Adicionar um grep de sanidade do tipo `grep -r 'AD-0[0-9][0-9]' .claude/conventions/ | sort -u` cruzado com ADs reais em STATE.md aumenta confiança. Não é blocker — fail mode é cross-ref pendurado, que é detectável manualmente depois.

### Parallelisation Safety

- ✓ **File locks limpos.** T01–T13 tocam arquivos disjuntos. T14 é o único toque a CLAUDE.md. T16 é o único toque a status.json. Verificado contra a tabela "Files to Create / Files to Modify".
- ✓ **T14 depende corretamente de T01–T13** (os pointers só fazem sentido se os destinos existem) — o Architect declara explicitamente.

### Completeness

- 🟡 **Inconsistência de numeração na descrição do edit de CLAUDE.md.** Architect diz: *"Resultado final do blockquote (linhas 3-9 do CLAUDE.md novo)"*, mas o exemplo mostra 8 linhas de blockquote (3 originais + 1 separador + 4 pointers). 5 linhas novas adicionadas a partir da linha 5 → blockquote final vai de linha 3 a linha 10, não 3-9.
  - A aritmética total (250 → 255 linhas) está correta, só o range textual está deslocado em 1.
  - **Implicação:** o Coder pode contar "linhas 3-9" e cortar uma bullet, ou ficar confuso sobre onde inserir. Arrumar uma palavra no Architect ("linhas 3-10") elimina o risco.

- 🟡 **T16 escreve `completed_steps: [1..16]` como shorthand.** O JSON real precisa ser `[1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16]`. Tasks.md usa notação `[1..16]` que não é JSON válido. Coder com leitura literal vai tentar escrever `[1..16]` no arquivo. **Esclarecer no T16 que é shorthand.**

- 🟢 **`See also` ganhou 4 destinos em vez de 3.** Analyst Scope §5: *"~5 linhas apontando para .claude/conventions/, .claude/procedures/, e specs/STATE.md"* — 3 destinos. Architect adiciona `.claude/anti-patterns/` como 4º pointer. É *expansão* coerente (a pasta existe nesta spec) mas tecnicamente extrapola a letra do Analyst. Defensável; só vale registrar como decisão consciente, talvez como note no Architect ("ampliado de 3 para 4 destinos porque anti-patterns/ também é criada nesta fase").

- 🟢 **Cross-platform validation commands.** T15 usa `grep -c`, `wc -l`, `git diff --check`. Verifiquei: o sistema tem `grep`/`wc` via Git Bash (`C:\Program Files\Git\usr\bin\`). Como o Coder pode usar `Bash` tool do harness, os comandos funcionam. **Não é blocker.** Mas o Architect "Risks #9" se preocupa com PS variants em LOCAL_DEV.md sem mencionar este caminho — vale uma nota em T15 dizendo "rodar via Bash tool, não PowerShell" para evitar tentativa errada.

- 🟢 **Trailing newline / encoding check não está em nenhuma task.** Analyst Rule diz "UTF-8 sem BOM, LF". T15 diz "git diff --check" mas isso só pega whitespace errors, não CRLF vs LF se o repo tem `core.autocrlf` setado. Como Liz roda Windows + VS Code, há risco real de CRLF. Adicionar `.gitattributes` ou um check específico (`file .claude/conventions/*.md | grep CRLF` deve ser vazio) fortalece. Não-bloqueante porque a maioria dos editores modernos respeita `.editorconfig`/git settings — mas vale flag.

### Scope

- ✓ **Files NOT Touched explícito e bem feito.** 9 categorias listadas (backend, frontend, workflows, hooks, agents, commands, lefthook, memory, specs paralelas). Cobre o que poderia tentar Coder criativo.
- 🟢 **AD-016 "Permanente"** — Analyst Open Question 5 diz *"Self-hosted explicitamente excluído pelo user. (Aplica em Fase C; AD pré-registrado.)"*. Architect carimba "Permanente" sem o Analyst usar essa palavra. Permanência é uma constraint mais forte que "excluído". Não é tecnicamente errado (decisão do user), só uma palavra que vale verificar com Liz. 🟢
- ✓ **AD-013 documenta Fase B e C pré-registradas** — alinhado com Analyst tabela das 3 fases. ✓

---

## Verdict

- [x] **Approved** — no blockers, proceed to Phase 4 (Coder)
- [ ] **Needs revision** — blockers found, Architect.md must be updated before coding

Aprovado com 2 warnings que valem fix antes do Coder rodar (custo: ~5 linhas de edição no Architect.md/tasks.md) e ~5 notes de baixa prioridade. Nenhum 🔴.

## Required changes (if revision needed)

Não há blockers. Recomendações opcionais (não-bloqueantes) caso o Architect queira polir antes do handoff:

1. **AD numbering vs Analyst DoD** (🟡 Correctness): Decidir entre (a) renumerar AD-013 → AD-007 e seedar um AD-008/Quick Task "Fase A concluída", ou (b) declarar explicitamente no Architect que a DoD literal do Analyst está superseded, com justificativa registrada (bootstrap-era ADs primeiro = ordem cronológica é mais útil que ordem da DoD).

2. **"Linhas 3-9" → "linhas 3-10"** (🟡 Completeness) em Architect.md Source Mapping > "CLAUDE.md cross-ref — texto exato" > linha final ("Resultado final do blockquote (linhas 3-9 do CLAUDE.md novo)"). 8 linhas de blockquote, não 7.

3. **T16 shorthand `[1..16]`** (🟡 Completeness) em tasks.md: trocar por `[1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16]` ou adicionar a frase "(expandir para lista JSON explícita)".

4. **T16 também appendar Quick Task em STATE.md** marcando conclusão de Fase A — fecha o gap da DoD do Analyst e dá ao STATE.md sua primeira entrada real fora do seed.

5. **(opcional 🟢)** T15 ganha um sub-check: `grep -rh 'AD-[0-9][0-9][0-9]' .claude/conventions/ | sort -u` cruzado com ADs em STATE.md — pega cross-refs pendurados.
