import { describe, it, expect, vi, beforeEach } from "vitest";

vi.mock("firebase/firestore", () => ({
  collection: vi.fn(() => "col-ref"),
  onSnapshot: vi.fn().mockReturnValue(() => {}),
  Timestamp: class FakeTimestamp {
    constructor(
      public seconds: number,
      public nanoseconds: number,
    ) {}
    toDate() {
      return new Date(this.seconds * 1000);
    }
  },
}));
vi.mock("$lib/firebase", () => ({ db: {} }));

import { collection, onSnapshot, Timestamp } from "firebase/firestore";
import { subscribeCompras } from "$lib/realtime/compras";

describe("subscribeCompras", () => {
  beforeEach(() => vi.clearAllMocks());

  it("assina eventos/{id}/compras, normaliza e ordena por createdAt", () => {
    let ok: ((snap: unknown) => void) | undefined;
    vi.mocked(onSnapshot).mockImplementation(((_r: unknown, cb: unknown) => {
      ok = cb as (snap: unknown) => void;
      return () => {};
    }) as never);
    const onData = vi.fn();
    subscribeCompras("ev-1", onData, vi.fn());
    expect(collection).toHaveBeenCalledWith({}, "eventos", "ev-1", "compras");
    const ts = (s: number) => new Timestamp(s, 0);
    ok!({
      docs: [
        {
          id: "c2",
          data: () => ({ descricao: "Ovos", valor: 800, createdAt: ts(2000) }),
        },
        {
          id: "c1",
          data: () => ({
            descricao: "Farinha",
            valor: 1200,
            createdAt: ts(1000),
            createdBy: "p1",
          }),
        },
      ],
    });
    const [compras] = onData.mock.calls[0];
    expect(compras.map((c: { id: string }) => c.id)).toEqual(["c1", "c2"]);
    expect(compras[0]).toMatchObject({
      descricao: "Farinha",
      valor: 1200,
      createdBy: "p1",
    });
    expect(typeof compras[0].createdAt).toBe("string");
  });

  it("repassa o erro do listener sem engolir", () => {
    let fail: ((e: Error) => void) | undefined;
    vi.mocked(onSnapshot).mockImplementation(((
      _r: unknown,
      _ok: unknown,
      err: unknown,
    ) => {
      fail = err as (e: Error) => void;
      return () => {};
    }) as never);
    const onError = vi.fn();
    subscribeCompras("ev-1", vi.fn(), onError);
    const e = new Error("permission-denied");
    fail!(e);
    expect(onError).toHaveBeenCalledWith(e);
  });
});
