<script setup lang="ts">
// The TV page without anything to watch.
withDefaults(
    defineProps<{
        title: string;
        text: string;
        link?: { to: string; label: string } | null;
    }>(),
    { link: null },
);
</script>

<template>
    <div class="flex flex-col items-center py-24 text-center">
        <Icon name="heroicons:tv" size="36" class="text-dim mb-3" />
        <h1 class="text-base font-semibold text-white">{{ title }}</h1>
        <p class="text-muted mt-1 max-w-sm text-sm">{{ text }}</p>
        <NuxtLink
            v-if="link"
            :to="link.to"
            class="bg-lava hover:bg-lava-glow text-on-lava mt-4 rounded-lg px-4 py-2 text-xs
                font-semibold"
        >
            {{ link.label }}
        </NuxtLink>
    </div>
</template>
