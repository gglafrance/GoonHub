// Runs composables in bun without a DOM: what Nuxt auto-imports is read from globalThis, and the
// composable is set up in a component of a renderer that draws nothing, so its lifecycle hooks and
// watchers run as in the app.
import * as vue from 'vue';

const AUTO_IMPORTED = [
    'computed',
    'effectScope',
    'inject',
    'nextTick',
    'onBeforeUnmount',
    'onMounted',
    'onScopeDispose',
    'onUnmounted',
    'provide',
    'reactive',
    'readonly',
    'ref',
    'shallowRef',
    'watch',
] as const;

/** Sets globals for a test file; the returned function puts the previous ones back. */
export function stubGlobals(values: Record<string, unknown>): () => void {
    const target = globalThis as Record<string, unknown>;
    const previous = new Map<string, PropertyDescriptor | undefined>();
    for (const [name, value] of Object.entries(values)) {
        previous.set(name, Object.getOwnPropertyDescriptor(target, name));
        Object.defineProperty(target, name, { value, configurable: true, writable: true });
    }
    return () => {
        for (const [name, descriptor] of previous) {
            if (descriptor) Object.defineProperty(target, name, descriptor);
            else Reflect.deleteProperty(target, name);
        }
    };
}

/** The Vue functions the composables use without importing them. */
export function vueGlobals(): Record<string, unknown> {
    return Object.fromEntries(AUTO_IMPORTED.map((name) => [name, vue[name]]));
}

const node = () => ({});
const { createApp } = vue.createRenderer<object, object>({
    createElement: node,
    createText: node,
    createComment: node,
    insert() {},
    remove() {},
    patchProp() {},
    setText() {},
    setElementText() {},
    parentNode: () => null,
    nextSibling: () => null,
});

/** Mounts a component that only calls `setup`; returns what it gave and the unmount. */
export function mountComposable<T>(
    setup: () => T,
    provided: Record<string | symbol, unknown> = {},
): { result: T; unmount: () => void } {
    let result: T;
    const app = createApp({
        setup() {
            result = setup();
            return () => null;
        },
    });
    for (const key of Reflect.ownKeys(provided)) app.provide(key, provided[key]);
    app.mount({});
    return { result: result!, unmount: () => app.unmount() };
}

/** Lets the pending promises (and the watchers they trigger) run. */
export async function settle() {
    for (let i = 0; i < 20; i++) await Promise.resolve();
}

/** A promise answered by the test. */
export function deferred<T = unknown>() {
    let resolve!: (value?: T) => void;
    let reject!: (reason: unknown) => void;
    const promise = new Promise<T>((res, rej) => {
        resolve = res as (value?: T) => void;
        reject = rej;
    });
    return { promise, resolve, reject };
}
