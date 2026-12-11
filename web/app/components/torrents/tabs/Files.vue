<script setup lang="ts">
// Files tab: the file tree of the torrent with progress and priorities; select files, then
// apply a priority (torrents:manage). Skipping a file never deletes data already on disk.
import type {
    TorrentDetail,
    TorrentFileItem,
    TorrentFilePriority,
    TorrentFilesResponse,
} from '~/types/torrents';

const props = defineProps<{ torrent: TorrentDetail }>();
const emit = defineEmits<{ changed: [] }>();

const api = useApiTorrents();
const perms = useMyPermissions();
const canManage = computed(() => perms.has('torrents:manage') && props.torrent.live);

const files = ref<TorrentFileItem[]>([]);
const source = ref<TorrentFilesResponse['source']>('live');
const loading = ref(true);
const error = ref('');
const selected = ref<Set<number>>(new Set());
const priority = ref<TorrentFilePriority>(1);
const busy = ref(false);
const message = ref('');

const byIndex = computed(() => new Map(files.value.map((f) => [f.index, f])));

async function load() {
    error.value = '';
    try {
        const res = await api.getFiles(props.torrent.id);
        files.value = res.files;
        source.value = res.source ?? (res.live ? 'live' : 'stored');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the files';
    } finally {
        loading.value = false;
    }
}

async function apply() {
    if (!selected.value.size) return;
    busy.value = true;
    message.value = '';
    error.value = '';
    try {
        await api.setFilePriority(props.torrent.id, [...selected.value], priority.value);
        message.value = `Priority set on ${selected.value.size} file(s)`;
        selected.value = new Set();
        await load();
        emit('changed');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to set the priority';
    } finally {
        busy.value = false;
    }
}

onMounted(load);
</script>

<template>
    <div class="glass-panel p-4">
        <div v-if="loading" class="text-dim py-6 text-center text-xs">Loading...</div>
        <template v-else>
            <p v-if="source === 'stored'" class="text-dim mb-2 text-[11px]">
                Stored file list (the torrent is not in qBittorrent).
            </p>
            <div v-if="canManage" class="mb-3 flex flex-wrap items-center gap-2 text-xs">
                <span class="text-dim">Selected files:</span>
                <select
                    v-model.number="priority"
                    class="border-border bg-surface rounded-md border px-2 py-1 text-xs text-white"
                    aria-label="Priority"
                >
                    <option :value="0">Do not download</option>
                    <option :value="1">Normal</option>
                    <option :value="6">High</option>
                    <option :value="7">Maximal</option>
                </select>
                <button
                    type="button"
                    class="bg-lava hover:bg-lava-glow rounded-md px-3 py-1 text-[11px] font-semibold
                        text-white disabled:opacity-40"
                    :disabled="busy || selected.size === 0"
                    @click="apply"
                >
                    Apply
                </button>
                <span v-if="message" class="text-emerald text-[11px]">{{ message }}</span>
            </div>
            <p v-if="error" class="text-lava mb-2 text-xs">{{ error }}</p>
            <TorrentsFileTree v-model:selected="selected" :files="files" :readonly="!canManage">
                <template #badges="{ file }">
                    <NuxtLink
                        v-if="byIndex.get(file.index)?.scene_trashed"
                        to="/settings?tab=trash"
                        class="border-lava/30 bg-lava/10 text-lava flex items-center gap-0.5
                            rounded-full border px-1.5 py-px text-[10px] whitespace-nowrap
                            hover:underline"
                        :title="`Linked to scene #${byIndex.get(file.index)?.scene_id}, which is in the trash (open the trash)`"
                    >
                        <Icon name="heroicons:trash" size="10" />
                        Linked &middot; in trash
                    </NuxtLink>
                    <NuxtLink
                        v-else-if="byIndex.get(file.index)?.scene_id"
                        :to="`/watch/${byIndex.get(file.index)?.scene_id}`"
                        class="border-emerald/30 bg-emerald/10 text-emerald flex items-center
                            gap-0.5 rounded-full border px-1.5 py-px text-[10px] whitespace-nowrap
                            hover:underline"
                        :title="`${linkBadgeTitle(byIndex.get(file.index)?.link_method)} (open the scene)`"
                    >
                        <Icon name="heroicons:link" size="10" />
                        Linked<template v-if="byIndex.get(file.index)?.link_method">
                            &middot;
                            {{ linkMethodLabel(byIndex.get(file.index)?.link_method) }}</template
                        >
                    </NuxtLink>
                    <TorrentsPreviewFileBadge
                        :torrent-id="torrent.id"
                        :file="file"
                        :live="torrent.live"
                    />
                </template>
            </TorrentsFileTree>
        </template>
    </div>
</template>
