import { describe, expect, test } from 'bun:test';
import {
    addCustomTab,
    blockPreviewKey,
    cropPreviewStyle,
    describeBlockPosition,
    draftFromEdit,
    duplicateBlockAt,
    duplicateSectionAt,
    editorChanges,
    findBlock,
    insertBlock,
    moveTabTo,
    newBlock,
    privacyChanges,
    removeBlockAt,
    removeTab,
    replaceBlockAt,
    resolvedConfig,
    sectionNeighbour,
    showcaseBlock,
    templateForSplit,
    widgetMarkerOf,
    withSections,
} from '../app/utils/profileEditor';
import type { MarkerWithScene } from '../app/types/marker';
import type { PendingImage, ProfileDraft } from '../app/utils/profileEditor';
import type {
    ProfileBlockTypeInfo,
    ProfileEdit,
    ProfileSectionConfig,
    ProfileTabConfig,
} from '../app/types/profile';
import type { SceneListItem } from '../app/types/scene';

const b = (id: string, type = 'stats') => ({
    id,
    type,
    visible: true,
    locked_placeholder: false,
    config: {},
});
const layout = (sections: ProfileSectionConfig[]) =>
    sections.map((s) => s.columns.map((c) => c.map((x) => x.id).join(',')).join('|')).join(' / ');

const sections: ProfileSectionConfig[] = [
    { id: 's1', template: '1-1', columns: [[b('a'), b('b')], [b('c')]] },
    { id: 's2', template: '1', columns: [[b('d')]] },
];

const tabs: ProfileTabConfig[] = [
    { id: 'profile', kind: 'profile', visible: true, sections },
    { id: 'likes', kind: 'likes', visible: true },
    { id: 'x', kind: 'custom', title: 'X', visible: true, sections: [] },
];

const statsInfo: ProfileBlockTypeInfo = {
    type: 'stats',
    label: 'Stats',
    description: '',
    privacy_item: 'stats',
    options: [
        {
            key: 'period',
            label: 'Period',
            kind: 'choice',
            default: 'all',
            choices: [{ value: 'week', label: 'Week' }],
        },
        { key: 'count', label: 'Count', kind: 'int', min: 2, max: 24, default: 8 },
    ],
};

function editState(): ProfileEdit {
    return {
        user: { id: 1, username: 'me' },
        display_name: 'Me',
        bio: 'Hello',
        avatar_version: 5,
        banner: { type: 'scene', scene_id: 3, version: 0, url: '/thumbnails/3?size=lg' },
        layout: [],
        tabs,
        lists: [],
        section_templates: [],
        favorite_scenes: [{ id: 1 }, { id: 2 }] as SceneListItem[],
        favorite_markers: [],
        block_types: [statsInfo],
        privacy: {
            items: [
                {
                    key: 'stats',
                    label: 'Stats',
                    description: '',
                    group: '',
                    default: 'friends',
                    audience: 'public',
                    is_default: false,
                },
                {
                    key: 'jizz',
                    label: 'Jizz',
                    description: '',
                    group: '',
                    default: 'friends',
                    audience: 'friends',
                    is_default: true,
                },
            ],
            audiences: [],
            friend_request_policy: 'everyone',
            friend_request_policies: [],
        },
        limits: {
            max_showcase_items: 4,
            bio_max_length: 1000,
            display_name_max_length: 64,
            max_upload_bytes: 1,
            max_tabs: 8,
            max_sections: 12,
            max_blocks_per_tab: 24,
            max_lists: 20,
        },
    } as unknown as ProfileEdit;
}

const defaults = { stats: 'friends', jizz: 'friends' } as const;
const pending = (name: string): PendingImage => ({
    file: new File(['x'], name),
    url: `blob:${name}`,
    crop: { x: 0, y: 0, w: 10, h: 10 },
    natural: { width: 10, height: 10 },
});

describe('draft', () => {
    test('is built from the edit state', () => {
        const d = draftFromEdit(editState());
        expect(d.privacy).toEqual({ stats: 'public', jizz: 'friends' });
        expect(d.avatar).toEqual({ version: 5, pending: null });
        expect(d.banner.type).toBe('scene');
        expect(d.banner.scene_id).toBe(3);
    });
});

describe('tabs', () => {
    test('move, add and remove (only custom tabs are removed)', () => {
        const d = draftFromEdit(editState());
        expect(moveTabTo(d, 2, 0).tabs.map((t) => t.id)).toEqual(['x', 'profile', 'likes']);
        const added = addCustomTab(d, 'Mine', () => 0.5);
        const tab = added.draft.tabs.at(-1)!;
        expect(tab.id).toBe(added.id);
        expect(tab.kind).toBe('custom');
        expect(tab.sections).toHaveLength(1);
        expect(removeTab(d, 'likes').tabs).toHaveLength(3);
        expect(removeTab(d, 'x').tabs.map((t) => t.id)).toEqual(['profile', 'likes']);
        // the original is never changed
        expect(d.tabs).toHaveLength(3);
    });

    test('withSections changes one tab', () => {
        const d = draftFromEdit(editState());
        const next = withSections(d, 'profile', (s) => s.slice(1));
        expect(next.tabs[0]!.sections).toHaveLength(1);
        expect(next.tabs[2]).toBe(d.tabs[2]);
        expect(d.tabs[0]!.sections).toHaveLength(2);
    });
});

describe('sections', () => {
    test('duplicate gives new ids to the section and its blocks', () => {
        const out = duplicateSectionAt(sections, 0, ['s1', 's2', 'a', 'b', 'c', 'd']);
        expect(out).toHaveLength(3);
        const copy = out[1]!;
        expect(copy.template).toBe('1-1');
        expect(copy.id).not.toBe('s1');
        const ids = copy.columns.flat().map((x) => x.id);
        expect(ids).toHaveLength(3);
        expect(ids.some((id) => ['a', 'b', 'c'].includes(id!))).toBe(false);
        expect(new Set(ids).size).toBe(3);
    });

    test('keyboard neighbours stop at the edges', () => {
        expect(sectionNeighbour(2, 0, -1)).toBeNull();
        expect(sectionNeighbour(2, 0, 1)).toBe(1);
        expect(sectionNeighbour(2, 1, 1)).toBeNull();
    });

    test('the resize handle snaps two columns to the closest template', () => {
        expect(templateForSplit(2, 0.3)).toBe('1-2');
        expect(templateForSplit(2, 0.45)).toBe('1-1');
        expect(templateForSplit(2, 0.62)).toBe('2-1');
        expect(templateForSplit(2, 0.95)).toBe('2-1');
        expect(templateForSplit(1, 0.3)).toBe('1');
        expect(templateForSplit(3, 0.3)).toBe('1-1-1');
    });
});

describe('blocks', () => {
    test('find, insert, remove, replace and duplicate', () => {
        expect(findBlock(sections, 'c')).toEqual({ section: 0, column: 1, index: 0 });
        expect(findBlock(sections, 'zz')).toBeNull();
        expect(layout(insertBlock(sections, { section: 1, column: 0, index: 0 }, b('n')))).toBe(
            'a,b|c / n,d',
        );
        expect(layout(insertBlock(sections, { section: 0, column: 1, index: 99 }, b('n')))).toBe(
            'a,b|c,n / d',
        );
        expect(layout(removeBlockAt(sections, { section: 0, column: 0, index: 0 }))).toBe(
            'b|c / d',
        );
        expect(removeBlockAt(sections, { section: 0, column: 0, index: 5 })).toBe(sections);
        const hidden = { ...b('b'), visible: false };
        const replaced = replaceBlockAt(sections, { section: 0, column: 0, index: 1 }, hidden);
        expect(replaced[0]!.columns[0]![1]!.visible).toBe(false);
        expect(layout(duplicateBlockAt(sections, { section: 0, column: 0, index: 0 }, 'a2'))).toBe(
            'a,a2,b|c / d',
        );
        // the input is never mutated
        expect(layout(sections)).toBe('a,b|c / d');
    });

    test('a new custom list block shows the first list', () => {
        expect(newBlock('custom_list', 'n', 7).config).toEqual({ list_id: 7 });
        expect(newBlock('stats', 'n', 7).config).toEqual({});
    });

    test('the preview key ignores the order and fills the defaults', () => {
        expect(resolvedConfig({ count: 4, junk: 1 }, statsInfo)).toEqual({
            period: 'all',
            count: 4,
        });
        const a = blockPreviewKey({ type: 'stats', config: { count: 8 } }, statsInfo);
        const c = blockPreviewKey({ type: 'stats', config: { period: 'all' } }, statsInfo);
        expect(a).toBe(c);
        expect(blockPreviewKey({ type: 'stats', config: { period: 'week' } }, statsInfo)).not.toBe(
            a,
        );
    });

    test('the showcase blocks render the draft showcases', () => {
        const d = draftFromEdit(editState());
        const block = showcaseBlock(b('f', 'favorite_scenes'), undefined, d)!;
        expect(block.scenes?.map((s) => s.scene.id)).toEqual([1, 2]);
        expect(block.empty).toBe(false);
        expect(showcaseBlock(b('m', 'favorite_markers'), undefined, d)!.empty).toBe(true);
        expect(showcaseBlock(b('s'), statsInfo, d)).toBeNull();
    });

    test('a picked marker becomes a showcase marker', () => {
        const m = widgetMarkerOf({
            id: 3,
            user_id: 1,
            scene_id: 9,
            scene_title: 'Scene',
            timestamp: 12,
            label: 'L',
            color: '#fff',
            thumbnail_path: 'x.jpg',
            animated_thumbnail_path: '',
            created_at: '',
            updated_at: 'u',
        } as MarkerWithScene);
        expect(m).toMatchObject({ id: 3, scene_id: 9, has_thumbnail: true, has_animated: false });
    });

    test('positions are described for screen readers', () => {
        expect(describeBlockPosition(sections, { section: 0, column: 1, index: 0 })).toBe(
            'section 1 of 2, column 2 of 2, position 1 of 1',
        );
        expect(describeBlockPosition(sections, { section: 1, column: 0, index: 0 })).toBe(
            'section 2 of 2, position 1 of 1',
        );
    });
});

describe('images', () => {
    test('the crop preview shows the crop rectangle only', () => {
        expect(
            cropPreviewStyle({ width: 1000, height: 500 }, { x: 250, y: 0, w: 500, h: 500 }),
        ).toEqual({ width: '200%', height: '100%', left: '-50%', top: '0%' });
    });
});

describe('save', () => {
    test('nothing changed: nothing to send', () => {
        const saved = draftFromEdit(editState());
        expect(editorChanges(saved, { ...saved }, defaults).empty).toBe(true);
        // a tab list equal in content is not a change
        const same = { ...saved, tabs: JSON.parse(JSON.stringify(saved.tabs)) };
        expect(editorChanges(saved, same, defaults).empty).toBe(true);
    });

    test('only the changed parts are sent', () => {
        const saved = draftFromEdit(editState());
        const draft: ProfileDraft = {
            ...withSections(saved, 'profile', (s) => s.slice(1)),
            bio: 'New bio',
            privacy: { stats: 'friends', jizz: 'public' },
            favorite_scenes: [saved.favorite_scenes[1]!, saved.favorite_scenes[0]!],
            banner: { ...saved.banner, type: 'none', scene_id: undefined },
        };
        const { body, uploads, empty } = editorChanges(saved, draft, defaults);
        expect(empty).toBe(false);
        expect(body.display_name).toBeUndefined();
        expect(body.bio).toBe('New bio');
        expect(body.tabs?.[0]?.sections).toHaveLength(1);
        // back to the default audience: reset
        expect(body.privacy).toEqual({ stats: 'default', jizz: 'public' });
        expect(body.favorite_scene_ids).toEqual([2, 1]);
        expect(body.favorite_marker_ids).toBeUndefined();
        expect(body.banner).toEqual({ type: 'none' });
        expect(uploads).toEqual({});
    });

    test('images: a pending upload is uploaded, a removed avatar is removed', () => {
        const saved = draftFromEdit(editState());
        const avatar = pending('a.png');
        const banner = pending('b.png');
        let c = editorChanges(
            saved,
            {
                ...saved,
                avatar: { version: 5, pending: avatar },
                banner: { ...saved.banner, type: 'upload', pending: banner },
            },
            defaults,
        );
        expect(c.uploads.avatar).toBe(avatar);
        expect(c.uploads.banner).toBe(banner);
        expect(c.body.banner).toBeUndefined();
        expect(c.empty).toBe(false);
        c = editorChanges(saved, { ...saved, avatar: { version: 0, pending: null } }, defaults);
        expect(c.body).toEqual({ remove_avatar: true });
        c = editorChanges(saved, { ...saved, banner: { ...saved.banner, scene_id: 9 } }, defaults);
        expect(c.body.banner).toEqual({ type: 'scene', scene_id: 9 });
    });

    test('privacy changes for the previews', () => {
        expect(privacyChanges({ a: 'public' }, { a: 'public' }, {})).toEqual({});
        expect(privacyChanges({ a: 'public' }, { a: 'private' }, { a: 'friends' })).toEqual({
            a: 'private',
        });
    });
});
