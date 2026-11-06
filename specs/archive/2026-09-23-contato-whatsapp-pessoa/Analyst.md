# Analyst: Contato de Pessoa e links de WhatsApp por username

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Large

O WhatsApp passou a oferecer **usernames**, e com eles a opção de esconder o número de telefone de quem não está nos contatos. O JASSG recebe pedidos por WhatsApp; desde o rollout, parte dos remetentes chega **só como username**, sem número algum. Hoje o sistema trata o dado de contato de uma `Pessoa` como *telefone* — no nome do campo, nos rótulos de UI, na chave de busca e na construção do link `wa.me` — e um username não cabe em nenhuma dessas três coisas.

Duas necessidades distintas saem daí, e a feature atende as duas:

1. **Operação (Almoço, Atendimento, catálogo):** quem atende precisa conseguir **registrar** um contato que é username e **abrir a conversa** a partir dele. O papel afetado é qualquer portador de `roles.almoco`, `roles.atendimento`, `roles.membros` ou `roles.gestao` — todos os que já alcançam o catálogo por `BR-ACL-018`.
2. **Filiação (Membros):** o associado oficial da nonprofit (registro ONCA) precisa ter **telefone de verdade** registrado, mesmo quando essa pessoa esconde o número no WhatsApp. Esse telefone é dado de filiação, não dado operacional — e por isso nasce restrito, como o `endereco` já é. O papel afetado é `roles.membros` (`voluntario` e `secretario`, com visibilidades diferentes).

### Enquadramento: o campo já é string livre

Levantamento do código muda o tamanho real da mordida e precisa ficar registrado antes de qualquer decisão:

- O campo persistido é **`pessoas/{id}.phone`** (não `telefone`), e **`BR-AF-AGD-020` já o define como string livre**: *"O campo `phone` é string livre. A API NÃO valida o formato — aceita qualquer string."* O backend nunca validou formato de telefone.
- O Almoço **já chama esse dado de `contact`** no wire (`Reserva.contact`, derivado por join de `pessoas/{id}.phone`).
- A UI **já roteia por heurística** em `frontend/src/lib/phone.ts` (`contactLink`): dígitos/`+` → WhatsApp; `@handle` → Instagram; começa com letra → texto livre sem link.

Ou seja: **"nome + telefone" → "nome + contato" é predominantemente renomeação semântica, mudança de rótulos pt-BR e uma nova rota de link — não uma migração de schema.** O que é genuinamente novo é (a) reconhecer username como destino de `wa.me`, (b) o que fazer com a colisão do prefixo `@`, (c) a chave de busca, e (d) o campo `telefone` do módulo Membros.

**Mobile vs desktop:** ambos. Caixa e Recepção são desktop por decisão; Reservador, Cozinha e as telas de Membros/catálogo são mobile-first. Nenhuma superfície nova de tela é criada — a feature altera campos e links em telas que já existem nos dois contextos.

---

## Escopo

**Incluído:**

- Redefinir o dado básico de identidade da `Pessoa` como **nome + contato**, onde contato aceita telefone **ou** username de WhatsApp, permanecendo string livre.
- Renomear a semântica e **todos os rótulos/textos de ajuda pt-BR** que hoje dizem "telefone" ao se referir a esse campo da `Pessoa`.
- Fazer os **links automáticos de WhatsApp** funcionarem para username, nos **quatro** pontos que hoje montam link, incluindo os dois que hoje chamam `waMeUrl` direto e por isso nem sequer tratam o caso `@`/texto.
- Definir o comportamento de **desambiguação** entre telefone, username de WhatsApp e texto livre num único campo.
- Definir a **chave de busca** do catálogo para que uma `Pessoa` cujo contato é username seja encontrável (hoje ela não é — ver achado 3 em *Superfície de impacto*). _(decidido pela Liz no gate: entra nesta feature)_
- Adicionar ao módulo Membros um campo **`telefone` próprio, separado do `contato` da `Pessoa`**, com a proteção de privacidade já existente no módulo replicada.
- Atualizar as regras de negócio afetadas: `BR-AF-AGD-020`, `BR-AF-AGD-021`, `BR-MBR-007`, `BR-MBR-008`, `BR-MBR-009`, `BR-ACL-015`, `BR-ACL-016`.

**Excluído (não-objetivos):**

- **Não** migrar o dado de contato para um tipo estruturado com discriminador persistido (ex.: `{tipo: "username"|"telefone", valor: ...}`). A string livre é a convenção vigente (`BR-AF-AGD-020`) e a heurística de leitura já existe; estruturar é mudança de schema que esta feature não precisa. Se o Architect concluir que precisa, volta ao gate.
- **Não** validar formato de contato no backend. `BR-AF-AGD-020` ("a API aceita qualquer string") permanece intacta — a inteligência é de exibição, não de gravação.
- **Não** verificar se um username existe no WhatsApp. Não há diretório público de usernames; é impossível.
- **Não** adicionar telefone separado a nenhum outro módulo (Atendimento, Almoço). O campo novo é **exclusivo de Membros**.
- **Não** mexer no `endereco` nem em nenhuma outra regra de visibilidade já existente, além de estender a mesma mecânica ao campo novo.
- **Não** fazer backfill nem migração de dados. Banco pré-lançamento e limpo; contatos existentes continuam válidos como estão.
- **Não** tratar a "username key" (PIN) do WhatsApp como dado do sistema — ver Edge cases.

---

## Comportamento

Declarativo. Nenhuma prescrição de arquivo, tipo ou rota — isso é Fase 2.

### Contato da Pessoa

- Quando um operador cadastra ou edita uma `Pessoa`, o sistema deve oferecer **um campo de contato** que aceita telefone, username de WhatsApp ou texto livre, sem rejeitar nenhum formato.
- Quando o sistema exibe o contato de uma `Pessoa`, ele deve mostrar o valor de forma reconhecível pelo operador — número com código de país inferido, ou o username como digitado.
- Quando o contato é reconhecível como **telefone**, o sistema deve oferecer link que abre a conversa de WhatsApp por número.
- Quando o contato é reconhecível como **username de WhatsApp**, o sistema deve oferecer link que abre a conversa de WhatsApp por username. Isso vale tanto para o username escrito **com `@`** quanto **pelado**.
- Quando o contato começa com o marcador explícito de **Instagram**, o sistema deve oferecer link para o perfil do Instagram.
- Quando o contato **não é reconhecível** como nenhum dos anteriores, o sistema deve exibi-lo como texto, sem link — comportamento já vigente, preservado.
- Quando o sistema exibe um link de contato, o ícone deve permanecer genérico (`chat`/`forum`) — WhatsApp e Instagram não são glifos do Material Symbols, restrição já registrada em `phone.ts`.

### Busca no catálogo

- Quando um operador busca uma `Pessoa` pelo contato, o sistema deve encontrá-la **tanto** quando o contato é telefone **quanto** quando é username.
- Quando a busca por contato é feita com um telefone, o sistema deve continuar canonizando a entrada antes de comparar (comportamento atual, `BR-AF-AGD-021`).
- Quando a busca por contato é feita com um username, o sistema deve encontrá-la independentemente de o operador ter digitado **com ou sem `@`**, e sem depender de diferença de maiúsculas — o mesmo valor precisa achar a mesma pessoa nas duas formas em que ele circula.
- Quando a entrada de busca não é reconhecível nem como telefone nem como username, o sistema deve devolver resultado vazio **sem varrer a coleção** — a proteção que hoje evita casar todas as pessoas sem telefone precisa continuar valendo para o novo ramo.

### Links de WhatsApp no sistema todo

- Quando qualquer tela exibe o contato de uma pessoa com intenção de "falar com ela", o link deve ser construído pela **mesma** regra única e centralizada — nenhuma tela pode ter regra própria.
- Quando o contato não produz destino válido, a tela deve exibir o contato sem link, nunca um link quebrado.

### Telefone de Membros

- Quando um Membro é cadastrado ou editado, o sistema deve permitir registrar um **telefone próprio do registro de filiação**, independente do contato da `Pessoa` vinculada.
- Quando o telefone de Membros está preenchido, ele deve representar o número real de contato/registro do associado, sem relação com o que a pessoa expõe no WhatsApp.
- Quando o telefone de Membros está vazio, o sistema deve tratá-lo como "não informado" — nunca cair de volta no contato da `Pessoa`, para não recriar por herança silenciosa o dado que a restrição protege.
- Quando qualquer endpoint expõe campos de `Membro`, o telefone de Membros deve aparecer **apenas** para quem tem `roles.membros == "secretario"`, e ser omitido da resposta para qualquer outro papel.
- Quando um `voluntario` do módulo Membros vê listagem ou detalhe, ele deve continuar vendo nome, **contato da Pessoa**, status e preferências — e **não** ver o telefone de Membros.
- Quando um Membro é editado, apenas `secretario` deve poder alterar o telefone de Membros — mesma porta e mesma restrição de `endereco`.
- Quando um Membro é criado por um `voluntario` preenchendo todos os campos, ele **pode** informar o telefone de Membros no cadastro, mas **não** o vê de volta na resposta nem depois — exatamente a assimetria que `BR-MBR-007` já estabelece para `endereco`.

---

## Regras e restrições

### Invariantes do projeto que incidem

- Toda mutação que altera estado grava **mutação + audit na mesma operação atômica** (`AD-002`). Vale para a edição do contato da `Pessoa` e para o telefone de Membros.
- Permissão validada **antes** de qualquer I/O Firestore; ator resolvido via `Principal` (`uid → pessoaId → pessoas/{id}.roles`, `AD-041`).
- Strings de UI e mensagens de erro da API em **pt-BR**.
- `BR-AF-AGD-020` permanece: **a API não valida formato de contato**. Toda a inteligência de formato é de exibição/roteamento.
- Nenhuma escrita direta do cliente no Firestore — tudo pelo backend.

### Regras de negócio novas ou alteradas

- **O contato da `Pessoa` é dado operacional, deliberadamente aberto.** `BR-ACL-018` autoriza a busca do catálogo a qualquer portador de `roles.atendimento` OU `roles.membros` OU `roles.almoco` OU `roles.gestao`, e `GET /pessoas` entrega o contato a qualquer um deles. Isso é postura escolhida, documentada em `BR-MBR-009` (nota P8): *"Pessoas é operacional — nome e telefone são dado de trabalho, usados para contato por WhatsApp."* A feature **não** altera essa postura.
- **O telefone de Membros é dado de filiação, restrito.** Ele é a contrapartida: existe justamente porque o contato operacional deixou de ser garantia de telefone real.
- **A distinção entre telefone e username não é persistida** — é derivada do valor a cada leitura. Um mesmo campo, uma heurística única, aplicada na exibição.
- **Username de WhatsApp nunca é composto só de dígitos.** A gramática oficial exige ao menos uma letra (ver Pesquisa externa). Isso é o que torna a desambiguação telefone-vs-username determinística e sem ambiguidade real: um valor que canoniza para E.164 é telefone; um valor que casa a gramática de username é username.

#### Roteamento do contato — regra decidida

Decidido pela Liz no gate de Fase 1 (2026-09-16). Substitui a tabela de `BR-AF-AGD-020`, que passa a ter esta redação. **O `@` deixa de significar Instagram e passa a significar WhatsApp** — o canal de trabalho real do JASSG, e a razão de `BR-AF-AGD-020` existir; Instagram é acessório e passa a exigir marcador explícito.

| Valor do contato | Destino |
|---|---|
| Só dígitos, ou começa com `+` | **WhatsApp por número** — heurística de país e aviso fora de `+1`/`+55` preservados, sem mudança |
| `@<username>` | **WhatsApp por username** — o `@` é removido antes de montar o link |
| `<username>` pelado, casando a gramática oficial | **WhatsApp por username** |
| `ig:<handle>` | **Instagram** (`instagram.com/<handle>`) |
| Qualquer outra coisa | **Texto livre, sem link** |

**Gramática oficial de username** (critério único de reconhecimento, confirmado no gate): 3 a 30 caracteres; apenas minúsculas, dígitos, `.` e `_`; **ao menos uma letra**; sem espaços. Qualquer valor fora disso continua texto livre. É exatamente o que impede que anotação (`"sem whats"`, `"casa da Maria"` — maiúscula e espaço) vire link falso.

**Forma do marcador de Instagram — decisão registrada.** O marcador é **`ig:`**, comparado **sem diferenciar maiúsculas** (`ig:`, `IG:`, `Ig:` valem), com o handle após o `:` (espaços em volta tolerados). Escolhido em vez de alternativas como `instagram:` ou `@ig/` porque: (a) `:` **nunca** ocorre num telefone nem num username de WhatsApp — a gramática oficial não o admite —, então o marcador é inambíguo por construção e não pode colidir com os outros ramos; (b) é curto o bastante para digitar numa tela de celular, que é o contexto mobile-first da maioria das personas; (c) ecoa a convenção de esquema de URI, legível para quem nunca viu a regra escrita. A Fase 2 escolhe a redação do rótulo pt-BR; a forma do marcador está decidida aqui.

### Restrição de privacidade a replicar — mecanismo exato

A pergunta "qual proteção de privacidade a gente já tem" tem resposta única e localizada no código: **`BR-MBR-009` — o campo restrito por papel é `endereco`, e só ele.** O mecanismo, como implementado hoje, tem quatro partes que precisam ser replicadas inteiras:

1. **O dado mora no documento do módulo** (`membros/{id}`), não na `Pessoa`. É o que torna a restrição real em vez de teatro.
2. **A resposta da API omite o campo**, em vez de mandar vazio: o campo é ponteiro com `omitempty` no shape de resposta, preenchido **somente** quando o papel do chamador é `secretario`. Ausente ≠ vazio — o frontend distingue os dois.
3. **O filtro é aplicado em *todos* os caminhos de resposta**, uniformemente: listagem, detalhe, criação (inclusive o 201 devolvido a quem acabou de criar), renovação, edição e exclusão. E, por texto expresso de `BR-MBR-009`, **em qualquer endpoint que exponha campos de `Membro`, do módulo Membros ou de fora dele** — `GET /pessoas/merge/preview` é o caso externo já coberto hoje.
4. **A escrita é restrita ao mesmo papel**, pela mesma porta de edição parcial que `endereco` usa, com semântica de três estados (`AD-003`: ausente = no-op, `null` = limpa, valor = grava).

**Por que a objeção da P8 não se aplica ao campo novo.** `BR-MBR-009` registra que `phone` *saiu* do filtro em 2026-08-07 porque era teatro: o telefone vinha da `Pessoa`, e `GET /pessoas` já o entregava a qualquer chamador autenticado — esconder no `MembroView` só produzia inconsistência entre os dois catálogos. A nota fecha com um aviso direto: *"Ampliar de volta o filtro para `phone` exige antes fechar o `GET /pessoas`, senão volta a ser teatro."*

O campo novo **não reabre esse problema, e essa é a justificativa central da feature**: ele não é o contato da `Pessoa` com um filtro remendado por cima — é **outro dado, em outro documento, que `GET /pessoas` não serve e nunca serviu**. A restrição nele é efetiva sem precisar fechar o catálogo operacional. Ele nasce irmão de `endereco`, não sucessor de `phone`. Essa distinção é a regra, não um detalhe de implementação, e precisa sobreviver à Fase 2 — se o Architect propuser derivar, espelhar ou fazer fallback do telefone de Membros a partir do contato da `Pessoa`, a proteção vira teatro de novo e a decisão volta ao gate.

### Superfície de impacto levantada

Inventário do que hoje lê, escreve, valida ou exibe `pessoas/{id}.phone`. Não é prescrição de implementação — é o alcance que a Fase 2 precisa cobrir e o Critic precisa conferir.

**Backend — origem e derivação**

| Onde | Papel no fluxo |
|---|---|
| `backend/internal/pessoas/types.go` | `Pessoa.Phone` (cru) + `Pessoa.PhoneKey` (derivado); payloads de criação e de edição parcial |
| `backend/internal/pessoas/service.go` | `CanonPhone` (canonização soft E.164), recálculo de `phoneKey` na criação e na edição, `SearchByTelefone` |
| `backend/internal/pessoas/handler.go` | query param de busca por telefone |
| `backend/internal/atendimento/service.go` | `pessoaIdentity` — join vivo que popula `phone` em Agendamento, Passe, Prescrição, Serviço, Check-in |
| `backend/internal/almoco/reserva_service.go` | `pessoaIdentity` — join vivo que popula `Reserva.contact` |
| `backend/internal/membros/service.go` | `toView` — monta `MembroView`, aplica o filtro de papel |
| `backend/internal/pessoasmerge/service.go` | usa `phoneKey` na mesclagem de duplicatas |
| `backend/internal/importacao/identidade.go` | dedupe do importador: igualdade de `CanonPhone` é a Regra 1 de identidade |

**Frontend — exibição e entrada**

| Onde | Papel no fluxo |
|---|---|
| `frontend/src/lib/phone.ts` | `guessE164`, `waMeUrl`, `contactLink` — **a regra central**, ponto único a estender |
| `frontend/src/lib/components/atendimento/AgendamentoCard.svelte` | link via `contactLink` |
| `frontend/src/lib/components/atendimento/CheckinPasseCard.svelte` | link via `contactLink` |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | link via **`waMeUrl` direto** |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` | link via **`waMeUrl` direto** |
| `frontend/src/lib/components/pessoas/PessoaPicker.svelte` | entrada + busca; reescreve o campo com `guessE164` ao sair |
| `frontend/src/routes/(app)/membros/pessoas/+page.svelte` | edição de nome/contato do catálogo; exibe a chave de busca |
| `frontend/src/routes/(app)/membros/(filiacao)/+page.svelte` e `[id]/+page.svelte` | exibem contato; **onde o telefone de Membros passa a aparecer** |
| `frontend/src/routes/(print)/almoco/folha-takeout/+page.svelte`, `lib/folhaTakeout.ts`, `lib/identidadeReservas.ts`, `lib/types.ts` | propagam contato sem montar link |

**Três achados desse levantamento que a Fase 2 precisa resolver, e que o pedido original não previa:**

1. **Dois dos quatro pontos de link chamam `waMeUrl` direto, não `contactLink`.** Caixa e lista de Reservas montam `https://wa.me/<dígitos>` a partir de `Reserva.contact` sem passar pela heurística. Hoje, um contato que seja `@handle` ou texto simplesmente não vira link nessas telas (o valor não tem 8 dígitos, então `waMeUrl` devolve nulo) — o Instagram já não funciona ali, e o username também não funcionaria. **O requisito da Liz "os links automáticos do sistema todo precisam se adaptar" só é cumprido se esses dois pontos passarem a usar a regra central.**
2. **`Reserva.contact` está documentado como E.164 e não é.** O comentário do campo afirma *"se preenchido, E.164 — derivado de `pessoas/{id}.phone`"*, mas a origem é string livre por `BR-AF-AGD-020`. A afirmação já é falsa hoje para um `@handle`; com username ela fica ostensivamente falsa. Precisa ser corrigida junto, senão a Fase 2 constrói sobre uma premissa errada.
3. **Uma `Pessoa` cujo contato é username é hoje inencontrável pela busca de contato.** `SearchByTelefone` canoniza a entrada com `CanonPhone` e, quando não canoniza, devolve vazio **sem sequer emitir query** — proteção deliberada contra casar todos os registros sem telefone. Como username nunca canoniza, o `phoneKey` dessas pessoas é `""` e a busca por contato nunca as alcança. Isso torna `BR-AF-AGD-021` (autocomplete por nome **ou** telefone) parcialmente inoperante para a nova realidade: sobra só a busca por nome. **É um buraco funcional real, não cosmético** — o operador que recebe um pedido por WhatsApp muitas vezes tem o username antes de ter o nome. **Decidido pela Liz no gate: corrigir nesta feature.**

   Duas restrições que a Fase 2 herda ao fechar esse buraco. Primeira: o curto-circuito que hoje protege contra `Where(phoneKey, "==", "")` — que casaria **todas** as pessoas sem telefone — precisa continuar valendo para o ramo novo; uma chave de username vazia não pode virar query. Segunda: as duas buscas atuais (`SearchByNome` por prefixo de `nameFold`, `SearchByTelefone` por igualdade de `phoneKey`) usam **índice single-field automático, sem composite** — precedente registrado como `AD-038`, e `firestore.indexes.json` não tem nenhuma entrada para `pessoas`. Manter essa propriedade é desejável: uma chave de busca de username que seja igualdade ou prefixo sobre um campo só não exige índice novo, e o arquivo de índices continua intocado.

---

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Contato vazio | Sem link, sem erro. Comportamento atual preservado. |
| Contato é texto livre que não é telefone nem username (ex.: "não tem whats", "falar com a filha") | Exibido como texto, **sem link**. A gramática de username não pode ser permissiva a ponto de transformar anotação em link falso. |
| Username com maiúsculas ou espaços ("Maria Silva") | Não casa a gramática oficial (só minúsculas, sem espaço) → texto livre, sem link. É o que protege o cenário acima. |
| Contato é telefone de país fora de `+1`/`+55` | Link montado, com aviso visual. Comportamento atual (`BR-AF-AGD-020`) preservado. |
| Pessoa tem username no WhatsApp **e** telefone conhecido | O `contato` guarda um valor só. Se ela é Membro, o telefone real vai no campo de Membros. Se não é Membro, o operador escolhe o que serve para falar com ela — o sistema não força. |
| Destinatário ativou **"username key"** (PIN de 4 dígitos) no WhatsApp | O link `wa.me/<username>` pode **não bastar** para o primeiro contato: o WhatsApp exige username + key de quem nunca conversou com a pessoa. O sistema **não** armazena nem trata a key (não-objetivo); o link é aberto normalmente e o WhatsApp resolve. A UI não promete entrega. |
| Contato preenchido com username inexistente ou digitado errado | Link é montado (impossível validar — não há diretório público); o WhatsApp mostra o erro. Sem validação do nosso lado. |
| `voluntario` de Membros cria registro informando telefone de Membros | Gravado, e **não** devolvido na resposta nem visível depois — mesma assimetria que `endereco` já tem por `BR-MBR-007`. |
| Telefone de Membros vazio para um Membro cujo contato de `Pessoa` é telefone | "Não informado". **Sem fallback** para o contato da `Pessoa` — o fallback recriaria por herança o vazamento que a restrição evita. |
| Mesclagem de duplicatas em que os dois lados têm telefone de Membros | Consolidação de `Membro` já existe (`BR-MBR-011`); o campo novo entra nela e precisa de regra de precedência definida na Fase 2. Restrição de papel de `BR-ACL-019` (`secretario` quando ambos têm filiação) inalterada. |
| Duas `Pessoa`s com o mesmo username de contato | Não são deduplicadas automaticamente. A Regra 1 do importador dedupe por igualdade de `CanonPhone`, que é vazia para username — então username **não** funciona como chave de identidade nesta fatia. Comportamento aceito; duplicata se resolve pela mesclagem manual, como já acontece hoje para pessoas sem telefone. |
| Contato `@fulano` já cadastrado hoje com intenção de **Instagram** | Passa a abrir **WhatsApp** — ruptura conhecida e aceita no gate. Ver *Consideração de rollout*. |
| Contato `@` sozinho, ou `@` seguido de algo que não casa a gramática (`@Maria Silva`) | Texto livre, sem link. Um `@` isolado já devolve nulo hoje; a regra nova mantém isso. |
| `ig:` sem handle depois, ou só espaços | Texto livre, sem link. |
| Username pelado que casa a gramática mas era, na verdade, uma anotação em minúsculas sem espaço (ex.: `recado`) | Vira link de WhatsApp. Falso-positivo residual aceito: a gramática é o melhor critério disponível, e o operador vê o link e corrige o cadastro. Custo baixo — abre uma conversa inexistente, não vaza dado. |

---

## Pesquisa externa — formato do link `wa.me` para username

Conhecimento fora do repositório; a Knowledge Verification Chain manda buscar fonte e registrar, nunca inventar formato.

**O que foi apurado:**

- **Formato:** `https://wa.me/<username>` — o **mesmo** caminho do link por número, **sem** prefixo `/u/` nem host distinto. A Central de Ajuda do WhatsApp descreve o username criando "um link direto (`wa.me/SeuUsername`)". O link por número segue inalterado: `https://wa.me/<dígitos em formato internacional, sem "+", espaços ou traços>`.
- **Gramática do username:** 3 a 30 caracteres; **ao menos uma letra** (não pode ser só números); apenas **minúsculas**, dígitos, ponto e sublinhado; não pode começar/terminar com ponto, ter dois pontos seguidos, começar com `www.` nem terminar com algo que pareça domínio (`.com`).
- **Consequência de desenho — a mais útil de todas:** como username **nunca** é composto só de dígitos e telefone **é** só dígitos (mais `+`), os dois espaços de valor **não colidem**. `wa.me/<valor>` é não-ambíguo para o WhatsApp, e a nossa heurística de roteamento pode ser determinística em vez de palpite.
- **Rollout:** reservas abriram em 29/06/2026; onda 1 em 07/07/2026; onda 2 em 20/07/2026; restante do mundo a partir de setembro/2026 — ou seja, **em curso agora**. Explica por que a Liz começou a ver usernames chegando.
- **"Username key":** PIN opcional de 4 dígitos, **desligado por padrão**. Quando ligado, quem nunca conversou com a pessoa precisa de username **e** key para o primeiro contato — o link sozinho não basta. Gerado pelo WhatsApp, não escolhido pelo usuário. Registrado como edge case, fora de escopo.

**Nível de confiança e ressalva honesta.** O formato `wa.me/<username>` aparece em trecho atribuído à Central de Ajuda do WhatsApp (`faq.whatsapp.com`, artigos "How to create and manage your username", "About usernames", "How to contact someone by username") e é corroborado de forma consistente por cobertura independente. **Ressalva:** as páginas da Central de Ajuda são renderizadas por JavaScript e **não puderam ser lidas diretamente** — a confirmação veio de trechos indexados dessas páginas oficiais, não do HTML bruto. Confiança **alta, não absoluta**.

**Recomendação para a Fase 2:** antes de fechar a implementação, validar o formato **empiricamente** — abrir `wa.me/<username>` de um username real num aparelho com WhatsApp e confirmar que cai na conversa. É verificação de trinta segundos e elimina a única incerteza externa da feature. **Se falhar, o roteamento de username perde o destino e a feature volta ao gate** — a decisão do `@` e a gramática de reconhecimento continuam válidas, mas o link a construir passa a ser questão aberta, e o escopo sobe para Complex.

Fontes:
- [How to create and manage your username | WhatsApp Help Center](https://faq.whatsapp.com/2535820043482794/)
- [About usernames | WhatsApp Help Center](https://faq.whatsapp.com/658755553162769/)
- [How to contact someone by username | WhatsApp Help Center](https://faq.whatsapp.com/1561101675623754/)
- [How to add and manage your username key | WhatsApp Help Center](https://faq.whatsapp.com/1144586380287578/)
- [It's time to reserve your WhatsApp username | WhatsApp Blog](https://blog.whatsapp.com/its-time-to-reserve-your-whatsapp-username)
- [WhatsApp rolls out usernames to help users hide their phone number | BleepingComputer](https://www.bleepingcomputer.com/news/security/whatsapp-rolls-out-usernames-to-help-users-hide-their-phone-number/)
- [WhatsApp now lets you reserve usernames | TechCrunch](https://techcrunch.com/2026/06/29/whatsapp-now-lets-you-reserve-usernames/)
- [WhatsApp Username rules explained | Business Today](https://www.businesstoday.in/technology/news/story/whatsapp-username-rules-explained-allowed-characters-length-and-restrictions-you-need-to-know-539909-2026-06-30)

---

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| O contato vira tipo estruturado com discriminador? | **Não.** Permanece string livre. `BR-AF-AGD-020` já estabelece que a API não valida formato, a UI já roteia por heurística, e o Almoço já chama o campo de `contact`. Estruturar seria migração de schema sem ganho — a distinção é derivada na leitura. |
| Como distinguir telefone de username no mesmo campo? | Pela gramática oficial: username **exige ao menos uma letra**, telefone é só dígitos (mais `+`). Os espaços de valor não colidem — desambiguação determinística, não palpite. |
| O que `@x` passa a significar? _(decidido pela Liz, 2026-09-16)_ | **WhatsApp.** O `@` deixa de significar Instagram: é assim que username é copiado e compartilhado, e WhatsApp é o canal de trabalho real. Ruptura no `@` já cadastrado reconhecida e aceita — ver *Consideração de rollout*. |
| Como o Instagram passa a ser indicado? _(forma decidida nesta análise)_ | Marcador explícito **`ig:<handle>`**, sem diferenciar maiúsculas. `:` não ocorre em telefone nem em username, então o marcador é inambíguo por construção. Justificativa na regra de roteamento. |
| Texto sem `@` vira link automático com que critério? _(confirmado pela Liz, 2026-09-16)_ | Só se casar a gramática oficial de username: 3–30 caracteres, minúsculas/dígitos/`.`/`_`, ao menos uma letra, sem espaço. Fora disso, texto livre. É o que mantém `"sem whats"` e `"casa da Maria"` como texto. |
| O link de username é `wa.me/<username>`? | Sim, com confiança alta — mesmo caminho do link por número, sem prefixo. Ressalva de fonte e validação empírica recomendada na seção de Pesquisa externa. |
| Qual proteção de privacidade replicar no telefone de Membros? | A de `BR-MBR-009`/`endereco`: dado no documento do módulo, campo **omitido** (não vazio) da resposta salvo para `secretario`, filtro em **todos** os caminhos de resposta e em qualquer endpoint que exponha campos de `Membro`, escrita restrita ao mesmo papel. Detalhado em *Regras e restrições*. |
| A objeção "isso vira teatro" da P8 derruba o campo novo? | **Não.** Ela vale para o contato da `Pessoa`, que `GET /pessoas` entrega a qualquer chamador. O campo novo vive em `membros/{id}`, que `GET /pessoas` não serve — a restrição é efetiva sem fechar o catálogo operacional. |
| O telefone de Membros cai de volta no contato da `Pessoa` quando vazio? | **Não.** Fallback recriaria por herança o vazamento que a restrição evita. Vazio = "não informado". |
| O `voluntario` perde acesso ao telefone que via antes? | **Não.** Ele continua vendo o **contato da `Pessoa`** (incondicional desde a P8, `BR-ACL-015`). O que ele não vê é o campo **novo**, de filiação. Não há regressão de acesso. |
| Precisa de migração/backfill dos contatos existentes? | **Não.** Banco pré-lançamento e limpo; contatos atuais continuam válidos e são lidos pela mesma heurística. |
| A busca por contato passa a alcançar username? _(decidido pela Liz, 2026-09-16)_ | **Sim, entra nesta feature.** Reconhecido como ampliação sobre o pedido original e aceito: quem recebe pedido por WhatsApp costuma ter o username antes do nome, e sem isso o ganho prático da feature fica pela metade. Restrições herdadas no achado 3. |
| O telefone de Membros é só-`secretario`? _(confirmado pela Liz, 2026-09-16)_ | **Sim — mesma regra de `endereco`:** só `secretario` vê e edita. Confirmado também que isto é **campo novo nascendo restrito, não regressão**, e que o `voluntario` continua vendo o `contato` genérico da `Pessoa` normalmente. `BR-MBR-007`/`BR-ACL-015` passam a precisar de redação que distinga os dois dados. |
| Precisa mexer em `firestore.rules` ou índices? | **Não**, em nenhum dos dois casos. Para o campo de Membros: o cliente não lê `membros` direto, toda leitura passa pelo backend. Para a busca por username: se a chave for igualdade ou prefixo sobre um único campo, o índice single-field automático cobre (`AD-038`) e `firestore.indexes.json` — que hoje não tem nenhuma entrada para `pessoas` — permanece intocado. Se a Fase 2 propuser uma chave que exija composite, é sinal de que o desenho ficou complicado demais e vale reconsiderar. |
| Precisa de `onSnapshot` no SPA? | Não. Nenhum dado desta feature é reativo em tempo real; `onSnapshot` segue restrito a `users/{uid}`. |
| Afeta CORS/preview? | Não. Nenhuma origem nova. |

## Consideração de rollout — a ruptura do `@`

Não é tarefa de implementação desta fase; é o risco que a decisão do `@` cria e que a Fase 2 precisa ter diante dos olhos. A Liz foi informada do custo e aceitou no gate.

**O que acontece.** Todo contato hoje cadastrado como `@handle` foi digitado com intenção de **Instagram** e, no dia em que a regra mudar, passa a abrir **WhatsApp** — com o handle do Instagram no lugar do username. O link não dá erro visível do nosso lado: ele abre o WhatsApp e falha lá, ou pior, cai numa conversa com outra pessoa que por acaso tenha aquele username. É reinterpretação silenciosa de dado existente, não perda de dado: **o valor gravado não muda, só o destino do link**.

**Por que não se resolve automaticamente.** Não há como distinguir, olhando o valor, um `@` que era Instagram de um que é WhatsApp — os dois espaços de handle se sobrepõem quase inteiramente. Qualquer reescrita automática de `@x` para `ig:x` chutaria a intenção e erraria justamente nos casos novos.

**O que isso implica, para a Fase 2 ponderar:**

- O volume real de `@` cadastrados é **pequeno e conhecível** — banco pré-lançamento, sem dado legado a preservar. Vale medir antes de decidir: pode ser que a resposta certa seja uma varredura manual de alguns registros, não um mecanismo.
- Se for mais que um punhado, a alternativa é uma passada **assistida** (listar os `@`, alguém decide um a um se vira `ig:` ou fica), nunca automática.
- Vale avisar a equipe de voluntários da troca de significado do `@` junto com o release — é a única mudança da feature que altera o sentido de algo que eles já digitam de memória.

---

## Estado do gate

**Fase 1 fechada em 2026-09-16. Nenhuma questão aberta.** As quatro que a análise levantou foram decididas pela Liz e migraram para *Questões resolvidas*, para a regra de roteamento e para o escopo:

| # | Questão | Decisão |
|---|---|---|
| Q1 | Significado do `@` (colisão Instagram × username de WhatsApp) | `@` = **WhatsApp**; Instagram passa a exigir marcador explícito `ig:` |
| Q2 | Critério para texto sem `@` virar link automático | **Gramática oficial de username**; fora dela, texto livre |
| Q3 | Busca por contato alcançando username | **Entra nesta feature** — ampliação sobre o pedido original, aceita |
| Q4 | Telefone de Membros restrito a `secretario` | **Sim**, mesma regra de `endereco` — campo novo nascendo restrito |

**Nota de escopo:** classificado **Large** conforme o critério do `CLAUDE.md` (multi-componente: backend Go + Firestore + SPA + regra de negócio de privacidade). `Q3` amplia o escopo dentro da mesma classificação — continua Large, porque não introduz padrão arquitetural novo: a busca por username é irmã das duas buscas de catálogo que já existem. **O único gatilho de subida para Complex que permanece** é a validação empírica de `wa.me/<username>` falhar (ver *Pesquisa externa*) — nunca desce.

**Pendência única antes da Fase 2:** a validação empírica do link de username. Não bloqueia o início do Architect, mas precisa estar resolvida antes de a implementação fechar.

---

## Checklist do Analyst

- [x] Objetivo amarrado a papéis/necessidades específicas (operação: catálogo/`BR-ACL-018`; filiação: `roles.membros`)
- [x] Fronteiras de escopo explícitas — incluído e não-objetivos
- [x] Comportamento declarativo, não prescritivo — sem tipos, rotas ou coleções
- [x] Edge cases identificados, incluindo o da "username key"
- [x] Não-objetivos previnem scope creep (estruturar o campo, validar no backend, telefone em outros módulos, backfill)
- [x] Decisão mobile vs desktop registrada
- [x] Conhecimento externo pesquisado, com fonte citada e nível de confiança declarado
- [x] **Todas as ambiguidades resolvidas — nenhuma questão aberta.** `Q1`–`Q4` decididas pela Liz em 2026-09-16; ver *Estado do gate*
- [x] Ruptura em dado existente identificada e registrada como consideração de rollout
- [x] Fase 1 completa — liberada para `sdd-fortalecer` (Fase 3, harden full) conforme o pipeline de Large
