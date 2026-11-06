# Critic Review: catalogo-pessoas-almoco (P2)

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Este review passou por dois rounds. Round 1 = self-critique (sdd-critico).
> Round 2 = fresh-eyes adversarial por agente independente (contexto zero).

## Round 2 (fresh-eyes) — findings

Um segundo passe adversarial com janela de contexto limpa encontrou **4 blockers e 4 warnings**
adicionais que o Round 1 não viu. Todos aplicados (ou pinados como semântica documentada, no caso
do W5). Nenhum exigiu redesign — são erros de verificação/semântica, corrigidos no spec.

### Round 2 Blockers (aplicados)

| ID | Finding | Onde corrigido |
|----|---------|----------------|
| R2-B1 | O 409 do D6 fica **sombreado** pelas checagens de nome/contato que rodam antes no mesmo loop (`reserva_service.go:796-810`): o picker preenche nome/contato do snapshot da Pessoa, então reselecionar a mesma Pessoa dispara o 409 de nome duplicado com a mensagem errada — D6 quase-inalcançável, e o teste (d) passaria pelo motivo errado | tasks.md Step 3 (checagem de `pessoaId` ANTES de nome/contato) + Step 6(d) (fixture com nome E contato diferentes); Architect.md D6 refinos |
| R2-B2 | Step 13 dava ao caixa override de **qualquer** 409 (capacidade, estoque, duplicados) — poder de overbooking não aprovado pela dona; o Analyst/D6 só aprovou o warning de `pessoaId` duplicado | tasks.md Step 13 (override gateado na mensagem do D6; demais 409 mantêm snackbar; nota de 1 linha se a dona quiser paridade com a tela nova); Architect.md D6 refinos |
| R2-B3 | Padrão D5 de atribuição pós-hoc **não type-checka** nas páginas-alvo: `dividir` usa `satisfies` (tipo literal, sem campo extra) e `novo`/`caixa` passam o literal inline no argumento — o precedente da `recepcao` só funciona porque anota `const payload: CreateAgendamentoPayload` | tasks.md Steps 11/12/14 (spread condicional dentro do literal) |
| R2-B4 | Segundo literal completo de `Reserva` não listado: `components/reservaCard.test.ts` `makeReserva` (linhas ~5-24) quebra `npm run check` no Step 9, igual ao `split.test.ts` | tasks.md Step 9; Architect.md Tests |

### Round 2 Warnings (aplicados)

| ID | Finding | Onde corrigido |
|----|---------|----------------|
| R2-W5 | `SplitReserva` regrava o lado esquerdo sem fallback para `orig.PessoaID` — payload ausente/`""` zera o vínculo da original. **Resolução: não é bug, é o desenho** — payload autoritativo é o caminho de desvínculo-ao-editar do picker; fallback server-side quebraria esse comportamento. Semântica pinada em vez de "consertada" | Architect.md D7 (parágrafo split); tasks.md Step 7(e) (teste pina a semântica) |
| R2-W6 | Validação do Step 14b era falso-positivo (`grep "almoco"` já casa 6× em BR-ACL-005/006) e `controle-de-acesso.md` tem **zero** menção ao catálogo — não há seção-âncora para emendar | tasks.md Step 14b (criar subseção nova + greps corrigidos) |
| R2-W7 | Docs além dos dois planejados: (a) BR-ALM-RSV-001 enumera a composição da Reserva — `pessoaId` pertence lá; (b) `journeys-reservador-feijoada.yaml` (~63-65, ~417) e `journeys-caixa-feijoada.yaml` (J11, ~255-258) descrevem os forms que o picker/D3 mudam (precedente AD-039 retargetou o yaml do AF) | tasks.md Step 14b; Architect.md Docs |
| R2-W8 | `reservas.md` tem **BR-ALM-RSV-026 duplicada** (linhas ~144 e ~156) — "numeração seguinte" era ambígua e arriscava terceira colisão | tasks.md Step 14b (usar próximo número livre + anotar colisão) |

### Round 2 Notes aplicadas (baratas)

- R2-N1 — testes de integração do almoco só limpam `eventos`/`audit`/`users`; seeds de Pessoa
  precisam de `clearCollection(t, client, "pessoas")` (Steps 6/7). Cross-package race já coberto
  por `go test -p 1` (justfile).
- R2-N2 — caso walk-in com force vive em `reserva_walkin_integration_test.go` (Step 6).
- R2-N4 — picker do walk-in usa `phoneLabel="Contato (telefone, opcional)"` para preservar a
  affordance de opcional (BR-ALM-RSV-002) — Step 12.

### Round 2 Notes reconhecidas, não aplicadas

- Step 7(d) testa a ausência de uma checagem que `SplitReserva` nunca teve — vácuo mas inócuo;
  mantido porque documenta a invariante D6-não-vale-na-divisão.

### Round 2 Residual risks (não verificáveis offline)

- Nenhum teste foi executado (emulator não rodou) — interações runtime (fixtures/emulator) só
  aparecem na Fase 4; Step 6/7 já preparam o terreno (clear + seed).
- Decisão de produto pendente de confirmação tácita: override do walk-in gateado só no D6
  (conservador). Se a dona preferir o override genérico (paridade com a tela "nova reserva"),
  relaxar a condição no Step 13 — 1 linha.

### Verificações do Round 2 que confirmaram o spec

`almoco.Service.fs` existe; `pessoas.Collection` exportada; props de `OverrideConfirm` são
exatamente `motivo/disabled/onconfirm/oncancel`; `err.status` populado por `apiFetch`; todos os
símbolos do caixa citados existem; fixture `almocoRoles()` existe; user e2e `almoco` passa no gate
ampliado; `/pessoas` monta o próprio `InjectCallerRoles` (sem conflito de middleware); sem mudança
de `firestore.rules`/indexes; ordem leitura-antes-de-escrita confere nas duas transações;
`caixa-tabela.test.ts:288` é o único e2e no input inline do walk-in.

---

## Round 1 (self-critique) — findings

### Resumo

Plano de alta qualidade: fatia estritamente aditiva, espelha o padrão provado da P1
(`CreateAgendamento` + `PessoaPicker`), com decisões da dona já registradas (D3 Opção B, D6).
Todas as referências de símbolo/arquivo citadas foram verificadas contra o código real e
conferem (gate `requireCatalogo` com comentário antecipando a P2; picker com props bindable e
desvínculo-ao-editar; loop de duplicidade `!p.Force` em `CreateReserva`; `SplitReserva` lê
`rSnap` antes de escrever; precedente D5 em `recepcao/+page.svelte`; STATE.md AD-039 confirma
a ampliação do gate como planejada — zero contradição com ADs). Dois blockers reais: um wipe
silencioso de `pessoaId` via PATCH que nenhum arquivo do spec cobria, e a suíte e2e existente
que quebra com a reestruturação do walk-in (D3) sem passo de reconciliação.

### Findings

#### Correção
- 🔴 **B1 — `UpdateReserva` apagaria `pessoaId` em todo PATCH.** `UpdateReserva`
  (`reserva_service.go:~1105`) **reconstrói** a `Reserva` do payload (full-array replace) sem
  preservar campos fora dele. Com `reservaData` persistindo `pessoaId` (Step 2), qualquer edição
  simples gravaria `pessoaId: ""` — violando "imutável via PATCH" do Analyst silenciosamente.
  Os outros services que regravam o doc (`RegisterPayment`/`Revoke`/`Edit`/`SetCheckin`/
  `UnsetCheckin`) fazem round-trip via `snapToReserva` e preservam de graça; só o `UpdateReserva`
  reconstrói. **Onde corrigido:** Architect.md D7 (nova decisão) + Files to Modify; tasks.md
  Step 3 (montagem preserva `old.PessoaID`) + Step 6 caso (e) (teste de preservação).
- 🟢 Refs de linha aproximadas no Delta (atendimento 264-275 ≈ real 267-275; split ~324/~384 ≈
  real 318/378; seed 352-362 ≈ real ~345-360) — inócuo, coder acha pelos símbolos. Seed
  corrigido para `~345-360` no Step 6.

#### Encaixe arquitetural
- ✓ Import `pessoas` → `almoco` é uma-via (verificado: `pessoas` não importa `almoco`;
  `pessoas.Collection` exportada exatamente para isso — `pessoas/types.go:11`). Padrão
  handler/service/types intacto; permissão (`requireAlmoco`) antes de qualquer I/O já é o
  primeiro statement de `CreateReserva`/`SplitReserva`.

#### Integridade de dados
- ✓ Validação de existência entra na seção LEITURAS de transações já existentes (R3 do
  Architect confere com o código: `CreateReserva` lê evento+reservas+produtos antes de escrever;
  `SplitReserva` lê `rSnap` na linha 127 antes dos `tx.Set`/`tx.Create` das linhas 407-421).
  Audit permanece na mesma tx (AD-002) — `pessoaId` é só mais um campo de `reservaData`.
- ✓ Sem mudança de `firestore.rules`/indexes: campo novo em subcoleção já lida pelo listener
  (AD-030); nenhuma query nova por `pessoaId`.

#### Segurança
- ✓ Gate `requireCatalogo` (`pessoas/service.go:36-44`) hoje aceita `atendimento`/`membros`;
  comentário do código antecipa exatamente esta ampliação. `actorUID` continua vindo do
  middleware; body validado antes do service.

#### Testes
- 🔴 **B2 — Suíte e2e existente quebra e o spec não tinha passo de reconciliação.**
  `e2e/caixa-tabela.test.ts:288` usa `getByPlaceholder("+ Novo pedido (nome)")` — esse input
  inline é **removido** pelo Step 12 (D3 Opção B). `e2e/reservas.test.ts` preenche
  `input[type="text"].first()` no form de nova reserva — vira o campo do picker (mesmo caso do
  smoke #8a reconciliado na P1, AD-039). Zero passo e2e em tasks.md, violando a regra do critic
  ("mutação via UI exige e2e de submit real"; incidente almoco-evento 2026-05-30).
  **Onde corrigido:** tasks.md Step 16 (reconciliação das 5 suítes afetadas + smoke novo de
  criação com vínculo); Architect.md Files to Modify + Dependencies.
- 🟡 **W1 — Cascata de type-check do Step 9.** `Reserva.pessoaId: string` obrigatório quebra
  literais TS completos: `split.test.ts` `makeReserva` (linha ~284) e o `RawReserva =
  Omit<Reserva,"aPagar">` de `realtime/reservas.ts` (só fecha no Step 10). **Onde corrigido:**
  tasks.md Step 9 (fixture no mesmo passo + nota de validação 9+10 juntos); Architect.md Tests.
- ✓ Steps 6-8 cobrem ramos de erro (400/409/force), não só caminho feliz; Step 8 é unit sem
  emulator (padrão `service_test.go` existente confere).

#### Tooling e env
- ✓ Nenhuma env var nova; emulator vars cobertas por `just api`/`just all` (AD-011).

#### Paralelização
- ✓ File locks declarados conferem (2/3 mesmo arquivo sequencial; 12/13 idem; 5 independente).
  Step 16 ganhou dependência explícita de 11-14.

#### Completude
- 🟡 **W2 — Docs canônicos sem passo de atualização.** D6 cria regra de negócio nova (409
  dispensável por `pessoaId` duplicado) e o gate do catálogo muda de escopo — mas
  `docs/business-rules/almoco-fraterno/reservas.md` e `docs/business-rules/controle-de-acesso.md`
  não tinham passo. **Onde corrigido:** tasks.md Step 14b; Architect.md seção Docs.
- 🟡 **W3 — `OverrideConfirm` não importado no caixa.** Step 13 renderiza o componente mas
  `caixa/+page.svelte` hoje não o importa. **Onde corrigido:** tasks.md Step 13 (import explícito).
- ✓ Todos os comportamentos do Analyst têm passo correspondente; Delta MODIFIED coberto
  (com B1 acrescentando o `UpdateReserva` que faltava).

#### Deploy / CI
- ✓ Nenhum secret/variable novo; sem mudança de rules → sem deploy manual prévio.

#### Escopo
- ✓ Sem scope creep: D6 é refino aprovado pela dona (2026-07-24) do "sem checagem de
  unicidade" do Analyst; nada além do Analyst.
- 🟢 Atalho Enter→Adicionar do input inline do walk-in some junto com o input (D3) — custo já
  aceito pela dona na Opção B; sem ação.
- 🟢 `required` do picker só se aplica ao campo nome (o telefone do picker não propaga
  `required`) — comportamento idêntico ao atual (contato opcional); sem ação.

### Veredito

- [x] **Aprovado (após correções aplicadas nesta sessão)** — 2 blockers (B1, B2) e 3 warnings
  (W1, W2, W3) corrigidos diretamente em Architect.md + tasks.md; prosseguir para Round 2
  (fresh-eyes).

### Mudanças aplicadas

1. **B1** → Architect.md D7 + Files to Modify (`reserva_service.go`); tasks.md Step 3 + Step 6(e).
2. **B2** → tasks.md Step 16 (e2e); Architect.md Tests/Dependencies.
3. **W1** → tasks.md Step 9 (fixtures + validação 9+10); Architect.md Tests (`split.test.ts`).
4. **W2** → tasks.md Step 14b (docs); Architect.md seção Docs.
5. **W3** → tasks.md Step 13 (import `OverrideConfirm`).
