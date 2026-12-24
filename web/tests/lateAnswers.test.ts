// Answers that arrive after the user moved on: they must not change what is on the screen now.
import { afterEach, beforeEach, describe, expect, test } from 'bun:test';
import { computed, nextTick, ref, type Ref } from 'vue';
import * as eligibility from '../app/utils/duplicateEligibility';
import * as markerList from '../app/utils/markerList';
import * as trash from '../app/utils/trashFilters';
import { deferred, settle, stubGlobals, vueGlobals } from './helpers/composable';
import { mountScript } from './helpers/sfc';

let restore = () => {};
let unmount = () => {};
afterEach(() => {
    unmount();
    restore();
});
const stub = (globals: Record<string, unknown>) => {
    restore = stubGlobals({
        ...vueGlobals(),
        useMyPermissions: () => ({ has: () => true }),
        useFormatter: () => ({}),
        ...globals,
    });
};

describe('Settings > Trash', () => {
    interface Trash {
        selectAll: () => Promise<void>;
        selectedIds: Ref<Set<number>>;
    }
    const filters = ref(trash.emptyTrashFilters());
    let ids: ReturnType<typeof deferred<unknown>>;
    let vm: Trash;
    beforeEach(async () => {
        ids = deferred();
        filters.value = trash.emptyTrashFilters();
        stub({
            ...trash,
            useApiAdmin: () => ({
                listTrash: () => new Promise(() => {}),
                getTrashFacets: () => new Promise(() => {}),
                listTrashIds: () => ids.promise,
            }),
            useSettingsMessage: () => ({
                message: ref(''),
                error: ref(''),
                clearMessages() {},
            }),
            usePageSize: () => ({ showSelector: ref(false), maxLimit: ref(100) }),
            useTrashUrlState: () => ({
                page: ref(1),
                limit: ref(20),
                sort: ref('trashed_at'),
                order: ref('desc'),
                filters: computed(() => filters.value),
            }),
        });
        ({ vm, unmount } = await mountScript<Trash>('components/settings/Trash.vue'));
    });
    const answer = { items: [{ id: 1, size: 10 }], ids: [1], total: 1, limit: 500 };

    test('selects every result', async () => {
        const selecting = vm.selectAll();
        ids.resolve(answer);
        await selecting;
        expect([...vm.selectedIds.value]).toEqual([1]);
    });

    test('a new filter meanwhile: no hidden video is selected', async () => {
        const selecting = vm.selectAll();
        filters.value = { ...filters.value, q: 'other' };
        await nextTick();
        ids.resolve(answer);
        await selecting;
        expect([...vm.selectedIds.value]).toEqual([]);
    });
});

describe('duplicates page', () => {
    interface Duplicates {
        groups: Ref<{ id: number }[]>;
        total: Ref<number>;
        loading: Ref<boolean>;
        setStatus: (status: string) => void;
    }

    test('shows the list of the last tab chosen, whatever answers last', async () => {
        const lists: ReturnType<typeof deferred<unknown>>[] = [];
        stub({
            ...eligibility,
            definePageMeta() {},
            useHead() {},
            useSeoMeta() {},
            useUrlPagination: () => ref(1),
            useUrlString: (_: string, value: string) => ref(value),
            useUrlQueryRef: (_: string, value: unknown) => ref(value),
            useApiDuplicates: () => ({
                listGroups: () => {
                    lists.push(deferred());
                    return lists.at(-1)!.promise;
                },
                getStats: async () => ({}),
                getConfig: async () => ({}),
            }),
        });
        const mounted = await mountScript<Duplicates>('pages/duplicates.vue');
        unmount = mounted.unmount;
        const { vm } = mounted;
        const page = (id: number) => ({
            data: [{ id, members: [] }],
            pagination: { total_items: id },
        });

        vm.setStatus('resolved');
        lists[0]!.resolve(page(100));
        await settle();
        expect(vm.loading.value).toBe(true);
        lists[1]!.resolve(page(200));
        await settle();
        expect(vm.loading.value).toBe(false);

        vm.setStatus('dismissed');
        vm.setStatus('unresolved');
        lists[3]!.resolve(page(400));
        lists[2]!.resolve(page(300));
        await settle();
        expect(vm.groups.value.map((g) => g.id)).toEqual([400]);
        expect(vm.total.value).toBe(400);
    });
});

describe('markers tab', () => {
    interface Markers {
        markerToDelete: Ref<{ id: number } | null>;
        handleDeleteClick: (marker: object, event: object) => void;
        cancelDelete: () => void;
        confirmDelete: () => Promise<void>;
        error: Ref<string | null>;
    }
    const event = { stopPropagation() {} };
    const deleted: number[] = [];
    let request: ReturnType<typeof deferred<void>>;
    let vm: Markers;
    beforeEach(async () => {
        deleted.length = 0;
        request = deferred();
        stub({
            ...markerList,
            localStorage: { getItem: () => null, setItem() {} },
            useRoute: () => ({ params: { id: '3' } }),
            useAuthStore: () => ({ user: { id: 1 } }),
            useApiMarkers: () => ({
                deleteMarker: (_: number, id: number) => {
                    deleted.push(id);
                    return request.promise;
                },
            }),
            useApiJobs: () => ({ fetchProcessingConfig: async () => ({}) }),
            useAnimatedMarkerPreview: () => ({}),
            useNewMarkers: () => ({}),
            useMarkerTimeUpdate: () => ({}),
        });
        ({ vm, unmount } = await mountScript<Markers>('components/watch/Markers.vue', {
            provide: {
                getPlayerTime: () => 0,
                seekToTime() {},
                playMarker() {},
                refreshMarkers() {},
                watchPageData: undefined,
            },
        }));
    });

    test('deletes the marker confirmed, once, and none when cancelled', async () => {
        vm.handleDeleteClick({ id: 1 }, event);
        vm.cancelDelete();
        await vm.confirmDelete();
        expect(deleted).toEqual([]);

        vm.handleDeleteClick({ id: 2 }, event);
        const deleting = vm.confirmDelete();
        request.reject(new Error('refused'));
        await deleting;
        expect(vm.error.value).toBe('refused');
        await vm.confirmDelete();
        expect(deleted).toEqual([2]);
    });

    test('a second marker can be deleted while the first one is', async () => {
        vm.handleDeleteClick({ id: 1 }, event);
        const deleting = vm.confirmDelete();
        vm.handleDeleteClick({ id: 2 }, event);
        request.resolve();
        await deleting;
        expect(vm.markerToDelete.value?.id).toBe(2);
        await vm.confirmDelete();
        expect(deleted).toEqual([1, 2]);
    });
});
