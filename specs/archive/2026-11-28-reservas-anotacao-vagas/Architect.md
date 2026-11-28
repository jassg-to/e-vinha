# Architect: Anotação da reserva, nova reserva vazia, vagas "N / M", busca nas Reservas e folha de take-out

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Cinco mudanças independentes num mesmo hotfix. Só a anotação toca o backend. Não há pacote, rota, coleção, índice, regra do Firestore, env var nem papel novo. Tudo estende o pacote `almoco` e as telas que já existem.

### D1 — Campo `anotacao` no documento da reserva

- Campo novo de topo, `anotacao` (string), em `eventos/{id}/reservas/{reservaId}`. No Go: `Reserva.Anotacao`, `ReservaPayload.Anotacao` e `SplitSide.Anotacao`, todos `string` com `json:"anotacao"`. No TS: `Reserva.anotacao`, `RawReserva` (herda), `CreateReservaPayload.anotacao`, `UpdateReservaPayload.anotacao` e `SplitSidePayload.anotacao`, os três payloads com `anotacao: string` **obrigatório** (R1-W3): como o servidor trata ausente como `""` (full replace, D3), um chamador que esquecesse o campo apagaria a anotação em silêncio; obrigatório no tipo, o `npm run check` (e o `satisfies` da Divisão) recusa o esquecimento. Mesmo motivo do `ReservaDraft.anotacao` (D6).
- **Nome em pt-BR, e não `notes`:** o `notes` antigo continua em documentos legados, dentro de `items[]`, e `Agendamento.notes` é outro conceito. Com `anotacao`, um grep separa sem ambiguidade o campo novo do removido. O wire já mistura idiomas (`categoria`, `quantidade`).
- **Leitura:** `snapToReserva` lê `data["anotacao"].(string)`, e ausente vira `""` (reserva antiga = anotação vazia). `normalizeReserva` (realtime do Caixa) faz o mesmo com `String(data.anotacao ?? "")`.
- **Escrita:** `reservaData` grava `"anotacao": r.Anotacao`. Todas as mutações de reserva (criar, editar, dividir, pagamentos, check-in) regravam o documento inteiro com `tx.Set(reservaData(r))` a partir de `snapToReserva`. Por isso esse par é **o único ponto** que precisa conhecer o campo para a anotação sobreviver a pagamento e check-in. O teste de integração do Passo 9 prova isso.

### D2 — Normalização e limite (servidor)

- Função pura `normalizarAnotacao(s string) (string, error)` em `reserva_service.go`: `strings.TrimSpace`, depois `utf8.RuneCountInString(t) > 500` → `&HTTPError{400, MsgAnotacaoLonga}`, com `MsgAnotacaoLonga = "A anotação pode ter no máximo 500 caracteres."` (constante em `service.go`, ao lado de `MsgReservaSemItem`).
- O limite conta **runas depois do corte** (Analyst: "o limite conta depois do corte"). No cliente, `maxlength` conta unidades UTF-16 antes do corte, o que é sempre ≥ runas. A tela fica igual ou mais restrita que o servidor e nunca deixa passar algo que ele recuse (ver Risco 3).
- **Onde roda:** antes de qualquer I/O, logo depois de `validateReservaPayload`, em `CreateReserva` e `UpdateReserva`; e em `validateSplitStructural`, por lado. A ordem atual das validações pré-I/O difere entre os dois (R1-W1): em `CreateReserva` o `pessoaId` é checado **antes** de `validateReservaPayload` (400 "pessoa é obrigatória" ganha de tudo); em `UpdateReserva`, `validateReservaPayload` vem primeiro e o `pessoaId` depois. A anotação entra logo depois de `validateReservaPayload` nos dois, sem mexer no resto da ordem. Consequência para os testes sem emulador: o caso de 501 no POST precisa de `pessoaId` não-vazio e de um item válido, senão outro 400 responde antes. `validateSplitStructural` só devolve `error`; o valor normalizado de cada lado é obtido chamando `normalizarAnotacao` de novo ao montar `leftReserva`/`rightReserva` (função pura, idempotente) (R1-N2). A mensagem é a mesma nos dois lados, sem sufixo "do lado X", porque o texto vem fixo do Analyst e a tela impede o caso. O valor normalizado é o que vai para `Reserva.Anotacao`.
- A anotação **não** entra em `validateReservaPayload` como item: reserva só com anotação continua 400 `MsgReservaSemItem`.

### D3 — Semântica do PATCH e da divisão

- **PATCH:** full replace, como o resto do `ReservaPayload` (documentado no tipo). Chave ausente = `""` = apaga. As duas telas que editam (Edição e Caixa) sempre reenviam a anotação semeada do estado atual, como já fazem com `items`.
- **Divisão:** `SplitSide.Anotacao` é **autoritativo** em cada lado, e `""` = vazio. É assimétrico com `pessoaId`, onde ausente herda: a herança da anotação mora **na tela** (os dois lados nascem com `reserva.anotacao`, editáveis), não no servidor. Se o servidor também herdasse, apagar a anotação de um lado na tela viraria "herdar", e o lado voltaria com o texto. Os dois lados passam por `normalizarAnotacao`.

### D4 — Audit

Nenhum tipo novo de audit (Analyst: regras). Em `UpdateReserva`, quando a anotação normalizada difere de `old.Anotacao`, a mensagem existente ganha o sufixo `"; anotação alterada"`, no mesmo `tx.Create` do audit da edição (AD-002 já cumprido pela transação). O **texto** da anotação nunca vai para o audit: é texto livre que pode ter dado pessoal ("paga o da mãe também"), e o audit tem outro público e outra retenção (confirmado pela Liz, 2026-11-28). Criação e divisão não mudam a mensagem.

### D5 — Remoção da observação por prato

- **Go:** saem `ReservaItem.Notes` e `ReservaItemPayload.Notes`, a leitura de `m["notes"]` em `snapToReserva`, a gravação em `reservaData` e as cópias em `payloadToItems` e `split_service.go`. Um cliente antigo que ainda mande `items[].notes` é ignorado: o handler usa `json.NewDecoder` sem `DisallowUnknownFields`, verificado. Um documento antigo com `items[].notes` é ignorado na leitura, e a próxima gravação (`tx.Set` do documento inteiro) já não o reescreve. Isso cumpre "a próxima gravação não os reescreve" sem migração.
- **TS:** sai `notes` de `ReservaItem` (`types.ts`) e `ReservaItemPayload` (`api.ts`), e saem `normalizeItems` (`notes`), `setItemNotes` (`reservaItens.ts`), o botão "Obs." com o campo e o `obsAbertas` do `ReservaItemsEditor`, `notes` de `SplitSideState.items` (`split.ts`) e a nota de `celulaTakeout` (`folhaTakeout.ts`, que passa a mostrar só `N completa`). O compilador (`npm run check`) acha todo uso restante, inclusive em fixtures de teste `.ts` e `.svelte`.
- **Fica:** fixtures e2e que gravam `notes: { stringValue: "" }` direto no Firestore por REST (vários arquivos de `frontend/e2e/`; o grep por `notes` também pega `notes` de agendamento, que é outro conceito). Elas passam a exercitar "dado antigo com observação por prato é ignorado, sem erro" de graça. Não mexer.

### D6 — Rascunho e "sujo"

- `ReservaDraft` (`reservaDraft.ts`) ganha `anotacao: string`, **obrigatório**, pelo mesmo motivo do `pessoaId` comentado no tipo: um literal que esqueça o campo não pode compilar.
- `reservaDraftDirty` deixa de comparar `notes` por item e passa a comparar `draft.anotacao.trim() !== seed.anotacao.trim()`. O trim faz "voltar ao texto original" e "só mexer em espaços nas pontas" não sujarem, coerente com o servidor, que gravaria o mesmo valor. Assim valem a confirmação de saída da Edição (BR-ALM-RSV-030), o "Salvar sem mudança não grava" e as guardas do Caixa (`expansaoAbertaSuja`, `walkInSujo`, BR-ALM-CXA-025) sem tocar nessas funções além de passar o campo.
- `updatedAt` e a subida ao topo em "Última atualização" já acontecem em todo `UpdateReserva` (D3 da `reservas-ordenacao-salvar`). Nada a fazer.

### D7 — Componente `AnotacaoField.svelte`

- Componente novo em `$lib/components/`, usado nas 6 superfícies de escrita: Nova reserva, Edição, Divisão (×2), expansão de edição do Caixa e walk-in. Props: `value` (bindable), `label?` (padrão `"Anotação"`), `id?` (opcional). O id efetivo é `id ?? uid`, com `const uid = $props.id();` numa declaração **própria** no topo do `<script>`, para que dois campos na Divisão não colidam. **Não** usar `$props.id()` como valor padrão na desestruturação de `$props()` (`let { id = $props.id() } = $props()`): o compilador do Svelte recusa com `props_id_invalid_placement` ("só no topo do componente, como inicializador de declaração de variável", conferido em `svelte/src/compiler/phases/2-analyze/visitors/CallExpression.js`) (R2-B1).
- Conteúdo: `<label for>` + `<textarea maxlength={500} rows={2}>` com `min-height: 44px` (Alvo tocável), `resize: vertical`, placeholder `"Ex.: chega às 13h"` e contador `"{value.length}/500"` abaixo, à direita. Para não anunciar cada tecla, o anúncio só acontece acima de 450: a região com `aria-live="polite"` existe **sempre** no DOM (um atributo `aria-live` acrescentado depois que o elemento já existe é ignorado por vários leitores de tela), e só o texto anunciado é preenchido acima de 450 (R1-N4). A mensagem do limite fica no contador; o `maxlength` impede digitar além.
- **Posição:** logo depois do controle de pessoa (`PessoaPicker` ou `VinculoPessoaControl`), em todas as telas (confirmado pela Liz, 2026-11-28). Em Nova reserva, Divisão, expansão do Caixa e walk-in, o controle de pessoa vem antes da grade, então o campo fica entre a pessoa e a grade. Na expansão do Caixa isso é necessário, porque o "Salvar" mora no `rodape` do `ReservaItemsEditor`. **Na Edição** (`[reservaId]/+page.svelte`) o `VinculoPessoaControl` já fica **depois** do `ReservaItemsEditor`; o campo vai logo depois dele (abaixo da grade, antes do "A pagar"), sem mover o controle de pessoa, que está fora do escopo (R1-W2).

### D8 — Exibição (somente leitura)

Sempre por interpolação de texto do Svelte (`{r.anotacao}`), **nunca** `{@html}`. Isso cumpre "texto puro, nunca HTML ou link".

- **Card da lista** (`ReservaCard.svelte`): quando `anotacao !== ""`, um `<span class="anotacao">` em bloco abaixo do resumo, com `white-space: pre-wrap; overflow-wrap: anywhere`. É `span`, não `p`, porque o card vive dentro de um `<button>` (só conteúdo fraseado). O card cresce e mostra tudo.
- **Linha do Caixa:** dentro da `td-nome`, abaixo de nome e contato, um `<span class="anotacao-linha" title={r.anotacao}>` com `display: block; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 100%`. A quebra de linha vira espaço no corte, e o `title` mostra o texto inteiro, com quebras, ao passar o mouse. A expansão de edição mostra o campo inteiro (decisão da Liz).
- **Folha de takeout:** `LinhaFolha` e `FolhaReserva` ganham `anotacao`. Na célula Nome, abaixo do nome, um `<span class="anotacao">` em bloco, `font-size: 0.85em; font-style: italic; white-space: pre-wrap` (decisão da Liz). Só as linhas que já entram na folha (`hasTakeout`) a mostram, e as em branco não mudam.

### D9 — Chips "N / M vagas"

- Módulo puro novo `$lib/vagas.ts` (entra na coverage de `src/lib/**`):
  - `estadoVagas(restante, capacidade): "normal" | "acabando" | "esgotada"`: `restante <= 0` → `esgotada`; `restante * 10 <= capacidade` → `acabando`; senão `normal`. Comparar `restante * 10` com a capacidade evita o `0.1 * capacidade` em ponto flutuante: 9/90 → 90 ≤ 90 acabando; 10/90 → 100 > 90 normal; 0.5/90 → acabando. Capacidade 0 com restante 0 → esgotada.
  - `formatRestante(v)`: inteiro → `String(|v|)`, fracionário → `|v|.toFixed(1)`, com prefixo `"−"` (U+2212) quando `v < 0`. Substitui o `fmt` local do componente.
  - `rotuloVagas(capacidade)`: `"vaga"` se `capacidade === 1`, senão `"vagas"`.
- `VagasRestantes.svelte` ganha as props `meatCapacity` e `veganCapacity` (obrigatórias) e renderiza por chip `<rotulo> <restante> / <capacidade> <vagas>` + etiqueta textual `acabando`/`esgotada` quando não é normal. O `<span class="valor">` continua envolvendo **só o restante** (sem `/ M vagas`): `e2e/reservas.test.ts` (teste G2-1, ~L290) lê `.vagas .chip` → `.valor` e compara o texto antes e depois (R1-W5). As classes ficam `chip--acabando` (`--m3c-tertiary-container` / `--m3c-on-tertiary-container`, o par de atenção já usado em `StatusBadge`) e `chip--esgotada` (o `error-container` atual). A etiqueta sempre acompanha a cor.
- Quem consome: lista de Reservas e Nova reserva, passando `eventoAtual.meatCapacity` / `veganCapacity`. Nenhum outro consumidor (verificado por grep).

### D10 — Nova reserva vazia

`items` em `novo/+page.svelte` nasce `[]`. O resumo do `ReservaItemsEditor` já tem o estado vazio, e o `disabled` do "Criar reserva" já exige item ou produto.

### D11 — Busca na lista de Reservas

- Módulo puro novo `$lib/reservasBusca.ts`, com `filtrarReservas(reservas, termo)`:
  - `termos = foldNome(termo).split(/\s+/).filter(Boolean)`, reusando `foldNome` de `$lib/membros` (trim + NFD + sem diacríticos + minúsculas, o mesmo padrão do Caixa). Nenhum termo → devolve a entrada.
  - Uma reserva casa se **todo** termo casa (E entre termos, em qualquer ordem). Um termo casa se `foldNome(name).includes(t)` **ou** `foldNome(contact).includes(t)` **ou**, quando o termo não tem letra (`!/\p{L}/u.test(t)`) e tem dígito, `digitos(contact).includes(digitos(t))`, com `digitos = s.replace(/\D/g, "")`. Restringir a casamento por dígito aos termos sem letra evita que "a1" case por "1".
  - **Não reordena:** `Array.filter` preserva a ordem de entrada.
- Página (`reservas/+page.svelte`): `let busca = $state("")` e `let visiveis = $derived(filtrarReservas(reservas, busca))`. O `{#each}` passa a iterar `visiveis`. Como `reservas` continua ordenado só nos pontos de carga (Q4), o filtro é reavaliado a cada mudança da lista (pagamento, cancelamento, ressincronização após 409) e uma reserva entra ou sai conforme casa, sem reordenação ao vivo.
- **Campo:** uma barra única acima da lista com a busca e o "Ordenar:", que quebra linha no mobile: busca em largura total em cima, ordem embaixo. `<input type="search">` com `aria-label="Buscar reservas por nome ou contato"`, placeholder `"Buscar por nome ou contato"`, `min-height: 44px`, e o botão próprio de limpar (`aria-label="Limpar busca"`, 44×44, ícone `close`), visível só com texto. O "x" nativo do WebKit fica escondido (`::-webkit-search-cancel-button { display: none }`) para não haver dois. A barra aparece sempre que o evento tem reservas, mesmo quando a busca zera o resultado.
- **Estados vazios:** `reservas.length === 0` → o "Nenhuma reserva" atual, sem barra. `visiveis.length === 0` com busca → `EmptyState` com `icon="search_off"` e `title={`Nenhuma reserva encontrada para “${busca.trim()}”.`}`, e um `Button` "Limpar busca" como `children`, com `style="height: 44px;"` (o `Button` padrão do m3-svelte tem 40px; frontend-svelte.md §Alvo tocável; R3-W2). Nesse estado o botão "x" da barra (`aria-label="Limpar busca"`) também está visível, então há **dois** botões com o mesmo nome acessível. É aceitável (os dois fazem a mesma coisa), mas todo locator de teste precisa ser escopado: o do estado vazio dentro de `getByRole("status", { name: /Nenhuma reserva encontrada/ })` (o `EmptyState` tem `role="status"` e `aria-label={title}`) (R3-W1).
- **Reset:** não há persistência (nem `localStorage`, nem query). Trocar de evento já remonta a página (`+layout.svelte`, verificado), e sair da tela desmonta o componente. As duas coisas zeram o `$state` sem código extra (decisão da Liz: zera ao sair).
- **Divergência registrada com o Analyst:** o Analyst fala de reservas que chegam "pelo tempo real". A lista de Reservas **não é realtime** (`api.listReservas` no `onMount`; comentário "página não-realtime"). O requisito vale para as mudanças que a lista de fato recebe (D11 acima), e nenhuma assinatura nova é criada (fora de escopo).

### D12 — Folha de takeout (já no working tree)

Totais inline no `<th>` (`Tradicional ×N`) e linhas em branco com `&nbsp;` em todas as células já estão implementados no working tree antes da Fase 2 (`folha-takeout/+page.svelte` e uma asserção em `e2e/folha-takeout.test.ts`). O Coder **não refaz**: só preserva ao adicionar a anotação (D8) e atualiza as BRs (Passos 31–32). O `git diff` atual dos dois arquivos é a referência.

## Contrato de API

Nenhuma rota nova. Três rotas existentes ganham o campo `anotacao` e perdem `items[].notes`. As permissões não mudam (`requireAlmoco`, `roles.almoco`, checado antes de I/O e já presente em cada service).

| Método | Rota | Request body (delta) | Response (delta) | Auth | Papel mínimo |
|--------|------|----------------------|------------------|------|--------------|
| POST | `/api/v1/almoco/eventos/{id}/reservas` | `+ anotacao?: string` (ausente = `""`); `items[].notes` removido (ignorado se vier) | `Reserva` com `+ anotacao: string`, sem `items[].notes` | `RequirePrincipal` | `roles.almoco` |
| PATCH | `/api/v1/almoco/eventos/{id}/reservas/{reservaId}` | `+ anotacao?: string` (full replace: ausente = `""` = apaga); `items[].notes` removido | idem | idem | idem |
| POST | `/api/v1/almoco/eventos/{id}/reservas/{reservaId}/divisao` | `left.anotacao?`, `right.anotacao?` (autoritativos por lado, D3) | `{ original, nova }`, cada uma com `anotacao` | idem | idem |
| GET | `/api/v1/almoco/eventos/{id}/reservas` | — | cada `Reserva` com `anotacao` (`""` para antigas) | idem | idem |
| (demais) | pagamentos, check-in, cancelamento | sem mudança | a `Reserva` devolvida carrega `anotacao` preservada | idem | idem |

**Novo erro (400, antes de I/O):** `"A anotação pode ter no máximo 500 caracteres."`, quando a anotação, depois do trim, tem mais de 500 runas. Vale para POST, PATCH e cada lado da divisão. Nada é gravado.

**Precedência dos 400:** a ordem atual não muda. POST: `pessoaId` ausente/vazio → `validateReservaPayload` (`MsgReservaSemItem` ganha de anotação longa) → anotação. PATCH: `validateReservaPayload` → anotação → `pessoaId` null/"" (R1-W1).

## Modelo de dados Firestore

| Coleção | Campo | Mudança |
|---------|-------|---------|
| `eventos/{id}/reservas/{reservaId}` | `anotacao: string` | **Novo**, opcional na leitura (ausente = `""`) e sempre gravado por `reservaData`. Sem índice: não há consulta por ele, e a busca é no cliente e não o usa. |
| `eventos/{id}/reservas/{reservaId}` | `items[].notes` | **Deixa de ser lido e escrito.** Documentos antigos que o têm são ignorados, e a próxima gravação (`tx.Set` do documento inteiro) o remove. Sem migração (Analyst: sem dado a preservar). |

- **`firestore.rules`:** sem mudança. A regra de leitura de `reservas` é por documento (`roles.almoco != null`), não por campo, e o `onSnapshot` do Caixa passa a ver `anotacao` automaticamente. Não há escrita pelo cliente.
- **`firestore.indexes.json`:** sem mudança.
- **Importador** (`importacao/executor_almoco.go`): chama `CreateReserva` sem `Anotacao` → `""`. Não usava `Notes`, então não muda.

## Smoke end-to-end (Playwright)

**Aplica? Sim.** A feature muda interações multi-passo em quatro telas (criar, editar, dividir e Caixa com a anotação; busca; chips). Unit + check + build não provam o "sujo" via `beforeNavigate`, a renderização sem `{@html}` nem o filtro de busca na página (L-001).

- **Matriz de acesso por role:** nenhuma rota nem guard novo. As rotas tocadas já estão cobertas em `e2e/reservas.test.ts` (lista e nova, `almoco`), `e2e/vinculo-editavel.test.ts` (edição), `e2e/divisao.test.ts`, `e2e/caixa.test.ts` e `e2e/folha-takeout.test.ts`, com os redirecionamentos de `atendimento`/`atendente`/`roles = {}` em `smoke.test.ts`. **Não duplicar:** o arquivo novo roda só com `role: "almoco"`.

  | Rota | almoco: voluntario | atendimento: voluntario | atendimento: atendente | roles = {} |
  |------|--------------------|-------------------------|------------------------|------------|
  | `/almoco/eventos/{id}/reservas` (+ `/novo`, `/{rid}`, `/{rid}/dividir`) | acessa (testes acima) | redireciona (smoke.test.ts) | redireciona | `/espera` |
  | `/almoco/caixa`, `/almoco/folha-takeout` | acessa (caixa/folha-takeout.test.ts) | redireciona | redireciona | `/espera` |

- **Happy-paths** em `frontend/e2e/reservas-anotacao-vagas.test.ts`. O seed é por REST com `Bearer owner`, copiando `seedDivisao` de `e2e/divisao.test.ts`, ids com prefixo `e2e-anotacao-`, e é idempotente: limpa subcoleção, evento e pessoas antes e depois, e re-semeia em `beforeEach`. Seed: evento com `meatCapacity: 90, meatRemaining: 9, veganCapacity: 10, veganRemaining: 0` e preços; 3 Pessoas ("Maria Souza E2E Anot", contato `(416) 555-0142`; "Omar Lima E2E Anot", contato `647 222 3333`; "João Neto E2E Anot", sem contato); 3 reservas. A de Maria tem `anotacao: "chega às 13h\npaga o da mãe também"`, um item `takeout-completo` tradicional ×1 com `notes: { stringValue: "sem couve" }` (dado legado) **e** um item `simples`/`adulto` ×1 (dine-in): a divisão do cenário 6 move o take-out para a direita, e o lado esquerdo precisa ficar com algum valor efetivo, senão o servidor responde 400 "lado esquerdo precisa de ao menos um valor efetivo" (RSV-020, `split_service.go` ~L287) (R1-B2). Omar não tem anotação e tem um item take-out; João é só dine-in com `anotacao: "<b>negrito</b>"`. `updatedAt` semeado com Omar **mais antigo** que Maria e João, para que "Omar primeiro" no cenário 4 prove a subida ao topo (R1-N5). **Data do evento** dentro da janela ativa (+7 dias) e `clearAllEventos` antes do seed (L-003, mesmo padrão de `caixa-produtos-inline.test.ts`), porque o Caixa e a Folha abrem o evento ativo mais próximo. Conferir como `folha-takeout.test.ts` escolhe o evento e copiar.
  1. **Chips:** a lista mostra `Carne 9 / 90 vagas` com a etiqueta "acabando" e `Vegana 0 / 10 vagas` com "esgotada". A Nova reserva mostra os mesmos chips.
  2. **Nova reserva vazia + criar com anotação:** abrir Nova reserva → o resumo mostra o estado vazio, e "Criar reserva" fica desabilitado mesmo depois de selecionar uma pessoa nova e preencher a anotação. Adicionar 1 Simples Adulto → criar → o card na lista mostra a anotação. A asserção é sobre o card, **não** sobre o snackbar (testing.md §7).
  3. **Card, texto puro, legado:** o card de Maria mostra as duas linhas da anotação. O card de João mostra o literal `<b>negrito</b>` (`toContainText`) e não tem `b` dentro de `.anotacao`. A edição de Maria **não** tem botão "Obs.".
  4. **Edição suja e salvar:** abrir Omar pelo card → digitar a anotação → "Descartar" do topo → diálogo "Descartar alterações?" → "Continuar editando" → o texto ainda está lá → "Salvar" do topo → lista com Omar **primeiro** em "Última atualização" e a anotação no card. Depois, abrir Omar, apagar a anotação, redigitar o mesmo texto e "Descartar" → volta sem diálogo (voltou ao original = limpo).
  5. **Busca:** digitar "mar" → aparecem Maria e Omar e some João. "5550142" → só Maria. "joao" → só João (acento). "xyz" → "Nenhuma reserva encontrada para “xyz”." → "Limpar busca" **do estado vazio**, com o locator escopado ao `getByRole("status", { name: /Nenhuma reserva encontrada/ })`, porque o "x" da barra tem o mesmo nome acessível e um `getByRole("button", { name: "Limpar busca" })` global falha em strict mode (R3-W1) → as 3 voltam. Depois, digitar "joao" e limpar pelo "x" da barra (escopado à barra) → as 3 voltam. Digitar "maria", abrir Maria pelo card e voltar com `page.goBack()` (sem mudanças) → campo vazio, 3 cards (decisão: zera ao sair).
  6. **Divisão:** abrir Maria → Dividir → os dois campos de anotação nascem com o texto de Maria. Editar o da direita para "só a mãe", alocar o item take-out à direita e confirmar → na lista, os dois cards com as anotações esperadas.
  7. **Caixa:** em `/almoco/caixa` no evento semeado, a linha de Maria mostra a anotação com `title` contendo o texto inteiro. Abrir a expansão de edição de Omar → mudar a anotação → tentar abrir a de Maria → o Caixa recusa por rascunho sujo (`tentarAbrir` Case 3: a expansão de Omar continua aberta com o texto digitado; asserir isso e não o snackbar) → Salvar → a linha de Omar mostra o texto novo (via `onSnapshot`).
  8. **Folha de takeout:** a folha do evento mostra a anotação de Maria em `.anotacao` dentro da célula Nome. A célula tradicional de Maria mostra `1 completa`, e **não** "sem couve" nem `[`. João (só dine-in, com anotação) não aparece.
- **Seed novo?** Nenhum role novo: reusa `almoco` de `e2e/users.ts`. Os dados ficam no próprio arquivo.
- **Regressões no e2e existente** (Passo 33). Todo teste que clica "Criar reserva" contando com o Simples Adulto semeado quebra, porque o botão passa a nascer desabilitado (R1-B1, levantamento por `grep -n "Criar reserva\"" e2e/`):
  - `e2e/reservas.test.ts`: L178-216 (comenta e usa o item semeado: o primeiro clique passa a dar ×1 e não ×2, e o `"Remover um Simples Adulto"` some, L216); L235-241 ("Visibilidade E2E", submete sem adicionar item); L262-268 ("Cancelar E2E", idem); L290-320 (G2-1 "Totais E2E", idem; e lê `.valor`, ver D9); L341-342 (override vegano: o `"Remover um Simples Adulto"` some e o clique falha); L396-403 ("Catálogo E2E", "Submete com o seed padrão"). Em cada um, adicionar 1 Simples Adulto antes de submeter (ou remover o clique de remoção), sem mudar o que o teste prova. L157-171: as asserções `toContainText("90")`/`"10"` nos chips continuam valendo com `N / M`; conferir.
  - `e2e/contato-whatsapp.test.ts:227` (submete contando com o item semeado: adicionar 1 Simples Adulto antes).
  - `e2e/caixa-produtos-inline.test.ts:332-351` cria só com o pudim (produto habilita o botão) e não asserta valor depois; deve passar sem mudança, e o `getByText("×1")` fica até mais estável sem o item semeado. Conferir. `catalogo-pessoas-consistencia`, `vinculo-obrigatorio-almoco` e `vinculo-editavel` clicam "Adicionar Simples Adulto" sobre o seed e passam a criar com ×1 em vez de ×2: conferir se algum asserta quantidade ou valor. Rodar a suíte e2e inteira (`just e2e`) no fim.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/src/lib/vagas.ts` | `estadoVagas`, `formatRestante`, `rotuloVagas` (D9) |
| `frontend/src/lib/vagas.test.ts` | Casos da tabela de edge cases do Analyst (9/90, 10/90, 0.5/90, 0, −3, 0/0, 1/1) |
| `frontend/src/lib/reservasBusca.ts` | `filtrarReservas` (D11) |
| `frontend/src/lib/reservasBusca.test.ts` | Acento, caixa, trecho, dígitos, multi-termo, vazio/espaços, contato vazio, ordem preservada, entrada não mutada |
| `frontend/src/lib/components/AnotacaoField.svelte` | Campo de anotação compartilhado (D7) |
| `frontend/src/lib/components/AnotacaoField.test.ts` | Label, `maxlength=500`, contador, bind |
| `frontend/src/lib/components/ReservaCardAnotacao.test.ts` | Anotação no card: aparece inteira com quebras, ausente quando vazia, `<b>` literal. Nome diferente de `ReservaCard.test.ts` porque `reservaCard.test.ts` já existe e colide por caixa (TS1261, lição da `reservas-ordenacao-salvar`) |
| `frontend/e2e/reservas-anotacao-vagas.test.ts` | Smoke (§Smoke) |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/almoco/reserva_types.go` | Sai `Notes` de `ReservaItem`/`ReservaItemPayload`; `Anotacao string \`json:"anotacao"\`` em `Reserva`, `ReservaPayload` (comentário: full replace, D3) e `SplitSide` (comentário: autoritativo, sem herança, D3) |
| `backend/internal/almoco/service.go` | `const MsgAnotacaoLonga` (D2) |
| `backend/internal/almoco/reserva_service.go` | `normalizarAnotacao`; `snapToReserva` lê `anotacao` e deixa de ler `notes`; `reservaData` grava `anotacao` e deixa de gravar `notes`; `payloadToItems` sem `Notes`; `CreateReserva`/`UpdateReserva` normalizam pré-I/O e gravam; sufixo de audit em `UpdateReserva` (D4) |
| `backend/internal/almoco/split_service.go` | `validateSplitStructural` valida a anotação de cada lado; `leftReserva`/`rightReserva` recebem a anotação normalizada; saem as cópias de `Notes` |
| `backend/internal/almoco/reserva_service_test.go` | Unit de `normalizarAnotacao`; 400 pré-I/O em Create/Update com `NewService(nil)` |
| `backend/internal/almoco/split_service_test.go` | 400 de anotação longa em `validateSplitStructural` (cada lado) |
| `backend/internal/almoco/reserva_handler_test.go` | POST e PATCH com anotação de 501 → 400 com a mensagem pt-BR, no padrão do arquivo. Com papel `almoco`, o `InjectPrincipal` lê o Firestore: esses testes rodam sob emulador (`just test-emu`), como os vizinhos do arquivo (R2-W1) |
| `backend/internal/almoco/reserva_integration_test.go` | Criar com espaços nas pontas → gravado cortado; PATCH muda → `updatedAt` sobe + audit com `"; anotação alterada"`; PATCH sem a chave → `""`; doc legado com `items[].notes` lê sem erro e perde o campo após PATCH; anotação sobrevive a `RegisterPayment`, `SetCheckin` e `UnsetCheckin` |
| `backend/internal/almoco/split_integration_test.go` | Lados com anotações distintas e `""` gravados como enviados |
| outros `*_test.go` do pacote `almoco` (e `importacao`) que usam `Notes:` | Remover o campo (o compilador aponta; `reserva_vinculo_integration_test.go:148` grava `notes` por mapa cru, e fica como dado legado) |
| `frontend/src/lib/types.ts` | `ReservaItem` sem `notes`; `Reserva` com `anotacao: string` |
| `frontend/src/lib/api.ts` | `ReservaItemPayload` sem `notes`; `anotacao: string` (obrigatório, R1-W3) em `CreateReservaPayload`, `UpdateReservaPayload` e `SplitSidePayload` |
| `frontend/src/lib/realtime/reservas.ts` | `normalizeItems` sem `notes`; `normalizeReserva` com `anotacao: String(data.anotacao ?? "")` |
| `frontend/src/lib/reservaItens.ts` (+ `.test.ts`) | Sai `setItemNotes`; `addItem` sem `notes: ""`; comentário do `decrementItem` sobre notes sai |
| `frontend/src/lib/reservaDraft.ts` (+ `.test.ts`) | `ReservaDraft.anotacao` obrigatório; `reservaDraftDirty` compara `anotacao` com trim, não `notes` (D6) |
| `frontend/src/lib/split.ts` (+ `.test.ts`) | `SplitSideState.items` sem `notes` |
| `frontend/src/lib/folhaTakeout.ts` (+ `.test.ts`) | `FolhaReserva`/`LinhaFolha` com `anotacao`; `celulaTakeout` só `N completa` (D5/D8); comentário de vocabulário CXA-010 atualizado |
| demais `frontend/src/**/*.test.ts` com fixture `notes:` em item de reserva | Remover o campo e adicionar `anotacao: ""` onde o literal é `Reserva`/`RawReserva` (o `npm run check` aponta: `apagar`, `checkin`, `identidadeReservas`, `cozinhaPreparo`, `caixaTable`, `api`, `reservaCard`, `ReservaCardCarimbo`, …) |
| `frontend/src/lib/components/VagasRestantes.svelte` (+ `.test.ts`) | Props de capacidade, formato `N / M vagas`, três estados (D9) |
| `frontend/src/lib/components/ReservaItemsEditor.svelte` (+ `.test.ts`) | Sai o botão "Obs.", o `textarea` por linha, `obsAbertas`/`toggleObs` e o import de `setItemNotes`; os testes de Obs. saem |
| `frontend/src/lib/components/ReservaCard.svelte` | Bloco `.anotacao` (D8) |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/+page.svelte` | Chips com capacidade; barra de busca + ordem; `visiveis`; estado vazio da busca (D9, D11) |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/novo/+page.svelte` | `items = []`; chips com capacidade; `AnotacaoField`; `anotacao` no payload |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/+page.svelte` | Estado `anotacao` semeado de `found.anotacao`; seed/draft com `anotacao`; `AnotacaoField`; payload; sai `notes` |
| `frontend/src/routes/(app)/almoco/eventos/[id]/reservas/[reservaId]/dividir/+page.svelte` | `leftAnotacao`/`rightAnotacao` semeados de `reserva.anotacao`; `AnotacaoField` em cada lado (labels "Anotação (original)"/"Anotação (nova)" ou o rótulo de lado que a tela já usa); payload; saem as 4 cópias de `notes` |
| `frontend/src/routes/(app)/almoco/caixa/+page.svelte` | `edAnotacao`/`wiAnotacao`; `SEED_WALKIN_VAZIO.anotacao = ""`; `abrirEdicao`/`fecharExpansao`/`resetWalkIn`/`expansaoAbertaSuja`/`walkInSujo` com o campo; payloads de `salvarEdicao`/`adicionarWalkIn`; `AnotacaoField` na expansão e no walk-in; `.anotacao-linha` na `td-nome`; sai `notes` em `abrirEdicao` |
| `frontend/src/routes/(print)/almoco/folha-takeout/+page.svelte` | Anotação na célula Nome (D8). **Preserva** as mudanças já presentes no working tree (D12) |
| `frontend/e2e/reservas.test.ts`, `contato-whatsapp.test.ts`, `caixa-produtos-inline.test.ts` (+ conferir `catalogo-pessoas-consistencia`, `vinculo-obrigatorio-almoco`, `vinculo-editavel`) | Regressões da Nova reserva vazia (§Smoke) |
| `docs/business-rules/almoco-fraterno/reservas.md` | RSV-003 sem `notes`; BRs novas: anotação (texto, limite, trim, divisão, onde aparece), Nova reserva vazia, chips `N / M` com estados, busca da lista |
| `docs/business-rules/almoco-fraterno/caixa.md` | CXA-008 (totais inline no cabeçalho), CXA-009 (colunas atuais: Nome com anotação, Contato, três tipos), CXA-010 (saem as linhas "com nota"; exemplo do ` + ` sem nota), CXA-011 (mesma altura), nova BR-ALM-CXA-027 (a última existente é a 026) da anotação na linha do Caixa e nas expansões |
| `docs/design.md`, `docs/journeys-reservador-feijoada.yaml` | Menções ao `notes`/nota por item (design.md ~L127 e ~L447; journeys ~L24, ~L119–121, ~L417, ~L482–488) passam a apontar a anotação da reserva (R1-W4, R2-W2) |
| `specs/STATE.md` | Nota de refinamento sob AD-036 item 4 (contrato do `VagasRestantes`) e registro da anotação substituindo `items[].notes` (Passo 32c, R2-N3) |

## Dependências entre passos

- **Backend:** 1 → 2 → 3 → 4 → 5 (tipos, constante, services; o 5 deixa o pacote compilando e `go vet` limpo). Os testes 6–10 dependem do 5.
- **Frontend `$lib`:** 11 (contrato TS) vem antes de 12–16, 19 e de todos os componentes e rotas. 17 e 18 são novos e independentes do 11.
- **Componentes:** 20 (`AnotacaoField`) antes de 25–28; 21 (`VagasRestantes`) antes de 24–25; 22 (`ReservaItemsEditor`) depois de 13; 23 depois de 11.
- **Rotas:** 24 depende de 18 e 21; 25 de 20 e 21; 26 de 14 e 20; 27 de 15 e 20; 28 de 12, 14 e 20; 29 de 16.
- **Gate do frontend (30):** depois de 11–29. **`npm run check` só precisa estar limpo a partir do Passo 30.** Remover `notes` do contrato (11) quebra a checagem de tipos em arquivos que só passos posteriores tocam. Antes disso, o "done" de cada passo é o Vitest do módulo e o `svelte-check` sem erro **no arquivo do passo**.
- **Frontend × backend:** as rotas (24–29) e os e2e (33–34) precisam do backend com `anotacao` (3–4) para o fluxo real. Os testes unitários do frontend não precisam.
- **Docs (31–32c):** independem do código; fazer depois do 30, para descrever o que foi entregue.
- **E2E (33–34) e gate final (35):** depois de tudo.

## Paralelização

- **Trilhas independentes:** backend (1–10) ‖ frontend `$lib` novos (17, 18) ‖ docs (31–32c).
- Depois do 11, são paralelizáveis entre si: 12, 13, 14, 15, 16, 20, 21, 23. Cada um toca só o próprio arquivo e o seu teste.
- **Locks de arquivo:**
  - 19 (varredura de fixtures) toca vários `*.test.ts`. Não rodar em paralelo com 13–16, que editam `reservaItens.test.ts`, `reservaDraft.test.ts`, `split.test.ts` e `folhaTakeout.test.ts`. O 19 vem **depois** deles e pula esses quatro arquivos, e pula também `ReservaItemsEditor.test.ts` e `VagasRestantes.test.ts`, que são dos Passos 22 e 21 e podem estar em edição em paralelo (R2-N2).
  - 22 e 13: o 22 remove o import de `setItemNotes` que o 13 apaga; fazer em sequência (13 → 22).
  - 5 toca `*_test.go` do pacote; não paralelizar com 6–10, que editam `reserva_service_test.go`, `split_service_test.go`, `reserva_handler_test.go` e `*_integration_test.go`.
  - 28 (`caixa/+page.svelte`, 1866 linhas) é um passo só, nunca dividido entre agentes.
- **Worktree:** com um só Coder, trabalhar direto na branch atual (`develop`, que é a do hotfix). Usar worktree só se houver mais de um agente na Fase 4 (CLAUDE.md). O working tree já tem mudanças da Folha (D12): numa worktree, levá-las junto (commitar antes de criar, ou copiar os dois arquivos), senão o Passo 29 parte de uma base sem elas.

## Riscos e questões em aberto

1. **Anotação apagada por cliente desatualizado (D3).** O PATCH e a divisão são full replace, e um SPA antigo em cache, aberto durante o deploy, não manda `anotacao` e gravaria `""`. **Aceito:** antes do deploy não existe nenhuma anotação para perder, e o primeiro reload pega o SPA novo. A alternativa (`json.RawMessage` com ausente = preserva, como `pessoaId`) quebraria a simetria com o resto do payload só por causa de uma janela de minutos. **Decidido pela Liz (2026-11-28): mantém simples.**
2. **Ponto único de preservação (D1).** Se alguma mutação futura gravar a reserva sem passar por `snapToReserva` → `reservaData`, a anotação se perde em silêncio. O Passo 9 cobre as mutações atuais (pagamento e check-in), e o comentário em `reservaData` deve dizer que todo campo novo entra nos dois lados.
3. **`maxlength` × limite do servidor (D2).** O navegador conta unidades UTF-16 antes do trim. O servidor conta runas depois do trim. Emoji conta 2 no navegador e 1 no servidor. Os dois desvios deixam a tela **mais restrita**, nunca menos, e o 400 continua inalcançável pela UI. Efeito colateral: o caso do Analyst "500 caracteres + espaços nas pontas = aceito" só vale na API. Na tela, os espaços consomem o `maxlength`. **Aceito pela Liz (2026-11-28).**
4. **Busca × "tempo real" (D11).** O Analyst pressupõe tempo real na lista de Reservas, mas a lista não é realtime. O plano cumpre o requisito nas mudanças que a lista recebe e não cria assinatura nova. Registrado como divergência. **Decidido pela Liz (2026-11-28): a lista fica sem tempo real; lista realtime seria outra feature.**
5. **Linha do Caixa com `nowrap` + ellipsis numa `<td>`.** Em tabela com `table-layout: auto`, o `max-width: 100%` de um filho pode não conter o texto: a coluna cresce em vez de cortar. Se acontecer, o Coder limita a largura do span (por exemplo, `max-width: 28ch`) ou usa `display: -webkit-box; -webkit-line-clamp: 1`, e confere visualmente no `just dev`.
6. **Altura das linhas na Folha.** A anotação deixa a **linha daquela reserva** mais alta. As 5 em branco continuam com a altura de uma linha sem anotação, como decidido. Conferir na impressão (pré-visualização) que a anotação não quebra a página no meio da linha (`break-inside: avoid` no `<tr>`, se ainda não existir).
7. **Varredura de fixtures (Passo 19).** É o único passo multi-arquivo. É mecânico e guiado pelo compilador (remover `notes`, acrescentar `anotacao: ""` onde o tipo exige), sem decisão de design. Fica num passo só porque partir em um passo por arquivo não teria condição de "done" individual.
8. **Chips sem tempo real na lista.** A lista de Reservas carrega o evento uma vez (não é realtime), então o chip não se atualiza sozinho depois de uma ação na própria tela. É o comportamento de hoje (o Analyst diz "atualiza como hoje"); nada muda.

Questões em aberto para a dona: nenhuma. Confirmados pela Liz em 2026-11-28: Riscos 1, 3 e 4, a posição do campo (D7: logo depois da pessoa) e o audit sem o texto (D4).

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente (só estende `almoco`)
- [x] Contrato de API definido antes de qualquer código
- [x] Mudança de Firestore identificada (campo `anotacao`; `items[].notes` abandonado; rules e indexes sem mudança)
- [x] Auth + checagem de role antes de I/O incluídas no plano (inalteradas; validação da anotação também pré-I/O)
- [x] Mutação com audit usa batch/transaction (as transações existentes; sufixo no mesmo `tx.Create`)
- [x] CORS considerado: sem mudança de origem
- [x] Plano de teste cobre service (sem emulator), handler (httptest) e integration
- [x] Smoke e2e decidido explicitamente (aplica; escopo, seed e regressões definidos)
- [x] Nenhum passo modifica vários arquivos não relacionados (exceção justificada: Passo 19, Risco 7)
- [x] Oportunidades de paralelização e file locks declarados
- [x] Frontend: nenhum guard reativo novo; `beforeNavigate` existente reaproveitado via `reservaDraftDirty`; nenhum store novo
- [x] pt-BR em mensagens de erro retornadas e em toda string de UI nova
