import { describe, expect, test } from 'bun:test';
import type { TvChannel, TvEntry, TvGuideChannel, TvSlot } from '../app/types/tv';
import {
    CLOCK_SAMPLE_MAX_AGE_MS,
    betterClock,
    channelByNumber,
    describeDays,
    describeSlot,
    describeTvRules,
    entryProgress,
    entryTitle,
    formatLength,
    guideBoundaries,
    guideCell,
    guideTicks,
    initialChannel,
    lastBoundary,
    liveOffset,
    moreDigitsPossible,
    neutralFilters,
    onAirAt,
    optionalNumber,
    pushChannelDigit,
    resyncDelay,
    sameShowing,
    stepChannel,
    swipeStep,
    tvClockSample,
} from '../app/utils/tv';
import { navPermissionCheck } from '../app/utils/navRegistry';
import { TV_SHORTCUTS, tvKeyAction } from '../app/utils/tvShortcuts';

const T0 = Date.parse('2026-03-01T20:00:00Z');
const iso = (seconds: number) => new Date(T0 + seconds * 1000).toISOString();
const entry = (from: number, to: number, id = 1, extra: Partial<TvEntry> = {}): TvEntry => ({
    kind: 'scene',
    starts_at: iso(from),
    ends_at: iso(to),
    count: 1,
    scene_id: id,
    title: `Scene ${id}`,
    ...extra,
});
const channel = (id: number, number: number): TvChannel => ({
    id,
    number,
    name: `C${number}`,
    description: '',
    icon: '',
    color: '',
    personal: false,
    logo_version: 0,
    chat_enabled: true,
    reactions_enabled: true,
});

describe('clock of the server', () => {
    test('the answer is taken as made in the middle of the request', () => {
        // The device is one hour late
        const sent = T0 - 3_600_000;
        const sample = tvClockSample(iso(0.1), sent, sent + 200);
        expect(sample).toEqual({ offset: 3_600_000, rtt: 200, at: sent + 200 });
    });

    test('keeps the most precise sample', () => {
        const good = { offset: 100, rtt: 20, at: 1000 };
        expect(betterClock(null, good)).toBe(good);
        expect(betterClock(good, { offset: 150, rtt: 300, at: 2000 })).toBe(good);
        const better = { offset: 101, rtt: 10, at: 2000 };
        expect(betterClock(good, better)).toBe(better);
    });

    test('takes a new one when the old is outdated or the device clock was set', () => {
        const old = { offset: 100, rtt: 20, at: 1000 };
        const later = { offset: 120, rtt: 80, at: 1001 + CLOCK_SAMPLE_MAX_AGE_MS };
        expect(betterClock(old, later)).toBe(later);
        const moved = { offset: 90_000, rtt: 80, at: 2000 };
        expect(betterClock(old, moved)).toBe(moved);
        const back = { offset: 110, rtt: 80, at: 500 };
        expect(betterClock(old, back)).toBe(back);
    });

    test('ignores an answer without a time', () => {
        const old = { offset: 100, rtt: 20, at: 1000 };
        expect(betterClock(old, tvClockSample('nonsense', 0, 10))).toBe(old);
        expect(betterClock(null, tvClockSample('nonsense', 0, 10)).offset).toBe(0);
    });
});

describe('live position', () => {
    const list = [entry(0, 600), entry(603, 900, 2), entry(903, 1000, 3)];
    const at = (s: number) => onAirAt(list, T0 + s * 1000);

    test('what is on, and next', () => {
        expect(at(0).current?.scene_id).toBe(1);
        expect(at(599.9).current?.scene_id).toBe(1);
        expect(at(599.9).next?.scene_id).toBe(2);
        // the gap: nothing is on
        expect(at(600)).toEqual({ current: null, next: list[1]! });
        expect(at(603).current?.scene_id).toBe(2);
        expect(at(950)).toEqual({ current: list[2]!, next: null });
        expect(at(1000)).toEqual({ current: null, next: null });
        expect(at(-5)).toEqual({ current: null, next: list[0]! });
        expect(onAirAt([], T0)).toEqual({ current: null, next: null });
    });

    test('offset within the programme', () => {
        expect(liveOffset(list[0]!, T0 + 90_500)).toBe(90.5);
        expect(liveOffset(list[0]!, T0 - 1000)).toBe(0);
        expect(liveOffset(list[0]!, T0 + 9_000_000)).toBe(600);
        expect(entryProgress(list[0]!, T0 + 150_000)).toBe(0.25);
        expect(entryProgress(entry(5, 5), T0)).toBe(0);
    });

    test('a device with a wrong clock gets the same offset', () => {
        const device = T0 + 120_000 + 7_200_000; // two hours early, 120 s into the programme
        const { offset } = tvClockSample(iso(120), device - 50, device + 50);
        expect(liveOffset(list[0]!, device + offset)).toBe(120);
    });

    test('same showing: same video at the same time', () => {
        expect(sameShowing(list[0]!, { ...list[0]!, title: 'Renamed' })).toBe(true);
        expect(sameShowing(list[0]!, entry(700, 1300))).toBe(false);
        expect(sameShowing(list[0]!, null)).toBe(false);
        expect(sameShowing(null, null)).toBe(false);
    });

    test('jumps get rarer when they do not help', () => {
        expect(resyncDelay(0)).toBe(4000);
        expect(resyncDelay(2)).toBe(16_000);
        expect(resyncDelay(50)).toBe(60_000);
    });
});

describe('zapping', () => {
    const list = [channel(10, 1), channel(20, 2), channel(30, 12), channel(40, 125)];

    test('up and down, around the list', () => {
        expect(stepChannel(list, 10, 1)?.id).toBe(20);
        expect(stepChannel(list, 40, 1)?.id).toBe(10);
        expect(stepChannel(list, 10, -1)?.id).toBe(40);
        expect(stepChannel(list, null, 1)?.id).toBe(10);
        expect(stepChannel(list, 999, -1)?.id).toBe(40);
        expect(stepChannel([], 1, 1)).toBeNull();
    });

    test('typing a number', () => {
        expect(pushChannelDigit('', '0')).toBe('');
        expect(pushChannelDigit('1', '2')).toBe('12');
        expect(pushChannelDigit('1234', '5')).toBe('1234');
        expect(pushChannelDigit('1', 'x')).toBe('1');
        expect(channelByNumber(list, '12')?.id).toBe(30);
        expect(channelByNumber(list, '3')).toBeNull();
        expect(moreDigitsPossible(list, '1')).toBe(true);
        expect(moreDigitsPossible(list, '12')).toBe(true);
        expect(moreDigitsPossible(list, '2')).toBe(false);
    });

    test('swipes', () => {
        expect(swipeStep(5, -120, 200)).toBe(1);
        expect(swipeStep(5, 120, 200)).toBe(-1);
        expect(swipeStep(0, -30, 200)).toBe(0);
        expect(swipeStep(100, -110, 200)).toBe(0);
        expect(swipeStep(0, -200, 2000)).toBe(0);
    });

    test('opening channel: the link, the last one, the first', () => {
        expect(initialChannel(list, 12, 20)?.id).toBe(30);
        expect(initialChannel(list, 99, 20)?.id).toBe(20);
        expect(initialChannel(list, null, 999)?.id).toBe(10);
        expect(initialChannel([], 1, 1)).toBeNull();
    });
});

describe('keyboard', () => {
    const press = (key: string, extra = {}) =>
        tvKeyAction({ key, ctrlKey: false, metaKey: false, altKey: false, ...extra });

    test('zapping, numbers, live', () => {
        expect(press('ArrowUp')).toEqual({ kind: 'zap', step: 1 });
        expect(press('PageDown')).toEqual({ kind: 'zap', step: -1 });
        expect(press('7')).toEqual({ kind: 'digit', digit: '7' });
        expect(press('L')).toEqual({ kind: 'live' });
        expect(press('ArrowLeft')).toEqual({ kind: 'seek', delta: -10 });
    });

    test('leaves the shortcuts of the browser and unknown keys alone', () => {
        expect(press('r', { ctrlKey: true })).toBeNull();
        expect(press('1', { altKey: true })).toBeNull();
        expect(press('z')).toBeNull();
        expect(press('F5')).toBeNull();
    });

    test('every shortcut is described', () => {
        expect(TV_SHORTCUTS.every((s) => s.keys.length > 0 && s.description)).toBe(true);
    });
});

describe('guide', () => {
    const from = T0;
    const to = T0 + 3_600_000;

    test('cells are cut at the edges of the range', () => {
        expect(guideCell(entry(600, 1200), from, to, 5)).toEqual({ left: 50, width: 50 });
        expect(guideCell(entry(-600, 600), from, to, 5)).toEqual({ left: 0, width: 50 });
        expect(guideCell(entry(3000, 9000), from, to, 5)).toEqual({ left: 250, width: 50 });
        expect(guideCell(entry(-600, 0), from, to, 5)).toBeNull();
        expect(guideCell(entry(3600, 4000), from, to, 5)).toBeNull();
    });

    test('ticks on the half hours', () => {
        expect(guideTicks(T0 + 60_000, to).map((t) => (t - T0) / 60_000)).toEqual([30]);
        expect(guideTicks(T0, to).map((t) => (t - T0) / 60_000)).toEqual([0, 30]);
    });
});

describe('words', () => {
    test('titles', () => {
        expect(entryTitle(null)).toBe('Off air');
        expect(entryTitle(entry(0, 1, 1, { kind: 'block', count: 9 }))).toBe('Short videos (9)');
        expect(entryTitle(entry(0, 1, 1, { kind: 'unavailable' }))).toBe('To be announced');
        expect(entryTitle(entry(0, 1, 1, { title: '' }))).toBe('Untitled');
    });

    test('days and slots', () => {
        expect(describeDays([0, 1, 2, 3, 4, 5, 6])).toBe('Every day');
        expect(describeDays([5, 4, 3, 2, 1])).toBe('Weekdays');
        expect(describeDays([0, 6])).toBe('Weekends');
        expect(describeDays([0, 3])).toBe('Wed, Sun');
        const slot: TvSlot = {
            name: '',
            days: [5],
            start: '22:00',
            end: '06:00',
            rules: { filters: {} },
        };
        expect(describeSlot(slot)).toBe('Fri, 22:00 to 06:00 (next day)');
        expect(describeSlot({ ...slot, end: '23:00' })).toBe('Fri, 22:00 to 23:00');
    });

    test('rules', () => {
        expect(describeTvRules({ filters: {} })).toEqual(['Every video', 'Random']);
        expect(
            describeTvRules({
                filters: {},
                orientation: 'portrait',
                min_year: 2000,
                max_year: 2009,
                order: 'oldest',
            }),
        ).toEqual(['Vertical videos', 'Released from 2000 to 2009', 'Oldest additions first']);
    });

    test('lengths', () => {
        expect(formatLength(45)).toBe('45 s');
        expect(formatLength(180)).toBe('3 min');
        expect(formatLength(9000)).toBe('2 h 30');
        expect(formatLength(7200)).toBe('2 h');
    });
});

describe('editors', () => {
    test("a channel keeps nothing about someone's own activity", () => {
        const { filters, dropped } = neutralFilters({
            query: 'beach',
            selected_tags: ['a'],
            has_tags: true,
            watched: false,
            liked: true,
            min_rating: 3,
            min_size: 10,
            sort: 'random',
        });
        expect(filters).toEqual({ query: 'beach', selected_tags: ['a'], has_tags: true });
        expect(dropped).toBe(true);
        // the sort alone is not worth a word: a channel has its own order
        expect(neutralFilters({ query: 'x', sort: 'random' }).dropped).toBe(false);
    });

    test('an empty number follows the instance', () => {
        expect(optionalNumber('')).toBeUndefined();
        expect(optionalNumber('0')).toBe(0);
        expect(optionalNumber('12.7')).toBe(12);
        expect(optionalNumber('-3')).toBeUndefined();
        expect(optionalNumber('abc')).toBeUndefined();
    });
});

test('the TV entry of the navigation is hidden while the TV is off', () => {
    const has = () => true;
    expect(navPermissionCheck(has, (f) => f !== 'tv')('tv:watch')).toBe(false);
    expect(navPermissionCheck(has, (f) => f !== 'tv')('torrents:view')).toBe(true);
    expect(navPermissionCheck(has, () => true)('tv:watch')).toBe(true);
});

test('guide boundaries: what is over or on is the same at the last boundary as at any time', () => {
    const channels = [
        { entries: [entry(0, 60), entry(60, 200), entry(200, 300)] },
        { entries: [entry(-50, 90), entry(90, 260)] },
    ] as TvGuideChannel[];
    const times = guideBoundaries(channels);
    expect(times).toEqual([-50, 0, 60, 90, 200, 260, 300].map((s) => T0 + s * 1000));
    expect(guideBoundaries([])).toEqual([]);
    expect(lastBoundary([], T0)).toBe(Number.NEGATIVE_INFINITY);

    const states = (now: number) =>
        channels.flatMap((c) =>
            c.entries.map((e) => [Date.parse(e.starts_at) <= now, Date.parse(e.ends_at) <= now]),
        );
    for (let s = -60; s <= 310; s += 5) {
        const now = T0 + s * 1000;
        expect(states(lastBoundary(times, now))).toEqual(states(now));
    }
});
