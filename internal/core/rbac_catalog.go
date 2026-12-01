package core

// Permission names checked by the code. The catalog below is the reference (docs/RBAC.md).
const (
	PermScenesView         = "scenes:view"
	PermScenesUpload       = "scenes:upload"
	PermScenesEdit         = "scenes:edit"
	PermScenesTrash        = "scenes:trash"
	PermScenesDelete       = "scenes:delete"
	PermScenesReprocess    = "scenes:reprocess"
	PermScenesShare        = "scenes:share"
	PermMarkersCreate      = "markers:create"
	PermMarkerLabelsManage = "marker_labels:manage"
	PermTagsManage         = "tags:manage"
	PermActorsManage       = "actors:manage"
	PermActorsMerge        = "actors:merge"
	PermStudiosManage      = "studios:manage"
	PermStudiosMerge       = "studios:merge"
	PermPlaylistsCreate    = "playlists:create"
	PermPlaylistsEdit      = "playlists:edit"
	PermPlaylistsDelete    = "playlists:delete"
	PermPlaylistsPublic    = "playlists:view_public"
	PermFilesViewSize      = "files:view_size"
	PermFilesViewPaths     = "files:view_paths"
	PermFilesViewTech      = "files:view_technical"
	PermExplorerAccess     = "explorer:access"
	PermJobsViewStatus     = "jobs:view_status"
	PermJobsManage         = "jobs:manage"
	PermUsersManage        = "users:manage"
	PermRolesManage        = "roles:manage"
	PermSettingsManage     = "settings:manage"
	PermStorageManage      = "storage:manage"
	PermDuplicatesManage   = "duplicates:manage"
	PermTrashManage        = "trash:manage"
	PermLibraryHealth      = "library:health"
	PermLibraryInsights    = "library:insights"
	PermPornDBUse          = "porndb:use"
	PermImportUse          = "import:use"
	PermStatsViewStreams   = "stats:view_streams"
	PermSocialUse          = "social:use"
	PermMessagesUse        = "messages:use"
	PermTogetherUse        = "goon2gether:use"
	PermTogetherHost       = "goon2gether:host"
	PermTogetherModerate   = "goon2gether:moderate"
	PermEmotesManage       = "emotes:manage"
	// Sessions (docs/SESSIONS.md)
	PermSessionsViewOwn        = "sessions:view_own"
	PermSessionsRevokeOwn      = "sessions:revoke_own"
	PermSessionsViewAll        = "sessions:view_all"
	PermSessionsRevokeAll      = "sessions:revoke_all"
	PermSessionsRevokeEveryone = "sessions:revoke_everyone"
	PermInvitesCreate          = "invites:create"
	PermInvitesManageAll       = "invites:manage_all"
	PermInvitesGrantRoles      = "invites:grant_roles"
	PermInvitesGrantPerms      = "invites:grant_permissions"
	PermInvitesNoLimits        = "invites:bypass_limits"
	permUsersCreateLegacy      = "users:create"
	permUsersDeleteLegacy      = "users:delete"
)

// Appearance permissions (docs/THEMES.md).
const (
	PermAppearanceCustomize     = "appearance:customize"
	PermAppearanceCustomAccent  = "appearance:custom_accent"
	PermAppearanceManageDefault = "appearance:manage_default"
)

// Torrent permissions (docs/TORRENTS.md): the qBittorrent integration.
const (
	PermTorrentsView           = "torrents:view"
	PermTorrentsAdd            = "torrents:add"
	PermTorrentsManage         = "torrents:manage"
	PermTorrentsDelete         = "torrents:delete"
	PermTorrentsDeleteFiles    = "torrents:delete_files"
	PermTorrentsLink           = "torrents:link"
	PermTorrentsPreview        = "torrents:preview"
	PermTorrentsTrackers       = "torrents:trackers"
	PermTorrentsClientSettings = "torrents:client_settings"
	PermTorrentsIntegration    = "torrents:integration"
	PermTorrentsPolicies       = "torrents:policies"
	PermTorrentsRSS            = "torrents:rss"
	PermTorrentsHealth         = "torrents:health"
)

// Permission groups (shown by the UI).
const (
	PermGroupScenes     = "Scenes"
	PermGroupMarkers    = "Markers"
	PermGroupLibrary    = "Library"
	PermGroupPlaylists  = "Playlists"
	PermGroupSocial     = "Social"
	PermGroupFileInfo   = "File info"
	PermGroupProcessing = "Processing"
	PermGroupAdmin      = "Admin"
	PermGroupTogether   = "Goon2gether"
	PermGroupAppearance = "Appearance"
	PermGroupSessions   = "Sessions"
	PermGroupInvites    = "Invites"
	PermGroupTorrents   = "Torrents"
)

// CatalogPermission is a permission of the catalog, with the default grants applied the
// first time it is inserted.
type CatalogPermission struct {
	Name        string
	Group       string
	Description string
	// GrantRoles are the roles (by name, those that exist) given the permission when it is
	// first inserted.
	GrantRoles []string
	// GrantFrom gives the permission, when it is first inserted, to every role that has this
	// other permission allowed (its own setting) at that time.
	GrantFrom string
}

// PermissionCatalog lists the permissions, in display order. "existing" permissions (already
// in the database) need no default grant: they are only kept up to date (group,
// description). The superuser role (admin) needs no grant.
var PermissionCatalog = []CatalogPermission{
	{Name: PermScenesView, Group: PermGroupScenes, Description: "Browse and watch scenes"},
	{Name: PermScenesUpload, Group: PermGroupScenes, Description: "Upload scenes"},
	{Name: PermScenesEdit, Group: PermGroupScenes, Description: "Edit scene details, tags, actors, studio and thumbnail", GrantRoles: []string{"moderator"}},
	{Name: PermScenesTrash, Group: PermGroupScenes, Description: "Move scenes to the trash"},
	{Name: PermScenesDelete, Group: PermGroupScenes, Description: "Delete scenes and their files (explorer bulk delete)"},
	{Name: PermScenesReprocess, Group: PermGroupScenes, Description: "Reprocess a scene"},
	{Name: PermScenesShare, Group: PermGroupScenes, Description: "Create and delete share links", GrantFrom: PermScenesView},
	{Name: PermMarkersCreate, Group: PermGroupMarkers, Description: "Create, edit and delete one's own markers and marker tags", GrantFrom: PermScenesView},
	{Name: PermMarkerLabelsManage, Group: PermGroupMarkers, Description: "Create, rename, recolor, merge and delete marker labels and set their default tags", GrantRoles: []string{"moderator"}},
	{Name: PermTagsManage, Group: PermGroupLibrary, Description: "Create, rename, recolor, merge and delete tags", GrantRoles: []string{"moderator"}},
	{Name: PermActorsManage, Group: PermGroupLibrary, Description: "Create, edit and delete actors and their images"},
	{Name: PermActorsMerge, Group: PermGroupLibrary, Description: "Merge actors"},
	{Name: PermStudiosManage, Group: PermGroupLibrary, Description: "Create, edit and delete studios and their logos"},
	{Name: PermStudiosMerge, Group: PermGroupLibrary, Description: "Merge studios"},
	{Name: PermPlaylistsCreate, Group: PermGroupPlaylists, Description: "Create playlists"},
	{Name: PermPlaylistsEdit, Group: PermGroupPlaylists, Description: "Edit one's own playlists"},
	{Name: PermPlaylistsDelete, Group: PermGroupPlaylists, Description: "Delete one's own playlists"},
	{Name: PermPlaylistsPublic, Group: PermGroupPlaylists, Description: "View and like public playlists of other users"},
	{Name: PermTogetherUse, Group: PermGroupTogether, Description: "Join watch lobbies, chat and react", GrantFrom: PermScenesView},
	{Name: PermTogetherHost, Group: PermGroupTogether, Description: "Create watch lobbies", GrantFrom: PermScenesView},
	{Name: PermTogetherModerate, Group: PermGroupTogether, Description: "See and close any lobby, kick and ban, delete chat messages, see who anonymous members are", GrantRoles: []string{"moderator"}},
	{Name: PermEmotesManage, Group: PermGroupTogether, Description: "Upload, rename and delete the custom emotes", GrantRoles: []string{"moderator"}},
	{Name: PermSocialUse, Group: PermGroupSocial, Description: "Follow users and send or accept friend requests", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermMessagesUse, Group: PermGroupSocial, Description: "Send messages to other users and share videos, markers, playlists and lobbies with them", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermAppearanceCustomize, Group: PermGroupAppearance, Description: "Choose one's own theme and a preset accent color", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermAppearanceCustomAccent, Group: PermGroupAppearance, Description: "Pick any accent color with the color picker (with appearance:customize)", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermAppearanceManageDefault, Group: PermGroupAppearance, Description: "Set the instance default theme and accent color (accounts without their own, login page)", GrantFrom: PermSettingsManage},
	{Name: PermSessionsViewOwn, Group: PermGroupSessions, Description: "See one's own signed-in devices (Settings > Account > Sessions)", GrantRoles: []string{"user", "moderator"}, GrantFrom: PermScenesView},
	{Name: PermSessionsRevokeOwn, Group: PermGroupSessions, Description: "Sign out one's own other devices", GrantRoles: []string{"user", "moderator"}, GrantFrom: PermScenesView},
	{Name: PermSessionsViewAll, Group: PermGroupSessions, Description: "See the signed-in devices of every user, with their IP address"},
	{Name: PermSessionsRevokeAll, Group: PermGroupSessions, Description: "Sign out the devices of other users (not superuser accounts unless superuser)"},
	{Name: PermSessionsRevokeEveryone, Group: PermGroupSessions, Description: "Sign out every user at once (keeps one's own session)"},
	{Name: PermInvitesCreate, Group: PermGroupInvites, Description: "Create invitation links to create accounts, and see, revoke and delete one's own", GrantRoles: []string{"moderator"}},
	{Name: PermInvitesManageAll, Group: PermGroupInvites, Description: "See, revoke and delete every user's invites and the accounts created through them"},
	{Name: PermInvitesGrantRoles, Group: PermGroupInvites, Description: "Choose the role an invite gives (only roles within one's own permissions); without it, invites give the default role"},
	{Name: PermInvitesGrantPerms, Group: PermGroupInvites, Description: "Add permission overrides to an invite (allow only permissions one holds)"},
	{Name: PermInvitesNoLimits, Group: PermGroupInvites, Description: "Create invites beyond the configured limits (uses, expiry, active invites per user)"},
	{Name: PermFilesViewSize, Group: PermGroupFileInfo, Description: "File sizes, size filters and sorts, selection and library totals, biggest file", GrantRoles: []string{"moderator"}},
	{Name: PermFilesViewPaths, Group: PermGroupFileInfo, Description: "Stored paths, original file names, storage paths, copies of a scene", GrantRoles: []string{"moderator"}},
	{Name: PermFilesViewTech, Group: PermGroupFileInfo, Description: "Codecs, bit rate, frame rate, file hash, fingerprint, processing errors", GrantRoles: []string{"moderator"}},
	{Name: PermExplorerAccess, Group: PermGroupFileInfo, Description: "Folder explorer", GrantRoles: []string{"moderator"}},
	{Name: PermJobsViewStatus, Group: PermGroupProcessing, Description: "Job status in the header and its live events", GrantRoles: []string{"moderator"}},
	{Name: PermJobsManage, Group: PermGroupAdmin, Description: "Jobs, pools, processing, triggers, retry, DLQ, workers, transcode cache, scene phases"},
	{Name: PermUsersManage, Group: PermGroupAdmin, Description: "Users, their role, overrides, password, marker sharing"},
	{Name: PermRolesManage, Group: PermGroupAdmin, Description: "Roles, parents and role permissions"},
	{Name: PermSettingsManage, Group: PermGroupAdmin, Description: "App settings, search config and reindex"},
	{Name: PermStorageManage, Group: PermGroupAdmin, Description: "Storage paths and library scans"},
	{Name: PermDuplicatesManage, Group: PermGroupAdmin, Description: "Duplicates, copies, marker deduplication"},
	{Name: PermTrashManage, Group: PermGroupAdmin, Description: "Trash page: restore and permanent deletion"},
	{Name: PermLibraryHealth, Group: PermGroupAdmin, Description: "Library health"},
	{Name: PermLibraryInsights, Group: PermGroupAdmin, Description: "Curation and processing homepage widgets, trashed scenes in Similar"},
	{Name: PermPornDBUse, Group: PermGroupAdmin, Description: "PornDB search and applying scene metadata"},
	{Name: PermImportUse, Group: PermGroupAdmin, Description: "Import API"},
	{Name: PermStatsViewStreams, Group: PermGroupAdmin, Description: "Stream statistics"},
	{Name: PermTorrentsView, Group: PermGroupTorrents, Description: "See the Torrents pages: list, details, files, states, the scene Source tab", GrantRoles: []string{"moderator"}},
	{Name: PermTorrentsAdd, Group: PermGroupTorrents, Description: "Add .torrent files and magnet links"},
	{Name: PermTorrentsManage, Group: PermGroupTorrents, Description: "Start, stop, recheck, reannounce, file selection, category, tags, share limits, bulk actions"},
	{Name: PermTorrentsDelete, Group: PermGroupTorrents, Description: "Remove torrents from qBittorrent (files kept)"},
	{Name: PermTorrentsDeleteFiles, Group: PermGroupTorrents, Description: "Remove torrents WITH their files from disk (explicit confirmation)"},
	{Name: PermTorrentsLink, Group: PermGroupTorrents, Description: "Link and unlink scenes, run linking and import jobs, adopt existing files"},
	{Name: PermTorrentsPreview, Group: PermGroupTorrents, Description: "Images-first mode, image gallery, video peek, discard preview data"},
	{Name: PermTorrentsTrackers, Group: PermGroupTorrents, Description: "See tracker URLs and download the archived .torrent files (they contain passkeys)"},
	{Name: PermTorrentsClientSettings, Group: PermGroupTorrents, Description: "Read and change the qBittorrent preferences"},
	{Name: PermTorrentsIntegration, Group: PermGroupTorrents, Description: "GoonHub integration settings: toggle, connection, path mappings, defaults"},
	{Name: PermTorrentsPolicies, Group: PermGroupTorrents, Description: "Seeding policies, disk space guard, stream-aware throttling"},
	{Name: PermTorrentsRSS, Group: PermGroupTorrents, Description: "RSS feeds and auto-download rules (feed URLs contain passkeys)"},
	{Name: PermTorrentsHealth, Group: PermGroupTorrents, Description: "Torrent health dashboard and repair actions"},
}

// DeprecatedPermissions are kept in the table but not shown nor checked anymore (folded
// into users:manage).
var DeprecatedPermissions = map[string]bool{
	permUsersCreateLegacy: true,
	permUsersDeleteLegacy: true,
}

// catalogIndex maps a catalog permission name to its position in the catalog.
func catalogIndex() map[string]int {
	idx := make(map[string]int, len(PermissionCatalog))
	for i, p := range PermissionCatalog {
		idx[p.Name] = i
	}
	return idx
}
