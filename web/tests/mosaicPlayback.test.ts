import { afterAll, beforeAll, beforeEach, describe, expect, test } from 'bun:test';
import { shallowRef } from 'vue';
import { useMosaicPlayback } from '../app/composables/useMosaicPlayback';
import type { ScenePlayback } from '../app/types/scene';
import * as mosaic from '../app/utils/mosaic';
import * as playbackPlan from '../app/utils/playbackPlan';
import { deferred, mountComposable, settle, stubGlobals, vueGlobals } from './helpers/composable';

/** A <video> that only remembers what it was asked. */
class FakeVideo {
    private handlers = new Map<string, () => void>();
    src = '';
    currentTime = 0;
    readyState = 0;
    videoWidth = 100;
    paused = true;
    loop = false;
    error: { code: number } | null = null;
    addEventListener(name: string, fn: () => void) {
        this.handlers.set(name, fn);
    }
    removeEventListener(name: string) {
        this.handlers.delete(name);
    }
    trigger(name: string) {
        this.handlers.get(name)?.();
    }
    getAttribute() {
        return this.src || null;
    }
    removeAttribute() {
        this.src = '';
    }
    load() {}
    play() {
        this.paused = false;
        this.trigger('play');
        return Promise.resolve();
    }
    pause() {
        if (this.paused) return;
        this.paused = true;
        this.trigger('pause');
    }
    fail(code: number) {
        this.error = { code };
        this.trigger('error');
    }
    playTo(time: number) {
        this.currentTime = time;
        this.trigger('timeupdate');
    }
}

// Answers of the HEAD requests on the conversion: at once, or held by the test
let heads: string[] = [];
let answer: (url: string) => Promise<number> | number = () => 200;

let restore: () => void;
beforeAll(() => {
    restore = stubGlobals({
        ...vueGlobals(),
        ...mosaic,
        ...playbackPlan,
        browserPlaysHevc: () => false,
        fetch: async (url: string) => {
            heads.push(url);
            const status = await answer(url);
            const start = new URLSearchParams(url.split('?')[1]).get('start') ?? '0';
            return { status, headers: new Headers({ 'X-Transcode-Start': start }) };
        },
    });
});
afterAll(() => restore());

const plan = (mode: string) => ({ mode, transcode_enabled: true }) as ScenePlayback;
let playback: ScenePlayback;
let scene: number;
let video: FakeVideo;
let tile: ReturnType<typeof useMosaicPlayback>;
let unmount: () => void;

beforeEach(() => {
    heads = [];
    answer = () => 200;
    playback = plan('transcode');
    scene = 1;
    video = new FakeVideo();
    const mounted = mountComposable(() =>
        useMosaicPlayback(shallowRef(video) as unknown as Parameters<typeof useMosaicPlayback>[0], {
            sceneId: () => scene,
            playback: () => playback,
            duration: () => 1000,
            range: () => null,
        }),
    );
    tile = mounted.result;
    unmount = mounted.unmount;
});

const startOf = (url: string) =>
    Number(new URLSearchParams(url.split('?')[1]).get('start') ?? 0);
const source = () => [video.src.split('/')[4], startOf(video.src)];

describe('playback of a tile', () => {
    test('the original plays from its element, at the start asked', () => {
        playback = plan('direct');
        tile.load(40, true);
        expect(tile.mode.value).toBe('direct');
        expect(video.src).toBe('/api/v1/scenes/1/stream');
        expect(video.loop).toBe(true);
        video.trigger('loadedmetadata');
        expect(video.currentTime).toBe(40);
    });

    test('a conversion starts at the position, its time is the one of the scene', async () => {
        tile.load(40, true);
        await settle();
        expect(source()).toEqual(['1', 40]);
        video.playTo(5);
        expect(tile.time.value).toBe(45);
    });

    test('a conversion without a slot, or turned off, is a notice', async () => {
        answer = () => 503;
        tile.load(0, true);
        await settle();
        expect(tile.notice.value).toEqual({ kind: 'limit' });
        expect(video.src).toBe('');
        answer = () => 403;
        tile.retry();
        await settle();
        expect(tile.notice.value?.kind).toBe('disabled');
        expect(tile.mode.value).toBeNull();
    });

    test('the last load wins', async () => {
        const first = deferred<number>();
        answer = (url) => (startOf(url) === 40 ? first.promise : 200);
        tile.load(40, true);
        tile.load(80, true);
        await settle();
        first.resolve(200);
        await settle();
        expect(source()).toEqual(['1', 80]);
    });

    test('a file the browser cannot decode is converted from where it was', async () => {
        playback = plan('direct');
        tile.load(0, true);
        video.playTo(12);
        video.fail(3);
        await settle();
        expect(tile.mode.value).toBe('transcode');
        expect(source()).toEqual(['1', 12]);
        expect(video.src).toContain('mode=transcode');
    });

    test('a broken conversion starts again once, then the failure is shown', async () => {
        tile.load(0, true);
        await settle();
        video.playTo(30);
        video.fail(2);
        await settle();
        expect(source()).toEqual(['1', 30]);
        video.fail(2);
        await settle();
        expect(tile.notice.value).toEqual({ kind: 'failed' });
    });

    test('a failure looked into late does not undo a newer seek or scene', async () => {
        tile.load(0, true);
        await settle();
        video.playTo(30);
        const late = deferred<number>();
        answer = () => late.promise;
        video.fail(2);
        answer = () => 200;
        scene = 2;
        tile.load(500, true);
        await settle();
        late.resolve(200);
        await settle();
        expect(source()).toEqual(['2', 500]);
        expect(tile.notice.value).toBeNull();
    });

    test('nothing plays any more once the tile is removed', async () => {
        tile.load(0, true);
        unmount();
        await settle();
        expect(video.src).toBe('');
        expect(video.paused).toBe(true);
    });
});
