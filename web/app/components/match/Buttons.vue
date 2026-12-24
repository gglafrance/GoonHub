<script setup lang="ts">
import type { SwipeVote } from '~/types/swipe';

// The votes as buttons, for the mouse and for whoever does not swipe.
defineProps<{ disabled: boolean; canUndo: boolean }>();
defineEmits<{ vote: [vote: SwipeVote]; undo: [] }>();

const VOTES: { vote: SwipeVote; label: string; icon: string; class: string }[] = [
    {
        vote: 'no',
        label: 'No',
        icon: 'heroicons:x-mark',
        class: 'h-14 w-14 text-white hover:border-white/50',
    },
    {
        vote: 'super',
        label: 'Super like',
        icon: 'heroicons:star-solid',
        class: 'h-12 w-12 text-lava hover:border-lava/60',
    },
    {
        vote: 'yes',
        label: 'Yes',
        icon: 'heroicons:heart-solid',
        class: 'h-14 w-14 text-emerald hover:border-emerald/60',
    },
];
</script>

<template>
    <div class="flex items-center justify-center gap-4">
        <button
            type="button"
            class="border-border bg-panel text-dim flex h-11 w-11 items-center justify-center
                rounded-full border transition-all hover:text-white active:scale-90
                disabled:opacity-30"
            :disabled="!canUndo"
            title="Undo (Z)"
            aria-label="Undo the last vote"
            @click="$emit('undo')"
        >
            <Icon name="heroicons:arrow-uturn-left" size="17" />
        </button>
        <button
            v-for="v in VOTES"
            :key="v.vote"
            type="button"
            class="border-border bg-panel flex items-center justify-center rounded-full border
                shadow-lg transition-all active:scale-90 disabled:opacity-30"
            :class="v.class"
            :disabled="disabled"
            :title="v.label"
            :aria-label="v.label"
            @click="$emit('vote', v.vote)"
        >
            <Icon :name="v.icon" size="24" />
        </button>
        <!-- Keeps the three votes in the middle -->
        <span class="w-11" aria-hidden="true" />
    </div>
</template>
