// Fast sort of the copies (Duplicates page > Copies > Fast sort): every file of a scene is shown,
// the user clicks the one to keep, and all the others are deleted from disk (or forgotten) after
// a short undo delay, then the next scene comes. Tests in web/tests/copyFastSort.test.ts.

import type { CopyFastSortOthers, SceneCopyKeepResult, SceneWithCopies } from '~/types/duplicates';

// Delay before a decision is sent to the server; Undo cancels it until then
export const FAST_SORT_UNDO_MS = 4000;

// Scenes loaded per request, and the queue length that triggers loading more
export const FAST_SORT_PAGE_SIZE = 50;
export const FAST_SORT_LOW_WATER = 5;

// One file of a scene the user can keep: the main file, or one of its copies
export interface FastSortOption {
    /** null for the main file */
    copyId: number | null;
    path: string;
    size: number;
    storagePathId: number | null;
    isMain: boolean;
    notSeenInLastScan: boolean;
    /** Why this file cannot be kept (null when it can) */
    disabledReason: string | null;
}

// fastSortOptions lists the files of a scene, the main file first, then the copies by path.
export function fastSortOptions(scene: SceneWithCopies): FastSortOption[] {
    const main: FastSortOption = {
        copyId: null,
        path: scene.stored_path,
        size: scene.size,
        storagePathId: scene.storage_path_id,
        isMain: true,
        notSeenInLastScan: false,
        disabledReason: scene.is_missing
            ? 'A scan did not find this file: keep one of the copies'
            : !scene.stored_path
              ? 'The scene has no main file'
              : null,
    };
    const copies = [...scene.copies]
        .sort((a, b) => a.stored_path.localeCompare(b.stored_path))
        .map(
            (c): FastSortOption => ({
                copyId: c.id,
                path: c.stored_path,
                size: c.size,
                storagePathId: c.storage_path_id,
                isMain: false,
                notSeenInLastScan: c.not_seen_in_last_scan,
                disabledReason: null,
            }),
        );
    return [main, ...copies];
}

// suggestedOption is the index of the file Enter keeps: the first one that can be kept on the
// preferred storage path, else the main file when it can be kept, else the first keepable one
// (-1 when none can be kept).
export function suggestedOption(
    options: FastSortOption[],
    preferredStoragePathId: number | null,
): number {
    if (preferredStoragePathId !== null) {
        const i = options.findIndex(
            (o) => !o.disabledReason && o.storagePathId === preferredStoragePathId,
        );
        if (i >= 0) return i;
    }
    return options.findIndex((o) => !o.disabledReason);
}

// dirName returns the folder of a path (without the trailing separator).
export function dirName(path: string): string {
    const i = Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\'));
    return i > 0 ? path.slice(0, i) : '';
}

// appendUnseen adds to the queue the loaded scenes not seen yet in this session (and with at
// least one copy), in their order, and marks them seen.
export function appendUnseen(
    queue: SceneWithCopies[],
    loaded: SceneWithCopies[],
    seen: Set<number>,
): SceneWithCopies[] {
    const next = [...queue];
    for (const s of loaded) {
        if (seen.has(s.scene_id) || s.copies.length === 0) continue;
        seen.add(s.scene_id);
        next.push(s);
    }
    return next;
}

// keyToOption maps the keys 1-9 to the index of an option (null for other keys).
export function keyToOption(key: string, count: number): number | null {
    if (!/^[1-9]$/.test(key)) return null;
    const i = Number(key) - 1;
    return i < count ? i : null;
}

// describeKeepResult is the log line of a sent decision.
export function describeKeepResult(
    result: SceneCopyKeepResult,
    others: CopyFastSortOthers,
    formatSize: (bytes: number) => string,
): string {
    const done = result.done.length;
    let msg =
        others === 'delete'
            ? `${done} file${done === 1 ? '' : 's'} deleted, ${formatSize(result.freed_bytes)} freed`
            : `${done} cop${done === 1 ? 'y' : 'ies'} forgotten`;
    if (result.made_main) msg += ', kept file is now the main file';
    if (result.failed.length) {
        const first = result.failed[0]?.error ?? '';
        msg += `; ${result.failed.length} kept`;
        if (first) msg += ` (${first})`;
    }
    return msg;
}

// Totals of the session
export interface FastSortStats {
    scenes: number;
    files: number;
    freed: number;
    refused: number;
}

export function addKeepResult(stats: FastSortStats, result: SceneCopyKeepResult): FastSortStats {
    return {
        scenes: stats.scenes + 1,
        files: stats.files + result.done.length,
        freed: stats.freed + result.freed_bytes,
        refused: stats.refused + result.failed.length,
    };
}
