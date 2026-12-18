// Display helpers of the active sessions (docs/SESSIONS.md). Tests in web/tests/sessions.test.ts.
import type { SessionDeviceType, UserSession } from '~/types/sessions';

const DEVICE_ICONS: Record<SessionDeviceType, string> = {
    desktop: 'heroicons:computer-desktop',
    mobile: 'heroicons:device-phone-mobile',
    tablet: 'heroicons:device-tablet',
    unknown: 'heroicons:globe-alt',
};

/** Icon of a kind of device. */
export function sessionDeviceIcon(type: SessionDeviceType | string | undefined): string {
    return DEVICE_ICONS[(type ?? 'unknown') as SessionDeviceType] ?? DEVICE_ICONS.unknown;
}

/** The current session first, then the most recently active ones. */
export function sortSessions(sessions: readonly UserSession[]): UserSession[] {
    return [...sessions].sort((a, b) => {
        if (a.current !== b.current) return a.current ? -1 : 1;
        return Date.parse(b.last_seen_at) - Date.parse(a.last_seen_at);
    });
}

/** Sessions matching a search on the username, device, IP or country (admin list). */
export function filterSessions(sessions: readonly UserSession[], query: string): UserSession[] {
    const q = query.trim().toLowerCase();
    if (!q) return [...sessions];
    return sessions.filter((s) =>
        [s.username, s.device, s.ip, s.country].some((v) => v?.toLowerCase().includes(q)),
    );
}
