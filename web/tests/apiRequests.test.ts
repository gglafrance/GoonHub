import { afterEach, beforeEach, describe, expect, test } from 'bun:test';
import { readResponseBody } from '../app/utils/apiResponse';
import * as core from '../app/composables/api/useApiCore';
import { useApiMarkerLabels } from '../app/composables/api/useApiMarkerLabels';
import { useApiMessages } from '../app/composables/api/useApiMessages';
import { useApiPlaylistCollab } from '../app/composables/api/useApiPlaylistCollab';
import { useApiPresence } from '../app/composables/api/useApiPresence';
import { useApiSwipe } from '../app/composables/api/useApiSwipe';
import { useApiTorrentRss } from '../app/composables/api/useApiTorrentRss';
import { useApiTorrents } from '../app/composables/api/useApiTorrents';
import { useApiWebhooks } from '../app/composables/api/useApiWebhooks';
import { useApiWhatsNew } from '../app/composables/api/useApiWhatsNew';

// What the domain composables send, and what they do with the answer.
const globals = globalThis as Record<string, unknown>;
const saved: Record<string, unknown> = {};
let calls: { url: string; init: Record<string, unknown> }[] = [];
let answer: () => Response;
let loggedOut = 0;

const stubs: Record<string, unknown> = {
    ...core,
    readResponseBody,
    useAuthStore: () => ({ invalidateValidation: () => {}, logout: () => loggedOut++ }),
    fetch: async (url: string, init: RequestInit) => {
        // An option set to undefined is an option not given
        const given = Object.entries(init).filter(([, value]) => value !== undefined);
        calls.push({ url, init: Object.fromEntries(given) });
        return answer();
    },
};

beforeEach(() => {
    calls = [];
    loggedOut = 0;
    answer = () => Response.json({ ok: true });
    for (const key of Object.keys(stubs)) {
        saved[key] = globals[key];
        globals[key] = stubs[key];
    }
});
afterEach(() => {
    Object.assign(globals, saved);
});

const base = { headers: { 'Content-Type': 'application/json' }, credentials: 'include' };

describe('requests', () => {
    test('GET: headers and cookies, no body', async () => {
        await useApiTorrents().getTorrent(4);
        await useApiMessages().getConversation(7);
        await useApiWebhooks().fetchWebhooks();
        expect(calls[0]).toEqual({ url: '/api/v1/torrents/4', init: base });
        expect(calls[1]).toEqual({ url: '/api/v1/messages/conversations/7', init: base });
        expect(calls[2]!.url).toBe('/api/v1/admin/webhooks');
        expect(calls[2]!.init.body).toBeUndefined();
    });

    test('low priority requests of the header', async () => {
        await useApiTorrents().getStatus();
        await useApiMessages().getUnread();
        await useApiWhatsNew().getWhatsNewStatus();
        await useApiSwipe().fetchSummary();
        await useApiPlaylistCollab().fetchInvitations();
        expect(calls.map((c) => c.url)).toEqual([
            '/api/v1/torrents/status',
            '/api/v1/messages/unread',
            '/api/v1/whats-new/status',
            '/api/v1/swipe/summary',
            '/api/v1/playlists/invitations',
        ]);
        for (const { init } of calls) {
            expect(init).toMatchObject({ ...base, priority: 'low' });
            expect(init.body).toBeUndefined();
        }
    });

    test('a body is sent as JSON with the method', async () => {
        await useApiTorrents().setCategory([1, 2], 'x');
        await useApiMarkerLabels().updateMarkerLabel(3, { name: 'a', color: '#fff' });
        await useApiPresence().sendHeartbeat(true, 5);
        expect(calls).toEqual([
            {
                url: '/api/v1/torrents/category',
                init: { ...base, method: 'POST', body: '{"ids":[1,2],"category":"x"}' },
            },
            {
                url: '/api/v1/marker-labels/3',
                init: { ...base, method: 'PUT', body: '{"name":"a","color":"#fff"}' },
            },
            {
                url: '/api/v1/social/presence/heartbeat',
                init: {
                    ...base,
                    method: 'POST',
                    body: '{"active":true,"idle_seconds":5}',
                    priority: 'low',
                },
            },
        ]);
    });

    test('a method without body sends none', async () => {
        await useApiTorrentRss().syncFollows();
        await useApiTorrentRss().unfollow(3, true);
        await useApiPresence().clearActivity('t 1');
        expect(calls).toEqual([
            { url: '/api/v1/torrents/rss/follows/sync', init: { ...base, method: 'POST' } },
            {
                url: '/api/v1/torrents/rss/follows/3?keep_rule=true',
                init: { ...base, method: 'DELETE' },
            },
            {
                url: '/api/v1/social/presence/activity?tab_id=t%201',
                init: { ...base, method: 'DELETE', keepalive: true },
            },
        ]);
    });
});

describe('answers', () => {
    test('decoded JSON, null for 204', async () => {
        answer = () => Response.json({ id: 4 });
        expect(await useApiTorrents().getTorrent(4)).toMatchObject({ id: 4 });
        answer = () => new Response(null, { status: 204 });
        expect(await useApiPlaylistCollab().leave('u')).toBeNull();
    });

    test('an error carries the message, the status and the body', async () => {
        answer = () => Response.json({ error: 'Taken', code: 'CONFLICT' }, { status: 409 });
        const error = await useApiMarkerLabels()
            .createMarkerLabel({ name: 'a' })
            .catch((e) => e);
        expect(error).toMatchObject({
            message: 'Taken',
            status: 409,
            body: { code: 'CONFLICT' },
        });
        answer = () => new Response('<html>', { status: 502 });
        await expect(useApiTorrents().getTorrent(4)).rejects.toThrow(
            'Request failed with status 502',
        );
        expect(loggedOut).toBe(0);
    });

    test('401 signs out', async () => {
        answer = () => Response.json({ error: 'expired' }, { status: 401 });
        await expect(useApiWebhooks().testWebhook(1)).rejects.toThrow('Unauthorized');
        expect(loggedOut).toBe(1);
    });
});
