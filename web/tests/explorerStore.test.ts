import { beforeEach, describe, expect, test } from 'bun:test';
import { createPinia, setActivePinia } from 'pinia';
import { api, later, settings } from './support/nuxtGlobals';

const { useExplorerStore } = await import('../app/stores/explorer');

let calls: string[] = [];

const folder = (path: string, page: number, limit: number) => ({
    subfolders: [{ name: 'sub', path: `${path}/sub` }],
    scenes: Array.from({ length: limit }, (_, i) => ({ id: (page - 1) * limit + i + 1 })),
    total_scenes: 90,
    likes: { [page]: true },
});

beforeEach(() => {
    setActivePinia(createPinia());
    calls = [];
    Object.assign(settings, { videosPerPage: 3, infiniteScroll: false, listFieldsParam: 'f' });
    api.getFolderContents = async (id: number, path: string, page: number, limit: number) => {
        calls.push(`${id}:${path}:${page}`);
        return folder(path, page, limit);
    };
    api.searchInFolder = async (criteria: Record<string, unknown>) => {
        calls.push(`search:${criteria.query}:${criteria.page}`);
        return { scenes: [{ id: 70 }], total: 1 };
    };
});

const ids = (store: { scenes: { id: number }[] }) => store.scenes.map((s) => s.id);

describe('explorer store', () => {
    test('walks through the folders', async () => {
        const store = useExplorerStore();
        await store.navigateToStoragePath(7);
        await store.navigateToFolder('/a/b');
        expect(store.breadcrumbs).toEqual([
            { name: 'a', path: '/a' },
            { name: 'b', path: '/a/b' },
        ]);
        await store.setPage(2);
        await store.navigateUp();
        expect(store.currentPath).toBe('/a');
        await store.navigateUp();
        expect(calls).toEqual(['7::1', '7:/a/b:1', '7:/a/b:2', '7:/a:1', '7::1']);
        // Above the root of the storage path: the list of the storage paths
        await store.navigateUp();
        expect(store.currentStoragePathID).toBeNull();
        expect(ids(store)).toEqual([]);
        expect(calls).toHaveLength(5);
        expect(store.totalPages).toBe(0);
    });

    test('the selection does not follow to another folder', async () => {
        const store = useExplorerStore();
        await store.navigateToStoragePath(7);
        store.toggleSceneSelection(1);
        store.toggleSceneSelection(3, true);
        expect(store.getSelectedSceneIDs()).toEqual([1, 2, 3]);
        expect(store.allPageScenesSelected).toBe(true);
        expect(store.allFolderScenesSelected).toBe(false);
        await store.navigateToFolder('/a');
        expect(store.hasSelection).toBe(false);
        // Nor its start: a shift-click there takes one scene
        store.toggleSceneSelection(2, true);
        expect(store.getSelectedSceneIDs()).toEqual([2]);
    });

    test('selecting everything follows the search', async () => {
        const store = useExplorerStore();
        const asked: unknown[] = [];
        api.getFolderSceneIDs = async (criteria: unknown) => {
            asked.push(criteria);
            return { scene_ids: [4, 5] };
        };
        await store.selectAllInFolder();
        expect(asked).toEqual([]);

        await store.navigateToStoragePath(7);
        store.dragSelect([1], false);
        store.dragSelect([2], true);
        expect(store.getSelectedSceneIDs()).toEqual([1, 2]);
        store.searchQuery = 'x';
        store.searchHasPornDBID = false;
        await store.selectAllInFolderRecursive();
        expect(store.getSelectedSceneIDs()).toEqual([4, 5]);
        store.searchTags = [8];
        store.searchActors = ['Ann'];
        await store.selectAllInFolder();
        const folder = { storage_path_id: 7, folder_path: '', query: 'x', has_porndb_id: false };
        expect(asked).toEqual([
            { ...folder, recursive: true, tag_ids: undefined, actors: undefined },
            { ...folder, recursive: false, tag_ids: [8], actors: ['Ann'] },
        ]);
    });

    test('the selection stays when selecting everything fails', async () => {
        const store = useExplorerStore();
        await store.navigateToStoragePath(7);
        store.dragSelect([9], false);
        for (const [message, shown] of [
            ['Unauthorized', null],
            ['down', 'down'],
        ] as const) {
            api.getFolderSceneIDs = () => Promise.reject(new Error(message));
            const pending = store.selectAllInFolder();
            expect(store.isSelectingAll).toBe(true);
            await pending;
            expect(store.error).toBe(shown);
            expect(store.getSelectedSceneIDs()).toEqual([9]);
            expect(store.isSelectingAll).toBe(false);
        }
    });

    test('a search replaces the folder, without its subfolders', async () => {
        const store = useExplorerStore();
        await store.navigateToStoragePath(7);
        store.searchQuery = 'x';
        await store.performSearch();
        expect(ids(store)).toEqual([70]);
        expect(store.subfolders).toEqual([]);
        await store.clearSearch();
        expect(ids(store)).toEqual([1, 2, 3]);
        expect(calls).toEqual(['7::1', 'search:x:1', '7::1']);
    });

    test('the contents of a folder left meanwhile are dropped', async () => {
        const store = useExplorerStore();
        const slow = later<ReturnType<typeof folder>>();
        const works = api.getFolderContents;
        api.getFolderContents = () => slow.promise;
        const first = store.navigateToStoragePath(7);
        api.getFolderContents = works;
        await store.navigateToFolder('/a');
        slow.reject(new Error('late failure'));
        await first;
        expect(store.error).toBeNull();
        expect(store.isLoading).toBe(false);
        expect(store.subfolders[0]!.path).toBe('/a/sub');
    });

    test('infinite scroll adds the pages of a folder, Back keeps them', async () => {
        settings.infiniteScroll = true;
        const store = useExplorerStore();
        await store.navigateToStoragePath(7);
        await store.setPage(2);
        expect(ids(store)).toEqual([1, 2, 3, 4, 5, 6]);
        expect(store.cardSidecars.likes).toEqual({ 1: true, 2: true });
        calls = [];
        const back = store.refresh();
        expect(store.isLoading).toBe(false);
        expect(ids(store)).toEqual([1, 2, 3, 4, 5, 6]);
        await back;
        expect(calls).toEqual(['7::1', '7::2']);

        // Nor does the list of the storage paths leave an empty folder behind
        store.leaveStoragePath();
        expect(ids(store)).toEqual([]);
        store.currentStoragePathID = 7;
        store.page = 2;
        await store.refresh();
        expect(ids(store)).toEqual([1, 2, 3, 4, 5, 6]);

        // Another folder never shows the scenes of this one while it loads
        store.currentPath = '/a';
        store.page = 1;
        const other = store.refresh();
        expect(ids(store)).toEqual([]);
        await other;
        expect(ids(store)).toEqual([1, 2, 3]);
    });
});
