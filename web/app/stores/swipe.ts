import type { SwipeInvitedEvent, SwipeMatchEvent } from '~/types/swipe';

export interface SwipeToast {
    key: number;
    kind: 'invite' | 'match';
    sessionId: string;
    session: string;
    // Who invites (invite) or the title of the matched video (match)
    text: string;
    thumbnail?: string;
}

/**
 * Swipe Match state shared by the whole app (docs/SWIPE_MATCH.md): whether the instance has it
 * on, the number of invitations (nav badge) and the toasts of invitations and matches. Started
 * by the header (HeaderLiveSources) for users with swipe:use.
 */
export const useSwipeStore = defineStore('swipe', () => {
    const perms = useMyPermissions();
    const canUse = computed(() => perms.has('swipe:use') && perms.has('scenes:view'));

    // Until the first answer the nav entry is hidden rather than shown and then removed
    const enabled = ref(false);
    const invitations = ref(0);
    const toasts = ref<SwipeToast[]>([]);
    // Session on screen: it shows its matches itself
    const activeSession = ref<string | null>(null);

    const canCreate = computed(() => canUse.value && enabled.value && perms.has('swipe:create'));

    let unsubs: (() => void)[] = [];
    let seq = 0;
    let toastSeq = 0;

    async function refresh() {
        if (!canUse.value) return;
        const mine = ++seq;
        try {
            const s = await useApiSwipe().fetchSummary();
            if (mine !== seq) return;
            enabled.value = s.enabled;
            invitations.value = s.invitations;
        } catch {
            // keep the last known state
        }
    }

    function dismiss(key: number) {
        toasts.value = toasts.value.filter((t) => t.key !== key);
    }

    /** Removes the toasts of a session that was opened. */
    function dismissSession(id: string) {
        toasts.value = toasts.value.filter((t) => t.sessionId !== id);
    }

    function push(toast: Omit<SwipeToast, 'key'>) {
        const key = ++toastSeq;
        toasts.value = [...toasts.value.slice(-2), { ...toast, key }];
        setTimeout(() => dismiss(key), 8000);
    }

    function onInvited(data: SwipeInvitedEvent) {
        if (!data?.session_id || data.message_sent) return;
        push({
            kind: 'invite',
            sessionId: data.session_id,
            session: data.name,
            text: swipeUserName(data.creator),
        });
    }

    function onMatch(data: SwipeMatchEvent) {
        if (!data?.session_id || !data.scene || activeSession.value === data.session_id) return;
        push({
            kind: 'match',
            sessionId: data.session_id,
            session: data.name,
            text: data.scene.title,
            thumbnail: data.scene.thumbnail_url,
        });
    }

    function start() {
        if (unsubs.length) return;
        unsubs = [
            onSSEEvent('swipe:invited', (e) => onInvited(e.data as unknown as SwipeInvitedEvent)),
            onSSEEvent('swipe:match', (e) => onMatch(e.data as unknown as SwipeMatchEvent)),
            onSSEEvent('swipe:invitations_changed', (e) => {
                const n = Number(e.data?.count);
                if (Number.isFinite(n)) invitations.value = n;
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
        enabled,
        invitations,
        toasts,
        activeSession,
        canUse,
        canCreate,
        refresh,
        reconnected: refresh,
        dismiss,
        dismissSession,
        start,
        stop,
    };
});
