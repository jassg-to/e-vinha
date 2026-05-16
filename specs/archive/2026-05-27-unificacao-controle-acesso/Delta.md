# Delta: Unificação do Controle de Acesso

> Specification delta — what changes relative to the current system.
> Brownfield: refactor do modelo descrito em [docs/business-rules/controle-de-acesso.md](docs/business-rules/controle-de-acesso.md).
> Nota: projeto sem usuários reais (2026-05-27) — não há migração de dados; a coleção `users/` parte vazia e o bootstrap BR-AUTH-008 cobre a entrada do primeiro admin.

## ADDED

- **Novo módulo `roles.gestao`** com valores `"delegador" | "admin"`, representando acesso ao painel admin como um módulo entre os demais.
- **Agrupamento "Aguardando atribuição"** na tela de gestão de usuários para usuários com `roles = {}` (substitui o badge implícito de "trabalhador desativado").
- **Reset da coleção `users/`** em dev/emulator (parte vazia). Não há re-seed nem necessidade de pré-popular um admin: o bootstrap BR-AUTH-008 (reescrito abaixo) cria o primeiro admin no próximo OAuth.
- **Exceção explícita ao BR-ACL-011** documentada na nova regra: módulo `gestao` é o único caso onde delegador-com-acesso não pode propagar acesso.

## MODIFIED

- **BR-ACL-001 (estrutura de papéis):** Documento `users/{uid}` deixa de ter o campo `role`. Toda informação de permissão vive em `roles`.
  - **Antes:** `role: "trabalhador" | "delegador" | "admin"` + `roles: { almoco?, atendimento? }`
  - **Depois:** apenas `roles: { gestao?: "delegador" | "admin", almoco?: "membro", atendimento?: "membro" | "atendente" }`

- **BR-ACL-002 (ortogonalidade):** Removida. Não há mais dois eixos a coordenar — `roles.gestao` é um módulo como qualquer outro. Quem tem `roles.gestao` vê o painel; quem tem `roles.almoco` opera o Almoço; os dois são independentes pelo mesmo mecanismo.

- **BR-ACL-003 (tela de espera):** Reescrita. Antes: `roles = {} AND role = "trabalhador"`. Agora: `roles = {} OR ausente` — qualquer usuário sem nenhuma entrada em `roles` vai para a tela de espera.

- **BR-ACL-004 (desativação):** Mantida em essência, mas o gatilho é apenas `roles = {}`. Não existe mais o caso "tem role mas roles vazio".

- **BR-ACL-009 (admin pode):** Reescrita em termos de `roles.gestao = "admin"`. Operações idênticas, formulação atualizada (não menciona mais `role`).

- **BR-ACL-010 (proteção do último admin):** Reescrita. Trigger passa a ser "tentativa de remover/rebaixar `roles.gestao = "admin"` do único usuário com esse valor". Cobre três casos: rebaixamento para `"delegador"`, remoção do `roles.gestao`, e remoção do usuário inteiro.

- **BR-ACL-011 (delegador pode atribuir o que possui):** Mantida com **exceção explícita**: não se aplica ao módulo `gestao`. Em todos os outros módulos, delegador-com-papel pode propagar; em `gestao`, não.

- **BR-ACL-012 (delegador não pode):** Reescrita. Restrição "não altera o campo `role`" vira "não atribui, altera nem revoga `roles.gestao` de outros usuários". Sub-bullet sobre módulos que não possui continua igual.

- **BR-ACL-013 (auto-promoção):** Reescrita para incluir o caso explícito de auto-rebaixamento em `gestao`. Delegador pode remover o próprio `roles.gestao` livremente (auto-demote permitido). Auto-promoção continua restrita ao nível já possuído em cada módulo.

- **Tela de gestão de usuários:** deixa de exibir o badge "trabalhador". Usuários são listados pelos módulos efetivamente atribuídos em `roles`. Sem módulos = agrupamento "Aguardando atribuição".

- **BR-AUTH-008 (bootstrap do primeiro admin):** Reescrita. Antes: API verifica coleção `users/` vazia em transação Firestore e cria o primeiro doc com `role = "admin"` (demais com `role = "trabalhador"`). Agora: primeiro doc nasce com `roles = { gestao: "admin" }` (sem campo `role`); demais com `roles = {}` (sem campo `role`). Mecanismo da transação preservado.

## REMOVED

- **Campo `role` em `users/{uid}`:** deixa de existir no modelo. Não está presente em nenhum documento — a coleção parte vazia e os documentos criados pós-deploy já nascem no formato novo.
- **Conceito/label "trabalhador":** removido de dados, UI e mensagens. Substituído implicitamente pela ausência de módulos.
- **Eixo "ortogonalidade role × roles":** removido. BR-ACL-002 deixa de fazer sentido no novo modelo.
- **Validação que aceitava `role` em payloads de criação/edição de usuário:** removida. O campo deixa de ser reconhecido pelo backend.
