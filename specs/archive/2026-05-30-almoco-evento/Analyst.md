# Analyst: Almoço Fraterno — Ciclo de vida do Evento

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Large

O módulo Almoço Fraterno (feijoada mensal de arrecadação) hoje é um stub que devolve `501`. Toda a operação do módulo — reservas, produtos, caixa — pende de um **Evento** existir: ele é a raiz da cadeia de dependências e carrega preços, capacidades e os contadores denormalizados que reservas e cozinha consultam.

Esta feature entrega a **primeira mordida**: o ciclo de vida do Evento — **criar, listar e editar**. Atende a necessidade de um membro do Almoço (`roles.almoco: "membro"`) preparar a feijoada do mês no início do mês, antes que qualquer reserva exista. É a fundação que de-risca a plumbing vertical do módulo (service Go + transação Firestore + página SvelteKit) para as mordidas seguintes.

## Escopo

**Incluído:**
- Criar Evento, cobrindo:
  - **Distância mínima de 15 dias** entre a data do evento e a de qualquer outro evento — rejeita se houver outro evento a menos de 15 dias (≤14 dias); 15 dias exatos é permitido. Previne duplicação acidental (BR-ALM-EVT-001, revisado 2026-05-29)
  - Data do evento hoje-ou-futura (BR-ALM-EVT-002)
  - **Cópia uniforme de todos os campos configuráveis** do evento mais recente — os três preços (`preco_presencial`, `preco_takeout_completa`, `preco_takeout_so_pote`) **e** as duas capacidades (`meat_capacity`, `vegan_capacity`). No **primeiro evento** do sistema, o usuário informa todos manualmente. **Sem valores default hardcoded** (BR-ALM-EVT-003/005, revisados 2026-05-28)
  - Rejeição de qualquer preço zero ou negativo (BR-ALM-EVT-004)
  - Inicialização dos contadores denormalizados `meat_remaining = meat_capacity` e `vegan_remaining = vegan_capacity` (BR-ALM-EVT-007)
  - `reservations_open = true` por padrão na criação (BR-ALM-EVT-011) — campo persistido; sem toggle dedicado nesta mordida
- Listar Eventos — todos, ordenados por `date` decrescente; a UI sinaliza quais são editáveis (dentro de 90 dias) e quais são somente leitura
- Editar Evento, respeitando:
  - **Janela de edição: eventos cuja `date` esteja dentro dos últimos 90 dias** (`date >= hoje − 90 dias`) são editáveis; futuros sempre editáveis; mais antigos são somente leitura (BR-ACL-014, revisado 2026-05-28)
  - Mesmas validações da criação: preço ≤ 0 rejeitado; data alterada para o passado rejeitada; data alterada para uma posição a menos de 15 dias de **outro** evento (excluindo o próprio) rejeitada (BR-ALM-EVT-025)
  - Edição de capacidade que tornaria `remaining` negativo: UI avisa que o evento ficará esgotado, mas a API aceita (BR-ALM-EVT-010, BR-ALM-EVT-026)
- Excluir Evento **futuro**, cobrindo:
  - Apenas eventos com `date` estritamente futura (`date > hoje`) são excluíveis; eventos no passado ou **hoje** não podem ser excluídos — a API rejeita (BR-ALM-EVT-027)
  - Exclusão em **cascata atômica**: remove o evento e todas as suas reservas na mesma transação (BR-ALM-EVT-027). *Forward-compatibility:* como Reservas não existe nesta mordida, o cascade não encontra reservas (no-op por ora); o caminho é desenhado para apanhá-las quando a mordida de Reservas chegar
  - Confirmação obrigatória com **relatório do que será removido** (mês, data + contagem de reservas afetadas) na tela de confirmação (BR-ALM-EVT-028). Nesta mordida o relatório mostra o evento e contagem zero/ausente de reservas
- **Audit universal** — criar, editar **e excluir** evento gravam uma entrada de audit na **mesma transação** que a mutação (invariante mutação+audit atômico). Cobre a baixa restrição de acesso do módulo com rastreabilidade de quem fez o quê
- Permissão: `roles.almoco` presente (`"membro"`) concede acesso completo a criar/listar/editar/excluir; sem subdivisão de papéis (BR-ACL-005, BR-ACL-006)

**Excluído (não-objetivos):**
- Cópia de bebidas / entidade `Produto` na criação (BR-ALM-EVT-006, BR-ALM-PRD-*) — mordida própria (jornada da Cozinha)
- Pools de walk-in `tradicional_walkin_remaining` / `simples_walkin_remaining` / `vegan_walkin_remaining` (BR-ALM-EVT-015..020)
- Fundo de caixa `fundo_caixa_inicial` / `fundo_caixa_final` e `ContaDenominacoes` (BR-ALM-CXA-012..016)
- Reservas, itens de prato, pagamentos, check-in, divisão (BR-ALM-RSV-*)
- Tabela do caixa, folha de takeout, visão da cozinha (BR-ALM-CXA-*)
- Toggle manual de `reservations_open` — campo existe (default `true`), mas sem reservas não há efeito funcional; UI dedicada fica para a mordida de Reservas
- Exclusão de evento **passado ou de hoje** — bloqueada por regra (BR-ALM-EVT-027); só evento futuro é excluível

## Comportamento

- Quando um membro do Almoço cria um evento informando a data e (no primeiro evento) os campos configuráveis, o sistema deve persistir o evento com contadores `remaining` iguais às capacidades e `reservations_open = true`, desde que a data esteja a pelo menos 15 dias de qualquer outro evento.
- Quando já existe ao menos um evento, o sistema deve copiar **todos** os campos configuráveis (três preços + duas capacidades) do evento mais recente; o usuário pode sobrescrevê-los.
- Quando é o primeiro evento do sistema, o sistema deve exigir que o usuário informe **todos** os campos configuráveis manualmente — não há default.
- Quando o usuário tenta criar um evento cuja data fica a menos de 15 dias de outro evento existente, o sistema deve rejeitar.
- Quando o usuário tenta criar/editar com data no passado, o sistema deve rejeitar.
- Quando o usuário informa qualquer preço ≤ 0, o sistema deve rejeitar.
- Quando um membro abre a lista de eventos, o sistema deve devolver todos os eventos ordenados do mais recente para o mais antigo, distinguindo os editáveis (data dentro de 90 dias ou futura) dos somente-leitura.
- Quando o usuário edita um evento editável alterando preços, data ou capacidades, o sistema deve aplicar as mesmas validações da criação e ajustar `meat_remaining`/`vegan_remaining` pelo delta da mudança de capacidade (nesta mordida, sem reservas, isso equivale a `remaining = nova capacidade`).
- Quando o usuário edita um evento alterando a data, o sistema deve revalidar a distância mínima de 15 dias contra os demais eventos, ignorando o próprio evento.
- Quando o usuário tenta editar um evento com `date` anterior a hoje − 90 dias, o sistema deve recusar (somente leitura).
- Quando o usuário edita capacidade para um valor que tornaria `remaining` negativo, o sistema deve aceitar e a UI deve avisar do estado esgotado antes de confirmar.
- Quando o usuário solicita exclusão de um evento futuro (`date > hoje`), o sistema deve exibir um relatório do que será removido (mês, data + contagem de reservas) e exigir confirmação antes de prosseguir.
- Quando a exclusão é confirmada, o sistema deve remover o evento e todas as suas reservas na mesma transação atômica.
- Quando o usuário tenta excluir um evento com `date` no passado ou hoje, o sistema deve recusar.
- Quando o sistema cria, edita ou exclui um evento com sucesso, deve gravar uma entrada de audit (ator + evento alvo + descrição da ação) na mesma transação da mutação.

## Regras e restrições

- Permissão checada **antes** de qualquer I/O Firestore: `roles.almoco` presente (qualquer valor) é exigido para criar/listar/editar; ausência → `403`.
- `actorUID` sempre via `middleware.UIDFromContext` — nunca do body.
- A checagem de distância mínima (15 dias) roda **dentro da transação** que cria/edita o evento, sobre uma janela de datas. A atomicidade contra escrita concorrente é best-effort (query-in-transaction não previne phantom-read no Firestore) — risco aceito como desprezível: o alvo é duplicação acidental por erro humano, não corrida de escrita simultânea (um único coordenador opera o setup). Ver Architect §Riscos.
- **Mutação + audit no mesmo batch/transaction** (invariante AD-002): a entrada de audit do evento commita atomicamente com a mutação. Se o audit falhar, a mutação reverte.
- **Audit universal exige generalizar o shape do `AuditEntry`** — hoje ele é moldado para mutações sobre `users` (`actorUid`/`targetUid`/`action`). Eventos não têm `targetUid` de usuário; o registro precisa identificar o módulo + tipo de entidade + id da entidade. *Decisão de shape é da Fase 2 (Architect).*
- `meat_remaining` e `vegan_remaining` são contadores denormalizados no documento do evento; não existe estado "fechado" separado — o fechamento é derivado de `remaining == 0` (BR-ALM-EVT-008/009). Nesta mordida, eles só são tocados na criação e na edição de capacidade.
- Janela de edição = `date >= hoje − 90 dias`; ordenação da lista por `date` decrescente (BR-ACL-014 revisado).
- Datas: ISO-8601 no wire, `dd/MM/yyyy` na UI; valores monetários em CAD com ponto decimal (BR-ALM-CXA-017).
- Mensagens de UI e erros da API em pt-BR.
- **Mobile-first** (criação no início do mês, pré-evento).

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Criar o primeiro evento do sistema | Usuário informa todos os campos configuráveis manualmente; sem default (BR-ALM-EVT-003/005 revisados) |
| Criar evento com evento anterior existente | Todos os campos configuráveis pré-preenchidos com cópia do mais recente; sobrescrevíveis |
| Criar evento a menos de 15 dias de outro | Rejeita com erro de proximidade (BR-ALM-EVT-001) |
| Criar evento a exatamente 15 dias de outro | Aceita — 15 dias é o mínimo permitido |
| Criar evento em mês adjacente, ≥15 dias de distância (ex.: dia 1 do mês seguinte) | Aceita — não há mais restrição de calendário |
| Data no passado (criar ou editar) | Rejeita (BR-ALM-EVT-002, BR-ALM-EVT-025) |
| Preço zero ou negativo (criar ou editar) | Rejeita (BR-ALM-EVT-004, BR-ALM-EVT-025) |
| Editar mantendo a data (ou movendo, mas ≥15 dias de todos os outros) | Aceita — a checagem ignora o próprio evento |
| Editar data para menos de 15 dias de outro evento | Rejeita (BR-ALM-EVT-025) |
| Editar capacidade que torna `remaining` negativo | Aceita; UI avisa estado esgotado (BR-ALM-EVT-010/026) |
| Editar evento com `date` < hoje − 90 dias | Recusa — somente leitura (BR-ACL-014 revisado) |
| Usuário sem `roles.almoco` acessa qualquer operação | `403` antes de qualquer leitura/escrita Firestore |
| Lista vazia (nenhum evento ainda) | Devolve lista vazia; UI oferece criar o primeiro |
| Falha ao gravar audit durante criação/edição/exclusão | Transação inteira reverte; nenhuma mutação parcial persiste |
| Excluir evento futuro (`date > hoje`) | Confirmação com relatório → remove evento + reservas em cascata atômica (BR-ALM-EVT-027/028) |
| Excluir evento de hoje ou passado | Recusa (BR-ALM-EVT-027) |
| Excluir evento futuro nesta mordida (sem reservas ainda) | Relatório mostra evento + 0 reservas; cascade é no-op; evento removido |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| Quem pode criar/editar eventos? | Qualquer `roles.almoco: "membro"` — acesso completo, sem papel "coordenador" separado (BR-ACL-005/006). |
| Como dois eventos não se duplicam? | Distância mínima de **15 dias** entre datas (revisado 2026-05-29). Substitui a regra anterior de "um por mês de calendário", que barrava eventos legítimos em meses adjacentes (ex.: dia 1 do mês seguinte). 15 dias cobre o cenário de duplicação acidental (~1 semana) com folga, e fica abaixo dos ~12 dias de antecedência de divulgação. |
| Quais campos são editáveis? | Data, três preços, `meat_capacity`, `vegan_capacity`. `reservations_open` persiste default `true` mas sem toggle nesta mordida. |
| Como `remaining` reage à edição de capacidade? | Ajusta pelo delta da mudança de capacidade (preserva reservas futuras); sem reservas, equivale a `remaining = nova capacidade`. |
| Eventos podem ser excluídos? | Sim, **apenas futuros** (`date > hoje`), em cascata com as reservas e com relatório de confirmação. Passado/hoje não (BR-ALM-EVT-027/028, adicionados 2026-05-28). Cascade é forward-compatible — no-op até a mordida de Reservas. |
| **Audit:** criar/editar evento gera entrada de audit? | **Sim — audit universal** (decisão da dona do domínio, 2026-05-28). Volume é não-problema nesta escala; eventual contenção via TTL nativo do Firestore na coleção `audit`. Exige generalizar o shape do `AuditEntry` (Fase 2). |
| **Defaults:** por que remover capacidades default 90/10? | Consistência: todos os campos configuráveis seguem a mesma regra (copiar do anterior; primeiro evento preenche tudo manual). Sem mistura de "alguns default, alguns copiados". BR-ALM-EVT-003/005 revisados 2026-05-28. |
| **Janela de edição:** por que 90 dias em vez de 3 mais recentes? | Simplifica a lógica — comparação de data direta (`date >= hoje − 90d`) em vez de ranking/contagem dos N mais recentes. BR-ACL-014 revisado 2026-05-28. |
| **Dispositivo:** mobile-first ou desktop? | Mobile-first — criação no início do mês (pré-evento), alinhada às jornadas mobile. |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (`roles.almoco: "membro"` prepara a feijoada do mês)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — permissão via ACL; audit universal, janela 90d, sem-default e mobile-first confirmados pela dona do domínio; docs canônicos atualizados
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep (bebidas/Produto, walk-in pools, caixa, reservas explicitamente fora)
- [x] Decisão mobile vs desktop registrada (mobile-first)

---

## Mudanças de regra de negócio aplicadas nesta fase (dona do domínio)

Regras canônicas revisadas/adicionadas e docs atualizados:

1. **BR-ALM-EVT-003** _(2026-05-28)_ ([eventos.md](../../docs/business-rules/almoco-fraterno/eventos.md)) — cópia uniforme de **todos** os campos configuráveis (preços + capacidades) do evento mais recente; primeiro evento preenche tudo manual.
2. **BR-ALM-EVT-005** _(2026-05-28)_ ([eventos.md](../../docs/business-rules/almoco-fraterno/eventos.md)) — removido o default hardcoded `meat=90/vegan=10`; capacidades seguem a regra de cópia.
3. **BR-ACL-014** _(2026-05-28)_ ([controle-de-acesso.md](../../docs/business-rules/controle-de-acesso.md)) — janela de edição mudou de "3 mais recentes" para "`date` dentro dos últimos 90 dias".
4. **BR-ALM-EVT-027 / BR-ALM-EVT-028** _(2026-05-28, adicionados)_ ([eventos.md](../../docs/business-rules/almoco-fraterno/eventos.md)) — exclusão de evento futuro em cascata com reservas (passado/hoje bloqueado) + relatório de confirmação obrigatório.
5. **BR-ALM-EVT-001 + BR-ALM-EVT-025** _(2026-05-29)_ ([eventos.md](../../docs/business-rules/almoco-fraterno/eventos.md)) — unicidade mudou de "um por mês de calendário" para "**distância mínima de 15 dias** entre eventos". Motivo: a regra de mês barrava eventos legítimos em meses adjacentes; a regra de 15 dias mira o cenário real de duplicação acidental.
