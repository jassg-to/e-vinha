# Analyst: Reservas do Almoço — ordenação da lista e Salvar/Descartar no topo da edição

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Medium

Pedido da dona do domínio (Liz, 2026-11-26), palavras dela:

> "(1) add a way to sort alphabetically and to sort by reservation last update. (2) At the top of the page there's "back" only. I want it to be save (save and close) or discard (close without saving) instead."

Persona atendida: **Reservador da Feijoada** (`roles.almoco: "voluntario"`, sem subdivisão — BR-ACL-005), na semana anterior ao evento, celular ou computador ([docs/user-personas.md](../../docs/user-personas.md)). Ele trabalha com dezenas de reservas (a carga real tinha 66 num evento) e hoje:

1. **Não consegue achar uma reserva pelo nome nem ver o que mexeu por último.** A lista de reservas de um evento (`/almoco/eventos/{id}/reservas`) vem sempre na ordem de criação (o backend ordena por `createdAt` crescente) e não oferece nenhum controle de ordenação.
2. **Na tela de edição de uma reserva (`/almoco/eventos/{id}/reservas/{reservaId}`), o topo só tem a seta "voltar".** Os botões "Salvar" e "Voltar" ficam no pé do formulário — no celular, abaixo da grade de itens, do vínculo de pessoa e do A pagar. Quem rola até o fim para salvar, ou toca a seta do topo achando que salva, perde a edição em silêncio: a seta não pergunta nada e não salva.

Por que Medium e não Small: são duas telas e mais de três arquivos, há comportamento novo de proteção contra perda de edição e a ordenação introduz um controle novo na lista. Não há padrão arquitetural novo nem mudança de backend obrigatória (ver *Questões resolvidas*, `updatedAt`), então não sobe para Large.

## Escopo

**Incluído:**

- Lista de reservas de um evento (`/almoco/eventos/{id}/reservas`; o atalho `/almoco/reservas` só redireciona para ela): controle para escolher a ordem entre **alfabética por nome** e **última atualização**.
- Tela de edição de reserva (`/almoco/eventos/{id}/reservas/{reservaId}`): o topo passa a oferecer **Salvar** (salva e fecha) e **Descartar** (fecha sem salvar) no lugar da seta "voltar".
- Proteção contra descarte acidental de edição não salva nessa tela (ver *Comportamento* §2 e Q5).

**Excluído (não-objetivos):**

- Tela do Caixa (`/almoco/caixa`): já tem ordenação por coluna própria (BR-ALM-CXA-006) e edição inline — não muda.
- Filtro ou busca por nome na lista de reservas. Ela pediu ordenar, não filtrar. Fica como possível pedido futuro.
- Outras ordens (por A pagar, por check-in, por data de criação como opção explícita). A ordem de criação deixa de existir como ordem da tela.
- Telas "Nova reserva" e "Dividir reserva", e a tela de edição de evento (`/almoco/eventos/{id}`): ficam como estão (Q3 — só a edição de reserva).
- Sincronizar a ordem escolhida entre aparelhos ou guardá-la no perfil do usuário (Q1 — fica só no aparelho).
- Mudar a ordem que a API devolve: a ordenação é da tela.
- Desfazer a correção inline de nome/telefone da `Pessoa` feita de dentro da tela de edição (o `VinculoPessoaControl` grava no catálogo na hora — P9). Descartar a reserva não desfaz essa correção (ver *Edge cases*).
- Mudar o que conta como "atualização" no backend (Q2 — vale o `updatedAt` atual).
- Atualização em tempo real da lista (`onSnapshot`). A página continua não-realtime.

## Comportamento

### 1. Ordenação da lista de reservas

- Quando o usuário abre a lista de reservas de um evento, o sistema deve mostrar um controle visível de ordenação, junto da lista, com as opções **"Nome (A–Z)"** e **"Última atualização"**.
- Quando o usuário escolhe "Nome (A–Z)", o sistema deve ordenar as reservas pelo nome exibido (o nome resolvido da `Pessoa` vinculada — BR-ALM-RSV-027), em ordem alfabética pt-BR (sem diferenciar maiúsculas, minúsculas e acentos; "Álvaro" junto de "Alvaro", antes de "Bruno").
- Quando o usuário escolhe "Última atualização", o sistema deve ordenar as reservas da atualizada mais recentemente para a mais antiga.
- Quando a lista está ordenada por "Última atualização", cada reserva deve mostrar quando foi atualizada pela última vez ("Atualizada dd/MM HH:mm", hora de Toronto, 24h), para a ordem não parecer arbitrária (Q4).
- Quando o usuário troca a ordem, o sistema não deve recarregar a lista do servidor nem fechar a área de pagamento ou de cancelamento aberta. Só a ordem muda.
- Quando uma ação na própria lista (registrar, editar ou revogar pagamento) altera uma reserva, o sistema deve atualizar os dados e o carimbo dessa reserva **sem mudá-la de lugar**. A posição só é recalculada quando a lista é carregada de novo (abrir a tela, voltar da edição, recarregar a página, trocar de evento) ou quando o usuário troca a ordem (Q4). A reserva não "pula" debaixo do dedo.
- Quando o usuário sai da lista (abre uma reserva, por exemplo) e volta, a ordem escolhida deve ser mantida. A última escolha fica lembrada **neste aparelho/navegador**: sobrevive a recarregar a página, a fechar o navegador e a trocar de evento (Q1). Não é sincronizada entre aparelhos nem entre usuários.
- Quando o usuário troca de evento pelo seletor, a ordem escolhida deve ser mantida no outro evento.
- **Ordem padrão** (aparelho sem escolha lembrada): **"Última atualização", mais recente primeiro** (Q1, decisão da Liz).

### 2. Salvar / Descartar no topo da edição de reserva

- Quando a tela de edição de reserva está carregada, o topo deve mostrar duas ações rotuladas — **"Salvar"** e **"Descartar"** — no lugar da seta "voltar".
- Quando o usuário toca "Salvar" (topo), o sistema deve se comportar exatamente como o "Salvar" do pé de hoje: mesmas validações (vínculo de `Pessoa` obrigatório, ao menos um item ou produto), mesmo fluxo de override quando o servidor responde 409 (confirmação com o motivo, BR-ALM-RSV-008), e, em caso de sucesso, mensagem "Reserva atualizada." e volta para a lista de reservas do evento.
- Quando o salvamento falha (400, 404, 409 já confirmado, rede), o sistema deve **permanecer na tela** com a edição intacta e mostrar o erro, como hoje.
- Quando "Salvar" está indisponível pelas mesmas regras de hoje (salvando, sem `Pessoa`, sem item nem produto), o "Salvar" do topo deve ficar indisponível igual.
- Quando o usuário toca "Salvar" sem ter mudado nada, o sistema deve fechar a tela e voltar à lista **sem gravar nada** — a reserva não ganha `updatedAt` novo nem audit por ter sido só aberta (Q6).
- Quando o usuário toca "Descartar" **sem** alterações não salvas, o sistema deve voltar à lista imediatamente, sem pergunta.
- Quando o usuário toca "Descartar" **com** alterações não salvas, o sistema deve pedir confirmação antes de jogar a edição fora ("Descartar alterações desta reserva?" — Descartar / Continuar editando). Confirmar volta à lista sem salvar; cancelar fica na tela com a edição intacta (Q5).
- Quando o usuário tenta sair da tela por **qualquer outro caminho** com alterações não salvas — voltar do navegador/celular, gesto de voltar, menu de navegação, link para outra tela, recarregar ou fechar a aba — o sistema deve pedir a mesma confirmação antes de sair (Q5). Onde o navegador só permite o aviso nativo dele (recarregar/fechar a aba), vale o aviso nativo.
- Depois de um "Salvar" bem-sucedido, a saída para a lista não pede confirmação.
- "Alterações não salvas" = itens, produtos, acréscimo avulso ou `Pessoa` vinculada diferentes do que veio do servidor ao abrir a tela — o mesmo critério de "rascunho sujo" que o Caixa já usa na edição inline.
- Quando um salvamento está em andamento, "Descartar" deve ficar indisponível (como o "Voltar" de hoje), para a resposta não chegar numa tela já fechada.
- **Pé do formulário** (Q3): continua com duas ações, **"Salvar"** e **"Descartar"**, idênticas às do topo (mesmo rótulo, mesmo comportamento, mesma disponibilidade). O "Voltar" do pé deixa de existir com esse nome.

## Regras e restrições

- Nenhuma mudança de permissão: as duas telas continuam acessíveis a quem tem `roles.almoco` (qualquer valor — BR-ACL-005); o ator de toda escrita continua vindo do `pessoas.Principal` do middleware.
- Nenhuma escrita nova: "Salvar" usa a mesma edição de reserva que já existe, com o mesmo audit no mesmo batch/transaction (AD-002). Ordenar é só leitura e só no cliente.
- "Última atualização" usa o carimbo `updatedAt` que toda reserva já tem (ver *Questões resolvidas*). A ordenação respeita os mesmos campos que a resposta da API já traz — sem leitura nova ao Firestore.
- Strings de UI em pt-BR; datas `dd/MM` + hora 24h, fuso de Toronto.
- Mobile-first (o Reservador usa celular): as duas ações do topo e o controle de ordenação têm alvo de toque ≥ 44px e cabem no topo de uma tela de 360px de largura sem esconder o título. Também deve funcionar no computador.
- As ações do topo têm rótulo em texto ("Salvar", "Descartar"), não só ícone — o pedido é justamente que o topo diga o que faz.
- A ordenação não muda nenhuma regra de negócio da reserva (BR-ALM-RSV-001..028).

## Edge cases

| Cenário | Comportamento esperado |
|----------|------------------------|
| Duas reservas com o mesmo nome (permitido — BR-ALM-RSV-027/028) | Ordem estável e determinística entre elas, igual a cada carregamento (desempate por última atualização mais recente, depois pelo id). |
| Reserva cuja `Pessoa` não resolve (placeholder de identidade ausente — BR-ALM-RSV-027) | Em "Nome (A–Z)", vai antes dos nomes com letra, como na folha do Caixa (BR-ALM-CXA-023). |
| Nomes com acento ou caixa diferente ("álvaro", "Alvaro", "ÁLVARO") | Ficam juntos na ordem alfabética pt-BR. |
| Reservas com o mesmo `updatedAt` (ex.: todas criadas por uma carga do importador, AD-066, ou numa divisão — os dois lados recebem o mesmo instante) | Desempate por nome A–Z. |
| Reserva só recebeu pagamento ou check-in no Caixa | Conta como atualização: sobe em "Última atualização" (todo caminho de escrita hoje atualiza `updatedAt` — ver *Questões resolvidas*; confirmado na Q2). |
| Reserva re-apontada por uma mesclagem de duplicatas de `Pessoa`, ou cujo vínculo foi curado por carona (P12) | Também conta como atualização (efeito do comportamento atual do backend). Aceito (Q2). |
| Correção de nome no catálogo de `Pessoas` (P9) | Não mexe no `updatedAt` da reserva: a reserva não sobe em "Última atualização", mas em "Nome (A–Z)" aparece no lugar do nome novo. |
| Lista vazia ou evento não encontrado | O controle de ordenação não aparece (nada a ordenar); estados vazios ficam como estão. |
| Usuário corrige nome/telefone da `Pessoa` inline na edição e depois toca "Descartar" | A correção da `Pessoa` já foi gravada no catálogo (é outra escrita, imediata) e **permanece**; só a edição da reserva é descartada. A confirmação de descarte não deve prometer desfazer isso. |
| Usuário digita no seletor de `Pessoa` sem selecionar (o vínculo fica vazio) e toca "Descartar" | Conta como alteração não salva (o vínculo mudou em relação ao do servidor): pede confirmação. |
| Usuário toca "Descartar" com o aviso de override (409) aberto | Mesma regra: se há alteração não salva, pede confirmação; confirmar fecha a tela sem forçar nada. |
| Reserva não encontrada ao abrir a edição | Como hoje: mensagem "Reserva não encontrada." e volta à lista. |
| Outra pessoa editou a mesma reserva enquanto esta tela estava aberta | Como hoje (sem detecção de concorrência na edição completa): o último "Salvar" vence. Fora de escopo. |
| Usuário usa o "voltar" do navegador/celular ou gesto de voltar com edição não salva | Pede a mesma confirmação do "Descartar"; confirmar sai, cancelar fica na tela com a edição intacta (Q5). |
| Tela estreita (360px) | Título "Reserva" e as duas ações cabem; se não couberem numa linha, as ações quebram para baixo do título, sem sumir. |

## Questões resolvidas

| Pergunta | Resposta |
|----------|----------|
| Quais telas? | (1) lista de reservas de um evento, `/almoco/eventos/{id}/reservas`; (2) edição de reserva, `/almoco/eventos/{id}/reservas/{reservaId}` — a única com cara de "tela de reserva" que tem só a seta no topo e Salvar/Voltar no pé. Caixa já ordena por coluna e edita inline (BR-ALM-CXA-006), então fica fora. |
| Existe carimbo de "última atualização" na reserva? | **Sim.** Toda reserva tem `updatedAt` (gravado no Firestore e devolvido pela API como `updatedAt`; o tipo `Reserva` do frontend já tem o campo). A criação grava `createdAt = updatedAt`; edição, pagamento (registrar, editar, revogar), check-in (marcar, desmarcar, retroativo), divisão (os dois lados) e mesclagem de `Pessoa` atualizam `updatedAt`. Cancelar apaga o documento. Reservas criadas pelo importador passam pela mesma criação, então também têm o carimbo. **Não precisa adicionar campo nem migrar dado** (Q2: toda escrita conta). |
| Quem pode usar? | Qualquer `roles.almoco` — as duas telas já são abertas a todo voluntário do Almoço (BR-ACL-005). Sem mudança de permissão. |
| Precisa de audit novo? | Não. Ordenar não escreve; "Salvar" é a mesma edição que já grava audit no mesmo batch (AD-002). |
| Precisa de `onSnapshot`? | Não. A lista é e continua não-realtime. |
| Mobile ou desktop? | Mobile-first (Reservador da Feijoada usa celular), funcionando também no computador. |
| Afeta `firestore.rules`, índices, CORS? | Não — ordenação no cliente, sobre a lista que a API já devolve inteira. |

### Decisões da dona (Liz, 2026-11-26)

| # | Pergunta | Decisão |
|---|----------|---------|
| Q1 | Ordem padrão e persistência | **(b), corrigida pela Liz:** padrão **"Última atualização", mais recente primeiro (decrescente)**; a última escolha fica lembrada **neste aparelho**. |
| Q2 | O que conta como "última atualização" | **(a)** Qualquer mudança na reserva, inclusive pagamento e check-in — o `updatedAt` que já existe. Sem backend. |
| Q3 | Botões do pé da edição | **(b)** O pé fica, com "Salvar" e "Descartar" idênticos aos do topo. Só na edição de reserva; "Nova reserva" e "Dividir" ficam como estão. |
| Q4 | Carimbo visível e reordenação | **(b)** Carimbo "Atualizada dd/MM HH:mm" visível em "Última atualização"; a lista só reordena ao recarregar ou trocar a ordem. |
| Q5 | Proteção contra perda da edição | **(a)** Confirmação no "Descartar" **e** em qualquer outra saída da tela (voltar do navegador/celular, menu, links, recarregar/fechar aba). |
| Q6 | "Salvar" sem mudança | **(a)** Só fecha, sem gravar nada. |

## Baseline git

Registrado no início da Fase 1. Não atualizar depois.

- **Branch:** develop (checkout principal); spec escrito na worktree `../.corkboard-wt/evinha-reservas-ordenacao-salvar`, branch `corkboard/reservas-ordenacao-salvar`, criada a partir desse HEAD
- **HEAD:** fd50fa2e6c3608469e634f8f7069a2137fe6a30a
- **Upstream:** origin/develop
- **Estado de sync:** em sync
- **Working tree:** limpa

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta (Q1–Q6 respondidas pela Liz em 2026-11-26)
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada
