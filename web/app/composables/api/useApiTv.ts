import type {
    TvChannelBody,
    TvChannelsResponse,
    TvChatMessage,
    TvEditorChannel,
    TvEditorResponse,
    TvEntry,
    TvGuideResponse,
    TvPreview,
    TvPulse,
    TvSettings,
    TvStatus,
    TvTuneResponse,
} from '~/types/tv';

/** Whose channels an editor works on: those of the instance, or the user's own. */
export type TvEditorScope = 'instance' | 'personal';

/**
 * TV channels (docs/TV_CHANNELS.md): watching (tv:watch), the channels of the instance
 * (tv:manage_channels) or the user's own (tv:personal), and the settings (tv:manage_settings).
 */
export const useApiTv = () => {
    const { fetchOptions, getAuthHeaders, handleResponse, handleResponseWithNoContent } =
        useApiCore();

    const base = '/api/v1/tv';
    const admin = '/api/v1/admin/tv';

    const send = (method: string, path: string, body?: unknown, extra: RequestInit = {}) =>
        fetch(path, {
            method,
            headers: getAuthHeaders(),
            ...fetchOptions(),
            ...extra,
            ...(body === undefined ? {} : { body: JSON.stringify(body) }),
        });

    /** A read that also measures the clock of the server (server_time). */
    const timed = async <T extends { server_time: string }>(path: string) => {
        const sentAt = Date.now();
        const response = await send('GET', path);
        const receivedAt = Date.now();
        const data = (await handleResponse(response)) as T;
        return { data, clock: tvClockSample(data.server_time, sentAt, receivedAt) };
    };

    const fetchTvStatus = () => timed<TvStatus>(`${base}/status`);
    const fetchTvChannels = () => timed<TvChannelsResponse>(`${base}/channels`);
    const fetchTvChannel = (id: number) => timed<TvTuneResponse>(`${base}/channels/${id}`);
    const fetchTvGuide = (from: Date | null, hours: number) => {
        const query = new URLSearchParams({ hours: String(hours) });
        if (from) query.set('from', from.toISOString());
        return timed<TvGuideResponse>(`${base}/guide?${query}`);
    };

    /** This tab is on a channel: it is counted and gets its chat and reactions. */
    const sendTvHeartbeat = async (id: number, tabId: string): Promise<TvPulse> =>
        handleResponse(await send('POST', `${base}/channels/${id}/heartbeat`, { tab_id: tabId }));

    /** keepalive: also sent while the page closes. */
    const leaveTv = async (tabId: string): Promise<void> =>
        handleResponseWithNoContent(
            await send('POST', `${base}/leave`, { tab_id: tabId }, { keepalive: true }),
        );

    const recordTvWatch = async (id: number, sceneId: number, duration: number): Promise<void> => {
        await handleResponse(
            await send(
                'POST',
                `${base}/channels/${id}/watch`,
                { scene_id: sceneId, duration },
                { keepalive: true },
            ),
        );
    };

    // Chat and reactions

    const chat = (id: number, rest = '') => `${base}/channels/${id}/chat${rest}`;

    const fetchTvChat = async (id: number): Promise<{ messages: TvChatMessage[]; rev: number }> =>
        handleResponse(await send('GET', chat(id)));

    const sendTvChat = async (id: number, text: string): Promise<TvChatMessage> =>
        handleResponse(await send('POST', chat(id), { text }));

    /** One's own message, or anyone's as a moderator (tv:moderate_chat). */
    const deleteTvChat = async (id: number, messageId: number, moderate: boolean): Promise<void> =>
        handleResponseWithNoContent(
            await send(
                'DELETE',
                moderate ? `${admin}/channels/${id}/chat/${messageId}` : chat(id, `/${messageId}`),
            ),
        );

    const reactToTvChat = async (
        id: number,
        messageId: number,
        emoji: string,
        add: boolean,
    ): Promise<TvChatMessage> =>
        handleResponse(
            await send(add ? 'POST' : 'DELETE', chat(id, `/${messageId}/reactions`), { emoji }),
        );

    /** Floats over the video of everyone on the channel. */
    const sendTvReaction = async (id: number, emoji: string): Promise<void> =>
        handleResponseWithNoContent(
            await send('POST', `${base}/channels/${id}/reactions`, { emoji }),
        );

    // Settings

    const fetchTvSettings = async (): Promise<{ settings: TvSettings; defaults: TvSettings }> =>
        handleResponse(await send('GET', `${admin}/settings`));

    const updateTvSettings = async (
        settings: Partial<TvSettings>,
    ): Promise<{ settings: TvSettings; schedules_outdated: boolean }> =>
        handleResponse(await send('PUT', `${admin}/settings`, settings));

    const regenerateAllTv = async (): Promise<void> => {
        await handleResponse(await send('POST', `${admin}/regenerate`));
    };

    // Channels

    const editor = (scope: TvEditorScope) => {
        const root = scope === 'instance' ? `${admin}/channels` : `${base}/personal/channels`;
        const one = (id: number, rest = '') => `${root}/${id}${rest}`;
        return {
            list: async (): Promise<TvEditorResponse> => handleResponse(await send('GET', root)),
            create: async (body: TvChannelBody): Promise<TvEditorChannel> =>
                handleResponse(await send('POST', root, body)),
            fromTemplate: async (template: string): Promise<TvEditorChannel> =>
                handleResponse(await send('POST', `${root}/from-template`, { template })),
            update: async (id: number, body: TvChannelBody): Promise<TvEditorChannel> =>
                handleResponse(await send('PUT', one(id), body)),
            remove: async (id: number): Promise<void> =>
                handleResponseWithNoContent(await send('DELETE', one(id))),
            duplicate: async (id: number): Promise<TvEditorChannel> =>
                handleResponse(await send('POST', one(id, '/duplicate'))),
            order: async (
                ids: number[],
                renumber = false,
            ): Promise<{ channels: TvEditorChannel[] }> =>
                handleResponse(await send('PUT', `${root}/order`, { ids, renumber })),
            /** The schedule the channel would have (id null: a new one); nothing is saved. */
            preview: async (id: number | null, body: TvChannelBody): Promise<TvPreview> =>
                handleResponse(
                    await send('POST', id === null ? `${root}/preview` : one(id, '/preview'), body),
                ),
            regenerate: async (id: number, seed?: number): Promise<TvEditorChannel> =>
                handleResponse(await send('POST', one(id, '/regenerate'), { seed })),
            schedule: async (id: number, hours = 24): Promise<{ entries: TvEntry[] }> =>
                handleResponse(await send('GET', one(id, `/schedule?hours=${hours}`))),
            setLogo: async (id: number, file: File): Promise<TvEditorChannel> => {
                const form = new FormData();
                form.append('image', file);
                return handleResponse(
                    await fetch(one(id, '/logo'), {
                        method: 'POST',
                        body: form,
                        ...fetchOptions(),
                    }),
                );
            },
            deleteLogo: async (id: number): Promise<TvEditorChannel> =>
                handleResponse(await send('DELETE', one(id, '/logo'))),
        };
    };

    return {
        fetchTvStatus,
        fetchTvChannels,
        fetchTvChannel,
        fetchTvGuide,
        sendTvHeartbeat,
        leaveTv,
        recordTvWatch,
        fetchTvChat,
        sendTvChat,
        deleteTvChat,
        reactToTvChat,
        sendTvReaction,
        fetchTvSettings,
        updateTvSettings,
        regenerateAllTv,
        editor,
    };
};
