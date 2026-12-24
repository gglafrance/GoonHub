import type { PermissionName } from '~/types/permissions';
import type { PaletteItem } from '~/types/command-palette';
import type { Actor } from '~/types/actor';
import type { Studio } from '~/types/studio';

// Pages shown when the palette input is empty (the main navigation)
const CORE_PAGE_IDS = new Set([
    'page:/',
    'page:/search',
    'page:/actors',
    'page:/studios',
    'page:/playlists',
    'page:/watch-later',
    'page:/markers',
    'page:/explorer',
    'page:/history',
    'page:/duplicates',
    'page:/settings',
]);

/**
 * Static entries of the command palette: pages, settings tabs, global actions and the
 * shortcuts tied to the scene being watched. Entries the user lacks the permission for are left out.
 */
export function useCommandPaletteCommands() {
    const authStore = useAuthStore();
    const settingsStore = useSettingsStore();
    const route = useRoute();
    const router = useRouter();
    const { enabled: safeModeEnabled, toggle: toggleSafeMode } = useSafeMode();
    const { enabled: hoverAudioEnabled, toggle: toggleHoverAudio } = useHoverAudio();
    const { shortcutsVisible } = useCommandPalette();
    const { searchScenes } = useApiScenes();
    const { fetchSceneActors } = useApiActors();
    const { fetchSceneStudio } = useApiStudios();
    const watchLater = useWatchLaterStore();
    const libraryMap = useLibraryMapStore();
    const duels = useDuelsStore();
    const tvStore = useTvStore();

    const perms = useMyPermissions();
    const allowed = (item: { permissions?: readonly PermissionName[] }) =>
        !item.permissions || perms.hasAny(...item.permissions);

    const pages = computed<PaletteItem[]>(() => {
        const items: PaletteItem[] = [
            {
                id: 'page:/',
                group: 'pages',
                label: 'Home',
                icon: 'heroicons:home',
                to: '/',
                keywords: ['homepage', 'start'],
            },
            {
                id: 'page:/search',
                group: 'pages',
                label: 'Search',
                icon: 'heroicons:magnifying-glass',
                to: '/search',
                keywords: ['scenes', 'filters', 'browse'],
            },
            {
                id: 'page:/actors',
                group: 'pages',
                label: 'Actors',
                icon: 'heroicons:user-group',
                to: '/actors',
                keywords: ['performers', 'models'],
            },
            {
                id: 'page:/studios',
                group: 'pages',
                label: 'Studios',
                icon: 'heroicons:building-office-2',
                to: '/studios',
            },
            {
                id: 'page:/playlists',
                group: 'pages',
                label: 'Playlists',
                icon: 'heroicons:queue-list',
                to: '/playlists',
            },
            {
                id: 'page:/watch-later',
                group: 'pages',
                label: 'Watch later',
                icon: 'heroicons:clock',
                to: '/watch-later',
                keywords: ['queue', 'later', 'saved'],
                permissions: ['watch_later:use'],
            },
            {
                id: 'page:/together',
                group: 'pages',
                label: 'Together',
                icon: 'heroicons:users',
                to: '/together',
                keywords: ['lobby', 'watch party', 'goon2gether', 'sync'],
                permissions: ['goon2gether:use'],
            },
            {
                id: 'page:/match',
                group: 'pages',
                label: 'Swipe Match',
                icon: 'heroicons:heart',
                to: '/match',
                keywords: ['swipe', 'match', 'tinder', 'what to watch', 'decide'],
                permissions: ['swipe:use'],
            },
            {
                id: 'page:/mosaic',
                group: 'pages',
                label: 'Mosaic',
                icon: 'heroicons:squares-2x2',
                to: '/mosaic',
                keywords: ['grid', 'multi', 'several videos', 'split screen'],
                permissions: ['mosaic:use'],
            },
            ...(libraryMap.canUse
                ? [
                      {
                          id: 'page:/map',
                          group: 'pages' as const,
                          label: 'Library map',
                          icon: LIBRARY_MAP_ICON,
                          to: LIBRARY_MAP_PATH,
                          keywords: ['fog', 'explore', 'treemap', 'expedition', 'unwatched'],
                      },
                  ]
                : []),
            {
                id: 'page:/pmv',
                group: 'pages',
                label: 'PMV',
                icon: 'heroicons:musical-note',
                to: '/pmv',
                keywords: ['music video', 'beat', 'generator', 'compilation', 'edit'],
                permissions: ['pmv:use'],
            },
            {
                id: 'page:/duels',
                group: 'pages',
                label: 'Duels',
                icon: 'heroicons:scale',
                to: '/duels',
                keywords: ['ranking', 'versus', 'compare', 'tournament', 'elo'],
                permissions: ['duels:use'],
            },
            {
                id: 'page:/tier-lists',
                group: 'pages',
                label: 'Tier lists',
                icon: 'heroicons:bars-3-bottom-left',
                to: '/tier-lists',
                keywords: ['ranking', 'tiers', 'best of'],
                permissions: ['tier_lists:view'],
            },
            ...(tvStore.enabled
                ? [
                      {
                          id: 'page:/tv',
                          group: 'pages' as const,
                          label: 'TV',
                          icon: 'heroicons:tv',
                          to: '/tv',
                          keywords: ['channels', 'live', 'guide', 'zap'],
                          permissions: ['tv:watch' as const],
                      },
                  ]
                : []),
            {
                id: 'page:/markers',
                group: 'pages',
                label: 'Markers',
                icon: 'heroicons:bookmark',
                to: '/markers',
                keywords: ['moments', 'labels'],
            },
            {
                id: 'page:/explorer',
                group: 'pages',
                label: 'Explorer',
                icon: 'heroicons:folder',
                to: '/explorer',
                keywords: ['files', 'folders', 'storage'],
                permissions: ['explorer:access'],
            },
            {
                id: 'page:/history',
                group: 'pages',
                label: 'History',
                icon: 'heroicons:clock',
                to: '/history',
                keywords: ['watched', 'activity'],
            },
            {
                id: 'page:/triage',
                group: 'pages',
                label: 'Triage',
                icon: 'heroicons:bolt',
                to: '/triage',
                keywords: ['curate', 'review', 'organize', 'tag', 'rate'],
            },
            {
                id: 'page:/duplicates',
                group: 'pages',
                label: 'Duplicates',
                icon: 'heroicons:document-duplicate',
                to: '/duplicates',
                permissions: ['duplicates:manage'],
                hint: 'Admin',
            },
            {
                id: 'page:/torrents',
                group: 'pages',
                label: 'Torrents',
                icon: 'heroicons:arrow-down-tray',
                to: '/torrents',
                keywords: ['qbittorrent', 'downloads', 'seeding'],
                permissions: ['torrents:view'],
            },
            {
                id: 'page:/whats-new',
                group: 'pages',
                label: "What's new",
                icon: 'heroicons:sparkles',
                to: '/whats-new',
                keywords: ['changelog', 'updates', 'release notes', 'announcements', 'news'],
            },
            {
                id: 'page:/settings',
                group: 'pages',
                label: 'Settings',
                icon: 'heroicons:cog-6-tooth',
                to: '/settings',
                keywords: ['preferences', 'options'],
            },
        ];

        // Homepage tabs (only worth listing when there are several)
        const tabs = settingsStore.settings?.homepage_config?.tabs ?? [];
        if (tabs.length > 1) {
            for (const tab of tabs) {
                items.push({
                    id: `page:/?tab=${tab.id}`,
                    group: 'pages',
                    label: `Home: ${tab.name}`,
                    sublabel: 'Homepage tab',
                    icon: tab.icon || 'heroicons:home',
                    to: `/?tab=${encodeURIComponent(tab.id)}`,
                    keywords: [tab.name],
                });
            }
        }

        for (const section of settingsSections.value) {
            for (const page of section.pages) {
                items.push({
                    id: 'page:' + settingsPageLink(page),
                    group: 'pages',
                    label: page.label,
                    sublabel: section.pages.length > 1 ? section.label : undefined,
                    icon: section.icon,
                    to: settingsPageLink(page),
                    keywords: ['Settings', section.label, page.keywords ?? ''],
                    hint: 'Settings',
                });
            }
        }

        // Duels and tier lists can be turned off for the instance (docs/DUELS.md)
        const off = new Set([
            duels.canDuel ? '' : 'page:/duels',
            duels.canViewTierLists ? '' : 'page:/tier-lists',
        ]);
        return items.filter((item) => allowed(item) && !off.has(item.id));
    });

    const settingsSections = computed(() => visibleSettingsSections(perms.has));

    /** Settings inside the settings pages matching the typed text (docs/SETTINGS.md). */
    const findSettings = (query: string, limit: number): PaletteItem[] =>
        searchSettings(settingsSections.value, query, Infinity)
            // Found by its own name, not only by the name of its page
            .filter((m) => m.setting && m.score >= 3)
            .slice(0, limit)
            .map(({ section, page, setting, to }) => ({
                id: 'setting:' + to,
                group: 'settings',
                label: setting,
                sublabel:
                    section.pages.length > 1 ? `${section.label} › ${page.label}` : section.label,
                icon: section.icon,
                to,
                hint: 'Settings',
            }));

    const corePages = computed(() => pages.value.filter((p) => CORE_PAGE_IDS.has(p.id)));

    const actions = computed<PaletteItem[]>(() => [
        {
            id: 'action:random-scene',
            group: 'actions',
            label: 'Play a random scene',
            icon: 'heroicons:arrows-right-left',
            keywords: ['shuffle', 'surprise', 'lucky'],
            run: async () => {
                const seed = Math.floor(Math.random() * Number.MAX_SAFE_INTEGER);
                const res = await searchScenes({ sort: 'random', seed, limit: 1, page: 1 });
                const scene = res?.data?.[0];
                if (scene) await router.push(`/watch/${scene.id}`);
            },
        },
        {
            id: 'action:safe-mode',
            group: 'actions',
            label: safeModeEnabled.value ? 'Disable safe mode' : 'Enable safe mode',
            icon: safeModeEnabled.value ? 'heroicons:eye' : 'heroicons:eye-slash',
            keywords: ['toggle safe mode', 'blur', 'hide thumbnails'],
            run: toggleSafeMode,
        },
        {
            id: 'action:hover-audio',
            group: 'actions',
            label: hoverAudioEnabled.value ? 'Mute preview sound' : 'Unmute preview sound',
            icon: hoverAudioEnabled.value ? 'heroicons:speaker-x-mark' : 'heroicons:speaker-wave',
            keywords: ['toggle hover audio', 'sound', 'volume', 'mute'],
            run: toggleHoverAudio,
        },
        {
            id: 'action:shortcuts',
            group: 'actions',
            label: 'Show keyboard shortcuts',
            icon: 'heroicons:command-line',
            keywords: ['keys', 'hotkeys', 'help'],
            run: () => {
                shortcutsVisible.value = true;
            },
        },
        {
            id: 'action:logout',
            group: 'actions',
            label: 'Log out',
            icon: 'heroicons:arrow-right-on-rectangle',
            keywords: ['sign out', 'logout'],
            run: () => authStore.logout(),
        },
    ]);

    // Entries tied to the scene being watched, loaded when the palette opens on /watch/:id
    const contextItems = ref<PaletteItem[]>([]);
    let contextSceneId = 0;

    const watchedSceneId = computed(() => {
        if (!route.path.startsWith('/watch/')) return 0;
        const id = Number(route.params.id);
        return Number.isFinite(id) ? id : 0;
    });

    const theaterItem = computed<PaletteItem>(() => ({
        id: 'action:theater-mode',
        group: 'context',
        label: settingsStore.theaterMode ? 'Exit theater mode' : 'Enter theater mode',
        icon: 'heroicons:tv',
        keywords: ['toggle theater mode', 'wide', 'cinema'],
        run: () => settingsStore.toggleTheaterMode(),
    }));

    const loadContext = async () => {
        const sceneId = watchedSceneId.value;
        if (!sceneId) {
            contextItems.value = [];
            contextSceneId = 0;
            return;
        }
        if (sceneId === contextSceneId) return;
        contextSceneId = sceneId;
        contextItems.value = [];

        const [actorsRes, studioRes] = await Promise.allSettled([
            fetchSceneActors(sceneId),
            fetchSceneStudio(sceneId),
        ]);
        if (contextSceneId !== sceneId) return;

        const items: PaletteItem[] = [];
        if (actorsRes.status === 'fulfilled') {
            for (const actor of (actorsRes.value?.data ?? []) as Actor[]) {
                items.push({
                    id: `actor:${actor.uuid}`,
                    group: 'actors',
                    label: `Go to ${actor.name}`,
                    sublabel: 'Actor of this scene',
                    icon: 'heroicons:user',
                    image: actor.image_url || undefined,
                    imageShape: 'portrait',
                    to: `/actors/${actor.uuid}`,
                    keywords: [actor.name, 'actor'],
                });
            }
        }
        if (studioRes.status === 'fulfilled' && studioRes.value?.data) {
            const studio = studioRes.value.data as Studio;
            items.push({
                id: `studio:${studio.uuid}`,
                group: 'studios',
                label: `Go to ${studio.name}`,
                sublabel: 'Studio of this scene',
                icon: 'heroicons:building-office-2',
                image: studio.logo || undefined,
                imageShape: 'square',
                to: `/studios/${studio.uuid}`,
                keywords: [studio.name, 'studio'],
            });
        }
        contextItems.value = items;
    };

    // W on the watch page (docs/WATCH_LATER.md)
    const watchLaterItem = computed<PaletteItem | null>(() => {
        const sceneId = watchedSceneId.value;
        if (!sceneId || !watchLater.canUse) return null;
        const queued = watchLater.hasScene(sceneId);
        return {
            id: 'action:watch-later',
            group: 'context',
            label: queued ? 'Remove from Watch later' : 'Add to Watch later',
            icon: queued ? 'heroicons:clock-solid' : 'heroicons:clock',
            keywords: ['watch later', 'queue', 'save for later'],
            run: () => {
                watchLater.toggleScene(sceneId).catch(() => {});
            },
        };
    });

    const context = computed<PaletteItem[]>(() => {
        if (!watchedSceneId.value) return [];
        const items = [...contextItems.value, theaterItem.value];
        if (watchLaterItem.value) items.push(watchLaterItem.value);
        return items;
    });

    return {
        pages,
        corePages,
        findSettings,
        actions,
        context,
        loadContext,
        allowed,
        isSuperuser: perms.isSuperuser,
    };
}
