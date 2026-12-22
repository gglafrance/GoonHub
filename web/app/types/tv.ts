// TV channels (docs/TV_CHANNELS.md): the API shapes of /api/v1/tv and /api/v1/admin/tv.
import type { MessageReaction } from './messages';
import type { SavedSearchFilters } from './saved_search';

export interface TvStatus {
    enabled: boolean;
    server_time: string;
    bumper: boolean;
    count_views: boolean;
    count_after_seconds: number;
    share_activity: boolean;
    show_viewers: boolean;
    guide_enabled: boolean;
    guide_hours: number;
    horizon_hours: number;
    allow_restart: boolean;
    personal_enabled: boolean;
    /** Live side, for the channels that have it too */
    chat_enabled: boolean;
    reactions_enabled: boolean;
    chat_max_length: number;
    /** Quick bar: emoji, or `:name:` of a server emote */
    reaction_emojis: string[];
    /** Caps of the reactions on one message */
    chat_reaction_limits: { max_kinds: number; max_per_user: number };
}

/** A message of the chat of a channel; `rev` grows when its reactions change. */
export interface TvChatMessage {
    id: number;
    rev: number;
    user: { id: number; username: string; display_name: string; avatar_version: number };
    text: string;
    /** Unix milliseconds */
    at: number;
    reactions: MessageReaction[];
}

/** Answer to the heartbeat of a tab. */
export interface TvPulse {
    /** null: the instance does not show it */
    viewers: number | null;
    /** Revision of the chat, 0 when nothing was said */
    chat_rev: number;
}

export interface TvChannel {
    id: number;
    number: number;
    name: string;
    description: string;
    icon: string;
    /** #rrggbb, '' for the accent of the theme */
    color: string;
    personal: boolean;
    /** 0: no logo */
    logo_version: number;
    /** The channel has them on (the instance must too) */
    chat_enabled: boolean;
    reactions_enabled: boolean;
}

/** unavailable: a video that is gone, about to be replaced (only its times are known) */
export type TvEntryKind = 'scene' | 'block' | 'unavailable';

/** A programme: a video, or a block of `count` short ones (the scene is the first of them). */
export interface TvEntry {
    kind: TvEntryKind;
    starts_at: string;
    ends_at: string;
    count: number;
    scene_id?: number;
    title?: string;
    duration?: number;
    width?: number;
    height?: number;
    has_thumbnail?: boolean;
    thumbnail_version?: number;
}

export interface TvChannelNow extends TvChannel {
    /** null: off air */
    now: TvEntry | null;
    next: TvEntry | null;
    /** absent when the instance does not show it */
    viewers?: number;
}

export interface TvChannelsResponse {
    server_time: string;
    channels: TvChannelNow[];
}

/** The programme on a channel and the following ones, one by one. */
export interface TvTuneResponse {
    server_time: string;
    channel: TvChannel;
    programmes: TvEntry[];
}

export interface TvGuideChannel extends TvChannel {
    entries: TvEntry[];
}

export interface TvGuideResponse {
    server_time: string;
    from: string;
    to: string;
    channels: TvGuideChannel[];
}

export type TvOrder =
    | 'random'
    | 'newest'
    | 'oldest'
    | 'release_newest'
    | 'release_oldest'
    | 'most_viewed'
    | 'least_viewed'
    | 'longest'
    | 'shortest'
    | 'title';

export type TvOrientation = '' | 'portrait' | 'landscape' | 'square';

export type TvShortMode = 'mix' | 'block' | 'skip';

/** What a channel, or one of its time slots, airs. */
export interface TvRules {
    filters: SavedSearchFilters;
    min_year?: number;
    max_year?: number;
    orientation?: TvOrientation;
    order?: TvOrder;
}

/** Days are 0 (Sunday) to 6, times HH:MM in the time zone of the instance. */
export interface TvSlot {
    name: string;
    days: number[];
    start: string;
    end: string;
    rules: TvRules;
}

/** Settings of the instance replaced for one channel (absent: the instance's). */
export interface TvChannelOptions {
    min_duration?: number;
    max_duration?: number;
    short_mode?: TvShortMode;
    repeat_hours?: number;
    gap_seconds?: number;
}

export type TvAudience = 'everyone' | 'roles';

/** A channel as its editors see it. */
export interface TvEditorChannel extends TvChannel {
    enabled: boolean;
    audience: TvAudience;
    roles: string[];
    rules: TvRules;
    slots: TvSlot[];
    options: TvChannelOptions;
    outdated: boolean;
    schedule_error: string;
    generated_at: string | null;
    updated_at: string;
}

export interface TvTemplate {
    key: string;
    name: string;
    description: string;
    icon: string;
    color: string;
}

export interface TvEditorDefaults {
    time_zone: string;
    min_duration: number;
    max_duration: number;
    short_mode: TvShortMode;
    short_max_seconds: number;
    repeat_hours: number;
    gap_seconds: number;
}

export interface TvEditorResponse {
    channels: TvEditorChannel[];
    max_channels: number;
    roles: string[];
    templates: TvTemplate[];
    defaults: TvEditorDefaults;
}

/** Fields sent when a channel is created, changed or previewed. */
export interface TvChannelBody {
    name?: string;
    number?: number;
    description?: string;
    icon?: string;
    color?: string;
    enabled?: boolean;
    chat_enabled?: boolean;
    reactions_enabled?: boolean;
    audience?: TvAudience;
    roles?: string[];
    rules?: TvRules;
    slots?: TvSlot[];
    options?: TvChannelOptions;
    /** Seed of a preview: the saved schedule is then the one it showed */
    seed?: number;
}

export interface TvPreview {
    seed: number;
    from: string;
    until: string;
    /** slot -1: the channel's own rules */
    rules: { slot: number; matching: number; usable: number }[];
    entries: TvEntry[];
    programmes: number;
    scenes: number;
    repeats: number;
    off_air_seconds: number;
}

/** Settings of the instance (Settings > TV). */
export interface TvSettings {
    enabled: boolean;
    time_zone: string;
    horizon_hours: number;
    repeat_hours: number;
    min_duration: number;
    max_duration: number;
    short_mode: TvShortMode;
    short_max_seconds: number;
    short_block_minutes: number;
    gap_seconds: number;
    bumper: boolean;
    overrun_minutes: number;
    count_views: boolean;
    count_after_seconds: number;
    share_activity: boolean;
    show_viewers: boolean;
    guide_enabled: boolean;
    guide_hours: number;
    allow_restart: boolean;
    max_channels: number;
    personal_enabled: boolean;
    max_personal_per_user: number;
    chat_enabled: boolean;
    chat_history: number;
    chat_max_length: number;
    chat_rate_limit: number;
    reactions_enabled: boolean;
    reaction_rate_limit: number;
    reaction_emojis: string[];
}
