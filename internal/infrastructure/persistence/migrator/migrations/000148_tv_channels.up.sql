-- TV channels (docs/TV_CHANNELS.md): linear channels on air 24/7. A channel is a schedule
-- computed by the server (which scene plays from when to when), never a running stream.

-- Instance settings (one row). Missing keys take their defaults (core.TVSettings); the master
-- switch is off by default.
CREATE TABLE tv_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1,
    settings JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_tv_settings_singleton CHECK (id = 1),
    CONSTRAINT chk_tv_settings_object CHECK (jsonb_typeof(settings) = 'object')
);

INSERT INTO tv_settings (id) VALUES (1);

CREATE TABLE tv_channels (
    id BIGSERIAL PRIMARY KEY,
    -- NULL: a channel of the instance; else a personal channel, only its owner sees it
    owner_user_id BIGINT REFERENCES users(id) ON DELETE CASCADE,
    number INTEGER NOT NULL,
    position INTEGER NOT NULL DEFAULT 0,
    name VARCHAR(60) NOT NULL,
    description VARCHAR(500) NOT NULL DEFAULT '',
    icon VARCHAR(64) NOT NULL DEFAULT '',
    color VARCHAR(7) NOT NULL DEFAULT '',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    -- everyone, or roles: the roles of tv_channel_roles only (none left: nobody)
    audience VARCHAR(10) NOT NULL DEFAULT 'everyone',
    -- What the channel airs: {filters (as saved_searches.filters), min_year, max_year,
    -- orientation, order}
    rules JSONB NOT NULL DEFAULT '{}'::jsonb,
    -- Parts of the week with their own rules: [{name, days, start, end, rules}]
    slots JSONB NOT NULL DEFAULT '[]'::jsonb,
    -- Schedule settings of the channel replacing those of the instance
    options JSONB NOT NULL DEFAULT '{}'::jsonb,
    seed BIGINT NOT NULL,
    -- Bumped by every change: a schedule computed for an older version is not stored
    version BIGINT NOT NULL DEFAULT 1,
    -- What it airs changed since its schedule was made: the server makes it again
    outdated BOOLEAN NOT NULL DEFAULT FALSE,
    -- Result of the last generation ('' when it went well) and when it ran
    schedule_error VARCHAR(255) NOT NULL DEFAULT '',
    generated_at TIMESTAMPTZ,
    created_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_tv_channels_number CHECK (number BETWEEN 1 AND 9999),
    CONSTRAINT chk_tv_channels_name CHECK (length(btrim(name)) > 0),
    CONSTRAINT chk_tv_channels_audience CHECK (audience IN ('everyone', 'roles')),
    CONSTRAINT chk_tv_channels_rules CHECK (jsonb_typeof(rules) = 'object'),
    CONSTRAINT chk_tv_channels_slots CHECK (jsonb_typeof(slots) = 'array'),
    CONSTRAINT chk_tv_channels_options CHECK (jsonb_typeof(options) = 'object')
);

CREATE UNIQUE INDEX idx_tv_channels_instance_number ON tv_channels (number) WHERE owner_user_id IS NULL;
CREATE UNIQUE INDEX idx_tv_channels_owner_number ON tv_channels (owner_user_id, number) WHERE owner_user_id IS NOT NULL;

-- Roles a channel with the "roles" audience is for; a renamed role follows, a deleted one leaves
CREATE TABLE tv_channel_roles (
    channel_id BIGINT NOT NULL REFERENCES tv_channels(id) ON DELETE CASCADE,
    role_name VARCHAR(50) NOT NULL REFERENCES roles(name) ON UPDATE CASCADE ON DELETE CASCADE,
    PRIMARY KEY (channel_id, role_name)
);

CREATE INDEX idx_tv_channel_roles_role ON tv_channel_roles (role_name);

-- Uploaded logos, re-encoded to a small square JPEG
CREATE TABLE tv_channel_logos (
    channel_id BIGINT PRIMARY KEY REFERENCES tv_channels(id) ON DELETE CASCADE,
    image BYTEA NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- The schedule: a rolling window generated ahead, kept a while after airing (repeat delay)
CREATE TABLE tv_programmes (
    id BIGSERIAL PRIMARY KEY,
    channel_id BIGINT NOT NULL REFERENCES tv_channels(id) ON DELETE CASCADE,
    -- NULL once the scene is permanently deleted: the slot is then replaced if still to come
    scene_id BIGINT REFERENCES scenes(id) ON DELETE SET NULL,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    -- Programmes of one block of short videos share it (0: not in a block)
    block BIGINT NOT NULL DEFAULT 0,
    CONSTRAINT chk_tv_programmes_period CHECK (ends_at > starts_at),
    -- Checked at the end of each statement: moving the rest of a schedule is one UPDATE
    CONSTRAINT uq_tv_programmes_channel_start UNIQUE (channel_id, starts_at) DEFERRABLE INITIALLY IMMEDIATE
);

CREATE INDEX idx_tv_programmes_channel_end ON tv_programmes (channel_id, ends_at);
CREATE INDEX idx_tv_programmes_scene ON tv_programmes (scene_id);
CREATE INDEX idx_tv_programmes_end ON tv_programmes (ends_at);
