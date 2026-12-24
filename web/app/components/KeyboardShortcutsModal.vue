<script setup lang="ts">
const props = defineProps<{
    visible: boolean;
    // Lists the triage shortcuts first (opened from the triage page)
    triageFirst?: boolean;
}>();

const emit = defineEmits<{
    close: [];
}>();

const { layout, displayKeys } = useKeyboardLayout();
const { modifierLabel } = useCommandPalette();
const slashEnabled = useCommandPaletteSlashEnabled();

// Alt+M is Option+M on macOS
const startKey = computed(() => (modifierLabel.value === 'Ctrl' ? 'Alt M' : '⌥ M'));

const paletteKeys = computed(() =>
    slashEnabled.value ? [`${modifierLabel.value} K`, '/'] : [`${modifierLabel.value} K`],
);

const triageSection = computed(() => ({
    category: 'Triage mode',
    items: TRIAGE_SHORTCUTS.map((s) => ({ keys: s.keys, description: s.description })),
}));

// Shortcuts of the mosaic page, listed first while on it (docs/MOSAIC.md)
const route = useRoute();
const mosaicSection = computed(() => ({
    category: 'Mosaic',
    items: MOSAIC_SHORTCUTS.map((s) => ({ keys: s.keys, description: s.description })),
}));

// Shortcuts of the swipe screen, listed first while on it (docs/SWIPE_MATCH.md)
const swipeSection = { category: 'Swipe Match', items: SWIPE_SHORTCUTS };

// Shortcuts of the duel page, listed first while on it (docs/DUELS.md)
const duelSection = computed(() => ({
    category: 'Duels',
    items: DUEL_SHORTCUTS.map((s) => ({ keys: s.keys, description: s.description })),
}));

// Shortcuts of a tier list and its viewer, listed first while on it (docs/TIER_LISTS.md)
const tierListSection = computed(() => ({
    category: 'Tier list',
    items: TIER_LIST_SHORTCUTS.map((s) => ({ keys: s.keys, description: s.description })),
}));

const tvSection = computed(() => ({
    category: 'TV',
    items: TV_SHORTCUTS.map((s) => ({ keys: s.keys, description: s.description })),
}));

const shortcuts = computed(() => {
    const player = playerSections.value;
    if (isSwipePath(route.path)) return [swipeSection, ...player, triageSection.value];
    if (route.path.startsWith('/duels/'))
        return [duelSection.value, ...player, triageSection.value];
    if (route.path.startsWith('/tier-lists/'))
        return [tierListSection.value, ...player, triageSection.value];
    if (route.path === TV_PATH) return [tvSection.value, ...player, triageSection.value];
    if (isMosaicPlayerPath(route.path))
        return [mosaicSection.value, ...player, triageSection.value];
    return props.triageFirst ? [triageSection.value, ...player] : [...player, triageSection.value];
});

const playerSections = computed(() => [
    {
        category: 'General',
        items: [{ keys: paletteKeys.value, description: 'Command palette' }],
    },
    {
        category: 'Playback',
        items: [
            { keys: ['Space', 'K'], description: 'Play / Pause' },
            { keys: ['F'], description: 'Toggle fullscreen' },
            { keys: ['T'], description: 'Toggle theater mode' },
            { keys: ['P'], description: 'Picture-in-Picture' },
            { keys: ['W'], description: 'Add to / remove from Watch later' },
            { keys: ['Shift O'], description: 'Add to a mosaic (the A-B loop when set)' },
            { keys: ['Shift N'], description: 'Next item of the playlist' },
            { keys: ['Shift P'], description: 'Previous item of the playlist' },
        ],
    },
    {
        category: 'Seeking',
        items: [
            { keys: ['←'], description: 'Seek back 5s' },
            { keys: ['→'], description: 'Seek forward 5s' },
            { keys: ['J'], description: 'Seek back 10s' },
            { keys: ['L'], description: 'Seek forward 10s' },
            { keys: [displayKeys.value.frameBack], description: 'Previous frame (paused)' },
            { keys: [displayKeys.value.frameForward], description: 'Next frame (paused)' },
        ],
    },
    {
        category: 'Audio',
        items: [
            { keys: ['↑', '+'], description: 'Volume up' },
            { keys: ['↓', '-'], description: 'Volume down' },
            { keys: ['N'], description: 'Toggle mute' },
        ],
    },
    {
        category: 'Speed',
        items: [
            { keys: [displayKeys.value.speedDecrease], description: 'Decrease speed' },
            { keys: [displayKeys.value.speedIncrease], description: 'Increase speed' },
        ],
    },
    {
        category: 'Markers',
        items: [
            { keys: ['M'], description: 'Quick marker: label, then sub-labels' },
            { keys: ['Shift M'], description: 'Set the end of the last marker' },
            { keys: [startKey.value], description: 'Set the start of the last marker' },
        ],
    },
    {
        category: 'Navigation',
        items: [
            { keys: [displayKeys.value.pagePrev], description: 'Previous page' },
            { keys: [displayKeys.value.pageNext], description: 'Next page' },
        ],
    },
]);

const handleKeydown = (e: KeyboardEvent) => {
    if (e.key === 'Escape' && props.visible) {
        emit('close');
    }
};

onMounted(() => {
    window.addEventListener('keydown', handleKeydown);
});

onUnmounted(() => {
    window.removeEventListener('keydown', handleKeydown);
});
</script>

<template>
    <Teleport to="body">
        <Transition
            enter-active-class="transition duration-200 ease-out"
            enter-from-class="opacity-0"
            enter-to-class="opacity-100"
            leave-active-class="transition duration-150 ease-in"
            leave-from-class="opacity-100"
            leave-to-class="opacity-0"
        >
            <div
                v-if="visible"
                class="fixed inset-0 z-100 flex items-center justify-center p-4"
                @click.self="emit('close')"
            >
                <!-- Backdrop -->
                <div class="bg-void/80 absolute inset-0 backdrop-blur-sm" />

                <!-- Modal -->
                <div
                    class="border-border bg-surface relative w-full max-w-lg overflow-hidden
                        rounded-xl border shadow-2xl"
                >
                    <!-- Header -->
                    <div class="border-border flex items-center justify-between border-b px-5 py-4">
                        <div class="flex items-center gap-3">
                            <div
                                class="bg-lava/10 flex h-8 w-8 items-center justify-center
                                    rounded-lg"
                            >
                                <Icon name="heroicons:command-line" size="16" class="text-lava" />
                            </div>
                            <div>
                                <h2 class="text-sm font-semibold text-white">Keyboard Shortcuts</h2>
                                <p class="text-dim text-[11px]">
                                    App, scene player and triage controls
                                    <span class="text-lava ml-1 uppercase">{{ layout }}</span>
                                </p>
                            </div>
                        </div>
                        <button
                            class="text-dim hover:text-lava hover:bg-lava/10 -mr-1 flex items-center
                                justify-center rounded-lg p-1.5 transition-all"
                            @click="emit('close')"
                        >
                            <Icon name="heroicons:x-mark" size="18" />
                        </button>
                    </div>

                    <!-- Content -->
                    <div class="max-h-[60vh] overflow-y-auto p-5">
                        <div class="grid gap-5 sm:grid-cols-2">
                            <div
                                v-for="section in shortcuts"
                                :key="section.category"
                                class="space-y-2"
                            >
                                <h3
                                    class="text-lava text-[10px] font-semibold tracking-wider
                                        uppercase"
                                >
                                    {{ section.category }}
                                </h3>
                                <div class="space-y-1.5">
                                    <div
                                        v-for="(shortcut, idx) in section.items"
                                        :key="idx"
                                        class="flex items-center justify-between gap-3"
                                    >
                                        <span class="text-muted text-xs">{{
                                            shortcut.description
                                        }}</span>
                                        <div class="flex items-center gap-1">
                                            <template
                                                v-for="(key, keyIdx) in shortcut.keys"
                                                :key="keyIdx"
                                            >
                                                <span
                                                    v-if="keyIdx > 0"
                                                    class="text-dim text-[10px]"
                                                >
                                                    /
                                                </span>
                                                <kbd
                                                    class="border-border bg-panel inline-flex
                                                        min-w-6 items-center justify-center rounded
                                                        border px-1.5 py-0.5 font-mono text-[11px]
                                                        font-medium text-white"
                                                >
                                                    {{ key }}
                                                </kbd>
                                            </template>
                                        </div>
                                    </div>
                                </div>
                            </div>
                        </div>
                    </div>

                    <!-- Footer -->
                    <div class="border-border border-t px-5 py-3">
                        <p class="text-dim text-center text-[10px]">
                            Press
                            <kbd
                                class="border-border bg-panel mx-1 inline-flex items-center
                                    justify-center rounded border px-1.5 py-0.5 font-mono
                                    text-[10px] font-medium text-white"
                            >
                                Esc
                            </kbd>
                            to close
                        </p>
                    </div>
                </div>
            </div>
        </Transition>
    </Teleport>
</template>
