// Votes waiting for the server (docs/SWIPE_MATCH.md): the cards go at the speed of the thumb,
// the votes are sent one after the other in the same order, and again after a network error
// (the server ignores a vote it already has). Tests in web/tests/swipe.test.ts.
import type { SwipeVote, SwipeVoteResult } from '~/types/swipe';
import { isSwipeRetryable, swipeRetryDelay } from './swipe';

export interface SwipeOutboxEntry {
    sceneId: number;
    vote: SwipeVote;
}

export interface SwipeOutboxOptions {
    send: (entry: SwipeOutboxEntry) => Promise<SwipeVoteResult>;
    /** Recorded; `waiting` votes are still to be sent. */
    onSent: (entry: SwipeOutboxEntry, result: SwipeVoteResult, waiting: number) => void;
    /** Refused for good. Return true to also give up on the votes behind it. */
    onRefused: (entry: SwipeOutboxEntry, error: unknown) => boolean;
    /** The votes cannot be sent for now (true), then can again (false). */
    onStalled: (stalled: boolean) => void;
    wait?: (ms: number) => Promise<void>;
}

export function createSwipeOutbox(o: SwipeOutboxOptions) {
    const wait = o.wait ?? ((ms: number) => new Promise<void>((r) => setTimeout(r, ms)));
    let entries: SwipeOutboxEntry[] = [];
    let running: Promise<void> | null = null;

    async function pump() {
        let attempt = 0;
        while (entries.length > 0) {
            const entry = entries[0]!;
            try {
                const result = await o.send(entry);
                entries.shift();
                if (attempt > 0) o.onStalled(false);
                attempt = 0;
                o.onSent(entry, result, entries.length);
            } catch (e: unknown) {
                if (isSwipeRetryable(e)) {
                    o.onStalled(true);
                    await wait(swipeRetryDelay(attempt++));
                    continue;
                }
                if (attempt > 0) o.onStalled(false);
                attempt = 0;
                entries.shift();
                if (o.onRefused(entry, e)) entries = [];
            }
        }
        running = null;
    }

    return {
        push(entry: SwipeOutboxEntry) {
            entries.push(entry);
            running ??= pump();
        },
        /** Resolves once every vote reached the server. */
        async idle() {
            while (running) await running;
        },
        get size() {
            return entries.length;
        },
    };
}
