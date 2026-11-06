# Delta: Dump de produção para teste

> Delta de especificação — o que muda em relação ao sistema atual.
> **Fechado em 2026-09-04**, junto com o `Analyst.md`.

A ferramenta em si é greenfield — não existe dumper, cliente Firestore fora do backend em
execução, nem `cmd/` além do servidor. Este Delta existe pelo mesmo motivo do da feature irmã: a
**superfície de desenvolvedor e a postura de segurança do repositório** mudam para todo mundo, não
só para quem roda o comando. E aqui uma delas muda uma postura escrita **nesta mesma semana**.

## ADICIONADO

- **Primeiro caminho de leitura de produção a partir de uma máquina local.** Até hoje nada fora do
  Cloud Run falava com `evinha-6fc89`. A leitura é autenticada por ADC da identidade Google da
  dona (Q4) — sem chave em disco.
- **`gcloud` na caixa de ferramentas do projeto.** Hoje não está instalado na máquina e não é
  citado em `mise.toml`; é citado apenas como pré-requisito de um runbook manual
  (`DATA_RESET_P5.md`). Passa a ser dependência real de uma ferramenta do repositório.
- **Ferramenta administrativa de linha de comando** — a primeira do projeto. Onde ela vive
  (`backend/cmd/`, `scripts/`, outro lugar) e que convenção de flags usa são decisões da Fase 2:
  o repositório **não tem precedente** de CLI própria. `scripts/` hoje só tem `e2e-ci.sh` e
  `stack-status.mjs`, ambos auxiliares de CI/dev, nenhum com flags nem confirmação interativa.
- **Remapeamento de identidade entre projetos Firebase** — conceito novo no repositório: o UID
  do Auth deixa de ser tratado como identificador absoluto e passa a ser tratado como identificador
  **por-ambiente**, com o e-mail como ponte. Nada no sistema pensava assim antes.
- **Um caminho destrutivo operado pela dona sem passar por runbook** _(Q5)_. Apagar coleções de um
  ambiente sempre foi procedimento conduzido, escrito, com autorização no momento
  (`DATA_RESET_P5.md`). Passa a ser uma opção dentro de um comando. Continua exigindo confirmação
  explícita, mas a fricção cai — e isso é mudança de postura, não detalhe de UX.

## MODIFICADO

- **A postura do repositório sobre produção.** Antes — e por escrito, no `Analyst.md` da
  `importacao-dados-reais-2026`, de 2026-09-04 — a regra era: *produção é estruturalmente
  inalcançável a partir da máquina de desenvolvimento*. **Agora ela é alcançável para leitura, e
  inalcançável para escrita.** A garantia deixa de ser "não existe caminho" e passa a ser "existe
  caminho, e ele é assimétrico". É uma garantia mais fraca e mais difícil de manter, e o Critic
  deve tratá-la como o ponto mais frágil desta spec. O não-objetivo de escrita em prod continua
  duro nas duas features; o que muda é que aqui existe um cliente conectado a prod no mesmo
  processo que escreve em outro lugar.
- **O mecanismo do AD-011 deixa de bastar sozinho.** `FIRESTORE_EMULATOR_HOST` é global ao
  processo: ela distingue "emulador" de "projeto real", mas **não** distingue origem de destino
  quando os dois coexistem. Este é o primeiro processo do projeto em que a variável de ambiente
  não pode ser o interruptor. O AD-011 não é revogado nem enfraquecido — continua valendo
  integralmente para o backend e para os testes; o que fica registrado é que ele **não cobre**
  esta classe de processo, e que assumir que cobre é o caminho para o dump ler um emulador vazio
  achando que é produção.
- **`.gitignore`, camada 2.** Hoje ela lista extensões de planilha (`*.xlsx`, `*.csv`, ...). Se o
  dump gerar artefato intermediário em disco, a extensão dele (`.json`, `.ndjson`) **não está
  coberta** — e `.json` não pode ser ignorado em massa neste repositório, que tem `package.json`,
  `firebase.json`, `firestore.indexes.json` versionados. A cobertura terá de ser por **caminho**
  (uma área ignorada própria), não por extensão. É a primeira vez que as duas camadas da irmã não
  servem copiadas.
- **`mise.toml`.** Ganha (ou não) o `gcloud`; se ganhar, é bump multi-arquivo com a armadilha já
  documentada em `tooling.md` §1.
- **O `justfile` como caminho canônico do loop de dev.** Ganha uma recipe cuja execução tem
  consequência **fora** da máquina (leitura faturada em produção) e consequência destrutiva
  **dentro** dela (limpeza do destino). Todas as recipes de hoje são inócuas ou locais. Um
  `just <algo>` digitado por engano passa a poder doer.

## REMOVIDO

- Nada. Nenhum comportamento, endpoint, coleção, regra ou garantia existente é retirado. A
  postura sobre produção é **estreitada**, não removida: escrita continua proibida por construção;
  o que passa a existir é leitura.
