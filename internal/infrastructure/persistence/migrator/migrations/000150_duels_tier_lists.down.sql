-- The duels, rankings and tier lists are lost. The shares of tier lists leave their messages.
UPDATE messages SET attachment_kind = NULL WHERE attachment_kind = 'tier_list';
ALTER TABLE messages
    DROP COLUMN attachment_tier_list_id,
    DROP CONSTRAINT chk_messages_attachment_kind,
    ADD CONSTRAINT chk_messages_attachment_kind
        CHECK (attachment_kind IS NULL OR attachment_kind IN ('scene', 'marker', 'playlist', 'lobby', 'swipe'));

DROP TABLE IF EXISTS duel_settings;
DROP TRIGGER IF EXISTS trg_scenes_forget_ranked ON scenes;
DROP TRIGGER IF EXISTS trg_actors_forget_ranked ON actors;
DROP TRIGGER IF EXISTS trg_studios_forget_ranked ON studios;
DROP TRIGGER IF EXISTS trg_user_scene_markers_forget_ranked ON user_scene_markers;
DROP FUNCTION IF EXISTS forget_ranked_items();
DROP TABLE IF EXISTS tier_list_items;
DROP TABLE IF EXISTS tier_lists;
DROP TABLE IF EXISTS duel_hidden_items;
DROP TABLE IF EXISTS duels;
DROP TABLE IF EXISTS duel_sessions;
DROP TABLE IF EXISTS duel_ratings;
