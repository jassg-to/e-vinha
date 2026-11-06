# Eval Report: Vínculo editável (P10)

> Fase 5 — Avaliação pós-implementação. Rodado após `sdd-codificador`.
> Avaliador sem acesso ao raciocínio do Coder — contexto fresco.
> Data: 2026-08-18 · Commit avaliado: `9515360` (40 arquivos)

## Sensores computacionais

Nenhuma stack estava de pé no início (portas 8080/9099/5173/8081 todas livres),
então o caminho usado foi o **fallback `emulators:exec`** — ciclo de vida do
emulador todo dele. Nenhuma stack alheia foi derrubada; o `emulators:exec`
descarta o dado ao sair, então não há re-seed do `adm@in` pendente.

| Check | Resultado |
|-------|-----------|
| Backend vet (`go vet ./...`) | ✅ 0 erros |
| Backend tests **sob emulador** (`emulators:exec` + `go test -p 1 -v -cover -count=1 ./...`) | ✅ **675 `--- PASS` / 0 FAIL / 0 SKIP** |
| Integration tests (`TestIntegration_*` efetivamente `--- PASS`, não SKIP) | ✅ **223 `TestIntegration_*`, todos `--- PASS`, nenhum SKIP** |
| Backend coverage (com emulador, por pacote tocado) | ✅ almoco **84.1%**, atendimento **85.9%** (admin 80.2%, membros 89.5%, pessoas 84.1%, pessoasmerge 84.1%, middleware 100%) — todos ≥70% |
| Frontend lint (`prettier --check` + `eslint`) | ✅ 0 erros |
| Frontend svelte-check | ✅ **622 arquivos, 0 erros, 0 warnings** |
| Frontend build (`adapter-static`) | ✅ limpo |
| Frontend tests (vitest) | ✅ **49 arquivos / 517 testes passaram**; `vinculo.ts` 100% de cobertura |
| E2E Playwright (`just e2e-ci`, self-contained) | ✅ **107/107 passaram (1.8m)**, incluindo os 2 happy-paths de **submit** novos |
| Firestore rules/indexes | ✅ n/a — nenhuma mudança (confirmado no diff do commit), conforme Architect.md §Modelo de dados |

**Verificação de honestidade dos sensores.** Os `*_integration_test.go` deste
repo dão `t.Skip` silencioso quando não alcançam o emulador, e `go test` ainda
imprime `ok … coverage: N%`. Rodei com `-v` justamente para descartar esse falso
verde: os 223 `TestIntegration_*` aparecem como `--- PASS` explícito e a contagem
de `--- SKIP` no log inteiro é **zero**. Os 9 casos do Passo 10 e os 7 do Passo 11
foram conferidos nominalmente no log, um a um.

> **Nota de contagem (não é defeito):** o `status.json` do Coder afirma "627 PASS".
> Medi **675** linhas `--- PASS`, provavelmente por contar subtests que a contagem
> dele agregava. Divergência de método de contagem, não de resultado — em ambas as
> leituras: 0 FAIL, 0 SKIP.

## Avaliação semântica

| Critério | Veredito | Detalhe |
|----------|----------|---------|
| CONTRATO | ✅ | Os 7 arquivos de `§Arquivos a criar` existem; os 8 backend + 10 frontend + 3 docs de `§Arquivos a modificar` foram todos tocados. Nenhuma rota nova (confirmado: o diff não toca `httpapi`/`cmd`), nenhuma coleção, nenhum index, nenhuma rule — exatamente o que o Architect prometeu. |
| COMPORTAMENTO | ✅ | Os 11 comportamentos da reserva e os 7 do agendamento estão no código e pinados por integration test. Os três estados do PATCH, a resolução de cadeia na escrita, o 409 condicional e o re-join de `name`/`phone` conferidos linha a linha. |
| EDGE CASES | ✅ | Os 13 edge cases do Analyst têm cobertura. Destaques verificados: omissão preserva (`TestIntegration_ReservaVinculo_OmissaoPreservaSemAuditDePessoa`), tombstone → canônica, 400 sem gravar nada, troca para a mesma Pessoa sem audit espúrio, trava tem precedência sobre validação de pessoa (pinada **nos dois sentidos**, 403 e 400). |
| TESTS | ⚠️ | Cobertura e execução exemplares (ver Finding 2 para a única ressalva). Testes de service rodam com **cliente `nil`** de verdade — ex. `atendimento/service_test.go` `NewService(nil)`, de modo que qualquer I/O prematuro panicaria. Integration em arquivos `*_integration_test.go` separados. Ramos de erro cobertos. |
| PADRÕES | ⚠️ | handler/service/types respeitado; permissão **antes** de qualquer I/O (`requireAlmoco` e `requireAtendimento` são a 1ª instrução dos dois Update); `actorUID` vem do `Principal`, nunca do body; AD-002 satisfeito (mutação + `tx.Create` do audit no mesmo `RunTransaction`); AD-003 (`json.RawMessage`) aplicado; AD-005 preservado (nenhum `goto` reativo novo). Ressalva documental em Finding 1. |
| SEGURANÇA | ✅ | Nenhuma rota nova a proteger; as tocadas seguem sob o `authMW` existente. Body validado (JSON inválido → 400 pré-I/O nos dois módulos). A **restrição posicional** do Passo 7 foi respeitada — a resolução de cadeia está **abaixo** do gate de trava (`atendimento/service.go:772-797` vs. gate em `:764`), então um `pessoaId` inexistente num agendamento travado devolve 403 e **não vaza a existência do id**. Nenhum token/credencial em log. |
| CONFIG | ✅ | Nenhuma env var nova, nenhum secret, nenhuma mudança de CORS ou workflow — conforme `tasks.md §Camada: Config / deploy` ("sem passos"). Confirmado no diff: `backend/.env.example` e `.github/` intocados. |
| NO EXTRAS | ✅ | Os 40 arquivos do commit mapeiam 1:1 nas listas do Architect + docs/estado. O único arquivo fora da lista literal é `frontend/src/lib/vinculoMensagens.test.ts`, **explicitamente autorizado** pelo Passo 12b ("`reservaCard.test.ts` ou test novo em `src/lib/`"). Nenhum scope creep. |
| E2E | ✅ | `frontend/e2e/vinculo-editavel.test.ts` entrega a matriz de guarda (11 casos) **e** os 2 happy-paths de mutação real: preenche form → submete → **reabre e asserta persistência**. Não é smoke só-navegação. Contrato de fixture respeitado: usa `clearNonFixturePessoas`, nunca `clearCollection` cru em `pessoas`, não muta Pessoa `pessoa-*`. Usa `toHaveCount(0)` nas asserções negativas, evitando a armadilha de strict-mode do L-006. |

## Findings

Nenhum ❌. Dois ⚠️, ambos de **documentação/rede de segurança**, nenhum de
comportamento — o produto faz o que o Analyst e o Architect prometeram.

### ⚠️ Finding 1 — A condição explícita do Critic sobre a assimetria de tombstone (Risco §1) não foi cumprida no código

O Critic aprovou a opção (a) do Risco §1 **com uma condição textual**
(`Architect.md:408-414`):

> **Condição:** o comentário no código nomeia as duas metades juntas, não só a local.

A condição **não foi atendida**. Cada metade documenta apenas a si mesma:

- `backend/internal/almoco/reserva_service.go:860-862` — `CreateReserva` rejeita o
  tombstone (`"esta pessoa foi mesclada com outra; busque novamente"`) **sem
  comentário nenhum** sobre a assimetria.
- `backend/internal/almoco/reserva_service.go:1044-1049` — `UpdateReserva` explica
  bem a resolução de cadeia local, mas nunca menciona que os caminhos de **criação
  rejeitam** o mesmo id.
- `backend/internal/atendimento/service.go:486` (`CreateAgendamento`) e
  `:772-781` (`UpdateAgendamento`) — mesmo padrão: cada um só nomeia a própria metade.

Confirmado por varredura: `grep -rni "assimetr\|D16" internal/ --include=*.go`
encontra a assimetria nomeada **apenas em arquivos de teste**
(`split_integration_test.go:759` trata de *outra* assimetria — o 409 da divisão),
nunca em código de produção.

**Impacto:** puramente de manutenção, e é exatamente o cenário que o Critic
antecipou — "quem for ler o código daqui a seis meses vai encontrá-la sem
contexto". A segunda metade da condição ("os passos 10 e 11 já pinam os dois lados
por teste") **está cumprida**: `TestIntegration_Reserva_PessoaId_Tombstoned_Retorna400`
(criação rejeita) e `TestIntegration_ReservaVinculo_Tombstone_GravaCanonica`
(edição absorve) passam os dois. O comportamento está correto e travado por teste;
falta só o comentário que cruza as duas metades.

### ⚠️ Finding 2 — A âncora cross-linguagem da mensagem de 409 é tautológica do lado TS, e o ponteiro do lado Go está desatualizado

O Passo 12b existe para impedir que mudar a mensagem de pessoa duplicada desligue o
`OverrideConfirm` do Caixa em silêncio. Metade da rede funciona, metade não:

**(a) O lado Go está genuinamente ancorado.**
`backend/internal/almoco/reserva_service_test.go:738-742` asserta o valor textual da
constante exportada real `MsgPessoaDuplicadaNoEvento`
(`backend/internal/almoco/service.go:47`). Mudar a constante no Go **fica vermelho**.
Como essa é a direção de drift mais provável, a proteção principal existe.

**(b) O lado TS não ancora nada.**
`frontend/src/lib/vinculoMensagens.test.ts:15-23` declara uma **cópia local** da
string e asserta que ela é igual a si mesma:

```ts
const MOTIVO_PESSOA_DUPLICADA =
  "já existe uma reserva vinculada a esta pessoa neste evento";
// …
expect(MOTIVO_PESSOA_DUPLICADA).toBe(
  "já existe uma reserva vinculada a esta pessoa neste evento",
);
```

O teste **não importa** de `caixa/+page.svelte`. Editar a const real em
`frontend/src/routes/(app)/almoco/caixa/+page.svelte:602-603` deixa este teste
**verde**, e os dois `OverrideConfirm` (walk-in e edição inline) desligam em
silêncio — o cenário que o Passo 12b existia para fechar, do lado do frontend.

O próprio arquivo justifica isso (`:9-12`) alegando que a const é local ao
`.svelte` e "não importável em Vitest", e o `tasks.md` do Passo 12b endossa a
premissa ("duas asserções de literal são a única rede possível"). **A premissa é
questionável:** extrair a string para um `src/lib/vinculoMensagens.ts` exportado e
importá-la tanto no `.svelte` quanto no teste daria a âncora real a custo baixo — o
Coder inclusive criou o arquivo `.test.ts` sem criar o `.ts` correspondente. Registro
como achado por ser gap de rede real, notando que o Coder seguiu a letra do plano.

**(c) Ponteiro desatualizado no Go.**
`backend/internal/almoco/reserva_service_test.go:741` instrui o mantenedor:

> `atualize o espelho em frontend/src/lib/vinculo.test.ts (MOTIVO_PESSOA_DUPLICADA)`

O espelho real vive em **`frontend/src/lib/vinculoMensagens.test.ts`**.
`vinculo.test.ts` existe e é plausível, mas contém só os casos de `patchPessoaId` —
então a mensagem de falha manda o mantenedor para o arquivo errado justamente no
momento em que ele precisa do certo.

## Veredito

- [ ] **PASS** — todos os critérios ✅, pronto para arquivar
- [x] **PARTIAL PASS** — apenas ⚠️, arquivar com gaps anotados
- [ ] **FAIL** — um ou mais ❌, items específicos devem voltar pro Coder

**PARTIAL PASS.** 7 critérios ✅, 2 ⚠️ (PADRÕES, TESTS), 0 ❌. Todos os dez
sensores computacionais verdes e **reproduzidos de forma independente** por este
avaliador, não aceitos do `status.json`: backend sob emulador real com 0 skips,
frontend limpo nos quatro gates, e2e 107/107 com submit de verdade nos dois
fluxos novos.

A implementação entrega o que o `Analyst.md` prometeu: o vínculo ficou visível
(badge no card), corrigível (troca nos dois módulos) e adotável (órfã ganha
vínculo), com os dois caminhos explícitos da Q1 legíveis na UI do agendamento.
As armadilhas que o Critic marcou como blocker foram todas evitadas no código —
a restrição posicional do gate de trava, o `onclick={() => salvarEdicao(false)}`
do Svelte 5, o `tx.Get` dentro do read-set, e o guard de `editPessoaId === ""`.

Os dois ⚠️ são de documentação e de rede de teste, não de comportamento; nenhum
bloqueia o arquivamento. Sugestão para a dona: tratar em follow-up (são edições
pequenas — um comentário cruzado nas quatro metades; extrair a string para um
módulo TS exportado; corrigir o ponteiro em `reserva_service_test.go:741`).
