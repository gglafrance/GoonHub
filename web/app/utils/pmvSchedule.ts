// What the video elements of the PMV player load ahead (docs/PMV.md "Playback"). Pure
// functions, tested in web/tests/pmvSchedule.test.ts.
import type { PmvCut } from '~/types/pmv';

/** Seconds of video started before the cut, so that the picture already moves when shown. */
export const PMV_PREROLL = 0.25;
/** Cuts further than this (seconds) are not loaded yet. */
export const PMV_HORIZON = 20;

/** Identity of what a slot must show: a change of the excerpt changes it. */
export const cutKey = (c: PmvCut) => `${c.id}:${c.scene_id}:${c.src_in}`;

/** Where the source must be when it is ready: a little before the in-point. */
export function prerollTarget(cut: PmvCut): { at: number; lead: number } {
    const at = Math.max(0, cut.src_in - PMV_PREROLL);
    return { at, lead: cut.src_in - at };
}

/** A video element of the player. */
export interface PmvSlotView {
    /** cutKey of what it holds or loads ('' = nothing) */
    key: string;
    scene: number;
    /** It uses a conversion of the server */
    converting: boolean;
}

export interface PmvPlanInput {
    slots: PmvSlotView[];
    /** Slot on screen (-1: none): never reused while it is there */
    shown: number;
    cuts: PmvCut[];
    /** Cut playing now */
    index: number;
    /** Position in the music */
    time: number;
    needsConversion: (cut: PmvCut) => boolean;
    maxConversions: number;
    /** Cuts whose source failed: not tried again */
    failed: (cut: PmvCut) => boolean;
}

/**
 * The slots to load now, and with which cut: the current cut if nothing holds it, then the
 * next ones in order. A slot already on the same scene is preferred (a seek is faster than a
 * load); the conversions stay under the limit of the server.
 */
export function planSlots(input: PmvPlanInput): { slot: number; cut: PmvCut }[] {
    const { slots, shown, cuts } = input;
    const free = new Set(slots.keys());
    if (shown >= 0) free.delete(shown);

    const wanted: PmvCut[] = [];
    let room = free.size;
    for (let i = input.index; i < cuts.length && room > 0; i++) {
        const cut = cuts[i] as PmvCut;
        if (i > input.index && cut.start - input.time > PMV_HORIZON) break;
        if (input.failed(cut)) continue;
        if (slots[shown]?.key === cutKey(cut)) continue;
        wanted.push(cut);
        room--;
    }

    const missing: PmvCut[] = [];
    let conversions = slots[shown]?.converting ? 1 : 0;
    for (const cut of wanted) {
        const held = [...free].find((i) => slots[i]?.key === cutKey(cut));
        if (held === undefined) {
            missing.push(cut);
            continue;
        }
        free.delete(held);
        if (slots[held]?.converting) conversions++;
    }

    const out: { slot: number; cut: PmvCut }[] = [];
    for (const cut of missing) {
        const convert = input.needsConversion(cut);
        if (convert && conversions >= input.maxConversions) continue;
        const candidates = [...free];
        const slot =
            candidates.find((i) => slots[i]?.scene === cut.scene_id && slots[i]?.key !== '') ??
            candidates.find((i) => slots[i]?.key === '') ??
            // An element already converting leaves its place to the next conversion
            (convert ? candidates.find((i) => slots[i]?.converting) : undefined) ??
            candidates.find((i) => !slots[i]?.converting) ??
            candidates[0];
        if (slot === undefined) break;
        free.delete(slot);
        if (convert) conversions++;
        out.push({ slot, cut });
    }
    return out;
}

/** How many video elements to use: fewer on phones and under the stream limit per address. */
export function slotCount(opts: { phone: boolean; maxStreams: number; light: boolean }): number {
    const most = opts.phone ? 3 : opts.light ? 4 : 5;
    // One stream stays free for the rest of the application
    return opts.maxStreams > 0 ? Math.max(2, Math.min(most, opts.maxStreams - 1)) : most;
}

/**
 * The position in the music, smooth between the updates of the audio element: it advances
 * with the page clock and is pulled towards the position the element gives.
 */
export class PmvClock {
    private value = 0;
    private at = 0;

    reset(position: number, now: number) {
        this.value = position;
        this.at = now;
    }

    /** now in milliseconds, position in seconds. jumped: the position moved by itself. */
    tick(position: number, now: number, running: boolean): { time: number; jumped: boolean } {
        const elapsed = Math.max(0, now - this.at) / 1000;
        this.at = now;
        const expected = this.value + (running ? elapsed : 0);
        const gap = position - expected;
        const jumped = Math.abs(gap) > 0.5 || elapsed > 1;
        if (!running || jumped || Math.abs(gap) > 0.12) this.value = position;
        // Never backwards: a late correction only slows the clock
        else this.value = Math.max(this.value, expected + gap * 0.1);
        return { time: this.value, jumped };
    }
}

/** Playback rate that brings a video back to where it should be (gap: ahead by, seconds). */
export function correctionRate(gap: number): number {
    if (Math.abs(gap) < 0.04) return 1;
    return Math.min(1.1, Math.max(0.9, 1 - gap * 0.5));
}
