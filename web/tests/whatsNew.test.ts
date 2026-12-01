import { describe, expect, test } from 'bun:test';
import type { WhatsNewView } from '../app/types/whatsNew';
import {
    categoryMeta,
    isAppPath,
    isEmptyView,
    unreadKeys,
    unreadOnly,
    wasEdited,
    whatsNewBadge,
    WHATS_NEW_CATEGORIES,
} from '../app/utils/whatsNew';
import { renderMiniMarkdown } from '../app/utils/miniMarkdown';

function view(): WhatsNewView {
    return {
        unread: 3,
        auto_open: true,
        announcements: [
            {
                id: 2,
                key: 'announcement:2',
                title: 'Maintenance',
                body: '',
                author: 'admin',
                created_at: '2026-12-02T10:00:00Z',
                updated_at: '2026-12-02T10:00:00Z',
                unread: true,
                can_edit: false,
            },
            {
                id: 1,
                key: 'announcement:1',
                title: 'Old',
                body: '',
                author: '',
                created_at: '2026-11-01T10:00:00Z',
                updated_at: '2026-11-01T10:00:00Z',
                unread: false,
                can_edit: false,
            },
        ],
        releases: [
            {
                id: 'r2',
                date: '2026-12-01',
                title: 'New',
                history: false,
                entries: [
                    { id: 'a', category: 'new', title: 'A', description: '', unread: true },
                    { id: 'b', category: 'fixed', title: 'B', description: '', unread: false },
                    { id: 'c', category: 'improved', title: 'C', description: '', unread: true },
                ],
            },
            {
                id: 'r1',
                date: '2026-11-30',
                title: 'History',
                history: true,
                entries: [{ id: 'h', category: 'new', title: 'H', description: '', unread: false }],
            },
        ],
    };
}

describe("What's new helpers", () => {
    test('unreadOnly keeps the unread items and drops empty releases', () => {
        const u = unreadOnly(view());
        expect(u.announcements.map((a) => a.id)).toEqual([2]);
        expect(u.releases.map((r) => r.id)).toEqual(['r2']);
        expect(u.releases[0]!.entries.map((e) => e.id)).toEqual(['a', 'c']);
        // the source is left untouched
        expect(view().releases[0]!.entries).toHaveLength(3);
    });

    test('unreadKeys lists announcements first, then entries', () => {
        expect(unreadKeys(view())).toEqual(['announcement:2', 'a', 'c']);
        expect(unreadKeys(unreadOnly(view()))).toEqual(['announcement:2', 'a', 'c']);
    });

    test('isEmptyView', () => {
        expect(isEmptyView(null)).toBe(true);
        expect(isEmptyView({ ...view(), releases: [], announcements: [] })).toBe(true);
        expect(isEmptyView(view())).toBe(false);
    });

    test('badge text', () => {
        expect(whatsNewBadge(0)).toBe('');
        expect(whatsNewBadge(-1)).toBe('');
        expect(whatsNewBadge(Number.NaN)).toBe('');
        expect(whatsNewBadge(3)).toBe('3');
        expect(whatsNewBadge(12)).toBe('9+');
    });

    test('only app paths are followed', () => {
        expect(isAppPath('/playlists')).toBe(true);
        expect(isAppPath('/settings?tab=app')).toBe(true);
        expect(isAppPath('//evil.example')).toBe(false);
        expect(isAppPath('https://example.com')).toBe(false);
        expect(isAppPath('javascript:alert(1)')).toBe(false);
        expect(isAppPath('/\\evil.example')).toBe(false);
        expect(isAppPath(undefined)).toBe(false);
        expect(isAppPath('')).toBe(false);
    });

    test('categories', () => {
        expect(categoryMeta('fixed').label).toBe('Fixed');
        expect(categoryMeta('unknown')).toBe(WHATS_NEW_CATEGORIES.new);
    });

    test('edited only after a minute', () => {
        expect(wasEdited('2026-12-01T10:00:00Z', '2026-12-01T10:00:30Z')).toBe(false);
        expect(wasEdited('2026-12-01T10:00:00Z', '2026-12-01T11:00:00Z')).toBe(true);
        expect(wasEdited('bad', '2026-12-01T11:00:00Z')).toBe(false);
    });

    test('announcement text is escaped before the markdown subset', () => {
        const html = renderMiniMarkdown(
            '<img src=x onerror=alert(1)> **bold** [x](javascript:alert(1))',
        );
        expect(html).not.toContain('<img');
        expect(html).toContain('&lt;img');
        expect(html).toContain('<strong');
        expect(html).not.toContain('javascript:');
    });
});
