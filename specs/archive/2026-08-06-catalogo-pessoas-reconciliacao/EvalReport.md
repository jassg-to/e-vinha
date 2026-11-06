# Eval Report: Reconciliação do catálogo de pessoas (P6)

> Fase 5 — avaliação pós-implementação. Rodada depois de o `sdd-codificador` fechar os 40 steps.
> O avaliador semântico teve contexto fresco: sem acesso ao raciocínio do coder, só ao spec e aos
> arquivos em disco.
> Data: 2026-08-06 · commit avaliado: `2ddc4fa` (Fase 4)

## Sensores computacionais

Todos rodados nesta sessão, com os emuladores Firestore/Auth **no ar** — L-011 avisa que a suíte de
backend pula em silêncio sem eles, então a ausência de skips foi verificada explicitamente.

| Check | Resultado |
|-------|-----------|
| Backend `go vet ./...` | ✅ limpo |
| Backend `go test -p 1 ./...` | ✅ todos os pacotes passam |
| Backend — skips sob emulador | ✅ **zero** skips, zero falhas (verificado com `-v` nos 3 pacotes da P6) |
| Backend coverage — `admin` | ✅ 80.2% ≥ 80% |
| Backend coverage — `pessoas` | ✅ 86.1% ≥ 80% |
| Backend coverage — `pessoasmerge` | ✅ 84.6% ≥ 80% |
| Frontend `npm run lint` | ✅ limpo |
| Frontend `npm run check` | ✅ 613 arquivos, 0 erros, 0 warnings |
| Frontend `npm run build` | ✅ sucesso (`adapter-static`) |
| Frontend `vitest` | ✅ 45 arquivos, 472 testes, 100% verde |
| Frontend coverage | ✅ 86.12% stmts / 94.31% branch ≥ 70% (`pessoaDoc.ts` 97.39%, `sessao.ts` 100%) |
| E2E Playwright (stack ao vivo) | ✅ **86/86**, incluindo o cenário central do Analyst |

Coverage dos demais pacotes, não tocados pela P6: `membros` 89.5%, `middleware` 100%, `almoco` 83.6%,
`atendimento` 72.1% (abaixo de 80%, mas pré-existente e fora do escopo desta fatia).

O e2e foi rodado de verdade contra `emulators + api + dev`, não apenas herdado das notas do coder. O
teste `pessoas-merge.test.ts:292` — "sessão aberta + mesclagem em outra sessão → vítima recupera o
acesso sem novo login; ponteiro e vínculo re-apontados no banco" — é o cenário que motiva a fatia
inteira, e passa.

## Avaliação semântica

| Critério | Veredito | Detalhe |
|-----------|----------|---------|
| CONTRACT | ✅ | Todos os arquivos de "Files to Create/Modify" existem e fazem o descrito. `POST /auth/reresolve` registrado em `handler.go:34`, **antes** do `r.Group(RequirePrincipal())` da linha 35 (D6). `residuoPendente` sumiu do wire; `Referencias.Logins` e `MergeResult.Residuo` presentes em Go e TS. |
| BEHAVIOUR | ✅ | Varredura cobre as 4 classes; regra do membro exata (`service.go:599`); `ResolvePrincipal` segue a cadeia e não grava; `SyncUser` e `ReresolveSessao` compartilham `resolverECurar`; escada do SPA e botão da tela de espera conforme D10/D12. |
| EDGE CASES | ⚠️ | As 13 linhas da tabela do Analyst estão implementadas e testadas. Um furo estreito na regra geral "o resíduo é medido, não deduzido" — ver Achado 1. |
| TESTS | ✅ | As asserções que os steps prometem existem de fato, não só os arquivos — ver verificação pontual abaixo. |
| PATTERNS | ✅ | AD-002 respeitado nos três caminhos de escrita; pt-BR em UI e erros; `if (browser)` nos guards reativos; zero escrita direta do cliente no Firestore; leituras antes de escritas nas tx Go. |
| COVERAGE | ✅ | Backend ≥80% nos 3 pacotes da fatia; frontend 86.12% ≥ 70%. |
| NO EXTRAS | ✅ | `git show --stat 2ddc4fa`: 37 arquivos, todos na lista do Architect + irmãos de teste + `frontend/e2e/users.ts` (papel `sessao-viva`, pedido explicitamente pelo Step 37). Nenhuma feature não solicitada. |

### Verificação pontual das asserções prometidas

Steps que fazem alegação forte foram conferidos um a um, porque "o arquivo existe" não é a mesma
coisa que "o teste prova o que o step diz":

- **Step 16** — `pessoas_integration_test.go:423-438` relê `users/{uid}` e o tombstone depois de
  `ResolvePrincipal` e assere que nada mudou. Autorizar não grava: provado, não assumido.
- **Step 23** — `reresolve_integration_test.go:58-61,70-73` assere `LastLoginAt` inalterado **no
  retorno e no documento persistido**. É a razão de o endpoint existir e está coberta nas duas pontas.
- **Step 25** — `service_integration_test.go:411-484` semeia a Pessoa-admin com `uids: []` de
  propósito, de modo que **só** a união do D3.2 possa fazer o `DesvincularLogin` devolver 409. Não é
  tautológico: passa pelo motivo certo, como o R2-W4 exigia.
- **Step 33** — `pessoaDoc.test.ts:187-338` usa `vi.useFakeTimers()` e assere **zero chamadas** antes
  de `advanceTimersByTime(499)`, uma chamada em `+1ms`. Testa espaçamento, não só contagem — que é
  exatamente o defeito do L-010.
- Os quatro arquivos que quebrariam na compilação (`merge_integration_test.go:351`,
  `reconcile_integration_test.go`, `sessao.test.ts`, `pessoaDoc.test.ts`) foram migrados como
  prometido, nos steps donos.

## Achados

### 1. ⚠️ Resíduo medido com falha de query vira zero silencioso — `pessoasmerge/service.go:534-549`

As quatro queries de medição do resíduo, depois do laço do sweep, são guardadas por
`if snaps, err := …; err == nil`. Quando a query em si falha, o corpo do `if` não roda e
`residuo.<Tipo>` fica no zero-value — **indistinguível de "convergiu, resíduo zero"**. O erro não é
logado nem propagado: o `log.Printf` da linha 519 cobre falha de *rodada*, não de *medição*.

O que isso contraria, textualmente:

- Analyst §Regras: *"O resíduo é medido, não deduzido. O número reportado vem de reler o estado
  depois da varredura."* Sob falha de medição, o número é deduzido (default do tipo), não medido.
- Analyst §Edge cases: *"Varredura falha por erro de infraestrutura → resíduo medido pelo estado real
  e reportado; **erro não vira silêncio**."*
- O próprio comentário do código, linhas 531-533, afirma *"nunca inferido"* — o comentário e o código
  discordam entre si.

**Por que ⚠️ e não ❌.** A linha da tabela de edge cases ("varredura falha por erro de
infraestrutura") *está* atendida no caso que ela mais plausivelmente descreve: erro de rodada é
logado (linha 519), o laço quebra, e a medição roda e reporta normalmente. O furo é o sub-caso mais
estreito — a medição ela própria falhar, logo após uma transação bem-sucedida. Nenhum teste o
exercita (forçar falha de query contra o emulador real é caro) e ele não aparece em §Risks & Open
Questions como trade-off aceito, então não é omissão consciente: é ponto cego.

**Consequência operacional, que é o que dá peso ao achado.** A operadora recebe "resíduo zero" quando
a verdade é desconhecida. Para o tipo `logins`, isso significa dizer "tudo certo" enquanto uma
voluntária pode estar trancada fora do app — que é, palavra por palavra, o defeito que o Analyst
abre descrevendo: *"para logins e membros ela reporta silêncio, que é indistinguível de sucesso."*
A P6 fecha esse silêncio no caminho principal e reabre uma fresta dele no caminho de erro.

**Escopo do conserto (informativo — esta fase não conserta):** localizado nas mesmas 16 linhas.
Nenhuma mudança de contrato, schema ou tipo.

> **RESOLVIDO em 2026-08-06, Step 41** (`sdd-codificador`, invocado logo após esta eval). Extraído
> `medirResiduo(ctx, q, tipo, targetID, duplicateID) int` em
> [`pessoasmerge/service.go`](../../backend/internal/pessoasmerge/service.go): a falha de query passa
> a ser **logada** — mesmo padrão e mesmo nível que a falha de *rodada* já usava na linha 519 — em
> vez de engolida. O contrato de wire fica intacto (`MergeResult.Residuo` continua `Referencias`),
> e a limitação residual (o retorno segue 0 em erro, porque 4 ints não conseguem dizer
> "desconhecido") está documentada no comentário da própria função como escolha consciente, não
> descuido: elevar isso a estado no wire é mudança de contrato, logo spec própria. `go vet` +
> `gofmt` limpos, suíte do pacote verde contra o emulador real com zero skips, coverage 84.1%
> (era 84.6% — a queda é exatamente o ramo de erro novo, que não dá para exercitar contra emulador
> real, como esta seção já antecipava).

### Sondagens adversariais sem achado

Investigadas explicitamente e limpas: semântica de saltos de `ResolveChain`/`MaxMergeHops`;
`LastLoginAt` do `resolverECurar` nunca ser `now()`, com `SyncUser` sobrescrevendo depois e
`ReresolveSessao` não tocando; zero escritas **e** zero audit quando nada está obsoleto; contador da
escada do `pessoaDoc` chaveado por `ultimoPessoaIdComFalha` chegando de fato a 3 (em vez de resetar a
cada reattach); `/auth/reresolve` fora do `RequirePrincipal`; ramo `irrecuperavel` no
`(print)/+layout.svelte` (não cai no `{:else}` imprimindo com `roles: {}`); resíduo por tipo e
`logins` no preview renderizados em pt-BR, com destaque próprio para login.

## Veredito

- [ ] **PASS** — todos os critérios ✅
- [x] **PARTIAL PASS** — só ⚠️; arquivável com a lacuna registrada
- [ ] **FAIL** — nenhum ❌ bloqueante

**PARTIAL PASS.** Nenhum bloqueador. Os 40 steps entregaram o que prometeram, as asserções fortes são
reais e não tautológicas, e o cenário central do Analyst passa em e2e ao vivo.

O Achado 1 era uma lacuna real contra uma regra escrita do Analyst, num sub-caso estreito e não
testado. O julgamento ⚠️-em-vez-de-❌ está fundamentado acima e era discutível — se a leitura fosse
que "medido, não deduzido" é invariante duro, o achado viraria ❌ e o veredito, FAIL.

**A questão ficou acadêmica: a dona optou por consertar antes de arquivar.** O Achado 1 foi fechado
no Step 41 (ver o bloco RESOLVIDO acima), pela via que não mexe no contrato. Com ele fechado, os 7
critérios ficam ✅ e a spec está pronta para arquivamento — sem lacuna conhecida pendente.
