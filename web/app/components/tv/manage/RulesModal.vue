<script setup lang="ts">
import type { SavedSearch, SavedSearchFilters } from '~/types/saved_search';

// The search interface as the rules of a TV channel, on its own search store. A channel is the
// same for everyone: the criteria about one's own activity are not offered, and dropped from a
// saved search used as a start.
const props = defineProps<{ filters: SavedSearchFilters }>();
const emit = defineEmits<{ save: [filters: SavedSearchFilters]; close: [] }>();

const store = useTvRulesSearchStore();
provideSearchStore(store);
const { fetchSavedSearches } = useApiSavedSearches();

const root = ref<HTMLElement | null>(null);
const saved = ref<SavedSearch[]>([]);
const dropped = ref(false);

const startFrom = (uuid: string | number) => {
    const search = saved.value.find((s) => s.uuid === uuid);
    if (!search) return;
    const neutral = neutralFilters(search.filters);
    dropped.value = neutral.dropped;
    store.resetFilters();
    store.loadFilters(neutral.filters);
};
const save = () => emit('save', neutralFilters(store.getCurrentFilters()).filters);

onMounted(async () => {
    store.resetFilters();
    store.loadFilters(props.filters);
    if (store.filterOptions.tags.length === 0) void store.loadFilterOptions();
    if (store.sourceSites.length === 0) void store.loadSourceSites();
    lockScroll(true);
    root.value?.focus();
    try {
        saved.value = (await fetchSavedSearches()).data ?? [];
    } catch {
        // only a shortcut
    }
});
onBeforeUnmount(() => lockScroll(false));

const lockScroll = (on: boolean) => {
    document.body.style.overflow = on ? 'hidden' : '';
};
</script>

<template>
    <Teleport to="body">
        <div
            class="fixed inset-0 z-50 flex bg-black/70 backdrop-blur-sm sm:p-4 lg:p-8"
            @click.self="emit('close')"
        >
            <div
                ref="root"
                tabindex="-1"
                role="dialog"
                aria-modal="true"
                aria-label="Videos of the channel"
                class="border-border bg-void mx-auto flex h-full w-full max-w-3xl flex-col
                    overflow-hidden shadow-2xl outline-none sm:rounded-xl sm:border"
                @keydown.esc.stop="emit('close')"
            >
                <div class="border-border flex items-center gap-3 border-b px-4 py-2.5 sm:px-5">
                    <h2 class="truncate text-sm font-semibold text-white">Videos of the channel</h2>
                    <button
                        type="button"
                        class="text-dim ml-auto flex h-8 w-8 items-center justify-center rounded-lg
                            hover:bg-white/5 hover:text-white"
                        title="Close (Esc)"
                        aria-label="Close"
                        @click="emit('close')"
                    >
                        <Icon name="heroicons:x-mark" size="18" />
                    </button>
                </div>
                <div class="min-h-0 flex-1 space-y-3 overflow-y-auto p-4 sm:p-5">
                    <p class="text-dim text-xs">
                        Every video that matches can air, for everyone who may see it. Without any
                        criterion, the whole library does.
                    </p>
                    <label v-if="saved.length" class="text-dim flex items-center gap-2 text-xs">
                        Start from a saved search
                        <UiSelectMenu
                            class="w-56"
                            model-value=""
                            :options="[
                                { value: '', label: 'Choose one' },
                                ...saved.map((s) => ({ value: s.uuid, label: s.name })),
                            ]"
                            @update:model-value="startFrom"
                        />
                    </label>
                    <p v-if="dropped" class="text-muted text-[11px]">
                        The criteria about your own activity, or the size of the files, were left
                        out: a channel is the same for everyone.
                    </p>
                    <SearchBar no-sort />
                    <SearchActiveFilters />
                    <SearchFilters neutral />
                </div>
                <div class="border-border flex justify-end gap-2 border-t px-4 py-3 sm:px-5">
                    <button
                        type="button"
                        class="text-dim mr-auto text-xs hover:text-white"
                        @click="store.resetFilters()"
                    >
                        Clear
                    </button>
                    <button
                        type="button"
                        class="text-dim px-3 text-xs hover:text-white"
                        @click="emit('close')"
                    >
                        Cancel
                    </button>
                    <button
                        type="button"
                        class="bg-lava hover:bg-lava-glow text-on-lava rounded-lg px-4 py-1.5
                            text-xs font-semibold"
                        @click="save"
                    >
                        Use these videos
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
</template>
