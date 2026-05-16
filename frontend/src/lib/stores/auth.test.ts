import { describe, it, expect, vi, beforeEach } from "vitest";

// Mock the firebase module before importing the store.
vi.mock("$lib/firebase", () => ({
  auth: {
    currentUser: null,
    onAuthStateChanged: vi.fn(),
  },
}));

// Mock firebase/auth so onAuthStateChanged is controlled.
const mockOnAuthStateChanged = vi.fn();
vi.mock("firebase/auth", () => ({
  onAuthStateChanged: mockOnAuthStateChanged,
  signOut: vi.fn().mockResolvedValue(undefined),
  getAuth: vi.fn(),
}));

describe("auth store", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("starts with loading=true and user=null", async () => {
    // onAuthStateChanged is called but never resolves its callback here.
    mockOnAuthStateChanged.mockImplementation(() => () => {});

    // Dynamic import after mocks are set up.
    const { authStore } = await import("$lib/stores/auth");

    let state: { user: unknown; loading: boolean } | undefined;
    const unsub = authStore.subscribe((s) => {
      state = s;
    });
    unsub();

    expect(state?.loading).toBe(true);
    expect(state?.user).toBeNull();
  });

  it("sets loading=false and user=null after auth resolves with null", async () => {
    let callback: ((user: null) => void) | null = null;
    mockOnAuthStateChanged.mockImplementation((_, cb: (user: null) => void) => {
      callback = cb;
      return () => {};
    });

    vi.resetModules();
    const { authStore } = await import("$lib/stores/auth");

    // Simulate Firebase resolving with no user.
    callback!(null);

    let state: { user: unknown; loading: boolean } | undefined;
    const unsub = authStore.subscribe((s) => {
      state = s;
    });
    unsub();

    expect(state?.loading).toBe(false);
    expect(state?.user).toBeNull();
  });

  it("refreshToken calls getIdToken(true) when token expires in < 5 min", async () => {
    const getIdToken = vi.fn().mockResolvedValue("new-token");
    const getIdTokenResult = vi.fn().mockResolvedValue({
      // Expires 2 minutes from now.
      expirationTime: new Date(Date.now() + 2 * 60 * 1000).toISOString(),
    });

    const { auth } = await import("$lib/firebase");
    (auth as { currentUser: unknown }).currentUser = {
      getIdToken,
      getIdTokenResult,
    };

    vi.resetModules();
    const { refreshToken } = await import("$lib/stores/auth");

    const token = await refreshToken();
    expect(getIdToken).toHaveBeenCalledWith(true);
    expect(token).toBe("new-token");
  });
});
