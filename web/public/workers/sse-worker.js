'use strict';

var SSE_URL = '/api/v1/events';
var CHANNEL_NAME = 'sse-events';

var eventSource = null;
var tabCount = 0;
var reconnectTimer = null;
var reconnectDelay = 1000;
var maxReconnectDelay = 30000;
var channel = null;

var SSE_EVENT_TYPES = [
    'scene:metadata_complete',
    'scene:thumbnail_complete',
    'scene:sprites_complete',
    'scene:completed',
    'scene:failed',
    'scene:cancelled',
    'scene:timed_out',
    'jobs:status',
    // integrity check result (integrity:view, see app/utils/integrity.ts)
    'scene:integrity_complete',
    // social events (targeted at the signed-in user, see app/utils/social.ts)
    'social:friend_request',
    'social:friend_request_cancelled',
    'social:friend_request_accepted',
    'social:followed',
    'social:friend_requests_changed',
    // presence (targeted, see app/utils/presence.ts)
    'presence:update',
    // public lobby count of Goon2gether (broadcast, see app/utils/together.ts)
    'together:public_count',
    // messages (targeted, see app/utils/messages.ts)
    'chat:message',
    'chat:message_updated',
    'chat:read',
    'chat:typing',
    'chat:conversation_updated',
    'chat:reaction',
    // header layout changed (targeted, see app/utils/navRegistry.ts)
    'settings:nav_layout',
    // What's new: read on another tab or device (targeted), announcements changed (broadcast),
    // see app/utils/whatsNew.ts
    'settings:whats_new',
    'whats_new:announcements',
    // watch later queue changed (targeted, see app/utils/watchLater.ts)
    'watch_later:changed',
    // friends activity feed: new activities, feed opened elsewhere (targeted, see app/utils/feed.ts)
    'feed:new',
    'feed:seen',
    // collaborative playlists (targeted, see app/utils/playlistCollab.ts)
    'playlist:changed',
    'playlist:invited',
    'playlist:invitations_changed',
    // TV channels, schedules or settings changed (broadcast, see app/utils/tv.ts)
    'tv:changed',
    // viewers, chat and reactions of the channel watched (targeted, see app/utils/tv.ts)
    'tv:viewers',
    'tv:chat',
    'tv:chat_deleted',
    'tv:reactions',
    // saved mosaics created, changed or deleted (targeted, see app/utils/mosaicCollections.ts)
    'mosaic:changed',
    // Swipe Match: invitations, matches, progress (targeted, see app/utils/swipe.ts)
    'swipe:invited',
    'swipe:invitations_changed',
    'swipe:match',
    'swipe:progress',
    'swipe:session',
    'swipe:removed',
    // the user watched something (targeted, see app/utils/libraryMap.ts)
    'library_map:changed',
    // tier lists created, changed or deleted (targeted, see app/utils/tierLists.ts)
    'tier_list:changed',
    // theme and accent (see app/utils/themes.ts): instance default (broadcast), own (targeted)
    'appearance:default',
    'settings:appearance',
    // account created through an invite (managers and the inviter, see app/utils/invites.ts)
    'invite:redeemed',
    // qBittorrent integration (torrents:view, see app/utils/torrentList.ts TORRENT_SSE_EVENTS)
    'torrent:status',
    'torrent:updated',
    'torrent:added',
    'torrent:removed',
    'torrent:completed',
    'torrent:resync',
    'torrent:transfer',
    // torrent ops feature (see app/utils/torrentHealth.ts TORRENT_OPS_SSE_EVENTS)
    'torrent:error',
    'torrent:imported',
    'torrent:disk_guard',
    'torrent:health',
    'torrent:throttle',
];

function broadcast(type, payload) {
    if (channel) {
        try {
            var msg = { type: type };
            if (payload) {
                for (var key in payload) {
                    msg[key] = payload[key];
                }
            }
            channel.postMessage(msg);
        } catch {
            /* broadcast errors are non-fatal */
        }
    }
}

function connectSSE() {
    if (eventSource) return;

    try {
        eventSource = new EventSource(SSE_URL, { withCredentials: true });

        eventSource.onopen = function () {
            reconnectDelay = 1000;
            broadcast('sse-connected', {});
        };

        for (var i = 0; i < SSE_EVENT_TYPES.length; i++) {
            (function (eventType) {
                eventSource.addEventListener(eventType, function (e) {
                    broadcast('sse-event', { eventType: eventType, data: e.data });
                });
            })(SSE_EVENT_TYPES[i]);
        }

        eventSource.onerror = function () {
            disconnectSSE();
            broadcast('sse-reconnecting', {});
            scheduleReconnect();
        };
    } catch {
        /* SSE connection errors are handled via reconnect */
    }
}

function disconnectSSE() {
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
    if (tabCount <= 0) return;

    reconnectTimer = setTimeout(function () {
        reconnectTimer = null;
        connectSSE();
    }, reconnectDelay);

    reconnectDelay = Math.min(reconnectDelay * 2, maxReconnectDelay);
}

function handleMessage(e) {
    var type = e.data.type;

    switch (type) {
        // 'tab-join' is ignored: tabs are counted in onconnect. Tabs only send it on
        // 'worker-ready', which a tab joining an already running worker never sees.
        case 'tab-leave':
            tabCount = Math.max(0, tabCount - 1);
            if (tabCount === 0) {
                disconnectSSE();
            }
            break;
        case 'connect':
            connectSSE();
            break;
        case 'disconnect':
            disconnectSSE();
            tabCount = 0;
            break;
    }
}

try {
    channel = new BroadcastChannel(CHANNEL_NAME);
    channel.onmessage = handleMessage;
    broadcast('worker-ready', {});
} catch {
    /* BroadcastChannel not available */
}

// Every `new SharedWorker()` in a tab fires connect exactly once, so count tabs here.
// Counting only on 'tab-join' undercounted: when the one counted tab closed, the stream
// was closed under the other tabs and their job status stopped updating.
self.onconnect = function (e) {
    var port = e.ports[0];
    if (port) {
        port.start();
    }
    tabCount++;
    connectSSE();
};
