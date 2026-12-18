import type { WhatsNewView } from '~/types/whatsNew';

/**
 * What's new state of the signed-in user (docs/WHATS_NEW.md): the unread count (header dot),
 * whether the window opens on its own, and the window itself. Started by the header
 * (HeaderLiveSources): the status is read once, the window opens if something is unread and
 * the user did not turn that off. Kept live by the personal settings:whats_new event (read on
 * another tab or device) and the whats_new:announcements broadcast. `version` bumps when the
 * announcements change so that an open page can reload.
 */
export const useWhatsNewStore = defineStore('whatsNew', () => {
    // read in the setup: the Nuxt context is gone after an await
    const router = useRouter();
    const unread = ref(0);
    const autoOpen = ref(true);
    const loaded = ref(false);
    const version = ref(0);
    /** The unread items shown by the window (a snapshot taken when it opened) */
    const modalView = ref<WhatsNewView | null>(null);
    const modalOpen = ref(false);

    // follows the setting when it is saved from Settings > App
    const settingsStore = useSettingsStore();
    watch(
        () => settingsStore.settings?.whats_new_auto_open,
        (value) => {
            if (typeof value === 'boolean') autoOpen.value = value;
        },
    );

    let unsubscribers: (() => void)[] = [];
    // the window opens on its own once per app load at most
    let autoChecked = false;

    async function refresh() {
        const authStore = useAuthStore();
        if (!authStore.isAuthenticated) return;
        try {
            const status = await useApiWhatsNew().getWhatsNewStatus();
            unread.value = status.unread;
            autoOpen.value = status.auto_open;
            loaded.value = true;
        } catch {
            // the dot keeps its last value; the next event or reconnect refreshes it
            return;
        }
        if (!autoChecked) {
            autoChecked = true;
            // not over the What's new page itself, which shows (and reads) everything
            const onPage = router.currentRoute.value.path === WHATS_NEW_PATH;
            if (unread.value > 0 && autoOpen.value && !onPage) await openWindow();
        }
    }

    /** Loads everything the user may see (the page) and updates the unread count. */
    async function load(): Promise<WhatsNewView> {
        const view = await useApiWhatsNew().getWhatsNew();
        unread.value = view.unread;
        autoOpen.value = view.auto_open;
        loaded.value = true;
        return view;
    }

    /** Opens the window with the unread items (nothing unread: does not open). */
    async function openWindow() {
        try {
            const view = unreadOnly(await load());
            if (isEmptyView(view)) return;
            modalView.value = view;
            modalOpen.value = true;
        } catch {
            // the dot stays; the page shows everything
        }
    }

    /** Closes the window: what it showed is read now. */
    async function closeWindow() {
        modalOpen.value = false;
        const keys = modalView.value ? unreadKeys(modalView.value) : [];
        if (keys.length > 0) await markRead(keys);
    }

    async function markRead(keys: string[]) {
        if (keys.length === 0) return;
        try {
            const status = await useApiWhatsNew().markWhatsNewRead(keys);
            unread.value = status.unread;
        } catch {
            // left unread: shown again next time
        }
    }

    async function markAllRead() {
        try {
            const status = await useApiWhatsNew().markAllWhatsNewRead();
            unread.value = status.unread;
        } catch {
            // left unread
        }
    }

    /** Turns the automatic window on or off (user setting whats_new_auto_open). */
    async function setAutoOpen(value: boolean) {
        const previous = autoOpen.value;
        autoOpen.value = value;
        try {
            await settingsStore.saveSettingsNow({ whats_new_auto_open: value });
        } catch (e) {
            autoOpen.value = previous;
            throw e;
        }
    }

    /** Starts listening to the What's new SSE events and reads the status (idempotent). */
    function start() {
        if (unsubscribers.length > 0) return;
        unsubscribers = [
            onSSEEvent(WHATS_NEW_READ_SSE_EVENT, (e) => {
                const n = e.data?.unread;
                if (typeof n === 'number') unread.value = Math.max(0, n);
            }),
            onSSEEvent(ANNOUNCEMENTS_SSE_EVENT, () => {
                version.value++;
                refresh();
            }),
        ];
        refresh();
    }

    function stop() {
        for (const off of unsubscribers) off();
        unsubscribers = [];
        unread.value = 0;
        loaded.value = false;
        modalOpen.value = false;
        modalView.value = null;
        autoChecked = false;
    }

    return {
        unread,
        autoOpen,
        loaded,
        version,
        modalView,
        modalOpen,
        refresh,
        load,
        openWindow,
        closeWindow,
        markRead,
        markAllRead,
        setAutoOpen,
        start,
        stop,
    };
});
