// Folder tree of the files of a torrent (components/torrents/FileTree.vue): built from the
// "/" paths, folder sizes and counts, tri-state selection, flattening of the expanded folders
// for a windowed list, quick selectors. Tests in web/tests/torrentFileTree.test.ts.

export interface FileTreeFile {
    index: number;
    path: string;
    size?: number;
    progress?: number;
    priority?: number;
}

export interface FileTreeFileNode {
    kind: 'file';
    key: string;
    name: string;
    file: FileTreeFile;
}

export interface FileTreeFolder {
    kind: 'folder';
    /** Path of the folder ("" for the root) */
    key: string;
    name: string;
    children: FileTreeNode[];
    /** Indexes of every file under the folder */
    fileIndexes: number[];
    size: number;
    /** Downloaded bytes (size x progress) */
    done: number;
}

export type FileTreeNode = FileTreeFolder | FileTreeFileNode;

export interface FileTreeRow {
    node: FileTreeNode;
    depth: number;
}

export type TriState = 'all' | 'none' | 'some';

export const VIDEO_EXTENSIONS = new Set([
    'mp4', 'mkv', 'avi', 'mov', 'wmv', 'flv', 'webm', 'm4v', 'mpg', 'mpeg', 'ts', 'm2ts', 'vob',
    '3gp', 'ogv', 'mts', 'divx', 'rmvb', 'f4v',
]); // prettier-ignore

export const IMAGE_EXTENSIONS = new Set([
    'jpg', 'jpeg', 'png', 'gif', 'webp', 'bmp', 'tif', 'tiff', 'heic', 'avif', 'jfif',
]); // prettier-ignore

/** Lower-case extension of a path, "" when none. */
export function fileExtension(path: string): string {
    const name = path.slice(path.lastIndexOf('/') + 1);
    const dot = name.lastIndexOf('.');
    return dot > 0 ? name.slice(dot + 1).toLowerCase() : '';
}

export const isVideoPath = (path: string) => VIDEO_EXTENSIONS.has(fileExtension(path));
export const isImagePath = (path: string) => IMAGE_EXTENSIONS.has(fileExtension(path));

/** Builds the tree (folders first, then files, each sorted by name). */
export function buildFileTree(files: readonly FileTreeFile[]): FileTreeFolder {
    const root: FileTreeFolder = {
        kind: 'folder',
        key: '',
        name: '',
        children: [],
        fileIndexes: [],
        size: 0,
        done: 0,
    };
    const folders = new Map<string, FileTreeFolder>([['', root]]);
    for (const file of files) {
        const parts = file.path.split('/').filter((p) => p !== '');
        const name = parts.pop() ?? file.path;
        let parent = root;
        let key = '';
        const chain: FileTreeFolder[] = [root];
        for (const part of parts) {
            key = key ? `${key}/${part}` : part;
            let folder = folders.get(key);
            if (!folder) {
                folder = {
                    kind: 'folder',
                    key,
                    name: part,
                    children: [],
                    fileIndexes: [],
                    size: 0,
                    done: 0,
                };
                folders.set(key, folder);
                parent.children.push(folder);
            }
            parent = folder;
            chain.push(folder);
        }
        parent.children.push({ kind: 'file', key: `${key}/${name}#${file.index}`, name, file });
        const size = file.size ?? 0;
        const done = size * Math.min(Math.max(file.progress ?? 0, 0), 1);
        for (const f of chain) {
            f.fileIndexes.push(file.index);
            f.size += size;
            f.done += done;
        }
    }
    const sortChildren = (folder: FileTreeFolder) => {
        folder.children.sort((a, b) => {
            if (a.kind !== b.kind) return a.kind === 'folder' ? -1 : 1;
            return a.name.localeCompare(b.name, undefined, { numeric: true });
        });
        for (const c of folder.children) if (c.kind === 'folder') sortChildren(c);
    };
    sortChildren(root);
    return root;
}

/** Selection state of a folder. */
export function folderState(folder: FileTreeFolder, selected: ReadonlySet<number>): TriState {
    let count = 0;
    for (const i of folder.fileIndexes) if (selected.has(i)) count++;
    if (count === 0) return 'none';
    return count === folder.fileIndexes.length ? 'all' : 'some';
}

/** Toggles a folder: everything selected -> nothing, else -> everything. */
export function toggleFolder(folder: FileTreeFolder, selected: ReadonlySet<number>): Set<number> {
    const out = new Set(selected);
    if (folderState(folder, selected) === 'all') {
        for (const i of folder.fileIndexes) out.delete(i);
    } else {
        for (const i of folder.fileIndexes) out.add(i);
    }
    return out;
}

/** Folders expanded by default: the first level (usually the torrent's own folder). */
export function defaultExpanded(root: FileTreeFolder): Set<string> {
    const out = new Set<string>();
    for (const c of root.children) if (c.kind === 'folder') out.add(c.key);
    return out;
}

/**
 * Rows to render: the expanded folders' content, depth first. With a search, only the matching
 * files and their folders (all open).
 */
export function flattenTree(
    root: FileTreeFolder,
    expanded: ReadonlySet<string>,
    search = '',
): FileTreeRow[] {
    const rows: FileTreeRow[] = [];
    const q = search.trim().toLowerCase();
    const matches = (n: FileTreeFileNode) => n.file.path.toLowerCase().includes(q);
    const hasMatch = (folder: FileTreeFolder): boolean =>
        folder.children.some((c) => (c.kind === 'file' ? matches(c) : hasMatch(c)));
    const walk = (folder: FileTreeFolder, depth: number) => {
        for (const child of folder.children) {
            if (child.kind === 'folder') {
                if (q && !hasMatch(child)) continue;
                rows.push({ node: child, depth });
                if (q || expanded.has(child.key)) walk(child, depth + 1);
            } else if (!q || matches(child)) {
                rows.push({ node: child, depth });
            }
        }
    };
    walk(root, 0);
    return rows;
}

/** Extensions present with their file counts, most frequent first. */
export function extensionCounts(files: readonly FileTreeFile[]): { ext: string; count: number }[] {
    const counts = new Map<string, number>();
    for (const f of files) {
        const ext = fileExtension(f.path);
        counts.set(ext, (counts.get(ext) ?? 0) + 1);
    }
    return [...counts.entries()]
        .map(([ext, count]) => ({ ext, count }))
        .sort((a, b) => b.count - a.count || a.ext.localeCompare(b.ext));
}

/** Indexes of the files matching a predicate. */
export function selectWhere(
    files: readonly FileTreeFile[],
    predicate: (f: FileTreeFile) => boolean,
): Set<number> {
    return new Set(files.filter(predicate).map((f) => f.index));
}
