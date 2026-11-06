# Critic Review: Caixa — ajuste automático das vagas de walk-in

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica (mesma janela do autor).
> Round 2 = fresh-eyes adversarial por agente independente (contexto zero).

> **Revisão pós-harden (2026-06-12, decisões da dona do domínio).** Duas mudanças de escopo aplicadas
> após o harden: (1) **R1-W1 deixou de ser risco residual e virou requisito** — o stepper +/− da cozinha
> passa a saltar pro próximo inteiro na direção do clique com piso em zero, normalizando pools
> fracionárias/negativas vindas do caixa (novo Passo 11b; Architect Abordagem ponto 3). (2) **Descarte
> total de dados** — a conversão `int`→`double` não migra nada; eventos existentes (dev/test) são
> descartados, então `toFloat64Ptr` trata só `float64` (Passo 2; Architect seção Firestore) e o descarte
> vira **passo do coder** (Passo 14: `firebase firestore:delete eventos -r --force --project test`).
> Total de passos: 13 → 15.

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco achou 0 blockers e 2 warnings adicionais
que Round 1 perdeu (ambos de precisão no Passo 11, frontend). Aplicados. Confirmou, por
grep exaustivo de `WalkinRemaining`/`intPtr` em todo o backend, que a lista "Arquivos a
modificar" do Architect está **completa** — os outros `*_test.go` usam `intPtr` só para
preço/capacidade/remaining (que seguem `*int`), nunca para as pools, logo não quebram o
cluster de compilação.

### Round 2 Blockers (aplicados)

Nenhum.

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-W1 | Passo 11 subdescrito: o caixa usa `.pool-chip` (≠ estrutura `.pool-card` da cozinha) e o CSS é escopado por arquivo no Svelte → não dá para reusar as classes da cozinha. O coder precisa criar classes novas (`.pool-chip--over`/`.pool-chip--fechado`) + `class:` inline por campo. | tasks.md Passo 11 |
| R2-W2 | Chip com pool fracionária (ex.: `4.5`) renderiza via interpolação direta; nenhuma formatação inteira (`.toFixed`) deve ser assumida. | tasks.md Passo 11 (nota incorporada) |

### Round 2 Notes reconhecidas
- N2 — `UpdatePools` usa `tx.Set(ref, eventoData(ev))` (não `tx.Update`); atribuição direta `ev.* = p.*` compila com ambos `*float64`. Sem armadilha.
- N3 — `eventoData` grava os 3 ponteiros direto; `*float64` nil→null, valor→double. Funciona sem mudança, como o Architect afirma.

### Round 2 Riscos residuais (não verificáveis offline)
- Passo 10 (integração) cenário (h) "negativo persiste" depende de o seed do teste pôr as pools em modo dia via `UpdatePools` antes da reserva — mecânica padrão dos `pools_integration_test.go` existentes; sem obstáculo técnico, só não materializado no spec.

### Suposições críticas que Round 2 VERIFICOU verdadeiras
- `toFloat64` já existe (service.go:124-132) — spec só adiciona `toFloat64Ptr`, sem colisão.
- `toIntPtr` tem exatamente 3 usos (service.go:103-105) → remoção como código morto é segura.
- Helpers `isDineIn`/`categoriaWeight`/`capacityDelta`/`payloadToItems`/`getEventoInTx` existem com as assinaturas citadas; `ReservaItem` tem `Type`/`Categoria`/`Quantidade`.
- Fórmula `*ev.pool - (novoPeso - velhoPeso)` correta nos 3 casos (create decrementa, delete incrementa, troca de tipo move duas pools); sinal espelha `ev.MeatRemaining - meatΔ`.
- SPA `types.ts:52-54` já tipa as pools como `number | null` — sem mudança de tipo no front.
- AD-032 é o próximo número livre (STATE.md:7); BR-ALM-EVT-018/019 (eventos.md:75/77) e RSV-017/024/025/020 (reservas.md) existem; o texto "original" citado no Delta bate.
- `requireAlmoco` antes de I/O; mutação+audit no mesmo `tx`; `actorUID` do middleware (parâmetro), não do body. Mantidos.
- `SplitReserva` não toca `meatRemaining` → não chama os helpers; conservação de pool de graça.

---

## Round 1 (autocrítica) — findings

Primeiro passe na mesma janela do autor do spec. Foco: lógica, estrutura, cobertura de
testes e consistência entre arquivos. Achou 1 warning + 1 note.

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-W1 | A feature dá ao caixa o poder de empurrar pools a negativo (overbooking). O guard `if (atual + delta < 0) return;` do stepper da cozinha (`cozinha/+page.svelte:149`, comentário "a escrita da cozinha nunca produz negativo") não previa esse estado: com pool já negativa, o stepper de incremento trava para qualquer resultado < 0 — recuperação só via "abrir o dia" (set absoluto), que existe. Semântica da superfície da cozinha muda mesmo sem mudar o arquivo (escopo Analyst: não tocar a edição da cozinha). Risco residual registrado, não blocker. | Architect.md risco #1 (nota "Risco residual conhecido (R1-W1)") |

### Round 1 Notes (aplicadas)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-N1 | Passo 3 dizia "validação `< 0` permanece" mas o literal de slice `for _, v := range []*int{...}` (pools_service.go:35) precisa virar `[]*float64{...}` — tornar explícito para o coder não tropeçar no cluster de compilação. | tasks.md Passo 3 |

### Round 1 Notes reconhecidas, não aplicadas
- Audit não detalha a pool: já é decisão consciente do Architect (risco #7) — a mudança de pool é consequência determinística da mudança de itens já auditada. Sem ação.
- Cenário "editar reserva criada na véspera, agora em modo dia (move só pelo delta)" é estruturalmente idêntico ao cenário (c)/(d) de add/remove item do Passo 10 (a fórmula usa `old.Items` vs `newItems` independente de quando a reserva nasceu). Não exige cenário de teste separado.

### Veredito
**Aprovado.** Spec sólido e implementação-ready. Zero blockers nas duas rodadas; lista de
arquivos verificada completa por grep. As correções aplicadas são de precisão de
descrição (Passo 3, Passo 11) e registro de risco residual (R1-W1) — nenhuma exige
redesign. Pronto para `sdd-codificador`.
