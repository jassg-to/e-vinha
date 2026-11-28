> **⚠ Documento parcialmente desatualizado.** Seções relativas ao modelo de reservas do Almoço Fraterno (campos `mode`/`adults`/`children`, pricing `preco_presencial/2`) descrevem o modelo pré-AD-027. O modelo atual usa `(type, categoria, quantidade)` com campos de preço independentes por categoria (`precoAdulto`, `precoInfantil`, `precoPote`, `precoTakeoutCompleto` — AD-027, AD-028). Fonte canônica: `docs/business-rules/almoco-fraterno/`. Não atualizar este arquivo com base nessas seções sem rever o modelo atual.

## Contexto

O JASSG é um Centro Espírita gerido por voluntários. Hoje, os membros coordenam as atividades (atendimento fraterno, almoço fraterno, entre outros) por canais informais. Este design cobre uma aplicação web do zero: um SvelteKit SPA comunicando-se com uma API REST Go+Chi, com Firebase gerenciando autenticação e Firestore como armazenamento principal.

Papéis diferentes usam dispositivos diferentes:
- **Cozinha** — celulares. Telas: contador de pratos restantes, toggle de sem-reserva por capacidade, gerenciamento de capacidade de sobremesas/produtos. Exige texto e alvos de toque grandes.
- **Caixa** — monitor desktop. Telas: tabela densa de reservas (estilo planilha), aba completa por reserva, registro de pagamento. Exige espaço horizontal e densidade de informação.
- **Membros fazendo reservas antecipadas** — celulares. Exige formulário limpo otimizado para entrada mobile.

Conectividade à internet é esperada; suporte offline está fora do escopo desta fase.

## Objetivos / Não-objetivos

**Objetivos:**
- SPA responsivo: mobile-first para cozinha e entrada de reservas; otimizado para desktop na visão de tabela do caixa
- API Go sem estado protegida por tokens Firebase ID (verificação JWT)
- Firestore como fonte única de verdade para todos os dados do domínio
- Google OAuth como único método de autenticação (sem senhas para gerenciar)
- Dois módulos de atividade independentes: Atendimento Fraterno e Almoço Fraterno

**Não-objetivos:**
- Aplicativo móvel nativo (PWA é aceitável no futuro, mas não está planejado agora)
- Sincronização de dados offline / service-worker
- Notificações por e-mail/SMS (iteração futura)
- Controle de acesso por papel granular além dos papéis existentes (adiado)
- Suporte a múltiplos centros
- Livro-caixa com lançamentos manuais de receita/despesa (fora de escopo desta fase)

## Modelo de Domínio — Almoço Fraterno

### Evento

```
Evento
├── id
├── date: Date
├── meat_capacity: int          padrão 90 (tradicional + simples combinados)
├── vegan_capacity: int         padrão 10
├── meat_remaining: int         começa em meat_capacity; decrementado pela API em transação; 0 = fechado
├── vegan_remaining: int        idem; contador de reservas gerenciado pela API, não editável pela cozinha
├── reservations_open: bool
├── tradicional_walkin_remaining: int | null   null = pools não alocadas (véspera); int = vagas walk-in alocadas pela cozinha; 0 = walk-ins fechados para esse tipo; N = N vagas abertas; decrementado automaticamente quando walk-in dine-in do tipo é registrado
├── simples_walkin_remaining: int | null       idem para simples
├── vegan_walkin_remaining: int | null         idem para vegana
├── preco_presencial: decimal   adulto; criança = metade; igual para tradicional, simples e vegana
├── preco_takeout_completa: decimal
├── preco_takeout_so_pote: decimal
├── fundo_caixa_inicial: ContaDenominacoes | null
├── fundo_caixa_final:   ContaDenominacoes | null
└── created_at
```

Na criação, os três preços e as bebidas (Produtos com `category = bebida`) são copiados do evento anterior. Sobremesas começam em branco — criadas pela cozinha no dia. Se não houver evento anterior, o coordenador informa os preços manualmente e não há bebidas pré-configuradas.

Subir `meat_capacity` ou `vegan_capacity` é a forma explícita de sinalizar a decisão de preparo — a capacidade é o número de referência para compras. Campos separados de decisão de preparo foram descartados por causar confusão (ver D9).

Mês duplicado (ano+mês) é rejeitado na criação.

### ContaDenominacoes (embutido no Evento)

Representa a contagem física de cédulas e moedas canadenses em um momento.

```
ContaDenominacoes
├── c100: int    ← quantidade de notas de $100
├── c50:  int
├── c20:  int
├── c10:  int
├── c5:   int
├── c2:   int
├── c1:   int
├── c025: int    ← quantidade de moedas de $0.25
├── c010: int
└── c005: int
```

```
total = c100×100 + c50×50 + c20×20 + c10×10 + c5×5 + c2×2 + c1×1
      + c025×0.25 + c010×0.10 + c005×0.05
```

### Reserva

```
Reserva
├── id
├── event_id
├── name: string                nome do convidado (não necessariamente o usuário que criou)
├── contact: string             número de telefone; string vazia para sem-reserva criados no caixa
├── extra_charge: decimal       acréscimo avulso opcional (ex.: marmita de sobra vendida mais barata)
├── checked_in_at: timestamp | null   null = não fez check-in
├── created_by_uid: string      somente para auditoria; não usado para controle de acesso (ver D12)
├── created_at
├── payments: Pagamento[]
├── items: Item[]               pratos (tipo, modo, adultos, crianças)
└── product_items: ProductItem[]   bebidas e sobremesas adicionadas no dia
```

### Pagamento (embutido na Reserva)

```
Pagamento
├── method: dinheiro | square | etransfer
├── amount: decimal
└── recorded_at: timestamp
```

```
A pagar = Σ (custos dos itens)
        + Σ (product_item.price × product_item.quantity)
        + extra_charge
        − Σ (valores dos pagamentos)
```

O A pagar pode ser quitado em múltiplos eventos de pagamento (ex.: pratos no check-in, sobremesas 30 min depois). Doações genuínas de convidados são tratadas pelo convidado simplesmente pagando mais que o A pagar; nenhum campo especial é necessário — o excesso flui para o caixa naturalmente.

### Item (embutido na Reserva)

```
Item
├── type: tradicional | simples | vegana
├── mode: aqui | takeout-completa | takeout-só-pote
├── adults: int                 ≥ 1, salvo se children > 0
└── children: int               DEVE ser 0 para modos takeout (meia-entrada = somente presencial)
```

> **Refinamento (`reservas-anotacao-vagas`, 2026-11-28):** a observação por item (`notes`, "sem arroz", "só couve") saiu. No lugar, a **reserva** ganha um campo de topo `anotacao` (texto livre, opcional, até 500 caracteres), que vale para a reserva inteira ("chega às 13h", "paga o da mãe também") — ver `BR-ALM-RSV-031`.

Restrição: (type, mode) é único dentro da lista de itens de uma reserva.

### ProductItem (embutido na Reserva)

```
ProductItem
├── product_id: string
├── name: string                snapshot do nome no momento da venda
├── price: decimal              snapshot do preço no momento da venda
└── quantity: int
```

O snapshot de nome e preço preserva o registro histórico para auditoria da tesoureira, mesmo que o Produto seja editado depois.

### Produto

Bebidas e sobremesas são modelados como Produtos — entidade unificada com estoque opcional.

```
Produto
├── id
├── event_id
├── name: string                "Brigadeiro", "Água 500mL", "Guaraná Antarctica"
├── category: bebida | sobremesa
├── price: decimal              definido na criação; sem padrão assumido
└── remaining: int              -1 = ilimitado (maioria das bebidas)
                                 0 = esgotado ou fechado manualmente
                                 N = unidades restantes
```

Bebidas padrão (Água, Refri/Suco, Guaraná) são pré-configuradas por evento com `remaining = -1`. Sobremesas são criadas no dia do evento pela cozinha com `remaining = N` (quantidade trazida).

Adicionar um ProductItem a uma reserva decrementa `remaining` no Produto dentro de uma transação Firestore (mesmo padrão de `meat_remaining`), prevenindo race condition quando dois usuários adicionam o último item simultaneamente. Se `remaining == -1`, não decrementa. O total vendido por produto é derivável somando `product_item.quantity` em todas as reservas do evento.

### Capacidades

`meat_remaining` e `vegan_remaining` vivem no documento do Evento como contadores denormalizados, análogos a `Produto.remaining`. A API os atualiza dentro da mesma transação Firestore que cria, edita ou cancela uma reserva. Não há campo de estado "fechado" separado — o fechamento é derivado do teste de zero.

```
Na criação do Evento:
  meat_remaining = meat_capacity
  vegan_remaining = vegan_capacity

A cada reserva criada:
  meat_remaining -= Σ (adults + children) dos itens com type ∈ {tradicional, simples}
  vegan_remaining -= Σ (adults + children) dos itens com type = vegana

Capacidade fechada quando:
  meat_remaining == 0  →  carne fechada (vegana pode continuar aberta)
  vegan_remaining == 0 →  vegana fechada
  OU prazo de sábado à noite → fecha todas as reservas (reservations_open = false)

Para exibição: reservado = meat_capacity − meat_remaining
```

A visão de caixa pode forçar uma reserva mesmo com `meat_remaining == 0`, fazendo o valor ir negativo. Isso é intencional e sinalizado visualmente.

### Preços

Preços são por evento e vivem no documento do Evento. O preço depende exclusivamente do **modo** — tradicional, simples e vegana custam o mesmo para o mesmo modo. Criança paga metade do presencial; meia-entrada só existe no modo presencial.

```
Modo                       Preço
──────────────────────────────────────────────────
presencial (adulto)        evento.preco_presencial
presencial (criança)       evento.preco_presencial / 2
takeout-completa           evento.preco_takeout_completa
takeout-só-pote            evento.preco_takeout_so_pote

Total por reserva = Σ (adults × preço[mode] + children × preço[mode] / 2)
```

### Visão da cozinha (tempo real)

O display muda de semântica entre dois momentos distintos _(revisado 2026-06-10: a véspera conta
**todas** as reservas, dine-in e takeout; a separação dine-in/takeout acontece no modo dia)_:

**Véspera do evento** (`tradicional_walkin_remaining IS NULL`):

```
Para cada combinação tipo T × categoria C:
  total_T_C = Σ quantidade × peso(C) dos itens com type = T AND categoria = C
Para cada tipo T:
  total_T = Σ total_T_C sobre todas as categorias
  → exibido como meta de preparo: contagens por combinação
    (ex.: 3 vegana·adulto, 4 vegana·takeout-completo) + total geral
    por tipo (ex.: vegana 7); peso(C) é o mesmo da capacidade
    (infantil → 0.5, demais → 1.0) — contagens podem ser fracionárias
```

**Dia do evento** (cozinha alocou as pools: `tradicional_walkin_remaining IS NOT NULL`):

```
Para cada tipo T ∈ {tradicional, simples, vegana}:
  nao_chegaram_T = Σ quantidade para itens dine-in onde
    type = T, reservation.checked_in_at = null

Vagas walk-in editáveis pela cozinha (autoridade):
  tradicional_walkin_remaining  →  campo editável direto no Evento
  simples_walkin_remaining      →  campo editável direto no Evento
  vegan_walkin_remaining        →  campo editável direto no Evento

A cozinha seta tradicional_walkin_remaining, simples_walkin_remaining e
vegan_walkin_remaining ao abrir o evento no dia. Ao registrar um walk-in
dine-in, o contador do tipo correspondente é decrementado automaticamente.
Pool = 0 → walk-ins fechados para esse tipo (UI avisa; API permite ir negativo).
```

`nao_chegaram_T` de fato ignora take-out: reservas somente takeout têm zero itens dine-in e portanto contribuem 0 automaticamente — a cozinha mede demanda de panela, e take-out não ocupa panela. Isso é sobre o contador da cozinha; não significa que o take-out não tem indicador de presença nenhum. Desde 2026-09-04 (`caixa-checkin-takeout`/AD-050), a tela de caixa registra a retirada de encomendas de take-out no balcão pelo mesmo controle de check-in usado para dine-in — a cozinha simplesmente não lê esse dado.

---

## Modelo de Domínio — Atendimento Fraterno

Sessões ocorrem toda quarta-feira das 18:00 às 20:00. Cada sessão pode ter até 6 consultas distribuídas em 4 slots (recomendado até 2 por slot — aviso, não bloqueio), mais walk-ins ilimitados. Além das consultas, a sessão inclui passes e pode gerar encaminhamentos para serviços mensais.

### Agendamento

```
Agendamento
├── id
├── attendeeName: string
├── contact: string
├── date: Date                         deve ser quarta-feira, salvo isEmergency
├── slot: "18:10"|"18:35"|"19:00"|"19:30" | null   null para walk-in e emergenciais
├── status: agendado | confirmado | walk-in | realizado | cancelado | remarcado | no-show
├── isEmergency: bool                  emergenciais aceitam qualquer data; criados direto com realizado
├── plannedVolunteerPessoaId: string | null  voluntário previsto (continuidade de caso); referencia pessoas/{id}
├── actualVolunteerPessoaId: string | null   atendente que realizou; opcional; DEVE referenciar uma Pessoa com roles.atendimento = "atendente" (AD-041); ao definir, aplica travamento
├── createdBy: string                   pessoaId de auditoria (AD-041 — não é mais o uid do login)
└── createdAt
```

`plannedVolunteerName`/`actualVolunteerName` e `locked` NÃO são campos persistidos: são derivados na resposta (join vivo com `pessoas/{id}` os dois nomes; `locked` calculado a partir de `actualVolunteerPessoaId`/`isEmergency`/`date`/hora atual) — mesmo padrão de `name`/`contact` do atendido desde a P7 (`agendamento-pessoa-obrigatoria`).

Regra de travamento: quando `actualVolunteerPessoaId` está definido, o registro trava às 00:00 (fuso `America/Toronto`) do dia `date + 2` — imediatamente se `isEmergency = true`. Até a fronteira, qualquer voluntário com acesso ao módulo AF pode editar o registro, mesmo com `actualVolunteerPessoaId` definido; depois dela, somente essa Pessoa pode editar ou cancelar. Sem `actualVolunteerPessoaId`, qualquer voluntário pode editar mesmo após `realizado`. Decisão original registrada como D14; refinamento da janela (2026-07-09) e o rename de campos (2026-08-16) documentados lá.

Regra de slot: para uma dada `(date, slot)`, o recomendado é no máximo 2 agendamentos com status ≠ `cancelado`. A UI de agendamentos avisa antes de salvar (confirmação em dois passos) quando há 2 ou mais; a API e a importação aceitam sem bloqueio.

### PrescricaoPasse

Criada a partir de um agendamento `realizado` quando o atendente encaminha o atendido para receber uma série de passes semanais. A prescrição aparece na lista de check-in de todas as sessões futuras até ser concluída ou cancelada.

```
PrescricaoPasse
├── id
├── appointmentId: string              agendamento de origem
├── attendeeName: string               copiado do agendamento
├── contact: string                    copiado do agendamento
├── totalPrescrito: int                ex.: 6
├── passesRecebidos: int               começa em 0; incrementado a cada PasseSessao vinculada criada
├── ultimoPasseEm: timestamp | null    timestamp do último PasseSessao vinculado; null se passesRecebidos = 0
├── status: ativo | concluido | cancelado
├── prescritoPorUid: string
└── createdAt
```

```
Conclusão automática:
  passesRecebidos = totalPrescrito  →  status = concluido

Exibição na lista de check-in:
  status = ativo AND ultimoPasseEm ≥ hoje − 28 dias
  OR (ultimoPasseEm IS NULL AND createdAt ≥ hoje − 28 dias)
  → ver D25
```

### PasseSessao

Registra uma ocorrência individual de passe dado em uma sessão — seja vinculado a uma prescrição ativa ou avulso. É a fonte de verdade para o total de passes no relatório anual.

```
PasseSessao
├── id
├── attendeeName: string
├── contact: string
├── sessionDate: Date              a quarta-feira em que o passe foi dado
├── prescricaoId: string | null    null = passe avulso; string = vinculado a PrescricaoPasse
├── appointmentId: string | null   referência ao Agendamento da mesma sessão, se houver
├── registradoPorUid: string
└── createdAt
```

Ao criar uma PasseSessao com `prescricaoId` definido: incrementa `PrescricaoPasse.passesRecebidos` e atualiza `ultimoPasseEm` dentro da mesma transação. Se `passesRecebidos` atingir `totalPrescrito`, marca a prescrição como `concluida`.

**Conversão de avulso para início de prescrição:** quando um atendente prescreve uma nova série e existe uma PasseSessao avulsa do mesmo dia para a mesma pessoa, o sistema oferece vincular esse passe à nova prescrição — a conversão requer confirmação explícita do atendente (um toque ou uma tecla), não é automática. Se confirmado: `PasseSessao.prescricaoId` recebe o id da nova prescrição e `passesRecebidos` começa em 1. Caso contrário, começa em 0.

**Nova prescrição conclui a anterior:** ao criar uma `PrescricaoPasse` para uma pessoa que já tem uma prescrição `ativo`, a prescrição anterior é marcada `concluida` imediatamente (registrando quantos passes foram recebidos até ali).

> **Refinamento (af-passes-prescricoes, 2026-08-19) — modelo implementado diverge do esboço acima em cinco pontos, todos derivados da entidade `Pessoa` do catálogo central (inexistente quando os blocos ASCII acima e D15/D17/D24/D25/D26/D38 foram escritos):**
> 1. **`attendeeName`/`contact` não são campos persistidos** em nenhuma das duas entidades — são `name`/`contact` **DERIVADOS** (join vivo com `pessoas/{pessoaId}` no momento da resposta), mesmo padrão do `Agendamento` desde a P7. `pessoaId` é o campo canônico e obrigatório desde o dia 1 (sem período de snapshot a migrar, ao contrário do `Agendamento`).
> 2. **`ultimoPasseEm` é a DATA da sessão** (`"YYYY-MM-DD"`, o mesmo valor de `PasseSessao.sessionDate`), não um `timestamp` do instante da escrita — um passe retroativo (até 15 dias no passado, `BR-AF-PSS-011`) tem de contar a partir de quando a pessoa de fato compareceu, senão a janela de 28 dias (D25) mediria errado. `createdAt` continua sendo o instante real, para auditoria.
> 3. **Grafia do status é feminina em todo o pacote: `ativo | concluida | cancelado`** (não `concluido`, que aparece nos blocos ASCII e em D38 acima por inconsistência de grafia anterior à implementação — as BRs sempre usaram a forma feminina).
> 4. **`PrescricaoPasse` ganha `mergedInto`/`mergedAt`** (mesmos nomes e semântica de `Pessoa`): quando a mesclagem de duas pessoas encontra duas séries `ativo`, consolida numa só e a absorvida vira tombstone (nunca apagada) — ver `BR-ACL-019` (P3/`af-passes-prescricoes`) para o desenho completo.
> 5. **Autoria é por `pessoaId`, não `uid`** (`prescritoPorUid`/`registradoPorUid` viram `createdBy` com o `pessoaId` de quem agiu, AD-041) — `PrescritoPorNome` é join vivo sobre `createdBy` tal como gravado, **não** re-apontado pela mesclagem (AD-041 D6): reflete a Pessoa histórica, não a canônica.

### ServicoMensal

Representa a capacidade de um serviço de encaminhamento (Irradiação ou Atendimento Espiritual à Distância) para um período específico. Id determinístico (`{tipo}_{periodo}`) — a unicidade de `(tipo, periodo)` é o próprio path do documento, não uma regra checada à parte (`BR-AF-SVC-016`).

```
ServicoMensal
├── id                                  "irradiacao_2026-09" (determinístico, {tipo}_{periodo})
├── tipo: irradiacao | aed              minúsculo, sem acento — entra no id (A3)
├── periodo: string                     "2026-09" (ano-mês, zero-padded)
├── capacidade: int                     sempre > 0 (BR-AF-SVC-017)
├── vagasRestantes: int                 contador denormalizado; negativo em irradiacao (soft cap), nunca em aed (hard cap)
├── createdAt
├── updatedAt
├── createdBy: string                   pessoaId (AD-041), nunca uid de login
└── criadoAutomaticamente: bool         true quando o mês nasceu de uma inscrição (SVC-005) — rastro de auditoria
```

### InscricaoServicoMensal

Id automático (não determinístico, diferente de `ServicoMensal`) — `pessoaId` muda quando a mesclagem re-aponta, e um id que codificasse a chave de unicidade ficaria mentindo depois da primeira mesclagem.

```
InscricaoServicoMensal
├── id
├── servicoMensalId: string
├── tipo: irradiacao | aed              denormalizado (A6) — imutável por regra
├── periodo: string                     denormalizado (A6) — imutável por regra
├── pessoaId: string                    canônico, resolvido do agendamento de origem — NUNCA o valor cru (pode ser tombstone)
├── appointmentId: string                referência ao agendamento de origem — SEMPRE preenchido nesta mordida (Q5), não nullable
├── createdAt
├── createdBy: string                   pessoaId do voluntário efetivo (SVC-009)
└── updatedAt                           NÃO É CAMPO MORTO — a mesclagem grava nele a cada re-apontamento (classe uniforme)
```

> **Cinco divergências entre este bloco e o esboço original do Architect.md, achadas ao implementar (harden R1-W4):**
> 1. **`AED` → `aed` minúsculo.** O tipo entra no id determinístico do documento (`{tipo}_{periodo}`) — maiúsculo tornaria o id sensível a caixa.
> 2. **`servicoId` → `servicoMensalId`.** Nome do campo de referência ajustado para bater com o nome da entidade.
> 3. **`attendeeName`/`contact` deixam de ser persistidos** — a inscrição vincula-se ao catálogo (`BR-AF-SVC-009`, decisão da dona Q1): identidade é join vivo com `pessoas/{pessoaId}` no momento da resposta (`InscricaoView.Nome`/`Contact`), mesmo padrão de `Agendamento` (P7) e `PrescricaoPasse`/`PasseSessao` (bloco acima).
> 4. **`inscritoPorUid` → `createdBy`** com o `pessoaId` de quem agiu (AD-041), não o `uid` de login.
> 5. **`appointmentId` deixa de ser `nullable`** — nesta mordida existe um único caminho de criação (`BR-AF-SVC-009`), e por ele a referência ao agendamento está sempre presente; a opcionalidade no tipo Go é tolerância de modelo a um caminho futuro, não caminho de UI hoje (`BR-AF-SVC-010`, Analyst Q5).
>
> Além dos dois blocos: `ServicoMensal` ganha `updatedAt`, `createdBy` e `criadoAutomaticamente`, nenhum dos quais estava no esboço original.

A API atualiza `vagasRestantes` dentro de uma transação Firestore para evitar race condition (mesmo padrão de `meat_remaining` no Almoço). Reduzir a capacidade abaixo do número atual de inscritos é rejeitado.

### Lista de check-in da sessão (visão unificada)

```
Para uma data D de sessão:

  agendamentos_do_dia = Agendamentos onde
    date = D AND status ∈ {agendado, confirmado, walk-in}

  passes_ativos = PrescricaoPasse onde
    status = ativo
    AND (ultimoPasseEm ≥ D − 28 dias
         OR (ultimoPasseEm IS NULL AND createdAt ≥ D − 28 dias))

  passes_avulsos_hoje = PasseSessao onde
    sessionDate = D AND prescricaoId = null
    excluindo os que têm appointmentId referenciando um agendamento_do_dia
    (evita duplicação de pessoa que tem AF + passe no mesmo dia)

  check_in_list = agendamentos_do_dia ∪ passes_ativos ∪ passes_avulsos_hoje
                  (ordenados por attendeeName ou slot)
```

Ações disponíveis na lista:
- **"Nova pessoa para passe"** → cria PasseSessao avulsa para pessoa não listada
- **"Walk-in AF"** → cria Agendamento com status `walk-in` (já existia)
- **"Recebeu passe"** em entrada com PrescricaoPasse → cria PasseSessao vinculada, incrementa `passesRecebidos`
- **"Recebeu passe"** em entrada de Agendamento → cria PasseSessao com `appointmentId` e `prescricaoId` (se prescrição ativa para a pessoa)

O propósito é resolver na recepção casos em que a pessoa chega para passe mas também possui atendimento marcado, ou declara ter agendamento mas não está na lista — a visão única elimina a ambiguidade sem consultar dois sistemas separados.

## Decisões

### D1: Firebase Authentication + Firestore em vez de auth própria + PostgreSQL

**Decisão**: Usar Firebase Auth (provedor Google) e Firestore.

**Justificativa**: Elimina infraestrutura de autenticação auto-hospedada. Os listeners em tempo real do Firestore se adequam ao caso de uso de contagem de lugares ao vivo no Almoço Fraterno. O plano gratuito do Firebase cobre os volumes de uso esperados.

**Alternativas consideradas**:
- JWT próprio + PostgreSQL: mais controle, mas overhead operacional significativo para uma organização voluntária sem pessoa de infraestrutura dedicada.
- Supabase: ergonomia similar, mas menos integração com o ecossistema Google.

### D2: Go + Chi como camada de API REST (não Firestore direto do cliente)

**Decisão**: Todas as escritas e lógica de negócio passam pela API Go; o SPA apenas lê via API, não diretamente do Firestore.

**Justificativa**: Centraliza validação e regras de negócio (ex.: limites de capacidade de reservas, invariantes de saldo do caixa). O Firebase Admin SDK em Go pode verificar tokens ID server-side, fornecendo uma fronteira de autenticação limpa.

**Alternativas consideradas**:
- Somente Firestore Security Rules (sem backend): mais rápido de construir, mas regras complexas tornam-se insustentáveis conforme a lógica de negócio cresce.

### D3: SvelteKit em modo SPA (sem SSR)

**Decisão**: Usar `adapter-static` com `ssr = false`. Implantação no Firebase Hosting.

**Justificativa**: Simplifica o deploy (arquivos estáticos + API Go). Sem HTML renderizado no servidor; todos os dados são específicos do usuário e carregados pós-autenticação.

**Alternativas consideradas**:
- SvelteKit com SSR no Cloud Run: adiciona um segundo serviço implantado e complica a autenticação (cookie vs. token).

### D8: Visão do caixa é uma tabela densa, não cards

**Decisão**: A lista de reservas do caixa usa um layout de tabela compacta (uma linha por reserva) espelhando o fluxo de trabalho existente no Google Sheets. As visões de cozinha e entrada de reservas são mobile-first.

**Justificativa**: O caixa trabalha em um monitor desktop e escaneia 30+ nomes de uma vez. Uma UI baseada em cards exigiria rolagem excessiva e perderia a visão geral do status de pagamento que a equipe depende. Manter o modelo mental visual próximo da planilha reduz o custo de retreinamento.

**Colunas visíveis por linha (tabela desktop)**: nome · Chegou? (checkbox, `checked_in_at != null`) · resumo de itens · A pagar · indicadores de método de pagamento. Toque/clique em uma linha para abrir a aba completa.

### D4: Isolamento de módulo via agrupamento de rotas

**Decisão**: Cada atividade é um grupo de rotas independente no SvelteKit (`/(atendimento)`, `/(almoco)`) e um pacote distinto em Go (`internal/atendimento`, `internal/almoco`).

**Justificativa**: Mantém os módulos independentemente alteráveis. Uma nova atividade pode ser adicionada sem tocar nas existentes.

### D5: Reserva como cesta de itens tipados

**Decisão**: Uma reserva é um nome + status de pagamento + uma lista de itens. Cada item é (type, mode, adults, children) — a observação por item saiu em 2026-11-28; o texto livre agora é a `anotacao` da reserva (BR-ALM-RSV-031). Sem documentos separados por item — itens são embutidos no documento da reserva.

**Justificativa**: Uma família frequentemente faz pedidos entre tipos e modos em uma única transação. Embutir itens evita leituras de múltiplos documentos no caso comum e mantém as operações de check-in e divisão atômicas por reserva.

**Restrição**: Unicidade de (type, mode) dentro de uma reserva é aplicada pela API, não pelas regras do Firestore.

### D6: Sem estado CONCLUÍDO rígido em eventos

**Decisão**: Eventos não têm um estado terminal bloqueado. O caixa permanece aberto após o dia do evento para acomodar retiradas de takeout e pagamentos que acontecem 1–2 dias depois.

**Justificativa**: Reservas takeout são pagas na retirada, não no evento. Um fechamento rígido bloquearia entradas legítimas no caixa. Coordenadores decidem informalmente quando a conciliação está completa.

**Implicação**: `reservations_open` é uma flag booleana independente, não parte de uma máquina de estados. Walk-ins são controlados pelos valores das pools (`*_walkin_remaining`): null → modo véspera; 0 → walk-ins fechados para esse tipo; N → N vagas abertas. O caixa é sempre gravável enquanto o documento do evento existir.

### D9: Sem campo separado de decisão de preparo

**Decisão**: Não há `cooking_decision_meat` / `cooking_decision_vegan`. A capacidade (`meat_capacity`, `vegan_capacity`) serve tanto como teto de reservas quanto como referência de preparo para compras.

**Justificativa**: Subir a capacidade tem sempre intenção explícita de permitir mais reservas *e* sinalizar mais preparo — os dois efeitos são inseparáveis na prática do JASSG. Um campo separado criaria ambiguidade sobre qual número seguir e adicionaria uma tela de edição extra sem valor claro.

**Alternativa descartada**: `cooking_decision` como campo nullable editável pela cozinha — descartado por causar confusão entre coordenadores sobre qual número representa o planejamento real.

### D10: Simplificações do modelo de Reserva

**Decisão**: `contact` é `string` (vazia quando sem contato, nunca null). `checked_in: bool` removido — `checked_in_at: timestamp | null` é suficiente (null = não fez check-in). `product_items: ProductItem[]` adicionado para registrar bebidas e sobremesas vendidas na reserva.

**Justificativa**: Null em contact só adiciona um caso especial sem semântica distinta de string vazia. O boolean `checked_in` é sempre derivável de `checked_in_at`. `product_items` preenche a lacuna do modelo: sem esse array, o sistema sabia que um produto foi vendido (via `sold`) mas não sabia em qual reserva nem a que preço.

### D11: Produto com `remaining` único em vez de capacity + sold + available

**Decisão**: O Produto tem um único campo `remaining: int` onde -1 = ilimitado, 0 = esgotado/fechado, N = unidades restantes. Os campos `capacity`, `sold` e `available` foram removidos.

**Justificativa**: `sold` é derivável somando `product_item.quantity` em todas as reservas do evento — o total vendido vive na listagem de reservas, não precisa de contador separado. `available` era redundante com `remaining == 0`. `capacity` deixa de existir como campo fixo; a cozinha gerencia estoque ajustando `remaining` diretamente.

### D12: Controle de acesso — todos os membros editam tudo nos últimos 3 eventos

**Decisão**: Qualquer membro autenticado do Almoço Fraterno pode criar, editar e cancelar qualquer registro (reservas, pagamentos, itens, produtos) nos 3 eventos mais recentes. Eventos mais antigos são somente leitura.

**Justificativa**: O sistema é usado exclusivamente por voluntários com nível de confiança estabelecido — o modelo de acesso espelha o Google Sheets atual, onde todos editam a planilha livremente. Restrições por criador ou papel adicionam complexidade sem benefício real para esse grupo. O limite de 3 eventos evita edições acidentais em histórico mais antigo.

**Implicação**: A API verifica apenas (1) autenticação válida e (2) que o evento alvo está entre os 3 mais recentes, ordenados por `date` do evento (não por `created_at`). Nenhuma verificação de `created_by_uid` é necessária.

### D13: Preços por evento, copiados do anterior

**Decisão**: Cada Evento armazena `preco_presencial`, `preco_takeout_completa` e `preco_takeout_so_pote`. Ao criar um novo evento, a API copia os preços do evento mais recente. Se não houver evento anterior, o coordenador informa manualmente.

**Justificativa**: Preços por evento garantem que o A pagar histórico permaneça correto mesmo se os preços mudarem. Copiar do anterior elimina o atrito de reconfigurar a cada mês (o caso comum é preços idênticos).

### D14: Travamento pós-atendimento no Atendimento Fraterno

**Decisão**: `actualVolunteerPessoaId` é opcional ao marcar `realizado`, mas DEVE referenciar uma `Pessoa` com `roles.atendimento = "atendente"` quando informado (AD-041 — o papel vive em `pessoas/{id}.roles`, não em `users/{uid}`). Ao definir `actualVolunteerPessoaId`, o registro é travado: somente essa Pessoa pode editar ou cancelar. Sem `actualVolunteerPessoaId`, qualquer voluntário pode editar o registro mesmo após `realizado`. Prescrições de passe e encaminhamentos mensais só ficam disponíveis em registros com `actualVolunteerPessoaId` definido.

**Justificativa**: Nem todo atendimento é conduzido por um atendente credenciado — walk-ins e sessões informais podem ser registrados por qualquer voluntário. Quando um atendente conduz a sessão, o travamento protege a integridade do registro clínico. O campo opcional preserva a flexibilidade sem impor burocracia nos casos simples.

**Alternativa descartada**: Bloquear edição de agendamentos passados para todos — descartado porque o atendente pode precisar corrigir dados após registrar o desfecho (ex.: nome digitado errado, telefone incorreto).

**Refinamento da janela (decisão da dona, 2026-07-09)**: a decisão original não especificava quando exatamente o travamento entra em vigor — só que era "pós-atendimento". Interpretação fixada: o registro permanece editável durante todo o dia `date` e todo o dia seguinte (`date + 1`); trava às 00:00 (fuso `America/Toronto`) do dia `date + 2`, garantindo pelo menos 24h de janela após qualquer momento da sessão. Agendamentos emergenciais (`isEmergency = true`) são a exceção: travam imediatamente ao definir `actualVolunteerPessoaId`, sem janela — o atendimento já nasce `realizado`. Ver `BR-AF-AGD-013`.

**Rename de campos + sujeito (decisão da dona, 2026-08-16 — grounding pass de `specs/af-agendamentos-atendente`)**: os dois campos de voluntário, antes sufixados para referenciar `users/{uid}` diretamente, passaram a `plannedVolunteerPessoaId`/`actualVolunteerPessoaId` (referenciando `Pessoa`) quando AD-041 moveu os papéis de `users/{uid}.roles` para `pessoas/{id}.roles`. O nome do voluntário deixou de ser candidato a snapshot: é join vivo com `pessoas/{id}`, mesmo padrão de `name`/`contact` do atendido desde a P7 — não há quatro campos (dois de referência + dois de nome denormalizado) como o texto acima de D14 chegou a cogitar, só os dois `*PessoaId` persistidos.

**Limitação conhecida**: se a Pessoa identificada em `actualVolunteerPessoaId` tiver seu `roles.atendimento` revogado posteriormente, o registro permanece travado para ela sem mecanismo de override admin — e continua exibindo o nome corretamente (join vivo com `pessoas/{id}`, que sobrevive à revogação do papel). Aceito conscientemente — correções com mais de uma semana de atraso são extremamente raras na prática do JASSG.

---

### D15: Lista de check-in unificada — agendamentos + passes + avulsos

**Decisão**: A visão de check-in da sessão combina em uma única lista: `Agendamento` com status ∈ {agendado, confirmado, walk-in} para a data do dia, mais `PrescricaoPasse` com status `ativo` dentro da janela de 28 dias, mais `PasseSessao` avulsos do dia (ver fórmula completa em "Lista de check-in da sessão"). Botões "Nova pessoa para passe" e "Walk-in AF" permitem adicionar pessoas não listadas.

**Justificativa**: Frequentemente uma pessoa com `Agendamento` não menciona isso na recepção e declara apenas que veio para o passe. A lista unificada resolve no primeiro contato visual. PasseSessao avulsos do dia aparecem para evitar duplicação quando alguém já foi registrado para passe mas ainda não tem agendamento.

**Implicação**: Prescrições com mais de 28 dias sem comparecimento ficam ocultas da lista (ver D25), mas permanecem com `status = ativo` para histórico.

> **Refinamento (af-passes-prescricoes, 2026-08-19):** a lista de check-in ganhou dois ajustes no harden, além do modelo de entidade divergir do esboço original (ver nota após o bloco `PasseSessao` acima, seção "Entidades"): (a) a fonte de `Agendamento` inclui o dia inteiro **sem filtro de status** (os três status aqui citados dizem quem é *esperado*, não o que a Recepção mostra — filtrar apagaria o emergencial, o desfazer de "não compareceu" e o atalho de remarcação); (b) uma série que conclui **na própria data** listada permanece visível em estado terminal (sem a ação "Recebeu passe", com a de desfazer) até o fim do dia — sem isso, o único caminho de desfazer desapareceria junto com a entrada. Detalhe em `BR-AF-PSS-001`.

---

### D16: Slots fixos com capacidade máxima de 2 por slot

**Decisão**: Os atendimentos da quarta-feira são distribuídos em 4 slots fixos (`18:10`, `18:35`, `19:00`, `19:30`). O recomendado é no máximo 2 agendamentos com status ≠ `cancelado` no mesmo `(date, slot)` — a UI avisa antes de salvar e pede confirmação; a API aceita.

**Justificativa**: O controle de slot é para evitar que todos cheguem ao mesmo tempo — a equipe não é rígida com pontualidade, mas quer distribuição mínima. Walk-ins e emergenciais ficam fora do controle de slot (campo `slot = null`).

**Revisado (2026-10-06, AD-072)**: o limite de 2 por `(date, slot)` deixou de ser rejeitado pela API. A UI de agendamentos avisa antes de salvar (confirmação em dois passos) e a API aceita; o importador aceita sem aviso. Sem teto; o número 2 é fixo.

---

### D17: PrescricaoPasse — contador simples com janela de visibilidade

**Decisão**: Uma `PrescricaoPasse` não carrega datas específicas de retorno. `passesRecebidos` é incrementado via `PasseSessao` a cada sessão que a pessoa comparecer. Prescrições com mais de 28 dias sem comparecimento ficam ocultas da lista de check-in (ver D25).

**Justificativa**: A recorrência de passes segue o ritmo real de comparecimento — a pessoa pode faltar uma semana e continuar a série depois. Agendar datas fixas criaria registros de "falta" que precisariam ser gerenciados. O modelo de contador com `ultimoPasseEm` é suficiente para check-in, relatório anual e controle de visibilidade.

**Alternativa descartada**: Gerar automaticamente um `Agendamento` de retorno por semana para cada passe prescrito — descartado por criar dezenas de registros por prescrição e exigir lógica de geração/limpeza sem benefício prático.

> **Refinamento (af-passes-prescricoes, 2026-08-19):** `ultimoPasseEm` é a data de sessão do último passe, não um timestamp do instante — ver nota após o bloco `PasseSessao` acima ("Entidades") para os cinco pontos de divergência do modelo implementado.

---

### D18: ServicoMensal como entidade independente com capacidade transacional

**Decisão**: Irradiação e Atendimento Espiritual à Distância são modelados como `ServicoMensal` (tipo + período), com inscrições em `InscricaoServicoMensal`. A API controla `vagasRestantes` dentro de uma transação Firestore ao criar/cancelar inscrições (mesmo padrão de `meat_remaining` no Almoço).

**Justificativa**: Os serviços mensais têm vagas limitadas e o atendente precisa saber a disponibilidade na hora, na frente do atendido. Race condition entre dois atendentes inscrevendo simultaneamente a última vaga é um risco real — a transação Firestore elimina isso.

**Implicação**: `vagasRestantes` é um contador denormalizado no documento `ServicoMensal`, análogo a `meat_remaining` no Almoço. Reduzir a capacidade abaixo do total de inscritos é rejeitado pela API.

Comportamento de capacidade por tipo:
- `irradiacao`: soft cap — inscrições são aceitas mesmo com `vagasRestantes = 0`, sem limite superior definido; o contador vai negativo indefinidamente e é sinalizado visualmente no picker (overbooking)
- `AED`: hard cap — a API rejeita inscrição quando `vagasRestantes = 0`

---

### D7: Listeners em tempo real do Firestore para sinal cozinha ↔ caixa

**Decisão**: Os campos de pool da cozinha (`tradicional_walkin_remaining`, `simples_walkin_remaining`, `vegan_walkin_remaining`) e a visão de pratos restantes são alimentados por listeners em tempo real do Firestore no SPA, não por polling.

**Justificativa**: A cozinha atualiza um toggle no celular; a tela do caixa deve refletir isso instantaneamente sem atualização manual. O `onSnapshot` do Firestore é a solução natural e já fazia parte da justificativa de D1.

### D19: Modelo de acesso baseado em `roles` por módulo

**Decisão**: Cada usuário possui um documento `users/{uid}` no Firestore com a seguinte estrutura relevante para acesso:

```
users/{uid}
├── displayName: string
├── email: string
├── photoURL: string
├── role: "trabalhador" | "delegador" | "admin"
├── roles: {
│     almoco?: "membro"
│     atendimento?: "membro" | "atendente"
│   }
├── lastLoginAt: timestamp
└── createdAt: timestamp
```

Regras derivadas:
- `roles` vazio + `role = "trabalhador"` → tela de espera (equivalente a "desativado")
- Atribuir uma chave em `roles` = aprovar para aquele módulo
- Remover todas as chaves = revogar acesso (sem campo `disabled` separado)
- `role = "admin"` é ortogonal a `roles` — admin sem módulos vê apenas o painel admin
- `role = "delegador"` permite atribuir/revogar módulos para outros usuários, restrito aos módulos que o próprio delegador possui em `roles`
- `roles.atendimento = "atendente"` habilita: ser selecionado como `actualVolunteerPessoaId`/`plannedVolunteerPessoaId` em agendamentos (referência a `Pessoa`, AD-041), ajustar capacidade e cancelar inscrições de `ServicoMensal`, e prescrever passes (a partir de registros onde o próprio é o `actualVolunteer`)

**Bootstrap**: O primeiro usuário a completar o OAuth recebe `role = "admin"` automaticamente. A API verifica, em transação Firestore, se a coleção `users` está vazia antes de criar o documento. Qualquer usuário subsequente inicia com `roles = {}`, `role = "trabalhador"`.

**Alternativas descartadas**: `role: enum` global unificado substituindo também o mapa `roles` — descartado por não suportar papéis distintos por módulo. Array de strings (ex.: `["almoco", "atendimento:atendente"]`) — descartado por dificultar queries parciais no Firestore comparado a campos nomeados.

---

### D20: Auto-refresh da tela de espera via `onSnapshot` no documento do usuário

**Decisão**: O SPA mantém um listener `onSnapshot` em `users/{uid}` paralelamente ao listener de auth do Firebase. Quando `roles` muda (admin aprova), o SPA reage imediatamente e navega para o nav hub sem refresh manual.

**Justificativa**: O listener Firestore já faz parte da infraestrutura (ver D7). Escutar o próprio documento do usuário é custo marginal — mesma conexão WebSocket, documento de ~200 bytes. A alternativa (polling) desperdiçaria leituras do Firestore e degradaria a experiência.

**Implicação**: O botão "atualizar sessão" na tela de espera permanece como fallback para abas em background ou falhas de listener. O `onSnapshot` é o caminho feliz.

---

### D21: ServicoMensal — criação otimista por demanda

**Decisão**: Meses de `ServicoMensal` são criados automaticamente pelo backend na primeira inscrição. O frontend trata meses reais e virtuais de forma idêntica no picker.

**Janela retornada pela API, UNIFICADA para os dois tipos** (`GET /atendimento/servicos-mensais`, sem parâmetro `tipo` — divergência do esboço original abaixo):
1. Todos os meses reais com `mês atual ≤ periodo ≤` teto da janela
2. Meses virtuais adicionados até a janela ter pelo menos 3 meses (mês atual + 2)
3. Se **qualquer um** dos dois serviços do último período já tiver ao menos 1 inscrição (`vagasRestantes < capacidade`) → adiciona 1 mês virtual extra, para **todos** os tipos

Capacidade dos meses virtuais = capacidade do mês real mais recente do mesmo tipo (o de **maior período**, não o criado por último — `BR-AF-SVC-006`, Analyst Q7); se nenhum existir: `irradiacao = 3`, `aed = 2`.

> **Sexta divergência do esboço original (harden R2-F5), fora dos blocos de modelo acima:**
> - A janela deixou de ser `GET /servicos-mensais?tipo=...` (uma consulta por tipo) e passou a ser **unificada** — um único `GET /atendimento/servicos-mensais` devolve os dois tipos agrupados por período (`BR-AF-SVC-011`), o que o picker único de encaminhamento e a tela de administração precisam.
> - "Todos os meses reais com `periodo ≥ mês atual`" ganhou o teto `<=`: sem ele, um mês real muito distante no futuro (criado manualmente) entraria sempre na janela, inflando-a sem limite.
> - O mês extra da regra 3 passou a ser decidido **por período** (qualquer um dos dois tipos do último período com inscrição estica a janela para os dois), não por tipo — esticar por tipo produziria uma janela com buraco (um tipo com um período a mais que o outro), que é exatamente o que `BR-AF-SVC-008`/`011` mandam evitar.
> - Mesmo conserto de caixa do bloco de modelo: `AED` → `aed`.

**Criação automática**: ao receber inscrição para `periodo` inexistente, o backend cria o `ServicoMensal` (capacidade copiada do mês anterior ou padrão) e processa a inscrição em uma única transação Firestore.

**Picker unificado**: a tela de inscrição agrupa os dois tipos por período em uma única lista, permitindo ao atendente comparar disponibilidade lado a lado. Irradiação em overbooking exibe `[+]` ativo com indicador visual; AED com `vagasRestantes = 0` exibe "LOTADO" sem botão.

**Justificativa**: O encaminhamento ocorre durante o atendimento com a pessoa na frente — qualquer etapa de pré-criação de mês quebraria o fluxo. A janela de 3 meses garante opções para atendidos com disponibilidade limitada. A capacidade pode ser ajustada após a criação automática por qualquer atendente.

---

### D22: Localização — CAD, ISO-8601, pt-BR

**Decisão**: O sistema é localizado para uso no Canadá com interface em português.

- **Moeda**: dólar canadense (CAD); valores formatados com ponto decimal: `$25.00`, `$3.50`
- **Datas**: ISO-8601: `YYYY-MM-DD`
- **Horas**: formato 24h: `HH:MM`
- **Dias da semana e nomes de mês**: em português (`segunda-feira`, `janeiro`, etc.)

---

---

### D23: Pools de walk-in por tipo na cozinha

**Decisão:** O Evento ganha `tradicional_walkin_remaining: int | null` e `simples_walkin_remaining: int | null`. A cozinha seta esses campos no dia do evento para alocar pools separadas por tipo. Antes de serem setados (null), a view mostra totais combinados de carne.

**Justificativa:** Na véspera, tradicional e simples andam no mesmo "balde" de ingredientes. No dia, a cozinha aloca quantidades separadas por tipo. `meat_remaining` continua sendo o contador de controle de reservas (trad+simples combinados). As novas pools são a autoridade da cozinha para quantos walk-ins por tipo ainda cabem.

---

### D24: PasseSessao — registro individual de passe

**Decisão:** Nova entidade `PasseSessao` registra cada passe dado (avulso ou prescrito). `PrescricaoPasse.passesRecebidos` é um contador incrementado por PasseSessao, não incrementado diretamente. `ultimoPasseEm` é atualizado na mesma transação.

**Justificativa:** Sem PasseSessao, o sistema sabia que uma pessoa recebeu N passes mas não sabia quando, nem conseguia registrar passes avulsos, nem suportar conversão de avulso para início de prescrição. O relatório anual de passes totais é derivável como `COUNT(PasseSessao)` por ano.

> **Refinamento (af-passes-prescricoes, 2026-08-19):** o modelo implementado (`name`/`contact` derivados por join, não persistidos; autoria por `pessoaId`) diverge do esboço original — ver nota após o bloco `PasseSessao` na seção "Entidades", acima.

---

### D25: PrescricaoPasse — ocultamento após 4 semanas sem comparecer

**Decisão:** Uma PrescricaoPasse ativa só aparece na lista de check-in se `ultimoPasseEm ≥ hoje − 28 dias` (ou, se nunca recebeu passe, `createdAt ≥ hoje − 28 dias`). Prescrições mais antigas continuam com `status = ativo` mas ficam ocultas da lista.

**Justificativa:** Sem esse filtro, prescrições de pessoas que pararam de comparecer acumulam na lista indefinidamente. O status não é alterado automaticamente para não perder o histórico — apenas a visibilidade na lista muda.

> **Refinamento (af-passes-prescricoes, 2026-08-19):** uma série que conclui **na própria data** da lista continua visível em estado terminal até o fim do dia, mesmo já estando fora da janela de 28 dias por definição de estar concluída hoje — sem essa exceção, o único caminho de desfazer (ver D38) desapareceria junto com a entrada no instante em que o último passe a completa. Detalhe em `BR-AF-PSS-001` e na nota após D15.

---

### D26: Passe avulso e conversão para prescrição

**Decisão:** Um `PasseSessao` com `prescricaoId = null` é um passe avulso. Quando um atendente prescreve uma nova série e existe PasseSessao avulsa do mesmo dia para a mesma pessoa, o sistema oferece vincular esse passe à nova prescrição — a conversão requer confirmação explícita (não automática); se confirmada, começa em 1. A nova prescrição conclui automaticamente a prescrição ativa anterior.

**Justificativa:** Na prática, uma pessoa pode tomar passe antes de ser atendida — o atendente decide prescrever depois. Vincular o passe já dado evita subcontagem. A conclusão automática da prescrição anterior garante que não existam duas prescrições ativas para a mesma pessoa.

> **Refinamento (af-passes-prescricoes, harden, 2026-08-19):** "avulso" deixou de significar "veio pela porta de passe avulso" e passou a significar "a pessoa não tinha NENHUMA série `ativo` no momento do registro" — sempre que o registro não nomeia uma série explicitamente (nem `pessoaId` nem `appointmentId` bastam para nomear uma), o sistema busca a série `ativo` da pessoa (mesmo oculta pela janela de 28 dias, D25) e vincula a ela antes de nascer avulso. Sem isso, a janela de 28 dias viraria cancelamento silencioso da série. Detalhe em `BR-AF-PSS-010`/`019`.

---

### D27: Campo `contact` — heurística de formato e link

> **Atualizado por `contato-whatsapp-pessoa` (D1/D2, 2026-09).** O campo foi renomeado de `phone` para `contact` (persistência, wire, e toda a propagação por join), e a tabela de roteamento abaixo substitui a redação original — ver `BR-AF-AGD-020` para o texto canônico. Registro histórico preservado: a decisão original tratava `@` como Instagram; a decisão da dona em 2026-09-16 reatribuiu `@` para WhatsApp por username, e Instagram passou a exigir o marcador explícito `ig:`.

**Decisão:** O campo `contact` é string livre com heurística aplicada na UI (e espelhada em Go para a chave de busca) para exibir o link correto:
- Só dígitos, ou começa com `+` → **WhatsApp por número** — UI tenta inferir país (Canada `+1` se 10 dígitos, Brasil `+55` se 11 dígitos com DDD); aviso se `+` explícito não for `+1` ou `+55`
- `@<username>` → **WhatsApp por username** (`wa.me/<handle>`) — `@` removido antes de montar o link
- `<username>` pelado, casando a gramática oficial (3–30 chars, minúsculas/dígitos/`.`/`_`, ao menos uma letra, sem espaço) → **WhatsApp por username**
- `ig:<handle>` (case-insensitive) → **Instagram** (`instagram.com/{handle}`)
- Qualquer outra coisa → texto livre, sem link automático

A API não valida formato — aceita qualquer string.

---

### D28: Tela de divisão de reserva — escolha em duas colunas

**Decisão:** A divisão de reserva exibe uma interface de duas colunas com setas no meio. O usuário escolhe explicitamente o que vai para cada lado: `items`, `product_items` e `extra_charge`. O algoritmo automático de transferência de pagamentos (encaixa tudo se couber) permanece como comportamento padrão sugerido, mas o resultado final é determinado pela escolha do usuário.

---

### D29: Walk-ins e agendamentos passados — janela de 15 dias

**Decisão:** Walk-ins de AF (status `walk-in`) e PasseSessao podem ser criados com datas até 15 dias no passado. A API rejeita datas além dessa janela. Qualquer dia da semana é aceito — não há restrição a quartas-feiras.

**Justificativa:** Permite correção de registros de sessões recentes sem abrir o sistema para alterações históricas antigas. A restrição a quartas excluiria casos excepcionais legítimos (atendimentos fora da sessão regular).

---

### D30: Criação de evento com data no passado bloqueada

**Decisão:** A API rejeita criação de Evento de Almoço Fraterno com `date < hoje`. Datas no passado são interpretadas como erro de digitação.

---

### D31: Capacidade editada abaixo do reservado

**Decisão:** UI alerta quando `meat_capacity` ou `vegan_capacity` é editado para um valor que tornaria `remaining` negativo. A API permite a operação; o evento fica no estado esgotado (mesmo comportamento da força pelo caixa).

---

### D32: Delegador — escopo de promoção

**Decisão:** Um delegador pode atribuir a outros usuários qualquer papel que ele mesmo possua, incluindo `roles.atendimento = "atendente"`. Não pode atribuir papéis em módulos que ele próprio não tem acesso. Pode se auto-promover dentro do mesmo módulo.

---

### D33: `reservations_open = false` — caixa pode ignorar

**Decisão:** Quando `reservations_open = false`, a UI exibe aviso mas a API aceita a criação de reservas pela visão do caixa. Padrão consistente com D12 (capacidade esgotada) e D31 (capacidade editada abaixo do reservado).

---

### D34: Autocomplete de nome/telefone

**Decisão:** O backend expõe `GET /contatos/lookup?q=...` que retorna pares `(nome, phone)` encontrados em Agendamento e PasseSessao. Usado para sugerir telefone ao digitar nome (e vice-versa). Sem entidade `Pessoa` dedicada nesta fase.

**Justificativa:** O único benefício imediato de um registro central de pessoa é o autocomplete. Módulos futuros (biblioteca, anuidade) justificarão a entidade completa.

> **Superseded (2026-07-19, spec `specs/catalogo-pessoas`):** esta decisão foi invertida. A mordida `catalogo-pessoas` criou a entidade `Pessoa` (coleção `pessoas`) como registro de identidade comum aos módulos; o autocomplete passou a ser servido pelo catálogo via `GET /pessoas?nome=|contato=` (renomeado de `?telefone=` por `contato-whatsapp-pessoa`/D1), substituindo o lookup agregador descrito acima. O texto da **Decisão** acima fica como registro histórico (não reescrito). Ver BR-AF-AGD-021.

---

### D35: `vegan_walkin_remaining` — mesmo padrão de pools de carne

**Decisão:** Adicionado `vegan_walkin_remaining: int | null` ao Evento, com semântica idêntica a `tradicional_walkin_remaining` e `simples_walkin_remaining`. `vegan_remaining` permanece como contador de reservas gerenciado exclusivamente pela API, sem edição direta pela cozinha.

**Justificativa:** `vegan_remaining` é decrementado transacionalmente a cada reserva vegana. Permitir que a cozinha edite esse mesmo campo criaria inconsistência (editar para 3 com 8 reservas ativas). A pool separada preserva a integridade do contador de reservas e dá à cozinha controle real sobre walk-ins de vegana.

---

### D36: Remoção de `meat_walkins_open` e `vegan_walkins_open`

**Decisão:** Os campos booleanos `meat_walkins_open` e `vegan_walkins_open` foram removidos do modelo Evento. Walk-ins são controlados exclusivamente pelos valores das pools: pool nula → modo véspera; pool = 0 → walk-ins fechados para esse tipo; pool > 0 → walk-ins abertos.

**Justificativa:** Com as pools por tipo (`tradicional_walkin_remaining`, `simples_walkin_remaining`, `vegan_walkin_remaining`), os booleans são redundantes — zerar a pool já fecha os walk-ins. Dois mecanismos para o mesmo controle criam ambiguidade: "meat_walkins_open = true mas pool = 0, aceita ou bloqueia?" Removê-los simplifica o modelo sem perder funcionalidade.

---

### D37: Walk-in pool — UI reclama, API permite ir negativo

**Decisão:** Quando a pool de um tipo de walk-in chega a zero e o caixa registra mais um walk-in daquela categoria, a UI exibe aviso mas a API aceita e decrementa o contador para valor negativo. Mesmo padrão de `meat_remaining` (D12) e capacidade editada abaixo do reservado (D31).

**Justificativa:** A cozinha pode ter permitido mais walk-ins informalmente — o sistema não deve bloquear o registro no caixa. A sinalização visual é suficiente para a equipe tomar decisões conscientes.

---

### D38: PasseSessao — exclusão com confirmação simples

**Decisão:** Qualquer membro autenticado com acesso ao módulo AF pode excluir uma `PasseSessao`, após confirmação simples. A exclusão de uma PasseSessao vinculada a uma `PrescricaoPasse` decrementa `passesRecebidos`, recalcula `ultimoPasseEm` (timestamp do PasseSessao vinculado mais recente anterior, ou null se nenhum) e reverte `status = concluido` para `ativo` se aplicável — tudo em uma única transação.

**Justificativa:** O cenário previsto é erro de input (clique na pessoa errada). Sem exclusão, o erro fica permanente no histórico e distorce o relatório anual. Uma confirmação simples é suficiente — não é necessário restringir por papel, pois a equipe trabalha com alto nível de confiança mútua.

> **Refinamento (af-passes-prescricoes, 2026-08-19):** grafia correta do status é `concluida` (feminino, em todo o pacote — ver nota após o bloco `PasseSessao` na seção "Entidades"). A reversão `concluida → ativo` **cede à precedência de `BR-AF-PSS-007`** (série única `ativo` por pessoa, A8): se a mesma pessoa já tem outra série `ativo` no momento da exclusão, a reversão é **suprimida** — a série excluída permanece `concluida` e a resposta (`200`, não `204`) explica o motivo em `ResultadoExclusaoPasse.motivo`, nunca em silêncio. `ultimoPasseEm` recalculado é a data de sessão do passe restante mais recente (não timestamp — ver a mesma nota).

---

## Riscos / Trade-offs

- **Latência de cold start do Firestore** → Mitigação: manter leituras de documentos superficiais; paginar listas grandes.
- **Cotas do plano gratuito do Firebase** → Mitigação: monitorar leituras do Firestore; fazer cache de respostas GET no Go com TTL curto se as cotas se aproximarem dos limites.
- **Atraso na revisão da tela de consentimento do Google OAuth** → Mitigação: iniciar o projeto Firebase e a configuração do OAuth cedo (antes do fim do primeiro sprint).
- **SEO do SPA** → Trade-off aceito: esta é uma ferramenta para membros, não um site público. SEO não é necessário.
- **Refresh de token em sessões longas** → Mitigação: a store de auth do SvelteKit atualiza o token Firebase ID antes das chamadas à API usando `user.getIdToken(true)` quando o token está a menos de 5 min do vencimento.

## Questões em aberto

### Almoço Fraterno
- Meia-entrada no takeout? **Resolvido: somente presencial.** O campo children em itens takeout DEVE ser 0.
- Controle de acesso por papel? **Resolvido: todos os membros editam tudo nos últimos 3 eventos (ver D12).**
- Preços por evento ou global? **Resolvido: por evento, copiados do anterior (ver D13).**
- Capacidade editada abaixo do reservado? **Resolvido: UI avisa, API permite (ver D31).**
- `reservations_open = false` bloqueia caixa? **Resolvido: UI avisa, API permite (ver D33).**
- Divisão de reserva — `extra_charge` e interface? **Resolvido: tela de escolha em duas colunas (ver D28).**
- Criação de evento com data passada? **Resolvido: bloqueado pela API (ver D30).**
- Pools de walk-in por tipo na cozinha? **Resolvido: `tradicional_walkin_remaining`, `simples_walkin_remaining` e `vegan_walkin_remaining` (ver D23, D35).**
- `vegan_remaining` editável pela cozinha? **Resolvido: pool separada adicionada; `vegan_remaining` permanece somente-API (ver D35).**
- `meat_walkins_open`/`vegan_walkins_open` com pools ativas? **Resolvido: removidos; pools determinam open/closed (ver D36).**
- Pool walk-in enforçada pela API? **Resolvido: UI reclama, API permite ir negativo (ver D37).**

### Atendimento Fraterno
- Travamento pós-atendimento: **Resolvido — somente `actualVolunteer` edita após `realizado` (ver D14).**
- Override admin para registro travado? **Resolvido — fora de escopo; aceito conscientemente (ver D14).**
- Lista de check-in separada de passes e agendamentos? **Resolvido — lista unificada com PasseSessao (ver D15).**
- Slots fixos ou horário livre? **Resolvido — 4 slots fixos, recomendado até 2 por slot (ver D16).**
- Passes com datas de retorno ou contador simples? **Resolvido — contador simples com janela de 28 dias (ver D17, D25).**
- Encaminhamentos mensais no escopo? **Resolvido — sim, com capacidade transacional (ver D18).**
- Passe avulso e conversão para prescrição? **Resolvido — entidade PasseSessao; conversão requer confirmação explícita (ver D24, D26).**
- Walk-ins em datas passadas? **Resolvido — janela de 15 dias, qualquer dia da semana (ver D29).**
- Desfazer passe registrado por engano? **Resolvido — exclusão com confirmação simples; qualquer membro AF pode excluir (ver D38).**
- Matching avulso → prescrição por nome: automático ou confirmado? **Resolvido — confirmação explícita necessária; não automático (ver D26).**
- Limite de overbooking de Irradiação? **Resolvido — sem limite superior; aceita indefinidamente (ver D18).**
- Notas de atendimento (contexto e acompanhamento)? **Adiado — dados sensíveis demais; exigirá medidas de privacidade rigorosas quando trouxermos a escopo.**

### Global
- Delegador pode promover a `atendente`? **Resolvido — sim, a qualquer papel que o próprio possui (ver D32).**
- Formato de telefone? **Resolvido — heurística de inferência de país e tipo de link (ver D27).**
- Registro central de Pessoa? **Resolvido (2026-07-19) — entidade `Pessoa` criada pela mordida `catalogo-pessoas` (fundação + integração com Agendamento do AF); autocomplete servido pelo catálogo. Supersede o "adiado" de D34.**
