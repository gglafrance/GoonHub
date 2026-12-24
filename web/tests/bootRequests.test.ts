import { describe, expect, test } from 'bun:test';
import { BOOT_REQUESTS_SCRIPT, takeBootRequests } from '../app/utils/bootRequests';

// Runs the inline script as a page would; returns the URLs it requested and its window
function run(pathname: string, stored: string | null, fetchFails = false) {
    const urls: string[] = [];
    const win: { __goonhubBoot?: Record<string, Promise<unknown>> } = {};
    const fakeFetch = (url: string, init: RequestInit) => {
        expect(init).toEqual({ credentials: 'include' });
        urls.push(url);
        return fetchFails ? Promise.reject(new Error('offline')) : Promise.resolve(url);
    };
    new Function('window', 'location', 'localStorage', 'fetch', BOOT_REQUESTS_SCRIPT)(
        win,
        { pathname },
        { getItem: (key: string) => (key === 'auth-store' ? stored : null) },
        fakeFetch,
    );
    return { urls, win };
}

const signedIn = JSON.stringify({ user: { id: 1 }, lastValidatedAt: 0 });

describe('BOOT_REQUESTS_SCRIPT', () => {
    test('sends the session check, the settings and the permissions when signed in', async () => {
        for (const path of ['/', '/watch/12', '/settings', '/shared', '/loginx']) {
            const { urls, win } = run(path, signedIn);
            expect(urls).toEqual([
                '/api/v1/auth/me',
                '/api/v1/settings',
                '/api/v1/auth/permissions',
            ]);
            expect(await win.__goonhubBoot!.me).toBe('/api/v1/auth/me' as unknown);
            expect(await win.__goonhubBoot!.settings).toBe('/api/v1/settings' as unknown);
            expect(await win.__goonhubBoot!.permissions).toBe(
                '/api/v1/auth/permissions' as unknown,
            );
        }
    });

    test('sends nothing on the pages without the auth middleware', () => {
        for (const path of ['/login', '/login/', '/share/abc', '/invite/abc']) {
            expect(run(path, signedIn)).toEqual({ urls: [], win: {} });
        }
    });

    test('sends nothing when signed out or when the stored session is unreadable', () => {
        for (const stored of [null, '{"user":null}', '{}', 'not json', '3']) {
            expect(run('/', stored)).toEqual({ urls: [], win: {} });
        }
    });

    test('a failed request is left to its reader', async () => {
        const { win } = run('/', signedIn, true);
        await expect(win.__goonhubBoot!.me).rejects.toThrow('offline');
    });
});

test('takeBootRequests gives the requests once', () => {
    const sent = { me: 1, settings: 2, permissions: 3 };
    (globalThis as Record<string, unknown>).__goonhubBoot = sent;
    expect(takeBootRequests() as unknown).toBe(sent);
    expect(takeBootRequests()).toBeNull();
});
