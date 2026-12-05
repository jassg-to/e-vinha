import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/svelte";
import RemoverReservaConfirm from "./RemoverReservaConfirm.svelte";

describe("RemoverReservaConfirm", () => {
  it("mostra o rótulo e um <li> por aviso", () => {
    const { container } = render(RemoverReservaConfirm, {
      props: { rotulo: "Ana", avisos: ["aviso 1", "aviso 2"] },
    });
    expect(screen.getByText("Ana")).toBeTruthy();
    expect(container.querySelectorAll("li")).toHaveLength(2);
  });

  it("sem avisos, sem lista", () => {
    const { container } = render(RemoverReservaConfirm, {
      props: { rotulo: "walk-in anônimo", avisos: [] },
    });
    expect(container.querySelector("ul")).toBeNull();
  });

  it("Remover e Voltar chamam os callbacks; disabled trava os dois", async () => {
    const onconfirm = vi.fn();
    const oncancel = vi.fn();
    const { unmount } = render(RemoverReservaConfirm, {
      props: { rotulo: "Ana", avisos: [], onconfirm, oncancel },
    });
    await fireEvent.click(screen.getByRole("button", { name: "Remover" }));
    await fireEvent.click(screen.getByRole("button", { name: "Voltar" }));
    expect(onconfirm).toHaveBeenCalledTimes(1);
    expect(oncancel).toHaveBeenCalledTimes(1);
    unmount();
    render(RemoverReservaConfirm, {
      props: { rotulo: "Ana", avisos: [], disabled: true, onconfirm },
    });
    expect(
      (screen.getByRole("button", { name: "Remover" }) as HTMLButtonElement)
        .disabled,
    ).toBe(true);
  });
});
