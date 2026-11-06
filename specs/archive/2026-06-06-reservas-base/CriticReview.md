# Critic Review: reservas-base (Almoço Fraterno)

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica. Round 2 = fresh-eyes adversarial por agente independente.
> Hardenado em 2026-06-05 (estado S1 → ready). Escopo Large.

## Decisão do user durante o harden — Opção C (estoque de produto sob `force`)

O harden surfaceou uma colisão real entre o override `force` e o sentinel `-1` de produto
(`remaining = -1` = ilimitado, PRD-005/007). Deixar `remaining` de produto ir negativo sob
`force` aliasaria o sentinel no caso mais comum (estoque `0`, força `+1` → `-1` = "ilimitado"
para sempre — bug silencioso). A dona do domínio resolveu (2026-06-05):

- **Produto `remaining` fica com PISO EM 0 sob `force`** — nunca negativo (`max(0, remaining - Δ)`).
  Preserva o sentinel `-1`; `remaining != -1` e `remaining ≥ 0` passam a **coincidir**.
- **Capacidade de prato (`meat/veganRemaining`) CONTINUA indo negativa** sob `force` (sem
  sentinel; negativo sinaliza excesso de prato — RSV-008/EVT-019).
- **Regra do user:** *qualquer devolução quando `remaining == 0` deve ser entendida como reembolso
  de venda a descoberto.* A restauração de produto é aditiva; devolver estoque a um produto em
  `remaining == 0` (que fora vendido a descoberto) é reconciliação suave que o Caixa gerencia
  fisicamente, não estoque físico garantido. Contabilidade precisa de venda a descoberto (contador
  dedicado por produto) fica para mordida futura.

Aplicado em: Architect decisões 5, 9, Riscos #10; transações Create/Update/Delete; Analyst
(comportamento + edge cases + Q5); Delta (MODIFICADO/ADICIONADO); tasks Passos 3/4/5/10/20.

> **Confirmar:** a Opção C foi inferida da regra que a dona deu (fraseada em `remaining == 0`,
> que é o estado de repouso de um produto vendido a descoberto só com piso em 0). Se a intenção era
> manter `remaining` negativo (Opção A) ou não restaurar venda a descoberto (Opção B), avisar — a reversão é
> localizada (decisões 5/9 + os Passos citados).

---

## Round 3 (pós-harden, fresh-eyes) — findings

Terceira rodada a pedido do user ("rodei o harden, alterou bastante, quero mais uma
revisão"). Passe adversarial aterrado no código real do pacote `almoco`
(`produto_service.go`, `service.go`, `handler.go`), em `go.mod`/`go.sum`, e na trilha
frontend (`e2e/users.ts`, `api.ts`, `(app)/almoco/+layout.svelte`,
`almoco-eventos.test.ts`). Foco: as mudanças que o harden introduziu (E.164 da decisão 11,
Opção C de estoque) e o que duas rodadas anteriores podem ter deixado passar.

**Confirmado contra o código (pilares de pé):** todos os helpers reusados existem com a
assinatura prometida (`requireAlmoco`, `getEventoInTx`, `checkEditWindow`, `snapToEvento`,
`toInt`, `editWindowFloor`, `eventoData`, `produtoData`, `snapToProduto`); `reservasSub`
declarado; o cascade do `DeleteEvento` já deleta reservas **e** produtos dentro da tx
(service.go:389-410); o padrão `tx.Get` → `tx.Documents().GetAll()` → escritas já é usado
(DeleteEvento) — logo a ordem reads-before-writes da edição é viável; `golang.org/x/text
v0.37.0` está no go.mod (indirect) **e** no go.sum com hash (`go mod tidy` promove sem
download); o seed `almoco: "trabalhador"` satisfaz `requireAlmoco` (checa só presença) → o
smoke não toma 403 mascarado; `apiFetch` existe (api.ts:50); o guard de role do
`(app)/almoco/+layout.svelte` existe.

### Round 3 Warnings

| ID | Lente | Finding |
|----|-------|---------|
| **R3-W1** ✅ RESOLVIDO 2026-06-05 | Integridade / Correção | **Contradição real no texto do `UpdateReserva`.** A decisão de `UpdateReserva` (Architect, "Decisão / delta") diz: *"`tx.Get` de cada `produtoId` distinto da união (antigos ∪ novos) que ainda exista"* e *"se produto `remaining = -1` ou **inexistente → não toca**"*. Mas o `CreateReserva` diz *"404 se algum não existe"* e a tabela de status codes diz **404** para *"`produtoId` referenciado inexistente"*. A regra "inexistente → não toca" foi escrita para o caso de **restauração** (produto que existia na reserva e foi deletado depois — edge case Q4), mas, como redigida, cobre **também** um `produtoId` **novo** no payload do PATCH. Um productItem recém-adicionado apontando para produto inexistente cairia em "não toca" → criaria um productItem com snapshot `name`/`price` **vazio** e **sem** decremento de estoque: dado silenciosamente corrompido. O comportamento correto: `produtoId` que aparece no **conjunto novo** e não existe ⇒ **404** (igual ao Create); só `produtoId` exclusivo do **conjunto antigo** (sendo removido) que foi deletado depois ⇒ pular a restauração. O texto precisa separar os dois casos. **✅ RESOLVIDO 2026-06-05 (decisão do user: "produto deletado no meio do dia deu ruim, não é pra vender"):** produtoId **novo** inexistente → **404**, edição **rejeitada inteira**, UI alerta; produtoId **só-antigo sendo removido** e deletado-depois → pula restauração, edição prossegue (200). Aplicado em Architect (UpdateReserva — Leituras + bullet de produto) + tasks Passos 4/10/16/17. **Consequência do full-array (registrada no Passo 17):** uma reserva que ainda referencia um produto deletado fica **bloqueada para qualquer edição** até o item morto ser retirado do conjunto reenviado — forcing-function intencional, alinhada ao "a UI deve alertar que subiu esse problema". |
| **R3-W2** | Escopo / Requisitos | **`reservationsOpen` só-POST (decisão 7) nunca foi confirmado pela dona do domínio.** O Architect marcou como *"ponto mais ambíguo da mordida"* (Risco #1) e o veredito geral o listou como "a confirmar na implementação" — mas confirmar uma **regra de negócio** durante a codificação é tarde demais. A dona do domínio (Elise) está nesta sessão; isto deve ser decidido agora, não deferido. Pergunta concreta: **fechar reservas (`reservationsOpen = false`) deve travar também a EDIÇÃO de uma reserva existente (dispensável por `force`), ou só a criação?** A decisão 7 escolheu "só criação" apoiada em RSV-023 ("itens podem ser adicionados a qualquer momento"); é defensável, mas é escolha dela, não do Architect. **✅ RESOLVIDO 2026-06-05: a dona confirmou "só trava criação" — decisão 7 mantida como está, PATCH/DELETE ignoram `reservationsOpen`. Sem mudança no plano.** |

### Round 3 Notes

- **R3-N1** (concorrência / unicidade — janela de phantom): a unicidade `name`/`contact` é um `GetAll` da subcoleção dentro da tx. Duas reservas concorrentes com o **mesmo nome** que **não tocam nenhum doc compartilhado** — ex.: ambas só com um productItem de produto **ilimitado** (`remaining = -1`, intocado) e **sem** item de prato (não tocam `meat/veganRemaining` nem o doc do evento) — poderiam ambas passar o `GetAll` (nenhuma vê a outra) e ambas commitar, porque não há escrita compartilhada que force a serialização otimista do Firestore. É o mesmo phantom teórico do `hasNearbyEvento` existente (service.go:459 — padrão já aceito no repo). Em escala JASSG (operação manual, dezenas) a probabilidade é desprezível. **Note**, não blocker — consistente com padrão pré-existente aceito; registrar para o coder/dona ter ciência.
- **R3-N2** (Opção C é lossy por design — magnitude > 1): a Opção C com piso em 0 não preserva *quanto* se vendeu a descoberto. Forçar `quantity = 3` sobre `remaining = 0` → `max(0, 0-3) = 0`; cancelar depois → `remaining += 3 → 3`: três unidades que nunca existiram fisicamente. O spec já chama isto de "reembolso de venda a descoberto" e a dona aceitou, mas vale **uma linha explícita** de que a super-restauração pode ser de **várias** unidades, não só ±1. Documentado; sem ação de código.
- **R3-N3** (`aPagar` não pode vazar para o `reservaData`): o struct `Reserva` tem `APagar int` mas é **derivado, não persistido**. `reservaData(r)` **não** deve escrever `aPagar` no Firestore (espelha `produtoData`, que não tem campo derivado). O plano cobre ("aPagar não é persistido"), mas é a pegadinha clássica de round-trip — reforçar no Passo 1/2 para o coder não persistir um `aPagar` velho.
- **R3-N4** (gap de teste reforça R3-W1): o Passo 10 cobre *"produto deletado-depois não quebra a restauração"* (o caso **antigo-only**), mas **não** cobre *"PATCH adiciona `produtoId` inexistente → 404"* (o caso **novo**). Adicionar esse caso ao Passo 10 fecha o buraco que a R3-W1 aponta.

### Round 3 — distinção E.164 que o coder precisa preservar (verificação, sem finding)

Confirmado consistente, mas sutil o suficiente para registrar: `force` dispensa a
**unicidade** de `contact` (Q8.4) mas **nunca** a **validação de formato** E.164
(`normalizeContact` roda no pré-I/O, decisão 11 — é integridade estrutural, na mesma classe
de RSV-004). Logo: `force=true` + `contact = "abc"` ⇒ **400** (formato), não aceito. `force=true`
+ `contact` válido que **colide** com outra reserva ⇒ **aceito** (unicidade dispensada). O
coder deve manter os dois gates em camadas separadas.

---

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial (agente independente, janela fresca, sonnet) achou 1 blocker, 1
warning e algumas notes que Round 1 perdeu — a maioria verification errors / gaps de doc.
Todas aplicadas. O agente confirmou os pilares do spec (helpers existem com assinatura certa,
`x/text` no grafo, `main.go`/`firestore.rules`/indexes inalterados corretos, mapeamento de
preço por `mode`, leituras-antes-de-escritas).

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-B2 | A BR canônica `BR-ALM-RSV-017` (e `RSV-026`) em `docs/business-rules/almoco-fraterno/reservas.md` codifica `remaining ≥ 0` como gate de restauração — e só contempla `-1` ao lado, nunca negativo-de-override. O coder que ler a BR (Knowledge Verification Chain) usaria `≥ 0`. **Reframe pela Opção C:** com piso em 0, produto nunca é negativo, então `≥ 0` **permanece correto** — não muda o gate; o `Passo 20` agora instrui clarificar RSV-008 (piso em 0 vs prato negativo + reembolso de venda a descoberto) e anotar RSV-017/026, sem tocar `-1`. | tasks.md Passo 20 |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-B1 | Smoke (Passo 21): após `clearEventos`, o evento semeado é o **primeiro** do sistema → `CreateEvento` exige **todos** os preços + capacidades (parcial → 400). Além disso o `clearEventos` raso (REST `DELETE` de doc) não apaga subcoleções (produtos/reservas órfãs acumulam — inócuo por id fresco, Risco 7). | tasks.md Passo 21 |
| R2-W2 | `updatedAt` não era setado explicitamente no `CreateReserva` (só no PATCH). Setar `createdAt = updatedAt = now` na criação (espelha `produtoData`). | Architect CreateReserva escritas; tasks Passo 3 |
| R2-W4 | `normalizeContact` removia só ` -().` literais — não cobre NBSP/zero-width colados de links de WhatsApp. Trocar por strip de todo não-dígito via `strings.Map`/`unicode.IsDigit` (preservando `+` inicial). | Architect decisão 11; Plano de testes; tasks (via decisão) |

### Round 2 Notes reconhecidas

- **R2-N1** (`evento.updatedAt` não é bumped pelo `tx.Update` de capacidade no `CreateReserva`):
  documentado como **intencional** — o reservador consome capacidade, não "edita" o evento.
  Aplicado em Architect CreateReserva + Passo 3.
- **R2-W3** (smoke não limpa `audit`): inócuo (unicidade por-evento); deixado como está,
  consistente com o smoke de `almoco-eventos`.
- **W1** (`type="number"` pré-existente em `eventos/[id]/+page.svelte`): fora de escopo desta
  mordida; o spec já manda `type="text" inputmode="numeric"` em `ReservaItemsEditor` (Passo 14,
  L-001). Sem ação.

### Round 2 Riscos residuais (não verificáveis offline)
- `go mod tidy` não foi executado nesta sessão — `x/text` confirmado em `go.sum`/grafo, risco
  baixíssimo; o Passo 2 roda `go mod tidy` no início da trilha backend.
- Comportamento exato de `strings.Map` para todos os separadores unicode de telefone só se prova
  com os testes do Passo 8 rodando.

---

## Round 1 (autocrítica) — findings

Autocrítica adversarial com grounding no pacote `almoco` real (produto_service.go, service.go,
types.go, handler.go) e em STATE.md/conventions. Achou 1 blocker, 1 warning e 2 notes.

### Round 1 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-B1 | Gate de restauração de produto inconsistente: decisão 9 usava `remaining ≥ 0`, decisão 5 usava `remaining != -1`; um produto com `remaining` negativo (vendido a descoberto) seria pulado na restauração. **Resolvido pela Opção C** (decisão do user): produtos nunca ficam negativos sob `force`, então `≥ 0` ≡ `!= -1` e a inconsistência dissolve. O spec usa `!= -1` (defensivo). | Architect decisões 5/9; DeleteReserva; Analyst edge; tasks Passo 5/10 |

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-W1 | `produtoId` duplicado em `productItems[]` não tratado — o delta de estoque é mapeado por `produtoId`; duplicatas colidem e perdem quantidade. Adicionada validação estrutural de unicidade de `produtoId` (nunca dispensável por `force`, análoga a RSV-004). UI consolida/impede no editor. | Architect decisão 2 + pré-I/O + helper + status 400; tasks Passos 2/8/14 |

### Round 1 Notes

- **R1-N1** (alias do sentinel `-1` sob force): **RESOLVIDO** pela Opção C (piso em 0). Era o
  cerne do problema; a decisão do user o elimina.
- **R1-N2** (PATCH full-array com campos não-ponteiro zera campos omitidos): documentado em
  Architect decisão 3; o frontend (Passo 17) sempre reenvia o conjunto mutável completo
  reconstruído da reserva carregada.

---

## Round 2 sobrescreveu / refinou Round 1

- **R1-B1 + R1-N1** foram propostas como correções de *gate* (`≥ 0` → `!= -1`) e risco residual
  do `-1`. Round 2 (R2-B2) revelou que `≥ 0` era **fiel à BR canônica** — a "inconsistência" não
  era um bug do Architect, era a tensão entre a BR escrita e o cenário de venda a descoberto de produto
  (que nasceu do Q5 "reusar o mesmo código"). A dona do domínio desempatou com a **Opção C**
  (piso em 0), que torna `≥ 0` ≡ `!= -1`, resolve R1-B1 e R1-N1 de uma vez **sem** mudar o gate
  da BR, e fundamenta o `Passo 20` como clarificação de doc (não correção de gate). Estado final:
  produto com piso em 0 sob force; restauração aditiva = reembolso de venda a descoberto; prato segue
  negativo.

---

## Veredito geral

**Atualizado após Round 3 (2026-06-05):** sem **blocker** novo — os pilares contra o código
real estão de pé. Porém **2 itens exigem ação antes de o coder atacar a trilha afetada:**

1. **R3-W1 (corrigir texto): ✅ RESOLVIDO 2026-06-05** — separado no `UpdateReserva`
   (Architect + tasks 4/10/16/17): produtoId novo inexistente → 404 (edição rejeitada,
   UI alerta); produtoId antigo-only sendo removido e deletado-depois → pula restauração
   (200). Consequência do full-array documentada no Passo 17 (reserva com produto morto fica
   bloqueada até retirar o item — forcing-function intencional).
2. **R3-W2 (decisão da dona): ✅ RESOLVIDO 2026-06-05** — a dona confirmou "só trava
   criação". Decisão 7 mantida; PATCH/DELETE ignoram `reservationsOpen`. Sem mudança no plano.

**Ambos os warnings da Round 3 resolvidos.** Sem blocker pendente. **Round 1 + Round 2
(abaixo) seguem válidos.** Pronto para `sdd-codificador`.

---

**Aprovado para `sdd-codificador` (com as 2 ações acima).** O spec está bem amarrado ao pacote `almoco` real — todos os
helpers reusados existem com a assinatura certa, a invariante leituras-antes-de-escritas está
documentada por fluxo, e a colisão `force`×sentinel-`-1` (o achado mais material) foi resolvida
pela dona do domínio com a Opção C, eliminando o único bug silencioso de integridade. Riscos
residuais são runtime-only (go mod tidy, separadores unicode) e o primeiro passo do coder os
revela. Pontos a confirmar na implementação: leitura de `reservationsOpen` só-POST (decisão 7),
e a interpretação Opção C da regra de venda a descoberto (reversível e localizada se a dona discordar).
