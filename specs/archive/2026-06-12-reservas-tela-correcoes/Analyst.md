# Analyst: Correções da tela de reservas

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Medium

A tela de reservas é a tela de **planejamento do reservador** (mobile-first): cria e ajusta
reservas antes do evento. Hoje ela carrega ações que pertencem ao **caixa** (check-in, dividir)
e expõe o override como uma decisão antecipada (checkbox), quando override deveria ser uma
resposta pontual a uma recusa do backend. Esta mudança realinha a tela ao papel do reservador:
remove o que é do caixa, traz o cancelamento para onde ele faz sentido (a lista), e troca a
checkbox de override por um fluxo de confirmação sob demanda.

Tudo aqui é **frontend** (SvelteKit SPA). Nenhuma mudança de backend, Firestore ou regra de
negócio — apenas reorganização de UI e do fluxo de envio sobre endpoints já existentes.

## Escopo

**Incluído:**
- **Lista de reservas** (`.../[id]/reservas`): remover botões **Check-in** e **Dividir** de cada item.
- **Lista de reservas**: adicionar botão **Cancelar reserva** por item, com confirmação na própria lista.
- **Editor de reserva existente** (`.../reservas/[reservaId]`) e **Nova reserva** (`.../reservas/novo`):
  - Remover o controle de override (checkbox `force`).
  - Passar a sempre enviar `force = false` na primeira tentativa, e, se o backend recusar por
    motivo dispensável (conflito de capacidade/estoque/duplicidade/reservas encerradas), exibir
    uma confirmação que, ao ser confirmada, re-envia a mesma operação com `force = true`.
- **Editor de reserva existente**: no rodapé, **Voltar** ao lado de **Salvar**; remover **Cancelar reserva** do editor (migra para a lista).
- **Nova reserva**: rodapé com **Criar reserva** + **Voltar** (renomear o atual "Cancelar" de navegação para "Voltar", por consistência).

**Excluído (não-objetivos):**
- Implementar/alterar a tela do caixa. O check-in e a divisão passam a ser exclusivos do caixa,
  mas **a divisão pela tela do caixa ainda não está implementada** — isso é responsabilidade de
  outra entrega; aqui só removemos os botões da tela de reservas.
- Remover **Registrar pagamento** da lista — permanece (decisão do usuário).
- Qualquer mudança em backend, endpoints, `firestore.rules`, regras de capacidade/estoque ou audit.
- Mudar o comportamento de RSV-015 (reserva com check-in não pode ser cancelada) — apenas migra
  onde o botão de cancelar aparece.

## Comportamento

Declarativo.

**Lista de reservas**
- Quando o reservador abre a lista, cada item mostra: navegação para o editor, **Registrar pagamento** e **Cancelar reserva**. (Não há mais Check-in nem Dividir.)
- Quando o reservador toca **Cancelar reserva** num item, o sistema deve pedir confirmação **na própria lista**, sem navegar para outra tela.
- Quando o reservador confirma o cancelamento, o sistema deve cancelar a reserva, restaurar capacidade/estoque (comportamento já existente do backend) e refletir a remoção na lista.
- Quando uma reserva já tem check-in (`checkedInAt` preenchido — feito pelo caixa), o sistema **não deve** oferecer Cancelar reserva para ela (RSV-015, defesa em profundidade).

**Editor (existente e novo) — fluxo de override**
- Quando o reservador salva/cria uma reserva, o sistema deve enviar a operação com `force = false`.
- Quando o backend aceita, o sistema deve confirmar (mensagem de sucesso) e voltar para a lista.
- Quando o backend recusa por motivo dispensável por override (HTTP 409), o sistema deve exibir uma mensagem de confirmação contendo o motivo da recusa, e **rolar a tela até essa mensagem** para garantir que o reservador a veja.
- Quando o reservador confirma o override, o sistema deve re-enviar a **mesma** operação com `force = true`.
- Quando o reservador recusa/fecha a confirmação de override, o sistema deve manter o editor como está, sem enviar nada.
- Quando o backend recusa por motivo **não** dispensável por override (ex.: validação de payload, HTTP 400/404), o sistema deve exibir o erro normalmente (snackbar) e **não** oferecer override.

**Editor (existente) — rodapé**
- Quando o reservador está no editor, o rodapé deve oferecer **Salvar** e **Voltar** (voltar = retornar à lista sem alterar). Não há mais **Cancelar reserva** no editor.

**Nova reserva — rodapé**
- Quando o reservador está criando, o rodapé deve oferecer **Criar reserva** e **Voltar**.

## Regras e restrições

- Override é **sempre opt-in pontual**: nunca enviado como `true` na primeira tentativa; só após confirmação explícita do reservador em resposta a uma recusa 409.
- A confirmação de override deve **mostrar o motivo** que o backend retornou (a mensagem de erro pt-BR), para o reservador saber o que está forçando.
- A confirmação de override deve ser trazida para a viewport (scroll), seguindo o padrão já usado na tela do caixa (`scrollIntoView({ behavior: "smooth", block: "center" })`).
- O re-envio com `force = true` deve ser idêntico à primeira tentativa exceto pelo flag — sem revalidação divergente no cliente.
- Cancelamento na lista deve exigir confirmação antes de prosseguir (BR-ALM-RSV-018).
- Cancelar reserva continua **oculto** para reservas com check-in (BR-ALM-RSV-015); o backend ainda rejeita com 409, mas a UI não oferece a ação.
- Todas as strings de UI em pt-BR.
- Sem novas chamadas de backend além das já existentes (`createReserva`, `updateReserva`, `deleteReserva`).

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| 409 na criação/edição com motivo dispensável | Confirmação de override com o motivo + scroll; confirmar re-envia com `force=true` |
| 409, reservador recusa o override | Nada é enviado; editor permanece editável |
| Re-envio com `force=true` ainda falha (erro diferente do override) | Exibir o novo erro no snackbar; **não** reabrir a confirmação de override em loop |
| Erro 400/404/outros (não dispensável por override) | Snackbar de erro; sem oferta de override |
| Cancelar reserva na lista com check-in já feito (caixa) | Botão Cancelar não aparece para essa reserva |
| Cancelar reserva na lista, reservador recusa a confirmação | Reserva permanece; lista inalterada |
| Override num formulário longo (editor com muitos itens) | A confirmação fica visível via scroll mesmo abaixo da dobra |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| Remover também "Registrar pagamento" da lista? | **Não** — manter; remover só Check-in e Dividir |
| O fluxo de override + Voltar vale para "Nova reserva" também? | **Sim** — aplicar nas duas telas (criar e editar) |
| Onde a confirmação de cancelamento aparece? | Na própria lista, sem navegar |
| Como detectar "backend reclamou de algo dispensável"? | HTTP 409 retornado por create/update (o erro do client expõe `status`) |
| Override continua sendo um campo do payload? | Sim, `force` continua no payload; muda só a UX que o define |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (reservador, tela de planejamento)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada (tela de reservas = reservador, mobile-first; check-in/dividir movem para o caixa, que é desktop)
