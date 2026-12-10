<script setup lang="ts">
// Torrents > Wishlist (docs/TRACKER_INDEX.md, "Wishlist"): the tracker torrents the user starred
// to download later, with their qBittorrent state (live), a note, Add, Details, and Remove
// (undo for a few seconds). Personal.
import type { TrackerTorrent, TrackerWishlistItem } from '~/types/trackerIndex';
import type { TrackerWishlistFilter } from '~/utils/trackerWishlist';

definePageMeta({
    middleware: 'auth',
    permissions: ['torrents:indexer'],
});
useHead({ title: 'Wishlist' });

const api = useApiTrackerIndex();
const perms = useMyPermissions();
const router = useRouter();
const wishlist = useTrackerWishlist();
const clientLive = useTrackerClientLive();

const items = ref<TrackerWishlistItem[]>([]);
const loading = ref(true);
const error = ref('');
const filter = reactive<TrackerWishlistFilter>({ tracker: '', state: 'all', text: '' });
const selected = ref<TrackerTorrent | null>(null);
const removed = ref<TrackerWishlistItem | null>(null);
let undoTimer: ReturnType<typeof setTimeout> | null = null;

/** Items still wished (a star toggled off in the drawer or Remove hides them at once). */
const wished = computed(() =>
    items.value.filter(
        (i) => wishlist.idOf({ key: i.key, wishlisted: true, wishlist_id: i.id }) !== null,
    ),
);
const shown = computed(() => filterWishlist(wished.value, filter, (i) => clientLive.clientOf(i)));

async function load() {
    try {
        items.value = (await api.wishlist()).items ?? [];
        error.value = '';
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the wishlist';
    } finally {
        loading.value = false;
    }
}

async function remove(item: TrackerWishlistItem) {
    if (!(await wishlist.remove(item.key, item.id))) {
        error.value = wishlist.error.value?.text ?? 'Failed to remove';
        return;
    }
    removed.value = item;
    if (undoTimer) clearTimeout(undoTimer);
    undoTimer = setTimeout(() => (removed.value = null), 6000);
}

async function undo() {
    const item = removed.value;
    removed.value = null;
    if (!item) return;
    const back = await wishlist.add(item, item.note);
    if (back) items.value = items.value.map((i) => (i.key === item.key ? back : i));
    else error.value = wishlist.error.value?.text ?? 'Failed to put it back';
}

function setNote(item: TrackerWishlistItem, note: string) {
    items.value = items.value.map((i) => (i.id === item.id ? { ...i, note } : i));
}

let unsubscribe: (() => void) | null = null;
onMounted(() => {
    load();
    unsubscribe = clientLive.listen(
        () => new Set(items.value.flatMap((i) => (i.in_client ? [i.in_client.id] : []))),
    );
});
onBeforeUnmount(() => {
    unsubscribe?.();
    if (undoTimer) clearTimeout(undoTimer);
});
</script>

<template>
    <div class="mx-auto max-w-415 px-4 py-6 sm:px-5">
        <div class="mb-4">
            <h1 class="text-lg font-bold text-white">Wishlist</h1>
            <p class="text-dim mt-1 text-xs">
                Tracker torrents you starred to download later. GoonHub checks them on the tracker
                every few hours and marks the ones the tracker deleted.
            </p>
        </div>
        <TorrentsPageNav />

        <div v-if="loading" class="text-dim py-10 text-center text-xs">Loading...</div>
        <div
            v-else-if="error && items.length === 0"
            class="border-lava/20 bg-lava/5 text-lava rounded-lg border px-3 py-2 text-xs"
        >
            {{ error }}
        </div>
        <div
            v-else-if="wished.length === 0"
            class="border-border bg-panel/40 text-dim rounded-lg border px-4 py-8 text-center
                text-xs"
        >
            <Icon name="heroicons:star" size="22" class="mb-2" />
            <p>Your wishlist is empty.</p>
            <p class="mt-1">
                Star a torrent in
                <NuxtLink to="/torrents/search" class="text-lava hover:underline">Search</NuxtLink>
                (on its row or in its details) to keep it here for later.
            </p>
        </div>
        <template v-else>
            <TorrentsWishlistFilters :filter="filter" :items="wished" />
            <p v-if="error" class="text-lava mt-2 text-xs">{{ error }}</p>
            <section class="glass-panel mt-3 min-w-0">
                <header class="border-border text-dim border-b px-3 py-2 text-[11px]">
                    {{ shown.length }} of {{ wished.length }} torrent{{
                        wished.length === 1 ? '' : 's'
                    }}
                </header>
                <p v-if="shown.length === 0" class="text-dim px-3 py-8 text-center text-xs">
                    Nothing matches these filters.
                </p>
                <ul v-else class="divide-border/50 divide-y">
                    <TorrentsWishlistItem
                        v-for="item in shown"
                        :key="item.key"
                        :item="item"
                        @details="selected = wishlistItemTorrent($event)"
                        @remove="remove"
                        @note="setNote(item, $event)"
                    />
                </ul>
            </section>
        </template>

        <div
            v-if="removed"
            class="border-border bg-panel/95 fixed bottom-[calc(var(--app-bottom-nav-h)_+_1rem)]
                left-1/2 z-40 flex -translate-x-1/2 items-center gap-3 rounded-lg border px-4 py-2
                text-xs shadow-xl backdrop-blur-md"
            role="status"
        >
            <span class="max-w-72 truncate text-white/80">Removed "{{ removed.title }}"</span>
            <button type="button" class="text-lava font-semibold hover:underline" @click="undo">
                Undo
            </button>
        </div>

        <TorrentsIndexerDrawer
            :torrent="selected"
            @close="selected = null"
            @tag="router.push({ path: '/torrents/search', query: { tags: $event } })"
        />
        <TorrentsIndexerAddFlow v-if="perms.has('torrents:add')" />
    </div>
</template>
