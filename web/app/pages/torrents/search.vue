<script setup lang="ts">
// Torrents > Search (docs/TRACKER_INDEX.md): the torrents of the linked tracker accounts, from
// the local index or searched live on the tracker. The search is in the URL query; opened
// without one, the default saved search applies. Results follow their qBittorrent torrent live.
import type { TrackerAccountView, TrackerFacets, TrackerTorrent } from '~/types/trackerIndex';

definePageMeta({
    middleware: 'auth',
    permissions: ['torrents:indexer'],
});
useHead({ title: 'Search trackers' });

const api = useApiTrackerIndex();
const perms = useMyPermissions();
const route = useRoute();
const router = useRouter();
const saved = useTrackerSavedSearches();
// read again on every visit (shared with the Saved control: one request)
saved.loaded.value = false;
const clientLive = useTrackerClientLive();

/** Opened without a query: the default saved search, if any (before the first search). */
async function applyDefaultSearch(): Promise<boolean> {
    if (Object.keys(route.query).length > 0) return false;
    await saved.ensureLoaded();
    const d = saved.defaultSearch.value;
    const query = d ? trackerQueryFromSaved(d.params) : {};
    if (Object.keys(query).length === 0) return false;
    await router.replace({ query });
    return true;
}

const search = useTrackerIndexSearch({ beforeFirst: applyDefaultSearch });
const { state, result, live, loading, error, loadingMore } = search;

const accounts = ref<TrackerAccountView[]>([]);
const facets = ref<TrackerFacets | null>(null);
const statusLoaded = ref(false);
const selected = ref<TrackerTorrent | null>(null);
const filtersOpen = ref(false);

const enabledAccounts = computed(() => accounts.value.filter((a) => a.configured && a.enabled));
const filterCount = computed(() => trackerActiveFilterCount(state.value));

async function loadContext() {
    try {
        const [status, f] = await Promise.all([api.status(), api.facets()]);
        accounts.value = status.accounts;
        facets.value = f;
    } catch {
        // the search shows its own error
    } finally {
        statusLoaded.value = true;
    }
}
/** GoonHub ids of the qBittorrent torrents of the results (live updates). */
function clientIds(): Set<number> {
    const ids = new Set<number>();
    const items = [
        ...(result.value?.index?.items ?? []),
        ...live.value.flatMap((l) => l.items ?? []),
    ];
    for (const t of items) if (t.in_client) ids.add(t.in_client.id);
    if (selected.value?.in_client) ids.add(selected.value.in_client.id);
    return ids;
}

let unsubscribe: (() => void) | null = null;
onMounted(() => {
    loadContext();
    unsubscribe = clientLive.listen(clientIds);
});
onBeforeUnmount(() => {
    unsubscribe?.();
    clientLive.reset();
});

function filterTag(tag: string) {
    if (!state.value.tags.includes(tag)) search.update({ tags: [...state.value.tags, tag] });
}

/** Another page of the index: back to the top. */
function goToPage(page: number) {
    search.update({ page });
    window.scrollTo({ top: 0, behavior: 'smooth' });
}
</script>

<template>
    <div class="mx-auto max-w-415 px-4 py-6 sm:px-5">
        <div class="mb-4">
            <h1 class="text-lg font-bold text-white">Search</h1>
            <p class="text-dim mt-1 text-xs">
                Torrents of your tracker accounts, from the local index or searched live on the
                tracker. Nothing is downloaded until you press Add.
            </p>
        </div>
        <TorrentsPageNav />

        <div
            v-if="statusLoaded && enabledAccounts.length === 0"
            class="border-border bg-panel/40 text-dim rounded-lg border px-4 py-6 text-center
                text-xs"
        >
            No tracker account is enabled.
            <NuxtLink
                v-if="perms.has('torrents:indexer_manage')"
                to="/settings?tab=torrents&subtab=trackers"
                class="text-lava hover:underline"
            >
                Link one in Settings > Torrents > Trackers.
            </NuxtLink>
            <span v-else>Ask an administrator to link one.</span>
        </div>

        <div class="flex items-start gap-2">
            <TorrentsIndexerSearchBar
                class="min-w-0 flex-1"
                :state="state"
                :filter-count="filterCount"
                :filters-open="filtersOpen"
                @update="search.update"
                @toggle-filters="filtersOpen = !filtersOpen"
            />
            <TorrentsIndexerSavedSearches :state="state" @apply="search.applyQuery" />
        </div>

        <div class="mt-4 flex flex-col gap-4 lg:flex-row lg:items-start">
            <TorrentsIndexerFilters
                class="w-full shrink-0 lg:block lg:w-64"
                :class="filtersOpen ? 'block' : 'hidden'"
                :state="state"
                :accounts="enabledAccounts"
                :facets="facets"
                @update="search.update"
            />
            <div class="min-w-0 flex-1 space-y-4">
                <TorrentsIndexerAccountBanners
                    v-if="result"
                    :accounts="result.accounts"
                    :source="state.source"
                    @live="search.update({ source: 'live' })"
                />
                <div
                    v-if="error"
                    class="border-lava/20 bg-lava/5 text-lava rounded-lg border px-3 py-2 text-xs"
                >
                    {{ error }}
                </div>
                <TorrentsIndexerTextQuery v-if="result?.text_query" :query="result.text_query" />
                <TorrentsIndexerIndexSection
                    v-if="result?.index"
                    :section="result.index"
                    :loading="loading"
                    :selected-key="selected?.key"
                    @page="goToPage"
                    @open="selected = $event"
                    @tag="filterTag"
                />
                <TorrentsIndexerLiveSection
                    v-for="sec in live"
                    :key="sec.tracker"
                    :section="sec"
                    :name="result?.accounts.find((a) => a.tracker === sec.tracker)?.name"
                    :loading-more="!!loadingMore[sec.tracker]"
                    :selected-key="selected?.key"
                    @more="search.loadMore(sec.tracker)"
                    @open="selected = $event"
                    @tag="filterTag"
                />
                <div
                    v-if="loading && !result"
                    class="text-dim flex items-center justify-center gap-2 py-10 text-xs"
                >
                    <Icon name="svg-spinners:90-ring-with-bg" size="14" />
                    Searching...
                </div>
            </div>
        </div>

        <TorrentsIndexerDrawer :torrent="selected" @close="selected = null" @tag="filterTag" />
        <!-- after the drawer: its dialogs open above it -->
        <TorrentsIndexerAddFlow v-if="perms.has('torrents:add')" />
    </div>
</template>
