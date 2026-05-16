import { describe, it, expect } from "vitest";
import { render, screen, fireEvent, within } from "@testing-library/svelte";

// formatCAD é a única dependência externa do componente neste fluxo.
import ReservaItemsEditor from "./ReservaItemsEditor.svelte";

// ─── Testes (bug G2-6: ordem fixa tradicional/simples/vegana + default simples) ──

describe("ReservaItemsEditor — tipo de prato", () => {
  it("lista os tipos na ordem tradicional, simples, vegana", async () => {
    render(ReservaItemsEditor, {
      props: { items: [], productItems: [], extraCharge: 0, produtos: [] },
    });

    await fireEvent.click(screen.getByText("+ Adicionar prato"));

    const tipoSelect = screen.getAllByRole("combobox")[0] as HTMLSelectElement;
    const valores = within(tipoSelect)
      .getAllByRole("option")
      .map((o) => (o as HTMLOptionElement).value);

    expect(valores).toEqual(["tradicional", "simples", "vegana"]);
  });

  it("novo prato nasce com tipo 'simples' pré-selecionado", async () => {
    render(ReservaItemsEditor, {
      props: { items: [], productItems: [], extraCharge: 0, produtos: [] },
    });

    await fireEvent.click(screen.getByText("+ Adicionar prato"));

    const tipoSelect = screen.getAllByRole("combobox")[0] as HTMLSelectElement;
    expect(tipoSelect.value).toBe("simples");
  });
});
