// Pure helpers of Swipe Match (docs/SWIPE_MATCH.md). Tests in web/tests/swipe.test.ts.
import type {
    SwipeCard,
    SwipeEndReason,
    SwipeInviteBlocker,
    SwipeSession,
    SwipeSourceKind,
    SwipeVote,
} from '~/types/swipe';

/** Swipe Match SSE events, all targeted at the participants (also listed in sse-worker.js). */
export const SWIPE_SSE_EVENTS = [
    'swipe:invited',
    'swipe:invitations_changed',
    'swipe:match',
    'swipe:progress',
    'swipe:session',
    'swipe:removed',
] as const;

/** Cards asked at once, and the number left under which more are asked. */
export const SWIPE_DECK_PAGE = 12;
export const SWIPE_DECK_REFILL = 5;
/** Cards kept on screen: the one to swipe and those seen behind it. */
export const SWIPE_STACK_SIZE = 3;

export const swipePath = (id: string) => `/match/${encodeURIComponent(id)}`;

export const isSwipePath = (path: string) => /^\/match\/[^/]+/.test(path);

// --- gesture ---

/** Share of the card width (height for the super like) a drag must cover to count. */
const DISTANCE_X = 0.28;
const DISTANCE_Y = 0.22;
/** A flick counts below the distance, from this speed (px/ms) and this many pixels. */
const FLICK_SPEED = 0.5;
const FLICK_MIN = 40;
/** Movement under which a press is a tap. */
export const SWIPE_TAP_SLOP = 8;

export interface SwipeDrag {
    dx: number;
    dy: number;
    // speed at the end of the gesture, px/ms
    vx: number;
    vy: number;
    width: number;
    height: number;
}

/** What letting go of the card means: right yes, left no, up super like, null back in place. */
export function swipeDecision(d: SwipeDrag): SwipeVote | null {
    const ax = Math.abs(d.dx);
    const ay = Math.abs(d.dy);
    if (d.dy < 0 && ay > ax) {
        const flick = d.vy < -FLICK_SPEED && ay > FLICK_MIN;
        return ay > d.height * DISTANCE_Y || flick ? 'super' : null;
    }
    // A flick back toward the middle cancels
    const flick =
        Math.abs(d.vx) > FLICK_SPEED && ax > FLICK_MIN && Math.sign(d.vx) === Math.sign(d.dx);
    const back = Math.abs(d.vx) > FLICK_SPEED && Math.sign(d.vx) !== Math.sign(d.dx);
    if (!flick && (back || ax <= d.width * DISTANCE_X)) return null;
    return d.dx > 0 ? 'yes' : 'no';
}

/** The vote a drag is heading to and how close it is (0-1), for the stamps on the card. */
export function swipeHint(d: Pick<SwipeDrag, 'dx' | 'dy' | 'width' | 'height'>): {
    vote: SwipeVote | null;
    strength: number;
} {
    const ax = Math.abs(d.dx);
    const ay = Math.abs(d.dy);
    if (Math.max(ax, ay) < SWIPE_TAP_SLOP) return { vote: null, strength: 0 };
    if (d.dy < 0 && ay > ax)
        return { vote: 'super', strength: Math.min(1, ay / (d.height * DISTANCE_Y || 1)) };
    return {
        vote: d.dx > 0 ? 'yes' : 'no',
        strength: Math.min(1, ax / (d.width * DISTANCE_X || 1)),
    };
}

/** Where a tap on the video lands: the outer thirds seek, the middle toggles the sound. */
export function swipeTapZone(x: number, width: number): 'back' | 'sound' | 'forward' {
    if (x < width / 3) return 'back';
    return x > (width * 2) / 3 ? 'forward' : 'sound';
}

// --- keyboard ---

export const SWIPE_SHORTCUTS: { keys: string[]; description: string }[] = [
    { keys: ['←'], description: 'No' },
    { keys: ['→'], description: 'Yes' },
    { keys: ['↑'], description: 'Super like' },
    { keys: ['Z', 'Backspace'], description: 'Undo the last vote' },
    { keys: ['M'], description: 'Sound of the preview on / off' },
    { keys: [',', '.'], description: 'Seek the preview back / forward' },
];

export type SwipeKeyAction = SwipeVote | 'undo' | 'sound' | 'back' | 'forward';

const KEY_ACTIONS: Record<string, SwipeKeyAction> = {
    ArrowLeft: 'no',
    ArrowRight: 'yes',
    ArrowUp: 'super',
    Backspace: 'undo',
    z: 'undo',
    m: 'sound',
    ',': 'back',
    '.': 'forward',
};

/** The action of a key press on the swipe screen; null with a modifier or a held key. */
export function swipeKeyAction(
    e: Pick<KeyboardEvent, 'key' | 'ctrlKey' | 'metaKey' | 'altKey' | 'repeat'>,
): SwipeKeyAction | null {
    if (e.ctrlKey || e.metaKey || e.altKey || e.repeat) return null;
    return KEY_ACTIONS[e.key.length === 1 ? e.key.toLowerCase() : e.key] ?? null;
}

// --- queue of cards ---

/**
 * Adds the cards of a new page after the ones already there, without those just voted (their
 * vote may not have reached the server when it answered).
 */
export function mergeSwipeCards(
    queue: readonly SwipeCard[],
    page: readonly SwipeCard[],
    votedIds: ReadonlySet<number>,
): SwipeCard[] {
    const known = new Set(queue.map((c) => c.id));
    return [...queue, ...page.filter((c) => !known.has(c.id) && !votedIds.has(c.id))];
}

/** Delay before sending a vote again after a network error. */
export const swipeRetryDelay = (attempt: number) => Math.min(15000, 800 * 2 ** attempt);

/** Code (SWIPE_*) of an API error, '' without one. */
export function swipeErrorCode(e: unknown): string {
    const body = (e as { body?: { code?: unknown } } | null)?.body;
    return typeof body?.code === 'string' ? body.code : '';
}

/** Whether sending the same request again may work: no answer, or the server is in trouble. */
export function isSwipeRetryable(e: unknown): boolean {
    const status = (e as { status?: unknown } | null)?.status;
    if (typeof status !== 'number') return !(e instanceof Error && e.message === 'Unauthorized');
    return status === 408 || status === 429 || status >= 500;
}

// --- texts ---

export const SWIPE_SOURCES: {
    value: SwipeSourceKind;
    label: string;
    hint: string;
    icon: string;
}[] = [
    {
        value: 'mix',
        label: 'Mix',
        hint: 'What you all tend to like, and surprises',
        icon: 'heroicons:sparkles',
    },
    {
        value: 'unwatched',
        label: 'New to everyone',
        hint: 'Videos nobody here has watched',
        icon: 'heroicons:eye-slash',
    },
    {
        value: 'library',
        label: 'Whole library',
        hint: 'Anything, at random',
        icon: 'heroicons:film',
    },
    {
        value: 'search',
        label: 'Saved search',
        hint: 'The results of one of your searches',
        icon: 'heroicons:magnifying-glass',
    },
    {
        value: 'playlist',
        label: 'Playlist',
        hint: 'The videos of a playlist',
        icon: 'heroicons:queue-list',
    },
];

export const swipeSourceLabel = (kind: SwipeSourceKind) =>
    SWIPE_SOURCES.find((s) => s.value === kind)?.label ?? 'Videos';

export function swipeEndLabel(reason: SwipeEndReason | undefined): string {
    if (reason === 'expired') return 'Expired';
    if (reason === 'alone') return 'Everyone left';
    return 'Ended';
}

export function swipeBlockerLabel(reason: SwipeInviteBlocker | undefined): string {
    switch (reason) {
        case 'member':
            return 'Already in';
        case 'privacy':
            return 'Invitations off';
        case 'permission':
            return 'No access';
        default:
            return 'Friends only';
    }
}

/** "3 d left", "5 h left", "12 min left". */
export function swipeTimeLeft(expiresAt: string, now: number = Date.now()): string {
    const minutes = Math.max(0, Math.ceil((Date.parse(expiresAt) - now) / 60000));
    if (minutes >= 48 * 60) return `${Math.floor(minutes / 1440)} d left`;
    if (minutes >= 60) return `${Math.floor(minutes / 60)} h left`;
    return `${minutes} min left`;
}

export const swipeUserName = (u: { username: string; display_name?: string }) =>
    u.display_name || u.username;

/** Who else is in a session: "Alex, Sam and 2 more". */
export function swipePeopleLabel(names: readonly string[]): string {
    if (names.length === 0) return 'Nobody else';
    if (names.length === 1) return names[0]!;
    if (names.length === 2) return `${names[0]} and ${names[1]}`;
    if (names.length === 3) return `${names[0]}, ${names[1]} and ${names[2]}`;
    return `${names[0]}, ${names[1]} and ${names.length - 2} more`;
}

/** Sessions of the list: invitations to answer, those going on, the ones that are over. */
export function groupSwipeSessions(sessions: readonly SwipeSession[]) {
    return {
        invitations: sessions.filter((s) => s.running && !s.joined),
        running: sessions.filter((s) => s.running && s.joined),
        over: sessions.filter((s) => !s.running),
    };
}
