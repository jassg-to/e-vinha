import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/svelte";

vi.mock("$lib/api", () => ({
  api: { updateFundoCaixa: vi.fn().mockResolvedValue({}) },
}));

vi.mock("$lib/stores/snackbar", () => ({
  snackbarStore: {
    show: vi.fn(),
    subscribe: vi.fn(() => () => {}),
    dismiss: vi.fn(),
    clear: vi.fn(),
  },
}));

import { api } from "$lib/api";
import FundoCaixaPanel from "./FundoCaixaPanel.svelte";
import Harness from "./FundoCaixaPanelHarness.svelte";
import type { ContaDenominacoes, Evento } from "$lib/types";

const ZEROS: ContaDenominacoes = {
  c100: 0,
  c50: 0,
  c20: 0,
  c10: 0,
  c5: 0,
  c2: 0,
  c1: 0,
  c025: 0,
  c010: 0,
  c005: 0,
};

function evento(over: Partial<Evento> = {}): Evento {
  return {
    id: "e1",
    fundoCaixaInicial: { ...ZEROS, c20: 3 },
    fundoCaixaFinal: null,
    fundoFinalIncluiInicial: false,
    ...over,
  } as Evento;
}

function montar(ev: Evento = evento()) {
  return render(FundoCaixaPanel, {
    props: { eventoId: "e1", evento: ev, somaDinheiroCents: 0 },
  });
}

const campo = (nome: RegExp) =>
  screen.getByRole("spinbutton", { name: nome }) as HTMLInputElement;

beforeEach(() => vi.clearAllMocks());

describe("FundoCaixaPanel — Descartar", () => {
  it("não aparece com as seções limpas", () => {
    montar();
    expect(screen.queryByRole("button", { name: "Descartar" })).toBeNull();
  });

  it("aparece ao digitar; clicar restaura o valor salvo, some e não chama a API", async () => {
    montar();
    const c20 = campo(/\$20 fundo inicial/);
    expect(c20.value).toBe("3");
    await fireEvent.input(c20, { target: { value: "9" } });
    expect(campo(/\$20 fundo inicial/).value).toBe("9");
    await fireEvent.click(screen.getByRole("button", { name: "Descartar" }));
    expect(campo(/\$20 fundo inicial/).value).toBe("3");
    expect(screen.queryByRole("button", { name: "Descartar" })).toBeNull();
    expect(api.updateFundoCaixa).not.toHaveBeenCalled();
  });

  it("seção sem valor salvo volta a zero", async () => {
    montar();
    await fireEvent.input(campo(/\$20 fundo final/), {
      target: { value: "5" },
    });
    await fireEvent.click(screen.getByRole("button", { name: "Descartar" }));
    expect(campo(/\$20 fundo final/).value).toBe("0");
  });

  it("seções inicial e final são independentes", async () => {
    montar();
    await fireEvent.input(campo(/\$20 fundo inicial/), {
      target: { value: "9" },
    });
    await fireEvent.input(campo(/\$20 fundo final/), {
      target: { value: "4" },
    });
    expect(screen.getAllByRole("button", { name: "Descartar" })).toHaveLength(
      2,
    );
    await fireEvent.click(
      screen.getAllByRole("button", { name: "Descartar" })[0],
    );
    expect(campo(/\$20 fundo inicial/).value).toBe("3");
    expect(campo(/\$20 fundo final/).value).toBe("4");
    expect(screen.getAllByRole("button", { name: "Descartar" })).toHaveLength(
      1,
    );
  });
});

describe("FundoCaixaPanel — estrutura", () => {
  it("as seções Inicial e Final são irmãs dentro de .contagens", () => {
    const { container } = montar();
    const secoes = container.querySelectorAll(".contagens > .contagem-section");
    expect(secoes).toHaveLength(2);
    expect(secoes[0].querySelector(".contagem-section")).toBeNull();
    expect(secoes[0].textContent).toContain("Fundo Inicial");
    expect(secoes[1].textContent).toContain("Fundo Final");
  });
});

describe("FundoCaixaPanel — saídas sujo e salvando", () => {
  const saida = (id: string) => screen.getByTestId(id).textContent;

  it("sujo vira true ao digitar e false após Descartar", async () => {
    render(Harness, { props: { evento: evento() } });
    expect(saida("sujo")).toBe("false");
    await fireEvent.input(campo(/\$20 fundo inicial/), {
      target: { value: "9" },
    });
    await waitFor(() => expect(saida("sujo")).toBe("true"));
    await fireEvent.click(screen.getByRole("button", { name: "Descartar" }));
    await waitFor(() => expect(saida("sujo")).toBe("false"));
  });

  it("salvando fica true durante o salvamento pendente e Descartar fica desabilitado", async () => {
    let resolver: () => void = () => {};
    vi.mocked(api.updateFundoCaixa).mockReturnValueOnce(
      new Promise((res) => {
        resolver = () => res({} as Evento);
      }),
    );
    render(Harness, { props: { evento: evento() } });
    await fireEvent.input(campo(/\$20 fundo inicial/), {
      target: { value: "9" },
    });
    await fireEvent.click(
      screen.getByRole("button", { name: "Salvar inicial" }),
    );
    await waitFor(() => expect(saida("salvando")).toBe("true"));
    const descartar = screen.getByRole("button", {
      name: "Descartar",
    }) as HTMLButtonElement;
    expect(descartar.disabled).toBe(true);

    resolver();
    await waitFor(() => expect(saida("salvando")).toBe("false"));
    await waitFor(() => expect(saida("sujo")).toBe("false"));
  });
});

describe("FundoCaixaPanel — compras de emergência (lancamento-almoco D5)", () => {
  const eventoComFinal = () =>
    evento({ fundoCaixaFinal: { ...ZEROS, c20: 5 } }); // $100

  it("com 0, o DOM da tabela da Diferença fica igual ao de antes (sem a linha)", () => {
    const { container } = render(FundoCaixaPanel, {
      props: {
        eventoId: "e1",
        evento: eventoComFinal(),
        somaDinheiroCents: 3000,
      },
    });
    const antes = container.querySelector(".diferenca-componentes")!.innerHTML;
    expect(antes).not.toContain("Compras de emergência");
    const { container: c2 } = render(FundoCaixaPanel, {
      props: {
        eventoId: "e1",
        evento: eventoComFinal(),
        somaDinheiroCents: 3000,
        somaComprasCents: 0,
      },
    });
    expect(c2.querySelector(".diferenca-componentes")!.innerHTML).toBe(antes);
  });

  it("com 1200, a linha aparece e a Diferença soma", () => {
    const { container } = render(FundoCaixaPanel, {
      props: {
        eventoId: "e1",
        evento: eventoComFinal(),
        somaDinheiroCents: 3000,
        somaComprasCents: 1200,
      },
    });
    const tabela = container.querySelector(".diferenca-componentes")!;
    expect(tabela.textContent).toContain("+ Compras de emergência");
    expect(tabela.textContent).toContain("$12.00");
    // 10000 - 3000 + 1200 = 8200
    expect(tabela.querySelector(".diferenca-liquida")!.textContent).toContain(
      "$82.00",
    );
  });
});
