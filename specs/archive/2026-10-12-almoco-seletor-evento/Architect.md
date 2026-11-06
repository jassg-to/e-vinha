# Architect: Seletor de evento nas telas do Almoço

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

**Verificação de entrada (Fase 1).** `Analyst.md` está aprovado (S1–S5 confirmadas pela Liz em 2026-10-12) e coerente com `Delta.md`. O Delta lista em MODIFICADO todas as mudanças de padrão (Caixa, Cozinha, Folha, `/almoco/reservas`, links do Caixa, volta do Dividir, Recarregar/Atualizar). Em REMOVIDO, a regra "próximo evento" deixa de ser o padrão. Não há questão de produto em aberto no Analyst. As duas perguntas novas desta fase estão em *Riscos* (Q-A1 e Q-A2).

**Design: só frontend. Um módulo puro único para a regra, um componente único para o seletor e o aviso, e quatro telas que só orquestram.** Não há endpoint novo nem mudança de backend, rules, índices, CORS ou env.

### 1. Regra única: `frontend/src/lib/eventoSelecao.ts` (puro, sem Svelte, sem API)

É a única fonte da regra de lista, padrão e aviso, como pede o Analyst ("Não pode haver duas versões que divirjam"). As quatro telas e `/almoco/reservas` importam deste módulo. Nenhuma tela filtra ou ordena eventos por conta própria. Segue o padrão de `$lib/pessoasAcesso.ts` (helper compartilhado em vez de lógica inline, frontend-svelte.md §1, AD-043). `hojeISO` é sempre injetado (as telas passam `todayTorontoISO()`), o que deixa o Vitest determinístico. Fica dentro do coverage de `src/lib/**` (testing.md §6).

- **Janela.** `EDIT_WINDOW_DAYS` passa a ser exportado por `$lib/format.ts` (hoje é `const` privado), e o módulo importa de lá. Assim existe uma só constante 90 no frontend, a mesma de `isEventoEditavel`. O espelho no backend (`editWindowDays` em `backend/internal/almoco/service.go`) não muda.
- `somarDiasISO(iso: string, dias: number): string`: aritmética em UTC sobre `YYYY-MM-DD` (mesma técnica de `editWindowFloorISO` em `format.ts`, sem `new Date(iso)` local, sem efeito de DST).
- `distanciaDias(aISO, bISO): number`: diferença absoluta em dias inteiros, via `Date.UTC`.
- `eventosOferecidos(eventos, hojeISO): Evento[]`: `date >= somarDiasISO(hojeISO, -EDIT_WINDOW_DAYS)`, em **ordem cronológica crescente** (o Analyst pede ordem cronológica; o relatório financeiro usa `date desc` e não muda). Desempate estável por `id`.
- `eventoMaisProximo(eventos, hojeISO): Evento | null`: o **evento padrão** do Analyst. Entre os oferecidos, a menor `distanciaDias`. Empate: vence `date > hojeISO` (o futuro). Desempate final por `id`, para a saída ser determinística mesmo com dados ruins. **Recuo:** sem nenhum oferecido, aplica a mesma regra sobre **todos** os eventos. `null` só com a lista vazia. O nome é diferente de `eventoPadrao` de `$lib/relatorioFinanceiro` de propósito: as duas regras são diferentes (o relatório usa "mais recente <= hoje", BR-ALM-CXA-019) e não podem ser confundidas num import.
- `resolverSelecao(eventos, hojeISO, idIndicado: string | null): Selecao`, com `Selecao = { estado: "sem-eventos" } | { estado: "nao-encontrado"; padrao: Evento } | { estado: "ok"; evento: Evento; padrao: Evento }`. `idIndicado` `null` ou `""` cai no padrão (`?evento=` vazio = sem parâmetro). Um id que existe na lista é aberto mesmo fora da janela (S3). Um id que não existe dá `nao-encontrado`, sem erro. Uma lista vazia dá `sem-eventos`. Com eventos, `padrao` nunca é `null` por causa do recuo. Por isso não existe o estado "há eventos mas não há padrão".
- `opcoesSeletor(eventos, hojeISO, selecionadoId: string | null): Evento[]`: oferecidos ∪ {padrão} ∪ {selecionado, se existir na lista}, sem duplicata, em ordem cronológica. O padrão entra explicitamente para cobrir o recuo (S2: "Ele entra no seletor como qualquer evento indicado fora da janela").
- `textoAvisoNaoPadrao(selecionado: Evento | null, padrao: Evento | null): string | null`: `null` sem seleção ou quando `selecionado.id === padrao.id`. Fora isso devolve `"Você está no evento de dd/MM/yyyy, não no evento mais próximo de hoje (dd/MM/yyyy)."`, e sem padrão `"Você está no evento de dd/MM/yyyy."` (caso inalcançável hoje por causa do recuo, mas a função é total). As datas usam `formatDateBR`.
- Strings fixas exportadas, para as telas lerem do mesmo lugar (o e2e repete os literais, ver §Smoke): `MSG_EVENTO_NAO_ENCONTRADO = "Evento não encontrado. Escolha um evento no seletor."`, `MSG_SEM_EVENTOS = "Nenhum evento cadastrado."`, `MSG_TROCA_RECUSADA = "Salve ou descarte as alterações não salvas antes de trocar de evento."` (R3-N3: a recusa também vale para o walk-in recolhido e para o fundo de caixa, que não são uma "edição aberta"), `MSG_ERRO_EVENTOS = "Não foi possível carregar os eventos. Recarregue a página."` (R1-B3: estado de falha do `listEventos` no mount do Caixa e da Cozinha).

### 1b. Troca de listeners: `frontend/src/lib/realtime/assinaturaEvento.ts` (R1-B1, resposta ao Risco R1)

Helper puro (não importa `firebase/*`; recebe as funções de assinatura prontas), usado pelo Caixa e pela Cozinha. Centraliza as duas garantias de "nenhum dado de um evento chega depois da troca", que antes ficariam duplicadas em 6 callbacks por página e sem teste unitário:

- `criarAssinaturaPorEvento()` devolve `{ trocar, encerrar }`.
- `trocar(iniciar: (vivo: () => boolean) => Array<() => void>): () => boolean`, em ordem estrita: (1) chama todos os `unsubscribe` guardados da troca anterior; (2) incrementa a geração interna; (3) cria `vivo = () => minha === geracao`; (4) chama `iniciar(vivo)`, guarda os `unsubscribe` que ele devolve e devolve `vivo`. A página embrulha **todo** callback (`onData` e `onError` dos três `subscribe*`) com `if (!vivo()) return;` e usa o mesmo `vivo` para guardar o `finally`/`catch` de `semearIdentidades` (Caixa).
- `encerrar()`: chama os `unsubscribe` guardados e incrementa a geração (todo `vivo` antigo passa a `false`). Vai no `onDestroy`.
- Ids que chegam a `trocar` já foram validados contra a lista de eventos (`resolverSelecao` ou escolha no seletor), então `doc(db, "eventos", id)` nunca recebe um id com `/` vindo da URL.
- `assinaturaEvento.test.ts` (Vitest, `vi.fn` como `subscribe*`, sem mock de Firestore): os `unsubscribe` da troca anterior são chamados **antes** de `iniciar` da nova (ordem verificada); o `vivo` anterior vira `false` depois de `trocar` e depois de `encerrar`; o `vivo` atual fica `true`; `encerrar` sem troca prévia não lança; duas trocas seguidas deixam só os `unsubscribe` da última guardados.

Por que adotar (o arquiteto deixou a escolha para o Critic): o e2e não consegue provar a camada (b). Cada listener substitui `reservasRaw` inteiro, então quem chega por último ganha e um listener vazado só aparece por um instante (ver §Smoke, passo 3). O Vitest do helper é a trava determinística da ordem "encerra antes de assinar" (Analyst §Regras) e da guarda de geração. O custo é um arquivo de ~40 linhas, dentro do coverage de `src/lib/**`.

### 2. Componente único: `frontend/src/lib/components/SeletorEvento.svelte`

Renderiza o `<label>` "Evento" e um `<select>` nativo. Logo abaixo, quando `aviso` não é `null`, mostra uma faixa de aviso persistente (`role="status"`, ícone `info`, tokens `--m3c-secondary-container`, sem hex). Props: `opcoes: Evento[]`, `selecionadoId: string | null`, `aviso: string | null`, `disabled?: boolean`, `onescolher: (id: string) => boolean | void`.

- **`<select>` nativo** em vez de menu m3-svelte: no celular (Cozinha, Reservas) abre o picker do sistema, que é o controle mais usável e já acessível. `min-height: 44px` (frontend-svelte.md §8). Ocupa a largura disponível no celular (`width: 100%` até um `max-width`), para caber na Cozinha.
- **Opção-placeholder obrigatória** `<option value="" disabled>Escolha um evento</option>`, como no relatório (R1-B1 daquela spec): sem seleção, o navegador mostraria o primeiro evento como escolhido, e escolher justamente esse não dispararia `change`.
- **Troca recusada reverte o `<select>`.** O `value={selecionadoId ?? ""}` é só de ida. Quando a tela recusa a troca, o estado não muda, o Svelte não reescreve o DOM e o `<select>` ficaria mostrando o evento recusado. Por isso o `onchange` do componente chama `onescolher(id)` e, se a resposta for `false`, faz `e.currentTarget.value = selecionadoId ?? ""`. Essa é a única lógica do componente. Ele não sabe de URL, de navegação nem de listener.
- Classe raiz `seletor-evento`, usada pela Folha para esconder o componente na impressão (o aviso fica dentro dele, então some junto, S5).
- Fica num componente porque as quatro telas precisam do mesmo markup, do mesmo placeholder, do mesmo aviso e do mesmo revert. Quatro cópias divergiriam.

### 3. Fonte da verdade da seleção e a URL

Vale para Caixa, Cozinha e Folha, com o mesmo molde do relatório financeiro (frontend-svelte.md §1, "Grupo (print)", segundo uso):

- O `?evento=` é lido **uma vez** no `onMount`, com `new URLSearchParams(window.location.search).get("evento") || null` (`""` vira `null`). Daí em diante, a fonte da verdade é o estado local `eventoId`.
- A troca chama `replaceState(\`?evento=${encodeURIComponent(id)}\`, {})` de `$app/navigation` **só a partir do handler** `onescolher` (em DEV, `replaceState` lança "before router is initialized" se for chamado cedo, e não roda em SSR/build). `replaceState` **não atualiza `page.url`**. Logo, "Recarregar", "Atualizar" e os links nunca re-derivam o evento de `page.url`/`$page.url`, sempre de `eventoId`.
- A abertura no padrão **não** escreve `?evento=` na URL. Só uma escolha explícita escreve. Um F5 sem parâmetro recalcula o padrão, o que é o comportamento do hub ("cada tela cai no padrão"). O `toHaveURL(/\/almoco\/cozinha/)` dos smokes atuais continua valendo.
- `replaceState` (e não `pushState`) porque o "voltar" do navegador deve sair da tela, não percorrer escolhas. O Analyst só pede histórico nas Reservas, que trocam por navegação (item 7).
- **`selecionadoId` só aponta para evento resolvido (R1-W1).** O `selecionadoId` passado ao `SeletorEvento` e o `eventoId` usado nos `href` são sempre o id de um evento presente em `eventos`, ou `null`. Em Caixa e Cozinha, `resolverSelecao` = `nao-encontrado` deixa `eventoId = null` (o id inválido da URL é descartado, os links ficam sem `?evento` e o `<select>` mostra o placeholder; com `value="nao-existe"` o navegador não mostraria opção nenhuma). Na Folha, o `eventoId` em estado pode guardar o id da URL até a primeira carga (molde do relatório), mas o componente recebe `evento?.id ?? null`, o evento derivado da lista.
- **Escolher a partir de um estado sem seleção.** `escolherEvento` bem-sucedido sempre leva `estadoSelecao` para `"ok"` (Caixa e Cozinha). Sem isso, escolher um evento a partir de `nao-encontrado` ligaria os listeners e continuaria mostrando o `EmptyState`.
- `listEventos` é chamado **uma vez** no mount. Ele devolve todos os eventos sem janela (verificado na spec do relatório), então a lista do seletor, o padrão e o evento indicado saem da mesma resposta. Nenhuma consulta nova ao backend (Analyst §Regras). O padrão é calculado no mount e não é recalculado na troca. Uma tela aberta na virada da meia-noite mantém o padrão da abertura, o que basta.

### 4. Caixa (`(app)/almoco/caixa/+page.svelte`)

**Estado novo:** `eventos: Evento[]` (da carga inicial), `eventoId: string | null`, `padrao: Evento | null`, `estadoSelecao: "carregando" | "erro" | "sem-eventos" | "nao-encontrado" | "ok"`. Derivados: `opcoes = opcoesSeletor(eventos, hoje, eventoId)` e `aviso = textoAvisoNaoPadrao(eventoSelecionado, padrao)`. `eventoSelecionado` sai de `evento` (snapshot) quando `evento?.id === eventoId`, senão de `eventos`.

**Mount:** `listEventos` → `resolverSelecao(eventos, hoje, idDaUrl)`. Com `ok`, chama `ativarEvento(id)`. Com `sem-eventos` ou `nao-encontrado` (este com `eventoId = null`, §3), destrava os dois flags de carregamento, como o ramo atual "sem evento próximo" (R2-B5 da P11), senão a tela fica presa em "Carregando…". **Falha de `listEventos` (R1-B3):** snackbar com a mensagem (como hoje), `estadoSelecao = "erro"` e os dois flags destravados. Sem o estado `erro`, a tela ficaria em `carregando` para sempre (regressão do R2-B5).

**`ativarEvento(id)`: a troca, em ordem estrita.** É a única função que liga listeners. O mount, a troca e o Recarregar passam por ela. A página guarda `const assinatura = criarAssinaturaPorEvento()` (§1b) e chama `assinatura.encerrar()` no `onDestroy`, no lugar dos três `unsubscribe?.()` de hoje.
1. Zera o estado do evento anterior: `reservasRaw = []`, `produtos = []`, `evento = eventos.find(id) ?? null` (semente da lista, como hoje com `proximo`; o snapshot sobrescreve), `erroListener = false` (edge case: o banner de erro do evento anterior some), `snapshotChegou = false`, `semeaduraChegou = false`, `fundoSujo = false`, `fundoSalvando = false` (R1-N1: os `bind:` do `FundoCaixaPanel` guardam o último valor escrito por uma instância já desmontada; a instância nova reescreve no primeiro `$effect`).
2. Zera a interação se `resetInteracao` (Analyst: "busca, filtro de status, ordenação e qualquer linha expandida limpa voltam ao estado inicial"): `busca = ""`, `statusFiltro = "todos"`, `ordenacao = null`, `fecharExpansao()`, `resetWalkIn()`, `walkInOverrideMotivo = null`, `pagamentoSujo = false`.
3. `const vivo = assinatura.trocar((vivo) => [subscribeReservas(id, …), subscribeEvento(id, …), subscribeProdutos(id, …)])`. O helper encerra os três listeners anteriores **antes** de chamar `iniciar` (Analyst: "os listeners do evento anterior são encerrados antes dos do novo"). Cada callback (`onData` e `onError` dos três) começa com `if (!vivo()) return;`. O `unsubscribe` do Firestore já silencia o observer, e a guarda torna a garantia local e testada no Vitest do helper, sem depender do SDK.
4. `semearIdentidades(id, vivo)`: só aplica `semeaduraChegou = true` e o snackbar de erro quando `vivo()`. O merge em `identidades` pode ser aplicado mesmo de uma geração antiga, porque o cache é indexado por `pessoaId` e a identidade de uma Pessoa não depende do evento. Não há vazamento, e o cache segue quente entre eventos.

O cache `identidades`, `idsRequisitados` e os timers de retry **não** são zerados na troca, pelo mesmo motivo: são por Pessoa, não por evento.

**`escolherEvento(id): boolean`** (o `onescolher` do seletor):
- `id === eventoId` → `true`, nada a fazer.
- **Gravação em voo** (`salvandoEdicao || salvandoWalkIn || emAndamento.size > 0 || fundoSalvando`) → o seletor já está `disabled` nesse estado (defesa em profundidade; Q-A2 = (a), Liz 2026-10-12). Se mesmo assim chegar, devolve `false`.
- **Rascunho sujo** (`expansaoAbertaSuja() || walkInSujo() || fundoSujo`; Q-A1 = (a), Liz 2026-10-12) → snackbar `MSG_TROCA_RECUSADA` (severity `warning`), rola e destaca a expansão aberta como `tentarAbrir` já faz (quando o sujo é só o walk-in recolhido, rola até a linha `.tr-walkin`; quando é só o fundo, até o `.fundo-caixa-wrapper`) e devolve `false`. O seletor reverte (item 2).
  - **`walkInSujo()` (R2-B1).** `expansaoAbertaSuja()` só olha o walk-in quando `expansao?.tipo === "walkin"`. Mas recolher o walk-in (segundo clique em "+ Novo pedido", caso 2 do `tentarAbrir`) chama `fecharExpansao()`, que zera só os campos `ed*`: `wiNome`, `wiItems`, `wiPessoaId` etc. continuam no estado, e o botão da linha permanente passa a mostrar o `wiNome` digitado. Com a guarda só em `expansaoAbertaSuja()`, a troca seria aceita e o `resetWalkIn()` da etapa 2 de `ativarEvento` descartaria esse rascunho em silêncio, contra o Analyst ("walk-in com alterações não salvas … recusar a troca"). A correção extrai o ramo walk-in de `expansaoAbertaSuja()` para `walkInSujo()` (`reservaDraftDirty(wi…, SEED_WALKIN_VAZIO) || rascunhoIdentidadeSujo(wiNome, wiContato)`), que `expansaoAbertaSuja()` passa a chamar no ramo walk-in, e a guarda da troca o chama também com a expansão recolhida. O comportamento do `tentarAbrir` não muda.
- Fora isso: `eventoId = id`, `estadoSelecao = "ok"`, `replaceState(...)`, `ativarEvento(id, { resetInteracao: true })`, `true`.

**Remontagem dos filhos por evento:** o bloco do conteúdo (tabela + `FundoCaixaPanel`) fica dentro de `{#key eventoId}`. `FundoCaixaPanel`, `PaymentForm`, `ReservaItemsEditor` e `PessoaPicker` têm estado interno (rascunho de contagem, `iniHasEdits`, formulário de pagamento). Sem remontar, o rascunho de contagem do fundo de um evento sobreviveria e poderia ser salvo no outro: `FundoCaixaPanel` só re-semeia quando não está sujo (R5 dele). O `{#key}` garante que nenhum estado de componente atravessa a troca. É o mesmo princípio do `{#if}` de montar/desmontar que a tabela já usa (R2-B2).

**`FundoCaixaPanel` ganha duas props `$bindable`, só de leitura para o pai:** `sujo` (`iniHasEdits || finalHasEdits`) e `salvando` (`salvandoInicial || salvandoFinal || salvandoFlag`). O pai usa as duas só na guarda da troca. **Botão "Descartar" por seção (R3-D1 = (a), Liz 2026-10-13).** Hoje o rascunho do fundo não tem descarte: `iniHasEdits`/`finalHasEdits` só voltam a `false` ao salvar, e digitar de novo o valor original não limpa o sujo. Com Q-A1 = (a), a operadora ficaria presa entre salvar uma contagem indesejada e apertar F5. Cada seção (inicial e final) ganha um botão `variant="text"` "Descartar" no `.secao-footer`, ao lado de "Salvar …". Ele só aparece com a seção suja (`iniHasEdits` / `finalHasEdits`) e fica `disabled` durante `salvandoInicial || salvandoFinal`. Ao clicar, re-semeia o rascunho a partir do valor salvo (`evento?.fundoCaixaX ?? ZEROS`, o mesmo seed do `$effect` R5) e zera o flag de sujo da seção, o que também zera a prop `sujo` e libera a troca. Sem chamada de API e sem snackbar. Nada mais muda no painel.

**Recarregar:** `if (!eventoId) return;` → `await refreshToken()` → `if (!eventoId) return;` → `ativarEvento(eventoId, { resetInteracao: false })`, sem zerar busca e filtro: o Recarregar reconecta e não "troca". Por isso a etapa 2 fica fora do caminho do Recarregar. **O `eventoId` é lido depois do `await`, nunca capturado antes (R1-B2):** o seletor continua habilitado durante o `refreshToken()`; se o operador trocar de evento nesse meio-tempo, um id capturado antes religaria os listeners do evento **anterior**, com o seletor mostrando o novo e as escritas (que leem `evento.id`) indo para o anterior. Lido depois, o pior caso é reativar o evento atual duas vezes, o que é inofensivo. Falha do `refreshToken` → snackbar e destrava os flags, como hoje.

**Estados de tela:**
- `carregando` → `LoadingFeedback` (como hoje).
- `erro` → `EmptyState` com título `MSG_ERRO_EVENTOS` (ícone `error`). O seletor fica sem opções (só o placeholder).
- `sem-eventos` → `EmptyState` com título `MSG_SEM_EVENTOS` (substitui "Sem evento próximo").
- `nao-encontrado` → seletor com o placeholder + `EmptyState` com `MSG_EVENTO_NAO_ENCONTRADO` (ícone `event_busy`). Sem snackbar de erro.
- `ok` → seletor + aviso + conteúdo atual.

O seletor fica numa faixa própria logo abaixo do `PageHeader`, acima do banner de erro do listener, **fora** do `{#if carregando}` (fica visível durante a carga de um evento novo). Nota (R1-N2): como `ativarEvento` zera `snapshotChegou`, o `{#if carregando}` já desmonta tabela e painel na troca. O `{#key eventoId}` continua como defesa explícita, para a garantia não depender do flag de carregamento. O `PageHeader` mantém as pools e os links. O `evento-badge` (data crua `YYYY-MM-DD`) sai, porque o seletor já mostra a data. Nenhum e2e lê `.evento-badge` (verificado com grep).

**Links:** os `href` de "Folha de takeout" e "Relatório financeiro" passam a ser derivados: com `eventoId`, `/almoco/folha-takeout?evento=${encodeURIComponent(eventoId)}` e `/almoco/relatorio-financeiro?evento=…`; sem `eventoId`, o `href` atual sem parâmetro. O relatório já lê `?evento` no mount e lista todos os eventos, então qualquer evento do Caixa existe lá. O comentário "Sem ?evento" acima do link é atualizado. "Dividir reserva" já leva o evento no caminho (`/almoco/eventos/${evento.id}/…?de=caixa`) e não muda. Passa a usar `eventoId` em vez de `evento!.id`, para usar uma fonte só.

### 5. Dividir (`…/[reservaId]/dividir/+page.svelte`)

Com `deCaixa`, `voltarHref` vira `/almoco/caixa?evento=${encodeURIComponent(eventoId)}`. O `eventoId` já está no caminho, então não precisa de parâmetro novo. O `goto` de sucesso (linha 312), que hoje repete a expressão, passa a usar `voltarHref`. Assim salvar e cancelar voltam ao mesmo lugar por construção. O Caixa reabre pelo item 3 (leitura única de `?evento`).

### 6. Cozinha (`(app)/almoco/cozinha/+page.svelte`)

Mesmo molde do Caixa, mais simples: estado de seleção (com `estadoSelecao` incluindo `"erro"`, R1-B3), `resolverSelecao` no mount, `ativarEvento(id, { resetInteracao })` com `assinatura.trocar` (§1b) e `if (!vivo()) return;` nos seis callbacks, `assinatura.encerrar()` no `onDestroy`.

- **Zera o estado do evento anterior na troca (R1-B4).** `ativarEvento` faz, antes de `assinatura.trocar`: `reservas = []`, `produtos = []`, `evento = eventos.find(id) ?? null` (semente da lista, como no Caixa), `erroListener = false`, `carregando = true`, `produtosSalvando = false`. Hoje a Cozinha destrava `carregando` no **primeiro** snapshot que chegar (reservas ou evento). Sem zerar `evento`, se o snapshot de reservas de B chegasse antes do snapshot do doc de B, a tela mostraria as reservas de B com o modo e as pools de A, e um clique em "+"/"−" ou "Abrir o dia" gravaria em **A** (`atualizarPool` e `abrirDia` leem `evento.id`). Com a semente, `evento.id` é o de B desde o primeiro instante.
- **Troca bloqueada durante gravação** (Analyst: "deve esperar o fim ou ser bloqueada"): `salvando || produtosSalvando`. O seletor fica `disabled` e `escolherEvento` devolve `false`. Bloquear é mais simples que enfileirar e não deixa a resposta do `updatePools` aplicada à tela errada. **`produtosSalvando` (R1-W2):** o `ProdutosManager` grava produtos (criar, editar, fechar, reabrir, excluir) com o próprio flag `submitting`, que a página não enxerga. Ele ganha uma prop `$bindable` `salvando`, só de saída, escrita por `$effect` a partir de `submitting` (mesmo molde do `FundoCaixaPanel`), e a Cozinha faz `bind:salvando={produtosSalvando}`. A prop é opcional e não muda os outros usos do componente.
- **Escolha bem-sucedida:** `eventoId = id`, `estadoSelecao = "ok"`, `abrirTrad = abrirSimp = abrirVeg = 0` (S4), `replaceState(...)`, `ativarEvento(id, { resetInteracao: true })`.
- **S4:** na troca, `abrirTrad = abrirSimp = abrirVeg = 0`. Não há guarda de sujo na Cozinha.
- `ProdutosManager` fica em `{#key eventoId}`: o estado interno dele (`editingId`, formulário de adição) é por evento.
- Estados vazios iguais aos do Caixa (`MSG_ERRO_EVENTOS`, `MSG_SEM_EVENTOS`, `MSG_EVENTO_NAO_ENCONTRADO`), com `carregando = false` nos três. O `evento-badge` com `formatDateBR` sai, como no Caixa. O `modo-badge` (Véspera/Dia) fica.
- **Mobile:** o seletor ocupa uma linha própria em largura cheia abaixo do header (item 2), fora do `{#if carregando}`. Nada fica ao lado dele no celular.
- Recarregar: mesma regra do Caixa (R1-B2), com `eventoId` lido depois do `await refreshToken()` e `ativarEvento(eventoId, { resetInteracao: false })`.

### 7. Folha de takeout (`(print)/almoco/folha-takeout/+page.svelte`)

É o molde do relatório financeiro quase literal, porque as duas páginas são `(print)` de carga única:
- `onMount`: lê `?evento` uma vez e chama `carregar()`.
- `carregar()`: `const minha = ++seq`. Busca `listEventos`. Na primeira carga resolve com `resolverSelecao` (o `?evento` indicado ou o padrão). Depois busca `listReservas(eventoId)` só quando o id está na lista. Descarta a resposta se `minha !== seq`, nas duas esperas, e grava `eventos`, `reservas` e `padrao` juntos.
- `escolherEvento(id)`: `eventoId = id`, `replaceState`, `reservas = []`, `carregar()`. O `seq` descarta a resposta atrasada da troca anterior (Analyst: "Respostas atrasadas de um evento anterior … devem ser descartadas").
- **Atualizar** = `carregar()` sobre o `eventoId` em estado. Nunca relê `page.url`. Se o `eventoId` sumiu da lista, mostra `MSG_EVENTO_NAO_ENCONTRADO`.
- **Impressão:** `SeletorEvento` fica dentro da `.toolbar`, que já recebe `display: none` em `@media print`. O aviso vai junto (S5). O cabeçalho continua com `formatDateBR(evento.date)` (BR-ALM-CXA-011).
- **A `.toolbar` sai de dentro do `{#if carregando}` (R1-W3).** Hoje ela só existe no ramo `{:else}`. Como cada troca e cada Atualizar põem `carregando = true`, o seletor seria desmontado e remontado a cada escolha (perde o foco e some durante a carga). Fica sempre renderizada, como no relatório financeiro. Só o conteúdo da folha depende de `carregando`/`erro`/estado da seleção. O `SeletorEvento` recebe `selecionadoId = evento?.id ?? null` (§3).
- Textos: "Nenhum evento próximo encontrado." vira `MSG_SEM_EVENTOS`. O erro de carga fica como está.

### 8. Reservas de um evento (`(app)/almoco/eventos/[id]/reservas/`)

**Problema estrutural encontrado.** A página lê `const eventoId = $page.params.id` **uma vez** e carrega no `onMount`. Navegar com `goto` de `/eventos/A/reservas` para `/eventos/B/reservas` é a mesma rota com outro parâmetro, e o SvelteKit **reaproveita** o componente: o `onMount` não roda de novo, `eventoId` continua `A`, e a tela mostraria o URL de B com os dados de A. O banner atual "Há reservas abertas para…" já navega assim e tem esse defeito latente. O seletor e o "voltar" do navegador (Analyst) dependem da mesma navegação.

**Decisão:** novo `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+layout.svelte` com `{#key $page.params.id}{@render children?.()}{/key}` (o `?.()` segue os outros layouts do repo) (`page` de `$app/stores`, o mesmo import que a página e o resto do repo usam; `$app/state` não é usado em lugar nenhum de `src/` hoje e não vale introduzir aqui). Qualquer troca de `id` remonta a página do zero: estado, `onMount` e requisições em voo. A resposta atrasada de A cai num componente desmontado e nunca é aplicada à lista de B (Analyst: "Nenhuma resposta de um evento pode ser aplicada à lista de outro"). O layout cobre também as subrotas `novo`, `[reservaId]` e `dividir`, que têm o mesmo `const` e ganham a mesma correção sem custo. Entre subrotas do mesmo `id`, a chave não muda e nada remonta.
- *Alternativa rejeitada:* tornar `eventoId` um `$derived` de `page.params.id` e recarregar num `$effect`. Exigiria reescrever os 6 handlers (que usam `eventoId` de closure), adicionar `seq` a todos e zerar à mão `pagandoReservaId`, `cancelandoReservaId` e `emAndamento`. É a mesma garantia com muito mais superfície de erro. A alternativa de mover 470 linhas para um componente com `{#key}` na página dá o mesmo resultado com um diff maior.

**Na página:**
- O mount passa a tratar o evento inexistente: `listEventos` e `listReservas(eventoId)` continuam em paralelo, mas `listReservas` ganha um `.catch` local. Se `eventoId` não está na lista de eventos → estado `nao-encontrado` (seletor com placeholder + `MSG_EVENTO_NAO_ENCONTRADO`, sem snackbar, e o erro de `listReservas`, 404, é ignorado). Se está e `listReservas` falhou → snackbar como hoje.
- `SeletorEvento` logo abaixo do `PageHeader`, com `opcoes = opcoesSeletor(eventos, hoje, eventoId)` e `padrao = eventoMaisProximo(eventos, hoje)`.
- `escolherEvento(id)`: com `emAndamento.size > 0` devolve `false` (o seletor também fica `disabled`, Analyst: "a troca deve esperar o fim ou ser bloqueada"). Fora isso, `goto(\`/almoco/eventos/${id}/reservas\`)` (navegação com push, para o "voltar" retornar). O `{#key}` cuida do resto.
- **Convivência dos três avisos** (decisão delegada à Fase 2 pelo Analyst). A regra é **um bloco de aviso por tela, com até duas frases, sem data repetida**:
  - O aviso de evento não padrão sai do `SeletorEvento` (prop `aviso`). Nas Reservas, a página monta o texto final e passa `aviso={null}` ao componente quando ele já aparece no banner, para não haver duas faixas.
  - **Caso A**, banner "Há reservas abertas para B" e B é o padrão: uma faixa só, "Você está no evento de dd/MM/yyyy, não no evento mais próximo de hoje. Há reservas abertas para [B]." A data de B aparece uma vez, como link. Nenhuma informação se perde: B é o mais próximo **e** está aberto a reservas.
  - **Caso B**, banner "Há reservas abertas para B" e o padrão é P ≠ B (ex.: P foi ontem): duas frases, cada uma com a sua data, "Você está no evento de X, não no evento mais próximo de hoje (P). Há reservas abertas para [B]." As frases dizem coisas diferentes.
  - **Caso C**, "Este evento está muito longe…" (só existe quando não há evento ativo): a frase fica como está, e o aviso não padrão, se houver, entra como segunda frase na mesma faixa.
  - Sem banner, o aviso aparece sozinho, igual às outras telas.
  - **Posição (R1-N3):** a faixa única fica logo abaixo do `SeletorEvento`, no lugar dos dois `banner-aviso` que hoje ficam acima do `PageHeader`. O ícone é `warning` quando a faixa contém a frase "muito longe", senão `info`.
  - A composição fica em `eventoSelecao.ts` como `textoAvisoReservas({ selecionado, padrao, eventoAtivo, muitoFuturo })`, que devolve `{ frases: Array<{ texto: string; link?: { eventoId; rotulo } }> } | null`. Assim a regra de não duplicar fica testável em Vitest. A página só renderiza.
- O link do banner continua com `goto` e agora funciona por causa do `{#key}`.

### 9. Atalho `/almoco/reservas` (`(app)/almoco/reservas/+page.svelte`)

Troca o filtro inline por `eventoMaisProximo(eventos, todayTorontoISO())`. Com evento, vai para `/almoco/eventos/${id}/reservas`, inclusive pelo recuo. Sem nenhum evento, vai para `/almoco/eventos`. Usa `goto` com `replaceState: true`, para o "voltar" não cair de novo no atalho, que redirecionaria outra vez (melhora barata, sem mudar o destino). O `goto` fica no `onMount`, não em `$effect`, então não precisa de `if (browser)`, como hoje. Falha de `listEventos` (hoje sem `catch`, a página fica em "Carregando…") → snackbar + `goto("/almoco/eventos")`.

### 10. Encaixe na arquitetura

AD-005 (sem SSR, nenhum `goto` reativo novo: todos ficam em handler ou `onMount`); AD-034 e o segundo uso do molde de shallow routing do relatório (frontend-svelte.md §1); AD-043 e `pessoasAcesso.ts` (regra compartilhada num helper, nunca inline); AD-030/031 (listeners por evento em `$lib/realtime/*`, sem mudança nesses módulos). Não há mutação nova, então AD-002 (audit) não se aplica. As escritas existentes continuam usando o id do evento selecionado, porque todas leem `evento.id`, e `evento` só muda dentro de `ativarEvento`, que encerra os listeners antes.

## Contrato de API

**Nenhum endpoint novo nem alterado.** As telas consomem endpoints que já existem, sem mudar o contrato:

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| GET | `/api/v1/almoco/eventos` | — | `200 Evento[]` (todos, `date desc`, sem janela) · `403` | Bearer (`RequirePrincipal`) | qualquer `roles.almoco` |
| GET | `/api/v1/almoco/eventos/{id}/reservas` | — | `200 Reserva[]` · `404 "evento não encontrado"` · `403` | Bearer | qualquer `roles.almoco` |

As escritas do Caixa, da Cozinha e das Reservas (check-in, pagamentos, edição, walk-in, dividir, fundo, pools, produtos, cancelamento) não mudam. Continuam sujeitas à janela de 90 dias do backend (BR-ACL-014). Num evento com mais de 90 dias aberto por URL (S3), o backend recusa com a mensagem própria, que aparece no snackbar como hoje (Analyst: "Nenhuma regra nova de somente leitura"). O backend fica intocado e por isso não há plano de teste de handler ou service.

## Modelo de dados Firestore

Sem mudança no schema, nos índices ou em `firestore.rules`. Os listeners `onSnapshot` de `eventos/{id}`, `eventos/{id}/reservas` e `eventos/{id}/produtos` (`$lib/realtime/*`) são os mesmos, só assinados com outro `id`. As rules atuais já permitem a leitura de qualquer evento a quem tem `roles.almoco`, sem filtro por data (as telas já assinam o "próximo evento", que pode ser qualquer doc).

## Smoke end-to-end (Playwright)

**Aplica?** Sim. A feature muda o fluxo de browser de quatro rotas existentes (seletor, `?evento=`, troca de listeners ao vivo, navegação entre reservas, links entre telas) e o redirect de `/almoco/reservas`. Unit, svelte-check e build não exercitam a troca de `onSnapshot` nem a remontagem do `{#key}` (L-001).

Arquivo novo: `frontend/e2e/almoco-seletor-evento.test.ts`, com a estrutura de `relatorio-financeiro.test.ts`/`folha-takeout.test.ts`: `test` com fixture `role`, seed por REST no emulator com `Bearer owner`, `clearAllEventos` local (que também varre `reservas` e `produtos` de cada evento, como em `cozinha-produtos.test.ts`) em `beforeAll`/`afterAll` (L-003: o padrão "mais próximo" depende da coleção inteira), `seedPessoa` de `global-setup.ts`. `workers: 1`, então limpar tudo é seguro. Datas calculadas no runner com margem de fuso, como na R7 do relatório.

- **Matriz de acesso por role.** Os guards não mudam. A matriz confere só que `?evento=` não abre caminho novo (users de `frontend/e2e/users.ts`):

  | Rota | `roles = {}` (sem-role) | `atendimento: atendente` (atendente) | `almoco: voluntario` (almoco) | `gestao: admin` + `almoco` (gestao) |
  |------|-------------------------|---------------------------------------|-------------------------------|-------------------------------------|
  | `/almoco/caixa?evento=<P>` | sai da rota | sai da rota | acessa | acessa |
  | `/almoco/cozinha?evento=<P>` | sai da rota | sai da rota | acessa | — (coberto por `cozinha.test.ts`) |
  | `/almoco/folha-takeout?evento=<P>` | sai da rota | — | acessa | — |
  | `/almoco/eventos/<P>/reservas` | sai da rota | — | acessa | — |

  "—" quer dizer coberto pelos smokes existentes da rota (o guard não mudou). Na matriz, a asserção de "acessa" é só `toHaveURL` + seletor visível.

- **Seed do happy-path** (describe principal, logado como `almoco`):
  - **P** `e2e-sel-passado`, data = hoje − 3 dias. É o padrão: distância 3, menor que a de F.
  - **F** `e2e-sel-futuro`, data = hoje + 12.
  - **V** `e2e-sel-velho`, data = hoje − 120. Fica fora da janela.
  - Pessoas `e2e-pessoa-sel-ana` ("Ana Seletor E2E"), `e2e-pessoa-sel-bruno` ("Bruno Seletor E2E"), `e2e-pessoa-sel-carla` ("Carla Seletor E2E") e `e2e-pessoa-sel-davi` ("Davi Seletor E2E"), todas por `seedPessoa` no `beforeAll`. Carla e Davi só ganham reserva no passo 3, mas a Pessoa precisa existir antes: o nome na tabela do Caixa vem da resolução de identidade por HTTP (`api.getPessoa`), e sem a Pessoa a linha de Davi nunca mostraria o nome que o passo 3 espera (R2-W2). Ids sem o prefixo `pessoa-` (regra do `global-setup.ts`).
  - Reserva de Ana em **P** (`1× tradicional (adulto)`) e reserva de Bruno em **F** (`1× tradicional (pote)`, item takeout, para aparecer na Folha de F e na coluna Pote da Cozinha).
  - Todos os eventos com pools `null` (véspera) e capacidade sobrando.

- **Localizador do seletor (R2-W1):** sempre `page.getByLabel("Evento", { exact: true })`, nunca `getByLabel("Evento")`. Sem `exact`, o Playwright casa por substring sem caixa, incluindo `aria-label`, e acha mais de um elemento: no Caixa, a tabela `aria-label="Reservas do evento"`; na Cozinha, o `LoadingFeedback` "Carregando evento…"; nas Reservas, o link "Voltar — Evento" do `PageHeader`. O resultado seria um strict mode violation. O relatório financeiro usa a forma curta porque lá não há colisão.

- **Happy-path crítico.** Cada número é um `test` dentro do mesmo `describe.serial`. Asserções de conteúdo ficam escopadas pela tabela ou lista da tela.
  1. **Caixa, padrão.** `/almoco/caixa` sem parâmetro. O seletor (`getByLabel("Evento")`) tem P selecionado. As opções incluem P e F e **não** incluem V. Ana está na tabela e Bruno não. Não há aviso de evento não padrão. A URL não tem `?evento`.
  2. **Caixa, troca.** O seletor vai para F. Bruno aparece e Ana some. A URL contém `?evento=e2e-sel-futuro`. O aviso aparece com as duas datas (dd/MM/yyyy de F e de P). Os `href` de "Folha de takeout" e "Relatório financeiro" contêm `?evento=e2e-sel-futuro`.
  3. **Caixa, isolamento ao vivo** (o risco principal da feature; desenho corrigido em R1-B5). Com o Caixa em F, troca para P. (a) Por REST, semeia uma reserva nova em **P** ("Davi Seletor E2E") e espera Davi aparecer: o listener de reservas de P está vivo. (b) Por REST, semeia uma reserva em **F** ("Carla Seletor E2E"). (c) **Barreira que não reescreve `reservasRaw`:** por REST (PATCH com `updateMask`), grava `tradicionalWalkinRemaining = 7`, `simplesWalkinRemaining = 7` e `veganWalkinRemaining = 7` no **doc** de P e espera o chip `T: 7` no cabeçalho. Os listeners do mesmo cliente compartilham um watch stream e o SDK só emite snapshots num ponto consistente, então quando o chip do commit (c) aparece, qualquer listener de F que tivesse vazado já teria emitido o commit (b). Como nada de P reescreve `reservasRaw` depois de (c), Carla ficaria visível. (d) Confere `getByText("Carla Seletor E2E")` com `toHaveCount(0)`, e que Ana e Davi estão visíveis. (e) Volta as três pools de P para `null` (PATCH), para o passo 8 achar P em modo véspera. *Por que não a ordem antiga (Carla em F e depois Davi em P):* cada listener troca `reservasRaw` inteiro, quem chega por último ganha. O snapshot de P (Davi) chegaria depois do de F (Carla) e apagaria a evidência do vazamento, e o teste passaria com o vazamento. A trava determinística da ordem "encerra antes de assinar" e da guarda de geração é o Vitest do helper (§1b). Este passo é a prova de ponta a ponta.
  4. **Caixa, F5.** Com `?evento=e2e-sel-futuro`, `page.reload()`. O seletor continua em F e Bruno está visível.
  5. **Caixa, troca recusada.** Em F, abre "+ Novo pedido" e digita um nome no picker (rascunho sujo via `rascunhoIdentidadeSujo`). Tenta selecionar P. Aparece o snackbar `MSG_TROCA_RECUSADA`, o seletor continua com F (`toHaveValue("e2e-sel-futuro")`) e a URL continua com F. **Walk-in recolhido (R2-B1):** clica de novo no botão da linha walk-in (agora com o nome digitado) para recolher o editor. O nome continua no botão. Tenta selecionar P de novo: a troca continua recusada, com o mesmo snackbar, seletor e URL em F. Recolher não descarta o rascunho do walk-in, então a guarda não pode depender da expansão aberta. A limpeza é o `page.goto` do passo 6, que remonta a página.
  5b. **Caixa, troca recusada pelo fundo de caixa (Q-A1 = (a), R3-W1).** `page.goto("/almoco/caixa?evento=e2e-sel-futuro")` (remonta, e o walk-in do passo 5 some). Preenche `getByRole("spinbutton", { name: "$20 fundo inicial" })` com `5` sem salvar (localizador de `fundo-caixa.test.ts:201`). Tenta selecionar P: aparece o snackbar `MSG_TROCA_RECUSADA`, o seletor e a URL continuam em F. **Descarte (R3-D1 = (a)):** clica em "Descartar" na seção Fundo Inicial. O campo volta ao valor salvo (vazio/0 no seed) e o botão some. Seleciona P de novo: a troca é aceita, a URL ganha `?evento=e2e-sel-passado` e Ana aparece. Nada é gravado (nunca clica em "Salvar inicial").
  6. **Caixa, indicado fora da janela e inexistente.** Com `/almoco/caixa?evento=e2e-sel-velho`, V aparece no seletor e está selecionado, e o aviso aparece. Com `/almoco/caixa?evento=nao-existe`, aparece `MSG_EVENTO_NAO_ENCONTRADO`, a tabela não existe, nenhum snackbar de erro aparece e o seletor mostra "Escolha um evento". Com `/almoco/caixa?evento=` (vazio), o seletor fica em P.
  7. **Dividir → volta.** Em `/almoco/caixa?evento=e2e-sel-futuro`, clica "Dividir reserva" na linha de Bruno e depois "Cancelar". A URL é `/almoco/caixa?evento=e2e-sel-futuro` e Bruno está visível.
  8. **Cozinha.** `/almoco/cozinha` abre com o seletor em P. Troca para F: a URL ganha `?evento=e2e-sel-futuro` e a tabela "Totais por tipo e categoria" mostra o item de Bruno (seed `1× tradicional (pote)` → linha "Tradicional", coluna "Pote" = 1; em P a mesma célula é 0). `reload()` mantém F. Roda num viewport de celular (`page.setViewportSize({ width: 390, height: 844 })`) e confere que o seletor está visível e dentro da largura (`boundingBox().width <= 390`).
  9. **Folha.** `/almoco/folha-takeout?evento=e2e-sel-futuro`: o cabeçalho tem a data de F e a linha de Bruno. Troca para P: o cabeçalho tem a data de P, Bruno some e a URL tem `?evento=e2e-sel-passado`. Ao clicar **Atualizar**, o cabeçalho continua com P (trava a regressão de reler `page.url`). **Impressão (R2-N2):** volta para F, onde o aviso de evento não padrão existe (em P, que é o padrão, o aviso não é renderizado e `toBeHidden()` passaria sem provar nada). Confere o aviso visível na tela e, com `page.emulateMedia({ media: "print" })`, o seletor e o aviso `toBeHidden()` e o cabeçalho com a data de F visível.
  10. **Reservas.** `/almoco/reservas` redireciona para `/almoco/eventos/e2e-sel-passado/reservas`, e Ana está na lista. Ao selecionar F, a URL vira `/almoco/eventos/e2e-sel-futuro/reservas`, Bruno está na lista e Ana não (trava o `{#key}`: sem ele, a lista ficaria em P). `page.goBack()` volta a URL para P e a lista para Ana. Em `/almoco/eventos/e2e-sel-futuro/reservas`, a página mostra a frase do aviso não padrão uma vez só (`getByText(/não no evento mais próximo/)` com count 1).

- **Describe separado: padrão sem janela e lista vazia** (roda depois, com seed próprio):
  - Só **V** cadastrado (o recuo). `/almoco/caixa` abre em V, com V no seletor. `/almoco/reservas` vai para `/almoco/eventos/e2e-sel-velho/reservas`.
  - Nenhum evento (`clearAllEventos`). `/almoco/caixa`, `/almoco/cozinha` e `/almoco/folha-takeout` mostram `MSG_SEM_EVENTOS`. `/almoco/reservas` vai para `/almoco/eventos`.
  - **Falha de carga (R1-B3):** com `page.route("**/api/v1/almoco/eventos", (r) => r.fulfill({ status: 500, body: "{}" }))` antes do `goto`, `/almoco/caixa` e `/almoco/cozinha` mostram `MSG_ERRO_EVENTOS` e não ficam no spinner (mesmo molde do E3 do relatório financeiro, commit 3c474c7).

- **Strings no e2e (R1-N4):** nenhum arquivo de `frontend/e2e/` importa de `$lib` (o alias é do Vite, não do runner do Playwright, e `eventoSelecao.ts` importa `$lib/format`). O smoke usa os literais idênticos às constantes `MSG_*`, com um comentário apontando `src/lib/eventoSelecao.ts`.

- **Seed novo?** Nenhum role novo: reusa `sem-role`, `atendente`, `almoco` e `gestao`. Eventos, pessoas e reservas são semeados no próprio arquivo, sem tocar `global-setup.ts`/`users.ts`.

- **E2E existentes afetados** (verificação obrigatória, passo próprio em tasks.md). Os smokes de Caixa, Cozinha, Folha e Split semeiam **um** evento futuro depois de `clearAllEventos`, e aí o "mais próximo" coincide com o "próximo". Os de risco são os que abrem `/almoco/caixa` **sem** `clearAllEventos`: `catalogo-pessoas-consistencia.test.ts` (A em +11, B em +45, só os seus) e `vinculo-obrigatorio-almoco.test.ts`. Eles dependem de nenhum outro arquivo deixar evento passado no emulador. A correção barata e robusta é passarem `?evento=<seu id>` na URL do Caixa. O comentário do cabeçalho de `folha-takeout.test.ts` ("Nenhum evento próximo encontrado") é atualizado. **Volta do Dividir (R1-B6):** `caixa-split.test.ts:234` e `divisao.test.ts:222` e `:305` assertam `toHaveURL(/\/almoco\/caixa$/)`. Com a volta levando `?evento=`, as três quebram. Passam a `toHaveURL(new RegExp(\`/almoco/caixa\\?evento=${SEED_EVENTO_ID}$\`))`, o que também trava o requisito "volta ao Caixa no mesmo evento" nos smokes existentes. **Link do Caixa para o relatório (R2-B2):** `relatorio-financeiro.test.ts:401` ("pontos de entrada: hub e Caixa…") asserta `toHaveAttribute("href", "/almoco/relatorio-financeiro")` no link do Caixa. Com o Caixa aberto no padrão, `eventoId` é o id do padrão e o `href` passa a levar `?evento=`. No seed desse describe (`e2e-relfin-passado` em −3, `e2e-relfin-futuro` em +7), o padrão é o passado. A asserção do Caixa passa a `"/almoco/relatorio-financeiro?evento=e2e-relfin-passado"` (`EVENTO_PASSADO`). A do hub (linha 396) não muda, porque os cards do hub continuam sem evento (Analyst §Excluído). Conferidos sem mudança: `cozinha.test.ts`, `vinculo-editavel.test.ts` e `ambiente.test.ts` abrem as telas sem `clearAllEventos`, mas só assertam guard/URL (`/\/almoco\/caixa\/?$/` continua valendo, porque o padrão não escreve `?evento`). Depois disso, a suíte inteira roda com `just e2e-ci`.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/src/lib/eventoSelecao.ts` | Regra única: `somarDiasISO`, `distanciaDias`, `eventosOferecidos`, `eventoMaisProximo`, `resolverSelecao`, `opcoesSeletor`, `textoAvisoNaoPadrao`, `textoAvisoReservas`, as constantes `MSG_*` e o tipo `Selecao` |
| `frontend/src/lib/eventoSelecao.test.ts` | Vitest de todas as funções, cobrindo os edge cases do Analyst (ver tasks.md, passo 3) |
| `frontend/src/lib/realtime/assinaturaEvento.ts` | `criarAssinaturaPorEvento()` → `{ trocar, encerrar }`: encerra antes de assinar + guarda de geração (§1b, R1-B1) |
| `frontend/src/lib/realtime/assinaturaEvento.test.ts` | Vitest do helper com `vi.fn` (ordem, `vivo`, `encerrar`) |
| `frontend/src/lib/components/SeletorEvento.svelte` | `<label>` + `<select>` nativo com placeholder + faixa de aviso. Reverte o `<select>` quando `onescolher` devolve `false` |
| `frontend/src/lib/components/SeletorEvento.test.ts` | Vitest + Testing Library: placeholder, seleção refletida, aviso presente/ausente, `disabled`, revert após `false` |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+layout.svelte` | `{#key $page.params.id}{@render children?.()}{/key}`: remonta a página quando o `id` muda |
| `frontend/e2e/almoco-seletor-evento.test.ts` | Smoke: matriz, happy-path e describe de recuo/lista vazia |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `frontend/src/lib/format.ts` | `EDIT_WINDOW_DAYS` passa a ser `export const`. Nada mais muda |
| `frontend/src/lib/components/FundoCaixaPanel.svelte` | Props `$bindable` `sujo` e `salvando`, só de saída, atualizadas por `$effect` a partir de `iniHasEdits`/`finalHasEdits` e dos três `salvando*`. Botão "Descartar" por seção, visível só com a seção suja: re-semeia do evento e zera o sujo (R3-D1 = (a)) |
| `frontend/src/lib/components/FundoCaixaPanel.test.ts` (novo) | Vitest + Testing Library: "Descartar" ausente com a seção limpa; digitar faz aparecer; clicar restaura o valor salvo (ou zero), some e não chama `api.updateFundoCaixa` (`vi.mock("$lib/api")`); vale para inicial e final de forma independente |
| `frontend/src/lib/components/ProdutosManager.svelte` | Prop `$bindable` opcional `salvando`, só de saída, escrita por `$effect` a partir de `submitting` (R1-W2). Nada mais muda |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | Estado de seleção (com `erro`), `ativarEvento` via `assinaturaEvento`, `escolherEvento` com guarda de sujo (inclui `walkInSujo()` com o walk-in recolhido, R2-B1) e de voo, Recarregar lendo `eventoId` depois do `await`, `{#key eventoId}` no conteúdo, estados vazios novos, seletor + aviso, `href` dos dois links com `?evento`, remoção do `evento-badge` |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/dividir/+page.svelte` | `voltarHref` de Caixa leva `?evento=${eventoId}`, e o `goto` de sucesso usa `voltarHref` |
| `frontend/src/routes/(app)/almoco/cozinha/+page.svelte` | Mesmo molde do Caixa: seleção (com `erro`), `assinaturaEvento`, zera `evento`/`reservas`/`produtos` na troca (semente da lista), bloqueio durante `salvando || produtosSalvando`, reset dos inputs de "Abrir o dia" (S4), `{#key}` no `ProdutosManager`, estados vazios, remoção do `evento-badge` de data |
| `frontend/src/routes/(print)/almoco/folha-takeout/+page.svelte` | Molde do relatório: leitura única do `?evento`, `seq`, `resolverSelecao`, `replaceState`, seletor dentro da `.toolbar` (escondida na impressão), `MSG_SEM_EVENTOS`. Comentário do topo atualizado |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` | Guarda `eventos`, estado `nao-encontrado`, `.catch` local em `listReservas`, seletor (`disabled` com `emAndamento`), `goto` na troca, faixa única de avisos via `textoAvisoReservas` |
| `frontend/src/routes/(app)/almoco/reservas/+page.svelte` | `eventoMaisProximo`, `goto(..., { replaceState: true })`, `catch` com snackbar → `/almoco/eventos` |
| `frontend/e2e/catalogo-pessoas-consistencia.test.ts` | `page.goto("/almoco/caixa")` (2×) → `/almoco/caixa?evento=${EVENTO_A_ID}`; comentário da linha 234 ("próximo evento") atualizado (R3-N2) |
| `frontend/e2e/vinculo-obrigatorio-almoco.test.ts` | `page.goto("/almoco/caixa")` → `/almoco/caixa?evento=${SEED_EVENTO_2_ID}` |
| `frontend/e2e/folha-takeout.test.ts` | Só o comentário do cabeçalho (o texto "Nenhum evento próximo encontrado" deixa de existir) |
| `frontend/e2e/caixa-split.test.ts` | Linha 234: `toHaveURL(/\/almoco\/caixa$/)` → `/almoco/caixa?evento=${SEED_EVENTO_ID}` ancorado (R1-B6) |
| `frontend/e2e/divisao.test.ts` | Linhas 222 e 305: mesma troca de asserção (R1-B6) |
| `frontend/e2e/relatorio-financeiro.test.ts` | Linha 401: `href` do link do Caixa passa a `/almoco/relatorio-financeiro?evento=${EVENTO_PASSADO}` (R2-B2). A linha 396 (hub) fica |
| `docs/business-rules/almoco-fraterno/caixa.md` | Nova seção "Seleção de evento nas telas do Almoço" com **BR-ALM-CXA-024** (eventos oferecidos + evento padrão + recuo, regra única para Caixa, Cozinha, Folha, Reservas e `/almoco/reservas`), **025** (seletor + `?evento=`: vazio → padrão, inexistente → sem seleção, fora da janela abre; links do Caixa e volta do Dividir levam o evento) e **026** (aviso de evento não padrão; na Folha só na tela; convivência com os banners das Reservas). Números 024–026 conferidos como livres (grep em `docs/` e `specs/`, 2026-10-12). `reservas.md` e `user-personas.md` não citam o atalho nem o "próximo evento" (grep), então não mudam |
| `.claude/conventions/frontend-svelte.md` | §1: (a) **mesma rota com outro parâmetro reaproveita o componente**, e o padrão é o `+layout.svelte` com `{#key $page.params.X}` (primeiro uso: reservas); (b) a seleção de evento do Almoço é regra única em `$lib/eventoSelecao.ts` + `SeletorEvento.svelte`, com o segundo uso do molde `replaceState`/`seq` (o relatório financeiro é o primeiro, frontend-svelte.md §1) e a troca de listeners via `$lib/realtime/assinaturaEvento.ts`. §8, tabela de primitivas: linha `SeletorEvento` |

## Dependências entre passos

- `format.ts` (export) → `eventoSelecao.ts` → `eventoSelecao.test.ts`.
- `SeletorEvento.svelte` depende de `eventoSelecao.ts` só pelo tipo `Evento`. Pode ser escrito depois do módulo. O teste dele depende do componente.
- `FundoCaixaPanel` (props `sujo`/`salvando`) vem **antes** do Caixa, que faz `bind:` nelas. `ProdutosManager` (prop `salvando`) vem **antes** da Cozinha.
- `assinaturaEvento.ts` (+teste) vem **antes** do Caixa e da Cozinha.
- As quatro telas e o atalho dependem de `eventoSelecao.ts` e de `SeletorEvento.svelte`.
- O `+layout.svelte` de reservas vem **antes** da página de reservas ganhar o seletor. Sem ele, a troca pelo seletor mostraria dado do evento anterior, mesmo num commit intermediário.
- Dividir é independente das telas, mas o e2e do passo 7 depende de Caixa e Dividir prontos.
- Os ajustes nos e2e existentes vêm depois das telas. O smoke novo vem depois de tudo do frontend.
- Docs de regra de negócio e a convenção ficam por último, para absorver ajustes do código.

## Paralelização

- `eventoSelecao.ts`(+teste), `assinaturaEvento.ts`(+teste) e as mudanças em `FundoCaixaPanel` e `ProdutosManager` são independentes e podem rodar em paralelo.
- Depois do módulo e do componente: Caixa, Cozinha, Folha, o par layout + página de reservas, o atalho `/almoco/reservas` e Dividir tocam arquivos distintos e podem ser paralelos entre si.
- **File locks:** `caixa/+page.svelte` é tocado por dois passos (seleção/listeners e depois guarda/links), que são **sequenciais**. `reservas/+page.svelte` (a do evento) é tocada por um passo só. `eventoSelecao.ts` é tocado por um passo só: `textoAvisoReservas` nasce junto com o resto, para nenhum passo de tela precisar reabrir o módulo. Os dois e2e existentes são arquivos distintos.
- Com um só coder (o caminho padrão), a execução sequencial na ordem de `tasks.md` basta. Se houver mais de um agente na Fase 4, usar worktree (CLAUDE.md).

## Riscos e questões em aberto

Para o Critic escrutinar:

- **R1: vazamento entre eventos no Caixa e na Cozinha.** O risco central. Há três camadas: (a) `unsubscribe` dos três listeners antes de reassinar; (b) a guarda `minha !== geracao` em cada callback; (c) `{#key eventoId}` nos filhos com estado. **Resolvido na Critic R1 (R1-B1):** (a) e (b) moram no helper `$lib/realtime/assinaturaEvento.ts` (§1b), com Vitest determinístico. O e2e passo 3, redesenhado com barreira no doc do evento (R1-B5), é a prova de ponta a ponta. Resta como risco residual a premissa de que o SDK emite os snapshots de listeners distintos num ponto consistente do watch stream (confirmar no primeiro run do passo 3).
- **R2: `semeaduraChegou` de geração antiga.** Sem a guarda do item 4.6, uma `listReservas` lenta de A destravaria o "Carregando…" de B antes da semeadura de B, e voltaria a janela de nomes vazios (Risco 8 da P11). Coberto pela guarda. Sem teste dedicado: a corrida depende de latência.
- **R3: `{#key}` em layout cobre subrotas.** O `+layout.svelte` novo em `eventos/[id]/reservas/` também envolve `novo`, `[reservaId]` e `dividir`. Entre subrotas do mesmo `id`, a chave é igual e nada remonta além do que o SvelteKit já remonta (páginas diferentes). Confirmar no `npm run build` e nos e2e existentes de reservas, divisão e nova reserva que nada regrediu. Também conserta o banner "Há reservas abertas" (defeito latente, ver Abordagem §8), o que é efeito colateral desejado.
- **R4: Recarregar no Caixa não reseta a interação.** É uma escolha: o Analyst só pede que o Recarregar "reconecte o evento selecionado e não volte ao padrão". Zerar a busca num Recarregar seria regressão do comportamento atual.
- **R5: padrão calculado só no mount.** Uma tela aberta da véspera até o dia seguinte mantém o padrão e as opções da abertura até um F5. O aviso pode ficar "errado" por algumas horas depois da meia-noite. Aceitável: hoje o "próximo evento" tem a mesma propriedade.
- **R6: evento exibido sem estar em `eventos`.** Um evento criado depois da carga não aparece no seletor até F5/Atualizar. Em Caixa e Cozinha, a lista não é ao vivo (só o evento selecionado é). Aceito: o Analyst não pede lista ao vivo e proíbe consulta nova.
- **R7: e2e e fuso.** P = hoje − 3, F = hoje + 12, V = hoje − 120, calculados no runner, com margem para a diferença entre o fuso do runner e Toronto. A distância P↔hoje (3) fica bem longe da de F (12), então o padrão não depende do fuso.
- **R9: semente da lista com pools defasadas na Cozinha (Critic R2-N1).** A Cozinha destrava `carregando` no primeiro snapshot. Se as reservas de B chegam antes do doc de B, a tela mostra por alguns milissegundos o `evento` semeado da lista do mount, com pools que podem estar defasadas (ex.: o dia de B foi aberto depois do mount). O id está certo, então nenhuma escrita vai para o evento errado (R1-B4). Só o modo ou as pools exibidos ficam velhos até o doc chegar, e um clique teria de cair nesses milissegundos. Aceito: destravar só no doc travaria a tela num evento cujo doc some (`subscribeEvento` ignora `!snap.exists()`). Antes desta feature, a mesma janela mostrava "Sem evento próximo".
- **R10: link copiado sem sessão perde o `?evento` (Critic R2-N3).** Os guards de `(app)` e `(print)` redirecionam para `/login?redirect=<pathname>`, sem a query. Quem abre um link com `?evento=` deslogado cai no padrão depois do login. Isso já acontece no relatório financeiro, e mudar o redirect de login afeta todas as rotas, fora do escopo. O Analyst ("F5 ou link copiado reabrem no evento") vale com sessão ativa, que é o caso do F5 e do link aberto no mesmo navegador.
- **R8: `replaceState` com `?evento` e outros parâmetros.** `replaceState("?evento=…")` substitui a query inteira. Hoje nenhuma das três telas tem outro parâmetro, mas um parâmetro futuro seria perdido. Fica registrado na convenção (passo de docs).

**Questões para a Liz (decisões de produto, não técnicas): respondidas pela Liz em 2026-10-12, (a) nas duas.** O plano já assumia (a). Ficam registradas abaixo como histórico.

- **Q-A1. O rascunho do fundo de caixa conta como "alteração não salva" na troca do Caixa?** O Analyst lista "edição, pagamento ou walk-in". O painel de fundo de caixa também tem rascunho (contagem digitada e não salva). Com o `{#key}`, trocar de evento descarta esse rascunho em silêncio.
  - **(a) Escolhida (Liz, 2026-10-12):** conta. A troca é recusada com o mesmo aviso. É o que o plano assume (props `sujo`/`salvando` no `FundoCaixaPanel`). Complemento (Critic R3-D1 = (a), Liz 2026-10-13): o painel ganha "Descartar" por seção, para a recusa ter saída sem gravar (§4).
  - (b) Não conta. O rascunho do fundo é descartado na troca, sem aviso. Nesse caso cai a prop `sujo` e fica só `salvando`.
- **Q-A2. O Caixa pode trocar de evento com uma gravação em voo** (check-in, pagamento, salvar edição, salvar fundo)? O Analyst não pede bloqueio no Caixa, só na Cozinha e nas Reservas.
  - **(a) Escolhida (Liz, 2026-10-12):** bloquear, com o seletor desabilitado durante a gravação (dura frações de segundo), igual a Cozinha e Reservas. A gravação vai sempre para o evento certo, mas a resposta (snackbar, fechar a expansão) chegaria já na tela do outro evento.
  - (b) Não bloquear. A gravação termina no evento original e só o snackbar aparece na tela nova.

## Checklist do Architect

- [x] Abordagem encaixa no padrão existente: frontend-only, regra pura em `src/lib` (molde de `pessoasAcesso.ts`/`relatorioFinanceiro.ts`), seleção com o molde `replaceState` + `seq` do relatório. Sem backend novo, por isso o padrão handler/service/types não se aplica
- [x] Contrato de API definido: nenhum endpoint novo, dois GET existentes documentados
- [x] Mudança de Firestore identificada: nenhuma (schema, índices e rules conferidas em `firestore.rules`)
- [x] Auth + checagem de role antes de I/O: guards de `(app)/almoco` e `(print)/almoco` sem mudança, `requireAlmoco` nos GET, rules exigem `roles.almoco`
- [x] Mutação com audit: não se aplica (nenhuma mutação nova; as existentes não mudam)
- [x] CORS: sem mudança de origin
- [x] Plano de teste: Vitest do módulo puro e do componente; sem service/handler novo; smoke e2e com isolamento ao vivo, F5, recusa, Folha impressa, Reservas com voltar, recuo e lista vazia
- [x] Smoke e2e decidido: aplica, com escopo fixado, mais o ajuste dos e2e existentes que dependiam do "próximo evento"
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Paralelização e file locks declarados
- [x] Frontend: nenhum `goto` reativo novo (só em handler e `onMount`); `replaceState` só em handler; nenhuma store nova; ordem do logout intocada
- [x] pt-BR em todas as strings de UI novas (sem erro de API novo)
