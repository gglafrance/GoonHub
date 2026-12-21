<script setup lang="ts">
import type { MapTile } from '~/utils/libraryMapTiles';

// What a zone looks like on the map: the thumbnails of what was watched, under a fog that leaves
// open the share explored. The fog is a static gradient (no blur filter, nothing animated while
// idle); it moves once, when the zone lit up since it was last seen.
const props = defineProps<{
    tile: MapTile;
    width: number;
    height: number;
    /** Thumbnails to show, and whether they may load (the tile is on screen) */
    covers: number;
    load: boolean;
    /** Percent of the tile the fog leaves open */
    opening: number;
}>();

const zone = computed(() => props.tile.zone);
const compare = computed(() => props.tile.comparison);
const shownCovers = computed(() => zone.value?.covers.slice(0, props.covers) ?? []);
const coverGrid = computed(() => {
    const n = shownCovers.value.length;
    if (n < 2) return '';
    if (n === 4) return 'grid-cols-2 grid-rows-2';
    return props.width >= props.height ? 'grid-flow-col auto-cols-fr' : 'auto-rows-fr';
});

const COMPARE_CLASSES: Record<MapComparison, string> = {
    mine: 'bg-lava/25',
    theirs: 'bg-sky-400/25',
    both: 'bg-emerald/20',
    dark: 'library-map-dark',
    unknown: 'library-map-unknown',
};

const showText = computed(() => props.width >= 40 && props.height >= 20);
const showDetail = computed(() => props.width >= 64 && props.height >= 44);
const large = computed(() => props.width >= 170 && props.height >= 90);
</script>

<template>
    <span class="bg-elevated absolute inset-px block overflow-hidden rounded-[4px]">
        <template v-if="compare">
            <span class="absolute inset-0" :class="COMPARE_CLASSES[compare]" />
        </template>
        <template v-else-if="zone">
            <span
                v-if="shownCovers.length"
                class="absolute inset-0 grid"
                :class="coverGrid"
                aria-hidden="true"
            >
                <LibraryMapThumb v-for="id in shownCovers" :key="id" :scene-id="id" :load="load" />
            </span>
            <span v-else-if="tile.share > 0" class="bg-lava/15 absolute inset-0" />
            <span
                v-if="tile.share <= 0"
                class="library-map-dark absolute inset-0"
                aria-hidden="true"
            />
            <span
                v-else-if="tile.share < 1"
                class="library-map-fog absolute inset-0"
                :style="{
                    '--fog-open': `${opening}%`,
                    '--fog-angle': width >= height ? '100deg' : '190deg',
                }"
                aria-hidden="true"
            />
        </template>
        <span v-else class="bg-panel absolute inset-0" />

        <span
            v-if="showText"
            class="from-void/85 absolute inset-x-0 bottom-0 flex flex-col bg-gradient-to-t
                to-transparent px-1.5 pt-3 pb-1"
        >
            <span
                class="truncate leading-tight font-medium"
                :class="[
                    large ? 'text-sm' : 'text-[11px]',
                    tile.named ? 'text-white' : 'text-dim tracking-widest',
                ]"
            >
                {{ tile.label }}
            </span>
            <span v-if="showDetail" class="text-muted truncate font-mono text-[10px]">
                {{ tile.detail }}
            </span>
        </span>

        <!-- Completed: everything in it was watched -->
        <span
            v-if="!compare && tile.share >= 1 && width >= 26 && height >= 26"
            class="bg-void/80 text-emerald absolute top-1 right-1 flex h-4 w-4 items-center
                justify-center rounded-full"
        >
            <Icon name="heroicons:check" size="10" />
        </span>
        <span
            v-if="compare && COMPARISONS[compare].icon && width >= 30 && height >= 30"
            class="absolute top-1 right-1 text-white/80"
        >
            <Icon :name="COMPARISONS[compare].icon" size="12" />
        </span>
    </span>
</template>

<style>
/* The part of a zone the fog leaves open, animated when it grows */
@property --fog-open {
    syntax: '<percentage>';
    inherits: false;
    initial-value: 0%;
}

.library-map-fog {
    background-image: linear-gradient(
        var(--fog-angle, 100deg),
        transparent calc(var(--fog-open) - 6%),
        color-mix(in srgb, var(--color-void) 82%, transparent) calc(var(--fog-open) + 4%),
        color-mix(in srgb, var(--color-void) 97%, transparent) calc(var(--fog-open) + 16%)
    );
    transition: --fog-open 1.1s ease-out;
}

.library-map-dark {
    background-color: var(--color-surface);
    background-image:
        radial-gradient(
            70% 90% at 15% 10%,
            color-mix(in srgb, var(--color-fg) 7%, transparent),
            transparent 70%
        ),
        radial-gradient(
            60% 80% at 90% 85%,
            color-mix(in srgb, var(--color-fg) 5%, transparent),
            transparent 70%
        );
}

.library-map-unknown {
    background-image: repeating-linear-gradient(
        45deg,
        color-mix(in srgb, var(--color-fg) 6%, transparent) 0 4px,
        transparent 4px 10px
    );
}

@media (prefers-reduced-motion: reduce) {
    .library-map-fog {
        transition: none;
    }
}
</style>
