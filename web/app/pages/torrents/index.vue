<script setup lang="ts">
// Torrents list (docs/TORRENTS.md): every torrent of qBittorrent, live through the torrent:*
// events (stores/torrents.ts), filters, sort, multi-selection with bulk actions, and the Add
// dialog (also opened by dropping .torrent files anywhere on the page).
definePageMeta({
    middleware: 'auth',
    permissions: ['torrents:view'],
});

useHead({ title: 'Torrents' });

const store = useTorrentsStore();
const perms = useMyPermissions();

const filters = ref(defaultTorrentFilters());
const sortKey = ref<TorrentSortKey>('added');
const sortDesc = ref(true);
const selected = ref<Set<number>>(new Set());

const filtered = computed(() =>
    sortTorrents(
        store.torrents.filter((t) => matchesTorrentFilters(t, filters.value)),
        sortKey.value,
        sortDesc.value,
    ),
);

// a selection only keeps the torrents still shown
watch(filtered, (list) => {
    if (selected.value.size === 0) return;
    const ids = new Set(list.map((t) => t.id));
    const kept = [...selected.value].filter((id) => ids.has(id));
    if (kept.length !== selected.value.size) selected.value = new Set(kept);
});

const addOpen = ref(false);
const droppedFiles = ref<File[]>([]);
const canAdd = computed(() => perms.has('torrents:add'));

function onDrop(e: DragEvent) {
    if (!canAdd.value) return;
    const files = [...(e.dataTransfer?.files ?? [])].filter((f) =>
        f.name.toLowerCase().endsWith('.torrent'),
    );
    if (!files.length) return;
    droppedFiles.value = files;
    addOpen.value = true;
}

function openAdd() {
    droppedFiles.value = [];
    addOpen.value = true;
}

onMounted(() => store.startList());
onBeforeUnmount(() => store.stopList());
</script>

<template>
    <div class="mx-auto max-w-415 px-4 py-6 sm:px-5" @dragover.prevent @drop.prevent="onDrop">
        <TorrentsListHeader :can-add="canAdd" @add="openAdd" />
        <TorrentsPageNav />

        <div
            v-if="store.status && !store.status.enabled"
            class="glass-panel text-dim p-8 text-center text-sm"
        >
            The qBittorrent integration is disabled.
            <NuxtLink
                v-if="perms.has('torrents:integration')"
                to="/settings?tab=torrents"
                class="text-lava hover:underline"
            >
                Turn it on in Settings > Torrents
            </NuxtLink>
        </div>
        <template v-else>
            <TorrentsListFilters
                v-model:filters="filters"
                v-model:sort-key="sortKey"
                v-model:sort-desc="sortDesc"
                :shown="filtered.length"
            />
            <TorrentsListBulkBar v-model:selected="selected" :torrents="filtered" />
            <div
                v-if="store.error"
                class="border-lava/20 bg-lava/5 text-lava mb-3 rounded-lg border px-3 py-2 text-xs"
            >
                {{ store.error }}
            </div>
            <TorrentsListTable v-model:selected="selected" :torrents="filtered" />
        </template>

        <TorrentsAddModal
            v-if="canAdd"
            :visible="addOpen"
            :initial-files="droppedFiles"
            @close="addOpen = false"
            @added="store.scheduleReload(0)"
        />
    </div>
</template>
