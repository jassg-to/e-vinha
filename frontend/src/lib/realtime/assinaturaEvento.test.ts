import { describe, it, expect, vi } from "vitest";
import { criarAssinaturaPorEvento } from "./assinaturaEvento";

describe("criarAssinaturaPorEvento", () => {
  it("encerra os listeners antigos antes de iniciar os novos", () => {
    const ordem: string[] = [];
    const a = criarAssinaturaPorEvento();
    a.trocar(() => [
      () => ordem.push("unsub-A1"),
      () => ordem.push("unsub-A2"),
    ]);
    a.trocar(() => {
      ordem.push("iniciar-B");
      return [() => ordem.push("unsub-B")];
    });
    expect(ordem).toEqual(["unsub-A1", "unsub-A2", "iniciar-B"]);
  });

  it("vivo antigo vira false após trocar; o atual fica true", () => {
    const a = criarAssinaturaPorEvento();
    const vivoA = a.trocar(() => []);
    expect(vivoA()).toBe(true);
    const vivoB = a.trocar(() => []);
    expect(vivoA()).toBe(false);
    expect(vivoB()).toBe(true);
  });

  it("vivo passado a iniciar é o mesmo devolvido", () => {
    const a = criarAssinaturaPorEvento();
    let recebido: (() => boolean) | null = null;
    const devolvido = a.trocar((v) => {
      recebido = v;
      return [];
    });
    expect(recebido).toBe(devolvido);
  });

  it("encerrar chama os unsubscribes e invalida o vivo", () => {
    const unsub = vi.fn();
    const a = criarAssinaturaPorEvento();
    const vivo = a.trocar(() => [unsub]);
    a.encerrar();
    expect(unsub).toHaveBeenCalledTimes(1);
    expect(vivo()).toBe(false);
  });

  it("encerrar sem troca prévia não lança", () => {
    expect(() => criarAssinaturaPorEvento().encerrar()).not.toThrow();
  });

  it("duas trocas deixam só os unsubscribes da última", () => {
    const u1 = vi.fn();
    const u2 = vi.fn();
    const a = criarAssinaturaPorEvento();
    a.trocar(() => [u1]);
    a.trocar(() => [u2]);
    expect(u1).toHaveBeenCalledTimes(1);
    expect(u2).not.toHaveBeenCalled();
    a.encerrar();
    expect(u1).toHaveBeenCalledTimes(1);
    expect(u2).toHaveBeenCalledTimes(1);
  });
});
