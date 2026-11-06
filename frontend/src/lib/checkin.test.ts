import { describe, it, expect } from "vitest";
import {
  ordenarCheckinItems,
  progressoLabel,
  acoesDoItem,
  jaRecebeuHoje,
} from "$lib/checkin";
import type {
  CheckinItem,
  CheckinItemAgendamento,
  CheckinItemPrescricao,
  CheckinItemPasseAvulso,
  Agendamento,
  Prescricao,
  Passe,
} from "$lib/types";

// ─── Fixtures ───────────────────────────────────────────────────────────────

function ag(overrides: Partial<Agendamento> = {}): Agendamento {
  return {
    id: "ag-1",
    name: "Maria Silva",
    contact: "",
    date: "2026-08-19",
    slot: "18:10",
    status: "agendado",
    notes: "",
    pessoaId: "p-1",
    createdAt: "2026-08-19T10:00:00Z",
    createdBy: "uid-1",
    updatedAt: "2026-08-19T10:00:00Z",
    isEmergency: false,
    plannedVolunteerPessoaId: "",
    actualVolunteerPessoaId: "",
    plannedVolunteerName: "",
    actualVolunteerName: "",
    locked: false,
    ...overrides,
  };
}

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

function itemAgendamento(
  overrides: Partial<CheckinItemAgendamento> = {},
): CheckinItemAgendamento {
  return {
    tipo: "agendamento",
    pessoaId: "p-1",
    name: "Maria Silva",
    contact: "",
    recebeuPasseHoje: false,
    passeHojeId: "",
    agendamento: ag(),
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

// ─── ordenarCheckinItems ────────────────────────────────────────────────────

describe("ordenarCheckinItems", () => {
  it("agendamentos vêm antes de prescrições e avulsos", () => {
    const itens: CheckinItem[] = [
      itemPrescricao({ name: "Ana" }),
      itemAgendamento({ name: "Zeca", agendamento: ag({ slot: "19:30" }) }),
    ];
    const ordenado = ordenarCheckinItems(itens);
    expect(ordenado[0].tipo).toBe("agendamento");
    expect(ordenado[1].tipo).toBe("prescricao");
  });

  it("agendamentos ordenam por slot (vazio/walk-in ao fim)", () => {
    const itens: CheckinItem[] = [
      itemAgendamento({ name: "C", agendamento: ag({ slot: "" }) }),
      itemAgendamento({ name: "A", agendamento: ag({ slot: "19:00" }) }),
      itemAgendamento({ name: "B", agendamento: ag({ slot: "18:10" }) }),
    ];
    const ordenado = ordenarCheckinItems(itens).map(
      (i) => (i as CheckinItemAgendamento).agendamento.slot,
    );
    expect(ordenado).toEqual(["18:10", "19:00", ""]);
  });

  it("agendamentos no mesmo slot desempatam por createdAt", () => {
    const itens: CheckinItem[] = [
      itemAgendamento({
        name: "Mais novo",
        agendamento: ag({ slot: "18:10", createdAt: "2026-08-19T12:00:00Z" }),
      }),
      itemAgendamento({
        name: "Mais antigo",
        agendamento: ag({ slot: "18:10", createdAt: "2026-08-19T09:00:00Z" }),
      }),
    ];
    const ordenado = ordenarCheckinItems(itens);
    expect(ordenado[0].name).toBe("Mais antigo");
    expect(ordenado[1].name).toBe("Mais novo");
  });

  it("prescrições e avulsos ordenam juntos por nome", () => {
    const itens: CheckinItem[] = [
      itemPasseAvulso({ name: "Zeca" }),
      itemPrescricao({ name: "Ana" }),
      itemPasseAvulso({ name: "Bruno" }),
    ];
    const ordenado = ordenarCheckinItems(itens).map((i) => i.name);
    expect(ordenado).toEqual(["Ana", "Bruno", "Zeca"]);
  });
});

// ─── progressoLabel ─────────────────────────────────────────────────────────

describe("progressoLabel", () => {
  it("formata N de M passes (plural)", () => {
    expect(
      progressoLabel(presc({ passesRecebidos: 1, totalPrescrito: 2 })),
    ).toBe("1 de 2 passes");
  });

  it("usa singular quando o total prescrito é 1", () => {
    expect(
      progressoLabel(presc({ passesRecebidos: 0, totalPrescrito: 1 })),
    ).toBe("0 de 1 passe");
  });

  it("série concluída mostra recebidos igual ao total", () => {
    expect(
      progressoLabel(
        presc({ passesRecebidos: 3, totalPrescrito: 3, status: "concluida" }),
      ),
    ).toBe("3 de 3 passes");
  });
});

// ─── acoesDoItem ────────────────────────────────────────────────────────────

describe("acoesDoItem — tipo agendamento", () => {
  it("sem passe hoje: oferece receber, não oferece desfazer", () => {
    const acoes = acoesDoItem(itemAgendamento({ recebeuPasseHoje: false }));
    expect(acoes.podeReceberPasse).toBe(true);
    expect(acoes.podeDesfazerPasseHoje).toBe(false);
    expect(acoes.podeCancelarPrescricao).toBe(false);
  });

  it("com passe hoje: oferece desfazer, não oferece receber de novo", () => {
    const acoes = acoesDoItem(itemAgendamento({ recebeuPasseHoje: true }));
    expect(acoes.podeReceberPasse).toBe(false);
    expect(acoes.podeDesfazerPasseHoje).toBe(true);
  });

  it("nunca oferece cancelar prescrição", () => {
    expect(acoesDoItem(itemAgendamento()).podeCancelarPrescricao).toBe(false);
  });
});

describe("acoesDoItem — tipo prescricao", () => {
  it("ativa sem passe hoje: pode receber e pode cancelar", () => {
    const acoes = acoesDoItem(
      itemPrescricao({
        recebeuPasseHoje: false,
        prescricao: presc({ status: "ativo" }),
      }),
    );
    expect(acoes.podeReceberPasse).toBe(true);
    expect(acoes.podeCancelarPrescricao).toBe(true);
  });

  // F1 (Fase 5, achado residual): gate simétrico ao de agendamento — uma
  // vez recebido um passe hoje, "Recebeu passe" some da entrada de
  // prescrição também, mesmo com a série ainda ativa (totalPrescrito > 1).
  // Analyst.md vence sobre a leitura anterior de Architect.md. Para receber
  // mais de um passe no mesmo dia, o caminho passou a ser excluir e
  // registrar de novo, ou o fluxo avulso — não mais a lista de check-in.
  it("ativa com passe hoje: pode desfazer, mas NÃO pode receber de novo (gate simétrico ao agendamento)", () => {
    const acoes = acoesDoItem(
      itemPrescricao({
        recebeuPasseHoje: true,
        prescricao: presc({ status: "ativo" }),
      }),
    );
    expect(acoes.podeReceberPasse).toBe(false);
    expect(acoes.podeDesfazerPasseHoje).toBe(true);
  });

  // R1-B2: a entrada "concluída hoje" não oferece cancelar nem receber de
  // novo — PSS-018 só aceita cancelar uma prescrição status=ativo, e uma
  // série concluída já atingiu totalPrescrito (PSS-009/012).
  it("concluída hoje: NÃO pode cancelar nem receber de novo", () => {
    const acoes = acoesDoItem(
      itemPrescricao({
        recebeuPasseHoje: true,
        prescricao: presc({ status: "concluida" }),
      }),
    );
    expect(acoes.podeReceberPasse).toBe(false);
    expect(acoes.podeCancelarPrescricao).toBe(false);
  });
});

describe("acoesDoItem — tipo passeAvulso", () => {
  it("nunca oferece receber passe (o item já É o passe de hoje)", () => {
    expect(acoesDoItem(itemPasseAvulso()).podeReceberPasse).toBe(false);
  });

  it("sempre oferece desfazer", () => {
    expect(acoesDoItem(itemPasseAvulso()).podeDesfazerPasseHoje).toBe(true);
  });

  it("nunca oferece cancelar prescrição (não há série)", () => {
    expect(acoesDoItem(itemPasseAvulso()).podeCancelarPrescricao).toBe(false);
  });
});

// ─── jaRecebeuHoje ──────────────────────────────────────────────────────────

describe("jaRecebeuHoje", () => {
  it("espelha item.recebeuPasseHoje", () => {
    expect(jaRecebeuHoje(itemAgendamento({ recebeuPasseHoje: true }))).toBe(
      true,
    );
    expect(jaRecebeuHoje(itemAgendamento({ recebeuPasseHoje: false }))).toBe(
      false,
    );
  });
});
