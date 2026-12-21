<script setup lang="ts">
// A message in place of the pair (nothing left, session gone), with its buttons.
defineProps<{ title: string; text?: string }>();
</script>

<template>
    <div class="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center">
        <Icon name="heroicons:scale" size="28" class="text-lava" />
        <h2 class="text-sm font-semibold text-white">{{ title }}</h2>
        <p v-if="text" class="text-dim max-w-md text-xs">{{ text }}</p>
        <div class="flex flex-wrap justify-center gap-2"><slot /></div>
    </div>
</template>
