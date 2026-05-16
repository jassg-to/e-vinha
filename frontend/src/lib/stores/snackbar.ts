import { writable } from "svelte/store";

export type SnackbarSeverity = "info" | "success" | "warning" | "error";

export interface SnackbarMessage {
  id: number;
  text: string;
  severity: SnackbarSeverity;
  count: number;
  expiresAt: number;
}

interface SnackbarState {
  current: SnackbarMessage | null;
  queue: SnackbarMessage[];
}

const AUTO_CLOSE_MS = 5000;
const MAX_QUEUE = 4;

const { subscribe, update, set } = writable<SnackbarState>({
  current: null,
  queue: [],
});

let nextId = 1;
let timer: ReturnType<typeof setTimeout> | null = null;

function clearTimer(): void {
  if (timer !== null) {
    clearTimeout(timer);
    timer = null;
  }
}

function armTimer(): void {
  clearTimer();
  timer = setTimeout(() => {
    timer = null;
    promoteNext();
  }, AUTO_CLOSE_MS);
}

function promoteNext(): void {
  update((state) => {
    const [next, ...rest] = state.queue;
    if (!next) return { current: null, queue: [] };
    next.expiresAt = Date.now() + AUTO_CLOSE_MS;
    armTimer();
    return { current: next, queue: rest };
  });
}

function show(input: { text: string; severity: SnackbarSeverity }): void {
  update((state) => {
    const matches = (m: SnackbarMessage): boolean =>
      m.text === input.text && m.severity === input.severity;

    // 1. Visible dup → bump and reset timer.
    if (state.current && matches(state.current)) {
      const bumped = {
        ...state.current,
        count: state.current.count + 1,
        expiresAt: Date.now() + AUTO_CLOSE_MS,
      };
      armTimer();
      return { current: bumped, queue: state.queue };
    }

    // 2. Queued dup → bump (no timer effect; queued items have no live timer).
    const queuedDupIndex = state.queue.findIndex(matches);
    if (queuedDupIndex !== -1) {
      const newQueue = state.queue.slice();
      const existing = newQueue[queuedDupIndex];
      newQueue[queuedDupIndex] = {
        ...existing,
        count: existing.count + 1,
        expiresAt: Date.now() + AUTO_CLOSE_MS,
      };
      return { current: state.current, queue: newQueue };
    }

    const fresh: SnackbarMessage = {
      id: nextId++,
      text: input.text,
      severity: input.severity,
      count: 1,
      expiresAt: Date.now() + AUTO_CLOSE_MS,
    };

    // 3. Nothing visible → promote immediately.
    if (state.current === null) {
      armTimer();
      return { current: fresh, queue: state.queue };
    }

    // 4. Visible + room in queue → enqueue.
    if (state.queue.length < MAX_QUEUE) {
      return { current: state.current, queue: [...state.queue, fresh] };
    }

    // 5. Queue full → drop queue[0] (oldest queued, FIFO eviction).
    return {
      current: state.current,
      queue: [...state.queue.slice(1), fresh],
    };
  });
}

function dismiss(id: number): void {
  let shouldPromote = false;
  update((state) => {
    if (state.current?.id === id) {
      shouldPromote = true;
      return state;
    }
    return {
      current: state.current,
      queue: state.queue.filter((m) => m.id !== id),
    };
  });
  if (shouldPromote) {
    clearTimer();
    promoteNext();
  }
}

function clear(): void {
  clearTimer();
  set({ current: null, queue: [] });
}

export const snackbarStore = { subscribe, show, dismiss, clear };
