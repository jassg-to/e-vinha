import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/svelte";
import userEvent from "@testing-library/user-event";
import AnotacaoField from "./AnotacaoField.svelte";
import AnotacaoFieldHarness from "./AnotacaoFieldHarness.svelte";

describe("AnotacaoField", () => {
  it("label associado ao textarea", () => {
    render(AnotacaoField, { value: "" });
    const campo = screen.getByLabelText("Anotação");
    expect(campo.tagName).toBe("TEXTAREA");
  });

  it("maxlength nativo de 500", () => {
    render(AnotacaoField, { value: "" });
    expect(screen.getByLabelText("Anotação").getAttribute("maxlength")).toBe(
      "500",
    );
  });

  it("contador reflete o valor", () => {
    render(AnotacaoField, { value: "chega às 13h" });
    expect(screen.getByText("12/500")).toBeTruthy();
  });

  it("região aria-live existe sempre; anuncia só acima de 450", () => {
    const { container, rerender } = render(AnotacaoField, { value: "curto" });
    const live = container.querySelector('[aria-live="polite"]');
    expect(live).not.toBeNull();
    expect(live!.textContent).toBe("");
    rerender({ value: "a".repeat(451) });
    expect(
      container.querySelector('[aria-live="polite"]')!.textContent,
    ).toContain("451 de 500");
  });

  it("id explícito vence o gerado", () => {
    render(AnotacaoField, { value: "", id: "meu-id" });
    expect(screen.getByLabelText("Anotação").id).toBe("meu-id");
  });
});

describe("AnotacaoField — bind e dois campos (Divisão)", () => {
  it("digitar atualiza o bind do pai", async () => {
    render(AnotacaoFieldHarness, { inicial: "" });
    await userEvent.type(screen.getByLabelText("Anotação (nova)"), "só a mãe");
    expect(screen.getByTestId("direita").textContent).toBe("só a mãe");
    expect(screen.getByTestId("esquerda").textContent).toBe("");
  });

  it("dois campos sem id têm ids distintos e cada label aponta para o seu textarea", () => {
    render(AnotacaoFieldHarness, { inicial: "original" });
    const esq = screen.getByLabelText(
      "Anotação (original)",
    ) as HTMLTextAreaElement;
    const dir = screen.getByLabelText("Anotação (nova)") as HTMLTextAreaElement;
    expect(esq).not.toBe(dir);
    expect(esq.id).not.toBe("");
    expect(esq.id).not.toBe(dir.id);
    expect(esq.value).toBe("original");
    expect(dir.value).toBe("");
  });
});
