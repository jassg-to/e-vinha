import { describe, it, expect } from "vitest";
import { buildNavSections } from "./nav";
import type { UserDoc } from "./types";

function userDoc(partial: Partial<UserDoc>): UserDoc {
  return {
    uid: "u1",
    displayName: "Test",
    email: "t@example.com",
    photoURL: "",
    roles: {},
    createdAt: "2024-01-01T00:00:00Z",
    lastLoginAt: "2024-01-01T00:00:00Z",
    ...partial,
  };
}

describe("buildNavSections", () => {
  it("admin without operational modules sees Hub + Admin only", () => {
    const sections = buildNavSections(userDoc({ roles: { gestao: "admin" } }));
    const labels = sections.flatMap((s) => s.items.map((i) => i.label));
    expect(labels).toEqual(["Início", "Admin"]);
  });

  it("admin with almoco sees Hub + Almoço + Admin", () => {
    const sections = buildNavSections(
      userDoc({ roles: { gestao: "admin", almoco: "membro" } }),
    );
    const labels = sections.flatMap((s) => s.items.map((i) => i.label));
    expect(labels).toEqual(["Início", "Almoço", "Admin"]);
  });

  it("delegador with almoco sees Hub + Almoço + Admin", () => {
    const sections = buildNavSections(
      userDoc({ roles: { gestao: "delegador", almoco: "membro" } }),
    );
    const labels = sections.flatMap((s) => s.items.map((i) => i.label));
    expect(labels).toEqual(["Início", "Almoço", "Admin"]);
  });

  it("user with only almoco sees Hub + Almoço (no Admin)", () => {
    const sections = buildNavSections(userDoc({ roles: { almoco: "membro" } }));
    const labels = sections.flatMap((s) => s.items.map((i) => i.label));
    expect(labels).toEqual(["Início", "Almoço"]);
  });

  it("user with empty roles returns empty array", () => {
    expect(buildNavSections(userDoc({ roles: {} }))).toEqual([]);
  });

  it("null userDoc returns empty array", () => {
    expect(buildNavSections(null)).toEqual([]);
  });
});
