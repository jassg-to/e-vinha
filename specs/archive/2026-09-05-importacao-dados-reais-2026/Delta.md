# Delta: Importação de dados reais 2026

> Delta de especificação — o que muda em relação ao sistema atual.
> **Fechado em 2026-09-04**, depois da rodada de inspeção e da resposta da dona sobre R4. A
> inspeção acrescentou um item em MODIFICADO (a suspensão das três guardas de data) e um em
> ADICIONADO (a capacidade como insumo humano); nada em REMOVIDO.
>
> ⚠️ **Reaberto no mesmo dia, durante a Fase 2, por duas decisões da dona** — as **duas últimas
> entradas de MODIFICADO**: produção vira destino legítimo (revertendo a postura da Fase 1) e a
> suspensão de guarda vira configuração por BR com default `aplicar` (e as guardas são **quatro**,
> não três). Nada foi apagado; as entradas anteriores levam ponteiro para as novas.

A feature em si é greenfield — não existe importador, seeder de produção nem parser de arquivo
no repositório. Este Delta existe por causa da **superfície de desenvolvedor**: higiene de git e
loop de dev mudam para todo mundo que clona o repo, não só para quem roda a importação.

## ADICIONADO

- **Pasta de dados pessoais reais fora do git** (`dados-reais/`). Primeira vez que a árvore de
  trabalho deste repositório hospeda dado pessoal real. _(já feito — `Analyst.md` §Área de
  trabalho)_
- **Processo de importação** que lê planilhas e popula banco de teste, com alvo verificado antes
  de qualquer I/O, relatório por coordenada e reexecução sem duplicar.
- **Segundo alvo de escrita legítimo além do emulador**: o projeto `test-evinha` na nuvem, por
  intenção explícita + confirmação digitada. Hoje nada no repositório escreve em Firestore remoto
  fora do backend em execução no Cloud Run — este é o primeiro caminho local que pode.
- **Registro de execução de importação** no banco de teste, para que seu estado nunca tenha
  origem inexplicável.
- **Documentação do esquema esperado das três planilhas** — cabeçalhos e tipos, nunca linhas.
- **Um insumo humano ao lado dos arquivos: a capacidade dos cinco eventos de Almoço**
  _(acrescentado 2026-09-04 — R4, decisão da dona)_. A inspeção provou que `almoco.xlsx` não
  contém capacidade nenhuma (o que parecia ser é uma fórmula de total realizado), e a dona
  recusou tanto derivar do realizado quanto usar placeholder. **Valor fornecido por ela:
  `meatCapacity = 80` e `veganCapacity = 10`, iguais nos cinco eventos — estimativa, não dado
  histórico** (a capacidade nunca foi registrada em lugar nenhum; 80/10 é a faixa que ela
  reconhece). Isso torna a importação do Almoço dependente de um input que **não é um arquivo
  dela na pasta** — é a primeira vez que o processo precisa de dado fornecido pela operadora, e
  por isso aparece aqui e não só no `Analyst.md`. Ausente ou incompleto = falha dura do Almoço
  (os outros dois arquivos seguem), com as datas sem capacidade nomeadas em pt-BR. _(o valor está
  fechado; a Fase 2 decide o mecanismo — arquivo na área ignorada, flag ou tabela no importador)_

## MODIFICADO

- **`.gitignore`** — antes ignorava build, segredos e artefatos de ferramenta; **agora também
  ignora dado pessoal, em duas camadas** (pasta inteira + extensão de planilha em qualquer
  caminho). A camada 2 tem alcance sobre o repositório todo: um `.csv` legítimo que alguém queira
  versionar no futuro passa a precisar de exceção nomeada. _(já feito)_
- **Gate de pre-commit (`lefthook.yaml`)** — antes: gofmt, prettier, eslint, `gitleaks`,
  conflict-check. **Agora também recusa arquivo de planilha**, inclusive forçado com
  `git add -f`, que as duas camadas de `.gitignore` não alcançam. Muda o que todo desenvolvedor
  sente ao commitar, e por isso está aqui e não em ADICIONADO. _(pendente)_
- **Postura sobre `gitleaks`** — antes, o pre-commit era descrito como o gate de segredos do
  projeto, e o `.gitleaks.toml` documenta os três lugares que precisam concordar. **Agora fica
  registrado por escrito que ele não cobre dado pessoal** (PII não tem assinatura; `.xlsx` é ZIP
  binário) e que a proteção é outra. É correção de uma suposição, não uma mudança de ferramenta.
- **Superfície de comandos do loop de dev** — o `justfile` é o caminho canônico e injeta as vars
  de emulador (AD-011). A importação é operação de dev com risco de alvo e cabe nele; ficar de
  fora empurraria a dona para um comando cru sem as vars, que é exatamente o failure mode do
  AD-011. _(pendente — a Fase 2 decide a forma)_

- **Primeiro caminho de escrita que não passa pelas validações de data dos services**
  _(acrescentado 2026-09-04, pela inspeção)_. Antes: toda escrita nas coleções de Almoço e AF
  passava pelas regras de criação, incluindo as três guardas que recusam data passada
  (`BR-ALM-EVT-002`, `BR-AF-AGD-004`, `BR-AF-PSS-011`). **Agora existe um caminho de carga
  histórica em que essas três não se aplicam** — e só essas três, com a lista fechada no
  `Analyst.md` §Regras e a compensação de contar no relatório o que cada uma teria recusado.
  _(**Corrigido em 2026-09-04, pela Fase 2:** são **quatro**, não três — `BR-ACL-014` faltava na
  lista, e a suspensão deixou de ser fixa. Ver a última entrada deste MODIFICADO.)_
  Não é relaxamento de invariante de modelo: nenhum documento fica inconsistente por ter data
  passada. É a diferença entre guarda de digitação e invariante, escrita pela primeira vez neste
  repositório. Está em MODIFICADO, e não em ADICIONADO, porque muda o que "a regra vale sempre"
  significa para quem ler as BRs depois. _(pendente — a Fase 2 decide por onde o caminho entra)_

- **Produção (`evinha-6fc89`) vira destino legítimo do importador** _(acrescentado 2026-09-04,
  durante a Fase 2, por decisão da dona)_. **Esta entrada reverte uma decisão que este mesmo
  documento e o `Analyst.md` tratavam como fechada**, e por isso está aqui em MODIFICADO, com a
  decisão anterior citada literalmente:

  > _Antes (Fase 1, `Analyst.md` §Excluídos):_ "Importação para produção (`evinha-6fc89`) —
  > não-objetivo duro desta feature. Não é 'desencorajado': o processo deve ser **incapaz** de
  > alvejar prod, não meramente relutante."

  _Agora:_ produção é o terceiro destino, com proteção **estruturalmente mais forte** que a de
  teste — não a mesma. Razão, nas palavras da dona: _"Esse importador tem função dupla de
  inicializar o banco de produção com dados reais e o banco de teste com dados usáveis"_, e,
  confrontada com o preço, _"Precisa mesmo escrever em produção."_ Justificativa técnica e os
  seis requisitos que a Fase 2 passa a dever em troca estão em `Analyst.md` §Reversão de escopo;
  o desenho, em `Architect.md` §D3.

  **O que isto muda para quem não roda a importação:** passa a existir, no repositório, um
  binário capaz de escrever no banco de produção. Não existia nenhum — o único caminho de escrita
  em prod era o backend em execução no Cloud Run, atrás de Auth e de papel. Por isso está em
  MODIFICADO e não em ADICIONADO: muda a superfície de risco do repositório inteiro, não só a
  rotina de quem importa.

- **Suspensão de regra de data vira configuração digitada, não modo implícito da ferramenta**
  _(acrescentado 2026-09-04, durante a Fase 2, a pedido da dona)_. O item anterior sobre as três
  guardas descrevia uma suspensão fixa, por identidade do binário. A dona pediu _"uma configuração
  de manipulação de data"_, e o desenho mudou: cada guarda é configurável por BR, **o default é
  aplicar** (idêntico a produção), suspender exige a operadora nomear a regra, e a política
  efetiva vai para o relatório e para o documento de execução. Some junto a quarta guarda que a
  Fase 2 descobriu (`BR-ACL-014`, janela de edição de 90 dias), que a Fase 1 não tinha catalogado
  e que sozinha zeraria as 278 reservas do Almoço. Detalhe em `Architect.md` §D4.

## REMOVIDO

- Nada. Nenhum comportamento, endpoint, coleção ou regra existente é retirado ou substituído.
  A importação escreve nas coleções que já existem, pelo modelo que já vale. As **quatro** guardas
  de data acima **não são removidas do sistema** — continuam valendo integralmente para toda
  escrita de usuário, e **por default valem também para a carga**; só deixam de valer quando a
  operadora nomeia a regra, execução por execução, e o registro fica no relatório e no documento
  de execução.
