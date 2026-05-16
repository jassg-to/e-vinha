import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { get } from "svelte/store";

describe("snackbar store", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.resetModules();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("(a) show on empty → becomes current immediately", async () => {
    const { snackbarStore } = await import("./snackbar");
    snackbarStore.show({ text: "hi", severity: "info" });

    const state = get(snackbarStore);
    expect(state.current).not.toBeNull();
    expect(state.current?.text).toBe("hi");
    expect(state.current?.count).toBe(1);
    expect(state.queue).toEqual([]);
  });

  it("(b) duplicate of current bumps count and resets timer", async () => {
    const { snackbarStore } = await import("./snackbar");

    snackbarStore.show({ text: "dup", severity: "info" });
    vi.advanceTimersByTime(2000); // 2 s of 5 s elapsed
    snackbarStore.show({ text: "dup", severity: "info" }); // resets timer

    let state = get(snackbarStore);
    expect(state.current?.count).toBe(2);

    // Original would have auto-closed at T=5000. After the dup at T=2000, the
    // timer was reset to fire at T=7000. Advancing 2999 ms (T=4999) — i.e.
    // past the original 5 s boundary — should leave it open, proving the reset.
    vi.advanceTimersByTime(2999);
    state = get(snackbarStore);
    expect(state.current).not.toBeNull();
    expect(state.current?.text).toBe("dup");

    // Advance past the new T=7000 boundary → auto-close.
    vi.advanceTimersByTime(2002);
    state = get(snackbarStore);
    expect(state.current).toBeNull();
  });

  it("(c) duplicate of queued item bumps that item's count, current intact", async () => {
    const { snackbarStore } = await import("./snackbar");

    snackbarStore.show({ text: "first", severity: "info" });
    snackbarStore.show({ text: "second", severity: "info" });
    snackbarStore.show({ text: "second", severity: "info" }); // dup of queued

    const state = get(snackbarStore);
    expect(state.current?.text).toBe("first");
    expect(state.queue.length).toBe(1);
    expect(state.queue[0].text).toBe("second");
    expect(state.queue[0].count).toBe(2);
  });

  it("(d) show 5 distinct → 1 current + 4 in queue", async () => {
    const { snackbarStore } = await import("./snackbar");

    for (let i = 1; i <= 5; i++) {
      snackbarStore.show({ text: `msg${i}`, severity: "info" });
    }

    const state = get(snackbarStore);
    expect(state.current?.text).toBe("msg1");
    expect(state.queue.map((m) => m.text)).toEqual([
      "msg2",
      "msg3",
      "msg4",
      "msg5",
    ]);
  });

  it("(e) show 6 distinct → current is 1st, queue drops queue[0] (msg2)", async () => {
    const { snackbarStore } = await import("./snackbar");

    for (let i = 1; i <= 6; i++) {
      snackbarStore.show({ text: `msg${i}`, severity: "info" });
    }

    const state = get(snackbarStore);
    expect(state.current?.text).toBe("msg1"); // never evicted
    expect(state.queue.map((m) => m.text)).toEqual([
      "msg3",
      "msg4",
      "msg5",
      "msg6",
    ]);
  });

  it("(f) dismiss(current.id) promotes queue[0] to current with fresh timer", async () => {
    const { snackbarStore } = await import("./snackbar");

    snackbarStore.show({ text: "first", severity: "info" });
    snackbarStore.show({ text: "second", severity: "info" });

    const before = get(snackbarStore);
    snackbarStore.dismiss(before.current!.id);

    const after = get(snackbarStore);
    expect(after.current?.text).toBe("second");
    expect(after.queue).toEqual([]);

    // Fresh timer — "second" should still be visible after 4999 ms.
    vi.advanceTimersByTime(4999);
    expect(get(snackbarStore).current?.text).toBe("second");

    // ...and gone after the full 5000.
    vi.advanceTimersByTime(1);
    expect(get(snackbarStore).current).toBeNull();
  });

  it("(g) clear() empties everything and cancels timer", async () => {
    const { snackbarStore } = await import("./snackbar");

    snackbarStore.show({ text: "a", severity: "info" });
    snackbarStore.show({ text: "b", severity: "info" });
    snackbarStore.clear();

    expect(get(snackbarStore)).toEqual({ current: null, queue: [] });

    // Confirm no pending timer fires anything.
    vi.advanceTimersByTime(10000);
    expect(get(snackbarStore)).toEqual({ current: null, queue: [] });
  });

  it("(h) auto-close after 5 s promotes next item from queue", async () => {
    const { snackbarStore } = await import("./snackbar");

    snackbarStore.show({ text: "first", severity: "info" });
    snackbarStore.show({ text: "second", severity: "info" });

    vi.advanceTimersByTime(5000);

    const state = get(snackbarStore);
    expect(state.current?.text).toBe("second");
    expect(state.queue).toEqual([]);
  });
});
