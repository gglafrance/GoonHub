import { describe, expect, test } from 'bun:test';
import type { DuelBracket, RankedItem } from '../app/types/duels';
import {
    bracketChampion,
    bracketMatchLabel,
    bracketNext,
    bracketRounds,
    bracketSides,
    duelAnswerAllowed,
    duelKeyAction,
    duelProgressText,
    newClientId,
    rankConfidence,
    ratingDelta,
} from '../app/utils/duels';

const bracket = (winners: number[]): DuelBracket => ({
    entrants: [1, 2, 3, 4, 5, 6, 7, 8],
    winners,
    items: [1, 2, 3, 4, 5, 6, 7, 8].map((id) => ({ id, name: `Item ${id}` }) as RankedItem),
});

describe('keys', () => {
    test('answer, undo and hear', () => {
        expect(duelKeyAction({ key: 'ArrowLeft' })).toBe('left');
        expect(duelKeyAction({ key: '2' })).toBe('right');
        expect(duelKeyAction({ key: 'ArrowUp' })).toBe('tie');
        expect(duelKeyAction({ key: 'ArrowDown' })).toBe('skip');
        expect(duelKeyAction({ key: 'U' })).toBe('undo');
        expect(duelKeyAction({ key: 'q' })).toBe('hear_left');
        expect(duelKeyAction({ key: 'z' })).toBeNull();
    });

    test('leave the browser shortcuts alone', () => {
        expect(duelKeyAction({ key: 'ArrowLeft', altKey: true })).toBeNull();
        expect(duelKeyAction({ key: '1', ctrlKey: true })).toBeNull();
    });

    test('a match of a tournament needs a winner', () => {
        expect(duelAnswerAllowed('endless', 'tie')).toBe(true);
        expect(duelAnswerAllowed('bracket', 'tie')).toBe(false);
        expect(duelAnswerAllowed('bracket', 'hide_left')).toBe(false);
        expect(duelAnswerAllowed('bracket', 'right')).toBe(true);
    });
});

describe('bracket', () => {
    test('the winners of two matches meet in the next round', () => {
        const b = bracket([1, 4, 5, 8, 4, 0, 0]);
        expect(bracketSides(b, 0)).toEqual([1, 2]);
        expect(bracketSides(b, 3)).toEqual([7, 8]);
        expect(bracketSides(b, 4)).toEqual([1, 4]);
        expect(bracketSides(b, 5)).toEqual([5, 8]);
        // One finalist is known
        expect(bracketSides(b, 6)).toEqual([4, 0]);
        expect(bracketNext(b)).toBe(5);
    });

    test('has named rounds', () => {
        const b = bracket([0, 0, 0, 0, 0, 0, 0]);
        expect(bracketRounds(b).map((r) => [r.name, r.matches.length])).toEqual([
            ['Quarter-finals', 4],
            ['Semi-finals', 2],
            ['Final', 1],
        ]);
        expect(bracketMatchLabel(b, 5)).toBe('Semi-finals, match 2 of 2');
        expect(bracketMatchLabel(b, 6)).toBe('Final');
    });

    test('has a champion once the final is decided', () => {
        expect(bracketChampion(bracket([1, 4, 5, 8, 4, 8, 0]))).toBeNull();
        const b = bracket([1, 4, 5, 8, 4, 8, 8]);
        expect(bracketNext(b)).toBe(-1);
        expect(bracketChampion(b)?.id).toBe(8);
    });
});

describe('texts', () => {
    test('progress', () => {
        expect(duelProgressText({ items: 50, settled: 20, percent: 62, duels_left: 140 })).toBe(
            'Ranking 62% settled, about 140 duels left',
        );
        expect(duelProgressText({ items: 2, settled: 2, percent: 100, duels_left: 0 })).toBe(
            'Ranking settled',
        );
    });

    test('an item with two duels has no reliable rank', () => {
        expect(rankConfidence({ duels: 2, reliable: false }, 5)).toBe('3 more duels needed');
        expect(rankConfidence({ duels: 9, reliable: false }, 5)).toBe('Still uncertain');
        expect(rankConfidence({ duels: 9, reliable: true }, 5)).toBe('Reliable');
    });

    test('rating changes', () => {
        expect(ratingDelta(1500, 1532.4)).toBe('+32');
        expect(ratingDelta(1500, 1491.6)).toBe('-8');
        expect(ratingDelta(1500, 1500.2)).toBe('0');
    });
});

test('client ids are version 4 UUIDs, all different', () => {
    const ids = Array.from({ length: 50 }, newClientId);
    for (const id of ids) {
        expect(id).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
    }
    expect(new Set(ids).size).toBe(50);
});
