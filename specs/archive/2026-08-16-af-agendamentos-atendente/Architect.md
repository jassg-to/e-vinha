# Architect: af-agendamentos-atendente

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.
>
> **Reconciliado em 2026-08-16** (grounding pass da retomada — B-001). A spec foi
> congelada em 2026-07-19; o código andou por baixo dela em quatro features
> (P5/AD-041, P7, P8, P9). O log completo das divergências e do que mudou está
> em §Reconciliação 2026-08-16, ao final. Fases 1–3 permanecem válidas: o
> `Analyst.md` não foi tocado e nenhuma decisão de escopo mudou.

## Abordagem

**Estender o pacote `atendimento` existente** (types/service/handler — AD-001), sem pacote novo. As decisões estruturais:

1. **Filosofia por estado-resultante estendida (AD-038).** As regras novas seguem o mesmo padrão da capacidade de slot da #8a: validar o **registro resultante** dentro da transação, não "que campo mudou". Três regras resultantes novas: (a) `actualVolunteerPessoaId != ""` exige `status == realizado`; (b) `status != realizado` limpa `actualVolunteerPessoaId` automaticamente — a menos que o patch o tenha setado explicitamente não-nulo, o que é 400; (c) emergencial nunca tem `slot` (rejeição explícita por `isEmergency`, não por acidente do skip de quarta-feira).

2. **Trava avaliada dentro da transação, sobre o documento corrente (pré-patch).** `UpdateAgendamento` carrega o doc via `tx.Get` (já faz) e, **antes de aplicar o patch**, computa `locked`: `actualVolunteerPessoaId != "" && (isEmergency || now >= 00:00 Toronto de date+2)`. Se `locked && pr.PessoaID != actualVolunteerPessoaId` → `403` pt-BR. **O sujeito da comparação é a Pessoa do ator, não o uid** (AD-041): dois logins Firebase da mesma pessoa resolvem para o mesmo `pr.PessoaID` e compartilham a titularidade da trava — que é o comportamento certo, e é de graça. A fronteira vive numa função **pura** `isLockedAt(ag, now)` testável sem emulator; o service passa `time.Now()`.

3. **O voluntário é uma `Pessoa`, e o nome dele é join vivo — não snapshot.** Ao gravar `plannedVolunteerPessoaId`/`actualVolunteerPessoaId`, o service lê `pessoas/{id}` na mesma transação e valida `roles.atendimento == "atendente"` (AD-041: os papéis vivem na Pessoa, não em `users/{uid}`). O **nome não é persistido**: `plannedVolunteerName`/`actualVolunteerName` são preenchidos na resposta por join com `pessoas/{id}`, exatamente como `Name`/`Phone` do atendido desde a P7 (`pessoaIdentity`), com o mesmo placeholder `"(pessoa não encontrada)"` para tombstone.

   **Por que a decisão original caiu** (reconciliação 2026-08-16, aprovada pela dona): o plano congelado denormalizava os dois nomes como snapshot do `displayName` de `users/{uid}`, justificado por BR-AF-AGD-016 — voluntário com papel revogado precisa continuar exibível. Essa premissa era verdadeira **em `users/{uid}`**: revogar o acesso podia tirar o nome do alcance. Com AD-041 ela caiu — revogar `roles.atendimento` apaga uma chave do mapa `roles`, e o documento `pessoas/{id}` (com o `name`) sobrevive intacto. A BR-AF-AGD-016 segue satisfeita pelo join, e de graça o registro passa a herdar as correções de nome do catálogo — que é a razão de existir da P9. Manter o snapshot contrariaria o precedente da P7 no mesmo pacote e no mesmo documento.

4. **Campo derivado `locked` na resposta** (não persistido). O backend computa `locked` em cada `Agendamento` retornado (List/Create/Update). A UI usa `locked && actualVolunteerPessoaId !== $sessaoStore.pessoaId` para ocultar ações — **sem duplicar lógica de fuso/fronteira em TypeScript**. A API continua a autoridade; o campo derivado pode ficar obsoleto com a tela aberta (aceito — o 403 do backend cobre).

5. **Picker de atendentes via endpoint novo** `GET /atendimento/atendentes` — query `pessoas.Where("roles.atendimento","==","atendente")` (igualdade em subcampo de map: index automático, sem composite), ordenação por nome em Go. **A coleção é `pessoas`, não `users`** (AD-041) — mesmo idioma já em produção em `admin/vinculo_service.go:143`, que conta admins com `pessoas.Collection.Where("roles.gestao","==","admin")`. Permissão: qualquer `roles.atendimento` (mesma exposição de nomes que o app interno já tem).

6. **Frontend estende as telas existentes** (sem rota nova): form da gerência ganha checkbox "Emergencial" + selects de voluntário; Recepção ganha atalho de emergencial; `AgendamentoCard` exibe chip Emergencial + nomes de voluntário e oculta ações quando travado para o ator. Aviso pré-save quando emergencial aponta `actualVolunteerPessoaId` de terceiro — **confirmação inline** (`{#if confirmandoX}` dentro do form, mesmo padrão do cancelamento AGD-018 no `AgendamentoCard`; não existe componente `Dialog` reutilizável no projeto — R2-N1), re-implementada em cada form panel. Três amarras pós-`catalogo-pessoas` (AD-039, R1-B1/B2/W1):
   - **Todo form de criação usa `PessoaPicker`** (bind `name`/`phone`/`pessoaId`, com `required` + `requireVinculo`) — inclusive o mini-form emergencial da Recepção. O form da gerência já tem o picker; o checkbox Emergencial não o remove. **`pessoaId` é obrigatório desde a P7**, não mais opcional: o mini-form emergencial precisa do mesmo guard manual que os outros três forms de criação já têm (`if (pessoaId === "") → snackbar "Selecione ou crie uma pessoa para continuar."`), porque `requireVinculo` é só aviso visual. O backend rejeita com 400 `"pessoa é obrigatória"` de qualquer jeito, pré-I/O.
   - **Payload do form de edição:** `actualVolunteerPessoaId` só entra no PATCH quando o select está visível (status resultante `realizado`) **e** o valor difere do carregado; quando o status resultante sai de `realizado`, o campo é **omitido** do payload — o backend auto-limpa (regra 1b). Enviar o valor antigo explícito junto com status ≠ realizado seria 400. `plannedVolunteerPessoaId` no PATCH: `""` no select → `null` (limpar); senão o valor. **Confirmado no grounding pass:** o `submitEdit` real ainda monta `slot`/`date`/`status`/`notes` incondicionalmente — a amarra R1-B2 continua necessária, e é a única exceção ao padrão do form.
   - **"Ações ocultas quando travado" enumeradas:** `onSetStatus` (ações rápidas), `onRemarcar` (PATCHa o original), `onEditar` e `onCancelar` somem nas **duas** variants (gerencia/recepcao); `onConsultaSeguinte` (navegação pura) permanece. **A identidade do ator entra no Card por prop (`atorPessoaId: string`), não por import de store.** O `AgendamentoCard` é hoje um componente puramente prop-driven (`$props()` do Svelte 5, callbacks para tudo, zero import de store) e as duas páginas que o hospedam já alcançam `$sessaoStore`. Passar a prop preserva esse desenho e dissolve o R2-Wc — nenhum teste de componente do repo mocka store hoje, e assim continua não precisando.

7. **Gancho BR-AF-AGD-009 permanece inerte** — o comentário de divergência no topo do `Service` é atualizado (some a parte de voluntários, fica a do gancho para #10).

## Contrato de API

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| GET | `/api/v1/atendimento/atendentes` | — | `200` `[{pessoaId, nome}]` ordenado por nome | Bearer | `roles.atendimento` (qualquer) |
| POST | `/api/v1/atendimento/agendamentos` | + `emergency bool`, `plannedVolunteerPessoaId *string`, `actualVolunteerPessoaId *string` | `201` `Agendamento` | Bearer | `roles.atendimento` (qualquer) |
| PATCH | `/api/v1/atendimento/agendamentos/{id}` | + `plannedVolunteerPessoaId RawMessage`, `actualVolunteerPessoaId RawMessage` (AD-003: ausente=no-op, `null`=limpar) | `200` `Agendamento` | Bearer | `roles.atendimento` + regra de trava |

Resposta `Agendamento` ganha: `isEmergency bool`, `plannedVolunteerPessoaId string`, `actualVolunteerPessoaId string` (`""` = ausente), `plannedVolunteerName`/`actualVolunteerName string` (**join vivo, não persistido** — item 3), `locked bool` (derivado, não persistido).

Assinaturas: `CreateAgendamento`/`UpdateAgendamento`/`ListAtendentes` recebem `pessoas.Principal` (não `callerRoles map[string]string`) — a forma que o pacote já usa desde a P5/P7. O Router já aplica `pessoas.RequirePrincipal()`; a rota nova entra no mesmo `r.Group`.

**Regras do POST:**
- `emergency && walkin` → 400 (flags mutuamente exclusivas).
- `emergency`: data em qualquer dia (só formato validado), `slot` presente → 400, nasce `status=realizado`, sem checagem de capacidade.
- `actualVolunteerPessoaId` no POST só é aceito com `emergency=true` (regular nasce `agendado` ≠ `realizado`) → senão 400.
- `plannedVolunteerPessoaId` aceito em qualquer criação.
- `pessoaId` do **atendido** continua obrigatório em toda criação, emergencial inclusive (P7): 400 `"pessoa é obrigatória"` pré-I/O, e a validação de existência + `mergedInto` roda dentro da tx.
- Pessoa de voluntário referenciada sem `roles.atendimento=="atendente"` → 400 (validado via `tx.Get(pessoas/{id})` na mesma transação; inexistente ou tombstone → mesmo 400).

**Regras do PATCH (ordem de avaliação dentro da tx):**
1. Doc corrente carregado → **gate de trava** (`isLockedAt` sobre o doc pré-patch; `403 "atendimento travado — apenas <nome do voluntário> pode editá-lo"` se `pr.PessoaID` ≠ `actualVolunteerPessoaId`). O nome na mensagem vem do join da tx, não de campo persistido.
2. Patch aplicado ao estado em memória.
3. Regras resultantes: `isEmergency` imutável (não existe no payload); emergencial com `slot != ""` → 400; `actualVolunteerPessoaId != ""` com `status != realizado` → 400 **se setado explicitamente no patch**, senão auto-limpa; validação quarta/slot/capacidade da #8a inalterada (emergencial escapa por `slot==""` **e** por rejeição explícita).
4. Voluntários setados no patch: validação de papel via `tx.Get(pessoas/{id})`. **Todas as leituras da tx antes de qualquer escrita** — o client Go do Firestore exige, e esta tx já carrega o agendamento + a Pessoa do atendido; as Pessoas dos voluntários entram no mesmo bloco de leitura.
5. `tx.Set` + audit no mesmo tx (AD-002); mensagem de audit menciona voluntário efetivo quando setado/limpo.

**Auto-clear agora limpa um campo, não dois.** Com o nome saindo do documento (item 3), sair de `realizado` zera só `actualVolunteerPessoaId` — o `actualVolunteerName` da resposta segue o join e some sozinho. A antiga amarra "auto-clear limpa UID **e** nome juntos" (Risco 1) deixou de ter como divergir.

**Códigos:** 400 validação, 403 sem papel/travado, 404 id inexistente, 409 capacidade (inalterado da #8a).

## Modelo de dados Firestore

Sem coleção nova, sem index novo, sem mudança em `firestore.rules` (leitura segue `apiFetch`, Admin SDK only — AD-038).

Campos novos em `agendamentos/{id}` (todos com zero-value = ausente; docs da #8a sem os campos continuam válidos — `snapToAgendamento` já tolera campo ausente por type-assertion):

| Campo | Tipo | Semântica |
|---|---|---|
| `isEmergency` | bool | Imutável pós-criação. Emergencial: qualquer data, sem slot, nasce `realizado`, trava imediata quando há voluntário efetivo |
| `plannedVolunteerPessoaId` | string | `""` = sem preferência. Referencia `pessoas/{id}` com `roles.atendimento=="atendente"`. Sem efeito de trava (BR-AF-AGD-011) |
| `actualVolunteerPessoaId` | string | `""` = sem voluntário efetivo. Só existe com `status=realizado`; origem da trava (BR-AF-AGD-012/013) |

**Dois campos, não quatro.** `plannedVolunteerName`/`actualVolunteerName` **não são persistidos** — são join vivo com `pessoas/{id}` no momento da resposta (item 3), como `name`/`phone` do atendido desde a P7. `locked` também não é persistido — derivado a partir de `actualVolunteerPessoaId`, `isEmergency`, `date` e `time.Now()`.

Docs da #8a/P7 sem os campos novos continuam válidos: `snapToAgendamento` já tolera campo ausente por type-assertion.

Query nova em `pessoas`: `Where("roles.atendimento", "==", "atendente")` — igualdade em subcampo de map, coberta por index automático (mesmo padrão de `roles.gestao == "admin"` que `admin/vinculo_service.go` já roda contra a mesma coleção). **Não é query em `users`** — desde AD-041 `users/{uid}` é só ponteiro por `pessoaId` e não carrega `roles`.

## Smoke end-to-end (Playwright)

**Aplica?** Sim — a feature altera fluxos de browser existentes (forms da gerência e da Recepção) e adiciona interação multi-passo com dialog de aviso e trava visível.

- **Matriz de acesso por role:** sem rota nova — a matriz da #8a em `frontend/e2e/atendimento.test.ts` continua cobrindo `/atendimento`, `/atendimento/agendamentos` e `/atendimento/recepcao`. Nenhuma linha nova.

- **Happy-path crítico** (novo arquivo `frontend/e2e/af-atendente.test.ts`):
  1. Logada como **voluntária** (`atendimento@e2e.test`, `roles.atendimento == "voluntario"`), na Recepção: atalho "Emergencial" → preenche o nome **via `PessoaPicker`** (mesmo padrão do smoke reconciliado da #8a — o 1º input do form é o campo do picker) + seleciona voluntário efetivo = a atendente semeada → **aviso inline** de trava imediata aparece → confirma → registro aparece na lista com chip Emergencial + nome do voluntário, **sem ações de edição** (travado para a voluntária na hora).
  2. Logada como **atendente** (`atendente@e2e.test`), o mesmo registro **tem** ações de edição; edita uma observação com sucesso (prova que a dona da trava edita).
  3. Na gerência, o select de voluntário planejado lista a atendente semeada; criar regular com `plannedVolunteerPessoaId` → nome exibido no item (planned não trava: a voluntária ainda edita).
  - Idempotente: cleanup de `agendamentos` **e** `pessoas` via `Bearer owner` — mas `pessoas` usa o helper **preservador** dos fixture users (`clearPessoas`, `frontend/e2e/global-setup.ts`), nunca apagando a coleção inteira: desde AD-041 os papéis vivem em `pessoas/{id}`, e zerar a coleção derruba a sessão de todos os fixture users (o listener encadeado `userDoc → pessoaDoc` nunca resolve). Mesmo padrão de `membros`/`pessoas-merge`/`catalogo-pessoas`.

- **Terminologia:** "membro" não é papel de acesso desde o rename `papel-voluntario` (2026-07-19, mesmo dia do congelamento desta spec) — é o associado oficial da nonprofit, do módulo Membros. O ator do passo 1 é **voluntária de atendimento**.

- **Seed novo:** usuário `atendente@e2e.test` com `firestoreRoles: { atendimento: "atendente" }` em `frontend/e2e/users.ts` (o global-setup semeia em `pessoas/{pessoaId}.roles`, já genérico desde a P5 — sem mudança no setup). Exige valor novo `"atendente"` no union `Role` — `authFile(role)` chaveia o storage-state por role; reusar `"atendimento"` colidiria com a voluntária existente. `atendimento@e2e.test` já existe e é reusada. O valor `"atendente"` já é vocabulário vivo: `MANUAL_ADMIN` em `users.ts` o usa.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `frontend/e2e/af-atendente.test.ts` | Smoke e2e da mordida (escopo acima) |

Todo o resto é extensão de arquivo existente — coerente com brownfield sobre a #8a.

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/atendimento/types.go` | Campos novos em `Agendamento` + payloads; tipo `Atendente{PessoaID, Nome}` |
| `backend/internal/atendimento/service.go` | `isLockedAt`/`lockBoundary` (puras); validação de voluntário contra `pessoas/{id}` + join do nome; ramo emergencial no Create; gate de trava + regras resultantes no Update; `ListAtendentes`; comentário do gancho AGD-009 atualizado |
| `backend/internal/atendimento/handler.go` | Rota `GET /atendentes`; payloads novos passam direto (handler fino) |
| `backend/internal/atendimento/service_test.go` | Unit sem emulator: validações pré-I/O novas + fronteiras de `isLockedAt` |
| `backend/internal/atendimento/agendamento_integration_test.go` | Emulator: trava (imediata e 24h), auto-clear, validação de papel referenciado, `ListAtendentes` |
| `backend/internal/atendimento/handler_test.go` | Rotas/payloads novos (httptest) |
| `frontend/src/lib/types.ts` | Campos novos em `Agendamento`/payloads; `Atendente` |
| `frontend/src/lib/api.ts` | `listAtendentes()` |
| `frontend/src/lib/components/atendimento/AgendamentoCard.svelte` (+ `.test.ts`) | Prop nova `atorPessoaId`; chip Emergencial; nomes de voluntário; ações ocultas quando `locked && actualVolunteerPessoaId !== atorPessoaId` |
| `frontend/src/routes/(app)/atendimento/agendamentos/+page.svelte` | Checkbox Emergencial (esconde slot/regra de quarta); selects de voluntário (novo + edição); aviso inline; passa `atorPessoaId={$sessaoStore.pessoaId ?? ""}` ao Card |
| `frontend/src/routes/(app)/atendimento/recepcao/+page.svelte` | Atalho "Emergencial" (mini-form com `PessoaPicker` + guard manual de `pessoaId`) + mesmo aviso inline; passa `atorPessoaId` ao Card |
| `frontend/e2e/users.ts` | Seed `atendente@e2e.test` (`atendimento: "atendente"`) |
| `frontend/src/app.html` | Subset de Material Symbols é allow-list explícita (R2-Wa): glifo novo do chip/trava (ex.: `emergency`, `lock`) precisa de entrada; `warning` e `volunteer_activism` já estão no subset — preferir reusar |
| `specs/ROADMAP.md` + `specs/STATE.md` | #8b sai do ROADMAP; AD nova no fechamento (ritual de arquivamento) |

## Dependências entre passos

(numeração do tasks.md)

- Passos 2-5 (service/handler) dependem do Passo 1 (types).
- Passos 6-8 (tests backend) dependem dos passos que testam (6→2-4, 7→2-5, 8→5).
- Passo 9 (types/api TS) depende do contrato fechado (Passos 1-5 implementados).
- Passos 10-12 (UI) dependem do Passo 9.
- Passo 14 (seed) independe do frontend, mas o Passo 15 (e2e) depende de 10-12 **e** 14.
- Passo 16 (docs) por último.

## Paralelização

- Passos 6 (unit), 7 (integration) e 8 (handler test) são independentes entre si — arquivos distintos.
- Passos 10 (Card), 11 (gerência) e 12 (recepção) são arquivos distintos e podem ser paralelos **após** o 9; atenção: 11 e 12 importam o Card — mudanças de props do Card (10) precisam estar decididas antes.
- **File locks:** Passos 2, 3, 4 e 5 tocam todos `service.go` — estritamente sequenciais. Passo 5 também toca `handler.go`.

## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar — foco pedido pelo ROADMAP: **travamento e gancho AGD-009**.

1. **Ordem auto-clear × set explícito no PATCH.** Patch que seta `status="agendado"` E `actualVolunteerPessoaId="X"` simultaneamente → 400; patch que só seta status → auto-clear silencioso. Verificar que a regra "setado explicitamente no patch" está bem definida para os 3 estados do RawMessage (ausente/null/valor). *(A metade "auto-clear limpa UID e nome juntos" caiu na reconciliação: o nome não é mais persistido.)*
2. **Fronteira da trava com DST.** `lockBoundary` = meia-noite Toronto de `date+2` via `time.Date(..., loc)` — verificar comportamento nos dias de transição de horário de verão. Testes de fronteira em `isLockedAt` devem cobrir 23:59:59 e 00:00:00.
3. **Emergencial escapa da regra de quarta por `slot==""`** — o Update precisa da rejeição **explícita** de slot em emergencial; sem ela, setar slot num emergencial cairia nas validações de regular (quarta+capacidade) em vez de 400, comportamento acidental.
4. **Trava avaliada pré-patch**: o `actualVolunteer` pode editar `date` de registro travado — a trava da *próxima* edição recalcula sobre a nova `date`, e mover a data para o futuro reabre a janela de correção para todos. **Aceito no Round 1 do Critic (R1-N2):** coerente com BR-AF-AGD-014 — o dono pode até limpar o próprio campo e destravar; reabrir a janela é subconjunto desse poder.
5. **`walkin=true` + voluntários**: walk-in nasce `status=walk-in` ≠ realizado → `actualVolunteerPessoaId` no POST já é rejeitado (regra "só com emergency"). `plannedVolunteerPessoaId` em walk-in é permitido — faz sentido operacional? (Aceito: preferência de continuidade vale para qualquer atendimento.)
6. **Gancho AGD-009 continua inerte** — nenhuma parte do Update pode bloquear `realizado`→outro; só o auto-clear acontece. Comentário de divergência obrigatório.
7. **Exposição de nomes**: `GET /atendentes` retorna o `name` da Pessoa de todos os atendentes para qualquer voluntária AF — consistente com o app interno; sem dado sensível além do nome.
7b. **Exposição de papéis × AD-043.** A P9 decidiu que `PessoaDetail.Roles` é `json:"-"` porque "expor papéis diria a qualquer voluntária quem é admin". `GET /atendimento/atendentes` é uma listagem **derivada de papel**, o que roça essa decisão. Aceito e considerado consistente: expõe só quem é atendente do próprio módulo de quem pergunta (gate `roles.atendimento`), não o mapa de papéis de ninguém, e é a informação sem a qual o picker não existe. Não reabrir na Fase 3 — decidido no grounding pass.
8. **Payload POST usa `emergency`** (espelha `walkin` existente) mas o doc/response usa `isEmergency` — assimetria deliberada para consistência com o payload irmão; conferir se não confunde o frontend.
9. **`locked` derivado pode ficar obsoleto** com a tela aberta (fronteira cruza enquanto o card está renderizado) — mitigado pelo 403 do backend com mensagem clara; UI deve exibir a mensagem de erro da API no toast/snackbar existente.
10. **Trava por Pessoa, não por login.** `pr.PessoaID` é o sujeito (AD-041): se a mesma pessoa tiver dois logins Firebase vinculados, os dois destravam o registro. Correto por construção — a titularidade é da pessoa, não do dispositivo. Vale um teste de integração explícito só para fixar a intenção.

## Reconciliação 2026-08-16 (grounding pass da retomada — B-001)

Spec congelada em 2026-07-19; retomada em 2026-08-16 com o catálogo de Pessoas maduro. Entre as duas datas fecharam **P5/AD-041, P7, P8 e P9**. As dez divergências encontradas e o que mudou:

| # | Divergência | O que a spec dizia | O que o código diz | Resolução |
|---|---|---|---|---|
| 1 | **Sujeito de autorização** (AD-041, P5) | Voluntário é `users/{uid}`; papéis em `users/{uid}.roles`; nome é `displayName` | `users/{uid}` é ponteiro por `pessoaId` e **não carrega `roles`**; papéis vivem em `pessoas/{id}.roles`; precedente de query em `admin/vinculo_service.go:143` | Todo o modelo de voluntário reancorado em `pessoas/{id}`. Campos renomeados para `plannedVolunteerPessoaId`/`actualVolunteerPessoaId` (decisão da dona, 2026-08-16) |
| 2 | **Nome do voluntário** | Denormalizado: snapshot do `displayName` na escrita, 2 campos persistidos | P7 tirou `name`/`phone` do documento e os fez join vivo (`pessoaIdentity`) | Join vivo, snapshot dropado (decisão da dona). Justificativa da queda no §Abordagem item 3. Documento persiste 2 campos, não 4 |
| 3 | **Contrato de criação** (P7) | `pessoaId` opcional, "segue no payload como hoje" | `PessoaID string` **obrigatório**; 400 `"pessoa é obrigatória"` pré-I/O; existência + `mergedInto` validados na tx | Regra explicitada no §Contrato; mini-form emergencial da Recepção ganha o guard manual de `pessoaId` |
| 4 | **Assinaturas do service** | `callerRoles map[string]string` | `pessoas.Principal{UID, PessoaID, Nome, Roles}`; Router usa `pessoas.RequirePrincipal()`; `createdBy = pr.PessoaID` | Assinaturas e gate de trava passam a usar `pr.PessoaID` |
| 5 | **Identidade do ator no frontend** | `authStore` (`lib/stores/auth.ts`), uid do Firebase | `sessaoStore` é a derivada canônica (`{uid, pessoaId, nome, roles, estado}`); `authStore` só sobrevive nos dois `+layout` de topo | Páginas leem `$sessaoStore.pessoaId` e **passam ao Card por prop** — o Card é prop-driven e assim continua. Dissolve o R2-Wc |
| 6 | **Helper de seed no teste de integração** | R2-N2: "os testes não semeiam `users/{uid}` — criar helper de seed de usuário" | `seedPessoa(t, client, name, phone)` **já existe** (`agendamento_integration_test.go:74`); todos os testes já usam `pessoas.Principal` | R2-N2 reescrito: estender `seedPessoa` com `roles`, não criar seed de `users` |
| 7 | **Cleanup do e2e** | "cleanup das coleções `agendamentos` e `pessoas`" | `clearPessoas` **preserva** os fixture users de propósito — zerar `pessoas` derruba a sessão de todos (papéis moraram para lá) | Passo 15 passa a exigir o helper preservador |
| 8 | **Terminologia "membro"** | Ator do e2e chamado de "membro" | Rename `papel-voluntario` (2026-07-19): `"membro"` é o associado da nonprofit, não papel de acesso; o fixture é `atendimento: "voluntario"` | Trocado para "voluntária" em toda a spec |
| 9 | **Superfícies de doc com a regra antiga** | Passo 16b enumerava ~8 ocorrências | ~20 ocorrências vivas; e BR-AGD-006/011/012 ainda dizem "usuário com `roles.atendimento`"; `design.md` ainda diz `createdByUid` | Passo 16b reescrito com a enumeração real + o rename dos campos + "usuário"→"Pessoa" |
| 10 | **Gancho AGD-009** | Comentário de divergência a reescrever | **Intacto e correto** em `service.go:29-32`; nenhuma parte do Update bloqueia `realizado`→outro | Não apodreceu. Passo 4 mantém a reescrita do comentário |

**Não mudou:** o `Analyst.md` (escopo, non-goals, BRs), a filosofia por estado-resultante (AD-038), a fronteira de trava (00:00 Toronto de `date+2`), o ramo emergencial, a decisão de confirmação inline em vez de `Dialog`, o subset de ícones (`warning` e `volunteer_activism` seguem no `app.html`), e as amarras R1-B1/R1-B2/R1-W1..W4/R2-Wa..Wd — todas revalidadas contra o código, e a R1-B2 confirmada ainda necessária (o `submitEdit` real segue mandando todos os campos incondicionalmente).

**`Delta.md` não foi editado** (artefato de Fase 1, preservado como registro histórico). Ele ainda usa `plannedVolunteerUid`/`actualVolunteerUid` e fala em "usuários com `roles.atendimento`" — este `Architect.md` é a fonte da verdade onde os dois divergem.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente
- [x] Contrato de API definido antes de qualquer código
- [x] Mudança de Firestore identificada (campos novos; sem coleção/index/rules)
- [x] Auth + checagem de role antes de I/O incluídas no plano (`requireAtendimento` + gate de trava na tx)
- [x] Mutação com audit usa batch/transaction (não duas escritas independentes)
- [x] CORS considerado — sem mudança de origin
- [x] Plano de teste cobre service (sem emulator), handler (httptest), integration (emulator)
- [x] Smoke e2e decidido explicitamente (aplica; escopo fixado acima)
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Oportunidades de paralelização e file locks declarados
- [x] Frontend: sem rota/guard novo; store `user` já expõe uid; sem mudança de logout
- [x] pt-BR em mensagens de erro retornadas
