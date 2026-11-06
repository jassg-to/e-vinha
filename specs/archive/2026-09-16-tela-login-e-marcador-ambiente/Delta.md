# Delta: Tela de login — identidade da casa e marcador de ambiente

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe apenas quando esta feature modifica comportamento existente.

## ADICIONADO

- **Marcação de ambiente.** Não existe hoje nenhuma marcação visual, textual ou de título de aba
  que distinga local / `test` / `prod`. Passa a existir e a valer em toda tela do SPA quando o
  ambiente não é produção.
- **Identificação explícita do ambiente no build.** Hoje o ambiente só é distinguível
  indiretamente, por `VITE_FIREBASE_PROJECT_ID`. Passa a existir uma identificação explícita,
  declarada em todos os canais de build/deploy (dev local, `test`, preview de PR, `prod`).
- **Prefixo de ambiente no título da aba** quando o ambiente não é produção.
- **Marcação de ambiente nas folhas de impressão** (route group `(print)`), legível em impressão
  monocromática.
- **Comportamento de falha ruidosa:** identificação de ambiente ausente ou desconhecida passa a
  produzir o rótulo *ambiente não identificado* em vez de silêncio.
- **Marca-d'água da videira de Kardec** no painel de identidade do login, servida como asset local.

## MODIFICADO

- **Kicker do painel de identidade do login:** "Sistema de gestão" → *removido* (ver REMOVIDO).
- **Headline do painel de identidade do login:** "Reservas. / Almoço. / Financeiro." →
  **"Você chegou no lugar certo."**
- **Linha abaixo da headline:** não existia → **"Os dados de trabalho das atividades da casa
  ficam aqui."**
- **Decoração do painel escuro do login:** quatro formas geométricas circulares ("orbs") →
  **um** elemento decorativo, a marca-d'água da videira.
- **Título da aba do navegador:** título único para todos os ambientes → prefixado pelo ambiente
  fora de produção; inalterado em produção.

## REMOVIDO

- O kicker "Sistema de gestão" acima da headline do login.
- A headline de três palavras "Reservas. Almoço. Financeiro." e a proposta de valor que ela
  fazia — a tela deixa de argumentar que o sistema é útil.
- Os quatro elementos decorativos circulares do painel escuro do login. Removidos por
  substituição, não por simplificação: a instrução "UMA COISA SÓ" só se cumpre se a videira
  ocupar o lugar deles.

## NÃO MUDA (fronteira explícita)

Registrado aqui porque a mudança é visual e a tentação de "já que estamos aqui" é alta:

- Layout de dois painéis do login (escuro/identidade + claro/CTA) e seu comportamento responsivo.
- Painel claro inteiro: "Bem-vindo ao e-vinha", botão Google, estado de carregamento, mensagem de
  falha de autenticação, "Apenas contas autorizadas têm acesso.".
- Rodapé "JASSG · Uso interno".
- `logo-mandala.svg` como identidade, no login e na barra do app.
- `ThemeToggle` e o esquema de temas claro/escuro.
- Fluxo de autenticação: popup Google, `syncUser`, parâmetro `redirect`, guards de rota.
- Backend, Firestore, `firestore.rules`, índices, papéis e audit — intocados.
