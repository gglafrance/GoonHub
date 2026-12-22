<script setup lang="ts">
import type { RankedItem } from '~/types/duels';

// The winner of a tournament.
const props = defineProps<{ item: RankedItem; canUndo: boolean }>();
const emit = defineEmits<{ undo: [] }>();
const image = computed(() => rankedItemImage(props.item, 'lg'));
</script>

<template>
    <div class="flex flex-col items-center gap-3 py-4 text-center">
        <Icon name="heroicons:trophy" size="28" class="text-lava" />
        <NuxtLink
            :to="rankedItemLink(item)"
            class="border-lava/50 block h-56 max-w-full overflow-hidden rounded-xl border-2
                bg-black"
        >
            <img v-if="image" :src="image" :alt="item.name" class="h-full w-full object-contain" />
            <span v-else class="text-dim flex h-full w-80 items-center justify-center">
                <Icon :name="rankedTypeInfo(item.type).icon" size="40" />
            </span>
        </NuxtLink>
        <h2 class="text-lg font-semibold text-white">{{ item.name || 'Untitled' }}</h2>
        <div class="flex gap-2">
            <button
                v-if="canUndo"
                type="button"
                class="border-border text-dim rounded-lg border px-3 py-1.5 text-xs
                    hover:text-white"
                @click="emit('undo')"
            >
                Undo the final
            </button>
            <NuxtLink
                to="/duels"
                class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1.5 text-xs font-semibold
                    text-white"
            >
                New duels
            </NuxtLink>
        </div>
    </div>
</template>
