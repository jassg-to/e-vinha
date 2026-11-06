import { podeAcessarCatalogo } from "$lib/pessoasAcesso";

export interface NavItem {
  href: string;
  label: string;
  icon: string;
  children?: NavItem[];
}

export interface NavSection {
  header?: string;
  items: NavItem[];
}

const HUB: NavItem = { href: "/", label: "Início", icon: "home" };
const ALMOCO: NavItem = {
  href: "/almoco",
  label: "Almoço",
  icon: "restaurant",
};
const ATENDIMENTO: NavItem = {
  href: "/atendimento",
  label: "Atendimento",
  icon: "partner_heart",
};
const MEMBROS: NavItem = {
  href: "/membros",
  label: "Membros",
  icon: "card_membership",
};
// Catálogo de Pessoas: entidade de PLATAFORMA hospedada sob a URL de Membros.
// Condicionado a podeAcessarCatalogo, não a roles.membros — senão uma admin
// só-gestao teria a rota liberada e nenhum link para ela, que é exatamente o
// bug que a P8 corrigiu reaparecendo em forma nova (D7).
// Ícone person_search: já está no subset de ligatures do app.html; qualquer
// outro exigiria editar aquela lista, sob pena de renderizar o texto literal.
const PESSOAS: NavItem = {
  href: "/membros/pessoas",
  label: "Pessoas",
  icon: "person_search",
};
const ADMIN: NavItem = {
  href: "/admin",
  label: "Admin",
  icon: "admin_panel_settings",
};

// Papéis vêm da Pessoa (P5/D1), não do login — buildNavSections recebe
// qualquer objeto com `roles`, tipicamente $sessaoStore. Estrutural (não
// acoplado a Sessao/UserDoc) pra manter o teste simples.
export function buildNavSections(
  sessao: { roles: Record<string, string> } | null,
): NavSection[] {
  if (!sessao) return [];

  const roles = sessao.roles ?? {};
  const items: NavItem[] = [HUB];
  if ("almoco" in roles) items.push(ALMOCO);
  if ("atendimento" in roles) items.push(ATENDIMENTO);
  // Membros é módulo operacional: entra antes do Admin, que fecha a lista.
  // O hub já mostrava o card (P8) — sem esta linha, voluntária só-`membros`
  // entrava pelo hub e ficava com um drawer sem volta pro módulo.
  if ("membros" in roles) items.push(MEMBROS);
  // Posição fixa: logo depois de "Membros", antes de "Admin". As duas
  // superfícies de navegação já divergem entre si na ordem (o hub põe gestão
  // antes de membros), então fixar aqui é o que torna a asserção de ordem do
  // teste estável.
  if (podeAcessarCatalogo(roles)) items.push(PESSOAS);
  if ("gestao" in roles) items.push(ADMIN);

  // No module roles at all → empty list (drives the waiting screen / hides the menu).
  if (items.length === 1 && Object.keys(roles).length === 0) return [];

  return [{ items }];
}
