import { describe, expect, test } from 'bun:test';
import type { RouletteDraw, RouletteRound, RouletteState } from '../app/types/together';
import {
    easeOutQuart,
    filtersInput,
    filtersProblem,
    filtersSummary,
    minutesToSeconds,
    reelOffset,
    reelStrip,
    revealProgress,
    ROULETTE_RESULT_MS,
    roundActive,
    roundVisible,
    secondsToMinutes,
    tasteLabel,
    vetoesLeft,
    vetoSecondsLeft,
    vetoWindowLeft,
} from '../app/utils/togetherRoulette';

const draw = (over: Partial<RouletteDraw> = {}): RouletteDraw => ({
    id: 7,
    scene_id: 10,
    title: 'Scene 10',
    duration: 300,
    tags: [],
    actors: [],
    reel: [
        { scene_id: 1, title: 'a' },
        { scene_id: 10, title: 'Scene 10' },
        { scene_id: 3, title: 'c' },
    ],
    winner: 1,
    at: 1000,
    reveal_until: 5000,
    veto_until: 15000,
    ...over,
});

const round = (over: Partial<RouletteRound> = {}): RouletteRound => ({
    id: 1,
    phase: 'veto',
    spun_by: { id: 1, username: 'alice' },
    then: 'next',
    taste: 'shared',
    draw: draw(),
    draws: 1,
    max_draws: 20,
    vetoes: [],
    ended_at: null,
    ...over,
});

const state = (over: Partial<RouletteState> = {}): RouletteState => ({
    settings: { vetoes: 2, veto_scope: 'round', veto_seconds: 10, then: 'next' },
    filters: {
        include_tags: [],
        exclude_tags: [],
        min_duration: null,
        max_duration: null,
        min_rating: null,
        watched: 'not_all',
    },
    round: round(),
    vetoes_used: [],
    spinning: false,
    ...over,
});

describe('round visibility', () => {
    test('active while waiting for vetoes', () => {
        expect(roundActive(round())).toBe(true);
        expect(roundActive(round({ phase: 'accepted' }))).toBe(false);
        expect(roundActive(round({ draw: null }))).toBe(false);
        expect(roundActive(null)).toBe(false);
    });

    test('an ended round shows for a few seconds, an old one not at all', () => {
        const ended = round({ phase: 'accepted', ended_at: 20000 });
        expect(roundVisible(ended, 20000 + ROULETTE_RESULT_MS - 1)).toBe(true);
        expect(roundVisible(ended, 20000 + ROULETTE_RESULT_MS)).toBe(false);
        expect(roundVisible(round({ phase: 'cancelled', ended_at: null }), 0)).toBe(false);
        expect(roundVisible(round(), 999999)).toBe(true);
    });
});

describe('timing', () => {
    test('reveal progress follows the server clock', () => {
        const d = draw();
        expect(revealProgress(d, 0)).toBe(0);
        expect(revealProgress(d, 3000)).toBe(0.5);
        expect(revealProgress(d, 9000)).toBe(1);
        expect(revealProgress(d, 3000, true)).toBe(1);
        expect(revealProgress(draw({ reveal_until: 1000 }), 0)).toBe(1);
    });

    test('veto countdown', () => {
        const d = draw();
        expect(vetoSecondsLeft(d, 5000)).toBe(10);
        expect(vetoSecondsLeft(d, 14001)).toBe(1);
        expect(vetoSecondsLeft(d, 20000)).toBe(0);
        expect(vetoWindowLeft(d, 2000)).toBe(1);
        expect(vetoWindowLeft(d, 10000)).toBe(0.5);
        expect(vetoWindowLeft(d, 16000)).toBe(0);
        expect(vetoWindowLeft(draw({ veto_until: 5000 }), 2000)).toBe(0);
    });
});

describe('vetoes left', () => {
    test('counts my vetoes, also as an anonymous member', () => {
        const s = state({
            vetoes_used: [
                { by: { id: 1, username: 'alice' }, count: 1 },
                {
                    by: { id: null, username: 'Anonymous #3', anonymous: true, anon_number: 3 },
                    count: 2,
                },
            ],
        });
        expect(vetoesLeft(s, { user_id: 1, anon_number: null })).toBe(1);
        expect(vetoesLeft(s, { user_id: 2, anon_number: 3 })).toBe(0);
        expect(vetoesLeft(s, { user_id: 5, anon_number: null })).toBe(2);
        expect(vetoesLeft(s, null)).toBe(0);
        expect(
            vetoesLeft(state({ settings: { ...s.settings, vetoes: 0 } }), {
                user_id: 5,
                anon_number: null,
            }),
        ).toBe(0);
    });
});

describe('reel', () => {
    test('repeats the scenes and stops on the winner of the last loop', () => {
        const { cards, target } = reelStrip(draw().reel, 1, 4);
        expect(cards.length).toBe(12);
        expect(target).toBe(10);
        expect(cards[target]!.scene_id).toBe(10);
        expect(reelStrip([], 0).cards).toEqual([]);
        expect(reelStrip(draw().reel, 9, 2).target).toBe(5);
    });

    test('the offset eases out and centers the winner', () => {
        expect(easeOutQuart(0)).toBe(0);
        expect(easeOutQuart(1)).toBe(1);
        expect(easeOutQuart(0.5)).toBeGreaterThan(0.9);
        expect(reelOffset(0, 10, 120, 112, 400)).toBe(0);
        // card 10 starts at 1200, its center at 1256, the viewport center at 200
        expect(reelOffset(1, 10, 120, 112, 400)).toBe(1056);
    });
});

describe('filters', () => {
    test('form values', () => {
        expect(minutesToSeconds('')).toBeNull();
        expect(minutesToSeconds('0')).toBeNull();
        expect(minutesToSeconds('-3')).toBeNull();
        expect(minutesToSeconds('abc')).toBeNull();
        expect(minutesToSeconds('2.5')).toBe(150);
        expect(secondsToMinutes(150)).toBe('2.5');
        expect(secondsToMinutes(null)).toBe('');
    });

    test('input and checks', () => {
        const f = {
            ...state().filters,
            include_tags: [{ id: 1, name: 'One' }],
            exclude_tags: [{ id: 2, name: 'Two' }],
            min_duration: 600,
            min_rating: 4,
            watched: 'none' as const,
        };
        const input = filtersInput(f);
        expect(input).toEqual({
            include_tags: [1],
            exclude_tags: [2],
            min_duration: 600,
            max_duration: null,
            min_rating: 4,
            watched: 'none',
        });
        expect(filtersProblem(input)).toBeNull();
        expect(filtersProblem({ ...input, exclude_tags: [1] })).toContain('both');
        expect(filtersProblem({ ...input, max_duration: 60 })).toContain('shorter');
        expect(filtersSummary(f)).toBe(
            'with One · without Two · 10 min or more · rated 4+ · unwatched',
        );
        expect(filtersSummary(state().filters)).toBe('');
    });

    test('taste labels', () => {
        expect(tasteLabel('shared')).toContain('shared');
        expect(tasteLabel('none')).toContain('Random');
    });
});
