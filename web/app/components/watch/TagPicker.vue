<script setup lang="ts">
import type { TagSort } from '~/types/settings';
import type { Tag } from '~/types/tag';

const props = defineProps<{
    visible: boolean;
    tags: Tag[];
    anchorEl: HTMLElement | null;
}>();

const emit = defineEmits<{
    select: [id: number];
    close: [];
}>();

const settingsStore = useSettingsStore();

const searchQuery = ref('');
const sortMode = ref<TagSort>(settingsStore.defaultTagSort);

const sortLabels: Record<TagSort, string> = {
    az: 'A-Z',
    za: 'Z-A',
    most: 'Most used',
    least: 'Least used',
};

function cycleSortMode() {
    sortMode.value = nextCountSort(sortMode.value);
}

const filteredTags = computed(() => {
    const tags = sortByNameOrCount(props.tags, sortMode.value);
    // typed text: the tags starting with it first ("Sho" -> "Shower" before "Cumshot")
    return rankByMatch(tags, searchQuery.value, (t) => t.name);
});

const searchInputRef = ref<HTMLInputElement | null>(null);
const listRef = ref<HTMLElement | null>(null);

// The tag Enter adds: the first match, moved with the arrow keys
const highlighted = ref(0);
watch(searchQuery, () => {
    highlighted.value = 0;
});
watch(filteredTags, (tags) => {
    if (highlighted.value > tags.length - 1) highlighted.value = Math.max(0, tags.length - 1);
});

function scrollToHighlighted() {
    nextTick(() => {
        listRef.value
            ?.querySelector(`[data-index="${highlighted.value}"]`)
            ?.scrollIntoView({ block: 'nearest' });
    });
}

// A tag picked (click or Enter): the search is cleared and keeps the focus,
// the picker stays open for the next tag
function selectTag(id: number) {
    emit('select', id);
    searchQuery.value = '';
    highlighted.value = 0;
    nextTick(() => searchInputRef.value?.focus());
}

// Keyboard: arrows move through the matches, Enter adds the highlighted one,
// Escape closes
function onSearchKeydown(event: KeyboardEvent) {
    const count = filteredTags.value.length;
    if (event.key === 'ArrowDown') {
        event.preventDefault();
        if (count) highlighted.value = Math.min(highlighted.value + 1, count - 1);
        scrollToHighlighted();
    } else if (event.key === 'ArrowUp') {
        event.preventDefault();
        highlighted.value = Math.max(highlighted.value - 1, 0);
        scrollToHighlighted();
    } else if (event.key === 'Enter') {
        event.preventDefault();
        const tag = filteredTags.value[highlighted.value];
        if (tag) selectTag(tag.id);
    } else if (event.key === 'Escape') {
        event.preventDefault();
        emit('close');
    }
}

const { dropdownRef, dropdownStyle } = useAnchoredDropdown({
    visible: () => props.visible,
    anchor: () => props.anchorEl,
    close: () => emit('close'),
    // ready to type: the search field gets the focus as the picker opens
    onOpen: () => {
        nextTick(() => searchInputRef.value?.focus());
    },
    onClosed: () => {
        searchQuery.value = '';
        highlighted.value = 0;
    },
});
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            ref="dropdownRef"
            class="border-border bg-panel fixed z-[9999] min-w-48 rounded-lg border shadow-xl"
            :style="dropdownStyle"
        >
            <!-- Search + Sort header -->
            <div class="border-border/50 flex items-center gap-1 border-b px-2 py-1.5">
                <input
                    ref="searchInputRef"
                    v-model="searchQuery"
                    type="text"
                    placeholder="Search tags..."
                    class="min-w-0 flex-1 bg-transparent text-[11px] text-white/80
                        placeholder-white/30 outline-none"
                    @click.stop
                    @keydown="onSearchKeydown"
                />
                <button
                    class="text-dim shrink-0 rounded px-1.5 py-0.5 text-[9px] transition-colors
                        hover:bg-white/5 hover:text-white/80"
                    :title="`Sort: ${sortLabels[sortMode]}`"
                    @click.stop="cycleSortMode()"
                >
                    {{ sortLabels[sortMode] }}
                </button>
            </div>

            <div v-if="filteredTags.length === 0" class="px-3 py-2">
                <p class="text-dim text-[11px]">
                    {{ searchQuery ? 'No matching tags' : 'No more tags available' }}
                </p>
            </div>
            <div v-else ref="listRef" class="max-h-48 overflow-y-auto py-1">
                <button
                    v-for="(tag, index) in filteredTags"
                    :key="tag.id"
                    :data-index="index"
                    class="flex w-full items-center gap-2 px-3 py-1.5 text-left text-[11px]
                        transition-colors"
                    :class="
                        index === highlighted
                            ? 'bg-white/10 text-white'
                            : 'text-white/70 hover:bg-white/5 hover:text-white'
                    "
                    @mouseenter="highlighted = index"
                    @click="selectTag(tag.id)"
                >
                    <span
                        class="inline-block h-2 w-2 shrink-0 rounded-full"
                        :style="{ backgroundColor: tag.color }"
                    />
                    <span class="flex-1 truncate">{{ tag.name }}</span>
                    <span class="text-[10px] text-white/30">({{ tag.scene_count }})</span>
                </button>
            </div>
        </div>
    </Teleport>
</template>
