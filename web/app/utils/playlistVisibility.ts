// Playlist visibilities and list scopes (docs/PLAYLISTS.md). Unit tested in
// web/tests/playlistVisibility.test.ts.
import type { PermissionName } from '~/types/permissions';
import type { PlaylistOwnerFilter, PlaylistVisibility } from '~/types/playlist';

export interface PlaylistVisibilityOption {
    value: PlaylistVisibility;
    label: string;
    /** Short label of the card and header badges */
    badge: string;
    description: string;
    icon: string;
    /** Permission needed to choose it ('' = always allowed) */
    permission: PermissionName | '';
}

/** From the narrowest to the widest audience (as the privacy settings). */
export const PLAYLIST_VISIBILITIES: PlaylistVisibilityOption[] = [
    {
        value: 'private',
        label: 'Only me',
        badge: 'Private',
        description: 'Only you, and the friends you share it with by name',
        icon: 'heroicons:lock-closed',
        permission: '',
    },
    {
        value: 'friends',
        label: 'Friends',
        badge: 'Friends',
        description: 'Your friends',
        icon: 'heroicons:user-group',
        permission: 'playlists:share',
    },
    {
        value: 'mutuals',
        label: 'Mutuals',
        badge: 'Mutuals',
        description: 'Users you follow who follow you back, and friends',
        icon: 'heroicons:arrows-right-left',
        permission: 'playlists:share',
    },
    {
        value: 'followers',
        label: 'Followers',
        badge: 'Followers',
        description: 'Users who follow you, mutuals and friends',
        icon: 'heroicons:users',
        permission: 'playlists:share',
    },
    {
        value: 'public',
        label: 'Everyone',
        badge: 'Public',
        description: 'Every user of the server: listed in the Public tab',
        icon: 'heroicons:globe-alt',
        permission: 'playlists:publish',
    },
];

/** The option of a visibility (unknown values read as private, the narrowest). */
export function playlistVisibilityOption(value: string): PlaylistVisibilityOption {
    return PLAYLIST_VISIBILITIES.find((o) => o.value === value) ?? PLAYLIST_VISIBILITIES[0]!;
}

/**
 * The visibilities a user may pick: those their permissions allow, plus the current one (a
 * playlist published before can stay public without playlists:publish).
 */
export function selectablePlaylistVisibilities(
    has: (permission: PermissionName) => boolean,
    current?: string,
): PlaylistVisibilityOption[] {
    return PLAYLIST_VISIBILITIES.filter(
        (o) => o.permission === '' || has(o.permission) || o.value === current,
    );
}

/** Badge colors of a visibility (none for public, the default look). */
export function playlistVisibilityBadgeClass(value: string): string {
    switch (value) {
        case 'private':
            return 'bg-amber-500/90 text-white';
        case 'public':
            return '';
        default:
            return 'bg-emerald-600/90 text-white';
    }
}

export interface PlaylistScopeTab {
    value: PlaylistOwnerFilter;
    label: string;
    icon: string;
    /** Shown only with this permission ('' = always) */
    permission: PermissionName | '';
    empty: string;
}

/**
 * Tabs of the playlists page ("user" is reached from a profile, not a tab; "editable" is the
 * scope of the "Add to playlist" pickers).
 */
export const PLAYLIST_SCOPE_TABS: PlaylistScopeTab[] = [
    {
        value: 'me',
        label: 'My playlists',
        icon: 'heroicons:queue-list',
        permission: '',
        empty: 'No playlists yet',
    },
    {
        value: 'liked',
        label: 'Liked',
        icon: 'heroicons:heart',
        permission: 'playlists:view_public',
        empty: 'Playlists you like show up here',
    },
    {
        value: 'shared',
        label: 'Shared with me',
        icon: 'heroicons:user-group',
        permission: 'playlists:view_public',
        empty: 'Nothing shared with you yet: playlists of your friends and of the people you follow show up here',
    },
    {
        value: 'collab',
        label: 'Collaborating',
        icon: 'heroicons:pencil-square',
        permission: 'playlists:collaborate',
        empty: 'Playlists you edit with their owner show up here: accept an invitation to collaborate',
    },
    {
        value: 'public',
        label: 'Public',
        icon: 'heroicons:globe-alt',
        permission: 'playlists:view_public',
        empty: 'No public playlists',
    },
];

/** Every list scope accepted in the URL. */
export const PLAYLIST_SCOPES: PlaylistOwnerFilter[] = [
    'me',
    'liked',
    'shared',
    'collab',
    'public',
    'all',
    'user',
    'editable',
];
