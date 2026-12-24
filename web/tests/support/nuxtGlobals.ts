// What Nuxt imports by itself in the stores, for the store tests: import this file before the
// store. The API, the settings and the permissions are fakes that each test fills.
import { defineStore } from 'pinia';
import { computed, readonly, ref, shallowRef, watch } from 'vue';
import * as cardSidecars from '../../app/utils/cardSidecars';
import * as fileInfo from '../../app/utils/fileInfo';
import * as infinitePages from '../../app/utils/infinitePages';
import * as sceneSelection from '../../app/utils/sceneSelection';
import * as searchText from '../../app/utils/searchText';
import * as urlQuery from '../../app/utils/urlQuery';

// eslint-disable-next-line @typescript-eslint/no-explicit-any
type Fakes = Record<string, any>;

/** The functions of useApi() and useApiExplorer(). */
export const api: Fakes = {};
// A store may keep the functions when it is created: they always call the current fake
const calledApi = new Proxy(api, {
    get:
        (fakes, name: string) =>
        (...args: unknown[]) =>
            fakes[name](...args),
});
/** The settings store. */
export const settings: Fakes = {};
/** The permissions of the user. */
export const granted = new Set<string>();

Object.assign(globalThis, { defineStore, computed, readonly, ref, shallowRef, watch });
Object.assign(globalThis, cardSidecars, fileInfo, infinitePages, sceneSelection, searchText);
Object.assign(globalThis, urlQuery, {
    useApi: () => calledApi,
    useApiExplorer: () => calledApi,
    useSettingsStore: () => settings,
    useMyPermissions: () => ({ has: (permission: string) => granted.has(permission) }),
});
// Reads `ref` when it is loaded
Object.assign(globalThis, await import('../../app/composables/useDataVersion'));

/** An answer given when the test wants. */
export function later<T>() {
    let resolve!: (value: T) => void;
    let reject!: (error: Error) => void;
    const promise = new Promise<T>((ok, ko) => {
        resolve = ok;
        reject = ko;
    });
    return { promise, resolve, reject };
}
