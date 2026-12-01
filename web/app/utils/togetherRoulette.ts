// Goon2gether roulette (docs/GOON2GETHER.md "Roulette", protocol v5): what the room shows of a
// round (reveal reel, veto countdown, vetoes left) and the filters form. Pure helpers, tests in
// web/tests/togetherRoulette.test.ts.
import type {
    RouletteCard,
    RouletteDraw,
    RouletteFilters,
    RouletteFiltersInput,
    RouletteRound,
    RouletteState,
    RouletteTaste,
    RouletteWatched,
} from '~/types/together';
import { isSelf } from './together';

/** How long an ended round stays on screen (ms of the server clock). */
export const ROULETTE_RESULT_MS = 6000;

/** Times the reel goes round before it stops on the winner. */
export const REEL_LOOPS = 4;

export const ROULETTE_WATCHED_OPTIONS: { value: RouletteWatched; label: string }[] = [
    { value: 'not_all', label: 'Skip what everyone has seen' },
    { value: 'none', label: 'Unwatched by everyone' },
    { value: 'any', label: 'Watched or not' },
];

export const ROULETTE_RATING_OPTIONS: { value: number | null; label: string }[] = [
    { value: null, label: 'Any rating' },
    { value: 3, label: '3 stars and up' },
    { value: 3.5, label: '3.5 stars and up' },
    { value: 4, label: '4 stars and up' },
    { value: 4.5, label: '4.5 stars and up' },
];

/** A round waits for vetoes. */
export function roundActive(round: RouletteRound | null | undefined): boolean {
    return !!round && round.phase === 'veto' && !!round.draw;
}

/**
 * Whether the room shows the round: while it waits for vetoes, and for a few seconds after it
 * ended (not an old round of a welcome snapshot).
 */
export function roundVisible(round: RouletteRound | null | undefined, serverNow: number): boolean {
    if (!round) return false;
    if (roundActive(round)) return true;
    return round.ended_at != null && serverNow - round.ended_at < ROULETTE_RESULT_MS;
}

/** Progress of the reveal, 0 to 1 (1 once over, or at once when the motion is reduced). */
export function revealProgress(
    draw: RouletteDraw,
    serverNow: number,
    reducedMotion = false,
): number {
    if (reducedMotion) return 1;
    const span = draw.reveal_until - draw.at;
    if (span <= 0) return 1;
    return Math.min(1, Math.max(0, (serverNow - draw.at) / span));
}

/** Seconds left to veto (0 when over). */
export function vetoSecondsLeft(draw: RouletteDraw, serverNow: number): number {
    return Math.max(0, Math.ceil((draw.veto_until - serverNow) / 1000));
}

/** Share of the veto window left, 1 to 0 (0 before the reveal ends counts as full). */
export function vetoWindowLeft(draw: RouletteDraw, serverNow: number): number {
    const span = draw.veto_until - draw.reveal_until;
    if (span <= 0) return 0;
    if (serverNow <= draw.reveal_until) return 1;
    return Math.min(1, Math.max(0, (draw.veto_until - serverNow) / span));
}

/** Vetoes the signed-in member may still use (in the current scope). */
export function vetoesLeft(
    state: RouletteState,
    you: { user_id: number; anon_number: number | null } | null,
): number {
    if (!you) return 0;
    const used = state.vetoes_used.find((v) => isSelf(v.by.id, v.by.anon_number, you));
    return Math.max(0, state.settings.vetoes - (used?.count ?? 0));
}

/**
 * The reel as laid out: the scenes repeated REEL_LOOPS times, and the index where it stops
 * (the winner in the last loop).
 */
export function reelStrip(
    reel: readonly RouletteCard[],
    winner: number,
    loops = REEL_LOOPS,
): { cards: RouletteCard[]; target: number } {
    if (reel.length === 0) return { cards: [], target: 0 };
    const n = Math.max(1, loops);
    const cards: RouletteCard[] = [];
    for (let i = 0; i < n; i++) cards.push(...reel);
    const w = Math.min(Math.max(0, winner), reel.length - 1);
    return { cards, target: (n - 1) * reel.length + w };
}

/** Ease out (quartic): fast at first, slowing down on the winner. */
export function easeOutQuart(p: number): number {
    const x = Math.min(1, Math.max(0, p));
    return 1 - Math.pow(1 - x, 4);
}

/**
 * Scroll offset of the reel (px) at a reveal progress: the target card ends centered in a
 * viewport of `viewport` px, cards are `step` px apart (width + gap) and `card` px wide.
 */
export function reelOffset(
    progress: number,
    target: number,
    step: number,
    card: number,
    viewport: number,
): number {
    const end = target * step + card / 2 - viewport / 2;
    return easeOutQuart(progress) * end;
}

/** Label of how the shared taste was built. */
export function tasteLabel(taste: RouletteTaste): string {
    switch (taste) {
        case 'shared':
            return 'From your shared tastes';
        case 'union':
            return 'Mixing everyone’s tastes';
        default:
            return 'Random pick: no tastes to go on yet';
    }
}

/** The filters as sent with roulette_spin. */
export function filtersInput(f: RouletteFilters): RouletteFiltersInput {
    return {
        include_tags: f.include_tags.map((t) => t.id),
        exclude_tags: f.exclude_tags.map((t) => t.id),
        min_duration: f.min_duration,
        max_duration: f.max_duration,
        min_rating: f.min_rating,
        watched: f.watched,
    };
}

/** Minutes typed in the form to seconds (empty or not positive: no bound). */
export function minutesToSeconds(value: string | number | null | undefined): number | null {
    if (value === null || value === undefined || value === '') return null;
    const n = Number(value);
    if (!Number.isFinite(n) || n <= 0) return null;
    return Math.round(n * 60);
}

/** Seconds to minutes for the form ('' for no bound). */
export function secondsToMinutes(value: number | null | undefined): string {
    if (!value || value <= 0) return '';
    return String(Math.round((value / 60) * 10) / 10);
}

/** Problem of the filters form (null when it can be sent). */
export function filtersProblem(f: RouletteFiltersInput): string | null {
    if (f.include_tags.some((id) => f.exclude_tags.includes(id)))
        return 'A tag cannot be both included and excluded';
    if (f.min_duration && f.max_duration && f.max_duration < f.min_duration)
        return 'The longest duration is shorter than the shortest one';
    if (f.include_tags.length > 10) return 'Include at most 10 tags';
    if (f.exclude_tags.length > 20) return 'Exclude at most 20 tags';
    return null;
}

/** Short summary of the filters (for the spin button title), '' without any. */
export function filtersSummary(f: RouletteFilters): string {
    const parts: string[] = [];
    if (f.include_tags.length) parts.push(`with ${f.include_tags.map((t) => t.name).join(', ')}`);
    if (f.exclude_tags.length)
        parts.push(`without ${f.exclude_tags.map((t) => t.name).join(', ')}`);
    if (f.min_duration) parts.push(`${secondsToMinutes(f.min_duration)} min or more`);
    if (f.max_duration) parts.push(`${secondsToMinutes(f.max_duration)} min or less`);
    if (f.min_rating) parts.push(`rated ${f.min_rating}+`);
    if (f.watched === 'none') parts.push('unwatched');
    return parts.join(' · ');
}
