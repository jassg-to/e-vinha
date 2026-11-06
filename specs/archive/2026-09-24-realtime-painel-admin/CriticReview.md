# Critic Review: Painel admin em tempo real

> Fase 3 — Stress-test do plano. Aprovado antes de codar.
> Duas rodadas. Round 1 = autocrítica (lógica, corridas, lacunas de desenho, com conferência no código).
> Round 2 = passe de verificação pelo checklist de 31 itens do `sdd-fortalecer` (símbolos, paths, visibilidade de pacote, testes × emulador, docs).
>
> ⚠️ **Limitação desta execução (2026-09-24):** a Round 2 foi feita **na mesma janela de contexto** da Round 1, não por um Agent fresh-eyes independente. O harden rodou como subagente com instrução explícita de não criar subagentes próprios. Foi o fallback (b) do `sdd-fortalecer` ("Round 2 manual, reconhecendo o risco de blind spot"). Para reduzir o viés, a Round 2 seguiu item a item o checklist e conferiu cada suposição no código (resultados abaixo). Se a Liz quiser a garantia completa, rodar um verification pass (estado S2) com Agent fresco antes do `sdd-codificador`.

## Round 2 (checklist de verificação) — findings

Achou 3 blockers e 2 warnings que a Round 1 não pegou, todos erros de verificação (visibilidade de pacote Go, dependência escondida de emulador, filtros de teste). Todos aplicados.

### Round 2 Blockers (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-B1 | O passo 11 não compilaria: `handler_test.go` é `package admin_test`, e um fake de streamer ali precisa declarar `Sessao(..., sink eventoSink)` com o tipo **não exportado** do parâmetro. | `Architect.md` §Contrato ("Interfaces exportadas"), tabelas de arquivos; `tasks.md` passos 8, 10, 11 (`EventoSink`, `UsuariosStreamer` exportadas) |
| R2-B2 | O teste de 403 do passo 11 dependeria do emulador: o `buildTestRouter` existente usa `pessoas.InjectPrincipal`, que chama `ResolvePrincipal` (leitura do Firestore). E sem `ComStream` a rota responde 503 antes do gate, então o 403 nem seria alcançado. Viola testing.md §1. | `Architect.md` tabela "Arquivos a modificar" (`handler_test.go`) + `usuarios_stream.go` (construtor sem I/O); `tasks.md` passos 8 e 11: router próprio com `pessoas.WithPrincipal` + `ComStream(admin.NewStreamService(nil, nil, nil))` |
| R2-B3 | O passo 13 (d) usa `hub.ativo()` e `streamConfig`, não exportados, mas os testes de integração do `admin` são `package admin_test`. Os helpers `clearAllP5`/`newTestClient` também não seriam visíveis de `package admin`. | `Architect.md` "Arquivos a criar"; `tasks.md` passo 13: arquivo em `package admin` (precedente: `membros`, `pessoas`, `pessoasmerge`), helpers próprios, `t.Cleanup` das sessões, nomes `TestIntegration_UsuariosStream_*` |

### Round 2 Warnings (aplicados)

| ID | Finding | Aplicado em |
|----|---------|-------------|
| R2-W1 | Risco de apagar os dados da spec paralela no emulador compartilhado **fora** dos passos de integração: `-run Stream` casaria com os `TestIntegration_UsuariosStream_*`; `-run Handler` casaria com `TestHandler_SyncUser_ValidToken_Returns200`, que chama `clearAllP5`; o passo 4 (`go test ./internal/admin/`) e o passo 30 (`just be` → `just test`) rodam integração contra **qualquer** emulador de pé (o `testsupport` preenche as vars). É o incidente de testing.md §3 (2026-09-23). | `tasks.md`: aviso no topo ("Regra do emulador compartilhado"); filtros ancorados (`^TestHub`, `^TestStream`, `^TestHandler_Stream`) nos passos 7, 9 e 11; passos 4 e 30 reescritos; `Architect.md` §Paralelização |
| R2-W2 | O `gcloud run deploy` sem `--timeout` **preserva** o valor configurado no serviço, não reaplica o default de 300s. Se alguém o baixou pelo console para menos de 240s, os streams são cortados antes da rotação. | `Architect.md` R1 (complemento); `tasks.md` passo 31 (conferir o timeout no console de `test` e `prod`) |

### Round 2 Notes

| ID | Nota | Decisão |
|----|------|---------|
| R2-N1 | O texto do smoke dizia "streaming por `fetch` através do Vite dev server". Não há proxy: o SPA em :5173 chama a API em :5172 direto (cross-origin, `scripts/e2e-ci.sh`). | Aplicado (`Architect.md` §Smoke) |
| R2-N2 | `docs/journeys-admin-delegador.yaml` descreve a jornada da lista do painel (~linha 118) e não saberia do tempo real. | Aplicado: `tasks.md` passo 28b novo; `Architect.md` "Arquivos a modificar" |
| R2-N3 | O passo 20 pedia coverage ≥ 70% sem dizer o comando. | Aplicado (`npm run test:coverage`) |
| R2-N4 | Em dev (HTTP/1.1 em `localhost:5172`), o Chrome limita ~6 conexões por host, e cada aba de `/admin` em primeiro plano segura uma. | Não aplicado: abas em segundo plano abortam o stream (D7), e em `test`/`prod` o front-end do Google fala HTTP/2 com o browser. Risco residual só de dev. |
| R2-N5 | O Vitest usa `jsdom`; `ReadableStream`/`TextDecoder`/`Response` devem vir dos globais do Node 24, mas não foi executado. | Aplicado como instrução de contorno no passo 20 (importar de `node:stream/web`/`node:util` no próprio teste se faltar) |

### Round 2 sobrescreveu Round 1

Nenhum conflito. As correções da Round 2 se somam às da Round 1.

### Suposições do spec que VERIFIQUEI no código

- `cloud.google.com/go/firestore` v1.22.0: `Query.Snapshots`, `DocumentRef.Snapshots`, `DocumentSnapshot.UpdateTime`, `Client.GetAll` existem; a semântica de retry do iterador está em R1-W5.
- `firebase.google.com/go/v4` `auth.Token.Expires` (int64) chega pelo `fbclient.TokenVerifier` do middleware.
- `pessoas.ResolvePrincipal(ctx, uid) (Principal, error)` existe e atravessa a cadeia de mesclagem; `pessoas.WithPrincipal` existe (usado pelo fix R2-B2).
- chi v5.0.12: o wrapper do `chimw.Logger` implementa `Flush` e `Unwrap`, então `http.NewResponseController` alcança o writer real para `Flush` e `SetWriteDeadline`.
- CORS: `corsMiddleware` roda antes do `Authenticator`, responde `OPTIONS` com 204 e lista `Authorization`. Nada muda.
- `main.go`: `pessoasSvc` é criado **depois** do `adminHandler` hoje; o passo 12 já prevê mover.
- Os 4 arquivos de teste com fixture de `PessoaUsuario` (`AdminUserRow`, `AdminUserCard`, `UserRoleControl`, `PessoaUsuarioCard`) existem, e não há outro construtor de `PessoaUsuario` no frontend.
- Todos os `{#each}` da página e do `PessoaUsuarioCard` são keyed (`pessoaId`, `login.uid`), então trocar o array preserva o estado local (D11).
- `--m3c-primary` existe em `tokens.css`; `SvelteSet` já é usado no projeto.
- Playwright roda com `workers: 1` e `fullyParallel: false`; a API de e2e é `http://localhost:5172` (`scripts/e2e-ci.sh`, `backend/.env.example`).
- `just test` = `go test -p 1 ./...` sem `-race`; `gcc` presente (o `-race` do passo 30 funciona nesta máquina).
- `specs/STATE.md`: corpo até AD-064, L-017; cabeçalho desatualizado ("AD-063, L-017").

### Suposições que NÃO consegui verificar (riscos residuais)

- Buffering de SSE no front-end do Cloud Run (R1): só o passo 31, ao vivo.
- O timeout real configurado nos serviços de `test`/`prod` (R2-W2): só pelo console (não há `gcloud` nesta máquina).
- O emulador do Firestore entregar os snapshots do `Listen` para o Admin SDK do Go com a latência esperada (<5s): o passo 13 prova.

---

## Round 1 (autocrítica) — findings

Veredito da Round 1: **Precisa revisão → revisado.** 3 blockers e 6 warnings, todos aplicados. Desenho geral (SSE via fetch, hub por instância amarrado a request, revalidação por evento, `versao`) confirmado; as correções são de corridas nas bordas e de robustez, sem redesenho.

### Round 1 Blockers (aplicados)

| ID | Lente | Finding | Aplicado em |
|----|-------|---------|-------------|
| R1-B1 | Concorrência | **Janela cega na partida do hub.** O assinante novo disparava o recálculo na hora, em paralelo com o estabelecimento do listener de `users`. Uma conta criada depois da leitura do recálculo e antes do 1º snapshot entra no snapshot inicial, que é tratado como população (não como mudança), e fica fora da lista até o próximo evento ou rotação (≤4 min). Viola o requisito obrigatório (~5s), e a janela se repete a cada rotação de um viewer sozinho (15×/h). | `Architect.md` D2 + D3 ("Partida sem janela cega"); `tasks.md` passos 6 e 7 (sinal `pronto`; recálculo inicial adiado até ele; teste) |
| R1-B2 | Segurança | **Mesma janela no vigia de acesso.** Perda de `gestao` entre o `ResolvePrincipal` do middleware e o snapshot inicial dos dois listeners de documento cai no snapshot inicial (que não gera sinal) e só seria vista pela rede de segurança de 60s, contra os ~5s exigidos. | `Architect.md` D4.2 + D9 (+2 leituras/conexão); `tasks.md` passos 8 e 9 (sinal `pronto` do vigia → 1 revalidação; teste) |
| R1-B3 | Robustez / custo | **`tokenExp` zero vira laço de reconexão.** `TokenExpiresFromContext` devolve zero quando ausente; `min(agora+240s, time.Time{})` cai no passado, a sessão emite `rotacao` na hora e o cliente reconecta sem backoff, indefinidamente (~2N+ leituras por volta). | `Architect.md` D4.5 (zero é ignorado) + D7 (freio: `rotacao` antes de qualquer `lista` = falha, com backoff); `tasks.md` passos 8, 9, 19 e 20 |

### Round 1 Warnings (aplicados)

| ID | Lente | Finding | Aplicado em |
|----|-------|---------|-------------|
| R1-W1 | Consistência de UI | **GET × stream na página.** O `reload()` (GET) e o stream correm juntos no `onMount` (e no pós-vínculo). Como a filiação vem da lista recebida, um GET mais velho que chegue depois de uma `lista` do stream **remove** uma conta nova, que só volta no próximo evento ou rotação. | `Architect.md` D10 ("GET × stream"); `tasks.md` passo 25 (contador de `lista`s; GET descartado se o stream aplicou algo depois do disparo) |
| R1-W2 | Vazamento | **Escrita pode bloquear para sempre.** Sem `WriteTimeout` (e ele não pode existir), uma escrita para cliente travado prende o goroutine da sessão: rotação, revalidação e desassinatura param, e o hub fica com assinante fantasma. | `Architect.md` D5 ("Prazo de escrita") + §Contrato; `tasks.md` passo 10 (`SetWriteDeadline` de 10s antes de cada escrita) |
| R1-W3 | API do SDK | **`Stop()` não é seguro em concorrência com `Next()`** (doc e código do firestore v1.22). "O último cancela o listener" precisava dizer como: cancelar o ctx e deixar o `Stop` no goroutine do `Next`; classificar cancelamento por `ctx.Err()`, não pelo tipo do erro. | `Architect.md` D3 ("Parar o listener"); `tasks.md` passos 6 e 8 |
| R1-W4 | Svelte | **`onMount` precisa ser síncrono** para o cleanup valer. Um callback `async` (fácil de escrever para dar `await reload()`) devolve Promise, o Svelte ignora, e o stream fica aberto depois de navegar. | `Architect.md` "Arquivos a modificar" (`+page.svelte`); `tasks.md` passo 25 |
| R1-W5 | Pendência R2/R3 do Architect | **Semântica de erro do iterador e limite do `GetAll`, conferidos no código-fonte** (`watch.go`/`isPermanentWatchError`, `client.go`): `Unknown`/`DeadlineExceeded`/`ResourceExhausted`/`Internal`/`Unavailable`/`Unauthenticated` e EOF são re-tentados dentro do iterador com backoff; falha ao **abrir** o stream não é re-tentada; o erro devolvido é *sticky*. Em indisponibilidade transitória os eventos atrasam **sem erro**, e a rotação (≤4 min) limita isso. O `GetAll` manda todos os refs num único `BatchGetDocuments`, sem fatiar, então os lotes de 100 do passo 4 são a proteção, e bastam. | `Architect.md` R2, R3, D6 ("`GetAll` conferido") |
| R1-W6 | Segurança | **Revogação de sessão (pendência R7): mantida a paridade.** O canal longo não abre janela maior que a de qualquer endpoint: cada reconexão (≤240s) exige um ID token que só se renova com refresh token válido, então após revogação o stream vive no máximo o que resta do token atual (≤1h), igual a toda a API. Checar revogação só no stream criaria assimetria sem fechar a janela nos outros endpoints. O caminho operacional (tirar `gestao`) tem os ~5s garantidos. | `Architect.md` D4.6 + R7 (raciocínio registrado); nenhuma mudança de código |

### Round 1 Notes

| ID | Nota | Decisão |
|----|------|---------|
| R1-N1 | `sort.Slice` é instável: duas pessoas com o mesmo nome trocariam de lugar a cada push. | Aplicado: desempate por `PessoaID` (`Architect.md` D6; `tasks.md` passo 4) |
| R1-N2 | `realcados` como `$state(new Set())` mutado não é reativo no Svelte 5. | Aplicado: `SvelteSet` (precedente em `ReservaItemsEditor.svelte`) ou `Set` reatribuído (passo 25) |
| R1-N3 | Sem log, não há rastro no Cloud Logging de que o tempo real está vivo. | Aplicado: `log.Printf` no início, parada e falha do hub (D3; passo 6) |
| R1-N4 | **Numeração da AD (pendência R8).** Corpo do `STATE.md` vai até AD-064 (registrada); `import-modular-por-fonte` reservou AD-066 a AD-070 e registra que a 065 é desta spec. **Sem colisão.** Mas o passo 29 dizia "reconferir o maior e usar o próximo", o que daria AD-071 se a outra spec gravasse primeiro. | Aplicado: passo 29 usa AD-065 fixa (só troca se a 065 existir no corpo); cabeçalho recalculado do corpo; `Architect.md` R8 |
| R1-N5 | Faltava estratégia de rollback. | Aplicado: `Architect.md` §Rollback (frontend primeiro; `versao` aditivo e ausente = 0) + passo 17 |
| R1-N6 | Custo (D9) com as correções: +2 leituras por conexão (revalidação de partida do vigia), ~2.350/h por viewer em vez de ~2.300. Continua "~2,5 mil/h". | Aplicado na tabela de D9 |

### Lentes sem finding material

- **Escopo/Analyst × Architect:** o stretch parcial (D8) está dentro da delegação explícita do Analyst; "Filtros ativos continuam valendo", "não destruir interação em curso" (each keyed) e "custo zero sem viewer" (hub sem *linger*) estão atendidos.
- **Firestore rules/índices:** nenhuma coleção, regra ou índice novo; confirmado.
- **AD-011:** o hub e o vigia usam o cliente injetado; `just api`/`test-emu`/`e2e-ci` injetam as vars.
- **pt-BR:** aviso da faixa e 503 em pt-BR; o wire SSE não carrega texto de UI.
- **Pendência do emulador compartilhado:** o Architect já tinha a nota; a Round 2 (R2-W1) mostrou que ela não bastava e a reforçou.
