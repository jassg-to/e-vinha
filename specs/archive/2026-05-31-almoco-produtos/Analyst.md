# Analyst: Almoço Fraterno — Bebidas e Sobremesas (entidade Produto)

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Large

A mordida inicial do Almoço Fraterno entregou o ciclo de vida do **Evento** (criar/listar/editar/excluir), mas deixou de fora deliberadamente a entidade `Produto` — as **bebidas** e **sobremesas** vendidas no almoço (não-objetivo explícito do `Analyst.md` anterior, BR-ALM-EVT-006 / BR-ALM-PRD-*). Sem produtos, o evento está incompleto: não há o que vender além dos pratos.

Esta feature **termina a mordida inicial**: acrescenta a entidade `Produto` por evento, com gestão completa (criar/listar/editar/excluir) de bebidas e sobremesas pelo membro do Almoço (`roles.almoco` presente) durante o setup do evento. Fecha BR-ALM-EVT-006 (cópia automática de bebidas na criação do evento) e materializa BR-ALM-PRD-001..004/009..010 na superfície de edição de eventos. De-risca o padrão de **subcoleção** (`eventos/{id}/produtos`) para as mordidas seguintes (Reservas e Cozinha).

## Escopo

**Incluído:**
- **Entidade `Produto` por evento** — vive sob o evento (relação de posse: um produto pertence a exatamente um evento). Campos: `name`, `category` (`bebida` | `sobremesa`), `price` (centavos CAD), `remaining` (controle de estoque) (BR-ALM-PRD-001/003/004).
- **CRUD completo** de bebidas **e** sobremesas, a partir da superfície de edição do evento:
  - **Criar** produto (categoria, nome, preço, estoque)
  - **Listar** produtos do evento, agrupados/distinguíveis por categoria
  - **Editar** produto (nome, preço, estoque)
  - **Excluir** produto
- **Cópia automática de bebidas na criação do evento (fecha BR-ALM-EVT-006)** — ao criar um evento, **todas as bebidas** do evento mais recente são copiadas (nome + preço), cada uma com `remaining = -1` (ilimitado). **Sobremesas nunca são copiadas** — começam em branco (BR-ALM-PRD-002). No **primeiro evento do sistema** (nada a copiar), nenhuma bebida é pré-semeada — o membro cria todas manualmente (decisão da dona do domínio: sem nomes hardcoded).
- **Controle de estoque simples** (`remaining`) editável já nesta mordida (BR-ALM-PRD-004):
  - **Ilimitado** → `remaining = -1` (não decrementa ao vender; default das bebidas)
  - **Quantidade** → `remaining = N`, `N ≥ 0`. `remaining = 0` significa esgotado/fechado manualmente (BR-ALM-PRD-009)
- **Validação de preço** — preço deve ser maior que zero (mesma regra dos preços do evento, BR-ALM-EVT-004 / BR-ALM-PRD-003; produtos gratuitos não previstos).
- **Cascade de exclusão do evento estende-se aos produtos** — ao excluir um evento futuro, sua subcoleção de produtos é removida na **mesma transação** que já remove o evento (e, no futuro, as reservas).
- **Audit universal** — criar/editar/excluir produto grava uma entrada de audit na **mesma transação** da mutação (invariante mutação+audit atômico, AD-002).
- **Permissão:** `roles.almoco` presente (qualquer valor) concede acesso completo ao CRUD de produtos, idêntico ao CRUD de eventos (BR-ACL-005/006). Sem subdivisão de papéis.
- **Janela de edição herdada do evento** — produtos só são gerenciáveis enquanto o **evento** está editável (`date >= hoje − 90 dias`); em eventos somente-leitura, os produtos também são somente-leitura.

**Excluído (não-objetivos):**
- **Visão/CRUD de sobremesas da Cozinha no dia do evento** — o fluxo dedicado da cozinha (criar sobremesas no dia, fechar/reabrir produtos no calor da operação, BR-ALM-PRD-009/010 como jornada própria) fica para a **mordida da Cozinha**. Aqui o CRUD é de setup, na superfície de edição de eventos.
- **Integração com Reservas / `ProductItem`** — decremento e restauração de `remaining` ao adicionar/remover item (BR-ALM-PRD-005/006/007) e snapshots de nome/preço no item (BR-ALM-PRD-008) dependem de Reservas, que não existe ainda.
- **Total vendido por produto** (BR-ALM-PRD-011) — derivado de reservas; sem reservas, sem total.
- **Reordenar/priorizar produtos, imagens, descrições** — só os campos de BR-ALM-PRD.
- **Pools de walk-in, caixa, pratos, pagamentos** — fora do módulo de produtos (mordidas próprias).
- **Real-time `onSnapshot`** — refetch após mutação basta (setup pré-evento, um coordenador).
- **Itens de cortesia** — não são modelados como `Produto` nem como nenhuma entidade; existem fora do sistema, geridos informalmente pelos voluntários. Não há registro, preço, nem estoque.
- **Backfill de produtos em eventos já criados** na mordida anterior — eventos existentes começam sem produtos; o editor mostra lista vazia e permite adicionar. Sem migração automática.

## Comportamento

- Quando um membro do Almoço cria um evento e já existe ao menos um evento anterior, o sistema deve copiar **todas as bebidas** do evento mais recente (nome + preço), cada uma com `remaining = -1`, e **não** copiar nenhuma sobremesa.
- Quando é o primeiro evento do sistema, o sistema deve criá-lo **sem nenhum produto** — nem bebidas pré-semeadas; o membro adiciona manualmente depois.
- Quando um membro abre um evento editável, o sistema deve listar seus produtos, distinguindo bebidas de sobremesas.
- Quando um membro cria um produto informando categoria, nome, preço e estoque, o sistema deve persisti-lo sob o evento, desde que o preço seja maior que zero e o nome não seja vazio.
- Quando um membro edita um produto (nome, preço e/ou estoque), o sistema deve aplicar as mesmas validações da criação (preço > 0, nome não-vazio).
- Quando um membro marca um produto como **ilimitado**, o sistema deve persistir `remaining = -1`; quando informa uma **quantidade** `N ≥ 0`, deve persistir `remaining = N`.
- Quando um membro exclui um produto, o sistema deve removê-lo do evento.
- Quando o membro tenta gerenciar produtos de um evento fora da janela de edição (somente-leitura), o sistema deve recusar a mutação.
- Quando um membro exclui um evento futuro, o sistema deve remover, na mesma transação, o evento **e** todos os seus produtos (além das reservas, quando existirem).
- Quando o sistema cria, edita ou exclui um produto com sucesso, deve gravar uma entrada de audit (ator + produto/evento alvo + descrição da ação) na mesma transação da mutação.
- Quando um usuário sem `roles.almoco` tenta qualquer operação de produto, o sistema deve recusar antes de qualquer I/O Firestore.

## Regras e restrições

- Permissão checada **antes** de qualquer I/O Firestore: `roles.almoco` presente é exigido para todo CRUD de produto; ausência → `403`.
- `actorUID` sempre via `middleware.UIDFromContext` — nunca do body.
- **Mutação + audit no mesmo batch/transaction** (invariante AD-002): a entrada de audit do produto commita atomicamente com a mutação; se o audit falhar, a mutação reverte.
- Produto pertence a um evento (relação de posse). A identidade do evento é estável (id surrogate da mordida anterior) — o produto referencia/é aninhado sob esse id.
- `category` ∈ {`bebida`, `sobremesa`}; valor inválido → `400`. Categoria é definida na criação; a edição altera nome/preço/estoque (categoria fixa após criada).
- `price`: inteiro em centavos de CAD, **> 0** (BR-ALM-PRD-003 + consistência com BR-ALM-EVT-004).
- `remaining`: `-1` (ilimitado) **ou** inteiro `≥ 0`. Outros negativos não são aceitos pelo controle simples. `0` = esgotado/fechado (BR-ALM-PRD-004/009).
- `name`: string não-vazia (após trim).
- Bebidas copiadas na criação do evento herdam **sempre** `remaining = -1`, independentemente do `remaining` do produto-fonte (BR-ALM-EVT-006).
- Gestão de produtos só em eventos dentro da janela de edição de 90 dias (herdada do evento, BR-ACL-014).
- Datas/dinheiro: centavos CAD no wire (como nos preços do evento); UI formata `$NN.NN`.
- Mensagens de UI e erros da API em pt-BR.
- **Mobile-first** — setup pré-evento, consistente com a mordida do Evento.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Criar evento com evento anterior que tem bebidas | Bebidas copiadas (nome+preço), todas com `remaining = -1`; sobremesas não copiadas |
| Criar evento sendo o primeiro do sistema | Evento criado sem produto algum; sem bebidas pré-semeadas (criação manual) |
| Criar evento com anterior que não tem bebidas | Evento novo também sem bebidas; nada a copiar |
| Listar produtos de evento sem produtos | Lista vazia; UI oferece adicionar bebida/sobremesa |
| Criar/editar produto com preço ≤ 0 | Rejeita (`400`) |
| Criar/editar produto com nome vazio | Rejeita (`400`) |
| Criar produto com categoria inválida | Rejeita (`400`) |
| Marcar produto como ilimitado | `remaining = -1` |
| Informar quantidade 0 | `remaining = 0` (esgotado/fechado) — aceito |
| Informar quantidade negativa | Rejeita (`400`) — só `-1` (sentinela) ou `≥ 0` |
| Gerenciar produto de evento fora da janela de 90 dias | Recusa — evento somente-leitura |
| Excluir produto | Removido do evento |
| Excluir evento futuro que tem produtos | Evento + produtos removidos na mesma transação (cascade) |
| Usuário sem `roles.almoco` em qualquer operação | `403` antes de qualquer I/O |
| Falha ao gravar audit durante mutação de produto | Transação inteira reverte; nenhuma mutação parcial persiste |
| Editar categoria de um produto existente | Fora de escopo — categoria fixa após criação (editar nome/preço/estoque) |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| Criar evento copia bebidas do mais recente? | **Sim** — copia todas as bebidas (nome+preço) com `remaining = -1`; sobremesas nunca copiadas; primeiro evento sem cópia (manual). Fecha BR-ALM-EVT-006 (dona do domínio, 2026-05-30). |
| Sobremesas entram nesta mordida ou na Cozinha? | **CRUD completo de bebidas e sobremesas aqui**, na edição de eventos (setup). O fluxo da Cozinha (criar/gerir sobremesas no dia) é uma mordida futura separada — não conflita com este CRUD de setup (dona do domínio, 2026-05-30). |
| Controle de estoque (`remaining`) editável agora? | **Sim — controle simples**: ilimitado (`-1`) ou quantidade (`N ≥ 0`). Sem reservas, a edição é trivial (sem consumo a preservar). Gestão avançada de fechar/reabrir no calor da operação é da Cozinha (dona do domínio, 2026-05-30). |
| Pré-semear as 3 bebidas padrão no primeiro evento? | **Não** — primeiro evento 100% manual, sem nomes hardcoded (dona do domínio, 2026-05-30). |
| Quem pode gerir produtos? | Qualquer `roles.almoco` presente — mesmo acesso do CRUD de eventos (BR-ACL-005/006). |
| Janela de edição de produtos? | Herdada do evento: gerenciável só enquanto o evento está editável (`date >= hoje − 90d`). |
| Preço de produto pode ser zero/grátis? | **Não** — preço > 0 (mesma regra dos preços do evento). Itens de cortesia **não são modelados como `Produto`**: existem fora do sistema, geridos informalmente pelos voluntários (dona do domínio, 2026-05-31). |
| Produtos têm audit? | Sim — audit universal, mutação+audit na mesma transação (consistente com eventos, AD-002). |
| Dispositivo? | Mobile-first — setup pré-evento, alinhado à mordida do Evento. |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (`roles.almoco` monta bebidas/sobremesas do evento)
- [x] Fronteiras de escopo explícitas — CRUD de setup aqui; jornada da Cozinha e integração com Reservas fora
- [x] Todas as ambiguidades resolvidas — cópia, escopo CRUD, estoque e pré-seed confirmados pela dona do domínio
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep (Cozinha day-of, ProductItem/Reservas, total vendido, backfill)
- [x] Decisão mobile vs desktop registrada (mobile-first)
