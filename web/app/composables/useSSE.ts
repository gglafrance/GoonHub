interface SceneEventData {
    type: string;
    scene_id: number;
    data?: Record<string, unknown>;
}

type FieldExtractor = (event: SceneEventData) => Record<string, unknown>;

// Events that update scene fields
const SCENE_UPDATE_HANDLERS: Record<string, FieldExtractor> = {
    'scene:metadata_complete': (e) => ({
        duration: e.data?.duration,
        width: e.data?.width,
        height: e.data?.height,
        processing_status: 'processing',
    }),
    'scene:thumbnail_complete': (e) => ({
        thumbnail_path: e.data?.thumbnail_path,
    }),
    'scene:sprites_complete': (e) => ({
        vtt_path: e.data?.vtt_path,
        sprite_sheet_path: e.data?.sprite_sheet_path,
    }),
    'scene:completed': () => ({
        processing_status: 'completed',
    }),
    'scene:failed': (e) => ({
        processing_status: 'failed',
        processing_error: e.data?.error,
    }),
    'scene:cancelled': () => ({
        processing_status: 'cancelled',
    }),
    'scene:timed_out': () => ({
        processing_status: 'timed_out',
    }),
};

// Scan events routed through SSE
const SCAN_EVENTS = [
    'scan:progress',
    'scan:completed',
    'scan:failed',
    'scan:cancelled',
    'scan:video_added',
    'scan:video_removed',
    'scan:video_moved',
];

// Events that remove scenes from the store
const SCENE_REMOVE_EVENTS = ['scene:trashed', 'scene:deleted'];

// Events that restore scenes (trigger reload)
const SCENE_RESTORE_EVENTS = ['scene:restored'];

// Combine all event types for iteration
const EVENT_HANDLERS: Record<string, FieldExtractor> = SCENE_UPDATE_HANDLERS;

// Events dispatched to the listeners registered with onSSEEvent (features outside the scene
// store: social, presence...). Add the type here and in public/workers/sse-worker.js.
const LISTENER_EVENT_TYPES: readonly string[] = [
    ...SOCIAL_SSE_EVENTS,
    ...PRESENCE_SSE_EVENTS,
    ...TOGETHER_SSE_EVENTS,
    ...MESSAGE_SSE_EVENTS,
    NAV_LAYOUT_SSE_EVENT,
    ...WHATS_NEW_SSE_EVENTS,
    WATCH_LATER_SSE_EVENT,
    ...FEED_SSE_EVENTS,
    ...PLAYLIST_COLLAB_SSE_EVENTS,
    MOSAIC_SSE_EVENT,
    ...SWIPE_SSE_EVENTS,
    LIBRARY_MAP_SSE_EVENT,
    APPEARANCE_DEFAULT_SSE_EVENT,
    APPEARANCE_SSE_EVENT,
    INVITE_SSE_EVENT,
    ...TORRENT_SSE_EVENTS,
    INTEGRITY_SSE_EVENT,
    TV_SSE_EVENT,
    ...TV_LIVE_SSE_EVENTS,
];

export interface SSEListenerEvent {
    type: string;
    data?: Record<string, unknown>;
}

type SSEListener = (event: SSEListenerEvent) => void;

const sseListeners = new Map<string, Set<SSEListener>>();

/**
 * Listens to an SSE event type (one of LISTENER_EVENT_TYPES) in this tab, whatever the
 * transport (shared worker, leader tab, direct stream). Returns the unsubscribe function.
 */
export function onSSEEvent(eventType: string, listener: SSEListener): () => void {
    let set = sseListeners.get(eventType);
    if (!set) {
        set = new Set();
        sseListeners.set(eventType, set);
    }
    set.add(listener);
    return () => {
        sseListeners.get(eventType)?.delete(listener);
    };
}

function dispatchToListeners(eventType: string, event: SSEListenerEvent) {
    for (const listener of sseListeners.get(eventType) ?? []) {
        try {
            listener(event);
        } catch {
            // a failing listener must not break the others nor the stream
        }
    }
}

function handleSSEEvent(
    eventType: string,
    rawData: string,
    sceneStore: ReturnType<typeof useSceneStore>,
) {
    const event: SceneEventData = JSON.parse(rawData);

    if (LISTENER_EVENT_TYPES.includes(eventType)) {
        dispatchToListeners(eventType, { type: eventType, data: event.data });
        return;
    }

    // Handle scene removal events (trashed or deleted)
    if (SCENE_REMOVE_EVENTS.includes(eventType)) {
        sceneStore.removeScene(event.scene_id);
        return;
    }

    // Scene restore events: nothing to reload (no page shows the scene store list, see
    // stores/scenes.ts: reloading it was a request per tab for nothing)
    if (SCENE_RESTORE_EVENTS.includes(eventType)) return;

    // Handle scan events
    if (SCAN_EVENTS.includes(eventType)) {
        const scanStore = useScanStore();
        if (eventType === 'scan:progress') {
            scanStore.updateProgress(
                event.data as unknown as import('~/types/scan').ScanProgressEvent,
            );
        } else if (eventType === 'scan:completed') {
            scanStore.markCompleted();
        } else if (eventType === 'scan:failed') {
            scanStore.markFailed((event.data?.error_message as string) ?? 'Unknown error');
        } else if (eventType === 'scan:cancelled') {
            scanStore.markCancelled();
        }
        return;
    }

    // Handle scene update events
    const handler = EVENT_HANDLERS[eventType];
    if (!handler) return;

    sceneStore.updateSceneFields(event.scene_id, handler(event));
}

function supportsSharedWorker(): boolean {
    return (
        typeof SharedWorker !== 'undefined' &&
        typeof BroadcastChannel !== 'undefined' &&
        window.isSecureContext
    );
}

function supportsBroadcastChannel(): boolean {
    return typeof BroadcastChannel !== 'undefined';
}

function useSSESharedWorker() {
    const authStore = useAuthStore();
    const sceneStore = useSceneStore();
    const jobStatusStore = useJobStatusStore();

    let channel: BroadcastChannel | null = null;
    let worker: SharedWorker | null = null;
    let joined = false;
    // the stream dropped: the live data is refreshed once it is back (see markReconnected)
    let resync = false;

    function onChannelMessage(e: MessageEvent) {
        const { type, eventType, data } = e.data;

        if (type === 'worker-ready') {
            channel?.postMessage({ type: 'tab-join' });
            channel?.postMessage({ type: 'connect' });
        } else if (type === 'sse-event') {
            if (eventType === 'jobs:status') {
                jobStatusStore.applyStatusPayload(data);
                jobStatusStore.setConnected(true);
            } else {
                handleSSEEvent(eventType, data, sceneStore);
            }
        } else if (type === 'sse-connected') {
            jobStatusStore.setConnected(true);
            if (resync) {
                resync = false;
                jobStatusStore.markReconnected();
            }
        } else if (type === 'sse-reconnecting') {
            // sent on every failed attempt while the server is down: the refresh waits for
            // the stream to be back, so it runs once and gets the data missed meanwhile
            jobStatusStore.setConnected(false);
            resync = true;
        }
    }

    function onBeforeUnload() {
        if (channel && joined) {
            channel.postMessage({ type: 'tab-leave' });
            joined = false;
        }
    }

    function connect() {
        if (!authStore.isAuthenticated) return;
        disconnect();

        const workerUrl = new URL('/workers/sse-worker.js', window.location.origin).href;

        try {
            worker = new SharedWorker(workerUrl, { name: 'sse-worker' });
            worker.onerror = () => {};

            channel = new BroadcastChannel('sse-events');
            channel.onmessage = onChannelMessage;
            joined = true;

            window.addEventListener('beforeunload', onBeforeUnload);
        } catch {
            // SharedWorker failed, fallback mode will be used on next page load
        }
    }

    function disconnect() {
        window.removeEventListener('beforeunload', onBeforeUnload);

        if (channel) {
            if (joined) {
                channel.postMessage({ type: 'tab-leave' });
                joined = false;
            }
            channel.onmessage = null;
            channel.close();
            channel = null;
        }

        if (worker) {
            worker = null;
        }
    }

    function disconnectAll() {
        if (channel) {
            channel.postMessage({ type: 'disconnect' });
        }
        disconnect();
    }

    return { connect, disconnect: disconnectAll };
}

function useSSELeaderElection() {
    const authStore = useAuthStore();
    const sceneStore = useSceneStore();
    const jobStatusStore = useJobStatusStore();

    const tabId = Math.random().toString(36).slice(2) + Date.now().toString(36);
    let channel: BroadcastChannel | null = null;
    let eventSource: EventSource | null = null;
    let role: 'init' | 'electing' | 'leader' | 'follower' = 'init';
    let electionTimer: ReturnType<typeof setTimeout> | null = null;
    let heartbeatInterval: ReturnType<typeof setInterval> | null = null;
    let heartbeatTimeout: ReturnType<typeof setTimeout> | null = null;
    let reconnectTimer: ReturnType<typeof setTimeout> | null = null;
    let reconnectDelay = 1000;
    const maxReconnectDelay = 30000;
    // the stream dropped: the live data is refreshed once it is back (see markReconnected)
    let resync = false;

    function resynced() {
        if (!resync) return;
        resync = false;
        jobStatusStore.markReconnected();
    }

    function dispatchEvent(eventType: string, data: string) {
        if (eventType === 'jobs:status') {
            jobStatusStore.applyStatusPayload(data);
            jobStatusStore.setConnected(true);
        } else {
            handleSSEEvent(eventType, data, sceneStore);
        }
    }

    function openEventSource() {
        closeEventSource();

        const url = '/api/v1/events';
        eventSource = new EventSource(url, { withCredentials: true });

        eventSource.onopen = () => {
            reconnectDelay = 1000;
            jobStatusStore.setConnected(true);
            resynced();
            channel?.postMessage({ type: 'sse-connected' });
        };

        eventSource.addEventListener('jobs:status', (e: MessageEvent) => {
            dispatchEvent('jobs:status', e.data);
            channel?.postMessage({ type: 'sse-event', eventType: 'jobs:status', data: e.data });
        });

        for (const eventType of Object.keys(EVENT_HANDLERS)) {
            eventSource.addEventListener(eventType, (e: MessageEvent) => {
                dispatchEvent(eventType, e.data);
                channel?.postMessage({ type: 'sse-event', eventType, data: e.data });
            });
        }

        for (const eventType of [...SCAN_EVENTS, ...LISTENER_EVENT_TYPES]) {
            eventSource.addEventListener(eventType, (e: MessageEvent) => {
                dispatchEvent(eventType, e.data);
                channel?.postMessage({ type: 'sse-event', eventType, data: e.data });
            });
        }

        eventSource.onerror = () => {
            eventSource?.close();
            eventSource = null;
            jobStatusStore.setConnected(false);
            resync = true;
            channel?.postMessage({ type: 'sse-reconnecting' });
            scheduleReconnect();
        };
    }

    function closeEventSource() {
        if (reconnectTimer) {
            clearTimeout(reconnectTimer);
            reconnectTimer = null;
        }
        if (eventSource) {
            eventSource.close();
            eventSource = null;
        }
        reconnectDelay = 1000;
    }

    function scheduleReconnect() {
        if (!authStore.isAuthenticated || role !== 'leader') return;

        reconnectTimer = setTimeout(() => {
            reconnectTimer = null;
            if (role === 'leader') openEventSource();
        }, reconnectDelay);

        reconnectDelay = Math.min(reconnectDelay * 2, maxReconnectDelay);
    }

    function promoteToLeader() {
        role = 'leader';
        startHeartbeat();
        openEventSource();
    }

    function demoteToFollower() {
        role = 'follower';
        stopHeartbeat();
        closeEventSource();
        resetHeartbeatTimeout();
    }

    function startHeartbeat() {
        stopHeartbeat();
        channel?.postMessage({ type: 'leader-heartbeat', tabId });
        heartbeatInterval = setInterval(() => {
            channel?.postMessage({ type: 'leader-heartbeat', tabId });
        }, 5000);
    }

    function stopHeartbeat() {
        if (heartbeatInterval) {
            clearInterval(heartbeatInterval);
            heartbeatInterval = null;
        }
    }

    function resetHeartbeatTimeout() {
        if (heartbeatTimeout) clearTimeout(heartbeatTimeout);
        heartbeatTimeout = setTimeout(() => {
            heartbeatTimeout = null;
            if (role === 'follower') startElection();
        }, 10000);
    }

    function clearElectionTimer() {
        if (electionTimer) {
            clearTimeout(electionTimer);
            electionTimer = null;
        }
    }

    function startElection() {
        role = 'electing';
        clearElectionTimer();

        channel?.postMessage({ type: 'announce', tabId });

        const jitter = 200 + Math.random() * 300;
        electionTimer = setTimeout(() => {
            if (role !== 'electing') return;
            channel?.postMessage({ type: 'claim-leader', tabId });

            electionTimer = setTimeout(() => {
                if (role !== 'electing') return;
                promoteToLeader();
            }, 200);
        }, jitter);
    }

    function onChannelMessage(e: MessageEvent) {
        const msg = e.data;

        switch (msg.type) {
            case 'leader-heartbeat':
                if (role === 'electing') {
                    clearElectionTimer();
                    demoteToFollower();
                } else if (role === 'follower') {
                    resetHeartbeatTimeout();
                } else if (role === 'leader' && msg.tabId !== tabId) {
                    if (tabId > msg.tabId) {
                        demoteToFollower();
                    }
                }
                break;

            case 'claim-leader':
                if (role === 'electing' && msg.tabId < tabId) {
                    clearElectionTimer();
                    demoteToFollower();
                }
                break;

            case 'announce':
                if (role === 'leader') {
                    channel?.postMessage({ type: 'leader-heartbeat', tabId });
                }
                break;

            case 'leader-leaving':
                if (role === 'follower') {
                    if (heartbeatTimeout) clearTimeout(heartbeatTimeout);
                    heartbeatTimeout = null;
                    startElection();
                }
                break;

            case 'sse-event':
                if (role === 'follower') {
                    dispatchEvent(msg.eventType, msg.data);
                }
                break;

            case 'sse-connected':
                if (role === 'follower') {
                    jobStatusStore.setConnected(true);
                    resynced();
                }
                break;

            case 'sse-reconnecting':
                // sent on every failed attempt while the server is down: the refresh waits
                // for the stream to be back, so it runs once and gets the data missed meanwhile
                if (role === 'follower') {
                    jobStatusStore.setConnected(false);
                    resync = true;
                }
                break;

            case 'disconnect-all':
                disconnect();
                break;
        }
    }

    function onBeforeUnload() {
        if (role === 'leader') {
            channel?.postMessage({ type: 'leader-leaving', tabId });
        }
    }

    function connect() {
        if (!authStore.isAuthenticated) return;
        disconnect();

        channel = new BroadcastChannel('sse-leader');
        channel.onmessage = onChannelMessage;

        window.addEventListener('beforeunload', onBeforeUnload);

        startElection();
    }

    function disconnect() {
        window.removeEventListener('beforeunload', onBeforeUnload);

        clearElectionTimer();
        stopHeartbeat();
        if (heartbeatTimeout) {
            clearTimeout(heartbeatTimeout);
            heartbeatTimeout = null;
        }
        closeEventSource();

        if (channel) {
            channel.onmessage = null;
            channel.close();
            channel = null;
        }

        role = 'init';
    }

    function disconnectAll() {
        channel?.postMessage({ type: 'disconnect-all' });
        disconnect();
    }

    return { connect, disconnect: disconnectAll };
}

function useSSEFallback() {
    const authStore = useAuthStore();
    const sceneStore = useSceneStore();
    const jobStatusStore = useJobStatusStore();

    let eventSource: EventSource | null = null;
    let reconnectTimer: ReturnType<typeof setTimeout> | null = null;
    let reconnectDelay = 1000;
    const maxReconnectDelay = 30000;
    // the stream dropped: the live data is refreshed once it is back (see markReconnected)
    let resync = false;

    function connect() {
        if (!authStore.isAuthenticated) return;
        disconnect();

        const url = '/api/v1/events';
        eventSource = new EventSource(url, { withCredentials: true });

        eventSource.onopen = () => {
            reconnectDelay = 1000;
            jobStatusStore.setConnected(true);
            if (resync) {
                resync = false;
                jobStatusStore.markReconnected();
            }
        };

        eventSource.addEventListener('jobs:status', (e: MessageEvent) => {
            jobStatusStore.applyStatusPayload(e.data);
            jobStatusStore.setConnected(true);
        });

        // Scene update handlers
        for (const [eventType, handler] of Object.entries(EVENT_HANDLERS)) {
            eventSource.addEventListener(eventType, (e: MessageEvent) => {
                const event: SceneEventData = JSON.parse(e.data);
                sceneStore.updateSceneFields(event.scene_id, handler(event));
            });
        }

        // Scan event handlers and the onSSEEvent listeners
        for (const eventType of [...SCAN_EVENTS, ...LISTENER_EVENT_TYPES]) {
            eventSource.addEventListener(eventType, (e: MessageEvent) => {
                handleSSEEvent(eventType, e.data, sceneStore);
            });
        }

        // Scene remove handlers (trash, delete)
        for (const eventType of SCENE_REMOVE_EVENTS) {
            eventSource.addEventListener(eventType, (e: MessageEvent) => {
                const event: SceneEventData = JSON.parse(e.data);
                sceneStore.removeScene(event.scene_id);
            });
        }

        eventSource.onerror = () => {
            eventSource?.close();
            eventSource = null;
            jobStatusStore.setConnected(false);
            resync = true;
            scheduleReconnect();
        };
    }

    function disconnect() {
        if (reconnectTimer) {
            clearTimeout(reconnectTimer);
            reconnectTimer = null;
        }
        if (eventSource) {
            eventSource.close();
            eventSource = null;
        }
        reconnectDelay = 1000;
    }

    function scheduleReconnect() {
        if (!authStore.isAuthenticated) return;

        reconnectTimer = setTimeout(() => {
            reconnectTimer = null;
            connect();
        }, reconnectDelay);

        reconnectDelay = Math.min(reconnectDelay * 2, maxReconnectDelay);
    }

    return { connect, disconnect };
}

export const useSSE = () => {
    if (import.meta.client && supportsSharedWorker()) {
        return useSSESharedWorker();
    }
    if (import.meta.client && supportsBroadcastChannel()) {
        return useSSELeaderElection();
    }
    return useSSEFallback();
};
