import { describe, expect, test } from 'bun:test';
import {
    loosenSuggestions,
    normalizeSearchIn,
    normalizeSearchMode,
    searchInLabel,
    searchModeLabel,
    textQueryChips,
    type TextQueryInfo,
} from '../app/utils/searchText';

describe('normalizeSearchMode', () => {
    test('current modes', () => {
        expect(normalizeSearchMode('smart')).toBe('smart');
        expect(normalizeSearchMode('words')).toBe('words');
        expect(normalizeSearchMode('exact')).toBe('exact');
        expect(normalizeSearchMode(' EXACT ')).toBe('exact');
    });
    test('old match types from URLs and saved searches', () => {
        expect(normalizeSearchMode('broad')).toBe('smart');
        expect(normalizeSearchMode('strict')).toBe('words');
        expect(normalizeSearchMode('frequency')).toBe('smart');
    });
    test('absent or unknown is smart', () => {
        expect(normalizeSearchMode(undefined)).toBe('smart');
        expect(normalizeSearchMode('')).toBe('smart');
        expect(normalizeSearchMode('fuzzy')).toBe('smart');
        expect(normalizeSearchMode(3)).toBe('smart');
    });
});

describe('normalizeSearchIn', () => {
    test('URL value: known fields in display order, no duplicates', () => {
        expect(normalizeSearchIn('tags,title,bogus,title')).toEqual(['title', 'tags']);
        expect(normalizeSearchIn(['Studio', 'file'])).toEqual(['file', 'studio']);
    });
    test('nothing or every field is all fields', () => {
        expect(normalizeSearchIn('')).toEqual([]);
        expect(normalizeSearchIn(undefined)).toEqual([]);
        expect(normalizeSearchIn('title,file,description,actors,tags,studio')).toEqual([]);
    });
    test('without the file permission', () => {
        expect(normalizeSearchIn('file,title', false)).toEqual(['title']);
        // every field the user may search: all
        expect(normalizeSearchIn('title,description,actors,tags,studio', false)).toEqual([]);
    });
});

test('labels', () => {
    expect(searchInLabel([])).toBe('All fields');
    expect(searchInLabel(['file'])).toBe('File name & path');
    expect(searchInLabel(['title', 'tags'])).toBe('2 fields');
    expect(searchModeLabel('words')).toBe('All words');
    expect(searchModeLabel('exact')).toBe('Exact text');
});

describe('textQueryChips', () => {
    const info = (over: Partial<TextQueryInfo>): TextQueryInfo => ({
        mode: 'smart',
        search_in: [],
        all_fields: true,
        uses_syntax: true,
        clauses: [],
        ...over,
    });
    test('no chips without syntax', () => {
        expect(textQueryChips(null)).toEqual([]);
        expect(
            textQueryChips(info({ uses_syntax: false, clauses: [{ terms: [{ text: 'men' }] }] })),
        ).toEqual([]);
    });
    test('fields, phrases, exclusions and OR', () => {
        const chips = textQueryChips(
            info({
                clauses: [
                    { terms: [{ field: 'title', text: '[MEN]', quoted: true }] },
                    { terms: [{ text: 'trailer' }], exclude: true },
                    { terms: [{ text: 'blonde' }, { field: 'tags', text: 'brunette' }] },
                    { terms: [{ text: 'big party' }] },
                    { terms: [{ field: 'description', text: 'x' }] },
                ],
            }),
        );
        expect(chips).toEqual([
            { label: 'title: "[MEN]"', exclude: false },
            { label: 'not trailer', exclude: true },
            { label: 'blonde or tag: brunette', exclude: false },
            { label: '"big party"', exclude: false },
            { label: 'desc: x', exclude: false },
        ]);
    });
    test('exact text terms are literal texts', () => {
        const chips = textQueryChips(
            info({ mode: 'exact', clauses: [{ terms: [{ text: 'HD' }], exclude: true }] }),
        );
        expect(chips).toEqual([{ label: 'not "HD"', exclude: true }]);
    });
});

describe('loosenSuggestions', () => {
    test('nothing without text', () => {
        expect(loosenSuggestions({ query: ' ', mode: 'exact', searchIn: ['title'] })).toEqual([]);
    });
    test('a looser mode and every field', () => {
        expect(
            loosenSuggestions({ query: '[MEN]', mode: 'exact', searchIn: ['title'] }).map(
                (s) => s.kind,
            ),
        ).toEqual(['smart', 'all_fields']);
        expect(loosenSuggestions({ query: 'men', mode: 'smart', searchIn: [] })).toEqual([]);
    });
});
