# Business Rules — JASSG Activity Management

Documentação de regras de negócio do sistema de gestão de atividades do Centro Espírita JASSG. Cada arquivo cobre um domínio específico. As regras são identificadas com prefixos únicos para facilitar referência cruzada.

---

## Estrutura

| Arquivo | Domínio | Prefixo |
|---|---|---|
| [auth.md](auth.md) | Autenticação e sessão | `BR-AUTH` |
| [controle-de-acesso.md](controle-de-acesso.md) | Papéis, módulos, admin, delegador | `BR-ACL` |
| [atendimento-fraterno/agendamentos.md](atendimento-fraterno/agendamentos.md) | Agendamentos, slots, voluntário planejado, travamento | `BR-AF-AGD` |
| [atendimento-fraterno/passes-e-prescricoes.md](atendimento-fraterno/passes-e-prescricoes.md) | Passes, prescrições, check-in da sessão | `BR-AF-PSS` |
| [atendimento-fraterno/servicos-mensais.md](atendimento-fraterno/servicos-mensais.md) | Irradiação, AED, inscrições, criação manual e automática | `BR-AF-SVC` |
| [almoco-fraterno/eventos.md](almoco-fraterno/eventos.md) | Eventos, criação, edição, capacidade, pools de walk-in, preços | `BR-ALM-EVT` |
| [almoco-fraterno/reservas.md](almoco-fraterno/reservas.md) | Reservas, itens, pagamentos, check-in, divisão | `BR-ALM-RSV` |
| [almoco-fraterno/produtos.md](almoco-fraterno/produtos.md) | Bebidas, sobremesas, estoque | `BR-ALM-PRD` |
| [almoco-fraterno/caixa.md](almoco-fraterno/caixa.md) | Fundo de caixa, folha de takeout, relatório financeiro, tabela do caixa | `BR-ALM-CXA` |
| [membros.md](membros.md) | Cadastro, renovação anual, status derivado, visibilidade por papel | `BR-MBR` |

---

## Visão Geral do Sistema

O JASSG é um Centro Espírita gerido por voluntários no Canadá. O sistema cobre duas atividades:

- **Atendimento Fraterno** — sessões semanais de consultas voluntárias às quartas-feiras (18:00–20:00), com controle de agendamentos, passes e encaminhamentos para serviços mensais.
- **Almoço Fraterno (Feijoada)** — evento mensal de arrecadação com reservas antecipadas de pratos, controle de caixa e gestão de produtos da cozinha.

Ambos os módulos compartilham a mesma camada de autenticação (Google OAuth via Firebase) e o mesmo modelo de controle de acesso baseado em papéis.

---

## Convenções

| Termo | Significado |
|---|---|
| **DEVE** | Obrigação; a API ou o SPA aplicam a regra de forma rígida. |
| **NÃO DEVE** | Proibição explícita. |
| **PODE** | Permissão sem obrigação. |
| **UI avisa, API aceita** | O SPA exibe aviso ou indicador visual, mas a API não bloqueia a operação. Usado para cenários de override intencional pela equipe. |
