# Critic Review: Almoço Fraterno — Ciclo de vida do Evento

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas de harden + Round 3 = passe independente de `/sdd-critico` (2026-05-29).
> Round 1 = autocrítica. Round 2 = fresh-eyes adversarial. Round 3 = re-verificação independente contra o código real.

## Round 3 (independent critic) — findings

Passe adversarial independente invocado via `/sdd-critico`. Reverificou todos os fatos load-bearing contra o código real (Dockerfile, call sites de `auditData`, assert de integração, guard de layout, shapes de `api.ts`/`types.ts`, CORS, query-in-transaction) — **todos conferem**. Nenhum blocker novo. Itens abaixo são completude/lembretes que as duas rodadas de harden não listaram explicitamente.

### Round 3 — fatos confirmados (load-bearing)

- **tzdata é obrigatório, não opcional.** `backend/Dockerfile` é `gcr.io/distroless/static:nonroot` (sem zoneinfo) → `time.LoadLocation("America/Toronto")` falha em runtime de prod sem `import _ "time/tzdata"`. Se P4 esquecer o import, *toda* validação de data/janela quebra em prod (não em dev local, que tem zoneinfo) — falha silenciosa só no ambiente real. Decisão 8 + P4 cobrem. ✓
- **Blast radius do audit contido.** `auditData` tem exatamente 1 call site (`service.go:294`) + a definição (`service.go:342`). O assert exato vive em `service_integration_test.go:319-324` (`TargetUID == "uid-2"` + `Action` exato). A instrução byte-a-byte de P2 (R2-B1) é correta e suficiente.
- **Guard de `roles.almoco` herdado.** `(app)/almoco/+layout.svelte` usa runes Svelte 5 (`$effect`/`$props`) e redireciona se `!userDoc.roles?.almoco`. Rotas `eventos/`, `eventos/novo/`, `eventos/[id]/` herdam — sem layout novo (P14-16 ok). Confirma R2-N4.
- **Query-in-transaction é padrão provado.** `admin/service.go:223` já roda `tx.Documents(query).GetAll()` dentro de `RunTransaction` — a range query de proximidade de P4 e a leitura-antes-de-escrita do cascade de delete usam o mesmo mecanismo. CORS já permite `DELETE` (`main.go:81`).

### Round 3 Warnings (novos)

| ID | Sev | Finding | Recomendação |
|----|-----|---------|--------------|
| R3-W1 | 🟡 → ✅ | **Sem `Delta.md`** apesar de ser brownfield: substitui o stub `almoco.Router()`, remove o helper `auditData` local, altera o shape do struct `admin.AuditEntry`, muda a coleção `audit` (aditivo) e repropõe a hub page `(app)/almoco/+page.svelte`. A lente de completude do critic pede cobertura de Delta.md em brownfield. | **Resolvido (2026-05-29):** `Delta.md` gerado (ADICIONADO/MODIFICADO/REMOVIDO + "Não muda") a partir do Analyst + tabela "Arquivos a modificar" do Architect. |

### Round 3 Notes (novos)

- R3-N1 (🟢): **`DeleteEventoResult` precisa de tags JSON camelCase** (`json:"eventoId"`, `json:"reservasRemovidas"`). Implícito pela Decisão 5 (camelCase no wire), mas P3 não diz explícito; sem as tags, Go marshala `EventoID`/`ReservasRemovidas` e quebra o contrato esperado pelo frontend (`{ eventoId, reservasRemovidas }`). Lembrete pro coder.
- R3-N2 (🟢): **P2 diz "o literal 'audit'" (singular), mas há 4 ocorrências** em `service.go` (1 no write `:294` + 3 em `GetAudit` `:315/:318/:322`). Substituir só o write-site por `audit.Collection` é funcionalmente correto (mesmo valor), mas deixa `GetAudit` com o literal. Migrar todas por consistência, ou anotar que as de `GetAudit` podem permanecer. `clearCollection(t, client, "audit")` nos testes não precisa mudar.
- R3-N3 (🟢): **Phantom-read da proximidade — confirmação solicitada pelo Architect (Risco 1).** Confirmo: risco **aceitável** para o domínio (alvo é duplicação acidental por erro humano; um único coordenador opera o setup pré-evento; sem corrida de escrita simultânea realista). Não subir para garantia dura nesta mordida.
- R3-N4 (🟢): **Boundary de proximidade revalidado.** Janela inclusiva `[date−14d, date+14d]`; 14 dias → 409, 15 dias exatos → fora da janela → permitido; mesma data (duplicata) → dentro → 409. Comparação lexicográfica de strings ISO = cronológica; `AddDate(0,0,±14)` + reformat `YYYY-MM-DD` é TZ-independente. Correto.
- R3-N5 (🟢): **Coverage gate `src/lib/**` ≥70% mantido.** `format.ts` (P10) coberto por `format.test.ts` (P11); métodos novos de `api.ts` (P12) por `api.test.ts` (P17). Páginas Svelte ficam fora do include. Runes Svelte 5 já em uso → a nota "frontend testing em stub" do skill está desatualizada; os testes de lib rodam de fato.

---

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco verificou todas as APIs/paths/assinaturas contra o código real (todas conferem) e achou 1 blocker que Round 1 perdeu. Aplicado.

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-B1 | O assert de audit que a migração (P2) pode quebrar vive no *integration* test `admin/service_integration_test.go:319-324` (`TestWriteAudit_PersistsEntry`, exige `Action` exato), não em `service_test.go`. Como é gated por emulator (`t.Skip`), o coder poderia declarar verde sem exercitá-lo. `audit.Data` deve emitir `actorUid`/`targetUid`/`action`/`timestamp` (`UTC`) idênticos ao `auditData` atual, só somando `entityType`; rodar com emulator. | tasks.md P2 (instrução de preservação byte-a-byte + rodar com `FIRESTORE_EMULATOR_HOST`) |

### Round 2 Warnings (aplicados)

Nenhum novo — os warnings examinados (entityType end-to-end, types.ts) já estavam cobertos por P9/P18 do Round 1. Sem gap.

### Round 2 Notes reconhecidas

- R2-N1 (latente, AD-011): P8 escreve em coleção real se rodado fora do `just`. Host de emulator é por-processo; `just` cobre. Relembrado em tasks.md P8.
- tzdata (W3 do Round 1) **confirmado necessário**: `backend/Dockerfile` usa `gcr.io/distroless/static:nonroot` (sem zoneinfo) → `import _ "time/tzdata"` é obrigatório.
- Index single-field para range query sobre `date` confirmado (admin já consulta campo único sem índice composto).
- Guard `roles.almoco` com `if (!browser) return` já existe em `(app)/almoco/+layout.svelte` (AD-006); páginas novas herdam.

### Round 2 Riscos residuais (não verificáveis offline)
- Comportamento de `DataTo` populando `EntityType` em docs de audit antigos (sem o campo) → fica `""`. Esperado; só verificável em runtime.
- `just api`/`just test` injetando `FIRESTORE_EMULATOR_HOST` — não lido o `justfile`; mitigado pelo gate `t.Skip` via `DialTimeout`.

---

## Round 1 (autocrítica) — findings

Stress-test pelas lentes do critic, com foco nos 7 pontos de prioridade do harden.

### Round 1 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-B1 | P7 listava como unit (pré-I/O, `nil` client) casos que dependem de ler dados existentes (primeiro-evento-sem-preços, janela 90d, delete não-futuro, proximidade) → exigem I/O, não testáveis com `nil` client. | tasks.md P7 (restrito a 403 + validação de campos fornecidos) e P8 (recebe os casos data-dependentes) |
| R1-B2 | Contradição: "data hoje-ou-futura" (BR-ALM-EVT-002/025) × "eventos dentro de 90d, incluindo passado recente, editáveis" (BR-ACL-014). Evento de ontem seria ineditável. | Architect §Decisão 7 + tasks P4/P16: no PATCH, `date` omitido → mantém existente (OK se passada); `date` fornecido → hoje-ou-futura |

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-W1 | `entityType` meio-fiado: frontend ganhava o campo mas o struct Go `admin.AuditEntry` não → `GetAudit` nunca emitia. | Architect §Decisão 4 + tasks P2 (struct Go) + P18 (display) |
| R1-W2 | Relatório de delete mostra contagem antes de excluir, mas `reservasRemovidas` só volta na resposta. | tasks P16 (relatório estático "nenhuma reserva" nesta mordida; futuro busca contagem) |
| R1-W3 | `time.LoadLocation("America/Toronto")` falha em container mínimo sem zoneinfo. | Architect §Decisão 8 + tasks P4 (`import _ "time/tzdata"`) |
| R1-W4 | Falta validação de formato de data no payload. | tasks P4 (formato `YYYY-MM-DD` parseável; lixo → 400) + P7 |

### Round 1 Notes (aplicadas)
- R1-N1: `proximityWindow` usa `time.AddDate(0,0,±14)` (calendário), não duração. → tasks P4
- R1-N2: `parseCADToCents` formato ponto-decimal + arredondamento definido. → tasks P11
- R1-N3: "evento mais recente" = maior `date`. → tasks P4
- R1-N4: assinaturas de service recebem `callerRoles` por parâmetro (espelha admin). → tasks P4

### Round 1 — pontos de prioridade validados (sem mudança)
- Proximidade boundary: janela inclusiva `[date−14d, date+14d]`; 15 dias exatos cai fora → permitido. Correto.
- Phantom-read aceito como desprezível (alvo é duplicação acidental humana, não corrida de escrita; coordenador único). Documentado em Architect §Riscos.
- Audit aditivo (entityType + targetUid genérico, sem rename) — débito consciente para conter blast radius.
- Dinheiro em centavos inteiros; fórmula de `remaining` por delta de capacidade (meat/vegan independentes); cascade forward-compatible.

## Veredito

**Aprovado.** Plano sólido, ancorado no código real. Round 1: 2 blockers + 4 warnings. Round 2: 1 blocker. Todas aplicadas. Round 3 (independent critic, 2026-05-29): **0 blockers novos** — todos os fatos load-bearing reverificados contra o código real conferem. 1 warning de completude (🟡 R3-W1, sem `Delta.md` — não-bloqueante, coberto pela tabela "Arquivos a modificar" do Architect) + 5 notes (🟢 R3-N1..N5, lembretes pro coder). Pronto para `sdd-codificador`.
