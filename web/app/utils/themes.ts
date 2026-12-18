// Color themes and accent colors (docs/THEMES.md). A theme sets the background, text and border
// tokens; the accent color sets --color-lava and its derived shades. Every color of the app reads
// these CSS variables (Tailwind tokens of main.css), so applying them recolors the whole app.
// The theme ids and preset colors must match the server catalog
// (internal/core/appearance_catalog.go, checked by TestAppearanceCatalog_MatchesFrontend: keep the
// one-line `id: '...', // theme` and `{ id, name, color }` forms). Unit tests: web/tests/themes.test.ts.
import {
    contrastRatio,
    mixColors,
    normalizeHexColor,
    hexToRgb,
    shiftLightness,
    toHexColor,
} from './colorMath';
import type { RGB } from './colorMath';

/** Tokens a theme sets (CSS variable --color-<name>). */
export const THEME_TOKENS = [
    'void',
    'surface',
    'panel',
    'elevated',
    'fg',
    'muted',
    'dim',
    'border',
    'border-hover',
] as const;

export type ThemeToken = (typeof THEME_TOKENS)[number];

export interface ThemeDefinition {
    id: string;
    name: string;
    description: string;
    tokens: Record<ThemeToken, string>;
}

export const DEFAULT_THEME_ID = 'deep-space';
export const DEFAULT_ACCENT_COLOR = '#ff4d4d';

// Text and borders of the white-on-black themes (Deep Space values)
const WHITE_TEXT = {
    fg: 'rgba(255, 255, 255, 0.9)',
    muted: 'rgba(255, 255, 255, 0.6)',
    dim: 'rgba(255, 255, 255, 0.35)',
    border: 'rgba(255, 255, 255, 0.08)',
    'border-hover': 'rgba(255, 255, 255, 0.15)',
};

export const THEMES: ThemeDefinition[] = [
    {
        id: 'deep-space', // theme
        name: 'Deep Space',
        description: 'Midnight black panels with subtle white borders (default)',
        tokens: {
            void: '#050505',
            surface: '#0a0a0a',
            panel: '#0f0f0f',
            elevated: '#141414',
            ...WHITE_TEXT,
        },
    },
    {
        id: 'oled', // theme
        name: 'OLED Black',
        description: 'Pure black backgrounds, panels just above black',
        tokens: {
            void: '#000000',
            surface: '#000000',
            panel: '#070707',
            elevated: '#0e0e0e',
            ...WHITE_TEXT,
        },
    },
    {
        id: 'graphite', // theme
        name: 'Graphite',
        description: 'Softer charcoal grays, easier on the eyes in a lit room',
        tokens: {
            void: '#111214',
            surface: '#16171a',
            panel: '#1b1c20',
            elevated: '#222328',
            fg: 'rgba(255, 255, 255, 0.9)',
            muted: 'rgba(255, 255, 255, 0.62)',
            dim: 'rgba(255, 255, 255, 0.4)',
            border: 'rgba(255, 255, 255, 0.09)',
            'border-hover': 'rgba(255, 255, 255, 0.17)',
        },
    },
    {
        id: 'ember', // theme
        name: 'Ember',
        description: 'Warm brown-black with cream text',
        tokens: {
            void: '#0b0807',
            surface: '#110d0b',
            panel: '#16110e',
            elevated: '#1d1713',
            fg: 'rgba(255, 247, 240, 0.9)',
            muted: 'rgba(255, 240, 228, 0.62)',
            dim: 'rgba(255, 236, 222, 0.38)',
            border: 'rgba(255, 228, 210, 0.09)',
            'border-hover': 'rgba(255, 228, 210, 0.17)',
        },
    },
    {
        id: 'contrast', // theme
        name: 'High Contrast',
        description: 'Black backgrounds, brighter text and stronger borders',
        tokens: {
            void: '#000000',
            surface: '#000000',
            panel: '#0a0a0a',
            elevated: '#141414',
            fg: '#ffffff',
            muted: 'rgba(255, 255, 255, 0.82)',
            dim: 'rgba(255, 255, 255, 0.62)',
            border: 'rgba(255, 255, 255, 0.24)',
            'border-hover': 'rgba(255, 255, 255, 0.42)',
        },
    },
];

export interface AccentPreset {
    id: string;
    name: string;
    color: string;
}

export const ACCENT_PRESETS: AccentPreset[] = [
    { id: 'lava', name: 'Lava', color: '#ff4d4d' },
    { id: 'rose', name: 'Rose', color: '#ff4d8d' },
    { id: 'orange', name: 'Orange', color: '#ff7a33' },
    { id: 'amber', name: 'Amber', color: '#ffb020' },
    { id: 'lime', name: 'Lime', color: '#a3e635' },
    { id: 'mint', name: 'Mint', color: '#2dd4bf' },
    { id: 'sky', name: 'Sky', color: '#38bdf8' },
    { id: 'blue', name: 'Blue', color: '#5b7cff' },
    { id: 'violet', name: 'Violet', color: '#a78bfa' },
    { id: 'silver', name: 'Silver', color: '#d4d4d8' },
];

/** The theme with this id, the default theme when it is unknown. */
export function themeById(id: string | null | undefined): ThemeDefinition {
    return THEMES.find((t) => t.id === id) ?? THEMES[0]!;
}

export function isThemeId(id: string): boolean {
    return THEMES.some((t) => t.id === id);
}

/** Whether a color is one of the presets (any case). */
export function isPresetAccent(color: string): boolean {
    const c = normalizeHexColor(color);
    return c !== null && ACCENT_PRESETS.some((p) => p.color === c);
}

// Lightness steps of the derived shades, calibrated so that Lava gives exactly the Deep Space
// shades: #ff4d4d -> glow #ff6b6b, ember #ff2d2d
const GLOW_LIGHTNESS = 15 / 255;
const EMBER_LIGHTNESS = -16 / 255;

/** Minimum contrast of the accent against the page background (WCAG 1.4.11, UI and large text). */
export const MIN_ACCENT_CONTRAST = 3;
/** White text on the accent fills as long as it reaches this ratio (Lava gives 3.3). */
export const MIN_ON_ACCENT_CONTRAST = 3;

const WHITE: RGB = { r: 255, g: 255, b: 255 };
const DARK_TEXT: RGB = { r: 10, g: 10, b: 10 };

export interface AccentShades {
    /** Accent (--color-lava): text, borders, fills */
    base: string;
    /** Lighter shade (--color-lava-glow): hover of the fills, glows */
    glow: string;
    /** Deeper shade (--color-ember): gradients, pressed */
    ember: string;
    /** Text on an accent fill (--color-on-lava): white, or near black on light accents */
    on: string;
    /** The accent was lightened to stay readable on the theme background */
    lightened: boolean;
}

/**
 * Shades of an accent color on a background. Contrast safeguards: an accent too dark to read on
 * the background is lightened until it reaches MIN_ACCENT_CONTRAST, and the text on accent fills
 * turns near black when white would not reach MIN_ON_ACCENT_CONTRAST.
 */
export function deriveAccent(color: string, background: string): AccentShades {
    let base = hexToRgb(color) ?? hexToRgb(DEFAULT_ACCENT_COLOR)!;
    const bg = hexToRgb(background) ?? { r: 5, g: 5, b: 5 };
    let lightened = false;
    for (let t = 0.05; contrastRatio(base, bg) < MIN_ACCENT_CONTRAST && t <= 1.0001; t += 0.05) {
        base = mixColors(hexToRgb(color) ?? base, WHITE, t);
        lightened = true;
    }
    base = hexToRgb(toHexColor(base))!;
    const whiteContrast = contrastRatio(WHITE, base);
    const on =
        whiteContrast >= MIN_ON_ACCENT_CONTRAST || whiteContrast >= contrastRatio(DARK_TEXT, base)
            ? '#ffffff'
            : toHexColor(DARK_TEXT);
    return {
        base: toHexColor(base),
        glow: toHexColor(shiftLightness(base, GLOW_LIGHTNESS)),
        ember: toHexColor(shiftLightness(base, EMBER_LIGHTNESS)),
        on,
        lightened,
    };
}

/** CSS variables of a theme and an accent (names with the leading --). */
export function resolveThemeVars(themeId: string, accent: string): Record<string, string> {
    const theme = themeById(themeId);
    const vars: Record<string, string> = {};
    for (const token of THEME_TOKENS) vars[`--color-${token}`] = theme.tokens[token];
    const shades = deriveAccent(accent, theme.tokens.void);
    vars['--color-lava'] = shades.base;
    vars['--color-lava-glow'] = shades.glow;
    vars['--color-ember'] = shades.ember;
    vars['--color-on-lava'] = shades.on;
    return vars;
}

/** The style sheet applying the variables (unlayered: it wins over the Tailwind theme layer). */
export function themeCss(vars: Record<string, string>): string {
    const body = Object.entries(vars)
        .map(([name, value]) => `${name}:${value}`)
        .join(';');
    return `:root{${body}}`;
}

/** localStorage key of the last applied appearance, read before the first paint (nuxt.config.ts). */
export const APPEARANCE_CACHE_KEY = 'goonhub:appearance';
/** Id of the <style> element holding the theme variables. */
export const APPEARANCE_STYLE_ID = 'goonhub-theme';

/** What is cached for the next page load. */
export interface AppearanceCache {
    theme: string;
    accent: string;
    css: string;
    /** Page background (theme-color meta, html background before the CSS loads) */
    background: string;
}

export function appearanceCache(themeId: string, accent: string): AppearanceCache {
    const vars = resolveThemeVars(themeId, accent);
    return {
        theme: themeById(themeId).id,
        accent: normalizeHexColor(accent) ?? DEFAULT_ACCENT_COLOR,
        css: themeCss(vars),
        background: vars['--color-void']!,
    };
}

/** SSE event: the instance default changed (broadcast, data: theme, accent_color). */
export const APPEARANCE_DEFAULT_SSE_EVENT = 'appearance:default';
/** SSE event: the user's appearance changed in another tab or device (targeted, no data). */
export const APPEARANCE_SSE_EVENT = 'settings:appearance';
