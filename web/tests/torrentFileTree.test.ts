import { describe, expect, test } from 'bun:test';
import {
    buildFileTree,
    defaultExpanded,
    extensionCounts,
    fileExtension,
    flattenTree,
    folderState,
    isImagePath,
    isVideoPath,
    selectWhere,
    toggleFolder,
    type FileTreeFolder,
} from '../app/utils/torrentFileTree';

const files = [
    { index: 0, path: 'Pack/video b.mp4', size: 100, progress: 1 },
    { index: 1, path: 'Pack/thumbs/1.jpg', size: 10, progress: 0.5 },
    { index: 2, path: 'Pack/thumbs/2.jpg', size: 10, progress: 0 },
    { index: 3, path: 'Pack/video a.MKV', size: 200, progress: 0 },
    { index: 4, path: 'Pack/readme', size: 1 },
];

const folder = (root: FileTreeFolder, key: string): FileTreeFolder => {
    const walk = (f: FileTreeFolder): FileTreeFolder | undefined => {
        if (f.key === key) return f;
        for (const c of f.children) {
            if (c.kind === 'folder') {
                const found = walk(c);
                if (found) return found;
            }
        }
        return undefined;
    };
    return walk(root)!;
};

describe('buildFileTree', () => {
    const root = buildFileTree(files);

    test('folder sizes, done bytes and file counts', () => {
        expect(root.size).toBe(321);
        const pack = folder(root, 'Pack');
        expect(pack.fileIndexes.sort()).toEqual([0, 1, 2, 3, 4]);
        const thumbs = folder(root, 'Pack/thumbs');
        expect(thumbs.size).toBe(20);
        expect(thumbs.done).toBe(5);
        expect(thumbs.fileIndexes).toEqual([1, 2]);
    });

    test('folders first, then files by natural name', () => {
        const pack = folder(root, 'Pack');
        expect(pack.children.map((c) => c.name)).toEqual([
            'thumbs',
            'readme',
            'video a.MKV',
            'video b.mp4',
        ]);
    });

    test('a single-file torrent has the file at the root', () => {
        const single = buildFileTree([{ index: 0, path: 'movie.mp4', size: 5 }]);
        expect(single.children).toHaveLength(1);
        expect(single.children[0]!.kind).toBe('file');
    });
});

describe('selection', () => {
    const root = buildFileTree(files);
    const thumbs = folder(root, 'Pack/thumbs');

    test('tri-state of a folder', () => {
        expect(folderState(thumbs, new Set())).toBe('none');
        expect(folderState(thumbs, new Set([1]))).toBe('some');
        expect(folderState(thumbs, new Set([1, 2, 3]))).toBe('all');
    });

    test('toggling a folder selects all its files, or none when all were', () => {
        expect([...toggleFolder(thumbs, new Set([1, 3]))].sort()).toEqual([1, 2, 3]);
        expect([...toggleFolder(thumbs, new Set([1, 2, 3]))]).toEqual([3]);
    });
});

describe('flattenTree', () => {
    const root = buildFileTree(files);

    test('only the expanded folders are opened (first level by default)', () => {
        const rows = flattenTree(root, defaultExpanded(root));
        expect(rows.map((r) => r.node.name)).toEqual([
            'Pack',
            'thumbs',
            'readme',
            'video a.MKV',
            'video b.mp4',
        ]);
        expect(rows[1]!.depth).toBe(1);
        expect(flattenTree(root, new Set()).map((r) => r.node.name)).toEqual(['Pack']);
    });

    test('a search shows the matching files and their folders', () => {
        const rows = flattenTree(root, new Set(), '2.jpg');
        expect(rows.map((r) => r.node.name)).toEqual(['Pack', 'thumbs', '2.jpg']);
    });
});

describe('quick selectors', () => {
    test('extensions and kinds', () => {
        expect(fileExtension('a/b.tar.GZ')).toBe('gz');
        expect(fileExtension('a/.hidden')).toBe('');
        expect(isVideoPath('x.MKV')).toBe(true);
        expect(isImagePath('x.jpeg')).toBe(true);
        expect(extensionCounts(files)).toEqual([
            { ext: 'jpg', count: 2 },
            { ext: '', count: 1 },
            { ext: 'mkv', count: 1 },
            { ext: 'mp4', count: 1 },
        ]);
        expect([...selectWhere(files, (f) => isVideoPath(f.path))].sort()).toEqual([0, 3]);
    });
});
