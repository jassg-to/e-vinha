# Critic Review: af-passes-prescricoes (+ catalogo-pessoas-passes)

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica.
> Round 2 = fresh-eyes adversarial por agente independente.

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco achou **3 blockers e 4 warnings** que o Round 1 perdeu.
Todos aplicados. Os três blockers têm a mesma assinatura e ela é instrutiva: **o Round 1 verificou o
plano contra si mesmo; o Round 2 o verificou contra o código e contra a spec paralela.** Nenhum dos
três seria achado relendo os arquivos da spec.

Um deles (R2-BB) exigiu decisão da dona e a recebeu no mesmo dia — está aplicado como ela decidiu,
não como o agente ou eu propusemos.

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|---|---|---|
| B-A | **A fonte 1 apagaria da tela metade do que a Recepção hoje faz.** PSS-001 nomeia `agendado`/`confirmado`/`walk-in`, e eu adotei isso literalmente — mas `ListAgendamentos` (`service.go:576`) não filtra status **de propósito**, e o `AgendamentoCard` (`:78-86,102,225-229,309`) renderiza e opera `cancelado`/`realizado`/`remarcado`. Três regressões concretas: o emergencial criado pelo toolbar da própria Recepção nasce `realizado` (`recepcao/+page.svelte:118`, BR-AF-AGD-005) e sumiria no refetch seguinte ao clique que o criou; "não compareceu" viraria irreversível (jornada J10 inalcançável); `cancelado`/`remarcado` sumiriam com o atalho de remarcação. O §A11 prometia "mantém tudo que já faz" — não mantinha. | `Architect.md` §A10 (fonte 1 = dia inteiro); `tasks.md` Passos 8 e 39; `Analyst.md`/`Delta.md` |
| B-B | **`prescricoes` não cabe na família uniforme da tabela de descritores da spec paralela.** Série com `status = ativo` tem **unicidade por pessoa** (PSS-007) — exatamente a propriedade que tirou `membros` da tabela (`pessoasmerge/service.go:290-296`, `membros/service.go:384-389`). Mesclar duas `Pessoa`s com série ativa cada produziria duas ativas para a canônica: o estado que PSS-007 declara impossível, e que tornaria **não-determinística** a pergunta "qual é a série ativa desta pessoa?" — feita em toda escrita de passe. Nem o `Analyst.md`, nem o §A9, nem os Passos 17–20 mencionavam isso. | `Architect.md` §A9 (ramo de consolidação) e §Modelo de dados (`mergedInto`/`mergedAt`); `tasks.md` Passos 1, 2, 8, 9, 18, **18b (novo)**, 20, 21, 39; `Analyst.md`/`Delta.md` |
| B-C | **O teto de 500 escritas é um sétimo e um oitavo lugar que a extensão não tocava.** `contarOperacoes` (`merge.go:111`) e `contarOperacoesRodada` (`merge.go:130`) somam **posicionalmente**; acrescentar classes sem tocá-los faz o teto **subcontar** e a transação estoura o limite do Firestore em silêncio — com a checagem que existe para evitar isso reportando que estava tudo bem. Agravante que o agente nomeou: o "Done" do meu Passo 18 ("nenhum dos seis lugares tocado") **dava falso verde** por não enumerar esses dois. | `Architect.md` §A9 (último bullet); `tasks.md` **Passo 18c (novo)** |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|---|---|---|
| W-A | O sensor de índice do Passo 11 é **falso-verde**: o emulador serve qualquer consulta sem índice e nunca devolve `FAILED_PRECONDITION`. Rodar contra ele prova sintaxe, não aceitação em produção — mesmo defeito que o AD-041 pagou com os índices renomeados. | `tasks.md` Passo 11 — o sensor passa a ser a **forma** da consulta, uma a uma, com veredito escrito |
| W-B | O Passo 10 tocava **dois** arquivos (`passes_handler.go` e o `Router()` em `handler.go`), contra a regra de um arquivo por passo. | `tasks.md` — partido em Passo 10 e **Passo 10c (novo)** |
| W-C | `Architect.md` desatualizado após o Round 1: dizia "43 passos" (eram 45) e as seções §Dependências/§Paralelização não citavam 10b nem 39b. | `Architect.md` §Dependências, §Paralelização, §Checklist |
| W-D | O Passo 39b não dizia **qual** jornada de qual arquivo mudou de comportamento. | `tasks.md` Passo 39b — cinco jornadas nomeadas, por arquivo, com o refinamento que as afeta |

### Round 2 sobrescreveu Round 1

- **§A5 afirmava que nenhum documento cai em duas classes de referência**, e o Round 1 deixou passar. Deixou de ser verdade quando o ramo de consolidação entrou (B-B): um `PasseSessao` da pessoa absorvida que aponte para a série absorvida recebe **duas** reescritas na mesma transação (`pessoaId` pela entrada uniforme, `prescricaoId` pelo ramo). A afirmação foi corrigida no §A5 com nota explícita, e a dedupe por documento da spec paralela — que eu havia declarado "herança ociosa" — passa a ser dependência real.

### Round 2 Notes reconhecidas mas não aplicadas

- O agente não contestou a N4 do Round 1 (passe avulso cujo agendamento do dia foi cancelado reaparece na fonte 3). Com a correção B-A a questão perde objeto: a fonte 1 passa a listar o agendamento cancelado, então o passe continua excluído da fonte 3 pela regra normal. Registrado aqui porque a N4 deixou de valer pelo motivo certo, não por acaso.

### Round 2 Riscos residuais (não verificáveis offline)

- **A premissa de que a tabela de descritores da spec paralela aceitará `passes` como uma entrada** continua não verificável até aquela mordida existir em código. O critério de parada do Passo 18 permanece a rede.
- **Detecção de conflito de transação com query no read set** (R5) — inalterado desde o Round 1.

### Veredito Round 2

**Precisa revisão → revisado.** Os três blockers eram reais e nenhum era erro de digitação de path: B-A era uma regressão funcional que teria chegado ao usuário, B-B era um invariante quebrando por baixo de uma spec paralela, B-C era um teto de segurança que reportaria sucesso ao falhar. Todos aplicados; um deles com decisão da dona. O plano vai a 48 passos e segue implementável.

---

## Round 1 (autocrítica) — findings

Cinco blockers, seis warnings, cinco notes. **Três dos cinco blockers são contradições internas
entre os arquivos da própria spec** — o `Architect.md` prometendo uma coisa e o `tasks.md` ou o
`Analyst.md` exigindo outra. Todos aplicados.

O padrão que atravessa B1, B2 e B5 é o mesmo e vale registrar: as BRs de Passes foram escritas
enunciando cada regra isoladamente, e **três delas se anulam quando executadas em sequência sobre o
mesmo estado**. Nenhuma dessas interações aparece lendo as BRs uma a uma; só aparece ao desenhar a
transação e perguntar "e depois?".

### Round 1 Blockers (aplicados)

| ID | Finding | Aplicado em |
|---|---|---|
| B1 | **Histórico "só leitura" contradiz o próprio `Analyst.md` e o happy-path 3 do e2e.** O `Analyst.md` §Escopo diz "só leitura; nenhuma ação de mutação nova aqui", mas a tabela de edge cases dele aceita "excluir um passe de outra data pelo histórico", e o smoke que eu mesmo especifiquei exclui um passe de lá. O histórico é a **única** superfície onde passe de data anterior é alcançável (a lista de check-in é sempre de um dia); sem a exclusão, passe registrado na data errada fica sem conserto na virada do dia. | `Architect.md` §A11 (bloco novo); `tasks.md` Passo 32; `Analyst.md` §Escopo (fronteira reescrita: leitura + a exclusão, que não é mutação *nova*) |
| B2 | **A série concluída some da lista no instante em que desfazer é mais provável.** PSS-001 ao pé da letra (fonte 2 = `status = ativo`) tira a entrada da tela assim que o último passe a conclui — e o passe também não reaparece pela fonte 3, porque está *vinculado*, não avulso. A pessoa evapora da porta com o registro recém-feito e sem caminho de undo. | `Architect.md` §A10 (fonte 2 passa a incluir `concluida` com passe em D); `tasks.md` Passo 8 e Passo 39; `Analyst.md` edge cases; `Delta.md` §MODIFICADO |
| B3 | **`ContextoPrescricao` nomeava o tipo *e* o método de service no mesmo pacote — não compila.** Os arquivos satélite vivem todos no pacote `atendimento`; tipo e método disputam o namespace. Erro que só apareceria no primeiro `go build` do Coder. | `Architect.md` §A11b (tabela de nomes); `tasks.md` Passos 1, 2, 9 (método vira `ContextoParaPrescrever`; `Historico`) |
| B4 | **`DELETE` respondendo `204` contradiz a exigência de explicar a reversão suprimida.** O Passo 7 mandava a resposta dizer, em pt-BR, por que a série não voltou a `ativo` (regra do A8) — impossível num corpo vazio. A operadora excluiria o passe, veria a série continuar `concluida` e concluiria que a exclusão falhou. | `Architect.md` §Contrato (`200` + `ResultadoExclusaoPasse`) e §A8; `tasks.md` Passos 1, 7, 10 |
| B5 | **Passe para pessoa com série ativa oculta nasceria avulso, e a série ficaria parada para sempre.** PSS-019 enuncia a vinculação automática só para o caminho "Recebeu passe num item de Agendamento". Mas o `Analyst.md` tem o edge case explícito de que registrar passe para a pessoa com série oculta pelos 28 dias "a traz de volta" — e o caminho por onde ela chega é "Nova pessoa para passe", que no plano original criava avulso. Resultado: a janela de **visibilidade** de PSS-003 viraria, na prática, um **cancelamento silencioso** da série. | `Architect.md` §Contrato (regra uniforme por pessoa) e §A6; `tasks.md` Passos 6 e 39; `Analyst.md` edge cases; `Delta.md` §MODIFICADO |

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|---|---|---|
| W1 | `passeHojeId` é ambíguo quando a pessoa tem **dois** passes na mesma data (estado alcançável — a API não bloqueia duplicata, decisão do `Analyst.md`). | `tasks.md` Passo 8 — o mais recente por `createdAt`; a duplicata aparece no histórico |
| W2 | Nenhum passo de **teste de handler**, embora o pacote já tenha `handler_test.go` e a checklist do Architect prometa cobertura de handler. | `tasks.md` Passo 10b (novo) |
| W3 | `entityType` do audit não especificado em lugar nenhum — o pacote hoje só usa `"agendamento"`, e o Coder teria de inventar. | `tasks.md` Passo 1 (`"prescricao"` / `"passe"`) |
| W4 | O smoke semeia agendamento com `actualVolunteerPessoaId` do `atendente`, mas esse `pessoaId` é **gerado pelo emulador** no setup — hardcodar quebraria a cada run. | `tasks.md` Passo 36 (resolver em runtime) |
| W5 | Os dois `docs/journeys-*-af.yaml` enumeram como "feature necessária" exatamente o que esta mordida entrega, e **quatro jornadas** descrevem comportamento que B2 e B5 acabaram de mudar. Nenhum passo de doc os cobria. | `tasks.md` Passo 39b (novo) |
| W6 | `Delta.md` não registrava os dois refinamentos de BR que o próprio harden produziu (B2 e B5), e é o arquivo que o Critic usa para saber o que está sendo substituído. | `Delta.md` §MODIFICADO (duas entradas novas) |

### Round 1 Notes (aplicadas)

| ID | Finding | Aplicado em |
|---|---|---|
| N1 | `GET /atendimento/pessoas/{id}/historico` sugere sub-recurso do catálogo — que é entidade de **plataforma**, com dono e gate próprios. | `Architect.md` §Contrato — vira `/atendimento/historico/{pessoaId}` |
| N2 | Risco de inflar toda assinatura com `Principal`, contra `backend-go.md` §4. | `Architect.md` §A11c; `tasks.md` Passo 2 — leitura pura usa `callerRoles`; `ContextoParaPrescrever` usa `Principal` com razão nomeada |
| N3 | O PATCH de cancelamento usa `*string`, não `json.RawMessage` — divergência aparente do AD-003 que alguém "corrigiria" por analogia. | `tasks.md` Passo 4 — comentário obrigatório explicando que não há campo a limpar |

### Round 1 Notes reconhecidas mas não aplicadas

- **N4 — passe avulso cujo agendamento do dia foi cancelado reaparece na fonte 3.** A exclusão de PSS-001 é contra os agendamentos *listados* (status em `agendado`/`confirmado`/`walk-in`); se o agendamento virou `cancelado`/`no-show`, o passe com `appointmentId` volta a aparecer como avulso. Analisado e **é o comportamento correto** — a pessoa esteve lá e recebeu passe, mesmo com a consulta cancelada. Não vira mudança de plano; fica registrado para o Round 2 contestar se discordar.
- **N5 — o Passo 11 (verificação de índice) na prática roda junto dos Passos 15/16.** Ele precisa de emulador e de dados; como passo isolado, é uma instrução que o Coder executa dentro da suíte de integração. Mantido separado de propósito: é uma **asserção sobre `firestore.indexes.json`**, e fundi-la nos testes é como o débito de índice passa despercebido.

### Round 1 Riscos residuais (não verificáveis offline)

- **Detecção de conflito de transação com *query* no read set** (R5 do `Architect.md`). O plano aposta que o Firestore serializa duas `CriarPrescricao` concorrentes para a mesma pessoa pelo conjunto lido por uma query — não por `Get` de documento. O precedente do repositório é `membros.CreateMembro` (AD-040), que faz exatamente isso para unicidade de `pessoaId`. Só o teste de integração concorrente (Passo 15) confirma.
- **Volume da fonte 2** (R4). `prescricoes where status == "ativo"` cresce sem teto porque PSS-003 nunca fecha série por decurso de prazo. Irrelevante no volume real por muitos anos; o limite está escrito no `Architect.md`.

### Veredito Round 1

**Precisa revisão → revisado.** Os cinco blockers eram todos reais e todos foram aplicados; nenhum
exigiu redesenho — B2 e B5 mudam **regra de negócio** (e por isso viraram entrada de `Delta.md` e
passo de doc), mas dentro do escopo já aprovado na Fase 1. O plano seguiu implementável — 45 passos ao
fim do Round 1, 48 após o Round 2.
