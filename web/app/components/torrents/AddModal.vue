<script setup lang="ts">
// Add dialog (docs/TORRENTS.md): .torrent files (drag and drop, picker) and magnet links are
// inspected server side (file tree, hashes, already in qBittorrent, annotations), the files to
// download are chosen, then everything is added with the storage path, category, tags and start
// mode. Extension points need no frontend change: the badges come from the inspect annotators
// and the start modes from the add modes registered server side (TorrentHooks); features add
// per-file badges elsewhere through FileTree's `badges` slot.
import type {
    TorrentAddItem,
    TorrentAddOptions,
    TorrentAddResult,
    TorrentInspectItem,
} from '~/types/torrents';
import type { TorrentAddChoice, TorrentAddEntry } from '~/utils/torrentAdd';

const props = defineProps<{
    visible: boolean;
    /** Files dropped on the list page before opening */
    initialFiles?: File[];
    /** Torrents already inspected server side (e.g. an RSS article), shown at once */
    initialItems?: TorrentInspectItem[];
}>();

const emit = defineEmits<{ close: []; added: [results: TorrentAddResult[]] }>();

const api = useApiTorrents();
const options = ref<TorrentAddOptions | null>(null);
const entries = ref<TorrentAddEntry[]>([]);
const choice = ref<TorrentAddChoice>({
    storagePathId: null,
    category: '',
    tags: '',
    mode: 'start',
});
const results = ref<TorrentAddResult[]>([]);
const busy = ref(false);
const error = ref('');

async function loadOptions() {
    try {
        const opts = await api.getAddOptions();
        options.value = opts;
        choice.value = defaultAddChoice(opts);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the add options';
    }
}

watch(
    () => props.visible,
    (v) => {
        if (!v) return;
        entries.value = [];
        results.value = [];
        error.value = '';
        loadOptions();
        if (props.initialItems?.length) entries.value = props.initialItems.map(newAddEntry);
        if (props.initialFiles?.length) inspect(props.initialFiles, []);
    },
    { immediate: true },
);

async function inspect(files: File[], magnets: string[]) {
    if (!files.length && !magnets.length) return;
    busy.value = true;
    error.value = '';
    try {
        const res = await api.inspect(files, magnets);
        entries.value = [
            ...entries.value,
            ...res.items.map((i: TorrentInspectItem) => newAddEntry(i)),
        ];
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to read the torrents';
    } finally {
        busy.value = false;
    }
}

const addable = computed(() => entries.value.filter(entryAddable));

async function add() {
    const items: TorrentAddItem[] = addable.value.map((e) => buildAddItem(e, choice.value));
    if (!items.length) return;
    busy.value = true;
    error.value = '';
    try {
        results.value = (await api.add(items)).results;
        if (results.value.some((r) => r.ok)) emit('added', results.value);
        if (results.value.every((r) => r.ok)) emit('close');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to add the torrents';
    } finally {
        busy.value = false;
    }
}

function onKey(e: KeyboardEvent) {
    if (props.visible && e.key === 'Escape') emit('close');
}
onMounted(() => window.addEventListener('keydown', onKey));
onBeforeUnmount(() => window.removeEventListener('keydown', onKey));
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-black/70
                p-2 backdrop-blur-sm sm:p-6"
            @click.self="emit('close')"
        >
            <div class="glass-panel border-border w-full max-w-4xl border p-4 sm:p-5">
                <div class="mb-3 flex items-center justify-between">
                    <h3 class="text-sm font-semibold text-white">Add torrents</h3>
                    <button
                        type="button"
                        class="text-dim hover:text-white"
                        aria-label="Close"
                        @click="emit('close')"
                    >
                        <Icon name="heroicons:x-mark" size="18" />
                    </button>
                </div>
                <TorrentsAddSource :busy="busy" @inspect="inspect" />
                <div v-if="entries.length" class="mt-4 space-y-3">
                    <TorrentsAddItem
                        v-for="(entry, i) in entries"
                        :key="entry.item.token ?? entry.item.magnet ?? i"
                        v-model:entry="entries[i]!"
                        @remove="entries.splice(i, 1)"
                    />
                </div>
                <TorrentsAddOptions
                    v-if="options && entries.length"
                    v-model="choice"
                    :options="options"
                />
                <TorrentsAddDiskSpace
                    v-if="options && entries.length"
                    v-model="choice"
                    :entries="entries"
                />
                <TorrentsAddResults v-if="results.length" :results="results" />
                <p v-if="error" class="text-lava mt-3 text-xs">{{ error }}</p>
                <div class="mt-4 flex justify-end gap-2">
                    <button
                        type="button"
                        class="text-dim rounded-lg px-3 py-1.5 text-xs hover:text-white"
                        @click="emit('close')"
                    >
                        Close
                    </button>
                    <button
                        type="button"
                        class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs
                            font-semibold text-white disabled:cursor-not-allowed
                            disabled:opacity-40"
                        :disabled="busy || addable.length === 0"
                        @click="add"
                    >
                        {{
                            busy
                                ? 'Working...'
                                : `Add ${addable.length} torrent${addable.length === 1 ? '' : 's'}`
                        }}
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
</template>
