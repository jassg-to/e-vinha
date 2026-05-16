# specs/ROADMAP.md — O que falta construir (futuro)

> **Este arquivo lista só o trabalho restante.** Cada mordida está pré-escopada para virar input de `sdd-analyst`.
> O que **já foi entregue não vive aqui** — quando uma mordida fecha, ela sai deste arquivo e vira histórico em
> [specs/STATE.md](STATE.md) (passado: decisões AD/B/L + mapa de mordidas concluídas + Quick Tasks). Os dois
> arquivos são complementares: **ROADMAP = futuro, STATE = passado.** Antes de pegar uma mordida, conferir no STATE as
> decisões já tomadas que a afetam.

- Fonte da verdade do escopo: `docs/business-rules/`. Decisões já tomadas: `specs/STATE.md`.
- Ordem = dependências técnicas. Tamanho = Auto-Sizing do `CLAUDE.md` (sobe quando em dúvida).
- Ao iniciar uma mordida: copiar o bloco para o prompt do `sdd-analyst`, conferir os BRs citados, deixar o analyst refinar fronteiras.

---

## Visão geral — restante

| # | Mordida | Módulo | Tamanho | Depende de | BRs |
|---|---|---|---|---|---|
| **8** | af-agendamentos-base | Atendimento | **Complex** | — (ativa o stub) | AGD-001..020 |
| **9** | af-passes-prescricoes | Atendimento | **Complex** | #8 | PSS-001..019 |
| **10** | af-servicos-mensais | Atendimento | **Complex** | #8 (+ fecha AGD-009/012) | SVC-001..016 |
| **11** | af-contatos-lookup | Atendimento | **Small/Medium** | #8, #9 | AGD-021 |

**Sequência sugerida:** o Almoço de operação está **fechado por completo** (histórico no STATE), incluindo `reservas-fechamento` (ex-G1) e `almoco-bugs` (ex-G2, os 7 bugs residuais), ambas arquivadas em 2026-06-16. O próximo grande bloco é **Atendimento (#8→#11)** — ordem por dependência, não negociável onde marcada.

---

## ATENDIMENTO FRATERNO

> O módulo é hoje só o stub `backend/internal/atendimento/handler.go` (501) + páginas vazias. A primeira mordida ativa o router e estabelece o pacote `handler/service/types` (AD-001).

### 8. af-agendamentos-base — `Complex`
**Depende de:** — · **BRs:** AGD-001..020
**Fundação do módulo.** Substitui o stub.
- Entidade `Agendamento`; sessões quarta 18:00–20:00, 4 slots fixos `18:10/18:35/19:00/19:30`, máx 2 por `(date, slot)` (AGD-001..003), revalidado na edição (AGD-019).
- Walk-ins sem slot, qualquer dia, até 15 dias no passado (AGD-004).
- Emergenciais: qualquer data, sem slot, criados `realizado`; `actualVolunteerUid` opcional com travamento imediato (AGD-005/006).
- Status `agendado|confirmado|walk-in|realizado|cancelado|remarcado|no-show`; transições livres exceto AGD-009 (bloqueio `realizado`→outro se houver inscrição vinculada — **só ativável após #10**; nesta mordida deixar o gancho e documentar a divergência temporária). Atalho de remarcação pré-preenchida (AGD-010).
- `plannedVolunteerUid` (preferência, sem trava) e `actualVolunteerUid` (atendente; trava 24h pós-`date`) — AGD-011..016. Validar papel `roles.atendimento = "atendente"`.
- Edição/cancelamento (AGD-017/018, confirmação).
- `phone` string livre; heurística de país/link WhatsApp/Instagram **na UI** (AGD-020).
- **Complex** por travamento temporal 24h + matriz de status + papel atendente. Critic foca no travamento e no gancho AGD-009.

### 9. af-passes-prescricoes — `Complex`
**Depende de:** #8 · **BRs:** PSS-001..019
- `PrescricaoPasse` e `PasseSessao`; criação de prescrição só de agendamento `realizado` + `actualVolunteer`, só pelo próprio (PSS-004/005); `totalPrescrito ≥ 1` (PSS-006); nova prescrição conclui a anterior ativa na mesma tx (PSS-007 — nunca duas ativas).
- Progressão: `passesRecebidos` só sobe via `PasseSessao` vinculada (PSS-008); conclui automático ao atingir total, mesma tx (PSS-009/012).
- `PasseSessao` avulso (`prescricaoId=null`), qualquer membro AF, até 15 dias no passado (PSS-010/011); vinculado dispara tx de incremento + `ultimoPasseEm` + conclusão (PSS-012); botão "Recebeu passe" em item Agendamento cria com `appointmentId` e vincula prescrição ativa se existir (PSS-019).
- Exclusão de `PasseSessao` reverte tx: decrementa, recalcula `ultimoPasseEm` para o anterior, reverte `concluida`→`ativo` se aplicável (PSS-013/014).
- Conversão avulso→prescrição com confirmação explícita (PSS-015..017).
- Cancelamento de prescrição ativa (PSS-018).
- **Lista de check-in da sessão** combinando 3 fontes para data D (PSS-001), ações globais "Nova pessoa para passe" / "Walk-in AF" (PSS-002), janela de 28 dias oculta sem mudar status (PSS-003).
- **Complex** pelas transações de progressão/reversão e pela lista de check-in de 3 fontes.

### 10. af-servicos-mensais — `Complex`
**Depende de:** #8 · **fecha:** AGD-009/012 · **BRs:** SVC-001..016
- `ServicoMensal` (Irradiação/AED) com `vagasRestantes` denormalizado em transação (SVC-001).
- Irradiação soft cap (aceita negativo, indicador `[+]`) × AED hard cap (rejeita em 0, "LOTADO") — SVC-002/003.
- Criação manual só atendente; `(tipo, periodo)` único (SVC-015/016).
- **Auto-criação de meses** na primeira inscrição de período inexistente, mesma tx (SVC-005); capacidade copiada do mês real mais recente ou default Irradiação=3/AED=2 (SVC-006); janela ≥3 meses + mês virtual extra (SVC-007); meses virtuais e reais idênticos no picker (SVC-008/011).
- Inscrições só de agendamento `realizado`+`actualVolunteer`, só pelo próprio, nome/telefone pré-preenchidos, `appointmentId` opcional (SVC-009/010).
- Cancelamento e ajuste de capacidade só atendente, restaura/ajusta `vagasRestantes`; reduzir abaixo de inscritos é rejeitado (SVC-004/013/014).
- **Fecha o gancho AGD-009/012:** ativar o bloqueio de mudança de status `realizado`→outro quando houver `InscricaoServicoMensal` vinculada.

### 11. af-contatos-lookup — `Small/Medium`
**Depende de:** #8, #9 · **BRs:** AGD-021
- `GET /contatos/lookup?q=` agregando pares `(nome, telefone)` de `Agendamento` e `PasseSessao` (AGD-021). Sem entidade `Pessoa` dedicada nesta fase.
- Autocomplete nos campos de nome/telefone. Pequeno se feito só sobre `Agendamento`; **fazer depois da #9** para já agregar `PasseSessao` numa só passada.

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

### Mise em CI/CD — `Small/Medium` — **adiável: drift hoje contido por bump manual**
**Depende de:** — (sem precondição dura; doable a qualquer momento) · **BRs:** —
Hoje o CI **duplica** as versões de runtime (`go-version`/`node-version` hardcoded em [deploy.yaml](../.github/workflows/deploy.yaml) e [preview.yaml](../.github/workflows/preview.yaml)) que já vivem em [mise.toml](../mise.toml). Esse drift acabou de custar um build-breaker (go 1.25 vs go.mod 1.26, corrigido em 2026-06-14). Trocar `setup-go`/`setup-node` por `jdx/mise-action@v2` faria do `mise.toml` a **fonte única**, eliminando o drift.
- **Trade-off do cache:** runner GitHub-hosted é efêmero — sem cache, o mise-action rebaixaria Go/Node/firebase-tools a cada run (mais lento que o `cache: 'npm'` nativo do `setup-node`). O mise-action suporta cache via `actions/cache`, mas exige configurar explicitamente. É isso que precisa ser pesado antes de migrar.
- **Por que adiável:** o bump manual das 2 versões é barato e o gate local (pre-commit/pre-push) + PR checks já pegam a maioria dos problemas. Migrar é higiene, não desbloqueio.

---

## Notas de sequenciamento e riscos

- **Dependência circular aparente AGD↔SVC:** resolvida deixando o gancho AGD-009/012 inerte na #8 e ativando-o na #10. Documentar a divergência temporária em comentário (convenção de spec divergence do CLAUDE.md).
- **Modelo de item de prato** já é `(type, categoria, quantidade)` com `float64` (AD-027). Toda mordida nova que toca itens ou capacidade assume esse modelo.
- Cada mordida de browser exige smoke e2e de mutação (AD-023, L-001).
