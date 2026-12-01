// Helpers of the torrent previews (components/torrents/preview/*, docs/TORRENTS.md
// "Previews"): image and frame URLs, the flat order of the gallery (lightbox navigation), the
// videos an image selection points to, peek labels. Tests in web/tests/torrentPreview.test.ts.
import type {
    TorrentPeek,
    TorrentPeekStatus,
    TorrentPreviewFolder,
    TorrentPreviewFolderKind,
    TorrentPreviewImage,
} from '~/types/torrentPreview';

export type TorrentImageSize = 'thumb' | 'large';

/** URL of the resized image of an image file of a torrent. */
export function torrentImageUrl(
    torrentId: number,
    index: number,
    size: TorrentImageSize = 'thumb',
) {
    return `/api/v1/torrents/${torrentId}/preview/images/${index}?size=${size}`;
}

/** URL of frame n of a ready peek (v busts the cache when the peek is redone). */
export function torrentPeekFrameUrl(torrentId: number, index: number, n: number, v = '') {
    const q = v ? `?v=${encodeURIComponent(v)}` : '';
    return `/api/v1/torrents/${torrentId}/preview/peeks/${index}/frames/${n}${q}`;
}

export const FOLDER_KIND_LABELS: Record<TorrentPreviewFolderKind, string> = {
    sheets: 'Contact sheets',
    thumbs: 'Thumbnails',
    other: 'Images',
};

/** A gallery image with its folder (flat order of the lightbox). */
export interface GalleryEntry {
    folder: string;
    image: TorrentPreviewImage;
}

/** The downloaded images in display order (folders, then names): what the lightbox browses. */
export function galleryEntries(folders: readonly TorrentPreviewFolder[]): GalleryEntry[] {
    const out: GalleryEntry[] = [];
    for (const f of folders) {
        for (const image of f.images) if (image.complete) out.push({ folder: f.path, image });
    }
    return out;
}

/** Next position in a list of n entries (wraps around), delta +1 or -1. */
export function wrapIndex(pos: number, delta: number, n: number): number {
    if (n <= 0) return 0;
    return (((pos + delta) % n) + n) % n;
}

/** The videos the given images point to (selection from the gallery). */
export function videosOfImages(images: readonly TorrentPreviewImage[]): number[] {
    const out = new Set<number>();
    for (const img of images) if (img.video_index !== undefined) out.add(img.video_index);
    return [...out].sort((a, b) => a - b);
}

/** Adds (or removes when every one is there) indexes to a selection; returns a new set. */
export function togglePreviewIndexes(selection: ReadonlySet<number>, indexes: readonly number[]) {
    const next = new Set(selection);
    const all = indexes.length > 0 && indexes.every((i) => next.has(i));
    for (const i of indexes) {
        if (all) next.delete(i);
        else next.add(i);
    }
    return next;
}

/** Whether two selections hold the same indexes. */
export function sameSelection(a: ReadonlySet<number>, b: readonly number[]) {
    return a.size === b.length && b.every((i) => a.has(i));
}

export const PEEK_STATUS_LABELS: Record<TorrentPeekStatus, string> = {
    queued: 'Queued',
    downloading: 'Downloading',
    extracting: 'Extracting',
    ready: 'Ready',
    failed: 'Failed',
};

/** Badge tone of a peek status (utils/torrentAnnotations.ts tones). */
export function peekTone(status: TorrentPeekStatus): 'info' | 'success' | 'warning' | 'danger' {
    switch (status) {
        case 'ready':
            return 'success';
        case 'failed':
            return 'danger';
        case 'queued':
            return 'warning';
        default:
            return 'info';
    }
}

/** Short text of a peek: status and progress while downloading. */
export function peekLabel(peek: TorrentPeek): string {
    const label = PEEK_STATUS_LABELS[peek.status] ?? peek.status;
    if (peek.status === 'downloading') return `${label} ${Math.floor(peek.progress * 100)}%`;
    if (peek.status === 'ready') return `${peek.frames} frame${peek.frames === 1 ? '' : 's'}`;
    return label;
}

/** Whether a peek still runs (refresh the view). */
export const peekRunning = (peek?: TorrentPeek) =>
    !!peek &&
    (peek.status === 'queued' || peek.status === 'downloading' || peek.status === 'extracting');

/** Splits the image extensions typed in the settings (commas or spaces, dots removed). */
export function parseExtensions(text: string): string[] {
    const out: string[] = [];
    for (const raw of text.split(/[\s,;]+/)) {
        const e = raw.trim().replace(/^\.+/, '').toLowerCase();
        if (e && !out.includes(e)) out.push(e);
    }
    return out;
}
