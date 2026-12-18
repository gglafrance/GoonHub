<script setup lang="ts">
// Link to the settings (required header item).
const perms = useMyPermissions();
const operations = computed(() =>
    settingsDestinations(perms.has).find((e) => e.space === 'operations'),
);
</script>

<template>
    <NuxtLink
        v-if="operations"
        :to="operations.to"
        title="Operations"
        aria-label="Operations"
        class="border-border text-dim hover:text-lava flex h-7 w-7 items-center justify-center
            rounded-md border"
        ><Icon name="heroicons:chart-bar" size="16"
    /></NuxtLink>
    <NuxtLink
        to="/settings"
        class="border-border text-dim hover:border-lava/30 hover:text-lava flex h-7 w-7 items-center
            justify-center rounded-md border transition-all"
        title="Settings"
        aria-label="Settings"
    >
        <Icon name="heroicons:cog-6-tooth" size="16" />
    </NuxtLink>
</template>
