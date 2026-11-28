# Controle de Acesso

Prefixo: `BR-ACL`

O sistema usa um único modelo de papéis: o mapa `roles`, onde cada chave representa um módulo (incluindo `gestao`, o painel administrativo). Não há campo `role` separado — quem tem `roles.gestao` vê o painel; quem tem `roles.almoco` opera o Almoço; os dois são independentes pelo mesmo mecanismo.

_(catalogo-pessoas-autorizacao, P5)_ Desde a P5, `roles` **pertence à `Pessoa`, não ao login**: o documento `pessoas/{id}` é a portadora, e `users/{uid}` é um ponteiro (`pessoaId`) para ela. Um login sozinho nunca carrega papéis diretamente — a resolução é sempre `uid → pessoaId → pessoas/{id}.roles`. Isso torna estrutural a garantia de que dois logins vinculados à mesma pessoa (dois e-mails Google da mesma voluntária, por exemplo) têm **sempre** o mesmo acesso — não depende de disciplina de escrita em dois lugares. O vocabulário de valores por módulo não muda, só o sujeito que os carrega. Detalhe em `specs/archive/2026-08-03-catalogo-pessoas-autorizacao/`.

_(nota — catalogo-pessoas-reconciliacao, P6)_ Quando `pessoaId` aponta para um registro absorvido por mesclagem (`mergedInto` preenchido), a resolução **segue a cadeia** até o registro vivo antes de ler `roles` — não trata o ponteiro como órfão. Cadeia que não termina em registro vivo dentro de um teto de saltos (registro inexistente, ou laço) nega o acesso — nunca concede por omissão. Este caminho de resolução **apenas segue e nunca grava**: corrigir o ponteiro é responsabilidade exclusiva do caminho de login e de uma re-resolução sob demanda, ambos fora da cadeia de autorização (`BR-AUTH-016`). Detalhe em `specs/archive/2026-08-06-catalogo-pessoas-reconciliacao/`.

---

## Estrutura de Papéis

**BR-ACL-001** — Cada `Pessoa` possui o documento `pessoas/{id}` com a seguinte estrutura para controle de acesso:

```
pessoas/{id}
├── uids: string[]              // logins Firebase vinculados a esta pessoa
└── roles:
    ├── gestao?: "delegador" | "admin"
    ├── almoco?: "voluntario"
    ├── atendimento?: "voluntario" | "atendente"
    └── membros?: "voluntario" | "secretario"
```

`users/{uid}` (o login) guarda apenas o perfil (`displayName`, `email`,
`photoURL`) e `pessoaId` — o ponteiro para a `Pessoa` dona dos papéis. Não existe
campo `role` nem qualquer outro flag de permissão paralelo. O mapa `roles` em
`pessoas/{id}` é a única fonte de verdade; `users/{uid}` nunca é lido para
resolver permissão.

**BR-ACL-002** — _Regra revogada._

**BR-ACL-003** — Uma `Pessoa` com `roles = {}` (mapa vazio ou ausente) faz o(s) login(s) vinculado(s) a ela caírem na tela de espera ao tentar acessar qualquer rota autenticada.

**BR-ACL-004** — Remover todas as entradas de `roles` de uma `Pessoa` equivale a desativar todos os logins vinculados a ela simultaneamente. Não existe campo `disabled` separado.

---

## Módulo Almoço Fraterno

**BR-ACL-005** — `roles.almoco = "voluntario"` concede acesso completo a todas as telas e operações do módulo Almoço Fraterno. Não há subdivisão de papéis dentro deste módulo.

**BR-ACL-006** — Todos os voluntários com `roles.almoco` têm o mesmo nível de acesso operacional: criação, edição e cancelamento de reservas, produtos e pagamentos, respeitando a janela de edição dos 3 eventos mais recentes (ver `BR-ACL-014`).

---

## Módulo Atendimento Fraterno

**BR-ACL-007** — `roles.atendimento = "voluntario"` concede acesso ao módulo Atendimento Fraterno com capacidade de: criar e editar agendamentos, adicionar walk-ins, registrar passes avulsos, operar a lista de check-in e cancelar prescrições de passe.

**BR-ACL-008** — `roles.atendimento = "atendente"` concede, adicionalmente ao papel `"voluntario"`:
- Ser selecionado como `actualVolunteerPessoaId` em agendamentos
- Prescrever passes (a partir de agendamentos onde é o `actualVolunteer`)
- Encaminhar atendidos para Irradiação ou AED
- Ajustar capacidade de `ServicoMensal`
- Cancelar inscrições em serviços mensais

---

## Módulo Membros Anuais

**BR-ACL-015** — `roles.membros = "voluntario"` concede acesso ao módulo Membros Anuais com capacidade de: listar e ver detalhe (sem endereço e sem o telefone de filiação), cadastrar membro novo (inclusive informando o telefone de filiação, sem vê-lo de volta) e registrar renovações. Ver `BR-MBR-007`. _(P8)_ O **contato** (telefone ou username de WhatsApp) é visível a qualquer papel do módulo — ele é dado da `Pessoa`, não do `Membro`. _(contato-whatsapp-pessoa, D4)_ **O telefone de filiação é dado diferente**, restrito a `secretario` — campo novo nascendo restrito, não regressão de acesso: o `voluntario` sempre viu o contato operacional da `Pessoa`, nunca o telefone real de registro ONCA.

> _(nota — catalogo-pessoas-crud, P9)_ **Nem toda URL `/membros/*` é gateada por `roles.membros`.** `/membros/pessoas` é a primeira exceção: é o catálogo de **Pessoas**, entidade de plataforma apenas *hospedada* sob a URL de Membros por organização de menu. Ela tem guarda própria, mais ampla — o gate do catálogo (`BR-ACL-018`) —, e é alcançável **sem** `roles.membros`. As telas de filiação (`/membros`, `/membros/[id]`) continuam exigindo `roles.membros`: a guarda desceu para um route group `(filiacao)` que embrulha só elas. Isso **não amplia nada do módulo Membros em si** — nenhum papel novo é concedido, e cadastrar associado ou registrar renovação continua exigindo `roles.membros` (`BR-MBR-007`). Ver `AD-043`.

**BR-ACL-016** — `roles.membros = "secretario"` concede, adicionalmente ao papel `"voluntario"`: ver endereço e telefone de filiação, editar (endereço, telefone de filiação, preferências) e excluir registros. Ver `BR-MBR-008`.

**BR-ACL-017** — Delegação de `roles.membros` segue `BR-ACL-011`..`BR-ACL-013` sem exceção: um delegador com `roles.membros` (qualquer valor) PODE atribuí-lo a outros, incluindo `"secretario"` — não é uma brecha, é a mesma regra já aplicada a `almoco`/`atendimento`.

---

## Administrador

**BR-ACL-009** — Admins (`roles.gestao = "admin"`) PODEM:
- Visualizar todos os usuários registrados
- Atribuir e revogar qualquer entrada em `roles` para qualquer usuário, inclusive `roles.gestao` (promover/rebaixar admins e delegadores)
- Atribuir módulos a si mesmos sem depender de outro admin

**BR-ACL-010** — _(catalogo-pessoas-autorizacao)_ Quando `count(pessoas com roles.gestao == "admin" e len(uids) > 0) == 1` e há tentativa de remover ou rebaixar o `roles.gestao` dessa única `Pessoa`-admin (seja remoção, rebaixamento para `"delegador"`, ou desvincular seu único login), a API rejeita com HTTP 409. A contagem é de **pessoas**, não de logins: dois logins vinculados à mesma pessoa-admin contam como **um** admin — a proteção conta quem consegue efetivamente logar como admin, não documentos `users`. `len(uids) > 0` exclui pessoas-admin sem nenhum login vinculado (não conseguiriam logar de qualquer forma) e tombstones (`mergedInto` preenchido). _(nota — catalogo-pessoas-reconciliacao, P6)_ A contagem lê `pessoas/{id}.uids` diretamente — nunca `users/{uid}.pessoaId` — então é a **cura do vínculo** (garantir que o `uid` conste em `uids`, não só que o ponteiro esteja correto) que decide se um login de uma pessoa-admin volta a contar para esta proteção depois de preso num ponteiro obsoleto. Corrigir só o ponteiro sem o vínculo deixa a contagem inalterada. Detalhe em `specs/archive/2026-08-06-catalogo-pessoas-reconciliacao/`.

---

## Delegador

**BR-ACL-011** — Delegadores (`roles.gestao = "delegador"`) PODEM atribuir a outros usuários qualquer papel que eles mesmos possuam em `roles`, **exceto** `roles.gestao` — esta é uma exceção declarada. Apenas admins propagam acesso ao painel.

**BR-ACL-012** — Delegadores NÃO PODEM:
- Atribuir, alterar ou revogar `roles.gestao` de outros usuários — a API rejeita com HTTP 403
- Atribuir módulos que eles próprios não possuem em `roles` — a API rejeita com HTTP 403

**BR-ACL-013** — Auto-promoção e auto-rebaixamento:
- Delegadores PODEM se auto-promover dentro dos módulos que já possuem, para **qualquer valor** daquele módulo (ex.: um delegador com `roles.atendimento = "voluntario"` PODE se elevar a `"atendente"`). O que a `BR-ACL-012` proíbe é atribuir um módulo que não se possui — possuir o módulo em qualquer valor já basta, é a mesma leitura da `BR-ACL-017` e é o que o código implementa. _(P8, 2026-08-07)_ Esta alínea dizia "se já for `atendente`", o que exigiria o valor de destino para poder chegar nele e contradizia frontalmente a `BR-ACL-017`; era erro de redação da regra, não do código.
- Delegadores PODEM remover o próprio `roles.gestao` livremente (auto-demote permitido). Perdem acesso ao painel, mantêm módulos operacionais. Se ficarem com `roles = {}`, vão para a tela de espera.
- Auto-promoção em `roles.gestao` (ex.: delegador tentando elevar-se a `"admin"`) NÃO é permitida — apenas outro admin pode conceder `"admin"`.
- _(catalogo-pessoas-autorizacao)_ "Auto" é decidido por **pessoa**, não por login: `pr.PessoaID == pessoaID` do alvo da mutação, não `uid` do ator contra `uid` do alvo. Um login de uma pessoa auto-rebaixando `roles.gestao` da própria pessoa passa pela mesma exceção, ainda que outro login da mesma pessoa esteja com a sessão aberta em outro lugar.

---

## Janela de Edição — Almoço Fraterno

**BR-ACL-014** — _(revisado 2026-05-28)_ Qualquer voluntário com `roles.almoco` PODE criar, editar e cancelar qualquer registro em eventos de Almoço Fraterno cuja `date` esteja dentro dos **últimos 90 dias** — isto é, `date >= hoje − 90 dias`. Eventos futuros são sempre editáveis. Eventos com `date` anterior a esse limite são somente leitura. _(Antes desta revisão: os 3 eventos mais recentes por `date`. Mudado para janela de 90 dias para simplificar a lógica — comparação de data direta em vez de ranking/contagem.)_ _(Nota 2026-09-04: existe um caminho de carga histórica — o importador de dados reais 2026 — em que esta guarda é suspendível por configuração nomeada, com default `aplicar` idêntico ao de produção. Ver AD-051 em `specs/STATE.md`.)_

---

## Catálogo de Pessoas

**BR-ACL-018** — _(catalogo-pessoas-almoco; alargada por catalogo-pessoas-autorizacao/D12; verbos ampliados por catalogo-pessoas-crud/P9)_ O gate `requireCatalogo` (`backend/internal/pessoas/service.go`) controla acesso aos **cinco** endpoints do catálogo de Pessoas: busca (`GET /pessoas?q=` — substituiu `?nome=` e `?contato=` em `telefone-padrao-busca-final`, 2026-11-28; `?contato=` já era o renome de `?telefone=` em `contato-whatsapp-pessoa`/D1), criação (`POST /pessoas`) e, desde a P9, **leitura por id (`GET /pessoas/{id}`) e edição de identidade (`PATCH /pessoas/{id}`)**. O conjunto de papéis autorizados **não mudou** na P9 — só a lista de verbos que a regra governa; a simetria é deliberada: quem pode criar uma Pessoa pode corrigir o nome dela. Detalhe em `specs/archive/*-catalogo-pessoas-crud/`. Autoriza qualquer usuário com `roles.atendimento` **OU** `roles.membros` **OU** `roles.almoco` **OU** `roles.gestao` presente (qualquer valor — sem subdivisão dentro de cada módulo, ver `BR-ACL-005` para `almoco`). `roles.gestao` entrou na P5: o `PessoaPicker` do vínculo de login (painel admin) chama esta mesma busca, e um admin de `gestao` puro (sem nenhum dos três papéis de módulo) ficaria sem conseguir encontrar a pessoa de destino. Escopo-de-fatia, não regra permanente do catálogo: a `Pessoa` é entidade de plataforma, mas as superfícies de escrita ligadas até agora são Atendimento, Membros, Almoço e Gestão (vínculo) — outros módulos que futuramente integrarem o catálogo (ex.: Passes) ampliam este gate de novo.

**BR-ACL-019** — _(catalogo-pessoas-merge)_ `GET /pessoas/merge/preview` e `POST /pessoas/merge` exigem `roles.gestao` presente (qualquer valor — `"admin"` ou `"delegador"`), gate **mais restrito** que `BR-ACL-018` — o merge não é acessível a quem só tem `roles.atendimento`/`roles.membros`/`roles.almoco`. O `POST` exige **adicionalmente** `roles.membros == "secretario"` quando ambas as pessoas envolvidas têm registro de membro vinculado (consolidação — `BR-MBR-008`/`009`); um ator só-`gestao` é bloqueado nesse caso, mesmo com acesso amplo ao catálogo. Divulgação deliberada: a comparação (`GET .../preview`) revela a um ator só-`gestao` a *existência* de filiação dos dois lados (se a mesclagem vai consolidar Membros) — `endereco` e outros campos restritos de `Membro` continuam invisíveis a esse ator. Detalhe em `specs/catalogo-pessoas-merge/`. _(nota — catalogo-pessoas-reconciliacao, P6)_ A varredura de retardatários pós-mesclagem passou a cobrir **4** classes de referência (reserva, agendamento, login, membro — antes só reserva e agendamento) e o resultado reporta o resíduo **discriminado por tipo**, nunca um total único; nenhuma mudança de gate. Detalhe em `specs/archive/2026-08-06-catalogo-pessoas-reconciliacao/`.

_(catalogo-pessoas-consistencia, P12)_ **A varredura deixou de cobrir 4 classes — passa a SETE**: F2 acrescenta os dois campos de voluntário do Atendimento (`voluntariosPrevistos`/`voluntariosEfetivos`) e F10 acrescenta o `mergedInto` de `pessoas` — mesclagem re-apontando tombstones que já apontavam para a duplicata absorvida. As sete classes são medidas pela mesma tabela de descritores (`classesUniformes`, `backend/internal/pessoasmerge/service.go`), percorrida nos mesmos oito pontos do serviço (contagem do preview, re-apontamento da transação principal, rodada de reconciliação, medição de resíduo, o curto-circuito de rodada vazia e as duas funções de contagem de operações); acrescentar uma classe nova (a próxima mordida que usar este mecanismo — prescrições e passes — soma duas) é acrescentar uma entrada na tabela, não tocar os oito pontos à mão. **A mesclagem passa a manter a cadeia rasa** (F10): quando uma `Pessoa` que já havia absorvido outras é ela própria absorvida, os tombstones de entrada são re-apontados para o alvo final, na mesma transação, medidos como as outras classes. A palavra certa é **converge**, nunca *garante*: a profundidade 1 é resultado de re-apontamento na escrita mais varredura pós-commit (D13), não um invariante instantâneo — cadeias já profundas no banco antes desta mordida não são varridas (banco pré-lançamento, mesmo precedente de toda a auditoria), e a leitura continua atravessando a cadeia inteira (`ResolveChainSoft`/`ResolveChainBatch`, `MaxMergeHops`) exatamente como antes: a prevenção na escrita não substitui a travessia na leitura, tem a mesma janela de leitura fantasma de qualquer outra classe da mesclagem.

_(af-passes-prescricoes, 2026-08-19)_ **A varredura deixou de cobrir sete classes — passa a NOVE**: `prescricoes` e `passes` (`Referencias.Prescricoes`/`Referencias.Passes`, `pessoasmerge/types.go`), a mordida que a nota do P12 acima já antecipava por nome. `passes` entra como **uma entrada** na mesma tabela de descritores (`classesUniformes`) — igualdade em `pessoaId`, mesma família das outras oito. `prescricoes` **não** entra na tabela: a unicidade de série `ativo` por pessoa (`BR-AF-PSS-007`) não cabe no vínculo simples de reapontamento — ganha um ramo de consolidação próprio (ao lado do de `membros`) que, quando as duas pessoas mescladas têm série `ativo`, funde as duas numa só (soma `totalPrescrito`/`passesRecebidos`, `ultimoPasseEm` = maior das duas, conclui automaticamente se a soma completa a série) em vez de reapontar cegamente e violar o invariante. Os oito pontos do serviço que a nota do P12 nomeia continuam sendo o alcance do critério de parada da tabela; o ramo de consolidação de `prescricoes` é chamado nos mesmos três lugares que `membros` já usa (`Merge`, `reconcileRound`, `reconcileSweep`), pela mesma razão de simetria. Nenhuma mudança de gate — `BR-ACL-019` continua `roles.gestao` presente, com o mesmo requisito adicional de `roles.membros == "secretario"` quando há consolidação de filiação. Detalhe em `specs/archive/2026-08-19-af-passes-prescricoes/` (após arquivamento).

_(catalogo-pessoas-autorizacao, P5, D4)_ O vínculo de um segundo login a uma `Pessoa` (`POST /api/v1/users/{uid}/vinculo`, gate **`roles.gestao == "admin"` exclusivamente** — mais restrito ainda que este BR-ACL-019, que aceita `"delegador"`) entra pelo **mesmo** `pessoasmerge.Merge` desta regra: a pessoa do catálogo é `target`, a pessoa do login que está sendo vinculado é `duplicate`. Herda, portanto, o requisito de `roles.membros == "secretario"` quando ambos os lados já têm registro de `Membro` — um admin sem `secretario` não consegue vincular um login a uma pessoa que já é membro quando o próprio login também já é. Não é bug: é a mesma regra de consolidação de filiação, chegando por outra porta. _(catalogo-pessoas-consistencia, P12)_ Pela mesma porta, o vínculo de login herda também o **re-apontamento de tombstones** (F10) e a **soma das sete classes no teto de operações** de uma transação — se a `Pessoa` do login sendo vinculado já havia absorvido outros registros numa mesclagem anterior, esses tombstones são re-apontados para o alvo do vínculo na mesma transação, e contam no mesmo limite de 500 escritas que qualquer outra mesclagem. De novo, não é bug: é a mesma regra chegando por outra porta. Razão do gate mais restrito (`admin`, não `gestao` presente): a união de papéis do vínculo (`UnionRoles`, mais permissivo por módulo) pode conceder `roles.gestao` a um login que não o tinha — só admin muta `roles.gestao` (`BR-ACL-011`/`012`). O desvínculo (`DELETE .../vinculo`) usa o mesmo gate `admin` e a mesma proteção de último admin (`BR-ACL-010`) contando pessoas, não logins. Detalhe em `specs/archive/2026-08-03-catalogo-pessoas-autorizacao/`.
