import type { AppearanceDefault } from '~/types/settings';
import type { AppearanceCache } from '~/utils/themes';

/** A theme and an accent color. */
export interface AppearanceChoice {
    theme: string;
    accent: string;
}

/** Time the cross-fade class stays on <html> when the theme changes (main.css). */
const THEME_SWITCH_MS = 300;

function readCache(): AppearanceCache | null {
    if (!import.meta.client) return null;
    try {
        const raw = localStorage.getItem(APPEARANCE_CACHE_KEY);
        const cache = raw ? (JSON.parse(raw) as AppearanceCache) : null;
        return cache && typeof cache.theme === 'string' && typeof cache.accent === 'string'
            ? cache
            : null;
    } catch {
        return null;
    }
}

/**
 * Theme and accent color applied to the app (docs/THEMES.md). What is applied, by priority: the
 * preview of the Appearance settings while picking, the signed-in user's appearance (from the
 * settings), the instance default (signed out: the login page), and before any of those is known
 * the appearance cached by the last visit (already applied before the first paint by the inline
 * script of nuxt.config.ts). Started once by the appearance plugin.
 */
export const useAppearanceStore = defineStore('appearance', () => {
    const settingsStore = useSettingsStore();
    const authStore = useAuthStore();

    const instanceDefault = ref<AppearanceDefault | null>(null);
    /** Shown while picking in the settings, not saved nor cached */
    const preview = ref<AppearanceChoice | null>(null);
    const cached = readCache();

    /** The user's own appearance as the server resolved it (null signed out or not loaded) */
    const mine = computed<AppearanceChoice | null>(() => {
        const view = authStore.user ? settingsStore.settings?.appearance : undefined;
        return view ? { theme: view.theme, accent: view.accent_color } : null;
    });

    /** The instance default: from the settings when signed in, else from GET /appearance */
    const defaults = computed<AppearanceChoice>(() => {
        const view = authStore.user ? settingsStore.settings?.appearance : undefined;
        if (view) return { theme: view.default_theme, accent: view.default_accent_color };
        if (instanceDefault.value) {
            return {
                theme: instanceDefault.value.theme,
                accent: instanceDefault.value.accent_color,
            };
        }
        return { theme: DEFAULT_THEME_ID, accent: DEFAULT_ACCENT_COLOR };
    });

    const applied = computed<AppearanceChoice>(() => {
        if (preview.value) return preview.value;
        if (mine.value) return mine.value;
        if (!authStore.user && instanceDefault.value) return defaults.value;
        if (cached) return { theme: cached.theme, accent: cached.accent };
        return defaults.value;
    });

    let switchTimer: ReturnType<typeof setTimeout> | null = null;

    function apply(choice: AppearanceChoice, themeChanged: boolean) {
        if (!import.meta.client) return;
        const next = appearanceCache(choice.theme, choice.accent);
        let el = document.getElementById(APPEARANCE_STYLE_ID) as HTMLStyleElement | null;
        if (!el) {
            el = document.createElement('style');
            el.id = APPEARANCE_STYLE_ID;
            document.head.appendChild(el);
        }
        if (el.textContent !== next.css) {
            const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
            if (themeChanged && !reduced) {
                const html = document.documentElement;
                html.classList.add('theme-switching');
                if (switchTimer) clearTimeout(switchTimer);
                switchTimer = setTimeout(
                    () => html.classList.remove('theme-switching'),
                    THEME_SWITCH_MS,
                );
            }
            el.textContent = next.css;
        }
        document
            .querySelector('meta[name="theme-color"]')
            ?.setAttribute('content', next.background);
        // A preview is not kept for the next visit
        if (!preview.value) {
            try {
                localStorage.setItem(APPEARANCE_CACHE_KEY, JSON.stringify(next));
            } catch {
                // storage full or disabled: the theme is applied after the settings load
            }
        }
    }

    async function loadInstanceDefault() {
        try {
            instanceDefault.value = await useApiAppearance().getInstanceAppearance();
        } catch {
            // the cached or built-in appearance stays
        }
    }

    /** Reads the user's appearance again (changed in another tab or by the instance default). */
    async function refreshMine() {
        if (!authStore.user || !settingsStore.settings) return;
        try {
            const view = await useApiAppearance().getMyAppearance();
            if (settingsStore.settings) settingsStore.settings.appearance = view;
        } catch {
            // keeps the current appearance
        }
    }

    function setPreview(choice: AppearanceChoice | null) {
        preview.value = choice;
    }

    let started = false;

    function start() {
        if (started || !import.meta.client) return;
        started = true;
        watch(applied, (next, prev) => apply(next, !!prev && prev.theme !== next.theme), {
            immediate: true,
        });
        // Signed out (login page): the instance default
        watch(
            () => authStore.user?.id,
            (id) => {
                if (id === undefined) void loadInstanceDefault();
            },
            { immediate: true },
        );
        onSSEEvent(APPEARANCE_DEFAULT_SSE_EVENT, (event) => {
            const theme = event.data?.theme;
            const accent = event.data?.accent_color;
            if (typeof theme === 'string' && typeof accent === 'string') {
                instanceDefault.value = { theme, accent_color: accent };
            }
            void refreshMine();
        });
        onSSEEvent(APPEARANCE_SSE_EVENT, () => void refreshMine());
    }

    return {
        instanceDefault,
        preview,
        mine,
        defaults,
        applied,
        setPreview,
        refreshMine,
        loadInstanceDefault,
        start,
    };
});
