// Tracker index (docs/TRACKER_INDEX.md): the user's accounts on private trackers, their local
// index and its search (Torrents > Search), and their settings (Settings > Torrents > Trackers).

export type TrackerAuthKind = 'cookie' | 'credentials';
export type TrackerAccountStatus = 'ok' | 'signed_out' | 'error' | '';
export type TrackerDetailsMode = 'off' | 'new' | 'all';
export type TrackerSearchMode = 'smart' | 'words' | 'exact';
export type TrackerSort =
    | 'relevance'
    | 'added'
    | 'seeders'
    | 'leechers'
    | 'size'
    | 'snatched'
    | 'title';
export type TrackerExclusionField = 'tag' | 'category' | 'keyword' | 'uploader';
export type TrackerExclusionScope = 'search' | 'index';
export type TrackerProxyScheme = 'socks5h' | 'socks5' | 'http' | 'https';
export type TrackerCrawlAction =
    | 'run_now'
    | 'pause'
    | 'resume'
    | 'restart_backfill'
    | 'retry_details'
    | 'purge';

/** A category of a tracker (`parent` empty for a main category). */
export interface TrackerCategory {
    id: string;
    name: string;
    parent?: string;
}

/** What the driver says about a tracker. */
export interface TrackerDriverInfo {
    id: string;
    name: string;
    base_url: string;
    auth: TrackerAuthKind[];
    tags_in_list: boolean;
    categories: TrackerCategory[];
    notes: string[] | null;
}

export interface TrackerCrawlView {
    running: boolean;
    activity: string;
    paused: boolean;
    backfill_done: boolean;
    backfill_pages: number;
    backfill_started_at: string | null;
    backfill_finished_at: string | null;
    remote_total: number;
    last_refresh_at: string | null;
    last_refresh_new: number;
    next_refresh_at: string | null;
    last_error: string;
    last_error_at: string | null;
}

export interface TrackerIndexStats {
    torrents: number;
    with_details: number;
    details_queued: number;
    excluded: number;
    newest?: string | null;
}

/** An account of a supported tracker (configured or not). */
export interface TrackerAccountView {
    tracker: string;
    info: TrackerDriverInfo;
    configured: boolean;
    id?: number;
    enabled: boolean;
    auth_kind: TrackerAuthKind | '';
    has_username: boolean;
    has_password: boolean;
    has_cookies: boolean;
    user_agent: string;
    proxy_id: number | null;
    index_enabled: boolean;
    request_interval_ms: number;
    refresh_minutes: number;
    details_mode: TrackerDetailsMode;
    resync_days: number;
    account_name: string;
    status: TrackerAccountStatus;
    last_error: string;
    last_check_at: string | null;
    crawl?: TrackerCrawlView;
    stats?: TrackerIndexStats;
}

/** PUT /admin/torrents/indexer/accounts/:tracker (and the test body). Secrets (user name,
 * password, cookies): omitted = keep, "" = clear. */
export interface TrackerAccountInput {
    enabled: boolean;
    auth_kind: TrackerAuthKind;
    username?: string;
    password?: string;
    cookies?: string;
    user_agent: string;
    proxy_id: number | null;
    index_enabled: boolean;
    request_interval_ms: number;
    refresh_minutes: number;
    details_mode: TrackerDetailsMode;
    resync_days: number;
}

/** Sign-in part of the account form (secrets: undefined = keep, "" = clear). */
export interface TrackerSignInForm {
    auth_kind: TrackerAuthKind;
    username: string | undefined;
    password: string | undefined;
    cookies: string | undefined;
    user_agent: string;
    proxy_id: number | null;
}

/** Index settings of the account form (the interval in seconds). */
export interface TrackerIndexForm {
    index_enabled: boolean;
    interval_seconds: number;
    refresh_minutes: number;
    details_mode: TrackerDetailsMode;
    resync_days: number;
}

export interface TrackerTestResult {
    ok: boolean;
    error?: string;
    code?: string;
    account?: { username: string; facts?: Record<string, string> };
    total: number;
    latency_ms: number;
}

export interface TrackerCrawlResult {
    ok: boolean;
    reset?: number;
    deleted?: number;
}

export interface TrackerProxyView {
    id: number;
    name: string;
    scheme: TrackerProxyScheme;
    host: string;
    port: number;
    username: string;
    has_password: boolean;
    used_by: string[] | null;
    updated_at: string;
}

export interface TrackerProxyInput {
    name: string;
    scheme: TrackerProxyScheme;
    host: string;
    port: number;
    username: string;
    password?: string;
}

export interface TrackerProxyTestResult {
    ok: boolean;
    error?: string;
    latency_ms: number;
    exit_ip?: string;
}

export interface TrackerExclusionView {
    id: number;
    /** "" for every tracker */
    tracker: string;
    field: TrackerExclusionField;
    value: string;
    scope: TrackerExclusionScope;
    created_at: string;
}

export interface TrackerExclusionInput {
    tracker: string;
    field: TrackerExclusionField;
    value: string;
    scope: TrackerExclusionScope;
    dry_run?: boolean;
}

export interface TrackerExclusionResult {
    rule?: TrackerExclusionView;
    matching: number;
    excluded: number;
}

// --- search ---

export interface TrackerImage {
    thumb?: string;
    full?: string;
}

/** The qBittorrent torrent a tracker torrent matches (state from the live snapshot). */
export interface TrackerClientMatch {
    /** GoonHub id of the torrent (/torrents/<id>) */
    id: number;
    torrent_id: string;
    name: string;
    /** id, name_size, or added (added from the search page, before the next search) */
    method: 'id' | 'name_size' | 'added' | string;
    /** 0..1 */
    progress: number;
    /** qBittorrent state */
    state: string;
    /** bytes/s */
    dlspeed: number;
}

/** Live values of a qBittorrent torrent (torrent:updated events), over `in_client`. */
export interface TrackerClientLive {
    progress: number;
    state: string;
    dlspeed: number;
}

/** A torrent of the index or of a live search. */
export interface TrackerTorrent {
    key: string;
    tracker: string;
    tracker_name: string;
    external_id: string;
    title: string;
    category: string;
    category_name: string;
    subcategories: string[] | null;
    tags: string[] | null;
    tags_known: boolean;
    description: string;
    size: number;
    size_exact: boolean;
    file_count: number;
    seeders: number;
    leechers: number;
    snatched: number;
    uploader?: string;
    added_at: string | null;
    freeleech: boolean;
    images: TrackerImage[] | null;
    extra?: Record<string, string>;
    details_url: string;
    source: 'index' | 'live';
    has_details: boolean;
    in_client?: TrackerClientMatch;
    /** In the wishlist of the user asking (wishlist_id: the item) */
    wishlisted?: boolean;
    wishlist_id?: number;
}

export interface TrackerFile {
    path: string;
    size: number;
}

/** GET /torrents/indexer/torrents/:tracker/:eid */
export interface TrackerTorrentDetail extends TrackerTorrent {
    files?: TrackerFile[];
    files_known: boolean;
    details_fetched_at?: string;
    first_seen_at?: string;
    last_seen_at?: string;
}

export interface TrackerSearchAccount {
    tracker: string;
    name: string;
    mode: 'index' | 'live';
    complete: boolean;
    indexed: number;
    remote: number;
}

export interface TrackerIndexSection {
    items: TrackerTorrent[] | null;
    total: number;
    capped: boolean;
    page: number;
    per_page: number;
}

export interface TrackerLiveSection {
    tracker: string;
    items: TrackerTorrent[] | null;
    total: number;
    next?: string;
    error?: string;
    code?: string;
    filtered: number;
}

export interface TrackerTextQueryView {
    mode: TrackerSearchMode;
    uses_syntax: boolean;
    clauses: {
        terms: { field?: string; text: string; quoted?: boolean }[];
        exclude?: boolean;
    }[];
    ignored?: string[];
}

export interface TrackerSearchResponse {
    accounts: TrackerSearchAccount[];
    index?: TrackerIndexSection;
    live: TrackerLiveSection[] | null;
    sort: string;
    text_query?: TrackerTextQueryView;
}

export interface TrackerFacetGroup {
    tracker: string;
    name: string;
    categories: TrackerCategory[];
    counts: Record<string, number>;
}

export interface TrackerFacets {
    categories: TrackerFacetGroup[];
    tags: { value: string; label?: string; count: number }[];
}

/** The search state (URL query <-> API params, utils/trackerIndex.ts). */
export interface TrackerSearchState {
    q: string;
    mode: TrackerSearchMode;
    trackers: string[];
    source: '' | 'live';
    categories: string[];
    tags: string[];
    excludeTags: string[];
    /** GB, 0 = none */
    sizeMin: number;
    sizeMax: number;
    addedAfter: string;
    addedBefore: string;
    minSeeders: number;
    freeleech: boolean;
    hideDead: boolean;
    showExcluded: boolean;
    sort: TrackerSort;
    order: 'asc' | 'desc';
    page: number;
}

/** GET /torrents/indexer/search params (`cursor` = next page of live sections). */
export interface TrackerSearchParams extends TrackerSearchState {
    perPage?: number;
    cursor?: Record<string, string>;
}

/** A saved search of Torrents > Search: the URL query of the page under a name. */
export interface TrackerSavedSearch {
    id: number;
    name: string;
    params: Record<string, string[]>;
    is_default: boolean;
    updated_at: string;
}

export interface TrackerSavedSearchInput {
    name: string;
    params: Record<string, string[]>;
    is_default: boolean;
}

/** An item of the wishlist (GET /torrents/indexer/wishlist): the copied title, size and
 * category, and the indexed torrent when the index has it. */
export interface TrackerWishlistItem {
    id: number;
    key: string;
    tracker: string;
    tracker_name: string;
    external_id: string;
    title: string;
    size: number;
    category_name: string;
    note: string;
    status: 'wanted' | 'gone';
    gone_at?: string;
    checked_at?: string;
    created_at: string;
    details_url: string;
    torrent?: TrackerTorrent;
    in_client?: TrackerClientMatch;
}

/** State filter of the wishlist page. */
export type TrackerWishlistState = 'all' | 'none' | 'downloading' | 'downloaded' | 'gone';
