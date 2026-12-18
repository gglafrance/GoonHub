import { describe, expect, test } from 'bun:test';
import {
    formatMinutes,
    formatSeedDuration,
    newPolicyFrom,
    progressToward,
    seedReasonLabel,
    splitSeedingList,
    trackerSeries,
} from '../app/utils/torrentSeeding';
import type { TorrentSeedingPolicy, TrackerHistoryPoint } from '../app/types/torrentSeeding';

describe('seeding helpers', () => {
    test('durations', () => {
        expect(formatSeedDuration(0)).toBe('0m');
        expect(formatSeedDuration(59)).toBe('0m');
        expect(formatSeedDuration(42 * 60)).toBe('42m');
        expect(formatSeedDuration(5 * 3600 + 12 * 60)).toBe('5h 12m');
        expect(formatSeedDuration(3 * 86400)).toBe('3d');
        expect(formatSeedDuration(3 * 86400 + 4 * 3600)).toBe('3d 4h');
        expect(formatSeedDuration(null)).toBe('0m');
        expect(formatMinutes(4320)).toBe('3d');
    });

    test('progress toward a target', () => {
        expect(progressToward(5, 10)).toBe(0.5);
        expect(progressToward(20, 10)).toBe(1);
        expect(progressToward(3, 0)).toBe(1);
        expect(progressToward(-1, 10)).toBe(0);
    });

    test('reason labels fall back to the code', () => {
        expect(seedReasonLabel('selected_hnr')).toContain('hit-and-run');
        expect(seedReasonLabel('something_new')).toBe('something_new');
    });

    test('lists', () => {
        expect(splitSeedingList(' a, b,, c ')).toEqual(['a', 'b', 'c']);
    });

    test('a new policy copies the default one, without its cap', () => {
        const def = {
            id: 1,
            tracker_host: '',
            enabled: true,
            min_seeding_minutes: 10080,
            target_ratio: 2,
            max_seeding_minutes: null,
            max_active: 50,
            seed_satisfied: false,
            idle_minutes: 0,
            cooldown_minutes: 60,
            priority_order: ['ratio'],
            exclude_categories: ['x'],
            exclude_tags: [],
        } satisfies TorrentSeedingPolicy;
        const p = newPolicyFrom(def, 'tracker.example');
        expect(p.tracker_host).toBe('tracker.example');
        expect(p.min_seeding_minutes).toBe(10080);
        expect(p.max_active).toBe(0);
        expect(p.priority_order).toEqual(['ratio']);
        p.priority_order.push('hnr');
        expect(def.priority_order).toEqual(['ratio']);
        expect(newPolicyFrom(undefined, 'x').priority_order[0]).toBe('hnr');
    });

    test('tracker series: one per host, by day, missing values skipped', () => {
        const pt = (day: string, host: string, ratio: number | null, seeding: number) =>
            ({
                day,
                tracker_host: host,
                torrents: 1,
                seeding,
                hnr_risk: 0,
                seeding_time: 0,
                ratio,
            }) as TrackerHistoryPoint;
        const history = [
            pt('2026-11-02', 'b', 1.5, 3),
            pt('2026-11-01', 'b', 1.2, 2),
            pt('2026-11-01', 'a', null, 7),
            pt('2026-11-01', '', 1, 1),
        ];
        const ratio = trackerSeries(history, 'ratio');
        expect(ratio.map((s) => s.label)).toEqual(['(no tracker)', 'b']);
        expect(ratio[1]!.points).toEqual([
            { x: '2026-11-01', y: 1.2 },
            { x: '2026-11-02', y: 1.5 },
        ]);
        const seeding = trackerSeries(history, 'seeding');
        expect(seeding.find((s) => s.key === 'a')!.points).toEqual([{ x: '2026-11-01', y: 7 }]);
        expect(trackerSeries(history, 'uploaded')).toEqual([]);
    });
});
