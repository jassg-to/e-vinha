import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/svelte";
import PaymentForm from "./PaymentForm.svelte";
import Harness from "./PaymentFormHarness.svelte";

describe("PaymentForm — modo normal (inalterado)", () => {
  it("submete os pagamentos > 0 e limpa os campos", async () => {
    const onsubmit = vi.fn();
    render(PaymentForm, { props: { onsubmit } });
    const dinheiro = screen.getByLabelText(/Dinheiro/) as HTMLInputElement;
    await fireEvent.input(dinheiro, { target: { value: "10" } });
    await fireEvent.click(
      screen.getByRole("button", { name: "Registrar pagamento" }),
    );
    expect(onsubmit).toHaveBeenCalledWith({
      payments: [{ method: "dinheiro", amount: 1000 }],
    });
    expect(dinheiro.value).toBe("");
  });

  it("botão desabilitado sem valor", () => {
    render(PaymentForm, {});
    const b = screen.getByRole("button", {
      name: "Registrar pagamento",
    }) as HTMLButtonElement;
    expect(b.disabled).toBe(true);
  });
});

describe("PaymentForm — modo embutido (lancamento-almoco D3)", () => {
  it("sem <form> nem botão; digitar atualiza o rascunho do pai", async () => {
    const { container } = render(Harness);
    expect(container.querySelector("form")).toBeNull();
    expect(
      screen.queryByRole("button", { name: "Registrar pagamento" }),
    ).toBeNull();
    await fireEvent.input(screen.getByLabelText(/Dinheiro/), {
      target: { value: "10" },
    });
    expect(screen.getByTestId("dinheiro").textContent).toBe("10");
  });

  it("Enter num campo não limpa nada", async () => {
    render(Harness);
    const campo = screen.getByLabelText(/Dinheiro/) as HTMLInputElement;
    await fireEvent.input(campo, { target: { value: "7" } });
    await fireEvent.keyDown(campo, { key: "Enter" });
    expect(campo.value).toBe("7");
    expect(screen.getByTestId("dinheiro").textContent).toBe("7");
  });

  it("desmontar e remontar com o mesmo rascunho mostra os valores de volta", async () => {
    render(Harness);
    await fireEvent.input(screen.getByLabelText(/Dinheiro/), {
      target: { value: "12.5" },
    });
    await fireEvent.click(screen.getByRole("button", { name: "alternar" }));
    expect(screen.queryByLabelText(/Dinheiro/)).toBeNull();
    await fireEvent.click(screen.getByRole("button", { name: "alternar" }));
    expect((screen.getByLabelText(/Dinheiro/) as HTMLInputElement).value).toBe(
      "12.5",
    );
  });
});
