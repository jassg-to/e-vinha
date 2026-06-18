# Base de Conhecimento — Auditoria UX/UI

> Referência usada nas auditorias de tela do e-vinha.
> Fontes: Nielsen Norman Group, Heurilens, WCAG 2.2 (W3C), MDN.

---

## 1. Heurísticas de Nielsen (base de toda avaliação)

As 10 heurísticas de Nielsen são o padrão da indústria para avaliação de usabilidade. Cada tela é avaliada contra esses princípios.

| # | Heurística | O que verificar |
|---|---|---|
| H1 | **Visibilidade do status do sistema** | O usuário sempre sabe o que está acontecendo? Há feedback de loading, sucesso e erro? |
| H2 | **Linguagem do usuário** | A UI usa a linguagem do usuário, não do sistema? Sem jargão técnico? |
| H3 | **Controle e liberdade** | O usuário pode desfazer, cancelar, voltar? Há saídas claras de todos os fluxos? |
| H4 | **Consistência e padrões** | Elementos similares se comportam da mesma forma em todo o app? |
| H5 | **Consistência interna** | A aparência e função dos elementos é uniforme dentro do produto? |
| H6 | **Prevenção e recuperação de erros** | Erros são prevenidos? Quando ocorrem, a mensagem é clara e acionável? |
| H7 | **Reconhecimento > Memorização** | O usuário vê as opções disponíveis ou precisa lembrar o que fazer? |
| H8 | **Flexibilidade e eficiência** | Usuários frequentes conseguem fazer ações com menos passos? |
| H9 | **Design minimalista** | Só os elementos necessários estão presentes? Nada compete com a ação principal? |
| H10 | **Ajuda e documentação** | Há onboarding, tooltips ou suporte quando o usuário se perde? |

---

## 2. Checklist Mobile — 20 pontos críticos

Fonte: [Heurilens — Mobile UX Audit Checklist](https://heurilens.com/blog/core-ux/mobile-ux-audit-checklist-critical-issues)

### Toque e Interação
- [ ] **Tamanho do alvo** — mínimo 44×44px para qualquer elemento interativo
- [ ] **Espaçamento entre alvos** — mínimo 8px de espaço não-interativo entre elementos adjacentes
- [ ] **Conflito de gestos** — gestos customizados não conflitam com gestos do sistema (swipe back, scroll)
- [ ] **Zona do polegar** — ações críticas estão no terço inferior da tela (zona de conforto do polegar)
- [ ] **Feedback de resposta** — feedback visual aparece em até 100ms após o toque

### Performance
- [ ] **Core Web Vitals mobile** — LCP < 2.5s, INP < 200ms, CLS < 0.1
- [ ] **Imagens otimizadas** — `srcset` e formatos modernos para telas mobile
- [ ] **Bundle JS** — código não utilizado identificado e diferido

### Navegação e Arquitetura
- [ ] **Hamburguer menu** — ícone visível com alvo de toque adequado
- [ ] **Navegação inferior** — destinos de maior frequência com rótulos de texto visíveis
- [ ] **Experiência de busca** — teclado correto disparado automaticamente
- [ ] **Back navigation** — comportamento consistente em modais, formulários e fluxos

### Conteúdo e Leitura
- [ ] **Tamanho de fonte** — mínimo 16px no corpo, 45–75 caracteres por linha
- [ ] **Contraste em luminosidade variável** — ideal 7:1 para texto crítico em mobile
- [ ] **Prioridade de conteúdo** — conteúdo essencial acima da dobra

### Formulários
- [ ] **Tipo de teclado** — `inputmode` correto por campo (tel, email, numeric, etc.)
- [ ] **Autofill** — campos com atributos corretos para o browser preencher automaticamente
- [ ] **Estado de erro** — validação inline que preserva os dados válidos já digitados

### Conversão
- [ ] **Fluxos de alta importância** — mínimo de passos, sem fricção desnecessária
- [ ] **Sinais de confiança** — credibilidade posicionada próxima da ação principal

---

## 3. WCAG 2.2 — Critérios Mobile (AA)

Fonte: [W3C WCAG2Mobile](https://www.w3.org/TR/wcag2mobile-22/), [MDN Mobile Accessibility](https://developer.mozilla.org/en-US/docs/Web/Accessibility/Guides/Mobile_accessibility_checklist)

| Critério | Requisito | Nível |
|---|---|---|
| **Alvo de toque mínimo** | 24×24 CSS px (exceções para inline e user-controlled) | AA |
| **Alvo de toque recomendado** | 44×44 CSS px | AAA |
| **Contraste de texto normal** | 4.5:1 (texto < 18pt ou < 14pt bold) | AA |
| **Contraste de texto grande** | 3:1 (texto ≥ 18pt ou ≥ 14pt bold) | AA |
| **Orientação** | Suporte a portrait e landscape sem perda de conteúdo | AA |
| **Reflow** | Conteúdo apresentável em 320px sem scroll horizontal | AA |
| **Gestos de ponteiro** | Alternativa single-pointer para gestos multi-touch | A |
| **Movimento de arrastar** | Alternativa single-pointer para drag | AA |

---

## 4. Fórmula de Prioridade

Para cada problema encontrado na auditoria, calcular:

**Prioridade = Severidade × Frequência × Alcance**

Cada dimensão de 1 a 3:

| Dimensão | 1 | 2 | 3 |
|---|---|---|---|
| **Severidade** | Cosmético | Dificulta o uso | Bloqueia o uso |
| **Frequência** | Raro | Às vezes | Sempre |
| **Alcance** | 1 persona | Algumas personas | Todas as personas |

Score máximo: 27 — Score mínimo: 1
- **1–6:** Baixa prioridade (nice to have)
- **7–15:** Média prioridade (próximo sprint)
- **16–27:** Alta prioridade (resolve antes de qualquer outra coisa)

---

## 5. Contexto específico do e-vinha

Fatores que ampliam a severidade de problemas mobile neste projeto:

| Persona | Fator agravante |
|---|---|
| Cozinha da Feijoada | Ambiente barulhento, celular com possível luva, urgência no dia do evento |
| Atendente do AF | Em movimento durante sessão, stress de tempo real, celular com uma mão |
| Reservador | Uso eventual, pode estar distante do sistema há semanas — deve ser óbvio sem memorização |
| Admin/Delegador | Uso esporádico, alto impacto por ação (aprovar/revogar acesso) |
