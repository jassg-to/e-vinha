# Eval Report: af-servicos-mensais (#10)

> Fase 5 — Avaliação pós-implementação. Rodado após `sdd-codificador` (22/22 passos, commits `2d810f3` + `c3b855a`).
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco, sensores **re-executados**, não herdados do relato.
> Data: 2026-08-25.

## Sensores computacionais

Todos re-rodados do zero nesta sessão. A stack não estava de pé (portas 8080/9099/8081/5173 mudas), então o backend rodou pelo **fallback `emulators:exec`** (ciclo de vida todo do CLI, sem derrubar nada de ninguém) e o e2e por `just e2e-ci`, que é self-contained.

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`) | ✅ 0 erros |
| Backend tests **sob emulador** (`emulators:exec` + `EVINHA_REQUIRE_EMULATOR=1`) | ✅ **812 `--- PASS`**, 0 FAIL |
| Integration tests efetivamente `--- PASS` (não SKIP) | ✅ **0 SKIP** em toda a suíte |
| Gancho AGD-009 — os 9 `TestIntegration_Gancho_*` | ✅ **9/9 `--- PASS`** (lista abaixo) |
| Backend coverage (pacotes tocados) | ✅ `atendimento` **77.3%**, `pessoasmerge` **86.5%** (≥70%) |
| `pessoasmerge` re-rodado **sem cache** (`-count=1`) | ✅ 90 `--- PASS`, 0 SKIP, 86.5% |
| Frontend lint | ✅ 0 erros |
| Frontend svelte-check | ✅ 0 erros |
| Frontend build | ✅ limpo |
| Frontend tests (vitest) | ✅ **598/598** (54 arquivos) |
| E2E Playwright (`just e2e-ci`) | ✅ **134/134**, incl. os 6 de `servicos-mensais.test.ts` |
| Firestore indexes | ✅ entrada `servicosMensais` (`tipo` ASC + `periodo` DESC) exata |
| Firestore rules | ✅ **sem mudança** — correto por Q12 (o SPA não lê estas coleções direto) |

Os 9 do gancho, nominalmente:

```
--- PASS: TestIntegration_Gancho_SaiDeRealizado_ComInscricaoVinculada_Returns409
--- PASS: TestIntegration_Gancho_TrocaVoluntarioEfetivo_ComInscricaoVinculada_Returns409
--- PASS: TestIntegration_Gancho_RemocaoViaNull_ComInscricaoVinculada_Returns409
--- PASS: TestIntegration_Gancho_RemocaoViaStringVazia_ComInscricaoVinculada_Returns409
--- PASS: TestIntegration_Gancho_PatchOutroCampo_ComInscricaoVinculada_Permitido
--- PASS: TestIntegration_Gancho_TrocaParaMesmaPessoa_ComInscricaoVinculada_Permitido
--- PASS: TestIntegration_Gancho_CuraDeCaronaPosMesclagem_NaoDispara
--- PASS: TestIntegration_Gancho_LiberacaoAposCancelarInscricao
--- PASS: TestIntegration_Gancho_TrocaVoluntarioESaiDeRealizado_Retorna400NaoQuatroCentoNove
```

O `TestIntegration_CriarInscricao_ConcorrenciaMesmoPeriodoInexistente` (2.72s — tempo compatível com uma repetição real de transação) fecha a premissa **R1**, que o `Architect.md` declarava não aceitar por raciocínio: duas `CriarInscricao` concorrentes no mesmo período inexistente produzem **um** mês e **duas** inscrições.

## O gancho AGD-009 — verificação dedicada

É o item pelo qual a #10 existe, então foi conferido linha a linha em `backend/internal/atendimento/service.go`, não só pelos testes.

**Está ativo.** Posicionamento exatamente como A9 manda:

| Linha | O quê |
|---|---|
| 811 | `statusOriginal := ag.Status` — capturado logo após `snapToAgendamento`, **antes** de qualquer mutação (fecha R3.1) |
| 839 | `canonicalActualVolunteerID` — canônico do voluntário **original**, resolvido no bloco de leituras |
| 856 | gate de trava (403) — o gancho vive **depois** dele (fecha R3.3: não vaza por 403-vs-409) |
| 1043-1044 | os dois predicados |
| 1055-1062 | a consulta condicional + o 409 |
| 1065 | bloco de slot — o gancho vem **antes** dele, como A9 exige |
| 1086 | `tx.Set`, a primeira escrita — recusa aborta a tx inteira, nada é gravado |

Os dois predicados conferem com a tabela dos quatro casos de A9:

```go
saiuDeRealizado  := statusOriginal == StatusRealizado && ag.Status != StatusRealizado
mexeuNoVoluntario := actualPresent && ag.ActualVolunteerPessoaID != canonicalActualVolunteerID
```

`actualPresent` (não `actualSetExplicito`) é o escopo correto — é o que faz a **remoção** via `null`/`""` disparar, que era o furo que R2-F1 nomeou, sem passar a ler a cura de carona pós-mesclagem como troca da operadora (ela roda no ramo `actualPresent == false`). Comparação canônico-contra-canônico preserva "trocar para a mesma Pessoa é no-op". Os 4 casos têm teste, incluindo os 3 negativos.

**Não colide nem duplica com a #9.** Conferido: não existe nenhum segundo bloqueio em `UpdateAgendamento` — `grep` por `CollectionPasses`/`CollectionPrescricoes` em `service.go` não devolve nada, e a única constante de bloqueio é `MsgInscricaoVinculada` (`servicos_types.go:54`), usada num só ponto (`service.go:1061`). O que a #9 tem (`passe_service.go:210`, `prescricao_service.go:468`) são 409 sobre o **estado da prescrição**, não sobre o status do agendamento — outro recurso, outra regra. As duas specs concordavam sobre de quem era a responsabilidade, e o código reflete isso.

**O comentário de *spec divergence* foi removido.** `service.go:29-34` agora descreve o gancho como implementado e aponta onde ele mora. `grep -rn AGD-009` em `docs/`, `backend/`, `.claude/` e `CLAUDE.md` não devolve nenhuma menção a gancho pendente ou inerte.

## Cobertura das BRs SVC-001..018

Conferidas uma a uma contra `docs/business-rules/atendimento-fraterno/servicos-mensais.md` e o código.

| BR | Onde | Veredito |
|---|---|---|
| SVC-001 contador transacional | `inscricao_service.go` (4 caminhos), leitura-modificação-escrita, **nunca** `firestore.Increment` (A4) | ✅ |
| SVC-002 Irradiação soft cap | `inscricao_service.go:169-173` (só AED barra), `excedidoDe` | ✅ + integration |
| SVC-003 AED hard cap | `inscricao_service.go:169-171`, decide sobre o valor **lido** | ✅ + integration |
| SVC-004 redução abaixo dos inscritos | `servico_service.go:513-516`, mensagem informa o mínimo | ✅ + integration |
| SVC-005 auto-criação na mesma tx | `inscricao_service.go:141-191` | ✅ + integration |
| SVC-006 herança de capacidade (Q7) | `queryCapacidadeHerdada` + `capacidadeDeSnaps`, `OrderBy periodo Desc Limit 1`, dentro da tx | ✅ + 2 integration |
| SVC-007 janela 3 + extra | `ListarJanela:394-406`, extra decidido **por período** | ✅ + 3 unit |
| SVC-008 paridade virtual/real | `ServicoMensalPicker.svelte` não usa `celula.virtual` em nada | ✅ + vitest + e2e |
| SVC-009 procedência | `inscricao_service.go:88-99` | ✅ (ver F2) |
| SVC-010 `appointmentId` | nome correto em types, escrita, consulta e gancho | ✅ |
| SVC-011 picker único agrupado | `PeriodoJanela` + picker | ✅ + e2e |
| SVC-012 gancho | ver seção acima | ✅ |
| SVC-013 cancelamento remove registro | `CancelarInscricao` — vaga + delete + audit na mesma tx | ✅ + integration |
| SVC-014 ajuste nos dois sentidos | `servico_service.go:518-529` escreve **os dois** campos (R7) | ✅ + integration |
| SVC-015 criação manual | gate `atendente` antes de I/O, `vagasRestantes = capacidade` | ✅ |
| SVC-016 unicidade (tipo, periodo) | id determinístico + `tx.Create` (nunca `Set`) → 409 | ✅ + integration + concorrência |
| SVC-017 capacidade > 0 | criação `:441` e ajuste `:492`, os dois 400 | ✅ + 3 unit |
| SVC-018 duplicata da mesma Pessoa | `inscricao_service.go:117-127`, canônico contra canônico | ✅ + integration |

Nenhuma BR não coberta.

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ⚠️ | Os 15 arquivos a criar existem e fazem o descrito; as 7 rotas estão montadas dentro do `r.Group(RequirePrincipal)`; tipos, payloads e códigos batem com §Contrato de API campo a campo. Um item prometido pelo `Analyst.md` não chegou à UI — **F1**. |
| COMPORTAMENTO | ✅ | Todos os blocos de §Comportamento têm implementação: disponibilidade/picker, inscrição, administração, cancelamento, gancho, identidade por join vivo. |
| EDGE CASES | ✅ | Conferidos os 20 da tabela do Analyst. Os não-óbvios estão tratados **e** testados: último período virtual não estica a janela; a janela não cresce duas vezes; redução exata para o nº de inscritos é aceita; ajuste para o mesmo valor é no-op sem audit; 400 de precedência vence o 409 do gancho; cura de carona não dispara o gancho. |
| TESTS | ✅ | Unit sem emulador (nil client) para os gates, validações e puros; integration em `*_integration_test.go` separados; ramos de erro cobertos. A premissa R1 tem teste próprio, com o diagnóstico MaxAttempts-vs-unicidade escrito no `t.Fatalf`. |
| PADRÕES | ✅ | handler/service/types respeitados (handler fino, zero `if` de negócio); permissão antes de I/O nos 7 caminhos; audit no **mesmo** `RunTransaction` das 4 mutações (AD-002); `createdBy` é `pr.PessoaID`, nunca uid (AD-041); ordenação do roster em Go, não `OrderBy` (evita o índice-que-passa-no-emulador-e-quebra-em-prod, L-013); `ResolveChainBatch` nas listagens e `Soft` no documento único (R2-F4). |
| SEGURANÇA | ✅ | Rotas privadas dentro do grupo autenticado; dois níveis de gate não colapsados (ler = módulo, escrever = `atendente`), com o e2e provando a linha `atendimento`; body validado antes de montar qualquer path de documento; `firestore.rules` corretamente intocado; nenhum token/credencial em log. |
| CONFIG | ✅ | Nenhuma env var nova. Índice composto declarado, e o `deploy.yaml` já publica `firestore:indexes`. |
| NO EXTRAS | ✅ | Nada além do spec. Os arquivos criados são exatamente os 15 da tabela; os modificados, exatamente os da tabela (menos `MergePessoasPanel.svelte`, que nunca esteve nela — ver F1). |
| E2E | ✅ | `servicos-mensais.test.ts` faz a matriz de 4 roles **e** os 2 happy-paths de **submit real**, com asserção sobre estado **persistido** (releitura independente em outra rota no 1; `page.reload()` + status no 2), idempotente via `Bearer owner`, `pessoaId` do atendente resolvido em runtime. Não é smoke só-navegação. |

## Findings

### F1 — ✅ RESOLVIDO (2026-08-25) — A mesclagem conta as inscrições no backend, mas o painel nunca as mostrava (nem no aviso de resíduo)

**Critério:** CONTRATO · **Arquivo:** `frontend/src/lib/components/pessoas/MergePessoasPanel.svelte`

O `Analyst.md` §Escopo (*Catálogo de pessoas*) promete três coisas: as inscrições *"entram na **contagem de referências exibida antes de mesclar**, são re-apontadas na transação principal e entram na varredura de resíduo"*.

**O backend entrega as três** — `pessoasmerge/types.go:83` (`Referencias.InscricoesServicoMensal`), a entrada em `classesUniformes` (`service.go:276-278`), e os dois integration tests (`TestIntegration_Preview_ContaInscricoesServicoMensal`, `TestIntegration_ReconcileSweep_InscricaoRetardataria_Reaponta`) passam. `frontend/src/lib/types.ts:477` também declara o campo.

**A UI não usa o campo em lugar nenhum.** `grep -rn inscricoesServicoMensal frontend/src/` devolve só `types.ts`. Em concreto:

- **linhas 268-284** — o bloco "Serão re-apontados: …" enumera reservas, agendamentos, membros, logins, voluntários, mesclagens anteriores, prescrições e passes. **Não** inscrições. A operadora não vê quantas inscrições vão ser movidas antes de confirmar — que é literalmente a frase do Analyst.
- **linhas 409-422** — o resumo do que foi re-apontado tem a mesma lacuna.
- **linha 428** — a condição que decide se o **aviso de resíduo** aparece enumera nove classes e omite `residuo.inscricoesServicoMensal`. Consequência: uma mesclagem cujo **único** resíduo seja inscrição não mostra aviso nenhum.

**Não é descuido do Coder.** A tabela §Arquivos a modificar do `Architect.md` nunca listou `MergePessoasPanel.svelte` — o plano escopou a mesclagem só ao backend (Passos 12-15). É omissão de Fase 2 em relação à Fase 1. E já estava rastreada: o `EvalReport.md` da #9 registrou que o gate do painel *"enumera as nove classes (o 10º campo, `inscricoesServicoMensal`, é dívida da #10)"*.

**Risco:** baixo. A mesclagem em si está correta — re-aponta e varre. O que falta é visibilidade: menos informação antes de confirmar, e um aviso de resíduo que não acende num caso de canto. Nenhuma BR SVC-001..018 é violada.

**Resolução (2026-08-25, decisão da dona: corrigir agora):** `MergePessoasPanel.svelte` ganhou o 10º campo nos três lugares, replicando exatamente o padrão já usado por `prescricoes`/`passes` (mesmo estilo de label pt-BR, mesma pluralização condicional): a contagem pré-mesclagem ("Serão re-apontados…", linhas ~268-287), o resumo pós-mesclagem ("Re-apontados…", linhas ~410-428) e — o item que mais pesava — a condição `{#if …}` que decide se o aviso de resíduo aparece, agora incluindo `result.residuo.inscricoesServicoMensal > 0`, com o `<li>` correspondente na lista. Não existia `MergePessoasPanel.test.ts` (nem equivalente) para espelhar os três cenários com testes automatizados — a lacuna foi conferida por leitura, não por asserção. `just web` (lint + `svelte-check` + build) limpo; `just test-web` **598/598** Vitest verde (nenhum teste novo, nenhum quebrado). Nenhuma mudança em backend. Commit `8636968`.

### F2 — ✅ RESOLVIDO (2026-08-25) — O gate de procedência de SVC-009 comparava o voluntário **cru**; agora compara **canônico**, alinhado com o gate de trava e com `GatePodePrescrever` da #9

**Critério:** PADRÕES · **Arquivo:** `backend/internal/atendimento/inscricao_service.go:97`

```go
if pr.PessoaID != ag.ActualVolunteerPessoaID {
    return &HTTPError{Code: http.StatusForbidden, Message: msgNaoEhVoluntarioEfetivo}
}
```

`pr.PessoaID` é sempre canônico (`ResolvePrincipal` segue a cadeia), mas `ag.ActualVolunteerPessoaID` é o valor **persistido**, que pode ser tombstone — é exatamente a premissa que o próprio `Architect.md` §A6b usa para justificar canonicalizar o `pessoaId` do atendido três linhas abaixo (a cura de carona só regrava o campo quando alguém faz um PATCH naquele agendamento).

O contraste está no mesmo pacote: o gate de trava do `UpdateAgendamento` (`service.go:856`) compara `pr.PessoaID != canonicalActualVolunteerID` e traz comentário dizendo por quê — *"um voluntário efetivo cujo registro foi absorvido continua sendo a mesma pessoa"* (F2 da `catalogo-pessoas-consistencia`). O gancho AGD-009 também compara canônico contra canônico. Só este gate não.

**Efeito se acontecer:** a atendente legítima recebe 403 e não consegue encaminhar a partir do próprio atendimento, até alguém dar um PATCH qualquer no agendamento (que cura o campo de carona).

**Atenuantes reais, e por isso ⚠️ e não ❌:**
1. `actualVolunteerPessoaId` **é** classe da mesclagem (`pessoasmerge/service.go:195-197`), então o campo é re-apontado na transação principal — a janela é só o resíduo/retardatário, não o caso comum.
2. É alinhamento **deliberado e comentado** com `GatePodePrescrever` (`prescricao_service.go:187`), a regra irmã da #9 para o mesmo campo, que faz a comparação crua idêntica e passou pela Fase 5 da #9.
3. O `Architect.md` não pediu canonicalização neste gate especificamente (só em A6b, para o `pessoaId` do atendido — que **está** canonicalizado).

Fica registrado como inconsistência a decidir de uma vez para os dois gates irmãos, não como conserto isolado desta mordida.

**Resolução (2026-08-25, decisão da dona: canonicalizado sempre — não cru sempre):** `inscricao_service.go:97` agora resolve `ag.ActualVolunteerPessoaID` via `pessoas.ResolveChainSoft` (mesmo padrão do gate de trava em `service.go:856` e do gancho AGD-009) antes de comparar contra `pr.PessoaID` (já canônico). `GatePodePrescrever` (`prescricao_service.go:179`) da #9 tinha a mesma comparação crua — corrigido junto, mantendo a função PURA: os dois call sites (`ContextoParaPrescrever` e `CriarPrescricao`) canonicalizam `ActualVolunteerPessoaID` numa cópia local do `Agendamento` antes de chamar o gate, em vez de a função ganhar acesso a Firestore. Os quatro gates irmãos (trava, gancho AGD-009, procedência SVC-009, `GatePodePrescrever`) comparam CANÔNICO contra CANÔNICO agora — decisão única, não mais duas implementações divergentes.

Cobertura nova: `TestIntegration_CriarInscricao_AtendenteMescladaContinuaProcedencia` (`servicos_integration_test.go`) e `TestIntegration_CriarPrescricao_AtendenteMescladaContinuaProcedencia` (`passes_integration_test.go`, cobre `ContextoParaPrescrever` e `CriarPrescricao`), espelhando `TestIntegration_VoluntarioCadeia_AtendenteMescladaContinuaTitularDaTrava`: atendente mesclada (tombstone) continua podendo agir sobre o próprio atendimento, resolvida pelo id canônico; terceiro qualquer continua levando 403. Suíte completa re-executada sob emulador (`firebase emulators:exec`, `-count=1`): 0 FAIL, backend `go vet` limpo. Commit: `e0a0cf5`.

## Veredito

- [ ] **PASS**
- [x] **PARTIAL PASS** — **0 ❌**, F1 e F2 ambos resolvidos em follow-up no mesmo dia (2026-08-25). Sensores todos verdes e re-executados. Fica registrado como PARTIAL PASS histórico porque a Fase 5 original rodou com os dois achados ainda abertos — nada bloqueia arquivamento.
- [ ] **FAIL**

O item pelo qual a #10 existe — o gancho **BR-AF-AGD-009/012** — está **ativo, correto no posicionamento e testado nos 4 casos positivos e nos 3 negativos**, sem colisão nem duplicação com a #9.
