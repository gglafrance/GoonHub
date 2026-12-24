<script setup lang="ts">
// Library tab (link feature, docs/TORRENTS.md): the files of the torrent and the library scenes
// they are linked to (method and verification level), live task and adoption progress, and the
// link actions (torrents:link): find matches, verify, unlink, link by hand, and "Seed what I
// already have" (adoption). The list is paginated client side (1000+ files).
import type { TorrentDetail } from '~/types/torrents';
import type { TorrentLibraryFile, TorrentLibraryResponse } from '~/types/torrentLink';
import type { LibraryFileFilter } from '~/utils/torrentLink';

const props = defineProps<{ torrent: TorrentDetail }>();
const emit = defineEmits<{ changed: [] }>();

const PAGE = 200;
const POLL_MS = 2000;

const api = useApiTorrentLink();
const perms = useMyPermissions();
const canLink = computed(() => perms.has('torrents:link'));

const data = ref<TorrentLibraryResponse | null>(null);
const loading = ref(true);
const error = ref('');
const message = ref('');
const busy = ref(false);

const filter = ref<LibraryFileFilter>('all');
const text = ref('');
const limit = ref(PAGE);
const selected = ref<Set<number>>(new Set());
const linkTarget = ref<TorrentLibraryFile | null>(null);
const adoptOpen = ref(false);

const files = computed(() => data.value?.files ?? []);
const filtered = computed(() => filterLibraryFiles(files.value, filter.value, text.value));
const shown = computed(() => filtered.value.slice(0, limit.value));
watch([filter, text], () => (limit.value = PAGE));

const active = computed(
    () => linkTaskActive(data.value?.task) || adoptionActive(data.value?.adoption),
);

let timer: ReturnType<typeof setTimeout> | null = null;
let alive = true;

async function load() {
    if (timer) clearTimeout(timer);
    timer = null;
    const wasActive = active.value;
    try {
        data.value = await api.getLibrary(props.torrent.id);
        error.value = '';
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the library links';
    } finally {
        loading.value = false;
    }
    if (!alive) return;
    if (active.value) timer = setTimeout(load, POLL_MS);
    else if (wasActive) emit('changed');
}

onMounted(load);
onBeforeUnmount(() => {
    alive = false;
    if (timer) clearTimeout(timer);
});

async function run(action: () => Promise<unknown>, done: string, failed: string) {
    busy.value = true;
    error.value = '';
    message.value = '';
    try {
        await action();
        message.value = done;
        await load();
    } catch (e) {
        error.value = e instanceof Error ? e.message : failed;
    } finally {
        busy.value = false;
    }
}

const findMatches = (deep: boolean) =>
    run(
        () => api.runLink(props.torrent.id, deep),
        deep ? 'Deep search started' : 'Search started',
        'Failed to start the search',
    );

const linkedOf = (indexes: number[]) => {
    const linked = new Set(files.value.filter((f) => f.scene_id !== null).map((f) => f.index));
    return indexes.filter((i) => linked.has(i));
};

function verify(indexes: number[], level: 'sampled' | 'full') {
    const target = linkedOf(indexes);
    if (!target.length) return;
    run(
        () => api.verifyFiles(props.torrent.id, target, level),
        `Verification of ${target.length} file${target.length === 1 ? '' : 's'} started`,
        'Failed to start the verification',
    );
}

function unlink(indexes: number[]) {
    const target = linkedOf(indexes);
    if (!target.length) return;
    run(
        async () => {
            await api.unlinkFiles(props.torrent.id, target);
            selected.value = toggleIndexes(selected.value, target, false);
            emit('changed');
        },
        `${target.length} file${target.length === 1 ? '' : 's'} unlinked`,
        'Failed to unlink',
    );
}

function onLinked() {
    linkTarget.value = null;
    message.value = 'File linked';
    load();
    emit('changed');
}

function onAdopted() {
    adoptOpen.value = false;
    message.value = 'Adoption applied: qBittorrent is rechecking the files';
    load();
    emit('changed');
}
</script>

<template>
    <div class="glass-panel space-y-3 p-3 sm:p-4">
        <div v-if="loading" class="text-dim py-6 text-center text-xs">Loading...</div>
        <template v-else-if="data">
            <TorrentsLibraryStatus :data="data" />
            <TorrentsLibraryToolbar
                v-model:filter="filter"
                v-model:text="text"
                :summary="data.summary"
                :can-link="canLink"
                :can-adopt="canLink && torrent.live"
                :busy="busy || linkTaskActive(data.task)"
                @find="findMatches"
                @adopt="adoptOpen = true"
            />
            <p v-if="message" class="text-emerald text-[11px]">{{ message }}</p>
            <p v-if="error" class="text-lava text-xs">{{ error }}</p>
            <TorrentsLibrarySelectionBar
                v-if="canLink"
                v-model:selected="selected"
                :filtered="filtered"
                :linked-count="linkedOf([...selected]).length"
                :can-verify="data.has_metainfo"
                :busy="busy || linkTaskActive(data.task)"
                @verify="(level) => verify([...selected], level)"
                @unlink="unlink([...selected])"
            />
            <div class="border-border divide-border divide-y rounded-lg border">
                <TorrentsLibraryFileRow
                    v-for="f in shown"
                    :key="f.index"
                    :file="f"
                    :selectable="canLink"
                    :selected="selected.has(f.index)"
                    :can-link="canLink"
                    :can-verify="data.has_metainfo"
                    :busy="busy || linkTaskActive(data.task)"
                    @toggle="selected = toggleIndexes(selected, [f.index], !selected.has(f.index))"
                    @verify="(level) => verify([f.index], level)"
                    @unlink="unlink([f.index])"
                    @link="linkTarget = f"
                />
                <p v-if="filtered.length === 0" class="text-dim py-6 text-center text-xs">
                    {{ files.length ? 'No file matches the filter' : 'No files' }}
                </p>
            </div>
            <div
                v-if="filtered.length > shown.length"
                class="flex items-center justify-center gap-2 text-[11px]"
            >
                <span class="text-dim">{{ shown.length }} of {{ filtered.length }} shown</span>
                <button
                    type="button"
                    class="border-border text-muted hover:border-lava/30 rounded-md border px-2 py-1
                        hover:text-white"
                    @click="limit += PAGE"
                >
                    Show {{ Math.min(PAGE, filtered.length - shown.length) }} more
                </button>
            </div>
        </template>
        <p v-else-if="error" class="text-lava text-xs">{{ error }}</p>
        <TorrentsLibraryLinkDialog
            :visible="linkTarget !== null"
            :torrent-id="torrent.id"
            :file="linkTarget"
            @close="linkTarget = null"
            @linked="onLinked"
        />
        <TorrentsLibraryAdoptDialog
            :visible="adoptOpen"
            :torrent-id="torrent.id"
            @close="adoptOpen = false"
            @applied="onAdopted"
        />
    </div>
</template>
