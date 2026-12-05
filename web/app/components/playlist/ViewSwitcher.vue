<script setup lang="ts">
import type { PlaylistViewMode } from '~/types/playlist';

// View of the playlist page (docs/PLAYLISTS.md, "Views"): a segmented control, one radio per
// view. Arrow keys (and Home/End) move between the views like a radio group; the labels hide on
// phones, the icons stay.
const props = defineProps<{ modelValue: PlaylistViewMode }>();
const emit = defineEmits<{ 'update:modelValue': [value: PlaylistViewMode] }>();

const buttons = ref<HTMLButtonElement[]>([]);

const select = (value: PlaylistViewMode, focus = false) => {
    if (value !== props.modelValue) emit('update:modelValue', value);
    if (focus) {
        const index = PLAYLIST_VIEW_OPTIONS.findIndex((o) => o.value === value);
        nextTick(() => buttons.value[index]?.focus());
    }
};

const onKeydown = (event: KeyboardEvent, index: number) => {
    const count = PLAYLIST_VIEW_OPTIONS.length;
    let target: number | null = null;
    if (event.key === 'ArrowRight' || event.key === 'ArrowDown') target = (index + 1) % count;
    else if (event.key === 'ArrowLeft' || event.key === 'ArrowUp')
        target = (index - 1 + count) % count;
    else if (event.key === 'Home') target = 0;
    else if (event.key === 'End') target = count - 1;
    if (target === null) return;
    event.preventDefault();
    select(PLAYLIST_VIEW_OPTIONS[target]!.value, true);
};
</script>

<template>
    <div
        class="border-border bg-panel/80 flex items-center rounded-lg border p-0.5 backdrop-blur-sm"
        role="radiogroup"
        aria-label="Playlist view"
    >
        <button
            v-for="(opt, index) in PLAYLIST_VIEW_OPTIONS"
            :key="opt.value"
            ref="buttons"
            type="button"
            role="radio"
            :aria-checked="modelValue === opt.value"
            :aria-label="`${opt.label} view`"
            :tabindex="modelValue === opt.value ? 0 : -1"
            :title="`${opt.label}: ${opt.hint}`"
            class="focus-visible:ring-lava/50 flex items-center gap-1.5 rounded-md px-2.5 py-1.5
                text-[11px] font-medium transition-colors focus-visible:ring-2
                focus-visible:outline-none"
            :class="modelValue === opt.value ? 'bg-lava/15 text-lava' : 'text-dim hover:text-white'"
            @click="select(opt.value)"
            @keydown="onKeydown($event, index)"
        >
            <Icon :name="opt.icon" size="14" />
            <span class="hidden sm:inline">{{ opt.label }}</span>
        </button>
    </div>
</template>
