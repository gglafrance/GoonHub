<script setup lang="ts">
// Header entry of What's new: a link to the page with a dot while something is unread (the
// store is started by HeaderLiveSources).
const store = useWhatsNewStore();

const title = computed(() =>
    store.unread > 0 ? `What's new (${store.unread} unread)` : "What's new",
);
</script>

<template>
    <NuxtLink
        to="/whats-new"
        class="border-border text-dim hover:border-lava/30 hover:text-lava relative flex h-7 w-7
            items-center justify-center rounded-md border transition-all"
        active-class="!border-lava/30 !text-lava"
        :title="title"
        :aria-label="title"
    >
        <Icon name="heroicons:sparkles" size="16" />
        <span
            v-if="store.unread > 0"
            class="bg-lava border-void absolute -top-1 -right-1 h-2.5 w-2.5 rounded-full border-2
                shadow-[0_0_8px_color-mix(in_srgb,var(--color-lava)_70%,transparent)]"
            aria-hidden="true"
        />
    </NuxtLink>
</template>
