import { describe, it, expect, vi } from "vitest";
import { render, fireEvent } from "@testing-library/svelte";
import CheckinPasseCard from "./CheckinPasseCard.svelte";
import type {
  CheckinItemPrescricao,
  CheckinItemPasseAvulso,
  Prescricao,
  Passe,
} from "$lib/types";

function presc(overrides: Partial<Prescricao> = {}): Prescricao {
  return {
    id: "presc-1",
    appointmentId: "ag-1",
    pessoaId: "p-1",
    name: "João Souza",
    contact: "",
    totalPrescrito: 2,
    passesRecebidos: 1,
    ultimoPasseEm: "2026-08-01",
    status: "ativo",
    mergedInto: "",
    mergedAt: null,
    createdAt: "2026-08-01T10:00:00Z",
    createdBy: "uid-1",
    prescritoPorNome: "Ana Atendente",
    updatedAt: "2026-08-01T10:00:00Z",
    ...overrides,
  };
}

function passe(overrides: Partial<Passe> = {}): Passe {
  return {
    id: "passe-1",
    pessoaId: "p-2",
    name: "Carla Souza",
    contact: "",
    sessionDate: "2026-08-19",
    prescricaoId: "",
    appointmentId: "",
    createdAt: "2026-08-19T10:00:00Z",
    createdBy: "uid-1",
    updatedAt: "2026-08-19T10:00:00Z",
    ...overrides,
  };
}

function itemPrescricao(
  overrides: Partial<CheckinItemPrescricao> = {},
): CheckinItemPrescricao {
  return {
    tipo: "prescricao",
    pessoaId: "p-1",
    name: "João Souza",
    contact: "",
    recebeuPasseHoje: false,
    passeHojeId: "",
    prescricao: presc(),
    ...overrides,
  };
}

function itemPasseAvulso(
  overrides: Partial<CheckinItemPasseAvulso> = {},
): CheckinItemPasseAvulso {
  return {
    tipo: "passeAvulso",
    pessoaId: "p-2",
    name: "Carla Souza",
    contact: "",
    recebeuPasseHoje: true,
    passeHojeId: "passe-1",
    passe: passe(),
    ...overrides,
  };
}

describe("CheckinPasseCard — progresso", () => {
  it("mostra 'N de M passes' para uma entrada de prescrição", () => {
    const { getByText } = render(CheckinPasseCard, {
      props: {
        item: itemPrescricao({
          prescricao: presc({ passesRecebidos: 1, totalPrescrito: 2 }),
        }),
      },
    });
    expect(getByText("1 de 2 passes")).toBeTruthy();
  });

  it("mostra a data da sessão para uma entrada de passe avulso", () => {
    const { getByText } = render(CheckinPasseCard, {
      props: {
        item: itemPasseAvulso({
          passe: passe({ sessionDate: "2026-08-19" }),
        }),
      },
    });
    expect(getByText("Passe de 19/08/2026")).toBeTruthy();
  });
});

describe("CheckinPasseCard — ações por tipo", () => {
  it("prescrição sem passe hoje: mostra 'Recebeu passe' e 'Cancelar prescrição'", () => {
    const { getByText, queryByText } = render(CheckinPasseCard, {
      props: {
        item: itemPrescricao({
          recebeuPasseHoje: false,
          prescricao: presc({ status: "ativo" }),
        }),
      },
    });
    expect(getByText("Recebeu passe")).toBeTruthy();
    expect(getByText("Cancelar prescrição")).toBeTruthy();
    expect(queryByText("Excluir passe de hoje")).toBeNull();
  });

  it("prescrição concluída: NÃO mostra 'Cancelar prescrição' (PSS-018 só aceita ativo)", () => {
    const { queryByText } = render(CheckinPasseCard, {
      props: {
        item: itemPrescricao({
          recebeuPasseHoje: true,
          prescricao: presc({ status: "concluida" }),
        }),
      },
    });
    expect(queryByText("Cancelar prescrição")).toBeNull();
  });

  it("passe avulso: nunca mostra 'Recebeu passe' nem 'Cancelar prescrição'", () => {
    const { queryByText, getByText } = render(CheckinPasseCard, {
      props: { item: itemPasseAvulso() },
    });
    expect(queryByText("Recebeu passe")).toBeNull();
    expect(queryByText("Cancelar prescrição")).toBeNull();
    expect(getByText("Excluir passe de hoje")).toBeTruthy();
  });
});

describe("CheckinPasseCard — estado 'já recebeu hoje' esconde a ação", () => {
  // F1 (Fase 5, achado residual): gate simétrico ao de agendamento — uma
  // série ainda ativa esconde "Recebeu passe" assim que a pessoa já
  // recebeu um passe hoje, e mostra só "Excluir passe de hoje".
  it("prescrição ativa COM passe hoje: esconde 'Recebeu passe' e mostra 'Excluir passe de hoje'", () => {
    const { getByText, queryByText } = render(CheckinPasseCard, {
      props: {
        item: itemPrescricao({
          recebeuPasseHoje: true,
          prescricao: presc({ status: "ativo" }),
        }),
      },
    });
    expect(queryByText("Recebeu passe")).toBeNull();
    expect(getByText("Excluir passe de hoje")).toBeTruthy();
  });

  // R1-B2: a série que o passe de hoje concluiu esconde "Recebeu passe"
  // (status deixou de ser "ativo") mas segue mostrando "Excluir passe de
  // hoje" — é o caminho de desfazer que devolve a série a "ativo".
  it("prescrição concluída hoje: esconde 'Recebeu passe' e mostra 'Excluir passe de hoje'", () => {
    const { getByText, queryByText } = render(CheckinPasseCard, {
      props: {
        item: itemPrescricao({
          recebeuPasseHoje: true,
          prescricao: presc({ status: "concluida" }),
        }),
      },
    });
    expect(queryByText("Recebeu passe")).toBeNull();
    expect(getByText("Excluir passe de hoje")).toBeTruthy();
  });

  it("prescrição SEM passe hoje esconde 'Excluir passe de hoje'", () => {
    const { queryByText } = render(CheckinPasseCard, {
      props: {
        item: itemPrescricao({
          recebeuPasseHoje: false,
          prescricao: presc({ status: "ativo" }),
        }),
      },
    });
    expect(queryByText("Excluir passe de hoje")).toBeNull();
  });
});

describe("CheckinPasseCard — confirmação prévia nas ações destrutivas", () => {
  it("'Excluir passe de hoje' pede confirmação antes de chamar onDesfazerPasseHoje", async () => {
    const onDesfazerPasseHoje = vi.fn();
    const { getByText, queryByText } = render(CheckinPasseCard, {
      props: { item: itemPasseAvulso(), onDesfazerPasseHoje },
    });
    await fireEvent.click(getByText("Excluir passe de hoje"));
    expect(onDesfazerPasseHoje).not.toHaveBeenCalled();
    expect(queryByText("Confirmar exclusão")).toBeTruthy();
    await fireEvent.click(getByText("Confirmar exclusão"));
    expect(onDesfazerPasseHoje).toHaveBeenCalledOnce();
  });

  it("'Cancelar prescrição' pede confirmação antes de chamar onCancelarPrescricao", async () => {
    const onCancelarPrescricao = vi.fn();
    const { getByText } = render(CheckinPasseCard, {
      props: {
        item: itemPrescricao({ prescricao: presc({ status: "ativo" }) }),
        onCancelarPrescricao,
      },
    });
    await fireEvent.click(getByText("Cancelar prescrição"));
    expect(onCancelarPrescricao).not.toHaveBeenCalled();
    await fireEvent.click(getByText("Confirmar cancelamento"));
    expect(onCancelarPrescricao).toHaveBeenCalledOnce();
  });

  it("'Recebeu passe' chama onReceberPasse direto, sem confirmação", async () => {
    const onReceberPasse = vi.fn();
    const { getByText } = render(CheckinPasseCard, {
      props: {
        item: itemPrescricao({ recebeuPasseHoje: false }),
        onReceberPasse,
      },
    });
    await fireEvent.click(getByText("Recebeu passe"));
    expect(onReceberPasse).toHaveBeenCalledOnce();
  });
});

describe("CheckinPasseCard — histórico pelo nome", () => {
  it("clicar no nome chama onAbrirHistorico", async () => {
    const onAbrirHistorico = vi.fn();
    const { getByText } = render(CheckinPasseCard, {
      props: { item: itemPrescricao(), onAbrirHistorico },
    });
    await fireEvent.click(getByText("João Souza"));
    expect(onAbrirHistorico).toHaveBeenCalledOnce();
  });
});
