# Critic Review: Preço infantil configurável

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica (mesma janela do autor do spec).
> Round 2 = fresh-eyes adversarial por agente independente (zero contexto compartilhado).

## Round 2 (fresh-eyes) — findings

Segundo passe adversarial com contexto fresco achou **2 blockers** e **1 warning** material
que o Round 1 perdeu — todos verification errors (testes/fiação reais), não redesign.
Todas as findings aplicadas aos arquivos do spec.

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-B1 | Além de `TestAPagar_InfantilFloor`, existe **`TestAPagar_Infantil`** (reserva_service_test.go:289) que seta só `PrecoPresencial: 2500` e espera `1250` (= floor). Após o Passo 3 (`aPagar` sem `/2`), sem `PrecoInfantil` no fixture o retorno vira `0` → teste vermelho no gate `just be` (Passo 7b). O plano só citava remover o teste de floor. **Verificado no código.** | tasks.md Passo 4 (tratar os dois testes explicitamente); Architect.md tabela de tests backend |
| R2-B2 | Os dois forms de evento divergem na fiação das capacidades — `novo/+page.svelte` usa `inputmode="numeric"` (linhas 132/139), `[id]/+page.svelte` usa `type="number"` (linhas 214/220). Em ambos o seletor e2e `input[inputmode="decimal"]` conta **só os preços**; "uniformizar" a fiação ao adicionar o campo infantil quebraria os índices `nth()` do e2e **silenciosamente**. Não documentado. **Verificado no código.** | tasks.md Passo 9, Passo 10 + Passo 10-nota; Architect.md risco #4 |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-W1 | `reservas.test.ts` **hoje não assere "A pagar"** (só confere texto de itens). O Architect HP2/Passo 12b descreviam como "estender" um assert existente — na prática é assert **novo**. Risco de execução confusa para o coder. | tasks.md Passo 12b (explicita que é assert novo + estado `devendo` + render `A pagar: $10.00`) |

### Round 2 Notes reconhecidas

- **R2-W2** (AD-027 bullet 1 cita `precoPresencial`/`TestAPagar_InfantilFloor` literais) — resolvido por marcar o bullet de pricing como superseded no novo AD (já no Passo 13). Sem ação extra: superseder evita referência órfã confusa.
- **R2-W3** (redação "4 `$state`" nos Passos 9/10 podia ser lida como "substituir tudo por 4") — desambiguada na reescrita dos Passos 9/10 ("renomear 3 + adicionar 1; capacidades permanecem").

### Round 2 — Suposições VERIFICADAS verdadeiras (não geram ação)

- 3 seeds e2e (reservas/caixa/almoco-produtos) têm a chave em **dois lugares** (`updateMask.fieldPaths` na URL **e** corpo `fields:`) — o plano cobre ambos.
- `eventoData()`/`snapToEvento()` (service.go) e os loops `[]*int`, nil-check de 1º evento, `pickInt`, bloco PATCH existem nos **dois** métodos (Create + Update) — plano cobre.
- `caixa.test.ts` asserts (`$25/$15/$10`) são sobre categoria `adulto` (2500) — renomear a chave do seed para `precoAdulto=2500` mantém os números. Confirmado.
- `firestore.rules`/`firestore.indexes.json`/`main.go`/CORS: sem mudança — `eventos` não é lido por `onSnapshot`; renomear chave não exige rule/índice; nenhuma rota nova.
- `.claude/` (conventions/procedures/anti-patterns) não cita os nomes de campo (grep = 0 hits) — nenhum doc canônico de convenção fica stale.
- Contagem de arquivos do Architect completa e sem falso-positivo (7 arquivos backend confirmados por grep do identificador Go maiúsculo).

### Round 2 Riscos residuais (não verificáveis offline)

- Sincronia de chave Firestore `eventoData`↔`snapToEvento`↔3 seeds — só prova em runtime; gates `just be`/`just web` + e2e ao vivo (Passo 12d) são a rede. Aceito como blind spot conhecido de harden.

---

## Round 1 (autocrítica) — findings

O Architect já trazia uma seção "Riscos e questões em aberto" (8 itens) funcionando como
autocrítica densa; o Round 1 confirmou esses pontos contra o código real e acrescentou
uma finding de escopo de documentação.

### Round 1 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R1-W1 | `docs/design.md` (8 hits) e `docs/journeys-reservador-feijoada.yaml` (9 hits) descrevem o modelo **pré-AD-027** (`mode`/`adults`/`children`, meia-entrada condicional a modo presencial) — já superseded por `reservas-modos`. O Passo 13 original mandava "verificar... baixo risco", ambíguo: um field-rename cego maquiaria doc stale e induziria a erro. | tasks.md Passo 13b (não fazer rename cego; no máximo nota de staleness; re-rotular o modelo é trabalho separado) |

### Round 1 — confirmações do código (sem ação)

- Backend bate 1:1 com o spec: `Evento`/payloads (types.go), `eventoData`/`snapToEvento`/validação/`pickInt`/PATCH (service.go), `aPagar` switch com `/2` + comentário stale (reserva_service.go).
- Frontend: 3 `+page.svelte` (novo/[id]/lista), `types.ts`, `api.ts`, `api.test.ts` — todos referenciam os campos antigos como o spec descreve.
- Ordem de categoria em `ReservaItemsEditor.svelte` (adulto→infantil→pote→takeout-completo) confirma a ordem nova do form.
- BR-ALM-EVT-021/022/003 (eventos.md) e RSV-009 (reservas.md) são as docs canônicas atuais — alvos corretos do Passo 13.
- `app.html` "match" de grep era falso-positivo (`preconnect`) — não toca preços.

### Round 1 Riscos reconhecidos (mantidos)

- Mensagem de erro genérica `"preço deve ser maior que zero"` (não diz qual preço) — consistente com hoje; mantido.
- Novo AD deve ser cirúrgico: supersede **só** o bullet de pricing do AD-027; preserva dine-in/takeout estrutural e `float64`/peso 0.5.

---

## Veredito

**Aprovado para `sdd-codificador`.** Round 1 confirmou a base e estreitou o escopo de docs stale
(R1-W1). Round 2 achou 2 blockers reais de verification (R2-B1 teste de floor secundário;
R2-B2 divergência de fiação de capacidade) + 1 warning de execução (R2-W1 assert novo) —
todos aplicados. O risco nº1 (dessincronia de chave Firestore) está bem mapeado; os gates
de build e o e2e ao vivo são a salvaguarda de runtime.
