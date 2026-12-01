<script setup lang="ts">
import type PlaylistPlayerStage from '~/components/playlist/player/Stage.vue';
import type { PlaylistDetail } from '~/types/playlist';
import type { PlaylistPlayCommand, PlaylistViewItem } from '~/utils/playlistView';

// Player view of the playlist page (YouTube playlist style): the player with the queue
// alongside (below it on phones and in theater mode). The play order, shuffle, loop and
// auto-advance are the watch page's (usePlaylistPlayer); nothing plays until the user asks
// (a hero button, the player, a queue item), then the next items play on their own.
const props = defineProps<{
    playlist: PlaylistDetail;
    items: PlaylistViewItem[];
    command: PlaylistPlayCommand | null;
}>();

const emit = defineEmits<{ watched: [sceneId: number] }>();

const settingsStore = useSettingsStore();
const pp = usePlaylistPlayer();
const stage = ref<InstanceType<typeof PlaylistPlayerStage> | null>(null);

const autoplay = ref(false);
const startAt = ref<number | null>(null);

// The playlist, and again after each edit (its item arrays are replaced)
watch(
    () => [props.playlist, props.playlist.scenes, props.playlist.markers],
    () => pp.setPlaylist(props.playlist),
    { immediate: true },
);

// The item playing stays the same when the order changes (shuffle on or off)
const keepingCurrent = (change: () => void) => {
    const itemIndex = pp.effectiveOrder.value[pp.currentIndex.value];
    change();
    if (itemIndex !== undefined) {
        const orderIndex = pp.effectiveOrder.value.indexOf(itemIndex);
        if (orderIndex >= 0) pp.goToItem(orderIndex);
    }
};

/** Moves to an order index because the user asked: it plays, from its start. */
const goTo = (move: () => unknown) => {
    const before = pp.currentItem.value?.key;
    startAt.value = null;
    autoplay.value = true;
    move();
    // Already shown (paused, never started): start it
    if (pp.currentItem.value?.key === before) stage.value?.play();
};

const run = (cmd: PlaylistPlayCommand | null) => {
    if (!cmd) return;
    switch (cmd.kind) {
        case 'shuffle':
            goTo(() => pp.shuffle());
            break;
        case 'item':
        case 'resume': {
            const target = cmd.index ?? 0;
            const orderIndex = Math.max(0, pp.effectiveOrder.value.indexOf(target));
            goTo(() => pp.goToItem(orderIndex));
            if (cmd.kind === 'resume') startAt.value = cmd.startAt ?? null;
            break;
        }
        default:
            goTo(() => {
                pp.unshuffle();
                pp.goToItem(0);
            });
    }
};
watch(
    () => props.command?.id,
    () => run(props.command),
    { immediate: true },
);

pp.onNavigate(() => {
    startAt.value = null;
    autoplay.value = true;
});

const onFinished = () => {
    const item = pp.currentItem.value;
    if (item && item.end == null) emit('watched', item.sceneId);
    const next = pp.onSceneEnd();
    if (next) {
        startAt.value = null;
    } else if (item?.end != null && !pp.showCountdown.value) {
        stage.value?.pause();
    }
};

// Played once by the user: the next items start on their own
const onPlaying = (playing: boolean) => {
    if (playing) autoplay.value = true;
};

const toggleShuffle = () =>
    keepingCurrent(() => (pp.isShuffled.value ? pp.unshuffle() : pp.shuffle()));

const current = computed(() => {
    const index = pp.effectiveOrder.value[pp.currentIndex.value];
    return index === undefined ? null : (props.items[index] ?? null);
});

// The item on the full watch page, in this playlist (same order and shuffle)
const watchLink = computed(() => {
    const item = pp.currentItem.value;
    if (!item) return null;
    return {
        path: `/watch/${item.sceneId}`,
        query: playlistItemQuery(
            props.playlist.uuid,
            item,
            pp.currentIndex.value,
            pp.isShuffled.value ? pp.shuffleSeed.value : 0,
        ),
    };
});
</script>

<template>
    <div
        class="grid gap-4"
        :class="settingsStore.theaterMode ? '' : 'lg:grid-cols-[minmax(0,1fr)_minmax(300px,380px)]'"
    >
        <div class="min-w-0 space-y-3">
            <PlaylistPlayerStage
                ref="stage"
                :item="pp.currentItem.value"
                :autoplay="autoplay"
                :start-at="startAt"
                :has-next="pp.hasNext.value"
                :has-previous="pp.hasPrevious.value"
                @finished="onFinished"
                @next="goTo(() => pp.goToNext())"
                @previous="goTo(() => pp.goToPrevious())"
                @playing="onPlaying"
                @progress="pp.saveProgress"
            />

            <!-- The item playing -->
            <div v-if="current" class="flex flex-wrap items-start justify-between gap-3">
                <div class="min-w-0 flex-1">
                    <h2 class="text-sm font-semibold text-white sm:text-base">
                        {{ current.item.title }}
                    </h2>
                    <p class="text-dim mt-0.5 truncate text-xs">
                        <template v-if="current.marker">{{ current.item.subtitle }}</template>
                        <template v-else>
                            {{
                                [current.scene?.studio, (current.scene?.actors ?? []).join(', ')]
                                    .filter(Boolean)
                                    .join(' - ')
                            }}
                        </template>
                    </p>
                </div>
                <div class="flex shrink-0 items-center gap-1.5">
                    <button
                        type="button"
                        class="border-border bg-surface text-dim hover:border-border-hover flex h-8
                            w-8 items-center justify-center rounded-lg border transition-all
                            hover:text-white disabled:opacity-40"
                        :disabled="!pp.hasPrevious.value"
                        title="Previous (Shift+P)"
                        aria-label="Previous"
                        @click="goTo(() => pp.goToPrevious())"
                    >
                        <Icon name="heroicons:backward-solid" size="14" />
                    </button>
                    <button
                        type="button"
                        class="border-border bg-surface text-dim hover:border-border-hover flex h-8
                            w-8 items-center justify-center rounded-lg border transition-all
                            hover:text-white disabled:opacity-40"
                        :disabled="!pp.hasNext.value"
                        title="Next (Shift+N)"
                        aria-label="Next"
                        @click="goTo(() => pp.goToNext())"
                    >
                        <Icon name="heroicons:forward-solid" size="14" />
                    </button>
                    <NuxtLink
                        v-if="watchLink"
                        :to="watchLink"
                        class="border-border bg-surface text-dim hover:border-border-hover flex h-8
                            items-center gap-1.5 rounded-lg border px-3 text-xs font-medium
                            transition-all hover:text-white"
                        title="Open on the watch page, in this playlist"
                    >
                        <Icon name="heroicons:arrow-top-right-on-square" size="14" />
                        <span class="hidden sm:inline">Watch page</span>
                    </NuxtLink>
                </div>
            </div>
        </div>

        <PlaylistPlayerQueue
            class="max-h-[60vh] lg:max-h-[min(78vh,760px)]"
            :class="
                settingsStore.theaterMode ? '' : 'lg:sticky lg:top-[calc(var(--app-header-h)+1rem)]'
            "
            :name="playlist.name"
            :items="items"
            :order="pp.effectiveOrder.value"
            :current-index="pp.currentIndex.value"
            :is-shuffled="pp.isShuffled.value"
            :loop="pp.loop.value"
            @select="(i: number) => goTo(() => pp.goToItem(i))"
            @toggle-shuffle="toggleShuffle"
            @toggle-loop="pp.loop.value = !pp.loop.value"
        />

        <WatchPlaylistAutoAdvance
            :visible="pp.showCountdown.value"
            :next-item="pp.nextItem.value"
            :countdown-remaining="pp.countdownRemaining.value"
            @play-now="goTo(() => pp.goToNext())"
            @cancel="pp.cancelCountdown()"
        />
    </div>
</template>
