# User Personas — JASSG Activity Management

Este documento descreve as nove personas do sistema. Personas são perfis de uso — refletem como e onde as pessoas interagem com o sistema, não necessariamente papéis técnicos distintos no modelo de dados.

---

## Módulo Atendimento Fraterno

### 1. Reservador do Atendimento Fraterno

**Papel técnico:** `roles.atendimento: "voluntario"` (ou `"atendente"`)

**Contexto:**
Voluntário ou coordenador que agenda consultas para pessoas que buscam atendimento fraterno. Pode agir por conta própria ou a pedido do atendido (ex.: família ligando para marcar horário). Opera antes da sessão, geralmente de casa ou durante a semana.

**Dispositivo:** celular (mobile-first) ou computador.

**Principais tarefas:**
- Criar agendamentos para quartas-feiras com slot de horário disponível
- Editar ou cancelar agendamentos existentes
- Registrar agendamentos emergenciais (qualquer data, sem slot)
- Acompanhar a lista de agendamentos futuros

**O que não pode fazer:**
- Prescrever passes ou encaminhar para serviços mensais (requer papel `"atendente"` e `actualVolunteerPessoaId` definido)
- Editar registros travados pós-atendimento de outros atendentes

**Fluxo típico:**
1. Recebe pedido de agendamento
2. Verifica disponibilidade de slots na lista de agendamentos futuros
3. Cria o agendamento com nome, telefone e slot

---

### 2. Recepção do Atendimento Fraterno

**Papel técnico:** `roles.atendimento: "voluntario"` (ou `"atendente"`)

**Contexto:**
Voluntário presente na sessão de quarta-feira que recebe as pessoas na porta e gerencia a lista de check-in em tempo real. Coordena quem está esperando para atendimento e quem veio receber passes.

**Dispositivo:** computador desktop com monitor.

**Principais tarefas:**
- Visualizar e operar a lista de check-in unificada (agendamentos + prescrições de passe + avulsos)
- Registrar walk-ins de AF para pessoas sem agendamento
- Adicionar passes avulsos para pessoas que chegam só para passe
- Confirmar recebimento de passes em prescrições ativas
- Atualizar status de agendamentos (confirmado, no-show, remarcado)

**O que não pode fazer** (sem papel `"atendente"`):
- Cancelar inscrições em serviços mensais
- Ajustar capacidade de ServicoMensal
- Prescrever passes (só com `actualVolunteerPessoaId` definido)

**Fluxo típico:**
1. Abre a lista de check-in da sessão do dia
2. Conforme pessoas chegam, registra walk-ins ou marca presença
3. Para quem veio para passe com prescrição ativa, clica "Recebeu passe"
4. Para quem veio sem estar na lista, adiciona passe avulso ou walk-in

---

### 3. Atendente do Atendimento Fraterno

**Papel técnico:** `roles.atendimento: "atendente"`

**Contexto:**
Voluntário credenciado que conduz as consultas de atendimento fraterno. Tem acesso a funcionalidades que não estão disponíveis para voluntários comuns, pois suas ações têm implicações de acompanhamento (prescrições de passe, encaminhamentos mensais).

**Dispositivo:** celular durante a sessão.

**Principais tarefas:**
- Todas as tarefas do Reservador e da Recepção
- Ser selecionado como `actualVolunteer` ao registrar o desfecho de um atendimento
- Prescrever séries de passes para atendidos
- Encaminhar atendidos para Irradiação ou AED (Atendimento Espiritual à Distância)
- Ajustar capacidade de serviços mensais
- Cancelar inscrições em serviços mensais
- Editar e cancelar registros travados em que é o `actualVolunteer`

**Diferencial:**
Ao marcar um atendimento como `realizado` e se identificar como `actualVolunteer`, o registro fica travado — somente esse atendente poderá editá-lo depois. Isso protege a integridade do histórico clínico.

**Fluxo típico:**
1. Conduz a consulta
2. No sistema, localiza o agendamento e marca como `realizado` com seu próprio UID como `actualVolunteer`
3. Prescreve passes ou encaminha para serviço mensal conforme necessário
4. Para atendido que já recebeu passe avulso no dia, confirma se quer vincular o passe à nova prescrição

---

## Módulo Almoço Fraterno (Feijoada)

### 4. Reservador da Feijoada

**Papel técnico:** `roles.almoco: "voluntario"`

**Contexto:**
Voluntário do centro que faz reservas antecipadas de pratos para si ou para a sua família. Opera no período entre a criação do evento (geralmente início do mês) e o fechamento das reservas (sábado à noite antes da feijoada).

**Dispositivo:** celular (mobile-first) ou computador.

**Principais tarefas:**
- Criar reservas com nome do convidado e itens (tradicional, simples ou vegana; presencial ou takeout)
- Cancelar reservas antes do check-in
- Verificar disponibilidade de capacidade antes de reservar

**O que não pode fazer:**
- Forçar reservas além da capacidade (sem aviso; somente a visão de caixa força)
- Registrar pagamentos (papel da Caixa)
- Gerenciar produtos e sobremesas (papel da Cozinha)

**Fluxo típico:**
1. Recebe link ou acessa o sistema no celular
2. Seleciona o evento do mês
3. Preenche nome, escolhe tipo de prato e modo (presencial ou takeout)
4. Envia a reserva; recebe confirmação visual

---

### 5. Caixa da Feijoada

**Papel técnico:** `roles.almoco: "voluntario"`

**Contexto:**
Voluntário responsável pelo controle financeiro durante o evento. Trabalha em um computador de mesa com monitor amplo, processando pagamentos e checando a chegada dos convidados em uma tabela densa de reservas — o equivalente digital da planilha Google Sheets atual.

**Dispositivo:** computador desktop com monitor.

**Principais tarefas:**
- Visualizar todas as reservas na tabela compacta com filtros e busca por nome
- Registrar check-in de convidados à medida que chegam para comer no salão, ou retiram encomendas de take-out no balcão
- Adicionar itens de prato, bebidas, sobremesas e acréscimos avulsos a reservas
- Registrar pagamentos (dinheiro, Square, e-transfer) com suporte a pagamentos parciais
- Dividir reservas quando um grupo chega em ondas separadas
- Criar reservas sem-reserva (walk-ins que chegam sem reserva prévia), com ou sem pessoa (walk-in anônimo) e já com o pagamento junto
- Remover uma reserva (sempre permitido; a confirmação avisa de check-in e pagamentos)
- Registrar compras de emergência feitas com o dinheiro do fundo (entram na Diferença)
- Forçar reservas mesmo com `reservations_open = false` ou capacidade esgotada
- Registrar fundo de caixa inicial e contagem final de cédulas/moedas canadenses
- Conferir os pagamentos do evento no relatório financeiro impresso (dinheiro no dia; Square e e-transfer na semana) e ver quem ainda deve

**Diferencial:**
A visão do caixa tem permissão explícita para ignorar limites de capacidade e fechamento de reservas — o sistema avisa mas não bloqueia. Isso reflete a realidade de voluntários coordenando informalmente no dia do evento.

**Fluxo típico:**
1. Abre a tabela de reservas do evento no computador
2. Convidado chega (para comer no salão) ou vem retirar encomenda de take-out no balcão → busca pelo nome → marca "Chegou?"
3. Adiciona bebida ou sobremesa se necessário
4. Registra o pagamento pelo método usado
5. Encerra o dia registrando a contagem do fundo de caixa final

---

### 6. Cozinha da Feijoada

**Papel técnico:** `roles.almoco: "voluntario"`

**Contexto:**
Voluntário na cozinha do centro durante o evento. Usa o celular para monitorar quantos pratos restam, controlar walk-ins e gerenciar o estoque de sobremesas. A interface é otimizada para toque com alvos grandes, dado o ambiente de cozinha.

**Dispositivo:** celular (mobile-first, alvos de toque grandes).

**Principais tarefas:**
- Visualizar o painel de pratos por tipo (na véspera: meta de preparo; no dia: "não chegaram" + pools walk-in + "falta servir", em que o infantil conta ½)
- Alocar pools de walk-in por tipo no dia do evento (`tradicional_walkin_remaining`, `simples_walkin_remaining`, `vegan_walkin_remaining`)
- Abrir e fechar walk-ins por tipo zerando ou editando as pools
- Criar e gerenciar produtos (sobremesas do dia com estoque, bebidas ilimitadas)
- Registrar adição de sobremesas a reservas pela visão da cozinha
- Abrir folha de preparo de takeout para impressão (lista de pedidos marmita)

**Relacionamento com o Caixa:**
As pools de walk-in editadas pela cozinha no celular aparecem em tempo real na tela do caixa no desktop via Firestore listener — sem necessidade de comunicação verbal. Quando a cozinha zera uma pool, o caixa vê imediatamente que walk-ins daquele tipo estão fechados.

**Fluxo típico (véspera):**
1. Abre painel da cozinha
2. Confere totais de reservas presenciais por tipo como referência de preparo

**Fluxo típico (dia do evento):**
1. Abre painel → define pools de walk-in por tipo
2. Cria sobremesas do dia com quantidade disponível
3. Atualiza pools conforme o serviço avança (reduz ou zera para fechar walk-ins)
4. Registra adição de sobremesas às reservas dos convidados

---

## Módulo Membros Anuais

### 7. Voluntário do módulo Membros

**Papel técnico:** `roles.membros: "voluntario"`

**Contexto:**
Voluntário que mantém o registro de associados oficiais da nonprofit em dia. Cadastra membros novos assistido pelo catálogo de pessoas e registra o fato de renovações anuais. Opera fora de eventos específicos — tarefa administrativa contínua, geralmente pelo celular.

**Dispositivo:** celular (mobile-first) ou computador.

**Principais tarefas:**
- Listar membros e localizar por nome; ver status (em dia/pendente) e preferências
- Cadastrar membro novo vinculando a uma `Pessoa` existente ou criando uma nova no ato
- Registrar renovação (ano coberto + data do fato) — inclusive retroativa ou antecipada

**O que não pode fazer:**
- Ver telefone e endereço de nenhum membro, nem dos que ele próprio cadastrou (BR-MBR-007)
- Editar (endereço, preferências) ou excluir registros (BR-MBR-008)

**Fluxo típico:**
1. Recebe o pagamento da anuidade fora do sistema
2. Abre o módulo Membros, localiza o associado pelo nome
3. Registra a renovação do ano corrente

---

### 8. Secretário do módulo Membros

**Papel técnico:** `roles.membros: "secretario"`

**Contexto:**
Responsável pelo registro oficial completo da associação — acesso irrestrito aos dados de contato dos membros, correção de cadastros e desligamentos por erro de entrada. Geralmente a secretaria formal da nonprofit.

**Dispositivo:** celular (mobile-first) ou computador.

**Principais tarefas:**
- Todas as tarefas do Voluntário do módulo
- Ver telefone e endereço de qualquer membro
- Editar endereço e preferência de uso de imagem
- Excluir registro de membro (com confirmação) para corrigir cadastro errado — a `Pessoa` vinculada permanece no catálogo

**Fluxo típico:**
1. Recebe correção de endereço ou pedido de correção de cadastro
2. Abre o detalhe do membro, edita o campo necessário
3. Se o cadastro estiver duplicado ou errado desde a origem, exclui e orienta recriar

---

---

## Geral

### 9. Administrador / Delegador

**Papel técnico:** `roles.gestao: "admin"` (controle total) ou `roles.gestao: "delegador"` (escopo restrito) — é um módulo dentro do mapa `roles` como qualquer outro, não um campo separado.

**Contexto:**
Responsável pela gestão de acesso ao sistema. Geralmente um coordenador de liderança do JASSG. O **Admin** tem controle total sobre usuários; o **Delegador** tem escopo restrito aos módulos que ele mesmo possui. O acesso ao painel admin é a entrada `roles.gestao` (com valor `"admin"` ou `"delegador"`), e pode ser combinada com papéis operacionais em outros módulos (ex.: Admin que também é Caixa da Feijoada via `roles.almoco`).

**Dispositivo:** celular (mobile-first) ou computador.

**Principais tarefas do Admin (`roles.gestao = "admin"`):**
- Visualizar todos os usuários registrados com busca e filtro por pendentes
- Atribuir e revogar módulos e papéis (`roles.almoco`, `roles.atendimento: "voluntario"` ou `"atendente"`, e `roles.gestao`)
- Promover outros usuários a Admin ou Delegador
- Se auto-rebaixar (desde que não seja o último Admin ativo)
- Atribuir módulos a si mesmo sem depender de outro Admin

**Principais tarefas do Delegador (`roles.gestao = "delegador"`):**
- Atribuir e revogar módulos a outros usuários, restrito aos módulos que o próprio Delegador possui em `roles` — **exceto** `roles.gestao` (só Admin pode mexer)
- Pode promover ao papel `"atendente"` se ele mesmo for `"atendente"`
- Não pode alterar `roles.gestao` de nenhum usuário (somente Admin pode)

**Restrições importantes:**
- O último Admin não pode se auto-rebaixar (API rejeita com HTTP 409)
- Delegador não pode atribuir módulos que ele próprio não tem (API rejeita com HTTP 403)
- Novos usuários iniciam sem módulos (`roles = {}`) e ficam na tela de espera até aprovação. O conceito de "trabalhador" foi removido na unificação de papéis (spec `unificacao-controle-acesso`, 2026-05-27)

**Bootstrap:**
O primeiro usuário a completar o Google OAuth recebe `roles.gestao = "admin"` automaticamente, sem configuração manual. Todos os usuários seguintes iniciam na tela de espera.

**Fluxo típico:**
1. Novo voluntário entra no sistema e fica na tela de espera
2. Admin (ou Delegador com escopo) abre o painel admin, filtra "Aguardando aprovação"
3. Atribui o módulo e papel adequado ao voluntário
4. O SPA do voluntário detecta a mudança via Firestore listener e navega automaticamente para o sistema sem reload

---

## Resumo comparativo

| Persona | Módulo | Papel técnico | Dispositivo principal | Momento de uso |
|---|---|---|---|---|
| Reservador AF | Atendimento | `voluntario` ou `atendente` | Celular / PC | Semana toda |
| Recepção AF | Atendimento | `voluntario` ou `atendente` | Desktop | Durante a sessão (quarta) |
| Atendente AF | Atendimento | `atendente` | Celular | Durante a sessão (quarta) |
| Reservador da Feijoada | Almoço | `voluntario` | Celular | Pré-evento (semana anterior) |
| Caixa da Feijoada | Almoço | `voluntario` | Desktop | Dia do evento |
| Cozinha da Feijoada | Almoço | `voluntario` | Celular | Véspera e dia do evento |
| Voluntário de Membros | Membros | `roles.membros: "voluntario"` | Celular / PC | Conforme demanda |
| Secretário de Membros | Membros | `roles.membros: "secretario"` | Celular / PC | Conforme demanda |
| Administrador / Delegador | Gestão | `roles.gestao: "admin"` / `"delegador"` | Desktop / Celular | Conforme demanda |

> **Nota de acesso:** Reservador, Recepção e Atendente do AF tecnicamente possuem o mesmo campo `roles.atendimento` — a distinção entre as duas primeiras personas é de contexto e hábito de uso, não de controle de acesso. O Atendente se diferencia tecnicamente pelo valor `"atendente"` no campo, que desbloqueia prescrições, encaminhamentos e travamento de registros.
>
> O mesmo vale para o Almoço: Reservador, Caixa e Cozinha partilham `roles.almoco: "voluntario"` — cada um acessa a visão que faz sentido para seu papel no evento.
>
> Membros tem dois níveis dentro do mesmo módulo (primeiro caso de visibilidade por campo/papel do sistema): `voluntario` cadastra e renova mas não vê telefone/endereço; `secretario` vê e edita tudo. Diferente de Admin/Delegador, não é uma hierarquia de escopo de atribuição — é visibilidade de campo aplicada na resposta da API (BR-MBR-009).
>
> Admin e Delegador são níveis dentro de `roles.gestao` — outro módulo no mapa `roles`, como `almoco` ou `atendimento`. Um usuário com apenas `roles.gestao = "admin"` vê só o painel admin; combinando com `roles.almoco` vira também operador do Almoço. Modelo unificado em 2026-05-27 (spec `unificacao-controle-acesso`).
