# Analyst: reservas-fechamento

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
> Origem: auditoria jornadas×implementação 2026-06-15 ([docs/almoco-jornadas-vs-implementacao.md](../../docs/almoco-jornadas-vs-implementacao.md)), item **G1** do [ROADMAP](../ROADMAP.md).

## Objetivo

**Escopo:** Medium

Fechar o módulo Almoço Fraterno eliminando um estado guardado que nunca pôde ser desligado.
`reservationsOpen` nasce `true` e é imutável (nenhum payload o altera, nenhuma tela o liga); o gate de
criação `!ev.ReservationsOpen` em [reserva_service.go:797](../../backend/internal/almoco/reserva_service.go#L797)
é, na prática, **código morto**. A decisão de produto (2026-06-15) é não querer uma flag que pode ser
**derivada das contagens** — o fechamento por esgotamento já é derivado (`remaining == 0`, EVT-008), e
manter uma flag paralela só cria risco de inconsistência.

Duas necessidades, dois papéis:
- **Coordenador** — não precisa (e não terá) toggle de abrir/fechar reservas; o fechamento é
  consequência das vagas, não um botão.
- **Reservador** — hoje só descobre o esgotamento via 409 no envio. Precisa ver as vagas restantes
  **antes** de montar a reserva.

## Escopo

**Incluído:**
- Remover o campo `reservationsOpen` do modelo de evento em toda a stack: struct Go, leitura/escrita
  Firestore, type TypeScript, mapper de realtime, fixtures de teste unitário e seeds e2e.
- Remover o gate órfão `!ev.ReservationsOpen` na criação de reserva e a mensagem 409
  "reservas encerradas para este evento".
- Surfacar `meatRemaining`/`veganRemaining` para o Reservador em **dois lugares**: o header da lista
  de reservas do evento **e** o topo do formulário de nova reserva.
- Reconciliar a jornada em [docs/business-rules/almoco-fraterno/eventos.md](../../docs/business-rules/almoco-fraterno/eventos.md):
  marcar **EVT-011 e EVT-014 como descartados** (modelo derivado); deixar claro que o fechamento vive
  em EVT-008 e o override de capacidade em EVT-012/013.
- Registrar a decisão como novo AD em [specs/STATE.md](../STATE.md).

**Excluído (não-objetivos):**
- **Migração/limpeza** dos documentos de evento já existentes no Firestore que ainda carregam o campo
  `reservationsOpen` — a leitura passa a ignorá-lo; campo órfão é inócuo. Sem migração.
- "Fechar reservas com vaga sobrando" como requisito de produto — decisão adiada; só voltaria se virar
  necessidade real.
- O override de **capacidade** (`force`) do caixa — permanece intacto para EVT-012/013 (carne/vegana em
  0). Só o gatilho "reservas encerradas" some.
- Edição direta de `veganRemaining`/`meatRemaining` pela cozinha (Lacuna 2 da auditoria) — decisão:
  deixar como está, aguardar feedback de UX.
- Reversibilidade véspera→dia das pools (ponto menor 3 da auditoria) — decisão: aceitar o risco.

## Comportamento

- Quando o coordenador edita um evento, **não há** opção de abrir/fechar reservas manualmente — esse
  estado não existe mais como campo.
- Quando o Reservador abre a lista de reservas de um evento, o sistema deve exibir as vagas restantes
  de **carne** e de **vegana**.
- Quando o Reservador abre o formulário de nova reserva, o sistema deve exibir as mesmas vagas
  restantes no topo, antes do preenchimento.
- Quando uma modalidade está esgotada (`remaining ≤ 0`), o sistema deve sinalizar visualmente o
  esgotamento (não apenas o número).
- Quando `meatRemaining == 0`, o sistema continua rejeitando novas reservas de carne, exceto sob
  `force` do caixa (EVT-012) — **inalterado**.
- Quando `veganRemaining == 0`, idem para vegana (EVT-013) — **inalterado**.
- Quando uma reserva é criada/editada/cancelada, o sistema continua atualizando `meatRemaining`/
  `veganRemaining` na mesma transação (EVT-008) — **inalterado**.

## Regras e restrições

- Não existe estado "fechado" persistido. O fechamento é **sempre** derivado de `remaining == 0`
  (EVT-008). Carne e vegana fecham independentemente.
- O caminho de override (`force`) do caixa permanece **apenas** para capacidade esgotada. O motivo
  "reservas encerradas" deixa de existir como conflito possível.
- A remoção do campo não pode deixar referência órfã que quebre build (Go, `svelte-check`/TS, seeds
  e2e). É o principal risco mecânico desta mordida.
- Documentos de evento pré-existentes no Firestore com o campo são tolerados: a leitura simplesmente
  não o lê.
- As vagas exibidas são `float64` (peso 0.5 do infantil, EVT-009) — a exibição deve acomodar valor
  fracionário (ex.: 87.5).
- Strings de UI em pt-BR.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Evento legado com `reservationsOpen:false` no Firestore (nunca ocorreu em prod) | Campo ignorado na leitura; criação de reserva gateada só por capacidade |
| `remaining` fracionário (ex.: 87.5) | Exibido com a fração na UI de vagas |
| `remaining` negativo (overbooking via `force`) | Exibido como esgotado (tratamento `≤ 0`) |
| Carne esgotada e vegana com vaga | Exibir esgotamento só na carne; vegana mostra número |
| Reservador abre o form com modalidade já esgotada | Vagas no topo já sinalizam esgotado; envio ainda barra via 409 de capacidade + override do caixa (inalterado) |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| Manter uma flag de fechamento manual? | Não. Removida. Fechamento é derivado de `remaining == 0` (decisão de produto 2026-06-15). |
| Onde surfacar as vagas para o Reservador? | **Lista de reservas + topo do formulário de nova reserva** (decisão 2026-06-15). |
| EVT-011/014 — descartar ou reescrever? | **Marcar ambos como descartados** na jornada, apontando o modelo derivado (decisão 2026-06-15). |
| Migrar docs Firestore existentes? | Não. Campo órfão é inócuo; leitura ignora. |
| O override do caixa some junto? | Não — o override de **capacidade** permanece (EVT-012/013). Só o gatilho "reservas encerradas" some. |
| Classificação de escopo? | Medium — remoção cross-layer + pequena adição de UI de leitura, sem novo pattern arquitetural nem nova mutação. |

## Decisão mobile vs desktop

A tela de reservas (visão do Reservador) é **mobile-first** — o Reservador opera no celular. A exibição
de vagas (lista + form) deve caber em layout estreito (chip/banner compacto, não tabela). O Caixa
(desktop) já enxerga as vagas na sua própria tela operacional; fora de escopo aqui.

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (Coordenador: sem toggle; Reservador: ver vagas)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada
