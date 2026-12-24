import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, jest, test } from 'bun:test';
import { ref, type Ref } from 'vue';
import { stubGlobals, vueGlobals } from './helpers/composable';
import { mountScript } from './helpers/sfc';

interface Details {
    error: Ref<string | null>;
    saved: Ref<boolean>;
    saveTitle: (title: string) => Promise<void>;
    saveDescription: (description: string) => Promise<void>;
    saveSourceUrl: (url: string) => Promise<void>;
    saveReleaseDate: (date: string | null) => Promise<void>;
}

const original = {
    id: 7,
    title: 'Old',
    description: null,
    release_date: null,
    source_url: '',
    source_site: '',
};
// The server cleans what it stores: every field of its answer differs from what was sent
const answer = {
    title: 'T',
    description: 'D',
    release_date: '2020-01-02',
    source_url: 'U',
    source_site: 'S',
};
const calls: unknown[][] = [];
let failure: unknown = null;

let restore: () => void;
beforeAll(() => {
    restore = stubGlobals({
        ...vueGlobals(),
        useMyPermissions: () => ({ has: () => true }),
        useRouter: () => ({ push() {} }),
        useApi: () => ({
            updateSceneDetails: async (...args: unknown[]) => {
                calls.push(args);
                if (failure) throw failure;
                return answer;
            },
        }),
    });
});
afterAll(() => restore());

const scene = ref();
let vm: Details;
let unmount: () => void;
beforeEach(async () => {
    calls.length = 0;
    failure = null;
    scene.value = { ...original };
    ({ vm, unmount } = await mountScript<Details>('components/watch/Details.vue', {
        provide: {
            watchScene: scene,
            thumbnailVersion: ref(0),
            detailsRefreshKey: ref(0),
            watchPageData: undefined,
        },
    }));
    jest.useFakeTimers();
});
afterEach(() => {
    unmount();
    jest.useRealTimers();
});

describe('details of a scene', () => {
    test('each editor sends its field and takes back only what it changed', async () => {
        await vm.saveTitle('New');
        expect(calls.pop()).toEqual([7, 'New', '']);
        expect(scene.value).toEqual({ ...original, title: 'T', description: 'D' });

        await vm.saveDescription('Text');
        expect(calls.pop()).toEqual([7, 'T', 'Text']);

        scene.value = { ...original };
        await vm.saveReleaseDate('2020-01-01');
        expect(calls.pop()).toEqual([7, 'Old', '', '2020-01-01']);
        expect(scene.value).toEqual({ ...original, release_date: '2020-01-02' });

        scene.value = { ...original };
        await vm.saveSourceUrl('https://x');
        expect(calls.pop()).toEqual([7, 'Old', '', undefined, 'https://x']);
        expect(scene.value).toEqual({ ...original, source_url: 'U', source_site: 'S' });
    });

    test('says saved for two seconds after the last save', async () => {
        await vm.saveTitle('a');
        expect(vm.saved.value).toBe(true);
        jest.advanceTimersByTime(1500);
        await vm.saveReleaseDate(null);
        jest.advanceTimersByTime(1999);
        expect(vm.saved.value).toBe(true);
        jest.advanceTimersByTime(1);
        expect(vm.saved.value).toBe(false);
    });

    test('shows the error, cleared by the next save', async () => {
        failure = new Error('refused');
        await vm.saveSourceUrl('x');
        expect(vm.error.value).toBe('refused');
        expect(vm.saved.value).toBe(false);
        expect(scene.value).toEqual(original);

        failure = 'not an error object';
        await vm.saveTitle('x');
        expect(vm.error.value).toBe('Failed to save details');
        await vm.saveReleaseDate('x');
        expect(vm.error.value).toBe('Failed to save release date');
        await vm.saveSourceUrl('x');
        expect(vm.error.value).toBe('Failed to save the source');

        failure = null;
        const save = vm.saveTitle('x');
        expect(vm.error.value).toBeNull();
        await save;
    });

    test('does nothing without a scene', async () => {
        scene.value = null;
        await vm.saveTitle('a');
        await vm.saveSourceUrl('a');
        await vm.saveReleaseDate('a');
        expect(calls).toEqual([]);
    });
});
