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
	PermPlaylistsLike      = "playlists:like"
	PermPlaylistsShare     = "playlists:share"
	PermPlaylistsPublish   = "playlists:publish"
	PermPlaylistsDuplicate = "playlists:duplicate"
	PermPlaylistsModerate  = "playlists:moderate"
	PermPlaylistsSmart     = "playlists:smart_create"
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
	PermFeedView           = "feed:view"
	PermTogetherUse        = "goon2gether:use"
	PermTogetherHost       = "goon2gether:host"
	PermTogetherModerate   = "goon2gether:moderate"
	PermEmotesManage       = "emotes:manage"
	PermAuditView          = "audit:view"
	PermAuditViewOwn       = "audit:view_own"
	PermAuditExport        = "audit:export"
	PermWebhooksView       = "webhooks:view"
	PermWebhooksManage     = "webhooks:manage"
	// Editing one's own profile (docs/PROFILES.md, "Permissions")
	PermProfilesEdit         = "profiles:edit"
	PermProfilesLayout       = "profiles:customize_layout"
	PermProfilesCustomTabs   = "profiles:custom_tabs"
	PermProfilesUploadImages = "profiles:upload_images"
	PermWatchLaterUse        = "watch_later:use"
	PermWatchLaterMarkers    = "watch_later:markers"
	// Mosaic player (docs/MOSAIC.md)
	PermMosaicUse  = "mosaic:use"
	PermMosaicSave = "mosaic:save"
	// PMV generator (docs/PMV.md)
	PermPMVUse         = "pmv:use"
	PermPMVUploadMusic = "pmv:upload_music"
	PermPMVShare       = "pmv:share"
	PermPMVPublish     = "pmv:publish"
	PermPMVViewShared  = "pmv:view_shared"
	PermPMVModerate    = "pmv:moderate"
	PermPMVManage      = "pmv:manage"
	// Library map (docs/LIBRARY_MAP.md)
	PermLibraryMapUse        = "library_map:use"
	PermLibraryMapExpedition = "library_map:expedition"
	PermLibraryMapCompare    = "library_map:compare"
	PermLibraryMapManage     = "library_map:manage"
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

// Collaborative playlists (docs/COLLABORATIVE_PLAYLISTS.md)
const (
	PermPlaylistsCollaborate        = "playlists:collaborate"
	PermPlaylistsInviteCollab       = "playlists:invite_collaborators"
	PermPlaylistsCollaborateAnyUser = "playlists:collaborate_any_user"
)

// Permissions of the Goon2gether roulette (docs/GOON2GETHER.md "Roulette").
const (
	PermTogetherRouletteSpin = "goon2gether:roulette_spin"
	PermTogetherRouletteVeto = "goon2gether:roulette_veto"
)

// Swipe Match permissions (docs/SWIPE_MATCH.md).
const (
	PermSwipeUse       = "swipe:use"
	PermSwipeCreate    = "swipe:create"
	PermSwipeInvite    = "swipe:invite"
	PermSwipeInviteAny = "swipe:invite_any_user"
	PermSwipeConfigure = "swipe:configure"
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
	// Tracker index (docs/TRACKER_INDEX.md)
	PermTorrentsIndexer       = "torrents:indexer"
	PermTorrentsIndexerManage = "torrents:indexer_manage"
)

// Integrity check permissions (docs/INTEGRITY_CHECK.md): the check only reads the files.
const (
	PermIntegrityView = "integrity:view"
	PermIntegrityRun  = "integrity:run"
)

// TV channel permissions (docs/TV_CHANNELS.md). Nobody sees anything while the TV is off.
const (
	PermTVWatch          = "tv:watch"
	PermTVPersonal       = "tv:personal"
	PermTVChat           = "tv:chat"
	PermTVReact          = "tv:react"
	PermTVModerateChat   = "tv:moderate_chat"
	PermTVManageChannels = "tv:manage_channels"
	PermTVManageSettings = "tv:manage_settings"
)

// Fingerprint analysis permissions (docs/TRACKLISTS.md): they only read stored fingerprints.
const (
	PermTracklistView  = "tracklist:view"
	PermTracklistEdit  = "tracklist:edit"
	PermAnalysisManage = "analysis:manage"
)

// What's new permissions (docs/WHATS_NEW.md).
const (
	PermAnnouncementsPublish = "announcements:publish"
	PermAnnouncementsManage  = "announcements:manage"
)

// Duels and tier lists (docs/DUELS.md, docs/TIER_LISTS.md)
const (
	PermDuelsUse          = "duels:use"
	PermTierListsView     = "tier_lists:view"
	PermTierListsCreate   = "tier_lists:create"
	PermTierListsShare    = "tier_lists:share"
	PermTierListsPublish  = "tier_lists:publish"
	PermTierListsModerate = "tier_lists:moderate"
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
	PermGroupWhatsNew   = "What's new"
	PermGroupAudit      = "Audit"
	PermGroupWebhooks   = "Webhooks"
	PermGroupProfile    = "Profile"
	PermGroupWatchLater = "Watch later"
	PermGroupMosaic     = "Mosaic"
	PermGroupPMV        = "PMV"
	PermGroupLibraryMap = "Library map"
	PermGroupDuels      = "Duels & tier lists"
	PermGroupTV         = "TV"
	PermGroupAppearance = "Appearance"
	PermGroupSessions   = "Sessions"
	PermGroupInvites    = "Invites"
	PermGroupTorrents   = "Torrents"
	PermGroupSwipe      = "Swipe Match"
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
	{Name: PermTracklistView, Group: PermGroupScenes, Description: "Tracklist tab: the scenes a compilation is made of, and the compilations a scene appears in", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermTracklistEdit, Group: PermGroupScenes, Description: "Correct the tracklists for everyone: hide wrong entries, restore them, tell whether a video is a compilation", GrantRoles: []string{"moderator"}},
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
	{Name: PermPlaylistsPublic, Group: PermGroupPlaylists, Description: "View and play other users' playlists one is in the audience of (public, shared with friends, mutuals, followers or by name)"},
	{Name: PermPlaylistsLike, Group: PermGroupPlaylists, Description: "Like playlists (they go to one's Liked playlists)", GrantFrom: PermPlaylistsPublic},
	{Name: PermPlaylistsShare, Group: PermGroupPlaylists, Description: "Share one's own playlists with friends, mutuals or followers, or with chosen friends", GrantFrom: PermPlaylistsCreate},
	{Name: PermPlaylistsPublish, Group: PermGroupPlaylists, Description: "Make one's own playlists public to every user of the instance (Public tab of the playlists page)", GrantRoles: []string{"moderator"}},
	{Name: PermPlaylistsDuplicate, Group: PermGroupPlaylists, Description: "Duplicate a playlist one can see into a private playlist of one's own (also needs playlists:create)", GrantFrom: PermPlaylistsCreate},
	{Name: PermPlaylistsModerate, Group: PermGroupPlaylists, Description: "Unpublish other users' public playlists (they become private)", GrantRoles: []string{"moderator"}},
	{Name: PermPlaylistsSmart, Group: PermGroupPlaylists, Description: "Create smart playlists (scenes picked by search rules, kept up to date) and edit their rules", GrantFrom: PermPlaylistsCreate},
	{Name: PermPlaylistsCollaborate, Group: PermGroupPlaylists, Description: "Accept invitations to collaborate on other users' playlists and edit them as an editor or manager", GrantRoles: []string{"user", "moderator"}, GrantFrom: PermPlaylistsEdit},
	{Name: PermPlaylistsInviteCollab, Group: PermGroupPlaylists, Description: "Invite collaborators to one's playlists (or, as a manager, editors to a shared one), change their roles and remove them", GrantRoles: []string{"user", "moderator"}, GrantFrom: PermPlaylistsEdit},
	{Name: PermPlaylistsCollaborateAnyUser, Group: PermGroupPlaylists, Description: "Invite users who are not one's friends to collaborate (their privacy setting still applies)", GrantRoles: []string{"moderator"}},
	{Name: PermWatchLaterUse, Group: PermGroupWatchLater, Description: "Keep a personal Watch later queue: add, remove, reorder and play scenes", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermWatchLaterMarkers, Group: PermGroupWatchLater, Description: "Queue markers in Watch later (each plays from its start)", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermMosaicUse, Group: PermGroupMosaic, Description: "Mosaic page: play several scenes and markers at once in a grid, each with its own sound", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermMosaicSave, Group: PermGroupMosaic, Description: "Keep saved mosaics: several mosaics per account, kept on the server, and the \"Add to mosaic\" menus on videos, A-B loops and markers", GrantRoles: []string{"user"}, GrantFrom: PermMosaicUse},
	{Name: PermPMVUse, Group: PermGroupPMV, Description: "PMV page: make music videos of short excerpts cut on the beat, edit and play them", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermPMVUploadMusic, Group: PermGroupPMV, Description: "Upload music for one's PMVs (within the storage quota of the instance)", GrantRoles: []string{"user"}, GrantFrom: PermPMVUse},
	{Name: PermPMVViewShared, Group: PermGroupPMV, Description: "Watch the PMVs shared by other users", GrantRoles: []string{"user"}, GrantFrom: PermPMVUse},
	{Name: PermPMVShare, Group: PermGroupPMV, Description: "Share one's PMVs, music included, with friends, mutual follows or followers", GrantRoles: []string{"user"}, GrantFrom: PermPMVUse},
	{Name: PermPMVPublish, Group: PermGroupPMV, Description: "Publish one's PMVs, music included, to every user", GrantRoles: []string{"moderator"}},
	{Name: PermPMVModerate, Group: PermGroupPMV, Description: "Take other users' public PMVs off the instance", GrantRoles: []string{"moderator"}},
	{Name: PermPMVManage, Group: PermGroupPMV, Description: "Turn PMVs on or off and set their limits (music size and duration, storage, projects, cuts)", GrantFrom: PermSettingsManage},
	{Name: PermLibraryMapUse, Group: PermGroupLibraryMap, Description: "Library map: the library as zones (tags, actors, studios...) that light up as one watches them, and the exploration homepage widget. The folder zones also need files:view_paths and explorer:access", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermLibraryMapExpedition, Group: PermGroupLibraryMap, Description: "Expeditions: draw videos never watched from the map and play them in a row", GrantRoles: []string{"user"}, GrantFrom: PermLibraryMapUse},
	{Name: PermLibraryMapCompare, Group: PermGroupLibraryMap, Description: "Compare one's map with the friends who share their exploration (rough levels per zone), and explore together in a Goon2gether room (which also needs goon2gether:host)", GrantRoles: []string{"user"}, GrantFrom: PermLibraryMapUse},
	{Name: PermLibraryMapManage, Group: PermGroupLibraryMap, Description: "Library map settings of the instance: on or off, when a video counts as watched, expedition and zone limits", GrantFrom: PermSettingsManage},
	{Name: PermDuelsUse, Group: PermGroupDuels, Description: "Duels: compare videos, actors, studios and markers two by two and get a personal ranking out of it", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermTierListsView, Group: PermGroupDuels, Description: "Open the tier lists pages; see, compare and duplicate the lists of other users one is in the audience of", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermTierListsCreate, Group: PermGroupDuels, Description: "Create, fill and edit one's own tier lists (with tier_lists:view)", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermTierListsShare, Group: PermGroupDuels, Description: "Share one's own tier lists with friends, mutuals or followers", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermTierListsPublish, Group: PermGroupDuels, Description: "Make one's own tier lists public to every user of the instance", GrantRoles: []string{"moderator"}},
	{Name: PermTierListsModerate, Group: PermGroupDuels, Description: "Unpublish other users' public tier lists (they become private)", GrantRoles: []string{"moderator"}},
	{Name: PermTVWatch, Group: PermGroupTV, Description: "Watch the TV channels and read the TV guide (when the instance turns the TV on)", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermTVPersonal, Group: PermGroupTV, Description: "Make personal TV channels, seen by their owner only (when the instance allows them)", GrantRoles: []string{"user"}, GrantFrom: PermTVWatch},
	{Name: PermTVChat, Group: PermGroupTV, Description: "Write in the live chat of the TV channels (while it is on)", GrantRoles: []string{"user"}, GrantFrom: PermTVWatch},
	{Name: PermTVReact, Group: PermGroupTV, Description: "Send live reactions over the TV channels, and react to the messages of their chat (while they are on)", GrantRoles: []string{"user"}, GrantFrom: PermTVWatch},
	{Name: PermTVModerateChat, Group: PermGroupTV, Description: "Delete anyone's messages in the chat of the TV channels one may watch", GrantRoles: []string{"moderator"}, GrantFrom: PermTVManageChannels},
	{Name: PermTVManageChannels, Group: PermGroupTV, Description: "Create, edit, order and delete the TV channels of the instance, choose who sees them and rebuild their schedules", GrantFrom: PermSettingsManage},
	{Name: PermTVManageSettings, Group: PermGroupTV, Description: "Turn the TV on or off and change its settings (schedules, viewing, chat and reactions, limits)", GrantFrom: PermSettingsManage},
	{Name: PermTogetherUse, Group: PermGroupTogether, Description: "Join watch lobbies, chat and react", GrantFrom: PermScenesView},
	{Name: PermTogetherHost, Group: PermGroupTogether, Description: "Create watch lobbies", GrantFrom: PermScenesView},
	{Name: PermTogetherModerate, Group: PermGroupTogether, Description: "See and close any lobby, kick and ban, delete chat messages, see who anonymous members are", GrantRoles: []string{"moderator"}},
	{Name: PermTogetherRouletteSpin, Group: PermGroupTogether, Description: "Spin the roulette of a lobby (a random scene from the shared tastes of the members), with control of the lobby", GrantRoles: []string{"user", "moderator"}, GrantFrom: PermTogetherUse},
	{Name: PermTogetherRouletteVeto, Group: PermGroupTogether, Description: "Veto the scene drawn by the roulette (it is drawn again)", GrantRoles: []string{"user", "moderator"}, GrantFrom: PermTogetherUse},
	{Name: PermEmotesManage, Group: PermGroupTogether, Description: "Upload, rename and delete the custom emotes", GrantRoles: []string{"moderator"}},
	{Name: PermSwipeUse, Group: PermGroupSwipe, Description: "Take part in Swipe Match sessions one is invited to: swipe the deck, see the matches", GrantRoles: []string{"user", "moderator"}, GrantFrom: PermScenesView},
	{Name: PermSwipeCreate, Group: PermGroupSwipe, Description: "Create Swipe Match sessions with one's friends, add cards to them, end and delete them", GrantRoles: []string{"user", "moderator"}, GrantFrom: PermScenesView},
	{Name: PermSwipeInvite, Group: PermGroupSwipe, Description: "Invite more people to a running session one created", GrantRoles: []string{"user", "moderator"}, GrantFrom: PermScenesView},
	{Name: PermSwipeInviteAny, Group: PermGroupSwipe, Description: "Invite users who are not one's friends to Swipe Match (their privacy setting still applies)", GrantRoles: []string{"moderator"}},
	{Name: PermSwipeConfigure, Group: PermGroupSwipe, Description: "Swipe Match instance settings: on or off, limits, session lifetime", GrantFrom: PermSettingsManage},
	{Name: PermSocialUse, Group: PermGroupSocial, Description: "Follow users and send or accept friend requests", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermMessagesUse, Group: PermGroupSocial, Description: "Send messages to other users and share videos, markers, playlists and lobbies with them", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermFeedView, Group: PermGroupSocial, Description: "See the activity feed of the people one follows and one's friends (what they like, rate, mark, share), and the Friends activity homepage widget; each activity still follows its author's privacy", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermAnnouncementsPublish, Group: PermGroupWhatsNew, Description: "Publish announcements in everyone's What's new window, edit and delete one's own"},
	{Name: PermAnnouncementsManage, Group: PermGroupWhatsNew, Description: "Edit and delete the announcements of every user"},
	{Name: PermProfilesEdit, Group: PermGroupProfile, Description: "Edit one's own profile: display name, bio, banner from a video, favorite videos and markers", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermProfilesLayout, Group: PermGroupProfile, Description: "Arrange one's own profile: show, hide and reorder tabs, sections and blocks", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermProfilesCustomTabs, Group: PermGroupProfile, Description: "Add custom tabs to one's own profile (needs the layout permission)", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
	{Name: PermProfilesUploadImages, Group: PermGroupProfile, Description: "Upload an avatar and a banner image", GrantRoles: []string{"user"}, GrantFrom: PermScenesView},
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
	{Name: PermIntegrityView, Group: PermGroupProcessing, Description: "Integrity check results: the Corrupt files section of Settings > Health, the integrity line of the watch page (error details also need files:view_technical)", GrantRoles: []string{"moderator"}},
	{Name: PermIntegrityRun, Group: PermGroupProcessing, Description: "Launch integrity checks (quick or full, read only): one scene, a selection or the library"},
	{Name: PermAnalysisManage, Group: PermGroupProcessing, Description: "Fingerprint analyses (tracklists): settings, analyze the library or a scene, pause and cancel", GrantFrom: PermSettingsManage},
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
	{Name: PermTorrentsIndexer, Group: PermGroupTorrents, Description: "Search the torrents of the linked tracker accounts (local index or live), their details, pictures and files"},
	{Name: PermTorrentsIndexerManage, Group: PermGroupTorrents, Description: "Tracker accounts (cookies, passwords), proxies, exclusion rules and the indexing of the trackers"},
	{Name: PermAuditView, Group: PermGroupAudit, Description: "Audit log: every user's actions, sign-ins and system entries (Settings > Audit log)"},
	{Name: PermAuditViewOwn, Group: PermGroupAudit, Description: "Audit log: one's own actions and sign-ins only", GrantRoles: []string{"user", "moderator"}},
	{Name: PermAuditExport, Group: PermGroupAudit, Description: "Export the audit log entries one can see as CSV"},
	{Name: PermWebhooksView, Group: PermGroupWebhooks, Description: "See the Discord webhooks (URLs masked), their events and delivery log, preview messages (Settings > Webhooks)"},
	{Name: PermWebhooksManage, Group: PermGroupWebhooks, Description: "Create, edit, enable, delete and test the Discord webhooks"},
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
