<script setup lang="ts">
// Previews tab (torrents:preview, docs/TORRENTS.md "Previews"): the images first session
// (Fetch previews / Done previewing), the gallery of the downloaded images and the videos with
// their peeks. The videos to download are ticked here (from the images or the list) and applied
// with "Done previewing" (or the file priorities when no session runs). Also the body of the
// dedicated gallery page (pages/torrents/gallery/[id].vue).
import type { TorrentDetail } from '~/types/torrents';
import type { TorrentPreviewView } from '~/types/torrentPreview';

const props = defineProps<{ torrent: TorrentDetail }>();
const emit = defineEmits<{ changed: [] }>();

const api = useApiTorrentPreview();
const torrentsApi = useApiTorrents();
const perms = useMyPermissions();

const view = ref<TorrentPreviewView | null>(null);
const loading = ref(true);
const busy = ref(false);
const error = ref('');
const message = ref('');
const selected = ref<Set<number>>(new Set());
const dirty = ref(false);

const canApply = computed(() => !!view.value?.session.can_apply_selection && props.torrent.live);
const changed = computed(
    () => !!view.value && dirty.value && !sameSelection(selected.value, view.value.selection),
);

async function load() {
    try {
        const v = await api.view(props.torrent.id);
        view.value = v;
        if (!dirty.value) selected.value = new Set(v.selection);
        error.value = '';
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the previews';
    } finally {
        loading.value = false;
    }
}

function onSelect(next: Set<number>) {
    selected.value = next;
    dirty.value = true;
}

async function run(action: () => Promise<unknown>, done: string) {
    busy.value = true;
    error.value = '';
    message.value = '';
    try {
        await action();
        message.value = done;
        await load();
        emit('changed');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'The action failed';
    } finally {
        busy.value = false;
    }
}

const fetchPreviews = () =>
    run(() => api.start(props.torrent.id), 'Downloading the images of the torrent');

function finish(withSelection: boolean) {
    const sel = withSelection ? [...selected.value] : undefined;
    return run(async () => {
        await api.done(props.torrent.id, sel);
        dirty.value = false;
    }, 'Preview done: your selection is applied');
}

/** Without a session: the selection is applied as file priorities (torrents:manage). */
function applySelection() {
    const v = view.value;
    if (!v) return;
    if (v.session.active) return finish(true);
    const before = new Set(v.selection);
    const add = [...selected.value].filter((i) => !before.has(i));
    const remove = v.selection.filter((i) => !selected.value.has(i));
    return run(async () => {
        if (add.length) await torrentsApi.setFilePriority(props.torrent.id, add, 1);
        if (remove.length) await torrentsApi.setFilePriority(props.torrent.id, remove, 0);
        dirty.value = false;
    }, 'Selection applied');
}

function resetSelection() {
    dirty.value = false;
    if (view.value) selected.value = new Set(view.value.selection);
}

const peek = (index: number) => run(() => api.peek(props.torrent.id, index), 'Peek queued');
const cancelPeek = (index: number) =>
    run(() => api.cancelPeek(props.torrent.id, index), 'Peek removed (the data on disk is kept)');
const discardPeek = (index: number) =>
    run(() => api.discardPeek(props.torrent.id, index), 'Peek data deleted');

// refresh while something downloads for the preview
let timer: ReturnType<typeof setInterval> | null = null;
watch(
    () => view.value?.active,
    (active) => {
        if (timer) clearInterval(timer);
        timer = active ? setInterval(load, 3000) : null;
    },
);
onMounted(load);
onBeforeUnmount(() => timer && clearInterval(timer));
</script>

<template>
    <div class="space-y-4">
        <div v-if="loading" class="glass-panel text-dim py-8 text-center text-xs">Loading...</div>
        <template v-else-if="view">
            <TorrentsPreviewSessionBar
                :view="view"
                :busy="busy"
                :live="torrent.live"
                :can-start="perms.has('torrents:preview')"
                @fetch="fetchPreviews"
                @done="finish(false)"
            />
            <p v-if="message" class="text-emerald text-xs">{{ message }}</p>
            <p v-if="error" class="text-lava text-xs">{{ error }}</p>
            <TorrentsPreviewGallery
                :torrent-id="torrent.id"
                :folders="view.folders"
                :videos="view.videos"
                :selected="selected"
                :can-select="canApply"
                @update:selected="onSelect"
            />
            <TorrentsPreviewVideos
                :torrent-id="torrent.id"
                :videos="view.videos"
                :selected="selected"
                :can-select="canApply"
                :busy="busy"
                :live="torrent.live"
                @update:selected="onSelect"
                @peek="peek"
                @cancel="cancelPeek"
                @discard="discardPeek"
            />
            <div
                v-if="canApply && changed"
                class="glass-panel sticky bottom-[calc(1rem+var(--app-bottom-nav-h,0px))] flex
                    flex-wrap items-center justify-end gap-3 px-4 py-2.5"
            >
                <span class="text-dim mr-auto text-[11px]">
                    {{ selected.size }} file{{ selected.size === 1 ? '' : 's' }} selected
                </span>
                <button
                    type="button"
                    class="text-dim text-xs hover:text-white"
                    :disabled="busy"
                    @click="resetSelection"
                >
                    Reset
                </button>
                <button
                    type="button"
                    class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs font-semibold
                        text-white disabled:opacity-40"
                    :disabled="busy"
                    @click="applySelection"
                >
                    {{
                        view.session.active
                            ? 'Done previewing: download the selection'
                            : 'Apply selection'
                    }}
                </button>
            </div>
        </template>
        <p v-else-if="error" class="text-lava text-xs">{{ error }}</p>
    </div>
</template>
