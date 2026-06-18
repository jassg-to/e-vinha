import { describe, it, expect, vi } from "vitest";
import { render, fireEvent } from "@testing-library/svelte";
import WalkinControl from "./WalkinControl.svelte";

const noop = vi.fn();

describe("WalkinControl", () => {
  it("exibe o valor atual", () => {
    const { getByText } = render(WalkinControl, {
      props: {
        label: "Almoço",
        value: 5,
        onDecrement: noop,
        onIncrement: noop,
      },
    });
    expect(getByText("5")).toBeTruthy();
  });

  it("exibe '—' quando value é null", () => {
    const { getByText } = render(WalkinControl, {
      props: {
        label: "Almoço",
        value: null,
        onDecrement: noop,
        onIncrement: noop,
      },
    });
    expect(getByText("—")).toBeTruthy();
  });

  it("botão − desabilitado quando value = 0", () => {
    const { getByLabelText } = render(WalkinControl, {
      props: {
        label: "Jantar",
        value: 0,
        onDecrement: noop,
        onIncrement: noop,
      },
    });
    expect(
      getByLabelText("Reduzir vagas Jantar").hasAttribute("disabled"),
    ).toBe(true);
  });

  it("chama onIncrement ao clicar +", async () => {
    const onIncrement = vi.fn();
    const { getByLabelText } = render(WalkinControl, {
      props: { label: "Jantar", value: 3, onDecrement: noop, onIncrement },
    });
    await fireEvent.click(getByLabelText("Aumentar vagas Jantar"));
    expect(onIncrement).toHaveBeenCalledOnce();
  });

  it("chama onDecrement ao clicar −", async () => {
    const onDecrement = vi.fn();
    const { getByLabelText } = render(WalkinControl, {
      props: { label: "Jantar", value: 3, onDecrement, onIncrement: noop },
    });
    await fireEvent.click(getByLabelText("Reduzir vagas Jantar"));
    expect(onDecrement).toHaveBeenCalledOnce();
  });

  it("alvos touch ≥48px via TouchTarget", () => {
    const { container } = render(WalkinControl, {
      props: {
        label: "Almoço",
        value: 2,
        onDecrement: noop,
        onIncrement: noop,
      },
    });
    const targets = container.querySelectorAll(".touch-target");
    targets.forEach((t) => {
      expect((t as HTMLElement).style.minWidth).toBe("48px");
      expect((t as HTMLElement).style.minHeight).toBe("48px");
    });
  });
});
