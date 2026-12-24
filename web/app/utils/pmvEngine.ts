// The PMV player (docs/PMV.md "Playback"): the music is the clock, a few video elements load
// and seek the next excerpts ahead, and the one on screen changes on the beat. When an excerpt
// is not ready, the previous picture stays and the delay is counted. No Vue here: the elements
// are given, so that the engine is tested with simulated ones (web/tests/pmvEngine.test.ts).
import type { PmvCut } from '~/types/pmv';
import type { PmvSource } from './pmvSources';
import { cutIndexAt } from './pmvTimeline';
import {
    PmvClock,
    correctionRate,
    cutKey,
    planSlots,
    prerollTarget,
    type PmvSlotView,
} from './pmvSchedule';

export type PmvVideoElement = Pick<
    HTMLVideoElement,
    | 'currentTime'
    | 'readyState'
    | 'seeking'
    | 'paused'
    | 'muted'
    | 'volume'
    | 'playbackRate'
    | 'style'
    | 'play'
    | 'pause'
    | 'addEventListener'
    | 'removeEventListener'
>;
export type PmvAudioElement = Pick<
    HTMLAudioElement,
    'currentTime' | 'paused' | 'ended' | 'volume' | 'muted' | 'play' | 'pause'
>;

/** Loads a cut in a video element (utils/pmvSources.ts). */
export interface PmvLoader {
    needsConversion: (cut: PmvCut) => boolean;
    /** The source for a cut, reusing the one of the same scene when it can. */
    open: (
        video: PmvVideoElement,
        cut: PmvCut,
        at: number,
        previous: PmvSource | null,
    ) => PmvSource;
    /** The element could not play the source: whether another way of playing it remains. */
    recover: (cut: PmvCut, source: PmvSource) => boolean;
}

export interface PmvEngineStats {
    /** Cuts shown */
    shown: number;
    /** Cuts shown after their beat, and the total and longest delay (ms) */
    late: number;
    lateMs: number;
    worstMs: number;
    /** Cuts never shown: their excerpt was not ready before the next one */
    missed: number;
}

export interface PmvEngineHooks {
    /** A cut appears on screen (delay in ms after its beat) */
    onShow?: (cut: PmvCut, slot: number, delay: number) => void;
    onMissed?: (cut: PmvCut) => void;
    /** Playback refused by the browser until the user acts */
    onBlocked?: () => void;
    onEnded?: () => void;
}

interface Slot {
    /** cutKey of what it holds or loads ('' = nothing) */
    key: string;
    scene: number;
    video: PmvVideoElement;
    cut: PmvCut | null;
    source: PmvSource | null;
    /** Seconds of video loaded before the in-point */
    lead: number;
    /** Started early, before its cut */
    rolling: boolean;
}

export interface PmvEngineOptions {
    audio: PmvAudioElement;
    videos: PmvVideoElement[];
    loader: PmvLoader;
    maxConversions: number;
    /** Volumes (0 to 1) at a position of the music */
    volumes: (t: number) => { music: number; original: number };
    /** Shown picture minus heard sound, seconds: moves the cuts for a late sound output */
    offset?: () => number;
    hooks?: PmvEngineHooks;
    now?: () => number;
}

/** A frame can always be this late (seconds) without counting. */
const LATE_TOLERANCE = 0.05;
const PLAN_EVERY_MS = 80;
/** A refused conversion is asked again after this. */
const BUSY_RETRY_MS = 1000;

export class PmvEngine {
    private readonly slots: Slot[];
    private readonly clock = new PmvClock();
    private readonly now: () => number;
    private cuts: PmvCut[] = [];
    private readonly failed = new Set<string>();
    /** Cuts waiting for a conversion slot of the server: not asked again before a time */
    private readonly busy = new Map<string, number>();
    private shown = -1;
    /** Cut the music is in, and whether its picture is on screen */
    private index = -1;
    private pending = false;
    /** After a start or a jump, the first picture is not late */
    private grace = true;
    private plannedAt = -Infinity;
    private listeners: (() => void)[] = [];
    private destroyed = false;
    stats: PmvEngineStats = { shown: 0, late: 0, lateMs: 0, worstMs: 0, missed: 0 };

    constructor(private readonly o: PmvEngineOptions) {
        this.now = o.now ?? (() => performance.now());
        this.slots = o.videos.map((video) => ({
            video,
            key: '',
            scene: 0,
            cut: null,
            source: null,
            lead: 0,
            rolling: false,
        }));
        this.slots.forEach((slot) => {
            slot.video.muted = true;
            slot.video.style.opacity = '0';
            const onError = () => this.sourceFailed(slot);
            slot.video.addEventListener('error', onError);
            this.listeners.push(() => slot.video.removeEventListener('error', onError));
        });
    }

    /** Position of the picture in the music. */
    private position(): number {
        return Math.max(0, this.o.audio.currentTime + (this.o.offset?.() ?? 0));
    }

    /** Replaces the edit, without stopping. Elements holding a cut that changed load again. */
    setCuts(cuts: PmvCut[]) {
        this.cuts = cuts;
        this.failed.clear();
        // A cut can keep its excerpt and change place
        const byKey = new Map(cuts.map((c) => [cutKey(c), c]));
        for (const s of this.slots) s.cut = byKey.get(s.key) ?? s.cut;
        this.index = -1;
        this.grace = true;
        this.plannedAt = -Infinity;
    }

    get currentCut(): PmvCut | undefined {
        return this.cuts[this.index];
    }

    /** The cut on screen (the previous one while the current one is late). */
    get shownCut(): PmvCut | null {
        return this.slots[this.shown]?.cut ?? null;
    }

    get shownSlot(): number {
        return this.shown;
    }

    resetStats() {
        this.stats = { shown: 0, late: 0, lateMs: 0, worstMs: 0, missed: 0 };
    }

    /** Whether the picture at the current position can be shown. */
    ready(): boolean {
        const cut = this.cuts[cutIndexAt(this.cuts, this.position())];
        if (!cut || this.failed.has(cutKey(cut))) return true;
        const slot = this.slots.find((s) => s.key === cutKey(cut));
        return !!slot && this.isReady(slot);
    }

    /**
     * Starts or resumes: waits for the first picture (at most `patience` ms), then the music.
     * Returns false when the browser refused to play.
     */
    async play(patience = 5000): Promise<boolean> {
        this.jumped();
        const until = this.now() + patience;
        while (!this.destroyed && !this.ready() && this.now() < until) {
            this.tick();
            await new Promise((resolve) => setTimeout(resolve, 30));
        }
        if (this.destroyed) return false;
        try {
            await this.o.audio.play();
        } catch (err) {
            if ((err as { name?: string } | null)?.name === 'NotAllowedError')
                this.o.hooks?.onBlocked?.();
            return false;
        }
        this.tick();
        return true;
    }

    pause() {
        this.o.audio.pause();
        for (const s of this.slots) if (!s.video.paused) s.video.pause();
    }

    seek(t: number) {
        this.o.audio.currentTime = t;
        this.jumped();
        this.tick();
    }

    private jumped() {
        this.clock.reset(this.position(), this.now());
        this.index = -1;
        this.grace = true;
        this.plannedAt = -Infinity;
    }

    /**
     * Unlocks the elements from a user gesture: some phones only let an element play later if
     * it was asked to play once during a gesture.
     */
    prime() {
        const { audio } = this.o;
        if (audio.paused) {
            audio.muted = true;
            audio.play().catch(() => {});
            audio.pause();
            audio.muted = false;
        }
        for (const s of this.slots) {
            if (!s.video.paused) continue;
            s.video.play().catch(() => {});
            if (s !== this.slots[this.shown]) s.video.pause();
        }
    }

    destroy() {
        this.destroyed = true;
        this.listeners.forEach((off) => off());
        for (const s of this.slots) {
            s.video.pause();
            s.source?.close();
            s.source = null;
        }
        this.o.audio.pause();
    }

    private isReady(slot: Slot): boolean {
        return !!slot.source?.ready() && slot.video.readyState >= 2 && !slot.video.seeking;
    }

    private sourceFailed(slot: Slot) {
        const { cut, source } = slot;
        if (!cut || !source || this.destroyed) return;
        if (!this.o.loader.recover(cut, source)) this.failed.add(cutKey(cut));
        this.release(slot);
    }

    private release(slot: Slot) {
        slot.source?.close();
        Object.assign(slot, { source: null, key: '', scene: 0, rolling: false });
        if (slot === this.slots[this.shown]) this.pending = true;
        this.plannedAt = -Infinity;
    }

    /** One animation frame. Returns the position of the picture in the music. */
    tick(): number {
        const now = this.now();
        const running = !this.o.audio.paused;
        const { time, jumped } = this.clock.tick(this.position(), now, running);
        if (jumped) this.grace = true;
        if (!this.cuts.length) return time;

        const index = cutIndexAt(this.cuts, time);
        if (index !== this.index) this.enter(index);
        if (this.pending) this.tryShow(time);
        this.roll(time, running);
        this.follow(time, running);
        this.mix(time);

        if (now - this.plannedAt >= PLAN_EVERY_MS) {
            this.plannedAt = now;
            this.plan(time);
        }
        if (this.o.audio.ended) {
            this.pause();
            this.o.hooks?.onEnded?.();
        }
        return time;
    }

    private enter(index: number) {
        const from = this.index;
        if (this.pending && !this.grace) {
            for (let i = from; i < index; i++) this.miss(this.cuts[i]);
        } else if (from >= 0 && !this.grace) {
            for (let i = from + 1; i < index; i++) this.miss(this.cuts[i]);
        }
        this.index = index;
        const cut = this.cuts[index] as PmvCut;
        this.pending = this.slots[this.shown]?.key !== cutKey(cut);
        this.plannedAt = -Infinity;
    }

    private miss(cut: PmvCut | undefined) {
        if (!cut) return;
        this.stats.missed++;
        this.o.hooks?.onMissed?.(cut);
    }

    private tryShow(time: number) {
        const cut = this.cuts[this.index] as PmvCut;
        const i = this.slots.findIndex((s) => s.key === cutKey(cut));
        const slot = this.slots[i];
        if (!slot || !this.isReady(slot)) return;
        const delay = Math.max(0, time - cut.start);
        const previous = this.slots[this.shown];
        slot.video.style.opacity = '1';
        if (previous && previous !== slot) {
            previous.video.style.opacity = '0';
            previous.video.muted = true;
            previous.video.pause();
            previous.source?.rest();
        }
        this.shown = i;
        this.pending = false;
        this.stats.shown++;
        const late = !this.grace && delay > LATE_TOLERANCE;
        if (late) {
            this.stats.late++;
            this.stats.lateMs += delay * 1000;
            this.stats.worstMs = Math.max(this.stats.worstMs, delay * 1000);
        }
        this.grace = false;
        this.o.hooks?.onShow?.(cut, i, late ? delay * 1000 : 0);
    }

    /** Starts the elements whose cut is about to come. */
    private roll(time: number, running: boolean) {
        if (!running) return;
        for (const s of this.slots) {
            if (!s.cut || s.rolling || s === this.slots[this.shown] || !this.isReady(s)) continue;
            if (time < s.cut.start - s.lead || time >= s.cut.end) continue;
            s.rolling = true;
            this.start(s);
        }
    }

    private start(slot: Slot) {
        slot.video.play().catch((err: unknown) => {
            if ((err as { name?: string } | null)?.name !== 'NotAllowedError') return;
            if (!slot.video.muted) {
                // Sound refused: the picture alone goes on
                slot.video.muted = true;
                slot.video.play().catch(() => this.o.hooks?.onBlocked?.());
            } else this.o.hooks?.onBlocked?.();
        });
    }

    /** Keeps the picture on screen in step with the music. */
    private follow(time: number, running: boolean) {
        const slot = this.slots[this.shown];
        if (!slot?.cut || !slot.source) return;
        if (!running) {
            if (!slot.video.paused) slot.video.pause();
            return;
        }
        if (slot.video.paused) this.start(slot);
        if (this.pending) return;
        const expected = slot.cut.src_in + (time - slot.cut.start);
        const gap = slot.source.sceneTime() - expected;
        // Shown late: it goes on from its in-point rather than skipping its beginning
        const rate = Math.abs(gap) > 0.6 ? 1 : correctionRate(gap);
        if (slot.video.playbackRate !== rate) slot.video.playbackRate = rate;
    }

    private mix(time: number) {
        const { music, original } = this.o.volumes(time);
        const { audio } = this.o;
        if (Math.abs(audio.volume - music) > 0.005) audio.volume = music;
        // iOS ignores the volumes, not the mute
        const silent = music <= 0;
        if (audio.muted !== silent) audio.muted = silent;
        const video = this.slots[this.shown]?.video;
        if (!video) return;
        const muted = original <= 0;
        if (video.muted !== muted) video.muted = muted;
        if (!muted && Math.abs(video.volume - original) > 0.005) video.volume = original;
    }

    /**
     * Where to load a cut: a little before its in-point, or where it should be already after
     * a start or a jump. A cut that is late begins at its in-point.
     */
    private entryPoint(cut: PmvCut, time: number): number {
        const { at, lead } = prerollTarget(cut);
        const ahead = cut.start - time;
        if (ahead >= lead) return at;
        return ahead > 0 || this.grace ? Math.max(0, cut.src_in - ahead) : cut.src_in;
    }

    private plan(time: number) {
        const now = this.now();
        for (const s of this.slots) {
            const failure = s.source?.failure();
            if (failure === 'broken') this.sourceFailed(s);
            else if (failure === 'busy') {
                this.busy.set(s.key, now + BUSY_RETRY_MS);
                this.release(s);
            }
        }
        const views: PmvSlotView[] = this.slots.map((s) => ({
            key: s.key,
            scene: s.scene,
            converting: s.source?.converting() ?? false,
        }));
        const loads = planSlots({
            slots: views,
            shown: this.shown,
            cuts: this.cuts,
            index: Math.max(0, this.index),
            time,
            needsConversion: this.o.loader.needsConversion,
            maxConversions: this.o.maxConversions,
            failed: (cut) =>
                this.failed.has(cutKey(cut)) || (this.busy.get(cutKey(cut)) ?? 0) > now,
        });
        for (const { slot: i, cut } of loads) {
            const slot = this.slots[i] as Slot;
            if (!slot.video.paused) slot.video.pause();
            slot.video.playbackRate = 1;
            const at = this.entryPoint(cut, time);
            const source = this.o.loader.open(slot.video, cut, at, slot.source);
            Object.assign(slot, {
                source,
                cut,
                key: cutKey(cut),
                scene: cut.scene_id,
                lead: cut.src_in - at,
                rolling: false,
            });
        }
        for (const s of this.slots) if (s.cut) s.source?.tend(s.cut);
    }
}
