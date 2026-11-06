# Tasks: af-servicos-mensais

> Saída da Fase 2 — checklist de implementação.
> Cada passo é atômico: um arquivo, uma mudança, um teste.
> Dependências, paralelização e file locks em [Architect.md](Architect.md).
> **22 passos.**

### Camada: Firestore (rules / indexes)

- [x] **Passo 1:** Acrescentar a `firestore.indexes.json` o índice composto de `servicosMensais` (`tipo` ASC + `periodo` DESC), que serve a herança de capacidade (A8). **Primeiro passo de propósito:** o emulador ignora índices, então a falta dele só aparece em ambiente real. Sem mudança em `firestore.rules` — as duas coleções novas ficam em deny-all, e é o correto (o SPA não as lê direto). _Done: o arquivo valida como JSON e o índice está no array `indexes`._

### Camada: Backend (types/service/handler)

- [x] **Passo 2:** Criar `backend/internal/atendimento/servicos_types.go`: `ServicoMensal`, `InscricaoServicoMensal`, as views (`ServicoMensalCelula`, `PeriodoJanela`, `InscricaoView`), os payloads, as constantes `CollectionServicos`/`CollectionInscricoes` (**exportadas** — `pessoasmerge` importa), os dois tipos de serviço (`"irradiacao"`/`"aed"`, **minúsculos** — entram no id do documento, A3), os defaults de capacidade (Irradiação 3, AED 2), as constantes `entityTypeServicoMensal`/`entityTypeInscricao` do audit (R1-W5) e a **constante exportada da mensagem do gancho AGD-009**. Conferir cada nome novo contra o **pacote inteiro**, não contra o arquivo (A11 — `Collection` já está tomada).
  - ⚠️ Dois campos que parecem supérfluos e não são: o campo de referência ao agendamento chama-se **`appointmentId`** — nunca `agendamentoId` (R1-B1; é o nome de BR-AF-SVC-010 e o que `passes_types.go` já gravou no mesmo pacote), e `InscricaoServicoMensal` tem **`UpdatedAt`** com nota "NÃO REMOVER" (R1-B2; `pessoasmerge` carimba `updatedAt` em toda classe uniforme — sem o campo a inscrição não cabe na tabela).
  - _Done: `go build ./...` limpo; `grep -rn "agendamentoId" backend/internal/atendimento/` não devolve nada._

- [x] **Passo 3:** Em `backend/internal/atendimento/servico_service.go`, os **helpers puros**, sem I/O: `validarTipo`, `validarPeriodo` (formato `YYYY-MM` + recusa de período passado, Q8), `docIDServico(tipo, periodo)`, `periodoAtual(now, loc)`, `janelaPeriodos(atual, ultimoTemInscricao)`, `montarJanela(...)` e os derivados `inscritos`/`lotado`/`excedido`. Recebem o instante por parâmetro, nunca chamam `time.Now()` (R6). _Done: compila; sem referência a `s.fs` neste bloco._

- [x] **Passo 4:** No mesmo arquivo, os métodos com I/O: `ListarJanela`, `CriarServicoMensal`, `AjustarCapacidade`, `ListarInscritosDoServico`, e o par da herança de capacidade — `queryCapacidadeHerdada(fs, tipo)` (devolve só a `firestore.Query`) + `capacidadeDeSnaps(snaps, tipo)` (puro). **Não** assinar com `tx`: as duas chamadoras leem em modos incompatíveis (a auto-criação dentro da tx, o picker fora), e quem decide o modo é o chamador — mesmo padrão de `pessoasmerge.classeReferencia.consulta` (R1-W2/A8). A consulta da janela leva `>=` **e** `<=` (R1-N2). Gate de papel **antes de qualquer leitura**; criação e ajuste commitam mutação + audit na mesma transação (AD-002), com as constantes de `entityType` do Passo 2.
  - `CriarServicoMensal` usa **`tx.Create`, nunca `tx.Set`** (R2-F7): com id determinístico, um `Set` sobre `{tipo}_{periodo}` existente reseta `vagasRestantes` e órfã as inscrições **sem erro**; `Create` falha alto e vira o 409 de SVC-016. `tx.Set` é o hábito do pacote (`UpdateAgendamento` ~L1036), então é o erro natural aqui.
  - No ajuste, escrever **os dois** campos (`capacidade` e `vagasRestantes`) nos dois sentidos (R7); ajustar para o **mesmo valor** é no-op 200 **sem audit** (R2-N3, mesmo predicado do AD-045).
  - `ListarInscritosDoServico` resolve identidade por **`pessoas.ResolveChainBatch`**, não `ResolveChainSoft` (R2-F4): é listagem, e `Soft` aqui é N+1 contra a convenção de todas as listagens do repo. Não acrescentar `OrderBy` à consulta do roster — ordenar em Go (R2-F6).
  - _Done: `go vet ./...` limpo._

- [x] **Passo 5:** Criar `backend/internal/atendimento/inscricao_service.go` com `CriarInscricao`, `CancelarInscricao` e `ListarInscricoesDoAgendamento`.
  - `CriarInscricao` é a transação central. **Gate de papel `atendente` antes de qualquer I/O** (R1-B5 — o Analyst exige o gate de papel para *toda* escrita, inclusive inscrever; a procedência de SVC-009 é uma segunda checagem, depois de ler o agendamento, nunca a primeira). Depois: leituras (agendamento → **cadeia da Pessoa** → mês por id determinístico → duplicata → herança, se o mês não existir) **todas antes de qualquer escrita** (R4).
  - O `pessoaId` gravado é o **canônico**, resolvido por `pessoas.ResolveChainSoft` dentro da tx — nunca o valor cru do agendamento, que pode ser tombstone. A consulta de duplicata compara canônico contra canônico; sem isso a Q6 fura em silêncio e a mesma pessoa queima duas vagas (R1-B4/A6b).
  - Ramo soft/hard cap por tipo; auto-criação do mês na mesma transação, com **`tx.Create`** (R2-F7 — ver Passo 4); contador por **leitura-modificação-escrita, nunca `firestore.Increment`** — com comentário explicando que isso é correção e o que cai junto se mudar (R2/A4).
  - `CancelarInscricao` **apaga** o documento, devolve a vaga e grava audit com quem/quando/quem era, tudo numa transação. `ListarInscricoesDoAgendamento` é **listagem** → `pessoas.ResolveChainBatch` (R2-F4), não `Soft`.
  - _Done: `go vet ./...` limpo._

- [x] **Passo 6:** Em `backend/internal/atendimento/servicos_handler.go`, as sete rotas, e montá-las no `Router()` de `handler.go` dentro do `r.Group` que já tem `RequirePrincipal`. Camada fina: parse → service → encode, zero `if` de negócio. ⚠️ `handler.go` é **ponto de merge com a #9** — acrescentar às rotas existentes, não reescrever o `Router()`. _Done: `go build ./...` limpo e as sete rotas respondem._

- [x] **Passo 7:** Em `backend/internal/atendimento/service.go`, **só** o gancho AGD-009 dentro do `UpdateAgendamento` (A9).
  - **Captura dos originais.** `statusOriginal` **logo após `snapToAgendamento`** (R3.1). Para o voluntário, **não capturar nada novo**: `canonicalActualVolunteerID` já é computado no bloco de leituras existente, logo acima do gate de trava, e é exatamente o canônico do valor *original* — reusá-lo evita uma segunda resolução e evita divergir do id que o gate de trava usa.
  - **Os dois predicados.** `saiuDeRealizado` := `statusOriginal == "realizado" && ag.Status != "realizado"`. `mexeuNoVoluntario` := **`actualPresent`** `&&` canônico resultante ≠ canônico original. ⚠️ **`actualPresent`, NUNCA `actualSetExplicito`** (R2-F1): `actualSetExplicito` exige valor não-vazio, então um PATCH `{"actualVolunteerPessoaId": null}` com o status continuando `realizado` **remove o voluntário e escapa das duas guardas** — contra a Q4 do Analyst, que é decisão da dona e diz "trocar **ou remover**". `actualPresent` fecha o furo sem perder R3.2, porque a cura de carona roda no ramo `actualPresent == false`. Tabela dos quatro casos em A9.
  - **Posição.** ⚠️ "Depois do gate de trava" é necessário e **insuficiente** (R2-F2): antes de ~L928 `ag.Status` ainda não recebeu o patch e `saiuDeRealizado` compara `realizado` consigo mesmo — a falha silenciosa que R3.1 descreve, reintroduzida pela leitura literal de R3.3. O gancho vai **logo após o `if err != nil { return err }` que fecha a resolução do voluntário (~L1013) e antes do bloco de slot (~L1014)** — primeira posição onde os dois predicados existem, e ~23 linhas antes da primeira escrita.
  - **A consulta.** `Where("appointmentId","==",id)` sobre `CollectionInscricoes` — **`appointmentId`, não `agendamentoId`** (R1-B1: o nome errado devolve vazio sem erro e o gancho nunca dispara). **Condicional** aos predicados: roda no máximo uma vez, e só quando um deles é verdadeiro. 409 com a constante do Passo 2.
  - Remover o bloco `SPEC DIVERGENCE` do doc-comment do `Service` que declara o gancho inerte. ⚠️ Arquivo com **trabalho concorrente de outra mordida**.
  - _Done: `go vet ./...` limpo, o comentário de divergência não existe mais, e `grep -n "actualSetExplicito" service.go` não devolve nenhuma linha do gancho novo._

### Camada: Backend tests

- [x] **Passo 8:** `backend/internal/atendimento/servico_service_test.go` — unit **sem emulador** (`nil` client): gates de papel dos quatro métodos, validação de tipo/período/capacidade, recusa de período passado, e os puros de janela (3 períodos, o extra condicional, período virtual nunca dispara o extra) e de `docIDServico`. _Done: passa com o emulador desligado._

- [x] **Passo 9:** `backend/internal/atendimento/inscricao_service_test.go` — unit sem emulador: gate de papel dos três métodos, predicados de lotação/excesso por tipo. **O gate de papel de `CriarInscricao` é testado com `nil` client** — é isso que prova que ele roda antes de qualquer I/O (R1-B5, backend-go.md §5); um teste que precise de emulador para chegar no 403 significa que o gate está no lugar errado. O gate de **procedência** (SVC-009) precisa ler o agendamento, então vive no integration (Passo 10), não aqui. _Done: passa com o emulador desligado._

- [x] **Passo 10:** `backend/internal/atendimento/servicos_integration_test.go` — sob emulador: auto-criação na mesma transação, herança de capacidade (com mês real e sem nenhum), hard cap do AED em 0, soft cap da Irradiação indo a negativo, duplicata recusada, cancelamento devolvendo a vaga, ajuste nos dois sentidos, recusa abaixo dos inscritos, e **o caso concorrente de R1**: duas `CriarInscricao` simultâneas no mesmo período inexistente → **um** mês, **duas** inscrições. Se o emulador não reproduzir a contenção, **parar e reportar** em vez de escolher sozinho (R1). _Done: `just test-emu` verde, 0 skips no pacote._

- [x] **Passo 11:** `backend/internal/atendimento/gancho_agd009_integration_test.go`.
  - **Positivos (devem bloquear com 409):** saída de `realizado`; **troca** do voluntário efetivo; **remoção** do voluntário efetivo via `{"actualVolunteerPessoaId": null}` com o status continuando `realizado` — ⚠️ este é o caso que R2-F1 pegou e o que a spec deixava passar; se ele ficar verde com o predicado errado, o teste não está exercitando o que promete. Idem para `""` no lugar de `null`.
  - **Negativos (devem passar):** patch de outro campo (observação/data); troca para a **mesma** Pessoa; cura de carona pós-mesclagem (campo ausente do patch); e liberação depois de cancelar a inscrição.
  - **Precedência:** PATCH que seta o voluntário explicitamente **e** sai de `realizado` devolve o **400** pré-existente, não o 409 do gancho (R2-N4) — asserir o 400 e não estranhar a ausência do 409.
  - Os negativos são o que distingue gancho correto de gancho paranoico (R3); os dois de remoção são o que distingue gancho correto de gancho furado (R2-F1).
  - _Done: `just test-emu` verde._

### Camada: Backend — mesclagem de duplicatas

- [x] **Passo 12:** `backend/internal/pessoasmerge/types.go` — `Referencias` ganha `inscricoesServicoMensal`. ⚠️ Ponto de merge com a #9: acrescentar ao que estiver lá e conferir a contagem real de campos (R8). _Done: compila._

- [x] **Passo 13:** `backend/internal/pessoasmerge/service.go` — **uma entrada** em `classesUniformes` (coleção top-level, campo `pessoaId`, sem consolidação — A10). Não tocar nos oito lugares que a tabela dirige. _Done: compila._

- [x] **Passo 14 (verificação, NÃO edição):** **Não tocar `backend/internal/pessoasmerge/merge.go`** (R1-W1). `contarOperacoes`/`contarOperacoesRodada` recebem `documentosDistintos` e são deliberadamente **arity-estáveis** — o doc-comment diz que nomear classes na assinatura foi o bug que uma rodada anterior de harden corrigiu ("uma classe nova simplesmente não entraria no total, subestimando o teto silenciosamente"). `Referencias.somar` e `fraseClasses` também iteram `classesUniformes`. O trabalho aqui é **confirmar** que a classe nova entra no teto de 500 e nas frases de auditoria sem mudança de assinatura; se não entrar, o defeito está na entrada do Passo 13, não na aritmética. _Done: `git diff --stat backend/internal/pessoasmerge/merge.go` vazio, e o teste do Passo 15 vê a inscrição na frase de audit._

- [x] **Passo 15:** `backend/internal/pessoasmerge/servicos_integration_test.go` — inscrições contadas no preview, re-apontadas na transação principal, cobertas pela varredura de resíduo; e a asserção de que **nenhuma vaga é recalculada** pela mesclagem. Auditar as comparações `!= (Referencias{})` pré-existentes contra a contagem nova de campos (R8). _Done: `just test-emu` verde no pacote._

### Camada: Frontend (tipos, API, telas, componentes)

- [x] **Passo 16:** `frontend/src/lib/types.ts` + `frontend/src/lib/api.ts` — tipos das duas entidades e das views, e os sete endpoints. ⚠️ Ponto de merge com a #9. _Done: `npm run check` 0 erros._

- [x] **Passo 17:** `frontend/src/lib/servicosMensais.ts` (+ `.test.ts`) — helpers **puros** de apresentação: rótulo de tipo, `2026-09` → `setembro/2026`, texto de vagas. Puros para caírem no coverage de `src/lib/**` (threshold 70%). _Done: Vitest verde._

- [x] **Passo 18:** `frontend/src/lib/components/atendimento/ServicoMensalPicker.svelte` (+ `.test.ts`) — dois tipos agrupados por período, célula virtual **idêntica** à real, `[+]` na Irradiação excedida, `LOTADO` sem ação no AED esgotado. Os derivados vêm do backend; **não** recalcular a política de limite em TypeScript. _Done: Vitest verde._

- [x] **Passo 19:** `frontend/src/routes/(app)/atendimento/servicos-mensais/+page.svelte` — janela de meses, criar mês, ajustar capacidade, lista de inscritos, cancelar. **Sem guard próprio na página** (R2-N2): `(app)/atendimento/+layout.svelte` já guarda `roles.atendimento` para o módulo inteiro e nenhuma página irmã repete o guard — acrescentar um aqui diverge do padrão da rota. A defesa em profundidade desta tela é sobre as **ações de escrita**: ocultas para quem não é `atendente`, com a API como autoridade (AD-006). **Célula virtual (`id === ""`) não oferece “ver inscritos” nem “ajustar capacidade”** — as duas rotas são chaveadas por `{id}` e não há documento; a única ação dela aqui é “criar mês” (R1-W3). A paridade virtual/real de SVC-008 vale no **picker** (Passo 18), onde a ação é chaveada por `(tipo, periodo)`, não nesta tela. _Done: `npm run check` + `npm run lint` limpos._

- [x] **Passo 20:** `frontend/src/routes/(app)/atendimento/agendamentos/+page.svelte` + o card do hub em `frontend/src/routes/(app)/atendimento/+page.svelte` — ação “Encaminhar para serviço mensal” no agendamento `realizado` **com** voluntário efetivo, lista das inscrições daquele agendamento com cancelar, e o card “Serviços mensais” perdendo `disabled` e ganhando `href`. ⚠️ Os dois são ponto de merge com a #9 (que liga o card “Passes” e acrescenta a própria ação ao mesmo agendamento). _Done: `npm run build` ok._

### Camada: Smoke e2e (Playwright)

- [x] **Passo 21:** `frontend/e2e/servicos-mensais.test.ts` — matriz de acesso das 4 roles (incluindo `atendimento`/voluntária, que prova os **dois níveis** de gate) + os dois happy-paths do Architect, com asserção sobre **estado persistido** e não sobre snackbar. Limpeza idempotente das duas coleções via REST com `Bearer owner`; semear o agendamento `realizado` no próprio arquivo. _Done: `just e2e-ci` verde de ponta a ponta._

### Camada: Documentação

- [x] **Passo 22:** Regras e registro:
  - `docs/business-rules/atendimento-fraterno/servicos-mensais.md` — SVC-009/013/006/016 reescritos + as três regras novas (Q6/Q8/capacidade positiva). **SVC-010 fica como está**: ele já diz `appointmentId`, que é o nome que o código adota (R1-B1) — só acrescentar a nota da Q5 (a opcionalidade é tolerância de modelo, não caminho de UI).
  - `docs/business-rules/atendimento-fraterno/agendamentos.md` — AGD-009 nomeando os **dois** campos, sem “regra futura”.
  - `docs/design.md` — **reescrever** os blocos §`ServicoMensal` e §`InscricaoServicoMensal`, que já existem e divergem em cinco pontos (R1-W4): `AED` → `aed` minúsculo, `servicoId` → `servicoMensalId`, remover `attendeeName`/`phone` persistidos, `inscritoPorUid` → `createdBy` (`pr.PessoaID`, AD-041), `appointmentId` deixa de ser nullable. Acrescentar `updatedAt`, `createdBy` e `criadoAutomaticamente` ao `ServicoMensal`.
  - `docs/design.md` **§D21** — a sexta divergência, fora dos blocos de modelo (R2-F5): a janela deixa de ser `GET /servicos-mensais?tipo=...` (por tipo) e passa a ser unificada; "todos os meses reais com `periodo ≥ mês atual`" ganha o teto `<=`; e o mês extra passa a ser decidido **por período**, não por tipo. Mesmo conserto de caixa em `AED = 2`.
  - `specs/ROADMAP.md` (a #10 sai) e `specs/STATE.md` (AD nova + linha em “Mordidas concluídas”). O STATE é atualizado **antes** de qualquer `mv` para `specs/archive/` — os hooks bloqueiam o contrário (AD-018).
  - _Done: `grep -rn "AGD-009" docs/ backend/ CLAUDE.md .claude/` não devolve nenhuma menção de gancho pendente/inerte. **Escopo deliberado** (R1-W6): `specs/` fica de fora — a spec irmã #9 e as specs arquivadas registram o gancho como inerte no momento em que foram escritas, e reescrever histórico de spec alheia não é entrega desta mordida._
