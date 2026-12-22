<script setup lang="ts">
import type { VttCue } from '~/composables/useVttParser';
import type { Marker } from '~/types/marker';
import type { PlaylistQueueItem } from '~/utils/playlistQueue';
import type { MiniPlayerQueue } from '~/utils/miniPlayer';
import type ScenePlayer from '~/components/ScenePlayer.vue';
import type MosaicAddMenu from '~/components/mosaic/AddMenu.vue';
import type { MosaicAddChoice } from '~/utils/mosaicCollections';
import { WATCH_PAGE_DATA_KEY } from '~/composables/useWatchPageData';

const route = useRoute();
const router = useRouter();
const settingsStore = useSettingsStore();
const perms = useMyPermissions();
// "Watch together" (Goon2gether): start a lobby with this scene or add it to one
const showTogether = ref(false);

const sceneId = computed(() => parseInt(route.params.id as string));

// Playlist mode
const playlistUuid = computed(() => route.query.playlist as string | undefined);
const playlistPos = computed(() => {
    const pos = route.query.pos;
    return pos ? parseInt(pos as string, 10) : 0;
});
const playlistShuffleSeed = computed(() => {
    const s = route.query.shuffle as string | undefined;
    return s ? parseInt(s, 10) : 0;
});
// Watch later mode (?queue=watch-later, docs/WATCH_LATER.md): the queue plays like a playlist
const isWatchLaterMode = computed(() => isWatchLaterQuery(route.query));
// Expedition mode (?queue=expedition, docs/LIBRARY_MAP.md): scenes drawn in the dark part of the
// library, then what they uncovered
const isExpeditionMode = computed(() => isExpeditionQuery(route.query));
const isPlaylistMode = computed(
    () => !!playlistUuid.value || isWatchLaterMode.value || isExpeditionMode.value,
);
const playlistPlayer = usePlaylistPlayer();
const watchLater = useWatchLaterStore();

// Centralized data loading with priority tiers
const watchPageData = useWatchPageData(sceneId);
const { scene, markers, resumePosition, loading, error, refreshMarkers } = watchPageData;

// Provide the entire data object to child components
provide(WATCH_PAGE_DATA_KEY, watchPageData);

// Legacy provides for backwards compatibility during migration
provide('watchScene', scene);
provide('refreshMarkers', refreshMarkers);

const pageTitle = computed(() => scene.value?.title || 'Watch');
useHead({ title: pageTitle });

// Dynamic OG metadata
watch(
    scene,
    (s) => {
        if (s) {
            useSeoMeta({
                title: s.title,
                ogTitle: s.title,
                description: s.description || `Watch ${s.title} on GoonHub`,
                ogDescription: s.description || `Watch ${s.title} on GoonHub`,
                ogImage: s.thumbnail_path ? `/thumbnails/${s.id}?size=lg` : undefined,
                ogType: 'video.other',
            });
        }
    },
    { immediate: true },
);

const playerError = ref<unknown>(null);
const playerRef = ref<InstanceType<typeof ScenePlayer> | null>(null);
const showResumePrompt = ref(false);
const startTime = ref(0);
// Marker range to loop, from the ?t=&end= query (links from the markers pages)
const markerLoopRange = ref<{ start: number; end: number } | null>(null);

const parseQueryLoopRange = (): { start: number; end: number } | null => {
    const start = parseInt(route.query.t as string, 10);
    const end = parseInt(route.query.end as string, 10);
    if (isNaN(start) || isNaN(end) || start < 0 || end <= start) return null;
    return { start, end };
};
const forceAutoplay = ref(false);

const thumbnailVersion = ref(0);
const detailsRefreshKey = ref(0);

// Quick marker dialog (M) open: the player shortcuts are off while its inputs are typed in
const quickMarkerOpen = ref(false);

// "Add to mosaic" (docs/MOSAIC.md): the A-B loop of the player when both points are set (a
// range tile), else the whole video
const mosaicMenu = ref<InstanceType<typeof MosaicAddMenu> | null>(null);
const abLoopRange = computed(() => {
    const ab = playerRef.value?.abLoop;
    if (!scene.value || !ab) return null;
    return abLoopSource(scene.value.id, ab.pointA.value, ab.pointB.value, scene.value.duration);
});
const mosaicChoices = computed<MosaicAddChoice[]>(() => {
    if (!scene.value) return [];
    const whole: MosaicAddChoice = {
        label: 'Whole video',
        sources: sceneSources([scene.value.id]),
    };
    const ab = abLoopRange.value;
    if (!ab || ab.kind !== 'range') return [whole];
    return [{ label: `A-B ${formatMosaicRange(ab.start, ab.end)}`, sources: [ab] }, whole];
});
const openMosaicMenu = () => {
    // the menu is outside the player: leave its fullscreen first
    if (document.fullscreenElement) void document.exitFullscreen().catch(() => {});
    void mosaicMenu.value?.open();
};

// Keyboard shortcuts for scene player
useScenePlayerShortcuts({
    player: computed(() => playerRef.value?.player ?? null),
    scene: scene,
    onTheaterModeToggle: () => settingsStore.toggleTheaterMode(),
    onABLoopToggle: () => playerRef.value?.abLoop?.toggle(),
    onWatchLaterToggle: () => {
        if (scene.value && watchLater.canUse)
            watchLater.toggleScene(scene.value.id).catch(() => {});
    },
    onAddToMosaic: openMosaicMenu,
    suspended: quickMarkerOpen,
    onNext: () => {
        if (isPlaylistMode.value) handlePlaylistNext();
    },
    onPrevious: () => {
        if (isPlaylistMode.value) handlePlaylistPrevious();
    },
});

const isProcessing = computed(() => scene.value?.processing_status === 'pending');
const hasProcessingError = computed(() => (scene.value ? hasSceneError(scene.value) : false));
const isCorrupted = computed(() => (scene.value ? isSceneCorrupted(scene.value) : false));
const isPortrait = computed(() => {
    return scene.value?.width && scene.value?.height && scene.value.height > scene.value.width;
});

const playerAspectRatio = computed(() => {
    if (scene.value?.width && scene.value?.height) {
        return `${scene.value.width} / ${scene.value.height}`;
    }
    return '16 / 9';
});

const streamUrl = computed(() => {
    if (!scene.value) return '';
    return `/api/v1/scenes/${scene.value.id}/stream`;
});

// On-the-fly conversion of the formats browsers can't play
const transcodeUrl = computed(() => {
    if (!scene.value) return '';
    return `/api/v1/scenes/${scene.value.id}/transcode`;
});

const posterUrl = computed(() => {
    if (!scene.value || !scene.value.thumbnail_path) return '';
    const base = `/thumbnails/${scene.value.id}?size=lg`;
    const v =
        thumbnailVersion.value ||
        (scene.value.updated_at ? new Date(scene.value.updated_at).getTime() : 0);
    return v ? `${base}&v=${v}` : base;
});

// Ambient glow effect
// Shallow: replaced as a whole when the player loads the cues
const playerVttCues = shallowRef<VttCue[]>([]);
const isScenePlaying = ref(false);
// Account setting: off, the glow does not run at all and its layers are not rendered
const ambientGlow = computed(() => settingsStore.ambientGlow);
const { glowLayers } = useAmbientGlow(
    playerRef,
    playerVttCues,
    posterUrl,
    isScenePlaying,
    ambientGlow,
);

// Sync vttCues when they become available (loaded asynchronously by ScenePlayer)
watch(
    () => playerRef.value?.vttCues,
    (cues) => {
        if (cues && cues.length > 0) {
            playerVttCues.value = cues;
        }
    },
    { immediate: true },
);

// Handle resume prompt based on centralized data
watch(
    resumePosition,
    (position) => {
        // Only show prompt if we have a position and no timestamp query param
        if (position > 0 && !route.query.t) {
            showResumePrompt.value = true;
        }
    },
    { immediate: true },
);

// Load data on mount and when scene ID changes
async function loadPage() {
    // Reset UI state
    showResumePrompt.value = false;
    startTime.value = 0;
    forceAutoplay.value = false;
    markerLoopRange.value = null;

    // Load all data via centralized composable
    await watchPageData.refreshAll();

    // Load playlist data if in playlist mode
    if (playlistUuid.value && !playlistPlayer.playlist.value) {
        await playlistPlayer.loadPlaylist(playlistUuid.value, playlistPos.value);
        if (playlistShuffleSeed.value) {
            playlistPlayer.shuffleWithSeed(playlistShuffleSeed.value, playlistPos.value);
        }
    } else if (
        isWatchLaterMode.value &&
        playlistPlayer.header.value?.to !== WATCH_LATER_HEADER.to
    ) {
        await loadWatchLaterQueue();
    } else if (isExpeditionMode.value && playlistPlayer.header.value?.to !== EXPEDITION_PATH) {
        loadExpeditionQueue();
    }

    // Check for timestamp query parameter (e.g., ?t=120)
    const queryTime = route.query.t;
    if (queryTime) {
        const timestamp = parseInt(queryTime as string, 10);
        if (!isNaN(timestamp) && timestamp >= 0) {
            startTime.value = timestamp;
            forceAutoplay.value = true;
            showResumePrompt.value = false;
            markerLoopRange.value = parseQueryLoopRange();
        }
    }
}

// The Watch later queue, loaded once when its play mode opens (items watched meanwhile stay in
// the play order until the page is left)
async function loadWatchLaterQueue() {
    try {
        const list = await useApiWatchLater().fetchWatchLater();
        playlistPlayer.loadQueue(
            { header: WATCH_LATER_HEADER, items: watchLaterQueueItems(list.items) },
            playlistPos.value,
        );
        if (playlistShuffleSeed.value) {
            playlistPlayer.shuffleWithSeed(playlistShuffleSeed.value, playlistPos.value);
        }
    } catch {
        // the scene still plays, without the queue panels
    }
}

// The expedition kept in this browser (without it, the scene plays on its own)
function loadExpeditionQueue() {
    const expedition = useExpedition().load();
    if (!expedition) return;
    playlistPlayer.loadQueue(
        { header: expeditionHeader(expedition), items: expedition.items },
        playlistPos.value,
    );
    if (playlistShuffleSeed.value) {
        playlistPlayer.shuffleWithSeed(playlistShuffleSeed.value, playlistPos.value);
    }
}

// Playlist navigation helpers: a scene plays from its start, a marker from its start time
const playlistItemRoute = (entry: PlaylistQueueItem, index: number) => {
    const seed = playlistPlayer.shuffleSeed.value;
    let query: Record<string, string>;
    if (playlistUuid.value) query = playlistItemQuery(playlistUuid.value, entry, index, seed);
    else if (isWatchLaterMode.value) query = watchLaterItemQuery(entry, index, seed);
    else if (isExpeditionMode.value) query = expeditionItemQuery(index, seed);
    else return null;
    return { path: `/watch/${entry.sceneId}`, query };
};

const navigateToPlaylistScene = (entry: PlaylistQueueItem | null, index: number) => {
    if (!entry) return;
    const to = playlistItemRoute(entry, index);
    if (to) router.push(to);
};

// What the mini-player shows of the queue when the page is left while playing: the next item
// (opened on this page) and the end of the marker range played
const miniPlayerQueue = computed<MiniPlayerQueue | null>(() => {
    const header = playlistPlayer.header.value;
    if (!isPlaylistMode.value || !header) return null;
    const nextItem = playlistPlayer.nextItem.value;
    const nextIndex = playlistPlayer.nextIndex.value;
    const nextRoute =
        nextItem && nextIndex !== null ? playlistItemRoute(nextItem, nextIndex) : null;
    return {
        name: header.name,
        next: nextItem && nextRoute ? { title: nextItem.title, to: nextRoute } : null,
        rangeEnd: playlistPlayer.currentItem.value?.end ?? null,
    };
});

// Minimize: back to the previous page with the video going on in the mini-player
const minimize = () => {
    useMiniPlayerStore().requestMinimize();
    goBack();
};

// A queued marker played to its end leaves Watch later (or is marked watched, user setting);
// queued scenes are handled by the server when their watch completes
const finishWatchLaterMarker = () => {
    const item = playlistPlayer.currentItem.value;
    if (!isWatchLaterMode.value || !item?.markerId) return;
    useApiWatchLater()
        .markWatchLaterMarkerWatched(item.markerId)
        .catch(() => {});
};

// Register callback for countdown-triggered navigation
playlistPlayer.onNavigate((entry, index) => {
    navigateToPlaylistScene(entry, index);
});

// End of the current item: the next one, or (manual advance, end of the playlist) a stop
const advancePlaylist = () => {
    const next = playlistPlayer.onSceneEnd();
    if (next) {
        navigateToPlaylistScene(next, playlistPlayer.currentIndex.value);
    } else if (
        playlistPlayer.currentItem.value?.end != null &&
        !playlistPlayer.showCountdown.value
    ) {
        playerRef.value?.player?.pause();
    } else if (
        isExpeditionMode.value &&
        playlistPlayer.hasQueue.value &&
        !playlistPlayer.hasNext.value
    ) {
        // Last scene of the expedition: what it uncovered
        if (document.fullscreenElement) void document.exitFullscreen().catch(() => {});
        router.push(EXPEDITION_PATH);
    }
};

// Marker playlists: each marker plays its range, then the next one; resume points for both
const playlistItemPlayback = usePlaylistItemPlayback({
    player: () => playerRef.value?.player ?? null,
    item: () => (isPlaylistMode.value ? playlistPlayer.currentItem.value : null),
    sceneId: () => sceneId.value,
    onMarkerEnd: () => {
        finishWatchLaterMarker();
        advancePlaylist();
    },
    save: (item, positionS) => playlistPlayer.saveProgress(item, positionS),
});

const handlePlaylistSceneEnd = () => {
    if (!isPlaylistMode.value) return;
    const item = playlistPlayer.currentItem.value;
    // The scene ended before the end of the marker range
    if (item?.end != null) {
        playlistItemPlayback.finishMarker();
        return;
    }
    // A marker without an end (Watch later) plays to the end of its scene
    if (item?.markerId) finishWatchLaterMarker();
    advancePlaylist();
};

const handlePlaylistGoToScene = (orderIndex: number) => {
    const entry = playlistPlayer.goToItem(orderIndex);
    if (entry) {
        navigateToPlaylistScene(entry, orderIndex);
    }
};

const handlePlaylistNext = () => {
    const entry = playlistPlayer.goToNext();
    if (entry) {
        navigateToPlaylistScene(entry, playlistPlayer.currentIndex.value);
    }
};

const handlePlaylistPrevious = () => {
    const entry = playlistPlayer.goToPrevious();
    if (entry) {
        navigateToPlaylistScene(entry, playlistPlayer.currentIndex.value);
    }
};

const handlePlaylistCountdownPlayNow = () => {
    playlistPlayer.cancelCountdown();
    handlePlaylistNext();
};

const handleResume = () => {
    startTime.value = resumePosition.value;
    showResumePrompt.value = false;
};

const handleStartOver = () => {
    startTime.value = 0;
    showResumePrompt.value = false;
};

// Back returns to the list the scene was opened from (through the history, so that it comes
// back with its filters, page and scroll position), else to the playlist or the library
const { origin: navOrigin, goBack: goBackToOrigin } = useNavOrigin();
const backLabel = computed(() => {
    if (navOrigin.value) return navOriginLabel(navOrigin.value.fullPath);
    if (isWatchLaterMode.value) return 'Watch later';
    if (isExpeditionMode.value) return 'Expedition';
    return isPlaylistMode.value ? 'Playlist' : 'Library';
});
const goBack = () =>
    goBackToOrigin(
        playlistUuid.value
            ? `/playlists/${playlistUuid.value}`
            : isWatchLaterMode.value
              ? WATCH_LATER_PATH
              : isExpeditionMode.value
                ? EXPEDITION_PATH
                : '/',
    );

// Tab state for DetailTabs (allows switching tabs from keyboard shortcuts)
const activeTab = ref<
    'jobs' | 'thumbnail' | 'details' | 'history' | 'markers' | 'tracklist' | 'similar' | 'source'
>('details');

provide('getPlayerTime', () => playerRef.value?.getCurrentTime() ?? 0);
provide('thumbnailVersion', thumbnailVersion);
provide('detailsRefreshKey', detailsRefreshKey);
provide('seekToTime', (time: number) => {
    startTime.value = time;
    showResumePrompt.value = false;
});
// Plays a marker (markers tab, scrubber strip), looping its range when the setting is on
const handlePlayMarker = (marker: Pick<Marker, 'timestamp' | 'end_timestamp'>) => {
    showResumePrompt.value = false;
    if (playerRef.value?.playMarker) {
        playerRef.value.playMarker(marker);
    } else {
        startTime.value = marker.timestamp;
    }
};
provide('playMarker', handlePlayMarker);
provide('activeTab', activeTab);

onMounted(() => {
    loadPage();
});

watch(
    () => route.params.id,
    () => {
        loadPage();
    },
);

// Handle timestamp query parameter changes (e.g., clicking different markers for same scene)
watch(
    () => [route.query.t, route.query.end],
    ([newTime]) => {
        if (newTime) {
            const timestamp = parseInt(newTime as string, 10);
            if (!isNaN(timestamp) && timestamp >= 0) {
                startTime.value = timestamp;
                forceAutoplay.value = true;
                showResumePrompt.value = false;
                markerLoopRange.value = parseQueryLoopRange();
            }
        }
    },
);

definePageMeta({
    middleware: ['auth'],
});
</script>

<template>
    <div class="min-h-screen">
        <!-- Back Navigation Bar -->
        <div
            class="border-border bg-void/80 md:bg-void/10 sticky top-[var(--app-header-h)] z-40
                border-b px-4 py-2.5 backdrop-blur-md sm:px-5"
        >
            <div class="mx-auto flex max-w-415 items-center justify-between">
                <button
                    class="group text-dim flex items-center gap-2 transition-colors
                        hover:text-white"
                    @click="goBack"
                >
                    <div
                        class="border-border bg-panel group-hover:border-lava/30
                            group-hover:text-lava flex h-6 w-6 items-center justify-center
                            rounded-md border transition-all"
                    >
                        <Icon name="heroicons:arrow-left" size="12" />
                    </div>
                    <span class="text-xs font-medium">{{ backLabel }}</span>
                </button>

                <div class="flex min-w-0 items-center gap-3">
                    <div v-if="scene" class="text-dim hidden truncate text-xs sm:block">
                        {{ scene.title }}
                    </div>
                    <!-- The Share dialog: send to friends or a link, optionally at the current time -->
                    <ShareButton
                        v-if="scene"
                        variant="bar"
                        :subject="{
                            kind: 'scene',
                            sceneId: scene.id,
                            title: scene.title,
                            duration: scene.duration,
                        }"
                        :get-time="() => playerRef?.getCurrentTime() ?? 0"
                    />
                    <!-- Watch later (W) -->
                    <WatchLaterToggle v-if="scene" :scene-id="scene.id" />
                    <!-- Add to mosaic (Shift+O): the A-B loop when set, else the video -->
                    <MosaicAddMenu
                        v-if="scene"
                        ref="mosaicMenu"
                        variant="bar"
                        shortcut="Shift+O"
                        :choices="mosaicChoices"
                        :badge="abLoopRange ? 'A-B' : ''"
                    />
                    <!-- Mini-player (account setting): browse while the video goes on -->
                    <button
                        v-if="scene && settingsStore.miniPlayer && !isProcessing"
                        class="border-border bg-panel text-dim hover:border-lava/30 hover:text-lava
                            flex h-6 shrink-0 items-center gap-1.5 rounded-md border px-2
                            text-[11px] font-medium transition-all"
                        title="Keep the video playing in a mini-player while you browse"
                        @click="minimize"
                    >
                        <Icon name="heroicons:arrow-down-right" size="12" />
                        <span class="hidden sm:inline">Mini-player</span>
                    </button>
                    <button
                        v-if="scene && perms.has('goon2gether:use')"
                        class="border-border bg-panel text-dim hover:border-lava/30 hover:text-lava
                            flex h-6 shrink-0 items-center gap-1.5 rounded-md border px-2
                            text-[11px] font-medium transition-all"
                        title="Watch this scene with others"
                        @click="showTogether = true"
                    >
                        <Icon name="heroicons:users" size="12" />
                        Watch together
                    </button>
                </div>
            </div>
        </div>

        <div class="mx-auto max-w-415 p-4 sm:px-5 lg:py-6">
            <!-- Loading State -->
            <div v-if="loading.scene" class="flex h-[70vh] items-center justify-center">
                <LoadingSpinner label="Loading..." />
            </div>

            <!-- Corrupted State -->
            <div
                v-else-if="isCorrupted"
                class="flex h-[70vh] flex-col items-center justify-center text-center"
            >
                <div
                    class="flex h-12 w-12 items-center justify-center rounded-xl border
                        border-amber-500/20 bg-amber-500/5"
                >
                    <Icon name="heroicons:shield-exclamation" size="24" class="text-amber-400" />
                </div>
                <h2 class="mt-4 text-lg font-semibold text-white">Corrupted Video</h2>
                <p class="text-dim mt-1 text-xs">
                    This video file failed integrity checks and cannot be played. Try replacing the
                    file and reprocessing.
                </p>
                <button
                    class="border-border bg-surface text-muted hover:border-border-hover mt-6
                        rounded-lg border px-4 py-2 text-xs font-medium transition-all
                        hover:text-white"
                    @click="goBack"
                >
                    Return to {{ backLabel }}
                </button>
            </div>

            <!-- Error State -->
            <div
                v-else-if="error"
                class="flex h-[70vh] flex-col items-center justify-center text-center"
            >
                <div
                    class="border-lava/20 bg-lava/5 flex h-12 w-12 items-center justify-center
                        rounded-xl border"
                >
                    <Icon name="heroicons:exclamation-triangle" size="24" class="text-lava" />
                </div>
                <h2 class="mt-4 text-lg font-semibold text-white">Scene Unavailable</h2>
                <p class="text-dim mt-1 text-xs">
                    {{ error }}
                </p>
                <button
                    class="border-border bg-surface text-muted hover:border-border-hover mt-6
                        rounded-lg border px-4 py-2 text-xs font-medium transition-all
                        hover:text-white"
                    @click="goBack"
                >
                    Return to {{ backLabel }}
                </button>
            </div>

            <!-- Scene Player & Content -->
            <div
                v-else-if="scene"
                :class="['grid gap-5', settingsStore.theaterMode ? '' : 'xl:grid-cols-[1fr_280px]']"
            >
                <div class="min-w-0 space-y-4">
                    <!-- Processing State -->
                    <div v-if="isProcessing" class="space-y-4">
                        <div
                            class="border-border bg-surface flex aspect-video flex-col items-center
                                justify-center rounded-xl border text-center"
                        >
                            <LoadingSpinner />
                            <h2 class="mt-4 text-sm font-semibold text-white">Processing</h2>
                            <p class="text-dim mt-1 text-xs">Optimization in progress...</p>
                        </div>
                        <WatchDetailTabs />
                    </div>

                    <!-- Player -->
                    <div v-else class="space-y-4">
                        <!-- A failed processing step (sprites, thumbnails...) does not stop the
                             file from playing: warn and keep the player -->
                        <div
                            v-if="hasProcessingError"
                            class="flex items-start gap-2 rounded-lg border border-amber-500/20
                                bg-amber-500/5 px-3 py-2 text-xs text-amber-300"
                        >
                            <Icon
                                name="heroicons:exclamation-triangle"
                                size="14"
                                class="mt-0.5 shrink-0"
                            />
                            <span class="min-w-0">
                                Processing failed for this scene: some previews may be missing. Try
                                reprocessing it from the Jobs tab.
                            </span>
                        </div>
                        <!-- Player Error Alert -->
                        <Transition
                            enter-active-class="transition duration-200 ease-out"
                            enter-from-class="transform -translate-y-2 opacity-0"
                            enter-to-class="transform translate-y-0 opacity-100"
                            leave-active-class="transition duration-150 ease-in"
                            leave-from-class="transform translate-y-0 opacity-100"
                            leave-to-class="transform -translate-y-2 opacity-0"
                        >
                            <div
                                v-if="playerError"
                                class="border-lava/30 bg-lava/5 rounded-lg border px-3 py-2
                                    backdrop-blur-sm"
                            >
                                <div class="flex items-center gap-2">
                                    <Icon
                                        name="heroicons:exclamation-triangle"
                                        size="14"
                                        class="text-lava"
                                    />
                                    <div>
                                        <span class="text-xs font-medium text-white"
                                            >Playback Error</span
                                        >
                                        <span class="text-dim ml-2 text-[11px]">
                                            Failed to initialize player
                                        </span>
                                    </div>
                                </div>
                            </div>
                        </Transition>

                        <div
                            class="player-glow-container relative"
                            :class="{ 'mx-auto max-w-xl': isPortrait }"
                        >
                            <!-- Glow layers, crossfaded when the colours change -->
                            <template v-if="ambientGlow">
                                <div
                                    v-for="(layerStyle, i) in glowLayers"
                                    :key="i"
                                    class="player-glow-layer"
                                    :style="layerStyle"
                                    aria-hidden="true"
                                >
                                    <div class="player-glow player-glow--primary" />
                                    <div class="player-glow player-glow--secondary" />
                                </div>
                            </template>

                            <div
                                class="border-border bg-void relative z-10 overflow-hidden
                                    rounded-xl border"
                                :style="{
                                    aspectRatio: playerAspectRatio,
                                    maxHeight: isPortrait ? '80vh' : undefined,
                                }"
                            >
                                <!-- Resume Prompt (overlaid on scene player) -->
                                <WatchResumePrompt
                                    :visible="showResumePrompt"
                                    :resume-position="resumePosition"
                                    :is-playing="isScenePlaying"
                                    @resume="handleResume"
                                    @start-over="handleStartOver"
                                    @dismiss="showResumePrompt = false"
                                />

                                <LazyScenePlayer
                                    ref="playerRef"
                                    :scene-url="streamUrl"
                                    :transcode-url="transcodeUrl"
                                    :poster-url="posterUrl"
                                    :scene="scene"
                                    :markers="markers"
                                    :autoplay="
                                        isPlaylistMode || forceAutoplay || settingsStore.autoplay
                                    "
                                    :loop="isPlaylistMode ? false : settingsStore.loop"
                                    :default-volume="settingsStore.defaultVolume"
                                    :start-time="startTime"
                                    :loop-range="markerLoopRange"
                                    :playlist-mode="isPlaylistMode"
                                    :has-next="playlistPlayer.hasNext.value"
                                    :has-previous="playlistPlayer.hasPrevious.value"
                                    scrubber-toggle
                                    presence
                                    mini-player
                                    :mini-player-queue="miniPlayerQueue"
                                    @play="isScenePlaying = true"
                                    @pause="isScenePlaying = false"
                                    @error="playerError = $event"
                                    @ended="handlePlaylistSceneEnd"
                                    @next="handlePlaylistNext"
                                    @previous="handlePlaylistPrevious"
                                />

                                <!-- Quick marker (M), rendered inside the player element -->
                                <WatchQuickMarker
                                    :player="playerRef?.player"
                                    :target="playerRef?.playerEl"
                                    :scene-id="scene.id"
                                    @open-change="quickMarkerOpen = $event"
                                />
                            </div>
                        </div>

                        <!-- Thumbnail scrubber (Settings > Player, or the player button) -->
                        <WatchScrubber
                            v-if="settingsStore.showScrubber"
                            :player="playerRef?.player ?? null"
                            :cues="playerRef?.vttCues ?? []"
                            :markers="markers"
                            :has-sprites="!!scene.vtt_path"
                            :direct-stream="!playerRef?.transcodeActive"
                            @seek="showResumePrompt = false"
                            @play-marker="handlePlayMarker"
                            @hide="settingsStore.setShowScrubber(false)"
                        />

                        <!-- Mobile Metadata -->
                        <div class="block xl:hidden">
                            <h1 class="text-sm font-semibold text-white">
                                {{ scene.title }}
                            </h1>
                            <div class="text-dim mt-2 flex flex-wrap gap-3 font-mono text-[11px]">
                                <span class="flex items-center gap-1">
                                    <Icon name="heroicons:eye" size="12" class="text-lava" />
                                    {{ scene.view_count }} views
                                </span>
                                <span class="flex items-center gap-1">
                                    <Icon name="heroicons:calendar" size="12" class="text-lava" />
                                    <UiFormattedDate :datetime="scene.created_at" />
                                </span>
                            </div>
                        </div>

                        <!-- Detail tabs (Jobs, etc.) -->
                        <WatchDetailTabs />
                    </div>
                </div>

                <!-- Sidebar: Playlist or Metadata (Desktop) -->
                <div v-if="!settingsStore.theaterMode" class="hidden xl:block">
                    <WatchPlaylistSidebar
                        v-if="isPlaylistMode && playlistPlayer.header.value"
                        :playlist="playlistPlayer.header.value"
                        :items="playlistPlayer.items.value"
                        :current-index="playlistPlayer.currentIndex.value"
                        :effective-order="playlistPlayer.effectiveOrder.value"
                        :is-shuffled="playlistPlayer.isShuffled.value"
                        @go-to-scene="handlePlaylistGoToScene"
                        @shuffle="playlistPlayer.shuffle()"
                        @unshuffle="playlistPlayer.unshuffle()"
                    />
                    <SceneMetadata v-else :scene="scene" />
                </div>
            </div>

            <!-- Related Scenes -->
            <WatchRelatedScenes v-if="scene && !isProcessing" />
        </div>

        <!-- Playlist Mobile Mini-Bar -->
        <WatchPlaylistMobileBar
            v-if="isPlaylistMode && playlistPlayer.header.value && scene && !isProcessing"
            :playlist="playlistPlayer.header.value"
            :items="playlistPlayer.items.value"
            :current-index="playlistPlayer.currentIndex.value"
            :effective-order="playlistPlayer.effectiveOrder.value"
            :is-shuffled="playlistPlayer.isShuffled.value"
            :has-next="playlistPlayer.hasNext.value"
            :has-previous="playlistPlayer.hasPrevious.value"
            :countdown-visible="playlistPlayer.showCountdown.value"
            @go-to-scene="handlePlaylistGoToScene"
            @next="handlePlaylistNext"
            @previous="handlePlaylistPrevious"
            @shuffle="playlistPlayer.shuffle()"
            @unshuffle="playlistPlayer.unshuffle()"
        />

        <TogetherAddModal
            v-if="scene"
            :visible="showTogether"
            :items="[{ scene_id: scene.id }]"
            @close="showTogether = false"
        />

        <!-- Playlist Auto-Advance Overlay -->
        <WatchPlaylistAutoAdvance
            v-if="isPlaylistMode"
            :visible="playlistPlayer.showCountdown.value"
            :next-item="playlistPlayer.nextItem.value"
            :countdown-remaining="playlistPlayer.countdownRemaining.value"
            @play-now="handlePlaylistCountdownPlayNow"
            @cancel="playlistPlayer.cancelCountdown()"
        />
    </div>
</template>

<style scoped>
/* Each layer is its own compositor layer: the crossfade only changes its opacity, the blurred
   gradients are painted once per colour change */
.player-glow-layer {
    --glow-color-primary: var(--color-lava);
    --glow-color-secondary: var(--color-ember);
    --glow-opacity: 1;
    position: absolute;
    inset: 0;
    z-index: 0;
    pointer-events: none;
    transition: opacity 1.2s ease-in-out;
    will-change: opacity;
}

.player-glow {
    position: absolute;
    inset: -60px;
    border-radius: 32px;
    pointer-events: none;
    filter: blur(40px);
}

.player-glow--primary {
    background: radial-gradient(
        ellipse 150% 125% at 50% 50%,
        var(--glow-color-primary) 0%,
        transparent 60%
    );
    opacity: var(--glow-opacity);
}

.player-glow--secondary {
    background: radial-gradient(
        ellipse 80% 100% at 30% 70%,
        var(--glow-color-secondary) 0%,
        transparent 50%
    );
    opacity: calc(var(--glow-opacity) * 0.7);
}
</style>
