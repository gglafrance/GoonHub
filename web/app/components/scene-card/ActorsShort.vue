<script setup lang="ts">
defineProps<{
    actors: string[];
    badge?: boolean;
}>();
</script>

<template>
    <SceneCardCountPopover
        icon="heroicons:user"
        :count="actors.length"
        :badge="badge"
        popover-class="max-h-40 min-w-28"
    >
        <NuxtLink
            v-for="actor in actors"
            :key="actor"
            :to="`/actors/${encodeURIComponent(actor)}`"
            class="text-dim hover:text-lava block truncate rounded px-1.5 py-0.5 text-[10px]
                transition-colors hover:bg-white/5"
            @click.stop
        >
            {{ actor }}
        </NuxtLink>
    </SceneCardCountPopover>
</template>
