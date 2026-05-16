# Controle de Acesso

Prefixo: `BR-ACL`

O sistema usa um único modelo de papéis: o mapa `roles` em `users/{uid}`, onde cada chave representa um módulo (incluindo `gestao`, o painel administrativo). Não há campo `role` separado — quem tem `roles.gestao` vê o painel; quem tem `roles.almoco` opera o Almoço; os dois são independentes pelo mesmo mecanismo.

---

## Estrutura de Papéis

**BR-ACL-001** — Cada usuário possui o documento `users/{uid}` com a seguinte estrutura para controle de acesso:

```
users/{uid}
└── roles:
    ├── gestao?: "delegador" | "admin"
    ├── almoco?: "membro"
    └── atendimento?: "membro" | "atendente"
```

Não existe campo `role` nem qualquer outro flag de permissão paralelo. O mapa `roles` é a única fonte de verdade.

**BR-ACL-002** — _Regra revogada._

**BR-ACL-003** — Um usuário com `roles = {}` (mapa vazio ou ausente) é redirecionado para a tela de espera ao tentar acessar qualquer rota autenticada.

**BR-ACL-004** — Remover todas as entradas de `roles` de um usuário equivale a desativá-lo. Não existe campo `disabled` separado.

---

## Módulo Almoço Fraterno

**BR-ACL-005** — `roles.almoco = "membro"` concede acesso completo a todas as telas e operações do módulo Almoço Fraterno. Não há subdivisão de papéis dentro deste módulo.

**BR-ACL-006** — Todos os membros com `roles.almoco` têm o mesmo nível de acesso operacional: criação, edição e cancelamento de reservas, produtos e pagamentos, respeitando a janela de edição dos 3 eventos mais recentes (ver `BR-ACL-014`).

---

## Módulo Atendimento Fraterno

**BR-ACL-007** — `roles.atendimento = "membro"` concede acesso ao módulo Atendimento Fraterno com capacidade de: criar e editar agendamentos, adicionar walk-ins, registrar passes avulsos, operar a lista de check-in e cancelar prescrições de passe.

**BR-ACL-008** — `roles.atendimento = "atendente"` concede, adicionalmente ao papel `"membro"`:
- Ser selecionado como `actualVolunteerUid` em agendamentos
- Prescrever passes (a partir de agendamentos onde é o `actualVolunteer`)
- Encaminhar atendidos para Irradiação ou AED
- Ajustar capacidade de `ServicoMensal`
- Cancelar inscrições em serviços mensais

---

## Administrador

**BR-ACL-009** — Admins (`roles.gestao = "admin"`) PODEM:
- Visualizar todos os usuários registrados
- Atribuir e revogar qualquer entrada em `roles` para qualquer usuário, inclusive `roles.gestao` (promover/rebaixar admins e delegadores)
- Atribuir módulos a si mesmos sem depender de outro admin

**BR-ACL-010** — Quando `count(roles.gestao == "admin") == 1` e há tentativa de remover ou rebaixar o `roles.gestao` desse único admin (seja remoção, rebaixamento para `"delegador"`, ou remoção do usuário inteiro), a API rejeita com HTTP 409.

---

## Delegador

**BR-ACL-011** — Delegadores (`roles.gestao = "delegador"`) PODEM atribuir a outros usuários qualquer papel que eles mesmos possuam em `roles`, **exceto** `roles.gestao` — esta é uma exceção declarada. Apenas admins propagam acesso ao painel.

**BR-ACL-012** — Delegadores NÃO PODEM:
- Atribuir, alterar ou revogar `roles.gestao` de outros usuários — a API rejeita com HTTP 403
- Atribuir módulos que eles próprios não possuem em `roles` — a API rejeita com HTTP 403

**BR-ACL-013** — Auto-promoção e auto-rebaixamento:
- Delegadores PODEM se auto-promover dentro dos módulos que já possuem (ex.: promover de `"membro"` para `"atendente"` em Atendimento, se já for `"atendente"`).
- Delegadores PODEM remover o próprio `roles.gestao` livremente (auto-demote permitido). Perdem acesso ao painel, mantêm módulos operacionais. Se ficarem com `roles = {}`, vão para a tela de espera.
- Auto-promoção em `roles.gestao` (ex.: delegador tentando elevar-se a `"admin"`) NÃO é permitida — apenas outro admin pode conceder `"admin"`.

---

## Janela de Edição — Almoço Fraterno

**BR-ACL-014** — _(revisado 2026-05-28)_ Qualquer membro com `roles.almoco` PODE criar, editar e cancelar qualquer registro em eventos de Almoço Fraterno cuja `date` esteja dentro dos **últimos 90 dias** — isto é, `date >= hoje − 90 dias`. Eventos futuros são sempre editáveis. Eventos com `date` anterior a esse limite são somente leitura. _(Antes desta revisão: os 3 eventos mais recentes por `date`. Mudado para janela de 90 dias para simplificar a lógica — comparação de data direta em vez de ranking/contagem.)_
