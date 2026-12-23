/**
 * What's new window and announcements (docs/WHATS_NEW.md): the changelog and announcements the
 * user may see with what is unread, the read state, and the announcements management
 * (Settings > Announcements, announcements:publish / announcements:manage).
 */
import type {
    Announcement,
    AnnouncementInput,
    WhatsNewStatus,
    WhatsNewView,
} from '~/types/whatsNew';

export const useApiWhatsNew = () => {
    const { fetchOptions, getAuthHeaders, handleResponse } = useApiCore();

    const send = async <T>(
        method: string,
        path: string,
        body?: unknown,
        init: RequestInit = {},
    ): Promise<T> => {
        const response = await fetch(`/api/v1${path}`, {
            ...fetchOptions(),
            ...init,
            method,
            headers: getAuthHeaders(),
            body: body === undefined ? undefined : JSON.stringify(body),
        });
        return (await handleResponse(response)) as T;
    };

    const getWhatsNew = () => send<WhatsNewView>('GET', '/whats-new');

    const getWhatsNewStatus = () =>
        send<WhatsNewStatus>('GET', '/whats-new/status', undefined, LOW_PRIORITY);

    /** Marks items read (entry ids, announcement keys); answers the new status. */
    const markWhatsNewRead = (keys: string[]) =>
        send<WhatsNewStatus>('POST', '/whats-new/read', { keys });

    /** Marks every unread item read. */
    const markAllWhatsNewRead = () =>
        send<WhatsNewStatus>('POST', '/whats-new/read', { all: true });

    const listAnnouncements = async (): Promise<Announcement[]> => {
        const res = await send<{ announcements: Announcement[] } | null>('GET', '/announcements');
        return res?.announcements ?? [];
    };

    const createAnnouncement = (input: AnnouncementInput) =>
        send<Announcement>('POST', '/announcements', input);

    const updateAnnouncement = (id: number, input: AnnouncementInput) =>
        send<Announcement>('PUT', `/announcements/${id}`, input);

    const deleteAnnouncement = (id: number) => send<null>('DELETE', `/announcements/${id}`);

    return {
        getWhatsNew,
        getWhatsNewStatus,
        markWhatsNewRead,
        markAllWhatsNewRead,
        listAnnouncements,
        createAnnouncement,
        updateAnnouncement,
        deleteAnnouncement,
    };
};
