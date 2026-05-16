# Analyst: Cozinha — visão de preparo, pools de walk-in e realtime

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
> Mordida #4 do ROADMAP (`cozinha-walkin`), **fatiada**. Esta mordida entrega a *tela da cozinha*
> (display véspera/dia), o backend das pools de walk-in (campos + edição) e o realtime do doc do
> evento. **Registro de walk-in com decremento** e **CRUD de sobremesas** ficam para mordidas
> brownfield seguintes (decisão do user, 2026-06-09).

## Objetivo

**Escopo:** Large

A cozinha é a última persona do módulo Almoço sem tela própria. Hoje a cozinha (`roles.almoco = "membro"`,
persona = contexto celular durante o evento) não tem onde ver quantos pratos preparar nem controlar
as vagas de walk-in — depende de comunicação verbal com o caixa. Esta mordida dá à cozinha um painel
mobile-first que:

1. Na **véspera**, mostra os totais reservados por tipo × categoria e o total geral por tipo —
   toda a produção, dine-in e takeout juntos.
2. No **dia**, mostra quem ainda não chegou (por tipo) e as vagas de walk-in editáveis.
3. Sincroniza as pools de walk-in em tempo real com a tela do caixa (desktop), eliminando a
   coordenação verbal (BR-ALM-CXA-001).

Atende a persona **Cozinha** (`docs/journeys-cozinha-feijoada.yaml`, J01–J05, J11, J13).

## Escopo

**Incluído:**

- **Backend — pools no `Evento`:** três campos `int | null` no struct `Evento` (BR-ALM-EVT-015):
  `tradicionalWalkinRemaining`, `simplesWalkinRemaining`, `veganWalkinRemaining`. Hoje ausentes.
  Na criação do evento nascem `null` (modo véspera).
- **Backend — edição das pools pela cozinha:** caminho de escrita para a cozinha setar/editar os três
  campos de forma independente (BR-ALM-EVT-017). Inclui a transição véspera→dia ("abrir o dia" =
  setar os três a partir de `null`).
- **Frontend — nova rota `/almoco/cozinha`** (mobile-first, alvos de toque grandes), espelhando a
  separação que `/almoco/caixa` tem da lista do Reservador. Acessível a qualquer `roles.almoco`.
- **Frontend — display de dois modos** derivado do estado das pools (BR-ALM-CXA-003):
  - **Véspera** (`tradicionalWalkinRemaining IS NULL`): totais por tipo × categoria + total geral
    por tipo, contando **todas** as reservas (dine-in e takeout).
  - **Dia** (pools alocadas): "não chegaram" por tipo + vagas walk-in editáveis por tipo — é aqui
    que acontece a separação dine-in/takeout.
- **Frontend/Firestore — realtime do doc do evento:** listener `onSnapshot` no doc
  `eventos/{id}` (pools + contadores `remaining`), mais reuso do listener de `eventos/{id}/reservas`
  já existente (para "não chegaram"). Nova regra de read em `firestore.rules` para `eventos/{id}`
  (write permanece negada). A tela do caixa passa a ler as pools desse mesmo doc em tempo real
  (fecha o lado cozinha-escreve-pool → caixa-lê-pool).

**Excluído (não-objetivos):**

- **Registro de walk-in dine-in com decremento de pool** (BR-ALM-EVT-018/019). Mordida própria
  (brownfield no fluxo de caixa). Nesta mordida as pools só são editadas **diretamente** pela cozinha;
  não há caminho que as decremente automaticamente.
- **CRUD de sobremesas/produtos pela cozinha** (J06–J10, BR-ALM-PRD-002/009/010) — mordida seguinte.
- **Realtime de produtos** (`remaining` de produto, parte do BR-ALM-CXA-002) — entra com a mordida de
  sobremesas, que é quem precisa dele.
- **Adicionar sobremesa a reserva pela cozinha** (J08) — depende do CRUD de sobremesas; mordida seguinte.
- **Folha de preparo de takeout** (J12) — é a mordida #6 do ROADMAP.
- **Edição direta de `veganRemaining`** pela cozinha — **permitida** pela BR-ALM-EVT-020 (revisada
  2026-06-10; a proibição anterior era erro de spec), mas sem superfície nesta mordida: o caminho de
  escrita cobre só os três walk-in pools e o display do dia não exibe os contadores `remaining`.
  Mordida futura, se a operação pedir.

## Comportamento

Declarativo.

**Seleção de evento e carga**

- Quando a cozinha abre `/almoco/cozinha`, o sistema deve operar sobre o evento `date >= hoje`
  (America/Toronto) mais próximo — mesma regra que a tela do caixa usa. Não havendo evento futuro ou
  de hoje, deve exibir "Nenhum evento próximo encontrado".
- Quando o painel está aberto, o sistema deve refletir em tempo real mudanças nas pools e nos
  contadores `remaining` do evento, e mudanças de check-in das reservas, sem reload.

**Modo véspera** (`tradicionalWalkinRemaining IS NULL`)

- Quando as pools estão em `null`, o sistema deve exibir os totais de **todas** as reservas do evento,
  sem separar dine-in de takeout (BR-ALM-CXA-003, revisada 2026-06-10): a contagem
  `Σ quantidade × peso(categoria)` para cada combinação tipo × categoria (ex.: 3 vegana·adulto,
  4 vegana·takeout-completo, 20 tradicional·adulto) e o total geral por tipo somando todas as
  categorias (ex.: vegana 7, tradicional 20). `peso(categoria)` é o mesmo da capacidade
  (BR-ALM-EVT-009): `infantil → 0.5`, demais `→ 1.0` — contagens com infantil podem ser
  fracionárias. `meat_remaining` agrega `tradicional`+`simples`; vegana é contador próprio — mas o
  **display é por tipo de prato** (tradicional, simples, vegana separados).
- Quando a cozinha está pronta para iniciar o serviço ("abrir o dia"), o sistema deve permitir setar as
  três pools (≥ 0) numa ação; ao persistir, o painel deve transicionar para o modo dia e o caixa deve
  ver as pools imediatamente.

**Modo dia** (pools alocadas, `tradicionalWalkinRemaining != NULL`)

- Quando as pools estão alocadas, o sistema deve exibir, por tipo: a contagem de **"não chegaram"** =
  reservas com pelo menos um item dine-in e `checkedInAt = null` (BR-ALM-CXA-003). Reserva
  somente-takeout não conta (BR-ALM-CXA-004).
- Quando as pools estão alocadas, o sistema deve exibir, por tipo, as **vagas walk-in** como valor
  editável diretamente pela cozinha (BR-ALM-EVT-017).
- Quando a cozinha edita a pool de um tipo, o sistema deve persistir só aquele tipo, sem afetar os
  outros (BR-ALM-EVT-017), e o caixa deve ver a mudança em tempo real (BR-ALM-CXA-002).
- Quando a cozinha seta uma pool em `0`, o sistema deve exibir indicador de **fechado** para aquele
  tipo (BR-ALM-EVT-016); os demais tipos permanecem como estão.

**Realtime cozinha ↔ caixa**

- Quando a cozinha altera uma pool no celular, a alteração deve aparecer na tabela do caixa no desktop
  sem reload (BR-ALM-CXA-001/002), via `onSnapshot` no doc do evento.
- Quando o listener falha (ex.: `permission-denied`), o sistema deve exibir erro com opção de recarregar
  e **não** deve forçar `signOut` (o doc de sessão é `users/{uid}`, autoridade à parte — espelha
  `realtime/reservas.ts`).

## Regras e restrições

- Toda escrita de pool passa pelo backend (Admin SDK); o cliente nunca escreve no Firestore
  diretamente (invariante do projeto).
- Permissão: `requireAlmoco` (qualquer `roles.almoco` presente) — a cozinha é `membro` e já está
  autorizada; sem subdivisão de papel (BR-ACL-005). Validar `actorUID` via middleware antes de I/O.
- Mutação de pool + audit no **mesmo** batch/transaction (AD-002).
- O caminho de escrita desta mordida cobre **apenas os três walk-in pools**. A edição direta de
  `veganRemaining` pela cozinha é permitida pela BR-ALM-EVT-020 (revisada 2026-06-10 — a proibição
  anterior era erro de spec), mas fica fora do escopo aqui por não ter superfície de UI.
- Edição de pool aceita inteiro `≥ 0` nesta mordida. Valores negativos só seriam alcançáveis pelo
  decremento de registro de walk-in (BR-ALM-EVT-019), que está **fora de escopo** — o display deve, no
  entanto, já tolerar e sinalizar pool negativa (preparo para a mordida de registro), mas o caminho de
  escrita da cozinha não produz negativos.
- O modo (véspera/dia) é **derivado**, não persistido: gate canônico = `tradicionalWalkinRemaining`
  ser `null` (BR-ALM-CXA-003). "Abrir o dia" seta os três juntos para sair do estado véspera de forma
  consistente.
- `firestore.rules`: read em `eventos/{eventoId}` liberado para `request.auth != null &&
  roles.almoco != null` (mesmo predicado da regra de reservas, AD-030); write permanece `false`. O doc
  do evento expõe preços e capacidades ao SPA — aceitável para `roles.almoco` (já é dado operacional do
  módulo).
- Localização: CAD, ISO-8601, 24h, pt-BR (BR-ALM-CXA-017) — invariante do projeto.
- Mobile-first com alvos de toque grandes (persona Cozinha = celular; sem tablets).

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Nenhum evento `date >= hoje` | "Nenhum evento próximo encontrado"; sem painel |
| Evento sem reservas | Totais da véspera e "não chegaram" = 0 por tipo |
| Reserva somente takeout | Conta normalmente nos totais da véspera; não conta em "não chegaram" no modo dia (BR-ALM-CXA-004, revisada 2026-06-10) |
| Item `infantil` nos totais da véspera | Pesa 0.5 (`Σ quantidade × peso`, mesmo peso da capacidade — BR-ALM-EVT-009); contagens podem ser fracionárias |
| Pools parcialmente setadas (ex.: só tradicional) | Modo é derivado de `tradicionalWalkinRemaining`; "abrir o dia" seta os três juntos para evitar estado ambíguo |
| Pool = 0 | Indicador "FECHADO" para o tipo; outros tipos intactos |
| Pool negativa (vinda de dado legado/futuro) | Display tolera e sinaliza overbooking; escrita da cozinha não gera negativo nesta mordida |
| Listener `onSnapshot` falha | Snackbar de erro + "Recarregar"; sem `signOut` |
| Cozinha e caixa abertos ao mesmo tempo | Edição da cozinha aparece no caixa sem reload (BR-ALM-CXA-001) |
| `veganRemaining` | Sem controle de edição nesta tela (escopo, não proibição — BR-ALM-EVT-020 revisada 2026-06-10 permite edição direta pela cozinha; superfície fica para mordida futura) |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| Fatiar a #4 ou fazer inteira? | Fatiar: esta mordida = view + pools + realtime; walk-in registration e CRUD de sobremesas em mordidas seguintes |
| Onde o decremento de pool (EVT-018) acontece? | Fora desta mordida; pools só editadas diretamente pela cozinha aqui |
| Quanto de realtime agora? | Doc do evento (pools) + reuso do listener de reservas; produtos realtime fica para a mordida de sobremesas |
| Onde vive a view? | Nova rota `/almoco/cozinha`, mobile-first |
| Qual evento a cozinha vê? | O `date >= hoje` mais próximo (mesma regra do caixa) |
| Quem pode editar pools? | Qualquer `roles.almoco` (`requireAlmoco`); cozinha é `membro` e já autorizada |
| O display de preparo é por tipo de prato ou por contador meat/vegan? | Por **tipo** (tradicional, simples, vegana) — meat/vegan são contadores internos; o preparo se separa por tipo |
| Cozinha pode editar `veganRemaining`? | **Pode** — BR-ALM-EVT-020 revisada em 2026-06-10 (a proibição anterior era erro de spec, retratado pela dona do domínio). Sem superfície nesta mordida; o caminho de escrita cobre só os três pools |
| Véspera conta takeout? | **Sim** — totais por tipo × categoria + total geral por tipo cobrem todas as reservas, com o peso de capacidade (`infantil` = 0.5); a separação dine-in/takeout só acontece no modo dia, quando a folha de takeout (mordida #6) separa as marmitas e o que sobra nas panelas serve o dine-in incl. walk-in (clarificado pela dona do domínio em 2026-06-10; BR-ALM-CXA-003/004 revisadas) |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (persona Cozinha, `roles.almoco`)
- [x] Fronteiras de escopo explícitas — registro de walk-in, sobremesas e produtos-realtime fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep (a #4 inteira é gorda; aqui só a tela + pools + realtime)
- [x] Decisão mobile vs desktop registrada (cozinha = celular, mobile-first)
