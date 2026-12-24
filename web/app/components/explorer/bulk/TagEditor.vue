<script setup lang="ts">
import type { Tag } from '~/types/tag';

const props = defineProps<{
    visible: boolean;
    sceneIds?: number[];
    selectionCount?: number;
}>();

const emit = defineEmits<{
    close: [];
    complete: [];
}>();

const explorerStore = useExplorerStore();
const { fetchTags } = useApiTags();
const { bulkUpdateTags } = useApiExplorer();

const allTags = ref<Tag[]>([]);
const selectedTagIDs = ref<Set<number>>(new Set());
const mode = ref<'add' | 'remove' | 'replace'>('add');
const loading = ref(false);
const loadingTags = ref(false);
const error = ref<string | null>(null);
const searchQuery = ref('');
const searchInputRef = ref<HTMLInputElement | null>(null);

const modeOptions = [
    { key: 'add' as const, label: 'Add', icon: 'heroicons:plus', desc: 'Add to existing tags' },
    {
        key: 'remove' as const,
        label: 'Remove',
        icon: 'heroicons:minus',
        desc: 'Remove from videos',
    },
    {
        key: 'replace' as const,
        label: 'Replace',
        icon: 'heroicons:arrows-right-left',
        desc: 'Replace all tags',
    },
] as const;

const resolvedCount = computed(() => props.selectionCount ?? explorerStore.selectionCount);

const filteredTags = computed(() => {
    // the tags starting with the typed text first
    return rankByMatch(allTags.value, searchQuery.value, (t) => t.name);
});

watch(
    () => props.visible,
    async (open) => {
        if (open) {
            loadingTags.value = true;
            error.value = null;
            try {
                const res = await fetchTags();
                allTags.value = res.data || [];
            } catch (err) {
                error.value = err instanceof Error ? err.message : 'Failed to load tags';
            } finally {
                loadingTags.value = false;
            }
            nextTick(() => searchInputRef.value?.focus());
        } else {
            searchQuery.value = '';
            selectedTagIDs.value = new Set();
            mode.value = 'add';
            error.value = null;
        }
    },
    { immediate: true },
);

const toggleTag = (tagId: number) => {
    if (selectedTagIDs.value.has(tagId)) {
        selectedTagIDs.value.delete(tagId);
    } else {
        selectedTagIDs.value.add(tagId);
    }
    selectedTagIDs.value = new Set(selectedTagIDs.value);
};

const handleSubmit = async () => {
    if (selectedTagIDs.value.size === 0 && mode.value !== 'replace') {
        error.value = 'Select at least one tag';
        return;
    }

    loading.value = true;
    error.value = null;

    try {
        await bulkUpdateTags({
            scene_ids: props.sceneIds ?? explorerStore.getSelectedSceneIDs(),
            tag_ids: Array.from(selectedTagIDs.value),
            mode: mode.value,
        });
        emit('complete');
        emit('close');
    } catch (err) {
        error.value = err instanceof Error ? err.message : 'Failed to update tags';
    } finally {
        loading.value = false;
    }
};
</script>

<template>
    <SelectionDialog
        :visible="visible"
        icon="heroicons:tag"
        title="Edit Tags"
        :subtitle="`${resolvedCount} scenes selected`"
        :busy="loading"
        @close="emit('close')"
        @apply="handleSubmit"
    >
        <!-- Mode selector -->
        <div class="border-border shrink-0 border-b px-4 py-2.5">
            <SelectionModeSelector v-model="mode" :options="modeOptions" />
        </div>

        <!-- Search bar -->
        <div class="shrink-0 px-4 pt-3 pb-2">
            <div class="relative">
                <Icon
                    name="heroicons:magnifying-glass"
                    size="14"
                    class="text-dim pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2"
                />
                <input
                    ref="searchInputRef"
                    v-model="searchQuery"
                    type="text"
                    placeholder="Search tags..."
                    class="border-border bg-surface focus:border-lava/40 focus:ring-lava/10 w-full
                        rounded-lg border py-2 pr-3 pl-8 text-xs text-white placeholder-white/30
                        transition-all focus:ring-1 focus:outline-none"
                />
            </div>
        </div>

        <!-- Error -->
        <div v-if="error" class="shrink-0 px-4 pb-2">
            <SelectionErrorNote :message="error" />
        </div>

        <!-- Tag list -->
        <div class="min-h-0 flex-1 overflow-y-auto px-4 pb-2">
            <!-- Loading skeleton -->
            <div v-if="loadingTags" class="flex flex-wrap gap-1.5 py-2">
                <div
                    v-for="i in 12"
                    :key="i"
                    class="bg-surface h-7 animate-pulse rounded-full"
                    :style="{ width: `${50 + Math.random() * 50}px` }"
                />
            </div>

            <!-- Empty state -->
            <div
                v-else-if="filteredTags.length === 0"
                class="flex flex-col items-center justify-center py-10"
            >
                <div
                    class="bg-surface mb-3 flex h-10 w-10 items-center justify-center rounded-full"
                >
                    <Icon name="heroicons:tag" size="18" class="text-dim" />
                </div>
                <p class="text-dim text-xs">
                    {{ searchQuery ? 'No matching tags' : 'No tags available' }}
                </p>
            </div>

            <!-- Tag pills -->
            <div v-else class="flex max-h-64 flex-wrap gap-1.5 overflow-y-auto py-1">
                <button
                    v-for="tag in filteredTags"
                    :key="tag.id"
                    class="group flex items-center gap-1.5 rounded-full border px-2.5 py-1
                        text-[11px] font-medium transition-all"
                    :class="selectedTagIDs.has(tag.id) ? 'ring-2' : 'opacity-60 hover:opacity-100'"
                    :style="{
                        borderColor: tag.color + '60',
                        backgroundColor: selectedTagIDs.has(tag.id)
                            ? tag.color + '20'
                            : tag.color + '08',
                        color: 'white',
                        '--tw-ring-color': tag.color,
                    }"
                    @click="toggleTag(tag.id)"
                >
                    <span
                        class="inline-block h-2 w-2 shrink-0 rounded-full transition-transform"
                        :class="selectedTagIDs.has(tag.id) ? 'scale-110' : 'scale-100'"
                        :style="{ backgroundColor: tag.color }"
                    />
                    {{ tag.name }}
                    <span v-if="tag.scene_count" class="text-[9px] opacity-40">
                        {{ tag.scene_count }}
                    </span>
                    <Icon v-if="selectedTagIDs.has(tag.id)" name="heroicons:check" size="10" />
                </button>
            </div>
        </div>

        <template #status>
            <template v-if="selectedTagIDs.size > 0">
                <span class="text-lava font-medium">
                    {{ selectedTagIDs.size }}
                </span>
                selected
            </template>
            <template v-else>No tags selected</template>
        </template>
    </SelectionDialog>
</template>
