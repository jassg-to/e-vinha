# Analyst: almoco-bugs (G2 — bugs restantes do almoço fraterno)

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Medium

Limpeza dos bugs residuais do módulo Almoço Fraterno (item G2 do ROADMAP), agora que
a operação está fechada. São sete defeitos pequenos e independentes que degradam a
experiência das personas **Caixa**, **Reservador** e **Cozinha** (folha de takeout). Nenhum
introduz padrão arquitetural novo; quase tudo é frontend. O agrupamento existe só por
conveniência de entrega — cada bug é resolvível isoladamente.

> Classificação na fronteira Small↔Medium: são 7 fixes ~atômicos, mas dois extrapolam
> "quick fix" — o de modo escuro (bug 4) precisa virar armadilha registrada, e o de tipo
> padrão (bug 6) é regra cross-cutting que toca um componente compartilhado usado em 3 telas.
> Por isso sobe para Medium.

## Escopo

**Incluído:**

1. **Totais de carne/vegana no topo de Reservas atualizam ao cancelar.** Na tela de listagem
   de reservas de um evento, o cabeçalho mostra "Carne / Vegana" restantes (`VagasRestantes`).
   Ao cancelar uma reserva, esses totais devem refletir a liberação imediatamente, sem refresh
   manual.
2. **Folha de takeout inclui telefone.** A folha de preparo de takeout (página de impressão)
   deve exibir o telefone de cada pedido.
3. **Listagem de reservas inclui telefone com link de WhatsApp.** A lista de reservas do evento
   deve mostrar o telefone com link clicável para WhatsApp, igual ao que já existe na tela do Caixa.
4. **Painel de Fundo de Caixa respeita modo claro/escuro.** Corrigir a ilegibilidade no modo
   escuro causada por cor de fundo fixa, e registrar como armadilha/invariante: a UI sempre
   respeita o tema (claro/escuro) escolhido pelo usuário; nunca cor fixa que ignora o tema.
5. **Novo pedido no Caixa nasce sem pratos.** A linha de "Novo pedido" (walk-in) no Caixa hoje
   vem pré-preenchida com 1 prato. Deve começar vazia.
6. **Tipo de prato padrão = simples; ordem sempre tradicional, simples, vegana.** O padrão atual
   do sistema é `tradicional`; deve ser `simples` (o mais comum). A ordem de exibição dos tipos
   nos seletores é sempre `tradicional, simples, vegana`, mas a opção pré-selecionada é `simples`.
7. **Botão da tela de Divisão volta para a origem correta.** Os botões de voltar/cancelar da tela
   de divisão devem retornar para o Caixa ou para Reservas conforme a origem da navegação. Essa
   origem já é transmitida (`?de=caixa`).

**Excluído (não-objetivos):**

- Tornar a tela de Reservas inteiramente realtime (`onSnapshot`). O bug 1 é resolvido com
  ressincronização pontual do evento após o cancelamento — a tela permanece não-realtime (carga
  sob demanda), como é hoje por decisão.
- Mudar a lógica de cálculo de `meat_remaining`/`vegan_remaining` no backend (BR-ALM-RSV-006/cancel).
  O backend já recalcula corretamente ao cancelar; o bug 1 é só de exibição no cliente.
- Adicionar link de WhatsApp na folha de takeout (é página de impressão; telefone vai como texto).
- Redesenho visual do painel de Fundo de Caixa além da correção de tokens de cor.
- Validação nova de telefone / heurística de país (já existe `guessE164`/`waMeUrl`).

## Comportamento

Declarativo — "Quando X acontece, o sistema deve Y."

- **Quando** o operador cancela uma reserva na tela de listagem de reservas do evento, **o sistema
  deve** atualizar os totais de "Carne" e "Vegana" exibidos no topo para refletir a capacidade
  liberada, sem exigir recarregar a página.
- **Quando** a folha de takeout é exibida/impressa, **o sistema deve** mostrar o telefone de cada
  pedido junto do nome.
- **Quando** a lista de reservas do evento é exibida, **o sistema deve** mostrar o telefone de cada
  reserva que possui contato; se o telefone permitir, **deve** oferecer link clicável para WhatsApp,
  com a mesma aparência/comportamento da tela do Caixa.
- **Quando** qualquer tela exibe o painel de Fundo de Caixa, **o sistema deve** renderizá-lo legível
  tanto no tema claro quanto no escuro, seguindo o tema ativo do usuário.
- **Quando** o operador abre a linha de "Novo pedido" walk-in no Caixa, **o sistema deve** apresentá-la
  sem nenhum prato pré-adicionado.
- **Quando** o operador adiciona um prato em qualquer seletor de itens, **o sistema deve** pré-selecionar
  o tipo `simples`, e **deve** listar os tipos na ordem `tradicional, simples, vegana`.
- **Quando** o operador chega à tela de Divisão e aciona voltar/cancelar (ou conclui a divisão),
  **o sistema deve** retorná-lo à tela de origem (Caixa se veio do Caixa; Reservas caso contrário).

## Regras e restrições

- A tela de Reservas continua não-realtime; o bug 1 é resolvido por refetch pontual do evento (ou
  dos totais) após o cancelamento bem-sucedido, não por listener.
- O telefone na listagem de reservas deve ser exibido **fora** do botão de navegação da linha (um
  `<a>` interativo não pode aninhar dentro de `<button>`). Seguir o padrão "irmãos, não aninhados"
  já adotado na tela (R1-W2) e no Caixa.
- Reutilizar `waMeUrl`/`guessE164` (`$lib/phone`) e o tratamento de contato ausente já existentes —
  não duplicar heurística.
- A correção de modo escuro do Fundo de Caixa deve trocar os tokens `--md-sys-color-*` (não definidos
  no projeto) pelos tokens canônicos `--m3c-*` definidos em `tokens.css`, que adaptam ao tema.
  Nenhuma cor de fundo/texto pode ser hardcoded de forma a ignorar o tema.
- O bug 6 toca um componente compartilhado (`ReservaItemsEditor`) usado em 3 fluxos (Caixa walk-in,
  Nova reserva, edição de reserva). A regra "ordem fixa, padrão simples" vale uniformemente em todos
  os pontos onde o tipo é escolhido ou semeado.
- Impedir que um pedido walk-in vazio (sem pratos e sem produtos) seja submetido — o início vazio
  (bug 5) não pode abrir caminho para criar reserva sem substância. O backend rejeita; a UI deve
  desabilitar "Adicionar" coerentemente (paridade com o gate `items.length === 0 && productItems.length === 0`
  já usado em Nova reserva/edição).
- Strings de UI permanecem em pt-BR.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Cancelar reserva quando há banner de "evento ativo" ou estado de erro | Totais do topo atualizam normalmente; demais estados intactos |
| Reserva sem contato na listagem | Não exibir telefone nem link (sem placeholder) |
| Telefone presente mas não conversível para E.164/WhatsApp | Exibir telefone como texto simples, sem link (igual Caixa) |
| Folha de takeout com pedido sem telefone | Célula de telefone vazia |
| Walk-in iniciado vazio, operador digita nome e tenta adicionar sem pratos/produtos | "Adicionar" permanece desabilitado até haver ao menos 1 prato ou produto |
| Tipo padrão `simples` quando capacidade de carne esgotada | Sem mudança de comportamento de capacidade; padrão é só pré-seleção de UI |
| Chegar à Divisão sem `?de=caixa` (origem Reservas) | Voltar/cancelar/concluir retornam a Reservas |
| Divisão concluída vinda do Caixa | Retorna ao Caixa (já correto hoje); botões voltar/cancelar passam a respeitar a mesma origem |

## Questões resolvidas

> Confirmadas pelo user em 2026-06-16 ("Sim concordo com todas as sugestões").

| Pergunta | Resposta |
|---|---|
| Bug 5 aplica-se também à tela "Nova reserva" (que também semeia 1 prato)? | **Não** — só o Caixa (walk-in). "Nova reserva" permanece como está. |
| Telefone na folha de takeout: link ou texto? | **Texto simples** (é folha de impressão; link não serve no papel). |
| Telefone na listagem de reservas muda o layout da linha? | Adicionado como elemento irmão do botão de navegação; pode alterar levemente a altura/disposição da linha. |
| Bug 1: refetch do evento ou tornar a página realtime? | **Refetch pontual** após cancelar; página continua não-realtime. |
| Bug 6: a regra "ordem tradicional/simples/vegana + padrão simples" vale em todos os seletores? | **Sim**, uniformemente nos 3 fluxos que usam `ReservaItemsEditor` e em seeds de item. |

## Checklist do Analyst

- [x] Objetivo amarrado a papéis/necessidades específicas (Caixa, Reservador, Cozinha)
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — 5 interpretações confirmadas pelo user (2026-06-16)
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada (Caixa/folha-takeout = desktop; Reservas/divisão = mobile-first)
