/**
 * How many items of each group to render when only the first `limit` items of the whole list
 * (groups in order) are rendered: a number per group, or null for a group not reached yet. Once
 * the limit covers the whole list, every group is rendered in full (empty groups included).
 */
export function groupRenderLimits(counts: number[], limit: number): (number | null)[] {
    const total = counts.reduce((sum, n) => sum + n, 0);
    const all = limit >= total;
    let offset = 0;
    return counts.map((count) => {
        const shown = all || offset < limit ? Math.min(count, Math.max(0, limit - offset)) : null;
        offset += count;
        return shown;
    });
}

/** Number of items before the group at `index` (its offset in the whole list). */
export function groupOffset(counts: number[], index: number): number {
    let offset = 0;
    for (let i = 0; i < index && i < counts.length; i++) offset += counts[i]!;
    return offset;
}
