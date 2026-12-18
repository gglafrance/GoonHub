// RSS feeds, auto-download rules and performer follows of qBittorrent (docs/TORRENTS.md,
// "Seeding policies, trackers and RSS"). Feed URLs carry passkeys: only torrents:rss holders
// get them.
import type { TorrentAddOptions } from '~/types/torrents';

export interface TorrentRssArticle {
    id: string;
    title: string;
    date?: string;
    /** Redacted link of the article page */
    link?: string;
    is_read: boolean;
    has_torrent: boolean;
    is_magnet: boolean;
    description?: string;
}

export interface TorrentRssFeed {
    /** Place in the qBittorrent tree, "\" separated */
    path: string;
    name: string;
    uid: string;
    url: string;
    host: string;
    title?: string;
    last_build_date?: string;
    is_loading: boolean;
    has_error: boolean;
    article_count: number;
    unread_count: number;
    articles?: TorrentRssArticle[];
}

export interface TorrentRssRule {
    name: string;
    enabled: boolean;
    must_contain: string;
    must_not_contain: string;
    use_regex: boolean;
    episode_filter: string;
    smart_filter: boolean;
    /** Feed URLs */
    feeds: string[];
    ignore_days: number;
    last_match?: string;
    category: string;
    add_stopped: boolean | null;
    storage_path_id: number | null;
    save_path?: string;
    follow_actor_id?: number;
}

export interface TorrentRssRuleInput {
    name: string;
    enabled: boolean;
    must_contain: string;
    must_not_contain: string;
    use_regex: boolean;
    episode_filter: string;
    smart_filter: boolean;
    feeds: string[];
    ignore_days: number;
    category: string | null;
    storage_path_id: number | null;
    add_stopped: boolean;
}

export interface TorrentRssFollow {
    id: number;
    actor_id: number;
    rule_name: string;
    synced_names: string[];
    synced_at: string | null;
    sync_error: string;
    created_at: string;
    actor_name: string;
    actor_uuid: string;
    current_names: string[];
    out_of_date: boolean;
}

export interface TorrentRssFollowInput {
    actor_id: number;
    feeds: string[];
    must_not_contain: string;
    category: string | null;
    storage_path_id: number | null;
    add_stopped: boolean;
    enabled?: boolean;
}

/** GET /torrents/rss */
export interface TorrentRssOverview {
    feeds: TorrentRssFeed[];
    rules: TorrentRssRule[];
    follows: TorrentRssFollow[];
    options: TorrentAddOptions;
}

export interface TorrentRssMatch {
    feed: string;
    feed_name: string;
    article_id: string;
    title: string;
    date?: string;
}

export interface TorrentRssPreview {
    matches: TorrentRssMatch[];
    total: number;
    scanned: number;
    error?: string;
}
