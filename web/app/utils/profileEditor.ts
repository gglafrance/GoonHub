// The profile editor's draft and its operations (docs/PROFILES.md, "Editor"). Every operation
// is pure and returns a new value (the undo history keeps references), tests in
// web/tests/profileEditor.test.ts. Layout helpers shared with the page are in profileLayout.ts.
import type {
    ImageCrop,
    ProfileBlock,
    ProfileBlockConfig,
    ProfileBlockTypeInfo,
    ProfileEdit,
    ProfileEditorSaveBody,
    ProfileLayoutBlock,
    ProfileSectionConfig,
    ProfileTabConfig,
} from '~/types/profile';
import type { SceneListItem } from '~/types/scene';
import type { WidgetMarker } from '~/types/homepageMarkerWidgets';
import type { Audience } from '~/types/social';
import type { MarkerWithScene } from '~/types/marker';
import { moveItem } from './profile';
import { layoutIds, newLayoutId, newSection } from './profileLayout';
import type { BlockPosition } from './profileLayout';

/** An image picked and cropped in the browser, uploaded when the draft is saved. */
export interface PendingImage {
    file: File;
    /** Object URL of the file (revoked by the editor when it is dropped) */
    url: string;
    crop: ImageCrop;
    natural: { width: number; height: number };
}

export interface DraftBanner {
    type: 'none' | 'scene' | 'upload';
    scene_id?: number;
    version: number;
    /** URL of the saved banner (scene thumbnail or upload) */
    url?: string;
    pending: PendingImage | null;
}

/** Everything the editor changes, saved at once (PUT /profiles/me/editor + the uploads). */
export interface ProfileDraft {
    display_name: string;
    bio: string;
    tabs: ProfileTabConfig[];
    /** Effective audience of every privacy item */
    privacy: Record<string, Audience>;
    favorite_scenes: SceneListItem[];
    favorite_markers: WidgetMarker[];
    avatar: { version: number; pending: PendingImage | null };
    banner: DraftBanner;
}

/** What the inspector shows. */
export type EditorSelection =
    | { kind: 'block'; id: string }
    | { kind: 'section'; id: string }
    | { kind: 'tab'; id: string }
    | { kind: 'identity' }
    | { kind: 'palette'; target: BlockPosition | null };

export function draftFromEdit(state: ProfileEdit): ProfileDraft {
    const banner = state.banner;
    return {
        display_name: state.display_name,
        bio: state.bio,
        tabs: state.tabs,
        privacy: Object.fromEntries(state.privacy.items.map((i) => [i.key, i.audience])),
        favorite_scenes: state.favorite_scenes,
        favorite_markers: state.favorite_markers,
        avatar: { version: state.avatar_version, pending: null },
        banner: {
            type: banner.type,
            scene_id: banner.scene_id,
            version: banner.version,
            url: banner.url,
            pending: null,
        },
    };
}

/** The default audience of every privacy item. */
export function privacyDefaults(state: ProfileEdit): Record<string, Audience> {
    return Object.fromEntries(state.privacy.items.map((i) => [i.key, i.default]));
}

// --- Tabs ---

export function draftTab(d: ProfileDraft, id: string): ProfileTabConfig | undefined {
    return d.tabs.find((t) => t.id === id);
}

/** Applies a change to one tab. */
export function withTab(
    d: ProfileDraft,
    id: string,
    change: (t: ProfileTabConfig) => ProfileTabConfig,
): ProfileDraft {
    return { ...d, tabs: d.tabs.map((t) => (t.id === id ? change(t) : t)) };
}

/** Applies a change to the sections of one tab. */
export function withSections(
    d: ProfileDraft,
    tabId: string,
    change: (sections: ProfileSectionConfig[]) => ProfileSectionConfig[],
): ProfileDraft {
    return withTab(d, tabId, (t) => ({ ...t, sections: change(t.sections ?? []) }));
}

export function moveTabTo(d: ProfileDraft, from: number, to: number): ProfileDraft {
    return { ...d, tabs: moveItem(d.tabs, from, to) };
}

/** Adds a custom tab with one full-width section after the others. */
export function addCustomTab(
    d: ProfileDraft,
    title = 'New tab',
    random = Math.random,
): { draft: ProfileDraft; id: string } {
    const taken = layoutIds(d.tabs);
    const id = newLayoutId('t', taken, random);
    const tab: ProfileTabConfig = {
        id,
        kind: 'custom',
        title,
        icon: 'heroicons:squares-2x2',
        visible: true,
        sections: [newSection(newLayoutId('s', [id, ...taken], random))],
    };
    return { draft: { ...d, tabs: [...d.tabs, tab] }, id };
}

/** Removes a custom tab (built-in tabs are only hidden). */
export function removeTab(d: ProfileDraft, id: string): ProfileDraft {
    return { ...d, tabs: d.tabs.filter((t) => t.id !== id || t.kind !== 'custom') };
}

// --- Sections ---

const cloneSections = (sections: ProfileSectionConfig[]): ProfileSectionConfig[] =>
    sections.map((s) => ({ ...s, columns: s.columns.map((c) => c.slice()) }));

export function insertSection(
    sections: ProfileSectionConfig[],
    index: number,
    section: ProfileSectionConfig,
): ProfileSectionConfig[] {
    const out = sections.slice();
    out.splice(Math.max(0, Math.min(index, out.length)), 0, section);
    return out;
}

export function removeSectionAt(
    sections: ProfileSectionConfig[],
    index: number,
): ProfileSectionConfig[] {
    return sections.filter((_, i) => i !== index);
}

/** A copy of a section (new ids for it and its blocks) right after it. */
export function duplicateSectionAt(
    sections: ProfileSectionConfig[],
    index: number,
    taken: string[],
    random = Math.random,
): ProfileSectionConfig[] {
    const source = sections[index];
    if (!source) return sections;
    const used = [...taken];
    const fresh = (prefix: string) => {
        const id = newLayoutId(prefix, used, random);
        used.push(id);
        return id;
    };
    const copy: ProfileSectionConfig = {
        id: fresh('s'),
        template: source.template,
        columns: source.columns.map((col) =>
            col.map((b) => ({ ...b, config: { ...b.config }, id: fresh('b') })),
        ),
    };
    return insertSection(sections, index + 1, copy);
}

/** Section index after a keyboard move (up or down), or null at the edge. */
export function sectionNeighbour(count: number, index: number, direction: -1 | 1): number | null {
    const to = index + direction;
    return to < 0 || to >= count ? null : to;
}

/**
 * The template of a section whose first column takes `ratio` (0-1) of its width: with two
 * columns the closest of 1/3, 1/2 and 2/3 (the resize handle snaps to them).
 */
export function templateForSplit(columns: number, ratio: number): string {
    if (columns <= 1) return '1';
    if (columns >= 3) return '1-1-1';
    const options: [string, number][] = [
        ['1-2', 1 / 3],
        ['1-1', 1 / 2],
        ['2-1', 2 / 3],
    ];
    let best = options[1]!;
    for (const o of options) {
        if (Math.abs(o[1] - ratio) < Math.abs(best[1] - ratio)) best = o;
    }
    return best[0];
}

// --- Blocks ---

export function findBlock(sections: ProfileSectionConfig[], id: string): BlockPosition | null {
    for (let s = 0; s < sections.length; s++) {
        const cols = sections[s]!.columns;
        for (let c = 0; c < cols.length; c++) {
            const index = cols[c]!.findIndex((b) => b.id === id);
            if (index >= 0) return { section: s, column: c, index };
        }
    }
    return null;
}

export function blockAt(
    sections: ProfileSectionConfig[],
    at: BlockPosition,
): ProfileLayoutBlock | undefined {
    return sections[at.section]?.columns[at.column]?.[at.index];
}

/** Inserts a block at a position (an index past the end appends). */
export function insertBlock(
    sections: ProfileSectionConfig[],
    at: BlockPosition,
    block: ProfileLayoutBlock,
): ProfileSectionConfig[] {
    const out = cloneSections(sections);
    const col = out[at.section]?.columns[at.column];
    if (!col) return sections;
    col.splice(Math.max(0, Math.min(at.index, col.length)), 0, block);
    return out;
}

export function removeBlockAt(
    sections: ProfileSectionConfig[],
    at: BlockPosition,
): ProfileSectionConfig[] {
    const out = cloneSections(sections);
    const col = out[at.section]?.columns[at.column];
    if (!col || at.index < 0 || at.index >= col.length) return sections;
    col.splice(at.index, 1);
    return out;
}

export function replaceBlockAt(
    sections: ProfileSectionConfig[],
    at: BlockPosition,
    block: ProfileLayoutBlock,
): ProfileSectionConfig[] {
    const out = cloneSections(sections);
    const col = out[at.section]?.columns[at.column];
    if (!col || at.index < 0 || at.index >= col.length) return sections;
    col[at.index] = block;
    return out;
}

/** A copy of a block (new id) right after it. */
export function duplicateBlockAt(
    sections: ProfileSectionConfig[],
    at: BlockPosition,
    id: string,
): ProfileSectionConfig[] {
    const block = blockAt(sections, at);
    if (!block) return sections;
    return insertBlock(
        sections,
        { ...at, index: at.index + 1 },
        { ...block, config: { ...block.config }, id },
    );
}

/** A new block of a type (a custom list block shows the first list). */
export function newBlock(type: string, id: string, firstListId?: number): ProfileLayoutBlock {
    const config: ProfileBlockConfig = {};
    if (type === 'custom_list' && firstListId) config.list_id = firstListId;
    return { id, type, visible: true, locked_placeholder: false, config };
}

/** The options of a block with the defaults filled in, unknown keys dropped. */
export function resolvedConfig(
    config: ProfileBlockConfig,
    info: ProfileBlockTypeInfo | undefined,
): ProfileBlockConfig {
    const out: ProfileBlockConfig = {};
    for (const opt of info?.options ?? []) {
        const v = config[opt.key];
        out[opt.key] = v === undefined || v === '' ? opt.default : v;
    }
    return out;
}

/**
 * The cache key of a block preview: its type and options (defaults filled in), so moving a
 * block or toggling it never fetches again and two blocks with the same options share data.
 */
export function blockPreviewKey(
    block: Pick<ProfileLayoutBlock, 'type' | 'config'>,
    info: ProfileBlockTypeInfo | undefined,
): string {
    const cfg = resolvedConfig(block.config ?? {}, info);
    const entries = Object.keys(cfg)
        .sort()
        .map((k) => `${k}=${cfg[k]}`);
    return `${block.type}?${entries.join('&')}`;
}

/** The showcase blocks are rendered from the draft (no request): their content is edited here. */
export function showcaseBlock(
    block: ProfileLayoutBlock,
    info: ProfileBlockTypeInfo | undefined,
    d: Pick<ProfileDraft, 'favorite_scenes' | 'favorite_markers'>,
): ProfileBlock | null {
    const base = {
        id: block.id,
        type: block.type,
        label: info?.label ?? block.type,
        privacy_item: info?.privacy_item ?? '',
        config: resolvedConfig(block.config, info),
        locked: false,
    };
    if (block.type === 'favorite_scenes') {
        return {
            ...base,
            empty: d.favorite_scenes.length === 0,
            scenes: d.favorite_scenes.map((scene) => ({ scene })),
        };
    }
    if (block.type === 'favorite_markers') {
        return { ...base, empty: d.favorite_markers.length === 0, markers: d.favorite_markers };
    }
    return null;
}

/** "section 2 of 3, column 1 of 2, position 1 of 4" (the announcements of keyboard moves). */
export function describeBlockPosition(sections: ProfileSectionConfig[], at: BlockPosition): string {
    const section = sections[at.section];
    if (!section) return '';
    const cols = section.columns.length;
    const size = section.columns[at.column]?.length ?? 0;
    const parts = [`section ${at.section + 1} of ${sections.length}`];
    if (cols > 1) parts.push(`column ${at.column + 1} of ${cols}`);
    parts.push(`position ${at.index + 1} of ${size}`);
    return parts.join(', ');
}

/** A marker picked with the search picker, as the favorite markers block shows it. */
export function widgetMarkerOf(m: MarkerWithScene): WidgetMarker {
    return {
        id: m.id,
        scene_id: m.scene_id,
        scene_title: m.scene_title,
        label: m.label,
        color: m.color,
        timestamp: m.timestamp,
        end_timestamp: m.end_timestamp,
        has_thumbnail: !!m.thumbnail_path,
        has_animated: !!m.animated_thumbnail_path,
        updated_at: m.updated_at,
        tags: m.tags,
    };
}

// --- Images ---

/**
 * CSS of an image in a box showing only its crop rectangle (the live preview of a pending
 * upload): sizes and offsets in % of the box.
 */
export function cropPreviewStyle(
    natural: { width: number; height: number },
    crop: ImageCrop,
): { width: string; height: string; left: string; top: string } {
    const w = crop.w > 0 ? crop.w : natural.width || 1;
    const h = crop.h > 0 ? crop.h : natural.height || 1;
    const pct = (v: number) => `${Math.round(v * 10000) / 100}%`;
    return {
        width: pct(natural.width / w),
        height: pct(natural.height / h),
        left: pct(-crop.x / w),
        top: pct(-crop.y / h),
    };
}

// --- Save ---

export interface EditorChanges {
    body: ProfileEditorSaveBody;
    uploads: { avatar?: PendingImage; banner?: PendingImage };
    empty: boolean;
}

/** The privacy choices of the draft that differ from the saved ones ('default' = reset). */
export function privacyChanges(
    saved: Record<string, Audience>,
    draft: Record<string, Audience>,
    defaults: Record<string, Audience>,
): Record<string, Audience | 'default'> {
    const out: Record<string, Audience | 'default'> = {};
    for (const [key, audience] of Object.entries(draft)) {
        if (saved[key] === audience) continue;
        out[key] = defaults[key] === audience ? 'default' : audience;
    }
    return out;
}

const sameIds = (a: { id: number }[], b: { id: number }[]) =>
    a.length === b.length && a.every((x, i) => x.id === b[i]!.id);

/** What saving the draft sends: the JSON changes and the images to upload after them. */
export function editorChanges(
    saved: ProfileDraft,
    draft: ProfileDraft,
    defaults: Record<string, Audience>,
): EditorChanges {
    const body: ProfileEditorSaveBody = {};
    const uploads: EditorChanges['uploads'] = {};
    if (draft.display_name !== saved.display_name) body.display_name = draft.display_name;
    if (draft.bio !== saved.bio) body.bio = draft.bio;
    if (draft.tabs !== saved.tabs && JSON.stringify(draft.tabs) !== JSON.stringify(saved.tabs)) {
        body.tabs = draft.tabs;
    }
    const privacy = privacyChanges(saved.privacy, draft.privacy, defaults);
    if (Object.keys(privacy).length) body.privacy = privacy;
    if (!sameIds(draft.favorite_scenes, saved.favorite_scenes)) {
        body.favorite_scene_ids = draft.favorite_scenes.map((s) => s.id);
    }
    if (!sameIds(draft.favorite_markers, saved.favorite_markers)) {
        body.favorite_marker_ids = draft.favorite_markers.map((m) => m.id);
    }
    const b = draft.banner;
    if (b.pending) {
        uploads.banner = b.pending;
    } else if (b.type !== saved.banner.type || b.scene_id !== saved.banner.scene_id) {
        if (b.type === 'none') body.banner = { type: 'none' };
        else if (b.type === 'scene' && b.scene_id)
            body.banner = { type: 'scene', scene_id: b.scene_id };
    }
    if (draft.avatar.pending) uploads.avatar = draft.avatar.pending;
    else if (draft.avatar.version === 0 && saved.avatar.version > 0) body.remove_avatar = true;
    const empty = Object.keys(body).length === 0 && !uploads.avatar && !uploads.banner;
    return { body, uploads, empty };
}
