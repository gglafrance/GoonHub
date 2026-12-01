package data

// SQL conditions of the playlist audiences (docs/PLAYLISTS.md). They mirror the viewer tiers of
// the privacy framework (core.Relationship.Passes, docs/SOCIAL.md): a friend passes friends,
// mutuals and followers; a mutual (both follow each other) passes mutuals and followers; a
// follower (the viewer follows the owner) passes followers; anyone passes public. An explicit
// share (playlist_user_shares) lets a friend of the owner in, whatever the audience, while they
// are friends.

// playlistFriendsSQL: the viewer (?) and the owner of the playlist (alias) are friends.
func playlistFriendsSQL(alias string) string {
	return "EXISTS (SELECT 1 FROM user_friendships puf WHERE puf.user_low_id = LEAST(" + alias +
		".user_id, ?::bigint) AND puf.user_high_id = GREATEST(" + alias + ".user_id, ?::bigint))"
}

// playlistFollowsOwnerSQL: the viewer (?) follows the owner of the playlist (alias).
func playlistFollowsOwnerSQL(alias string) string {
	return "EXISTS (SELECT 1 FROM user_follows pfo WHERE pfo.follower_id = ? AND pfo.followed_id = " + alias + ".user_id)"
}

// playlistFollowedByOwnerSQL: the owner of the playlist (alias) follows the viewer (?).
func playlistFollowedByOwnerSQL(alias string) string {
	return "EXISTS (SELECT 1 FROM user_follows pfb WHERE pfb.follower_id = " + alias + ".user_id AND pfb.followed_id = ?)"
}

// PlaylistOthersVisibleSQL returns the condition "the viewer is in the audience of the playlist
// (alias), or it is explicitly shared with them" and its arguments. It does not look at the
// owner (the owner sees every playlist of theirs) nor at the viewer's permissions.
func PlaylistOthersVisibleSQL(alias string, viewerID uint) (string, []any) {
	v := viewerID
	sql := "(" + alias + ".visibility = 'public'" +
		" OR (" + alias + ".visibility IN ('friends', 'mutuals', 'followers') AND " + playlistFriendsSQL(alias) + ")" +
		" OR (" + alias + ".visibility = 'followers' AND " + playlistFollowsOwnerSQL(alias) + ")" +
		" OR (" + alias + ".visibility = 'mutuals' AND " + playlistFollowsOwnerSQL(alias) + " AND " + playlistFollowedByOwnerSQL(alias) + ")" +
		" OR EXISTS (SELECT 1 FROM playlist_user_shares pus JOIN user_friendships psf" +
		" ON psf.user_low_id = LEAST(" + alias + ".user_id, pus.user_id) AND psf.user_high_id = GREATEST(" + alias + ".user_id, pus.user_id)" +
		" WHERE pus.playlist_id = " + alias + ".id AND pus.user_id = ?))"
	return sql, []any{v, v, v, v, v, v}
}

// PlaylistVisibleSQL returns the condition "the viewer can see the playlist (alias)": their
// own, or, when canViewOthers (playlists:view_public), one whose audience they are in.
func PlaylistVisibleSQL(alias string, viewerID uint, canViewOthers bool) (string, []any) {
	if !canViewOthers {
		return alias + ".user_id = ?", []any{viewerID}
	}
	others, args := PlaylistOthersVisibleSQL(alias, viewerID)
	return "(" + alias + ".user_id = ? OR " + others + ")", append([]any{viewerID}, args...)
}

// playlistRelatedOwnerSQL: the viewer (?) follows the owner of the playlist (alias) or is
// their friend (the "shared" scope also lists their public playlists).
func playlistRelatedOwnerSQL(alias string) string {
	return "(" + playlistFollowsOwnerSQL(alias) + " OR " + playlistFriendsSQL(alias) + ")"
}
