<script setup lang="ts">
// One folder of the gallery: header (kind, path, counts, the video it is about) and a grid of
// the images (resized, lazily loaded; placeholders with the progress for the others). Long
// folders show their first images, then "Show all".
import type { TorrentPreviewFolder } from '~/types/torrentPreview';

const props = defineProps<{
    torrentId: number;
    folder: TorrentPreviewFolder;
    videoNames: Map<number, string>;
    selected: Set<number>;
    canSelect: boolean;
}>();

defineEmits<{ open: [imageIndex: number]; 'toggle-videos': [indexes: number[]] }>();

const PAGE = 48;
const expanded = ref(false);
const collapsed = ref(false);
const shown = computed(() =>
    expanded.value ? props.folder.images : props.folder.images.slice(0, PAGE),
);
const videos = computed(() => videosOfImages(props.folder.images));
const allSelected = computed(
    () => videos.value.length > 0 && videos.value.every((i) => props.selected.has(i)),
);
const videoLabel = computed(() => {
    if (props.folder.video_index !== undefined) {
        return props.videoNames.get(props.folder.video_index) ?? 'its video';
    }
    return `${videos.value.length} matching video${videos.value.length === 1 ? '' : 's'}`;
});
</script>

<template>
    <section class="glass-panel p-3 sm:p-4">
        <header class="mb-2.5 flex flex-wrap items-center gap-2 text-xs">
            <button
                type="button"
                class="flex min-w-0 items-center gap-1.5 text-left text-white"
                :aria-expanded="!collapsed"
                @click="collapsed = !collapsed"
            >
                <Icon
                    :name="collapsed ? 'heroicons:chevron-right' : 'heroicons:chevron-down'"
                    size="12"
                    class="text-dim shrink-0"
                />
                <span class="font-semibold">{{ FOLDER_KIND_LABELS[folder.kind] }}</span>
                <span class="text-dim truncate">{{ folder.path || '(top folder)' }}</span>
            </button>
            <span class="text-dim text-[11px] tabular-nums">
                {{ folder.complete }}/{{ folder.images.length }}
            </span>
            <button
                v-if="canSelect && videos.length"
                type="button"
                class="ml-auto flex items-center gap-1 rounded-md border px-2 py-0.5 text-[11px]
                    transition-colors"
                :class="
                    allSelected
                        ? 'border-emerald/40 bg-emerald/10 text-emerald'
                        : 'border-border text-dim hover:text-white'
                "
                :title="`Tick ${videoLabel} for download`"
                @click="$emit('toggle-videos', videos)"
            >
                <Icon :name="allSelected ? 'heroicons:check' : 'heroicons:film'" size="12" />
                {{ allSelected ? 'Selected' : 'Select' }} {{ videoLabel }}
            </button>
        </header>
        <div
            v-if="!collapsed"
            class="grid grid-cols-3 gap-1.5 sm:grid-cols-4 md:grid-cols-6 xl:grid-cols-8"
        >
            <template v-for="img in shown" :key="img.index">
                <button
                    v-if="img.complete"
                    type="button"
                    class="group border-border bg-void/60 hover:border-lava/50 relative
                        aspect-square overflow-hidden rounded-md border"
                    :title="img.name"
                    @click="$emit('open', img.index)"
                >
                    <img
                        :src="torrentImageUrl(torrentId, img.index)"
                        :alt="img.name"
                        loading="lazy"
                        decoding="async"
                        class="h-full w-full object-cover transition-transform
                            group-hover:scale-105"
                    />
                    <span
                        v-if="img.video_index !== undefined && selected.has(img.video_index)"
                        class="bg-emerald/90 absolute top-1 right-1 rounded-full p-0.5 text-white"
                        title="Its video is selected"
                    >
                        <Icon name="heroicons:check" size="10" />
                    </span>
                </button>
                <div
                    v-else
                    class="border-border bg-void/40 text-dim flex aspect-square flex-col
                        items-center justify-center gap-1 rounded-md border border-dashed
                        text-[10px]"
                    :title="img.name"
                >
                    <Icon name="heroicons:photo" size="16" class="opacity-40" />
                    <span class="tabular-nums">
                        {{
                            img.priority > 0
                                ? `${Math.floor(img.progress * 100)}%`
                                : 'Not downloaded'
                        }}
                    </span>
                </div>
            </template>
        </div>
        <button
            v-if="!collapsed && !expanded && folder.images.length > PAGE"
            type="button"
            class="text-dim mt-2 text-[11px] hover:text-white"
            @click="expanded = true"
        >
            Show all {{ folder.images.length }} images
        </button>
    </section>
</template>
