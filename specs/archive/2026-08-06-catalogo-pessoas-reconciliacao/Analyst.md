# Analyst: Reconciliação do catálogo de pessoas

> Fase 1 — Definição do problema. Aprovado antes de Fase 2.

## Objetivo

**Escopo:** Large

A mesclagem de duplicatas (P4) re-aponta as referências da pessoa absorvida dentro de uma
transação, e varre em 3 rodadas o que escapou pelo phantom read do Firestore. Mas a varredura
cobre só **reservas** e **agendamentos**. As outras duas classes de referência — **logins**
(`users`) e **registros de membro** — são re-apontadas apenas na transação principal, sem rede
de segurança, e não entram no resíduo reportado.

Isso atende duas necessidades distintas:

**A voluntária que perde o acesso sem explicação.** É a consequência grave. Um login que fica
apontando para o registro absorvido lê `roles: {}` — a mesclagem zera os papéis do tombstone de
propósito — e cai na tela de espera. Com a sessão já aberta é pior: a regra do Firestore nega a
leitura do registro absorvido (ele perde os `uids`), o SPA tenta re-resolver relendo o mesmo
ponteiro obsoleto, falha de novo, e fica em ciclo de tentativa indefinido. Nenhuma das duas
situações se apresenta como erro: para ela, o app simplesmente parou de funcionar, e o botão de
atualizar da tela de espera relê exatamente o mesmo dado obsoleto. Não existe caminho de saída
que ela consiga percorrer sozinha.

**A operadora de gestão que recebe um resultado incompleto.** A tela de mesclagem promete
honestidade sobre o resíduo — e cumpre, para reservas e agendamentos. Para logins e membros ela
reporta silêncio, que é indistinguível de sucesso. Um registro de membro preso no tombstone
ainda quebra a unicidade que a criação de membro protege com 409: a pessoa canônica passa a ter
dois registros de filiação sem que nada acuse.

## Escopo

**Incluído:**

- Varredura de retardatários passa a cobrir **logins** e **registros de membro**, além de reservas e agendamentos.
- Resíduo reportado passa a **discriminar por tipo** de referência.
- Resolução da identidade do chamador passa a **seguir a cadeia de mesclagem** até o registro vivo.
- Um caminho de **re-resolução sob demanda**, que conserta o ponteiro obsoleto de um login sem exigir novo login.
- O SPA passa a **detectar** que não consegue ler a Pessoa de forma persistente e a acionar essa re-resolução.
- O botão de atualizar da tela de espera passa a acionar a mesma re-resolução (altera BR-AUTH-012).

**Excluído (não-objetivos):**

- **Consolidar registros de membro fora da mesclagem.** Consolidar exige as escolhas de origem (`endereco`, `autorizaImagem`) que a operadora fez na tela; essa escolha não existe mais quando a varredura roda. A varredura nunca decide consolidação por conta própria.
- **Eliminar o phantom read.** A janela entre leitura e commit é propriedade do Firestore. Este trabalho reduz a consequência e reporta o que sobrar; não promete convergência garantida.
- **Backfill de dados antigos.** Nada é reescrito retroativamente; o comportamento novo vale para mesclagens a partir da entrega.
- **Mudar quem pode mesclar** ou qualquer regra de autorização (BR-ACL-010, 018, 019 ficam como estão).
- **Tornar `pessoaId` mutável** em reserva ou agendamento — é a P10.
- **Alterar o vocabulário de papéis** ou a união de papéis da mesclagem.

## Comportamento

**Varredura de retardatários**

- Quando uma mesclagem termina, o sistema deve procurar, além de reservas e agendamentos, os **logins** e os **registros de membro** que ainda apontem para a pessoa absorvida.
- Quando um login retardatário é encontrado, o sistema deve re-apontá-lo para a pessoa canônica.
- Quando um registro de membro retardatário é encontrado **e a pessoa canônica ainda não tem registro de membro**, o sistema deve re-apontá-lo para ela.
- Quando um registro de membro retardatário é encontrado **e a pessoa canônica já tem um**, o sistema não deve escrever nada e deve contabilizá-lo como resíduo — re-apontar criaria dois registros de filiação para a mesma pessoa, e consolidar exige uma decisão que não está disponível.
- Quando uma rodada de varredura não encontra nenhum retardatário, o sistema deve parar de varrer.
- Quando a varredura termina — por convergência, por esgotar as rodadas ou por erro — o sistema deve reportar o resíduo **discriminado por tipo de referência**, medido pelo estado real e nunca inferido.

**Resolução de identidade**

- Quando o sistema resolve a identidade de quem está chamando e o ponteiro leva a um registro absorvido, ele deve seguir a cadeia de mesclagem até o registro vivo e usar os papéis desse registro.
- Quando a cadeia não termina em um registro vivo dentro de um limite razoável de saltos, ou termina em registro inexistente, o sistema deve negar o acesso — nunca conceder por omissão.
- Ao resolver identidade para autorizar, o sistema **não deve** consertar o ponteiro obsoleto. Seguir e consertar são operações distintas com donos distintos.

**Cura do ponteiro obsoleto**

- Quando alguém autentica, o sistema deve consertar o ponteiro do login para o registro vivo, se ele estiver obsoleto.
- Quando uma re-resolução sob demanda é solicitada para um login autenticado, o sistema deve consertar o ponteiro obsoleto e devolver a identidade resolvida, **sem registrar isso como um novo login**.
- Sempre que o sistema conserta o ponteiro de um login, ele deve garantir que aquele login conste entre os vínculos da pessoa canônica — sem isso o ponteiro fica correto e o SPA continua sem conseguir ler o registro.

**Recuperação no SPA**

- Quando o SPA falha repetidamente em ler o registro da Pessoa da sessão, ele deve acionar a re-resolução sob demanda em vez de continuar retentando contra o mesmo ponteiro.
- Quando a pessoa aciona o botão de atualizar da tela de espera, o sistema deve acionar a mesma re-resolução antes de reavaliar o acesso.
- Quando a re-resolução devolve uma identidade diferente da que o SPA tinha, ele deve passar a observar o registro novo e reavaliar o acesso sem exigir novo login.
- Quando a re-resolução não resolve a situação, o SPA deve parar de tentar e apresentar um estado honesto, nunca ficar em ciclo indefinido nem em carregamento perpétuo.

## Regras e restrições

- **Toda escrita de reconciliação carrega auditoria na mesma operação atômica.** A convergência não abre exceção ao AD-002. Rodada que não escreve não audita.
- **Nenhuma escrita parcial.** Uma rodada que falha no meio não deixa parte das referências re-apontadas.
- **Autorizar nega, curar escreve.** A resolução usada para autorizar segue a cadeia mas nunca grava; quem grava é o caminho de autenticação e o de re-resolução sob demanda. Preserva a postura já decidida na P5 (Architect Riscos §3): curar no caminho de autorização mascara defeito.
- **Nenhum papel é concedido pela reconciliação.** Consertar um ponteiro devolve à pessoa o acesso que a mesclagem já lhe deu; nunca amplia.
- **A proteção do último admin (BR-ACL-010) continua contando pessoas com login vivo.** Consertar ponteiros muda quais logins contam — a contagem tem que refletir o estado corrigido, nunca o obsoleto.
- **Registro absorvido nunca volta a ser destino.** Nem de vínculo, nem de re-apontamento, nem de cura.
- **Toda retentativa tem espaçamento.** Retentativa imediata contra o backend já queimou o projeto uma vez (L-010); qualquer laço de recuperação precisa de intervalo e de teto.
- **O resíduo é medido, não deduzido.** O número reportado vem de reler o estado depois da varredura, independentemente de por que ela parou.
- **Mensagens de erro e textos de UI em pt-BR.**

## Edge cases

| Cenário | Comportamento esperado |
|---|---|
| Login retardatário aparece depois do commit principal | Varredura o re-aponta; entra na contagem de re-apontados |
| Registro de membro retardatário e pessoa canônica sem membro | Varredura o re-aponta |
| Registro de membro retardatário e pessoa canônica já com membro | Nada é escrito; conta como resíduo do tipo membro |
| Varredura esgota as rodadas com retardatários restantes | Resíduo reportado por tipo; mesclagem continua válida |
| Varredura falha por erro de infraestrutura | Resíduo medido pelo estado real e reportado; erro não vira silêncio |
| Ponteiro do login leva a registro absorvido | Autorização segue a cadeia e concede o acesso da pessoa viva |
| Cadeia de mesclagem em laço ou longa demais | Acesso negado; nunca laço infinito |
| Ponteiro leva a registro inexistente | Acesso negado; cura acontece na autenticação seguinte |
| Ponteiro correto mas login fora dos vínculos da pessoa | Backend autoriza e SPA não consegue ler — a cura tem que incluir o vínculo, senão a pessoa fica travada com o ponteiro "certo" |
| Mesclagem acontece com a sessão da pessoa aberta | SPA detecta, re-resolve e passa a observar o registro novo, sem novo login |
| Re-resolução é acionada e nada estava obsoleto | Operação inócua; devolve a identidade corrente sem escrever |
| Re-resolução acionada por login sem nenhuma pessoa | Situação que não deve ocorrer; sistema responde de forma honesta em vez de fingir carregamento |
| Duas mesclagens encadeadas antes de a varredura rodar | A cadeia é seguida até o registro vivo final, não só um salto |
| Pessoa absorvida era a última admin | A proteção já barra a mesclagem antes; a reconciliação nunca cria esse estado |

## Questões resolvidas

| Pergunta | Resposta |
|---|---|
| Registros de membro entram na varredura? | Sim. Re-aponta quando a pessoa canônica ainda não tem registro; reporta como resíduo quando teria que consolidar. Consolidar exige escolhas de origem que não existem no momento da varredura |
| Como o SPA re-resolve no meio da sessão? | Por um caminho novo, que conserta o ponteiro obsoleto mas não registra novo login. Reusar o caminho de autenticação marcaria `lastLoginAt` sem que houvesse login — campo exibido na tela de espera e usado como sinal de atividade |
| O botão de atualizar da tela de espera aciona a re-resolução? | Sim. É o único caminho de recuperação que a pessoa presa tem na mão. Altera BR-AUTH-012 |
| O resíduo continua sendo um número único? | Não. Passa a discriminar por tipo. "1 resíduo" significando "um login ficou preso" é operacionalmente muito diferente de "uma reserva ficou solta" |
| A resolução de autorização deve consertar o ponteiro? | Não. Segue a cadeia sem gravar. Postura já decidida na P5 — curar no caminho de autorização mascara defeito |
| Vincular login entra no escopo? | Já entra de graça: vincular é mesclar (P5/D4), então herda tudo o que a varredura ganhar |
| Isso muda quem pode mesclar? | Não. Nenhuma regra de autorização muda |
| Precisa de backfill dos dados existentes? | Não. Vale para mesclagens a partir da entrega |
