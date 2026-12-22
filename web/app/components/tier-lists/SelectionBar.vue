<script setup lang="ts">
// The selected items and where to send them: the way to move items without dragging.
const editor = useTierListEditorContext();
const { selected, tiers, items } = editor;
const viewer = useTierViewerContext();

const ids = computed(() => [...selected.value]);
const single = computed(() =>
    ids.value.length === 1 ? items.value.find((i) => i.id === ids.value[0]) : undefined,
);
const pinned = computed(() =>
    items.value.some((i) => selected.value.has(i.id) && i.manual && i.tier !== ''),
);
const chosen = computed(() =>
    tierOrder(tiers.value, items.value, true).filter((i) => selected.value.has(i.id)),
);
const inOrder = () => chosen.value.map((i) => i.id);
const sources = computed(() => tierItemSources(chosen.value));

function send(tier: string) {
    editor.move(inOrder(), tier);
    editor.clearSelection();
}
const small = `text-dim hover:text-white flex h-8 shrink-0 items-center gap-1 rounded-md px-2 text-xs
    transition-colors`;
</script>

<template>
    <div
        v-if="ids.length"
        class="border-border bg-panel/95 fixed inset-x-3
            bottom-[calc(0.75rem+var(--app-bottom-clear))] z-40 mx-auto flex max-w-4xl flex-wrap
            items-center gap-1.5 rounded-xl border p-2 shadow-2xl backdrop-blur-md"
        role="toolbar"
        aria-label="Selected items"
    >
        <span class="px-1.5 text-xs font-medium text-white">{{ ids.length }} selected</span>
        <button
            v-for="t in tiers"
            :key="t.key"
            type="button"
            class="h-8 max-w-28 min-w-8 truncate rounded-md px-2 text-xs font-bold"
            :style="{ backgroundColor: t.color, color: tierTextColor(t.color) }"
            :title="`Move to ${t.name}`"
            @click="send(t.key)"
        >
            {{ t.name }}
        </button>
        <button type="button" :class="small" @click="send('')">Not placed</button>
        <span class="ml-auto flex items-center">
            <button type="button" :class="small" @click="viewer.playItems(inOrder())">
                <Icon name="heroicons:play-solid" size="13" /> Play
            </button>
            <MosaicAddMenu
                v-if="sources.length && sources.length <= MOSAIC_MAX_TILES"
                :sources="sources"
                variant="row"
            />
            <NuxtLink
                v-if="single"
                :to="rankedItemLink(single)"
                target="_blank"
                :class="small"
                title="Open in a new tab"
                aria-label="Open in a new tab"
            >
                <Icon name="heroicons:arrow-top-right-on-square" size="14" />
            </NuxtLink>
            <button
                v-if="pinned"
                type="button"
                :class="small"
                title="Let the next refresh place them again"
                @click="editor.unpin(inOrder())"
            >
                Unpin
            </button>
            <button
                type="button"
                :class="small"
                title="Remove from the list"
                aria-label="Remove from the list"
                @click="editor.remove(inOrder())"
            >
                <Icon name="heroicons:trash" size="14" />
            </button>
            <button
                type="button"
                :class="small"
                title="Clear the selection"
                aria-label="Clear the selection"
                @click="editor.clearSelection()"
            >
                <Icon name="heroicons:x-mark" size="14" />
            </button>
        </span>
    </div>
</template>
