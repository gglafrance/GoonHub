import {
    afterAll,
    afterEach,
    beforeAll,
    beforeEach,
    describe,
    expect,
    jest,
    test,
} from 'bun:test';
import { ref } from 'vue';
import { useTvPlayer } from '../app/composables/useTvPlayer';
import type { TvChannel, TvEntry, TvEntryKind } from '../app/types/tv';
import * as together from '../app/utils/together';
import * as tvUtils from '../app/utils/tv';
import { deferred, mountComposable, settle, stubGlobals, vueGlobals } from './helpers/composable';

const START = Date.parse('2026-01-01T20:00:00Z');
const MINUTE = 60_000;

const entry = (from: number, to: number, scene: number, kind = 'video'): TvEntry => ({
    kind: kind as TvEntryKind,
    starts_at: new Date(START + from * MINUTE).toISOString(),
    ends_at: new Date(START + to * MINUTE).toISOString(),
    count: 1,
    scene_id: scene,
});

let schedule: TvEntry[];
let scheduleReads: number;
/** Holds the schedule back */
let gate: Promise<void> | null = null;
let gone: number[];
let loaded: [number | undefined, number][];
let mounted: { result: ReturnType<typeof useTvPlayer>; unmount: () => void };

const playback = {
    time: ref(0),
    paused: ref(false),
    buffering: ref(false),
    notice: ref(null),
    mode: ref('direct'),
    seeks: [] as number[],
    onEnded: () => {},
};

let restore: () => void;
beforeAll(() => {
    const events = { addEventListener() {}, removeEventListener() {} };
    const status = { allow_restart: true, count_views: false, share_activity: false };
    const store = {
        status,
        channels: [],
        version: 0,
        enabled: true,
        lastChannel: 0,
        now: () => Date.now(),
        noteClock() {},
        noteViewers() {},
    };
    restore = stubGlobals({
        ...vueGlobals(),
        ...tvUtils,
        ...together,
        window: events,
        document: { ...events, hidden: false },
        useTvStore: () => store,
        useApiTv: () => ({
            fetchTvChannel: async (id: number) => {
                scheduleReads++;
                await gate;
                return { clock: {}, data: { channel: { id }, programmes: schedule } };
            },
            sendTvHeartbeat: async () => ({ viewers: null, chat_rev: 0 }),
            leaveTv: async () => {},
        }),
        useApiScenes: () => ({
            fetchScene: async (id: number) => {
                if (gone.includes(id)) throw new Error('not found');
                return { id, duration: 1800 };
            },
        }),
        usePresenceStore: () => ({ tabId: 'tab', registerPlayback: () => () => {} }),
        useApiPresence: () => ({}),
        useMosaicPlayback: (_: unknown, o: { sceneId: () => number; onEnded: () => void }) => {
            playback.onEnded = o.onEnded;
            return {
                ...playback,
                load: (at: number) => loaded.push([o.sceneId(), at]),
                seek: (at: number) => playback.seeks.push(at),
                play() {},
                pause() {},
                retry() {},
                unload() {},
            };
        },
    });
});
afterAll(() => restore());

beforeEach(() => {
    jest.useFakeTimers({ now: START });
    schedule = Array.from({ length: 12 }, (_, i) => entry(i * 30, (i + 1) * 30, i + 1));
    scheduleReads = 0;
    gone = [];
    loaded = [];
    playback.seeks.length = 0;
    const video = ref({ readyState: 4, seeking: false, playbackRate: 1, ended: false });
    mounted = mountComposable(() =>
        useTvPlayer(video as unknown as Parameters<typeof useTvPlayer>[0], { onBlocked() {} }),
    );
});
afterEach(() => {
    mounted.unmount();
    jest.useRealTimers();
});

const pass = async (ms: number, step = 1000) => {
    for (let t = 0; t < ms; t += step) {
        jest.advanceTimersByTime(step);
        await settle();
    }
};
const channel = { id: 7 } as TvChannel;

describe('TV player', () => {
    test('plays the programme on air at its live position, then the next one', async () => {
        jest.advanceTimersByTime(10 * MINUTE);
        await mounted.result.tune(channel);
        await settle();
        expect(mounted.result.screen.value).toBe('video');
        expect(loaded).toEqual([[1, 600]]);
        expect(mounted.result.next.value?.scene_id).toBe(2);
        await pass(20 * MINUTE, 10_000);
        expect(mounted.result.entry.value?.scene_id).toBe(2);
        expect(loaded.at(-1)?.[0]).toBe(2);
    });

    test('a video that ends early waits for the next programme', async () => {
        await mounted.result.tune(channel);
        await settle();
        playback.onEnded();
        expect(mounted.result.screen.value).toBe('gap');
    });

    test('leaving the live position keeps the programme until it is asked back', async () => {
        await mounted.result.tune(channel);
        await settle();
        await pass(5 * MINUTE, 10_000);
        mounted.result.seek(30);
        expect(mounted.result.live.value).toBe(false);
        expect(playback.seeks.at(-1)).toBe(30);
        await pass(30 * MINUTE, 10_000);
        expect(mounted.result.entry.value?.scene_id).toBe(1);
        mounted.result.backToLive();
        await settle();
        expect(mounted.result.live.value).toBe(true);
        expect(mounted.result.entry.value?.scene_id).toBe(2);
    });

    test('off air when nothing is planned', async () => {
        schedule = [];
        await mounted.result.tune(channel);
        expect(mounted.result.screen.value).toBe('offair');
    });

    test('a programme gone is replaced once the schedule is read again', async () => {
        gone = [1];
        await mounted.result.tune(channel);
        await settle();
        expect(mounted.result.screen.value).toBe('unavailable');
        schedule = [entry(0, 30, 50), ...schedule.slice(1)];
        await pass(6000);
        expect(mounted.result.screen.value).toBe('video');
        expect(loaded.at(-1)?.[0]).toBe(50);
    });

    test('a programme marked unavailable is followed again a little later', async () => {
        const planned = schedule;
        schedule = [entry(0, 30, 1, 'unavailable'), ...planned.slice(1)];
        await mounted.result.tune(channel);
        expect(mounted.result.screen.value).toBe('unavailable');
        schedule = planned;
        await pass(12_000);
        expect(mounted.result.screen.value).toBe('video');
    });

    test('nothing follows the channel once the page is left', async () => {
        schedule = [entry(0, 30, 1, 'unavailable')];
        await mounted.result.tune(channel);
        mounted.unmount();
        const reads = scheduleReads;
        await pass(10 * MINUTE, 1000);
        expect(scheduleReads).toBe(reads);
    });

    test('a channel left while unavailable does not disturb the next one', async () => {
        schedule = [entry(0, 30, 1, 'unavailable')];
        await mounted.result.tune(channel);
        const reading = deferred<void>();
        gate = reading.promise;
        const tuned = mounted.result.tune({ id: 8 } as TvChannel);
        await pass(6000);
        expect(mounted.result.screen.value).toBe('loading');
        gate = null;
        reading.resolve();
        await tuned;
    });
});
