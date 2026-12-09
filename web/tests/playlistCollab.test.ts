import { describe, expect, test } from 'bun:test';
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import {
    PLAYLIST_CHANGED_EVENT,
    PLAYLIST_INVITATIONS_EVENT,
    PLAYLIST_INVITED_EVENT,
    canRemoveCollaborator,
    collaboratorStack,
    groupEditablePlaylists,
    invitableRoles,
    inviteBlockerLabel,
    isCollaborative,
    isPlaylistVersionConflict,
    parsePlaylistChanged,
    playlistRoleLabel,
} from '../app/utils/playlistCollab';
import type { PlaylistListItem } from '../app/types/playlist';

const card = (uuid: string, my_role: PlaylistListItem['my_role']): PlaylistListItem =>
    ({ uuid, name: uuid, my_role, collaborators: [] }) as unknown as PlaylistListItem;

describe('roles', () => {
    test('labels', () => {
        expect(playlistRoleLabel('owner')).toBe('Owner');
        expect(playlistRoleLabel('manager')).toBe('Manager');
        expect(playlistRoleLabel('editor')).toBe('Editor');
        expect(playlistRoleLabel('')).toBe('');
    });

    test('the owner gives both roles, a manager editors only, the others none', () => {
        expect(invitableRoles('owner').map((r) => r.value)).toEqual(['editor', 'manager']);
        expect(invitableRoles('manager').map((r) => r.value)).toEqual(['editor']);
        expect(invitableRoles('editor')).toEqual([]);
        expect(invitableRoles('')).toEqual([]);
    });

    test('who removes whom', () => {
        expect(canRemoveCollaborator('owner', { role: 'manager' })).toBe(true);
        expect(canRemoveCollaborator('owner', { role: 'editor' })).toBe(true);
        expect(canRemoveCollaborator('manager', { role: 'editor' })).toBe(true);
        expect(canRemoveCollaborator('manager', { role: 'manager' })).toBe(false);
        expect(canRemoveCollaborator('editor', { role: 'editor' })).toBe(false);
        expect(canRemoveCollaborator('', { role: 'editor' })).toBe(false);
    });
});

describe('add to playlist picker', () => {
    test('groups my playlists first, then the collaborations, keeping the order', () => {
        const { mine, shared } = groupEditablePlaylists([
            card('a', 'owner'),
            card('b', 'editor'),
            card('c', 'manager'),
            card('d', undefined),
        ]);
        expect(mine.map((p) => p.uuid)).toEqual(['a', 'd']);
        expect(shared.map((p) => p.uuid)).toEqual(['b', 'c']);
    });
});

describe('badges and avatars', () => {
    test('collaborative only with collaborators', () => {
        expect(isCollaborative({ collaborators: [] })).toBe(false);
        expect(isCollaborative({})).toBe(false);
        expect(
            isCollaborative({
                collaborators: [
                    {
                        id: 1,
                        username: 'a',
                        display_name: '',
                        avatar_version: 0,
                        role: 'editor',
                        status: 'accepted',
                        created_at: '',
                    },
                ],
            }),
        ).toBe(true);
    });

    test('stack keeps max avatars, the last slot counts the others', () => {
        expect(collaboratorStack([1, 2, 3], 4)).toEqual({ shown: [1, 2, 3], more: 0 });
        expect(collaboratorStack([1, 2, 3, 4], 4)).toEqual({ shown: [1, 2, 3, 4], more: 0 });
        expect(collaboratorStack([1, 2, 3, 4, 5, 6], 4)).toEqual({ shown: [1, 2, 3], more: 3 });
    });

    test('invite blockers', () => {
        expect(inviteBlockerLabel('')).toBe('');
        expect(inviteBlockerLabel(undefined)).toBe('');
        expect(inviteBlockerLabel('privacy')).toBe('Does not accept invitations');
        expect(inviteBlockerLabel('not_friend')).toBe('Friends only');
        expect(inviteBlockerLabel('pending')).toBe('Invited');
    });
});

describe('errors and events', () => {
    test('version conflicts', () => {
        expect(
            isPlaylistVersionConflict({
                status: 409,
                body: { code: 'PLAYLIST_VERSION_CONFLICT' },
            }),
        ).toBe(true);
        expect(isPlaylistVersionConflict({ status: 409, body: null })).toBe(true);
        expect(
            isPlaylistVersionConflict({ status: 409, body: { code: 'PLAYLIST_SCENE_EXISTS' } }),
        ).toBe(false);
        expect(isPlaylistVersionConflict({ status: 400 })).toBe(false);
        expect(isPlaylistVersionConflict(new Error('x'))).toBe(false);
        expect(isPlaylistVersionConflict(null)).toBe(false);
    });

    test('playlist:changed data', () => {
        expect(parsePlaylistChanged({ uuid: 'u', by: 3, what: 'items' })).toEqual({
            uuid: 'u',
            by: 3,
            what: 'items',
        });
        expect(parsePlaylistChanged({ uuid: 'u', what: 'deleted' })?.by).toBe(0);
        expect(parsePlaylistChanged({ uuid: '', what: 'items' })).toBeNull();
        expect(parsePlaylistChanged({ uuid: 'u', what: 'other' })).toBeNull();
        expect(parsePlaylistChanged('nope')).toBeNull();
    });

    test('the SSE worker forwards the playlist events', () => {
        const worker = readFileSync(
            join(import.meta.dir, '../public/workers/sse-worker.js'),
            'utf8',
        );
        for (const type of [
            PLAYLIST_CHANGED_EVENT,
            PLAYLIST_INVITED_EVENT,
            PLAYLIST_INVITATIONS_EVENT,
        ]) {
            expect(worker).toContain(`'${type}'`);
        }
    });

    // Only when the Go sources are there (the frontend alone is mounted in some checks)
    const goService = join(import.meta.dir, '../../internal/core/playlist_collab_service.go');
    test.skipIf(!existsSync(goService))('the server publishes the same event names', () => {
        const goFile = readFileSync(goService, 'utf8');
        for (const type of [
            PLAYLIST_CHANGED_EVENT,
            PLAYLIST_INVITED_EVENT,
            PLAYLIST_INVITATIONS_EVENT,
        ]) {
            expect(goFile).toContain(`"${type}"`);
        }
    });
});
