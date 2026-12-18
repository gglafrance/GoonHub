// Color helpers of the themes (docs/THEMES.md): hex parsing, HSL lightness, WCAG contrast.
// Pure functions, unit tested in web/tests/themes.test.ts.

export interface RGB {
    r: number;
    g: number;
    b: number;
}

/** Parses "#rrggbb" or "rrggbb" (any case); null when it is not such a color. */
export function hexToRgb(value: string): RGB | null {
    const m = /^#?([0-9a-f]{6})$/i.exec(value.trim());
    if (!m) return null;
    const n = parseInt(m[1]!, 16);
    return { r: (n >> 16) & 255, g: (n >> 8) & 255, b: n & 255 };
}

/** "#rrggbb" (lower case) or null: the form the server stores. */
export function normalizeHexColor(value: string): string | null {
    const rgb = hexToRgb(value);
    return rgb ? toHexColor(rgb) : null;
}

const clamp255 = (v: number) => Math.min(255, Math.max(0, Math.round(v)));

export function toHexColor({ r, g, b }: RGB): string {
    return '#' + [r, g, b].map((v) => clamp255(v).toString(16).padStart(2, '0')).join('');
}

/** Hue (0-360), saturation and lightness (0-1). */
export function rgbToHsl({ r, g, b }: RGB): { h: number; s: number; l: number } {
    const rn = r / 255;
    const gn = g / 255;
    const bn = b / 255;
    const max = Math.max(rn, gn, bn);
    const min = Math.min(rn, gn, bn);
    const l = (max + min) / 2;
    const d = max - min;
    if (d === 0) return { h: 0, s: 0, l };
    const s = d / (1 - Math.abs(2 * l - 1));
    let h: number;
    if (max === rn) h = ((gn - bn) / d) % 6;
    else if (max === gn) h = (bn - rn) / d + 2;
    else h = (rn - gn) / d + 4;
    h *= 60;
    if (h < 0) h += 360;
    return { h, s, l };
}

export function hslToRgb(h: number, s: number, l: number): RGB {
    const c = (1 - Math.abs(2 * l - 1)) * s;
    const x = c * (1 - Math.abs(((h / 60) % 2) - 1));
    const m = l - c / 2;
    let rgb: [number, number, number];
    if (h < 60) rgb = [c, x, 0];
    else if (h < 120) rgb = [x, c, 0];
    else if (h < 180) rgb = [0, c, x];
    else if (h < 240) rgb = [0, x, c];
    else if (h < 300) rgb = [x, 0, c];
    else rgb = [c, 0, x];
    return { r: (rgb[0] + m) * 255, g: (rgb[1] + m) * 255, b: (rgb[2] + m) * 255 };
}

/** The color with its HSL lightness moved by delta (-1 to 1), clamped. */
export function shiftLightness(rgb: RGB, delta: number): RGB {
    const { h, s, l } = rgbToHsl(rgb);
    return hslToRgb(h, s, Math.min(1, Math.max(0, l + delta)));
}

/** Mix of a and b: t = 0 gives a, 1 gives b. */
export function mixColors(a: RGB, b: RGB, t: number): RGB {
    return { r: a.r + (b.r - a.r) * t, g: a.g + (b.g - a.g) * t, b: a.b + (b.b - a.b) * t };
}

/** WCAG relative luminance (0 black - 1 white). */
export function relativeLuminance({ r, g, b }: RGB): number {
    const lin = (v: number) => {
        const c = v / 255;
        return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
    };
    return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
}

/** WCAG contrast ratio (1 to 21). */
export function contrastRatio(a: RGB, b: RGB): number {
    const la = relativeLuminance(a);
    const lb = relativeLuminance(b);
    return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05);
}
