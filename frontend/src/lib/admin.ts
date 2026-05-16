export function canEditModule(
  viewerRoles: Record<string, string>,
  module: string,
): boolean {
  if (!module) return false;
  const gestao = viewerRoles.gestao;
  if (gestao === "admin") return true;
  if (gestao === "delegador")
    return module !== "gestao" && module in viewerRoles;
  return false;
}
