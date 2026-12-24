<script setup lang="ts">
import type { PornDBPerformerDetails, PornDBSiteDetails } from '~/types/porndb';

/**
 * Search of an actor or a studio on ThePornDB, then choice of the fields to take from it.
 * Shown in the fetch dialogs and in the actor form: the header slot is theirs.
 */
const props = defineProps<{
    kind: 'actor' | 'studio';
    /** Searched when the picker opens */
    name: string;
    /** The entity or form the details are compared with */
    current: object;
    applyLabel: string;
}>();

const emit = defineEmits<{
    apply: [data: Record<string, unknown>];
    cancel: [];
}>();

type SearchResult = {
    id: string;
    name: string;
    image?: string;
    logo?: string;
    bio?: string;
    short_name?: string;
};

const { formatDate } = useDateFormatter();
const api = useApiPornDB();

const isActor = props.kind === 'actor';
const fields = isActor ? ACTOR_METADATA_FIELDS : STUDIO_METADATA_FIELDS;
const icon = isActor ? 'heroicons:user' : 'heroicons:building-office-2';

const {
    searchQuery,
    isSearching,
    searchResults,
    searchError,
    selectedItem,
    isFetchingDetails,
    itemDetails,
    detailsError,
    prefetchingId,
    search,
    fetchDetails,
    handleHover,
    handleHoverLeave,
    goBack,
    cleanup,
} = useFetchMetadata<SearchResult, PornDBPerformerDetails | PornDBSiteDetails>({
    searchFn: isActor ? api.searchPornDBPerformers : api.searchPornDBSites,
    fetchDetailsFn: isActor ? api.getPornDBPerformerWithFallback : api.getPornDBSite,
    getItemId: (item) => item.id,
});

const resultImage = (item: SearchResult) => (isActor ? item.image : item.logo);
const resultSubtitle = (item: SearchResult) => (isActor ? item.bio : item.short_name);

const selectedFields = ref<Record<string, boolean>>({});
const selectedFieldCount = computed(
    () => Object.values(selectedFields.value).filter(Boolean).length,
);

const values = (source: object | null) => (source ?? {}) as Record<string, unknown>;

const rows = computed(() =>
    fields.map(({ key, target, label, format }) => {
        const current = values(props.current)[target];
        const next = values(itemDetails.value)[key];
        return {
            key,
            label,
            changed: metadataValueChanged(next, current),
            current: formatMetadataValue(current, format, formatDate),
            next: formatMetadataValue(next, format, formatDate),
        };
    }),
);

// Pictures compared above the fields
const pictures = computed(() => {
    const current = values(props.current);
    const next = values(itemDetails.value);
    const [target, key] = isActor ? ['image_url', 'image'] : ['logo', 'logo'];
    return [
        { label: 'Current', src: current[target!] as string, alt: current.name as string },
        { label: 'ThePornDB', src: next[key!] as string, alt: next.name as string },
    ];
});

const openResult = (item: SearchResult) => {
    selectedFields.value = {};
    fetchDetails(item);
};

const back = () => {
    selectedFields.value = {};
    goBack();
};

const selectAllChanged = () => {
    for (const row of rows.value) if (row.changed) selectedFields.value[row.key] = true;
};

const deselectAll = () => {
    for (const row of rows.value) selectedFields.value[row.key] = false;
};

const apply = () => {
    if (!itemDetails.value) return;
    const data = metadataUpdate(fields, itemDetails.value, selectedFields.value);
    // A studio also keeps its ThePornDB id
    if (!isActor && itemDetails.value.id) data.porndb_id = itemDetails.value.id;
    emit('apply', data);
};

watch(itemDetails, (details) => {
    if (details) {
        selectedFields.value = initialMetadataSelection(fields, details, props.current);
    }
});

if (props.name) {
    searchQuery.value = props.name;
    search(props.name);
}

onUnmounted(cleanup);
</script>

<template>
    <slot name="header" :selected="!!selectedItem" :back="back" />

    <!-- Search Section -->
    <div v-if="!selectedItem">
        <div class="mb-4 flex gap-2">
            <input
                v-model="searchQuery"
                type="text"
                :placeholder="isActor ? 'Search performer name...' : 'Search studio/site name...'"
                class="border-border bg-void/80 placeholder-dim/50 focus:border-lava/40
                    focus:ring-lava/20 flex-1 rounded-lg border px-3 py-2 text-sm text-white
                    transition-all focus:ring-1 focus:outline-none"
                @keyup.enter="search(searchQuery)"
            />
            <button
                :disabled="isSearching || !searchQuery.trim()"
                class="bg-lava hover:bg-lava-glow flex items-center gap-1.5 rounded-lg px-4 py-2
                    text-xs font-semibold text-white transition-all disabled:cursor-not-allowed
                    disabled:opacity-40"
                @click="search(searchQuery)"
            >
                <Icon
                    v-if="isSearching"
                    name="heroicons:arrow-path"
                    size="14"
                    class="animate-spin"
                />
                <Icon v-else name="heroicons:magnifying-glass" size="14" />
                Search
            </button>
        </div>

        <div
            v-if="searchError"
            class="border-lava/20 bg-lava/5 text-lava mb-4 rounded-lg border px-3 py-2 text-xs"
        >
            {{ searchError }}
        </div>

        <div
            v-if="searchResults.length > 0"
            class="border-border max-h-96 space-y-1 overflow-y-auto rounded-lg border p-2"
        >
            <button
                v-for="item in searchResults"
                :key="item.id"
                class="border-border hover:border-lava/30 hover:bg-lava/5 flex w-full items-center
                    gap-3 rounded-lg border p-2 text-left transition-colors"
                :class="{
                    'pointer-events-none opacity-50': isFetchingDetails,
                }"
                @click="openResult(item)"
                @mouseenter="handleHover(item)"
                @mouseleave="handleHoverLeave"
            >
                <div
                    class="bg-surface border-border h-12 shrink-0 overflow-hidden rounded border"
                    :class="isActor ? 'w-9' : 'w-12'"
                >
                    <img
                        v-if="resultImage(item)"
                        loading="lazy"
                        :src="resultImage(item)"
                        :alt="item.name"
                        class="h-full w-full"
                        :class="isActor ? 'object-cover' : 'object-contain p-1'"
                    />
                    <div v-else class="text-dim flex h-full w-full items-center justify-center">
                        <Icon :name="icon" size="16" />
                    </div>
                </div>
                <div class="min-w-0 flex-1">
                    <div class="truncate text-sm font-medium text-white">
                        {{ item.name }}
                    </div>
                    <div v-if="resultSubtitle(item)" class="text-dim mt-0.5 truncate text-xs">
                        {{ resultSubtitle(item) }}
                    </div>
                </div>
                <!-- Prefetch indicator or chevron -->
                <Icon
                    v-if="prefetchingId === item.id"
                    name="heroicons:arrow-path"
                    size="14"
                    class="text-dim shrink-0 animate-spin"
                />
                <Icon v-else name="heroicons:chevron-right" size="16" class="text-dim shrink-0" />
            </button>
        </div>

        <div v-else-if="!isSearching && !searchError" class="text-dim py-8 text-center text-sm">
            Search ThePornDB to find {{ kind }} metadata
        </div>

        <div v-if="isSearching" class="flex items-center justify-center py-8">
            <LoadingSpinner label="Searching..." />
        </div>
    </div>

    <!-- Preview Section -->
    <div v-else>
        <div v-if="isFetchingDetails" class="flex items-center justify-center py-12">
            <LoadingSpinner
                :label="isActor ? 'Loading performer details...' : 'Loading site details...'"
            />
        </div>

        <div
            v-else-if="detailsError"
            class="border-lava/20 bg-lava/5 text-lava rounded-lg border px-3 py-2 text-xs"
        >
            {{ detailsError }}
        </div>

        <div v-else-if="itemDetails">
            <!-- Image Comparison -->
            <div class="mb-4 grid grid-cols-2 gap-4">
                <div v-for="picture in pictures" :key="picture.label">
                    <div class="text-dim mb-1.5 text-[11px] font-medium tracking-wider uppercase">
                        {{ picture.label }}
                    </div>
                    <div
                        class="bg-surface border-border mx-auto w-24 overflow-hidden rounded-lg
                            border"
                        :class="isActor ? 'h-32' : 'h-24'"
                    >
                        <img
                            v-if="picture.src"
                            :src="picture.src"
                            :alt="picture.alt"
                            class="h-full w-full"
                            :class="isActor ? 'object-cover' : 'object-contain p-2'"
                        />
                        <div v-else class="text-dim flex h-full w-full items-center justify-center">
                            <Icon :name="icon" size="32" />
                        </div>
                    </div>
                </div>
            </div>

            <!-- Selection Controls -->
            <div class="mb-3 flex items-center justify-between">
                <span class="text-dim text-xs">
                    {{ selectedFieldCount }} field{{ selectedFieldCount === 1 ? '' : 's' }}
                    selected
                </span>
                <div class="flex gap-2">
                    <button
                        class="text-lava hover:text-lava-glow text-xs transition-colors"
                        @click="selectAllChanged"
                    >
                        Select all with changes
                    </button>
                    <span class="text-dim">|</span>
                    <button
                        class="text-dim text-xs transition-colors hover:text-white"
                        @click="deselectAll"
                    >
                        Deselect all
                    </button>
                </div>
            </div>

            <!-- Fields Comparison -->
            <div class="border-border max-h-72 space-y-1 overflow-y-auto rounded-lg border p-2">
                <div
                    v-for="row in rows"
                    :key="row.key"
                    class="flex items-center gap-3 rounded px-2 py-1.5 text-sm
                        hover:bg-white/[0.02]"
                    :class="{ 'bg-lava/5': selectedFields[row.key] }"
                >
                    <input
                        v-model="selectedFields[row.key]"
                        type="checkbox"
                        class="accent-lava h-3.5 w-3.5 shrink-0 rounded"
                        :disabled="!row.changed"
                    />
                    <div class="w-28 shrink-0">
                        <span class="text-xs" :class="[row.changed ? 'text-white' : 'text-dim']">
                            {{ row.label }}
                        </span>
                    </div>
                    <div class="min-w-0 flex-1">
                        <span class="text-dim truncate text-xs">
                            {{ row.current }}
                        </span>
                    </div>
                    <Icon
                        name="heroicons:arrow-right"
                        size="12"
                        class="shrink-0"
                        :class="[row.changed ? 'text-lava' : 'text-dim/30']"
                    />
                    <div class="min-w-0 flex-1">
                        <span
                            class="truncate text-xs"
                            :class="[row.changed ? 'text-white' : 'text-dim']"
                        >
                            {{ row.next }}
                        </span>
                    </div>
                </div>
            </div>

            <!-- Actions -->
            <div class="mt-4 flex justify-end gap-2">
                <button
                    class="text-dim rounded-lg px-3 py-1.5 text-xs transition-colors
                        hover:text-white"
                    @click="emit('cancel')"
                >
                    Cancel
                </button>
                <button
                    :disabled="selectedFieldCount === 0"
                    class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs font-semibold
                        text-white transition-all disabled:cursor-not-allowed disabled:opacity-40"
                    @click="apply"
                >
                    {{ applyLabel }}
                </button>
            </div>
        </div>
    </div>
</template>
