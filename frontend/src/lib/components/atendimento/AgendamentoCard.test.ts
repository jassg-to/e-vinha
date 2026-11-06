import { describe, it, expect, vi } from "vitest";
import { render, fireEvent } from "@testing-library/svelte";
import AgendamentoCard from "./AgendamentoCard.svelte";
import type { Agendamento } from "$lib/types";

function ag(overrides: Partial<Agendamento> = {}): Agendamento {
  return {
    id: "ag-1",
    name: "Maria Silva",
    contact: "",
    date: "2026-07-01",
    slot: "18:10",
    status: "agendado",
    notes: "",
    pessoaId: "",
    createdAt: "2026-06-30T10:00:00Z",
    createdBy: "uid-1",
    updatedAt: "2026-06-30T10:00:00Z",
    // #8b: zero-values dos campos de emergencial/voluntário. Os derivados
    // (*Name, locked) vêm do servidor — aqui são só o que o Card renderiza.
    isEmergency: false,
    plannedVolunteerPessoaId: "",
    actualVolunteerPessoaId: "",
    plannedVolunteerName: "",
    actualVolunteerName: "",
    locked: false,
    ...overrides,
  };
}

describe("AgendamentoCard — variant recepcao", () => {
  it("mostra chip de origem 'Agendamento' quando há slot", () => {
    const { getByText } = render(AgendamentoCard, {
      props: { agendamento: ag(), variant: "recepcao" },
    });
    expect(getByText("Agendamento")).toBeTruthy();
  });

  it("mostra chip de origem 'Encaixe' quando não há slot", () => {
    const { getByText } = render(AgendamentoCard, {
      props: {
        agendamento: ag({ slot: "", status: "walk-in" }),
        variant: "recepcao",
      },
    });
    // "Encaixe" aparece no chip de origem; o badge de status walk-in
    // também usa o label "Encaixe" — asserimos o chip pelo seletor.
    expect(getByText("Encaixe", { selector: ".origem" })).toBeTruthy();
  });

  it("oculta a data na recepção (tela é só hoje)", () => {
    const { container } = render(AgendamentoCard, {
      props: { agendamento: ag(), variant: "recepcao" },
    });
    expect(container.querySelector(".data")).toBeNull();
  });

  it("oculta Editar e Cancelar na recepção", () => {
    const { queryByText } = render(AgendamentoCard, {
      props: { agendamento: ag(), variant: "recepcao" },
    });
    expect(queryByText("Editar")).toBeNull();
    expect(queryByText("Cancelar")).toBeNull();
  });

  it("dispara onConsultaSeguinte ao clicar em Consulta seguinte", async () => {
    const onConsultaSeguinte = vi.fn();
    const { getByText } = render(AgendamentoCard, {
      props: { agendamento: ag(), variant: "recepcao", onConsultaSeguinte },
    });
    await fireEvent.click(getByText("Consulta seguinte"));
    expect(onConsultaSeguinte).toHaveBeenCalledOnce();
  });

  it("cancelado: sem ações de chegada, esmaecido, com Consulta seguinte", () => {
    const { queryByText, getByText, container } = render(AgendamentoCard, {
      props: { agendamento: ag({ status: "cancelado" }), variant: "recepcao" },
    });
    expect(queryByText("Confirmar chegada")).toBeNull();
    expect(queryByText("Não compareceu")).toBeNull();
    expect(queryByText("Remarcar")).toBeNull();
    expect(getByText("Consulta seguinte")).toBeTruthy();
    expect(container.querySelector(".agendamento-card.cancelado")).toBeTruthy();
  });

  it("remarcado: sem ações de chegada, com Consulta seguinte", () => {
    const { queryByText, getByText } = render(AgendamentoCard, {
      props: { agendamento: ag({ status: "remarcado" }), variant: "recepcao" },
    });
    expect(queryByText("Confirmar chegada")).toBeNull();
    expect(queryByText("Não compareceu")).toBeNull();
    expect(queryByText("Remarcar")).toBeNull();
    expect(getByText("Consulta seguinte")).toBeTruthy();
  });

  it("no-show: oferece Confirmar chegada (chegada atrasada), sem reverter", () => {
    const { getByText, queryByRole } = render(AgendamentoCard, {
      props: { agendamento: ag({ status: "no-show" }), variant: "recepcao" },
    });
    expect(getByText("Confirmar chegada")).toBeTruthy();
    // o badge de status também diz "Não compareceu" — asserimos o botão
    expect(queryByRole("button", { name: /Não compareceu/ })).toBeNull();
  });

  it("dispara onSetStatus('confirmado') ao confirmar chegada", async () => {
    const onSetStatus = vi.fn();
    const { getByText } = render(AgendamentoCard, {
      props: { agendamento: ag(), variant: "recepcao", onSetStatus },
    });
    await fireEvent.click(getByText("Confirmar chegada"));
    expect(onSetStatus).toHaveBeenCalledWith("confirmado");
  });
});

describe("AgendamentoCard — variant gerencia (default)", () => {
  it("mantém data, Editar e Cancelar; sem chip de origem nem Consulta seguinte", () => {
    const { getByText, queryByText, container } = render(AgendamentoCard, {
      props: { agendamento: ag() },
    });
    expect(container.querySelector(".data")).toBeTruthy();
    expect(getByText("Editar")).toBeTruthy();
    expect(getByText("Cancelar")).toBeTruthy();
    expect(container.querySelector(".origem")).toBeNull();
    expect(queryByText("Consulta seguinte")).toBeNull();
  });

  it("remarcado: oculta ações de chegada e Cancelar, mantém Editar", () => {
    const { getByText, queryByText } = render(AgendamentoCard, {
      props: { agendamento: ag({ status: "remarcado" }) },
    });
    expect(queryByText("Confirmar chegada")).toBeNull();
    expect(queryByText("Não compareceu")).toBeNull();
    expect(queryByText("Remarcar")).toBeNull();
    expect(queryByText("Cancelar")).toBeNull();
    expect(getByText("Editar")).toBeTruthy();
  });
});

// #8b: emergencial, nomes de voluntário e trava. A identidade do ator entra
// por PROP (`atorPessoaId`), não por store — basta variar a prop entre os
// casos, sem vi.mock (dissolve o R2-Wc congelado no Architect.md).
describe("AgendamentoCard — emergencial, voluntário e trava (#8b)", () => {
  it("mostra chip Emergencial quando isEmergency", () => {
    const { container, getByText } = render(AgendamentoCard, {
      props: { agendamento: ag({ isEmergency: true }), variant: "recepcao" },
    });
    expect(getByText("Emergencial")).toBeTruthy();
    // Emergencial substitui o chip de origem (Agendamento/Encaixe) na recepção.
    expect(container.querySelector(".origem")).toBeNull();
  });

  it("não mostra chip Emergencial quando isEmergency é false", () => {
    const { queryByText } = render(AgendamentoCard, {
      props: { agendamento: ag({ isEmergency: false }) },
    });
    expect(queryByText("Emergencial")).toBeNull();
  });

  it("renderiza nomes de voluntário planejado e efetivo quando presentes", () => {
    const { getByText } = render(AgendamentoCard, {
      props: {
        agendamento: ag({
          plannedVolunteerName: "Ana Voluntária",
          actualVolunteerName: "Bruno Voluntário",
        }),
      },
    });
    expect(getByText(/Voluntário previsto: Ana Voluntária/)).toBeTruthy();
    expect(getByText(/Realizado por Bruno Voluntário/)).toBeTruthy();
  });

  it("não renderiza bloco de voluntários quando os dois nomes estão ausentes", () => {
    const { container } = render(AgendamentoCard, {
      props: { agendamento: ag() },
    });
    expect(container.querySelector(".voluntarios")).toBeNull();
  });

  it("travado para não-dono (gerencia): oculta onSetStatus/onRemarcar/onEditar/onCancelar", () => {
    const { queryByText, container } = render(AgendamentoCard, {
      props: {
        agendamento: ag({
          locked: true,
          actualVolunteerPessoaId: "pessoa-dona",
          actualVolunteerName: "Dona Registro",
        }),
        atorPessoaId: "pessoa-outra",
      },
    });
    expect(queryByText("Confirmar chegada")).toBeNull();
    expect(queryByText("Não compareceu")).toBeNull();
    expect(queryByText("Remarcar")).toBeNull();
    expect(queryByText("Editar")).toBeNull();
    expect(queryByText("Cancelar")).toBeNull();
    const aviso = container.querySelector(".travado");
    expect(aviso).toBeTruthy();
    expect(aviso?.textContent).toContain("Dona Registro");
  });

  it("travado mas o ator é o dono (gerencia): mantém todas as ações, sem aviso", () => {
    const { getByText, container } = render(AgendamentoCard, {
      props: {
        agendamento: ag({
          locked: true,
          actualVolunteerPessoaId: "pessoa-dona",
          actualVolunteerName: "Dona Registro",
        }),
        atorPessoaId: "pessoa-dona",
      },
    });
    expect(getByText("Confirmar chegada")).toBeTruthy();
    expect(getByText("Remarcar")).toBeTruthy();
    expect(getByText("Editar")).toBeTruthy();
    expect(getByText("Cancelar")).toBeTruthy();
    expect(container.querySelector(".travado")).toBeNull();
  });

  it("travado para não-dono (recepcao): oculta ações rápidas, mantém Consulta seguinte", () => {
    const { queryByText, getByText } = render(AgendamentoCard, {
      props: {
        agendamento: ag({
          locked: true,
          actualVolunteerPessoaId: "pessoa-dona",
          actualVolunteerName: "Dona Registro",
        }),
        variant: "recepcao",
        atorPessoaId: "pessoa-outra",
      },
    });
    expect(queryByText("Confirmar chegada")).toBeNull();
    expect(queryByText("Não compareceu")).toBeNull();
    expect(queryByText("Remarcar")).toBeNull();
    // onConsultaSeguinte é navegação pura — permanece mesmo travado (R1-W1).
    expect(getByText("Consulta seguinte")).toBeTruthy();
  });

  it("travado mas o ator é o dono (recepcao): mantém ações rápidas", () => {
    const { getByText } = render(AgendamentoCard, {
      props: {
        agendamento: ag({
          locked: true,
          actualVolunteerPessoaId: "pessoa-dona",
          actualVolunteerName: "Dona Registro",
        }),
        variant: "recepcao",
        atorPessoaId: "pessoa-dona",
      },
    });
    expect(getByText("Confirmar chegada")).toBeTruthy();
    expect(getByText("Remarcar")).toBeTruthy();
    expect(getByText("Consulta seguinte")).toBeTruthy();
  });
});

// af-passes-prescricoes (Passo 29): "Prescrever passes" — invisível nos dois
// eixos (status errado, ator errado), visível só na interseção exata.
describe("AgendamentoCard — ação 'Prescrever passes' (Passo 29)", () => {
  it("invisível quando status !== realizado, mesmo sendo o ator certo", () => {
    const { queryByText } = render(AgendamentoCard, {
      props: {
        agendamento: ag({
          status: "confirmado",
          actualVolunteerPessoaId: "pessoa-dona",
        }),
        atorPessoaId: "pessoa-dona",
        onPrescreverPasses: () => {},
      },
    });
    expect(queryByText("Prescrever passes")).toBeNull();
  });

  it("invisível quando realizado mas o ator NÃO é o actualVolunteer", () => {
    const { queryByText } = render(AgendamentoCard, {
      props: {
        agendamento: ag({
          status: "realizado",
          actualVolunteerPessoaId: "pessoa-dona",
        }),
        atorPessoaId: "pessoa-outra",
        onPrescreverPasses: () => {},
      },
    });
    expect(queryByText("Prescrever passes")).toBeNull();
  });

  it("invisível quando realizado sem nenhum actualVolunteer definido", () => {
    const { queryByText } = render(AgendamentoCard, {
      props: {
        agendamento: ag({ status: "realizado", actualVolunteerPessoaId: "" }),
        atorPessoaId: "",
        onPrescreverPasses: () => {},
      },
    });
    expect(queryByText("Prescrever passes")).toBeNull();
  });

  it("visível na interseção exata: realizado E ator === actualVolunteer", () => {
    const { getByText } = render(AgendamentoCard, {
      props: {
        agendamento: ag({
          status: "realizado",
          actualVolunteerPessoaId: "pessoa-dona",
        }),
        atorPessoaId: "pessoa-dona",
        onPrescreverPasses: () => {},
      },
    });
    expect(getByText("Prescrever passes")).toBeTruthy();
  });

  it("invisível na recepção mesmo na interseção exata (ação é só da gerência)", () => {
    const { queryByText } = render(AgendamentoCard, {
      props: {
        agendamento: ag({
          status: "realizado",
          actualVolunteerPessoaId: "pessoa-dona",
        }),
        variant: "recepcao",
        atorPessoaId: "pessoa-dona",
        onPrescreverPasses: () => {},
      },
    });
    expect(queryByText("Prescrever passes")).toBeNull();
  });

  it("invisível sem o callback onPrescreverPasses, mesmo na interseção exata", () => {
    const { queryByText } = render(AgendamentoCard, {
      props: {
        agendamento: ag({
          status: "realizado",
          actualVolunteerPessoaId: "pessoa-dona",
        }),
        atorPessoaId: "pessoa-dona",
      },
    });
    expect(queryByText("Prescrever passes")).toBeNull();
  });

  it("clicar chama onPrescreverPasses", async () => {
    const onPrescreverPasses = vi.fn();
    const { getByText } = render(AgendamentoCard, {
      props: {
        agendamento: ag({
          status: "realizado",
          actualVolunteerPessoaId: "pessoa-dona",
        }),
        atorPessoaId: "pessoa-dona",
        onPrescreverPasses,
      },
    });
    await fireEvent.click(getByText("Prescrever passes"));
    expect(onPrescreverPasses).toHaveBeenCalledOnce();
  });
});

// af-passes-prescricoes (Passo 27, PSS-019): ações de passe na entrada
// tipo=agendamento da lista de check-in — só na recepção, só quando o caller
// passa os callbacks.
describe("AgendamentoCard — ações de passe na recepção (PSS-019)", () => {
  it("sem callbacks: não mostra nem 'Recebeu passe' nem 'Excluir passe de hoje'", () => {
    const { queryByText } = render(AgendamentoCard, {
      props: { agendamento: ag(), variant: "recepcao" },
    });
    expect(queryByText("Recebeu passe")).toBeNull();
    expect(queryByText("Excluir passe de hoje")).toBeNull();
  });

  it("recebeuPasseHoje=false: mostra 'Recebeu passe'", () => {
    const { getByText, queryByText } = render(AgendamentoCard, {
      props: {
        agendamento: ag(),
        variant: "recepcao",
        recebeuPasseHoje: false,
        onReceberPasse: () => {},
      },
    });
    expect(getByText("Recebeu passe")).toBeTruthy();
    expect(queryByText("Excluir passe de hoje")).toBeNull();
  });

  it("recebeuPasseHoje=true: mostra 'Excluir passe de hoje', não 'Recebeu passe'", () => {
    const { getByText, queryByText } = render(AgendamentoCard, {
      props: {
        agendamento: ag(),
        variant: "recepcao",
        recebeuPasseHoje: true,
        onDesfazerPasseHoje: () => {},
      },
    });
    expect(getByText("Excluir passe de hoje")).toBeTruthy();
    expect(queryByText("Recebeu passe")).toBeNull();
  });

  it("nunca aparece na gerência, mesmo com os callbacks passados", () => {
    const { queryByText } = render(AgendamentoCard, {
      props: {
        agendamento: ag(),
        recebeuPasseHoje: false,
        onReceberPasse: () => {},
      },
    });
    expect(queryByText("Recebeu passe")).toBeNull();
  });

  it("clicar em 'Recebeu passe' chama onReceberPasse direto, sem confirmação", async () => {
    const onReceberPasse = vi.fn();
    const { getByText } = render(AgendamentoCard, {
      props: {
        agendamento: ag(),
        variant: "recepcao",
        recebeuPasseHoje: false,
        onReceberPasse,
      },
    });
    await fireEvent.click(getByText("Recebeu passe"));
    expect(onReceberPasse).toHaveBeenCalledOnce();
  });

  it("'Excluir passe de hoje' pede confirmação antes de chamar onDesfazerPasseHoje", async () => {
    const onDesfazerPasseHoje = vi.fn();
    const { getByText } = render(AgendamentoCard, {
      props: {
        agendamento: ag(),
        variant: "recepcao",
        recebeuPasseHoje: true,
        onDesfazerPasseHoje,
      },
    });
    await fireEvent.click(getByText("Excluir passe de hoje"));
    expect(onDesfazerPasseHoje).not.toHaveBeenCalled();
    await fireEvent.click(getByText("Confirmar exclusão"));
    expect(onDesfazerPasseHoje).toHaveBeenCalledOnce();
  });
});
