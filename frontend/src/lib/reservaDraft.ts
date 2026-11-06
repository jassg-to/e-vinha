import type { ReservaItemPayload, ProductItemPayload } from "$lib/api";

// ReservaDraft representa o que a reserva PERSISTE (P11) — name/contact
// deixaram de ser isso: identidade é derivada da Pessoa vinculada, não mais
// texto livre gravado no documento. O rascunho de nome/telefone que o
// PessoaPicker mantém enquanto o operador digita é um recurso separado —
// ver rascunhoIdentidadeSujo abaixo.
export type ReservaDraft = {
  items: ReservaItemPayload[];
  productItems: ProductItemPayload[];
  extraCharge: number;
  // pessoaId (P10/P11): campo OBRIGATÓRIO por decisão, não descuido (tasks.md
  // Passo 18/25). Tipar `pessoaId?: string` custaria menos edições agora, mas
  // reabriria em silêncio o buraco que este passo existe para fechar: um
  // literal de ReservaDraft que esqueça o campo compilaria e o rascunho
  // passaria a mentir sobre estar sujo.
  pessoaId: string;
};

export function reservaDraftDirty(
  draft: ReservaDraft,
  seed: ReservaDraft,
): boolean {
  if (draft.extraCharge !== seed.extraCharge) return true;
  if (draft.pessoaId !== seed.pessoaId) return true;

  if (draft.items.length !== seed.items.length) return true;
  for (let i = 0; i < draft.items.length; i++) {
    const d = draft.items[i];
    const s = seed.items[i];
    if (
      d.type !== s.type ||
      d.categoria !== s.categoria ||
      d.quantidade !== s.quantidade ||
      d.notes !== s.notes
    )
      return true;
  }

  if (draft.productItems.length !== seed.productItems.length) return true;
  for (let i = 0; i < draft.productItems.length; i++) {
    const d = draft.productItems[i];
    const s = seed.productItems[i];
    if (d.produtoId !== s.produtoId || d.quantity !== s.quantity) return true;
  }

  return false;
}

// rascunhoIdentidadeSujo detecta nome/contato digitados no PessoaPicker sem
// que uma Pessoa tenha sido resolvida (nem selecionada, nem criada) — o
// ReservaDraft não cobre mais isso (deixou de persistir), então sem este
// helper o walk-in descartaria em silêncio um nome já digitado ao fechar a
// linha expandida (Architect.md §Risco 9).
export function rascunhoIdentidadeSujo(nome: string, contato: string): boolean {
  return nome.trim() !== "" || contato.trim() !== "";
}
