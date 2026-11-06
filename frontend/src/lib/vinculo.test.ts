import { describe, it, expect } from "vitest";
import { patchPessoaId } from "./vinculo";

describe("patchPessoaId", () => {
  it("iguais (vinculada, sem mudança) → undefined (omite a chave, no-op)", () => {
    expect(patchPessoaId("pessoa-1", "pessoa-1")).toBeUndefined();
  });

  it("iguais (órfã, sem mudança) → undefined — não manda null à toa", () => {
    expect(patchPessoaId("", "")).toBeUndefined();
  });

  it('atual="" com original preenchido → null (desvincula)', () => {
    expect(patchPessoaId("pessoa-1", "")).toBeNull();
  });

  it("atual preenchido, diferente do original → atual (vincula/troca)", () => {
    expect(patchPessoaId("pessoa-1", "pessoa-2")).toBe("pessoa-2");
  });

  it("original órfã, atual preenchido → atual (adoção)", () => {
    expect(patchPessoaId("", "pessoa-1")).toBe("pessoa-1");
  });
});
