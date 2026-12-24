import { describe, expect, test } from 'bun:test';
import {
    galleryEntries,
    parseExtensions,
    peekLabel,
    peekRunning,
    peekTone,
    sameSelection,
    togglePreviewIndexes,
    torrentImageUrl,
    torrentPeekFrameUrl,
    videosOfImages,
    wrapIndex,
} from '../app/utils/torrentPreview';
import { TORRENT_TABS, visibleTorrentTabs } from '../app/utils/torrentTabs';
import type { TorrentPeek, TorrentPreviewFolder } from '../app/types/torrentPreview';

const img = (index: number, complete: boolean, video_index?: number) => ({
    index,
    name: `${index}.jpg`,
    complete,
    progress: complete ? 1 : 0,
    priority: 1,
    video_index,
});

describe('torrent previews', () => {
    test('urls', () => {
        expect(torrentImageUrl(5, 3)).toBe('/api/v1/torrents/5/preview/images/3?size=thumb');
        expect(torrentImageUrl(5, 3, 'large')).toBe(
            '/api/v1/torrents/5/preview/images/3?size=large',
        );
        expect(torrentPeekFrameUrl(5, 2, 1, '2026-12-01T10:00:00Z')).toBe(
            '/api/v1/torrents/5/preview/peeks/2/frames/1?v=2026-12-01T10%3A00%3A00Z',
        );
        expect(torrentPeekFrameUrl(5, 2, 0)).toBe('/api/v1/torrents/5/preview/peeks/2/frames/0');
    });

    test('the lightbox browses the downloaded images in display order', () => {
        const folders: TorrentPreviewFolder[] = [
            {
                path: 'P/screens',
                kind: 'sheets',
                complete: 1,
                images: [img(4, true), img(5, false)],
            },
            { path: 'P/thumbs', kind: 'thumbs', complete: 2, images: [img(1, true), img(2, true)] },
        ];
        expect(galleryEntries(folders).map((e) => e.image.index)).toEqual([4, 1, 2]);
        expect(galleryEntries(folders)[1]!.folder).toBe('P/thumbs');
        expect(wrapIndex(2, 1, 3)).toBe(0);
        expect(wrapIndex(0, -1, 3)).toBe(2);
        expect(wrapIndex(1, 1, 3)).toBe(2);
        expect(wrapIndex(0, 1, 0)).toBe(0);
    });

    test('select the videos of images', () => {
        expect(
            videosOfImages([img(1, true, 7), img(2, true, 3), img(3, true, 7), img(4, true)]),
        ).toEqual([3, 7]);
        const sel = togglePreviewIndexes(new Set([1]), [3, 7]);
        expect([...sel].sort()).toEqual([1, 3, 7]);
        // every one already there: removed
        expect([...togglePreviewIndexes(sel, [3, 7])]).toEqual([1]);
        expect(togglePreviewIndexes(new Set([1]), []).size).toBe(1);
        expect(sameSelection(new Set([1, 2]), [2, 1])).toBe(true);
        expect(sameSelection(new Set([1, 2]), [1])).toBe(false);
    });

    test('peek labels and tones', () => {
        const p = (
            status: TorrentPeek['status'],
            extra: Partial<TorrentPeek> = {},
        ): TorrentPeek => ({
            status,
            frames: 0,
            head_bytes: 0,
            tail_bytes: 0,
            progress: 0,
            updated_at: '',
            ...extra,
        });
        expect(peekLabel(p('downloading', { progress: 0.456 }))).toBe('Downloading 45%');
        expect(peekLabel(p('ready', { frames: 6 }))).toBe('6 frames');
        expect(peekLabel(p('ready', { frames: 1 }))).toBe('1 frame');
        expect(peekLabel(p('failed'))).toBe('Failed');
        expect(peekTone('ready')).toBe('success');
        expect(peekTone('failed')).toBe('danger');
        expect(peekTone('queued')).toBe('warning');
        expect(peekTone('extracting')).toBe('info');
        expect(peekRunning(p('extracting'))).toBe(true);
        expect(peekRunning(p('ready'))).toBe(false);
        expect(peekRunning(undefined)).toBe(false);
    });

    test('image extensions typed in the settings', () => {
        expect(parseExtensions(' .JPG, png;webp  jpg ')).toEqual(['jpg', 'png', 'webp']);
        expect(parseExtensions('')).toEqual([]);
    });

    test('the Previews tab needs torrents:preview', () => {
        expect(TORRENT_TABS.some((t) => t.id === 'previews')).toBe(true);
        expect(visibleTorrentTabs(() => false).some((t) => t.id === 'previews')).toBe(false);
        expect(visibleTorrentTabs((p) => p === 'torrents:preview').map((t) => t.id)).toContain(
            'previews',
        );
    });
});
