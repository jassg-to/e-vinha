# Analyst: caixa-tabela — Visão do Caixa (modo desktop)

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
> Mordida #5 do `specs/ROADMAP.md`. Depende de #2 (caixa-checkin-pagamentos ✅). A cozinha (#4) foi **deferida** — esta mordida assume o nascimento da infra de realtime que era dela.

## Objetivo

**Escopo:** Complex

O operador do Caixa precisa, no dia do evento, de uma **visão de desktop densa** de todas as reservas — uma linha por reserva — para fazer check-in e registrar pagamentos rápido, vendo o estado de todo mundo de relance e reagindo a mudanças que chegam de outros lugares (pagamento tardio de outro dispositivo, edição/split na tela de reserva, segundo operador). Hoje `/almoco/caixa` só redireciona para a lista compartilhada do Reservador (a lista mínima da #2), que não é otimizada para esse uso e é refetch-only.

Atende o papel `roles.almoco` na operação do dia (Caixa, desktop).

**Por que Complex:** a feature nasce com a **primeira leitura realtime via JS SDK além de `users/{uid}`** (`onSnapshot` na subcoleção de reservas) — o que arrasta uma decisão de `firestore.rules` (hoje deny-all) e um padrão de listener novo, cross-cutting. Some-se a isso a necessidade de **derivar `aPagar` client-side** (hoje é calculado só no backend, RSV-009).

## Escopo

**Incluído:**
- Tabela compacta uma-linha-por-reserva, otimizada para monitor desktop, como **view própria do Caixa** (CXA-005). Colunas: nome · Chegou? · resumo de itens · A pagar · indicadores de método de pagamento. A rota `/almoco/caixa` passa a **renderizar** essa tabela em vez de redirecionar para a lista do Reservador.
- Três modos de interação mutuamente exclusivos (CXA-006): busca por nome · filtros de status `[Todos][Não pagos][Não chegaram]` · ordenação por coluna. Ativar um modo limpa os outros conforme a regra de cada um (ver *Regras*).
- Atualização em **tempo real** via `onSnapshot` sobre as reservas do evento: mutações feitas em outro dispositivo, em outra tela (reserva, split) ou por outro operador aparecem na tabela sem recarregar a página.
- Check-in inline (toggle `checkedInAt`) e registro de pagamento a partir da tabela — comportamento que já existe na #2, reaproveitado aqui no layout de tabela.
- Derivação de "A pagar" no cliente (RSV-009) a partir do doc cru de reserva + preços do evento, para funcionar sob realtime.

**Excluído (não-objetivos):**
- **Visão da cozinha (#4)** — deferida por decisão. Nenhum campo que a cozinha cria (pools de walk-in EVT-015) é necessário para as colunas do caixa.
- **Fechamento do sync bidirecional cozinha↔caixa (CXA-001 completo).** Só nasce aqui o lado do caixa do realtime; o sync com a cozinha fecha quando a #4 existir.
- **Split pelo contexto do caixa** (RSV-019..022, AD-029: nova reserva com `checkedInAt = agora` durante o check-in da onda que chega). **Deferido para mordida própria** — registrado no ROADMAP. O split estrutural na tela de reserva (AD-029, BR-ALM-RSV-026) continua existindo e não muda.
- **Fundo de caixa / Diferença (#7)** e **folha de takeout (#6)**.
- Mudança na lista compartilhada do Reservador em `/almoco/eventos/[id]/reservas` — permanece como está.
- Escrita direta do cliente no Firestore: toda mutação continua passando pelo backend.

## Comportamento

- Quando o operador abre `/almoco/caixa`, o sistema deve resolver o evento ativo/próximo e exibir a tabela de reservas desse evento (uma linha por reserva), otimizada para desktop.
- Quando uma reserva do evento é criada, editada, dividida, cancelada, recebe check-in, tem check-in desfeito, ou recebe pagamento — **em qualquer tela ou dispositivo** — a tabela do caixa deve refletir a mudança em tempo real, sem recarregar a página.
- Quando o operador digita no campo de busca, o sistema deve filtrar as linhas por nome ou contato em tempo real e limpar qualquer filtro de status ativo.
- Quando o operador escolhe um filtro de status (`[Todos][Não pagos][Não chegaram]`), o sistema deve trocar a visão das linhas e limpar o campo de busca.
- Quando o operador ordena por uma coluna, o sistema deve ordenar as linhas atualmente visíveis **sem** limpar a busca ou o filtro de status ativos.
- Quando o operador marca/desmarca "Chegou?" numa linha, o sistema deve registrar/desfazer o check-in da reserva (`checkedInAt` ↔ `null`) via backend.
- Quando o operador registra um pagamento a partir de uma linha, o sistema deve persistir o pagamento via backend; o valor "A pagar" da linha deve refletir o novo estado (devendo / quitado / doação) ao vivo.
- Quando uma reserva não pode ser alterada por regra de negócio (ex.: reserva com check-in não pode ser cancelada, RSV-015), o sistema deve esconder/bloquear a ação correspondente, como na #2.
- Quando o evento não tem reservas, o sistema deve exibir a tabela vazia com aviso apropriado.

## Regras e restrições

- **Papel:** acesso é `roles.almoco = "membro"`, mesmo guard de toda tela do Almoço. **Não há (nem se cria) papel de "caixa"** — BR-ACL-005 estabelece que não há subdivisão dentro do módulo Almoço; Caixa é uma *persona* (contexto + desktop), não um papel (user-personas.md §5 e nota final). Criar um papel de caixa seria reverter a unificação de 2026-05-27 e é uma feature de ACL própria, fora desta mordida.
- **Leitura realtime exige regra de segurança.** `firestore.rules` é deny-all hoje (exceto `users/{uid}`). Para o `onSnapshot` funcionar, a subcoleção `eventos/{id}/reservas/{*}` precisa de **read** para usuário autenticado com `roles.almoco`. **Write permanece negada** no rules — toda escrita passa pelo backend (Admin SDK ignora rules). Esta é a primeira leitura via JS SDK além de `users/{uid}` (cf. notas de sequenciamento do ROADMAP).
- **"A pagar" é derivado, não persistido (RSV-009).** O doc cru de reserva não tem `aPagar`. Sob realtime, o cliente deve **recomputar** `aPagar` a partir de `items` + `productItems` + `extraCharge` − `payments`, usando a tabela de preços do evento (EVT-021..023, `precoAdulto`/`precoInfantil`/`precoPote`/`precoTakeoutCompleto`). A fórmula canônica vive no Go (`reserva_service.go: aPagar`); um helper puro espelhando-a no cliente é necessário (análogo ao `split.ts`). *(Mecanismo exato — porta TS da fórmula vs. listener carregando preços — é decisão do Architect; aqui fica a obrigação.)*
- **Mutação continua no backend.** O listener é read-only. Após uma mutação local, o próprio snapshot reflete a mudança — não depender de patch manual da lista em memória.
- **Falha do listener** (`permission-denied`, token revogado) deve ser tratada com `onError`, espelhando o padrão de `userDoc.ts` (defesa em profundidade — não engolir o erro).
- **Desktop.** Caixa é desktop por decisão de projeto; o layout assume monitor, não mobile.
- **Localização** CAD / ISO-8601 / 24h / pt-BR (CXA-017) — invariante do projeto.
- Os três modos de CXA-006 são **mutuamente exclusivos** conforme a tabela do BR: busca limpa filtro; filtro limpa busca; ordenação preserva ambos.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Pagamento tardio entra de outro dispositivo (EVT-024) com a tabela aberta | "A pagar" da linha cai ao vivo; sem refresh manual |
| Reserva dividida na tela de reserva enquanto o caixa observa | A original atualiza e a nova aparece como linha nova, ao vivo |
| Reserva cancelada em outra tela | A linha some da tabela ao vivo |
| Reserva com check-in | Ação de cancelar escondida (RSV-015); "Chegou?" marcado |
| `aPagar` negativo (excesso = doação, RSV-010) | Exibe "Doação: $X.XX", não valor negativo cru |
| Evento sem reservas | Tabela vazia + mensagem |
| Busca ativa + clique em ordenação | Ordena só as linhas que casam a busca; busca permanece |
| Filtro `[Não pagos]` ativo + digitar na busca | Filtro é limpo; passa a valer só a busca |
| Listener perde permissão (token revogado / conta removida) | `onError` trata (signOut/escape), não trava em estado inválido |
| Reserva só-takeout | Aparece na tabela; "Chegou?" não é exigido (takeout-only contribui 0 para presença, RSV-016) |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| Realtime agora ou refetch-only? | **Realtime (`onSnapshot`) agora.** A tabela é tela do dia; o ROADMAP proíbe tela do dia refetch-only. Esta mordida nasce com a infra de listener que era da #4. |
| O split pelo caixa (RSV-022, nova=agora) entra? | **Não** — deferido para mordida própria, registrado no ROADMAP. Esta mordida = tabela + 3 modos + realtime. |
| Substitui a lista compartilhada ou é view própria? | **View própria do Caixa.** `/almoco/caixa` renderiza a tabela; a lista do Reservador em `/almoco/eventos/[id]/reservas` fica intacta. |
| A cozinha (#4) pode ficar pra depois? | **Sim, limpo.** As colunas do caixa não dependem de nenhum campo da cozinha; a única dependência era o nascimento do realtime, agora assumido aqui. |
| Qual papel acessa? | `roles.almoco = "membro"`, como toda tela do Almoço. **Resolvido:** não se cria papel de caixa — BR-ACL-005 (sem subdivisão no módulo) + Caixa é persona, não papel. Travar money-handling seria spec de ACL própria, fora daqui. |
| `aPagar` está disponível no doc? | **Não** — derivado, não persistido (RSV-009). Recomputar client-side sob realtime. |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (Caixa / operação do dia / `roles.almoco`)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora (cozinha, split-caixa, fundo, folha deferidos)
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta (papel mínimo marcado como assunção a confirmar; demais resolvidas)
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados (realtime, modos, doação, listener error)
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada (desktop)
