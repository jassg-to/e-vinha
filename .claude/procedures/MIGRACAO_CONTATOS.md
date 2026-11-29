# MIGRAÇÃO DE CONTATOS — telefone em E.164 + chave de busca pelo final

> Status: PENDING
> Runbook [MANUAL] one-time — padroniza os contatos/telefones **já gravados** (Pessoas e Membros)
> pela ferramenta `cmd/migrar-contatos`.
> Spec: `specs/archive/2026-11-28-telefone-padrao-busca-final/` (Analyst.md o quê, Architect.md §D9 como).
> **Produção acontece uma vez**, depois de ensaiar no emulador e em `test-evinha`.
>
> ⚠️ Esta ferramenta **regrava dado de produção** e **o valor original não é guardado em lugar
> nenhum** (telefone é dado pessoal e o repositório é aberto): o **único rollback** é o export do
> Firestore feito antes (`--backup`). Sem backup, sem `--aplicar` em produção.

## O que a migração faz

- `pessoas.contact`: se é **telefone que canoniza**, regrava em E.164 (`+14165551234`) e **gera audit**
  (mesmo commit). Username, Instagram, texto livre e telefone não canonizável **ficam como estão**.
- `pessoas`: preenche/corrige as chaves de busca (`phoneKey`, `phoneKeyRev`, `usernameKey`). Quando **só
  as chaves** divergem (ex.: `phoneKeyRev` ausente), repara **sem audit e sem tocar `updatedAt`**
  (nenhum dado de negócio mudou).
- `membros.telefone`: mesma regra de normalização do contato, com audit.
- Tombstones (Pessoas mescladas) são **ignoradas**.
- A inferência de país **vira dado gravado**: `4165551234` → `+14165551234`; `11987654321` → `+5511987654321`.
  Fixo brasileiro de 10 dígitos sem `+55` é lido como `+1` (limitação conhecida, Analyst).
- Idempotente: rodar de novo sobre o resultado não gera ação nem audit.
- Ator do audit: a Pessoa sintética do importador, **renomeada "Migrações de sistema"** (só com `--aplicar`;
  a simulação nunca cria, adota nem renomeia nada — só lê).

## Pré-requisitos

1. **Ordem de rollout** (D9 §Ordem de rollout): backend **e** frontend novos precisam estar no ar no
   ambiente **antes** de migrar nele — o frontend novo só chama `GET /pessoas?q=` e o backend novo não
   aceita mais `?nome=`/`?contato=`.
   1. deploy de `test` (backend + frontend juntos, `deploy.yaml`);
   2. migração no **emulador** (§Passos 1);
   3. migração em **`test-evinha`** (§Passos 2);
   4. deploy de `main`;
   5. migração em **produção** (§Passos 3).

   **O PR para `main` só deve abrir depois de `test` já ter o backend novo**: os *preview channels* de PR
   apontam para o backend de `test-evinha`, e um frontend novo contra o backend antigo quebra o picker.
2. **Nunca rode com o importador em andamento.** `--aplicar` lê `importacaoControle/trava` e **aborta**
   se houver execução do importador. Isto cobre **migração depois do importador**, mas **não cobre o
   inverso** (importador começando no meio da migração): não inicie `importar` enquanto a migração roda.
3. **A conferência (`conferencia-*.json`) de um `importar --producao` feito antes da migração fica
   inválida**: a migração muda a impressão digital do catálogo (`phoneKey`/`nameFold`), e a Barreira 3b do
   importador a recusa. Refaça a simulação do importador depois. É o comportamento correto, não bug.
4. Emulador de pé (`just emulators`) para o ensaio local.
5. Para `--nuvem`: `FIRESTORE_EMULATOR_HOST` **ausente** do shell; a confirmação é a frase do importador,
   `subir dados reais para test-evinha` (o texto fala de carga; aceito para não criar uma segunda frase no
   pacote de barreiras).
6. Para `--producao`:
   - credencial em `EVINHA_CREDENCIAL_PRODUCAO=/caminho/para/credencial.json` (sem fallback para ADC;
     o ADC de usuário, tipo `authorized_user`, é aceito apontado explicitamente — ver
     [IMPORTACAO_DADOS_REAIS.md](IMPORTACAO_DADOS_REAIS.md) §7.2);
   - `FIRESTORE_EMULATOR_HOST` **removida** do ambiente (`env -u ...`);
   - **backup** do Firestore feito e a URI em mãos (próximo item do §Passos 3).

## Passos

### 1. Emulador (sempre primeiro)

```bash
just migrar-contatos            # SIMULAÇÃO — não grava nada
just migrar-contatos --aplicar  # grava
just migrar-contatos --aplicar  # de novo: tem que dar 0 a normalizar e 0 chaves a corrigir
```

### 2. `test-evinha` na nuvem

```bash
cd backend
env -u FIRESTORE_EMULATOR_HOST -u FIREBASE_AUTH_EMULATOR_HOST go run ./cmd/migrar-contatos --nuvem            # simulação
env -u FIRESTORE_EMULATOR_HOST -u FIREBASE_AUTH_EMULATOR_HOST go run ./cmd/migrar-contatos --nuvem --aplicar  # grava
```

Digite a frase de confirmação quando pedida. Compare os números da simulação com o que se espera dos
dados de teste.

### 3. Produção (`evinha-6fc89`)

1. **Backup** (sempre com `--project` explícito) e conferir `SUCCESSFUL`:

   ```bash
   gcloud firestore export gs://evinha-6fc89-backups/pre-migrar-contatos-<data> --project evinha-6fc89
   gcloud firestore operations describe <operacao> --project evinha-6fc89
   ```

2. **Simulação** (não exige backup nem frase; só as barreiras 1 e 2 — var de emulador ausente e
   credencial explícita):

   ```bash
   cd backend
   env -u FIRESTORE_EMULATOR_HOST -u FIREBASE_AUTH_EMULATOR_HOST \
   EVINHA_CREDENCIAL_PRODUCAO=/caminho/para/credencial.json \
   go run ./cmd/migrar-contatos --producao
   ```

3. **Ler o relatório** (§Como ler o relatório). Se algo parecer errado: **pare, não aplique.**
4. **Aplicar**:

   ```bash
   env -u FIRESTORE_EMULATOR_HOST -u FIREBASE_AUTH_EMULATOR_HOST \
   EVINHA_CREDENCIAL_PRODUCAO=/caminho/para/credencial.json \
   go run ./cmd/migrar-contatos --producao --aplicar --backup gs://evinha-6fc89-backups/pre-migrar-contatos-<data>
   ```

   Digite exatamente `migrar contatos em producao` quando pedido (comparação exata, sem trim). A URI do
   backup é **registrada, não verificada** — o backup é responsabilidade de quem o rodou.
5. **Rodar de novo** (`--producao`, simulação): precisa mostrar **0 a normalizar** e **0 chaves a corrigir**.

## Como ler o relatório

O relatório imprime **só contagens e ids de documento — nunca telefone**. Seções `Pessoas` e `Membros`:

| Linha | Significa |
|---|---|
| já normalizados | telefone canonizável já em E.164 com chaves em dia |
| a normalizar | vai ser regravado em E.164 (e auditado) |
| ↳ com + explícito / país inferido +1 / país inferido +55 | **de onde veio o país**. Os dois "inferido" viram dado gravado — confira |
| chaves a corrigir (sem audit) | só chaves derivadas divergem; valor intocado |
| telefone não canonizável | forma de telefone, mas não vira E.164 (ex.: `555-1234`); fica como veio |
| não é telefone | username, Instagram, texto livre; fica como veio |
| tombstones | Pessoas mescladas; ignoradas |
| `ids com país inferido (conferir)` | ids dos documentos cujo país foi **inferido** — abra uns exemplos no console antes de aplicar |
| `FALHAS` | documentos cuja transação falhou — rode de novo (idempotente) |

**Números suspeitos em produção** — por exemplo uma fatia grande de "inferido +55" ou de "inferido +1" que
não bate com o que a associação conhece da sua base: **pare, não aplique**, e investigue pelos ids do
relatório. Lembre que o fixo brasileiro de 10 dígitos sem `+55` cai em "inferido +1" por limitação
conhecida.

## Verificação

- Segunda execução (qualquer destino) devolve **0 a normalizar** e **0 chaves a corrigir**.
- No app: contato aparece formatado (`+1 (416) 555-1234`); buscar os **4 últimos dígitos** no seletor de
  Pessoa acha a Pessoa; a folha de take-out mostra o contato formatado.
- Console do Firestore: `pessoas/{id}` com `contact` em E.164 e `phoneKeyRev` preenchido; `audit` com
  entradas "contato padronizado para E.164 (migração de telefones)" e `actorNome = Migrações de sistema`.

## Sintomas se faltar

- Busca pelo final do número **não acha** uma Pessoa que tem o telefone: documento ainda sem `phoneKeyRev`
  (a migração não rodou nesse ambiente). Igualdade e busca por nome seguem funcionando antes dela (R12).
- Contato aparece cru/sem formatação: o frontend novo formata mesmo sem migrar; se aparece cru, o front
  antigo está no ar.
- Picker "não busca nada" num *preview channel*: o backend de `test-evinha` ainda é o antigo (veja a ordem
  de rollout).
- `--aplicar` recusa com "o importador está em execução": há trava ativa; espere terminar ou confirme que
  morreu (ver o runbook do importador, `--assumir-trava`).

## Limitações aceitas

- Um fixo brasileiro **gravado com `+55`**, buscado pelos 10 dígitos nacionais (sem `55`), **não é
  achado** (a entrada canoniza como `+1…`); buscar pelos **últimos 4 a 9 dígitos** acha. (R13)
- O valor original não é guardado: reverter é restaurar o export. O texto do audit é fixo e sem dígitos.

## Cross-references

- [IMPORTACAO_DADOS_REAIS.md](IMPORTACAO_DADOS_REAIS.md) — mesmas barreiras de destino; §7.2 (credencial
  de produção e backup)
- `specs/archive/2026-11-28-telefone-padrao-busca-final/Architect.md` §D9 — desenho da migração
- `docs/business-rules/atendimento-fraterno/agendamentos.md` BR-AF-AGD-020/021 — regra de gravação e busca
- [git-workflow.md](../conventions/git-workflow.md) §3 — deploy e preview channels
