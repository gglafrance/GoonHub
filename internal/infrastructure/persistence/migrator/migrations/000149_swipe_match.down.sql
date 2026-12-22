-- The invitation messages lose their card (their text stays)
UPDATE messages SET attachment_kind = NULL WHERE attachment_kind = 'swipe';
ALTER TABLE messages DROP CONSTRAINT IF EXISTS chk_messages_attachment_kind;
ALTER TABLE messages ADD CONSTRAINT chk_messages_attachment_kind
    CHECK (attachment_kind IS NULL OR attachment_kind IN ('scene', 'marker', 'playlist', 'lobby'));
ALTER TABLE messages DROP COLUMN IF EXISTS attachment_swipe_uuid;
DROP TABLE IF EXISTS swipe_matches;
DROP TABLE IF EXISTS swipe_votes;
DROP TABLE IF EXISTS swipe_cards;
DROP TABLE IF EXISTS swipe_participants;
DROP TABLE IF EXISTS swipe_sessions;
DROP TABLE IF EXISTS swipe_settings;
