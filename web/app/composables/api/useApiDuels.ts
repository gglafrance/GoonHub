import type {
    DuelAnswer,
    DuelMode,
    DuelNext,
    DuelResult,
    DuelSession,
    DuelSettings,
    DuelSettingsResponse,
    DuelsConfig,
    DuelUndo,
    ItemPool,
    ItemRank,
    PoolPreview,
    RankedItem,
    RankedType,
    RankingPage,
    RatingChange,
    RatingsPreview,
} from '~/types/duels';

/**
 * Duels (docs/DUELS.md, duels:use): sessions, answers, the personal ranking and its conversion
 * into star ratings, the items hidden from the duels; and the instance settings.
 */
export const useApiDuels = () => {
    const { fetchOptions, getAuthHeaders, handleResponse } = useApiCore();

    const send = async (method: string, path: string, body?: unknown, init: RequestInit = {}) =>
        handleResponse(
            await fetch(`/api/v1${path}`, {
                method,
                headers: getAuthHeaders(),
                ...fetchOptions(),
                ...init,
                ...(body === undefined ? {} : { body: JSON.stringify(body) }),
            }),
        );
    const session = (uuid: string, rest = '') =>
        `/duels/sessions/${encodeURIComponent(uuid)}${rest}`;

    const fetchConfig = (): Promise<DuelsConfig> =>
        send('GET', '/duels/config', undefined, LOW_PRIORITY);

    const previewPool = (item_type: RankedType, pool: ItemPool): Promise<PoolPreview> =>
        send('POST', '/duels/pool-preview', { item_type, pool });

    const fetchSessions = async (): Promise<DuelSession[]> => {
        const res: { sessions: DuelSession[] } = await send('GET', '/duels/sessions');
        return res.sessions ?? [];
    };

    const startSession = (body: {
        item_type: RankedType;
        mode: DuelMode;
        pool: ItemPool;
        size?: number;
        seeded?: boolean;
    }): Promise<DuelSession> => send('POST', '/duels/sessions', body);

    const deleteSession = async (uuid: string): Promise<void> => {
        await send('DELETE', session(uuid));
    };

    /** The next pairs; `exclude` holds those already shown or being answered. */
    const nextPairs = (
        uuid: string,
        count: number,
        exclude: [number, number][],
        allowRepeats: boolean,
    ): Promise<DuelNext> =>
        send('POST', session(uuid, '/next'), { count, exclude, allow_repeats: allowRepeats });

    /** Records an answer. The same clientId sent twice counts once (safe to send again). */
    const answerDuel = (
        uuid: string,
        clientId: string,
        leftId: number,
        rightId: number,
        result: DuelResult,
    ): Promise<DuelAnswer> =>
        send('POST', session(uuid, '/results'), {
            client_id: clientId,
            left_id: leftId,
            right_id: rightId,
            result,
        });

    /** Takes back an answer, which must be the last one of the session (0: the last one). */
    const undoDuel = (uuid: string, duelId = 0): Promise<DuelUndo> =>
        send('POST', session(uuid, '/undo'), { duel_id: duelId });

    const fetchRanking = (
        type: RankedType,
        page: number,
        limit: number,
        reliableOnly: boolean,
    ): Promise<RankingPage> => {
        const params = new URLSearchParams({ page: String(page), limit: String(limit) });
        if (reliableOnly) params.set('reliable', 'true');
        return send('GET', `/duels/ranking/${type}?${params}`);
    };

    const fetchRank = (type: RankedType, id: number): Promise<ItemRank> =>
        send('GET', `/duels/rank/${type}/${id}`);

    const previewRatings = (
        type: RankedType,
        min: number,
        max: number,
        overwrite: boolean,
    ): Promise<RatingsPreview> => {
        const params = new URLSearchParams({ min: String(min), max: String(max) });
        if (overwrite) params.set('overwrite', 'true');
        return send('GET', `/duels/ranking/${type}/ratings?${params}`);
    };

    /** Writes the ratings previewed; those changed since the preview are left alone. */
    const applyRatings = async (type: RankedType, changes: RatingChange[]): Promise<number> => {
        const res: { applied: number } = await send('POST', `/duels/ranking/${type}/ratings`, {
            changes: changes.map((c) => ({ id: c.item.id, current: c.current, rating: c.rating })),
        });
        return res.applied;
    };

    const fetchHidden = async (type: RankedType): Promise<RankedItem[]> => {
        const res: { items: RankedItem[] } = await send('GET', `/duels/hidden/${type}`);
        return res.items ?? [];
    };

    const unhide = async (type: RankedType, id: number): Promise<void> => {
        await send('DELETE', `/duels/hidden/${type}/${id}`);
    };

    const fetchSettings = (): Promise<DuelSettingsResponse> => send('GET', '/admin/duel-settings');

    const saveSettings = (settings: Partial<DuelSettings>): Promise<DuelSettingsResponse> =>
        send('PUT', '/admin/duel-settings', settings);

    return {
        fetchConfig,
        previewPool,
        fetchSessions,
        startSession,
        deleteSession,
        nextPairs,
        answerDuel,
        undoDuel,
        fetchRanking,
        fetchRank,
        previewRatings,
        applyRatings,
        fetchHidden,
        unhide,
        fetchSettings,
        saveSettings,
    };
};
