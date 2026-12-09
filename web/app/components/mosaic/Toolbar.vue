<script setup lang="ts">
import type { MosaicLayoutMode } from '~/utils/mosaicLayout';

// Global controls of the mosaic (docs/MOSAIC.md): the title (slot), add, play/pause all, random seek all, shuffle
// the places, mute all / bring the mix back, master volume, back to the grid, fullscreen,
// shortcuts and clear.
const props = defineProps<{
    count: number;
    max: number;
    playing: boolean;
    anyAudible: boolean;
    /** Every tile is heard */
    allAudible: boolean;
    layout: MosaicLayoutMode;
    /** O all: allowed, distinct scenes it would add an O to, request running */
    jizz: { can: boolean; count: number; busy: boolean };
    master: number;
    focused: boolean;
    fullscreen: boolean;
}>();

const emit = defineEmits<{
    add: [];
    togglePlay: [];
    randomAll: [];
    shuffle: [];
    toggleMute: [];
    unmuteAll: [];
    jizzAll: [];
    'update:layout': [layout: MosaicLayoutMode];
    'update:master': [volume: number];
    exitFocus: [];
    fullscreen: [];
    shortcuts: [];
    clear: [];
}>();

const masterPercent = computed(() => Math.round(props.master * 100));

const onMaster = (e: Event) => {
    emit('update:master', Number((e.target as HTMLInputElement).value) / 100);
};

const layoutOptions: { value: MosaicLayoutMode; label: string; icon: string; title: string }[] = [
    {
        value: 'smart',
        label: 'Smart',
        icon: 'heroicons:sparkles',
        title: 'Smart layout: every video as big as possible',
    },
    {
        value: 'grid',
        label: 'Grid',
        icon: 'heroicons:squares-2x2',
        title: 'Grid layout: cells of the same size',
    },
];

const buttonClass = `border-border bg-panel/80 hover:border-lava/30 hover:text-lava flex h-8
    items-center gap-1.5 rounded-lg border px-2.5 text-xs font-medium text-white transition-all
    disabled:cursor-not-allowed disabled:opacity-40`;
</script>

<template>
    <div class="flex flex-wrap items-center gap-2">
        <div class="mr-1 flex min-w-0 items-center gap-2">
            <!-- Name and save state of a saved mosaic, "Save" of a draft (the page's) -->
            <slot name="title">
                <h1 class="text-sm font-semibold text-white">Mosaic</h1>
            </slot>
            <span class="text-dim font-mono text-[11px]">{{ count }}/{{ max }}</span>
        </div>

        <button
            type="button"
            :class="buttonClass"
            :disabled="count >= max"
            :title="count >= max ? `At most ${max} tiles` : 'Add videos or markers (A)'"
            @click="emit('add')"
        >
            <Icon name="heroicons:plus" size="14" />
            <span class="hidden sm:inline">Add</span>
        </button>

        <template v-if="count > 0">
            <button
                type="button"
                :class="buttonClass"
                :title="playing ? 'Pause all (Space)' : 'Play all (Space)'"
                @click="emit('togglePlay')"
            >
                <Icon
                    :name="playing ? 'heroicons:pause-solid' : 'heroicons:play-solid'"
                    size="14"
                />
                <span class="hidden sm:inline">{{ playing ? 'Pause all' : 'Play all' }}</span>
            </button>
            <button
                type="button"
                :class="buttonClass"
                title="Every tile jumps to a random moment (Shift+R)"
                aria-label="Random moment for every tile"
                @click="emit('randomAll')"
            >
                <Icon name="heroicons:arrows-right-left" size="14" />
                <span class="hidden lg:inline">Random</span>
            </button>
            <button
                type="button"
                :class="buttonClass"
                :disabled="count < 2"
                title="Shuffle the places of the tiles (Shift+S)"
                aria-label="Shuffle the tiles"
                @click="emit('shuffle')"
            >
                <Icon name="heroicons:squares-plus" size="14" />
                <span class="hidden lg:inline">Shuffle</span>
            </button>

            <!-- O all: one O on each distinct video (like the O of the watch page) -->
            <button
                type="button"
                :class="buttonClass"
                :disabled="!jizz.can || jizz.count === 0 || jizz.busy"
                :title="
                    !jizz.can
                        ? 'You are not allowed to add an O'
                        : jizz.count === 0
                          ? 'No video ready yet'
                          : `O all: one O on each of the ${jizz.count} video${jizz.count === 1 ? '' : 's'} (O)`
                "
                aria-label="O all"
                @click="emit('jizzAll')"
            >
                <Icon name="fluent-emoji-high-contrast:sweat-droplets" size="14" />
                <span class="hidden md:inline">O all</span>
            </button>

            <div class="border-border mx-0.5 h-5 border-l" />

            <!-- Mute all remembers the mix, Restore mix brings it back -->
            <button
                type="button"
                :class="buttonClass"
                :title="
                    anyAudible
                        ? 'Mute all (M)'
                        : 'Restore mix: the sound of the tiles heard before Mute all (M)'
                "
                :aria-label="anyAudible ? 'Mute all' : 'Restore mix'"
                @click="emit('toggleMute')"
            >
                <Icon
                    :name="anyAudible ? 'heroicons:speaker-x-mark' : 'heroicons:arrow-uturn-left'"
                    size="14"
                />
                <span class="hidden sm:inline">{{ anyAudible ? 'Mute all' : 'Restore mix' }}</span>
            </button>
            <button
                type="button"
                :class="buttonClass"
                :disabled="allAudible"
                title="Unmute all: the sound of every tile on at once (Shift+M)"
                aria-label="Unmute all"
                @click="emit('unmuteAll')"
            >
                <Icon name="heroicons:speaker-wave" size="14" />
                <span class="hidden md:inline">Unmute all</span>
            </button>
            <label class="flex items-center gap-1.5" title="Master volume">
                <span class="text-dim hidden text-[11px] md:inline">Master</span>
                <input
                    type="range"
                    min="0"
                    max="100"
                    step="1"
                    :value="masterPercent"
                    class="accent-lava h-1 w-20 cursor-pointer sm:w-24"
                    aria-label="Master volume"
                    @input="onMaster"
                />
                <span class="w-8 font-mono text-[10px] text-white/70">{{ masterPercent }}%</span>
            </label>
        </template>

        <div class="ml-auto flex items-center gap-2">
            <!-- Layout: smart (every video as big as possible) or grid -->
            <div
                v-if="count > 1"
                class="border-border bg-panel/80 flex h-8 items-center rounded-lg border p-0.5"
                role="radiogroup"
                aria-label="Layout (L)"
            >
                <button
                    v-for="option in layoutOptions"
                    :key="option.value"
                    type="button"
                    role="radio"
                    :aria-checked="layout === option.value"
                    class="flex h-full items-center gap-1 rounded-md px-2 text-[11px] font-medium
                        transition-colors"
                    :class="
                        layout === option.value
                            ? 'bg-lava/15 text-lava'
                            : 'text-dim hover:text-white'
                    "
                    :title="`${option.title} (L)`"
                    @click="emit('update:layout', option.value)"
                >
                    <Icon :name="option.icon" size="13" />
                    <span class="hidden lg:inline">{{ option.label }}</span>
                </button>
            </div>
            <button
                v-if="focused"
                type="button"
                :class="buttonClass"
                title="Every tile the same size again (Z)"
                @click="emit('exitFocus')"
            >
                <Icon name="heroicons:rectangle-group" size="14" />
                <span class="hidden sm:inline">Exit focus</span>
            </button>
            <button
                type="button"
                :class="buttonClass"
                :title="fullscreen ? 'Exit fullscreen (F)' : 'Fullscreen (F)'"
                :aria-label="fullscreen ? 'Exit fullscreen' : 'Fullscreen'"
                @click="emit('fullscreen')"
            >
                <Icon
                    :name="
                        fullscreen
                            ? 'heroicons:arrows-pointing-in'
                            : 'heroicons:arrows-pointing-out'
                    "
                    size="14"
                />
            </button>
            <button
                type="button"
                :class="[buttonClass, 'hidden md:flex']"
                title="Keyboard shortcuts (?)"
                aria-label="Keyboard shortcuts"
                @click="emit('shortcuts')"
            >
                <Icon name="heroicons:command-line" size="14" />
            </button>
            <button
                v-if="count > 0"
                type="button"
                :class="buttonClass"
                title="Remove every tile"
                aria-label="Remove every tile"
                @click="emit('clear')"
            >
                <Icon name="heroicons:trash" size="14" />
            </button>
        </div>
    </div>
</template>
