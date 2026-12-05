<script setup lang="ts">
// Gallery of the images of a torrent: one section per folder (contact sheets and thumbnails
// first), the downloaded images as resized thumbnails, a lightbox to browse them. When an image
// or a folder is about a video (names), its video can be ticked from here.
import type { TorrentPreviewFolder, TorrentPreviewVideo } from '~/types/torrentPreview';

const props = defineProps<{
    torrentId: number;
    folders: TorrentPreviewFolder[];
    videos: TorrentPreviewVideo[];
    selected: Set<number>;
    canSelect: boolean;
}>();

const emit = defineEmits<{ 'update:selected': [value: Set<number>] }>();

const entries = computed(() => galleryEntries(props.folders));
const position = ref<number | null>(null);
const videoNames = computed(
    () => new Map(props.videos.map((v) => [v.index, v.path.slice(v.path.lastIndexOf('/') + 1)])),
);

function open(imageIndex: number) {
    const pos = entries.value.findIndex((e) => e.image.index === imageIndex);
    if (pos >= 0) position.value = pos;
}

function toggleVideos(indexes: number[]) {
    if (!props.canSelect || !indexes.length) return;
    emit('update:selected', togglePreviewIndexes(props.selected, indexes));
}
</script>

<template>
    <div v-if="folders.length" class="space-y-3">
        <TorrentsPreviewGalleryFolder
            v-for="folder in folders"
            :key="folder.path"
            :torrent-id="torrentId"
            :folder="folder"
            :video-names="videoNames"
            :selected="selected"
            :can-select="canSelect"
            @open="open"
            @toggle-videos="toggleVideos"
        />
        <TorrentsPreviewLightbox
            v-if="position !== null && entries.length"
            v-model:position="position"
            :torrent-id="torrentId"
            :entries="entries"
            :video-names="videoNames"
            :selected="selected"
            :can-select="canSelect"
            @close="position = null"
            @toggle-videos="toggleVideos"
        />
    </div>
</template>
