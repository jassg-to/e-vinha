# Caixa e Operação do Dia — Almoço Fraterno

Prefixo: `BR-ALM-CXA`

---

## Sinal Cozinha ↔ Caixa em Tempo Real

**BR-ALM-CXA-001** — As visões da cozinha e do caixa DEVEM se comunicar em tempo real via listeners `onSnapshot` do Firestore. Mudanças feitas pela cozinha no celular aparecem instantaneamente na tela do caixa no desktop sem necessidade de atualizar a página.

**BR-ALM-CXA-002** — Os campos sincronizados em tempo real incluem: pools de walk-in (`tradicional_walkin_remaining`, `simples_walkin_remaining`, `vegan_walkin_remaining`), contagens de pratos restantes e `remaining` de produtos.

---

## Visão da Cozinha

**BR-ALM-CXA-003** — _(revisado 2026-06-10)_ O display de pratos da cozinha muda de semântica conforme o estado das pools:

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** O modo de **exibição** (véspera × dia) continua decidido pelas vagas `null` × abertas; a **fase de gate** é decidida pela data (EVT-012/013/019). A Cozinha no dia mostra também "Falta servir" por tipo = não chegaram (infantil conta ½) + vagas, com a legenda "não chegaram + vagas; infantil conta ½".

**Véspera do evento** (`tradicional_walkin_remaining IS NULL`) — conta **todas** as reservas, sem separar dine-in de takeout:
- Exibe a contagem `Σ quantidade × peso(categoria)` para cada combinação tipo × categoria (ex.: `3 vegana·adulto`, `4 vegana·takeout-completo`, `20 tradicional·adulto`)
- Exibe o total geral por tipo, somando todas as categorias (ex.: `vegana: 7`, `tradicional: 20`)
- `peso(categoria)` é o mesmo da capacidade (BR-ALM-EVT-009): `infantil → 0.5`, demais `→ 1.0` — contagens com infantil podem ser fracionárias

**Dia do evento** (pools alocadas) — é aqui que acontece a separação entre takeouts e dine-ins: a folha de takeout (BR-ALM-CXA-007 a 011) é usada no início do dia para separar todas as quantidades de takeout; o que sobra nas panelas serve o dine-in, incluindo walk-ins:
- Exibe por tipo: "não chegaram" = reservas dine-in com `checked_in_at = null`
- Exibe por tipo: vagas walk-in = pools editáveis diretamente pela cozinha

_(Antes desta revisão: a véspera exibia só as categorias dine-in — clarificado pela dona do domínio em 2026-06-10: a separação dine-in/takeout pertence ao modo dia.)_

**BR-ALM-CXA-004** — _(revisado 2026-06-10; escopo explicitado 2026-09-04)_ Reservas somente takeout não afetam as contagens **da cozinha** no **modo dia** ("não chegaram"). Nos totais da véspera elas contam normalmente (BR-ALM-CXA-003). Esta regra é sobre o contador da cozinha — **não implica** ausência de check-in na tela de caixa; toda reserva, inclusive só-takeout, tem controle de check-in acionável no caixa (BR-ALM-CXA-005).

_(Antes de 2026-09-04, o escopo "da cozinha" não estava explícito e a regra era lida, incorretamente, como justificativa para o caixa não oferecer check-in ao take-out — erro de planejamento corrigido a pedido da dona do domínio, `caixa-checkin-takeout`/AD-050.)_

---

## Tabela de Reservas do Caixa

**BR-ALM-CXA-005** — _(revisado 2026-09-04)_ A visão do caixa exibe uma tabela compacta, uma linha por reserva, otimizada para monitor desktop. Colunas: nome · Chegou? (checkbox refletindo `checked_in_at != null`) · resumo de itens · A pagar · indicadores de método de pagamento. O controle de check-in é exibido para **toda** reserva, sem exceção por categoria de item — o checkbox reflete chegada presencial **ou** retirada de take-out (BR-ALM-RSV-013 revisada). O rótulo da coluna continua sendo `Chegou?`, sem distinção textual entre os dois gestos.

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** A lista é completa: cada item (pratos, produtos, acréscimo avulso) em sua própria linha de texto que quebra, sem corte; a coluna A pagar mostra "Pago $X" quando há pagamento. Linha anônima mostra a idade relativa ("há 3 minutos") no lugar do nome, e ordena depois das nomeadas.

_(Antes desta revisão: reservas cujos itens eram todos de categoria takeout (`pote`, `takeout-completo`) exibiam um traço `—` no lugar do checkbox, sem controle algum. Erro de planejamento corrigido a pedido da dona do domínio, `caixa-checkin-takeout`/AD-050 — supersede a decisão registrada em `specs/archive/2026-06-09-caixa-tabela/Architect.md` §Riscos R2.)_

**BR-ALM-CXA-006** — _(revisado 2026-09-04)_ A tabela suporta três modos de interação mutuamente exclusivos — ativar um desativa os outros:

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** A busca com termo nunca casa a linha anônima (sem nome nem contato); com o termo vazio ela aparece. Ordenar por nome põe as anônimas no fim, entre si por criação.

| Modo | Comportamento |
|---|---|
| **Busca por nome ou telefone** | Filtra linhas em tempo real conforme o texto digitado; limpa filtros de status ativos. Termo só com dígitos (separadores ignorados) casa pelos dígitos do contato, qualquer que seja a formatação gravada ("555-1234" acha `+14165551234`); o texto do contato (ex.: `@maria`) também casa _(telefone-padrao-busca-final)_ |
| **Filtros de status** | [Todos] [Não pagos] [Não chegaram] — um clique para trocar de visão; limpa o campo de busca |
| **Ordenação por coluna** | Ordena as linhas visíveis sem limpar filtro ou busca ativos |

O chip **[Não chegaram]** lista toda reserva sem check-in — dine-in ou take-out — não apenas dine-in. Rótulo do chip inalterado; só o conjunto que ele abrange se ampliou.

_(Antes desta revisão, o filtro excluía reservas só-takeout do conjunto "não chegaram", em consequência de BR-ALM-RSV-016 (versão anterior). Corrigido junto com BR-ALM-CXA-005, mesma data e motivo.)_

> **Nota (vinculo-editavel-almoco-obrigatorio, P11):** a regra não muda, mas a proveniência do nome sim — `name` deixou de vir do documento da reserva e passou a ser a identidade resolvida da `Pessoa` vinculada, buscada por HTTP à parte com cache por `pessoaId` (`$lib/identidadeReservas.ts`), já que a tabela consome `onSnapshot` (`pessoaId` ao vivo, identidade com um refresh de defasagem aceito — BR-ALM-RSV-027). Busca e coluna continuam operando sobre esse `name`, agora derivado.

---

## Folha de Preparo de Takeout

**BR-ALM-CXA-007** — A folha de preparo de takeout é uma página de impressão listando todos os pedidos takeout do evento. Reservas somente presenciais NÃO aparecem na folha.

**BR-ALM-CXA-008** — O total de porções de marmita necessárias por tipo em todas as categorias takeout (`takeout-completo` e `pote` consomem marmita) aparece **inline no rótulo de cada coluna de tipo** da tabela principal, sem bloco nem linha dedicada de total _(2026-11-28, `reservas-anotacao-vagas`; antes era um bloco acima da tabela)_:
```
Tradicional ×X    Simples ×Y    Vegana ×Z
```
Sem nenhum pedido takeout os cabeçalhos mostram `×0`. Os rótulos continuam sendo cabeçalhos de coluna.

**BR-ALM-CXA-009** — O corpo é uma tabela com uma linha por reserva que contém pelo menos um item takeout, ordenada alfabeticamente por nome. As colunas são: **Nome** (com a anotação da reserva, quando houver, logo abaixo do nome, em texto menor e itálico, com as quebras de linha, como texto puro), **Contato**, **Tradicional**, **Simples**, **Vegana** (os três últimos com o total, BR-ALM-CXA-008). A anotação não faz reserva nenhuma entrar na folha (só entra quem tem item takeout, BR-ALM-CXA-007) e deixa mais alta só a linha dela.

**BR-ALM-CXA-010** — Cada célula na interseção de reserva × tipo de prato resume os itens takeout com o seguinte vocabulário:

| Conteúdo do item | Exibição na célula |
|---|---|
| N itens `takeout-completo` | `N completa` |
| N itens `pote` | `N só pote` |
| Múltiplas entradas na mesma célula | Unidas com ` + ` (ex.: `1 completa + 2 só pote`) |

_(2026-11-28: as linhas "com nota" saíram junto com a observação por prato, BR-ALM-RSV-003; a anotação da reserva aparece à parte, na célula Nome, BR-ALM-CXA-009.)_

**BR-ALM-CXA-011** — A folha DEVE incluir 5 linhas em branco no final para pedidos takeout aceitos no dia, **com a mesma altura de uma linha comum sem anotação**, na tela e na impressão. O estilo de impressão remove a navegação da aplicação da página impressa.

---

## Fundo de Caixa

**BR-ALM-CXA-012** — O evento armazena dois momentos de contagem física de dinheiro:
- `fundo_caixa_inicial` — contagem antes do início do evento (fundo de troco)
- `fundo_caixa_final` — contagem ao encerramento do evento

Ambos são do tipo `ContaDenominacoes`.

**BR-ALM-CXA-013** — `ContaDenominacoes` representa a contagem de cédulas e moedas canadenses por denominação:

| Campo | Denominação |
|---|---|
| `c100` | Nota de $100 |
| `c50` | Nota de $50 |
| `c20` | Nota de $20 |
| `c10` | Nota de $10 |
| `c5` | Nota de $5 |
| `c2` | Moeda de $2 |
| `c1` | Moeda de $1 |
| `c025` | Moeda de $0,25 |
| `c010` | Moeda de $0,10 |
| `c005` | Moeda de $0,05 |

**BR-ALM-CXA-014** — O total de uma `ContaDenominacoes` é calculado como:
```
total = c100×100 + c50×50 + c20×20 + c10×10 + c5×5
      + c2×2 + c1×1 + c025×0.25 + c010×0.10 + c005×0.05
```

**BR-ALM-CXA-015** — _(revisado 2026-06-15, AD-035)_ A fórmula da Diferença depende da opção `fundoFinalIncluiInicial` do evento:

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** A Diferença soma as compras de emergência: valor = esperado − Σ dinheiro + Σ compras (nas duas variantes). Com 0 compras o valor é idêntico ao de antes. Ver BR-ALM-CXA-028.

| Opção | Fórmula da Diferença | Contagens exigidas para disponibilidade |
|-------|----------------------|-----------------------------------------|
| **Não inclui** (`false`, **default**) | `total fundo_caixa_final − Σ dinheiro` | Apenas `fundo_caixa_final` |
| **Inclui** (`true`) | `(total fundo_caixa_final − total fundo_caixa_inicial) − Σ dinheiro` | `fundo_caixa_inicial` **e** `fundo_caixa_final` |

Onde `Σ dinheiro` = soma dos valores de pagamentos com `method = "dinheiro"` de todas as reservas do evento.

Quando a opção é "não inclui", o `fundo_caixa_inicial` continua registrável como controle de troco, mas não entra na fórmula e não é exigido para exibir a Diferença.

**BR-ALM-CXA-016** — Uma Diferença de $0,00 indica que o dinheiro físico corresponde exatamente aos pagamentos em dinheiro registrados, exibida com indicador visual positivo. Diferenças não-zero são sinalizadas visualmente para atenção do tesoureiro.

**BR-ALM-CXA-018** — _(adicionado 2026-06-15, AD-035)_ O evento armazena uma opção booleana `fundoFinalIncluiInicial` que declara se o fundo final inclui ou não o fundo inicial na gaveta:

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** A opção do fundo final não muda; a fórmula passa a somar as compras de emergência (CXA-015, CXA-028).

- **Default (`false` / ausente):** O fundo final **não inclui** o fundo inicial — o troco foi devolvido antes da contagem final. A Diferença é calculada como `total final − Σ dinheiro` e está disponível assim que o fundo final for contado.
- **Explícito `true`:** O fundo final **inclui** o fundo inicial na gaveta. A Diferença é calculada como `(total final − total inicial) − Σ dinheiro` e exige ambas as contagens.

A opção é persistida no evento com audit (via `PATCH /fundo-caixa`) e sincronizada em tempo real. Eventos existentes sem o campo são tratados como "não inclui" — sem migração de dados.

---

## Relatório Financeiro

Folha imprimível de conferência pós-evento (`/almoco/relatorio-financeiro`, grupo `(print)`, mesmo guard de papel da folha de takeout). Carga única (sem tempo real), botão Atualizar. Só leitura: sem audit.

**BR-ALM-CXA-019** — O relatório é a folha de um evento, escolhido num seletor que lista todos os eventos (inclusive antigos e futuros). Sem evento na URL, abre no evento mais recente com data até hoje (fuso de Toronto). Sem nenhum evento nessa condição, abre sem seleção e pede para escolher um no seletor, sem erro. A escolha fica em `?evento=<id>`. Acesso: qualquer valor de `roles.almoco` (BR-ACL-005).

**BR-ALM-CXA-020** — Os pagamentos aparecem em três seções fixas, nesta ordem: Dinheiro, Square, E-transfer. Cada pagamento registrado ocupa uma linha com Nome (identidade da `Pessoa`), Valor (CAD), Forma e uma caixa ✓ em branco para ticar à caneta. As linhas seguem ordem alfabética de nome (pt-BR; nomes iguais desempatam por reserva). Uma reserva com vários pagamentos na mesma forma gera uma linha por pagamento; com formas diferentes, uma linha em cada seção. Cada seção termina com o subtotal (soma e quantidade de pagamentos, "0 pagamentos", "1 pagamento", "N pagamentos"). Seção sem pagamento aparece com "nenhum pagamento" e subtotal $0.00. Depois das três seções vem o total geral recebido (soma dos subtotais, em centavos).

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** Linhas de reserva anônima aparecem como "Walk-in anônimo · HH:mm" (hora de criação, Toronto 24h) e ordenam depois dos nomeados.

**BR-ALM-CXA-021** — O topo da seção Dinheiro traz o bloco de fundo de caixa: fundo inicial, fundo final, Σ dinheiro e Diferença. Só exibe o que BR-ALM-CXA-015/018 já calculam, com as mesmas funções do Caixa, então o valor é idêntico ao da tela do Caixa. Contagem exigida e ausente aparece como "não contado" (nunca $0.00) e a Diferença fica indisponível. A Diferença usa símbolo e texto ("✓ Confere", "▲ Sobra", "▼ Falta", "⚠ Diferença indisponível"), legíveis em preto e branco. A Σ dinheiro é igual ao subtotal da seção Dinheiro.

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** O bloco de fundo ganha "+ Compras de emergência" (quando > 0) e a seção Dinheiro traz o bloco "Compras de emergência" (descrição, valor e total). O valor da Diferença é idêntico ao do Caixa.

**BR-ALM-CXA-022** — A seção Pendências fica no fim da folha, depois do total geral recebido. Lista, numa lista única em ordem alfabética, toda reserva com A pagar > 0 (mesmo critério do filtro "Não pagos", BR-ALM-CXA-006; A pagar vem do backend, BR-ALM-RSV-009), com Nome · Telefone · A pagar · Chegou? (Sim/Não, conforme o check-in) · ✓. Reservas quitadas ou com pagamento a mais (BR-ALM-RSV-010) não entram. O telefone fica em branco quando a `Pessoa` não tem contato. O total pendente é mostrado à parte e não entra no total geral recebido. Sem pendência: "nenhuma pendência" e total $0.00.

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** Pendências: nomeados primeiro (pt-BR), depois os anônimos por hora de criação.

**BR-ALM-CXA-023** — O cabeçalho identifica o evento (dd/MM/yyyy) e o momento de geração ("Gerado em dd/MM/yyyy HH:mm", Toronto, 24h), porque a folha reflete o estado no momento em que foi carregada. Na impressão somem a navegação, o seletor e os botões; o texto sai em preto sobre fundo branco. Reserva cuja `Pessoa` não resolve aparece com o placeholder de identidade ausente (BR-ALM-RSV-027) e o valor entra normalmente nos totais; o placeholder ordena antes dos nomes com letra. Reserva cancelada (hard delete) não aparece.

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** A carga do relatório inclui as compras de emergência, também no "Atualizar".

---

## Seleção de evento nas telas do Almoço

Caixa, Cozinha, Folha de takeout, Reservas de um evento e o atalho `/almoco/reservas` seguem a mesma regra de quais eventos oferecer e de qual abrir primeiro (`frontend/src/lib/eventoSelecao.ts`; o seletor é `SeletorEvento.svelte`). Só frontend: nenhuma consulta nova ao backend, e as escritas continuam sujeitas à janela de 90 dias (BR-ACL-014).

**BR-ALM-CXA-024** — Os **eventos oferecidos** no seletor são os de data a partir de hoje − 90 dias (fuso de Toronto), passados recentes e todos os futuros, em ordem cronológica. O **evento padrão** é o mais próximo de hoje entre os oferecidos, passado ou futuro; no empate de distância vence o futuro. Se nenhum evento está na janela, o padrão recua para o mais próximo de todos os cadastrados e entra no seletor como qualquer evento indicado fora da janela. Só não existe padrão quando não há nenhum evento cadastrado; as telas mostram "Nenhum evento cadastrado." e o atalho `/almoco/reservas` vai para a lista de eventos. É a mesma regra nas cinco telas; o relatório financeiro mantém a regra própria da BR-ALM-CXA-019.

**BR-ALM-CXA-025** — A escolha do evento fica em `?evento=<id>` e sobrevive a F5 e a link copiado (com sessão ativa). A abertura no padrão não escreve o parâmetro; só uma escolha explícita escreve. `?evento=` vazio equivale a sem parâmetro. Um id que existe abre mesmo fora da janela de 90 dias. Um id inexistente abre sem seleção, com "Evento não encontrado. Escolha um evento no seletor." e sem mensagem de erro. Recarregar (Caixa e Cozinha) e Atualizar (Folha) mantêm o evento selecionado. Os links do Caixa para a Folha de takeout e para o Relatório financeiro levam o evento selecionado, e a volta do "Dividir reserva" aberto pelo Caixa retorna ao Caixa no mesmo evento. Trocar de evento zera busca, filtro, ordenação e qualquer linha expandida do Caixa; nenhum dado de um evento aparece na tela de outro. No Caixa, a troca é recusada com "Salve ou descarte as alterações não salvas antes de trocar de evento." quando há edição, pagamento, walk-in (aberto ou recolhido) ou contagem do fundo de caixa não salvos (cada seção do fundo tem "Descartar"), e o seletor fica desabilitado durante uma gravação. Na Cozinha e nas Reservas a troca é bloqueada durante uma gravação em andamento.

**BR-ALM-CXA-026** — Quando o evento exibido não é o evento padrão, a tela mostra um aviso persistente: "Você está no evento de dd/MM/yyyy, não no evento mais próximo de hoje (dd/MM/yyyy)." Na Folha de takeout o aviso aparece só na tela e some na impressão, junto com o seletor. Nas Reservas há uma faixa única, com até duas frases e sem data repetida, que também carrega "Há reservas abertas para dd/MM/yyyy" (evento ativo, critério próprio) e "Este evento está muito longe…"; quando o evento ativo é o próprio padrão, a data dele aparece uma vez só, no link.

**BR-ALM-CXA-027** — Anotação da reserva no Caixa (BR-ALM-RSV-031): a linha da reserva mostra a anotação, quando não vazia, **em uma linha com reticências** na célula Nome, abaixo do nome e do contato; o texto completo, com as quebras, aparece ao passar o mouse (`title`) e na expansão de edição. Ela é **editável** na expansão de edição e no walk-in (campo logo depois da pessoa). Mudar a anotação conta como rascunho sujo: vale a recusa de trocar de evento ou de abrir outra expansão (BR-ALM-CXA-025) e o "Descartar".

> **Nota (lancamento-almoco, 2026-12-04, AD-080):** A linha anônima também mostra a anotação, como as demais.

---

## Localização

**BR-ALM-CXA-017** — O sistema usa as seguintes convenções para uso no Canadá:

| Elemento | Convenção |
|---|---|
| Moeda | Dólar canadense (CAD); ponto como separador decimal: `$25.00`, `$3.50` |
| Datas | ISO-8601: `YYYY-MM-DD` |
| Horas | Formato 24h: `HH:MM` |
| Dias e meses | Em português: `segunda-feira`, `janeiro`, etc. |

**BR-ALM-CXA-028** — _(adicionado 2026-12-04, lancamento-almoco, AD-080)_ **Compras de emergência.** O Caixa registra compras feitas com dinheiro do fundo durante o evento (descrição de 1 a 200 caracteres, valor > 0 em centavos CAD), em `eventos/{id}/compras`, ao vivo (`onSnapshot`) e dentro da janela de edição de 90 dias, como as reservas. Cada criação, edição (antes → depois) e remoção grava um audit na mesma transação. A soma entra na Diferença do fundo (CXA-015) e no Relatório financeiro (CXA-021). `DeleteEvento` remove as compras em cascata.
