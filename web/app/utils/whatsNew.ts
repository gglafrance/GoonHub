// Helpers of the What's new window and page (docs/WHATS_NEW.md). Pure functions, tested in
// web/tests/whatsNew.test.ts.
import type {
    WhatsNewCategory,
    WhatsNewEntry,
    WhatsNewRelease,
    WhatsNewView,
} from '~/types/whatsNew';

/** Personal SSE event: the unread count of the user changed (data {unread}). */
export const WHATS_NEW_READ_SSE_EVENT = 'settings:whats_new';
/** Broadcast SSE event: an announcement was published, edited or deleted (no data). */
export const ANNOUNCEMENTS_SSE_EVENT = 'whats_new:announcements';
export const WHATS_NEW_SSE_EVENTS: readonly string[] = [
    WHATS_NEW_READ_SSE_EVENT,
    ANNOUNCEMENTS_SSE_EVENT,
];

/** The What's new page. */
export const WHATS_NEW_PATH = '/whats-new';

export const MAX_ANNOUNCEMENT_TITLE_LENGTH = 120;
export const MAX_ANNOUNCEMENT_BODY_LENGTH = 5000;

export interface CategoryMeta {
    label: string;
    /** Heading of the group of entries of this category */
    heading: string;
    icon: string;
    /** Classes of the small category pill (counts of a release) */
    pill: string;
    /** Classes of the icon tile of an entry */
    tile: string;
}

/** Display order of the categories inside a release. */
export const WHATS_NEW_CATEGORY_ORDER: readonly WhatsNewCategory[] = ['new', 'improved', 'fixed'];

export const WHATS_NEW_CATEGORIES: Record<WhatsNewCategory, CategoryMeta> = {
    new: {
        label: 'New',
        heading: 'New features',
        icon: 'heroicons:sparkles',
        pill: 'border-lava/30 bg-lava/10 text-lava',
        tile: 'border-lava/25 bg-lava/10 text-lava',
    },
    improved: {
        label: 'Improved',
        heading: 'Improvements',
        icon: 'heroicons:arrow-trending-up',
        pill: 'border-emerald/30 bg-emerald/10 text-emerald',
        tile: 'border-emerald/25 bg-emerald/10 text-emerald',
    },
    fixed: {
        label: 'Fixed',
        heading: 'Fixes',
        icon: 'heroicons:wrench-screwdriver',
        pill: 'border-white/15 bg-white/5 text-white/70',
        tile: 'border-white/10 bg-white/5 text-white/60',
    },
};

/** Meta of a category (an unknown one is shown as new). */
export function categoryMeta(category: string): CategoryMeta {
    return WHATS_NEW_CATEGORIES[category as WhatsNewCategory] ?? WHATS_NEW_CATEGORIES.new;
}

/**
 * Only the unread items of a view: the unread announcements, and the releases with their
 * unread entries (releases left without one are dropped). What the window shows.
 */
export function unreadOnly(view: WhatsNewView): WhatsNewView {
    const releases = view.releases
        .map((r) => ({ ...r, entries: r.entries.filter((e) => e.unread) }))
        .filter((r) => r.entries.length > 0);
    const announcements = view.announcements.filter((a) => a.unread);
    return { ...view, releases, announcements };
}

/** Read keys of the unread items of a view (announcement keys, entry ids). */
export function unreadKeys(view: WhatsNewView): string[] {
    const keys: string[] = [];
    for (const a of view.announcements) if (a.unread) keys.push(a.key);
    for (const r of view.releases) for (const e of r.entries) if (e.unread) keys.push(e.id);
    return keys;
}

/** Whether a view has nothing to show. */
export function isEmptyView(view: WhatsNewView | null | undefined): boolean {
    return !view || (view.releases.length === 0 && view.announcements.length === 0);
}

/** Text of the unread badge ('' when nothing is unread, 9+ above nine). */
export function whatsNewBadge(unread: number): string {
    if (!Number.isFinite(unread) || unread <= 0) return '';
    return unread > 9 ? '9+' : String(Math.floor(unread));
}

/** Only app paths are followed by the entry buttons (the server refuses the others too). */
export function isAppPath(link: string | undefined | null): link is string {
    return !!link && link.startsWith('/') && !link.startsWith('//') && !/[\s\\]/.test(link);
}

/** Whether an announcement was edited after it was published (more than a minute later). */
export function wasEdited(createdAt: string, updatedAt: string): boolean {
    const created = Date.parse(createdAt);
    const updated = Date.parse(updatedAt);
    return Number.isFinite(created) && Number.isFinite(updated) && updated - created > 60_000;
}

/** Icon of an entry: its own, or the icon of its category. */
export function entryIcon(entry: Pick<WhatsNewEntry, 'icon' | 'category'>): string {
    return entry.icon || categoryMeta(entry.category).icon;
}

export interface CategoryGroup {
    category: WhatsNewCategory;
    entries: WhatsNewEntry[];
}

/**
 * Entries of a release grouped by category, in display order (new, improved, fixed; an
 * unknown category counts as new), keeping the order of the release inside a group. Empty
 * groups are left out. `only` keeps a single category.
 */
export function groupByCategory(
    entries: WhatsNewEntry[],
    only?: WhatsNewCategory | null,
): CategoryGroup[] {
    const byCategory = new Map<WhatsNewCategory, WhatsNewEntry[]>();
    for (const e of entries) {
        const category = WHATS_NEW_CATEGORY_ORDER.includes(e.category) ? e.category : 'new';
        if (only && category !== only) continue;
        const list = byCategory.get(category) ?? [];
        list.push(e);
        byCategory.set(category, list);
    }
    return WHATS_NEW_CATEGORY_ORDER.filter((c) => byCategory.has(c)).map((category) => ({
        category,
        entries: byCategory.get(category)!,
    }));
}

/** Number of entries of each category of a release (unknown categories count as new). */
export function categoryCounts(release: WhatsNewRelease): Record<WhatsNewCategory, number> {
    const counts: Record<WhatsNewCategory, number> = { new: 0, improved: 0, fixed: 0 };
    for (const g of groupByCategory(release.entries)) counts[g.category] = g.entries.length;
    return counts;
}

/** Releases keeping only the entries of a category (releases left empty are dropped). */
export function filterReleases(
    releases: WhatsNewRelease[],
    only: WhatsNewCategory | null,
): WhatsNewRelease[] {
    if (!only) return releases;
    return releases
        .map((r) => ({ ...r, entries: groupByCategory(r.entries, only).flatMap((g) => g.entries) }))
        .filter((r) => r.entries.length > 0);
}

/** Anchor id of a release section on the What's new page. */
export function releaseAnchor(id: string): string {
    return `release-${id}`;
}

/** Whether every entry of a release is unread (it is then marked once, as a whole). */
export function releaseAllUnread(release: WhatsNewRelease): boolean {
    return release.entries.length > 0 && release.entries.every((e) => e.unread);
}
