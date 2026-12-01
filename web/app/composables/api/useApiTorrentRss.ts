import type {
    TorrentRssFeed,
    TorrentRssFollow,
    TorrentRssFollowInput,
    TorrentRssOverview,
    TorrentRssPreview,
    TorrentRssRule,
    TorrentRssRuleInput,
} from '~/types/torrentRss';
import type { TorrentInspectItem } from '~/types/torrents';

/**
 * RSS feeds, auto-download rules and performer follows of qBittorrent (torrents:rss;
 * docs/TORRENTS.md, "Seeding policies, trackers and RSS").
 */
export const useApiTorrentRss = () => {
    const { fetchOptions, getAuthHeaders, handleResponse } = useApiCore();

    const get = async <T>(path: string): Promise<T> => {
        const response = await fetch(path, { headers: getAuthHeaders(), ...fetchOptions() });
        return handleResponse(response);
    };

    const send = async <T>(method: string, path: string, body?: unknown): Promise<T> => {
        const response = await fetch(path, {
            method,
            headers: getAuthHeaders(),
            body: body === undefined ? undefined : JSON.stringify(body),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const base = '/api/v1/torrents/rss';

    return {
        overview: () => get<TorrentRssOverview>(base),
        articles: (feed = '', limit = 500) =>
            get<{ feeds: TorrentRssFeed[] }>(
                `${base}/articles?feed=${encodeURIComponent(feed)}&limit=${limit}`,
            ),
        addFeed: (url: string, path: string) =>
            send<{ ok: boolean }>('POST', `${base}/feeds`, { url, path }),
        removeFeed: (path: string) =>
            send<{ ok: boolean }>('POST', `${base}/feeds/remove`, { path }),
        refreshFeed: (path = '') =>
            send<{ ok: boolean }>('POST', `${base}/feeds/refresh`, { path }),
        inspectArticle: (feed: string, articleId: string) =>
            send<{ items: TorrentInspectItem[] }>('POST', `${base}/articles/inspect`, {
                feed,
                article_id: articleId,
            }),
        sendArticle: (
            feed: string,
            articleId: string,
            storagePathId: number | null,
            category: string | null,
        ) =>
            send<{ ok: boolean }>('POST', `${base}/articles/add`, {
                feed,
                article_id: articleId,
                storage_path_id: storagePathId,
                category,
            }),
        rules: () => get<{ rules: TorrentRssRule[] }>(`${base}/rules`),
        setRule: (rule: TorrentRssRuleInput) => send<TorrentRssRule>('PUT', `${base}/rules`, rule),
        removeRule: (name: string) =>
            send<{ ok: boolean }>('POST', `${base}/rules/remove`, { name }),
        previewRule: (rule: Partial<TorrentRssRuleInput>) =>
            send<TorrentRssPreview>('POST', `${base}/rules/preview`, rule),
        matching: (name: string) =>
            get<{ matches: Record<string, string[]> }>(
                `${base}/rules/matching?name=${encodeURIComponent(name)}`,
            ),
        follows: () => get<{ follows: TorrentRssFollow[] }>(`${base}/follows`),
        followOfActor: (actorId: number) =>
            get<{ follow: TorrentRssFollow | null }>(`${base}/follows?actor_id=${actorId}`),
        follow: (body: TorrentRssFollowInput) =>
            send<{ follow: TorrentRssFollow }>('POST', `${base}/follows`, body),
        syncFollows: () =>
            send<{ updated: number; follows: TorrentRssFollow[] }>('POST', `${base}/follows/sync`),
        unfollow: (id: number, keepRule = false) =>
            send<{ ok: boolean }>(
                'DELETE',
                `${base}/follows/${id}${keepRule ? '?keep_rule=true' : ''}`,
            ),
    };
};
