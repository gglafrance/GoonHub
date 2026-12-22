<script setup lang="ts">
import type { Tier, TierListItem } from '~/types/tierLists';

// A tier (or the tray, without tier): its label and its items, a drop area while editing.
const props = defineProps<{ tier?: Tier; items: TierListItem[]; focusId: number }>();
const editor = useTierListEditorContext();
const { drag, selected, canEdit } = editor;

const key = computed(() => props.tier?.key ?? '');
const zone = computed(() => `tier:${key.value}`);
const over = computed(() => (drag.over.value?.zone === zone.value ? drag.over.value.index : null));
const draggedIds = computed(() => {
    const id = Number(drag.item.value?.id ?? 0);
    return new Set(id ? editor.movedWith(id) : []);
});

let stop: (() => void) | null = null;
watch(
    zone,
    (name) => {
        stop?.();
        stop = drag.register({
            key: name,
            axis: 'horizontal',
            accepts: (item) => item.kind === 'tier_item',
            drop: (item, index) =>
                editor.move(
                    editor.movedWith(Number(item.id)),
                    key.value,
                    props.items[index]?.id ?? 0,
                ),
        });
    },
    { immediate: true },
);
onBeforeUnmount(() => stop?.());

const grab = (e: PointerEvent, item: TierListItem) => {
    const n = editor.movedWith(item.id).length;
    drag.start(e, {
        kind: 'tier_item',
        id: String(item.id),
        label: n > 1 ? `${n} items` : item.name || 'Untitled',
    });
};
</script>

<template>
    <div class="border-border flex min-h-20 border-b last:border-b-0">
        <div
            v-if="tier"
            class="flex w-16 shrink-0 items-center justify-center p-1.5 text-center text-sm
                font-bold break-words sm:w-24 sm:text-base"
            :style="{ backgroundColor: tier.color, color: tierTextColor(tier.color) }"
        >
            <span class="min-w-0 wrap-anywhere">{{ tier.name }}</span>
        </div>
        <div
            :data-drop-zone="canEdit ? zone : undefined"
            :role="canEdit ? 'listbox' : undefined"
            :aria-multiselectable="canEdit ? true : undefined"
            :aria-label="tier ? tier.name : 'Not placed'"
            class="flex min-w-0 flex-1 flex-wrap content-start gap-1.5 p-1.5 transition-colors"
            :class="over !== null ? 'bg-lava/10' : ''"
        >
            <TierListsItem
                v-for="(item, i) in items"
                :key="item.id"
                :item="item"
                :editable="canEdit"
                :selected="selected.has(item.id)"
                :dragged="draggedIds.has(item.id)"
                :drop-before="over === i"
                :focusable="item.id === focusId"
                @toggle="editor.toggle(item.id)"
                @grab="grab($event, item)"
            />
            <slot v-if="!items.length" name="empty" />
        </div>
    </div>
</template>
