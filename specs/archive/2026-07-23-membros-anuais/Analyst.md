# Analyst: membros-anuais

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Complex

A nonprofit (registrada em Ontario sob o ONCA) precisa manter registro dos seus membros
oficiais — associados pagantes com renovação anual. Hoje esse registro vive fora do
sistema (papel/planilha). O módulo Membros dá à secretaria um lugar único para registrar
membros, acompanhar renovações por ano-calendário e guardar dados operacionais (endereço,
preferências como autorização de uso de imagem).

Os campos colhidos atendem a **necessidade operacional** da associação — o ONCA não dita
a lista de campos (confirmado com a dona em 2026-07-19). Campos adicionais podem ser
acrescentados em fatia futura sem quebrar o modelo.

Papéis atendidos: **secretario** (mantém o registro, vê tudo) e **voluntario** (consulta a
listagem e preferências; cadastra membro novo e registra renovações). Módulo novo (`roles.membros`), separado
de Almoço/Atendimento/Gestão — mordida **M1** do ROADMAP; depende de P1
(`catalogo-pessoas`, ✅ AD-039) e M0 (`papel-voluntario`, ✅ 2026-07-19), ambas entregues.

**Terminologia:** "Membro" aqui é o associado oficial da nonprofit — **dado**, não
usuário do sistema. Não confundir com o antigo valor de papel `"membro"`, renomeado para
`"voluntario"` pela M0. Os papéis `voluntario`/`secretario` são sobre quem **opera** o módulo.

**Classificação Complex** (per ROADMAP): dois pontos novos no sistema — (a) primeiro
padrão de **visibilidade por campo/papel dentro de um módulo** (hoje a ACL é
módulo-inteiro), e (b) semântica de status de renovação por ano-calendário (virada de
ano, retroativa). Critic deve focar nesses dois.

## Escopo

**Incluído:**
- Entidade **Membro** referenciando exatamente uma `Pessoa` do catálogo (padrão P1:
  identidade no catálogo, dado de domínio siloado no módulo), carregando: data de
  registro, endereço, preferências (nesta fatia: autorização de uso de imagem) e
  histórico de renovações (ano coberto + data do fato).
- **Criação de membro** assistida pelo catálogo (vincular Pessoa existente ou criar nova
  no ato, padrão P1), por voluntario ou secretario.
- **Registro de renovação** (só o fato: ano + data), retroativa e antecipada permitidas,
  por voluntario ou secretario.
- **Listagem de membros** com status derivado do ano corrente (em dia / pendente),
  localizável por nome; telefone e endereço visíveis só para secretario.
- **Edição** (endereço, preferências) e **exclusão** (correção de cadastro errado), só
  secretario.
- **ACL de dois níveis** dentro do módulo: `roles.membros: "voluntario" | "secretario"`, com
  filtro de campos **na resposta da API por endpoint** (não só ocultação no frontend).
- Novo módulo no nav hub e na atribuição de papéis do painel de gestão.
- Família de regras **BR-MBR** (definidas abaixo; promovidas a
  `docs/business-rules/membros.md` na implementação) e atualização de
  `docs/business-rules/controle-de-acesso.md` (BR-ACL-001) + `docs/user-personas.md`.
- Audit em toda mutação, no mesmo batch/transaction (AD-002).

**Excluído (não-objetivos):**
- **Valor e forma de pagamento**, recibos, qualquer integração financeira — a renovação
  registra só o fato (decisão do ROADMAP).
- **Consumo do status por outros módulos** — o sistema só *exibe* em dia/pendente; os
  benefícios de membro são aplicados fora do sistema. Nenhuma integração inventada.
- Notificações/lembretes de renovação (virada de ano é silenciosa; status é derivado).
- Edição de dados da `Pessoa` (nome, telefone, apelidos) — segue o caminho do catálogo;
  aqui só criação inline no fluxo de cadastro (padrão P1).
- Merge de `Pessoa` duplicada (P4) e autorização multi-UID (P5).
- **Desligamento formal** de membro (ex-membro com histórico preservado) — fatia futura;
  nesta fatia um membro que não renova fica "pendente" indefinidamente, e exclusão
  existe só para corrigir cadastro errado.
- Import/backfill em massa dos registros em papel — entrada manual, um a um, é aceitável.
- Papel de acesso para o próprio membro registrado (membros são dados, não usuários).

## Comportamento

- Quando um usuário com `roles.membros` (qualquer valor) acessa o módulo, o sistema deve
  exibir a listagem de membros com nome, status do ano corrente e preferências, e
  permitir localizar membro por nome.
- Quando o usuário é `secretario`, a listagem e o detalhe devem incluir adicionalmente
  telefone (da `Pessoa`) e endereço; quando é `voluntario`, esses campos **não saem na
  resposta da API** — a visibilidade em outros módulos não muda esta regra.
- Quando um usuário com `roles.membros` cadastra um membro, o sistema deve vincular o
  registro a exatamente uma `Pessoa` (localizada por busca ou criada no ato) e gravar
  data de registro (padrão hoje; data passada permitida, para transcrever registros
  antigos), endereço e preferências, com todos os campos preenchíveis na criação —
  inclusive pelo voluntario.
- Quando a `Pessoa` escolhida já possui registro de Membro, o sistema deve rejeitar o
  cadastro com mensagem de erro em pt-BR.
- Quando um usuário com `roles.membros` (voluntario ou secretario) registra uma renovação, o
  sistema deve gravar o ano coberto e a data do fato; anos passados (≥ ano de registro)
  são aceitos (renovação retroativa) e o ano seguinte ao corrente também (renovação
  antecipada — ex.: pagar em dezembro pelo ano novo).
- Quando o ano-calendário vira, membros sem renovação para o novo ano devem aparecer
  "pendente" a partir de 01/01, sem carência e sem nenhum processo de virada — o status
  é derivado no momento da leitura, nada muda no banco.
- Quando existe renovação para o ano corrente, ou o ano de registro é o ano corrente, o
  membro deve aparecer "em dia".
- Quando um `voluntario` tenta editar ou excluir qualquer registro — inclusive um que ele
  próprio criou —, o sistema deve rejeitar com HTTP 403 e mensagem em pt-BR.
- Quando um `secretario` edita endereço ou preferências, o sistema deve persistir a
  mudança com audit na mesma operação atômica.
- Quando um `secretario` exclui um registro de Membro, o sistema deve exigir confirmação
  e remover o registro com seu histórico de renovações, com audit; a `Pessoa` vinculada
  permanece no catálogo.
- Quando um admin/delegador atribui `roles.membros`, o sistema deve aceitar apenas
  `"voluntario"` ou `"secretario"`, sob as regras de delegação existentes (BR-ACL-009..013 —
  delegador só atribui o que possui).
- Quando um usuário sem `roles.membros` tenta acessar rotas ou endpoints do módulo, o
  sistema deve rejeitar (API 403; frontend redireciona conforme guard padrão).
- Quando um usuário possui `roles.membros`, o nav hub deve exibir a entrada do módulo
  Membros.

## Regras e restrições

Promovidas a `docs/business-rules/membros.md` na implementação (prefixo `BR-MBR`).

- **BR-MBR-001** — Todo Membro referencia exatamente uma `Pessoa` do catálogo. Uma
  `Pessoa` possui no máximo um registro de Membro.
- **BR-MBR-002** — O ciclo de renovação é por **ano-calendário**, não aniversário. O
  status é **derivado, nunca armazenado**: "em dia" se existe renovação para o ano
  corrente ou o ano de registro é o ano corrente; "pendente" caso contrário, a partir de
  01/01, sem carência.
- **BR-MBR-003** — A renovação registra apenas o fato: ano coberto + data do registro do
  fato. Nunca valor ou forma de pagamento.
- **BR-MBR-004** — No máximo uma renovação por ano coberto. Anos aceitos: do ano de
  registro até o **ano seguinte ao corrente**, inclusive (renovação antecipada limitada
  a 1 ano à frente). Anos além do seguinte e anteriores ao registro são rejeitados.
- **BR-MBR-005** — O status de renovação é apenas exibido; nenhum outro módulo o consome
  nesta fatia.
- **BR-MBR-006** — `roles.membros: "voluntario" | "secretario"` são os únicos valores
  válidos. Regras de atribuição/delegação seguem BR-ACL-009..013.
- **BR-MBR-007** — `voluntario` vê listagem e detalhe **sem** telefone e endereço; vê nome,
  status e preferências. Pode **cadastrar** membro novo preenchendo todos os campos e
  **registrar renovações** (fato aditivo, não é edição); após a criação, não edita, não
  exclui e não vê os campos restritos — nem dos registros que ele próprio criou.
- **BR-MBR-008** — `secretario` vê todos os campos e é o único que edita (endereço,
  preferências) e exclui.
- **BR-MBR-009** — O filtro de campos por papel é aplicado **na resposta da API, por
  endpoint deste módulo** (defesa no servidor; o frontend nunca recebe o que o papel não
  vê). O telefone ser visível em outros módulos não altera esta regra.
- **BR-MBR-010** — Toda mutação do módulo grava audit na mesma operação atômica (AD-002).
- Strings de UI e erros da API em pt-BR (convenção geral).
- Toda escrita passa pelo backend; o cliente não escreve no Firestore (convenção geral).

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Cadastro apontando para `Pessoa` que já é membro | Rejeitado com erro pt-BR (conflito) |
| Renovação para ano já coberto | Rejeitada (conflito) — máx. 1 por ano |
| Renovação antecipada para o ano seguinte | Aceita; o membro já nasce "em dia" naquele ano quando 01/01 chegar |
| Renovação para ano além do seguinte (corrente+2 ou mais) | Rejeitada (validação) |
| Renovação para ano anterior ao ano de registro | Rejeitada (validação) |
| Membro registrado em dezembro, sem renovação em janeiro | "Em dia" até 31/12; "pendente" a partir de 01/01 |
| Data de registro no passado (transcrição do papel) | Permitida; o ano de registro conta como coberto |
| `voluntario` tenta editar ou excluir (inclusive registro que criou) | HTTP 403, mensagem pt-BR |
| `voluntario` registra renovação | Aceita — renovação é fato aditivo, não edição |
| `voluntario` lista ou detalha | Resposta da API sem telefone/endereço |
| Membro cuja `Pessoa` não tem telefone | Permitido (`Pessoa.phone` já é opcional na P1) |
| Endereço vazio no cadastro | Permitido — leniência para registros antigos incompletos; lacuna visível na UI |
| Exclusão de membro com renovações registradas | Confirmação explícita; remove registro + histórico, audit na mesma operação; `Pessoa` intacta |
| Duas criações concorrentes para a mesma `Pessoa` | No máximo uma vence; a outra recebe o conflito de BR-MBR-001 |
| Valor inválido em `roles.membros` | Rejeitado na gestão com erro pt-BR (mesmo padrão da M0) |
| Usuário sem `roles.membros` acessa endpoint/rota | API 403; frontend redireciona via guard padrão |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| Os campos exigidos pelo ONCA precisam ser confirmados antes de fechar o modelo? | **Não** (dona, 2026-07-19): o ONCA não dita os campos; a necessidade é operacional. Modelo desta fatia: identidade via `Pessoa`, endereço, data de registro, histórico de renovações, preferência de uso de imagem. Campos extras entram depois se preciso. |
| Nomes dos papéis em `roles.membros`? | `"voluntario"` e `"secretario"` (dona, 2026-07-19). O papel comum ia se chamar `"leitor"`, mas foi renomeado no refinamento do mesmo dia: com cadastro + renovação ele não é só leitura, e `"voluntario"` mantém consistência com `roles.almoco`/`roles.atendimento` pós-M0. |
| Quem escreve no módulo? | `voluntario` pode **cadastrar** membro novo preenchendo todos os campos e **registrar renovações**; edição (endereço, preferências) e exclusão são só `secretario` (dona, 2026-07-19, refinado no mesmo dia: renovação é aditiva, não conta como edição). |
| Quando o membro vira "pendente" na virada do ano? | 01/01, sem carência; renovação retroativa cobre o ano e o status volta a "em dia" (dona, 2026-07-19). |
| O status é consumido por outro módulo? | Não — só exibição (ROADMAP: "assumir exibição até prova em contrário"). |
| Renovação antecipada (ano futuro, ex.: pagar dezembro p/ ano seguinte)? | **Permitida** (dona, 2026-07-19 — prática comum na associação). Limite: até o ano seguinte ao corrente (corrente+1); além disso rejeitado (confirmado na aprovação da Fase 1). |
| Endereço é obrigatório? | Opcional — leniência para transcrever registros antigos incompletos (confirmado pela dona, 2026-07-19). |
| Preferências além de uso de imagem? Default? | Só "autorização de uso de imagem" nesta fatia, default **não autorizado** (confirmado pela dona, 2026-07-19). |
| Exclusão de membro existe? | Sim, só `secretario`, com confirmação — para corrigir cadastro errado. Desligamento formal (ex-membro com histórico) fica para fatia futura (confirmado pela dona, 2026-07-19). |

## Analyst Checklist

- [x] Objetivo ligado a necessidade concreta (registro oficial de membros da nonprofit)
- [x] Fronteiras de escopo explícitas — incluído e excluído
- [x] Ambiguidades resolvidas — todas confirmadas com a dona (Fase 1 aprovada em 2026-07-19)
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados e tratados
- [x] Não-objetivos previnem scope creep
