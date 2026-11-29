# Architect: Telefone padronizado e busca pelos últimos dígitos

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

Quatro frentes independentes sobre o catálogo `pessoas` (mais `membros.telefone`), todas encaixadas nos padrões existentes (handler/service/types, chaves derivadas de busca single-field como `nameFold`/`phoneKey`, mutação+audit atômicos — AD-002, espelho Go↔TypeScript com tabela de vetores verbatim — precedente de `contato.go`/`contato.ts`):

1. **Normalização na gravação** (Go) — uma função única decide o valor gravado.
2. **Busca por final do número** — chave derivada nova (`phoneKeyRev`) + endpoint de omnibar; frontend vira omnibar.
3. **Exibição formatada + filtros client-side por dígitos** (TypeScript).
4. **Migração one-time** dos dados existentes (CLI próprio, dry-run por padrão).

### D1 — `DerivarContato` é a única fonte do valor gravado e das chaves

Hoje `DerivarChavesContato(raw)` devolve `(phoneKey, usernameKey)` e quatro chamadores a usam (`CreatePessoa`, `UpdatePessoa`, `PreencherContatoSeVazio`, `pessoasmerge`). A feature precisa que o mesmo ponto também devolva o **contato normalizado** e a chave reversa. Em vez de ampliar a tupla (e arriscar um chamador esquecer o novo valor, o mesmo erro que o harden R1-B1 de `contato-whatsapp-pessoa` pegou na mesclagem), `DerivarContato(raw) ContatoDerivado` devolve uma **struct** `{Contato, PhoneKey, PhoneKeyRev, UsernameKey}`. A assinatura antiga é removida no fim da migração de chamadores, então o compilador aponta qualquer chamador esquecido (a armadilha de AD-060 era justamente a leitura/escrita silenciosa de campo).

`Contato` = `NormalizarContato(raw)`: se `ClassificarContato(raw) == telefone` **e** `CanonPhone` canoniza → o E.164 (`+14165551234`); em qualquer outro caso → `strings.TrimSpace(raw)`, igual a hoje. A API continua aceitando qualquer string (BR-AF-AGD-020): normalizar nunca recusa.

### D2 — Quem aplica a normalização

Aplicada **no service**, nunca no handler nem no frontend, para que todos os caminhos de escrita herdem:
- `pessoas.CreatePessoa`, `UpdatePessoa`, `PreencherContatoSeVazio` (este recebe do importador o valor cru da planilha e grava o normalizado), `pessoasmerge` (target recebe `d.Contato`).
- **R1-W1:** `pessoasmerge` tem um `snapToPessoa` **local** (`pessoasmerge/service.go:59`, cópia do reader de `pessoas`) e grava o tombstone da duplicata com `tx.Set(..., pessoas.PessoaData(duplicate))` — documento inteiro. Esse reader também passa a ler `phoneKeyRev`, senão toda mesclagem zera o campo no tombstone em silêncio (mesmo modo de falha do harden R1-B1 com `usernameKey`). Os criadores de Pessoa em `admin/service.go` e `admin/vinculo_service.go` usam `PessoaData` sem contato, então gravam `phoneKeyRev: ""` e não precisam de mudança.
- `membros.CreateMembro`, `UpdateMembro` e a consolidação de `pessoasmerge` (`consolidado.Telefone`) gravam `pessoas.NormalizarContato(telefone)`. O importador de Membros passa por `CreateMembro`, então herda sem mudança própria.
- `membros.telefone` **não** ganha `phoneKey`/`phoneKeyRev`: a busca de Membros é client-side (D8), então o campo não precisa de índice.

### D3 — Inferência de país: correção dos 11 dígitos, espelhada nos dois lados

`CanonPhone` (Go) e `guessE164` (TS) ganham a mesma regra: sem `+`, 11 dígitos começando com `1` **e** com 3º dígito diferente de `9` → `"+" + dígitos` (US/CA com o `1` do país); demais 11 dígitos → `+55`. O restante da heurística não muda. Como `CanonPhone` já alimenta a Regra 1 de identidade do importador (`importacao/identidade.go`, `plano.go`), o mesmo número com e sem formatação continua sendo a mesma Pessoa; só muda o caso degenerado corrigido. A tabela de vetores de entrada→saída é replicada **verbatim** em `contato_test.go`/`service_test.go` e `contato.test.ts` (mitigação R1 do `contato-whatsapp-pessoa`).

Limitação mantida (Analyst): fixo brasileiro de 10 dígitos sem `+55` é lido como `+1`. Ver Riscos R3 (melhoria barata possível, decisão do user).

### D4 — Busca por final do número: chave reversa, range de prefixo

Nova chave derivada **`phoneKeyRev`** = dígitos de `phoneKey` (sem o `+`) invertidos; `""` quando `phoneKey == ""`. Procurar pelo final `D` do número vira procurar por **prefixo** `reverse(D)` em `phoneKeyRev`: `Where("phoneKeyRev", ">=", q).Where("phoneKeyRev", "<", q+sentinela)` — o mesmo desenho de `SearchByNome` (dois bounds no mesmo campo, índice single-field automático, **sem composite index**, AD-038). Isso atende "4 ou mais dígitos" com uma única forma de consulta, sem filtrar em memória e sem campo separado por tamanho (descartado: `phoneLast4` com igualdade exigiria filtro em memória para entradas de 5+ dígitos). Não há ganho de velocidade em limitar a exatamente 4 dígitos: as duas variantes usam o mesmo índice simples e o custo é proporcional ao número de resultados.

Busca por contato, regra única em um helper (`buscarContato`), usada por `SearchByContato` e `SearchOmnibar`:
- `ClassificarContato(lowered) == telefone`:
  - canoniza (`CanonPhone` ok) → igualdade em `phoneKey` (como hoje);
  - não canoniza, **sem `+`** na entrada e com **≥ 4 dígitos** → sufixo (`phoneKeyRev`);
  - qualquer outro caso (com `+` incompleto, < 4 dígitos) → `[]` sem emitir query (nunca `Where(..., "")` — proteção já existente).
- `username` → igualdade em `usernameKey` (como hoje). `instagram`/`livre` → nada no ramo de contato.
- **R1-N1:** `SearchOmnibar` classifica a entrada **já baixada para minúsculas** (`strings.ToLower(strings.TrimSpace(q))`), igual ao `SearchByContato` de hoje. Assim `Maria` e `maria` caem no mesmo ramo (username pelado → união nome + username); o prefixo de nome usa `FoldName(q)` como hoje.
Tombstones (`mergedInto != ""`) continuam filtrados em memória; ordenação por `Name` em Go.

### D5 — Endpoint de omnibar: `GET /pessoas?q=`

O servidor decide a estratégia (uma fonte de verdade em Go, uma ida e volta) em `SearchOmnibar(ctx, callerRoles, q)`:
- entrada vazia → 400 pt-BR;
- classifica como telefone ou `@username` → só `buscarContato`;
- `username` pelado (ex.: `maria`) → **união** de `buscarContato` + prefixo de nome (se o fold tem ≥ 2 caracteres), deduplicada por id;
- `livre` com fold ≥ 2 → prefixo de nome; `instagram` e entrada curta → `[]`.
Ordenação final por `Name`. **Decidido pela Liz (2026-11-28): `?nome=` e `?contato=` são removidos** — o handler passa a aceitar só `q`. `SearchByNome`/`SearchByContato` deixam de ser API pública do service: viram helpers internos (`buscarPorNome`, `buscarContato`) usados por `SearchOmnibar`; os testes existentes que os chamam migram para `SearchOmnibar`/helpers. **R2-W1 — ordem para a build não quebrar no meio:** os arquivos de integração não têm build tag (`go vet ./...` os compila), e `handler.go`, `pessoas_integration_test.go` e `pessoasmerge/merge_integration_test.go` (pacote externo `pessoasmerge_test`, que não enxerga símbolo privado) ainda chamam `SearchByNome`/`SearchByContato` até os passos 8, 9 e 9b. Por isso o passo 7 mantém os dois como wrappers públicos que delegam aos helpers (mesmo idioma de `DerivarChavesContato` no passo 2), e só o passo 9b, quando o último chamador migra, os remove (o compilador confirma). Nenhum cliente fora do `PessoaPicker` usa as rotas antigas (conferido: só `api.ts` e comentários de e2e).

### D6 — Omnibar no `PessoaPicker` (frontend)

O componente mantém o **contrato de props** (`name`, `contact`, `pessoaId` bindable; `nameLabel`, `contactLabel`, `required`, `allowCreate`, `requireVinculo`), então as ~12 telas consumidoras não mudam. Muda por dentro, com dois modos:
- **busca**: uma caixa (`label` novo, default "Buscar pessoa por nome ou telefone"). Ao digitar: `pessoaId = ""` (editar desfaz o vínculo, como hoje); `classificarContato` decide qual prop recebe o texto: telefone/`@`/`ig:` → `contact = texto, name = ""`; nome ou username pelado → `name = texto, contact = ""`. Isso preserva o "rascunho sujo" que Caixa e `reservaDraft` leem. Debounce de 250 ms → `api.searchPessoas(q)`; o cliente nem chama quando a entrada é só dígitos sem `+` com < 4 dígitos, ou nome < 2 caracteres.
- **criação** (só com `allowCreate`): botão "Criar pessoa" quando não há seleção e há texto → troca a caixa por dois campos **Nome** (`nameLabel`) e **Contato** (`contactLabel`), pré-preenchidos pela mesma regra de classificação; botões "Criar" e "Voltar à busca". Ao sair do campo Contato com telefone canonizável, o texto passa a mostrar a forma formatada (`formatarContato`); o valor enviado ao backend é normalizado lá de qualquer jeito.
- Selecionar uma sugestão preenche as três props e mostra o nome na caixa + "Vinculado ao catálogo". Sugestões mostram nome + contato formatado, alvo ≥ 44 px.
- **Rótulo da caixa por consumidor (R1-D1, decidido pela Liz em 2026-11-28: opção a):** hoje `AuditFilter` identifica o campo por `nameLabel="Autor"`, e esse rótulo só apareceria no modo criação, que o filtro não tem (`allowCreate={false}`). `AuditFilter` passa `label="Autor"` explicitamente (única tela consumidora que muda, uma linha; passo 23). O smoke `auditoria.test.ts` continua achando o campo por `getByLabel(/autor/i)` (passo 54b).
- **Texto da caixa quando o pai escreve as props (R2-N5):** a caixa mostra `name` quando não vazio; senão, `contact`. É a mesma regra que a digitação produz (telefone digitado vai para `contact` com `name = ""`), então prefill por query-param (`agendamentos?nome=&contato=`), divisão (`dividir`, que pré-preenche os dois lados com a Pessoa da original) e reset para `""` caem no mesmo caminho.
- Depois de criar, as props recebem o que o backend devolveu (`name = nova.name`, `contact = nova.contact`, já normalizado) e a caixa volta ao modo busca mostrando o nome, com "Vinculado ao catálogo" (R1-N2).
- Sincronização com o pai: quando o pai reescreve `name`/`contact`/`pessoaId` por fora (prefill de query-param, reset do form após salvar, remarcação), a caixa reflete a mudança (ver Riscos R2).

### D7 — Formatação de exibição (TypeScript, só exibição)

Em `frontend/src/lib/contato.ts`: `canonPhone(raw)` (espelho de `CanonPhone`, com a regex E.164), `normalizarContato(raw)` (espelho de `NormalizarContato`), `formatarTelefone(e164)` e `formatarContato(raw)`. `formatarContato` canoniza **antes** de formatar, então dado ainda não migrado também aparece formatado (a ordem de rollout deixa de importar para a tela). Padrões: `+1 (AAA) PPP-NNNN`; `+55 (DD) 9NNNN-NNNN` (11 dígitos nacionais) e `+55 (DD) NNNN-NNNN` (10); qualquer outro E.164, não-telefone ou telefone não canonizável → como está. O link do WhatsApp continua usando `waMeUrl` (só dígitos), então o destino não muda; `contactLink().display` passa a ser o texto formatado. Cada superfície chama `formatarContato(...)` (função pura), sem componente novo.

Comparação de "sujo" em formulários de edição (`membros/pessoas`): inicializa o campo com o texto formatado e compara por `normalizarContato(campo) !== normalizarContato(detalhe.contact)` (**R1-W5**: comparar com o `detalhe.contact` cru marcaria o formulário como sujo logo ao abrir uma Pessoa ainda não migrada, ex.: gravada `416 555 1234`). A mesma comparação decide se `contact` entra no payload do PATCH; depois de salvar, o campo volta a ser preenchido com `formatarContato(atualizada.contact)`.

Superfícies que também mostram o contato da Pessoa e não estavam listadas (**R1-W4**, varredura `grep -rn "\.contact\b"`): `VinculoPessoaControl.svelte` (identidade na edição de reserva e na linha expandida do Caixa: `identidadeTelefone` exibido cru nos dois `identidade-tel`, linhas ~263 e ~279) e o formulário de edição de identidade em `atendimento/agendamentos/+page.svelte` (`editIdentContact`, inicia com `d.contact` cru; e, **R2-W4**, o bloco "Troca pendente" da mesma página, que exibe `{trocaContact}` cru num `identidade-tel`, linha ~962 — depois da omnibar, `trocaContact` recebe o E.164 da sugestão escolhida). Nos dois arquivos, a exibição passa por `formatarContato`; o campo de edição inicia formatado e o backend normaliza ao salvar.

### D8 — Filtros client-side por dígitos

Novo `frontend/src/lib/buscaContato.ts`: `casaDigitos(termo, ...valores)` e `casaNomeOuContato(nome, termo, ...valores)` (nome por fold sem acento e por **trecho** — `includes`, não prefixo, como os três filtros fazem hoje (R2-N4) —, **ou** `casaDigitos`) — `casaDigitos` vale quando o termo, sem separadores, é só dígitos e algum valor contém esses dígitos (separadores ignorados nos dois lados). Usado por `caixaTable.filterBySearch` (que **mantém** também o casamento por substring do texto do contato que tem hoje, ex.: `@maria` — R1-N3), pelo filtro da Recepção e pelo filtro da lista de Membros (que vira `filterMembros`: nome **ou** dígitos de `contact`/`telefone`; `telefone` só existe na `MembroView` do secretário, então o voluntário nunca casa por ele e nada vaza do servidor). A lista de reservas (`reservasBusca.ts`) já é digit-aware e **não muda** (não regride; sem refatoração).

### D9 — Migração one-time

`backend/cmd/migrar-contatos` (binário fino) + `backend/internal/migracaocontatos` (plano e execução testáveis). **Dry-run é o padrão; só `--aplicar` escreve.** Por documento, uma `RunTransaction` (ler → recalcular com `DerivarContato` → escrever só se mudou), idempotente por construção. As escritas usam `tx.Update` com caminhos explícitos (`contact`, `phoneKey`, `phoneKeyRev`, `usernameKey`, `updatedAt`; `telefone`, `updatedAt` em `membros`), **nunca** `PessoaData`/`MembroData` inteiros, pelo mesmo motivo do comentário de `UpdatePessoa` (papéis/vínculos concorrentes seriam sobrescritos — R1-W7):
- **R1-W6 — só telefone canonizável regrava o valor.** O valor de negócio só é regravado quando `ClassificarContato == telefone` **e** canoniza e o gravado ainda não é o E.164 (Analyst §Migração). Diferença só de espaços nas pontas num não-telefone ou num telefone não canonizável **não** é regravada (Analyst: "não-telefone inalterados"); conta na categoria dele.
- `pessoas` vivas: se `contact` (telefone canonizável) ≠ `Contato` derivado → regrava `contact` + `phoneKey` + `phoneKeyRev` + `usernameKey` + `updatedAt` **e cria audit no mesmo commit**; se só as chaves derivadas divergem (ex.: `phoneKeyRev` ausente, `phoneKey` recalculado pela correção de D3) → regrava só as chaves, **sem audit** (nenhum dado de negócio mudou; ver R4).
- `membros`: se `telefone` (telefone canonizável) ≠ normalizado → regrava + audit.
- Texto do audit sem nenhum dígito do telefone (o audit é legível por admin e o valor cru não pode ir para lá, ver Rollback): `"contato padronizado para E.164 (migração de telefones)"` em `pessoa`, `"telefone de filiação padronizado para E.164 (migração de telefones)"` em `membro` (R1-N4).
- Reparo só de chaves: grava também `updatedAt`? **Não** — `updatedAt` marca mudança de dado de negócio; o reparo de chave derivada não a toca (coerente com R4, R1-N5).
- Tombstones: ignoradas (contadas).
**Ator do audit (decisão da Liz, 2026-11-28):** reusa a Pessoa sintética que o importador já mantém (`importacao.ResolverAtor`, apontada por `importacaoControle/ator`), **renomeada para "Migrações de sistema"** por ser agora o ator de qualquer ferramenta de sistema, não só do importador. O renome é feito em duas partes: (a) para criações novas, a constante `nomeAtorSintetico` e o `Nome` de `atorPrincipalDe`/`bootstrapAtor` passam a "Migrações de sistema" e **os dois lugares que reconhecem o ator pelo nome** aceitam **os dois nomes** (antigo "Importação de dados reais (carga histórica)" e novo): `legadaMaisAntiga` (`ator.go`) **e a exclusão do índice de correspondência em `CarregarCatalogo` (`catalogo.go:207`, R1-B1)** — sem a segunda, um ator legado de nome antigo sem o documento de controle entraria no índice de correspondência do importador e desalinharia o Plano entre ensaio e execução (o motivo do harden R1-N3 original). Um helper único (ex.: `ehNomeAtorSintetico(name)`) evita as duas listas divergirem; (b) para bancos que já têm a Pessoa com o nome antigo, a migração a renomeia via `UpdatePessoa` (recalcula `nameFold`; audit atômico, idempotente) antes de gravar qualquer audit seu. Audits antigos mantêm o `actorNome` histórico (snapshot). A migração e o importador não rodam ao mesmo tempo (runbook).

**Dry-run nunca resolve o ator (R1-B2).** `ResolverAtor` **escreve** nos casos 2 e 3 (`gravarAtor` regrava `importacaoControle/ator`; `bootstrapAtor` cria uma Pessoa). Chamá-lo em simulação criaria uma Pessoa em produção num modo que promete não gravar nada. Em dry-run o executor não chama `ResolverAtor` nem renomeia; o relatório só informa o estado do ator lido sem escrita (aponta para Pessoa viva / seria adotado / seria criado). Só `--aplicar` resolve, renomeia e grava. **R2-W5:** os leitores desse estado (`atorReusavel`, `legadaMaisAntiga`) são privados de `importacao`; o passo 13a exporta um inspetor só-leitura (ex.: `InspecionarAtor(ctx, fs) (EstadoAtor, error)`, com os três casos de `ResolverAtor` e o id/nome encontrados) composto deles, para a migração não duplicar a lógica de reconhecimento do ator nem cair na tentação de chamar `ResolverAtor`.

**Trava do importador (R1-W2).** O contrato de `ResolverAtor` é "chamada com a trava na mão" (comentário em `ator.go`), e a migração não adquire a trava (ela é amarrada a uma `Fonte` e cria execução em `importacoes`). Mitigação barata e sem escrita: antes de qualquer escrita, `--aplicar` lê `importacaoControle/trava` e **aborta** com mensagem pt-BR se houver uma execução do importador em andamento (exportar um leitor fino de `importacao`, ex.: `TravaEmAndamento(ctx, fs) (bool, TravaAtiva, error)`, sobre o `lerTravaAtual` existente; **R2-N3:** `lerTravaAtual` devolve o erro `NotFound` do `Get` quando não há trava, e o leitor novo traduz isso para `(false, TravaAtiva{}, nil)` — sem trava é o caso normal, não erro). Não fecha a corrida inversa (importador começando no meio da migração), que continua só no runbook (R5-3).

Destinos como o importador: emulador (padrão, exige `FIRESTORE_EMULATOR_HOST`), `--nuvem` (`test-evinha`, mesma frase de confirmação via `carga.Abrir` — `"subir dados reais para test-evinha"`, cujo texto fala de carga; aceito para não criar segunda frase no pacote de barreiras, e o runbook diz isso), `--producao` (função nova em `carga/producao.go`, onde o id de produção já mora: Barreiras 1–2 do importador — var de emulador ausente + credencial explícita em `EVINHA_CREDENCIAL_PRODUCAO` — sempre; com `--aplicar`, também desafio digitado (frase fixa própria da migração, constante em `producao.go`, conferida por `carga.ConferirDesafio`) e `--backup` obrigatório; em simulação, sem desafio nem backup, como `AbrirProducaoParaSimular` (R1-N6); **sem** as barreiras de conferência de planilha, que não se aplicam). O relatório imprime **só contagens e ids**, nunca telefone: pessoas vivas, já normalizadas, a normalizar (com sub-contagem por origem: `+` explícito, inferido `+1`, inferido `+55`), chaves a corrigir, telefone não canonizável, não-telefone, tombstones; e o mesmo para `membros`. Rollback: o valor cru original não é guardado (nem em audit nem em log: telefone é dado pessoal e o repositório é aberto); a reversão é o backup (export do Firestore) declarado em `--backup`, e o dry-run em `test-evinha` antes de prod mostra o efeito.

Ordem de rollout (**R1-W3**): backend e frontend saem **juntos** no mesmo pipeline (`deploy.yaml` publica Cloud Run e Hosting no mesmo job, `git-workflow.md` §3), e precisam sair juntos: o frontend novo só chama `?q=` e o backend novo não aceita mais `?nome=`/`?contato=`. Então: (1) deploy de `test` (backend + frontend); (2) migração em emulador → `test-evinha`; (3) deploy de `main`; (4) migração em produção. O frontend tolera dado migrado ou não (D7); entre o deploy e a migração, só a busca pelo final não acha documentos ainda sem `phoneKeyRev` (R12). Preview channels de PR para `main` apontam para o backend de `test-evinha`: o PR só deve abrir depois que `test` já tem o backend novo, senão o picker do preview quebra. A migração muda a impressão digital do catálogo do importador (`Catalogo.Digital` inclui `phoneKey` e `nameFold`), então uma conferência do importador feita antes da migração é recusada pela Barreira 3b depois dela; o runbook manda refazer a simulação (comportamento correto, não bug).

### D10 — Spec divergences registradas (a confirmar no review)

- **Reenviar o mesmo número com outra formatação** (Analyst §Edge cases: "sem mudança nem audit"): o `UpdatePessoa` atual tem regra explícita (D4 de `catalogo-pessoas-crud`) de **nunca suprimir audit por igualdade de valor**, para não esconder tentativa de edição. O plano segue o precedente (campo enviado = mutação + audit). **Decidido pela Liz em 2026-11-28: manter o precedente.** A linha correspondente do `Analyst.md` foi corrigida.
- **`+1 416 555`** (Analyst §Edge cases: "gravado `+1416555`"): essa string tem 7 dígitos no total e **não** passa a regex E.164 (`^\+[1-9]\d{7,14}$`); portanto não canoniza e é gravada como veio (`+1 416 555`), exibida como está. Mesma consequência prática para a busca (sem resultado). Correção de redação do edge case, sem mudança de comportamento pretendido.

## Contrato de API

Rotas montadas sob `/api/v1`, grupo `RequirePrincipal()` já existente. Nenhuma rota nova de caminho; muda a busca e a forma devolvida.

| Método | Rota | Request | Response | Auth | Papel mínimo |
|--------|------|---------|----------|------|--------------|
| GET | `/pessoas?q=<texto>` | query `q` (obrigatória; substitui `nome` e `contato`) | 200 `Pessoa[]` ordenado por `name`; `[]` quando a estratégia não casa nada ou a entrada é curta/inválida | Bearer | catálogo (`requireCatalogo`, o mesmo de `nome`/`contato`) |
| GET | `/pessoas?contato=` e `/pessoas?nome=` | — | **Removidos** (decisão da Liz, 2026-11-28); a busca por nome, contato e final de número é toda `?q=` | — | — |
| POST | `/pessoas` | `{name, contact?}` | 201 `Pessoa` — **`contact` volta normalizado** (E.164 se telefone canonizável) | Bearer | catálogo |
| PATCH | `/pessoas/{id}` | `{name?, contact?}` (RawMessage, AD-003) | 200 `PessoaDetail` — `contact` normalizado; campo enviado = mutação + audit (D10) | Bearer | catálogo |
| POST/PATCH | `/membros`, `/membros/{id}` | `telefone` | 201/200 `MembroView` — `telefone` normalizado (só aparece para secretário, BR-MBR-007/009) | Bearer | `requireSecretario` (sem mudança) |

Erros pt-BR: `400 "informe um texto para buscar"` (`q` ausente ou vazio; substitui `informe nome ou contato para buscar`), `403` do `requireCatalogo` antes de qualquer I/O (§5). `Pessoa.phoneKeyRev` **não** é exposto (`json:"-"`); `Pessoa.phoneKey` continua exposto como hoje.

Sem mudança de CORS, config ou env var.

## Modelo de dados Firestore

- **`pessoas/{id}`**: campo novo **`phoneKeyRev`** (string): dígitos de `phoneKey` invertidos, sem `+`; `""` quando `phoneKey == ""`. Derivado, nunca entrada. Escrito junto com `phoneKey` em todo caminho (garantido por `DerivarContato`, D1). Consultado por range de prefixo; **índice single-field automático**, sem entrada em `firestore.indexes.json`. `contact` passa a guardar o E.164 quando telefone canonizável (D1); o tipo continua `string` livre.
- **`membros/{id}`**: `telefone` (string) passa a guardar E.164 quando canonizável. Sem campo novo, sem índice.
- **`firestore.rules`**: sem mudança (Admin SDK apenas; SPA lê via `apiFetch`).
- **Backfill**: documentos existentes não têm `phoneKeyRev` até a migração (D9). A busca por final só os acha depois dela; igualdade e nome seguem funcionando antes.

## Smoke end-to-end (Playwright)

**Aplica?** Sim — a omnibar muda a interação do `PessoaPicker` em ~12 telas e a feature altera exibição e busca em Caixa, Recepção e Membros.

- **Matriz de acesso por role:** nenhuma rota nova nem guard novo. Sem matriz nova; `smoke.test.ts` segue valendo. O que muda de visibilidade por role é a busca por telefone de filiação em Membros, coberta no happy-path 4.
- **Seed novo?** Reusa seed existente (`seedPessoa`/API de owner, `users.ts` sem role novo). Os testes semeiam suas próprias Pessoas com contato em E.164 e limpam depois (AD-023).
- **R1-B3 — seed com chaves derivadas.** `seedPessoa` (`global-setup.ts:232`) grava **só** `name` e `contact` via REST do emulador (sem `nameFold`, `phoneKey`, `phoneKeyRev`): uma Pessoa semeada assim é invisível à busca do picker. O happy-path 1 semeia com as chaves derivadas explícitas (`nameFold`, `phoneKey`, `phoneKeyRev`, `usernameKey: ""`, `mergedInto: ""`) por um helper novo em `picker.ts` (ex.: `seedPessoaBuscavel`), com número distintivo que nenhum outro smoke usa (`+14165557391`, final `7391`). O caminho real de gravação (`DerivarContato`) fica provado pelo happy-path 2, que cria pela UI. Os happy-paths 3–5 são filtros/exibição client-side e podem usar `seedPessoa`.
- **Arquivo novo** `frontend/e2e/telefone-padrao-busca-final.test.ts`, com os happy-paths:
  1. **Busca por final no picker** (tela de agendamentos, role `atendimento`): pessoa semeada (com chaves, ver acima) com contato `+14165557391`; digitar `7391` na caixa → sugestão mostra `+1 (416) 555-7391` → selecionar → "Vinculado ao catálogo". Digitar `739` → sem sugestões.
  2. **Criar pela omnibar + normalização** (mesma tela e role do 1): digitar um nome inédito → "Criar pessoa" → campos Nome/Contato pré-preenchidos; contato `416 555 7392`, sair do campo → mostra `+1 (416) 555-7392` → Criar → vinculado; buscar `7392` de novo acha a pessoa, conferida **pelo nome** na sugestão (prova que gravou normalizado + `phoneKeyRev`). **R2-W6:** o número antes previsto (`416 555 9876`) é o `TELEFONE` de `membros.test.ts` (`+14165559876`); o final `7392` não é usado por nenhum outro smoke. A Pessoa criada pela UI não tem id semeado: o `afterAll` do arquivo limpa com `clearNonFixturePessoas`, como os demais smokes de catálogo.
  3. **Exibição + filtro do Caixa** (role `almoco`): evento + reserva seedados via REST no padrão de `caixa-tabela.test.ts`/`folha-takeout.test.ts` (`seedEvento`/`seedReserva`; a folha exige reserva take-out), Pessoa com contato `+14165551234` via `seedPessoa`; aparece como `+1 (416) 555-1234` no Caixa; filtrar por `555-1234` acha a reserva. Mesma coluna na folha de take-out.
  4. **Membros — visibilidade por papel:** Pessoa + `membros/{id}` seedados com contato da Pessoa e telefone de filiação **distintos** (L-006, mesmo padrão de `contato-whatsapp.test.ts`). `membros-secretario` filtra por dígitos do telefone de filiação e acha; `membros-voluntario` com os mesmos dígitos (do campo restrito) **não** acha por ele, mas acha pelos dígitos do contato da Pessoa.
  5. **Recepção** (role `atendimento`): agendamento do dia seedado com Pessoa vinculada (padrão de `atendimento.test.ts`); filtrar por dígitos do contato acha o item.
- **R2-W3 — smokes que não usam o picker mas conferem o texto do contato:** `folha-takeout.test.ts:238` e `relatorio-financeiro.test.ts:351,355` fazem `toContainText(<E.164 cru>)`, que deixa de casar quando os passos 26–27 formatam a coluna. `contato-whatsapp.test.ts:348` faz `getByText(TELEFONE_FILIACAO).toHaveCount(0)` com o E.164 cru: depois da formatação essa asserção negativa passa **sempre** (falso conforto) e precisa procurar a forma exibida; o mesmo vale para as asserções positivas em `contato-whatsapp.test.ts:326,342` e `membros.test.ts:241`.
- **Helper e migração dos smokes existentes:** novo `frontend/e2e/picker.ts` (`buscarNoPicker`, `criarPessoaNoPicker`, `selecionarSugestao`) encapsula a interação da omnibar; os smokes que hoje preenchem os campos Nome/Telefone do picker migram para ele (passos dedicados em tasks.md). **R1-W8:** a lista original de 15 esquecia `auditoria.test.ts` (localiza o picker por `getByLabel(/autor/i)`, rótulo que a omnibar deixa de mostrar — ver R1-D1) e `vinculo.test.ts` (`.vinculo-panel input[type=text]` + `option`); os dois entram (17 arquivos).

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `backend/internal/migracaocontatos/plano.go` | Planeja a migração por documento (puro: recebe snapshots, devolve ações e contagens) |
| `backend/internal/migracaocontatos/executar.go` | Executa o plano: uma `RunTransaction` por documento, audit no mesmo commit quando o valor de negócio muda |
| `backend/internal/migracaocontatos/relatorio.go` | Relatório pt-BR só com contagens e ids (nunca telefone) |
| `backend/internal/migracaocontatos/*_test.go`, `*_integration_test.go` | Unit sem emulador (plano, relatório) + integração (idempotência, audit, tombstone) |
| `backend/cmd/migrar-contatos/main.go` (+ `main_test.go`) | Binário fino: flags `--nuvem`, `--producao`, `--aplicar`, `--backup`; sem `godotenv.Load()` (mesma razão do `cmd/importar`) |
| `.claude/procedures/MIGRACAO_CONTATOS.md` | Runbook: ensaio no emulador → `test-evinha` → produção, com backup prévio e leitura do relatório |
| `frontend/src/lib/buscaContato.ts` (+ `.test.ts`) | `casaDigitos` para os filtros client-side |
| `frontend/e2e/picker.ts` | Helper Playwright da omnibar (`buscarNoPicker`, `criarPessoaNoPicker`, `selecionarSugestao`) |
| `frontend/e2e/telefone-padrao-busca-final.test.ts` | Smoke da feature (5 happy-paths) |

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/pessoas/service.go` | `CanonPhone` (11 dígitos); `PessoaData`/`snapToPessoa` (`phoneKeyRev`); Create/Update/`PreencherContatoSeVazio` via `DerivarContato`; `buscarContato` (igualdade ou sufixo), `SearchByContato`, novo `SearchOmnibar`, helpers de nome/sufixo |
| `backend/internal/pessoas/contato.go` | `NormalizarContato`, `ContatoDerivado`, `DerivarContato`, `reverterDigitos`; remove `DerivarChavesContato` ao fim |
| `backend/internal/pessoas/types.go` | `Pessoa.PhoneKeyRev` (`json:"-"`) |
| `backend/internal/pessoas/handler.go` | `q` no `searchPessoas`; exatamente um parâmetro; mensagens pt-BR |
| `backend/internal/pessoasmerge/service.go` | `DerivarContato` no target; normaliza `consolidado.Telefone`; `snapToPessoa` local lê `phoneKeyRev` (R1-W1) |
| `backend/internal/membros/service.go` | `CreateMembro`/`UpdateMembro` normalizam `telefone` |
| `backend/internal/carga/producao.go` | função de abertura de produção para a migração (barreiras sem conferência de planilha) |
| `backend/internal/importacao/ator.go`, `executar.go`, `catalogo.go`, `trava.go`, `catalogo_test.go` (+ testes de ator) | Pessoa sintética renomeada para "Migrações de sistema"; `legadaMaisAntiga` **e** a exclusão de `CarregarCatalogo` reconhecem o nome antigo e o novo (R1-B1); leitor exportado da trava para a migração (R1-W2, sem trava → `false`, R2-N3); inspetor só-leitura do ator para o dry-run (R2-W5) |
| `backend/internal/pessoasmerge/merge_integration_test.go`, `backend/internal/pessoas/pessoas_integration_test.go` (38 chamadas hoje) | chamadas a `SearchByNome`/`SearchByContato` migram para `SearchOmnibar` |
| `docs/business-rules/controle-de-acesso.md` (BR-ACL-018), `membros.md` (§contact), `atendimento-fraterno/agendamentos.md` (BR-AF-AGD-021), `docs/journeys-reservador-af.yaml`, `docs/journeys-reservador-feijoada.yaml` | rotas `?nome=|contato=` → `?q=` |
| `backend/internal/pessoas/*_test.go`, `membros/*_test.go`, `pessoasmerge/*_test.go`, `handler_test.go` | vetores, normalização, sufixo, omnibar, handler `q`, regressão de `usernameKey`/`phoneKeyRev` na mesclagem |
| `justfile` | recipe `migrar-contatos` (emulador, mesmo desenho de `importar`) |
| `frontend/src/lib/contato.ts` (+ `contato.test.ts`) | `guessE164` (11 dígitos), `canonPhone`, `normalizarContato`, `formatarTelefone`, `formatarContato`, `contactLink().display` |
| `frontend/src/lib/api.ts` (+ `api.test.ts`) | `searchPessoas(q)`; remove `searchPessoasByNome`/`ByContato` (único consumidor era o picker) |
| `frontend/src/lib/components/pessoas/PessoaPicker.svelte` (+ `.test.ts`) | Reescrita para omnibar (D6) |
| `frontend/src/lib/caixaTable.ts` (+ teste) | `filterBySearch` usa `casaDigitos` |
| `frontend/src/lib/membros.ts` (+ teste) | `filterMembrosByNome` → `filterMembros` (nome ou dígitos de `contact`/`telefone`) |
| `frontend/src/routes/(app)/membros/(filiacao)/+page.svelte` | usa `filterMembros`; rótulo "Buscar por nome ou telefone"; exibe contato formatado |
| `frontend/src/routes/(app)/membros/(filiacao)/[id]/+page.svelte` | contato e telefone de filiação formatados |
| `frontend/src/routes/(app)/membros/pessoas/+page.svelte` | edição: campo inicia formatado, "sujo" por `normalizarContato`; exibição formatada |
| `frontend/src/routes/(app)/atendimento/recepcao/+page.svelte` | filtro por nome **ou** dígitos do contato |
| `lib/components/pessoas/VinculoPessoaControl.svelte`, `routes/(app)/atendimento/agendamentos/+page.svelte` | exibição de identidade formatada; campo de correção/edição inicia formatado (R1-W4) |
| `lib/components/pessoas/VinculoPessoaControl.test.ts`, `AdminUserRow.test.ts`, `AdminUserCard.test.ts`, `PessoaUsuarioCard.test.ts` | `vi.mock("$lib/api")` troca `searchPessoasByNome`/`ByContato` por `searchPessoas` (R1-W9) |
| `specs/STATE.md` | AD novo: contato gravado em E.164 (supersede da nota "o contato cru continua gravado como veio" do quick fix 2026-09-23 e de BR-AF-AGD-020), `?q=` no lugar de `?nome=|contato=`, ator "Migrações de sistema" (R1-W10) |
| Superfícies de exibição: `almoco/caixa/+page.svelte`, `almoco/eventos/[id]/reservas/+page.svelte`, `(print)/almoco/folha-takeout/+page.svelte`, `(print)/almoco/relatorio-financeiro/+page.svelte`, `atendimento/servicos-mensais/+page.svelte`, `CheckinPasseCard.svelte`, `AgendamentoCard.svelte`, `MergePessoasPanel.svelte` | `formatarContato(...)` no texto do contato/telefone |
| 17 smokes e2e que preenchem o picker (`auditoria`, `vinculo`, `af-atendente`, `atendimento`, `catalogo-pessoas`, `catalogo-pessoas-crud`, `catalogo-pessoas-consistencia`, `contato-whatsapp`, `membros`, `passes`, `pessoas-merge`, `reservas`, `reservas-anotacao-vagas`, `vinculo-editavel`, `vinculo-obrigatorio-almoco`, `caixa-produtos-inline`, `caixa-tabela`) | migram para `picker.ts`; asserções de texto de contato passam ao formato exibido |
| `frontend/e2e/folha-takeout.test.ts`, `frontend/e2e/relatorio-financeiro.test.ts` | asserções `toContainText` do contato passam ao formato exibido (R2-W3; não usam o picker) |
| `docs/business-rules/atendimento-fraterno/agendamentos.md` (BR-AF-AGD-020) | gravação normalizada, exibição formatada, busca por final; tabela de roteamento intacta |

## Dependências entre passos

(Numeração de `tasks.md`.)

- **Backend**, em série no pacote `pessoas`: 1 (`CanonPhone`) → 2 (`DerivarContato`/`NormalizarContato`, com a assinatura antiga como wrapper para a build continuar verde) → 3 (`PhoneKeyRev` no tipo/persistência) → 4 (Create/Update/Preencher) → 5 (mesclagem + remove a assinatura antiga) → 7 (busca/omnibar) → 8 (handler) → 9 (integração de `pessoas`).
- 6 (membros) depende de 2; 10 (integração de membros) depende de 6 e 5.
- **Migração**: 11 (plano) depende de 2–3; 12 (relatório) depende de 11; 13a (renome do ator sintético no `importacao`) é independente; 13 (execução) depende de 11–12, 13a e 4; 14 (barreiras de produção) é independente de 11–13; 15 (binário) depende de 13 e 14; 16 (justfile) e 17 (runbook) dependem de 15; 18 (teste do ator renomeado) depende de 13a e 13.
- 9b (migração dos testes de `pessoasmerge` que chamam `SearchBy*` + remoção dos wrappers públicos `SearchByNome`/`SearchByContato`, R2-W1) depende de 7, 8 e 9.
- **Frontend, remoção das funções antigas (R2-W2):** o passo 21 só **adiciona** `searchPessoas`; `searchPessoasByNome`/`ByContato` saem de `api.ts` no passo 23, depois que o picker (22) e os `vi.mock` (23) deixam de usá-las — senão `npm run check` quebra entre 21 e 23.
- **Frontend**: 19 (`contato.ts`), 20 (`buscaContato`) e 21 (`api.ts`) são independentes entre si. 22 (picker) depende de 19 e 21; 23 depende de 22. Exibição 24–33 depende de 19. Filtros 34–37 dependem de 20 (e 35 também de 19).
- **Backend → frontend**: 21/22 só funcionam contra o servidor depois de 7–8. Os testes de unidade do frontend usam mocks e não esperam o backend.
- 31b/31c (VinculoPessoaControl, edição de identidade em agendamentos) dependem de 19.
- **E2E (38–54c)** depende de tudo: backend 1–10, frontend 19–37. A migração dos smokes existentes (40–54) depende do helper (38).
- **Docs** (55, 55b, 55c) depende de 8 e 22. O gate final (56) depende de todos.

## Paralelização

- Trilha backend (1→10), trilha de migração (11–18) e trilha frontend (19–37) são independentes até o e2e.
- Dentro do backend: 6 (membros) pode rodar em paralelo a 4–5; a migração (11–13) em paralelo a 7–9, depois de 4; 14 (barreiras de produção) em paralelo a qualquer outro.
- Dentro do frontend: 19, 20 e 21 são independentes entre si (arquivos distintos). Os passos de exibição (24–33) e de filtro (34–37) são independentes entre si — um arquivo cada —, mas dependem de 19/20 como indicado acima.
- **File locks (não paralelizar):** `pessoas/service.go` (1, 3, 4, 7, 9b), `pessoas/contato.go` (2, 5), `frontend/src/lib/api.ts` (21, 23), `pessoasmerge/service.go` (5 apenas), `membros/service.go` (6 apenas), `frontend/src/lib/contato.ts` (19 apenas), `PessoaPicker.svelte` (22 e 23 em série), `almoco/caixa/+page.svelte` (passo de exibição 24 **antes** do smoke que o toca, 53), `caixa-tabela.test.ts` (54 depois de 34), `membros/(filiacao)/+page.svelte` (36 apenas), `atendimento/agendamentos/+page.svelte` (31c apenas), `VinculoPessoaControl.svelte` (31b; o `.test.ts` dele no 23).
- A migração dos 17 smokes existentes (40–54b) e o ajuste dos 2 de texto (54c) são paralelizáveis por arquivo depois do helper (38), mas todos rodam contra o **mesmo emulador**: executar em série para evitar interferência entre testes.

## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar:

- **R1 — Inferência passa a ser gravada e é irreversível.** Hoje a heurística só decide a chave; depois da migração o valor inferido vira o dado. Um fixo brasileiro de 10 dígitos digitado sem `+55` foi lido como `+1` e continuará assim. Mitigação: dry-run com sub-contagem por origem (explícito / inferido `+1` / inferido `+55`), ensaio em `test-evinha` antes de produção, backup (export do Firestore) obrigatório em `--producao --aplicar`. Os ids de produção a conferir saem do relatório (só ids).
- **R2 — Sincronização da omnibar com o pai.** `name`/`contact`/`pessoaId` são `$bindable` e o pai os reseta (após salvar um form, prefill por query-param, remarcação). A caixa interna precisa refletir resets externos sem apagar o texto enquanto a pessoa digita, e sem laço de efeitos. Ponto mais frágil do frontend; precisa de testes de componente para reset externo, prefill e edição-após-seleção.
- **R3 — Melhoria barata na inferência (decisão do user).** Número de 10 dígitos começando com `0` ou `1` **não pode** ser NANP (código de área nunca começa com 0/1), logo é brasileiro (`+55`, DDD 11–19). Isso corrigiria os fixos de São Paulo sem `+55`. Não está no Analyst. **Decidido pela Liz em 2026-11-28: não incluir.**
- **R4 — Chaves sem audit na migração.** Reparar só `phoneKey`/`phoneKeyRev` (sem mudar `contact`) não gera audit, porque nada de negócio muda; o precedente de backfill de chave derivada não existe no STATE. **Decidido pela Liz em 2026-11-28: reparo só de chaves não gera audit** (audit continua sendo criado sempre que `contact` ou `telefone` muda). O Critic ainda deve conferir se isso é compatível com AD-002.
- **R5 — Ator do audit da migração (resolvido pela Liz, 2026-11-28).** Reusa a Pessoa sintética do importador, renomeada para "Migrações de sistema" (D9). Riscos que sobram: (1) o renome toca o `importacao` (`ator.go`, `executar.go`, fixtures de `catalogo_test.go`) — `legadaMaisAntiga` precisa reconhecer os dois nomes, senão um banco com a Pessoa antiga e sem o documento de controle criaria uma segunda; (2) a Pessoa sintética tem os quatro papéis fixos (inclui `gestao: admin`) e não tem login, então o renome via `UpdatePessoa` usa o próprio `Principal` dela; (3) migração e importador concorrentes poderiam criar dois atores — mitigado só pelo runbook (ferramentas de operador, nunca em paralelo).
- **R6 — Espelhos Go↔TS.** `CanonPhone`/`NormalizarContato` (Go) e `guessE164`/`canonPhone`/`normalizarContato` (TS) precisam concordar nos vetores, incluindo o 11-dígitos corrigido e `caExceptions`/`CA_EXCEPTIONS`. Tabela replicada verbatim nos dois lados; qualquer vetor novo vai nos dois.
- **R7 — Raio de explosão dos smokes.** 17 arquivos e2e tocam os campos Nome/Telefone do picker. O helper `picker.ts` concentra a interação; sem ele cada teste reimplementa a omnibar.
- **R8 — Identidade do importador.** A correção dos 11 dígitos muda `CanonPhone`, que alimenta a Regra 1 de identidade (`importacao/identidade.go`, `plano.go`); fixtures de `importacao` com 11 dígitos começando com 1 precisam ser revisadas (passo 1 inclui `go test ./internal/importacao/...`).
- **R9 — `contact` do picker pode vir formatado.** Ao sair do campo Contato, o texto formatado vira o valor da prop. Consumidores sempre trataram `contact` como texto livre e o backend normaliza, mas qualquer comparação por igualdade com o contato persistido num consumidor deve usar `normalizarContato`. Conferir os 12 consumidores (o passo 22 inclui a varredura).
- **R10 — Prod barriers em `carga/producao.go`.** Mexe no único arquivo com o id de produção e em código de barreira crítico; precisa de teste unitário por barreira (mesmo padrão de `producao_test.go`) e leitura atenta do Critic.
- **R11 — Resultados ilimitados.** A busca por final não tem `Limit`; com 4 dígitos o número esperado de colisões é minúsculo (~centenas de Pessoas), mesma ordem de grandeza da busca por prefixo de nome. Sem teto agora; revisitar se o catálogo crescer por ordens de grandeza.
- **R12 — Busca por final antes da migração.** Documentos sem `phoneKeyRev` não aparecem na busca por final. O runbook impõe a ordem backend → migração → conferência.
- **R13 — Número completo com país inferido diferente do gravado (R2-N6, limitação aceita, sem mudança).** Entrada que canoniza vai só por igualdade (Analyst §Busca). Um fixo brasileiro gravado com `+55` explícito (`+551134567890`), buscado pelos 10 dígitos nacionais (`1134567890`), canoniza como `+1…` e não acha; nem cai no sufixo. Buscar pelos últimos 4–9 dígitos acha. Mesma raiz da limitação mantida em D3/R3; registrado para o runbook/ajuda não prometer o contrário.

**Questões resolvidas com o user (2026-11-28):** D10 (manter precedente: reenvio gera audit), R3 (regra 0/1 → `+55` fora do escopo), R4 (reparo só de chaves sem audit), R5 (reusar a Pessoa sintética, renomeada "Migrações de sistema"), remoção de `?nome=`/`?contato=`, textos da omnibar ("Buscar pessoa por nome ou telefone", "Criar pessoa") aprovados, o termo interno "omnibar" mantido, e R1-D1 (rótulo da Auditoria: `AuditFilter` passa `label="Autor"`, opção a). Nenhuma questão em aberto neste documento.

## Checklist do Architect

- [x] Abordagem encaixa no padrão handler/service/types existente
- [x] Contrato de API definido antes de qualquer código
- [x] Mudança de Firestore identificada (campo `phoneKeyRev`; sem índice composto, sem mudança de rules)
- [x] Auth + checagem de role antes de I/O incluídas no plano (`requireCatalogo`/`requireSecretario` já cobrem; busca nova herda a checagem)
- [x] Mutação com audit usa batch/transaction (migração: `RunTransaction` por documento com audit no mesmo commit; reparo só de chaves sem audit — R4)
- [x] CORS considerado — sem mudança
- [x] Plano de teste cobre service (sem emulator), handler (httptest), integration (emulator) — ver tasks.md
- [x] Smoke e2e decidido explicitamente (aplica; 5 happy-paths + helper + migração dos 17 smokes existentes)
- [x] Nenhum passo modifica vários arquivos não relacionados
- [x] Oportunidades de paralelização e file locks declarados
- [x] Frontend: omnibar não usa `goto()` nem guard reativo; nenhuma mudança de logout ou store (`if (browser)` não se aplica)
- [x] pt-BR em mensagens de erro retornadas e em strings de UI
