import { describe, it, expect, vi } from "vitest";
import { render, fireEvent } from "@testing-library/svelte";
import AuditFilter from "./AuditFilter.svelte";

describe("AuditFilter", () => {
  it("não tem campo de UID", () => {
    const { container } = render(AuditFilter, {
      props: { onFilter: vi.fn() },
    });
    const labels = Array.from(container.querySelectorAll("label")).map(
      (l) => l.textContent?.toLowerCase() ?? "",
    );
    expect(labels.some((l) => l.includes("uid"))).toBe(false);
  });

  it("tem campo de nome do ator", () => {
    const { getByLabelText } = render(AuditFilter, {
      props: { onFilter: vi.fn() },
    });
    expect(getByLabelText(/ator/i)).toBeTruthy();
  });

  it("tem campo de ação", () => {
    const { getByLabelText } = render(AuditFilter, {
      props: { onFilter: vi.fn() },
    });
    expect(getByLabelText(/ação/i)).toBeTruthy();
  });

  it("chama onFilter com nome e acao ao submeter", async () => {
    const onFilter = vi.fn();
    const { getByLabelText, getByText } = render(AuditFilter, {
      props: { onFilter },
    });
    await fireEvent.input(getByLabelText(/ator/i), {
      target: { value: "João" },
    });
    await fireEvent.input(getByLabelText(/ação/i), {
      target: { value: "papéis" },
    });
    await fireEvent.submit(getByText("Filtrar").closest("form")!);
    expect(onFilter).toHaveBeenCalledWith({ nome: "João", acao: "papéis" });
  });

  it("limpa campos ao clicar Limpar", async () => {
    const onFilter = vi.fn();
    const { getByText } = render(AuditFilter, { props: { onFilter } });
    await fireEvent.click(getByText("Limpar"));
    expect(onFilter).toHaveBeenCalledWith({});
  });
});
