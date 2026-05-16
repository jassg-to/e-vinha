# Analyst: Excluir evento direto da lista (almoço)

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Medium

No módulo de almoço, o botão "Excluir" na lista de eventos hoje não exclui:
ele apenas navega para a tela de edição (igual ao botão "Editar"). Quem quer
excluir é forçado a abrir o painel de edição inteiro, encontrar o botão "Excluir"
lá dentro, e só então confirmar. Atende ao **delegador/admin de almoço** que
gerencia eventos: tornar a exclusão uma ação direta a partir da lista, sem o
desvio pela tela de edição.

## Escopo

**Incluído:**
- Botão "Excluir" na lista de eventos passa a iniciar a exclusão ali mesmo:
  abre a confirmação (pop-up) e, ao confirmar, exclui o evento.
- A confirmação mostra qual evento será removido e o impacto em cascata
  (reservas/produtos que também serão removidos), como hoje a tela de edição já faz.
- Remoção do botão "Excluir" da tela de edição do evento.

**Excluído (não-objetivos):**
- Nenhuma mudança no backend (`DELETE /eventos/{id}` e sua lógica de cascata
  permanecem idênticos).
- Nenhuma mudança no botão "Editar" da lista nem no fluxo de edição/salvar.
- Nenhuma mudança nas condições de quando os botões aparecem (`editavel` para
  "Editar", `futuro` para "Excluir") — apenas no que "Excluir" faz.
- Não criar componente de modal/Dialog genérico novo se não existir; reusar a
  convenção de confirmação já adotada no almoço.

## Comportamento

- Quando o delegador/admin clica em "Excluir" em um evento da lista, o sistema
  deve exibir uma confirmação para **aquele** evento, sem navegar para a tela
  de edição.
- Quando a confirmação é exibida, o sistema deve informar qual evento será
  removido (mês/ano e data) e **apenas o total de reservas** que serão removidas
  em cascata. A confirmação não lista nem conta produtos.
- Quando o usuário confirma a exclusão, o sistema deve excluir o evento, informar
  o resultado (incluindo reservas/produtos removidos), e a lista deve refletir a
  remoção sem o evento excluído.
- Quando o usuário cancela a confirmação, o sistema deve fechar a confirmação e
  manter o evento e a lista inalterados.
- Quando o usuário está na tela de edição de um evento, o sistema **não** deve
  mais oferecer ação de excluir nessa tela.

## Regras e restrições

- A exclusão continua gated pela condição atual: só eventos **futuros**
  (`isEventoFuturo`) podem ser excluídos — o botão "Excluir" na lista só aparece
  para eventos futuros, como hoje.
- A exclusão usa o endpoint existente `api.deleteEvento(id)`; o backend já
  valida permissão (`actorUID`) e faz a cascata atômica. Sem mudança de contrato.
- A confirmação deve sempre identificar inequivocamente **qual** evento será
  removido (a lista tem vários) — não confiar em estado global ambíguo.
- Mensagens de UI em pt-BR (já é o caso nas strings reusadas).
- Uma exclusão em andamento não deve permitir disparar exclusão de outro evento
  ao mesmo tempo (evitar duplo-clique / corrida).

## Edge cases

| Cenário | Comportamento esperado |
|----------|------------------------|
| Evento com reservas associadas | Confirmação avisa a contagem; ao confirmar, backend remove em cascata e o snackbar reporta "N reservas removidas". |
| Falha ao carregar contagem de reservas para o aviso | Exibir a confirmação mesmo assim (sem bloquear), com a contagem indisponível — mesmo comportamento tolerante de hoje (`reservasCount = null`). |
| Falha na chamada de exclusão | Snackbar de erro em pt-BR; evento permanece na lista; confirmação pode ser refeita. |
| Usuário abre confirmação e clica "Excluir" em outro card antes de confirmar | A confirmação deve passar a referir-se ao evento mais recentemente acionado (ou impedir abrir uma segunda) — definir no Architect; não deixar ambíguo qual evento será excluído. |
| Lista vazia após excluir o único evento | Exibir o estado vazio ("Nenhum evento ainda. Crie o primeiro."). |
| Evento deixa de ser futuro / não-excluível | Botão "Excluir" não aparece (condição `futuro` inalterada). |

## Questões resolvidas

| Pergunta | Resposta |
|----------|----------|
| O "pop-up" deve ser um modal/Dialog ou o Card de confirmação inline já usado? | **Proposta:** reusar a convenção atual — o `<Card variant="outlined">` de confirmação que a tela de edição já usa, agora renderizado na própria lista, ancorado ao evento acionado. Mantém consistência com almoço e evita introduzir um padrão de modal novo. (Confirmar no gate.) |
| A confirmação na lista deve carregar e exibir a contagem de reservas em cascata, como a tela de edição faz hoje? | **Sim — apenas o total de reservas.** A mensagem de confirmação não menciona produtos (decisão do user 2026-06-11). O snackbar de *resultado* pós-exclusão é outra mensagem e segue reportando o desfecho (reservas e produtos removidos). |
| Após excluir, navegar para algum lugar? | **Proposta:** não navegar — já estamos na lista; apenas atualizar a lista em tela (refetch ou remoção local) e mostrar o snackbar de resultado. |
| O botão "Editar" da lista muda? | Não. Continua navegando para `/almoco/eventos/{id}`. |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (delegador/admin de almoço)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Ambiguidades resolvidas com proposta — confirmação pendente no gate (estilo do pop-up)
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada (lista de eventos é mobile-first, persona delegador/admin; sem mudança)
