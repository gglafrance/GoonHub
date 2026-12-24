<script setup lang="ts">
import type { TierDirection } from '~/utils/tierLists';

// The tiers and, for the owner, the items not placed yet (docs/TIER_LISTS.md, "Editor").
// Keys on an item: arrows go from one to the next, Enter opens the viewer. Editing: Shift+arrows
// move it, 1-9 or the letter of a tier send it there, 0 back to the tray, Space selects, Delete
// removes, Escape clears the selection.
const editor = useTierListEditorContext();
const { list, items, tiers, groups, canEdit, selecting, drag, announcement } = editor;
const viewer = useTierViewerContext();
const prefs = useTierListPrefs();
// Height of a landscape picture; everything else follows (tierCardBox)
const SIZES = {
    sm: '[--tier-h:52px] sm:[--tier-h:84px]',
    md: '[--tier-h:74px] sm:[--tier-h:132px]',
    lg: '[--tier-h:170px] sm:[--tier-h:208px]',
};
const root = ref<HTMLElement | null>(null);

const tray = computed(() => groups.value.get('') ?? []);
// One item takes the focus of the Tab key; the arrows move it
const focusedId = ref(0);
const ordered = computed(() => tierOrder(tiers.value, items.value, true));
const focusId = computed(() =>
    items.value.some((i) => i.id === focusedId.value)
        ? focusedId.value
        : (ordered.value[0]?.id ?? 0),
);

async function focusItem(id: number) {
    focusedId.value = id;
    await nextTick();
    root.value?.querySelector<HTMLElement>(`[data-tier-item="${id}"]`)?.focus();
}
defineExpose({ focusItem });

const DIRECTIONS: Record<string, TierDirection> = {
    ArrowLeft: 'left',
    ArrowRight: 'right',
    ArrowUp: 'up',
    ArrowDown: 'down',
};

function goTo(id: number, direction: TierDirection) {
    if (direction === 'left' || direction === 'right') {
        const at = ordered.value.findIndex((i) => i.id === id);
        const next = ordered.value[at + (direction === 'left' ? -1 : 1)];
        if (next) void focusItem(next.id);
        return;
    }
    // The same place in the next tier that has items
    const rows = [...tiers.value.map((t) => t.key), ''].map((k) => groups.value.get(k) ?? []);
    let row = rows.findIndex((r) => r.some((i) => i.id === id));
    const at = rows[row]?.findIndex((i) => i.id === id) ?? 0;
    const step = direction === 'up' ? -1 : 1;
    for (row += step; row >= 0 && row < rows.length; row += step) {
        const r = rows[row]!;
        if (r.length) {
            void focusItem(r[Math.min(at, r.length - 1)]!.id);
            return;
        }
    }
}

function onKeydown(e: KeyboardEvent) {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    const el = (e.target as HTMLElement).closest<HTMLElement>('[data-tier-item]');
    const id = Number(el?.dataset.tierItem ?? 0);
    if (!id) return;
    const direction = DIRECTIONS[e.key];
    const tier = canEdit.value ? tierOfKey(tiers.value, e.key) : undefined;
    if (direction && !e.shiftKey) {
        goTo(id, direction);
    } else if (e.key === 'Enter') {
        viewer.open(id);
    } else if (!canEdit.value) {
        return;
    } else if (direction) {
        const to = keyboardMove(tiers.value, items.value, id, direction);
        if (to) {
            editor.move([id], to.tier, to.beforeId);
            void focusItem(id);
        }
    } else if (tier !== undefined) {
        editor.move(editor.movedWith(id), tier);
        void focusItem(id);
    } else if (e.key === ' ') {
        editor.toggle(id);
    } else if (e.key === 'Delete') {
        const at = ordered.value.findIndex((i) => i.id === id);
        const ids = editor.movedWith(id);
        const next = ordered.value.slice(at + 1).find((i) => !ids.includes(i.id));
        editor.remove(ids);
        if (next) void focusItem(next.id);
    } else if (e.key === 'Escape' && selecting.value) {
        editor.clearSelection();
    } else {
        return;
    }
    e.preventDefault();
    e.stopPropagation();
}
const onFocusin = (e: FocusEvent) => {
    const el = (e.target as HTMLElement).closest<HTMLElement>('[data-tier-item]');
    if (el) focusedId.value = Number(el.dataset.tierItem);
};
</script>

<template>
    <div
        ref="root"
        class="space-y-5"
        :class="SIZES[prefs.size]"
        @keydown="onKeydown"
        @focusin="onFocusin"
    >
        <div class="border-border bg-panel/60 overflow-hidden rounded-xl border">
            <TierListsRow
                v-for="t in tiers"
                :key="t.key"
                :tier="t"
                :items="groups.get(t.key) ?? []"
                :focus-id="focusId"
            />
        </div>

        <section v-if="canEdit">
            <div class="mb-2 flex flex-wrap items-center gap-3">
                <h2 class="text-sm font-semibold text-white">Not placed</h2>
                <span class="text-dim font-mono text-[11px]">{{ tray.length }}</span>
                <slot name="tray-actions" :count="tray.length" />
            </div>
            <div class="border-border overflow-hidden rounded-xl border border-dashed">
                <TierListsRow :items="tray" :focus-id="focusId">
                    <template #empty>
                        <p class="text-dim m-auto px-3 py-4 text-center text-xs">
                            {{
                                list?.items.length
                                    ? 'Everything is placed.'
                                    : 'Add items, then drag them into the tiers.'
                            }}
                        </p>
                    </template>
                </TierListsRow>
            </div>
            <p class="text-dim mt-2 hidden text-[11px] md:block">
                Drag to place, click to watch. Select several with their checkbox, or Ctrl and Shift
                with a click. Keys: 1-9 or the letter of a tier, 0 to take back, Shift and arrows to
                move one, Space to select, Enter to watch, Delete to remove.
            </p>
            <p class="text-dim mt-2 text-[11px] md:hidden">
                Tap to watch. Hold to select, then drag or choose a tier.
            </p>
        </section>

        <p class="sr-only" aria-live="polite">{{ announcement }}</p>
        <Teleport to="body">
            <div
                v-if="drag.item.value"
                class="border-lava/50 bg-panel pointer-events-none fixed z-[70] max-w-56 truncate
                    rounded-lg border px-2.5 py-1.5 text-xs text-white shadow-2xl"
                :style="{
                    left: `${drag.pointer.value.x + 12}px`,
                    top: `${drag.pointer.value.y + 12}px`,
                }"
            >
                {{ drag.item.value.label }}
            </div>
        </Teleport>
    </div>
</template>
