<script setup lang="ts">
import type { CopyFastSortOthers, SceneWithCopies } from '~/types/duplicates';
import type { FastSortOption } from '~/utils/copyFastSort';

// The decisions waiting for their undo delay, with a countdown; "Send now" skips the delay.
const props = defineProps<{
    pending: {
        id: number;
        scene: SceneWithCopies;
        option: FastSortOption;
        others: CopyFastSortOthers;
        deadline: number;
    }[];
    canUndo: boolean;
}>();

const emit = defineEmits<{
    undo: [];
    commit: [id: number];
}>();

const now = ref(Date.now());
let ticker: ReturnType<typeof setInterval> | null = null;
watch(
    () => props.pending.length > 0,
    (active) => {
        if (active && !ticker) {
            ticker = setInterval(() => (now.value = Date.now()), 200);
        } else if (!active && ticker) {
            clearInterval(ticker);
            ticker = null;
        }
    },
    { immediate: true },
);
onBeforeUnmount(() => {
    if (ticker) clearInterval(ticker);
});

const secondsLeft = (deadline: number) => Math.max(0, Math.ceil((deadline - now.value) / 1000));
</script>

<template>
    <div class="border-border mb-3 rounded-lg border bg-black/20 px-3 py-2">
        <div class="flex items-center justify-between gap-2">
            <span class="text-dim text-[11px]">
                <template v-if="pending.length">
                    {{ pending.length }} decision{{ pending.length === 1 ? '' : 's' }} waiting
                </template>
                <template v-else>Nothing waiting</template>
            </span>
            <button
                class="border-border hover:bg-surface-hover flex items-center gap-1 rounded-md
                    border px-2 py-0.5 text-[11px] text-white transition-colors disabled:opacity-30"
                :disabled="!canUndo"
                title="Undo the last skip or decision not sent yet (Z)"
                @click="emit('undo')"
            >
                <Icon name="heroicons:arrow-uturn-left" size="12" />
                Undo
                <kbd class="text-dim font-mono text-[9px]">Z</kbd>
            </button>
        </div>
        <ul v-if="pending.length" class="mt-1.5 space-y-1">
            <li
                v-for="p in [...pending].reverse()"
                :key="p.id"
                class="flex items-center gap-2 text-[10px]"
            >
                <span
                    class="w-6 shrink-0 text-right font-mono"
                    :class="p.others === 'delete' ? 'text-lava' : 'text-dim'"
                    >{{ secondsLeft(p.deadline) }}s</span
                >
                <span class="min-w-0 flex-1 truncate text-white/80">
                    {{ p.scene.title || fileName(p.scene.stored_path) }}
                </span>
                <span class="text-dim shrink-0">
                    keep {{ fileName(p.option.path) }},
                    {{ p.others === 'delete' ? 'delete' : 'forget' }} {{ p.scene.copies.length }}
                </span>
                <button
                    class="text-dim shrink-0 hover:text-white"
                    title="Send now"
                    @click="emit('commit', p.id)"
                >
                    <Icon name="heroicons:paper-airplane" size="11" />
                </button>
            </li>
        </ul>
    </div>
</template>
