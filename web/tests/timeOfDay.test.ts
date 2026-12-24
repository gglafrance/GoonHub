import { expect, test } from 'bun:test';
import { formatTimeOfDay } from '../app/utils/dateFormat';

test('formatTimeOfDay gives the text of toLocaleTimeString', () => {
    const start = Date.UTC(2026, 0, 1);
    // Every 7 h over a year: both sides of noon, midnight, and the changes of hour
    for (let t = start; t < start + 365 * 86_400_000; t += 7 * 3_600_000 + 60_000) {
        const expected = new Date(t).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
        expect(formatTimeOfDay(t)).toBe(expected);
        expect(formatTimeOfDay(new Date(t).toISOString())).toBe(expected);
    }
    expect(formatTimeOfDay('not a date')).toBe('Invalid Date');
});
