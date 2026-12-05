// vinculo.ts — dona única da semântica de três estados do pessoaId no PATCH
// (P10, Architect.md §Abordagem 5). Consumida pela página de edição de reserva,
// pelo Caixa e pelo formulário de agendamento — nenhuma das três telas monta o
// ternário à mão, para não divergir na terceira superfície.

/**
 * patchPessoaId decide o que o cliente deve mandar no PATCH para o campo
 * pessoaId, comparando o valor original (o que o servidor já tem) com o
 * valor atual (o que está selecionado na UI):
 *
 *   - original === atual              → undefined (omitir a chave: no-op)
 *   - atual === "" && original !== "" → null
 *   - atual === "" && original === "" → undefined (já é órfã — não manda
 *     null à toa; evita desvincular em silêncio se algum caller espelhar o
 *     objeto Reserva inteiro no futuro, Architect.md §Risco 2)
 *   - senão                           → atual (vincula/troca)
 *
 * O ramo `null` (F7/A9, catalogo-pessoas-consistencia P12 — reescrito aqui,
 * comportamento e tipo de retorno INTOCADOS, R1-B5): não é mais "desvincula:
 * pedido explícito" — a P11 fechou o desvínculo, e pessoaId é obrigatório
 * desde então (AD-046). O ramo continua ALCANÇÁVEL: o PessoaPicker zera
 * pessoaId quando a operadora digita um nome em vez de selecionar da lista
 * (Q6, deliberado desde a P10) — nesse caso original !== "" e atual === "",
 * e este helper manda `null`, que o servidor REJEITA com `400 "pessoa é
 * obrigatória"`. É intencional: falhar alto com mensagem clara é melhor do
 * que "consertar" isto tratando atual === "" como ausente (→ undefined),
 * porque isso viraria um no-op SILENCIOSO que preserva o vínculo antigo — a
 * operadora digitaria um nome, veria "salvo com sucesso" e o vínculo não
 * teria mudado. Cada superfície de UI que chama este helper deve ter um
 * guard prévio de `pessoaId === ""` ANTES do PATCH (defesa em profundidade,
 * A9 item 3) — este `null` é a rede de segurança do servidor para quando
 * esse guard não bastar, nunca o único mecanismo.
 */
export function patchPessoaId(
  original: string,
  atual: string,
): string | null | undefined {
  // original === atual cobre as duas iguais, incluindo o caso "" === ""
  // (órfã que continua órfã) — não sobra caminho para mandar null à toa.
  if (original === atual) {
    return undefined;
  }
  if (atual === "") {
    return null;
  }
  return atual;
}

/**
 * textoSemPessoaEscolhida: true quando o operador digitou algo no PessoaPicker (nome OU
 * contato — telefone e @usuário vão para `contact` com `name` vazio) sem escolher ninguém
 * na lista (pessoaId vazio). Usada pelas guardas do walk-in do Caixa e da divisão de
 * reserva anônima (lancamento-almoco D1, Critic R2-W1): sem ela, o texto digitado seria
 * descartado em silêncio e viraria um registro anônimo por engano.
 */
export function textoSemPessoaEscolhida(
  pessoaId: string,
  nome: string,
  contato: string,
): boolean {
  return pessoaId === "" && (nome.trim() !== "" || contato.trim() !== "");
}
