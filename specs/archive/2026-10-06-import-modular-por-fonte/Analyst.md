# Analyst: Importação modular por fonte — lançar um módulo por vez sem duplicar pessoas

> Fase 1 — Definição do problema. **Questões Q1-Q10 respondidas pela dona em 2026-09-24**
> (§Questões resolvidas — decisões da dona), incluindo a confirmação de Q7c × AD-062.
> **Fase 1 completa e aprovada** — pronta para a Fase 2 (sdd-arquiteto).
>
> Estende `specs/archive/2026-09-05-importacao-dados-reais-2026/` e `specs/archive/2026-09-27-importador-fonte-google-sheets/` — não as
> substitui. Toda regra dessas specs continua valendo, **salvo onde este documento diga o
> contrário, explicitamente**. E diz em vários pontos que aquelas specs declararam fechados
> (§Reaberturas).

## Objetivo

**Escopo:** Complex

A dona não vai lançar Almoço, Atendimento e Membros de uma vez: o suporte que três módulos
simultâneos gerariam é mais do que ela consegue dar sozinha. Ela precisa **carregar os dados de
uma fonte por vez, em momentos diferentes e em qualquer ordem** (ex.: Membros agora, Atendimento
duas semanas depois), **e poder recarregar uma fonte** quando precisar. Cada carga:

- **reseta os dados do módulo daquela fonte** e os substitui pelo que a planilha tem agora
  (ex.: recarregar Almoço apaga todos os eventos e reservas e cria de novo);
- **preserva o catálogo de pessoas**: pessoas nunca são apagadas por uma carga, e cada pessoa lida
  é **ligada** à pessoa existente correspondente em vez de virar duplicata — venha a existente de
  outra fonte, de uma carga anterior da mesma fonte, ou do próprio app.

Nas palavras da dona (Q6): _"Mescla Pessoas, mas reseta dados do módulo"_.

Papel afetado: a **dona**, como operadora do importador (linha de comando). Indiretamente, quem
usa o catálogo de pessoas e quem usa o módulo recarregado (perde o que registrou no app desde a
carga anterior — §Regras).

**Por que Complex:**

1. **Muda o modelo de risco da ferramenta mais cara do repositório.** A garantia estrutural de
   hoje é _"a ferramenta popula um banco de produção vazio e NUNCA consegue escrever num banco
   vivo"_. Esta feature escreve **e apaga** num banco de produção em uso.
2. **Reabre decisões declaradas fechadas** (§Reaberturas).
3. **Domínio novo:** correspondência de identidade contra dado persistido e editado por humanos,
   e aprovação humana item a item antes da escrita.

## O que existe hoje — medido no código

| Fato | Evidência |
|---|---|
| As três fontes rodam sempre juntas, numa passada só | `backend/internal/importacao/executar.go:283-470` |
| A resolução de identidade só conhece as ocorrências **desta execução**; nunca consulta o banco | `identidade.go:72` `ResolverIdentidade` — função pura, em memória |
| Toda pessoa resolvida é **criada**; nunca procurada nem reaproveitada | `executar.go:500-515` `escreverPessoas` → `CreatePessoa` incondicional |
| Atendentes (coluna "Atendente" do AF) viram pessoas por nome cru, **fora da escada** | `executar.go:664-675` |
| Cada execução cria **uma nova** pessoa "Importação de dados reais (carga histórica)" como ator sintético | `executar.go:486-498` `bootstrapAtor` |
| A Barreira 5 exige `pessoas`, `eventos`, `agendamentos`, `passes`, `membros` vazias — para qualquer execução | `executar.go:72,90-120,148-170` |
| Em produção, qualquer coleção de topo não-vazia fora de `users`/`audit`/`importacoes` aborta | `executar.go:76,113` |
| O id do documento de execução e o campo `fontes` assumem as três fontes presentes | `executar.go:131`, `:213` |
| O desafio da Barreira 4 cita `ultimo evento <data>` — data que só a fonte Almoço tem | `archive/2026-09-05-importacao-dados-reais-2026/Architect.md:405` |
| O primeiro login cria pessoa; o catálogo cria pessoa por `POST /pessoas` | `admin/service.go:197`, `pessoas/handler.go:107` |

### A chave de correspondência (implícita no código, agora explícita e mantida)

**Não existe chave estável de pessoa entre fontes.** Almoço e Atendimento não têm e-mail, CPF nem
id; o e-mail de Membros é chave de junção só dentro da planilha de Membros, nunca persistido
(`archive/2026-09-05-importacao-dados-reais-2026/Analyst.md` R2).

A correspondência é a **escada de 4 regras** de `identidade.go` (§D6 da spec-mãe), sobre
`phoneKey` (`pessoas.CanonPhone`) e `nameFold` (`pessoas.FoldName`):

| # | Condição | Resultado |
|---|---|---|
| 1 | `phoneKey` iguais e não-vazias | Mesma pessoa, incondicional — mesmo com nomes diferentes |
| 2 | `nameFold` iguais e no máximo uma `phoneKey` distinta | Mesma pessoa — inclusive só por nome |
| 3 | `nameFold` iguais e duas ou mais `phoneKey` distintas | Pessoas separadas + candidato a mesclagem |
| 4 | nada disso | Pessoa própria |

Mais dois padrões que só sinalizam: nome prefixo do outro, e primeiro+último token iguais.

**Decisão da dona (Q2 = A, paridade):** esta mesma escada passa a valer **também entre uma
ocorrência lida e uma pessoa existente no banco**. Nenhum critério novo, nenhum mais restrito.

## Reaberturas — o que esta feature desfaz, confirmado pela dona (Q6)

| Decisão anterior | Onde | O que muda |
|---|---|---|
| "Rodar as três fontes juntas é o que impede a mesma pessoa virar três documentos" | `archive/2026-09-05-importacao-dados-reais-2026/Architect.md` §D6 | A deduplicação passa a ser contra o banco, não contra a execução. **O modo "três juntas" deixa de existir** (Q10) |
| Sem reexecução; alvo vazio; "sem escape hatch — um pedido para acrescentar um volta para a dona como mudança de escopo" | idem §D7, §Barreira 5 | **Este é esse pedido, e a dona o aprovou.** Reexecução por fonte é permitida e reseta o módulo |
| Carga pontual; "rodar de novo" está fora | `importador-fonte-google-sheets/Analyst.md` Q4 | Uma fonte pode ser recarregada quantas vezes a dona quiser (Q8) |
| "Nunca escreve num banco de produção vivo" | spec-mãe §Barreira 5; `STATE.md:681` | Vira: **apaga e reescreve só o módulo da fonte escolhida; nunca apaga pessoa; nunca toca outro módulo** |
| O caminho de volta de uma carga errada em produção é o reset completo | spec-mãe §R6 | Deixa de ser seguro depois do primeiro módulo lançado. O caminho de volta passa a ser **recarregar a fonte** (reset do módulo) |
| Relatório é "coordenada, nunca conteúdo", sem exceção | spec-mãe §D8 | Exceção deliberada **só na tela de conferência**: mostra nomes dos dois lados (Q4i). O relatório final e o registro de execução continuam sem conteúdo |
| Importador nunca altera pessoa existente (não existia o caso) | — | Passa a **preencher contato vazio** de pessoa existente ligada (Q7c), com as restrições de §Confirmação residual |

## Escopo

**Incluído:**

- Escolher **uma fonte** (Almoço, Atendimento ou Membros) por execução, em qualquer ordem (Q1).
- **Reset do módulo da fonte** antes de escrever: todo dado daquele módulo sai e é recriado a
  partir da planilha — inclusive o que foi registrado no app desde a carga anterior.
- Correspondência de cada pessoa lida contra as **pessoas existentes no banco**, pela escada de
  hoje (Q2 = A), além da correspondência entre as ocorrências da própria execução.
- **Atendentes do AF** entram na mesma correspondência (Q7a).
- **Ator sintético único** por destino, reaproveitado entre execuções (Q7b).
- **Preenchimento de contato vazio** de pessoa existente ligada, a partir de Almoço/Atendimento
  (Q7c).
- `Membro.Telefone` como evidência de correspondência, **só para comparar** (Q9).
- **Conferência com aprovação item a item** antes de escrever (Q4ii) — ver o aviso de escopo abaixo.
- Reformular por fonte o que depende das três fontes juntas: Barreira 3 (conferência revalidada),
  Barreira 4 (desafio), Barreira 5 (alvo), Barreira 6 (estado antes), identidade do registro de
  execução e o relatório.
- **Remover** o modo de carga das três fontes juntas (Q10).
- Atualização do runbook `.claude/procedures/IMPORTACAO_DADOS_REAIS.md`.

> **Aviso de escopo — decisão explícita da dona (Q4ii).** A recomendação da Fase 1 era
> tudo-ou-nada na v1. A dona decidiu por **aprovação item a item já na v1**: dentro da mesma
> carga, ela aprova alguns candidatos e recusa outros. Isso acrescenta à v1 um mecanismo que não
> existe no repositório — decisões humanas por candidato, amarradas à conferência que as
> originou, lidas pela execução real — e é o maior acréscimo de complexidade desta feature
> depois do reset por módulo. A Fase 2 deve tratá-lo como componente próprio, não como flag.

**Excluído (não-objetivos):**

- **Apagar pessoas.** Nenhuma carga apaga pessoa, nem as que ficaram sem nenhum registro depois
  do reset de um módulo (ficam no catálogo; limpeza é fora de escopo).
- **Alterar nome, apelidos ou contato já preenchido** de pessoa existente. A única alteração
  permitida é preencher contato **vazio** (Q7c).
- **Mesclar duas pessoas já existentes no banco.** Isso continua na ferramenta de mesclagem
  (`/pessoas/merge`, BR-ACL-019). A aprovação item a item decide ligações e fusões **das
  ocorrências desta carga**, não funde pessoas que já existiam.
- **Tocar outro módulo** que não o da fonte escolhida.
- **Chave nova de identidade** (e-mail, CPF) persistida em `Pessoa`.
- **Liga/desliga de módulo no app** — visibilidade continua por papel; o importador continua sem
  conceder papel (R8 da spec-mãe).
- **Interface web** para o importador; **sync/cron/webhook**.
- **Teto de candidatos** (Q3): nenhuma quantidade de candidatos faz a carga recusar.

## Comportamento

**Escolha da fonte e reset**

- Quando a operadora roda o importador, ela deve nomear a fonte; o sistema lê, reseta e escreve
  **somente** o módulo daquela fonte. As outras fontes não são baixadas nem validadas.
- Quando o módulo da fonte já tem dado (de carga anterior ou criado no app), o sistema deve
  **apagá-lo inteiro** antes de escrever o novo — e a conferência e o desafio digitado devem dizer
  quanto dado do módulo será apagado, para que a dona nunca resete um módulo sem saber que está
  resetando.
- Quando o reset e a escrita terminam, o módulo deve conter **exatamente** o que a planilha tem —
  nada da carga anterior sobrevive nele.
- Quando a execução é interrompida no meio, o registro de execução deve ficar marcado como não
  concluído, e **recarregar a mesma fonte** deve ser o caminho de volta suficiente (o reset apaga o
  estado parcial do módulo).

**Correspondência de pessoas**

- Quando uma ocorrência lida corresponde a uma pessoa existente pela escada (regras 1-2), o sistema
  deve ligar os registros novos a ela, sem criar outra.
- Quando a pessoa existente é um tombstone (absorvida numa mesclagem), o sistema deve ligar à
  pessoa canônica da cadeia.
- Quando a escada dá ambiguidade (regra 3, ou os padrões de prefixo/tokens, ou mais de uma pessoa
  existente elegível), o sistema deve, **por padrão, criar pessoa nova e registrar candidato a
  mesclagem** (Q3), a menos que a dona tenha aprovado aquele item na conferência.
- Quando a fonte é recarregada, as pessoas criadas pela carga anterior dela são pessoas existentes
  como quaisquer outras: a correspondência deve reencontrá-las em vez de duplicar.
- Quando um atendente do AF é lido, ele deve passar pela mesma correspondência (Q7a).
- Quando a execução precisa de um ator sintético, o sistema deve reusar o que já existe naquele
  destino e só criá-lo se não houver (Q7b).
- Quando uma pessoa existente ligada tem contato **vazio** e a ocorrência lida de Almoço ou
  Atendimento traz contato, o sistema deve preencher o contato da pessoa, com audit (Q7c). Quando
  o contato já está preenchido, não altera — nem se for diferente (vira apenas registro no
  relatório).

**Conferência e aprovação item a item**

- Quando a operadora roda o ensaio, a conferência deve listar: quantos registros do módulo serão
  apagados; quantas pessoas serão criadas; cada ligação automática a pessoa existente; e cada
  candidato — **com os nomes dos dois lados** (o da planilha e o da pessoa existente, ou das
  ocorrências entre si) (Q4i).
- Quando a dona revisa a conferência, ela deve poder, **para cada candidato**, aprovar (tratar como
  a mesma pessoa) ou recusar (manter separado); candidato sem decisão segue o padrão de Q3 (pessoa
  nova + candidato registrado).
- Quando a execução real roda, ela deve aplicar exatamente as decisões da conferência revisada —
  e recusar se a conferência ou as decisões não correspondem mais ao que a execução encontraria
  (planilha mudou, ou o catálogo de pessoas mudou desde o ensaio).
- Quando a execução termina, o registro de execução deve dizer qual fonte foi carregada, quanto
  do módulo foi apagado, quantas pessoas foram criadas, quantas ligadas a existentes, quantos
  contatos preenchidos, quantos candidatos aprovados/recusados/sem decisão — **por contagem e
  `pessoaId`/coordenada, sem nomes**.

## Regras e restrições

- **Reset é por módulo e só por módulo.** Todo dado pertencente ao módulo da fonte sai; nenhum dado
  de outro módulo, nenhuma pessoa, nenhum login, nenhum audit. A Fase 2 deve enumerar o que
  pertence a cada módulo (Almoço, Atendimento, Membros) e provar que nada de outro módulo
  referencia o que o reset apaga.
- **Consequência aceita pela dona:** recarregar um módulo já lançado **apaga o que foi registrado
  nele pelo app** desde a carga anterior. É o comportamento pedido ("todos os eventos seriam
  resetados"). O desafio digitado e o runbook devem dizer isso em voz alta.
- **Pessoas nunca são apagadas por uma carga.** Pessoas que ficarem sem registros depois de um
  reset permanecem no catálogo.
- **O critério entre cargas é o mesmo de dentro de uma carga** (Q2 = A). Consequência aceita:
  telefone compartilhado por família liga ocorrências diferentes à mesma pessoa, como hoje.
- **Na dúvida, cria nova e sinaliza** (Q3), sem teto de candidatos.
- **Derivados canônicos únicos:** `pessoas.FoldName` e `pessoas.CanonPhone`, sem terceira cópia.
- **Privacidade:** nomes aparecem **só na tela de conferência** (Q4i). Relatório final, registro de
  execução e logs continuam "coordenada, nunca conteúdo".
- **`Membro.Telefone` (campo restrito, BR-MBR-009):** lido pela correspondência para comparar;
  nunca copiado para contato de pessoa, nunca exibido — nem na conferência (Q9).
- **Preenchimento de contato (Q7c):** só contato vazio, só a partir de Almoço/Atendimento, com audit
  no mesmo commit da alteração (AD-002).
- **Todas as barreiras de produção (1-6) continuam existindo**, reformuladas por fonte; continua
  não existindo `--forçar`. A Barreira 5 deixa de ser "banco vazio" e passa a ser "só o módulo
  desta fonte é apagado/escrito" (Q5), e o desafio da Barreira 4 tem de existir para qualquer
  fonte (Membros não tem data de evento) e nomear o reset.
- **Concorrência:** duas execuções simultâneas — da mesma fonte ou de fontes diferentes — não
  podem produzir duplicata de pessoa nem reset intercalado com escrita. A Fase 2 escolhe o
  mecanismo (precedente: AD-048).
- **Escritas e deleções passam pelos services** com audit no mesmo commit (AD-002), ou por
  mecanismo cuja rastreabilidade a Fase 2 justifique para a deleção em massa do reset.
- **Destino:** linha de comando, sem UI do app. Mobile vs desktop não se aplica.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Membros carregado primeiro (pessoas sem contato — AD-062). Depois Almoço traz "Maria Silva" + telefone | Liga pela escada: nome (regra 2) ou `Membro.Telefone` igual (regra 1, Q9). Contato vazio da pessoa é preenchido com o telefone do Almoço (Q7c) |
| Duas pessoas existentes com o mesmo `nameFold` e a linha nova tem esse nome sem telefone | Ambíguo — pessoa nova + candidato, salvo aprovação item a item |
| Linha nova com telefone igual ao de uma existente e nome diferente | Liga (regra 1, paridade) |
| Linha nova com mesmo nome de uma existente e telefones diferentes | Pessoa nova + candidato (regra 3) |
| Pessoa existente é tombstone | Liga à canônica da cadeia |
| Pessoa existente foi editada no app depois da carga anterior | Correspondência usa o estado **atual** |
| Recarga de Almoço: eventos e reservas criados no app desde a carga anterior | Apagados junto com o resto do módulo; a conferência mostra a contagem |
| Recarga: pessoa que só existia por causa da carga anterior e sumiu da planilha | Fica no catálogo, sem registros no módulo |
| Pessoa existente com contato já preenchido e a planilha traz outro | Não altera; registra por coordenada |
| Atendente do AF que já tem login/pessoa | Liga pela escada (Q7a) |
| Execução interrompida | Registro fica não concluído; recarregar a fonte resolve |
| Catálogo muda entre o ensaio e a execução real | Recusa e pede novo ensaio |
| Candidato sem decisão na conferência | Padrão de Q3: pessoa nova + candidato |
| Destino de teste com seed do e2e populando `pessoas` | Pessoas do seed entram na correspondência; aceitável em teste, registrar no runbook |

## Questões resolvidas — decisões da dona (2026-09-24)

| # | Pergunta | Decisão |
|---|---|---|
| Q1 | Ordem das fontes | **Livre** |
| Q2 | Critério de correspondência com pessoa existente | **A — paridade** com a escada de hoje (contrariando a recomendação B da Fase 1) |
| Q3 | Na dúvida | **Cria pessoa nova + sinaliza candidato**; **sem teto** de candidatos |
| Q4i | Nomes na conferência | **Sim**, os dois lados, **só na tela de conferência** — exceção deliberada a "coordenada, nunca conteúdo" |
| Q4ii | Aprovação | **Item a item já na v1** (contrariando a recomendação tudo-ou-nada — ver aviso de escopo) |
| Q5 | Barreira 5 | Só as coleções do módulo da fonte são exigidas vazias/resetadas; `pessoas` não |
| Q6 | Escrever em produção viva | **Confirmado**, na forma "mescla Pessoas, reseta dados do módulo" |
| Q7a | Atendentes do AF | Entram na mesma correspondência |
| Q7b | Ator sintético | Mesma pessoa reaproveitada entre execuções |
| Q7c | Preencher contato de existente | **Sim**, preenche contato vazio (ver §Confirmação residual) |
| Q8 | Recarregar fonte | **Permitido**; reseta o módulo, preserva pessoas |
| Q9 | `Membro.Telefone` como evidência | **Sim**, só para comparar; nunca copiado nem exibido |
| Q10 | Modo "três juntas" | **Removido** |

Resolvidas por evidência do repositório:

| Pergunta | Resposta |
|---|---|
| Existe chave estável de pessoa entre fontes? | Não — só `phoneKey` + `nameFold` pela escada |
| A resolução de identidade consulta o banco hoje? | Não — pura, em memória |
| Pessoas do app podem colidir com as da carga? | Sim — primeiro login e `POST /pessoas` criam pessoa |
| Existe liga/desliga de módulo? | Não — visibilidade por papel; fora de escopo |

## Confirmação residual — Q7c × AD-062

A resposta de Q7c ("preencher o contato que a fonte nova trouxer") poderia, lida isoladamente,
incluir o telefone da planilha de Membros — o que reverteria AD-062. **Leitura adotada: não
reverte.** O preenchimento vem só de Almoço/Atendimento, e o telefone de Membros continua indo só
para `Membro.Telefone`. Razão: a resposta da própria dona a **Q9** diz que `Membro.Telefone` é
"só para comparar internamente, **nunca copiado**/exibido" — copiá-lo para o contato seria
exatamente copiá-lo. Consequência prática: uma carga de Membros **nunca** preenche contato; só as
de Almoço e Atendimento preenchem.

**CONFIRMADA pela dona em 2026-09-24:** contato só vem de Almoço/Atendimento; Membros nunca
preenche contato; AD-062 continua valendo integralmente.

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (dona, lançamento escalonado)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — Q1-Q10 decididas; Q7c × AD-062 confirmada pela dona (2026-09-24)
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada (não se aplica — CLI)

## Cross-references

- `specs/archive/2026-09-05-importacao-dados-reais-2026/Analyst.md` · `Architect.md` §D3 (barreiras), §D6
  (identidade), §D7 (alvo vazio), §D8 (privacidade do relatório), §R6 (caminho de volta)
- `specs/archive/2026-09-27-importador-fonte-google-sheets/Analyst.md` Q4 · `Architect.md` §D9
- `specs/STATE.md` AD-048 (id determinístico), AD-062 (telefone de Membros), reversão de escopo
  (linha 681)
- `docs/business-rules/controle-de-acesso.md` BR-ACL-019 (mesclagem); BR-MBR-009 (telefone restrito)
- `backend/internal/importacao/identidade.go`, `executar.go`
