import type {
    AdminSessionsResponse,
    OwnSessionsResponse,
    RevokeSessionsResponse,
} from '~/types/sessions';

/**
 * Active sessions (docs/SESSIONS.md): one's own signed-in devices and, for the
 * administrators, those of every user.
 */
export const useApiSessions = () => {
    const { fetchOptions, getAuthHeaders, handleResponse } = useApiCore();

    const request = async <T>(url: string, init: RequestInit = {}): Promise<T> => {
        const response = await fetch(url, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
            ...init,
        });
        return (await handleResponse(response)) as T;
    };

    const fetchMySessions = () => request<OwnSessionsResponse>('/api/v1/auth/sessions');

    const revokeMySession = (id: string) =>
        request<RevokeSessionsResponse>(`/api/v1/auth/sessions/${encodeURIComponent(id)}`, {
            method: 'DELETE',
        });

    const revokeMyOtherSessions = () =>
        request<RevokeSessionsResponse>('/api/v1/auth/sessions/revoke-others', {
            method: 'POST',
        });

    const fetchAdminSessions = (userId?: number) => {
        const params = new URLSearchParams();
        if (userId) params.set('user_id', String(userId));
        const query = params.toString();
        return request<AdminSessionsResponse>(`/api/v1/admin/sessions${query ? `?${query}` : ''}`);
    };

    const revokeAdminSession = (id: string) =>
        request<RevokeSessionsResponse>(`/api/v1/admin/sessions/${encodeURIComponent(id)}`, {
            method: 'DELETE',
        });

    const revokeUserSessions = (userId: number) =>
        request<RevokeSessionsResponse>(`/api/v1/admin/users/${userId}/sessions`, {
            method: 'DELETE',
        });

    const revokeEveryone = () =>
        request<RevokeSessionsResponse>('/api/v1/admin/sessions/revoke-everyone', {
            method: 'POST',
            body: JSON.stringify({ confirm: true }),
        });

    return {
        fetchMySessions,
        revokeMySession,
        revokeMyOtherSessions,
        fetchAdminSessions,
        revokeAdminSession,
        revokeUserSessions,
        revokeEveryone,
    };
};
