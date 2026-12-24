import { describe, expect, test } from 'bun:test';
import {
    PMV_PRESETS,
    defaultPmvSettings,
    describePmvSource,
    markersPmvSource,
    newPmvLocation,
    pmvAudience,
    pmvPresetOf,
    pmvWarnings,
    readPmvSource,
    selectablePmvAudiences,
} from '../app/utils/pmv';
import type { PmvStats } from '../app/types/pmv';

describe('PMV helpers', () => {
    test('a source goes through a link', () => {
        const source = { kind: 'markers' as const, labels: ['a, b', 'c&d'] };
        const { query } = newPmvLocation(source);
        expect(readPmvSource(query.source)).toEqual(source);
        for (const bad of [undefined, '', '{', 'null', '{"kind":"folder"}', ['x']])
            expect(readPmvSource(bad)).toBeNull();
    });

    test('describes the sources', () => {
        expect(describePmvSource({ kind: 'markers', labels: ['x', 'y'], ranges_only: true })).toBe(
            'Markers: x, y + with an end',
        );
        expect(describePmvSource({ kind: 'markers' })).toBe('Markers: all of them');
        expect(describePmvSource({ kind: 'picked', scene_ids: [1], marker_ids: [1, 2] })).toBe(
            'Chosen by hand: 1 scene, 2 markers',
        );
        expect(describePmvSource({ kind: 'actor', name: 'Someone' })).toBe('Scenes of Someone');
    });

    test('recognizes a preset', () => {
        const s = defaultPmvSettings();
        expect(pmvPresetOf(s)).toBe('balanced');
        for (const p of PMV_PRESETS) expect(pmvPresetOf({ ...s, ...p.settings })).toBe(p.id);
        expect(pmvPresetOf({ ...s, variation: 0.9 })).toBe('');
    });

    test('warns about conversions, repetition and changes', () => {
        const fine: PmvStats = {
            cuts: 100,
            scenes: 50,
            moments: 90,
            pool: 200,
            conversions: 0,
            stretched: 0,
            slowed: false,
            orientation_ignored: false,
        };
        expect(pmvWarnings(fine, 4)).toEqual([]);
        const bad = {
            ...fine,
            moments: 5,
            conversions: 40,
            stretched: 50,
            slowed: true,
            orientation_ignored: true,
        };
        const warnings = pmvWarnings(bad, 4);
        expect(warnings).toHaveLength(5);
        expect(warnings[0]).toContain('40 cuts (40%)');
    });

    test('the filters of the markers page become a source that survives the link', () => {
        const source = markersPmvSource({ labels: ['Blowjob'], sort: 'recent', view: 'all' });
        expect(source).toEqual({
            kind: 'markers',
            labels: ['Blowjob'],
            marker_tags: [],
            tags: [],
            actors: [],
            studio: '',
            ranges_only: false,
        });
        expect(readPmvSource(newPmvLocation(source).query.source)).toEqual(source);
    });

    test('audiences follow the permissions, the current one stays', () => {
        const none = selectablePmvAudiences('private', () => false).map((a) => a.value);
        expect(none).toEqual(['private']);
        expect(selectablePmvAudiences('public', () => false).map((a) => a.value)).toEqual([
            'private',
            'public',
        ]);
        expect(selectablePmvAudiences('private', (p) => p === 'pmv:share')).toHaveLength(4);
        expect(pmvAudience('nonsense').value).toBe('private');
    });
});
