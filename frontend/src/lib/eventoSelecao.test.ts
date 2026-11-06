import { describe, it, expect } from "vitest";
import {
  MSG_EVENTO_NAO_ENCONTRADO,
  distanciaDias,
  eventoMaisProximo,
  eventosOferecidos,
  opcoesSeletor,
  resolverSelecao,
  somarDiasISO,
  textoAvisoNaoPadrao,
  textoAvisoReservas,
} from "$lib/eventoSelecao";
import type { Evento } from "$lib/types";

const HOJE = "2026-10-13";

function ev(id: string, date: string): Evento {
  return { id, date } as Evento;
}
const dias = (n: number) => somarDiasISO(HOJE, n);

describe("somarDiasISO / distanciaDias", () => {
  it("vira o mês e o ano", () => {
    expect(somarDiasISO("2026-01-31", 1)).toBe("2026-02-01");
    expect(somarDiasISO("2026-12-31", 1)).toBe("2027-01-01");
    expect(somarDiasISO("2027-01-01", -1)).toBe("2026-12-31");
  });
  it("distância é absoluta e atravessa mês e ano", () => {
    expect(distanciaDias("2026-12-30", "2027-01-02")).toBe(3);
    expect(distanciaDias("2027-01-02", "2026-12-30")).toBe(3);
    expect(distanciaDias("2026-10-13", "2026-10-13")).toBe(0);
  });
});

describe("eventosOferecidos", () => {
  it("hoje − 90 entra, hoje − 91 sai", () => {
    const r = eventosOferecidos([ev("a", dias(-90)), ev("b", dias(-91))], HOJE);
    expect(r.map((e) => e.id)).toEqual(["a"]);
  });
  it("todos os futuros entram", () => {
    const r = eventosOferecidos([ev("a", dias(400)), ev("b", dias(1))], HOJE);
    expect(r).toHaveLength(2);
  });
  it("ordem crescente, desempate por id", () => {
    const r = eventosOferecidos(
      [ev("z", dias(5)), ev("b", dias(5)), ev("m", dias(-2))],
      HOJE,
    );
    expect(r.map((e) => e.id)).toEqual(["m", "b", "z"]);
  });
});

describe("eventoMaisProximo", () => {
  it("evento hoje vence", () => {
    const r = eventoMaisProximo([ev("a", dias(1)), ev("h", HOJE)], HOJE);
    expect(r?.id).toBe("h");
  });
  it("empate de distância: vence o futuro", () => {
    const r = eventoMaisProximo([ev("p", dias(-8)), ev("f", dias(8))], HOJE);
    expect(r?.id).toBe("f");
    const r2 = eventoMaisProximo([ev("f", dias(8)), ev("p", dias(-8))], HOJE);
    expect(r2?.id).toBe("f");
  });
  it("passado −3 × futuro +12 → passado", () => {
    const r = eventoMaisProximo([ev("p", dias(-3)), ev("f", dias(12))], HOJE);
    expect(r?.id).toBe("p");
  });
  it("futuro +200 × passado −100 → futuro (o recuo não age)", () => {
    const r = eventoMaisProximo(
      [ev("f", dias(200)), ev("v", dias(-100))],
      HOJE,
    );
    expect(r?.id).toBe("f");
  });
  it("só eventos com mais de 90 dias → o mais próximo deles, futuro no empate", () => {
    const r = eventoMaisProximo(
      [ev("a", dias(-200)), ev("b", dias(-120)), ev("c", dias(-150))],
      HOJE,
    );
    expect(r?.id).toBe("b");
  });
  it("lista vazia → null", () => {
    expect(eventoMaisProximo([], HOJE)).toBeNull();
  });
  it("empate total de data: desempate por id", () => {
    const r = eventoMaisProximo([ev("b", dias(4)), ev("a", dias(4))], HOJE);
    expect(r?.id).toBe("a");
  });
});

describe("resolverSelecao", () => {
  const lista = [ev("p", dias(-3)), ev("f", dias(12)), ev("v", dias(-120))];
  it("null e vazio caem no padrão", () => {
    for (const id of [null, ""]) {
      const r = resolverSelecao(lista, HOJE, id);
      expect(r).toMatchObject({ estado: "ok" });
      if (r.estado === "ok") expect(r.evento.id).toBe("p");
    }
  });
  it("id existente fora da janela abre", () => {
    const r = resolverSelecao(lista, HOJE, "v");
    expect(r.estado).toBe("ok");
    if (r.estado === "ok") {
      expect(r.evento.id).toBe("v");
      expect(r.padrao.id).toBe("p");
    }
  });
  it("id inexistente → nao-encontrado com padrão", () => {
    const r = resolverSelecao(lista, HOJE, "nao-existe");
    expect(r.estado).toBe("nao-encontrado");
    if (r.estado === "nao-encontrado") expect(r.padrao.id).toBe("p");
  });
  it("lista vazia → sem-eventos", () => {
    expect(resolverSelecao([], HOJE, null).estado).toBe("sem-eventos");
    expect(resolverSelecao([], HOJE, "x").estado).toBe("sem-eventos");
  });
});

describe("opcoesSeletor", () => {
  const lista = [ev("f", dias(12)), ev("p", dias(-3)), ev("v", dias(-120))];
  it("sem selecionado: só oferecidos", () => {
    expect(opcoesSeletor(lista, HOJE, null).map((e) => e.id)).toEqual([
      "p",
      "f",
    ]);
  });
  it("inclui o selecionado fora da janela, em ordem cronológica", () => {
    expect(opcoesSeletor(lista, HOJE, "v").map((e) => e.id)).toEqual([
      "v",
      "p",
      "f",
    ]);
  });
  it("inclui o padrão do recuo", () => {
    const so = [ev("v", dias(-120)), ev("w", dias(-200))];
    expect(opcoesSeletor(so, HOJE, null).map((e) => e.id)).toEqual(["v"]);
  });
  it("sem duplicatas", () => {
    expect(opcoesSeletor(lista, HOJE, "p")).toHaveLength(2);
  });
  it("id inexistente não entra", () => {
    expect(opcoesSeletor(lista, HOJE, "nao-existe")).toHaveLength(2);
  });
});

describe("textoAvisoNaoPadrao", () => {
  const p = ev("p", "2026-10-10");
  const f = ev("f", "2026-10-25");
  it("null sem seleção ou quando é o padrão", () => {
    expect(textoAvisoNaoPadrao(null, p)).toBeNull();
    expect(textoAvisoNaoPadrao(p, p)).toBeNull();
  });
  it("texto exato com as duas datas", () => {
    expect(textoAvisoNaoPadrao(f, p)).toBe(
      "Você está no evento de 25/10/2026, não no evento mais próximo de hoje (10/10/2026).",
    );
  });
  it("variante sem padrão", () => {
    expect(textoAvisoNaoPadrao(f, null)).toBe(
      "Você está no evento de 25/10/2026.",
    );
  });
});

describe("textoAvisoReservas", () => {
  const p = ev("p", "2026-10-10");
  const f = ev("f", "2026-10-25");
  const g = ev("g", "2026-11-08");
  const concat = (r: ReturnType<typeof textoAvisoReservas>): string =>
    (r?.frases ?? [])
      .map((x) => x.texto + (x.link ? x.link.rotulo + "." : ""))
      .join(" ");
  const semDataRepetida = (txt: string) => {
    const datas = txt.match(/\d{2}\/\d{2}\/\d{4}/g) ?? [];
    expect(new Set(datas).size).toBe(datas.length);
  };

  it("caso A: ativo = padrão, selecionado ≠ padrão → data do padrão uma vez", () => {
    const r = textoAvisoReservas({
      selecionado: f,
      padrao: p,
      eventoAtivo: p,
      muitoFuturo: false,
    });
    const txt = concat(r);
    expect(txt).toBe(
      "Você está no evento de 25/10/2026, não no evento mais próximo de hoje. Há reservas abertas para 10/10/2026.",
    );
    expect(r?.frases[1].link?.eventoId).toBe("p");
    semDataRepetida(txt);
  });
  it("caso B: ativo ≠ padrão → duas frases com datas distintas", () => {
    const r = textoAvisoReservas({
      selecionado: f,
      padrao: p,
      eventoAtivo: g,
      muitoFuturo: false,
    });
    const txt = concat(r);
    expect(r?.frases).toHaveLength(2);
    expect(txt).toContain("10/10/2026");
    expect(txt).toContain("25/10/2026");
    expect(txt).toContain("08/11/2026");
    semDataRepetida(txt);
  });
  it("caso C: muito longe + não padrão", () => {
    const r = textoAvisoReservas({
      selecionado: f,
      padrao: p,
      eventoAtivo: null,
      muitoFuturo: true,
    });
    const txt = concat(r);
    expect(r?.frases).toHaveLength(2);
    expect(txt).toContain("muito longe");
    expect(txt).toContain("25/10/2026");
    semDataRepetida(txt);
  });
  it("só o banner: selecionado = padrão", () => {
    const r = textoAvisoReservas({
      selecionado: p,
      padrao: p,
      eventoAtivo: g,
      muitoFuturo: false,
    });
    expect(r?.frases).toHaveLength(1);
    expect(concat(r)).toBe("Há reservas abertas para 08/11/2026.");
  });
  it("só muito longe: selecionado = padrão", () => {
    const r = textoAvisoReservas({
      selecionado: p,
      padrao: p,
      eventoAtivo: null,
      muitoFuturo: true,
    });
    expect(r?.frases).toHaveLength(1);
    expect(concat(r)).toContain("muito longe");
  });
  it("só não padrão", () => {
    const r = textoAvisoReservas({
      selecionado: f,
      padrao: p,
      eventoAtivo: null,
      muitoFuturo: false,
    });
    expect(r?.frases).toHaveLength(1);
    expect(concat(r)).toBe(textoAvisoNaoPadrao(f, p));
    semDataRepetida(concat(r));
  });
  it("nenhum → null", () => {
    expect(
      textoAvisoReservas({
        selecionado: p,
        padrao: p,
        eventoAtivo: null,
        muitoFuturo: false,
      }),
    ).toBeNull();
  });
});

describe("constantes", () => {
  it("mensagem de evento não encontrado", () => {
    expect(MSG_EVENTO_NAO_ENCONTRADO).toContain("Evento não encontrado");
  });
});
