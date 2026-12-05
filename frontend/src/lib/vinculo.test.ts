import { describe, it, expect } from "vitest";
import { patchPessoaId, textoSemPessoaEscolhida } from "./vinculo";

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

describe("textoSemPessoaEscolhida", () => {
  it("nome digitado sem pessoa escolhida → true", () => {
    expect(textoSemPessoaEscolhida("", "Maria", "")).toBe(true);
  });

  it("só contato (telefone/@usuário, name vazio) sem pessoa → true", () => {
    expect(textoSemPessoaEscolhida("", "", "+1 416 555 0100")).toBe(true);
    expect(textoSemPessoaEscolhida("", "", "@maria")).toBe(true);
  });

  it("campos vazios ou só espaços → false (anônimo legítimo)", () => {
    expect(textoSemPessoaEscolhida("", "", "")).toBe(false);
    expect(textoSemPessoaEscolhida("", "  ", "\t")).toBe(false);
  });

  it("pessoa escolhida → false, mesmo com texto no picker", () => {
    expect(textoSemPessoaEscolhida("p-1", "Maria", "@maria")).toBe(false);
    expect(textoSemPessoaEscolhida("p-1", "", "")).toBe(false);
  });
});
