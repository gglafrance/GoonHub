-- The entertainment pages (Swipe Match, PMV, Map, Duels, Tier lists, TV) move into the Play
-- folder of every stored header layout (docs/NAVIGATION.md); accounts without a stored layout
-- follow the default one, which has it. Hidden pages stay hidden, and those a user filed in a
-- folder of their own stay there.
DO $$
DECLARE
    pages     CONSTANT TEXT[] := ARRAY['swipe_match', 'pmv', 'library_map', 'duels', 'tier_lists', 'tv'];
    row_      RECORD;
    l         JSONB;
    zone_     TEXT[];
    folders   JSONB;
    kept      TEXT[];
    moved     JSONB;
    has_play  BOOLEAN;
    placed    BOOLEAN;
BEGIN
    FOR row_ IN SELECT user_id, layout FROM user_nav_layouts FOR UPDATE LOOP
        l := row_.layout;
        IF jsonb_typeof(l #> '{bars,nav,left}') IS DISTINCT FROM 'array' THEN
            CONTINUE;
        END IF;
        folders := CASE WHEN jsonb_typeof(l -> 'folders') = 'array' THEN l -> 'folders' ELSE '[]'::jsonb END;
        has_play := EXISTS (SELECT 1 FROM jsonb_array_elements(folders) f WHERE f ->> 'id' = 'play');
        -- 12 folders is the most a layout can have
        IF NOT has_play AND jsonb_array_length(folders) >= 12 THEN
            CONTINUE;
        END IF;

        -- Hidden pages and those already in a folder do not move
        SELECT COALESCE(array_agg(id), ARRAY[]::TEXT[]) INTO kept FROM (
            SELECT jsonb_array_elements_text(l -> 'hidden') AS id
            WHERE jsonb_typeof(l -> 'hidden') = 'array'
            UNION ALL
            SELECT i.id
            FROM jsonb_array_elements(folders) f
            CROSS JOIN LATERAL jsonb_array_elements_text(
                CASE WHEN jsonb_typeof(f -> 'items') = 'array' THEN f -> 'items' ELSE '[]'::jsonb END) AS i(id)
        ) k;
        SELECT COALESCE(jsonb_agg(p.id ORDER BY p.ord), '[]'::jsonb) INTO moved
        FROM unnest(pages) WITH ORDINALITY AS p(id, ord)
        WHERE NOT (p.id = ANY (kept));
        IF jsonb_array_length(moved) = 0 THEN
            CONTINUE;
        END IF;

        placed := FALSE;
        FOR zone_ IN
            SELECT ARRAY['bars', b.bar, z.zone]
            FROM unnest(ARRAY['top', 'nav']) AS b(bar)
            CROSS JOIN unnest(ARRAY['left', 'center', 'right']) AS z(zone)
        LOOP
            IF jsonb_typeof(l #> zone_) IS DISTINCT FROM 'array' THEN
                CONTINUE;
            END IF;
            placed := placed OR (l #> zone_) ? 'folder:play';
            l := jsonb_set(l, zone_, (
                SELECT COALESCE(jsonb_agg(e.v ORDER BY e.ord), '[]'::jsonb)
                FROM jsonb_array_elements(l #> zone_) WITH ORDINALITY AS e(v, ord)
                WHERE NOT (e.v #>> '{}' = ANY (pages))
            ));
        END LOOP;

        IF has_play THEN
            SELECT jsonb_agg(
                CASE WHEN f.v ->> 'id' = 'play'
                    THEN jsonb_set(f.v, '{items}',
                        CASE WHEN jsonb_typeof(f.v -> 'items') = 'array' THEN f.v -> 'items' ELSE '[]'::jsonb END || moved)
                    ELSE f.v END
                ORDER BY f.ord) INTO folders
            FROM jsonb_array_elements(folders) WITH ORDINALITY AS f(v, ord);
        ELSE
            folders := folders || jsonb_build_array(jsonb_build_object(
                'id', 'play', 'name', 'Play', 'icon', 'heroicons:puzzle-piece', 'items', moved));
        END IF;
        l := jsonb_set(l, '{folders}', folders);
        IF NOT placed THEN
            l := jsonb_set(l, '{bars,nav,left}', (l #> '{bars,nav,left}') || '["folder:play"]'::jsonb);
        END IF;
        UPDATE user_nav_layouts SET layout = l WHERE user_id = row_.user_id;
    END LOOP;
END $$;
