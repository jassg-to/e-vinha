# Eval Report: af-agendamentos-atendente (#8b)

> Fase 5 — Avaliação pós-implementação. Rodado após `sdd-codificador`.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
>
> **Eval retroativo.** A spec foi arquivada em 2026-08-16 (commit `212c5da`) sem
> passar pela Fase 5 — o Passo 16 foi direto do ritual do ledger para o
> `archive/`. Este report foi produzido em 2026-08-16, depois do arquivamento, a
> pedido da dona. Nada foi consertado: o avaliador reporta e para.

## Sensores computacionais

Backend rodado sob `firebase emulators:exec` (caminho de fallback do Passo 2 —
nada estava de pé nas portas 8080/9099/5173, então não havia stack viva para
reusar nem para preservar; o `emulators:exec` geriu o ciclo de vida inteiro).
E2E rodado com `just e2e-ci`, igualmente self-contained.

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`) | ✅ 0 erros |
| Backend tests **sob emulador** (`emulators:exec`) | ✅ todos os pacotes `ok`, 0 falhas |
| Integration tests (`TestIntegration_*` efetivamente `--- PASS`, não SKIP) | ✅ 24/24 `--- PASS` em `atendimento`, **zero SKIP** — incl. os 8 novos da #8b |
| Backend coverage (com emulador, pacote tocado) | ✅ `atendimento` **85,8%** (≥70) |
| Frontend lint | ✅ 0 erros (prettier + eslint) |
| Frontend svelte-check | ✅ 617 arquivos, 0 erros, 0 warnings |
| Frontend build | ✅ limpo (`adapter-static`) |
| Frontend tests (vitest) | ✅ 501/501 em 46 arquivos |
| E2E Playwright (smoke de submit da feature) | ✅ suíte completa **94/94**; `af-atendente.test.ts` reconfirmado isolado **3/3** |
| Firestore rules | ✅ não alteradas (sem coleção nova, conforme o spec); carregam sem erro nas duas subidas do emulador |

Os 8 `TestIntegration_*` novos da mordida, todos `--- PASS`:
`Emergencial_TravaImediataParaTerceiro`, `Trava_EPorPessoaNaoPorLogin`,
`RegularAposFronteira_TerceiroRecebe403`, `SaiDeRealizado_AutoLimpaVoluntarioEfetivo`,
`VoluntarioEfetivoComStatusNaoRealizado_Returns400`, `VoluntarioSemPapelAtendente_Returns400`,
`ListAtendentes_FiltraEOrdena`, `EmergencialComSlotNoPatch_Returns400`.

**Nota de leitura do sensor (contra o falso verde):** a suíte foi rodada com
`-v` e cada `TestIntegration_*` foi conferido como `--- PASS` individualmente —
`ok pkg coverage: N%` sozinho não teria provado nada. A cobertura de 85,8% em
`atendimento` é a cobertura **com** o emulador de pé.

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os arquivos do §Arquivos a criar/modificar existem e implementam o descrito. `agendamentoData()` ([service.go:350-364](../../../backend/internal/atendimento/service.go#L350-L364)) persiste exatamente os **3** campos novos; nomes e `locked` ficam fora, e há teste de integração que varre o documento persistido e falha se qualquer campo derivado aparecer |
| COMPORTAMENTO | ✅ | Toda a seção "Comportamento" do Analyst.md está no código: emergenciais (qualquer data, sem slot, nasce `realizado`, trava imediata), voluntário planejado sem trava, voluntário efetivo com auto-clear, fronteira 00:00 `America/Toronto` de `date+2`, 403 pt-BR, UI ocultando ações |
| EDGE CASES | ⚠️ | Comportamento correto para **toda** a tabela; 3 linhas sem teste dedicado (Findings 1-3) |
| TESTS | ⚠️ | Suíte forte — fronteiras de `isLockedAt` e os dois dias de DST cobertos explicitamente, exatamente o que o §Risco 2 pediu. Mesmas 3 lacunas dos Findings 1-3 |
| PADRÕES | ✅ | Todas as leituras da tx antes de qualquer `tx.Set`/`tx.Create`; `pr.PessoaID` do middleware, nunca do body; audit no mesmo tx; `AgendamentoCard` sem import de store, `atorPessoaId` só por prop |
| SEGURANÇA | ✅ | Rota nova dentro do `r.Group` que aplica `pessoas.RequirePrincipal()`; body validado; sem credencial em log; `firestore.rules` intocado (correto — sem coleção nova) |
| CONFIG | ✅ | Nenhuma env var/secret novo, como o Passo 16 previa. Verificado por `git log --name-only` sobre os commits da #8b: zero toques em `.env.example`, workflows, `firestore.rules` ou `firestore.indexes.json` |
| NO EXTRAS | ✅ | Gancho BR-AF-AGD-009 **inerte**, com o comentário de divergência reescrito ([service.go:29-34](../../../backend/internal/atendimento/service.go#L29-L34)); nada de prescrições de passe, override admin, `onSnapshot` novo ou notificações |
| E2E | ✅ | Smoke de **mutação** real, não navegação. A trava é provada por ausência de ação onde ela apareceria |
| DOCS (Passo 16b) | ✅ | Os 4 greps de aceite do próprio tasks.md retornam o esperado |

## Findings

Nenhum ❌. Três ⚠️, todos da mesma natureza: **lacuna de cobertura de teste, não
comportamento incorreto**. Em cada caso o código foi lido e faz a coisa certa —
o que falta é um teste que fixe a intenção.

### ⚠️ 1 — EDGE CASES / TESTS: emergencial que recebe voluntário efetivo em edição posterior

**Linha do Analyst.md:** *"Emergencial editado depois para receber
`actualVolunteerUid` → trava aplica imediatamente ao gravar — a trava imediata é
propriedade do emergencial, não do momento da criação."*

**Arquivo:** [agendamento_integration_test.go](../../../backend/internal/atendimento/agendamento_integration_test.go)

Todos os testes de emergencial setam o voluntário **já na criação**
(linhas 793, 848). O caso simétrico existe para **regular**
(`TestIntegration_RegularAposFronteira_TerceiroRecebe403`, linha ~897: cria sem
voluntário → PATCH adiciona → trava), mas ali a trava vem da **fronteira de
data**, não da flag `isEmergency`. O caminho "emergencial de hoje, criado sem
voluntário, ganha voluntário por PATCH → trava sem que a fronteira tenha
passado" só é coberto por composição: o unit puro
`TestIsLockedAt_EmergencialTravaImediatamente` prova a função, e o `Update`
recomputa `Locked` chamando a mesma função. Não há teste ponta-a-ponta desse
fluxo.

Código verificado e correto: `UpdateAgendamento` avalia o gate sobre o doc
pré-patch (que ainda não tinha voluntário → passa), e `IsLockedAt` retorna
`true` por `ag.IsEmergency` ([service.go:114-129](../../../backend/internal/atendimento/service.go#L114-L129)).

### ⚠️ 2 — EDGE CASES / TESTS: papel do `actualVolunteer` revogado após a trava

**Linha do Analyst.md:** *"Papel do `actualVolunteer` revogado após a trava →
Registro permanece travado, sem override admin (BR-AF-AGD-016 — aceito
conscientemente)."*

**Arquivo:** [service.go:182-197](../../../backend/internal/atendimento/service.go#L182-L197)

`nomeVoluntarioTx` deliberadamente **não** revalida o papel do voluntário já
gravado — o comentário no código diz isso explicitamente e é o comportamento que
a BR pede. Não existe teste que revogue `roles.atendimento` de uma Pessoa que já
trava um registro e confirme que a trava sobrevive. O teste existente
`TestIntegration_VoluntarioSemPapelAtendente_Returns400` cobre o caso **oposto**
(papel inválido no momento da escrita), que é uma regra diferente.

Esta é a lacuna de maior valor das três: é uma decisão consciente de produto
(sem override admin) apoiada só por um comentário, não por um teste que a fixe
contra regressão futura.

### ⚠️ 3 — EDGE CASES / TESTS: emergencial em data futura

**Linha do Analyst.md:** *"Emergencial em data futura → Aceito (literal
BR-AF-AGD-005: 'qualquer data')."*

**Arquivo:** [service.go:413-422](../../../backend/internal/atendimento/service.go#L413-L422)

O ramo `case p.Emergency` não aplica restrição de intervalo de data — ao
contrário do ramo `p.Walkin` logo abaixo, que tem `walkinWindowFloor`/`today`
(linhas 423-435). O comportamento está correto **por ausência de restrição**.

Cobertura incidental existe, mas é frágil:
`TestIntegration_EmergencialComSlotNoPatch_Returns400` (linha 1109) cria um
emergencial com `wednesdayDate(t)`, que é a próxima quarta-feira — data futura
em **6 de 7 dias**. Numa quarta-feira o helper degenera para hoje e a cobertura
desaparece sem que nada fique vermelho. Não é teste deliberado do edge case, e
depende do dia em que a suíte roda.

## Veredito

- [ ] **PASS** — todos os critérios ✅, pronto para arquivar
- [x] **PARTIAL PASS** — apenas ⚠️, arquivar com gaps anotados
- [ ] **FAIL** — um ou mais ❌, items específicos devem voltar pro Coder

**PARTIAL PASS.** Zero ❌. Todos os 10 sensores computacionais verdes, com os
integration tests confirmados `--- PASS` individualmente (sem falso verde de
skip) e o smoke e2e exercitando submit + persistência de verdade. Os 3 warnings
são lacunas de cobertura para linhas da tabela de edge cases cujo comportamento
em código foi lido e está correto — nenhum é blocker.

A spec **já está arquivada**; este report entra na pasta arquivada como registro.
Os 3 warnings são candidatos naturais a follow-up de teste, não a retrabalho de
implementação.
