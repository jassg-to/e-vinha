# Analyst: UX/UI Mobile-First — e-vinha

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Complex

Estruturar e executar uma iniciativa de UX/UI no e-vinha com um UX lead humano atuando em parceria com o agente. O projeto tem 7 personas distintas, duas estratégias de dispositivo (mobile-first e desktop), e usa Material Design 3 (m3-svelte). Esta spec é o ponto de partida da colaboração — define o território, os critérios de qualidade, e as questões em aberto que o UX lead precisa responder antes de entrarmos em decisões de design ou implementação.

## Deliverables (confirmados pelo UX lead)

1. **Biblioteca de componentes mobile-first** — componentes Svelte próprios do projeto, construídos sobre m3-svelte, otimizados para toque e celular.
2. **Atualização da UI** — todas as telas relevantes atualizadas para usar os novos componentes.
3. **Resultados do estudo aplicado** — documentação do que foi aprendido e das decisões tomadas durante a implementação (vive nesta spec ou em sub-docs).
4. **Inventário de componentes** — lista de quais componentes precisam ser criados, com status (pendente / em progresso / feito). Criado antes da implementação, mantido atualizado durante.
5. **Atualização de `.claude/`** — convenções, skills ou configurações do agente atualizadas para refletir os novos padrões de componente, para que futuras sessões saibam o que existe e como usar.

---

## Mapa de personas × dispositivo (imutável por decisão arquitetural)

| Persona | Módulo | Dispositivo alvo | Contexto de uso |
|---|---|---|---|
| Reservador do AF | Atendimento | **Celular** | De casa, durante a semana |
| Atendente do AF | Atendimento | **Celular** | Sessão de quarta, em movimento |
| Recepção do AF | Atendimento | **Desktop** | Sessão de quarta, mesa fixa |
| Reservador da Feijoada | Almoço | **Celular** | Semana anterior ao evento |
| Cozinha da Feijoada | Almoço | **Celular, ambiente cozinha** | Véspera e dia do evento |
| Caixa da Feijoada | Almoço | **Desktop** | Dia do evento, mesa fixa |
| Admin / Delegador | Gestão | **Celular ou Desktop** | Conforme demanda |

> Sem tablets — decisão arquitetural existente. Não rever aqui.

---

## Escopo

**Incluído:**
- Auditoria de UX/UI das telas existentes por persona
- Criação de biblioteca de componentes mobile-first própria do projeto (sobre m3-svelte)
- Inventário de componentes necessários (antes de implementar)
- Atualização de todas as telas para usar os novos componentes
- Definição e documentação de critérios de qualidade mobile-first e desktop
- Identificação e priorização de problemas (por persona e severidade)
- Resultados e aprendizados documentados
- Atualização de `.claude/conventions/` e skills conforme novos padrões surgirem

**Excluído (não-objetivos):**
- Novas features funcionais (ex.: nova tela, novo módulo) — essas têm seu próprio ciclo SDD
- Mudança na arquitetura de roteamento ou autenticação
- Tablets (decisão arquitetural anterior — AD existente)
- Tela de login (fora do escopo de UX operacional — é ponto de entrada único via Google OAuth)

---

## Auditoria de linha de base

> Conduzida em 2026-06-17. Referência completa: [`docs/ux/audit-findings.md`](../../docs/ux/audit-findings.md)
> Metodologia: Nielsen 10 heurísticas + checklist mobile 20 pontos + WCAG 2.2. Prioridade = Severidade × Frequência × Alcance (1–3 cada, máx 27).
> Screenshots de baseline (vazios): `specs/ux-ui-mobile-first/screenshots/baseline/`
> Screenshots com dados reais: mesma pasta, sufixo `com-dados`.

### Nota: bugs funcionais observados (fora do escopo UX — reportar ao desenvolvedor)

Durante a auditoria foram observados 3 bugs funcionais que não são responsabilidade do UX lead resolver, mas devem ser comunicados ao desenvolvedor:
- `/almoco/reservas` renderiza conteúdo de Eventos (bug de rota)
- Nomes de produtos não renderizam na tela Cozinha
- "Sem bebidas" aparece com bebidas cadastradas no banco

### Achados transversais (afetam todas as telas)

| ID | Problema | Score |
|---|---|---|
| T1 | AppBar — nome do usuário como chip, nomes longos vão transbordar | 18 |
| T2 | Identidade visual ausente — paleta padrão M3 sem personalidade, sem logo | 18 |
| T3 | Dark mode existe mas não auditado — comportamento em dark mode desconhecido | 18 |
| T4 | Linguagem mista pt-BR / inglês sem critério ("Takeout", "Hub", "actor", "walk-in") | 9 |
| T5 | Navegação de volta inconsistente entre telas | 9 |
| T6 | Alvos de toque dos links de navegação abaixo de 44px | 18 |

### Achados críticos por tela (score ≥ 16)

| Tela | ID | Problema |
|---|---|---|
| Espera | E1 | Nenhuma indicação de progresso ou notificação — score 27 |
| Espera | E2 | Instrução "fale com o líder" é ação impossível no contexto — score 18 |
| Espera | E3 | Polling manual com botão "Atualizar" — anti-pattern de UX — score 18 |
| Almoço Cozinha | AC3 | Empty state sem contexto do que fazer — score 18 |
| Admin mobile | ADM1 | 3 dropdowns por usuário — density inviável em mobile — score 18 |
| Admin Auditoria | AU1 | Filtro por UID — ninguém sabe o próprio UID — score 18 |
| Reservas | RD1 | "A pagar" ambíguo — total ou saldo devedor? — score 18 |

### Telas auditadas

| Tela | Estado | Screenshot |
|---|---|---|
| Login | ✅ vazio | `login--mobile.png` |
| Espera | ✅ vazio | `espera--mobile.png` |
| Almoço Hub | ✅ vazio | `almoco-home--mobile.png` |
| Almoço Eventos | ✅ com dados | `almoco-eventos-com-dados--mobile.png` |
| Almoço Evento detalhe | ✅ com dados | `almoco-evento-detalhe--desktop.png` |
| Almoço Reservas | ✅ com dados | `almoco-reservas-com-dados--mobile.png` |
| Almoço Cozinha | ✅ com dados | `almoco-cozinha-com-dados--mobile.png` |
| Almoço Caixa | ✅ com dados | `almoco-caixa-com-dados--desktop.png` |
| Atendimento | ✅ vazio | `atendimento-home--mobile/desktop.png` |
| Admin Painel | ✅ vazio | `admin-home--mobile/desktop.png` |
| Admin Auditoria | ✅ com dados | `admin-auditoria-com-dados--mobile/desktop.png` |

---

## Comportamento declarado

- Quando o UX lead identificar um problema em uma tela, o agente deve abrir a tela no navegador, tirar screenshot, e mostrar o estado atual antes de propor qualquer mudança.
- Quando o UX lead aprovar uma direção, o agente implementa o componente/ajuste e abre no navegador para validação visual.
- Quando uma mudança tocar tokens do design system (`tokens.css`, `scheme.css`), o agente deve regenerar `scheme.css` via `scripts/gen-scheme.mjs` antes de fechar o ciclo.
- Quando um componente for alterado, o agente roda `just lint && just check` antes de declarar done.
- Quando o UX lead e o agente divergirem sobre uma decisão de design, o UX lead tem voto final — o agente documenta a decisão aqui como AD ou em `specs/STATE.md`.

---

## Critérios de qualidade

### Mobile-first (celular)
- Alvos de toque ≥ 44×44 px (WCAG 2.2 AA) — recomendado 48×48 px para personas em movimento (Cozinha, Atendente)
- Sem scroll horizontal
- Fontes legíveis sem zoom (body ≥ 16px, labels ≥ 14px)
- Ações primárias acessíveis com o polegar (zona inferior da tela)
- Formulários com campos suficientemente espaçados para teclado virtual não sobrepor o campo ativo
- Feedback de loading visível (skeleton ou spinner) para operações de rede
- Empty states com contexto: explicar o que a tela mostra e o que fazer quando vazia
- Contraste ≥ 4.5:1 para texto normal, ≥ 3:1 para texto grande

### Desktop (Caixa da Feijoada e Recepção AF)
- Densidade de informação alta — tabelas compactas são aceitáveis
- Atalhos de teclado considerados para fluxos repetitivos
- Viewport ≥ 1280px como referência principal

### Linguagem (validado pela auditoria)
- Termos operacionais em inglês podem permanecer onde são gíria da operação: "walk-in", "takeout", "check-in"
- Termos de UI devem estar em pt-BR: "ator" (não "actor"), "Painel" (não "Hub"), datas em dd/MM/yyyy
- Sem jargão técnico de sistema (UID, ID de banco de dados) exposto ao usuário final

---

## Decisões de stack (aprovadas pelo UX lead)

| Decisão | Escolha | Razão |
|---|---|---|
| Design system | **Manter m3-svelte** | Remoção completa complicaria a vida da dona do projeto — migração incremental se necessário |
| Customização | **Tokens + CSS custom properties** | Trocar paleta, tipografia e shape sobrescrevendo os tokens existentes |
| Novos componentes | **Svelte puro sobre m3-svelte** | Componentes novos criados em cima do que já existe, sem nova lib |
| CSS utilitário | **Sem Tailwind** | Conflito com sistema de tokens M3 já existente |
| Dark mode | **Requisito de primeira onda** | Suporte desde o início, não retrofitado depois |

## Identidade visual (norte para o Architect)

Logo: `JASSG_NewLogo_Grande.png` — círculo mandala em azul-periwinkle com estrela dourada central e pétalas brancas. Texto "Joanna de Ângelis" em serif azul-teal profundo, subtítulo "Spiritist Study Group" em teal médio.

Paleta de referência para tokens M3:

| Token M3 | Papel | Hex de referência | Origem na logo |
|---|---|---|---|
| `--md-sys-color-primary` | Azul-teal profundo | `#1B6584` | Borda do círculo + texto principal |
| `--md-sys-color-primary-container` | Azul-periwinkle claro | `#BDD4E8` | Fill do círculo |
| `--md-sys-color-tertiary` | Dourado / acento | `#E8C040` | Estrela central |
| `--md-sys-color-surface` | Branco levemente azulado | `#F6FAFD` | Pétalas brancas / fundo |
| `--md-sys-color-on-primary` | Branco puro | `#FFFFFF` | Contraste sobre primary |

Sensação de marca: **serena, espiritual, elegante** — teal profundo como dominante, dourado como acento pontual (ações de destaque, não fundo). Dark mode deve manter o mesmo vocabulário invertido (teal claro sobre fundo muito escuro).

O Architect define os valores exatos dos tokens usando `scripts/gen-scheme.mjs` com a `primaryKey` derivada da logo.

---

## Questões resolvidas

| # | Pergunta | Resposta |
|---|---|---|
| Q1 | Por onde começar? | Auditoria completa primeiro — inventariar todos os componentes existentes, identificar falhas por componente, definir critérios de aceite antes de qualquer implementação |
| Q2 | Quebrado vs. oportunidade? | Ambos — a auditoria revelou 5 bugs funcionais e oportunidades de UX nas demais telas |
| Q3 | Paleta de cores? | Definida a partir da logo JASSG (`JASSG_NewLogo_Grande.png`). Ver seção "Identidade visual" abaixo. |
| Q4 | Dark mode? | Requisito de primeira onda — dark mode já existe mas não foi auditado (T3). Deve estar correto no redesign |
| Q5 | Nomenclatura e linguagem? | Estratégia definida pela auditoria: termos operacionais em inglês (walk-in, takeout, check-in) são gíria da operação e podem permanecer; termos de UI devem ser pt-BR (ator, não actor; dd/MM/yyyy; sem UIDs expostos) |
| Q6 | Modo de colaboração? | Discutir → Documentar → Definir critérios → Atualizar spec → Implementar. Nenhum código antes do plano aprovado |

---

## Inventário preliminar de componentes

> Draft gerado a partir da auditoria. Fase Architect define prioridade e spec de cada um.

| Componente | Onde usado | Problema atual | Status |
|---|---|---|---|
| `StatusBadge` | Espera, Reservas, Cozinha | Nenhum padrão de badge de status | pendente |
| `EmptyState` | Todas as telas | Mensagens vazias sem contexto ou CTA | pendente |
| `LoadingFeedback` | Login, todas as telas | Nenhum feedback de operação em andamento | pendente |
| `TouchChip` | Eventos (Editar/Excluir), Espera (Atualizar) | Chips abaixo de 44px | pendente |
| `NavBack` | Todas as telas | Link de volta inconsistente, sem alvo de toque adequado | pendente |
| `AppBar` | Todas as telas | Nome como chip, sem identidade, sem hierarquia | pendente |
| `ReservaCard` | Almoço Reservas | Alta densidade, sem distinção visual de estado | pendente |
| `WalkinControl` | Almoço Cozinha | +/− funcional mas alvo a verificar | pendente |
| `AuditFilter` | Admin Auditoria | Filtro por UID inutilizável, sem carregamento padrão | pendente |
| `UserRoleRow` | Admin Painel | 3 dropdowns por linha — inviável em mobile | pendente |
| `PaymentBadge` | Caixa, Reservas | "A pagar" ambíguo entre total e saldo | pendente |

---

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Mudança de token afeta múltiplos componentes inesperadamente | Abrir screenshots de todas as telas afetadas antes de commitar |
| Ajuste mobile quebra visão desktop da mesma rota | Identificar e corrigir na mesma PR — não deixar regressão |
| UX lead aprova direção que conflita com convenção existente | Documentar como AD novo em STATE.md, convenção em `.claude/conventions/frontend-svelte.md` |
| Bug bloqueante encontrado durante redesign de componente | Corrigir o bug na mesma PR do componente afetado — não separar |
| Dark mode quebra com novo token | Screenshot em dark mode antes de fechar o ciclo — T3 é risco ativo |

---

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — Q1–Q6 fechadas
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada
- [x] Auditoria de linha de base conduzida e documentada (`docs/ux/audit-findings.md`)
- [x] Bugs funcionais separados dos achados de UX (fora do escopo)
- [x] Inventário preliminar de componentes criado (11 componentes)
- [x] Critérios de qualidade refinados com base na auditoria
- [x] **Aprovação do UX lead** — aprovado em 2026-06-17; prosseguir para Fase 2 (Architect)
