import type {
    PlaylistListItem,
    PlaylistDetail,
    CreatePlaylistInput,
    CreatePlaylistResult,
    UpdatePlaylistInput,
    PlaylistSortOption,
    PlaylistOwnerFilter,
    PlaylistVisibilityFilter,
    PlaylistKindFilter,
} from '~/types/playlist';
import type { SavedSearchFilters } from '~/types/saved_search';

export const usePlaylistStore = defineStore('playlist', () => {
    const api = useApiPlaylists();
    const settingsStore = useSettingsStore();

    // List state
    const playlists = ref<PlaylistListItem[]>([]);
    const total = ref(0);
    const currentPage = ref(1);
    const limit = computed(() => settingsStore.videosPerPage);
    const isLoading = ref(false);
    const error = ref('');

    // Detail state
    const currentPlaylist = ref<PlaylistDetail | null>(null);
    const isLoadingDetail = ref(false);
    const detailError = ref('');

    // Rules handed from the search page to a new smart playlist ("Smart playlist" button)
    const smartDraft = ref<SavedSearchFilters | null>(null);

    // Edits of a collaborative playlist (docs/COLLABORATIVE_PLAYLISTS.md): a reorder or bulk
    // removal made on an older version of the items is refused (409); the playlist is reloaded
    // and this notice tells the user
    const editNotice = ref('');
    const versionOf = (uuid: string) =>
        currentPlaylist.value?.uuid === uuid ? currentPlaylist.value.items_version : undefined;
    const editFailed = async (uuid: string, e: unknown, failure: string) => {
        if (isPlaylistVersionConflict(e)) {
            editNotice.value =
                'Someone else changed this playlist meanwhile: it was reloaded, try again.';
        } else {
            error.value = e instanceof Error ? e.message : failure;
            editNotice.value = error.value;
        }
        if (currentPlaylist.value?.uuid === uuid) await loadPlaylist(uuid, true);
    };

    // Filters
    const ownerFilter = ref<PlaylistOwnerFilter>('me');
    // The user listed by the 'user' scope (a profile's "See all")
    const userIdFilter = ref(0);
    const visibilityFilter = ref<PlaylistVisibilityFilter>('');
    const kindFilter = ref<PlaylistKindFilter>('');
    const sortOrder = ref<PlaylistSortOption>('created_at_desc');
    const tagFilter = ref<number[]>([]);
    const searchQuery = ref('');

    const totalPages = computed(() => Math.ceil(total.value / limit.value));

    // Params and data version of the list held: back on the same list (Back from a playlist or
    // a scene), it stays on screen while it refreshes instead of flashing a spinner
    let listKey = '';
    let listVersion = -1;
    let listSeq = 0;

    const loadPlaylists = async () => {
        const version = currentDataVersion();
        const seq = ++listSeq;
        error.value = '';

        try {
            const params: Record<string, string | number | undefined> = {
                page: currentPage.value,
                limit: limit.value,
                owner: ownerFilter.value,
                sort: sortOrder.value,
            };
            if (ownerFilter.value === 'user') {
                params.user_id = userIdFilter.value;
            }

            if (visibilityFilter.value) {
                params.visibility = visibilityFilter.value;
            }
            if (kindFilter.value) {
                params.kind = kindFilter.value;
            }
            if (tagFilter.value.length > 0) {
                params.tag_ids = tagFilter.value.join(',');
            }
            if (searchQuery.value) {
                params.search = searchQuery.value;
            }

            const key = JSON.stringify(params);
            if (key !== listKey || version !== listVersion) isLoading.value = true;
            const result = await api.fetchPlaylists(params);
            if (seq !== listSeq) return;
            playlists.value = result.data;
            total.value = result.pagination.total_items;
            listKey = key;
            listVersion = version;
        } catch (e: unknown) {
            if (seq !== listSeq) return;
            error.value = e instanceof Error ? e.message : 'Failed to load playlists';
            listKey = '';
        } finally {
            if (seq === listSeq) isLoading.value = false;
        }
    };

    let detailVersion = -1;

    // inPlace: a reload after an edit made on the playlist page (reorder, remove, rules): the
    // playlist stays on screen meanwhile, so its player and scroll position are kept
    const loadPlaylist = async (uuid: string, inPlace = false) => {
        const version = currentDataVersion();
        // Same playlist already held and nothing edited since: refresh it in place
        const held = currentPlaylist.value?.uuid === uuid && (inPlace || version === detailVersion);
        if (!held) {
            currentPlaylist.value = null;
            isLoadingDetail.value = true;
        }
        detailError.value = '';

        try {
            const result = await api.fetchPlaylist(uuid);
            currentPlaylist.value = result;
            detailVersion = version;
        } catch (e: unknown) {
            detailError.value = e instanceof Error ? e.message : 'Failed to load playlist';
        } finally {
            isLoadingDetail.value = false;
        }
    };

    const createPlaylist = async (
        input: CreatePlaylistInput,
    ): Promise<CreatePlaylistResult | null> => {
        try {
            const result = await api.createPlaylist(input);
            await loadPlaylists();
            return result;
        } catch (e: unknown) {
            error.value = e instanceof Error ? e.message : 'Failed to create playlist';
            return null;
        }
    };

    const updatePlaylist = async (uuid: string, input: UpdatePlaylistInput): Promise<boolean> => {
        try {
            const result = await api.updatePlaylist(uuid, input);
            // Update in list if present
            const idx = playlists.value.findIndex((p) => p.uuid === uuid);
            if (idx !== -1) {
                playlists.value[idx] = { ...playlists.value[idx], ...result };
            }
            // Update current detail if viewing
            if (currentPlaylist.value?.uuid === uuid) {
                currentPlaylist.value = { ...currentPlaylist.value, ...result };
            }
            return true;
        } catch (e: unknown) {
            error.value = e instanceof Error ? e.message : 'Failed to update playlist';
            return false;
        }
    };

    const deletePlaylist = async (uuid: string): Promise<boolean> => {
        try {
            await api.deletePlaylist(uuid);
            playlists.value = playlists.value.filter((p) => p.uuid !== uuid);
            total.value--;
            if (currentPlaylist.value?.uuid === uuid) {
                currentPlaylist.value = null;
            }
            return true;
        } catch (e: unknown) {
            error.value = e instanceof Error ? e.message : 'Failed to delete playlist';
            return false;
        }
    };

    const addScenes = async (uuid: string, sceneIDs: number[]): Promise<boolean> => {
        try {
            await api.addScenes(uuid, sceneIDs);
            // Reload detail if viewing this playlist
            if (currentPlaylist.value?.uuid === uuid) {
                await loadPlaylist(uuid);
            }
            return true;
        } catch (e: unknown) {
            error.value = e instanceof Error ? e.message : 'Failed to add scenes';
            return false;
        }
    };

    const removeScene = async (uuid: string, sceneID: number): Promise<boolean> => {
        try {
            await api.removeScene(uuid, sceneID);
            if (currentPlaylist.value?.uuid === uuid) {
                currentPlaylist.value.scenes = currentPlaylist.value.scenes.filter(
                    (s) => s.scene.id !== sceneID,
                );
                currentPlaylist.value.scene_count--;
                // The items version moved on
                void loadPlaylist(uuid, true);
            }
            return true;
        } catch (e: unknown) {
            error.value = e instanceof Error ? e.message : 'Failed to remove scene';
            return false;
        }
    };

    const removeScenes = async (uuid: string, sceneIDs: number[]): Promise<boolean> => {
        try {
            await api.removeScenes(uuid, sceneIDs, versionOf(uuid));
            if (currentPlaylist.value?.uuid === uuid) {
                const removedSet = new Set(sceneIDs);
                currentPlaylist.value.scenes = currentPlaylist.value.scenes.filter(
                    (s) => !removedSet.has(s.scene.id),
                );
                currentPlaylist.value.scene_count -= sceneIDs.length;
                void loadPlaylist(uuid, true);
            }
            return true;
        } catch (e: unknown) {
            await editFailed(uuid, e, 'Failed to remove scenes');
            return false;
        }
    };

    const reorderScenes = async (uuid: string, sceneIDs: number[]): Promise<boolean> => {
        const held = currentPlaylist.value;
        if (held?.uuid === uuid) {
            // Moves the rows right away; the server order is reloaded after
            const byId = new Map(held.scenes.map((s) => [s.scene.id, s]));
            const next = sceneIDs.map((id) => byId.get(id)).filter((s) => s !== undefined);
            if (next.length === held.scenes.length) held.scenes = next;
        }
        try {
            await api.reorderScenes(
                uuid,
                sceneIDs,
                held?.uuid === uuid ? held.items_version : undefined,
            );
            if (currentPlaylist.value?.uuid === uuid) {
                await loadPlaylist(uuid, true);
            }
            return true;
        } catch (e: unknown) {
            await editFailed(uuid, e, 'Failed to reorder scenes');
            return false;
        }
    };

    // Marker playlists
    const removeMarkers = async (uuid: string, markerIDs: number[]): Promise<boolean> => {
        try {
            if (markerIDs.length === 1) await api.removeMarker(uuid, markerIDs[0]!);
            else await api.removeMarkers(uuid, markerIDs, versionOf(uuid));
            if (currentPlaylist.value?.uuid === uuid) {
                // Counts and duration come from the server
                await loadPlaylist(uuid, true);
            }
            return true;
        } catch (e: unknown) {
            await editFailed(uuid, e, 'Failed to remove markers');
            return false;
        }
    };

    const reorderMarkers = async (uuid: string, markerIDs: number[]): Promise<boolean> => {
        const held = currentPlaylist.value;
        if (held?.uuid === uuid) {
            // Moves the rows right away; the server order is reloaded after
            const byId = new Map(held.markers.map((m) => [m.marker.id, m]));
            const next = markerIDs.map((id) => byId.get(id)).filter((m) => m !== undefined);
            if (next.length === held.markers.length) held.markers = next;
        }
        try {
            await api.reorderMarkers(
                uuid,
                markerIDs,
                held?.uuid === uuid ? held.items_version : undefined,
            );
            if (currentPlaylist.value?.uuid === uuid) {
                await loadPlaylist(uuid, true);
            }
            return true;
        } catch (e: unknown) {
            await editFailed(uuid, e, 'Failed to reorder markers');
            return false;
        }
    };

    const toggleLike = async (uuid: string): Promise<boolean | null> => {
        try {
            const result = await api.toggleLike(uuid);
            // Update in list
            const idx = playlists.value.findIndex((p) => p.uuid === uuid);
            if (idx !== -1 && playlists.value[idx]) {
                playlists.value[idx].is_liked = result.liked;
                playlists.value[idx].like_count += result.liked ? 1 : -1;
            }
            // Update detail
            if (currentPlaylist.value?.uuid === uuid) {
                currentPlaylist.value.is_liked = result.liked;
                currentPlaylist.value.like_count += result.liked ? 1 : -1;
            }
            return result.liked;
        } catch (e: unknown) {
            error.value = e instanceof Error ? e.message : 'Failed to toggle like';
            return null;
        }
    };

    const updateProgress = async (
        uuid: string,
        sceneID: number,
        positionS: number,
    ): Promise<boolean> => {
        try {
            await api.updateProgress(uuid, sceneID, positionS);
            return true;
        } catch {
            return false;
        }
    };

    const resetFilters = () => {
        ownerFilter.value = 'me';
        userIdFilter.value = 0;
        visibilityFilter.value = '';
        kindFilter.value = '';
        sortOrder.value = 'created_at_desc';
        tagFilter.value = [];
        searchQuery.value = '';
        currentPage.value = 1;
    };

    return {
        // List state
        playlists,
        total,
        currentPage,
        limit,
        isLoading,
        error,
        totalPages,

        // Detail state
        currentPlaylist,
        isLoadingDetail,
        detailError,

        smartDraft,
        editNotice,

        // Filters
        ownerFilter,
        userIdFilter,
        visibilityFilter,
        kindFilter,
        sortOrder,
        tagFilter,
        searchQuery,

        // Actions
        loadPlaylists,
        loadPlaylist,
        createPlaylist,
        updatePlaylist,
        deletePlaylist,
        addScenes,
        removeScene,
        removeScenes,
        reorderScenes,
        removeMarkers,
        reorderMarkers,
        toggleLike,
        updateProgress,
        resetFilters,
    };
});
