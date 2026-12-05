/** Kind of device of a session, read from its user agent. */
export type SessionDeviceType = 'desktop' | 'mobile' | 'tablet' | 'unknown';

/** A signed-in device (docs/SESSIONS.md). */
export interface UserSession {
    id: string;
    user_id: number;
    /** Admin lists only */
    username?: string;
    /** The session of this browser */
    current: boolean;
    /** Friendly label: "Firefox on Windows" */
    device: string;
    browser: string;
    os: string;
    device_type: SessionDeviceType;
    user_agent: string;
    ip: string;
    /** ISO country code from the proxy, when the server is configured for it */
    country?: string;
    created_at: string;
    last_seen_at: string;
    expires_at: string;
    /** Signed in before session tracking: the device was first seen after the update */
    legacy: boolean;
}

/** GET /api/v1/auth/sessions */
export interface OwnSessionsResponse {
    sessions: UserSession[];
    current_id: string;
}

/** GET /api/v1/admin/sessions */
export interface AdminSessionsResponse {
    sessions: UserSession[];
    total: number;
}

/** Revocations: number of sessions signed out; current when it was this browser's. */
export interface RevokeSessionsResponse {
    revoked: number;
    current?: boolean;
}
