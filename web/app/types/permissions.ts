// Permission catalog and RBAC API shapes (contract: docs/RBAC.md).

/** Every permission of the catalog checked by the UI. */
export type PermissionName =
    | 'scenes:view'
    | 'scenes:upload'
    | 'scenes:edit'
    | 'scenes:trash'
    | 'scenes:delete'
    | 'scenes:reprocess'
    | 'scenes:share'
    | 'markers:create'
    | 'marker_labels:manage'
    | 'tags:manage'
    | 'actors:manage'
    | 'actors:merge'
    | 'studios:manage'
    | 'studios:merge'
    | 'playlists:create'
    | 'playlists:edit'
    | 'playlists:delete'
    | 'playlists:view_public'
    | 'playlists:like'
    | 'playlists:share'
    | 'playlists:publish'
    | 'playlists:duplicate'
    | 'playlists:moderate'
    | 'playlists:smart_create'
    | 'playlists:collaborate'
    | 'playlists:invite_collaborators'
    | 'playlists:collaborate_any_user'
    | 'files:view_size'
    | 'files:view_paths'
    | 'files:view_technical'
    | 'explorer:access'
    | 'jobs:view_status'
    | 'integrity:view'
    | 'integrity:run'
    | 'tracklist:view'
    | 'tracklist:edit'
    | 'analysis:manage'
    | 'jobs:manage'
    | 'users:manage'
    | 'roles:manage'
    | 'settings:manage'
    | 'storage:manage'
    | 'duplicates:manage'
    | 'trash:manage'
    | 'library:health'
    | 'library:insights'
    | 'porndb:use'
    | 'import:use'
    | 'stats:view_streams'
    | 'social:use'
    | 'messages:use'
    | 'feed:view'
    | 'goon2gether:use'
    | 'goon2gether:host'
    | 'goon2gether:moderate'
    | 'announcements:publish'
    | 'announcements:manage'
    | 'audit:view'
    | 'audit:view_own'
    | 'audit:export'
    | 'webhooks:view'
    | 'webhooks:manage'
    | 'profiles:edit'
    | 'profiles:customize_layout'
    | 'profiles:custom_tabs'
    | 'profiles:upload_images'
    | 'goon2gether:roulette_spin'
    | 'goon2gether:roulette_veto'
    | 'emotes:manage'
    | 'watch_later:use'
    | 'watch_later:markers'
    // Mosaic player (docs/MOSAIC.md)
    | 'mosaic:use'
    | 'mosaic:save'
    // Swipe Match (docs/SWIPE_MATCH.md)
    | 'swipe:use'
    | 'swipe:create'
    | 'swipe:invite'
    | 'swipe:invite_any_user'
    | 'swipe:configure'
    // PMV generator (docs/PMV.md)
    | 'pmv:use'
    | 'pmv:upload_music'
    | 'pmv:view_shared'
    | 'pmv:share'
    | 'pmv:publish'
    | 'pmv:moderate'
    | 'pmv:manage'
    // Library map (docs/LIBRARY_MAP.md)
    | 'library_map:use'
    | 'library_map:expedition'
    | 'library_map:compare'
    | 'library_map:manage'
    // Duels and tier lists (docs/DUELS.md, docs/TIER_LISTS.md)
    | 'duels:use'
    | 'tier_lists:view'
    | 'tier_lists:create'
    | 'tier_lists:share'
    | 'tier_lists:publish'
    | 'tier_lists:moderate'
    | 'appearance:customize'
    | 'appearance:custom_accent'
    | 'appearance:manage_default'
    | 'sessions:view_own'
    | 'sessions:revoke_own'
    | 'sessions:view_all'
    | 'sessions:revoke_all'
    | 'sessions:revoke_everyone'
    | 'invites:create'
    | 'invites:manage_all'
    | 'invites:grant_roles'
    | 'invites:grant_permissions'
    | 'invites:bypass_limits'
    // TV channels (docs/TV_CHANNELS.md)
    | 'tv:watch'
    | 'tv:personal'
    | 'tv:chat'
    | 'tv:react'
    | 'tv:moderate_chat'
    | 'tv:manage_channels'
    | 'tv:manage_settings'
    // qBittorrent integration (docs/TORRENTS.md)
    | 'torrents:view'
    | 'torrents:add'
    | 'torrents:manage'
    | 'torrents:delete'
    | 'torrents:delete_files'
    | 'torrents:link'
    | 'torrents:preview'
    | 'torrents:trackers'
    | 'torrents:client_settings'
    | 'torrents:integration'
    | 'torrents:policies'
    | 'torrents:rss'
    | 'torrents:health'
    // Tracker index (docs/TRACKER_INDEX.md)
    | 'torrents:indexer'
    | 'torrents:indexer_manage';

/** GET /api/v1/auth/permissions: the signed-in user's effective permissions. */
export interface MyPermissionsResponse {
    role: string;
    superuser: boolean;
    permissions: string[];
}

/** A role or user setting for one permission. No setting means "inherit". */
export type PermissionEffect = 'allow' | 'deny';

/** Tri-state shown in the permission editors. */
export type PermissionChoice = 'inherit' | PermissionEffect;

export interface PermissionSetting {
    permission_id: number;
    effect: PermissionEffect;
}

/** Catalog entry (GET /api/v1/admin/permissions). */
export interface CatalogPermission {
    id: number;
    name: string;
    group: string;
    description: string;
}

/**
 * Effective value of a permission for a role or a user. `source` is `superuser`, `role` (own
 * setting), `override` (user only), `parent:<role name>` or `none`.
 */
export interface EffectivePermission {
    name: string;
    granted: boolean;
    source: string;
}

export interface RoleSummary {
    id: number;
    name: string;
    description: string;
    is_system: boolean;
    is_superuser: boolean;
    parent_ids: number[];
    settings: PermissionSetting[];
    user_count: number;
}

export interface RoleInput {
    name: string;
    description: string;
    parent_ids: number[];
}

/** GET /api/v1/admin/users/:id/permissions */
export interface UserPermissionsResponse {
    role: string;
    overrides: PermissionSetting[];
    effective: EffectivePermission[];
}
