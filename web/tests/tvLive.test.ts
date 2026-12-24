import { describe, expect, it } from 'bun:test';
import { readFileSync } from 'node:fs';
import type { TvChatMessage } from '../app/types/tv';
import { TV_LIVE_SSE_EVENTS } from '../app/utils/tv';
import {
    mergeTvChat,
    spreadReactions,
    TV_CHAT_KEPT,
    tvChatLine,
    upsertTvMessage,
} from '../app/utils/tvLive';

const message = (id: number, rev = id, text = `m${id}`): TvChatMessage => ({
    id,
    rev,
    text,
    at: id,
    user: { id: 1, username: 'bob', display_name: '', avatar_version: 0 },
    reactions: [],
});
const none = new Set<number>();
const ids = (list: TvChatMessage[]) => list.map((m) => m.id);

describe('chat of the TV', () => {
    it('keeps the messages in order, once each, at their newest revision', () => {
        let list = upsertTvMessage([], message(2), none);
        list = upsertTvMessage(list, message(1), none);
        list = upsertTvMessage(list, message(2, 5, 'reacted'), none);
        list = upsertTvMessage(list, message(2, 3, 'late'), none);
        expect(ids(list)).toEqual([1, 2]);
        expect(list[1]!.text).toBe('reacted');
    });

    it('never brings a deleted message back', () => {
        expect(upsertTvMessage([], message(2, 9), new Set([2]))).toEqual([]);
        expect(ids(mergeTvChat([], [message(1), message(2)], 2, new Set([2])))).toEqual([1]);
    });

    it('is bounded', () => {
        const full = Array.from({ length: TV_CHAT_KEPT }, (_, i) => message(i + 1));
        const list = upsertTvMessage(full, message(9999), none);
        expect(list.length).toBe(TV_CHAT_KEPT);
        expect(list.at(-1)!.id).toBe(9999);
    });

    it('drops what the server no longer has, keeps what came since', () => {
        const local = [message(1), message(2), message(3, 12), message(8)];
        // 1 was deleted while the stream was cut; 3 and 8 changed after the answer was made
        const merged = mergeTvChat(local, [message(2), message(3, 6)], 7, none);
        expect(ids(merged)).toEqual([2, 3, 8]);
        expect(merged[1]!.rev).toBe(12);
    });

    it('shows the display name', () => {
        const m = message(1);
        expect(tvChatLine(m).username).toBe('bob');
        m.user.display_name = 'Bob';
        expect(tvChatLine(m).username).toBe('Bob');
    });
});

describe('spreadReactions', () => {
    it('floats each one of a few', () => {
        expect(spreadReactions({ a: 2, b: 1, c: 0 })).toEqual(['a', 'a', 'b']);
    });

    it('is bounded and shows every kind of a burst', () => {
        const floated = spreadReactions({ a: 500, b: 3, c: 1 });
        expect(floated.length).toBeLessThanOrEqual(12);
        expect(new Set(floated)).toEqual(new Set(['a', 'b', 'c']));
        expect(floated.filter((k) => k === 'a').length).toBeGreaterThan(5);
        const kinds = Object.fromEntries(Array.from({ length: 30 }, (_, i) => [`k${i}`, 1]));
        expect(spreadReactions(kinds).length).toBe(12);
    });
});

it('the shared worker relays the live events', () => {
    const worker = readFileSync(
        new URL('../public/workers/sse-worker.js', import.meta.url),
        'utf8',
    );
    for (const type of TV_LIVE_SSE_EVENTS) expect(worker).toContain(`'${type}'`);
});
