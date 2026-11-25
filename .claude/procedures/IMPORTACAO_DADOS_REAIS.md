# IMPORTAÇÃO DE DADOS REAIS 2026 — Almoço · Atendimento Fraterno · Membros

> Runbook [MANUAL] — carga histórica de dados reais do Google Sheets →
> Firestore, **por fonte**, pelo importador de linha de comando
> (`cmd/importar`).
> Spec: `specs/archive/2026-09-05-importacao-dados-reais-2026/` (Analyst.md o quê, Architect.md como)
> + `specs/archive/2026-09-27-importador-fonte-google-sheets/` (migração da fonte de `.xlsx` para
> planilha viva, AD-058/AD-059) + `specs/archive/2026-10-06-import-modular-por-fonte/` (carga por
> fonte, com recarga, AD-066 a AD-070).
> **Produção acontece uma vez por fonte, no lançamento de cada módulo, e em
> cada recarga** — cada execução recarrega SÓ o módulo da fonte escolhida
> (§1) — e custa seis barreiras — ver §7.
>
> ⚠️ **Dado pessoal real sai da máquina em TODA execução, inclusive `--simular`
> contra o emulador.** Desde a migração para fonte Google Sheets, não existe
> mais caminho 100% offline: a fonte é a planilha viva, e lê-la significa
> nome/telefone/e-mail de gente real atravessando a rede — mesmo quando o
> destino da escrita é só o emulador local. Isto valia só a partir do
> `--nuvem` antes desta migração; agora vale sempre.

---

## 1. Por que a ferramenta existe, e os três destinos

O objetivo é ver como o sistema **real** reage a dado **real**: quantas linhas de
2026 cada regra de negócio recusaria, com que motivo, e o que sobra depois de
resolver identidade entre três planilhas que não concordam entre si. A
ferramenta entra pela mesma camada de services que a API usa — não há um
segundo caminho de validação para divergir em silêncio.

Três destinos, nunca por dado de ambiente — sempre por qual flag foi usada:

| Destino | Flag | Uso |
|---|---|---|
| Emulador | _(nenhuma)_ | Dia a dia — todo o ensaio acontece aqui primeiro |
| `test-evinha` na nuvem | `--nuvem` | Raro — validar contra o Firestore real de teste |
| **Produção** (`evinha-6fc89`) | `--producao` | **Uma vez por fonte, no lançamento de cada módulo, e em cada recarga.** Seis barreiras (§7) |

Toda execução é de **uma fonte só** (`--fonte almoco\|atendimento\|membros`,
obrigatória) — não existe mais o modo "as três juntas".

**A garantia que a operadora precisa carregar na cabeça mudou (import-modular-por-fonte):**
a ferramenta **apaga e reescreve só o módulo da fonte escolhida**; **nunca
apaga pessoa** (o catálogo de `pessoas` só cresce ou liga, nunca é resetado);
**nunca toca outro módulo** (o executor de uma fonte não tem nem como
referenciar o service de outro). Em compensação, **recarregar um módulo já
lançado apaga o que foi registrado nele pelo app** desde o lançamento —
reservas, agendamentos, passes, membros criados pela dona ou por voluntários
pelo painel, tudo isso some no reset que precede a reescrita. **No Almoço**,
como só a primeira aba da planilha é importada (§3, AD-071), a recarga deixa
**um** evento no destino — os eventos das cargas anteriores somem, mesmo que
continuem na planilha. Isto é uma
mudança de garantia em relação à versão anterior deste runbook (que só
permitia banco vazio) — ver a nota cruzada com AD-052 em `specs/STATE.md`.

O que cada fonte apaga (Architect.md §D2 — sempre a coleção inteira do
módulo, nunca uma linha por vez):

| Fonte | Coleções apagadas |
|---|---|
| `almoco` | `eventos`, e as subcoleções `reservas`/`produtos` de TODO evento (via collection group — inclusive um evento cujo pai já não existe) |
| `atendimento` | `agendamentos`, `passes`, **e também** `prescricoes`, `inscricoesServicoMensal`, `servicosMensais` — não só as duas que o importador escreve: as outras três referenciam agendamentos ou dependem de inscrições, e ficariam órfãs ou mentirosas se sobrevivessem ao reset |
| `membros` | `membros` |

**Nenhuma fonte apaga `pessoas`, `users`, `audit`, `importacoes` ou
`importacaoControle`.**

---

## 2. Pré-requisitos

- `mise install` — runtimes pinados (Go, Node, Java para o emulador).
- `just setup` — o `lefthook install` aí dentro é o que instala o gate de
  commit contra planilha (`scripts/no-planilhas.mjs`); sem ele, um clone novo
  é indistinguível de um com o gate — `L-013`.
- Emulador de pé para os dois primeiros destinos: `just emulators` (outro
  terminal).
- **Credencial de leitura das planilhas**: uma service account dedicada
  (projeto GCP próprio, diferente de `evinha-6fc89`/`test-evinha`), com
  Sheets API habilitada e escopo `spreadsheets.readonly`, apontada por
  `EVINHA_CREDENCIAL_GOOGLE_SHEETS=/caminho/para/credencial-leitura.json`
  — fora do repositório e fora de `dados-reais/`. Exigida em **toda**
  execução, inclusive `--simular` contra o emulador (§Achado central,
  Analyst.md).
- **As três planilhas compartilhadas, como Leitor, com o `client_email`**
  dessa service account (aparece na mensagem de erro se faltar, HTTP 403).
- **Rede** — sem ela não há leitura possível; não existe mais caminho offline
  (§Topo).
- `dados-reais/fontes.json` preenchido (§3).

---

## 3. Preparar `fontes.json`

`dados-reais/` deixou de guardar planilha nenhuma — ela guarda só o
**apontador** para as três planilhas vivas, mais os relatórios:

```
dados-reais/
├── LEIA-ME.md          (já existe — não editar a estrutura dele)
├── fontes.json          (você cria — ver o modelo abaixo)
└── relatorios/          (gerado pelo importador)
```

Modelo de `fontes.json` — **não existe arquivo de exemplo versionado**
(`fontes.exemplo.json` seria uma regra de negação dentro de `/dados-reais/`,
que o `.gitignore` proíbe explicitamente — "uma exceção mal escrita é como um
arquivo de dado pessoal escapa"). O modelo vive só aqui, em texto:

```json
{
  "almoco":      "https://docs.google.com/spreadsheets/d/<ID>/edit#gid=0",
  "atendimento": "https://docs.google.com/spreadsheets/d/<ID>/edit",
  "membros":     "https://docs.google.com/spreadsheets/d/<ID>/edit"
}
```

Cole o **link inteiro** copiado do browser — o `#gid=` é ignorado
deliberadamente (é acidente de navegação, não configuração). **Só a chave da
fonte escolhida em `--fonte` é obrigatória.** As outras duas são opcionais —
mantenha o arquivo com as três chaves, como sempre, sem que a ausência de uma
fonte bloqueie a carga das outras; se uma chave opcional estiver presente,
ela ainda é validada (não pode estar vazia). Chave desconhecida continua
sendo recusa, sempre, nomeando qual, sem ecoar o link.

Toda a pasta cai na camada 1 do `.gitignore`, e `fontes.json` ganhou também
uma camada 3 nomeada (a camada 2, de extensão de planilha, não alcança
`.json`) — nada aqui vira commit por acidente, e o gate do lefthook
(`scripts/no-planilhas.mjs`) recusa mesmo um `git add -f`.

**Almoço: só a PRIMEIRA ABA VISÍVEL é importada (AD-071, 2026-09-27).** O
importador lê uma aba só da planilha do Almoço — a primeira da esquerda na
barra de abas, **ignorando abas ocultas** (o que a operadora vê à esquerda é
o que entra). As outras abas (eventos anteriores, cópias para imprimir o
cronograma) nem são baixadas. Não há lista de nomes: essa aba precisa passar
por duas checagens de conteúdo — (1) A1 tem uma célula de data de verdade
(SERIAL — texto tipo "31 de maio" não é aceito) do ano da carga
(`anoCarga2026`), E (2) a célula **T4** contém exatamente `Notas`
(comparação exata, sensível a maiúsculas). **Se qualquer uma falhar, a carga
para com erro** (antes de escrever qualquer coisa, inclusive no
`--simular`), nomeando a aba e qual checagem falhou — A1 sem data, A1 com
data de outro ano, ou T4 sem "Notas". O importador **não** procura outra aba
"boa": o conserto é **mover a aba do evento para a primeira posição** (ou
corrigir A1/T4; ou, se for data de outro ano, atualizar `anoCarga2026`). Se
todas as abas estiverem ocultas, o erro diz que a planilha não tem nenhuma
aba visível.

**Consequência que precisa estar na cabeça:** uma carga do Almoço cria
**exatamente um** evento. Como toda carga reseta o módulo (§1), o destino
nunca tem mais de um evento vindo do importador, e **uma recarga apaga o
evento da carga anterior** — os meses anteriores que ainda estão na
planilha não chegam ao destino, nem reordenando as abas uma a uma
(decisão da dona, AD-071/R13).

**Conferência feita antes de atualizar o importador:** um `--simular` feito
com o binário anterior a AD-071 (que lia todas as abas) é recusado na
execução real com "a planilha mudou desde o ensaio" — o hash do Almoço agora
cobre só a primeira aba. A planilha não mudou, mudou o leitor. O conserto é
**reensaiar depois de atualizar o binário**.

`anoCarga2026`/`capacidadePadrao2026` continuam hardcoded (AD-053): uma
carga futura com ano ou capacidade diferentes ainda exige editar essas duas
constantes e recompilar.
**Atendimento e Membros não mudaram**: continuam com lista fixa de nomes
esperados (`GuardaDeAbas`) — aba a mais ou a menos nessas duas fontes ainda
é recusa nomeada, com o conserto de editar a constante e recompilar.

---

## 4. Ensaiar

```bash
just importar --fonte membros --simular
```

Lê a fonte escolhida (Google Sheets), resolve identidade contra o catálogo
de `pessoas` atual, e **não escreve nada** — nem o doc de `importacoes`, nem
a trava. Diferente da versão anterior deste runbook, `--simular` **sempre**
emite a conferência (`dados-reais/relatorios/conferencia-<fonte>-<ts>.json`
+ `.md` legível ao lado), em **qualquer** destino — não só em produção. É o
jeito de ensaiar o fluxo de decisões no emulador e em `test-evinha` sem
pressa.

Ler os DOIS arquivos antes de seguir para o passo 5:

1. O relatório (`dados-reais/relatorios/importacao-<ts>.md`) — inteiro.
2. O `.md` da conferência — a lista de itens (`C-001`, `C-002`, ...), cada um
   com o **nome** dos dois lados ("planilha" e "existente", a única exceção a
   "coordenada, nunca conteúdo" — Q4i). Para cada item que não deveria ficar
   `pendente`, editar o campo `decisao` no `.json` (não no `.md`, que é só
   leitura) para `"aprovar"` (liga à existente) ou `"recusar"` (são pessoas
   diferentes). O `.json` também amarra a identidade da conferência a ele
   mesmo — qualquer edição fora de `decisao` é detectada e recusada na hora
   de usar `--conferido`.

**O desafio impresso no `.md` da conferência é uma prévia**, calculada com
as decisões PADRÃO (tudo pendente) — o `.md` diz isso explicitamente. Cada
aprovação muda o número de "pessoas novas". O texto que a execução real
pede para digitar de volta é **recalculado depois das decisões aplicadas**
(§7.3/§7.5) — nunca o texto deste arquivo.

**O custo de rodar de novo não é mais zero, mas é irrelevante nesta ordem de
grandeza:** 2 requisições à Sheets API por invocação (1 de metadado + 1 de
leitura em bloco — desde a carga por fonte, só a fonte pedida é buscada),
contra uma quota de 300/min por projeto — dez rodadas seguidas do ensaio
gastam 20. Em troca, **cada rodada lê a planilha de agora**: corrigiu um
dado na planilha, roda de novo, pronto — não há mais passo de re-exportar.

---

## 5. Rodar contra o emulador

```bash
EVINHA_CREDENCIAL_GOOGLE_SHEETS=/caminho/para/credencial-leitura.json \
  just importar --fonte membros --guardas-de-data=suspender
```

```powershell
# PowerShell 7 — $env: vale para a sessão inteira; o sub-shell (`pwsh`, com o profile, para o mise ficar no PATH) isola a credencial
pwsh
$env:EVINHA_CREDENCIAL_GOOGLE_SHEETS = 'C:\caminho\para\credencial-leitura.json'
just importar --fonte membros --guardas-de-data=suspender
exit
```

`--guardas-de-data=suspender` é **necessária** com os dados de 2026: os
eventos e sessões já passaram, e sem ela a carga aborta no primeiro evento
("a data do evento não pode estar no passado"). A forma coletiva só vale
fora de produção — em `--producao` cada guarda é suspensa pelo nome (§7).
O relatório lista em "Guardas de data suspensas" quantas linhas cada guarda
teria recusado.

`--simular` **não** substitui esta rodada para conferir contagens: ele para
antes da escrita e só mostra a PRÉVIA na conferência. Os registros do módulo
só aparecem na carga real.

**`--conferido` é opcional nos destinos de teste** (emulador e `test-evinha`):
sem ele, a carga roda com todas as decisões `pendente` — o comportamento de
sempre. Com ele (`--conferido dados-reais/relatorios/conferencia-<fonte>-<ts>.json`),
as mesmas checagens da Barreira 3 de produção rodam aqui também, só que sem
a janela de tempo — é o jeito de ensaiar o fluxo de aprovação/recusa sem
pressa antes de fazer o mesmo em produção.

**Recarregar a mesma fonte não exige mais banco vazio nem reset entre
cargas** (§8) — é o uso normal: corrigiu algo na planilha, roda de novo. A
recarga repete as aprovações da carga anterior automaticamente (desempate
por procedência, Architect.md §D5): quem foi ligado ou criado na carga
anterior é reconhecido de novo, sem pessoa duplicada e sem re-perguntar,
mesmo numa recarga sem `--conferido`. Para mudar uma decisão anterior,
aprovar ou recusar outro par explicitamente na conferência nova.

**Trava.** Uma execução real (sem `--simular`) segura uma trava única
(`importacaoControle/trava`) enquanto roda — uma segunda execução
concorrente, de qualquer fonte, recusa nomeando quem já está rodando. Se uma
execução morre no meio (Ctrl+C, máquina desligada), a trava fica presa: a
mensagem de recusa nomeia o `execucaoId`. Ver §7.6c.

Números da rodada real de 2026-09-23 contra as planilhas vivas (para
conferir que a carga "parece certa", não como verdade absoluta — a planilha
viva cresce entre uma carga e outra; **de antes da carga por fonte** — as
três fontes rodaram juntas naquela rodada, então some as três se for
comparar com uma carga de hoje, que é sempre de uma fonte só): 6 eventos
(**de antes de AD-071** — hoje o Almoço importa só a primeira aba, então uma
carga real do Almoço dá `eventos: 1`, e as reservas são só as dessa aba),
~528 pessoas, ~292 reservas (idem — eram as das 6 abas), ~185 agendamentos, 54 membros, 35 renovações,
**~1190 passes** (= soma da linha 2 da aba "Passe 2026" coluna a coluna — a
célula TOTAL da planilha mostrava 1187 e não bate; passes = 0 é bug, não
dado), 2 recusas por `Canc`, 0 linhas de template puladas, ~51 `Aviso`s de
slot forçado `18:10` (linhas do AF sem horário reconhecível, AD-055 — aviso,
não recusa). Quantidade fracionária `.5` não é mais recusa desde AD-056
(vira infantil).

**Mês da "Passe 2026".** Célula de mês vazia na linha 1 herda o mês da última
célula preenchida à esquerda (é o formato real: "January" em C1, D1 vazia).
Texto de mês NÃO vazio e não reconhecido (ex.: "Sept") **não** herda o mês
anterior: a coluna (e as vazias seguintes, até o próximo mês reconhecido) que
tem dia na linha 3 e marcação "1" vira **Recusa** na coordenada da célula de
mês ("mês não reconhecido (ou ausente) na coluna — não foi possível datar o
passe"), sem gerar passes; as demais colunas seguem. Mesma regra para coluna
com dia antes de qualquer mês. Com a planilha atual (meses em inglês +
coluna TOTAL sem dia) nada muda: ~1190 passes, mesmas 2 recusas de AF.

Os números de `eventos`/`reservas` valem para a **carga real**. No
`--simular`, `Contagens` só tem `pessoas` — a aba do Almoço que seria
importada aparece como a linha `aviso: almoco: aba "<nome>" aceita como
evento de <data>` (exatamente uma).

**Recusa não é falha — é o achado que esta feature existe para produzir.**

---

## 6. Rodar contra `test-evinha` na nuvem

Comando **cru**, não `just` — o `export` global do `justfile` injeta
`FIRESTORE_EMULATOR_HOST`, e `--nuvem` exige a var **ausente**:

```bash
cd backend
env -u FIRESTORE_EMULATOR_HOST -u FIREBASE_AUTH_EMULATOR_HOST \
EVINHA_CREDENCIAL_GOOGLE_SHEETS=/caminho/para/credencial-leitura.json \
  go run ./cmd/importar --raiz .. --fonte membros --nuvem
```

```powershell
# PowerShell 7 — no PowerShell `$env:` e `Remove-Item Env:` valem para a SESSÃO inteira,
# não só para o comando (ao contrário do `env -u ... VAR=x cmd` do bash). Rode dentro de um
# sub-shell descartável: ao dar `exit`, as vars (credencial e remoção das de emulador) somem
# junto. Se rodar na sessão principal, reabra o terminal depois — não deixe a credencial
# nem o ambiente "sem emulador" para o próximo `go run`/`just`.
pwsh
Remove-Item Env:FIRESTORE_EMULATOR_HOST, Env:FIREBASE_AUTH_EMULATOR_HOST -ErrorAction SilentlyContinue
$env:EVINHA_CREDENCIAL_GOOGLE_SHEETS = 'C:\caminho\para\credencial-leitura.json'
cd backend
go run ./cmd/importar --raiz .. --fonte membros --nuvem
exit
```

A ferramenta pede a frase de confirmação exata: `subir dados reais para
test-evinha`. O destino de **escrita** muda para a nuvem aqui — mas a
**leitura** já era rede, em qualquer destino (§Topo). Confirmar que subir
para `test-evinha` é mesmo necessário antes de digitar a frase.

---

## 7. Rodar contra PRODUÇÃO

> **Seção no formato de `DATA_RESET_P5.md`** — é o runbook do repositório para
> operação destrutiva/irreversível em prod. **Interromper no meio custa um
> reset completo de produção** (`DATA_RESET_P5.md`) — não há retomada
> (Architect.md §R6). Ler a seção inteira antes de digitar o primeiro comando.

### 7.1 · Pré-requisitos de autorização

- **Decisão da dona no momento da execução** — nunca por inferência de que "já
  é hora". A mesma disciplina de `DATA_RESET_P5.md` §Pré-requisitos.
- Confirmar que ninguém está usando o sistema (produção ainda não foi
  lançada publicamente neste ponto — mas confirmar de qualquer jeito).

### 7.2 · Pré-requisitos técnicos

- Credencial de service account com escrita em `evinha-6fc89`, **fora do
  repositório e fora de `dados-reais/`**, apontada por
  `EVINHA_CREDENCIAL_PRODUCAO=/caminho/para/credencial.json`.
- **As duas credenciais (leitura e produção) são arquivos DIFERENTES, de
  projetos GCP diferentes.** Apontar as duas para o mesmo arquivo é
  **recusado pelo importador** (comparação por caminho absoluto, com
  symlinks resolvidos) — se fossem a mesma, a credencial de produção
  passaria a estar presente em toda execução de ensaio, e a Barreira 2
  deixaria de significar alguma coisa.
- `FIRESTORE_EMULATOR_HOST` **removida** do ambiente (`unset` /
  `env -u` / `Remove-Item Env:FIRESTORE_EMULATOR_HOST` no PowerShell / novo shell) — se estiver setada, a Barreira 1 recusa.
- Export do Firestore de produção feito, com a URI em mãos (para `--backup`).
  A ferramenta **registra** a URI no doc de `importacoes` mas **não a
  verifica** — o backup em si é responsabilidade de quem o roda. Bucket
  dedicado: `gs://evinha-6fc89-backups` (`northamerica-northeast2`, sem
  acesso público, criado em 2026-11-25):
  `gcloud firestore export gs://evinha-6fc89-backups/pre-recarga-<fonte>-<data> --project evinha-6fc89`
  — conferir `SUCCESSFUL` em `gcloud firestore operations describe <op>` antes de seguir.
- **`--conferido` é resolvido contra `--raiz`** (`resolverContraRaizCLI`,
  `cmd/importar/main.go`), não contra o diretório atual: com `--raiz ..`,
  o caminho é `dados-reais/relatorios/...` (sem `../`), ou absoluto.
- Credencial de produção: o ADC de usuário
  (`~/.config/gcloud/application_default_credentials.json`, tipo
  `authorized_user`, depois de `gcloud auth application-default login`)
  é aceito por `EVINHA_CREDENCIAL_PRODUCAO` — usado na recarga do Almoço de
  2026-11-25, sem criar chave de service account (as de deploy foram
  revogadas com o WIF).

### 7.3 · Passo 1 — conferência

```bash
cd backend
env -u FIRESTORE_EMULATOR_HOST -u FIREBASE_AUTH_EMULATOR_HOST \
EVINHA_CREDENCIAL_PRODUCAO=/caminho/para/credencial.json \
EVINHA_CREDENCIAL_GOOGLE_SHEETS=/caminho/para/credencial-leitura.json \
  go run ./cmd/importar --raiz .. --fonte membros --producao --simular
```

```powershell
# PowerShell 7 — sub-shell descartável (ver a nota no §6): `exit` ao final descarta as credenciais
pwsh
Remove-Item Env:FIRESTORE_EMULATOR_HOST, Env:FIREBASE_AUTH_EMULATOR_HOST -ErrorAction SilentlyContinue
$env:EVINHA_CREDENCIAL_PRODUCAO = 'C:\caminho\para\credencial.json'
$env:EVINHA_CREDENCIAL_GOOGLE_SHEETS = 'C:\caminho\para\credencial-leitura.json'
cd backend
go run ./cmd/importar --raiz .. --fonte membros --producao --simular
exit
```

Emite `dados-reais/relatorios/conferencia-<fonte>-<ts>.json` (+ `.md`
legível ao lado): destino, `sha256` **do conteúdo lido** da fonte (não mais
de bytes de arquivo — a âncora agora é o snapshot da planilha viva no
momento da leitura, AD-058), contagens previstas, política de guardas
efetiva, a lista de itens de conferência (com nome dos dois lados, Q4i) e o
desafio — que aqui é só **prévia**, com as decisões padrão (ver §4). O que a
operadora faz com isso: ler o `.md`, decidir cada item (§4), e editar
`decisao` no `.json`.

### 7.4 · Passo 2 — leitura humana, antes de qualquer escrita

Uma pessoa lê o relatório e o `.md` da conferência e responde:

- As contagens fazem sentido (ordem de grandeza, nada zerado por engano)?
- As recusas são as esperadas (§5)?
- Alguma guarda de data foi suspensa — e por quê? (Deveria ser rara e
  nomeada, nunca a forma coletiva — §7.6 Barreira 1/produção recusa
  `--guardas-de-data`.)
- Cada item de conferência foi decidido — `aprovar` ou `recusar`, nada ficou
  `pendente` por esquecimento? (Um item pendente na execução real também não
  é erro — só vira candidato registrado para `/pessoas/merge`, §7.7 — mas
  merece ter sido uma decisão, não um esquecimento.)
- Os candidatos a mesclagem foram olhados?

### 7.5 · Passo 3 — execução, dentro dos 120 minutos

```bash
cd backend
env -u FIRESTORE_EMULATOR_HOST -u FIREBASE_AUTH_EMULATOR_HOST \
EVINHA_CREDENCIAL_PRODUCAO=/caminho/para/credencial.json \
EVINHA_CREDENCIAL_GOOGLE_SHEETS=/caminho/para/credencial-leitura.json \
  go run ./cmd/importar --raiz .. --fonte membros --producao \
  --conferido dados-reais/relatorios/conferencia-membros-<ts>.json \
  --backup gs://evinha-6fc89-backups/<export> \
  [--guarda-de-data BR-XXX-NNN=suspender ...] \
  [--assumir-trava <execucaoId>]
```

```powershell
# PowerShell 7 — sub-shell descartável (ver a nota no §6); crase (`) é a continuação de linha
pwsh
Remove-Item Env:FIRESTORE_EMULATOR_HOST, Env:FIREBASE_AUTH_EMULATOR_HOST -ErrorAction SilentlyContinue
$env:EVINHA_CREDENCIAL_PRODUCAO = 'C:\caminho\para\credencial.json'
$env:EVINHA_CREDENCIAL_GOOGLE_SHEETS = 'C:\caminho\para\credencial-leitura.json'
cd backend
go run ./cmd/importar --raiz .. --fonte membros --producao `
  --conferido dados-reais/relatorios/conferencia-membros-<ts>.json `
  --backup gs://evinha-6fc89-backups/<export> `
  [--guarda-de-data BR-XXX-NNN=suspender ...] `
  [--assumir-trava <execucaoId>]
exit
```

**Não editar a planilha entre o Passo 1 e o Passo 3** — é disciplina, não
mecanismo (a leitura não é atômica entre a conferência e a execução real, P1
do risco aceito em AD-058). A execução real lê a fonte **de novo**, do zero
— se algo mudou, o hash diverge e a Barreira 3b recusa (o que é o
comportamento certo), mas o ideal é nem chegar lá.

**A janela da conferência é de 120 minutos** (dobrada de 60, Q-C — decisão
da dona, trade-off consciente: revisar uma conferência grande item a item
pode levar mais de uma hora, e perder a revisão por tempo obrigaria a
refazê-la do zero). O que ainda protege sozinho dentro dessa janela maior
(importador recompilado, política trocada, "esqueci que tinha essa
conferência") fica protegido por 2h em vez de 1h — mas **qualquer** mudança
real (planilha, catálogo de pessoas, módulo, última carga desta fonte) é
pega pela Barreira 3b **na hora**, não importa a idade da conferência. Em
particular: **um primeiro login de conta nova no meio invalida a
conferência** (cria uma pessoa nova, muda o catálogo) — a Barreira 3b
recusa nomeando "o catálogo de pessoas mudou".

A ferramenta imprime o resumo e pede o desafio de volta — **o texto que ela
imprime na hora**, já recalculado com as decisões aplicadas (não mais o do
`.md` da conferência, que era só prévia — §7.3). Formato: `recarregar
<fonte> em evinha-6fc89 · apagar <A> documentos · <P> pessoas novas`.
Comparação **exata**, sem espaço a mais nem a menos.

### 7.6 · O que fazer quando cada barreira aborta

Ordem em que executam de fato: **1 → 2 → 3a → trava → 5 → 6 → 3b → 4** — o
desafio é o **último** ato, depois de tudo o mais já ter passado (inclusive
a trava adquirida e o Plano recalculado sob ela).

| # | Barreira | Mensagem | Conserto |
|---|---|---|---|
| 1 | Ambiente coerente | `FIRESTORE_EMULATOR_HOST está setada` | `unset`/`env -u` (bash) ou `Remove-Item Env:FIRESTORE_EMULATOR_HOST, Env:FIREBASE_AUTH_EMULATOR_HOST` (PowerShell) nas duas vars de emulador; rodar num shell que não passou pelo `export` do justfile |
| 2 | Credencial deliberada | `EVINHA_CREDENCIAL_PRODUCAO ausente` ou "não é um arquivo legível" | Setar a var apontando para a credencial correta; a ferramenta nunca cai em ADC |
| 3a | Conferência revalidada (antes de abrir o destino) | destino errado / fonte errada / versão velha / vencida (>120min) / idade negativa / conteúdo lido divergente / política diferente | Rodar `--fonte ... --producao --simular` de novo sobre a planilha atual, com as mesmas flags `--guarda-de-data` que a execução real vai usar |
| trava | Execução em andamento | nomeia `execucaoId`, `fonte`, `iniciadaEm` da dona anterior | Esperar ela terminar, ou `--assumir-trava <execucaoId>` se souber que ela morreu — ver §7.6c |
| 5 | Sonda do alvo — em produção, **uma coleção de topo fora do conjunto conhecido** do importador não está vazia | nomeia a coleção | Um banco de produção com coleção desconhecida não é alvo desta ferramenta — não há flag de força. Investigar o que é essa coleção antes de qualquer coisa |
| 6 | `estadoAntes` | (não aborta sozinha — é registro, não recusa) | — |
| 3b | Plano recalculado sob a trava | nomeia **qual componente** mudou: "a planilha mudou" / "o catálogo de pessoas mudou desde o ensaio (pessoa criada, mesclada ou editada)" / "o módulo tem N documentos agora, o ensaio viu M" / "a última carga desta fonte mudou desde o ensaio" / "o importador mudou desde o ensaio" | Rodar o ensaio de novo — nos quatro casos |
| — | Decisões inválidas | valor de decisão fora do conjunto / item do Plano ausente no arquivo / item no arquivo que não existe no Plano / código↔id trocados | Rodar o ensaio de novo — o `.json` editado à mão perdeu a amarração com o Plano |
| — | Duas existentes | "as aprovações C-004 e C-009 ligariam duas pessoas que já existem — isso é mesclagem" | Mesclar as duas em `/pessoas/merge` primeiro, depois rodar o ensaio de novo |
| 4 | Desafio digitado | "desafio incorreto" | Ler o resumo de novo, com atenção — não existe flag que substitua a digitação |

### 7.6b · Falhas de LEITURA — a classe de falha que a operadora nunca viu antes

Nova desde a migração para fonte Google Sheets: qualquer uma destas aborta
**antes** de qualquer escrita, com o banco intocado (nenhuma tem retry
automático — rodar de novo é o próprio conserto, sem custo de estado
parcial).

| Classe | Gatilho | O que a mensagem diz | Conserto |
|---|---|---|---|
| Configuração | `fontes.json` ausente/inválido/incompleto | qual chave faltou ou está errada | Conferir/recriar `fontes.json` (§3) |
| Credencial ausente | `EVINHA_CREDENCIAL_GOOGLE_SHEETS` não setada | a var, e que não há fallback para ADC | Setar a var apontando para a credencial de leitura |
| Autenticação (HTTP 401) | chave revogada, service account desabilitada | "falha de AUTENTICAÇÃO, não de acesso à planilha" | Verificar/recriar a chave da service account de leitura |
| Permissão (HTTP 403) | planilha não compartilhada com a service account | o `client_email` com quem compartilhar | Compartilhar a planilha, como **Leitor**, com esse e-mail |
| Não encontrada (HTTP 404) | link errado, planilha movida para o lixo | o nome da fonte pedida em `--fonte` | Conferir o link dessa chave em `fontes.json` |
| Aba inexistente/renomeada (HTTP 400) — **só Atendimento/Membros** (§3): o Almoço não tem guarda de nome — lá os erros de aba são os da primeira aba visível (A1 sem data / A1 de outro ano / T4 sem "Notas") ou "nenhuma aba visível", ver §3 | nome de aba não resolve, ou a guarda de abas (§3) recusou | qual aba, e os dois consertos possíveis (aba legítima → editar a constante e recompilar; aba ilegítima → não deveria estar lá) | Ver §3 — inclui a armadilha de "Março" em duas formas Unicode (NFC/NFD) visualmente idênticas: **copiar** o nome da mensagem de erro ou do relatório, nunca redigitar |
| Quota (HTTP 429) | limite de requisições da Sheets API | "nada foi escrito, espere um minuto" | Esperar ~1 minuto e rodar de novo — cada invocação lê só a fonte pedida (2 requisições: metadado + leitura em bloco), quota de 300/min, então isto não deveria acontecer em uso normal |
| Rede/transporte | timeout, DNS, TLS, 5xx | a fonte pedida, "nada foi escrito" | Conferir a conexão e rodar de novo |

### 7.6c · Execução interrompida — retomar ou assumir a trava

Uma execução real que morre no meio deixa a trava presa
(`importacaoControle/trava`). A próxima execução (de qualquer destino,
qualquer operadora) recusa nomeando `execucaoId`, `fonte` e `iniciadaEm` da
execução anterior.

1. **Ler o `execucaoId` na mensagem de recusa.**
2. Abrir `importacoes/{execucaoId}` no painel do Firestore (ou pedir para
   alguém abrir) e olhar `status`: `em-andamento` (nunca deveria persistir
   assim — é sinal de queda) e, principalmente, se algum registro do módulo
   já foi escrito.
3. **Duas regras de tomada, conforme a escrita tinha ou não começado**
   (Architect.md §D8 — o campo que decide isto é `escritaIniciada` na
   trava, marcado bem depois do desafio digitado, logo antes da primeira
   escrita de dado):
   - **Se a escrita JÁ tinha começado**: só a **mesma fonte** pode assumir.
     Rodar um novo ensaio da mesma fonte e, na execução real, acrescentar
     `--assumir-trava <execucaoId>`. A execução anterior vira
     `interrompida` no registro dela.
   - **Se a escrita NÃO tinha começado** (ex.: Ctrl+C no prompt do desafio
     — o caso mais comum, porque o desafio é o último ato antes de
     escrever): **qualquer fonte** pode assumir, com o mesmo
     `--assumir-trava <execucaoId>` — nada foi escrito, não há módulo
     parcial para proteger. A execução anterior vira
     `falhou-antes-de-escrever`.
4. `--assumir-trava` **não é um `--forçar`**: não pula nenhuma barreira —
   todas rodam de novo, inclusive a 3b (que sempre recalcula o Plano sob a
   trava). Só declara, por nome, qual execução morreu.
5. **O ensaio (`--simular`) nunca pega a trava** — ele só lê, e avisa se
   houver uma ativa (nomeando fonte e se a escrita já tinha começado), para
   a operadora já saber de antemão se a próxima execução real vai precisar
   ser da mesma fonte.
6. **Alternativa recusada**: não existe prazo de validade automático
   (lease/heartbeat) para a trava — um notebook que dorme durante uma carga
   e acorda depois não deveria voltar escrevendo por cima de quem assumiu.
   A tomada é sempre um ato humano deliberado, como as outras barreiras.

### 7.7 · Depois

1. Conferir o documento criado em `importacoes/`. `status` pode ser
   `"concluida"` (normal) ou **`"concluida-com-divergencia"`** — novo: a
   contagem final do módulo ou de `pessoas` não bateu com o esperado, sinal
   de que **outra escrita entrou durante a execução** (ex.: primeiro login
   criando pessoa, voluntário criando reserva durante a recarga do Almoço —
   riscos aceitos e nomeados no Architect.md §D8, fora do alcance da
   trava). A carga não é desfeita; ler os `Avisos` do relatório para saber
   o quê, e decidir se vale investigar antes de seguir.
2. Atribuir papéis pelo painel de admin — **nenhuma** pessoa importada tem
   papel (o importador nunca concede um).
3. Olhar os candidatos a mesclagem registrados no relatório (seção "Decisões
   da conferência") e decidir, na ferramenta que já existe
   (`/pessoas/merge`), quais de fato são a mesma pessoa.

---

## 8. Reset (só destinos de teste)

**Reset entre cargas deixou de ser necessário** (import-modular-por-fonte):
recarregar a mesma fonte já apaga e reescreve o módulo dela (§1/§5) — não
há mais motivo de rotina para derrubar o banco só para importar de novo.

Reset MANUAL continua existindo para os outros usos (limpar antes de um
e2e, por exemplo). Emulador: derrubar e subir de novo (`just emulators`,
Ctrl+C e recomeçar) — mais simples que apagar coleção por coleção.
`test-evinha` na nuvem: apagar manualmente (`firebase firestore:delete
<col> --recursive --force --project test-evinha`), mesmo padrão de
`DATA_RESET_P5.md` §3, **a lista inteira** — não mais só cinco coleções:

`pessoas`, `users`, `audit`, `importacoes`, **`importacaoControle`** (trava,
ator, `ultimaCarga_<fonte>` — esquecer esta deixa o próximo destino
"herdando" uma trava ou um ponteiro de procedência de uma carga anterior),
`eventos` (+ subcoleções `reservas`/`produtos`, que não somem sozinhas ao
apagar o evento — apagar por collection group ou tolerar órfãs),
`agendamentos`, `passes`, `prescricoes`, `inscricoesServicoMensal`,
`servicosMensais`, `membros`.

**Não há procedimento de reset para produção neste runbook** — deliberado.
Apagar dado de produção é a operação de `DATA_RESET_P5.md`, com autorização
própria. **Caminho de volta em produção**: recarregar a fonte (§5/§7) — o
backup é o único caminho de volta para dado que o app (não o importador)
registrou desde o lançamento.

**Importar e rodar o e2e continuam não convivendo no mesmo banco** — mas o
motivo mudou: a carga por fonte já não exige mais banco vazio para rodar. O
motivo atual é outro: o `global-setup.ts` do Playwright popula `pessoas`, e
essas pessoas do seed **entram na correspondência** de qualquer carga
rodada no mesmo emulador (a Etapa B compara contra TODO o catálogo, não só
o que a fonte trouxe) — resultado imprevisível, não incorreto, mas confuso de
depurar. Derrubar o emulador continua sendo o reset entre os dois usos.

---

## 9. Ler o relatório

`dados-reais/relatorios/importacao-<timestamp>.md` (e
`conferencia-<fonte>-<ts>.md`, emitido em **todo** `--simular`, não só em
produção — §4): contagens por coleção · apagados pelo reset · pessoas
(criadas/ligadas) e contatos (preenchidos/não preenchidos/divergentes) ·
decisões da conferência (aprovadas/recusadas/pendentes + os pares
registrados para `/pessoas/merge`) · recusas por (arquivo, aba, motivo), com
número de linha · guardas de data suspensas e quantas linhas cada uma teria
recusado · colunas sem destino, por nome de cabeçalho · linhas de template
puladas · avisos. **Nenhum valor de célula aparece em lugar nenhum do
relatório** — só coordenada (arquivo/aba/linha/coluna) e `pessoaId`.

**A conferência é a única exceção**: ela mostra **nomes** (Q4i) — dos dois
lados de cada item, "planilha" e "existente" — porque numa ferramenta de
linha de comando ela *é* a tela de conferência. Nunca telefone, nunca
contato, nunca `Membro.Telefone`, nunca Almoço/Atendimento.

O que fazer com o que aparece: candidatos a mesclagem registrados vão para
`/pessoas/merge`; atendentes e outras pessoas sem papel vão para o painel de
admin, por gente, com audit.

---

## 10. Higiene

- **Os arquivos de conferência (`conferencia-<fonte>-<ts>.json`/`.md`) têm
  NOMES** (Q4i, a única exceção documentada em §9) — trate-os com o mesmo
  cuidado de qualquer arquivo com dado pessoal. Apagar depois da execução,
  como os relatórios — não deixar acumulando em `dados-reais/relatorios/`.
- **Nunca** colar trecho do relatório (nem da conferência) em PR, issue,
  mensagem de commit ou prompt de IA — coordenada/`pessoaId` sim, nome
  nunca (mesmo a conferência, que os mostra na tela, não deveria ser colada
  em lugar nenhum fora da própria leitura local).
- **Nunca colar corpo de resposta da API do Google Sheets** em lugar
  nenhum — log de debug, issue, prompt de IA. Um corpo de `values.get` é
  uma linha de planilha em outra roupa: mesma disciplina de "nunca conteúdo",
  agora estendida à resposta crua de API. O importador nunca imprime isso
  (só o código HTTP e uma mensagem de conjunto fechado) — não crie uma
  exceção manual "só para depurar".
- Se um `.xlsx`/`.csv` for commitado por engano (`git add -f` que escapou do
  gate): `git reset` antes do commit; se já commitado, **remover do
  histórico** (não basta um commit novo apagando o arquivo) e avisar a dona —
  é dado pessoal real que entrou no histórico do git. O mesmo vale para
  `fontes.json` (camada 3 do `.gitignore`), embora ele não seja dado pessoal
  em si — é ponteiro para um documento que é.
- Nenhuma das duas credenciais (leitura ou produção) **nunca** dentro do
  repositório, nem em `dados-reais/` — mesma regra do `service-account*.json`
  do `.gitignore`.

---

## 11. O que esta ferramenta não é

- **Não apaga pessoa.** O reset de uma fonte nunca toca `pessoas` — só o
  módulo dela. Apagar pessoa é `DATA_RESET_P5.md`.
- **Não mescla pessoas existentes.** Isso é `/pessoas/merge`, decisão
  humana — o importador só REGISTRA candidatos, nunca funde duas pessoas
  que já existem (o erro "duas existentes", §7.6, existe exatamente para
  isso: uma aprovação que ligaria a carga a duas pessoas diferentes é
  recusada, não silenciosamente resolvida).
- **Não concede papel.** Isso é o painel de admin, por gente, com audit.
- **Não corrige planilha.** A correção acontece na planilha, pela dona —
  a ferramenta lê o que está lá, nunca adivinha o que deveria estar.
- **Não sincroniza continuamente.** Ler o dado vivo da planilha não torna o
  importador um sync automático — continua sendo carga invocada à mão, por
  fonte. **Recarregar a mesma fonte para pegar linhas novas/corrigidas
  passou a ser o uso normal** (import-modular-por-fonte, §5/§8) — o que
  continua fora de escopo é reconciliação fina (detectar e aplicar só o
  delta de uma linha específica): o reset apaga e reescreve o módulo
  inteiro da fonte a cada carga, nunca um patch incremental.

---

## Cross-references

- `specs/archive/2026-09-05-importacao-dados-reais-2026/Analyst.md` — o quê, riscos de privacidade
- `specs/archive/2026-09-05-importacao-dados-reais-2026/Architect.md` — como (§D3 seis barreiras,
  §D4 política de guardas, §D5 mecanismo de capacidade — **revertido por
  AD-053**, ver abaixo, §D8 mecanismo de redação)
- `specs/archive/2026-09-27-importador-fonte-google-sheets/Analyst.md` + `Architect.md` — a
  migração da fonte para Google Sheets: §D2 pacote genérico
  `internal/googlesheets`, §D4 orçamento de quota (6 requisições/invocação),
  §D5 guarda de abas (o edge case mais perigoso do modo vivo), §D7 credencial
  de leitura e a guarda contra reuso da credencial de produção, §D8 hash do
  snapshot como âncora da Barreira 3, §D9 ordem de execução nova (buscar
  antes de abrir o destino), §D10 taxonomia de falha de rede/API
- `specs/archive/2026-10-06-import-modular-por-fonte/Analyst.md` + `Architect.md` — a carga por
  fonte com recarga: §D1 um executor por fonte, §D2 inventário do que cada
  fonte apaga, §D3 motor de reset genérico em lotes, §D4 catálogo +
  impressão digital, §D5 desempate de procedência entre cargas (AD-070),
  §D6 Plano/itens de conferência/`AplicarDecisoes`, §D7 conferência com
  nomes + Barreira 3 em duas metades, §D8 trava única por nome (nunca
  `--forçar`), §D9 ordem de execução completa, §D10 as seis barreiras por
  fonte, §D11 ator sintético único + `PreencherContatoSeVazio`
- `.claude/procedures/DATA_RESET_P5.md` — formato deste runbook; reset real de
  produção
- `specs/STATE.md` — ADs desta feature (política de guardas configurável;
  produção como destino legítimo; AD-053 capacidade/ano hardcoded, sem
  `capacidades.csv`; AD-054 heurística de dia/mês trocado nas datas de
  renovação de membro — só troca data futura, dia `<=12`, e quando a troca
  deixa de ser futura; some no relatório como `Aviso`; AD-055 linha do AF sem
  horário reconhecível vira agendamento no slot `18:10` — some no relatório
  como `Aviso`, nunca mais como
  recusa BR-AF-AGD-002; AD-058 Google Sheets vivo substitui o
  `.xlsx` por completo, hash do snapshot como âncora, atomicidade entre
  fontes como risco aceito; AD-059 leitura de planilha como pacote genérico
  do projeto, `internal/googlesheets`; AD-066 a AD-070 — carga por fonte com
  recarga, trava única por nome, desempate de procedência, janela da
  Barreira 3a em 120min; AD-072 limite de 2 por slot do AF vira aviso de UI — o
  importador aceita o 3º+ agendamento no mesmo horário sem Recusa nem Aviso —
  ver o índice de ADs no próprio `STATE.md` para o
  texto exato de cada uma)
