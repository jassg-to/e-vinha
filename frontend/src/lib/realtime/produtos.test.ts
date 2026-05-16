import { describe, it, expect, vi, beforeEach } from "vitest";

vi.mock("firebase/firestore", () => ({
  collection: vi.fn(),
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

import { onSnapshot, collection, Timestamp } from "firebase/firestore";
import { subscribeProdutos } from "$lib/realtime/produtos";

// ─── Helpers ──────────────────────────────────────────────────────────────────

function fakeTimestamp(isoString: string) {
  const ms = new Date(isoString).getTime();
  return new (Timestamp as unknown as new (
    s: number,
    ns: number,
  ) => { toDate(): Date })(ms / 1000, 0);
}

function fireSnapshot(
  docs: Array<{ id: string; data: Record<string, unknown> }>,
) {
  return { docs: docs.map((d) => ({ id: d.id, data: () => d.data })) };
}

// ─── Testes ───────────────────────────────────────────────────────────────────

describe("subscribeProdutos", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(onSnapshot).mockReturnValue(() => {});
  });

  it("injeta doc.id no campo id do produto", () => {
    let capturedCallback: ((snap: unknown) => void) | undefined;
    vi.mocked(onSnapshot).mockImplementation((_ref, cb) => {
      capturedCallback = cb as (snap: unknown) => void;
      return () => {};
    });

    const onData = vi.fn();
    subscribeProdutos("evt-1", onData, vi.fn());

    capturedCallback!(
      fireSnapshot([
        {
          id: "prod-abc",
          data: {
            name: "Suco",
            category: "bebida",
            price: 350,
            remaining: 10,
            createdAt: fakeTimestamp("2024-01-01T12:00:00Z"),
            createdBy: "uid-x",
            updatedAt: fakeTimestamp("2024-01-02T08:00:00Z"),
          },
        },
      ]),
    );

    expect(onData).toHaveBeenCalledOnce();
    const [produtos] = onData.mock.calls[0];
    expect(produtos[0].id).toBe("prod-abc");
  });

  it("normaliza price e remaining via Number", () => {
    let capturedCallback: ((snap: unknown) => void) | undefined;
    vi.mocked(onSnapshot).mockImplementation((_ref, cb) => {
      capturedCallback = cb as (snap: unknown) => void;
      return () => {};
    });

    const onData = vi.fn();
    subscribeProdutos("evt-1", onData, vi.fn());

    capturedCallback!(
      fireSnapshot([
        {
          id: "prod-1",
          data: {
            name: "Café",
            category: "bebida",
            price: 200,
            remaining: -1,
            createdAt: fakeTimestamp("2024-01-01T00:00:00Z"),
            createdBy: "uid-y",
            updatedAt: fakeTimestamp("2024-01-01T00:00:00Z"),
          },
        },
      ]),
    );

    const [produtos] = onData.mock.calls[0];
    expect(typeof produtos[0].price).toBe("number");
    expect(produtos[0].price).toBe(200);
    expect(typeof produtos[0].remaining).toBe("number");
    expect(produtos[0].remaining).toBe(-1);
  });

  it("preserva category", () => {
    let capturedCallback: ((snap: unknown) => void) | undefined;
    vi.mocked(onSnapshot).mockImplementation((_ref, cb) => {
      capturedCallback = cb as (snap: unknown) => void;
      return () => {};
    });

    const onData = vi.fn();
    subscribeProdutos("evt-1", onData, vi.fn());

    capturedCallback!(
      fireSnapshot([
        {
          id: "prod-2",
          data: {
            name: "Torta",
            category: "sobremesa",
            price: 500,
            remaining: 5,
            createdAt: fakeTimestamp("2024-02-01T00:00:00Z"),
            createdBy: "uid-z",
            updatedAt: fakeTimestamp("2024-02-01T00:00:00Z"),
          },
        },
      ]),
    );

    const [produtos] = onData.mock.calls[0];
    expect(produtos[0].category).toBe("sobremesa");
  });

  it("normaliza createdAt e updatedAt Timestamp → ISO string", () => {
    let capturedCallback: ((snap: unknown) => void) | undefined;
    vi.mocked(onSnapshot).mockImplementation((_ref, cb) => {
      capturedCallback = cb as (snap: unknown) => void;
      return () => {};
    });

    const onData = vi.fn();
    subscribeProdutos("evt-1", onData, vi.fn());

    const ts = fakeTimestamp("2024-03-15T10:30:00Z");
    capturedCallback!(
      fireSnapshot([
        {
          id: "prod-3",
          data: {
            name: "Água",
            category: "bebida",
            price: 100,
            remaining: 20,
            createdAt: ts,
            createdBy: "uid-a",
            updatedAt: ts,
          },
        },
      ]),
    );

    const [produtos] = onData.mock.calls[0];
    expect(produtos[0].createdAt).toMatch(/^\d{4}-\d{2}-\d{2}T/);
    expect(produtos[0].updatedAt).toMatch(/^\d{4}-\d{2}-\d{2}T/);
  });

  it("usa defaults seguros quando campos estão ausentes", () => {
    let capturedCallback: ((snap: unknown) => void) | undefined;
    vi.mocked(onSnapshot).mockImplementation((_ref, cb) => {
      capturedCallback = cb as (snap: unknown) => void;
      return () => {};
    });

    const onData = vi.fn();
    subscribeProdutos("evt-1", onData, vi.fn());

    capturedCallback!(fireSnapshot([{ id: "prod-4", data: {} }]));

    const [produtos] = onData.mock.calls[0];
    expect(produtos[0].id).toBe("prod-4");
    expect(produtos[0].name).toBe("");
    expect(produtos[0].price).toBe(0);
    expect(produtos[0].remaining).toBe(0);
    expect(produtos[0].createdAt).toBe("");
    expect(produtos[0].updatedAt).toBe("");
  });

  it("chama onError sem signOut quando o listener falha", () => {
    let capturedErrorCb: ((err: Error) => void) | undefined;
    vi.mocked(onSnapshot).mockImplementation((_ref, _cb, errCb) => {
      capturedErrorCb = errCb as unknown as (err: Error) => void;
      return () => {};
    });

    const onData = vi.fn();
    const onError = vi.fn();
    subscribeProdutos("evt-1", onData, onError);

    const err = new Error("permission-denied");
    capturedErrorCb!(err);

    expect(onError).toHaveBeenCalledWith(err);
    expect(onData).not.toHaveBeenCalled();
  });

  it("usa collection com o path correto (eventos/{id}/produtos)", () => {
    subscribeProdutos("evt-xyz", vi.fn(), vi.fn());
    expect(vi.mocked(collection)).toHaveBeenCalledWith(
      {},
      "eventos",
      "evt-xyz",
      "produtos",
    );
  });

  it("retorna função de unsubscribe", () => {
    const unsub = vi.fn();
    vi.mocked(onSnapshot).mockReturnValue(unsub);

    const result = subscribeProdutos("evt-1", vi.fn(), vi.fn());
    expect(typeof result).toBe("function");
  });
});
