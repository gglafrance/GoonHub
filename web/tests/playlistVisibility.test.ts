import { describe, expect, test } from 'bun:test';
import {
    PLAYLIST_SCOPE_TABS,
    PLAYLIST_SCOPES,
    PLAYLIST_VISIBILITIES,
    playlistVisibilityBadgeClass,
    playlistVisibilityOption,
    selectablePlaylistVisibilities,
} from '../app/utils/playlistVisibility';
import type { PermissionName } from '../app/types/permissions';

const grants =
    (...perms: PermissionName[]) =>
    (p: PermissionName) =>
        perms.includes(p);

describe('playlist visibilities', () => {
    test('are the privacy audiences, narrowest first', () => {
        expect(PLAYLIST_VISIBILITIES.map((o) => o.value)).toEqual([
            'private',
            'friends',
            'mutuals',
            'followers',
            'public',
        ]);
    });

    test('unknown values read as private', () => {
        expect(playlistVisibilityOption('unlisted').value).toBe('private');
        expect(playlistVisibilityOption('followers').badge).toBe('Followers');
    });

    test('a user without permissions only keeps it private', () => {
        expect(selectablePlaylistVisibilities(grants()).map((o) => o.value)).toEqual(['private']);
    });

    test('sharing gives the audiences, publishing gives everyone', () => {
        expect(
            selectablePlaylistVisibilities(grants('playlists:share')).map((o) => o.value),
        ).toEqual(['private', 'friends', 'mutuals', 'followers']);
        expect(
            selectablePlaylistVisibilities(grants('playlists:share', 'playlists:publish')).map(
                (o) => o.value,
            ),
        ).toContain('public');
    });

    test('the current visibility stays selectable', () => {
        expect(
            selectablePlaylistVisibilities(grants('playlists:share'), 'public').map((o) => o.value),
        ).toContain('public');
    });

    test('badges', () => {
        expect(playlistVisibilityBadgeClass('public')).toBe('');
        expect(playlistVisibilityBadgeClass('private')).toContain('amber');
        expect(playlistVisibilityBadgeClass('friends')).toContain('emerald');
    });
});

describe('playlist scopes', () => {
    test('every tab is a known scope', () => {
        for (const tab of PLAYLIST_SCOPE_TABS) expect(PLAYLIST_SCOPES).toContain(tab.value);
        expect(PLAYLIST_SCOPE_TABS[0]!.value).toBe('me');
        expect(PLAYLIST_SCOPE_TABS[0]!.permission).toBe('');
    });
});
