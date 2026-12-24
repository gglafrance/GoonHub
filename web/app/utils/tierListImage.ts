// The picture of a tier list (docs/TIER_LISTS.md, "Export as an image"): the layout, pure and
// tested (web/tests/tierListImage.test.ts), and its drawing on a canvas. Made in the browser from
// the pictures already shown: nothing is sent anywhere.
import type { RankedType } from '~/types/duels';
import type { Tier, TierListItem } from '~/types/tierLists';
import { rankedItemImage } from './rankedItems';
import { itemsByTier, tierTextColor } from './tierLists';

export interface TierImageOptions {
    width: number;
    /** Writes the name of each item over its picture */
    names: boolean;
    title: string;
    subtitle: string;
}

interface Placed {
    x: number;
    y: number;
    w: number;
    h: number;
}

export interface TierImageLayout {
    width: number;
    height: number;
    /** Size reduction applied so that the canvas stays within what browsers accept */
    scale: number;
    rows: { tier: Tier; y: number; height: number; items: (Placed & { item: TierListItem })[] }[];
}

const HEADER = 84;
const LABEL = 120;
const GAP = 6;
const PADDING = 20;
const CELLS: Record<RankedType, { w: number; h: number }> = {
    actor: { w: 90, h: 120 },
    scene: { w: 160, h: 90 },
    marker: { w: 160, h: 90 },
    studio: { w: 140, h: 90 },
};
// Safari refuses larger canvases (16 megapixels, 16384 px a side): bigger lists are scaled down
const MAX_SIDE = 16000;
const MAX_PIXELS = 16_000_000;

/** Where everything goes; only the tiers, not the items waiting to be placed. */
export function tierImageLayout(
    type: RankedType,
    tiers: readonly Tier[],
    items: readonly TierListItem[],
    width: number,
): TierImageLayout {
    const cell = CELLS[type];
    const left = PADDING + LABEL + GAP;
    const perRow = Math.max(1, Math.floor((width - PADDING - left + GAP) / (cell.w + GAP)));
    const groups = itemsByTier(tiers, items);
    let y = HEADER;
    const rows = tiers.map((tier) => {
        const list = groups.get(tier.key) ?? [];
        const lines = Math.max(1, Math.ceil(list.length / perRow));
        const height = lines * (cell.h + GAP) + GAP;
        const row = {
            tier,
            y,
            height,
            items: list.map((item, i) => ({
                item,
                x: left + (i % perRow) * (cell.w + GAP),
                y: y + GAP + Math.floor(i / perRow) * (cell.h + GAP),
                ...cell,
            })),
        };
        y += height + 2;
        return row;
    });
    const height = y + PADDING;
    const scale = Math.min(1, MAX_SIDE / height, Math.sqrt(MAX_PIXELS / (width * height)));
    return { width, height, scale, rows };
}

/** The part of a picture that fills a box, centered (object-fit: cover). */
export function coverCrop(
    imageWidth: number,
    imageHeight: number,
    w: number,
    h: number,
): { sx: number; sy: number; sw: number; sh: number } {
    const scale = Math.max(w / imageWidth, h / imageHeight);
    const sw = w / scale;
    const sh = h / scale;
    return { sx: (imageWidth - sw) / 2, sy: (imageHeight - sh) / 2, sw, sh };
}

/** A file name from the name of a list. */
export function tierImageFileName(name: string): string {
    const base = name
        .normalize('NFKD')
        .replace(/[^\w\s-]/g, '')
        .trim()
        .replace(/\s+/g, '-')
        .toLowerCase()
        .slice(0, 60);
    return `${base || 'tier-list'}.png`;
}

function loadImage(url: string): Promise<HTMLImageElement | null> {
    return new Promise((resolve) => {
        const img = new Image();
        // Only matters for a picture hosted elsewhere: without its consent it cannot be drawn
        img.crossOrigin = 'anonymous';
        img.onload = () => resolve(img);
        img.onerror = () => resolve(null);
        img.src = url;
    });
}

/** Cuts a text with an ellipsis so that it fits. */
function fitText(ctx: CanvasRenderingContext2D, text: string, max: number): string {
    if (ctx.measureText(text).width <= max) return text;
    const chars = [...text];
    while (chars.length > 1 && ctx.measureText(`${chars.join('')}…`).width > max) chars.pop();
    return `${chars.join('')}…`;
}

/** Draws a list on a canvas. `progress` gets the number of pictures loaded. */
export async function drawTierList(
    canvas: HTMLCanvasElement,
    type: RankedType,
    tiers: readonly Tier[],
    items: readonly TierListItem[],
    options: TierImageOptions,
    progress?: (loaded: number, total: number) => void,
): Promise<void> {
    const layout = tierImageLayout(type, tiers, items, options.width);
    const cells = layout.rows.flatMap((r) => r.items);
    const images = new Map<number, HTMLImageElement | null>();
    // A few at a time: hundreds of requests at once would starve the rest of the page
    let next = 0;
    const worker = async () => {
        while (next < cells.length) {
            const { item } = cells[next++]!;
            const url = rankedItemImage(item);
            images.set(item.id, url ? await loadImage(url) : null);
            progress?.(images.size, cells.length);
        }
    };
    await Promise.all(Array.from({ length: 8 }, worker));

    canvas.width = Math.round(layout.width * layout.scale);
    canvas.height = Math.round(layout.height * layout.scale);
    const ctx = canvas.getContext('2d');
    if (!ctx) throw new Error('This browser cannot draw the image');
    ctx.scale(layout.scale, layout.scale);
    const font = getComputedStyle(document.body).fontFamily || 'sans-serif';

    ctx.fillStyle = '#101010';
    ctx.fillRect(0, 0, layout.width, layout.height);
    ctx.textBaseline = 'middle';
    ctx.fillStyle = '#ffffff';
    ctx.font = `600 26px ${font}`;
    ctx.fillText(fitText(ctx, options.title, layout.width - 2 * PADDING), PADDING, 34);
    ctx.fillStyle = '#9a9a9a';
    ctx.font = `14px ${font}`;
    ctx.fillText(fitText(ctx, options.subtitle, layout.width - 2 * PADDING), PADDING, 62);

    for (const row of layout.rows) {
        ctx.fillStyle = '#1b1b1b';
        ctx.fillRect(PADDING, row.y, layout.width - 2 * PADDING, row.height);
        ctx.fillStyle = row.tier.color;
        ctx.fillRect(PADDING, row.y, LABEL, row.height);
        ctx.fillStyle = tierTextColor(row.tier.color);
        ctx.font = `700 ${[...row.tier.name].length <= 3 ? 34 : 17}px ${font}`;
        ctx.textAlign = 'center';
        ctx.fillText(
            fitText(ctx, row.tier.name, LABEL - 12),
            PADDING + LABEL / 2,
            row.y + row.height / 2,
        );
        ctx.textAlign = 'left';
        for (const c of row.items) drawCell(ctx, c, images.get(c.item.id) ?? null, options, font);
    }
}

function drawCell(
    ctx: CanvasRenderingContext2D,
    c: Placed & { item: TierListItem },
    image: HTMLImageElement | null,
    options: TierImageOptions,
    font: string,
) {
    ctx.fillStyle = '#2a2a2a';
    ctx.fillRect(c.x, c.y, c.w, c.h);
    if (image && image.naturalWidth && image.naturalHeight) {
        if (c.item.type === 'studio') {
            // A logo is shown whole
            const s = Math.min((c.w - 12) / image.naturalWidth, (c.h - 12) / image.naturalHeight);
            const w = image.naturalWidth * s;
            const h = image.naturalHeight * s;
            ctx.drawImage(image, c.x + (c.w - w) / 2, c.y + (c.h - h) / 2, w, h);
        } else {
            const { sx, sy, sw, sh } = coverCrop(image.naturalWidth, image.naturalHeight, c.w, c.h);
            ctx.drawImage(image, sx, sy, sw, sh, c.x, c.y, c.w, c.h);
        }
    }
    // Without a picture the name is the only thing to show
    if (!options.names && image) return;
    ctx.fillStyle = 'rgba(0, 0, 0, 0.7)';
    ctx.fillRect(c.x, c.y + c.h - 20, c.w, 20);
    ctx.fillStyle = '#ffffff';
    ctx.font = `11px ${font}`;
    ctx.fillText(fitText(ctx, c.item.name || 'Untitled', c.w - 10), c.x + 5, c.y + c.h - 10);
}
