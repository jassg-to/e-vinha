# Delta: Reconciliação do catálogo de pessoas

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe apenas quando esta feature modifica comportamento existente.

## ADICIONADO

- **Logins entram na varredura de retardatários.** Hoje um login só é re-apontado dentro da transação principal da mesclagem; o que escapa pelo phantom read não tem rede.
- **Registros de membro entram na varredura**, com a ressalva de que o re-apontamento só acontece quando a pessoa canônica ainda não tem registro de membro. O caso que exigiria consolidação vira resíduo.
- **Caminho de re-resolução sob demanda** para um login autenticado: conserta o ponteiro obsoleto e devolve a identidade resolvida, sem registrar novo login. Não existe equivalente hoje — o único lugar que conserta ponteiro é a autenticação.
- **Garantia explícita de vínculo na cura.** Ao consertar o ponteiro de um login, o sistema passa a assegurar que aquele login conste entre os vínculos da pessoa canônica. Hoje isso é assumido, e quando não vale a pessoa fica travada com um ponteiro correto que o SPA não consegue ler.
- **Detecção de falha persistente de leitura no SPA.** Hoje o SPA retenta contra o mesmo ponteiro indefinidamente; passa a reconhecer o padrão e acionar a re-resolução.
- **Resíduo do tipo `membro` e do tipo `login`** na contagem reportada ao fim da mesclagem.

## MODIFICADO

- **Varredura cobre reservas e agendamentos** → **cobre reservas, agendamentos, logins e registros de membro.**
- **Resíduo é um número único somando reservas e agendamentos** → **resíduo discrimina por tipo de referência**, espelhando a contagem de re-apontados que o resultado da mesclagem já apresenta.
- **Resolver a identidade de quem chama para em ponteiro obsoleto e nega o acesso** → **segue a cadeia de mesclagem até o registro vivo e concede o acesso da pessoa canônica.** A postura de não gravar durante a autorização é preservada.
- **A autenticação conserta ponteiro ausente ou apontando para registro inexistente** → **conserta também ponteiro que aponta para registro absorvido.**
- **BR-AUTH-012 — o botão de atualizar da tela de espera relê o login e a pessoa** → **aciona antes a re-resolução, e só então relê.** Sem isso o botão relê o mesmo ponteiro obsoleto indefinidamente, que é exatamente a situação em que a pessoa mais precisa dele.
- **Falha de leitura da Pessoa no SPA leva a retentativa contra o mesmo ponteiro, sem teto** → **leva a re-resolução, com espaçamento e teto, e a um estado honesto quando não resolve.**

## REMOVIDO

- **Nenhum requisito removido.** Toda a semântica atual da mesclagem — atomicidade da transação principal, teto de operações, zeragem de papéis e vínculos do registro absorvido, união de papéis, honestidade sobre o resíduo — permanece. Esta fatia estende a cobertura e fecha a saída para quem ficou preso; não revoga nada.
