import { describe, expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { contrastRatio, hexToRgb, normalizeHexColor, shiftLightness } from '../app/utils/colorMath';
import type { RGB } from '../app/utils/colorMath';
import {
    ACCENT_PRESETS,
    APPEARANCE_CACHE_KEY,
    APPEARANCE_STYLE_ID,
    DEFAULT_ACCENT_COLOR,
    DEFAULT_THEME_ID,
    MIN_ACCENT_CONTRAST,
    THEMES,
    THEME_TOKENS,
    appearanceCache,
    deriveAccent,
    isPresetAccent,
    isThemeId,
    resolveThemeVars,
    themeById,
    themeCss,
} from '../app/utils/themes';
import { diffSettings } from '../app/utils/settingsPatch';
import type { UserSettings } from '../app/types/settings';

const webDir = join(import.meta.dir, '..');

/** Variables of the @theme block of main.css (the built-in colors). */
function mainCssThemeVars(): Record<string, string> {
    const css = readFileSync(join(webDir, 'app/assets/css/main.css'), 'utf8');
    const block = /@theme \{([^}]*)\}/.exec(css)?.[1] ?? '';
    const vars: Record<string, string> = {};
    for (const m of block.matchAll(/(--color-[a-z-]+):\s*([^;]+);/g)) vars[m[1]!] = m[2]!.trim();
    return vars;
}

/** A CSS color (#rrggbb or rgba()) composited over an opaque background. */
function over(color: string, background: RGB): RGB {
    const hex = hexToRgb(color);
    if (hex) return hex;
    const m = /rgba\((\d+), (\d+), (\d+), ([0-9.]+)\)/.exec(color);
    if (!m) throw new Error(`unparsed color ${color}`);
    const a = Number(m[4]);
    return {
        r: Number(m[1]) * a + background.r * (1 - a),
        g: Number(m[2]) * a + background.g * (1 - a),
        b: Number(m[3]) * a + background.b * (1 - a),
    };
}

describe('colorMath', () => {
    test('normalizes hex colors like the server', () => {
        expect(normalizeHexColor('#FF4D4D')).toBe('#ff4d4d');
        expect(normalizeHexColor(' 2dd4bf ')).toBe('#2dd4bf');
        expect(normalizeHexColor('#fff')).toBeNull();
        expect(normalizeHexColor('red')).toBeNull();
    });

    test('contrast ratio follows WCAG', () => {
        const white = { r: 255, g: 255, b: 255 };
        const black = { r: 0, g: 0, b: 0 };
        expect(contrastRatio(white, black)).toBeCloseTo(21, 5);
        expect(contrastRatio(white, white)).toBeCloseTo(1, 5);
    });

    test('lightness is clamped', () => {
        const white = shiftLightness({ r: 250, g: 250, b: 250 }, 0.5);
        expect([white.r, white.g, white.b].map(Math.round)).toEqual([255, 255, 255]);
    });
});

describe('Deep Space with Lava is the built-in look', () => {
    test('the default theme and accent give exactly the colors of main.css', () => {
        const css = mainCssThemeVars();
        const vars = resolveThemeVars(DEFAULT_THEME_ID, DEFAULT_ACCENT_COLOR);
        for (const [name, value] of Object.entries(vars)) {
            expect(css[name]).toBeDefined();
            const a = css[name]!.toLowerCase();
            expect(a).toBe(value.toLowerCase());
        }
    });

    test('Lava derives the Deep Space shades', () => {
        expect(deriveAccent('#ff4d4d', '#050505')).toEqual({
            base: '#ff4d4d',
            glow: '#ff6b6b',
            ember: '#ff2d2d',
            on: '#ffffff',
            lightened: false,
        });
    });
});

describe('themes', () => {
    test('every theme sets every token', () => {
        for (const theme of THEMES) {
            for (const token of THEME_TOKENS) expect(theme.tokens[token]).toBeTruthy();
        }
        expect(new Set(THEMES.map((t) => t.id)).size).toBe(THEMES.length);
    });

    test('the OLED theme has pure black backgrounds', () => {
        const oled = themeById('oled');
        expect(oled.tokens.void).toBe('#000000');
        expect(oled.tokens.surface).toBe('#000000');
    });

    test('text stays readable on every theme', () => {
        for (const theme of THEMES) {
            const bg = hexToRgb(theme.tokens.void)!;
            expect(contrastRatio(over(theme.tokens.fg, bg), bg)).toBeGreaterThan(12);
            expect(contrastRatio(over(theme.tokens.muted, bg), bg)).toBeGreaterThan(4.5);
            expect(contrastRatio(over(theme.tokens.dim, bg), bg)).toBeGreaterThan(3);
        }
    });

    test('an unknown theme falls back to the default', () => {
        expect(themeById('light').id).toBe(DEFAULT_THEME_ID);
        expect(themeById('').id).toBe(DEFAULT_THEME_ID);
        expect(isThemeId('oled')).toBe(true);
        expect(isThemeId('')).toBe(false);
    });
});

describe('accent colors', () => {
    test('presets are normalized and recognized in any case', () => {
        for (const p of ACCENT_PRESETS) expect(normalizeHexColor(p.color)).toBe(p.color);
        expect(isPresetAccent('#FF4D4D')).toBe(true);
        expect(isPresetAccent('#123456')).toBe(false);
    });

    test('light accents get dark text, saturated ones white text', () => {
        expect(deriveAccent('#ffb020', '#050505').on).toBe('#0a0a0a');
        expect(deriveAccent('#d4d4d8', '#050505').on).toBe('#0a0a0a');
        expect(deriveAccent('#a3e635', '#050505').on).toBe('#0a0a0a');
        expect(deriveAccent('#5b7cff', '#050505').on).toBe('#ffffff');
        expect(deriveAccent('#ff4d8d', '#050505').on).toBe('#ffffff');
    });

    test('text on the accent always reaches 3:1', () => {
        for (const color of ['#ffffff', '#ffff00', '#808080', '#00ff00', '#ff4d4d', '#5b7cff']) {
            const s = deriveAccent(color, '#050505');
            expect(contrastRatio(hexToRgb(s.on)!, hexToRgb(s.base)!)).toBeGreaterThanOrEqual(3);
        }
    });

    test('a dark accent is lightened until readable on the background', () => {
        const s = deriveAccent('#301010', '#050505');
        expect(s.lightened).toBe(true);
        expect(contrastRatio(hexToRgb(s.base)!, hexToRgb('#050505')!)).toBeGreaterThanOrEqual(
            MIN_ACCENT_CONTRAST,
        );
        // the presets are readable as they are on every theme
        for (const theme of THEMES) {
            for (const p of ACCENT_PRESETS) {
                expect(deriveAccent(p.color, theme.tokens.void).lightened).toBe(false);
            }
        }
    });

    test('hover is lighter and the deep shade darker', () => {
        const s = deriveAccent('#5b7cff', '#050505');
        const lum = (hex: string) => contrastRatio(hexToRgb(hex)!, { r: 0, g: 0, b: 0 });
        expect(lum(s.glow)).toBeGreaterThan(lum(s.base));
        expect(lum(s.ember)).toBeLessThan(lum(s.base));
    });

    test('an invalid accent falls back to Lava', () => {
        expect(resolveThemeVars('oled', 'nope')['--color-lava']).toBe('#ff4d4d');
    });
});

describe('cache and boot script', () => {
    test('the cached sheet sets every variable', () => {
        const cache = appearanceCache('ember', '#2DD4BF');
        expect(cache.theme).toBe('ember');
        expect(cache.accent).toBe('#2dd4bf');
        expect(cache.background).toBe(themeById('ember').tokens.void);
        expect(cache.css.startsWith(':root{')).toBe(true);
        expect(cache.css).toContain('--color-lava:#2dd4bf');
        expect(cache.css).toBe(themeCss(resolveThemeVars('ember', '#2dd4bf')));
    });

    test('the inline script of nuxt.config.ts applies the cached sheet', () => {
        const config = readFileSync(join(webDir, 'nuxt.config.ts'), 'utf8');
        const expr = /const appearanceBootScript =([\s\S]*?);\n/.exec(config)?.[1];
        expect(expr).toBeDefined();
        const script = new Function(`return (${expr});`)() as string;
        expect(script).toContain(`'${APPEARANCE_CACHE_KEY}'`);
        expect(script).toContain(`'${APPEARANCE_STYLE_ID}'`);

        const appended: { id: string; textContent: string }[] = [];
        const fakeDocument = {
            createElement: () => ({ id: '', textContent: '' }),
            head: { appendChild: (el: { id: string; textContent: string }) => appended.push(el) },
        };
        const cache = appearanceCache('oled', '#5b7cff');
        const fakeStorage = (value: string | null) => ({ getItem: () => value });
        const run = (stored: string | null) =>
            new Function('localStorage', 'document', script)(fakeStorage(stored), fakeDocument);

        run(JSON.stringify(cache));
        expect(appended).toEqual([{ id: APPEARANCE_STYLE_ID, textContent: cache.css }]);
        // nothing cached, broken JSON or a foreign value: nothing applied, no error
        run(null);
        run('{broken');
        run(JSON.stringify({ css: 'body{display:none}' }));
        expect(appended.length).toBe(1);
    });
});

describe('settings patch', () => {
    test('the computed appearance is never sent, the stored choice is', () => {
        const saved = {
            theme: '',
            accent_color: '',
            appearance: {
                theme: 'deep-space',
                accent_color: '#ff4d4d',
                default_theme: 'deep-space',
                default_accent_color: '#ff4d4d',
            },
        } as unknown as UserSettings;
        const draft = {
            ...saved,
            theme: 'oled',
            appearance: { ...saved.appearance!, theme: 'oled' },
        } as UserSettings;
        expect(diffSettings(saved, draft)).toEqual({ theme: 'oled' });
    });
});
