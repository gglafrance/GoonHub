import type { Ref } from 'vue';
import type { PlaylistChangedEvent } from '~/utils/playlistCollab';

/**
 * Live changes of a collaborative playlist (docs/COLLABORATIVE_PLAYLISTS.md): on a
 * playlist:changed event for the playlist shown, reloads it (debounced: a burst of edits is
 * one reload) and, when another member made the change, says who in `notice`. The user's own
 * changes (any tab) reload too, without a notice.
 */
export function usePlaylistLiveChanges(
    uuid: Readonly<Ref<string>>,
    reload: () => unknown,
    nameOf: (userId: number) => string,
    delayMs = 600,
) {
    const authStore = useAuthStore();
    const notice = ref('');
    let timer: ReturnType<typeof setTimeout> | null = null;
    let unsubscribe: (() => void) | null = null;

    const describe = (what: PlaylistChangedEvent['what'], name: string) => {
        const who = name || 'A collaborator';
        switch (what) {
            case 'deleted':
                return `${who} deleted this playlist.`;
            case 'collaborators':
                return `${who} changed the collaborators.`;
            case 'details':
                return `${who} edited this playlist.`;
            default:
                return `${who} changed the items: the playlist was updated.`;
        }
    };

    onMounted(() => {
        unsubscribe = onSSEEvent(PLAYLIST_CHANGED_EVENT, (e) => {
            const change = parsePlaylistChanged(e.data);
            if (!change || change.uuid !== uuid.value) return;
            if (change.by && change.by !== authStore.user?.id) {
                notice.value = describe(change.what, nameOf(change.by));
            }
            if (timer) clearTimeout(timer);
            timer = setTimeout(() => {
                timer = null;
                reload();
            }, delayMs);
        });
    });

    onBeforeUnmount(() => {
        unsubscribe?.();
        if (timer) clearTimeout(timer);
    });

    watch(uuid, () => {
        notice.value = '';
    });

    return {
        notice,
        dismiss: () => {
            notice.value = '';
        },
    };
}
