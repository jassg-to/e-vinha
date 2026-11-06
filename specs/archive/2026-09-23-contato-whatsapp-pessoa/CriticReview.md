# Critic Review: Contato de Pessoa e links de WhatsApp por username

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica.
> Round 2 = fresh-eyes adversarial por agente independente.

## Round 2 (fresh-eyes) — findings

Agente independente (`general-purpose`, opus, contexto zero), 2026-09-22. Leu os cinco arquivos do spec, as convenções, o STATE.md, a memória e ~25 arquivos de código. Achou **2 blockers, 5 warnings e 7 notes** que a Round 1 não pegou. Todos foram verificados contra o código antes de aplicar e todos confirmaram. O B2 era decisão de produto e foi levado à Liz.

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-B1 | **O fluxo 1 do smoke era impossível.** `/membros/pessoas` usa `PessoaPicker allowCreate={false}` (l. 143-148) e não monta link nenhum. As telas de Membros exibem o contato como texto. E `membros-secretario` não tem `roles.almoco` nem `roles.atendimento`, os papéis que alcançam as telas que montam link. | Architect §Smoke, happy-paths 1 e 2 reescritos: fluxo 1 como `almoco`, criando a Pessoa pela reserva e asserindo o `href` na lista de Reservas. Matriz ganhou a linha `/almoco/eventos/<id>/reservas`. tasks Passo 27 |
| R2-B2 | **O Passo 13b somado à escada do importador espelharia o telefone de filiação no contato aberto.** `precedenciaOrigem{"membros":0}` (`identidade.go:45`) já faz o telefone ONCA virar `pessoas.contact`. Com o 13b, o mesmo valor iria também para `membros.telefone`, e a restrição seria teatro (`Analyst.md:136`). | **Decisão da Liz (2026-09-23): 13b + separar no importador.** Architect **D6** nova; tabela de arquivos (`identidade.go`, `executar.go`); lock `executar.go` 1↔13b; tasks Passo 13b reescrito, deixando de ser condicional; Passo 31 ganha o AD |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-W1 | Dois campos que editam o contato fora do picker tinham rótulo "Telefone" e `inputmode="tel"`: `VinculoPessoaControl.svelte:288-292` e `agendamentos/+page.svelte:904-908`. No celular abre o teclado numérico, e aí não dá para digitar username. | tasks Passo 22b |
| R2-W2 | `atendimento.InscricaoView.Telefone` (`json:"telefone"`, `servicos_types.go:171`) é o contato da Pessoa por join e escapava do rename e do `grep -w phone`. O wire teria `telefone` aberto no Atendimento e `telefone` restrito em Membros. | Architect D1 (inventário) + tabela de arquivos; tasks Passos 1 e 2 |
| R2-W3 | Os `vi.mock` de `searchPessoasByTelefone` em 7 arquivos de teste virariam no-op silencioso: o factory é objeto literal sem checagem de tipo, e o `TypeError` seria engolido pelo `catch` do picker. | tasks Passos 21 e 22 |
| R2-W4 | O Done do Passo 26 ("voluntario não vê o campo") podia ser lido como esconder o input na criação, o que contradiz o `Analyst.md:88` e o contrato §4. | tasks Passo 26 (input visível a todos na criação) |
| R2-W5 | O `title="Abrir no WhatsApp"` é fixo no Caixa (l. 942) e nas Reservas (l. 296). Depois da troca para `contactLink`, um contato `ig:` sairia rotulado como WhatsApp. | tasks Passos 23 e 24 |

### Round 2 Notes

- **R2-N1 (aplicada):** as seeds de e2e gravam `phone` via REST (`global-setup.ts:127,249`, `vinculo.test.ts:99`). Foram acrescentadas ao inventário do D1 e ao Passo 2.
- **R2-N2 (aplicada):** `DeleteMembro` é 204 sem corpo, então os caminhos com corpo são **cinco**, não seis. Corrigido no Passo 13.
- **R2-N3 (aplicada):** `RegistrarRenovacao`/`UpdateMembro` regravam via `MembroData`. O Passo 13 ganhou o teste "renovação preserva `telefone`".
- **R2-N4 (aplicada):** vocabulário antigo que sobrava: `journeys-reservador-feijoada.yaml:65`, o cabeçalho `folha-takeout:95`, o param `?telefone=` do prefill Recepção→Agendamentos. Entraram nos Passos 2, 22b e 30b.
- **R2-N5 (aplicada):** o script `npm run test-web` não existe e foi trocado por `just test-web`.
- **R2-N6 (aplicada):** o Architect afirmava que o único `onSnapshot` era em `users/{uid}`, mas existe `stores/pessoaDoc.ts` (AD-030). Não tem impacto, porque só lê `name`/`roles`. Texto corrigido.
- **R2-N7 (aplicada):** o smoke usa valores distintos para contato e telefone de filiação, por causa do L-006.

### Round 2 sobrescreveu Round 1

- **R1-W6 → R2-B2.** A Round 1 propôs o Passo 13b como pass-through de uma linha, condicional à Liz. A Round 2 mostrou que, sozinho, ele recriaria o espelhamento que o `Analyst.md` proíbe. Estado final: 13b virou a D6, com a separação no importador, decidida pela Liz.

### Round 2 Riscos residuais (não verificáveis offline)

- O formato `wa.me/<username>` ainda depende da validação empírica herdada da Fase 1, que continua no gate final do `tasks.md`.
- Não se sabe quantos contatos com `@` existem nas planilhas. É o Passo 31c.
- Associados que só aparecem na planilha de Membros vão nascer com contato vazio (consequência aceita da D6). Se forem muitos, a Liz pode querer uma passada de preenchimento depois do import.

---

## Round 1 (autocrítica) — findings

Rodada em 2026-09-22, com verificação contra o código (não só leitura do spec). **3 blockers, 12 warnings, 3 notes.** Veredito: **Precisa revisão → revisado**. Todos os blockers e warnings aplicados; a W6 foi depois absorvida pela R2-B2 (ver acima).

### 🔴 Blockers (aplicados)

| ID | Lente | Finding | Aplicado em |
|----|-------|---------|-------------|
| R1-B1 | Integridade de dado | `pessoasmerge.Merge` regrava a `Pessoa` alvo **inteira** com `tx.Set(PessoaData(target))` (`service.go:883`), a partir do leitor local `snapToPessoa` (`service.go:59`) que só lê os campos que lista, e recalcula só `phoneKey` inline com `CanonPhone` (`:864-869`). Resultado sem correção: **toda mesclagem apaga a `usernameKey` do alvo**, e escolher o contato do lado `duplicate` nunca gera a chave certa. R5 do Architect pediu esta auditoria mas o plano não a fez. | Architect D3 (*Derivação única, exportada*) + tabela de arquivos (`pessoasmerge/service.go`); tasks Passos 4, 7, 15, 16 |
| R1-B2 | Contrato / caller esquecido | `admin/vinculo_service.go:69-78` constrói `MergePessoasPayload` (todos os seletores `OrigemTarget`) e **não estava no inventário**. O rename `Phone`→`Contact` o compilador pega; o seletor novo `TelefoneMembro` **não** — fica `""`, `resolveOrigem` devolve 400, e `VincularLogin` quebra em runtime quando ambos os lados têm `Membro`. | Architect contrato §6 + tabela de arquivos (`admin/vinculo_service.go`); tasks Passos 1, 15, 16 |
| R1-B3 | Consistência Go × TS | A mitigação do R1 (tabela de vetores `entrada → classificação` idêntica nos dois lados) era inconsistente com o código: `CanonPhone` (Go) exige `+` e não infere país (`e164Re = ^\+[1-9]\d{7,14}$`), `guessE164` (TS) infere. `4165551234` seria "telefone" num lado e nada no outro. E o critério "só dígitos ou começa com `+`" excluía `(416) 555-1234`, que hoje vira link. | Architect D2 (*Contrato de classificação* — telefone por **forma**, tabela de 5 ramos, tabela assere só o **tipo**); tasks Passos 4, 5, 19, 20 |

### 🟡 Warnings (aplicados)

| ID | Lente | Finding | Aplicado em |
|----|-------|---------|-------------|
| R1-W1 | pt-BR / UI | Rótulos fora do plano: o default do `PessoaPicker` é `"Número de telefone ou @instagram"`, e dois callers (`VinculoPessoaControl:214`, `agendamentos:858`) passam `"Telefone ou @instagram"` — depois da feature isso é **instrução errada** ao operador. Quatro outros callers dizem "Contato (telefone)". `MergePessoasPanel` e as telas de Membros chamam o contato da Pessoa de "Telefone" — exatamente o rótulo que o campo restrito novo vai querer usar (o D1 na UI). Props `phone`/`phoneLabel` do picker renomeadas para `contact`/`contactLabel`. | Architect tabela de arquivos (frontend); tasks Passos 2, 22, 22b, 25, 26 |
| R1-W2 | Fluxo de busca | `PessoaPicker.runSearchTelefone` chama `api.searchPessoasByTelefone(guessE164(raw))`. O plano mudava o parâmetro da API mas não dizia que a função cliente e o picker precisam mandar o username cru. | tasks Passos 21, 22 |
| R1-W3 | e2e existente | `e2e/membros.test.ts:233` asserta `getByText("Telefone:")` **visível ao `voluntario`** (é o contato da Pessoa). Com os rótulos novos quebra; e se o campo restrito usasse "Telefone:", a asserção passaria a afirmar o contrário da regra. | tasks Passo 27; rótulo `"Telefone (filiação)"` no Passo 26 |
| R1-W4 | Critério de parada | `grep '"phone"'` não pega fixtures TS `phone: ""` (6 arquivos de teste) nem `.phone`/`bind:phone`. E o gate do Passo 1 era `just be`, que **pula** os `*_integration_test.go` onde vivem os literais `"phone"` de seed (7 pacotes) — sairia verde com a suíte quebrada. | Architect R9 camada 1; tasks Passos 1, 2, 3 e gate final (`grep -rnw 'phone'` + `just test-emu`) |
| R1-W5 | Docs | Três documentos que o spec não listava contradizem a regra nova: `docs/design.md` D27 ("`@` → Instagram") + modelo com `phone`; `journeys-reservador-af.yaml` (`?telefone=`, `@handle`→Instagram); `journeys-atendente-af.yaml:76`. | Architect tabela de documentação; tasks Passo 30b |
| R1-W6 | Escopo / objetivo 2 *(sobrescrito por R2-B2)* | O importador lê o telefone da planilha de Membros (`MembroCru.Telefone`) mas `escreverMembros` (`executar.go:750`) não o passa ao `CreateMembroPayload`. Sem isso, **todo associado importado nasce com telefone de filiação "não informado"** no lançamento, e o objetivo 2 do `Analyst.md` fica no papel. Mudança de uma linha, mas toca outra feature e é decisão de produto. | tasks Passo 13b **condicional à Liz**; Architect tabela de arquivos |
| R1-W7 | Sequenciamento | R10 ficou aberto. O código do importador está commitado (`2c67f6d`); o que resta ali é verificação ao vivo. | Architect *Questões em aberto* (R10 resolvido); tasks Passo 1 |
| R1-W8 | Estratégia de teste | Passos 3, 10 e 13 pediam "sem emulator" para coisas que exigem I/O real (round-trip, busca acha registro, 3 estados do PATCH). `testing.md` §1/§3: unit com cliente `nil`, integration em arquivo separado. | tasks Passos 3, 10, 13, 16 |
| R1-W9 | Consistência interna | R9 citava "smoke e2e (Passo 24)" e R4 "o Passo 19" — nos `tasks.md` são 27 e 22. | Architect R4, R9 |
| R1-W10 | Rollout | R6 (ruptura do `@`) não tinha passo algum; o banco está limpo, mas o importador vai trazer `@` das planilhas digitados com intenção de Instagram. | tasks Passo 31c; Architect *Questões em aberto* |
| R1-W11 | Ambiguidade | "Caixa" não estava definida: o Architect normalizava `@Maria.Silva`→`maria.silva`, mas o `Analyst.md` diz que `Maria Silva`/maiúscula pelado é texto livre, e a busca precisa ignorar caixa. Regra explícita: caixa baixada no ramo `@` e na busca; ramo pelado case-sensitive. | Architect D2 (*Caixa — regra explícita*); tasks Passos 5, 8, 10 |
| R1-W12 | Ambiguidade | Handle de `ig:` não tinha gramática (`ig:  ` / `ig:@x` / `ig:com espaço`). | Architect D2 tabela, ramo 1 |

### 🟢 Notes

- **R1-N1 (aplicada)** — o comentário do tipo `membros.Membro` ("Identidade (nome, telefone, apelidos) NÃO é espelhada aqui") passa a contradizer o campo novo logo abaixo. Passo 11 reescreve.
- **R1-N2 (aplicada)** — "`contato.go` em pacote próprio dentro de `pessoas`" → é arquivo novo no pacote `pessoas`.
- **R1-N3 (reconhecida, não aplicada)** — `AD-038` é citado como precedente de "single-field, sem composite"; o precedente literal para `pessoas` é a entrada do `catalogo-pessoas` no STATE.md (l. 432, "mesma lógica de AD-038"). Citação indireta mas correta; não muda nada.

### Decisões do Architect que a Round 1 confirmou

- **R1 (tabela replicada vs JSON):** replicada. Padrão cross-linguagem novo não se paga.
- **R3 (falso-positivo `recado`):** aceito, como o `Analyst.md` já aceitou.
- **D1 (rename `phone`→`contact`):** premissa de banco descartável confirmada pela memória do projeto (lançamento com banco limpo; migração para o catálogo é pré-condição do lançamento).
- `firestore.rules` / `firestore.indexes.json` intocados: confirmado — as duas buscas novas são igualdade em campo único.
- Gates de papel, `toView` como ponto único de filtro, `json.RawMessage` para o PATCH e early-return de `UpdateMembro` (`service.go:641`): conferidos no código.

### Veredito Round 1

**Precisa revisão → revisado.** Os três blockers eram furos de verdade no código-alvo (dois deles só apareceriam em runtime). Depois das correções, o plano está coerente para a Round 2.
