# Analyst: Telefone padronizado e busca pelos últimos dígitos

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Large — mexe nas regras de gravação do catálogo de Pessoas e de Membros, na exibição de todo módulo que mostra contato (Almoço, Atendimento, Membros, Admin), nas buscas server-side e client-side, e faz uma migração one-time em dados reais de produção.

Hoje o contato de uma Pessoa (`contact`, BR-AF-AGD-020) é gravado exatamente como foi digitado ou importado. A chave E.164 (`phoneKey`) só serve para a busca. Por isso o mesmo tipo de dado aparece de formas diferentes na tela: na folha de take-out, uns aparecem como `+1 (416) 555-1234` e outros como `+14165551234`. Isso atrapalha a leitura de quem opera o Caixa/Take-out e de quem consulta o catálogo.

Também falta uma forma rápida de achar alguém pelo telefone. Hoje só o número completo acha a Pessoa no catálogo. Na prática, quem atende (Caixa, Recepção, Reservador, secretaria) costuma saber ou perguntar só o final do número: "qual o final do seu telefone?". A feature atende:

- **Caixa / Take-out (Almoço, desktop)** — lê a folha e a tabela do Caixa, e busca pessoa pelo final do número.
- **Reservador (Almoço, mobile)** e **Recepção / atendente (Atendimento)** — escolhem a Pessoa no `PessoaPicker` pelo final do número.
- **Secretário (Membros)** — busca membro pelo telefone.
- **Admin (Gestão)** — busca pessoa no catálogo, na auditoria, no vínculo de login e na mesclagem.

## Escopo

**Incluído:**

1. **Padronização na gravação** do contato da Pessoa (`pessoas.contact`). Um contato que classifica como telefone **e** canoniza passa a ser gravado em E.164 puro (`+14165551234`). Vale para todo caminho de escrita: criação, edição, preenchimento automático de contato vazio, mesclagem e importador.
2. **Padronização na gravação** do telefone de filiação de Membros (`membros.telefone`), com a mesma regra.
3. **Exibição formatada** em toda tela que mostra um desses dois campos quando o valor é telefone `+1` ou `+55`: `+1 (416) 555-1234`, `+55 (11) 98765-4321`, `+55 (11) 3456-7890`.
4. **Busca pelos últimos dígitos (4 ou mais)** em todo lugar onde hoje já dá para buscar por telefone:
   - `PessoaPicker` (busca server-side no catálogo), em todos os pontos de uso: reservas (nova, edição, divisão, walk-in do Caixa), agendamentos, recepção, passes, lista de membros (criação), catálogo de pessoas, filtro da auditoria, vínculo de login e mesclagem.
   - Busca da tabela do Caixa (client-side).
   - Busca da lista de reservas do evento (client-side; já casa trechos de dígitos e não pode regredir).
   - Filtro da Recepção (client-side). Hoje filtra só por nome e passa a casar também pelos dígitos do telefone (decisão da Liz no review, 2026-11-28).
5. **Lista de Membros:** a busca, que hoje só filtra por nome, passa a achar também pelo telefone, tanto pelo contato da Pessoa quanto pelo telefone de filiação (este último só para quem pode vê-lo).
6. **Migração one-time** dos contatos e telefones de filiação já gravados nos três ambientes (dev, test, prod), com modo de simulação (dry-run) que mostra quantos registros mudariam antes de gravar.
7. **Correção da inferência de país** para números de 11 dígitos que começam com `1` e não podem ser celular brasileiro (ver *Regras*). Ela é pré-requisito: a inferência passa a ser gravada no dado, e não fica mais só na chave de busca.
8. **Omnibar no `PessoaPicker`**: os dois campos de busca (nome e contato) viram uma caixa única. A criação de pessoa nova passa por um passo com nome e contato separados, pré-preenchidos (decisão da Liz, 2026-11-28).

**Excluído (não-objetivos):**

- Formatação ou agrupamento de números de outros países (fora de `+1`/`+55`). Eles continuam em E.164 puro, com o aviso de país que já existe.
- Busca por dígitos no meio do número (trecho que não é final) no `PessoaPicker`. Os filtros client-side que já casam trechos (lista de reservas) mantêm o que fazem hoje.
- Mudar a classificação do contato (telefone / username / Instagram / livre) ou a gramática de username.
- Validar ou recusar contato: a API continua aceitando qualquer string (BR-AF-AGD-020). Só muda a forma gravada do telefone canonizável.
- Máscara ao vivo enquanto se digita no campo.
- Mudar as telas consumidoras do `PessoaPicker` ou o contrato de props dele. A omnibar é interna ao componente.
- Mudar o snapshot de identidade do Agendamento ou da Reserva: ambos já leem a Pessoa por join (AD-046/P11), então herdam a padronização sem mudança própria.

## Comportamento

### Gravação

- Quando qualquer caminho grava o contato de uma Pessoa e o valor classifica como telefone e canoniza, o sistema deve gravar o contato em E.164 puro (`+` seguido só de dígitos), igual à chave de busca.
- Quando o valor classifica como telefone mas **não** canoniza (ex.: `555-1234`, 7 dígitos), o sistema deve gravar como veio (sem espaços nas pontas), como hoje.
- Quando o valor classifica como username, Instagram ou texto livre, o sistema deve gravá-lo como hoje, sem nenhuma mudança.
- Quando o telefone de filiação de um Membro é gravado (criação, edição, importador), o sistema deve aplicar a mesma regra.
- Quando a gravação normaliza o valor, a resposta da API e o registro de auditoria devem refletir o valor **gravado** (E.164), e não o digitado.

### Exibição

- Quando uma tela exibe um contato ou telefone de filiação em E.164 com país `+1` e 10 dígitos nacionais, o sistema deve mostrar `+1 (AAA) PPP-NNNN`.
- Quando o país é `+55` com 11 dígitos nacionais (celular), o sistema deve mostrar `+55 (DD) 9NNNN-NNNN`. Com 10 dígitos nacionais (fixo), deve mostrar `+55 (DD) NNNN-NNNN`.
- Quando o valor é E.164 de outro país, ou `+1`/`+55` com quantidade de dígitos fora do padrão, o sistema deve mostrar o E.164 puro, sem agrupar.
- Quando o valor não é telefone (username, Instagram, livre) ou é telefone não canonizável, o sistema deve mostrá-lo como está gravado.
- O link do WhatsApp continua funcionando igual: o destino não muda, só o texto exibido.
- Quando a pessoa sai de um campo de contato que contém um telefone canonizável, o campo deve passar a mostrar a forma formatada (hoje mostra o E.164 puro). A informação gravada é a mesma.
- Superfícies de exibição cobertas: folha de take-out, tabela e linha expandida do Caixa, lista e edição de reservas, cards e formulários de agendamento, recepção, passes, lista e detalhe de membros (contato e telefone de filiação), catálogo de pessoas, sugestões do `PessoaPicker`, painel de mesclagem, vínculo de login e auditoria (quando exibe contato).

### Busca pelos últimos dígitos

- Quando alguém digita, no campo de contato do `PessoaPicker`, uma entrada só com dígitos (separadores aceitos) que tem 4 ou mais dígitos e **não** forma um telefone completo canonizável, o sistema deve devolver as Pessoas ativas (não mescladas) cujo telefone termina com esses dígitos, ordenadas por nome.
- Quando a entrada forma um telefone completo canonizável, o sistema deve continuar buscando por igualdade, como hoje.
- Quando a entrada tem menos de 4 dígitos, o sistema não deve buscar nem devolver sugestões (sem erro).
- Quando a busca pelo final casa várias Pessoas, o sistema deve mostrar todas como sugestões, com o contato formatado, para a pessoa escolher.
- Quando alguém busca na tabela do Caixa ou na lista de reservas por um termo só de dígitos (separadores aceitos), o sistema deve casar as reservas cujo contato contém esses dígitos, independentemente da formatação digitada. Exemplos: `1234`, `555-1234` e `(416) 555` acham `+14165551234`.
- Quando alguém digita no filtro da Recepção um termo só de dígitos (separadores aceitos), o sistema deve casar os itens cujo contato da Pessoa contém esses dígitos. Termo com letra continua filtrando por nome, como hoje.
- Quando um secretário busca na lista de Membros por um termo de dígitos, o sistema deve casar membros cujo contato da Pessoa **ou** telefone de filiação contém esses dígitos. Para um voluntário, o casamento considera só o contato da Pessoa (ele não recebe o telefone de filiação).
- Quando o termo da lista de Membros tem letra, o filtro por nome continua como hoje.

### Omnibar do PessoaPicker

- Quando a pessoa digita na caixa única, o sistema deve classificar a entrada com as mesmas regras de classificação de contato que já existem. Entrada que começa com `+`, `@` ou `ig:`, ou que só tem dígitos e separadores, é busca por contato (igualdade para número completo, final para 4+ dígitos, username). Qualquer outra entrada é busca por nome (prefixo, mínimo de 2 caracteres, como hoje).
- Quando a entrada é ambígua (forma de username sem `@`, como `maria` ou `joao.silva`), o sistema deve buscar por nome **e** por username e mostrar uma lista única, sem a mesma Pessoa duas vezes.
- Quando a lista de sugestões aparece, cada sugestão mostra nome e contato formatado, como hoje.
- Quando a pessoa seleciona uma sugestão, o sistema deve preencher `name`, `contact` e `pessoaId` e mostrar a caixa com o nome selecionado e a indicação "Vinculado ao catálogo".
- Quando a pessoa edita a caixa depois de selecionar, o vínculo é desfeito (`pessoaId` volta a vazio), como hoje.
- Quando nenhuma Pessoa casa e a tela permite criar, o sistema deve oferecer "Criar pessoa". Ao acionar, deve abrir os campos **Nome** e **Contato**, pré-preenchidos com o que foi digitado: a entrada classificada como contato vai para Contato, o resto para Nome. A pessoa confirma ou ajusta os dois antes de criar. O nome continua obrigatório, e o contato continua opcional.
- Quando a tela é de seleção pura (`allowCreate` desligado: mesclagem, vínculo de login, filtro da auditoria), o sistema não deve oferecer criação, só a caixa e as sugestões.
- Quando o formulário consumidor exige vínculo (`requireVinculo`), o aviso visual de "selecione ou crie uma pessoa" continua aparecendo enquanto há texto digitado e nenhum vínculo.
- O contrato com as telas consumidoras (`name`, `contact`, `pessoaId` e as demais propriedades atuais) permanece o mesmo. Nenhuma tela consumidora muda por causa da omnibar.
- O alvo tocável das sugestões continua com 44px, nas telas mobile-first.

### Migração

- Quando a migração roda em modo simulação, o sistema deve informar, sem gravar nada, quantas Pessoas e quantos Membros teriam o valor alterado e quantos ficariam como estão, por categoria (telefone canonizável, telefone não canonizável, não-telefone).
- Quando a migração roda para valer, o sistema deve regravar cada contato ou telefone de filiação canonizável que ainda não está em E.164 puro. Cada alteração deve ser gravada junto com o seu registro de auditoria na mesma operação atômica.
- Quando a migração roda de novo sobre dados já migrados, nada deve mudar (idempotente).
- O relatório da migração nunca deve imprimir os números de telefone, só contagens e ids (dado pessoal real, código aberto, logs).

## Regras e restrições

- **Inferência de país** (mesma em gravação, exibição e busca; o espelho Go ↔ TypeScript continua obrigatório):
  - Com `+` explícito: respeita o país digitado.
  - 10 dígitos: `+1`, exceto quando o 3º dígito é 8 ou 9 e o código de área não está na lista de exceções canadenses, caso em que vira `+55` (regra atual).
  - 11 dígitos: `+55`, **exceto** quando o 1º dígito é `1` e o 3º dígito não é `9`, caso em que vira `+1`. É a forma `1 416 555 1234`: celular brasileiro de 11 dígitos sempre tem 9 na 3ª posição. **Correção nova**: hoje esse caso vira `+55` errado. Antes não importava (afetava só a chave), mas agora seria gravado e exibido.
  - Qualquer outra quantidade de dígitos sem `+`: não canoniza.
- A busca pelo final só considera contatos gravados como telefone canonizado. Contato livre ou username que contenha dígitos ("ap 1234") não entra.
- A busca pelo final não pode casar todo mundo: entrada inválida ou curta demais nunca vira consulta aberta (mesma proteção que já existe contra `phoneKey == ""`).
- O telefone de filiação nunca chega a quem não é secretário (BR-MBR-007/009). A busca não pode revelar, nem indiretamente, que um membro casa pelo telefone de filiação para um voluntário.
- O ator vem sempre do `pessoas.Principal` resolvido pelo middleware, nunca do body. Permissões de busca e edição seguem as atuais (sem papel novo).
- Mutação que precisa de audit vai em batch/transaction atômico com o audit (AD-002), inclusive na migração.
- A migração usa as mesmas vars de emulator em dev e é executada explicitamente por ambiente. Nada grava em produção sem pedido explícito (invariante AD-011).
- Strings de UI, mensagens de erro e relatório da migração em pt-BR.

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Contato `+1 (416) 555-1234` digitado | Gravado `+14165551234`; exibido `+1 (416) 555-1234` |
| Contato `4165551234` (10 dígitos, sem `+`) | Gravado `+14165551234` |
| Contato `11987654321` | Gravado `+5511987654321`; exibido `+55 (11) 98765-4321` |
| Contato `1 416 555 1234` (11 dígitos, começa com 1, 3º dígito ≠ 9) | Gravado `+14165551234` (correção da inferência) |
| Contato `11 3456-7890` (10 dígitos BR fixo, 3º dígito 3) | Pela regra atual vira `+1 (113) 456-7890`. **Limitação conhecida, mantida**: sem `+55` explícito, fixo brasileiro de 10 dígitos é indistinguível de número `+1` |
| Contato `+44 20 7946 0958` | Gravado `+442079460958`; exibido em E.164 puro com o aviso de país |
| Contato `+1 416 555` (curto demais para ser E.164 válido) | Não canoniza: gravado e exibido como veio (`+1 416 555`), sem entrar na busca |
| Contato `555-1234` (7 dígitos) | Gravado e exibido como veio; não entra na busca pelo final |
| Contato `@maria.silva`, `ig:maria`, "Recado com a filha" | Inalterados na gravação e na exibição |
| Busca `1234` no picker | Todas as Pessoas ativas cujo telefone termina em 1234, por nome |
| Busca `5551234` (7 dígitos) no picker | Pessoas cujo telefone termina em 5551234 |
| Busca `416-555-1234` no picker | Igualdade com `+14165551234` (número completo) |
| Busca `123` no picker | Sem sugestões, sem erro |
| Busca pelo final sem nenhum resultado | Lista vazia + opção de criar Pessoa, como hoje |
| Busca pelo final casa uma Pessoa mesclada (tombstone) | Não aparece (só Pessoas ativas, como hoje) |
| Voluntário busca na lista de Membros pelos dígitos do telefone de filiação de alguém | Não casa por esse campo (só pelo contato da Pessoa) |
| Edição que não mexe no contato | Contato não é regravado nem auditado |
| Edição que reenvia o mesmo número com outra formatação | Normaliza para o mesmo E.164. O campo enviado conta como mutação normal e gera audit, como em toda edição de Pessoa (o sistema nunca suprime audit por igualdade de valor; decisão da Liz, 2026-11-28) |
| Migração encontra contato já em E.164 | Não regrava nem audita |
| Migração interrompida no meio | Rodar de novo completa o resto sem duplicar audit |
| Importador recarrega planilha com telefone formatado | Grava E.164 (mesma regra da gravação) |
| Omnibar: digita `maria` (forma de username) | Busca por nome e por username; lista única, sem repetir a mesma Pessoa |
| Omnibar: digita `Maria Silva` (tem espaço e letra) | Só busca por nome |
| Omnibar: digita `+1 416` (contato incompleto) | Sem sugestões, sem erro; "Criar pessoa" abre com Contato `+1 416` |
| Omnibar: criar com entrada de contato (ex.: `4165551234`) | Contato pré-preenchido, Nome vazio e obrigatório; a criação só confirma com nome preenchido |
| Omnibar: criar com entrada de nome | Nome pré-preenchido, Contato vazio |
| Omnibar: pessoa edita a caixa depois do passo de criação aberto | O passo de criação continua aberto e os campos mantêm o que ela ajustou |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| Padronizar no banco ou só na tela? | **Banco E.164 + tela formatada** (decisão da Liz, 2026-11-28). Telefone canonizável é gravado em E.164 puro; exibição sempre formata `+1`/`+55`. |
| O que fazer com os dados já gravados? | **Migração one-time** com dry-run, nos três ambientes (decisão da Liz, 2026-11-28). A produção tem dados reais desde a carga de ~2026-09-28, então a memória "banco limpo antes do lançamento" está desatualizada. |
| Busca pelo final: exatamente 4 ou 4+? | **4 ou mais dígitos finais** (decisão da Liz, 2026-11-28). Ela perguntou se "exatamente 4" seria mais rápido: não de forma perceptível, porque as duas variantes usam um índice simples automático e custam proporcional ao número de resultados. |
| Telefone de filiação de Membros entra? | **Sim: padronizar + buscar** na lista de Membros (decisão da Liz, 2026-11-28), respeitando a visibilidade só-secretário. |
| Unificar os dois campos do `PessoaPicker` em uma omnibar? | **Sim, no mesmo spec** (decisão da Liz, 2026-11-28). Mantém o contrato das props; a criação abre campos Nome e Contato pré-preenchidos. |
| Filtro da Recepção ganha busca por telefone? | **Sim**, casando pelos dígitos do contato da Pessoa (decisão da Liz, 2026-11-28). |
| Inferência `11 dígitos começando com 1` | **Corrigida** para `+1` quando o 3º dígito não é 9 (decisão da Liz, 2026-11-28). |

## Baseline git

Registrado no início da Fase 1. Não atualizar depois.

- **Branch:** develop
- **HEAD:** f32930c9ab42e7c47812d842b594f9b3571f572d
- **Upstream:** origin/develop
- **Estado de sync:** à frente (2 commits — merge do PR #2)
- **Working tree:** limpa

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — nenhuma questão aberta
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada: formatação vale nas duas. Caixa/folha de take-out e Recepção são desktop; `PessoaPicker` nas telas mobile-first (Reservador, agendamentos) mantém o alvo tocável de 44px e não ganha controle novo
