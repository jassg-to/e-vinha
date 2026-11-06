# Analyst: Catálogo de Pessoas — Merge de duplicatas (P4)

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Goal / Outcome

**Scope classification:** Large

> Reclassificado de `Medium` (estimativa do ROADMAP) para `Large` na revisão desta
> fase: a consolidação de `Membro` (decisão da dona, ver *Open Questions*) faz a
> mordida tocar quatro pacotes de backend (`pessoas`, `membros`, `almoco`,
> `atendimento`) + frontend + Firestore. Multi-componente = Large pelo Auto-Sizing do
> `CLAUDE.md`.

O catálogo de Pessoas (`specs/archive/2026-07-19-catalogo-pessoas/`, P1) aceita
deliberadamente duplicata em race e em cadastro sem telefone — `CreatePessoa` não
verifica unicidade (`backend/internal/pessoas/service.go:152`). A P1 e a P2
(`catalogo-pessoas-almoco`, fechada 2026-07-31) já ligaram três superfícies de escrita
(Atendimento, Membros, Almoço) que referenciam `pessoaId`. Sem ferramenta de merge, uma
duplicata detectada fica permanente — dado de identidade fragmentado entre dois
registros, histórico de módulo dividido, e autocomplete mostrando a mesma pessoa duas
vezes.

Esta mordida entrega a ferramenta administrativa que resolve uma duplicata já
identificada: escolhe uma pessoa sobrevivente, funde os dados de contato da outra nela,
e re-aponta todas as referências (`Reserva`, incluindo lados de split; `Agendamento`;
`Membro`) para o registro sobrevivente — na mesma operação atômica.

## Scope

**Included:**

- Endpoint que mescla duas `Pessoa`s: operador escolhe qual sobrevive (**target**) e
  qual é descartada (**duplicate**).
- Re-apontamento de `pessoaId` em `Reserva.pessoaId`, `Reserva` (split) `Left.pessoaId`
  e `Right.pessoaId`, `Agendamento.pessoaId` e `Membro.pessoaId`.
- **Consolidação de `Membro`** quando ambas as pessoas têm registro: os dois viram um
  só, preservando `BR-MBR-001` (uma `Pessoa`, no máximo um `Membro`).
- Fusão de `Nicknames` e `UIDs`: união deduplicada dos dois conjuntos.
- `Name` e `Phone` do resultado: o operador escolhe, campo a campo, qual dos dois
  valores originais (target ou duplicate) sobrevive — não é edição livre.
- Autorização restrita a `roles.gestao` (qualquer valor — `"admin"` ou `"delegador"`);
  quando a operação consolida dois `Membro`s, exige também `roles.membros = "secretario"`.
- A `Pessoa` descartada vira **tombstone**: permanece no Firestore, ganha
  `mergedInto`/`mergedAt`, e para de aparecer em `SearchByNome`/`SearchByTelefone`.
- Mutação (tombstone + re-apontamentos + consolidação de `Membro` + audit) na mesma
  transaction (AD-002).
- Rejeição explícita, sem escrita parcial, quando o total de re-apontamentos excede o
  teto de operações de uma transaction do Firestore.
- Tela administrativa (gated por `roles.gestao`) com dois passos: buscar as duas
  pessoas e **comparar** os registros lado a lado (incluindo aviso de consolidação de
  `Membro` e do papel exigido), depois escolher os campos e confirmar.

**Excluded (non-goals):**

- Detecção automática de duplicatas (fila de "possíveis duplicatas" para revisão) — o
  merge é sempre iniciado pelo operador sobre dois registros que ele mesmo escolheu.
- Relaxar `BR-MBR-001` para permitir N `Membro`s por `Pessoa` (períodos de filiação
  como registros separados) — decisão da dona foi consolidar, não multiplicar.
- Merge de mais de duas `Pessoa`s numa única operação: três ou mais duplicatas são
  resolvidas por merges sucessivos de duas em duas.
- Consumir `UIDs` para autorização (continua sendo P5 — vínculo existe no modelo, mas
  a resolução de papéis continua por `users/{uid}`).
- Qualquer mudança de semântica de negócio em `Reserva`/`Agendamento`/`Membro` além do
  re-apontamento de `pessoaId` em si.
- Desfazer/reverter um merge já concluído.
- Edição livre de nome/telefone durante o merge (isso já existe fora desta fatia, se
  existir endpoint de PATCH de Pessoa).

## Behaviour

- **Quando** um operador com `roles.gestao` seleciona duas `Pessoa`s existentes e
  designa uma como sobrevivente (target) e outra como descartada (duplicate), **o
  sistema deve** oferecer a escolha, campo a campo, de qual valor de `Name` e de
  `Phone` sobrevive entre os dois registros originais.
- **Quando** o operador confirma o merge, **o sistema deve**, na mesma operação
  atômica: (a) aplicar os valores de `Name`/`Phone` escolhidos ao target; (b) unir
  `Nicknames` e `UIDs` dos dois registros, deduplicados; (c) re-apontar toda
  referência (`Reserva.pessoaId`, `Reserva` split `Left.pessoaId`/`Right.pessoaId`,
  `Agendamento.pessoaId`) que hoje aponta para o duplicate, para apontar para o target;
  (d) marcar o duplicate como mesclado (`mergedInto` = ID do target, `mergedAt` =
  agora); (e) registrar audit da mutação.
- **Quando** apenas o duplicate tem `Membro` vinculado, **o sistema deve** re-apontar
  esse `Membro.pessoaId` para o target (sem conflito de unicidade).
- **Quando** AMBOS os registros têm `Membro` vinculado, **o sistema deve** consolidar os
  dois num único `Membro` vinculado ao target, preservando `BR-MBR-001`:
  - `dataRegistro` do resultado é a **mais antiga** das duas — a primeira filiação da
    pessoa. O intervalo sem renovação entre um período e outro é, ele próprio, o
    registro de que a pessoa saiu da casa e voltou;
  - `renovacoes` do resultado é a **união** das duas listas, deduplicada por `ano`
    (`BR-MBR-004` — no máximo uma por ano); em conflito de mesmo `ano`, prevalece a
    renovação cuja `data` de registro do fato é mais antiga;
  - `endereco` e `autorizaImagem` do resultado são **escolhidos pelo operador**, campo a
    campo, entre os dois valores originais — mesma mecânica de `Name`/`Phone`;
  - o segundo registro de `Membro` deixa de existir, e o audit da operação identifica
    qual foi absorvido.
- **Quando** o operador seleciona as duas pessoas, **o sistema deve**, antes de pedir
  qualquer escolha de campo, apresentar a comparação dos dois registros lado a lado e
  informar se a mesclagem vai consolidar dois `Membro`s.
- **Quando** o merge exige consolidar dois `Membro`s e o ator **não** tem
  `roles.membros = "secretario"`, **o sistema deve** recusar a operação sem escrita
  alguma — consolidar edita `endereco`, campo restrito ao secretário
  (`BR-MBR-008`/`009`); `roles.gestao` sozinho não basta para esse caso. A recusa deve:
  - aparecer já na **comparação**, antes de o operador escolher qualquer campo, para que
    ele não perca o trabalho ao confirmar;
  - **explicitar o motivo** em pt-BR — que ambas as pessoas têm registro de membro e que
    concluir exige papel de secretário no módulo Membros —, não apenas anunciar o
    requisito;
  - ser aplicada também no servidor, na confirmação, mesmo já tendo sido sinalizada na
    comparação (defesa em profundidade — a comparação é informativa, não o gate).
- **Quando** o ator não pode concluir por falta de `secretario`, **o sistema deve** manter
  a mesclagem inteira bloqueada — nunca mesclar as `Pessoa`s deixando os `Membro`s para
  depois, o que quebraria a atomicidade e deixaria dois registros inconsistentes.
- **Quando** o target ou o duplicate informado já é um tombstone (`mergedInto`
  preenchido), **o sistema deve** seguir o ponteiro até o registro canônico e operar
  sobre ele, informando ao operador qual registro foi efetivamente usado. Cadeias nunca
  passam de um nível, porque toda mesclagem aponta para o canônico do momento.
- **Quando** target e duplicate resolvem para o **mesmo** registro canônico, **o sistema
  deve** rejeitar — não há o que mesclar.
- **Quando** o operador busca pessoas (`SearchByNome`/`SearchByTelefone`) após um
  merge, **o sistema deve** excluir da resposta qualquer `Pessoa` com `mergedInto`
  preenchido.
- **Quando** o total de escritas necessárias para re-apontar todas as referências do
  duplicate excede o teto de operações de uma transaction do Firestore, **o sistema
  deve** rejeitar o merge inteiro (nenhuma escrita parcial) com mensagem clara em
  pt-BR.
- **Quando** target e duplicate são a mesma `Pessoa`, ou qualquer um dos dois IDs não
  existe, **o sistema deve** rejeitar o merge antes de qualquer escrita.

## Rules & Constraints

- Validar `roles.gestao` (qualquer valor) do ator antes de qualquer I/O. Quando a
  operação consolida dois `Membro`s, exigir também `roles.membros = "secretario"`.
- `BR-MBR-001` continua valendo em todo estado observável: nenhuma `Pessoa` termina o
  merge com mais de um `Membro`.
- `BR-MBR-004` continua valendo no `Membro` consolidado: no máximo uma renovação por
  ano coberto.
- `emDia` continua **derivado, nunca armazenado** (`BR-MBR-002`) — a consolidação não
  grava status, só reorganiza `dataRegistro` e `renovacoes`.
- Mutação inteira (tombstone da duplicate + todos os re-apontamentos + audit) na
  MESMA transaction — nunca duas escritas independentes (AD-002).
- `Name`/`Phone` resultantes são sempre um dos dois valores originais — nunca um valor
  novo digitado no momento do merge.
- `Nicknames` e `UIDs` resultantes são a união deduplicada dos dois conjuntos
  originais.
- Nenhuma busca do catálogo (`SearchByNome`/`SearchByTelefone`) retorna `Pessoa` com
  `mergedInto` preenchido.
- Merge nunca produz cadeia de tombstones: um ID informado que já é tombstone é
  resolvido ao canônico antes de qualquer decisão, e `mergedInto` sempre aponta para um
  registro vivo.
- `PhoneKey`/`NameFold` do target são recalculados a partir do `Name`/`Phone`
  escolhidos (mesma lógica de `foldName`/`canonPhone` já usada em `CreatePessoa`).

## Edge Cases

| Scenario | Expected behaviour |
|----------|--------------------|
| Target e duplicate são o mesmo ID | 400, rejeitado antes de qualquer escrita |
| Target ou duplicate não existe | 400 ("pessoa não encontrada") |
| Um dos dois IDs já é tombstone | Resolve ao canônico via `mergedInto` e opera sobre ele; a resposta informa qual registro foi usado |
| Após resolver, os dois lados são o mesmo registro | 400 — não há o que mesclar |
| Três ou mais duplicatas (A, B, C) | Merges sucessivos aos pares, em qualquer ordem; se o operador mirar um tombstone, a resolução ao canônico corrige sozinha |
| Ambos têm `Membro` vinculado | Consolida num só: `dataRegistro` mais antigo, `renovacoes` unidas e dedupadas por ano, `endereco`/`autorizaImagem` escolhidos pelo operador; o segundo `Membro` deixa de existir |
| Ambos têm `Membro` e o ator não é `secretario` | Sinalizado já na comparação, com o motivo explícito; 403 no servidor se a confirmação vier mesmo assim. Nenhuma escrita, nem parcial |
| Ator só-`gestao` abre a comparação de duas pessoas com `Membro` | Vê que a mesclagem consolida dois registros de membro e que precisa de `secretario`, mas não vê `endereco` de nenhum dos dois (`BR-MBR-009` intacta) |
| Admin trava no requisito de `secretario` | Sai sozinho: `BR-ACL-009` deixa admin atribuir módulos a si mesmo. Delegador sem `roles.membros` não sai (`BR-ACL-011`) e precisa de um admin |
| Ambos têm `Membro` com renovação no MESMO ano | Dedupada: prevalece a de `data` de registro do fato mais antiga |
| Ambos têm `Membro`, com anos de renovação disjuntos e um vão entre eles | União preserva o vão — é o registro de que a pessoa saiu e voltou |
| Só o duplicate tem `Membro` vinculado | `Membro.pessoaId` é re-apontado para o target, sem conflito e sem exigir `secretario` |
| Só o target tem `Membro` vinculado | Nada a fazer no `Membro` |
| Nicknames repetidos entre os dois registros | União deduplicada, sem entradas repetidas |
| `UIDs` sobrepostos entre os dois (hoje sempre `[]`, mas modelo permite) | União deduplicada |
| Volume de re-apontamentos excede o teto de operações de uma transaction | Merge inteiro rejeitado, nenhuma escrita parcial, mensagem clara em pt-BR |
| Duplicate tem telefone canonizável e target não tem telefone algum | Operador escolhe explicitamente qual dos dois `Phone` sobrevive (sem auto-preferência) |
| Split de Reserva com `Left.pessoaId` == duplicate e `Right.pessoaId` == duplicate na mesma reserva | Ambos os lados são re-apontados para o target |

## Open Questions

| Question | Answer |
|----------|--------|
| Quem pode mesclar duplicatas de Pessoa? | `roles.gestao` (qualquer valor — admin ou delegador), não o mesmo acesso amplo do catálogo hoje (atendimento/membros/almoco) — decisão do usuário |
| Como resolver conflito de nome/telefone entre os dois registros? | Operador escolhe campo a campo, entre os dois valores originais; nicknames são unidos automaticamente — decisão do usuário |
| O que fazer quando ambas as pessoas já têm `Membro` vinculado (hoje `pessoaId` é único por Membro)? | Consolidar num único `Membro`; `BR-MBR-001` fica de pé — decisão do usuário. Substitui a resposta anterior ("manter só o da sobrevivente, órfão sinalizado no audit"), descartada quando a dona explicou o cenário real: sócio que sai da casa e volta anos depois tem hoje duas entradas, e isso é legítimo, não anomalia. O vão de anos entre as renovações unidas é o que registra a saída |
| Pessoa que saiu e voltou deve virar N `Membro`s (um por período) em vez de um consolidado? | Não — consolidar. Relaxar `BR-MBR-001` obrigaria rever listagem, derivação de `emDia` e detalhe do módulo Membros inteiro; a dona escolheu manter 1:1 — decisão do usuário |
| Três ou mais duplicatas da mesma pessoa: como resolver? | Merges sucessivos aos pares. Um ID tombstoned informado é resolvido ao canônico em vez de rejeitado, então qualquer ordem funciona — correção feita na revisão desta fase, substituindo a proibição de "merge encadeado" que constava no rascunho |
| Um ator com `roles.gestao` mas sem `roles.membros = "secretario"` pode ver/escolher `endereco` ao consolidar? | Não — `BR-MBR-008`/`009` restringem `endereco` ao secretário. Consolidação de dois `Membro`s exige os dois papéis; merge sem colisão de `Membro` exige só `roles.gestao`. Interpretação técnica do Analyst para não abrir brecha na BR — a confirmar na revisão |
| Quem não tem `secretario` descobre o bloqueio quando? | Já na comparação, antes de escolher qualquer campo — não só ao confirmar. O gate real continua no servidor; a comparação é aviso, não autorização — decisão do usuário |
| O aviso revela que as duas pessoas têm registro de membro? | Sim, explicitamente — a dona preferiu o motivo claro à ocultação. Aceita a divulgação de *existência* de filiação a quem tem `roles.gestao`; os campos restritos (`endereco`, telefone) continuam invisíveis — decisão do usuário |
| O que acontece com a `Pessoa` descartada após o merge? | Vira tombstone (`mergedInto`/`mergedAt`), não é deletada — decisão do usuário |
| Como tratar volume de re-apontamento que excede o limite de uma transaction? | Transaction única; se exceder o teto, rejeita explicitamente sem escrita parcial — decisão do usuário |
| `Name`/`Phone` aceitam edição livre durante o merge, além de escolher entre os dois valores originais? | Não — só escolha entre os dois valores existentes; interpretação técnica proposta pelo Analyst, a confirmar na revisão desta fase |

## Analyst Checklist

- [x] Goal is tied to a specific user need
- [x] Scope boundaries are explicit — what's in and what's out
- [x] All ambiguities resolved — no open questions remain (2 últimas linhas são interpretação técnica default, não decisão de negócio — a confirmar na revisão)
- [x] Behaviour is declarative, not prescriptive
- [x] Edge cases are identified and handled
- [x] Non-goals prevent scope creep
