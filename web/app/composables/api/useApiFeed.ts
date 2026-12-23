import type { FeedPage, FeedQuery } from '~/types/feed';
import type { SocialUser } from '~/types/social';

/**
 * Friends activity feed (docs/ACTIVITY_FEED.md): pages of grouped activities, the people of the
 * feed (filter by person), the unread count and "opened".
 */
export const useApiFeed = () => {
    const { fetchOptions, getAuthHeaders, handleResponse } = useApiCore();

    const request = async <T>(path: string, init: RequestInit = {}): Promise<T> => {
        const response = await fetch(`/api/v1/social/feed${path}`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
            ...init,
        });
        return (await handleResponse(response)) as T;
    };

    const fetchFeed = (q: FeedQuery = {}) => request<FeedPage>(feedQueryString(q));

    const fetchFeedPeople = () => request<{ users: SocialUser[] }>('/people');

    const fetchFeedUnread = () => request<{ count: number; cap: number }>('/unread', LOW_PRIORITY);

    const markFeedSeen = () => request<{ count: number }>('/seen', { method: 'POST' });

    return { fetchFeed, fetchFeedPeople, fetchFeedUnread, markFeedSeen };
};
