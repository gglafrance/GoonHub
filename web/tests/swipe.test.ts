import { describe, expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import {
    SWIPE_SSE_EVENTS,
    groupSwipeSessions,
    isSwipePath,
    isSwipeRetryable,
    mergeSwipeCards,
    swipeDecision,
    swipeErrorCode,
    swipeHint,
    swipeKeyAction,
    swipePeopleLabel,
    swipeRetryDelay,
    swipeTapZone,
    swipeTimeLeft,
} from '../app/utils/swipe';
import { createSwipeOutbox, type SwipeOutboxEntry } from '../app/utils/swipeOutbox';
import type { SwipeCard, SwipeSession, SwipeVoteResult } from '../app/types/swipe';

const drag = (d: Partial<Parameters<typeof swipeDecision>[0]>) =>
    swipeDecision({ dx: 0, dy: 0, vx: 0, vy: 0, width: 400, height: 600, ...d });

describe('swipeDecision', () => {
    test('a long drag votes on its side', () => {
        expect(drag({ dx: 130 })).toBe('yes');
        expect(drag({ dx: -130 })).toBe('no');
        expect(drag({ dy: -150 })).toBe('super');
    });
    test('a short drag puts the card back', () => {
        expect(drag({ dx: 80 })).toBeNull();
        expect(drag({ dy: -90 })).toBeNull();
    });
    test('a flick votes below the distance', () => {
        expect(drag({ dx: 60, vx: 0.9 })).toBe('yes');
        expect(drag({ dx: -60, vx: -0.9 })).toBe('no');
        expect(drag({ dy: -60, vy: -0.9 })).toBe('super');
        expect(drag({ dx: 20, vx: 0.9 })).toBeNull();
    });
    test('a flick back toward the middle cancels a long drag', () => {
        expect(drag({ dx: 150, vx: -0.9 })).toBeNull();
    });
    test('dragging down never votes by itself', () => {
        expect(drag({ dy: 400, vy: 2 })).toBeNull();
    });
});

test('swipeHint names the vote ahead and grows to 1', () => {
    const size = { width: 400, height: 600 };
    expect(swipeHint({ dx: 3, dy: 2, ...size })).toEqual({ vote: null, strength: 0 });
    expect(swipeHint({ dx: 56, dy: 0, ...size }).vote).toBe('yes');
    expect(swipeHint({ dx: 56, dy: 0, ...size }).strength).toBeCloseTo(0.5);
    expect(swipeHint({ dx: -900, dy: 0, ...size })).toEqual({ vote: 'no', strength: 1 });
    expect(swipeHint({ dx: 10, dy: -80, ...size }).vote).toBe('super');
});

test('swipeTapZone', () => {
    expect(swipeTapZone(10, 300)).toBe('back');
    expect(swipeTapZone(150, 300)).toBe('sound');
    expect(swipeTapZone(290, 300)).toBe('forward');
});

test('swipeKeyAction', () => {
    const key = (k: string, more = {}) =>
        swipeKeyAction({
            key: k,
            ctrlKey: false,
            metaKey: false,
            altKey: false,
            repeat: false,
            ...more,
        });
    expect(key('ArrowLeft')).toBe('no');
    expect(key('ArrowRight')).toBe('yes');
    expect(key('ArrowUp')).toBe('super');
    expect(key('Z')).toBe('undo');
    expect(key('z', { ctrlKey: true })).toBeNull();
    // A held key must not vote on the whole deck
    expect(key('ArrowRight', { repeat: true })).toBeNull();
    expect(key('q')).toBeNull();
});

const card = (id: number): SwipeCard => ({
    id,
    title: `S${id}`,
    duration: 60,
    width: 1,
    height: 1,
    actors: [],
    tags: [],
});

test('mergeSwipeCards keeps the order, without the known and the voted cards', () => {
    const merged = mergeSwipeCards([card(1), card(2)], [card(9), card(2), card(3)], new Set([9]));
    expect(merged.map((c) => c.id)).toEqual([1, 2, 3]);
});

test('swipeTimeLeft', () => {
    const now = Date.parse('2026-12-20T12:00:00Z');
    expect(swipeTimeLeft('2026-12-23T13:00:00Z', now)).toBe('3 d left');
    expect(swipeTimeLeft('2026-12-20T17:30:00Z', now)).toBe('5 h left');
    expect(swipeTimeLeft('2026-12-20T12:12:00Z', now)).toBe('12 min left');
    expect(swipeTimeLeft('2026-12-20T11:00:00Z', now)).toBe('0 min left');
});

test('swipePeopleLabel', () => {
    expect(swipePeopleLabel([])).toBe('Nobody else');
    expect(swipePeopleLabel(['A', 'B'])).toBe('A and B');
    expect(swipePeopleLabel(['A', 'B', 'C', 'D'])).toBe('A, B and 2 more');
});

test('groupSwipeSessions', () => {
    const s = (id: string, running: boolean, joined: boolean) =>
        ({ id, running, joined }) as SwipeSession;
    const g = groupSwipeSessions([s('a', true, false), s('b', true, true), s('c', false, true)]);
    expect(g.invitations.map((x) => x.id)).toEqual(['a']);
    expect(g.running.map((x) => x.id)).toEqual(['b']);
    expect(g.over.map((x) => x.id)).toEqual(['c']);
});

test('isSwipePath is the page of a session, not the list', () => {
    expect(isSwipePath('/match')).toBe(false);
    expect(isSwipePath('/match/abc')).toBe(true);
});

test('the shared worker listens to every swipe event', () => {
    const worker = readFileSync(
        new URL('../public/workers/sse-worker.js', import.meta.url),
        'utf8',
    );
    for (const e of SWIPE_SSE_EVENTS) expect(worker).toContain(`'${e}'`);
});

describe('errors', () => {
    const api = (status: number, code?: string) =>
        Object.assign(new Error('x'), { status, body: { code } });
    test('code', () => {
        expect(swipeErrorCode(api(409, 'SWIPE_OVER'))).toBe('SWIPE_OVER');
        expect(swipeErrorCode(new Error('x'))).toBe('');
        expect(swipeErrorCode(null)).toBe('');
    });
    test('only network and server errors are sent again', () => {
        expect(isSwipeRetryable(new TypeError('Failed to fetch'))).toBe(true);
        expect(isSwipeRetryable(api(503))).toBe(true);
        expect(isSwipeRetryable(api(409))).toBe(false);
        expect(isSwipeRetryable(new Error('Unauthorized'))).toBe(false);
    });
    test('the delay grows up to 15 s', () => {
        expect(swipeRetryDelay(0)).toBe(800);
        expect(swipeRetryDelay(20)).toBe(15000);
    });
});

describe('createSwipeOutbox', () => {
    const result: SwipeVoteResult = { changed: true, match: null, matches: 0, voted: 1, total: 9 };

    function setup(send: (e: SwipeOutboxEntry) => Promise<SwipeVoteResult>, dropAll = false) {
        const log: string[] = [];
        const box = createSwipeOutbox({
            send: (e) => {
                log.push(`send ${e.sceneId}`);
                return send(e);
            },
            onSent: (e, _r, waiting) => log.push(`sent ${e.sceneId} (${waiting})`),
            onRefused: (e) => {
                log.push(`refused ${e.sceneId}`);
                return dropAll;
            },
            onStalled: (s) => log.push(s ? 'stalled' : 'back'),
            wait: async () => {},
        });
        return { box, log };
    }

    test('sends one vote at a time, in order', async () => {
        const { box, log } = setup(async () => result);
        box.push({ sceneId: 1, vote: 'yes' });
        box.push({ sceneId: 2, vote: 'no' });
        expect(box.size).toBe(2);
        await box.idle();
        expect(log).toEqual(['send 1', 'sent 1 (1)', 'send 2', 'sent 2 (0)']);
        expect(box.size).toBe(0);
    });

    test('sends the same vote again after a network error, before the next one', async () => {
        let failures = 2;
        const { box, log } = setup(async () => {
            if (failures-- > 0) throw new TypeError('Failed to fetch');
            return result;
        });
        box.push({ sceneId: 1, vote: 'yes' });
        box.push({ sceneId: 2, vote: 'yes' });
        await box.idle();
        expect(log).toEqual([
            'send 1',
            'stalled',
            'send 1',
            'stalled',
            'send 1',
            'back',
            'sent 1 (1)',
            'send 2',
            'sent 2 (0)',
        ]);
    });

    test('a refused vote does not hold the next ones', async () => {
        const { box, log } = setup(async (e) => {
            if (e.sceneId === 1) throw Object.assign(new Error('gone'), { status: 404 });
            return result;
        });
        box.push({ sceneId: 1, vote: 'yes' });
        box.push({ sceneId: 2, vote: 'yes' });
        await box.idle();
        expect(log).toEqual(['send 1', 'refused 1', 'send 2', 'sent 2 (0)']);
    });

    test('gives up on everything when the session is over', async () => {
        const { box, log } = setup(async () => {
            throw Object.assign(new Error('over'), { status: 409 });
        }, true);
        box.push({ sceneId: 1, vote: 'yes' });
        box.push({ sceneId: 2, vote: 'yes' });
        await box.idle();
        expect(log).toEqual(['send 1', 'refused 1']);
        // and works again afterwards
        box.push({ sceneId: 3, vote: 'yes' });
        await box.idle();
        expect(log.at(-1)).toBe('refused 3');
    });
});
