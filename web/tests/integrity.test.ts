import { describe, expect, test } from 'bun:test';
import {
    INTEGRITY_SCOPES,
    formatCheckDuration,
    integrityChips,
    integrityCoverage,
    integrityItemState,
    integrityQueryString,
    integrityRunMessage,
    integrityStatusClass,
    integrityStatusLabel,
    toggleIntegritySelection,
} from '../app/utils/integrity';
import type { IntegritySummary } from '../app/types/integrity';

const summary: IntegritySummary = {
    total_scenes: 200,
    counts: { ok: 120, warning: 10, corrupt: 5, unreadable: 1 },
    unchecked: 64,
    changed: 4,
    suspect: 7,
    last_checked_at: null,
};

describe('integrity status', () => {
    test('labels and classes, unchecked included', () => {
        expect(integrityStatusLabel('corrupt')).toBe('Corrupt');
        expect(integrityStatusLabel(null)).toBe('Not checked');
        expect(integrityStatusClass('ok')).toContain('emerald');
        expect(integrityStatusClass('corrupt')).toContain('lava');
        expect(integrityStatusClass(null)).toContain('text-dim');
    });

    test('a changed file makes the result stale', () => {
        const fresh = integrityItemState({ status: 'corrupt', file_changed: false });
        expect(fresh.stale).toBe(false);
        expect(fresh.cls).toContain('lava');
        const stale = integrityItemState({ status: 'corrupt', file_changed: true });
        expect(stale.stale).toBe(true);
        expect(stale.label).toBe('Corrupt (file changed)');
        expect(stale.cls).toContain('text-dim');
        // never checked: not stale whatever the flag says
        expect(integrityItemState({ status: null, file_changed: true }).stale).toBe(false);
    });
});

describe('summary', () => {
    test('chips list the problems first and ok last', () => {
        const chips = integrityChips(summary);
        expect(chips.map((c) => c.filter)).toEqual([
            'corrupt',
            'unreadable',
            'warning',
            'suspect',
            'unchecked',
            'changed',
            'ok',
        ]);
        expect(chips.find((c) => c.filter === 'suspect')?.count).toBe(7);
    });

    test('coverage is the share of checked, current scenes', () => {
        expect(integrityCoverage(summary)).toBe(68);
        expect(integrityCoverage({ ...summary, total_scenes: 0 })).toBe(0);
    });
});

describe('integrityQueryString', () => {
    test('leaves the empty filter and search out', () => {
        expect(integrityQueryString('', '  ', 1, 25)).toBe('page=1&limit=25');
        expect(integrityQueryString('non_ok', ' broken clip ', 2, 25)).toBe(
            'status=non_ok&q=broken+clip&page=2&limit=25',
        );
    });
});

describe('runs', () => {
    test('message of a queued run', () => {
        expect(
            integrityRunMessage({
                mode: 'quick',
                scope: 'missing',
                targets: 0,
                submitted: 0,
                errors: 0,
            }),
        ).toBe('Nothing to check in this scope');
        expect(
            integrityRunMessage({
                mode: 'full',
                scope: 'non_ok',
                targets: 3,
                submitted: 1,
                errors: 0,
            }),
        ).toBe('1 full check queued');
        expect(
            integrityRunMessage({
                mode: 'quick',
                scope: 'all',
                targets: 9,
                submitted: 8,
                errors: 1,
            }),
        ).toBe('8 quick checks queued, 1 failed');
    });

    test('the scopes are the server ones', () => {
        expect(INTEGRITY_SCOPES.map((s) => s.value).sort()).toEqual(
            ['all', 'missing', 'non_ok', 'suspect'].sort(),
        );
    });
});

describe('helpers', () => {
    test('check duration', () => {
        expect(formatCheckDuration(null)).toBe('');
        expect(formatCheckDuration(850)).toBe('850 ms');
        expect(formatCheckDuration(12_340)).toBe('12.3 s');
        expect(formatCheckDuration(184_000)).toBe('3 min 4 s');
    });

    test('selection toggle returns a new set', () => {
        const a = new Set([1, 2]);
        const b = toggleIntegritySelection(a, 2);
        expect([...b]).toEqual([1]);
        expect([...a]).toEqual([1, 2]);
        expect([...toggleIntegritySelection(b, 5)].sort()).toEqual([1, 5]);
    });
});
