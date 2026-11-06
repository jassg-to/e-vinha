import { describe, it, expect } from "vitest";
import { buildNavSections } from "./nav";

function sessaoComRoles(roles: Record<string, string>) {
  return { roles };
}

describe("buildNavSections", () => {
  it("admin without operational modules sees Hub + Admin only", () => {
    const sections = buildNavSections(sessaoComRoles({ gestao: "admin" }));
    const labels = sections.flatMap((s) => s.items.map((i) => i.label));
    expect(labels).toEqual(["Início", "Pessoas", "Admin"]);
  });

  it("admin with almoco sees Hub + Almoço + Admin", () => {
    const sections = buildNavSections(
      sessaoComRoles({ gestao: "admin", almoco: "voluntario" }),
    );
    const labels = sections.flatMap((s) => s.items.map((i) => i.label));
    expect(labels).toEqual(["Início", "Almoço", "Pessoas", "Admin"]);
  });

  it("delegador with almoco sees Hub + Almoço + Admin", () => {
    const sections = buildNavSections(
      sessaoComRoles({ gestao: "delegador", almoco: "voluntario" }),
    );
    const labels = sections.flatMap((s) => s.items.map((i) => i.label));
    expect(labels).toEqual(["Início", "Almoço", "Pessoas", "Admin"]);
  });

  it("user with only almoco sees Hub + Almoço (no Admin)", () => {
    const sections = buildNavSections(sessaoComRoles({ almoco: "voluntario" }));
    const labels = sections.flatMap((s) => s.items.map((i) => i.label));
    expect(labels).toEqual(["Início", "Almoço", "Pessoas"]);
  });

  it("user with only membros sees Hub + Membros (no Admin)", () => {
    const sections = buildNavSections(
      sessaoComRoles({ membros: "voluntario" }),
    );
    const labels = sections.flatMap((s) => s.items.map((i) => i.label));
    expect(labels).toEqual(["Início", "Membros", "Pessoas"]);
  });

  it("membros comes before Admin and after the operational modules", () => {
    const sections = buildNavSections(
      sessaoComRoles({
        gestao: "admin",
        almoco: "voluntario",
        atendimento: "atendente",
        membros: "secretario",
      }),
    );
    const labels = sections.flatMap((s) => s.items.map((i) => i.label));
    expect(labels).toEqual([
      "Início",
      "Almoço",
      "Atendimento",
      "Membros",
      "Pessoas",
      "Admin",
    ]);
  });

  it("user with empty roles returns empty array", () => {
    expect(buildNavSections(sessaoComRoles({}))).toEqual([]);
  });

  it("null sessao returns empty array", () => {
    expect(buildNavSections(null)).toEqual([]);
  });
});

// Entrada "Pessoas" (catalogo-pessoas-crud): alcance pelo gate do CATÁLOGO, não
// por roles.membros. Liberar a rota sem entrada de navegação não é acesso — foi
// o bug que a P8 corrigiu, e o D7 existe para não o repetir.
describe("buildNavSections — entrada Pessoas", () => {
  function labelsDe(roles: Record<string, string>): string[] {
    return buildNavSections(sessaoComRoles(roles)).flatMap((s) =>
      s.items.map((i) => i.label),
    );
  }

  // O caso que motivou o D7: sem esta entrada, uma admin de gestao sem
  // roles.membros teria a rota liberada e nenhum link para ela.
  it("aparece para quem tem gestao mas não tem membros", () => {
    expect(labelsDe({ gestao: "admin" })).toContain("Pessoas");
  });

  it("aparece para voluntária só de almoco", () => {
    expect(labelsDe({ almoco: "voluntario" })).toContain("Pessoas");
  });

  it("aparece para atendimento e para membros", () => {
    expect(labelsDe({ atendimento: "voluntario" })).toContain("Pessoas");
    expect(labelsDe({ membros: "voluntario" })).toContain("Pessoas");
  });

  it("NÃO aparece para roles vazio", () => {
    expect(buildNavSections(sessaoComRoles({}))).toEqual([]);
  });

  it("NÃO aparece para papel fora do gate do catálogo", () => {
    expect(labelsDe({ modulofuturo: "voluntario" })).not.toContain("Pessoas");
  });

  // Ordem estável: logo depois de "Membros", antes de "Admin". As duas
  // superfícies de navegação divergem entre si (o hub põe gestão antes de
  // membros), então a posição precisa ficar fixada por teste.
  it("fica depois de Membros e antes de Admin", () => {
    const labels = labelsDe({
      gestao: "admin",
      almoco: "voluntario",
      atendimento: "atendente",
      membros: "secretario",
    });
    expect(labels.indexOf("Pessoas")).toBeGreaterThan(
      labels.indexOf("Membros"),
    );
    expect(labels.indexOf("Pessoas")).toBeLessThan(labels.indexOf("Admin"));
  });

  it("aponta para /membros/pessoas", () => {
    const items = buildNavSections(sessaoComRoles({ gestao: "admin" })).flatMap(
      (s) => s.items,
    );
    expect(items.find((i) => i.label === "Pessoas")?.href).toBe(
      "/membros/pessoas",
    );
  });
});
