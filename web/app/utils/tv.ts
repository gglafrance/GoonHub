// TV channels (docs/TV_CHANNELS.md): clock, live position, zapping, guide layout and the words
// of the editors. Pure helpers, unit tested in web/tests/tv.test.ts; the player is
// composables/useTvPlayer.ts, the state stores/tv.ts.
import type { SavedSearchFilters } from '~/types/saved_search';
import type {
    TvChannel,
    TvEntry,
    TvGuideChannel,
    TvOrder,
    TvRules,
    TvShortMode,
    TvSlot,
} from '~/types/tv';
import { describeSmartRules, smartRulesArePersonal } from './smartPlaylist';

/** SSE event: channels, schedules or settings changed (no data: read again). */
export const TV_SSE_EVENT = 'tv:changed';
/** Live side of the channels (utils/tvLive.ts): only sent to who is on the TV. */
export const TV_LIVE_SSE_EVENTS = [
    'tv:viewers',
    'tv:chat',
    'tv:chat_deleted',
    'tv:reactions',
] as const;

export const TV_PATH = '/tv';

// ---------------------------------------------------------------------------
// Clock: everyone follows the clock of the server
// ---------------------------------------------------------------------------

export interface TvClockSample {
    /** What to add to Date.now() to get the time of the server (ms) */
    offset: number;
    /** Round trip of the request it was measured with (ms): its error is at most half of it */
    rtt: number;
    /** When it was measured (local clock) */
    at: number;
}

/** A sample is replaced by a less precise one only once it is this old (clocks drift). */
export const CLOCK_SAMPLE_MAX_AGE_MS = 10 * 60_000;

/** Offset of the server clock, its answer being taken as made in the middle of the request. */
export function tvClockSample(
    serverTime: string,
    sentAt: number,
    receivedAt: number,
): TvClockSample {
    return {
        offset: new Date(serverTime).getTime() - (sentAt + receivedAt) / 2,
        rtt: Math.max(0, receivedAt - sentAt),
        at: receivedAt,
    };
}

/**
 * The sample to keep: the most precise one, unless it is old or the new one contradicts it
 * (the clock of the device was set).
 */
export function betterClock(current: TvClockSample | null, next: TvClockSample): TvClockSample {
    if (!Number.isFinite(next.offset)) return current ?? { offset: 0, rtt: 0, at: next.at };
    if (!current || next.rtt <= current.rtt) return next;
    const old = next.at - current.at > CLOCK_SAMPLE_MAX_AGE_MS || next.at < current.at;
    const contradicts = Math.abs(next.offset - current.offset) > (next.rtt + current.rtt) / 2 + 50;
    return old || contradicts ? next : current;
}

// ---------------------------------------------------------------------------
// Live position
// ---------------------------------------------------------------------------

const ms = (iso: string) => new Date(iso).getTime();

/** The programme on at an instant (null: a gap, or off air) and the first one to come. */
export function onAirAt(
    programmes: readonly TvEntry[],
    now: number,
): { current: TvEntry | null; next: TvEntry | null } {
    let current: TvEntry | null = null;
    for (const p of programmes) {
        if (ms(p.starts_at) > now) return { current, next: p };
        if (ms(p.ends_at) > now) current = p;
    }
    return { current, next: null };
}

/** Seconds since the start of a programme, within its length. */
export function liveOffset(entry: TvEntry, now: number): number {
    const start = ms(entry.starts_at);
    return Math.max(0, Math.min(now - start, ms(entry.ends_at) - start)) / 1000;
}

/** How much of a programme is over, 0 to 1. */
export function entryProgress(entry: TvEntry, now: number): number {
    const length = ms(entry.ends_at) - ms(entry.starts_at);
    return length > 0 ? (liveOffset(entry, now) * 1000) / length : 0;
}

/** Two programmes are the same showing: same video at the same time. */
export function sameShowing(a: TvEntry | null, b: TvEntry | null): boolean {
    return !!a && !!b && a.scene_id === b.scene_id && ms(a.starts_at) === ms(b.starts_at);
}

/** Seconds of drift over which the player jumps to the live position (below: a nudge). */
export const TV_DRIFT_THRESHOLD_S = 3;

/**
 * Pause between two jumps to the live position: on a connection too slow to keep up, jumping
 * each time would play nothing at all.
 */
export function resyncDelay(jumps: number): number {
    return Math.min(60_000, 4000 * 2 ** Math.max(0, jumps));
}

// ---------------------------------------------------------------------------
// Zapping
// ---------------------------------------------------------------------------

/** The channel `step` places after the current one, around the list. */
export function stepChannel<T extends TvChannel>(
    channels: readonly T[],
    currentId: number | null,
    step: number,
): T | null {
    if (channels.length === 0) return null;
    const i = channels.findIndex((c) => c.id === currentId);
    if (i < 0) return channels[step > 0 ? 0 : channels.length - 1]!;
    const n = channels.length;
    return channels[(((i + step) % n) + n) % n]!;
}

/** Digits typed so far, with a new one (at most 4, no leading zero). */
export function pushChannelDigit(typed: string, digit: string): string {
    if (!/^\d$/.test(digit)) return typed;
    return `${typed}${digit}`.replace(/^0+/, '').slice(0, 4);
}

export function channelByNumber<T extends TvChannel>(
    channels: readonly T[],
    typed: string,
): T | null {
    return channels.find((c) => String(c.number) === typed) ?? null;
}

/** Whether typing more digits could name another channel (else the zap is immediate). */
export function moreDigitsPossible(channels: readonly TvChannel[], typed: string): boolean {
    return channels.some(
        (c) => String(c.number).length > typed.length && String(c.number).startsWith(typed),
    );
}

/** Zap of a vertical swipe: up is the next channel, down the previous one, 0 for no swipe. */
export function swipeStep(dx: number, dy: number, elapsedMs: number): -1 | 0 | 1 {
    if (elapsedMs > 800 || Math.abs(dy) < 50 || Math.abs(dy) < Math.abs(dx) * 1.5) return 0;
    return dy < 0 ? 1 : -1;
}

/** The channel to open: the one of the link, else the last one watched, else the first. */
export function initialChannel<T extends TvChannel>(
    channels: readonly T[],
    linked: number | null,
    last: number | null,
): T | null {
    return (
        channels.find((c) => c.number === linked) ??
        channels.find((c) => c.id === last) ??
        channels[0] ??
        null
    );
}

// ---------------------------------------------------------------------------
// Shown texts
// ---------------------------------------------------------------------------

export function entryTitle(entry: TvEntry | null | undefined): string {
    if (!entry) return 'Off air';
    if (entry.kind === 'unavailable') return 'To be announced';
    if (entry.kind === 'block') return `Short videos (${entry.count})`;
    return entry.title || 'Untitled';
}

export function entryThumbnail(entry: TvEntry | null | undefined): string | undefined {
    if (!entry?.scene_id || !entry.has_thumbnail) return undefined;
    return `/thumbnails/${entry.scene_id}?v=${entry.thumbnail_version ?? 0}`;
}

export function channelLogoUrl(channel: TvChannel): string | undefined {
    return channel.logo_version
        ? `/api/v1/tv/channels/${channel.id}/logo?v=${channel.logo_version}`
        : undefined;
}

/** Time of day of an instant, in the time zone of the viewer. */
export function formatAirTime(value: string | number | Date): string {
    return new Date(value).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
}

export function entryTimes(entry: TvEntry): string {
    return `${formatAirTime(entry.starts_at)} - ${formatAirTime(entry.ends_at)}`;
}

// ---------------------------------------------------------------------------
// Guide
// ---------------------------------------------------------------------------

export interface GuideCell {
    left: number;
    width: number;
}

/** Place of a programme in the guide from `from` to `to`, null when it is outside. */
export function guideCell(
    entry: TvEntry,
    from: number,
    to: number,
    pxPerMinute: number,
): GuideCell | null {
    const start = Math.max(ms(entry.starts_at), from);
    const end = Math.min(ms(entry.ends_at), to);
    if (end <= start) return null;
    const scale = pxPerMinute / 60_000;
    return { left: (start - from) * scale, width: (end - start) * scale };
}

export const GUIDE_TICK_MS = 30 * 60_000;

/** Half hours of the guide. */
export function guideTicks(from: number, to: number): number[] {
    const out: number[] = [];
    for (let t = Math.ceil(from / GUIDE_TICK_MS) * GUIDE_TICK_MS; t < to; t += GUIDE_TICK_MS)
        out.push(t);
    return out;
}

/** Every time a programme of the guide starts or ends, in order. */
export function guideBoundaries(channels: readonly TvGuideChannel[]): number[] {
    const times = new Set<number>();
    for (const channel of channels)
        for (const entry of channel.entries) times.add(ms(entry.starts_at)).add(ms(entry.ends_at));
    return [...times].sort((a, b) => a - b);
}

/**
 * The last of the sorted times at or before `now` (-Infinity: none). Nothing starts nor ends
 * between the two, so the programmes over or on at one are those of the other.
 */
export function lastBoundary(times: readonly number[], now: number): number {
    let low = 0;
    let high = times.length;
    while (low < high) {
        const mid = (low + high) >> 1;
        if ((times[mid] as number) <= now) low = mid + 1;
        else high = mid;
    }
    return times[low - 1] ?? Number.NEGATIVE_INFINITY;
}

// ---------------------------------------------------------------------------
// Editors
// ---------------------------------------------------------------------------

export const TV_ORDERS: readonly { value: TvOrder; label: string }[] = [
    { value: 'random', label: 'Random' },
    { value: 'newest', label: 'Newest additions first' },
    { value: 'oldest', label: 'Oldest additions first' },
    { value: 'release_newest', label: 'Latest releases first' },
    { value: 'release_oldest', label: 'Oldest releases first' },
    { value: 'most_viewed', label: 'Most viewed first' },
    { value: 'least_viewed', label: 'Least viewed first' },
    { value: 'longest', label: 'Longest first' },
    { value: 'shortest', label: 'Shortest first' },
    { value: 'title', label: 'By title' },
];

export const TV_ORIENTATIONS = [
    { value: '', label: 'Any' },
    { value: 'portrait', label: 'Vertical' },
    { value: 'landscape', label: 'Horizontal' },
    { value: 'square', label: 'Square' },
] as const;

export const TV_SHORT_MODES: readonly { value: TvShortMode; label: string; hint: string }[] = [
    { value: 'block', label: 'In blocks', hint: 'Shown as one programme in the guide' },
    { value: 'mix', label: 'Like any video', hint: 'One programme each' },
    { value: 'skip', label: 'Never', hint: 'Left out of the channels' },
];

/** Icons offered for a channel (the server accepts any heroicons name). */
export const TV_CHANNEL_ICONS: readonly string[] = [
    'heroicons:tv',
    'heroicons:film',
    'heroicons:play-circle',
    'heroicons:device-phone-mobile',
    'heroicons:clock',
    'heroicons:moon',
    'heroicons:sun',
    'heroicons:sparkles',
    'heroicons:bolt',
    'heroicons:fire',
    'heroicons:heart',
    'heroicons:star',
    'heroicons:musical-note',
    'heroicons:camera',
    'heroicons:users',
    'heroicons:trophy',
];

/** Weekdays, Monday first as they are shown (values: 0 is Sunday). */
export const TV_WEEKDAYS = [
    { value: 1, label: 'Mon' },
    { value: 2, label: 'Tue' },
    { value: 3, label: 'Wed' },
    { value: 4, label: 'Thu' },
    { value: 5, label: 'Fri' },
    { value: 6, label: 'Sat' },
    { value: 0, label: 'Sun' },
] as const;

export function describeDays(days: readonly number[]): string {
    const has = (list: number[]) =>
        list.length === days.length && list.every((d) => days.includes(d));
    if (days.length === 7) return 'Every day';
    if (has([1, 2, 3, 4, 5])) return 'Weekdays';
    if (has([0, 6])) return 'Weekends';
    return TV_WEEKDAYS.filter((d) => days.includes(d.value))
        .map((d) => d.label)
        .join(', ');
}

export function describeSlot(slot: TvSlot): string {
    const nextDay = slot.end <= slot.start ? ' (next day)' : '';
    return `${describeDays(slot.days)}, ${slot.start} to ${slot.end}${nextDay}`;
}

/** Rules of a channel in words, one line per criterion. */
export function describeTvRules(rules: TvRules): string[] {
    const out = describeSmartRules({ ...rules.filters, sort: undefined }).map((line) =>
        // The dates of the scene search are those of the additions
        line.replace(/^Released /, 'Added '),
    );
    if (rules.orientation) {
        const shape = TV_ORIENTATIONS.find((o) => o.value === rules.orientation);
        out.push(`${shape?.label ?? rules.orientation} videos`);
    }
    if (rules.min_year && rules.max_year)
        out.push(`Released from ${rules.min_year} to ${rules.max_year}`);
    else if (rules.min_year) out.push(`Released since ${rules.min_year}`);
    else if (rules.max_year) out.push(`Released until ${rules.max_year}`);
    if (out.length === 0) out.push('Every video');
    out.push(TV_ORDERS.find((o) => o.value === (rules.order || 'random'))?.label ?? 'Random');
    return out;
}

/**
 * The filters a channel keeps: a channel is the same for everyone, so the criteria about the
 * viewer's own activity are dropped, as are the file sizes and the sort (the channel has its
 * own order). `dropped` tells whether some were.
 */
export function neutralFilters(filters: SavedSearchFilters): {
    filters: SavedSearchFilters;
    dropped: boolean;
} {
    const kept: SavedSearchFilters = { ...filters };
    for (const key of [
        'watched',
        'rated',
        'liked',
        'has_markers',
        'min_rating',
        'max_rating',
        'min_jizz_count',
        'max_jizz_count',
        'selected_marker_labels',
        'min_size',
        'max_size',
        'sort',
    ] as const)
        Reflect.deleteProperty(kept, key);
    const dropped =
        smartRulesArePersonal({ ...filters, sort: undefined }) ||
        !!filters.min_size ||
        !!filters.max_size;
    return { filters: kept, dropped };
}

/** A number field of an option: empty means "as the instance". */
export function optionalNumber(value: unknown): number | undefined {
    if (value === '' || value === null || value === undefined) return undefined;
    const n = Number(value);
    return Number.isFinite(n) && n >= 0 ? Math.floor(n) : undefined;
}

/** Length of time in words: "45 s", "3 min", "2 h 30". */
export function formatLength(seconds: number): string {
    if (seconds < 60) return `${Math.round(seconds)} s`;
    const minutes = Math.round(seconds / 60);
    if (minutes < 60) return `${minutes} min`;
    const rest = minutes % 60;
    return `${Math.floor(minutes / 60)} h${rest ? ` ${String(rest).padStart(2, '0')}` : ''}`;
}
