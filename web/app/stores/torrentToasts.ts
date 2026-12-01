import type { TorrentNotifySettings } from '~/types/torrentOps';
import type { TorrentToast } from '~/utils/torrentHealth';

/**
 * Live toasts of the qBittorrent integration (torrents:view holders): a torrent completed,
 * scenes imported from a torrent, a torrent in error, the disk guard stopped or started
 * downloads. Which ones are shown is set in Settings > Torrents > Operations. Started by
 * the header (HeaderLiveSources) while the integration is enabled.
 */
export const useTorrentToastsStore = defineStore('torrentToasts', () => {
    const toasts = ref<TorrentToast[]>([]);
    const settings = ref<TorrentNotifySettings>({
        completed: true,
        imported: true,
        error: true,
        disk_guard: true,
    });
    let unsubs: (() => void)[] = [];
    let seq = 0;

    async function loadSettings() {
        try {
            settings.value = await useApiTorrentOps().getNotifySettings();
        } catch {
            // integration off or no permission: keep the defaults
        }
    }

    function dismiss(id: number) {
        toasts.value = toasts.value.filter((t) => t.id !== id);
    }

    function push(type: string, data: Record<string, unknown> | undefined) {
        const toast = torrentToastOf(type, data, settings.value);
        if (!toast) return;
        const t: TorrentToast = { id: ++seq, ...toast };
        toasts.value = [...toasts.value.slice(-2), t];
        setTimeout(() => dismiss(t.id), 6000);
    }

    function start() {
        if (unsubs.length) return;
        unsubs = TORRENT_TOAST_EVENTS.map((type) =>
            onSSEEvent(type, (e) => push(type, (e.data ?? undefined) as Record<string, unknown>)),
        );
        loadSettings();
    }

    function stop() {
        for (const u of unsubs) u();
        unsubs = [];
        toasts.value = [];
    }

    return { toasts, settings, start, stop, dismiss, loadSettings };
});
