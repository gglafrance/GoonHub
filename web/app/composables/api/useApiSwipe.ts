import type {
    SwipeCandidate,
    SwipeConfig,
    SwipeCreateBody,
    SwipeDeck,
    SwipeMatch,
    SwipeRoomResult,
    SwipeSession,
    SwipeSettings,
    SwipeSummary,
    SwipeUndoResult,
    SwipeVote,
    SwipeVoteResult,
} from '~/types/swipe';

/**
 * Swipe Match (docs/SWIPE_MATCH.md): sessions, cards, votes, matches and the instance settings.
 * Errors carry `status` and `body.code` (SWIPE_*), see swipeErrorCode.
 */
export const useApiSwipe = () => {
    const { fetchOptions, getAuthHeaders, handleResponse } = useApiCore();

    const base = '/api/v1/swipe';
    const url = (id: string, rest = '') => `${base}/sessions/${encodeURIComponent(id)}${rest}`;

    const send = async (method: string, path: string, body?: unknown, init: RequestInit = {}) =>
        handleResponse(
            await fetch(path, {
                method,
                headers: getAuthHeaders(),
                ...fetchOptions(),
                ...init,
                ...(body === undefined ? {} : { body: JSON.stringify(body) }),
            }),
        );

    const fetchConfig = (): Promise<SwipeConfig> => send('GET', `${base}/config`);
    const fetchSummary = (): Promise<SwipeSummary> =>
        send('GET', `${base}/summary`, undefined, LOW_PRIORITY);

    /** Friends first, other users when searching (swipe:invite_any_user). */
    const fetchCandidates = async (q = '', session = ''): Promise<SwipeCandidate[]> => {
        const query = new URLSearchParams();
        if (q) query.set('q', q);
        if (session) query.set('session', session);
        const res = await send('GET', `${base}/candidates?${query}`);
        return res?.users ?? [];
    };

    const fetchSessions = async (): Promise<SwipeSession[]> =>
        (await send('GET', `${base}/sessions`))?.sessions ?? [];
    const createSession = (body: SwipeCreateBody): Promise<SwipeSession> =>
        send('POST', `${base}/sessions`, body);
    const fetchSession = (id: string): Promise<SwipeSession> => send('GET', url(id));
    const deleteSession = (id: string): Promise<void> => send('DELETE', url(id));
    const endSession = (id: string): Promise<SwipeSession> => send('POST', url(id, '/end'));
    const extendSession = (id: string, count: number): Promise<SwipeSession> =>
        send('POST', url(id, '/extend'), { count });
    const joinSession = (id: string): Promise<SwipeSession> => send('POST', url(id, '/join'));
    const leaveSession = (id: string): Promise<void> => send('POST', url(id, '/leave'));
    const invite = (id: string, userIds: number[], sendMessage: boolean): Promise<SwipeSession> =>
        send('POST', url(id, '/participants'), { user_ids: userIds, send_message: sendMessage });
    const removeParticipant = (id: string, userId: number): Promise<SwipeSession> =>
        send('DELETE', url(id, `/participants/${userId}`));

    const fetchDeck = (id: string, limit = SWIPE_DECK_PAGE): Promise<SwipeDeck> =>
        send('GET', url(id, `/deck?limit=${limit}`));
    /** Safe to send again after a network error: the same vote changes nothing. */
    const vote = (id: string, sceneId: number, value: SwipeVote): Promise<SwipeVoteResult> =>
        send('PUT', url(id, `/votes/${sceneId}`), { vote: value });
    const undo = (id: string, sceneId: number): Promise<SwipeUndoResult> =>
        send('POST', url(id, '/undo'), { scene_id: sceneId });

    const fetchMatches = async (id: string): Promise<SwipeMatch[]> =>
        (await send('GET', url(id, '/matches')))?.matches ?? [];
    /** Queues the matches in a lobby of the user, or in a new one (without lobbyId). */
    const watchTogether = (
        id: string,
        opts: { sceneIds?: number[]; lobbyId?: string } = {},
    ): Promise<SwipeRoomResult> =>
        send('POST', url(id, '/room'), { scene_ids: opts.sceneIds, lobby_id: opts.lobbyId });
    const joinRoom = (id: string): Promise<{ lobby_id: string }> =>
        send('POST', url(id, '/room/join'));

    const fetchSettings = (): Promise<SwipeSettings> => send('GET', '/api/v1/admin/swipe-settings');
    const updateSettings = (body: SwipeSettings): Promise<SwipeSettings> =>
        send('PUT', '/api/v1/admin/swipe-settings', body);

    return {
        fetchConfig,
        fetchSummary,
        fetchCandidates,
        fetchSessions,
        createSession,
        fetchSession,
        deleteSession,
        endSession,
        extendSession,
        joinSession,
        leaveSession,
        invite,
        removeParticipant,
        fetchDeck,
        vote,
        undo,
        fetchMatches,
        watchTogether,
        joinRoom,
        fetchSettings,
        updateSettings,
    };
};
