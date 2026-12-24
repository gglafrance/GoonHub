<script setup lang="ts">
import type { StudioListItem } from '~/types/studio';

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
const { fetchStudios } = useApiStudios();
const { bulkUpdateStudio } = useApiExplorer();

const selectedStudio = ref<string>('');
const customInput = ref('');
const loading = ref(false);

const resolvedCount = computed(() => props.selectionCount ?? explorerStore.selectionCount);

const displayStudio = computed(() => selectedStudio.value || customInput.value);

const {
    items: studios,
    searchQuery,
    searchInputRef,
    loadingItems: loadingStudios,
    showSkeleton,
    error,
} = useDialogSearchList<StudioListItem>(
    () => props.visible,
    (query) => fetchStudios(1, 50, query, 'name_asc'),
    'Failed to load studios',
    () => {
        selectedStudio.value = '';
        customInput.value = '';
    },
);

function selectStudio(name: string) {
    if (selectedStudio.value === name) {
        selectedStudio.value = '';
    } else {
        selectedStudio.value = name;
        customInput.value = '';
    }
}

function onCustomInput() {
    selectedStudio.value = '';
}

const handleSubmit = async () => {
    loading.value = true;
    error.value = null;

    try {
        await bulkUpdateStudio({
            scene_ids: props.sceneIds ?? explorerStore.getSelectedSceneIDs(),
            studio: displayStudio.value,
        });
        emit('complete');
        emit('close');
    } catch (err) {
        error.value = err instanceof Error ? err.message : 'Failed to update studio';
    } finally {
        loading.value = false;
    }
};
</script>

<template>
    <SelectionDialog
        :visible="visible"
        icon="heroicons:building-office"
        title="Edit Studio"
        :subtitle="`${resolvedCount} scenes selected`"
        tall
        :busy="loading"
        @close="emit('close')"
        @apply="handleSubmit"
    >
        <!-- Custom input -->
        <div class="border-border shrink-0 border-b px-4 py-3">
            <label class="text-dim mb-1.5 block text-[11px] font-medium tracking-wider uppercase">
                Studio Name
            </label>
            <input
                v-model="customInput"
                type="text"
                placeholder="Type a custom studio name..."
                class="border-border bg-surface focus:border-lava/40 focus:ring-lava/10 w-full
                    rounded-lg border px-3 py-2 text-xs text-white placeholder-white/30
                    transition-all focus:ring-1 focus:outline-none"
                @input="onCustomInput"
            />
            <p class="text-dim mt-1.5 text-[10px]">
                {{
                    displayStudio
                        ? `Will set studio to "${displayStudio}"`
                        : 'Leave empty to clear studio from selected scenes'
                }}
            </p>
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
                    placeholder="Search existing studios..."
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

        <!-- Studio list -->
        <div class="min-h-0 flex-1 overflow-y-auto px-2 pb-2">
            <!-- Loading skeleton -->
            <div v-if="showSkeleton" class="space-y-0.5 px-2 py-1">
                <div v-for="i in 6" :key="i" class="flex items-center gap-2.5 rounded-lg px-2 py-2">
                    <div class="bg-surface h-8 w-8 shrink-0 animate-pulse rounded-lg" />
                    <div class="flex-1 space-y-1.5">
                        <div
                            class="bg-surface h-3 animate-pulse rounded"
                            :style="{ width: `${40 + Math.random() * 40}%` }"
                        />
                        <div class="bg-surface h-2 w-14 animate-pulse rounded" />
                    </div>
                </div>
            </div>

            <!-- Empty state -->
            <div
                v-else-if="studios.length === 0 && !loadingStudios"
                class="flex flex-col items-center justify-center py-10"
            >
                <div
                    class="bg-surface mb-3 flex h-10 w-10 items-center justify-center rounded-full"
                >
                    <Icon name="heroicons:building-office" size="18" class="text-dim" />
                </div>
                <p class="text-dim text-xs">
                    {{ searchQuery ? 'No matching studios' : 'No studios available' }}
                </p>
            </div>

            <!-- Studio rows -->
            <div
                v-else
                class="transition-opacity duration-150"
                :class="loadingStudios ? 'pointer-events-none opacity-40' : ''"
            >
                <button
                    v-for="s in studios"
                    :key="s.id"
                    class="group relative flex w-full items-center gap-2.5 rounded-lg px-2 py-2
                        text-left transition-all"
                    :class="selectedStudio === s.name ? 'bg-lava/4' : 'hover:bg-white/3'"
                    @click="selectStudio(s.name)"
                >
                    <!-- Selection indicator bar -->
                    <div
                        class="absolute top-2 bottom-2 left-0 w-0.5 rounded-full transition-all"
                        :class="
                            selectedStudio === s.name
                                ? 'bg-lava opacity-100'
                                : 'bg-transparent opacity-0'
                        "
                    />

                    <!-- Logo -->
                    <div
                        class="bg-surface flex h-8 w-8 shrink-0 items-center justify-center
                            overflow-hidden rounded-lg ring-1 transition-all"
                        :class="selectedStudio === s.name ? 'ring-lava/40 ring-2' : 'ring-white/6'"
                    >
                        <img
                            v-if="s.logo"
                            :src="s.logo"
                            :alt="s.name"
                            class="h-full w-full object-contain p-0.5"
                        />
                        <Icon v-else name="heroicons:building-office" size="14" class="text-dim" />
                    </div>

                    <!-- Info -->
                    <div class="min-w-0 flex-1">
                        <p
                            class="truncate text-xs font-medium transition-colors"
                            :class="
                                selectedStudio === s.name
                                    ? 'text-white'
                                    : 'text-white/80 group-hover:text-white'
                            "
                        >
                            {{ s.name }}
                        </p>
                        <p class="text-dim text-[10px]">
                            {{ s.scene_count || 0 }}
                            {{ (s.scene_count || 0) === 1 ? 'scene' : 'scenes' }}
                        </p>
                    </div>

                    <!-- Selection check -->
                    <div
                        class="flex h-5 w-5 shrink-0 items-center justify-center rounded-full
                            transition-all"
                        :class="selectedStudio === s.name ? 'bg-lava/15' : 'bg-transparent'"
                    >
                        <Icon
                            v-if="selectedStudio === s.name"
                            name="heroicons:check"
                            size="12"
                            class="text-lava"
                        />
                    </div>
                </button>
            </div>
        </div>

        <template #status>
            <template v-if="displayStudio">
                <span class="text-lava font-medium">{{ displayStudio }}</span>
            </template>
            <template v-else>No studio set</template>
        </template>
    </SelectionDialog>
</template>
