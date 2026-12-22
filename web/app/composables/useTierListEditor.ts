import type { InjectionKey } from 'vue';
import type { ItemPool } from '~/types/duels';
import type { TierList, TierListItem, TierListUpdateBody, TierPlacements } from '~/types/tierLists';

/**
 * A tier list being shown or edited (pages/tier-lists/[uuid].vue, docs/TIER_LISTS.md): its items,
 * the selection, and the changes. A move shows at once and is sent in the background, one
 * request after the other; the placements the server answers are applied once nothing else is
 * waiting. A refused change loads the list again. The changes made in another tab come through
 * the tier_list:changed event.
 */
export function useTierListEditor(uuid: string) {
    const api = useApiTierLists();
    const store = useDuelsStore();

    const list = shallowRef<TierList | null>(null);
    const items = shallowRef<TierListItem[]>([]);
    const loading = ref(true);
    const missing = ref(false);
    const error = ref('');
    const saving = ref(0);
    const selected = ref<Set<number>>(new Set());
    /** Select mode: a click on an item selects it instead of opening it (on with a selection) */
    const selectMode = ref(false);
    const selecting = computed(
        () => canEdit.value && (selectMode.value || selected.value.size > 0),
    );
    let anchor = 0;
    /** What just happened, for screen readers */
    const announcement = ref('');

    const tiers = computed(() => list.value?.tiers ?? []);
    const canEdit = computed(() => list.value?.mine === true && store.canCreateTierLists);
    const groups = computed(() => itemsByTier(tiers.value, items.value));
    const drag = usePointerDrag();

    let version = 0;
    // Newest version announced by the server, and whether what is shown may be wrong (a refused
    // change, a load dropped because of a move): both are settled once nothing is being sent
    let announced = 0;
    let stale = false;
    let chain: Promise<unknown> = Promise.resolve();
    let disposed = false;

    function adopt(next: TierList) {
        list.value = next;
        items.value = next.items;
        version = next.version;
        const known = new Set(next.items.map((i) => i.id));
        selected.value = new Set([...selected.value].filter((id) => known.has(id)));
    }

    let loadSeq = 0;
    async function load() {
        const mine = ++loadSeq;
        try {
            const next = await api.fetchTierList(uuid);
            // A move made meanwhile is more recent: its answer loads or applies the rest
            if (disposed || mine !== loadSeq) return;
            if (saving.value > 0) {
                stale = true;
                return;
            }
            stale = false;
            adopt(next);
            error.value = '';
        } catch (e) {
            if (mine !== loadSeq) return;
            const status = (e as { status?: number } | null)?.status;
            if (status === 404) missing.value = true;
            else error.value = e instanceof Error ? e.message : 'Failed to load the tier list';
        } finally {
            if (mine === loadSeq) loading.value = false;
        }
    }

    /** Sends a change after the ones before it; returns its answer, null when it was refused. */
    async function change(
        send: () => Promise<TierPlacements>,
        reload = false,
    ): Promise<TierPlacements | null> {
        saving.value++;
        error.value = '';
        const run = chain.then(send, send);
        chain = run.catch(() => {});
        let res: TierPlacements | null = null;
        let failed = false;
        try {
            res = await run;
            version = Math.max(version, res.version);
        } catch (e) {
            failed = true;
            stale = true;
            error.value = e instanceof Error ? e.message : 'Failed to save';
        }
        saving.value--;
        if (reload) stale = true;
        if (disposed || saving.value > 0) return res;
        const applied =
            res && !stale && announced <= version ? applyPlacements(items.value, res.items) : null;
        if (applied) {
            items.value = applied;
        } else {
            const message = error.value;
            await load();
            if (failed) error.value = message;
        }
        return res;
    }

    const nameOf = (id: number) => items.value.find((i) => i.id === id)?.name || 'Untitled';

    /** Puts items in a tier ('': the tray) before another one (0: at the end). */
    function move(ids: number[], tier: string, beforeId = 0) {
        if (!canEdit.value || ids.length === 0) return;
        items.value = moveItems(items.value, ids, tier, beforeId);
        const what = ids.length === 1 ? nameOf(ids[0]!) : `${ids.length} items`;
        announcement.value = `${what}: ${tierLabel(tiers.value, tier)}`;
        void change(() => api.moveTierItems(uuid, ids, tier, beforeId));
    }

    function remove(ids: number[]) {
        if (!canEdit.value || ids.length === 0) return;
        const gone = new Set(ids);
        items.value = items.value.filter((i) => !gone.has(i.id));
        selected.value = new Set([...selected.value].filter((id) => !gone.has(id)));
        announcement.value = `${ids.length} removed`;
        void change(() => api.removeTierItems(uuid, ids));
    }

    function unpin(ids: number[]) {
        if (!canEdit.value) return;
        const all = ids.length === 0;
        const which = new Set(ids);
        items.value = items.value.map((i) =>
            all || which.has(i.id) ? { ...i, manual: false } : i,
        );
        void change(() => api.unpinTierItems(uuid, ids));
    }

    const add = (what: { item_ids: number[] } | { pool: ItemPool }) =>
        change(() => api.addTierItems(uuid, what), true);

    /** Saves the settings of the list; throws when refused (the form shows why). */
    async function update(fields: Omit<TierListUpdateBody, 'expected_version'>) {
        // After the moves being sent: they change the version
        await chain;
        adopt(await api.updateTierList(uuid, { ...fields, expected_version: version }));
    }

    /** Selects or deselects an item; range: also what is between it and the last one. */
    function toggle(id: number, range = false) {
        const next = new Set(selected.value);
        const order = range ? tierOrder(tiers.value, items.value, true).map((i) => i.id) : [];
        const [from, to] = [order.indexOf(anchor), order.indexOf(id)];
        if (from >= 0 && to >= 0 && next.has(anchor)) {
            for (const i of order.slice(Math.min(from, to), Math.max(from, to) + 1)) next.add(i);
        } else if (!next.delete(id)) next.add(id);
        anchor = id;
        selected.value = next;
    }
    const clearSelection = () => {
        selected.value = new Set();
        selectMode.value = false;
    };
    /** Changes what is shown of some items (their stars, their like), not the list. */
    function patchItems(match: (i: TierListItem) => boolean, fields: Partial<TierListItem>) {
        items.value = items.value.map((i) => (match(i) ? { ...i, ...fields } : i));
    }
    /** The items a drag or a key on `id` moves: the selection when it is part of it. */
    const movedWith = (id: number): number[] =>
        selected.value.has(id)
            ? items.value.filter((i) => selected.value.has(i.id)).map((i) => i.id)
            : [id];

    let unsubscribe: (() => void) | null = null;
    let timer: ReturnType<typeof setTimeout> | null = null;
    onMounted(() => {
        void load();
        unsubscribe = onSSEEvent(TIER_LIST_CHANGED_EVENT, (e) => {
            const d = (e.data ?? {}) as { uuid?: string; version?: number; what?: string };
            if (d.uuid !== uuid) return;
            if (d.what === 'deleted') {
                missing.value = true;
                return;
            }
            // My own changes come back too: their answer gives the version
            announced = Math.max(announced, d.version ?? 0);
            if (timer) clearTimeout(timer);
            timer = setTimeout(() => {
                if (saving.value === 0 && announced > version) void load();
            }, 400);
        });
    });
    onScopeDispose(() => {
        disposed = true;
        unsubscribe?.();
        if (timer) clearTimeout(timer);
    });

    return {
        uuid,
        list,
        items,
        tiers,
        groups,
        loading,
        missing,
        error,
        saving,
        selected,
        selectMode,
        selecting,
        announcement,
        canEdit,
        drag,
        load,
        adopt,
        move,
        remove,
        unpin,
        add,
        update,
        toggle,
        clearSelection,
        patchItems,
        movedWith,
    };
}

export type TierListEditor = ReturnType<typeof useTierListEditor>;

const TIER_LIST_EDITOR_KEY: InjectionKey<TierListEditor> = Symbol('tier-list-editor');

export const provideTierListEditor = (editor: TierListEditor) =>
    provide(TIER_LIST_EDITOR_KEY, editor);

export function useTierListEditorContext(): TierListEditor {
    const editor = inject(TIER_LIST_EDITOR_KEY);
    if (!editor) throw new Error('No tier list editor provided');
    return editor;
}
