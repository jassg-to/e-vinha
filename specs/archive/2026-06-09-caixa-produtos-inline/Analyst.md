# Analyst: caixa-produtos-inline — Editar reserva inline no Caixa + menu de produtos 1-clique

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
> Brownfield sobre `caixa-tabela` (#5 ✅, `specs/archive/`… ainda em `specs/caixa-tabela/`) e o componente compartilhado `ReservaItemsEditor`. Ver `Delta.md`.

## Objetivo

**Escopo:** Medium

No dia do evento, enquanto fala com a pessoa na mesa, o operador do Caixa precisa **acrescentar pedidos de produto (bebida e sobremesa) — e ajustar o resto da reserva — sem sair da tabela e sem trocar de tela**. Hoje só a linha virtual de walk-in tem editor de itens; uma reserva já existente só pode ter produtos adicionados indo para a tela de reserva do Reservador (outra rota, outro contexto). Além disso, a escolha de produto é por *dropdown* (2 cliques: abrir → escolher), o que é lento e difícil de conferir em voz alta com a pessoa.

Esta mordida resolve as duas dores:
1. **Expandir qualquer linha** da tabela do Caixa (uma de cada vez, incluindo a linha virtual de walk-in) para um **editor inline completo** da reserva (pratos + produtos + cobrança extra).
2. Trocar o *dropdown* de produtos por um **menu sempre visível** onde cada produto é um botão — **1 clique adiciona**, mais fácil de falar ("quer um pudim?" → clica) e de escolher.

Atende o papel `roles.almoco = "membro"` na operação do dia (Caixa, desktop).

## Escopo

**Incluído:**
- Expandir **qualquer linha** da tabela do Caixa para um editor inline da reserva, **apenas uma linha expandida por vez** em toda a tabela (incluindo a linha virtual de walk-in). Com uma expansão já aberta, abrir outra depende de a aberta estar suja ou pristina: se **pristina** (nenhuma alteração no rascunho), ela **fecha sozinha** e a nova abre (tratado como misclick); se **suja** (tem alteração não salva), a abertura é **recusada** — o sistema rola até a aberta e a destaca, forçando salvar/descartar explícito antes de trabalhar em outra (nunca descartar rascunho sujo silenciosamente).
- O editor inline edita **nome**, **contato**, **pratos**, **produtos** e **cobrança extra** da reserva (mesmos campos que a tela de reserva já edita).
- **Menu de produtos sempre visível** no editor: cada produto do evento (bebida e sobremesa) é um botão clicável. **1 clique adiciona quantidade 1**; cliques seguintes incrementam; um indicador mostra `×N`; um controle `−` reduz (e remove ao chegar a 0). Substitui o *dropdown* atual.
- Aplicar o menu de produtos sempre-visível **também na tela de reserva** do Reservador, refatorando o componente compartilhado `ReservaItemsEditor` (consistência entre Caixa e Reservador).
- Para uma **reserva existente**, as mudanças do editor inline são gravadas via **um botão "Salvar"** (uma única escrita no backend), permitindo montar/cancelar o pedido antes de confirmar.
- Para a **linha de walk-in**, o comportamento de criação atual permanece (botão "Adicionar" cria a reserva já presente), agora usando o mesmo menu de produtos 1-clique.
- Preview de "A pagar" ao vivo enquanto o editor está aberto (rascunho), antes de salvar.

**Excluído (não-objetivos):**
- **Nenhuma mudança de backend.** Acrescentar/editar reserva existente usa o `PATCH …/reservas/{id}` (`updateReserva`) que já existe e já substitui o payload inteiro recomputando capacidade de prato e `remaining` de produto atomicamente com audit; o walk-in usa o `POST …/reservas` (`createReserva`) que já existe. A janela de edição de 90 dias cobre o dia do evento e `reservationsOpen` não gateia edição (decisão 7 do backend).
- **Validação de unicidade de nome/contato** não é reescrita — o backend já a aplica no `PATCH` (409 em duplicata), com override via `force` (mesma prerrogativa do Caixa). A UI apenas expõe o caminho de override existente.
- **Split pelo caixa** (RSV-019..022, mordida `caixa-split`) — não muda.
- **Pagamentos** — a expansão de pagamento (`PaymentForm`) já existe e continua; ela apenas passa a ser mutuamente exclusiva com a expansão de edição (uma expansão por vez na tabela).
- **Realtime** já nasceu na `caixa-tabela`; esta mordida reusa o `onSnapshot` existente — não cria listener novo.
- **Mudança nas categorias de produto** (`bebida`/`sobremesa`) ou no CRUD de produtos — fora de escopo.
- **Mudar pratos para o formato de botão 1-clique** — o menu 1-clique vale para **produtos**; pratos continuam com seus seletores `(tipo, categoria, quantidade, observações)` no editor.

## Comportamento

- Quando o operador aciona "expandir" numa linha de reserva **e não há nenhuma expansão aberta**, o sistema deve abrir abaixo dela um editor inline com os pratos, produtos e cobrança extra **atuais** da reserva (semeados do snapshot).
- Quando o operador aciona "expandir" (ou "Pagamento") em outra linha **enquanto há uma expansão aberta e pristina** (sem nenhuma alteração no rascunho), o sistema deve fechar a pristina sem aviso e abrir a nova (misclick não custa nada).
- Quando o operador aciona "expandir" (ou "Pagamento") em outra linha **enquanto há uma expansão aberta e suja** (com alteração não salva), o sistema deve **recusar a abertura**, rolar a tela até a expansão aberta e destacá-la, sinalizando (pt-BR) que é preciso salvar ou descartar a expansão atual primeiro.
- Quando o operador aciona "expandir" enquanto a **mesma** linha já está expandida, o sistema deve fechar o editor (descartando o rascunho, no caso de reserva existente).
- Quando o operador clica num produto do menu sempre-visível, o sistema deve adicionar quantidade 1 desse produto ao pedido em rascunho; cliques adicionais no mesmo produto devem incrementar a quantidade; o botão deve exibir a quantidade atual (`×N`).
- Quando o operador aciona o controle `−` de um produto já adicionado, o sistema deve reduzir a quantidade em 1; ao chegar a 0, o produto sai do pedido.
- Quando o editor inline está aberto, o sistema deve exibir os campos de nome e contato semeados do snapshot, editáveis, junto com pratos/produtos/extra.
- Quando o editor inline está aberto, o sistema deve exibir um preview de "A pagar" refletindo o rascunho (itens + produtos + extra − pagamentos), antes de salvar.
- Quando o operador clica "Salvar" numa reserva existente, o sistema deve persistir a reserva via backend numa única operação (nome + contato + pratos + produtos + extra do rascunho) e fechar o editor; a tabela reflete a mudança ao vivo pelo snapshot.
- Quando a gravação falha por capacidade insuficiente (prato), produto indisponível, ou nome/contato em conflito com outra reserva, o sistema deve informar o erro e oferecer o caminho de override do Caixa (autoridade do dia, `force`), como já ocorre na criação/edição de reserva.
- Quando o operador esvazia o nome e tenta salvar, o sistema deve recusar (nome é obrigatório, regra do backend) com mensagem em pt-BR.
- Quando o operador está na linha de walk-in, o sistema deve manter o fluxo de criação atual (botão "Adicionar" cria a reserva já presente), usando o mesmo menu de produtos 1-clique.
- Quando o operador cancela/fecha o editor sem salvar (reserva existente), o sistema deve descartar o rascunho sem gravar nada — e só então outra linha pode ser expandida.
- Quando, na tela de reserva do Reservador, o usuário escolhe produtos, o sistema deve usar o mesmo menu sempre-visível 1-clique (comportamento de seleção idêntico ao do Caixa).

## Regras e restrições

- **Papel:** `roles.almoco = "membro"`, mesmo guard de toda tela do Almoço. Caixa é persona, não papel (BR-ACL-005). Sem novo papel.
- **Toda escrita passa pelo backend.** O cliente não escreve no Firestore; usar os endpoints existentes (`updateReserva` PATCH; `createReserva` POST). O `firestore.rules` continua deny-all para escrita.
- **Atomicidade preservada pelo backend.** A reconstrução do payload no cliente deve mandar o **estado completo** da reserva (itens + produtos + extra atuais do rascunho), porque o `PATCH` substitui o documento inteiro e recomputa deltas de capacidade/remaining num único `RunTransaction` com audit (AD-002). Não há mutação parcial cliente-side.
- **Quantidade mínima 1, inteiros** para itens de prato e produtos (regra já existente no editor).
- **Apenas uma expansão aberta por vez** em toda a tabela (edição ou pagamento, qualquer linha, incluindo walk-in). Com uma já aberta: se **pristina**, fecha sozinha e a nova abre; se **suja**, abrir outra é **recusado** (rola até a aberta e a destaca) — salvar/descartar a atual é pré-requisito.
- **Definição de "sujo" (dirty):** uma expansão de edição está suja quando algum campo do rascunho (nome, contato, pratos, produtos, cobrança extra) difere do estado semeado do snapshot; para a linha de walk-in, quando algum campo difere dos defaults vazios; uma expansão de pagamento está suja quando algum campo do `PaymentForm` foi preenchido/alterado. *Mecanismo de detecção é decisão do Architect.*
- **Override (force) é prerrogativa do Caixa** no dia: capacidade negativa de prato ou `remaining` de produto esgotado deve ser superável com aviso, espelhando o fluxo já existente de criação/edição de reserva (RSV-008, EVT-019). Mecanismo exato (mesmo `force` do payload) é decisão do Architect.
- **"A pagar" é derivado, não persistido (RSV-009).** O preview do rascunho recomputa client-side com `computeAPagarReserva` (já usado na página), enriquecendo `productItems` com `price` do produto carregado.
- **Desktop.** Caixa é desktop; a tela de reserva do Reservador é mobile-first — o menu de botões precisa funcionar bem nos dois (o componente é compartilhado).
- **Localização** CAD / ISO-8601 / 24h / pt-BR — invariante do projeto. Strings de UI em pt-BR.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Reserva sem produtos no evento (lista de produtos vazia) | Menu de produtos não aparece; editor mostra só pratos + extra |
| Operador adiciona produto, depois reduz a 0 com `−` | Produto sai do pedido; não vai para o payload |
| Salvar excede capacidade de prato (editou pratos) | Erro pt-BR + opção de override (force), como na tela de reserva |
| Editou nome/contato para um valor já usado por outra reserva | Backend rejeita (409); UI informa + opção de override (force) |
| Esvaziou o nome e tentou salvar | Recusado com mensagem pt-BR (nome obrigatório) |
| Produto ficou indisponível (`remaining` esgotado / deletado) entre abrir e salvar | Backend rejeita (404/409); UI informa; override quando aplicável |
| Snapshot atualiza a reserva (pagamento/edição de outro dispositivo) com o editor aberto | Decisão de design (Architect): rascunho local prevalece até salvar; ao salvar, o PATCH é sobre o id (last-write-wins do payload completo) — documentar o trade-off |
| Tenta abrir outra linha com uma expansão **suja** aberta | Abertura recusada; tela rola até a expansão aberta + destaque + aviso pt-BR; nada é descartado |
| Tenta abrir outra linha com uma expansão **pristina** aberta | A pristina fecha sozinha e a nova abre (tratado como misclick) |
| Reserva só-takeout | Pode receber produtos normalmente; "Chegou?" segue n/a (RSV-016) |
| Fechar editor sem salvar (reserva existente) | Rascunho descartado; nenhuma escrita |
| Mesma mudança na tela de reserva do Reservador | Menu 1-clique idêntico; criação/edição de reserva continua funcionando (smoke e2e — AD-023/L-001) |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| O painel inline edita só produtos ou a reserva toda? | **Reserva toda** (nome + contato + pratos + produtos + cobrança extra). |
| Como o clique controla a quantidade no menu de produtos? | **1 clique adiciona/incrementa; `−` reduz** (remove em 0). Badge `×N`. |
| Quando grava numa reserva existente? | **Botão "Salvar" → um único PATCH.** Permite montar/cancelar antes de confirmar. |
| O menu sempre-visível vale onde? | **Caixa + tela de reserva** — refatorar o `ReservaItemsEditor` compartilhado. |
| Precisa de backend novo? | **Não.** `updateReserva` (PATCH, substitui payload + recomputa) e `createReserva` (POST walk-in) já existem; janela de 90 dias cobre o dia; `reservationsOpen` não gateia edição. |
| Quantas expansões abertas ao mesmo tempo? | **Uma** em toda a tabela (edição ou pagamento), incluindo a linha de walk-in. |
| O que acontece ao tentar abrir outra com uma já aberta? | **Pristina** (sem alteração): fecha sozinha, abre a nova (misclick). **Suja**: recusa + scroll/destaque; salvar/descartar é pré-requisito. |
| O menu 1-clique vale para pratos também? | **Não** — só produtos. Pratos mantêm os seletores atuais. |
| Mobile? | Caixa é desktop, mas o componente é compartilhado com a tela de reserva (mobile-first) — precisa funcionar nos dois. |

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (Caixa / operação do dia / `roles.almoco`)
- [x] Fronteiras de escopo explícitas — o que entra (editor inline completo + menu 1-clique no Caixa e na reserva) e o que fica fora (backend, nome/contato, split, pagamentos, categorias)
- [x] Todas as ambiguidades resolvidas — 4 decisões coletadas do user; nenhuma questão aberta
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados (capacidade/override, indisponibilidade, concorrência de snapshot, exclusividade de expansão)
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada (Caixa desktop; componente compartilhado também serve a reserva mobile-first)
