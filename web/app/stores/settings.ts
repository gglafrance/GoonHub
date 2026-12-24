import { defineStore } from 'pinia';
import type {
    UserSettings,
    SortOrder,
    TagSort,
    KeyboardLayout,
    SortPreferences,
    SceneCardConfig,
    MarkerView,
    PaginationPosition,
    DateFormat,
    SceneListView,
    SceneListPage,
    SceneListViewMode,
    SceneTableColumn,
    GridDensity,
    ScrubberMode,
    ContentWidth,
} from '~/types/settings';
import type { ParsingRulesSettings, ParsingPreset } from '~/types/parsing-rules';
import type { SettingsPatch } from '~/utils/settingsPatch';

export const useSettingsStore = defineStore(
    'settings',
    () => {
        const settings = ref<UserSettings | null>(null);
        const draft = ref<UserSettings | null>(null);
        const isLoading = ref(false);
        // when the settings were last loaded (ms, 0: never), not persisted
        const loadedAt = ref(0);
        const error = ref<string | null>(null);
        const theaterMode = ref(false);
        const keyboardLayout = ref<KeyboardLayout>('qwerty');
        const parsingRules = ref<ParsingRulesSettings | null>(null);
        const parsingRulesLoading = ref(false);

        const {
            fetchSettings: apiFetchSettings,
            patchSettings: apiPatchSettings,
            getParsingRules: apiGetParsingRules,
            updateParsingRules: apiUpdateParsingRules,
        } = useApi();

        const autoplay = computed(() => settings.value?.autoplay ?? false);
        const defaultVolume = computed(() => settings.value?.default_volume ?? 100);
        const loop = computed(() => settings.value?.loop ?? false);
        const abLoopControls = computed(() => settings.value?.ab_loop_controls ?? false);
        const markerLoop = computed(() => settings.value?.marker_loop ?? false);
        // Touch gestures on the player (on by default, also for share pages without settings)
        const playerGestures = computed(() => settings.value?.player_gestures ?? true);
        const gestureSeekStep = computed(() =>
            normalizeGestureSeekStep(settings.value?.gesture_seek_step),
        );
        const advancedMarkerFilters = computed(
            () => settings.value?.advanced_marker_filters ?? false,
        );
        const defaultMarkerView = computed<MarkerView>(
            () => settings.value?.default_marker_view ?? 'grouped',
        );
        const paginationPosition = computed<PaginationPosition>(
            () => settings.value?.pagination_position ?? 'bottom',
        );
        const dateFormat = computed<DateFormat>(() => {
            const format = settings.value?.date_format;
            return isDateFormat(format) ? format : DEFAULT_DATE_FORMAT;
        });
        const gridDensity = computed<GridDensity>(() => {
            const density = settings.value?.grid_density;
            return density === 'compact' || density === 'large' ? density : 'comfortable';
        });
        const infiniteScroll = computed(() => settings.value?.infinite_scroll ?? false);
        const showReplayHeatmap = computed(() => settings.value?.show_replay_heatmap ?? true);
        const recordReplayHeatmap = computed(() => settings.value?.record_replay_heatmap ?? true);
        // Thumbnail scrubber strip under the player (off by default)
        const showScrubber = computed(() => settings.value?.show_scrubber ?? false);
        // Its mode: free (default) or centered on the playback position like Stash
        const scrubberMode = computed<ScrubberMode>(() =>
            normalizeScrubberMode(settings.value?.scrubber_mode),
        );
        // Whether the mouse wheel over the scrubber moves it (off by default: the page scrolls)
        const scrubberWheel = computed(() => settings.value?.scrubber_wheel ?? false);
        // Blurred glow in the video colours behind the watch page player (on by default)
        const ambientGlow = computed(() => settings.value?.ambient_glow ?? true);
        // Progress bar on the cards of the scenes watched partway (on by default)
        const cardWatchProgress = computed(() => settings.value?.card_watch_progress ?? true);
        // A video playing on the watch page goes on in the floating mini-player (on by default)
        const miniPlayer = computed(() => settings.value?.mini_player ?? true);
        // The library map names what was never watched (off by default, docs/LIBRARY_MAP.md)
        const libraryMapShowNames = computed(() => settings.value?.library_map_show_names ?? false);
        // Maximum width of the scene list pages (default, wide or full)
        const contentWidth = computed<ContentWidth>(() =>
            normalizeContentWidth(settings.value?.content_width),
        );
        const videosPerPage = computed(() => settings.value?.videos_per_page ?? 20);
        const defaultSortOrder = computed<SortOrder>(
            () => settings.value?.default_sort_order ?? 'created_at_desc',
        );
        const defaultTagSort = computed<TagSort>(() => settings.value?.default_tag_sort ?? 'az');
        const markerThumbnailCycling = computed(
            () => settings.value?.marker_thumbnail_cycling ?? true,
        );
        const sortPreferences = computed<SortPreferences | null>(
            () => settings.value?.sort_preferences ?? null,
        );
        const showPageSizeSelector = computed(
            () => settings.value?.show_page_size_selector ?? false,
        );
        const maxItemsPerPage = computed(() => settings.value?.max_items_per_page ?? 100);

        const defaultSceneCardConfig: SceneCardConfig = {
            badges: {
                top_left: { items: ['rating'], direction: 'vertical' },
                top_right: { items: ['watched'], direction: 'vertical' },
                bottom_left: { items: [], direction: 'vertical' },
                bottom_right: { items: ['duration'], direction: 'horizontal' },
            },
            content_rows: [{ type: 'split', left: 'file_size', right: 'added_at' }],
        };

        const sceneCardConfig = computed<SceneCardConfig>(
            () => settings.value?.scene_card_config ?? defaultSceneCardConfig,
        );

        // Build comma-separated card_fields param from the card config
        const cardFieldsParam = computed(() => {
            const config = sceneCardConfig.value;
            const fieldsSet = new Set<string>();

            // Badge field name -> API card_fields name mapping
            const badgeFieldMap: Record<string, string> = {
                views: 'views',
                resolution: 'resolution',
                rating: 'rating',
                liked: 'liked',
                jizz_count: 'jizz_count',
                frame_rate: 'frame_rate',
                tags: 'tags',
                actors: 'actors',
                watched: 'watched',
            };

            // Content field name -> API card_fields name mapping
            const contentFieldMap: Record<string, string> = {
                views: 'views',
                resolution: 'resolution',
                frame_rate: 'frame_rate',
                description: 'description',
                studio: 'studio',
                tags: 'tags',
                actors: 'actors',
                rating: 'rating',
                jizz_count: 'jizz_count',
            };

            // Scan badge zones
            const zones = [
                config.badges.top_left,
                config.badges.top_right,
                config.badges.bottom_left,
                config.badges.bottom_right,
            ];
            for (const zone of zones) {
                for (const item of zone.items) {
                    if (badgeFieldMap[item]) fieldsSet.add(badgeFieldMap[item]);
                }
            }

            // Scan content rows
            for (const row of config.content_rows) {
                if (row.type === 'full' && row.field) {
                    const field = contentFieldMap[row.field];
                    if (field) fieldsSet.add(field);
                } else if (row.type === 'split') {
                    const left = row.left ? contentFieldMap[row.left] : undefined;
                    if (left) fieldsSet.add(left);
                    const right = row.right ? contentFieldMap[row.right] : undefined;
                    if (right) fieldsSet.add(right);
                }
            }

            // the "Tags & Markers & Actors" field shows the actors too
            if (fieldsSet.has('tags')) fieldsSet.add('actors');

            return fieldsSet.size > 0 ? [...fieldsSet].join(',') : '';
        });

        const sceneListView = computed<SceneListView>(() => {
            const view = settings.value?.scene_list_view;
            return {
                pages: view?.pages ?? {},
                columns: view?.columns?.length ? view.columns : [...DEFAULT_SCENE_TABLE_COLUMNS],
            };
        });

        const sceneListMode = (page: SceneListPage): SceneListViewMode =>
            sceneListView.value.pages[page] ?? 'grid';

        // card_fields of the scene list pages: the card fields, plus the fields of the visible
        // table columns when a page shows a table
        const listFieldsParam = computed(() => {
            const fields = new Set(cardFieldsParam.value ? cardFieldsParam.value.split(',') : []);
            const view = sceneListView.value;
            if (Object.values(view.pages).includes('table')) {
                for (const col of view.columns) {
                    const field = sceneTableColumnDef(col)?.field;
                    if (field) fields.add(field);
                }
            }
            return [...fields].join(',');
        });

        // Saves a new scene list view right away (view toggles and column pickers)
        const saveSceneListView = async (view: SceneListView) => {
            try {
                await saveSettingsNow({ scene_list_view: view });
            } catch (e: unknown) {
                console.error('Failed to save the scene list view:', e);
            }
        };

        const setSceneListMode = (page: SceneListPage, mode: SceneListViewMode) => {
            const view = sceneListView.value;
            return saveSceneListView({ ...view, pages: { ...view.pages, [page]: mode } });
        };

        const setSceneTableColumns = (columns: SceneTableColumn[]) =>
            saveSceneListView({ ...sceneListView.value, columns: [...columns] });

        // Quick display toggles (next to the scene lists), saved right away
        const saveDisplaySetting = async (
            patch: Partial<
                Pick<
                    UserSettings,
                    | 'grid_density'
                    | 'infinite_scroll'
                    | 'show_scrubber'
                    | 'scrubber_mode'
                    | 'content_width'
                    | 'library_map_show_names'
                >
            >,
        ) => {
            try {
                await saveSettingsNow(patch);
            } catch (e: unknown) {
                console.error('Failed to save the display settings:', e);
            }
        };

        const setGridDensity = (density: GridDensity) =>
            saveDisplaySetting({ grid_density: density });

        const setInfiniteScroll = (enabled: boolean) =>
            saveDisplaySetting({ infinite_scroll: enabled });

        // Show/hide toggle of the scrubber on the watch page
        const setShowScrubber = (enabled: boolean) =>
            saveDisplaySetting({ show_scrubber: enabled });

        // Mode switch in the header of the scrubber
        const setScrubberMode = (mode: ScrubberMode) => saveDisplaySetting({ scrubber_mode: mode });

        // Eye button of the library map
        const setLibraryMapShowNames = (enabled: boolean) =>
            saveDisplaySetting({ library_map_show_names: enabled });

        // Width switch in the display menu of the scene lists
        const setContentWidth = (width: ContentWidth) =>
            saveDisplaySetting({ content_width: width });

        const hasUnsavedChanges = computed(() => {
            if (!draft.value || !settings.value) return false;
            return !isEmptySettingsPatch(diffSettings(settings.value, draft.value));
        });

        function initDraft() {
            if (settings.value) {
                draft.value = JSON.parse(JSON.stringify(settings.value));
            }
        }

        function discardDraft() {
            initDraft();
        }

        // sent: the GET /settings request when it was already sent (the auth middleware sends
        // it at startup together with the session check); its answer is handled the same way
        const loadSettings = async (sent?: Promise<Response>) => {
            isLoading.value = true;
            error.value = null;
            try {
                const data: UserSettings = await apiFetchSettings(sent);
                settings.value = data;
                loadedAt.value = Date.now();
                initDraft();
            } catch (e: unknown) {
                const message = e instanceof Error ? e.message : 'Unknown error';
                if (message !== 'Unauthorized') {
                    error.value = message;
                }
            } finally {
                isLoading.value = false;
            }
        };

        // Saves the Settings page draft: only the settings that differ from the loaded ones are
        // sent, so that settings changed meanwhile elsewhere (another tab or device) are kept
        const saveDraft = async () => {
            if (!draft.value || !settings.value) return;
            const patch = diffSettings(settings.value, draft.value);
            if (isEmptySettingsPatch(patch)) return;
            isLoading.value = true;
            error.value = null;
            try {
                const data: UserSettings = await apiPatchSettings(patch);
                settings.value = data;
                initDraft();
            } catch (e: unknown) {
                const message = e instanceof Error ? e.message : 'Unknown error';
                error.value = message;
                throw e;
            } finally {
                isLoading.value = false;
            }
        };

        // Saves some settings right away (quick toggles next to the lists and on the player),
        // without the other unsaved changes of the Settings page draft, which are kept
        const saveSettingsNow = async (patch: SettingsPatch) => {
            if (!settings.value) return;
            const body = JSON.parse(JSON.stringify(patch)) as SettingsPatch;
            // The UI follows right away
            Object.assign(settings.value, JSON.parse(JSON.stringify(body)));
            if (draft.value) Object.assign(draft.value, JSON.parse(JSON.stringify(body)));
            const data: UserSettings = await apiPatchSettings(body);
            const pending =
                draft.value && settings.value ? diffSettings(settings.value, draft.value) : {};
            settings.value = data;
            draft.value = rebaseDraft(data, pending);
        };

        const toggleTheaterMode = () => {
            theaterMode.value = !theaterMode.value;
        };

        const setKeyboardLayout = (layout: KeyboardLayout) => {
            keyboardLayout.value = layout;
        };

        // Parsing rules
        const activePreset = computed<ParsingPreset | null>(() => {
            if (!parsingRules.value || !parsingRules.value.activePresetId) return null;
            return (
                parsingRules.value.presets.find(
                    (p) => p.id === parsingRules.value!.activePresetId,
                ) || null
            );
        });

        const loadParsingRules = async () => {
            parsingRulesLoading.value = true;
            try {
                const data = await apiGetParsingRules();
                parsingRules.value = data;
            } catch (e: unknown) {
                const message = e instanceof Error ? e.message : 'Unknown error';
                if (message !== 'Unauthorized') {
                    console.error('Failed to load parsing rules:', message);
                }
            } finally {
                parsingRulesLoading.value = false;
            }
        };

        const saveParsingRules = async (rules: ParsingRulesSettings) => {
            parsingRulesLoading.value = true;
            try {
                const data = await apiUpdateParsingRules(rules);
                parsingRules.value = data;
            } catch (e: unknown) {
                const message = e instanceof Error ? e.message : 'Unknown error';
                error.value = message;
                throw e;
            } finally {
                parsingRulesLoading.value = false;
            }
        };

        return {
            settings,
            draft,
            isLoading,
            loadedAt,
            error,
            autoplay,
            defaultVolume,
            loop,
            abLoopControls,
            markerLoop,
            playerGestures,
            gestureSeekStep,
            advancedMarkerFilters,
            defaultMarkerView,
            paginationPosition,
            dateFormat,
            gridDensity,
            infiniteScroll,
            setGridDensity,
            setInfiniteScroll,
            showReplayHeatmap,
            recordReplayHeatmap,
            showScrubber,
            setShowScrubber,
            scrubberMode,
            setScrubberMode,
            scrubberWheel,
            ambientGlow,
            cardWatchProgress,
            miniPlayer,
            libraryMapShowNames,
            setLibraryMapShowNames,
            contentWidth,
            setContentWidth,
            videosPerPage,
            defaultSortOrder,
            defaultTagSort,
            markerThumbnailCycling,
            sortPreferences,
            showPageSizeSelector,
            maxItemsPerPage,
            sceneCardConfig,
            cardFieldsParam,
            sceneListView,
            sceneListMode,
            listFieldsParam,
            setSceneListMode,
            setSceneTableColumns,
            hasUnsavedChanges,
            theaterMode,
            keyboardLayout,
            parsingRules,
            parsingRulesLoading,
            activePreset,
            loadSettings,
            saveDraft,
            saveSettingsNow,
            initDraft,
            discardDraft,
            toggleTheaterMode,
            setKeyboardLayout,
            loadParsingRules,
            saveParsingRules,
        };
    },
    {
        persist: {
            key: 'settings-store',
            storage: {
                getItem: (key) => {
                    if (import.meta.client) {
                        return sessionStorage.getItem(key);
                    }
                    return null;
                },
                setItem: (key, value) => {
                    if (import.meta.client) {
                        sessionStorage.setItem(key, value);
                    }
                },
            },
            pick: ['settings', 'theaterMode', 'keyboardLayout'],
        },
    },
);
