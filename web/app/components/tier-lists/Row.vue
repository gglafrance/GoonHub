<script setup lang="ts">
import type { Tier, TierListItem } from '~/types/tierLists';

// A tier (or the tray, without tier): its label with what plays it, and its items, a drop area
// while editing.
const props = defineProps<{ tier?: Tier; items: TierListItem[]; focusId: number }>();
const editor = useTierListEditorContext();
const { drag, selected, selecting, canEdit } = editor;
const viewer = useTierViewerContext();
const prefs = useTierListPrefs();
const sources = computed(() => tierItemSources(props.items));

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
            class="flex w-12 shrink-0 flex-col items-center justify-center gap-1 p-1 text-center
                text-sm font-bold break-words sm:w-24 sm:p-1.5 sm:text-xl"
            :style="{ backgroundColor: tier.color, color: tierTextColor(tier.color) }"
        >
            <span
                class="max-w-full wrap-anywhere"
                :class="{ 'text-xs sm:text-sm': tier.name.length > 3 }"
            >
                {{ tier.name }}
            </span>
            <template v-if="items.length">
                <span class="text-[10px] font-medium tabular-nums opacity-70">
                    {{ items.length }}
                </span>
                <span class="flex flex-col items-center gap-1 sm:flex-row">
                    <button
                        type="button"
                        class="flex h-7 w-7 items-center justify-center rounded-full bg-black/15
                            transition-colors hover:bg-black/30"
                        :title="`Play ${tier.name}, one after the other`"
                        :aria-label="`Play the tier ${tier.name}`"
                        @click="viewer.play({ kind: 'tier', tier: tier.key })"
                    >
                        <Icon name="heroicons:play-solid" size="13" />
                    </button>
                    <MosaicOpenButton
                        :sources="sources"
                        label=""
                        button-class="hidden h-7 w-7 items-center justify-center rounded-full
                            bg-black/15 transition-colors hover:bg-black/30 sm:flex"
                    />
                </span>
            </template>
        </div>
        <div
            :data-drop-zone="canEdit ? zone : undefined"
            role="list"
            :aria-label="tier ? tier.name : 'Not placed'"
            class="flex min-w-0 flex-1 flex-wrap content-start items-start gap-1.5 p-1.5
                transition-colors"
            :class="over !== null ? 'bg-lava/10' : ''"
        >
            <TierListsItem
                v-for="(item, i) in items"
                :key="item.id"
                :item="item"
                :size="prefs.size"
                :editable="canEdit"
                :selecting="selecting"
                :selected="selected.has(item.id)"
                :dragged="draggedIds.has(item.id)"
                :dragging="drag.item.value !== null"
                :drop-before="over === i"
                :focusable="item.id === focusId"
                @open="viewer.open(item.id)"
                @toggle="editor.toggle(item.id, $event)"
                @grab="grab($event, item)"
            />
            <slot v-if="!items.length" name="empty" />
        </div>
    </div>
</template>
