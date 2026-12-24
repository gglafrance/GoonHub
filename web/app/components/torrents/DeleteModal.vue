<script setup lang="ts">
// Removes torrents from qBittorrent (POST /torrents/bulk, per-torrent results). Files are KEPT
// by default; deleting them needs torrents:delete_files, an explicit choice and a typed
// confirmation naming the count ("DELETE 12"), checked again by the server
// (docs/TORRENTS.md, "Safety rules").
import type { TorrentListItem } from '~/types/torrents';

const props = defineProps<{
    visible: boolean;
    torrents: Pick<TorrentListItem, 'id' | 'name' | 'size'>[];
}>();

const emit = defineEmits<{ close: []; deleted: [] }>();

const api = useApiTorrentOps();
const perms = useMyPermissions();
const { formatSize } = useFormatter();
const canDeleteFiles = computed(() => perms.has('torrents:delete_files'));

const deleteFiles = ref(false);
const typed = ref('');
const busy = ref(false);
const error = ref('');

const confirmPhrase = computed(() => deleteConfirmPhrase(props.torrents.length));
const failures = ref<{ id: number; name?: string; error?: string }[]>([]);
const totalSize = computed(() => props.torrents.reduce((s, t) => s + (t.size ?? 0), 0));
const shown = computed(() => props.torrents.slice(0, 10));
const ready = computed(() => !deleteFiles.value || typed.value.trim() === confirmPhrase.value);

watch(
    () => props.visible,
    (v) => {
        if (v) {
            deleteFiles.value = false;
            typed.value = '';
            error.value = '';
            failures.value = [];
        }
    },
);

async function confirmDelete() {
    if (!ready.value) return;
    busy.value = true;
    error.value = '';
    try {
        const res = await api.bulk({
            action: 'remove',
            ids: props.torrents.map((t) => t.id),
            delete_files: deleteFiles.value,
            confirm: deleteFiles.value,
            expected_count: deleteFiles.value ? props.torrents.length : undefined,
        });
        failures.value = res.results.filter((r) => !r.ok);
        if (failures.value.length === 0) emit('deleted');
        else error.value = `${bulkResultText(res)}: the others were not removed`;
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to remove the torrents';
    } finally {
        busy.value = false;
    }
}
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4
                backdrop-blur-sm"
            @click.self="emit('close')"
        >
            <div class="glass-panel border-border w-full max-w-md border p-5">
                <h3 class="mb-2 text-sm font-semibold text-white">
                    Remove {{ torrents.length }} torrent{{ torrents.length === 1 ? '' : 's' }}
                </h3>
                <ul class="text-muted mb-3 max-h-40 space-y-0.5 overflow-auto text-xs">
                    <li v-for="t in shown" :key="t.id" class="truncate">{{ t.name }}</li>
                    <li v-if="torrents.length > shown.length" class="text-dim">
                        and {{ torrents.length - shown.length }} more
                    </li>
                </ul>
                <p class="text-dim mb-3 text-xs">
                    The torrents are removed from qBittorrent. Their files stay on disk and in the
                    library; GoonHub keeps their archived .torrent.
                </p>
                <label v-if="canDeleteFiles" class="mb-3 flex items-start gap-2 text-xs text-white">
                    <input v-model="deleteFiles" type="checkbox" class="accent-lava mt-0.5" />
                    <span>
                        Also delete the downloaded files from disk
                        <span v-if="totalSize" class="text-dim">({{ formatSize(totalSize) }})</span>
                    </span>
                </label>
                <div
                    v-if="deleteFiles"
                    class="border-lava/30 bg-lava/5 mb-3 rounded-lg border p-3 text-xs"
                >
                    <p class="text-lava mb-2">
                        The files of these torrents will be permanently deleted by qBittorrent,
                        including videos that are scenes of the library. This cannot be undone.
                    </p>
                    <label class="text-dim block">
                        Type <span class="font-mono text-white">{{ confirmPhrase }}</span> to delete
                        the files of {{ torrents.length }} torrent{{
                            torrents.length === 1 ? '' : 's'
                        }}<template v-if="totalSize"> ({{ formatSize(totalSize) }})</template>
                        <input
                            v-model="typed"
                            class="border-border bg-surface mt-1 w-full rounded-md border px-2 py-1
                                text-white outline-none"
                        />
                    </label>
                </div>
                <p v-if="error" class="text-lava mb-1 text-xs">{{ error }}</p>
                <ul
                    v-if="failures.length"
                    class="text-lava mb-3 max-h-28 overflow-auto text-[11px]"
                >
                    <li v-for="f in failures" :key="f.id" class="truncate">
                        {{ f.name || `#${f.id}` }}: {{ f.error }}
                    </li>
                </ul>
                <div class="flex justify-end gap-2">
                    <button
                        type="button"
                        class="text-dim rounded-lg px-3 py-1.5 text-xs hover:text-white"
                        :disabled="busy"
                        @click="emit('close')"
                    >
                        Cancel
                    </button>
                    <button
                        type="button"
                        class="rounded-lg px-4 py-1.5 text-xs font-semibold text-white
                            transition-all disabled:cursor-not-allowed disabled:opacity-40"
                        :class="
                            deleteFiles
                                ? 'bg-red-600 hover:bg-red-500'
                                : 'bg-lava hover:bg-lava-glow'
                        "
                        :disabled="busy || !ready"
                        @click="confirmDelete"
                    >
                        {{
                            busy
                                ? 'Removing...'
                                : deleteFiles
                                  ? 'Remove and delete files'
                                  : 'Remove, keep files'
                        }}
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
</template>
