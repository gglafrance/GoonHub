<script setup lang="ts">
// State of the images first session of a torrent: progress of the images, "Fetch previews"
// (download only the images, the other files keep their priority) and "Done previewing"
// (the priorities before the preview come back, or the Add dialog selection is applied).
import type { TorrentPreviewView } from '~/types/torrentPreview';

const props = defineProps<{
    view: TorrentPreviewView;
    busy: boolean;
    live: boolean;
    canStart: boolean;
}>();

defineEmits<{ fetch: []; done: [] }>();

const { formatSize } = useFormatter();
const images = computed(() => props.view.images);
const pct = computed(() =>
    images.value.size
        ? Math.floor(((images.value.done ?? 0) / images.value.size) * 100)
        : images.value.total
          ? Math.floor((images.value.complete / images.value.total) * 100)
          : 0,
);
const missing = computed(() => images.value.total - images.value.complete);
</script>

<template>
    <div class="glass-panel flex flex-wrap items-center gap-x-4 gap-y-2 p-4">
        <div class="min-w-0 flex-1">
            <div class="flex items-center gap-2 text-xs text-white">
                <Icon name="heroicons:photo" size="14" class="text-lava" />
                <span v-if="images.total === 0">No image in this torrent</span>
                <span v-else>
                    {{ images.complete }} / {{ images.total }} image{{
                        images.total === 1 ? '' : 's'
                    }}
                    downloaded
                    <span v-if="images.size !== undefined" class="text-dim">
                        ({{ formatSize(images.done ?? 0) }} of {{ formatSize(images.size) }})
                    </span>
                </span>
                <span
                    v-if="view.session.active"
                    class="border-lava/30 bg-lava/10 text-lava rounded-full border px-2 py-px
                        text-[10px]"
                >
                    Previewing{{ view.session.mode === 'add' ? ' (added images first)' : '' }}
                </span>
            </div>
            <div
                v-if="view.session.active && images.total > 0"
                class="bg-border mt-2 h-1.5 max-w-md overflow-hidden rounded-full"
            >
                <span
                    class="block h-full rounded-full transition-all"
                    :class="pct >= 100 ? 'bg-emerald' : 'bg-lava'"
                    :style="{ width: `${pct}%` }"
                />
            </div>
            <p v-if="view.session.active" class="text-dim mt-1.5 text-[11px]">
                Only the images are downloading. Tick the videos you want below, then finish the
                preview: "Done previewing" without a selection restores the previous priorities{{
                    view.session.mode === 'add' ? ' (your choice in the Add dialog)' : ''
                }}.
            </p>
            <p v-else-if="!live" class="text-dim mt-1 text-[11px]">
                The torrent is not in qBittorrent: only the images already on disk are shown.
            </p>
        </div>
        <button
            v-if="!view.session.active && canStart && live && missing > 0"
            type="button"
            class="border-lava/40 text-lava hover:bg-lava/10 flex items-center gap-1.5 rounded-lg
                border px-3 py-1.5 text-xs font-semibold disabled:opacity-40"
            :disabled="busy"
            title="Download only the images now; the other files keep their priority"
            @click="$emit('fetch')"
        >
            <Icon name="heroicons:arrow-down-tray" size="13" />
            Fetch previews ({{ missing }})
        </button>
        <button
            v-if="view.session.active"
            type="button"
            class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1.5 text-xs font-semibold
                text-white disabled:opacity-40"
            :disabled="busy"
            @click="$emit('done')"
        >
            Done previewing
        </button>
    </div>
</template>
