import type { UserDoc } from "./types";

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
const ADMIN: NavItem = {
  href: "/admin",
  label: "Admin",
  icon: "admin_panel_settings",
};

export function buildNavSections(userDoc: UserDoc | null): NavSection[] {
  if (!userDoc) return [];

  const roles = userDoc.roles ?? {};
  const items: NavItem[] = [HUB];
  if ("almoco" in roles) items.push(ALMOCO);
  if ("atendimento" in roles) items.push(ATENDIMENTO);
  if ("gestao" in roles) items.push(ADMIN);

  // No module roles at all → empty list (drives the waiting screen / hides the menu).
  if (items.length === 1 && Object.keys(roles).length === 0) return [];

  return [{ items }];
}
