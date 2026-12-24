import { beforeEach, expect, test } from 'bun:test';
import { createPinia, setActivePinia } from 'pinia';
import { computed, ref, shallowRef } from 'vue';
import { emptyCardSidecars } from '../app/utils/cardSidecars';

let requests: Record<string, unknown>[];
let answer: () => Promise<{ scene_ids: number[] }>;

Object.assign(globalThis, { computed, ref, shallowRef, emptyCardSidecars });

const { useExplorerStore } = await import('../app/stores/explorer');

beforeEach(() => {
    setActivePinia(createPinia());
    requests = [];
    answer = async () => ({ scene_ids: [3, 1, 2] });
    Object.assign(globalThis, {
        useSettingsStore: () => ({ videosPerPage: 20, infiniteScroll: false }),
        useApiExplorer: () => ({
            getFolderSceneIDs: (request: Record<string, unknown>) => {
                requests.push(request);
                return answer();
            },
        }),
    });
});

const ACTIONS = [
    ['selectAllInFolder', false],
    ['selectAllInFolderRecursive', true],
] as const;

for (const [action, recursive] of ACTIONS) {
    test(`${action} selects the scenes of the folder that match the search`, async () => {
        const store = useExplorerStore();
        await store[action]();
        expect(requests).toEqual([]);

        store.currentStoragePathID = 4;
        store.currentPath = '/a/b';
        const pending = store[action]();
        expect(store.isSelectingAll).toBe(true);
        await pending;
        expect(store.isSelectingAll).toBe(false);
        expect([...store.selectedSceneIDs]).toEqual([3, 1, 2]);
        const folder = { storage_path_id: 4, folder_path: '/a/b', recursive };
        expect(requests.pop()).toEqual(folder);

        store.searchQuery = 'text';
        store.searchTags = [8];
        store.searchActors = ['Ann'];
        store.searchHasPornDBID = false;
        await store[action]();
        expect(requests.pop()).toEqual({
            ...folder,
            query: 'text',
            tag_ids: [8],
            actors: ['Ann'],
            has_porndb_id: false,
        });
    });

    test(`${action} keeps the selection and shows the message when it fails`, async () => {
        const store = useExplorerStore();
        store.currentStoragePathID = 4;
        store.selectedSceneIDs = new Set([9]);
        answer = () => Promise.reject(new Error('Unauthorized'));
        await store[action]();
        expect(store.error).toBe(null);
        answer = () => Promise.reject(new Error('down'));
        await store[action]();
        expect(store.error).toBe('down');
        expect([...store.selectedSceneIDs]).toEqual([9]);
        expect(store.isSelectingAll).toBe(false);
    });
}
