<script setup lang="ts">
defineProps<{
    tags: string[];
    badge?: boolean;
}>();
</script>

<template>
    <SceneCardCountPopover
        icon="heroicons:tag"
        :count="tags.length"
        :badge="badge"
        popover-class="max-h-40 min-w-28"
    >
        <NuxtLink
            v-for="tag in tags"
            :key="tag"
            :to="{ path: '/search', query: { tags: tag } }"
            target="_blank"
            class="text-dim hover:text-lava block truncate rounded px-1.5 py-0.5 text-[10px]
                transition-colors hover:bg-white/5"
            @click.stop
        >
            {{ tag }}
        </NuxtLink>
    </SceneCardCountPopover>
</template>
