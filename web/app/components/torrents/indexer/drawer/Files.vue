<script setup lang="ts">
// Files of a tracker torrent: those of the details when known, else read from the tracker on
// "Show files".
import type { TrackerFile, TrackerTorrent, TrackerTorrentDetail } from '~/types/trackerIndex';

const props = defineProps<{ torrent: TrackerTorrent; detail: TrackerTorrentDetail | null }>();

const api = useApiTrackerIndex();
const { formatSize } = useFormatter();
const fetched = ref<TrackerFile[] | null>(null);
const open = ref(false);
const loading = ref(false);
const error = ref('');

const files = computed(
    () => fetched.value ?? (props.detail?.files_known ? (props.detail.files ?? []) : null),
);

async function show() {
    open.value = !open.value;
    if (!open.value || files.value) return;
    loading.value = true;
    error.value = '';
    try {
        const res = await api.files(props.torrent.tracker, props.torrent.external_id);
        fetched.value = res.files ?? [];
    } catch (e) {
        error.value = trackerApiErrorText(e, 'Failed to read the files');
    } finally {
        loading.value = false;
    }
}
</script>

<template>
    <div class="space-y-2">
        <button
            type="button"
            class="border-border text-muted flex items-center gap-1.5 rounded-md border px-2.5 py-1
                text-xs hover:text-white"
            :aria-expanded="open"
            @click="show"
        >
            <Icon name="heroicons:document-text" size="13" />
            {{ open ? 'Hide files' : 'Show files' }}
            <span v-if="torrent.file_count" class="text-dim">({{ torrent.file_count }})</span>
        </button>
        <template v-if="open">
            <div v-if="loading" class="text-dim flex items-center gap-2 text-xs">
                <Icon name="svg-spinners:90-ring-with-bg" size="13" />
                Reading the file list...
            </div>
            <p v-else-if="error" class="text-lava text-xs">{{ error }}</p>
            <p v-else-if="files && files.length === 0" class="text-dim text-xs">No file listed.</p>
            <ul
                v-else-if="files"
                class="border-border divide-border/50 max-h-80 divide-y overflow-y-auto rounded-lg
                    border"
            >
                <li
                    v-for="(f, i) in files"
                    :key="i"
                    class="flex items-center justify-between gap-3 px-2.5 py-1 text-[11px]"
                >
                    <span class="min-w-0 break-all text-white/80">{{ f.path }}</span>
                    <span class="text-dim shrink-0 tabular-nums">{{ formatSize(f.size) }}</span>
                </li>
            </ul>
        </template>
    </div>
</template>
