# Architect: Contato de Pessoa e links de WhatsApp por username

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em [tasks.md](tasks.md).

Entrada: [Analyst.md](Analyst.md) + [Delta.md](Delta.md), ambos fechados sem questão aberta (gate da Liz, 2026-09-16).

## Abordagem

Estender os módulos existentes. **Nenhum pacote Go novo, nenhuma coleção Firestore nova, nenhuma rota nova.** A feature é composta de seis decisões de design (D6 acrescentada no harden) que se encaixam em padrões já vivos no repositório.

### D1 — `pessoas/{id}.phone` é renomeado para `contact`, na persistência e no wire

> **Revisado em 2026-09-16, a pedido da Liz.** A primeira versão desta decisão mantinha `phone` com o argumento de que renomear a chave persistida seria uma migração de dados. **Essa premissa era falsa e a decisão foi revertida.** O e-vinha está pré-lançamento com banco limpo: não existe "documento existente em produção" para quebrar, a base pode ser esvaziada e recriada à vontade nesta fase, e a migração de verdade em curso é a do importador — não uma migração de schema. O registro do erro fica aqui de propósito: o raciocínio original aplicava a um sistema em produção uma cautela que este sistema ainda não precisa ter, e esta é a janela mais barata da vida do projeto para acertar o nome.

**Decisão: renomear para `contact`** — a chave no Firestore, o campo Go e o nome no wire.

#### Por que renomear, mesmo se a migração custasse algo

O argumento decisivo não é economia de migração; é que **manter `phone` cria uma armadilha concreta neste exato diff**. Com o campo novo de Membros (D4), `MembroView` passaria a carregar:

```
Phone     → o contato da Pessoa      (visível a qualquer papel, BR-ACL-015)
Telefone  → o telefone de Membros    (visível só a secretario, BR-MBR-009)
```

Dois campos lado a lado na mesma struct, com nomes quase sinônimos, em dois idiomas, e com **regras de privacidade opostas**. É precisamente a forma de confusão que produz vazamento: basta alguém preencher o campo errado no `toView` para o telefone restrito sair para todo mundo. Renomeando, o par vira `Contact` vs `Telefone` — autoexplicativo, e a diferença de nome carrega a diferença de regra.

Razões acessórias, todas na mesma direção:

- **`phone` passou a mentir.** O campo aceita telefone, username ou texto livre desde `BR-AF-AGD-020`; o nome descreve um terço do domínio dele. Todo leitor futuro será induzido ao erro.
- **Encerra a divergência de três vocabulários.** Hoje a UI diz "telefone", o Almoço expõe `Reserva.contact` e o Firestore guarda `phone` — três nomes para um dado. O rename **colapsa os três em um**; o `Reserva.contact`, que hoje é a exceção, vira a regra.
- **Custo cresce monotonicamente.** Depois do lançamento isto vira migração de verdade, com backfill e leitura dupla. Agora é `git grep`.

#### Por que `contact` e não `contato`

Convenção **por coleção**, que o repositório já segue: `pessoas` tem campos em inglês (`name`, `nameFold`, `nicknames`, `uids`, `createdAt`, `mergedInto`), enquanto `membros` tem campos em pt-BR (`endereco`, `dataRegistro`, `renovacoes`, `autorizaImagem`). `contact` respeita a coleção onde o campo mora e casa com o `Reserva.contact` já existente. Efeito colateral bem-vindo: o campo novo de Membros permanece `telefone` (pt-BR, na coleção pt-BR), e a diferença de idioma passa a **reforçar** visualmente que são dados de módulos diferentes, em vez de confundir.

#### Escopo do rename — e o que NÃO é renomeado

Renomeia-se o campo que carrega o **contato da Pessoa**, em toda a sua propagação: a chave Firestore, `Pessoa.Phone`, os payloads de criação/edição, e as views derivadas por join nos outros módulos (`Agendamento`, `Passe`, `Prescricao`, `Servico`, `MembroView`, `Origem` do merge). Renomear só a origem e deixar as views em `phone` apenas moveria a inconsistência de lugar.

**Permanecem como estão, de propósito:**

- **`phoneKey`** — ele guarda de fato uma chave de telefone E.164, e só existe quando o contato classifica como telefone. O nome está correto e continua correto ao lado de `usernameKey` (D3). As duas chaves derivadas passam a ser nomeadas pelo que **contêm**, e o campo bruto pelo que **é** — que é a nomenclatura certa.
- **`telefone` de Membros** — pt-BR, na coleção pt-BR, e genuinamente um telefone.

#### O risco real que o rename cria

Não é migração: é que **Firestore lê mapa por string literal e não há verificação de tipo**. `data["phone"].(string)` num site esquecido devolve string vazia silenciosamente — sem erro de compilação, sem pânico, sem log. Contato some da tela e ninguém percebe até alguém reclamar.

O inventário exato está levantado (5 leituras por literal, 2 escritas de produção + as seeds de e2e em `global-setup.ts:127,249` e `vinculo.test.ts:99`, 10 campos de struct **+ `InscricaoView.Telefone`**, que o harden R2-W2 achou) e virou passos próprios; a mitigação está em **R9**.

### D2 — Classificação do contato é uma função pura, derivada na leitura, com implementação em Go **e** em TypeScript

A regra de roteamento decidida no gate (telefone / `@username` / username pelado / `ig:handle` / texto livre) precisa existir nos dois lados por razões diferentes e não-negociáveis:

- **TypeScript** (`frontend/src/lib/`) — decide o *link exibido*. Já é onde `contactLink` mora.
- **Go** (`backend/internal/pessoas/`) — decide a *chave de busca derivada* gravada no documento (D3). Não dá para delegar ao cliente: a chave é persistida, e o backend é a única autoridade de escrita.

Isso cria **duplicação deliberada de uma regra de negócio em duas linguagens** — o maior risco da feature, endereçado em *Riscos* com uma tabela de vetores compartilhada entre as duas suítes de teste. A alternativa (o cliente mandar a classificação no payload) foi rejeitada: seria dado de confiança vindo do browser determinando chave de busca persistida, e `BR-AF-AGD-020` manda o backend não confiar no formato do que chega.

A classificação **não é persistida** como discriminador — é recalculada a cada leitura (exibição) e a cada escrita (chave). Não-objetivo do `Analyst.md` respeitado: o contato continua string livre.

#### Contrato de classificação — o que as duas linguagens compartilham (harden R1-B3, R1-W12)

> **Atualizado em 2026-09-23 (quick fix pós-implementação, decisão da Liz):** `CanonPhone` passou a inferir o país como `guessE164`, porque 117 dos 152 contatos importados vinham sem "+" e ficavam fora da busca. O parágrafo abaixo e o exemplo `4165551234` mais adiante descrevem o estado anterior e ficam como registro. A tabela de tipos não muda; só a coluna *Go deriva* do ramo telefone passa a produzir chave também para 10 ou 11 dígitos sem "+" — `4165551234` agora deriva `phoneKey="+14165551234"` (infere `+1`, mesmo comportamento do `guessE164` do TS), não mais `phoneKey=""`. Ver *Quick Tasks* do STATE.md.

As duas implementações compartilham **o tipo** (`telefone` | `username` | `instagram` | `livre`), **não** a canonização do telefone. Isso é deliberado, porque as duas canonizações de telefone **já divergem hoje** e não devem ser unificadas por esta feature: `pessoas.CanonPhone` (Go) exige `+` explícito (`e164Re = ^\+[1-9]\d{7,14}$`) e **não** infere país — `4165551234` não canoniza; `guessE164` (TS) infere `+1`/`+55` para 10/11 dígitos. Mudar `CanonPhone` para inferir país alteraria o `phoneKey` gravado e a Regra 1 de identidade do importador (`importacao/identidade.go:72,229`) — fora de escopo.

Por isso o ramo "telefone" é definido por **forma**, idêntico nos dois lados, e a chave/link é derivada depois, cada lado com sua função:

| Ordem | Tipo | Critério de forma (sobre `trim(raw)`) | Go deriva | TS deriva |
|---|---|---|---|---|
| 1 | `instagram` | prefixo `ig:` (case-insensitive); handle = resto após `trim` e sem `@` líder, casando `^[A-Za-z0-9._]{1,30}$` | nenhuma chave | `instagram.com/<handle>` |
| 2 | `username` | prefixo `@`; handle = resto **em minúsculas**, casando a gramática | `usernameKey = handle` | `wa.me/<handle>` |
| 3 | `telefone` | **sem nenhuma letra**, ≥1 dígito, só `[0-9+()\s.\-]` | `phoneKey = CanonPhone(raw)` (pode ser `""`) | link via `guessE164`+`waMeUrl` (≥8 dígitos, como hoje; senão sem link) |
| 4 | `username` | pelado, casando a gramática **como está** (sem baixar caixa) | `usernameKey = raw` | `wa.me/<raw>` |
| 5 | `livre` | qualquer outra coisa (inclui `ig:` sem handle válido, `@` sem handle válido) | nenhuma | sem link |

**Gramática** (a simplificada decidida no gate, não a completa da Central de Ajuda): `^(?=.*[a-z])[a-z0-9._]{3,30}$` — em Go, sem lookahead: regex `^[a-z0-9._]{3,30}$` **e** `strings.ContainsAny(s, "abcdefghijklmnopqrstuvwxyz")`.

**Caixa — regra explícita.** No ramo `@`, o handle é baixado para minúsculas **antes** da gramática (`@Maria.Silva` → username `maria.silva`): o `@` já declara intenção, então a caixa é ruído. No ramo pelado a gramática é aplicada **sem** baixar caixa (`Maria.Silva` → `livre`): é o que mantém `"Maria"`, `"Recado"` e nomes próprios como texto (edge case do `Analyst.md`). **Na busca** (`?contato=`) a entrada é baixada para minúsculas **antes** de classificar — busca é consulta, falso-positivo não custa nada, e o `Analyst.md` exige achar "sem depender de diferença de maiúsculas".

A **tabela de vetores compartilhada** (R1) assere só a coluna **tipo** nos dois lados; a coluna de chave (`phoneKey`/`usernameKey`) é só-Go e a de `href` é só-TS. `4165551234` é `telefone` nos dois lados — Go deriva `phoneKey="+14165551234"` (infere `+1`, pós quick fix de 2026-09-23; ver nota no início desta seção), TS deriva link `+1`.

### D3 — Chave de busca: campo derivado novo `usernameKey`, irmão de `phoneKey`, em vez de sobrecarregar `phoneKey`

`pessoas/{id}` já tem dois campos derivados-persistidos com esse exato papel: `nameFold` (prefixo) e `phoneKey` (igualdade). O campo novo é o terceiro da mesma família.

**Por que não reusar `phoneKey`:** ele guarda E.164 e é consultado por igualdade. Enfiar username no mesmo campo mistura dois espaços de valor num índice só, e um `Where("phoneKey","==",q)` deixaria de ter significado único. Separar mantém cada chave com um domínio fechado e preserva o curto-circuito que hoje protege contra `Where(phoneKey,"==","")` — que casaria **todas** as pessoas sem telefone.

**Propriedade preservada (importante):** ambas as buscas atuais usam **índice single-field automático, sem composite** (`AD-038`), e `firestore.indexes.json` não tem nenhuma entrada para `pessoas`. Uma igualdade sobre um campo só mantém isso — **o arquivo de índices não é tocado.**

**Derivação única, exportada (harden R1-B1).** As duas chaves saem de **uma** função exportada do pacote `pessoas` — `DerivarChavesContato(raw string) (phoneKey, usernameKey string)` em `contato.go` —, chamada por **todo** caminho que grava o contato: `CreatePessoa`, `UpdatePessoa` **e** `pessoasmerge.Merge` (`service.go:864-869`, que hoje recalcula só `phoneKey` inline com `CanonPhone`). Motivo: o merge regrava a `Pessoa` alvo **inteira** com `tx.Set(targetSnap.Ref, pessoas.PessoaData(target))`, a partir de um leitor local (`pessoasmerge/service.go:59 snapToPessoa`) que só conhece os campos que lista. Se esse leitor não ler `usernameKey` e o merge não a recalcular, **toda mesclagem apaga a `usernameKey` do alvo** — a pessoa fica inencontrável por username em silêncio. `admin/service.go:209,260` e `admin/vinculo_service.go:187` também gravam via `PessoaData`, mas com contato vazio (pessoa nascida do login) — chaves `""` corretas, basta `PessoaData` serializar o campo novo.

**Sem backfill, por desenho.** `usernameKey` é calculado na criação e recalculado em toda edição de contato. Documento antigo simplesmente não tem a chave (zero value `""`), o que é o valor correto para contato que é telefone. O único caso que ficaria de fora — `Pessoa` criada antes desta feature cujo contato já era um `@handle` — é irrelevante na prática: banco pré-lançamento e limpo, e o importador cria via `CreatePessoa`, que passa a calcular a chave. Registrado em *Riscos*.

### D4 — Telefone de Membros: clone estrutural de `endereco`, não campo genérico com filtro

O `Analyst.md` fixa o mecanismo de `BR-MBR-009` em quatro partes. A implementação **espelha `endereco` campo a campo**, porque cada uma dessas partes já existe em código funcionando e testado:

| Parte | Como `endereco` faz hoje | O campo novo faz igual |
|---|---|---|
| Mora no documento do módulo | `membros/{id}.endereco`, em `MembroData` | `membros/{id}.telefone` |
| Omitido da resposta, não vazio | `MembroView.Endereco *string` + `omitempty` | `MembroView.Telefone *string` + `omitempty` |
| Preenchido só para `secretario` | ramo `if callerRole == PapelSecretario` em `toView` | mesmo ramo, mesma função |
| Escrita restrita ao mesmo papel | `UpdateMembro` sob `requireSecretario`, `json.RawMessage` (`AD-003`) | idem |

Ganho de segurança dessa escolha: `toView` é o **ponto único** por onde todas as respostas do módulo passam (list, get, create, renovação, update, delete). Pendurar o campo novo no mesmo `if` que já filtra `endereco` significa que nenhum caminho de resposta pode esquecê-lo — o filtro é estrutural, não repetido em seis lugares.

O endpoint externo coberto por `BR-MBR-009` (`GET /pessoas/merge/preview`) já tem o mecanismo montado: `membroResumoFromMembro(m, showEndereco)` recebe o booleano de papel. O campo novo entra **no mesmo booleano**, que passa a se chamar por aquilo que de fato representa (visibilidade de campo restrito), não por um campo só.

**Sem fallback**, conforme o `Analyst.md`: `telefone` vazio é "não informado" e nunca é preenchido a partir de `pessoas/{id}.phone`. Um fallback recriaria por herança exatamente o vazamento que a restrição evita.

### D5 — Frontend: a regra de link continua num módulo único, e os dois pontos que a burlam passam a usá-la

`frontend/src/lib/phone.ts` já é o módulo central; o arquivo é renomeado para `contato.ts` porque o nome atual passou a mentir sobre o conteúdo (6 importadores, renomeação mecânica).

A decisão que mais reduz o tamanho do diff: **`ContactLinkKind` NÃO ganha variante nova.** Link de WhatsApp por número e por username têm o mesmo destino (o app), o mesmo ícone (`chat`) e o mesmo título pt-BR ("Abrir no WhatsApp") — distinguir os dois no tipo obrigaria a tocar `AgendamentoCard.svelte` e `CheckinPasseCard.svelte`, que hoje funcionam e continuariam funcionando sem uma linha de mudança. O tipo permanece `"whatsapp" | "instagram"`; quem consome não precisa saber como o link foi montado.

Consequência: dos 11 pontos de frontend do inventário, só **quatro** mudam de comportamento — o módulo da regra, os dois que chamam `waMeUrl` direto (Caixa e lista de Reservas, que hoje sequer linkam `@`), e o `PessoaPicker` (rótulo + não mutilar username no blur).

**Ordem de avaliação da classificação** (importa, e vira teste): `ig:` → `@` → só-dígitos/`+` → gramática de username → texto livre. O marcador explícito vem primeiro para não ser capturado pelo ramo de gramática; `@` vem antes da gramática porque o `@` não faz parte dela.

### D6 — Importador: o telefone da planilha de Membros vai só para o telefone de filiação (decisão da Liz, harden R2-B2, 2026-09-23)

**O problema que o harden achou.** Hoje a escada de identidade do importador escolhe o telefone da `Pessoa` por precedência de origem, **membros > atendimento > almoco** (`importacao/identidade.go:45`, `montarPessoa` l. 217-235), e `escreverPessoas` (`executar.go:500-506`) grava esse valor como contato da `Pessoa`. Resultado: o telefone ONCA vira contato aberto, que qualquer papel com acesso ao catálogo lê em `GET /pessoas`. Se o importador também gravasse esse telefone no campo novo de Membros, os dois campos ficariam com o mesmo valor e a restrição seria teatro para todo associado importado. É exatamente o espelhamento que o `Analyst.md:136` manda de volta ao gate.

**Decisão.** O importador separa as duas coisas:

1. **Contato da Pessoa:** `montarPessoa` escolhe o contato só entre as ocorrências de origem `almoco` e `atendimento`. Entre elas, a precedência relativa continua a de hoje (atendimento > almoco). Ocorrência de `membros` **não** alimenta o contato. Uma pessoa que só aparece na planilha de Membros nasce com contato `""`, o que é aceito.
2. **Telefone de filiação:** `escreverMembros` passa `Telefone: &m.Telefone` no `CreateMembroPayload`. O valor vem da linha da própria planilha de Membros, sem passar pela escada.
3. **Deduplicação continua usando o telefone de Membros.** A Regra 1 (`identidade.go:72`, `phoneKey` por ocorrência) e a Regra 3 (`phoneDaRaiz`) seguem indexando todas as ocorrências, inclusive `membros`. Deixar de gravar o telefone não significa deixar de reconhecer a pessoa por ele. Se isso mudasse, a mesma pessoa voltaria a ser dividida em duas.

**Consequência aceita:** um associado que não aparece no Almoço nem no AF fica sem link de WhatsApp operacional até alguém preencher o contato. É o preço de a restrição proteger alguma coisa de verdade.

**Fronteira com a spec do importador.** Isto altera a regra de precedência de nome/telefone do D6 de `importacao-dados-reais-2026`. A precedência de **nome** não muda (membros continua vencendo), só a de telefone. Vira AD próprio no STATE.md (Passo 31).

### Encaixe com as convenções

- Camadas `handler.go` / `service.go` / `types.go` preservadas; toda regra nova mora em `service.go` ([backend-go.md §3](../../.claude/conventions/backend-go.md)).
- Permissão antes de qualquer I/O — os gates existentes (`requireCatalogo`, `requireMembros`, `requireSecretario`) não mudam de forma, só passam a cobrir o campo novo ([§5](../../.claude/conventions/backend-go.md)).
- Mutação + audit no mesmo batch — o campo novo entra nos batches que **já existem** em `CreateMembro`/`UpdateMembro`/`UpdatePessoa`; nenhuma escrita nova é introduzida, então `AD-002` é satisfeita por construção.
- `json.RawMessage` para PATCH com semântica de três estados (`AD-003`, [§7](../../.claude/conventions/backend-go.md)).
- Sem mudança de CORS, sem env var nova, sem `firestore.rules`, sem `firestore.indexes.json`.

## Contrato de API

**Nenhuma rota nova.** Cinco rotas existentes mudam de contrato; nenhuma muda de gate.

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|---|---|---|---|---|---|
| GET | `/api/v1/pessoas?contato=<q>` | — | `[]Pessoa` (`phone`→`contact`) | Bearer | `requireCatalogo` (`BR-ACL-018`) — inalterado |
| POST | `/api/v1/pessoas` | `{name, contact?, nicknames?}` | `Pessoa` (+ `usernameKey`) | Bearer | `requireCatalogo` — inalterado |
| PATCH | `/api/v1/pessoas/{pessoaId}` | `{name?, contact?}` | `PessoaDetail` (+ `usernameKey`) | Bearer | `requireCatalogo` — inalterado |
| GET · POST · PATCH | rotas de `/atendimento/*` que devolvem identidade | — | `phone` → `contact` nas views derivadas | Bearer | inalterado |
| GET · POST | `/api/v1/membros` · `/membros/{id}` · `/membros/{id}/renovacoes` | `CreateMembroPayload` + `telefone?` | `MembroView` + `telefone?` (só `secretario`) | Bearer | `requireMembros` — inalterado |
| PATCH | `/api/v1/membros/{id}` | `UpdateMembroPayload` + `telefone` (`RawMessage`) | `MembroView` | Bearer | `requireSecretario` — inalterado |
| GET · POST | `/api/v1/pessoas/merge/preview` · `/pessoas/merge` | `+ telefoneMembro: Origem` | `MembroResumo` + `telefone?` (só `secretario`) | Bearer | `BR-ACL-019` — inalterado |

### Mudanças de contrato, uma a uma

**1. `?telefone=` → `?contato=` (breaking, deliberado).** O parâmetro de busca é renomeado em vez de ganhar alias. Justificativa: o SPA é o **único** consumidor da API e faz deploy junto com o backend, então não existe janela de incompatibilidade; manter `?telefone=` como alias eternizaria o vocabulário que a feature veio corrigir. O handler passa a aceitar `?nome=` **ou** `?contato=`, e a mensagem de erro pt-BR quando falta ambos vira `"informe nome ou contato para buscar"`.

**Comportamento de `?contato=`**, decidido no `service.go`:

| Entrada | Query emitida | Resultado |
|---|---|---|
| Classifica como telefone | `Where("phoneKey","==",CanonPhone(q))` | pessoas com aquele telefone |
| Classifica como username (com ou sem `@`, qualquer caixa) | `Where("usernameKey","==",normalizado)` | pessoas com aquele username |
| Não classifica como nenhum dos dois | **nenhuma** | `[]` — curto-circuito preservado |

O curto-circuito é a propriedade de segurança a não perder: sem ele, `Where("usernameKey","==","")` casaria **todas** as pessoas cujo contato é telefone. É o mesmo erro que o código atual já evita para `phoneKey`, e a razão de o ramo novo ser escrito espelhando o existente.

**1-bis. `phone` → `contact` no wire (breaking, deliberado — D1).** Vale para `Pessoa`, para os payloads de criação/edição e para as views derivadas por join (`Agendamento`, `Passe`, `Prescricao`, `Servico`, `MembroView`, `Origem` do merge). Mesma justificativa de segurança do `?contato=`: o SPA é o único consumidor e faz deploy junto, então não há janela de incompatibilidade. `Reserva.contact` **já** usa o nome novo e passa a ser a regra em vez da exceção.

**2. `Pessoa` ganha `usernameKey` no wire.** Simétrico a `phoneKey`, que já é serializado e já é exibido na tela de catálogo. Derivado, nunca aceito como entrada — os payloads de criação e edição recebem só `contact`, e as duas chaves são recalculadas no servidor.

**3. `MembroView.telefone`, `*string` com `omitempty`.** Ausente (`undefined` no SPA) quando o chamador não é `secretario`; presente — possivelmente `""` — quando é. **Ausente ≠ vazio** é a distinção que sustenta a proteção e que o frontend já usa hoje para `endereco` (`podeEditar = membro?.endereco !== undefined`).

**4. `CreateMembroPayload.telefone *string`.** Aceito de qualquer papel com `roles.membros` — `BR-MBR-007` já estabelece que o `voluntario` cadastra preenchendo todos os campos e depois não os vê. A assimetria é intencional e herdada de `endereco`, não uma exceção nova.

**5. `UpdateMembroPayload.telefone json.RawMessage`.** Três estados (`AD-003`): ausente = no-op, `null` = limpa para `""`, valor = grava com `TrimSpace`. Idêntico a `endereco`. O early-return de "nenhum campo presente → 200 com o doc atual" passa a considerar os **três** campos.

**6. `merge` ganha `telefoneMembro: Origem`.** O merge já resolve campo a campo por `Origem` escolhida pelo operador (`Endereco Origem` é o precedente exato, lido só quando a operação consolida Membro). O campo novo entra na mesma enumeração e é resolvido por `resolveOrigem` junto de `endereco`. Nome `telefoneMembro`, **não** `telefone`: o payload já tem `Phone Origem`, que é o contato da `Pessoa` — dois campos diferentes que a nomenclatura precisa manter distinguíveis.

**Todo construtor de `MergePessoasPayload` precisa preencher o seletor novo (harden R1-B2).** `resolveOrigem` devolve **400** para seletor vazio (`merge.go:28`). Há **dois** construtores: o `MergePessoasPanel.svelte` (via `api.ts`) **e** `admin/vinculo_service.go:69-78` (`VincularLogin`, que delega ao merge com todos os seletores em `OrigemTarget`). Esquecer o segundo compila limpo e só falha em runtime, quando o login vinculado e a pessoa do catálogo **ambos** têm `Membro` — `VincularLogin` passa a responder 400 "seletor de origem inválido". Correção: `TelefoneMembro: pessoasmerge.OrigemTarget` ali, com a mesma justificativa do `Endereco` (o cadastro curado vence o nascido do login).

### Sem mudança

Códigos de status, gates de papel, formato de audit e `BR-AF-AGD-020` ("a API não valida formato de contato") permanecem exatamente como estão. Nenhum endpoint passa a validar o formato do contato — a classificação decide **chave de busca**, nunca aceitação.

## Modelo de dados Firestore

**Nenhuma coleção nova. Nenhum índice novo. `firestore.rules` e `firestore.indexes.json` não são tocados.** Dois campos acrescentados a coleções existentes.

### `pessoas/{autoId}` — um campo derivado novo

| Campo | Tipo | Estado | Observação |
|---|---|---|---|
| `phone` | — | **REMOVIDO** | Renomeado (D1). Sem leitura de compatibilidade: banco pré-lançamento, recriado |
| `contact` | `string` | **RENOMEADO** de `phone` | O contato cru: telefone, username ou texto livre |
| `phoneKey` | `string` | **inalterado** | E.164 quando o contato classifica como telefone; `""` caso contrário. Nome permanece correto — é o que o campo contém |
| `usernameKey` | `string` | **NOVO** | Username normalizado quando o contato classifica como username; `""` caso contrário |

**Sem leitura dupla, sem backfill, sem período de transição.** Documento gravado antes do rename fica com `contact` ausente e lê como `""`. Isso é aceitável **apenas** porque a base é descartável nesta fase — a validação é reimportar/resemear, não migrar. Registrado em **R9** e é a premissa que o Critic deve confirmar que continua válida quando a Fase 4 rodar.

**Normalização de `usernameKey`:** `@` removido e caixa baixa. A gramática oficial já exige minúsculas, mas o operador digita como vier — normalizar na gravação **e** na consulta é o que faz `@Maria.Silva`, `maria.silva` e `@maria.silva` acharem o mesmo registro. É a mesma assimetria que `CanonPhone` já aplica ao telefone (entrada crua vs chave canônica), e o teste precisa cobrir exatamente esses três pares.

**Índice:** igualdade sobre campo único → **índice single-field automático** do Firestore (`AD-038`, mesmo mecanismo de `phoneKey` e `nameFold`). Nada a declarar.

**Invariante que o código deve garantir:** `phoneKey` e `usernameKey` são **mutuamente exclusivos** — um contato classifica como telefone ou como username, nunca como ambos. Garantido pela gramática (username exige ao menos uma letra; E.164 é só dígitos), mas escrito como asserção de teste, porque é o que impede um valor de aparecer em duas buscas.

**Recálculo:** ambas as chaves são recalculadas em toda escrita de `phone` — criação (`CreatePessoa`) e edição (`UpdatePessoa`, inclusive o `null` que limpa). O caminho de limpeza precisa zerar **as duas**, não só `phoneKey` como hoje.

### `membros/{autoId}` — um campo de domínio novo

| Campo | Tipo | Estado | Observação |
|---|---|---|---|
| `telefone` | `string` | **NOVO** | `""` = não informado. Restrito a `secretario` na resposta (`BR-MBR-009`) |

Entra em `MembroData` (o mapa persistido) ao lado de `endereco`. Sem valor derivado, sem chave de busca — **o módulo Membros não tem busca por telefone e esta feature não cria uma.** O dado é de registro/filiação, não operacional; quem precisa achar gente usa o catálogo de Pessoas.

**Documento sem o campo** (todos os existentes) lê como `""` pelo zero value do `SnapToMembro` — comportamento correto ("não informado"), sem backfill.

### `firestore.rules`

**Não muda.** O SPA não lê `membros` diretamente, e de `pessoas` só lê o **próprio** documento (`stores/pessoaDoc.ts`, AD-030) para `name` e `roles` — nunca `contact` nem as chaves (R2-N6 corrigiu a afirmação anterior de que o único `onSnapshot` era `users/{uid}`). A proteção do telefone de Membros é aplicada na **camada de resposta da API**, que é onde `BR-MBR-009` a define — rules não são a defesa aqui e não precisam saber do campo.

### Região

`northamerica-northeast2`, permanente. Nada nesta feature toca região.

## Smoke end-to-end (Playwright)

**Aplica? Sim.** A feature altera form de entrada (contato no `PessoaPicker` e no catálogo), acrescenta campo com visibilidade por papel nas telas de Membros, e muda link renderizado em telas de operação — exatamente o tipo de mudança que `unit + svelte-check + build` **não** pega (L-001: o form não é renderizado nem submetido por nenhum dos três).

Arquivo novo: `frontend/e2e/contato-whatsapp.test.ts`.

### Matriz de acesso por role

As rotas tocadas não mudam de guard; o que a matriz verifica é a **visibilidade do campo restrito**, que é a regra nova. Papel sem `roles.membros` continua barrado de `/membros` pelo guard existente — linha mantida para provar que a feature não afrouxou nada.

| Rota | `membros-voluntario` | `membros-secretario` | `almoco` | `sem-role` |
|---|---|---|---|---|
| `/membros` (lista) | acessa; **não** vê telefone de Membros | acessa; **vê** telefone de Membros | redireciona | redireciona |
| `/membros/<id>` (detalhe) | acessa; **não** vê telefone; sem editar | acessa; vê e **edita** telefone | redireciona | redireciona |
| `/membros/pessoas` (catálogo) | acessa (gate próprio, `BR-ACL-018`) | acessa | acessa | redireciona |
| `/almoco/eventos/<id>/reservas` (link do fluxo 1) | redireciona | redireciona | acessa; **vê** link `wa.me/<username>` | redireciona |

### Happy-path crítico

Três fluxos observáveis fim-a-fim, todos com asserção sobre **estado pós-mutação** (não só URL/guard — §7 de `testing.md` chama isso de falso conforto):

1. **Contato username sobrevive ao round-trip e vira link.** *(Reescrito no harden, R2-B1: `/membros/pessoas` usa `PessoaPicker allowCreate={false}` e não monta link nenhum; as telas de Membros exibem o contato como texto; e `membros-secretario` não alcança nenhuma tela que monte link.)* Como `almoco`, no form de nova reserva (`/almoco/eventos/<id>/reservas/novo`, seed de evento copiado de `e2e/reservas.test.ts`): criar pela `PessoaPicker` uma `Pessoa` com contato `@maria.silva` → submeter a reserva → na lista de Reservas do evento, o link do contato tem `href` `https://wa.me/maria.silva` **e** `title` de WhatsApp. É a asserção que prova a cadeia inteira: classificação, gravação, join `contact`, e a troca `waMeUrl`→`contactLink` do Passo 24.
2. **Busca por username acha a pessoa** (a correção de escopo do `Q3`). Como `membros-secretario` em `/membros/pessoas`, digitar `Maria.Silva` (sem `@`, com maiúscula) no campo de contato do picker e ver a pessoa do fluxo 1 sugerida — cobre a normalização (`@`/caixa) da busca, que é a parte mais fácil de errar.
3. **Telefone de Membros é restrito de verdade.** Como `membros-secretario`, criar Membro com telefone preenchido — **valor diferente** do contato da Pessoa, para `getByText` não casar dois nós (L-006, R2-N7) — → asserir que aparece. Depois, como `membros-voluntario`, abrir o mesmo registro e asserir que o telefone **não** está na página — a asserção negativa é o teste da regra de privacidade, e é a única que falharia silenciosamente se o filtro fosse esquecido num dos caminhos de resposta.

### Seed

**Reusa seed existente.** `membros-voluntario`, `membros-secretario`, `almoco` e `sem-role` já estão em `frontend/e2e/users.ts`. Nenhum papel novo. `global-setup.ts` muda **só** pelo rename (l. 127 e 249 gravam `phone` via REST — R2-N1), não por seed novo; idem `e2e/vinculo.test.ts:99`. Limpeza acrescenta o evento/reservas semeados pelo fluxo 1.

### Idempotência

`beforeAll`/`afterAll` limpam `membros`, `audit` e as pessoas não-fixture, via REST com `Authorization: Bearer owner`. **Usar `clearNonFixturePessoas`, nunca o `clearCollection` cego em `pessoas`** — apagar a coleção inteira orfaniza `users/{uid}.pessoaId` de todos os fixture users e trava a matriz de acesso em "carregando" para sempre (armadilha já documentada no cabeçalho de `membros.test.ts`). Copiar o padrão de lá.

## Arquivos a criar

| Arquivo | Propósito |
|---|---|
| `backend/internal/pessoas/contato.go` | Classificação do contato em Go: gramática de username, normalização de chave, `ClassificarContato`. Função pura, sem I/O — testável com cliente `nil` |
| `backend/internal/pessoas/contato_test.go` | Unit da classificação sobre a tabela de vetores compartilhada. Sem emulator |
| `frontend/src/lib/contato.ts` | **Renomeado** de `phone.ts` (via `git mv`), com a regra de roteamento estendida |
| `frontend/src/lib/contato.test.ts` | **Renomeado** de `phone.test.ts`, com os casos novos sobre os mesmos vetores |
| `frontend/e2e/contato-whatsapp.test.ts` | Smoke Playwright — matriz de visibilidade + os três happy-paths |

`contato.go` é **arquivo novo no pacote `pessoas`** (não pacote próprio) (não arquivo novo em `membros`) porque a classificação é propriedade da `Pessoa` e é consumida por `service.go` do mesmo pacote — mesma vizinhança de `FoldName`/`CanonPhone`, que já são funções puras exportadas ali.

## Arquivos a modificar

### Backend

| Arquivo | Mudança |
|---|---|
| `backend/internal/pessoas/types.go` | **Rename `Phone`→`Contact`** nos 3 tipos (`Pessoa`, `CreatePessoaPayload`, `UpdatePessoaPayload`); `Pessoa.UsernameKey` novo |
| `backend/internal/pessoas/service.go` | **Rename das 3 chaves literais** (`data["phone"]`, `PessoaData`, `firestore.Update{Path:"phone"}`); deriva `usernameKey`; limpeza zera as duas chaves; `SearchByTelefone` → `SearchByContato` |
| `backend/internal/atendimento/types.go` · `passes_types.go` | **Rename `Phone`→`Contact`** em 6 structs de view derivada |
| `backend/internal/atendimento/servicos_types.go:171` · `inscricao_service.go:228` · `servico_service.go:330` | **`InscricaoView.Telefone` (`json:"telefone"`) → `Contact` (`json:"contact"`)** — é o contato da Pessoa por join, fora do inventário original porque o nome já era pt-BR (R2-W2). Sem isso o wire teria `telefone` = contato aberto no Atendimento e `telefone` = campo restrito em Membros, a confusão que D1 elimina |
| `backend/internal/atendimento/service.go` | **Rename da leitura literal** `data["phone"]` em `pessoaIdentity` |
| `backend/internal/atendimento/{historico,checkin,prescricao,servico,inscricao}_service.go` | Acompanham o rename dos campos que populam |
| `backend/internal/almoco/reserva_service.go` | **Rename da leitura literal** `data["phone"]` em `pessoaIdentity` (o campo de saída **já** se chama `contact`) |
| `backend/internal/importacao/executar.go` | Acompanha o rename em `CreatePessoaPayload` |
| `backend/internal/pessoas/handler.go` | Query param `?telefone=` → `?contato=`; mensagem de erro pt-BR |
| `backend/internal/pessoas/service_test.go` · `handler_test.go` | Cobrir os dois ramos de busca, o curto-circuito e a exclusividade das chaves |
| `backend/internal/membros/types.go` | `MembroView.Phone`→`Contact` (D1); `Membro.Telefone`; `MembroView.Telefone *string` + `omitempty`; `CreateMembroPayload.Telefone *string`; `UpdateMembroPayload.Telefone json.RawMessage` |
| `backend/internal/membros/service.go` | **Rename da leitura literal** `data["phone"]` em `pessoaInfoFromSnap`; `MembroData` grava `telefone`; `SnapToMembro` lê; `toView` preenche sob o ramo de `secretario`; `CreateMembro` aceita; `UpdateMembro` aplica três estados e ajusta o early-return |
| `backend/internal/membros/service_test.go` · `handler_test.go` | Visibilidade por papel em **todos** os caminhos de resposta; três estados do PATCH |
| `backend/internal/pessoasmerge/types.go` | `Phone Origem`→`Contact Origem` (D1); `TelefoneMembro Origem` no payload; `MembroResumo.Telefone *string` + `omitempty` |
| `backend/internal/pessoasmerge/service.go` | **Rename da leitura literal** `data["phone"]`; o leitor local `snapToPessoa` (l. 59) passa a ler `usernameKey`; a resolução do contato no `Merge` (l. 864-869) troca o `CanonPhone` inline por `pessoas.DerivarChavesContato` (R1-B1) |
| `backend/internal/admin/vinculo_service.go` | `Phone: OrigemTarget`→`Contact: OrigemTarget` (D1) **e** `TelefoneMembro: pessoasmerge.OrigemTarget` no payload de `VincularLogin` (R1-B2). Fora do inventário original |
| `backend/internal/pessoasmerge/merge.go` | `membroResumoFromMembro` passa a preencher `telefone` sob o mesmo booleano de papel |
| `backend/internal/pessoasmerge/service.go` | `resolveOrigem` para o campo novo na consolidação |
| `backend/internal/pessoasmerge/*_test.go` | Consolidação com telefone dos dois lados; `telefone` invisível a ator só-`gestao` no preview |
| `backend/internal/membros/types.go` (comentário de `Membro`) | O comentário "Identidade (nome, telefone, apelidos) NÃO é espelhada aqui" passa a dizer que `telefone` **não** é identidade espelhada, é dado de filiação próprio — sem isso o comentário contradiz o campo que está logo abaixo (R1-N1) |
| `backend/internal/importacao/executar.go` (`escreverMembros`, l. 750) | `Telefone: &m.Telefone` no `CreateMembroPayload` (D6, confirmado pela Liz) |
| `backend/internal/importacao/identidade.go` (`montarPessoa`, l. 217-235) | Escolha do contato ignora ocorrências de origem `membros`; `phoneKey` por ocorrência para a Regra 1/3 **inalterado** (D6) |
| `backend/internal/almoco/reserva_types.go` | **Só comentário:** `Contact` deixa de afirmar "se preenchido, E.164" (achado 2 do `Analyst.md`) |

### Frontend

| Arquivo | Mudança |
|---|---|
| `frontend/src/lib/types.ts` | **Rename `phone`→`contact`** nas ~8 interfaces que o expõem (D1); `Pessoa.usernameKey`; `Membro.telefone?: string` |
| `frontend/src/lib/api.ts` | Busca passa a mandar `?contato=`; `contact` nos payloads de Pessoa; `telefone` nos de Membro |
| `frontend/src/lib/{identidadeReservas,folhaTakeout,reservaDraft}.ts` | Acompanham o rename onde leem `phone` da API (o campo local **já** se chama `contact`) |
| `frontend/src/routes/(app)/atendimento/*` · `components/atendimento/*` | Acompanham o rename do campo lido da API |
| `frontend/src/lib/components/pessoas/PessoaPicker.svelte` | Rótulo pt-BR; blur só canoniza quando classifica como telefone (não mutilar username); importa de `contato.ts` |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | `waMeUrl` direto → `contactLink` |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` | `waMeUrl` direto → `contactLink` |
| `frontend/src/routes/(app)/membros/pessoas/+page.svelte` | Rótulo e texto de ajuda; exibe as duas chaves de busca |
| `frontend/src/routes/(app)/membros/(filiacao)/+page.svelte` | Campo telefone no cadastro; exibe na lista quando presente |
| `frontend/src/routes/(app)/membros/(filiacao)/[id]/+page.svelte` | Exibe e edita telefone sob o mesmo `!== undefined` que já gate o endereço |
| `frontend/src/lib/components/pessoas/MergePessoasPanel.svelte` | Seletor de origem para o telefone de Membros |
| `PessoaPicker.svelte` — props e callers | **Rename das props** `phone`→`contact` e `phoneLabel`→`contactLabel` (D1 aplicado à fronteira do componente; `svelte-check` acusa todo caller esquecido). Rótulo default `"Número de telefone ou @instagram"` → novo rótulo pt-BR sem `@instagram`. `runSearchTelefone`→`runSearchContato`: `guessE164` só quando o tipo TS é `telefone`, senão manda o `trim` cru. Fallback `"sem telefone"` → `"sem contato"`. **Callers com rótulo próprio que hoje dizem telefone/@instagram** (R1-W1): `VinculoPessoaControl.svelte:214`, `atendimento/agendamentos/+page.svelte:858` (ambos `"Telefone ou @instagram"` — agora instrução **errada**), `almoco/caixa/+page.svelte:1267`, `almoco/eventos/[id]/reservas/novo/+page.svelte:121`, `.../[reservaId]/dividir/+page.svelte:358,487` |
| `membros/pessoas/+page.svelte` · `(filiacao)/+page.svelte` · `(filiacao)/[id]/+page.svelte` · `MergePessoasPanel.svelte` | Rótulos do **contato da Pessoa** passam de "Telefone" para "Contato" (`[id]:151`, `(filiacao):154` "sem telefone", `MergePessoasPanel:198,209,242,246`, `membros/pessoas:134,166,170`). O rótulo do campo **novo** de Membros é distinto — **"Telefone (filiação)"** — para que as duas coisas nunca apareçam com o mesmo texto na mesma tela (R1-W1, espelho de D1 na UI) |
| `frontend/e2e/membros.test.ts` | Asserções existentes que dependem do rótulo antigo quebram: `:233` `getByText("Telefone:")` visível ao `voluntario` (era o contato da Pessoa) passa a `"Contato:"`; comentários `:11,220-222` reescritos. Sem isso `just e2e-ci` fica vermelho e, pior, a asserção antiga passaria a significar o contrário da regra nova (R1-W3) |
| `frontend/src/lib/components/atendimento/AgendamentoCard.svelte` · `CheckinPasseCard.svelte` | **Só o import** muda (`$lib/phone` → `$lib/contato`) — comportamento intacto por D5 |

### Documentação (regras de negócio)

| Arquivo | Mudança |
|---|---|
| `docs/business-rules/atendimento-fraterno/agendamentos.md` | `BR-AF-AGD-020` tabela de roteamento reescrita; `BR-AF-AGD-021` passa a falar em contato |
| `docs/business-rules/membros.md` | `BR-MBR-007`/`008`/`009`/`011` conforme o `Delta.md` |
| `docs/business-rules/controle-de-acesso.md` | `BR-ACL-015`/`016` distinguem contato da `Pessoa` de telefone de Membros |
| `docs/design.md` | **D27** (l. 681-686) afirma "começa com `@` → link do Instagram" — contradiz a regra nova; reescrever apontando para `BR-AF-AGD-020`. Blocos de modelo (l. 252, 278, 305) `phone: string` → `contact` (R1-W5) |
| `docs/journeys-reservador-af.yaml` | l. 24 e 432 citam `GET /pessoas?telefone=`; l. 475 "link do Instagram para @handle" (R1-W5) |
| `docs/journeys-atendente-af.yaml` | l. 76 cita `phone` copiado do agendamento — rename (R1-W5) |
| `specs/STATE.md` | AD novo para a decisão do `@`; entrada da feature |

## Dependências entre passos

Numeração conforme [tasks.md](tasks.md).

**Fundação — bloqueia tudo:**

- **Passos 1–3 (rename `phone`→`contact`) vêm antes de qualquer trilha.** Fazer a feature primeiro e renomear depois significaria escrever código novo com o nome errado e reescrevê-lo em seguida — retrabalho garantido. O Passo 3 (grep limpo + round-trip) é o portão: nenhuma trilha começa com ele vermelho.
- O Passo 1 **coordena com o importador** antes de tocar `importacao/executar.go` (R10). É a única dependência externa da feature.

**Cadeia crítica (nada começa antes do anterior):**

- **Passo 4 (`contato.go`, classificação em Go) é a raiz de todo o backend de feature.** Passos 7, 8 e 9 consomem a função; escrevê-los antes força reescrita.
- Passo 7 (derivação das chaves na escrita) depende de 4 e 6 — não dá para gravar `usernameKey` antes de o campo existir no tipo.
- Passo 8 (`SearchByContato`) depende de 4 e 7: buscar por chave que ainda não é gravada dá teste verde sobre nada.
- Passo 9 (handler `?contato=`) depende de 8 — a rota só faz sentido com o service pronto.
- Passo 12 (service de Membros) depende de 11 (tipos).
- Passo 15 (merge) depende de 11 e 14 — o merge lê o tipo `Membro` e o `Origem` novo.
- **Passo 19 (`contato.ts`) depende do Passo 18 (`git mv`)**, não do backend: a regra de exibição é independente da API. Mas o Passo 21 (`api.ts` com `?contato=`) depende do **Passo 9** — mandar o parâmetro novo contra um backend que ainda espera `?telefone=` quebra a busca no dev local.
- Passos 25–26 (telas de Membros e merge) dependem de 12 e 15 — o campo precisa existir na resposta antes de a tela tentar exibi-lo.
- **Passo 27 (smoke e2e) depende de TODO o resto.** Exercita a stack inteira contra o emulator; rodar antes produz vermelho que não diz nada.
- Passos de documentação (28–31) dependem do comportamento estar implementado — documentar regra que ainda não existe cria divergência spec/código exatamente do tipo que `AD-020` quer evitar.

**Regra transversal de teste:** cada passo de teste vem imediatamente depois do passo que ele cobre, nunca acumulado no fim. Omitir gera a regressão de coverage que `testing.md` §6 (threshold 70) pega tarde demais.

## Paralelização

**Passos 1–3 NÃO paralelizam com nada** — tocam quase todo arquivo do repositório. São a fundação; qualquer trilha aberta em paralelo conflitaria com o rename.

**Depois do Passo 3, podem rodar concorrentes — arquivos disjuntos, sem lock:**

- **Trilha A (catálogo):** Passos 4→10 — `internal/pessoas/*`
- **Trilha B (Membros):** Passos 11→13 — `internal/membros/*`
- **Trilha C (frontend puro):** Passos 18→20 — `src/lib/contato.ts` + teste

As três trilhas **não compartilham nenhum arquivo** e podem ser atacadas em paralelo até seus pontos de junção. A Trilha C é a mais isolada: a regra de exibição não depende de uma linha de backend.

**Junções (serializam):**

- Passo 15 (merge) só começa com A e B fechadas — `pessoasmerge` importa `membros` **e** `pessoas`.
- Passo 21 (`api.ts`) junta A (precisa do Passo 9) com C.
- Passo 27 (e2e) é a junção final de tudo.

**Locks de arquivo declarados — passos que NÃO podem ser paralelos entre si:**

| Arquivo | Passos que o tocam |
|---|---|
| *(praticamente todos)* | 1 e 2 (rename) — exclusivos com o repositório inteiro |
| `backend/internal/pessoas/service.go` | 1, 7 **e** 8 — serializar nessa ordem |
| `backend/internal/pessoas/types.go` | 1 **e** 6 — serializar |
| `backend/internal/membros/service.go` | 1 **e** 12 (Create, Update, `toView` e `MembroData` na mesma passada — mesmo arquivo, quebrar criaria lock sem ganho) |
| `backend/internal/pessoasmerge/service.go` | 1 **e** 15 |
| `frontend/src/lib/contato.ts` | 18 (rename de arquivo) **e** 19 (regra) — serializar |
| `frontend/src/lib/types.ts` | 2 **e** 21 — serializar |
| `backend/internal/importacao/executar.go` | 1 **e** 13b — serializar |

**Armadilha de paralelismo fora do editor:** `go test ./...` cru **não** passa `-p 1` e os pacotes se atropelam no emulador compartilhado, produzindo falha intermitente com cara de bug de produto (`testing.md` §3). Rodar `just test` / `just test-emu`, ou um pacote por vez.

## Riscos e questões em aberto

Escrutínio da Fase 3. Ordenados por custo se der errado.

### R1 — A regra de classificação existe em duas linguagens e pode divergir (o maior risco da feature)

`D2` duplica deliberadamente a gramática de username em Go (chave de busca) e em TypeScript (link exibido). Divergência não quebra build nem teste de nenhum dos lados isoladamente: produz o sintoma pior possível — **a pessoa é gravada com chave que a busca acha, mas a tela não oferece link; ou o contrário**. Silencioso, e só aparece em uso real.

**Mitigação desenhada:** uma **tabela de vetores canônica** — cerca de 20 pares `entrada → classificação esperada` — replicada verbatim em `contato_test.go` e `contato.test.ts`, cobrindo no mínimo: telefone 10/11 dígitos, `+` fora de `+1`/`+55`, `@maria.silva`, `maria.silva`, `@Maria.Silva` (caixa), `ig:maria`, `IG:maria`, `ab` (curto demais), `"sem whats"` (espaço), `"casa da Maria"` (espaço + maiúscula), `@` sozinho, `ig:` sozinho, `""`, e um username de 30 e outro de 31 caracteres (fronteira).

**Para o Critic decidir:** a tabela replicada é mitigação suficiente, ou vale extrair os vetores para um JSON único lido pelas duas suítes? O JSON elimina a divergência por construção, mas acrescenta um artefato de build cross-linguagem que o repositório hoje não tem em lugar nenhum — e introduzir um padrão novo contraria a preferência por encaixar no existente. **Minha recomendação é a tabela replicada** (mais simples, custo de divergência coberto por teste que falha alto), mas é a chamada mais discutível do documento.

### R2 — Ordem de avaliação da classificação é lógica implícita e frágil

`ig:` → `@` → dígitos/`+` → gramática → texto livre. Trocar dois ramos de lugar muda o resultado sem quebrar tipo nem compilação. Exemplo concreto: se a gramática for avaliada antes do `ig:`, a string `ig:maria` **casa a gramática** (minúsculas, tem letra, sem espaço, dentro do tamanho) e vira link de WhatsApp para um username `ig:maria` que não existe. Teste dedicado a essa ordem, não só aos casos felizes.

### R3 — Falso-positivo da gramática em anotação curta

`Analyst.md` já aceitou o resíduo: `recado` ou `ligar` casam a gramática e viram link de WhatsApp. O custo é baixo (abre conversa inexistente, não vaza dado), mas o Critic deve confirmar que é aceitável em vez de exigir marcador explícito também para o WhatsApp — o que contrariaria a decisão da Liz de que username se digita como se copia.

### R4 — `guessE164` pode mutilar contato no blur do `PessoaPicker`

Hoje o campo é reescrito com `guessE164` ao perder o foco. A análise indica que username sobrevive (a função devolve a entrada intacta quando não tem 10/11 dígitos), **mas isso é acidente de implementação, não garantia**. O Passo 22 torna explícito: só canoniza quando a classificação der telefone. Teste com `@maria.silva` e `maria.silva` no blur.

### R5 — Documento antigo com `@handle` de Instagram fica sem `usernameKey` até ser reescrito

Consequência assumida de "sem backfill" (`D3`). Impacto real ≈ zero: banco pré-lançamento e limpo, e o importador cria via `CreatePessoa`, que passa a derivar a chave. **Mas vale ao Critic confirmar** que nenhum caminho de escrita de `pessoas` escapa da derivação — se algum gravar `phone` sem recalcular as chaves, o registro fica inencontrável de forma permanente e silenciosa. Os caminhos a auditar são `CreatePessoa`, `UpdatePessoa` e a consolidação do `pessoasmerge`.

### R6 — Ruptura do `@` já cadastrado como Instagram

Decidida e aceita pela Liz; documentada em *Consideração de rollout* no `Analyst.md`. **Não é tarefa desta fase**, mas o Critic deve verificar se o plano precisa de um passo de varredura assistida antes do release. Depende do volume real de `@` no banco — que ninguém mediu ainda, e é uma consulta de um minuto.

### R7 — `?telefone=` → `?contato=` é breaking sem período de transição

Seguro **sob a premissa** de que o SPA é o único consumidor e faz deploy junto. O Critic deve confirmar que nada mais chama a rota: script de importação, runbook em `.claude/procedures/`, ou ferramenta local. Se houver outro chamador, a decisão vira alias em vez de rename.

### R8 — Exclusividade das chaves é invariante não-forçada pelo tipo

`phoneKey` e `usernameKey` nunca devem estar ambas preenchidas. A gramática garante, mas nada no tipo impede. Se um refactor futuro afrouxar a gramática (ex.: aceitar username só-dígitos), o mesmo contato entra nas duas buscas e a pessoa aparece duplicada. Asserção de teste, e comentário no tipo dizendo por que a exclusividade importa.

### R9 — O rename `phone`→`contact` falha em silêncio se um site literal escapar (risco introduzido pela revisão de D1)

Firestore lê mapa por string e o Go não verifica chave: `data["phone"].(string)` num site esquecido devolve `""` sem erro de compilação, sem pânico e sem log. O contato some da tela e nada acusa. É o mesmo gênero de falha silenciosa que `AD-011` documenta para as vars de emulador — o sintoma aparece longe da causa.

**Inventário levantado (é finito e está fechado):** 5 leituras por literal (`pessoas`, `atendimento`, `almoco`, `membros`, `pessoasmerge` — todas em funções de identidade), 2 escritas (`PessoaData` e o `firestore.Update{Path:"phone"}` do caminho de limpeza) e 10 campos de struct com tag JSON.

**Mitigação em três camadas, todas obrigatórias:**

1. **Critério de parada objetivo:** após o rename, `grep -rnw 'phone' backend/ frontend/src/ frontend/e2e/` deve voltar **vazio** — ou só com ocorrências justificadas por escrito. `-w` casa `phone` como palavra (pega `"phone"`, `phone:`, `.phone`, `bind:phone`) e deixa de fora `phoneKey`/`CanonPhone`/`guessE164`, que não mudam. *(Harden R1-W4: o `'"phone"'` original não pegava as fixtures TS `phone: ""` de `checkin.test.ts`, `AgendamentoCard.test.ts`, `VinculoPessoaControl.test.ts`, `VinculoLoginDialog.test.ts`, `api.test.ts`, `identidadeReservas.test.ts`.)* E o gate do Passo 1 é `just test-emu`, **não** `just be`: os literais `"phone"` em mapas de seed vivem em `*_integration_test.go` (`admin`, `almoco`, `atendimento`, `pessoas`, `membros`, `pessoasmerge`, `importacao`), que `just test` sem emulador **pula** (~41% da suíte, saindo com código 0).
2. **Teste de round-trip** em `pessoas`: gravar uma `Pessoa` com contato, reler pelo snapshot e asserir que o valor sobreviveu. Pega qualquer descasamento entre a chave escrita e a lida — que é exatamente o modo de falha.
3. **O smoke e2e (Passo 27) é a rede final**, porque exercita a cadeia real: grava pela UI, lê pela API, renderiza o link.

**Ponto para o Critic:** o caminho de limpeza (`firestore.Update{Path:"phone"}`) é o mais fácil de esquecer — ele não aparece nos testes de caminho feliz, só no fluxo "apagar o contato".

### R10 — O rename colide com trabalho concorrente no importador

`backend/internal/importacao/` está sendo ativamente modificado nesta mesma sessão (feature `importador-fonte-google-sheets`, com vários arquivos já em `git status`), e `executar.go` constrói `pessoas.CreatePessoaPayload{..., Phone: phone}` — que o rename toca.

Não é bloqueio, é **sequenciamento**: se as duas frentes editarem o mesmo arquivo em paralelo, o conflito é mecânico mas real. O Critic deve decidir se o Passo de rename do `importacao` espera o importador estabilizar, ou se as duas frentes se coordenam antes. **É a única dependência externa desta feature** — todo o resto é autocontido.

### Questões em aberto

Nenhuma que bloqueie o Coder. As três decisões abertas acima foram resolvidas no harden (Round 1, 2026-09-22):

- **R1 — tabela replicada, não JSON.** Aceita a recomendação: a tabela vive verbatim nos dois testes e assere só a coluna **tipo** (ver *Contrato de classificação* em D2). Um artefato cross-linguagem seria padrão novo sem precedente no repo.
- **R5 — resolvido por construção.** Os caminhos de escrita de `pessoas` foram auditados: `CreatePessoa`, `UpdatePessoa`, `pessoasmerge.Merge` (regrava via `tx.Set(PessoaData)` — era o furo, ver R1-B1 em D3) e três `tx.Create(PessoaData)` em `admin/` (contato sempre vazio). A derivação única `DerivarChavesContato` fecha os três primeiros; `PessoaData` serializando `usernameKey` fecha os de `admin/`.
- **R6 — vira passo (31c).** Banco está limpo, mas o importador vai trazer os contatos das planilhas; os `@` que vierem de lá foram digitados com intenção de Instagram. Medir no relatório de `--simular` antes do release e levar o número à Liz; comunicado aos voluntários sobre a troca do `@`.
- **R10 — sem espera.** O código do `importador-fonte-google-sheets` já está commitado (`2c67f6d`); o que resta daquela feature é verificação ao vivo (Passo 23), sem edição de `executar.go`. Regra: **não** rodar a verificação ao vivo do importador com o rename pela metade (Passos 1–3 abertos) — o `--simular` passaria a gravar/ler `contact` só depois do Passo 3 verde.

**Premissa explícita da revisão de D1, que o Critic deve reconfirmar antes da Fase 4:** o banco continua descartável (pré-lançamento, sem uso em trabalho real) no momento em que o rename for aplicado. O rename não tem leitura de compatibilidade — se essa premissa deixar de valer entre agora e a implementação, a decisão precisa ser revista, não contornada no código.

**Pendência herdada da Fase 1, ainda válida:** a validação empírica de `wa.me/<username>` (abrir o link de um username real num celular). Não bloqueia começar a implementar — a classificação, as chaves e o filtro de privacidade são corretos independentemente do formato final do link —, mas **precisa estar feita antes de a Fase 4 fechar**, porque é a única premissa externa do desenho.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente — nenhum pacote novo, nenhuma camada nova
- [x] Contrato de API definido antes de qualquer código — 6 rotas, todas existentes, gates inalterados
- [x] Mudança de Firestore identificada — 2 campos em coleções existentes; `rules` e `indexes.json` explicitamente **não** tocados
- [x] Auth + checagem de papel antes de I/O incluídas no plano — gates existentes reusados, nenhum afrouxado
- [x] Mutação com audit usa batch/transaction — os campos novos entram nos batches que **já existem**; nenhuma escrita nova é criada (`AD-002` satisfeita por construção)
- [x] CORS considerado — sem origem nova, sem mudança
- [x] Plano de teste cobre service sem emulator (classificação é função pura, cliente `nil`), handler via `httptest`, e integration onde há I/O real
- [x] Smoke e2e decidido explicitamente — **aplica**, com matriz de visibilidade + 3 happy-paths + seed reusado
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Paralelização e file locks declarados — 3 trilhas independentes, 6 locks nomeados
- [x] Frontend: sem rota nova, sem guard novo, sem store novo — `if (browser)` e ordem de logout não são tocados por esta feature
- [x] pt-BR em rótulos, textos de ajuda e mensagens de erro da API
