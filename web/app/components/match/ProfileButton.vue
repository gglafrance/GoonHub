<script setup lang="ts">
import type { Relationship } from '~/types/social';

// "Swipe" on the profile of a friend: starts a Swipe Match with them.
const props = defineProps<{ userId: number; username: string; relationship: Relationship }>();

const store = useSwipeStore();
const visible = computed(() => props.relationship.friend && store.canCreate);
</script>

<template>
    <NuxtLink
        v-if="visible"
        :to="`/match?with=${userId}`"
        class="border-border text-dim hover:border-lava/30 flex items-center gap-1 rounded-md border
            px-2 py-1 text-[11px] font-medium transition-all hover:text-white"
        :title="`Choose what to watch with ${username}`"
    >
        <Icon name="heroicons:heart" size="12" />
        Swipe
    </NuxtLink>
</template>
