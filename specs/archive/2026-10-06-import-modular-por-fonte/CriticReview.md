# Critic Review: Importação modular por fonte

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas, 2026-09-24. Round 1 = autocrítica adversarial (lógica, idempotência, concorrência,
> contrato). Round 2 = passe de verificação contra o código e a documentação do repositório.
>
> **Limitação desta execução:** o Round 2 **não** rodou num agente de contexto zerado, como o
> `sdd-fortalecer` pede, porque a sessão que rodou o harden estava proibida de criar subagentes.
> Ele foi feito na mesma janela, com foco deliberado em verificação (paths, símbolos, assinaturas,
> docs que citam o módulo), e **compartilha pontos cegos com o Round 1**. Se a orquestração quiser a
> garantia completa, basta rodar de novo o `sdd-fortalecer`: ele entra no estado S2 e faz um passe
> fresh-eyes (Round 3) contra este arquivo.
>
> Todas as correções foram aplicadas no lugar em `Architect.md` / `tasks.md`, marcadas
> "harden R1-…" / "harden R2-…". Duas questões novas para a dona (Q-B, Q-C), nenhuma bloqueando a
> implementação: `Architect.md` §Riscos, "Questões para a dona levantadas no harden".

> **Decisões da dona sobre Q-B e Q-C (2026-09-24), registradas depois do harden, sem nova rodada:**
> **Q-B = (1)**: a procedência do desempate passa a incluir a pessoa final de todo grupo da última
> carga, inclusive as ligadas por aprovação (`Architect.md` §D5, AD-070; `tasks.md` Passos 9, 19).
> **Q-C**: a dona **não** escolheu a recomendação (`--decisoes-de`); escolheu dobrar a janela da
> Barreira 3a de 60 para 120 min, como trade-off consciente que enfraquece a barreira do AD-052
> (`Architect.md` §D7, AD-069; `tasks.md` Passos 23, 25, 26). `--decisoes-de` fica como melhoria
> futura, fora do escopo.

## Veredito

**Aprovado com correções aplicadas.** Round 1: 4 blockers + 7 warnings + 6 notes. Round 2:
1 blocker + 2 warnings + 2 notes. Todos aplicados. `tasks.md` passou de 26 para 27 passos (25b).

---

## Round 2 (verificação contra o repositório) — findings

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-B4 | O §D1 diz "`Parse*` sem mudança", mas a ocorrência do atendente precisa da **letra** da coluna "Atendente", e hoje `AgendamentoAF.Coord` sai com `Coluna: ""` (`atendimento.go:202`); a letra só existe no mapa `col` de `ResolverColunas`, dentro do parser. O executor não consegue montar a coordenada prometida. Além disso o atendente é **herdado por preenchimento** (`atendimento.go:67`): a célula costuma estar vazia na linha. | `Architect.md` §D1 ("Exceção ao Parsear sem mudança": `AgendamentoAF.CoordAtendente`, rótulo "(atendente, herdado)" no `.md`); §Arquivos a modificar (`atendimento.go`); `tasks.md` Passo 16 |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-W10 | Documentos que citam o comportamento antigo e não estavam no spec: `.claude/conventions/testing.md` §7 ("a carga exige alvo vazio"), `.claude/procedures/README.md` (descrição do runbook), e a spec `dump-producao-teste` (Fase 1 decidiu copiar "todas as coleções" — copiaria `importacaoControle/trava` para teste e travaria o destino). No runbook: o spec citava "§R6", que não existe no runbook (é da spec-mãe); faltavam §1 (tabela "Produção: uma vez, no lançamento"), §7.6 (ordem real das barreiras), §7.7 e o reset manual de `test-evinha` incluindo `importacaoControle`. | `Architect.md` §Runbook, §Modelo de dados (nota sobre `importacaoControle`), §Arquivos a modificar, R13; `tasks.md` Passo 25 (detalhes), **Passo 25b novo**, Passo 26 (nota cruzada) |
| R2-W11 | `carga.Conferencia.Desafio` (`producao.go:62`) é documentado como "o texto exato que a simulação imprimiu" — deixa de ser verdade com R1-B2. | `Architect.md` §Arquivos a modificar (`producao.go`); `tasks.md` Passo 23 |

### Round 2 Notes

- **R2-N1 (aplicada)** — cabeçalho do `STATE.md` ("próxima AD-…") desatualizado, e a
  `realtime-painel-admin` também mexe nele. `tasks.md` Passo 26 manda conferir na hora.
- **R2-N2 (não aplicada, registrada)** — `.claude/memory/maturity.md` ("sem usuários reais") vence
  no lançamento do primeiro módulo por esta ferramenta. Não é passo do coder; `Architect.md` R14.

### Suposições do spec VERIFICADAS verdadeiras

- Constantes: `almoco.EventosCollection`, `almoco.ReservasSubcollection` (exportadas);
  `produtosSub` privada (`produto_service.go:19`); `atendimento.Collection`, `CollectionPasses`,
  `CollectionPrescricoes`, `CollectionInscricoes`, `CollectionServicos`; `membros.Collection`.
- Nenhum literal de coleção passado a `.Collection(` fora de `_test` em `almoco`/`atendimento`/`membros`;
  nenhuma subcoleção além de `eventos/{id}/{reservas,produtos}`; nenhuma outra coleção de topo no
  backend além das inventariadas + `users`/`audit`/`pessoas`/`importacoes`.
- Literais de `entityType` do audit batem com os módulos (`"evento"`, `"reserva"`, `"produto"`,
  `"agendamento"`, `"prescricao"`, `"passe"`, `"inscricaoServicoMensal"`, `"servicoMensal"`, `"membro"`).
- `almoco.MsgPessoaDuplicadaNoEvento` existe e é exportada; `"esta pessoa já possui registro de
  membro"` é literal em `membros/service.go:410` (Passo 2 procede).
- `pessoas` não guarda id de módulo (`pessoas/types.go`); `pessoasmerge` só lê/reaponta
  `pessoaId`; `mergedInto` ausente = vivo (sem backfill).
- `DeleteEvento` só apaga futuro e faz cascata de subcoleções (`almoco/service.go:486-515`).
- `firestore.rules` termina em `match /{document=**}` deny-all: `importacaoControle` fica fechada ao
  cliente sem regra nova.
- `cmd/importar` lê o desafio esperado do JSON (`main.go:319-339`) e não trata sinal
  (`context.Background()`): base de R1-B2 e R1-B3.
- Motivos de recusa vivem em `coordenada.go:17-44`.
- `TestIntegration_Executar_Pipeline10Pontos`, `testsupport.NewClient`, `just test-emu`,
  `just importar *ARGS` existem.
- Pins: `cloud.google.com/go/firestore v1.22.0` (tem `NewAggregationQuery().WithCount`; `WriteBatch`
  marcado `Deprecated`), `firebase-tools 15.10.0`.
- AD-048, AD-052 (linha 681: "a garantia que sobrevive"), AD-062 conferidas; AD-065 reservada pela
  `realtime-painel-admin`, AD-066+ livres.

### Suposições que NÃO consegui verificar (runtime)

- `Count()` no emulador 15.10.0, inclusive sobre collection group — alta probabilidade, mas só o
  Passo 8 confirma (R11).
- Contenção real de uma transação de 400 escritas + leitura da trava no reset (§D3) — esperada
  baixa com a trava na mão e janela quieta.

---

## Round 1 (autocrítica) — findings

### Round 1 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-B1 | **O desempate de procedência (AD-070) falhava o próprio teste de idempotência.** Caso: planilha com "Maria" telefone A, "Maria" telefone B e "Maria" sem telefone (regra 3 interna), catálogo com uma "Maria" `c`. A carga 1 cria `n1`, `n2`, `n3`. Na recarga, o grupo sem telefone cai em `C2 = {c, n1, n2, n3}` com **três** criadas pela última carga, e "exatamente uma" não decide: nasce uma Maria nova a cada recarga. Além disso, o desempate só estava previsto para `|C1|≥2`/`|C2|≥2`, não para o ramo "regra 3 interna com `C2 ≠ ∅`", onde esse caso cai. | `Architect.md` §D5: desempate em **todo** ramo ambíguo das regras 1-2; procedência **separada por estado de telefone do grupo** (`comTelefone`/`semTelefone`; a Etapa A gera no máximo um grupo sem telefone por fold); ids resolvidos até a canônica; §D12 campo `procedencia`; §Plano de testes; `tasks.md` Passo 9 |
| R1-B1b | **Terceira carga duplicava.** Com a lista guardando só as **criadas**, a carga 2 (que liga pelo desempate e não cria ninguém) gravava listas vazias; a carga 3 perdia a procedência. | `Architect.md` §D5: procedência = criadas **+ ligadas pelo desempate** naquela carga; teste de idempotência em **três** cargas; `tasks.md` Passo 9 |
| R1-B2 | **O desafio digitado não descrevia a carga.** O desafio (`… · <P> pessoas novas`) é gerado no ensaio, com as decisões padrão, e `cmd/importar` o lê do JSON. Cada aprovação da dona muda `P`, então ela digitaria um número que não vai acontecer, contrariando "desafio derivado da carga" (AD-052). | `Architect.md` §D7 (desafio do JSON = prévia; recalculado da `Resolucao`), §D9 passo 8, §Arquivos a modificar (`conferencia.go`, `executar.go`, `main.go`); `tasks.md` Passos 12, 19, 24 |
| R1-B3 | **Ctrl+C no prompt do desafio obrigava a resetar um módulo que a dona desistiu de resetar.** `cmd/importar` não trata sinal; morrer antes da primeira escrita deixa a trava presa, e a tomada exigia "mesma fonte". O único caminho seguinte seria recarregar aquela fonte. | `Architect.md` §D8: trava ganha `escritaIniciada` (marcada em transação no passo 8); tomada exige mesma fonte **só** se a escrita tinha começado, e marca a anterior `falhou-antes-de-escrever` se não; §D12, §Modelo de dados, §Contrato de CLI, §Plano de testes; `tasks.md` Passos 13, 24 |

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-W1 | **R12 (pedido explícito da orquestração).** Avaliado: não é só documentação. A procedência só avançava no fim (passo 14), então uma queda nos passos 12-13 (os mais longos) perdia as pessoas criadas. Mitigação barata: gravar a procedência e avançar `ultimaCarga_<fonte>` no **fim da fase de pessoas** (passo 11b novo), em transação que confere a trava. Residual aceito e documentado: queda **durante** o passo 11 (segundos); a pessoa extra aparece como item pendente na conferência da recarga. | `Architect.md` §D5, §D9 (passo 11b + justificativa), §Modelo de dados, R12; `tasks.md` Passos 13, 19, 22 (`Procedencia_GravadaAntesDosRegistros`) |
| R1-W2 | **Preenchimento de contato por componente, não por pessoa.** Dois componentes podem terminar na mesma existente (um por nome, outro por telefone) com telefones diferentes; a ordem das chamadas decidiria qual vence. | `Architect.md` §D6 passo 4 (um por existente final, `montarPessoa` sobre a união); `tasks.md` Passo 10 |
| R1-W3 | **Procedência fora do `conferenciaId` explícito.** O §D5 dizia que ela entrava na "impressão digital do Plano", mas a lista do §D6 não a tinha; mudança nela só apareceria indiretamente por `LigacaoAuto`, e o diagnóstico da 3b diria "o importador mudou". | `Architect.md` §D6 (`Plano.UltimaCarga`, `ConferenciaID`), §D7 (diagnóstico "a última carga desta fonte mudou"); `tasks.md` Passos 10, 12 |
| R1-W4 | **Posse checada fora do lote do reset.** `verificarPosse()` antes de um `WriteBatch` deixa uma janela de um lote inteiro (200 deleções) depois de uma tomada. Fazer cada lote uma transação que lê a trava fecha a janela no reset; de quebra, sai do `WriteBatch`, `Deprecated` no SDK pinado. | `Architect.md` §D3 (passos 2-3 + nota de volume), §D8, R4, R10; `tasks.md` Passo 11 |
| R1-W5 | **Subcoleções do Almoço por travessia de pai perdem órfãos** e não dão a contagem que `Count()` precisa. Collection group resolve as duas coisas e é o que `pessoasmerge` já usa. | `Architect.md` §D3 passo 1, §D4 (`ContagemModulo`); `tasks.md` Passos 5, 8, 11; teste `Reset_PegaSubdocumentoOrfao` |
| R1-W6 | **O teste de inventário não é implementável como escrito**: Go não enumera constantes em runtime, e uma lista à mão repetiria o inventário. Especificado `go/parser` + `go/ast`, cobrindo constantes privadas e literais (fecha também R3). | `Architect.md` §D2, R3; `tasks.md` Passo 5 |
| R1-W7 | **Assinaturas incompletas.** `executorDeFonte.Escrever` não recebia `verificarPosse`, que os Passos 15-17 mandam chamar a cada 100; `OpcoesExecucao` não tinha fonte, conferência nem `--assumir-trava`. | `Architect.md` §D1 (assinatura), §Arquivos a modificar (`executar.go`); `tasks.md` Passos 15, 19 |

### Round 1 Notes

| ID | Finding | Decisão |
|----|---------|---------|
| R1-N1 | `FoldName(g)` não estava definido para grupo com nomes diferentes (unido por telefone). | **Aplicada**: é `PessoaResolvida.FoldName` (um valor), paralelo à Etapa A, que também agrupa por um fold só (`identidade.go:131`). `Architect.md` §D5 |
| R1-N2 | "Pessoas vivas ≥ antes + criadas" exigiria filtro `mergedInto == ""`, que perde documentos sem o campo (sem backfill). | **Aplicada**: contagem total. `Architect.md` §D9 passo 13 |
| R1-N3 | O índice exclui o ator "por id", mas o ator só é resolvido no passo 9, depois do Plano; atores legados também estariam no índice. A adoção precisa de `createdAt`, que o §D4 não lia. | **Aplicada**: passo 6 lê `importacaoControle/ator`; exclui também os legados; `createdAt` lido. `Architect.md` §D4, §D9; `tasks.md` Passo 8 |
| R1-N4 | `verificarPosse` não rodava durante a criação de pessoas (centenas de `CreatePessoa`). | **Aplicada**: a cada 100. `Architect.md` §D8; `tasks.md` Passo 19 |
| R1-N5 | A mensagem "as aprovações C-004 e C-009 ligariam duas existentes" não cobre o caso aprovação + ligação automática (escada ou desempate). | **Aplicada**: variante da mensagem. `Architect.md` §D6; teste em `plano_test.go` |
| R1-N6 | Passo 10 deixava em aberto onde vivem os motivos. | **Aplicada**: `coordenada.go:17-44`. `tasks.md` Passo 10 |

### Riscos do Architect — veredito (detalhe em `Architect.md` §Riscos)

| Risco | Veredito |
|---|---|
| R1 correspondência vs escada | Conferido contra `identidade.go`: paridade se sustenta (inclusive `Membro.Telefone`, que a escada interna já usa na regra 1). Precisões R1-N1 e R1-B1. Residual: `phoneKey` gravado passa por `ClassificarContato`; se divergir de `CanonPhone`, a recarga acha pela regra 2 em vez da 1 |
| R2 volume de itens | Aceito (Q3); `.md` abre com contagem por nome |
| R3 inventário | Fechado (R1-W6) |
| R4 tomada por engano | Reduzido (R1-W4): zero no reset, ≤100 escritas fora dele |
| R5 login invalida conferência | Mais estreito do que parecia: só o **primeiro** login de conta nova (cria pessoa) muda a digital. A dor restante está em Q-C |
| R6 escritas do app | Aceito como está |
| R7 reset não atômico | Aceito; agora a trava com `escritaIniciada: true` garante que o parcial não seja esquecido |
| R11 `Count()` no emulador | Baixo risco, não verificado em execução; Passo 8 continua obrigatório |
| R12 procedência de carga caída | Mitigado (R1-W1); residual documentado |

### Questões para a dona (decididas em 2026-09-24 — ver nota no topo)

- **Q-B** — a aprovação item a item deveria sobreviver à recarga? Recomendação: procedência inclui
  também ligações aprovadas/automáticas da última carga.
- **Q-C** — janela de 60 min × revisão item a item: uma revisão longa, ou um primeiro login no meio,
  joga fora as decisões. Recomendação: `--decisoes-de <json antigo>` no ensaio, copiando decisões
  por `id` de item.
