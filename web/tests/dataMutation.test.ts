import { describe, expect, test } from 'bun:test';
import { isDataMutation } from '../app/utils/dataMutation';

const origin = 'http://localhost:8080';
const mutates = (method: string, path: string) => isDataMutation(method, origin + path, origin);

describe('isDataMutation', () => {
    test('reads never change the library data', () => {
        expect(mutates('GET', '/api/v1/scenes/1')).toBe(false);
        expect(mutates('HEAD', '/api/v1/scenes/1/transcode')).toBe(false);
    });

    test('edits of the library data do', () => {
        expect(mutates('PUT', '/api/v1/scenes/1')).toBe(true);
        expect(mutates('POST', '/api/v1/scenes/1/like')).toBe(true);
        expect(mutates('POST', '/api/v1/scenes/1/tags')).toBe(true);
        expect(mutates('PATCH', '/api/v1/settings')).toBe(true);
        // a ranking turned into star ratings
        expect(mutates('POST', '/api/v1/duels/ranking/scene/ratings')).toBe(true);
        expect(mutates('POST', '/api/v1/messages/conversations/3/messages')).toBe(true);
    });

    test('background reports while browsing or watching do not', () => {
        expect(mutates('POST', '/api/v1/scenes/12/watch')).toBe(false);
        expect(mutates('POST', '/api/v1/scenes/12/heatmap')).toBe(false);
        expect(mutates('POST', '/api/v1/social/presence/heartbeat')).toBe(false);
        expect(mutates('PUT', '/api/v1/social/presence/activity')).toBe(false);
        expect(mutates('DELETE', '/api/v1/social/presence/activity?tab_id=abc')).toBe(false);
        expect(mutates('POST', '/api/v1/messages/conversations/3/read')).toBe(false);
        expect(mutates('POST', '/api/v1/messages/conversations/3/typing')).toBe(false);
        expect(mutates('POST', '/api/v1/whats-new/read')).toBe(false);
        expect(mutates('POST', '/api/v1/duels/sessions/abc/results')).toBe(false);
        expect(mutates('PUT', '/api/v1/playlists/abc-1/progress')).toBe(false);
        expect(mutates('POST', '/api/v1/auth/logout')).toBe(false);
    });

    test('only the exact report endpoints are left out', () => {
        expect(mutates('PUT', '/api/v1/social/presence/settings')).toBe(true);
        expect(mutates('DELETE', '/api/v1/scenes/12/heatmap/extra')).toBe(true);
    });

    test('requests to another host or outside the API are ignored', () => {
        expect(isDataMutation('POST', 'https://example.com/api/v1/scenes/1', origin)).toBe(false);
        expect(mutates('POST', '/thumbnails/1')).toBe(false);
    });
});
