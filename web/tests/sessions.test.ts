import { describe, expect, test } from 'bun:test';
import { filterSessions, sessionDeviceIcon, sortSessions } from '../app/utils/sessions';
import type { UserSession } from '../app/types/sessions';

const session = (over: Partial<UserSession>): UserSession => ({
    id: 'x',
    user_id: 1,
    current: false,
    device: 'Firefox on Windows',
    browser: 'Firefox',
    os: 'Windows',
    device_type: 'desktop',
    user_agent: '',
    ip: '10.0.0.1',
    created_at: '2026-11-01T10:00:00Z',
    last_seen_at: '2026-11-01T10:00:00Z',
    expires_at: '2027-11-01T10:00:00Z',
    legacy: false,
    ...over,
});

describe('sessionDeviceIcon', () => {
    test('one icon per kind of device, a globe otherwise', () => {
        expect(sessionDeviceIcon('mobile')).toBe('heroicons:device-phone-mobile');
        expect(sessionDeviceIcon('tablet')).toBe('heroicons:device-tablet');
        expect(sessionDeviceIcon('desktop')).toBe('heroicons:computer-desktop');
        expect(sessionDeviceIcon('toaster')).toBe('heroicons:globe-alt');
        expect(sessionDeviceIcon(undefined)).toBe('heroicons:globe-alt');
    });
});

describe('sortSessions', () => {
    test('the current session first, then the most recently active', () => {
        const old = session({ id: 'old', last_seen_at: '2026-11-01T10:00:00Z' });
        const recent = session({ id: 'recent', last_seen_at: '2026-11-30T10:00:00Z' });
        const current = session({
            id: 'current',
            current: true,
            last_seen_at: '2026-10-01T10:00:00Z',
        });
        expect(sortSessions([old, current, recent]).map((s) => s.id)).toEqual([
            'current',
            'recent',
            'old',
        ]);
    });
});

describe('filterSessions', () => {
    const list = [
        session({ id: 'a', username: 'alice', device: 'Safari on iPhone', ip: '1.2.3.4' }),
        session({ id: 'b', username: 'bob', ip: '5.6.7.8', country: 'FR' }),
    ];
    test('matches the user, device, IP and country, case-insensitive', () => {
        expect(filterSessions(list, 'ALI').map((s) => s.id)).toEqual(['a']);
        expect(filterSessions(list, 'iphone').map((s) => s.id)).toEqual(['a']);
        expect(filterSessions(list, '5.6').map((s) => s.id)).toEqual(['b']);
        expect(filterSessions(list, 'fr').map((s) => s.id)).toEqual(['b']);
        expect(filterSessions(list, '  ').length).toBe(2);
    });
});
