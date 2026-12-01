<script setup lang="ts">
// Thumbnails icon of a torrent row (list): shown when the torrent has image files, opens its
// gallery (torrents:preview). The counts come from the shared summary. `link: false` renders
// a plain badge (inside a card that is already a link).
const props = withDefaults(defineProps<{ torrentId: number; link?: boolean }>(), { link: true });

const perms = useMyPermissions();
const summary = useTorrentPreviewSummary();
const count = computed(() => (props.torrentId ? summary.countOf(props.torrentId) : undefined));
const title = computed(() =>
    count.value
        ? `${count.value.images} image${count.value.images === 1 ? '' : 's'} (${count.value.complete} downloaded)`
        : '',
);

onMounted(() => summary.ensure());
</script>

<template>
    <template v-if="perms.has('torrents:preview') && count && count.images > 0">
        <NuxtLink
            v-if="link"
            :to="`/torrents/gallery/${torrentId}`"
            class="text-dim hover:text-lava inline-flex shrink-0 items-center gap-0.5 text-[10px]
                tabular-nums"
            :title="`${title}: open the gallery`"
            :aria-label="`Open the gallery, ${title}`"
            @click.stop
        >
            <Icon name="heroicons:photo" size="12" />
            {{ count.complete }}/{{ count.images }}
        </NuxtLink>
        <span
            v-else
            class="text-dim inline-flex shrink-0 items-center gap-0.5 text-[10px] tabular-nums"
            :title="title"
        >
            <Icon name="heroicons:photo" size="11" />
            {{ count.complete }}/{{ count.images }}
        </span>
    </template>
</template>
