import { describe, it, expect, vi, beforeEach } from "vitest";

vi.mock("firebase/firestore", () => ({
  collection: vi.fn(),
  getDocs: vi.fn(),
  onSnapshot: vi.fn().mockReturnValue(() => {}),
  getFirestore: vi.fn(),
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

import { onSnapshot } from "firebase/firestore";
import { subscribeReservas } from "$lib/realtime/reservas";

// ─── Helpers ──────────────────────────────────────────────────────────────────

function fireSnapshot(
  docs: Array<{ id: string; data: Record<string, unknown> }>,
) {
  return { docs: docs.map((d) => ({ id: d.id, data: () => d.data })) };
}

// pessoaId: vínculo com o catálogo de Pessoas (catalogo-pessoas-almoco) —
// presente no doc → mapeado; ausente (retrocompat, reserva pré-feature) → "".
describe("subscribeReservas — pessoaId", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(onSnapshot).mockReturnValue(() => {});
  });

  it("mapeia pessoaId presente no doc", () => {
    let capturedCallback: ((snap: unknown) => void) | undefined;
    vi.mocked(onSnapshot).mockImplementation((_ref, cb) => {
      capturedCallback = cb as (snap: unknown) => void;
      return () => {};
    });

    const onData = vi.fn();
    subscribeReservas("evt-1", onData, vi.fn());

    capturedCallback!(
      fireSnapshot([{ id: "rsv-1", data: { pessoaId: "pessoa-abc" } }]),
    );

    const [reservas] = onData.mock.calls[0];
    expect(reservas[0].pessoaId).toBe("pessoa-abc");
  });

  it("mapeia pessoaId ausente como string vazia (retrocompat)", () => {
    let capturedCallback: ((snap: unknown) => void) | undefined;
    vi.mocked(onSnapshot).mockImplementation((_ref, cb) => {
      capturedCallback = cb as (snap: unknown) => void;
      return () => {};
    });

    const onData = vi.fn();
    subscribeReservas("evt-1", onData, vi.fn());

    capturedCallback!(fireSnapshot([{ id: "rsv-2", data: {} }]));

    const [reservas] = onData.mock.calls[0];
    expect(reservas[0].pessoaId).toBe("");
  });
});

// anonimo (lancamento-almoco D1): true só com `anonimo === true`; ausente = false.
describe("subscribeReservas — anonimo", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("lê anonimo: true e trata ausente como false", () => {
    let capturedCallback: ((snap: unknown) => void) | undefined;
    vi.mocked(onSnapshot).mockImplementation((_ref, cb) => {
      capturedCallback = cb as (snap: unknown) => void;
      return () => {};
    });
    const onData = vi.fn();
    subscribeReservas("evt-1", onData, vi.fn());
    capturedCallback!(
      fireSnapshot([
        { id: "a", data: { anonimo: true, pessoaId: "" } },
        { id: "b", data: { pessoaId: "" } },
        { id: "c", data: { anonimo: "true" } },
      ]),
    );
    const [reservas] = onData.mock.calls[0];
    expect(reservas.map((r: { anonimo: boolean }) => r.anonimo)).toEqual([
      true,
      false,
      false,
    ]);
  });
});
