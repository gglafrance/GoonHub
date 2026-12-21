import type { HomepageConfig } from './homepage';
import type { ParsingRulesSettings } from './parsing-rules';
import type { DateFormat } from '~/utils/dateFormat';
import type { WatchLaterAddPosition } from './watchLater';
import type { PlaylistViewMode } from './playlist';

export interface SortPreferences {
    actors: string;
    studios: string;
    markers: string;
    actor_scenes: string;
    studio_scenes: string;
}

export type MarkerView = 'grouped' | 'all';

// Scene list pages that can show their scenes as a grid of cards or as a table
export type SceneListPage = 'search' | 'actor' | 'studio' | 'playlist' | 'explorer';
export type SceneListViewMode = 'grid' | 'table';
export type SceneTableColumn =
    | 'thumbnail'
    | 'title'
    | 'duration'
    | 'resolution'
    | 'file_size'
    | 'rating'
    | 'views'
    | 'studio'
    | 'actors'
    | 'release_date'
    | 'added_at';

export interface SceneListView {
    // Missing page: grid
    pages: Partial<Record<SceneListPage, SceneListViewMode>>;
    // Visible table columns, in display order
    columns: SceneTableColumn[];
}
export type PaginationPosition = 'top' | 'bottom' | 'both';
// Card size of the scene grids (and actor/studio grids)
export type GridDensity = 'compact' | 'comfortable' | 'large';
// Thumbnail scrubber: free (scrolls on its own, click to seek) or centered (like Stash: the centre
// line is the playback position, dragging or wheeling the strip seeks the video)
export type ScrubberMode = 'free' | 'centered';
// Maximum width of the scene list pages: default (usual width), wide, or full (edge to edge)
export type ContentWidth = 'default' | 'wide' | 'full';
export type { DateFormat };

export interface UserSettings {
    id: number;
    user_id: number;
    autoplay: boolean;
    default_volume: number;
    loop: boolean;
    ab_loop_controls: boolean;
    marker_loop: boolean;
    videos_per_page: number;
    default_sort_order: SortOrder;
    default_tag_sort: TagSort;
    marker_thumbnail_cycling: boolean;
    homepage_config: HomepageConfig;
    parsing_rules: ParsingRulesSettings;
    sort_preferences: SortPreferences;
    playlist_auto_advance: PlaylistAutoAdvance;
    playlist_countdown_seconds: number;
    show_page_size_selector: boolean;
    advanced_marker_filters: boolean;
    default_marker_view: MarkerView;
    pagination_position: PaginationPosition;
    date_format: DateFormat;
    player_gestures: boolean;
    gesture_seek_step: number;
    show_replay_heatmap: boolean;
    record_replay_heatmap: boolean;
    scene_card_config: SceneCardConfig;
    scene_list_view: SceneListView;
    grid_density: GridDensity;
    infinite_scroll: boolean;
    show_scrubber: boolean;
    scrubber_mode: ScrubberMode;
    // the mouse wheel over the scrubber scrolls it (free) or seeks (centered); off: the page scrolls
    scrubber_wheel: boolean;
    // blurred glow in the video colours behind the watch page player (on by default)
    ambient_glow: boolean;
    // the What's new window opens on its own after an update (off: only the unread dot)
    whats_new_auto_open: boolean;
    // progress bar on the cards of the scenes watched partway (on by default)
    card_watch_progress?: boolean;
    // a video playing on the watch page goes on in a floating mini-player when another page
    // opens (on by default, docs/MINI_PLAYER.md)
    mini_player?: boolean;
    // the library map names the zones and scenes never watched (off: "???", docs/LIBRARY_MAP.md)
    library_map_show_names?: boolean;
    content_width: ContentWidth;
    // Watch later (docs/WATCH_LATER.md): remove an item once watched to the end (on by
    // default), and where new items go
    watch_later_auto_remove: boolean;
    watch_later_add_position: WatchLaterAddPosition;
    // view the playlist page opens in (docs/PLAYLISTS.md, "Views")
    playlist_view?: PlaylistViewMode;
    max_items_per_page: number;
    // color theme (utils/themes.ts) and accent "#rrggbb"; '' follows the instance default
    theme: string;
    accent_color: string;
    // theme and accent applied, and the instance default (computed by the server, read-only)
    appearance?: AppearanceView;
    created_at: string;
    updated_at: string;
}

/** Appearance of the user (docs/THEMES.md): what is applied, and the instance default. */
export interface AppearanceView {
    theme: string;
    accent_color: string;
    default_theme: string;
    default_accent_color: string;
}

/** Instance default theme and accent (GET /appearance, PUT /admin/appearance). */
export interface AppearanceDefault {
    theme: string;
    accent_color: string;
}

export interface PlayerSettings {
    autoplay: boolean;
    default_volume: number;
    loop: boolean;
}

export interface AppSettings {
    videos_per_page: number;
    default_sort_order: SortOrder;
    marker_thumbnail_cycling: boolean;
}

export type SortOrder =
    | 'created_at_desc'
    | 'created_at_asc'
    | 'title_asc'
    | 'title_desc'
    | 'duration_asc'
    | 'duration_desc'
    | 'size_asc'
    | 'size_desc'
    | 'last_jizz_desc'
    | 'last_jizz_asc'
    | 'jizz_count_desc'
    | 'jizz_count_asc'
    | 'random';

export type TagSort = 'az' | 'za' | 'most' | 'least';

export type KeyboardLayout = 'qwerty' | 'azerty';

export type PlaylistAutoAdvance = 'instant' | 'countdown' | 'manual';

export interface TagSettings {
    default_tag_sort: TagSort;
}

export interface BadgeZone {
    items: string[];
    direction: 'vertical' | 'horizontal';
    // Grid of 1 to 4 columns, filled row by row (horizontal) or column by column (vertical).
    // Absent: one column (vertical) or one row (horizontal), the original layout.
    columns?: number;
}

export interface BadgeZones {
    top_left: BadgeZone;
    top_right: BadgeZone;
    bottom_left: BadgeZone;
    bottom_right: BadgeZone;
}

export interface ContentRow {
    type: 'full' | 'split';
    field?: string;
    mode?: 'short' | 'long';
    left?: string;
    right?: string;
    left_mode?: 'short' | 'long';
    right_mode?: 'short' | 'long';
}

export interface SceneCardConfig {
    badges: BadgeZones;
    content_rows: ContentRow[];
}

export interface ChangePasswordRequest {
    current_password: string;
    new_password: string;
}

export interface ChangeUsernameRequest {
    username: string;
}
