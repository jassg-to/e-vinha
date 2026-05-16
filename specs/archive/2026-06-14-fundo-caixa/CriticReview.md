# Critic Review: Fundo de Caixa

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica.
> Round 2 = fresh-eyes adversarial por agente independente (general-purpose, opus).

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco achou **1 blocker** + **1 note** que Round 1 perdeu.
O blocker era arquitetural (reverte a decisão de persistência) — **não aplicado silenciosamente**;
levado à dona do domínio, que decidiu **endpoint dedicado** (segue AD-031). Spec re-arquitetado na
camada de persistência conforme a decisão.

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| B1 | **Contradiz AD-031.** Architect escolheu estender `UpdateEventoPayload` para gravar as contagens, mas AD-031 ([STATE.md:332-336](../STATE.md)) já decidiu o **oposto** para estado intra-dia análogo (walk-in pools): endpoint dedicado `PATCH .../pools`, rejeitando explicitamente "adicionar campos ao `UpdateEventoPayload` — poluiria o payload de preço/data com estado intra-dia". Fundo de caixa é exatamente estado intra-dia; o spec não citava nem refutava AD-031. Custo concreto do reuse: audit genérico `"evento editado"`, indistinguível de edição de preço — ruim para conciliação de caixa. **Decisão da dona do domínio (harden Round 2): endpoint dedicado.** | Architect §Abordagem (reescrita), §Contrato de API (rota `/fundo-caixa` + `FundoCaixaPayload`), §Arquivos a criar/modificar (`fundo_caixa_service.go` + 3 test files + rota no `handler.go`; `UpdateEventoPayload` intocado), §Dependências/Paralelização (Passos 2b/3b), §Checklist; tasks.md Passos 1, 2, 2b, 3, 3b, 4, 6, 10; Delta.md MODIFICADO + ADICIONADO |

### Round 2 Warnings (aplicados)

Nenhum warning material além do blocker.

### Round 2 Notes reconhecidas

| ID | Finding | Tratamento |
|----|---------|-----------|
| N1 | Seed REST de evento em `caixa.test.ts` enumera `updateMask.fieldPaths` campo a campo e não inclui `fundoCaixaInicial`/`fundoCaixaFinal`. Não bloqueia o happy-path (contagem nasce pela UI), mas o Coder não deve assumir que o evento semeado traz contagens. | Anotado em Architect §Smoke e2e ("Nota de seed (Round 2 #2)"). |

### Round 2 — Suposições verificadas verdadeiras

`api.updateEvento(id,payload)`, `updatePools(eventoId,payload)`, `eventoData`/`snapToEvento`
full-replace simétrico (R2 real), `UpdateEvento`+audit em `RunTransaction` (service.go:285/382),
ponteiros opcionais = no-op, `normalizeEvento` trata pools ausentes como `null` (modelo p/ R1),
`RawReserva = Omit<Reserva,"aPagar">` carrega `payments` normalizados, validação pré-I/O testável
com cliente `nil` (`service_test.go`), `clearAllEventos`/Bearer owner no e2e, `firestore.rules`
não exige regra nova (campos no mesmo doc, AD-030), template `pools_*` completo
(`pools_service.go`, `pools_handler_test.go`, `pools_integration_test.go`, rota em `handler.go:34`).

### Round 2 — Riscos residuais (não verificáveis offline)

- `toIntPtr` exato — removido por AD-032 (`snapToEvento` migrou pools p/ `toFloat64Ptr`); o novo
  `toDenomPtr` usa `toInt` por chave. Confirmar no runtime do Coder.
- Layout m3-svelte para 10×2 inputs numéricos no desktop — decisão de UI do Coder (m3-svelte).

---

## Round 1 (autocrítica) — findings

Escopo Medium → Round 1 leve, aterrado no código real (`service.go`, `types.go`, `caixa/+page.svelte`,
`realtime/evento.ts`, `api.ts`, `realtime/reservas.ts`). Achou 2 warnings materiais + notes; todas
aplicadas.

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| W1 | **Denominação→centavos duplicada** em Go `Total()` e TS `DENOMINACOES` — fonte de verdade paralela, divergência silenciosa possível. | Architect §Money: tabela canônica (c100=10000…c005=5). tasks.md Passo 3 (teste Go de `Total()` afere os 10 valores) + Passo 9 (Vitest afere `DENOMINACOES`, espelha o teste Go). |
| W2 | **Draft vs snapshot realtime (clobber).** `FundoCaixaPanel` owna rascunho editável; `subscribeEvento` emite snapshots ao vivo (inclusive de outro dispositivo). Re-semear o draft a cada snapshot sobrescreveria o que o caixa digita (pior caso: salva zeros). Não endereçado no Architect. | Architect §Riscos R5 (semear na montagem/quando não-sujo; sem `$effect` copiando `evento→draft` incondicionalmente; espelha dirty-guard `edSeed`). tasks.md Passo 10. |

### Round 1 Notes (aplicadas)

| ID | Finding | Tratamento |
|----|---------|-----------|
| N1 | `somaDinheiro` consome `reservasRaw` (`RawReserva[]`), não `Reserva[]`. | tasks.md Passo 8: tipar `Pick<Reserva,"payments">[]`. |
| N2 | `ContaDenominacoes.Total()` em Go não é usado em produção (Diferença é client-side); mantido como fonte canônica testada da tabela de centavos. | Mantido; coberto pelo teste de Passo 3. |

### Round 1 — Suposições verificadas verdadeiras

`api.updateEvento` existe com assinatura `(id, payload)`; `UpdateEventoPayload` é o tipo de
edição; `eventoData`/`snapToEvento` são mapas flat full-replace (R2 real); validação pré-I/O com
cliente `nil` é o padrão de teste estabelecido (`TestUpdateEvento_NonPositivePrecoAdulto`);
`reservasRaw` já carrega `payments` normalizados.
