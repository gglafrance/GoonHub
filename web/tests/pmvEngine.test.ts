import { describe, expect, test } from 'bun:test';
import { PmvEngine, type PmvLoader, type PmvVideoElement } from '../app/utils/pmvEngine';
import type { PmvSource } from '../app/utils/pmvSources';
import type { PmvCut } from '../app/types/pmv';

// A simulated page: a clock moved by hand, a music, and video elements whose loads and seeks
// take a given time.
let nowMs = 0;

class FakeVideo {
    time = 0;
    rate = 1;
    readyAt = Infinity;
    paused = true;
    muted = false;
    volume = 1;
    style = { opacity: '' };
    loads = 0;
    onerror: (() => void) | null = null;
    private last = 0;
    sync() {
        if (!this.paused && this.readyState >= 2)
            this.time += ((nowMs - this.last) / 1000) * this.rate;
        this.last = nowMs;
    }
    get currentTime() {
        this.sync();
        return this.time;
    }
    get playbackRate() {
        return this.rate;
    }
    set playbackRate(v: number) {
        this.sync();
        this.rate = v;
    }
    get readyState() {
        return nowMs >= this.readyAt ? 4 : 0;
    }
    get seeking() {
        return nowMs < this.readyAt;
    }
    goTo(t: number, delay: number) {
        this.sync();
        this.time = t;
        this.readyAt = nowMs + delay;
        this.loads++;
    }
    play() {
        this.sync();
        this.paused = false;
        return Promise.resolve();
    }
    pause() {
        this.sync();
        this.paused = true;
    }
    addEventListener(_: string, fn: () => void) {
        this.onerror = fn;
    }
    removeEventListener() {
        this.onerror = null;
    }
}

class FakeAudio {
    base = 0;
    since = 0;
    paused = true;
    ended = false;
    volume = 1;
    muted = false;
    refuse = false;
    get currentTime() {
        return this.base + (this.paused ? 0 : (nowMs - this.since) / 1000);
    }
    set currentTime(t: number) {
        this.base = t;
        this.since = nowMs;
    }
    play() {
        if (this.refuse)
            return Promise.reject(Object.assign(new Error('no'), { name: 'NotAllowedError' }));
        this.since = nowMs;
        this.paused = false;
        return Promise.resolve();
    }
    pause() {
        this.base = this.currentTime;
        this.paused = true;
    }
}

const beat = (n: number, length = 0.5): PmvCut[] =>
    Array.from({ length: n }, (_, i) => ({
        id: `c${i}`,
        scene_id: i + 1,
        src_in: 20 + i,
        src_out: 20 + i + length,
        start: i * length,
        end: (i + 1) * length,
    }));

interface Setup {
    cuts: PmvCut[];
    slots?: number;
    loadMs?: (cut: PmvCut) => number;
    convert?: (cut: PmvCut) => boolean;
    maxConversions?: number;
    original?: number;
    music?: number;
    busyUntil?: number;
}

function setup(s: Setup) {
    nowMs = 0;
    const audio = new FakeAudio();
    const videos = Array.from({ length: s.slots ?? 4 }, () => new FakeVideo());
    const shown: string[] = [];
    const missed: string[] = [];
    let blocked = 0;
    let ended = 0;
    let most = 0;
    const active = new Set<PmvSource>();
    const loader: PmvLoader = {
        needsConversion: (c) => s.convert?.(c) ?? false,
        recover: () => false,
        open: (element, cut, at, previous) => {
            previous?.close();
            const video = element as unknown as FakeVideo;
            const busy = nowMs < (s.busyUntil ?? 0);
            video.goTo(at, busy ? Infinity : (s.loadMs?.(cut) ?? 200));
            const source: PmvSource = {
                kind: 'direct',
                scene: cut.scene_id,
                ready: () => true,
                sceneTime: () => video.currentTime,
                move: () => false,
                converting: () => loader.needsConversion(cut),
                failure: () => (busy ? 'busy' : null),
                rest: () => active.delete(source),
                tend: () => {},
                close: () => active.delete(source),
            };
            if (loader.needsConversion(cut)) {
                active.add(source);
                most = Math.max(most, active.size);
            }
            return source;
        },
    };
    const engine = new PmvEngine({
        audio,
        videos: videos as unknown as PmvVideoElement[],
        loader,
        maxConversions: s.maxConversions ?? 2,
        volumes: () => ({ music: s.music ?? 0.8, original: s.original ?? 0 }),
        now: () => nowMs,
        hooks: {
            onShow: (c) => shown.push(c.id),
            onMissed: (c) => missed.push(c.id),
            onBlocked: () => blocked++,
            onEnded: () => ended++,
        },
    });
    engine.setCuts(s.cuts);
    /** Runs the frames of `ms` milliseconds, 60 per second. */
    const run = (ms: number, each?: () => void) => {
        for (const until = nowMs + ms; nowMs < until; ) {
            nowMs += 1000 / 60;
            engine.tick();
            each?.();
        }
    };
    const start = async () => {
        run(600);
        expect(engine.ready()).toBe(true);
        await engine.play();
    };
    const visible = () => videos.filter((v) => v.style.opacity === '1');
    return {
        audio,
        videos,
        engine,
        shown,
        missed,
        run,
        start,
        visible,
        counts: () => ({ blocked, ended, most }),
    };
}

describe('PMV engine', () => {
    test('a music at zero is muted: phones ignore the volume', async () => {
        const p = setup({ cuts: beat(4), music: 0 });
        await p.start();
        p.run(100);
        expect(p.audio.muted).toBe(true);
        const q = setup({ cuts: beat(4) });
        await q.start();
        q.run(100);
        expect(q.audio.muted).toBe(false);
    });

    test('shows every cut on its beat, from the right place, one picture at a time', async () => {
        const cuts = beat(20);
        const p = setup({ cuts });
        await p.start();
        p.run(9900, () => {
            expect(p.visible()).toHaveLength(1);
            const cut = p.engine.shownCut as PmvCut;
            const expected = cut.src_in + p.audio.currentTime - cut.start;
            expect(Math.abs((p.visible()[0] as FakeVideo).currentTime - expected)).toBeLessThan(
                0.05,
            );
        });
        expect(p.shown).toEqual(cuts.map((c) => c.id));
        expect(p.engine.stats).toEqual({ shown: 20, late: 0, lateMs: 0, worstMs: 0, missed: 0 });
        expect(p.audio.volume).toBe(0.8);
        expect(p.videos.every((v) => v.muted)).toBe(true);
    });

    test('a late excerpt: the previous picture stays, the delay is counted', async () => {
        const cuts = beat(8, 1);
        const p = setup({ cuts, slots: 3, loadMs: (c) => (c.id === 'c4' ? 2400 : 100) });
        await p.start();
        p.run(4200);
        // c4 loads since c2 was shown (2 s): expected at 4 s, ready at about 4.4 s
        expect(p.engine.shownCut?.id).toBe('c3');
        expect(p.visible()).toHaveLength(1);
        p.run(3700);
        expect(p.engine.stats.late).toBe(1);
        expect(p.engine.stats.missed).toBe(0);
        expect(p.engine.stats.worstMs).toBeGreaterThan(300);
        expect(p.engine.stats.worstMs).toBeLessThan(600);
        expect(p.shown).toEqual(cuts.map((c) => c.id));
    });

    test('an excerpt never ready is missed, the others go on', async () => {
        const p = setup({ cuts: beat(10, 1), loadMs: (c) => (c.id === 'c5' ? Infinity : 100) });
        await p.start();
        p.run(9900);
        expect(p.missed).toEqual(['c5']);
        expect(p.engine.stats).toMatchObject({ shown: 9, missed: 1, late: 0 });
    });

    test('a jump is not a delay, and changes the picture', async () => {
        const p = setup({ cuts: beat(40, 1) });
        await p.start();
        p.run(1500);
        p.engine.seek(30.5);
        p.run(1000);
        expect(p.engine.shownCut?.id).toBe('c31');
        p.engine.seek(3.2);
        p.run(600);
        expect(p.engine.shownCut?.id).toBe('c3');
        expect(p.engine.stats).toMatchObject({ late: 0, missed: 0 });
    });

    test('a hidden page (no frames) does not count its cuts as missed', async () => {
        const p = setup({ cuts: beat(40) });
        await p.start();
        p.run(1000);
        nowMs += 8000;
        p.run(1000);
        expect(p.engine.stats.missed).toBe(0);
        expect(p.engine.currentCut?.id).toBe('c20');
    });

    test('conversions stay under the limit and a refused one is asked again', async () => {
        const p = setup({
            cuts: beat(12, 1),
            convert: () => true,
            maxConversions: 2,
            busyUntil: 1500,
        });
        p.run(1200);
        expect(p.engine.ready()).toBe(false);
        p.run(2500);
        expect(p.engine.ready()).toBe(true);
        await p.engine.play();
        p.run(5000);
        expect(p.counts().most).toBeLessThanOrEqual(3);
        expect(p.engine.stats.missed).toBe(0);
    });

    test('a source that fails for good is skipped', async () => {
        const p = setup({ cuts: beat(6, 1) });
        await p.start();
        // The element loading c2 cannot decode its file
        const slot = p.videos.findIndex((v) => v.time < 22 && v.time > 21.5);
        p.videos[slot]?.onerror?.();
        p.run(5900);
        expect(p.missed).toEqual(['c2']);
        expect(p.engine.stats.shown).toBe(5);
    });

    test('editing while it plays: what did not change stays loaded', async () => {
        const cuts = beat(10, 1);
        const p = setup({ cuts });
        await p.start();
        p.run(300);
        const loads = p.videos.map((v) => v.loads);
        // c0 lasts longer, c1 starts later with the same in-point
        const next = cuts.map((c, i) =>
            i === 0 ? { ...c, end: 1.5 } : i === 1 ? { ...c, start: 1.5 } : c,
        );
        p.engine.setCuts(next);
        p.run(200);
        expect(p.videos.map((v) => v.loads)).toEqual(loads);
        p.run(700);
        expect(p.engine.shownCut?.id).toBe('c0');
        p.run(500);
        expect(p.engine.shownCut?.id).toBe('c1');
    });

    test('original sound on the picture shown only; pause, refusal and end', async () => {
        const p = setup({ cuts: beat(4, 1), original: 0.5 });
        await p.start();
        p.run(1500);
        expect(p.videos.filter((v) => !v.muted)).toEqual(p.visible());
        expect(p.visible()[0]?.volume).toBe(0.5);
        p.engine.pause();
        expect(p.audio.paused && p.videos.every((v) => v.paused)).toBe(true);
        p.audio.refuse = true;
        expect(await p.engine.play()).toBe(false);
        expect(p.counts().blocked).toBe(1);
        p.audio.ended = true;
        p.run(20);
        expect(p.counts().ended).toBeGreaterThan(0);
        p.engine.destroy();
    });
});
