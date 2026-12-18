// Undo/redo history of an immutable value (the profile editor's draft, docs/PROFILES.md
// "Editor"). Pure functions, tests in web/tests/undoHistory.test.ts. Values are never copied:
// every edit makes a new value, the history keeps references.

export interface UndoHistory<T> {
    past: T[];
    present: T;
    future: T[];
    /** The group of the last push: pushes of the same group close in time make one step */
    group: { key: string; at: number } | null;
}

export interface PushOptions {
    /** Edits of the same group within `groupWindowMs` are merged (typing, a slider) */
    group?: string;
    now?: number;
    groupWindowMs?: number;
    /** Maximum number of undo steps kept */
    limit?: number;
}

export const HISTORY_LIMIT = 100;
export const HISTORY_GROUP_WINDOW_MS = 1000;

export function createUndoHistory<T>(present: T): UndoHistory<T> {
    return { past: [], present, future: [], group: null };
}

/** A new present: one undo step (or merged into the last one of the same group). */
export function pushUndo<T>(h: UndoHistory<T>, next: T, opts: PushOptions = {}): UndoHistory<T> {
    if (next === h.present) return h;
    const now = opts.now ?? Date.now();
    const window = opts.groupWindowMs ?? HISTORY_GROUP_WINDOW_MS;
    const limit = opts.limit ?? HISTORY_LIMIT;
    const group = opts.group ? { key: opts.group, at: now } : null;
    if (opts.group && h.group?.key === opts.group && now - h.group.at <= window && h.past.length) {
        return { past: h.past, present: next, future: [], group };
    }
    const past = [...h.past, h.present];
    return { past: past.slice(Math.max(0, past.length - limit)), present: next, future: [], group };
}

/** Replaces the present without an undo step (e.g. a cancelled keyboard move). */
export function replaceUndoPresent<T>(h: UndoHistory<T>, next: T): UndoHistory<T> {
    return { ...h, present: next, group: null };
}

export function canUndo<T>(h: UndoHistory<T>): boolean {
    return h.past.length > 0;
}

export function canRedo<T>(h: UndoHistory<T>): boolean {
    return h.future.length > 0;
}

export function undoStep<T>(h: UndoHistory<T>): UndoHistory<T> {
    if (!h.past.length) return h;
    const previous = h.past[h.past.length - 1] as T;
    return {
        past: h.past.slice(0, -1),
        present: previous,
        future: [h.present, ...h.future],
        group: null,
    };
}

export function redoStep<T>(h: UndoHistory<T>): UndoHistory<T> {
    if (!h.future.length) return h;
    const [next, ...rest] = h.future;
    return { past: [...h.past, h.present], present: next as T, future: rest, group: null };
}
