import { describe, expect, it } from "vitest";
import { resolverAmbiente, tituloAba } from "./ambiente";

describe("resolverAmbiente", () => {
  it.each([
    ["prod", "prod"],
    ["test", "test"],
    ["local", "local"],
    [undefined, "desconhecido"],
    ["", "desconhecido"],
    ["  prod  ", "prod"],
    ["PROD", "desconhecido"],
    ["production", "desconhecido"],
    ["teste", "desconhecido"],
  ] as const)("%j -> %s", (raw, esperado) => {
    expect(resolverAmbiente(raw).id).toBe(esperado);
  });
});

describe("tituloAba", () => {
  it("prod devolve a base intacta", () => {
    expect(tituloAba("e-vinha", resolverAmbiente("prod"))).toBe("e-vinha");
  });
  it("prefixa nos demais", () => {
    expect(tituloAba("e-vinha", resolverAmbiente("test"))).toBe(
      "[Teste] e-vinha",
    );
    expect(tituloAba("e-vinha", resolverAmbiente("local"))).toBe(
      "[Local] e-vinha",
    );
    expect(tituloAba("e-vinha", resolverAmbiente("x"))).toBe(
      "[Não identificado] e-vinha",
    );
  });
});
