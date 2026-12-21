<script setup lang="ts">
import type { DuelPair, DuelResult, RankedItem } from '~/types/duels';

// A pair face to face (stacked on a phone) and the answers. The next pairs are preloaded so
// that they start at once.
const props = defineProps<{
    pair: DuelPair;
    next: { left: RankedItem; right: RankedItem }[];
    mode: string;
    busy: boolean;
    canUndo: boolean;
}>();
const emit = defineEmits<{ answer: [result: DuelResult]; undo: [] }>();

const { volume, init } = useHoverAudio();
onMounted(init);

const heard = ref<'left' | 'right' | null>(null);
const pairId = computed(() => `${props.pair.left.id}:${props.pair.right.id}`);
// A finger has no hover: the sound chosen for one pair does not go on with the next one
watch(pairId, () => (heard.value = null));

const preload = computed(() => {
    const media = props.next.map((p) => pairMedia(p as DuelPair));
    return {
        images: media.flatMap((m) => m.images),
        // The clips of the next pair only
        clips: media[0]?.clips ?? [],
    };
});

function hear(side: 'left' | 'right', on: boolean) {
    if (on) heard.value = side;
    else if (heard.value === side) heard.value = null;
}

const { shortcutsVisible, isOpen: paletteOpen } = useCommandPalette();
function onKey(e: KeyboardEvent) {
    const el = e.target as HTMLElement | null;
    if (el?.closest('input, textarea, select, [contenteditable="true"], [role="dialog"]')) return;
    if (shortcutsVisible.value || paletteOpen.value || e.repeat) return;
    const action = duelKeyAction(e);
    if (!action) return;
    e.preventDefault();
    if (action === 'undo') emit('undo');
    else if (action === 'hear_left') hear('left', heard.value !== 'left');
    else if (action === 'hear_right') hear('right', heard.value !== 'right');
    else if (duelAnswerAllowed(props.mode, action)) emit('answer', action);
}
onMounted(() => window.addEventListener('keydown', onKey));
onBeforeUnmount(() => window.removeEventListener('keydown', onKey));

const small = `border-border bg-panel text-dim hover:border-border-hover flex h-10 items-center
    justify-center gap-1.5 rounded-lg border px-4 text-xs font-medium transition-colors
    hover:text-white disabled:opacity-40`;
</script>

<template>
    <div class="flex min-h-0 flex-1 flex-col gap-2.5">
        <div class="flex min-h-0 flex-1 flex-col gap-2.5 md:flex-row">
            <DuelsSide
                v-for="side in ['left', 'right'] as const"
                :key="`${side}:${pair[side].id}:${pairId}`"
                :item="pair[side]"
                :side="side"
                :heard="heard === side"
                :volume="volume"
                :disabled="busy"
                :can-hide="mode !== 'bracket'"
                @hear="hear(side, $event)"
                @prefer="emit('answer', side)"
                @hide="emit('answer', side === 'left' ? 'hide_left' : 'hide_right')"
            />
        </div>

        <div class="flex shrink-0 items-center justify-center gap-2">
            <button
                type="button"
                :class="small"
                :disabled="!canUndo"
                title="Undo the last answer (Backspace)"
                @click="emit('undo')"
            >
                <Icon name="heroicons:arrow-uturn-left" size="14" />
                Undo
            </button>
            <template v-if="mode !== 'bracket'">
                <button
                    type="button"
                    :class="small"
                    :disabled="busy"
                    title="As good as each other (up arrow)"
                    @click="emit('answer', 'tie')"
                >
                    <Icon name="heroicons:pause" size="14" class="rotate-90" />
                    Tie
                </button>
                <button
                    type="button"
                    :class="small"
                    :disabled="busy"
                    title="They cannot be compared (down arrow)"
                    @click="emit('answer', 'skip')"
                >
                    <Icon name="heroicons:forward" size="14" />
                    Skip
                </button>
            </template>
        </div>

        <div class="hidden" aria-hidden="true">
            <img v-for="url in preload.images" :key="url" :src="url" alt="" />
            <video v-for="url in preload.clips" :key="url" :src="url" muted preload="auto" />
        </div>
    </div>
</template>
