<script setup lang="ts">
defineProps<{ message: string }>();
</script>

<template>
    <div class="border-lava/20 bg-lava/5 flex items-center gap-2 rounded-lg border px-3 py-2">
        <Icon name="heroicons:exclamation-triangle" size="13" class="text-lava shrink-0" />
        <span class="text-[11px] text-red-300">{{ message }}</span>
    </div>
</template>
