<script setup lang="ts">
// Details drawer of a tracker torrent: pictures, facts, tags, the full description (plain text),
// files, "Open on tracker", "Refresh from tracker" and Add (docs/TRACKER_INDEX.md).
import type { TrackerTorrent, TrackerTorrentDetail } from '~/types/trackerIndex';

const props = defineProps<{ torrent: TrackerTorrent | null }>();
const emit = defineEmits<{ close: []; tag: [tag: string] }>();

const api = useApiTrackerIndex();
const detail = ref<TrackerTorrentDetail | null>(null);
const loading = ref(false);
const refreshing = ref(false);
const error = ref('');
let seq = 0;

/** What is shown: the detail once loaded, the list row meanwhile. */
const shown = computed<TrackerTorrent | null>(() =>
    detail.value && detail.value.key === props.torrent?.key ? detail.value : props.torrent,
);

async function load(refresh = false) {
    const t = props.torrent;
    if (!t) return;
    const id = ++seq;
    if (refresh) refreshing.value = true;
    else loading.value = true;
    error.value = '';
    try {
        const d = await api.details(t.tracker, t.external_id, refresh);
        if (id === seq) detail.value = d;
    } catch (e) {
        if (id === seq) error.value = trackerApiErrorText(e, 'Failed to load the details');
    } finally {
        if (id === seq) {
            loading.value = false;
            refreshing.value = false;
        }
    }
}

watch(
    () => props.torrent?.key,
    (key) => {
        detail.value = null;
        if (key) load();
    },
);

const onKey = (e: KeyboardEvent) => {
    if (e.key === 'Escape' && props.torrent && !document.querySelector('[data-tix-lightbox]')) {
        emit('close');
    }
};
onMounted(() => window.addEventListener('keydown', onKey));
onBeforeUnmount(() => window.removeEventListener('keydown', onKey));
</script>

<template>
    <Teleport to="body">
        <Transition
            enter-active-class="transition-opacity duration-150"
            enter-from-class="opacity-0"
            leave-active-class="transition-opacity duration-150"
            leave-to-class="opacity-0"
        >
            <div
                v-if="shown"
                class="fixed inset-x-0 top-0 bottom-[var(--app-bottom-nav-h)] z-50 bg-black/50
                    backdrop-blur-sm"
                @click.self="emit('close')"
            >
                <aside
                    class="bg-panel/95 absolute inset-y-0 right-0 flex w-full max-w-2xl flex-col
                        border-l border-white/10 shadow-2xl backdrop-blur-xl"
                    role="dialog"
                    aria-modal="true"
                    :aria-label="shown.title"
                >
                    <header
                        class="flex items-start justify-between gap-3 border-b border-white/8 p-4"
                    >
                        <div class="min-w-0">
                            <h3 class="text-sm font-semibold break-words text-white">
                                {{ shown.title }}
                            </h3>
                            <p class="text-dim mt-1 text-[11px]">
                                {{ shown.tracker_name || shown.tracker }}
                                <template v-if="shown.category_name || shown.category">
                                    ·
                                    {{
                                        [
                                            shown.category_name || shown.category,
                                            ...(shown.subcategories ?? []),
                                        ].join(' / ')
                                    }}
                                </template>
                            </p>
                        </div>
                        <button
                            class="text-dim rounded p-1 transition-colors hover:bg-white/5
                                hover:text-white"
                            aria-label="Close"
                            @click="emit('close')"
                        >
                            <Icon name="heroicons:x-mark" size="16" />
                        </button>
                    </header>

                    <div class="flex-1 space-y-4 overflow-y-auto p-4">
                        <TorrentsIndexerDrawerActions
                            :torrent="shown"
                            :refreshing="refreshing"
                            @refresh="load(true)"
                        />
                        <div
                            v-if="error"
                            class="border-lava/20 bg-lava/5 text-lava rounded-lg border px-3 py-2
                                text-xs"
                        >
                            {{ error }}
                        </div>
                        <div v-if="loading" class="text-dim flex items-center gap-2 text-xs">
                            <Icon name="svg-spinners:90-ring-with-bg" size="13" />
                            Loading the details...
                        </div>
                        <TorrentsIndexerDrawerGallery :images="shown.images ?? []" />
                        <TorrentsIndexerDrawerFacts :torrent="shown" :detail="detail" />
                        <div v-if="shown.tags?.length" class="flex flex-wrap gap-1">
                            <button
                                v-for="tag in shown.tags"
                                :key="tag"
                                type="button"
                                class="border-border text-muted hover:border-lava/40 hover:text-lava
                                    rounded-full border px-2 py-px text-[11px]"
                                :title="`Only torrents tagged ${tag}`"
                                @click="emit('tag', tag)"
                            >
                                {{ tag }}
                            </button>
                        </div>
                        <p v-else-if="!shown.tags_known" class="text-dim text-[11px]">
                            Tags are read with the details of the torrent.
                        </p>
                        <p
                            v-if="shown.description"
                            class="border-border bg-surface/60 rounded-lg border p-3 text-xs
                                leading-relaxed break-words whitespace-pre-line text-white/80"
                        >
                            {{ shown.description }}
                        </p>
                        <TorrentsIndexerDrawerFiles
                            :key="shown.key"
                            :torrent="shown"
                            :detail="detail"
                        />
                    </div>
                </aside>
            </div>
        </Transition>
    </Teleport>
</template>
