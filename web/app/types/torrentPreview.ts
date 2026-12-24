// Torrent previews (docs/TORRENTS.md, "Previews"): images first, gallery, video peeks.

export type TorrentPeekStatus = 'queued' | 'downloading' | 'extracting' | 'ready' | 'failed';

export interface TorrentPeek {
    status: TorrentPeekStatus;
    error?: string;
    frames: number;
    head_bytes: number;
    tail_bytes: number;
    /** share of the awaited pieces downloaded (0..1) */
    progress: number;
    started_at?: string;
    finished_at?: string;
    updated_at: string;
}

export interface TorrentPreviewImage {
    index: number;
    name: string;
    complete: boolean;
    progress: number;
    priority: number;
    /** the video the image is about (name heuristics) */
    video_index?: number;
    size?: number;
}

export type TorrentPreviewFolderKind = 'sheets' | 'thumbs' | 'other';

export interface TorrentPreviewFolder {
    path: string;
    kind: TorrentPreviewFolderKind;
    images: TorrentPreviewImage[];
    complete: number;
    video_index?: number;
}

export interface TorrentPreviewVideo {
    index: number;
    path: string;
    progress: number;
    priority: number;
    scene_id?: number;
    image_count: number;
    peek?: TorrentPeek;
    discardable: boolean;
    size?: number;
}

export interface TorrentPreviewSession {
    active: boolean;
    mode: '' | 'add' | 'fetch';
    user_id?: number;
    started_at?: string;
    can_apply_selection: boolean;
}

export interface TorrentPreviewView {
    torrent_id: number;
    live: boolean;
    session: TorrentPreviewSession;
    images: { total: number; complete: number; wanted: number; size?: number; done?: number };
    folders: TorrentPreviewFolder[];
    videos: TorrentPreviewVideo[];
    /** the files the user wants (without what the preview raised) */
    selection: number[];
    /** something downloads for the preview: refresh */
    active: boolean;
}

export interface TorrentImageCount {
    images: number;
    complete: number;
}

export interface TorrentPreviewSettings {
    peek_head_mib: number;
    peek_tail_mib: number;
    peek_frames: number;
    max_concurrent_peeks: number;
    peek_timeout_minutes: number;
    cache_max_mib: number;
    image_extensions: string[];
    cache_bytes: number;
    updated_at?: string;
}

export type TorrentPreviewSettingsUpdate = Omit<
    TorrentPreviewSettings,
    'cache_bytes' | 'updated_at'
>;
