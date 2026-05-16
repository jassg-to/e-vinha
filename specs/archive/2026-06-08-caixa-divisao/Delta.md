# Delta: caixa-divisao

> Delta de especificação — o que muda em relação ao sistema atual.
> Existe apenas quando esta feature modifica comportamento existente.

## ADICIONADO

- **Operação de divisão de reserva** (RSV-019..022): nova ação do caixa que, a partir de uma reserva existente, produz duas reservas (a original atualizada + uma nova), distribuindo itens de prato, product items, `extraCharge` e pagamentos entre os dois lados, numa única operação atômica com audit (AD-002).
- **Interface de duas colunas** no contexto do caixa (esquerda = original, direita = nova), com alocação **por quantidade**, validação de conservação e "A pagar" de cada lado em tempo real.
- **Sugestão automática de distribuição de pagamentos** pela regra "encaixa tudo se couber" (RSV-021), editável antes de confirmar.
- **Conservação como invariante de divisão**: Σ por item de prato, Σ por product item, Σ `extraCharge` e Σ pagamentos (total e por método) dos dois lados = original. Capacidade do evento e estoque de produto são preservados (sem decremento/incremento).
- **Nome e contato editáveis por lado** (default = valores originais) e **bypass da unicidade de nome/contato** especificamente nesta operação — duas reservas com mesmo nome/contato coexistem por design.
- **Nova BR para o split estrutural** (correção 2026-06-08): a Fase 2 adiciona uma BR curta (ex.: **BR-RSV-026**) declarando que a divisão acionada **fora do fluxo de caixa** (tela de reserva) é estrutural — a nova reserva **herda o `checkedInAt` da original** e a divisão não gera check-in. Distingue canonicamente do fluxo do caixa (BR-RSV-019..022, nova = `agora`).

## MODIFICADO

- **Lista de reservas do caixa** (a "lista mínima" da #2, `caixa-checkin-pagamentos`): cada linha de reserva ganha uma ação adicional **"dividir"**, ao lado de check-in e registro de pagamento. A lista em si (colunas, dados) não muda — só ganha o gatilho da nova operação.
- **Ciclo de `checkedInAt` na divisão da tela de reserva**: a divisão acionada pela tela de reserva (único contexto ligado hoje) é **estrutural** e **não gera nem altera check-in** (correção 2026-06-08). A nova reserva **herda o `checkedInAt` da original** (inclusive `null`); a original mantém o seu inalterado. Supera a regra implementada em `divisão 1..3` ("nova = agora"), que aplicou indevidamente o comportamento do caixa neste contexto.
- **BR-RSV-022 e J14 (caixa-feijoada) NÃO mudam.** Elas descrevem a divisão **pelo caixa durante o check-in** (nova = `agora`), que é o fluxo da **tela de caixa** da mordida #5 — ainda não construída. A correção não toca essas fontes; apenas reconhece que o split atual roda no contexto de planejamento (tela de reserva), não no do caixa. Quando a tela de caixa nascer (#5), o endpoint precisará suportar os dois contextos (decisão de design adiada para a #5: flag no payload vs. check-in como passo separado pós-split).

## REMOVIDO

- (nada) — nenhum requisito existente é removido. A divisão é puramente aditiva sobre o modelo `Reserva` e a lista do caixa.
