# Architect: Atendimento Fraterno — Recepção base (agendamentos)

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Substituir o stub `backend/internal/atendimento/handler.go` por um pacote completo no padrão handler/service/types (AD-001), espelhando o módulo `almoco`. Uma única entidade nesta fatia: `Agendamento`, persistida na coleção top-level `agendamentos`.

**Decisões estruturais:**

- **Pacote `atendimento` com `types.go` + `service.go` + `handler.go`** (+ `*_test.go` e `*_integration_test.go`). `Router()` deixa de ser função de pacote e passa a ser método de `*Handler`, montado em `main.go` via `atendimento.NewService` / `NewHandler` — exatamente como `almoco`.
- **Modelo para o PATCH com `json.RawMessage`:** `almoco` **não** usa `json.RawMessage` (só `*string`/`*int`). O padrão ausente-vs-`null`-vs-valor vive em **`admin/service.go:parseRoleValue`** (`present, value *string, err = parseRoleValue(raw)`; `string(raw)=="null"` ⇒ limpar). Espelhar `admin` para `phone`/`notes`/`slot`, não procurar o padrão em `almoco` (W1). A estrutura handler/service/types em si segue `almoco`.
- **Permissão por presença de `roles.atendimento`** (qualquer valor: `membro` ou `atendente`). Helper `requireAtendimento(callerRoles)` retorna 403 antes de qualquer I/O (backend-go §5). Reusar o padrão `InjectCallerRoles` + `CallerRoles` do `almoco` (cópia local no pacote `atendimento`, sem extrair para shared — consistente com a duplicação aceita entre `admin` e `almoco`).
- **Leitura no SPA via API (`apiFetch`), NÃO `onSnapshot`.** A recepção opera em um único computador fixo na porta (persona desktop, journey J01/J14) — sincronização realtime entre dispositivos não agrega nesta fatia, e as próprias mutações fazem refetch da lista do dia. Consequência direta: **sem mudança em `firestore.rules`** (o SPA não lê `agendamentos` direto) e **sem index composto** (ver Modelo de dados). Se a lista unificada de #9 exigir realtime multi-dispositivo, a regra + listener entram lá. Registrado como risco para o Critic.
- **Validação de capacidade e quarta-feira no `service.go`**, nunca no handler. Fuso `America/Toronto` para "hoje" e para o dia-da-semana, reusando o padrão `todayToronto()` do `almoco` (incl. import `_ "time/tzdata"`).
- **Toda mutação em `RunTransaction`** (create e update) — capacidade de slot exige ler-decidir-escrever atômico, e o audit vai no mesmo `tx.Create` (AD-002). Não há caminho de mutação sem audit.
- **Cancelamento é status, não exclusão.** As regras de negócio (BR-AF-AGD-007/017/018) tratam `cancelado` como um status que libera a vaga do slot e mantém o registro. Não há `DELETE` de agendamento nesta fatia — cancelar é `PATCH {status:"cancelado"}`.
- **Heurística de telefone (país/WhatsApp/Instagram) é 100% UI** (BR-AF-AGD-020). A API armazena `phone` como string livre, sem validar formato.

## Contrato de API

Montado em `main.go` sob `/api/v1/atendimento` (já dentro de `r.Group(authMW)`). Todas as rotas exigem token Firebase válido + `roles.atendimento` presente.

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| GET | `/atendimento/agendamentos?date=YYYY-MM-DD` | — | `200` `[]Agendamento` | Bearer | `roles.atendimento` (membro/atendente) |
| POST | `/atendimento/agendamentos` | `CreateAgendamentoPayload` | `201` `Agendamento` | Bearer | idem |
| PATCH | `/atendimento/agendamentos/{id}` | `UpdateAgendamentoPayload` | `200` `Agendamento` | Bearer | idem |

**GET** — `date` opcional; ausente ⇒ hoje (America/Toronto). Retorna agendamentos da data, ordenados em memória por slot (vazios/walk-in ao fim) e depois por `createdAt`. Não filtra cancelados (a recepção precisa vê-los; a UI os estiliza distinto).

**POST `CreateAgendamentoPayload`:**
```
{ name, phone?, date, slot?, walkin: bool, notes? }
```
- `walkin=false` (regular): exige `date` = quarta-feira (BR-AF-AGD-001) e `slot` ∈ {`18:10`,`18:35`,`19:00`,`19:30`} (BR-AF-AGD-002); rejeita se `(date, slot)` já tem 2 não-cancelados (BR-AF-AGD-003). Cria com `status="agendado"`.
- `walkin=true`: ignora `slot`; `date` em `[hoje−15d, hoje]`, qualquer dia da semana (BR-AF-AGD-004). Cria com `status="walk-in"`.
- `name` obrigatório (trim ≠ ""). `phone`/`notes` opcionais.

**PATCH `UpdateAgendamentoPayload`** — atualização parcial; campos ausentes = no-op.
```
{ name?, phone?, slot?, date?, status?, notes? }
```
- **Tipos por campo (AD-003):** `phone`, `notes`, `slot` são `json.RawMessage` — só esses carregam semântica de `null` explícito (ausente = no-op; `null` = limpa; valor = seta), porque o caminho regular→walk-in precisa zerar `slot` e a recepção precisa apagar telefone/observação. `name`, `date`, `status` são `*string` (ausente = no-op; sem caso de `null` — não há como "apagar" nome/data/status). Não usar `*string` em `phone/notes/slot` (perderia a distinção ausente vs null — a armadilha de AD-003).
- `status` ∈ enum BR-AF-AGD-007; transições livres (BR-AF-AGD-008). `cancelado` mantém o doc e libera o slot.
- **Revalidação de capacidade (BR-AF-AGD-003/019):** após aplicar o patch, se o registro resultante **conta para o slot** — i.e. tem `slot != ""` **e** `status != cancelado` — revalida quarta-feira + slot válido + capacidade do `(date, slot)` resultante excluindo o próprio doc. O gatilho é o **estado resultante**, não "que campo mudou": cobre mudança de `date`, mudança de `slot` **e** o caminho `status: cancelado → ativo` no mesmo `(date, slot)` cheio (sem esse caminho, un-cancelar um 3º registro num slot com 2 ativos violaria silenciosamente o limite de 2). Registros sem slot (walk-in) ou `cancelado` não contam e não disparam revalidação.
- `phone`/`notes`/`slot` aceitam `null` explícito ⇒ limpa o campo (ex.: regular→walk-in zera slot).

**Erros (pt-BR):** `400` corpo inválido / nome vazio / data não-quarta / slot inválido / janela walk-in; `403` sem papel; `404` agendamento inexistente; `409` capacidade de slot esgotada. Mapeados via `*HTTPError{Code,Message}` + `writeServiceError` (padrão `almoco`).

**Sem DELETE** — cancelamento é `PATCH {status:"cancelado"}` (BR-AF-AGD-018, confirmação na UI).

## Modelo de dados Firestore

**Coleção nova: `agendamentos`** (top-level, igual a `eventos`). Documento:

| Campo | Tipo | Notas |
|---|---|---|
| `name` | string | obrigatório |
| `phone` | string | `""` = sem telefone; string livre (sem validação de formato) |
| `date` | string | ISO `YYYY-MM-DD` |
| `slot` | string | `""` para walk-in; senão um dos 4 fixos |
| `status` | string | `agendado\|confirmado\|walk-in\|realizado\|cancelado\|remarcado\|no-show` |
| `notes` | string | `""` = vazio |
| `createdAt` | timestamp | UTC, setado pelo servidor |
| `createdBy` | string | `actorUID` |
| `updatedAt` | timestamp | UTC, atualizado em cada PATCH |

**Audit:** coleção `audit` existente, via `audit.Data(actorUID, "agendamento", id, "<ação> ...")`. `entityType="agendamento"` (novo discriminador, consistente com o shape genérico do pacote `audit`).

**Indexes:** **nenhum index composto novo.** A listagem do dia é `Where("date","==",d)` (equality de campo único, servida por index automático). A ordenação por slot e a contagem de capacidade `(date, slot, status≠cancelado)` são feitas **em memória** no service — N por sessão é minúsculo (≤ ~6 regulares + walk-ins). A contagem de capacidade roda dentro do `RunTransaction` lendo `Where("date","==",d)` e filtrando slot+status em Go.

**`firestore.rules`:** **sem mudança.** O SPA lê `agendamentos` exclusivamente via API backend (Admin SDK ignora rules); não há `onSnapshot` direto nesta fatia. O bloco `deny-all` final continua cobrindo a coleção para o cliente. Se #9 trouxer realtime, a regra de leitura (espelhando o predicado `roles.atendimento != null`) entra lá.

**Região:** `northamerica-northeast2` (permanente, sem mudança).

## UI — mapeamento de status, badges e ícones

`StatusBadge.svelte` é **genérico**: aceita `status` ∈ {`sucesso`,`alerta`,`erro`,`neutro`,`info`} (variante semântica de cor), `label` (string exibida) e `icon?` opcional. **Não** renderiza a string de status crua. Os 7 status de agendamento mapeiam assim (helper de mapeamento em `AgendamentoCard.svelte` ou `frontend/src/lib/utils`):

| Status AF | variante `StatusBadge` | label pt-BR | icon (ligature) |
|---|---|---|---|
| `agendado` | `info` | Agendado | `event` |
| `confirmado` | `sucesso` | Confirmado | `check_circle` |
| `walk-in` | `info` | Walk-in | `forum` |
| `realizado` | `neutro` | Realizado | `check_circle` |
| `cancelado` | `erro` | Cancelado | `close` |
| `remarcado` | `alerta` | Remarcado | `refresh` |
| `no-show` | `alerta` | Não compareceu | `warning` |

**Material Symbols é um subset declarado em `frontend/src/app.html`** via parâmetro `&text=<ligatures>` na URL da fonte (só os glifos listados carregam; um nome fora da lista renderiza como **texto literal**). Consequências:

- Qualquer ícone novo usado em `AgendamentoCard`/`+page.svelte` (badges de status acima + ações + link de contato) **deve** ser adicionado ao `&text=` de `app.html`. Glifos já no subset reusáveis aqui: `event`, `check_circle`, `close`, `refresh`, `warning`, `forum`, `chat`, `edit`. Prováveis **faltantes** a acrescentar: `add` (novo agendamento/walk-in), `person_off` ou `event_busy` (no-show), `undo` (reverter chegada). O coder confirma a lista final e edita `app.html` num passo dedicado.
- **WhatsApp e Instagram NÃO existem como glifos do Material Symbols** (são marcas). O link de contato gerado por `phone.ts` usa um glifo genérico — `chat` (WhatsApp/texto) e `forum`/`link` — **nunca** ligatures `whatsapp`/`instagram` (renderizariam como texto). A diferenciação de destino (wa.me vs instagram.com) é no `href`, não no ícone.

## Smoke end-to-end (Playwright)

**Aplica?** Sim — esta fatia transforma `/atendimento` de página vazia ("Em desenvolvimento") em superfície interativa com guard de papel e fluxo de criação/listagem que o usuário percorre no browser.

**Matriz de acesso por role** da rota `/atendimento`:

| Rota | sem-role | almoco | gestao (admin) | atendimento (novo seed) |
|------|----------|--------|----------------|--------------------------|
| `/atendimento` | redireciona p/ `/espera` | redireciona fora (sem `roles.atendimento`) | redireciona fora (admin tem `gestao`+`almoco`, **não** `atendimento`) | acessa |

> Nota: o guard secundário em `(app)/atendimento/+layout.svelte` redireciona para `/` quem não tem `roles.atendimento`. O usuário `gestao` semeado (`{gestao:admin, almoco:admin}`) não tem `atendimento` → não acessa. Confirma que o guard é por módulo, não por "ser admin".

**Happy-path crítico** (vai além de guard): logado como `atendimento`, em `/atendimento` → registrar um **walk-in** (nome) → a pessoa aparece na lista do dia. Cobre POST + refetch + render.

**Seed novo?** Sim. `frontend/e2e/users.ts` e `global-setup.ts` só semeiam `sem-role`, `almoco`, `gestao`. Adicionar role `atendimento`:
- `Role` type ganha `"atendimento"`.
- `USERS` ganha `{ role:"atendimento", email:"atendimento@e2e.test", ..., firestoreRoles:{ atendimento:"membro" } }`.
- `global-setup.ts` já itera `USERS` → o novo usuário é semeado automaticamente.

> O backend nos testes e2e roda real (via `just all`); o walk-in cria doc Firestore real no emulator. Sem mock.

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `backend/internal/atendimento/types.go` | `Agendamento`, `CreateAgendamentoPayload`, `UpdateAgendamentoPayload`, `HTTPError`, constantes de slot/status |
| `backend/internal/atendimento/service.go` | `Service`, `NewService`, `CallerRoles`, `requireAtendimento`, `ListAgendamentos`, `CreateAgendamento`, `UpdateAgendamento`, helpers (quarta-feira, janela walk-in, contagem de slot, `snapToAgendamento`, `agendamentoData`) |
| `backend/internal/atendimento/handler.go` | `Handler`, `NewHandler`, `Router()` (método), `InjectCallerRoles`, `rolesFromCtx`, helpers `writeJSON/writeError/writeServiceError`, handlers das 3 rotas |
| `backend/internal/atendimento/service_test.go` | Unit sem emulator: permissão (403 com `nil` client), validação (não-quarta, slot inválido, nome vazio, janela walk-in, enum de status) |
| `backend/internal/atendimento/handler_test.go` | `httptest`: corpo inválido (400), roteamento, encode de erro |
| `backend/internal/atendimento/agendamento_integration_test.go` | Com emulator (`t.Skip` se offline): capacidade de slot (3º rejeitado, cancelado libera), create+audit no mesmo tx, PATCH revalida slot |
| `frontend/src/lib/components/atendimento/AgendamentoCard.svelte` | Card de um agendamento na lista (nome, slot, status badge, link de contato, ações) |
| `frontend/e2e/atendimento.test.ts` | Smoke: matriz de acesso + happy-path walk-in |

> **Heurística de telefone NÃO é arquivo novo.** `frontend/src/lib/phone.ts` **já existe** (flat, sem `utils/` — convenção do repo é `src/lib/*.ts`), com `guessE164` (CA_EXCEPTIONS + 3º-dígito, ajustado em prod), `waMeUrl`, e teste `frontend/src/lib/phone.test.ts`, importado por 5 telas do Almoço. Esta fatia **estende** esse arquivo (ver Arquivos a modificar), não cria um duplicado em `src/lib/utils/` (diretório que não existe). O comentário do próprio `phone.ts` já cita AGD-020. ⚠️ R2-B1.

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/atendimento/handler.go` (ex-stub) | O stub atual é substituído pelos arquivos acima (o arquivo `handler.go` deixa de ter a `Router()` de pacote) |
| `backend/cmd/server/main.go` | `atendimentoSvc := atendimento.NewService(...)`; `atendimentoHandler := atendimento.NewHandler(...)`; trocar `r.Mount("/atendimento", atendimento.Router())` por `r.Mount("/atendimento", atendimentoHandler.Router())` |
| `frontend/src/lib/types.ts` | Interface `Agendamento` (espelha `types.go`) |
| `frontend/src/lib/api.ts` | `CreateAgendamentoPayload`, `UpdateAgendamentoPayload`, funções `listAgendamentos/createAgendamento/updateAgendamento` |
| `frontend/src/lib/phone.ts` (existente, compartilhado) | **Estender** com o caminho que falta para BR-AF-AGD-020: `@…` ⇒ link Instagram (`instagram.com/<handle>`); começa-com-letra ⇒ texto livre sem link. `guessE164`/`waMeUrl`/`CA_EXCEPTIONS` ficam intactos (5 telas do Almoço dependem). Sem regressão de assinatura. |
| `frontend/src/lib/phone.test.ts` (existente) | **Estender** com os casos novos (`@handle`, letra). NÃO reescrever a tabela existente para a versão literal de BR-AF-AGD-020 — a heurística de prod (CA_EXCEPTIONS + 3º-dígito) é a autoritativa; a tabela da BR é aproximada (W2). |
| `frontend/src/routes/(app)/atendimento/+page.svelte` | Substituir "Em desenvolvimento" pela lista do dia + ações (walk-in, novo agendamento, status, editar/cancelar, atalho remarcação) |
| `frontend/src/app.html` | Acrescentar ao subset Material Symbols (`&text=`) os glifos novos usados na tela (ver §UI — `add`, `person_off`/`event_busy`, `undo` e o que o card usar) |
| `frontend/e2e/users.ts` | Role `atendimento` no type + `USERS` (`firestoreRoles:{atendimento:"membro"}`) |

## Dependências entre passos

- `service.go` (P2) depende de `types.go` (P1).
- `handler.go` (P3) depende de `service.go` (P2).
- `main.go` wiring (P4) depende de `handler.go` (P3) — sem ele o pacote não compila como handler/service.
- Testes backend (P5/P6/P7) dependem das camadas que testam (P1–P3).
- `types.ts` (P8) espelha `types.go` (P1) — pode começar assim que o contrato estiver fixo (já está).
- `api.ts` (P9) depende de `types.ts` (P8).
- `phone.ts` (P10) é independente de tudo (utilitário puro).
- `+page.svelte` (P12) depende de `api.ts` (P9), `phone.ts` (P10) e `AgendamentoCard` (P11).
- Smoke e2e (P14) depende do backend mountado (P4) + página (P12) + seed (P13).

## Paralelização

- **Backend e frontend são independentes até o smoke.** O contrato de API está fixo aqui, então o frontend (P8–P12) pode rodar em paralelo ao backend (P1–P7).
- `phone.ts` + `phone.test.ts` (P10) são totalmente independentes — podem ir a qualquer momento.
- **File locks a respeitar:**
  - P1–P3 e P5–P7 tocam arquivos distintos do pacote `atendimento` (cada teste no seu arquivo) — paralelizáveis entre si, mas P2/P3 dependem de P1 logicamente.
  - `main.go` (P4) é tocado só por um passo.
  - `api.ts` (P9) e `types.ts` (P8) são arquivos compartilhados grandes — um passo cada, não paralelizar dois passos no mesmo arquivo.
  - `users.ts` (P13) tocado só pelo passo de seed.

## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar:

1. **Lista sem realtime (apiFetch, não onSnapshot).** Decisão consciente para um único computador na porta. Risco: se dois dispositivos operarem a mesma sessão, um não vê a mutação do outro até refetch. Mitigação: refetch após cada mutação local. Reavaliar em #9. → **Resolvido: sim, assumimos um único computador de recepção** (persona desktop, journey J01/J14 — máquina fixa na porta). A premissa "um dispositivo" se sustenta para esta fatia; realtime multi-dispositivo só entra se #9 exigir.
2. **Capacidade de slot em memória dentro de transação.** Ler `Where(date==d)` no `tx` e contar em Go é correto e atômico para N pequeno, mas a query precisa rodar **dentro** do `RunTransaction` para a garantia atômica (não antes). Risco se o coder ler fora do tx → race entre duas criações simultâneas no mesmo slot. Crítico.
3. **PATCH com `json.RawMessage` e null explícito** em `phone/notes/slot`. Risco de implementar como `*string` e perder a distinção ausente vs null (AD-003). O caso real: regular→walk-in precisa zerar `slot` via `null`.
4. **`status="realizado"` sem efeito a jusante nesta fatia.** Sem `actualVolunteer`/trava/inscrição, marcar `realizado` é só um status. O gancho AGD-009 (bloqueio `realizado`→outro) **não** é implementado aqui (depende de #10). Documentar a divergência temporária no código (comentário no service) — alinhado com o ROADMAP #8.
4b. **Janela de 24h (AGD-013) NÃO implementada** nesta fatia — fora de escopo (sem `actualVolunteer`). Qualquer membro AF edita qualquer registro. O Critic deve confirmar que nenhuma trava parcial vaza para cá.
5. **Divergência de ROADMAP.** Esta fatia carva a #8 em duas (recepção base agora; emergenciais + voluntários + trava 24h + gancho AGD-009 depois). Atualizar `specs/ROADMAP.md` e registrar AD no `STATE.md` no fechamento (passo de docs do Coder/eval).
6. **Fuso para "quarta-feira".** O dia-da-semana deve ser avaliado em `America/Toronto`, não UTC — senão uma quarta à noite no Toronto vira quinta em UTC e a validação rejeita indevidamente. Reusar `todayToronto()`/`LoadLocation` + `_ "time/tzdata"`.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente (espelha `almoco`)
- [x] Contrato de API definido antes de qualquer código
- [x] Mudança de Firestore identificada (coleção `agendamentos`; sem index composto; sem mudança de rules — justificado)
- [x] Auth + checagem de role antes de I/O incluídas no plano (`requireAtendimento`)
- [x] Mutação com audit usa batch/transaction (RunTransaction em create e update)
- [x] CORS considerado — sem mudança de origin
- [x] Plano de teste cobre service (sem emulator), handler (httptest), integration (emulator)
- [x] Smoke e2e decidido explicitamente (aplica + matriz + happy-path + seed novo)
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Oportunidades de paralelização e file locks declarados
- [x] Frontend: guards reativos já com `if (browser)` (layout existente); página usa Svelte 5 runes; sem store novo (apiFetch)
- [x] pt-BR em mensagens de erro retornadas
