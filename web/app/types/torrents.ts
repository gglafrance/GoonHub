// API shapes of the qBittorrent integration (docs/TORRENTS.md). Sizes are only present with
// files:view_size, paths with files:view_paths, tracker URLs with torrents:trackers.

/** GET /torrents/status: live state of the integration. */
export interface TorrentIntegrationStatus {
    enabled: boolean;
    configured: boolean;
    connected: boolean;
    error?: string;
    version?: string;
    webapi_version?: string;
    last_sync_at?: string;
    torrent_count: number;
    /** Load on qBittorrent: average answer time, busy when slow (pages show synced data). */
    client_latency_ms?: number;
    busy?: boolean;
    /** Current poll interval (longer while qBittorrent is slow). */
    poll_interval_ms?: number;
    /** Torrents whose files were never read yet (read while qBittorrent is responsive). */
    files_pending?: number;
}

export interface TorrentCategory {
    name: string;
    savePath: string;
}

/** One torrent of GET /torrents. */
export interface TorrentListItem {
    id: number;
    torrent_id: string;
    info_hash_v1: string;
    info_hash_v2: string;
    name: string;
    state: string;
    progress: number;
    dlspeed: number;
    upspeed: number;
    eta: number;
    ratio: number;
    num_seeds: number;
    num_leechs: number;
    num_complete: number;
    num_incomplete: number;
    category: string;
    tags: string[];
    tracker_host: string;
    private: boolean;
    auto_tmm: boolean;
    seeding_time: number;
    availability: number;
    added_at: string | null;
    completed_at: string | null;
    file_count: number;
    linked_count: number;
    /** Present in qBittorrent */
    live: boolean;
    /** Gone from qBittorrent (row and archive kept) */
    removed: boolean;
    added_by_user_id?: number;
    size?: number;
    total_size?: number;
    downloaded?: number;
    uploaded?: number;
    amount_left?: number;
    save_path?: string;
    storage_path_id?: number | null;
}

/** Global transfer state (list and torrent:transfer). */
export interface TorrentTransfer {
    dl_speed: number;
    up_speed: number;
    dl_limit: number;
    up_limit: number;
    alt_speed: boolean;
    connection_status: string;
    free_space: number;
    dl_session?: number;
    up_session?: number;
    alltime_dl?: number;
    alltime_ul?: number;
}

/** GET /torrents */
export interface TorrentListResponse {
    torrents: TorrentListItem[];
    categories: TorrentCategory[];
    tags: string[];
    trackers: string[];
    transfer: TorrentTransfer;
    status: TorrentIntegrationStatus;
}

/** Live torrents/properties of qBittorrent (paths and sizes emptied without permission). */
export interface TorrentProperties {
    save_path: string;
    download_path: string;
    creation_date: number;
    piece_size: number;
    comment: string;
    total_wasted: number;
    total_uploaded: number;
    total_downloaded: number;
    up_limit: number;
    dl_limit: number;
    time_elapsed: number;
    seeding_time: number;
    nb_connections: number;
    nb_connections_limit: number;
    share_ratio: number;
    addition_date: number;
    completion_date: number;
    created_by: string;
    dl_speed_avg: number;
    dl_speed: number;
    eta: number;
    last_seen: number;
    peers: number;
    peers_total: number;
    pieces_have: number;
    pieces_num: number;
    reannounce: number;
    seeds: number;
    seeds_total: number;
    total_size: number;
    up_speed_avg: number;
    up_speed: number;
    is_private: boolean;
}

/** GET /torrents/:id */
export interface TorrentDetail extends TorrentListItem {
    comment: string;
    created_by: string;
    creation_date: string | null;
    piece_length: number;
    has_metainfo: boolean;
    has_metadata: boolean;
    seq_dl: boolean;
    f_l_piece_prio: boolean;
    force_start: boolean;
    super_seeding: boolean;
    dl_limit: number;
    up_limit: number;
    ratio_limit: number;
    seeding_time_limit: number;
    inactive_seeding_time_limit: number;
    last_activity: number;
    time_active: number;
    popularity: number;
    properties?: TorrentProperties;
    local_content_path?: string;
    magnet_uri?: string;
}

/** One file of GET /torrents/:id/files. */
export interface TorrentFileItem {
    index: number;
    path: string;
    progress: number;
    priority: number;
    availability: number;
    first_piece: number;
    last_piece: number;
    scene_id?: number;
    link_method?: string;
    /** The linked scene is in the trash: the watch page does not open it. */
    scene_trashed?: boolean;
    size?: number;
    local_path?: string;
}

export interface TorrentFilesResponse {
    files: TorrentFileItem[];
    /** Read from qBittorrent for this request. */
    live: boolean;
    /** live, snapshot (the last sync, synced_at) or stored (database rows). */
    source: 'live' | 'snapshot' | 'stored';
    synced_at?: string;
}

/** qBittorrent file priorities. */
export type TorrentFilePriority = 0 | 1 | 6 | 7;

export interface TorrentTrackerItem {
    /** Full announce URL with torrents:trackers, else the host */
    url: string;
    host: string;
    status: number;
    tier: number;
    num_peers: number;
    num_seeds: number;
    num_leeches: number;
    num_downloaded: number;
    msg: string;
}

/** GET /torrents/:id/pieces: one digit per piece (0 missing, 1 downloading, 2 have). */
export interface TorrentPieces {
    piece_length: number;
    states: string;
}

export type TorrentAnnotationTone = 'info' | 'success' | 'warning' | 'danger';

/** A badge of the Add dialog (from the annotators registered server side). */
export interface TorrentAnnotation {
    source: string;
    kind: string;
    label: string;
    tone: TorrentAnnotationTone;
    detail?: string;
    scene_id?: number;
    data?: Record<string, unknown>;
    /** Suggests not downloading the file: unticked by default */
    deselect?: boolean;
}

export interface TorrentAnnotations {
    torrent: TorrentAnnotation[];
    files: Record<number, TorrentAnnotation[]>;
}

export interface TorrentInspectFile {
    index: number;
    path: string;
    size?: number;
    first_piece: number;
    last_piece: number;
}

/** One result of POST /torrents/inspect. */
export interface TorrentInspectItem {
    token?: string;
    source: 'file' | 'magnet';
    filename?: string;
    magnet?: string;
    error?: string;
    torrent_id?: string;
    info_hash_v1?: string;
    info_hash_v2?: string;
    name?: string;
    version?: number;
    has_metadata: boolean;
    total_size?: number;
    piece_length?: number;
    file_count: number;
    private: boolean;
    tracker_host?: string;
    comment?: string;
    created_by?: string;
    creation_date?: string;
    files: TorrentInspectFile[];
    already_in_client: boolean;
    existing_id?: number;
    annotations: TorrentAnnotations;
}

/** One torrent of POST /torrents/add. */
export interface TorrentAddItem {
    token?: string;
    magnet?: string;
    /** Selected file indexes (absent = every file; never for magnets) */
    selected?: number[];
    storage_path_id?: number | null;
    category?: string | null;
    tags?: string[];
    mode?: string;
    sequential_download?: boolean;
    first_last_piece_prio?: boolean;
}

export interface TorrentAddResult {
    token?: string;
    magnet?: string;
    ok: boolean;
    error?: string;
    id?: number;
    torrent_id?: string;
    name?: string;
}

/** A start mode of the Add dialog ("start", "stopped", or registered by a feature). */
export interface TorrentAddMode {
    id: string;
    label: string;
    description: string;
    permission?: string;
}

export interface TorrentStorageOption {
    id: number;
    name: string;
    read_only: boolean;
    path?: string;
    qbit_path?: string;
}

/** GET /torrents/add-options */
export interface TorrentAddOptions {
    storage_paths: TorrentStorageOption[];
    default_storage_path_id: number | null;
    categories: TorrentCategory[];
    default_category: string;
    tags: string[];
    modes: TorrentAddMode[];
}

export interface TorrentPathMapping {
    qbit_path: string;
    storage_path_id: number;
}

/** GET /admin/torrents/settings (the password is never sent). */
export interface TorrentSettingsView {
    enabled: boolean;
    base_url: string;
    username: string;
    has_password: boolean;
    password_from_env: boolean;
    poll_interval_ms: number;
    default_category: string;
    default_storage_path_id: number | null;
    path_mappings: TorrentPathMapping[];
    updated_at: string;
}

export interface TorrentSettingsResponse {
    settings: TorrentSettingsView;
    status: TorrentIntegrationStatus;
}

/** PUT /admin/torrents/settings. password: absent keeps the stored one. */
export interface TorrentSettingsUpdate {
    enabled: boolean;
    base_url: string;
    username: string;
    password?: string;
    clear_password?: boolean;
    poll_interval_ms: number;
    default_category: string;
    default_storage_path_id: number | null;
    path_mappings: TorrentPathMapping[];
}

/** POST /admin/torrents/settings/test */
export interface TorrentConnectionTest {
    ok: boolean;
    error?: string;
    version?: string;
    webapi_version?: string;
    default_save_path?: string;
    categories?: TorrentCategory[];
}

/** GET /admin/torrents/preferences */
export interface TorrentPreferences {
    preferences: Record<string, unknown>;
    secret_keys: string[];
    locked_keys: string[];
}

export interface TorrentShareLimits {
    ratio_limit: number;
    seeding_time_limit: number;
    inactive_seeding_time_limit: number;
}

/** SSE torrent:updated item (no path; sizes are in `sizes`). */
export interface TorrentLiveItem {
    id: number;
    torrent_id: string;
    name: string;
    state: string;
    progress: number;
    dlspeed: number;
    upspeed: number;
    eta: number;
    ratio: number;
    num_seeds: number;
    num_leechs: number;
    category: string;
    tags: string[];
    seeding_time: number;
    availability: number;
    completion_on: number;
}

export interface TorrentLiveSizes {
    size: number;
    total_size: number;
    downloaded: number;
    uploaded: number;
    amount_left: number;
}

/** SSE torrent:updated data */
export interface TorrentUpdatedEvent {
    torrents?: TorrentLiveItem[];
    /** Present with files:view_size */
    sizes?: Record<string, TorrentLiveSizes>;
}
