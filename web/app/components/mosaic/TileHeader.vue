<script setup lang="ts">
// Top bar of a mosaic tile: its number (keys 1-9), the title and the marker label, and the
// actions: an O on the scene (like the watch page), focus (bigger tile), open in the watch
// page, replace the source, remove the tile.
defineProps<{
    index: number;
    title: string;
    label: string | null;
    color: string | null;
    focused: boolean;
    /** Watch page at the current time (null while the scene is unknown) */
    watchTo: { path: string; query: Record<string, string> } | null;
    /** The O button (the scene is known and the user may add an O) */
    canJizz: boolean;
    /** The user's O count of the scene, null until known */
    jizzCount: number | null;
}>();

const emit = defineEmits<{
    jizz: [];
    focus: [];
    replace: [];
    remove: [];
}>();

const buttonClass = `flex h-7 w-7 shrink-0 items-center justify-center rounded-md text-white/80
    transition-colors hover:bg-white/15 hover:text-white`;
</script>

<template>
    <div class="flex items-start gap-2" @click.stop>
        <span
            class="mt-0.5 flex h-5 min-w-5 shrink-0 items-center justify-center rounded bg-black/60
                px-1 font-mono text-[10px] font-semibold text-white"
        >
            {{ index + 1 }}
        </span>
        <div class="min-w-0 flex-1">
            <p class="truncate text-xs font-semibold text-white drop-shadow" :title="title">
                {{ title }}
            </p>
            <span
                v-if="label"
                class="mt-0.5 inline-flex max-w-full items-center gap-1 truncate rounded-full
                    bg-black/60 px-1.5 py-px text-[10px] text-white/90"
            >
                <span
                    class="h-1.5 w-1.5 shrink-0 rounded-full"
                    :style="{ backgroundColor: color || 'var(--color-lava)' }"
                />
                {{ label }}
            </span>
        </div>
        <div
            class="flex shrink-0 items-center gap-0.5 rounded-lg bg-black/50 p-0.5 backdrop-blur-sm"
        >
            <button
                v-if="canJizz"
                type="button"
                :class="[buttonClass, 'w-auto min-w-7 gap-0.5 px-1']"
                :title="jizzCount ? `Add an O (${jizzCount} so far)` : 'Add an O'"
                aria-label="Add an O"
                @click="emit('jizz')"
            >
                <Icon name="fluent-emoji-high-contrast:sweat-droplets" size="14" />
                <span v-if="jizzCount" class="font-mono text-[10px] tabular-nums">{{
                    jizzCount
                }}</span>
            </button>
            <button
                type="button"
                :class="buttonClass"
                :title="focused ? 'Back to the same size (Z)' : 'Make bigger (Z)'"
                :aria-label="focused ? 'Back to the same size' : 'Make bigger'"
                :aria-pressed="focused"
                @click="emit('focus')"
            >
                <Icon
                    :name="
                        focused ? 'heroicons:arrows-pointing-in' : 'heroicons:arrows-pointing-out'
                    "
                    size="14"
                />
            </button>
            <NuxtLink
                v-if="watchTo"
                :to="watchTo"
                :class="buttonClass"
                title="Open in the watch page"
                aria-label="Open in the watch page"
            >
                <Icon name="heroicons:arrow-top-right-on-square" size="14" />
            </NuxtLink>
            <button
                type="button"
                :class="buttonClass"
                title="Replace the video"
                aria-label="Replace the video"
                @click="emit('replace')"
            >
                <Icon name="heroicons:arrow-path-rounded-square" size="14" />
            </button>
            <button
                type="button"
                :class="[buttonClass, 'hover:text-lava']"
                title="Remove from the mosaic (X)"
                aria-label="Remove from the mosaic"
                @click="emit('remove')"
            >
                <Icon name="heroicons:x-mark" size="14" />
            </button>
        </div>
    </div>
</template>
