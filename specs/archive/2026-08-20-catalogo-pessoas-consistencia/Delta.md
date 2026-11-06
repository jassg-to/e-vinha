# Delta: catalogo-pessoas-consistencia (P12)

> Delta de especificação — o que muda em relação ao sistema atual.
> Mordida 100% brownfield: não há requisito greenfield aqui. Cada linha abaixo corrige uma distância
> entre o que o sistema afirma e o que ele faz, achada na auditoria de 2026-08-19.

## ADICIONADO

Requisitos inteiramente novos (nenhum deles cria capacidade de produto — todos fecham lacunas).

- **Cura do vínculo na escrita.** Uma operação de escrita que já abre e já grava um documento cujo
  `pessoaId` aponta para um registro absorvido passa a **também** regravar o `pessoaId` canônico, na
  mesma operação atômica, sem escrita adicional e sem transação nova. Estende às referências de dado
  a postura *autorizar-segue / curar-escreve* que hoje só existe para o ponteiro do login
  (`BR-AUTH-016`).
- **Menção da cura no registro de auditoria.** Quando uma operação cura um vínculo de carona, o
  registro de auditoria daquela operação passa a dizê-lo. Não existe registro de auditoria só para a
  cura — ela viaja no da operação que a carregou.
- **Voluntário previsto e voluntário efetivo como classes de referência da mesclagem.** As duas
  referências a `pessoas/{id}` criadas pela #8b/AD-044 passam a ser contadas antes da mesclagem,
  re-apontadas na transação principal, varridas na reconciliação e medidas como resíduo — as quatro
  posições em que as classes antigas já aparecem. Hoje não existem em nenhuma delas.
- **Sinalização de vínculo mesclado na correção inline da reserva.** A superfície de edição do
  vínculo da reserva passa a distinguir "vínculo aponta para registro absorvido" de "vínculo
  saudável", como a superfície irmã do agendamento já faz.
- **Cobertura de teste do vínculo órfão fora da listagem.** O cenário de `Pessoa` apagada passa a ser
  exercitado em pelo menos um caminho de pagamento ou check-in — hoje o único teste dele exercita
  exatamente o único caminho que já funcionava.
- **Cobertura de teste da concordância de identidade no Caixa.** O sintoma não-determinístico de F5
  ganha teste próprio, ainda que o conserto seja corolário de F1.
- **Tombstones que apontam para a duplicata como classe de referência da mesclagem (F10).** Quando
  uma `Pessoa` é absorvida, os registros que ela própria já havia absorvido passam a apontar para a
  sobrevivente — contados antes, re-apontados na transação principal, varridos na reconciliação e
  medidos como resíduo, as mesmas quatro posições das classes antigas. Hoje não existem em nenhuma
  delas, e é por isso que a cadeia cresce a cada mesclagem encadeada.
- **Mecanismo para o invariante de profundidade 1 (F10).** O invariante é afirmado desde o D11 da P4
  e repetido no comentário do teto de saltos; nenhuma linha de código o mantinha. Passa a ser
  mantido — na forma **convergente**: o re-apontamento encolhe a cadeia a cada mesclagem, a varredura
  de reconciliação alcança o retardatário, e a travessia na leitura cobre a janela entre os dois.

## MODIFICADO

Formato: **comportamento original** → **novo comportamento**.

- **Leitura de identidade a partir de um `pessoaId` armazenado devolve o nome congelado no registro
  absorvido, sem nenhum sinal** → **devolve o nome e o contato da `Pessoa` canônica**, seguindo a
  cadeia de mesclagem até o registro vivo. Vale para todos os caminhos que hidratam uma `Pessoa` a
  partir de um vínculo persistido, nos três módulos que fazem esse join.
- **Cadeia que não termina em registro vivo, na leitura, é tratada como documento inexistente e cai
  no placeholder por acidente** → **cai no placeholder por decisão**, com a distinção explícita entre
  "não existe / cadeia corrompida" (degrada) e "erro de infraestrutura" (propaga). O comportamento
  visível para os casos degenerados é o mesmo; o que muda é que ele passa a ser correto pelo motivo
  certo, e a não esconder o caso do registro absorvido junto.
- **Os quatro comentários de join afirmam que tombstone é sinônimo de documento inexistente** →
  **descrevem o comportamento real**: o registro absorvido **existe** e preserva nome e telefone;
  apenas papéis e vínculos de login são zerados; por isso a cadeia precisa ser seguida.
- **Sete caminhos do Almoço (pagamento, estorno, edição de pagamento, check-in, remoção de check-in,
  cancelamento e o ramo sem mudança da edição) devolvem erro interno quando a `Pessoa` vinculada não
  existe** → **prosseguem normalmente e apresentam o placeholder de identidade ausente**, alinhados
  ao que os outros dois módulos já fazem e ao que a listagem do próprio Almoço já fazia.
- **A mesclagem re-aponta quatro classes de referência (reservas, agendamentos pelo atendido, logins,
  membros)** → **re-aponta sete**: mais os dois campos de voluntário do agendamento (F2) e os
  tombstones que apontam para a duplicata (F10). A contagem de referências e a medição de resíduo
  acompanham. *(Colisão de sequenciamento conhecida com a mordida #9+P3, que estende o mesmo contrato
  com prescrições e passes — ver `Analyst.md` §R1. Ela vai encontrar **sete** classes, não quatro.)*
- **O tombstone é imutável depois de nascer** → **`mergedInto` e `updatedAt` podem ser reescritos por
  uma mesclagem posterior** (F10). `mergedAt` continua imutável: é a data em que aquele registro foi
  absorvido, não a da mesclagem que corrigiu o ponteiro dele.
- **A cadeia de mesclagem tem profundidade 1 "por invariante", sem nada que o mantenha** → **tem
  profundidade que converge para 1, por mecanismo declarado** (F10): re-apontamento na mesclagem +
  varredura de reconciliação + travessia na leitura cobrindo a janela. O teto de saltos e os
  resolvedores **não** mudam — a prevenção não substitui a travessia.
- **O gate da trava do atendimento compara a `Pessoa` do ator com o valor cru do voluntário efetivo**
  → **compara com a `Pessoa` canônica do voluntário efetivo**, resolvendo a cadeia. Consequência: uma
  atendente cuja `Pessoa` foi absorvida deixa de perder, permanentemente, a titularidade da trava dos
  próprios atendimentos.
- **A validação do voluntário num PATCH recusa com 400 quando o id enviado aponta para um registro
  absorvido** → **resolve para a `Pessoa` canônica e valida o papel de atendente nela**. A recusa
  permanece quando a canônica não tem o papel. Consequência: reenviar o voluntário já gravado deixa
  de ser um beco sem saída.
- **Dentro do mesmo endpoint de edição do agendamento convivem duas políticas opostas de tombstone —
  o vínculo do atendido absorve, o voluntário rejeita — sem citação cruzada** → **as duas absorvem**.
  A assimetria some em vez de ganhar um comentário.
- **O nome exibido no Caixa para um vínculo tombstoneado depende de qual das duas resoluções de
  identidade chegou primeiro** → **as duas resoluções concordam**, porque as duas passam a devolver a
  identidade canônica. Corolário de F1, sem código próprio.
- **O aviso de reserva duplicada no evento compara o vínculo canonizado da nova reserva com o valor
  cru das reservas existentes** → **compara identidades canônicas quando já conhecidas no ponto da
  checagem**, com o limite declarado de que uma reserva ainda não curada pode escapar do aviso (que
  é *soft* e dispensável por desenho).
- **A correção inline do vínculo da reserva, sobre um vínculo tombstoneado, falha com a mensagem crua
  do conflito de servidor** → **informa que a pessoa foi mesclada e direciona para a troca de
  pessoa**, com a correção inline indisponível — o mesmo bloco que a tela de agendamentos já tem.
- **O tradutor do vínculo para o formato de envio documenta um caminho de desvínculo ("desvincula:
  pedido explícito")** → **deixa de documentar e de oferecer um caminho que nenhum dos dois
  consumidores aceita mais** desde o vínculo obrigatório.
- **O estado "sem vínculo" da interface existe sem nota de alcance** → **declara que só é alcançável
  por dado anterior à obrigatoriedade do vínculo**.
- **A AD-046 afirma que o placeholder de identidade ausente é usado para vínculo vazio e para
  registro absorvido** → **afirma o que o sistema passa a fazer**: vínculo vazio e cadeia sem
  registro vivo caem no placeholder; registro absorvido resolve para a canônica.
- **A regra do Almoço afirma que corrigir o nome no catálogo passa a consertar a reserva também** →
  **passa a ser verdade também para o vínculo tombstoneado**, e a regra registra a cura do vínculo
  como parte do contrato.
- **As regras que descrevem a mesclagem enumeram as classes de referência cobertas** → **enumeram
  também os voluntários do Atendimento**. A regra do Atendimento que diz que a mesclagem re-aponta
  "esse `pessoaId`" (escrita antes de os campos de voluntário existirem) passa a cobrir os três.

## REMOVIDO

- **O caminho de desvínculo no tradutor do vínculo do cliente.** O ramo que produzia o valor de
  remoção é inalcançável desde o vínculo obrigatório: a interface não tem mais como chegar nele e os
  dois consumidores o rejeitam. Sai o ramo, sai a documentação dele.
- **A afirmação (em comentário e em AD) de que o registro absorvido é equivalente a um documento
  inexistente.** Ela é factualmente falsa e é a raiz de F1, F5 e de metade de F4.
- **A assimetria de tombstone dentro do endpoint de edição do agendamento.** Não é documentada — é
  eliminada.
- **Nada mais.** Nenhum endpoint, campo, coleção, gate de permissão, regra de negócio de produto ou
  capacidade de operadora é removido por esta mordida.
