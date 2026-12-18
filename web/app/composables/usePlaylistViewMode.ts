import type { Ref } from 'vue';
import type { PlaylistViewMode } from '~/types/playlist';

/** localStorage when available (private modes may refuse it). */
function viewStorage(): Storage | null {
    if (!import.meta.client) return null;
    try {
        return window.localStorage;
    } catch {
        return null;
    }
}

/**
 * View of the playlist page (docs/PLAYLISTS.md, "Views"): the link's `?view=`, else the last
 * view used on this playlist in this browser, else the account's default view (Settings > App >
 * Display). Choosing a view writes it in the URL (shareable, survives Back and a reload) and
 * remembers it for the playlist.
 */
export function usePlaylistViewMode(uuid: Ref<string>) {
    const route = useRoute();
    const patch = useUrlQueryPatch();
    const settingsStore = useSettingsStore();
    const storage = viewStorage();

    const resolve = () =>
        resolvePlaylistView({
            query: route.query.view,
            remembered: rememberedPlaylistView(storage, uuid.value),
            userDefault: settingsStore.settings?.playlist_view,
        });

    const mode = ref<PlaylistViewMode>(resolve());

    const setMode = (next: PlaylistViewMode) => {
        mode.value = next;
        rememberPlaylistView(storage, uuid.value, next);
        patch({ view: next });
    };

    // Another playlist, Back/forward on the same page, or the settings loaded after the page
    watch([uuid, () => route.query.view, () => settingsStore.settings?.playlist_view], () => {
        mode.value = resolve();
    });

    return { mode: readonly(mode), setMode };
}
