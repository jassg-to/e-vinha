# Analyst: Tela de login — identidade da casa e marcador de ambiente

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
> Origem: seção `### Página Principal (Login)` de [specs/ROADMAP.md](../ROADMAP.md).
> Decisões da dona tomadas em 2026-09-07 (registradas em *Questões resolvidas*).

## Objetivo

**Escopo:** Large

Duas necessidades diferentes que dividem a mesma superfície — a primeira coisa que qualquer
pessoa vê ao abrir o e-vinha.

**1. A tela de login fala com quem já decidiu ajudar.** Hoje ela vende utilidade
("Reservas. Almoço. Financeiro."), e vender utilidade é resolver um problema que o voluntário
da casa não tem: ele não está avaliando se o sistema é bom, está procurando confirmação de que
chegou no lugar certo. A audiência é cativa-mas-não-muito — quem chega ali já quer ajudar, e
palavra a mais é atrito, não persuasão. Junto disso, a tela deve carregar **uma** referência
discreta à vinha que dá nome ao sistema.

**2. Quem opera precisa saber em que ambiente está.** Existem hoje três destinos vivos
(local com emulador, `test`/testinha.jassg.ca + preview channels de PR, `prod`/evinha.jassg.ca)
e **nada** na interface os distingue. O risco não é estético: é a pessoa mexer em dado de teste
achando que é produção, ou o contrário. Esse risco se materializa **depois** do login — na tela
de Caixa, na folha impressa que vai pra cozinha, no cadastro de membro — e por isso a marcação
não pode viver só na tela de entrada.

**Papel afetado:** nenhum papel específico. O login é pré-autenticação (não há `roles` ainda), e
o marcador de ambiente vale para toda a base, inclusive `roles = {}` (tela de espera). Quem mais
se beneficia da marcação é quem opera dado real: Caixa, Cozinha, Recepção, secretário de Membros,
admin.

**Dispositivo:** ambos. O login é mobile-first (voluntários de Almoço e Atendimento entram do
celular) e também roda em desktop; Caixa e Recepção são desktop por decisão. O marcador precisa
existir nas duas larguras sem comer área útil, e também no papel impresso.

## Escopo

**Incluído:**

- Substituição do bloco de headline do painel de identidade do login — o kicker "Sistema de
  gestão" e a headline "Reservas. Almoço. Financeiro." saem juntos.
- Um único elemento visual de vinha na tela de login: marca-d'água do símbolo da videira de
  Kardec, **substituindo** a decoração geométrica ("orbs") que já existe no painel.
- Marcação de ambiente visível em **toda** a aplicação quando o ambiente não é produção: tela de
  login, telas internas, tela de espera, telas de carregamento/erro dos guards e folhas de
  impressão.
- Propagação da identificação de ambiente por **todos** os canais de build/deploy existentes:
  dev local, `test`, preview channel de PR e `prod`.
- Título da aba do navegador prefixado com o ambiente quando não é produção.

**Excluído (não-objetivos):**

- Redesenho do layout de dois painéis do login (escuro/identidade + claro/CTA) — a estrutura fica.
- Qualquer mudança no fluxo de autenticação: botão Google, popup, `syncUser`, redirect, mensagem
  de falha, `ThemeToggle`, texto "Apenas contas autorizadas têm acesso".
- Substituição ou redesenho do `logo-mandala` — ele continua sendo a identidade; a videira entra
  como textura de fundo, não como logo.
- Marcação de ambiente no **backend** (corpo de resposta da API, headers, logs). Só a superfície
  visual do SPA.
- Qualquer variação de marcação por papel — todo mundo vê exatamente a mesma coisa.
- Página institucional, landing pública ou qualquer conteúdo voltado a quem não é voluntário.
- Bloquear, degradar ou restringir funcionalidade em ambiente de teste. A marcação **informa**;
  não impede nada.

## Comportamento

### Tela de login

- Quando alguém abre `/login`, o painel de identidade deve apresentar **"Você chegou no lugar
  certo."** como headline e **"Os dados de trabalho das atividades da casa ficam aqui."** como
  linha de apoio, sem nenhum outro texto entre o logo e a headline.
- Quando o painel de identidade é exibido, ele deve conter **exatamente um** elemento decorativo:
  a marca-d'água da videira. Nenhuma outra forma decorativa coexiste com ela.
- Quando a marca-d'água é exibida, ela deve ler-se como textura de fundo — nunca competir com a
  headline nem com o logo pela atenção, e nunca reduzir o contraste do texto que passa por cima.
- Quando a tela é estreita, a headline nova deve caber sem corte e a marca-d'água não deve
  aumentar a altura do painel nem empurrar conteúdo.
- Quando um leitor de tela percorre a página, ele deve anunciar headline e linha de apoio, e
  **não** deve anunciar a marca-d'água.

### Marcador de ambiente

- Quando o build identifica o ambiente como **produção**, nenhuma marcação de ambiente aparece
  em lugar nenhum — nem na tela, nem no título da aba, nem no papel impresso.
- Quando o build identifica **qualquer ambiente que não seja produção**, toda tela deve exibir a
  marcação, sem exceção: login, telas internas, tela de espera, telas de carregamento e erro dos
  guards, e folhas de impressão.
- Quando a identificação de ambiente está **ausente ou com valor desconhecido**, o sistema deve
  tratar como não-produção e rotular o ambiente como *não identificado* — nunca presumir produção.
- Quando a marcação é exibida, ela deve **nomear o ambiente por escrito**. Cor sozinha não
  comunica o ambiente.
- Quando a pessoa está em ambiente não-produção, o título da aba do navegador deve começar por
  um marcador do ambiente.
- Quando uma folha é impressa a partir de ambiente não-produção, o papel resultante deve carregar
  a marcação de forma legível em impressão monocromática.
- A marcação nunca é dispensável, fechável ou ocultável pela pessoa.
- A marcação não deve cobrir conteúdo existente, desalinhar a barra do app, nem introduzir
  rolagem que antes não existia.
- A marcação deve permanecer legível nos temas claro e escuro.

## Regras e restrições

- **pt-BR** em toda string nova visível (headline, linha de apoio, rótulo de ambiente, prefixo do
  título da aba).
- **Acessibilidade:** o rótulo de ambiente é texto de verdade, exposto a tecnologia assistiva, com
  contraste mínimo 4.5:1 sobre o seu fundo. Cor não pode ser o único portador da informação
  (WCAG 1.4.1). A marca-d'água é puramente decorativa e fica invisível para leitor de tela.
- **Proveniência do símbolo:** a videira de Kardec vem de obra publicada em 1862, em domínio
  público — confirmado pela dona em 2026-09-07, sem pendência de licença. O asset **tem que ser
  servido pelo próprio app**: a SPA é estática (`adapter-static`) e não pode depender de imagem
  hospedada por terceiro.
- **A identificação de ambiente é resolvida no build, não inferida de hostname em runtime.** O
  preview channel de PR tem hostname gerado com hash variável
  (`https://test-evinha--pr-N-<hash>.web.app`), então casar por URL é frágil por construção.
- **Nenhum ambiente pode herdar o default de outro.** `.claude/conventions/git-workflow.md` §4
  registra que `npm run build` cai no modo `production` e que **cada `VITE_*` omitida no bloco
  `env:` do `deploy.yaml` vaza o valor de prod no build de `test`**. A identificação de ambiente
  nova está sujeita exatamente a essa armadilha, e é justamente o valor cuja contaminação anula a
  feature inteira. Precisa ser declarada explicitamente nos quatro canais: dev local, `test`,
  preview de PR e `prod`.
- **O preview channel de PR é ambiente de teste** e tem que se marcar como tal — ele builda com
  `vite build --mode development` contra `test-evinha`.
- **Nenhuma escrita.** A feature não toca Firestore, `firestore.rules`, índices, papéis nem
  audit. Não há mutação — logo, o invariante de mutação+audit no mesmo batch/transaction não se
  aplica aqui.
- **`adapter-static` permanece.** Qualquer guard reativo tocado mantém o `if (browser)` antes de
  `goto()` — `vite build` executa componentes em Node para gerar o shell estático (AD-005).
- **Overrides locais** de qualquer variável nova vão em `.env.development.local`, nunca em
  `.env.local` (AD-009).

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Build de produção sem a identificação declarada | Trata como não-produção e mostra *ambiente não identificado*. Produção nunca fica silenciosamente indistinguível de teste; o erro fica visível e corrigível. |
| Preview channel de PR (hostname com hash variável) | Marcado como ambiente de teste, igual a testinha. |
| Dev local com emulador | Marcado, com rótulo próprio de ambiente local — distinguível de `test`. |
| Tela de espera (`roles = {}`) | Marcação presente. É onde alguém novo passa mais tempo olhando. |
| Telas "Carregando…", "Carregando perfil…" e erro irrecuperável dos guards | Marcação presente. São telas onde a pessoa fica presa e pode concluir o ambiente errado. |
| Folha de takeout impressa a partir de `test` | O papel sai com a marcação legível em preto e branco — um papel de teste não pode ser confundido com o que vai pra cozinha. |
| Folha impressa a partir de produção | O papel sai limpo, sem marcação nenhuma. |
| Mobile com notch / safe area | A marcação respeita `safe-area-inset`; não fica sob a barra de status nem sob o entalhe. |
| Tema escuro | Rótulo legível e marca-d'água presente sem estourar nem sumir; a marca-d'água já vive sobre painel escuro. |
| Login em tela estreita | Headline nova cabe sem corte; o painel escuro continua dimensionado pelo conteúdo. |
| Leitor de tela no login | Anuncia headline e linha de apoio; ignora a marca-d'água; anuncia o ambiente quando não é produção. |
| Aba do navegador em produção | Título sem prefixo algum. |

## Critérios de aceite

- [ ] `/login` não contém em lugar nenhum as strings "Sistema de gestão", "Reservas", "Almoço." ou "Financeiro." como headline.
- [ ] `/login` exibe "Você chegou no lugar certo." e "Os dados de trabalho das atividades da casa ficam aqui.", nessa ordem.
- [ ] O painel de identidade do login tem exatamente um elemento decorativo; os quatro orbs não existem mais.
- [ ] O asset da videira é servido pela própria aplicação; nenhuma requisição sai para domínio de terceiro ao carregar `/login`.
  - *Escopo do critério (Critic R1-W1):* vale para assets e fontes (imagem, CSS, fontes, JS do bundle). As requisições do fluxo de auth do Firebase são exceção e não-objetivo, numa lista fechada: `<projeto>.firebaseapp.com`, `apis.google.com` (gapi do iframe de auth), `identitytoolkit.googleapis.com`, `securetoken.googleapis.com`, `firestore.googleapis.com` e a API do próprio app. A verificação automatizada roda só sob emulador, em Desktop Chrome (Architect D8).
- [ ] A marca-d'água não é anunciada por tecnologia assistiva.
- [ ] Em build de produção: nenhuma marcação de ambiente na tela, no título da aba ou no papel impresso.
- [ ] Em build de `test`: marcação presente em `/login`, em uma tela interna qualquer, na tela de espera e na folha de impressão.
- [ ] Em build sem a identificação declarada: marcação presente com rótulo de ambiente não identificado.
- [ ] O rótulo do ambiente é texto acessível, não apenas cor, com contraste ≥ 4.5:1.
- [ ] A marcação não introduz rolagem horizontal nem desalinha a barra do app em nenhuma das duas larguras.
- [ ] Frontend limpo: `npm run lint` e `npm run check` passam.
- [ ] Todas as strings novas em pt-BR.

**Nota de verificação para a Fase 2:** o ROADMAP registra que "cada item de browser exige smoke
e2e de mutação (AD-023, L-001)". Esta feature **não tem mutação** — é inteiramente
apresentacional. A verificação equivalente é asserção de DOM sobre as telas afetadas (login,
uma tela interna, espera, folha de impressão) sob pelo menos dois valores de ambiente. O
Architect decide o veículo; o ponto é não deixar a regra virar checkbox vazio nem inventar uma
mutação que a feature não tem.

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| O que substitui "Reservas. Almoço. Financeiro."? | Headline "Você chegou no lugar certo." + linha de apoio "Os dados de trabalho das atividades da casa ficam aqui." O kicker "Sistema de gestão" sai junto. Decisão da dona, 2026-09-07. |
| Qual dos três elementos de vinha propostos no ROADMAP? | A marca-d'água do símbolo da videira de Kardec (não o emoji 🍇, não o galho no rodapé). Decisão da dona, 2026-09-07. |
| E os orbs decorativos que já estão lá? | Saem. "UMA COISA SÓ" só é verdade se a videira **substituir** a decoração existente em vez de somar a ela. |
| A proveniência da imagem da videira é um problema? | Não. Obra de 1862, domínio público — confirmado pela dona em 2026-09-07. Continua valendo que o asset seja local, por ser SPA estática, não por licença. |
| A marcação de ambiente fica só na tela de login, como o ROADMAP pediu literalmente? | Não — app inteiro. O risco real (operar dado de teste achando que é produção) acontece depois do login. Decisão da dona, 2026-09-07, cientes de que isso sobe o escopo para Large. |
| Banner no topo, então? | Não. A prática comum é a combinação de faixa fina na borda + rótulo curto de ambiente perto do topo + prefixo no título da aba, com cor por ambiente e nada em produção — exatamente para não gastar layout. Ver *Fontes*. |
| Produção mostra alguma coisa? | Nada. Ausência de marcação **é** o sinal de produção. |
| E se a identificação de ambiente faltar no build? | Falha ruidosa: trata como não-produção e rotula como não identificado. O modo de falha perigoso é teste parecer produção, não o contrário. |
| Mobile ou desktop? | Ambos, mais o papel impresso. Login é mobile-first; a marcação vale nas duas larguras e na folha. |
| Precisa de Firestore, audit, security rules ou mudança de papéis? | Não. Nenhuma escrita, nenhuma leitura nova. |
| Por que Large e não Medium, se é "só CSS e texto"? | Porque a identificação de ambiente atravessa frontend + `.env.*` + `deploy.yaml` + variáveis do GitHub Environment. É a camada de deploy que faz o escopo, não a de UI. |

## Fontes

Prática comum de marcação de ambiente (consultado 2026-09-07):

- [Drupal — Types of indicators and integrations (Environment Indicator)](https://www.drupal.org/docs/extending-drupal/contributed-modules/contributed-module-documentation/environment-indicator/types-of-indicators-and-integrations)
- [Userflow — Highlighting of Staging environments](https://www.userflow.com/blog/highlighting-of-staging-environments)
- [365i Environment Indicator (plugin WordPress)](https://www.365iwebdesign.co.uk/news/2026/01/25/365i-environment-indicator-wordpress-plugin/)

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica — login é pré-auth (sem papel), marcador serve quem opera dado real
- [x] Fronteiras de escopo explícitas — o que entra e o que fica fora
- [x] Todas as ambiguidades resolvidas — as três decisões da dona fechadas em 2026-09-07
- [x] Comportamento declarativo, não prescritivo
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada — ambos, mais impressão
