# Architect: Painel admin em tempo real

> Fase 2 — Decisões de design. Aprovado antes de codar.
> Checklist de implementação está em tasks.md.

## Abordagem

### Resumo em uma frase

Um endpoint novo `GET /api/v1/users/stream` responde em **SSE** (`text/event-stream`). O SPA o consome com `fetch` + `ReadableStream`, e não com `EventSource`, para mandar o `Authorization: Bearer` de sempre. A cada mudança relevante o backend empurra a **lista inteira** (o mesmo payload do `GET /api/v1/users`). A mudança é detectada por **um listener do Admin SDK na coleção `users`**, compartilhado por instância e vivo só enquanto houver ≥1 stream aberto. A autorização é revalidada **por evento** (listeners de documento em `users/{uid}` e `pessoas/{pessoaId}` do viewer), com uma rede de segurança periódica. A conexão é **rotacionada** pelo servidor a cada ~4 min, e o cliente reconecta com token fresco.

### Fatos de plataforma reconferidos na doc oficial (2026-09-24)

| Fato | Fonte | Consequência |
|---|---|---|
| Timeout de request: **padrão 300s**, máximo 3600s | [Cloud Run — request timeout](https://docs.cloud.google.com/run/docs/configuring/request-timeout) | Um stream aberto é cortado com 504 aos 300s se o servidor não o encerrar antes. Daí a rotação voluntária aos 240s (D5). |
| **Cobrança por request é o padrão**, e a CPU só é alocada durante o processamento de requests | [Cloud Run — billing settings](https://docs.cloud.google.com/run/docs/configuring/billing-settings) | Um listener do Admin SDK só tem CPU enquanto há um request aberto. Por isso a vida do listener é amarrada à dos streams (D3), e não a um goroutine de fundo. |
| **Mínimo de instâncias padrão = 0** (escala a zero) | [Cloud Run — min instances](https://docs.cloud.google.com/run/docs/configuring/min-instances) | Sem stream aberto não há request, a instância pode cair e o custo de tempo real é zero (Q3). Nada no `deploy.yaml` muda. |
| Concorrência padrão = 80 × vCPU (via gcloud) | [Cloud Run — concurrency](https://docs.cloud.google.com/run/docs/about-concurrency) | Cada stream ocupa uma vaga. ≤5 viewers (Q9), mesmo com várias abas, ficam muito abaixo do limite. |
| Cloud Run faz streaming de resposta HTTP/1.1, com SSE citado explicitamente | [Blog Google Cloud — server streaming](https://cloud.google.com/blog/products/serverless/cloud-run-now-supports-http-grpc-server-streaming) | SSE é viável sem mudar a infra. O blog **não** diz nada sobre buffering intermediário, então há um passo de verificação ao vivo no `test` (Riscos R1). |

**Conclusão:** o `deploy.yaml` **não muda**. Os defaults (300s, escala a zero, CPU só em request) são exatamente o que o desenho pressupõe.

### D1 — SSE (via `fetch` streaming) em vez de long-poll

**Escolha: SSE**, com enquadramento `text/event-stream` padrão, consumido com `fetch` + `response.body.getReader()`.

| Critério | SSE via fetch | Long-poll |
|---|---|---|
| Latência de conta nova | Push em <1s depois do evento | <1s se houver uma poll pendurada; mas há um gap entre polls |
| Token | Header `Authorization` normal (fetch aceita header) | Header normal |
| Revalidação de autorização | Código próprio dentro do stream (D4) | Vem "de graça" do middleware a cada round, mas **só** se o round durar ≤5s. Com ≤5s, vira um short-poll pesado: ~720 requests/h/viewer, cada um com `ResolvePrincipal` (2 leituras) e uma linha no `chimw.Logger` |
| Ordem das mensagens | Um canal só, ordem garantida por conexão | Precisa de cursor/versão. Esse cursor é **por instância** (o hub vive em memória), então uma poll que cai em outra instância perde a referência |
| Vida do listener no backend | Amarrada a uma conexão contínua: entre dois eventos sempre há um request aberto e a CPU está alocada | Entre duas polls não há request aberto: a CPU é estrangulada e a contagem de assinantes cai a zero por milissegundos. Seria preciso um *linger* no hub, rodando justamente na janela sem CPU |
| Custo de instância | Instância cobrada enquanto o stream estiver aberto (aceito em Q3) | Igual, na prática, porque a poll fica pendurada |
| Novidade no código | Parser SSE (~40 linhas, função pura testável) + loop de sessão | Protocolo de cursor + linger + reentrada no hub |

O que decide é a **vida do listener sob a cobrança por request** (linha 5). Com SSE, "há um viewer olhando" equivale a "há um request aberto", que por sua vez equivale a "há CPU". Com long-poll essa equivalência quebra a cada round.

**Por que não `EventSource` nativo:** ele não manda header customizado. As alternativas seriam:
- **token na query string**, que vaza para o log de request do Cloud Run (a URL completa vai para o Cloud Logging), para o histórico e para qualquer proxy. Um ID token vale 1h e dá acesso a toda a API. **Rejeitado.**
- **ticket de curta duração** (POST emite um ticket de uso único e o `EventSource` o passa na query). Exige guardar o ticket no servidor (Firestore ou memória), e em memória ele não funciona entre instâncias. **Rejeitado** por complexidade sem ganho.
- **cookie de sessão**: o SPA e a API vivem em origens diferentes (Hosting × `*.run.app`), o que exigiria cookie `SameSite=None` + CSRF, um modelo de auth paralelo. **Rejeitado.**

`fetch` com stream está em todos os browsers-alvo e mantém **um único** modelo de autenticação (Bearer, AD-001). A única coisa que o `EventSource` daria de graça é a reconexão automática, e ela é reimplementada no cliente (D7), já que a política de reconexão precisa mesmo ser nossa (backoff, aviso, pausa em segundo plano).

**CORS:** o request é um `GET` com `Authorization`, então há preflight. O `corsMiddleware` já responde `OPTIONS` e já lista `Authorization` em `Allow-Headers`. A resposta em stream carrega o `Access-Control-Allow-Origin` refletido igual a qualquer outra resposta. **Nada muda**, e os preview channels funcionam pelo mesmo `CORS_PREVIEW_PREFIX`.

### D2 — Detecção de mudança: listener do Admin SDK em `users`, não polling interno

**Escolha:** `fs.Collection("users").Snapshots(ctx)`. É o primeiro uso de `Snapshots(` no backend.

- **Por que `users` e não `pessoas`:** toda conta nova nasce com um `users/{uid}` novo (o `SyncUser` cria `users` + `pessoas` na mesma transação). `users` tem só os logins (N ≈ 5–50, AD-005), enquanto `pessoas` tem o catálogo inteiro (~375+ e crescendo). O snapshot inicial do listener lê N documentos, não o catálogo.
- **Por que não polling interno:** recalcular a lista a cada ~3s custa ~2N leituras por tick. Com N=50, isso dá ~120 mil leituras/h por instância ativa, e sozinho estoura em menos de 30 min a cota gratuita diária de 50 mil leituras do Firestore. O listener só custa leitura quando algo muda.
- **Filtro de relevância (o `lastLoginAt`):** o hub guarda, por uid, uma *impressão* `{pessoaId, displayName, email, photoURL}`. Uma mudança `Modified` cuja impressão não mudou (o caso típico é o login recorrente, que só atualiza `lastLoginAt`) é **descartada** e não gera push. `Added` e `Removed` sempre são relevantes. O primeiro snapshot do iterador (todos os docs como `Added`) só popula as impressões e não é tratado como *mudança*, mas emite um sinal **`pronto`** (ver D3, "Partida sem janela cega").
- **Resposta a um evento relevante:** recalcular a lista inteira e fazer broadcast (D3). Não há delta por linha. O cliente recebe sempre a lista completa, o que torna a ressincronização e o push o **mesmo** código.

### D3 — Hub por instância: um listener, N assinantes, ordem garantida

Vive dentro do pacote `admin` (arquivo novo `usuarios_hub.go`). Ele reusa `listarPessoasUsuario` e os tipos do pacote.

- **Contagem de referências:** `assinar()` registra uma caixa de correio. O **primeiro** assinante inicia o listener de `users` com um context próprio, derivado de `context.Background()` e **não** do request, porque o listener é compartilhado. O **último** a sair cancela o listener. Zero assinantes significa zero listeners, sem *linger*: o critério "custo zero quando ninguém olha" fica verificável em teste (`hub.ativo() == false`).
- **Worker único serializa todo recálculo.** Os gatilhos são (a) um assinante novo e (b) uma mudança relevante em `users`. Um goroutine único do hub recebe os gatilhos, aplica um *debounce* de 300ms (o `SyncUser` e o `VincularLogin` tocam mais de um doc) e chama `listarPessoasUsuario`. O resultado vai para **todos** os assinantes. Como os recálculos são serializados e todo mundo recebe cada resultado na ordem, uma lista mais velha nunca chega depois de uma mais nova na mesma conexão. É isso que fecha a corrida "assinante novo calcula a inicial enquanto um evento chega".
- **Partida sem janela cega (Fase 3, R1-B1):** o recálculo pedido por um assinante novo **enquanto a fonte ainda não está `pronto`** (o 1º assinante, e todo reinício de hub, inclusive a cada rotação de um viewer sozinho) **não roda na hora**: fica pendente até o 1º snapshot do listener chegar, e é o sinal `pronto` que o dispara. Sem isso, uma conta criada entre o recálculo inicial e o estabelecimento do listener entraria no snapshot inicial (tratado como população, não como mudança) e ficaria fora da lista até o próximo evento ou rotação (≤4 min), furando o requisito obrigatório de ~5s. Com a fonte já `pronto`, o recálculo de assinante novo roda imediatamente (com o debounce normal).
- **Parar o listener (Fase 3, R1-W3):** `QuerySnapshotIterator.Stop` **não** é seguro em concorrência com `Next` (doc de `cloud.google.com/go/firestore` v1.22, conferida no código). O hub para o listener **cancelando o ctx**; o goroutine que roda `Next()` é o único que chama `it.Stop()` (via `defer`). Ao voltar de `Next()` com erro, checar **primeiro** `ctx.Err() != nil` → é cancelamento (sai em silêncio, seja o erro `codes.Canceled`, `context.Canceled` ou `iterator.Done`); só senão é falha real.
- **Log (Fase 3, R1-N3):** o hub registra com `log.Printf` o início do listener, a parada (último assinante saiu) e qualquer falha, com o nº de assinantes. É o único rastro no Cloud Logging de que o tempo real está vivo; a sessão não loga por evento.
- **Caixa de correio "último vence"** (canal de capacidade 1): se a sessão ainda não consumiu a lista anterior, ela é substituída pela nova. Não se perde conta nova por coalescência, porque cada mensagem é a lista **completa** (edge case "duas contas em sequência").
- **Erro no listener** (`Next()` devolve erro que não é cancelamento): o hub sinaliza falha a todos os assinantes, que encerram os streams com `event: erro`, e o hub volta a zero. Os clientes reconectam (D7) e o próximo assinante reinicia o listener. *Fail-loud*: nunca fica um listener morto com streams abertos fingindo estar vivos.
- **AD-011:** o hub usa o `*firestore.Client` injetado (o mesmo de `fbclient.FirestoreClient()`) e **nunca** cria cliente próprio. As vars de emulador valem para ele exatamente como para o resto do backend.
- **Várias instâncias:** cada uma tem o seu hub. Um viewer numa instância B recebe os eventos pelo listener de B. Tudo continua correto, só dobra o custo de listener (N leituras iniciais por instância).

### D4 — Autorização: na abertura, revalidada por evento, com rede de segurança

1. **Abertura:** a rota fica no `Group` com `RequirePrincipal`. O service checa `pr.Roles["gestao"]` presente **antes de qualquer I/O** (backend-go.md §5), com o mesmo gate do `ListUsers`, e devolve 403 JSON normal, antes de o stream começar.
2. **Revalidação por evento (≤5s, Q2):** a sessão abre **dois listeners de documento**, `users/{pr.UID}` e `pessoas/{pr.PessoaID}`. Qualquer snapshot depois do inicial dispara `ResolvePrincipal(uid)` (a **mesma** função do middleware, que atravessa a cadeia de mesclagem). O resultado decide:
   - sem `roles.gestao` (ou `Principal` vazio) → `event: encerrado` e fecha;
   - `PessoaID` resolvido diferente do vigiado (login desvinculado, pessoa mesclada) mas ainda com `gestao` → `event: rotacao` e fecha. O cliente reconecta na hora, e a nova conexão vigia a pessoa nova. O vigia é **imutável por conexão**, o que evita reapontar um listener em voo.
   - com `gestao` e mesma pessoa → segue.
   **Revalidação na partida do vigia (Fase 3, R1-B2):** quando os **dois** listeners entregam o snapshot inicial, o vigia emite **um** sinal `pronto`, que dispara um `ResolvePrincipal` como qualquer outro sinal. Motivo: uma perda de acesso que aconteça entre o `ResolvePrincipal` do middleware e o estabelecimento dos listeners cai **dentro** do snapshot inicial (que não gera sinal) e só seria vista pela rede de segurança de 60s, furando os ~5s. Custo: +2 leituras por conexão.
   Custo: 2 leituras por conexão para abrir os listeners, +2 da revalidação de partida, mais 2 por gatilho (raro). Isso é quase zero leitura em regime, contra ~2.400 leituras/h/viewer de um ticker de 3s.
3. **Rede de segurança:** um ticker de 60s também chama `ResolvePrincipal`. Ele cobre um listener de documento que trave em silêncio (sem erro nem evento) e limita esse caso de falha de infra a ≤60s. Em operação normal, quem garante os ≤5s é o item 2.
4. **Erro em qualquer listener de acesso ou no `ResolvePrincipal`** encerra a sessão com `event: erro` (*fail-closed*). Na dúvida, não entrega dado.
5. **Token:** o middleware passa a guardar também a expiração do ID token (`middleware.TokenExpiresFromContext`). A sessão dura no máximo `min(240s, exp − agora)`. Mesmo um cliente que abra o stream com um token prestes a vencer não recebe dado depois do vencimento. **`tokenExp` zero (ausente) é ignorado** e a sessão usa só os 240s (Fase 3, R1-B3): sem essa regra, `min(agora+240s, time.Time{})` cai no passado, a sessão emite `rotacao` na hora e o cliente entra em laço de reconexão (cada volta custa ~2N+ leituras). Em produção o `VerifyIDToken` sempre preenche `Expires`; o zero aparece em stubs de teste e em qualquer caminho futuro que não passe pelo `Authenticator`.
6. **Paridade consciente (revisada na Fase 3, R1-W6 — mantida):** revogação de sessão no Firebase Auth (`revokeRefreshTokens`) **não** é checada, igual ao `GET /users` de hoje (`VerifyIDToken` sem `CheckRevoked`). O canal longo **não** muda o cálculo: a sessão dura ≤240s e cada reconexão passa pelo middleware com um ID token que o cliente só consegue renovar com um refresh token válido. Revogado o refresh token, o stream sobrevive no máximo até o fim do ID token atual (≤1h), **exatamente** a mesma janela que qualquer outro endpoint da API já dá a esse token. O caminho operacional de tirar acesso (remover `roles.gestao`) é o que tem prazo de ~5s, e ele está coberto (item 2). Endurecer revogação é outra feature, que valeria para toda a API; `VerifyIDTokenAndCheckRevoked` só no stream criaria uma assimetria sem fechar a janela nos outros endpoints.

### D5 — Rotação voluntária aos 240s

O servidor encerra o stream com `event: rotacao` aos `min(240s, exp−agora)`, abaixo dos 300s do Cloud Run. Motivos:
- o cliente distingue **fim esperado** (reconecta na hora, sem backoff e sem aviso) de **queda** (backoff e, se persistir, aviso);
- cada reconexão passa de novo pelo middleware inteiro com um token fresco (`refreshToken()` garante ≥5 min de validade), o que é uma segunda rede de segurança da autorização;
- cada reconexão é uma **ressincronização completa**, então mudanças de terceiros fora do escopo do push (D8) aparecem em ≤4 min.

*Alavanca não usada:* `--timeout=3600` no `deploy.yaml` reduziria as rotações em ~10× (menos leituras de recálculo). Ficou de fora porque vale para **todas** as rotas e não é necessária no custo atual (ver D9). Fica registrada como ajuste possível.

Heartbeat: um comentário SSE `: ping` a cada 20s. Ele mantém intermediários sem cortar por ociosidade e faz a escrita falhar rápido se o cliente sumiu (a sessão detecta e limpa). O cliente usa um watchdog: 45s sem nenhum byte → aborta e reconecta.

**Prazo de escrita (Fase 3, R1-W2):** como o servidor não tem `WriteTimeout` (e não pode ter, D5/passo 12), uma escrita para um cliente travado (janela TCP cheia, rede meio-aberta) pode **bloquear** em vez de falhar, e com ela o goroutine da sessão inteiro: rotação, revalidação e desassinatura do hub ficam presas. O `sseSink` chama `http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10*time.Second))` antes de **cada** escrita. Estourou → a escrita devolve erro → a sessão retorna e limpa. (O wrapper do `chimw.Logger` implementa `Unwrap`, conferido em chi v5.0.12, então o `ResponseController` alcança o writer real.)

### D6 — `listarPessoasUsuario` compartilhado + otimização de leitura (sem mudar a saída)

O miolo do `ListUsers` vira `listarPessoasUsuario(ctx)` (sem o gate). Ele é chamado pelo `ListUsers` (depois do gate) e pelo worker do hub. Mudança interna junto com a extração: em vez de `pessoas.Documents(ctx).GetAll()` (o **catálogo inteiro**), lê só as pessoas apontadas por algum `users/{uid}.pessoaId`, com `fs.GetAll(ctx, refs)`. A semântica é idêntica: doc inexistente ou com `mergedInto` → fora, e só entra quem tem ≥1 login apontando para ela. A leitura cai de ~N + catálogo para ~2N por recálculo, o que importa porque o hub recalcula a cada conexão e rotação. Os testes de integração existentes do `ListUsers` são o contrato de não-regressão.

**Ordem estável (Fase 3, R1-N1):** hoje o `sort.Slice` por `Nome` é instável; com a leitura por refs a ordem de entrada muda, e duas pessoas com o mesmo nome poderiam trocar de lugar a cada push (a ordem da lista vem da recebida, D10). O sort passa a desempatar por `PessoaID` (`sort.SliceStable` ou comparador de duas chaves). Só muda a ordem entre nomes iguais, que já era arbitrária.

**`GetAll` conferido (Fase 3, R1-W5):** o `Client.GetAll` do Go v1.22 manda **todos** os refs num único `BatchGetDocuments`, sem fatiar; doc inexistente volta como snapshot com `Exists() == false` (sem erro). O fatiamento em lotes de 100 é, portanto, a nossa proteção, e basta: com N ≤ 50 é um lote só, e acima disso nenhum request fica grande.

### D7 — Cliente: conexão, reconexão, segundo plano, aviso

Módulo `$lib/realtime/usuariosStream.ts` (padrão de `realtime/reservas.ts`: parametrizado, ciclo de vida atado à rota).

- `abrirStreamUsuarios({ onLista, onEstado })` devolve `fechar()`. A página chama no `onMount` e usa o retorno como cleanup.
- **Parser SSE** puro (`parseSSE`), exportado e testado em Vitest: acumula chunks, separa eventos por linha em branco, ignora comentários (`:`).
- **Eventos:** `lista` → `onLista(PessoaUsuario[])`; `rotacao` → reconecta imediatamente; `encerrado` / `erro` / EOF sem `rotacao` / erro de rede / HTTP ≠ 200 → reconecta com **backoff** de 1s, 2s, 4s, 8s, 16s e teto de 30s (±20% de jitter). O backoff zera ao receber uma `lista`.
- **Freio contra laço de rotação (Fase 3, R1-B3):** uma `rotacao` que chegue **antes de qualquer `lista`** na mesma conexão é tratada como falha (entra no backoff), não como fim esperado. Uma rotação legítima sempre vem depois da `lista` inicial; sem o freio, qualquer bug que faça o servidor rotacionar na abertura vira um laço quente de reconexões, cada uma custando ~2N+ leituras.
- **403/`encerrado` não param as tentativas.** Se a perda de acesso for real, o guard do `admin/+layout.svelte` redireciona e o unmount chama `fechar()`. Se foi transitória (falha de `ResolvePrincipal`), a reconexão resolve. `auth.currentUser == null` (logout em curso) → para em silêncio.
- **Estado exposto:** `"conectando" | "ativo" | "pausado" | "indisponivel"`. `indisponivel` = **≥10s contínuos** sem conexão ativa, fora de `pausado`. Uma rotação normal (<1s) nunca acende o aviso. Qualquer `lista` recebida volta para `ativo` e apaga o aviso.
- **Segundo plano (Q4):** `visibilitychange` → `hidden` aborta o fetch, cancela timers e vai para `pausado`. `visible` reabre, e a primeira `lista` da conexão nova é a ressincronização.
- **Encerramento:** `fechar()` aborta o `AbortController`, cancela timers de backoff, watchdog e aviso, e remove o listener de `visibilitychange`. Não sobra nada pendurado no cliente, e do lado do servidor o `ctx.Done()` do request dispara a limpeza.

### D8 — Stretch: entra **parcialmente**, só o que sai de graça do gatilho `users`

Critério do Analyst: entra se não aumentar a complexidade de forma relevante. Como a resposta a qualquer gatilho já é a **lista inteira**, a pergunta real é só **quais mudanças disparam um gatilho**.

| Mudança (stretch) | Toca `users`? | Resultado |
|---|---|---|
| Login **vinculado/desvinculado** | Sim (`VincularLogin`/`DesvincularLogin` reapontam `users/{uid}.pessoaId`) | **Entra, de graça.** Aparece em ≤~1s nos outros painéis |
| **Papel** alterado por outro admin/delegador | Não (só `pessoas/{id}.roles`) | **Fora do push.** Aparece na próxima ressincronização |
| **Nome** editado no catálogo | Não | **Fora do push.** Idem |
| Pessoa **mesclada** (tombstone) | Não (`pessoasmerge` une `uids` na pessoa-alvo, mas **não** reaponta `users/{uid}.pessoaId`) | **Fora do push.** Idem |

**Por que papel/nome/mesclagem ficam fora:** detectá-los exigiria observar `pessoas`. As opções são (a) um listener na coleção inteira, que custa leitura ∝ catálogo a cada início de hub (ou seja, a cada rotação de um viewer solitário) e dispara em toda edição não relacionada do catálogo, incluindo uma importação de centenas de pessoas; ou (b) listeners por documento das ~N pessoas da lista, com um conjunto dinâmico a manter (entra conta, sai conta, mesclagem). As duas são detecção específica, e o Analyst manda deixar isso fora.

**Mitigação que já vem com o desenho:** essas mudanças aparecem em **≤4 min** (rotação, D5), na volta de segundo plano, em qualquer reconexão e junto de **qualquer** evento de `users` (inclusive um login de conta nova). É o "efeito colateral aceito" do Analyst, com um teto explícito.

### D9 — Custo estimado (N ≈ 50 logins, 1 viewer, painel em primeiro plano)

| Item | Leituras/h |
|---|---|
| Rotação a cada 4 min (15×/h): middleware (2) + listeners de acesso (2) + revalidação de partida do vigia (2, D4.2) + recálculo do hub (~2N=100) + reinício do listener de `users` se o viewer está sozinho (N=50) | ~2.350 |
| Rede de segurança de 60s (2 × 60) | 120 |
| Eventos (logins recorrentes: 1 leitura de change no listener, descartada pelo filtro) | desprezível |
| **Total por viewer** | **~2,5 mil/h** |

Cinco viewers durante 2h/dia dão ~25 mil leituras/dia, metade da cota gratuita diária de 50 mil. Se ficar caro, a alavanca é o `--timeout` (D5), sem mudar o código. A instância do Cloud Run fica cobrada enquanto houver stream aberto em primeiro plano (aceito em Q3) e escala a zero sem streams.

### D10 — Anti-flicker: `versao` por linha (resolve o "não voltar ao valor antigo")

**A corrida:** o hub calcula uma lista (lendo `pessoas`) **antes** de um `PATCH` de papel do próprio viewer comitar, e ela chega ao cliente **depois** da resposta do `PATCH`. Sem proteção, a linha volta ao papel antigo e **não se corrige sozinha**, porque mudança de papel não dispara gatilho (D8).

**Solução:** `PessoaUsuario` ganha `versao` (int64, `UpdateTime` do doc `pessoas/{id}` em **microssegundos Unix**). É um timestamp de commit atribuído pelo Firestore e monótono por documento. Ele é seguro em `Number` do JS (~1,8e15 < 2^53). O `PATCH` de papéis e o vínculo já devolvem `PessoaUsuario` lido depois do commit, então carregam a `versao` nova.

**Regra de mescla no cliente** (`mesclarLista`, função pura):
- **quem está na lista** vem da lista recebida (conta nova entra, pessoa que saiu sai);
- **o conteúdo de cada linha presente nos dois lados** é o de maior `versao`. Empate → a recebida.

**GET × stream na mesma página (Fase 3, R1-W1):** o `reload()` (GET) e o stream correm em paralelo no `onMount`, e o `reload()` pós-vínculo também. Como a **filiação** vem da lista recebida, um GET calculado antes de uma conta nova, mas resolvido depois de uma `lista` do stream que já a trazia, a **removeria**, e ela só voltaria no próximo evento de `users` ou na rotação (≤4 min). Regra: a página numera as `lista`s aplicadas do stream; o `reload()` guarda esse número ao disparar o GET e, se ao resolver ele tiver mudado, **descarta** a resposta do GET (o stream já entregou algo pelo menos tão recente, ou vai entregar o recálculo disparado pela mutação). Com o stream fora do ar, nenhuma `lista` chega e o GET é aplicado normalmente, o que preserva o feedback imediato do vínculo.

Uma lista velha pode, no pior caso, reintroduzir por um instante uma linha que um vínculo acabou de remover. Isso se autocorrige, porque o vínculo toca `users` e dispara um recálculo que chega **depois** na mesma conexão (D3). O `reload()` explícito depois de vincular/desvincular **continua** (Delta, MODIFICADO): ele dá feedback imediato mesmo com o stream indisponível.

O campo é **aditivo** no `GET /api/v1/users` e nas respostas de `PATCH` e vínculo: nenhum consumidor quebra, e não é PII. É o único toque no contrato existente.

### D11 — Realce e aviso (Q5)

- **Realce:** `novosIds(conhecidos, recebida)` = ids na lista recebida que não estavam no conjunto conhecido. Não vale para a primeira carga, quando o conjunto ainda está vazio. Esses ids entram num `Set` de realçados por 4s, e `AdminUserRow`/`AdminUserCard` recebem a prop `realcado` e aplicam uma classe com fundo `color-mix(in srgb, var(--m3c-primary) 12%, transparent)` que esmaece. Com `prefers-reduced-motion`, o fundo aparece sem transição. Sem som, snackbar ou popup. Conta criada com a aba em segundo plano é realçada na volta, porque também é nova para o viewer.
- **Aviso:** uma faixa discreta na página (não snackbar), só quando o estado é `indisponivel`: *"Atualização automática indisponível — recarregue para ver mudanças."* Some quando volta a `ativo`. Tem `role="status"` e usa tokens `--m3c-*`.
- **Interação em curso não se perde:** o `{#each ... (pessoa.pessoaId)}` já é keyed. Trocar o array por outro com os mesmos ids **preserva** a instância do componente e o estado local (seletor de papel aberto, painel de vínculo aberto). Se a pessoa sumir da lista (mesclada), a linha desmonta, o que é esperado.

### Encaixe em ADs existentes

- **AD-001/`Principal`:** o gate de abertura e a revalidação usam `pessoas.Principal` e `ResolvePrincipal`, sem caminho paralelo de resolução.
- **AD-002:** não se aplica, porque a feature não escreve.
- **AD-004:** o CORS de preview continua valendo, sem mudança (D1).
- **AD-011:** o listener usa o cliente injetado (D3).
- **AD-030:** é o precedente de `onSnapshot` de coleção **no cliente** (reservas). Esta feature escolhe o caminho oposto, pelo backend, por causa do PII do catálogo (Analyst, restrição (B)). A AD nova cita os dois.
- **AD nova:** a próxima livre é **AD-065**. O corpo do `STATE.md` já tem a AD-063 e a AD-064, e o cabeçalho está desatualizado ("próxima AD-063, L-017"; a L-017 também já existe). O Coder confere de novo na hora de gravar, porque a spec paralela `import-modular-por-fonte` pode consumir o mesmo número antes. O passo de docs corrige o cabeçalho.

## Contrato de API

| Método | Rota | Request body | Response | Auth | Papel mínimo |
|--------|------|--------------|----------|------|--------------|
| GET | `/api/v1/users/stream` | — | `200 text/event-stream` (eventos abaixo) · `403 {"error":"acesso negado"}` antes de abrir o stream | Bearer (middleware atual) + `RequirePrincipal` | `roles.gestao` presente (`admin` ou `delegador`) |
| GET | `/api/v1/users` *(existente)* | — | `PessoaUsuario[]`, agora com o campo **aditivo** `versao` | igual a hoje | igual a hoje |
| PATCH | `/api/v1/pessoas/{pessoaId}/roles` *(existente)* | igual | `PessoaUsuario`, com `versao` | igual | igual |
| POST/DELETE | `/api/v1/users/{uid}/vinculo` *(existentes)* | igual | `PessoaUsuario`, com `versao` | igual | igual |

**Headers da resposta de stream:** `Content-Type: text/event-stream`, `Cache-Control: no-cache`, `X-Accel-Buffering: no`, mais os headers de CORS do middleware. Sem `Content-Length` (chunked). Cada escrita é precedida de `SetWriteDeadline(agora+10s)` (D5) e seguida de `http.NewResponseController(w).Flush()`. O `chimw.Logger` embrulha o writer, mas o wrapper do chi implementa `Flush`/`Unwrap` (conferido em chi v5.0.12). O teste de handler **precisa** passar pelo router com o Logger montado para provar que o flush atravessa.

**Eventos SSE** (os `data:` são JSON em uma linha):

| `event:` | `data:` | Quando | Reação do cliente |
|---|---|---|---|
| `lista` | `PessoaUsuario[]` (mesmo JSON do `GET /users`) | Logo depois de abrir (ressincronização) e a cada mudança relevante em `users` | `mesclarLista` + realce dos ids novos; estado `ativo`; zera o backoff |
| `rotacao` | `{}` | Aos `min(240s, exp do token − agora)`, ou quando o `PessoaId` do viewer muda mas ele mantém `gestao` | Reconecta **imediatamente** (token fresco) |
| `encerrado` | `{"motivo":"acesso"}` | Revalidação: o viewer perdeu `roles.gestao` ou não resolve mais para uma Pessoa | Reconecta com backoff (o guard do layout redireciona se a perda é real) |
| `erro` | `{"motivo":"interno"}` | Falha de listener (hub ou acesso) ou de `ResolvePrincipal` | Reconecta com backoff |
| *(comentário)* `: ping` | — | A cada 20s | Só alimenta o watchdog (45s) |

`data` **não** carrega texto para o usuário (não há string de UI no wire). O aviso em pt-BR é do cliente.

**Tipos Go novos** (`admin/types.go`):
```go
// PessoaUsuario ganha:
Versao int64 `json:"versao"` // UpdateTime de pessoas/{id} em µs Unix (D10)
```
Nenhum tipo novo de request. Os payloads de `rotacao`/`encerrado`/`erro` são `map[string]string` literais no service, sem struct própria.

**Interfaces exportadas (Fase 3, R2-B1):** `EventoSink` (`Evento(nome string, data any) error`, `Ping() error`) e `UsuariosStreamer` (`Abrir`, `Sessao`) são **exportadas**. O `handler_test.go` é `package admin_test`, e um fake de streamer ali precisa declarar `Sessao(ctx, pr, exp, sink admin.EventoSink)`; com o tipo não exportado, o teste do passo 11 não compila. As demais interfaces internas (`fonteUsuarios`, `listador`, `vigiaAcesso`) continuam não exportadas, porque só os testes `package admin` as usam.

**Tipos TS** (`$lib/types.ts`): `PessoaUsuario.versao: number` (obrigatório, espelha o Go). Em `$lib/realtime/usuariosStream.ts`: `export type EstadoStream = "conectando" | "ativo" | "pausado" | "indisponivel"`.

## Modelo de dados Firestore

**O schema não muda.** Nenhuma coleção ou campo novo, nenhum índice (o listener é na coleção `users` sem filtro, e os de acesso são por documento; `GetAll` por refs não usa índice).

**`firestore.rules` inalterado** (restrição (B) do Analyst). Todos os listeners novos são do **Admin SDK**, que ignora as rules. O cliente não ganha nenhuma leitura nova de `users` nem de `pessoas`.

`versao` **não** é persistido: é derivado de `DocumentSnapshot.UpdateTime`, um metadado do Firestore, no momento da leitura.

## Smoke end-to-end (Playwright)

**Aplica? Sim.** A feature muda o comportamento observável de `/admin` no browser (uma linha aparece sozinha), e isso nenhum unit/check/build exercita (L-001). O streaming por `fetch` do SPA (servido pelo Vite em :5173) **direto** na API em :5172 (cross-origin, `VITE_API_BASE_URL` do `scripts/e2e-ci.sh`; não há proxy do Vite) + CORS + `chimw.Logger` só se prova de ponta a ponta.

- **Matriz de acesso por role:** a rota `/admin` **não muda de guard**. A matriz já está coberta em `frontend/e2e/smoke.test.ts` (`sem-role`/`almoco` redirecionam e `gestao` acessa) e **não** é duplicada. O gate do **endpoint** novo por papel (admin, delegador, sem gestão) é coberto nos testes Go (handler + integração), não no e2e.

  | Rota | sem-role | almoco | gestao (admin) |
  |------|----------|--------|----------------|
  | `/admin` | redireciona (existente) | redireciona (existente) | acessa (existente) |

- **Happy-path crítico** (`frontend/e2e/realtime-painel-admin.test.ts`):
  1. Logado como `gestao`, abrir `/admin` e esperar a tabela renderizar.
  2. **Fora do browser**, criar uma conta nova de verdade: `accounts:signUp` no emulador de Auth (e-mail único por execução, `realtime-e2e-<timestamp>@example.test`) → `POST http://localhost:5172/api/v1/auth/sync` com o `idToken` e o `displayName` único. É o caminho real do primeiro login (`SyncUser` cria `pessoas` + `users`), e não um seed direto no Firestore.
  3. **Sem recarregar**, esperar `getByText(<displayName único>)` visível com `timeout: 10_000`: margem sobre os ~5s do requisito (testing.md §7, relógio de CI).
  4. Asserir que a linha tem a classe de realce (`.realcado`) logo depois de aparecer. É um alvo transitório (4s), então vale a **mesma** regra de margem do snackbar: asserir o realce com `timeout` curto logo depois de aparecer. Se isso piscar no CI, o Coder remove **só** essa asserção e mantém a do passo 3 (a prova real). Anotar no comentário do teste.
  5. Asserir que a faixa "Atualização automática indisponível" **não** está visível.
- **Limpeza idempotente** (`afterAll`): apagar `users/{uid}` e `pessoas/{pessoaId}` criados, via REST com `Bearer owner`, e o usuário do emulador de Auth (`DELETE .../emulator/v1/projects/{p}/accounts` não serve, porque apagaria todos; usar `accounts:delete` com o `idToken`). O nome único por execução evita colisão mesmo se a limpeza falhar.
- **Seed novo?** Não. Reusa o role `gestao` de `frontend/e2e/users.ts`.
- **Fora do e2e (e por quê):** corte de acesso em ≤5s, filtro de `lastLoginAt`, rotação e segundo plano. São temporais ou de backend, e os testes de integração Go (corte, filtro, rotação) e o Vitest com fake timers (backoff, aviso, visibilidade) cobrem cada um de forma determinística. Não entram no Playwright, onde seriam instáveis (ver a nota de `vinculo.test.ts` sobre listeners contra o emulador sob a fixture do Playwright).

## Arquivos a criar

| Arquivo | Propósito |
|---------|-----------|
| `backend/internal/admin/usuarios_hub.go` | Hub por instância (D3): listener de `users` com contagem de referências, filtro de impressão (D2), sinal `pronto` e recálculo inicial adiado até ele, worker único com debounce, caixas "último vence", propagação de erro, log de início/parada/falha. Depende de duas interfaces pequenas: `fonteUsuarios` (inicia o watch e emite "mudou relevante"/erro) e `listador` (`listarPessoasUsuario`), com implementação Firestore real no mesmo arquivo |
| `backend/internal/admin/usuarios_stream.go` | `StreamService` (`NewStreamService(fs, svc, resolver)`, **sem I/O e sem desreferenciar `fs` na construção**, para aceitar `nil` no teste de 403): gate de abertura antes de I/O, loop de sessão (D4/D5), `vigiaAcesso` (listeners de `users/{uid}` + `pessoas/{pessoaId}` + sinal `pronto`, implementação Firestore), interfaces `EventoSink`/`UsuariosStreamer` (exportadas) e `PrincipalResolver`, construtor interno `newStreamServiceCom(...)` que recebe hub/vigia/resolver/config fakes, e `streamConfig` com os intervalos (240s, 20s, 60s, 300ms) sobrescrevíveis em teste |
| `backend/internal/admin/usuarios_hub_test.go` | Unit (`package admin`, fakes, sem emulador): o 1º assinante inicia e o último para; recálculo inicial só depois do `pronto`; `lastLoginAt` sozinho não dispara; `Added`/mudança de `pessoaId` disparam; rajada coalescida em 1 recálculo; ordem preservada; erro da fonte encerra todos |
| `backend/internal/admin/usuarios_stream_test.go` | Unit (`package admin`, fakes, sem emulador): 403 sem `gestao` com deps `nil` (antes de I/O); delegador passa; 1º evento é `lista`; `pronto` do vigia dispara 1 revalidação; a revalidação que nega emite `encerrado`; `PessoaID` diferente emite `rotacao`; teto de duração (inclusive `exp` do token antes dos 240s) emite `rotacao`; `tokenExp` zero **não** rotaciona na hora; `ping`; cancelar o ctx desassina; erro do resolver ou do vigia emite `erro` |
| `backend/internal/admin/usuarios_stream_integration_test.go` | Emulador (`testsupport.NewClient`), **`package admin`** (precisa de `hub.ativo()` e `streamConfig`, não exportados; precedente: `membros`, `pessoas`, `pessoasmerge` têm integração interna), com helpers próprios de semear/limpar (os de `admin_test`, como `clearAllP5`, não são visíveis) e nomes `TestIntegration_UsuariosStream_*`: um `SyncUser` novo chega como `lista` em ≤5s; update só de `lastLoginAt` não gera `lista` em 2s; um `PatchRoles` que tira a `gestao` do viewer gera `encerrado` em ≤5s; depois do último stream fechar, o hub fica inativo |
| `frontend/src/lib/painelRealtime.ts` | Funções puras `mesclarLista(local, recebida)` (D10), `aplicarLinha(local, linha)` (troca a linha só se `linha.versao >= local.versao`; usada pela resposta do `PATCH`) e `novosIds(conhecidos, recebida)` (D11). `versao` ausente conta como 0 (rollback, backend velho) |
| `frontend/src/lib/painelRealtime.test.ts` | Vitest das três funções (versão maior vence, empate → recebida, filiação vem da recebida, `aplicarLinha` não regride, primeira carga sem realce) |
| `frontend/src/lib/realtime/usuariosStream.ts` | `parseSSE` (puro, exportado) + `abrirStreamUsuarios({onLista, onEstado})` → `fechar()` (D7) |
| `frontend/src/lib/realtime/usuariosStream.test.ts` | Vitest com `fetch` mockado (ReadableStream sintético) e fake timers: parse fragmentado em chunks; `rotacao` reconecta sem backoff; falha → backoff 1s/2s/4s…30s; `indisponivel` só depois de 10s; `lista` apaga o aviso; `hidden` → `pausado` + abort; `visible` reabre; watchdog de 45s; `fechar()` não deixa timer nem listener; `currentUser == null` para |
| `frontend/e2e/realtime-painel-admin.test.ts` | Smoke do happy-path (ver seção de smoke) |

**Por que um `StreamService` separado do `Service`:** `admin.NewService(fs)` e `admin.NewHandler(svc)` têm ~95 chamadas em testes. O stream precisa de dependências a mais (resolver de `Principal` e hub com estado). Em vez de mudar as duas assinaturas, `Handler` ganha um builder `ComStream(...)`, e com `nil` a rota responde 503. Os testes existentes não mudam.

## Arquivos a modificar

| Arquivo | Mudança |
|---------|---------|
| `backend/internal/middleware/auth.go` | Guardar também `time.Unix(token.Expires, 0)` no context; expor `TokenExpiresFromContext(ctx) time.Time` (zero se ausente) |
| `backend/internal/middleware/auth_test.go` | Caso novo: expiração do token mock chega ao context |
| `backend/internal/admin/types.go` | `PessoaUsuario.Versao int64 \`json:"versao"\`` com comentário (D10) |
| `backend/internal/admin/service.go` | `pessoaSnapshot` ganha `versao` (de `snap.UpdateTime.UnixMicro()`); extrai `listarPessoasUsuario(ctx)` com `fs.GetAll` por refs (D6); `ListUsers` = gate + `listarPessoasUsuario`; `pessoaUsuarioFromID` preenche `Versao` |
| `backend/internal/admin/service_integration_test.go` | Asserções novas: `versao > 0`; `versao` sobe depois de `PatchRoles`; pessoa do catálogo sem login fora; tombstone fora; ponteiro para doc inexistente ignorado (se já houver casos equivalentes, só estender) |
| `backend/internal/admin/handler.go` | Campo `stream UsuariosStreamer` (interface exportada) + builder `ComStream`; rota `GET /users/stream` **dentro** do `Group` com `RequirePrincipal`; `sseSink` (implementa `EventoSink` escrevendo `event:`/`data:` com `SetWriteDeadline` de 10s antes e `Flush` depois, via `http.NewResponseController`; usado só pelo goroutine da sessão); `nil` → 503 `"atualização em tempo real indisponível"` |
| `backend/internal/admin/handler_test.go` | Stream, **sem emulador** (Fase 3, R2-B2): router próprio do teste com `chimw.Logger` + `Authenticator` com stub que devolve `Expires` + um middleware que injeta um `Principal` fixo via `pessoas.WithPrincipal` (em vez do `InjectPrincipal`, que lê o Firestore) + `RequirePrincipal`. Casos: 403 sem `gestao` (com `ComStream(admin.NewStreamService(nil, nil, nil))`, porque sem `ComStream` a rota responde 503 antes do gate); 503 com `ComStream` ausente; com um streamer fake: headers SSE corretos e evento `lista` legível pelo cliente do `httptest` antes do fim da resposta (prova o flush). Nomes `TestHandler_Stream*` |
| `backend/cmd/server/main.go` | `adminHandler := admin.NewHandler(svc).ComStream(admin.NewStreamService(fbclient.FirestoreClient(), svc, pessoasSvc))`. **Não** adicionar `WriteTimeout` ao servidor (quebraria o stream); comentário explicando |
| `frontend/src/lib/types.ts` | `PessoaUsuario.versao: number` |
| `frontend/src/lib/components/AdminUserRow.test.ts`, `AdminUserCard.test.ts`, `UserRoleControl.test.ts`, `PessoaUsuarioCard.test.ts` | Fixtures ganham `versao` (mecânico, guiado por `npm run check`) |
| `frontend/src/lib/api.ts` | Exportar `API_BASE_URL` (hoje `BASE_URL` é privado) para o módulo de stream não duplicar a leitura de `import.meta.env` |
| `frontend/src/lib/components/AdminUserRow.svelte` | Prop `realcado?: boolean` → `class:realcado` na `<tr>` + CSS (D11, `prefers-reduced-motion`) |
| `frontend/src/lib/components/AdminUserRow.test.ts` | Caso: `realcado` aplica a classe (junto com o ajuste de fixture acima) |
| `frontend/src/lib/components/AdminUserCard.svelte` | Idem, no card |
| `frontend/src/lib/components/AdminUserCard.test.ts` | Idem |
| `frontend/src/routes/(app)/admin/+page.svelte` | `onMount` **síncrono** (um callback `async` devolve Promise e o Svelte ignora o cleanup, deixando o stream pendurado depois de navegar): dispara `reload()` sem `await` (GET, igual hoje) **e** `abrirStreamUsuarios`, que devolve `fechar` como cleanup. `reload()` descarta a resposta do GET se uma `lista` do stream foi aplicada depois do disparo (D10, R1-W1). `realcados` é `SvelteSet` (precedente: `ReservaItemsEditor.svelte`) ou `Set` reatribuído, nunca `$state(new Set())` mutado. `onLista` → `novosIds` + `mesclarLista` + `Set` de realçados com timeout de 4s (os timers limpos no destroy). `onEstado` → faixa de aviso quando `indisponivel`. A resposta do `PATCH` de papel passa por `aplicarLinha`, e o `reload()` (carga inicial e pós-vínculo) passa por `mesclarLista`: nenhuma das três fontes (GET, PATCH, stream) regride uma linha para uma `versao` menor |
| `.claude/conventions/backend-go.md` | §10 nova: canal de longa duração (SSE via fetch, auth Bearer, hub com contagem de referências amarrado a requests por causa da CPU do Cloud Run, revalidação por evento + rede de segurança, rotação < timeout, proibição de `WriteTimeout` global, testes com fakes + integração) |
| `.claude/conventions/firebase.md` | §2: a regra AD-011 vale para listeners `Snapshots` do backend. §3: nota "`users`/`pessoas` **não** são lidos pelo cliente em lista; o painel usa o stream do backend (AD-065)". §8 nova: listener do Admin SDK no backend (vida amarrada a request, nunca goroutine de fundo solto) |
| `specs/STATE.md` | AD-065 (canal de longa duração + (B) × (A), citando a AD-030) e o cabeçalho "Próxima entrada disponível" corrigido |
| `docs/journeys-admin-delegador.yaml` | Jornada "Visualizar todos os usuários e filtrar por aguardando aprovação" (~linha 118): nota de que contas novas aparecem sozinhas com realce, sem recarregar (Fase 3, R2-N2) |

## Rollback (Fase 3, R1-N5)

Nenhum dado novo é persistido e o schema não muda, então o revert é só de código, em qualquer ordem:
- **Frontend primeiro** (caminho preferido): reverter o `+page.svelte` faz a página voltar ao GET único; o endpoint `/users/stream` fica órfão e sem custo (sem stream aberto, sem listener).
- **Backend:** reverter tira a rota e o hub. Um SPA novo contra um backend velho recebe 404 no stream, entra em backoff e acende o aviso de indisponível depois de 10s, mas a lista continua utilizável (degradação prevista no Analyst).
- **`versao`** é aditivo: um cliente velho o ignora e um cliente novo sem ele (backend velho) compara `undefined`. O `mesclarLista`/`aplicarLinha` tratam `versao` ausente como 0, o que faz a recebida vencer (comportamento de hoje).

## Dependências entre passos

A numeração é a do `tasks.md`.

- **2 ← 1** (o teste do middleware precisa do helper novo).
- **4 ← 3** (`service.go` preenche `Versao`, que precisa existir em `types.go`). **5 ← 4**.
- **6 ← 4** (o hub chama `listarPessoasUsuario`). **7 ← 6**.
- **8 ← 6, 1** (a sessão assina o hub; recebe `exp` do token como parâmetro, e o handler o lê com o helper do passo 1). **9 ← 8**.
- **10 ← 8, 1** (o handler monta o `StreamService` e lê `TokenExpiresFromContext`). **11 ← 10**. **12 ← 10**.
- **13 ← 8, 4** (a integração exercita `StreamService` + `SyncUser` + `PatchRoles` reais).
- **14 ← 3** (o TS espelha o contrato Go). **15 ← 14**.
- **17 ← 14**; **18 ← 17**. **19 ← 16**; **20 ← 19**.
- **22 ← 21, 15**; **24 ← 23, 15** (mesmos arquivos de teste do ajuste de fixtures).
- **25 ← 17, 19, 21, 23**.
- **26 ← 25, 12** (o e2e precisa do endpoint montado e da página integrada).
- **27, 28, 28b, 29 ← 13, 25** (as convenções, a jornada e a AD descrevem o que existe, então só depois de o código estabilizar).
- **30 ← todos** (gates). **31 ← merge em `develop` + deploy em `test`** (manual, fora do loop do Coder).

## Paralelização

- **Duas trilhas grandes** depois do passo 3: backend (1–2, 4–13) e frontend (14–25). O frontend só depende do **contrato** (`versao` + os eventos SSE, fixados neste documento), não do backend rodando, até o passo 26.
- Dentro do backend, **1–2** (middleware) rodam em paralelo com **3–5** (types/service).
- Dentro do frontend, **16→19→20** (stream), **17→18** (funções puras) e **21/23** (componentes) são independentes entre si.
- **27, 28 e 29** (docs) são independentes entre si.
- **File locks** (nunca em paralelo): `AdminUserRow.test.ts` e `AdminUserCard.test.ts` são tocados pelos passos 15 e 22/24, então 15 vem antes. `service.go` só no passo 4, `handler.go` só no 10 e `main.go` só no 12. `service_integration_test.go` só no 5 e `handler_test.go` só no 11.
- **Emulador compartilhado:** os passos 5 e 13 (integração) e o 26 (e2e) usam o emulador. **Não** rodar em paralelo entre si nem com outra sessão usando o mesmo emulador: há uma spec paralela (`import-modular-por-fonte`) em andamento, e testing.md §3 avisa que os testes apagam coleções. **Atenção (Fase 3, R2-W1):** não são só os passos de integração. Com um emulador de pé (de qualquer sessão), qualquer `go test` que alcance os `TestIntegration_*` ou testes como `TestHandler_SyncUser_ValidToken_Returns200` **roda** contra ele e limpa `users`/`pessoas`, porque o `testsupport` preenche as vars de emulador sozinho. Por isso os filtros `-run` do `tasks.md` são ancorados (`^TestHub`, `^TestStream`, `^TestHandler_Stream`), os testes de integração novos se chamam `TestIntegration_UsuariosStream_*` e o `tasks.md` abre com a regra do emulador.

## Riscos e questões em aberto

Para o Critic (Fase 3) escrutinar:

- **R1 — Buffering do SSE no front-end do Cloud Run.** A doc confirma streaming HTTP/1.1 e cita SSE, mas não garante ausência de buffering intermediário. Localmente (emulador + Vite) isso não aparece. **Mitigação:** passo 31, verificação ao vivo no `test` (`curl -N -H "Authorization: Bearer …" https://<api-test>/api/v1/users/stream`: a `lista` deve chegar em <1s e o `: ping` a cada 20s, incrementalmente). Se houver buffering, a primeira coisa a tentar é padding inicial de 2 KB em comentário SSE. Se não resolver, reabrir D1 (long-poll) antes de ir a `main`. **Complemento (Fase 3, R2-W2):** o `gcloud run deploy` sem `--timeout` **preserva** o que estiver configurado no serviço, não reaplica o default. Se alguém tiver mudado o timeout pelo console para menos de 240s, os streams seriam cortados antes da rotação (504 → backoff em vez de rotação limpa). O passo 31 inclui conferir no console o timeout de request do serviço de `test` e de `prod` (tem de ser ≥ 300s).
- **R2 — Semântica de erro do `QuerySnapshotIterator`/`DocumentSnapshotIterator` do Go. Conferido na Fase 3 (R1-W5), no código de `cloud.google.com/go/firestore` v1.22.0 (`watch.go`, `isPermanentWatchError`):** os códigos `Unknown`, `DeadlineExceeded`, `ResourceExhausted`, `Internal`, `Unavailable` e `Unauthenticated` (e o EOF normal do stream) são re-tentados **dentro** do iterador, com backoff; `Next()` só devolve erro para os demais códigos, e esse erro é *sticky*. **Exceção:** falha ao **abrir** o stream não é re-tentada e sai direto no `Next()`. As duas consequências já estão cobertas pelo desenho: erro em `Next()` → fail-loud (hub encerra, clientes reconectam, próximo assinante reabre); e durante uma indisponibilidade transitória o iterador fica em backoff **sem erro**, então eventos podem atrasar sem sinal, o que a rotação (≤4 min, ressincronização completa) limita. O `Stop()` não pode rodar em concorrência com `Next()` (ver D3).
- **R3 — Limite de `fs.GetAll` por chamada. Conferido na Fase 3 (R1-W5):** o cliente Go manda todos os refs num único `BatchGetDocuments`, sem fatiar. O fatiamento em **lotes de 100** do passo 4 é a proteção e é suficiente (com N ≤ 50 é um lote só).
- **R4 — Listener trava sem erro.** Coberto pela rede de segurança de 60s (acesso, D4.3) e pela rotação de 240s (dados, D5). Nenhum dado sai para quem perdeu acesso por mais de 60s, nem no pior caso de infra.
- **R5 — Vazamento de goroutine no hub/sessão.** Não há `goleak` no projeto, e o plano **não** adiciona dependência. Os testes checam o estado observável (`hub.ativo()`, contagem de assinantes, o canal da sessão fechado depois de cancelar o ctx) e rodam com `-race` se o `just test` já usar. O Coder confere e, se não usar, roda `go test -race ./internal/admin/` manualmente no passo 30.
- **R6 — Deploy corta os streams.** O servidor não faz graceful shutdown (`http.ListenAndServe` puro). Um deploy derruba a conexão, o cliente faz backoff de 1s e reconecta na revisão nova, e o aviso só aparece se passar de 10s. Aceito pelo Analyst (edge case "deploy com painéis abertos"). Adicionar graceful shutdown fica fora do escopo.
- **R7 — Revogação de sessão não checada** (D4.6). **Avaliado na Fase 3 (R1-W6) e mantido:** o canal longo não abre janela maior que a de qualquer endpoint (ver o raciocínio em D4.6). Fica fora; se um dia a API inteira passar a checar revogação, o stream herda pelo middleware sem mudança própria.
- **R8 — Número da AD. Conferido na Fase 3 (R1-N4):** o corpo do `STATE.md` vai até a AD-064 (a AD-064 **está** registrada, linha ~926); o cabeçalho ainda diz "próxima AD-063, L-017" (as duas já existem). A spec paralela `import-modular-por-fonte` reservou **AD-066 a AD-070** e registra explicitamente que a AD-065 é desta spec. Não há colisão. O passo 29 usa a **AD-065** (e só troca de número se a 065 já estiver ocupada no corpo por outra coisa); **não** usar "maior + 1", que daria AD-071 se a outra spec gravar primeiro. O cabeçalho é recalculado a partir do corpo na hora (as duas specs mexem nele; conflito de merge ali é esperado e trivial).
- **R9 — `versao` e relógio.** `UpdateTime` é o timestamp de commit do Firestore, monótono por documento, sem relógio de instância envolvido. O risco residual é a UI comparar `versao` de linhas **diferentes**, o que ela não faz: a comparação é sempre da mesma `pessoaId`.
- **R10 — Custo acima do estimado se N crescer muito.** A estimativa de D9 é linear em N (recálculo ~2N a cada conexão/rotação). A alavanca é o `--timeout` (D5), sem mudança de código.
- **R11 — Stretch parcial pode surpreender:** um admin muda um papel e o outro painel aberto só vê a mudança em ≤4 min (ou ao voltar à aba). Está dentro do "efeito colateral aceito" do Analyst, mas é o tipo de coisa que a Liz deve **ver escrita** (vai no handoff).

**Questões em aberto para a Liz:** nenhuma que bloqueie. A escolha de stretch parcial (D8) é decisão de Architect por delegação explícita do Analyst. Fica só registrada para ciência no handoff.

## Checklist do Architect

- [x] A abordagem encaixa no padrão handler/service/types (`StreamService` separado justificado: não quebra as ~95 chamadas de `NewService`/`NewHandler`)
- [x] Contrato de API definido antes de qualquer código (endpoint, eventos SSE, `versao` aditivo)
- [x] Mudança de Firestore identificada: **nenhuma** (sem schema, índice nem rules)
- [x] Auth + checagem de papel antes de I/O: 403 na abertura antes do stream, `RequirePrincipal` no Group, revalidação por evento + 60s
- [x] Mutação com audit: **não se aplica** (feature só lê, e as mutações existentes não mudam de semântica)
- [x] CORS considerado: nenhuma mudança, preflight e preview já cobertos (D1)
- [x] O plano de teste cobre service/hub sem emulador (fakes, `nil`), handler (httptest via router com `chimw.Logger`) e integração com emulador
- [x] Smoke e2e decidido: aplica, com happy-path de conta nova aparecendo sem reload; a matriz de rota já existe
- [x] Nenhum passo modifica vários arquivos não relacionados (a exceção declarada é o passo 15, ajuste mecânico de fixture nos 4 testes que constroem `PessoaUsuario`)
- [x] Paralelização e file locks declarados (inclusive o emulador compartilhado com a spec paralela)
- [x] Frontend: nenhum `goto` novo em `$effect` (o guard existente do layout não muda); o módulo de stream não é store global (ciclo de vida da rota, padrão `realtime/reservas.ts`); o logout não muda de ordem, porque o unmount fecha o stream e `currentUser == null` interrompe a reconexão
- [x] pt-BR: o aviso da faixa e o 503 em pt-BR; o wire SSE não carrega texto de UI
- [x] AD-011: o listener usa o cliente injetado, nunca cria cliente próprio
- [x] Defaults do Cloud Run reconferidos na doc oficial (tabela em Abordagem)
