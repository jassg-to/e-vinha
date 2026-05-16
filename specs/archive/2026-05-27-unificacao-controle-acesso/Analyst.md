# Analyst: Unificação do Controle de Acesso

> Phase 1 — Problem definition. Approved before architecture begins.

## Goal / Outcome

**Scope classification:** Large

O modelo atual de controle de acesso separa o conceito de "papel sistêmico" (`role: trabalhador | delegador | admin`) do conceito de "acesso a módulo" (`roles.almoco`, `roles.atendimento`). Na prática, descobriu-se que `role` representa apenas o acesso ao **painel admin** — exatamente o mesmo padrão dos demais módulos. A separação cria carga mental sem benefício: dois eixos para descrever a mesma coisa, regras duplicadas (BR-ACL-011/012/013 vs BR-ACL-009/010), exceções em todo lugar do código que precisa decidir "olha role ou olha roles?".

Esta feature unifica o modelo: o painel admin vira um módulo como qualquer outro (`roles.gestao`), com dois níveis (`"delegador"` e `"admin"`). O campo `role` é removido. Usuários sem `roles.gestao` simplesmente não veem o painel — o termo "trabalhador" desaparece de dados e UI.

O benefício é regras unificadas (um delegador é um delegador no módulo X que possui), código mais simples (uma única estrutura para verificar), e modelo mental coerente: "para ter acesso a um módulo, precisa de uma entrada em `roles`".

**Contexto que simplifica:** o projeto está em estágio embrionário, **sem usuários reais** em nenhum ambiente (2026-05-27). Não há dados de produção a migrar. A coleção `users/` pode partir vazia em qualquer ambiente — a regra de bootstrap BR-AUTH-008 (ver [docs/business-rules/auth.md](docs/business-rules/auth.md)) garante que o primeiro usuário a completar o OAuth recebe acesso de admin automaticamente. Nenhum backfill idempotente, backup, re-seed ou janela de transição é necessário — esta é uma quebra de modelo livre.

## Scope

**Included:**

- Renomeação do conceito: `role` deixa de existir; o acesso ao painel admin passa a ser `roles.gestao: "delegador" | "admin"`.
- Atualização de todas as regras de negócio em [docs/business-rules/controle-de-acesso.md](docs/business-rules/controle-de-acesso.md).
- Atualização da regra de bootstrap **BR-AUTH-008** em [docs/business-rules/auth.md](docs/business-rules/auth.md): primeiro usuário passa a ser criado com `roles = { gestao: "admin" }` (sem campo `role`); usuários subsequentes com `roles = {}`.
- Reset da coleção `users/` em dev/emulator (parte vazia; bootstrap cobre a entrada do primeiro admin no novo formato).
- Atualização de todos os pontos do backend (Go) que leem ou escrevem `role`.
- Atualização de todos os pontos do frontend (SvelteKit) que leem `role`, exibem o termo "trabalhador", ou guardam rota por `role`.
- Atualização da tela de espera (`BR-ACL-003`): passa a ser disparada apenas pela ausência total de papéis em `roles`.
- Atualização da tela de gestão de usuários para refletir o novo modelo (sem badge "trabalhador"; quem não tem `roles.gestao` aparece apenas com os módulos operacionais que possui, ou totalmente vazio = aguardando atribuição).

**Excluded (non-goals):**

- Mudanças nos módulos `almoco` ou `atendimento` em si — apenas o módulo `gestao` é novo.
- Renomeação dos níveis dentro de `gestao` (continuam `"delegador"` e `"admin"`).
- Mudança na regra de "último admin" (BR-ACL-010 sobrevive, apenas reescrita para o novo modelo).
- Mudança na janela de edição de Almoço Fraterno (BR-ACL-014).
- Adição de novos níveis em `gestao` ou novos sub-papéis em outros módulos.
- Introdução de papéis baseados em grupo, herança, ou ACLs por recurso individual.
- Qualquer infraestrutura de migração de dados (backfill, idempotência, deploy ordenado, tolerância a formato misto) — desnecessária sem usuários reais.

## Behaviour

- Quando um usuário possui `roles.gestao = "admin"`, o sistema deve permitir todas as operações de gestão atualmente permitidas a `role = "admin"`: visualizar todos os usuários, atribuir/revogar qualquer entrada em `roles` para qualquer usuário (inclusive `roles.gestao`), e atribuir módulos a si mesmo.
- Quando um usuário possui `roles.gestao = "delegador"`, o sistema deve permitir as operações atualmente permitidas a `role = "delegador"`: atribuir a outros usuários qualquer papel que ele próprio possua em `roles`, **exceto** `roles.gestao` — apenas usuários com `roles.gestao = "admin"` podem conceder, alterar ou revogar `roles.gestao` de outros usuários.
- Quando um usuário com `roles.gestao = "delegador"` solicita remover o próprio `roles.gestao`, o sistema deve permitir (auto-rebaixamento livre — ele perde acesso ao painel mas mantém seus módulos operacionais).
- Quando um usuário com `roles.gestao = "admin"` solicita rebaixar o próprio `roles.gestao` para `"delegador"`, ou removê-lo, ou remover-se totalmente, o sistema deve rejeitar com HTTP 409 caso ele seja o único usuário com `roles.gestao = "admin"` no sistema (preserva BR-ACL-010).
- Quando um usuário não possui nenhuma entrada em `roles` (mapa vazio ou ausente), o sistema deve redirecioná-lo à tela de espera ao tentar acessar qualquer rota autenticada.
- Quando um usuário possui apenas módulos operacionais (ex.: `roles.almoco`) mas não possui `roles.gestao`, o sistema deve permitir o acesso a esses módulos e ocultar/proibir o painel de gestão.
- Quando a tela de gestão de usuários é renderizada, o sistema deve exibir cada usuário pelos módulos efetivamente atribuídos em `roles`. Usuários sem nenhum módulo aparecem em um agrupamento "Aguardando atribuição" (ou equivalente). O termo "trabalhador" não aparece.
- Quando o backend ou o seed cria/atualiza um documento `users/{uid}`, ele deve usar exclusivamente o novo formato: sem campo `role`; acesso ao painel expresso por `roles.gestao` quando aplicável.

## Rules & Constraints

- O mapa `roles` torna-se a única fonte de verdade para permissões. Não pode existir nenhum campo paralelo (`role`, `isAdmin`, `disabled`, etc.).
- A chave do novo módulo é exatamente `gestao` (português, sem acento, minúscula) — consistente com `almoco` e `atendimento`.
- Os valores válidos de `roles.gestao` são exatamente `"delegador"` e `"admin"`. Nenhum outro valor é aceito.
- A regra "apenas admin concede/revoga acesso ao painel" é uma exceção declarada explicitamente sobre BR-ACL-011 (que diz "delegador pode atribuir o que possui"). O módulo `gestao` é o único caso onde delegador-com-acesso ≠ delegador-pode-propagar.
- A coleção `users/` pode partir vazia em qualquer ambiente. A regra de bootstrap BR-AUTH-008 garante que o primeiro login OAuth cria um documento com `roles.gestao = "admin"` em transação Firestore (verificação atômica de coleção vazia). Não é necessário pré-popular.
- A proteção do "último admin" (BR-ACL-010 reescrita) é independente do bootstrap: aplica-se quando `count(roles.gestao == "admin") == 1` e há tentativa de remoção/rebaixamento. Não impede o estado `count == 0` na coleção vazia inicial — esse caso é coberto exclusivamente pelo bootstrap.
- Toda mutação que altera `roles.gestao` deve gerar registro de audit, no mesmo batch/transaction da escrita (invariante "mutação + audit" — ver [.claude/conventions/backend-go.md](.claude/conventions/backend-go.md)).
- A proteção "último admin" (BR-ACL-010 reescrita) deve ser implementada em uma `RunTransaction` que conta os admins atuais e a operação de demote, dentro da mesma transação (não basta query + escrita separadas).
- A documentação canônica ([docs/business-rules/controle-de-acesso.md](docs/business-rules/controle-de-acesso.md)) deve ser reescrita do zero refletindo o novo modelo. Não comentar regras antigas — substituir.
- Mensagens de erro em pt-BR. Endpoints e nomes técnicos podem permanecer em inglês; campos em Firestore seguem o padrão pt-BR já adotado (`almoco`, `atendimento`, `gestao`).

## Edge Cases

| Cenário | Comportamento esperado |
|---------|------------------------|
| Coleção `users/` vazia (ambiente fresco) e alguém completa o primeiro OAuth | BR-AUTH-008 cria o documento com `roles = { gestao: "admin" }` em transação Firestore. Próximos usuários entram com `roles = {}` (tela de espera). |
| Usuário só tem acesso ao painel (`roles = { gestao: "admin" }`) | Vê o painel; não tem acesso operacional aos módulos. |
| Usuário com `roles = {}` (ausência total de papéis) | Vai para a tela de espera. Equivalente ao "desativado" do modelo antigo. |
| Usuário com painel + módulo (`roles = { gestao: "delegador", almoco: "membro" }`) | Vê o painel e opera o Almoço. |
| Único admin tenta se remover totalmente (deletar conta ou limpar todos os papéis) | Rejeita com HTTP 409 e mensagem pt-BR. Não pode ficar zero admins. |
| Delegador (com `roles.gestao = "delegador"`) tenta promover outro usuário para `roles.gestao = "admin"` | Rejeita com HTTP 403. Só admin concede `gestao`. |
| Delegador tenta atribuir `roles.gestao = "delegador"` a outro usuário | Rejeita com HTTP 403. Só admin concede `gestao`. |
| Delegador tenta remover o próprio `roles.gestao` | Aceita. Perde acesso ao painel mas mantém módulos operacionais. Se ficar com `roles = {}`, vai para a tela de espera. |
| Admin tenta remover o próprio `roles.gestao` e é o único admin | Rejeita com HTTP 409 (sem alterações). |
| Admin tenta rebaixar o próprio `roles.gestao` de `"admin"` para `"delegador"` e é o único admin | Rejeita com HTTP 409 (sem alterações). |
| Admin com `roles = { gestao: "admin", almoco: "membro" }` remove o próprio `roles.almoco` | Aceita (não afeta a proteção do último admin). |
| Tela de gestão lista um usuário com `roles = {}` | Aparece em agrupamento "Aguardando atribuição" (label exato a definir na arquitetura). |
| Usuário consulta o próprio contexto (`/auth/me` ou equivalente) | Retorna apenas o mapa `roles`. Sem campo `role`. Frontend deriva visibilidade a partir das chaves presentes. |

## Open Questions

| Pergunta | Resposta |
|----------|----------|
| Qual o nome da chave do módulo admin no mapa `roles`? | `roles.gestao` — semântico, evita overload do termo "admin" como chave técnica e como valor. |
| Delegador com acesso ao painel pode propagar esse acesso? | Não. Apenas `roles.gestao = "admin"` pode conceder, alterar ou revogar `roles.gestao`. Exceção declarada sobre BR-ACL-011. |
| Delegador pode auto-rebaixar (remover o próprio `roles.gestao`)? | Sim, livre. Auto-rebaixamento não passa pela restrição de "só admin altera gestao de outros" — é o próprio usuário se removendo. |
| O termo "trabalhador" continua na UI ou nos dados? | Some completamente. Sem campo `role`, sem badge. Usuários sem `roles.gestao` simplesmente não veem o painel; na lista de gestão aparecem por seus módulos operacionais ou em "Aguardando atribuição". |
| Precisa de estratégia de migração de dados? | Não. Projeto sem usuários reais (2026-05-27) — coleção `users/` pode ser apagada; o bootstrap BR-AUTH-008 (atualizado para o novo formato) cobre a entrada do primeiro admin no próximo OAuth. Reavaliar se/quando houver go-live. |

## Analyst Checklist

- [x] Goal is tied to a specific user need (modelo confuso descoberto na UI)
- [x] Scope boundaries are explicit — `gestao` substitui `role`; demais módulos intocados
- [x] All ambiguities resolved — quatro perguntas críticas respondidas + ausência de usuários reais confirmada
- [x] Behaviour is declarative, not prescriptive — descreve o quê, não o como
- [x] Edge cases are identified and handled — foco na lógica de papéis; migração fora de escopo
- [x] Non-goals prevent scope creep — janela de edição, novos níveis, ACLs por recurso e infraestrutura de migração explicitamente fora
