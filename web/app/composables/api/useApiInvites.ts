import type { AuthResponse } from '~/types/auth';
import type {
    CreateInviteBody,
    CreatedInvite,
    InviteOptions,
    InvitePreview,
    InvitesResponse,
} from '~/types/invites';

/** Error of the public invite API, with its code (INVITE_EXPIRED, USERNAME_TAKEN...). */
export class InviteApiError extends Error {
    constructor(
        message: string,
        readonly status: number,
        readonly code?: string,
    ) {
        super(message);
    }
}

// Public routes: no session involved, a 401 must not sign anyone out
const publicRequest = async <T>(path: string, init?: RequestInit): Promise<T> => {
    const response = await fetch(path, { credentials: 'include', ...init });
    let body: unknown = null;
    try {
        body = await readResponseBody(response);
    } catch {
        // not JSON: the status says enough
    }
    if (!response.ok) {
        const err = (body ?? {}) as { error?: string; code?: string };
        throw new InviteApiError(
            err.error || `Request failed with status ${response.status}`,
            response.status,
            err.code,
        );
    }
    return body as T;
};

/**
 * Invitation links (docs/INVITES.md): management (invites:create, invites:manage_all) and
 * the public invite page (preview, sign-up).
 */
export const useApiInvites = () => {
    const { fetchOptions, getAuthHeaders, handleResponse } = useApiCore();

    const fetchInviteOptions = async (): Promise<InviteOptions> => {
        const response = await fetch('/api/v1/invites/options', {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const fetchInvites = async (
        scope: 'mine' | 'all',
        page: number,
        limit: number,
    ): Promise<InvitesResponse> => {
        const params = new URLSearchParams({ scope, page: String(page), limit: String(limit) });
        const response = await fetch(`/api/v1/invites?${params}`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const createInvite = async (body: CreateInviteBody): Promise<CreatedInvite> => {
        const response = await fetch('/api/v1/invites', {
            method: 'POST',
            headers: getAuthHeaders(),
            body: JSON.stringify(body),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const revokeInvite = async (id: number) => {
        const response = await fetch(`/api/v1/invites/${id}/revoke`, {
            method: 'POST',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const deleteInvite = async (id: number) => {
        const response = await fetch(`/api/v1/invites/${id}`, {
            method: 'DELETE',
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const fetchInvitePreview = (code: string) =>
        publicRequest<InvitePreview>(`/api/v1/invite-links/${encodeURIComponent(code)}`);

    const acceptInvite = (code: string, username: string, password: string) =>
        publicRequest<AuthResponse>(`/api/v1/invite-links/${encodeURIComponent(code)}/accept`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ username, password }),
        });

    return {
        fetchInviteOptions,
        fetchInvites,
        createInvite,
        revokeInvite,
        deleteInvite,
        fetchInvitePreview,
        acceptInvite,
    };
};
