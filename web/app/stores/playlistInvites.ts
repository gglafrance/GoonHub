import type { PlaylistInvitation } from '~/types/playlist';

interface InviteToast {
    id: number;
    invitation: PlaylistInvitation;
}

/**
 * Pending invitations to collaborate on playlists (docs/COLLABORATIVE_PLAYLISTS.md) of the
 * signed-in user: the count (badge of the Collaborating tab), the list (Invitations section of
 * /playlists, loaded on demand) and the toasts of new invitations. Kept up to date by the
 * playlist:invited and playlist:invitations_changed SSE events. Started by the header
 * (HeaderLiveSources) for users with playlists:collaborate.
 */
export const usePlaylistInvitesStore = defineStore('playlistInvites', () => {
    const invitations = ref<PlaylistInvitation[]>([]);
    const count = ref(0);
    const loaded = ref(false);
    const toasts = ref<InviteToast[]>([]);

    const perms = useMyPermissions();
    const canCollaborate = computed(() => perms.has('playlists:collaborate'));

    let unsubs: (() => void)[] = [];
    let seq = 0;
    let toastSeq = 0;

    async function refresh() {
        if (!canCollaborate.value) return;
        const mine = ++seq;
        try {
            const list = await useApiPlaylistCollab().fetchInvitations();
            if (mine !== seq) return;
            invitations.value = list;
            count.value = list.length;
            loaded.value = true;
        } catch {
            // keep the last known list
        }
    }

    function dismissToast(id: number) {
        toasts.value = toasts.value.filter((t) => t.id !== id);
    }

    function pushToast(invitation: PlaylistInvitation) {
        const t = { id: ++toastSeq, invitation };
        toasts.value = [...toasts.value.slice(-2), t];
        setTimeout(() => dismissToast(t.id), 8000);
    }

    /** Accepts an invitation; returns false (and keeps it) on failure. */
    async function accept(uuid: string): Promise<boolean> {
        try {
            await useApiPlaylistCollab().accept(uuid);
            forget(uuid);
            return true;
        } catch {
            await refresh();
            return false;
        }
    }

    async function decline(uuid: string): Promise<boolean> {
        try {
            await useApiPlaylistCollab().decline(uuid);
            forget(uuid);
            return true;
        } catch {
            await refresh();
            return false;
        }
    }

    function forget(uuid: string) {
        invitations.value = invitations.value.filter((i) => i.uuid !== uuid);
        count.value = Math.max(0, count.value - 1);
        toasts.value = toasts.value.filter((t) => t.invitation.uuid !== uuid);
    }

    function start() {
        if (unsubs.length) return;
        unsubs = [
            onSSEEvent(PLAYLIST_INVITED_EVENT, (e) => {
                const inv = e.data as unknown as PlaylistInvitation | undefined;
                if (!inv?.uuid) return;
                invitations.value = [inv, ...invitations.value.filter((i) => i.uuid !== inv.uuid)];
                pushToast(inv);
            }),
            onSSEEvent(PLAYLIST_INVITATIONS_EVENT, (e) => {
                const n = Number(e.data?.count);
                if (Number.isFinite(n)) count.value = n;
                // The list is reloaded where it is shown (accepted or declined elsewhere)
                if (loaded.value) void refresh();
            }),
        ];
        void refresh();
    }

    function stop() {
        for (const u of unsubs) u();
        unsubs = [];
        toasts.value = [];
    }

    return {
        invitations,
        count,
        loaded,
        toasts,
        canCollaborate,
        refresh,
        accept,
        decline,
        dismissToast,
        start,
        stop,
    };
});
