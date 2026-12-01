<script setup lang="ts">
import type { PlaylistViewMode } from '~/types/playlist';
import type { PlaylistPlayCommand } from '~/utils/playlistView';

// Playlist page: the hero (cover, owner, counts, Play all / Shuffle / Resume, actions) and the
// items in one of four views (docs/PLAYLISTS.md, "Views"): Player (the player with the queue),
// Gallery, List (reorder by dragging) and Compact (the scene table, or the marker rows).
definePageMeta({ middleware: 'auth' });

const route = useRoute();
const router = useRouter();
const store = usePlaylistStore();
const authStore = useAuthStore();

const uuid = computed(() => route.params.uuid as string);
const isOwner = computed(
    () => !!authStore.user && store.currentPlaylist?.owner.id === authStore.user.id,
);

// Back to the playlists list with its filters and scroll position when coming from it
const { backTo } = useNavOrigin();

const showEditModal = ref(false);
const showDeleteConfirm = ref(false);
// Duplicate and unpublish (docs/PLAYLISTS.md)
const playlistsApi = useApiPlaylists();
const actionError = ref('');
const actionBusy = ref(false);

const pageTitle = computed(() => store.currentPlaylist?.name || 'Playlist');

// A playlist holds scenes or markers (docs/MARKER_PLAYLISTS.md), or rules resolved to scenes
// for the viewer (smart, docs/SMART_PLAYLISTS.md); the views work on its items
const isMarkers = computed(() => store.currentPlaylist?.kind === 'markers');
const isSmart = computed(() => store.currentPlaylist?.kind === 'smart');
const viewItems = computed(() =>
    store.currentPlaylist ? playlistViewItems(store.currentPlaylist) : [],
);
const queueItems = computed(() => viewItems.value.map((v) => v.item));
// The items are edited by their owner, the rules decide those of a smart playlist
const editable = computed(() => isOwner.value && !isSmart.value);

const { mode, setMode } = usePlaylistViewMode(uuid);

useHead({ title: pageTitle });

const seoDescription = computed(() => {
    const p = store.currentPlaylist;
    if (!p) return 'View playlist';
    const word = p.kind === 'markers' ? 'markers' : 'scenes';
    return `${viewItems.value.length} ${word} in ${p.name}`;
});

useSeoMeta({
    title: pageTitle,
    ogTitle: computed(() => `${pageTitle.value} - GoonHub`),
    description: seoDescription,
    ogDescription: seoDescription,
});

onMounted(() => {
    store.loadPlaylist(uuid.value);
});

watch(uuid, (newUuid) => {
    store.loadPlaylist(newUuid);
});

// Resume: the last item played (scene or marker) and the time in its scene
const resumeTarget = computed(() =>
    store.currentPlaylist ? playlistResumeTarget(store.currentPlaylist) : null,
);
const resumeInfo = computed(() =>
    resumeTarget.value
        ? { title: resumeTarget.value.item.title, positionS: resumeTarget.value.startAt }
        : null,
);

// Play all, Shuffle, Resume and "Play here" play in the Player view
let commandId = 0;
const playCommand = ref<PlaylistPlayCommand | null>(null);
const play = (cmd: Omit<PlaylistPlayCommand, 'id'>) => {
    if (!viewItems.value.length) return;
    playCommand.value = { ...cmd, id: ++commandId };
    if (mode.value !== 'player') setMode('player');
    if (import.meta.client) window.scrollTo({ top: 0, behavior: 'smooth' });
};
const handlePlayAll = () => play({ kind: 'all' });
const handleShuffle = () => play({ kind: 'shuffle' });
const handlePlayItem = (index: number) => play({ kind: 'item', index });
const handleResume = () => {
    const target = resumeTarget.value;
    if (target) play({ kind: 'resume', index: target.index, startAt: target.startAt });
};

const handleViewChange = (next: PlaylistViewMode) => {
    // A command already run must not run again when the Player view mounts later
    playCommand.value = null;
    setMode(next);
};

// The player marks a scene watched to the end at once (the server records it too)
const handleWatched = (sceneId: number) => {
    const p = store.currentPlaylist;
    if (!p) return;
    const ids = p.watched_scene_ids ?? [];
    if (!ids.includes(sceneId)) p.watched_scene_ids = [...ids, sceneId];
};

const handleToggleLike = async () => {
    if (!store.currentPlaylist) return;
    await store.toggleLike(store.currentPlaylist.uuid);
};

const handleUpdated = () => {
    showEditModal.value = false;
    store.loadPlaylist(uuid.value, true);
};

const handleDelete = async () => {
    if (!store.currentPlaylist) return;
    const ok = await store.deletePlaylist(store.currentPlaylist.uuid);
    if (ok) {
        router.push('/playlists');
    }
};

const runAction = async (action: () => Promise<void>, failure: string) => {
    if (!store.currentPlaylist || actionBusy.value) return;
    actionBusy.value = true;
    actionError.value = '';
    try {
        await action();
    } catch (e: unknown) {
        actionError.value = e instanceof Error ? e.message : failure;
    } finally {
        actionBusy.value = false;
    }
};

const handleDuplicate = () =>
    runAction(async () => {
        const copy = await playlistsApi.duplicatePlaylist(uuid.value);
        router.push(`/playlists/${copy.uuid}`);
    }, 'Failed to duplicate the playlist');

const handleUnpublish = () =>
    runAction(async () => {
        await playlistsApi.unpublishPlaylist(uuid.value);
        // Unpublished: the owner's private playlist, which the moderator no longer sees
        router.push('/playlists?owner=public');
    }, 'Failed to unpublish the playlist');

// Owner edits: one item (List view) or many (Compact view selection), and the order
const handleRemove = async (ids: number[]) => {
    if (!store.currentPlaylist || !ids.length) return;
    if (isMarkers.value) await store.removeMarkers(uuid.value, ids);
    else if (ids.length === 1) await store.removeScene(uuid.value, ids[0]!);
    else await store.removeScenes(uuid.value, ids);
};

const handleReorder = async (ids: number[]) => {
    if (!store.currentPlaylist) return;
    if (isMarkers.value) await store.reorderMarkers(uuid.value, ids);
    else await store.reorderScenes(uuid.value, ids);
};

// Compact view rows open the watch page in the playlist
const handleOpen = (index: number) => {
    const item = queueItems.value[index];
    if (!item) return;
    router.push({
        path: `/watch/${item.sceneId}`,
        query: playlistItemQuery(uuid.value, item, index),
    });
};
</script>

<template>
    <div class="mx-auto px-4 py-6 sm:px-6" :class="mode === 'player' ? 'max-w-415' : 'max-w-7xl'">
        <button
            class="text-dim mb-4 inline-flex items-center gap-1 text-xs transition-colors
                hover:text-white"
            @click="backTo('/playlists')"
        >
            <Icon name="heroicons:arrow-left" size="14" />
            Back to Playlists
        </button>

        <div v-if="store.isLoadingDetail" class="flex justify-center py-16">
            <LoadingSpinner />
        </div>

        <ErrorAlert v-else-if="store.detailError" :message="store.detailError" />

        <template v-else-if="store.currentPlaylist">
            <PlaylistHeader
                :playlist="store.currentPlaylist"
                :items="queueItems"
                :is-owner="isOwner"
                :busy="actionBusy"
                :resume="resumeInfo"
                @play-all="handlePlayAll"
                @shuffle="handleShuffle"
                @resume="handleResume"
                @edit="showEditModal = true"
                @delete="showDeleteConfirm = true"
                @toggle-like="handleToggleLike"
                @duplicate="handleDuplicate"
                @unpublish="handleUnpublish"
            >
                <template #toolbar>
                    <div class="flex min-w-0 items-center gap-2">
                        <SceneTableColumnPicker
                            v-if="mode === 'compact' && !isMarkers && viewItems.length > 0"
                            :hidden-columns="['rating']"
                        />
                        <span v-else class="text-dim hidden text-[11px] sm:inline">
                            {{ PLAYLIST_VIEW_OPTIONS.find((o) => o.value === mode)?.hint ?? '' }}
                        </span>
                    </div>
                    <PlaylistViewSwitcher
                        :model-value="mode"
                        @update:model-value="handleViewChange"
                    />
                </template>
            </PlaylistHeader>

            <ErrorAlert v-if="actionError" :message="actionError" class="mb-4" />
            <PlaylistSmartRulesSummary
                v-if="isSmart"
                :playlist="store.currentPlaylist"
                :is-owner="isOwner"
                @reshuffled="store.loadPlaylist(uuid, true)"
            />

            <!-- Empty -->
            <div
                v-if="viewItems.length === 0"
                class="border-border flex h-40 flex-col items-center justify-center rounded-xl
                    border border-dashed text-center"
            >
                <Icon
                    :name="isMarkers ? 'heroicons:bookmark' : 'heroicons:film'"
                    size="24"
                    class="text-dim mb-2"
                />
                <p class="text-dim text-sm">
                    {{ isMarkers ? 'No markers in this playlist' : 'No videos in this playlist' }}
                </p>
                <p v-if="isMarkers" class="text-dim mt-1 text-[11px]">
                    Add markers from the Markers pages or the Markers tab of a scene
                </p>
            </div>

            <PlaylistViewPlayer
                v-else-if="mode === 'player'"
                :playlist="store.currentPlaylist"
                :items="viewItems"
                :command="playCommand"
                @watched="handleWatched"
            />
            <PlaylistViewGallery v-else-if="mode === 'gallery'" :uuid="uuid" :items="viewItems" />
            <PlaylistViewList
                v-else-if="mode === 'list'"
                :uuid="uuid"
                :items="viewItems"
                :editable="editable"
                @play="handlePlayItem"
                @reorder="handleReorder"
                @remove="(id: number) => handleRemove([id])"
            />
            <template v-else>
                <PlaylistMarkerList
                    v-if="isMarkers"
                    :markers="store.currentPlaylist.markers"
                    :is-owner="isOwner"
                    @remove="(id: number) => handleRemove([id])"
                    @remove-many="handleRemove"
                    @reorder="handleReorder"
                    @play="handleOpen"
                />
                <PlaylistSceneList
                    v-else
                    table
                    :scenes="store.currentPlaylist.scenes"
                    :is-owner="editable"
                    :playlist-uuid="uuid"
                    @remove="(id: number) => handleRemove([id])"
                    @remove-many="handleRemove"
                    @reorder="handleReorder"
                    @play="handleOpen"
                />
            </template>

            <PlaylistEditModal
                :visible="showEditModal"
                :playlist="store.currentPlaylist"
                @close="showEditModal = false"
                @updated="handleUpdated"
            />

            <Teleport to="body">
                <div
                    v-if="showDeleteConfirm"
                    class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4
                        backdrop-blur-sm"
                    @click.self="showDeleteConfirm = false"
                >
                    <div class="glass-panel border-border w-full max-w-sm border p-6">
                        <h3 class="mb-2 text-sm font-semibold text-white">Delete Playlist</h3>
                        <p class="text-dim mb-4 text-xs">
                            Are you sure you want to delete "{{ store.currentPlaylist.name }}"? This
                            cannot be undone.
                        </p>
                        <div class="flex justify-end gap-2">
                            <button
                                class="text-dim rounded-lg px-3 py-1.5 text-xs transition-colors
                                    hover:text-white"
                                @click="showDeleteConfirm = false"
                            >
                                Cancel
                            </button>
                            <button
                                class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs
                                    font-semibold text-white transition-all"
                                @click="handleDelete"
                            >
                                Delete
                            </button>
                        </div>
                    </div>
                </div>
            </Teleport>
        </template>
    </div>
</template>
