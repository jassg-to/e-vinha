import type { ReservaItemPayload, ProductItemPayload } from "$lib/api";
// Import só de tipo, obrigatório: sessao.ts é singleton que liga listeners do
// Firebase no import (frontend-svelte.md §1).
import type { Sessao } from "$lib/stores/sessao";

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
  // anotacao (D6): OBRIGATÓRIA pelo mesmo motivo do pessoaId — um literal que
  // esqueça o campo não pode compilar, senão o "sujo" deixaria de ver a anotação.
  anotacao: string;
};

export function reservaDraftDirty(
  draft: ReservaDraft,
  seed: ReservaDraft,
): boolean {
  if (draft.extraCharge !== seed.extraCharge) return true;
  if (draft.pessoaId !== seed.pessoaId) return true;
  // trim: coerente com o servidor, que grava a anotação cortada — voltar ao texto
  // original ou só mexer nos espaços das pontas não suja o rascunho.
  if (draft.anotacao.trim() !== seed.anotacao.trim()) return true;

  if (draft.items.length !== seed.items.length) return true;
  for (let i = 0; i < draft.items.length; i++) {
    const d = draft.items[i];
    const s = seed.items[i];
    if (
      d.type !== s.type ||
      d.categoria !== s.categoria ||
      d.quantidade !== s.quantidade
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

// saidaSemPerguntar decide se uma navegação deve passar sem o diálogo de
// descarte (D7, BR-ALM-RSV-030). Navegações disparadas por guard/sessão não
// podem ser canceladas, senão o usuário sem sessão ou sem acesso fica preso:
// destino /login ou /espera, sessão não pronta, ou sem roles.almoco (o guard
// do módulo faz goto("/") nesse caso, destino que não dá para liberar por URL).
export function saidaSemPerguntar(
  url: URL | null,
  sessao: Pick<Sessao, "estado" | "roles">,
): boolean {
  if (url && (url.pathname === "/login" || url.pathname === "/espera")) {
    return true;
  }
  if (sessao.estado !== "pronto") return true;
  return !sessao.roles.almoco;
}
