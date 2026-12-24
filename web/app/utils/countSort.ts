import type { TagSort } from '~/types/settings';

const COUNT_SORTS: TagSort[] = ['az', 'za', 'most', 'least'];

/** The next order of a sort button that cycles through them. */
export const nextCountSort = (sort: TagSort): TagSort =>
    COUNT_SORTS[(COUNT_SORTS.indexOf(sort) + 1) % COUNT_SORTS.length] || 'az';

/** Copy sorted by name, or by scene count (same count: by name). */
export function sortByNameOrCount<T extends { name: string; scene_count?: number }>(
    items: T[],
    sort: TagSort,
): T[] {
    const byName = (a: T, b: T) => a.name.localeCompare(b.name);
    const count = (item: T) => item.scene_count || 0;
    switch (sort) {
        case 'az':
            return [...items].sort(byName);
        case 'za':
            return [...items].sort((a, b) => byName(b, a));
        case 'most':
            return [...items].sort((a, b) => count(b) - count(a) || byName(a, b));
        case 'least':
            return [...items].sort((a, b) => count(a) - count(b) || byName(a, b));
        default:
            return [...items];
    }
}
