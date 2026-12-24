import { afterEach, beforeEach, expect, test } from 'bun:test';
import { useApiActors } from '../app/composables/api/useApiActors';
import { useApiStudios } from '../app/composables/api/useApiStudios';

// "Select all N scenes" and the delete dialog list the scene ids page by page (100 per request)
const globals = globalThis as Record<string, unknown>;
const names = ['useApiCore', 'stripRestrictedSceneParams', 'hasMyPermission', 'fetch'];
const saved: Record<string, unknown> = {};
let urls: string[] = [];
const TOTAL = 230;

beforeEach(() => {
    urls = [];
    for (const name of names) saved[name] = globals[name];
    globals.useApiCore = () => ({
        fetchOptions: () => ({}),
        getAuthHeaders: () => ({}),
        handleResponse: (response: Response) => response.json(),
    });
    globals.stripRestrictedSceneParams = () => {};
    globals.hasMyPermission = () => true;
    globals.fetch = async (url: string) => {
        urls.push(url);
        const page = Number(new URL(url, 'http://x').searchParams.get('page'));
        const start = (page - 1) * 100;
        const count = Math.max(0, Math.min(100, TOTAL - start));
        const data = Array.from({ length: count }, (_, i) => ({ id: start + i + 1 }));
        return Response.json({ data, total: TOTAL });
    };
});
afterEach(() => {
    Object.assign(globals, saved);
});

const everyId = Array.from({ length: TOTAL }, (_, i) => i + 1);

test('every scene of an actor or a studio, page by page', async () => {
    expect(await useApiActors().fetchAllActorSceneIDs('u1', 'Some One')).toEqual(everyId);
    expect(await useApiStudios().fetchAllStudioSceneIDs('u2', 'A & B')).toEqual(everyId);
    expect(urls).toEqual([
        '/api/v1/scenes?page=1&limit=100&actors=Some+One',
        '/api/v1/scenes?page=2&limit=100&actors=Some+One',
        '/api/v1/scenes?page=3&limit=100&actors=Some+One',
        '/api/v1/scenes?page=1&limit=100&studio=A+%26+B',
        '/api/v1/scenes?page=2&limit=100&studio=A+%26+B',
        '/api/v1/scenes?page=3&limit=100&studio=A+%26+B',
    ]);
});

test('with a search: only the scenes it finds ("Select all" of a filtered list)', async () => {
    await useApiActors().fetchAllActorSceneIDs('u1', 'A', 'beach day');
    await useApiStudios().fetchAllStudioSceneIDs('u2', 'B', 'beach');
    expect(urls).toHaveLength(6);
    for (const url of urls.slice(0, 3)) expect(url).toContain('&actors=A&q=beach+day');
    for (const url of urls.slice(3)) expect(url).toContain('&studio=B&q=beach');
});
