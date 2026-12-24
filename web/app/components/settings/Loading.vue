<script setup lang="ts">
// Placeholder of a panel while its settings load.
withDefaults(defineProps<{ rows?: number }>(), { rows: 4 });
</script>

<template>
    <div class="settings-panel divide-border divide-y" aria-busy="true" aria-label="Loading">
        <div v-for="n in rows" :key="n" class="flex items-center justify-between px-5 py-4">
            <div class="space-y-2">
                <div class="h-3 w-40 animate-pulse rounded bg-white/8" />
                <div class="h-2.5 w-64 max-w-[50vw] animate-pulse rounded bg-white/5" />
            </div>
            <div class="h-6 w-16 animate-pulse rounded-md bg-white/6" />
        </div>
    </div>
</template>
