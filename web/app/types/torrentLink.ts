// API shapes of the link feature of the qBittorrent integration (docs/TORRENTS.md): torrent
// files linked to library scenes, verification, adoption ("seed what I already have"),
// backfill, the scene Source tab and the link settings. Sizes are only present with
// files:view_size, paths with files:view_paths, scene titles with scenes:view.

export type TorrentLinkMethod = 'path' | 'pieces' | 'pieces_root' | 'oshash' | 'manual';
export type TorrentLinkLevel = 'sampled' | 'full';

/** One file of GET /torrents/:id/library. */
export interface TorrentLibraryFile {
    index: number;
    path: string;
    size?: number;
    progress: number;
    priority: number;
    scene_id: number | null;
    /** Only with scenes:view */
    scene_title?: string;
    scene_trashed?: boolean;
    link_method: TorrentLinkMethod | null;
    /** Piece verification level reached (null = not piece-verified) */
    link_level: TorrentLinkLevel | null;
    linked_at: string | null;
    /** Only with files:view_paths (GoonHub path of the library file) */
    linked_path?: string;
    /** Linked to a copy of the scene, not its main file */
    is_copy: boolean;
    /** Last automatic deep check that found nothing */
    checked_at: string | null;
}

export type TorrentLinkTaskState = 'idle' | 'queued' | 'running' | 'done' | 'failed';

export interface TorrentLinkTask {
    state: TorrentLinkTaskState;
    /** 'link' | 'verify' | '' */
    kind: string;
    done: number;
    total: number;
    linked: number;
    error?: string;
    finished_at?: string;
}

export type TorrentAdoptionState = 'checking' | 'seeding' | 'stopped' | 'failed';

export interface TorrentAdoptionStatus {
    state: TorrentAdoptionState;
    message: string;
    adopted: number[];
    failed: number[];
    updated_at: string;
}

export interface TorrentLibrarySummary {
    file_count: number;
    linked: number;
    unlinked: number;
    verified_full: number;
}

/** GET /torrents/:id/library */
export interface TorrentLibraryResponse {
    files: TorrentLibraryFile[];
    summary: TorrentLibrarySummary;
    task: TorrentLinkTask;
    adoption: TorrentAdoptionStatus | null;
    has_metainfo: boolean;
}

export interface TorrentAdoptionFile {
    index: number;
    path: string;
    scene_id: number;
    scene_title?: string;
    /** files:view_paths */
    target?: string;
    rename: boolean;
    method: TorrentLinkMethod;
    level: TorrentLinkLevel | null;
}

/** POST /torrents/:id/adopt */
export interface TorrentAdoptionPlan {
    /** false = refused (see refusals) */
    ok: boolean;
    /** true when not a dry run and it was applied */
    applied: boolean;
    refusals: string[];
    warnings: string[];
    /** files:view_paths */
    save_path?: string;
    files: TorrentAdoptionFile[];
    skipped: { index: number; path: string; reason: string }[];
}

export interface TorrentAdoptRequest {
    dry_run: boolean;
    start?: boolean;
    deselect_failed?: boolean;
}

export interface TorrentBackfillLinked {
    path: number;
    pieces: number;
    pieces_root: number;
    oshash: number;
}

/** GET/POST /torrents/link/backfill */
export interface TorrentBackfillStatus {
    running: boolean;
    deep: boolean;
    cancelled: boolean;
    started_at?: string;
    finished_at?: string;
    total_torrents: number;
    done_torrents: number;
    files_checked: number;
    linked: TorrentBackfillLinked;
    errors: number;
    last_error?: string;
}

export interface TorrentSourceFile {
    index: number;
    path: string;
    size?: number;
    local_path?: string;
    link_method: TorrentLinkMethod | null;
    link_level: TorrentLinkLevel | null;
    priority: number;
    progress: number;
    is_copy: boolean;
}

/** One torrent of GET /torrents/scenes/:sceneId/source */
export interface TorrentSourceItem {
    id: number;
    torrent_id: string;
    name: string;
    state: string;
    progress: number;
    ratio: number;
    seeding_time: number;
    uploaded?: number;
    tracker_host: string;
    category: string;
    in_client: boolean;
    files: TorrentSourceFile[];
}

export interface TorrentTrackerRule {
    host: string;
    tags: string[];
    studio: string;
}

export type TorrentNameUse = 'off' | 'title' | 'description';

export interface TorrentInheritanceRules {
    category_as_tag: boolean;
    tags_as_tags: boolean;
    tag_prefix: string;
    tracker_rules: TorrentTrackerRule[];
    comment_as_source_url: boolean;
    torrent_name: TorrentNameUse;
}

export type TorrentDeletionSync = 'off' | 'deselect' | 'deselect_stop';

/** GET/PUT /admin/torrents/link-settings */
export interface TorrentLinkSettings {
    auto_link: boolean;
    auto_import: boolean;
    import_extensions: string[];
    deletion_sync: TorrentDeletionSync;
    inheritance: TorrentInheritanceRules;
    /** Response only: the library scanner's video extensions */
    default_extensions?: string[];
    /** Response only: tracker hosts known to GoonHub */
    trackers?: string[];
}
