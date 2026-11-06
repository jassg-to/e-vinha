# Analyst: Painel admin em tempo real

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.
>
> **Estado:** questões Q1–Q9 respondidas pela Liz em 2026-09-24 (ver *Questões resolvidas*). Aguardando revisão final antes da Fase 2.

## Objetivo

**Escopo:** Complex

Hoje o Painel Administrativo (`/admin`) busca a lista de pessoas-com-login **uma única vez**, ao abrir a tela. Se alguém faz o primeiro login enquanto o painel está aberto, quem administra só vê essa conta depois de recarregar a página na mão.

O caso central é o **onboarding**. Um voluntário novo entra com Google e cai na tela de espera. Essa tela **já** é reativa: quando o admin concede um papel, ela redireciona sozinha. O lado do admin ficou para trás, porque ele precisa recarregar para ver a pessoa chegar. A feature fecha esse par. O admin (ou delegador) vê a conta nova aparecer como "Aguardando" sem recarregar, concede o papel, e o voluntário é liberado na hora. Os dois lados do onboarding passam a ser em tempo real.

**Papel afetado:** quem acessa o painel, ou seja, `roles.gestao` presente (`"admin"` **ou** `"delegador"`, o mesmo público do `GET /api/v1/users` atual; Q7).

**Por que Complex:** é o **primeiro canal de dados de longa duração** servido pelo backend Go. Até hoje ele só responde request/response; todo tempo real do app vem do JS SDK via `onSnapshot`. A feature traz padrão novo (streaming ou long-poll no Go+Chi) e toca várias áreas ao mesmo tempo: autenticação numa conexão longa, CORS, comportamento do Cloud Run (timeout, escala, cobrança) e o ciclo de vida da tela.

**Mobile vs desktop:** ambos. A tela já tem layout de tabela (desktop) e de cards (mobile, `< 600px`). O comportamento de tempo real vale igual nos dois. Em celular, a aba ou o app irem para segundo plano segue a regra de pausa e ressincronização (Q4).

### Restrição de partida (decidida antes desta fase, não se rediscute)

**Rota (B): os dados da lista continuam passando só pelo backend (Admin SDK).** Não se abre nenhuma nova leitura de `pessoas`/`users` via `firestore.rules` para o cliente. Motivo: a rota (A), com `onSnapshot` direto na coleção `pessoas` liberada para admins, poria no cliente de qualquer admin o PII de todo o catálogo (nome, contato, papéis; ~375+ pessoas após a importação real). Isso inclui pessoas **sem** login, que o painel nem mostra. Em (B), a superfície de leitura continua sendo exatamente a do `GET /api/v1/users` de hoje.

### Correção de premissa

O briefing dizia que o app nunca usa `onSnapshot` em "coleção/lista de terceiros". **Isso não procede.** A AD-030 (Caixa) faz `onSnapshot` na subcoleção `eventos/{id}/reservas` inteira, liberada por papel (`roles.almoco`). Então listener de coleção no cliente **já existe** como precedente, e era exatamente a rota (A). A decisão por (B) continua de pé pelo motivo de PII acima: reservas de um evento são dado operacional do módulo, enquanto o catálogo de pessoas é identidade de toda a equipe. Mesmo assim, o precedente deve ficar citado na AD que esta feature vai gerar.

---

## Escopo

O escopo tem duas camadas, por decisão da Liz na Q1: *"A necessidade é de contas novas. Se a complexidade pra mostrar todas as alterações é parecida então beleza, mas não é super necessário."*

**Incluído (obrigatório):**

- Com o painel aberto, **contas novas** aparecem na lista **sem recarregar**, em no máximo ~5s (Q2). "Conta nova" é uma pessoa que passa a ter ≥1 login e por isso entra no recorte da lista. O caso típico é o primeiro login, em que a `Pessoa` nasce com `roles = {}` e aparece como "Aguardando".
- A linha nova ganha um **realce breve e discreto**, sem som, snackbar ou popup (Q5).
- Filtros ativos (Todos/Ativos/Aguardando/Almoço/…) continuam valendo sobre a lista atualizada.
- A visibilidade da lista em tempo real continua **exatamente** a de hoje: mesmo gate (`roles.gestao` presente), mesmo recorte (pessoas com ≥1 login, sem tombstones de mesclagem) e mesmos campos.
- Se o viewer perde o acesso (`roles.gestao` removido, login desvinculado, sessão revogada) com o painel aberto, as atualizações param de chegar a ele. **Isto é requisito de segurança obrigatório**, independente do stretch abaixo.
- Com a aba em segundo plano, o tempo real pausa. Ao voltar, ele ressincroniza para o estado atual (Q4).
- Degradação: se o canal cair, a tela tenta se reconectar sozinha. Se não conseguir, a lista carregada continua utilizável e aparece um **aviso discreto e persistente** em pt-BR, sem bloquear a tela (Q5).
- Nova AD no `specs/STATE.md` registrando o padrão de canal longo no backend e a escolha (B) × (A). O número precisa ser conferido na Fase 2: o cabeçalho do STATE diz "próxima AD-063", mas a AD-063 já existe no corpo, e o commit `23ceaed` cita uma AD-064 que **não** está registrada no `STATE.md`. Provavelmente a próxima livre é AD-065, depois de registrar a AD-064.
- Atualizar `.claude/conventions/backend-go.md` (e `firebase.md`, se o mecanismo envolver listener do Admin SDK) com o padrão novo. Hoje nenhuma convenção fala de streaming, SSE, long-poll ou `Snapshots` no backend. O grep em `backend/` por `Snapshots(` dá zero, então este seria o primeiro listener do Admin SDK no projeto.

**Stretch (opcional, condicionado ao custo, decisão do Architect):**

- Refletir em tempo real também as **demais mudanças visíveis** na lista:
  - papel alterado por outro admin ou delegador;
  - nome editado no catálogo;
  - login vinculado ou desvinculado;
  - pessoa mesclada que some da lista.
- **Critério:** entra só se não aumentar a complexidade da Fase 2 de forma relevante. Exemplo de quando entra: o mecanismo escolhido já ressincroniza a lista inteira a cada evento, e aí cobrir tudo sai praticamente de graça. Se cobrir essas mudanças exigir detecção, eventos ou tratamento de UI específicos, **fica fora**. O Architect decide com base no custo real e registra a decisão e o motivo no `Architect.md`.
- **Efeito colateral aceito:** mesmo sem o stretch, uma ressincronização (volta de segundo plano, reconexão) traz o estado atual completo. Mudanças de terceiros aparecem nesses momentos, e isso não é defeito.

**Excluído (não-objetivos):**

- **Rota (A)**: nenhuma mudança em `firestore.rules` para `pessoas` ou `users`.
- Tempo real em **outras** telas de gestão: log de auditoria (`/admin/auditoria`) e catálogo de Pessoas (`/membros/pessoas`) (Q8).
- Notificação fora da tela: push, som, e-mail ou badge no drawer avisando "tem conta nova aguardando".
- Contador ou resumo do tipo "N aguardando" (Q5 escolheu só o realce da linha).
- Detecção, aviso ou bloqueio de **edição concorrente** de papéis. Continua valendo a última escrita, como hoje (Q6).
- Mudanças no gate, no recorte ou nos campos da lista.
- Transformar o canal em infraestrutura genérica de tempo real para outros módulos. Se a Fase 2 extrair algo reutilizável, tudo bem, mas nenhum segundo consumidor entra nesta feature.
- Mudar o fluxo do voluntário na tela de espera (já é reativo).

---

## Comportamento

**Obrigatório:**

- Quando alguém faz o **primeiro login** (a `Pessoa` nasce com `roles = {}`) enquanto um admin ou delegador está com o painel aberto, a pessoa deve aparecer na lista desse viewer como "Aguardando", sem ação dele, em no máximo ~5s.
- Quando uma conta nova aparece, a linha dela deve receber um realce breve e discreto, sem som, snackbar ou popup.
- Quando o **próprio viewer** altera um papel pelo painel, a linha deve refletir o resultado uma vez, sem piscar e sem voltar ao valor antigo se uma atualização ou ressincronização trouxer a mesma mudança.
- Quando o viewer **perde `roles.gestao`** (ou o login dele deixa de resolver para uma pessoa com `roles.gestao`) com o painel aberto, ele deve parar de receber dados da lista em no máximo ~5s. A tela já redireciona pelo guard reativo do `sessaoStore`, mas o canal não pode continuar entregando dados depois disso.
- Quando o **token do viewer expira** durante uma sessão longa de painel aberto (o token de ID do Firebase dura 1h), o tempo real deve continuar funcionando sem ele fazer nada, enquanto a sessão Firebase dele continuar válida.
- Quando o canal **cai** (rede, reinício ou deploy do backend, timeout de infra), a tela deve se reconectar sozinha. Ao reconectar, deve mostrar o estado **atual** da lista, incluindo contas criadas durante a queda.
- Quando o canal **não consegue** se restabelecer, a lista carregada continua utilizável e o viewer vê um aviso discreto e persistente em pt-BR (ex.: "Atualização automática indisponível — recarregue para ver mudanças"). Quando o canal volta, o aviso some.
- Quando a aba vai para **segundo plano**, o canal é pausado. Quando ela volta ao primeiro plano, a lista é ressincronizada para o estado atual.
- Quando o viewer **sai da tela** (navega, fecha a aba, faz logout), o canal deve ser encerrado. Não pode sobrar conexão ou listener pendurado no cliente nem no backend.
- Quando **ninguém** está com o painel aberto (em primeiro plano), o tempo real não deve manter nada ativo no backend. O custo de tempo real é zero (Q3).

**Stretch (só se o Architect incluir; ver *Escopo*):**

- Quando um login novo é **vinculado** a uma pessoa já existente, ou um login é desvinculado, a lista deve refletir o novo agrupamento sem recarregar.
- Quando outro admin ou delegador **altera papéis** de uma pessoa da lista, a linha deve refletir o último valor gravado no painel de todos os viewers abertos, sem aviso de conflito (Q6).
- Quando o **nome** de uma pessoa da lista é editado no catálogo, a linha deve mostrar o nome novo e a lista deve continuar ordenada por nome.
- Quando uma pessoa da lista é **mesclada** em outra (vira tombstone), ela deve sumir e a pessoa-alvo deve refletir os logins e papéis consolidados.

---

## Regras e restrições

- **Mesmo gate e mesmo recorte do `GET /api/v1/users`**: `roles.gestao` presente, pessoas com ≥1 login e `mergedInto` vazio. O tempo real não pode entregar a nenhum viewer um dado que o `GET` atual não entregaria a ele.
- **Autorização verificada na abertura e revalidada durante a vida do canal.** O prazo máximo entre perder o acesso e parar de receber dados é ~5s (Q2).
- **Nenhuma escrita nova.** A feature só lê. Não gera audit, porque o invariante "mutação + audit no mesmo batch" não se aplica. As mutações existentes (patchRoles, vínculo, merge, sync) **não** devem mudar de semântica para alimentar o tempo real.
- **`firestore.rules` inalterado** para `pessoas` e `users` (restrição (B)).
- **Nada de dados a mais no cliente.** O canal não pode, por exemplo, mandar o catálogo inteiro e filtrar no cliente.
- **Custo:** a Liz aceita (Q3) que uma instância do Cloud Run fique ativa e cobrada enquanto alguém está com o painel aberto em primeiro plano, sem teto específico. A exigência é custo zero de tempo real quando ninguém está olhando. O mecanismo também não pode multiplicar a leitura do Firestore de forma desproporcional por viewer conectado.
- **Escala de projeto:** ≤ 5 viewers simultâneos (Q9, chute inicial da Liz), dentro da audiência de ~5–50 usuários da AD-005. A Fase 2 não deve otimizar para mais que isso, mas também não deve quebrar de forma silenciosa se o número for excedido.
- **Nenhum resíduo em dev local.** O canal precisa funcionar contra os emuladores com `just all`. A regra das vars de emulator (AD-011) vale também para qualquer listener que o backend abrir.
- **Mensagens de erro e avisos em pt-BR.**
- **CORS**: o canal precisa funcionar das origens já permitidas (`FRONTEND_ORIGINS`) e dos preview channels (`CORS_PREVIEW_PREFIX`, AD-004), com o mesmo esquema de autenticação.

### Fatos de ambiente levantados (insumo para a Fase 2, não decisão)

Registrados aqui porque delimitam o espaço da escolha SSE × long-poll × outra coisa. A escolha em si é da Fase 2. Com latência de ~5s (Q2), polling longo pelo cliente como solução principal fica praticamente descartado.

| Fato | Onde | Implicação |
|---|---|---|
| O SPA chama o backend **direto no Cloud Run** (`VITE_API_BASE_URL`), sem rewrite do Firebase Hosting para o Cloud Run | `firebase.json` (só rewrite `**` → `/index.html`), `frontend/src/lib/api.ts:384` | O limite de ~60s do proxy do Hosting **não** se aplica. Quem manda é o Cloud Run. |
| `gcloud run deploy` **não** define `--timeout`, `--min-instances`, `--concurrency` nem `--no-cpu-throttling` | `.github/workflows/deploy.yaml:220-226` | Valem os defaults do Cloud Run: timeout de request de 300s, escala a zero, CPU alocada só durante request. Qualquer conexão longa leva corte periódico, e um listener em segundo plano só tem CPU enquanto há request aberto. *(Defaults do Cloud Run a reconfirmar na doc oficial na Fase 2.)* |
| O servidor Go usa `http.ListenAndServe` sem `WriteTimeout` | `backend/cmd/server/main.go:77` | Não há corte de resposta longa do lado do Go hoje. Pode mudar se a Fase 2 introduzir timeouts. |
| A autenticação do cliente é `Authorization: Bearer <idToken>` em toda chamada | `frontend/src/lib/api.ts:396` | O `EventSource` nativo do browser não envia header customizado. Se a escolha for SSE, a Fase 2 precisa resolver como o token chega (fetch com stream, token em query, ticket de curta duração etc.). |
| Na nuvem, cada conexão aberta segura uma instância cobrada enquanto durar | Modelo de cobrança do Cloud Run por request | Aceito pela Liz (Q3). A pausa em segundo plano (Q4) evita que um painel esquecido fique cobrando. |
| A lista junta **duas** coleções (`users` e `pessoas`) em memória | `backend/internal/admin/service.go:284-323` (`ListUsers`) | "Conta nova" nasce com escrita nas duas (sync cria `pessoas/{id}` e `users/{uid}` na mesma transação). A detecção pode observar qualquer uma. |
| `users/{uid}.lastLoginAt` é atualizado **a cada login** de qualquer pessoa e vai no payload, mas o painel **não** o renderiza | `service.go:219/236/265`; `AdminUserRow.svelte` só usa `roles` e nome | Não é "conta nova" nem mudança visível. Não deve gerar push para os painéis. |
| A coleção `pessoas` tem o **catálogo inteiro** (~375+ após a importação), a maioria sem login | `status.json` de `contato-whatsapp-pessoa`, passo 31c | Observar a coleção inteira custa leitura proporcional ao catálogo, não à lista exibida. |

---

## Edge cases

| Cenário | Comportamento esperado |
|----------|------------------------|
| Duas contas novas chegam em sequência rápida | As duas aparecem, ambas com realce. Nenhuma se perde por coalescência de atualizações. |
| Conta nova chega enquanto o viewer está com um filtro que a exclui (ex.: "Gestão") | Não aparece na vista filtrada. Aparece ao trocar para "Todos" ou "Aguardando", sem recarregar. |
| Conta nova chega com a aba em segundo plano | Aparece ao voltar à aba, via ressincronização. |
| Viewer está no meio de uma ação (seletor de papel aberto, painel de vínculo aberto) quando a lista se atualiza | A ação em curso não é perdida nem fechada à força. Detalhe de UX na Fase 2; o requisito é não destruir a interação. |
| Viewer altera um papel e em seguida chega uma atualização ou ressincronização | A linha fica no valor persistido, sem piscar nem voltar ao valor antigo. |
| Viewer perde `roles.gestao` com o painel aberto | Para de receber dados em no máximo ~5s. A tela redireciona pelo guard existente. |
| Login do viewer é desvinculado ou a pessoa dele é mesclada com o painel aberto | Mesma coisa: canal encerrado ou revalidado. Nenhum dado sai para um principal que já não resolve para `roles.gestao`. |
| Deploy ou reinício do backend com painéis abertos | Reconexão automática e ressincronização para o estado atual. Nenhum erro bloqueante na tela. |
| Timeout de infra corta a conexão periodicamente | Reconexão transparente. O aviso de indisponibilidade só aparece se a reconexão realmente falhar. |
| Painel aberto por horas (token expira) | O tempo real continua, desde que a sessão Firebase continue válida. |
| Várias abas do mesmo viewer com o painel aberto | Cada aba funciona. O custo fica dentro do previsto para ≤ 5 viewers. |
| Nenhum admin com o painel aberto (ou só em abas de segundo plano) | Nenhum canal nem listener ativo no backend; custo zero de tempo real. |
| Qualquer voluntário faz login recorrente (só `lastLoginAt` muda) | Nada é empurrado aos painéis; não é conta nova nem mudança visível. |
| Backend sem vars de emulator em dev | Mesma regra de hoje (AD-011): `just api` injeta. Nenhum listener pode apontar para prod por acidente. |
| Preview channel (`test-evinha--pr-N-…`) | O canal funciona igual (CORS preview). |
| *(stretch)* Pessoa-com-login é mesclada (tombstone) | Se o stretch entrar: some da lista e a pessoa-alvo mostra os dados consolidados. Se não entrar: aparece assim na próxima ressincronização. |

---

## Questões resolvidas

| Pergunta | Resposta |
|----------|----------|
| Rota (A) (rules + `onSnapshot` no cliente) ou (B) (backend empurra)? | **(B)**, decidido pela Liz antes da Fase 1. Motivo: não expor no cliente o PII do catálogo inteiro. |
| Quais telas usam o painel? | Só `/admin` (`frontend/src/routes/(app)/admin/+page.svelte`), com layouts desktop (tabela) e mobile (cards). |
| O tempo real muda quem vê o quê? | Não. Mesmo gate, recorte e campos do `GET /api/v1/users`. |
| Gera escrita ou audit? | Não. A feature é só leitura. |
| **Q1: Alcance** | **Obrigatório: contas novas.** Demais mudanças (papel, nome, vínculo, mesclagem) são **stretch**: entram só se não aumentarem a complexidade de forma relevante; o Architect decide pelo custo real. Palavras da Liz: *"A necessidade é de contas novas. Se a complexidade pra mostrar todas as alterações é parecida então beleza, mas não é super necessário."* |
| **Q2: Latência** | **≤ ~5s**, igual à tela de espera. Vale também como prazo máximo para cortar dados de quem perdeu acesso. |
| **Q3: Custo** | Aceito: instância do Cloud Run ativa enquanto alguém olha, custo zero de tempo real quando ninguém olha. **Sem teto específico.** |
| **Q4: Segundo plano** | Pausar quando a aba sai do primeiro plano; ressincronizar ao voltar. |
| **Q5: Sinal visual** | Realce breve e discreto na linha nova + aviso discreto e persistente se a conexão cair e não voltar. Sem som, snackbar ou popup. Sem contador "N aguardando". |
| **Q6: Edição concorrente** | Só mostrar o último valor gravado, sem aviso de "alterado por outra pessoa" (igual a hoje). |
| **Q7: Delegador** | Sim. O público é o mesmo do `GET /api/v1/users`: admin + delegador. |
| **Q8: Outras telas** | Log de auditoria e catálogo de Pessoas ficam fora desta feature. |
| **Q9: Escala** | ≤ 5 viewers simultâneos (chute inicial da Liz). |

---

## Checklist do Analyst

- [x] Objetivo amarrado a um papel/necessidade específica (`roles.gestao`; onboarding em tempo real dos dois lados)
- [x] Fronteiras de escopo explícitas: obrigatório (contas novas), stretch (demais mudanças, decisão do Architect pelo custo) e não-objetivos
- [x] Todas as ambiguidades resolvidas (Q1–Q9 respondidas em 2026-09-24)
- [x] Comportamento declarativo, não prescritivo (mecanismo fica para a Fase 2; fatos de ambiente registrados como insumo)
- [x] Edge cases identificados
- [x] Não-objetivos previnem scope creep
- [x] Decisão mobile vs desktop registrada (ambos; segundo plano pausa e ressincroniza)
