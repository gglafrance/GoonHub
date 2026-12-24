-- Layout of a saved mosaic (docs/MOSAIC.md, "Layout"): smart (each video as big as possible,
-- from the aspect ratios of the videos) or grid (uniform cells). Smart by default, also for the
-- mosaics saved before this migration.
ALTER TABLE user_mosaics
    ADD COLUMN layout VARCHAR(10) NOT NULL DEFAULT 'smart'
        CONSTRAINT chk_user_mosaics_layout CHECK (layout IN ('smart', 'grid'));
