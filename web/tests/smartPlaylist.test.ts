import { describe, expect, test } from 'bun:test';
import {
    describeSmartRules,
    smartLimitValue,
    smartRulesArePersonal,
    smartUnavailableMessage,
} from '../app/utils/smartPlaylist';

describe('describeSmartRules', () => {
    test('one line per criterion, sort last', () => {
        expect(
            describeSmartRules({
                query: 'beach',
                selected_tags: ['a', 'b'],
                min_duration: 600,
                watched: false,
                liked: true,
                min_rating: 4,
                sort: 'random',
            }),
        ).toEqual([
            'Matches "beach"',
            'Tags: a, b',
            'Duration at least 10 min',
            'Unwatched',
            'Liked',
            'Rating at least 4',
            'Sorted by Random',
        ]);
    });

    test('no rules', () => {
        expect(describeSmartRules({})).toEqual([]);
    });

    test('ranges and unknown sorts', () => {
        expect(
            describeSmartRules({ min_size: 100, max_size: 900, sort: 'my_rating_desc' }),
        ).toEqual(['Size 100 MB to 900 MB', 'Sorted by My highest rated']);
        expect(describeSmartRules({ sort: 'some_new_sort' })).toEqual(['Sorted by some new sort']);
    });
});

describe('smart playlist helpers', () => {
    test('personal rules', () => {
        expect(smartRulesArePersonal({ watched: false })).toBe(true);
        expect(smartRulesArePersonal({ sort: 'jizz_count_desc' })).toBe(true);
        expect(smartRulesArePersonal({ selected_tags: ['x'], sort: 'random' })).toBe(false);
    });

    test('unavailable messages', () => {
        expect(smartUnavailableMessage('size')).toContain('file sizes');
        expect(smartUnavailableMessage(undefined)).toBe('');
    });

    test('limit input', () => {
        expect(smartLimitValue('', 500)).toBeUndefined();
        expect(smartLimitValue('0', 500)).toBeUndefined();
        expect(smartLimitValue('25', 500)).toBe(25);
        expect(smartLimitValue(9999, 500)).toBe(500);
        expect(smartLimitValue('abc', 500)).toBeUndefined();
    });
});
