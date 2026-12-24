import { describe, expect, test } from 'bun:test';
import { emptyCardSidecars, mergeCardSidecars } from '../app/utils/cardSidecars';
import { getEntityConflict } from '../app/utils/entityConflict';
import { fuzzyScore, fuzzyScoreAll } from '../app/utils/fuzzy';
import {
    commitPageLoad,
    INFINITE_REBUILD_PAGES,
    mergePageItems,
    planPageLoad,
    planPreviousPage,
} from '../app/utils/infinitePages';
import { sortByPhase } from '../app/utils/jobPhases';
import type { NavEntries } from '../app/utils/navHistory';
import {
    findNavOrigin,
    navOriginLabel,
    previousEntryIs,
    recordNavEntry,
} from '../app/utils/navHistory';
import { isLoadScrollPosition, setLoadScrollPosition } from '../app/utils/scrollRestore';
import { deselectedByAnnotations } from '../app/utils/torrentAnnotations';
import {
    mergeQuery,
    newRandomSeed,
    queryEnum,
    queryList,
    queryPositiveInt,
    querySeed,
    queryString,
    queryTriState,
    sameQuery,
    unlessDefault,
} from '../app/utils/urlQuery';

describe('list state in the URL', () => {
    test('reads the values, the fallback for anything else', () => {
        expect(queryString(['a', 'b'])).toBe('a');
        expect(queryString([null])).toBe('');
        for (const bad of ['0', '-1', '1.5', 'x', '', undefined]) {
            expect(queryPositiveInt(bad, 7)).toBe(7);
        }
        expect(queryPositiveInt('12', 7)).toBe(12);
        expect(queryList('a,,b')).toEqual(['a', 'b']);
        expect(queryList(undefined)).toEqual([]);
        expect([queryTriState('true'), queryTriState('false'), queryTriState('1')]).toEqual([
            true,
            false,
            null,
        ]);
        expect(queryEnum('list', ['grid', 'list'], 'grid')).toBe('list');
        expect(queryEnum('table', ['grid', 'list'], 'grid')).toBe('grid');
    });

    test('a new seed is one that the URL gives back', () => {
        for (let i = 0; i < 100; i++) {
            const seed = newRandomSeed();
            expect(querySeed(String(seed))).toBe(seed);
        }
    });

    test('a patch sets and removes keys, and leaves the others and its base', () => {
        const base = { a: '1', b: '2', c: '3' };
        const patched = mergeQuery(base, { a: undefined, b: '', c: '4', d: '5', e: null });
        expect(patched).toEqual({ c: '4', d: '5' });
        expect(base).toEqual({ a: '1', b: '2', c: '3' });
        expect(unlessDefault(1, 1)).toBeUndefined();
        expect(unlessDefault(2, 1)).toBe('2');
    });

    test('the order of the keys does not make another query', () => {
        expect(sameQuery({ a: '1', b: '2' }, { b: '2', a: '1' })).toBe(true);
        expect(sameQuery({ a: '1' }, { a: '1', b: undefined as unknown as string })).toBe(true);
        expect(sameQuery({ a: '1' }, { a: '2' })).toBe(false);
        expect(sameQuery({ a: '1' }, {})).toBe(false);
    });
});

describe('infinite scroll pages', () => {
    const nothing = { first: 0, last: 0 };

    test('one page at a time without infinite scroll', () => {
        const plan = planPageLoad({ first: 1, last: 2, context: 'c' }, 3, false, 'c');
        expect(plan).toEqual({ pages: [3], mode: 'replace', context: 'c' });
    });

    test('the next page is added, any other one rebuilds the list', () => {
        const loaded = { first: 2, last: 3, context: 'c' };
        expect(planPageLoad(loaded, 4, true, 'c')).toMatchObject({ pages: [4], mode: 'append' });
        expect(planPageLoad(loaded, 4, true, 'other')).toMatchObject({
            pages: [1, 2, 3, 4],
            mode: 'replace',
        });
        expect(planPageLoad(loaded, 1, true, 'c')).toMatchObject({ pages: [1], mode: 'replace' });
        expect(planPageLoad(nothing, 1, true)).toMatchObject({ pages: [1], mode: 'replace' });
    });

    test('a far page only rebuilds the last ones, the others on demand', () => {
        const plan = planPageLoad(nothing, 30, true, 'c');
        expect(plan.pages).toHaveLength(INFINITE_REBUILD_PAGES);
        let loaded = commitPageLoad(nothing, plan);
        expect(loaded).toEqual({ first: 21, last: 30, context: 'c' });
        const previous = planPreviousPage(loaded)!;
        expect(previous).toEqual({ pages: [20], mode: 'prepend', context: 'c' });
        loaded = commitPageLoad(loaded, previous);
        expect(loaded).toEqual({ first: 20, last: 30, context: 'c' });
        loaded = commitPageLoad(loaded, planPageLoad(loaded, 31, true, 'c'));
        expect(loaded).toEqual({ first: 20, last: 31, context: 'c' });
        expect(planPreviousPage({ first: 1, last: 3 })).toBeNull();
        expect(planPreviousPage(nothing)).toBeNull();
    });

    test('a scene that moved between two pages is shown once', () => {
        const [one, two, three] = [{ id: 1 }, { id: 2 }, { id: 3 }];
        expect(mergePageItems([one, two], [two, three], 'append')).toEqual([one, two, three]);
        expect(mergePageItems([two, three], [one, two], 'prepend')).toEqual([one, two, three]);
        expect(mergePageItems([one, two], [three], 'replace')).toEqual([three]);
    });

    test('the badges follow the pages', () => {
        const first = mergeCardSidecars(emptyCardSidecars(), [{ ratings: { 1: 4 } }], false);
        const both = mergeCardSidecars(
            first,
            [{ likes: { 2: true }, jizz_counts: { 2: 3 } }],
            true,
        );
        expect(both).toEqual({
            ratings: { 1: 4 },
            likes: { 2: true },
            jizzCounts: { 2: 3 },
            watched: {},
        });
        expect(first.likes).toEqual({});
        expect(mergeCardSidecars(both, [{ watched: { 3: true } }], false)).toEqual({
            ...emptyCardSidecars(),
            watched: { 3: true },
        });
    });
});

describe('back to the list', () => {
    const visit = (...paths: string[]) =>
        paths.reduce<NavEntries>((all, path, i) => recordNavEntry(all, i, path), {});

    test('finds the list before the scenes', () => {
        const entries = visit('/', '/search?q=x', '/watch/1', '/login', '/watch/2?t=3');
        expect(findNavOrigin(entries, 4)).toEqual({ position: 1, fullPath: '/search?q=x' });
        expect(findNavOrigin(visit('/watch/1', '/watch/2'), 1)).toBeNull();
        // The entries before a hole are those of another session
        expect(findNavOrigin({ 0: '/', 2: '/watch/1' }, 2)).toBeNull();
    });

    test('names it', () => {
        const names = ['/', '/search?q=/actors', '/actors', '/actors/a-1', '/map/expedition', '/x'];
        expect(names.map(navOriginLabel)).toEqual([
            'Library',
            'Search',
            'Actors',
            'Actor',
            'Expedition',
            'Previous page',
        ]);
    });

    test('recognizes the previous page with any query', () => {
        const entries = visit('/actors?page=2', '/actors/a-1');
        expect(previousEntryIs(entries, 1, '/actors')).toBe(true);
        expect(previousEntryIs(entries, 1, '/studios')).toBe(false);
        expect(previousEntryIs(entries, 0, '/actors')).toBe(false);
    });

    test('forgets the oldest entries', () => {
        const entries = visit(...Array.from({ length: 500 }, (_, i) => `/p${i}`));
        expect(Object.keys(entries)).toHaveLength(200);
        expect(entries[499]).toBe('/p499');
    });

    test('the position of a page load is used once', () => {
        setLoadScrollPosition({ left: 0, top: 300 });
        expect(isLoadScrollPosition({ top: 300 })).toBe(true);
        expect(isLoadScrollPosition({ top: 300 })).toBe(false);
        setLoadScrollPosition({ left: 0, top: 300 });
        expect(isLoadScrollPosition({ top: 20 })).toBe(false);
        expect(isLoadScrollPosition({ top: 300 })).toBe(false);
    });
});

describe('command palette ranking', () => {
    test('from the exact name to scattered letters', () => {
        const ranked = ['Tags', 'Tags of actors', 'All tags', 'Hashtags', 'Trailing sprites'];
        const scores = ranked.map((text) => fuzzyScore('tags', text));
        expect(scores).toEqual([...scores].sort((a, b) => b - a));
        expect(new Set(scores).size).toBe(ranked.length);
        expect(scores.every((score) => score > 0)).toBe(true);
    });

    test('ignores case and accents, refuses missing letters', () => {
        expect(fuzzyScore('ELEVE', 'élève')).toBe(1000);
        expect(fuzzyScore('tagz', 'Tags')).toBe(0);
        expect(fuzzyScore('gt', 'tg')).toBe(0);
        expect(fuzzyScore('', 'anything')).toBe(1);
    });

    test('a keyword counts less than the label', () => {
        expect(fuzzyScoreAll('dark', ['Dark'])).toBeGreaterThan(
            fuzzyScoreAll('dark', ['Themes', 'dark']),
        );
        expect(fuzzyScoreAll('dark', ['Themes', 'dark'])).toBeGreaterThan(0);
    });
});

describe('small helpers', () => {
    test('a conflict is only read from a 409 that names the existing one', () => {
        const error = (status: number, body: unknown) =>
            Object.assign(new Error('x'), { status, body });
        const conflict = { existing: { id: 1 }, field: 'name' };
        expect(getEntityConflict(error(409, conflict))).toEqual(conflict as never);
        expect(getEntityConflict(error(400, conflict))).toBeNull();
        expect(getEntityConflict(error(409, { field: 'name' }))).toBeNull();
        expect(getEntityConflict(error(409, undefined))).toBeNull();
        expect(getEntityConflict({ status: 409, body: conflict })).toBeNull();
    });

    test('the phases in the order they run', () => {
        const list = ['scan', 'sprites', 'metadata'].map((phase) => ({ phase }));
        expect(sortByPhase(list).map((p) => p.phase)).toEqual(['metadata', 'sprites', 'scan']);
        expect(list[0]!.phase).toBe('scan');
    });

    test('the files an annotation leaves out', () => {
        const note = (deselect?: boolean) => ({ tone: 'warning', label: 'x', deselect }) as never;
        const files = { 0: [note()], 3: [note(), note(true)], 5: [] };
        expect(deselectedByAnnotations(files)).toEqual(new Set([3]));
        expect(deselectedByAnnotations(undefined)).toEqual(new Set());
    });
});
