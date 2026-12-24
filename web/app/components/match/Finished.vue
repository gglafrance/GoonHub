<script setup lang="ts">
import type { SwipeSession } from '~/types/swipe';

// Every card is voted: wait for the others, look at the matches, or add cards (creator).
const props = defineProps<{ session: SwipeSession }>();
defineEmits<{ results: []; more: [] }>();

const perms = useMyPermissions();
const canAdd = computed(() => props.session.is_creator && perms.has('swipe:create'));
</script>

<template>
    <div
        class="border-border absolute inset-0 flex flex-col items-center justify-center gap-3
            rounded-2xl border border-dashed p-6 text-center"
    >
        <Icon name="heroicons:check-badge" size="32" class="text-lava" />
        <p class="text-sm font-semibold text-white">You went through every card</p>
        <p class="text-dim max-w-64 text-xs">
            You are told when the others make new matches. No need to stay here.
        </p>
        <div class="flex flex-wrap justify-center gap-2">
            <button
                type="button"
                class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-2 text-xs font-semibold
                    text-white transition-colors"
                @click="$emit('results')"
            >
                See the matches
            </button>
            <button
                v-if="canAdd"
                type="button"
                class="border-border rounded-lg border px-4 py-2 text-xs font-medium text-white
                    transition-colors hover:bg-white/5"
                @click="$emit('more')"
            >
                Add cards
            </button>
        </div>
    </div>
</template>
