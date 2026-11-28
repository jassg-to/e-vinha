# Eval Report: Anotação da reserva, nova reserva vazia, vagas "N / M", busca nas Reservas e folha de take-out

> Fase 5 — Avaliação pós-implementação. Rodado após sdd-codificador (commit 8ae1aba).
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco. Revisão semântica feita por um revisor fresco (general-purpose, sonnet) despachado pelo main (modo operator).

## Sensores computacionais

Stack viva (`just all` deixado pela coder) reusada; nada foi derrubado. `adm@in` re-semeado pelo `globalSetup` do Playwright no fim.

| Check | Resultado |
|-------|-----------|
| Backend vet (go vet) | ✅ 0 erros |
| Backend tests **sob emulador** (stack viva, `-count=1 -p 1 -v`, `EVINHA_REQUIRE_EMULATOR=1`) | ✅ 1178 `--- PASS`, 0 FAIL |
| Integration tests (`TestIntegration_*` efetivamente `--- PASS`, não SKIP) | ✅ 0 SKIP; os 6 `TestIntegration_*Anotacao*` e os 2 `TestHandler_*AnotacaoLonga*` PASS |
| Backend coverage (com emulador, por pacote tocado) | ✅ almoco 84.3%, importacao 84.4% |
| Frontend lint (prettier + eslint) | ✅ 0 erros |
| Frontend svelte-check | ✅ 0 erros, 0 warnings (754 arquivos) |
| Frontend build | ✅ limpo |
| Frontend tests (vitest) | ✅ 868/868 (73 arquivos) |
| E2E Playwright (suíte inteira, sob just all) | ✅ 207/209 na rodada completa; as 2 falhas (`atendimento.test.ts:146` e `:199`, "Ninguém marcado para hoje") vieram de resíduo de dados de atendimento deixado pela suíte Go destrutiva rodada logo antes no mesmo emulador (a tela mostrava uma prescrição de passe de "(pessoa não encontrada)"). Fora do escopo da feature (atendimento não foi tocado); `atendimento.test.ts` re-rodado isolado: 18/18. O smoke de submit da feature (`reservas-anotacao-vagas.test.ts`, 8 cenários: criar, editar, dividir, Caixa) passou |
| Firestore rules (carregam no emulator) | ✅ sem mudança (nenhuma coleção nova); emulador no ar com as rules atuais |

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Todos os arquivos de "Arquivos a criar"/"a modificar" presentes e conforme D1–D12 |
| COMPORTAMENTO | ✅ | Chips 3 estados, Nova reserva vazia, anotação nas 6 superfícies + card/Caixa/Folha, busca, Folha com totais inline |
| EDGE CASES | ✅ | Tabela do Analyst conferida linha a linha |
| TESTS | ⚠️ | E1, E2 |
| PADRÕES | ✅ | Validação pré-I/O, audit na transação existente, alvos 44px, tokens `--m3c-*`, pt-BR |
| SEGURANÇA | ✅ | Sem rota/permissão nova; nenhum `{@html}` novo; texto da anotação fora do audit (no código) |
| CONFIG | ✅ | Nenhuma env var nova, como previsto |
| NO EXTRAS | ✅ | Só ajustes de CSS mínimos previstos pelo Architect (Riscos 5 e 6) |
| E2E | ✅ | 8 cenários do Architect §Smoke implementados, seed idempotente com `Bearer owner`, role `almoco`; regressões do Passo 33 aplicadas |

## Findings

- **E1 (TESTS, ⚠️)** — `backend/internal/almoco/reserva_integration_test.go:1593`, `TestIntegration_Reserva_Anotacao_PatchAuditSufixo`. A garantia D4 ("o texto da anotação nunca vai para o audit") é checada com `strings.Contains(audit, "\"b\"")`, com anotação de 1 caractere (`"a"` → `"b"`). O audit nunca formataria o texto entre aspas duplas, então a asserção passaria mesmo se o texto vazasse. O código (`reserva_service.go`, bloco `anotacao != old.Anotacao`) está correto, mas nenhum teste quebra se ele regredir.
- **E2 (TESTS, ⚠️)** — o edge case "500 caracteres + espaços nas pontas = aceito" só é exercitado em unit (`TestNormalizarAnotacao`), não via POST/PATCH.
- Observações sem impacto: `.sr-only` do `AnotacaoField` com `position: absolute` sem ancestral posicionado (sem efeito observável); `.anotacao-linha` do Caixa com `max-width: 28ch` (troca prevista no Risco 5); walk-in com anotação sem cenário e2e próprio (o §Smoke não o lista).

## Triagem

| ID | Critério | Finding | Decisão |
|----|----------|---------|---------|
| E1 | TESTS | Asserção de "texto fora do audit" não pode falhar | corrigir — é a única proteção de teste de uma promessa de privacidade (D4); conserto barato, só no teste. **Resolvido em 479574c** (reavaliação abaixo) |
| E2 | TESTS | 500 + espaços nas pontas só em unit | aceitar — `normalizarAnotacao` é pura e é o único portão; o unit cobre o limite com espaços, a integração (a) prova que Create grava o valor cortado e o handler prova que o 400 de 501 chega pela API. Um teste de API a mais não acrescenta caminho novo |

## Escolhidos para a rodada de correção

Rodada 1 (2026-11-28):

1. **E1** — em `TestIntegration_Reserva_Anotacao_PatchAuditSufixo` (`backend/internal/almoco/reserva_integration_test.go` ~L1580–1595), usar uma anotação nova distintiva (ex.: `"paga o da mãe também"`) e asserir que o detalhe do último audit da reserva **não contém** esse texto (`strings.Contains(a, texto)` → erro), em vez de procurar `"\"b\""`. Ajustar o caso negativo do mesmo teste para a mesma anotação, se necessário. Só o teste muda; o service não. Done: `just test-emu` (ou o equivalente sob o emulador vivo) verde, com o teste `--- PASS`.

## Reavaliação após a rodada de correção 1 (2026-11-28, commit 479574c)

Contexto fresco. O diff de 479574c toca só `backend/internal/almoco/reserva_integration_test.go` (9 linhas; nenhum código de produção). Como o resto da implementação não mudou desde a avaliação semântica acima, a reavaliação se limita ao E1 e aos sensores do que mudou.

**E1 — resolvido.** `TestIntegration_Reserva_Anotacao_PatchAuditSufixo` agora usa a anotação distintiva `textoAnotacao = "paga o da mãe também"` e assere que o detalhe do último audit da reserva **não contém** `"paga o da mãe"` (L1594), independente de formatação ou aspas: se o service passar a gravar o texto no audit, o teste quebra. O sufixo `; anotação alterada` continua asserido (L1591), e o caso negativo usa a mesma anotação com espaços nas pontas (`"  " + textoAnotacao + "  "`), provando que o trim não conta como mudança (L1602–1607). Exatamente o pedido na rodada 1.

**E2** segue aceito, com o motivo registrado na Triagem.

| Sensor (reavaliação) | Resultado |
|-------|-----------|
| Backend vet | ✅ 0 erros |
| Backend tests sob emulador (stack viva reusada, `-count=1 -p 1 -v`, `EVINHA_REQUIRE_EMULATOR=1`) | ✅ 1178 `--- PASS`, 0 SKIP, 0 FAIL; `TestIntegration_Reserva_Anotacao_PatchAuditSufixo` `--- PASS` e os outros 5 `TestIntegration_*Anotacao*` também |
| Coverage | ✅ almoco 84.3%, importacao 84.4% (iguais às da avaliação anterior) |
| E2E | ✅ `reservas-anotacao-vagas.test.ts` 8/8 (o `globalSetup` re-semeou o `adm@in` depois da suíte Go destrutiva). Frontend não mudou desde a avaliação anterior, então lint/check/build/vitest não foram re-rodados |

Stack `just all` viva reusada, nada derrubado.

## Veredito

- [ ] **PASS** — todos os critérios ✅, pronto para arquivar
- [x] **PARTIAL PASS** — E1 resolvido; o único ⚠️ restante (E2) foi aceito com motivo registrado. Nada a corrigir, spec arquivada. Sem push automático (push só em PASS completo)
- [ ] **FAIL** — um ou mais ❌, items específicos devem voltar pro Coder

<details><summary>Veredito da avaliação inicial (8ae1aba)</summary>

PARTIAL PASS. E2 aceito, E1 voltou ao Coder (rodada de correção 1).

</details>
