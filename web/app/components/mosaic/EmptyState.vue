<script setup lang="ts">
// Mosaic without tiles: what it does and where to add from.
const emit = defineEmits<{
    add: [];
}>();
</script>

<template>
    <div
        class="border-border flex flex-col items-center justify-center rounded-xl border
            border-dashed p-6 text-center"
    >
        <div
            class="bg-lava/10 border-lava/20 mb-3 flex h-12 w-12 items-center justify-center
                rounded-full border"
        >
            <Icon name="heroicons:squares-2x2" size="22" class="text-lava" />
        </div>
        <h2 class="text-sm font-semibold text-white">Play several videos at once</h2>
        <p class="text-dim mt-1 max-w-sm text-xs">
            Up to {{ MOSAIC_MAX_TILES }} scenes or markers in a grid, each with its own volume: hear
            one, a few or all of them together.
        </p>
        <button
            type="button"
            class="bg-lava hover:bg-lava-glow mt-4 inline-flex items-center gap-1.5 rounded-lg px-3
                py-1.5 text-xs font-semibold text-white transition-all"
            @click="emit('add')"
        >
            <Icon name="heroicons:plus" size="14" />
            Add videos or markers
        </button>
        <p class="text-dim mt-3 max-w-sm text-[11px]">
            You can also use "Add to mosaic" on a video, on the A-B loop of the player or on a
            marker, select scenes in the search and use the selection bar, or open a playlist or a
            marker label in the mosaic.
        </p>
    </div>
</template>
