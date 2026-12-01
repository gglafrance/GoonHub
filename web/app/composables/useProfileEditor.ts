import type { ComputedRef, InjectionKey, Ref } from 'vue';
import type {
    ProfileBlock,
    ProfileBlockTypeInfo,
    ProfileEdit,
    ProfileLayoutBlock,
    ProfileSectionConfig,
    ProfileViewAs,
} from '~/types/profile';
import type { Audience } from '~/types/social';
import type { EditorChanges, EditorSelection, ProfileDraft } from '~/utils/profileEditor';
import type { UndoHistory } from '~/utils/undoHistory';
import type { BlockPosition } from '~/utils/profileLayout';
import type { DragItem, PointerDrag } from '~/composables/usePointerDrag';

/** A block preview of the editor: loading, the block as the owner sees it, or failed. */
export interface BlockPreview {
    status: 'loading' | 'ready' | 'error';
    block?: ProfileBlock;
}

/**
 * State of the profile editor (docs/PROFILES.md, "Editor"): the server edit state, the draft
 * with its undo history, the selection shown by the inspector, the tab being edited, the
 * "View as" audience, the block previews, the drag and drop (pointer and keyboard), the save.
 * Created by ProfileEditorRoot, injected by its sub-components (useProfileEditorContext).
 */
export interface ProfileEditor {
    state: Ref<ProfileEdit>;
    saved: Ref<ProfileDraft>;
    history: Ref<UndoHistory<ProfileDraft>>;
    draft: ComputedRef<ProfileDraft>;
    changes: ComputedRef<EditorChanges>;
    dirty: ComputedRef<boolean>;
    defaults: ComputedRef<Record<string, Audience>>;
    /** A new draft (one undo step; edits of the same group close in time make one step) */
    commit: (next: ProfileDraft, group?: string) => void;
    undo: () => void;
    redo: () => void;
    canUndo: ComputedRef<boolean>;
    canRedo: ComputedRef<boolean>;
    activeTab: Ref<string>;
    sections: ComputedRef<ProfileSectionConfig[]>;
    updateSections: (
        change: (sections: ProfileSectionConfig[]) => ProfileSectionConfig[],
        group?: string,
    ) => void;
    selection: Ref<EditorSelection | null>;
    select: (s: EditorSelection | null) => void;
    viewAs: Ref<ProfileViewAs>;
    typeInfo: (type: string) => ProfileBlockTypeInfo | undefined;
    blockLabel: (block: ProfileLayoutBlock) => string;
    newId: (prefix: string) => string;
    can: ComputedRef<{
        edit: boolean;
        layout: boolean;
        customTabs: boolean;
        upload: boolean;
        scenes: boolean;
    }>;
    /** Polite announcement for screen readers (aria-live) */
    message: Ref<string>;
    announce: (text: string) => void;
    drag: PointerDrag;
    /** The item moved with the keyboard (Space or Enter on its handle, then the arrows) */
    grabbed: Ref<DragItem | null>;
    onHandleKey: (e: KeyboardEvent, item: DragItem) => void;
    /** Adds a block of a type at a position (default: the end of the first column) */
    addBlock: (type: string, at?: BlockPosition | null) => void;
    previewOf: (block: ProfileLayoutBlock) => BlockPreview;
    invalidatePreviews: (type?: string) => void;
    /** Object URL of a picked file, revoked when the editor closes */
    objectUrl: (file: File) => string;
    saving: Ref<boolean>;
    error: Ref<string>;
    save: () => Promise<boolean>;
    discard: () => void;
    /** Re-reads the edit state (custom lists changed) without touching the draft */
    refreshState: () => Promise<void>;
}

const PROFILE_EDITOR_KEY: InjectionKey<ProfileEditor> = Symbol('profileEditor');

const PREVIEW_DEBOUNCE_MS = 300;

export function provideProfileEditor(
    initial: ProfileEdit,
    opts: { tab: string; seed: ProfileBlock[]; onSaved: () => void },
): ProfileEditor {
    const api = useApiProfiles();
    const perms = useMyPermissions();
    const socialStore = useSocialStore();

    const state = ref(initial) as Ref<ProfileEdit>;
    const saved = ref(draftFromEdit(initial)) as Ref<ProfileDraft>;
    const history = ref(createUndoHistory(saved.value)) as Ref<UndoHistory<ProfileDraft>>;
    const draft = computed(() => history.value.present);
    const defaults = computed(() => privacyDefaults(state.value));
    const changes = computed(() => editorChanges(saved.value, draft.value, defaults.value));
    const dirty = computed(() => !changes.value.empty);

    const commit = (next: ProfileDraft, group?: string) => {
        history.value = pushUndo(history.value, next, { group });
    };

    const activeTab = ref(
        initial.tabs.some((t) => t.id === opts.tab && tabHasSections(t.kind))
            ? opts.tab
            : 'profile',
    );
    const sections = computed(() => draftTab(draft.value, activeTab.value)?.sections ?? []);
    // The tab being edited went away (deleted, or an undo of its creation)
    watch(draft, (d) => {
        if (!draftTab(d, activeTab.value)) activeTab.value = 'profile';
    });
    const updateSections = (
        change: (s: ProfileSectionConfig[]) => ProfileSectionConfig[],
        group?: string,
    ) => commit(withSections(draft.value, activeTab.value, change), group);

    const selection = ref<EditorSelection | null>(null);
    const select = (s: EditorSelection | null) => {
        selection.value = s;
    };
    const viewAs = ref<ProfileViewAs>('self');

    const typeInfo = (type: string) => state.value.block_types.find((t) => t.type === type);
    const blockLabel = (block: ProfileLayoutBlock) => {
        if (block.type === 'custom_list') {
            const list = state.value.lists.find((l) => l.id === Number(block.config.list_id));
            if (list) return list.title;
        }
        return typeInfo(block.type)?.label ?? block.type;
    };
    const newId = (prefix: string) => newLayoutId(prefix, layoutIds(draft.value.tabs));

    const can = computed(() => ({
        edit: perms.has('profiles:edit'),
        layout: perms.has('profiles:customize_layout'),
        customTabs: perms.has('profiles:customize_layout') && perms.has('profiles:custom_tabs'),
        upload: perms.has('profiles:upload_images'),
        scenes: perms.has('scenes:view'),
    }));

    const message = ref('');
    const announce = (text: string) => {
        // Re-set so that the same text is announced again
        message.value = '';
        nextTick(() => (message.value = text));
    };

    // --- Block previews: keyed by type and options, fetched in batches ---
    const previews = ref<Record<string, BlockPreview>>({});
    // Queued by block (a block whose options change while waiting is fetched once, with its
    // latest options)
    const queued = new Map<string, { key: string; block: ProfileLayoutBlock }>();
    let timer: ReturnType<typeof setTimeout> | null = null;
    const keyOf = (b: Pick<ProfileLayoutBlock, 'type' | 'config'>) =>
        blockPreviewKey(b, typeInfo(b.type));

    for (const b of opts.seed) {
        if (!b.locked && !b.failed) previews.value[keyOf(b)] = { status: 'ready', block: b };
    }

    async function flush() {
        timer = null;
        const byKey = new Map<string, ProfileLayoutBlock>();
        for (const { key, block } of queued.values()) {
            if (!previews.value[key]) byKey.set(key, block);
        }
        queued.clear();
        const batch = Array.from(byKey.entries());
        for (const [key] of batch) previews.value[key] = { status: 'loading' };
        const max = state.value.limits.max_blocks_per_tab;
        for (let i = 0; i < batch.length; i += max) {
            const chunk = batch.slice(i, i + max);
            try {
                const res = await api.previewBlocks(
                    chunk.map(([, b]) => ({ ...b, id: undefined, visible: true })),
                );
                chunk.forEach(([key], j) => {
                    const block = res.blocks[j];
                    previews.value[key] = block ? { status: 'ready', block } : { status: 'error' };
                });
            } catch {
                for (const [key] of chunk) previews.value[key] = { status: 'error' };
            }
        }
    }

    function previewOf(block: ProfileLayoutBlock): BlockPreview {
        const local = showcaseBlock(block, typeInfo(block.type), draft.value);
        if (local) return { status: 'ready', block: local };
        const key = keyOf(block);
        const entry = previews.value[key];
        if (entry) return entry;
        if (!can.value.layout) return { status: 'error' };
        const slot = block.id ?? key;
        if (queued.get(slot)?.key !== key) {
            queued.set(slot, { key, block });
            if (timer) clearTimeout(timer);
            timer = setTimeout(flush, PREVIEW_DEBOUNCE_MS);
        }
        return { status: 'loading' };
    }

    function invalidatePreviews(type?: string) {
        const next: Record<string, BlockPreview> = {};
        for (const [key, value] of Object.entries(previews.value)) {
            if (type && !key.startsWith(`${type}?`)) next[key] = value;
        }
        previews.value = next;
    }

    // --- Drag and drop ---
    const drag = usePointerDrag();
    const grabbed = ref<DragItem | null>(null);
    let beforeGrab: UndoHistory<ProfileDraft> | null = null;

    const focusHandle = (item: DragItem) =>
        nextTick(() =>
            document
                .querySelector<HTMLElement>(`[data-drag-handle="${item.kind}:${item.id}"]`)
                ?.focus(),
        );

    function keyboardMove(item: DragItem, key: string): string | null {
        const group = `kbd:${item.kind}:${item.id}`;
        const push = (next: ProfileDraft) => {
            history.value = pushUndo(history.value, next, { group, groupWindowMs: Infinity });
        };
        if (item.kind === 'block') {
            const at = findBlock(sections.value, item.id);
            const dir = {
                ArrowUp: 'up',
                ArrowDown: 'down',
                ArrowLeft: 'left',
                ArrowRight: 'right',
            }[key] as 'up' | 'down' | 'left' | 'right' | undefined;
            if (!at || !dir) return null;
            const to = neighbourPosition(sections.value, at, dir);
            if (!to) return 'Cannot move further.';
            push(withSections(draft.value, activeTab.value, (s) => moveBlock(s, at, to)));
            const now = findBlock(sections.value, item.id);
            return now ? `${item.label}: ${describeBlockPosition(sections.value, now)}.` : null;
        }
        if (item.kind === 'section') {
            const index = sections.value.findIndex((s) => s.id === item.id);
            const delta = key === 'ArrowUp' || key === 'ArrowLeft' ? -1 : 1;
            const to = sectionNeighbour(sections.value.length, index, delta);
            if (index < 0 || to === null) return 'Cannot move further.';
            push(withSections(draft.value, activeTab.value, (s) => moveItem(s, index, to)));
            return `Section ${to + 1} of ${sections.value.length}.`;
        }
        if (item.kind === 'tab') {
            const tabs = draft.value.tabs;
            const index = tabs.findIndex((t) => t.id === item.id);
            const delta = key === 'ArrowUp' || key === 'ArrowLeft' ? -1 : 1;
            const to = index + delta;
            if (index < 0 || to < 0 || to >= tabs.length) return 'Cannot move further.';
            push(moveTabTo(draft.value, index, to));
            return `${item.label}: tab ${to + 1} of ${tabs.length}.`;
        }
        return null;
    }

    function onHandleKey(e: KeyboardEvent, item: DragItem) {
        const held = grabbed.value;
        const isHeld = held?.kind === item.kind && held.id === item.id;
        if (e.key === ' ' || e.key === 'Enter') {
            e.preventDefault();
            if (isHeld) {
                grabbed.value = null;
                beforeGrab = null;
                announce(`${item.label} dropped.`);
            } else {
                grabbed.value = item;
                beforeGrab = history.value;
                announce(
                    `${item.label} grabbed. Use the arrow keys to move it, Space to drop it, Escape to cancel.`,
                );
            }
            return;
        }
        if (!isHeld) return;
        if (e.key === 'Escape') {
            e.preventDefault();
            if (beforeGrab) history.value = beforeGrab;
            grabbed.value = null;
            beforeGrab = null;
            announce(`Move cancelled, ${item.label} is back in place.`);
            focusHandle(item);
            return;
        }
        if (e.key === 'Tab') {
            grabbed.value = null;
            beforeGrab = null;
            return;
        }
        if (e.key.startsWith('Arrow')) {
            e.preventDefault();
            const text = keyboardMove(item, e.key);
            if (text) announce(text);
            focusHandle(item);
        }
    }

    function addBlock(type: string, at?: BlockPosition | null) {
        const target = at ?? { section: 0, column: 0, index: Number.MAX_SAFE_INTEGER };
        const id = newId('b');
        const block = newBlock(type, id, state.value.lists[0]?.id);
        let next = sections.value;
        if (next.length === 0) next = [newSection(newId('s'))];
        commit(withSections(draft.value, activeTab.value, () => insertBlock(next, target, block)));
        selection.value = { kind: 'block', id };
        announce(`${blockLabel(block)} added.`);
    }

    // --- Images ---
    const urls = new Set<string>();
    const objectUrl = (file: File) => {
        const url = URL.createObjectURL(file);
        urls.add(url);
        return url;
    };
    onScopeDispose(() => {
        if (timer) clearTimeout(timer);
        for (const url of urls) URL.revokeObjectURL(url);
    });

    // --- Save ---
    const saving = ref(false);
    const error = ref('');

    function rebase(next: ProfileEdit, keep?: Partial<ProfileDraft>) {
        state.value = next;
        saved.value = draftFromEdit(next);
        history.value = createUndoHistory(keep ? { ...saved.value, ...keep } : saved.value);
    }

    async function save(): Promise<boolean> {
        const { body, uploads, empty } = changes.value;
        if (empty || saving.value) return true;
        saving.value = true;
        error.value = '';
        const failed: Partial<ProfileDraft> = {};
        let next = state.value;
        try {
            if (Object.keys(body).length) next = await api.saveEditor(body);
        } catch (e: unknown) {
            error.value = e instanceof Error ? e.message : 'Failed to save the profile';
            saving.value = false;
            return false;
        }
        const problems: string[] = [];
        if (uploads.avatar) {
            try {
                await api.uploadAvatar(uploads.avatar.file, uploads.avatar.crop);
            } catch (e: unknown) {
                failed.avatar = draft.value.avatar;
                problems.push(`the avatar: ${e instanceof Error ? e.message : 'upload failed'}`);
            }
        }
        if (uploads.banner) {
            try {
                await api.uploadBanner(uploads.banner.file, uploads.banner.crop);
            } catch (e: unknown) {
                failed.banner = draft.value.banner;
                problems.push(`the banner: ${e instanceof Error ? e.message : 'upload failed'}`);
            }
        }
        try {
            if (uploads.avatar || uploads.banner) next = await api.getMyProfile();
        } catch {
            // the saved state is still the JSON answer
        }
        rebase(next, failed);
        if (problems.length) error.value = `Saved, except ${problems.join('; ')}`;
        saving.value = false;
        socialStore.refresh();
        opts.onSaved();
        announce(problems.length ? error.value : 'Profile saved.');
        return problems.length === 0;
    }

    function discard() {
        history.value = createUndoHistory(saved.value);
        error.value = '';
        announce('Changes discarded.');
    }

    async function refreshState() {
        const next = await api.getMyProfile();
        state.value = next;
        invalidatePreviews('custom_list');
    }

    const editor: ProfileEditor = {
        state,
        saved,
        history,
        draft,
        changes,
        dirty,
        defaults,
        commit,
        undo: () => (history.value = undoStep(history.value)),
        redo: () => (history.value = redoStep(history.value)),
        canUndo: computed(() => canUndo(history.value)),
        canRedo: computed(() => canRedo(history.value)),
        activeTab,
        sections,
        updateSections,
        selection,
        select,
        viewAs,
        typeInfo,
        blockLabel,
        newId,
        can,
        message,
        announce,
        drag,
        grabbed,
        onHandleKey,
        addBlock,
        previewOf,
        invalidatePreviews,
        objectUrl,
        saving,
        error,
        save,
        discard,
        refreshState,
    };
    provide(PROFILE_EDITOR_KEY, editor);
    return editor;
}

export function useProfileEditorContext(): ProfileEditor {
    const editor = inject(PROFILE_EDITOR_KEY);
    if (!editor) throw new Error('useProfileEditorContext outside of ProfileEditorRoot');
    return editor;
}
