import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, test } from 'bun:test';
import { ref } from 'vue';
import { useWatchPageData } from '../app/composables/useWatchPageData';
import { emptyCardSidecars, mergeCardSidecars } from '../app/utils/cardSidecars';
import { deferred, mountComposable, settle, stubGlobals, vueGlobals } from './helpers/composable';

type Answer = ReturnType<typeof deferred<unknown>>;
let requests: Record<string, Answer[]>;
const last = (name: string) => requests[name]!.at(-1)!;

const names = [
    'fetchScene',
    'getResumePosition',
    'fetchSceneInteractions',
    'fetchMarkers',
    'fetchSceneStudio',
    'fetchSceneTags',
    'fetchSceneActors',
    'fetchRelatedScenes',
    'fetchSimilarScenes',
    'getPornDBStatus',
];
const api = () =>
    Object.fromEntries(
        names.map((name) => [
            name,
            () => {
                const request = deferred<unknown>();
                (requests[name] ??= []).push(request);
                return request.promise;
            },
        ]),
    );

let restore: () => void;
beforeAll(() => {
    restore = stubGlobals({
        ...vueGlobals(),
        emptyCardSidecars,
        mergeCardSidecars,
        useMyPermissions: () => ({ has: () => true }),
        useApi: api,
        useApiScenes: api,
        useApiMarkers: api,
        useApiStudios: api,
        useApiTags: api,
        useApiActors: api,
        useApiDuplicates: api,
        useApiPornDB: api,
    });
});
afterAll(() => restore());

let data: ReturnType<typeof useWatchPageData>;
let unmount: () => void;
beforeEach(() => {
    requests = {};
    const mounted = mountComposable(() => useWatchPageData(ref(3)));
    data = mounted.result;
    unmount = mounted.unmount;
});
afterEach(() => unmount());

const answerAll = () => {
    last('fetchMarkers').resolve({ markers: [{ id: 1 }] });
    last('getResumePosition').resolve({ position: 12 });
    last('fetchSceneInteractions').resolve({ rating: 4 });
    last('fetchSceneStudio').resolve({ data: { id: 5 } });
    last('fetchSceneTags').resolve({ data: [{ id: 6 }] });
    last('fetchSceneActors').resolve({ data: [{ id: 7 }] });
};

describe('data of the watch page', () => {
    test('asks for everything at once, applies it after the scene', async () => {
        void data.refreshAll();
        answerAll();
        await settle();
        expect(requests.fetchRelatedScenes).toBeUndefined();
        expect(data.markers.value).toEqual([]);
        expect(data.studio.value).toBeNull();
        expect(data.loading.details).toBe(true);

        last('fetchScene').resolve({ id: 3 });
        await settle();
        expect(data.markers.value).toEqual([{ id: 1 }] as never);
        expect(data.resumePosition.value).toBe(12);
        expect(data.interactions.value).toEqual({ rating: 4, liked: false, jizzed_count: 0 });
        expect(data.studio.value).toEqual({ id: 5 } as never);
        expect(data.tags.value).toEqual([{ id: 6 }] as never);
        expect(data.actors.value).toEqual([{ id: 7 }] as never);
        expect(data.loading).toEqual({
            scene: false,
            player: false,
            details: false,
            related: true,
        });
        expect(requests.fetchRelatedScenes).toHaveLength(1);
    });

    test('only shows the error when the scene fails', async () => {
        void data.refreshAll();
        answerAll();
        last('fetchScene').reject(new Error('gone'));
        await settle();
        expect(data.error.value).toBe('gone');
        expect(data.markers.value).toEqual([]);
        expect(data.interactions.value).toBeNull();
        expect(requests.fetchRelatedScenes).toBeUndefined();
    });

    test('a part that fails leaves the others', async () => {
        void data.refreshAll();
        last('fetchSceneTags').reject(new Error('down'));
        last('getResumePosition').reject(new Error('down'));
        answerAll();
        last('fetchScene').resolve({ id: 3 });
        await settle();
        expect(data.error.value).toBeNull();
        expect(data.tags.value).toEqual([]);
        expect(data.resumePosition.value).toBe(0);
        expect(data.markers.value).toHaveLength(1);
        expect(data.actors.value).toHaveLength(1);
        expect(data.loading.player).toBe(false);
        expect(data.loading.details).toBe(false);
    });

    test('refreshes one part, kept when the request fails', async () => {
        const list = { data: [1] };
        const liked = { rating: 0, liked: true, jizzed_count: 2 };
        const unrated = { rating: 0, liked: false, jizzed_count: 0 };
        const parts = [
            ['refreshMarkers', 'fetchMarkers', 'markers', { markers: [1] }, [1], []],
            ['refreshTags', 'fetchSceneTags', 'tags', list, [1], []],
            ['refreshActors', 'fetchSceneActors', 'actors', list, [1], []],
            ['refreshStudio', 'fetchSceneStudio', 'studio', { data: 1 }, 1, null],
            [
                'refreshInteractions',
                'fetchSceneInteractions',
                'interactions',
                { liked: true, jizzed_count: 2 },
                liked,
                unrated,
            ],
        ] as const;
        for (const [refresh, request, part, answer, value, none] of parts) {
            const run = async (reply: (r: Answer) => void) => {
                const done = data[refresh]();
                reply(last(request));
                await done;
            };
            await run((r) => r.resolve(answer));
            expect(data[part].value).toEqual(value as never);
            await run((r) => r.reject(new Error('down')));
            expect(data[part].value).toEqual(value as never);
            await run((r) => r.resolve({}));
            expect(data[part].value).toEqual(none as never);
        }
    });

    test('no studio is not a failure', async () => {
        data.setStudio({ id: 5 } as never);
        const done = data.refreshStudio();
        last('fetchSceneStudio').reject(new Error('studio not found'));
        await done;
        expect(data.studio.value).toBeNull();
    });
});
