import type {
    PlaylistAccess,
    PlaylistCollabCandidate,
    PlaylistCollaborator,
    PlaylistCollaboratorRole,
    PlaylistInvitation,
} from '~/types/playlist';

/**
 * Collaborative playlists (docs/COLLABORATIVE_PLAYLISTS.md): collaborators, invitations,
 * leaving. Errors carry `status` and `body.code` (useApiCore).
 */
export const useApiPlaylistCollab = () => {
    const { fetchOptions, getAuthHeaders, handleResponse } = useApiCore();

    const get = async <T>(url: string, init: RequestInit = {}): Promise<T> => {
        const response = await fetch(url, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
            ...init,
        });
        return handleResponse(response);
    };

    const send = async <T>(method: string, url: string, body?: unknown): Promise<T> => {
        const response = await fetch(url, {
            method,
            headers: getAuthHeaders(),
            body: body === undefined ? undefined : JSON.stringify(body),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const base = (uuid: string) => `/api/v1/playlists/${encodeURIComponent(uuid)}`;

    /** The signed-in user's pending invitations, newest first. */
    const fetchInvitations = async (): Promise<PlaylistInvitation[]> =>
        (await get<{ data: PlaylistInvitation[] }>('/api/v1/playlists/invitations', LOW_PRIORITY))
            .data ?? [];

    /** Collaborators of a playlist (pending invitations for the owner and managers). */
    const fetchCollaborators = (uuid: string) =>
        get<{ data: PlaylistCollaborator[]; access: PlaylistAccess }>(
            `${base(uuid)}/collaborators`,
        );

    /** Users to pick in the invitation dialog: friends first, others with a search. */
    const fetchCandidates = async (uuid: string, q = ''): Promise<PlaylistCollabCandidate[]> => {
        const qs = q ? `?q=${encodeURIComponent(q)}` : '';
        return (
            (
                await get<{ data: PlaylistCollabCandidate[] }>(
                    `${base(uuid)}/collaborators/candidates${qs}`,
                )
            ).data ?? []
        );
    };

    const invite = (uuid: string, userId: number, role: PlaylistCollaboratorRole) =>
        send<PlaylistCollaborator>('POST', `${base(uuid)}/collaborators`, {
            user_id: userId,
            role,
        });

    const setRole = (uuid: string, userId: number, role: PlaylistCollaboratorRole) =>
        send<PlaylistCollaborator>('PATCH', `${base(uuid)}/collaborators/${userId}`, { role });

    /** Removes a collaborator or revokes an invitation. */
    const remove = (uuid: string, userId: number) =>
        send<null>('DELETE', `${base(uuid)}/collaborators/${userId}`);

    const accept = (uuid: string) =>
        send<PlaylistCollaborator>('POST', `${base(uuid)}/invitation/accept`);

    const decline = (uuid: string) => send<null>('POST', `${base(uuid)}/invitation/decline`);

    const leave = (uuid: string) => send<null>('POST', `${base(uuid)}/leave`);

    return {
        fetchInvitations,
        fetchCollaborators,
        fetchCandidates,
        invite,
        setRole,
        remove,
        accept,
        decline,
        leave,
    };
};
