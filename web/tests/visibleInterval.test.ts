import { afterEach, beforeEach, expect, jest, test } from 'bun:test';
import { useVisibleInterval } from '../app/composables/useVisibleInterval';

const globals = globalThis as Record<string, unknown>;
const saved = { document: globals.document, onUnmounted: globals.onUnmounted };
let doc: EventTarget & { hidden: boolean };
let unmount: () => void;

const show = (visible: boolean) => {
    doc.hidden = !visible;
    doc.dispatchEvent(new Event('visibilitychange'));
};

beforeEach(() => {
    jest.useFakeTimers();
    doc = Object.assign(new EventTarget(), { hidden: false });
    globals.document = doc;
    globals.onUnmounted = (fn: () => void) => (unmount = fn);
});
afterEach(() => {
    jest.useRealTimers();
    Object.assign(globals, saved);
});

test('runs every interval while shown, until stopped or unmounted', () => {
    const fn = jest.fn();
    const { start, stop } = useVisibleInterval(fn, 1000);
    start();
    expect(fn).toHaveBeenCalledTimes(0);
    jest.advanceTimersByTime(3000);
    expect(fn).toHaveBeenCalledTimes(3);
    stop();
    jest.advanceTimersByTime(3000);
    expect(fn).toHaveBeenCalledTimes(3);
    start();
    start();
    jest.advanceTimersByTime(1000);
    expect(fn).toHaveBeenCalledTimes(4);
    unmount();
    jest.advanceTimersByTime(3000);
    expect(fn).toHaveBeenCalledTimes(4);
});

test('hidden: no call, then one at once when shown again if one was due', () => {
    const fn = jest.fn();
    const { start, stop } = useVisibleInterval(fn, 1000);
    start();
    show(false);
    jest.advanceTimersByTime(500);
    show(true);
    expect(fn).toHaveBeenCalledTimes(0);
    show(false);
    jest.advanceTimersByTime(5000);
    expect(fn).toHaveBeenCalledTimes(0);
    show(true);
    expect(fn).toHaveBeenCalledTimes(1);
    show(false);
    show(true);
    expect(fn).toHaveBeenCalledTimes(1);
    show(false);
    jest.advanceTimersByTime(1000);
    stop();
    show(true);
    expect(fn).toHaveBeenCalledTimes(1);
});
