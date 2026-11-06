import { describe, it, expect } from "vitest";
import { podeAcessarCatalogo } from "./pessoasAcesso";

// Matriz do gate do catálogo (BR-ACL-018). Este helper é a única cópia da
// disjunção no cliente — guarda de rota, drawer e hub leem esta função —, então
// a matriz aqui é o que impede as três superfícies de divergirem em silêncio.
describe("podeAcessarCatalogo", () => {
  // Cada um dos quatro papéis do gate, isolado, abre o acesso.
  it.each([
    ["atendimento", { atendimento: "voluntario" }],
    ["membros", { membros: "voluntario" }],
    ["almoco", { almoco: "voluntario" }],
    ["gestao", { gestao: "admin" }],
  ])("%s sozinho passa", (_papel, roles) => {
    expect(podeAcessarCatalogo(roles)).toBe(true);
  });

  // É presença de chave, não nível de papel — qualquer valor serve.
  it("qualquer valor do papel serve (presença de chave, não nível)", () => {
    expect(podeAcessarCatalogo({ gestao: "delegador" })).toBe(true);
    expect(podeAcessarCatalogo({ membros: "secretario" })).toBe(true);
    expect(podeAcessarCatalogo({ atendimento: "atendente" })).toBe(true);
  });

  it("roles vazio não passa", () => {
    expect(podeAcessarCatalogo({})).toBe(false);
  });

  // Um módulo futuro fora do gate não pode abrir o catálogo por acidente.
  it("papel fora do gate não passa", () => {
    expect(podeAcessarCatalogo({ modulofuturo: "voluntario" })).toBe(false);
  });

  it("null e undefined não passam", () => {
    expect(podeAcessarCatalogo(null)).toBe(false);
    expect(podeAcessarCatalogo(undefined)).toBe(false);
  });

  // O caso que motivou o guard próprio: admin de gestao SEM roles.membros
  // alcança o catálogo, senão a saída de /admin/pessoas lhe tiraria a
  // mesclagem que ela tinha.
  it("gestao sem membros passa — é o caso que motivou o guard próprio", () => {
    expect(podeAcessarCatalogo({ gestao: "admin", almoco: "voluntario" })).toBe(
      true,
    );
  });
});
