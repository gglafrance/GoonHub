import { describe, expect, test } from 'bun:test';
import {
    QBITTORRENT_PREFERENCE_GROUPS,
    changedPreferences,
    preferenceKind,
    presentPreferenceGroups,
} from '../app/utils/qbittorrentPreferences';

describe('qBittorrent preferences', () => {
    test('curated keys are unique', () => {
        const keys = QBITTORRENT_PREFERENCE_GROUPS.flatMap((g) => g.prefs.map((p) => p.key));
        expect(new Set(keys).size).toBe(keys.length);
    });

    test('the share limit action never offers removing the content', () => {
        const act = QBITTORRENT_PREFERENCE_GROUPS.flatMap((g) => g.prefs).find(
            (p) => p.key === 'max_ratio_act',
        );
        expect(act?.options?.some((o) => o.value === 3)).toBe(false);
    });

    test('only the keys qBittorrent reports are shown', () => {
        const groups = presentPreferenceGroups({ dht: true, disk_io_type: 0 });
        expect(groups.map((g) => g.id)).toEqual(['bittorrent', 'advanced']);
        expect(groups[0]!.prefs.map((p) => p.key)).toEqual(['dht']);
    });

    test('changed keys by JSON value', () => {
        expect(
            changedPreferences({ a: 1, b: [1, 2], c: 'x' }, { a: 1, b: [1, 3], c: 'y' }),
        ).toEqual({ b: [1, 3], c: 'y' });
    });

    test('field kinds', () => {
        expect(preferenceKind(true)).toBe('boolean');
        expect(preferenceKind(3)).toBe('number');
        expect(preferenceKind('s')).toBe('string');
        expect(preferenceKind({})).toBe('json');
    });
});
