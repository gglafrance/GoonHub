<script setup lang="ts">
// Way to Swipe Match from the Together page: decide what to watch before opening a lobby.
const store = useSwipeStore();
</script>

<template>
    <NuxtLink
        v-if="store.canUse && store.enabled"
        to="/match"
        class="border-border text-dim hover:border-lava/30 flex items-center gap-1.5 rounded-lg
            border px-3 py-1.5 text-xs font-medium transition-all hover:text-white"
        title="Swipe videos with your friends to choose what to watch"
    >
        <Icon name="heroicons:heart" size="13" />
        Swipe Match
    </NuxtLink>
</template>
