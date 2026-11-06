import { describe, it, expect } from "vitest";
import { render, fireEvent } from "@testing-library/svelte";
import DatePicker from "./DatePicker.svelte";

// Cobre a lógica de calendário que o smoke e2e não exercita: offset de domingo
// na grade de 42 células, navegação de mês cruzando o ano, pick() (seta valor +
// fecha o popup) e o render do valor inicial via formatDateBR.

// weekdayOf interpreta uma ISO YYYY-MM-DD como data LOCAL (igual ao componente,
// que monta Date com new Date(y, m, d)) — evita o shift de fuso de new Date(iso).
function weekdayOf(iso: string): number {
  const [y, m, d] = iso.split("-").map(Number);
  return new Date(y, m - 1, d).getDay();
}

describe("DatePicker", () => {
  it("render do valor inicial via formatDateBR (dd/MM/yyyy)", () => {
    const { getByText } = render(DatePicker, {
      props: { label: "Data", value: "2026-06-24" },
    });
    expect(getByText("24/06/2026")).toBeTruthy();
  });

  it("placeholder '—' quando value vazio", () => {
    const { getByText } = render(DatePicker, {
      props: { label: "Data", value: "" },
    });
    expect(getByText("—")).toBeTruthy();
  });

  it("abre o popup ao clicar no gatilho", async () => {
    const { getByRole, queryByRole } = render(DatePicker, {
      props: { label: "Data", value: "2026-06-24" },
    });
    expect(queryByRole("dialog")).toBeNull();
    await fireEvent.click(getByRole("button", { name: /Data/ }));
    expect(getByRole("dialog")).toBeTruthy();
  });

  it("grade de 42 células: 1ª coluna é domingo, última é sábado (offset de domingo)", async () => {
    const { getByRole, container } = render(DatePicker, {
      props: { label: "Data", value: "2026-06-24" },
    });
    await fireEvent.click(getByRole("button", { name: /Data/ }));

    const cells = Array.from(
      container.querySelectorAll<HTMLElement>("button.cell[data-iso]"),
    );
    expect(cells).toHaveLength(42);

    // Primeira célula da grade cai num domingo (getDay()===0); a última, sábado.
    expect(weekdayOf(cells[0].dataset.iso!)).toBe(0);
    expect(weekdayOf(cells[41].dataset.iso!)).toBe(6);

    // Toda primeira célula de cada semana (índices 0,7,...,35) é domingo.
    for (let i = 0; i < 42; i += 7) {
      expect(weekdayOf(cells[i].dataset.iso!)).toBe(0);
    }
  });

  it("navegação de mês cruzando dezembro → janeiro vira o ano", async () => {
    const { getByRole, getByText } = render(DatePicker, {
      props: { label: "Data", value: "2025-12-15" },
    });
    await fireEvent.click(getByRole("button", { name: /Data/ }));
    expect(getByText("dezembro 2025")).toBeTruthy();

    await fireEvent.click(getByRole("button", { name: "Próximo mês" }));
    expect(getByText("janeiro 2026")).toBeTruthy();
  });

  it("navegação de mês cruzando janeiro → dezembro volta o ano", async () => {
    const { getByRole, getByText } = render(DatePicker, {
      props: { label: "Data", value: "2025-01-15" },
    });
    await fireEvent.click(getByRole("button", { name: /Data/ }));
    expect(getByText("janeiro 2025")).toBeTruthy();

    await fireEvent.click(getByRole("button", { name: "Mês anterior" }));
    expect(getByText("dezembro 2024")).toBeTruthy();
  });

  it("pick() seta o valor e fecha o popup", async () => {
    const { getByRole, queryByRole, container, getByText } = render(
      DatePicker,
      {
        props: { label: "Data", value: "2026-06-24" },
      },
    );
    await fireEvent.click(getByRole("button", { name: /Data/ }));

    const alvo = container.querySelector<HTMLElement>(
      'button.cell[data-iso="2026-06-10"]',
    );
    expect(alvo).not.toBeNull();
    await fireEvent.click(alvo!);

    // Popup fecha no clique (sem OK/Cancelar) e o gatilho reflete a nova data.
    expect(queryByRole("dialog")).toBeNull();
    expect(getByText("10/06/2026")).toBeTruthy();
  });
});
