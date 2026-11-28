import { describe, it, expect } from "vitest";
import { filtrarReservas } from "./reservasBusca";

type R = { name: string; contact: string };
const maria: R = { name: "Maria Souza", contact: "(416) 555-0142" };
const omar: R = { name: "Omar Lima", contact: "647 222 3333" };
const joao: R = { name: "Joao Neto", contact: "" };
const todas = [maria, omar, joao];
const nomes = (rs: R[]) => rs.map((r) => r.name);

describe("filtrarReservas", () => {
  it('"mar" casa Maria e Omar (trecho em qualquer posição)', () => {
    expect(nomes(filtrarReservas(todas, "mar"))).toEqual([
      "Maria Souza",
      "Omar Lima",
    ]);
  });

  it("ignora acentos e caixa", () => {
    expect(nomes(filtrarReservas(todas, "joão"))).toEqual(["Joao Neto"]);
    expect(nomes(filtrarReservas(todas, "MARIA"))).toEqual(["Maria Souza"]);
    const acentuada = [{ name: "João Neto", contact: "" }];
    expect(filtrarReservas(acentuada, "joao")).toHaveLength(1);
  });

  it("casa dígitos do contato ignorando a pontuação", () => {
    expect(nomes(filtrarReservas(todas, "5550142"))).toEqual(["Maria Souza"]);
    expect(nomes(filtrarReservas(todas, "555-0142"))).toEqual(["Maria Souza"]);
    expect(nomes(filtrarReservas(todas, "416 555"))).toEqual(["Maria Souza"]);
  });

  it("vários termos exigem todos, em qualquer ordem", () => {
    expect(nomes(filtrarReservas(todas, "maria 416"))).toEqual(["Maria Souza"]);
    expect(nomes(filtrarReservas(todas, "416 maria"))).toEqual(["Maria Souza"]);
    expect(filtrarReservas(todas, "maria 647")).toEqual([]);
  });

  it("termo vazio ou só espaços devolve tudo", () => {
    expect(filtrarReservas(todas, "   ")).toEqual(todas);
    expect(filtrarReservas(todas, "")).toEqual(todas);
  });

  it("contato vazio só considera o nome", () => {
    expect(nomes(filtrarReservas(todas, "neto"))).toEqual(["Joao Neto"]);
    expect(filtrarReservas([joao], "555")).toEqual([]);
  });

  it('"a1" não casa por dígito (termo com letra)', () => {
    expect(filtrarReservas(todas, "a1")).toEqual([]);
  });

  it("preserva a ordem da entrada e não muta o array", () => {
    const entrada = [omar, maria, joao];
    const copia = [...entrada];
    const saida = filtrarReservas(entrada, "mar");
    expect(nomes(saida)).toEqual(["Omar Lima", "Maria Souza"]);
    expect(entrada).toEqual(copia);
    expect(saida).not.toBe(entrada);
  });

  it("nenhum resultado → []", () => {
    expect(filtrarReservas(todas, "xyz")).toEqual([]);
  });
});
