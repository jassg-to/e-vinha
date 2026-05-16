import { describe, it, expect, vi, beforeEach } from "vitest";
import { get } from "svelte/store";

// vi.hoisted runs before imports — build a minimal store without external deps.
const { fakeAuthStore } = vi.hoisted(() => {
  type AuthState = { user: { uid: string } | null; loading: boolean };
  let subscribers: Array<(v: AuthState) => void> = [];
  let current: AuthState = { user: null, loading: false };

  const fakeAuthStore = {
    subscribe(fn: (v: AuthState) => void) {
      subscribers.push(fn);
      fn(current);
      return () => {
        subscribers = subscribers.filter((s) => s !== fn);
      };
    },
    set(v: AuthState) {
      current = v;
      subscribers.forEach((s) => s(v));
    },
  };

  return { fakeAuthStore };
});

vi.mock("firebase/firestore", () => ({
  doc: vi.fn().mockImplementation((_db, _col, uid) => ({ id: uid })),
  getDoc: vi.fn().mockResolvedValue({ exists: () => false }),
  onSnapshot: vi.fn().mockReturnValue(() => {}),
  getFirestore: vi.fn(),
  // Stub Timestamp so userDoc's `value instanceof Timestamp` check exists.
  // Tests pass ISO strings via `data()`, so the instanceof path is never hit.
  Timestamp: class FakeTimestamp {},
}));

vi.mock("$lib/firebase", () => ({
  db: {},
  auth: {},
}));

vi.mock("./snackbar", () => ({
  snackbarStore: {
    subscribe: vi.fn(() => () => {}),
    show: vi.fn(),
    dismiss: vi.fn(),
    clear: vi.fn(),
  },
}));

vi.mock("$lib/stores/auth", () => ({
  authStore: fakeAuthStore,
  refreshToken: vi.fn().mockResolvedValue("token"),
  signOut: vi.fn(),
}));

import {
  userDocStore,
  unsubscribeUserDoc,
  refreshUserDoc,
} from "$lib/stores/userDoc";
import { onSnapshot, getDoc } from "firebase/firestore";

describe("userDoc store", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(onSnapshot).mockReturnValue(() => {});
    fakeAuthStore.set({ user: null, loading: false });
  });

  it("starts null when auth user is null", () => {
    expect(get(userDocStore)).toBeNull();
  });

  it("initiates onSnapshot when auth.user becomes non-null", () => {
    fakeAuthStore.set({ user: { uid: "uid-1" }, loading: false });
    expect(vi.mocked(onSnapshot)).toHaveBeenCalledTimes(1);
  });

  it("calls unsubscribe when auth.user becomes null after being set", () => {
    const unsub = vi.fn();
    vi.mocked(onSnapshot).mockReturnValue(unsub);

    fakeAuthStore.set({ user: { uid: "uid-1" }, loading: false });
    fakeAuthStore.set({ user: null, loading: false });

    expect(unsub).toHaveBeenCalled();
  });

  it("unsubscribeUserDoc can be called without error before any subscription", () => {
    fakeAuthStore.set({ user: null, loading: false });
    expect(() => unsubscribeUserDoc()).not.toThrow();
  });

  it("unsubscribeUserDoc calls snackbarStore.clear to drop residual messages", async () => {
    const { snackbarStore } = await import("./snackbar");
    vi.mocked(snackbarStore.clear).mockClear();

    unsubscribeUserDoc();

    expect(snackbarStore.clear).toHaveBeenCalledTimes(1);
  });

  it("populates store when onSnapshot callback fires with an existing doc", () => {
    const data = {
      displayName: "Alice",
      email: "alice@a.com",
      photoURL: "",
      roles: { gestao: "admin" },
      createdAt: "2024-01-01T00:00:00Z",
      lastLoginAt: "2024-01-01T00:00:00Z",
    };
    vi.mocked(onSnapshot).mockImplementation((_ref, cb) => {
      // @ts-expect-error simplified snapshot
      cb({ id: "uid-1", exists: () => true, data: () => data });
      return () => {};
    });

    fakeAuthStore.set({ user: { uid: "uid-1" }, loading: false });

    expect(get(userDocStore)).toMatchObject({
      uid: "uid-1",
      displayName: "Alice",
      roles: { gestao: "admin" },
    });
  });

  it("sets store to null when onSnapshot callback fires for a non-existent doc", () => {
    vi.mocked(onSnapshot).mockImplementation((_ref, cb) => {
      // @ts-expect-error simplified snapshot
      cb({ id: "uid-2", exists: () => false });
      return () => {};
    });

    fakeAuthStore.set({ user: { uid: "uid-2" }, loading: false });

    expect(get(userDocStore)).toBeNull();
  });

  it("signs out when the onSnapshot listener errors (sessão inválida)", async () => {
    const { signOut } = await import("$lib/stores/auth");
    vi.mocked(onSnapshot).mockImplementation((_ref, _onNext, onError) => {
      // @ts-expect-error simplified FirestoreError
      onError?.({ code: "permission-denied", message: "denied" });
      return () => {};
    });

    fakeAuthStore.set({ user: { uid: "uid-5" }, loading: false });

    expect(signOut).toHaveBeenCalledTimes(1);
    expect(get(userDocStore)).toBeNull();
  });

  it("refreshUserDoc is a no-op when no auth user", async () => {
    fakeAuthStore.set({ user: null, loading: false });
    await refreshUserDoc();
    expect(vi.mocked(getDoc)).not.toHaveBeenCalled();
  });

  it("refreshUserDoc fetches and populates store when doc exists", async () => {
    const data = {
      displayName: "Bob",
      email: "bob@b.com",
      photoURL: "",
      roles: { almoco: "membro" },
      createdAt: "2024-01-01T00:00:00Z",
      lastLoginAt: "2024-01-01T00:00:00Z",
    };
    vi.mocked(getDoc).mockResolvedValueOnce({
      id: "uid-3",
      // @ts-expect-error simplified snapshot — exists() type predicate not modelled
      exists: () => true,
      data: () => data,
    });

    fakeAuthStore.set({ user: { uid: "uid-3" }, loading: false });
    await refreshUserDoc();

    expect(get(userDocStore)).toMatchObject({
      uid: "uid-3",
      displayName: "Bob",
      roles: { almoco: "membro" },
    });
  });

  it("refreshUserDoc sets store to null when doc does not exist", async () => {
    vi.mocked(getDoc).mockResolvedValueOnce({
      id: "uid-4",
      // @ts-expect-error simplified snapshot — exists() type predicate not modelled
      exists: () => false,
    });

    fakeAuthStore.set({ user: { uid: "uid-4" }, loading: false });
    await refreshUserDoc();

    expect(get(userDocStore)).toBeNull();
  });
});
