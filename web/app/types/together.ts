// Goon2gether: synchronized watch lobbies (contract: docs/GOON2GETHER.md, protocol v5).

export type LobbyVisibility = 'public' | 'private';

/** What happens when the item playing reaches its end. */
export type AutoNextMode = 'stop' | 'next' | 'repeat_one' | 'repeat_queue';

export interface TogetherUserRef {
    id: number;
    username: string;
}

/**
 * Who did something in a room. An anonymous member comes with a null id and "Anonymous #N"
 * (moderators get the real id and username, with `anonymous` set).
 */
export interface TogetherMemberRef {
    id: number | null;
    username: string;
    anonymous?: boolean;
    anon_number?: number | null;
}

/** Lobby summary of the REST API (lobby browser, create, join). */
export interface LobbySummary {
    id: string;
    name: string;
    visibility: LobbyVisibility;
    host: TogetherUserRef | null;
    online_count: number;
    queue_length: number;
    now_playing: { scene_id: number; title?: string; label: string | null } | null;
    control_open: boolean;
    queue_open: boolean;
    wait_for_all: boolean;
    max_members: number;
    auto_next: AutoNextMode;
    is_member: boolean;
    /** the user is an anonymous member of the lobby */
    anonymous: boolean;
    invite_code?: string;
    created_at: string;
}

/** A scene (or a range of it) to queue. */
export interface QueueItemInput {
    scene_id: number;
    start?: number | null;
    end?: number | null;
    label?: string | null;
}

export interface CreateLobbyInput {
    name?: string;
    visibility?: LobbyVisibility;
    control_open?: boolean;
    queue_open?: boolean;
    wait_for_all?: boolean;
    max_members?: number;
    auto_next?: AutoNextMode;
    items?: QueueItemInput[];
}

export interface Emote {
    id: number;
    name: string;
    url: string;
    width: number;
    height: number;
    animated: boolean;
}

/** Lobby settings as seen in the room. */
export interface LobbyInfo {
    id: string;
    name: string;
    visibility: LobbyVisibility;
    host_id: number | null;
    control_open: boolean;
    queue_open: boolean;
    wait_for_all: boolean;
    max_members: number;
    auto_next: AutoNextMode;
    invite_code: string;
}

/**
 * A member. Anonymous members have a null user_id and "Anonymous #N" as username, except for
 * moderators (real identity, `anonymous` set).
 */
export interface LobbyMember {
    user_id: number | null;
    username: string;
    anonymous: boolean;
    anon_number: number | null;
    host: boolean;
    control: boolean;
    online: boolean;
    connections: number;
    buffering: boolean;
    joined_at: string;
}

export interface QueueItem {
    id: number;
    scene_id: number;
    title: string;
    duration: number;
    start: number | null;
    end: number | null;
    label: string | null;
    added_by: TogetherMemberRef | null;
}

/** How a history entry ended: played to the end at least once, or skipped before. */
export type HistoryOutcome = 'completed' | 'skipped';

/**
 * An item the lobby played (protocol v4): the queue item fields, when its play started and
 * ended (Unix ms), how it ended, and whether its scene can still be queued (not trashed).
 */
export interface HistoryEntry {
    id: number;
    scene_id: number;
    title: string;
    duration: number;
    start: number | null;
    end: number | null;
    label: string | null;
    added_by: TogetherMemberRef | null;
    started_at: number;
    ended_at: number;
    outcome: HistoryOutcome;
    available: boolean;
}

/** Server-authoritative playback state. */
export interface PlaybackState {
    item_id: number | null;
    playing: boolean;
    hold: boolean;
    /** seconds, at server_time */
    position: number;
    /** Unix ms of the server clock */
    server_time: number;
    rate: number;
    seq: number;
}

/**
 * One reaction key of a chat message (protocol v3): an emoji or `:name:` of a server emote,
 * the count and who reacted (anonymous members redacted like elsewhere).
 */
export interface ChatReaction {
    emote: string;
    count: number;
    users: TogetherMemberRef[];
}

export interface ChatMessage {
    id: number;
    user_id: number | null;
    username: string | null;
    anonymous?: boolean;
    anon_number?: number | null;
    text: string;
    at: number;
    system: boolean;
    // omitted when there is none
    reactions?: ChatReaction[];
}

export interface TogetherConfig {
    drift_threshold: number;
    drift_nudge: boolean;
    hold_timeout_ms: number;
    chat_max_length: number;
    end_grace: number;
    chat_max_reaction_kinds: number;
    chat_max_reactions_per_user: number;
    /** history entries kept per lobby (protocol v4, 0: no history) */
    history_max: number;
    /** roulette limits (protocol v5), null when the roulette is off on the server */
    roulette?: RouletteConfig | null;
}

/** Roulette limits of the server (protocol v5). */
export interface RouletteConfig {
    max_vetoes: number;
    veto_min_seconds: number;
    veto_max_seconds: number;
    reveal_ms: number;
}

/**
 * Watch filter of a spin: no filter, skip what every member present watched, or only what
 * nobody present watched.
 */
export type RouletteWatched = 'any' | 'not_all' | 'none';

/** Veto budget of a member: per round, or for the whole session of the lobby. */
export type RouletteVetoScope = 'round' | 'session';

/** What happens to the accepted scene: plays next, or at once. */
export type RouletteThen = 'next' | 'now';

export interface RouletteSettings {
    vetoes: number;
    veto_scope: RouletteVetoScope;
    veto_seconds: number;
    then: RouletteThen;
}

export interface RouletteTagRef {
    id: number;
    name: string;
}

/** Filters of the last spin (durations in seconds). */
export interface RouletteFilters {
    include_tags: RouletteTagRef[];
    exclude_tags: RouletteTagRef[];
    min_duration: number | null;
    max_duration: number | null;
    min_rating: number | null;
    watched: RouletteWatched;
}

/** Filters sent with roulette_spin (tag ids, durations in seconds). */
export interface RouletteFiltersInput {
    include_tags: number[];
    exclude_tags: number[];
    min_duration: number | null;
    max_duration: number | null;
    min_rating: number | null;
    watched: RouletteWatched;
}

export interface RouletteCard {
    scene_id: number;
    title: string;
}

/** A scene drawn: its reveal reel and timing (server Unix ms). */
export interface RouletteDraw {
    id: number;
    scene_id: number;
    title: string;
    duration: number;
    /** shared tags and actors it has (why it was drawn) */
    tags: string[];
    actors: string[];
    reel: RouletteCard[];
    winner: number;
    at: number;
    reveal_until: number;
    veto_until: number;
}

export interface RouletteVeto {
    by: TogetherMemberRef;
    scene_id: number;
    title: string;
    at: number;
}

export type RoulettePhase = 'veto' | 'accepted' | 'cancelled' | 'exhausted' | 'failed';

/** How the shared taste was built: in common, everyone together, or no taste (random). */
export type RouletteTaste = 'shared' | 'union' | 'none';

export interface RouletteRound {
    id: number;
    phase: RoulettePhase;
    spun_by: TogetherMemberRef;
    then: RouletteThen;
    taste: RouletteTaste;
    draw: RouletteDraw | null;
    draws: number;
    max_draws: number;
    vetoes: RouletteVeto[];
    ended_at: number | null;
}

export interface RouletteVetoCount {
    by: TogetherMemberRef;
    count: number;
}

/** The roulette of a lobby (protocol v5). */
export interface RouletteState {
    settings: RouletteSettings;
    filters: RouletteFilters;
    round: RouletteRound | null;
    /** vetoes used per member in the current scope (round or session) */
    vetoes_used: RouletteVetoCount[];
    /** a spin is being drawn */
    spinning: boolean;
}

export interface WelcomeMessage {
    t: 'welcome';
    v: number;
    server_time: number;
    you: {
        user_id: number;
        username: string;
        moderate: boolean;
        anonymous: boolean;
        anon_number: number | null;
    };
    config: TogetherConfig;
    lobby: LobbyInfo;
    members: LobbyMember[];
    queue: QueueItem[];
    suggestions: QueueItem[];
    state: PlaybackState;
    chat: ChatMessage[];
    /** the lobby closes at this time (Unix ms) for inactivity unless something happens */
    closing_at: number | null;
    /** the played items, newest first (protocol v4) */
    history?: HistoryEntry[];
    /** the roulette (protocol v5), null when it is off */
    roulette?: RouletteState | null;
}

export type ByeReason = 'kicked' | 'banned' | 'closed' | 'forbidden' | 'left' | 'inactive';

export interface ReactionMessage {
    t: 'reaction';
    user_id: number | null;
    username: string;
    anonymous?: boolean;
    anon_number?: number | null;
    emote: string;
}

export type ServerMessage =
    | WelcomeMessage
    | { t: 'state'; state: PlaybackState }
    | { t: 'queue'; queue: QueueItem[]; suggestions: QueueItem[] }
    | { t: 'members'; members: LobbyMember[] }
    | { t: 'lobby'; lobby: LobbyInfo }
    | { t: 'chat'; message: ChatMessage }
    | { t: 'chat_deleted'; id: number }
    | { t: 'chat_reactions'; id: number; reactions: ChatReaction[] }
    | { t: 'history_add'; entry: HistoryEntry }
    | { t: 'roulette'; roulette: RouletteState }
    | ReactionMessage
    | { t: 'emotes' }
    | { t: 'pong'; id: number; c: number; s: number }
    | { t: 'error'; code: string; message: string; ref?: string }
    | { t: 'bye'; reason: ByeReason }
    | { t: 'closing'; at: number | null; reason?: 'inactive' };

export interface LobbySettingsInput {
    name?: string;
    visibility?: LobbyVisibility;
    control_open?: boolean;
    queue_open?: boolean;
    wait_for_all?: boolean;
    max_members?: number;
}

export type ClientMessage =
    | { t: 'ping'; id: number; c: number }
    | { t: 'play'; position?: number }
    | { t: 'pause'; position?: number }
    | { t: 'seek'; position: number }
    | { t: 'rate'; rate: number }
    | { t: 'skip' }
    | { t: 'play_item'; item_id: number }
    | { t: 'ended'; item_id: number }
    | { t: 'status'; buffering: boolean; seq: number; item_id: number | null }
    // play_now (control): the items go first and the first one plays at once
    | { t: 'queue_add'; items: QueueItemInput[]; play_now?: boolean }
    | { t: 'queue_remove'; item_id: number }
    | { t: 'queue_move'; item_id: number; index: number }
    | { t: 'suggestion_accept'; item_id: number }
    | { t: 'suggestion_reject'; item_id: number }
    | { t: 'chat'; text: string }
    | { t: 'chat_delete'; id: number }
    | { t: 'chat_react'; id: number; emote: string }
    | { t: 'chat_unreact'; id: number; emote: string }
    | { t: 'reaction'; emote: string }
    | ({ t: 'settings' } & LobbySettingsInput)
    | ({ t: 'grant_control' } & MemberTarget)
    | ({ t: 'revoke_control' } & MemberTarget)
    | ({ t: 'transfer_host' } & MemberTarget)
    | ({ t: 'kick'; ban?: boolean } & MemberTarget)
    | { t: 'auto_next'; mode: AutoNextMode }
    | { t: 'keep_open' }
    | { t: 'roulette_spin'; filters?: RouletteFiltersInput }
    | { t: 'roulette_veto'; draw: number }
    | { t: 'roulette_cancel' }
    | ({ t: 'roulette_settings' } & Partial<RouletteSettings>);

/** The member a command is about: by user id, or by number for an anonymous member. */
export type MemberTarget = { user_id: number } | { anon: number };

/** Connection status of the room socket. */
export type SocketStatus = 'connecting' | 'open' | 'reconnecting' | 'closed';
