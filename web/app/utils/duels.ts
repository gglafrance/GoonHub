// Duels (docs/DUELS.md): keys, the rounds of a tournament, how sure a rank is. Pure functions,
// tests in web/tests/duels.test.ts. The bracket mirrors internal/core/duel_bracket.go.
import type { DuelBracket, DuelProgress, DuelResult, ItemRank, RankedItem } from '~/types/duels';

/** Pairs asked at once and kept ready: the one shown and the ones preloaded. */
export const DUEL_QUEUE_SIZE = 3;

export type DuelAction = DuelResult | 'undo' | 'hear_left' | 'hear_right';

/** Shortcuts of the duel page. */
export const DUEL_SHORTCUTS: { action: DuelAction; keys: string[]; description: string }[] = [
    { action: 'left', keys: ['←', '1'], description: 'Prefer the left one' },
    { action: 'right', keys: ['→', '2'], description: 'Prefer the right one' },
    { action: 'tie', keys: ['↑', '3'], description: 'Tie' },
    { action: 'skip', keys: ['↓', '4'], description: 'Skip: they cannot be compared' },
    { action: 'undo', keys: ['Backspace', 'U'], description: 'Undo the last answer' },
    { action: 'hear_left', keys: ['Q', 'A'], description: 'Hear the left one' },
    { action: 'hear_right', keys: ['E', 'D'], description: 'Hear the right one' },
];

const KEY_ACTIONS: Record<string, DuelAction> = {
    arrowleft: 'left',
    '1': 'left',
    arrowright: 'right',
    '2': 'right',
    arrowup: 'tie',
    '3': 'tie',
    arrowdown: 'skip',
    '4': 'skip',
    backspace: 'undo',
    u: 'undo',
    q: 'hear_left',
    a: 'hear_left',
    e: 'hear_right',
    d: 'hear_right',
};

/** The action of a key; none with Ctrl, Alt or Meta (browser and app shortcuts). */
export function duelKeyAction(e: {
    key: string;
    ctrlKey?: boolean;
    altKey?: boolean;
    metaKey?: boolean;
}): DuelAction | null {
    if (e.ctrlKey || e.altKey || e.metaKey) return null;
    return KEY_ACTIONS[e.key.toLowerCase()] ?? null;
}

/** Whether an answer is possible: a match of a tournament needs a winner. */
export function duelAnswerAllowed(mode: string, result: DuelResult): boolean {
    return mode !== 'bracket' || result === 'left' || result === 'right';
}

/** The entrants of a match, 0 while a side is not known. */
export function bracketSides(b: DuelBracket, match: number): [number, number] {
    const half = b.entrants.length / 2;
    if (match < half) return [b.entrants[2 * match] ?? 0, b.entrants[2 * match + 1] ?? 0];
    const child = 2 * (match - half);
    return [b.winners[child] ?? 0, b.winners[child + 1] ?? 0];
}

/** The next match to play, -1 once the final is decided. */
export function bracketNext(b: DuelBracket): number {
    return b.winners.indexOf(0);
}

export interface BracketMatch {
    match: number;
    sides: [number, number];
    winner: number;
}

export interface BracketRound {
    name: string;
    matches: BracketMatch[];
}

const ROUND_NAMES: Record<number, string> = { 1: 'Final', 2: 'Semi-finals', 4: 'Quarter-finals' };

/** The matches round after round. */
export function bracketRounds(b: DuelBracket): BracketRound[] {
    const rounds: BracketRound[] = [];
    let first = 0;
    for (let size = b.entrants.length / 2; size >= 1; size /= 2) {
        const matches: BracketMatch[] = [];
        for (let match = first; match < first + size; match++) {
            matches.push({ match, sides: bracketSides(b, match), winner: b.winners[match] ?? 0 });
        }
        rounds.push({ name: ROUND_NAMES[size] ?? `Round of ${size * 2}`, matches });
        first += size;
    }
    return rounds;
}

/** The round of a match: "Semi-finals, match 2 of 2". */
export function bracketMatchLabel(b: DuelBracket, match: number): string {
    for (const round of bracketRounds(b)) {
        const i = round.matches.findIndex((m) => m.match === match);
        if (i < 0) continue;
        return round.matches.length === 1
            ? round.name
            : `${round.name}, match ${i + 1} of ${round.matches.length}`;
    }
    return '';
}

/** The winner of a finished tournament. */
export function bracketChampion(b: DuelBracket): RankedItem | null {
    const id = b.winners[b.winners.length - 1];
    return (id && b.items.find((i) => i.id === id)) || null;
}

/** "Ranking 62% settled, about 140 duels left". */
export function duelProgressText(p: DuelProgress): string {
    if (p.percent >= 100 || p.duels_left <= 0) return 'Ranking settled';
    return `Ranking ${p.percent}% settled, about ${p.duels_left} duel${p.duels_left === 1 ? '' : 's'} left`;
}

/** How far a rating can be trusted, in words: never a rank without enough duels. */
export function rankConfidence(r: Pick<ItemRank, 'duels' | 'reliable'>, minDuels: number): string {
    if (r.reliable) return 'Reliable';
    if (r.duels === 0) return 'Never compared';
    if (r.duels < minDuels) {
        const left = minDuels - r.duels;
        return `${left} more duel${left === 1 ? '' : 's'} needed`;
    }
    return 'Still uncertain';
}

/** A change of rating: "+32", "-8", "0". */
export function ratingDelta(before: number, after: number): string {
    const d = Math.round(after) - Math.round(before);
    return d > 0 ? `+${d}` : String(d);
}

/** A random id (UUID v4) for an answer; also on plain http, where randomUUID does not exist. */
export function newClientId(): string {
    const b = crypto.getRandomValues(new Uint8Array(16));
    b[6] = (b[6]! & 0x0f) | 0x40;
    b[8] = (b[8]! & 0x3f) | 0x80;
    const hex = Array.from(b, (v) => v.toString(16).padStart(2, '0')).join('');
    return [
        hex.slice(0, 8),
        hex.slice(8, 12),
        hex.slice(12, 16),
        hex.slice(16, 20),
        hex.slice(20),
    ].join('-');
}

/** Whether a playing video turned out to have no sound; false while unknown. */
export function videoIsSilent(el: HTMLVideoElement): boolean {
    const v = el as HTMLVideoElement & {
        webkitAudioDecodedByteCount?: number;
        mozHasAudio?: boolean;
    };
    if (typeof v.mozHasAudio === 'boolean') return !v.mozHasAudio;
    if (typeof v.webkitAudioDecodedByteCount === 'number') {
        return v.webkitAudioDecodedByteCount === 0;
    }
    return false;
}
