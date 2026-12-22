// Live side of the TV channels (docs/TV_CHANNELS.md): the chat kept in step with the server, and
// the reactions of a short moment spread into what floats over the video. Pure helpers, unit
// tested in web/tests/tvLive.test.ts; the state is composables/useTvLive.ts.
import type { ChatMessage } from '~/types/together';
import type { TvChatMessage } from '~/types/tv';

/** Messages kept in the page, the most a server can be set to keep. */
export const TV_CHAT_KEPT = 500;

/** Most reactions floated for one event. */
export const TV_REACTIONS_FLOATED = 12;

/** Adds a message, or replaces it by a newer revision; a deleted one never comes back. */
export function upsertTvMessage(
    list: readonly TvChatMessage[],
    message: TvChatMessage,
    deleted: ReadonlySet<number>,
): TvChatMessage[] {
    if (deleted.has(message.id)) return [...list];
    const known = list.find((m) => m.id === message.id);
    if (known && known.rev >= message.rev) return [...list];
    return [...list.filter((m) => m.id !== message.id), message]
        .sort((a, b) => a.id - b.id)
        .slice(-TV_CHAT_KEPT);
}

/**
 * What the server has at revision `rev`, with the events that came since: a message only known
 * here and older than that was deleted meanwhile.
 */
export function mergeTvChat(
    local: readonly TvChatMessage[],
    snapshot: readonly TvChatMessage[],
    rev: number,
    deleted: ReadonlySet<number>,
): TvChatMessage[] {
    const base = snapshot.filter((m) => !deleted.has(m.id));
    return local
        .filter((m) => m.rev > rev)
        .reduce((list, m) => upsertTvMessage(list, m, deleted), base);
}

/** The message as the shared chat line shows it. */
export function tvChatLine(m: TvChatMessage): ChatMessage {
    return {
        id: m.id,
        user_id: m.user.id,
        username: m.user.display_name || m.user.username,
        text: m.text,
        at: m.at,
        system: false,
    };
}

/** The reactions to float for these counts: each kind at least once, then by their number. */
export function spreadReactions(
    counts: Record<string, number>,
    max = TV_REACTIONS_FLOATED,
): string[] {
    const kinds = Object.entries(counts)
        .filter(([, n]) => n > 0)
        .sort((a, b) => b[1] - a[1])
        .slice(0, max);
    const total = kinds.reduce((sum, [, n]) => sum + n, 0);
    if (total <= max) return kinds.flatMap(([key, n]) => Array<string>(n).fill(key));
    const room = max - kinds.length;
    return kinds.flatMap(([key, n]) => Array<string>(1 + Math.floor((room * n) / total)).fill(key));
}
