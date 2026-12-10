// Collaborative playlists (docs/COLLABORATIVE_PLAYLISTS.md): roles, the "Add to playlist"
// grouping, invitation blockers, live events. Unit tested in web/tests/playlistCollab.test.ts.
import type {
    PlaylistCollaborator,
    PlaylistCollaboratorRole,
    PlaylistInviteBlocker,
    PlaylistListItem,
    PlaylistRole,
} from '~/types/playlist';

/** Live events (targeted at the user, see public/workers/sse-worker.js). */
export const PLAYLIST_CHANGED_EVENT = 'playlist:changed';
export const PLAYLIST_INVITED_EVENT = 'playlist:invited';
export const PLAYLIST_INVITATIONS_EVENT = 'playlist:invitations_changed';
export const PLAYLIST_COLLAB_SSE_EVENTS = [
    PLAYLIST_CHANGED_EVENT,
    PLAYLIST_INVITED_EVENT,
    PLAYLIST_INVITATIONS_EVENT,
] as const;

/** Data of playlist:changed. */
export interface PlaylistChangedEvent {
    uuid: string;
    by: number;
    what: 'items' | 'details' | 'collaborators' | 'deleted';
}

export interface PlaylistRoleOption {
    value: PlaylistCollaboratorRole;
    label: string;
    description: string;
}

export const PLAYLIST_ROLE_OPTIONS: PlaylistRoleOption[] = [
    {
        value: 'editor',
        label: 'Editor',
        description: 'Adds, removes and reorders the items',
    },
    {
        value: 'manager',
        label: 'Manager',
        description: 'Editor, plus the name, description, tags, and inviting editors',
    },
];

/** Label of a role ("Owner", "Manager", "Editor"). */
export function playlistRoleLabel(role: PlaylistRole | '' | undefined): string {
    switch (role) {
        case 'owner':
            return 'Owner';
        case 'manager':
            return 'Manager';
        case 'editor':
            return 'Editor';
    }
    return '';
}

/** Why a user cannot be invited, as shown in the picker ('' when they can). */
export function inviteBlockerLabel(reason: PlaylistInviteBlocker | undefined): string {
    switch (reason) {
        case 'owner':
            return 'Owner';
        case 'member':
            return 'Collaborator';
        case 'pending':
            return 'Invited';
        case 'privacy':
            return 'Does not accept invitations';
        case 'permission':
            return 'Cannot collaborate';
        case 'not_friend':
            return 'Friends only';
    }
    return '';
}

/** The roles the viewer may give: managers invite editors only. */
export function invitableRoles(myRole: PlaylistRole | '' | undefined): PlaylistRoleOption[] {
    if (myRole === 'owner') return PLAYLIST_ROLE_OPTIONS;
    if (myRole === 'manager') return PLAYLIST_ROLE_OPTIONS.filter((r) => r.value === 'editor');
    return [];
}

/**
 * Whether the viewer may remove a collaborator (or revoke an invitation): the owner removes
 * anyone, a manager the editors, everyone themselves (leaving is a separate action).
 */
export function canRemoveCollaborator(
    myRole: PlaylistRole | '' | undefined,
    target: Pick<PlaylistCollaborator, 'role'>,
): boolean {
    if (myRole === 'owner') return true;
    return myRole === 'manager' && target.role === 'editor';
}

/** The "Add to playlist" groups: my playlists first, then those I collaborate on. */
export function groupEditablePlaylists(items: PlaylistListItem[]): {
    mine: PlaylistListItem[];
    shared: PlaylistListItem[];
} {
    const mine: PlaylistListItem[] = [];
    const shared: PlaylistListItem[] = [];
    for (const p of items) {
        if (p.my_role === 'manager' || p.my_role === 'editor') shared.push(p);
        else mine.push(p);
    }
    return { mine, shared };
}

/** Whether a playlist has collaborators (the collaborative badge). */
export function isCollaborative(p: Pick<PlaylistListItem, 'collaborators'>): boolean {
    return (p.collaborators?.length ?? 0) > 0;
}

/** The avatars shown for a playlist: at most `max`, and how many are left out. */
export function collaboratorStack<T>(users: T[], max = 4): { shown: T[]; more: number } {
    if (users.length <= max) return { shown: users, more: 0 };
    return { shown: users.slice(0, max - 1), more: users.length - (max - 1) };
}

/** Whether an API error is the 409 of a reorder or removal made on an old version. */
export function isPlaylistVersionConflict(e: unknown): boolean {
    if (!e || typeof e !== 'object') return false;
    const err = e as { status?: number; body?: { code?: string } | null };
    return err.status === 409 && (!err.body?.code || err.body.code === 'PLAYLIST_VERSION_CONFLICT');
}

/** Reads the data of a playlist:changed event (null when malformed). */
export function parsePlaylistChanged(data: unknown): PlaylistChangedEvent | null {
    if (!data || typeof data !== 'object') return null;
    const d = data as Record<string, unknown>;
    if (typeof d.uuid !== 'string' || !d.uuid) return null;
    const what = d.what;
    if (what !== 'items' && what !== 'details' && what !== 'collaborators' && what !== 'deleted') {
        return null;
    }
    return { uuid: d.uuid, by: typeof d.by === 'number' ? d.by : 0, what };
}
