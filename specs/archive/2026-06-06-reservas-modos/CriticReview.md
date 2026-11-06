# Critic Review: Unificação dos modos de prato da reserva

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica (mesma janela do autor, leu o código real).
> Round 2 = fresh-eyes adversarial por agente independente (contexto zero).

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco achou **1 blocker** e **3 warnings/notes**
materiais que Round 1 perdeu. Todos verificados contra o código/docs reais e aplicados.

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-B1 | `docs/business-rules/almoco-fraterno/caixa.md` referencia o modelo antigo (`Σ adults+children` em CXA-001; vocabulário "modo"/`takeout-completa`/`takeout-só-pote` em CXA-006/008/010) e **não estava** na lista de modificar. Após a feature, CXA-001 fica factualmente errada. Verificado: caixa.md:21, 35-49 existem. | tasks.md **Passo 21** (novo); Architect.md tabela de Documentação |
| R2-B2 | Regressão de piso de preço infantil descoberta: `TestAPagar_CriancaFloor1501` (reserva_service_test.go:288) guarda o piso de divisão inteira; Passo 7 listava `TestAPagar_Infantil` sem preço ímpar nem asserção de piso, contrariando a promessa do Analyst (linha 58) "infantil = precoPresencial/2 (piso) como hoje". | tasks.md Passo 7 (adaptar → `TestAPagar_InfantilFloor`) |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-W1 | `UpdateEvento` (service.go:335-343) faz `int - float64` após a mudança → não compila. A correção do Passo 3 só mostrava o padrão meat; fácil esquecer o cast no bloco vegan. | tasks.md Passo 3 (cast explícito nos dois blocos) |
| R2-W2 | Verbos `%d` nos testes de **unidade** reescritos (Passo 7), não só nos de integração (Passo 9): `capacityDelta` passa a `float64` e os `t.Fatalf("%d", meat)` existentes quebram `go vet`. | tasks.md Passo 7 (`%d`→`%g`) |

### Round 2 Notes reconhecidas
- R2-W3 (comentário de divergência em reserva_types.go:6-7 fala de `mode`; reescrever por inteiro) — aplicado em Passo 1.
- R2-N2 (BRs vizinhas em reservas.md/eventos.md com "modos takeout" — trocar por "categorias") — aplicado em Passo 19.
- R2-N1 (e2e `input[type="text"].first()` continua sendo o Nome) — verificado seguro; sem ação.

### Round 2 — suposições VERIFICADAS verdadeiras
- `firestore.rules` e `firestore.indexes.json`: document-level, sem query/índice novo — "sem mudança" correto.
- Rota: os 4 endpoints já registrados; main.go não toca reservas; CORS inalterado.
- AD-002: Create/Update/Delete mantêm mutação+audit no mesmo `RunTransaction`.
- `capacityDelta` em 3 call sites (Create:436, Update:636-637, Delete:280) — todos float64; DeleteReserva no escopo.
- `remainingNegativo` ([id]/+page.svelte:60-70) funciona com float em JS — risco 6 OK.

### Round 2 — riscos residuais (não verificáveis offline)
- JSON wire de `float64`: `encoding/json` emite `90` (não `90.0`) e `89.5` para fracionário; nenhum consumidor JS quebra (TS `number`). Não há asserção que compare JSON cru contra `"90.0"`. Confirmar no primeiro `just web`/`just test`.
- Leitura mista `int64`/`double` no emulador pós-reset: `toFloat64` trata ambos; Passo 0 (limpeza) mitiga. Confirmar quando os integration tests rodarem.

---

## Round 1 (autocrítica) — findings

Primeira rodada leu o código real das três camadas (incluindo os arquivos que o
Architect admitiu não ter lido: service.go, service_integration_test.go) e achou
**1 blocker** + **4 warnings**.

### Round 1 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-B1 | `backend/internal/almoco/reserva_handler_test.go` usa `Mode`/`Adults` (linhas 41, 133, 172) mas estava ausente da lista de modificar. Sem atualização o pacote `almoco_test` não compila e **todo** `go test ./...` falha. | tasks.md **Passo 7b** (novo); Architect.md tabela Backend |

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-W1 | Seletor e2e errado: após a mudança `.item-row` tem dois `<select>` (Tipo, depois Categoria); `.item-row select').first()` pegaria o Tipo. Componente não tinha `name`. | Passo 13 (`name="categoria"`/`name="quantidade"`) + Passo 18 (seletores por `name`, asserção nova) + Architect smoke section |
| R1-W2 | Passo 9 mirava `== 90` (compila ok); o que quebra `go vet` em service_integration_test.go são os `%d` com float64 (linhas 117, 210-211). | Passo 9 (`%d`→`%g`) |
| R1-W3 | Architect "Dependências/Paralelização" usa numeração velha (Passo 1–16) ≠ tasks.md (Passo 0–20). | Architect.md (nota de mapeamento; tasks.md é canônico) |
| R1-W4 | `api.test.ts` (linhas 385-421) carrega campos antigos; Passo 17 cobria genérico sem nomear. | Passo 17 (nomeia o arquivo + linhas) |

### Round 1 Notes
- R1-N1: `formatCapacity` (Passo 12) exportado mas sem consumidor hoje (Architect risk 7) — aceito por completude.
- R1-N2: seeds de emulador escrevem `integerValue` para remaining → `toFloat64` (caso `int64`) é load-bearing, não opcional. Anotado em Passo 18.

---

## Veredito geral

**Aprovado.** Duas rodadas, 2 blockers (1 por rodada) + 6 warnings/notes, todos
aplicados aos arquivos do spec. Os blockers eram de escopo (arquivos de teste/doc
fora da lista) e regressão de teste — nenhum exigiu redesign. O plano segue o padrão
handler/service/types, mantém AD-002 (mutação+audit em transação), não toca rules/
índices/rota, e a decisão central (capacidade fracionária `float64`/`double`) está
verificada contra o código real. Pronto para `sdd-codificador`.
