<script setup lang="ts">
// The videos of a torrent in the Previews tab: tick the ones to download, peek at the others
// (their beginning is downloaded and a few frames extracted), the frames of the ready peeks,
// and "Discard peek data" (deletes the partial file, confirmed).
import type { TorrentPreviewVideo } from '~/types/torrentPreview';

const props = defineProps<{
    torrentId: number;
    videos: TorrentPreviewVideo[];
    selected: Set<number>;
    canSelect: boolean;
    busy: boolean;
    live: boolean;
}>();

const emit = defineEmits<{
    'update:selected': [value: Set<number>];
    peek: [index: number];
    cancel: [index: number];
    discard: [index: number];
}>();

const { formatSize } = useFormatter();
const discarding = ref<TorrentPreviewVideo | null>(null);

function toggle(index: number) {
    if (props.canSelect) emit('update:selected', togglePreviewIndexes(props.selected, [index]));
}

function confirmDiscard() {
    if (discarding.value) emit('discard', discarding.value.index);
    discarding.value = null;
}

const name = (p: string) => p.slice(p.lastIndexOf('/') + 1);
</script>

<template>
    <section v-if="videos.length" class="glass-panel p-3 sm:p-4">
        <h3 class="mb-2 flex items-center gap-1.5 text-xs font-semibold text-white">
            <Icon name="heroicons:film" size="13" class="text-lava" />
            Videos
            <span class="text-dim font-normal">({{ videos.length }})</span>
        </h3>
        <ul class="divide-border/60 divide-y">
            <li v-for="v in videos" :key="v.index" class="py-2">
                <div class="flex flex-wrap items-center gap-2 text-xs">
                    <input
                        v-if="canSelect"
                        type="checkbox"
                        class="accent-lava h-3.5 w-3.5 shrink-0"
                        :checked="selected.has(v.index)"
                        :aria-label="`Download ${name(v.path)}`"
                        @change="toggle(v.index)"
                    />
                    <span class="min-w-0 flex-1 truncate text-white" :title="v.path">
                        {{ name(v.path) }}
                    </span>
                    <span v-if="v.image_count" class="text-dim text-[10px]">
                        {{ v.image_count }} image{{ v.image_count === 1 ? '' : 's' }}
                    </span>
                    <span v-if="v.size !== undefined" class="text-dim text-[10px] tabular-nums">
                        {{ formatSize(v.size) }}
                    </span>
                    <span class="text-dim w-10 text-right text-[10px] tabular-nums">
                        {{ Math.floor(v.progress * 100) }}%
                    </span>
                    <NuxtLink
                        v-if="v.scene_id"
                        :to="`/watch/${v.scene_id}`"
                        class="text-emerald text-[10px] hover:underline"
                    >
                        Scene
                    </NuxtLink>
                    <span
                        v-if="v.peek"
                        class="rounded-full border px-1.5 py-px text-[10px]"
                        :class="annotationToneClasses(peekTone(v.peek.status))"
                        :title="v.peek.error"
                    >
                        {{ peekLabel(v.peek) }}
                    </span>
                    <button
                        v-if="live && v.progress < 1 && !peekRunning(v.peek)"
                        type="button"
                        class="border-border text-dim rounded-md border px-2 py-0.5 text-[11px]
                            hover:text-white disabled:opacity-40"
                        :disabled="busy"
                        title="Download the beginning of the video and extract a few frames"
                        @click="emit('peek', v.index)"
                    >
                        {{ v.peek ? 'Peek again' : 'Peek' }}
                    </button>
                    <button
                        v-if="v.peek"
                        type="button"
                        class="text-dim text-[11px] hover:text-white disabled:opacity-40"
                        :disabled="busy"
                        :title="
                            peekRunning(v.peek)
                                ? 'Stop the peek (the priority of the file is set back)'
                                : 'Forget the frames (the data on disk is kept)'
                        "
                        @click="emit('cancel', v.index)"
                    >
                        {{ peekRunning(v.peek) ? 'Cancel' : 'Clear' }}
                    </button>
                    <button
                        v-if="v.discardable"
                        type="button"
                        class="text-lava/80 hover:text-lava text-[11px] disabled:opacity-40"
                        :disabled="busy"
                        @click="discarding = v"
                    >
                        Discard peek data
                    </button>
                </div>
                <p
                    v-if="v.peek?.status === 'failed' && v.peek.error"
                    class="text-lava mt-1 text-[11px]"
                >
                    {{ v.peek.error }}
                </p>
                <TorrentsPreviewPeekStrip
                    v-if="v.peek?.status === 'ready' && v.peek.frames > 0"
                    class="mt-2"
                    :torrent-id="torrentId"
                    :index="v.index"
                    :peek="v.peek"
                />
            </li>
        </ul>
        <UiConfirmModal
            :visible="discarding !== null"
            title="Discard peek data"
            confirm-label="Delete the partial file"
            icon="heroicons:trash"
            @close="discarding = null"
            @confirm="confirmDiscard"
        >
            <p class="text-dim text-xs">
                This deletes the partially downloaded file
                <span class="break-all text-white">{{ discarding?.path }}</span>
                from disk (only the data the peek downloaded: the file is not selected and not
                complete). qBittorrent then rechecks the torrent. Nothing else is deleted.
            </p>
        </UiConfirmModal>
    </section>
</template>
