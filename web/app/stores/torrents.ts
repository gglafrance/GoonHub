import type {
    TorrentCategory,
    TorrentIntegrationStatus,
    TorrentListItem,
    TorrentTransfer,
    TorrentUpdatedEvent,
} from '~/types/torrents';

/**
 * qBittorrent integration state (docs/TORRENTS.md).
 * - Status (enabled, connected): started by the header (HeaderLiveSources) for torrents:view
 *   holders; the Torrents nav entry is hidden while the integration is disabled.
 * - The list (torrents keyed by torrent_id, categories, tags, trackers, transfer): started by
 *   the torrent pages (startList/stopList), kept live by the torrent:* events.
 */
export const useTorrentsStore = defineStore('torrents', () => {
    const status = ref<TorrentIntegrationStatus | null>(null);
    const enabled = computed(() => status.value?.enabled === true);

    const byId = shallowRef(new Map<string, TorrentListItem>());
    // bumped on every change of the map (its items are mutated in place)
    const version = ref(0);
    const categories = ref<TorrentCategory[]>([]);
    const tags = ref<string[]>([]);
    const trackers = ref<string[]>([]);
    const transfer = ref<TorrentTransfer | null>(null);
    const includeRemoved = ref(false);
    const loading = ref(false);
    const loaded = ref(false);
    const error = ref('');

    const torrents = computed<TorrentListItem[]>(() => {
        void version.value;
        return [...byId.value.values()];
    });

    let statusUnsubs: (() => void)[] = [];
    let listUnsubs: (() => void)[] = [];
    let listUsers = 0;
    let reloadTimer: ReturnType<typeof setTimeout> | null = null;
    let loadSeq = 0;

    async function refreshStatus() {
        try {
            status.value = await useApiTorrents().getStatus();
        } catch {
            // no permission or offline: keep the last known state
        }
    }

    /** Starts the status part (idempotent). */
    function startStatus() {
        if (statusUnsubs.length) return;
        statusUnsubs = [
            onSSEEvent(TORRENT_STATUS_EVENT, (e) => {
                const wasEnabled = enabled.value;
                const d = e.data ?? {};
                status.value = {
                    ...(status.value ?? { configured: true, torrent_count: 0 }),
                    enabled: d.enabled === true,
                    connected: d.connected === true,
                    error: typeof d.error === 'string' ? d.error : undefined,
                    busy: d.busy === true,
                    client_latency_ms:
                        typeof d.client_latency_ms === 'number'
                            ? d.client_latency_ms
                            : status.value?.client_latency_ms,
                } as TorrentIntegrationStatus;
                if (!wasEnabled && enabled.value && listUsers > 0) scheduleReload(0);
            }),
        ];
        refreshStatus();
    }

    function stopStatus() {
        for (const u of statusUnsubs) u();
        statusUnsubs = [];
        status.value = null;
    }

    async function load() {
        const seq = ++loadSeq;
        loading.value = true;
        try {
            const res = await useApiTorrents().list(includeRemoved.value);
            if (seq !== loadSeq) return;
            const map = new Map<string, TorrentListItem>();
            for (const t of res.torrents) map.set(t.torrent_id, t);
            byId.value = map;
            version.value++;
            categories.value = res.categories;
            tags.value = res.tags;
            trackers.value = res.trackers;
            transfer.value = res.transfer;
            status.value = res.status;
            error.value = '';
            loaded.value = true;
        } catch (e) {
            if (seq !== loadSeq) return;
            error.value = e instanceof Error ? e.message : 'Failed to load the torrents';
        } finally {
            if (seq === loadSeq) loading.value = false;
        }
    }

    /** Reloads the list soon (several events in a row give one request). */
    function scheduleReload(delay = 800) {
        if (reloadTimer) clearTimeout(reloadTimer);
        reloadTimer = setTimeout(() => {
            reloadTimer = null;
            load();
        }, delay);
    }

    function applyUpdate(data: TorrentUpdatedEvent) {
        if (applyTorrentUpdate(byId.value, data) > 0) version.value++;
    }

    /** Starts the live list (pages call it on mount, stopList on unmount). */
    function startList() {
        listUsers++;
        if (listUsers > 1) return;
        listUnsubs = [
            onSSEEvent(TORRENT_UPDATED_EVENT, (e) =>
                applyUpdate((e.data ?? {}) as TorrentUpdatedEvent),
            ),
            onSSEEvent(TORRENT_ADDED_EVENT, () => scheduleReload()),
            onSSEEvent(TORRENT_REMOVED_EVENT, () => scheduleReload()),
            onSSEEvent(TORRENT_RESYNC_EVENT, () => scheduleReload()),
            onSSEEvent(TORRENT_TRANSFER_EVENT, (e) => {
                if (e.data)
                    transfer.value = { ...(transfer.value ?? {}), ...e.data } as TorrentTransfer;
            }),
        ];
        load();
    }

    function stopList() {
        listUsers = Math.max(0, listUsers - 1);
        if (listUsers > 0) return;
        for (const u of listUnsubs) u();
        listUnsubs = [];
        if (reloadTimer) clearTimeout(reloadTimer);
        reloadTimer = null;
    }

    function setIncludeRemoved(v: boolean) {
        if (includeRemoved.value === v) return;
        includeRemoved.value = v;
        load();
    }

    /** After an SSE reconnection: events may have been missed. */
    function reconnected() {
        if (statusUnsubs.length) refreshStatus();
        if (listUsers > 0) scheduleReload(0);
    }

    function byDbId(id: number): TorrentListItem | undefined {
        void version.value;
        for (const t of byId.value.values()) if (t.id === id) return t;
        return undefined;
    }

    return {
        status,
        enabled,
        torrents,
        version,
        categories,
        tags,
        trackers,
        transfer,
        includeRemoved,
        loading,
        loaded,
        error,
        startStatus,
        stopStatus,
        refreshStatus,
        startList,
        stopList,
        load,
        scheduleReload,
        setIncludeRemoved,
        reconnected,
        byDbId,
    };
});
