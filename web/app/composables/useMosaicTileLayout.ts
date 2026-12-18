import type { Ref } from 'vue';
import type { MosaicTile } from '~/utils/mosaic';

// Size changes are applied at most this often (a window being resized fires many)
const RESIZE_DEBOUNCE_MS = 60;
// The tiles do not glide while the box is being resized
const RESIZE_SETTLE_MS = 200;

/**
 * Places the tiles of a mosaic (docs/MOSAIC.md, "Layout"): the rectangles of the smart or grid
 * layout (utils/mosaicLayout.ts) from the aspect ratio of each video (its scene's size, 16:9
 * while unknown), the big tile and the size of the grid box (ResizeObserver, debounced; the
 * fullscreen changes the box too). The tiles are rendered in a stable order (by uid) and only
 * their position changes: moving a tile never reloads its video.
 */
export const useMosaicTileLayout = (
    mosaic: ReturnType<typeof useMosaic>,
    gridEl: Ref<HTMLElement | null>,
) => {
    const { tiles, focusIndex, layout } = mosaic;
    const size = ref({ width: 0, height: 0 });
    const resizing = ref(false);

    const aspects = computed(() =>
        tiles.value.map((t) => {
            const scene = mosaic.info(t).scene;
            return videoAspect(scene?.width, scene?.height);
        }),
    );

    const result = computed(() =>
        computeMosaicLayout({
            aspects: aspects.value,
            width: size.value.width,
            height: size.value.height,
            gap: MOSAIC_LAYOUT_GAP,
            focus: focusIndex.value,
            mode: layout.value,
        }),
    );

    const indexOf = computed(() => new Map(tiles.value.map((t, i) => [t.uid, i])));

    /** The tiles in a stable DOM order: reordering them only moves their boxes. */
    const stableTiles = computed<MosaicTile[]>(() =>
        [...tiles.value].sort((a, b) => a.uid - b.uid),
    );

    const tileIndex = (uid: number) => indexOf.value.get(uid) ?? -1;

    const tileStyle = (uid: number): Record<string, string> => {
        const r = result.value.rects[tileIndex(uid)];
        if (!r) return { display: 'none' };
        return {
            left: `${r.x}px`,
            top: `${r.y}px`,
            width: `${r.w}px`,
            height: `${r.h}px`,
        };
    };

    let pending: { width: number; height: number } | null = null;
    let debounceTimer: ReturnType<typeof setTimeout> | null = null;
    let settleTimer: ReturnType<typeof setTimeout> | null = null;

    const apply = () => {
        debounceTimer = null;
        if (pending) size.value = pending;
        pending = null;
    };

    const onResize = (width: number, height: number) => {
        if (size.value.width === width && size.value.height === height) return;
        pending = { width, height };
        // The first size is applied at once, the next ones after a short pause
        if (size.value.width === 0 || size.value.height === 0) apply();
        else if (!debounceTimer) debounceTimer = setTimeout(apply, RESIZE_DEBOUNCE_MS);
        resizing.value = true;
        if (settleTimer) clearTimeout(settleTimer);
        settleTimer = setTimeout(() => (resizing.value = false), RESIZE_SETTLE_MS);
    };

    let observer: ResizeObserver | null = null;
    onMounted(() => {
        observer = new ResizeObserver((entries) => {
            const rect = entries[0]?.contentRect;
            if (rect) onResize(rect.width, rect.height);
        });
        if (gridEl.value) observer.observe(gridEl.value);
    });
    watch(gridEl, (el, old) => {
        if (old) observer?.unobserve(old);
        if (el) observer?.observe(el);
    });
    onBeforeUnmount(() => {
        observer?.disconnect();
        if (debounceTimer) clearTimeout(debounceTimer);
        if (settleTimer) clearTimeout(settleTimer);
    });

    const toggleLayout = () => {
        layout.value = layout.value === 'smart' ? 'grid' : 'smart';
    };

    return { size, result, stableTiles, tileIndex, tileStyle, resizing, toggleLayout };
};
