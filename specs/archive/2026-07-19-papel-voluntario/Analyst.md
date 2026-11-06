# Analyst: papel-voluntario

> Phase 1 — Problem definition. Approved before architecture begins.

## Goal / Outcome

**Scope classification:** Medium

Renomear o valor de papel de acesso `"membro"` → `"voluntario"` em `roles.almoco` e
`roles.atendimento`. Motivo: decisão de terminologia de 2026-07-19 — a comunidade
(bilíngue) já usa "Membro" para o **associado oficial da nonprofit** (registro anual
exigido pelo ONCA, futura mordida M1). Manter o mesmo termo para "voluntário que opera um
módulo" criaria ambiguidade permanente em UI, docs e conversa. O sistema ainda não tem
usuários reais, então o rename é barato agora e caro depois.

Pipeline (Medium): analyst → architect → coder. Sem Critic/Harden.

## Scope

**Incluído:**
- Valor de papel `roles.almoco`: `"membro"` → `"voluntario"` (único valor válido).
- Valor de papel `roles.atendimento`: `"membro"` → `"voluntario"` (o valor `"atendente"`
  não muda).
- Validação no backend (pacote `admin`) e mensagens de erro pt-BR associadas.
- Componentes de seleção de papel no frontend (labels e values das opções).
- Testes de backend e frontend que usam o valor antigo.
- Documentação viva: `docs/business-rules/controle-de-acesso.md` (BR-ACL-001, 005..008),
  `docs/user-personas.md`, `CLAUDE.md` (seção Papéis/Convenções gerais), journeys YAML e
  BRs de módulo que citem o **valor** do papel.
- Reset do banco: os dados de teste do projeto Firebase real são descartados (zerar, não
  migrar — decisão de 2026-07-19, sem usuários reais). Contas se recadastram no primeiro
  login e papéis são reatribuídos via painel de gestão. Emulator re-seeda normalmente.

**Excluído (non-goals):**
- Qualquer mudança de **semântica de permissão** — quem podia fazer X continua podendo X.
- `roles.gestao` (`"delegador"`/`"admin"`) e o valor `"atendente"` — intocados.
- Nomes de **chaves** do mapa `roles` (`almoco`, `atendimento`, `gestao`) — intocados.
- Aceitação dual (`"membro"` OU `"voluntario"`) ou normalização em leitura — não haverá
  período de transição; o valor antigo simplesmente deixa de ser válido.
- Reescrita de histórico de audit (entradas com strings tipo `roles.almoco: null → membro`
  são registro histórico imutável).
- Docs arquivais/históricos (`docs/proposal.md`, `docs/design.md`, `docs/ux/results.md`) —
  retratam o passado; não reescrever.
- O módulo Membros em si (M1) e qualquer menção a `roles.membros`.

## Behaviour

- Quando um admin/delegador atribui `roles.almoco`, o sistema deve aceitar apenas o valor
  `"voluntario"`; qualquer outro valor (inclusive o antigo `"membro"`) deve ser rejeitado
  como valor inválido, com mensagem de erro em pt-BR.
- Quando um admin/delegador atribui `roles.atendimento`, o sistema deve aceitar apenas
  `"voluntario"` ou `"atendente"`; qualquer outro valor (inclusive `"membro"`) deve ser
  rejeitado como valor inválido, com mensagem de erro em pt-BR.
- Quando a UI de gestão exibe as opções de papel de um módulo, deve exibir o termo
  "voluntário" (grafia de exibição) para o valor `"voluntario"` — o termo "membro" não
  aparece mais como opção de papel.
- Quando uma mutação de papel é registrada em audit, a string de ação usa o valor novo
  (ex.: `roles.almoco: null → voluntario`). Entradas de audit anteriores permanecem como
  foram gravadas.
- Quando a documentação viva descreve papéis de acesso, deve usar "voluntário"; o termo
  "membro" fica reservado, em todo o projeto, para o associado oficial da nonprofit.
- O acesso operacional de quem tem o papel não muda em nada: mesmas telas, mesmas
  operações, mesmas janelas de edição (BR-ACL-014 intocada).

## Rules & Constraints

- **Valor no wire/persistência sem acento:** `"voluntario"` — consistente com as chaves
  (`gestao`, `almoco`) e demais valores (`atendente`) que já são ASCII. A grafia acentuada
  "voluntário" é apenas exibição de UI/docs.
- **Rename puro:** nenhuma permissão é adicionada, removida ou renegociada. BR-ACL-005..008
  mudam só a grafia do valor; a numeração BR-ACL não muda.
- **Autorização por presença de chave permanece:** middleware e guards continuam checando
  existência de `roles.<modulo>`, não o valor — comportamento atual confirmado no código
  (nenhum literal `"membro"` fora do pacote `admin` e dos componentes de seleção).
- Mutação + audit continuam na mesma operação atômica (AD-002) — o rename não toca esse
  mecanismo, só o conteúdo das strings.
- Strings de UI e mensagens de erro da API em pt-BR (convenção geral).

## Edge Cases

| Scenario | Expected behaviour |
|----------|--------------------|
| PATCH de roles com `"membro"` após o rename | Rejeitado como valor inválido (mesmo tratamento de qualquer valor desconhecido), mensagem pt-BR |
| Documento `users/{uid}` remanescente com valor antigo `"membro"` | Não deve existir após o reset do banco. Se existir (janela entre deploy e reset), acesso ao módulo continua funcionando (autorização é por presença de chave) e o seletor de papel exibe estado sem correspondência. Nenhum código de acomodação é escrito |
| Entrada de audit histórica contendo `membro` | Permanece intacta — histórico imutável |
| `roles.atendimento = "atendente"` | Nenhuma mudança — valor não participa do rename |
| `roles.gestao` | Nenhuma mudança |
| Emulator seed / contas de teste | Banco do projeto real é zerado (sem migração); emulator re-seeda com o valor novo |

## Open Questions

| Question | Answer |
|----------|--------|
| Qual o termo substituto? | `"voluntario"` — já é o vocabulário do projeto (`plannedVolunteerUid`, "voluntários do Atendimento"). Decidido com a Liz em 2026-07-19 |
| Precisa aceitar o valor antigo em leitura durante transição? | Não. Sem usuários reais; correção one-off dos poucos docs existentes. Sem dual-accept, sem migração permanente |
| Como tratar os `users/{uid}` existentes no projeto Firebase real? | **Zerar o banco** em vez de migrar (Liz, 2026-07-19) — dados são de teste, sem usuários reais. Contas se recadastram; papéis reatribuídos via painel |
| Quais docs entram no rename? | Docs vivos (BRs, personas, journeys, CLAUDE.md). Docs arquivais (proposal, design, ux/results) ficam — retratam decisões da época. Confirmado no gate (2026-07-19) |
| A numeração BR-ACL muda? | Não — mesmos IDs, texto atualizado |

## Analyst Checklist

- [x] Goal is tied to a specific user need
- [x] Scope boundaries are explicit — what's in and what's out
- [x] All ambiguities resolved — no open questions remain (2 propostas aguardam confirmação no gate)
- [x] Behaviour is declarative, not prescriptive
- [x] Edge cases are identified and handled
- [x] Non-goals prevent scope creep
