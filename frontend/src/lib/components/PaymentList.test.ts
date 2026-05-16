import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/svelte";
import PaymentList from "$lib/components/PaymentList.svelte";

type Payment = { method: "dinheiro" | "square" | "etransfer"; amount: number };

describe("PaymentList", () => {
  it("mostra estado vazio quando payments = []", () => {
    render(PaymentList, { payments: [] });
    expect(screen.getByText("Nenhum pagamento registrado.")).toBeTruthy();
  });

  it("renderiza labels pt-BR e valores formatados para cada pagamento", () => {
    const payments: Payment[] = [
      { method: "dinheiro", amount: 1000 },
      { method: "square", amount: 2500 },
      { method: "etransfer", amount: 500 },
    ];
    render(PaymentList, { payments });
    expect(screen.getByText("Dinheiro")).toBeTruthy();
    expect(screen.getByText("Square")).toBeTruthy();
    expect(screen.getByText("E-transfer")).toBeTruthy();
    expect(screen.getByText("$10.00")).toBeTruthy();
    expect(screen.getByText("$25.00")).toBeTruthy();
    expect(screen.getByText("$5.00")).toBeTruthy();
  });

  it("clicar revogar mostra confirmação e emite onrevoke(index, expected) ao confirmar", async () => {
    const onrevoke = vi.fn();
    const payments: Payment[] = [{ method: "dinheiro", amount: 1500 }];
    render(PaymentList, { payments, onrevoke });

    // Clica no ícone de revogação
    await fireEvent.click(
      screen.getByRole("button", { name: /revogar pagamento/i }),
    );

    // Confirmação deve aparecer com método e valor
    expect(screen.getByText(/Revogar Dinheiro \$15\.00\?/)).toBeTruthy();

    // Confirma
    await fireEvent.click(screen.getByRole("button", { name: /confirmar/i }));

    expect(onrevoke).toHaveBeenCalledOnce();
    expect(onrevoke).toHaveBeenCalledWith(0, {
      method: "dinheiro",
      amount: 1500,
    });
  });

  it("clicar cancelar após iniciar revogação não emite onrevoke", async () => {
    const onrevoke = vi.fn();
    const payments: Payment[] = [{ method: "square", amount: 2000 }];
    render(PaymentList, { payments, onrevoke });

    await fireEvent.click(
      screen.getByRole("button", { name: /revogar pagamento/i }),
    );
    // Cancela na confirmação
    await fireEvent.click(screen.getByRole("button", { name: /cancelar/i }));

    expect(onrevoke).not.toHaveBeenCalled();
    // Linha normal deve estar de volta
    expect(screen.getByText("Square")).toBeTruthy();
  });

  it("clicar editar revela campos pré-preenchidos e emite onedit ao salvar com novo valor", async () => {
    const onedit = vi.fn();
    const payments: Payment[] = [{ method: "dinheiro", amount: 1000 }];
    render(PaymentList, { payments, onedit });

    // Clica no ícone de edição
    await fireEvent.click(
      screen.getByRole("button", { name: /editar pagamento/i }),
    );

    // Input deve aparecer pré-preenchido com "10.00"
    const input = screen.getByRole("textbox");
    expect((input as HTMLInputElement).value).toBe("10.00");

    // Altera para $20.00
    await fireEvent.input(input, { target: { value: "20.00" } });

    await fireEvent.click(screen.getByRole("button", { name: /salvar/i }));

    expect(onedit).toHaveBeenCalledOnce();
    expect(onedit).toHaveBeenCalledWith(
      0,
      { method: "dinheiro", amount: 1000 },
      { method: "dinheiro", amount: 2000 },
    );
  });

  it("salvar com valor zero exibe erro e não emite onedit", async () => {
    const onedit = vi.fn();
    const payments: Payment[] = [{ method: "dinheiro", amount: 1000 }];
    render(PaymentList, { payments, onedit });

    await fireEvent.click(
      screen.getByRole("button", { name: /editar pagamento/i }),
    );

    const input = screen.getByRole("textbox");
    await fireEvent.input(input, { target: { value: "0" } });
    await fireEvent.click(screen.getByRole("button", { name: /salvar/i }));

    expect(onedit).not.toHaveBeenCalled();
    expect(screen.getByText("Informe um valor maior que zero.")).toBeTruthy();
  });
});
