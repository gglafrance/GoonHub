<script setup lang="ts">
import type { PlaylistDetail, PlaylistVisibility, SmartPlaylistPreview } from '~/types/playlist';
import type { SavedSearchFilters } from '~/types/saved_search';

// Rule builder of a smart playlist (docs/SMART_PLAYLISTS.md): the search page interface (search
// bar with the sorts, filters, active filter chips) on its own search store, a limit, and a live
// preview resolved by the server for you. New playlist (no `playlist`): name, description and
// visibility too; existing one: its rules only.
const props = defineProps<{
    playlist?: PlaylistDetail | null;
    initial?: SavedSearchFilters | null;
}>();

const store = useSmartPlaylistSearchStore();
provideSearchStore(store);
const api = useApiPlaylists();
const router = useRouter();

const isNew = computed(() => !props.playlist);
const name = ref('');
const description = ref('');
const visibility = ref<PlaylistVisibility>('private');
const preview = ref<SmartPlaylistPreview | null>(null);
// Cap of the server (an administrator setting): the preview has the current one
const maxItems = computed(
    () => preview.value?.max_items ?? props.playlist?.smart?.max_items ?? 1000,
);
const limitInput = ref<string | number>('');
const showFilters = ref(false);
const saving = ref(false);
const error = ref('');

// Preview: debounced, the last answer wins
const previewLoading = ref(false);
const previewError = ref('');
let timer: ReturnType<typeof setTimeout> | null = null;
let controller: AbortController | null = null;

const rules = () => ({
    filters: store.getCurrentFilters(),
    limit: smartLimitValue(limitInput.value, maxItems.value),
});
const personal = computed(() => smartRulesArePersonal(store.getCurrentFilters()));

const runPreview = async () => {
    controller?.abort();
    controller = new AbortController();
    const signal = controller.signal;
    previewLoading.value = true;
    previewError.value = '';
    try {
        preview.value = await api.previewSmart(rules(), store.seed, 12, signal);
    } catch (e: unknown) {
        if (signal.aborted) return;
        previewError.value = e instanceof Error ? e.message : 'Failed to preview the rules';
    } finally {
        if (!signal.aborted) previewLoading.value = false;
    }
};
const schedulePreview = () => {
    if (timer) clearTimeout(timer);
    timer = setTimeout(runPreview, 350);
};
watch(() => JSON.stringify(rules()), schedulePreview);

onMounted(() => {
    store.resetFilters();
    const filters = props.playlist?.smart?.filters ?? props.initial;
    if (filters) store.loadFilters(filters);
    if (props.playlist?.smart?.limit) limitInput.value = String(props.playlist.smart.limit);
    if (store.filterOptions.tags.length === 0) store.loadFilterOptions();
    if (store.sourceSites.length === 0) store.loadSourceSites();
    runPreview();
});
onBeforeUnmount(() => {
    if (timer) clearTimeout(timer);
    controller?.abort();
});

const save = async () => {
    if (isNew.value && !name.value.trim()) {
        error.value = 'Please enter a name';
        return;
    }
    saving.value = true;
    error.value = '';
    try {
        if (props.playlist) {
            await api.updateSmartRules(props.playlist.uuid, rules());
            router.push(`/playlists/${props.playlist.uuid}`);
        } else {
            const created = await api.createPlaylist({
                name: name.value.trim(),
                description: description.value.trim() || undefined,
                visibility: visibility.value,
                kind: 'smart',
                smart: rules(),
            });
            router.replace(`/playlists/${created.uuid}`);
        }
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to save the smart playlist';
    } finally {
        saving.value = false;
    }
};
</script>

<template>
    <div class="space-y-4">
        <ErrorAlert v-if="error" :message="error" />

        <PlaylistSmartSettings
            v-model:name="name"
            v-model:description="description"
            v-model:visibility="visibility"
            v-model:limit="limitInput"
            :is-new="isNew"
            :max-items="maxItems"
        />

        <div class="flex items-center gap-2">
            <div class="min-w-0 flex-1">
                <SearchBar sort-on-mobile @submit="runPreview" />
            </div>
            <button
                class="border-border bg-surface hover:border-lava/40 hover:bg-lava/10 flex h-10
                    shrink-0 items-center gap-1.5 rounded-lg border px-3 text-xs font-medium
                    text-white transition-all lg:hidden"
                :class="showFilters ? 'border-lava/40 bg-lava/10' : ''"
                @click="showFilters = !showFilters"
            >
                <Icon name="heroicons:adjustments-horizontal" size="15" />
                {{ showFilters ? 'Preview' : 'Filters' }}
            </button>
        </div>
        <SearchActiveFilters />

        <div class="flex gap-5">
            <div class="shrink-0 lg:block lg:w-56" :class="showFilters ? 'block w-full' : 'hidden'">
                <SearchFilters />
            </div>
            <div class="min-w-0 flex-1" :class="showFilters ? 'hidden lg:block' : ''">
                <PlaylistSmartPreview
                    :preview="preview"
                    :loading="previewLoading"
                    :error="previewError"
                    :personal="personal"
                />
            </div>
        </div>

        <div
            class="border-border bg-void/90 sticky bottom-[var(--app-bottom-nav-h,0px)] z-10 -mx-4
                flex justify-end gap-2 border-t px-4 py-3 backdrop-blur-sm sm:-mx-6 sm:px-6"
        >
            <button class="text-dim text-xs hover:text-white" @click="store.resetFilters()">
                Clear rules
            </button>
            <button class="text-dim px-2 text-xs hover:text-white" @click="router.back()">
                Cancel
            </button>
            <button
                :disabled="saving || (isNew && !name.trim())"
                class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs font-semibold
                    text-white transition-all disabled:cursor-not-allowed disabled:opacity-40"
                @click="save"
            >
                {{ saving ? 'Saving...' : isNew ? 'Create smart playlist' : 'Save rules' }}
            </button>
        </div>
    </div>
</template>
