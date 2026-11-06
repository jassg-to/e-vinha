# specs/ROADMAP.md — O que falta construir (futuro)

> **Este arquivo lista só o trabalho restante.** Cada item está pré-escopado para virar input de `sdd-analista`.
> O que **já foi entregue não vive aqui** — quando um item fecha, ela sai deste arquivo e vira histórico em
> [specs/STATE.md](STATE.md) (passado: decisões AD/B/L + mapa de items concluídos + Quick Tasks). Os dois
> arquivos são complementares: **ROADMAP = futuro, STATE = passado.** Antes de pegar um item, conferir no STATE as
> decisões já tomadas que a afetam.

- Fonte da verdade do escopo: `docs/business-rules/`. Decisões já tomadas: `specs/STATE.md`.
- Ordem = dependências técnicas. Tamanho = Auto-Sizing do `CLAUDE.md` (sobe quando em dúvida).
- Ao iniciar um item: copiar o bloco para o prompt do `sdd-analista`, conferir os BRs citados, deixar o analyst refinar fronteiras.
- Cada item de browser exige smoke e2e de mutação (AD-023, L-001).

---

## CORREÇÕES E AJUSTES PENDENTES

### Atendimento Fraterno

- Na tela de agendamentos, agrupar por data. Ter a data sempre visível no scroll. Tem que ser fácil de identificar visualmente quais datas futuras ainda têm vaga (menos de cinco agendamentos).
- Na tela de serviços mensais, o botão de criar mês tá repetido todos os meses - não faz sentido - deveria ser um botão para ver (e marcar) o que foi marcado naquele slot de serviço/mês.

### Almoço Fraterno

- Não tem forma de ver meses passados. Acho que seria interessante permitir que a tela do caixa permita ver as datas passadas, inclusive as que já foram congeladas (respeitando o congelamento).

### Membros

- Queremos incluir forma de pagamento.
- Interessante ter um relatório de sócios em dia para a AGM (reunião geral anual) e quaisquer reuniões extraordinárias. Acrescentar filtro opcional de data de renovação.
- Queremos integrar com um cadastro inicial preenchido via Google Forms que foi criado usando a conta corporativa do JASSG. Assim fica mais fácil deixar que os próprios membros preencham dados fáceis de errar como e-mail e endereço.
  - O formulário já existe: [F1] (links em `specs/ROADMAP.links.DNP.md`, fora do git)

### Importação de dados de planilhas

- No Almoço, o que estiver em parênteses na coluna de nome são anotações do pedido e não parte do nome
- Rola importar direto do Google ao invés de usar arquivas xlsx? As planilhas no drive são as verdadeiras fontes primárias:
  - [F1]
  - [F2]
  - [F3]
  - [F4]

### Página Principal (Login)

- "Reservas. Almoço. Financeiro." Tipo, ok, lindão meio olha-que-legal, mas a meu ver não faz sentido. Pra quem tá olhando pra tela de login, não tô tentando vender que o sistema é útil. O que eu tô tentando vender é que se você é voluntário da casa, sim, você encontrou, aqui é o lugar pra usar os dados de trabalho das atividades. A vibe é um pouco audiência cativa-mas-não-muito: respeitar a vontade de ajudar dos voluntários e não incomodar com palavras inúteis.
- Seria legal incluir alguma coisa super discreta que faça referência a uma vinha? Um emoji de cacho de uva? Um galho de parreira? Uma marca-d'água do [símbolo no Prolegômenos no Livro dos Espíritos](https://extras.ceallankardec.org.br/videira_kardec.png)? UMA COISA SÓ, simples e sem chamar a atenção.
- Eu gostaria de uma marcação clara pra versão teste do sistema. Talvez um esquema de cor diferente, ou uma tarja no fundo. Qual é a prática comum sem bagunçar o layout com um banner feio?

---

## NOVOS MÓDULOS

### Voluntários

- A Erika planejou todo um esquema: [V1] (link em `specs/ROADMAP.links.DNP.md`)
- Seria interessante incluir uma integração com o DocuSign se isso for possível. Temos uma conta nonprofit lá. Não sei nada. Me diga o que investigar.
- Há interesse em dar

---

## PLATAFORMA — Melhorias técnicas, não-jornada

> Itens que não são jornada de usuário mas habilitam operação/qualidade. Sem ordem fixa; cada um entra **quando sua precondição existir**, não antes. Hoje todos pressupõem **usuários reais + tráfego**, que ainda não temos.

### Loop and Trigger — `Large/Complex` — **bloqueado: exige usuários reais + observabilidade**
**Depende de:** telemetria de erro estruturada em prod (não existe hoje) · **BRs:** —
Pipeline de melhoria contínua: produção detecta erro → dispara agente → investiga → **abre PR para review humano**.
- **Precondição dura:** sem usuários não há stream de erros; sem observabilidade (structured logging / error aggregation) não há insumo. O backend loga só no startup ([cmd/server/main.go](../backend/cmd/server/main.go)).
- **Faseamento obrigatório:** (a) telemetria estruturada → (b) agente investiga e **notifica** (não abre PR) → (c) auto-PR com gate de review humano. Pular para (c) é construir máquina sem insumo.
- **Guarda-corpo inegociável:** respeitar invariantes do [CLAUDE.md](../CLAUDE.md) e **nunca** fazer merge sem humano.
- **Custo:** cada disparo é run de agente faturado; sem volume real o ROI é negativo.
