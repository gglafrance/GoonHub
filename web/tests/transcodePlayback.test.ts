import { afterAll, beforeAll, beforeEach, describe, expect, mock, test } from 'bun:test';
import { shallowRef } from 'vue';
import type { useTranscodePlayback } from '../app/composables/useTranscodePlayback';
import type { ScenePlayback } from '../app/types/scene';
import * as playbackPlan from '../app/utils/playbackPlan';
import { deferred, mountComposable, settle, stubGlobals, vueGlobals } from './helpers/composable';
import { FakePlayer } from './helpers/fakePlayer';

interface Source {
    src: string;
    type: string;
    goonhubStart?: number;
}

type Middleware = { setSource: (source: Source, next: () => void) => void };
let middleware: ((player: unknown) => Middleware) | null = null;

/** A player that remembers its sources. Its time is the one of the scene. */
class ConvertingPlayer extends FakePlayer {
    sources: Source[] = [];
    failure: { code: number } | null = null;
    options_ = { autoplay: false };
    looping = false;
    one() {}
    src(source: Source) {
        this.sources.push(source);
        if (source.goonhubStart !== undefined) middleware?.(this).setSource(source, () => {});
    }
    loop(on: boolean) {
        this.looping = on;
    }
    error(value?: null) {
        if (value === null) this.failure = null;
        return this.failure;
    }
    playbackRate() {
        return 1;
    }
    videoWidth() {
        return 100;
    }
    hasStarted() {
        return true;
    }
    scrubbing() {
        return false;
    }
}

let heads: string[] = [];
let answer: (url: string) => Promise<number> | number = () => 200;
const startOf = (url: string) => Number(new URLSearchParams(url.split('?')[1]).get('start') ?? 0);

let use: typeof useTranscodePlayback;
let restore: () => void;
beforeAll(async () => {
    // Without Media Source Extensions the element loads each stream itself
    const videojs = {
        use: (_: string, factory: typeof middleware) => (middleware = factory),
        time: {},
    };
    mock.module('video.js', () => ({ default: videojs }));
    mock.module('~/utils/mseConversion', () => ({ MseSession: class {}, mseAvailable: () => false }));
    restore = stubGlobals({
        ...vueGlobals(),
        ...playbackPlan,
        browserPlaysHevc: () => false,
        document: { addEventListener() {}, removeEventListener() {} },
        fetch: async (url: string) => {
            heads.push(url);
            const status = await answer(url);
            return { status, headers: new Headers({ 'X-Transcode-Start': String(startOf(url)) }) };
        },
    });
    use = (await import('../app/composables/useTranscodePlayback')).useTranscodePlayback;
});
afterAll(() => restore());

let playback: ScenePlayback;
let player: ConvertingPlayer;
let conversion: ReturnType<typeof useTranscodePlayback>;

beforeEach(() => {
    heads = [];
    answer = () => 200;
    playback = { mode: 'transcode', transcode_enabled: true } as ScenePlayback;
    player = new ConvertingPlayer();
    conversion = mountComposable(() =>
        use(shallowRef(player) as unknown as Parameters<typeof useTranscodePlayback>[0], {
            playback: () => playback,
            transcodeUrl: () => '/transcode',
            duration: () => 1000,
            loop: () => false,
        }),
    ).result;
    conversion.attach();
});

const starts = () => player.sources.map((s) => s.goonhubStart);
const fail = (code: number) => {
    player.failure = { code };
    return conversion.handleError();
};

describe('conversion of the main player', () => {
    test('a file the browser plays is left to the element', () => {
        playback = { mode: 'direct', transcode_enabled: true } as ScenePlayback;
        conversion.load('/stream', 0, true);
        expect(conversion.mode.value).toBe('direct');
        expect(player.sources).toEqual([{ type: 'video/mp4', src: '/stream' }]);
        expect(fail(2)).toBe(false);
    });

    test('starts at the position asked; the last load wins', async () => {
        const first = deferred<number>();
        answer = (url) => (startOf(url) === 40 ? first.promise : 200);
        conversion.init(40, true);
        conversion.load('/stream', 80, true);
        await settle();
        first.resolve(200);
        await settle();
        expect(starts()).toEqual([80]);
        expect(conversion.active.value).toBe(true);
    });

    test('no slot, or conversion off: a notice, and the retry starts where it was', async () => {
        answer = () => 503;
        conversion.init(40, true);
        await settle();
        expect(conversion.notice.value).toEqual({ kind: 'limit' });
        answer = () => 200;
        conversion.retry();
        await settle();
        expect(conversion.notice.value).toBeNull();
        expect(starts()).toEqual([40]);
        answer = () => 403;
        conversion.load('/stream', 0, true);
        await settle();
        expect(conversion.notice.value?.kind).toBe('disabled');
        expect(conversion.mode.value).toBeNull();
    });

    test('a file the browser cannot decode is converted from where it was', async () => {
        playback = { mode: 'direct', transcode_enabled: true } as ScenePlayback;
        conversion.load('/stream', 0, true);
        player.playTo(12);
        expect(fail(3)).toBe(true);
        await settle();
        expect(player.failure).toBeNull();
        expect(conversion.mode.value).toBe('transcode');
        expect(starts().at(-1)).toBe(12);
    });

    test('a failure looked into late does not undo a newer seek or scene', async () => {
        conversion.init(0, true);
        await settle();
        player.playTo(30);
        const late = deferred<number>();
        answer = () => late.promise;
        fail(2);
        answer = () => 200;
        conversion.load('/stream', 500, true);
        await settle();
        late.resolve(200);
        await settle();
        expect(starts()).toEqual([0, 500]);
        expect(conversion.notice.value).toBeNull();
        // Nor touch a player that is gone
        const gone = deferred<number>();
        answer = () => gone.promise;
        fail(2);
        conversion.detach();
        gone.resolve(503);
        await settle();
        expect(conversion.notice.value).toBeNull();
    });

    test('a broken remux is encoded again; a broken stream starts again once', async () => {
        playback = { mode: 'remux', transcode_enabled: true } as ScenePlayback;
        conversion.init(0, true);
        await settle();
        player.playTo(30);
        expect(fail(2)).toBe(true);
        await settle();
        expect(conversion.mode.value).toBe('transcode');
        expect(starts()).toEqual([0, 30]);
        fail(2);
        await settle();
        expect(starts()).toEqual([0, 30, 30]);
        fail(2);
        await settle();
        expect(conversion.notice.value).toEqual({ kind: 'failed' });
    });
});
