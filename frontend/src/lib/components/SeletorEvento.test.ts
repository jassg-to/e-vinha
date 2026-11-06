import { describe, it, expect, vi } from "vitest";
import { render, fireEvent } from "@testing-library/svelte";
import SeletorEvento from "./SeletorEvento.svelte";
import type { Evento } from "$lib/types";

const opcoes = [
  { id: "a", date: "2026-10-10" },
  { id: "b", date: "2026-10-25" },
] as Evento[];

function montar(extra: Record<string, unknown> = {}) {
  const onescolher = vi.fn<(id: string) => boolean | void>();
  const r = render(SeletorEvento, {
    props: { opcoes, selecionadoId: "a", aviso: null, onescolher, ...extra },
  });
  const select = r.getByLabelText("Evento") as HTMLSelectElement;
  return { ...r, select, onescolher };
}

describe("SeletorEvento", () => {
  it("placeholder presente e desabilitado", () => {
    const { select } = montar();
    const ph = select.querySelector("option[value='']") as HTMLOptionElement;
    expect(ph.textContent).toBe("Escolha um evento");
    expect(ph.disabled).toBe(true);
  });

  it("reflete o selecionadoId e formata as datas", () => {
    const { select, getByText } = montar();
    expect(select.value).toBe("a");
    expect(getByText("25/10/2026")).toBeTruthy();
  });

  it("selecionadoId null → valor vazio", () => {
    const { select } = montar({ selecionadoId: null });
    expect(select.value).toBe("");
  });

  it("aviso só renderiza com texto", () => {
    const sem = montar();
    expect(sem.queryByRole("status")).toBeNull();
    sem.unmount();
    const com = montar({ aviso: "Você está em outro evento." });
    expect(com.getByRole("status").textContent).toContain(
      "Você está em outro evento.",
    );
  });

  it("disabled é repassado", () => {
    const { select } = montar({ disabled: true });
    expect(select.disabled).toBe(true);
  });

  it("change chama onescolher com o id", async () => {
    const { select, onescolher } = montar();
    await fireEvent.change(select, { target: { value: "b" } });
    expect(onescolher).toHaveBeenCalledWith("b");
  });

  it("onescolher devolvendo false reverte o select", async () => {
    const onescolher = vi.fn(() => false);
    const { select } = montar({ onescolher });
    await fireEvent.change(select, { target: { value: "b" } });
    expect(onescolher).toHaveBeenCalledWith("b");
    expect(select.value).toBe("a");
  });
});
