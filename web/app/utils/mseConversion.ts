// Plays an on-the-fly conversion (fragmented MP4) through Media Source Extensions: the
// stream is fetched and appended by the page instead of loaded by the <video> element.
// The browser then seeks exactly (decoding from the keyframe before the position, which a
// remux has to start on) and inside the data already loaded without any reload, which the
// element can't do with a stream that has no byte ranges.

import { MAX_INIT_SEGMENT_BYTES, readMp4Init } from './mp4Codecs';

// Reading stops this far (seconds) ahead of the playhead, until it plays on
export const MSE_MAX_AHEAD_S = 60;
// A seek up to this far past the data being loaded waits for it instead of a new stream
export const MSE_WAIT_AHEAD_S = 10;
// What is kept behind the playhead when the browser runs out of buffer space
export const MSE_KEEP_BEHIND_S = 10;
// A stream ending this close to the end of the scene is complete
export const MSE_END_SLACK_S = 2;
// Gap between a position and the start of the data covering it that the browser jumps
// (the first video frame of a copied stream can come a frame or two after its start)
export const MSE_START_SLACK_S = 0.3;

export interface TimeRange {
    start: number;
    end: number;
}

interface TimeRangesLike {
    length: number;
    start: (i: number) => number;
    end: (i: number) => number;
}

export function toRanges(ranges: TimeRangesLike | null | undefined): TimeRange[] {
    const out: TimeRange[] = [];
    if (!ranges) return out;
    for (let i = 0; i < ranges.length; i++)
        out.push({ start: ranges.start(i), end: ranges.end(i) });
    return out;
}

/** The range holding time (a position just before a range counts as in it). */
export function rangeAt(ranges: TimeRange[], time: number): TimeRange | null {
    return ranges.find((r) => time >= r.start - MSE_START_SLACK_S && time < r.end) ?? null;
}

/** Where the data of the stream started at streamStart ends so far. */
export function streamEnd(ranges: TimeRange[], streamStart: number): number {
    return rangeAt(ranges, streamStart)?.end ?? streamStart;
}

/**
 * Whether playing from time needs no new stream: the position is in the loaded data (with
 * a bit of it ahead, or the end of the scene), or just ahead of the stream being loaded.
 */
export function positionCovered(
    ranges: TimeRange[],
    time: number,
    duration: number,
    stream: { start: number; end: number } | null,
): boolean {
    const range = rangeAt(ranges, time);
    if (
        range &&
        (range.end - time >= 1 || (duration > 0 && range.end >= duration - MSE_END_SLACK_S))
    ) {
        return true;
    }
    return (
        !!stream &&
        time >= stream.start - MSE_START_SLACK_S &&
        time <= stream.end + MSE_WAIT_AHEAD_S
    );
}

/** The part of the buffer to drop when it is full: what lies well behind the playhead. */
export function evictionRange(ranges: TimeRange[], time: number): TimeRange | null {
    const first = ranges[0];
    if (!first) return null;
    const end = time - MSE_KEEP_BEHIND_S;
    if (end - first.start >= 1) return { start: first.start, end };
    // Otherwise a range away from the playhead (behind it, or far ahead)
    const away = ranges.find((r) => r.end < time - 1 || r.start > time + MSE_MAX_AHEAD_S);
    return away ? { start: away.start, end: away.end } : null;
}

/** How a stream ended. */
export type MseStreamEnd =
    // fetched to the end of the scene, or replaced by another stream
    | { kind: 'complete' | 'aborted' }
    // the conversion stopped before the end of the scene (ffmpeg failed on the file)
    | { kind: 'early'; at: number }
    // the request failed: HTTP status, or 0 for a network error
    | { kind: 'failed'; status: number }
    // the browser can't play these codecs through MSE (or the stream is not an fMP4)
    | { kind: 'unsupported' }
    // the media source closed (playback error, source replaced)
    | { kind: 'closed' };

/** Whether this browser has Media Source Extensions. */
export function mseAvailable(): boolean {
    return typeof window !== 'undefined' && typeof window.MediaSource === 'function';
}

const sleep = (ms: number, signal: AbortSignal) =>
    new Promise<void>((resolve) => {
        const timer = setTimeout(resolve, ms);
        signal.addEventListener(
            'abort',
            () => {
                clearTimeout(timer);
                resolve();
            },
            { once: true },
        );
    });

function concat(a: Uint8Array, b: Uint8Array): Uint8Array {
    const out = new Uint8Array(a.length + b.length);
    out.set(a);
    out.set(b, a.length);
    return out;
}

class ClosedError extends Error {}

/**
 * One MediaSource attached to the player, fed by successive streams of the same conversion
 * (same codecs): each starts where the player seeks and is appended at its place in the
 * scene, so the buffered ranges, the time and the duration are those of the scene.
 */
export class MseSession {
    /** URL to load in the player (blob:) */
    readonly url: string;
    /** Conversion URL (without start) the session plays */
    readonly baseUrl: string;

    private readonly ms: MediaSource;
    private readonly opened: Promise<void>;
    private sb: SourceBuffer | null = null;
    private mime: string | null = null;
    private closed = false;
    private controller: AbortController | null = null;
    // stream being loaded: its start in the scene and the position it was loaded for
    private current: { start: number; target: number } | null = null;

    constructor(
        baseUrl: string,
        private readonly duration: number,
        private readonly playhead: () => number,
    ) {
        this.baseUrl = baseUrl;
        this.ms = new MediaSource();
        this.url = URL.createObjectURL(this.ms);
        this.opened = new Promise((resolve) => {
            this.ms.addEventListener(
                'sourceopen',
                () => {
                    URL.revokeObjectURL(this.url);
                    if (this.duration > 0 && Number.isNaN(this.ms.duration)) {
                        this.ms.duration = this.duration;
                    }
                    resolve();
                },
                { once: true },
            );
        });
        this.ms.addEventListener('sourceclose', () => {
            this.closed = true;
            this.controller?.abort();
        });
    }

    /** Resolves once the media source is attached to the element. */
    whenOpen(): Promise<void> {
        return this.opened;
    }

    /** Whether the session can still be fed (its media source did not close). */
    get usable(): boolean {
        return !this.closed;
    }

    /** Buffered ranges, in scene time. */
    ranges(): TimeRange[] {
        try {
            return toRanges(this.sb?.buffered);
        } catch {
            return [];
        }
    }

    /**
     * The stream being loaded: where it started and where its data ends so far (at least
     * the position it was loaded for, until the data gets there).
     */
    activeStream(): { start: number; end: number } | null {
        if (!this.current) return null;
        const { start, target } = this.current;
        return { start, end: Math.max(target, streamEnd(this.ranges(), start)) };
    }

    /** Whether playing from time needs no new stream. */
    covers(time: number): boolean {
        return positionCovered(this.ranges(), time, this.duration, this.activeStream());
    }

    /** Stops the stream being loaded (the data already appended stays). */
    stop(): void {
        this.controller?.abort();
        this.controller = null;
        this.current = null;
    }

    /** Stops everything; the player is about to load another source. */
    destroy(): void {
        this.stop();
        this.closed = true;
        URL.revokeObjectURL(this.url);
    }

    /**
     * Loads the stream at url, which starts at start in the scene (the start the server
     * gave, a keyframe for a remux) for the position target, replacing the stream being
     * loaded. Resolves when it ends; the data is appended as it comes, at most
     * MSE_MAX_AHEAD_S ahead of the playhead.
     */
    async stream(url: string, start: number, target = start): Promise<MseStreamEnd> {
        this.stop();
        if (this.closed) return { kind: 'closed' };
        const controller = new AbortController();
        const { signal } = controller;
        this.controller = controller;
        this.current = { start, target: Math.max(start, target) };
        try {
            await this.opened;
            if (signal.aborted) return { kind: 'aborted' };
            let res: Response;
            try {
                res = await fetch(url, { signal, credentials: 'same-origin', cache: 'no-store' });
            } catch {
                return signal.aborted ? { kind: 'aborted' } : { kind: 'failed', status: 0 };
            }
            if (!res.ok || !res.body) {
                res.body?.cancel().catch(() => {});
                return { kind: 'failed', status: res.status };
            }
            const reader = res.body.getReader();
            signal.addEventListener('abort', () => reader.cancel().catch(() => {}), { once: true });
            return await this.feed(reader, start, signal);
        } catch (err) {
            if (signal.aborted) return { kind: 'aborted' };
            if (err instanceof ClosedError || this.closed) return { kind: 'closed' };
            return { kind: 'failed', status: 0 };
        } finally {
            if (this.controller === controller) {
                this.controller = null;
                this.current = null;
            }
        }
    }

    private async feed(
        reader: ReadableStreamDefaultReader<Uint8Array>,
        start: number,
        signal: AbortSignal,
    ): Promise<MseStreamEnd> {
        let head: Uint8Array | null = new Uint8Array(0);
        for (;;) {
            await this.waitForRoom(signal);
            if (signal.aborted) return { kind: 'aborted' };
            let chunk: ReadableStreamReadResult<Uint8Array>;
            try {
                chunk = await reader.read();
            } catch {
                return signal.aborted ? { kind: 'aborted' } : { kind: 'failed', status: 0 };
            }
            if (signal.aborted) return { kind: 'aborted' };
            if (chunk.done) break;
            let data = chunk.value;
            if (head) {
                // The init segment comes first: it gives the codecs of the source buffer
                head = concat(head, data);
                const init = readMp4Init(head);
                if (!init.complete) {
                    if (head.length > MAX_INIT_SEGMENT_BYTES) return this.unsupported(reader);
                    continue;
                }
                if (!init.mime || !this.prepare(init.mime)) return this.unsupported(reader);
                data = head;
                head = null;
                await this.startAt(start);
            }
            await this.append(data, signal);
        }
        if (head) return { kind: 'failed', status: 0 };
        const end = streamEnd(this.ranges(), start);
        if (this.duration > 0 && end < this.duration - MSE_END_SLACK_S)
            return { kind: 'early', at: end };
        await this.idle();
        if (this.ms.readyState === 'open') {
            try {
                this.ms.endOfStream();
            } catch {
                // a new stream took over meanwhile
            }
        }
        return { kind: 'complete' };
    }

    private unsupported(reader: ReadableStreamDefaultReader<Uint8Array>): MseStreamEnd {
        reader.cancel().catch(() => {});
        return { kind: 'unsupported' };
    }

    // Creates the source buffer for mime (or checks it matches). False when unsupported.
    private prepare(mime: string): boolean {
        if (this.sb) {
            if (mime === this.mime) return true;
            const sb = this.sb as SourceBuffer & { changeType?: (type: string) => void };
            if (!sb.changeType || !MediaSource.isTypeSupported(mime)) return false;
            try {
                sb.changeType(mime);
            } catch {
                return false;
            }
            this.mime = mime;
            return true;
        }
        if (!MediaSource.isTypeSupported(mime)) return false;
        try {
            this.sb = this.ms.addSourceBuffer(mime);
        } catch {
            return false;
        }
        this.mime = mime;
        return true;
    }

    // Places the new stream at start in the scene: drops what the parser kept of the
    // previous one (cut in the middle of a fragment) and offsets its timestamps.
    private async startAt(start: number): Promise<void> {
        await this.idle();
        const sb = this.sb!;
        // (an ended media source has no parser state left; setting the offset reopens it)
        if (this.ms.readyState === 'open') sb.abort();
        sb.timestampOffset = start;
    }

    private idle(): Promise<void> {
        const sb = this.sb;
        if (!sb || !sb.updating) return Promise.resolve();
        return new Promise((resolve) =>
            sb.addEventListener('updateend', () => resolve(), { once: true }),
        );
    }

    private async run(op: (sb: SourceBuffer) => void): Promise<void> {
        await this.idle();
        if (this.closed) throw new ClosedError();
        const sb = this.sb!;
        await new Promise<void>((resolve, reject) => {
            let failed = false;
            const onError = () => {
                failed = true;
            };
            sb.addEventListener('error', onError, { once: true });
            sb.addEventListener(
                'updateend',
                () => {
                    sb.removeEventListener('error', onError);
                    if (failed) reject(new ClosedError());
                    else resolve();
                },
                { once: true },
            );
            try {
                op(sb);
            } catch (err) {
                sb.removeEventListener('error', onError);
                reject(err);
            }
        });
    }

    // Appends a chunk; when the buffer is full, drops old data (or waits for the playback
    // to move on) and tries again.
    private async append(data: Uint8Array, signal: AbortSignal): Promise<void> {
        for (;;) {
            if (signal.aborted) return;
            try {
                await this.run((sb) => sb.appendBuffer(data as BufferSource));
                return;
            } catch (err) {
                if (!(err instanceof DOMException) || err.name !== 'QuotaExceededError') throw err;
            }
            const drop = evictionRange(this.ranges(), this.playhead());
            if (drop) await this.run((sb) => sb.remove(drop.start, drop.end));
            else await sleep(1000, signal);
        }
    }

    // Holds the reading while the data runs far enough ahead of the playhead, or while the
    // playhead is somewhere else (the player loads another stream when it needs one).
    private async waitForRoom(signal: AbortSignal): Promise<void> {
        while (!signal.aborted) {
            const stream = this.activeStream();
            if (!stream) return;
            const time = this.playhead();
            const elsewhere = time < stream.start - 1 || time > stream.end + MSE_WAIT_AHEAD_S;
            if (!elsewhere && stream.end - time < MSE_MAX_AHEAD_S) return;
            await sleep(500, signal);
        }
    }
}
