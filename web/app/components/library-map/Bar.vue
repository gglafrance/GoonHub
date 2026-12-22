<script setup lang="ts">
// Share of something explored (0 to 1).
defineProps<{ share: number }>();
</script>

<template>
    <div class="bg-border h-1.5 overflow-hidden rounded-full" aria-hidden="true">
        <div
            class="h-full rounded-full"
            :class="share >= 1 ? 'bg-emerald' : 'bg-lava'"
            :style="{ width: `${fogOpening(share)}%` }"
        />
    </div>
</template>
