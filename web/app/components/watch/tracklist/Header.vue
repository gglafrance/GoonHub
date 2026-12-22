<script setup lang="ts">
import type { Tracklist } from '~/types/tracklist';
import type { WatchPageData } from '~/composables/useWatchPageData';
import { WATCH_PAGE_DATA_KEY } from '~/composables/useWatchPageData';

// How much of the compilation is identified, and what can be made from it
const props = defineProps<{ list: Tracklist }>();
const emit = defineEmits<{ report: [text: string, failed?: boolean] }>();

const perms = useMyPermissions();
const watchPageData = inject<WatchPageData | undefined>(WATCH_PAGE_DATA_KEY, undefined);
const { createMarkers, createPlaylist } = useApiTracklist();
const { formatDuration } = useFormatter();
const busy = ref(false);

const share = computed(() => {
    const total = watchPageData?.scene.value?.duration ?? 0;
    return total > 0 ? Math.min(100, Math.round((props.list.covered_seconds / total) * 100)) : 0;
});

const sources = computed(() => tracklistSources(props.list));

const run = async (action: () => Promise<string>) => {
    busy.value = true;
    try {
        emit('report', await action());
    } catch (e: unknown) {
        emit('report', e instanceof Error ? e.message : 'Request failed', true);
    } finally {
        busy.value = false;
    }
};

const addMarkers = () =>
    run(async () => {
        const res = await createMarkers(props.list.scene_id);
        await watchPageData?.refreshMarkers();
        return markersResultText(res);
    });

const playlist = ref<{ uuid: string; name: string } | null>(null);
const addPlaylist = () =>
    run(async () => {
        playlist.value = await createPlaylist(props.list.scene_id);
        return 'Private playlist created';
    });
</script>

<template>
    <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
            <span class="font-medium text-white">{{ tracklistCoverage(list) }}</span>
            <span
                class="text-dim ml-2"
                :title="`${formatDuration(Math.round(list.covered_seconds))} of the video. An unidentified passage counts as one part and may hold several`"
            >
                {{ share }}% of the video, from {{ sources.toLocaleString() }}
                {{ sources === 1 ? 'other' : 'others' }}
            </span>
        </div>
        <div class="flex flex-wrap items-center gap-2">
            <NuxtLink
                v-if="playlist"
                :to="`/playlists/${playlist.uuid}`"
                class="text-lava hover:text-white"
            >
                Open the playlist
            </NuxtLink>
            <button
                v-if="perms.has('markers:create')"
                :disabled="busy"
                class="border-border text-dim hover:border-border-hover inline-flex items-center
                    gap-1 rounded-lg border px-2 py-1 transition-colors hover:text-white
                    disabled:opacity-50"
                title="Add a marker of yours on every identified part"
                @click="addMarkers"
            >
                <Icon name="heroicons:bookmark" size="12" />
                Create markers
            </button>
            <button
                v-if="perms.has('playlists:create')"
                :disabled="busy"
                class="border-border text-dim hover:border-border-hover inline-flex items-center
                    gap-1 rounded-lg border px-2 py-1 transition-colors hover:text-white
                    disabled:opacity-50"
                title="Make a private playlist of the original videos, in order"
                @click="addPlaylist"
            >
                <Icon name="heroicons:queue-list" size="12" />
                Create playlist
            </button>
        </div>
    </div>
</template>
