# Analyst: Anotação da reserva, nova reserva vazia, vagas "N / M", busca nas Reservas e ajustes da folha de take-out

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Large (backend + frontend em várias telas: Reservas, Caixa, Divisão, Folha de takeout). É um hotfix: a dona pediu as três correções juntas para ir a produção logo depois da `reservas-ordenacao-salvar`.

Cinco correções pedidas pela dona do domínio depois de usar a tela de Reservas em produção (persona Reservador, papel `roles.almoco: "voluntario"`; o Caixa usa o mesmo papel):

1. **Vagas legíveis.** Os chips do topo ("Carne N", "Vegana N") mostram vagas **restantes**, e o número já desconta take-out e pote (peso 1). A própria dona leu os chips como "subtotal do que foi reservado" e achou que o take-out estava faltando. A conta está certa; o formato não diz o que o número significa. A dona prefere o estilo **"N / M vagas"** (restantes / capacidade), com destaque visual quando está acabando e quando acabou.
2. **Nova reserva abre vazia.** Hoje "Nova reserva" abre com 1 Simples·Adulto já marcado. A tela deve abrir sem nenhum prato marcado.
3. **Anotação da reserva (substitui a observação por prato).** Falta um texto livre da reserva inteira (ex.: "chega às 13h", "paga o da mãe também"). Ela **substitui** a observação por linha de prato, que nunca foi usada e não tem espaço na UI. Não há dado a preservar.
4. **Busca na lista de Reservas** por nome e por contato.
5. **Ajustes na Folha de takeout:** os totais por tipo vão inline nos rótulos das colunas da tabela principal, e as linhas em branco para preenchimento manual têm a mesma altura das linhas comuns.

## Escopo

**Incluído:**
- Formato "N / M vagas" dos chips de vagas, com três estados visuais (normal, acabando, esgotada): topo da lista de Reservas e da tela Nova reserva.
- Estado inicial da tela Nova reserva: nenhum prato marcado.
- Anotação da reserva: criar, editar, ver, copiar na divisão. Vale em Nova reserva, Edição, Divisão, card da lista, Caixa (linha, expansão de edição e walk-in) e Folha de takeout.
- Remoção da observação por prato em todo o sistema (modelo, API, telas, Folha de takeout, regras de negócio).
- Busca por nome e contato na lista de Reservas.
- Folha de takeout: totais por tipo inline no cabeçalho das colunas; altura uniforme das linhas em branco.

**Excluído (não-objetivos):**
- Mudar a conta das vagas restantes (pesos, take-out, infantil 0,5).
- Contagem nova de "pratos reservados" ou "take-out reservados" no topo.
- Chips do Caixa e da Cozinha (pools de walk-in e contadores da cozinha) e a listagem de eventos (`N / M vagas`, já nesse formato).
- Anotação na Cozinha e no Relatório financeiro.
- Busca pela anotação, busca em outras telas (o Caixa já tem a sua), busca no servidor.
- Migração ou preservação de observações por prato (não há dado a preservar).
- Permitir criar reserva sem pratos nem produtos (continua proibido, mesmo com anotação).

## Comportamento

### Vagas (chips)

- O chip mostra `Carne N / M vagas` e `Vegana N / M vagas`, onde N = vagas restantes e M = capacidade total do grupo no evento. Com M = 1, `1 / 1 vaga`.
- N fracionário (infantil pesa 0,5) mostra uma casa, com ponto canadense (`12.5 / 90 vagas`). M é sempre inteiro.
- **Normal:** restante acima de 10% da capacidade — estilo atual do chip.
- **Acabando:** restante maior que zero e até 10% da capacidade (inclusive) — o chip muda para um estilo de atenção (cor de aviso) e ganha a etiqueta "acabando".
- **Esgotada:** restante menor ou igual a zero — o chip muda para o estilo de alerta já usado hoje (cor de erro) e ganha a etiqueta "esgotada". Restante negativo (reserva forçada acima da capacidade) mostra o valor real com sinal de menos tipográfico: `Carne −3 / 90 vagas`.
- A mudança de estado não depende só de cor: a etiqueta de texto sempre acompanha.
- O chip continua só para leitura, e atualiza como hoje.

### Nova reserva vazia

- Quando o operador abre Nova reserva, nenhum prato e nenhum produto deve estar marcado, e o resumo mostra o estado vazio que já existe ("Nenhum item ainda…").
- "Criar reserva" continua desabilitado até haver pelo menos um prato ou produto (e a pessoa vinculada). Anotação sozinha não habilita.

### Anotação da reserva

- Cada reserva tem uma anotação: texto livre, opcional, de várias linhas, até 500 caracteres.
- Quando o operador cria uma reserva (Nova reserva ou walk-in do Caixa), pode preencher a anotação. Vazia é o padrão.
- Quando o operador edita uma reserva (tela de edição ou expansão de edição no Caixa), a anotação aparece preenchida com o valor atual e pode ser alterada ou apagada.
- Mudar a anotação conta como alteração não salva: liga o "sujo" da edição (Salvar/Descartar e a confirmação de saída da BR-ALM-RSV-030; as guardas de troca de evento do Caixa, BR-ALM-CXA-025).
- Salvar uma reserva em que só a anotação mudou grava a mudança, atualiza a data de "Atualizada" e a reserva sobe ao topo na ordem "Última atualização", como qualquer outra edição.
- Espaços e quebras de linha no começo e no fim são descartados ao gravar. Anotação só de espaços é gravada como vazia.
- Acima de 500 caracteres (depois do corte), o servidor recusa a gravação com "A anotação pode ter no máximo 500 caracteres." A tela impede digitar além do limite e mostra o contador.
- Quando o operador divide uma reserva com anotação, os dois lados nascem com a mesma anotação da original, editável em cada lado antes de confirmar.
- No card da lista de Reservas, a anotação aparece inteira (com as quebras de linha), quando não está vazia. Card sem anotação não muda de aparência.
- No Caixa, a anotação aparece na linha da reserva quando não está vazia, cortada em uma linha com reticências; o texto completo aparece ao passar o mouse e na expansão de edição. É editável na expansão de edição e no walk-in.
- Na Folha de takeout, a anotação aparece na célula Nome, logo abaixo do nome, em texto menor e itálico, quando não está vazia (a linha dessa reserva fica mais alta; as demais e as em branco não mudam). Só reservas que já aparecem na folha (com algum item take-out) a mostram; a anotação não faz reserva nenhuma entrar na folha.
- Reservas antigas se comportam como anotação vazia em todas as telas.
- A anotação é exibida como texto puro (nunca interpretada como HTML ou link).
- A gravação segue o mesmo caminho de auditoria das demais alterações de reserva (mutação + audit na mesma operação atômica, AD-002).

### Observação por prato (removida)

- A grade de pratos e o resumo não têm mais o botão "Obs." nem o campo de observação por linha, em nenhuma tela (Nova reserva, Edição, Divisão, Caixa).
- A Folha de takeout deixa de exibir texto de observação nas células: `takeout-completo` aparece como `N completa` (BR-ALM-CXA-010 perde as linhas "com nota"). A anotação da reserva é exibida à parte (acima).
- Dados antigos que ainda tenham o campo são ignorados e não geram erro; a próxima gravação da reserva não os reescreve.

### Folha de takeout: totais e linhas em branco

- Os totais de porções por tipo (BR-ALM-CXA-008) aparecem inline no rótulo de cada coluna da tabela principal: `Tradicional ×30`, `Simples ×12`, `Vegana ×5`. Não há linha dedicada de total, e o bloco solto acima da tabela sai. Os valores não mudam.
- As 5 linhas em branco do fim (BR-ALM-CXA-011) têm exatamente a mesma altura de uma linha preenchida, na tela e na impressão.
- Os rótulos continuam sendo cabeçalhos de coluna (Nome, Contato, Tradicional, Simples, Vegana, estes três com o total).

### Busca na lista de Reservas

- A tela de Reservas tem um campo de busca acima da lista, junto do seletor de ordem. Filtra no cliente, sem nova chamada ao servidor.
- A busca casa por **nome** e por **contato** (telefone ou usuário de WhatsApp). Ignora maiúsculas/minúsculas e acentos; casa por trecho em qualquer posição (ex.: "mar" acha "Maria" e "Omar").
- Para contato, o trecho digitado também casa só pelos dígitos: "416 555" acha "(416) 555-0142".
- Texto só de espaços equivale a busca vazia (lista completa). Vários termos separados por espaço: todos precisam casar, em qualquer ordem, no nome ou no contato.
- A ordem escolhida (Última atualização / Nome A–Z) continua valendo sobre o resultado filtrado.
- Sem resultado: estado vazio próprio "Nenhuma reserva encontrada para “texto”." com ação para limpar a busca. É distinto do "Nenhuma reserva" de evento sem reservas.
- O campo tem botão de limpar, rótulo acessível e alvo ≥44px.
- Trocar de evento limpa a busca. A busca não persiste entre visitas.
- Reservas que chegam, mudam ou saem pelo tempo real obedecem ao filtro atual: reserva nova que não casa não aparece; uma que passa a casar ou deixa de casar após edição entra ou sai conforme o filtro. Vale a decisão de "sem reordenação ao vivo" (Q4(b) da `reservas-ordenacao-salvar`) para a ordem; o filtro é reavaliado.
- Abrir uma reserva pela lista filtrada e voltar não mantém o texto digitado: a busca zera ao sair da tela.

## Regras e restrições

- O ator vem sempre do `pessoas.Principal` do middleware (`uid → pessoaId → pessoas/{id}.roles`), nunca do body.
- Permissão antes de qualquer I/O Firestore: as mesmas regras de criação, edição e divisão de reserva já existentes (`roles.almoco`), sem papel novo.
- Mutação que precisa de audit: batch/transaction atômico (AD-002). A anotação não cria um tipo de audit novo; vai na alteração de reserva que já existe.
- Pt-BR em toda a UI e mensagem de erro.
- Alvo de toque ≥44px em qualquer controle novo (convenção "Alvo tocável").
- Mobile-first na tela de Reservas; Caixa e Folha de takeout são desktop (docs/user-personas.md).
- A anotação não entra em nenhuma conta: vagas, pools de walk-in, valor a pagar, totais da folha, cozinha.

## Edge cases

| Cenário | Comportamento esperado |
|----------|------------------------|
| Restante 9 de capacidade 90 (10%) | Estado "acabando" |
| Restante 10 de 90 | Normal (10/90 > 10%) |
| Restante 0.5 de 90 | Acabando: `Carne 0.5 / 90 vagas` |
| Restante 0 | Esgotada: `Carne 0 / 90 vagas` |
| Restante −3 | Esgotada: `Carne −3 / 90 vagas` |
| Capacidade 0 (grupo não ofertado) | Esgotada: `0 / 0 vagas` |
| Nova reserva aberta e o operador só preenche a pessoa | "Criar reserva" desabilitado |
| Nova reserva só com anotação, sem itens | "Criar reserva" desabilitado |
| Anotação com 501 caracteres enviada direto à API | 400 com "A anotação pode ter no máximo 500 caracteres." Nada gravado |
| Anotação "   " | Gravada vazia; a reserva aparece sem anotação |
| Anotação com 500 caracteres + espaços nas pontas | Aceita (o limite conta depois do corte) |
| Edição: operador muda a anotação e aperta Voltar do navegador | Pergunta "Descartar alterações?", como qualquer outra mudança |
| Edição: operador muda a anotação e volta ao texto original | Deixa de estar sujo |
| Reserva antiga sem anotação gravada | Mostrada como vazia; salvar sem mudar nada não cria diferença |
| Divisão de reserva com anotação | Os dois lados nascem com a anotação; o operador pode editar cada um antes de confirmar |
| Divisão de reserva sem anotação | Os dois lados nascem vazios |
| Anotação com `<b>` ou URL | Aparece literalmente, como texto |
| Folha sem nenhum pedido take-out | Cabeçalhos `Tradicional ×0`, `Simples ×0`, `Vegana ×0` e as 5 linhas em branco, todas na mesma altura |
| Busca "joão" e nome "Joao" | Casa (acentos ignorados) |
| Busca "5550142" com contato "(416) 555-0142" | Casa pelos dígitos |
| Busca com contato vazio na reserva | Só o nome é considerado |
| Busca sem nenhum resultado | Estado vazio com "Limpar busca" |
| Busca ativa e uma reserva nova chega por tempo real que não casa | Não aparece na lista; reaparece ao limpar |
| Busca ativa e o operador troca de evento | Busca zerada |
| Dado antigo com observação por prato | Ignorado, sem erro |
| Reserva só dine-in com anotação | Não entra na Folha de takeout |
| Anotação longa (500 caracteres, várias linhas) no card | Card cresce e mostra tudo |

## Questões resolvidas

| Pergunta | Resposta |
|----------|----------|
| "Subtotais do topo não contam take-out": qual contador? | Os chips Carne/Vegana de vagas restantes. A conta está certa (take-out pesa 1). Após a primeira proposta ("N restantes / esgotada"), a dona preferiu o estilo "N / M vagas", com destaque em "acabando" (≤10%) e "esgotada" (Liz, 2026-11-28) |
| Restante negativo | Mostra o valor real (`−3 / 90 vagas`) em estilo esgotada (Liz, 2026-11-28; a proposta anterior era "esgotada (−3)") |
| Limiar de "acabando" | 10% da capacidade, inclusive (Liz, 2026-11-28) |
| Folha de takeout: totais e linhas em branco | Totais inline nos cabeçalhos das colunas (`Tradicional ×30`), sem linha dedicada; linhas em branco com a mesma altura das comuns (Liz, 2026-11-28). Já implementado no working tree antes da Fase 2 (`folha-takeout/+page.svelte` e uma asserção em `e2e/folha-takeout.test.ts`); o Architect só registra, o Coder não refaz |
| Observação por prato | Substituída pela anotação da reserva; nunca usada, sem dado a preservar (Liz, 2026-11-28) |
| Busca: onde e como | Lista de Reservas, nome e contato, no cliente (Liz, 2026-11-28). Detalhes (acento, dígitos, multi-termos, vazio, limpa ao trocar evento) confirmados; a busca zera ao sair da tela, inclusive ao voltar de uma reserva aberta pela lista (Liz, 2026-11-28) |
| Onde a anotação aparece além de criar/editar | Card da lista, Caixa, Folha de takeout. Fora: Cozinha (Liz, 2026-11-28) |
| Caixa: só ver ou editar a anotação | Ver e editar, inclusive no walk-in (Liz, 2026-11-28) |
| Card: anotação inteira ou trecho | Inteira (Liz, 2026-11-28) |
| Divisão com anotação | Copia para os dois lados, editável na tela de divisão (Liz, 2026-11-28) |
| Reserva vazia ou só com anotação pode ser criada | Não; mantém a exigência de pelo menos um prato ou produto (Liz, 2026-11-28) |
| Limite de tamanho | 500 caracteres, recusa no servidor com mensagem pt-BR (Liz, 2026-11-28) |
| Folha de takeout: onde fica a anotação | Na célula Nome, abaixo do nome, menor e em itálico (Liz, 2026-11-28) |
| Caixa: anotação na linha inteira ou cortada | Uma linha com reticências; completa no tooltip e na expansão (Liz, 2026-11-28) |
| Busca: "tempo real" na lista de Reservas | A lista não é realtime (carrega ao abrir). O filtro vale para as mudanças que ela recebe (pagamento, cancelamento, recarga após conflito); sem assinatura nova (Liz, 2026-11-28, na Fase 2) |
| Walk-in do Caixa também abria pré-preenchido? | Não, já abre vazio; só Nova reserva tinha o item padrão (lido no código) |

## Baseline git

Registrado no início da Fase 1. Não atualizar depois.

- **Branch:** develop
- **HEAD:** abf5f8364df21279c082b16811537ebb544dc6ec
- **Upstream:** origin/develop
- **Estado de sync:** em sync
- **Working tree:** limpa

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada
