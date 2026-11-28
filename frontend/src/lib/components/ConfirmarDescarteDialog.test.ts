import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, fireEvent } from "@testing-library/svelte";
import ConfirmarDescarteDialog from "./ConfirmarDescarteDialog.svelte";

// jsdom não implementa showModal/close do <dialog> (R6): stub local.
beforeEach(() => {
  HTMLDialogElement.prototype.showModal = vi.fn(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute("open", "");
  });
  HTMLDialogElement.prototype.close = vi.fn(function (this: HTMLDialogElement) {
    this.removeAttribute("open");
  });
});

function montar() {
  const onconfirmar = vi.fn();
  const oncontinuar = vi.fn();
  render(ConfirmarDescarteDialog, { open: true, onconfirmar, oncontinuar });
  return { onconfirmar, oncontinuar };
}

describe("ConfirmarDescarteDialog", () => {
  it("renderiza headline e corpo", () => {
    montar();
    const dlg = screen.getByRole("alertdialog", { hidden: true });
    const texto = (dlg.textContent ?? "").replace(/\s+/g, " ");
    expect(texto).toContain("Descartar alterações?");
    expect(texto).toContain(
      "As alterações desta reserva não foram salvas e serão perdidas.",
    );
    expect(texto).toContain("Correções feitas no cadastro da pessoa");
  });

  it("'Descartar' chama onconfirmar uma vez e não oncontinuar", async () => {
    const { onconfirmar, oncontinuar } = montar();
    await fireEvent.click(
      screen.getByRole("button", { name: "Descartar", hidden: true }),
    );
    // o Dialog real dispararia `close` depois; "Descartar" não deve continuar
    const dlg = screen.getByRole("alertdialog", { hidden: true });
    await fireEvent(dlg, new Event("close"));
    expect(onconfirmar).toHaveBeenCalledTimes(1);
    expect(oncontinuar).not.toHaveBeenCalled();
  });

  it("'Continuar editando' chama oncontinuar", async () => {
    const { onconfirmar, oncontinuar } = montar();
    await fireEvent.click(
      screen.getByRole("button", { name: "Continuar editando", hidden: true }),
    );
    expect(oncontinuar).toHaveBeenCalled();
    expect(onconfirmar).not.toHaveBeenCalled();
  });

  it("evento close sem clique chama oncontinuar (Esc / clique fora)", async () => {
    const { onconfirmar, oncontinuar } = montar();
    const dlg = screen.getByRole("alertdialog", { hidden: true });
    await fireEvent(dlg, new Event("close"));
    expect(oncontinuar).toHaveBeenCalledTimes(1);
    expect(onconfirmar).not.toHaveBeenCalled();
  });
});
